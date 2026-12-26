package storage

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"ediary/internal/domain"
)

func TestMigrateV19ToV20PreservesUserData(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "v19.db")

	st1, err := OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	now := time.Now()
	_, err = st1.Update(func(d *domain.Diary) error {
		d.AddGrade(domain.GradeInput{Subject: "Физика", Value100: 500, Weight: 1.5, Period: 1, Date: now}, now)
		d.AddHomework(domain.HomeworkInput{Subject: "Физика", Task: "§10; к/р по оптике", DueDate: "2027-01-20", Notes: "Важная заметка"}, now)
		d.AddActivity(domain.ActivityInput{Title: "Шахматы", Category: "club", Day: 1, StartTime: "17:00"}, now)
		return nil
	})
	if err != nil {
		t.Fatalf("seed v19 data: %v", err)
	}
	_ = st1.Close()

	// Recreate v19 homeworks table (without dismissed_assessment) and set user_version = 19.
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("raw open: %v", err)
	}
	downgrade := `
		CREATE TABLE homeworks_v19 (
			id            INTEGER PRIMARY KEY,
			academic_year TEXT NOT NULL,
			subject_id    INTEGER NOT NULL DEFAULT 0,
			subject       TEXT NOT NULL,
			task          TEXT NOT NULL,
			due_date      TEXT NOT NULL,
			priority      INTEGER NOT NULL DEFAULT 0,
			done          INTEGER NOT NULL DEFAULT 0,
			recurrence    TEXT NOT NULL DEFAULT '',
			est_minutes   INTEGER NOT NULL DEFAULT 0,
			tags          TEXT NOT NULL DEFAULT '[]',
			link          TEXT NOT NULL DEFAULT '',
			notes         TEXT NOT NULL DEFAULT '',
			subtasks      TEXT NOT NULL DEFAULT '[]',
			created       TEXT NOT NULL,
			updated_at    TEXT NOT NULL DEFAULT ''
		);
		INSERT INTO homeworks_v19 SELECT id, academic_year, subject_id, subject, task, due_date, priority, done, recurrence, est_minutes, tags, link, notes, subtasks, created, updated_at FROM homeworks;
		DROP TABLE homeworks;
		ALTER TABLE homeworks_v19 RENAME TO homeworks;
		CREATE INDEX IF NOT EXISTS idx_homeworks_year_due ON homeworks(academic_year, due_date);
		PRAGMA user_version = 19;
	`
	if _, err := raw.Exec(downgrade); err != nil {
		t.Fatalf("downgrade to v19: %v", err)
	}
	_ = raw.Close()

	// Read-only open on v19 must succeed cleanly without migrating.
	ro, err := OpenSQLiteReadOnly(dbPath)
	if err != nil {
		t.Fatalf("read-only open v19 failed: %v", err)
	}
	roLoaded, err := ro.Load()
	if err != nil || len(roLoaded.Homeworks) != 1 || roLoaded.Homeworks[0].Notes != "Важная заметка" {
		t.Fatalf("read-only v19 load failed: %+v err=%v", roLoaded, err)
	}
	_ = ro.Close()

	// Writable open must migrate v19 -> v20 in place (NO quarantine) preserving all data.
	st2, err := OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("migrate v19->v20 failed: %v", err)
	}
	defer st2.Close()

	if ver, err := st2.schemaVersion(); err != nil || ver != domain.CurrentSchemaVersion {
		t.Fatalf("expected user_version=%d, got %d err=%v", domain.CurrentSchemaVersion, ver, err)
	}
	loaded, err := st2.Load()
	if err != nil {
		t.Fatalf("load migrated db: %v", err)
	}
	if len(loaded.Grades) != 1 || len(loaded.Activities) != 1 || len(loaded.Homeworks) != 1 {
		t.Fatalf("data lost during v19->v20 migration: g=%d a=%d hw=%d", len(loaded.Grades), len(loaded.Activities), len(loaded.Homeworks))
	}
	if loaded.Homeworks[0].Notes != "Важная заметка" || loaded.Homeworks[0].DismissedAssessment {
		t.Fatalf("unexpected homework after migration: %+v", loaded.Homeworks[0])
	}

	// Verify dismissed_assessment persists across reload.
	_, err = st2.Update(func(d *domain.Diary) error {
		d.Homeworks[0].DismissedAssessment = true
		return nil
	})
	if err != nil {
		t.Fatalf("persist dismissed_assessment: %v", err)
	}
	reloaded, err := st2.Load()
	if err != nil || !reloaded.Homeworks[0].DismissedAssessment {
		t.Fatalf("dismissed_assessment did not persist: %+v err=%v", reloaded.Homeworks, err)
	}
}
