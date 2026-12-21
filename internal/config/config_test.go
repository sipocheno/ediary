package config

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"ediary/internal/domain"
)

func TestParseConfigOverridesAndValidation(t *testing.T) {
	raw := `{
		"default_db": "~/school/my_diary.db",
		"pomodoro_presets": [
			{"work": 30, "break": 5},
			{"work": 0, "break": 10},
			{"work": 45, "break": 15}
		],
		"attendance_warn_threshold": 5,
		"category_weights": {
			"hw": 0.75,
			"test": 2.5,
			"exam": 99.0,
			"unknown": 2.0
		},
		"focus_goal_daily_min": 90,
		"focus_goal_weekly_min": 0,
		"telegram": {
			"token": "  12345:secret-token  ",
			"api_base_url": "https://api.example.test///",
			"proxy_url": "http://127.0.0.1:7890",
			"allowed_user_ids": [101, -5, 0, 202, 101],
			"poll_timeout_sec": 45,
			"reminders": {
				"enabled": false,
				"morning_time": "7:05",
				"evening_time": "",
				"before_lesson_min": 10
			}
		}
	}`

	cfg, err := ParseStrict([]byte(raw))
	if err != nil {
		t.Fatalf("ParseStrict failed: %v", err)
	}
	if cfg.DefaultDB != "~/school/my_diary.db" {
		t.Fatalf("unexpected DefaultDB: %q", cfg.DefaultDB)
	}
	if len(cfg.PomodoroPresets) != 2 || cfg.PomodoroPresets[0].Work != 30 || cfg.PomodoroPresets[1].Work != 45 {
		t.Fatalf("unexpected PomodoroPresets: %+v", cfg.PomodoroPresets)
	}
	if cfg.AttendanceWarnThreshold != 5 {
		t.Fatalf("expected AttendanceWarnThreshold=5, got %d", cfg.AttendanceWarnThreshold)
	}
	if w := cfg.DefaultWeightForCategory(domain.GradeCatHW); w != 0.75 {
		t.Fatalf("expected hw weight 0.75, got %.2f", w)
	}
	if w := cfg.DefaultWeightForCategory(domain.GradeCatTest); w != 2.5 {
		t.Fatalf("expected test weight 2.5, got %.2f", w)
	}
	if w := cfg.DefaultWeightForCategory(domain.GradeCatExam); w != 3.0 {
		t.Fatalf("expected exam weight fallback 3.0, got %.2f", w)
	}
	if cfg.FocusGoalDailyMin != 90 || cfg.FocusGoalWeeklyMin != 0 {
		t.Fatalf("unexpected focus goals: daily=%d weekly=%d", cfg.FocusGoalDailyMin, cfg.FocusGoalWeeklyMin)
	}

	tg := cfg.Telegram
	if tg.Token != "12345:secret-token" || tg.APIBaseURL != "https://api.example.test" || tg.ProxyURL != "http://127.0.0.1:7890" {
		t.Fatalf("unexpected telegram urls/token: %+v", tg)
	}
	if !slices.Equal(tg.AllowedUserIDs, []int64{101, 202}) || tg.PollTimeoutSec != 45 {
		t.Fatalf("unexpected telegram users/timeout: %+v", tg)
	}
	if tg.Reminders.Enabled || tg.Reminders.MorningTime != "07:05" || tg.Reminders.EveningTime != "" || tg.Reminders.BeforeLessonMin != 10 {
		t.Fatalf("unexpected telegram reminders: %+v", tg.Reminders)
	}
}

