package config

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"ediary/internal/domain"
)

func TestParseConfigOverridesAndValidation(t *testing.T) {
	raw := `{
		"default_db": "~/school/my_diary.db",
		"timezone": "UTC",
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
			"proxy_url": "socks5h://user:pass@127.0.0.1:1080",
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
	if cfg.DefaultDB != "~/school/my_diary.db" || cfg.Timezone != "UTC" || cfg.ConfirmDestructive || cfg.OnEventHook != "echo $EDIARY_EVENT" {
		t.Fatalf("unexpected top-level config fields: %+v", cfg)
	}
	if cfg.Location() != time.UTC {
		t.Fatalf("expected UTC location, got %v", cfg.Location())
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
	if tg.Token != "12345:secret-token-ABCD" || tg.APIBaseURL != "https://api.example.test" || tg.ProxyURL != "socks5h://user:pass@127.0.0.1:1080" {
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

func TestSaveToAtomic0600EmptyRestWeekdaysAndParsers(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "nested", "config.json")

	cfg := Default()
	cfg.Timezone = "UTC"
	cfg.RestWeekdays = []int{} // explicit "no rest days" must survive SaveTo -> LoadFromWithStatus
	cfg.Telegram.Token = "987654321:AAH_super_secret_token_WXYZ"
	cfg.Telegram.ProxyURL = "socks5://127.0.0.1:1080"
	cfg.Telegram.AllowedUserIDs = []int64{111, 222}
	cfg.Telegram.Reminders.MorningTime = "08:00"
	cfg.Telegram.Reminders.BeforeLessonMin = 5
	cfg.Web.Addr = "127.0.0.1:8888"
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
	if loaded.Timezone != "UTC" || len(loaded.RestWeekdays) != 0 ||
		loaded.Telegram.Token != cfg.Telegram.Token ||
		loaded.Telegram.ProxyURL != "socks5://127.0.0.1:1080" ||
		!slices.Equal(loaded.Telegram.AllowedUserIDs, cfg.Telegram.AllowedUserIDs) ||
		loaded.Web.Addr != "127.0.0.1:8888" ||
		loaded.Web.Token != "local-web-token" {
		t.Fatalf("SaveTo round-trip mismatch: %+v", loaded)
	}

	if masked := MaskToken(cfg.Telegram.Token); masked != "987654321:••••••WXYZ" {
		t.Fatalf("unexpected MaskToken output: %q", masked)
	}

	presets, err := ParsePomodoroPresets("25/5, 50/10 15/3")
	if err != nil || len(presets) != 3 || FormatPomodoroPresets(presets) != "25/5, 50/10, 15/3" {
		t.Fatalf("ParsePomodoroPresets/Format failed: %+v err=%v", presets, err)
	}
	if _, err := ParsePomodoroPresets("200/5"); err == nil {
		t.Fatalf("expected error for out-of-range pomodoro preset")
	}

	days, err := ParseRestWeekdays("Sat, вс, 5")
	if err != nil || !slices.Equal(days, []int{5, 6}) {
		t.Fatalf("ParseRestWeekdays failed: %v err=%v", days, err)
	}
	emptyDays, err := ParseRestWeekdays("none")
	if err != nil || len(emptyDays) != 0 {
		t.Fatalf("ParseRestWeekdays(none) failed: %v err=%v", emptyDays, err)
	}
	if got := FormatRestWeekdays(days, [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}); got != "Sat, Sun" {
		t.Fatalf("FormatRestWeekdays: got %q", got)
	}

	nowFn := loaded.NowFunc(func() time.Time {
		return time.Date(2026, 12, 22, 15, 0, 0, 0, time.FixedZone("UTC+3", 3*3600))
	})
	if nowFn().Location() != time.UTC || nowFn().Hour() != 12 {
		t.Fatalf("NowFunc did not convert to configured UTC timezone: %v", nowFn())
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

func TestInvalidProxyTimezoneAndWebAddrProduceWarnings(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "bad_fields.json")
	raw := `{
		"timezone": "Mars/Olympus_Mons",
		"focus_goal_daily_min": 80,
		"telegram": {"proxy_url": "ftp://127.0.0.1:21"},
		"web": {"addr": "not-a-valid-addr"}
	}`
	if err := os.WriteFile(p, []byte(raw), 0o600); err != nil {
		t.Fatalf("write bad_fields.json: %v", err)
	}
	cfg, st := LoadFromWithStatus(p)
	if !st.Loaded || cfg.FocusGoalDailyMin != 80 || cfg.Timezone != "" || cfg.Telegram.ProxyURL != "" || cfg.Web.Addr != DefaultWebAddr {
		t.Fatalf("unexpected fallback handling: cfg=%+v st=%+v", cfg, st)
	}
	for _, needle := range []string{"invalid timezone", "socks5://", "invalid web.addr"} {
		if !strings.Contains(st.Warning, needle) {
			t.Fatalf("expected warning containing %q, got %q", needle, st.Warning)
		}
	}
}

func TestConfigRejectsNullAndSanitizesCategoryWeights(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "null.json")
	if err := os.WriteFile(p, []byte("null"), 0o600); err != nil {
		t.Fatalf("write null.json: %v", err)
	}
	_, st := LoadFromWithStatus(p)
	if st.Loaded || st.Warning == "" {
		t.Fatalf("expected JSON null config to be rejected, got st=%+v", st)
	}

	cfg := Default()
	cfg.CategoryWeights = map[string]float64{
		"bad_cat": 5.0,
		"hw":      math.NaN(),
		"exam":    math.Inf(1),
	}
	cfg.Normalize()
	if len(cfg.CategoryWeights) == 0 {
		t.Fatalf("expected default category weights after normalizing invalid map")
	}
	for k, v := range cfg.CategoryWeights {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			t.Fatalf("non-finite weight left for %q: %v", k, v)
		}
	}
}

func TestResolveActiveDBPathPrefersSynced(t *testing.T) {
	dir := t.TempDir()
	localDB := filepath.Join(dir, "diary.db")
	syncedDB := filepath.Join(dir, "profiles", "spb-1.db")
	if err := os.MkdirAll(filepath.Dir(syncedDB), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localDB, []byte("local"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := Default()
	cfg.Profiles = []ProfileEntry{
		{ID: "local", Name: "Local", Kind: "local", DBPath: localDB},
		{ID: "spb-1", Name: "SPB", Kind: "synced", Provider: "spb", DBPath: syncedDB},
	}

	if got := cfg.ResolveActiveDBPath(localDB, true); got != localDB {
		t.Fatalf("expected local fallback when synced missing, got %s", got)
	}

	if err := os.WriteFile(syncedDB, []byte("synced"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.ActiveProfileID = "local"
	if got := cfg.ResolveActiveDBPath(localDB, true); got != syncedDB {
		t.Fatalf("expected synced DB when preferSynced=true, got %s", got)
	}
	if got := cfg.ResolveActiveDBPath(localDB, false); got != localDB {
		t.Fatalf("expected explicit local DB when preferSynced=false, got %s", got)
	}

	cfg.ActiveProfileID = "spb-1"
	if got := cfg.ResolveActiveDBPath(localDB, false); got != syncedDB {
		t.Fatalf("expected active synced DB, got %s", got)
	}
}
