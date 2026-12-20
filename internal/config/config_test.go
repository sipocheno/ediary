package config

import (
	"os"
	"path/filepath"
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
		"focus_goal_weekly_min": 0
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
	if err := os.WriteFile(validPath, []byte(`{"focus_goal_daily_min": 75}`), 0600); err != nil {
		t.Fatalf("write valid.json: %v", err)
	}
	validCfg, stValid := LoadFromWithStatus(validPath)
	if !stValid.Loaded || stValid.Warning != "" || validCfg.FocusGoalDailyMin != 75 {
		t.Fatalf("unexpected status for valid config: cfg=%+v st=%+v", validCfg, stValid)
	}

	// 3. Invalid JSON: falls back to defaults and surfaces a visible warning.
	badPath := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badPath, []byte("{not valid json"), 0600); err != nil {
		t.Fatalf("write bad.json: %v", err)
	}
	badCfg, stBad := LoadFromWithStatus(badPath)
	if stBad.Loaded || !strings.Contains(stBad.Warning, "invalid config") || badCfg.FocusGoalDailyMin != def.FocusGoalDailyMin {
		t.Fatalf("expected warning and default fallback for bad config: cfg=%+v st=%+v", badCfg, stBad)
	}
}
