//go:build !android

package main

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"ediary/internal/domain"
	"ediary/internal/storage"
)

func TestCLIDoctorBarAndServiceDryRun(t *testing.T) {
	dir := t.TempDir()
	missingDB := filepath.Join(dir, "nope.db")
	var out, errBuf bytes.Buffer

	// -doctor must NOT create missing DB
	code := run([]string{"-db", missingDB, "-doctor", "-format", "json"}, &out, &errBuf)
	if code == 0 {
		t.Fatalf("expected non-zero exit when DB missing")
	}
	if storage.FileExists(missingDB) {
		t.Fatalf("-doctor must never create missing DB")
	}

	// Create valid DB and verify -doctor json + -summary -format bar
	dbPath := filepath.Join(dir, "ok.db")
	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	_, _ = st.UpdateWithMeta(domain.OriginCLI, "seed", func(d *domain.Diary) error {
		d.AddHomework(domain.HomeworkInput{Subject: "Math", Task: "HW1", DueDate: "2026-12-22"}, now)
		return nil
	})
	_ = st.Close()

	out.Reset()
	errBuf.Reset()
	code = run([]string{"-db", dbPath, "-doctor", "-format", "json"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("-doctor failed (%d): out=%s err=%s", code, out.String(), errBuf.String())
	}
	var rep doctorReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("decode doctor json: %v", err)
	}
	if !rep.OK {
		t.Fatalf("expected ok doctor report, got %+v", rep)
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"-db", dbPath, "-summary", "-format", "bar"}, &out, &errBuf)
	if code != 0 || !strings.Contains(out.String(), "HW: 1") {
		t.Fatalf("unexpected bar output (%d): %q err=%q", code, out.String(), errBuf.String())
	}

	// -service install -dry-run generates manifest cleanly on macOS/Linux; rejects cleanly on Windows
	out.Reset()
	errBuf.Reset()
	code = run([]string{"-db", dbPath, "-service", "install", "-service-mode", "daemon", "-dry-run"}, &out, &errBuf)
	if runtime.GOOS == "windows" {
		if code == 0 || !strings.Contains(errBuf.String(), "macOS and Linux") {
			t.Fatalf("expected unsupported OS error on Windows (%d): %q err=%q", code, out.String(), errBuf.String())
		}
	} else if code != 0 || !strings.Contains(out.String(), "-daemon") {
		t.Fatalf("unexpected service dry-run (%d): %q err=%q", code, out.String(), errBuf.String())
	}
}

func TestDoctorStrictConfigAndURIPathAndCLIConflicts(t *testing.T) {
	dir := t.TempDir()
	// DB path containing spaces and '#' tests file: URI escaping.
	specialDir := filepath.Join(dir, "my #diary dir")
	if err := os.MkdirAll(specialDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	dbPath := filepath.Join(specialDir, "test#1.db")
	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	_ = st.Close()

	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"default_db":"diary.db","unknown_typo_key":123}`), 0o600); err != nil {
		t.Fatalf("write cfg: %v", err)
	}

	var out, errBuf bytes.Buffer
	code := runDoctor(dbPath, cfgPath, "json", false, &out, &errBuf)
	if code != 0 {
		t.Fatalf("runDoctor failed (%d): %s %s", code, out.String(), errBuf.String())
	}
	var rep doctorReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("decode doctor json: %v", err)
	}
	foundUnknownWarn := false
	foundDBOK := false
	for _, c := range rep.Checks {
		if c.Name == "config_json" && c.Status == "warn" && strings.Contains(c.Message, "unknown") {
			foundUnknownWarn = true
		}
		if c.Name == "sqlite_integrity" && c.Status == "ok" {
			foundDBOK = true
		}
	}
	if !foundUnknownWarn {
		t.Fatalf("expected strict JSON v2 warn on unknown key, got checks: %+v", rep.Checks)
	}
	if !foundDBOK {
		t.Fatalf("expected DB with '#' and spaces to open cleanly, got checks: %+v", rep.Checks)
	}

	// Incompatible CLI flag combinations return exit code 2.
	for _, args := range [][]string{
		{"-doctor", "-mcp"},
		{"-sync", dir, "-mcp"},
		{"-service", "status", "-web"},
	} {
		out.Reset()
		errBuf.Reset()
		if got := run(args, &out, &errBuf); got != 2 {
			t.Fatalf("expected exit 2 for %v, got %d (err=%q)", args, got, errBuf.String())
		}
	}

	// Linux systemd manifest escapes '%' -> '%%'.
	_, unit, err := renderServiceManifest("linux", "daemon", "/opt/100%/ediary", "/tmp/a%b/diary.db", "/tmp/a%b", "/tmp/log")
	if err != nil {
		t.Fatalf("renderServiceManifest linux: %v", err)
	}
	if !strings.Contains(unit, "/opt/100%%/ediary") || !strings.Contains(unit, "/tmp/a%%b/diary.db") {
		t.Fatalf("expected %% escaped to %%%% in systemd unit:\n%s", unit)
	}
}
