package main

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/domain"
	"ediary/internal/storage"
)

func seedTestDB(t *testing.T) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()
	now := time.Now()
	d := domain.NewDemoDiary("en", now)
	if err := st.Save(d); err != nil {
		t.Fatalf("Save demo: %v", err)
	}
	return dbPath
}

func TestCLIWeekSummaryAndStrictYearValidation(t *testing.T) {
	dbPath := seedTestDB(t)

	// 1. -week JSON output
	var out, errBuf bytes.Buffer
	code := run([]string{"-db", dbPath, "-week", "-format", "json"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("-week -format json failed (code=%d): %s", code, errBuf.String())
	}
	var wr domain.WeeklyReviewReport
	if err := json.Unmarshal(out.Bytes(), &wr); err != nil || wr.StartDate == "" || wr.EndDate == "" {
		t.Fatalf("invalid -week JSON: %s err=%v", out.String(), err)
	}

	// 2. -week text output in Russian
	out.Reset()
	errBuf.Reset()
	code = run([]string{"-db", dbPath, "-week", "-lang", "ru"}, &out, &errBuf)
	if code != 0 || !strings.Contains(out.String(), "ЕЖЕНЕДЕЛЬНЫЙ ОБЗОР") {
		t.Fatalf("-week -lang ru unexpected output (code=%d): %q err=%q", code, out.String(), errBuf.String())
	}

	// 3. -summary with invalid -year must fail instead of creating a new year.
	out.Reset()
	errBuf.Reset()
	code = run([]string{"-db", dbPath, "-summary", "-year", "1999/2000"}, &out, &errBuf)
	if code == 0 || !strings.Contains(errBuf.String(), "not found") {
		t.Fatalf("expected non-zero exit for nonexistent -year, got code=%d err=%q", code, errBuf.String())
	}
}

func TestCLIQuickAddFrozenGuardImportAndEncryptedBackupRestore(t *testing.T) {
	dbPath := seedTestDB(t)
	now := time.Now()

	// Freeze period 1 so CSV import skips period 1 grades.
	st, _ := storage.OpenSQLite(dbPath, "en")
	_, _ = st.Update(func(d *domain.Diary) error {
		d.FreezePeriod(1, now)
		return nil
	})
	_ = st.Close()

	csvPath := filepath.Join(t.TempDir(), "grades.csv")
	csvData := "Date,Period,Subject,Grade,Weight\n2026-10-10,1,Mathematics,2,1\n2026-12-10,2,Chemistry,5,1\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	var out, errBuf bytes.Buffer
	code := run([]string{"-db", dbPath, "-import", csvPath}, &out, &errBuf)
	if code != 0 || !strings.Contains(out.String(), "+1 grades") || !strings.Contains(out.String(), "frozen skipped: 1") {
		t.Fatalf("expected CSV import to add 1 and skip 1 frozen grade, code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// Encrypted backup + restore round-trip.
	out.Reset()
	errBuf.Reset()
	code = run([]string{"-db", dbPath, "-backup", "-encrypt", "-pass", "cli-secret"}, &out, &errBuf)
	if code != 0 || !strings.Contains(out.String(), ".ediary.enc") {
		t.Fatalf("-backup -encrypt failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	parts := strings.SplitN(strings.TrimSpace(out.String()), ": ", 2)
	encPath := strings.TrimSpace(parts[1])

	// Quick-add a grade, then restore encrypted backup -> grade is reverted.
	out.Reset()
	errBuf.Reset()
	code = run([]string{"-db", dbPath, "-add", "add Physics 5 x2 -p2"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("-add failed: code=%d err=%q", code, errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"-db", dbPath, "-restore", encPath, "-pass", "cli-secret"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("-restore failed: code=%d err=%q", code, errBuf.String())
	}
}

func TestCLIRestoreCorruptedSQLiteAndCombinedJSON(t *testing.T) {
	dbPath := seedTestDB(t)

	// Combined -summary -week -format json must produce a single valid JSON object.
	var out, errBuf bytes.Buffer
	code := run([]string{"-db", dbPath, "-summary", "-week", "-format", "json"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("-summary -week -format json failed: code=%d err=%q", code, errBuf.String())
	}
	var combined map[string]jsontext.Value
	if err := json.Unmarshal(out.Bytes(), &combined); err != nil || len(combined["summary"]) == 0 || len(combined["week"]) == 0 {
		t.Fatalf("expected valid combined JSON object, got %q err=%v", out.String(), err)
	}

	// Create backup, corrupt the DB file on disk, and verify -restore recovers it.
	out.Reset()
	errBuf.Reset()
	code = run([]string{"-db", dbPath, "-backup"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("-backup failed: code=%d err=%q", code, errBuf.String())
	}
	bPath := strings.TrimSpace(strings.SplitN(strings.TrimSpace(out.String()), ": ", 2)[1])

	if err := os.WriteFile(dbPath, []byte("not a valid sqlite database"), 0o600); err != nil {
		t.Fatalf("corrupt db: %v", err)
	}
	out.Reset()
	errBuf.Reset()
	code = run([]string{"-db", dbPath, "-restore", bPath}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("-restore on corrupted db failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	reopened, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("expected recovered db to open cleanly: %v", err)
	}
	_ = reopened.Close()
}
