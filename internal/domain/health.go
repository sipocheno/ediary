package domain

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

// SubjectForecast predicts near-term grade trajectory for one subject using damped linear regression.
type SubjectForecast struct {
	Subject         string  `json:"subject"`
	Count           int     `json:"count"`
	CurrentAvg      float64 `json:"current_avg"`
	ProjectedAvg    float64 `json:"projected_avg"`
	SlopePerGrade   float64 `json:"slope_per_grade"`
	Trend           string  `json:"trend"` // "up", "flat", "down"
	Risk            string  `json:"risk"`  // "strong", "on_track", "borderline", "at_risk"
	Tier            int     `json:"tier"`
	ProjectedTier   int     `json:"projected_tier"`
	PersonalGoal100 int     `json:"personal_goal_100,omitzero"`
	GoalMet         bool    `json:"goal_met"`
}

// AcademicHealthReport is a composite 0..100 readiness & burnout-risk snapshot across all diary signals.
type AcademicHealthReport struct {
	Score           int               `json:"score"`
	Grade           string            `json:"grade"` // "A", "B", "C", "D"
	GPAScore        int               `json:"gpa_score"`
	HWScore         int               `json:"hw_score"`
	FocusScore      int               `json:"focus_score"`
	AttendanceScore int               `json:"attendance_score"`
	ReviewScore     int               `json:"review_score"`
	OverdueHW       int               `json:"overdue_hw"`
	DueReviews      int               `json:"due_reviews"`
	AtRiskCount     int               `json:"at_risk_count"`
	DecliningCount  int               `json:"declining_count"`
	FocusTodayMin   int               `json:"focus_today_min"`
	FocusWeekMin    int               `json:"focus_week_min"`
	StreakDays      int               `json:"streak_days"`
	GradingScale    string            `json:"grading_scale"`
	Forecasts       []SubjectForecast `json:"forecasts"`
	Tips            []string          `json:"tips,omitempty"`
}

// ComputeSubjectForecasts estimates each subject's near-term trajectory from its chronological grades.
func (d *Diary) ComputeSubjectForecasts(period int, includeDrafts bool, now time.Time) []SubjectForecast {
	if d == nil {
		return nil
	}
	now = resolveNow(now)
	year := d.ActiveYear()
	yc := d.EffectiveYearConfig(period)
	spec := yc.ScaleSpec()
	minVal := float64(spec.Min100) / 100.0
	maxVal := float64(spec.Max100) / 100.0
	span := max(1.0, maxVal-minVal)
	slopeEps := span * 0.015 // ~1.5% of scale per grade threshold for up/down classification

	stats := d.SubjectStats(period, "", includeDrafts, now)
	if len(stats) == 0 {
		return nil
	}
	periodFrozen := period > 0 && d.IsPeriodFrozenForYear(year, period)

	gradesBySubj := make(map[string][]Grade, len(stats))
	if !periodFrozen {
		for _, g := range d.Grades {
			if g.AcademicYear != year || (g.Draft && !includeDrafts) {
				continue
			}
			if period > 0 && g.Period != period {
				continue
			}
			gradesBySubj[g.Subject] = append(gradesBySubj[g.Subject], g)
		}
	}

	out := make([]SubjectForecast, 0, len(stats))
	for _, st := range stats {
		gs := gradesBySubj[st.Subject]
		slices.SortFunc(gs, func(a, b Grade) int {
			if c := a.Date.Compare(b.Date); c != 0 {
				return c
			}
			return cmp.Compare(a.ID, b.ID)
		})
		// Limit regression window to the last 12 grades so old terms don't dominate recent momentum.
		if len(gs) > 12 {
			gs = gs[len(gs)-12:]
		}

		slope := 0.0
		proj := st.Average
		if !periodFrozen && len(gs) >= 3 {
			n := float64(len(gs))
			var sumX, sumY, sumXY, sumXX float64
			for i, g := range gs {
				x := float64(i)
				y := float64(g.Value100) / 100.0
				sumX += x
				sumY += y
				sumXY += x * y
				sumXX += x * x
			}
			denom := n*sumXX - sumX*sumX
			if denom > 1e-9 {
				slope = (n*sumXY - sumX*sumY) / denom
			}
			// Damped 2-grade forward projection clamped to scale bounds.
			proj = st.Average + slope*1.5
			if proj < minVal {
				proj = minVal
			} else if proj > maxVal {
				proj = maxVal
			}
		}

		trend := "flat"
		if slope >= slopeEps {
			trend = "up"
		} else if slope <= -slopeEps {
			trend = "down"
		}

		proj100 := int(math.Round(proj * 100.0))
		projTier := ScaleTierForValue(proj100, yc)

		risk := "on_track"
		switch {
		case st.Tier <= 1 || projTier <= 1:
			risk = "at_risk"
		case trend == "down" || (st.PersonalGoal100 > 0 && !st.GoalMet):
			risk = "borderline"
		case st.Tier >= 3 && trend != "down":
			risk = "strong"
		}

		out = append(out, SubjectForecast{
			Subject:         st.Subject,
			Count:           st.Count,
			CurrentAvg:      st.Average,
			ProjectedAvg:    proj,
			SlopePerGrade:   slope,
			Trend:           trend,
			Risk:            risk,
			Tier:            st.Tier,
			ProjectedTier:   projTier,
			PersonalGoal100: st.PersonalGoal100,
			GoalMet:         st.GoalMet,
		})
	}

	// Prioritize at-risk and declining subjects first for fast scanning.
	riskOrder := func(r string) int {
		switch r {
		case "at_risk":
			return 0
		case "borderline":
			return 1
		case "on_track":
			return 2
		default:
			return 3
		}
	}
	slices.SortFunc(out, func(a, b SubjectForecast) int {
		if c := cmp.Compare(riskOrder(a.Risk), riskOrder(b.Risk)); c != 0 {
			return c
		}
		if c := cmp.Compare(a.SlopePerGrade, b.SlopePerGrade); c != 0 {
			return c
		}
		return cmp.Compare(a.Subject, b.Subject)
	})
	return out
}

