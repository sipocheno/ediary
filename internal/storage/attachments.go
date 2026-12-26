package storage

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// DefaultAttachmentMaxFileBytes is 15 MB per file.
	DefaultAttachmentMaxFileBytes = 15 << 20
	// DefaultAttachmentMaxCacheBytes is 200 MB total LRU cache size.
	DefaultAttachmentMaxCacheBytes = 200 << 20
)

// HWAttachment describes a locally cached homework attachment (portal file or user upload).
type HWAttachment struct {
	ID         int64     `json:"id"`
	HomeworkID int       `json:"homework_id"`
	Name       string    `json:"name"`
	MimeType   string    `json:"mime_type"`
	SizeBytes  int64     `json:"size_bytes"`
	LocalPath  string    `json:"-"`
	SourceURL  string    `json:"source_url,omitempty"`
	SourceKind string    `json:"source_kind"` // portal | user
	LastAccess time.Time `json:"last_access,omitzero"`
	CreatedAt  time.Time `json:"created_at,omitzero"`
}

func (s *SQLiteStore) attachmentsDir() string {
	if s.path == "" || s.path == ":memory:" {
		return ""
	}
	return filepath.Join(filepath.Dir(s.path), "attachments")
}

func sanitizeAttachName(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == "/" {
		return "file"
	}
	return strings.NewReplacer("..", "_", "/", "_", "\\", "_", "\x00", "").Replace(base)
}

