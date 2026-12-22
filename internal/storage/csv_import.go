package storage

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ediary/internal/domain"
)

const (
	ImportKindJSON = "json"
	ImportKindCSV  = "csv"
	ImportKindICS  = "ics"

	EncodingUTF8   = "UTF-8"
	EncodingCP1251 = "Windows-1251"

	PortalEdiary       = "ediary"
	PortalDnevnikRu    = "dnevnik_ru"
	PortalMesh         = "mesh"
	PortalEljur        = "eljur"
	PortalNetCity      = "netcity"
	PortalGoogleSheets = "google_sheets"
	PortalGeneric      = "generic"
)

// ErrCSVNeedsMapping signals that a CSV file has headers that could not be auto-mapped to Subject & Grade,
// allowing the TUI to launch the interactive CSV Column Mapper overlay.
var ErrCSVNeedsMapping = errors.New("CSV headers could not be automatically mapped")

// CSVColumnMapping maps 0-based CSV column indices (-1 = unused) for manual or auto-detected imports.
type CSVColumnMapping struct {
	HasHeader bool
	Date      int
	Period    int
	Subject   int
	Value     int
	Weight    int
	Comment   int
	Draft     int
	Category  int
}

// DefaultUnmappedCSV returns a CSVColumnMapping with all columns unassigned.
func DefaultUnmappedCSV(hasHeader bool) CSVColumnMapping {
	return CSVColumnMapping{
		HasHeader: hasHeader,
		Date:      -1,
		Period:    -1,
		Subject:   -1,
		Value:     -1,
		Weight:    -1,
		Comment:   -1,
		Draft:     -1,
		Category:  -1,
	}
}

// CSVRawTable holds decoded CSV rows for the interactive CSV Column Mapper.
type CSVRawTable struct {
	Path     string
	Encoding string
	Delim    rune
	Headers  []string
	Rows     [][]string
}

// cp1251HighTable maps bytes 0x80..0xFF from Windows-1251 to Unicode code points.
var cp1251HighTable = [128]rune{
	0x0402, 0x0403, 0x201A, 0x0453, 0x201E, 0x2026, 0x2020, 0x2021,
	0x20AC, 0x2030, 0x0409, 0x2039, 0x040A, 0x040C, 0x040B, 0x040F,
	0x0452, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0xFFFD, 0x2122, 0x0459, 0x203A, 0x045A, 0x045C, 0x045B, 0x045F,
	0x00A0, 0x040E, 0x045E, 0x0408, 0x00A4, 0x0490, 0x00A6, 0x00A7,
	0x0401, 0x00A9, 0x0404, 0x00AB, 0x00AC, 0x00AD, 0x00AE, 0x0407,
	0x00B0, 0x00B1, 0x0406, 0x0456, 0x0491, 0x00B5, 0x00B6, 0x00B7,
	0x0451, 0x2116, 0x0454, 0x00BB, 0x0458, 0x0405, 0x0455, 0x0457,
	0x0410, 0x0411, 0x0412, 0x0413, 0x0414, 0x0415, 0x0416, 0x0417,
	0x0418, 0x0419, 0x041A, 0x041B, 0x041C, 0x041D, 0x041E, 0x041F,
	0x0420, 0x0421, 0x0422, 0x0423, 0x0424, 0x0425, 0x0426, 0x0427,
	0x0428, 0x0429, 0x042A, 0x042B, 0x042C, 0x042D, 0x042E, 0x042F,
	0x0430, 0x0431, 0x0432, 0x0433, 0x0434, 0x0435, 0x0436, 0x0437,
	0x0438, 0x0439, 0x043A, 0x043B, 0x043C, 0x043D, 0x043E, 0x043F,
	0x0440, 0x0441, 0x0442, 0x0443, 0x0444, 0x0445, 0x0446, 0x0447,
	0x0448, 0x0449, 0x044A, 0x044B, 0x044C, 0x044D, 0x044E, 0x044F,
}

