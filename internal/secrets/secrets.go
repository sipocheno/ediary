package secrets

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"ediary/internal/config"
)

const (
	// ServiceName identifies ediary entries in the OS keyring.
	ServiceName = "ediary"
	// EnvNoKeyring disables OS keyring usage (forces atomic 0600 file storage).
	EnvNoKeyring = "EDIARY_NO_KEYRING"
)

// ProviderSecret holds provider authentication credentials (never written to diary.db).
type ProviderSecret struct {
	Token     string `json:"token,omitempty"`
	Cookies   string `json:"cookies,omitempty"`
	UserAgent string `json:"user_agent,omitempty"`
}

type secretFileData struct {
	Providers map[string]ProviderSecret `json:"providers,omitempty"`
	Secrets   map[string]string         `json:"secrets,omitempty"`
}

// Store abstracts secret storage across OS keyring, atomic 0600 secrets.json / config.json fallback,
// and environment variables. Keeping a resilient 0600 file copy prevents ad-hoc rebuild CDHash changes
// on macOS from silently losing the user's session token.
type Store interface {
	GetProviderToken(provider string) (token, cookies, userAgent string, source string, err error)
	SetProviderToken(provider, token, cookies, userAgent string) (backend string, err error)
	DeleteProviderToken(provider string) error
	GetSecret(key string) (string, string, error)
	SetSecret(key, value string) (string, error)
	DeleteSecret(key string) error
}

// DefaultStore uses the OS keyring + resilient atomic 0600 secrets.json fallback + env var overrides.
type DefaultStore struct {
	mu          sync.Mutex
	service     string
	configPath  string
	secretsPath string
	disableRing bool
	encKey      []byte
	encSalt     []byte
	locked      bool
	cached      secretFileData
	hasCached   bool
	keyringGet  func(service, user string) (string, error)
	keyringSet  func(service, user, val string) error
	keyringDel  func(service, user string) error
	envLookup   func(key string) string
}

// NewDefault creates a Store backed by the OS keyring (unless EDIARY_NO_KEYRING=1)
// and an atomic 0600 secrets.json file alongside configPath.
func NewDefault(configPath string) *DefaultStore {
	if strings.TrimSpace(configPath) == "" {
		configPath = config.FilePath()
	}
	secretsPath := ""
	if configPath != "" {
		secretsPath = filepath.Join(filepath.Dir(configPath), "secrets.json")
	}
	disable := strings.TrimSpace(os.Getenv(EnvNoKeyring)) == "1" ||
		strings.EqualFold(strings.TrimSpace(os.Getenv(EnvNoKeyring)), "true")
	s := &DefaultStore{
		service:     ServiceName,
		configPath:  configPath,
		secretsPath: secretsPath,
		disableRing: disable,
		keyringGet:  platformKeyringGet,
		keyringSet:  platformKeyringSet,
		keyringDel:  platformKeyringDelete,
		envLookup:   os.Getenv,
	}
	if secretsPath != "" {
		if raw, err := os.ReadFile(secretsPath); err == nil && isEncryptedEnvelope(raw) {
			s.locked = true
		}
	}
	return s
}

// IsEncryptedOnDisk reports whether secrets.json currently holds an encrypted Argon2id/AES-256-GCM envelope.
func (s *DefaultStore) IsEncryptedOnDisk() bool {
	if s.secretsPath == "" {
		return false
	}
	raw, err := os.ReadFile(s.secretsPath)
	if err != nil {
		return false
	}
	return isEncryptedEnvelope(raw)
}

// IsLocked reports whether secrets.json is encrypted and waiting for UnlockWithPIN.
func (s *DefaultStore) IsLocked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.locked
}

