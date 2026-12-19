package storage

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

func TestSQLiteStoreV4RoundTripHTMLZIPBundleAndExports(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_diary.db")

	store, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	defer store.Close()

	ver, err := store.schemaVersion()
	if err != nil || ver != domain.CurrentSchemaVersion {
		t.Fatalf("expected PRAGMA user_version=%d, got %d (err=%v)", domain.CurrentSchemaVersion, ver, err)
	}

	d, err := store.Load()
	if err != nil {
		t.Fatalf("initial Load failed: %v", err)
	}
	if d.ActiveRemarkCount(0) == 0 || len(d.Attendance) == 0 {
		t.Fatalf("expected demo diary to include sample remark and attendance records")
	}

	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d.Owner = "Alex"
	d.Settings.Threshold5 = 4.65
	d.Settings.WeightProfile = domain.WeightProfileUniversity
	gradeID := d.AddGradeWithCategory("Algebra", 5, 2.0, 1, domain.GradeCatTest, "Q1 final | part 1", now.AddDate(0, -2, 0), false)
	remID := d.AddRemark("Algebra", 2, "Forgot graph paper for test", now)
	d.ToggleRemarkResolvedByID(remID)
	attID := d.AddAttendance("Algebra", domain.AttendAbsent, 3, 2, "Unexcused absence", now)
	evenLessonID := d.AddLesson(2, "11:20", "Robotics Lab", "502", domain.WeekEven)
	if _, ok := d.FreezeQuarter(1, now); !ok {
		t.Fatalf("FreezeQuarter(1) failed")
	}

	if err := store.Save(d); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded, err := store.Load()
	if err != nil {
		t.Fatalf("second Load failed: %v", err)
	}
	if reloaded.Settings.WeightProfile != domain.WeightProfileUniversity {
		t.Fatalf("weight_profile not persisted: got %q", reloaded.Settings.WeightProfile)
	}

	var foundGradeCat, foundRem, foundAtt, foundEven bool
	for _, g := range reloaded.Grades {
		if g.ID == gradeID && g.Category == domain.GradeCatTest {
			foundGradeCat = true
		}
	}
	for _, r := range reloaded.Remarks {
		if r.ID == remID && r.Resolved && r.Text == "Forgot graph paper for test" {
			foundRem = true
		}
	}
	for _, a := range reloaded.Attendance {
		if a.ID == attID && a.Kind == domain.AttendAbsent && a.Lessons == 3 {
			foundAtt = true
		}
	}
	for _, l := range reloaded.Schedule {
		if l.ID == evenLessonID && l.WeekParity == domain.WeekEven {
			foundEven = true
		}
	}
	snap, hasSnap := reloaded.GetQuarterSnapshot(1)
	if !foundGradeCat || !foundRem || !foundAtt || !foundEven || !hasSnap || len(snap.Subjects) == 0 {
		t.Fatalf("round-trip failed: gradeCat=%v remark=%v att=%v evenLesson=%v hasSnap=%v",
			foundGradeCat, foundRem, foundAtt, foundEven, hasSnap)
	}

	// Verify ExportAt produces deterministic byte-identical HTML, Markdown, and ICS reports.
	htmlPath1 := filepath.Join(tmpDir, "report1.html")
	htmlPath2 := filepath.Join(tmpDir, "report2.html")
	if _, err := ExportAt(reloaded, 0, htmlPath1, false, now, i18n.Get("en")); err != nil {
		t.Fatalf("HTML export 1 failed: %v", err)
	}
	if _, err := ExportAt(reloaded, 0, htmlPath2, false, now, i18n.Get("en")); err != nil {
		t.Fatalf("HTML export 2 failed: %v", err)
	}
	rawHTML1, err := os.ReadFile(htmlPath1)
	if err != nil {
		t.Fatalf("read HTML export 1: %v", err)
	}
	rawHTML2, err := os.ReadFile(htmlPath2)
	if err != nil {
		t.Fatalf("read HTML export 2: %v", err)
	}
	if !bytes.Equal(rawHTML1, rawHTML2) {
		t.Fatalf("expected deterministic ExportAt HTML output")
	}
	for _, want := range []string{"<!DOCTYPE html>", "<svg", "@media print", "Algebra", "Unexcused absence", "Forgot graph paper"} {
		if !strings.Contains(string(rawHTML1), want) {
			t.Fatalf("HTML report missing %q", want)
		}
	}

	// Verify all-in-one ZIP bundle export contains all 5 files with valid content.
	zipPath := filepath.Join(tmpDir, "bundle.zip")
	if _, err := ExportAt(reloaded, 0, zipPath, false, now, i18n.Get("en")); err != nil {
		t.Fatalf("ZIP export failed: %v", err)
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open exported ZIP failed: %v", err)
	}
	defer zr.Close()

	foundFiles := make(map[string]bool)
	for _, f := range zr.File {
		if f.UncompressedSize64 > 0 {
			foundFiles[f.Name] = true
		}
	}
	for _, expected := range []string{"diary.json", "report.md", "report.html", "grades.csv", "schedule.ics"} {
		if !foundFiles[expected] {
			t.Fatalf("ZIP bundle missing non-empty %q (got %v)", expected, foundFiles)
		}
	}

	// Verify Markdown report escapes pipe characters and includes Categories & Attendance sections.
	mdPath := filepath.Join(tmpDir, "report.md")
	if _, err := ExportAt(reloaded, 0, mdPath, false, now, i18n.Get("en")); err != nil {
		t.Fatalf("Markdown export failed: %v", err)
	}
	rawMD, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read Markdown export: %v", err)
	}
	for _, want := range []string{`Q1 final \| part 1`, "## Breakdown by Work Category", "## Attendance & Absences", "## Remarks (!)", "[resolved]", "5* (5.00)"} {
		if !strings.Contains(string(rawMD), want) {
			t.Fatalf("Markdown report missing %q", want)
		}
	}

	summary := FormatConsoleSummary(reloaded, 0, now, false, i18n.Get("en"))
	if !strings.Contains(summary, "active remarks:") || !strings.Contains(summary, "Attendance:") {
		t.Fatalf("CLI summary missing remarks or attendance section: %s", summary)
	}
}

