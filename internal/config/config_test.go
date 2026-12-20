package config

import (
	"os"
	"path/filepath"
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

	cfg := Parse([]byte(raw))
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
	// Out-of-range exam weight (99.0) must keep default 3.0.
	if w := cfg.DefaultWeightForCategory(domain.GradeCatExam); w != 3.0 {
		t.Fatalf("expected exam weight fallback 3.0, got %.2f", w)
	}
	if cfg.FocusGoalDailyMin != 90 || cfg.FocusGoalWeeklyMin != 0 {
		t.Fatalf("unexpected focus goals: daily=%d weekly=%d", cfg.FocusGoalDailyMin, cfg.FocusGoalWeeklyMin)
	}
}

func TestLoadFromMissingAndInvalidJSONFallsBackToDefault(t *testing.T) {
	def := Default()
	missing := LoadFrom(filepath.Join(t.TempDir(), "does_not_exist.json"))
	if missing.DefaultDB != def.DefaultDB || len(missing.PomodoroPresets) != len(def.PomodoroPresets) {
		t.Fatalf("missing config did not return defaults: %+v", missing)
	}

	badPath := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(badPath, []byte("{not valid json"), 0600); err != nil {
		t.Fatalf("write bad.json: %v", err)
	}
	bad := LoadFrom(badPath)
	if bad.AttendanceWarnThreshold != def.AttendanceWarnThreshold || bad.FocusGoalDailyMin != def.FocusGoalDailyMin {
		t.Fatalf("invalid config did not return defaults: %+v", bad)
	}
}
