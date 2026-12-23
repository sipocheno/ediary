package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ediary/internal/domain"
	"ediary/internal/storage"
)

func TestCLIImportExportCards(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "cli_cards.db")
	tsvPath := filepath.Join(dir, "cards.tsv")
	outMD := filepath.Join(dir, "out.md")

	// Export on missing DB must be strictly read-only and never create dbPath.
	var stdout, stderr bytes.Buffer
	missingDB := filepath.Join(dir, "missing.db")
	if code := run([]string{"-db", missingDB, "-export-cards", outMD}, &stdout, &stderr); code == 0 {
		t.Fatalf("expected non-zero exit when exporting from missing DB")
	}
	if storage.FileExists(missingDB) {
		t.Fatalf("-export-cards created a database file!")
	}

	// Write TSV deck and import via CLI.
	if err := os.WriteFile(tsvPath, []byte("E={{c1::mc^2}}\tEnergy\trelativity\t\n"), 0o600); err != nil {
		t.Fatalf("write tsv: %v", err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"-db", dbPath, "-import-cards", tsvPath, "-subject", "Physics"}, &stdout, &stderr); code != 0 {
		t.Fatalf("-import-cards failed code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Added 1, Skipped 0, Errors 0") {
		t.Fatalf("unexpected import output: %q", stdout.String())
	}

	// Verify origin [CLI] in undo_log (when DB existed beforehand, seed first for second run).
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"-db", dbPath, "-import-cards", tsvPath, "-subject", "Physics"}, &stdout, &stderr); code != 0 {
		t.Fatalf("second -import-cards failed code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Added 0, Skipped 1, Errors 0") {
		t.Fatalf("expected dedup skip on second import: %q", stdout.String())
	}

	// Verify first import card exists with normalized cloze.
	st, err := storage.OpenSQLiteReadOnly(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLiteReadOnly: %v", err)
	}
	d, err := st.Load()
	_ = st.Close()
	if err != nil || len(d.ReviewCards) != 1 || d.ReviewCards[0].Prompt != "E={{mc^2}}" || d.ReviewCards[0].Subject != "Physics" {
		t.Fatalf("unexpected cards in DB: %+v err=%v", d.ReviewCards, err)
	}

	// Export to Markdown (read-only).
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"-db", dbPath, "-export-cards", outMD, "-subject", "Physics"}, &stdout, &stderr); code != 0 {
		t.Fatalf("-export-cards failed code=%d stderr=%s", code, stderr.String())
	}
	rawMD, err := os.ReadFile(outMD)
	if err != nil || !strings.Contains(string(rawMD), "## Physics") || !strings.Contains(string(rawMD), "E={{mc^2}}") {
		t.Fatalf("unexpected exported MD: %q err=%v", string(rawMD), err)
	}

	// Confirm CLI undo origin tagging when adding a new card to an existing DB.
	tsvPath2 := filepath.Join(dir, "cards2.tsv")
	_ = os.WriteFile(tsvPath2, []byte("p=mv\tMomentum\t\tPhysics\n"), 0o600)
	if code := run([]string{"-db", dbPath, "-import-cards", tsvPath2}, &stdout, &stderr); code != 0 {
		t.Fatalf("third -import-cards failed")
	}
	rw, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer rw.Close()
	metas, err := rw.ListUndoMeta(5)
	if err != nil || len(metas) == 0 || metas[0].Origin != domain.OriginCLI {
		t.Fatalf("expected OriginCLI in undo_log, got %+v err=%v", metas, err)
	}
}
