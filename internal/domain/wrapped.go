package domain

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

// WrappedSubjectBar holds one subject row for Academic Wrapped charts and tables.
type WrappedSubjectBar struct {
	Subject        string  `json:"subject"`
	Count          int     `json:"count"`
	Average        float64 `json:"average"`
	PeriodGrade100 int     `json:"period_grade_100"`
	Tier           int     `json:"tier"`
	FocusMinutes   int     `json:"focus_minutes,omitzero"`
}

// WrappedArchetype describes a deterministic study-style badge derived strictly from metrics.
type WrappedArchetype struct {
	Code    string `json:"code"` // review_master, breakthrough_hunter, steady_marathoner, focus_sprinter, all_rounder, just_started
	Subject string `json:"subject,omitempty"`
}

// WrappedReport summarizes a single academic period (1..N) or full academic year (0).
type WrappedReport struct {
	Owner        string     `json:"owner"`
	AcademicYear string     `json:"academic_year"`
	Period       int        `json:"period"` // 0 = full year, 1..N = period
	PeriodMode   string     `json:"period_mode"`
	IsFrozen     bool       `json:"is_frozen"`
	GradingScale string     `json:"grading_scale"`
	Thresholds   [3]float64 `json:"thresholds"`
	GeneratedAt  time.Time  `json:"generated_at"`

	// Grades & Progress
	TotalGrades         int                 `json:"total_grades"`
	OverallAvg          float64             `json:"overall_avg"`
	OverallTier         int                 `json:"overall_tier"`
	CreditGPA           *CreditGPASummary   `json:"credit_gpa,omitempty"`
	Buckets             []GradeBucket       `json:"buckets"`
	Subjects            []WrappedSubjectBar `json:"subjects"`
	BestSubject         string              `json:"best_subject,omitempty"`
	BestSubjectAvg      float64             `json:"best_subject_avg,omitzero"`
	BestSubjectGrade100 int                 `json:"best_subject_grade_100,omitzero"`
	BreakthroughSubject string              `json:"breakthrough_subject,omitempty"`
	BreakthroughDelta   float64             `json:"breakthrough_delta,omitzero"`
	HasBreakthrough     bool                `json:"has_breakthrough,omitzero"`

	// Focus & Habits (FocusWeeklyGoalMin == 0 means disabled; never defaulted)
	TotalFocusMin      int    `json:"total_focus_min"`
	TotalSessions      int    `json:"total_sessions"`
	LongestStreakDays  int    `json:"longest_streak_days"`
	FocusByWeekday     [7]int `json:"focus_by_weekday"` // 0=Mon..6=Sun
	BestWeekday        int    `json:"best_weekday"`
	HasBestWeekday     bool   `json:"has_best_weekday"`
	BestWeekdayMin     int    `json:"best_weekday_min,omitzero"`
	PeakHour           int    `json:"peak_hour"`
	HasPeakHour        bool   `json:"has_peak_hour"`
	TopStudySubject    string `json:"top_study_subject,omitempty"`
	TopStudySubjectMin int    `json:"top_study_subject_min,omitzero"`
	FocusWeeklyGoalMin int    `json:"focus_weekly_goal_min"`

	// Productivity, Exams, SM-2 & Attendance
	TotalHW             int               `json:"total_hw"`
	DoneHW              int               `json:"done_hw"`
	HWCompletionPct     int               `json:"hw_completion_pct"`
	ExamsTotal          int               `json:"exams_total"`
	ExamsPrepared       int               `json:"exams_prepared"`
	MocksCount          int               `json:"mocks_count"`
	HasMockGain         bool              `json:"has_mock_gain,omitzero"`
	MockGain            int               `json:"mock_gain,omitzero"`
	MockBestTrack       string            `json:"mock_best_track,omitempty"`
	ReviewCardsTotal    int               `json:"review_cards_total"`
	ReviewCardsReviewed int               `json:"review_cards_reviewed"`
	ReviewCardsMastered int               `json:"review_cards_mastered"`
	Attendance          AttendanceSummary `json:"attendance"`

	Archetype WrappedArchetype `json:"archetype"`
}

