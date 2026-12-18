package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSQLiteStoreRoundTripAndBackup(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_diary.db")

	store, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	defer store.Close()

	// Initial load seeds the English demo diary.
	d, err := store.Load()
	if err != nil {
		t.Fatalf("initial Load failed: %v", err)
	}
	if d.Settings.Language != "en" || len(d.Grades) == 0 || len(d.Exams) == 0 {
		t.Fatalf("unexpected seeded diary: lang=%q grades=%d exams=%d", d.Settings.Language, len(d.Grades), len(d.Exams))
	}

	// Mutate all sections including language, exams, and subject notes.
	d.Owner = "Alex"
	d.Settings.Language = "ru"
	d.Settings.Theme = "light"
	d.Settings.Threshold5 = 4.65
	d.AddGrade("Algebra", 5, 2, 2, "Olympiad", time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local))
	d.AddExam("Algebra", "Final exam", "Exam", "2026-12-28", "305", "All chapters")
	d.UpsertSubjectNote("Algebra", "Prof. Doe", "Bring a ruler")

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
	if len(reloaded.Exams) != len(d.Exams) {
		t.Fatalf("exams count mismatch: got %d, want %d", len(reloaded.Exams), len(d.Exams))
	}
	note, ok := reloaded.GetSubjectNote("Algebra")
	if !ok || note.Teacher != "Prof. Doe" || note.Notes != "Bring a ruler" {
		t.Fatalf("subject note mismatch: ok=%v note=%+v", ok, note)
	}

	// Verify VACUUM INTO backup produces a readable standalone database.
	backupPath, err := store.Backup()
	if err != nil {
		t.Fatalf("Backup failed: %v", err)
	}
	if _, err := os.Stat(backupPath); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}

	backupStore, err := OpenSQLite(backupPath, "en")
	if err != nil {
		t.Fatalf("open backup db failed: %v", err)
	}
	defer backupStore.Close()
	backupDiary, err := backupStore.Load()
	if err != nil || backupDiary.Owner != "Alex" {
		t.Fatalf("backup content mismatch: err=%v owner=%q", err, backupDiary.Owner)
	}
}
