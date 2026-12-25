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

	"github.com/zalando/go-keyring"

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
	return &DefaultStore{
		service:     ServiceName,
		configPath:  configPath,
		secretsPath: secretsPath,
		disableRing: disable,
		keyringGet:  keyring.Get,
		keyringSet:  keyring.Set,
		keyringDel:  keyring.Delete,
		envLookup:   os.Getenv,
	}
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
	var data secretFileData
	if err := json.Unmarshal(raw, &data); err != nil {
		return secretFileData{}, err
	}
	return data, nil
}

func (s *DefaultStore) saveSecretFile(data secretFileData) error {
	if s.secretsPath == "" {
		return fmt.Errorf("secrets path unavailable")
	}
	dir := filepath.Dir(s.secretsPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(data, jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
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

	if !s.disableRing {
		tok, rErr := s.keyringGet(s.service, "provider:"+provider+":token")
		if rErr == nil && strings.TrimSpace(tok) != "" {
			ck, _ := s.keyringGet(s.service, "provider:"+provider+":cookies")
			ua, _ := s.keyringGet(s.service, "provider:"+provider+":ua")
			return strings.TrimSpace(tok), strings.TrimSpace(ck), strings.TrimSpace(ua), "keyring", nil
		}
		if rErr != nil && !errors.Is(rErr, keyring.ErrNotFound) && !errors.Is(rErr, keyring.ErrUnsupportedPlatform) {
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
		if err := s.saveSecretFile(sf); err == nil {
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
	if !s.disableRing {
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
		if err := s.saveSecretFile(sf); err == nil {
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
