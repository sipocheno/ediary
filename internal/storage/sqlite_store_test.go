package storage

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/i18n"
)

func TestSQLiteStoreRoundTripFractionalWeightsDraftsAndExports(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_diary.db")

	store, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	defer store.Close()

	d, err := store.Load()
	if err != nil {
		t.Fatalf("initial Load failed: %v", err)
	}
	if d.Settings.Language != "en" || len(d.Grades) == 0 || d.DraftGradeCount(0) == 0 {
		t.Fatalf("unexpected seeded diary: lang=%q grades=%d drafts=%d",
			d.Settings.Language, len(d.Grades), d.DraftGradeCount(0))
	}

	d.Owner = "Alex"
	d.Settings.Language = "ru"
	d.Settings.Theme = "light"
	d.Settings.Threshold5 = 4.65
	idOfficial := d.AddGrade("Algebra", 5, 0.5, 2, "Warmup", time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local), false)
	idDraft := d.AddGrade("Algebra", 4, 1.5, 2, "Forecast test", time.Date(2026, 12, 15, 12, 0, 0, 0, time.Local), true)
	d.AddExam("Algebra", "Final exam", "Exam", "2026-12-28", "305", "All chapters")
	d.UpsertSubjectNote("Algebra", "Prof. Doe", "Bring a ruler", 5)
	d.AddStudySession("Algebra", 45, "Mock exam", time.Now())

	if err := store.Save(d); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded, err := store.Load()
	if err != nil {
		t.Fatalf("second Load failed: %v", err)
	}
	if reloaded.Owner != "Alex" || reloaded.Settings.Language != "ru" || reloaded.Settings.Threshold5 != 4.65 {
		t.Fatalf("meta mismatch: owner=%q settings=%+v", reloaded.Owner, reloaded.Settings)
	}

	var foundOfficial, foundDraft bool
	for _, g := range reloaded.Grades {
		if g.ID == idOfficial && g.Weight == 0.5 && !g.Draft {
			foundOfficial = true
		}
		if g.ID == idDraft && g.Weight == 1.5 && g.Draft {
			foundDraft = true
		}
	}
	if !foundOfficial || !foundDraft {
		t.Fatalf("fractional weights or draft flag not preserved: official=%v draft=%v", foundOfficial, foundDraft)
	}

	// Verify Markdown report includes calculation formulas and 30-day drift section.
	mdPath := filepath.Join(tmpDir, "report.md")
	if _, err := Export(reloaded, 0, mdPath, false, i18n.Get("en")); err != nil {
		t.Fatalf("Markdown export failed: %v", err)
	}
	rawMD, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read Markdown export: %v", err)
	}
	mdText := string(rawMD)
	for _, want := range []string{"## Calculation Formulas", "avg = sum(grade_i * weight_i)", "## Quarter Matrix", "×0.5", "×1.5"} {
		if !strings.Contains(mdText, want) {
			t.Fatalf("Markdown report missing %q", want)
		}
	}

	// Verify backup & restore.
	b1, err := store.Backup()
	if err != nil {
		t.Fatalf("first Backup failed: %v", err)
	}
	b2, err := store.Backup()
	if err != nil {
		t.Fatalf("second Backup failed: %v", err)
	}
	if b1 == b2 {
		t.Fatalf("expected distinct backup paths within same second, got %q", b1)
	}
	restored, err := LoadBackup(b1)
	if err != nil || restored.Owner != "Alex" {
		t.Fatalf("LoadBackup failed: err=%v owner=%q", err, restored.Owner)
	}

	// Verify ICS export.
	icsPath := filepath.Join(tmpDir, "calendar.ics")
	if _, err := Export(reloaded, 0, icsPath, false, i18n.Get("en")); err != nil {
		t.Fatalf("ICS export failed: %v", err)
	}
	rawICS, err := os.ReadFile(icsPath)
	if err != nil {
		t.Fatalf("read exported ICS failed: %v", err)
	}
	for _, want := range []string{"BEGIN:VCALENDAR", "RRULE:FREQ=WEEKLY;BYDAY=", "BEGIN:VALARM", "END:VCALENDAR"} {
		if !strings.Contains(string(rawICS), want) {
			t.Fatalf("exported ICS missing %q", want)
		}
	}
}

