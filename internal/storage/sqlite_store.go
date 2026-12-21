package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"ediary/internal/domain"
)

var sqliteBusyRetries = [...]time.Duration{
	20 * time.Millisecond,
	40 * time.Millisecond,
	75 * time.Millisecond,
	110 * time.Millisecond,
	150 * time.Millisecond,
}

// SQLiteStore persists diary data and Telegram bot metadata in a clean v4.4.1 SQLite database
// (PRAGMA user_version = 11) using WAL mode, BEGIN DEFERRED consistent reads,
// BEGIN IMMEDIATE atomic Update/Save transactions with busy retries,
// explicit config.diary_revision tracking (isolated from bot_state/bot_users),
// and generic incremental per-table diffs.
type SQLiteStore struct {
	mu           sync.Mutex
	db           *sql.DB
	path         string
	defaultLang  string
	readOnly     bool
	lastSaved    *domain.Diary
	lastSQLiteDV int64
	lastDiaryRev int64
	hasDiaryRev  bool
}

// Compile-time interface assertions.
var (
	_ Store    = (*SQLiteStore)(nil)
	_ BotStore = (*SQLiteStore)(nil)
)

// connTx wraps a dedicated *sql.Conn holding an active BEGIN DEFERRED or BEGIN IMMEDIATE transaction.
type connTx struct {
	ctx  context.Context
	conn *sql.Conn
}

func (t *connTx) Exec(query string, args ...any) (sql.Result, error) {
	return t.conn.ExecContext(t.ctx, query, args...)
}

func (t *connTx) Prepare(query string) (*sql.Stmt, error) {
	return t.conn.PrepareContext(t.ctx, query)
}

func (t *connTx) Query(query string, args ...any) (*sql.Rows, error) {
	return t.conn.QueryContext(t.ctx, query, args...)
}

func (t *connTx) QueryRow(query string, args ...any) *sql.Row {
	return t.conn.QueryRowContext(t.ctx, query, args...)
}

func sqliteFileURI(path string, params url.Values) string {
	absPath, err := filepath.Abs(path)
	if err == nil {
		path = absPath
	}
	slashed := filepath.ToSlash(path)
	if len(slashed) >= 2 && slashed[1] == ':' && !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	u := url.URL{
		Scheme:   "file",
		Path:     slashed,
		RawQuery: params.Encode(),
	}
	return u.String()
}

func isSQLiteBusyErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "sqlite_busy") ||
		strings.Contains(msg, "database is locked") ||
		strings.Contains(msg, "sqlite_locked") ||
		strings.Contains(msg, "database table is locked")
}

func classifySQLiteErr(err error) error {
	if err == nil {
		return nil
	}
	if isSQLiteBusyErr(err) {
		return fmt.Errorf("database is locked: %w", err)
	}
	msg := strings.ToLower(err.Error())
	for _, tok := range []string{
		"not a database",
		"malformed",
		"corrupt",
		"file is encrypted",
		"no such table",
		"no such column",
	} {
		if strings.Contains(msg, tok) {
			return fmt.Errorf("%w: %v", ErrDatabaseCorrupted, err)
		}
	}
	return err
}

func configureSQLitePool(db *sql.DB) {
	// Keep a single persistent SQLite connection so PRAGMA data_version tracks external writes accurately.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
}

func OpenSQLite(path, defaultLang string) (*SQLiteStore, error) {
	dsn := path
	existed := false
	if path != ":memory:" {
		path = ExpandUserPath(path)
		dir := filepath.Dir(path)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return nil, err
			}
		}
		existed = FileExists(path)
		params := url.Values{}
		params.Add("_pragma", "busy_timeout(5000)")
		dsn = sqliteFileURI(path, params)
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	configureSQLitePool(db)

	s := &SQLiteStore{db: db, path: path, defaultLang: defaultLang}
	if err := s.quickCheck(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	_, _ = s.diaryRevisionLocked()
	if path != ":memory:" && !existed {
		_ = os.Chmod(path, privateFilePerm)
	}
	return s, nil
}

// OpenSQLiteReadOnly opens an existing SQLite database strictly in read-only mode
// without creating tables or mutating disk files. Supports both WAL-mode live DBs and backups.
func OpenSQLiteReadOnly(path string) (*SQLiteStore, error) {
	path = ExpandUserPath(path)
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, path)
		}
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%w: database path is a directory", ErrDatabaseCorrupted)
	}
	if info.Size() == 0 {
		return nil, fmt.Errorf("%w: database file is empty", ErrDatabaseCorrupted)
	}

	openWith := func(params url.Values) (*SQLiteStore, error) {
		db, err := sql.Open("sqlite", sqliteFileURI(path, params))
		if err != nil {
			return nil, err
		}
		configureSQLitePool(db)
		s := &SQLiteStore{db: db, path: path, readOnly: true}
		if err := s.quickCheck(); err != nil {
			_ = db.Close()
			return nil, err
		}
		return s, nil
	}

	primaryParams := url.Values{}
	primaryParams.Set("mode", "ro")
	primaryParams.Add("_pragma", "query_only(1)")
	primaryParams.Add("_pragma", "busy_timeout(3000)")

	s, err := openWith(primaryParams)
	if err != nil {
		if errors.Is(err, ErrDatabaseCorrupted) || isSQLiteBusyErr(err) {
			return nil, err
		}
		fallbackParams := url.Values{}
		fallbackParams.Set("mode", "ro")
		fallbackParams.Set("immutable", "1")
		fallbackParams.Add("_pragma", "query_only(1)")
		s2, err2 := openWith(fallbackParams)
		if err2 != nil {
			return nil, err
		}
		s = s2
	}

	ver, err := s.schemaVersion()
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	if ver == 0 {
		_ = s.Close()
		return nil, fmt.Errorf("%w: %s", ErrUninitializedDB, path)
	}
	if ver != domain.CurrentSchemaVersion {
		_ = s.Close()
		return nil, fmt.Errorf("%w: found schema v%d, expected v%d",
			ErrUnsupportedSchema, ver, domain.CurrentSchemaVersion)
	}
	_, _ = s.diaryRevisionLocked()
	return s, nil
}

func (s *SQLiteStore) Path() string { return s.path }
func (s *SQLiteStore) Kind() string { return "SQLite" }

func (s *SQLiteStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Close()
}

func (s *SQLiteStore) sqliteDataVersionLocked() (int64, error) {
	var dv int64
	err := s.execWithBusyRetry(func() error {
		return s.db.QueryRow(`PRAGMA data_version;`).Scan(&dv)
	})
	if err != nil {
		return 0, classifySQLiteErr(err)
	}
	return dv, nil
}

