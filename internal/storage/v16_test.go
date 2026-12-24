package storage

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

func TestSchemaV16SyncSkewAndLiveICS(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "v16.db")
	st, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()

	// Verify FSRS-6 fields, reading_items, and pinned_timeboxes round-trip through SQLite v16.
	if _, err := st.UpdateWithMeta(domain.OriginTUI, "seed v16", func(d *domain.Diary) error {
		d.Settings.ReviewAlgorithm = domain.ReviewAlgoFSRS6
		d.Settings.FSRSDesiredRetention = 0.92
		id := d.AddReviewCard(domain.ReviewCardInput{Subject: "Math", Prompt: "x^2'", Answer: "2x"}, now)
		d.ReviewCardGrade(id, 3, now)
		d.AddReadingItem(domain.ReadingItemInput{Subject: "CS", Title: "CLRS", TotalUnits: 100, DueDate: "2027-01-10"}, now)
		d.AddPinnedTimebox(domain.PinnedTimeboxInput{Date: "2026-12-24", StartMin: 600, DurationMin: 45, Kind: domain.TimeboxKindHW, Subject: "CS", Title: "Read ch 1"}, now)
		d.AddGrade(domain.GradeInput{Subject: "CS", Value100: 500, Weight: 1, Period: 1, Comment: "SECRET_GRADE"}, now)
		d.AddRemark(domain.RemarkInput{Subject: "CS", Period: 1, Text: "SECRET_REMARK"}, now)
		return nil
	}); err != nil {
		t.Fatalf("seed v16: %v", err)
	}

	reloaded, err := st.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(reloaded.ReviewCards) != 1 || reloaded.ReviewCards[0].Scheduler != domain.ReviewAlgoFSRS6 || reloaded.ReviewCards[0].Stability <= 0 {
		t.Fatalf("FSRS-6 fields did not round-trip: %+v", reloaded.ReviewCards)
	}
	if len(reloaded.ReadingItems) != 1 || reloaded.ReadingItems[0].Title != "CLRS" {
		t.Fatalf("ReadingItems did not round-trip: %+v", reloaded.ReadingItems)
	}
	if len(reloaded.PinnedTimeboxes) != 1 || reloaded.PinnedTimeboxes[0].StartMin != 600 {
		t.Fatalf("PinnedTimeboxes did not round-trip: %+v", reloaded.PinnedTimeboxes)
	}

	// BuildLiveICSBytes MUST include pinned timebox & optional reading, and NEVER include grades/remarks.
	ics := string(BuildLiveICSBytes(reloaded, true, now, i18n.Get("en")))
	if !strings.Contains(ics, "BEGIN:VCALENDAR") || !strings.Contains(ics, "Read ch 1") || !strings.Contains(ics, "CLRS") {
		t.Fatalf("expected pinned timebox and reading in live ICS:\n%s", ics)
	}
	if strings.Contains(ics, "SECRET_GRADE") || strings.Contains(ics, "SECRET_REMARK") {
		t.Fatalf("live ICS leaked grades or remarks!\n%s", ics)
	}

	// sync_enc.go must refuse overwriting a newer-schema packet.
	syncDir := filepath.Join(dir, "sync")
	_ = os.MkdirAll(syncDir, 0o700)
	futureDiary := reloaded.Clone()
	futureDiary.SchemaVersion = domain.CurrentSchemaVersion + 1
	plain, _ := json.Marshal(futureDiary)
	sealed, _ := EncryptBytes(plain, "pw")
	_ = os.WriteFile(filepath.Join(syncDir, SyncPacketFileName), sealed, 0o600)

	if _, err := SyncEncryptedDir(st, syncDir, "pw", false, now); err == nil || !strings.Contains(err.Error(), "newer schema") {
		t.Fatalf("expected newer-schema refusal error, got %v", err)
	}
}
