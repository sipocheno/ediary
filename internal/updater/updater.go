package updater

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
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
	ChecksumsURL   string    `json:"checksums_url,omitempty"`
	AssetName      string    `json:"asset_name,omitempty"`
	AssetSize      int64     `json:"asset_size,omitzero"`
	Changelog      string    `json:"changelog,omitempty"`
	CheckedAt      time.Time `json:"checked_at"`
}

// DownloadProgress tracks background release download and SHA-256 verification status.
type DownloadProgress struct {
	State       string `json:"state"` // idle | downloading | verifying | ready | installed | error
	Percent     int    `json:"percent"`
	Downloaded  int64  `json:"downloaded"`
	Total       int64  `json:"total"`
	FilePath    string `json:"file_path,omitempty"`
	Verified    bool   `json:"verified,omitzero"`
	Error       string `json:"error,omitempty"`
	FallbackURL string `json:"fallback_url,omitempty"`
}

// Checker polls GitHub Releases at most once every 24 hours, verifies downloads via SHA256SUMS.txt,
// and degrades silently offline.
type Checker struct {
	mu       sync.Mutex
	repo     string
	current  string
	baseURL  string
	client   *http.Client
	cached   UpdateInfo
	hasChk   bool
	progress DownloadProgress
}

func New(currentVersion, repo string) *Checker {
	if strings.TrimSpace(repo) == "" {
		repo = DefaultRepo
	}
	return &Checker{
		repo:     repo,
		current:  strings.TrimPrefix(strings.TrimSpace(currentVersion), "v"),
		baseURL:  "https://api.github.com",
		client:   &http.Client{Timeout: 10 * time.Second},
		progress: DownloadProgress{State: "idle"},
	}
}

// Progress returns the latest download/verification state snapshot.
func (c *Checker) Progress() DownloadProgress {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.progress
}

func (c *Checker) setProgress(p DownloadProgress) {
	c.mu.Lock()
	c.progress = p
	c.mu.Unlock()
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
			Size int64  `json:"size"`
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
		if ln == "sha256sums.txt" {
			out.ChecksumsURL = a.URL
			continue
		}
		if out.DownloadURL == "" && matchesPlatformAsset(ln, runtime.GOOS, runtime.GOARCH) {
			out.AssetName = a.Name
			out.DownloadURL = a.URL
			out.AssetSize = a.Size
		}
	}
	c.mu.Lock()
	c.cached = out
	c.hasChk = true
	c.mu.Unlock()
	return out
}

