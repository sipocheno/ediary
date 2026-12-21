package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"ediary/internal/domain"
)

const (
	// EnvTelegramToken overrides telegram.token from config.json.
	EnvTelegramToken = "EDIARY_TG_TOKEN"

	DefaultTelegramAPIBaseURL  = "https://api.telegram.org"
	DefaultTelegramPollTimeout = 30
	DefaultMorningReminderTime = "07:30"
	DefaultEveningReminderTime = "19:30"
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

// TelegramConfig holds local Telegram bot settings loaded from ~/.config/ediary/config.json.
// Secrets are never written into diary.db.
type TelegramConfig struct {
	Token          string                  `json:"token"`
	APIBaseURL     string                  `json:"api_base_url"`
	ProxyURL       string                  `json:"proxy_url"`
	AllowedUserIDs []int64                 `json:"allowed_user_ids"`
	PollTimeoutSec int                     `json:"poll_timeout_sec"`
	Reminders      TelegramRemindersConfig `json:"reminders"`
}

// Config holds user-customizable defaults loaded from ~/.config/ediary/config.json.
type Config struct {
	DefaultDB               string             `json:"default_db"`
	PomodoroPresets         []PomodoroPreset   `json:"pomodoro_presets"`
	AttendanceWarnThreshold int                `json:"attendance_warn_threshold"`
	CategoryWeights         map[string]float64 `json:"category_weights"`
	FocusGoalDailyMin       int                `json:"focus_goal_daily_min"`
	FocusGoalWeeklyMin      int                `json:"focus_goal_weekly_min"`
	Telegram                TelegramConfig     `json:"telegram"`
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

// Default returns the built-in safe configuration.
func Default() Config {
	return Config{
		DefaultDB: "diary.db",
		PomodoroPresets: []PomodoroPreset{
			{Work: 25, Break: 5},
			{Work: 50, Break: 10},
			{Work: 15, Break: 3},
		},
		AttendanceWarnThreshold: domain.AttendanceUnexcusedWarnThreshold,
		CategoryWeights: map[string]float64{
			domain.GradeCatHW:        0.5,
			domain.GradeCatClasswork: 1.0,
			domain.GradeCatQuiz:      1.5,
			domain.GradeCatTest:      2.0,
			domain.GradeCatExam:      3.0,
		},
		FocusGoalDailyMin:  domain.DefaultFocusDailyGoalMin,
		FocusGoalWeeklyMin: domain.DefaultFocusWeeklyGoalMin,
		Telegram:           DefaultTelegramConfig(),
	}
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
// if the file fails to parse or contains unsupported field values (such as socks5:// proxy_url).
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

// Parse decodes raw JSON into a validated Config merged on top of Default().
func Parse(raw []byte) Config {
	cfg, err := ParseStrict(raw)
	if err != nil {
		return Default()
	}
	return cfg
}

func parseReminderClock(raw string) (string, bool) {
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

func isValidHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return true
	default:
		return false
	}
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
		PomodoroPresets         []PomodoroPreset   `json:"pomodoro_presets"`
		AttendanceWarnThreshold *int               `json:"attendance_warn_threshold"`
		CategoryWeights         map[string]float64 `json:"category_weights"`
		FocusGoalDailyMin       *int               `json:"focus_goal_daily_min"`
		FocusGoalWeeklyMin      *int               `json:"focus_goal_weekly_min"`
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

	if tg := parsed.Telegram; tg != nil {
		if tg.Token != nil {
			cfg.Telegram.Token = strings.TrimSpace(*tg.Token)
		}
		if tg.APIBaseURL != nil {
			base := strings.TrimRight(strings.TrimSpace(*tg.APIBaseURL), "/")
			if isValidHTTPURL(base) {
				cfg.Telegram.APIBaseURL = base
			} else if base != "" {
				warnings = append(warnings, fmt.Sprintf("invalid telegram.api_base_url %q (use http:// or https://)", base))
			}
		}
		if tg.ProxyURL != nil {
			proxy := strings.TrimSpace(*tg.ProxyURL)
			if proxy == "" {
				cfg.Telegram.ProxyURL = ""
			} else if isValidHTTPURL(proxy) {
				cfg.Telegram.ProxyURL = proxy
			} else {
				u, parseErr := url.Parse(proxy)
				scheme := ""
				if parseErr == nil {
					scheme = strings.ToLower(u.Scheme)
				}
				if scheme == "socks5" || scheme == "socks5h" {
					warnings = append(warnings, fmt.Sprintf("telegram.proxy_url %q uses unsupported %s:// scheme (only http:// and https:// proxies are supported); ignoring proxy_url", proxy, scheme))
				} else {
					warnings = append(warnings, fmt.Sprintf("invalid telegram.proxy_url %q (only http:// and https:// proxies are supported); ignoring proxy_url", proxy))
				}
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
				if norm, ok := parseReminderClock(*rem.MorningTime); ok {
					cfg.Telegram.Reminders.MorningTime = norm
				}
			}
			if rem.EveningTime != nil {
				if norm, ok := parseReminderClock(*rem.EveningTime); ok {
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
		return fmt.Sprintf("config file %s has permissions %04o while containing telegram.token; run: chmod 600 %s", path, perm, path)
	}
	return ""
}
