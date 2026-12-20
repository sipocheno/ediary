package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"ediary/internal/domain"
)

// JSONStore persists diary data in a human-readable, atomically written JSON file.
type JSONStore struct {
	path        string
	defaultLang string
	readOnly    bool
}

func NewJSONStore(path, defaultLang string) *JSONStore {
	return &JSONStore{path: ExpandUserPath(path), defaultLang: defaultLang}
}

func NewReadOnlyJSONStore(path string) *JSONStore {
	return &JSONStore{path: ExpandUserPath(path), readOnly: true}
}

func (s *JSONStore) Path() string { return s.path }
func (s *JSONStore) Kind() string { return "JSON" }
func (s *JSONStore) Close() error { return nil }

// DataVersion derives a lightweight change token from file mtime and size.
func (s *JSONStore) DataVersion() (int64, error) {
	info, err := os.Stat(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	return info.ModTime().UnixNano() ^ (info.Size() << 20), nil
}

// Reload re-reads the JSON file from disk and returns the current diary and version token.
func (s *JSONStore) Reload() (*domain.Diary, int64, error) {
	ver, err := s.DataVersion()
	if err != nil {
		return nil, 0, err
	}
	d, err := s.Load()
	if err != nil {
		return nil, 0, err
	}
	return d, ver, nil
}

func (s *JSONStore) Load() (*domain.Diary, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			if s.readOnly {
				return nil, fmt.Errorf("%w: %s", ErrNotFound, s.path)
			}
			d := domain.NewDemoDiary(s.defaultLang, time.Now())
			if saveErr := s.Save(d); saveErr != nil {
				return nil, saveErr
			}
			return d, nil
		}
		return nil, err
	}
	return decodeDiaryJSON(raw)
}

func (s *JSONStore) Save(d *domain.Diary) error {
	if s.readOnly {
		return fmt.Errorf("cannot save to read-only JSON store")
	}
	d.SchemaVersion = domain.CurrentSchemaVersion
	d.UpdatedAt = time.Now()
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.path, data, privateFilePerm)
}

func (s *JSONStore) Backup() (string, error) {
	if s.readOnly {
		return "", fmt.Errorf("cannot back up a read-only JSON store")
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return "", err
	}
	dir, target, prefix, ext, err := makeBackupPath(s.path)
	if err != nil {
		return "", err
	}
	if err := writeFileAtomic(target, raw, privateFilePerm); err != nil {
		return "", err
	}
	pruneBackups(dir, prefix, ext, MaxBackups)
	return target, nil
}

// ImportJSON reads either a raw Diary JSON file or an ExportPayload JSON wrapper.
func ImportJSON(filename string) (*domain.Diary, error) {
	filename = ExpandUserPath(filename)
	if filename == "" {
		return nil, fmt.Errorf("JSON file path is required")
	}
	raw, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	return decodeDiaryJSON(raw)
}

func hasDiaryObjectKeys(obj map[string]json.RawMessage) bool {
	for _, key := range []string{
		"owner", "settings", "years", "grades", "remarks", "attendance",
		"homeworks", "schedule", "bell_schedule", "exams", "subject_notes",
		"study_sessions", "period_snapshots",
	} {
		if _, ok := obj[key]; ok {
			return true
		}
	}
	return false
}

func decodeDiaryJSON(raw []byte) (*domain.Diary, error) {
	raw = bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(raw) == 0 {
		return nil, fmt.Errorf("%w: JSON file is empty", ErrDatabaseCorrupted)
	}

	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, fmt.Errorf("%w: invalid JSON: %v", ErrDatabaseCorrupted, err)
	}
	if len(probe) == 0 {
		return nil, fmt.Errorf("%w: JSON document is empty", ErrDatabaseCorrupted)
	}

	payload := raw
	if nested, ok := probe["diary"]; ok {
		trimmed := bytes.TrimSpace(nested)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			return nil, fmt.Errorf("%w: nested diary payload is null", ErrDatabaseCorrupted)
		}
		var innerProbe map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &innerProbe); err != nil || !hasDiaryObjectKeys(innerProbe) {
			return nil, fmt.Errorf("%w: nested diary payload is invalid", ErrDatabaseCorrupted)
		}
		payload = trimmed
	} else if !hasDiaryObjectKeys(probe) {
		return nil, fmt.Errorf("%w: JSON file does not look like an ediary document", ErrDatabaseCorrupted)
	}

	var d domain.Diary
	if err := json.Unmarshal(payload, &d); err != nil {
		return nil, fmt.Errorf("%w: decode diary JSON: %v", ErrDatabaseCorrupted, err)
	}
	d.Normalize(time.Now())
	return &d, nil
}