// EnableEncryption encrypts existing plaintext secrets.json using Argon2id + AES-256-GCM derived from pin
// and clears duplicate secret fields from config.json.
func (s *DefaultStore) EnableEncryption(pin string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data := s.loadSecretFileUnsafe()
	// Also fold in any legacy secrets stored in config.json and scrub config.json.
	cfg := s.loadConfig()
	cfgChanged := false
	if cfg.Telegram.Token != "" {
		if data.Secrets == nil {
			data.Secrets = make(map[string]string)
		}
		if data.Secrets["telegram_token"] == "" {
			data.Secrets["telegram_token"] = cfg.Telegram.Token
		}
		cfg.Telegram.Token = ""
		cfgChanged = true
	}
	if cfg.Web.Token != "" {
		if data.Secrets == nil {
			data.Secrets = make(map[string]string)
		}
		if data.Secrets["web_token"] == "" {
			data.Secrets["web_token"] = cfg.Web.Token
		}
		cfg.Web.Token = ""
		cfgChanged = true
	}
	if cfg.Web.CalendarToken != "" {
		if data.Secrets == nil {
			data.Secrets = make(map[string]string)
		}
		if data.Secrets["calendar_token"] == "" {
			data.Secrets["calendar_token"] = cfg.Web.CalendarToken
		}
		cfg.Web.CalendarToken = ""
		cfgChanged = true
	}
	for k, p := range cfg.Providers {
		if p.Token != "" || p.Cookies != "" {
			if data.Providers == nil {
				data.Providers = make(map[string]ProviderSecret)
			}
			if data.Providers[k].Token == "" {
				data.Providers[k] = ProviderSecret{Token: p.Token, Cookies: p.Cookies, UserAgent: p.UserAgent}
			}
			p.Token = ""
			p.Cookies = ""
			p.UserAgent = ""
			cfg.Providers[k] = p
			cfgChanged = true
		}
	}
	sealed, key, salt, err := encryptSecretsPayload(data, pin)
	if err != nil {
		return err
	}
	if err := s.writeRawSecretFile(sealed); err != nil {
		return err
	}
	if cfgChanged {
		_ = s.saveConfig(cfg)
	}
	s.encKey = key
	s.encSalt = salt
	s.cached = data
	s.hasCached = true
	s.locked = false
	return nil
}

// UnlockWithPIN decrypts an encrypted secrets.json and keeps the derived key in memory.
func (s *DefaultStore) UnlockWithPIN(pin string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.secretsPath == "" {
		s.locked = false
		return nil
	}
	raw, err := os.ReadFile(s.secretsPath)
	if err != nil {
		if os.IsNotExist(err) {
			s.locked = false
			return nil
		}
		return err
	}
	if !isEncryptedEnvelope(raw) {
		s.locked = false
		return nil
	}
	data, key, salt, err := decryptSecretsPayload(raw, pin)
	if err != nil {
		return err
	}
	s.encKey = key
	s.encSalt = salt
	s.cached = data
	s.hasCached = true
	s.locked = false
	return nil
}

// ChangePIN atomically re-encrypts secrets.json under newPIN (or decrypts back to plaintext if newPIN is empty).
func (s *DefaultStore) ChangePIN(oldPIN, newPIN string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.secretsPath == "" {
		return nil
	}
	var data secretFileData
	raw, err := os.ReadFile(s.secretsPath)
	if err == nil && isEncryptedEnvelope(raw) {
		var dErr error
		data, _, _, dErr = decryptSecretsPayload(raw, oldPIN)
		if dErr != nil {
			return dErr
		}
	} else {
		data = s.loadSecretFileUnsafe()
	}
	newPIN = strings.TrimSpace(newPIN)
	if newPIN == "" {
		s.encKey = nil
		s.encSalt = nil
		s.locked = false
		s.cached = data
		s.hasCached = true
		return s.saveSecretFilePlain(data)
	}
	sealed, key, salt, err := encryptSecretsPayload(data, newPIN)
	if err != nil {
		return err
	}
	if err := s.writeRawSecretFile(sealed); err != nil {
		return err
	}
	s.encKey = key
	s.encSalt = salt
	s.cached = data
	s.hasCached = true
	s.locked = false
	return nil
}

