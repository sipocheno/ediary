package secrets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecretsEncryptionLifecycle(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	st := NewDefault(cfgPath)
	st.disableRing = true

	// 1. Store plaintext secret initially (no PIN).
	if _, err := st.SetProviderToken("spb", "jwt-secret-12345", "sid=abc", "UA"); err != nil {
		t.Fatalf("SetProviderToken: %v", err)
	}
	if _, err := st.SetSecret("telegram_token", "999999:ABCDEF_TOKEN"); err != nil {
		t.Fatalf("SetSecret: %v", err)
	}
	if st.IsEncryptedOnDisk() {
		t.Fatal("expected plaintext secrets.json before PIN enable")
	}

	// 2. Enable PIN -> migrates secrets.json to Argon2id + AES-256-GCM.
	if err := st.EnableEncryption("2580"); err != nil {
		t.Fatalf("EnableEncryption: %v", err)
	}
	if !st.IsEncryptedOnDisk() {
		t.Fatal("expected encrypted secrets.json after EnableEncryption")
	}
	diskRaw, err := os.ReadFile(filepath.Join(dir, "secrets.json"))
	if err != nil {
		t.Fatalf("read secrets.json: %v", err)
	}
	if strings.Contains(string(diskRaw), "jwt-secret-12345") || strings.Contains(string(diskRaw), "ABCDEF_TOKEN") {
		t.Fatalf("plaintext secret leaked on disk: %s", string(diskRaw))
	}

	// 3. Reopen store -> locked until correct PIN is provided.
	st2 := NewDefault(cfgPath)
	st2.disableRing = true
	if tok, _, _, _, err := st2.GetProviderToken("spb"); err == nil && tok != "" {
		t.Fatalf("expected locked store to withhold token, got %q", tok)
	}
	if err := st2.UnlockWithPIN("0000"); err == nil {
		t.Fatal("wrong PIN should fail unlock")
	}
	if err := st2.UnlockWithPIN("2580"); err != nil {
		t.Fatalf("correct PIN failed unlock: %v", err)
	}
	tok, ck, ua, _, err := st2.GetProviderToken("spb")
	if err != nil || tok != "jwt-secret-12345" || ck != "sid=abc" || ua != "UA" {
		t.Fatalf("decrypted token mismatch: tok=%q ck=%q ua=%q err=%v", tok, ck, ua, err)
	}

	// 4. Change PIN -> re-encrypts atomically.
	if err := st2.ChangePIN("2580", "9876"); err != nil {
		t.Fatalf("ChangePIN: %v", err)
	}
	st3 := NewDefault(cfgPath)
	st3.disableRing = true
	if err := st3.UnlockWithPIN("2580"); err == nil {
		t.Fatal("old PIN should no longer unlock")
	}
	if err := st3.UnlockWithPIN("9876"); err != nil {
		t.Fatalf("new PIN failed unlock: %v", err)
	}

	// 5. WipeEncrypted clears encrypted secrets (used on -reset-pin / recovery).
	if err := st3.WipeEncrypted(); err != nil {
		t.Fatalf("WipeEncrypted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "secrets.json")); !os.IsNotExist(err) {
		t.Fatalf("expected secrets.json removed after wipe, err=%v", err)
	}
}
