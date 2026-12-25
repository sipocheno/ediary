package storage

import (
	"fmt"
	"sync"
	"time"

	"ediary/internal/domain"
)

// SwitchableStore wraps a live Store (and optional ProviderStore / UndoStore / BotStore)
// so desktop and web sessions can switch between isolated profile databases at runtime
// without restarting the application.
type SwitchableStore struct {
	mu    sync.RWMutex
	inner Store
}

var (
	_ Store         = (*SwitchableStore)(nil)
	_ ProviderStore = (*SwitchableStore)(nil)
	_ UndoStore     = (*SwitchableStore)(nil)
	_ BotStore      = (*SwitchableStore)(nil)
)

// NewSwitchableStore wraps initial as the active backing store.
func NewSwitchableStore(initial Store) *SwitchableStore {
	return &SwitchableStore{inner: initial}
}

// Inner returns the currently active backing store.
func (s *SwitchableStore) Inner() Store {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.inner
}

// Switch replaces the active backing store and closes the previous one.
func (s *SwitchableStore) Switch(next Store) error {
	if next == nil {
		return fmt.Errorf("cannot switch to nil store")
	}
	s.mu.Lock()
	prev := s.inner
	s.inner = next
	s.mu.Unlock()
	if prev != nil && prev != next {
		return prev.Close()
	}
	return nil
}

func (s *SwitchableStore) activeStore() (Store, error) {
	s.mu.RLock()
	st := s.inner
	s.mu.RUnlock()
	if st == nil {
		return nil, fmt.Errorf("store is closed")
	}
	return st, nil
}

func (s *SwitchableStore) Load() (*domain.Diary, error) {
	st, err := s.activeStore()
	if err != nil {
		return nil, err
	}
	return st.Load()
}

func (s *SwitchableStore) Save(d *domain.Diary) error {
	st, err := s.activeStore()
	if err != nil {
		return err
	}
	return st.Save(d)
}

func (s *SwitchableStore) Update(fn func(*domain.Diary) error) (*domain.Diary, error) {
	st, err := s.activeStore()
	if err != nil {
		return nil, err
	}
	return st.Update(fn)
}

func (s *SwitchableStore) UpdateWithMeta(origin, label string, fn func(*domain.Diary) error) (*domain.Diary, error) {
	st, err := s.activeStore()
	if err != nil {
		return nil, err
	}
	return st.UpdateWithMeta(origin, label, fn)
}

func (s *SwitchableStore) UpdateLabeled(origin string, fn func(*domain.Diary) (string, error)) (*domain.Diary, error) {
	st, err := s.activeStore()
	if err != nil {
		return nil, err
	}
	return st.UpdateLabeled(origin, fn)
}

func (s *SwitchableStore) DiaryRevision() (int64, error) {
	st, err := s.activeStore()
	if err != nil {
		return 0, err
	}
	return st.DiaryRevision()
}

func (s *SwitchableStore) Reload() (*domain.Diary, int64, error) {
	st, err := s.activeStore()
	if err != nil {
		return nil, 0, err
	}
	return st.Reload()
}

func (s *SwitchableStore) Backup() (string, error) {
	st, err := s.activeStore()
	if err != nil {
		return "", err
	}
	return st.Backup()
}

func (s *SwitchableStore) Path() string {
	s.mu.RLock()
	st := s.inner
	s.mu.RUnlock()
	if st == nil {
		return ""
	}
	return st.Path()
}

func (s *SwitchableStore) Kind() string {
	s.mu.RLock()
	st := s.inner
	s.mu.RUnlock()
	if st == nil {
		return ""
	}
	return st.Kind()
}

func (s *SwitchableStore) Close() error {
	s.mu.Lock()
	st := s.inner
	s.inner = nil
	s.mu.Unlock()
	if st != nil {
		return st.Close()
	}
	return nil
}

// ── UndoStore delegation ──

func (s *SwitchableStore) undoInner() (UndoStore, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	us, ok := s.inner.(UndoStore)
	if !ok {
		return nil, fmt.Errorf("active store does not support undo log")
	}
	return us, nil
}

func (s *SwitchableStore) UndoCount() (int, error) {
	us, err := s.undoInner()
	if err != nil {
		return 0, err
	}
	return us.UndoCount()
}

func (s *SwitchableStore) ListUndoMeta(limit int) ([]domain.UndoMeta, error) {
	us, err := s.undoInner()
	if err != nil {
		return nil, err
	}
	return us.ListUndoMeta(limit)
}

func (s *SwitchableStore) ListUndoLog(limit int) ([]domain.UndoRecord, error) {
	us, err := s.undoInner()
	if err != nil {
		return nil, err
	}
	return us.ListUndoLog(limit)
}