// WipeEncrypted removes secrets.json (and resets in-memory key/cache) without touching diary.db.
// Used during recovery-code PIN reset and `ediary -reset-pin`.
func (s *DefaultStore) WipeEncrypted() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.encKey = nil
	s.encSalt = nil
	s.cached = secretFileData{}
	s.hasCached = false
	s.locked = false
	if s.secretsPath != "" {
		if err := os.Remove(s.secretsPath); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// ProviderEnvVar returns the canonical environment variable override for a provider token (e.g. EDIARY_SPB_TOKEN).
func ProviderEnvVar(provider string) string {
	p := strings.ToUpper(strings.TrimSpace(provider))
	p = strings.NewReplacer("-", "_", ".", "_").Replace(p)
	return "EDIARY_" + p + "_TOKEN"
}

func (s *DefaultStore) envForKey(key string) string {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "telegram_token":
		return config.EnvTelegramToken
	case "web_token":
		return config.EnvWebToken
	case "calendar_token":
		return config.EnvCalendarToken
	case "backup_pass":
		return "EDIARY_BACKUP_PASS"
	case "sync_pass":
		return "EDIARY_SYNC_PASS"
	default:
		if strings.HasPrefix(key, "provider:") {
			return ProviderEnvVar(strings.TrimPrefix(key, "provider:"))
		}
		return ""
	}
}

func (s *DefaultStore) loadSecretFile() secretFileData {
	if s.locked {
		return secretFileData{}
	}
	if len(s.encKey) > 0 && s.hasCached {
		return s.cached
	}
	return s.loadSecretFileUnsafe()
}

func (s *DefaultStore) loadSecretFileUnsafe() secretFileData {
	data, err := s.loadSecretFileStrict()
	if err != nil {
		return secretFileData{}
	}
	return data
}

func (s *DefaultStore) loadSecretFileStrict() (secretFileData, error) {
	if s.secretsPath == "" {
		return secretFileData{}, nil
	}
	raw, err := os.ReadFile(s.secretsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return secretFileData{}, nil
		}
		return secretFileData{}, err
	}
	if isEncryptedEnvelope(raw) {
		if s.hasCached {
			return s.cached, nil
		}
		return secretFileData{}, ErrLocked
	}
	var data secretFileData
	if err := json.Unmarshal(raw, &data); err != nil {
		return secretFileData{}, err
	}
	return data, nil
}

func (s *DefaultStore) saveSecretFile(data secretFileData) error {
	if s.locked {
		return ErrLocked
	}
	if len(s.encKey) > 0 && len(s.encSalt) > 0 {
		plain, err := json.Marshal(data)
		if err != nil {
			return err
		}
		sealed, err := sealWithKey(plain, s.encKey, s.encSalt, argon2Time, argon2MemoryKiB, argon2Threads)
		if err != nil {
			return err
		}
		if err := s.writeRawSecretFile(sealed); err != nil {
			return err
		}
		s.cached = data
		s.hasCached = true
		return nil
	}
	return s.saveSecretFilePlain(data)
}

func (s *DefaultStore) saveSecretFilePlain(data secretFileData) error {
	raw, err := json.Marshal(data, jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return s.writeRawSecretFile(raw)
}

func (s *DefaultStore) writeRawSecretFile(raw []byte) error {
	if s.secretsPath == "" {
		return fmt.Errorf("secrets path unavailable")
	}
	dir := filepath.Dir(s.secretsPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".ediary-sec-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmpPath, 0o600); err != nil {
			return err
		}
	}
	if err := os.Rename(tmpPath, s.secretsPath); err != nil {
		return err
	}
	ok = true
	return nil
}

func (s *DefaultStore) loadConfig() config.Config {
	if s.configPath == "" {
		return config.Default()
	}
	return config.LoadFrom(s.configPath)
}

func (s *DefaultStore) saveConfig(cfg config.Config) error {
	if s.configPath == "" {
		return fmt.Errorf("config path unavailable for secret fallback")
	}
	return config.SaveTo(s.configPath, cfg)
}