// ComputeAcademicHealth aggregates GPA, homework timeliness, focus habits, attendance,
// and SM-2 review backlog into a single 0..100 readiness score with actionable tips.
func (d *Diary) ComputeAcademicHealth(period int, includeDrafts bool, dailyGoalMin, weeklyGoalMin, attWarnThreshold int, now time.Time) AcademicHealthReport {
	if d == nil {
		return AcademicHealthReport{Grade: "D"}
	}
	now = resolveNow(now)
	yc := d.EffectiveYearConfig(period)
	dash := d.DashboardWithWarnThreshold(period, now, includeDrafts, attWarnThreshold)
	prog := d.ComputeFocusGoalProgress(now, dailyGoalMin, weeklyGoalMin)
	forecasts := d.ComputeSubjectForecasts(period, includeDrafts, now)

	// 1. GPA component (0..35)
	gpaScore := 25
	if dash.TotalGrades > 0 && !math.IsNaN(dash.OverallAvg) && !math.IsInf(dash.OverallAvg, 0) {
		spec := yc.ScaleSpec()
		norm := (dash.OverallAvg - float64(spec.Min100)/100.0) / max(0.01, float64(spec.Max100-spec.Min100)/100.0)
		gpaScore = int(math.Round(max(0, min(1, norm)) * 35))
	}

	// 2. Homework timeliness component (0..25)
	hwScore := max(0, 25-dash.OverdueHW*6)

	// 3. Focus habits component (0..20)
	focusScore := 0
	if prog.WeeklyGoalMin > 0 {
		focusScore = (prog.WeeklyPercent * 14) / 100
	} else {
		focusScore = min(14, prog.WeekMinutes/15)
	}
	focusScore += min(6, prog.StreakDays)
	focusScore = min(20, focusScore)

	// 4. Attendance component (0..10)
	attScore := 10
	unexcused := dash.Attendance.AbsentLessons + dash.Attendance.LateCount/2
	if unexcused > 0 {
		attScore = max(0, 10-min(10, unexcused*2))
	}

	// 5. SM-2 Review backlog component (0..10)
	reviewScore := max(0, 10-min(10, dash.DueReviews))

	total := max(0, min(100, gpaScore+hwScore+focusScore+attScore+reviewScore))
	grade := "D"
	switch {
	case total >= 85:
		grade = "A"
	case total >= 70:
		grade = "B"
	case total >= 50:
		grade = "C"
	}

	atRisk := 0
	declining := 0
	for _, f := range forecasts {
		if f.Risk == "at_risk" {
			atRisk++
		}
		if f.Trend == "down" {
			declining++
		}
	}

	var tips []string
	if dash.OverdueHW > 0 {
		tips = append(tips, "overdue_hw")
	}
	if atRisk > 0 {
		tips = append(tips, "at_risk_subjects")
	}
	if declining > 0 {
		tips = append(tips, "declining_trend")
	}
	if dash.DueReviews > 5 {
		tips = append(tips, "review_backlog")
	}
	if prog.DailyGoalMin > 0 && !prog.DailyMet {
		tips = append(tips, "focus_daily_gap")
	}
	if dash.Attendance.WarningSubjects > 0 {
		tips = append(tips, "attendance_warn")
	}

	// Guard empty slice JSON marshaling.
	if forecasts == nil {
		forecasts = []SubjectForecast{}
	}
	if strings.TrimSpace(yc.GradingScale) == "" {
		yc.GradingScale = Scale5
	}

	return AcademicHealthReport{
		Score:           total,
		Grade:           grade,
		GPAScore:        gpaScore,
		HWScore:         hwScore,
		FocusScore:      focusScore,
		AttendanceScore: attScore,
		ReviewScore:     reviewScore,
		OverdueHW:       dash.OverdueHW,
		DueReviews:      dash.DueReviews,
		AtRiskCount:     atRisk,
		DecliningCount:  declining,
		FocusTodayMin:   prog.TodayMinutes,
		FocusWeekMin:    prog.WeekMinutes,
		StreakDays:      prog.StreakDays,
		GradingScale:    yc.GradingScale,
		Forecasts:       forecasts,
		Tips:            tips,
	}
}