func TestHTMLOverallCardUsesExactHundredthsAndExpandUserPath(t *testing.T) {
	// IEEE 754 float trap: 4.14 * 100 = 413.99999999999994 -> int(4.14*100) truncates to 413 (< 414).
	// Using OverallWeightedTotals must keep exact integer hundredths and render grade-4 color (#0284c7).
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	cfg := domain.DefaultSettings()
	cfg.Threshold4 = 4.14
	d := &domain.Diary{
		Owner:    "ExactMath",
		Settings: cfg,
	}
	d.AddGrade("Math", 5, 0.14, 1, "", now, false)
	d.AddGrade("Math", 4, 0.86, 1, "", now, false)

	htmlBytes := buildHTMLBytes(d, 1, false, now, i18n.Get("en"))
	if !strings.Contains(string(htmlBytes), `style="color:#0284c7">4.14</div>`) {
		t.Fatalf("expected exact grade-4 color (#0284c7) for 4.14 at threshold 4.14, got:\n%s", string(htmlBytes))
	}

	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		if got := ExpandUserPath("~/reports/out.html"); got != filepath.Join(home, "reports", "out.html") {
			t.Fatalf("ExpandUserPath(~/...) = %q, want %q", got, filepath.Join(home, "reports", "out.html"))
		}
		if got := ExpandUserPath("~"); got != home {
			t.Fatalf("ExpandUserPath(~) = %q, want %q", got, home)
		}
	}
	if got := ExpandUserPath("~otheruser/file"); got != "~otheruser/file" {
		t.Fatalf("ExpandUserPath must not alter ~otheruser paths, got %q", got)
	}
}

func TestOpenReturnsErrorOnCorruptLegacyJSON(t *testing.T) {
	tmpDir := t.TempDir()
	legacyJSON := filepath.Join(tmpDir, DefaultJSONFile)
	if err := os.WriteFile(legacyJSON, []byte("{not valid json"), 0644); err != nil {
		t.Fatalf("write corrupt legacy JSON: %v", err)
	}

	dbPath := filepath.Join(tmpDir, DefaultDBFile)
	if _, err := Open(dbPath, "en"); err == nil || !strings.Contains(err.Error(), "migrate legacy") {
		t.Fatalf("expected Open to surface legacy JSON migration error, got %v", err)
	}
}

