package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"ediary/internal/domain"
)

// PomodoroPreset defines one work/break timer pair in minutes.
type PomodoroPreset struct {
	Work  int `json:"work"`
	Break int `json:"break"`
}

// Config holds user-customizable defaults loaded from ~/.config/ediary/config.json.
type Config struct {
	DefaultDB               string             `json:"default_db"`
	PomodoroPresets         []PomodoroPreset   `json:"pomodoro_presets"`
	AttendanceWarnThreshold int                `json:"attendance_warn_threshold"`
	CategoryWeights         map[string]float64 `json:"category_weights"`
	FocusGoalDailyMin       int                `json:"focus_goal_daily_min"`
	FocusGoalWeeklyMin      int                `json:"focus_goal_weekly_min"`
}

// LoadStatus describes how Config was loaded for diagnostics in Settings, CLI stderr, and TUI status bar.
type LoadStatus struct {
	Path    string
	Loaded  bool
	Warning string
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

// LoadFromWithStatus reads path and returns a populated LoadStatus with a clear warning if the file exists but fails to parse.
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
	cfg, err := ParseStrict(raw)
	if err != nil {
		st.Warning = fmt.Sprintf("invalid config %s: %v (using defaults)", path, err)
		return Default(), st
	}
	st.Loaded = true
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

// ParseStrict decodes raw JSON into a validated Config, returning an error if the JSON syntax is invalid.
func ParseStrict(raw []byte) (Config, error) {
	def := Default()
	var parsed struct {
		DefaultDB               *string            `json:"default_db"`
		PomodoroPresets         []PomodoroPreset   `json:"pomodoro_presets"`
		AttendanceWarnThreshold *int               `json:"attendance_warn_threshold"`
		CategoryWeights         map[string]float64 `json:"category_weights"`
		FocusGoalDailyMin       *int               `json:"focus_goal_daily_min"`
		FocusGoalWeeklyMin      *int               `json:"focus_goal_weekly_min"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return def, err
	}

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

	return cfg, nil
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
