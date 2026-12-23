package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/domain"
	"ediary/internal/storage"
)

func TestCLIWrappedReadOnly(t *testing.T) {
	dir := t.TempDir()
	missingDB := filepath.Join(dir, "missing.db")
	var out, errBuf bytes.Buffer
	code := run([]string{"-db", missingDB, "-wrapped", filepath.Join(dir, "out.html")}, &out, &errBuf)
	if code == 0 {
		t.Fatalf("expected non-zero exit for missing DB in -wrapped")
	}
	if storage.FileExists(missingDB) {
		t.Fatalf("-wrapped must never create a missing DB")
	}

	dbPath := filepath.Join(dir, "diary.db")
	st, err := storage.OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	if _, err := st.UpdateWithMeta(domain.OriginCLI, "seed", func(d *domain.Diary) error {
		d.AddGrade(domain.GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 1, Date: now}, now)
		return nil
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	_ = st.Close()

	htmlOut := filepath.Join(dir, "wrapped.html")
	out.Reset()
	errBuf.Reset()
	code = run([]string{"-db", dbPath, "-lang", "ru", "-period", "0", "-wrapped", htmlOut}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("-wrapped failed (%d): %s", code, errBuf.String())
	}
	raw, err := os.ReadFile(htmlOut)
	if err != nil {
		t.Fatalf("read wrapped.html: %v", err)
	}
	if !strings.Contains(string(raw), "<svg") || strings.Contains(strings.ToLower(string(raw)), "<script") {
		t.Fatalf("unexpected wrapped.html content")
	}

	mdOut := filepath.Join(dir, "wrapped.md")
	out.Reset()
	errBuf.Reset()
	code = run([]string{"-db", dbPath, "-lang", "en", "-export", filepath.Join(dir, "rep.wrapped.html")}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("-export .wrapped.html failed (%d): %s", code, errBuf.String())
	}
	code = run([]string{"-db", dbPath, "-lang", "en", "-wrapped", mdOut}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("-wrapped .md failed (%d): %s", code, errBuf.String())
	}
}
