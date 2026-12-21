package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/storage"
)

func TestCLIHeadlessCRUDFrozenGuardEncryptedBackupAndBotUnpair(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "cli.db")
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	nowFn := func() time.Time { return now }

	runCmd := func(args ...string) (int, string, string) {
		var out, errBuf bytes.Buffer
		code := runWithNow(args, &out, &errBuf, nowFn)
		return code, out.String(), errBuf.String()
	}

	// 1. Version flag.
	if code, out, _ := runCmd("-version"); code != 0 || !strings.Contains(out, "5.0.0") {
		t.Fatalf("-version failed: code=%d out=%q", code, out)
	}

	// 2. Summary on missing DB must fail read-only without creating a file.
	if code, _, _ := runCmd("-db", dbPath, "-summary"); code == 0 || storage.FileExists(dbPath) {
		t.Fatalf("-summary on missing DB should fail without creating DB")
	}

	// 3. Headless quick-grade on fresh DB creates a CLEAN diary (0 demo grades) + 1 added fractional grade (Bug #1 fix).
	code, out, errOut := runCmd("-db", dbPath, "-quick-grade", "Mathematics:4.5:2:@test Unit test")
	if code != 0 {
		t.Fatalf("-quick-grade failed: code=%d stderr=%q", code, errOut)
	}
	if !strings.Contains(out, "4.5") {
		t.Fatalf("unexpected -quick-grade output: %q", out)
	}

	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	d, err := st.Load()
	if err != nil || len(d.Grades) != 1 || d.Grades[0].Value100 != 450 {
		_ = st.Close()
		t.Fatalf("expected exactly 1 clean grade (4.5), got %+v err=%v", d.Grades, err)
	}
	// Freeze period 2, add a paired bot user, then close.
	d.FreezePeriod(2, now)
	_ = st.Save(d)
	_ = st.UpsertBotUser(storage.BotUser{UserID: 42, ChatID: 42, FirstName: "Alex", PairedAt: now})
	_ = st.Close()

	// 4. Adding a grade into frozen period 2 via CLI must fail cleanly.
	if code, _, errOut := runCmd("-db", dbPath, "-period", "2", "-quick-grade", "Mathematics:5"); code == 0 || !strings.Contains(strings.ToLower(errOut), "frozen") {
		t.Fatalf("expected frozen period error on CLI -quick-grade, got code=%d stderr=%q", code, errOut)
	}

	// 5. Add HW with ~est & #tags + JSON summary + Obsidian export.
	if code, _, errOut := runCmd("-db", dbPath, "-add-hw", "Mathematics:+2d:! ~30m #algebra Solve problems"); code != 0 {
		t.Fatalf("-add-hw failed: code=%d stderr=%q", code, errOut)
	}
	code, jsonOut, errOut := runCmd("-db", dbPath, "-summary", "-format", "json")
	if code != 0 {
		t.Fatalf("-summary -format json failed: %q", errOut)
	}
	var sum storage.ConsoleSummaryJSON
	if err := json.Unmarshal([]byte(jsonOut), &sum); err != nil || sum.ActiveHW != 1 || sum.TotalGrades != 1 {
		t.Fatalf("unexpected JSON summary: %+v err=%v", sum, err)
	}

	obsPath := filepath.Join(dir, "vault.obsidian.md")
	if code, _, errOut := runCmd("-db", dbPath, "-export", obsPath); code != 0 {
		t.Fatalf("-export obsidian failed: %q", errOut)
	}
	obsBytes, _ := os.ReadFile(obsPath)
	if !strings.Contains(string(obsBytes), "#algebra") {
		t.Fatalf("Obsidian export missing #algebra tag")
	}

	// 6. Encrypted backup (.ediary.enc) + restore into a second DB.
	code, out, errOut = runCmd("-db", dbPath, "-backup", "-encrypt", "-pass", "cli-secret")
	if code != 0 || !strings.Contains(out, ".ediary.enc") {
		t.Fatalf("-backup -encrypt failed: code=%d out=%q err=%q", code, out, errOut)
	}
	bks, _ := storage.ListBackups(dbPath)
	if len(bks) != 1 || !bks[0].Encrypted {
		t.Fatalf("expected 1 encrypted backup, got %+v", bks)
	}

	db2 := filepath.Join(dir, "restored.db")
	if code, _, errOut := runCmd("-db", db2, "-restore", bks[0].Path, "-pass", "cli-secret"); code != 0 {
		t.Fatalf("-restore encrypted failed: code=%d err=%q", code, errOut)
	}
	st2, _ := storage.OpenSQLiteReadOnly(db2)
	d2, _ := st2.Load()
	_ = st2.Close()
	if len(d2.Grades) != 1 || len(d2.Homeworks) != 1 {
		t.Fatalf("restored DB mismatch: grades=%d hw=%d", len(d2.Grades), len(d2.Homeworks))
	}

	// 7. -bot-unpair clears bot_users.
	if code, _, errOut := runCmd("-db", dbPath, "-bot-unpair"); code != 0 {
		t.Fatalf("-bot-unpair failed: code=%d err=%q", code, errOut)
	}
	st3, _ := storage.OpenSQLite(dbPath, "en")
	users, _ := st3.ListBotUsers()
	_ = st3.Close()
	if len(users) != 0 {
		t.Fatalf("expected 0 bot users after -bot-unpair, got %+v", users)
	}
}
