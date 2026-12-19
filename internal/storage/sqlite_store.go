package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"ediary/internal/domain"
)

// SQLiteStore persists diary data in a clean v4.0 SQLite database (PRAGMA user_version = 5)
// using WAL mode, PRAGMA quick_check integrity checks, and incremental per-table Save diffs.
type SQLiteStore struct {
	db          *sql.DB
	path        string
	defaultLang string
	lastSaved   *domain.Diary
}

func OpenSQLite(path, defaultLang string) (*SQLiteStore, error) {
	if path != ":memory:" {
		path = ExpandUserPath(path)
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
	if err := s.quickCheck(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *SQLiteStore) Path() string { return s.path }
func (s *SQLiteStore) Kind() string { return "SQLite" }
func (s *SQLiteStore) Close() error { return s.db.Close() }

func (s *SQLiteStore) quickCheck() error {
	var result string
	if err := s.db.QueryRow(`PRAGMA quick_check(1);`).Scan(&result); err != nil {
		return fmt.Errorf("%w: %v", ErrDatabaseCorrupted, err)
	}
	if !strings.EqualFold(strings.TrimSpace(result), "ok") {
		return fmt.Errorf("%w: %s", ErrDatabaseCorrupted, result)
	}
	return nil
}

func (s *SQLiteStore) schemaVersion() (int, error) {
	var ver int
	if err := s.db.QueryRow(`PRAGMA user_version;`).Scan(&ver); err != nil {
		return 0, fmt.Errorf("%w: %v", ErrDatabaseCorrupted, err)
	}
	return ver, nil
}

func (s *SQLiteStore) initSchema() error {
	ver, err := s.schemaVersion()
	if err != nil {
		return err
	}
	if ver != 0 && ver != domain.CurrentSchemaVersion {
		return fmt.Errorf("%w: found schema v%d, expected v%d (start with a fresh DB or restore a v4.0 backup)",
			ErrUnsupportedSchema, ver, domain.CurrentSchemaVersion)
	}

	stmts := []string{
		`PRAGMA journal_mode = WAL;`,
		`PRAGMA busy_timeout = 5000;`,
		`PRAGMA synchronous = NORMAL;`,
		`PRAGMA foreign_keys = ON;`,
		`CREATE TABLE IF NOT EXISTS meta (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS academic_years (
			year TEXT PRIMARY KEY
		);`,
		`CREATE TABLE IF NOT EXISTS grades (
			id            INTEGER PRIMARY KEY,
			academic_year TEXT NOT NULL,
			subject       TEXT NOT NULL,
			value         INTEGER NOT NULL,
			weight        REAL NOT NULL DEFAULT 1.0,
			period        INTEGER NOT NULL,
			category      TEXT NOT NULL DEFAULT '',
			comment       TEXT NOT NULL DEFAULT '',
			draft         INTEGER NOT NULL DEFAULT 0,
			date          TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS remarks (
			id            INTEGER PRIMARY KEY,
			academic_year TEXT NOT NULL,
			subject       TEXT NOT NULL,
			period        INTEGER NOT NULL,
			text          TEXT NOT NULL DEFAULT '',
			resolved      INTEGER NOT NULL DEFAULT 0,
			date          TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS attendance (
			id            INTEGER PRIMARY KEY,
			academic_year TEXT NOT NULL,
			subject       TEXT NOT NULL,
			period        INTEGER NOT NULL,
			kind          TEXT NOT NULL DEFAULT 'absent',
			lessons       INTEGER NOT NULL DEFAULT 1,
			reason        TEXT NOT NULL DEFAULT '',
			date          TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS homeworks (
			id         INTEGER PRIMARY KEY,
			subject    TEXT NOT NULL,
			task       TEXT NOT NULL,
			due_date   TEXT NOT NULL,
			priority   INTEGER NOT NULL DEFAULT 0,
			done       INTEGER NOT NULL DEFAULT 0,
			recurrence TEXT NOT NULL DEFAULT '',
			subtasks   TEXT NOT NULL DEFAULT '[]',
			created    TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS schedule (
			id          INTEGER PRIMARY KEY,
			day         INTEGER NOT NULL,
			start_time  TEXT NOT NULL,
			subject     TEXT NOT NULL,
			room        TEXT NOT NULL DEFAULT '',
			week_parity INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE TABLE IF NOT EXISTS bell_schedule (
			lesson_number INTEGER PRIMARY KEY,
			start_time    TEXT NOT NULL,
			end_time      TEXT NOT NULL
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
		`CREATE TABLE IF NOT EXISTS period_snapshots (
			academic_year TEXT NOT NULL,
			period        INTEGER NOT NULL,
			frozen_at     TEXT NOT NULL,
			overall_avg   REAL NOT NULL DEFAULT 0,
			subjects      TEXT NOT NULL DEFAULT '[]',
			PRIMARY KEY (academic_year, period)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_grades_year_period_date ON grades(academic_year, period, date);`,
		`CREATE INDEX IF NOT EXISTS idx_remarks_year_period_date ON remarks(academic_year, period, date);`,
		`CREATE INDEX IF NOT EXISTS idx_attendance_year_period_date ON attendance(academic_year, period, date);`,
		`CREATE INDEX IF NOT EXISTS idx_schedule_day_time ON schedule(day, start_time);`,
		`CREATE INDEX IF NOT EXISTS idx_exams_date ON exams(date);`,
		`CREATE INDEX IF NOT EXISTS idx_study_sessions_date ON study_sessions(completed_at);`,
	}

	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("init schema: %w", err)
		}
	}

	if ver == 0 {
		if _, err := s.db.Exec(fmt.Sprintf(`PRAGMA user_version = %d;`, domain.CurrentSchemaVersion)); err != nil {
			return err
		}
	}
	return nil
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
		case "grading_scale":
			d.Settings.GradingScale = v
		case "period_mode":
			d.Settings.PeriodMode = v
		case "active_year":
			d.Settings.ActiveYear = v
		case "weight_profile":
			d.Settings.WeightProfile = v
		case "lesson_duration_min":
			if n, err := strconv.Atoi(v); err == nil {
				d.Settings.LessonDurationMin = n
			}
		case "notifications":
			d.Settings.Notifications = v != "0" && v != "false"
		case "threshold_1":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				d.Settings.Thresholds[0] = f
			}
		case "threshold_2":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				d.Settings.Thresholds[1] = f
			}
		case "threshold_3":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				d.Settings.Thresholds[2] = f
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
		case "next_attendance_id":
			if n, err := strconv.Atoi(v); err == nil {
				d.NextAttendanceID = n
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

	yRows, err := s.db.Query(`SELECT year FROM academic_years ORDER BY year ASC`)
	if err != nil {
		return nil, err
	}
	defer yRows.Close()
	for yRows.Next() {
		var y string
		if err := yRows.Scan(&y); err != nil {
			return nil, err
		}
		d.Years = append(d.Years, y)
	}
	if err := yRows.Err(); err != nil {
		return nil, err
	}

	gRows, err := s.db.Query(`SELECT id, academic_year, subject, value, weight, period, category, comment, draft, date FROM grades ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer gRows.Close()
	for gRows.Next() {
		var g domain.Grade
		var draft int
		var dateStr string
		if err := gRows.Scan(&g.ID, &g.AcademicYear, &g.Subject, &g.Value, &g.Weight, &g.Period, &g.Category, &g.Comment, &draft, &dateStr); err != nil {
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

	rRows, err := s.db.Query(`SELECT id, academic_year, subject, period, text, resolved, date FROM remarks ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rRows.Close()
	for rRows.Next() {
		var r domain.Remark
		var resolved int
		var dateStr string
		if err := rRows.Scan(&r.ID, &r.AcademicYear, &r.Subject, &r.Period, &r.Text, &resolved, &dateStr); err != nil {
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

	aRows, err := s.db.Query(`SELECT id, academic_year, subject, period, kind, lessons, reason, date FROM attendance ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer aRows.Close()
	for aRows.Next() {
		var a domain.Attendance
		var dateStr string
		if err := aRows.Scan(&a.ID, &a.AcademicYear, &a.Subject, &a.Period, &a.Kind, &a.Lessons, &a.Reason, &dateStr); err != nil {
			return nil, err
		}
		if t, err := parseStoredTime(dateStr); err == nil {
			a.Date = t
		}
		d.Attendance = append(d.Attendance, a)
	}
	if err := aRows.Err(); err != nil {
		return nil, err
	}

	hRows, err := s.db.Query(`SELECT id, subject, task, due_date, priority, done, recurrence, subtasks, created FROM homeworks ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer hRows.Close()
	for hRows.Next() {
		var h domain.Homework
		var prio, done int
		var subJSON, createdStr string
		if err := hRows.Scan(&h.ID, &h.Subject, &h.Task, &h.DueDate, &prio, &done, &h.Recurrence, &subJSON, &createdStr); err != nil {
			return nil, err
		}
		h.Priority = prio != 0
		h.Done = done != 0
		if subJSON != "" && subJSON != "[]" {
			if err := json.Unmarshal([]byte(subJSON), &h.Subtasks); err != nil {
				return nil, fmt.Errorf("decode homework #%d subtasks: %w", h.ID, err)
			}
		}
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

	bRows, err := s.db.Query(`SELECT lesson_number, start_time, end_time FROM bell_schedule ORDER BY lesson_number ASC`)
	if err != nil {
		return nil, err
	}
	defer bRows.Close()
	for bRows.Next() {
		var bs domain.BellSlot
		if err := bRows.Scan(&bs.LessonNumber, &bs.StartTime, &bs.EndTime); err != nil {
			return nil, err
		}
		d.BellSchedule = append(d.BellSchedule, bs)
	}
	if err := bRows.Err(); err != nil {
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

	pRows, err := s.db.Query(`SELECT academic_year, period, frozen_at, overall_avg, subjects FROM period_snapshots ORDER BY academic_year ASC, period ASC`)
	if err != nil {
		return nil, err
	}
	defer pRows.Close()
	for pRows.Next() {
		var snap domain.PeriodSnapshot
		var frozenStr, subjectsJSON string
		if err := pRows.Scan(&snap.AcademicYear, &snap.Period, &frozenStr, &snap.OverallAvg, &subjectsJSON); err != nil {
			return nil, err
		}
		if t, err := parseStoredTime(frozenStr); err == nil {
			snap.FrozenAt = t
		}
		if subjectsJSON != "" {
			if err := json.Unmarshal([]byte(subjectsJSON), &snap.Subjects); err != nil {
				return nil, fmt.Errorf("decode period snapshot %s P%d subjects: %w", snap.AcademicYear, snap.Period, err)
			}
		}
		d.PeriodSnapshots = append(d.PeriodSnapshots, snap)
	}
	if err := pRows.Err(); err != nil {
		return nil, err
	}

	beforeNorm := d.Clone()
	beforeMeta := buildMetaMap(beforeNorm)
	d.Normalize()
	if domain.DiffDiaries(beforeNorm, d).IsEmpty() &&
		maps.Equal(beforeMeta, buildMetaMap(d)) &&
		recordTimestampsEqual(beforeNorm, d) {
		s.lastSaved = d.Clone()
	} else {
		s.lastSaved = nil
	}
	return d, nil
}

func recordTimestampsEqual(a, b *domain.Diary) bool {
	if len(a.Homeworks) != len(b.Homeworks) || len(a.Exams) != len(b.Exams) || len(a.Notes) != len(b.Notes) {
		return false
	}
	for i := range a.Homeworks {
		if !a.Homeworks[i].Created.Equal(b.Homeworks[i].Created) {
			return false
		}
	}
	for i := range a.Exams {
		if !a.Exams[i].Created.Equal(b.Exams[i].Created) {
			return false
		}
	}
	for i := range a.Notes {
		if !a.Notes[i].UpdatedAt.Equal(b.Notes[i].UpdatedAt) {
			return false
		}
	}
	return true
}

func buildMetaMap(d *domain.Diary) map[string]string {
	return map[string]string{
		"initialized":         "1",
		"schema_version":      strconv.Itoa(domain.CurrentSchemaVersion),
		"owner":               d.Owner,
		"language":            d.Settings.Language,
		"theme":               d.Settings.Theme,
		"grading_scale":       d.Settings.GradingScale,
		"period_mode":         d.Settings.PeriodMode,
		"active_year":         d.Settings.ActiveYear,
		"weight_profile":      d.Settings.WeightProfile,
		"lesson_duration_min": strconv.Itoa(d.Settings.LessonDurationMin),
		"notifications":       strconv.Itoa(boolToInt(d.Settings.Notifications)),
		"threshold_1":         strconv.FormatFloat(d.Settings.Thresholds[0], 'f', 2, 64),
		"threshold_2":         strconv.FormatFloat(d.Settings.Thresholds[1], 'f', 2, 64),
		"threshold_3":         strconv.FormatFloat(d.Settings.Thresholds[2], 'f', 2, 64),
		"updated_at":          d.UpdatedAt.Format(time.RFC3339Nano),
		"next_grade_id":       strconv.Itoa(d.NextGradeID),
		"next_remark_id":      strconv.Itoa(d.NextRemarkID),
		"next_attendance_id":  strconv.Itoa(d.NextAttendanceID),
		"next_hw_id":          strconv.Itoa(d.NextHWID),
		"next_lesson_id":      strconv.Itoa(d.NextLessonID),
		"next_exam_id":        strconv.Itoa(d.NextExamID),
		"next_session_id":     strconv.Itoa(d.NextSessionID),
	}
}

func (s *SQLiteStore) Save(d *domain.Diary) error {
	d.SchemaVersion = domain.CurrentSchemaVersion
	d.UpdatedAt = time.Now()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if s.lastSaved == nil {
		if err := s.saveFullTx(tx, d); err != nil {
			return err
		}
	} else {
		if err := s.saveIncrementalTx(tx, s.lastSaved, d); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	s.lastSaved = d.Clone()
	return nil
}

func (s *SQLiteStore) saveFullTx(tx *sql.Tx, d *domain.Diary) error {
	metaStmt, err := tx.Prepare(`INSERT INTO meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`)
	if err != nil {
		return err
	}
	defer metaStmt.Close()
	for k, v := range buildMetaMap(d) {
		if _, err := metaStmt.Exec(k, v); err != nil {
			return err
		}
	}

	for _, table := range []string{
		"academic_years", "grades", "remarks", "attendance", "homeworks",
		"schedule", "bell_schedule", "exams", "subject_notes", "study_sessions", "period_snapshots",
	} {
		if _, err := tx.Exec("DELETE FROM " + table); err != nil {
			return err
		}
	}

	if err := syncYearsTx(tx, nil, d.AcademicYears()); err != nil {
		return err
	}
	if err := syncGradesTx(tx, nil, d.Grades); err != nil {
		return err
	}
	if err := syncRemarksTx(tx, nil, d.Remarks); err != nil {
		return err
	}
	if err := syncAttendanceTx(tx, nil, d.Attendance); err != nil {
		return err
	}
	if err := syncHomeworksTx(tx, nil, d.Homeworks); err != nil {
		return err
	}
	if err := syncScheduleTx(tx, nil, d.Schedule); err != nil {
		return err
	}
	if err := syncBellsTx(tx, nil, d.BellSchedule); err != nil {
		return err
	}
	if err := syncExamsTx(tx, nil, d.Exams); err != nil {
		return err
	}
	if err := syncNotesTx(tx, nil, d.Notes); err != nil {
		return err
	}
	if err := syncStudySessionsTx(tx, nil, d.StudySessions); err != nil {
		return err
	}
	return syncSnapshotsTx(tx, nil, d.PeriodSnapshots)
}

func (s *SQLiteStore) saveIncrementalTx(tx *sql.Tx, prev, cur *domain.Diary) error {
	prevMeta := buildMetaMap(prev)
	curMeta := buildMetaMap(cur)

	var metaStmt *sql.Stmt
	for k, v := range curMeta {
		if prevMeta[k] == v {
			continue
		}
		if metaStmt == nil {
			var err error
			metaStmt, err = tx.Prepare(`INSERT INTO meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`)
			if err != nil {
				return err
			}
			defer metaStmt.Close()
		}
		if _, err := metaStmt.Exec(k, v); err != nil {
			return err
		}
	}

	if err := syncYearsTx(tx, prev.AcademicYears(), cur.AcademicYears()); err != nil {
		return err
	}
	if err := syncGradesTx(tx, prev.Grades, cur.Grades); err != nil {
		return err
	}
	if err := syncRemarksTx(tx, prev.Remarks, cur.Remarks); err != nil {
		return err
	}
	if err := syncAttendanceTx(tx, prev.Attendance, cur.Attendance); err != nil {
		return err
	}
	if err := syncHomeworksTx(tx, prev.Homeworks, cur.Homeworks); err != nil {
		return err
	}
	if err := syncScheduleTx(tx, prev.Schedule, cur.Schedule); err != nil {
		return err
	}
	if err := syncBellsTx(tx, prev.BellSchedule, cur.BellSchedule); err != nil {
		return err
	}
	if err := syncExamsTx(tx, prev.Exams, cur.Exams); err != nil {
		return err
	}
	if err := syncNotesTx(tx, prev.Notes, cur.Notes); err != nil {
		return err
	}
	if err := syncStudySessionsTx(tx, prev.StudySessions, cur.StudySessions); err != nil {
		return err
	}
	return syncSnapshotsTx(tx, prev.PeriodSnapshots, cur.PeriodSnapshots)
}

func syncYearsTx(tx *sql.Tx, prev, cur []string) error {
	if slices.Equal(prev, cur) {
		return nil
	}
	prevSet := make(map[string]struct{}, len(prev))
	for _, y := range prev {
		prevSet[y] = struct{}{}
	}
	curSet := make(map[string]struct{}, len(cur))
	for _, y := range cur {
		curSet[y] = struct{}{}
	}
	for _, y := range prev {
		if _, ok := curSet[y]; !ok {
			if _, err := tx.Exec(`DELETE FROM academic_years WHERE year = ?`, y); err != nil {
				return err
			}
		}
	}
	for _, y := range cur {
		if _, ok := prevSet[y]; !ok {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO academic_years(year) VALUES(?)`, y); err != nil {
				return err
			}
		}
	}
	return nil
}

func gradeRowEqual(a, b domain.Grade) bool {
	return a.ID == b.ID && a.AcademicYear == b.AcademicYear &&
		a.Subject == b.Subject && a.Value == b.Value &&
		domain.NormalizeWeight(a.Weight) == domain.NormalizeWeight(b.Weight) &&
		a.Period == b.Period && a.Category == b.Category &&
		a.Comment == b.Comment && a.Draft == b.Draft &&
		a.Date.Equal(b.Date)
}

func syncGradesTx(tx *sql.Tx, prev, cur []domain.Grade) error {
	if len(prev) == len(cur) {
		same := true
		for i := range cur {
			if !gradeRowEqual(prev[i], cur[i]) {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}

	prevByID := make(map[int]domain.Grade, len(prev))
	for _, g := range prev {
		prevByID[g.ID] = g
	}
	curIDs := make(map[int]struct{}, len(cur))
	for _, g := range cur {
		curIDs[g.ID] = struct{}{}
	}

	var delStmt *sql.Stmt
	for _, g := range prev {
		if _, exists := curIDs[g.ID]; !exists {
			if delStmt == nil {
				var err error
				delStmt, err = tx.Prepare(`DELETE FROM grades WHERE id = ?`)
				if err != nil {
					return err
				}
				defer delStmt.Close()
			}
			if _, err := delStmt.Exec(g.ID); err != nil {
				return err
			}
		}
	}

	var upsertStmt *sql.Stmt
	for _, g := range cur {
		if old, exists := prevByID[g.ID]; exists && gradeRowEqual(old, g) {
			continue
		}
		if upsertStmt == nil {
			var err error
			upsertStmt, err = tx.Prepare(`
				INSERT INTO grades(id, academic_year, subject, value, weight, period, category, comment, draft, date)
				VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET
					academic_year = excluded.academic_year,
					subject       = excluded.subject,
					value         = excluded.value,
					weight        = excluded.weight,
					period        = excluded.period,
					category      = excluded.category,
					comment       = excluded.comment,
					draft         = excluded.draft,
					date          = excluded.date
			`)
			if err != nil {
				return err
			}
			defer upsertStmt.Close()
		}
		if _, err := upsertStmt.Exec(
			g.ID, g.AcademicYear, g.Subject, g.Value, domain.NormalizeWeight(g.Weight),
			g.Period, domain.NormalizeGradeCategory(g.Category), g.Comment,
			boolToInt(g.Draft), g.Date.Format(time.RFC3339Nano),
		); err != nil {
			return err
		}
	}
	return nil
}

func remarkRowEqual(a, b domain.Remark) bool {
	return a.ID == b.ID && a.AcademicYear == b.AcademicYear &&
		a.Subject == b.Subject && a.Period == b.Period &&
		a.Text == b.Text && a.Resolved == b.Resolved && a.Date.Equal(b.Date)
}

func syncRemarksTx(tx *sql.Tx, prev, cur []domain.Remark) error {
	if len(prev) == len(cur) {
		same := true
		for i := range cur {
			if !remarkRowEqual(prev[i], cur[i]) {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}

	prevByID := make(map[int]domain.Remark, len(prev))
	for _, r := range prev {
		prevByID[r.ID] = r
	}
	curIDs := make(map[int]struct{}, len(cur))
	for _, r := range cur {
		curIDs[r.ID] = struct{}{}
	}

	var delStmt *sql.Stmt
	for _, r := range prev {
		if _, exists := curIDs[r.ID]; !exists {
			if delStmt == nil {
				var err error
				delStmt, err = tx.Prepare(`DELETE FROM remarks WHERE id = ?`)
				if err != nil {
					return err
				}
				defer delStmt.Close()
			}
			if _, err := delStmt.Exec(r.ID); err != nil {
				return err
			}
		}
	}

	var upsertStmt *sql.Stmt
	for _, r := range cur {
		if old, exists := prevByID[r.ID]; exists && remarkRowEqual(old, r) {
			continue
		}
		if upsertStmt == nil {
			var err error
			upsertStmt, err = tx.Prepare(`
				INSERT INTO remarks(id, academic_year, subject, period, text, resolved, date)
				VALUES(?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET
					academic_year = excluded.academic_year,
					subject       = excluded.subject,
					period        = excluded.period,
					text          = excluded.text,
					resolved      = excluded.resolved,
					date          = excluded.date
			`)
			if err != nil {
				return err
			}
			defer upsertStmt.Close()
		}
		if _, err := upsertStmt.Exec(r.ID, r.AcademicYear, r.Subject, r.Period, r.Text, boolToInt(r.Resolved), r.Date.Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	return nil
}

func attendanceRowEqual(a, b domain.Attendance) bool {
	return a.ID == b.ID && a.AcademicYear == b.AcademicYear &&
		a.Subject == b.Subject && a.Period == b.Period &&
		a.Kind == b.Kind && a.Lessons == b.Lessons && a.Reason == b.Reason && a.Date.Equal(b.Date)
}

func syncAttendanceTx(tx *sql.Tx, prev, cur []domain.Attendance) error {
	if len(prev) == len(cur) {
		same := true
		for i := range cur {
			if !attendanceRowEqual(prev[i], cur[i]) {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}

	prevByID := make(map[int]domain.Attendance, len(prev))
	for _, a := range prev {
		prevByID[a.ID] = a
	}
	curIDs := make(map[int]struct{}, len(cur))
	for _, a := range cur {
		curIDs[a.ID] = struct{}{}
	}

	var delStmt *sql.Stmt
	for _, a := range prev {
		if _, exists := curIDs[a.ID]; !exists {
			if delStmt == nil {
				var err error
				delStmt, err = tx.Prepare(`DELETE FROM attendance WHERE id = ?`)
				if err != nil {
					return err
				}
				defer delStmt.Close()
			}
			if _, err := delStmt.Exec(a.ID); err != nil {
				return err
			}
		}
	}

	var upsertStmt *sql.Stmt
	for _, a := range cur {
		if old, exists := prevByID[a.ID]; exists && attendanceRowEqual(old, a) {
			continue
		}
		if upsertStmt == nil {
			var err error
			upsertStmt, err = tx.Prepare(`
				INSERT INTO attendance(id, academic_year, subject, period, kind, lessons, reason, date)
				VALUES(?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET
					academic_year = excluded.academic_year,
					subject       = excluded.subject,
					period        = excluded.period,
					kind          = excluded.kind,
					lessons       = excluded.lessons,
					reason        = excluded.reason,
					date          = excluded.date
			`)
			if err != nil {
				return err
			}
			defer upsertStmt.Close()
		}
		if _, err := upsertStmt.Exec(a.ID, a.AcademicYear, a.Subject, a.Period, a.Kind, a.Lessons, a.Reason, a.Date.Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	return nil
}

func homeworkRowEqual(a, b domain.Homework) bool {
	return a.ID == b.ID && a.Subject == b.Subject && a.Task == b.Task &&
		a.DueDate == b.DueDate && a.Priority == b.Priority && a.Done == b.Done &&
		a.Recurrence == b.Recurrence && slices.Equal(a.Subtasks, b.Subtasks) &&
		a.Created.Equal(b.Created)
}

func syncHomeworksTx(tx *sql.Tx, prev, cur []domain.Homework) error {
	if len(prev) == len(cur) {
		same := true
		for i := range cur {
			if !homeworkRowEqual(prev[i], cur[i]) {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}

	prevByID := make(map[int]domain.Homework, len(prev))
	for _, h := range prev {
		prevByID[h.ID] = h
	}
	curIDs := make(map[int]struct{}, len(cur))
	for _, h := range cur {
		curIDs[h.ID] = struct{}{}
	}

	var delStmt *sql.Stmt
	for _, h := range prev {
		if _, exists := curIDs[h.ID]; !exists {
			if delStmt == nil {
				var err error
				delStmt, err = tx.Prepare(`DELETE FROM homeworks WHERE id = ?`)
				if err != nil {
					return err
				}
				defer delStmt.Close()
			}
			if _, err := delStmt.Exec(h.ID); err != nil {
				return err
			}
		}
	}

	var upsertStmt *sql.Stmt
	for _, h := range cur {
		if old, exists := prevByID[h.ID]; exists && homeworkRowEqual(old, h) {
			continue
		}
		if upsertStmt == nil {
			var err error
			upsertStmt, err = tx.Prepare(`
				INSERT INTO homeworks(id, subject, task, due_date, priority, done, recurrence, subtasks, created)
				VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET
					subject    = excluded.subject,
					task       = excluded.task,
					due_date   = excluded.due_date,
					priority   = excluded.priority,
					done       = excluded.done,
					recurrence = excluded.recurrence,
					subtasks   = excluded.subtasks,
					created    = excluded.created
			`)
			if err != nil {
				return err
			}
			defer upsertStmt.Close()
		}
		subJSON := "[]"
		if len(h.Subtasks) > 0 {
			raw, err := json.Marshal(h.Subtasks)
			if err != nil {
				return err
			}
			subJSON = string(raw)
		}
		if _, err := upsertStmt.Exec(
			h.ID, h.Subject, h.Task, h.DueDate, boolToInt(h.Priority), boolToInt(h.Done),
			domain.NormalizeRecurrence(h.Recurrence), subJSON, h.Created.Format(time.RFC3339Nano),
		); err != nil {
			return err
		}
	}
	return nil
}

func syncScheduleTx(tx *sql.Tx, prev, cur []domain.Lesson) error {
	if slices.Equal(prev, cur) {
		return nil
	}

	prevByID := make(map[int]domain.Lesson, len(prev))
	for _, l := range prev {
		prevByID[l.ID] = l
	}
	curIDs := make(map[int]struct{}, len(cur))
	for _, l := range cur {
		curIDs[l.ID] = struct{}{}
	}

	var delStmt *sql.Stmt
	for _, l := range prev {
		if _, exists := curIDs[l.ID]; !exists {
			if delStmt == nil {
				var err error
				delStmt, err = tx.Prepare(`DELETE FROM schedule WHERE id = ?`)
				if err != nil {
					return err
				}
				defer delStmt.Close()
			}
			if _, err := delStmt.Exec(l.ID); err != nil {
				return err
			}
		}
	}

	var upsertStmt *sql.Stmt
	for _, l := range cur {
		if old, exists := prevByID[l.ID]; exists && old == l {
			continue
		}
		if upsertStmt == nil {
			var err error
			upsertStmt, err = tx.Prepare(`
				INSERT INTO schedule(id, day, start_time, subject, room, week_parity)
				VALUES(?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET
					day         = excluded.day,
					start_time  = excluded.start_time,
					subject     = excluded.subject,
					room        = excluded.room,
					week_parity = excluded.week_parity
			`)
			if err != nil {
				return err
			}
			defer upsertStmt.Close()
		}
		if _, err := upsertStmt.Exec(l.ID, l.Day, l.StartTime, l.Subject, l.Room, domain.NormalizeWeekParity(l.WeekParity)); err != nil {
			return err
		}
	}
	return nil
}

func syncBellsTx(tx *sql.Tx, prev, cur []domain.BellSlot) error {
	if slices.Equal(prev, cur) {
		return nil
	}

	prevByNum := make(map[int]domain.BellSlot, len(prev))
	for _, bs := range prev {
		prevByNum[bs.LessonNumber] = bs
	}
	curNums := make(map[int]struct{}, len(cur))
	for _, bs := range cur {
		curNums[bs.LessonNumber] = struct{}{}
	}

	var delStmt *sql.Stmt
	for _, bs := range prev {
		if _, exists := curNums[bs.LessonNumber]; !exists {
			if delStmt == nil {
				var err error
				delStmt, err = tx.Prepare(`DELETE FROM bell_schedule WHERE lesson_number = ?`)
				if err != nil {
					return err
				}
				defer delStmt.Close()
			}
			if _, err := delStmt.Exec(bs.LessonNumber); err != nil {
				return err
			}
		}
	}

	var upsertStmt *sql.Stmt
	for _, bs := range cur {
		if old, exists := prevByNum[bs.LessonNumber]; exists && old == bs {
			continue
		}
		if upsertStmt == nil {
			var err error
			upsertStmt, err = tx.Prepare(`
				INSERT INTO bell_schedule(lesson_number, start_time, end_time)
				VALUES(?, ?, ?)
				ON CONFLICT(lesson_number) DO UPDATE SET
					start_time = excluded.start_time,
					end_time   = excluded.end_time
			`)
			if err != nil {
				return err
			}
			defer upsertStmt.Close()
		}
		if _, err := upsertStmt.Exec(bs.LessonNumber, bs.StartTime, bs.EndTime); err != nil {
			return err
		}
	}
	return nil
}

func examRowEqual(a, b domain.Exam) bool {
	return a.ID == b.ID && a.Subject == b.Subject && a.Title == b.Title &&
		a.Kind == b.Kind && a.Date == b.Date && a.Room == b.Room &&
		a.Notes == b.Notes && a.Prepared == b.Prepared && a.Created.Equal(b.Created)
}

func syncExamsTx(tx *sql.Tx, prev, cur []domain.Exam) error {
	if len(prev) == len(cur) {
		same := true
		for i := range cur {
			if !examRowEqual(prev[i], cur[i]) {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}

	prevByID := make(map[int]domain.Exam, len(prev))
	for _, ex := range prev {
		prevByID[ex.ID] = ex
	}
	curIDs := make(map[int]struct{}, len(cur))
	for _, ex := range cur {
		curIDs[ex.ID] = struct{}{}
	}

	var delStmt *sql.Stmt
	for _, ex := range prev {
		if _, exists := curIDs[ex.ID]; !exists {
			if delStmt == nil {
				var err error
				delStmt, err = tx.Prepare(`DELETE FROM exams WHERE id = ?`)
				if err != nil {
					return err
				}
				defer delStmt.Close()
			}
			if _, err := delStmt.Exec(ex.ID); err != nil {
				return err
			}
		}
	}

	var upsertStmt *sql.Stmt
	for _, ex := range cur {
		if old, exists := prevByID[ex.ID]; exists && examRowEqual(old, ex) {
			continue
		}
		if upsertStmt == nil {
			var err error
			upsertStmt, err = tx.Prepare(`
				INSERT INTO exams(id, subject, title, kind, date, room, notes, prepared, created)
				VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET
					subject  = excluded.subject,
					title    = excluded.title,
					kind     = excluded.kind,
					date     = excluded.date,
					room     = excluded.room,
					notes    = excluded.notes,
					prepared = excluded.prepared,
					created  = excluded.created
			`)
			if err != nil {
				return err
			}
			defer upsertStmt.Close()
		}
		if _, err := upsertStmt.Exec(ex.ID, ex.Subject, ex.Title, ex.Kind, ex.Date, ex.Room, ex.Notes, boolToInt(ex.Prepared), ex.Created.Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	return nil
}

func noteRowEqual(a, b domain.SubjectNote) bool {
	return a.Subject == b.Subject && a.Teacher == b.Teacher &&
		a.Notes == b.Notes && a.TargetGrade == b.TargetGrade && a.UpdatedAt.Equal(b.UpdatedAt)
}

func syncNotesTx(tx *sql.Tx, prev, cur []domain.SubjectNote) error {
	if len(prev) == len(cur) {
		same := true
		for i := range cur {
			if !noteRowEqual(prev[i], cur[i]) {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}

	prevBySubj := make(map[string]domain.SubjectNote, len(prev))
	for _, n := range prev {
		prevBySubj[n.Subject] = n
	}
	curSubjs := make(map[string]struct{}, len(cur))
	for _, n := range cur {
		curSubjs[n.Subject] = struct{}{}
	}

	var delStmt *sql.Stmt
	for _, n := range prev {
		if _, exists := curSubjs[n.Subject]; !exists {
			if delStmt == nil {
				var err error
				delStmt, err = tx.Prepare(`DELETE FROM subject_notes WHERE subject = ?`)
				if err != nil {
					return err
				}
				defer delStmt.Close()
			}
			if _, err := delStmt.Exec(n.Subject); err != nil {
				return err
			}
		}
	}

	var upsertStmt *sql.Stmt
	for _, n := range cur {
		if old, exists := prevBySubj[n.Subject]; exists && noteRowEqual(old, n) {
			continue
		}
		if upsertStmt == nil {
			var err error
			upsertStmt, err = tx.Prepare(`
				INSERT INTO subject_notes(subject, teacher, notes, target_grade, updated_at)
				VALUES(?, ?, ?, ?, ?)
				ON CONFLICT(subject) DO UPDATE SET
					teacher      = excluded.teacher,
					notes        = excluded.notes,
					target_grade = excluded.target_grade,
					updated_at   = excluded.updated_at
			`)
			if err != nil {
				return err
			}
			defer upsertStmt.Close()
		}
		if _, err := upsertStmt.Exec(n.Subject, n.Teacher, n.Notes, n.TargetGrade, n.UpdatedAt.Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	return nil
}

func sessionRowEqual(a, b domain.StudySession) bool {
	return a.ID == b.ID && a.Subject == b.Subject && a.Minutes == b.Minutes &&
		a.Notes == b.Notes && a.TargetKind == b.TargetKind &&
		a.TargetID == b.TargetID && a.TargetTitle == b.TargetTitle &&
		a.CompletedAt.Equal(b.CompletedAt)
}

func syncStudySessionsTx(tx *sql.Tx, prev, cur []domain.StudySession) error {
	if len(prev) == len(cur) {
		same := true
		for i := range cur {
			if !sessionRowEqual(prev[i], cur[i]) {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}

	prevByID := make(map[int]domain.StudySession, len(prev))
	for _, s := range prev {
		prevByID[s.ID] = s
	}
	curIDs := make(map[int]struct{}, len(cur))
	for _, s := range cur {
		curIDs[s.ID] = struct{}{}
	}

	var delStmt *sql.Stmt
	for _, s := range prev {
		if _, exists := curIDs[s.ID]; !exists {
			if delStmt == nil {
				var err error
				delStmt, err = tx.Prepare(`DELETE FROM study_sessions WHERE id = ?`)
				if err != nil {
					return err
				}
				defer delStmt.Close()
			}
			if _, err := delStmt.Exec(s.ID); err != nil {
				return err
			}
		}
	}

	var upsertStmt *sql.Stmt
	for _, s := range cur {
		if old, exists := prevByID[s.ID]; exists && sessionRowEqual(old, s) {
			continue
		}
		if upsertStmt == nil {
			var err error
			upsertStmt, err = tx.Prepare(`
				INSERT INTO study_sessions(id, subject, minutes, notes, target_kind, target_id, target_title, completed_at)
				VALUES(?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET
					subject      = excluded.subject,
					minutes      = excluded.minutes,
					notes        = excluded.notes,
					target_kind  = excluded.target_kind,
					target_id    = excluded.target_id,
					target_title = excluded.target_title,
					completed_at = excluded.completed_at
			`)
			if err != nil {
				return err
			}
			defer upsertStmt.Close()
		}
		if _, err := upsertStmt.Exec(s.ID, s.Subject, s.Minutes, s.Notes, s.TargetKind, s.TargetID, s.TargetTitle, s.CompletedAt.Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	return nil
}

type snapCompositeKey struct {
	year   string
	period int
}

func snapshotRowEqual(a, b domain.PeriodSnapshot) bool {
	return a.AcademicYear == b.AcademicYear && a.Period == b.Period &&
		a.OverallAvg == b.OverallAvg && a.FrozenAt.Equal(b.FrozenAt) &&
		slices.Equal(a.Subjects, b.Subjects)
}

func syncSnapshotsTx(tx *sql.Tx, prev, cur []domain.PeriodSnapshot) error {
	if len(prev) == len(cur) {
		same := true
		for i := range cur {
			if !snapshotRowEqual(prev[i], cur[i]) {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}

	prevByKey := make(map[snapCompositeKey]domain.PeriodSnapshot, len(prev))
	for _, snap := range prev {
		prevByKey[snapCompositeKey{year: snap.AcademicYear, period: snap.Period}] = snap
	}
	curKeys := make(map[snapCompositeKey]struct{}, len(cur))
	for _, snap := range cur {
		curKeys[snapCompositeKey{year: snap.AcademicYear, period: snap.Period}] = struct{}{}
	}

	var delStmt *sql.Stmt
	for _, snap := range prev {
		k := snapCompositeKey{year: snap.AcademicYear, period: snap.Period}
		if _, exists := curKeys[k]; !exists {
			if delStmt == nil {
				var err error
				delStmt, err = tx.Prepare(`DELETE FROM period_snapshots WHERE academic_year = ? AND period = ?`)
				if err != nil {
					return err
				}
				defer delStmt.Close()
			}
			if _, err := delStmt.Exec(snap.AcademicYear, snap.Period); err != nil {
				return err
			}
		}
	}

	var upsertStmt *sql.Stmt
	for _, snap := range cur {
		k := snapCompositeKey{year: snap.AcademicYear, period: snap.Period}
		if old, exists := prevByKey[k]; exists && snapshotRowEqual(old, snap) {
			continue
		}
		if upsertStmt == nil {
			var err error
			upsertStmt, err = tx.Prepare(`
				INSERT INTO period_snapshots(academic_year, period, frozen_at, overall_avg, subjects)
				VALUES(?, ?, ?, ?, ?)
				ON CONFLICT(academic_year, period) DO UPDATE SET
					frozen_at   = excluded.frozen_at,
					overall_avg = excluded.overall_avg,
					subjects    = excluded.subjects
			`)
			if err != nil {
				return err
			}
			defer upsertStmt.Close()
		}
		rawSubj, err := json.Marshal(snap.Subjects)
		if err != nil {
			return err
		}
		if _, err := upsertStmt.Exec(snap.AcademicYear, snap.Period, snap.FrozenAt.Format(time.RFC3339Nano), snap.OverallAvg, string(rawSubj)); err != nil {
			return err
		}
	}
	return nil
}
