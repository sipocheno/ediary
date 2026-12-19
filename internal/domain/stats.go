package domain

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// SimulatedGrade represents a hypothetical weighted grade used in the What-If calculator.
type SimulatedGrade struct {
	Value  int     `json:"value"`
	Weight float64 `json:"weight"`
}

// TargetRequirement describes how many incoming grades (weight 1.0) are needed to reach a quarter threshold.
type TargetRequirement struct {
	TargetGrade int     `json:"target_grade"` // 3, 4, or 5
	Threshold   float64 `json:"threshold"`
	Reached     bool    `json:"reached"`
	NeedBy5     int     `json:"need_by_5"` // 0 = already reached, -1 = unreachable
	NeedBy4     int     `json:"need_by_4"`
	NeedBy3     int     `json:"need_by_3"`
}

// GradeAnomaly flags an outlier grade that pulls a subject's weighted average sharply downward.
type GradeAnomaly struct {
	GradeID     int     `json:"grade_id"`
	Value       int     `json:"value"`
	Weight      float64 `json:"weight"`
	Date        string  `json:"date"`
	Comment     string  `json:"comment,omitempty"`
	Impact      float64 `json:"impact"` // subject avg with grade minus avg without grade (negative)
	LeaveOutAvg float64 `json:"leave_out_avg"`
}

// CategoryStat aggregates weighted grades by work category (homework, classwork, quiz, test, exam).
type CategoryStat struct {
	Category       string  `json:"category"`
	Count          int     `json:"count"`
	WeightedSum    int     `json:"weighted_sum_100"`
	TotalWeight    int     `json:"total_weight_100"`
	Average        float64 `json:"average"`
	WeightSharePct int     `json:"weight_share_pct"`
}

// SubjectAttendanceStat summarizes missed/late lessons for one subject.
type SubjectAttendanceStat struct {
	Subject        string `json:"subject"`
	AbsentLessons  int    `json:"absent_lessons"`
	ExcusedLessons int    `json:"excused_lessons"`
	SickLessons    int    `json:"sick_lessons"`
	LateCount      int    `json:"late_count"`
	TotalLessons   int    `json:"total_lessons"`
	Warning        bool   `json:"warning,omitempty"`
}

// AttendanceSummary aggregates attendance metrics across subjects.
type AttendanceSummary struct {
	TotalRecords    int                     `json:"total_records"`
	TotalLessons    int                     `json:"total_lessons"`
	AbsentLessons   int                     `json:"absent_lessons"`
	ExcusedLessons  int                     `json:"excused_lessons"`
	SickLessons     int                     `json:"sick_lessons"`
	LateCount       int                     `json:"late_count"`
	WarningSubjects int                     `json:"warning_subjects"`
	BySubject       []SubjectAttendanceStat `json:"by_subject,omitempty"`
}

// ScheduleConflict flags two lessons scheduled on the same day, start time, and overlapping week parity.
type ScheduleConflict struct {
	Day       int    `json:"day"`
	StartTime string `json:"start_time"`
	LessonA   Lesson `json:"lesson_a"`
	LessonB   Lesson `json:"lesson_b"`
}

// DayLoad flags an upcoming date with multiple exams or heavy combined deadline load.
type DayLoad struct {
	Date      string `json:"date"`
	Exams     int    `json:"exams"`
	Homeworks int    `json:"homeworks"`
	Total     int    `json:"total"`
}

// CalendarDay holds all events occurring on a single calendar date.
type CalendarDay struct {
	Date         string
	Day          int
	InMonth      bool
	IsToday      bool
	Exams        []Exam
	Homeworks    []Homework
	Remarks      []Remark
	Attendance   []Attendance
	StudyMinutes int
	Overloaded   bool
}

// MonthCalendarData holds a 6-row (or 5-row) Monday–Sunday monthly grid.
type MonthCalendarData struct {
	Year            int
	Month           time.Month
	Weeks           [][7]CalendarDay
	TotalExams      int
	TotalHW         int
	OverloadedCount int
}

// QuarterScenario represents one realistic mix of marks over the remaining graded works of a quarter.
type QuarterScenario struct {
	Count5   int     `json:"count_5"`
	Count4   int     `json:"count_4"`
	Count3   int     `json:"count_3"`
	Count2   int     `json:"count_2"`
	FinalAvg float64 `json:"final_avg"`
}

// ScenarioReport summarizes reachability and minimal grade combinations for a target quarter grade.
type ScenarioReport struct {
	TargetGrade      int               `json:"target_grade"`
	Threshold        float64           `json:"threshold"`
	RemainingLessons int               `json:"remaining_lessons"`
	GradeWeight      float64           `json:"grade_weight"`
	AlreadyReached   bool              `json:"already_reached"`
	Reachable        bool              `json:"reachable"`
	MaxPossibleAvg   float64           `json:"max_possible_avg"`
	Scenarios        []QuarterScenario `json:"scenarios"`
}

// ActionItem represents a ranked entry in the "Do Next" smart priority queue.
type ActionItem struct {
	Kind         string   `json:"kind"` // "hw" or "exam"
	ID           int      `json:"id"`
	Subject      string   `json:"subject"`
	Title        string   `json:"title"`
	DueDate      string   `json:"due_date"`
	DaysLeft     int      `json:"days_left"`
	HasDate      bool     `json:"has_date"`
	Priority     bool     `json:"priority"`
	Score        int      `json:"score"`
	Reasons      []string `json:"reasons"` // "overdue", "due_today", "due_soon", "priority", "exam", "risk", "goal", "near_5", "drift"
	FocusMinutes int      `json:"focus_minutes"`
}

// LinkedStudyStat aggregates total Pomodoro/manual study time logged for one linked HW or Exam.
type LinkedStudyStat struct {
	TargetKind  string `json:"target_kind"`
	TargetID    int    `json:"target_id"`
	Subject     string `json:"subject"`
	TargetTitle string `json:"target_title"`
	Sessions    int    `json:"sessions"`
	Minutes     int    `json:"minutes"`
}

// SubjectStat aggregates weighted grades (in exact hundredths), 30-day drift, anomalies, and quarter targets.
type SubjectStat struct {
	Subject        string              `json:"subject"`
	Count          int                 `json:"count"`
	WeightedSum    int                 `json:"weighted_sum_100"` // sum(value * weight_100)
	TotalWeight    int                 `json:"total_weight_100"` // sum(weight_100)
	Average        float64             `json:"average"`
	AvgWeight      float64             `json:"avg_weight"`       // mean weight per grade
	HeavyWeightPct int                 `json:"heavy_weight_pct"` // percentage of weight from marks with weight > 1.0
	QuarterGrade   int                 `json:"quarter_grade"`
	PersonalGoal   int                 `json:"personal_goal,omitempty"` // 0 = unset, or 3..5
	Min            int                 `json:"min"`
	Max            int                 `json:"max"`
	Trend          []int               `json:"trend"`
	Targets        []TargetRequirement `json:"targets"`
	HasDrift       bool                `json:"has_drift,omitempty"`
	Recent30dAvg   float64             `json:"recent_30d_avg,omitempty"`
	PriorAvg       float64             `json:"prior_avg,omitempty"`
	Drift30d       float64             `json:"drift_30d,omitempty"`
	Anomalies      []GradeAnomaly      `json:"anomalies,omitempty"`
}

