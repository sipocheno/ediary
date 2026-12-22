package domain

import "time"

const (
	LiveLessonNone     = ""
	LiveLessonInClass  = "in_class"
	LiveLessonBreak    = "break"
	LiveLessonUpcoming = "upcoming"

	// DefaultScheduleGapMinMinutes separates free windows from regular 10–15 min breaks.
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
// Optional Category is applied when the subject uses SyllabusModeCategories.
type SimulatedGrade struct {
	Value100 int     `json:"value_100"`
	Weight   float64 `json:"weight"`
	Category string  `json:"category,omitempty"`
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

// CategoryStat aggregates weighted grades by work category.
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
// dropped lowest grades, uncategorized rubric grades, 30-day drift, anomalies, goal progress, credits, and targets.
type SubjectStat struct {
	SubjectID          int                 `json:"subject_id,omitempty"`
	Subject            string              `json:"subject"`
	Count              int                 `json:"count"`
	DroppedCount       int                 `json:"dropped_count,omitempty"`
	UncategorizedCount int                 `json:"uncategorized_count,omitempty"`
	SyllabusMode       string              `json:"syllabus_mode,omitempty"`
	RubricApplied      bool                `json:"rubric_applied,omitempty"`
	CategoryWeights    map[string]float64  `json:"category_weights,omitempty"`
	RubricCats         []CategoryStat      `json:"rubric_cats,omitempty"`
	WeightedSum        int64               `json:"weighted_sum_10000"`
	TotalWeight        int64               `json:"total_weight_100"`
	Average            float64             `json:"average"`
	AvgWeight          float64             `json:"avg_weight"`
	HeavyWeightPct     int                 `json:"heavy_weight_pct"`
	PeriodGrade100     int                 `json:"period_grade_100"`
	Tier               int                 `json:"tier"`
	PersonalGoal100    int                 `json:"personal_goal_100,omitempty"`
	Credits            float64             `json:"credits,omitempty"`
	GoalMet            bool                `json:"goal_met,omitempty"`
	GoalNeedTop        int                 `json:"goal_need_top,omitempty"` // 0 = met/unset, >0 = top marks needed, -1 = unreachable
	Min100             int                 `json:"min_100"`
	Max100             int                 `json:"max_100"`
	Trend100           []int               `json:"trend_100"`
	Targets            []TargetRequirement `json:"targets"`
	HasDrift           bool                `json:"has_drift,omitempty"`
	Recent30dAvg       float64             `json:"recent_30d_avg,omitempty"`
	PriorAvg           float64             `json:"prior_avg,omitempty"`
	Drift30d           float64             `json:"drift_30d,omitempty"`
	Anomalies          []GradeAnomaly      `json:"anomalies,omitempty"`
	Frozen             bool                `json:"frozen,omitempty"`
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

// AnnualSubjectRow summarizes all active periods (2, 3, or 4) and separated annual averages.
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

// WeeklyReviewSubjectDelta summarizes one subject's grades earned over the last 7 days vs prior average.
type WeeklyReviewSubjectDelta struct {
	Subject    string  `json:"subject"`
	Count      int     `json:"count"`
	WeekAvg    float64 `json:"week_avg"`
	OverallAvg float64 `json:"overall_avg"`
	Delta      float64 `json:"delta"`
	HasPrior   bool    `json:"has_prior"`
	Tier       int     `json:"tier"`
}

// WeeklyReviewPriority identifies the top subject to prioritize in the upcoming week.
type WeeklyReviewPriority struct {
	Subject    string   `json:"subject"`
	Average    float64  `json:"average"`
	Tier       int      `json:"tier"`
	UpcomingHW int      `json:"upcoming_hw"`
	UpcomingEx int      `json:"upcoming_exams"`
	Reasons    []string `json:"reasons,omitempty"`
}

// WeeklyReviewReport aggregates a 7-day academic & productivity retrospective.
type WeeklyReviewReport struct {
	StartDate        string                     `json:"start_date"`
	EndDate          string                     `json:"end_date"`
	AcademicYear     string                     `json:"academic_year"`
	GradingScale     string                     `json:"grading_scale"`
	GradesCount      int                        `json:"grades_count"`
	GradesAvg        float64                    `json:"grades_avg"`
	OverallAvgBefore float64                    `json:"overall_avg_before"`
	OverallAvgNow    float64                    `json:"overall_avg_now"`
	OverallDelta     float64                    `json:"overall_delta"`
	HasPriorOverall  bool                       `json:"has_prior_overall"`
	OverallTier      int                        `json:"overall_tier"`
	RecentGrades     []Grade                    `json:"recent_grades,omitempty"`
	SubjectDeltas    []WeeklyReviewSubjectDelta `json:"subject_deltas,omitempty"`
	CompletedHWCount int                        `json:"completed_hw_count"`
	ActiveHWCount    int                        `json:"active_hw_count"`
	OverdueHWCount   int                        `json:"overdue_hw_count"`
	FocusMinutes     int                        `json:"focus_minutes"`
	PrevFocusMinutes int                        `json:"prev_focus_minutes"`
	FocusDeltaMin    int                        `json:"focus_delta_min"`
	FocusSessions    int                        `json:"focus_sessions"`
	StreakDays       int                        `json:"streak_days"`
	FocusBySubject   []StudyStat                `json:"focus_by_subject,omitempty"`
	ReviewsCompleted int                        `json:"reviews_completed"`
	ReviewsDue       int                        `json:"reviews_due"`
	TopPriority      *WeeklyReviewPriority      `json:"top_priority,omitempty"`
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
