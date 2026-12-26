package crash

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecordPanicRedactsSecrets(t *testing.T) {
	dir := t.TempDir()
	secretMsg := "fatal Bearer supersecrettoken123456 token=mysecretpin cookie=session=abc"
	p, err := RecordPanic(dir, "7.0.0", "desktop", secretMsg, []byte("goroutine 1 [running]:\nmain.go:10"))
	if err != nil {
		t.Fatalf("RecordPanic: %v", err)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(raw)
	if strings.Contains(content, "supersecrettoken123456") || strings.Contains(content, "mysecretpin") {
		t.Fatalf("secret leaked in crash dump: %s", content)
	}
	if !strings.Contains(content, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] marker in crash dump: %s", content)
	}

	name, latest, err := ReadLatestReport(dir)
	if err != nil || name != filepath.Base(p) || !strings.Contains(latest, "desktop") {
		t.Fatalf("ReadLatestReport mismatch: name=%q err=%v", name, err)
	}
}

func TestCrashLoopDetection(t *testing.T) {
	dir := t.TempDir()
	t0 := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

	safe, count := BeginStartup(dir, t0)
	if safe || count != 1 {
		t.Fatalf("1st attempt: got safe=%v count=%d, want false, 1", safe, count)
	}

	// Second crash within window triggers Safe Mode.
	safe, count = BeginStartup(dir, t0.Add(20*time.Second))
	if !safe || count != 2 {
		t.Fatalf("2nd attempt: got safe=%v count=%d, want true, 2", safe, count)
	}

	// Healthy startup clears marker.
	MarkStartupHealthy(dir)
	safe, count = BeginStartup(dir, t0.Add(30*time.Second))
	if safe || count != 1 {
		t.Fatalf("after healthy: got safe=%v count=%d, want false, 1", safe, count)
	}

	// Old marker outside window does not trigger Safe Mode.
	safe, count = BeginStartup(dir, t0.Add(10*time.Minute))
	if safe || count != 1 {
		t.Fatalf("outside window: got safe=%v count=%d, want false, 1", safe, count)
	}
}

func TestPruneOldReports(t *testing.T) {
	dir := t.TempDir()
	for i := range 14 {
		p := filepath.Join(dir, "crash-20261226-120000."+string(rune('a'+i))+".log")
		_ = os.WriteFile(p, []byte("x"), 0o600)
	}
	pruneOldReports(dir, MaxCrashFiles)
	got := ListReports(dir)
	if len(got) != MaxCrashFiles {
		t.Fatalf("expected %d reports after prune, got %d", MaxCrashFiles, len(got))
	}
}