func decodeCSVBytes(raw []byte) ([]byte, string) {
	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		return bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}), EncodingUTF8
	}
	if utf8.Valid(raw) {
		return raw, EncodingUTF8
	}
	var b strings.Builder
	b.Grow(len(raw) * 2)
	for _, c := range raw {
		if c < 0x80 {
			b.WriteByte(c)
		} else {
			b.WriteRune(cp1251HighTable[c-0x80])
		}
	}
	return []byte(b.String()), EncodingCP1251
}

// extractExcelSepDirective checks whether the first non-empty line is Excel's "sep=<char>" directive.
func extractExcelSepDirective(raw []byte) (cleaned []byte, delim rune, found bool) {
	trimmed := raw
	for len(trimmed) > 0 && (trimmed[0] == '\r' || trimmed[0] == '\n') {
		trimmed = trimmed[1:]
	}
	nlIdx := bytes.IndexByte(trimmed, '\n')
	var firstLine []byte
	var rest []byte
	if nlIdx < 0 {
		firstLine = trimmed
	} else {
		firstLine = trimmed[:nlIdx]
		rest = trimmed[nlIdx+1:]
	}
	lineStr := strings.TrimRight(strings.TrimLeft(strings.TrimSuffix(string(firstLine), "\r"), " \t"), " ")
	if len(lineStr) >= 5 && strings.EqualFold(lineStr[:4], "sep=") {
		sepPart := strings.Trim(lineStr[4:], `"`)
		if r, size := utf8.DecodeRuneInString(sepPart); size == len(sepPart) && (r == ',' || r == ';' || r == '\t' || r == '|') {
			return rest, r, true
		}
	}
	return raw, 0, false
}

// CSVImportResult holds all parsed entries plus the auto-detected portal profile and encoding.
type CSVImportResult struct {
	PortalProfile string
	Encoding      string
	Grades        []domain.Grade
	Remarks       []domain.Remark
	SkippedRows   int
}

// ImportPreview summarizes all changes that applying a JSON, CSV, or ICS import would make.
type ImportPreview struct {
	Path              string
	Kind              string // ImportKindJSON, ImportKindCSV, or ImportKindICS
	PortalProfile     string
	Encoding          string
	ImportedDiary     *domain.Diary
	CSVGrades         []domain.Grade
	CSVRemarks        []domain.Remark
	UniqueGrades      []domain.Grade
	UniqueRemarks     []domain.Remark
	ICSLessons        []domain.Lesson
	ICSBells          []domain.BellSlot
	ICSExams          []domain.Exam
	ICSHW             []domain.Homework
	ICSLessonDups     int
	DuplicateCount    int
	SkipDuplicates    bool
	SkippedRows       int
	Diff              domain.DiaryDiff
	NewSubjects       []string
	ThresholdsChanged bool
	OldThresholds     [3]float64
	NewThresholds     [3]float64
}

func (p *ImportPreview) EffectiveGrades() []domain.Grade {
	if p == nil {
		return nil
	}
	if p.SkipDuplicates {
		return p.UniqueGrades
	}
	return p.CSVGrades
}

func (p *ImportPreview) EffectiveRemarks() []domain.Remark {
	if p == nil {
		return nil
	}
	if p.SkipDuplicates {
		return p.UniqueRemarks
	}
	return p.CSVRemarks
}

// gradeDupKey includes Category (Bug #6C fix) and exact Value100 so distinct categories on the same day never collide.
type gradeDupKey struct {
	date      string
	period    int
	subject   string
	value100  int
	weight100 int
	category  string
	draft     bool
	comment   string
}

type remarkDupKey struct {
	date    string
	period  int
	subject string
	text    string
}

func makeGradeDupKey(g domain.Grade) gradeDupKey {
	return gradeDupKey{
		date:      g.Date.In(time.Local).Format("2006-01-02"),
		period:    g.Period,
		subject:   strings.ToLower(strings.TrimSpace(g.Subject)),
		value100:  g.Value100,
		weight100: domain.WeightHundredths(g.Weight),
		category:  domain.NormalizeGradeCategory(g.Category),
		draft:     g.Draft,
		comment:   strings.TrimSpace(g.Comment),
	}
}

