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
	Tier          int // 1=Pass, 2=Good, 3=Excellent
	TargetMark100 int
	Threshold     float64
	Options100    []int // Incoming quick marks (in hundredths) able to lift toward this tier (high to low)
	MarginMark100 int   // Reference lower mark (in hundredths) for safety margin above this tier
}

// ScaleSpec defines numeric bounds, canonical thresholds, calculator quick presets,
// chart axes, and anomaly thresholds for a grading scale. All discrete marks are in hundredths (Value100).
type ScaleSpec struct {
	ID                string
	Min               int
	Max               int
	Min100            int
	Max100            int
	MinGoal100        int
	DefaultThresholds [3]float64 // [0]=Pass, [1]=Good, [2]=Excellent
	TargetMarks100    [3]int     // Representative discrete marks (hundredths) for tiers 1..3
	QuickMarks100     [4]int     // 4 quick-pick marks (hundredths) from low to high
	MarginMarks100    [3]int     // Reference lower mark (hundredths) for safety margin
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
		Min100:            100,
		Max100:            500,
		MinGoal100:        300,
		DefaultThresholds: [3]float64{2.50, 3.50, 4.50},
		TargetMarks100:    [3]int{300, 400, 500},
		QuickMarks100:     [4]int{200, 300, 400, 500},
		MarginMarks100:    [3]int{200, 300, 400},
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
		Min100:            100,
		Max100:            1000,
		MinGoal100:        500,
		DefaultThresholds: [3]float64{4.50, 6.50, 8.50},
		TargetMarks100:    [3]int{500, 700, 900},
		QuickMarks100:     [4]int{400, 600, 800, 1000},
		MarginMarks100:    [3]int{400, 600, 800},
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
		Min100:            100,
		Max100:            1200,
		MinGoal100:        500,
		DefaultThresholds: [3]float64{4.50, 7.50, 10.50},
		TargetMarks100:    [3]int{500, 800, 1100},
		QuickMarks100:     [4]int{400, 700, 1000, 1200},
		MarginMarks100:    [3]int{400, 700, 1000},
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
		Min100:            0,
		Max100:            10000,
		MinGoal100:        6000,
		DefaultThresholds: [3]float64{60.00, 75.00, 90.00},
		TargetMarks100:    [3]int{6000, 7500, 9000},
		QuickMarks100:     [4]int{5500, 7000, 8500, 10000},
		MarginMarks100:    [3]int{5500, 7000, 8500},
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
		Min100:            0,
		Max100:            400,
		MinGoal100:        200,
		DefaultThresholds: [3]float64{1.50, 2.50, 3.50},
		TargetMarks100:    [3]int{200, 300, 400},
		QuickMarks100:     [4]int{100, 200, 300, 400},
		MarginMarks100:    [3]int{100, 200, 300},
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

// ParseGradeValue parses an integer, fractional (e.g. 4.5, 87.5%), +/- numeric (e.g. 4+, 5-),
// or GPA4 letter mark (A+/A/A-/B+/B/B-/C+/C/C-/D+/D/D-/F) into exact hundredths (Value100).
func ParseGradeValue(raw, scale string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	spec := GetScaleSpec(scale)

	if spec.ID == ScaleGPA4 {
		switch strings.ToUpper(s) {
		case "A+", "A":
			return 400, true
		case "A-":
			return 370, true
		case "B+":
			return 330, true
		case "B":
			return 300, true
		case "B-":
			return 270, true
		case "C+":
			return 230, true
		case "C":
			return 200, true
		case "C-":
			return 170, true
		case "D+":
			return 130, true
		case "D":
			return 100, true
		case "D-":
			return 70, true
		case "F":
			return 0, true
		}
	}

	if spec.ID == Scale100 {
		s = strings.TrimSpace(strings.TrimSuffix(s, "%"))
	} else if len(s) >= 2 && (strings.HasSuffix(s, "+") || strings.HasSuffix(s, "-")) {
		sign := s[len(s)-1]
		baseStr := strings.TrimSpace(s[:len(s)-1])
		if baseInt, err := strconv.Atoi(baseStr); err == nil && baseInt >= spec.Min && baseInt <= spec.Max {
			val100 := baseInt * 100
			if sign == '+' {
				val100 = min(spec.Max100, val100+25)
			} else {
				val100 = max(spec.Min100, val100-25)
			}
			return val100, true
		}
	}

	s = strings.ReplaceAll(s, ",", ".")
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	val100 := int(math.Round(f * 100))
	if val100 < spec.Min100 || val100 > spec.Max100 {
		return 0, false
	}
	return val100, true
}

// FormatGradeValue renders a Value100 mark concisely according to the active grading scale.
func FormatGradeValue(val100 int, scale string) string {
	switch NormalizeGradingScale(scale) {
	case ScaleGPA4:
		switch {
		case val100 >= 385:
			return "A"
		case val100 >= 350:
			return "A-"
		case val100 >= 315:
			return "B+"
		case val100 >= 285:
			return "B"
		case val100 >= 250:
			return "B-"
		case val100 >= 215:
			return "C+"
		case val100 >= 185:
			return "C"
		case val100 >= 150:
			return "C-"
		case val100 >= 115:
			return "D+"
		case val100 >= 85:
			return "D"
		case val100 >= 50:
			return "D-"
		default:
			return "F"
		}
	case Scale100:
		if val100%100 == 0 {
			return fmt.Sprintf("%d%%", val100/100)
		}
		return strconv.FormatFloat(float64(val100)/100.0, 'f', -1, 64) + "%"
	default:
		if val100%100 == 0 {
			return strconv.Itoa(val100 / 100)
		}
		return strconv.FormatFloat(float64(val100)/100.0, 'f', -1, 64)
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
		return "F–A+ / 0–4.0"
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
		return "C–A / 2.0–4.0"
	default:
		return "3–5"
	}
}

// ScaleTierFromWeighted returns the semantic tier (0=fail, 1=pass, 2=good, 3=excellent)
// using exact 64-bit integer arithmetic where weightedSum = sum(Value100 * weight100) and totalWeight = sum(weight100).
func ScaleTierFromWeighted(weightedSum, totalWeight int64, yc YearConfig) int {
	if totalWeight <= 0 {
		return 0
	}
	switch {
	case weightedSum >= int64(yc.ThresholdHundredths(3))*totalWeight:
		return 3
	case weightedSum >= int64(yc.ThresholdHundredths(2))*totalWeight:
		return 2
	case weightedSum >= int64(yc.ThresholdHundredths(1))*totalWeight:
		return 1
	default:
		return 0
	}
}

// ScaleTierForValue maps a single Value100 mark to semantic tier 0..3.
func ScaleTierForValue(val100 int, yc YearConfig) int {
	return ScaleTierFromWeighted(int64(val100)*100, 100, yc)
}

// ScaleNormRatio normalizes a numeric value (in natural scale units, e.g. 4.5 or 87.5) into [0.0, 1.0].
func ScaleNormRatio(val float64, scale string) float64 {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0
	}
	spec := GetScaleSpec(scale)
	span := float64(spec.Max - spec.Min)
	if span <= 0 {
		return 0
	}
	ratio := (val - float64(spec.Min)) / span
	return math.Max(0, math.Min(1, ratio))
}

// ScaleSparkLevel maps a Value100 mark to a 5-step sparkline level (0..4).
func ScaleSparkLevel(val100 int, scale string) int {
	ratio := ScaleNormRatio(float64(val100)/100.0, scale)
	return max(0, min(4, int(math.Round(ratio*4))))
}