func (s *SQLiteStore) diaryRevisionLocked() (int64, error) {
	dv, err := s.sqliteDataVersionLocked()
	if err != nil {
		return 0, err
	}
	if s.hasDiaryRev && dv == s.lastSQLiteDV {
		return s.lastDiaryRev, nil
	}

	var rev int64
	err = s.execWithBusyRetry(func() error {
		qErr := s.db.QueryRow(`SELECT diary_revision FROM config WHERE id = 1`).Scan(&rev)
		if qErr == sql.ErrNoRows {
			rev = 0
			return nil
		}
		return qErr
	})
	if err != nil {
		return 0, classifySQLiteErr(err)
	}
	s.lastSQLiteDV = dv
	s.lastDiaryRev = rev
	s.hasDiaryRev = true
	return rev, nil
}

// DiaryRevision returns the monotonic diary revision stored in config.diary_revision.
// It uses PRAGMA data_version as a fast pre-check so writes to bot_state/bot_users
// from another connection never advance DiaryRevision().
func (s *SQLiteStore) DiaryRevision() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.diaryRevisionLocked()
}

// Reload forces a fresh consistent read of the diary from SQLite and returns the current diary_revision.
func (s *SQLiteStore) Reload() (*domain.Diary, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.loadLocked()
	if err != nil {
		return nil, 0, err
	}
	return d, s.lastDiaryRev, nil
}

func (s *SQLiteStore) quickCheck() error {
	var result string
	err := s.execWithBusyRetry(func() error {
		return s.db.QueryRow(`PRAGMA quick_check(1);`).Scan(&result)
	})
	if err != nil {
		return classifySQLiteErr(err)
	}
	if !strings.EqualFold(strings.TrimSpace(result), "ok") {
		return fmt.Errorf("%w: %s", ErrDatabaseCorrupted, result)
	}
	return nil
}

func (s *SQLiteStore) schemaVersion() (int, error) {
	var ver int
	err := s.execWithBusyRetry(func() error {
		return s.db.QueryRow(`PRAGMA user_version;`).Scan(&ver)
	})
	if err != nil {
		return 0, classifySQLiteErr(err)
	}
	return ver, nil
}

func (s *SQLiteStore) execWithBusyRetry(execFn func() error) error {
	var err error
	for attempt := 0; attempt <= len(sqliteBusyRetries); attempt++ {
		err = execFn()
		if err == nil || !isSQLiteBusyErr(err) {
			return err
		}
		if attempt < len(sqliteBusyRetries) {
			time.Sleep(sqliteBusyRetries[attempt])
		}
	}
	return err
}

func (s *SQLiteStore) withConnTxLocked(beginSQL string, fn func(tx *connTx) error) error {
	ctx := context.Background()
	return s.execWithBusyRetry(func() error {
		conn, err := s.db.Conn(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = conn.Close() }()

		if _, err := conn.ExecContext(ctx, beginSQL); err != nil {
			return err
		}
		committed := false
		defer func() {
			if !committed {
				_, _ = conn.ExecContext(context.Background(), `ROLLBACK;`)
			}
		}()

		tx := &connTx{ctx: ctx, conn: conn}
		if err := fn(tx); err != nil {
			return err
		}
		if _, err := conn.ExecContext(ctx, `COMMIT;`); err != nil {
			return err
		}
		committed = true
		return nil
	})
}

func (s *SQLiteStore) withReadTxLocked(fn func(tx *connTx) error) error {
	return s.withConnTxLocked(`BEGIN DEFERRED;`, fn)
}

func (s *SQLiteStore) withImmediateTxLocked(fn func(tx *connTx) error) error {
	return s.withConnTxLocked(`BEGIN IMMEDIATE;`, fn)
}

func (s *SQLiteStore) initSchema() error {
	ver, err := s.schemaVersion()
	if err != nil {
		return err
	}
	if ver != 0 && ver != domain.CurrentSchemaVersion {
		return fmt.Errorf("%w: found schema v%d, expected v%d (start with a fresh DB or restore a v4.4.1 backup)",
			ErrUnsupportedSchema, ver, domain.CurrentSchemaVersion)
	}

	stmts := []string{
		`PRAGMA journal_mode = WAL;`,
		`PRAGMA busy_timeout = 5000;`,
		`PRAGMA synchronous = NORMAL;`,
		`PRAGMA foreign_keys = ON;`,
		`CREATE TABLE IF NOT EXISTS config (
			id                INTEGER PRIMARY KEY CHECK (id = 1),
			owner             TEXT NOT NULL,
			settings_json     TEXT NOT NULL,
			active_timer_json TEXT NOT NULL DEFAULT '',
			updated_at        TEXT NOT NULL,
			diary_revision    INTEGER NOT NULL DEFAULT 1
		);`,
		`CREATE TABLE IF NOT EXISTS academic_years (
			year           TEXT PRIMARY KEY,
			grading_scale  TEXT NOT NULL DEFAULT '5',
			period_mode    TEXT NOT NULL DEFAULT 'quarters',
			threshold_1    REAL NOT NULL DEFAULT 2.50,
			threshold_2    REAL NOT NULL DEFAULT 3.50,
			threshold_3    REAL NOT NULL DEFAULT 4.50,
			period_weights TEXT NOT NULL DEFAULT ''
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
			academic_year TEXT NOT NULL,
			subject       TEXT NOT NULL,
			teacher       TEXT NOT NULL DEFAULT '',
			notes         TEXT NOT NULL DEFAULT '',
			target_grade  INTEGER NOT NULL DEFAULT 0,
			credits       REAL NOT NULL DEFAULT 0,
			updated_at    TEXT NOT NULL,
			PRIMARY KEY (academic_year, subject)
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
			grading_scale TEXT NOT NULL DEFAULT '5',
			threshold_1   REAL NOT NULL DEFAULT 2.50,
			threshold_2   REAL NOT NULL DEFAULT 3.50,
			threshold_3   REAL NOT NULL DEFAULT 4.50,
			frozen_at     TEXT NOT NULL,
			overall_avg   REAL NOT NULL DEFAULT 0,
			subjects      TEXT NOT NULL DEFAULT '[]',
			buckets       TEXT NOT NULL DEFAULT '[]',
			PRIMARY KEY (academic_year, period)
		);`,
		`CREATE TABLE IF NOT EXISTS bot_users (
			user_id    INTEGER PRIMARY KEY,
			chat_id    INTEGER NOT NULL,
			username   TEXT NOT NULL DEFAULT '',
			first_name TEXT NOT NULL DEFAULT '',
			paired_at  TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS bot_state (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_grades_year_period_date ON grades(academic_year, period, date);`,
		`CREATE INDEX IF NOT EXISTS idx_remarks_year_period_date ON remarks(academic_year, period, date);`,
		`CREATE INDEX IF NOT EXISTS idx_attendance_year_period_date ON attendance(academic_year, period, date);`,
		`CREATE INDEX IF NOT EXISTS idx_schedule_day_time ON schedule(day, start_time);`,
		`CREATE INDEX IF NOT EXISTS idx_exams_date ON exams(date);`,
		`CREATE INDEX IF NOT EXISTS idx_study_sessions_date ON study_sessions(completed_at);`,
	}

	for _, q := range stmts {
		err := s.execWithBusyRetry(func() error {
			_, execErr := s.db.Exec(q)
			return execErr
		})
		if err != nil {
			return fmt.Errorf("init schema: %w", classifySQLiteErr(err))
		}
	}

	if ver == 0 {
		err := s.execWithBusyRetry(func() error {
			_, execErr := s.db.Exec(fmt.Sprintf(`PRAGMA user_version = %d;`, domain.CurrentSchemaVersion))
			return execErr
		})
		if err != nil {
			return classifySQLiteErr(err)
		}
	}
	return nil
}

