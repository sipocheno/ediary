package config

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"ediary/internal/domain"
)

const (
	// EnvTelegramToken overrides telegram.token from config.json.
	EnvTelegramToken = "EDIARY_TG_TOKEN"
	// EnvWebToken overrides web.token from config.json.
	EnvWebToken = "EDIARY_WEB_TOKEN"
	// EnvCalendarToken overrides web.calendar_token from config.json (isolated read-only ICS feed).
	EnvCalendarToken = "EDIARY_CALENDAR_TOKEN"
	// UI mode constants (progressive disclosure).
	UIModeSimple   = "simple"
	UIModeAdvanced = "advanced"

	DefaultTelegramAPIBaseURL  = "https://api.telegram.org"
	DefaultTelegramPollTimeout = 30
	DefaultMorningReminderTime = "07:30"
	DefaultEveningReminderTime = "19:30"
	DefaultWebAddr             = "127.0.0.1:8765"

	configFilePerm = 0o600
	configDirPerm  = 0o700
)

// PomodoroPreset defines one work/break timer pair in minutes.
type PomodoroPreset struct {
	Work  int `json:"work"`
	Break int `json:"break"`
}

// TelegramRemindersConfig configures scheduled daily digests and pre-lesson alerts.
type TelegramRemindersConfig struct {
	Enabled         bool   `json:"enabled"`
	MorningTime     string `json:"morning_time"`
	EveningTime     string `json:"evening_time"`
	BeforeLessonMin int    `json:"before_lesson_min"`
}

// TelegramConfig holds local Telegram bot settings stored in ~/.config/ediary/config.json.
// Secrets are never written into diary.db.
type TelegramConfig struct {
	Token          string                  `json:"token"`
	APIBaseURL     string                  `json:"api_base_url"`
	ProxyURL       string                  `json:"proxy_url"`
	AllowedUserIDs []int64                 `json:"allowed_user_ids"`
	PollTimeoutSec int                     `json:"poll_timeout_sec"`
	Reminders      TelegramRemindersConfig `json:"reminders"`
}

// WebConfig configures the optional local HTTP dashboard & JSON REST API (ediary -web).
type WebConfig struct {
	Addr          string `json:"addr"`
	Token         string `json:"token,omitempty"`
	CalendarToken string `json:"calendar_token,omitempty"`
}

// DesktopConfig stores native desktop shell preferences editable from Settings.
type DesktopConfig struct {
	LaunchAtLogin        bool   `json:"launch_at_login,omitzero"`
	MinimizeToTray       bool   `json:"minimize_to_tray"`
	Notifications        bool   `json:"notifications"`
	LanAccess            bool   `json:"lan_access,omitzero"`
	LanPort              int    `json:"lan_port,omitzero"`
	QuickCaptureHotkey   string `json:"quick_capture_hotkey,omitempty"`
	QuietHoursEnabled    bool   `json:"quiet_hours_enabled,omitzero"`
	QuietHoursStart      string `json:"quiet_hours_start,omitempty"`
	QuietHoursEnd        string `json:"quiet_hours_end,omitempty"`
	EveningDigestEnabled bool   `json:"evening_digest_enabled,omitzero"`
	EveningDigestTime    string `json:"evening_digest_time,omitempty"`
}

// ProviderConfig stores per-provider sync preferences and optional fallback credentials
// (used ONLY when the OS keyring is unavailable; never written into diary.db).
type ProviderConfig struct {
	PollIntervalMin int    `json:"poll_interval_min,omitzero"`
	PauseNight      bool   `json:"pause_night,omitzero"`
	PauseHolidays   bool   `json:"pause_holidays,omitzero"`
	Token           string `json:"token,omitempty"`
	Cookies         string `json:"cookies,omitempty"`
	UserAgent       string `json:"user_agent,omitempty"`
}

// DefaultDesktopConfig returns beginner-friendly desktop defaults.
func DefaultDesktopConfig() DesktopConfig {
	return DesktopConfig{
		LaunchAtLogin:        false,
		MinimizeToTray:       true,
		Notifications:        true,
		LanAccess:            false,
		LanPort:              8765,
		QuickCaptureHotkey:   "CmdOrCtrl+Shift+E",
		QuietHoursEnabled:    false,
		QuietHoursStart:      "22:00",
		QuietHoursEnd:        "07:30",
		EveningDigestEnabled: false,
		EveningDigestTime:    "19:30",
	}
}