// QuarterCell holds the aggregated weighted average and rounded grade for one subject in one quarter.
type QuarterCell struct {
	Count        int     `json:"count"`
	WeightedSum  int     `json:"weighted_sum_100"`
	TotalWeight  int     `json:"total_weight_100"`
	Average      float64 `json:"average"`
	QuarterGrade int     `json:"quarter_grade"` // 0 when no grades exist in this quarter
	Frozen       bool    `json:"frozen,omitempty"`
}

// AnnualSubjectRow summarizes all four quarters (Q1–Q4) and the computed annual grade for a subject.
type AnnualSubjectRow struct {
	Subject       string         `json:"subject"`
	Quarters      [4]QuarterCell `json:"quarters"` // 0=Q1 .. 3=Q4
	QuartersCount int            `json:"quarters_count"`
	AnnualAvg     float64        `json:"annual_avg"`    // arithmetic mean of existing quarter final grades
	AnnualGrade   int            `json:"annual_grade"`  // rounded annual mark using user thresholds
	YearWeighted  float64        `json:"year_weighted"` // weighted mean of all grades across the year
	PersonalGoal  int            `json:"personal_goal,omitempty"`
}

// WeeklyPoint holds weekly and cumulative weighted averages for a single calendar week.
type WeeklyPoint struct {
	WeekKey       string  `json:"week_key"` // YYYY-MM-DD (Monday)
	Label         string  `json:"label"`    // DD.MM
	WeekAvg       float64 `json:"week_avg"`
	CumulativeAvg float64 `json:"cumulative_avg"`
	WeekSum       int     `json:"week_sum_100"`
	WeekWeight    int     `json:"week_weight_100"`
	CumSum        int     `json:"cum_sum_100"`
	CumWeight     int     `json:"cum_weight_100"`
	GradeCount    int     `json:"grade_count"`
}

// StudyStat aggregates focus time spent on a single subject.
type StudyStat struct {
	Subject  string `json:"subject"`
	Sessions int    `json:"sessions"`
	Minutes  int    `json:"minutes"`
}

// StudySummary aggregates daily/weekly/total focus time, streak, per-subject, and per-task breakdowns.
type StudySummary struct {
	TodayMinutes int               `json:"today_minutes"`
	WeekMinutes  int               `json:"week_minutes"`
	TotalMinutes int               `json:"total_minutes"`
	TotalCount   int               `json:"total_count"`
	StreakDays   int               `json:"streak_days"`
	BySubject    []StudyStat       `json:"by_subject"`
	ByTarget     []LinkedStudyStat `json:"by_target,omitempty"`
}

// HeatmapCell represents a single calendar day in the GitHub-style study activity grid.
type HeatmapCell struct {
	Date    string `json:"date"`    // YYYY-MM-DD
	Minutes int    `json:"minutes"` // total study minutes on this day
	Level   int    `json:"level"`   // intensity bucket 0..4
	Future  bool   `json:"future"`  // true for remaining days after today in the current week
}

// StudyHeatmap holds a Mon–Sun weekly matrix of study activity for the last N weeks.
type StudyHeatmap struct {
	Weeks        int              `json:"weeks"`
	WeekStarts   []time.Time      `json:"week_starts"` // Monday timestamp for each column
	Columns      [][7]HeatmapCell `json:"columns"`     // [weekIdx][0=Mon .. 6=Sun]
	ActiveDays   int              `json:"active_days"`
	TotalMinutes int              `json:"total_minutes"`
	MaxMinutes   int              `json:"max_minutes"`
}

// DashboardSummary aggregates data rendered on the daily overview tab and CLI summary.
type DashboardSummary struct {
	Now           time.Time
	DayIndex      int // 0..5, or -1 for Sunday
	WeekParity    int // WeekOdd or WeekEven for today's bi-weekly schedule
	TodayLessons  []Lesson
	SmartQueue    []ActionItem
	UrgentHWs     []Homework
	UpcomingExams []Exam
	ActiveHW      int
	DoneHW        int
	OverdueHW     int
	OverallSum    int // weighted_sum_100
	OverallWeight int // total_weight_100
	OverallAvg    float64
	TotalGrades   int
	ActiveRemarks int
	TotalRemarks  int
	DraftGrades   int
	Distribution  [6]int // counts indexed by grade value 1..5
	RiskSubjects  []SubjectStat
	DriftAlerts   []SubjectStat
	Attendance    AttendanceSummary
	Conflicts     []ScheduleConflict
	Overloads     []DayLoad
	Study         StudySummary
}

// ExportPayload is the envelope written when exporting a full JSON report.
type ExportPayload struct {
	ExportedAt    time.Time          `json:"exported_at"`
	Period        string             `json:"period"`
	IncludeDrafts bool               `json:"include_drafts"`
	OverallAvg    float64            `json:"overall_average"`
	Stats         []SubjectStat      `json:"subject_stats"`
	Categories    []CategoryStat     `json:"category_stats,omitempty"`
	Annual        []AnnualSubjectRow `json:"annual_matrix,omitempty"`
	Attendance    AttendanceSummary  `json:"attendance_summary"`
	Study         StudySummary       `json:"study_summary"`
	Diary         Diary              `json:"diary"`
}

// CategoryStats breaks down numeric grades by category to highlight where points are gained or lost.
func (d *Diary) CategoryStats(quarter int, subject string, includeDrafts bool) []CategoryStat {
	type acc struct {
		count  int
		wSum   int
		wTotal int
	}
	filterSubj := strings.TrimSpace(subject)
	grouped := make(map[string]*acc)
	grandWeight := 0

	for _, g := range d.Grades {
		if g.Draft && !includeDrafts {
			continue
		}
		if quarter > 0 && g.Quarter != quarter {
			continue
		}
		if filterSubj != "" && g.Subject != filterSubj {
			continue
		}
		cat := NormalizeGradeCategory(g.Category)
		if cat == GradeCatNone {
			continue
		}
		w100 := WeightHundredths(g.Weight)
		grandWeight += w100
		a, ok := grouped[cat]
		if !ok {
			a = &acc{}
			grouped[cat] = a
		}
		a.count++
		a.wSum += g.Value * w100
		a.wTotal += w100
	}

	if len(grouped) == 0 {
		return nil
	}

	order := []string{GradeCatHW, GradeCatClasswork, GradeCatQuiz, GradeCatTest, GradeCatExam}
	out := make([]CategoryStat, 0, len(grouped))
	for _, cat := range order {
		a, ok := grouped[cat]
		if !ok || a.wTotal <= 0 {
			continue
		}
		share := 0
		if grandWeight > 0 {
			share = (a.wTotal * 100) / grandWeight
		}
		out = append(out, CategoryStat{
			Category:       cat,
			Count:          a.count,
			WeightedSum:    a.wSum,
			TotalWeight:    a.wTotal,
			Average:        float64(a.wSum) / float64(a.wTotal),
			WeightSharePct: share,
		})
	}
	return out
}

