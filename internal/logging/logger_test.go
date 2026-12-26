package logging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedactSecretsAndPII(t *testing.T) {
	in := `auth failed X-JWT-Token: eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NSJ9.abcdef123456 ` +
		`Authorization: Bearer secretTok123 Cookie: session=xyz; foo=bar ` +
		`{"full_name":"Иван Иванов","phone":"+79991234567","token":"abc","pin":"1234"} ` +
		`tg=123456789:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw ` +
		`https://example.com/?token=mysecret&ok=1`
	out := Redact(in)
	for _, leak := range []string{
		"eyJhbGciOiJIUzI1NiJ9",
		"secretTok123",
		"session=xyz",
		"Иван Иванов",
		"+79991234567",
		`"abc"`,
		`"1234"`,
		"AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw",
		"mysecret",
	} {
		if strings.Contains(out, leak) {
			t.Errorf("Redact leaked %q in output:\n%s", leak, out)
		}
	}
	if !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] markers in %s", out)
	}
}

func TestRotatingLoggerBoundsAndReadRecent(t *testing.T) {
	dir := t.TempDir()
	lg, err := New(dir, 250, 3)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer lg.Close()

	for i := 0; i < 15; i++ {
		lg.Logf("info", "tray", "event=%02d Bearer secret-%d padding=%s", i, i, strings.Repeat("x", 40))
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) > 3 {
		t.Fatalf("expected at most 3 rotated log files, got %d", len(entries))
	}
	recent, err := lg.ReadRecent(8192)
	if err != nil {
		t.Fatalf("ReadRecent: %v", err)
	}
	if strings.Contains(recent, "secret-") {
		t.Fatalf("expected secrets redacted in log file:\n%s", recent)
	}
	if !strings.Contains(recent, "event=14") {
		t.Fatalf("expected latest event in ReadRecent:\n%s", recent)
	}

	dst := filepath.Join(t.TempDir(), "export.log")
	if err := lg.ExportCopy(dst); err != nil {
		t.Fatalf("ExportCopy: %v", err)
	}
	exported, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("ReadFile export: %v", err)
	}
	if !strings.Contains(string(exported), "event=14") {
		t.Fatalf("exported log missing latest event")
	}
}
