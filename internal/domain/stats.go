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

// LiveLessonInfo describes real-time class/break status relative to BellSchedule, Holidays, and ScheduleOverrides.
type LiveLessonInfo struct {
	State               string  `json:"state"`
	OnHoliday           bool    `json:"on_holiday,omitempty"`
	HolidayName         string  `json:"holiday_name,omitempty"`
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
	TopMark100    int             `json:"top_mark_100"`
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
	Operational     bool    `json:"operational"`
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

// SimulatedGrade represents a hypothetical weighted grade (in Value100 hundredths) used in What-If.
type SimulatedGrade struct {
	Value100 int     `json:"value_100"`
	Weight   float64 `json:"weight"`
}

// TargetRequirement describes how many top-mark incoming grades (weight 1.0) are needed to reach a tier.
type TargetRequirement struct {
	Tier           int     `json:"tier"` // 1=Pass, 2=Good, 3=Excellent
	TargetGrade100 int     `json:"target_grade_100"`
	Threshold      float64 `json:"threshold"`
	Reached        bool    `json:"reached"`
	TopMark100     int     `json:"top_mark_100"`
	NeedTop        int     `json:"need_top"` // 0 = already reached, -1 = unreachable
}

// GradeAnomaly flags an outlier grade that pulls a subject's weighted average sharply downward.
type GradeAnomaly struct {
	GradeID     int     `json:"grade_id"`
	Value100    int     `json:"value_100"`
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
	WeightedSum    int64   `json:"weighted_sum_10000"`
	TotalWeight    int64   `json:"total_weight_100"`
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

// CalendarDay holds all active-year events occurring on a single calendar date.
type CalendarDay struct {
	Date         string
	Day          int
	InMonth      bool
	IsToday      bool
	HolidayName  string
	Exams        []Exam
	Homeworks    []Homework
	Remarks      []Remark
	Attendance   []Attendance
	Overrides    []ScheduleOverride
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

// ScenarioMarkCount pairs a scale mark (in Value100) with its count in a solved scenario.
type ScenarioMarkCount struct {
	Mark100 int `json:"mark_100"`
	Count   int `json:"count"`
}

// PeriodScenario represents one realistic combination of marks across the remaining graded works.
type PeriodScenario struct {
	Items    []ScenarioMarkCount `json:"items"`
	FinalAvg float64             `json:"final_avg"`
}

// ScenarioReport summarizes reachability, minimum required average, and concrete combinations for a tier.
type ScenarioReport struct {
	Tier             int              `json:"tier"`
	TargetGrade100   int              `json:"target_grade_100"`
	Threshold        float64          `json:"threshold"`
	RemainingLessons int              `json:"remaining_lessons"`
	GradeWeight      float64          `json:"grade_weight"`
	AlreadyReached   bool             `json:"already_reached"`
	Reachable        bool             `json:"reachable"`
	MinRequiredAvg   float64          `json:"min_required_avg"`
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
	EstMinutes   int      `json:"est_minutes,omitempty"`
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

// SubjectStat aggregates weighted grades (exact 64-bit hundredths), syllabus rubric weights,
// dropped lowest grades, 30-day drift, anomalies, goal progress, credits, and targets.
type SubjectStat struct {
	SubjectID       int                 `json:"subject_id,omitempty"`
	Subject         string              `json:"subject"`
	Count           int                 `json:"count"`
	DroppedCount    int                 `json:"dropped_count,omitempty"`
	SyllabusMode    string              `json:"syllabus_mode,omitempty"`
	WeightedSum     int64               `json:"weighted_sum_10000"`
	TotalWeight     int64               `json:"total_weight_100"`
	Average         float64             `json:"average"`
	AvgWeight       float64             `json:"avg_weight"`
	HeavyWeightPct  int                 `json:"heavy_weight_pct"`
	PeriodGrade100  int                 `json:"period_grade_100"`
	Tier            int                 `json:"tier"`
	PersonalGoal100 int                 `json:"personal_goal_100,omitempty"`
	Credits         float64             `json:"credits,omitempty"`
	GoalMet         bool                `json:"goal_met,omitempty"`
	GoalNeedTop     int                 `json:"goal_need_top,omitempty"` // 0 = met/unset, >0 = top marks needed, -1 = unreachable
	Min100          int                 `json:"min_100"`
	Max100          int                 `json:"max_100"`
	Trend100        []int               `json:"trend_100"`
	Targets         []TargetRequirement `json:"targets"`
	HasDrift        bool                `json:"has_drift,omitempty"`
	Recent30dAvg    float64             `json:"recent_30d_avg,omitempty"`
	PriorAvg        float64             `json:"prior_avg,omitempty"`
	Drift30d        float64             `json:"drift_30d,omitempty"`
	Anomalies       []GradeAnomaly      `json:"anomalies,omitempty"`
	Frozen          bool                `json:"frozen,omitempty"`
}

// PeriodCell holds the aggregated weighted average and final mark for one subject in one period.
type PeriodCell struct {
	Count          int     `json:"count"`
	WeightedSum    int64   `json:"weighted_sum_10000"`
	TotalWeight    int64   `json:"total_weight_100"`
	Average        float64 `json:"average"`
	PeriodGrade100 int     `json:"period_grade_100"`
	Tier           int     `json:"tier"`
	GradingScale   string  `json:"grading_scale,omitempty"`
	HasData        bool    `json:"has_data"`
	Frozen         bool    `json:"frozen,omitempty"`
}

// AnnualSubjectRow summarizes all active periods (2, 3, or 4) and clearly separated annual averages (Bug #15 fix):
// - AnnualAvg / AnnualGrade100: average of period finals weighted by YearConfig.PeriodWeights.
// - YearWeighted: weighted average of individual grades across the year (scaled by PeriodWeights when customized).
type AnnualSubjectRow struct {
	Subject         string       `json:"subject"`
	Periods         []PeriodCell `json:"periods"`
	FilledCount     int          `json:"filled_count"`
	HasAnnual       bool         `json:"has_annual,omitempty"`
	AnnualAvg       float64      `json:"annual_avg"`
	AnnualGrade100  int          `json:"annual_grade_100"`
	AnnualTier      int          `json:"annual_tier"`
	YearWeighted    float64      `json:"year_weighted"`
	PersonalGoal100 int          `json:"personal_goal_100,omitempty"`
	Credits         float64      `json:"credits,omitempty"`
}

// WeeklyPoint holds weekly and cumulative weighted averages for a single calendar week.
type WeeklyPoint struct {
	WeekKey       string  `json:"week_key"` // YYYY-MM-DD (Monday)
	Label         string  `json:"label"`    // DD.MM
	WeekAvg       float64 `json:"week_avg"`
	CumulativeAvg float64 `json:"cumulative_avg"`
	WeekSum       int64   `json:"week_sum_10000"`
	WeekWeight    int64   `json:"week_weight_100"`
	CumSum        int64   `json:"cum_sum_10000"`
	CumWeight     int64   `json:"cum_weight_100"`
	GradeCount    int     `json:"grade_count"`
}

// StudyStat aggregates focus time spent on a single subject (empty Subject = general study).
type StudyStat struct {
	Subject  string `json:"subject"`
	Sessions int    `json:"sessions"`
	Minutes  int    `json:"minutes"`
}

// StudySummary aggregates daily/weekly/total focus time, holiday/rest-protected streak, per-subject, and per-target breakdowns.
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

// DashboardSummary aggregates data rendered on the daily overview tab, CLI summary, and Web UI.
type DashboardSummary struct {
	Now           time.Time
	IsArchiveYear bool
	PeriodFrozen  bool
	DayIndex      int // 0..5, or -1 for Sunday
	WeekParity    int
	TodayLessons  []EffectiveLesson
	LiveLesson    LiveLessonInfo
	SmartQueue    []ActionItem
	UpcomingExams []Exam
	ActiveHW      int
	OverdueHW     int
	DueReviews    int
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
	Workload      WorkloadReport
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

// ── Core Exact Grading Math (Value100, Weight100, Syllabus & Drop-Lowest) ────

// PeriodGrade computes the final period mark (in Value100) using exact 64-bit integer arithmetic,
// keeping discrete marks strictly consistent with YearConfig.Thresholds on all 5 scales (Bug #9 fix).
func PeriodGrade(weightedSum, totalWeight int64, yc YearConfig) int {
	if totalWeight <= 0 {
		return 0
	}
	spec := yc.ScaleSpec()
	switch spec.ID {
	case Scale5:
		switch ScaleTierFromWeighted(weightedSum, totalWeight, yc) {
		case 3:
			return 500
		case 2:
			return 400
		case 1:
			return 300
		default:
			return 200
		}
	case ScaleGPA4:
		switch ScaleTierFromWeighted(weightedSum, totalWeight, yc) {
		case 3:
			return 400
		case 2:
			return 300
		case 1:
			return 200
		default:
			if weightedSum >= 50*totalWeight {
				return 100
			}
			return 0
		}
	default:
		// Half-up rounding to nearest integer grade (in hundredths).
		roundedInt := (2*weightedSum + 100*totalWeight) / (200 * totalWeight)
		rounded := int(roundedInt * 100)
		rounded = max(spec.Min100, min(spec.Max100, rounded))

		// Keep final grade consistent with custom tier thresholds (e.g. 89.6% stays 89% below 90.00 threshold).
		for tier := 3; tier >= 1; tier-- {
			thr100 := int64(yc.ThresholdHundredths(tier))
			thrCeil := ((thr100 + 99) / 100) * 100
			if weightedSum < thr100*totalWeight && int64(rounded) >= thrCeil {
				rounded = max(spec.Min100, int(thrCeil)-100)
			}
		}
		return rounded
	}
}

// GradesNeededFor computes the minimum count of incomingGrade100 (weight in hundredths)
// required to reach at least threshold100 (in hundredths).
func GradesNeededFor(weightedSum, totalWeight int64, threshold100, incomingGrade100, incomingWeight100 int) int {
	if incomingWeight100 <= 0 {
		incomingWeight100 = 100
	}
	if totalWeight <= 0 {
		if incomingGrade100 >= threshold100 {
			return 1
		}
		return -1
	}
	deficit := int64(threshold100)*totalWeight - weightedSum
	if deficit <= 0 {
		return 0
	}
	step := int64(incomingWeight100) * int64(incomingGrade100-threshold100)
	if step <= 0 {
		return -1
	}
	return int((deficit + step - 1) / step)
}

// SafetyMarginFor computes how many lower marks (badGrade100 with badWeight100 in hundredths)
// can be received while remaining at or above threshold100.
func SafetyMarginFor(weightedSum, totalWeight int64, threshold100, badGrade100, badWeight100 int) int {
	if totalWeight <= 0 {
		return 0
	}
	if badWeight100 <= 0 {
		badWeight100 = 100
	}
	surplus := weightedSum - int64(threshold100)*totalWeight
	if surplus < 0 {
		return 0
	}
	loss := int64(badWeight100) * int64(threshold100-badGrade100)
	if loss <= 0 {
		return -1
	}
	return int(surplus / loss)
}

// SolvePeriodScenarios computes reachability, exact minimum average needed, and realistic grade
// combinations across the full active grading scale over remainingLessons (Bug #10 fix).
func SolvePeriodScenarios(weightedSum, totalWeight int64, tier int, yc YearConfig, remainingLessons int, gradeWeight float64) ScenarioReport {
	remainingLessons = max(1, min(20, remainingLessons))
	spec := yc.ScaleSpec()
	thr100 := int64(yc.ThresholdHundredths(tier))
	w := NormalizeWeight(gradeWeight)
	w100 := int64(WeightHundredths(w))

	newTotalW := totalWeight + int64(remainingLessons)*w100
	maxSum := weightedSum + int64(remainingLessons)*int64(spec.Max100)*w100
	maxPossibleAvg := 0.0
	if newTotalW > 0 {
		maxPossibleAvg = float64(maxSum) / (float64(newTotalW) * 100.0)
	}

	targetGrade100 := spec.TargetMarks100[max(0, min(2, tier-1))]
	report := ScenarioReport{
		Tier:             tier,
		TargetGrade100:   targetGrade100,
		Threshold:        float64(thr100) / 100.0,
		RemainingLessons: remainingLessons,
		GradeWeight:      w,
		AlreadyReached:   totalWeight > 0 && weightedSum >= thr100*totalWeight,
		MaxPossibleAvg:   maxPossibleAvg,
	}

	if maxSum < thr100*newTotalW {
		report.Reachable = false
		return report
	}
	report.Reachable = true

	// Exact minimum sum of Value100 marks required across remainingLessons works.
	deficit := thr100*newTotalW - weightedSum
	minSum100 := int64(remainingLessons) * int64(spec.Min100)
	if deficit > 0 {
		needed := (deficit + w100 - 1) / w100
		if needed > minSum100 {
			minSum100 = needed
		}
	}
	report.MinRequiredAvg = float64(minSum100) / (float64(remainingLessons) * 100.0)

	stepUnit := 100 // 1 full integer grade step (in Value100)
	minIntSum := (minSum100 + int64(stepUnit) - 1) / int64(stepUnit)
	minUnit := int64(spec.Min)
	maxUnit := int64(spec.Max)
	if minIntSum < int64(remainingLessons)*minUnit {
		minIntSum = int64(remainingLessons) * minUnit
	}
	if minIntSum > int64(remainingLessons)*maxUnit {
		minIntSum = int64(remainingLessons) * maxUnit
	}

	seenKey := make(map[string]struct{})
	addCombo := func(items []ScenarioMarkCount) {
		var clean []ScenarioMarkCount
		var sumUnits int64
		totalCnt := 0
		for _, it := range items {
			if it.Count <= 0 {
				continue
			}
			clean = append(clean, it)
			sumUnits += int64(it.Mark100) * int64(it.Count)
			totalCnt += it.Count
		}
		if totalCnt != remainingLessons {
			return
		}
		finalSum := weightedSum + sumUnits*w100
		if finalSum < thr100*newTotalW {
			return
		}
		slices.SortFunc(clean, func(a, b ScenarioMarkCount) int {
			return cmp.Compare(b.Mark100, a.Mark100)
		})
		var keyB strings.Builder
		for _, it := range clean {
			fmt.Fprintf(&keyB, "%d:%d;", it.Mark100, it.Count)
		}
		key := keyB.String()
		if _, dup := seenKey[key]; dup {
			return
		}
		seenKey[key] = struct{}{}
		report.Scenarios = append(report.Scenarios, PeriodScenario{
			Items:    clean,
			FinalAvg: float64(finalSum) / (float64(newTotalW) * 100.0),
		})
	}

	// 1. Most balanced (uniform) integer combination across the full scale.
	baseUnit := minIntSum / int64(remainingLessons)
	rem := int(minIntSum % int64(remainingLessons))
	if rem == 0 {
		addCombo([]ScenarioMarkCount{{Mark100: int(baseUnit) * 100, Count: remainingLessons}})
	} else {
		addCombo([]ScenarioMarkCount{
			{Mark100: int(baseUnit+1) * 100, Count: rem},
			{Mark100: int(baseUnit) * 100, Count: remainingLessons - rem},
		})
	}

	// 2. For compact discrete scales (5-point / GPA4), enumerate full integer scale (including 1 on Scale5).
	if spec.ID == Scale5 || spec.ID == ScaleGPA4 {
		marks := make([]int, 0, spec.Max-spec.Min+1)
		for v := spec.Min; v <= spec.Max; v++ {
			marks = append(marks, v)
		}
		// Find exact-sum minimal combos favoring fewer extreme low marks.
		var dfs func(idx, left int, curSum int64, counts []int)
		var bestCombos [][]int
		counts := make([]int, len(marks))
		dfs = func(idx, left int, curSum int64, counts []int) {
			if len(bestCombos) >= 16 {
				return
			}
			if idx == len(marks)-1 {
				counts[idx] = left
				if curSum+int64(left*marks[idx]) == minIntSum {
					bestCombos = append(bestCombos, slices.Clone(counts))
				}
				counts[idx] = 0
				return
			}
			maxHere := left
			for c := 0; c <= maxHere; c++ {
				remLeft := left - c
				nextSum := curSum + int64(c*marks[idx])
				minRest := nextSum + int64(remLeft*marks[idx+1])
				maxRest := nextSum + int64(remLeft*marks[len(marks)-1])
				if minIntSum < minRest || minIntSum > maxRest {
					continue
				}
				counts[idx] = c
				dfs(idx+1, remLeft, nextSum, counts)
			}
			counts[idx] = 0
		}
		dfs(0, remainingLessons, 0, counts)
		for _, cArr := range bestCombos {
			items := make([]ScenarioMarkCount, 0, len(marks))
			for i, cnt := range cArr {
				if cnt > 0 {
					items = append(items, ScenarioMarkCount{Mark100: marks[i] * 100, Count: cnt})
				}
			}
			addCombo(items)
		}
	} else {
		// 3. For 10/12/100 scales, also add a "high marks + safety floor" mix when remainingLessons >= 2.
		if remainingLessons >= 2 {
			for highCnt := 1; highCnt < remainingLessons; highCnt++ {
				restCnt := remainingLessons - highCnt
				restSum := minIntSum - int64(highCnt)*maxUnit
				if restSum < int64(restCnt)*minUnit {
					continue
				}
				loUnit := restSum / int64(restCnt)
				loRem := int(restSum % int64(restCnt))
				if loUnit > maxUnit || (loRem > 0 && loUnit+1 > maxUnit) {
					continue
				}
				items := []ScenarioMarkCount{{Mark100: int(maxUnit) * 100, Count: highCnt}}
				if loRem > 0 {
					if int(loUnit+1) == int(maxUnit) {
						items[0].Count += loRem
					} else {
						items = append(items, ScenarioMarkCount{Mark100: int(loUnit+1) * 100, Count: loRem})
					}
					if restCnt-loRem > 0 {
						items = append(items, ScenarioMarkCount{Mark100: int(loUnit) * 100, Count: restCnt - loRem})
					}
				} else if int(loUnit) == int(maxUnit) {
					items[0].Count += restCnt
				} else {
					items = append(items, ScenarioMarkCount{Mark100: int(loUnit) * 100, Count: restCnt})
				}
				addCombo(items)
			}
		}
	}

	if len(report.Scenarios) > 4 {
		report.Scenarios = report.Scenarios[:4]
	}
	return report
}

func buildTargets(wSum, wTotal int64, yc YearConfig) []TargetRequirement {
	spec := yc.ScaleSpec()
	topMark100 := spec.QuickMarks100[3]
	targets := make([]TargetRequirement, 0, 3)
	for tier := 1; tier <= 3; tier++ {
		thr100 := yc.ThresholdHundredths(tier)
		targets = append(targets, TargetRequirement{
			Tier:           tier,
			TargetGrade100: spec.TargetMarks100[tier-1],
			Threshold:      float64(thr100) / 100.0,
			Reached:        wTotal > 0 && wSum >= int64(thr100)*wTotal,
			TopMark100:     topMark100,
			NeedTop:        GradesNeededFor(wSum, wTotal, thr100, topMark100, 100),
		})
	}
	return targets
}

func evaluateGoal(wSum, wTotal int64, periodGrade100, personalGoal100 int, yc YearConfig) (met bool, needTop int) {
	spec := yc.ScaleSpec()
	if personalGoal100 < spec.MinGoal100 || personalGoal100 > spec.Max100 {
		return false, 0
	}
	if periodGrade100 >= personalGoal100 {
		return true, 0
	}
	thr100 := yc.GoalThresholdHundredths(personalGoal100)
	return false, GradesNeededFor(wSum, wTotal, thr100, spec.QuickMarks100[3], 100)
}

// SimulateSubject applies hypothetical grades on top of an existing subject statistic without mutating base.
func SimulateSubject(base SubjectStat, extra []SimulatedGrade, yc YearConfig) SubjectStat {
	res := base
	res.Trend100 = slices.Clone(base.Trend100)
	for _, sg := range extra {
		w100 := int64(WeightHundredths(sg.Weight))
		res.WeightedSum += int64(sg.Value100) * w100
		res.TotalWeight += w100
		res.Count++
		if res.Count == 1 || sg.Value100 < res.Min100 {
			res.Min100 = sg.Value100
		}
		if res.Count == 1 || sg.Value100 > res.Max100 {
			res.Max100 = sg.Value100
		}
		res.Trend100 = append(res.Trend100, sg.Value100)
	}
	if len(res.Trend100) > 10 {
		res.Trend100 = res.Trend100[len(res.Trend100)-10:]
	}
	if res.TotalWeight > 0 {
		res.Average = float64(res.WeightedSum) / (float64(res.TotalWeight) * 100.0)
	}
	if res.Count > 0 {
		res.AvgWeight = (float64(res.TotalWeight) / 100.0) / float64(res.Count)
	}
	res.PeriodGrade100 = PeriodGrade(res.WeightedSum, res.TotalWeight, yc)
	res.Tier = ScaleTierFromWeighted(res.WeightedSum, res.TotalWeight, yc)
	res.GoalMet, res.GoalNeedTop = evaluateGoal(res.WeightedSum, res.TotalWeight, res.PeriodGrade100, res.PersonalGoal100, yc)
	res.Targets = buildTargets(res.WeightedSum, res.TotalWeight, yc)
	return res
}

// ── Drop Lowest N & Syllabus Category Rubric Engine ──────────────────────────

type gradeItem struct {
	grade Grade
	w100  int64
}

func selectDroppedIndices(items []gradeItem, dropLowest int) map[int]bool {
	if dropLowest <= 0 || len(items) <= 1 {
		return nil
	}
	dropCnt := min(dropLowest, len(items)-1)
	order := make([]int, len(items))
	for i := range items {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		ga, gb := items[a].grade, items[b].grade
		if c := cmp.Compare(ga.Value100, gb.Value100); c != 0 {
			return c
		}
		if c := cmp.Compare(items[b].w100, items[a].w100); c != 0 {
			return c
		}
		if c := ga.Date.Compare(gb.Date); c != 0 {
			return c
		}
		return cmp.Compare(ga.ID, gb.ID)
	})
	dropped := make(map[int]bool, dropCnt)
	for i := range dropCnt {
		dropped[order[i]] = true
	}
	return dropped
}

func computeSubjectWeightedTotals(items []gradeItem, subj Subject) (wSum, wTotal int64, heavyW int64, droppedCount int, droppedIDs map[int]bool) {
	droppedIdx := selectDroppedIndices(items, subj.DropLowest)
	if len(droppedIdx) > 0 {
		droppedIDs = make(map[int]bool, len(droppedIdx))
	}
	kept := make([]gradeItem, 0, len(items))
	for i, it := range items {
		if droppedIdx[i] {
			droppedCount++
			droppedIDs[it.grade.ID] = true
			continue
		}
		kept = append(kept, it)
	}

	if NormalizeSyllabusMode(subj.SyllabusMode) == SyllabusModeCategories && len(subj.CategoryWeights) > 0 {
		type catAcc struct {
			sum int64
			w   int64
		}
		byCat := make(map[string]*catAcc)
		for _, it := range kept {
			cat := NormalizeGradeCategory(it.grade.Category)
			if cat == GradeCatNone {
				continue
			}
			if _, configured := subj.CategoryWeights[cat]; !configured {
				continue
			}
			a, ok := byCat[cat]
			if !ok {
				a = &catAcc{}
				byCat[cat] = a
			}
			a.sum += int64(it.grade.Value100) * it.w100
			a.w += it.w100
		}
		if len(byCat) > 0 {
			for cat, a := range byCat {
				if a.w <= 0 {
					continue
				}
				cw100 := int64(math.Round(subj.CategoryWeights[cat] * 100))
				if cw100 <= 0 {
					continue
				}
				catAvg100 := (2*a.sum + a.w) / (2 * a.w)
				wSum += catAvg100 * cw100
				wTotal += cw100
			}
			for _, it := range kept {
				if it.w100 > 100 {
					heavyW += it.w100
				}
			}
			return wSum, wTotal, heavyW, droppedCount, droppedIDs
		}
	}

	for _, it := range kept {
		wSum += int64(it.grade.Value100) * it.w100
		wTotal += it.w100
		if it.w100 > 100 {
			heavyW += it.w100
		}
	}
	return wSum, wTotal, heavyW, droppedCount, droppedIDs
}

// DroppedGradeIDs returns the set of Grade.IDs currently excluded by each subject's DropLowest rule.
func (d *Diary) DroppedGradeIDs(period int, includeDrafts bool) map[int]bool {
	year := d.ActiveYear()
	if period > 0 && d.IsPeriodFrozenForYear(year, period) {
		return nil
	}
	subjs := make(map[string]Subject)
	for _, s := range d.Subjects {
		if s.AcademicYear == year && s.DropLowest > 0 {
			subjs[s.Name] = s
		}
	}
	if len(subjs) == 0 {
		return nil
	}
	grouped := make(map[string][]gradeItem)
	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		if _, hasDrop := subjs[g.Subject]; hasDrop {
			grouped[g.Subject] = append(grouped[g.Subject], gradeItem{grade: g, w100: int64(WeightHundredths(g.Weight))})
		}
	}
	out := make(map[int]bool)
	for name, items := range grouped {
		_, _, _, _, ids := computeSubjectWeightedTotals(items, subjs[name])
		for id := range ids {
			out[id] = true
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ── Credit GPA & Global GPA Planner ──────────────────────────────────────────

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
	tier := ScaleTierFromWeighted(sum100, cred100Total, yc)
	return CreditGPASummary{
		Avg:             avg,
		Tier:            tier,
		TotalCredits:    totalCredits,
		CoveredSubjects: covered,
		TotalSubjects:   total,
		Valid:           true,
	}
}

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
	tier := ScaleTierFromWeighted(sum100, cred100Total, yc)
	return CreditGPASummary{
		Avg:             avg,
		Tier:            tier,
		TotalCredits:    totalCredits,
		CoveredSubjects: covered,
		TotalSubjects:   total,
		Valid:           true,
	}
}

func PlanGlobalGPA(stats []SubjectStat, yc YearConfig, gradeWeight, targetAvg float64, useCredits bool) GlobalGPAPlan {
	spec := yc.ScaleSpec()
	topMark100 := spec.QuickMarks100[3]
	w := NormalizeWeight(gradeWeight)
	w100 := int64(WeightHundredths(w))

	creditSummary := CreditWeightedGPA(stats, yc)
	if useCredits && !creditSummary.Valid {
		useCredits = false
	}

	type subjState struct {
		subject string
		wSum    int64
		wTotal  int64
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
				sAvg := float64(st.wSum) / (float64(st.wTotal) * 100.0)
				num += sAvg * st.credits
				den += st.credits
				c100 := int64(math.Round(st.credits * 100))
				s100 += int64(math.Round(sAvg*100)) * c100
				c100Tot += c100
			}
			if den <= 0 {
				return 0, 0
			}
			return num / den, ScaleTierFromWeighted(s100, c100Tot, yc)
		}
		var totSum, totW int64
		for _, st := range states {
			totSum += st.wSum
			totW += st.wTotal
		}
		if totW <= 0 {
			return 0, 0
		}
		return float64(totSum) / (float64(totW) * 100.0), ScaleTierFromWeighted(totSum, totW, yc)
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
		TopMark100:   topMark100,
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
		curSubjAvg := float64(st.wSum) / (float64(st.wTotal) * 100.0)
		newSubjAvg := float64(st.wSum+int64(topMark100)*w100) / (float64(st.wTotal+w100) * 100.0)

		trial := slices.Clone(active)
		trial[i].wSum += int64(topMark100) * w100
		trial[i].wTotal += w100
		afterAvg, _ := evalMetric(trial)

		solo := 0
		if !plan.AlreadyMet {
			solo = -1
			simSolo := slices.Clone(active)
			for n := 1; n <= maxSoloMarks; n++ {
				simSolo[i].wSum += int64(topMark100) * w100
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
			sim[i].wSum += int64(topMark100) * w100
			sim[i].wTotal += w100
			cand, _ := evalMetric(sim)
			sim[i].wSum -= int64(topMark100) * w100
			sim[i].wTotal -= w100
			if cand > bestAvg+1e-12 {
				bestAvg = cand
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			break
		}
		sim[bestIdx].wSum += int64(topMark100) * w100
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

// ── Schedule Gaps, Live Lesson Status & Conflicts ────────────────────────────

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

func (d *Diary) EffectiveYearConfig(period int) YearConfig {
	yc := d.ActiveYearConfig()
	if period > 0 {
		if snap, ok := d.GetPeriodSnapshotForYear(yc.Year, period); ok {
			return snap.YearConfig(yc)
		}
	}
	return yc
}

// LiveLessonStatus evaluates whether a class is running, on break, or starting within 60 minutes,
// respecting Holidays, ScheduleOverrides, BellSchedule numbers, and overlapping lessons via running maxEnd (Bug #11 fix).
func (d *Diary) LiveLessonStatus(now time.Time) LiveLessonInfo {
	localNow := resolveNow(now).In(time.Local)
	year := d.ActiveYear()

	if hol, isHol := d.IsHoliday(year, localNow); isHol {
		return LiveLessonInfo{State: LiveLessonNone, OnHoliday: true, HolidayName: hol.Name}
	}

	effLessons := d.EffectiveLessonsForDateInYear(year, localNow)
	if len(effLessons) == 0 {
		return LiveLessonInfo{State: LiveLessonNone}
	}

	type slot struct {
		lesson Lesson
		num    int
		start  int
		end    int
		endStr string
	}
	slots := make([]slot, 0, len(effLessons))
	for _, el := range effLessons {
		st, okS := parseClockMinutes(el.StartTime)
		endStr := d.LessonEndTimeForYear(year, el.StartTime)
		en, okE := parseClockMinutes(endStr)
		if !okS || !okE || en <= st {
			continue
		}
		slots = append(slots, slot{
			lesson: el.Lesson,
			num:    d.LessonBellNumberForYear(year, el.StartTime),
			start:  st,
			end:    en,
			endStr: endStr,
		})
	}
	if len(slots) == 0 {
		return LiveLessonInfo{State: LiveLessonNone}
	}

	nowMin := localNow.Hour()*60 + localNow.Minute()

	// 1. In-class check.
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

	// 2. Upcoming before first lesson (within 60 minutes).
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

	// 3. Break check tracking running maxEnd across overlapping lessons (Bug #11 fix).
	maxEnd := slots[0].end
	for i := 1; i < len(slots); i++ {
		if nowMin >= maxEnd && nowMin < slots[i].start {
			nxt := slots[i].lesson
			diff := slots[i].start - nowMin
			return LiveLessonInfo{
				State:            LiveLessonBreak,
				NextLesson:       &nxt,
				NextLessonNumber: slots[i].num,
				NextEndTime:      slots[i].endStr,
				MinutesLeft:      diff,
				NextStartsIn:     diff,
			}
		}
		if slots[i].end > maxEnd {
			maxEnd = slots[i].end
		}
	}

	return LiveLessonInfo{State: LiveLessonNone}
}

func (d *Diary) ScheduleConflicts() []ScheduleConflict {
	year := d.ActiveYear()
	var conflicts []ScheduleConflict
	for day := range WeekdayCount {
		lessons := d.LessonsForDayInYear(year, day, WeekAll)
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

func (d *Diary) OverloadedDays(now time.Time) []DayLoad {
	now = resolveNow(now)
	year := d.ActiveYear()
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
		if ex.AcademicYear != year {
			continue
		}
		days, ok := DaysUntilDue(ex.Date, now)
		if !ok || days < 0 {
			continue
		}
		dl := addDate(ex.Date)
		dl.Exams++
		dl.Total++
	}
	for _, h := range d.Homeworks {
		if h.AcademicYear != year || h.Done {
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

// ── Summaries, Categories, Attendance & Calendar ─────────────────────────────

func (d *Diary) YearSummaries(includeDrafts bool) []YearSummary {
	active := d.ActiveYear()
	op := d.OperationalYear()
	out := make([]YearSummary, 0, len(d.Years))

	for _, yc := range d.Years {
		var wSum, wTotal int64
		var gCnt, rCnt, aCnt, snapCnt int
		for _, g := range d.Grades {
			if g.AcademicYear != yc.Year || (g.Draft && !includeDrafts) {
				continue
			}
			w100 := int64(WeightHundredths(g.Weight))
			wSum += int64(g.Value100) * w100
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
			avg = float64(wSum) / (float64(wTotal) * 100.0)
			tier = ScaleTierFromWeighted(wSum, wTotal, yc)
		}
		out = append(out, YearSummary{
			Year:            yc.Year,
			GradingScale:    yc.GradingScale,
			PeriodMode:      yc.PeriodMode,
			Active:          yc.Year == active,
			Operational:     yc.Year == op,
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

func (d *Diary) CategoryStats(period int, subject string, includeDrafts bool) []CategoryStat {
	type acc struct {
		count  int
		wSum   int64
		wTotal int64
	}
	year := d.ActiveYear()
	if period > 0 && d.IsPeriodFrozenForYear(year, period) {
		return nil
	}
	filterSubj := strings.TrimSpace(subject)
	grouped := make(map[string]*acc)
	var grandWeight int64

	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		if filterSubj != "" && !strings.EqualFold(g.Subject, filterSubj) {
			continue
		}
		cat := NormalizeGradeCategory(g.Category)
		if cat == GradeCatNone {
			continue
		}
		w100 := int64(WeightHundredths(g.Weight))
		grandWeight += w100
		a, ok := grouped[cat]
		if !ok {
			a = &acc{}
			grouped[cat] = a
		}
		a.count++
		a.wSum += int64(g.Value100) * w100
		a.wTotal += w100
	}

	if len(grouped) == 0 {
		return nil
	}

	out := make([]CategoryStat, 0, len(grouped))
	for _, cat := range AllGradeCategories {
		a, ok := grouped[cat]
		if !ok || a.wTotal <= 0 {
			continue
		}
		share := 0
		if grandWeight > 0 {
			share = int((a.wTotal * 100) / grandWeight)
		}
		out = append(out, CategoryStat{
			Category:       cat,
			Count:          a.count,
			WeightedSum:    a.wSum,
			TotalWeight:    a.wTotal,
			Average:        float64(a.wSum) / (float64(a.wTotal) * 100.0),
			WeightSharePct: share,
		})
	}
	return out
}

func (d *Diary) AttendanceAnalytics(period int) AttendanceSummary {
	return d.AttendanceAnalyticsWithThreshold(period, AttendanceUnexcusedWarnThreshold)
}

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

// MonthCalendar constructs a Monday–Sunday monthly grid strictly scoped to ActiveYear (Bug #16 fix).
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
		if ex.AcademicYear == activeYear {
			examsByDate[ex.Date] = append(examsByDate[ex.Date], ex)
		}
	}
	hwsByDate := make(map[string][]Homework)
	for _, h := range d.Homeworks {
		if h.AcademicYear == activeYear {
			hwsByDate[h.DueDate] = append(hwsByDate[h.DueDate], h)
		}
	}
	remarksByDate := make(map[string][]Remark)
	for _, r := range d.Remarks {
		if r.AcademicYear == activeYear {
			key := r.Date.In(time.Local).Format("2006-01-02")
			remarksByDate[key] = append(remarksByDate[key], r)
		}
	}
	attByDate := make(map[string][]Attendance)
	for _, a := range d.Attendance {
		if a.AcademicYear == activeYear {
			key := a.Date.In(time.Local).Format("2006-01-02")
			attByDate[key] = append(attByDate[key], a)
		}
	}
	ovByDate := make(map[string][]ScheduleOverride)
	for _, ov := range d.ScheduleOverrides {
		if ov.AcademicYear == activeYear {
			ovByDate[ov.Date] = append(ovByDate[ov.Date], ov)
		}
	}
	studyByDate := make(map[string]int)
	for _, s := range d.StudySessions {
		if s.AcademicYear == activeYear && s.Minutes > 0 {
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
			holName := ""
			if hol, isHol := d.IsHolidayDate(activeYear, key); isHol {
				holName = hol.Name
			}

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
				HolidayName:  holName,
				Exams:        exs,
				Homeworks:    hws,
				Remarks:      remarksByDate[key],
				Attendance:   attByDate[key],
				Overrides:    ovByDate[key],
				StudyMinutes: studyByDate[key],
				Overloaded:   overloaded,
			}
		}
	}
	return cal
}

// ── Period Freezing & Subject Statistics ─────────────────────────────────────

func (d *Diary) FreezePeriod(period int, now time.Time) (PeriodSnapshot, bool) {
	return d.FreezePeriodForYear(d.ActiveYear(), period, now)
}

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
			Subject:        st.Subject,
			Count:          st.Count,
			WeightedSum:    st.WeightedSum,
			TotalWeight:    st.TotalWeight,
			Average:        st.Average,
			PeriodGrade100: st.PeriodGrade100,
		})
	}
	slices.SortFunc(subjects, func(a, b PeriodSnapshotSubject) int {
		return cmp.Compare(a.Subject, b.Subject)
	})

	sum10000, w100 := d.liveOverallWeightedTotalsForYear(year, period, false)
	avg := 0.0
	if w100 > 0 {
		avg = float64(sum10000) / (float64(w100) * 100.0)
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
	d.touch(now)
	return snap, true
}

func (d *Diary) liveOverallWeightedTotalsForYear(year string, period int, includeDrafts bool) (sum10000, weight100 int64) {
	subjs := make(map[string]Subject)
	hasCustom := false
	for _, s := range d.Subjects {
		if s.AcademicYear == year {
			subjs[s.Name] = s
			if s.DropLowest > 0 || (NormalizeSyllabusMode(s.SyllabusMode) == SyllabusModeCategories && len(s.CategoryWeights) > 0) {
				hasCustom = true
			}
		}
	}

	if !hasCustom {
		for _, g := range d.Grades {
			if g.AcademicYear != year || (g.Draft && !includeDrafts) {
				continue
			}
			if period > 0 && g.Period != period {
				continue
			}
			w100 := int64(WeightHundredths(g.Weight))
			sum10000 += int64(g.Value100) * w100
			weight100 += w100
		}
		return sum10000, weight100
	}

	grouped := make(map[string][]gradeItem)
	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		grouped[g.Subject] = append(grouped[g.Subject], gradeItem{grade: g, w100: int64(WeightHundredths(g.Weight))})
	}
	for name, items := range grouped {
		ws, wt, _, _, _ := computeSubjectWeightedTotals(items, subjs[name])
		sum10000 += ws
		weight100 += wt
	}
	return sum10000, weight100
}

func (d *Diary) overallWeightedTotalsForYear(year string, period int, includeDrafts bool) (sum10000, weight100 int64) {
	if period > 0 {
		if snap, ok := d.GetPeriodSnapshotForYear(year, period); ok {
			for _, sub := range snap.Subjects {
				sum10000 += sub.WeightedSum
				weight100 += sub.TotalWeight
			}
			return sum10000, weight100
		}
	}
	return d.liveOverallWeightedTotalsForYear(year, period, includeDrafts)
}

func (d *Diary) OverallWeightedTotals(period int, includeDrafts bool) (sum10000, weight100 int64) {
	return d.overallWeightedTotalsForYear(d.ActiveYear(), period, includeDrafts)
}

func (d *Diary) OverallAverage(period int, includeDrafts bool) float64 {
	sum10000, weight100 := d.OverallWeightedTotals(period, includeDrafts)
	if weight100 == 0 {
		return 0
	}
	return float64(sum10000) / (float64(weight100) * 100.0)
}

func (d *Diary) LiveOverallAverage(period int, includeDrafts bool) float64 {
	sum10000, weight100 := d.liveOverallWeightedTotalsForYear(d.ActiveYear(), period, includeDrafts)
	if weight100 == 0 {
		return 0
	}
	return float64(sum10000) / (float64(weight100) * 100.0)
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
			rounded := (g.Value100 + 50) / 100
			clamped := max(1, min(5, rounded))
			counts[clamped]++
		}
		minVal := 2
		if counts[1] > 0 {
			minVal = 1
		}
		buckets := make([]GradeBucket, 0, 5)
		for v := 5; v >= minVal; v-- {
			buckets = append(buckets, GradeBucket{
				Label: FormatGradeValue(v*100, Scale5),
				Tier:  ScaleTierForValue(v*100, yc),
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
			rounded := (g.Value100 + 50) / 100
			clamped := max(0, min(4, rounded))
			counts[clamped]++
		}
		buckets := make([]GradeBucket, 0, 5)
		for v := 4; v >= 0; v-- {
			if v == 0 && counts[0] == 0 {
				continue
			}
			buckets = append(buckets, GradeBucket{
				Label: FormatGradeValue(v*100, ScaleGPA4),
				Tier:  ScaleTierForValue(v*100, yc),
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
			tiers[ScaleTierForValue(g.Value100, yc)]++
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
			clamped := max(1, min(5, (sub.PeriodGrade100+50)/100))
			counts[clamped] += max(0, sub.Count)
		}
		minVal := 2
		if counts[1] > 0 {
			minVal = 1
		}
		buckets := make([]GradeBucket, 0, 5)
		for v := 5; v >= minVal; v-- {
			buckets = append(buckets, GradeBucket{
				Label: FormatGradeValue(v*100, Scale5),
				Tier:  ScaleTierForValue(v*100, snapYC),
				Count: counts[v],
			})
		}
		return buckets
	case ScaleGPA4:
		var counts [5]int
		for _, sub := range snap.Subjects {
			clamped := max(0, min(4, (sub.PeriodGrade100+50)/100))
			counts[clamped] += max(0, sub.Count)
		}
		buckets := make([]GradeBucket, 0, 5)
		for v := 4; v >= 0; v-- {
			if v == 0 && counts[0] == 0 {
				continue
			}
			buckets = append(buckets, GradeBucket{
				Label: FormatGradeValue(v*100, ScaleGPA4),
				Tier:  ScaleTierForValue(v*100, snapYC),
				Count: counts[v],
			})
		}
		return buckets
	default:
		var tiers [4]int
		for _, sub := range snap.Subjects {
			tier := ScaleTierForValue(sub.PeriodGrade100, snapYC)
			if sub.TotalWeight > 0 {
				tier = ScaleTierFromWeighted(sub.WeightedSum, sub.TotalWeight, snapYC)
			}
			tiers[tier] += max(0, sub.Count)
		}
		return tierBucketsFromCounts(tiers, snapYC)
	}
}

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

func (d *Diary) SubjectStats(period int, query string, includeDrafts bool, now time.Time) []SubjectStat {
	return d.subjectStatsForYear(d.ActiveYear(), period, query, includeDrafts, now)
}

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

	subjByName := make(map[string]Subject)
	for _, s := range d.Subjects {
		if s.AcademicYear == snap.AcademicYear {
			subjByName[s.Name] = s
		}
	}

	stats := make([]SubjectStat, 0, len(snap.Subjects))
	for _, sub := range snap.Subjects {
		if q != "" && !strings.Contains(strings.ToLower(sub.Subject), q) {
			continue
		}
		avg := sub.Average
		if sub.TotalWeight > 0 {
			avg = float64(sub.WeightedSum) / (float64(sub.TotalWeight) * 100.0)
		}
		avgW := 0.0
		if sub.Count > 0 {
			avgW = (float64(sub.TotalWeight) / 100.0) / float64(sub.Count)
		}
		tier := ScaleTierForValue(sub.PeriodGrade100, snapYC)
		if sub.TotalWeight > 0 {
			tier = ScaleTierFromWeighted(sub.WeightedSum, sub.TotalWeight, snapYC)
		}

		personalGoal100 := 0
		credits := 0.0
		subjID := 0
		if meta, ok := subjByName[sub.Subject]; ok {
			subjID = meta.ID
			if meta.TargetGrade100 >= spec.MinGoal100 && meta.TargetGrade100 <= spec.Max100 {
				personalGoal100 = meta.TargetGrade100
			}
			credits = NormalizeCredits(meta.Credits)
		}
		goalMet, goalNeedTop := evaluateGoal(sub.WeightedSum, sub.TotalWeight, sub.PeriodGrade100, personalGoal100, snapYC)

		stats = append(stats, SubjectStat{
			SubjectID:       subjID,
			Subject:         sub.Subject,
			Count:           sub.Count,
			WeightedSum:     sub.WeightedSum,
			TotalWeight:     sub.TotalWeight,
			Average:         avg,
			AvgWeight:       avgW,
			PeriodGrade100:  sub.PeriodGrade100,
			Tier:            tier,
			PersonalGoal100: personalGoal100,
			Credits:         credits,
			GoalMet:         goalMet,
			GoalNeedTop:     goalNeedTop,
			Targets:         buildTargets(sub.WeightedSum, sub.TotalWeight, snapYC),
			Frozen:          true,
		})
	}
	slices.SortFunc(stats, func(a, b SubjectStat) int {
		return cmp.Compare(a.Subject, b.Subject)
	})
	return stats
}

func (d *Diary) liveSubjectStatsForYear(year string, period int, query string, includeDrafts bool, now time.Time) []SubjectStat {
	now = resolveNow(now)

	type acc struct {
		count, min100, max100 int
		rawWeightTotal        int64
		items                 []gradeItem
	}
	yc := d.YearConfigFor(year)
	spec := yc.ScaleSpec()
	q := strings.ToLower(strings.TrimSpace(query))
	grouped := make(map[string]*acc)
	cutoff30 := now.AddDate(0, 0, -30)

	subjByName := make(map[string]Subject)
	for _, s := range d.Subjects {
		if s.AcademicYear == year {
			subjByName[s.Name] = s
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
		w100 := int64(WeightHundredths(g.Weight))
		a, ok := grouped[g.Subject]
		if !ok {
			a = &acc{min100: g.Value100, max100: g.Value100}
			grouped[g.Subject] = a
		}
		a.rawWeightTotal += w100
		a.count++
		if g.Value100 < a.min100 {
			a.min100 = g.Value100
		}
		if g.Value100 > a.max100 {
			a.max100 = g.Value100
		}
		a.items = append(a.items, gradeItem{grade: g, w100: w100})
	}

	stats := make([]SubjectStat, 0, len(grouped))
	for subjName, a := range grouped {
		slices.SortFunc(a.items, func(x, y gradeItem) int {
			if c := x.grade.Date.Compare(y.grade.Date); c != 0 {
				return c
			}
			return cmp.Compare(x.grade.ID, y.grade.ID)
		})
		start := max(0, len(a.items)-8)
		trend := make([]int, 0, len(a.items)-start)
		for _, it := range a.items[start:] {
			trend = append(trend, it.grade.Value100)
		}

		meta := subjByName[subjName]
		personalGoal100 := 0
		if meta.TargetGrade100 >= spec.MinGoal100 && meta.TargetGrade100 <= spec.Max100 {
			personalGoal100 = meta.TargetGrade100
		}
		credits := NormalizeCredits(meta.Credits)

		wSum, wTotal, heavyW, droppedCnt, droppedIDs := computeSubjectWeightedTotals(a.items, meta)
		avg := 0.0
		if wTotal > 0 {
			avg = float64(wSum) / (float64(wTotal) * 100.0)
		}
		heavyPct := 0
		if a.rawWeightTotal > 0 {
			heavyPct = int((heavyW * 100) / a.rawWeightTotal)
		}

		var recSum, recW, priorSum, priorW int64
		for _, it := range a.items {
			if droppedIDs[it.grade.ID] {
				continue
			}
			if !it.grade.Date.Before(cutoff30) {
				recSum += int64(it.grade.Value100) * it.w100
				recW += it.w100
			} else {
				priorSum += int64(it.grade.Value100) * it.w100
				priorW += it.w100
			}
		}

		var hasDrift bool
		var recentAvg, priorAvg, drift30d float64
		if recW > 0 {
			recentAvg = float64(recSum) / (float64(recW) * 100.0)
		}
		if priorW > 0 {
			priorAvg = float64(priorSum) / (float64(priorW) * 100.0)
		}
		if recW > 0 && priorW > 0 {
			hasDrift = true
			drift30d = recentAvg - priorAvg
		}

		var anomalies []GradeAnomaly
		if a.count-droppedCnt >= 3 {
			var rawKeptSum, rawKeptW int64
			for _, it := range a.items {
				if droppedIDs[it.grade.ID] {
					continue
				}
				rawKeptSum += int64(it.grade.Value100) * it.w100
				rawKeptW += it.w100
			}
			baseAvg := 0.0
			if rawKeptW > 0 {
				baseAvg = float64(rawKeptSum) / (float64(rawKeptW) * 100.0)
			}
			for _, it := range a.items {
				if droppedIDs[it.grade.ID] {
					continue
				}
				remW := rawKeptW - it.w100
				if remW <= 0 {
					continue
				}
				leaveOutAvg := float64(rawKeptSum-int64(it.grade.Value100)*it.w100) / (float64(remW) * 100.0)
				diffFromRest := float64(it.grade.Value100)/100.0 - leaveOutAvg
				impact := baseAvg - leaveOutAvg
				if diffFromRest <= spec.AnomalyDiff || impact <= spec.AnomalyImpact {
					anomalies = append(anomalies, GradeAnomaly{
						GradeID:     it.grade.ID,
						Value100:    it.grade.Value100,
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

		pGrade100 := PeriodGrade(wSum, wTotal, yc)
		goalMet, goalNeedTop := evaluateGoal(wSum, wTotal, pGrade100, personalGoal100, yc)

		stats = append(stats, SubjectStat{
			SubjectID:       meta.ID,
			Subject:         subjName,
			Count:           a.count,
			DroppedCount:    droppedCnt,
			SyllabusMode:    NormalizeSyllabusMode(meta.SyllabusMode),
			WeightedSum:     wSum,
			TotalWeight:     wTotal,
			Average:         avg,
			AvgWeight:       (float64(a.rawWeightTotal) / 100.0) / float64(a.count),
			HeavyWeightPct:  heavyPct,
			PeriodGrade100:  pGrade100,
			Tier:            ScaleTierFromWeighted(wSum, wTotal, yc),
			PersonalGoal100: personalGoal100,
			Credits:         credits,
			GoalMet:         goalMet,
			GoalNeedTop:     goalNeedTop,
			Min100:          a.min100,
			Max100:          a.max100,
			Trend100:        trend,
			Targets:         buildTargets(wSum, wTotal, yc),
			HasDrift:        hasDrift,
			Recent30dAvg:    recentAvg,
			PriorAvg:        priorAvg,
			Drift30d:        drift30d,
			Anomalies:       anomalies,
		})
	}

	slices.SortFunc(stats, func(a, b SubjectStat) int {
		return cmp.Compare(a.Subject, b.Subject)
	})
	return stats
}

// ── Annual Matrix, Weekly Chart, Study Analytics & Dashboard ─────────────────

func (d *Diary) AnnualMatrix(query string, includeDrafts bool) []AnnualSubjectRow {
	type pAcc struct {
		count    int
		wSum     int64
		wTotal   int64
		frozen   bool
		pGrade   int
		pAvg     float64
		yc       YearConfig
		rawItems []gradeItem
	}
	type subjAcc struct {
		periods    []pAcc
		extraSum   int64
		extraTotal int64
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

	subjByName := make(map[string]Subject)
	for _, s := range d.Subjects {
		if s.AcademicYear == year {
			subjByName[s.Name] = s
		}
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
				pGrade: sub.PeriodGrade100,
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
		w100 := int64(WeightHundredths(g.Weight))
		if pi >= 0 && pi < pCount {
			if frozenPeriod[pi] {
				continue
			}
			acc := getAcc(g.Subject)
			acc.periods[pi].count++
			acc.periods[pi].rawItems = append(acc.periods[pi].rawItems, gradeItem{grade: g, w100: w100})
			acc.periods[pi].yc = yc
		} else if pi >= pCount {
			acc := getAcc(g.Subject)
			acc.extraSum += int64(g.Value100) * w100
			acc.extraTotal += w100
		}
	}

	rows := make([]AnnualSubjectRow, 0, len(grouped))
	for subjName, acc := range grouped {
		row := AnnualSubjectRow{
			Subject: subjName,
			Periods: make([]PeriodCell, pCount),
		}
		meta := subjByName[subjName]
		if meta.TargetGrade100 >= spec.MinGoal100 && meta.TargetGrade100 <= spec.Max100 {
			row.PersonalGoal100 = meta.TargetGrade100
		}
		row.Credits = NormalizeCredits(meta.Credits)

		var pWeightedSum, pWeightTotal int64
		var ySum, yTotal int64
		ySum, yTotal = acc.extraSum, acc.extraTotal

		for i := range pCount {
			pa := acc.periods[i]
			if !pa.frozen && len(pa.rawItems) > 0 {
				pa.wSum, pa.wTotal, _, _, _ = computeSubjectWeightedTotals(pa.rawItems, meta)
			}
			if pa.wTotal <= 0 && !pa.frozen {
				continue
			}
			cellYC := pa.yc
			if cellYC.GradingScale == "" {
				cellYC = yc
			}
			var pGrade100 int
			var pAvg float64
			var tier int
			if pa.frozen {
				pGrade100 = pa.pGrade
				pAvg = pa.pAvg
				if pa.wTotal > 0 {
					tier = ScaleTierFromWeighted(pa.wSum, pa.wTotal, cellYC)
				} else {
					tier = ScaleTierForValue(pGrade100, cellYC)
				}
			} else {
				pGrade100 = PeriodGrade(pa.wSum, pa.wTotal, cellYC)
				pAvg = float64(pa.wSum) / (float64(pa.wTotal) * 100.0)
				tier = ScaleTierFromWeighted(pa.wSum, pa.wTotal, cellYC)
			}
			row.Periods[i] = PeriodCell{
				Count:          pa.count,
				WeightedSum:    pa.wSum,
				TotalWeight:    pa.wTotal,
				Average:        pAvg,
				PeriodGrade100: pGrade100,
				Tier:           tier,
				GradingScale:   cellYC.GradingScale,
				HasData:        true,
				Frozen:         pa.frozen,
			}
			row.FilledCount++
			if cellYC.GradingScale == yc.GradingScale {
				pw100 := int64(WeightHundredths(yc.PeriodWeight(i + 1)))
				pWeightedSum += int64(pGrade100) * pw100
				pWeightTotal += pw100
				if yc.HasCustomPeriodWeights() && pa.wTotal > 0 {
					pAvg100 := (2*pa.wSum + pa.wTotal) / (2 * pa.wTotal)
					ySum += pAvg100 * pw100
					yTotal += pw100
				} else {
					ySum += pa.wSum
					yTotal += pa.wTotal
				}
			}
		}

		if yTotal > 0 {
			row.YearWeighted = float64(ySum) / (float64(yTotal) * 100.0)
		}
		if pWeightTotal > 0 {
			row.HasAnnual = true
			row.AnnualAvg = float64(pWeightedSum) / (float64(pWeightTotal) * 100.0)
			row.AnnualGrade100 = PeriodGrade(pWeightedSum, pWeightTotal, yc)
			row.AnnualTier = ScaleTierFromWeighted(pWeightedSum, pWeightTotal, yc)
		} else if yTotal > 0 {
			row.HasAnnual = true
			row.AnnualAvg = row.YearWeighted
			row.AnnualGrade100 = PeriodGrade(ySum, yTotal, yc)
			row.AnnualTier = ScaleTierFromWeighted(ySum, yTotal, yc)
		}
		rows = append(rows, row)
	}

	slices.SortFunc(rows, func(a, b AnnualSubjectRow) int {
		return cmp.Compare(a.Subject, b.Subject)
	})
	return rows
}

// AnnualSummaryAverages returns both (avgOfAnnualFinals, avgOfYearWeighted) across rows with HasAnnual=true (Bug #15 fix).
func AnnualSummaryAverages(rows []AnnualSubjectRow) (avgOfFinals, avgOfWeighted float64) {
	var finalsSum int64
	var weightedSum float64
	cnt := 0
	for _, r := range rows {
		if !r.HasAnnual {
			continue
		}
		finalsSum += int64(r.AnnualGrade100)
		weightedSum += r.YearWeighted
		cnt++
	}
	if cnt == 0 {
		return 0, 0
	}
	return float64(finalsSum) / (float64(cnt) * 100.0), weightedSum / float64(cnt)
}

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

func (d *Diary) StudyHeatmap(now time.Time, weeks int, subject string) StudyHeatmap {
	if weeks <= 0 {
		weeks = 12
	}
	year := d.ActiveYear()
	filterSubj := strings.TrimSpace(subject)

	localNow := resolveNow(now).In(time.Local)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.Local)
	endMonday := mondayOfWeek(today)
	startMonday := endMonday.AddDate(0, 0, -(weeks-1)*7)

	dailyMinutes := make(map[string]int)
	for _, s := range d.StudySessions {
		if s.AcademicYear != year || s.Minutes <= 0 {
			continue
		}
		if filterSubj != "" && !strings.EqualFold(s.Subject, filterSubj) {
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

func (d *Diary) WeeklyAverages(period int, subject string, maxWeeks int, includeDrafts bool) []WeeklyPoint {
	type bucket struct {
		monday time.Time
		wSum   int64
		wTotal int64
		count  int
	}

	year := d.ActiveYear()
	if period > 0 && d.IsPeriodFrozenForYear(year, period) {
		return nil
	}
	buckets := make(map[string]*bucket)
	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		if subject != "" && !strings.EqualFold(g.Subject, subject) {
			continue
		}
		w100 := int64(WeightHundredths(g.Weight))
		mon := mondayOfWeek(g.Date)
		key := mon.Format("2006-01-02")
		b, ok := buckets[key]
		if !ok {
			buckets[key] = &bucket{monday: mon, wSum: int64(g.Value100) * w100, wTotal: w100, count: 1}
			continue
		}
		b.wSum += int64(g.Value100) * w100
		b.wTotal += w100
		b.count++
	}

	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	points := make([]WeeklyPoint, 0, len(keys))
	var cumSum, cumWeight int64
	for _, k := range keys {
		b := buckets[k]
		cumSum += b.wSum
		cumWeight += b.wTotal
		points = append(points, WeeklyPoint{
			WeekKey:       k,
			Label:         b.monday.Format("02.01"),
			WeekAvg:       float64(b.wSum) / (float64(b.wTotal) * 100.0),
			CumulativeAvg: float64(cumSum) / (float64(cumWeight) * 100.0),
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

// StudyAnalytics computes today's and this week's focus minutes (excluding future dates, Bug #14 fix),
// holiday/rest-day protected streak, per-subject, and per-target breakdowns.
func (d *Diary) StudyAnalytics(now time.Time) StudySummary {
	type targetKey struct {
		kind string
		id   int
	}
	year := d.ActiveYear()
	localNow := resolveNow(now).In(time.Local)
	todayKey := localNow.Format("2006-01-02")
	endOfToday := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 23, 59, 59, 999999999, time.Local)
	weekStart := mondayOfWeek(localNow)

	summary := StudySummary{}
	bySubj := make(map[string]*StudyStat)
	byTarget := make(map[targetKey]*LinkedStudyStat)
	activeDays := make(map[string]struct{})

	for _, s := range d.StudySessions {
		if s.AcademicYear != year || s.Minutes <= 0 {
			continue
		}
		t := s.CompletedAt.In(time.Local)
		if t.After(endOfToday) {
			continue
		}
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

	// Streak calculation: holidays and configured RestWeekdays never break an ongoing streak.
	cursor := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.Local)
	if _, ok := activeDays[cursor.Format("2006-01-02")]; !ok {
		cursor = cursor.AddDate(0, 0, -1)
	}
	for steps := 0; steps < 366; steps++ {
		key := cursor.Format("2006-01-02")
		if _, ok := activeDays[key]; ok {
			summary.StreakDays++
			cursor = cursor.AddDate(0, 0, -1)
			continue
		}
		if _, isHol := d.IsHolidayDate(year, key); isHol || d.IsRestDay(cursor) {
			cursor = cursor.AddDate(0, 0, -1)
			continue
		}
		break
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

func (d *Diary) SmartQueue(period int, includeDrafts bool, now time.Time) []ActionItem {
	stats := d.SubjectStats(period, "", includeDrafts, now)
	return d.smartQueueWithStats(stats, d.EffectiveYearConfig(period), now)
}

func (d *Diary) smartQueueWithStats(statsList []SubjectStat, yc YearConfig, now time.Time) []ActionItem {
	now = resolveNow(now)
	year := d.ActiveYear()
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
		if st.PersonalGoal100 >= spec.MinGoal100 && !st.GoalMet {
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
		if h.AcademicYear != year || h.Done {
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
			EstMinutes:   h.EstMinutes,
			Score:        score,
			Reasons:      reasons,
			FocusMinutes: focusByTarget[StudyTargetKey{Kind: TargetKindHW, ID: h.ID}],
		})
	}

	for _, ex := range d.Exams {
		if ex.AcademicYear != year || ex.Prepared {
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
			EstMinutes:   45,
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

func (d *Diary) Dashboard(period int, now time.Time, includeDrafts bool) DashboardSummary {
	return d.DashboardWithWarnThreshold(period, now, includeDrafts, AttendanceUnexcusedWarnThreshold)
}

func (d *Diary) DashboardWithWarnThreshold(period int, now time.Time, includeDrafts bool, attWarnThreshold int) DashboardSummary {
	now = resolveNow(now)
	year := d.ActiveYear()
	yc := d.EffectiveYearConfig(period)
	spec := yc.ScaleSpec()
	isOp := d.IsOperationalYear()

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
		avg = float64(wSum) / (float64(wTotal) * 100.0)
		tier = ScaleTierFromWeighted(wSum, wTotal, yc)
	}

	stats := d.SubjectStats(period, "", includeDrafts, now)
	creditGPA := CreditWeightedGPA(stats, yc)
	study := d.StudyAnalytics(now)

	summary := DashboardSummary{
		Now:           now,
		IsArchiveYear: !isOp,
		PeriodFrozen:  periodFrozen,
		DayIndex:      dayIdx,
		WeekParity:    weekParity,
		OverallAvg:    avg,
		OverallTier:   tier,
		CreditGPA:     creditGPA,
		ActiveRemarks: d.ActiveRemarkCount(period),
		DueReviews:    d.DueReviewCount(now),
		Buckets:       d.GradeBuckets(period, includeDrafts),
		Attendance:    d.AttendanceAnalyticsWithThreshold(period, attWarnThreshold),
		Study:         study,
	}

	if isOp {
		summary.LiveLesson = d.LiveLessonStatus(now)
		summary.SmartQueue = d.smartQueueWithStats(stats, yc, now)
		summary.UpcomingExams = d.FilterExams("", true, now)
		summary.Conflicts = d.ScheduleConflicts()
		summary.Overloads = d.OverloadedDays(now)
		summary.TodayLessons = d.EffectiveLessonsForDateInYear(year, now)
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
		summary.Workload = d.AnalyzeWorkload(period, includeDrafts, now)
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
		if st.PersonalGoal100 >= spec.MinGoal100 && !st.GoalMet {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
			continue
		}
		if st.Tier == 2 && len(st.Targets) > 2 && st.Targets[2].NeedTop > 0 && st.Targets[2].NeedTop <= 2 {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
		}
	}
	return summary
}