// AttendanceAnalytics summarizes absences and tardiness across subjects for quarter (0 = all).
func (d *Diary) AttendanceAnalytics(quarter int) AttendanceSummary {
	summary := AttendanceSummary{}
	bySubj := make(map[string]*SubjectAttendanceStat)

	for _, a := range d.Attendance {
		if quarter > 0 && a.Quarter != quarter {
			continue
		}
		lessons := max(1, a.Lessons)
		summary.TotalRecords++
		st, ok := bySubj[a.Subject]
		if !ok {
			st = &SubjectAttendanceStat{Subject: a.Subject}
			bySubj[a.Subject] = st
		}

		switch NormalizeAttendanceKind(a.Kind) {
		case AttendExcused:
			summary.ExcusedLessons += lessons
			summary.TotalLessons += lessons
			st.ExcusedLessons += lessons
			st.TotalLessons += lessons
		case AttendSick:
			summary.SickLessons += lessons
			summary.TotalLessons += lessons
			st.SickLessons += lessons
			st.TotalLessons += lessons
		case AttendLate:
			summary.LateCount += lessons
			st.LateCount += lessons
		default:
			summary.AbsentLessons += lessons
			summary.TotalLessons += lessons
			st.AbsentLessons += lessons
			st.TotalLessons += lessons
		}
	}

	if len(bySubj) > 0 {
		summary.BySubject = make([]SubjectAttendanceStat, 0, len(bySubj))
		for _, st := range bySubj {
			if st.AbsentLessons >= AttendanceUnexcusedWarnThreshold {
				st.Warning = true
				summary.WarningSubjects++
			}
			summary.BySubject = append(summary.BySubject, *st)
		}
		slices.SortFunc(summary.BySubject, func(a, b SubjectAttendanceStat) int {
			if c := cmp.Compare(b.AbsentLessons, a.AbsentLessons); c != 0 {
				return c
			}
			if c := cmp.Compare(b.TotalLessons, a.TotalLessons); c != 0 {
				return c
			}
			return cmp.Compare(a.Subject, b.Subject)
		})
	}
	return summary
}

// ScheduleConflicts detects overlapping lessons on the same weekday, start time, and week parity.
func (d *Diary) ScheduleConflicts() []ScheduleConflict {
	var conflicts []ScheduleConflict
	for day := range WeekdayCount {
		lessons := d.LessonsForDay(day)
		for i := 0; i < len(lessons); i++ {
			for j := i + 1; j < len(lessons); j++ {
				a, b := lessons[i], lessons[j]
				if a.StartTime != b.StartTime {
					continue
				}
				pa := NormalizeWeekParity(a.WeekParity)
				pb := NormalizeWeekParity(b.WeekParity)
				if pa == WeekAll || pb == WeekAll || pa == pb {
					conflicts = append(conflicts, ScheduleConflict{
						Day:       day,
						StartTime: a.StartTime,
						LessonA:   a,
						LessonB:   b,
					})
				}
			}
		}
	}
	return conflicts
}

// OverloadedDays identifies upcoming dates with >=2 exams or >=3 combined exams + active homeworks.
func (d *Diary) OverloadedDays(now time.Time) []DayLoad {
	if now.IsZero() {
		now = time.Now()
	}
	byDate := make(map[string]*DayLoad)
	addDate := func(dateStr string) *DayLoad {
		dl, ok := byDate[dateStr]
		if !ok {
			dl = &DayLoad{Date: dateStr}
			byDate[dateStr] = dl
		}
		return dl
	}

	for _, ex := range d.Exams {
		days, ok := DaysUntilDue(ex.Date, now)
		if !ok || days < 0 {
			continue
		}
		dl := addDate(ex.Date)
		dl.Exams++
		dl.Total++
	}
	for _, h := range d.Homeworks {
		if h.Done {
			continue
		}
		days, ok := DaysUntilDue(h.DueDate, now)
		if !ok || days < 0 {
			continue
		}
		dl := addDate(h.DueDate)
		dl.Homeworks++
		dl.Total++
	}

	out := make([]DayLoad, 0)
	for _, dl := range byDate {
		if dl.Exams >= 2 || dl.Total >= 3 {
			out = append(out, *dl)
		}
	}
	slices.SortFunc(out, func(a, b DayLoad) int {
		return cmp.Compare(a.Date, b.Date)
	})
	return out
}

// MonthCalendar constructs a Monday–Sunday monthly grid populated with exams, homeworks,
// remarks, attendance records, study minutes, and overload markers.
func (d *Diary) MonthCalendar(year int, month time.Month, now time.Time) MonthCalendarData {
	if now.IsZero() {
		now = time.Now()
	}
	todayKey := now.In(time.Local).Format("2006-01-02")

	firstDay := time.Date(year, month, 1, 0, 0, 0, 0, time.Local)
	lastDay := firstDay.AddDate(0, 1, -1)
	gridStart := mondayOfWeek(firstDay)
	gridEndMon := mondayOfWeek(lastDay)
	totalWeeks := int(gridEndMon.Sub(gridStart).Hours()/(24*7)) + 1

	examsByDate := make(map[string][]Exam)
	for _, ex := range d.Exams {
		examsByDate[ex.Date] = append(examsByDate[ex.Date], ex)
	}
	hwsByDate := make(map[string][]Homework)
	for _, h := range d.Homeworks {
		hwsByDate[h.DueDate] = append(hwsByDate[h.DueDate], h)
	}
	remarksByDate := make(map[string][]Remark)
	for _, r := range d.Remarks {
		key := r.Date.In(time.Local).Format("2006-01-02")
		remarksByDate[key] = append(remarksByDate[key], r)
	}
	attByDate := make(map[string][]Attendance)
	for _, a := range d.Attendance {
		key := a.Date.In(time.Local).Format("2006-01-02")
		attByDate[key] = append(attByDate[key], a)
	}
	studyByDate := make(map[string]int)
	for _, s := range d.StudySessions {
		if s.Minutes > 0 {
			key := s.CompletedAt.In(time.Local).Format("2006-01-02")
			studyByDate[key] += s.Minutes
		}
	}

	cal := MonthCalendarData{
		Year:  year,
		Month: month,
		Weeks: make([][7]CalendarDay, totalWeeks),
	}

	for w := range totalWeeks {
		for dayIdx := range 7 {
			cur := gridStart.AddDate(0, 0, w*7+dayIdx)
			key := cur.Format("2006-01-02")
			inMonth := cur.Month() == month && cur.Year() == year

			exs := examsByDate[key]
			hws := hwsByDate[key]
			activeHW := 0
			for _, h := range hws {
				if !h.Done {
					activeHW++
				}
			}
			overloaded := len(exs) >= 2 || len(exs)+activeHW >= 3

			if inMonth {
				cal.TotalExams += len(exs)
				cal.TotalHW += activeHW
				if overloaded {
					cal.OverloadedCount++
				}
			}

			cal.Weeks[w][dayIdx] = CalendarDay{
				Date:         key,
				Day:          cur.Day(),
				InMonth:      inMonth,
				IsToday:      key == todayKey,
				Exams:        exs,
				Homeworks:    hws,
				Remarks:      remarksByDate[key],
				Attendance:   attByDate[key],
				StudyMinutes: studyByDate[key],
				Overloaded:   overloaded,
			}
		}
	}
	return cal
}