// Backup creates a consistent standalone SQLite snapshot using VACUUM INTO.
func (s *SQLiteStore) Backup() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.path == ":memory:" {
		return "", fmt.Errorf("cannot back up an in-memory SQLite database")
	}
	if s.readOnly {
		return "", fmt.Errorf("cannot back up a read-only SQLite store")
	}
	dir, target, prefix, ext, err := makeBackupPath(s.path)
	if err != nil {
		return "", err
	}
	err = s.execWithBusyRetry(func() error {
		_, execErr := s.db.Exec(`VACUUM INTO ?`, target)
		return execErr
	})
	if err != nil {
		return "", classifySQLiteErr(err)
	}
	_ = os.Chmod(target, privateFilePerm)
	pruneBackups(dir, prefix, ext, MaxBackups)
	return target, nil
}

func (s *SQLiteStore) Load() (*domain.Diary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

func loadDiaryTx(tx *connTx, now time.Time) (diary *domain.Diary, rawBeforeNorm *domain.Diary, rev int64, found bool, err error) {
	var owner, settingsJSON, timerJSON, updatedStr string
	err = tx.QueryRow(`SELECT owner, settings_json, active_timer_json, updated_at, diary_revision FROM config WHERE id = 1`).Scan(
		&owner, &settingsJSON, &timerJSON, &updatedStr, &rev,
	)
	if err == sql.ErrNoRows {
		return nil, nil, 0, false, nil
	}
	if err != nil {
		return nil, nil, 0, false, err
	}

	d := &domain.Diary{
		SchemaVersion: domain.CurrentSchemaVersion,
		Owner:         owner,
		Settings:      domain.DefaultSettings(now),
	}
	if err := json.Unmarshal([]byte(settingsJSON), &d.Settings); err != nil {
		return nil, nil, 0, false, fmt.Errorf("%w: decode settings: %v", ErrDatabaseCorrupted, err)
	}
	if strings.TrimSpace(timerJSON) != "" {
		var ts domain.TimerState
		if err := json.Unmarshal([]byte(timerJSON), &ts); err != nil {
			return nil, nil, 0, false, fmt.Errorf("%w: decode active timer: %v", ErrDatabaseCorrupted, err)
		}
		d.ActiveTimer = &ts
	}
	if t, err := parseStoredTime(updatedStr); err == nil {
		d.UpdatedAt = t
	}

	yRows, err := tx.Query(`SELECT year, grading_scale, period_mode, threshold_1, threshold_2, threshold_3, period_weights FROM academic_years ORDER BY year ASC`)
	if err != nil {
		return nil, nil, 0, false, err
	}
	defer yRows.Close()
	for yRows.Next() {
		var yc domain.YearConfig
		var pwJSON string
		if err := yRows.Scan(&yc.Year, &yc.GradingScale, &yc.PeriodMode, &yc.Thresholds[0], &yc.Thresholds[1], &yc.Thresholds[2], &pwJSON); err != nil {
			return nil, nil, 0, false, err
		}
		yc.PeriodWeights = [4]float64{1, 1, 1, 1}
		if strings.TrimSpace(pwJSON) != "" {
			if err := json.Unmarshal([]byte(pwJSON), &yc.PeriodWeights); err != nil {
				return nil, nil, 0, false, fmt.Errorf("%w: decode academic year %q period weights: %v", ErrDatabaseCorrupted, yc.Year, err)
			}
		}
		d.Years = append(d.Years, yc)
	}
	if err := yRows.Err(); err != nil {
		return nil, nil, 0, false, err
	}

	gRows, err := tx.Query(`SELECT id, academic_year, subject, value, weight, period, category, comment, draft, date FROM grades ORDER BY id ASC`)
	if err != nil {
		return nil, nil, 0, false, err
	}
	defer gRows.Close()
	for gRows.Next() {
		var g domain.Grade
		var draft int
		var dateStr string
		if err := gRows.Scan(&g.ID, &g.AcademicYear, &g.Subject, &g.Value, &g.Weight, &g.Period, &g.Category, &g.Comment, &draft, &dateStr); err != nil {
			return nil, nil, 0, false, err
		}
		g.Draft = draft != 0
		if t, err := parseStoredTime(dateStr); err == nil {
			g.Date = t
		}
		d.Grades = append(d.Grades, g)
	}
	if err := gRows.Err(); err != nil {
		return nil, nil, 0, false, err
	}

	rRows, err := tx.Query(`SELECT id, academic_year, subject, period, text, resolved, date FROM remarks ORDER BY id ASC`)
	if err != nil {
		return nil, nil, 0, false, err
	}
	defer rRows.Close()
	for rRows.Next() {
		var r domain.Remark
		var resolved int
		var dateStr string
		if err := rRows.Scan(&r.ID, &r.AcademicYear, &r.Subject, &r.Period, &r.Text, &resolved, &dateStr); err != nil {
			return nil, nil, 0, false, err
		}
		r.Resolved = resolved != 0
		if t, err := parseStoredTime(dateStr); err == nil {
			r.Date = t
		}
		d.Remarks = append(d.Remarks, r)
	}
	if err := rRows.Err(); err != nil {
		return nil, nil, 0, false, err
	}

	aRows, err := tx.Query(`SELECT id, academic_year, subject, period, kind, lessons, reason, date FROM attendance ORDER BY id ASC`)
	if err != nil {
		return nil, nil, 0, false, err
	}
	defer aRows.Close()
	for aRows.Next() {
		var a domain.Attendance
		var dateStr string
		if err := aRows.Scan(&a.ID, &a.AcademicYear, &a.Subject, &a.Period, &a.Kind, &a.Lessons, &a.Reason, &dateStr); err != nil {
			return nil, nil, 0, false, err
		}
		if t, err := parseStoredTime(dateStr); err == nil {
			a.Date = t
		}
		d.Attendance = append(d.Attendance, a)
	}
	if err := aRows.Err(); err != nil {
		return nil, nil, 0, false, err
	}

	hRows, err := tx.Query(`SELECT id, subject, task, due_date, priority, done, recurrence, subtasks, created FROM homeworks ORDER BY id ASC`)
	if err != nil {
		return nil, nil, 0, false, err
	}
	defer hRows.Close()
	for hRows.Next() {
		var h domain.Homework
		var prio, done int
		var subJSON, createdStr string
		if err := hRows.Scan(&h.ID, &h.Subject, &h.Task, &h.DueDate, &prio, &done, &h.Recurrence, &subJSON, &createdStr); err != nil {
			return nil, nil, 0, false, err
		}
		h.Priority = prio != 0
		h.Done = done != 0
		if subJSON != "" && subJSON != "[]" {
			if err := json.Unmarshal([]byte(subJSON), &h.Subtasks); err != nil {
				return nil, nil, 0, false, fmt.Errorf("%w: decode homework #%d subtasks: %v", ErrDatabaseCorrupted, h.ID, err)
			}
		}
		if t, err := parseStoredTime(createdStr); err == nil {
			h.Created = t
		}
		d.Homeworks = append(d.Homeworks, h)
	}
	if err := hRows.Err(); err != nil {
		return nil, nil, 0, false, err
	}

	lRows, err := tx.Query(`SELECT id, day, start_time, subject, room, week_parity FROM schedule ORDER BY id ASC`)
	if err != nil {
		return nil, nil, 0, false, err
	}
	defer lRows.Close()
	for lRows.Next() {
		var l domain.Lesson
		if err := lRows.Scan(&l.ID, &l.Day, &l.StartTime, &l.Subject, &l.Room, &l.WeekParity); err != nil {
			return nil, nil, 0, false, err
		}
		d.Schedule = append(d.Schedule, l)
	}
	if err := lRows.Err(); err != nil {
		return nil, nil, 0, false, err
	}

	bRows, err := tx.Query(`SELECT lesson_number, start_time, end_time FROM bell_schedule ORDER BY lesson_number ASC`)
	if err != nil {
		return nil, nil, 0, false, err
	}
	defer bRows.Close()
	for bRows.Next() {
		var bs domain.BellSlot
		if err := bRows.Scan(&bs.LessonNumber, &bs.StartTime, &bs.EndTime); err != nil {
			return nil, nil, 0, false, err
		}
		d.BellSchedule = append(d.BellSchedule, bs)
	}
	if err := bRows.Err(); err != nil {
		return nil, nil, 0, false, err
	}

	eRows, err := tx.Query(`SELECT id, subject, title, kind, date, room, notes, prepared, created FROM exams ORDER BY id ASC`)
	if err != nil {
		return nil, nil, 0, false, err
	}
	defer eRows.Close()
	for eRows.Next() {
		var ex domain.Exam
		var prep int
		var createdStr string
		if err := eRows.Scan(&ex.ID, &ex.Subject, &ex.Title, &ex.Kind, &ex.Date, &ex.Room, &ex.Notes, &prep, &createdStr); err != nil {
			return nil, nil, 0, false, err
		}
		ex.Prepared = prep != 0
		if t, err := parseStoredTime(createdStr); err == nil {
			ex.Created = t
		}
		d.Exams = append(d.Exams, ex)
	}
	if err := eRows.Err(); err != nil {
		return nil, nil, 0, false, err
	}

	nRows, err := tx.Query(`SELECT academic_year, subject, teacher, notes, target_grade, credits, updated_at FROM subject_notes ORDER BY academic_year ASC, subject ASC`)
	if err != nil {
		return nil, nil, 0, false, err
	}
	defer nRows.Close()
	for nRows.Next() {
		var n domain.SubjectNote
		var updStr string
		if err := nRows.Scan(&n.AcademicYear, &n.Subject, &n.Teacher, &n.Notes, &n.TargetGrade, &n.Credits, &updStr); err != nil {
			return nil, nil, 0, false, err
		}
		if t, err := parseStoredTime(updStr); err == nil {
			n.UpdatedAt = t
		}
		d.Notes = append(d.Notes, n)
	}
	if err := nRows.Err(); err != nil {
		return nil, nil, 0, false, err
	}

	sRows, err := tx.Query(`SELECT id, subject, minutes, notes, target_kind, target_id, target_title, completed_at FROM study_sessions ORDER BY id ASC`)
	if err != nil {
		return nil, nil, 0, false, err
	}
	defer sRows.Close()
	for sRows.Next() {
		var sess domain.StudySession
		var compStr string
		if err := sRows.Scan(&sess.ID, &sess.Subject, &sess.Minutes, &sess.Notes, &sess.TargetKind, &sess.TargetID, &sess.TargetTitle, &compStr); err != nil {
			return nil, nil, 0, false, err
		}
		if t, err := parseStoredTime(compStr); err == nil {
			sess.CompletedAt = t
		}
		d.StudySessions = append(d.StudySessions, sess)
	}
	if err := sRows.Err(); err != nil {
		return nil, nil, 0, false, err
	}

	pRows, err := tx.Query(`SELECT academic_year, period, grading_scale, threshold_1, threshold_2, threshold_3, frozen_at, overall_avg, subjects, buckets FROM period_snapshots ORDER BY academic_year ASC, period ASC`)
	if err != nil {
		return nil, nil, 0, false, err
	}
	defer pRows.Close()
	for pRows.Next() {
		var snap domain.PeriodSnapshot
		var frozenStr, subjectsJSON, bucketsJSON string
		if err := pRows.Scan(
			&snap.AcademicYear, &snap.Period, &snap.GradingScale,
			&snap.Thresholds[0], &snap.Thresholds[1], &snap.Thresholds[2],
			&frozenStr, &snap.OverallAvg, &subjectsJSON, &bucketsJSON,
		); err != nil {
			return nil, nil, 0, false, err
		}
		if t, err := parseStoredTime(frozenStr); err == nil {
			snap.FrozenAt = t
		}
		if subjectsJSON != "" {
			if err := json.Unmarshal([]byte(subjectsJSON), &snap.Subjects); err != nil {
				return nil, nil, 0, false, fmt.Errorf("%w: decode period snapshot %s P%d subjects: %v", ErrDatabaseCorrupted, snap.AcademicYear, snap.Period, err)
			}
		}
		if bucketsJSON != "" && bucketsJSON != "[]" {
			if err := json.Unmarshal([]byte(bucketsJSON), &snap.Buckets); err != nil {
				return nil, nil, 0, false, fmt.Errorf("%w: decode period snapshot %s P%d buckets: %v", ErrDatabaseCorrupted, snap.AcademicYear, snap.Period, err)
			}
		}
		d.PeriodSnapshots = append(d.PeriodSnapshots, snap)
	}
	if err := pRows.Err(); err != nil {
		return nil, nil, 0, false, err
	}

	beforeNorm := d.Clone()
	d.Normalize(now)
	return d, beforeNorm, rev, true, nil
}

func (s *SQLiteStore) loadLocked() (*domain.Diary, error) {
	now := time.Now()
	var (
		loaded     *domain.Diary
		beforeNorm *domain.Diary
		rev        int64
		dv         int64
		found      bool
	)

	err := s.withReadTxLocked(func(tx *connTx) error {
		var txErr error
		loaded, beforeNorm, rev, found, txErr = loadDiaryTx(tx, now)
		if txErr != nil {
			return txErr
		}
		return tx.QueryRow(`PRAGMA data_version;`).Scan(&dv)
	})
	if err != nil {
		return nil, classifySQLiteErr(err)
	}

	if !found {
		if s.readOnly {
			return nil, fmt.Errorf("%w: %s", ErrUninitializedDB, s.path)
		}
		d := domain.NewDemoDiary(s.defaultLang, now)
		if saveErr := s.saveLocked(d); saveErr != nil {
			return nil, saveErr
		}
		return d, nil
	}

	s.lastSQLiteDV = dv
	s.lastDiaryRev = rev
	s.hasDiaryRev = true
	if domain.DiffDiaries(beforeNorm, loaded).IsEmpty() {
		s.lastSaved = loaded.Clone()
	} else {
		s.lastSaved = nil
	}
	return loaded, nil
}

func (s *SQLiteStore) Save(d *domain.Diary) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(d)
}

