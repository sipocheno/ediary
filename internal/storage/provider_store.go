package storage

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"ediary/internal/domain"
)

// ProviderAccount describes a connected external school e-diary account stored in SQLite v18.
// Secrets (tokens/cookies) are NEVER stored in this table — see internal/secrets.
type ProviderAccount struct {
	ID                int64     `json:"id"`
	Provider          string    `json:"provider"`
	ExternalAccountID string    `json:"external_account_id"`
	DisplayName       string    `json:"display_name"`
	School            string    `json:"school,omitempty"`
	ClassName         string    `json:"class_name,omitempty"`
	Enabled           bool      `json:"enabled"`
	PollIntervalMin   int       `json:"poll_interval_min"`
	PauseNight        bool      `json:"pause_night"`
	PauseHolidays     bool      `json:"pause_holidays"`
	Status            string    `json:"status"` // connected, expired, error, paused
	LastSyncAt        time.Time `json:"last_sync_at,omitzero"`
	LastError         string    `json:"last_error,omitempty"`
	MetaJSON          string    `json:"meta_json,omitempty"`
	CreatedAt         time.Time `json:"created_at,omitzero"`
	UpdatedAt         time.Time `json:"updated_at,omitzero"`
}

// ExternalLink maps an external provider entity ID to its local Diary entity ID for non-destructive merge.
type ExternalLink struct {
	Provider    string    `json:"provider"`
	AccountID   int64     `json:"account_id"`
	EntityType  string    `json:"entity_type"` // subject, grade, homework, lesson, override, attendance, remark, period
	ExternalID  string    `json:"external_id"`
	LocalID     int       `json:"local_id"`
	ContentHash string    `json:"content_hash"`
	SyncedAt    time.Time `json:"synced_at,omitzero"`
}

// ExternalLinkDelete identifies a link row to remove atomically during provider sync.
type ExternalLinkDelete struct {
	EntityType string
	ExternalID string
}

// SyncLinkPlan carries link upserts/deletes and account status updates applied inside the same
// BEGIN IMMEDIATE transaction as the Diary update and [SYNC] undo_log entry.
type SyncLinkPlan struct {
	Upserts     []ExternalLink
	Deletes     []ExternalLinkDelete
	Status      string
	LastError   string
	LastSyncAt  time.Time
	MetaJSON    string
	HasMetaJSON bool
	DryRun      bool
	SkipUndo    bool
}

// ProviderStore manages external e-diary provider accounts and deduplication links in SQLite v18.
type ProviderStore interface {
	ListProviderAccounts() ([]ProviderAccount, error)
	GetProviderAccount(id int64) (ProviderAccount, bool, error)
	UpsertProviderAccount(a ProviderAccount) (ProviderAccount, error)
	DeleteProviderAccount(id int64) error
	ListExternalLinks(provider string, accountID int64, entityType string) ([]ExternalLink, error)
	GetExternalLink(provider string, accountID int64, entityType, externalID string) (ExternalLink, bool, error)
	UpsertExternalLink(l ExternalLink) error
	DeleteExternalLink(provider string, accountID int64, entityType, externalID string) error
	ApplyProviderSync(accountID int64, origin, label string, fn func(d *domain.Diary, links []ExternalLink) (SyncLinkPlan, error)) (*domain.Diary, error)
}

var _ ProviderStore = (*SQLiteStore)(nil)

