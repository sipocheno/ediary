package storage

import (
	"time"
)

// EnsureOutboxTable lazily creates the lightweight idempotency table for PWA outbox client_ids.
func (s *SQLiteStore) EnsureOutboxTable() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return nil
	}
	return s.execWithBusyRetry(func() error {
		_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS outbox_seen (
			client_id  TEXT PRIMARY KEY,
			local_id   INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		);`)
		return err
	})
}

// LookupOutboxClientID returns (localID, seen) for a previously applied PWA outbox operation.
func (s *SQLiteStore) LookupOutboxClientID(clientID string) (int, bool) {
	if clientID == "" {
		return 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var localID int
	err := s.db.QueryRow(`SELECT local_id FROM outbox_seen WHERE client_id = ?`, clientID).Scan(&localID)
	if err != nil {
		return 0, false
	}
	return localID, true
}

// RecordOutboxClientID persists a processed PWA outbox client_id and prunes entries older than 30 days.
func (s *SQLiteStore) RecordOutboxClientID(clientID string, localID int, now time.Time) {
	if clientID == "" || s.readOnly {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.db.Exec(
		`INSERT OR IGNORE INTO outbox_seen(client_id, local_id, created_at) VALUES(?, ?, ?)`,
		clientID, localID, now.UTC().Format(time.RFC3339Nano),
	)
	cutoff := now.AddDate(0, 0, -30).UTC().Format(time.RFC3339Nano)
	_, _ = s.db.Exec(`DELETE FROM outbox_seen WHERE created_at < ?`, cutoff)
}
