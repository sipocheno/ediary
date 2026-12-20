package domain

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	Scale5    = "5"
	Scale10   = "10"
	Scale12   = "12"
	Scale100  = "100"
	ScaleGPA4 = "gpa4"
)

// ScaleOrder defines the cycling order for the grading scale hotkey (S).
var ScaleOrder = []string{Scale5, Scale10, Scale12, Scale100, ScaleGPA4}

// TierSpec describes one target threshold row for the period calculator and scenarios solver.
type TierSpec struct {
	Tier       int // 1=Pass, 2=Good, 3=Excellent
	TargetMark int
	Threshold  float64
	Options    []int // Incoming quick marks able to lift toward this tier (high to low)
	MarginMark int   // Reference lower mark for safety margin above this tier
}

// ScaleSpec defines numeric bounds, canonical thresholds, calculator quick presets,
// chart axes, and anomaly thresholds for a grading scale.
type ScaleSpec struct {
	ID                string
	Min               int
	Max               int
	MinGoal           int
	DefaultThresholds [3]float64 // [0]=Pass, [1]=Good, [2]=Excellent
	TargetMarks       [3]int     // Representative discrete marks for tiers 1..3
	QuickMarks        [4]int     // 4 quick-pick marks from low to high for calculator & scenarios
	MarginMarks       [3]int     // Reference lower mark for safety margin above each threshold
	ChartMin          float64
	ChartMax          float64
	ChartStep         float64
	ChartRows         int
	DriftThreshold    float64
	AnomalyDiff       float64
	AnomalyImpact     float64
}

var scaleSpecs = map[string]ScaleSpec{
	Scale5: {
		ID:                Scale5,
		Min:               1,
		Max:               5,
		MinGoal:           3,
		DefaultThresholds: [3]float64{2.50, 3.50, 4.50},
		TargetMarks:       [3]int{3, 4, 5},
		QuickMarks:        [4]int{2, 3, 4, 5},
		MarginMarks:       [3]int{2, 3, 4},
		ChartMin:          2.0,
		ChartMax:          5.0,
		ChartStep:         0.5,
		ChartRows:         7,
		DriftThreshold:    0.30,
		AnomalyDiff:       -1.25,
		AnomalyImpact:     -0.35,
	},
	Scale10: {
		ID:                Scale10,
		Min:               1,
		Max:               10,
		MinGoal:           5,
		DefaultThresholds: [3]float64{4.50, 6.50, 8.50},
		TargetMarks:       [3]int{5, 7, 9},
		QuickMarks:        [4]int{4, 6, 8, 10},
		MarginMarks:       [3]int{4, 6, 8},
		ChartMin:          4.0,
		ChartMax:          10.0,
		ChartStep:         1.0,
		ChartRows:         7,
		DriftThreshold:    0.60,
		AnomalyDiff:       -2.50,
		AnomalyImpact:     -0.70,
	},
	Scale12: {
		ID:                Scale12,
		Min:               1,
		Max:               12,
		MinGoal:           5,
		DefaultThresholds: [3]float64{4.50, 7.50, 10.50},
		TargetMarks:       [3]int{5, 8, 11},
		QuickMarks:        [4]int{4, 7, 10, 12},
		MarginMarks:       [3]int{4, 7, 10},
		ChartMin:          3.0,
		ChartMax:          12.0,
		ChartStep:         1.5,
		ChartRows:         7,
		DriftThreshold:    0.80,
		AnomalyDiff:       -3.00,
		AnomalyImpact:     -0.90,
	},
	Scale100: {
		ID:                Scale100,
		Min:               0,
		Max:               100,
		MinGoal:           60,
		DefaultThresholds: [3]float64{60.00, 75.00, 90.00},
		TargetMarks:       [3]int{60, 75, 90},
		QuickMarks:        [4]int{55, 70, 85, 100},
		MarginMarks:       [3]int{55, 70, 85},
		ChartMin:          40.0,
		ChartMax:          100.0,
		ChartStep:         10.0,
		ChartRows:         7,
		DriftThreshold:    6.00,
		AnomalyDiff:       -20.00,
		AnomalyImpact:     -5.00,
	},
	ScaleGPA4: {
		ID:                ScaleGPA4,
		Min:               0,
		Max:               4,
		MinGoal:           2,
		DefaultThresholds: [3]float64{1.50, 2.50, 3.50},
		TargetMarks:       [3]int{2, 3, 4},
		QuickMarks:        [4]int{1, 2, 3, 4},
		MarginMarks:       [3]int{1, 2, 3},
		ChartMin:          1.0,
		ChartMax:          4.0,
		ChartStep:         0.5,
		ChartRows:         7,
		DriftThreshold:    0.30,
		AnomalyDiff:       -1.25,
		AnomalyImpact:     -0.35,
	},
}

// NormalizeGradingScale maps user input or aliases to a canonical grading scale ID.
func NormalizeGradingScale(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case Scale10, "10-point", "10pt":
		return Scale10
	case Scale12, "12-point", "12pt":
		return Scale12
	case Scale100, "100%", "percent", "pct":
		return Scale100
	case ScaleGPA4, "gpa", "4.0", "ects", "letter":
		return ScaleGPA4
	default:
		return Scale5
	}
}

