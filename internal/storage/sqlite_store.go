package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	_ "modernc.org/sqlite"

	"ediary/internal/domain"
)

// SQLiteStore persists diary data in a normalized SQLite database using WAL mode
// and explicit PRAGMA user_version schema migrations.
type SQLiteStore struct {
	db          *sql.DB
	path        string
	defaultLang string
}

func OpenSQLite(path, defaultLang string) (*SQLiteStore, error) {
	if path != ":memory:" {
		dir := filepath.Dir(path)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return nil, err
			}
		}
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	s := &SQLiteStore{db: db, path: path, defaultLang: defaultLang}
	if err := s.initAndMigrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *SQLiteStore) Path() string { return s.path }
func (s *SQLiteStore) Kind() string { return "SQLite" }
func (s *SQLiteStore) Close() error { return s.db.Close() }

func (s *SQLiteStore) schemaVersion() (int, error) {
	var ver int
	if err := s.db.QueryRow(`PRAGMA user_version;`).Scan(&ver); err != nil {
		return 0, err
	}
	return ver, nil
}

func (s *SQLiteStore) setSchemaVersion(ver int) error {
	_, err := s.db.Exec(fmt.Sprintf(`PRAGMA user_version = %d;`, ver))
	return err
}

func (s *SQLiteStore) initAndMigrate() error {
	baseStmts := []string{
		`PRAGMA journal_mode = WAL;`,
		`PRAGMA busy_timeout = 5000;`,
		`PRAGMA synchronous = NORMAL;`,
		`PRAGMA foreign_keys = ON;`,
		`CREATE TABLE IF NOT EXISTS meta (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS grades (
			id      INTEGER PRIMARY KEY,
			subject TEXT NOT NULL,
			value   INTEGER NOT NULL,
			weight  REAL NOT NULL DEFAULT 1.0,
			quarter INTEGER NOT NULL,
			comment TEXT NOT NULL DEFAULT '',
			draft   INTEGER NOT NULL DEFAULT 0,
			date    TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS remarks (
			id       INTEGER PRIMARY KEY,
			subject  TEXT NOT NULL,
			quarter  INTEGER NOT NULL,
			text     TEXT NOT NULL DEFAULT '',
			resolved INTEGER NOT NULL DEFAULT 0,
			date     TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS homeworks (
			id       INTEGER PRIMARY KEY,
			subject  TEXT NOT NULL,
			task     TEXT NOT NULL,
			due_date TEXT NOT NULL,
			priority INTEGER NOT NULL DEFAULT 0,
			done     INTEGER NOT NULL DEFAULT 0,
			created  TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS schedule (
			id          INTEGER PRIMARY KEY,
			day         INTEGER NOT NULL,
			start_time  TEXT NOT NULL,
			subject     TEXT NOT NULL,
			room        TEXT NOT NULL DEFAULT '',
			week_parity INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE TABLE IF NOT EXISTS exams (
			id       INTEGER PRIMARY KEY,
			subject  TEXT NOT NULL,
			title    TEXT NOT NULL,
			kind     TEXT NOT NULL DEFAULT 'Test',
			date     TEXT NOT NULL,
			room     TEXT NOT NULL DEFAULT '',
			notes    TEXT NOT NULL DEFAULT '',
			prepared INTEGER NOT NULL DEFAULT 0,
			created  TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS subject_notes (
			subject      TEXT PRIMARY KEY,
			teacher      TEXT NOT NULL DEFAULT '',
			notes        TEXT NOT NULL DEFAULT '',
			target_grade INTEGER NOT NULL DEFAULT 0,
			updated_at   TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS study_sessions (
			id           INTEGER PRIMARY KEY,
			subject      TEXT NOT NULL,
			minutes      INTEGER NOT NULL,
			notes        TEXT NOT NULL DEFAULT '',
			target_kind  TEXT NOT NULL DEFAULT '',
			target_id    INTEGER NOT NULL DEFAULT 0,
			target_title TEXT NOT NULL DEFAULT '',
			completed_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS quarter_snapshots (
			quarter     INTEGER PRIMARY KEY,
			frozen_at   TEXT NOT NULL,
			overall_avg REAL NOT NULL DEFAULT 0,
			subjects    TEXT NOT NULL DEFAULT '[]'
		);`,
		`CREATE INDEX IF NOT EXISTS idx_grades_quarter_date ON grades(quarter, date);`,
		`CREATE INDEX IF NOT EXISTS idx_remarks_quarter_date ON remarks(quarter, date);`,
		`CREATE INDEX IF NOT EXISTS idx_schedule_day_time ON schedule(day, start_time);`,
		`CREATE INDEX IF NOT EXISTS idx_exams_date ON exams(date);`,
		`CREATE INDEX IF NOT EXISTS idx_study_sessions_date ON study_sessions(completed_at);`,
	}

	for _, q := range baseStmts {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("init schema: %w", err)
		}
	}

	ver, err := s.schemaVersion()
	if err != nil {
		return err
	}

	// Migration v0/v1 -> v2: ensure all v2.x columns exist on legacy databases.
	if ver < 2 {
		v2Cols := []struct {
			table, column, def string
		}{
			{"subject_notes", "target_grade", "INTEGER NOT NULL DEFAULT 0"},
			{"grades", "draft", "INTEGER NOT NULL DEFAULT 0"},
			{"schedule", "week_parity", "INTEGER NOT NULL DEFAULT 0"},
			{"study_sessions", "target_kind", "TEXT NOT NULL DEFAULT ''"},
			{"study_sessions", "target_id", "INTEGER NOT NULL DEFAULT 0"},
			{"study_sessions", "target_title", "TEXT NOT NULL DEFAULT ''"},
		}
		for _, col := range v2Cols {
			if err := s.ensureColumn(col.table, col.column, col.def); err != nil {
				return fmt.Errorf("migrate v2 (%s.%s): %w", col.table, col.column, err)
			}
		}
		if err := s.setSchemaVersion(2); err != nil {
			return err
		}
		ver = 2
	}

	// Migration v2 -> v3: move legacy v2.9 remarks stored in grades(is_remark=1 or value=0)
	// into the dedicated remarks table and stamp PRAGMA user_version = 3.
	if ver < domain.CurrentSchemaVersion {
		if err := s.migrateLegacyRemarksToV3(); err != nil {
			return fmt.Errorf("migrate v3 remarks: %w", err)
		}
		if err := s.setSchemaVersion(domain.CurrentSchemaVersion); err != nil {
			return err
		}
	}

	return nil
}

