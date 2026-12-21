package domain

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

const (
	LiveLessonNone     = ""
	LiveLessonInClass  = "in_class"
	LiveLessonBreak    = "break"
	LiveLessonUpcoming = "upcoming"

	// DefaultScheduleGapMinMinutes separates free windows ("окна") from regular 10–15 min breaks.
	DefaultScheduleGapMinMinutes = 25
)

// LiveLessonInfo describes real-time class/break status relative to BellSchedule and today's schedule.
type LiveLessonInfo struct {
	State               string  `json:"state"`
	CurrentLesson       *Lesson `json:"current_lesson,omitempty"`
	CurrentLessonNumber int     `json:"current_lesson_number,omitempty"`
	CurrentEndTime      string  `json:"current_end_time,omitempty"`
	NextLesson          *Lesson `json:"next_lesson,omitempty"`
	NextLessonNumber    int     `json:"next_lesson_number,omitempty"`
	NextEndTime         string  `json:"next_end_time,omitempty"`
	MinutesLeft         int     `json:"minutes_left"`
	NextStartsIn        int     `json:"next_starts_in,omitempty"`
}

// ScheduleGap represents a free window between two consecutive lessons on the same day.
type ScheduleGap struct {
	Day           int    `json:"day"`
	StartTime     string `json:"start_time"`
	EndTime       string `json:"end_time"`
	Minutes       int    `json:"minutes"`
	BeforeSubject string `json:"before_subject"`
	AfterSubject  string `json:"after_subject"`
}

// CreditGPASummary holds credit-weighted GPA and subject coverage across graded subjects.
type CreditGPASummary struct {
	Avg             float64 `json:"avg"`
	Tier            int     `json:"tier"`
	TotalCredits    float64 `json:"total_credits"`
	CoveredSubjects int     `json:"covered_subjects"`
	TotalSubjects   int     `json:"total_subjects"`
	Valid           bool    `json:"valid"`
}

// GPAImpactItem ranks how much one top mark in Subject lifts overall or credit-weighted GPA.
type GPAImpactItem struct {
	Subject       string  `json:"subject"`
	CurrentAvg    float64 `json:"current_avg"`
	NewSubjectAvg float64 `json:"new_subject_avg"`
	Credits       float64 `json:"credits,omitempty"`
	TotalWeight   float64 `json:"total_weight"`
	MetricBefore  float64 `json:"metric_before"`
	MetricAfter   float64 `json:"metric_after"`
	MetricDelta   float64 `json:"metric_delta"`
	SoloNeeded    int     `json:"solo_needed"` // 0 = already reached, -1 = unreachable within limit
}

// GPAGreedyStep records how many top marks to earn in one subject inside a multi-subject greedy plan.
type GPAGreedyStep struct {
	Subject string `json:"subject"`
	Count   int    `json:"count"`
}

// GlobalGPAPlan aggregates multi-subject GPA lift rankings and a greedy plan to reach TargetAvg.
type GlobalGPAPlan struct {
	UseCredits    bool            `json:"use_credits"`
	TopMark       int             `json:"top_mark"`
	GradeWeight   float64         `json:"grade_weight"`
	CurrentAvg    float64         `json:"current_avg"`
	CurrentTier   int             `json:"current_tier"`
	TargetAvg     float64         `json:"target_avg"`
	AlreadyMet    bool            `json:"already_met"`
	Reachable     bool            `json:"reachable"`
	ProjectedAvg  float64         `json:"projected_avg"`
	TotalMarksReq int             `json:"total_marks_req"`
	Items         []GPAImpactItem `json:"items"`
	GreedyPlan    []GPAGreedyStep `json:"greedy_plan,omitempty"`
}

