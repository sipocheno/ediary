package storage

import (
	"bytes"
	"encoding/csv"
	"fmt"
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
	lineStr := strings.TrimSpace(strings.TrimSuffix(string(firstLine), "\r"))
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

type gradeDupKey struct {
	date      string
	period    int
	subject   string
	value     int
	weight100 int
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
		value:     g.Value,
		weight100: domain.WeightHundredths(g.Weight),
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

// PreviewImport parses filename (.json, .csv, or .ics) without mutating current and computes a detailed diff preview.
func PreviewImport(current *domain.Diary, filename string, weightForCategory func(string) float64, now time.Time) (*ImportPreview, error) {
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
		res, err := ImportGradesCSVDetailed(filename, scale, periodMode, weightForCategory, now)
		if err != nil {
			return nil, err
		}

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
		}, nil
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

type csvColMap struct {
	date     int
	period   int
	subject  int
	value    int
	weight   int
	comment  int
	draft    int
	category int
}

// ImportGradesCSVDetailed parses numeric grades (validated against gradingScale) and remarks (!)
// from ediary, Dnevnik.ru, MESH, ElJur, NetCity, Google Sheets, or generic CSV/TSV files,
// handling Excel "sep=;" directives, 2-digit year dates, and Windows-1251 (CP1251) encoding.
// Rows missing an explicit date use now (defaulting to time.Now() if zero).
func ImportGradesCSVDetailed(filename, gradingScale, periodMode string, weightForCategory func(string) float64, now time.Time) (CSVImportResult, error) {
	filename = ExpandUserPath(filename)
	if filename == "" {
		return CSVImportResult{}, fmt.Errorf("CSV file path is required")
	}
	if weightForCategory == nil {
		weightForCategory = domain.DefaultWeightForCategory
	}
	if now.IsZero() {
		now = time.Now()
	}

	rawBytes, err := os.ReadFile(filename)
	if err != nil {
		return CSVImportResult{}, err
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
		return CSVImportResult{}, fmt.Errorf("invalid CSV: %w", err)
	}
	if len(records) == 0 {
		return CSVImportResult{}, fmt.Errorf("CSV file is empty")
	}

	cols, portal, hasHeader := detectCSVHeaderAndPortal(records[0], delim)
	startRow := 0
	if hasHeader {
		startRow = 1
	} else {
		cols = inferHeaderlessColumns(records[0])
		portal = PortalGeneric
	}

	maxPeriod := domain.PeriodCount(periodMode)
	grades := make([]domain.Grade, 0, len(records)-startRow)
	remarks := make([]domain.Remark, 0)
	skipped := 0

	for _, row := range records[startRow:] {
		if isBlankCSVRow(row) {
			continue
		}

		subj := cellAt(row, cols.subject)
		valStr := cellAt(row, cols.value)
		if subj == "" || valStr == "" {
			skipped++
			continue
		}

		gradeDate := now
		if dateStr := cellAt(row, cols.date); dateStr != "" {
			parsed, ok := parseFlexibleDate(dateStr)
			if !ok {
				skipped++
				continue
			}
			gradeDate = parsed
		}

		period := domain.DefaultPeriod(gradeDate, periodMode)
		if pStr := cellAt(row, cols.period); pStr != "" {
			parsedP, okP := parseFlexiblePeriod(pStr, maxPeriod)
			if !okP {
				skipped++
				continue
			}
			period = parsedP
		}

		if isCSVRemarkToken(valStr) {
			resolved := parseCSVResolved(cellAt(row, cols.draft))
			remarks = append(remarks, domain.Remark{
				Subject:  subj,
				Period:   period,
				Text:     cellAt(row, cols.comment),
				Resolved: resolved,
				Date:     gradeDate,
			})
			continue
		}

		val, okVal := domain.ParseGradeValue(valStr, gradingScale)
		if !okVal {
			skipped++
			continue
		}

		cat := domain.NormalizeGradeCategory(cellAt(row, cols.category))
		weight := 1.0
		if wStr := cellAt(row, cols.weight); wStr != "" {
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
		if dStr := cellAt(row, cols.draft); dStr != "" {
			draft = parseCSVBool(dStr)
		}

		grades = append(grades, domain.Grade{
			Subject:  subj,
			Value:    val,
			Weight:   domain.NormalizeWeight(weight),
			Period:   period,
			Category: cat,
			Comment:  cellAt(row, cols.comment),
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

func detectCSVDelimiter(data []byte) rune {
	for _, line := range bytes.Split(data, []byte("\n")) {
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			continue
		}
		tabs := bytes.Count(trimmed, []byte("\t"))
		semis := bytes.Count(trimmed, []byte(";"))
		commas := bytes.Count(trimmed, []byte(","))
		if tabs >= semis && tabs >= commas && tabs > 0 {
			return '\t'
		}
		if semis > commas {
			return ';'
		}
		return ','
	}
	return ','
}

func detectCSVHeaderAndPortal(row []string, delim rune) (csvColMap, string, bool) {
	m := csvColMap{date: -1, period: -1, subject: -1, value: -1, weight: -1, comment: -1, draft: -1, category: -1}
	normalized := make([]string, len(row))
	for i, cell := range row {
		key := strings.ToLower(strings.TrimSpace(cell))
		normalized[i] = key
		switch key {
		case "date", "дата", "дата урока", "дата выставления", "date of lesson":
			m.date = i
		case "period", "per", "quarter", "qtr", "term", "trimester", "semester",
			"период", "пер.", "четверть", "четв", "триместр", "семестр", "полугодие", "учебный период":
			m.period = i
		case "subject", "course", "discipline", "предмет", "дисциплина", "учебный предмет":
			m.subject = i
		case "grade", "value", "mark", "score", "оценка", "балл", "отметка":
			m.value = i
		case "weight", "coef", "coefficient", "вес", "вес оценки", "коэффициент", "×":
			m.weight = i
		case "comment", "comments", "note", "notes", "topic", "комментарий", "комментарий к оценке", "заметка", "тема урока", "тема":
			m.comment = i
		case "draft", "forecast", "status", "черновик", "прогноз", "статус":
			m.draft = i
		case "category", "cat", "type", "work", "work type", "форма контроля", "вид работы", "тип работы", "категория", "тип":
			m.category = i
		}
	}

	if m.subject < 0 || m.value < 0 {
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
	case m.draft >= 0 && m.category >= 0:
		portal = PortalEdiary
	case delim == '\t' || strings.Contains(joined, "score") || strings.Contains(joined, "course"):
		portal = PortalGoogleSheets
	}
	return m, portal, true
}

func inferHeaderlessColumns(firstRow []string) csvColMap {
	if len(firstRow) >= 4 {
		if _, ok := parseFlexibleDate(cellAt(firstRow, 0)); ok {
			return csvColMap{date: 0, period: 1, subject: 2, value: 3, weight: 4, comment: 5, draft: 6, category: 7}
		}
	}
	return csvColMap{date: -1, period: -1, subject: 0, value: 1, weight: 2, comment: 3, draft: 4, category: 5}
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
	if err != nil || w < domain.MinWeight || w > domain.MaxWeight {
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

func parseFlexibleDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	layouts := []string{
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
		"02/01/2006",
		"02/01/2006 15:04",
		"02/01/06",
		"2/1/06",
		time.RFC3339,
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