// BuildWrappedReport computes an Academic Wrapped summary for a specific period (1..N) or full year (0).
// For frozen periods, it strictly uses the archived snapshot's grading scale, thresholds, and aggregates
// without running raw regressions.
func BuildWrappedReport(d *Diary, year string, period int, now time.Time) WrappedReport {
	localNow := resolveNow(now)
	loc := resolveLocation(localNow)
	localNow = localNow.In(loc)
	endOfToday := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 23, 59, 59, 999999999, loc)

	if d == nil {
		return WrappedReport{
			Period:      period,
			GeneratedAt: localNow,
			Buckets:     []GradeBucket{},
			Subjects:    []WrappedSubjectBar{},
			Archetype:   WrappedArchetype{Code: "just_started"},
		}
	}

	year = strings.TrimSpace(year)
	if year == "" {
		year = d.ActiveYear()
	}

	// Operate on a year-scoped view without mutating caller's Diary.
	scoped := d
	if d.ActiveYear() != year {
		cp := d.Clone()
		cp.SetViewYear(year)
		scoped = cp
	}

	baseYC := scoped.YearConfigFor(year)
	isFrozen := false
	var snap PeriodSnapshot
	yc := baseYC
	if period > 0 {
		if s, ok := scoped.GetPeriodSnapshotForYear(year, period); ok {
			isFrozen = true
			snap = s
			yc = s.YearConfig(baseYC)
		}
	}

	rep := WrappedReport{
		Owner:              scoped.Owner,
		AcademicYear:       year,
		Period:             period,
		PeriodMode:         yc.PeriodMode,
		IsFrozen:           isFrozen,
		GradingScale:       yc.GradingScale,
		Thresholds:         yc.Thresholds,
		GeneratedAt:        localNow,
		FocusWeeklyGoalMin: max(0, scoped.Settings.FocusWeeklyGoalMin),
		Buckets:            []GradeBucket{},
		Subjects:           []WrappedSubjectBar{},
	}

	// Date window filter for period-scoped non-grade items (if PeriodRange is configured).
	var winStart, winEnd string
	if period > 0 {
		for _, pr := range scoped.PeriodRangesForYear(year) {
			if pr.Period == period {
				winStart = pr.StartDate
				winEnd = pr.EndDate
				break
			}
		}
	}
	inDateWin := func(dateStr string) bool {
		if winStart == "" || winEnd == "" || len(dateStr) < 10 {
			return true
		}
		d10 := dateStr[:10]
		return d10 >= winStart && d10 <= winEnd
	}

	// 1. Focus & habits (filter out future sessions beyond endOfToday in loc).
	var focusBySubj = make(map[string]int)
	var hourMins [24]int
	activeStudyDates := make(map[string]bool)
	for _, s := range scoped.StudySessions {
		if s.AcademicYear != year || s.Minutes <= 0 {
			continue
		}
		t := s.CompletedAt.In(loc)
		if t.After(endOfToday) {
			continue
		}
		ds := t.Format("2006-01-02")
		if !inDateWin(ds) {
			continue
		}
		rep.TotalFocusMin += s.Minutes
		rep.TotalSessions++
		wd := (int(t.Weekday()) + 6) % 7 // Mon=0..Sun=6
		rep.FocusByWeekday[wd] += s.Minutes
		hourMins[t.Hour()] += s.Minutes
		activeStudyDates[ds] = true
		if subj := strings.TrimSpace(s.Subject); subj != "" {
			focusBySubj[subj] += s.Minutes
		}
	}
	rep.LongestStreakDays = computeLongestStudyStreak(scoped, year, activeStudyDates, loc)

	for wd, m := range rep.FocusByWeekday {
		if m > rep.BestWeekdayMin {
			rep.BestWeekday = wd
			rep.BestWeekdayMin = m
			rep.HasBestWeekday = true
		}
	}
	peakMin := 0
	for h, m := range hourMins {
		if m > peakMin {
			peakMin = m
			rep.PeakHour = h
			rep.HasPeakHour = true
		}
	}
	for subj, m := range focusBySubj {
		if m > rep.TopStudySubjectMin || (m == rep.TopStudySubjectMin && subj < rep.TopStudySubject) {
			rep.TopStudySubject = subj
			rep.TopStudySubjectMin = m
		}
	}

	// 2. Grades, buckets, best subject, breakthrough.
	if isFrozen {
		rep.OverallAvg = safeFloat(snap.OverallAvg)
		rep.OverallTier = ScaleTierForValue(int(math.Round(rep.OverallAvg*100)), yc)
		rep.Buckets = slices.Clone(snap.Buckets)
		if rep.Buckets == nil {
			rep.Buckets = []GradeBucket{}
		}
		stats := scoped.snapshotSubjectStats(snap, "")
		for _, st := range stats {
			rep.TotalGrades += st.Count
			rep.Subjects = append(rep.Subjects, WrappedSubjectBar{
				Subject:        st.Subject,
				Count:          st.Count,
				Average:        safeFloat(st.Average),
				PeriodGrade100: st.PeriodGrade100,
				Tier:           st.Tier,
				FocusMinutes:   focusBySubj[st.Subject],
			})
		}
		if cg := CreditWeightedGPA(stats, yc); cg.Valid {
			rep.CreditGPA = &cg
		}
	} else {
		stats := scoped.SubjectStats(period, "", false, localNow)
		rep.OverallAvg = safeFloat(scoped.OverallAverage(period, false))
		rep.OverallTier = ScaleTierForValue(int(math.Round(rep.OverallAvg*100)), yc)
		buckets := scoped.GradeBuckets(period, false)
		totalBuckets := 0
		for _, bk := range buckets {
			totalBuckets += bk.Count
		}
		rep.TotalGrades = totalBuckets
		if buckets != nil {
			rep.Buckets = buckets
		}
		for _, st := range stats {
			rep.Subjects = append(rep.Subjects, WrappedSubjectBar{
				Subject:        st.Subject,
				Count:          st.Count,
				Average:        safeFloat(st.Average),
				PeriodGrade100: st.PeriodGrade100,
				Tier:           st.Tier,
				FocusMinutes:   focusBySubj[st.Subject],
			})
		}
		if cg := CreditWeightedGPA(stats, yc); cg.Valid {
			rep.CreditGPA = &cg
		}
	}

	slices.SortFunc(rep.Subjects, func(a, b WrappedSubjectBar) int {
		if math.Abs(a.Average-b.Average) > 1e-9 {
			return cmp.Compare(b.Average, a.Average)
		}
		return cmp.Compare(a.Subject, b.Subject)
	})
	if len(rep.Subjects) > 0 {
		rep.BestSubject = rep.Subjects[0].Subject
		rep.BestSubjectAvg = rep.Subjects[0].Average
		rep.BestSubjectGrade100 = rep.Subjects[0].PeriodGrade100
	}

	// Breakthrough subject (strictly skipped for frozen period to avoid raw regression on frozen snapshots).
	if !isFrozen {
		btSubj, btDelta, btOK := computeBreakthrough(scoped, year, period, yc)
		if btOK {
			rep.BreakthroughSubject = btSubj
			rep.BreakthroughDelta = btDelta
			rep.HasBreakthrough = true
		}
	} else if period == 0 {
		// Unreachable because isFrozen requires period > 0, kept clear.
	}

	// 3. Homework, exams, mocks, SM-2 cards, attendance.
	for _, h := range scoped.Homeworks {
		if h.AcademicYear != year || !inDateWin(h.DueDate) {
			continue
		}
		rep.TotalHW++
		if h.Done {
			rep.DoneHW++
		}
	}
	if rep.TotalHW > 0 {
		rep.HWCompletionPct = (rep.DoneHW * 100) / rep.TotalHW
	}

	for _, ex := range scoped.Exams {
		if ex.AcademicYear != year || !inDateWin(ex.Date) {
			continue
		}
		rep.ExamsTotal++
		if ex.Prepared {
			rep.ExamsPrepared++
		}
	}

	for _, tr := range scoped.ExamPrepTracks {
		if tr.AcademicYear != year {
			continue
		}
		var mocks []MockAttempt
		for _, mk := range tr.Mocks {
			if inDateWin(mk.Date) {
				mocks = append(mocks, mk)
			}
		}
		rep.MocksCount += len(mocks)
		if len(mocks) >= 2 {
			slices.SortFunc(mocks, func(a, b MockAttempt) int {
				if c := cmp.Compare(a.Date, b.Date); c != 0 {
					return c
				}
				return cmp.Compare(a.ID, b.ID)
			})
			gain := mocks[len(mocks)-1].ScaledScore - mocks[0].ScaledScore
			if !rep.HasMockGain || gain > rep.MockGain {
				rep.HasMockGain = true
				rep.MockGain = gain
				rep.MockBestTrack = tr.Title
			}
		}
	}

	for _, rc := range scoped.ReviewCards {
		if rc.AcademicYear != year {
			continue
		}
		rep.ReviewCardsTotal++
		if rc.TotalReviews > 0 || !rc.LastReview.IsZero() {
			rep.ReviewCardsReviewed++
		}
		if rc.Repetitions >= 2 && rc.IntervalDays >= 7 {
			rep.ReviewCardsMastered++
		}
	}

	rep.Attendance = scoped.AttendanceAnalytics(period)

	// 4. Deterministic Archetype strictly from computed metrics.
	rep.Archetype = pickWrappedArchetype(rep)
	return rep
}

