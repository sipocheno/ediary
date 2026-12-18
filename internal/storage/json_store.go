package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ediary/internal/domain"
)

// JSONStore persists diary data in a formatted JSON file using atomic rename writes.
type JSONStore struct {
	path        string
	defaultLang string
}

func NewJSONStore(path, defaultLang string) *JSONStore {
	return &JSONStore{path: path, defaultLang: defaultLang}
}

func (s *JSONStore) Path() string { return s.path }
func (s *JSONStore) Kind() string { return "JSON" }
func (s *JSONStore) Close() error { return nil }

func (s *JSONStore) Load() (*domain.Diary, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			d := domain.NewDemoDiary(s.defaultLang)
			if saveErr := s.Save(d); saveErr != nil {
				return d, saveErr
			}
			return d, nil
		}
		return nil, err
	}

	var d domain.Diary
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, err
	}
	d.Normalize()
	return &d, nil
}

func (s *JSONStore) Save(d *domain.Diary) error {
	d.UpdatedAt = time.Now()
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.path, data)
}

func (s *JSONStore) Backup() (string, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return "", err
	}
	dir, target, prefix, ext, err := makeBackupPath(s.path)
	if err != nil {
		return "", err
	}
	if err := writeFileAtomic(target, data); err != nil {
		return "", err
	}
	pruneBackups(dir, prefix, ext, MaxBackups)
	return target, nil
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir == "" {
		dir = "."
	}
	if dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}

	tmp, err := os.CreateTemp(dir, ".ediary-*.tmp")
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
	if err := tmp.Chmod(0644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// ImportJSON reads either a raw Diary JSON file or an ExportPayload wrapper,
// validating that the file matches the diary schema.
func ImportJSON(filename string) (*domain.Diary, error) {
	filename = strings.TrimSpace(filename)
	if filename == "" {
		return nil, fmt.Errorf("JSON file path is required")
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}

	if _, hasWrapped := raw["diary"]; hasWrapped {
		var wrapped struct {
			Diary *domain.Diary `json:"diary"`
		}
		if err := json.Unmarshal(data, &wrapped); err != nil || wrapped.Diary == nil {
			return nil, fmt.Errorf("corrupted diary block in export file")
		}
		wrapped.Diary.Normalize()
		return wrapped.Diary, nil
	}

	recognized := false
	for _, k := range []string{"grades", "homeworks", "schedule", "exams", "subject_notes", "study_sessions", "owner"} {
		if _, ok := raw[k]; ok {
			recognized = true
			break
		}
	}
	if !recognized {
		return nil, fmt.Errorf("file does not match diary schema (missing grades/homeworks/schedule fields)")
	}

	var d domain.Diary
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, err
	}
	d.Normalize()
	return &d, nil
}
