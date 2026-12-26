package storage

import (
	"strings"
	"time"

	"ediary/internal/webpush"
)

// SavePushSubscription inserts or updates a browser Web Push subscription in SQLite.
func (s *SQLiteStore) SavePushSubscription(sub webpush.Subscription) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return nil
	}
	return s.withImmediateTxLocked(func(tx *connTx) error {
		_, err := tx.Exec(`
			INSERT INTO push_subscriptions(endpoint, p256dh, auth, label, created_at)
			VALUES(?, ?, ?, ?, ?)
			ON CONFLICT(endpoint) DO UPDATE SET
				p256dh = excluded.p256dh,
				auth   = excluded.auth,
				label  = excluded.label
		`, strings.TrimSpace(sub.Endpoint), strings.TrimSpace(sub.P256dh), strings.TrimSpace(sub.Auth), strings.TrimSpace(sub.Label), time.Now().UTC().Format(time.RFC3339))
		return err
	})
}

// ListPushSubscriptions returns all saved Web Push subscriptions ordered oldest first.
func (s *SQLiteStore) ListPushSubscriptions() ([]webpush.Subscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []webpush.Subscription
	err := s.withReadTxLocked(func(tx *connTx) error {
		rows, err := tx.Query(`SELECT id, endpoint, p256dh, auth, label FROM push_subscriptions ORDER BY id ASC`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var sub webpush.Subscription
			if err := rows.Scan(&sub.ID, &sub.Endpoint, &sub.P256dh, &sub.Auth, &sub.Label); err != nil {
				return err
			}
			out = append(out, sub)
		}
		return rows.Err()
	})
	return out, classifySQLiteErr(err)
}

// DeletePushSubscription removes a Web Push subscription by endpoint URL.
func (s *SQLiteStore) DeletePushSubscription(endpoint string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return nil
	}
	return s.withImmediateTxLocked(func(tx *connTx) error {
		_, err := tx.Exec(`DELETE FROM push_subscriptions WHERE endpoint = ?`, strings.TrimSpace(endpoint))
		return err
	})
}