func (s *SQLiteStore) saveLocked(d *domain.Diary) error {
	if s.readOnly {
		return fmt.Errorf("cannot save to read-only SQLite store")
	}
	d.SchemaVersion = domain.CurrentSchemaVersion
	d.UpdatedAt = time.Now()

	var committedRev int64
	var committedDV int64
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		var curDV int64
		if err := tx.QueryRow(`PRAGMA data_version;`).Scan(&curDV); err != nil {
			return err
		}

		var dbRev int64
		if err := tx.QueryRow(`SELECT diary_revision FROM config WHERE id = 1`).Scan(&dbRev); err != nil && err != sql.ErrNoRows {
			return err
		}

		// If another connection wrote a new diary_revision since our last Load/Save,
		// perform a clean full-table sync so we never leave stale external rows behind.
		prev := s.lastSaved
		if prev == nil || !s.hasDiaryRev || dbRev != s.lastDiaryRev {
			for _, table := range []string{
				"academic_years", "grades", "remarks", "attendance", "homeworks",
				"schedule", "bell_schedule", "exams", "subject_notes", "study_sessions", "period_snapshots",
			} {
				if _, err := tx.Exec("DELETE FROM " + table); err != nil {
					return err
				}
			}
			prev = &domain.Diary{}
		}

		newRev := dbRev + 1
		if newRev < 1 {
			newRev = 1
		}
		if err := saveConfigTx(tx, d, newRev); err != nil {
			return err
		}
		if err := syncAllTablesTx(tx, prev, d); err != nil {
			return err
		}
		committedRev = newRev
		committedDV = curDV
		return nil
	})
	if err != nil {
		return classifySQLiteErr(err)
	}
	s.lastSaved = d.Clone()
	s.lastDiaryRev = committedRev
	s.lastSQLiteDV = committedDV
	s.hasDiaryRev = true
	return nil
}