func (s *DefaultStore) GetProviderToken(provider string) (token, cookies, userAgent, source string, err error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		return "", "", "", "", fmt.Errorf("provider id is required")
	}
	if envName := ProviderEnvVar(provider); envName != "" {
		if v := strings.TrimSpace(s.envLookup(envName)); v != "" {
			return v, "", "", "env:" + envName, nil
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.disableRing && !s.locked {
		tok, rErr := s.keyringGet(s.service, "provider:"+provider+":token")
		if rErr == nil && strings.TrimSpace(tok) != "" {
			ck, _ := s.keyringGet(s.service, "provider:"+provider+":cookies")
			ua, _ := s.keyringGet(s.service, "provider:"+provider+":ua")
			return strings.TrimSpace(tok), strings.TrimSpace(ck), strings.TrimSpace(ua), "keyring", nil
		}
		if rErr != nil && !errors.Is(rErr, errKeyringNotFound) && !errors.Is(rErr, errKeyringUnsupported) {
			// Fall through transparently to 0600 file storage (handles macOS ad-hoc CDHash changes).
		}
	}

	// Check dedicated atomic 0600 secrets.json first (resilient across ad-hoc rebuilds!).
	sf := s.loadSecretFile()
	if p, ok := sf.Providers[provider]; ok && strings.TrimSpace(p.Token) != "" {
		return strings.TrimSpace(p.Token), strings.TrimSpace(p.Cookies), strings.TrimSpace(p.UserAgent), "file", nil
	}

	// Legacy fallback: check config.json.
	cfg := s.loadConfig()
	if p, ok := cfg.Providers[provider]; ok && strings.TrimSpace(p.Token) != "" {
		return strings.TrimSpace(p.Token), strings.TrimSpace(p.Cookies), strings.TrimSpace(p.UserAgent), "config", nil
	}
	return "", "", "", "", nil
}

func (s *DefaultStore) SetProviderToken(provider, token, cookies, userAgent string) (string, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	token = strings.TrimSpace(token)
	cookies = strings.TrimSpace(cookies)
	userAgent = strings.TrimSpace(userAgent)
	if provider == "" {
		return "", fmt.Errorf("provider id is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return "", ErrLocked
	}

	backend := "file"
	if !s.disableRing {
		err := s.keyringSet(s.service, "provider:"+provider+":token", token)
		if err == nil {
			if cookies != "" {
				_ = s.keyringSet(s.service, "provider:"+provider+":cookies", cookies)
			} else {
				_ = s.keyringDel(s.service, "provider:"+provider+":cookies")
			}
			if userAgent != "" {
				_ = s.keyringSet(s.service, "provider:"+provider+":ua", userAgent)
			} else {
				_ = s.keyringDel(s.service, "provider:"+provider+":ua")
			}
			backend = "keyring"
		}
	}

	// Always mirror into atomic 0600 secrets.json so macOS ad-hoc rebuild CDHash changes
	// never lock the user out of their own session token.
	if s.secretsPath != "" {
		sf := s.loadSecretFile()
		if sf.Providers == nil {
			sf.Providers = make(map[string]ProviderSecret)
		}
		sf.Providers[provider] = ProviderSecret{
			Token:     token,
			Cookies:   cookies,
			UserAgent: userAgent,
		}
		if err := s.saveSecretFile(sf); err != nil {
			if errors.Is(err, ErrLocked) {
				return "", ErrLocked
			}
		} else {
			return backend, nil
		}
	}

	if backend == "keyring" {
		return "keyring", nil
	}

	cfg := s.loadConfig()
	if cfg.Providers == nil {
		cfg.Providers = make(map[string]config.ProviderConfig)
	}
	p := cfg.Providers[provider]
	p.Token = token
	p.Cookies = cookies
	p.UserAgent = userAgent
	cfg.Providers[provider] = p
	if err := s.saveConfig(cfg); err != nil {
		return "", err
	}
	return "config", nil
}

func (s *DefaultStore) DeleteProviderToken(provider string) error {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.disableRing {
		_ = s.keyringDel(s.service, "provider:"+provider+":token")
		_ = s.keyringDel(s.service, "provider:"+provider+":cookies")
		_ = s.keyringDel(s.service, "provider:"+provider+":ua")
	}

	if s.secretsPath != "" {
		sf := s.loadSecretFile()
		if sf.Providers != nil {
			if _, ok := sf.Providers[provider]; ok {
				delete(sf.Providers, provider)
				_ = s.saveSecretFile(sf)
			}
		}
	}

	if cfg := s.loadConfig(); cfg.Providers != nil {
		if p, ok := cfg.Providers[provider]; ok && (p.Token != "" || p.Cookies != "" || p.UserAgent != "") {
			p.Token = ""
			p.Cookies = ""
			p.UserAgent = ""
			cfg.Providers[provider] = p
			return s.saveConfig(cfg)
		}
	}
	return nil
}

func (s *DefaultStore) GetSecret(key string) (string, string, error) {
	if envName := s.envForKey(key); envName != "" {
		if v := strings.TrimSpace(s.envLookup(envName)); v != "" {
			return v, "env:" + envName, nil
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.disableRing && !s.locked {
		if v, err := s.keyringGet(s.service, key); err == nil && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v), "keyring", nil
		}
	}
	if s.secretsPath != "" {
		sf := s.loadSecretFile()
		if v, ok := sf.Secrets[key]; ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v), "file", nil
		}
	}
	cfg := s.loadConfig()
	switch key {
	case "telegram_token":
		if strings.TrimSpace(cfg.Telegram.Token) != "" {
			return strings.TrimSpace(cfg.Telegram.Token), "config", nil
		}
	case "web_token":
		if strings.TrimSpace(cfg.Web.Token) != "" {
			return strings.TrimSpace(cfg.Web.Token), "config", nil
		}
	case "calendar_token":
		if strings.TrimSpace(cfg.Web.CalendarToken) != "" {
			return strings.TrimSpace(cfg.Web.CalendarToken), "config", nil
		}
	}
	return "", "", nil
}

