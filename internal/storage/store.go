package storage

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ediary/internal/domain"
)

const (
	DefaultDBFile   = "diary.db"
	DefaultJSONFile = "diary_data.json"
	BackupDirName   = ".ediary_backups"
	MaxBackups      = 5
)

// BackupInfo describes a single snapshot file inside .ediary_backups/.
type BackupInfo struct {
	Name    string
	Path    string
	Size    int64
	ModTime time.Time
}

// Store defines the persistence contract implemented by SQLiteStore and JSONStore.
type Store interface {
	Load() (*domain.Diary, error)
	Save(*domain.Diary) error
	Backup() (string, error)
	Path() string
	Kind() string
	Close() error
}

// ExpandUserPath expands a leading "~", "~/", or "~\" into the current user's home directory.
func ExpandUserPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || path[0] != '~' {
		return path
	}
	if len(path) > 1 && path[1] != '/' && path[1] != '\\' {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if len(path) == 1 {
		return home
	}
	return filepath.Join(home, path[2:])
}

// Open selects SQLite or JSON storage based on file extension.
// When opening the default SQLite path for the first time, it automatically migrates
// an existing diary_data.json file in the same directory if present.
func Open(path, defaultLang string) (Store, error) {
	path = ExpandUserPath(path)
	if path == "" {
		path = DefaultDBFile
	}

	if strings.EqualFold(filepath.Ext(path), ".json") {
		return NewJSONStore(path, defaultLang), nil
	}

	_, dbErr := os.Stat(path)
	dbMissing := os.IsNotExist(dbErr)

	store, err := OpenSQLite(path, defaultLang)
	if err != nil {
		return nil, err
	}

	if dbMissing && filepath.Base(path) == DefaultDBFile {
		legacyJSON := filepath.Join(filepath.Dir(path), DefaultJSONFile)
		if info, err := os.Stat(legacyJSON); err == nil && !info.IsDir() {
			migrated, err := ImportJSON(legacyJSON)
			if err != nil {
				_ = store.Close()
				return nil, fmt.Errorf("migrate legacy %s: %w", legacyJSON, err)
			}
			if err := store.Save(migrated); err != nil {
				_ = store.Close()
				return nil, fmt.Errorf("save migrated legacy JSON to SQLite: %w", err)
			}
		}
	}

	return store, nil
}

func backupDirFor(storePath string) string {
	return filepath.Join(filepath.Dir(storePath), BackupDirName)
}

func makeBackupPath(storePath string) (dir, target, prefix, ext string, err error) {
	dir = backupDirFor(storePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", "", "", "", err
	}

	base := filepath.Base(storePath)
	ext = filepath.Ext(base)
	prefix = strings.TrimSuffix(base, ext) + "_"
	stamp := time.Now().Format("2006-01-02_15-04-05")

	target = filepath.Join(dir, fmt.Sprintf("%s%s%s", prefix, stamp, ext))
	for i := 1; ; i++ {
		if _, statErr := os.Stat(target); os.IsNotExist(statErr) {
			break
		}
		target = filepath.Join(dir, fmt.Sprintf("%s%s_%d%s", prefix, stamp, i, ext))
	}
	return dir, target, prefix, ext, nil
}

func pruneBackups(dir, prefix, ext string, keep int) {
	if keep <= 0 {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		path    string
		modTime time.Time
	}
	matched := make([]item, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ext) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		matched = append(matched, item{
			path:    filepath.Join(dir, name),
			modTime: info.ModTime(),
		})
	}
	if len(matched) <= keep {
		return
	}
	slices.SortFunc(matched, func(a, b item) int {
		if !a.modTime.Equal(b.modTime) {
			if a.modTime.After(b.modTime) {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.path, a.path)
	})
	for _, old := range matched[keep:] {
		_ = os.Remove(old.path)
	}
}

// ListBackups returns all .db/.sqlite/.json backup snapshots in .ediary_backups/, newest first.
func ListBackups(storePath string) ([]BackupInfo, error) {
	dir := backupDirFor(ExpandUserPath(storePath))
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	out := make([]BackupInfo, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".db" && ext != ".sqlite" && ext != ".sqlite3" && ext != ".json" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, BackupInfo{
			Name:    e.Name(),
			Path:    filepath.Join(dir, e.Name()),
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}

	slices.SortFunc(out, func(a, b BackupInfo) int {
		if !a.ModTime.Equal(b.ModTime) {
			if a.ModTime.After(b.ModTime) {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.Name, a.Name)
	})
	return out, nil
}

// LoadBackup reads a diary snapshot from either a .json or SQLite backup file.
func LoadBackup(backupPath string) (*domain.Diary, error) {
	backupPath = ExpandUserPath(backupPath)
	if backupPath == "" {
		return nil, fmt.Errorf("backup path is required")
	}
	if _, err := os.Stat(backupPath); err != nil {
		return nil, err
	}

	if strings.EqualFold(filepath.Ext(backupPath), ".json") {
		return ImportJSON(backupPath)
	}

	store, err := OpenSQLite(backupPath, "en")
	if err != nil {
		return nil, err
	}
	defer store.Close()

	return store.Load()
}

// writeFileAtomic writes data to a temporary file in the same directory, syncs, and renames atomically.
func writeFileAtomic(filename string, data []byte) error {
	filename = ExpandUserPath(filename)
	dir := filepath.Dir(filename)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}

	tmp, err := os.CreateTemp(dir, ".ediary-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	if err := os.Chmod(tmpName, 0644); err != nil {
		return err
	}
	if err := os.Rename(tmpName, filename); err != nil {
		return err
	}
	cleanup = false
	return nil
}
