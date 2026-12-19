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

	"ediary/internal/domain"
)

const (
	ImportKindJSON = "json"
	ImportKindCSV  = "csv"
)

// ImportPreview summarizes all changes that applying a JSON or CSV import would make
// so the user can inspect new subjects, counts, skipped rows, and threshold conflicts first.
type ImportPreview struct {
	Path              string
	Kind              string // ImportKindJSON or ImportKindCSV
	ImportedDiary     *domain.Diary
	CSVGrades         []domain.Grade
	CSVRemarks        []domain.Remark
	GradesToAdd       int
	RemarksToAdd      int
	SkippedRows       int
	Diff              domain.DiaryDiff
	NewSubjects       []string
	ThresholdsChanged bool
	OldThresholds     [3]float64
	NewThresholds     [3]float64
}

// PreviewImport parses filename (.json or .csv) without mutating current and computes a detailed diff preview.
func PreviewImport(current *domain.Diary, filename string) (*ImportPreview, error) {
	filename = ExpandUserPath(filename)
	if filename == "" {
		return nil, fmt.Errorf("import file path is required")
	}

	existingSubj := make(map[string]struct{})
	if current != nil {
		for _, s := range current.UniqueSubjects() {
			existingSubj[s] = struct{}{}
		}
	}

	if strings.EqualFold(filepath.Ext(filename), ".csv") {
		grades, remarks, skipped, err := ImportGradesCSV(filename)
		if err != nil {
			return nil, err
		}

		newSubjSet := make(map[string]struct{})
		for _, g := range grades {
			if _, ok := existingSubj[g.Subject]; !ok && g.Subject != "" {
				newSubjSet[g.Subject] = struct{}{}
			}
		}
		for _, r := range remarks {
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
			Path:         filename,
			Kind:         ImportKindCSV,
			CSVGrades:    grades,
			CSVRemarks:   remarks,
			GradesToAdd:  len(grades),
			RemarksToAdd: len(remarks),
			SkippedRows:  skipped,
			Diff: domain.DiaryDiff{
				GradesDelta:  len(grades),
				RemarksDelta: len(remarks),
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
		oldT = [3]float64{current.Settings.Threshold3, current.Settings.Threshold4, current.Settings.Threshold5}
		newT = [3]float64{imported.Settings.Threshold3, imported.Settings.Threshold4, imported.Settings.Threshold5}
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
	quarter  int
	subject  int
	value    int
	weight   int
	comment  int
	draft    int
	category int
}

// ImportGradesCSV parses numeric grades and standalone remarks (!) from a CSV file supporting UTF-8 BOM,
// comma or semicolon delimiters, fractional weights (0.1..10.0), categories, draft/resolved flags, and EN/RU headers.
func ImportGradesCSV(filename string) ([]domain.Grade, []domain.Remark, int, error) {
	filename = ExpandUserPath(filename)
	if filename == "" {
		return nil, nil, 0, fmt.Errorf("CSV file path is required")
	}

	raw, err := os.ReadFile(filename)
	if err != nil {
		return nil, nil, 0, err
	}
	// Strip UTF-8 BOM written by Excel, Numbers, or ediary's own CSV exporter.
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})

	comma := detectCSVDelimiter(raw)
	reader := csv.NewReader(bytes.NewReader(raw))
	reader.Comma = comma
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	records, err := reader.ReadAll()
	if err != nil {
		return nil, nil, 0, fmt.Errorf("invalid CSV: %w", err)
	}
	if len(records) == 0 {
		return nil, nil, 0, fmt.Errorf("CSV file is empty")
	}

	cols, hasHeader := detectCSVHeader(records[0])
	startRow := 0
	if hasHeader {
		startRow = 1
	} else {
		cols = inferHeaderlessColumns(records[0])
	}

	now := time.Now()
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

		quarter := domain.DefaultQuarter(gradeDate)
		if qStr := cellAt(row, cols.quarter); qStr != "" {
			cleaned := strings.TrimLeft(qStr, "QqЧч ")
			q, errQ := strconv.Atoi(strings.TrimSpace(cleaned))
			if errQ != nil || q < 1 || q > 4 {
				skipped++
				continue
			}
			quarter = q
		}

		if isCSVRemarkToken(valStr) {
			resolved := parseCSVResolved(cellAt(row, cols.draft))
			remarks = append(remarks, domain.Remark{
				Subject:  subj,
				Quarter:  quarter,
				Text:     cellAt(row, cols.comment),
				Resolved: resolved,
				Date:     gradeDate,
			})
			continue
		}

		val, errVal := strconv.Atoi(valStr)
		if errVal != nil || val < 1 || val > 5 {
			skipped++
			continue
		}

		weight := 1.0
		if wStr := cellAt(row, cols.weight); wStr != "" {
			w, ok := parseCSVWeight(wStr)
			if !ok {
				skipped++
				continue
			}
			weight = w
		}

		draft := false
		if dStr := cellAt(row, cols.draft); dStr != "" {
			draft = parseCSVBool(dStr)
		}

		grades = append(grades, domain.Grade{
			Subject:  subj,
			Value:    val,
			Weight:   domain.NormalizeWeight(weight),
			Quarter:  quarter,
			Category: domain.NormalizeGradeCategory(cellAt(row, cols.category)),
			Comment:  cellAt(row, cols.comment),
			Draft:    draft,
			Date:     gradeDate,
		})
	}

	if len(grades) == 0 && len(remarks) == 0 {
		return nil, nil, skipped, fmt.Errorf("no valid grades or remarks found in CSV (skipped %d rows)", skipped)
	}
	return grades, remarks, skipped, nil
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
		if bytes.Count(trimmed, []byte(";")) > bytes.Count(trimmed, []byte(",")) {
			return ';'
		}
		return ','
	}
	return ','
}

func detectCSVHeader(row []string) (csvColMap, bool) {
	m := csvColMap{date: -1, quarter: -1, subject: -1, value: -1, weight: -1, comment: -1, draft: -1, category: -1}
	for i, cell := range row {
		key := strings.ToLower(strings.TrimSpace(cell))
		switch key {
		case "date", "дата":
			m.date = i
		case "quarter", "qtr", "четверть", "четв":
			m.quarter = i
		case "subject", "предмет":
			m.subject = i
		case "grade", "value", "mark", "оценка", "балл":
			m.value = i
		case "weight", "вес", "×":
			m.weight = i
		case "comment", "comments", "note", "notes", "комментарий", "заметка":
			m.comment = i
		case "draft", "forecast", "status", "черновик", "прогноз", "статус":
			m.draft = i
		case "category", "cat", "type", "work", "категория", "тип":
			m.category = i
		}
	}
	if m.subject >= 0 && m.value >= 0 {
		return m, true
	}
	return m, false
}

func inferHeaderlessColumns(firstRow []string) csvColMap {
	if len(firstRow) >= 4 {
		if _, ok := parseFlexibleDate(cellAt(firstRow, 0)); ok {
			return csvColMap{date: 0, quarter: 1, subject: 2, value: 3, weight: 4, comment: 5, draft: 6, category: 7}
		}
	}
	return csvColMap{date: -1, quarter: -1, subject: 0, value: 1, weight: 2, comment: 3, draft: 4, category: 5}
}

func parseCSVWeight(s string) (float64, bool) {
	cleaned := strings.TrimLeft(strings.TrimSpace(s), "×xX* ")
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
		"02.01.2006",
		"2006/01/02",
		"02/01/2006",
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
