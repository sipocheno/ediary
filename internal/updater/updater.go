package updater

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultRepo is the GitHub repository slug used for release update checks.
	DefaultRepo = "sipocheno/ediary"
	// CheckInterval ensures GitHub API is polled at most once every 24 hours.
	CheckInterval = 24 * time.Hour
)

// UpdateInfo describes a newer GitHub release available for download.
type UpdateInfo struct {
	Available      bool      `json:"available"`
	CurrentVersion string    `json:"current_version"`
	LatestVersion  string    `json:"latest_version"`
	ReleaseURL     string    `json:"release_url,omitempty"`
	DownloadURL    string    `json:"download_url,omitempty"`
	AssetName      string    `json:"asset_name,omitempty"`
	Changelog      string    `json:"changelog,omitempty"`
	CheckedAt      time.Time `json:"checked_at"`
}

// Checker polls GitHub Releases at most once every 24 hours and degrades silently offline.
type Checker struct {
	mu      sync.Mutex
	repo    string
	current string
	baseURL string
	client  *http.Client
	cached  UpdateInfo
	hasChk  bool
}

func New(currentVersion, repo string) *Checker {
	if strings.TrimSpace(repo) == "" {
		repo = DefaultRepo
	}
	return &Checker{
		repo:    repo,
		current: strings.TrimPrefix(strings.TrimSpace(currentVersion), "v"),
		baseURL: "https://api.github.com",
		client:  &http.Client{Timeout: 8 * time.Second},
	}
}

// Check returns cached update status unless force is true or CheckInterval elapsed.
func (c *Checker) Check(ctx context.Context, force bool) UpdateInfo {
	c.mu.Lock()
	if !force && c.hasChk && time.Since(c.cached.CheckedAt) < CheckInterval {
		out := c.cached
		c.mu.Unlock()
		return out
	}
	baseURL := c.baseURL
	repo := c.repo
	cur := c.current
	c.mu.Unlock()

	now := time.Now().UTC()
	out := UpdateInfo{CurrentVersion: cur, LatestVersion: cur, CheckedAt: now}
	url := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(baseURL, "/"), repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return out
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.client.Do(req)
	if err != nil {
		return out
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return out
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return out
	}
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(raw, &rel); err != nil {
		return out
	}
	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	out.LatestVersion = latest
	out.ReleaseURL = rel.HTMLURL
	out.Changelog = strings.TrimSpace(rel.Body)
	if runes := []rune(out.Changelog); len(runes) > 800 {
		out.Changelog = string(runes[:800]) + "…"
	}
	out.Available = isNewerSemver(latest, cur)
	for _, a := range rel.Assets {
		ln := strings.ToLower(a.Name)
		if matchesPlatformAsset(ln, runtime.GOOS, runtime.GOARCH) {
			out.AssetName = a.Name
			out.DownloadURL = a.URL
			break
		}
	}
	c.mu.Lock()
	c.cached = out
	c.hasChk = true
	c.mu.Unlock()
	return out
}

func matchesPlatformAsset(name, goos, goarch string) bool {
	switch goos {
	case "darwin":
		return strings.Contains(name, "darwin-"+goarch) && strings.HasSuffix(name, ".dmg")
	case "windows":
		return strings.Contains(name, "windows-"+goarch) && strings.Contains(name, "setup") && strings.HasSuffix(name, ".exe")
	case "linux":
		archMatch := strings.Contains(name, goarch) ||
			(goarch == "amd64" && strings.Contains(name, "x86_64")) ||
			(goarch == "arm64" && strings.Contains(name, "aarch64"))
		return strings.Contains(name, "linux") && archMatch && (strings.HasSuffix(name, ".appimage") || strings.HasSuffix(name, ".deb"))
	default:
		return false
	}
}

func isNewerSemver(latest, current string) bool {
	lp := parseSemverParts(latest)
	cp := parseSemverParts(current)
	for i := 0; i < 3; i++ {
		if lp[i] != cp[i] {
			return lp[i] > cp[i]
		}
	}
	return false
}

func parseSemverParts(s string) [3]int {
	var out [3]int
	s = strings.SplitN(strings.TrimPrefix(strings.TrimSpace(s), "v"), "-", 2)[0]
	parts := strings.Split(s, ".")
	for i := 0; i < len(parts) && i < 3; i++ {
		out[i], _ = strconv.Atoi(parts[i])
	}
	return out
}