func (s *DefaultStore) SetSecret(key, value string) (string, error) {
	value = strings.TrimSpace(value)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return "", ErrLocked
	}
	backend := "file"
	if !s.disableRing {
		if err := s.keyringSet(s.service, key, value); err == nil {
			backend = "keyring"
		}
	}
	if s.secretsPath != "" {
		sf := s.loadSecretFile()
		if sf.Secrets == nil {
			sf.Secrets = make(map[string]string)
		}
		sf.Secrets[key] = value
		if err := s.saveSecretFile(sf); err != nil {
			if errors.Is(err, ErrLocked) {
				return "", ErrLocked
			}
		} else {
			return backend, nil
		}
	}
	if backend == "keyring" {
		return "keyring", nil
	}
	cfg := s.loadConfig()
	switch key {
	case "telegram_token":
		cfg.Telegram.Token = value
	case "web_token":
		cfg.Web.Token = value
	case "calendar_token":
		cfg.Web.CalendarToken = value
	default:
		return "", fmt.Errorf("unsupported fallback secret key %q", key)
	}
	if err := s.saveConfig(cfg); err != nil {
		return "", err
	}
	return "config", nil
}

func (s *DefaultStore) DeleteSecret(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.disableRing {
		_ = s.keyringDel(s.service, key)
	}
	if s.secretsPath != "" {
		sf := s.loadSecretFile()
		if sf.Secrets != nil {
			if _, ok := sf.Secrets[key]; ok {
				delete(sf.Secrets, key)
				_ = s.saveSecretFile(sf)
			}
		}
	}
	cfg := s.loadConfig()
	changed := false
	switch key {
	case "telegram_token":
		if cfg.Telegram.Token != "" {
			cfg.Telegram.Token = ""
			changed = true
		}
	case "web_token":
		if cfg.Web.Token != "" {
			cfg.Web.Token = ""
			changed = true
		}
	case "calendar_token":
		if cfg.Web.CalendarToken != "" {
			cfg.Web.CalendarToken = ""
			changed = true
		}
	}
	if changed {
		return s.saveConfig(cfg)
	}
	return nil
}
