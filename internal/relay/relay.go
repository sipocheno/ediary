package relay

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	MaxFrameBytes   = 16 << 20 // 16 MiB encrypted delta cap
	PairingTTL      = 5 * time.Minute
	MaxPairAttempts = 5
)

var (
	ErrRateLimited = errors.New("too many attempts; pairing slot burned")
	ErrNotFound    = errors.New("not found")
)

// DeltaFrame is an opaque zero-knowledge encrypted sync frame stored by the relay.
type DeltaFrame struct {
	Seq       int64  `json:"seq"`
	VaultID   string `json:"vault_id"`
	NonceB64  string `json:"nonce_b64"`
	DataB64   string `json:"data_b64"`
	CreatedAt string `json:"created_at"`
}

// PairingSlot holds a short-lived, rate-limited encrypted pairing bundle.
type PairingSlot struct {
	CodeHash   []byte    `json:"code_hash"`
	SaltB64    string    `json:"salt_b64"`
	Envelope   string    `json:"envelope"` // client-side AES-256-GCM encrypted {vault_id, sync_key}
	ExpiresAt  time.Time `json:"expires_at"`
	Attempts   int       `json:"attempts"`
	SlotID     string    `json:"slot_id"`
	Burned     bool      `json:"burned,omitzero"`
	CreatedAt  time.Time `json:"created_at"`
	CreatorKey string    `json:"-"`
}

// Server implements a zero-knowledge blind E2EE relay for PC <-> Android ediary sync.
type Server struct {
	mu       sync.Mutex
	dataDir  string
	vaults   map[string][]DeltaFrame
	pairings map[string]*PairingSlot // keyed by 6-digit code
	ipFails  map[string]ipLimiter
	nowFn    func() time.Time
	mux      *http.ServeMux
}

type ipLimiter struct {
	count int
	reset time.Time
}

// NewServer creates a blind E2EE relay backed by memory (or persisted under dataDir when non-empty).
func NewServer(dataDir string) *Server {
	s := &Server{
		dataDir:  strings.TrimSpace(dataDir),
		vaults:   make(map[string][]DeltaFrame),
		pairings: make(map[string]*PairingSlot),
		ipFails:  make(map[string]ipLimiter),
		nowFn:    time.Now,
		mux:      http.NewServeMux(),
	}
	if s.dataDir != "" {
		_ = os.MkdirAll(s.dataDir, 0o700)
		s.loadPersistedVaults()
	}
	s.registerRoutes()
	return s
}

func (s *Server) loadPersistedVaults() {
	entries, err := os.ReadDir(s.dataDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !validVaultID(e.Name()) {
			continue
		}
		vdir := filepath.Join(s.dataDir, e.Name())
		files, err := os.ReadDir(vdir)
		if err != nil {
			continue
		}
		var frames []DeltaFrame
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			raw, rErr := os.ReadFile(filepath.Join(vdir, f.Name()))
			if rErr != nil {
				continue
			}
			var df DeltaFrame
			if json.Unmarshal(raw, &df) == nil && df.VaultID == e.Name() && df.Seq > 0 {
				frames = append(frames, df)
			}
		}
		if len(frames) > 0 {
			sort.Slice(frames, func(i, j int) bool { return frames[i].Seq < frames[j].Seq })
			s.vaults[e.Name()] = frames
		}
	}
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	s.mux.HandleFunc("POST /v1/pair/create", s.handlePairCreate)
	s.mux.HandleFunc("POST /v1/pair/claim", s.handlePairClaim)
	s.mux.HandleFunc("GET /v1/vault/{vault_id}/head", s.handleVaultHead)
	s.mux.HandleFunc("GET /v1/vault/{vault_id}/deltas", s.handleVaultDeltas)
	s.mux.HandleFunc("POST /v1/vault/{vault_id}/push", s.handleVaultPush)
}

func (s *Server) now() time.Time {
	if s.nowFn != nil {
		return s.nowFn().UTC()
	}
	return time.Now().UTC()
}

func (s *Server) checkAndBumpIPFail(ip string) bool {
	now := s.now()
	lim := s.ipFails[ip]
	if now.After(lim.reset) {
		lim = ipLimiter{count: 0, reset: now.Add(PairingTTL)}
	}
	lim.count++
	s.ipFails[ip] = lim
	return lim.count <= MaxPairAttempts*2
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		return strings.TrimSpace(r.RemoteAddr)
	}
	return host
}

// GenerateVaultCredentials creates a random 128-bit vault_id and 256-bit sync_key (hex).
func GenerateVaultCredentials() (vaultID, syncKeyHex string, err error) {
	v := make([]byte, 16)
	k := make([]byte, 32)
	if _, err := rand.Read(v); err != nil {
		return "", "", err
	}
	if _, err := rand.Read(k); err != nil {
		return "", "", err
	}
	return hex.EncodeToString(v), hex.EncodeToString(k), nil
}

