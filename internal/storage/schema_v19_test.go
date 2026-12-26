package storage

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"ediary/internal/domain"
)

func TestMigrateV18ToV19PreservesUserData(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "v18.db")

	// First create a current DB, seed user data, then downgrade user_version to 18 and drop activities table
	// to faithfully simulate upgrading an existing ediary v6.1.1 database!
	st1, err := OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	now := time.Now()
	_, err = st1.Update(func(d *domain.Diary) error {
		d.AddGrade(domain.GradeInput{Subject: "Алгебра", Value100: 500, Weight: 2, Period: 1, Date: now}, now)
		d.AddRemark(domain.RemarkInput{Subject: "Алгебра", Period: 1, Text: "Сохранено из v18", Topic: "Функции", Date: now}, now)
		d.AddHomework(domain.HomeworkInput{Subject: "Алгебра", Task: "№42", DueDate: "2026-12-27", Notes: "Важная заметка"}, now)
		d.UpsertFinalGrade(domain.FinalGrade{Subject: "Алгебра", Kind: domain.FinalKindPeriod, Period: 1, Value100: 500, RawValue: "5"}, now)
		return nil
	})
	if err != nil {
		t.Fatalf("seed v18 data: %v", err)
	}
	_ = st1.Close()

	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("raw open: %v", err)
	}
	if _, err := raw.Exec(`DROP TABLE IF EXISTS activities; PRAGMA user_version = 18;`); err != nil {
		t.Fatalf("downgrade pragma: %v", err)
	}
	_ = raw.Close()

	// Re-open with v6.2.0: must migrate in place (NO quarantine!) and preserve ALL records!
	st2, err := OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("migrate v18->v19 failed: %v", err)
	}
	defer st2.Close()

	ver, err := st2.schemaVersion()
	if err != nil || ver != domain.CurrentSchemaVersion {
		t.Fatalf("expected user_version=%d after migration, got %d err=%v", domain.CurrentSchemaVersion, ver, err)
	}

	loaded, err := st2.Load()
	if err != nil {
		t.Fatalf("load migrated db: %v", err)
	}
	if len(loaded.Grades) != 1 || len(loaded.Remarks) != 1 || loaded.Remarks[0].Text != "Сохранено из v18" {
		t.Fatalf("v18 grades/remarks lost during migration: g=%d r=%+v", len(loaded.Grades), loaded.Remarks)
	}
	if len(loaded.Homeworks) != 1 || loaded.Homeworks[0].Notes != "Важная заметка" {
		t.Fatalf("v18 homework notes lost during migration: %+v", loaded.Homeworks)
	}
	if len(loaded.FinalGrades) != 1 {
		t.Fatalf("v18 final grades lost during migration")
	}

	// Now verify new activities table works on the migrated DB!
	_, err = st2.Update(func(d *domain.Diary) error {
		d.AddActivity(domain.ActivityInput{Title: "Кружок робототехники", Category: "club", Day: 2, StartTime: "16:30", EndTime: "18:00"}, now)
		return nil
	})
	if err != nil {
		t.Fatalf("add activity on migrated db: %v", err)
	}
	reloaded, err := st2.Load()
	if err != nil || len(reloaded.Activities) != 1 || reloaded.Activities[0].Title != "Кружок робототехники" {
		t.Fatalf("activity round-trip failed: %+v err=%v", reloaded.Activities, err)
	}
}
