package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/i18n"
)

func TestSQLiteStoreRoundTripBackupAndICSExport(t *testing.T) {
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
	if d.Settings.Language != "en" || len(d.Grades) == 0 || len(d.Exams) == 0 || len(d.StudySessions) == 0 {
		t.Fatalf("unexpected seeded diary: lang=%q grades=%d exams=%d study=%d",
			d.Settings.Language, len(d.Grades), len(d.Exams), len(d.StudySessions))
	}

	d.Owner = "Alex"
	d.Settings.Language = "ru"
	d.Settings.Theme = "light"
	d.Settings.Threshold5 = 4.65
	d.AddGrade("Algebra", 5, 2, 2, "Olympiad", time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local))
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
	note, ok := reloaded.GetSubjectNote("Algebra")
	if !ok || note.Teacher != "Prof. Doe" || note.TargetGrade != 5 {
		t.Fatalf("subject note mismatch: ok=%v note=%+v", ok, note)
	}
	if len(reloaded.StudySessions) != len(d.StudySessions) {
		t.Fatalf("study sessions count mismatch: got %d, want %d", len(reloaded.StudySessions), len(d.StudySessions))
	}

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

	list, err := ListBackups(dbPath)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListBackups got err=%v len=%d, want 2", err, len(list))
	}

	restored, err := LoadBackup(b1)
	if err != nil || restored.Owner != "Alex" {
		t.Fatalf("LoadBackup failed: err=%v owner=%q", err, restored.Owner)
	}

	icsPath := filepath.Join(tmpDir, "calendar.ics")
	outPath, err := Export(reloaded, 0, icsPath, i18n.Get("en"))
	if err != nil {
		t.Fatalf("ICS export failed: %v", err)
	}
	rawICS, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read exported ICS failed: %v", err)
	}
	icsText := string(rawICS)
	for _, want := range []string{"BEGIN:VCALENDAR", "RRULE:FREQ=WEEKLY;BYDAY=", "BEGIN:VALARM", "END:VCALENDAR"} {
		if !strings.Contains(icsText, want) {
			t.Fatalf("exported ICS missing %q", want)
		}
	}
}

func TestImportGradesCSV(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONStore(filepath.Join(tmpDir, "diary.json"), "en")
	d, err := store.Load()
	if err != nil {
		t.Fatalf("load store failed: %v", err)
	}

	// 1. Round-trip with ediary's own Russian UTF-8 BOM CSV export.
	csvPath := filepath.Join(tmpDir, "exported_ru.csv")
	if _, err := Export(d, 0, csvPath, i18n.Get("ru")); err != nil {
		t.Fatalf("export CSV failed: %v", err)
	}
	imported, skipped, err := ImportGradesCSV(csvPath)
	if err != nil {
		t.Fatalf("ImportGradesCSV failed on exported CSV: %v", err)
	}
	if len(imported) != len(d.Grades) || skipped != 0 {
		t.Fatalf("round-trip mismatch: got %d skipped %d, want %d skipped 0", len(imported), skipped, len(d.Grades))
	}

	// 2. Semicolon-delimited CSV with Russian dates, ×-prefixed weights, and one bad row.
	semiPath := filepath.Join(tmpDir, "excel_ru.csv")
	semiContent := "\xEF\xBB\xBFДата;Четв;Предмет;Оценка;Вес;Комментарий\n" +
		"15.10.2026;Ч1;Алгебра;5;×2;Контрольная\n" +
		"20.11.2026;2;Физика;4;1;Лабораторная\n" +
		"bad-date;1;История;9;1;Invalid grade\n"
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
	if parsed[0].Subject != "Алгебра" || parsed[0].Value != 5 || parsed[0].Weight != 2 || parsed[0].Quarter != 1 {
		t.Fatalf("unexpected first parsed grade: %+v", parsed[0])
	}
}
