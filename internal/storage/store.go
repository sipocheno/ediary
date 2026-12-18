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
	sort.Strings(matched) // Timestamp suffix sorts chronologically.
	for _, old := range matched[:len(matched)-keep] {
		_ = os.Remove(filepath.Join(dir, old))
	}
}
