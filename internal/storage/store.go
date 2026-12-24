package storage

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ediary/internal/domain"
)

const (
	DefaultDBFile      = "diary.db"
	BackupDirName      = ".ediary_backups"
	MaxBackups         = 5
	EncryptedBackupExt = ".ediary.enc"

	privateFilePerm = 0o600
	exportFilePerm  = 0o644
)

var (
	// ErrDatabaseCorrupted is returned when SQLite fails integrity checks or a storage/JSON file is malformed.
	ErrDatabaseCorrupted = errors.New("database corrupted")
	// ErrUnsupportedSchema is returned when an existing SQLite DB has an incompatible PRAGMA user_version.
	ErrUnsupportedSchema = errors.New("unsupported database schema version")
	// ErrNotFound is returned by read-only operations when the storage file does not exist.
	ErrNotFound = errors.New("diary file not found")
	// ErrUninitializedDB is returned when opening an existing SQLite file in read-only mode that has no diary data.
	ErrUninitializedDB = errors.New("database is empty or uninitialized")
	// ErrEncryptedBackup is returned when attempting to open an encrypted backup without a passphrase.
	ErrEncryptedBackup = errors.New("backup is encrypted (passphrase required)")
	// ErrInvalidPassphrase is returned when AES-256-GCM decryption fails due to a wrong password or corrupted ciphertext.
	ErrInvalidPassphrase = errors.New("invalid passphrase or corrupted encrypted backup")
	// ErrUndoEmpty is returned by RestoreUndo when undo_log has no entries.
	ErrUndoEmpty = errors.New("undo log is empty")
	// ErrUndoNotFound is returned by RestoreUndo when the requested undo entry ID does not exist.
	ErrUndoNotFound = errors.New("undo entry not found")
	// ErrExternalUndo is returned by RestoreUndo when ExpectedOrigin does not match the top undo entry's origin.
	ErrExternalUndo = errors.New("latest undo entry came from another interface")
)

// Store defines the persistence and cross-process synchronization contract
// implemented by SQLiteStore and JSONStore.
type Store interface {
	Load() (*domain.Diary, error)
	Save(*domain.Diary) error
	Update(fn func(*domain.Diary) error) (*domain.Diary, error)
	UpdateWithMeta(origin, label string, fn func(*domain.Diary) error) (*domain.Diary, error)
	UpdateLabeled(origin string, fn func(*domain.Diary) (string, error)) (*domain.Diary, error)
	DiaryRevision() (int64, error)
	Reload() (*domain.Diary, int64, error)
	Backup() (string, error)
	Path() string
	Kind() string
	Close() error
}

// RestoreUndoOptions configures an atomic rollback inside UndoStore.RestoreUndo.
type RestoreUndoOptions struct {
	TargetID       int64              // 0 = latest (top) entry
	ExpectedOrigin string             // optional; rejects rollback with ErrExternalUndo if top origin differs
	PreserveTimer  bool               // when true, replaces restored ActiveTimer with TimerOverride
	TimerOverride  *domain.TimerState // timer state to keep when PreserveTimer is true
}

// RestoreUndoResult describes the outcome of an atomic UndoStore.RestoreUndo transaction.
type RestoreUndoResult struct {
	Meta     domain.UndoMeta
	Restored *domain.Diary
	Previous *domain.Diary
	Popped   int
}

// UndoStore manages the persistent cross-process undo_log table in SQLite v13.
type UndoStore interface {
	UndoCount() (int, error)
	ListUndoMeta(limit int) ([]domain.UndoMeta, error)
	ListUndoLog(limit int) ([]domain.UndoRecord, error)
	PushUndo(origin, label string, diff domain.DiaryDiff, snapshot *domain.Diary, createdAt time.Time) error
	RestoreUndo(opts RestoreUndoOptions) (RestoreUndoResult, error)
	ClearUndoLog() error
}

// BotUser stores one paired Telegram user authorized to interact with the local bot.
type BotUser struct {
	UserID    int64     `json:"user_id"`
	ChatID    int64     `json:"chat_id"`
	Username  string    `json:"username"`
	FirstName string    `json:"first_name"`
	PairedAt  time.Time `json:"paired_at"`
}

// BotStore manages Telegram bot pairing and daemon state tables inside SQLite v13
// without touching domain.Diary, diary_revision, or undo_log.
type BotStore interface {
	ListBotUsers() ([]BotUser, error)
	UpsertBotUser(u BotUser) error
	DeleteBotUser(userID int64) error
	ClearBotUsers() error
	GetBotState(key string) (string, error)
	SetBotState(key, value string) error
	DataVersion() (int64, error)
}