func makeRemarkDupKey(r domain.Remark) remarkDupKey {
	return remarkDupKey{
		date:    r.Date.In(time.Local).Format("2006-01-02"),
		period:  r.Period,
		subject: strings.ToLower(strings.TrimSpace(r.Subject)),
		text:    strings.TrimSpace(r.Text),
	}
}

// DeduplicateAgainstDiary performs count-based duplicate filtering against the target year's records.
func DeduplicateAgainstDiary(d *domain.Diary, year string, incomingGrades []domain.Grade, incomingRemarks []domain.Remark) (uniqueGrades []domain.Grade, uniqueRemarks []domain.Remark, duplicateCount int) {
	gradeBudget := make(map[gradeDupKey]int)
	remarkBudget := make(map[remarkDupKey]int)

	if d != nil {
		if strings.TrimSpace(year) == "" {
			year = d.ActiveYear()
		}
		for _, g := range d.Grades {
			if g.AcademicYear == year {
				gradeBudget[makeGradeDupKey(g)]++
			}
		}
		for _, r := range d.Remarks {
			if r.AcademicYear == year {
				remarkBudget[makeRemarkDupKey(r)]++
			}
		}
	}

	uniqueGrades = make([]domain.Grade, 0, len(incomingGrades))
	for _, g := range incomingGrades {
		k := makeGradeDupKey(g)
		if gradeBudget[k] > 0 {
			gradeBudget[k]--
			duplicateCount++
			continue
		}
		uniqueGrades = append(uniqueGrades, g)
	}

	uniqueRemarks = make([]domain.Remark, 0, len(incomingRemarks))
	for _, r := range incomingRemarks {
		k := makeRemarkDupKey(r)
		if remarkBudget[k] > 0 {
			remarkBudget[k]--
			duplicateCount++
			continue
		}
		uniqueRemarks = append(uniqueRemarks, r)
	}
	return uniqueGrades, uniqueRemarks, duplicateCount
}

// ReadCSVRaw decodes and parses a CSV/TSV file into raw headers and rows for the interactive column mapper.
func ReadCSVRaw(filename string) (CSVRawTable, error) {
	filename = ExpandUserPath(filename)
	if filename == "" {
		return CSVRawTable{}, fmt.Errorf("CSV file path is required")
	}
	rawBytes, err := os.ReadFile(filename)
	if err != nil {
		return CSVRawTable{}, err
	}
	raw, encoding := decodeCSVBytes(rawBytes)
	raw, explicitDelim, hasSepDir := extractExcelSepDirective(raw)

	delim := explicitDelim
	if !hasSepDir {
		delim = detectCSVDelimiter(raw)
	}

	reader := csv.NewReader(bytes.NewReader(raw))
	reader.Comma = delim
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	records, err := reader.ReadAll()
	if err != nil {
		return CSVRawTable{}, fmt.Errorf("invalid CSV: %w", err)
	}
	if len(records) == 0 {
		return CSVRawTable{}, fmt.Errorf("CSV file is empty")
	}

	return CSVRawTable{
		Path:     filename,
		Encoding: encoding,
		Delim:    delim,
		Headers:  records[0],
		Rows:     records,
	}, nil
}