func (s *SQLiteStore) migrateLegacyRemarksToV3() error {
	hasIsRemark, err := s.hasColumn("grades", "is_remark")
	if err != nil {
		return err
	}

	whereClause := `value = 0`
	if hasIsRemark {
		whereClause = `is_remark != 0 OR value = 0`
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var maxRemarkID int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM remarks`).Scan(&maxRemarkID); err != nil {
		return err
	}

	rows, err := tx.Query(`SELECT id, subject, quarter, comment, date FROM grades WHERE ` + whereClause + ` ORDER BY id ASC`)
	if err != nil {
		return err
	}
	type legacyRem struct {
		gradeID int
		subject string
		quarter int
		text    string
		date    string
	}
	var toMove []legacyRem
	for rows.Next() {
		var r legacyRem
		if err := rows.Scan(&r.gradeID, &r.subject, &r.quarter, &r.text, &r.date); err != nil {
			_ = rows.Close()
			return err
		}
		toMove = append(toMove, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	if len(toMove) > 0 {
		insStmt, err := tx.Prepare(`INSERT INTO remarks(id, subject, quarter, text, resolved, date) VALUES(?, ?, ?, ?, 0, ?)`)
		if err != nil {
			return err
		}
		defer insStmt.Close()

		delStmt, err := tx.Prepare(`DELETE FROM grades WHERE id = ?`)
		if err != nil {
			return err
		}
		defer delStmt.Close()

		nextID := maxRemarkID + 1
		for _, r := range toMove {
			if _, err := insStmt.Exec(nextID, r.subject, r.quarter, r.text, r.date); err != nil {
				return err
			}
			if _, err := delStmt.Exec(r.gradeID); err != nil {
				return err
			}
			nextID++
		}

		if _, err := tx.Exec(
			`INSERT INTO meta(key, value) VALUES('next_remark_id', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
			strconv.Itoa(nextID),
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *SQLiteStore) hasColumn(table, column string) (bool, error) {
	rows, err := s.db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cid       int
			name      string
			colType   string
			notNull   int
			dfltValue sql.NullString
			pk        int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (s *SQLiteStore) ensureColumn(table, column, definition string) error {
	exists, err := s.hasColumn(table, column)
	if err != nil || exists {
		return err
	}
	_, err = s.db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, definition))
	return err
}

// Backup creates a consistent standalone SQLite snapshot using VACUUM INTO
// and retains at most MaxBackups recent snapshots.
func (s *SQLiteStore) Backup() (string, error) {
	if s.path == ":memory:" {
		return "", fmt.Errorf("cannot back up an in-memory SQLite database")
	}
	dir, target, prefix, ext, err := makeBackupPath(s.path)
	if err != nil {
		return "", err
	}
	if _, err := s.db.Exec(`VACUUM INTO ?`, target); err != nil {
		return "", err
	}
	pruneBackups(dir, prefix, ext, MaxBackups)
	return target, nil
}

func (s *SQLiteStore) Load() (*domain.Diary, error) {
	var initCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM meta WHERE key = 'initialized'`).Scan(&initCount); err != nil {
		return nil, err
	}
	if initCount == 0 {
		d := domain.NewDemoDiary(s.defaultLang)
		if err := s.Save(d); err != nil {
			return nil, err
		}
		return d, nil
	}

	d := &domain.Diary{
		SchemaVersion: domain.CurrentSchemaVersion,
		Settings:      domain.DefaultSettings(),
	}

	metaRows, err := s.db.Query(`SELECT key, value FROM meta`)
	if err != nil {
		return nil, err
	}
	defer metaRows.Close()

	for metaRows.Next() {
		var k, v string
		if err := metaRows.Scan(&k, &v); err != nil {
			return nil, err
		}
		switch k {
		case "owner":
			d.Owner = v
		case "language":
			d.Settings.Language = v
		case "theme":
			d.Settings.Theme = v
		case "weight_profile":
			d.Settings.WeightProfile = v
		case "notifications":
			d.Settings.SetNotifications(v != "0" && v != "false")
		case "threshold_3":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				d.Settings.Threshold3 = f
			}
		case "threshold_4":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				d.Settings.Threshold4 = f
			}
		case "threshold_5":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				d.Settings.Threshold5 = f
			}
		case "updated_at":
			if t, err := parseStoredTime(v); err == nil {
				d.UpdatedAt = t
			}
		case "next_grade_id":
			if n, err := strconv.Atoi(v); err == nil {
				d.NextGradeID = n
			}
		case "next_remark_id":
			if n, err := strconv.Atoi(v); err == nil {
				d.NextRemarkID = n
			}
		case "next_hw_id":
			if n, err := strconv.Atoi(v); err == nil {
				d.NextHWID = n
			}
		case "next_lesson_id":
			if n, err := strconv.Atoi(v); err == nil {
				d.NextLessonID = n
			}
		case "next_exam_id":
			if n, err := strconv.Atoi(v); err == nil {
				d.NextExamID = n
			}
		case "next_session_id":
			if n, err := strconv.Atoi(v); err == nil {
				d.NextSessionID = n
			}
		}
	}
	if err := metaRows.Err(); err != nil {
		return nil, err
	}

	gRows, err := s.db.Query(`SELECT id, subject, value, weight, quarter, comment, draft, date FROM grades ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer gRows.Close()
	for gRows.Next() {
		var g domain.Grade
		var draft int
		var dateStr string
		if err := gRows.Scan(&g.ID, &g.Subject, &g.Value, &g.Weight, &g.Quarter, &g.Comment, &draft, &dateStr); err != nil {
			return nil, err
		}
		g.Draft = draft != 0
		if t, err := parseStoredTime(dateStr); err == nil {
			g.Date = t
		}
		d.Grades = append(d.Grades, g)
	}
	if err := gRows.Err(); err != nil {
		return nil, err
	}

	rRows, err := s.db.Query(`SELECT id, subject, quarter, text, resolved, date FROM remarks ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rRows.Close()
	for rRows.Next() {
		var r domain.Remark
		var resolved int
		var dateStr string
		if err := rRows.Scan(&r.ID, &r.Subject, &r.Quarter, &r.Text, &resolved, &dateStr); err != nil {
			return nil, err
		}
		r.Resolved = resolved != 0
		if t, err := parseStoredTime(dateStr); err == nil {
			r.Date = t
		}
		d.Remarks = append(d.Remarks, r)
	}
	if err := rRows.Err(); err != nil {
		return nil, err
	}

	hRows, err := s.db.Query(`SELECT id, subject, task, due_date, priority, done, created FROM homeworks ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer hRows.Close()
	for hRows.Next() {
		var h domain.Homework
		var prio, done int
		var createdStr string
		if err := hRows.Scan(&h.ID, &h.Subject, &h.Task, &h.DueDate, &prio, &done, &createdStr); err != nil {
			return nil, err
		}
		h.Priority = prio != 0
		h.Done = done != 0
		if t, err := parseStoredTime(createdStr); err == nil {
			h.Created = t
		}
		d.Homeworks = append(d.Homeworks, h)
	}
	if err := hRows.Err(); err != nil {
		return nil, err
	}

	lRows, err := s.db.Query(`SELECT id, day, start_time, subject, room, week_parity FROM schedule ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer lRows.Close()
	for lRows.Next() {
		var l domain.Lesson
		if err := lRows.Scan(&l.ID, &l.Day, &l.StartTime, &l.Subject, &l.Room, &l.WeekParity); err != nil {
			return nil, err
		}
		d.Schedule = append(d.Schedule, l)
	}
	if err := lRows.Err(); err != nil {
		return nil, err
	}

	eRows, err := s.db.Query(`SELECT id, subject, title, kind, date, room, notes, prepared, created FROM exams ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer eRows.Close()
	for eRows.Next() {
		var ex domain.Exam
		var prep int
		var createdStr string
		if err := eRows.Scan(&ex.ID, &ex.Subject, &ex.Title, &ex.Kind, &ex.Date, &ex.Room, &ex.Notes, &prep, &createdStr); err != nil {
			return nil, err
		}
		ex.Prepared = prep != 0
		if t, err := parseStoredTime(createdStr); err == nil {
			ex.Created = t
		}
		d.Exams = append(d.Exams, ex)
	}
	if err := eRows.Err(); err != nil {
		return nil, err
	}

	nRows, err := s.db.Query(`SELECT subject, teacher, notes, target_grade, updated_at FROM subject_notes ORDER BY subject ASC`)
	if err != nil {
		return nil, err
	}
	defer nRows.Close()
	for nRows.Next() {
		var n domain.SubjectNote
		var updStr string
		if err := nRows.Scan(&n.Subject, &n.Teacher, &n.Notes, &n.TargetGrade, &updStr); err != nil {
			return nil, err
		}
		if t, err := parseStoredTime(updStr); err == nil {
			n.UpdatedAt = t
		}
		d.Notes = append(d.Notes, n)
	}
	if err := nRows.Err(); err != nil {
		return nil, err
	}

	sRows, err := s.db.Query(`SELECT id, subject, minutes, notes, target_kind, target_id, target_title, completed_at FROM study_sessions ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer sRows.Close()
	for sRows.Next() {
		var sess domain.StudySession
		var compStr string
		if err := sRows.Scan(&sess.ID, &sess.Subject, &sess.Minutes, &sess.Notes, &sess.TargetKind, &sess.TargetID, &sess.TargetTitle, &compStr); err != nil {
			return nil, err
		}
		if t, err := parseStoredTime(compStr); err == nil {
			sess.CompletedAt = t
		}
		d.StudySessions = append(d.StudySessions, sess)
	}
	if err := sRows.Err(); err != nil {
		return nil, err
	}

	qRows, err := s.db.Query(`SELECT quarter, frozen_at, overall_avg, subjects FROM quarter_snapshots ORDER BY quarter ASC`)
	if err != nil {
		return nil, err
	}
	defer qRows.Close()
	for qRows.Next() {
		var snap domain.QuarterSnapshot
		var frozenStr, subjectsJSON string
		if err := qRows.Scan(&snap.Quarter, &frozenStr, &snap.OverallAvg, &subjectsJSON); err != nil {
			return nil, err
		}
		if t, err := parseStoredTime(frozenStr); err == nil {
			snap.FrozenAt = t
		}
		if subjectsJSON != "" {
			_ = json.Unmarshal([]byte(subjectsJSON), &snap.Subjects)
		}
		d.QuarterSnapshots = append(d.QuarterSnapshots, snap)
	}
	if err := qRows.Err(); err != nil {
		return nil, err
	}

	d.Normalize()
	return d, nil
}

func (s *SQLiteStore) Save(d *domain.Diary) error {
	d.SchemaVersion = domain.CurrentSchemaVersion
	d.UpdatedAt = time.Now()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	metaEntries := map[string]string{
		"initialized":     "1",
		"schema_version":  strconv.Itoa(domain.CurrentSchemaVersion),
		"owner":           d.Owner,
		"language":        d.Settings.Language,
		"theme":           d.Settings.Theme,
		"weight_profile":  d.Settings.WeightProfile,
		"notifications":   strconv.Itoa(boolToInt(d.Settings.NotificationsEnabled())),
		"threshold_3":     strconv.FormatFloat(d.Settings.Threshold3, 'f', 2, 64),
		"threshold_4":     strconv.FormatFloat(d.Settings.Threshold4, 'f', 2, 64),
		"threshold_5":     strconv.FormatFloat(d.Settings.Threshold5, 'f', 2, 64),
		"updated_at":      d.UpdatedAt.Format(time.RFC3339Nano),
		"next_grade_id":   strconv.Itoa(d.NextGradeID),
		"next_remark_id":  strconv.Itoa(d.NextRemarkID),
		"next_hw_id":      strconv.Itoa(d.NextHWID),
		"next_lesson_id":  strconv.Itoa(d.NextLessonID),
		"next_exam_id":    strconv.Itoa(d.NextExamID),
		"next_session_id": strconv.Itoa(d.NextSessionID),
	}

	metaStmt, err := tx.Prepare(`INSERT INTO meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`)
	if err != nil {
		return err
	}
	defer metaStmt.Close()
	for k, v := range metaEntries {
		if _, err := metaStmt.Exec(k, v); err != nil {
			return err
		}
	}

	for _, table := range []string{"grades", "remarks", "homeworks", "schedule", "exams", "subject_notes", "study_sessions", "quarter_snapshots"} {
		if _, err := tx.Exec("DELETE FROM " + table); err != nil {
			return err
		}
	}

	gStmt, err := tx.Prepare(`INSERT INTO grades(id, subject, value, weight, quarter, comment, draft, date) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer gStmt.Close()
	for _, g := range d.Grades {
		if _, err := gStmt.Exec(g.ID, g.Subject, g.Value, domain.NormalizeWeight(g.Weight), g.Quarter, g.Comment, boolToInt(g.Draft), g.Date.Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}

	rStmt, err := tx.Prepare(`INSERT INTO remarks(id, subject, quarter, text, resolved, date) VALUES(?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer rStmt.Close()
	for _, r := range d.Remarks {
		if _, err := rStmt.Exec(r.ID, r.Subject, r.Quarter, r.Text, boolToInt(r.Resolved), r.Date.Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}

	hStmt, err := tx.Prepare(`INSERT INTO homeworks(id, subject, task, due_date, priority, done, created) VALUES(?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer hStmt.Close()
	for _, h := range d.Homeworks {
		if _, err := hStmt.Exec(h.ID, h.Subject, h.Task, h.DueDate, boolToInt(h.Priority), boolToInt(h.Done), h.Created.Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}

	lStmt, err := tx.Prepare(`INSERT INTO schedule(id, day, start_time, subject, room, week_parity) VALUES(?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer lStmt.Close()
	for _, l := range d.Schedule {
		if _, err := lStmt.Exec(l.ID, l.Day, l.StartTime, l.Subject, l.Room, domain.NormalizeWeekParity(l.WeekParity)); err != nil {
			return err
		}
	}

	eStmt, err := tx.Prepare(`INSERT INTO exams(id, subject, title, kind, date, room, notes, prepared, created) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer eStmt.Close()
	for _, ex := range d.Exams {
		if _, err := eStmt.Exec(ex.ID, ex.Subject, ex.Title, ex.Kind, ex.Date, ex.Room, ex.Notes, boolToInt(ex.Prepared), ex.Created.Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}

	nStmt, err := tx.Prepare(`INSERT INTO subject_notes(subject, teacher, notes, target_grade, updated_at) VALUES(?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer nStmt.Close()
	for _, n := range d.Notes {
		if _, err := nStmt.Exec(n.Subject, n.Teacher, n.Notes, n.TargetGrade, n.UpdatedAt.Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}

	sStmt, err := tx.Prepare(`INSERT INTO study_sessions(id, subject, minutes, notes, target_kind, target_id, target_title, completed_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer sStmt.Close()
	for _, sess := range d.StudySessions {
		if _, err := sStmt.Exec(sess.ID, sess.Subject, sess.Minutes, sess.Notes, sess.TargetKind, sess.TargetID, sess.TargetTitle, sess.CompletedAt.Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}

	qStmt, err := tx.Prepare(`INSERT INTO quarter_snapshots(quarter, frozen_at, overall_avg, subjects) VALUES(?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer qStmt.Close()
	for _, snap := range d.QuarterSnapshots {
		rawSubs, err := json.Marshal(snap.Subjects)
		if err != nil {
			return err
		}
		if _, err := qStmt.Exec(snap.Quarter, snap.FrozenAt.Format(time.RFC3339Nano), snap.OverallAvg, string(rawSubs)); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func parseStoredTime(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	return time.ParseInLocation("2006-01-02", s, time.Local)
}
