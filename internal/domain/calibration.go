package domain

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

const (
	CalibrationMinSamples = 2
	CalibrationMinFactor  = 0.5
	CalibrationMaxFactor  = 2.5
)

// SubjectCalibration captures actual/estimated Pomodoro effort ratio for one subject.
type SubjectCalibration struct {
	Subject      string  `json:"subject"`
	Samples      int     `json:"samples"`
	EstimatedMin int     `json:"estimated_min"`
	ActualMin    int     `json:"actual_min"`
	Ratio        float64 `json:"ratio"` // clamped to [0.5, 2.5]
}

// TimeCalibration summarizes how accurately homework EstMinutes estimates match actual Pomodoro sessions.
type TimeCalibration struct {
	HasData        bool                 `json:"has_data"`
	Samples        int                  `json:"samples"`
	EstimatedMin   int                  `json:"estimated_min"`
	ActualMin      int                  `json:"actual_min"`
	OverallRatio   float64              `json:"overall_ratio"` // 1.0 when insufficient samples
	BySubject      []SubjectCalibration `json:"by_subject,omitempty"`
	Recommendation string               `json:"recommendation,omitempty"` // "underestimate" | "overestimate" | "accurate"
}

func clampCalibrationRatio(actual, est int) float64 {
	if est <= 0 || actual <= 0 {
		return 1.0
	}
	r := float64(actual) / float64(est)
	if math.IsNaN(r) || math.IsInf(r, 0) {
		return 1.0
	}
	if r < CalibrationMinFactor {
		return CalibrationMinFactor
	}
	if r > CalibrationMaxFactor {
		return CalibrationMaxFactor
	}
	return math.Round(r*100) / 100
}

// FactorForSubject returns the calibrated multiplier for subject (or overall fallback if subject lacks samples).
func (tc TimeCalibration) FactorForSubject(subject string) (float64, bool) {
	if !tc.HasData {
		return 1.0, false
	}
	key := strings.ToLower(strings.TrimSpace(subject))
	for _, sc := range tc.BySubject {
		if strings.ToLower(strings.TrimSpace(sc.Subject)) == key && sc.Samples >= CalibrationMinSamples {
			return sc.Ratio, true
		}
	}
	if tc.Samples >= CalibrationMinSamples {
		return tc.OverallRatio, true
	}
	return 1.0, false
}

// ComputeTimeCalibration analyzes completed active-year homeworks that have both EstMinutes > 0
// and linked Pomodoro study sessions (ignoring future sessions beyond endOfToday in loc).
func (d *Diary) ComputeTimeCalibration(now time.Time) TimeCalibration {
	if d == nil {
		return TimeCalibration{OverallRatio: 1.0}
	}
	localNow := resolveNow(now)
	loc := resolveLocation(localNow)
	localNow = localNow.In(loc)
	endOfToday := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 23, 59, 59, 999999999, loc)
	year := d.ActiveYear()

	actualByHW := make(map[int]int)
	for _, s := range d.StudySessions {
		if s.AcademicYear != year || s.Minutes <= 0 || s.TargetKind != TargetKindHW || s.TargetID <= 0 {
			continue
		}
		if s.CompletedAt.In(loc).After(endOfToday) {
			continue
		}
		actualByHW[s.TargetID] += s.Minutes
	}

	type agg struct {
		subject string
		samples int
		est     int
		act     int
	}
	bySubj := make(map[string]*agg)
	totalSamples, totalEst, totalAct := 0, 0, 0

	for _, h := range d.Homeworks {
		if h.AcademicYear != year || !h.Done || h.EstMinutes <= 0 {
			continue
		}
		act := actualByHW[h.ID]
		if act <= 0 {
			continue
		}
		// Per-task outlier guard: cap individual ratio contributions into [0.5, 2.5].
		effRatio := clampCalibrationRatio(act, h.EstMinutes)
		cappedAct := int(math.Round(float64(h.EstMinutes) * effRatio))

		totalSamples++
		totalEst += h.EstMinutes
		totalAct += cappedAct

		key := strings.ToLower(strings.TrimSpace(h.Subject))
		a, ok := bySubj[key]
		if !ok {
			a = &agg{subject: h.Subject}
			bySubj[key] = a
		}
		a.samples++
		a.est += h.EstMinutes
		a.act += cappedAct
	}

	out := TimeCalibration{
		Samples:      totalSamples,
		EstimatedMin: totalEst,
		ActualMin:    totalAct,
		OverallRatio: 1.0,
	}
	if totalSamples >= CalibrationMinSamples && totalEst > 0 {
		out.HasData = true
		out.OverallRatio = clampCalibrationRatio(totalAct, totalEst)
		switch {
		case out.OverallRatio >= 1.2:
			out.Recommendation = "underestimate"
		case out.OverallRatio <= 0.85:
			out.Recommendation = "overestimate"
		default:
			out.Recommendation = "accurate"
		}
	}

	for _, a := range bySubj {
		if a.samples >= CalibrationMinSamples && a.est > 0 {
			out.BySubject = append(out.BySubject, SubjectCalibration{
				Subject:      a.subject,
				Samples:      a.samples,
				EstimatedMin: a.est,
				ActualMin:    a.act,
				Ratio:        clampCalibrationRatio(a.act, a.est),
			})
		}
	}
	slices.SortFunc(out.BySubject, func(a, b SubjectCalibration) int {
		if c := cmp.Compare(b.Ratio, a.Ratio); c != 0 {
			return c
		}
		return cmp.Compare(a.Subject, b.Subject)
	})
	return out
}