func (s *SQLiteStore) isPathInsideAttachments(p string) bool {
	dir := s.attachmentsDir()
	if dir == "" || strings.TrimSpace(p) == "" {
		return false
	}
	absDir, err1 := filepath.Abs(dir)
	absPath, err2 := filepath.Abs(filepath.Clean(p))
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absDir, absPath)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// SaveAttachment writes data into the local offline cache, records it in hw_attachments,
// and performs LRU eviction if total cache size exceeds maxCacheBytes.
func (s *SQLiteStore) SaveAttachment(hwID int, name, mimeType, sourceURL, sourceKind string, data []byte, maxFileBytes, maxCacheBytes int64) (HWAttachment, error) {
	if s.readOnly {
		return HWAttachment{}, errors.New("store is read-only")
	}
	if maxFileBytes <= 0 {
		maxFileBytes = DefaultAttachmentMaxFileBytes
	}
	if maxCacheBytes <= 0 {
		maxCacheBytes = DefaultAttachmentMaxCacheBytes
	}
	if int64(len(data)) > maxFileBytes {
		return HWAttachment{}, fmt.Errorf("file exceeds max size (%d MB)", maxFileBytes>>20)
	}
	dir := s.attachmentsDir()
	if dir == "" {
		return HWAttachment{}, fmt.Errorf("attachments unavailable for in-memory database")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return HWAttachment{}, err
	}
	safeName := sanitizeAttachName(name)
	sum := sha256.Sum256(data)
	var nonce [4]byte
	_, _ = rand.Read(nonce[:])
	localName := fmt.Sprintf("%d_%s_%s_%s", hwID, hex.EncodeToString(sum[:6]), hex.EncodeToString(nonce[:]), safeName)
	localPath := filepath.Join(dir, localName)
	if err := writeFileAtomic(localPath, data, 0o600); err != nil {
		return HWAttachment{}, err
	}

	if strings.TrimSpace(mimeType) == "" {
		mimeType = "application/octet-stream"
	}
	if strings.TrimSpace(sourceKind) == "" {
		sourceKind = "user"
	}
	now := time.Now().UTC()
	var att HWAttachment

	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		res, err := tx.Exec(`
			INSERT INTO hw_attachments(homework_id, name, mime_type, size_bytes, local_path, source_url, source_kind, last_access, created_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			hwID, safeName, mimeType, int64(len(data)), localPath, strings.TrimSpace(sourceURL), sourceKind,
			now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano),
		)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		att = HWAttachment{
			ID:         id,
			HomeworkID: hwID,
			Name:       safeName,
			MimeType:   mimeType,
			SizeBytes:  int64(len(data)),
			LocalPath:  localPath,
			SourceURL:  sourceURL,
			SourceKind: sourceKind,
			LastAccess: now,
			CreatedAt:  now,
		}
		return s.evictAttachmentsLRULocked(tx, maxCacheBytes)
	})
	if err != nil {
		_ = os.Remove(localPath)
		return HWAttachment{}, classifySQLiteErr(err)
	}
	return att, nil
}

func (s *SQLiteStore) evictAttachmentsLRULocked(tx *connTx, maxCacheBytes int64) error {
	var total int64
	if err := tx.QueryRow(`SELECT COALESCE(SUM(size_bytes), 0) FROM hw_attachments`).Scan(&total); err != nil {
		return err
	}
	if total <= maxCacheBytes {
		return nil
	}
	rows, err := tx.Query(`SELECT id, size_bytes, local_path FROM hw_attachments ORDER BY last_access ASC, id ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type victim struct {
		id   int64
		size int64
		path string
	}
	var victims []victim
	for rows.Next() {
		var v victim
		if err := rows.Scan(&v.id, &v.size, &v.path); err != nil {
			return err
		}
		victims = append(victims, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, v := range victims {
		if total <= maxCacheBytes {
			break
		}
		if _, err := tx.Exec(`DELETE FROM hw_attachments WHERE id = ?`, v.id); err == nil {
			if s.isPathInsideAttachments(v.path) {
				_ = os.Remove(v.path)
			}
			total -= v.size
		}
	}
	return nil
}

// ListAttachments returns cached files attached to hwID (or all attachments when hwID == 0).
func (s *SQLiteStore) ListAttachments(hwID int) ([]HWAttachment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []HWAttachment
	err := s.withReadTxLocked(func(tx *connTx) error {
		var (
			rows *sql.Rows
			err  error
		)
		if hwID > 0 {
			rows, err = tx.Query(`SELECT id, homework_id, name, mime_type, size_bytes, local_path, source_url, source_kind, last_access, created_at FROM hw_attachments WHERE homework_id = ? ORDER BY id DESC`, hwID)
		} else {
			rows, err = tx.Query(`SELECT id, homework_id, name, mime_type, size_bytes, local_path, source_url, source_kind, last_access, created_at FROM hw_attachments ORDER BY last_access DESC`)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a HWAttachment
			var laStr, crStr string
			if err := rows.Scan(&a.ID, &a.HomeworkID, &a.Name, &a.MimeType, &a.SizeBytes, &a.LocalPath, &a.SourceURL, &a.SourceKind, &laStr, &crStr); err != nil {
				return err
			}
			if t, e := parseStoredTime(laStr); e == nil {
				a.LastAccess = t
			}
			if t, e := parseStoredTime(crStr); e == nil {
				a.CreatedAt = t
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	return out, classifySQLiteErr(err)
}

// ReadAttachment returns the file bytes and metadata, refreshing its LRU last_access timestamp.
func (s *SQLiteStore) ReadAttachment(id int64) (HWAttachment, []byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var a HWAttachment
	readRow := func(tx *connTx) error {
		var laStr, crStr string
		if err := tx.QueryRow(`SELECT id, homework_id, name, mime_type, size_bytes, local_path, source_url, source_kind, last_access, created_at FROM hw_attachments WHERE id = ?`, id).
			Scan(&a.ID, &a.HomeworkID, &a.Name, &a.MimeType, &a.SizeBytes, &a.LocalPath, &a.SourceURL, &a.SourceKind, &laStr, &crStr); err != nil {
			return err
		}
		if t, e := parseStoredTime(laStr); e == nil {
			a.LastAccess = t
		}
		if t, e := parseStoredTime(crStr); e == nil {
			a.CreatedAt = t
		}
		return nil
	}
	var err error
	err = s.withReadTxLocked(readRow)
	if err != nil {
		return HWAttachment{}, nil, classifySQLiteErr(err)
	}
	if !s.isPathInsideAttachments(a.LocalPath) {
		return HWAttachment{}, nil, errors.New("attachment path outside cache directory")
	}
	raw, err := os.ReadFile(a.LocalPath)
	if err != nil {
		return HWAttachment{}, nil, err
	}
	if !s.readOnly {
		now := time.Now().UTC()
		_ = s.withImmediateTxLocked(func(tx *connTx) error {
			_, _ = tx.Exec(`UPDATE hw_attachments SET last_access = ? WHERE id = ?`, now.Format(time.RFC3339Nano), id)
			return nil
		})
		a.LastAccess = now
	}
	return a, raw, nil
}

// UpdateAttachmentSourceKind updates the source_kind tag (e.g. deferred-ocr -> ocr-done).
func (s *SQLiteStore) UpdateAttachmentSourceKind(id int64, sourceKind string) error {
	if s.readOnly {
		return errors.New("store is read-only")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		_, err := tx.Exec(`UPDATE hw_attachments SET source_kind = ? WHERE id = ?`, strings.TrimSpace(sourceKind), id)
		return err
	})
	return classifySQLiteErr(err)
}

// DeleteAttachment removes the metadata row and cached file from disk.
func (s *SQLiteStore) DeleteAttachment(id int64) error {
	if s.readOnly {
		return errors.New("store is read-only")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var path string
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		_ = tx.QueryRow(`SELECT local_path FROM hw_attachments WHERE id = ?`, id).Scan(&path)
		_, err := tx.Exec(`DELETE FROM hw_attachments WHERE id = ?`, id)
		return err
	})
	if err == nil && path != "" && s.isPathInsideAttachments(path) {
		_ = os.Remove(path)
	}
	return classifySQLiteErr(err)
}
