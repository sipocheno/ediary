package storage

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ediary/internal/domain"
)

const (
	bundleManifestName = "manifest.json"
	bundleMaxFiles     = 4096
	bundleMaxTotalSize = 512 << 20 // 512 MiB decompressed cap
)

// BundleManifest describes a portable "Move to a new computer" archive.
type BundleManifest struct {
	FormatVersion int               `json:"format_version"`
	AppVersion    string            `json:"app_version"`
	SchemaVersion int               `json:"schema_version"`
	CreatedAt     time.Time         `json:"created_at"`
	ProfilesCount int               `json:"profiles_count"`
	Files         map[string]string `json:"files"` // slash-separated relative path -> sha256 hex
	Encrypted     bool              `json:"encrypted,omitzero"`
}

// ExportBundleOptions specifies what to pack into a portable archive.
type ExportBundleOptions struct {
	AppVersion string
	BaseDBPath string
	ConfigPath string
	Passphrase string // optional; if non-empty, output is encrypted with AES-256-GCM
	Now        time.Time
	// SanitizeConfig strips tokens/passwords/PINs from config.json before packing.
	SanitizeConfig func(raw []byte) ([]byte, error)
}

// RestoreBundleOptions specifies where to restore a validated portable archive.
type RestoreBundleOptions struct {
	Data       []byte
	Passphrase string
	BaseDBPath string
	ConfigPath string
	Now        time.Time
}

// ExportBundle packs the main diary DB, all profiles/*.db, local attachments, and sanitized config.json
// into a deterministic ZIP archive (optionally encrypted via AES-256-GCM using EncryptBytes).
func ExportBundle(opts ExportBundleOptions) (data []byte, filename string, manifest BundleManifest, err error) {
	if strings.TrimSpace(opts.BaseDBPath) == "" || opts.BaseDBPath == ":memory:" {
		return nil, "", BundleManifest{}, errors.New("bundle export requires a file-backed database")
	}
	if opts.Now.IsZero() {
		opts.Now = time.Now().UTC()
	}
	baseDir := filepath.Dir(opts.BaseDBPath)
	baseName := filepath.Base(opts.BaseDBPath)

	manifest = BundleManifest{
		FormatVersion: 1,
		AppVersion:    opts.AppVersion,
		SchemaVersion: domain.CurrentSchemaVersion,
		CreatedAt:     opts.Now.UTC(),
		Files:         make(map[string]string),
		Encrypted:     strings.TrimSpace(opts.Passphrase) != "",
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	addFile := func(rel string, content []byte) error {
		rel = filepath.ToSlash(filepath.Clean(rel))
		if rel == "." || strings.HasPrefix(rel, "..") || strings.HasPrefix(rel, "/") {
			return fmt.Errorf("invalid bundle entry path %q", rel)
		}
		sum := sha256.Sum256(content)
		manifest.Files[rel] = hex.EncodeToString(sum[:])
		w, err := zw.CreateHeader(&zip.FileHeader{
			Name:     rel,
			Method:   zip.Deflate,
			Modified: opts.Now.UTC(),
		})
		if err != nil {
			return err
		}
		_, err = w.Write(content)
		return err
	}

	// Main diary DB (plus checkpoint best-effort so sidecars are flushed).
	if raw, err := readSQLiteSnapshot(opts.BaseDBPath); err == nil {
		if err := addFile(baseName, raw); err != nil {
			return nil, "", BundleManifest{}, err
		}
		manifest.ProfilesCount++
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, "", BundleManifest{}, fmt.Errorf("read main db: %w", err)
	}

	// Isolated profile DBs under profiles/*.db
	profDir := filepath.Join(baseDir, "profiles")
	if entries, err := os.ReadDir(profDir); err == nil {
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".db") {
				continue
			}
			full := filepath.Join(profDir, e.Name())
			raw, rErr := readSQLiteSnapshot(full)
			if rErr != nil {
				return nil, "", BundleManifest{}, fmt.Errorf("read profile db %s: %w", e.Name(), rErr)
			}
			if err := addFile(filepath.Join("profiles", e.Name()), raw); err != nil {
				return nil, "", BundleManifest{}, err
			}
			manifest.ProfilesCount++
		}
	}

	// Local attachments (both main and profiles/attachments)
	for _, attRel := range []string{"attachments", filepath.Join("profiles", "attachments")} {
		attDir := filepath.Join(baseDir, attRel)
		entries, err := os.ReadDir(attDir)
		if err != nil {
			continue
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			full := filepath.Join(attDir, e.Name())
			raw, rErr := os.ReadFile(full)
			if rErr != nil {
				continue
			}
			if err := addFile(filepath.Join(attRel, e.Name()), raw); err != nil {
				return nil, "", BundleManifest{}, err
			}
		}
	}

	// Sanitized config.json (never includes tokens, cookies, passwords, or PIN hashes).
	if strings.TrimSpace(opts.ConfigPath) != "" {
		if rawCfg, err := os.ReadFile(opts.ConfigPath); err == nil {
			if opts.SanitizeConfig != nil {
				clean, sErr := opts.SanitizeConfig(rawCfg)
				if sErr != nil {
					return nil, "", BundleManifest{}, fmt.Errorf("sanitize config for bundle: %w", sErr)
				}
				rawCfg = clean
			}
			if err := addFile("config.json", rawCfg); err != nil {
				return nil, "", BundleManifest{}, err
			}
		}
	}

	manifestBytes, err := json.Marshal(manifest, jsontext.WithIndent("  "))
	if err != nil {
		return nil, "", BundleManifest{}, err
	}
	mw, err := zw.CreateHeader(&zip.FileHeader{
		Name:     bundleManifestName,
		Method:   zip.Deflate,
		Modified: opts.Now.UTC(),
	})
	if err != nil {
		return nil, "", BundleManifest{}, err
	}
	if _, err := mw.Write(manifestBytes); err != nil {
		return nil, "", BundleManifest{}, err
	}
	if err := zw.Close(); err != nil {
		return nil, "", BundleManifest{}, err
	}

	out := buf.Bytes()
	ts := opts.Now.Format("2006-01-02")
	if strings.TrimSpace(opts.Passphrase) != "" {
		enc, err := EncryptBytes(out, opts.Passphrase)
		if err != nil {
			return nil, "", BundleManifest{}, err
		}
		return enc, fmt.Sprintf("ediary-%s.ediary-bundle.enc", ts), manifest, nil
	}
	return out, fmt.Sprintf("ediary-%s.ediary-bundle.zip", ts), manifest, nil
}

