package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestIsNewerSemver(t *testing.T) {
	cases := []struct {
		latest  string
		current string
		want    bool
	}{
		{"6.1.1", "6.1.0", true},
		{"6.2.0", "6.1.9", true},
		{"7.0.0", "6.9.9", true},
		{"6.1.0", "6.1.0", false},
		{"6.0.9", "6.1.0", false},
		{"v6.1.0-rc1", "6.1.0", false},
		{"v6.2.0-beta1", "6.1.0", true},
	}
	for _, tc := range cases {
		if got := isNewerSemver(tc.latest, tc.current); got != tc.want {
			t.Errorf("isNewerSemver(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}

func TestMatchesPlatformAsset(t *testing.T) {
	if !matchesPlatformAsset("ediary-v6.2.0-darwin-arm64.dmg", "darwin", "arm64") {
		t.Fatal("expected darwin arm64 dmg match")
	}
	if matchesPlatformAsset("ediary-v6.2.0-darwin-amd64.dmg", "darwin", "arm64") {
		t.Fatal("did not expect darwin amd64 dmg to match arm64")
	}
	if !matchesPlatformAsset("ediary-v6.2.0-windows-amd64-setup.exe", "windows", "amd64") {
		t.Fatal("expected windows setup exe match")
	}
	if !matchesPlatformAsset("ediary-v6.2.0-linux-amd64.deb", "linux", "amd64") {
		t.Fatal("expected linux deb match")
	}
}

func TestCheckerCachesAndParsesRelease(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v6.2.0",
			"html_url": "https://example.com/release",
			"body": "Bug fixes",
			"assets": [
				{"name": "ediary-v6.2.0-darwin-arm64.dmg", "browser_download_url": "https://example.com/mac.dmg"},
				{"name": "ediary-v6.2.0-windows-amd64-setup.exe", "browser_download_url": "https://example.com/win.exe"},
				{"name": "ediary-v6.2.0-linux-amd64.deb", "browser_download_url": "https://example.com/lin.deb"}
			]
		}`))
	}))
	defer srv.Close()

	c := New("6.1.0", "owner/repo")
	c.baseURL = srv.URL

	info1 := c.Check(context.Background(), false)
	if !info1.Available || info1.LatestVersion != "6.2.0" || info1.DownloadURL == "" {
		t.Fatalf("unexpected update info: %+v", info1)
	}
	// Second call within 24h must hit cache.
	_ = c.Check(context.Background(), false)
	if hits != 1 {
		t.Fatalf("expected 1 HTTP hit due to caching, got %d", hits)
	}
	// Forced call bypasses cache.
	_ = c.Check(context.Background(), true)
	if hits != 2 {
		t.Fatalf("expected 2 HTTP hits after force, got %d", hits)
	}
}

func TestDownloadAndVerifySHA256(t *testing.T) {
	payload := []byte("ediary-binary-test-payload-v620")
	sumBytes := sha256.Sum256(payload)
	goodSum := hex.EncodeToString(sumBytes[:])
	badSum := strings.Repeat("0", 64)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/asset.dmg":
			_, _ = w.Write(payload)
		case "/good-sums.txt":
			_, _ = w.Write([]byte(goodSum + "  ediary-v6.2.0-darwin-arm64.dmg\n"))
		case "/bad-sums.txt":
			_, _ = w.Write([]byte(badSum + "  ediary-v6.2.0-darwin-arm64.dmg\n"))
		}
	}))
	defer srv.Close()

	c := New("6.1.1", DefaultRepo)
	prog, err := c.Download(context.Background(), UpdateInfo{
		Available:    true,
		AssetName:    "ediary-v6.2.0-darwin-arm64.dmg",
		DownloadURL:  srv.URL + "/asset.dmg",
		ChecksumsURL: srv.URL + "/good-sums.txt",
	})
	if err != nil || !prog.Verified || prog.State != "ready" {
		t.Fatalf("expected verified ready download, got prog=%+v err=%v", prog, err)
	}
	if prog.FilePath != "" {
		_ = os.Remove(prog.FilePath)
	}

	if _, err := c.Download(context.Background(), UpdateInfo{
		Available:    true,
		AssetName:    "ediary-v6.2.0-darwin-arm64.dmg",
		DownloadURL:  srv.URL + "/asset.dmg",
		ChecksumsURL: srv.URL + "/bad-sums.txt",
	}); err == nil {
		t.Fatalf("expected SHA-256 mismatch error")
	}
}
