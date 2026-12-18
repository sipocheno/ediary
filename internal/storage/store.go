package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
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

// BackupInfo describes a single snapshot file stored in the backup directory.
type BackupInfo struct {
	Name    string
	Path    string
	Size    int64
	ModTime time.Time
}

// Store defines a unified persistence interface backed by SQLite or JSON.
type Store interface {
	Load() (*domain.Diary, error)
	Save(d *domain.Diary) error
	Backup() (string, error)
	Close() error
	Path() string
	Kind() string
}

// Open selects a SQLite (.db/.sqlite/.sqlite3) or JSON store by file extension.
// When creating the default diary.db for the first time, it automatically migrates
// an existing diary_data.json if found in the same directory.
func Open(path, defaultLang string) (Store, error) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(path)))
	switch ext {
	case ".db", ".sqlite", ".sqlite3":
		_, statErr := os.Stat(path)
		isNewDB := os.IsNotExist(statErr)

		s, err := OpenSQLite(path, defaultLang)
		if err != nil {
			return nil, err
		}

		if isNewDB && path == DefaultDBFile {
			if _, jsonErr := os.Stat(DefaultJSONFile); jsonErr == nil {
				if legacy, impErr := ImportJSON(DefaultJSONFile); impErr == nil {
					if saveErr := s.Save(legacy); saveErr != nil {
						_ = s.Close()
						return nil, fmt.Errorf("migrate from %s: %w", DefaultJSONFile, saveErr)
					}
				}
			}
		}
		return s, nil

	case ".json", "":
		if ext == "" {
			path += ".json"
		}
		return NewJSONStore(path, defaultLang), nil

	default:
		return nil, fmt.Errorf("unsupported storage extension %q (use .db, .sqlite, or .json)", ext)
	}
}

// ListBackups returns all backup snapshots located alongside sourcePath, newest first.
func ListBackups(sourcePath string) ([]BackupInfo, error) {
	if sourcePath == ":memory:" {
		return nil, nil
	}
	baseDir := filepath.Dir(sourcePath)
	if baseDir == "" {
		baseDir = "."
	}
	dir := filepath.Join(baseDir, BackupDirName)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	backups := make([]BackupInfo, 0, len(entries))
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
		backups = append(backups, BackupInfo{
			Name:    e.Name(),
			Path:    filepath.Join(dir, e.Name()),
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}

	sort.Slice(backups, func(i, j int) bool {
		if !backups[i].ModTime.Equal(backups[j].ModTime) {
			return backups[i].ModTime.After(backups[j].ModTime)
		}
		return backups[i].Name > backups[j].Name
	})
	return backups, nil
}

// LoadBackup reads a standalone SQLite or JSON backup snapshot without modifying the active store.
func LoadBackup(backupPath string) (*domain.Diary, error) {
	backupPath = strings.TrimSpace(backupPath)
	if backupPath == "" {
		return nil, fmt.Errorf("backup file path is required")
	}
	if _, err := os.Stat(backupPath); err != nil {
		return nil, err
	}

	ext := strings.ToLower(filepath.Ext(backupPath))
	switch ext {
	case ".json":
		return ImportJSON(backupPath)
	case ".db", ".sqlite", ".sqlite3":
		tmpStore, err := OpenSQLite(backupPath, "en")
		if err != nil {
			return nil, err
		}
		defer tmpStore.Close()
		return tmpStore.Load()
	default:
		return nil, fmt.Errorf("unsupported backup format %q", ext)
	}
}

func makeBackupPath(sourcePath string) (dir, target, prefix, ext string, err error) {
	baseDir := filepath.Dir(sourcePath)
	if baseDir == "" {
		baseDir = "."
	}
	dir = filepath.Join(baseDir, BackupDirName)
	if err = os.MkdirAll(dir, 0755); err != nil {
		return "", "", "", "", err
	}

	ext = filepath.Ext(sourcePath)
	base := strings.TrimSuffix(filepath.Base(sourcePath), ext)
	prefix = base + "_"
	ts := time.Now().Format("2006-01-02_15-04-05")
	target = filepath.Join(dir, fmt.Sprintf("%s%s%s", prefix, ts, ext))

	// Avoid colliding if Backup() is triggered multiple times within the same second.
	for n := 1; ; n++ {
		if _, statErr := os.Stat(target); os.IsNotExist(statErr) {
			break
		}
		target = filepath.Join(dir, fmt.Sprintf("%s%s_%d%s", prefix, ts, n, ext))
	}
	return dir, target, prefix, ext, nil
}

func pruneBackups(dir, prefix, ext string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	matched := make([]string, 0)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ext) {
			matched = append(matched, name)
		}
	}
	if len(matched) <= keep {
		return
	}
	sort.Strings(matched)
	for _, old := range matched[:len(matched)-keep] {
		_ = os.Remove(filepath.Join(dir, old))
	}
}
