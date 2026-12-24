package service

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"ediary/internal/storage"
)

func TestObsidianSyncRejectsSymlinkEscape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires elevated privilege on Windows")
	}
	dir := t.TempDir()
	vault := filepath.Join(dir, "vault")
	outside := filepath.Join(dir, "outside.md")
	_ = os.MkdirAll(vault, 0o755)
	_ = os.WriteFile(outside, []byte("- #ediary-card #Secret Q: leak :: A: yes\n"), 0o600)

	// Symlinked note inside vault pointing outside must NOT be imported.
	if err := os.Symlink(outside, filepath.Join(vault, "escape.md")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	st, err := storage.OpenSQLite(filepath.Join(dir, "s.db"), "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()

	rep, err := SyncObsidianVault(st, vault, false, time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("SyncObsidianVault: %v", err)
	}
	if rep.AddedCards != 0 {
		t.Fatalf("symlink escape imported %d card(s)!", rep.AddedCards)
	}

	// Symlinked ediary.obsidian.md target must be refused.
	target := filepath.Join(vault, obsidianExportFile)
	_ = os.Remove(target)
	if err := os.Symlink(outside, target); err != nil {
		t.Fatalf("symlink target: %v", err)
	}
	if _, err := SyncObsidianVault(st, vault, false, time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)); err == nil {
		t.Fatalf("expected error refusing to overwrite symlinked %s", obsidianExportFile)
	}
}