// PreviewImport parses filename (.json, .csv, or .ics) without mutating current and computes a detailed diff preview.
func PreviewImport(current *domain.Diary, filename string, defaultPeriod int, weightForCategory func(string) float64, now time.Time) (*ImportPreview, error) {
	filename = ExpandUserPath(filename)
	if filename == "" {
		return nil, fmt.Errorf("import file path is required")
	}
	if now.IsZero() {
		now = time.Now()
	}

	existingSubj := make(map[string]struct{})
	scale := domain.Scale5
	periodMode := domain.PeriodModeQuarters
	activeYear := ""
	if current != nil {
		yc := current.ActiveYearConfig()
		scale = yc.GradingScale
		periodMode = yc.PeriodMode
		activeYear = yc.Year
		for _, s := range current.UniqueSubjects() {
			existingSubj[s] = struct{}{}
		}
	}

	ext := strings.ToLower(filepath.Ext(filename))

	if ext == ".ics" {
		rawRes, err := ImportICS(filename)
		if err != nil {
			return nil, err
		}
		uniq, lessonDups, totalDups := DeduplicateICSAgainstDiary(current, rawRes)

		newSubjSet := make(map[string]struct{})
		addSubj := func(s string) {
			if s == "" {
				return
			}
			if _, ok := existingSubj[s]; !ok {
				newSubjSet[s] = struct{}{}
			}
		}
		for _, l := range uniq.Lessons {
			addSubj(l.Subject)
		}
		for _, ex := range uniq.Exams {
			addSubj(ex.Subject)
		}
		for _, h := range uniq.Homeworks {
			addSubj(h.Subject)
		}
		newSubjects := make([]string, 0, len(newSubjSet))
		for s := range newSubjSet {
			newSubjects = append(newSubjects, s)
		}
		slices.Sort(newSubjects)

		return &ImportPreview{
			Path:           filename,
			Kind:           ImportKindICS,
			ICSLessons:     uniq.Lessons,
			ICSBells:       uniq.Bells,
			ICSExams:       uniq.Exams,
			ICSHW:          uniq.Homeworks,
			ICSLessonDups:  lessonDups,
			DuplicateCount: totalDups,
			SkipDuplicates: true,
			SkippedRows:    uniq.SkippedRows,
			Diff: domain.DiaryDiff{
				LessonsDelta: len(uniq.Lessons),
				BellsDelta:   len(uniq.Bells),
				ExamsDelta:   len(uniq.Exams),
				HWDelta:      len(uniq.Homeworks),
			},
			NewSubjects: newSubjects,
		}, nil
	}

	if ext == ".csv" {
		res, err := ImportGradesCSVDetailed(filename, scale, periodMode, defaultPeriod, weightForCategory, now)
		if err != nil {
			return nil, err
		}
		return buildCSVPreview(current, activeYear, existingSubj, filename, res), nil
	}

	imported, err := ImportJSON(filename)
	if err != nil {
		return nil, err
	}

	newSubjects := make([]string, 0)
	for _, s := range imported.UniqueSubjects() {
		if _, ok := existingSubj[s]; !ok {
			newSubjects = append(newSubjects, s)
		}
	}

	var oldT, newT [3]float64
	threshChanged := false
	if current != nil {
		oldT = current.ActiveYearConfig().Thresholds
		newT = imported.ActiveYearConfig().Thresholds
		threshChanged = oldT != newT
	}

	return &ImportPreview{
		Path:              filename,
		Kind:              ImportKindJSON,
		ImportedDiary:     imported,
		Diff:              domain.DiffDiaries(current, imported),
		NewSubjects:       newSubjects,
		ThresholdsChanged: threshChanged,
		OldThresholds:     oldT,
		NewThresholds:     newT,
	}, nil
}

// PreviewCSVWithMapping builds an ImportPreview from a user-specified CSVColumnMapping (Part IV.4).
func PreviewCSVWithMapping(current *domain.Diary, filename string, defaultPeriod int, mapping CSVColumnMapping, weightForCategory func(string) float64, now time.Time) (*ImportPreview, error) {
	if now.IsZero() {
		now = time.Now()
	}
	existingSubj := make(map[string]struct{})
	scale := domain.Scale5
	periodMode := domain.PeriodModeQuarters
	activeYear := ""
	if current != nil {
		yc := current.ActiveYearConfig()
		scale = yc.GradingScale
		periodMode = yc.PeriodMode
		activeYear = yc.Year
		for _, s := range current.UniqueSubjects() {
			existingSubj[s] = struct{}{}
		}
	}
	res, err := ImportGradesCSVWithMapping(filename, scale, periodMode, defaultPeriod, mapping, weightForCategory, now)
	if err != nil {
		return nil, err
	}
	return buildCSVPreview(current, activeYear, existingSubj, ExpandUserPath(filename), res), nil
}