// Update executes a read-modify-write cycle inside a single BEGIN IMMEDIATE SQLite transaction,
// preventing TOCTOU lost updates when TUI, Telegram bot, and CLI write concurrently.
func (s *SQLiteStore) Update(fn func(*domain.Diary) error) (*domain.Diary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.readOnly {
		return nil, fmt.Errorf("cannot update read-only SQLite store")
	}

	var (
		result       *domain.Diary
		committedRev int64
		committedDV  int64
	)
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		now := time.Now()
		var curDV int64
		if err := tx.QueryRow(`PRAGMA data_version;`).Scan(&curDV); err != nil {
			return err
		}

		var dbRev int64
		revErr := tx.QueryRow(`SELECT diary_revision FROM config WHERE id = 1`).Scan(&dbRev)
		if revErr != nil && revErr != sql.ErrNoRows {
			return revErr
		}

		var base *domain.Diary
		var prev *domain.Diary
		if revErr == nil && s.lastSaved != nil && s.hasDiaryRev && dbRev == s.lastDiaryRev && dbRev > 0 {
			base = s.lastSaved.Clone()
			prev = s.lastSaved
		} else {
			loaded, beforeNorm, loadedRev, found, loadErr := loadDiaryTx(tx, now)
			if loadErr != nil {
				return loadErr
			}
			if !found {
				base = domain.NewDemoDiary(s.defaultLang, now)
				prev = &domain.Diary{}
				dbRev = 0
			} else {
				base = loaded
				prev = beforeNorm
				dbRev = loadedRev
			}
		}

		if err := fn(base); err != nil {
			return err
		}

		base.SchemaVersion = domain.CurrentSchemaVersion
		base.UpdatedAt = time.Now()
		newRev := dbRev + 1
		if newRev < 1 {
			newRev = 1
		}

		if err := saveConfigTx(tx, base, newRev); err != nil {
			return err
		}
		if err := syncAllTablesTx(tx, prev, base); err != nil {
			return err
		}
		result = base
		committedRev = newRev
		committedDV = curDV
		return nil
	})
	if err != nil {
		return nil, classifySQLiteErr(err)
	}

	s.lastSaved = result.Clone()
	s.lastDiaryRev = committedRev
	s.lastSQLiteDV = committedDV
	s.hasDiaryRev = true
	return result.Clone(), nil
}

// ── BotStore implementation (isolated from domain.Diary and diary_revision) ──

