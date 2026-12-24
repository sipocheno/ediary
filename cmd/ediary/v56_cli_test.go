package main

import (
	"bytes"
	"encoding/json/v2"
	"path/filepath"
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

	// -service install -dry-run generates manifest cleanly
	out.Reset()
	errBuf.Reset()
	code = run([]string{"-db", dbPath, "-service", "install", "-service-mode", "daemon", "-dry-run"}, &out, &errBuf)
	if code != 0 || !strings.Contains(out.String(), "-daemon") {
		t.Fatalf("unexpected service dry-run (%d): %q err=%q", code, out.String(), errBuf.String())
	}
}