func buildCSVPreview(current *domain.Diary, activeYear string, existingSubj map[string]struct{}, filename string, res CSVImportResult) *ImportPreview {
	uniqGrades, uniqRemarks, dups := DeduplicateAgainstDiary(current, activeYear, res.Grades, res.Remarks)

	newSubjSet := make(map[string]struct{})
	for _, g := range res.Grades {
		if _, ok := existingSubj[g.Subject]; !ok && g.Subject != "" {
			newSubjSet[g.Subject] = struct{}{}
		}
	}
	for _, r := range res.Remarks {
		if _, ok := existingSubj[r.Subject]; !ok && r.Subject != "" {
			newSubjSet[r.Subject] = struct{}{}
		}
	}
	newSubjects := make([]string, 0, len(newSubjSet))
	for s := range newSubjSet {
		newSubjects = append(newSubjects, s)
	}
	slices.Sort(newSubjects)

	return &ImportPreview{
		Path:           filename,
		Kind:           ImportKindCSV,
		PortalProfile:  res.PortalProfile,
		Encoding:       res.Encoding,
		CSVGrades:      res.Grades,
		CSVRemarks:     res.Remarks,
		UniqueGrades:   uniqGrades,
		UniqueRemarks:  uniqRemarks,
		DuplicateCount: dups,
		SkipDuplicates: true,
		SkippedRows:    res.SkippedRows,
		Diff: domain.DiaryDiff{
			GradesDelta:  len(uniqGrades),
			RemarksDelta: len(uniqRemarks),
		},
		NewSubjects: newSubjects,
	}
}

func looksLikeUnrecognizedHeader(rows [][]string, gradingScale string) bool {
	if len(rows) < 2 {
		return false
	}
	rowHasData := func(r []string) bool {
		for _, cell := range r {
			c := strings.TrimSpace(cell)
			if c == "" {
				continue
			}
			if _, ok := parseFlexibleDate(c, false); ok {
				return true
			}
			if isCSVRemarkToken(c) {
				return true
			}
			if _, ok := domain.ParseGradeValue(c, gradingScale); ok {
				return true
			}
		}
		return false
	}
	return !rowHasData(rows[0]) && rowHasData(rows[1])
}

// ImportGradesCSVDetailed parses numeric/fractional grades (validated against gradingScale) and remarks (!)
// from ediary, Dnevnik.ru, MESH, ElJur, NetCity, Google Sheets, or generic CSV/TSV files.
func ImportGradesCSVDetailed(filename, gradingScale, periodMode string, defaultPeriod int, weightForCategory func(string) float64, now time.Time) (CSVImportResult, error) {
	tbl, err := ReadCSVRaw(filename)
	if err != nil {
		return CSVImportResult{}, err
	}
	cols, portal, hasHeader := detectCSVHeaderAndPortal(tbl.Headers, tbl.Delim)
	if !hasHeader {
		if looksLikeUnrecognizedHeader(tbl.Rows, gradingScale) {
			return CSVImportResult{}, ErrCSVNeedsMapping
		}
		cols = inferHeaderlessColumns(tbl.Headers)
		portal = PortalGeneric
	}
	cols.HasHeader = hasHeader
	res, err := parseCSVRecords(tbl.Rows, tbl.Encoding, portal, cols, gradingScale, periodMode, defaultPeriod, weightForCategory, now)
	if err != nil && !hasHeader {
		return CSVImportResult{}, fmt.Errorf("%w: %v", ErrCSVNeedsMapping, err)
	}
	return res, err
}

// ImportGradesCSVWithMapping parses a CSV file using an explicit user-chosen column mapping.
func ImportGradesCSVWithMapping(filename, gradingScale, periodMode string, defaultPeriod int, mapping CSVColumnMapping, weightForCategory func(string) float64, now time.Time) (CSVImportResult, error) {
	if mapping.Subject < 0 || mapping.Value < 0 {
		return CSVImportResult{}, fmt.Errorf("CSV column mapping requires both Subject and Grade columns")
	}
	tbl, err := ReadCSVRaw(filename)
	if err != nil {
		return CSVImportResult{}, err
	}
	return parseCSVRecords(tbl.Rows, tbl.Encoding, PortalGeneric, mapping, gradingScale, periodMode, defaultPeriod, weightForCategory, now)
}

