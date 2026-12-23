package domain

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// ── 1. Daily Study Auto-Planner ──────────────────────────────────────────────

// StudyBlock represents one scheduled focus block in the daily study auto-plan.
type StudyBlock struct {
	StartTime string     `json:"start_time"` // HH:MM
	EndTime   string     `json:"end_time"`   // HH:MM
	Minutes   int        `json:"minutes"`
	Item      ActionItem `json:"item"`
}

// DayStudyPlan holds automatically scheduled post-class study blocks for today.
type DayStudyPlan struct {
	Date           string       `json:"date"`
	WindowStart    string       `json:"window_start"`
	WindowEnd      string       `json:"window_end"`
	PlannedMinutes int          `json:"planned_minutes"`
	TargetMinutes  int          `json:"target_minutes"`
	Blocks         []StudyBlock `json:"blocks"`
}

// PlanStudyDay schedules top SmartQueue items into free post-class time blocks until 22:00,
// respecting each homework's EstMinutes (default 30 min; 45 min for exams) and a 10-minute rest between blocks.
func (d *Diary) PlanStudyDay(now time.Time, period int, includeDrafts bool) DayStudyPlan {
	localNow := resolveNow(now)
	year := d.ActiveYear()
	dateStr := localNow.Format("2006-01-02")

	nowMin := localNow.Hour()*60 + localNow.Minute()
	startMin := ((nowMin + 4) / 5) * 5
	if startMin < 9*60 {
		startMin = 9 * 60
	}

	effLessons := d.EffectiveLessonsForDateInYear(year, localNow)
	lastEnd := 0
	for _, el := range effLessons {
		if endStr := d.LessonEndTimeForYear(year, el.StartTime); endStr != "" {
			if endM, ok := parseClockMinutes(endStr); ok && endM > lastEnd {
				lastEnd = endM
			}
		}
	}
	if lastEnd > 0 && lastEnd+30 > startMin {
		startMin = lastEnd + 30
	}

	const endLimit = 22 * 60 // 22:00
	targetMin := d.Settings.FocusDailyGoalMin
	if targetMin <= 0 {
		targetMin = 90
	}
	study := d.StudyAnalytics(localNow)
	remainingGoal := max(30, targetMin-study.TodayMinutes)
	budget := max(remainingGoal, 120)

	plan := DayStudyPlan{
		Date:          dateStr,
		WindowStart:   formatClockMinutes(min(startMin, endLimit)),
		WindowEnd:     formatClockMinutes(endLimit),
		TargetMinutes: remainingGoal,
	}
	if startMin >= endLimit {
		return plan
	}

	queue := d.SmartQueue(period, includeDrafts, localNow)
	cursor := startMin
	const breakBetween = 10

	for _, item := range queue {
		if cursor+15 > endLimit || plan.PlannedMinutes >= budget {
			break
		}
		dur := item.EstMinutes
		if dur <= 0 {
			if item.Kind == TargetKindExam {
				dur = 45
			} else {
				dur = 30
			}
		}
		if item.FocusMinutes > 0 {
			if dur > item.FocusMinutes {
				dur = max(15, dur-item.FocusMinutes)
			} else {
				dur = 15
			}
		}

		dur = min(dur, 90)
		avail := endLimit - cursor
		if dur > avail {
			dur = avail
		}
		if dur < 15 {
			break
		}
		plan.Blocks = append(plan.Blocks, StudyBlock{
			StartTime: formatClockMinutes(cursor),
			EndTime:   formatClockMinutes(cursor + dur),
			Minutes:   dur,
			Item:      item,
		})
		plan.PlannedMinutes += dur
		cursor += dur + breakBetween
	}
	return plan
}

// ── 2. Weekly Review Retrospective ───────────────────────────────────────────