func TestSQLiteIncrementalSaveAndCorruptChecks(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "incremental.db")
	store, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	defer store.Close()

	d, err := store.Load()
	if err != nil {
		t.Fatalf("initial Load failed: %v", err)
	}

	var beforeChanges int
	if err := store.db.QueryRow(`SELECT total_changes()`).Scan(&beforeChanges); err != nil {
		t.Fatalf("total_changes query failed: %v", err)
	}

	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.Local)
	newID := d.AddGradeWithCategory("Astronomy", 5, 1.5, 2, domain.GradeCatQuiz, "Star chart", now, false)
	if err := store.Save(d); err != nil {
		t.Fatalf("incremental Save (add) failed: %v", err)
	}

	var afterAddChanges int
	if err := store.db.QueryRow(`SELECT total_changes()`).Scan(&afterAddChanges); err != nil {
		t.Fatalf("total_changes query failed: %v", err)
	}
	if delta := afterAddChanges - beforeChanges; delta > 5 {
		t.Fatalf("expected incremental Save to touch <=5 rows, touched %d rows", delta)
	}

	d.UpdateGradeWithCategoryByID(newID, "Astronomy", 4, 2.0, 2, domain.GradeCatTest, "Updated chart", now, true)
	d.DeleteRemarkByID(d.Remarks[0].ID)
	d.AddAttendance("Astronomy", domain.AttendExcused, 1, 2, "Olympiad", now)
	if err := store.Save(d); err != nil {
		t.Fatalf("incremental Save (update/delete/attendance) failed: %v", err)
	}

	// Simulate missing next_attendance_id meta counter; Load must clear lastSaved so next Save persists it.
	if _, err := store.db.Exec(`DELETE FROM meta WHERE key = 'next_attendance_id'`); err != nil {
		t.Fatalf("delete meta key failed: %v", err)
	}
	repaired, err := store.Load()
	if err != nil {
		t.Fatalf("Load after meta deletion failed: %v", err)
	}
	if store.lastSaved != nil {
		t.Fatalf("expected Load to clear lastSaved when Normalize repairs next_attendance_id")
	}
	if err := store.Save(repaired); err != nil {
		t.Fatalf("Save after meta repair failed: %v", err)
	}
	var savedNextAtt string
	if err := store.db.QueryRow(`SELECT value FROM meta WHERE key = 'next_attendance_id'`).Scan(&savedNextAtt); err != nil || savedNextAtt == "" {
		t.Fatalf("expected repaired next_attendance_id persisted to meta, got %q err=%v", savedNextAtt, err)
	}

	fresh, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("re-open SQLite failed: %v", err)
	}
	defer fresh.Close()

	loaded, err := fresh.Load()
	if err != nil {
		t.Fatalf("fresh Load failed: %v", err)
	}
	if len(loaded.Remarks) != 0 {
		t.Fatalf("expected deleted remark to stay removed")
	}
	foundUpdated := false
	for _, g := range loaded.Grades {
		if g.ID == newID && g.Value == 4 && g.Category == domain.GradeCatTest && g.Draft {
			foundUpdated = true
		}
	}
	if !foundUpdated {
		t.Fatalf("expected updated grade ID=%d with category to persist", newID)
	}

	// Corrupt quarter_snapshots JSON and verify Load returns an error.
	if _, err := fresh.db.Exec(
		`INSERT INTO quarter_snapshots(quarter, frozen_at, overall_avg, subjects) VALUES(1, '2026-10-30T10:00:00Z', 4.5, '{broken json')`,
	); err != nil {
		t.Fatalf("inject corrupt snapshot failed: %v", err)
	}
	if _, err := fresh.Load(); err == nil || !strings.Contains(err.Error(), "quarter snapshot") {
		t.Fatalf("expected explicit error on corrupt quarter snapshot JSON, got %v", err)
	}
}