// BackupInfo describes a single snapshot file stored in .ediary_backups/.
type BackupInfo struct {
	Name      string
	Path      string
	ModTime   time.Time
	Size      int64
	Encrypted bool
}

// ExpandUserPath expands a leading "~", "~/", or "~\" path into the current user's home directory.
func ExpandUserPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || path == ":memory:" {
		return path
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

// FileExists reports whether a non-directory file exists at path (after expanding ~).
func FileExists(path string) bool {
	if path == "" || path == ":memory:" {
		return false
	}
	info, err := os.Stat(ExpandUserPath(path))
	return err == nil && !info.IsDir()
}

// IsJSONPath reports whether path targets a JSON storage backend.
func IsJSONPath(path string) bool {
	return strings.EqualFold(filepath.Ext(strings.TrimSpace(path)), ".json")
}

// IsEncryptedPath reports whether path targets an encrypted .ediary.enc / .enc backup file.
func IsEncryptedPath(path string) bool {
	low := strings.ToLower(strings.TrimSpace(path))
	return strings.HasSuffix(low, EncryptedBackupExt) || strings.HasSuffix(low, ".enc")
}

// Open opens either a JSONStore (when path ends with .json) or a pure-Go SQLiteStore (read-write).
func Open(path, defaultLang string) (Store, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultDBFile
	}
	if IsJSONPath(path) {
		return NewJSONStore(path, defaultLang), nil
	}
	return OpenSQLite(path, defaultLang)
}

// OpenReadOnly opens an existing JSON or SQLite storage file strictly without creating or mutating it.
func OpenReadOnly(path string) (Store, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultDBFile
	}
	expanded := ExpandUserPath(path)
	if expanded == ":memory:" {
		return nil, fmt.Errorf("%w: in-memory database cannot be opened read-only", ErrNotFound)
	}
	if !FileExists(expanded) {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, expanded)
	}
	if IsJSONPath(expanded) {
		return NewReadOnlyJSONStore(expanded), nil
	}
	return OpenSQLiteReadOnly(expanded)
}

func backupPrefixFor(storagePath string) string {
	base := filepath.Base(storagePath)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" {
		return ""
	}
	return stem + "_"
}

// matchesBackupTimestamp verifies that stem is strictly YYYY-MM-DD_HH-MM-SS with an optional _NNN suffix.
func matchesBackupTimestamp(stem string) bool {
	const tsLen = len("2006-01-02_15-04-05")
	if len(stem) != tsLen && len(stem) != tsLen+4 {
		return false
	}
	if _, err := time.Parse("2006-01-02_15-04-05", stem[:tsLen]); err != nil {
		return false
	}
	if len(stem) == tsLen {
		return true
	}
	if stem[tsLen] != '_' {
		return false
	}
	for i := tsLen + 1; i < len(stem); i++ {
		if stem[i] < '0' || stem[i] > '9' {
			return false
		}
	}
	return true
}

func splitBackupExt(name string) (stem, ext string) {
	low := strings.ToLower(name)
	if strings.HasSuffix(low, EncryptedBackupExt) {
		return name[:len(name)-len(EncryptedBackupExt)], name[len(name)-len(EncryptedBackupExt):]
	}
	ext = filepath.Ext(name)
	return strings.TrimSuffix(name, ext), ext
}

func matchesBackupFilename(name, prefix, requiredExt string) bool {
	stem, ext := splitBackupExt(name)
	lowExt := strings.ToLower(ext)
	if requiredExt != "" {
		if !strings.EqualFold(ext, requiredExt) {
			return false
		}
	} else if lowExt != ".db" && lowExt != ".sqlite" && lowExt != ".sqlite3" && lowExt != ".json" && lowExt != EncryptedBackupExt && lowExt != ".enc" {
		return false
	}
	if prefix != "" {
		if !strings.HasPrefix(stem, prefix) {
			return false
		}
		stem = strings.TrimPrefix(stem, prefix)
	}
	return matchesBackupTimestamp(stem)
}

// ListBackups returns all .db/.sqlite/.json/.ediary.enc backup snapshots belonging strictly to storagePath, newest first.
func ListBackups(storagePath string) ([]BackupInfo, error) {
	if storagePath == "" || storagePath == ":memory:" {
		return nil, nil
	}
	storagePath = ExpandUserPath(storagePath)
	backupDir := filepath.Join(filepath.Dir(storagePath), BackupDirName)
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	prefix := backupPrefixFor(storagePath)
	out := make([]BackupInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !matchesBackupFilename(name, prefix, "") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		out = append(out, BackupInfo{
			Name:      name,
			Path:      filepath.Join(backupDir, name),
			ModTime:   info.ModTime(),
			Size:      info.Size(),
			Encrypted: IsEncryptedPath(name),
		})
	}
	slices.SortFunc(out, func(a, b BackupInfo) int {
		if c := b.ModTime.Compare(a.ModTime); c != 0 {
			return c
		}
		return cmp.Compare(b.Name, a.Name)
	})
	return out, nil
}