// FreezeQuarter captures an immutable end-of-quarter snapshot from official (non-draft)
// numeric grades in quarter (1..4). Returns false if the quarter has no official grades.
func (d *Diary) FreezeQuarter(quarter int, now time.Time) (QuarterSnapshot, bool) {
	if quarter < 1 || quarter > 4 {
		return QuarterSnapshot{}, false
	}
	if now.IsZero() {
		now = time.Now()
	}

	stats := d.SubjectStats(quarter, "", false, now)
	if len(stats) == 0 {
		return QuarterSnapshot{}, false
	}

	subjects := make([]QuarterSnapshotSubject, 0, len(stats))
	for _, st := range stats {
		subjects = append(subjects, QuarterSnapshotSubject{
			Subject:      st.Subject,
			Count:        st.Count,
			WeightedSum:  st.WeightedSum,
			TotalWeight:  st.TotalWeight,
			Average:      st.Average,
			QuarterGrade: st.QuarterGrade,
		})
	}
	slices.SortFunc(subjects, func(a, b QuarterSnapshotSubject) int {
		return cmp.Compare(a.Subject, b.Subject)
	})

	snap := QuarterSnapshot{
		Quarter:    quarter,
		FrozenAt:   now,
		OverallAvg: d.OverallAverage(quarter, false),
		Subjects:   subjects,
	}

	replaced := false
	for i := range d.QuarterSnapshots {
		if d.QuarterSnapshots[i].Quarter == quarter {
			d.QuarterSnapshots[i] = snap
			replaced = true
			break
		}
	}
	if !replaced {
		d.QuarterSnapshots = append(d.QuarterSnapshots, snap)
		slices.SortFunc(d.QuarterSnapshots, func(a, b QuarterSnapshot) int {
			return cmp.Compare(a.Quarter, b.Quarter)
		})
	}
	d.UpdatedAt = now
	return snap, true
}