func (s *SQLiteStore) ListBotUsers() ([]BotUser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var users []BotUser
	err := s.withReadTxLocked(func(tx *connTx) error {
		rows, qErr := tx.Query(`SELECT user_id, chat_id, username, first_name, paired_at FROM bot_users ORDER BY paired_at ASC, user_id ASC`)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()

		users = nil
		for rows.Next() {
			var u BotUser
			var pairedStr string
			if err := rows.Scan(&u.UserID, &u.ChatID, &u.Username, &u.FirstName, &pairedStr); err != nil {
				return err
			}
			if t, err := parseStoredTime(pairedStr); err == nil {
				u.PairedAt = t
			}
			users = append(users, u)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, classifySQLiteErr(err)
	}
	return users, nil
}

func (s *SQLiteStore) UpsertBotUser(u BotUser) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.readOnly {
		return fmt.Errorf("cannot write bot_users to read-only SQLite store")
	}
	if u.UserID <= 0 || u.ChatID == 0 {
		return fmt.Errorf("invalid bot user: user_id=%d chat_id=%d", u.UserID, u.ChatID)
	}
	pairedAt := u.PairedAt
	if pairedAt.IsZero() {
		pairedAt = time.Now()
	}

	err := s.withImmediateTxLocked(func(tx *connTx) error {
		_, execErr := tx.Exec(`
			INSERT INTO bot_users(user_id, chat_id, username, first_name, paired_at)
			VALUES(?, ?, ?, ?, ?)
			ON CONFLICT(user_id) DO UPDATE SET
				chat_id    = excluded.chat_id,
				username   = excluded.username,
				first_name = excluded.first_name,
				paired_at  = excluded.paired_at
		`, u.UserID, u.ChatID, strings.TrimSpace(u.Username), strings.TrimSpace(u.FirstName), pairedAt.Format(time.RFC3339Nano))
		return execErr
	})
	return classifySQLiteErr(err)
}

func (s *SQLiteStore) DeleteBotUser(userID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.readOnly {
		return fmt.Errorf("cannot delete bot_users from read-only SQLite store")
	}
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		_, execErr := tx.Exec(`DELETE FROM bot_users WHERE user_id = ?`, userID)
		return execErr
	})
	return classifySQLiteErr(err)
}

func (s *SQLiteStore) ClearBotUsers() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.readOnly {
		return fmt.Errorf("cannot clear bot_users from read-only SQLite store")
	}
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		_, execErr := tx.Exec(`DELETE FROM bot_users`)
		return execErr
	})
	return classifySQLiteErr(err)
}

func (s *SQLiteStore) GetBotState(key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var val string
	err := s.execWithBusyRetry(func() error {
		qErr := s.db.QueryRow(`SELECT value FROM bot_state WHERE key = ?`, strings.TrimSpace(key)).Scan(&val)
		if qErr == sql.ErrNoRows {
			val = ""
			return nil
		}
		return qErr
	})
	if err != nil {
		return "", classifySQLiteErr(err)
	}
	return val, nil
}

func (s *SQLiteStore) SetBotState(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.readOnly {
		return fmt.Errorf("cannot write bot_state to read-only SQLite store")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("bot state key cannot be empty")
	}
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		_, execErr := tx.Exec(`
			INSERT INTO bot_state(key, value)
			VALUES(?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value
		`, key, value)
		return execErr
	})
	return classifySQLiteErr(err)
}

// ── Generic per-table sync helpers ───────────────────────────────────────────

func saveConfigTx(tx *connTx, d *domain.Diary, revision int64) error {
	rawSettings, err := json.Marshal(d.Settings)
	if err != nil {
		return err
	}
	timerJSON := ""
	if d.ActiveTimer != nil {
		rawTimer, err := json.Marshal(d.ActiveTimer)
		if err != nil {
			return err
		}
		timerJSON = string(rawTimer)
	}
	_, err = tx.Exec(`
		INSERT INTO config(id, owner, settings_json, active_timer_json, updated_at, diary_revision)
		VALUES(1, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			owner             = excluded.owner,
			settings_json     = excluded.settings_json,
			active_timer_json = excluded.active_timer_json,
			updated_at        = excluded.updated_at,
			diary_revision    = excluded.diary_revision
	`, d.Owner, string(rawSettings), timerJSON, d.UpdatedAt.Format(time.RFC3339Nano), revision)
	return err
}

type tableSyncSpec[T any, K comparable] struct {
	key        func(T) K
	equal      func(a, b T) bool
	deleteSQL  string
	deleteArgs func(K) []any
	upsertSQL  string
	upsertArgs func(T) ([]any, error)
}

