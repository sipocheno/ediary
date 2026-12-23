package storage

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"ediary/internal/domain"
)

func TestSQLiteMigrationV13ToV14(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy_v13.db")
	now := time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC)

	// Build a minimal authentic v13 database directly via database/sql.
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open raw v13: %v", err)
	}
	stmts := []string{
		`CREATE TABLE config (id INTEGER PRIMARY KEY CHECK (id = 1), owner TEXT NOT NULL, settings_json TEXT NOT NULL, active_timer_json TEXT NOT NULL DEFAULT '', updated_at TEXT NOT NULL, diary_revision INTEGER NOT NULL DEFAULT 1);`,
		`CREATE TABLE academic_years (year TEXT PRIMARY KEY, grading_scale TEXT NOT NULL DEFAULT '5', period_mode TEXT NOT NULL DEFAULT 'quarters', threshold_1 REAL NOT NULL DEFAULT 2.5, threshold_2 REAL NOT NULL DEFAULT 3.5, threshold_3 REAL NOT NULL DEFAULT 4.5, period_weights TEXT NOT NULL DEFAULT '');`,
		`CREATE TABLE subjects (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, name TEXT NOT NULL, teacher TEXT NOT NULL DEFAULT '', color TEXT NOT NULL DEFAULT '', credits REAL NOT NULL DEFAULT 0, target_grade_100 INTEGER NOT NULL DEFAULT 0, syllabus_mode TEXT NOT NULL DEFAULT 'points', category_weights TEXT NOT NULL DEFAULT '', drop_lowest INTEGER NOT NULL DEFAULT 0, notes TEXT NOT NULL DEFAULT '', updated_at TEXT NOT NULL, UNIQUE(academic_year, name));`,
		`CREATE TABLE period_ranges (academic_year TEXT NOT NULL, period INTEGER NOT NULL, start_date TEXT NOT NULL, end_date TEXT NOT NULL, PRIMARY KEY (academic_year, period));`,
		`CREATE TABLE holidays (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, name TEXT NOT NULL, start_date TEXT NOT NULL, end_date TEXT NOT NULL);`,
		`CREATE TABLE grades (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, subject_id INTEGER NOT NULL DEFAULT 0, subject TEXT NOT NULL, value_100 INTEGER NOT NULL, weight REAL NOT NULL DEFAULT 1.0, period INTEGER NOT NULL, category TEXT NOT NULL DEFAULT '', comment TEXT NOT NULL DEFAULT '', draft INTEGER NOT NULL DEFAULT 0, date TEXT NOT NULL);`,
		`CREATE TABLE remarks (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, subject_id INTEGER NOT NULL DEFAULT 0, subject TEXT NOT NULL, period INTEGER NOT NULL, text TEXT NOT NULL DEFAULT '', resolved INTEGER NOT NULL DEFAULT 0, date TEXT NOT NULL);`,
		`CREATE TABLE attendance (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, subject_id INTEGER NOT NULL DEFAULT 0, subject TEXT NOT NULL, period INTEGER NOT NULL, kind TEXT NOT NULL DEFAULT 'absent', lessons INTEGER NOT NULL DEFAULT 1, reason TEXT NOT NULL DEFAULT '', date TEXT NOT NULL);`,
		`CREATE TABLE homeworks (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, subject_id INTEGER NOT NULL DEFAULT 0, subject TEXT NOT NULL, task TEXT NOT NULL, due_date TEXT NOT NULL, priority INTEGER NOT NULL DEFAULT 0, done INTEGER NOT NULL DEFAULT 0, recurrence TEXT NOT NULL DEFAULT '', est_minutes INTEGER NOT NULL DEFAULT 0, tags TEXT NOT NULL DEFAULT '[]', link TEXT NOT NULL DEFAULT '', subtasks TEXT NOT NULL DEFAULT '[]', created TEXT NOT NULL);`,
		`CREATE TABLE schedule (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, day INTEGER NOT NULL, start_time TEXT NOT NULL, subject_id INTEGER NOT NULL DEFAULT 0, subject TEXT NOT NULL, room TEXT NOT NULL DEFAULT '', week_parity INTEGER NOT NULL DEFAULT 0);`,
		`CREATE TABLE schedule_overrides (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, date TEXT NOT NULL, lesson_id INTEGER NOT NULL DEFAULT 0, canceled INTEGER NOT NULL DEFAULT 0, start_time TEXT NOT NULL DEFAULT '', subject_id INTEGER NOT NULL DEFAULT 0, subject TEXT NOT NULL DEFAULT '', room TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '');`,
		`CREATE TABLE bell_schedule (academic_year TEXT NOT NULL, lesson_number INTEGER NOT NULL, start_time TEXT NOT NULL, end_time TEXT NOT NULL, PRIMARY KEY (academic_year, lesson_number));`,
		`CREATE TABLE exams (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, subject_id INTEGER NOT NULL DEFAULT 0, subject TEXT NOT NULL, title TEXT NOT NULL, kind TEXT NOT NULL DEFAULT 'Test', date TEXT NOT NULL, room TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '', prepared INTEGER NOT NULL DEFAULT 0, created TEXT NOT NULL);`,
		`CREATE TABLE exam_prep_tracks (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, exam_id INTEGER NOT NULL DEFAULT 0, subject_id INTEGER NOT NULL DEFAULT 0, subject TEXT NOT NULL, title TEXT NOT NULL, exam_type TEXT NOT NULL DEFAULT '', target_score INTEGER NOT NULL DEFAULT 0, max_score INTEGER NOT NULL DEFAULT 100, exam_date TEXT NOT NULL DEFAULT '', topics TEXT NOT NULL DEFAULT '[]', mocks TEXT NOT NULL DEFAULT '[]', updated_at TEXT NOT NULL);`,
		`CREATE TABLE review_cards (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, subject_id INTEGER NOT NULL DEFAULT 0, subject TEXT NOT NULL, prompt TEXT NOT NULL, answer TEXT NOT NULL DEFAULT '', source_grade_id INTEGER NOT NULL DEFAULT 0, source_exam_id INTEGER NOT NULL DEFAULT 0, source_prep_track_id INTEGER NOT NULL DEFAULT 0, source_mock_id INTEGER NOT NULL DEFAULT 0, interval_days INTEGER NOT NULL DEFAULT 0, ease_factor REAL NOT NULL DEFAULT 2.50, repetitions INTEGER NOT NULL DEFAULT 0, next_review TEXT NOT NULL, last_review TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL);`,
		`CREATE TABLE study_sessions (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, subject_id INTEGER NOT NULL DEFAULT 0, subject TEXT NOT NULL, minutes INTEGER NOT NULL, notes TEXT NOT NULL DEFAULT '', target_kind TEXT NOT NULL DEFAULT '', target_id INTEGER NOT NULL DEFAULT 0, target_title TEXT NOT NULL DEFAULT '', completed_at TEXT NOT NULL);`,
		`CREATE TABLE period_snapshots (academic_year TEXT NOT NULL, period INTEGER NOT NULL, grading_scale TEXT NOT NULL DEFAULT '5', threshold_1 REAL NOT NULL DEFAULT 2.5, threshold_2 REAL NOT NULL DEFAULT 3.5, threshold_3 REAL NOT NULL DEFAULT 4.5, frozen_at TEXT NOT NULL, overall_avg REAL NOT NULL DEFAULT 0, subjects TEXT NOT NULL DEFAULT '[]', buckets TEXT NOT NULL DEFAULT '[]', PRIMARY KEY (academic_year, period));`,
		`CREATE TABLE undo_log (id INTEGER PRIMARY KEY AUTOINCREMENT, origin TEXT NOT NULL, label TEXT NOT NULL, created_at TEXT NOT NULL, diff_json TEXT NOT NULL DEFAULT '{}', state_blob BLOB NOT NULL);`,
		`CREATE TABLE bot_users (user_id INTEGER PRIMARY KEY, chat_id INTEGER NOT NULL, username TEXT NOT NULL DEFAULT '', first_name TEXT NOT NULL DEFAULT '', paired_at TEXT NOT NULL);`,
		`CREATE TABLE bot_state (key TEXT PRIMARY KEY, value TEXT NOT NULL);`,
		`INSERT INTO config VALUES (1, 'Alex', '{"language":"en","theme":"auto","operational_year":"2026/2027","weight_profile":"school","lesson_duration_min":45,"notifications":true,"focus_daily_goal_min":60,"focus_weekly_goal_min":300,"rest_weekdays":[6]}', '', '` + now.Format(time.RFC3339Nano) + `', 1);`,
		`INSERT INTO academic_years VALUES ('2026/2027', '5', 'quarters', 2.5, 3.5, 4.5, '[1,1,1,1]');`,
		`INSERT INTO subjects VALUES (1, '2026/2027', 'Physics', '', '', 0, 0, 'points', '', 0, '', '` + now.Format(time.RFC3339Nano) + `');`,
		`INSERT INTO exam_prep_tracks VALUES (5, '2026/2027', 0, 1, 'Physics', 'EGE Physics', 'ЕГЭ', 90, 100, '2027-06-01', '[]', '[{"id":1,"date":"2026-12-20","scaled_score":78,"duration_min":120}]', '` + now.Format(time.RFC3339Nano) + `');`,
		`INSERT INTO review_cards VALUES (10, '2026/2027', 1, 'Physics', 'F = ma', 'Newton 2nd', 0, 0, 5, 1, 3, 2.5, 2, '2026-12-25', '', '` + now.Format(time.RFC3339Nano) + `');`,
		`PRAGMA user_version = 13;`,
	}
	for _, s := range stmts {
		if _, err := rawDB.Exec(s); err != nil {
			_ = rawDB.Close()
			t.Fatalf("seed v13 stmt failed: %v\nSQL: %s", err, s)
		}
	}
	_ = rawDB.Close()

	// 1. Read-only open on v13 must succeed cleanly without altering user_version.
	ro, err := OpenSQLiteReadOnly(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLiteReadOnly on v13: %v", err)
	}
	dRO, err := ro.Load()
	_ = ro.Close()
	if err != nil {
		t.Fatalf("RO Load v13: %v", err)
	}
	if len(dRO.ReviewCards) != 1 || dRO.ReviewCards[0].ExamTrackID != 5 {
		t.Fatalf("expected v13 RO backfill ExamTrackID=5, got %+v", dRO.ReviewCards)
	}

	// 2. Read-write open migrates v13 -> v14 safely.
	rw, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite migrate v13->v14: %v", err)
	}
	defer rw.Close()

	ver, err := rw.schemaVersion()
	if err != nil || ver != domain.CurrentSchemaVersion {
		t.Fatalf("expected migrated user_version=%d, got %d err=%v", domain.CurrentSchemaVersion, ver, err)
	}
	d, err := rw.Load()
	if err != nil {
		t.Fatalf("Load migrated v14: %v", err)
	}
	if len(d.ExamPrepTracks) != 1 || len(d.ExamPrepTracks[0].Mocks) != 1 || d.ExamPrepTracks[0].Mocks[0].ScaledScore != 78 {
		t.Fatalf("existing mock lost during migration: %+v", d.ExamPrepTracks)
	}
	if len(d.ReviewCards) != 1 || d.ReviewCards[0].ExamTrackID != 5 || d.ReviewCards[0].Prompt != "F = ma" {
		t.Fatalf("existing review card lost or unbackfilled: %+v", d.ReviewCards)
	}

	// 3. Persist new v14 fields and verify round-trip.
	if _, err := rw.UpdateWithMeta(domain.OriginTUI, "Add v14 card", func(dd *domain.Diary) error {
		id := dd.AddReviewCard(domain.ReviewCardInput{
			Subject:     "Physics",
			Deck:        "Dynamics",
			Tags:        []string{"newton", "exam"},
			Prompt:      "p = {{m*v::momentum}}",
			ExamTrackID: 5,
		}, now)
		_, _ = dd.ReviewCardGradeSM2(id, 1, now)
		return nil
	}); err != nil {
		t.Fatalf("Update v14 fields: %v", err)
	}
	reloaded, _, err := rw.Reload()
	if err != nil || len(reloaded.ReviewCards) != 2 {
		t.Fatalf("Reload v14 failed: %v", err)
	}
	c := reloaded.ReviewCards[1]
	if c.Deck != "Dynamics" || len(c.Tags) != 2 || c.Lapses != 1 || c.TotalReviews != 1 || c.ExamTrackID != 5 {
		t.Fatalf("v14 fields did not round-trip: %+v", c)
	}
}