func parseCSVRecords(
	records [][]string,
	encoding, portal string,
	cols CSVColumnMapping,
	gradingScale, periodMode string,
	defaultPeriod int,
	weightForCategory func(string) float64,
	now time.Time,
) (CSVImportResult, error) {
	if weightForCategory == nil {
		weightForCategory = domain.DefaultWeightForCategory
	}
	if now.IsZero() {
		now = time.Now()
	}

	startRow := 0
	if cols.HasHeader {
		startRow = 1
	}

	// Column-level heuristic for slash dates: if any row has first <= 12 && second > 12 (e.g. 05/28/2026),
	// treat ambiguous slash dates in this file as US MM/DD/YYYY (Bug #6B fix).
	preferUSDates := detectUSSlashDates(records[startRow:], cols.Date)

	maxPeriod := domain.PeriodCount(periodMode)
	if defaultPeriod < 0 || defaultPeriod > maxPeriod {
		defaultPeriod = 0
	}

	grades := make([]domain.Grade, 0, max(0, len(records)-startRow))
	remarks := make([]domain.Remark, 0)
	skipped := 0

	for _, row := range records[startRow:] {
		if isBlankCSVRow(row) {
			continue
		}

		subj := cellAt(row, cols.Subject)
		valStr := cellAt(row, cols.Value)
		if subj == "" || valStr == "" {
			skipped++
			continue
		}

		gradeDate := now
		if dateStr := cellAt(row, cols.Date); dateStr != "" {
			parsed, ok := parseFlexibleDate(dateStr, preferUSDates)
			if !ok {
				skipped++
				continue
			}
			gradeDate = parsed
		}

		period := defaultPeriod
		if period <= 0 {
			period = domain.DefaultPeriod(gradeDate, periodMode)
		}
		if pStr := cellAt(row, cols.Period); pStr != "" {
			parsedP, okP := parseFlexiblePeriod(pStr, maxPeriod)
			if !okP {
				skipped++
				continue
			}
			period = parsedP
		}

		if isCSVRemarkToken(valStr) {
			resolved := parseCSVResolved(cellAt(row, cols.Draft))
			remarks = append(remarks, domain.Remark{
				Subject:  subj,
				Period:   period,
				Text:     cellAt(row, cols.Comment),
				Resolved: resolved,
				Date:     gradeDate,
			})
			continue
		}

		val100, okVal := domain.ParseGradeValue(valStr, gradingScale)
		if !okVal {
			skipped++
			continue
		}

		cat := domain.NormalizeGradeCategory(cellAt(row, cols.Category))
		weight := 1.0
		if wStr := cellAt(row, cols.Weight); wStr != "" {
			w, ok := parseCSVWeight(wStr)
			if !ok {
				skipped++
				continue
			}
			weight = w
		} else if cat != domain.GradeCatNone {
			if defW := weightForCategory(cat); defW > 0 {
				weight = defW
			}
		}

		draft := false
		if dStr := cellAt(row, cols.Draft); dStr != "" {
			draft = parseCSVBool(dStr)
		}

		grades = append(grades, domain.Grade{
			Subject:  subj,
			Value100: val100,
			Weight:   domain.NormalizeWeight(weight),
			Period:   period,
			Category: cat,
			Comment:  cellAt(row, cols.Comment),
			Draft:    draft,
			Date:     gradeDate,
		})
	}

	if len(grades) == 0 && len(remarks) == 0 {
		return CSVImportResult{}, fmt.Errorf("no valid grades or remarks found in CSV (skipped %d rows)", skipped)
	}
	return CSVImportResult{
		PortalProfile: portal,
		Encoding:      encoding,
		Grades:        grades,
		Remarks:       remarks,
		SkippedRows:   skipped,
	}, nil
}

func isCSVRemarkToken(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "!", "remark", "замечание":
		return true
	default:
		return false
	}
}

func parseCSVResolved(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "resolved", "[resolved]", "закрыто", "[закрыто]", "done", "✓",
		"1", "true", "yes", "y", "да", "д", "+":
		return true
	default:
		return false
	}
}