// GeneratePairingCode generates a random 6-digit pairing code ("000000".."999999").
func GeneratePairingCode() (string, error) {
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	n := (uint32(buf[0])<<24 | uint32(buf[1])<<16 | uint32(buf[2])<<8 | uint32(buf[3])) % 1000000
	return fmt.Sprintf("%06d", n), nil
}

// DerivePairingKey derives a 32-byte AES-256 key from a 6-digit pairing code and salt via Argon2id.
func DerivePairingKey(code string, salt []byte) []byte {
	return argon2.IDKey([]byte(strings.TrimSpace(code)), salt, 2, 64*1024, 2, 32)
}

// EncryptFrame encrypts plaintext with AES-256-GCM using key and AAD=vaultID:seq.
func EncryptFrame(key []byte, vaultID string, seq int64, plaintext []byte) (nonceB64, dataB64 string, err error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", err
	}
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return "", "", err
	}
	aad := []byte(fmt.Sprintf("%s:%d", vaultID, seq))
	ct := gcm.Seal(nil, nonce, plaintext, aad)
	return base64.StdEncoding.EncodeToString(nonce), base64.StdEncoding.EncodeToString(ct), nil
}

// DecryptFrame decrypts an opaque DeltaFrame encrypted with EncryptFrame.
func DecryptFrame(key []byte, vaultID string, seq int64, nonceB64, dataB64 string) ([]byte, error) {
	nonce, err := base64.StdEncoding.DecodeString(nonceB64)
	if err != nil || len(nonce) != 12 {
		return nil, errors.New("invalid frame nonce")
	}
	ct, err := base64.StdEncoding.DecodeString(dataB64)
	if err != nil || len(ct) == 0 {
		return nil, errors.New("invalid frame ciphertext")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	aad := []byte(fmt.Sprintf("%s:%d", vaultID, seq))
	return gcm.Open(nil, nonce, ct, aad)
}

func (s *Server) handlePairCreate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req struct {
		Code     string `json:"code"`
		SaltB64  string `json:"salt_b64"`
		Envelope string `json:"envelope"`
	}
	if err := json.UnmarshalRead(r.Body, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	code := strings.TrimSpace(req.Code)
	if len(code) != 6 || strings.TrimSpace(req.Envelope) == "" {
		writeJSONError(w, http.StatusBadRequest, "6-digit code and encrypted envelope are required")
		return
	}
	salt, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.SaltB64))
	if err != nil || len(salt) < 8 {
		writeJSONError(w, http.StatusBadRequest, "valid salt_b64 is required")
		return
	}

	// Compute Argon2id outside s.mu to prevent blocking all relay requests.
	slotIDBytes := make([]byte, 8)
	_, _ = rand.Read(slotIDBytes)
	hash := argon2.IDKey([]byte(code), salt, 1, 16*1024, 1, 32)
	ip := clientIP(r)

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if !s.checkAndBumpIPFail(ip) {
		writeJSONError(w, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}
	// Prune expired slots and cap total active pairings.
	for k, sl := range s.pairings {
		if now.After(sl.ExpiresAt) || sl.Burned {
			delete(s.pairings, k)
		}
	}
	if _, exists := s.pairings[code]; exists {
		writeJSONError(w, http.StatusConflict, "pairing code already active")
		return
	}
	if len(s.pairings) >= 1000 {
		writeJSONError(w, http.StatusServiceUnavailable, "too many active pairing slots")
		return
	}
	s.pairings[code] = &PairingSlot{
		SlotID:    hex.EncodeToString(slotIDBytes),
		CodeHash:  hash,
		SaltB64:   req.SaltB64,
		Envelope:  req.Envelope,
		ExpiresAt: now.Add(PairingTTL),
		CreatedAt: now,
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":         true,
		"expires_at": now.Add(PairingTTL).Format(time.RFC3339),
	})
}

