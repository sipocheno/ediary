package storage

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"ediary/internal/domain"
)

const maxUndoLogEntries = 50

var sqliteBusyRetries = [...]time.Duration{
	20 * time.Millisecond,
	40 * time.Millisecond,
	75 * time.Millisecond,
	110 * time.Millisecond,
	150 * time.Millisecond,
}

// SQLiteStore persists diary data, persistent undo_log (with diff_json metadata), Telegram bot
// tables, external e-diary sync tables, final grades, activities, and homework attachments in SQLite
// (PRAGMA user_version = 22) using WAL mode, BEGIN DEFERRED reads, and BEGIN IMMEDIATE atomic writes.
type SQLiteStore struct {
	mu           sync.Mutex
	db           *sql.DB
	path         string
	defaultLang  string
	readOnly     bool
	lastSaved    *domain.Diary
	lastDiaryRev int64
	hasDiaryRev  bool
}

var (
	_ Store     = (*SQLiteStore)(nil)
	_ BotStore  = (*SQLiteStore)(nil)
	_ UndoStore = (*SQLiteStore)(nil)
)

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
	return (&url.URL{
		Scheme:   "file",
		Path:     slashed,
		RawQuery: params.Encode(),
	}).String()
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
		"not a database", "malformed", "corrupt",
		"file is encrypted", "no such table", "no such column",
	} {
		if strings.Contains(msg, tok) {
			return fmt.Errorf("%w: %v", ErrDatabaseCorrupted, err)
		}
	}
	return err
}

func configureSQLitePool(db *sql.DB) {
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
}

func hasNonEmptyWAL(path string) bool {
	info, err := os.Stat(path + "-wal")
	return err == nil && !info.IsDir() && info.Size() > 0
}

func OpenSQLite(path, defaultLang string) (*SQLiteStore, error) {
	dsn := path
	existed := false
	if path != ":memory:" {
		path = ExpandUserPath(path)
		if dir := filepath.Dir(path); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
		}
		existed = FileExists(path)
		params := url.Values{}
		params.Add("_pragma", "busy_timeout(5000)")
		params.Add("_pragma", "foreign_keys(1)")
		params.Add("_pragma", "synchronous(NORMAL)")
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
	if ver, vErr := s.schemaVersion(); vErr == nil && ver != 0 && ver != domain.CurrentSchemaVersion && ver != 18 && ver != 19 && ver != 20 && ver != 21 && path != ":memory:" {
		// Forward migrations are maintained starting from v18 -> v19 -> v20 -> v21 -> v22; safely quarantine older (< v18) or future incompatible DBs.
		_ = db.Close()
		if _, qErr := QuarantineCorrupted(path); qErr != nil {
			return nil, fmt.Errorf("quarantine incompatible schema v%d database: %w", ver, qErr)
		}
		existed = false
		db, err = sql.Open("sqlite", dsn)
		if err != nil {
			return nil, err
		}
		configureSQLitePool(db)
		s = &SQLiteStore{db: db, path: path, defaultLang: defaultLang}
	}
	if err := s.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	_, _ = s.diaryRevisionLocked()
	if path != ":memory:" {
		if !existed {
			_ = os.Chmod(path, privateFilePerm)
		}
		for _, sidecar := range []string{path + "-wal", path + "-shm"} {
			if err := os.Chmod(sidecar, privateFilePerm); err != nil && !os.IsNotExist(err) {
				_ = err
			}
		}
	}
	return s, nil
}

// OpenSQLiteReadOnly opens an existing SQLite database strictly in read-only mode
// without creating tables or mutating disk files.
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
		if hasNonEmptyWAL(path) {
			return nil, fmt.Errorf("cannot open WAL-mode database read-only with uncheckpointed -wal file (%s-wal): %w", path, err)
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
	if ver != domain.CurrentSchemaVersion && ver != 18 && ver != 19 && ver != 20 && ver != 21 {
		_ = s.Close()
		return nil, fmt.Errorf("%w: found schema v%d, expected v%d",
			ErrUnsupportedSchema, ver, domain.CurrentSchemaVersion)
	}
	_, _ = s.diaryRevisionLocked()
	return s, nil
}

func (s *SQLiteStore) Path() string { return s.path }
func (s *SQLiteStore) Kind() string { return "SQLite" }

// CheckpointWAL runs PRAGMA wal_checkpoint(mode) on a writable file-backed SQLite database.
// Mode must be "PASSIVE", "FULL", "RESTART", or "TRUNCATE".
func (s *SQLiteStore) CheckpointWAL(mode string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly || s.path == ":memory:" {
		return nil
	}
	switch strings.ToUpper(strings.TrimSpace(mode)) {
	case "PASSIVE", "FULL", "RESTART", "TRUNCATE":
		mode = strings.ToUpper(strings.TrimSpace(mode))
	default:
		mode = "PASSIVE"
	}
	return s.execWithBusyRetry(func() error {
		_, err := s.db.Exec("PRAGMA wal_checkpoint(" + mode + ");")
		return err
	})
}

func (s *SQLiteStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.readOnly && s.path != ":memory:" {
		_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
	}
	return s.db.Close()
}