func TestSQLiteMigrationFromPreV26Schema(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")

	// Simulate a pre-v2.6 database without grades.draft and with INTEGER weight.
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	legacySQL := []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);`,
		`INSERT INTO meta(key, value) VALUES('initialized', '1'), ('owner', 'Legacy');`,
		`CREATE TABLE grades (id INTEGER PRIMARY KEY, subject TEXT NOT NULL, value INTEGER NOT NULL, weight INTEGER NOT NULL, quarter INTEGER NOT NULL, comment TEXT NOT NULL DEFAULT '', date TEXT NOT NULL);`,
		`INSERT INTO grades(id, subject, value, weight, quarter, comment, date) VALUES(1, 'Math', 5, 2, 1, 'Old test', '2026-10-10T10:00:00Z');`,
		`CREATE TABLE homeworks (id INTEGER PRIMARY KEY, subject TEXT NOT NULL, task TEXT NOT NULL, due_date TEXT NOT NULL, priority INTEGER NOT NULL DEFAULT 0, done INTEGER NOT NULL DEFAULT 0, created TEXT NOT NULL);`,
		`CREATE TABLE schedule (id INTEGER PRIMARY KEY, day INTEGER NOT NULL, start_time TEXT NOT NULL, subject TEXT NOT NULL, room TEXT NOT NULL DEFAULT '');`,
		`CREATE TABLE exams (id INTEGER PRIMARY KEY, subject TEXT NOT NULL, title TEXT NOT NULL, kind TEXT NOT NULL DEFAULT 'Test', date TEXT NOT NULL, room TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '', prepared INTEGER NOT NULL DEFAULT 0, created TEXT NOT NULL);`,
		`CREATE TABLE subject_notes (subject TEXT PRIMARY KEY, teacher TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '', updated_at TEXT NOT NULL);`,
	}
	for _, q := range legacySQL {
		if _, err := rawDB.Exec(q); err != nil {
			t.Fatalf("seed legacy db: %v", err)
		}
	}
	_ = rawDB.Close()

	store, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite migration failed: %v", err)
	}
	defer store.Close()

	d, err := store.Load()
	if err != nil {
		t.Fatalf("Load migrated db failed: %v", err)
	}
	if d.Owner != "Legacy" || len(d.Grades) != 1 || d.Grades[0].Weight != 2.0 || d.Grades[0].Draft {
		t.Fatalf("unexpected migrated data: owner=%q grades=%+v", d.Owner, d.Grades)
	}

	// Saving fractional weights and draft grades into the migrated DB should succeed.
	d.AddGrade("Math", 4, 0.5, 1, "Draft", time.Now(), true)
	if err := store.Save(d); err != nil {
		t.Fatalf("Save after migration failed: %v", err)
	}
}

func TestImportGradesCSVFractionalAndDrafts(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONStore(filepath.Join(tmpDir, "diary.json"), "en")
	d, err := store.Load()
	if err != nil {
		t.Fatalf("load store failed: %v", err)
	}

	// 1. Round-trip with ediary's own Russian UTF-8 BOM CSV export (preserving fractional weights & drafts).
	csvPath := filepath.Join(tmpDir, "exported_ru.csv")
	if _, err := Export(d, 0, csvPath, true, i18n.Get("ru")); err != nil {
		t.Fatalf("export CSV failed: %v", err)
	}
	imported, skipped, err := ImportGradesCSV(csvPath)
	if err != nil {
		t.Fatalf("ImportGradesCSV failed on exported CSV: %v", err)
	}
	if len(imported) != len(d.Grades) || skipped != 0 {
		t.Fatalf("round-trip mismatch: got %d skipped %d, want %d skipped 0", len(imported), skipped, len(d.Grades))
	}

	draftsImported := 0
	for _, g := range imported {
		if g.Draft {
			draftsImported++
		}
	}
	if draftsImported != d.DraftGradeCount(0) {
		t.Fatalf("expected %d imported draft grades, got %d", d.DraftGradeCount(0), draftsImported)
	}

	// 2. Semicolon-delimited CSV with comma decimals ("0,5", "1,5"), draft column, and one bad row.
	semiPath := filepath.Join(tmpDir, "excel_ru.csv")
	semiContent := "\xEF\xBB\xBFДата;Четв;Предмет;Оценка;Вес;Комментарий;Черновик\n" +
		"15.10.2026;Ч1;Алгебра;5;0,5;Домашняя;нет\n" +
		"20.11.2026;2;Физика;4;×1,5;Прогноз зачета;да\n" +
		"bad-date;1;История;9;1;Invalid grade;нет\n"
	if err := os.WriteFile(semiPath, []byte(semiContent), 0644); err != nil {
		t.Fatalf("write semicolon CSV: %v", err)
	}

	parsed, skipped, err := ImportGradesCSV(semiPath)
	if err != nil {
		t.Fatalf("ImportGradesCSV semicolon failed: %v", err)
	}
	if len(parsed) != 2 || skipped != 1 {
		t.Fatalf("expected 2 parsed + 1 skipped, got %d parsed + %d skipped", len(parsed), skipped)
	}
	if parsed[0].Weight != 0.5 || parsed[0].Draft {
		t.Fatalf("unexpected first parsed grade: %+v", parsed[0])
	}
	if parsed[1].Weight != 1.5 || !parsed[1].Draft {
		t.Fatalf("unexpected second parsed grade: %+v", parsed[1])
	}
}