func scanProviderAccount(scan func(dest ...any) error) (ProviderAccount, error) {
	var (
		a                            ProviderAccount
		enabled, pauseNight, pauseH  int
		lastSyncStr, createdStr, upd string
	)
	if err := scan(
		&a.ID, &a.Provider, &a.ExternalAccountID, &a.DisplayName,
		&a.School, &a.ClassName, &enabled, &a.PollIntervalMin,
		&pauseNight, &pauseH, &a.Status, &lastSyncStr, &a.LastError,
		&a.MetaJSON, &createdStr, &upd,
	); err != nil {
		return ProviderAccount{}, err
	}
	a.Enabled = enabled != 0
	a.PauseNight = pauseNight != 0
	a.PauseHolidays = pauseH != 0
	if t, err := parseStoredTime(lastSyncStr); err == nil {
		a.LastSyncAt = t
	}
	if t, err := parseStoredTime(createdStr); err == nil {
		a.CreatedAt = t
	}
	if t, err := parseStoredTime(upd); err == nil {
		a.UpdatedAt = t
	}
	return a, nil
}

const providerAccountCols = `id, provider, external_account_id, display_name, school, class_name, enabled, poll_interval_min, pause_night, pause_holidays, status, last_sync_at, last_error, meta_json, created_at, updated_at`