// BackupEncrypted creates a timestamped AES-256-GCM encrypted backup (.ediary.enc) in .ediary_backups/ (or outPath if provided).
func BackupEncrypted(d *domain.Diary, storagePath, outPath, passphrase string) (string, error) {
	if d == nil {
		return "", fmt.Errorf("diary is nil")
	}
	blob, err := EncryptDiary(d, passphrase)
	if err != nil {
		return "", err
	}
	var target, dir, prefix string
	if strings.TrimSpace(outPath) != "" {
		target = ExpandUserPath(outPath)
		if !IsEncryptedPath(target) {
			target += EncryptedBackupExt
		}
	} else {
		if storagePath == "" || storagePath == ":memory:" {
			return "", fmt.Errorf("cannot determine backup directory for in-memory database")
		}
		var errPath error
		dir, target, prefix, _, errPath = makeBackupPathWithExt(storagePath, EncryptedBackupExt)
		if errPath != nil {
			return "", errPath
		}
	}
	if err := writeFileAtomic(target, blob, privateFilePerm); err != nil {
		return "", err
	}
	if dir != "" {
		pruneBackups(dir, prefix, EncryptedBackupExt, MaxBackups)
	}
	return target, nil
}

// LoadBackup reads an unencrypted .db/.sqlite or .json backup file strictly in read-only mode.
func LoadBackup(backupPath string) (*domain.Diary, error) {
	return LoadBackupWithPass(backupPath, "")
}

// LoadBackupWithPass reads a .db/.sqlite, .json, or AES-256-GCM encrypted .ediary.enc backup strictly in read-only mode.
func LoadBackupWithPass(backupPath, passphrase string) (*domain.Diary, error) {
	backupPath = ExpandUserPath(backupPath)
	if backupPath == "" {
		return nil, fmt.Errorf("backup file path is required")
	}
	info, err := os.Stat(backupPath)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%w: backup path is a directory", ErrDatabaseCorrupted)
	}
	if info.Size() == 0 {
		return nil, fmt.Errorf("%w: backup file is empty", ErrDatabaseCorrupted)
	}

	if IsEncryptedPath(backupPath) {
		raw, err := os.ReadFile(backupPath)
		if err != nil {
			return nil, err
		}
		return DecryptDiary(raw, passphrase)
	}

	if f, err := os.Open(backupPath); err == nil {
		hdr := make([]byte, len(encryptedMagic))
		n, _ := f.Read(hdr)
		_ = f.Close()
		if n == len(encryptedMagic) && IsEncryptedBlob(hdr) {
			raw, rErr := os.ReadFile(backupPath)
			if rErr != nil {
				return nil, rErr
			}
			return DecryptDiary(raw, passphrase)
		}
	}

	if IsJSONPath(backupPath) {
		return ImportJSON(backupPath)
	}
	st, err := OpenSQLiteReadOnly(backupPath)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	return st.Load()
}

// ValidateBackup verifies that a backup file can be opened and decoded cleanly without modifying it.
func ValidateBackup(backupPath string) error {
	if IsEncryptedPath(backupPath) {
		raw, err := os.ReadFile(ExpandUserPath(backupPath))
		if err != nil {
			return err
		}
		if !IsEncryptedBlob(raw) {
			return fmt.Errorf("%w: invalid encrypted backup header", ErrDatabaseCorrupted)
		}
		return nil
	}
	_, err := LoadBackup(backupPath)
	return err
}

// QuarantineCorrupted moves a corrupted storage file and any SQLite -wal, -shm, and -journal
// sidecar files to a unique <path>.corrupt.<timestamp> prefix.
func QuarantineCorrupted(path string) (string, error) {
	path = ExpandUserPath(path)
	if path == "" || path == ":memory:" {
		return "", fmt.Errorf("cannot quarantine empty or in-memory storage path")
	}
	ts := time.Now().Format("20060102_150405")
	quarantined := fmt.Sprintf("%s.corrupt.%s", path, ts)
	for i := 1; i < 1000; i++ {
		if _, err := os.Stat(quarantined); os.IsNotExist(err) {
			break
		}
		quarantined = fmt.Sprintf("%s.corrupt.%s_%03d", path, ts, i)
	}
	if _, err := os.Stat(path); err == nil {
		if err := os.Rename(path, quarantined); err != nil {
			return "", fmt.Errorf("quarantine corrupted file: %w", err)
		}
	}
	for _, sfx := range []string{"-wal", "-shm", "-journal"} {
		src := path + sfx
		if _, err := os.Stat(src); err == nil {
			if err := os.Rename(src, quarantined+sfx); err != nil {
				_ = os.Remove(src)
			}
		}
	}
	return quarantined, nil
}