func TestTelegramConfigInvalidFallbacksTokenPriorityAndPermissions(t *testing.T) {
	raw := `{
		"telegram": {
			"token": "cfg-token",
			"api_base_url": "ftp://invalid.host",
			"proxy_url": "not a url",
			"poll_timeout_sec": 999,
			"reminders": {
				"morning_time": "25:99",
				"evening_time": "bad",
				"before_lesson_min": 200
			}
		}
	}`
	cfg, err := ParseStrict([]byte(raw))
	if err != nil {
		t.Fatalf("ParseStrict failed: %v", err)
	}
	if cfg.Telegram.APIBaseURL != DefaultTelegramAPIBaseURL ||
		cfg.Telegram.ProxyURL != "" ||
		cfg.Telegram.PollTimeoutSec != DefaultTelegramPollTimeout ||
		cfg.Telegram.Reminders.MorningTime != DefaultMorningReminderTime ||
		cfg.Telegram.Reminders.EveningTime != DefaultEveningReminderTime ||
		cfg.Telegram.Reminders.BeforeLessonMin != 0 {
		t.Fatalf("invalid telegram fields did not fall back to defaults: %+v", cfg.Telegram)
	}

	// Token resolution priority: EDIARY_TG_TOKEN > config.json.
	tok, fromCfg := cfg.ResolveTelegramTokenWithEnv(func(k string) string {
		if k == EnvTelegramToken {
			return "env-token"
		}
		return ""
	})
	if tok != "env-token" || fromCfg {
		t.Fatalf("expected env token priority, got tok=%q fromCfg=%v", tok, fromCfg)
	}

	tok, fromCfg = cfg.ResolveTelegramTokenWithEnv(func(string) string { return "" })
	if tok != "cfg-token" || !fromCfg {
		t.Fatalf("expected config token fallback, got tok=%q fromCfg=%v", tok, fromCfg)
	}

	if runtime.GOOS != "windows" {
		dir := t.TempDir()
		p := filepath.Join(dir, "config.json")
		if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
			t.Fatalf("write config: %v", err)
		}
		if err := os.Chmod(p, 0o644); err != nil {
			t.Fatalf("chmod 0644: %v", err)
		}
		if warn := CheckConfigFilePermissions(p); !strings.Contains(warn, "chmod 600") {
			t.Fatalf("expected chmod 600 warning for 0644 file, got %q", warn)
		}
		if err := os.Chmod(p, 0o600); err != nil {
			t.Fatalf("chmod 0600: %v", err)
		}
		if warn := CheckConfigFilePermissions(p); warn != "" {
			t.Fatalf("expected no warning for 0600 file, got %q", warn)
		}
	}
}

func TestSocks5ProxyRejectedWithClearWarning(t *testing.T) {
	dir := t.TempDir()
	for _, proxyURL := range []string{"socks5://127.0.0.1:1080", "socks5h://127.0.0.1:1080"} {
		p := filepath.Join(dir, "socks.json")
		raw := `{"focus_goal_daily_min": 80, "telegram": {"proxy_url": "` + proxyURL + `"}}`
		if err := os.WriteFile(p, []byte(raw), 0o600); err != nil {
			t.Fatalf("write socks.json: %v", err)
		}
		cfg, st := LoadFromWithStatus(p)
		if !st.Loaded {
			t.Fatalf("expected config to still load valid fields alongside proxy warning")
		}
		if cfg.FocusGoalDailyMin != 80 {
			t.Fatalf("expected valid field focus_goal_daily_min=80 preserved, got %d", cfg.FocusGoalDailyMin)
		}
		if cfg.Telegram.ProxyURL != "" {
			t.Fatalf("expected %q to be rejected, got %q", proxyURL, cfg.Telegram.ProxyURL)
		}
		if !strings.Contains(st.Warning, "unsupported") || !strings.Contains(st.Warning, "http://") {
			t.Fatalf("expected clear warning for %q, got %q", proxyURL, st.Warning)
		}
	}
}

func TestLoadFromWithStatusMissingValidAndInvalidJSON(t *testing.T) {
	def := Default()
	dir := t.TempDir()

	// 1. Missing file: defaults, no warning, Loaded=false.
	missing, stMissing := LoadFromWithStatus(filepath.Join(dir, "does_not_exist.json"))
	if missing.DefaultDB != def.DefaultDB || stMissing.Loaded || stMissing.Warning != "" {
		t.Fatalf("unexpected status for missing config: %+v", stMissing)
	}

	// 2. Valid file: Loaded=true, no warning.
	validPath := filepath.Join(dir, "valid.json")
	if err := os.WriteFile(validPath, []byte(`{"focus_goal_daily_min": 75}`), 0o600); err != nil {
		t.Fatalf("write valid.json: %v", err)
	}
	validCfg, stValid := LoadFromWithStatus(validPath)
	if !stValid.Loaded || stValid.Warning != "" || validCfg.FocusGoalDailyMin != 75 {
		t.Fatalf("unexpected status for valid config: cfg=%+v st=%+v", validCfg, stValid)
	}

	// 3. Invalid JSON: falls back to defaults and surfaces a visible warning.
	badPath := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badPath, []byte("{not valid json"), 0o600); err != nil {
		t.Fatalf("write bad.json: %v", err)
	}
	badCfg, stBad := LoadFromWithStatus(badPath)
	if stBad.Loaded || !strings.Contains(stBad.Warning, "invalid config") || badCfg.FocusGoalDailyMin != def.FocusGoalDailyMin {
		t.Fatalf("expected warning and default fallback for bad config: cfg=%+v st=%+v", badCfg, stBad)
	}
}