// WeeklyReview builds a 7-day academic and study retrospective ending on now's calendar day,
// including grades earned, average delta, completed homework, focus breakdown, SM-2 reviews,
// and the top recommended priority subject for the coming week.
func (d *Diary) WeeklyReview(now time.Time, period int, includeDrafts bool) WeeklyReviewReport {
	localNow := resolveNow(now)
	loc := resolveLocation(localNow)
	todayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	startDay := todayStart.AddDate(0, 0, -6)
	prevStart := startDay.AddDate(0, 0, -7)
	endOfToday := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 23, 59, 59, 999999999, loc)

	year := d.ActiveYear()
	yc := d.EffectiveYearConfig(period)
	spec := yc.ScaleSpec()

	startStr := startDay.Format("2006-01-02")
	endStr := todayStart.Format("2006-01-02")

	rep := WeeklyReviewReport{
		StartDate:    startStr,
		EndDate:      endStr,
		AcademicYear: year,
		GradingScale: yc.GradingScale,
		ReviewsDue:   d.DueReviewCount(localNow),
	}

	// 1. Grades over the last 7 days vs prior baseline.
	type subjWeekAcc struct {
		count int
		wSum  int64
		wTot  int64
	}
	weekBySubj := make(map[string]*subjWeekAcc)
	priorItemsBySubj := make(map[string][]gradeItem)
	subjMetaByName := make(map[string]Subject)
	for _, s := range d.Subjects {
		if s.AcademicYear == year {
			subjMetaByName[s.Name] = s
		}
	}
	var weekSum, weekW int64

	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		gt := g.Date.In(loc)
		if gt.After(endOfToday) {
			continue
		}
		w100 := int64(WeightHundredths(g.Weight))
		if !gt.Before(startDay) {
			rep.RecentGrades = append(rep.RecentGrades, g)
			weekSum += int64(g.Value100) * w100
			weekW += w100
			a, ok := weekBySubj[g.Subject]
			if !ok {
				a = &subjWeekAcc{}
				weekBySubj[g.Subject] = a
			}
			a.count++
			a.wSum += int64(g.Value100) * w100
			a.wTot += w100
		} else {
			priorItemsBySubj[g.Subject] = append(priorItemsBySubj[g.Subject], gradeItem{grade: g, w100: w100})
		}
	}

	var priorSum, priorW int64
	priorBySubj := make(map[string]subjectTotals, len(priorItemsBySubj))
	for subj, items := range priorItemsBySubj {
		tot := computeSubjectWeightedTotals(items, subjMetaByName[subj])
		priorBySubj[subj] = tot
		priorSum += tot.wSum
		priorW += tot.wTotal
	}

	slices.SortStableFunc(rep.RecentGrades, func(a, b Grade) int {
		if c := b.Date.Compare(a.Date); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	rep.GradesCount = len(rep.RecentGrades)
	if weekW > 0 {
		rep.GradesAvg = float64(weekSum) / (float64(weekW) * 100.0)
	}

	curSum, curW := d.OverallWeightedTotals(period, includeDrafts)
	if curW > 0 {
		rep.OverallAvgNow = float64(curSum) / (float64(curW) * 100.0)
		rep.OverallTier = ScaleTierFromWeighted(curSum, curW, yc)
	}
	if priorW > 0 {
		rep.HasPriorOverall = true
		rep.OverallAvgBefore = float64(priorSum) / (float64(priorW) * 100.0)
		if curW > 0 {
			rep.OverallDelta = rep.OverallAvgNow - rep.OverallAvgBefore
		}
	}

	stats := d.SubjectStats(period, "", includeDrafts, localNow)
	statBySubj := make(map[string]SubjectStat, len(stats))
	for _, st := range stats {
		statBySubj[st.Subject] = st
	}

	for subj, wa := range weekBySubj {
		wAvg := float64(wa.wSum) / (float64(wa.wTot) * 100.0)
		overallAvg := wAvg
		tier := ScaleTierFromWeighted(wa.wSum, wa.wTot, yc)
		if st, ok := statBySubj[subj]; ok {
			overallAvg = st.Average
			tier = st.Tier
		}
		item := WeeklyReviewSubjectDelta{
			Subject:    subj,
			Count:      wa.count,
			WeekAvg:    wAvg,
			OverallAvg: overallAvg,
			Tier:       tier,
		}
		if pa, ok := priorBySubj[subj]; ok && pa.wTotal > 0 {
			pAvg := float64(pa.wSum) / (float64(pa.wTotal) * 100.0)
			item.HasPrior = true
			item.Delta = overallAvg - pAvg
		}
		rep.SubjectDeltas = append(rep.SubjectDeltas, item)
	}
	slices.SortFunc(rep.SubjectDeltas, func(a, b WeeklyReviewSubjectDelta) int {
		if c := cmp.Compare(b.Count, a.Count); c != 0 {
			return c
		}
		return cmp.Compare(a.Subject, b.Subject)
	})

	// 2. Homework activity & upcoming pressure per subject.
	upcomingHWBySubj := make(map[string]int)
	overdueHWBySubj := make(map[string]int)
	for _, h := range d.Homeworks {
		if h.AcademicYear != year {
			continue
		}
		if h.Done {
			createdInWin := !h.Created.In(loc).Before(startDay) && !h.Created.In(loc).After(endOfToday)
			dueInWin := h.DueDate >= startStr && h.DueDate <= endStr
			if createdInWin || dueInWin {
				rep.CompletedHWCount++
			}
			continue
		}
		rep.ActiveHWCount++
		if days, ok := DaysUntilDue(h.DueDate, localNow); ok {
			if days < 0 {
				rep.OverdueHWCount++
				overdueHWBySubj[h.Subject]++
				upcomingHWBySubj[h.Subject]++
			} else if days <= 7 {
				upcomingHWBySubj[h.Subject]++
			}
		}
	}

	upcomingExBySubj := make(map[string]int)
	for _, ex := range d.Exams {
		if ex.AcademicYear != year || ex.Prepared {
			continue
		}
		if days, ok := DaysUntilDue(ex.Date, localNow); ok && days >= 0 && days <= 7 {
			upcomingExBySubj[ex.Subject]++
		}
	}

	// 3. Focus minutes & comparison with previous 7 days.
	focusBySubj := make(map[string]*StudyStat)
	for _, s := range d.StudySessions {
		if s.AcademicYear != year || s.Minutes <= 0 {
			continue
		}
		t := s.CompletedAt.In(loc)
		if t.After(endOfToday) {
			continue
		}
		if !t.Before(startDay) {
			rep.FocusMinutes += s.Minutes
			rep.FocusSessions++
			key := strings.TrimSpace(s.Subject)
			st, ok := focusBySubj[key]
			if !ok {
				focusBySubj[key] = &StudyStat{Subject: key, Sessions: 1, Minutes: s.Minutes}
			} else {
				st.Sessions++
				st.Minutes += s.Minutes
			}
		} else if !t.Before(prevStart) {
			rep.PrevFocusMinutes += s.Minutes
		}
	}
	rep.FocusDeltaMin = rep.FocusMinutes - rep.PrevFocusMinutes
	rep.StreakDays = d.StudyAnalytics(localNow).StreakDays

	if len(focusBySubj) > 0 {
		rep.FocusBySubject = make([]StudyStat, 0, len(focusBySubj))
		for _, st := range focusBySubj {
			rep.FocusBySubject = append(rep.FocusBySubject, *st)
		}
		slices.SortFunc(rep.FocusBySubject, func(a, b StudyStat) int {
			if c := cmp.Compare(b.Minutes, a.Minutes); c != 0 {
				return c
			}
			return cmp.Compare(a.Subject, b.Subject)
		})
	}

	// 4. SM-2 reviews completed over the last 7 days.
	for _, rc := range d.ReviewCards {
		if rc.AcademicYear != year || rc.LastReview.IsZero() {
			continue
		}
		lt := rc.LastReview.In(loc)
		if !lt.Before(startDay) && !lt.After(endOfToday) {
			rep.ReviewsCompleted++
		}
	}

	// 5. Select top priority subject for the coming week.
	candSet := make(map[string]struct{})
	for _, st := range stats {
		candSet[st.Subject] = struct{}{}
	}
	for subj := range upcomingHWBySubj {
		candSet[subj] = struct{}{}
	}
	for subj := range upcomingExBySubj {
		candSet[subj] = struct{}{}
	}

	bestScore := 0
	bestHasStat := false
	var bestPrio *WeeklyReviewPriority
	for subj := range candSet {
		score := 0
		var reasons []string
		st, hasStat := statBySubj[subj]
		if hasStat {
			if st.Tier <= 1 {
				score += 35
				reasons = append(reasons, "risk")
			}
			if st.PersonalGoal100 >= spec.MinGoal100 && !st.GoalMet {
				score += 25
				reasons = append(reasons, "goal")
			}
			if st.HasDrift && st.Drift30d <= -spec.DriftThreshold {
				score += 20
				reasons = append(reasons, "drift")
			}
		}
		exCnt := upcomingExBySubj[subj]
		if exCnt > 0 {
			score += exCnt * 22
			reasons = append(reasons, "exam")
		}
		odCnt := overdueHWBySubj[subj]
		if odCnt > 0 {
			score += odCnt * 18
			reasons = append(reasons, "overdue")
		}
		hwCnt := upcomingHWBySubj[subj]
		if hwCnt > odCnt {
			score += (hwCnt - odCnt) * 10
			reasons = append(reasons, "due_soon")
		}
		if score <= 0 {
			continue
		}
		better := bestPrio == nil || score > bestScore
		if !better && score == bestScore {
			if hasStat != bestHasStat {
				better = hasStat
			} else if hasStat && st.Average < bestPrio.Average-1e-9 {
				better = true
			} else if (!hasStat || math.Abs(st.Average-bestPrio.Average) <= 1e-9) && subj < bestPrio.Subject {
				better = true
			}
		}
		if better {
			bestScore = score
			bestHasStat = hasStat
			bestPrio = &WeeklyReviewPriority{
				Subject:    subj,
				Average:    st.Average,
				Tier:       st.Tier,
				UpcomingHW: hwCnt,
				UpcomingEx: exCnt,
				Reasons:    reasons,
			}
		}
	}
	rep.TopPriority = bestPrio
	return rep
}

// ── 3. Period & Year Comparisons, Stats Sorting, Workload/Burnout ────────────

// PeriodDeltaRow compares a subject's performance between two periods or two academic years.
type PeriodDeltaRow struct {
	Subject   string  `json:"subject"`
	AvgA      float64 `json:"avg_a"`
	AvgB      float64 `json:"avg_b"`
	Delta     float64 `json:"delta"`
	HasA      bool    `json:"has_a"`
	HasB      bool    `json:"has_b"`
	GradeA100 int     `json:"grade_a_100"`
	GradeB100 int     `json:"grade_b_100"`
}

// ComparePeriods computes per-subject deltas between periodA and periodB in ActiveYear.
func (d *Diary) ComparePeriods(periodA, periodB int, includeDrafts bool, now time.Time) []PeriodDeltaRow {
	statsA := d.SubjectStats(periodA, "", includeDrafts, now)
	statsB := d.SubjectStats(periodB, "", includeDrafts, now)
	return mergeStatDeltas(statsA, statsB)
}

// CompareYears computes per-subject deltas between yearA and yearB (overall year averages).
func (d *Diary) CompareYears(yearA, yearB string, includeDrafts bool, now time.Time) []PeriodDeltaRow {
	statsA := d.subjectStatsForYear(yearA, 0, "", includeDrafts, now)
	statsB := d.subjectStatsForYear(yearB, 0, "", includeDrafts, now)
	return mergeStatDeltas(statsA, statsB)
}

func mergeStatDeltas(statsA, statsB []SubjectStat) []PeriodDeltaRow {
	bySubj := make(map[string]*PeriodDeltaRow)
	for _, s := range statsA {
		bySubj[s.Subject] = &PeriodDeltaRow{
			Subject:   s.Subject,
			AvgA:      s.Average,
			HasA:      true,
			GradeA100: s.PeriodGrade100,
		}
	}
	for _, s := range statsB {
		row, ok := bySubj[s.Subject]
		if !ok {
			row = &PeriodDeltaRow{Subject: s.Subject}
			bySubj[s.Subject] = row
		}
		row.AvgB = s.Average
		row.HasB = true
		row.GradeB100 = s.PeriodGrade100
		if row.HasA {
			row.Delta = row.AvgB - row.AvgA
		}
	}
	out := make([]PeriodDeltaRow, 0, len(bySubj))
	for _, r := range bySubj {
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b PeriodDeltaRow) int {
		return cmp.Compare(a.Subject, b.Subject)
	})
	return out
}

