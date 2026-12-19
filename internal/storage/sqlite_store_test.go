package storage

import (
	"archive/zip"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

func TestSQLiteRoundTripIncrementalSaveAndAllV4Entities(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "diary.db")
	st, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	defer st.Close()

	d, err := st.Load()
	if err != nil {
		t.Fatalf("Load initial demo diary: %v", err)
	}

	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d.Settings.PeriodMode = domain.PeriodModeTrimesters
	d.Settings.ApplyGradingScale(domain.Scale10)
	d.Settings.LessonDurationMin = 50
	d.Settings.Notifications = false
	d.AddAcademicYear("2027/2028", false)
	d.UpsertBellSlot(8, "15:10", "16:00")
	hwID := d.AddHomeworkWithRecurrence("Physics", "Weekly problems", "2026-12-22", true, domain.RecurrenceWeekly)
	d.AddSubtask(hwID, "Read chapter")
	s2, _ := d.AddSubtask(hwID, "Solve 1–5")
	d.ToggleSubtask(hwID, s2)
	d.AddGradeWithCategory("Physics", 9, 2.0, 2, domain.GradeCatTest, "Unit test", now, false)
	d.FreezePeriod(2, now)

	if err := st.Save(d); err != nil {
		t.Fatalf("incremental Save failed: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close DB: %v", err)
	}

	st2, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("reopen SQLite: %v", err)
	}
	defer st2.Close()

	loaded, err := st2.Load()
	if err != nil {
		t.Fatalf("reload diary: %v", err)
	}
	if loaded.Settings.GradingScale != domain.Scale10 ||
		loaded.Settings.PeriodMode != domain.PeriodModeTrimesters ||
		loaded.Settings.LessonDurationMin != 50 ||
		loaded.Settings.Notifications {
		t.Fatalf("settings round-trip mismatch: %+v", loaded.Settings)
	}
	if len(loaded.BellSchedule) != 8 || loaded.BellSchedule[7].EndTime != "16:00" {
		t.Fatalf("bell_schedule round-trip mismatch: %+v", loaded.BellSchedule)
	}
	hw, ok := loaded.GetHomeworkByID(hwID)
	if !ok || hw.Recurrence != domain.RecurrenceWeekly || len(hw.Subtasks) != 2 || !hw.Subtasks[1].Done {
		t.Fatalf("homework subtasks/recurrence round-trip mismatch: %+v", hw)
	}
	if _, ok := loaded.GetPeriodSnapshot(2); !ok {
		t.Fatalf("period snapshot round-trip failed")
	}
	if len(loaded.AcademicYears()) < 3 {
		t.Fatalf("expected >=3 academic years after reload, got %v", loaded.AcademicYears())
	}
}

func TestSQLiteCorruptedAndUnsupportedSchemaErrors(t *testing.T) {
	dir := t.TempDir()

	// 1. Corrupt binary file triggers ErrDatabaseCorrupted.
	corruptPath := filepath.Join(dir, "corrupt.db")
	if err := os.WriteFile(corruptPath, []byte("not a valid sqlite database header!!!"), 0644); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}
	if _, err := OpenSQLite(corruptPath, "en"); !errors.Is(err, ErrDatabaseCorrupted) {
		t.Fatalf("expected ErrDatabaseCorrupted, got %v", err)
	}

	quarantined, err := QuarantineCorrupted(corruptPath)
	if err != nil || !FileExists(quarantined) || FileExists(corruptPath) {
		t.Fatalf("QuarantineCorrupted failed: path=%q err=%v", quarantined, err)
	}

	// 2. Old schema (user_version = 4) triggers ErrUnsupportedSchema (zero legacy policy).
	oldPath := filepath.Join(dir, "old_v4.db")
	rawDB, err := sql.Open("sqlite", oldPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	if _, err := rawDB.Exec(`CREATE TABLE dummy(id INT); PRAGMA user_version = 4;`); err != nil {
		t.Fatalf("stamp old schema: %v", err)
	}
	_ = rawDB.Close()

	if _, err := OpenSQLite(oldPath, "en"); !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("expected ErrUnsupportedSchema for user_version=4, got %v", err)
	}
}

