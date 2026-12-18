package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSQLiteStoreRoundTripAndBackupRestore(t *testing.T) {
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
	if d.Settings.Language != "en" || len(d.Grades) == 0 || len(d.Exams) == 0 {
		t.Fatalf("unexpected seeded diary: lang=%q grades=%d exams=%d", d.Settings.Language, len(d.Grades), len(d.Exams))
	}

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
	note, ok := reloaded.GetSubjectNote("Algebra")
	if !ok || note.Teacher != "Prof. Doe" {
		t.Fatalf("subject note mismatch: ok=%v note=%+v", ok, note)
	}

	// Verify two back-to-back backups do not collide and can be listed & restored.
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
	if _, err := os.Stat(b1); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}

	list, err := ListBackups(dbPath)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListBackups got err=%v len=%d, want 2", err, len(list))
	}

	restored, err := LoadBackup(b1)
	if err != nil || restored.Owner != "Alex" {
		t.Fatalf("LoadBackup failed: err=%v owner=%q", err, restored.Owner)
	}
}