func (s *Server) handlePairClaim(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var req struct {
		Code string `json:"code"`
	}
	if err := json.UnmarshalRead(r.Body, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	code := strings.TrimSpace(req.Code)
	ip := clientIP(r)

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()

	if !s.checkAndBumpIPFail(ip) {
		writeJSONError(w, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}
	slot, ok := s.pairings[code]
	if !ok || slot.Burned || now.After(slot.ExpiresAt) {
		// Bump failure counter across active slots to prevent brute-forcing 6-digit codes.
		for k, sl := range s.pairings {
			if now.After(sl.ExpiresAt) || sl.Burned {
				delete(s.pairings, k)
				continue
			}
			sl.Attempts++
			if sl.Attempts >= MaxPairAttempts*10 {
				sl.Burned = true
				delete(s.pairings, k)
			}
		}
		writeJSONError(w, http.StatusNotFound, "pairing code invalid or expired")
		return
	}
	slot.Attempts++
	if slot.Attempts > MaxPairAttempts {
		slot.Burned = true
		delete(s.pairings, code)
		writeJSONError(w, http.StatusTooManyRequests, ErrRateLimited.Error())
		return
	}
	salt, _ := base64.StdEncoding.DecodeString(slot.SaltB64)
	check := argon2.IDKey([]byte(code), salt, 1, 16*1024, 1, 32)
	if subtle.ConstantTimeCompare(check, slot.CodeHash) != 1 {
		writeJSONError(w, http.StatusForbidden, "invalid pairing code")
		return
	}
	// Burn slot immediately after successful one-time claim.
	env := slot.Envelope
	saltOut := slot.SaltB64
	delete(s.pairings, code)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"salt_b64": saltOut,
		"envelope": env,
	})
}

func validVaultID(id string) bool {
	id = strings.TrimSpace(id)
	if len(id) < 16 || len(id) > 128 {
		return false
	}
	for _, c := range id {
		if !((c >= 'a' && c <= 'f') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func (s *Server) handleVaultHead(w http.ResponseWriter, r *http.Request) {
	vid := strings.ToLower(strings.TrimSpace(r.PathValue("vault_id")))
	if !validVaultID(vid) {
		writeJSONError(w, http.StatusBadRequest, "invalid vault_id")
		return
	}
	s.mu.Lock()
	frames := s.vaults[vid]
	var head int64
	var updated string
	if len(frames) > 0 {
		last := frames[len(frames)-1]
		head = last.Seq
		updated = last.CreatedAt
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"vault_id":   vid,
		"seq":        head,
		"updated_at": updated,
	})
}

func (s *Server) handleVaultDeltas(w http.ResponseWriter, r *http.Request) {
	vid := strings.ToLower(strings.TrimSpace(r.PathValue("vault_id")))
	if !validVaultID(vid) {
		writeJSONError(w, http.StatusBadRequest, "invalid vault_id")
		return
	}
	since, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("since")), 10, 64)

	s.mu.Lock()
	all := s.vaults[vid]
	out := make([]DeltaFrame, 0, len(all))
	for _, f := range all {
		if f.Seq > since {
			out = append(out, f)
		}
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"vault_id": vid,
		"deltas":   out,
	})
}

func (s *Server) handleVaultPush(w http.ResponseWriter, r *http.Request) {
	vid := strings.ToLower(strings.TrimSpace(r.PathValue("vault_id")))
	if !validVaultID(vid) {
		writeJSONError(w, http.StatusBadRequest, "invalid vault_id")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxFrameBytes)
	var req struct {
		BaseSeq  int64  `json:"base_seq"`
		NonceB64 string `json:"nonce_b64"`
		DataB64  string `json:"data_b64"`
	}
	if err := json.UnmarshalRead(r.Body, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON or payload too large")
		return
	}
	if strings.TrimSpace(req.NonceB64) == "" || strings.TrimSpace(req.DataB64) == "" {
		writeJSONError(w, http.StatusBadRequest, "nonce_b64 and data_b64 are required")
		return
	}

	s.mu.Lock()
	frames := s.vaults[vid]
	var curSeq int64
	if len(frames) > 0 {
		curSeq = frames[len(frames)-1].Seq
	}
	if req.BaseSeq != curSeq {
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":   "sequence conflict; pull newer deltas first",
			"cur_seq": curSeq,
		})
		return
	}
	nextSeq := curSeq + 1
	frame := DeltaFrame{
		Seq:       nextSeq,
		VaultID:   vid,
		NonceB64:  req.NonceB64,
		DataB64:   req.DataB64,
		CreatedAt: s.now().Format(time.RFC3339Nano),
	}
	s.vaults[vid] = append(frames, frame)
	if s.dataDir != "" {
		_ = persistVaultFrame(s.dataDir, frame)
	}
	s.mu.Unlock()

	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":  true,
		"seq": nextSeq,
	})
}

func persistVaultFrame(dir string, f DeltaFrame) error {
	if !validVaultID(f.VaultID) {
		return errors.New("invalid vault id")
	}
	vdir := filepath.Join(dir, f.VaultID)
	if err := os.MkdirAll(vdir, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	target := filepath.Join(vdir, fmt.Sprintf("%012d.json", f.Seq))
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// suppress unused import if io is referenced only in future streaming hooks
var _ = io.Discard
