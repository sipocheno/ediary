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
		"rest_weekdays": [5, 6, 9, 5],
		"confirm_destructive": false,
		"on_event_hook": "echo $EDIARY_EVENT",
		"telegram": {
			"token": "  12345:secret-token-ABCD  ",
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
		},
		"web": {
			"addr": "127.0.0.1:9000",
			"token": "web-secret"
		}
	}`

	cfg, err := ParseStrict([]byte(raw))
	if err != nil {
		t.Fatalf("ParseStrict failed: %v", err)
	}
	if cfg.DefaultDB != "~/school/my_diary.db" || cfg.ConfirmDestructive || cfg.OnEventHook != "echo $EDIARY_EVENT" {
		t.Fatalf("unexpected top-level config fields: %+v", cfg)
	}
	if !slices.Equal(cfg.RestWeekdays, []int{5, 6}) {
		t.Fatalf("unexpected RestWeekdays: %+v", cfg.RestWeekdays)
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
	if tg.Token != "12345:secret-token-ABCD" || tg.APIBaseURL != "https://api.example.test" || tg.ProxyURL != "http://127.0.0.1:7890" {
		t.Fatalf("unexpected telegram urls/token: %+v", tg)
	}
	if !slices.Equal(tg.AllowedUserIDs, []int64{101, 202}) || tg.PollTimeoutSec != 45 {
		t.Fatalf("unexpected telegram users/timeout: %+v", tg)
	}
	if tg.Reminders.Enabled || tg.Reminders.MorningTime != "07:05" || tg.Reminders.EveningTime != "" || tg.Reminders.BeforeLessonMin != 10 {
		t.Fatalf("unexpected telegram reminders: %+v", tg.Reminders)
	}
	if cfg.Web.Addr != "127.0.0.1:9000" || cfg.Web.Token != "web-secret" {
		t.Fatalf("unexpected web config: %+v", cfg.Web)
	}
}

func TestSaveToAtomic0600MaskTokenAndAllowedUserIDs(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "nested", "config.json")

	cfg := Default()
	cfg.Telegram.Token = "987654321:AAH_super_secret_token_WXYZ"
	cfg.Telegram.ProxyURL = "http://127.0.0.1:8080"
	cfg.Telegram.AllowedUserIDs = []int64{111, 222}
	cfg.Telegram.Reminders.MorningTime = "08:00"
	cfg.Telegram.Reminders.BeforeLessonMin = 5
	cfg.Web.Token = "local-web-token"

	if err := SaveTo(cfgPath, cfg); err != nil {
		t.Fatalf("SaveTo failed: %v", err)
	}
	if runtime.GOOS != "windows" {
		if warn := CheckConfigFilePermissions(cfgPath); warn != "" {
			t.Fatalf("expected SaveTo to enforce 0600 permissions, got warning: %q", warn)
		}
	}

	loaded, st := LoadFromWithStatus(cfgPath)
	if !st.Loaded || st.Warning != "" {
		t.Fatalf("unexpected LoadFromWithStatus after SaveTo: %+v", st)
	}
	if loaded.Telegram.Token != cfg.Telegram.Token ||
		loaded.Telegram.ProxyURL != cfg.Telegram.ProxyURL ||
		!slices.Equal(loaded.Telegram.AllowedUserIDs, cfg.Telegram.AllowedUserIDs) ||
		loaded.Telegram.Reminders.MorningTime != "08:00" ||
		loaded.Telegram.Reminders.BeforeLessonMin != 5 ||
		loaded.Web.Token != "local-web-token" {
		t.Fatalf("SaveTo round-trip mismatch: %+v", loaded)
	}

	if masked := MaskToken(cfg.Telegram.Token); masked != "987654321:••••••WXYZ" {
		t.Fatalf("unexpected MaskToken output: %q", masked)
	}
	if masked := MaskToken(""); masked != "" {
		t.Fatalf("expected empty MaskToken for empty input, got %q", masked)
	}

	ids, err := ParseAllowedUserIDs("101, 202 101; 303")
	if err != nil || !slices.Equal(ids, []int64{101, 202, 303}) {
		t.Fatalf("ParseAllowedUserIDs failed: ids=%+v err=%v", ids, err)
	}
	if got := FormatAllowedUserIDs(ids); got != "101, 202, 303" {
		t.Fatalf("FormatAllowedUserIDs: got %q", got)
	}
	if _, err := ParseAllowedUserIDs("101, bad"); err == nil {
		t.Fatalf("expected ParseAllowedUserIDs error on non-numeric token")
	}
}

func TestTokenPriorityAndPermissionsWarning(t *testing.T) {
	cfg := Default()
	cfg.Telegram.Token = "cfg-token"
	cfg.Web.Token = "cfg-web"

	tok, fromCfg := cfg.ResolveTelegramTokenWithEnv(func(k string) string {
		if k == EnvTelegramToken {
			return "env-token"
		}
		return ""
	})
	if tok != "env-token" || fromCfg {
		t.Fatalf("expected env telegram token priority, got tok=%q fromCfg=%v", tok, fromCfg)
	}

	tok, fromCfg = cfg.ResolveTelegramTokenWithEnv(func(string) string { return "" })
	if tok != "cfg-token" || !fromCfg {
		t.Fatalf("expected config telegram token fallback, got tok=%q fromCfg=%v", tok, fromCfg)
	}

	wtok, wFromCfg := cfg.ResolveWebTokenWithEnv(func(k string) string {
		if k == EnvWebToken {
			return "env-web"
		}
		return ""
	})
	if wtok != "env-web" || wFromCfg {
		t.Fatalf("expected env web token priority, got tok=%q fromCfg=%v", wtok, wFromCfg)
	}

	if runtime.GOOS != "windows" {
		dir := t.TempDir()
		p := filepath.Join(dir, "config.json")
		if err := os.WriteFile(p, []byte(`{"telegram":{"token":"abc"}}`), 0o644); err != nil {
			t.Fatalf("write config: %v", err)
		}
		_ = os.Chmod(p, 0o644)
		if warn := CheckConfigFilePermissions(p); !strings.Contains(warn, "chmod 600") {
			t.Fatalf("expected chmod 600 warning for 0644 file, got %q", warn)
		}
		_ = os.Chmod(p, 0o600)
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
		if !st.Loaded || cfg.FocusGoalDailyMin != 80 || cfg.Telegram.ProxyURL != "" {
			t.Fatalf("unexpected socks5 handling: cfg=%+v st=%+v", cfg, st)
		}
		if !strings.Contains(st.Warning, "unsupported") || !strings.Contains(st.Warning, "http://") {
			t.Fatalf("expected clear warning for %q, got %q", proxyURL, st.Warning)
		}
	}
}
