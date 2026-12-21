package domain

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// ── 1. Daily Study Auto-Planner (Part III.5) ─────────────────────────────────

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
	localNow := resolveNow(now).In(time.Local)
	year := d.ActiveYear()
	dateStr := localNow.Format("2006-01-02")

	// Start planning after the last effective lesson (+30m decompression) or current time rounded up to 5 min.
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
	// Allow planning up to max(remainingGoal, 150) minutes when urgent tasks exist.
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

// ── 2. Period & Year Comparisons, Stats Sorting, Workload/Burnout (Part III.6) ──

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
	localNow := resolveNow(now).In(time.Local)
	year := d.ActiveYear()
	endOfToday := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 23, 59, 59, 999999999, time.Local)
	cutoff7 := localNow.AddDate(0, 0, -7)
	cutoff14 := localNow.AddDate(0, 0, -14)

	var rep WorkloadReport
	for _, s := range d.StudySessions {
		if s.AcademicYear != year || s.Minutes <= 0 {
			continue
		}
		t := s.CompletedAt.In(time.Local)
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
	if rep.FocusWeekMin >= 900 { // >= 15h/week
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

// ── 3. Global Full-Text Search Across All Entities (Part IV.1) ───────────────

type SearchHitKind string

const (
	HitGrade      SearchHitKind = "grade"
	HitRemark     SearchHitKind = "remark"
	HitAttendance SearchHitKind = "attendance"
	HitHomework   SearchHitKind = "hw"
	HitExam       SearchHitKind = "exam"
	HitSubject    SearchHitKind = "subject"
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
}

// GlobalSearch performs a case-insensitive full-text search across every active-year collection.
func (d *Diary) GlobalSearch(query string, now time.Time) []SearchHit {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	year := d.ActiveYear()
	yc := d.ActiveYearConfig()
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
		valStr := FormatGradeValue(g.Value100, yc.GradingScale)
		if match(g.Subject, g.Comment, g.Category, valStr) {
			hits = append(hits, SearchHit{
				Kind:    HitGrade,
				ID:      g.ID,
				Subject: g.Subject,
				Title:   fmt.Sprintf("%s: %s (×%s)", g.Subject, valStr, FormatWeight(g.Weight)),
				Detail:  g.Comment,
				Date:    g.Date.Format("2006-01-02"),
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
				Date:    r.Date.Format("2006-01-02"),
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
				Date:    a.Date.Format("2006-01-02"),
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
	for _, ex := range d.FilterExams("", false, now) {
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
	for _, s := range d.RecentStudySessions("") {
		if match(s.Subject, s.Notes, s.TargetTitle) {
			hits = append(hits, SearchHit{
				Kind:    HitSession,
				ID:      s.ID,
				Subject: s.Subject,
				Title:   fmt.Sprintf("%s (%dm)", s.Subject, s.Minutes),
				Detail:  strings.TrimSpace(s.TargetTitle + " " + s.Notes),
				Date:    s.CompletedAt.In(time.Local).Format("2006-01-02"),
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
	for _, rc := range d.FilterReviewCards("", false, now) {
		if match(rc.Subject, rc.Prompt, rc.Answer) {
			hits = append(hits, SearchHit{
				Kind:    HitReviewCard,
				ID:      rc.ID,
				Subject: rc.Subject,
				Title:   fmt.Sprintf("%s — %s", rc.Subject, rc.Prompt),
				Detail:  rc.Answer,
				Date:    rc.NextReview,
			})
		}
	}

	return hits
}
