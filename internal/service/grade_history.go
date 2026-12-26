package service

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const maxGradeChanges = 500

// GradeChangeRecord represents one persisted teacher grade edit/deletion event.
type GradeChangeRecord struct {
	Subject    string `json:"subject"`
	OldVal     string `json:"old_val"`
	NewVal     string `json:"new_val,omitempty"`
	Date       string `json:"date"`
	Period     int    `json:"period,omitzero"`
	Deleted    bool   `json:"deleted,omitzero"`
	Provider   string `json:"provider,omitempty"`
	RecordedAt string `json:"recorded_at"`
}

var gradeHistoryMu sync.Mutex

func gradeHistoryPath(dbPath string) string {
	if dbPath == "" || dbPath == ":memory:" {
		return ""
	}
	return filepath.Join(filepath.Dir(dbPath), "grade_changes.json")
}

// AppendGradeChanges appends newly observed teacher grade changes next to dbPath
// without altering SQLite schema v21.
func AppendGradeChanges(dbPath, provider string, changes []GradeChangeNotification, now time.Time) error {
	if len(changes) == 0 {
		return nil
	}
	p := gradeHistoryPath(dbPath)
	if p == "" {
		return nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	gradeHistoryMu.Lock()
	defer gradeHistoryMu.Unlock()

	existing := loadGradeChangesLocked(p)
	stamp := now.UTC().Format(time.RFC3339)
	for _, c := range changes {
		existing = append(existing, GradeChangeRecord{
			Subject:    c.Subject,
			OldVal:     c.OldVal,
			NewVal:     c.NewVal,
			Date:       c.Date,
			Deleted:    c.Deleted,
			Provider:   provider,
			RecordedAt: stamp,
		})
	}
	if len(existing) > maxGradeChanges {
		existing = existing[len(existing)-maxGradeChanges:]
	}
	raw, err := json.Marshal(existing)
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// ListGradeChanges returns persisted grade changes (newest first), optionally filtered by subject.
func ListGradeChanges(dbPath, subject string) []GradeChangeRecord {
	p := gradeHistoryPath(dbPath)
	if p == "" {
		return []GradeChangeRecord{}
	}
	gradeHistoryMu.Lock()
	defer gradeHistoryMu.Unlock()
	all := loadGradeChangesLocked(p)
	sub := strings.TrimSpace(subject)
	out := make([]GradeChangeRecord, 0, len(all))
	for _, rec := range all {
		if sub != "" && !strings.EqualFold(rec.Subject, sub) {
			continue
		}
		out = append(out, rec)
	}
	slices.Reverse(out)
	return out
}

func loadGradeChangesLocked(p string) []GradeChangeRecord {
	raw, err := os.ReadFile(p)
	if err != nil || len(raw) == 0 {
		return nil
	}
	var out []GradeChangeRecord
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}