func safeFloat(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func computeLongestStudyStreak(d *Diary, year string, active map[string]bool, loc *time.Location) int {
	if len(active) == 0 {
		return 0
	}
	dates := make([]time.Time, 0, len(active))
	for ds := range active {
		if t, err := time.ParseInLocation("2006-01-02", ds, loc); err == nil {
			dates = append(dates, t)
		}
	}
	if len(dates) == 0 {
		return 0
	}
	slices.SortFunc(dates, func(a, b time.Time) int {
		return a.Compare(b)
	})
	first := dates[0]
	last := dates[len(dates)-1]
	longest := 0
	cur := 0
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		ds := day.Format("2006-01-02")
		if active[ds] {
			cur++
			if cur > longest {
				longest = cur
			}
			continue
		}
		if _, isHol := d.IsHolidayDate(year, ds); isHol || d.IsRestDay(day) {
			// Rest days and holidays bridge the streak without incrementing it.
			continue
		}
		cur = 0
	}
	return longest
}

func computeBreakthrough(d *Diary, year string, period int, yc YearConfig) (subject string, delta float64, ok bool) {
	spec := yc.ScaleSpec()
	minDelta := float64(spec.Max100-spec.Min100) / 100.0 * 0.03
	if minDelta < 0.05 {
		minDelta = 0.05
	}

	if period == 0 {
		// Full year: compare earliest vs latest period that has grades for each subject.
		pCount := yc.PeriodCount()
		type agg struct {
			wSum   int64
			wTotal int64
		}
		bySubjPeriod := make(map[string]map[int]agg)
		for _, g := range d.Grades {
			if g.AcademicYear != year || g.Draft || g.Period < 1 || g.Period > pCount {
				continue
			}
			m, exists := bySubjPeriod[g.Subject]
			if !exists {
				m = make(map[int]agg)
				bySubjPeriod[g.Subject] = m
			}
			a := m[g.Period]
			wh := int64(WeightHundredths(g.Weight))
			a.wSum += int64(g.Value100) * wh
			a.wTotal += wh
			m[g.Period] = a
		}
		for subj, pMap := range bySubjPeriod {
			if len(pMap) < 2 {
				continue
			}
			minP, maxP := 99, 0
			for p := range pMap {
				if p < minP {
					minP = p
				}
				if p > maxP {
					maxP = p
				}
			}
			a1, a2 := pMap[minP], pMap[maxP]
			if a1.wTotal <= 0 || a2.wTotal <= 0 {
				continue
			}
			avg1 := float64(a1.wSum) / (float64(a1.wTotal) * 100.0)
			avg2 := float64(a2.wSum) / (float64(a2.wTotal) * 100.0)
			diff := avg2 - avg1
			if diff >= minDelta && (!ok || diff > delta || (math.Abs(diff-delta) < 1e-9 && subj < subject)) {
				ok = true
				subject = subj
				delta = diff
			}
		}
		if ok {
			return subject, delta, true
		}
	}

	// Single period (or full year fallback when only 1 period has grades): compare first half vs second half.
	bySubj := make(map[string][]Grade)
	for _, g := range d.Grades {
		if g.AcademicYear != year || g.Draft {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		bySubj[g.Subject] = append(bySubj[g.Subject], g)
	}
	for subj, gs := range bySubj {
		if len(gs) < 4 {
			continue
		}
		slices.SortFunc(gs, func(a, b Grade) int {
			if c := a.Date.Compare(b.Date); c != 0 {
				return c
			}
			return cmp.Compare(a.ID, b.ID)
		})
		mid := len(gs) / 2
		avgHalf := func(part []Grade) (float64, bool) {
			var wSum, wTotal int64
			for _, g := range part {
				wh := int64(WeightHundredths(g.Weight))
				wSum += int64(g.Value100) * wh
				wTotal += wh
			}
			if wTotal <= 0 {
				return 0, false
			}
			return float64(wSum) / (float64(wTotal) * 100.0), true
		}
		h1, ok1 := avgHalf(gs[:mid])
		h2, ok2 := avgHalf(gs[mid:])
		if !ok1 || !ok2 {
			continue
		}
		diff := h2 - h1
		if diff >= minDelta && (!ok || diff > delta || (math.Abs(diff-delta) < 1e-9 && subj < subject)) {
			ok = true
			subject = subj
			delta = diff
		}
	}
	return subject, delta, ok
}

func pickWrappedArchetype(rep WrappedReport) WrappedArchetype {
	if rep.TotalGrades == 0 && rep.TotalFocusMin == 0 && rep.DoneHW == 0 && rep.ReviewCardsReviewed == 0 {
		return WrappedArchetype{Code: "just_started"}
	}
	if rep.ReviewCardsReviewed >= 15 && rep.ReviewCardsMastered >= 5 {
		return WrappedArchetype{Code: "review_master"}
	}
	if rep.HasBreakthrough && rep.BreakthroughDelta >= 0.3 {
		return WrappedArchetype{Code: "breakthrough_hunter", Subject: rep.BreakthroughSubject}
	}
	if rep.LongestStreakDays >= 7 || rep.HWCompletionPct >= 85 {
		return WrappedArchetype{Code: "steady_marathoner"}
	}
	if rep.TotalFocusMin >= 180 {
		return WrappedArchetype{Code: "focus_sprinter", Subject: rep.TopStudySubject}
	}
	return WrappedArchetype{Code: "all_rounder", Subject: rep.BestSubject}
}