func (s *SwitchableStore) PushUndo(origin, label string, diff domain.DiaryDiff, snapshot *domain.Diary, createdAt time.Time) error {
	us, err := s.undoInner()
	if err != nil {
		return err
	}
	return us.PushUndo(origin, label, diff, snapshot, createdAt)
}

func (s *SwitchableStore) RestoreUndo(opts RestoreUndoOptions) (RestoreUndoResult, error) {
	us, err := s.undoInner()
	if err != nil {
		return RestoreUndoResult{}, err
	}
	return us.RestoreUndo(opts)
}

func (s *SwitchableStore) ClearUndoLog() error {
	us, err := s.undoInner()
	if err != nil {
		return err
	}
	return us.ClearUndoLog()
}

// ── BotStore delegation ──

func (s *SwitchableStore) botInner() (BotStore, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	bs, ok := s.inner.(BotStore)
	if !ok {
		return nil, fmt.Errorf("active store does not support bot state")
	}
	return bs, nil
}

func (s *SwitchableStore) ListBotUsers() ([]BotUser, error) {
	bs, err := s.botInner()
	if err != nil {
		return nil, err
	}
	return bs.ListBotUsers()
}

func (s *SwitchableStore) UpsertBotUser(u BotUser) error {
	bs, err := s.botInner()
	if err != nil {
		return err
	}
	return bs.UpsertBotUser(u)
}

func (s *SwitchableStore) DeleteBotUser(userID int64) error {
	bs, err := s.botInner()
	if err != nil {
		return err
	}
	return bs.DeleteBotUser(userID)
}

func (s *SwitchableStore) ClearBotUsers() error {
	bs, err := s.botInner()
	if err != nil {
		return err
	}
	return bs.ClearBotUsers()
}

func (s *SwitchableStore) GetBotState(key string) (string, error) {
	bs, err := s.botInner()
	if err != nil {
		return "", err
	}
	return bs.GetBotState(key)
}

func (s *SwitchableStore) SetBotState(key, value string) error {
	bs, err := s.botInner()
	if err != nil {
		return err
	}
	return bs.SetBotState(key, value)
}

func (s *SwitchableStore) DataVersion() (int64, error) {
	bs, err := s.botInner()
	if err != nil {
		return 0, err
	}
	return bs.DataVersion()
}

// ── ProviderStore delegation ──

func (s *SwitchableStore) provInner() (ProviderStore, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ps, ok := s.inner.(ProviderStore)
	if !ok {
		return nil, fmt.Errorf("active store does not support provider sync")
	}
	return ps, nil
}

func (s *SwitchableStore) ListProviderAccounts() ([]ProviderAccount, error) {
	ps, err := s.provInner()
	if err != nil {
		return nil, err
	}
	return ps.ListProviderAccounts()
}

func (s *SwitchableStore) GetProviderAccount(id int64) (ProviderAccount, bool, error) {
	ps, err := s.provInner()
	if err != nil {
		return ProviderAccount{}, false, err
	}
	return ps.GetProviderAccount(id)
}

func (s *SwitchableStore) UpsertProviderAccount(a ProviderAccount) (ProviderAccount, error) {
	ps, err := s.provInner()
	if err != nil {
		return ProviderAccount{}, err
	}
	return ps.UpsertProviderAccount(a)
}

func (s *SwitchableStore) DeleteProviderAccount(id int64) error {
	ps, err := s.provInner()
	if err != nil {
		return err
	}
	return ps.DeleteProviderAccount(id)
}

func (s *SwitchableStore) ListExternalLinks(provider string, accountID int64, entityType string) ([]ExternalLink, error) {
	ps, err := s.provInner()
	if err != nil {
		return nil, err
	}
	return ps.ListExternalLinks(provider, accountID, entityType)
}

func (s *SwitchableStore) GetExternalLink(provider string, accountID int64, entityType, externalID string) (ExternalLink, bool, error) {
	ps, err := s.provInner()
	if err != nil {
		return ExternalLink{}, false, err
	}
	return ps.GetExternalLink(provider, accountID, entityType, externalID)
}

func (s *SwitchableStore) UpsertExternalLink(l ExternalLink) error {
	ps, err := s.provInner()
	if err != nil {
		return err
	}
	return ps.UpsertExternalLink(l)
}

func (s *SwitchableStore) DeleteExternalLink(provider string, accountID int64, entityType, externalID string) error {
	ps, err := s.provInner()
	if err != nil {
		return err
	}
	return ps.DeleteExternalLink(provider, accountID, entityType, externalID)
}

func (s *SwitchableStore) ApplyProviderSync(accountID int64, origin, label string, fn func(d *domain.Diary, links []ExternalLink) (SyncLinkPlan, error)) (*domain.Diary, error) {
	ps, err := s.provInner()
	if err != nil {
		return nil, err
	}
	return ps.ApplyProviderSync(accountID, origin, label, fn)
}
