package storage

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"ediary/internal/domain"
)

func TestSchemaV20ToV21MigrationAndReadOnly(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "v20_fixture.db")

	// 1. Seed a real v21 database, then downgrade subjects table to v20 shape + user_version = 20.
	st, err := OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("OpenSQLite seed: %v", err)
	}
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	if _, err := st.UpdateWithMeta(domain.OriginWeb, "seed", func(d *domain.Diary) error {
		d.AddGrade(domain.GradeInput{Subject: "Алгебра", Value100: 500, Weight: 2, Period: 1, Date: now}, now)
		d.UpsertFinalGrade(domain.FinalGrade{Subject: "Алгебра", Kind: domain.FinalKindPeriod, Period: 1, RawValue: "5", Value100: 500}, now)
		d.AddActivity(domain.ActivityInput{Title: "Баскетбол", Day: 1, StartTime: "17:00"}, now)
		return nil
	}); err != nil {
		t.Fatalf("seed diary: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close seed: %v", err)
	}

	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{
		`DROP TABLE IF EXISTS push_subscriptions;`,
		`DROP TABLE IF EXISTS vapid_keys;`,
		`CREATE TABLE subjects_v20 (
			id               INTEGER PRIMARY KEY,
			academic_year    TEXT NOT NULL,
			name             TEXT NOT NULL,
			teacher          TEXT NOT NULL DEFAULT '',
			color            TEXT NOT NULL DEFAULT '',
			credits          REAL NOT NULL DEFAULT 0,
			target_grade_100 INTEGER NOT NULL DEFAULT 0,
			syllabus_mode    TEXT NOT NULL DEFAULT 'points',
			category_weights TEXT NOT NULL DEFAULT '',
			drop_lowest      INTEGER NOT NULL DEFAULT 0,
			notes            TEXT NOT NULL DEFAULT '',
			updated_at       TEXT NOT NULL,
			UNIQUE(academic_year, name)
		);`,
		`INSERT INTO subjects_v20 SELECT id, academic_year, name, teacher, color, credits, target_grade_100, syllabus_mode, category_weights, drop_lowest, notes, updated_at FROM subjects;`,
		`DROP TABLE subjects;`,
		`ALTER TABLE subjects_v20 RENAME TO subjects;`,
		`PRAGMA user_version = 20;`,
	} {
		if _, err := rawDB.Exec(ddl); err != nil {
			t.Fatalf("downgrade DDL failed (%s): %v", ddl, err)
		}
	}
	_ = rawDB.Close()

	// 2. Verify OpenSQLiteReadOnly accepts v20 cleanly without migrating.
	ro, err := OpenSQLiteReadOnly(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLiteReadOnly on v20 failed: %v", err)
	}
	roDiary, err := ro.Load()
	if err != nil || len(roDiary.Grades) != 1 || len(roDiary.FinalGrades) != 1 {
		t.Fatalf("read-only v20 load mismatch: grades=%d finals=%d err=%v", len(roDiary.Grades), len(roDiary.FinalGrades), err)
	}
	_ = ro.Close()

	// 3. Open writable -> safely migrates v20 -> v21 and preserves all records.
	migrated, err := OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("OpenSQLite migrate v20->v21: %v", err)
	}
	defer migrated.Close()
	if ver, err := migrated.schemaVersion(); err != nil || ver != domain.CurrentSchemaVersion {
		t.Fatalf("expected user_version=%d, got %d err=%v", domain.CurrentSchemaVersion, ver, err)
	}
	md, err := migrated.Load()
	if err != nil {
		t.Fatalf("load migrated: %v", err)
	}
	if len(md.Grades) != 1 || len(md.FinalGrades) != 1 || len(md.Activities) != 1 {
		t.Fatalf("data loss during migration: grades=%d finals=%d acts=%d", len(md.Grades), len(md.FinalGrades), len(md.Activities))
	}

	// 4. Verify university BRS checkpoints persist cleanly in v21.
	if _, err := migrated.UpdateWithMeta(domain.OriginWeb, "uni", func(d *domain.Diary) error {
		d.Subjects[0].AttestationType = domain.AttestExam
		d.Subjects[0].MaxPoints = 100
		d.Subjects[0].Checkpoints = []domain.CourseCheckpoint{{ID: 1, Title: "Модуль 1", Kind: "module", Points: 42, MaxPoints: 50, Completed: true}}
		return nil
	}); err != nil {
		t.Fatalf("save university checkpoint: %v", err)
	}
	reloaded, err := migrated.Load()
	if err != nil || len(reloaded.Subjects[0].Checkpoints) != 1 || reloaded.Subjects[0].Checkpoints[0].Points != 42 {
		t.Fatalf("university checkpoint did not round-trip: %+v err=%v", reloaded.Subjects[0], err)
	}
}
