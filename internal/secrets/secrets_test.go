package secrets

import (
	"errors"
	"path/filepath"
	"testing"

	"ediary/internal/config"
)

func TestDefaultStoreEnvKeyringAndFallback(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	memRing := map[string]string{}
	envs := map[string]string{}

	s := NewDefault(cfgPath)
	s.disableRing = false
	s.envLookup = func(k string) string { return envs[k] }
	s.keyringGet = func(svc, user string) (string, error) {
		v, ok := memRing[svc+":"+user]
		if !ok {
			return "", errors.New("not found")
		}
		return v, nil
	}
	s.keyringSet = func(svc, user, val string) error {
		memRing[svc+":"+user] = val
		return nil
	}
	s.keyringDel = func(svc, user string) error {
		delete(memRing, svc+":"+user)
		return nil
	}

	// Keyring save & read
	backend, err := s.SetProviderToken("spb", "jwt-abc", "a=b", "UA/1")
	if err != nil || backend != "keyring" {
		t.Fatalf("expected keyring backend, got %q err=%v", backend, err)
	}
	tok, ck, ua, src, err := s.GetProviderToken("spb")
	if err != nil || tok != "jwt-abc" || ck != "a=b" || ua != "UA/1" || src != "keyring" {
		t.Fatalf("unexpected read: %q %q %q %q %v", tok, ck, ua, src, err)
	}

	// Env override wins
	envs["EDIARY_SPB_TOKEN"] = "env-override"
	tok, _, _, src, err = s.GetProviderToken("spb")
	if err != nil || tok != "env-override" || src != "env:EDIARY_SPB_TOKEN" {
		t.Fatalf("env override failed: %q %q %v", tok, src, err)
	}
	delete(envs, "EDIARY_SPB_TOKEN")

	// Fallback to atomic 0600 secrets.json when keyring fails (resilient across ad-hoc rebuilds)
	s.keyringSet = func(_, _, _ string) error { return errors.New("locked") }
	s.disableRing = true
	backend, err = s.SetProviderToken("spb", "cfg-jwt", "x=1", "UA/2")
	if err != nil || backend != "file" {
		t.Fatalf("expected file fallback, got %q err=%v", backend, err)
	}
	tok, ck, ua, src, err = s.GetProviderToken("spb")
	if err != nil || tok != "cfg-jwt" || ck != "x=1" || ua != "UA/2" || src != "file" {
		t.Fatalf("unexpected fallback read: %q %q %q %q %v", tok, ck, ua, src, err)
	}
	_ = config.LoadFrom(cfgPath)

	// Delete clears both keyring and fallback
	s.disableRing = false
	if err := s.DeleteProviderToken("spb"); err != nil {
		t.Fatalf("delete error: %v", err)
	}
	tok, _, _, _, err = s.GetProviderToken("spb")
	if err != nil || tok != "" {
		t.Fatalf("expected empty token after delete, got %q err=%v", tok, err)
	}
}
