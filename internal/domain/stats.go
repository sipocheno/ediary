package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	LiveLessonNone     = ""
	LiveLessonInClass  = "in_class"
	LiveLessonBreak    = "break"
	LiveLessonUpcoming = "upcoming"
)

// LiveLessonInfo describes real-time class/break status relative to BellSchedule and today's schedule.
type LiveLessonInfo struct {
	State          string  `json:"state"`
	CurrentLesson  *Lesson `json:"current_lesson,omitempty"`
	CurrentEndTime string  `json:"current_end_time,omitempty"`
	NextLesson     *Lesson `json:"next_lesson,omitempty"`
	NextEndTime    string  `json:"next_end_time,omitempty"`
	MinutesLeft    int     `json:"minutes_left"`
}

// YearSummary summarizes records and average for one academic year in the multi-year archive.
type YearSummary struct {
	Year            string  `json:"year"`
	Active          bool    `json:"active"`
	GradeCount      int     `json:"grade_count"`
	RemarkCount     int     `json:"remark_count"`
	AttendanceCount int     `json:"attendance_count"`
	FrozenPeriods   int     `json:"frozen_periods"`
	OverallAvg      float64 `json:"overall_avg"`
	OverallTier     int     `json:"overall_tier"`
}

// GradeBucket represents one bar in the scale-aware grade distribution chart.
type GradeBucket struct {
	Label string `json:"label"`
	Tier  int    `json:"tier"` // 0..3 semantic color tier
	Count int    `json:"count"`
}

// SimulatedGrade represents a hypothetical weighted grade used in the What-If calculator.
type SimulatedGrade struct {
	Value  int     `json:"value"`
	Weight float64 `json:"weight"`
}

// TargetRequirement describes how many incoming grades (weight 1.0) are needed to reach a threshold tier.
type TargetRequirement struct {
	Tier        int     `json:"tier"`         // 1=Pass, 2=Good, 3=Excellent
	TargetGrade int     `json:"target_grade"` // Representative discrete mark for this tier
	Threshold   float64 `json:"threshold"`
	Reached     bool    `json:"reached"`
	NeedMarks   [3]int  `json:"need_marks"`  // QuickMarks[3], QuickMarks[2], QuickMarks[1] (high to low)
	NeedCounts  [3]int  `json:"need_counts"` // 0 = already reached, -1 = unreachable
}