func readSQLiteSnapshot(dbPath string) ([]byte, error) {
	if _, err := os.Stat(dbPath); err != nil {
		return nil, err
	}
	// If the DB is open in WAL mode, flush best-effort via a temporary read-write handle?
	// No — caller should checkpoint live store before calling ExportBundle; we read directly.
	return os.ReadFile(dbPath)
}

func unwrapBundleZip(raw []byte, passphrase string) ([]byte, bool, error) {
	if IsEncryptedBlob(raw) {
		if strings.TrimSpace(passphrase) == "" {
			return nil, true, errors.New("archive is encrypted; passphrase is required")
		}
		dec, err := DecryptBytes(raw, passphrase)
		if err != nil {
			return nil, true, err
		}
		return dec, true, nil
	}
	return raw, false, nil
}

func extractValidatedBundle(raw []byte, passphrase string) (BundleManifest, map[string][]byte, error) {
	zipBytes, encrypted, err := unwrapBundleZip(raw, passphrase)
	if err != nil {
		return BundleManifest{}, nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return BundleManifest{}, nil, fmt.Errorf("invalid bundle archive: %w", err)
	}
	if len(zr.File) > bundleMaxFiles {
		return BundleManifest{}, nil, fmt.Errorf("bundle contains too many files (%d)", len(zr.File))
	}

	var (
		manifest  BundleManifest
		hasManif  bool
		totalSize int64
		files     = make(map[string][]byte, len(zr.File))
	)
	for _, f := range zr.File {
		name := filepath.ToSlash(filepath.Clean(f.Name))
		if f.FileInfo().IsDir() {
			continue
		}
		if name == "." || strings.HasPrefix(name, "..") || strings.HasPrefix(name, "/") || strings.Contains(name, "../") {
			return BundleManifest{}, nil, fmt.Errorf("unsafe path in bundle: %q", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return BundleManifest{}, nil, err
		}
		data, rErr := io.ReadAll(io.LimitReader(rc, bundleMaxTotalSize-totalSize+1))
		_ = rc.Close()
		if rErr != nil {
			return BundleManifest{}, nil, rErr
		}
		totalSize += int64(len(data))
		if totalSize > bundleMaxTotalSize {
			return BundleManifest{}, nil, errors.New("bundle exceeds maximum allowed uncompressed size")
		}
		if name == bundleManifestName {
			if err := json.Unmarshal(data, &manifest); err != nil {
				return BundleManifest{}, nil, fmt.Errorf("invalid bundle manifest: %w", err)
			}
			hasManif = true
			continue
		}
		files[name] = data
	}
	if !hasManif {
		return BundleManifest{}, nil, errors.New("bundle is missing manifest.json")
	}
	if manifest.FormatVersion != 1 {
		return BundleManifest{}, nil, fmt.Errorf("unsupported bundle format version %d", manifest.FormatVersion)
	}
	if manifest.SchemaVersion > domain.CurrentSchemaVersion {
		return BundleManifest{}, nil, fmt.Errorf("bundle schema v%d is newer than supported v%d", manifest.SchemaVersion, domain.CurrentSchemaVersion)
	}
	for rel, wantSum := range manifest.Files {
		content, ok := files[rel]
		if !ok {
			return BundleManifest{}, nil, fmt.Errorf("bundle missing declared file %q", rel)
		}
		got := sha256.Sum256(content)
		if !strings.EqualFold(hex.EncodeToString(got[:]), wantSum) {
			return BundleManifest{}, nil, fmt.Errorf("checksum mismatch for %q", rel)
		}
	}
	for rel := range files {
		if _, declared := manifest.Files[rel]; !declared {
			return BundleManifest{}, nil, fmt.Errorf("bundle contains undeclared file %q", rel)
		}
	}
	manifest.Encrypted = encrypted
	return manifest, files, nil
}

// PreviewBundle validates a bundle archive (decrypting if encrypted) and returns its manifest.
func PreviewBundle(raw []byte, passphrase string) (BundleManifest, error) {
	m, _, err := extractValidatedBundle(raw, passphrase)
	return m, err
}

// RestoreBundle validates the archive, snapshots existing files into a safety backup directory,
// writes restored files atomically, and rolls back automatically if any write fails.
func RestoreBundle(opts RestoreBundleOptions) (BundleManifest, string, error) {
	if strings.TrimSpace(opts.BaseDBPath) == "" || opts.BaseDBPath == ":memory:" {
		return BundleManifest{}, "", errors.New("bundle restore requires a file-backed database")
	}
	if opts.Now.IsZero() {
		opts.Now = time.Now().UTC()
	}
	manifest, files, err := extractValidatedBundle(opts.Data, opts.Passphrase)
	if err != nil {
		return BundleManifest{}, "", err
	}

	baseDir := filepath.Dir(opts.BaseDBPath)
	baseName := filepath.Base(opts.BaseDBPath)
	safetyDir := filepath.Join(baseDir, fmt.Sprintf(".restore-safety-%s", opts.Now.Format("20060102-150405")))
	if err := os.MkdirAll(safetyDir, 0o700); err != nil {
		return BundleManifest{}, "", fmt.Errorf("create safety backup dir: %w", err)
	}

	// Track originals we overwrite so we can roll back cleanly on any failure.
	type backupRecord struct {
		dst     string
		backup  string
		existed bool
	}
	var backups []backupRecord
	snapshotTarget := func(dst string) error {
		b := backupRecord{dst: dst}
		if raw, err := os.ReadFile(dst); err == nil {
			b.existed = true
			rel, _ := filepath.Rel(baseDir, dst)
			if strings.HasPrefix(rel, "..") || rel == "" {
				rel = filepath.Base(dst)
			}
			bp := filepath.Join(safetyDir, rel)
			if err := os.MkdirAll(filepath.Dir(bp), 0o700); err != nil {
				return err
			}
			if err := writeFileAtomic(bp, raw, 0o600); err != nil {
				return err
			}
			b.backup = bp
		}
		backups = append(backups, b)
		return nil
	}
	rollback := func() {
		for _, b := range backups {
			if b.existed {
				if raw, err := os.ReadFile(b.backup); err == nil {
					_ = writeFileAtomic(b.dst, raw, 0o600)
				}
			} else {
				_ = os.Remove(b.dst)
			}
		}
	}

	// Restore files while removing stale WAL/SHM sidecars for any restored SQLite DB.
	for rel, content := range files {
		var dst string
		switch {
		case rel == "config.json":
			if strings.TrimSpace(opts.ConfigPath) == "" {
				continue
			}
			dst = opts.ConfigPath
		case rel == baseName || strings.HasSuffix(strings.ToLower(rel), ".db"):
			// Place main DB at opts.BaseDBPath; nested DBs only allowed directly under profiles/.
			if !strings.Contains(rel, "/") {
				dst = opts.BaseDBPath
			} else if strings.HasPrefix(rel, "profiles/") && strings.Count(rel, "/") == 1 {
				dst = filepath.Join(baseDir, filepath.FromSlash(rel))
			} else {
				continue
			}
		case strings.HasPrefix(rel, "attachments/") || strings.HasPrefix(rel, "profiles/attachments/"):
			dst = filepath.Join(baseDir, filepath.FromSlash(rel))
		default:
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			rollback()
			return BundleManifest{}, safetyDir, err
		}
		if err := snapshotTarget(dst); err != nil {
			rollback()
			return BundleManifest{}, safetyDir, err
		}
		if strings.HasSuffix(strings.ToLower(dst), ".db") {
			_ = os.Remove(dst + "-wal")
			_ = os.Remove(dst + "-shm")
			_ = os.Remove(dst + "-journal")
		}
		if err := writeFileAtomic(dst, content, 0o600); err != nil {
			rollback()
			return BundleManifest{}, safetyDir, err
		}
	}

	return manifest, safetyDir, nil
}