// SmartQueue ranks incomplete homeworks and unprepared upcoming exams using a composite formula:
// deadline urgency + priority flag + exam weight + subject academic pressure (risk, goal gap, near 5, 30d drift).
func (d *Diary) SmartQueue(quarter int, includeDrafts bool, now time.Time) []ActionItem {
	statsList := d.SubjectStats(quarter, "", includeDrafts, now)
	statsBySubj := make(map[string]SubjectStat, len(statsList))
	for _, st := range statsList {
		statsBySubj[st.Subject] = st
	}

	scoreAcademicPressure := func(subject string) (int, []string) {
		st, ok := statsBySubj[subject]
		if !ok {
			return 0, nil
		}
		pts := 0
		var reasons []string
		if st.QuarterGrade <= 3 {
			pts += 30
			reasons = append(reasons, "risk")
		}
		if st.PersonalGoal >= 3 && st.QuarterGrade < st.PersonalGoal {
			pts += 25
			reasons = append(reasons, "goal")
		} else if st.QuarterGrade == 4 && len(st.Targets) > 2 && st.Targets[2].NeedBy5 > 0 && st.Targets[2].NeedBy5 <= 2 {
			pts += 15
			reasons = append(reasons, "near_5")
		}
		if st.HasDrift && st.Drift30d <= -0.30 {
			pts += 15
			reasons = append(reasons, "drift")
		}
		return pts, reasons
	}

	scoreDeadline := func(days int, hasDate bool) (int, string) {
		if !hasDate {
			return 10, ""
		}
		switch {
		case days < 0:
			return 100 + min(30, (-days)*5), "overdue"
		case days == 0:
			return 85, "due_today"
		case days == 1:
			return 65, "due_soon"
		case days <= 3:
			return 45, "due_soon"
		case days <= 7:
			return 25, ""
		default:
			return 10, ""
		}
	}

	items := make([]ActionItem, 0, len(d.Homeworks)+len(d.Exams))

	for _, h := range d.Homeworks {
		if h.Done {
			continue
		}
		days, ok := DaysUntilDue(h.DueDate, now)
		score, dlReason := scoreDeadline(days, ok)
		reasons := make([]string, 0, 4)
		if dlReason != "" {
			reasons = append(reasons, dlReason)
		}
		if h.Priority {
			score += 30
			reasons = append(reasons, "priority")
		}
		acPts, acReasons := scoreAcademicPressure(h.Subject)
		score += acPts
		reasons = append(reasons, acReasons...)

		items = append(items, ActionItem{
			Kind:         TargetKindHW,
			ID:           h.ID,
			Subject:      h.Subject,
			Title:        h.Task,
			DueDate:      h.DueDate,
			DaysLeft:     days,
			HasDate:      ok,
			Priority:     h.Priority,
			Score:        score,
			Reasons:      reasons,
			FocusMinutes: d.StudyMinutesForTarget(TargetKindHW, h.ID),
		})
	}

	for _, ex := range d.Exams {
		if ex.Prepared {
			continue
		}
		days, ok := DaysUntilDue(ex.Date, now)
		if ok && days < 0 {
			continue
		}
		score, dlReason := scoreDeadline(days, ok)
		score += 20 // exams carry higher grade weight than routine homework
		reasons := make([]string, 0, 5)
		if dlReason != "" {
			reasons = append(reasons, dlReason)
		}
		reasons = append(reasons, "exam")
		acPts, acReasons := scoreAcademicPressure(ex.Subject)
		score += acPts
		reasons = append(reasons, acReasons...)

		items = append(items, ActionItem{
			Kind:         TargetKindExam,
			ID:           ex.ID,
			Subject:      ex.Subject,
			Title:        ex.Title,
			DueDate:      ex.Date,
			DaysLeft:     days,
			HasDate:      ok,
			Score:        score,
			Reasons:      reasons,
			FocusMinutes: d.StudyMinutesForTarget(TargetKindExam, ex.ID),
		})
	}

	slices.SortStableFunc(items, func(a, b ActionItem) int {
		if c := cmp.Compare(b.Score, a.Score); c != 0 {
			return c
		}
		if c := cmp.Compare(a.DueDate, b.DueDate); c != 0 {
			return c
		}
		if a.Kind != b.Kind {
			if a.Kind == TargetKindExam {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return items
}

// QuarterGrade computes the resulting quarter mark using exact integer-hundredths thresholds.
func QuarterGrade(weightedSum, totalWeight int, cfg Settings) int {
	if totalWeight <= 0 {
		return 0
	}
	s100 := weightedSum * 100
	switch {
	case s100 >= cfg.ThresholdHundredths(5)*totalWeight:
		return 5
	case s100 >= cfg.ThresholdHundredths(4)*totalWeight:
		return 4
	case s100 >= cfg.ThresholdHundredths(3)*totalWeight:
		return 3
	default:
		return 2
	}
}

// GradesNeededFor computes the minimum count of incomingGrade (with incomingWeight100 in hundredths)
// required to reach at least threshold100 (in hundredths, e.g. 450 for 4.50).
func GradesNeededFor(weightedSum100, totalWeight100, threshold100, incomingGrade, incomingWeight100 int) int {
	if incomingWeight100 <= 0 {
		incomingWeight100 = 100
	}
	if totalWeight100 <= 0 {
		if incomingGrade*100 >= threshold100 {
			return 1
		}
		return -1
	}
	deficit := threshold100*totalWeight100 - weightedSum100*100
	if deficit <= 0 {
		return 0
	}
	step := incomingWeight100 * (incomingGrade*100 - threshold100)
	if step <= 0 {
		return -1
	}
	return (deficit + step - 1) / step
}

// SafetyMarginFor computes how many lower marks (badGrade with badWeight100 in hundredths)
// can be received while remaining at or above threshold100.
func SafetyMarginFor(weightedSum100, totalWeight100, threshold100, badGrade, badWeight100 int) int {
	if totalWeight100 <= 0 {
		return 0
	}
	if badWeight100 <= 0 {
		badWeight100 = 100
	}
	surplus := weightedSum100*100 - threshold100*totalWeight100
	if surplus < 0 {
		return 0
	}
	loss := badWeight100 * (threshold100 - badGrade*100)
	if loss <= 0 {
		return -1
	}
	return surplus / loss
}

// SolveQuarterScenarios computes realistic minimal combinations of grades over remainingLessons
// (each with weight gradeWeight) that reach threshold100 for targetGrade.
func SolveQuarterScenarios(weightedSum100, totalWeight100, targetGrade, threshold100, remainingLessons int, gradeWeight float64) ScenarioReport {
	remainingLessons = max(1, min(20, remainingLessons))
	w := NormalizeWeight(gradeWeight)
	w100 := WeightHundredths(w)

	newTotalW := totalWeight100 + remainingLessons*w100
	maxSum := weightedSum100 + remainingLessons*5*w100
	maxPossibleAvg := 0.0
	if newTotalW > 0 {
		maxPossibleAvg = float64(maxSum) / float64(newTotalW)
	}

	report := ScenarioReport{
		TargetGrade:      targetGrade,
		Threshold:        float64(threshold100) / 100.0,
		RemainingLessons: remainingLessons,
		GradeWeight:      w,
		AlreadyReached:   totalWeight100 > 0 && weightedSum100*100 >= threshold100*totalWeight100,
		MaxPossibleAvg:   maxPossibleAvg,
	}

	if maxSum*100 < threshold100*newTotalW {
		report.Reachable = false
		return report
	}
	report.Reachable = true

	deficit := threshold100*newTotalW - weightedSum100*100
	minS := 0
	if deficit > 0 {
		step := w100 * 100
		minS = (deficit + step - 1) / step
	}
	targetS := max(minS, 2*remainingLessons)

	candidates := make([]QuarterScenario, 0)
	for c2 := 0; c2 <= remainingLessons; c2++ {
		for c3 := 0; c3 <= remainingLessons-c2; c3++ {
			for c4 := 0; c4 <= remainingLessons-c2-c3; c4++ {
				c5 := remainingLessons - c2 - c3 - c4
				if 5*c5+4*c4+3*c3+2*c2 != targetS {
					continue
				}
				finalSum := weightedSum100 + targetS*w100
				candidates = append(candidates, QuarterScenario{
					Count5:   c5,
					Count4:   c4,
					Count3:   c3,
					Count2:   c2,
					FinalAvg: float64(finalSum) / float64(newTotalW),
				})
			}
		}
	}

	slices.SortFunc(candidates, func(a, b QuarterScenario) int {
		if c := cmp.Compare(a.Count2, b.Count2); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Count3, b.Count3); c != 0 {
			return c
		}
		return cmp.Compare(a.Count5, b.Count5)
	})

	if len(candidates) > 4 {
		candidates = candidates[:4]
	}
	report.Scenarios = candidates
	return report
}

func buildTargets(wSum100, wTotal100 int, cfg Settings) []TargetRequirement {
	targets := make([]TargetRequirement, 0, 3)
	for _, t := range []int{3, 4, 5} {
		thr100 := cfg.ThresholdHundredths(t)
		targets = append(targets, TargetRequirement{
			TargetGrade: t,
			Threshold:   float64(thr100) / 100.0,
			Reached:     wTotal100 > 0 && wSum100*100 >= thr100*wTotal100,
			NeedBy5:     GradesNeededFor(wSum100, wTotal100, thr100, 5, 100),
			NeedBy4:     GradesNeededFor(wSum100, wTotal100, thr100, 4, 100),
			NeedBy3:     GradesNeededFor(wSum100, wTotal100, thr100, 3, 100),
		})
	}
	return targets
}

// SimulateSubject applies hypothetical grades on top of an existing subject statistic without mutating base.
func SimulateSubject(base SubjectStat, extra []SimulatedGrade, cfg Settings) SubjectStat {
	res := base
	res.Trend = slices.Clone(base.Trend)
	for _, sg := range extra {
		w100 := WeightHundredths(sg.Weight)
		res.WeightedSum += sg.Value * w100
		res.TotalWeight += w100
		res.Count++
		if sg.Value < res.Min || res.Min == 0 {
			res.Min = sg.Value
		}
		if sg.Value > res.Max {
			res.Max = sg.Value
		}
		res.Trend = append(res.Trend, sg.Value)
	}
	if len(res.Trend) > 10 {
		res.Trend = res.Trend[len(res.Trend)-10:]
	}
	if res.TotalWeight > 0 {
		res.Average = float64(res.WeightedSum) / float64(res.TotalWeight)
	}
	if res.Count > 0 {
		res.AvgWeight = (float64(res.TotalWeight) / 100.0) / float64(res.Count)
	}
	res.QuarterGrade = QuarterGrade(res.WeightedSum, res.TotalWeight, cfg)
	res.Targets = buildTargets(res.WeightedSum, res.TotalWeight, cfg)
	return res
}

// OverallWeightedTotals returns exact weighted sum and total weight (in hundredths) for the selected quarter.
func (d *Diary) OverallWeightedTotals(quarter int, includeDrafts bool) (sum100, weight100 int) {
	for _, g := range d.Grades {
		if g.Draft && !includeDrafts {
			continue
		}
		if quarter > 0 && g.Quarter != quarter {
			continue
		}
		w100 := WeightHundredths(g.Weight)
		sum100 += g.Value * w100
		weight100 += w100
	}
	return sum100, weight100
}

// OverallAverage computes the weighted arithmetic mean for the selected quarter (0 = all).
func (d *Diary) OverallAverage(quarter int, includeDrafts bool) float64 {
	sum100, weight100 := d.OverallWeightedTotals(quarter, includeDrafts)
	if weight100 == 0 {
		return 0
	}
	return float64(sum100) / float64(weight100)
}

// GradeDistribution returns numeric grade counts indexed by mark value (1..5).
func (d *Diary) GradeDistribution(quarter int, includeDrafts bool) [6]int {
	var dist [6]int
	for _, g := range d.Grades {
		if g.Draft && !includeDrafts {
			continue
		}
		if quarter > 0 && g.Quarter != quarter {
			continue
		}
		if g.Value >= 1 && g.Value <= 5 {
			dist[g.Value]++
		}
	}
	return dist
}

// SubjectStats builds per-subject statistics including 30-day drift and anomaly detection.
func (d *Diary) SubjectStats(quarter int, query string, includeDrafts bool, now time.Time) []SubjectStat {
	if now.IsZero() {
		now = time.Now()
	}

	type item struct {
		grade Grade
		w100  int
	}
	type acc struct {
		wSum, wTotal, heavyW, count, min, max int
		items                                 []item
	}
	q := strings.ToLower(strings.TrimSpace(query))
	grouped := make(map[string]*acc)
	cutoff30 := now.AddDate(0, 0, -30)

	for _, g := range d.Grades {
		if g.Draft && !includeDrafts {
			continue
		}
		if quarter > 0 && g.Quarter != quarter {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(g.Subject), q) {
			continue
		}
		w100 := WeightHundredths(g.Weight)
		a, ok := grouped[g.Subject]
		if !ok {
			a = &acc{min: g.Value, max: g.Value}
			grouped[g.Subject] = a
		}
		a.wSum += g.Value * w100
		a.wTotal += w100
		if w100 > 100 {
			a.heavyW += w100
		}
		a.count++
		if g.Value < a.min {
			a.min = g.Value
		}
		if g.Value > a.max {
			a.max = g.Value
		}
		a.items = append(a.items, item{grade: g, w100: w100})
	}

	stats := make([]SubjectStat, 0, len(grouped))
	for subj, a := range grouped {
		slices.SortFunc(a.items, func(x, y item) int {
			if c := x.grade.Date.Compare(y.grade.Date); c != 0 {
				return c
			}
			return cmp.Compare(x.grade.ID, y.grade.ID)
		})
		start := max(0, len(a.items)-8)
		trend := make([]int, 0, len(a.items)-start)
		for _, it := range a.items[start:] {
			trend = append(trend, it.grade.Value)
		}

		personalGoal := 0
		if note, ok := d.GetSubjectNote(subj); ok {
			personalGoal = note.TargetGrade
		}

		avg := float64(a.wSum) / float64(a.wTotal)
		heavyPct := 0
		if a.wTotal > 0 {
			heavyPct = (a.heavyW * 100) / a.wTotal
		}

		var recSum, recW, priorSum, priorW int
		for _, it := range a.items {
			if !it.grade.Date.Before(cutoff30) {
				recSum += it.grade.Value * it.w100
				recW += it.w100
			} else {
				priorSum += it.grade.Value * it.w100
				priorW += it.w100
			}
		}

		var hasDrift bool
		var recentAvg, priorAvg, drift30d float64
		if recW > 0 {
			recentAvg = float64(recSum) / float64(recW)
		}
		if priorW > 0 {
			priorAvg = float64(priorSum) / float64(priorW)
		}
		if recW > 0 && priorW > 0 {
			hasDrift = true
			drift30d = recentAvg - priorAvg
		}

		var anomalies []GradeAnomaly
		if a.count >= 3 {
			for _, it := range a.items {
				remW := a.wTotal - it.w100
				if remW <= 0 {
					continue
				}
				leaveOutAvg := float64(a.wSum-it.grade.Value*it.w100) / float64(remW)
				diffFromRest := float64(it.grade.Value) - leaveOutAvg
				impact := avg - leaveOutAvg
				if diffFromRest <= -1.25 || impact <= -0.35 {
					anomalies = append(anomalies, GradeAnomaly{
						GradeID:     it.grade.ID,
						Value:       it.grade.Value,
						Weight:      NormalizeWeight(it.grade.Weight),
						Date:        it.grade.Date.Format("2006-01-02"),
						Comment:     it.grade.Comment,
						Impact:      impact,
						LeaveOutAvg: leaveOutAvg,
					})
				}
			}
			slices.SortFunc(anomalies, func(x, y GradeAnomaly) int {
				return cmp.Compare(x.Impact, y.Impact)
			})
		}

		stats = append(stats, SubjectStat{
			Subject:        subj,
			Count:          a.count,
			WeightedSum:    a.wSum,
			TotalWeight:    a.wTotal,
			Average:        avg,
			AvgWeight:      (float64(a.wTotal) / 100.0) / float64(a.count),
			HeavyWeightPct: heavyPct,
			QuarterGrade:   QuarterGrade(a.wSum, a.wTotal, d.Settings),
			PersonalGoal:   personalGoal,
			Min:            a.min,
			Max:            a.max,
			Trend:          trend,
			Targets:        buildTargets(a.wSum, a.wTotal, d.Settings),
			HasDrift:       hasDrift,
			Recent30dAvg:   recentAvg,
			PriorAvg:       priorAvg,
			Drift30d:       drift30d,
			Anomalies:      anomalies,
		})
	}

	slices.SortFunc(stats, func(a, b SubjectStat) int {
		return cmp.Compare(a.Subject, b.Subject)
	})
	return stats
}

// AnnualMatrix builds a Q1–Q4 and annual grade matrix for every subject matching query.
// Frozen quarters use their archived QuarterSnapshot so retroactive edits never alter closed quarters.
func (d *Diary) AnnualMatrix(query string, includeDrafts bool) []AnnualSubjectRow {
	type qAcc struct {
		count  int
		wSum   int
		wTotal int
	}
	type subjAcc struct {
		q      [4]qAcc
		frozen [4]bool
		qGrade [4]int
		qAvg   [4]float64
	}

	q := strings.ToLower(strings.TrimSpace(query))
	grouped := make(map[string]*subjAcc)

	var frozenQuarter [4]bool
	for quarter := 1; quarter <= 4; quarter++ {
		snap, ok := d.GetQuarterSnapshot(quarter)
		if !ok {
			continue
		}
		qi := quarter - 1
		frozenQuarter[qi] = true
		for _, sub := range snap.Subjects {
			if q != "" && !strings.Contains(strings.ToLower(sub.Subject), q) {
				continue
			}
			acc, exists := grouped[sub.Subject]
			if !exists {
				acc = &subjAcc{}
				grouped[sub.Subject] = acc
			}
			acc.q[qi] = qAcc{
				count:  sub.Count,
				wSum:   sub.WeightedSum,
				wTotal: sub.TotalWeight,
			}
			acc.frozen[qi] = true
			acc.qGrade[qi] = sub.QuarterGrade
			acc.qAvg[qi] = sub.Average
		}
	}

	for _, g := range d.Grades {
		if g.Draft && !includeDrafts {
			continue
		}
		qi := g.Quarter - 1
		if qi < 0 || qi > 3 || frozenQuarter[qi] {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(g.Subject), q) {
			continue
		}
		w100 := WeightHundredths(g.Weight)
		acc, ok := grouped[g.Subject]
		if !ok {
			acc = &subjAcc{}
			grouped[g.Subject] = acc
		}
		acc.q[qi].count++
		acc.q[qi].wSum += g.Value * w100
		acc.q[qi].wTotal += w100
	}

	rows := make([]AnnualSubjectRow, 0, len(grouped))
	for subj, acc := range grouped {
		row := AnnualSubjectRow{Subject: subj}
		if note, ok := d.GetSubjectNote(subj); ok {
			row.PersonalGoal = note.TargetGrade
		}

		qGradeSum := 0
		ySum, yTotal := 0, 0
		for i := range 4 {
			qa := acc.q[i]
			if qa.wTotal <= 0 && !acc.frozen[i] {
				continue
			}
			var qGrade int
			var qAvg float64
			if acc.frozen[i] {
				qGrade = acc.qGrade[i]
				qAvg = acc.qAvg[i]
			} else {
				qGrade = QuarterGrade(qa.wSum, qa.wTotal, d.Settings)
				qAvg = float64(qa.wSum) / float64(qa.wTotal)
			}
			row.Quarters[i] = QuarterCell{
				Count:        qa.count,
				WeightedSum:  qa.wSum,
				TotalWeight:  qa.wTotal,
				Average:      qAvg,
				QuarterGrade: qGrade,
				Frozen:       acc.frozen[i],
			}
			qGradeSum += qGrade
			row.QuartersCount++
			ySum += qa.wSum
			yTotal += qa.wTotal
		}
		if yTotal > 0 {
			row.YearWeighted = float64(ySum) / float64(yTotal)
		}
		if row.QuartersCount > 0 {
			row.AnnualAvg = float64(qGradeSum) / float64(row.QuartersCount)
			row.AnnualGrade = QuarterGrade(qGradeSum, row.QuartersCount, d.Settings)
		}
		rows = append(rows, row)
	}

	slices.SortFunc(rows, func(a, b AnnualSubjectRow) int {
		return cmp.Compare(a.Subject, b.Subject)
	})
	return rows
}

// StudyHeatmapLevel maps daily study minutes to a 5-step intensity bucket (0..4):
// 0 = none, 1 = 1–24m, 2 = 25–59m, 3 = 60–119m, 4 = 120m+.
func StudyHeatmapLevel(minutes int) int {
	switch {
	case minutes <= 0:
		return 0
	case minutes < 25:
		return 1
	case minutes < 60:
		return 2
	case minutes < 120:
		return 3
	default:
		return 4
	}
}

// StudyHeatmap builds a GitHub-contributions-style Mon–Sun grid covering the last N weeks
// ending with the week containing now. Pass an empty subject for overall activity across all subjects.
func (d *Diary) StudyHeatmap(now time.Time, weeks int, subject string) StudyHeatmap {
	if weeks <= 0 {
		weeks = 12
	}
	filterSubj := strings.TrimSpace(subject)

	localNow := now.In(time.Local)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.Local)
	endMonday := mondayOfWeek(today)
	startMonday := endMonday.AddDate(0, 0, -(weeks-1)*7)

	dailyMinutes := make(map[string]int)
	for _, s := range d.StudySessions {
		if s.Minutes <= 0 {
			continue
		}
		if filterSubj != "" && s.Subject != filterSubj {
			continue
		}
		t := s.CompletedAt.In(time.Local)
		if t.Before(startMonday) {
			continue
		}
		key := t.Format("2006-01-02")
		dailyMinutes[key] += s.Minutes
	}

	hm := StudyHeatmap{
		Weeks:      weeks,
		WeekStarts: make([]time.Time, weeks),
		Columns:    make([][7]HeatmapCell, weeks),
	}

	for w := range weeks {
		colMonday := startMonday.AddDate(0, 0, w*7)
		hm.WeekStarts[w] = colMonday
		for day := range 7 {
			cellDate := colMonday.AddDate(0, 0, day)
			key := cellDate.Format("2006-01-02")
			future := cellDate.After(today)
			mins := 0
			if !future {
				mins = dailyMinutes[key]
				if mins > 0 {
					hm.ActiveDays++
					hm.TotalMinutes += mins
					if mins > hm.MaxMinutes {
						hm.MaxMinutes = mins
					}
				}
			}
			hm.Columns[w][day] = HeatmapCell{
				Date:    key,
				Minutes: mins,
				Level:   StudyHeatmapLevel(mins),
				Future:  future,
			}
		}
	}

	return hm
}

func mondayOfWeek(t time.Time) time.Time {
	local := t.In(time.Local)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.Local)
	wd := int(midnight.Weekday())
	if wd == 0 {
		wd = 7
	}
	return midnight.AddDate(0, 0, -(wd - 1))
}

// WeeklyAverages groups numeric grades into Monday–Sunday buckets.
// Passing an empty subject computes the overall average trend across all subjects.
func (d *Diary) WeeklyAverages(quarter int, subject string, maxWeeks int, includeDrafts bool) []WeeklyPoint {
	type bucket struct {
		monday time.Time
		wSum   int
		wTotal int
		count  int
	}

	buckets := make(map[string]*bucket)
	for _, g := range d.Grades {
		if g.Draft && !includeDrafts {
			continue
		}
		if quarter > 0 && g.Quarter != quarter {
			continue
		}
		if subject != "" && g.Subject != subject {
			continue
		}
		w100 := WeightHundredths(g.Weight)
		mon := mondayOfWeek(g.Date)
		key := mon.Format("2006-01-02")
		b, ok := buckets[key]
		if !ok {
			buckets[key] = &bucket{monday: mon, wSum: g.Value * w100, wTotal: w100, count: 1}
			continue
		}
		b.wSum += g.Value * w100
		b.wTotal += w100
		b.count++
	}

	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	points := make([]WeeklyPoint, 0, len(keys))
	cumSum, cumWeight := 0, 0
	for _, k := range keys {
		b := buckets[k]
		cumSum += b.wSum
		cumWeight += b.wTotal
		points = append(points, WeeklyPoint{
			WeekKey:       k,
			Label:         b.monday.Format("02.01"),
			WeekAvg:       float64(b.wSum) / float64(b.wTotal),
			CumulativeAvg: float64(cumSum) / float64(cumWeight),
			WeekSum:       b.wSum,
			WeekWeight:    b.wTotal,
			CumSum:        cumSum,
			CumWeight:     cumWeight,
			GradeCount:    b.count,
		})
	}

	if maxWeeks > 0 && len(points) > maxWeeks {
		points = points[len(points)-maxWeeks:]
	}
	return points
}

// StudyAnalytics computes today's and this week's focus minutes, consecutive-day streak,
// per-subject breakdown, and per-linked-target breakdown.
func (d *Diary) StudyAnalytics(now time.Time) StudySummary {
	type targetKey struct {
		kind string
		id   int
	}
	localNow := now.In(time.Local)
	todayKey := localNow.Format("2006-01-02")
	weekStart := mondayOfWeek(localNow)

	summary := StudySummary{}
	bySubj := make(map[string]*StudyStat)
	byTarget := make(map[targetKey]*LinkedStudyStat)
	activeDays := make(map[string]struct{})

	for _, s := range d.StudySessions {
		if s.Minutes <= 0 {
			continue
		}
		t := s.CompletedAt.In(time.Local)
		dayKey := t.Format("2006-01-02")
		activeDays[dayKey] = struct{}{}

		summary.TotalMinutes += s.Minutes
		summary.TotalCount++
		if dayKey == todayKey {
			summary.TodayMinutes += s.Minutes
		}
		if !t.Before(weekStart) {
			summary.WeekMinutes += s.Minutes
		}

		subj := s.Subject
		if subj == "" {
			subj = "General"
		}
		st, ok := bySubj[subj]
		if !ok {
			bySubj[subj] = &StudyStat{Subject: subj, Sessions: 1, Minutes: s.Minutes}
		} else {
			st.Sessions++
			st.Minutes += s.Minutes
		}

		if s.TargetKind != "" && s.TargetID > 0 {
			tk := targetKey{kind: s.TargetKind, id: s.TargetID}
			lt, ok := byTarget[tk]
			if !ok {
				byTarget[tk] = &LinkedStudyStat{
					TargetKind:  s.TargetKind,
					TargetID:    s.TargetID,
					Subject:     subj,
					TargetTitle: s.TargetTitle,
					Sessions:    1,
					Minutes:     s.Minutes,
				}
			} else {
				lt.Sessions++
				lt.Minutes += s.Minutes
				if lt.TargetTitle == "" && s.TargetTitle != "" {
					lt.TargetTitle = s.TargetTitle
				}
			}
		}
	}

	cursor := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.Local)
	if _, ok := activeDays[cursor.Format("2006-01-02")]; !ok {
		cursor = cursor.AddDate(0, 0, -1)
	}
	for {
		if _, ok := activeDays[cursor.Format("2006-01-02")]; !ok {
			break
		}
		summary.StreakDays++
		cursor = cursor.AddDate(0, 0, -1)
	}

	summary.BySubject = make([]StudyStat, 0, len(bySubj))
	for _, st := range bySubj {
		summary.BySubject = append(summary.BySubject, *st)
	}
	slices.SortFunc(summary.BySubject, func(a, b StudyStat) int {
		if c := cmp.Compare(b.Minutes, a.Minutes); c != 0 {
			return c
		}
		return cmp.Compare(a.Subject, b.Subject)
	})

	if len(byTarget) > 0 {
		summary.ByTarget = make([]LinkedStudyStat, 0, len(byTarget))
		for _, lt := range byTarget {
			summary.ByTarget = append(summary.ByTarget, *lt)
		}
		slices.SortFunc(summary.ByTarget, func(a, b LinkedStudyStat) int {
			if c := cmp.Compare(b.Minutes, a.Minutes); c != 0 {
				return c
			}
			return cmp.Compare(a.TargetTitle, b.TargetTitle)
		})
	}
	return summary
}