// detectCSVDelimiter inspects up to 5 non-empty lines ignoring delimiters inside double-quoted fields (Bug #6A fix).
func detectCSVDelimiter(data []byte) rune {
	var tabs, semis, commas int
	inspected := 0
	for _, line := range bytes.Split(data, []byte("\n")) {
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			continue
		}
		inQuotes := false
		for i := 0; i < len(trimmed); i++ {
			b := trimmed[i]
			if b == '"' {
				if inQuotes && i+1 < len(trimmed) && trimmed[i+1] == '"' {
					i++ // escaped quote ""
					continue
				}
				inQuotes = !inQuotes
				continue
			}
			if inQuotes {
				continue
			}
			switch b {
			case '\t':
				tabs++
			case ';':
				semis++
			case ',':
				commas++
			}
		}
		inspected++
		if inspected >= 5 {
			break
		}
	}
	if tabs >= semis && tabs >= commas && tabs > 0 {
		return '\t'
	}
	if semis > commas {
		return ';'
	}
	return ','
}

func detectCSVHeaderAndPortal(row []string, delim rune) (CSVColumnMapping, string, bool) {
	m := DefaultUnmappedCSV(true)
	normalized := make([]string, len(row))
	for i, cell := range row {
		key := strings.ToLower(strings.TrimSpace(cell))
		normalized[i] = key
		switch key {
		case "date", "дата", "дата урока", "дата выставления", "date of lesson":
			m.Date = i
		case "period", "per", "quarter", "qtr", "term", "trimester", "semester",
			"период", "пер.", "четверть", "четв", "триместр", "семестр", "полугодие", "учебный период":
			m.Period = i
		case "subject", "course", "discipline", "предмет", "дисциплина", "учебный предмет":
			m.Subject = i
		case "grade", "value", "mark", "score", "оценка", "балл", "отметка":
			m.Value = i
		case "weight", "coef", "coefficient", "вес", "вес оценки", "коэффициент", "×":
			m.Weight = i
		case "comment", "comments", "note", "notes", "topic", "комментарий", "комментарий к оценке", "заметка", "тема урока", "тема":
			m.Comment = i
		case "draft", "forecast", "status", "черновик", "прогноз", "статус":
			m.Draft = i
		case "category", "cat", "type", "work", "work type", "форма контроля", "вид работы", "тип работы", "категория", "тип":
			m.Category = i
		}
	}

	if m.Subject < 0 || m.Value < 0 {
		m.HasHeader = false
		return m, PortalGeneric, false
	}

	joined := strings.Join(normalized, "|")
	portal := PortalGeneric
	switch {
	case strings.Contains(joined, "форма контроля") || strings.Contains(joined, "комментарий к оценке"):
		portal = PortalMesh
	case strings.Contains(joined, "дата выставления") || strings.Contains(joined, "коэффициент"):
		portal = PortalEljur
	case strings.Contains(joined, "учебный предмет") || strings.Contains(joined, "учебный период"):
		portal = PortalNetCity
	case strings.Contains(joined, "вид работы") || strings.Contains(joined, "отметка") || strings.Contains(joined, "вес оценки"):
		portal = PortalDnevnikRu
	case m.Draft >= 0 && m.Category >= 0:
		portal = PortalEdiary
	case delim == '\t' || strings.Contains(joined, "score") || strings.Contains(joined, "course"):
		portal = PortalGoogleSheets
	}
	return m, portal, true
}

func inferHeaderlessColumns(firstRow []string) CSVColumnMapping {
	if len(firstRow) >= 4 {
		if _, ok := parseFlexibleDate(cellAt(firstRow, 0), false); ok {
			return CSVColumnMapping{HasHeader: false, Date: 0, Period: 1, Subject: 2, Value: 3, Weight: 4, Comment: 5, Draft: 6, Category: 7}
		}
	}
	return CSVColumnMapping{HasHeader: false, Date: -1, Period: -1, Subject: 0, Value: 1, Weight: 2, Comment: 3, Draft: 4, Category: 5}
}