func (s *SQLiteStore) ListProviderAccounts() ([]ProviderAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ProviderAccount
	err := s.withReadTxLocked(func(tx *connTx) error {
		rows, err := tx.Query(`SELECT ` + providerAccountCols + ` FROM provider_accounts ORDER BY id ASC`)
		if err != nil {
			return err
		}
		defer rows.Close()
		out = nil
		for rows.Next() {
			a, sErr := scanProviderAccount(rows.Scan)
			if sErr != nil {
				return sErr
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, classifySQLiteErr(err)
	}
	return out, nil
}

func (s *SQLiteStore) GetProviderAccount(id int64) (ProviderAccount, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var (
		out   ProviderAccount
		found bool
	)
	err := s.withReadTxLocked(func(tx *connTx) error {
		a, sErr := scanProviderAccount(tx.QueryRow(`SELECT `+providerAccountCols+` FROM provider_accounts WHERE id = ?`, id).Scan)
		if sErr == sql.ErrNoRows {
			return nil
		}
		if sErr != nil {
			return sErr
		}
		out = a
		found = true
		return nil
	})
	if err != nil {
		return ProviderAccount{}, false, classifySQLiteErr(err)
	}
	return out, found, nil
}

func (s *SQLiteStore) UpsertProviderAccount(a ProviderAccount) (ProviderAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return ProviderAccount{}, fmt.Errorf("cannot modify provider_accounts on read-only SQLite store")
	}
	a.Provider = strings.ToLower(strings.TrimSpace(a.Provider))
	a.ExternalAccountID = strings.TrimSpace(a.ExternalAccountID)
	a.DisplayName = strings.TrimSpace(a.DisplayName)
	a.School = strings.TrimSpace(a.School)
	a.ClassName = strings.TrimSpace(a.ClassName)
	if a.PollIntervalMin <= 0 {
		a.PollIntervalMin = 30
	}
	if a.Status == "" {
		a.Status = "connected"
	}
	if strings.TrimSpace(a.MetaJSON) == "" {
		a.MetaJSON = "{}"
	}
	now := time.Now().UTC()
	if a.CreatedAt.IsZero() {
		a.CreatedAt = now
	}
	a.UpdatedAt = now
	lastSyncStr := ""
	if !a.LastSyncAt.IsZero() {
		lastSyncStr = a.LastSyncAt.UTC().Format(time.RFC3339Nano)
	}

	err := s.withImmediateTxLocked(func(tx *connTx) error {
		if a.ID > 0 {
			res, err := tx.Exec(`
				UPDATE provider_accounts SET
					provider = ?, external_account_id = ?, display_name = ?, school = ?, class_name = ?,
					enabled = ?, poll_interval_min = ?, pause_night = ?, pause_holidays = ?,
					status = ?, last_sync_at = ?, last_error = ?, meta_json = ?, updated_at = ?
				WHERE id = ?`,
				a.Provider, a.ExternalAccountID, a.DisplayName, a.School, a.ClassName,
				boolToInt(a.Enabled), a.PollIntervalMin, boolToInt(a.PauseNight), boolToInt(a.PauseHolidays),
				a.Status, lastSyncStr, a.LastError, a.MetaJSON, a.UpdatedAt.Format(time.RFC3339Nano),
				a.ID,
			)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				return nil
			}
		}

		// Upsert by (provider, external_account_id)
		var existingID int64
		qErr := tx.QueryRow(`SELECT id FROM provider_accounts WHERE provider = ? AND external_account_id = ?`, a.Provider, a.ExternalAccountID).Scan(&existingID)
		if qErr == nil && existingID > 0 {
			a.ID = existingID
			_, err := tx.Exec(`
				UPDATE provider_accounts SET
					display_name = ?, school = ?, class_name = ?,
					enabled = ?, poll_interval_min = ?, pause_night = ?, pause_holidays = ?,
					status = ?, last_sync_at = ?, last_error = ?, meta_json = ?, updated_at = ?
				WHERE id = ?`,
				a.DisplayName, a.School, a.ClassName,
				boolToInt(a.Enabled), a.PollIntervalMin, boolToInt(a.PauseNight), boolToInt(a.PauseHolidays),
				a.Status, lastSyncStr, a.LastError, a.MetaJSON, a.UpdatedAt.Format(time.RFC3339Nano),
				existingID,
			)
			return err
		}
		if qErr != nil && qErr != sql.ErrNoRows {
			return qErr
		}

		res, err := tx.Exec(`
			INSERT INTO provider_accounts(
				provider, external_account_id, display_name, school, class_name,
				enabled, poll_interval_min, pause_night, pause_holidays,
				status, last_sync_at, last_error, meta_json, created_at, updated_at
			) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			a.Provider, a.ExternalAccountID, a.DisplayName, a.School, a.ClassName,
			boolToInt(a.Enabled), a.PollIntervalMin, boolToInt(a.PauseNight), boolToInt(a.PauseHolidays),
			a.Status, lastSyncStr, a.LastError, a.MetaJSON,
			a.CreatedAt.Format(time.RFC3339Nano), a.UpdatedAt.Format(time.RFC3339Nano),
		)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		a.ID = id
		return nil
	})
	if err != nil {
		return ProviderAccount{}, classifySQLiteErr(err)
	}
	return a, nil
}

func (s *SQLiteStore) DeleteProviderAccount(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return fmt.Errorf("cannot delete provider_accounts on read-only SQLite store")
	}
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		if _, err := tx.Exec(`DELETE FROM external_links WHERE account_id = ?`, id); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM provider_accounts WHERE id = ?`, id)
		return err
	})
	return classifySQLiteErr(err)
}

func (s *SQLiteStore) ListExternalLinks(provider string, accountID int64, entityType string) ([]ExternalLink, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ExternalLink
	err := s.withReadTxLocked(func(tx *connTx) error {
		var err error
		out, err = listExternalLinksTx(tx, provider, accountID, entityType)
		return err
	})
	if err != nil {
		return nil, classifySQLiteErr(err)
	}
	return out, nil
}

func listExternalLinksTx(tx *connTx, provider string, accountID int64, entityType string) ([]ExternalLink, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	entityType = strings.ToLower(strings.TrimSpace(entityType))
	var (
		rows *sql.Rows
		err  error
	)
	if entityType != "" {
		rows, err = tx.Query(`SELECT provider, account_id, entity_type, external_id, local_id, content_hash, synced_at FROM external_links WHERE provider = ? AND account_id = ? AND entity_type = ?`, provider, accountID, entityType)
	} else {
		rows, err = tx.Query(`SELECT provider, account_id, entity_type, external_id, local_id, content_hash, synced_at FROM external_links WHERE provider = ? AND account_id = ?`, provider, accountID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExternalLink
	for rows.Next() {
		var (
			l         ExternalLink
			syncedStr string
		)
		if err := rows.Scan(&l.Provider, &l.AccountID, &l.EntityType, &l.ExternalID, &l.LocalID, &l.ContentHash, &syncedStr); err != nil {
			return nil, err
		}
		if t, err := parseStoredTime(syncedStr); err == nil {
			l.SyncedAt = t
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetExternalLink(provider string, accountID int64, entityType, externalID string) (ExternalLink, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var (
		out   ExternalLink
		found bool
	)
	err := s.withReadTxLocked(func(tx *connTx) error {
		var syncedStr string
		err := tx.QueryRow(
			`SELECT provider, account_id, entity_type, external_id, local_id, content_hash, synced_at FROM external_links WHERE provider = ? AND account_id = ? AND entity_type = ? AND external_id = ?`,
			strings.ToLower(strings.TrimSpace(provider)), accountID, strings.ToLower(strings.TrimSpace(entityType)), externalID,
		).Scan(&out.Provider, &out.AccountID, &out.EntityType, &out.ExternalID, &out.LocalID, &out.ContentHash, &syncedStr)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		if t, tErr := parseStoredTime(syncedStr); tErr == nil {
			out.SyncedAt = t
		}
		found = true
		return nil
	})
	if err != nil {
		return ExternalLink{}, false, classifySQLiteErr(err)
	}
	return out, found, nil
}

func (s *SQLiteStore) UpsertExternalLink(l ExternalLink) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return fmt.Errorf("cannot write external_links on read-only SQLite store")
	}
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		return upsertExternalLinkTx(tx, l)
	})
	return classifySQLiteErr(err)
}

func upsertExternalLinkTx(tx *connTx, l ExternalLink) error {
	synced := l.SyncedAt
	if synced.IsZero() {
		synced = time.Now().UTC()
	}
	_, err := tx.Exec(`
		INSERT INTO external_links(provider, account_id, entity_type, external_id, local_id, content_hash, synced_at)
		VALUES(?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(provider, account_id, entity_type, external_id) DO UPDATE SET
			local_id = excluded.local_id,
			content_hash = excluded.content_hash,
			synced_at = excluded.synced_at`,
		strings.ToLower(strings.TrimSpace(l.Provider)),
		l.AccountID,
		strings.ToLower(strings.TrimSpace(l.EntityType)),
		l.ExternalID,
		l.LocalID,
		l.ContentHash,
		synced.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *SQLiteStore) DeleteExternalLink(provider string, accountID int64, entityType, externalID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return fmt.Errorf("cannot delete external_links on read-only SQLite store")
	}
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		_, err := tx.Exec(
			`DELETE FROM external_links WHERE provider = ? AND account_id = ? AND entity_type = ? AND external_id = ?`,
			strings.ToLower(strings.TrimSpace(provider)), accountID, strings.ToLower(strings.TrimSpace(entityType)), externalID,
		)
		return err
	})
	return classifySQLiteErr(err)
}