// SortSubjectStats sorts a slice of SubjectStat in place according to StatsSortMode.
func SortSubjectStats(stats []SubjectStat, mode StatsSortMode) {
	slices.SortStableFunc(stats, func(a, b SubjectStat) int {
		switch mode {
		case StatsSortAvgDesc:
			if math.Abs(a.Average-b.Average) > 1e-9 {
				return cmp.Compare(b.Average, a.Average)
			}
		case StatsSortAvgAsc:
			if math.Abs(a.Average-b.Average) > 1e-9 {
				return cmp.Compare(a.Average, b.Average)
			}
		case StatsSortRisk:
			riskScore := func(s SubjectStat) int {
				sc := (3 - s.Tier) * 10
				if s.PersonalGoal100 > 0 && !s.GoalMet {
					sc += 15
				}
				if s.HasDrift && s.Drift30d < 0 {
					sc += 8
				}
				sc += len(s.Anomalies) * 5
				return sc
			}
			if c := cmp.Compare(riskScore(b), riskScore(a)); c != 0 {
				return c
			}
			if math.Abs(a.Average-b.Average) > 1e-9 {
				return cmp.Compare(a.Average, b.Average)
			}
		case StatsSortDrift:
			if a.HasDrift != b.HasDrift {
				if a.HasDrift {
					return -1
				}
				return 1
			}
			if math.Abs(a.Drift30d-b.Drift30d) > 1e-9 {
				return cmp.Compare(a.Drift30d, b.Drift30d)
			}
		case StatsSortCredits:
			if math.Abs(a.Credits-b.Credits) > 1e-9 {
				return cmp.Compare(b.Credits, a.Credits)
			}
		}
		return cmp.Compare(a.Subject, b.Subject)
	})
}

