package bot

import (
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"sync"
	"time"

	"ediary/internal/storage"
)

const (
	pairCodeTTL         = 10 * time.Minute
	pairMaxFailedTries  = 5
	pairNumericSpaceMax = 1_000_000
)

type pairResult int

const (
	pairResultInactive pairResult = iota
	pairResultOK
	pairResultInvalid
	pairResultExpired
	pairResultLocked
)

type authorizer struct {
	mu             sync.Mutex
	store          storage.BotStore
	staticAllowed  []int64
	pairedUsers    map[int64]storage.BotUser
	lastDataVer    int64
	hasDataVer     bool
	nowFn          func() time.Time
	pairCode       string
	pairExpiresAt  time.Time
	pairFailedLeft int
	pairActive     bool
}

func newAuthorizer(store storage.BotStore, allowedUserIDs []int64, nowFn func() time.Time) (*authorizer, error) {
	if nowFn == nil {
		nowFn = time.Now
	}
	a := &authorizer{
		store:         store,
		staticAllowed: slices.Clone(allowedUserIDs),
		pairedUsers:   make(map[int64]storage.BotUser),
		nowFn:         nowFn,
	}
	if err := a.reloadPairedLocked(); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *authorizer) reloadPairedLocked() error {
	users, err := a.store.ListBotUsers()
	if err != nil {
		return err
	}
	clear(a.pairedUsers)
	for _, u := range users {
		a.pairedUsers[u.UserID] = u
	}
	if dv, dvErr := a.store.DataVersion(); dvErr == nil {
		a.lastDataVer = dv
		a.hasDataVer = true
	}
	return nil
}

// refreshIfExternalChangeLocked checks SQLite PRAGMA data_version so CLI `-bot-unpair`
// takes effect immediately in a running bot daemon without requiring a restart (Bug #17 fix).
func (a *authorizer) refreshIfExternalChangeLocked() {
	dv, err := a.store.DataVersion()
	if err != nil {
		return
	}
	if !a.hasDataVer || dv != a.lastDataVer {
		_ = a.reloadPairedLocked()
	}
}

func (a *authorizer) hasAnyAuthorizedLocked() bool {
	return len(a.staticAllowed) > 0 || len(a.pairedUsers) > 0
}

// NeedsPairing reports whether no authorized user exists yet.
func (a *authorizer) NeedsPairing() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refreshIfExternalChangeLocked()
	return !a.hasAnyAuthorizedLocked()
}

// GeneratePairCode generates a cryptographically random 6-digit XXX-XXX code with 10m TTL.
func (a *authorizer) GeneratePairCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(pairNumericSpaceMax))
	if err != nil {
		return "", fmt.Errorf("generate pairing code: %w", err)
	}
	raw := fmt.Sprintf("%06d", n.Int64())
	formatted := raw[:3] + "-" + raw[3:]

	a.mu.Lock()
	defer a.mu.Unlock()
	a.pairCode = formatted
	a.pairExpiresAt = a.nowFn().Add(pairCodeTTL)
	a.pairFailedLeft = pairMaxFailedTries
	a.pairActive = true
	return formatted, nil
}

// IsStaticAllowed reports whether userID is statically authorized via config.json allowed_user_ids.
func (a *authorizer) IsStaticAllowed(userID int64) bool {
	if userID <= 0 {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Contains(a.staticAllowed, userID)
}

// IsAuthorized reports whether userID is allowed either via config or live SQLite bot_users.
func (a *authorizer) IsAuthorized(userID int64) bool {
	if userID <= 0 {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if slices.Contains(a.staticAllowed, userID) {
		return true
	}
	a.refreshIfExternalChangeLocked()
	_, ok := a.pairedUsers[userID]
	return ok
}

// HasActivePairFlow reports whether an active one-time pairing code is currently awaiting verification.
func (a *authorizer) HasActivePairFlow() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.pairActive
}

func normalizePairCode(raw string) string {
	s := strings.TrimSpace(raw)
	digits := strings.ReplaceAll(strings.ReplaceAll(s, "-", ""), " ", "")
	if len(digits) == 6 {
		return digits[:3] + "-" + digits[3:]
	}
	return s
}

// VerifyAndPair checks candidate against the active one-time code using constant-time comparison.
func (a *authorizer) VerifyAndPair(user User, chatID int64, candidate string) (pairResult, int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if !a.pairActive {
		return pairResultInactive, 0, nil
	}

	now := a.nowFn()
	if now.After(a.pairExpiresAt) {
		a.pairActive = false
		a.pairCode = ""
		return pairResultExpired, 0, nil
	}

	norm := normalizePairCode(candidate)
	match := len(norm) == len(a.pairCode) &&
		subtle.ConstantTimeCompare([]byte(norm), []byte(a.pairCode)) == 1
	if !match {
		a.pairFailedLeft--
		if a.pairFailedLeft <= 0 {
			a.pairActive = false
			a.pairCode = ""
			return pairResultLocked, 0, nil
		}
		return pairResultInvalid, a.pairFailedLeft, nil
	}

	bu := storage.BotUser{
		UserID:    user.ID,
		ChatID:    chatID,
		Username:  user.Username,
		FirstName: user.FirstName,
		PairedAt:  now,
	}
	if err := a.store.UpsertBotUser(bu); err != nil {
		return pairResultInactive, 0, err
	}
	a.pairedUsers[user.ID] = bu
	if dv, dvErr := a.store.DataVersion(); dvErr == nil {
		a.lastDataVer = dv
		a.hasDataVer = true
	}
	a.pairActive = false
	a.pairCode = ""
	return pairResultOK, 0, nil
}

// EnsureChatRecorded records chatID for a statically allowed user in a private chat
// so scheduled reminders are never routed into group chats.
func (a *authorizer) EnsureChatRecorded(user User, chatID int64, chatType string) {
	if user.ID <= 0 || chatID == 0 {
		return
	}
	if chatType != "" && !strings.EqualFold(chatType, "private") {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refreshIfExternalChangeLocked()
	if existing, ok := a.pairedUsers[user.ID]; ok && existing.ChatID == chatID {
		return
	}
	if !slices.Contains(a.staticAllowed, user.ID) {
		return
	}
	bu := storage.BotUser{
		UserID:    user.ID,
		ChatID:    chatID,
		Username:  user.Username,
		FirstName: user.FirstName,
		PairedAt:  a.nowFn(),
	}
	if err := a.store.UpsertBotUser(bu); err == nil {
		a.pairedUsers[user.ID] = bu
		if dv, dvErr := a.store.DataVersion(); dvErr == nil {
			a.lastDataVer = dv
			a.hasDataVer = true
		}
	}
}

// Unpair removes userID from bot_users.
func (a *authorizer) Unpair(userID int64) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.store.DeleteBotUser(userID); err != nil {
		return err
	}
	delete(a.pairedUsers, userID)
	if dv, dvErr := a.store.DataVersion(); dvErr == nil {
		a.lastDataVer = dv
		a.hasDataVer = true
	}
	return nil
}

// PairedChats returns all currently paired BotUser records for reminder delivery.
func (a *authorizer) PairedChats() []storage.BotUser {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refreshIfExternalChangeLocked()
	out := make([]storage.BotUser, 0, len(a.pairedUsers))
	for _, u := range a.pairedUsers {
		out = append(out, u)
	}
	return out
}