func TestCSVPortalDetectionDeduplicationAndScales(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings())
	d.AddGrade("Математика", 5, 2.0, 2, "Контрольная", time.Date(2026, 12, 10, 0, 0, 0, 0, time.Local), false)

	// MESH-style semicolon CSV with Roman period, decimal comma, duplicate row, and two genuine identical rows.
	meshCSV := filepath.Join(dir, "mesh.csv")
	content := "\xEF\xBB\xBFДата;Период;Предмет;Оценка;Вес;Форма контроля;Комментарий к оценке\n" +
		"10.12.2026;II четверть;Математика;5;2,0;Контрольная;Контрольная\n" + // exact duplicate of existing
		"11.12.2026;2;Физика;4;1,5;Самостоятельная;Механика\n" +
		"11.12.2026;2;Физика;4;1,5;Самостоятельная;Механика\n" + // second genuine identical mark on same day
		"12.12.2026;2;Физика;!;;;Забыл тетрадь\n"
	if err := os.WriteFile(meshCSV, []byte(content), 0644); err != nil {
		t.Fatalf("write mesh CSV: %v", err)
	}

	preview, err := PreviewImport(d, meshCSV)
	if err != nil {
		t.Fatalf("PreviewImport MESH CSV failed: %v", err)
	}
	if preview.PortalProfile != PortalMesh {
		t.Fatalf("expected PortalMesh, got %q", preview.PortalProfile)
	}
	if preview.DuplicateCount != 1 {
		t.Fatalf("expected 1 duplicate (count-based), got %d", preview.DuplicateCount)
	}
	if len(preview.EffectiveGrades()) != 2 || len(preview.EffectiveRemarks()) != 1 {
		t.Fatalf("expected 2 unique grades (preserving both identical Physics rows) + 1 remark, got %d / %d",
			len(preview.EffectiveGrades()), len(preview.EffectiveRemarks()))
	}
	if preview.EffectiveGrades()[0].Category != domain.GradeCatQuiz {
		t.Fatalf("expected normalized category 'quiz', got %q", preview.EffectiveGrades()[0].Category)
	}

	// Verify GPA4 letter scale import & Google Sheets tab-delimited detection.
	cfgGPA := domain.DefaultSettings()
	cfgGPA.ApplyGradingScale(domain.ScaleGPA4)
	dGPA := domain.NewEmptyDiary("Alex", cfgGPA)
	sheetsTSV := filepath.Join(dir, "sheets.csv")
	tsvContent := "Date\tPeriod\tCourse\tScore\tWeight\tNotes\n2026-12-15\t2\tCS\tA\t2\tFinal\n"
	if err := os.WriteFile(sheetsTSV, []byte(tsvContent), 0644); err != nil {
		t.Fatalf("write TSV: %v", err)
	}
	prevGPA, err := PreviewImport(dGPA, sheetsTSV)
	if err != nil {
		t.Fatalf("PreviewImport GPA4 TSV failed: %v", err)
	}
	if prevGPA.PortalProfile != PortalGoogleSheets || len(prevGPA.EffectiveGrades()) != 1 || prevGPA.EffectiveGrades()[0].Value != 4 {
		t.Fatalf("unexpected GPA4 TSV import result: portal=%q grades=%+v", prevGPA.PortalProfile, prevGPA.EffectiveGrades())
	}

	_ = now
}

func TestExportsHTMLSVGBellsICSAndZIPBundle(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local) // Monday 09:00 -> in class!
	d := domain.NewDemoDiary("en")
	d.UpsertBellSlot(1, "08:30", "09:20") // custom 50-min first lesson
	tr := i18n.Get("en")

	// ICS must use BellSchedule end time (09:20) rather than hardcoded 45 min (09:15).
	icsPath := filepath.Join(dir, "schedule.ics")
	if _, err := ExportAt(d, 0, icsPath, false, now, tr); err != nil {
		t.Fatalf("export ICS failed: %v", err)
	}
	icsRaw, _ := os.ReadFile(icsPath)
	if !strings.Contains(string(icsRaw), "T092000") {
		t.Fatalf("expected ICS DTEND 09:20 from BellSchedule, got:\n%s", string(icsRaw))
	}

	// HTML report must contain inline SVG charts.
	htmlPath := filepath.Join(dir, "report.html")
	if _, err := ExportAt(d, 0, htmlPath, false, now, tr); err != nil {
		t.Fatalf("export HTML failed: %v", err)
	}
	htmlRaw, _ := os.ReadFile(htmlPath)
	if !strings.Contains(string(htmlRaw), "<svg") || !strings.Contains(string(htmlRaw), d.ActiveYear()) {
		t.Fatalf("HTML report missing SVG or active academic year")
	}

	// ZIP bundle must contain all 5 files.
	zipPath := filepath.Join(dir, "bundle.zip")
	if _, err := ExportAt(d, 0, zipPath, false, now, tr); err != nil {
		t.Fatalf("export ZIP failed: %v", err)
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open ZIP: %v", err)
	}
	defer zr.Close()
	names := make(map[string]bool)
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, want := range []string{"diary.json", "report.md", "report.html", "grades.csv", "schedule.ics"} {
		if !names[want] {
			t.Fatalf("ZIP bundle missing %s", want)
		}
	}

	// Console summary must include live lesson status at Monday 09:00.
	summary := FormatConsoleSummary(d, 0, now, false, tr)
	if !strings.Contains(summary, "Now in class:") || !strings.Contains(summary, "09:20") {
		t.Fatalf("expected live class status in CLI summary:\n%s", summary)
	}
}