const (
	WorkloadLow         = "low"
	WorkloadBalanced    = "balanced"
	WorkloadHigh        = "high"
	WorkloadBurnoutRisk = "burnout_risk"
)

// WorkloadReport correlates weekly focus hours, upcoming 14-day exam density, overdue HW, and average drift.
type WorkloadReport struct {
	Level            string   `json:"level"`
	FocusWeekMin     int      `json:"focus_week_min"`
	FocusPrevWeekMin int      `json:"focus_prev_week_min"`
	ExamsNext14d     int      `json:"exams_next_14d"`
	OverdueHW        int      `json:"overdue_hw"`
	NegativeDrifts   int      `json:"negative_drifts"`
	Score            int      `json:"score"`
	Signals          []string `json:"signals,omitempty"`
}

// AnalyzeWorkload evaluates academic load and burnout risk signals for the active year.
func (d *Diary) AnalyzeWorkload(period int, includeDrafts bool, now time.Time) WorkloadReport {
	localNow := resolveNow(now)
	loc := resolveLocation(localNow)
	year := d.ActiveYear()
	endOfToday := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 23, 59, 59, 999999999, loc)
	cutoff7 := localNow.AddDate(0, 0, -7)
	cutoff14 := localNow.AddDate(0, 0, -14)

	var rep WorkloadReport
	for _, s := range d.StudySessions {
		if s.AcademicYear != year || s.Minutes <= 0 {
			continue
		}
		t := s.CompletedAt.In(loc)
		if t.After(endOfToday) {
			continue
		}
		if !t.Before(cutoff7) {
			rep.FocusWeekMin += s.Minutes
		} else if !t.Before(cutoff14) {
			rep.FocusPrevWeekMin += s.Minutes
		}
	}

	for _, ex := range d.Exams {
		if ex.AcademicYear != year || ex.Prepared {
			continue
		}
		if days, ok := DaysUntilDue(ex.Date, localNow); ok && days >= 0 && days <= 14 {
			rep.ExamsNext14d++
		}
	}
	for _, h := range d.Homeworks {
		if h.AcademicYear != year || h.Done {
			continue
		}
		if days, ok := DaysUntilDue(h.DueDate, localNow); ok && days < 0 {
			rep.OverdueHW++
		}
	}

	yc := d.EffectiveYearConfig(period)
	spec := yc.ScaleSpec()
	for _, st := range d.SubjectStats(period, "", includeDrafts, localNow) {
		if st.HasDrift && st.Drift30d <= -spec.DriftThreshold {
			rep.NegativeDrifts++
		}
	}

	score := 0
	if rep.ExamsNext14d >= 4 {
		score += 35
		rep.Signals = append(rep.Signals, "exams_dense")
	} else if rep.ExamsNext14d >= 2 {
		score += 18
		rep.Signals = append(rep.Signals, "exams_upcoming")
	}
	if rep.OverdueHW >= 3 {
		score += 25
		rep.Signals = append(rep.Signals, "overdue_backlog")
	} else if rep.OverdueHW >= 1 {
		score += 10
	}
	if rep.NegativeDrifts >= 2 {
		score += 25
		rep.Signals = append(rep.Signals, "multi_drift")
	} else if rep.NegativeDrifts == 1 {
		score += 12
		rep.Signals = append(rep.Signals, "drift_drop")
	}
	if rep.FocusWeekMin >= 900 {
		score += 20
		rep.Signals = append(rep.Signals, "heavy_focus")
	} else if rep.FocusPrevWeekMin >= 180 && rep.FocusWeekMin < rep.FocusPrevWeekMin/2 {
		score += 15
		rep.Signals = append(rep.Signals, "focus_drop")
	}

	rep.Score = score
	switch {
	case score >= 60:
		rep.Level = WorkloadBurnoutRisk
	case score >= 35:
		rep.Level = WorkloadHigh
	case score >= 15:
		rep.Level = WorkloadBalanced
	default:
		rep.Level = WorkloadLow
	}
	return rep
}