// RestoreQuarantined moves a previously quarantined file and its sidecars back to origPath if recovery failed.
func RestoreQuarantined(origPath, quarantinedPath string) error {
	origPath = ExpandUserPath(origPath)
	quarantinedPath = ExpandUserPath(quarantinedPath)
	if origPath == "" || quarantinedPath == "" {
		return nil
	}
	if _, err := os.Stat(quarantinedPath); err != nil {
		return err
	}
	_ = os.Remove(origPath)
	_ = os.Remove(origPath + "-wal")
	_ = os.Remove(origPath + "-shm")
	_ = os.Remove(origPath + "-journal")
	if err := os.Rename(quarantinedPath, origPath); err != nil {
		return err
	}
	for _, sfx := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Stat(quarantinedPath + sfx); err == nil {
			_ = os.Rename(quarantinedPath+sfx, origPath+sfx)
		}
	}
	return nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	path = ExpandUserPath(path)
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".ediary-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	success = true
	return nil
}

func makeBackupPath(storagePath string) (dir, target, prefix, ext string, err error) {
	base := filepath.Base(ExpandUserPath(storagePath))
	ext = filepath.Ext(base)
	if ext == "" {
		ext = ".db"
	}
	return makeBackupPathWithExt(storagePath, ext)
}

func makeBackupPathWithExt(storagePath, ext string) (dir, target, prefix, outExt string, err error) {
	storagePath = ExpandUserPath(storagePath)
	dir = filepath.Join(filepath.Dir(storagePath), BackupDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", "", "", err
	}
	prefix = backupPrefixFor(storagePath)
	now := time.Now()
	ts := now.Format("2006-01-02_15-04-05")
	target = filepath.Join(dir, fmt.Sprintf("%s%s%s", prefix, ts, ext))
	for i := 1; i < 1000; i++ {
		if _, statErr := os.Stat(target); os.IsNotExist(statErr) {
			break
		}
		target = filepath.Join(dir, fmt.Sprintf("%s%s_%03d%s", prefix, ts, i, ext))
	}
	return dir, target, prefix, ext, nil
}

const (
	GFSKeepNewest = 5
	GFSKeepDaily  = 7
	GFSKeepWeekly = 4
)

// PruneBackupsGFS applies Grandfather-Father-Son rotation keeping the newest keepNewest snapshots,
// one snapshot per day for the last keepDaily distinct calendar days, and one snapshot per ISO week
// for the last keepWeekly distinct weeks (across both plain and encrypted backup extensions).
func PruneBackupsGFS(dir, prefix, ext string, keepNewest, keepDaily, keepWeekly int) {
	if keepNewest <= 0 && keepDaily <= 0 && keepWeekly <= 0 {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		path    string
		modTime time.Time
		name    string
	}
	var matched []item
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !matchesBackupFilename(name, prefix, ext) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		matched = append(matched, item{
			path:    filepath.Join(dir, name),
			modTime: info.ModTime(),
			name:    name,
		})
	}
	if len(matched) == 0 {
		return
	}
	slices.SortFunc(matched, func(a, b item) int {
		if c := b.modTime.Compare(a.modTime); c != 0 {
			return c
		}
		return cmp.Compare(b.name, a.name)
	})

	keep := make(map[int]bool, keepNewest+keepDaily+keepWeekly)
	for i := 0; i < len(matched) && i < keepNewest; i++ {
		keep[i] = true
	}

	seenDays := make(map[string]bool, keepDaily)
	for i, it := range matched {
		if len(seenDays) >= keepDaily {
			break
		}
		dk := it.modTime.Format("2006-01-02")
		if !seenDays[dk] {
			seenDays[dk] = true
			keep[i] = true
		}
	}

	seenWeeks := make(map[string]bool, keepWeekly)
	for i, it := range matched {
		if len(seenWeeks) >= keepWeekly {
			break
		}
		y, w := it.modTime.ISOWeek()
		wk := fmt.Sprintf("%04d-W%02d", y, w)
		if !seenWeeks[wk] {
			seenWeeks[wk] = true
			keep[i] = true
		}
	}

	for i, it := range matched {
		if !keep[i] {
			_ = os.Remove(it.path)
		}
	}
}

func pruneBackups(dir, prefix, ext string, keep int) {
	if keep <= 0 {
		return
	}
	PruneBackupsGFS(dir, prefix, ext, max(keep, GFSKeepNewest), GFSKeepDaily, GFSKeepWeekly)
}

func parseStoredTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty timestamp")
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported timestamp %q", s)
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