// DataVersion returns SQLite's connection-level PRAGMA data_version for detecting any external write.
func (s *SQLiteStore) DataVersion() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	var rev int64
	err := s.execWithBusyRetry(func() error {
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
	s.lastDiaryRev = rev
	s.hasDiaryRev = true
	return rev, nil
}

// DiaryRevision returns the monotonic diary revision stored in config.diary_revision.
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
	if ver == 18 {
		if err := s.migrateV18ToV19(); err != nil {
			return err
		}
		if err := s.migrateV19ToV20(); err != nil {
			return err
		}
		if err := s.migrateV20ToV21(); err != nil {
			return err
		}
		return s.migrateV21ToV22()
	}
	if ver == 19 {
		if err := s.migrateV19ToV20(); err != nil {
			return err
		}
		if err := s.migrateV20ToV21(); err != nil {
			return err
		}
		return s.migrateV21ToV22()
	}
	if ver == 20 {
		if err := s.migrateV20ToV21(); err != nil {
			return err
		}
		return s.migrateV21ToV22()
	}
	if ver == 21 {
		return s.migrateV21ToV22()
	}
	if ver != 0 && ver != domain.CurrentSchemaVersion {
		return fmt.Errorf("%w: found schema v%d, expected v%d",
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
		`CREATE TABLE IF NOT EXISTS subjects (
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
			attestation_type TEXT NOT NULL DEFAULT '',
			max_points       REAL NOT NULL DEFAULT 0,
			brs_pass         REAL NOT NULL DEFAULT 0,
			brs_good         REAL NOT NULL DEFAULT 0,
			brs_excellent    REAL NOT NULL DEFAULT 0,
			retakes_count    INTEGER NOT NULL DEFAULT 0,
			session_date     TEXT NOT NULL DEFAULT '',
			session_room     TEXT NOT NULL DEFAULT '',
			checkpoints_json TEXT NOT NULL DEFAULT '[]',
			updated_at       TEXT NOT NULL,
			UNIQUE(academic_year, name)
		);`,
		`CREATE TABLE IF NOT EXISTS period_ranges (
			academic_year TEXT NOT NULL,
			period        INTEGER NOT NULL,
			name          TEXT NOT NULL DEFAULT '',
			start_date    TEXT NOT NULL,
			end_date      TEXT NOT NULL,
			PRIMARY KEY (academic_year, period)
		);`,
		`CREATE TABLE IF NOT EXISTS holidays (
			id            INTEGER PRIMARY KEY,
			academic_year TEXT NOT NULL,
			name          TEXT NOT NULL,
			start_date    TEXT NOT NULL,
			end_date      TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS grades (
			id            INTEGER PRIMARY KEY,
			sync_uid      TEXT NOT NULL DEFAULT '',
			academic_year TEXT NOT NULL,
			subject_id    INTEGER NOT NULL DEFAULT 0,
			subject       TEXT NOT NULL,
			value_100     INTEGER NOT NULL,
			weight        REAL NOT NULL DEFAULT 1.0,
			period        INTEGER NOT NULL,
			category      TEXT NOT NULL DEFAULT '',
			comment       TEXT NOT NULL DEFAULT '',
			draft         INTEGER NOT NULL DEFAULT 0,
			date          TEXT NOT NULL,
			updated_at    TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS final_grades (
			id            INTEGER PRIMARY KEY,
			sync_uid      TEXT NOT NULL DEFAULT '',
			academic_year TEXT NOT NULL,
			subject_id    INTEGER NOT NULL DEFAULT 0,
			subject       TEXT NOT NULL,
			kind          TEXT NOT NULL DEFAULT 'period',
			period        INTEGER NOT NULL DEFAULT 0,
			value_100     INTEGER NOT NULL DEFAULT 0,
			raw_value     TEXT NOT NULL DEFAULT '',
			source        TEXT NOT NULL DEFAULT 'manual',
			comment       TEXT NOT NULL DEFAULT '',
			updated_at    TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS remarks (
			id            INTEGER PRIMARY KEY,
			sync_uid      TEXT NOT NULL DEFAULT '',
			academic_year TEXT NOT NULL,
			subject_id    INTEGER NOT NULL DEFAULT 0,
			subject       TEXT NOT NULL,
			period        INTEGER NOT NULL,
			text          TEXT NOT NULL DEFAULT '',
			topic         TEXT NOT NULL DEFAULT '',
			resolved      INTEGER NOT NULL DEFAULT 0,
			date          TEXT NOT NULL,
			updated_at    TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS attendance (
			id            INTEGER PRIMARY KEY,
			sync_uid      TEXT NOT NULL DEFAULT '',
			academic_year TEXT NOT NULL,
			subject_id    INTEGER NOT NULL DEFAULT 0,
			subject       TEXT NOT NULL,
			period        INTEGER NOT NULL,
			kind          TEXT NOT NULL DEFAULT 'absent',
			lessons       INTEGER NOT NULL DEFAULT 1,
			reason        TEXT NOT NULL DEFAULT '',
			date          TEXT NOT NULL,
			updated_at    TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS homeworks (
			id                   INTEGER PRIMARY KEY,
			sync_uid             TEXT NOT NULL DEFAULT '',
			academic_year        TEXT NOT NULL,
			subject_id           INTEGER NOT NULL DEFAULT 0,
			subject              TEXT NOT NULL,
			task                 TEXT NOT NULL,
			due_date             TEXT NOT NULL,
			priority             INTEGER NOT NULL DEFAULT 0,
			done                 INTEGER NOT NULL DEFAULT 0,
			recurrence           TEXT NOT NULL DEFAULT '',
			est_minutes          INTEGER NOT NULL DEFAULT 0,
			tags                 TEXT NOT NULL DEFAULT '[]',
			link                 TEXT NOT NULL DEFAULT '',
			notes                TEXT NOT NULL DEFAULT '',
			dismissed_assessment INTEGER NOT NULL DEFAULT 0,
			subtasks             TEXT NOT NULL DEFAULT '[]',
			created              TEXT NOT NULL,
			updated_at           TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS hw_attachments (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			homework_id  INTEGER NOT NULL,
			name         TEXT NOT NULL,
			mime_type    TEXT NOT NULL DEFAULT 'application/octet-stream',
			size_bytes   INTEGER NOT NULL DEFAULT 0,
			local_path   TEXT NOT NULL,
			source_url   TEXT NOT NULL DEFAULT '',
			source_kind  TEXT NOT NULL DEFAULT 'user',
			last_access  TEXT NOT NULL DEFAULT '',
			created_at   TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS schedule (
			id            INTEGER PRIMARY KEY,
			sync_uid      TEXT NOT NULL DEFAULT '',
			academic_year TEXT NOT NULL,
			day           INTEGER NOT NULL,
			start_time    TEXT NOT NULL,
			subject_id    INTEGER NOT NULL DEFAULT 0,
			subject       TEXT NOT NULL,
			room          TEXT NOT NULL DEFAULT '',
			week_parity   INTEGER NOT NULL DEFAULT 0,
			updated_at    TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS schedule_overrides (
			id            INTEGER PRIMARY KEY,
			academic_year TEXT NOT NULL,
			date          TEXT NOT NULL,
			lesson_id     INTEGER NOT NULL DEFAULT 0,
			canceled      INTEGER NOT NULL DEFAULT 0,
			start_time    TEXT NOT NULL DEFAULT '',
			subject_id    INTEGER NOT NULL DEFAULT 0,
			subject       TEXT NOT NULL DEFAULT '',
			room          TEXT NOT NULL DEFAULT '',
			notes         TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS bell_schedule (
			academic_year TEXT NOT NULL,
			lesson_number INTEGER NOT NULL,
			start_time    TEXT NOT NULL,
			end_time      TEXT NOT NULL,
			PRIMARY KEY (academic_year, lesson_number)
		);`,
		`CREATE TABLE IF NOT EXISTS activities (
			id            INTEGER PRIMARY KEY,
			sync_uid      TEXT    NOT NULL DEFAULT '',
			academic_year TEXT    NOT NULL DEFAULT '',
			title         TEXT    NOT NULL,
			category      TEXT    NOT NULL DEFAULT 'club',
			day           INTEGER NOT NULL DEFAULT 0,
			start_time    TEXT    NOT NULL,
			end_time      TEXT    NOT NULL DEFAULT '',
			location      TEXT    NOT NULL DEFAULT '',
			color         TEXT    NOT NULL DEFAULT '',
			notes         TEXT    NOT NULL DEFAULT '',
			enabled       INTEGER NOT NULL DEFAULT 1,
			updated_at    TEXT    NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS exams (
			id            INTEGER PRIMARY KEY,
			sync_uid      TEXT NOT NULL DEFAULT '',
			academic_year TEXT NOT NULL,
			subject_id    INTEGER NOT NULL DEFAULT 0,
			subject       TEXT NOT NULL,
			title         TEXT NOT NULL,
			kind          TEXT NOT NULL DEFAULT 'Test',
			date          TEXT NOT NULL,
			room          TEXT NOT NULL DEFAULT '',
			notes         TEXT NOT NULL DEFAULT '',
			prepared      INTEGER NOT NULL DEFAULT 0,
			created       TEXT NOT NULL,
			updated_at    TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS exam_prep_tracks (
			id            INTEGER PRIMARY KEY,
			academic_year TEXT NOT NULL,
			exam_id       INTEGER NOT NULL DEFAULT 0,
			subject_id    INTEGER NOT NULL DEFAULT 0,
			subject       TEXT NOT NULL,
			title         TEXT NOT NULL,
			exam_type     TEXT NOT NULL DEFAULT '',
			target_score  INTEGER NOT NULL DEFAULT 0,
			max_score     INTEGER NOT NULL DEFAULT 100,
			exam_date     TEXT NOT NULL DEFAULT '',
			topics        TEXT NOT NULL DEFAULT '[]',
			mocks         TEXT NOT NULL DEFAULT '[]',
			updated_at    TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS review_cards (
			id                   INTEGER PRIMARY KEY,
			sync_uid             TEXT NOT NULL DEFAULT '',
			academic_year        TEXT NOT NULL,
			subject_id           INTEGER NOT NULL DEFAULT 0,
			subject              TEXT NOT NULL,
			deck                 TEXT NOT NULL DEFAULT '',
			tags                 TEXT NOT NULL DEFAULT '[]',
			prompt               TEXT NOT NULL,
			answer               TEXT NOT NULL DEFAULT '',
			source_grade_id      INTEGER NOT NULL DEFAULT 0,
			source_exam_id       INTEGER NOT NULL DEFAULT 0,
			source_prep_track_id INTEGER NOT NULL DEFAULT 0,
			source_mock_id       INTEGER NOT NULL DEFAULT 0,
			exam_track_id        INTEGER NOT NULL DEFAULT 0,
			topic_id             INTEGER NOT NULL DEFAULT 0,
			interval_days        INTEGER NOT NULL DEFAULT 0,
			ease_factor          REAL NOT NULL DEFAULT 2.50,
			repetitions          INTEGER NOT NULL DEFAULT 0,
			lapses               INTEGER NOT NULL DEFAULT 0,
			total_reviews        INTEGER NOT NULL DEFAULT 0,
			scheduler            TEXT NOT NULL DEFAULT '',
			stability            REAL NOT NULL DEFAULT 0,
			difficulty           REAL NOT NULL DEFAULT 0,
			card_state           TEXT NOT NULL DEFAULT '',
			next_review          TEXT NOT NULL,
			last_review          TEXT NOT NULL DEFAULT '',
			created_at           TEXT NOT NULL,
			updated_at           TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS study_sessions (
			id            INTEGER PRIMARY KEY,
			sync_uid      TEXT NOT NULL DEFAULT '',
			academic_year TEXT NOT NULL,
			subject_id    INTEGER NOT NULL DEFAULT 0,
			subject       TEXT NOT NULL,
			minutes       INTEGER NOT NULL,
			notes         TEXT NOT NULL DEFAULT '',
			target_kind   TEXT NOT NULL DEFAULT '',
			target_id     INTEGER NOT NULL DEFAULT 0,
			target_title  TEXT NOT NULL DEFAULT '',
			completed_at  TEXT NOT NULL,
			updated_at    TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS reading_items (
			id               INTEGER PRIMARY KEY,
			sync_uid         TEXT NOT NULL DEFAULT '',
			academic_year    TEXT NOT NULL,
			subject          TEXT NOT NULL DEFAULT '',
			title            TEXT NOT NULL,
			kind             TEXT NOT NULL DEFAULT 'book',
			unit_label       TEXT NOT NULL DEFAULT 'pages',
			total_units      INTEGER NOT NULL DEFAULT 1,
			completed_units  INTEGER NOT NULL DEFAULT 0,
			due_date         TEXT NOT NULL DEFAULT '',
			exam_track_id    INTEGER NOT NULL DEFAULT 0,
			est_min_per_unit INTEGER NOT NULL DEFAULT 0,
			status           TEXT NOT NULL DEFAULT 'active',
			link             TEXT NOT NULL DEFAULT '',
			notes            TEXT NOT NULL DEFAULT '',
			updated_at       TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS pinned_timeboxes (
			id            INTEGER PRIMARY KEY,
			sync_uid      TEXT NOT NULL DEFAULT '',
			academic_year TEXT NOT NULL,
			date          TEXT NOT NULL,
			start_min     INTEGER NOT NULL DEFAULT 0,
			duration_min  INTEGER NOT NULL DEFAULT 30,
			kind          TEXT NOT NULL DEFAULT 'hw',
			ref_id        INTEGER NOT NULL DEFAULT 0,
			subject       TEXT NOT NULL DEFAULT '',
			title         TEXT NOT NULL DEFAULT '',
			updated_at    TEXT NOT NULL DEFAULT ''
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
		`CREATE TABLE IF NOT EXISTS weekly_reviews (
			id               INTEGER PRIMARY KEY,
			sync_uid         TEXT NOT NULL DEFAULT '',
			academic_year    TEXT NOT NULL,
			week_start       TEXT NOT NULL,
			completed_at     TEXT NOT NULL,
			health_score     INTEGER NOT NULL DEFAULT 0,
			focus_minutes    INTEGER NOT NULL DEFAULT 0,
			grades_count     INTEGER NOT NULL DEFAULT 0,
			done_homeworks   INTEGER NOT NULL DEFAULT 0,
			overdue_resolved INTEGER NOT NULL DEFAULT 0,
			win_note         TEXT NOT NULL DEFAULT '',
			focus_note       TEXT NOT NULL DEFAULT '',
			updated_at       TEXT NOT NULL DEFAULT '',
			UNIQUE(academic_year, week_start)
		);`,
		`CREATE TABLE IF NOT EXISTS sync_tombstones (
			entity_type   TEXT NOT NULL,
			tombstone_key TEXT NOT NULL,
			entity_id     INTEGER NOT NULL DEFAULT 0,
			entity_uid    TEXT NOT NULL DEFAULT '',
			deleted_at    TEXT NOT NULL,
			PRIMARY KEY (entity_type, tombstone_key)
		);`,
		`CREATE TABLE IF NOT EXISTS undo_log (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			origin     TEXT NOT NULL,
			label      TEXT NOT NULL,
			created_at TEXT NOT NULL,
			diff_json  TEXT NOT NULL DEFAULT '{}',
			state_blob BLOB NOT NULL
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
		`CREATE TABLE IF NOT EXISTS provider_accounts (
			id                  INTEGER PRIMARY KEY AUTOINCREMENT,
			provider            TEXT NOT NULL,
			external_account_id TEXT NOT NULL DEFAULT '',
			display_name        TEXT NOT NULL DEFAULT '',
			school              TEXT NOT NULL DEFAULT '',
			class_name          TEXT NOT NULL DEFAULT '',
			enabled             INTEGER NOT NULL DEFAULT 1,
			poll_interval_min   INTEGER NOT NULL DEFAULT 30,
			pause_night         INTEGER NOT NULL DEFAULT 1,
			pause_holidays      INTEGER NOT NULL DEFAULT 1,
			status              TEXT NOT NULL DEFAULT 'connected',
			last_sync_at        TEXT NOT NULL DEFAULT '',
			last_error          TEXT NOT NULL DEFAULT '',
			meta_json           TEXT NOT NULL DEFAULT '{}',
			created_at          TEXT NOT NULL DEFAULT '',
			updated_at          TEXT NOT NULL DEFAULT '',
			UNIQUE(provider, external_account_id)
		);`,
		`CREATE TABLE IF NOT EXISTS external_links (
			provider     TEXT NOT NULL,
			account_id   INTEGER NOT NULL,
			entity_type  TEXT NOT NULL,
			external_id  TEXT NOT NULL,
			local_id     INTEGER NOT NULL,
			content_hash TEXT NOT NULL DEFAULT '',
			synced_at    TEXT NOT NULL,
			PRIMARY KEY (provider, account_id, entity_type, external_id)
		);`,
		`CREATE TABLE IF NOT EXISTS push_subscriptions (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			endpoint   TEXT NOT NULL UNIQUE,
			p256dh     TEXT NOT NULL,
			auth       TEXT NOT NULL,
			label      TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS vapid_keys (
			id         INTEGER PRIMARY KEY CHECK (id = 1),
			public_key TEXT NOT NULL,
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_external_links_local ON external_links(provider, account_id, entity_type, local_id);`,
		`CREATE INDEX IF NOT EXISTS idx_subjects_year ON subjects(academic_year, name);`,
		`CREATE INDEX IF NOT EXISTS idx_grades_year_period_date ON grades(academic_year, period, date);`,
		`CREATE INDEX IF NOT EXISTS idx_remarks_year_period_date ON remarks(academic_year, period, date);`,
		`CREATE INDEX IF NOT EXISTS idx_attendance_year_period_date ON attendance(academic_year, period, date);`,
		`CREATE INDEX IF NOT EXISTS idx_homeworks_year_due ON homeworks(academic_year, due_date);`,
		`CREATE INDEX IF NOT EXISTS idx_schedule_year_day_time ON schedule(academic_year, day, start_time);`,
		`CREATE INDEX IF NOT EXISTS idx_overrides_year_date ON schedule_overrides(academic_year, date);`,
		`CREATE INDEX IF NOT EXISTS idx_exams_year_date ON exams(academic_year, date);`,
		`CREATE INDEX IF NOT EXISTS idx_review_year_next ON review_cards(academic_year, next_review);`,
		`CREATE INDEX IF NOT EXISTS idx_study_sessions_year_date ON study_sessions(academic_year, completed_at);`,
		`CREATE INDEX IF NOT EXISTS idx_weekly_reviews_year_week ON weekly_reviews(academic_year, week_start);`,
		`CREATE INDEX IF NOT EXISTS idx_activities_year_day_time ON activities(academic_year, day, start_time);`,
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
		err = s.execWithBusyRetry(func() error {
			_, execErr := s.db.Exec(fmt.Sprintf(`PRAGMA user_version = %d;`, domain.CurrentSchemaVersion))
			return execErr
		})
		if err != nil {
			return fmt.Errorf("set schema version: %w", classifySQLiteErr(err))
		}
	}
	return nil
}

// migrateV18ToV19 performs a safe transactional forward migration preserving all v18 user data
// (homework notes, SM-2/FSRS-6 cards, exam prep tracks, final grades, remarks, focus history, profiles).
func (s *SQLiteStore) migrateV18ToV19() error {
	stmts := []string{
		`PRAGMA journal_mode = WAL;`,
		`PRAGMA busy_timeout = 5000;`,
		`PRAGMA synchronous = NORMAL;`,
		`PRAGMA foreign_keys = ON;`,
	}
	for _, q := range stmts {
		if err := s.execWithBusyRetry(func() error { _, e := s.db.Exec(q); return e }); err != nil {
			return fmt.Errorf("migrate v18->v19 pragma: %w", classifySQLiteErr(err))
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withImmediateTxLocked(func(tx *connTx) error {
		if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS activities (
			id            INTEGER PRIMARY KEY,
			academic_year TEXT    NOT NULL DEFAULT '',
			title         TEXT    NOT NULL,
			category      TEXT    NOT NULL DEFAULT 'club',
			day           INTEGER NOT NULL DEFAULT 0,
			start_time    TEXT    NOT NULL,
			end_time      TEXT    NOT NULL DEFAULT '',
			location      TEXT    NOT NULL DEFAULT '',
			color         TEXT    NOT NULL DEFAULT '',
			notes         TEXT    NOT NULL DEFAULT '',
			enabled       INTEGER NOT NULL DEFAULT 1,
			updated_at    TEXT    NOT NULL DEFAULT ''
		);`); err != nil {
			return fmt.Errorf("migrate v18->v19 create activities: %w", classifySQLiteErr(err))
		}
		if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_activities_year_day_time ON activities(academic_year, day, start_time);`); err != nil {
			return fmt.Errorf("migrate v18->v19 index activities: %w", classifySQLiteErr(err))
		}
		if _, err := tx.Exec(`PRAGMA user_version = 19;`); err != nil {
			return fmt.Errorf("migrate v18->v19 set user_version: %w", classifySQLiteErr(err))
		}
		return nil
	})
}

// migrateV19ToV20 performs a safe transactional forward migration adding dismissed_assessment
// to homeworks while preserving 100% of existing v19 user data.
func (s *SQLiteStore) migrateV19ToV20() error {
	stmts := []string{
		`PRAGMA journal_mode = WAL;`,
		`PRAGMA busy_timeout = 5000;`,
		`PRAGMA synchronous = NORMAL;`,
		`PRAGMA foreign_keys = ON;`,
	}
	for _, q := range stmts {
		if err := s.execWithBusyRetry(func() error { _, e := s.db.Exec(q); return e }); err != nil {
			return fmt.Errorf("migrate v19->v20 pragma: %w", classifySQLiteErr(err))
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withImmediateTxLocked(func(tx *connTx) error {
		cols, err := tableColumnsTx(tx, "homeworks")
		if err != nil {
			return fmt.Errorf("migrate v19->v20 inspect homeworks: %w", classifySQLiteErr(err))
		}
		if !cols["dismissed_assessment"] {
			if _, err := tx.Exec(`ALTER TABLE homeworks ADD COLUMN dismissed_assessment INTEGER NOT NULL DEFAULT 0;`); err != nil {
				return fmt.Errorf("migrate v19->v20 add dismissed_assessment: %w", classifySQLiteErr(err))
			}
		}
		if _, err := tx.Exec(`PRAGMA user_version = 20;`); err != nil {
			return fmt.Errorf("migrate v19->v20 set user_version: %w", classifySQLiteErr(err))
		}
		return nil
	})
}

// migrateV20ToV21 adds university BRS columns to subjects and Web Push tables while preserving all v20 data.
func (s *SQLiteStore) migrateV20ToV21() error {
	stmts := []string{
		`PRAGMA journal_mode = WAL;`,
		`PRAGMA busy_timeout = 5000;`,
		`PRAGMA synchronous = NORMAL;`,
		`PRAGMA foreign_keys = ON;`,
	}
	for _, q := range stmts {
		if err := s.execWithBusyRetry(func() error { _, e := s.db.Exec(q); return e }); err != nil {
			return fmt.Errorf("migrate v20->v21 pragma: %w", classifySQLiteErr(err))
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withImmediateTxLocked(func(tx *connTx) error {
		cols, err := tableColumnsTx(tx, "subjects")
		if err != nil {
			return fmt.Errorf("migrate v20->v21 inspect subjects: %w", classifySQLiteErr(err))
		}
		addCols := []struct {
			name string
			ddl  string
		}{
			{"attestation_type", `ALTER TABLE subjects ADD COLUMN attestation_type TEXT NOT NULL DEFAULT '';`},
			{"max_points", `ALTER TABLE subjects ADD COLUMN max_points REAL NOT NULL DEFAULT 0;`},
			{"brs_pass", `ALTER TABLE subjects ADD COLUMN brs_pass REAL NOT NULL DEFAULT 0;`},
			{"brs_good", `ALTER TABLE subjects ADD COLUMN brs_good REAL NOT NULL DEFAULT 0;`},
			{"brs_excellent", `ALTER TABLE subjects ADD COLUMN brs_excellent REAL NOT NULL DEFAULT 0;`},
			{"retakes_count", `ALTER TABLE subjects ADD COLUMN retakes_count INTEGER NOT NULL DEFAULT 0;`},
			{"session_date", `ALTER TABLE subjects ADD COLUMN session_date TEXT NOT NULL DEFAULT '';`},
			{"session_room", `ALTER TABLE subjects ADD COLUMN session_room TEXT NOT NULL DEFAULT '';`},
			{"checkpoints_json", `ALTER TABLE subjects ADD COLUMN checkpoints_json TEXT NOT NULL DEFAULT '[]';`},
		}
		for _, c := range addCols {
			if !cols[c.name] {
				if _, err := tx.Exec(c.ddl); err != nil {
					return fmt.Errorf("migrate v20->v21 add %s: %w", c.name, classifySQLiteErr(err))
				}
			}
		}
		if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS push_subscriptions (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			endpoint   TEXT NOT NULL UNIQUE,
			p256dh     TEXT NOT NULL,
			auth       TEXT NOT NULL,
			label      TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`); err != nil {
			return fmt.Errorf("migrate v20->v21 create push_subscriptions: %w", classifySQLiteErr(err))
		}
		if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS vapid_keys (
			id         INTEGER PRIMARY KEY CHECK (id = 1),
			public_key TEXT NOT NULL,
			created_at TEXT NOT NULL
		);`); err != nil {
			return fmt.Errorf("migrate v20->v21 create vapid_keys: %w", classifySQLiteErr(err))
		}
		if _, err := tx.Exec(`PRAGMA user_version = 21;`); err != nil {
			return fmt.Errorf("migrate v20->v21 set user_version: %w", classifySQLiteErr(err))
		}
		return nil
	})
}

// migrateV21ToV22 adds collision-free sync_uid UUID columns to all synced entity tables
// and rebuilds sync_tombstones with (entity_type, tombstone_key) primary key so offline
// creations and deletions on separate devices never collide on integer ID=1.
func (s *SQLiteStore) migrateV21ToV22() error {
	stmts := []string{
		`PRAGMA journal_mode = WAL;`,
		`PRAGMA busy_timeout = 5000;`,
		`PRAGMA synchronous = NORMAL;`,
		`PRAGMA foreign_keys = ON;`,
	}
	for _, q := range stmts {
		if err := s.execWithBusyRetry(func() error { _, e := s.db.Exec(q); return e }); err != nil {
			return fmt.Errorf("migrate v21->v22 pragma: %w", classifySQLiteErr(err))
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withImmediateTxLocked(func(tx *connTx) error {
		tables := []string{
			"grades", "final_grades", "remarks", "attendance", "homeworks",
			"schedule", "activities", "exams", "review_cards", "study_sessions",
			"reading_items", "pinned_timeboxes", "weekly_reviews",
		}
		for _, tbl := range tables {
			cols, err := tableColumnsTx(tx, tbl)
			if err != nil {
				return fmt.Errorf("migrate v21->v22 inspect %s: %w", tbl, classifySQLiteErr(err))
			}
			if len(cols) > 0 && !cols["sync_uid"] {
				if _, err := tx.Exec(`ALTER TABLE ` + tbl + ` ADD COLUMN sync_uid TEXT NOT NULL DEFAULT '';`); err != nil {
					return fmt.Errorf("migrate v21->v22 add sync_uid to %s: %w", tbl, classifySQLiteErr(err))
				}
			}
		}

		tbCols, err := tableColumnsTx(tx, "sync_tombstones")
		if err != nil {
			return fmt.Errorf("migrate v21->v22 inspect sync_tombstones: %w", classifySQLiteErr(err))
		}
		if !tbCols["tombstone_key"] {
			if _, err := tx.Exec(`CREATE TABLE sync_tombstones_v22 (
				entity_type   TEXT NOT NULL,
				tombstone_key TEXT NOT NULL,
				entity_id     INTEGER NOT NULL DEFAULT 0,
				entity_uid    TEXT NOT NULL DEFAULT '',
				deleted_at    TEXT NOT NULL,
				PRIMARY KEY (entity_type, tombstone_key)
			);`); err != nil {
				return fmt.Errorf("migrate v21->v22 create sync_tombstones_v22: %w", classifySQLiteErr(err))
			}
			if _, err := tx.Exec(`INSERT OR IGNORE INTO sync_tombstones_v22(entity_type, tombstone_key, entity_id, entity_uid, deleted_at)
				SELECT entity_type, 'id:' || entity_id, entity_id, '', deleted_at FROM sync_tombstones;`); err != nil {
				return fmt.Errorf("migrate v21->v22 copy sync_tombstones: %w", classifySQLiteErr(err))
			}
			if _, err := tx.Exec(`DROP TABLE sync_tombstones;`); err != nil {
				return fmt.Errorf("migrate v21->v22 drop old sync_tombstones: %w", classifySQLiteErr(err))
			}
			if _, err := tx.Exec(`ALTER TABLE sync_tombstones_v22 RENAME TO sync_tombstones;`); err != nil {
				return fmt.Errorf("migrate v21->v22 rename sync_tombstones: %w", classifySQLiteErr(err))
			}
		}

		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d;`, domain.CurrentSchemaVersion)); err != nil {
			return fmt.Errorf("migrate v21->v22 set user_version: %w", classifySQLiteErr(err))
		}
		return nil
	})
}

func (s *SQLiteStore) newCleanDiary(now time.Time) *domain.Diary {
	cfg := domain.DefaultSettings(now)
	cfg.Language = s.defaultLang
	cfg.Normalize(now)
	yc := domain.DefaultYearConfig(cfg.OperationalYear)
	return domain.NewEmptyDiary("", cfg, yc, now)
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

func (s *SQLiteStore) loadLocked() (*domain.Diary, error) {
	now := time.Now()
	var (
		loaded     *domain.Diary
		beforeNorm *domain.Diary
		rev        int64
		found      bool
	)

	err := s.withReadTxLocked(func(tx *connTx) error {
		var txErr error
		loaded, beforeNorm, rev, found, txErr = loadDiaryTx(tx, now)
		return txErr
	})
	if err != nil {
		return nil, classifySQLiteErr(err)
	}

	if !found {
		if s.readOnly {
			return nil, fmt.Errorf("%w: %s", ErrUninitializedDB, s.path)
		}
		d := s.newCleanDiary(now)
		if saveErr := s.saveLocked(d); saveErr != nil {
			return nil, saveErr
		}
		return d, nil
	}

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
	d.EnsureSyncUIDs()

	var committedRev int64
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		var dbRev int64
		if err := tx.QueryRow(`SELECT diary_revision FROM config WHERE id = 1`).Scan(&dbRev); err != nil && err != sql.ErrNoRows {
			return err
		}

		prev := s.lastSaved
		if prev == nil || !s.hasDiaryRev || dbRev != s.lastDiaryRev {
			for _, table := range allDiaryTableNames {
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
		return nil
	})
	if err != nil {
		return classifySQLiteErr(err)
	}
	s.lastSaved = d.Clone()
	s.lastDiaryRev = committedRev
	s.hasDiaryRev = true
	return nil
}

func (s *SQLiteStore) Update(fn func(*domain.Diary) error) (*domain.Diary, error) {
	return s.UpdateWithMeta("", "", fn)
}

func (s *SQLiteStore) UpdateWithMeta(origin, label string, fn func(*domain.Diary) error) (*domain.Diary, error) {
	return s.UpdateLabeled(origin, func(d *domain.Diary) (string, error) {
		if err := fn(d); err != nil {
			return "", err
		}
		return label, nil
	})
}

// UpdateLabeled executes an atomic BEGIN IMMEDIATE read-modify-write and records the pre-mutation
// snapshot + DiffDiaries(after, before) into undo_log. Gzip compression of the cached snapshot
// runs outside both s.mu and the SQLite write lock in the common uncontended path.
func (s *SQLiteStore) UpdateLabeled(origin string, fn func(*domain.Diary) (string, error)) (*domain.Diary, error) {
	origin = strings.TrimSpace(origin)

	var (
		preCompressedRev  int64
		preCompressedBlob []byte
	)
	if origin != "" {
		var snapToCompress *domain.Diary
		var snapRev int64
		s.mu.Lock()
		if s.readOnly {
			s.mu.Unlock()
			return nil, fmt.Errorf("cannot update read-only SQLite store")
		}
		if s.lastSaved != nil && s.hasDiaryRev && s.lastDiaryRev > 0 {
			snapToCompress = s.lastSaved.Clone()
			snapRev = s.lastDiaryRev
		}
		s.mu.Unlock()

		if snapToCompress != nil {
			if gz, gzErr := CompressDiaryGzip(snapToCompress); gzErr == nil {
				preCompressedRev = snapRev
				preCompressedBlob = gz
			}
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.readOnly {
		return nil, fmt.Errorf("cannot update read-only SQLite store")
	}

	var (
		result       *domain.Diary
		committedRev int64
	)
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		now := time.Now()

		var dbRev int64
		revErr := tx.QueryRow(`SELECT diary_revision FROM config WHERE id = 1`).Scan(&dbRev)
		if revErr != nil && revErr != sql.ErrNoRows {
			return revErr
		}

		var base, prev *domain.Diary
		var existed bool
		if revErr == nil && s.lastSaved != nil && s.hasDiaryRev && dbRev == s.lastDiaryRev && dbRev > 0 {
			base = s.lastSaved.Clone()
			prev = s.lastSaved
			existed = true
		} else {
			loaded, beforeNorm, loadedRev, found, loadErr := loadDiaryTx(tx, now)
			if loadErr != nil {
				return loadErr
			}
			if !found {
				base = s.newCleanDiary(now)
				prev = &domain.Diary{}
				dbRev = 0
				existed = false
			} else {
				base = loaded
				prev = beforeNorm
				dbRev = loadedRev
				existed = true
			}
		}

		var undoSnap *domain.Diary
		var undoBlob []byte
		if origin != "" && existed {
			undoSnap = base.Clone()
			if preCompressedBlob != nil && dbRev == preCompressedRev {
				undoBlob = preCompressedBlob
			}
		}

		label, err := fn(base)
		if err != nil {
			return err
		}

		base.SchemaVersion = domain.CurrentSchemaVersion
		base.UpdatedAt = time.Now()
		base.EnsureSyncUIDs()
		newRev := dbRev + 1
		if newRev < 1 {
			newRev = 1
		}

		if undoSnap != nil {
			// Store rollback delta (before - after) so undo history previews what reverting will change.
			diff := domain.DiffDiaries(base, undoSnap)
			if !diff.IsEmpty() {
				if undoBlob == nil {
					if undoBlob, err = CompressDiaryGzip(undoSnap); err != nil {
						return err
					}
				}
				if err := pushUndoBlobTx(tx, origin, strings.TrimSpace(label), diff, undoBlob, now); err != nil {
					return err
				}
			}
		}

		if err := saveConfigTx(tx, base, newRev); err != nil {
			return err
		}
		if err := syncAllTablesTx(tx, prev, base); err != nil {
			return err
		}
		result = base
		committedRev = newRev
		return nil
	})
	if err != nil {
		return nil, classifySQLiteErr(err)
	}

	s.lastSaved = result.Clone()
	s.lastDiaryRev = committedRev
	s.hasDiaryRev = true
	return result.Clone(), nil
}

// ── UndoStore implementation (persistent undo_log with diff_json in SQLite v18) ──

func pushUndoBlobTx(tx *connTx, origin, label string, diff domain.DiaryDiff, blob []byte, createdAt time.Time) error {
	if len(blob) == 0 {
		return nil
	}
	if strings.TrimSpace(origin) == "" {
		origin = domain.OriginTUI
	}
	if createdAt.IsZero() {
		createdAt = time.Now()
	}
	diffRaw, err := json.Marshal(diff)
	if err != nil {
		diffRaw = []byte("{}")
	}
	if _, err := tx.Exec(
		`INSERT INTO undo_log(origin, label, created_at, diff_json, state_blob) VALUES(?, ?, ?, ?, ?)`,
		origin, strings.TrimSpace(label), createdAt.Format(time.RFC3339Nano), string(diffRaw), blob,
	); err != nil {
		return err
	}
	_, err = tx.Exec(`
		DELETE FROM undo_log WHERE id NOT IN (
			SELECT id FROM undo_log ORDER BY id DESC LIMIT ?
		)
	`, maxUndoLogEntries)
	return err
}

func (s *SQLiteStore) PushUndo(origin, label string, diff domain.DiaryDiff, snapshot *domain.Diary, createdAt time.Time) error {
	if snapshot == nil {
		return nil
	}
	// Compress outside s.mu and outside BEGIN IMMEDIATE.
	blob, err := CompressDiaryGzip(snapshot)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return fmt.Errorf("cannot write undo_log to read-only SQLite store")
	}
	err = s.withImmediateTxLocked(func(tx *connTx) error {
		return pushUndoBlobTx(tx, origin, label, diff, blob, createdAt)
	})
	return classifySQLiteErr(err)
}

func (s *SQLiteStore) UndoCount() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var cnt int
	err := s.execWithBusyRetry(func() error {
		return s.db.QueryRow(`SELECT COUNT(*) FROM undo_log`).Scan(&cnt)
	})
	if err != nil {
		return 0, classifySQLiteErr(err)
	}
	return cnt, nil
}

func (s *SQLiteStore) ListUndoMeta(limit int) ([]domain.UndoMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit <= 0 {
		limit = maxUndoLogEntries
	}

	var out []domain.UndoMeta
	err := s.withReadTxLocked(func(tx *connTx) error {
		rows, qErr := tx.Query(`SELECT id, origin, label, created_at, diff_json FROM undo_log ORDER BY id DESC LIMIT ?`, limit)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()

		out = nil
		for rows.Next() {
			var m domain.UndoMeta
			var tsStr, diffStr string
			if err := rows.Scan(&m.ID, &m.Origin, &m.Label, &tsStr, &diffStr); err != nil {
				return err
			}
			if t, err := parseStoredTime(tsStr); err == nil {
				m.CreatedAt = t
			}
			if strings.TrimSpace(diffStr) != "" {
				_ = json.Unmarshal([]byte(diffStr), &m.Diff)
			}
			out = append(out, m)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, classifySQLiteErr(err)
	}
	return out, nil
}

func (s *SQLiteStore) ListUndoLog(limit int) ([]domain.UndoRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit <= 0 {
		limit = maxUndoLogEntries
	}

	var out []domain.UndoRecord
	err := s.withReadTxLocked(func(tx *connTx) error {
		rows, qErr := tx.Query(`SELECT id, origin, label, created_at, diff_json, state_blob FROM undo_log ORDER BY id DESC LIMIT ?`, limit)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()

		out = nil
		for rows.Next() {
			var rec domain.UndoRecord
			var tsStr, diffStr string
			var blob []byte
			if err := rows.Scan(&rec.ID, &rec.Origin, &rec.Label, &tsStr, &diffStr, &blob); err != nil {
				return err
			}
			if t, err := parseStoredTime(tsStr); err == nil {
				rec.CreatedAt = t
			}
			if strings.TrimSpace(diffStr) != "" {
				_ = json.Unmarshal([]byte(diffStr), &rec.Diff)
			}
			snap, err := DecompressDiaryGzip(blob)
			if err != nil {
				continue
			}
			rec.Snapshot = snap
			out = append(out, rec)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, classifySQLiteErr(err)
	}
	return out, nil
}

// RestoreUndo atomically restores the target (or latest) undo_log snapshot and trims
// all entries with id >= target.ID inside ONE BEGIN IMMEDIATE transaction.
func (s *SQLiteStore) RestoreUndo(opts RestoreUndoOptions) (RestoreUndoResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.readOnly {
		return RestoreUndoResult{}, fmt.Errorf("cannot restore undo_log on read-only SQLite store")
	}

	var (
		res          RestoreUndoResult
		committedRev int64
	)
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		now := time.Now()

		var (
			meta    domain.UndoMeta
			tsStr   string
			diffStr string
			blob    []byte
			rowErr  error
		)
		if opts.TargetID <= 0 {
			rowErr = tx.QueryRow(
				`SELECT id, origin, label, created_at, diff_json, state_blob FROM undo_log ORDER BY id DESC LIMIT 1`,
			).Scan(&meta.ID, &meta.Origin, &meta.Label, &tsStr, &diffStr, &blob)
			if errors.Is(rowErr, sql.ErrNoRows) {
				return ErrUndoEmpty
			}
		} else {
			rowErr = tx.QueryRow(
				`SELECT id, origin, label, created_at, diff_json, state_blob FROM undo_log WHERE id = ?`,
				opts.TargetID,
			).Scan(&meta.ID, &meta.Origin, &meta.Label, &tsStr, &diffStr, &blob)
			if errors.Is(rowErr, sql.ErrNoRows) {
				return ErrUndoNotFound
			}
		}
		if rowErr != nil {
			return rowErr
		}
		if t, err := parseStoredTime(tsStr); err == nil {
			meta.CreatedAt = t
		}
		if strings.TrimSpace(diffStr) != "" {
			_ = json.Unmarshal([]byte(diffStr), &meta.Diff)
		}
		res.Meta = meta

		if opts.ExpectedOrigin != "" && meta.Origin != "" && meta.Origin != opts.ExpectedOrigin {
			return ErrExternalUndo
		}

		snap, err := DecompressDiaryGzip(blob)
		if err != nil {
			return err
		}

		var dbRev int64
		revErr := tx.QueryRow(`SELECT diary_revision FROM config WHERE id = 1`).Scan(&dbRev)
		if revErr != nil && !errors.Is(revErr, sql.ErrNoRows) {
			return revErr
		}

		var prev *domain.Diary
		if revErr == nil && s.lastSaved != nil && s.hasDiaryRev && dbRev == s.lastDiaryRev && dbRev > 0 {
			prev = s.lastSaved.Clone()
		} else {
			loaded, beforeNorm, loadedRev, found, loadErr := loadDiaryTx(tx, now)
			if loadErr != nil {
				return loadErr
			}
			if !found {
				prev = &domain.Diary{}
				dbRev = 0
			} else {
				_ = loaded
				prev = beforeNorm
				dbRev = loadedRev
			}
		}
		res.Previous = prev.Clone()

		if opts.PreserveTimer {
			if opts.TimerOverride != nil {
				tsCopy := *opts.TimerOverride
				snap.ActiveTimer = &tsCopy
			} else {
				snap.ActiveTimer = nil
			}
		}

		snap.SchemaVersion = domain.CurrentSchemaVersion
		snap.UpdatedAt = now
		snap.EnsureSyncUIDs()
		newRev := dbRev + 1
		if newRev < 1 {
			newRev = 1
		}

		if err := saveConfigTx(tx, snap, newRev); err != nil {
			return err
		}
		if err := syncAllTablesTx(tx, prev, snap); err != nil {
			return err
		}

		delRes, err := tx.Exec(`DELETE FROM undo_log WHERE id >= ?`, meta.ID)
		if err != nil {
			return err
		}
		if affected, err := delRes.RowsAffected(); err == nil {
			res.Popped = int(affected)
		}

		res.Restored = snap
		committedRev = newRev
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrExternalUndo) || errors.Is(err, ErrUndoEmpty) || errors.Is(err, ErrUndoNotFound) {
			return res, err
		}
		return RestoreUndoResult{}, classifySQLiteErr(err)
	}

	s.lastSaved = res.Restored.Clone()
	s.lastDiaryRev = committedRev
	s.hasDiaryRev = true
	res.Restored = res.Restored.Clone()
	return res, nil
}

func (s *SQLiteStore) ClearUndoLog() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return fmt.Errorf("cannot clear undo_log from read-only SQLite store")
	}
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		_, execErr := tx.Exec(`DELETE FROM undo_log`)
		return execErr
	})
	return classifySQLiteErr(err)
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