// ApplyProviderSync executes the diary merge, [SYNC] undo_log snapshot, external_links mutations,
// and provider_accounts status update atomically inside a single BEGIN IMMEDIATE transaction.
func (s *SQLiteStore) ApplyProviderSync(accountID int64, origin, label string, fn func(d *domain.Diary, links []ExternalLink) (SyncLinkPlan, error)) (*domain.Diary, error) {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		origin = domain.OriginSync
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return nil, fmt.Errorf("cannot apply provider sync on read-only SQLite store")
	}

	var (
		result       *domain.Diary
		committedRev int64
		wroteDiary   bool
	)
	err := s.withImmediateTxLocked(func(tx *connTx) error {
		now := time.Now()
		acct, sErr := scanProviderAccount(tx.QueryRow(`SELECT `+providerAccountCols+` FROM provider_accounts WHERE id = ?`, accountID).Scan)
		if sErr != nil {
			if sErr == sql.ErrNoRows {
				return fmt.Errorf("provider account %d not found", accountID)
			}
			return sErr
		}

		links, err := listExternalLinksTx(tx, acct.Provider, accountID, "")
		if err != nil {
			return err
		}

		var dbRev int64
		revErr := tx.QueryRow(`SELECT diary_revision FROM config WHERE id = 1`).Scan(&dbRev)
		if revErr != nil && revErr != sql.ErrNoRows {
			return revErr
		}
		var base, prev *domain.Diary
		var existed bool
		if revErr == nil && s.lastSaved != nil && s.hasDiaryRev && dbRev == s.lastDiaryRev && dbRev > 0 {
			base = s.lastSaved.Clone()
			prev = s.lastSaved
			existed = true
		} else {
			loaded, beforeNorm, loadedRev, found, loadErr := loadDiaryTx(tx, now)
			if loadErr != nil {
				return loadErr
			}
			if !found {
				base = s.newCleanDiary(now)
				prev = &domain.Diary{}
				dbRev = 0
			} else {
				base = loaded
				prev = beforeNorm
				dbRev = loadedRev
				existed = true
			}
		}

		var undoSnap *domain.Diary
		if existed {
			undoSnap = base.Clone()
		}

		plan, err := fn(base, links)
		if err != nil {
			return err
		}
		if plan.DryRun {
			result = base
			return nil
		}

		base.SchemaVersion = domain.CurrentSchemaVersion
		base.UpdatedAt = now
		base.EnsureSyncUIDs()
		diff := domain.DiaryDiff{}
		if undoSnap != nil {
			diff = domain.DiffDiaries(base, undoSnap)
		}

		if !diff.IsEmpty() || !existed {
			newRev := dbRev + 1
			if newRev < 1 {
				newRev = 1
			}
			if undoSnap != nil && !plan.SkipUndo && !diff.IsEmpty() {
				blob, gzErr := CompressDiaryGzip(undoSnap)
				if gzErr != nil {
					return gzErr
				}
				if err := pushUndoBlobTx(tx, origin, strings.TrimSpace(label), diff, blob, now); err != nil {
					return err
				}
			}
			if err := saveConfigTx(tx, base, newRev); err != nil {
				return err
			}
			if err := syncAllTablesTx(tx, prev, base); err != nil {
				return err
			}
			committedRev = newRev
			wroteDiary = true
		}

		for _, del := range plan.Deletes {
			if _, err := tx.Exec(
				`DELETE FROM external_links WHERE provider = ? AND account_id = ? AND entity_type = ? AND external_id = ?`,
				acct.Provider, accountID, strings.ToLower(strings.TrimSpace(del.EntityType)), del.ExternalID,
			); err != nil {
				return err
			}
		}
		for _, up := range plan.Upserts {
			up.Provider = acct.Provider
			up.AccountID = accountID
			if err := upsertExternalLinkTx(tx, up); err != nil {
				return err
			}
		}

		status := plan.Status
		if status == "" {
			status = "connected"
		}
		lastSyncStr := ""
		if !plan.LastSyncAt.IsZero() {
			lastSyncStr = plan.LastSyncAt.UTC().Format(time.RFC3339Nano)
		} else if !acct.LastSyncAt.IsZero() {
			lastSyncStr = acct.LastSyncAt.UTC().Format(time.RFC3339Nano)
		}
		metaJSON := acct.MetaJSON
		if plan.HasMetaJSON {
			metaJSON = plan.MetaJSON
		}
		if _, err := tx.Exec(`
			UPDATE provider_accounts SET status = ?, last_sync_at = ?, last_error = ?, meta_json = ?, updated_at = ? WHERE id = ?`,
			status, lastSyncStr, plan.LastError, metaJSON, now.UTC().Format(time.RFC3339Nano), accountID,
		); err != nil {
			return err
		}

		result = base
		return nil
	})
	if err != nil {
		return nil, classifySQLiteErr(err)
	}
	if wroteDiary {
		s.lastSaved = result.Clone()
		s.lastDiaryRev = committedRev
		s.hasDiaryRev = true
	}
	return result.Clone(), nil
}
