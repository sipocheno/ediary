package storage

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"
	"sync"
	"time"

	"ediary/internal/domain"
)

// JSONStore persists diary data in a human-readable, atomically written JSON file.
type JSONStore struct {
	mu          sync.Mutex
	path        string
	defaultLang string
	readOnly    bool
}

var _ Store = (*JSONStore)(nil)

func NewJSONStore(path, defaultLang string) *JSONStore {
	return &JSONStore{path: ExpandUserPath(path), defaultLang: defaultLang}
}

func NewReadOnlyJSONStore(path string) *JSONStore {
	return &JSONStore{path: ExpandUserPath(path), readOnly: true}
}

func (s *JSONStore) Path() string { return s.path }
func (s *JSONStore) Kind() string { return "JSON" }
func (s *JSONStore) Close() error { return nil }

func (s *JSONStore) diaryRevisionLocked() (int64, error) {
	info, err := os.Stat(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	return info.ModTime().UnixNano() ^ (info.Size() << 20), nil
}

// DiaryRevision derives a lightweight change token from file mtime and size.
func (s *JSONStore) DiaryRevision() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.diaryRevisionLocked()
}

// Reload re-reads the JSON file from disk and returns the current diary and revision token.
func (s *JSONStore) Reload() (*domain.Diary, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.loadLocked()
	if err != nil {
		return nil, 0, err
	}
	ver, err := s.diaryRevisionLocked()
	if err != nil {
		return nil, 0, err
	}
	return d, ver, nil
}

func (s *JSONStore) Load() (*domain.Diary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

func (s *JSONStore) newCleanDiary(now time.Time) *domain.Diary {
	cfg := domain.DefaultSettings(now)
	cfg.Language = s.defaultLang
	cfg.Normalize(now)
	yc := domain.DefaultYearConfig(cfg.OperationalYear)
	return domain.NewEmptyDiary("", cfg, yc, now)
}

func (s *JSONStore) loadLocked() (*domain.Diary, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			if s.readOnly {
				return nil, fmt.Errorf("%w: %s", ErrNotFound, s.path)
			}
			// Bug #1 fix: always initialize a clean diary on missing file (never pollute with demo records).
			d := s.newCleanDiary(time.Now())
			if saveErr := s.saveLocked(d); saveErr != nil {
				return nil, saveErr
			}
			return d, nil
		}
		return nil, err
	}
	return decodeDiaryJSON(raw)
}

func (s *JSONStore) Save(d *domain.Diary) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(d)
}

func (s *JSONStore) saveLocked(d *domain.Diary) error {
	if s.readOnly {
		return fmt.Errorf("cannot save to read-only JSON store")
	}
	d.SchemaVersion = domain.CurrentSchemaVersion
	d.UpdatedAt = time.Now()
	data, err := json.Marshal(d, jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	return writeFileAtomic(s.path, data, privateFilePerm)
}

// Update performs an atomic in-process read-modify-write against the JSON file.
func (s *JSONStore) Update(fn func(*domain.Diary) error) (*domain.Diary, error) {
	return s.UpdateWithMeta("", "", fn)
}

// UpdateWithMeta performs an atomic read-modify-write against the JSON file.
func (s *JSONStore) UpdateWithMeta(_, _ string, fn func(*domain.Diary) error) (*domain.Diary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return nil, fmt.Errorf("cannot update read-only JSON store")
	}
	d, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	if err := fn(d); err != nil {
		return nil, err
	}
	if err := s.saveLocked(d); err != nil {
		return nil, err
	}
	return d.Clone(), nil
}

// UpdateLabeled performs an atomic in-process read-modify-write against the JSON file.
func (s *JSONStore) UpdateLabeled(_ string, fn func(*domain.Diary) (string, error)) (*domain.Diary, error) {
	return s.Update(func(d *domain.Diary) error {
		_, err := fn(d)
		return err
	})
}

func (s *JSONStore) Backup() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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

func hasDiaryObjectKeys(obj map[string]jsontext.Value) bool {
	for _, key := range []string{
		"owner", "settings", "years", "subjects", "period_ranges", "holidays",
		"grades", "remarks", "attendance", "homeworks", "schedule",
		"schedule_overrides", "bell_schedule", "exams", "exam_prep_tracks",
		"review_cards", "study_sessions", "period_snapshots", "weekly_reviews", "tombstones",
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

	var probe map[string]jsontext.Value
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
		var innerProbe map[string]jsontext.Value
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