// GradeAnomaly flags an outlier grade that pulls a subject's weighted average sharply downward.
type GradeAnomaly struct {
	GradeID     int     `json:"grade_id"`
	Value       int     `json:"value"`
	Weight      float64 `json:"weight"`
	Date        string  `json:"date"`
	Comment     string  `json:"comment,omitempty"`
	Impact      float64 `json:"impact"`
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

// MonthCalendarData holds a 5- or 6-row Monday–Sunday monthly grid.
type MonthCalendarData struct {
	Year            int
	Month           time.Month
	Weeks           [][7]CalendarDay
	TotalExams      int
	TotalHW         int
	OverloadedCount int
}

// PeriodScenario represents one realistic mix of the active scale's 4 quick marks over remaining graded works.
type PeriodScenario struct {
	Marks    [4]int  `json:"marks"`  // Ascending QuickMarks[0..3]
	Counts   [4]int  `json:"counts"` // Count of each mark
	FinalAvg float64 `json:"final_avg"`
}

// ScenarioReport summarizes reachability and minimal grade combinations for a threshold tier.
type ScenarioReport struct {
	Tier             int              `json:"tier"`
	TargetGrade      int              `json:"target_grade"`
	Threshold        float64          `json:"threshold"`
	RemainingLessons int              `json:"remaining_lessons"`
	GradeWeight      float64          `json:"grade_weight"`
	AlreadyReached   bool             `json:"already_reached"`
	Reachable        bool             `json:"reachable"`
	MaxPossibleAvg   float64          `json:"max_possible_avg"`
	Scenarios        []PeriodScenario `json:"scenarios"`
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
	Reasons      []string `json:"reasons"`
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

// SubjectStat aggregates weighted grades (in exact hundredths), 30-day drift, anomalies, and period targets.
type SubjectStat struct {
	Subject        string              `json:"subject"`
	Count          int                 `json:"count"`
	WeightedSum    int                 `json:"weighted_sum_100"` // sum(value * weight_100)
	TotalWeight    int                 `json:"total_weight_100"` // sum(weight_100)
	Average        float64             `json:"average"`
	AvgWeight      float64             `json:"avg_weight"`
	HeavyWeightPct int                 `json:"heavy_weight_pct"`
	PeriodGrade    int                 `json:"period_grade"`
	Tier           int                 `json:"tier"` // 0..3 semantic tier
	PersonalGoal   int                 `json:"personal_goal,omitempty"`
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

// PeriodCell holds the aggregated weighted average and rounded mark for one subject in one period.
type PeriodCell struct {
	Count       int     `json:"count"`
	WeightedSum int     `json:"weighted_sum_100"`
	TotalWeight int     `json:"total_weight_100"`
	Average     float64 `json:"average"`
	PeriodGrade int     `json:"period_grade"`
	Tier        int     `json:"tier"`
	HasData     bool    `json:"has_data"`
	Frozen      bool    `json:"frozen,omitempty"`
}

// AnnualSubjectRow summarizes all active periods (2, 3, or 4) and the computed annual result for a subject.
type AnnualSubjectRow struct {
	Subject      string        `json:"subject"`
	PeriodCount  int           `json:"period_count"`
	Periods      [4]PeriodCell `json:"periods"`
	FilledCount  int           `json:"filled_count"`
	AnnualAvg    float64       `json:"annual_avg"`
	AnnualGrade  int           `json:"annual_grade"`
	AnnualTier   int           `json:"annual_tier"`
	YearWeighted float64       `json:"year_weighted"`
	PersonalGoal int           `json:"personal_goal,omitempty"`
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
	Date    string `json:"date"`
	Minutes int    `json:"minutes"`
	Level   int    `json:"level"`
	Future  bool   `json:"future"`
}

// StudyHeatmap holds a Mon–Sun weekly matrix of study activity for the last N weeks.
type StudyHeatmap struct {
	Weeks        int              `json:"weeks"`
	WeekStarts   []time.Time      `json:"week_starts"`
	Columns      [][7]HeatmapCell `json:"columns"`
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
	LiveLesson    LiveLessonInfo
	SmartQueue    []ActionItem
	UrgentHWs     []Homework
	UpcomingExams []Exam
	ActiveHW      int
	DoneHW        int
	OverdueHW     int
	OverallSum    int
	OverallWeight int
	OverallAvg    float64
	OverallTier   int
	TotalGrades   int
	ActiveRemarks int
	TotalRemarks  int
	DraftGrades   int
	Buckets       []GradeBucket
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
	AcademicYear  string             `json:"academic_year"`
	Period        string             `json:"period"`
	GradingScale  string             `json:"grading_scale"`
	PeriodMode    string             `json:"period_mode"`
	IncludeDrafts bool               `json:"include_drafts"`
	OverallAvg    float64            `json:"overall_average"`
	Stats         []SubjectStat      `json:"subject_stats"`
	Categories    []CategoryStat     `json:"category_stats,omitempty"`
	Annual        []AnnualSubjectRow `json:"annual_matrix,omitempty"`
	Attendance    AttendanceSummary  `json:"attendance_summary"`
	Study         StudySummary       `json:"study_summary"`
	Diary         Diary              `json:"diary"`
}

// LiveLessonStatus evaluates whether a class is currently running, on break, or starting within 60 minutes.
func (d *Diary) LiveLessonStatus(now time.Time) LiveLessonInfo {
	if now.IsZero() {
		now = time.Now()
	}
	localNow := now.In(time.Local)
	dayIdx := int(localNow.Weekday()) - 1
	if dayIdx < 0 || dayIdx >= WeekdayCount {
		return LiveLessonInfo{State: LiveLessonNone}
	}

	parity := CurrentWeekParity(localNow)
	lessons := d.LessonsForDayWeek(dayIdx, parity)
	if len(lessons) == 0 {
		return LiveLessonInfo{State: LiveLessonNone}
	}

	type slot struct {
		lesson Lesson
		start  int
		end    int
		endStr string
	}
	slots := make([]slot, 0, len(lessons))
	for _, l := range lessons {
		st, okS := parseClockMinutes(l.StartTime)
		endStr := d.LessonEndTime(l.StartTime)
		en, okE := parseClockMinutes(endStr)
		if !okS || !okE || en <= st {
			continue
		}
		slots = append(slots, slot{lesson: l, start: st, end: en, endStr: endStr})
	}
	if len(slots) == 0 {
		return LiveLessonInfo{State: LiveLessonNone}
	}

	nowMin := localNow.Hour()*60 + localNow.Minute()

	// Check if currently inside a lesson.
	for i, s := range slots {
		if nowMin >= s.start && nowMin < s.end {
			cur := s.lesson
			info := LiveLessonInfo{
				State:          LiveLessonInClass,
				CurrentLesson:  &cur,
				CurrentEndTime: s.endStr,
				MinutesLeft:    s.end - nowMin,
			}
			for j := i + 1; j < len(slots); j++ {
				if slots[j].start >= s.end {
					nxt := slots[j].lesson
					info.NextLesson = &nxt
					info.NextEndTime = slots[j].endStr
					break
				}
			}
			return info
		}
	}

	// Before the first lesson (show upcoming banner if <= 60 min away).
	if nowMin < slots[0].start {
		diff := slots[0].start - nowMin
		if diff <= 60 {
			nxt := slots[0].lesson
			return LiveLessonInfo{
				State:       LiveLessonUpcoming,
				NextLesson:  &nxt,
				NextEndTime: slots[0].endStr,
				MinutesLeft: diff,
			}
		}
		return LiveLessonInfo{State: LiveLessonNone}
	}

	// Between two lessons -> break.
	for i := 0; i < len(slots)-1; i++ {
		if nowMin >= slots[i].end && nowMin < slots[i+1].start {
			nxt := slots[i+1].lesson
			return LiveLessonInfo{
				State:       LiveLessonBreak,
				NextLesson:  &nxt,
				NextEndTime: slots[i+1].endStr,
				MinutesLeft: slots[i+1].start - nowMin,
			}
		}
	}

	return LiveLessonInfo{State: LiveLessonNone}
}

// YearSummaries computes per-academic-year stats across all stored years.
func (d *Diary) YearSummaries(includeDrafts bool) []YearSummary {
	years := d.AcademicYears()
	active := d.ActiveYear()
	out := make([]YearSummary, 0, len(years))

	for _, y := range years {
		var wSum, wTotal, gCnt, rCnt, aCnt, snapCnt int
		for _, g := range d.Grades {
			if g.AcademicYear != y || (g.Draft && !includeDrafts) {
				continue
			}
			w100 := WeightHundredths(g.Weight)
			wSum += g.Value * w100
			wTotal += w100
			gCnt++
		}
		for _, r := range d.Remarks {
			if r.AcademicYear == y {
				rCnt++
			}
		}
		for _, a := range d.Attendance {
			if a.AcademicYear == y {
				aCnt++
			}
		}
		for _, s := range d.PeriodSnapshots {
			if s.AcademicYear == y {
				snapCnt++
			}
		}
		avg := 0.0
		tier := 0
		if wTotal > 0 {
			avg = float64(wSum) / float64(wTotal)
			tier = ScaleTierFromWeighted(wSum, wTotal, d.Settings)
		}
		out = append(out, YearSummary{
			Year:            y,
			Active:          y == active,
			GradeCount:      gCnt,
			RemarkCount:     rCnt,
			AttendanceCount: aCnt,
			FrozenPeriods:   snapCnt,
			OverallAvg:      avg,
			OverallTier:     tier,
		})
	}
	return out
}

// CategoryStats breaks down active-year numeric grades by category.
func (d *Diary) CategoryStats(period int, subject string, includeDrafts bool) []CategoryStat {
	type acc struct {
		count  int
		wSum   int
		wTotal int
	}
	year := d.ActiveYear()
	filterSubj := strings.TrimSpace(subject)
	grouped := make(map[string]*acc)
	grandWeight := 0

	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period > 0 && g.Period != period {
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

// AttendanceAnalytics summarizes active-year absences and tardiness across subjects for period (0 = all).
func (d *Diary) AttendanceAnalytics(period int) AttendanceSummary {
	year := d.ActiveYear()
	summary := AttendanceSummary{}
	bySubj := make(map[string]*SubjectAttendanceStat)

	for _, a := range d.Attendance {
		if a.AcademicYear != year {
			continue
		}
		if period > 0 && a.Period != period {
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
// active-year remarks, active-year attendance, study minutes, and overload markers.
func (d *Diary) MonthCalendar(year int, month time.Month, now time.Time) MonthCalendarData {
	if now.IsZero() {
		now = time.Now()
	}
	activeYear := d.ActiveYear()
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
		if r.AcademicYear != activeYear {
			continue
		}
		key := r.Date.In(time.Local).Format("2006-01-02")
		remarksByDate[key] = append(remarksByDate[key], r)
	}
	attByDate := make(map[string][]Attendance)
	for _, a := range d.Attendance {
		if a.AcademicYear != activeYear {
			continue
		}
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

// FreezePeriod captures an immutable end-of-period snapshot from official (non-draft)
// numeric grades in the active academic year. Returns false if the period has no official grades.
func (d *Diary) FreezePeriod(period int, now time.Time) (PeriodSnapshot, bool) {
	maxP := d.Settings.PeriodCount()
	if period < 1 || period > maxP {
		return PeriodSnapshot{}, false
	}
	if now.IsZero() {
		now = time.Now()
	}

	stats := d.SubjectStats(period, "", false, now)
	if len(stats) == 0 {
		return PeriodSnapshot{}, false
	}

	subjects := make([]PeriodSnapshotSubject, 0, len(stats))
	for _, st := range stats {
		subjects = append(subjects, PeriodSnapshotSubject{
			Subject:     st.Subject,
			Count:       st.Count,
			WeightedSum: st.WeightedSum,
			TotalWeight: st.TotalWeight,
			Average:     st.Average,
			PeriodGrade: st.PeriodGrade,
		})
	}
	slices.SortFunc(subjects, func(a, b PeriodSnapshotSubject) int {
		return cmp.Compare(a.Subject, b.Subject)
	})

	year := d.ActiveYear()
	snap := PeriodSnapshot{
		AcademicYear: year,
		Period:       period,
		FrozenAt:     now,
		OverallAvg:   d.OverallAverage(period, false),
		Subjects:     subjects,
	}

	replaced := false
	for i := range d.PeriodSnapshots {
		if d.PeriodSnapshots[i].AcademicYear == year && d.PeriodSnapshots[i].Period == period {
			d.PeriodSnapshots[i] = snap
			replaced = true
			break
		}
	}
	if !replaced {
		d.PeriodSnapshots = append(d.PeriodSnapshots, snap)
		slices.SortFunc(d.PeriodSnapshots, func(a, b PeriodSnapshot) int {
			if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
				return c
			}
			return cmp.Compare(a.Period, b.Period)
		})
	}
	d.UpdatedAt = now
	return snap, true
}

// SmartQueue ranks incomplete homeworks and unprepared upcoming exams using deadline urgency,
// priority, exam weight, and subject academic pressure (scale-aware).
func (d *Diary) SmartQueue(period int, includeDrafts bool, now time.Time) []ActionItem {
	spec := d.Settings.ScaleSpec()
	statsList := d.SubjectStats(period, "", includeDrafts, now)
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
		if st.Tier <= 1 {
			pts += 30
			reasons = append(reasons, "risk")
		}
		if st.PersonalGoal >= spec.MinGoal && st.PeriodGrade < st.PersonalGoal {
			pts += 25
			reasons = append(reasons, "goal")
		} else if st.Tier == 2 && len(st.Targets) > 2 && st.Targets[2].NeedCounts[0] > 0 && st.Targets[2].NeedCounts[0] <= 2 {
			pts += 15
			reasons = append(reasons, "near_top")
		}
		if st.HasDrift && st.Drift30d <= -spec.DriftThreshold {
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
		score += 20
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

// PeriodGrade computes the discrete final period mark using exact integer arithmetic.
// Works identically whether weightedSum and totalWeight are raw or both scaled by 100.
func PeriodGrade(weightedSum, totalWeight int, cfg Settings) int {
	if totalWeight <= 0 {
		return 0
	}
	spec := cfg.ScaleSpec()
	switch spec.ID {
	case Scale5:
		switch ScaleTierFromWeighted(weightedSum, totalWeight, cfg) {
		case 3:
			return 5
		case 2:
			return 4
		case 1:
			return 3
		default:
			return 2
		}
	case ScaleGPA4:
		switch ScaleTierFromWeighted(weightedSum, totalWeight, cfg) {
		case 3:
			return 4
		case 2:
			return 3
		case 1:
			return 2
		default:
			if weightedSum*100 >= 50*totalWeight {
				return 1
			}
			return 0
		}
	default:
		// Exact integer half-up rounding: floor((2*sum + weight) / (2*weight))
		rounded := (2*weightedSum + totalWeight) / (2 * totalWeight)
		return max(spec.Min, min(spec.Max, rounded))
	}
}

// GradesNeededFor computes the minimum count of incomingGrade (with incomingWeight100 in hundredths)
// required to reach at least threshold100 (in hundredths).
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

// SolvePeriodScenarios computes realistic minimal combinations of the active scale's 4 quick marks
// over remainingLessons (each with weight gradeWeight) that reach threshold tier (1..3).
func SolvePeriodScenarios(weightedSum100, totalWeight100, tier int, cfg Settings, remainingLessons int, gradeWeight float64) ScenarioReport {
	remainingLessons = max(1, min(20, remainingLessons))
	spec := cfg.ScaleSpec()
	marks := spec.QuickMarks
	thr100 := cfg.ThresholdHundredths(tier)
	w := NormalizeWeight(gradeWeight)
	w100 := WeightHundredths(w)

	newTotalW := totalWeight100 + remainingLessons*w100
	maxSum := weightedSum100 + remainingLessons*marks[3]*w100
	maxPossibleAvg := 0.0
	if newTotalW > 0 {
		maxPossibleAvg = float64(maxSum) / float64(newTotalW)
	}

	targetGrade := spec.TargetMarks[max(0, min(2, tier-1))]
	report := ScenarioReport{
		Tier:             tier,
		TargetGrade:      targetGrade,
		Threshold:        float64(thr100) / 100.0,
		RemainingLessons: remainingLessons,
		GradeWeight:      w,
		AlreadyReached:   totalWeight100 > 0 && weightedSum100*100 >= thr100*totalWeight100,
		MaxPossibleAvg:   maxPossibleAvg,
	}

	if maxSum*100 < thr100*newTotalW {
		report.Reachable = false
		return report
	}
	report.Reachable = true

	deficit := thr100*newTotalW - weightedSum100*100
	minS := 0
	if deficit > 0 {
		step := w100 * 100
		minS = (deficit + step - 1) / step
	}

	bestS := -1
	candidates := make([]PeriodScenario, 0)
	for c0 := 0; c0 <= remainingLessons; c0++ {
		for c1 := 0; c1 <= remainingLessons-c0; c1++ {
			for c2 := 0; c2 <= remainingLessons-c0-c1; c2++ {
				c3 := remainingLessons - c0 - c1 - c2
				s := c0*marks[0] + c1*marks[1] + c2*marks[2] + c3*marks[3]
				if s < minS {
					continue
				}
				if bestS == -1 || s < bestS {
					bestS = s
					candidates = candidates[:0]
				}
				if s != bestS {
					continue
				}
				finalSum := weightedSum100 + s*w100
				candidates = append(candidates, PeriodScenario{
					Marks:    marks,
					Counts:   [4]int{c0, c1, c2, c3},
					FinalAvg: float64(finalSum) / float64(newTotalW),
				})
			}
		}
	}

	slices.SortFunc(candidates, func(a, b PeriodScenario) int {
		if c := cmp.Compare(a.Counts[0], b.Counts[0]); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Counts[1], b.Counts[1]); c != 0 {
			return c
		}
		return cmp.Compare(a.Counts[3], b.Counts[3])
	})

	if len(candidates) > 4 {
		candidates = candidates[:4]
	}
	report.Scenarios = candidates
	return report
}

func buildTargets(wSum100, wTotal100 int, cfg Settings) []TargetRequirement {
	spec := cfg.ScaleSpec()
	needMarks := [3]int{spec.QuickMarks[3], spec.QuickMarks[2], spec.QuickMarks[1]}
	targets := make([]TargetRequirement, 0, 3)
	for tier := 1; tier <= 3; tier++ {
		thr100 := cfg.ThresholdHundredths(tier)
		targets = append(targets, TargetRequirement{
			Tier:        tier,
			TargetGrade: spec.TargetMarks[tier-1],
			Threshold:   float64(thr100) / 100.0,
			Reached:     wTotal100 > 0 && wSum100*100 >= thr100*wTotal100,
			NeedMarks:   needMarks,
			NeedCounts: [3]int{
				GradesNeededFor(wSum100, wTotal100, thr100, needMarks[0], 100),
				GradesNeededFor(wSum100, wTotal100, thr100, needMarks[1], 100),
				GradesNeededFor(wSum100, wTotal100, thr100, needMarks[2], 100),
			},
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
		if res.Count == 1 || sg.Value < res.Min {
			res.Min = sg.Value
		}
		if res.Count == 1 || sg.Value > res.Max {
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
	res.PeriodGrade = PeriodGrade(res.WeightedSum, res.TotalWeight, cfg)
	res.Tier = ScaleTierFromWeighted(res.WeightedSum, res.TotalWeight, cfg)
	res.Targets = buildTargets(res.WeightedSum, res.TotalWeight, cfg)
	return res
}

// OverallWeightedTotals returns exact weighted sum and total weight (in hundredths) for the active year & period.
func (d *Diary) OverallWeightedTotals(period int, includeDrafts bool) (sum100, weight100 int) {
	year := d.ActiveYear()
	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		w100 := WeightHundredths(g.Weight)
		sum100 += g.Value * w100
		weight100 += w100
	}
	return sum100, weight100
}

// OverallAverage computes the active-year weighted arithmetic mean for the selected period (0 = all).
func (d *Diary) OverallAverage(period int, includeDrafts bool) float64 {
	sum100, weight100 := d.OverallWeightedTotals(period, includeDrafts)
	if weight100 == 0 {
		return 0
	}
	return float64(sum100) / float64(weight100)
}

// GradeBuckets returns scale-aware distribution buckets (highest tier/mark first) for the active year & period.
func (d *Diary) GradeBuckets(period int, includeDrafts bool) []GradeBucket {
	year := d.ActiveYear()
	spec := d.Settings.ScaleSpec()

	switch spec.ID {
	case Scale5:
		var counts [6]int
		for _, g := range d.Grades {
			if g.AcademicYear != year || (g.Draft && !includeDrafts) {
				continue
			}
			if period > 0 && g.Period != period {
				continue
			}
			if g.Value >= 1 && g.Value <= 5 {
				counts[g.Value]++
			}
		}
		minVal := 2
		if counts[1] > 0 {
			minVal = 1
		}
		buckets := make([]GradeBucket, 0, 5)
		for v := 5; v >= minVal; v-- {
			buckets = append(buckets, GradeBucket{
				Label: FormatGradeValue(v, Scale5),
				Tier:  ScaleTierForValue(v, d.Settings),
				Count: counts[v],
			})
		}
		return buckets

	case ScaleGPA4:
		var counts [5]int
		for _, g := range d.Grades {
			if g.AcademicYear != year || (g.Draft && !includeDrafts) {
				continue
			}
			if period > 0 && g.Period != period {
				continue
			}
			if g.Value >= 0 && g.Value <= 4 {
				counts[g.Value]++
			}
		}
		buckets := make([]GradeBucket, 0, 5)
		for v := 4; v >= 0; v-- {
			if v == 0 && counts[0] == 0 {
				continue
			}
			buckets = append(buckets, GradeBucket{
				Label: FormatGradeValue(v, ScaleGPA4),
				Tier:  ScaleTierForValue(v, d.Settings),
				Count: counts[v],
			})
		}
		return buckets

	default:
		var tiers [4]int
		for _, g := range d.Grades {
			if g.AcademicYear != year || (g.Draft && !includeDrafts) {
				continue
			}
			if period > 0 && g.Period != period {
				continue
			}
			tiers[ScaleTierForValue(g.Value, d.Settings)]++
		}
		t := d.Settings.Thresholds
		fmtBound := func(v float64) string {
			if spec.ID == Scale100 {
				return fmt.Sprintf("%.0f%%", v)
			}
			return fmt.Sprintf("%.1f", v)
		}
		return []GradeBucket{
			{Label: ">=" + fmtBound(t[2]), Tier: 3, Count: tiers[3]},
			{Label: ">=" + fmtBound(t[1]), Tier: 2, Count: tiers[2]},
			{Label: ">=" + fmtBound(t[0]), Tier: 1, Count: tiers[1]},
			{Label: "<" + fmtBound(t[0]), Tier: 0, Count: tiers[0]},
		}
	}
}

// SubjectStats builds per-subject statistics for the active academic year, including 30-day drift and anomalies.
func (d *Diary) SubjectStats(period int, query string, includeDrafts bool, now time.Time) []SubjectStat {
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
	year := d.ActiveYear()
	spec := d.Settings.ScaleSpec()
	q := strings.ToLower(strings.TrimSpace(query))
	grouped := make(map[string]*acc)
	cutoff30 := now.AddDate(0, 0, -30)

	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period > 0 && g.Period != period {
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
				if diffFromRest <= spec.AnomalyDiff || impact <= spec.AnomalyImpact {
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
			PeriodGrade:    PeriodGrade(a.wSum, a.wTotal, d.Settings),
			Tier:           ScaleTierFromWeighted(a.wSum, a.wTotal, d.Settings),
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

// AnnualMatrix builds a multi-period (Q1–Q4, T1–T3, or S1–S2) and annual matrix for the active academic year.
// Frozen periods use their archived PeriodSnapshot so retroactive edits never alter closed periods.
func (d *Diary) AnnualMatrix(query string, includeDrafts bool) []AnnualSubjectRow {
	type pAcc struct {
		count  int
		wSum   int
		wTotal int
	}
	type subjAcc struct {
		p      [4]pAcc
		frozen [4]bool
		pGrade [4]int
		pAvg   [4]float64
	}

	year := d.ActiveYear()
	pCount := d.Settings.PeriodCount()
	q := strings.ToLower(strings.TrimSpace(query))
	grouped := make(map[string]*subjAcc)

	var frozenPeriod [4]bool
	for period := 1; period <= pCount; period++ {
		snap, ok := d.GetPeriodSnapshot(period)
		if !ok {
			continue
		}
		pi := period - 1
		frozenPeriod[pi] = true
		for _, sub := range snap.Subjects {
			if q != "" && !strings.Contains(strings.ToLower(sub.Subject), q) {
				continue
			}
			acc, exists := grouped[sub.Subject]
			if !exists {
				acc = &subjAcc{}
				grouped[sub.Subject] = acc
			}
			acc.p[pi] = pAcc{
				count:  sub.Count,
				wSum:   sub.WeightedSum,
				wTotal: sub.TotalWeight,
			}
			acc.frozen[pi] = true
			acc.pGrade[pi] = sub.PeriodGrade
			acc.pAvg[pi] = sub.Average
		}
	}

	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		pi := g.Period - 1
		if pi < 0 || pi >= pCount || frozenPeriod[pi] {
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
		acc.p[pi].count++
		acc.p[pi].wSum += g.Value * w100
		acc.p[pi].wTotal += w100
	}

	rows := make([]AnnualSubjectRow, 0, len(grouped))
	for subj, acc := range grouped {
		row := AnnualSubjectRow{Subject: subj, PeriodCount: pCount}
		if note, ok := d.GetSubjectNote(subj); ok {
			row.PersonalGoal = note.TargetGrade
		}

		pGradeSum := 0
		ySum, yTotal := 0, 0
		for i := range pCount {
			pa := acc.p[i]
			if pa.wTotal <= 0 && !acc.frozen[i] {
				continue
			}
			var pGrade int
			var pAvg float64
			var tier int
			if acc.frozen[i] {
				pGrade = acc.pGrade[i]
				pAvg = acc.pAvg[i]
				if pa.wTotal > 0 {
					tier = ScaleTierFromWeighted(pa.wSum, pa.wTotal, d.Settings)
				} else {
					tier = ScaleTierForValue(pGrade, d.Settings)
				}
			} else {
				pGrade = PeriodGrade(pa.wSum, pa.wTotal, d.Settings)
				pAvg = float64(pa.wSum) / float64(pa.wTotal)
				tier = ScaleTierFromWeighted(pa.wSum, pa.wTotal, d.Settings)
			}
			row.Periods[i] = PeriodCell{
				Count:       pa.count,
				WeightedSum: pa.wSum,
				TotalWeight: pa.wTotal,
				Average:     pAvg,
				PeriodGrade: pGrade,
				Tier:        tier,
				HasData:     true,
				Frozen:      acc.frozen[i],
			}
			pGradeSum += pGrade
			row.FilledCount++
			ySum += pa.wSum
			yTotal += pa.wTotal
		}
		if yTotal > 0 {
			row.YearWeighted = float64(ySum) / float64(yTotal)
		}
		if row.FilledCount > 0 {
			row.AnnualAvg = float64(pGradeSum) / float64(row.FilledCount)
			row.AnnualGrade = PeriodGrade(pGradeSum, row.FilledCount, d.Settings)
			row.AnnualTier = ScaleTierFromWeighted(pGradeSum, row.FilledCount, d.Settings)
		}
		rows = append(rows, row)
	}

	slices.SortFunc(rows, func(a, b AnnualSubjectRow) int {
		return cmp.Compare(a.Subject, b.Subject)
	})
	return rows
}

// StudyHeatmapLevel maps daily study minutes to a 5-step intensity bucket (0..4).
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

// StudyHeatmap builds a GitHub-contributions-style Mon–Sun grid covering the last N weeks.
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

// WeeklyAverages groups active-year numeric grades into Monday–Sunday buckets.
func (d *Diary) WeeklyAverages(period int, subject string, maxWeeks int, includeDrafts bool) []WeeklyPoint {
	type bucket struct {
		monday time.Time
		wSum   int
		wTotal int
		count  int
	}

	year := d.ActiveYear()
	buckets := make(map[string]*bucket)
	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period > 0 && g.Period != period {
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

// StudyAnalytics computes today's and this week's focus minutes, streak, per-subject, and per-target breakdowns.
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

// Dashboard builds the overview summary for the active academic year, period, timestamp, and draft preview mode.
func (d *Diary) Dashboard(period int, now time.Time, includeDrafts bool) DashboardSummary {
	if now.IsZero() {
		now = time.Now()
	}
	year := d.ActiveYear()
	spec := d.Settings.ScaleSpec()
	dayIdx := int(now.In(time.Local).Weekday()) - 1
	if dayIdx < 0 || dayIdx >= WeekdayCount {
		dayIdx = -1
	}
	weekParity := CurrentWeekParity(now)

	wSum, wTotal := d.OverallWeightedTotals(period, includeDrafts)
	avg := 0.0
	tier := 0
	if wTotal > 0 {
		avg = float64(wSum) / float64(wTotal)
		tier = ScaleTierFromWeighted(wSum, wTotal, d.Settings)
	}

	summary := DashboardSummary{
		Now:           now,
		DayIndex:      dayIdx,
		WeekParity:    weekParity,
		LiveLesson:    d.LiveLessonStatus(now),
		OverallSum:    wSum,
		OverallWeight: wTotal,
		OverallAvg:    avg,
		OverallTier:   tier,
		ActiveRemarks: d.ActiveRemarkCount(period),
		TotalRemarks:  d.RemarkCount(period),
		DraftGrades:   d.DraftGradeCount(period),
		Buckets:       d.GradeBuckets(period, includeDrafts),
		SmartQueue:    d.SmartQueue(period, includeDrafts, now),
		UpcomingExams: d.FilterExams("", true, now),
		Attendance:    d.AttendanceAnalytics(period),
		Conflicts:     d.ScheduleConflicts(),
		Overloads:     d.OverloadedDays(now),
		Study:         d.StudyAnalytics(now),
	}
	if dayIdx >= 0 {
		summary.TodayLessons = d.LessonsForDayWeek(dayIdx, weekParity)
	}

	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period == 0 || g.Period == period {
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

	for _, st := range d.SubjectStats(period, "", includeDrafts, now) {
		if (st.HasDrift && st.Drift30d <= -spec.DriftThreshold) || len(st.Anomalies) > 0 {
			summary.DriftAlerts = append(summary.DriftAlerts, st)
		}
		if st.Tier <= 1 {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
			continue
		}
		if st.PersonalGoal >= spec.MinGoal && st.PeriodGrade < st.PersonalGoal {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
			continue
		}
		if st.Tier == 2 && len(st.Targets) > 2 && st.Targets[2].NeedCounts[0] > 0 && st.Targets[2].NeedCounts[0] <= 2 {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
		}
	}
	return summary
}