// Download fetches the platform release asset into a temp directory and verifies its SHA-256
// checksum against SHA256SUMS.txt when available.
func (c *Checker) Download(ctx context.Context, info UpdateInfo) (DownloadProgress, error) {
	if strings.TrimSpace(info.DownloadURL) == "" || strings.TrimSpace(info.AssetName) == "" {
		p := DownloadProgress{
			State:       "error",
			Error:       "no compatible release asset found",
			FallbackURL: info.ReleaseURL,
		}
		c.setProgress(p)
		return p, fmt.Errorf("%s", p.Error)
	}
	dlClient := &http.Client{Timeout: 5 * time.Minute}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.DownloadURL, nil)
	if err != nil {
		p := DownloadProgress{State: "error", Error: err.Error(), FallbackURL: info.ReleaseURL}
		c.setProgress(p)
		return p, err
	}
	c.setProgress(DownloadProgress{State: "downloading", Total: info.AssetSize})
	resp, err := dlClient.Do(req)
	if err != nil {
		p := DownloadProgress{State: "error", Error: err.Error(), FallbackURL: info.ReleaseURL}
		c.setProgress(p)
		return p, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("download returned HTTP %d", resp.StatusCode)
		p := DownloadProgress{State: "error", Error: err.Error(), FallbackURL: info.ReleaseURL}
		c.setProgress(p)
		return p, err
	}
	total := resp.ContentLength
	if total <= 0 {
		total = info.AssetSize
	}

	dir, err := os.MkdirTemp("", "ediary-update-*")
	if err != nil {
		p := DownloadProgress{State: "error", Error: err.Error(), FallbackURL: info.ReleaseURL}
		c.setProgress(p)
		return p, err
	}
	safeName := filepath.Base(info.AssetName)
	target := filepath.Join(dir, safeName)
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
	if err != nil {
		_ = os.RemoveAll(dir)
		p := DownloadProgress{State: "error", Error: err.Error(), FallbackURL: info.ReleaseURL}
		c.setProgress(p)
		return p, err
	}

	hasher := sha256.New()
	var written int64
	buf := make([]byte, 64*1024)
	for {
		n, rErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				_ = f.Close()
				_ = os.RemoveAll(dir)
				p := DownloadProgress{State: "error", Error: wErr.Error(), FallbackURL: info.ReleaseURL}
				c.setProgress(p)
				return p, wErr
			}
			_, _ = hasher.Write(buf[:n])
			written += int64(n)
			pct := 0
			if total > 0 {
				pct = int(written * 100 / total)
				if pct > 100 {
					pct = 100
				}
			}
			c.setProgress(DownloadProgress{
				State:      "downloading",
				Percent:    pct,
				Downloaded: written,
				Total:      total,
			})
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			_ = f.Close()
			_ = os.RemoveAll(dir)
			p := DownloadProgress{State: "error", Error: rErr.Error(), FallbackURL: info.ReleaseURL}
			c.setProgress(p)
			return p, rErr
		}
	}
	if err := f.Close(); err != nil {
		_ = os.RemoveAll(dir)
		p := DownloadProgress{State: "error", Error: err.Error(), FallbackURL: info.ReleaseURL}
		c.setProgress(p)
		return p, err
	}

	gotSum := hex.EncodeToString(hasher.Sum(nil))
	verified := false
	if strings.TrimSpace(info.ChecksumsURL) != "" {
		c.setProgress(DownloadProgress{
			State:      "verifying",
			Percent:    100,
			Downloaded: written,
			Total:      total,
		})
		expected, cErr := fetchExpectedChecksum(ctx, c.client, info.ChecksumsURL, safeName)
		if cErr != nil {
			_ = os.RemoveAll(dir)
			p := DownloadProgress{State: "error", Error: "checksum verification failed: " + cErr.Error(), FallbackURL: info.ReleaseURL}
			c.setProgress(p)
			return p, cErr
		}
		if expected != "" {
			if !strings.EqualFold(gotSum, expected) {
				_ = os.RemoveAll(dir)
				err := fmt.Errorf("SHA-256 mismatch: expected %s, got %s", expected, gotSum)
				p := DownloadProgress{State: "error", Error: err.Error(), FallbackURL: info.ReleaseURL}
				c.setProgress(p)
				return p, err
			}
			verified = true
		}
	}

	p := DownloadProgress{
		State:      "ready",
		Percent:    100,
		Downloaded: written,
		Total:      total,
		FilePath:   target,
		Verified:   verified,
	}
	c.setProgress(p)
	return p, nil
}

// Install launches the downloaded installer/image or replaces the current AppImage when writable.
// Security invariant: only executes the SHA-256-verified artifact recorded by this Checker.
func (c *Checker) Install(filePath string) error {
	p := c.Progress()
	verifiedPath := strings.TrimSpace(p.FilePath)
	if !p.Verified || p.State != "ready" || verifiedPath == "" {
		return fmt.Errorf("update artifact has not been downloaded and verified")
	}
	filePath = strings.TrimSpace(filePath)
	if filePath == "" {
		filePath = verifiedPath
	}
	if filepath.Clean(filePath) != filepath.Clean(verifiedPath) {
		return fmt.Errorf("refusing to install unverified file path")
	}
	filePath = verifiedPath
	if _, err := os.Stat(filePath); err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		if strings.HasSuffix(strings.ToLower(filePath), ".dmg") {
			return exec.Command("open", filePath).Start()
		}
		return exec.Command("open", filePath).Start()
	case "windows":
		return exec.Command(filePath).Start()
	case "linux":
		lower := strings.ToLower(filePath)
		if strings.HasSuffix(lower, ".appimage") {
			_ = os.Chmod(filePath, 0o755)
			if cur := strings.TrimSpace(os.Getenv("APPIMAGE")); cur != "" {
				if err := replaceFileAtomic(filePath, cur); err == nil {
					return exec.Command(cur).Start()
				}
			}
		}
		return exec.Command("xdg-open", filePath).Start()
	default:
		return fmt.Errorf("automatic install unsupported on %s", runtime.GOOS)
	}
}

func replaceFileAtomic(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	tmp := dst + ".new"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func fetchExpectedChecksum(ctx context.Context, client *http.Client, url, assetName string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("SHA256SUMS.txt returned HTTP %d", resp.StatusCode)
	}
	return parseSHA256Sums(resp.Body, assetName), nil
}

func parseSHA256Sums(r io.Reader, assetName string) string {
	sc := bufio.NewScanner(io.LimitReader(r, 256*1024))
	want := strings.ToLower(strings.TrimSpace(assetName))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		name := strings.ToLower(strings.TrimPrefix(fields[1], "*"))
		if name == want && len(sum) == 64 {
			return sum
		}
	}
	return ""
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