func detectUSSlashDates(rows [][]string, dateCol int) bool {
	if dateCol < 0 {
		return false
	}
	usVotes, euVotes := 0, 0
	for _, r := range rows {
		raw := strings.TrimSpace(cellAt(r, dateCol))
		if raw == "" {
			continue
		}
		if sp := strings.IndexByte(raw, ' '); sp > 0 {
			raw = raw[:sp]
		}
		parts := strings.Split(raw, "/")
		if len(parts) != 3 || len(parts[0]) == 4 {
			continue
		}
		a, errA := strconv.Atoi(parts[0])
		b, errB := strconv.Atoi(parts[1])
		if errA != nil || errB != nil {
			continue
		}
		if a <= 12 && b > 12 {
			usVotes++
		} else if a > 12 && b <= 12 {
			euVotes++
		}
	}
	return usVotes > 0 && usVotes >= euVotes
}

func parseFlexiblePeriod(raw string, maxPeriod int) (int, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0, false
	}
	for _, word := range []string{
		"полугодие", "полуг", "п/г",
		"четверть", "триместр", "семестр", "четв",
		"quarter", "trimester", "semester", "term", "period",
	} {
		s = strings.ReplaceAll(s, word, " ")
	}
	for _, field := range strings.Fields(s) {
		tok := strings.Trim(field, ".-#№")
		for _, pref := range []string{"q", "t", "s", "p", "ч", "т", "с"} {
			if strings.HasPrefix(tok, pref) && len(tok) > len(pref) {
				tok = strings.TrimLeft(tok[len(pref):], ".-#№")
				break
			}
		}
		for _, suf := range []string{"st", "nd", "rd", "th", "-ое", "-ая", "-я", "-й", "-е", "ое", "ая", "я", "й", "е"} {
			if strings.HasSuffix(tok, suf) && len(tok) > len(suf) {
				tok = strings.TrimSuffix(tok, suf)
				break
			}
		}
		tok = strings.Trim(tok, ".-#№")
		if tok == "" {
			continue
		}

		var p int
		switch tok {
		case "i":
			p = 1
		case "ii":
			p = 2
		case "iii":
			p = 3
		case "iv":
			p = 4
		default:
			n, err := strconv.Atoi(tok)
			if err != nil {
				continue
			}
			p = n
		}
		if p >= 1 && p <= maxPeriod {
			return p, true
		}
		return 0, false
	}
	return 0, false
}

func parseCSVWeight(s string) (float64, bool) {
	cleaned := strings.TrimLeft(strings.TrimSpace(s), "×xXхХ* ")
	cleaned = strings.ReplaceAll(strings.TrimSpace(cleaned), ",", ".")
	w, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || math.IsNaN(w) || math.IsInf(w, 0) || w < domain.MinWeight || w > domain.MaxWeight {
		return 0, false
	}
	return domain.NormalizeWeight(w), true
}

func parseCSVBool(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "y", "да", "д", "draft", "черновик", "~", "+":
		return true
	default:
		return false
	}
}

func parseFlexibleDate(s string, preferUS bool) (time.Time, bool) {
	s = strings.TrimSpace(s)
	common := []string{
		"2006-01-02",
		"2006-01-02 15:04",
		"2006-01-02 15:04:05",
		"02.01.2006",
		"02.01.2006 15:04",
		"02.01.2006 15:04:05",
		"2.1.2006",
		"2.1.2006 15:04",
		"02.01.06",
		"2.1.06",
		"2006/01/02",
		"2006/01/02 15:04",
		time.RFC3339,
	}
	euSlash := []string{
		"02/01/2006",
		"02/01/2006 15:04",
		"2/1/2006",
		"02/01/06",
		"2/1/06",
	}
	usSlash := []string{
		"01/02/2006",
		"01/02/2006 15:04",
		"1/2/2006",
		"01/02/06",
		"1/2/06",
	}

	layouts := make([]string, 0, len(common)+len(euSlash)+len(usSlash))
	layouts = append(layouts, common...)
	if preferUS {
		layouts = append(layouts, usSlash...)
		layouts = append(layouts, euSlash...)
	} else {
		layouts = append(layouts, euSlash...)
		layouts = append(layouts, usSlash...)
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func cellAt(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

func isBlankCSVRow(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}