// Dashboard builds the overview summary for the given quarter, timestamp, and draft preview mode.
func (d *Diary) Dashboard(quarter int, now time.Time, includeDrafts bool) DashboardSummary {
	dayIdx := int(now.Weekday()) - 1
	if dayIdx < 0 || dayIdx >= WeekdayCount {
		dayIdx = -1
	}
	weekParity := CurrentWeekParity(now)

	wSum, wTotal := d.OverallWeightedTotals(quarter, includeDrafts)
	avg := 0.0
	if wTotal > 0 {
		avg = float64(wSum) / float64(wTotal)
	}

	summary := DashboardSummary{
		Now:           now,
		DayIndex:      dayIdx,
		WeekParity:    weekParity,
		OverallSum:    wSum,
		OverallWeight: wTotal,
		OverallAvg:    avg,
		ActiveRemarks: d.ActiveRemarkCount(quarter),
		TotalRemarks:  d.RemarkCount(quarter),
		DraftGrades:   d.DraftGradeCount(quarter),
		Distribution:  d.GradeDistribution(quarter, includeDrafts),
		SmartQueue:    d.SmartQueue(quarter, includeDrafts, now),
		UpcomingExams: d.FilterExams("", true, now),
		Attendance:    d.AttendanceAnalytics(quarter),
		Conflicts:     d.ScheduleConflicts(),
		Overloads:     d.OverloadedDays(now),
		Study:         d.StudyAnalytics(now),
	}
	if dayIdx >= 0 {
		summary.TodayLessons = d.LessonsForDayWeek(dayIdx, weekParity)
	}

	for _, g := range d.Grades {
		if g.Draft && !includeDrafts {
			continue
		}
		if quarter == 0 || g.Quarter == quarter {
			summary.TotalGrades++
		}
	}

	for _, h := range d.FilterHomeworks("", false) {
		if h.Done {
			summary.DoneHW++
			continue
		}
		summary.ActiveHW++
		days, ok := DaysUntilDue(h.DueDate, now)
		if ok && days < 0 {
			summary.OverdueHW++
		}
		if h.Priority || (ok && days <= 2) {
			summary.UrgentHWs = append(summary.UrgentHWs, h)
		}
	}

	for _, st := range d.SubjectStats(quarter, "", includeDrafts, now) {
		if (st.HasDrift && st.Drift30d <= -0.30) || len(st.Anomalies) > 0 {
			summary.DriftAlerts = append(summary.DriftAlerts, st)
		}
		if st.QuarterGrade <= 3 {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
			continue
		}
		if st.PersonalGoal >= 3 && st.QuarterGrade < st.PersonalGoal {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
			continue
		}
		if st.QuarterGrade == 4 && st.Targets[2].NeedBy5 > 0 && st.Targets[2].NeedBy5 <= 2 {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
		}
	}
	return summary
}
