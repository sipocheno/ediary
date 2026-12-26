package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/domain"
)

func TestBundleExportPreviewAndRestorePlainAndEncrypted(t *testing.T) {
	srcDir := t.TempDir()
	srcDB := filepath.Join(srcDir, "diary.db")
	st, err := OpenSQLite(srcDB, "ru")
	if err != nil {
		t.Fatalf("OpenSQLite src: %v", err)
	}
	if _, err := st.Update(func(d *domain.Diary) error {
		d.Owner = "Аня"
		return nil
	}); err != nil {
		t.Fatalf("Update src: %v", err)
	}
	_ = st.CheckpointWAL("TRUNCATE")
	_ = st.Close()

	// Create a secondary profile DB and an attachment.
	profDir := filepath.Join(srcDir, "profiles")
	_ = os.MkdirAll(profDir, 0o700)
	profDB := filepath.Join(profDir, "spb-1.db")
	pst, err := OpenSQLite(profDB, "ru")
	if err != nil {
		t.Fatalf("OpenSQLite prof: %v", err)
	}
	_ = pst.CheckpointWAL("TRUNCATE")
	_ = pst.Close()

	attDir := filepath.Join(srcDir, "attachments")
	_ = os.MkdirAll(attDir, 0o700)
	_ = os.WriteFile(filepath.Join(attDir, "note.txt"), []byte("offline file"), 0o600)

	cfgPath := filepath.Join(srcDir, "config.json")
	_ = os.WriteFile(cfgPath, []byte(`{"theme":"dark","telegram":{"token":"SECRET_TG"}}`), 0o600)

	sanitize := func(raw []byte) ([]byte, error) {
		return []byte(strings.ReplaceAll(string(raw), "SECRET_TG", "")), nil
	}

	// Plain ZIP bundle.
	zipData, fname, manif, err := ExportBundle(ExportBundleOptions{
		AppVersion:     "6.2.1",
		BaseDBPath:     srcDB,
		ConfigPath:     cfgPath,
		Now:            time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC),
		SanitizeConfig: sanitize,
	})
	if err != nil {
		t.Fatalf("ExportBundle zip: %v", err)
	}
	if !strings.HasSuffix(fname, ".ediary-bundle.zip") {
		t.Fatalf("unexpected filename %s", fname)
	}
	if manif.ProfilesCount != 2 {
		t.Fatalf("expected 2 profiles, got %d", manif.ProfilesCount)
	}

	// Encrypted AES-256-GCM bundle.
	encData, encName, _, err := ExportBundle(ExportBundleOptions{
		AppVersion:     "6.2.1",
		BaseDBPath:     srcDB,
		ConfigPath:     cfgPath,
		Passphrase:     "super-secret-pass",
		Now:            time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC),
		SanitizeConfig: sanitize,
	})
	if err != nil {
		t.Fatalf("ExportBundle enc: %v", err)
	}
	if !strings.HasSuffix(encName, ".ediary-bundle.enc") {
		t.Fatalf("unexpected enc filename %s", encName)
	}

	// Wrong passphrase fails.
	if _, err := PreviewBundle(encData, "wrong-pass"); err == nil {
		t.Fatalf("expected error on wrong passphrase")
	}
	prev, err := PreviewBundle(encData, "super-secret-pass")
	if err != nil || !prev.Encrypted || prev.ProfilesCount != 2 {
		t.Fatalf("PreviewBundle enc failed: err=%v prev=%+v", err, prev)
	}

	// Restore into a brand-new directory.
	dstDir := t.TempDir()
	dstDB := filepath.Join(dstDir, "diary.db")
	dstCfg := filepath.Join(dstDir, "config.json")
	_, safetyDir, err := RestoreBundle(RestoreBundleOptions{
		Data:       zipData,
		BaseDBPath: dstDB,
		ConfigPath: dstCfg,
	})
	if err != nil {
		t.Fatalf("RestoreBundle: %v", err)
	}
	if safetyDir == "" {
		t.Fatalf("expected safety backup dir")
	}

	rst, err := OpenSQLiteReadOnly(dstDB)
	if err != nil {
		t.Fatalf("OpenSQLiteReadOnly restored: %v", err)
	}
	defer rst.Close()
	d, err := rst.Load()
	if err != nil || d.Owner != "Аня" {
		t.Fatalf("restored owner mismatch: err=%v owner=%q", err, d.Owner)
	}
	cfgOut, _ := os.ReadFile(dstCfg)
	if strings.Contains(string(cfgOut), "SECRET_TG") {
		t.Fatalf("config secret leaked into bundle!")
	}
	attOut, err := os.ReadFile(filepath.Join(dstDir, "attachments", "note.txt"))
	if err != nil || string(attOut) != "offline file" {
		t.Fatalf("attachment restore failed: err=%v data=%q", err, string(attOut))
	}
}