// YearSummary summarizes records, config, and average for one academic year in the multi-year archive.
type YearSummary struct {
	Year            string  `json:"year"`
	GradingScale    string  `json:"grading_scale"`
	PeriodMode      string  `json:"period_mode"`
	Active          bool    `json:"active"`
	Primary         bool    `json:"primary"`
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

// TargetRequirement describes how many top-mark incoming grades (weight 1.0) are needed to reach a tier.
type TargetRequirement struct {
	Tier        int     `json:"tier"` // 1=Pass, 2=Good, 3=Excellent
	TargetGrade int     `json:"target_grade"`
	Threshold   float64 `json:"threshold"`
	Reached     bool    `json:"reached"`
	TopMark     int     `json:"top_mark"`
	NeedTop     int     `json:"need_top"` // 0 = already reached, -1 = unreachable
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
	Marks    [4]int  `json:"marks"`
	Counts   [4]int  `json:"counts"`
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

// SubjectStat aggregates weighted grades (in exact hundredths), 30-day drift, anomalies, goal progress, credits, and targets.
type SubjectStat struct {
	Subject        string              `json:"subject"`
	Count          int                 `json:"count"`
	WeightedSum    int                 `json:"weighted_sum_100"`
	TotalWeight    int                 `json:"total_weight_100"`
	Average        float64             `json:"average"`
	AvgWeight      float64             `json:"avg_weight"`
	HeavyWeightPct int                 `json:"heavy_weight_pct"`
	PeriodGrade    int                 `json:"period_grade"`
	Tier           int                 `json:"tier"`
	PersonalGoal   int                 `json:"personal_goal,omitempty"`
	Credits        float64             `json:"credits,omitempty"`
	GoalMet        bool                `json:"goal_met,omitempty"`
	GoalNeedTop    int                 `json:"goal_need_top,omitempty"` // 0 = met/unset, >0 = top marks needed, -1 = unreachable
	Min            int                 `json:"min"`
	Max            int                 `json:"max"`
	Trend          []int               `json:"trend"`
	Targets        []TargetRequirement `json:"targets"`
	HasDrift       bool                `json:"has_drift,omitempty"`
	Recent30dAvg   float64             `json:"recent_30d_avg,omitempty"`
	PriorAvg       float64             `json:"prior_avg,omitempty"`
	Drift30d       float64             `json:"drift_30d,omitempty"`
	Anomalies      []GradeAnomaly      `json:"anomalies,omitempty"`
	Frozen         bool                `json:"frozen,omitempty"`
}

// PeriodCell holds the aggregated weighted average and rounded mark for one subject in one period.
type PeriodCell struct {
	Count        int     `json:"count"`
	WeightedSum  int     `json:"weighted_sum_100"`
	TotalWeight  int     `json:"total_weight_100"`
	Average      float64 `json:"average"`
	PeriodGrade  int     `json:"period_grade"`
	Tier         int     `json:"tier"`
	GradingScale string  `json:"grading_scale,omitempty"`
	HasData      bool    `json:"has_data"`
	Frozen       bool    `json:"frozen,omitempty"`
}

// AnnualSubjectRow summarizes all active periods (2, 3, or 4) and the computed annual result for a subject.
type AnnualSubjectRow struct {
	Subject      string       `json:"subject"`
	Periods      []PeriodCell `json:"periods"`
	FilledCount  int          `json:"filled_count"`
	HasAnnual    bool         `json:"has_annual,omitempty"`
	AnnualAvg    float64      `json:"annual_avg"`
	AnnualGrade  int          `json:"annual_grade"`
	AnnualTier   int          `json:"annual_tier"`
	YearWeighted float64      `json:"year_weighted"`
	PersonalGoal int          `json:"personal_goal,omitempty"`
	Credits      float64      `json:"credits,omitempty"`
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

// StudyStat aggregates focus time spent on a single subject (empty Subject = general study).
type StudyStat struct {
	Subject  string `json:"subject"`
	Sessions int    `json:"sessions"`
	Minutes  int    `json:"minutes"`
}

// StudySummary aggregates daily/weekly/total focus time, streak, per-subject, and per-target breakdowns.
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
	IsArchiveYear bool
	PeriodFrozen  bool
	DayIndex      int // 0..5, or -1 for Sunday
	WeekParity    int
	TodayLessons  []Lesson
	LiveLesson    LiveLessonInfo
	SmartQueue    []ActionItem
	UpcomingExams []Exam
	ActiveHW      int
	OverdueHW     int
	OverallAvg    float64
	OverallTier   int
	CreditGPA     CreditGPASummary
	TotalGrades   int
	ActiveRemarks int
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
	CreditGPA     *CreditGPASummary  `json:"credit_gpa,omitempty"`
	Stats         []SubjectStat      `json:"subject_stats"`
	Categories    []CategoryStat     `json:"category_stats,omitempty"`
	Annual        []AnnualSubjectRow `json:"annual_matrix,omitempty"`
	Attendance    AttendanceSummary  `json:"attendance_summary"`
	Study         StudySummary       `json:"study_summary"`
	Diary         Diary              `json:"diary"`
}

// CreditWeightedGPA computes the credit-weighted GPA across graded subjects with Credits > 0,
// also reporting subject coverage (CoveredSubjects / TotalSubjects).
func CreditWeightedGPA(stats []SubjectStat, yc YearConfig) CreditGPASummary {
	var weightedSum, totalCredits float64
	var sum100, cred100Total int64
	covered, total := 0, 0

	for _, s := range stats {
		if s.TotalWeight <= 0 {
			continue
		}
		total++
		if s.Credits <= 0 {
			continue
		}
		covered++
		weightedSum += s.Average * s.Credits
		totalCredits += s.Credits

		c100 := int64(math.Round(s.Credits * 100))
		avg100 := int64(math.Round(s.Average * 100))
		sum100 += avg100 * c100
		cred100Total += c100
	}
	if covered == 0 || totalCredits <= 0 || cred100Total <= 0 {
		return CreditGPASummary{TotalSubjects: total}
	}

	avg := weightedSum / totalCredits
	totalCredits = math.Round(totalCredits*100) / 100
	var tier int
	switch {
	case sum100 >= int64(yc.ThresholdHundredths(3))*cred100Total:
		tier = 3
	case sum100 >= int64(yc.ThresholdHundredths(2))*cred100Total:
		tier = 2
	case sum100 >= int64(yc.ThresholdHundredths(1))*cred100Total:
		tier = 1
	default:
		tier = 0
	}
	return CreditGPASummary{
		Avg:             avg,
		Tier:            tier,
		TotalCredits:    totalCredits,
		CoveredSubjects: covered,
		TotalSubjects:   total,
		Valid:           true,
	}
}

// AnnualCreditGPA computes credit-weighted annual GPA across AnnualSubjectRows with a valid annual grade and Credits > 0.
func AnnualCreditGPA(rows []AnnualSubjectRow, yc YearConfig) CreditGPASummary {
	var weightedSum, totalCredits float64
	var sum100, cred100Total int64
	covered, total := 0, 0

	for _, r := range rows {
		if !r.HasAnnual {
			continue
		}
		total++
		if r.Credits <= 0 {
			continue
		}
		covered++
		weightedSum += r.AnnualAvg * r.Credits
		totalCredits += r.Credits

		c100 := int64(math.Round(r.Credits * 100))
		avg100 := int64(math.Round(r.AnnualAvg * 100))
		sum100 += avg100 * c100
		cred100Total += c100
	}
	if covered == 0 || totalCredits <= 0 || cred100Total <= 0 {
		return CreditGPASummary{TotalSubjects: total}
	}

	avg := weightedSum / totalCredits
	totalCredits = math.Round(totalCredits*100) / 100
	var tier int
	switch {
	case sum100 >= int64(yc.ThresholdHundredths(3))*cred100Total:
		tier = 3
	case sum100 >= int64(yc.ThresholdHundredths(2))*cred100Total:
		tier = 2
	case sum100 >= int64(yc.ThresholdHundredths(1))*cred100Total:
		tier = 1
	default:
		tier = 0
	}
	return CreditGPASummary{
		Avg:             avg,
		Tier:            tier,
		TotalCredits:    totalCredits,
		CoveredSubjects: covered,
		TotalSubjects:   total,
		Valid:           true,
	}
}

// PlanGlobalGPA ranks subjects by how much a single top mark of gradeWeight lifts either
// credit-weighted GPA (when useCredits=true and credits exist) or overall weighted GPA,
// and computes a greedy multi-subject plan to reach targetAvg.
func PlanGlobalGPA(stats []SubjectStat, yc YearConfig, gradeWeight, targetAvg float64, useCredits bool) GlobalGPAPlan {
	spec := yc.ScaleSpec()
	topMark := spec.QuickMarks[3]
	w := NormalizeWeight(gradeWeight)
	w100 := WeightHundredths(w)

	creditSummary := CreditWeightedGPA(stats, yc)
	if useCredits && !creditSummary.Valid {
		useCredits = false
	}

	type subjState struct {
		subject string
		wSum    int
		wTotal  int
		credits float64
	}
	active := make([]subjState, 0, len(stats))
	for _, s := range stats {
		if s.TotalWeight <= 0 {
			continue
		}
		if useCredits && s.Credits <= 0 {
			continue
		}
		active = append(active, subjState{
			subject: s.Subject,
			wSum:    s.WeightedSum,
			wTotal:  s.TotalWeight,
			credits: s.Credits,
		})
	}

	evalMetric := func(states []subjState) (avg float64, tier int) {
		if len(states) == 0 {
			return 0, 0
		}
		if useCredits {
			var num, den float64
			var s100, c100Tot int64
			for _, st := range states {
				sAvg := float64(st.wSum) / float64(st.wTotal)
				num += sAvg * st.credits
				den += st.credits
				c100 := int64(math.Round(st.credits * 100))
				s100 += int64(math.Round(sAvg*100)) * c100
				c100Tot += c100
			}
			if den <= 0 {
				return 0, 0
			}
			t := 0
			switch {
			case s100 >= int64(yc.ThresholdHundredths(3))*c100Tot:
				t = 3
			case s100 >= int64(yc.ThresholdHundredths(2))*c100Tot:
				t = 2
			case s100 >= int64(yc.ThresholdHundredths(1))*c100Tot:
				t = 1
			}
			return num / den, t
		}
		totSum, totW := 0, 0
		for _, st := range states {
			totSum += st.wSum
			totW += st.wTotal
		}
		if totW <= 0 {
			return 0, 0
		}
		return float64(totSum) / float64(totW), ScaleTierFromWeighted(totSum, totW, yc)
	}

	curAvg, curTier := evalMetric(active)
	if targetAvg <= 0 {
		switch {
		case curAvg+1e-9 < yc.Thresholds[0]:
			targetAvg = yc.Thresholds[0]
		case curAvg+1e-9 < yc.Thresholds[1]:
			targetAvg = yc.Thresholds[1]
		default:
			targetAvg = yc.Thresholds[2]
		}
	}
	targetAvg = math.Round(targetAvg*100) / 100

	plan := GlobalGPAPlan{
		UseCredits:   useCredits,
		TopMark:      topMark,
		GradeWeight:  w,
		CurrentAvg:   curAvg,
		CurrentTier:  curTier,
		TargetAvg:    targetAvg,
		AlreadyMet:   len(active) > 0 && curAvg+1e-9 >= targetAvg,
		ProjectedAvg: curAvg,
	}
	if len(active) == 0 {
		return plan
	}

	const maxSoloMarks = 20
	items := make([]GPAImpactItem, 0, len(active))
	for i, st := range active {
		curSubjAvg := float64(st.wSum) / float64(st.wTotal)
		newSubjAvg := float64(st.wSum+topMark*w100) / float64(st.wTotal+w100)

		trial := slices.Clone(active)
		trial[i].wSum += topMark * w100
		trial[i].wTotal += w100
		afterAvg, _ := evalMetric(trial)

		solo := 0
		if !plan.AlreadyMet {
			solo = -1
			simSolo := slices.Clone(active)
			for n := 1; n <= maxSoloMarks; n++ {
				simSolo[i].wSum += topMark * w100
				simSolo[i].wTotal += w100
				a, _ := evalMetric(simSolo)
				if a+1e-9 >= targetAvg {
					solo = n
					break
				}
			}
		}

		items = append(items, GPAImpactItem{
			Subject:       st.subject,
			CurrentAvg:    curSubjAvg,
			NewSubjectAvg: newSubjAvg,
			Credits:       st.credits,
			TotalWeight:   float64(st.wTotal) / 100.0,
			MetricBefore:  curAvg,
			MetricAfter:   afterAvg,
			MetricDelta:   afterAvg - curAvg,
			SoloNeeded:    solo,
		})
	}

	slices.SortStableFunc(items, func(a, b GPAImpactItem) int {
		if math.Abs(a.MetricDelta-b.MetricDelta) > 1e-9 {
			return cmp.Compare(b.MetricDelta, a.MetricDelta)
		}
		if c := cmp.Compare(a.CurrentAvg, b.CurrentAvg); c != 0 {
			return c
		}
		return cmp.Compare(a.Subject, b.Subject)
	})
	plan.Items = items

	if plan.AlreadyMet {
		plan.Reachable = true
		return plan
	}

	const maxGreedySteps = 15
	sim := slices.Clone(active)
	stepCounts := make(map[string]int)
	stepOrder := make([]string, 0, len(active))
	for step := 1; step <= maxGreedySteps; step++ {
		baseAvg, _ := evalMetric(sim)
		bestIdx := -1
		bestAvg := baseAvg
		for i := range sim {
			sim[i].wSum += topMark * w100
			sim[i].wTotal += w100
			cand, _ := evalMetric(sim)
			sim[i].wSum -= topMark * w100
			sim[i].wTotal -= w100
			if cand > bestAvg+1e-12 {
				bestAvg = cand
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			break
		}
		sim[bestIdx].wSum += topMark * w100
		sim[bestIdx].wTotal += w100
		subj := sim[bestIdx].subject
		if stepCounts[subj] == 0 {
			stepOrder = append(stepOrder, subj)
		}
		stepCounts[subj]++
		plan.TotalMarksReq = step
		plan.ProjectedAvg = bestAvg
		if bestAvg+1e-9 >= targetAvg {
			plan.Reachable = true
			break
		}
	}

	if plan.Reachable {
		for _, subj := range stepOrder {
			plan.GreedyPlan = append(plan.GreedyPlan, GPAGreedyStep{
				Subject: subj,
				Count:   stepCounts[subj],
			})
		}
		slices.SortStableFunc(plan.GreedyPlan, func(a, b GPAGreedyStep) int {
			if c := cmp.Compare(b.Count, a.Count); c != 0 {
				return c
			}
			return cmp.Compare(a.Subject, b.Subject)
		})
	}
	return plan
}

// ScheduleGapsForDay finds free windows (>= minMinutes) between consecutive lessons on day.
func (d *Diary) ScheduleGapsForDay(day, weekParity, minMinutes int) []ScheduleGap {
	if minMinutes <= 0 {
		minMinutes = DefaultScheduleGapMinMinutes
	}
	lessons := d.LessonsForDay(day, weekParity)
	if len(lessons) < 2 {
		return nil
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
	if len(slots) < 2 {
		return nil
	}

	var gaps []ScheduleGap
	curEnd := slots[0].end
	curEndStr := slots[0].endStr
	curSubj := slots[0].lesson.Subject
	for i := 1; i < len(slots); i++ {
		if slots[i].start > curEnd {
			diff := slots[i].start - curEnd
			if diff >= minMinutes {
				gaps = append(gaps, ScheduleGap{
					Day:           day,
					StartTime:     curEndStr,
					EndTime:       slots[i].lesson.StartTime,
					Minutes:       diff,
					BeforeSubject: curSubj,
					AfterSubject:  slots[i].lesson.Subject,
				})
			}
		}
		if slots[i].end > curEnd {
			curEnd = slots[i].end
			curEndStr = slots[i].endStr
			curSubj = slots[i].lesson.Subject
		}
	}
	return gaps
}

// EffectiveYearConfig returns the grading scale and thresholds active for (ActiveYear, period).
// When viewing a specific frozen period, the archived snapshot's scale and thresholds are returned.
func (d *Diary) EffectiveYearConfig(period int) YearConfig {
	yc := d.ActiveYearConfig()
	if period > 0 {
		if snap, ok := d.GetPeriodSnapshotForYear(yc.Year, period); ok {
			return snap.YearConfig(yc)
		}
	}
	return yc
}

// LiveLessonStatus evaluates whether a class is currently running, on break, or starting within 60 minutes,
// populating lesson numbers from BellSchedule when the start time matches a configured BellSlot.
func (d *Diary) LiveLessonStatus(now time.Time) LiveLessonInfo {
	localNow := resolveNow(now).In(time.Local)
	dayIdx := int(localNow.Weekday()) - 1
	if dayIdx < 0 || dayIdx >= WeekdayCount {
		return LiveLessonInfo{State: LiveLessonNone}
	}

	parity := CurrentWeekParity(localNow)
	lessons := d.LessonsForDay(dayIdx, parity)
	if len(lessons) == 0 {
		return LiveLessonInfo{State: LiveLessonNone}
	}

	type slot struct {
		lesson Lesson
		num    int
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
		slots = append(slots, slot{
			lesson: l,
			num:    d.LessonBellNumber(l.StartTime),
			start:  st,
			end:    en,
			endStr: endStr,
		})
	}
	if len(slots) == 0 {
		return LiveLessonInfo{State: LiveLessonNone}
	}

	nowMin := localNow.Hour()*60 + localNow.Minute()

	for i, s := range slots {
		if nowMin >= s.start && nowMin < s.end {
			cur := s.lesson
			info := LiveLessonInfo{
				State:               LiveLessonInClass,
				CurrentLesson:       &cur,
				CurrentLessonNumber: s.num,
				CurrentEndTime:      s.endStr,
				MinutesLeft:         s.end - nowMin,
			}
			for j := i + 1; j < len(slots); j++ {
				if slots[j].start >= s.end {
					nxt := slots[j].lesson
					info.NextLesson = &nxt
					info.NextLessonNumber = slots[j].num
					info.NextEndTime = slots[j].endStr
					info.NextStartsIn = slots[j].start - nowMin
					break
				}
			}
			return info
		}
	}

	if nowMin < slots[0].start {
		diff := slots[0].start - nowMin
		if diff <= 60 {
			nxt := slots[0].lesson
			return LiveLessonInfo{
				State:            LiveLessonUpcoming,
				NextLesson:       &nxt,
				NextLessonNumber: slots[0].num,
				NextEndTime:      slots[0].endStr,
				MinutesLeft:      diff,
				NextStartsIn:     diff,
			}
		}
		return LiveLessonInfo{State: LiveLessonNone}
	}

	for i := 0; i < len(slots)-1; i++ {
		if nowMin >= slots[i].end && nowMin < slots[i+1].start {
			nxt := slots[i+1].lesson
			diff := slots[i+1].start - nowMin
			return LiveLessonInfo{
				State:            LiveLessonBreak,
				NextLesson:       &nxt,
				NextLessonNumber: slots[i+1].num,
				NextEndTime:      slots[i+1].endStr,
				MinutesLeft:      diff,
				NextStartsIn:     diff,
			}
		}
	}

	return LiveLessonInfo{State: LiveLessonNone}
}

// YearSummaries computes per-academic-year stats across all stored years using each year's own YearConfig.
func (d *Diary) YearSummaries(includeDrafts bool) []YearSummary {
	active := d.ActiveYear()
	primary := d.PrimaryYear()
	out := make([]YearSummary, 0, len(d.Years))

	for _, yc := range d.Years {
		var wSum, wTotal, gCnt, rCnt, aCnt, snapCnt int
		for _, g := range d.Grades {
			if g.AcademicYear != yc.Year || (g.Draft && !includeDrafts) {
				continue
			}
			w100 := WeightHundredths(g.Weight)
			wSum += g.Value * w100
			wTotal += w100
			gCnt++
		}
		for _, r := range d.Remarks {
			if r.AcademicYear == yc.Year {
				rCnt++
			}
		}
		for _, a := range d.Attendance {
			if a.AcademicYear == yc.Year {
				aCnt++
			}
		}
		for _, s := range d.PeriodSnapshots {
			if s.AcademicYear == yc.Year {
				snapCnt++
			}
		}
		avg := 0.0
		tier := 0
		if wTotal > 0 {
			avg = float64(wSum) / float64(wTotal)
			tier = ScaleTierFromWeighted(wSum, wTotal, yc)
		}
		out = append(out, YearSummary{
			Year:            yc.Year,
			GradingScale:    yc.GradingScale,
			PeriodMode:      yc.PeriodMode,
			Active:          yc.Year == active,
			Primary:         yc.Year == primary,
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
// Returns nil when viewing a specific frozen period so retroactive live edits never leak into archive stats.
func (d *Diary) CategoryStats(period int, subject string, includeDrafts bool) []CategoryStat {
	type acc struct {
		count  int
		wSum   int
		wTotal int
	}
	year := d.ActiveYear()
	if period > 0 {
		if _, frozen := d.GetPeriodSnapshotForYear(year, period); frozen {
			return nil
		}
	}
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

// AttendanceAnalytics summarizes active-year absences and tardiness across subjects using the default warning threshold.
func (d *Diary) AttendanceAnalytics(period int) AttendanceSummary {
	return d.AttendanceAnalyticsWithThreshold(period, AttendanceUnexcusedWarnThreshold)
}

// AttendanceAnalyticsWithThreshold summarizes active-year absences and tardiness using warnThreshold.
func (d *Diary) AttendanceAnalyticsWithThreshold(period, warnThreshold int) AttendanceSummary {
	if warnThreshold <= 0 {
		warnThreshold = AttendanceUnexcusedWarnThreshold
	}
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
			if st.AbsentLessons >= warnThreshold {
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
		lessons := d.LessonsForDay(day, WeekAll)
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
	now = resolveNow(now)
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
	now = resolveNow(now)
	activeYear := d.ActiveYear()
	todayKey := now.In(time.Local).Format("2006-01-02")

	firstDay := time.Date(year, month, 1, 0, 0, 0, 0, time.Local)
	lastDay := firstDay.AddDate(0, 1, -1)
	gridStart := mondayOfWeek(firstDay)
	gridEndMon := mondayOfWeek(lastDay)

	gridStartUTC := time.Date(gridStart.Year(), gridStart.Month(), gridStart.Day(), 0, 0, 0, 0, time.UTC)
	gridEndUTC := time.Date(gridEndMon.Year(), gridEndMon.Month(), gridEndMon.Day(), 0, 0, 0, 0, time.UTC)
	totalWeeks := int(gridEndUTC.Sub(gridStartUTC).Hours()/(24*7)) + 1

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

// FreezePeriod captures an immutable end-of-period snapshot from live official grades in the active year.
func (d *Diary) FreezePeriod(period int, now time.Time) (PeriodSnapshot, bool) {
	return d.FreezePeriodForYear(d.ActiveYear(), period, now)
}

// FreezePeriodForYear captures an immutable end-of-period snapshot for the specified academic year
// from live official grades without switching Settings.ActiveYear.
func (d *Diary) FreezePeriodForYear(year string, period int, now time.Time) (PeriodSnapshot, bool) {
	now = resolveNow(now)
	year = d.EnsureAcademicYear(year, now)
	yc := d.YearConfigFor(year)
	if period < 1 || period > yc.PeriodCount() {
		return PeriodSnapshot{}, false
	}

	stats := d.liveSubjectStatsForYear(year, period, "", false, now)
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

	sum100, w100 := d.liveOverallWeightedTotalsForYear(year, period, false)
	avg := 0.0
	if w100 > 0 {
		avg = float64(sum100) / float64(w100)
	}

	snap := PeriodSnapshot{
		AcademicYear: year,
		Period:       period,
		GradingScale: yc.GradingScale,
		Thresholds:   yc.Thresholds,
		FrozenAt:     now,
		OverallAvg:   avg,
		Subjects:     subjects,
		Buckets:      d.liveGradeBucketsForYear(year, period, false, yc),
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

// SmartQueue ranks incomplete homeworks and unprepared upcoming exams.
func (d *Diary) SmartQueue(period int, includeDrafts bool, now time.Time) []ActionItem {
	stats := d.SubjectStats(period, "", includeDrafts, now)
	return d.smartQueueWithStats(stats, d.EffectiveYearConfig(period), now)
}

func (d *Diary) smartQueueWithStats(statsList []SubjectStat, yc YearConfig, now time.Time) []ActionItem {
	now = resolveNow(now)
	spec := yc.ScaleSpec()

	statsBySubj := make(map[string]SubjectStat, len(statsList))
	for _, st := range statsList {
		statsBySubj[st.Subject] = st
	}
	focusByTarget := d.StudyMinutesByTarget()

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
		if st.PersonalGoal >= spec.MinGoal && !st.GoalMet {
			pts += 25
			reasons = append(reasons, "goal")
		} else if st.Tier == 2 && len(st.Targets) > 2 && st.Targets[2].NeedTop > 0 && st.Targets[2].NeedTop <= 2 {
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
			FocusMinutes: focusByTarget[StudyTargetKey{Kind: TargetKindHW, ID: h.ID}],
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
			FocusMinutes: focusByTarget[StudyTargetKey{Kind: TargetKindExam, ID: ex.ID}],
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

// PeriodGrade computes the discrete final period mark using exact 64-bit integer arithmetic.
func PeriodGrade(weightedSum, totalWeight int, yc YearConfig) int {
	if totalWeight <= 0 {
		return 0
	}
	spec := yc.ScaleSpec()
	switch spec.ID {
	case Scale5:
		switch ScaleTierFromWeighted(weightedSum, totalWeight, yc) {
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
		switch ScaleTierFromWeighted(weightedSum, totalWeight, yc) {
		case 3:
			return 4
		case 2:
			return 3
		case 1:
			return 2
		default:
			if int64(weightedSum)*100 >= 50*int64(totalWeight) {
				return 1
			}
			return 0
		}
	default:
		rounded := int((2*int64(weightedSum) + int64(totalWeight)) / (2 * int64(totalWeight)))
		return max(spec.Min, min(spec.Max, rounded))
	}
}

// GradesNeededFor computes the minimum count of incomingGrade (weight in hundredths)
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
	deficit := int64(threshold100)*int64(totalWeight100) - int64(weightedSum100)*100
	if deficit <= 0 {
		return 0
	}
	step := int64(incomingWeight100) * (int64(incomingGrade)*100 - int64(threshold100))
	if step <= 0 {
		return -1
	}
	return int((deficit + step - 1) / step)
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
	surplus := int64(weightedSum100)*100 - int64(threshold100)*int64(totalWeight100)
	if surplus < 0 {
		return 0
	}
	loss := int64(badWeight100) * (int64(threshold100) - int64(badGrade)*100)
	if loss <= 0 {
		return -1
	}
	return int(surplus / loss)
}

// SolvePeriodScenarios computes realistic minimal combinations of the scale's 4 quick marks
// over remainingLessons (each with weight gradeWeight) that reach threshold tier (1..3).
func SolvePeriodScenarios(weightedSum100, totalWeight100, tier int, yc YearConfig, remainingLessons int, gradeWeight float64) ScenarioReport {
	remainingLessons = max(1, min(20, remainingLessons))
	spec := yc.ScaleSpec()
	marks := spec.QuickMarks
	thr100 := int64(yc.ThresholdHundredths(tier))
	w := NormalizeWeight(gradeWeight)
	w100 := int64(WeightHundredths(w))

	newTotalW := int64(totalWeight100) + int64(remainingLessons)*w100
	maxSum := int64(weightedSum100) + int64(remainingLessons)*int64(marks[3])*w100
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
		AlreadyReached:   totalWeight100 > 0 && int64(weightedSum100)*100 >= thr100*int64(totalWeight100),
		MaxPossibleAvg:   maxPossibleAvg,
	}

	if maxSum*100 < thr100*newTotalW {
		report.Reachable = false
		return report
	}
	report.Reachable = true

	deficit := thr100*newTotalW - int64(weightedSum100)*100
	minS := int64(0)
	if deficit > 0 {
		step := w100 * 100
		minS = (deficit + step - 1) / step
	}

	bestS := int64(-1)
	candidates := make([]PeriodScenario, 0)
	for c0 := 0; c0 <= remainingLessons; c0++ {
		for c1 := 0; c1 <= remainingLessons-c0; c1++ {
			for c2 := 0; c2 <= remainingLessons-c0-c1; c2++ {
				c3 := remainingLessons - c0 - c1 - c2
				s := int64(c0*marks[0] + c1*marks[1] + c2*marks[2] + c3*marks[3])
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
				finalSum := int64(weightedSum100) + s*w100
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

func buildTargets(wSum100, wTotal100 int, yc YearConfig) []TargetRequirement {
	spec := yc.ScaleSpec()
	topMark := spec.QuickMarks[3]
	targets := make([]TargetRequirement, 0, 3)
	for tier := 1; tier <= 3; tier++ {
		thr100 := yc.ThresholdHundredths(tier)
		targets = append(targets, TargetRequirement{
			Tier:        tier,
			TargetGrade: spec.TargetMarks[tier-1],
			Threshold:   float64(thr100) / 100.0,
			Reached:     wTotal100 > 0 && int64(wSum100)*100 >= int64(thr100)*int64(wTotal100),
			TopMark:     topMark,
			NeedTop:     GradesNeededFor(wSum100, wTotal100, thr100, topMark, 100),
		})
	}
	return targets
}

func evaluateGoal(wSum100, wTotal100, periodGrade, personalGoal int, yc YearConfig) (met bool, needTop int) {
	spec := yc.ScaleSpec()
	if personalGoal < spec.MinGoal || personalGoal > spec.Max {
		return false, 0
	}
	if periodGrade >= personalGoal {
		return true, 0
	}
	thr100 := yc.GoalThresholdHundredths(personalGoal)
	return false, GradesNeededFor(wSum100, wTotal100, thr100, spec.QuickMarks[3], 100)
}

// SimulateSubject applies hypothetical grades on top of an existing subject statistic without mutating base.
func SimulateSubject(base SubjectStat, extra []SimulatedGrade, yc YearConfig) SubjectStat {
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
	res.PeriodGrade = PeriodGrade(res.WeightedSum, res.TotalWeight, yc)
	res.Tier = ScaleTierFromWeighted(res.WeightedSum, res.TotalWeight, yc)
	res.GoalMet, res.GoalNeedTop = evaluateGoal(res.WeightedSum, res.TotalWeight, res.PeriodGrade, res.PersonalGoal, yc)
	res.Targets = buildTargets(res.WeightedSum, res.TotalWeight, yc)
	return res
}

func (d *Diary) liveOverallWeightedTotalsForYear(year string, period int, includeDrafts bool) (sum100, weight100 int) {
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

func (d *Diary) overallWeightedTotalsForYear(year string, period int, includeDrafts bool) (sum100, weight100 int) {
	if period > 0 {
		if snap, ok := d.GetPeriodSnapshotForYear(year, period); ok {
			for _, sub := range snap.Subjects {
				sum100 += sub.WeightedSum
				weight100 += sub.TotalWeight
			}
			return sum100, weight100
		}
	}
	return d.liveOverallWeightedTotalsForYear(year, period, includeDrafts)
}

// OverallWeightedTotals returns exact weighted sum and total weight (in hundredths) for the active year & period.
// When a specific period is frozen, totals are read from its archived snapshot.
func (d *Diary) OverallWeightedTotals(period int, includeDrafts bool) (sum100, weight100 int) {
	return d.overallWeightedTotalsForYear(d.ActiveYear(), period, includeDrafts)
}

// OverallAverage computes the active-year weighted arithmetic mean for the selected period (0 = all).
func (d *Diary) OverallAverage(period int, includeDrafts bool) float64 {
	sum100, weight100 := d.OverallWeightedTotals(period, includeDrafts)
	if weight100 == 0 {
		return 0
	}
	return float64(sum100) / float64(weight100)
}

// LiveOverallAverage computes the live (non-snapshot) average for a specific period (used by snapshot archive status).
func (d *Diary) LiveOverallAverage(period int, includeDrafts bool) float64 {
	sum100, weight100 := d.liveOverallWeightedTotalsForYear(d.ActiveYear(), period, includeDrafts)
	if weight100 == 0 {
		return 0
	}
	return float64(sum100) / float64(weight100)
}

func (d *Diary) liveGradeBucketsForYear(year string, period int, includeDrafts bool, yc YearConfig) []GradeBucket {
	spec := yc.ScaleSpec()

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
			clamped := max(1, min(5, g.Value))
			counts[clamped]++
		}
		minVal := 2
		if counts[1] > 0 {
			minVal = 1
		}
		buckets := make([]GradeBucket, 0, 5)
		for v := 5; v >= minVal; v-- {
			buckets = append(buckets, GradeBucket{
				Label: FormatGradeValue(v, Scale5),
				Tier:  ScaleTierForValue(v, yc),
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
			clamped := max(0, min(4, g.Value))
			counts[clamped]++
		}
		buckets := make([]GradeBucket, 0, 5)
		for v := 4; v >= 0; v-- {
			if v == 0 && counts[0] == 0 {
				continue
			}
			buckets = append(buckets, GradeBucket{
				Label: FormatGradeValue(v, ScaleGPA4),
				Tier:  ScaleTierForValue(v, yc),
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
			tiers[ScaleTierForValue(g.Value, yc)]++
		}
		return tierBucketsFromCounts(tiers, yc)
	}
}

func tierBucketsFromCounts(tiers [4]int, yc YearConfig) []GradeBucket {
	spec := yc.ScaleSpec()
	t := yc.Thresholds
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

func fallbackSnapshotBuckets(snap PeriodSnapshot, snapYC YearConfig) []GradeBucket {
	spec := snapYC.ScaleSpec()
	switch spec.ID {
	case Scale5:
		var counts [6]int
		for _, sub := range snap.Subjects {
			clamped := max(1, min(5, sub.PeriodGrade))
			counts[clamped] += max(0, sub.Count)
		}
		minVal := 2
		if counts[1] > 0 {
			minVal = 1
		}
		buckets := make([]GradeBucket, 0, 5)
		for v := 5; v >= minVal; v-- {
			buckets = append(buckets, GradeBucket{
				Label: FormatGradeValue(v, Scale5),
				Tier:  ScaleTierForValue(v, snapYC),
				Count: counts[v],
			})
		}
		return buckets
	case ScaleGPA4:
		var counts [5]int
		for _, sub := range snap.Subjects {
			clamped := max(0, min(4, sub.PeriodGrade))
			counts[clamped] += max(0, sub.Count)
		}
		buckets := make([]GradeBucket, 0, 5)
		for v := 4; v >= 0; v-- {
			if v == 0 && counts[0] == 0 {
				continue
			}
			buckets = append(buckets, GradeBucket{
				Label: FormatGradeValue(v, ScaleGPA4),
				Tier:  ScaleTierForValue(v, snapYC),
				Count: counts[v],
			})
		}
		return buckets
	default:
		var tiers [4]int
		for _, sub := range snap.Subjects {
			tier := ScaleTierForValue(sub.PeriodGrade, snapYC)
			if sub.TotalWeight > 0 {
				tier = ScaleTierFromWeighted(sub.WeightedSum, sub.TotalWeight, snapYC)
			}
			tiers[tier] += max(0, sub.Count)
		}
		return tierBucketsFromCounts(tiers, snapYC)
	}
}

// GradeBuckets returns scale-aware distribution buckets (highest tier/mark first) for the active year & period.
// When viewing a frozen period, archived snapshot buckets are returned so retroactive edits never skew the distribution.
func (d *Diary) GradeBuckets(period int, includeDrafts bool) []GradeBucket {
	year := d.ActiveYear()
	yc := d.EffectiveYearConfig(period)
	if period > 0 {
		if snap, ok := d.GetPeriodSnapshotForYear(year, period); ok {
			if len(snap.Buckets) > 0 {
				return slices.Clone(snap.Buckets)
			}
			return fallbackSnapshotBuckets(snap, yc)
		}
	}
	return d.liveGradeBucketsForYear(year, period, includeDrafts, yc)
}

// SubjectStats builds per-subject statistics for the active academic year.
func (d *Diary) SubjectStats(period int, query string, includeDrafts bool, now time.Time) []SubjectStat {
	return d.subjectStatsForYear(d.ActiveYear(), period, query, includeDrafts, now)
}

// LiveSubjectStats builds per-subject statistics directly from live grades, bypassing any frozen snapshot.
func (d *Diary) LiveSubjectStats(period int, query string, includeDrafts bool, now time.Time) []SubjectStat {
	return d.liveSubjectStatsForYear(d.ActiveYear(), period, query, includeDrafts, now)
}

func (d *Diary) subjectStatsForYear(year string, period int, query string, includeDrafts bool, now time.Time) []SubjectStat {
	if period > 0 {
		if snap, ok := d.GetPeriodSnapshotForYear(year, period); ok {
			return d.snapshotSubjectStats(snap, query)
		}
	}
	return d.liveSubjectStatsForYear(year, period, query, includeDrafts, now)
}

func (d *Diary) snapshotSubjectStats(snap PeriodSnapshot, query string) []SubjectStat {
	baseYC := d.YearConfigFor(snap.AcademicYear)
	snapYC := snap.YearConfig(baseYC)
	spec := snapYC.ScaleSpec()
	q := strings.ToLower(strings.TrimSpace(query))

	notesBySubj := make(map[string]SubjectNote)
	for _, n := range d.Notes {
		if n.AcademicYear == snap.AcademicYear {
			notesBySubj[n.Subject] = n
		}
	}

	stats := make([]SubjectStat, 0, len(snap.Subjects))
	for _, sub := range snap.Subjects {
		if q != "" && !strings.Contains(strings.ToLower(sub.Subject), q) {
			continue
		}
		avg := sub.Average
		if sub.TotalWeight > 0 {
			avg = float64(sub.WeightedSum) / float64(sub.TotalWeight)
		}
		avgW := 0.0
		if sub.Count > 0 {
			avgW = (float64(sub.TotalWeight) / 100.0) / float64(sub.Count)
		}
		tier := ScaleTierForValue(sub.PeriodGrade, snapYC)
		if sub.TotalWeight > 0 {
			tier = ScaleTierFromWeighted(sub.WeightedSum, sub.TotalWeight, snapYC)
		}

		personalGoal := 0
		credits := 0.0
		if note, ok := notesBySubj[sub.Subject]; ok {
			if note.TargetGrade >= spec.MinGoal && note.TargetGrade <= spec.Max {
				personalGoal = note.TargetGrade
			}
			credits = NormalizeCredits(note.Credits)
		}
		goalMet, goalNeedTop := evaluateGoal(sub.WeightedSum, sub.TotalWeight, sub.PeriodGrade, personalGoal, snapYC)

		stats = append(stats, SubjectStat{
			Subject:      sub.Subject,
			Count:        sub.Count,
			WeightedSum:  sub.WeightedSum,
			TotalWeight:  sub.TotalWeight,
			Average:      avg,
			AvgWeight:    avgW,
			PeriodGrade:  sub.PeriodGrade,
			Tier:         tier,
			PersonalGoal: personalGoal,
			Credits:      credits,
			GoalMet:      goalMet,
			GoalNeedTop:  goalNeedTop,
			Targets:      buildTargets(sub.WeightedSum, sub.TotalWeight, snapYC),
			Frozen:       true,
		})
	}
	slices.SortFunc(stats, func(a, b SubjectStat) int {
		return cmp.Compare(a.Subject, b.Subject)
	})
	return stats
}

func (d *Diary) liveSubjectStatsForYear(year string, period int, query string, includeDrafts bool, now time.Time) []SubjectStat {
	now = resolveNow(now)

	type item struct {
		grade Grade
		w100  int
	}
	type acc struct {
		wSum, wTotal, heavyW, count, min, max int
		items                                 []item
	}
	yc := d.YearConfigFor(year)
	spec := yc.ScaleSpec()
	q := strings.ToLower(strings.TrimSpace(query))
	grouped := make(map[string]*acc)
	cutoff30 := now.AddDate(0, 0, -30)

	notesBySubj := make(map[string]SubjectNote)
	for _, n := range d.Notes {
		if n.AcademicYear == year {
			notesBySubj[n.Subject] = n
		}
	}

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
		credits := 0.0
		if note, ok := notesBySubj[subj]; ok {
			if note.TargetGrade >= spec.MinGoal && note.TargetGrade <= spec.Max {
				personalGoal = note.TargetGrade
			}
			credits = NormalizeCredits(note.Credits)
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

		pGrade := PeriodGrade(a.wSum, a.wTotal, yc)
		goalMet, goalNeedTop := evaluateGoal(a.wSum, a.wTotal, pGrade, personalGoal, yc)

		stats = append(stats, SubjectStat{
			Subject:        subj,
			Count:          a.count,
			WeightedSum:    a.wSum,
			TotalWeight:    a.wTotal,
			Average:        avg,
			AvgWeight:      (float64(a.wTotal) / 100.0) / float64(a.count),
			HeavyWeightPct: heavyPct,
			PeriodGrade:    pGrade,
			Tier:           ScaleTierFromWeighted(a.wSum, a.wTotal, yc),
			PersonalGoal:   personalGoal,
			Credits:        credits,
			GoalMet:        goalMet,
			GoalNeedTop:    goalNeedTop,
			Min:            a.min,
			Max:            a.max,
			Trend:          trend,
			Targets:        buildTargets(a.wSum, a.wTotal, yc),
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

// AnnualMatrix builds a dynamic-period (2, 3, or 4 columns) and annual matrix for the active academic year.
// Annual average and grade respect YearConfig.PeriodWeights (all 1.0 by default).
func (d *Diary) AnnualMatrix(query string, includeDrafts bool) []AnnualSubjectRow {
	type pAcc struct {
		count  int
		wSum   int
		wTotal int
		frozen bool
		pGrade int
		pAvg   float64
		yc     YearConfig
	}
	type subjAcc struct {
		periods    []pAcc
		extraSum   int
		extraTotal int
	}

	year := d.ActiveYear()
	yc := d.YearConfigFor(year)
	spec := yc.ScaleSpec()
	pCount := yc.PeriodCount()
	q := strings.ToLower(strings.TrimSpace(query))
	grouped := make(map[string]*subjAcc)
	getAcc := func(subj string) *subjAcc {
		s, ok := grouped[subj]
		if !ok {
			s = &subjAcc{periods: make([]pAcc, pCount)}
			grouped[subj] = s
		}
		return s
	}

	frozenPeriod := make([]bool, pCount)
	for period := 1; period <= pCount; period++ {
		snap, ok := d.GetPeriodSnapshotForYear(year, period)
		if !ok {
			continue
		}
		pi := period - 1
		frozenPeriod[pi] = true
		snapYC := snap.YearConfig(yc)
		for _, sub := range snap.Subjects {
			if q != "" && !strings.Contains(strings.ToLower(sub.Subject), q) {
				continue
			}
			acc := getAcc(sub.Subject)
			acc.periods[pi] = pAcc{
				count:  sub.Count,
				wSum:   sub.WeightedSum,
				wTotal: sub.TotalWeight,
				frozen: true,
				pGrade: sub.PeriodGrade,
				pAvg:   sub.Average,
				yc:     snapYC,
			}
		}
	}

	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(g.Subject), q) {
			continue
		}
		pi := g.Period - 1
		w100 := WeightHundredths(g.Weight)
		if pi >= 0 && pi < pCount {
			if frozenPeriod[pi] {
				continue
			}
			acc := getAcc(g.Subject)
			acc.periods[pi].count++
			acc.periods[pi].wSum += g.Value * w100
			acc.periods[pi].wTotal += w100
			acc.periods[pi].yc = yc
		} else if pi >= pCount {
			acc := getAcc(g.Subject)
			acc.extraSum += g.Value * w100
			acc.extraTotal += w100
		}
	}

	notesBySubj := make(map[string]SubjectNote)
	for _, n := range d.Notes {
		if n.AcademicYear == year {
			notesBySubj[n.Subject] = n
		}
	}

	rows := make([]AnnualSubjectRow, 0, len(grouped))
	for subj, acc := range grouped {
		row := AnnualSubjectRow{
			Subject: subj,
			Periods: make([]PeriodCell, pCount),
		}
		if note, ok := notesBySubj[subj]; ok {
			if note.TargetGrade >= spec.MinGoal && note.TargetGrade <= spec.Max {
				row.PersonalGoal = note.TargetGrade
			}
			row.Credits = NormalizeCredits(note.Credits)
		}

		pWeightedSum, pWeightTotal := 0, 0
		ySum, yTotal := acc.extraSum, acc.extraTotal
		for i := range pCount {
			pa := acc.periods[i]
			if pa.wTotal <= 0 && !pa.frozen {
				continue
			}
			cellYC := pa.yc
			if cellYC.GradingScale == "" {
				cellYC = yc
			}
			var pGrade int
			var pAvg float64
			var tier int
			if pa.frozen {
				pGrade = pa.pGrade
				pAvg = pa.pAvg
				if pa.wTotal > 0 {
					tier = ScaleTierFromWeighted(pa.wSum, pa.wTotal, cellYC)
				} else {
					tier = ScaleTierForValue(pGrade, cellYC)
				}
			} else {
				pGrade = PeriodGrade(pa.wSum, pa.wTotal, cellYC)
				pAvg = float64(pa.wSum) / float64(pa.wTotal)
				tier = ScaleTierFromWeighted(pa.wSum, pa.wTotal, cellYC)
			}
			row.Periods[i] = PeriodCell{
				Count:        pa.count,
				WeightedSum:  pa.wSum,
				TotalWeight:  pa.wTotal,
				Average:      pAvg,
				PeriodGrade:  pGrade,
				Tier:         tier,
				GradingScale: cellYC.GradingScale,
				HasData:      true,
				Frozen:       pa.frozen,
			}
			row.FilledCount++
			if cellYC.GradingScale == yc.GradingScale {
				pw100 := WeightHundredths(yc.PeriodWeight(i + 1))
				pWeightedSum += pGrade * pw100
				pWeightTotal += pw100
				ySum += pa.wSum
				yTotal += pa.wTotal
			}
		}

		if yTotal > 0 {
			row.YearWeighted = float64(ySum) / float64(yTotal)
		}
		if pWeightTotal > 0 {
			row.HasAnnual = true
			row.AnnualAvg = float64(pWeightedSum) / float64(pWeightTotal)
			row.AnnualGrade = PeriodGrade(pWeightedSum, pWeightTotal, yc)
			row.AnnualTier = ScaleTierFromWeighted(pWeightedSum, pWeightTotal, yc)
		} else if yTotal > 0 {
			row.HasAnnual = true
			row.AnnualAvg = row.YearWeighted
			row.AnnualGrade = PeriodGrade(ySum, yTotal, yc)
			row.AnnualTier = ScaleTierFromWeighted(ySum, yTotal, yc)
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

	localNow := resolveNow(now).In(time.Local)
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
// Returns nil when viewing a frozen period so retroactively edited live grades do not conflict with the snapshot.
func (d *Diary) WeeklyAverages(period int, subject string, maxWeeks int, includeDrafts bool) []WeeklyPoint {
	type bucket struct {
		monday time.Time
		wSum   int
		wTotal int
		count  int
	}

	year := d.ActiveYear()
	if period > 0 {
		if _, frozen := d.GetPeriodSnapshotForYear(year, period); frozen {
			return nil
		}
	}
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
	localNow := resolveNow(now).In(time.Local)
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

		subj := strings.TrimSpace(s.Subject)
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

// Dashboard builds the overview summary in a single SubjectStats pass.
func (d *Diary) Dashboard(period int, now time.Time, includeDrafts bool) DashboardSummary {
	return d.DashboardWithWarnThreshold(period, now, includeDrafts, AttendanceUnexcusedWarnThreshold)
}

// DashboardWithWarnThreshold builds the overview summary using a custom attendance warning threshold.
func (d *Diary) DashboardWithWarnThreshold(period int, now time.Time, includeDrafts bool, attWarnThreshold int) DashboardSummary {
	now = resolveNow(now)
	year := d.ActiveYear()
	yc := d.EffectiveYearConfig(period)
	spec := yc.ScaleSpec()
	isPrimary := d.IsPrimaryYear()

	_, periodFrozen := d.GetPeriodSnapshotForYear(year, period)
	if period <= 0 {
		periodFrozen = false
	}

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
		tier = ScaleTierFromWeighted(wSum, wTotal, yc)
	}

	stats := d.SubjectStats(period, "", includeDrafts, now)
	creditGPA := CreditWeightedGPA(stats, yc)

	summary := DashboardSummary{
		Now:           now,
		IsArchiveYear: !isPrimary,
		PeriodFrozen:  periodFrozen,
		DayIndex:      dayIdx,
		WeekParity:    weekParity,
		OverallAvg:    avg,
		OverallTier:   tier,
		CreditGPA:     creditGPA,
		ActiveRemarks: d.ActiveRemarkCount(period),
		Buckets:       d.GradeBuckets(period, includeDrafts),
		Attendance:    d.AttendanceAnalyticsWithThreshold(period, attWarnThreshold),
		Study:         d.StudyAnalytics(now),
	}

	if isPrimary {
		summary.LiveLesson = d.LiveLessonStatus(now)
		summary.SmartQueue = d.smartQueueWithStats(stats, yc, now)
		summary.UpcomingExams = d.FilterExams("", true, now)
		summary.Conflicts = d.ScheduleConflicts()
		summary.Overloads = d.OverloadedDays(now)
		if dayIdx >= 0 {
			summary.TodayLessons = d.LessonsForDay(dayIdx, weekParity)
		}
		for _, h := range d.FilterHomeworks("", false) {
			if h.Done {
				continue
			}
			summary.ActiveHW++
			days, ok := DaysUntilDue(h.DueDate, now)
			if ok && days < 0 {
				summary.OverdueHW++
			}
		}
	}

	if periodFrozen {
		for _, st := range stats {
			summary.TotalGrades += st.Count
		}
	} else {
		for _, g := range d.Grades {
			if g.AcademicYear != year || (g.Draft && !includeDrafts) {
				continue
			}
			if period == 0 || g.Period == period {
				summary.TotalGrades++
			}
		}
	}

	for _, st := range stats {
		if (st.HasDrift && st.Drift30d <= -spec.DriftThreshold) || len(st.Anomalies) > 0 {
			summary.DriftAlerts = append(summary.DriftAlerts, st)
		}
		if st.Tier <= 1 {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
			continue
		}
		if st.PersonalGoal >= spec.MinGoal && !st.GoalMet {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
			continue
		}
		if st.Tier == 2 && len(st.Targets) > 2 && st.Targets[2].NeedTop > 0 && st.Targets[2].NeedTop <= 2 {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
		}
	}
	return summary
}