// ProfileEntry describes an isolated diary profile backed by its own SQLite database file.
// Local/demo profiles and synced e-diary profiles never mix grades or homework.
type ProfileEntry struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`                    // "local" | "synced"
	AcademicMode string `json:"academic_mode,omitempty"` // "school" | "university"
	Provider     string `json:"provider,omitempty"`
	DBPath       string `json:"db_path"`
}

// CalDAVConfig stores non-secret two-way CalDAV sync settings (password lives in secrets.Store).
type CalDAVConfig struct {
	Enabled    bool   `json:"enabled,omitzero"`
	URL        string `json:"url,omitempty"`
	Username   string `json:"username,omitempty"`
	LastSyncAt string `json:"last_sync_at,omitempty"`
	LastError  string `json:"last_error,omitempty"`
}

// Config holds user-customizable defaults loaded from and saved to ~/.config/ediary/config.json.
type Config struct {
	DefaultDB               string                    `json:"default_db"`
	ActiveProfileID         string                    `json:"active_profile_id,omitempty"`
	Profiles                []ProfileEntry            `json:"profiles,omitempty"`
	Timezone                string                    `json:"timezone,omitempty"`
	UIMode                  string                    `json:"ui_mode,omitempty"`
	EnabledModules          map[string]bool           `json:"enabled_modules,omitempty"`
	OnboardingDone          bool                      `json:"onboarding_done,omitzero"`
	Theme                   string                    `json:"theme,omitempty"`
	PomodoroPresets         []PomodoroPreset          `json:"pomodoro_presets"`
	AttendanceWarnThreshold int                       `json:"attendance_warn_threshold"`
	CategoryWeights         map[string]float64        `json:"category_weights"`
	FocusGoalDailyMin       int                       `json:"focus_goal_daily_min"`
	FocusGoalWeeklyMin      int                       `json:"focus_goal_weekly_min"`
	RestWeekdays            []int                     `json:"rest_weekdays"`
	ConfirmDestructive      bool                      `json:"confirm_destructive"`
	AutoBackupDaily         bool                      `json:"auto_backup_daily,omitzero"`
	CloudSyncDir            string                    `json:"cloud_sync_dir,omitempty"`
	CheckUpdates            bool                      `json:"check_updates"`
	OfflineMode             bool                      `json:"offline_mode,omitzero"`
	PrivacyMode             bool                      `json:"privacy_mode,omitzero"`
	PinHash                 string                    `json:"pin_hash,omitempty"`
	PinRecoveryHash         string                    `json:"pin_recovery_hash,omitempty"`
	OnEventHook             string                    `json:"on_event_hook,omitempty"`
	Telegram                TelegramConfig            `json:"telegram"`
	Web                     WebConfig                 `json:"web"`
	Desktop                 DesktopConfig             `json:"desktop"`
	CalDAV                  CalDAVConfig              `json:"caldav,omitzero"`
	Providers               map[string]ProviderConfig `json:"providers,omitempty"`
}

// LoadStatus describes how Config was loaded for diagnostics in Settings, CLI stderr, and TUI status bar.
type LoadStatus struct {
	Path    string
	Loaded  bool
	Warning string
}

// DefaultTelegramConfig returns safe defaults for the local Telegram bot.
func DefaultTelegramConfig() TelegramConfig {
	return TelegramConfig{
		APIBaseURL:     DefaultTelegramAPIBaseURL,
		PollTimeoutSec: DefaultTelegramPollTimeout,
		Reminders: TelegramRemindersConfig{
			Enabled:         true,
			MorningTime:     DefaultMorningReminderTime,
			EveningTime:     DefaultEveningReminderTime,
			BeforeLessonMin: 0,
		},
	}
}

// DefaultWebConfig returns safe loopback defaults for the optional local Web UI/API.
func DefaultWebConfig() WebConfig {
	return WebConfig{
		Addr: DefaultWebAddr,
	}
}

// Default returns the built-in safe configuration.
func Default() Config {
	return Config{
		DefaultDB: "diary.db",
		UIMode:    UIModeSimple,
		Theme:     "dark",
		PomodoroPresets: []PomodoroPreset{
			{Work: 25, Break: 5},
			{Work: 50, Break: 10},
			{Work: 15, Break: 3},
		},
		AttendanceWarnThreshold: domain.AttendanceUnexcusedWarnThreshold,
		CategoryWeights: map[string]float64{
			domain.GradeCatHW:        1.0,
			domain.GradeCatClasswork: 1.0,
			domain.GradeCatQuiz:      1.5,
			domain.GradeCatTest:      2.0,
			domain.GradeCatExam:      3.0,
		},
		FocusGoalDailyMin:  domain.DefaultFocusDailyGoalMin,
		FocusGoalWeeklyMin: domain.DefaultFocusWeeklyGoalMin,
		RestWeekdays:       []int{6}, // Sunday protected from streak decay by default
		ConfirmDestructive: true,
		AutoBackupDaily:    true,
		CheckUpdates:       true,
		Telegram:           DefaultTelegramConfig(),
		Web:                DefaultWebConfig(),
		Desktop:            DefaultDesktopConfig(),
	}
}

// ResolveActiveDBPath selects the database path to open by default when no explicit -db flag is given.
// When preferSynced is true, any existing synced e-diary profile is preferred over the local fallback DB.
func (c Config) ResolveActiveDBPath(baseDBPath string, preferSynced bool) string {
	fileExists := func(p string) bool {
		if strings.TrimSpace(p) == "" {
			return false
		}
		info, err := os.Stat(p)
		return err == nil && !info.IsDir()
	}

	// 1. If the active profile is explicitly set to a synced profile whose DB exists, always use it.
	if c.ActiveProfileID != "" {
		for _, p := range c.Profiles {
			if p.ID == c.ActiveProfileID && p.Kind == "synced" && fileExists(p.DBPath) {
				return p.DBPath
			}
		}
	}

	// 2. When preferring synced data (default for CLI/TUI/bot/MCP or unset active profile),
	//    pick the first existing synced profile DB if one is available.
	if preferSynced || c.ActiveProfileID == "" {
		for _, p := range c.Profiles {
			if p.Kind == "synced" && fileExists(p.DBPath) {
				return p.DBPath
			}
		}
	}

	// 3. Otherwise respect an existing explicitly active profile (e.g. a secondary local profile).
	if c.ActiveProfileID != "" && c.ActiveProfileID != "local" {
		for _, p := range c.Profiles {
			if p.ID == c.ActiveProfileID && fileExists(p.DBPath) {
				return p.DBPath
			}
		}
	}

	// 4. Fall back to the local base DB path.
	return baseDBPath
}

// FilePath returns the default user configuration path (~/.config/ediary/config.json).
func FilePath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "ediary", "config.json")
}

// Load reads ~/.config/ediary/config.json, falling back to Default() on missing or invalid files.
func Load() Config {
	cfg, _ := LoadWithStatus()
	return cfg
}

// LoadWithStatus reads ~/.config/ediary/config.json and reports whether it was loaded or produced a warning.
func LoadWithStatus() (Config, LoadStatus) {
	p := FilePath()
	if p == "" {
		return Default(), LoadStatus{}
	}
	return LoadFromWithStatus(p)
}

// LoadFrom reads a JSON config from path, falling back to Default() on any read or parse error.
func LoadFrom(path string) Config {
	cfg, _ := LoadFromWithStatus(path)
	return cfg
}

// LoadFromWithStatus reads path and returns a populated LoadStatus with a clear warning
// if the file fails to parse or contains unsupported field values.
func LoadFromWithStatus(path string) (Config, LoadStatus) {
	st := LoadStatus{Path: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), st
		}
		st.Warning = fmt.Sprintf("config %s: %v (using defaults)", path, err)
		return Default(), st
	}
	cfg, warnings, err := parseStrictWithWarnings(raw)
	if err != nil {
		st.Warning = fmt.Sprintf("invalid config %s: %v (using defaults)", path, err)
		return Default(), st
	}
	st.Loaded = true
	if len(warnings) > 0 {
		st.Warning = fmt.Sprintf("config %s: %s", path, strings.Join(warnings, "; "))
	}
	return cfg, st
}

// Save writes cfg atomically to ~/.config/ediary/config.json with strict 0600 permissions on Unix.
func Save(cfg Config) (string, error) {
	p := FilePath()
	if p == "" {
		return "", fmt.Errorf("cannot determine home directory for config.json")
	}
	if err := SaveTo(p, cfg); err != nil {
		return "", err
	}
	return p, nil
}

// SaveTo writes cfg atomically to path with 0600 permissions so stored tokens are owner-readable only.
func SaveTo(path string, cfg Config) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("config path is empty")
	}
	cfg.Normalize()

	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, configDirPerm); err != nil {
			return fmt.Errorf("create config directory: %w", err)
		}
	}

	raw, err := json.Marshal(cfg, jsontext.WithIndent("  "))
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	raw = append(raw, '\n')

	tmp, err := os.CreateTemp(dir, ".ediary-cfg-*")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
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
		if err := os.Chmod(tmpPath, configFilePerm); err != nil {
			return err
		}
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}

// Location returns the configured IANA *time.Location or time.Local when blank/invalid.
func (c Config) Location() *time.Location {
	tz := strings.TrimSpace(c.Timezone)
	if tz == "" || strings.EqualFold(tz, "local") {
		return time.Local
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Local
	}
	return loc
}

// NowFunc wraps base (or time.Now) so every timestamp is evaluated in c.Location().
func (c Config) NowFunc(base func() time.Time) func() time.Time {
	loc := c.Location()
	if base == nil {
		base = time.Now
	}
	return func() time.Time {
		return base().In(loc)
	}
}

// Normalize clamps and canonicalizes all Config fields prior to saving or runtime use.
func (c *Config) Normalize() {
	def := Default()
	if strings.TrimSpace(c.DefaultDB) == "" {
		c.DefaultDB = def.DefaultDB
	} else {
		c.DefaultDB = strings.TrimSpace(c.DefaultDB)
	}
	tz := strings.TrimSpace(c.Timezone)
	if tz == "" || strings.EqualFold(tz, "local") || !IsValidTimezone(tz) {
		c.Timezone = ""
	} else {
		c.Timezone = tz
	}
	if len(c.PomodoroPresets) == 0 {
		c.PomodoroPresets = slices.Clone(def.PomodoroPresets)
	} else {
		valid := make([]PomodoroPreset, 0, len(c.PomodoroPresets))
		for _, p := range c.PomodoroPresets {
			if p.Work >= 1 && p.Work <= 180 && p.Break >= 1 && p.Break <= 60 {
				valid = append(valid, p)
			}
		}
		if len(valid) == 0 {
			c.PomodoroPresets = slices.Clone(def.PomodoroPresets)
		} else {
			c.PomodoroPresets = valid
		}
	}
	if c.AttendanceWarnThreshold < 1 || c.AttendanceWarnThreshold > 50 {
		c.AttendanceWarnThreshold = def.AttendanceWarnThreshold
	}
	if len(c.CategoryWeights) == 0 {
		c.CategoryWeights = def.CategoryWeights
	} else {
		clean := make(map[string]float64, len(def.CategoryWeights)+len(c.CategoryWeights))
		for k, v := range def.CategoryWeights {
			clean[k] = v
		}
		for k, v := range c.CategoryWeights {
			cat := domain.NormalizeGradeCategory(k)
			if cat == domain.GradeCatNone || math.IsNaN(v) || math.IsInf(v, 0) {
				continue
			}
			if v >= domain.MinWeight && v <= domain.MaxWeight {
				clean[cat] = domain.NormalizeWeight(v)
			}
		}
		c.CategoryWeights = clean
	}
	if c.FocusGoalDailyMin < 0 || c.FocusGoalDailyMin > 1440 {
		c.FocusGoalDailyMin = def.FocusGoalDailyMin
	}
	if c.FocusGoalWeeklyMin < 0 || c.FocusGoalWeeklyMin > 10080 {
		c.FocusGoalWeeklyMin = def.FocusGoalWeeklyMin
	}
	if c.RestWeekdays != nil {
		seen := [7]bool{}
		clean := make([]int, 0, len(c.RestWeekdays))
		for _, wd := range c.RestWeekdays {
			if wd >= 0 && wd <= 6 && !seen[wd] {
				seen[wd] = true
				clean = append(clean, wd)
			}
		}
		c.RestWeekdays = clean
	} else {
		c.RestWeekdays = []int{}
	}
	c.OnEventHook = strings.TrimSpace(c.OnEventHook)

	c.Telegram.Token = strings.TrimSpace(c.Telegram.Token)
	base := strings.TrimRight(strings.TrimSpace(c.Telegram.APIBaseURL), "/")
	if !IsValidHTTPURL(base) {
		base = DefaultTelegramAPIBaseURL
	}
	c.Telegram.APIBaseURL = base

	proxy := strings.TrimSpace(c.Telegram.ProxyURL)
	if proxy != "" && !IsValidProxyURL(proxy) {
		proxy = ""
	}
	c.Telegram.ProxyURL = proxy

	if len(c.Telegram.AllowedUserIDs) > 0 {
		uniq := make([]int64, 0, len(c.Telegram.AllowedUserIDs))
		for _, id := range c.Telegram.AllowedUserIDs {
			if id > 0 && !slices.Contains(uniq, id) {
				uniq = append(uniq, id)
			}
		}
		c.Telegram.AllowedUserIDs = uniq
	}
	if c.Telegram.PollTimeoutSec < 1 || c.Telegram.PollTimeoutSec > 60 {
		c.Telegram.PollTimeoutSec = DefaultTelegramPollTimeout
	}
	if norm, ok := NormalizeReminderClock(c.Telegram.Reminders.MorningTime); ok {
		c.Telegram.Reminders.MorningTime = norm
	} else {
		c.Telegram.Reminders.MorningTime = DefaultMorningReminderTime
	}
	if norm, ok := NormalizeReminderClock(c.Telegram.Reminders.EveningTime); ok {
		c.Telegram.Reminders.EveningTime = norm
	} else {
		c.Telegram.Reminders.EveningTime = DefaultEveningReminderTime
	}
	if c.Telegram.Reminders.BeforeLessonMin < 0 || c.Telegram.Reminders.BeforeLessonMin > 60 {
		c.Telegram.Reminders.BeforeLessonMin = 0
	}

	addr := strings.TrimSpace(c.Web.Addr)
	if !IsValidListenAddr(addr) {
		addr = DefaultWebAddr
	}
	c.Web.Addr = addr
	c.Web.Token = strings.TrimSpace(c.Web.Token)
	c.Web.CalendarToken = strings.TrimSpace(c.Web.CalendarToken)

	if strings.EqualFold(strings.TrimSpace(c.UIMode), UIModeAdvanced) {
		c.UIMode = UIModeAdvanced
	} else {
		c.UIMode = UIModeSimple
	}
	c.Theme = strings.TrimSpace(c.Theme)
	if c.Theme == "" {
		c.Theme = "dark"
	}
	if c.Desktop.LanPort < 0 || c.Desktop.LanPort > 65535 {
		c.Desktop.LanPort = 8765
	}
	if c.Desktop.LanPort == 0 {
		c.Desktop.LanPort = 8765
	}
	if len(c.Providers) > 0 {
		clean := make(map[string]ProviderConfig, len(c.Providers))
		for k, v := range c.Providers {
			pk := strings.ToLower(strings.TrimSpace(k))
			if pk == "" {
				continue
			}
			if v.PollIntervalMin < 0 || v.PollIntervalMin > 1440 {
				v.PollIntervalMin = 30
			}
			v.Token = strings.TrimSpace(v.Token)
			v.Cookies = strings.TrimSpace(v.Cookies)
			v.UserAgent = strings.TrimSpace(v.UserAgent)
			clean[pk] = v
		}
		c.Providers = clean
	}
}

// Parse decodes raw JSON into a validated Config merged on top of Default().
func Parse(raw []byte) Config {
	cfg, err := ParseStrict(raw)
	if err != nil {
		return Default()
	}
	return cfg
}

// NormalizeReminderClock parses "" (disabled) or HH:MM into canonical 24h HH:MM.
func NormalizeReminderClock(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", true
	}
	t, err := time.Parse("15:04", trimmed)
	if err != nil {
		return "", false
	}
	return t.Format("15:04"), true
}

// IsValidHTTPURL reports whether raw is a syntactically valid http:// or https:// URL with a host.
func IsValidHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return true
	default:
		return false
	}
}

// IsValidProxyURL reports whether raw is a supported http://, https://, socks5://, or socks5h:// proxy URL.
func IsValidProxyURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
		return true
	default:
		return false
	}
}

// IsValidTimezone reports whether raw is blank, "Local", or a loadable IANA timezone identifier.
func IsValidTimezone(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "local") {
		return true
	}
	_, err := time.LoadLocation(s)
	return err == nil
}

// IsValidListenAddr reports whether raw is a valid host:port TCP bind address.
func IsValidListenAddr(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	_, portStr, err := net.SplitHostPort(raw)
	if err != nil {
		return false
	}
	port, err := strconv.Atoi(portStr)
	return err == nil && port >= 0 && port <= 65535
}

// ParseAllowedUserIDs parses a comma/space-separated list of positive Telegram user IDs.
func ParseAllowedUserIDs(raw string) ([]int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	tokens := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t'
	})
	out := make([]int64, 0, len(tokens))
	for _, tok := range tokens {
		id, err := strconv.ParseInt(tok, 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("invalid Telegram user ID %q", tok)
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

// FormatAllowedUserIDs formats allowed user IDs as a comma-separated string for form editing.
func FormatAllowedUserIDs(ids []int64) string {
	if len(ids) == 0 {
		return ""
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ", ")
}

// ParsePomodoroPresets parses a comma/space-separated list of "work/break" pairs (e.g. "25/5, 50/10, 15/3").
func ParsePomodoroPresets(raw string) ([]PomodoroPreset, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("at least one preset is required (e.g. 25/5, 50/10)")
	}
	tokens := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t'
	})
	out := make([]PomodoroPreset, 0, len(tokens))
	for _, tok := range tokens {
		parts := strings.Split(tok, "/")
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid preset %q (use work/break, e.g. 25/5)", tok)
		}
		work, errW := strconv.Atoi(strings.TrimSpace(parts[0]))
		brk, errB := strconv.Atoi(strings.TrimSpace(parts[1]))
		if errW != nil || errB != nil || work < 1 || work > 180 || brk < 1 || brk > 60 {
			return nil, fmt.Errorf("preset %q out of range (work 1..180, break 1..60)", tok)
		}
		out = append(out, PomodoroPreset{Work: work, Break: brk})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("at least one preset is required")
	}
	return out, nil
}

// FormatPomodoroPresets renders Pomodoro presets as "25/5, 50/10, 15/3".
func FormatPomodoroPresets(presets []PomodoroPreset) string {
	if len(presets) == 0 {
		return ""
	}
	parts := make([]string, len(presets))
	for i, p := range presets {
		parts[i] = fmt.Sprintf("%d/%d", p.Work, p.Break)
	}
	return strings.Join(parts, ", ")
}

// ParseRestWeekdays parses comma/space-separated weekday indices (0=Mon..6=Sun) or EN/RU weekday names.
func ParseRestWeekdays(raw string) ([]int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "none") || strings.EqualFold(trimmed, "нет") || trimmed == "-" {
		return []int{}, nil
	}
	tokens := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t'
	})
	seen := [7]bool{}
	out := make([]int, 0, len(tokens))
	for _, tok := range tokens {
		var wd int
		switch strings.ToLower(strings.TrimSpace(tok)) {
		case "0", "mon", "monday", "пн", "понедельник":
			wd = 0
		case "1", "tue", "tues", "tuesday", "вт", "вторник":
			wd = 1
		case "2", "wed", "wednesday", "ср", "среда":
			wd = 2
		case "3", "thu", "thur", "thursday", "чт", "четверг":
			wd = 3
		case "4", "fri", "friday", "пт", "пятница":
			wd = 4
		case "5", "sat", "saturday", "сб", "суббота":
			wd = 5
		case "6", "sun", "sunday", "вс", "воскресенье":
			wd = 6
		default:
			return nil, fmt.Errorf("invalid weekday %q (use 0..6 or Mon..Sun)", tok)
		}
		if !seen[wd] {
			seen[wd] = true
			out = append(out, wd)
		}
	}
	slices.Sort(out)
	return out, nil
}

// FormatRestWeekdays formats weekday indices (0..6) using short labels or numeric indices.
func FormatRestWeekdays(days []int, labels [7]string) string {
	if len(days) == 0 {
		return ""
	}
	parts := make([]string, 0, len(days))
	for _, wd := range days {
		if wd >= 0 && wd <= 6 {
			if labels[wd] != "" {
				parts = append(parts, labels[wd])
			} else {
				parts = append(parts, strconv.Itoa(wd))
			}
		}
	}
	return strings.Join(parts, ", ")
}

// MaskToken redacts the secret part of a Telegram bot token for safe UI display.
func MaskToken(token string) string {
	tok := strings.TrimSpace(token)
	if tok == "" {
		return ""
	}
	if colon := strings.IndexByte(tok, ':'); colon > 0 && colon < len(tok)-1 {
		prefix := tok[:colon+1]
		secret := []rune(tok[colon+1:])
		if len(secret) <= 6 {
			return prefix + "••••••"
		}
		return prefix + "••••••" + string(secret[len(secret)-4:])
	}
	r := []rune(tok)
	if len(r) <= 8 {
		return "••••••••"
	}
	return string(r[:3]) + "••••••" + string(r[len(r)-4:])
}

// ParseStrict decodes raw JSON into a validated Config, returning an error if the JSON syntax is invalid.
func ParseStrict(raw []byte) (Config, error) {
	cfg, _, err := parseStrictWithWarnings(raw)
	return cfg, err
}

func parseStrictWithWarnings(raw []byte) (Config, []string, error) {
	def := Default()
	var parsed struct {
		DefaultDB               *string            `json:"default_db"`
		ActiveProfileID         *string            `json:"active_profile_id"`
		Profiles                []ProfileEntry     `json:"profiles"`
		Timezone                *string            `json:"timezone"`
		UIMode                  *string            `json:"ui_mode"`
		EnabledModules          map[string]bool    `json:"enabled_modules"`
		OnboardingDone          *bool              `json:"onboarding_done"`
		Theme                   *string            `json:"theme"`
		PomodoroPresets         []PomodoroPreset   `json:"pomodoro_presets"`
		AttendanceWarnThreshold *int               `json:"attendance_warn_threshold"`
		CategoryWeights         map[string]float64 `json:"category_weights"`
		FocusGoalDailyMin       *int               `json:"focus_goal_daily_min"`
		FocusGoalWeeklyMin      *int               `json:"focus_goal_weekly_min"`
		RestWeekdays            *[]int             `json:"rest_weekdays"`
		ConfirmDestructive      *bool              `json:"confirm_destructive"`
		AutoBackupDaily         *bool              `json:"auto_backup_daily"`
		CloudSyncDir            *string            `json:"cloud_sync_dir"`
		CheckUpdates            *bool              `json:"check_updates"`
		OfflineMode             *bool              `json:"offline_mode"`
		PrivacyMode             *bool              `json:"privacy_mode"`
		PinHash                 *string            `json:"pin_hash"`
		PinRecoveryHash         *string            `json:"pin_recovery_hash"`
		OnEventHook             *string            `json:"on_event_hook"`
		Telegram                *struct {
			Token          *string `json:"token"`
			APIBaseURL     *string `json:"api_base_url"`
			ProxyURL       *string `json:"proxy_url"`
			AllowedUserIDs []int64 `json:"allowed_user_ids"`
			PollTimeoutSec *int    `json:"poll_timeout_sec"`
			Reminders      *struct {
				Enabled         *bool   `json:"enabled"`
				MorningTime     *string `json:"morning_time"`
				EveningTime     *string `json:"evening_time"`
				BeforeLessonMin *int    `json:"before_lesson_min"`
			} `json:"reminders"`
		} `json:"telegram"`
		Web *struct {
			Addr          *string `json:"addr"`
			Token         *string `json:"token"`
			CalendarToken *string `json:"calendar_token"`
		} `json:"web"`
		Desktop *struct {
			LaunchAtLogin        *bool   `json:"launch_at_login"`
			MinimizeToTray       *bool   `json:"minimize_to_tray"`
			Notifications        *bool   `json:"notifications"`
			LanAccess            *bool   `json:"lan_access"`
			LanPort              *int    `json:"lan_port"`
			QuickCaptureHotkey   *string `json:"quick_capture_hotkey"`
			QuietHoursEnabled    *bool   `json:"quiet_hours_enabled"`
			QuietHoursStart      *string `json:"quiet_hours_start"`
			QuietHoursEnd        *string `json:"quiet_hours_end"`
			EveningDigestEnabled *bool   `json:"evening_digest_enabled"`
			EveningDigestTime    *string `json:"evening_digest_time"`
		} `json:"desktop"`
		CalDAV *struct {
			Enabled    *bool   `json:"enabled"`
			URL        *string `json:"url"`
			Username   *string `json:"username"`
			LastSyncAt *string `json:"last_sync_at"`
			LastError  *string `json:"last_error"`
		} `json:"caldav"`
		Providers map[string]ProviderConfig `json:"providers"`
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return def, nil, fmt.Errorf("config must be a JSON object")
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return def, nil, err
	}

	var warnings []string
	cfg := def
	if parsed.DefaultDB != nil {
		if db := strings.TrimSpace(*parsed.DefaultDB); db != "" {
			cfg.DefaultDB = db
		}
	}
	if parsed.ActiveProfileID != nil {
		cfg.ActiveProfileID = strings.TrimSpace(*parsed.ActiveProfileID)
	}
	if len(parsed.Profiles) > 0 {
		clean := make([]ProfileEntry, 0, len(parsed.Profiles))
		for _, p := range parsed.Profiles {
			p.ID = strings.TrimSpace(p.ID)
			p.Name = strings.TrimSpace(p.Name)
			p.DBPath = strings.TrimSpace(p.DBPath)
			p.Kind = strings.ToLower(strings.TrimSpace(p.Kind))
			if p.Kind != "synced" {
				p.Kind = "local"
			}
			if p.ID != "" && p.DBPath != "" {
				clean = append(clean, p)
			}
		}
		cfg.Profiles = clean
	}

	if parsed.Timezone != nil {
		tz := strings.TrimSpace(*parsed.Timezone)
		if tz == "" || strings.EqualFold(tz, "local") {
			cfg.Timezone = ""
		} else if IsValidTimezone(tz) {
			cfg.Timezone = tz
		} else {
			warnings = append(warnings, fmt.Sprintf("invalid timezone %q (falling back to Local)", tz))
		}
	}

	if len(parsed.PomodoroPresets) > 0 {
		valid := make([]PomodoroPreset, 0, len(parsed.PomodoroPresets))
		for _, p := range parsed.PomodoroPresets {
			if p.Work >= 1 && p.Work <= 180 && p.Break >= 1 && p.Break <= 60 {
				valid = append(valid, p)
			}
		}
		if len(valid) > 0 {
			cfg.PomodoroPresets = valid
		}
	}

	if parsed.AttendanceWarnThreshold != nil {
		t := *parsed.AttendanceWarnThreshold
		if t >= 1 && t <= 50 {
			cfg.AttendanceWarnThreshold = t
		}
	}

	if len(parsed.CategoryWeights) > 0 {
		for k, v := range parsed.CategoryWeights {
			cat := domain.NormalizeGradeCategory(k)
			if cat == domain.GradeCatNone || math.IsNaN(v) || math.IsInf(v, 0) {
				continue
			}
			if v >= domain.MinWeight && v <= domain.MaxWeight {
				cfg.CategoryWeights[cat] = domain.NormalizeWeight(v)
			}
		}
	}

	if parsed.FocusGoalDailyMin != nil {
		v := *parsed.FocusGoalDailyMin
		if v >= 0 && v <= 1440 {
			cfg.FocusGoalDailyMin = v
		}
	}

	if parsed.FocusGoalWeeklyMin != nil {
		v := *parsed.FocusGoalWeeklyMin
		if v >= 0 && v <= 10080 {
			cfg.FocusGoalWeeklyMin = v
		}
	}

	if parsed.RestWeekdays != nil {
		seen := [7]bool{}
		clean := make([]int, 0, len(*parsed.RestWeekdays))
		for _, wd := range *parsed.RestWeekdays {
			if wd >= 0 && wd <= 6 && !seen[wd] {
				seen[wd] = true
				clean = append(clean, wd)
			}
		}
		cfg.RestWeekdays = clean
	}

	if parsed.ConfirmDestructive != nil {
		cfg.ConfirmDestructive = *parsed.ConfirmDestructive
	}
	if parsed.AutoBackupDaily != nil {
		cfg.AutoBackupDaily = *parsed.AutoBackupDaily
	}
	if parsed.CloudSyncDir != nil {
		cfg.CloudSyncDir = strings.TrimSpace(*parsed.CloudSyncDir)
	}
	if parsed.CheckUpdates != nil {
		cfg.CheckUpdates = *parsed.CheckUpdates
	}

	if parsed.OnEventHook != nil {
		cfg.OnEventHook = strings.TrimSpace(*parsed.OnEventHook)
	}

	if tg := parsed.Telegram; tg != nil {
		if tg.Token != nil {
			cfg.Telegram.Token = strings.TrimSpace(*tg.Token)
		}
		if tg.APIBaseURL != nil {
			base := strings.TrimRight(strings.TrimSpace(*tg.APIBaseURL), "/")
			if IsValidHTTPURL(base) {
				cfg.Telegram.APIBaseURL = base
			} else if base != "" {
				warnings = append(warnings, fmt.Sprintf("invalid telegram.api_base_url %q (use http:// or https://)", base))
			}
		}
		if tg.ProxyURL != nil {
			proxy := strings.TrimSpace(*tg.ProxyURL)
			if proxy == "" {
				cfg.Telegram.ProxyURL = ""
			} else if IsValidProxyURL(proxy) {
				cfg.Telegram.ProxyURL = proxy
			} else {
				warnings = append(warnings, fmt.Sprintf("invalid telegram.proxy_url %q (supported schemes: http://, https://, socks5://, socks5h://); ignoring proxy_url", proxy))
			}
		}
		if len(tg.AllowedUserIDs) > 0 {
			uniq := make([]int64, 0, len(tg.AllowedUserIDs))
			for _, id := range tg.AllowedUserIDs {
				if id > 0 && !slices.Contains(uniq, id) {
					uniq = append(uniq, id)
				}
			}
			cfg.Telegram.AllowedUserIDs = uniq
		}
		if tg.PollTimeoutSec != nil {
			v := *tg.PollTimeoutSec
			if v >= 1 && v <= 60 {
				cfg.Telegram.PollTimeoutSec = v
			}
		}
		if rem := tg.Reminders; rem != nil {
			if rem.Enabled != nil {
				cfg.Telegram.Reminders.Enabled = *rem.Enabled
			}
			if rem.MorningTime != nil {
				if norm, ok := NormalizeReminderClock(*rem.MorningTime); ok {
					cfg.Telegram.Reminders.MorningTime = norm
				}
			}
			if rem.EveningTime != nil {
				if norm, ok := NormalizeReminderClock(*rem.EveningTime); ok {
					cfg.Telegram.Reminders.EveningTime = norm
				}
			}
			if rem.BeforeLessonMin != nil {
				v := *rem.BeforeLessonMin
				if v >= 0 && v <= 60 {
					cfg.Telegram.Reminders.BeforeLessonMin = v
				}
			}
		}
	}

	if w := parsed.Web; w != nil {
		if w.Addr != nil {
			addr := strings.TrimSpace(*w.Addr)
			if addr != "" {
				if IsValidListenAddr(addr) {
					cfg.Web.Addr = addr
				} else {
					warnings = append(warnings, fmt.Sprintf("invalid web.addr %q (expected host:port); using %s", addr, DefaultWebAddr))
				}
			}
		}
		if w.Token != nil {
			cfg.Web.Token = strings.TrimSpace(*w.Token)
		}
		if w.CalendarToken != nil {
			cfg.Web.CalendarToken = strings.TrimSpace(*w.CalendarToken)
		}
	}
	if parsed.UIMode != nil {
		if strings.EqualFold(strings.TrimSpace(*parsed.UIMode), UIModeAdvanced) {
			cfg.UIMode = UIModeAdvanced
		} else {
			cfg.UIMode = UIModeSimple
		}
	}
	if len(parsed.EnabledModules) > 0 {
		cfg.EnabledModules = make(map[string]bool, len(parsed.EnabledModules))
		for k, v := range parsed.EnabledModules {
			cfg.EnabledModules[strings.ToLower(strings.TrimSpace(k))] = v
		}
	}
	if parsed.OnboardingDone != nil {
		cfg.OnboardingDone = *parsed.OnboardingDone
	}
	if parsed.Theme != nil && strings.TrimSpace(*parsed.Theme) != "" {
		cfg.Theme = strings.TrimSpace(*parsed.Theme)
	}
	if parsed.PrivacyMode != nil {
		cfg.PrivacyMode = *parsed.PrivacyMode
	}
	if parsed.OfflineMode != nil {
		cfg.OfflineMode = *parsed.OfflineMode
	}
	if parsed.PinHash != nil {
		cfg.PinHash = strings.TrimSpace(*parsed.PinHash)
	}
	if parsed.PinRecoveryHash != nil {
		cfg.PinRecoveryHash = strings.TrimSpace(*parsed.PinRecoveryHash)
	}
	if dsk := parsed.Desktop; dsk != nil {
		if dsk.LaunchAtLogin != nil {
			cfg.Desktop.LaunchAtLogin = *dsk.LaunchAtLogin
		}
		if dsk.MinimizeToTray != nil {
			cfg.Desktop.MinimizeToTray = *dsk.MinimizeToTray
		}
		if dsk.Notifications != nil {
			cfg.Desktop.Notifications = *dsk.Notifications
		}
		if dsk.LanAccess != nil {
			cfg.Desktop.LanAccess = *dsk.LanAccess
		}
		if dsk.LanPort != nil && *dsk.LanPort >= 1 && *dsk.LanPort <= 65535 {
			cfg.Desktop.LanPort = *dsk.LanPort
		}
		if dsk.QuickCaptureHotkey != nil {
			cfg.Desktop.QuickCaptureHotkey = strings.TrimSpace(*dsk.QuickCaptureHotkey)
		}
		if dsk.QuietHoursEnabled != nil {
			cfg.Desktop.QuietHoursEnabled = *dsk.QuietHoursEnabled
		}
		if dsk.QuietHoursStart != nil {
			cfg.Desktop.QuietHoursStart = strings.TrimSpace(*dsk.QuietHoursStart)
		}
		if dsk.QuietHoursEnd != nil {
			cfg.Desktop.QuietHoursEnd = strings.TrimSpace(*dsk.QuietHoursEnd)
		}
		if dsk.EveningDigestEnabled != nil {
			cfg.Desktop.EveningDigestEnabled = *dsk.EveningDigestEnabled
		}
		if dsk.EveningDigestTime != nil {
			cfg.Desktop.EveningDigestTime = strings.TrimSpace(*dsk.EveningDigestTime)
		}
	}
	if parsed.CalDAV != nil {
		if parsed.CalDAV.Enabled != nil {
			cfg.CalDAV.Enabled = *parsed.CalDAV.Enabled
		}
		if parsed.CalDAV.URL != nil {
			cfg.CalDAV.URL = strings.TrimSpace(*parsed.CalDAV.URL)
		}
		if parsed.CalDAV.Username != nil {
			cfg.CalDAV.Username = strings.TrimSpace(*parsed.CalDAV.Username)
		}
		if parsed.CalDAV.LastSyncAt != nil {
			cfg.CalDAV.LastSyncAt = strings.TrimSpace(*parsed.CalDAV.LastSyncAt)
		}
		if parsed.CalDAV.LastError != nil {
			cfg.CalDAV.LastError = strings.TrimSpace(*parsed.CalDAV.LastError)
		}
	}
	if len(parsed.Providers) > 0 {
		cfg.Providers = make(map[string]ProviderConfig, len(parsed.Providers))
		for k, v := range parsed.Providers {
			pk := strings.ToLower(strings.TrimSpace(k))
			if pk == "" {
				continue
			}
			v.Token = strings.TrimSpace(v.Token)
			v.Cookies = strings.TrimSpace(v.Cookies)
			v.UserAgent = strings.TrimSpace(v.UserAgent)
			cfg.Providers[pk] = v
		}
	}

	return cfg, warnings, nil
}

// DefaultWeightForCategory returns the configured weight for cat, falling back to domain defaults.
func (c Config) DefaultWeightForCategory(cat string) float64 {
	norm := domain.NormalizeGradeCategory(cat)
	if norm == domain.GradeCatNone {
		return 0
	}
	if c.CategoryWeights != nil {
		if w, ok := c.CategoryWeights[norm]; ok && w >= domain.MinWeight && w <= domain.MaxWeight {
			return domain.NormalizeWeight(w)
		}
	}
	return domain.DefaultWeightForCategory(norm)
}

// ResolveTelegramToken returns the bot token prioritizing EDIARY_TG_TOKEN over config.json,
// along with whether the token was sourced from config.json.
func (c Config) ResolveTelegramToken() (token string, fromConfig bool) {
	return c.ResolveTelegramTokenWithEnv(os.Getenv)
}

// ResolveTelegramTokenWithEnv resolves the bot token using a custom env lookup (for testing).
func (c Config) ResolveTelegramTokenWithEnv(getenv func(string) string) (token string, fromConfig bool) {
	if getenv != nil {
		if envTok := strings.TrimSpace(getenv(EnvTelegramToken)); envTok != "" {
			return envTok, false
		}
	}
	if cfgTok := strings.TrimSpace(c.Telegram.Token); cfgTok != "" {
		return cfgTok, true
	}
	return "", false
}

// ResolveWebToken returns the local Web API bearer token prioritizing EDIARY_WEB_TOKEN over config.json.
func (c Config) ResolveWebToken() (token string, fromConfig bool) {
	return c.ResolveWebTokenWithEnv(os.Getenv)
}

// ResolveWebTokenWithEnv resolves the local Web API bearer token using a custom env lookup.
func (c Config) ResolveWebTokenWithEnv(getenv func(string) string) (token string, fromConfig bool) {
	if getenv != nil {
		if envTok := strings.TrimSpace(getenv(EnvWebToken)); envTok != "" {
			return envTok, false
		}
	}
	if cfgTok := strings.TrimSpace(c.Web.Token); cfgTok != "" {
		return cfgTok, true
	}
	return "", false
}

// ResolveCalendarToken returns the isolated read-only ICS feed token prioritizing EDIARY_CALENDAR_TOKEN.
func (c Config) ResolveCalendarToken() (token string, fromConfig bool) {
	return c.ResolveCalendarTokenWithEnv(os.Getenv)
}

// ResolveCalendarTokenWithEnv resolves the ICS feed token using a custom env lookup.
func (c Config) ResolveCalendarTokenWithEnv(getenv func(string) string) (token string, fromConfig bool) {
	if getenv != nil {
		if envTok := strings.TrimSpace(getenv(EnvCalendarToken)); envTok != "" {
			return envTok, false
		}
	}
	if cfgTok := strings.TrimSpace(c.Web.CalendarToken); cfgTok != "" {
		return cfgTok, true
	}
	return "", false
}

// CheckConfigFilePermissions returns a warning on Unix if path has group/other permissions wider than 0600.
func CheckConfigFilePermissions(path string) string {
	if runtime.GOOS == "windows" || strings.TrimSpace(path) == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	perm := info.Mode().Perm()
	if perm&0o077 != 0 {
		return fmt.Sprintf("config file %s has permissions %04o while containing secrets; run: chmod 600 %s", path, perm, path)
	}
	return ""
}
