package domain

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// WeekStartMonday returns the ISO-week Monday date string (YYYY-MM-DD) for t in t's location.
func WeekStartMonday(t time.Time) string {
	local := resolveNow(t)
	loc := resolveLocation(local)
	d := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	offset := (int(d.Weekday()) + 6) % 7 // Mon=0..Sun=6
	return d.AddDate(0, 0, -offset).Format("2006-01-02")
}

// WeeklyReviewsForActiveYear returns completed weekly reviews for the active academic year, newest first.
func (d *Diary) WeeklyReviewsForActiveYear() []WeeklyReview {
	if d == nil {
		return nil
	}
	year := d.ActiveYear()
	out := make([]WeeklyReview, 0, len(d.WeeklyReviews))
	for _, wr := range d.WeeklyReviews {
		if wr.AcademicYear == year {
			out = append(out, wr)
		}
	}
	slices.SortFunc(out, func(a, b WeeklyReview) int {
		if c := cmp.Compare(b.WeekStart, a.WeekStart); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return out
}

// HasWeeklyReviewForWeek reports whether a review is already saved for the ISO week containing t.
func (d *Diary) HasWeeklyReviewForWeek(t time.Time) bool {
	if d == nil {
		return false
	}
	_, ok := d.WeeklyReviewForWeek(WeekStartMonday(t))
	return ok
}

// WeeklyReviewForWeek returns the saved review for a specific ISO-week Monday YYYY-MM-DD in ActiveYear.
func (d *Diary) WeeklyReviewForWeek(weekStart string) (WeeklyReview, bool) {
	if d == nil {
		return WeeklyReview{}, false
	}
	year := d.ActiveYear()
	weekStart = strings.TrimSpace(weekStart)
	for _, wr := range d.WeeklyReviews {
		if wr.AcademicYear == year && wr.WeekStart == weekStart {
			return wr, true
		}
	}
	return WeeklyReview{}, false
}

// LatestWeeklyReview returns the most recently completed weekly review in ActiveYear.
// If excludeWeekStart is non-empty, reviews for that week are ignored (useful for week-over-week deltas).
func (d *Diary) LatestWeeklyReview(excludeWeekStart string) (WeeklyReview, bool) {
	reviews := d.WeeklyReviewsForActiveYear()
	excludeWeekStart = strings.TrimSpace(excludeWeekStart)
	for _, wr := range reviews {
		if excludeWeekStart != "" && wr.WeekStart == excludeWeekStart {
			continue
		}
		return wr, true
	}
	return WeeklyReview{}, false
}

// UpsertWeeklyReviewForWeek records or updates a WeeklyReview for the given ISO week Monday in ActiveYear.
func (d *Diary) UpsertWeeklyReviewForWeek(in WeeklyReviewInput, now time.Time) WeeklyReview {
	localNow := resolveNow(now)
	year := strings.TrimSpace(in.AcademicYear)
	if year == "" {
		year = d.ActiveYear()
	} else {
		year = d.EnsureAcademicYear(year, localNow)
	}
	ws := strings.TrimSpace(in.WeekStart)
	if _, err := time.Parse("2006-01-02", ws); err != nil {
		ws = WeekStartMonday(localNow)
	}
	rec := WeeklyReview{
		AcademicYear:    year,
		WeekStart:       ws,
		CompletedAt:     localNow,
		HealthScore:     max(0, min(100, in.HealthScore)),
		FocusMinutes:    max(0, in.FocusMinutes),
		GradesCount:     max(0, in.GradesCount),
		DoneHomeworks:   max(0, in.DoneHomeworks),
		OverdueResolved: max(0, in.OverdueResolved),
		WinNote:         strings.TrimSpace(in.WinNote),
		FocusNote:       strings.TrimSpace(in.FocusNote),
		UpdatedAt:       localNow.UTC(),
	}

	for i := range d.WeeklyReviews {
		if d.WeeklyReviews[i].AcademicYear == year && d.WeeklyReviews[i].WeekStart == ws {
			rec.ID = d.WeeklyReviews[i].ID
			d.WeeklyReviews[i] = rec
			slices.SortFunc(d.WeeklyReviews, func(a, b WeeklyReview) int {
				if c := cmp.Compare(b.WeekStart, a.WeekStart); c != 0 {
					return c
				}
				return cmp.Compare(b.ID, a.ID)
			})
			d.touch(localNow)
			return rec
		}
	}

	rec.ID = d.nextWeeklyReviewID()
	d.WeeklyReviews = append(d.WeeklyReviews, rec)
	slices.SortFunc(d.WeeklyReviews, func(a, b WeeklyReview) int {
		if c := cmp.Compare(b.WeekStart, a.WeekStart); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	d.touch(localNow)
	return rec
}

// ReviewStreak counts consecutive ISO weeks with a completed WeeklyReview ending at now's week
// (or the immediately preceding week if the current week is not yet closed).
func (d *Diary) ReviewStreak(now time.Time) int {
	if d == nil {
		return 0
	}
	localNow := resolveNow(now)
	loc := resolveLocation(localNow)
	year := d.ActiveYear()
	completed := make(map[string]bool)
	for _, wr := range d.WeeklyReviews {
		if wr.AcademicYear == year {
			completed[wr.WeekStart] = true
		}
	}
	if len(completed) == 0 {
		return 0
	}
	curStartStr := WeekStartMonday(localNow)
	curStart, err := time.ParseInLocation("2006-01-02", curStartStr, loc)
	if err != nil {
		return 0
	}
	if !completed[curStartStr] {
		curStart = curStart.AddDate(0, 0, -7)
		if !completed[curStart.Format("2006-01-02")] {
			return 0
		}
	}
	streak := 0
	for {
		key := curStart.Format("2006-01-02")
		if !completed[key] {
			break
		}
		streak++
		curStart = curStart.AddDate(0, 0, -7)
	}
	return streak
}

// WeeklyReviewSnapshotOptions configures BuildWeeklyReviewSnapshot.
type WeeklyReviewSnapshotOptions struct {
	Period           int
	IncludeDrafts    bool
	AttWarnThreshold int
	PlanOptions      WeekPlanOptions
}

// WeeklyReviewSnapshot aggregates all 4 steps of the Guided Weekly Review wizard.
type WeeklyReviewSnapshot struct {
	AcademicYear       string                  `json:"academic_year"`
	WeekStart          string                  `json:"week_start"` // ISO week Monday YYYY-MM-DD
	WeekEnd            string                  `json:"week_end"`   // ISO week Sunday YYYY-MM-DD
	AlreadyCompleted   bool                    `json:"already_completed"`
	CurrentReview      *WeeklyReview           `json:"current_review,omitempty"`
	History            []WeeklyReview          `json:"history,omitempty"`
	StreakWeeks        int                     `json:"streak_weeks"`
	Report             WeeklyReviewReport      `json:"report"`
	Health             AcademicHealthReport    `json:"health"`
	HasHealthDelta     bool                    `json:"has_health_delta,omitzero"`
	HealthDelta        int                     `json:"health_delta,omitzero"`
	FocusWeeklyGoalMin int                     `json:"focus_weekly_goal_min"`
	FocusWeekPercent   int                     `json:"focus_week_percent,omitzero"`
	NewAbsencesCount   int                     `json:"new_absences_count"`
	NewRemarksCount    int                     `json:"new_remarks_count"`
	TriageItems        []Homework              `json:"triage_items"`
	AtRiskSubjects     []SubjectForecast       `json:"at_risk_subjects"`
	AttendanceWarnings []SubjectAttendanceStat `json:"attendance_warnings,omitempty"`
	UpcomingExams      []Exam                  `json:"upcoming_exams"`
	DueReviewsCount    int                     `json:"due_reviews_count"`
	NextWeekPlan       WeekStudyPlan           `json:"next_week_plan"`
}

// BuildWeeklyReviewSnapshot builds the complete 4-step Guided Weekly Review view from live Diary state.
// Focus goal contract: FocusWeeklyGoalMin == 0 means disabled and is never replaced by a config default.
func (d *Diary) BuildWeeklyReviewSnapshot(opts WeeklyReviewSnapshotOptions, now time.Time) WeeklyReviewSnapshot {
	localNow := resolveNow(now)
	loc := resolveLocation(localNow)
	localNow = localNow.In(loc)
	opts.PlanOptions.Normalize()
	if opts.AttWarnThreshold <= 0 {
		opts.AttWarnThreshold = AttendanceUnexcusedWarnThreshold
	}
	if d == nil {
		return WeeklyReviewSnapshot{
			TriageItems:    []Homework{},
			AtRiskSubjects: []SubjectForecast{},
			UpcomingExams:  []Exam{},
		}
	}

	year := d.ActiveYear()
	ws := WeekStartMonday(localNow)
	wsTime, _ := time.ParseInLocation("2006-01-02", ws, loc)
	we := wsTime.AddDate(0, 0, 6).Format("2006-01-02")

	rep := d.WeeklyReview(localNow, opts.Period, opts.IncludeDrafts)
	dailyGoal := max(0, d.Settings.FocusDailyGoalMin)
	weeklyGoal := max(0, d.Settings.FocusWeeklyGoalMin)
	health := d.ComputeAcademicHealth(opts.Period, opts.IncludeDrafts, dailyGoal, weeklyGoal, opts.AttWarnThreshold, localNow)

	focusPct := 0
	if weeklyGoal > 0 {
		focusPct = min(100, (rep.FocusMinutes*100)/weeklyGoal)
	}

	history := d.WeeklyReviewsForActiveYear()
	var currentRev *WeeklyReview
	alreadyCompleted := false
	for i := range history {
		if history[i].WeekStart == ws {
			cp := history[i]
			currentRev = &cp
			alreadyCompleted = true
			break
		}
	}
	hasHealthDelta := false
	healthDelta := 0
	if prev, ok := d.LatestWeeklyReview(ws); ok {
		hasHealthDelta = true
		healthDelta = health.Score - prev.HealthScore
	}

	// Absences & remarks logged in the last 7 days (clamped to endOfToday in loc).
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	startDay := today.AddDate(0, 0, -6)
	endOfToday := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 23, 59, 59, 999999999, loc)
	newAbsences := 0
	for _, a := range d.Attendance {
		if a.AcademicYear != year || (opts.Period > 0 && a.Period != opts.Period) {
			continue
		}
		t := a.Date.In(loc)
		if !t.Before(startDay) && !t.After(endOfToday) {
			newAbsences += max(1, a.Lessons)
		}
	}
	newRemarks := 0
	for _, r := range d.Remarks {
		if r.AcademicYear != year || (opts.Period > 0 && r.Period != opts.Period) {
			continue
		}
		t := r.Date.In(loc)
		if !t.Before(startDay) && !t.After(endOfToday) {
			newRemarks++
		}
	}

	// Step 2: Triage items (overdue + due within 2 days, active year, not done).
	triage := make([]Homework, 0)
	for _, h := range d.Homeworks {
		if h.AcademicYear != year || h.Done {
			continue
		}
		days, ok := DaysUntilDue(h.DueDate, localNow)
		if !ok || days <= 2 {
			triage = append(triage, h)
		}
	}
	slices.SortFunc(triage, func(a, b Homework) int {
		da, oka := DaysUntilDue(a.DueDate, localNow)
		db, okb := DaysUntilDue(b.DueDate, localNow)
		if oka && okb && da != db {
			return cmp.Compare(da, db)
		}
		if oka != okb {
			if oka {
				return -1
			}
			return 1
		}
		if a.Priority != b.Priority {
			if a.Priority {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})

	// Step 3: Risk zones (at_risk, declining trend, or below personal goal).
	atRisk := make([]SubjectForecast, 0)
	for _, fc := range health.Forecasts {
		belowGoal := fc.PersonalGoal100 > 0 && !fc.GoalMet
		if fc.Risk == "at_risk" || fc.Trend == "down" || belowGoal {
			atRisk = append(atRisk, fc)
		}
	}

	att := d.AttendanceAnalyticsWithThreshold(opts.Period, opts.AttWarnThreshold)
	var attWarnings []SubjectAttendanceStat
	for _, s := range att.BySubject {
		if s.Warning {
			attWarnings = append(attWarnings, s)
		}
	}

	upcomingExams := make([]Exam, 0)
	for _, ex := range d.Exams {
		if ex.AcademicYear != year || ex.Prepared {
			continue
		}
		if days, ok := DaysUntilDue(ex.Date, localNow); ok && days >= 0 && days <= 14 {
			upcomingExams = append(upcomingExams, ex)
		}
	}
	slices.SortFunc(upcomingExams, func(a, b Exam) int {
		if c := cmp.Compare(a.Date, b.Date); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})

	plan := d.ComputeWeekPlan(opts.PlanOptions, opts.Period, opts.IncludeDrafts, localNow)

	return WeeklyReviewSnapshot{
		AcademicYear:       year,
		WeekStart:          ws,
		WeekEnd:            we,
		AlreadyCompleted:   alreadyCompleted,
		CurrentReview:      currentRev,
		History:            history,
		StreakWeeks:        d.ReviewStreak(localNow),
		Report:             rep,
		Health:             health,
		HasHealthDelta:     hasHealthDelta,
		HealthDelta:        healthDelta,
		FocusWeeklyGoalMin: weeklyGoal,
		FocusWeekPercent:   focusPct,
		NewAbsencesCount:   newAbsences,
		NewRemarksCount:    newRemarks,
		TriageItems:        triage,
		AtRiskSubjects:     atRisk,
		AttendanceWarnings: attWarnings,
		UpcomingExams:      upcomingExams,
		DueReviewsCount:    rep.ReviewsDue,
		NextWeekPlan:       plan,
	}
}
