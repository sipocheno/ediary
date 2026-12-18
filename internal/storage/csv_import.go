package storage

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"ediary/internal/domain"
)

type csvColMap struct {
	date    int
	quarter int
	subject int
	value   int
	weight  int
	comment int
}

// ImportGradesCSV parses grades from a CSV file supporting UTF-8 BOM, comma or semicolon delimiters,
// English/Russian headers, and headerless exports. Returns parsed grades and skipped invalid row count.
func ImportGradesCSV(filename string) ([]domain.Grade, int, error) {
	filename = strings.TrimSpace(filename)
	if filename == "" {
		return nil, 0, fmt.Errorf("CSV file path is required")
	}

	raw, err := os.ReadFile(filename)
	if err != nil {
		return nil, 0, err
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
		return nil, 0, fmt.Errorf("invalid CSV: %w", err)
	}
	if len(records) == 0 {
		return nil, 0, fmt.Errorf("CSV file is empty")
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
	skipped := 0

	for _, row := range records[startRow:] {
		if isBlankCSVRow(row) {
			continue
		}

		subj := cellAt(row, cols.subject)
		valStr := cellAt(row, cols.value)
		val, errVal := strconv.Atoi(valStr)
		if subj == "" || errVal != nil || val < 1 || val > 5 {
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

		weight := 1
		if wStr := cellAt(row, cols.weight); wStr != "" {
			cleaned := strings.TrimLeft(wStr, "×xX* ")
			w, errW := strconv.Atoi(strings.TrimSpace(cleaned))
			if errW != nil || w < 1 || w > 3 {
				skipped++
				continue
			}
			weight = w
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

		grades = append(grades, domain.Grade{
			Subject: subj,
			Value:   val,
			Weight:  weight,
			Quarter: quarter,
			Comment: cellAt(row, cols.comment),
			Date:    gradeDate,
		})
	}

	if len(grades) == 0 {
		return nil, skipped, fmt.Errorf("no valid grades found in CSV (skipped %d rows)", skipped)
	}
	return grades, skipped, nil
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
	m := csvColMap{date: -1, quarter: -1, subject: -1, value: -1, weight: -1, comment: -1}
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
		}
	}
	if m.subject >= 0 && m.value >= 0 {
		return m, true
	}
	return m, false
}

func inferHeaderlessColumns(firstRow []string) csvColMap {
	// Standard ediary CSV export order: Date, Quarter, Subject, Grade, Weight, Comment.
	if len(firstRow) >= 4 {
		if _, ok := parseFlexibleDate(cellAt(firstRow, 0)); ok {
			return csvColMap{date: 0, quarter: 1, subject: 2, value: 3, weight: 4, comment: 5}
		}
	}
	// Minimal order: Subject, Grade, [Weight], [Comment].
	return csvColMap{date: -1, quarter: -1, subject: 0, value: 1, weight: 2, comment: 3}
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