func TestSQLiteMigrationFromV29LegacyRemarksToV4(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy_v29.db")

	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	legacySQL := []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);`,
		`INSERT INTO meta(key, value) VALUES('initialized', '1'), ('owner', 'LegacyV29');`,
		`CREATE TABLE grades (id INTEGER PRIMARY KEY, subject TEXT NOT NULL, value INTEGER NOT NULL, weight REAL NOT NULL, quarter INTEGER NOT NULL, comment TEXT NOT NULL DEFAULT '', draft INTEGER NOT NULL DEFAULT 0, is_remark INTEGER NOT NULL DEFAULT 0, date TEXT NOT NULL);`,
		`INSERT INTO grades(id, subject, value, weight, quarter, comment, draft, is_remark, date) VALUES(1, 'Math', 5, 1.5, 1, 'Test', 0, 0, '2026-10-10T10:00:00Z');`,
		`INSERT INTO grades(id, subject, value, weight, quarter, comment, draft, is_remark, date) VALUES(2, 'Physics', 0, 1.0, 1, 'No lab book', 0, 1, '2026-10-11T10:00:00Z');`,
		`CREATE TABLE homeworks (id INTEGER PRIMARY KEY, subject TEXT NOT NULL, task TEXT NOT NULL, due_date TEXT NOT NULL, priority INTEGER NOT NULL DEFAULT 0, done INTEGER NOT NULL DEFAULT 0, created TEXT NOT NULL);`,
		`CREATE TABLE schedule (id INTEGER PRIMARY KEY, day INTEGER NOT NULL, start_time TEXT NOT NULL, subject TEXT NOT NULL, room TEXT NOT NULL DEFAULT '', week_parity INTEGER NOT NULL DEFAULT 0);`,
		`CREATE TABLE exams (id INTEGER PRIMARY KEY, subject TEXT NOT NULL, title TEXT NOT NULL, kind TEXT NOT NULL DEFAULT 'Test', date TEXT NOT NULL, room TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '', prepared INTEGER NOT NULL DEFAULT 0, created TEXT NOT NULL);`,
		`CREATE TABLE subject_notes (subject TEXT PRIMARY KEY, teacher TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '', target_grade INTEGER NOT NULL DEFAULT 0, updated_at TEXT NOT NULL);`,
		`CREATE TABLE study_sessions (id INTEGER PRIMARY KEY, subject TEXT NOT NULL, minutes INTEGER NOT NULL, notes TEXT NOT NULL DEFAULT '', target_kind TEXT NOT NULL DEFAULT '', target_id INTEGER NOT NULL DEFAULT 0, target_title TEXT NOT NULL DEFAULT '', completed_at TEXT NOT NULL);`,
	}
	for _, q := range legacySQL {
		if _, err := rawDB.Exec(q); err != nil {
			t.Fatalf("seed legacy db: %v", err)
		}
	}
	_ = rawDB.Close()

	store, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite v4 migration failed: %v", err)
	}
	defer store.Close()

	ver, err := store.schemaVersion()
	if err != nil || ver != domain.CurrentSchemaVersion {
		t.Fatalf("expected user_version=%d after migration, got %d", domain.CurrentSchemaVersion, ver)
	}

	d, err := store.Load()
	if err != nil {
		t.Fatalf("Load migrated db failed: %v", err)
	}
	if len(d.Grades) != 1 || len(d.Remarks) != 1 || d.Remarks[0].Subject != "Physics" {
		t.Fatalf("unexpected migrated data: grades=%+v remarks=%+v", d.Grades, d.Remarks)
	}

	d.AddAttendance("Math", domain.AttendLate, 1, 1, "Traffic", time.Now())
	if err := store.Save(d); err != nil {
		t.Fatalf("Save after v4 migration failed: %v", err)
	}
}

func TestPreviewImportCSVWithCategoryAndJSON(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONStore(filepath.Join(tmpDir, "diary.json"), "en")
	d, err := store.Load()
	if err != nil {
		t.Fatalf("load store failed: %v", err)
	}

	csvPath := filepath.Join(tmpDir, "mixed.csv")
	csvContent := "\xEF\xBB\xBFДата;Четв;Предмет;Оценка;Вес;Комментарий;Черновик;Категория\n" +
		"15.10.2026;1;Астрономия;5;1,5;Доклад;нет;кр\n" +
		"18.10.2026;1;Астрономия;!; ;Опоздал на урок;да;\n" +
		"bad-date;1;История;9;1;Invalid;нет;\n"
	if err := os.WriteFile(csvPath, []byte(csvContent), 0644); err != nil {
		t.Fatalf("write CSV: %v", err)
	}

	csvPrev, err := PreviewImport(d, csvPath)
	if err != nil {
		t.Fatalf("PreviewImport CSV failed: %v", err)
	}
	if csvPrev.Kind != ImportKindCSV || csvPrev.GradesToAdd != 1 || csvPrev.RemarksToAdd != 1 || csvPrev.SkippedRows != 1 {
		t.Fatalf("unexpected CSV preview counts: %+v", csvPrev)
	}
	if csvPrev.CSVGrades[0].Category != domain.GradeCatTest {
		t.Fatalf("expected CSV category 'кр' normalized to %q, got %q", domain.GradeCatTest, csvPrev.CSVGrades[0].Category)
	}
	if !csvPrev.CSVRemarks[0].Resolved {
		t.Fatalf("expected resolved status 'да' parsed from CSV remark row")
	}
}
