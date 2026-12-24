package service

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"ediary/internal/domain"
	"ediary/internal/storage"
)

func TestSyncObsidianVaultBidirectional(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	vault := filepath.Join(dir, "vault")
	_ = os.MkdirAll(vault, 0o755)
	st, err := storage.OpenSQLite(filepath.Join(dir, "diary.db"), "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()

	var hwID int
	if _, err := st.UpdateWithMeta(domain.OriginTUI, "seed", func(d *domain.Diary) error {
		hwID = d.AddHomework(domain.HomeworkInput{Subject: "Math", Task: "Problem set 9", DueDate: "2026-12-22"}, now)
		return nil
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	// User edits a note in Obsidian completing HW and adding a card.
	notePath := filepath.Join(vault, "ediary.obsidian.md")
	initial := "My custom note header\n\n<!-- ediary:start -->\nold\n<!-- ediary:end -->\n\nMy footer\n"
	_ = os.WriteFile(notePath, []byte(initial), 0o644)
	_ = os.WriteFile(filepath.Join(vault, "cards.md"), []byte(
		"- [x] **Math** — Problem set 9 <!-- ediary:hw:1 -->\n"+
			"- #ediary-card #Physics F = ma :: Second law of motion\n"+
			"- #ediary-card #History WW2 ended in {{1945}}\n",
	), 0o644)

	// Dry-run must NOT mutate DB.
	dryRep, err := SyncObsidianVault(st, vault, true, now)
	if err != nil {
		t.Fatalf("dry sync: %v", err)
	}
	if dryRep.CompletedHW != 1 || dryRep.AddedCards != 2 {
		t.Fatalf("unexpected dry report: %+v", dryRep)
	}
	afterDry, _ := st.Load()
	if hw, _ := afterDry.GetHomeworkByID(hwID); hw.Done {
		t.Fatalf("dry-run mutated homework")
	}

	// Real sync commits with [SYNC] origin and preserves user text outside managed markers.
	rep, err := SyncObsidianVault(st, vault, false, now)
	if err != nil {
		t.Fatalf("real sync: %v", err)
	}
	if rep.CompletedHW != 1 || rep.AddedCards != 2 {
		t.Fatalf("unexpected real report: %+v", rep)
	}
	after, _ := st.Load()
	if hw, _ := after.GetHomeworkByID(hwID); !hw.Done {
		t.Fatalf("expected HW #%d completed", hwID)
	}
	if len(after.ReviewCards) != 2 {
		t.Fatalf("expected 2 imported cards, got %d", len(after.ReviewCards))
	}
	rawNote, _ := os.ReadFile(notePath)
	sNote := string(rawNote)
	if !strings.Contains(sNote, "My custom note header") || !strings.Contains(sNote, "My footer") {
		t.Fatalf("user text outside managed markers was lost:\n%s", sNote)
	}
	if !strings.Contains(sNote, "<!-- ediary:hw:1 -->") {
		t.Fatalf("expected stable HW ID marker in exported obsidian file")
	}

	// Second sync deduplicates existing cards and skips already-done HW.
	rep2, err := SyncObsidianVault(st, vault, false, now)
	if err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if rep2.AddedCards != 0 || rep2.CompletedHW != 0 {
		t.Fatalf("expected dedup on second sync, got %+v", rep2)
	}

	// Cards placed inside the managed ediary:start..ediary:end block must NOT be re-imported,
	// while completed HW checkboxes inside the managed block still sync.
	managedWithCard := "Header\n<!-- ediary:start -->\n" +
		"- #ediary-card #Math ManagedQ :: ManagedA\n" +
		"<!-- ediary:end -->\n"
	if err := os.WriteFile(notePath, []byte(managedWithCard), 0o600); err != nil {
		t.Fatalf("write managed note: %v", err)
	}
	if err := os.Chmod(notePath, 0o600); err != nil {
		t.Fatalf("chmod managed note: %v", err)
	}
	rep3, err := SyncObsidianVault(st, vault, false, now)
	if err != nil {
		t.Fatalf("third sync: %v", err)
	}
	if rep3.AddedCards != 0 {
		t.Fatalf("expected managed block #ediary-card to be ignored, got AddedCards=%d", rep3.AddedCards)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(notePath); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("expected note file mode 0600 preserved, got %v err=%v", info.Mode().Perm(), err)
		}
	}
}
