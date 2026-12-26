package crash

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"ediary/internal/logging"
)

const (
	// MaxCrashFiles caps stored crash reports so disk usage stays bounded.
	MaxCrashFiles = 10
	// CrashLoopWindow is the window during which consecutive startup crashes trigger Safe Mode.
	CrashLoopWindow = 3 * time.Minute
	// CrashLoopThreshold is the number of consecutive unfinished startups required for Safe Mode.
	CrashLoopThreshold = 2
	// MarkerFileName records unfinished startup timestamps.
	MarkerFileName = ".startup_markers"
)

// DefaultDir returns the per-user crashes directory (~/.config/ediary/crashes).
func DefaultDir() string {
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		return filepath.Join(cfgDir, "ediary", "crashes")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".config", "ediary", "crashes")
	}
	return filepath.Join(".", "crashes")
}

// RecordPanic writes a sanitized crash report to dir/crash-<timestamp>.log and returns its path.
// All secrets and PII matching logging.Redact are replaced with [REDACTED].
func RecordPanic(dir, version, component string, recovered any, stack []byte) (string, error) {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if len(stack) == 0 {
		stack = debug.Stack()
	}
	now := time.Now().UTC()
	name := fmt.Sprintf("crash-%s.log", now.Format("20060102-150405.000"))
	path := filepath.Join(dir, name)

	var sb strings.Builder
	fmt.Fprintf(&sb, "ediary crash report\n")
	fmt.Fprintf(&sb, "time: %s\n", now.Format(time.RFC3339Nano))
	fmt.Fprintf(&sb, "version: %s\n", strings.TrimSpace(version))
	fmt.Fprintf(&sb, "os/arch: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&sb, "go: %s\n", runtime.Version())
	fmt.Fprintf(&sb, "component: %s\n", strings.TrimSpace(component))
	fmt.Fprintf(&sb, "panic: %v\n\n", recovered)
	sb.WriteString("stack trace:\n")
	sb.Write(stack)
	sb.WriteByte('\n')

	sanitized := logging.Redact(sb.String())
	if err := os.WriteFile(path, []byte(sanitized), 0o600); err != nil {
		return "", err
	}
	pruneOldReports(dir, MaxCrashFiles)
	logging.Logf("error", "crash", "panic recorded to %s (component=%s)", filepath.Base(path), component)
	return path, nil
}

// SafeGo runs fn in a goroutine with panic recovery that writes a sanitized crash dump.
func SafeGo(dir, version, component string, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				_, _ = RecordPanic(dir, version, component, r, debug.Stack())
			}
		}()
		fn()
	}()
}

// BeginStartup records a startup attempt marker and returns true if Safe Mode should activate
// because CrashLoopThreshold consecutive startups did not finish cleanly within CrashLoopWindow.
func BeginStartup(dir string, now time.Time) (safeMode bool, count int) {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, 0
	}
	markerPath := filepath.Join(dir, MarkerFileName)
	timestamps := readMarkers(markerPath)

	cutoff := now.Add(-CrashLoopWindow)
	recent := make([]time.Time, 0, len(timestamps)+1)
	for _, ts := range timestamps {
		if ts.After(cutoff) && !ts.After(now.Add(time.Minute)) {
			recent = append(recent, ts)
		}
	}
	recent = append(recent, now.UTC())
	writeMarkers(markerPath, recent)
	return len(recent) >= CrashLoopThreshold, len(recent)
}

// MarkStartupHealthy clears the startup crash-loop marker after the app initializes successfully.
func MarkStartupHealthy(dir string) {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	_ = os.Remove(filepath.Join(dir, MarkerFileName))
}

// ListReports returns crash report filenames in dir ordered newest-first.
func ListReports(dir string) []string {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if strings.HasPrefix(n, "crash-") && strings.HasSuffix(n, ".log") {
			names = append(names, n)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		if a > b {
			return -1
		}
		if a < b {
			return 1
		}
		return 0
	})
	return names
}

// ReadLatestReport returns the filename and redacted content of the newest crash report.
func ReadLatestReport(dir string) (name, content string, err error) {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	reports := ListReports(dir)
	if len(reports) == 0 {
		return "", "", nil
	}
	name = filepath.Base(reports[0])
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return "", "", err
	}
	return name, logging.Redact(string(raw)), nil
}

func pruneOldReports(dir string, keep int) {
	reports := ListReports(dir)
	for i := keep; i < len(reports); i++ {
		_ = os.Remove(filepath.Join(dir, reports[i]))
	}
}

func readMarkers(path string) []time.Time {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []time.Time
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, line); err == nil {
			out = append(out, t)
		}
	}
	return out
}

func writeMarkers(path string, times []time.Time) {
	var sb strings.Builder
	for _, t := range times {
		sb.WriteString(t.UTC().Format(time.RFC3339Nano))
		sb.WriteByte('\n')
	}
	_ = os.WriteFile(path, []byte(sb.String()), 0o600)
}