func syncTableTx[T any, K comparable](tx *connTx, prev, cur []T, spec tableSyncSpec[T, K]) error {
	if len(prev) == len(cur) {
		same := true
		for i := range cur {
			if !spec.equal(prev[i], cur[i]) {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}

	prevByKey := make(map[K]T, len(prev))
	for _, item := range prev {
		prevByKey[spec.key(item)] = item
	}
	curKeys := make(map[K]struct{}, len(cur))
	for _, item := range cur {
		curKeys[spec.key(item)] = struct{}{}
	}

	var delStmt *sql.Stmt
	defer func() {
		if delStmt != nil {
			_ = delStmt.Close()
		}
	}()
	for _, item := range prev {
		k := spec.key(item)
		if _, exists := curKeys[k]; !exists {
			if delStmt == nil {
				var err error
				delStmt, err = tx.Prepare(spec.deleteSQL)
				if err != nil {
					return err
				}
			}
			if _, err := delStmt.Exec(spec.deleteArgs(k)...); err != nil {
				return err
			}
		}
	}

	var upsertStmt *sql.Stmt
	defer func() {
		if upsertStmt != nil {
			_ = upsertStmt.Close()
		}
	}()
	for _, item := range cur {
		k := spec.key(item)
		if old, exists := prevByKey[k]; exists && spec.equal(old, item) {
			continue
		}
		if upsertStmt == nil {
			var err error
			upsertStmt, err = tx.Prepare(spec.upsertSQL)
			if err != nil {
				return err
			}
		}
		args, err := spec.upsertArgs(item)
		if err != nil {
			return err
		}
		if _, err := upsertStmt.Exec(args...); err != nil {
			return err
		}
	}
	return nil
}

type noteCompositeKey struct {
	year    string
	subject string
}

type snapCompositeKey struct {
	year   string
	period int
}

func syncAllTablesTx(tx *connTx, prev, cur *domain.Diary) error {
	if err := syncTableTx(tx, prev.Years, cur.Years, tableSyncSpec[domain.YearConfig, string]{
		key:        func(y domain.YearConfig) string { return y.Year },
		equal:      func(a, b domain.YearConfig) bool { return a == b },
		deleteSQL:  `DELETE FROM academic_years WHERE year = ?`,
		deleteArgs: func(k string) []any { return []any{k} },
		upsertSQL: `INSERT INTO academic_years(year, grading_scale, period_mode, threshold_1, threshold_2, threshold_3, period_weights)
			VALUES(?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(year) DO UPDATE SET
				grading_scale  = excluded.grading_scale,
				period_mode    = excluded.period_mode,
				threshold_1    = excluded.threshold_1,
				threshold_2    = excluded.threshold_2,
				threshold_3    = excluded.threshold_3,
				period_weights = excluded.period_weights`,
		upsertArgs: func(y domain.YearConfig) ([]any, error) {
			pwRaw, err := json.Marshal(y.PeriodWeights)
			if err != nil {
				return nil, err
			}
			return []any{y.Year, y.GradingScale, y.PeriodMode, y.Thresholds[0], y.Thresholds[1], y.Thresholds[2], string(pwRaw)}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Grades, cur.Grades, tableSyncSpec[domain.Grade, int]{
		key: func(g domain.Grade) int { return g.ID },
		equal: func(a, b domain.Grade) bool {
			return a.ID == b.ID && a.AcademicYear == b.AcademicYear &&
				a.Subject == b.Subject && a.Value == b.Value &&
				domain.NormalizeWeight(a.Weight) == domain.NormalizeWeight(b.Weight) &&
				a.Period == b.Period && a.Category == b.Category &&
				a.Comment == b.Comment && a.Draft == b.Draft && a.Date.Equal(b.Date)
		},
		deleteSQL:  `DELETE FROM grades WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO grades(id, academic_year, subject, value, weight, period, category, comment, draft, date)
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
				date          = excluded.date`,
		upsertArgs: func(g domain.Grade) ([]any, error) {
			return []any{
				g.ID, g.AcademicYear, g.Subject, g.Value, domain.NormalizeWeight(g.Weight),
				g.Period, domain.NormalizeGradeCategory(g.Category), g.Comment,
				boolToInt(g.Draft), g.Date.Format(time.RFC3339Nano),
			}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Remarks, cur.Remarks, tableSyncSpec[domain.Remark, int]{
		key: func(r domain.Remark) int { return r.ID },
		equal: func(a, b domain.Remark) bool {
			return a.ID == b.ID && a.AcademicYear == b.AcademicYear &&
				a.Subject == b.Subject && a.Period == b.Period &&
				a.Text == b.Text && a.Resolved == b.Resolved && a.Date.Equal(b.Date)
		},
		deleteSQL:  `DELETE FROM remarks WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO remarks(id, academic_year, subject, period, text, resolved, date)
			VALUES(?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				academic_year = excluded.academic_year,
				subject       = excluded.subject,
				period        = excluded.period,
				text          = excluded.text,
				resolved      = excluded.resolved,
				date          = excluded.date`,
		upsertArgs: func(r domain.Remark) ([]any, error) {
			return []any{r.ID, r.AcademicYear, r.Subject, r.Period, r.Text, boolToInt(r.Resolved), r.Date.Format(time.RFC3339Nano)}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Attendance, cur.Attendance, tableSyncSpec[domain.Attendance, int]{
		key: func(a domain.Attendance) int { return a.ID },
		equal: func(a, b domain.Attendance) bool {
			return a.ID == b.ID && a.AcademicYear == b.AcademicYear &&
				a.Subject == b.Subject && a.Period == b.Period &&
				a.Kind == b.Kind && a.Lessons == b.Lessons && a.Reason == b.Reason && a.Date.Equal(b.Date)
		},
		deleteSQL:  `DELETE FROM attendance WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO attendance(id, academic_year, subject, period, kind, lessons, reason, date)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				academic_year = excluded.academic_year,
				subject       = excluded.subject,
				period        = excluded.period,
				kind          = excluded.kind,
				lessons       = excluded.lessons,
				reason        = excluded.reason,
				date          = excluded.date`,
		upsertArgs: func(a domain.Attendance) ([]any, error) {
			return []any{a.ID, a.AcademicYear, a.Subject, a.Period, a.Kind, a.Lessons, a.Reason, a.Date.Format(time.RFC3339Nano)}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Homeworks, cur.Homeworks, tableSyncSpec[domain.Homework, int]{
		key: func(h domain.Homework) int { return h.ID },
		equal: func(a, b domain.Homework) bool {
			return a.ID == b.ID && a.Subject == b.Subject && a.Task == b.Task &&
				a.DueDate == b.DueDate && a.Priority == b.Priority && a.Done == b.Done &&
				a.Recurrence == b.Recurrence && slices.Equal(a.Subtasks, b.Subtasks) && a.Created.Equal(b.Created)
		},
		deleteSQL:  `DELETE FROM homeworks WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO homeworks(id, subject, task, due_date, priority, done, recurrence, subtasks, created)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				subject    = excluded.subject,
				task       = excluded.task,
				due_date   = excluded.due_date,
				priority   = excluded.priority,
				done       = excluded.done,
				recurrence = excluded.recurrence,
				subtasks   = excluded.subtasks,
				created    = excluded.created`,
		upsertArgs: func(h domain.Homework) ([]any, error) {
			subJSON := "[]"
			if len(h.Subtasks) > 0 {
				raw, err := json.Marshal(h.Subtasks)
				if err != nil {
					return nil, err
				}
				subJSON = string(raw)
			}
			return []any{
				h.ID, h.Subject, h.Task, h.DueDate, boolToInt(h.Priority), boolToInt(h.Done),
				domain.NormalizeRecurrence(h.Recurrence), subJSON, h.Created.Format(time.RFC3339Nano),
			}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Schedule, cur.Schedule, tableSyncSpec[domain.Lesson, int]{
		key:        func(l domain.Lesson) int { return l.ID },
		equal:      func(a, b domain.Lesson) bool { return a == b },
		deleteSQL:  `DELETE FROM schedule WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO schedule(id, day, start_time, subject, room, week_parity)
			VALUES(?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				day         = excluded.day,
				start_time  = excluded.start_time,
				subject     = excluded.subject,
				room        = excluded.room,
				week_parity = excluded.week_parity`,
		upsertArgs: func(l domain.Lesson) ([]any, error) {
			return []any{l.ID, l.Day, l.StartTime, l.Subject, l.Room, domain.NormalizeWeekParity(l.WeekParity)}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.BellSchedule, cur.BellSchedule, tableSyncSpec[domain.BellSlot, int]{
		key:        func(bs domain.BellSlot) int { return bs.LessonNumber },
		equal:      func(a, b domain.BellSlot) bool { return a == b },
		deleteSQL:  `DELETE FROM bell_schedule WHERE lesson_number = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO bell_schedule(lesson_number, start_time, end_time)
			VALUES(?, ?, ?)
			ON CONFLICT(lesson_number) DO UPDATE SET
				start_time = excluded.start_time,
				end_time   = excluded.end_time`,
		upsertArgs: func(bs domain.BellSlot) ([]any, error) {
			return []any{bs.LessonNumber, bs.StartTime, bs.EndTime}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Exams, cur.Exams, tableSyncSpec[domain.Exam, int]{
		key: func(ex domain.Exam) int { return ex.ID },
		equal: func(a, b domain.Exam) bool {
			return a.ID == b.ID && a.Subject == b.Subject && a.Title == b.Title &&
				a.Kind == b.Kind && a.Date == b.Date && a.Room == b.Room &&
				a.Notes == b.Notes && a.Prepared == b.Prepared && a.Created.Equal(b.Created)
		},
		deleteSQL:  `DELETE FROM exams WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO exams(id, subject, title, kind, date, room, notes, prepared, created)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				subject  = excluded.subject,
				title    = excluded.title,
				kind     = excluded.kind,
				date     = excluded.date,
				room     = excluded.room,
				notes    = excluded.notes,
				prepared = excluded.prepared,
				created  = excluded.created`,
		upsertArgs: func(ex domain.Exam) ([]any, error) {
			return []any{ex.ID, ex.Subject, ex.Title, ex.Kind, ex.Date, ex.Room, ex.Notes, boolToInt(ex.Prepared), ex.Created.Format(time.RFC3339Nano)}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Notes, cur.Notes, tableSyncSpec[domain.SubjectNote, noteCompositeKey]{
		key: func(n domain.SubjectNote) noteCompositeKey {
			return noteCompositeKey{year: n.AcademicYear, subject: n.Subject}
		},
		equal: func(a, b domain.SubjectNote) bool {
			return a.AcademicYear == b.AcademicYear && a.Subject == b.Subject &&
				a.Teacher == b.Teacher && a.Notes == b.Notes &&
				a.TargetGrade == b.TargetGrade && a.Credits == b.Credits && a.UpdatedAt.Equal(b.UpdatedAt)
		},
		deleteSQL:  `DELETE FROM subject_notes WHERE academic_year = ? AND subject = ?`,
		deleteArgs: func(k noteCompositeKey) []any { return []any{k.year, k.subject} },
		upsertSQL: `INSERT INTO subject_notes(academic_year, subject, teacher, notes, target_grade, credits, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(academic_year, subject) DO UPDATE SET
				teacher      = excluded.teacher,
				notes        = excluded.notes,
				target_grade = excluded.target_grade,
				credits      = excluded.credits,
				updated_at   = excluded.updated_at`,
		upsertArgs: func(n domain.SubjectNote) ([]any, error) {
			return []any{n.AcademicYear, n.Subject, n.Teacher, n.Notes, n.TargetGrade, domain.NormalizeCredits(n.Credits), n.UpdatedAt.Format(time.RFC3339Nano)}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.StudySessions, cur.StudySessions, tableSyncSpec[domain.StudySession, int]{
		key: func(s domain.StudySession) int { return s.ID },
		equal: func(a, b domain.StudySession) bool {
			return a.ID == b.ID && a.Subject == b.Subject && a.Minutes == b.Minutes &&
				a.Notes == b.Notes && a.TargetKind == b.TargetKind &&
				a.TargetID == b.TargetID && a.TargetTitle == b.TargetTitle && a.CompletedAt.Equal(b.CompletedAt)
		},
		deleteSQL:  `DELETE FROM study_sessions WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO study_sessions(id, subject, minutes, notes, target_kind, target_id, target_title, completed_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				subject      = excluded.subject,
				minutes      = excluded.minutes,
				notes        = excluded.notes,
				target_kind  = excluded.target_kind,
				target_id    = excluded.target_id,
				target_title = excluded.target_title,
				completed_at = excluded.completed_at`,
		upsertArgs: func(s domain.StudySession) ([]any, error) {
			return []any{s.ID, s.Subject, s.Minutes, s.Notes, s.TargetKind, s.TargetID, s.TargetTitle, s.CompletedAt.Format(time.RFC3339Nano)}, nil
		},
	}); err != nil {
		return err
	}

	return syncTableTx(tx, prev.PeriodSnapshots, cur.PeriodSnapshots, tableSyncSpec[domain.PeriodSnapshot, snapCompositeKey]{
		key: func(snap domain.PeriodSnapshot) snapCompositeKey {
			return snapCompositeKey{year: snap.AcademicYear, period: snap.Period}
		},
		equal: func(a, b domain.PeriodSnapshot) bool {
			return a.AcademicYear == b.AcademicYear && a.Period == b.Period &&
				a.GradingScale == b.GradingScale && a.Thresholds == b.Thresholds &&
				a.OverallAvg == b.OverallAvg && a.FrozenAt.Equal(b.FrozenAt) &&
				slices.Equal(a.Subjects, b.Subjects) && slices.Equal(a.Buckets, b.Buckets)
		},
		deleteSQL:  `DELETE FROM period_snapshots WHERE academic_year = ? AND period = ?`,
		deleteArgs: func(k snapCompositeKey) []any { return []any{k.year, k.period} },
		upsertSQL: `INSERT INTO period_snapshots(academic_year, period, grading_scale, threshold_1, threshold_2, threshold_3, frozen_at, overall_avg, subjects, buckets)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(academic_year, period) DO UPDATE SET
				grading_scale = excluded.grading_scale,
				threshold_1   = excluded.threshold_1,
				threshold_2   = excluded.threshold_2,
				threshold_3   = excluded.threshold_3,
				frozen_at     = excluded.frozen_at,
				overall_avg   = excluded.overall_avg,
				subjects      = excluded.subjects,
				buckets       = excluded.buckets`,
		upsertArgs: func(snap domain.PeriodSnapshot) ([]any, error) {
			rawSubj, err := json.Marshal(snap.Subjects)
			if err != nil {
				return nil, err
			}
			bucketsJSON := "[]"
			if len(snap.Buckets) > 0 {
				rawBuckets, err := json.Marshal(snap.Buckets)
				if err != nil {
					return nil, err
				}
				bucketsJSON = string(rawBuckets)
			}
			return []any{
				snap.AcademicYear, snap.Period, snap.GradingScale,
				snap.Thresholds[0], snap.Thresholds[1], snap.Thresholds[2],
				snap.FrozenAt.Format(time.RFC3339Nano), snap.OverallAvg, string(rawSubj), bucketsJSON,
			}, nil
		},
	})
}