// StudyInsights highlights study habit patterns and under-studied at-risk subjects.
type StudyInsights struct {
	HasData            bool             `json:"has_data"`
	TotalMinutes       int              `json:"total_minutes"`
	TotalSessions      int              `json:"total_sessions"`
	AvgSessionMin      int              `json:"avg_session_min"`
	PeakHour           int              `json:"peak_hour"`
	HasPeakHour        bool             `json:"has_peak_hour"`
	BestWeekday        int              `json:"best_weekday"` // 0=Mon..6=Sun
	HasBestWeekday     bool             `json:"has_best_weekday"`
	TopSubject         string           `json:"top_subject,omitempty"`
	TopSubjectMinutes  int              `json:"top_subject_minutes,omitzero"`
	TopSubjectSharePct int              `json:"top_subject_share_pct,omitzero"`
	UnderStudiedAtRisk []string         `json:"under_studied_at_risk,omitempty"`
	Calibration        *TimeCalibration `json:"calibration,omitempty"`
}

// ComputeStudyInsights analyzes study session timing, concentration, and risk balance.
func (d *Diary) ComputeStudyInsights(now time.Time, period int, includeDrafts bool) StudyInsights {
	if d == nil {
		return StudyInsights{}
	}
	now = resolveNow(now)
	loc := resolveLocation(now)
	localNow := now.In(loc)
	endOfToday := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 23, 59, 59, 999999999, loc)
	year := d.ActiveYear()

	var hourMins [24]int
	var wdMins [7]int
	bySubj := make(map[string]int)
	totalMin := 0
	totalCnt := 0

	for _, s := range d.StudySessions {
		if s.AcademicYear != year || s.Minutes <= 0 {
			continue
		}
		t := s.CompletedAt.In(loc)
		if t.After(endOfToday) {
			continue
		}
		totalMin += s.Minutes
		totalCnt++
		hourMins[t.Hour()] += s.Minutes
		wd := (int(t.Weekday()) + 6) % 7 // Mon=0..Sun=6
		wdMins[wd] += s.Minutes
		if subj := strings.TrimSpace(s.Subject); subj != "" {
			bySubj[subj] += s.Minutes
		}
	}

	out := StudyInsights{
		HasData:       totalCnt > 0,
		TotalMinutes:  totalMin,
		TotalSessions: totalCnt,
	}
	if totalCnt > 0 {
		out.AvgSessionMin = totalMin / totalCnt
	}

	peakH, peakHMin := 0, 0
	for h, m := range hourMins {
		if m > peakHMin {
			peakH, peakHMin = h, m
		}
	}
	if peakHMin > 0 {
		out.PeakHour = peakH
		out.HasPeakHour = true
	}

	bestWD, bestWDMin := 0, 0
	for wd, m := range wdMins {
		if m > bestWDMin {
			bestWD, bestWDMin = wd, m
		}
	}
	if bestWDMin > 0 {
		out.BestWeekday = bestWD
		out.HasBestWeekday = true
	}

	for subj, m := range bySubj {
		if m > out.TopSubjectMinutes || (m == out.TopSubjectMinutes && subj < out.TopSubject) {
			out.TopSubject = subj
			out.TopSubjectMinutes = m
		}
	}
	if totalMin > 0 && out.TopSubjectMinutes > 0 {
		out.TopSubjectSharePct = min(100, (out.TopSubjectMinutes*100)/totalMin)
	}

	// Flag at-risk or declining subjects with low recorded study time (< 60 min this year).
	for _, fc := range d.ComputeSubjectForecasts(period, includeDrafts, now) {
		if (fc.Risk == "at_risk" || fc.Trend == "down") && bySubj[fc.Subject] < 60 {
			out.UnderStudiedAtRisk = append(out.UnderStudiedAtRisk, fc.Subject)
		}
	}
	cal := d.ComputeTimeCalibration(now)
	if cal.HasData {
		out.Calibration = &cal
	}
	return out
}