// ── 4. Global Full-Text Search Across All Entities ───────────────────────────

type SearchHitKind string

const (
	HitGrade      SearchHitKind = "grade"
	HitRemark     SearchHitKind = "remark"
	HitAttendance SearchHitKind = "attendance"
	HitHomework   SearchHitKind = "hw"
	HitExam       SearchHitKind = "exam"
	HitSubject    SearchHitKind = "subject"
	HitLesson     SearchHitKind = "lesson"
	HitHoliday    SearchHitKind = "holiday"
	HitSession    SearchHitKind = "session"
	HitPrepTrack  SearchHitKind = "prep"
	HitReviewCard SearchHitKind = "review"
)

// SearchHit identifies one matching record returned by GlobalSearch.
type SearchHit struct {
	Kind    SearchHitKind `json:"kind"`
	ID      int           `json:"id"`
	Subject string        `json:"subject"`
	Title   string        `json:"title"`
	Detail  string        `json:"detail"`
	Date    string        `json:"date,omitempty"`
	Day     int           `json:"day,omitzero"`
}

// GlobalSearch performs a case-insensitive full-text search across every active-year collection,
// including schedule lessons and school holidays.
func (d *Diary) GlobalSearch(query string, now time.Time) []SearchHit {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	localNow := resolveNow(now)
	loc := resolveLocation(localNow)
	year := d.ActiveYear()
	hits := make([]SearchHit, 0, 32)
	match := func(fields ...string) bool {
		for _, f := range fields {
			if strings.Contains(strings.ToLower(f), q) {
				return true
			}
		}
		return false
	}

	for _, s := range d.SubjectsForYear(year) {
		if match(s.Name, s.Teacher, s.Notes) {
			hits = append(hits, SearchHit{
				Kind:    HitSubject,
				ID:      s.ID,
				Subject: s.Name,
				Title:   s.Name,
				Detail:  strings.TrimSpace(s.Teacher + " " + s.Notes),
			})
		}
	}
	for _, g := range d.FilterGrades(0, "", SortByDateDesc) {
		valStr := FormatGradeValue(g.Value100, d.EffectiveYearConfig(g.Period).GradingScale)
		if match(g.Subject, g.Comment, g.Category, valStr) {
			hits = append(hits, SearchHit{
				Kind:    HitGrade,
				ID:      g.ID,
				Subject: g.Subject,
				Title:   fmt.Sprintf("%s: %s (×%s)", g.Subject, valStr, FormatWeight(g.Weight)),
				Detail:  g.Comment,
				Date:    g.Date.In(loc).Format("2006-01-02"),
			})
		}
	}
	for _, r := range d.FilterRemarks(0, "") {
		if match(r.Subject, r.Text) {
			hits = append(hits, SearchHit{
				Kind:    HitRemark,
				ID:      r.ID,
				Subject: r.Subject,
				Title:   "[!] " + r.Subject,
				Detail:  r.Text,
				Date:    r.Date.In(loc).Format("2006-01-02"),
			})
		}
	}
	for _, a := range d.FilterAttendance(0, "") {
		if match(a.Subject, a.Kind, a.Reason) {
			hits = append(hits, SearchHit{
				Kind:    HitAttendance,
				ID:      a.ID,
				Subject: a.Subject,
				Title:   fmt.Sprintf("%s [%s ×%d]", a.Subject, a.Kind, a.Lessons),
				Detail:  a.Reason,
				Date:    a.Date.In(loc).Format("2006-01-02"),
			})
		}
	}
	for _, h := range d.FilterHomeworks("", false) {
		subText := ""
		for _, st := range h.Subtasks {
			subText += " " + st.Title
		}
		tagText := strings.Join(h.Tags, " ")
		if match(h.Subject, h.Task, subText, tagText, h.Link) {
			hits = append(hits, SearchHit{
				Kind:    HitHomework,
				ID:      h.ID,
				Subject: h.Subject,
				Title:   fmt.Sprintf("%s — %s", h.Subject, h.Task),
				Detail:  tagText,
				Date:    h.DueDate,
			})
		}
	}
	for _, ex := range d.FilterExams("", false, localNow) {
		if match(ex.Subject, ex.Title, ex.Kind, ex.Room, ex.Notes) {
			hits = append(hits, SearchHit{
				Kind:    HitExam,
				ID:      ex.ID,
				Subject: ex.Subject,
				Title:   fmt.Sprintf("[%s] %s — %s", ex.Kind, ex.Subject, ex.Title),
				Detail:  ex.Notes,
				Date:    ex.Date,
			})
		}
	}
	for day := range WeekdayCount {
		for _, l := range d.LessonsForDayInYear(year, day, WeekAll) {
			if match(l.Subject, l.Room, l.StartTime) {
				det := l.StartTime
				if l.Room != "" {
					det += " • " + l.Room
				}
				hits = append(hits, SearchHit{
					Kind:    HitLesson,
					ID:      l.ID,
					Subject: l.Subject,
					Title:   fmt.Sprintf("%s (%s)", l.Subject, l.StartTime),
					Detail:  det,
					Day:     l.Day,
				})
			}
		}
	}
	for _, hol := range d.HolidaysForYear(year) {
		if match(hol.Name, hol.StartDate, hol.EndDate) {
			hits = append(hits, SearchHit{
				Kind:   HitHoliday,
				ID:     hol.ID,
				Title:  hol.Name,
				Detail: hol.StartDate + " – " + hol.EndDate,
				Date:   hol.StartDate,
			})
		}
	}
	for _, s := range d.RecentStudySessions("") {
		if match(s.Subject, s.Notes, s.TargetTitle) {
			hits = append(hits, SearchHit{
				Kind:    HitSession,
				ID:      s.ID,
				Subject: s.Subject,
				Title:   fmt.Sprintf("%s (%dm)", s.Subject, s.Minutes),
				Detail:  strings.TrimSpace(s.TargetTitle + " " + s.Notes),
				Date:    s.CompletedAt.In(loc).Format("2006-01-02"),
			})
		}
	}
	for _, tr := range d.FilterExamPrepTracks("") {
		topText := ""
		for _, tp := range tr.Topics {
			topText += " " + tp.Title
		}
		if match(tr.Subject, tr.Title, tr.ExamType, topText) {
			hits = append(hits, SearchHit{
				Kind:    HitPrepTrack,
				ID:      tr.ID,
				Subject: tr.Subject,
				Title:   tr.Title,
				Detail:  fmt.Sprintf("%s • %d/%d", tr.ExamType, tr.TargetScore, tr.MaxScore),
				Date:    tr.ExamDate,
			})
		}
	}
	for _, rc := range d.FilterReviewCards("", false, localNow) {
		if match(rc.Subject, rc.Prompt, rc.Answer, rc.Deck, strings.Join(rc.Tags, " ")) {
			hits = append(hits, SearchHit{
				Kind:    HitReviewCard,
				ID:      rc.ID,
				Subject: rc.Subject,
				Title:   fmt.Sprintf("%s — %s", rc.Subject, RenderClozeMasked(rc.Prompt)),
				Detail:  strings.TrimSpace(rc.Deck + " " + rc.Answer),
				Date:    rc.NextReview,
			})
		}
	}

	return hits
}