// NextGradingScale cycles forward through all supported grading scales.
func NextGradingScale(cur string) string {
	cur = NormalizeGradingScale(cur)
	for i, s := range ScaleOrder {
		if s == cur {
			return ScaleOrder[(i+1)%len(ScaleOrder)]
		}
	}
	return Scale5
}

// PrevGradingScale cycles backward through all supported grading scales.
func PrevGradingScale(cur string) string {
	cur = NormalizeGradingScale(cur)
	for i, s := range ScaleOrder {
		if s == cur {
			return ScaleOrder[(i+len(ScaleOrder)-1)%len(ScaleOrder)]
		}
	}
	return Scale5
}

// GetScaleSpec returns the specification for the given scale (defaults to 5-point).
func GetScaleSpec(scale string) ScaleSpec {
	if sp, ok := scaleSpecs[NormalizeGradingScale(scale)]; ok {
		return sp
	}
	return scaleSpecs[Scale5]
}

// ParseGradeValue parses a numeric or letter mark valid for the active grading scale.
func ParseGradeValue(raw, scale string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	spec := GetScaleSpec(scale)

	if spec.ID == ScaleGPA4 {
		switch strings.ToUpper(s) {
		case "F":
			return 0, true
		case "D":
			return 1, true
		case "C":
			return 2, true
		case "B":
			return 3, true
		case "A":
			return 4, true
		}
	}

	if spec.ID == Scale100 {
		s = strings.TrimSpace(strings.TrimSuffix(s, "%"))
	}

	v, err := strconv.Atoi(s)
	if err != nil || v < spec.Min || v > spec.Max {
		return 0, false
	}
	return v, true
}

// FormatGradeValue renders a discrete grade value according to the active grading scale.
func FormatGradeValue(val int, scale string) string {
	switch NormalizeGradingScale(scale) {
	case ScaleGPA4:
		switch {
		case val >= 4:
			return "A"
		case val == 3:
			return "B"
		case val == 2:
			return "C"
		case val == 1:
			return "D"
		default:
			return "F"
		}
	case Scale100:
		return fmt.Sprintf("%d%%", val)
	default:
		return strconv.Itoa(val)
	}
}

// FormatAverage renders a numeric average consistently for the active scale.
func FormatAverage(avg float64, scale string) string {
	if NormalizeGradingScale(scale) == Scale100 {
		return fmt.Sprintf("%.1f%%", avg)
	}
	return fmt.Sprintf("%.2f", avg)
}

// FormatScaleRange returns a concise human-readable range hint for the grading scale.
func FormatScaleRange(scale string) string {
	switch NormalizeGradingScale(scale) {
	case Scale10:
		return "1–10"
	case Scale12:
		return "1–12"
	case Scale100:
		return "0–100%"
	case ScaleGPA4:
		return "F–A / 0–4"
	default:
		return "1–5"
	}
}

// FormatGoalRange returns a concise personal-goal range hint for the grading scale.
func FormatGoalRange(scale string) string {
	switch NormalizeGradingScale(scale) {
	case Scale10:
		return "5–10"
	case Scale12:
		return "5–12"
	case Scale100:
		return "60–100%"
	case ScaleGPA4:
		return "C–A / 2–4"
	default:
		return "3–5"
	}
}

// ScaleTierFromWeighted returns the semantic tier (0=fail, 1=pass, 2=good, 3=excellent)
// using exact 64-bit integer-hundredths comparisons against yc.Thresholds.
func ScaleTierFromWeighted(weightedSum100, totalWeight100 int, yc YearConfig) int {
	if totalWeight100 <= 0 {
		return 0
	}
	s100 := int64(weightedSum100) * 100
	w := int64(totalWeight100)
	switch {
	case s100 >= int64(yc.ThresholdHundredths(3))*w:
		return 3
	case s100 >= int64(yc.ThresholdHundredths(2))*w:
		return 2
	case s100 >= int64(yc.ThresholdHundredths(1))*w:
		return 1
	default:
		return 0
	}
}

// ScaleTierForValue maps a single discrete grade value to semantic tier 0..3.
func ScaleTierForValue(val int, yc YearConfig) int {
	return ScaleTierFromWeighted(val*100, 100, yc)
}

// ScaleNormRatio normalizes a numeric value on the active scale into [0.0, 1.0].
func ScaleNormRatio(val float64, scale string) float64 {
	spec := GetScaleSpec(scale)
	span := float64(spec.Max - spec.Min)
	if span <= 0 {
		return 0
	}
	ratio := (val - float64(spec.Min)) / span
	return math.Max(0, math.Min(1, ratio))
}

// ScaleSparkLevel maps a discrete grade value to a 5-step sparkline level (0..4).
func ScaleSparkLevel(val int, scale string) int {
	spec := GetScaleSpec(scale)
	if spec.ID == Scale5 {
		return max(0, min(4, val-1))
	}
	if spec.ID == ScaleGPA4 {
		return max(0, min(4, val))
	}
	ratio := ScaleNormRatio(float64(val), scale)
	return max(0, min(4, int(math.Round(ratio*4))))
}
