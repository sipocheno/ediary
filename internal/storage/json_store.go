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
}

func NewJSONStore(path, defaultLang string) *JSONStore {
	return &JSONStore{path: ExpandUserPath(path), defaultLang: defaultLang}
}

func (s *JSONStore) Path() string { return s.path }
func (s *JSONStore) Kind() string { return "JSON" }
func (s *JSONStore) Close() error { return nil }

func (s *JSONStore) Load() (*domain.Diary, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			d := domain.NewDemoDiary(s.defaultLang)
			if saveErr := s.Save(d); saveErr != nil {
				return nil, saveErr
			}
			return d, nil
		}
		return nil, err
	}

	d, err := decodeDiaryJSON(raw)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (s *JSONStore) Save(d *domain.Diary) error {
	d.SchemaVersion = domain.CurrentSchemaVersion
	d.UpdatedAt = time.Now()
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.path, data)
}

func (s *JSONStore) Backup() (string, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return "", err
	}
	dir, target, prefix, ext, err := makeBackupPath(s.path)
	if err != nil {
		return "", err
	}
	if err := writeFileAtomic(target, raw); err != nil {
		return "", err
	}
	pruneBackups(dir, prefix, ext, MaxBackups)
	return target, nil
}

// ImportJSON reads either a raw Diary JSON file or an ExportPayload JSON wrapper and upgrades it to current schema.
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

func decodeDiaryJSON(raw []byte) (*domain.Diary, error) {
	raw = bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(raw) == 0 {
		return nil, fmt.Errorf("JSON file is empty")
	}

	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}

	// Support both ExportPayload (nested under "diary") and raw Diary documents.
	payload := raw
	if nested, ok := probe["diary"]; ok && len(nested) > 0 {
		payload = nested
	} else {
		_, hasOwner := probe["owner"]
		_, hasGrades := probe["grades"]
		_, hasSchedule := probe["schedule"]
		_, hasRemarks := probe["remarks"]
		if !hasOwner && !hasGrades && !hasSchedule && !hasRemarks {
			return nil, fmt.Errorf("JSON file does not look like an ediary document")
		}
	}

	var d domain.Diary
	if err := json.Unmarshal(payload, &d); err != nil {
		return nil, fmt.Errorf("decode diary JSON: %w", err)
	}
	d.Normalize()
	return &d, nil
}
