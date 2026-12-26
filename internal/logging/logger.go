package logging

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	// MaxFileSize is the maximum size per log file before rotation (2 MiB).
	MaxFileSize = 2 << 20
	// MaxFiles is the maximum number of rotated log files kept on disk.
	MaxFiles = 3
	// LogFileName is the active rotating log file name.
	LogFileName = "ediary.log"
)

var (
	reBearer     = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9\-._~+/]+=*`)
	reJWT        = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{6,}`)
	reTGToken    = regexp.MustCompile(`\b\d{6,12}:[A-Za-z0-9_-]{24,}\b`)
	reHeaderKV   = regexp.MustCompile(`(?i)\b(x-jwt-token|cookie|set-cookie|authorization|x-auth-token)\s*[:=]\s*[^\r\n,;]+`)
	reJSONSecret = regexp.MustCompile(`(?i)("(?:token|auth_token|access_token|refresh_token|cookies?|password|passphrase|pin|pin_hash|pin_recovery_hash|secret|authorization|full_name|fio|first_name|last_name|middle_name|phone|email|display_name)")\s*:\s*"[^"]*"`)
	reQueryTok   = regexp.MustCompile(`(?i)([?&](?:token|auth|access_token|jwt|pin|pass|passphrase|cookie)=)[^&\s]+`)
	reKeyVal     = regexp.MustCompile(`(?i)\b(token|password|passphrase|pin|pin_hash|cookie|secret)=[^\s&;,]+`)
)

// Redact removes tokens, cookies, passwords, PINs, and common PII fields before writing logs.
func Redact(s string) string {
	if s == "" {
		return ""
	}
	s = reJSONSecret.ReplaceAllString(s, `$1:"[REDACTED]"`)
	s = reBearer.ReplaceAllString(s, "Bearer [REDACTED]")
	s = reJWT.ReplaceAllString(s, "[REDACTED]")
	s = reTGToken.ReplaceAllString(s, "[REDACTED]")
	s = reHeaderKV.ReplaceAllString(s, `$1: [REDACTED]`)
	s = reQueryTok.ReplaceAllString(s, `$1[REDACTED]`)
	s = reKeyVal.ReplaceAllString(s, `$1=[REDACTED]`)
	return s
}

// Logger writes timestamped, secret-redacted events into a bounded set of rotating files.
type Logger struct {
	mu       sync.Mutex
	dir      string
	maxBytes int64
	maxFiles int
	file     *os.File
	curSize  int64
}

var (
	defaultMu sync.RWMutex
	defaultLG *Logger
)

// DefaultDir returns the standard per-user log directory inside ~/.config/ediary/logs.
func DefaultDir() string {
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		return filepath.Join(cfgDir, "ediary", "logs")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".config", "ediary", "logs")
	}
	return filepath.Join(".", "logs")
}

// Init initializes (or replaces) the process-wide rotating logger in dir.
func Init(dir string) (*Logger, error) {
	lg, err := New(dir, MaxFileSize, MaxFiles)
	if err != nil {
		return nil, err
	}
	defaultMu.Lock()
	old := defaultLG
	defaultLG = lg
	defaultMu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	return lg, nil
}

// Default returns the active global logger (may be nil before Init).
func Default() *Logger {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultLG
}

// Logf writes a formatted redacted entry to the global logger if initialized.
func Logf(level, component, format string, args ...any) {
	lg := Default()
	if lg == nil {
		return
	}
	lg.Logf(level, component, format, args...)
}

// New creates a rotating logger in dir storing up to maxFiles files of maxBytes each.
func New(dir string, maxBytes int64, maxFiles int) (*Logger, error) {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	if maxBytes <= 0 {
		maxBytes = MaxFileSize
	}
	if maxFiles < 1 {
		maxFiles = MaxFiles
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	l := &Logger{
		dir:      dir,
		maxBytes: maxBytes,
		maxFiles: maxFiles,
	}
	if err := l.openLocked(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *Logger) activePath() string {
	return filepath.Join(l.dir, LogFileName)
}

func (l *Logger) openLocked() error {
	p := l.activePath()
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	l.file = f
	l.curSize = info.Size()
	return nil
}

func (l *Logger) rotateLocked() error {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	// Remove oldest file if present.
	oldest := filepath.Join(l.dir, fmt.Sprintf("%s.%d", LogFileName, l.maxFiles-1))
	_ = os.Remove(oldest)

	// Shift .1 -> .2, active -> .1, etc.
	for i := l.maxFiles - 2; i >= 1; i-- {
		src := filepath.Join(l.dir, fmt.Sprintf("%s.%d", LogFileName, i))
		dst := filepath.Join(l.dir, fmt.Sprintf("%s.%d", LogFileName, i+1))
		if _, err := os.Stat(src); err == nil {
			_ = os.Rename(src, dst)
		}
	}
	if l.maxFiles >= 2 {
		if _, err := os.Stat(l.activePath()); err == nil {
			_ = os.Rename(l.activePath(), filepath.Join(l.dir, LogFileName+".1"))
		}
	} else {
		_ = os.Remove(l.activePath())
	}
	return l.openLocked()
}

// Logf appends a single redacted timestamped line, rotating when maxBytes would be exceeded.
func (l *Logger) Logf(level, component, format string, args ...any) {
	if l == nil {
		return
	}
	msg := Redact(fmt.Sprintf(format, args...))
	msg = strings.ReplaceAll(msg, "\r", " ")
	msg = strings.ReplaceAll(msg, "\n", " | ")
	line := fmt.Sprintf("%s [%s] [%s] %s\n", time.Now().Format(time.RFC3339), strings.ToUpper(level), component, msg)

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		if err := l.openLocked(); err != nil {
			return
		}
	}
	if l.curSize > 0 && l.curSize+int64(len(line)) > l.maxBytes {
		if err := l.rotateLocked(); err != nil {
			return
		}
	}
	if n, err := l.file.WriteString(line); err == nil {
		l.curSize += int64(n)
	}
}

// Dir returns the directory holding rotating log files.
func (l *Logger) Dir() string {
	return l.dir
}

// ReadRecent returns up to maxBytes of the most recent redacted log entries (oldest -> newest).
func (l *Logger) ReadRecent(maxBytes int) (string, error) {
	if l == nil {
		return "", nil
	}
	if maxBytes <= 0 {
		maxBytes = 256 << 10
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	var chunks []string
	total := 0
	for i := 0; i < l.maxFiles && total < maxBytes; i++ {
		p := l.activePath()
		if i > 0 {
			p = filepath.Join(l.dir, fmt.Sprintf("%s.%d", LogFileName, i))
		}
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if len(data) > maxBytes-total {
			data = data[len(data)-(maxBytes-total):]
		}
		chunks = append(chunks, string(data))
		total += len(data)
	}
	// Reverse so oldest comes first.
	for i, j := 0, len(chunks)-1; i < j; i, j = i+1, j-1 {
		chunks[i], chunks[j] = chunks[j], chunks[i]
	}
	return Redact(strings.Join(chunks, "")), nil
}

// ExportCopy writes the active log (and recent rotated tail) to dstPath with 0600 permissions.
func (l *Logger) ExportCopy(dstPath string) error {
	content, err := l.ReadRecent(MaxFileSize * MaxFiles)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.WriteString(f, content)
	return err
}

// Close closes the active log file descriptor.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		err := l.file.Close()
		l.file = nil
		return err
	}
	return nil
}
