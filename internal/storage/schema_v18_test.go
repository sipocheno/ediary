package storage

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"ediary/internal/domain"
)

func TestCleanSchemaV18FinalGradesAttachmentsAndQuarantine(t *testing.T) {
	dir := t.TempDir()
	oldDB := filepath.Join(dir, "old_v17.db")

	// Simulate an incompatible older v17 database.
	raw, err := sql.Open("sqlite", oldDB)
	if err != nil {
		t.Fatalf("open old db: %v", err)
	}
	_, _ = raw.Exec(`CREATE TABLE dummy(x INT); PRAGMA user_version = 17;`)
	_ = raw.Close()

	// Read-only must reject old schema cleanly.
	if _, err := OpenSQLiteReadOnly(oldDB); err == nil {
		t.Fatalf("expected ErrUnsupportedSchema on read-only open of v17 db")
	}

	// Read-write must quarantine v17 and create a clean fresh v18 db.
	st, err := OpenSQLite(oldDB, "ru")
	if err != nil {
		t.Fatalf("open with quarantine failed: %v", err)
	}
	defer st.Close()
	if ver, err := st.schemaVersion(); err != nil || ver != domain.CurrentSchemaVersion {
		t.Fatalf("expected schema v%d, got %d err=%v", domain.CurrentSchemaVersion, ver, err)
	}

	now := time.Now()
	_, err = st.Update(func(d *domain.Diary) error {
		d.UpsertPeriodRange("2026/2027", 1, "2026-09-01", "2026-12-28", now)
		d.PeriodRanges[0].Name = "1 полугодие"
		d.UpsertFinalGrade(domain.FinalGrade{
			Subject:  "Алгебра",
			Kind:     domain.FinalKindPeriod,
			Period:   1,
			Value100: 500,
			RawValue: "5",
			Source:   "sync",
			Comment:  "1 полугодие",
		}, now)
		d.AddRemark(domain.RemarkInput{
			Subject: "Алгебра",
			Period:  1,
			Text:    "Опоздал на 10 минут",
			Topic:   "Логарифмы",
			Date:    now,
		}, now)
		hid := d.AddHomework(domain.HomeworkInput{
			Subject: "Алгебра",
			Task:    "№100",
			DueDate: "2026-12-26",
			Notes:   "Проверить формулу корней",
		}, now)
		_ = hid
		return nil
	})
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}

	loaded, err := st.Load()
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if len(loaded.FinalGrades) != 1 || loaded.FinalGrades[0].RawValue != "5" {
		t.Fatalf("final grade round-trip failed: %+v", loaded.FinalGrades)
	}
	if loaded.Remarks[0].Topic != "Логарифмы" || loaded.Homeworks[0].Notes != "Проверить формулу корней" {
		t.Fatalf("remark topic / hw notes round-trip failed")
	}
	if loaded.PeriodRanges[0].Name != "1 полугодие" {
		t.Fatalf("period name round-trip failed: %+v", loaded.PeriodRanges)
	}

	// Test offline attachment LRU cache eviction.
	a1, err := st.SaveAttachment(1, "doc1.pdf", "application/pdf", "", "user", []byte(strings.Repeat("a", 600)), 1024, 1000)
	if err != nil {
		t.Fatalf("save a1: %v", err)
	}
	time.Sleep(5 * time.Millisecond)
	_, err = st.SaveAttachment(1, "doc2.pdf", "application/pdf", "", "user", []byte(strings.Repeat("b", 600)), 1024, 1000)
	if err != nil {
		t.Fatalf("save a2: %v", err)
	}
	list, err := st.ListAttachments(1)
	if err != nil || len(list) != 1 || list[0].ID == a1.ID {
		t.Fatalf("expected LRU eviction to drop doc1.pdf and keep doc2.pdf, got %+v err=%v", list, err)
	}
}
