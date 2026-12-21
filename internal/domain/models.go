package domain

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// CurrentSchemaVersion identifies the clean v4.4.1 SQLite/JSON schema (user_version = 11).
	CurrentSchemaVersion = 11

	WeekdayCount   = 6 // Monday (0) through Saturday (5)
	MinWeight      = 0.1
	MaxWeight      = 10.0
	MinCredits     = 0.5
	MaxCredits     = 30.0
	TargetKindHW   = "hw"
	TargetKindExam = "exam"

	// Bi-weekly schedule parity constants.
	WeekAll  = 0 // Every week
	WeekOdd  = 1 // Odd ISO week (Numerator)
	WeekEven = 2 // Even ISO week (Denominator)

	// Academic period modes.
	PeriodModeQuarters   = "quarters"   // 4 quarters (Q1..Q4)
	PeriodModeTrimesters = "trimesters" // 3 trimesters (T1..T3)
	PeriodModeSemesters  = "semesters"  // 2 semesters (S1..S2)

	// Calculator weight scale profiles.
	WeightProfileSchool     = "school"
	WeightProfileUniversity = "university"
	WeightProfileFlat       = "flat"

	// Grade work categories with standard default weights.
	GradeCatNone      = ""
	GradeCatHW        = "hw"
	GradeCatClasswork = "classwork"
	GradeCatQuiz      = "quiz"
	GradeCatTest      = "test"
	GradeCatExam      = "exam"

	// Attendance / absence kinds (isolated from grade averages).
	AttendAbsent  = "absent"  // Unexcused absence (A)
	AttendExcused = "excused" // Excused absence (E)
	AttendSick    = "sick"    // Medical / sick leave (S)
	AttendLate    = "late"    // Tardiness (L)

	// Homework recurrence modes.
	RecurrenceNone     = ""
	RecurrenceWeekly   = "weekly"
	RecurrenceBiweekly = "biweekly"
	RecurrenceWeekdays = "weekdays"

	// AttendanceUnexcusedWarnThreshold triggers a warning when unexcused missed lessons reach this count.
	AttendanceUnexcusedWarnThreshold = 3

	// DefaultLessonDurationMin is used when a lesson's start time does not match any BellSlot.
	DefaultLessonDurationMin = 45

	// Default Pomodoro focus goals (minutes).
	DefaultFocusDailyGoalMin  = 60
	DefaultFocusWeeklyGoalMin = 300
)

// GradeSortMode determines the ordering of entries in the grades table.
type GradeSortMode int

const (
	SortByDateDesc GradeSortMode = iota
	SortBySubjectAsc
	SortByValueDesc
	SortByWeightDesc
)

func resolveNow(now time.Time) time.Time {
	if now.IsZero() {
		return time.Now()
	}
	return now
}

// NormalizeWeekParity ensures week parity is one of WeekAll (0), WeekOdd (1), or WeekEven (2).
func NormalizeWeekParity(p int) int {
	switch p {
	case WeekOdd, WeekEven:
		return p
	default:
		return WeekAll
	}
}

// CurrentWeekParity returns WeekOdd for odd ISO calendar weeks and WeekEven for even ISO weeks.
func CurrentWeekParity(t time.Time) int {
	_, isoWeek := resolveNow(t).In(time.Local).ISOWeek()
	if isoWeek%2 == 1 {
		return WeekOdd
	}
	return WeekEven
}

// NormalizePeriodMode validates the academic period mode (default: quarters).
func NormalizePeriodMode(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case PeriodModeTrimesters, "trimester", "3":
		return PeriodModeTrimesters
	case PeriodModeSemesters, "semester", "2":
		return PeriodModeSemesters
	default:
		return PeriodModeQuarters
	}
}

// NextPeriodMode cycles quarters -> trimesters -> semesters -> quarters.
func NextPeriodMode(cur string) string {
	switch NormalizePeriodMode(cur) {
	case PeriodModeQuarters:
		return PeriodModeTrimesters
	case PeriodModeTrimesters:
		return PeriodModeSemesters
	default:
		return PeriodModeQuarters
	}
}

// PrevPeriodMode cycles quarters -> semesters -> trimesters -> quarters.
func PrevPeriodMode(cur string) string {
	switch NormalizePeriodMode(cur) {
	case PeriodModeQuarters:
		return PeriodModeSemesters
	case PeriodModeSemesters:
		return PeriodModeTrimesters
	default:
		return PeriodModeQuarters
	}
}

// PeriodCount returns the number of academic periods per year (4, 3, or 2).
func PeriodCount(mode string) int {
	switch NormalizePeriodMode(mode) {
	case PeriodModeTrimesters:
		return 3
	case PeriodModeSemesters:
		return 2
	default:
		return 4
	}
}

// DefaultPeriod infers the active academic period index (1..PeriodCount) from a calendar date.
func DefaultPeriod(t time.Time, mode string) int {
	mo := resolveNow(t).In(time.Local).Month()
	switch NormalizePeriodMode(mode) {
	case PeriodModeTrimesters:
		switch mo {
		case time.September, time.October, time.November:
			return 1
		case time.December, time.January, time.February:
			return 2
		default:
			return 3
		}
	case PeriodModeSemesters:
		switch mo {
		case time.September, time.October, time.November, time.December:
			return 1
		default:
			return 2
		}
	default:
		switch mo {
		case time.September, time.October:
			return 1
		case time.November, time.December:
			return 2
		case time.January, time.February, time.March:
			return 3
		default:
			return 4
		}
	}
}

// DefaultAcademicYear returns the academic year label (e.g. "2026/2027") for timestamp t.
func DefaultAcademicYear(t time.Time) string {
	local := resolveNow(t).In(time.Local)
	y := local.Year()
	if local.Month() >= time.September {
		return fmt.Sprintf("%d/%d", y, y+1)
	}
	return fmt.Sprintf("%d/%d", y-1, y)
}

// NormalizeAcademicYear trims and canonicalizes an academic year string (e.g. "2026-2027" -> "2026/2027").
func NormalizeAcademicYear(raw string, fallback time.Time) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return DefaultAcademicYear(fallback)
	}
	return strings.ReplaceAll(s, "-", "/")
}

// NormalizeRecurrence maps EN/RU aliases to canonical homework recurrence modes.
func NormalizeRecurrence(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "weekly", "week", "1w", "w", "неделя", "еженедельно", "1н":
		return RecurrenceWeekly
	case "biweekly", "2w", "2weeks", "разв2недели", "2н", "2нед":
		return RecurrenceBiweekly
	case "weekdays", "weekday", "5d", "daily", "будни", "5д":
		return RecurrenceWeekdays
	default:
		return RecurrenceNone
	}
}

// NextRecurrenceDate computes the next future due date string (YYYY-MM-DD) for a recurring homework item.
// If the completed task was overdue, it advances by recurrence intervals until strictly after today.
func NextRecurrenceDate(dueStr, recurrence string, now time.Time) string {
	localNow := resolveNow(now).In(time.Local)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.Local)

	base, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(dueStr), time.Local)
	if err != nil {
		base = today
	}

	mode := NormalizeRecurrence(recurrence)
	if mode == RecurrenceNone {
		return base.Format("2006-01-02")
	}

	stepOnce := func(d time.Time) time.Time {
		switch mode {
		case RecurrenceWeekly:
			return d.AddDate(0, 0, 7)
		case RecurrenceBiweekly:
			return d.AddDate(0, 0, 14)
		case RecurrenceWeekdays:
			next := d.AddDate(0, 0, 1)
			for next.Weekday() == time.Saturday || next.Weekday() == time.Sunday {
				next = next.AddDate(0, 0, 1)
			}
			return next
		default:
			return d
		}
	}

	next := stepOnce(base)
	for !next.After(today) {
		next = stepOnce(next)
	}
	return next.Format("2006-01-02")
}

// NormalizeWeight clamps invalid weights to 1.0 and rounds to two decimal places.
func NormalizeWeight(w float64) float64 {
	if math.IsNaN(w) || math.IsInf(w, 0) || w < MinWeight || w > MaxWeight {
		return 1.0
	}
	return math.Round(w*100) / 100
}

// WeightHundredths converts a grade weight (e.g. 0.5 -> 50, 1.5 -> 150) for exact integer arithmetic.
func WeightHundredths(w float64) int {
	return int(math.Round(NormalizeWeight(w) * 100))
}

// FormatWeight renders a grade weight concisely (1.0 -> "1", 0.5 -> "0.5", 1.5 -> "1.5").
func FormatWeight(w float64) string {
	return strconv.FormatFloat(NormalizeWeight(w), 'f', -1, 64)
}

// NormalizeCredits validates optional subject credits (0 = unset, otherwise clamped to [MinCredits, MaxCredits]).
func NormalizeCredits(c float64) float64 {
	if math.IsNaN(c) || math.IsInf(c, 0) || c <= 0 {
		return 0
	}
	if c < MinCredits {
		c = MinCredits
	} else if c > MaxCredits {
		c = MaxCredits
	}
	return math.Round(c*100) / 100
}

// FormatCredits renders subject credits concisely (3.0 -> "3", 4.5 -> "4.5").
func FormatCredits(c float64) string {
	c = NormalizeCredits(c)
	if c <= 0 {
		return ""
	}
	return strconv.FormatFloat(c, 'f', -1, 64)
}

// NormalizeGradeCategory maps EN/RU aliases to canonical grade categories.
func NormalizeGradeCategory(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "hw", "homework", "home", "дз", "дом", "домашняя", "домашка", "домашнее задание":
		return GradeCatHW
	case "cw", "class", "classwork", "oral", "board", "урок", "ур", "класс", "ответ", "доска", "работа на уроке":
		return GradeCatClasswork
	case "quiz", "lab", "check", "сам", "самостоятельная", "проверочная", "лаб", "лабораторная", "самостоятельная работа":
		return GradeCatQuiz
	case "test", "unit", "control", "контр", "контрольная", "кр", "к/р", "диктант", "контрольная работа":
		return GradeCatTest
	case "exam", "final", "midterm", "project", "экз", "экзамен", "зачет", "зачёт", "итоговая", "проект":
		return GradeCatExam
	default:
		return GradeCatNone
	}
}

// DefaultWeightForCategory returns the recommended weight for a canonical category, or 0 if unset.
func DefaultWeightForCategory(cat string) float64 {
	switch NormalizeGradeCategory(cat) {
	case GradeCatHW:
		return 0.5
	case GradeCatClasswork:
		return 1.0
	case GradeCatQuiz:
		return 1.5
	case GradeCatTest:
		return 2.0
	case GradeCatExam:
		return 3.0
	default:
		return 0
	}
}

// NormalizeAttendanceKind maps EN/RU shortcuts to canonical attendance kinds (default: absent).
func NormalizeAttendanceKind(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "e", "excused", "exc", "valid", "у", "ув", "уваж", "уважительная":
		return AttendExcused
	case "s", "sick", "ill", "med", "medical", "б", "бол", "болезнь", "справка":
		return AttendSick
	case "l", "late", "tardy", "о", "опозд", "опоздание":
		return AttendLate
	default:
		return AttendAbsent
	}
}

// ParseAttendanceKind parses an explicit attendance kind token and reports whether it was recognized.
func ParseAttendanceKind(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "a", "absent", "unexcused", "skip", "н", "неув", "прогул":
		return AttendAbsent, true
	case "e", "excused", "exc", "valid", "у", "ув", "уваж", "уважительная":
		return AttendExcused, true
	case "s", "sick", "ill", "med", "medical", "б", "бол", "болезнь", "справка":
		return AttendSick, true
	case "l", "late", "tardy", "о", "опозд", "опоздание":
		return AttendLate, true
	default:
		return "", false
	}
}

// NextAttendanceKind cycles attendance status: absent -> excused -> sick -> late -> absent.
func NextAttendanceKind(kind string) string {
	switch NormalizeAttendanceKind(kind) {
	case AttendAbsent:
		return AttendExcused
	case AttendExcused:
		return AttendSick
	case AttendSick:
		return AttendLate
	default:
		return AttendAbsent
	}
}

// NextWeightProfile cycles forward through School -> University -> Flat weight preset scales.
func NextWeightProfile(cur string) string {
	switch strings.ToLower(strings.TrimSpace(cur)) {
	case WeightProfileSchool:
		return WeightProfileUniversity
	case WeightProfileUniversity:
		return WeightProfileFlat
	default:
		return WeightProfileSchool
	}
}

// PrevWeightProfile cycles backward through School -> Flat -> University -> School.
func PrevWeightProfile(cur string) string {
	switch strings.ToLower(strings.TrimSpace(cur)) {
	case WeightProfileSchool:
		return WeightProfileFlat
	case WeightProfileFlat:
		return WeightProfileUniversity
	default:
		return WeightProfileSchool
	}
}

// BellSlot maps a lesson number to its exact start and end times (HH:MM).
type BellSlot struct {
	LessonNumber int    `json:"lesson_number"`
	StartTime    string `json:"start_time"` // HH:MM
	EndTime      string `json:"end_time"`   // HH:MM
}

// DefaultBellSchedule returns a standard 7-lesson school bell schedule.
func DefaultBellSchedule() []BellSlot {
	return []BellSlot{
		{LessonNumber: 1, StartTime: "08:30", EndTime: "09:15"},
		{LessonNumber: 2, StartTime: "09:25", EndTime: "10:10"},
		{LessonNumber: 3, StartTime: "10:25", EndTime: "11:10"},
		{LessonNumber: 4, StartTime: "11:25", EndTime: "12:10"},
		{LessonNumber: 5, StartTime: "12:25", EndTime: "13:10"},
		{LessonNumber: 6, StartTime: "13:20", EndTime: "14:05"},
		{LessonNumber: 7, StartTime: "14:15", EndTime: "15:00"},
	}
}

// TimerState persists a running or paused Pomodoro timer across application restarts.
type TimerState struct {
	Running      bool      `json:"running"`
	OnBreak      bool      `json:"on_break"`
	PresetIdx    int       `json:"preset_idx"`
	RemainingSec int       `json:"remaining_sec"`
	Deadline     time.Time `json:"deadline,omitzero"`
	Subject      string    `json:"subject,omitempty"`
	TargetKind   string    `json:"target_kind,omitempty"`
	TargetID     int       `json:"target_id,omitempty"`
	TargetTitle  string    `json:"target_title,omitempty"`
}

// YearConfig owns the grading scale, period mode, thresholds, and period weights for one academic year
// so switching scales or years never corrupts historical academic years.
type YearConfig struct {
	Year          string     `json:"year"`
	GradingScale  string     `json:"grading_scale"`            // "5", "10", "12", "100", "gpa4"
	PeriodMode    string     `json:"period_mode"`              // "quarters", "trimesters", "semesters"
	Thresholds    [3]float64 `json:"thresholds"`               // [0]=Pass, [1]=Good, [2]=Excellent
	PeriodWeights [4]float64 `json:"period_weights,omitempty"` // relative weight of each period (default 1.0)
}

// DefaultYearConfig builds a canonical 5-point / 4-quarter YearConfig for year.
func DefaultYearConfig(year string) YearConfig {
	return YearConfig{
		Year:          year,
		GradingScale:  Scale5,
		PeriodMode:    PeriodModeQuarters,
		Thresholds:    GetScaleSpec(Scale5).DefaultThresholds,
		PeriodWeights: [4]float64{1, 1, 1, 1},
	}
}

func (y YearConfig) ScaleSpec() ScaleSpec {
	return GetScaleSpec(y.GradingScale)
}

func (y YearConfig) PeriodCount() int {
	return PeriodCount(y.PeriodMode)
}

// PeriodWeight returns the normalized relative weight of period (1..4).
func (y YearConfig) PeriodWeight(period int) float64 {
	if period < 1 || period > 4 {
		return 1.0
	}
	return NormalizeWeight(y.PeriodWeights[period-1])
}

// HasCustomPeriodWeights reports whether any active period has a weight != 1.0.
func (y YearConfig) HasCustomPeriodWeights() bool {
	for i := range y.PeriodCount() {
		if NormalizeWeight(y.PeriodWeights[i]) != 1.0 {
			return true
		}
	}
	return false
}

// ApplyGradingScale switches this year's grading scale and resets its thresholds to canonical defaults.
func (y *YearConfig) ApplyGradingScale(scale string) {
	y.GradingScale = NormalizeGradingScale(scale)
	y.Thresholds = GetScaleSpec(y.GradingScale).DefaultThresholds
}

// ThresholdHundredths converts tier threshold (1=Pass, 2=Good, 3=Excellent) to exact integer hundredths.
func (y YearConfig) ThresholdHundredths(tier int) int {
	if tier < 1 || tier > 3 {
		return 0
	}
	return int(math.Round(y.Thresholds[tier-1] * 100))
}

// GoalThresholdHundredths returns the exact hundredths threshold required for PeriodGrade >= goal.
func (y YearConfig) GoalThresholdHundredths(goal int) int {
	switch NormalizeGradingScale(y.GradingScale) {
	case Scale5:
		switch goal {
		case 5:
			return y.ThresholdHundredths(3)
		case 4:
			return y.ThresholdHundredths(2)
		case 3:
			return y.ThresholdHundredths(1)
		default:
			return goal * 100
		}
	case ScaleGPA4:
		switch goal {
		case 4:
			return y.ThresholdHundredths(3)
		case 3:
			return y.ThresholdHundredths(2)
		case 2:
			return y.ThresholdHundredths(1)
		case 1:
			return 50
		default:
			return goal * 100
		}
	default:
		return max(0, goal*100-50)
	}
}

// ValidThresholds reports whether Thresholds satisfy strict ascending order inside the scale bounds.
func (y YearConfig) ValidThresholds() bool {
	spec := GetScaleSpec(y.GradingScale)
	t := y.Thresholds
	for _, v := range t {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return t[0] > float64(spec.Min) && t[0] < t[1] && t[1] < t[2] && t[2] <= float64(spec.Max)
}

// TierSpecs returns the 3 target threshold specifications used by the calculator and scenarios solver.
func (y YearConfig) TierSpecs() [3]TierSpec {
	spec := y.ScaleSpec()
	return [3]TierSpec{
		{
			Tier:       1,
			TargetMark: spec.TargetMarks[0],
			Threshold:  y.Thresholds[0],
			Options:    []int{spec.QuickMarks[3], spec.QuickMarks[2], spec.QuickMarks[1]},
			MarginMark: spec.MarginMarks[0],
		},
		{
			Tier:       2,
			TargetMark: spec.TargetMarks[1],
			Threshold:  y.Thresholds[1],
			Options:    []int{spec.QuickMarks[3], spec.QuickMarks[2]},
			MarginMark: spec.MarginMarks[1],
		},
		{
			Tier:       3,
			TargetMark: spec.TargetMarks[2],
			Threshold:  y.Thresholds[2],
			Options:    []int{spec.QuickMarks[3]},
			MarginMark: spec.MarginMarks[2],
		},
	}
}

// Normalize enforces valid invariants for one YearConfig.
func (y *YearConfig) Normalize(fallback time.Time) {
	y.Year = NormalizeAcademicYear(y.Year, fallback)
	y.GradingScale = NormalizeGradingScale(y.GradingScale)
	y.PeriodMode = NormalizePeriodMode(y.PeriodMode)
	for i := range y.Thresholds {
		if !math.IsNaN(y.Thresholds[i]) && !math.IsInf(y.Thresholds[i], 0) {
			y.Thresholds[i] = math.Round(y.Thresholds[i]*100) / 100
		}
	}
	if !y.ValidThresholds() {
		y.Thresholds = GetScaleSpec(y.GradingScale).DefaultThresholds
	}
	for i := range y.PeriodWeights {
		y.PeriodWeights[i] = NormalizeWeight(y.PeriodWeights[i])
	}
}

// Settings stores global application preferences independent of per-year grading rules.
type Settings struct {
	Language           string `json:"language"`              // "en" or "ru"
	Theme              string `json:"theme"`                 // built-in or custom theme name
	ActiveYear         string `json:"active_year"`           // currently viewed academic year
	PrimaryYear        string `json:"primary_year"`          // current operational year owning live HW/exams/schedule
	WeightProfile      string `json:"weight_profile"`        // "school", "university", "flat"
	LessonDurationMin  int    `json:"lesson_duration_min"`   // 15..180, default 45
	Notifications      bool   `json:"notifications"`         // true = OS Pomodoro alerts enabled
	FocusDailyGoalMin  int    `json:"focus_daily_goal_min"`  // 0 = disabled, default 60
	FocusWeeklyGoalMin int    `json:"focus_weekly_goal_min"` // 0 = disabled, default 300
}

// DefaultSettings returns default v4.4.1 global settings.
func DefaultSettings(now time.Time) Settings {
	year := DefaultAcademicYear(now)
	return Settings{
		Language:           "en",
		Theme:              "auto",
		ActiveYear:         year,
		PrimaryYear:        year,
		WeightProfile:      WeightProfileSchool,
		LessonDurationMin:  DefaultLessonDurationMin,
		Notifications:      true,
		FocusDailyGoalMin:  DefaultFocusDailyGoalMin,
		FocusWeeklyGoalMin: DefaultFocusWeeklyGoalMin,
	}
}

// WeightPresets returns the active weight scale values for the calculator and scenarios solver.
func (s Settings) WeightPresets() []float64 {
	switch s.WeightProfile {
	case WeightProfileUniversity:
		return []float64{1.0, 2.0, 3.0, 4.0, 5.0}
	case WeightProfileFlat:
		return []float64{1.0}
	default:
		return []float64{0.5, 1.0, 1.5, 2.0, 3.0}
	}
}

// Normalize enforces valid invariants across global settings fields.
func (s *Settings) Normalize(now time.Time) {
	switch strings.ToLower(strings.TrimSpace(s.Language)) {
	case "ru":
		s.Language = "ru"
	default:
		s.Language = "en"
	}

	if strings.TrimSpace(s.Theme) == "" {
		s.Theme = "auto"
	} else {
		s.Theme = strings.TrimSpace(s.Theme)
	}

	s.ActiveYear = NormalizeAcademicYear(s.ActiveYear, now)
	if strings.TrimSpace(s.PrimaryYear) == "" {
		s.PrimaryYear = s.ActiveYear
	} else {
		s.PrimaryYear = NormalizeAcademicYear(s.PrimaryYear, now)
	}

	switch strings.ToLower(strings.TrimSpace(s.WeightProfile)) {
	case WeightProfileUniversity:
		s.WeightProfile = WeightProfileUniversity
	case WeightProfileFlat:
		s.WeightProfile = WeightProfileFlat
	default:
		s.WeightProfile = WeightProfileSchool
	}

	if s.LessonDurationMin < 15 || s.LessonDurationMin > 180 {
		s.LessonDurationMin = DefaultLessonDurationMin
	}
	if s.FocusDailyGoalMin < 0 || s.FocusDailyGoalMin > 1440 {
		s.FocusDailyGoalMin = DefaultFocusDailyGoalMin
	}
	if s.FocusWeeklyGoalMin < 0 || s.FocusWeeklyGoalMin > 10080 {
		s.FocusWeeklyGoalMin = DefaultFocusWeeklyGoalMin
	}
}

// DaysUntilDue returns calendar days from now (evaluated in local timezone) until dueStr (YYYY-MM-DD).
func DaysUntilDue(dueStr string, now time.Time) (int, bool) {
	due, err := time.Parse("2006-01-02", dueStr)
	if err != nil {
		return 0, false
	}
	localNow := resolveNow(now).In(time.Local)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.UTC)
	dueUTC := time.Date(due.Year(), due.Month(), due.Day(), 0, 0, 0, 0, time.UTC)
	return int(dueUTC.Sub(today).Hours() / 24), true
}

// Grade represents a single numeric weighted academic mark scoped to an academic year and period.
type Grade struct {
	ID           int       `json:"id"`
	AcademicYear string    `json:"academic_year"`
	Subject      string    `json:"subject"`
	Value        int       `json:"value"`
	Weight       float64   `json:"weight"` // 0.1..10.0
	Period       int       `json:"period"` // 1..PeriodCount
	Category     string    `json:"category,omitempty"`
	Comment      string    `json:"comment,omitempty"`
	Draft        bool      `json:"draft,omitempty"`
	Date         time.Time `json:"date"`
}

// GradeInput carries parameters for adding or updating a Grade without telescopic method overloads.
type GradeInput struct {
	AcademicYear string // optional; defaults to active year
	Subject      string
	Value        int
	Weight       float64
	Period       int
	Category     string
	Comment      string
	Draft        bool
	Date         time.Time
}

// Remark represents a teacher remark (!) stored separately from grades so it never affects averages.
type Remark struct {
	ID           int       `json:"id"`
	AcademicYear string    `json:"academic_year"`
	Subject      string    `json:"subject"`
	Period       int       `json:"period"`
	Text         string    `json:"text"`
	Resolved     bool      `json:"resolved,omitempty"`
	Date         time.Time `json:"date"`
}

// RemarkInput carries parameters for adding or updating a Remark.
type RemarkInput struct {
	AcademicYear string // optional; defaults to active year
	Subject      string
	Period       int
	Text         string
	Resolved     bool
	Date         time.Time
}

// Attendance represents an absence or tardiness record stored separately from grades.
type Attendance struct {
	ID           int       `json:"id"`
	AcademicYear string    `json:"academic_year"`
	Subject      string    `json:"subject"`
	Period       int       `json:"period"`
	Kind         string    `json:"kind"`    // "absent", "excused", "sick", "late"
	Lessons      int       `json:"lessons"` // 1..10
	Reason       string    `json:"reason,omitempty"`
	Date         time.Time `json:"date"`
}

// AttendanceInput carries parameters for adding or updating an Attendance record.
type AttendanceInput struct {
	AcademicYear string // optional; defaults to active year
	Subject      string
	Period       int
	Kind         string
	Lessons      int
	Reason       string
	Date         time.Time
}

// GradeListEntry is a unified display item for the Grades tab (either a numeric Grade or a Remark !).
type GradeListEntry struct {
	IsRemark bool
	Grade    Grade
	Remark   Remark
}

func (e GradeListEntry) ID() int {
	if e.IsRemark {
		return e.Remark.ID
	}
	return e.Grade.ID
}

func (e GradeListEntry) Subject() string {
	if e.IsRemark {
		return e.Remark.Subject
	}
	return e.Grade.Subject
}

func (e GradeListEntry) Period() int {
	if e.IsRemark {
		return e.Remark.Period
	}
	return e.Grade.Period
}

func (e GradeListEntry) Date() time.Time {
	if e.IsRemark {
		return e.Remark.Date
	}
	return e.Grade.Date
}

func (e GradeListEntry) Comment() string {
	if e.IsRemark {
		return e.Remark.Text
	}
	return e.Grade.Comment
}

// Subtask represents a single checklist item inside a Homework assignment.
type Subtask struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

// Homework represents an assignment with due date, priority, optional recurrence, and subtask checklist.
type Homework struct {
	ID         int       `json:"id"`
	Subject    string    `json:"subject"`
	Task       string    `json:"task"`
	DueDate    string    `json:"due_date"` // YYYY-MM-DD
	Priority   bool      `json:"priority"`
	Done       bool      `json:"done"`
	Recurrence string    `json:"recurrence,omitempty"` // "", "weekly", "biweekly", "weekdays"
	Subtasks   []Subtask `json:"subtasks,omitempty"`
	Created    time.Time `json:"created"`
}

// HomeworkInput carries parameters for adding or updating a Homework item.
type HomeworkInput struct {
	Subject    string
	Task       string
	DueDate    string
	Priority   bool
	Recurrence string
}

// SubtaskProgress returns the number of completed subtasks and total subtasks.
func (h Homework) SubtaskProgress() (done, total int) {
	total = len(h.Subtasks)
	for _, st := range h.Subtasks {
		if st.Done {
			done++
		}
	}
	return done, total
}

// Exam represents an upcoming test, quiz, or exam with a countdown.
type Exam struct {
	ID       int       `json:"id"`
	Subject  string    `json:"subject"`
	Title    string    `json:"title"`
	Kind     string    `json:"kind"`
	Date     string    `json:"date"` // YYYY-MM-DD
	Room     string    `json:"room,omitempty"`
	Notes    string    `json:"notes,omitempty"`
	Prepared bool      `json:"prepared"`
	Created  time.Time `json:"created"`
}

// ExamInput carries parameters for adding or updating an Exam.
type ExamInput struct {
	Subject string
	Title   string
	Kind    string
	Date    string
	Room    string
	Notes   string
}

// Lesson represents a weekly or bi-weekly class slot (0=every week, 1=odd/numerator, 2=even/denominator).
type Lesson struct {
	ID         int    `json:"id"`
	Day        int    `json:"day"`        // 0=Mon .. 5=Sat
	StartTime  string `json:"start_time"` // HH:MM
	Subject    string `json:"subject"`
	Room       string `json:"room,omitempty"`
	WeekParity int    `json:"week_parity,omitempty"` // 0=all, 1=odd, 2=even
}

// LessonInput carries parameters for adding or updating a Lesson.
type LessonInput struct {
	Day        int
	StartTime  string
	Subject    string
	Room       string
	WeekParity int
}

// SubjectNote stores teacher info, personal target grade (0 = unset), optional ECTS/credits (0 = unset),
// and notes scoped to an academic year.
type SubjectNote struct {
	AcademicYear string    `json:"academic_year"`
	Subject      string    `json:"subject"`
	Teacher      string    `json:"teacher,omitempty"`
	Notes        string    `json:"notes,omitempty"`
	TargetGrade  int       `json:"target_grade,omitempty"`
	Credits      float64   `json:"credits,omitempty"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// StudySession records a completed Pomodoro or manual study block, optionally linked to a HW or Exam.
// An empty Subject represents general (non-subject-specific) study.
type StudySession struct {
	ID          int       `json:"id"`
	Subject     string    `json:"subject"`
	Minutes     int       `json:"minutes"`
	Notes       string    `json:"notes,omitempty"`
	TargetKind  string    `json:"target_kind,omitempty"`
	TargetID    int       `json:"target_id,omitempty"`
	TargetTitle string    `json:"target_title,omitempty"`
	CompletedAt time.Time `json:"completed_at"`
}

// StudySessionInput carries parameters for recording or updating a study session.
type StudySessionInput struct {
	Subject     string
	Minutes     int
	Notes       string
	TargetKind  string
	TargetID    int
	TargetTitle string
	CompletedAt time.Time
}

// PeriodSnapshotSubject stores frozen per-subject stats captured at the end of an academic period.
type PeriodSnapshotSubject struct {
	Subject     string  `json:"subject"`
	Count       int     `json:"count"`
	WeightedSum int     `json:"weighted_sum_100"`
	TotalWeight int     `json:"total_weight_100"`
	Average     float64 `json:"average"`
	PeriodGrade int     `json:"period_grade"`
}

// PeriodSnapshot archives a closed academic period together with its grading scale, thresholds,
// and grade distribution buckets so retroactive edits or later scale changes never alter historical results.
type PeriodSnapshot struct {
	AcademicYear string                  `json:"academic_year"`
	Period       int                     `json:"period"`
	GradingScale string                  `json:"grading_scale"`
	Thresholds   [3]float64              `json:"thresholds"`
	FrozenAt     time.Time               `json:"frozen_at"`
	OverallAvg   float64                 `json:"overall_avg"`
	Subjects     []PeriodSnapshotSubject `json:"subjects"`
	Buckets      []GradeBucket           `json:"buckets,omitempty"`
}

// YearConfig reconstructs the exact grading scale and thresholds captured when the period was frozen.
func (s PeriodSnapshot) YearConfig(fallback YearConfig) YearConfig {
	scale := s.GradingScale
	if strings.TrimSpace(scale) == "" {
		scale = fallback.GradingScale
	}
	yc := YearConfig{
		Year:          s.AcademicYear,
		GradingScale:  NormalizeGradingScale(scale),
		PeriodMode:    NormalizePeriodMode(fallback.PeriodMode),
		Thresholds:    s.Thresholds,
		PeriodWeights: fallback.PeriodWeights,
	}
	if !yc.ValidThresholds() {
		if fallback.GradingScale == yc.GradingScale && fallback.ValidThresholds() {
			yc.Thresholds = fallback.Thresholds
		} else {
			yc.Thresholds = GetScaleSpec(yc.GradingScale).DefaultThresholds
		}
	}
	return yc
}

type idCounters struct {
	grade      int
	remark     int
	attendance int
	hw         int
	lesson     int
	exam       int
	session    int
}

// Diary is the root aggregate holding all user records, per-year configs, bells, snapshots, timer, and settings.
type Diary struct {
	SchemaVersion   int              `json:"schema_version"`
	Owner           string           `json:"owner"`
	Settings        Settings         `json:"settings"`
	ActiveTimer     *TimerState      `json:"active_timer,omitempty"`
	Years           []YearConfig     `json:"years"`
	UpdatedAt       time.Time        `json:"updated_at"`
	Grades          []Grade          `json:"grades"`
	Remarks         []Remark         `json:"remarks,omitempty"`
	Attendance      []Attendance     `json:"attendance,omitempty"`
	Homeworks       []Homework       `json:"homeworks"`
	Schedule        []Lesson         `json:"schedule"`
	BellSchedule    []BellSlot       `json:"bell_schedule,omitempty"`
	Exams           []Exam           `json:"exams"`
	Notes           []SubjectNote    `json:"subject_notes,omitempty"`
	StudySessions   []StudySession   `json:"study_sessions,omitempty"`
	PeriodSnapshots []PeriodSnapshot `json:"period_snapshots,omitempty"`

	ids idCounters
}

// NewEmptyDiary creates a clean personal diary initialized with the user's chosen settings and default bells.
func NewEmptyDiary(owner string, cfg Settings, yc YearConfig, now time.Time) *Diary {
	now = resolveNow(now)
	cfg.Normalize(now)
	if strings.TrimSpace(yc.Year) == "" {
		yc.Year = cfg.ActiveYear
	}
	yc.Normalize(now)
	cfg.ActiveYear = yc.Year
	cfg.PrimaryYear = yc.Year

	owner = strings.TrimSpace(owner)
	if owner == "" {
		if cfg.Language == "ru" {
			owner = "Ученик"
		} else {
			owner = "Student"
		}
	}
	d := &Diary{
		SchemaVersion: CurrentSchemaVersion,
		Owner:         owner,
		Settings:      cfg,
		Years:         []YearConfig{yc},
		UpdatedAt:     now,
		BellSchedule:  DefaultBellSchedule(),
	}
	d.Normalize(now)
	return d
}

// NewDemoDiary creates a starter v4.4.1 dataset localized to lang ("en" default or "ru").
func NewDemoDiary(lang string, now time.Time) *Diary {
	now = resolveNow(now)
	cfg := DefaultSettings(now)
	cfg.Language = lang
	cfg.ActiveYear = DefaultAcademicYear(now)
	cfg.PrimaryYear = cfg.ActiveYear
	cfg.Normalize(now)

	year := cfg.ActiveYear
	prevYear := DefaultAcademicYear(now.AddDate(-1, 0, 0))
	ycCur := DefaultYearConfig(year)
	ycPrev := DefaultYearConfig(prevYear)
	p := DefaultPeriod(now, ycCur.PeriodMode)
	prevP := max(1, p-1)

	var d *Diary
	if cfg.Language == "ru" {
		d = &Diary{
			SchemaVersion: CurrentSchemaVersion,
			Owner:         "Ученик",
			Settings:      cfg,
			Years:         []YearConfig{ycPrev, ycCur},
			UpdatedAt:     now,
			BellSchedule:  DefaultBellSchedule(),
			Grades: []Grade{
				{ID: 1, AcademicYear: year, Subject: "Математика", Value: 5, Weight: 1, Period: prevP, Category: GradeCatClasswork, Comment: "Входная работа", Date: now.AddDate(0, 0, -44)},
				{ID: 2, AcademicYear: year, Subject: "Математика", Value: 4, Weight: 0.5, Period: p, Category: GradeCatHW, Comment: "Домашняя работа", Date: now.AddDate(0, 0, -24)},
				{ID: 3, AcademicYear: year, Subject: "Математика", Value: 4, Weight: 1, Period: p, Category: GradeCatQuiz, Comment: "Самостоятельная", Date: now.AddDate(0, 0, -17)},
				{ID: 4, AcademicYear: year, Subject: "Математика", Value: 5, Weight: 2, Period: p, Category: GradeCatTest, Comment: "Контрольная работа", Date: now.AddDate(0, 0, -9)},
				{ID: 5, AcademicYear: year, Subject: "Математика", Value: 5, Weight: 1, Period: p, Category: GradeCatClasswork, Comment: "Ответ у доски", Date: now.AddDate(0, 0, -1)},
				{ID: 6, AcademicYear: year, Subject: "Информатика", Value: 4, Weight: 1, Period: p, Category: GradeCatQuiz, Comment: "Алгоритмы", Date: now.AddDate(0, 0, -19)},
				{ID: 7, AcademicYear: year, Subject: "Информатика", Value: 5, Weight: 2, Period: p, Category: GradeCatTest, Comment: "Практика по Go", Date: now.AddDate(0, 0, -4)},
				{ID: 8, AcademicYear: year, Subject: "Физика", Value: 5, Weight: 1, Period: prevP, Category: GradeCatClasswork, Comment: "Механика", Date: now.AddDate(0, 0, -41)},
				{ID: 9, AcademicYear: year, Subject: "Физика", Value: 3, Weight: 1.5, Period: p, Category: GradeCatQuiz, Comment: "Проверочная", Date: now.AddDate(0, 0, -15)},
				{ID: 10, AcademicYear: year, Subject: "Физика", Value: 4, Weight: 1, Period: p, Category: GradeCatClasswork, Comment: "Лабораторная", Date: now.AddDate(0, 0, -7)},
				{ID: 11, AcademicYear: year, Subject: "Физика", Value: 5, Weight: 2, Period: p, Category: GradeCatExam, Comment: "Прогноз за зачет", Draft: true, Date: now},
				{ID: 12, AcademicYear: year, Subject: "Русский язык", Value: 5, Weight: 1, Period: prevP, Category: GradeCatClasswork, Comment: "Изложение", Date: now.AddDate(0, 0, -38)},
				{ID: 13, AcademicYear: year, Subject: "Русский язык", Value: 3, Weight: 2, Period: p, Category: GradeCatTest, Comment: "Диктант", Date: now.AddDate(0, 0, -10)},
				{ID: 14, AcademicYear: prevYear, Subject: "Математика", Value: 5, Weight: 2, Period: 4, Category: GradeCatExam, Comment: "Итоговая за год", Date: now.AddDate(-1, 0, 0)},
				{ID: 15, AcademicYear: prevYear, Subject: "Физика", Value: 4, Weight: 2, Period: 4, Category: GradeCatTest, Comment: "Годовая контрольная", Date: now.AddDate(-1, 0, 0)},
			},
			Remarks: []Remark{
				{ID: 1, AcademicYear: year, Subject: "Физика", Period: p, Text: "Забыл тетрадь для лабораторных работ, принести на следующий урок", Date: now.AddDate(0, 0, -2)},
			},
			Attendance: []Attendance{
				{ID: 1, AcademicYear: year, Subject: "Физика", Period: p, Kind: AttendSick, Lessons: 2, Reason: "ОРВИ (справка)", Date: now.AddDate(0, 0, -11)},
				{ID: 2, AcademicYear: year, Subject: "История", Period: p, Kind: AttendLate, Lessons: 1, Reason: "Опоздание на 10 мин", Date: now.AddDate(0, 0, -3)},
			},
			Homeworks: []Homework{
				{
					ID: 1, Subject: "Математика", Task: "Решить задачи №12–18", DueDate: now.Format("2006-01-02"), Priority: true, Done: false, Recurrence: RecurrenceWeekly,
					Subtasks: []Subtask{
						{ID: 1, Title: "Номера 12–14", Done: true},
						{ID: 2, Title: "Номера 15–18", Done: false},
					},
					Created: now,
				},
				{ID: 2, Subject: "Информатика", Task: "Проверить релиз ediary v4.4.1", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false, Created: now},
				{ID: 3, Subject: "История", Task: "Конспект §14", DueDate: now.AddDate(0, 0, -1).Format("2006-01-02"), Priority: false, Done: true, Created: now},
			},
			Schedule: []Lesson{
				{ID: 1, Day: 0, StartTime: "08:30", Subject: "Математика", Room: "304", WeekParity: WeekAll},
				{ID: 2, Day: 0, StartTime: "09:25", Subject: "Физика", Room: "212", WeekParity: WeekAll},
				{ID: 3, Day: 0, StartTime: "10:25", Subject: "Информатика", Room: "401", WeekParity: WeekOdd},
				{ID: 13, Day: 0, StartTime: "10:25", Subject: "Физика (практикум)", Room: "214", WeekParity: WeekEven},
				{ID: 4, Day: 1, StartTime: "08:30", Subject: "Русский язык", Room: "108"},
				{ID: 5, Day: 1, StartTime: "09:25", Subject: "Математика", Room: "304"},
				{ID: 6, Day: 2, StartTime: "08:30", Subject: "Физика", Room: "212"},
				{ID: 7, Day: 2, StartTime: "09:25", Subject: "История", Room: "205"},
				{ID: 8, Day: 3, StartTime: "08:30", Subject: "Математика", Room: "304"},
				{ID: 9, Day: 3, StartTime: "09:25", Subject: "Информатика", Room: "401"},
				{ID: 10, Day: 4, StartTime: "08:30", Subject: "Русский язык", Room: "108"},
				{ID: 11, Day: 4, StartTime: "09:25", Subject: "Математика", Room: "304"},
				{ID: 12, Day: 4, StartTime: "10:25", Subject: "Информатика", Room: "401"},
			},
			Exams: []Exam{
				{ID: 1, Subject: "Математика", Title: "Тригонометрические уравнения", Kind: "Контрольная", Date: now.AddDate(0, 0, 2).Format("2006-01-02"), Room: "304", Notes: "Формулы двойного угла", Prepared: false, Created: now},
				{ID: 2, Subject: "Физика", Title: "Законы сохранения", Kind: "Зачет", Date: now.AddDate(0, 0, 6).Format("2006-01-02"), Room: "212", Notes: "Импульс и энергия", Prepared: true, Created: now},
				{ID: 3, Subject: "Информатика", Title: "Итоговая работа за период", Kind: "Экзамен", Date: now.AddDate(0, 0, 14).Format("2006-01-02"), Room: "401", Notes: "Графы и ДП", Prepared: false, Created: now},
			},
			Notes: []SubjectNote{
				{AcademicYear: year, Subject: "Математика", Teacher: "Иванова Е.В.", TargetGrade: 5, Notes: "Контрольные имеют вес ×2, домашние ×0.5", UpdatedAt: now},
				{AcademicYear: year, Subject: "Физика", Teacher: "Петров А.С.", TargetGrade: 5, Notes: "Добирать баллы на задачах и лабораторных", UpdatedAt: now},
			},
			StudySessions: []StudySession{
				{ID: 1, Subject: "Математика", Minutes: 20, Notes: "Повторение формул", CompletedAt: now.AddDate(0, 0, -64)},
				{ID: 2, Subject: "Информатика", Minutes: 50, Notes: "Сортировки", CompletedAt: now.AddDate(0, 0, -57)},
				{ID: 3, Subject: "Физика", Minutes: 75, Notes: "Кинематика", CompletedAt: now.AddDate(0, 0, -49)},
				{ID: 4, Subject: "Математика", Minutes: 125, Notes: "Пробная контрольная", CompletedAt: now.AddDate(0, 0, -42)},
				{ID: 5, Subject: "Русский язык", Minutes: 15, Notes: "Орфография", CompletedAt: now.AddDate(0, 0, -36)},
				{ID: 6, Subject: "Информатика", Minutes: 50, Notes: "Деревья и кучи", CompletedAt: now.AddDate(0, 0, -29)},
				{ID: 7, Subject: "Математика", Minutes: 90, Notes: "Логарифмы", CompletedAt: now.AddDate(0, 0, -21)},
				{ID: 8, Subject: "Физика", Minutes: 45, Notes: "Динамика", CompletedAt: now.AddDate(0, 0, -14)},
				{ID: 9, Subject: "Информатика", Minutes: 130, Notes: "Разбор олимпиадных задач", CompletedAt: now.AddDate(0, 0, -9)},
				{ID: 10, Subject: "Математика", Minutes: 50, Notes: "Уравнения", CompletedAt: now.AddDate(0, 0, -5)},
				{ID: 11, Subject: "Физика", Minutes: 25, Notes: "Задачи", CompletedAt: now.AddDate(0, 0, -2)},
				{ID: 12, Subject: "Математика", Minutes: 65, Notes: "Тригонометрия", TargetKind: TargetKindExam, TargetID: 1, TargetTitle: "Тригонометрические уравнения", CompletedAt: now.AddDate(0, 0, -1)},
				{ID: 13, Subject: "Информатика", Minutes: 50, Notes: "Алгоритмы на графах", TargetKind: TargetKindExam, TargetID: 3, TargetTitle: "Итоговая работа за период", CompletedAt: now.Add(-2 * time.Hour)},
				{ID: 14, Subject: "Математика", Minutes: 25, Notes: "Номера 12–15", TargetKind: TargetKindHW, TargetID: 1, TargetTitle: "Решить задачи №12–18", CompletedAt: now.Add(-30 * time.Minute)},
			},
		}
	} else {
		d = &Diary{
			SchemaVersion: CurrentSchemaVersion,
			Owner:         "Student",
			Settings:      cfg,
			Years:         []YearConfig{ycPrev, ycCur},
			UpdatedAt:     now,
			BellSchedule:  DefaultBellSchedule(),
			Grades: []Grade{
				{ID: 1, AcademicYear: year, Subject: "Mathematics", Value: 5, Weight: 1, Period: prevP, Category: GradeCatClasswork, Comment: "Baseline test", Date: now.AddDate(0, 0, -44)},
				{ID: 2, AcademicYear: year, Subject: "Mathematics", Value: 4, Weight: 0.5, Period: p, Category: GradeCatHW, Comment: "Homework check", Date: now.AddDate(0, 0, -24)},
				{ID: 3, AcademicYear: year, Subject: "Mathematics", Value: 4, Weight: 1, Period: p, Category: GradeCatQuiz, Comment: "Quiz", Date: now.AddDate(0, 0, -17)},
				{ID: 4, AcademicYear: year, Subject: "Mathematics", Value: 5, Weight: 2, Period: p, Category: GradeCatTest, Comment: "Unit test", Date: now.AddDate(0, 0, -9)},
				{ID: 5, AcademicYear: year, Subject: "Mathematics", Value: 5, Weight: 1, Period: p, Category: GradeCatClasswork, Comment: "Board work", Date: now.AddDate(0, 0, -1)},
				{ID: 6, AcademicYear: year, Subject: "Computer Science", Value: 4, Weight: 1, Period: p, Category: GradeCatQuiz, Comment: "Algorithms lab", Date: now.AddDate(0, 0, -19)},
				{ID: 7, AcademicYear: year, Subject: "Computer Science", Value: 5, Weight: 2, Period: p, Category: GradeCatTest, Comment: "Go TUI project", Date: now.AddDate(0, 0, -4)},
				{ID: 8, AcademicYear: year, Subject: "Physics", Value: 5, Weight: 1, Period: prevP, Category: GradeCatClasswork, Comment: "Mechanics", Date: now.AddDate(0, 0, -41)},
				{ID: 9, AcademicYear: year, Subject: "Physics", Value: 3, Weight: 1.5, Period: p, Category: GradeCatQuiz, Comment: "Oral quiz", Date: now.AddDate(0, 0, -15)},
				{ID: 10, AcademicYear: year, Subject: "Physics", Value: 4, Weight: 1, Period: p, Category: GradeCatClasswork, Comment: "Lab report", Date: now.AddDate(0, 0, -7)},
				{ID: 11, AcademicYear: year, Subject: "Physics", Value: 5, Weight: 2, Period: p, Category: GradeCatExam, Comment: "Forecast exam", Draft: true, Date: now},
				{ID: 12, AcademicYear: year, Subject: "Literature", Value: 5, Weight: 1, Period: prevP, Category: GradeCatClasswork, Comment: "Reading log", Date: now.AddDate(0, 0, -38)},
				{ID: 13, AcademicYear: year, Subject: "Literature", Value: 3, Weight: 2, Period: p, Category: GradeCatTest, Comment: "Essay", Date: now.AddDate(0, 0, -10)},
				{ID: 14, AcademicYear: prevYear, Subject: "Mathematics", Value: 5, Weight: 2, Period: 4, Category: GradeCatExam, Comment: "Year final", Date: now.AddDate(-1, 0, 0)},
				{ID: 15, AcademicYear: prevYear, Subject: "Physics", Value: 4, Weight: 2, Period: 4, Category: GradeCatTest, Comment: "Year test", Date: now.AddDate(-1, 0, 0)},
			},
			Remarks: []Remark{
				{ID: 1, AcademicYear: year, Subject: "Physics", Period: p, Text: "Forgot lab notebook — bring signed copy to the next class", Date: now.AddDate(0, 0, -2)},
			},
			Attendance: []Attendance{
				{ID: 1, AcademicYear: year, Subject: "Physics", Period: p, Kind: AttendSick, Lessons: 2, Reason: "Medical note", Date: now.AddDate(0, 0, -11)},
				{ID: 2, AcademicYear: year, Subject: "History", Period: p, Kind: AttendLate, Lessons: 1, Reason: "Late by 10 min", Date: now.AddDate(0, 0, -3)},
			},
			Homeworks: []Homework{
				{
					ID: 1, Subject: "Mathematics", Task: "Solve problems #12–18", DueDate: now.Format("2006-01-02"), Priority: true, Done: false, Recurrence: RecurrenceWeekly,
					Subtasks: []Subtask{
						{ID: 1, Title: "Problems 12–14", Done: true},
						{ID: 2, Title: "Problems 15–18", Done: false},
					},
					Created: now,
				},
				{ID: 2, Subject: "Computer Science", Task: "Ship ediary v4.4.1 release", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false, Created: now},
				{ID: 3, Subject: "History", Task: "Outline chapter 14", DueDate: now.AddDate(0, 0, -1).Format("2006-01-02"), Priority: false, Done: true, Created: now},
			},
			Schedule: []Lesson{
				{ID: 1, Day: 0, StartTime: "08:30", Subject: "Mathematics", Room: "304", WeekParity: WeekAll},
				{ID: 2, Day: 0, StartTime: "09:25", Subject: "Physics", Room: "212", WeekParity: WeekAll},
				{ID: 3, Day: 0, StartTime: "10:25", Subject: "Computer Science", Room: "401", WeekParity: WeekOdd},
				{ID: 13, Day: 0, StartTime: "10:25", Subject: "Physics Lab", Room: "214", WeekParity: WeekEven},
				{ID: 4, Day: 1, StartTime: "08:30", Subject: "Literature", Room: "108"},
				{ID: 5, Day: 1, StartTime: "09:25", Subject: "Mathematics", Room: "304"},
				{ID: 6, Day: 2, StartTime: "08:30", Subject: "Physics", Room: "212"},
				{ID: 7, Day: 2, StartTime: "09:25", Subject: "History", Room: "205"},
				{ID: 8, Day: 3, StartTime: "08:30", Subject: "Mathematics", Room: "304"},
				{ID: 9, Day: 3, StartTime: "09:25", Subject: "Computer Science", Room: "401"},
				{ID: 10, Day: 4, StartTime: "08:30", Subject: "Literature", Room: "108"},
				{ID: 11, Day: 4, StartTime: "09:25", Subject: "Mathematics", Room: "304"},
				{ID: 12, Day: 4, StartTime: "10:25", Subject: "Computer Science", Room: "401"},
			},
			Exams: []Exam{
				{ID: 1, Subject: "Mathematics", Title: "Trigonometric equations", Kind: "Test", Date: now.AddDate(0, 0, 2).Format("2006-01-02"), Room: "304", Notes: "Double-angle identities", Prepared: false, Created: now},
				{ID: 2, Subject: "Physics", Title: "Conservation laws", Kind: "Quiz", Date: now.AddDate(0, 0, 6).Format("2006-01-02"), Room: "212", Notes: "Momentum and energy", Prepared: true, Created: now},
				{ID: 3, Subject: "Computer Science", Title: "Period final exam", Kind: "Exam", Date: now.AddDate(0, 0, 14).Format("2006-01-02"), Room: "401", Notes: "Graphs and dynamic programming", Prepared: false, Created: now},
			},
			Notes: []SubjectNote{
				{AcademicYear: year, Subject: "Mathematics", Teacher: "Dr. Smith", TargetGrade: 5, Notes: "Unit tests carry ×2 weight, homework ×0.5", UpdatedAt: now},
				{AcademicYear: year, Subject: "Physics", Teacher: "Prof. Clark", TargetGrade: 5, Notes: "Focus on lab reports and problem sets", UpdatedAt: now},
			},
			StudySessions: []StudySession{
				{ID: 1, Subject: "Mathematics", Minutes: 20, Notes: "Formula review", CompletedAt: now.AddDate(0, 0, -64)},
				{ID: 2, Subject: "Computer Science", Minutes: 50, Notes: "Sorting algorithms", CompletedAt: now.AddDate(0, 0, -57)},
				{ID: 3, Subject: "Physics", Minutes: 75, Notes: "Kinematics", CompletedAt: now.AddDate(0, 0, -49)},
				{ID: 4, Subject: "Mathematics", Minutes: 125, Notes: "Mock unit test", CompletedAt: now.AddDate(0, 0, -42)},
				{ID: 5, Subject: "Literature", Minutes: 15, Notes: "Essay outline", CompletedAt: now.AddDate(0, 0, -36)},
				{ID: 6, Subject: "Computer Science", Minutes: 50, Notes: "Trees and heaps", CompletedAt: now.AddDate(0, 0, -29)},
				{ID: 7, Subject: "Mathematics", Minutes: 90, Notes: "Logarithms", CompletedAt: now.AddDate(0, 0, -21)},
				{ID: 8, Subject: "Physics", Minutes: 45, Notes: "Dynamics", CompletedAt: now.AddDate(0, 0, -14)},
				{ID: 9, Subject: "Computer Science", Minutes: 130, Notes: "Contest problem set", CompletedAt: now.AddDate(0, 0, -9)},
				{ID: 10, Subject: "Mathematics", Minutes: 50, Notes: "Equations", CompletedAt: now.AddDate(0, 0, -5)},
				{ID: 11, Subject: "Physics", Minutes: 25, Notes: "Problem set", CompletedAt: now.AddDate(0, 0, -2)},
				{ID: 12, Subject: "Mathematics", Minutes: 65, Notes: "Trigonometry identities", TargetKind: TargetKindExam, TargetID: 1, TargetTitle: "Trigonometric equations", CompletedAt: now.AddDate(0, 0, -1)},
				{ID: 13, Subject: "Computer Science", Minutes: 50, Notes: "Graph algorithms", TargetKind: TargetKindExam, TargetID: 3, TargetTitle: "Period final exam", CompletedAt: now.Add(-2 * time.Hour)},
				{ID: 14, Subject: "Mathematics", Minutes: 25, Notes: "Problems 12–15", TargetKind: TargetKindHW, TargetID: 1, TargetTitle: "Solve problems #12–18", CompletedAt: now.Add(-30 * time.Minute)},
			},
		}
	}
	d.Normalize(now)
	return d
}

// Clone creates a deep copy of the diary for immutable Undo/Redo snapshots.
func (d *Diary) Clone() *Diary {
	if d == nil {
		return nil
	}
	cp := *d
	if d.ActiveTimer != nil {
		ts := *d.ActiveTimer
		cp.ActiveTimer = &ts
	}
	cp.Years = slices.Clone(d.Years)
	cp.Grades = slices.Clone(d.Grades)
	cp.Remarks = slices.Clone(d.Remarks)
	cp.Attendance = slices.Clone(d.Attendance)
	cp.Schedule = slices.Clone(d.Schedule)
	cp.BellSchedule = slices.Clone(d.BellSchedule)
	cp.Exams = slices.Clone(d.Exams)
	cp.Notes = slices.Clone(d.Notes)
	cp.StudySessions = slices.Clone(d.StudySessions)
	if len(d.Homeworks) > 0 {
		cp.Homeworks = make([]Homework, len(d.Homeworks))
		for i, h := range d.Homeworks {
			h.Subtasks = slices.Clone(h.Subtasks)
			cp.Homeworks[i] = h
		}
	}
	if len(d.PeriodSnapshots) > 0 {
		cp.PeriodSnapshots = make([]PeriodSnapshot, len(d.PeriodSnapshots))
		for i, snap := range d.PeriodSnapshots {
			snap.Subjects = slices.Clone(snap.Subjects)
			snap.Buckets = slices.Clone(snap.Buckets)
			cp.PeriodSnapshots[i] = snap
		}
	}
	return &cp
}

func (d *Diary) nextGradeID() int {
	if d.ids.grade <= 0 {
		d.ids.grade = 1
		for _, g := range d.Grades {
			if g.ID >= d.ids.grade {
				d.ids.grade = g.ID + 1
			}
		}
	}
	id := d.ids.grade
	d.ids.grade++
	return id
}

func (d *Diary) nextRemarkID() int {
	if d.ids.remark <= 0 {
		d.ids.remark = 1
		for _, r := range d.Remarks {
			if r.ID >= d.ids.remark {
				d.ids.remark = r.ID + 1
			}
		}
	}
	id := d.ids.remark
	d.ids.remark++
	return id
}

func (d *Diary) nextAttendanceID() int {
	if d.ids.attendance <= 0 {
		d.ids.attendance = 1
		for _, a := range d.Attendance {
			if a.ID >= d.ids.attendance {
				d.ids.attendance = a.ID + 1
			}
		}
	}
	id := d.ids.attendance
	d.ids.attendance++
	return id
}

func (d *Diary) nextHWID() int {
	if d.ids.hw <= 0 {
		d.ids.hw = 1
		for _, h := range d.Homeworks {
			if h.ID >= d.ids.hw {
				d.ids.hw = h.ID + 1
			}
		}
	}
	id := d.ids.hw
	d.ids.hw++
	return id
}

func (d *Diary) nextLessonID() int {
	if d.ids.lesson <= 0 {
		d.ids.lesson = 1
		for _, l := range d.Schedule {
			if l.ID >= d.ids.lesson {
				d.ids.lesson = l.ID + 1
			}
		}
	}
	id := d.ids.lesson
	d.ids.lesson++
	return id
}

func (d *Diary) nextExamID() int {
	if d.ids.exam <= 0 {
		d.ids.exam = 1
		for _, ex := range d.Exams {
			if ex.ID >= d.ids.exam {
				d.ids.exam = ex.ID + 1
			}
		}
	}
	id := d.ids.exam
	d.ids.exam++
	return id
}

func (d *Diary) nextSessionID() int {
	if d.ids.session <= 0 {
		d.ids.session = 1
		for _, s := range d.StudySessions {
			if s.ID >= d.ids.session {
				d.ids.session = s.ID + 1
			}
		}
	}
	id := d.ids.session
	d.ids.session++
	return id
}

// Normalize enforces non-destructive v4.4.1 data invariants: valid configs, unique positive IDs,
// and consistent year registration — without clamping existing grade values or periods.
func (d *Diary) Normalize(now time.Time) {
	now = resolveNow(now)
	d.SchemaVersion = CurrentSchemaVersion
	d.Settings.Normalize(now)

	if strings.TrimSpace(d.Owner) == "" {
		if d.Settings.Language == "ru" {
			d.Owner = "Ученик"
		} else {
			d.Owner = "Student"
		}
	}

	if d.ActiveTimer != nil && !d.ActiveTimer.Running && d.ActiveTimer.RemainingSec <= 0 {
		d.ActiveTimer = nil
	}

	activeYear := d.Settings.ActiveYear

	yearMap := make(map[string]YearConfig, len(d.Years)+2)
	for _, yc := range d.Years {
		if strings.TrimSpace(yc.Year) == "" {
			continue
		}
		yc.Normalize(now)
		yearMap[yc.Year] = yc
	}
	ensureYear := func(y string) string {
		if strings.TrimSpace(y) == "" {
			y = activeYear
		}
		norm := NormalizeAcademicYear(y, now)
		if _, ok := yearMap[norm]; !ok {
			yearMap[norm] = DefaultYearConfig(norm)
		}
		return norm
	}
	ensureYear(activeYear)
	ensureYear(d.Settings.PrimaryYear)

	// Grades (never destructively clamp Value or Period).
	maxGradeID := 0
	for _, g := range d.Grades {
		if g.ID > maxGradeID {
			maxGradeID = g.ID
		}
	}
	d.ids.grade = max(d.ids.grade, maxGradeID+1)
	seenGradeIDs := make(map[int]struct{}, len(d.Grades))
	cleanGrades := make([]Grade, 0, len(d.Grades))
	for _, g := range d.Grades {
		g.Subject = strings.TrimSpace(g.Subject)
		if g.Subject == "" {
			continue
		}
		g.AcademicYear = ensureYear(g.AcademicYear)
		g.Category = NormalizeGradeCategory(g.Category)
		g.Comment = strings.TrimSpace(g.Comment)
		g.Weight = NormalizeWeight(g.Weight)
		if g.Period < 1 {
			g.Period = 1
		}
		if g.Value < 0 {
			g.Value = 0
		}
		if g.Date.IsZero() {
			g.Date = now
		}
		if g.ID <= 0 {
			g.ID = d.nextGradeID()
		} else if _, dup := seenGradeIDs[g.ID]; dup {
			g.ID = d.nextGradeID()
		}
		seenGradeIDs[g.ID] = struct{}{}
		cleanGrades = append(cleanGrades, g)
	}
	d.Grades = cleanGrades

	// Remarks
	maxRemarkID := 0
	for _, r := range d.Remarks {
		if r.ID > maxRemarkID {
			maxRemarkID = r.ID
		}
	}
	d.ids.remark = max(d.ids.remark, maxRemarkID+1)
	seenRemarkIDs := make(map[int]struct{}, len(d.Remarks))
	cleanRemarks := make([]Remark, 0, len(d.Remarks))
	for _, r := range d.Remarks {
		r.Subject = strings.TrimSpace(r.Subject)
		r.Text = strings.TrimSpace(r.Text)
		if r.Subject == "" && r.Text == "" {
			continue
		}
		r.AcademicYear = ensureYear(r.AcademicYear)
		if r.Period < 1 {
			r.Period = 1
		}
		if r.Date.IsZero() {
			r.Date = now
		}
		if r.ID <= 0 {
			r.ID = d.nextRemarkID()
		} else if _, dup := seenRemarkIDs[r.ID]; dup {
			r.ID = d.nextRemarkID()
		}
		seenRemarkIDs[r.ID] = struct{}{}
		cleanRemarks = append(cleanRemarks, r)
	}
	d.Remarks = cleanRemarks

	// Attendance
	maxAttID := 0
	for _, a := range d.Attendance {
		if a.ID > maxAttID {
			maxAttID = a.ID
		}
	}
	d.ids.attendance = max(d.ids.attendance, maxAttID+1)
	seenAttIDs := make(map[int]struct{}, len(d.Attendance))
	cleanAtt := make([]Attendance, 0, len(d.Attendance))
	for _, a := range d.Attendance {
		a.Subject = strings.TrimSpace(a.Subject)
		a.Reason = strings.TrimSpace(a.Reason)
		if a.Subject == "" {
			continue
		}
		a.AcademicYear = ensureYear(a.AcademicYear)
		a.Kind = NormalizeAttendanceKind(a.Kind)
		if a.Lessons < 1 {
			a.Lessons = 1
		} else if a.Lessons > 10 {
			a.Lessons = 10
		}
		if a.Date.IsZero() {
			a.Date = now
		}
		if a.Period < 1 {
			a.Period = DefaultPeriod(a.Date, yearMap[a.AcademicYear].PeriodMode)
		}
		if a.ID <= 0 {
			a.ID = d.nextAttendanceID()
		} else if _, dup := seenAttIDs[a.ID]; dup {
			a.ID = d.nextAttendanceID()
		}
		seenAttIDs[a.ID] = struct{}{}
		cleanAtt = append(cleanAtt, a)
	}
	d.Attendance = cleanAtt

	// Homeworks & Subtasks
	maxHWID := 0
	for _, h := range d.Homeworks {
		if h.ID > maxHWID {
			maxHWID = h.ID
		}
	}
	d.ids.hw = max(d.ids.hw, maxHWID+1)
	seenHWIDs := make(map[int]struct{}, len(d.Homeworks))
	cleanHW := make([]Homework, 0, len(d.Homeworks))
	for _, h := range d.Homeworks {
		h.Subject = strings.TrimSpace(h.Subject)
		h.Task = strings.TrimSpace(h.Task)
		h.DueDate = strings.TrimSpace(h.DueDate)
		if h.Subject == "" && h.Task == "" {
			continue
		}
		h.Recurrence = NormalizeRecurrence(h.Recurrence)
		if h.Created.IsZero() {
			h.Created = now
		}
		if h.ID <= 0 {
			h.ID = d.nextHWID()
		} else if _, dup := seenHWIDs[h.ID]; dup {
			h.ID = d.nextHWID()
		}
		seenHWIDs[h.ID] = struct{}{}

		if len(h.Subtasks) > 0 {
			nextSubID := 1
			for _, st := range h.Subtasks {
				if st.ID >= nextSubID {
					nextSubID = st.ID + 1
				}
			}
			seenSub := make(map[int]struct{}, len(h.Subtasks))
			cleanSubs := make([]Subtask, 0, len(h.Subtasks))
			for _, st := range h.Subtasks {
				st.Title = strings.TrimSpace(st.Title)
				if st.Title == "" {
					continue
				}
				if st.ID <= 0 {
					st.ID = nextSubID
					nextSubID++
				} else if _, dup := seenSub[st.ID]; dup {
					st.ID = nextSubID
					nextSubID++
				}
				seenSub[st.ID] = struct{}{}
				cleanSubs = append(cleanSubs, st)
			}
			h.Subtasks = cleanSubs
		}
		cleanHW = append(cleanHW, h)
	}
	d.Homeworks = cleanHW

	// Schedule
	maxLessonID := 0
	for _, l := range d.Schedule {
		if l.ID > maxLessonID {
			maxLessonID = l.ID
		}
	}
	d.ids.lesson = max(d.ids.lesson, maxLessonID+1)
	seenLessonIDs := make(map[int]struct{}, len(d.Schedule))
	cleanSched := make([]Lesson, 0, len(d.Schedule))
	for _, l := range d.Schedule {
		l.Subject = strings.TrimSpace(l.Subject)
		if l.Subject == "" {
			continue
		}
		l.Room = strings.TrimSpace(l.Room)
		if mins, ok := parseClockMinutes(l.StartTime); ok {
			l.StartTime = formatClockMinutes(mins)
		} else {
			l.StartTime = strings.TrimSpace(l.StartTime)
		}
		l.WeekParity = NormalizeWeekParity(l.WeekParity)
		if l.Day < 0 || l.Day >= WeekdayCount {
			l.Day = 0
		}
		if l.ID <= 0 {
			l.ID = d.nextLessonID()
		} else if _, dup := seenLessonIDs[l.ID]; dup {
			l.ID = d.nextLessonID()
		}
		seenLessonIDs[l.ID] = struct{}{}
		cleanSched = append(cleanSched, l)
	}
	d.Schedule = cleanSched

	// BellSchedule
	if len(d.BellSchedule) > 0 {
		seenBells := make(map[int]BellSlot, len(d.BellSchedule))
		for _, bs := range d.BellSchedule {
			if bs.LessonNumber < 1 || bs.LessonNumber > 20 {
				continue
			}
			startM, okS := parseClockMinutes(bs.StartTime)
			endM, okE := parseClockMinutes(bs.EndTime)
			if !okS || !okE || endM <= startM {
				continue
			}
			bs.StartTime = formatClockMinutes(startM)
			bs.EndTime = formatClockMinutes(endM)
			seenBells[bs.LessonNumber] = bs
		}
		d.BellSchedule = make([]BellSlot, 0, len(seenBells))
		for _, bs := range seenBells {
			d.BellSchedule = append(d.BellSchedule, bs)
		}
		slices.SortFunc(d.BellSchedule, func(a, b BellSlot) int {
			return cmp.Compare(a.LessonNumber, b.LessonNumber)
		})
	}

	// Exams
	maxExamID := 0
	for _, ex := range d.Exams {
		if ex.ID > maxExamID {
			maxExamID = ex.ID
		}
	}
	d.ids.exam = max(d.ids.exam, maxExamID+1)
	seenExamIDs := make(map[int]struct{}, len(d.Exams))
	cleanExams := make([]Exam, 0, len(d.Exams))
	for _, ex := range d.Exams {
		ex.Subject = strings.TrimSpace(ex.Subject)
		ex.Title = strings.TrimSpace(ex.Title)
		ex.Date = strings.TrimSpace(ex.Date)
		ex.Room = strings.TrimSpace(ex.Room)
		ex.Notes = strings.TrimSpace(ex.Notes)
		if ex.Subject == "" && ex.Title == "" {
			continue
		}
		if strings.TrimSpace(ex.Kind) == "" {
			ex.Kind = "Test"
		} else {
			ex.Kind = strings.TrimSpace(ex.Kind)
		}
		if ex.Created.IsZero() {
			ex.Created = now
		}
		if ex.ID <= 0 {
			ex.ID = d.nextExamID()
		} else if _, dup := seenExamIDs[ex.ID]; dup {
			ex.ID = d.nextExamID()
		}
		seenExamIDs[ex.ID] = struct{}{}
		cleanExams = append(cleanExams, ex)
	}
	d.Exams = cleanExams

	// StudySessions
	maxSessID := 0
	for _, s := range d.StudySessions {
		if s.ID > maxSessID {
			maxSessID = s.ID
		}
	}
	d.ids.session = max(d.ids.session, maxSessID+1)
	seenSessIDs := make(map[int]struct{}, len(d.StudySessions))
	validSessions := make([]StudySession, 0, len(d.StudySessions))
	for _, s := range d.StudySessions {
		if s.Minutes <= 0 {
			continue
		}
		s.Subject = strings.TrimSpace(s.Subject)
		s.Notes = strings.TrimSpace(s.Notes)
		s.TargetTitle = strings.TrimSpace(s.TargetTitle)
		switch strings.ToLower(strings.TrimSpace(s.TargetKind)) {
		case TargetKindHW:
			s.TargetKind = TargetKindHW
		case TargetKindExam:
			s.TargetKind = TargetKindExam
		default:
			s.TargetKind = ""
			s.TargetID = 0
			s.TargetTitle = ""
		}
		if s.CompletedAt.IsZero() {
			s.CompletedAt = now
		}
		if s.ID <= 0 {
			s.ID = d.nextSessionID()
		} else if _, dup := seenSessIDs[s.ID]; dup {
			s.ID = d.nextSessionID()
		}
		seenSessIDs[s.ID] = struct{}{}
		validSessions = append(validSessions, s)
	}
	d.StudySessions = validSessions

	// SubjectNotes (scoped per academic year).
	type noteKey struct {
		year    string
		subject string
	}
	seenNotes := make(map[noteKey]SubjectNote, len(d.Notes))
	for _, n := range d.Notes {
		subj := strings.TrimSpace(n.Subject)
		if subj == "" {
			continue
		}
		n.Subject = subj
		n.Teacher = strings.TrimSpace(n.Teacher)
		n.Notes = strings.TrimSpace(n.Notes)
		n.AcademicYear = ensureYear(n.AcademicYear)
		if n.TargetGrade < 0 {
			n.TargetGrade = 0
		}
		n.Credits = NormalizeCredits(n.Credits)
		if n.UpdatedAt.IsZero() {
			n.UpdatedAt = now
		}
		seenNotes[noteKey{year: n.AcademicYear, subject: n.Subject}] = n
	}
	if len(seenNotes) > 0 {
		d.Notes = make([]SubjectNote, 0, len(seenNotes))
		for _, n := range seenNotes {
			d.Notes = append(d.Notes, n)
		}
		slices.SortFunc(d.Notes, func(a, b SubjectNote) int {
			if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
				return c
			}
			return cmp.Compare(a.Subject, b.Subject)
		})
	} else {
		d.Notes = nil
	}

	// PeriodSnapshots
	type snapKey struct {
		year   string
		period int
	}
	seenSnaps := make(map[snapKey]PeriodSnapshot, len(d.PeriodSnapshots))
	for _, snap := range d.PeriodSnapshots {
		if snap.Period < 1 {
			continue
		}
		snap.AcademicYear = ensureYear(snap.AcademicYear)
		snapYC := snap.YearConfig(yearMap[snap.AcademicYear])
		snap.GradingScale = snapYC.GradingScale
		snap.Thresholds = snapYC.Thresholds
		if snap.FrozenAt.IsZero() {
			snap.FrozenAt = now
		}
		slices.SortFunc(snap.Subjects, func(a, b PeriodSnapshotSubject) int {
			return cmp.Compare(a.Subject, b.Subject)
		})
		seenSnaps[snapKey{year: snap.AcademicYear, period: snap.Period}] = snap
	}
	if len(seenSnaps) > 0 {
		d.PeriodSnapshots = make([]PeriodSnapshot, 0, len(seenSnaps))
		for _, snap := range seenSnaps {
			d.PeriodSnapshots = append(d.PeriodSnapshots, snap)
		}
		slices.SortFunc(d.PeriodSnapshots, func(a, b PeriodSnapshot) int {
			if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
				return c
			}
			return cmp.Compare(a.Period, b.Period)
		})
	} else {
		d.PeriodSnapshots = nil
	}

	// Final sorted Years slice.
	d.Years = make([]YearConfig, 0, len(yearMap))
	for _, yc := range yearMap {
		d.Years = append(d.Years, yc)
	}
	slices.SortFunc(d.Years, func(a, b YearConfig) int {
		return cmp.Compare(a.Year, b.Year)
	})
}

func parseClockMinutes(hhmm string) (int, bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(hhmm))
	if err != nil {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

func formatClockMinutes(totalMin int) string {
	totalMin = ((totalMin % (24 * 60)) + 24*60) % (24 * 60)
	return fmt.Sprintf("%02d:%02d", totalMin/60, totalMin%60)
}

// LessonBellNumber returns the matching BellSlot.LessonNumber for startTime, or 0 if none matches.
func (d *Diary) LessonBellNumber(startTime string) int {
	startM, ok := parseClockMinutes(startTime)
	if !ok {
		return 0
	}
	canonicalStart := formatClockMinutes(startM)
	for _, bs := range d.BellSchedule {
		if bs.StartTime == canonicalStart {
			return bs.LessonNumber
		}
	}
	return 0
}

// LessonEndTime returns the end time (HH:MM) for a lesson starting at startTime.
func (d *Diary) LessonEndTime(startTime string) string {
	startM, ok := parseClockMinutes(startTime)
	if !ok {
		return ""
	}
	canonicalStart := formatClockMinutes(startM)
	for _, bs := range d.BellSchedule {
		if bs.StartTime == canonicalStart {
			return bs.EndTime
		}
	}
	dur := d.Settings.LessonDurationMin
	if dur < 15 || dur > 180 {
		dur = DefaultLessonDurationMin
	}
	return formatClockMinutes(startM + dur)
}

// UpsertBellSlot inserts or updates a bell schedule slot by lesson number.
func (d *Diary) UpsertBellSlot(lessonNum int, startTime, endTime string, now time.Time) bool {
	if lessonNum < 1 || lessonNum > 20 {
		return false
	}
	startM, okS := parseClockMinutes(startTime)
	endM, okE := parseClockMinutes(endTime)
	if !okS || !okE || endM <= startM {
		return false
	}
	slot := BellSlot{
		LessonNumber: lessonNum,
		StartTime:    formatClockMinutes(startM),
		EndTime:      formatClockMinutes(endM),
	}
	for i := range d.BellSchedule {
		if d.BellSchedule[i].LessonNumber == lessonNum {
			d.BellSchedule[i] = slot
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	d.BellSchedule = append(d.BellSchedule, slot)
	slices.SortFunc(d.BellSchedule, func(a, b BellSlot) int {
		return cmp.Compare(a.LessonNumber, b.LessonNumber)
	})
	d.UpdatedAt = resolveNow(now)
	return true
}

// DeleteBellSlot removes a bell schedule slot by lesson number.
func (d *Diary) DeleteBellSlot(lessonNum int, now time.Time) bool {
	for i := range d.BellSchedule {
		if d.BellSchedule[i].LessonNumber == lessonNum {
			d.BellSchedule = slices.Delete(d.BellSchedule, i, i+1)
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

// ResetBellSchedule restores the standard 7-lesson bell schedule.
func (d *Diary) ResetBellSchedule(now time.Time) {
	d.BellSchedule = DefaultBellSchedule()
	d.UpdatedAt = resolveNow(now)
}

// ActiveYear returns the currently viewed academic year string.
func (d *Diary) ActiveYear() string {
	if strings.TrimSpace(d.Settings.ActiveYear) != "" {
		return d.Settings.ActiveYear
	}
	if len(d.Years) > 0 {
		return d.Years[len(d.Years)-1].Year
	}
	return DefaultAcademicYear(time.Now())
}

// PrimaryYear returns the current operational academic year owning live schedule, homework, and exams.
func (d *Diary) PrimaryYear() string {
	if strings.TrimSpace(d.Settings.PrimaryYear) != "" {
		return d.Settings.PrimaryYear
	}
	return d.ActiveYear()
}

// IsPrimaryYear reports whether the currently active academic year is the operational primary year.
func (d *Diary) IsPrimaryYear() bool {
	return d.ActiveYear() == d.PrimaryYear()
}

// SetPrimaryYear promotes year to the operational primary academic year (registering it if needed).
func (d *Diary) SetPrimaryYear(year string, now time.Time) bool {
	if strings.TrimSpace(year) == "" {
		return false
	}
	clean := d.EnsureAcademicYear(year, now)
	d.Settings.PrimaryYear = clean
	d.UpdatedAt = resolveNow(now)
	return true
}

// YearConfigFor returns the YearConfig for year (or a default config if not registered yet).
func (d *Diary) YearConfigFor(year string) YearConfig {
	year = strings.TrimSpace(year)
	for _, yc := range d.Years {
		if yc.Year == year {
			return yc
		}
	}
	return DefaultYearConfig(year)
}

// ActiveYearConfig returns the YearConfig for the currently active academic year.
func (d *Diary) ActiveYearConfig() YearConfig {
	return d.YearConfigFor(d.ActiveYear())
}

// UpdateActiveYearConfig mutates the active academic year's grading/period settings safely.
func (d *Diary) UpdateActiveYearConfig(fn func(*YearConfig), now time.Time) {
	now = resolveNow(now)
	year := d.ActiveYear()
	for i := range d.Years {
		if d.Years[i].Year == year {
			fn(&d.Years[i])
			d.Years[i].Normalize(now)
			d.UpdatedAt = now
			return
		}
	}
	yc := DefaultYearConfig(year)
	fn(&yc)
	yc.Normalize(now)
	d.Years = append(d.Years, yc)
	slices.SortFunc(d.Years, func(a, b YearConfig) int {
		return cmp.Compare(a.Year, b.Year)
	})
	d.UpdatedAt = now
}

// EnsureAcademicYear guarantees year exists in d.Years (inheriting active year's scale/mode) without switching ActiveYear.
func (d *Diary) EnsureAcademicYear(year string, now time.Time) string {
	now = resolveNow(now)
	clean := NormalizeAcademicYear(year, now)
	for _, yc := range d.Years {
		if yc.Year == clean {
			return clean
		}
	}
	base := d.ActiveYearConfig()
	base.Year = clean
	base.Normalize(now)
	d.Years = append(d.Years, base)
	slices.SortFunc(d.Years, func(a, b YearConfig) int {
		return cmp.Compare(a.Year, b.Year)
	})
	d.UpdatedAt = now
	return clean
}

// AddAcademicYear registers a new academic year (inheriting current scale/mode) and optionally activates it.
// When a brand-new year is created with switchActive=true, it is also promoted to PrimaryYear.
func (d *Diary) AddAcademicYear(year string, switchActive bool, now time.Time) (string, bool) {
	if strings.TrimSpace(year) == "" {
		return "", false
	}
	now = resolveNow(now)
	clean := NormalizeAcademicYear(year, now)
	existed := false
	for _, yc := range d.Years {
		if yc.Year == clean {
			existed = true
			break
		}
	}
	clean = d.EnsureAcademicYear(clean, now)
	if switchActive {
		d.Settings.ActiveYear = clean
		if !existed {
			d.Settings.PrimaryYear = clean
		}
	}
	d.UpdatedAt = now
	return clean, true
}

// SetActiveYear switches the active academic year (auto-registering and promoting it if new).
func (d *Diary) SetActiveYear(year string, now time.Time) bool {
	_, ok := d.AddAcademicYear(year, true, now)
	return ok
}

// RenameAcademicYear renames oldYear to newYear across all year-scoped tables and settings.
// Returns false if oldYear does not exist, newYear is blank/unchanged, or newYear already exists.
func (d *Diary) RenameAcademicYear(oldYear, newYear string, now time.Time) (string, bool) {
	now = resolveNow(now)
	oldYear = strings.TrimSpace(oldYear)
	if oldYear == "" || strings.TrimSpace(newYear) == "" {
		return "", false
	}
	cleanNew := NormalizeAcademicYear(newYear, now)
	if cleanNew == oldYear {
		return "", false
	}
	oldIdx := -1
	for i, yc := range d.Years {
		if yc.Year == cleanNew {
			return "", false
		}
		if yc.Year == oldYear {
			oldIdx = i
		}
	}
	if oldIdx < 0 {
		return "", false
	}

	d.Years[oldIdx].Year = cleanNew
	slices.SortFunc(d.Years, func(a, b YearConfig) int {
		return cmp.Compare(a.Year, b.Year)
	})
	for i := range d.Grades {
		if d.Grades[i].AcademicYear == oldYear {
			d.Grades[i].AcademicYear = cleanNew
		}
	}
	for i := range d.Remarks {
		if d.Remarks[i].AcademicYear == oldYear {
			d.Remarks[i].AcademicYear = cleanNew
		}
	}
	for i := range d.Attendance {
		if d.Attendance[i].AcademicYear == oldYear {
			d.Attendance[i].AcademicYear = cleanNew
		}
	}
	for i := range d.Notes {
		if d.Notes[i].AcademicYear == oldYear {
			d.Notes[i].AcademicYear = cleanNew
		}
	}
	slices.SortFunc(d.Notes, func(a, b SubjectNote) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.Subject, b.Subject)
	})
	for i := range d.PeriodSnapshots {
		if d.PeriodSnapshots[i].AcademicYear == oldYear {
			d.PeriodSnapshots[i].AcademicYear = cleanNew
		}
	}
	slices.SortFunc(d.PeriodSnapshots, func(a, b PeriodSnapshot) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.Period, b.Period)
	})
	if d.Settings.ActiveYear == oldYear {
		d.Settings.ActiveYear = cleanNew
	}
	if d.Settings.PrimaryYear == oldYear {
		d.Settings.PrimaryYear = cleanNew
	}
	d.UpdatedAt = now
	return cleanNew, true
}

// DeleteAcademicYear removes year and all year-scoped records when at least one other year remains.
func (d *Diary) DeleteAcademicYear(year string, now time.Time) bool {
	now = resolveNow(now)
	year = strings.TrimSpace(year)
	if len(d.Years) <= 1 || year == "" {
		return false
	}
	idx := -1
	for i, yc := range d.Years {
		if yc.Year == year {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}

	d.Years = slices.Delete(d.Years, idx, idx+1)
	d.Grades = slices.DeleteFunc(d.Grades, func(g Grade) bool { return g.AcademicYear == year })
	d.Remarks = slices.DeleteFunc(d.Remarks, func(r Remark) bool { return r.AcademicYear == year })
	d.Attendance = slices.DeleteFunc(d.Attendance, func(a Attendance) bool { return a.AcademicYear == year })
	d.Notes = slices.DeleteFunc(d.Notes, func(n SubjectNote) bool { return n.AcademicYear == year })
	d.PeriodSnapshots = slices.DeleteFunc(d.PeriodSnapshots, func(s PeriodSnapshot) bool { return s.AcademicYear == year })

	fallback := d.Years[len(d.Years)-1].Year
	if d.Settings.ActiveYear == year {
		d.Settings.ActiveYear = fallback
	}
	if d.Settings.PrimaryYear == year {
		d.Settings.PrimaryYear = fallback
	}
	d.UpdatedAt = now
	return true
}

// UniqueSubjects returns a sorted list of distinct subjects in the active year (plus operational items when on primary year).
func (d *Diary) UniqueSubjects() []string {
	year := d.ActiveYear()
	seen := make(map[string]struct{})
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" {
			seen[s] = struct{}{}
		}
	}
	for _, g := range d.Grades {
		if g.AcademicYear == year {
			add(g.Subject)
		}
	}
	for _, r := range d.Remarks {
		if r.AcademicYear == year {
			add(r.Subject)
		}
	}
	for _, a := range d.Attendance {
		if a.AcademicYear == year {
			add(a.Subject)
		}
	}
	for _, n := range d.Notes {
		if n.AcademicYear == year {
			add(n.Subject)
		}
	}
	for _, snap := range d.PeriodSnapshots {
		if snap.AcademicYear == year {
			for _, sub := range snap.Subjects {
				add(sub.Subject)
			}
		}
	}
	if d.IsPrimaryYear() {
		for _, h := range d.Homeworks {
			add(h.Subject)
		}
		for _, l := range d.Schedule {
			add(l.Subject)
		}
		for _, ex := range d.Exams {
			add(ex.Subject)
		}
		for _, s := range d.StudySessions {
			add(s.Subject)
		}
	}
	res := make([]string, 0, len(seen))
	for s := range seen {
		res = append(res, s)
	}
	slices.Sort(res)
	return res
}

func (d *Diary) DraftGradeCount(period int) int {
	year := d.ActiveYear()
	count := 0
	for _, g := range d.Grades {
		if g.AcademicYear != year || !g.Draft {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		count++
	}
	return count
}

func (d *Diary) RemarkCount(period int) int {
	year := d.ActiveYear()
	count := 0
	for _, r := range d.Remarks {
		if r.AcademicYear != year {
			continue
		}
		if period > 0 && r.Period != period {
			continue
		}
		count++
	}
	return count
}

func (d *Diary) ActiveRemarkCount(period int) int {
	year := d.ActiveYear()
	count := 0
	for _, r := range d.Remarks {
		if r.AcademicYear != year || r.Resolved {
			continue
		}
		if period > 0 && r.Period != period {
			continue
		}
		count++
	}
	return count
}

func (d *Diary) UnexcusedAttendanceCount(period int) int {
	year := d.ActiveYear()
	total := 0
	for _, a := range d.Attendance {
		if a.AcademicYear != year || a.Kind != AttendAbsent {
			continue
		}
		if period > 0 && a.Period != period {
			continue
		}
		total += max(1, a.Lessons)
	}
	return total
}

// FilterRemarks returns active-year remarks matching period and query: unresolved first, then newest first.
func (d *Diary) FilterRemarks(period int, query string) []Remark {
	year := d.ActiveYear()
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]Remark, 0, len(d.Remarks))
	for _, r := range d.Remarks {
		if r.AcademicYear != year {
			continue
		}
		if period > 0 && r.Period != period {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(r.Subject), q) &&
			!strings.Contains(strings.ToLower(r.Text), q) {
			continue
		}
		res = append(res, r)
	}
	slices.SortStableFunc(res, func(a, b Remark) int {
		if a.Resolved != b.Resolved {
			if !a.Resolved {
				return -1
			}
			return 1
		}
		if c := b.Date.Compare(a.Date); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return res
}

// FilterAttendance returns active-year attendance records matching period and query, newest first.
func (d *Diary) FilterAttendance(period int, query string) []Attendance {
	year := d.ActiveYear()
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]Attendance, 0, len(d.Attendance))
	for _, a := range d.Attendance {
		if a.AcademicYear != year {
			continue
		}
		if period > 0 && a.Period != period {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(a.Subject), q) &&
			!strings.Contains(strings.ToLower(a.Kind), q) &&
			!strings.Contains(strings.ToLower(a.Reason), q) {
			continue
		}
		res = append(res, a)
	}
	slices.SortStableFunc(res, func(a, b Attendance) int {
		if c := b.Date.Compare(a.Date); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return res
}

// AddAttendance records an absence or tardiness entry scoped to in.AcademicYear (or active year).
func (d *Diary) AddAttendance(in AttendanceInput, now time.Time) int {
	now = resolveNow(now)
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	yc := d.YearConfigFor(year)
	date := resolveNow(in.Date)
	period := in.Period
	if period < 1 || period > yc.PeriodCount() {
		period = DefaultPeriod(date, yc.PeriodMode)
	}
	id := d.nextAttendanceID()
	d.Attendance = append(d.Attendance, Attendance{
		ID:           id,
		AcademicYear: year,
		Subject:      strings.TrimSpace(in.Subject),
		Period:       period,
		Kind:         NormalizeAttendanceKind(in.Kind),
		Lessons:      max(1, min(10, in.Lessons)),
		Reason:       strings.TrimSpace(in.Reason),
		Date:         date,
	})
	d.UpdatedAt = now
	return id
}

func (d *Diary) UpdateAttendanceByID(id int, in AttendanceInput, now time.Time) bool {
	now = resolveNow(now)
	lessons := max(1, min(10, in.Lessons))
	for i := range d.Attendance {
		if d.Attendance[i].ID == id {
			yc := d.YearConfigFor(d.Attendance[i].AcademicYear)
			d.Attendance[i].Subject = strings.TrimSpace(in.Subject)
			d.Attendance[i].Kind = NormalizeAttendanceKind(in.Kind)
			d.Attendance[i].Lessons = lessons
			if in.Period >= 1 && in.Period <= yc.PeriodCount() {
				d.Attendance[i].Period = in.Period
			}
			d.Attendance[i].Reason = strings.TrimSpace(in.Reason)
			if !in.Date.IsZero() {
				d.Attendance[i].Date = in.Date
			}
			d.UpdatedAt = now
			return true
		}
	}
	return false
}

func (d *Diary) CycleAttendanceKindByID(id int, now time.Time) bool {
	for i := range d.Attendance {
		if d.Attendance[i].ID == id {
			d.Attendance[i].Kind = NextAttendanceKind(d.Attendance[i].Kind)
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

func (d *Diary) DeleteAttendanceByID(id int, now time.Time) bool {
	for i := range d.Attendance {
		if d.Attendance[i].ID == id {
			d.Attendance = slices.Delete(d.Attendance, i, i+1)
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

// GetPeriodSnapshot retrieves the archived snapshot for period in the active academic year.
func (d *Diary) GetPeriodSnapshot(period int) (PeriodSnapshot, bool) {
	return d.GetPeriodSnapshotForYear(d.ActiveYear(), period)
}

func (d *Diary) GetPeriodSnapshotForYear(year string, period int) (PeriodSnapshot, bool) {
	for _, snap := range d.PeriodSnapshots {
		if snap.AcademicYear == year && snap.Period == period {
			return snap, true
		}
	}
	return PeriodSnapshot{}, false
}

func (d *Diary) ActiveYearSnapshotsCount() int {
	year := d.ActiveYear()
	cnt := 0
	for _, snap := range d.PeriodSnapshots {
		if snap.AcademicYear == year {
			cnt++
		}
	}
	return cnt
}

func (d *Diary) UnfreezePeriod(period int, now time.Time) bool {
	year := d.ActiveYear()
	for i := range d.PeriodSnapshots {
		if d.PeriodSnapshots[i].AcademicYear == year && d.PeriodSnapshots[i].Period == period {
			d.PeriodSnapshots = slices.Delete(d.PeriodSnapshots, i, i+1)
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

// RenameSubject renames a subject across active-year records (grades, remarks, attendance, notes, snapshots).
// Shared operational lists (homework, exams, schedule, study sessions, active timer) are only updated when editing the primary year.
func (d *Diary) RenameSubject(oldName, newName string, now time.Time) int {
	now = resolveNow(now)
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if oldName == "" || newName == "" || oldName == newName {
		return 0
	}

	year := d.ActiveYear()
	ycYear := d.YearConfigFor(year)
	updated := 0
	for i := range d.Grades {
		if d.Grades[i].AcademicYear == year && d.Grades[i].Subject == oldName {
			d.Grades[i].Subject = newName
			updated++
		}
	}
	for i := range d.Remarks {
		if d.Remarks[i].AcademicYear == year && d.Remarks[i].Subject == oldName {
			d.Remarks[i].Subject = newName
			updated++
		}
	}
	for i := range d.Attendance {
		if d.Attendance[i].AcademicYear == year && d.Attendance[i].Subject == oldName {
			d.Attendance[i].Subject = newName
			updated++
		}
	}

	for i := range d.PeriodSnapshots {
		if d.PeriodSnapshots[i].AcademicYear != year {
			continue
		}
		subs := d.PeriodSnapshots[i].Subjects
		oldIdx, newIdx := -1, -1
		for j := range subs {
			if subs[j].Subject == oldName {
				oldIdx = j
			} else if subs[j].Subject == newName {
				newIdx = j
			}
		}
		if oldIdx < 0 {
			continue
		}
		if newIdx >= 0 {
			snapYC := d.PeriodSnapshots[i].YearConfig(ycYear)
			merged := subs[newIdx]
			merged.Count += subs[oldIdx].Count
			merged.WeightedSum += subs[oldIdx].WeightedSum
			merged.TotalWeight += subs[oldIdx].TotalWeight
			if merged.TotalWeight > 0 {
				merged.Average = float64(merged.WeightedSum) / float64(merged.TotalWeight)
				merged.PeriodGrade = PeriodGrade(merged.WeightedSum, merged.TotalWeight, snapYC)
			}
			subs[newIdx] = merged
			subs = slices.Delete(subs, oldIdx, oldIdx+1)
		} else {
			subs[oldIdx].Subject = newName
		}
		slices.SortFunc(subs, func(a, b PeriodSnapshotSubject) int {
			return cmp.Compare(a.Subject, b.Subject)
		})
		d.PeriodSnapshots[i].Subjects = subs
		updated++
	}

	if d.IsPrimaryYear() {
		for i := range d.Homeworks {
			if d.Homeworks[i].Subject == oldName {
				d.Homeworks[i].Subject = newName
				updated++
			}
		}
		for i := range d.Exams {
			if d.Exams[i].Subject == oldName {
				d.Exams[i].Subject = newName
				updated++
			}
		}
		for i := range d.Schedule {
			if d.Schedule[i].Subject == oldName {
				d.Schedule[i].Subject = newName
				updated++
			}
		}
		for i := range d.StudySessions {
			if d.StudySessions[i].Subject == oldName {
				d.StudySessions[i].Subject = newName
				updated++
			}
		}
		if d.ActiveTimer != nil && d.ActiveTimer.Subject == oldName {
			d.ActiveTimer.Subject = newName
			updated++
		}
	}

	oldIdx, newIdx := -1, -1
	for i := range d.Notes {
		if d.Notes[i].AcademicYear != year {
			continue
		}
		if d.Notes[i].Subject == oldName {
			oldIdx = i
		} else if d.Notes[i].Subject == newName {
			newIdx = i
		}
	}
	if oldIdx >= 0 {
		if newIdx >= 0 {
			if d.Notes[newIdx].Teacher == "" {
				d.Notes[newIdx].Teacher = d.Notes[oldIdx].Teacher
			}
			if d.Notes[newIdx].TargetGrade == 0 {
				d.Notes[newIdx].TargetGrade = d.Notes[oldIdx].TargetGrade
			}
			if d.Notes[newIdx].Credits == 0 {
				d.Notes[newIdx].Credits = d.Notes[oldIdx].Credits
			}
			if d.Notes[oldIdx].Notes != "" {
				if d.Notes[newIdx].Notes == "" {
					d.Notes[newIdx].Notes = d.Notes[oldIdx].Notes
				} else if !strings.Contains(d.Notes[newIdx].Notes, d.Notes[oldIdx].Notes) {
					d.Notes[newIdx].Notes += "; " + d.Notes[oldIdx].Notes
				}
			}
			d.Notes[newIdx].UpdatedAt = now
			d.Notes = slices.Delete(d.Notes, oldIdx, oldIdx+1)
		} else {
			d.Notes[oldIdx].Subject = newName
			d.Notes[oldIdx].UpdatedAt = now
			slices.SortFunc(d.Notes, func(a, b SubjectNote) int {
				if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
					return c
				}
				return cmp.Compare(a.Subject, b.Subject)
			})
		}
		updated++
	}

	if updated > 0 {
		d.UpdatedAt = now
	}
	return updated
}

// ActiveYearNotes returns notes belonging to the currently active academic year.
func (d *Diary) ActiveYearNotes() []SubjectNote {
	year := d.ActiveYear()
	out := make([]SubjectNote, 0)
	for _, n := range d.Notes {
		if n.AcademicYear == year {
			out = append(out, n)
		}
	}
	return out
}

// GetSubjectNote retrieves the note, goal, and credits attached to subject in the active academic year.
func (d *Diary) GetSubjectNote(subject string) (SubjectNote, bool) {
	year := d.ActiveYear()
	subject = strings.TrimSpace(subject)
	for _, n := range d.Notes {
		if n.AcademicYear == year && n.Subject == subject {
			return n, true
		}
	}
	return SubjectNote{}, false
}

// UpsertSubjectNote creates or updates a subject note/goal/credits in the active year, or deletes it if all empty.
// Returns (changed, deleted).
func (d *Diary) UpsertSubjectNote(subject, teacher, notes string, targetGrade int, credits float64, now time.Time) (changed, deleted bool) {
	now = resolveNow(now)
	year := d.ActiveYear()
	spec := d.ActiveYearConfig().ScaleSpec()
	subject = strings.TrimSpace(subject)
	teacher = strings.TrimSpace(teacher)
	notes = strings.TrimSpace(notes)
	credits = NormalizeCredits(credits)
	if targetGrade < spec.MinGoal || targetGrade > spec.Max {
		targetGrade = 0
	}
	if subject == "" {
		return false, false
	}
	if teacher == "" && notes == "" && targetGrade == 0 && credits == 0 {
		if d.DeleteSubjectNote(subject, now) {
			return true, true
		}
		return false, false
	}

	for i := range d.Notes {
		if d.Notes[i].AcademicYear == year && d.Notes[i].Subject == subject {
			d.Notes[i].Teacher = teacher
			d.Notes[i].Notes = notes
			d.Notes[i].TargetGrade = targetGrade
			d.Notes[i].Credits = credits
			d.Notes[i].UpdatedAt = now
			d.UpdatedAt = now
			return true, false
		}
	}
	d.Notes = append(d.Notes, SubjectNote{
		AcademicYear: year,
		Subject:      subject,
		Teacher:      teacher,
		Notes:        notes,
		TargetGrade:  targetGrade,
		Credits:      credits,
		UpdatedAt:    now,
	})
	slices.SortFunc(d.Notes, func(a, b SubjectNote) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.Subject, b.Subject)
	})
	d.UpdatedAt = now
	return true, false
}

func (d *Diary) DeleteSubjectNote(subject string, now time.Time) bool {
	year := d.ActiveYear()
	subject = strings.TrimSpace(subject)
	for i := range d.Notes {
		if d.Notes[i].AcademicYear == year && d.Notes[i].Subject == subject {
			d.Notes = slices.Delete(d.Notes, i, i+1)
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

// AddStudySession logs a standalone or linked focus session.
func (d *Diary) AddStudySession(in StudySessionInput, now time.Time) int {
	now = resolveNow(now)
	completedAt := resolveNow(in.CompletedAt)
	targetKind := strings.ToLower(strings.TrimSpace(in.TargetKind))
	targetID := in.TargetID
	targetTitle := strings.TrimSpace(in.TargetTitle)
	if targetKind != TargetKindHW && targetKind != TargetKindExam {
		targetKind = ""
		targetID = 0
		targetTitle = ""
	}
	id := d.nextSessionID()
	d.StudySessions = append(d.StudySessions, StudySession{
		ID:          id,
		Subject:     strings.TrimSpace(in.Subject),
		Minutes:     in.Minutes,
		Notes:       strings.TrimSpace(in.Notes),
		TargetKind:  targetKind,
		TargetID:    targetID,
		TargetTitle: targetTitle,
		CompletedAt: completedAt,
	})
	d.UpdatedAt = now
	return id
}

// UpdateStudySessionByID edits subject, duration, and notes of an existing study session.
func (d *Diary) UpdateStudySessionByID(id int, in StudySessionInput, now time.Time) bool {
	if in.Minutes < 1 || in.Minutes > 600 {
		return false
	}
	for i := range d.StudySessions {
		if d.StudySessions[i].ID == id {
			d.StudySessions[i].Subject = strings.TrimSpace(in.Subject)
			d.StudySessions[i].Minutes = in.Minutes
			d.StudySessions[i].Notes = strings.TrimSpace(in.Notes)
			if !in.CompletedAt.IsZero() {
				d.StudySessions[i].CompletedAt = in.CompletedAt
			}
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

// StudyTargetKey identifies a linked HW or Exam for O(1) focus-minute lookups.
type StudyTargetKey struct {
	Kind string
	ID   int
}

// StudyMinutesByTarget aggregates total focus minutes per (TargetKind, TargetID) in a single O(S) pass.
func (d *Diary) StudyMinutesByTarget() map[StudyTargetKey]int {
	out := make(map[StudyTargetKey]int)
	for _, s := range d.StudySessions {
		if s.TargetKind != "" && s.TargetID > 0 && s.Minutes > 0 {
			out[StudyTargetKey{Kind: s.TargetKind, ID: s.TargetID}] += s.Minutes
		}
	}
	return out
}

func (d *Diary) StudySessionsOnDate(dateStr, subject string) []StudySession {
	filterSubj := strings.TrimSpace(subject)
	res := make([]StudySession, 0)
	for _, s := range d.StudySessions {
		if s.Minutes <= 0 {
			continue
		}
		if filterSubj != "" && s.Subject != filterSubj {
			continue
		}
		if s.CompletedAt.In(time.Local).Format("2006-01-02") == dateStr {
			res = append(res, s)
		}
	}
	slices.SortStableFunc(res, func(a, b StudySession) int {
		if c := b.CompletedAt.Compare(a.CompletedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return res
}

func (d *Diary) DeleteStudySessionByID(id int, now time.Time) bool {
	for i := range d.StudySessions {
		if d.StudySessions[i].ID == id {
			d.StudySessions = slices.Delete(d.StudySessions, i, i+1)
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

func (d *Diary) RecentStudySessions(query string) []StudySession {
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]StudySession, 0, len(d.StudySessions))
	for _, s := range d.StudySessions {
		if q != "" &&
			!strings.Contains(strings.ToLower(s.Subject), q) &&
			!strings.Contains(strings.ToLower(s.Notes), q) &&
			!strings.Contains(strings.ToLower(s.TargetTitle), q) {
			continue
		}
		res = append(res, s)
	}
	slices.SortStableFunc(res, func(a, b StudySession) int {
		if !a.CompletedAt.Equal(b.CompletedAt) {
			if a.CompletedAt.After(b.CompletedAt) {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return res
}

// GetGradeByID retrieves a grade by its ID.
func (d *Diary) GetGradeByID(id int) (Grade, bool) {
	for _, g := range d.Grades {
		if g.ID == id {
			return g, true
		}
	}
	return Grade{}, false
}

// AddGrade records a weighted numeric grade scoped to in.AcademicYear (or active year).
func (d *Diary) AddGrade(in GradeInput, now time.Time) int {
	now = resolveNow(now)
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	yc := d.YearConfigFor(year)
	spec := yc.ScaleSpec()
	date := resolveNow(in.Date)
	period := in.Period
	if period < 1 || period > yc.PeriodCount() {
		period = DefaultPeriod(date, yc.PeriodMode)
	}
	val := max(spec.Min, min(spec.Max, in.Value))

	id := d.nextGradeID()
	d.Grades = append(d.Grades, Grade{
		ID:           id,
		AcademicYear: year,
		Subject:      strings.TrimSpace(in.Subject),
		Value:        val,
		Weight:       NormalizeWeight(in.Weight),
		Period:       period,
		Category:     NormalizeGradeCategory(in.Category),
		Comment:      strings.TrimSpace(in.Comment),
		Draft:        in.Draft,
		Date:         date,
	})
	d.UpdatedAt = now
	return id
}

func (d *Diary) UpdateGradeByID(id int, in GradeInput, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.Grades {
		if d.Grades[i].ID == id {
			yc := d.YearConfigFor(d.Grades[i].AcademicYear)
			spec := yc.ScaleSpec()
			d.Grades[i].Subject = strings.TrimSpace(in.Subject)
			d.Grades[i].Value = max(spec.Min, min(spec.Max, in.Value))
			d.Grades[i].Weight = NormalizeWeight(in.Weight)
			if in.Period >= 1 && in.Period <= yc.PeriodCount() {
				d.Grades[i].Period = in.Period
			}
			d.Grades[i].Category = NormalizeGradeCategory(in.Category)
			d.Grades[i].Comment = strings.TrimSpace(in.Comment)
			d.Grades[i].Draft = in.Draft
			if !in.Date.IsZero() {
				d.Grades[i].Date = in.Date
			}
			d.UpdatedAt = now
			return true
		}
	}
	return false
}

func (d *Diary) ToggleGradeDraftByID(id int, now time.Time) bool {
	for i := range d.Grades {
		if d.Grades[i].ID == id {
			d.Grades[i].Draft = !d.Grades[i].Draft
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

func (d *Diary) DeleteGradeByID(id int, now time.Time) bool {
	for i := range d.Grades {
		if d.Grades[i].ID == id {
			d.Grades = slices.Delete(d.Grades, i, i+1)
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

// Bulk operations for multi-select workflows.

func idSet(ids []int) map[int]struct{} {
	m := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		m[id] = struct{}{}
	}
	return m
}

func (d *Diary) DeleteGradesBulk(gradeIDs, remarkIDs []int, now time.Time) int {
	gSet := idSet(gradeIDs)
	rSet := idSet(remarkIDs)
	origG, origR := len(d.Grades), len(d.Remarks)
	if len(gSet) > 0 {
		d.Grades = slices.DeleteFunc(d.Grades, func(g Grade) bool {
			_, ok := gSet[g.ID]
			return ok
		})
	}
	if len(rSet) > 0 {
		d.Remarks = slices.DeleteFunc(d.Remarks, func(r Remark) bool {
			_, ok := rSet[r.ID]
			return ok
		})
	}
	removed := (origG - len(d.Grades)) + (origR - len(d.Remarks))
	if removed > 0 {
		d.UpdatedAt = resolveNow(now)
	}
	return removed
}

func (d *Diary) ToggleDraftBulk(gradeIDs []int, now time.Time) int {
	gSet := idSet(gradeIDs)
	changed := 0
	for i := range d.Grades {
		if _, ok := gSet[d.Grades[i].ID]; ok {
			d.Grades[i].Draft = !d.Grades[i].Draft
			changed++
		}
	}
	if changed > 0 {
		d.UpdatedAt = resolveNow(now)
	}
	return changed
}

func (d *Diary) MoveGradesToPeriod(gradeIDs, remarkIDs []int, period int, now time.Time) int {
	maxP := d.ActiveYearConfig().PeriodCount()
	if period < 1 || period > maxP {
		return 0
	}
	gSet := idSet(gradeIDs)
	rSet := idSet(remarkIDs)
	moved := 0
	for i := range d.Grades {
		if _, ok := gSet[d.Grades[i].ID]; ok && d.Grades[i].Period != period {
			d.Grades[i].Period = period
			moved++
		}
	}
	for i := range d.Remarks {
		if _, ok := rSet[d.Remarks[i].ID]; ok && d.Remarks[i].Period != period {
			d.Remarks[i].Period = period
			moved++
		}
	}
	if moved > 0 {
		d.UpdatedAt = resolveNow(now)
	}
	return moved
}

func (d *Diary) DeleteHomeworksBulk(hwIDs []int, now time.Time) int {
	hSet := idSet(hwIDs)
	orig := len(d.Homeworks)
	d.Homeworks = slices.DeleteFunc(d.Homeworks, func(h Homework) bool {
		_, ok := hSet[h.ID]
		return ok
	})
	removed := orig - len(d.Homeworks)
	if removed > 0 {
		d.UpdatedAt = resolveNow(now)
	}
	return removed
}

func (d *Diary) CompleteHomeworksBulk(hwIDs []int, now time.Time) int {
	now = resolveNow(now)
	changed := 0
	for _, id := range hwIDs {
		hw, ok := d.GetHomeworkByID(id)
		if !ok || hw.Done {
			continue
		}
		if toggled, _, _ := d.ToggleHomeworkByID(id, now); toggled {
			changed++
		}
	}
	return changed
}

func (d *Diary) DeleteExamsBulk(examIDs []int, now time.Time) int {
	eSet := idSet(examIDs)
	orig := len(d.Exams)
	d.Exams = slices.DeleteFunc(d.Exams, func(ex Exam) bool {
		_, ok := eSet[ex.ID]
		return ok
	})
	removed := orig - len(d.Exams)
	if removed > 0 {
		d.UpdatedAt = resolveNow(now)
	}
	return removed
}

func (d *Diary) SetExamsPreparedBulk(examIDs []int, prepared bool, now time.Time) int {
	eSet := idSet(examIDs)
	changed := 0
	for i := range d.Exams {
		if _, ok := eSet[d.Exams[i].ID]; ok && d.Exams[i].Prepared != prepared {
			d.Exams[i].Prepared = prepared
			changed++
		}
	}
	if changed > 0 {
		d.UpdatedAt = resolveNow(now)
	}
	return changed
}

// AddRemark appends a standalone teacher remark (!) scoped to in.AcademicYear (or active year).
func (d *Diary) AddRemark(in RemarkInput, now time.Time) int {
	now = resolveNow(now)
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	yc := d.YearConfigFor(year)
	date := resolveNow(in.Date)
	period := in.Period
	if period < 1 || period > yc.PeriodCount() {
		period = DefaultPeriod(date, yc.PeriodMode)
	}
	id := d.nextRemarkID()
	d.Remarks = append(d.Remarks, Remark{
		ID:           id,
		AcademicYear: year,
		Subject:      strings.TrimSpace(in.Subject),
		Period:       period,
		Text:         strings.TrimSpace(in.Text),
		Resolved:     in.Resolved,
		Date:         date,
	})
	d.UpdatedAt = now
	return id
}

func (d *Diary) UpdateRemarkByID(id int, in RemarkInput, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.Remarks {
		if d.Remarks[i].ID == id {
			yc := d.YearConfigFor(d.Remarks[i].AcademicYear)
			d.Remarks[i].Subject = strings.TrimSpace(in.Subject)
			if in.Period >= 1 && in.Period <= yc.PeriodCount() {
				d.Remarks[i].Period = in.Period
			}
			d.Remarks[i].Text = strings.TrimSpace(in.Text)
			d.Remarks[i].Resolved = in.Resolved
			if !in.Date.IsZero() {
				d.Remarks[i].Date = in.Date
			}
			d.UpdatedAt = now
			return true
		}
	}
	return false
}

func (d *Diary) ToggleRemarkResolvedByID(id int, now time.Time) bool {
	for i := range d.Remarks {
		if d.Remarks[i].ID == id {
			d.Remarks[i].Resolved = !d.Remarks[i].Resolved
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

func (d *Diary) DeleteRemarkByID(id int, now time.Time) bool {
	for i := range d.Remarks {
		if d.Remarks[i].ID == id {
			d.Remarks = slices.Delete(d.Remarks, i, i+1)
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

func (d *Diary) AddHomework(in HomeworkInput, now time.Time) int {
	now = resolveNow(now)
	id := d.nextHWID()
	d.Homeworks = append(d.Homeworks, Homework{
		ID:         id,
		Subject:    strings.TrimSpace(in.Subject),
		Task:       strings.TrimSpace(in.Task),
		DueDate:    strings.TrimSpace(in.DueDate),
		Priority:   in.Priority,
		Done:       false,
		Recurrence: NormalizeRecurrence(in.Recurrence),
		Created:    now,
	})
	d.UpdatedAt = now
	return id
}

func (d *Diary) UpdateHomeworkByID(id int, in HomeworkInput, now time.Time) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == id {
			d.Homeworks[i].Subject = strings.TrimSpace(in.Subject)
			d.Homeworks[i].Task = strings.TrimSpace(in.Task)
			d.Homeworks[i].DueDate = strings.TrimSpace(in.DueDate)
			d.Homeworks[i].Priority = in.Priority
			d.Homeworks[i].Recurrence = NormalizeRecurrence(in.Recurrence)
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

func (d *Diary) GetHomeworkByID(id int) (Homework, bool) {
	for _, h := range d.Homeworks {
		if h.ID == id {
			return h, true
		}
	}
	return Homework{}, false
}

// ToggleHomeworkByID flips a homework's Done state. Completing a recurring assignment
// atomically spawns the next occurrence with reset subtasks (unless one already exists for that due date).
func (d *Diary) ToggleHomeworkByID(id int, now time.Time) (ok, spawned bool, spawnedID int) {
	now = resolveNow(now)
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == id {
			wasDone := d.Homeworks[i].Done
			d.Homeworks[i].Done = !wasDone
			if !wasDone && d.Homeworks[i].Recurrence != RecurrenceNone {
				src := d.Homeworks[i]
				nextDue := NextRecurrenceDate(src.DueDate, src.Recurrence, now)
				duplicateExists := false
				for _, other := range d.Homeworks {
					if !other.Done && other.ID != src.ID &&
						other.Subject == src.Subject &&
						other.Task == src.Task &&
						other.Recurrence == src.Recurrence &&
						other.DueDate == nextDue {
						duplicateExists = true
						break
					}
				}
				if !duplicateExists {
					newID := d.nextHWID()
					var clonedSubs []Subtask
					if len(src.Subtasks) > 0 {
						clonedSubs = make([]Subtask, len(src.Subtasks))
						for j, st := range src.Subtasks {
							clonedSubs[j] = Subtask{ID: j + 1, Title: st.Title, Done: false}
						}
					}
					d.Homeworks = append(d.Homeworks, Homework{
						ID:         newID,
						Subject:    src.Subject,
						Task:       src.Task,
						DueDate:    nextDue,
						Priority:   src.Priority,
						Done:       false,
						Recurrence: src.Recurrence,
						Subtasks:   clonedSubs,
						Created:    now,
					})
					spawned = true
					spawnedID = newID
				}
			}
			d.UpdatedAt = now
			return true, spawned, spawnedID
		}
	}
	return false, false, 0
}

func (d *Diary) AddSubtask(hwID int, title string, now time.Time) (int, bool) {
	title = strings.TrimSpace(title)
	if title == "" {
		return 0, false
	}
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == hwID {
			nextID := 1
			for _, st := range d.Homeworks[i].Subtasks {
				if st.ID >= nextID {
					nextID = st.ID + 1
				}
			}
			d.Homeworks[i].Subtasks = append(d.Homeworks[i].Subtasks, Subtask{
				ID:    nextID,
				Title: title,
				Done:  false,
			})
			d.UpdatedAt = resolveNow(now)
			return nextID, true
		}
	}
	return 0, false
}

// UpdateSubtaskTitle renames an existing subtask inside a homework item.
func (d *Diary) UpdateSubtaskTitle(hwID, subID int, title string, now time.Time) bool {
	title = strings.TrimSpace(title)
	if title == "" {
		return false
	}
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == hwID {
			for j := range d.Homeworks[i].Subtasks {
				if d.Homeworks[i].Subtasks[j].ID == subID {
					d.Homeworks[i].Subtasks[j].Title = title
					d.UpdatedAt = resolveNow(now)
					return true
				}
			}
			return false
		}
	}
	return false
}

// MoveSubtask shifts a subtask up (delta < 0) or down (delta > 0) by one position.
func (d *Diary) MoveSubtask(hwID, subID, delta int, now time.Time) bool {
	if delta == 0 {
		return false
	}
	step := 1
	if delta < 0 {
		step = -1
	}
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == hwID {
			subs := d.Homeworks[i].Subtasks
			for j := range subs {
				if subs[j].ID == subID {
					target := j + step
					if target < 0 || target >= len(subs) {
						return false
					}
					subs[j], subs[target] = subs[target], subs[j]
					d.UpdatedAt = resolveNow(now)
					return true
				}
			}
			return false
		}
	}
	return false
}

func (d *Diary) ToggleSubtask(hwID, subID int, now time.Time) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == hwID {
			for j := range d.Homeworks[i].Subtasks {
				if d.Homeworks[i].Subtasks[j].ID == subID {
					d.Homeworks[i].Subtasks[j].Done = !d.Homeworks[i].Subtasks[j].Done
					d.UpdatedAt = resolveNow(now)
					return true
				}
			}
			return false
		}
	}
	return false
}

func (d *Diary) DeleteSubtask(hwID, subID int, now time.Time) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == hwID {
			for j := range d.Homeworks[i].Subtasks {
				if d.Homeworks[i].Subtasks[j].ID == subID {
					d.Homeworks[i].Subtasks = slices.Delete(d.Homeworks[i].Subtasks, j, j+1)
					d.UpdatedAt = resolveNow(now)
					return true
				}
			}
			return false
		}
	}
	return false
}

func (d *Diary) ToggleHomeworkPriorityByID(id int, now time.Time) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == id {
			d.Homeworks[i].Priority = !d.Homeworks[i].Priority
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

func (d *Diary) DeleteHomeworkByID(id int, now time.Time) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == id {
			d.Homeworks = slices.Delete(d.Homeworks, i, i+1)
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

func (d *Diary) ClearDoneHomeworks(now time.Time) int {
	origLen := len(d.Homeworks)
	d.Homeworks = slices.DeleteFunc(d.Homeworks, func(h Homework) bool {
		return h.Done
	})
	removed := origLen - len(d.Homeworks)
	if removed > 0 {
		d.UpdatedAt = resolveNow(now)
	}
	return removed
}

// GetExamByID retrieves an exam by its ID.
func (d *Diary) GetExamByID(id int) (Exam, bool) {
	for _, ex := range d.Exams {
		if ex.ID == id {
			return ex, true
		}
	}
	return Exam{}, false
}

func (d *Diary) AddExam(in ExamInput, now time.Time) int {
	now = resolveNow(now)
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		kind = "Test"
	}
	id := d.nextExamID()
	d.Exams = append(d.Exams, Exam{
		ID:       id,
		Subject:  strings.TrimSpace(in.Subject),
		Title:    strings.TrimSpace(in.Title),
		Kind:     kind,
		Date:     strings.TrimSpace(in.Date),
		Room:     strings.TrimSpace(in.Room),
		Notes:    strings.TrimSpace(in.Notes),
		Prepared: false,
		Created:  now,
	})
	d.UpdatedAt = now
	return id
}

func (d *Diary) UpdateExamByID(id int, in ExamInput, now time.Time) bool {
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		kind = "Test"
	}
	for i := range d.Exams {
		if d.Exams[i].ID == id {
			d.Exams[i].Subject = strings.TrimSpace(in.Subject)
			d.Exams[i].Title = strings.TrimSpace(in.Title)
			d.Exams[i].Kind = kind
			d.Exams[i].Date = strings.TrimSpace(in.Date)
			d.Exams[i].Room = strings.TrimSpace(in.Room)
			d.Exams[i].Notes = strings.TrimSpace(in.Notes)
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

func (d *Diary) ToggleExamPreparedByID(id int, now time.Time) bool {
	for i := range d.Exams {
		if d.Exams[i].ID == id {
			d.Exams[i].Prepared = !d.Exams[i].Prepared
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

func (d *Diary) DeleteExamByID(id int, now time.Time) bool {
	for i := range d.Exams {
		if d.Exams[i].ID == id {
			d.Exams = slices.Delete(d.Exams, i, i+1)
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

func (d *Diary) FilterExams(query string, hidePast bool, now time.Time) []Exam {
	now = resolveNow(now)
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]Exam, 0, len(d.Exams))
	for _, ex := range d.Exams {
		days, ok := DaysUntilDue(ex.Date, now)
		if hidePast && ok && days < 0 {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(ex.Subject), q) &&
			!strings.Contains(strings.ToLower(ex.Title), q) &&
			!strings.Contains(strings.ToLower(ex.Kind), q) &&
			!strings.Contains(strings.ToLower(ex.Notes), q) {
			continue
		}
		res = append(res, ex)
	}

	slices.SortStableFunc(res, func(a, b Exam) int {
		da, oka := DaysUntilDue(a.Date, now)
		db, okb := DaysUntilDue(b.Date, now)
		pastA := oka && da < 0
		pastB := okb && db < 0
		if pastA != pastB {
			if !pastA {
				return -1
			}
			return 1
		}
		if a.Date != b.Date {
			if pastA {
				return cmp.Compare(b.Date, a.Date)
			}
			return cmp.Compare(a.Date, b.Date)
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return res
}

// GetLessonByID retrieves a lesson by its ID.
func (d *Diary) GetLessonByID(id int) (Lesson, bool) {
	for _, l := range d.Schedule {
		if l.ID == id {
			return l, true
		}
	}
	return Lesson{}, false
}

func (d *Diary) AddLesson(in LessonInput, now time.Time) int {
	day := in.Day
	if day < 0 || day >= WeekdayCount {
		day = 0
	}
	startTime := strings.TrimSpace(in.StartTime)
	if mins, ok := parseClockMinutes(startTime); ok {
		startTime = formatClockMinutes(mins)
	}
	id := d.nextLessonID()
	d.Schedule = append(d.Schedule, Lesson{
		ID:         id,
		Day:        day,
		StartTime:  startTime,
		Subject:    strings.TrimSpace(in.Subject),
		Room:       strings.TrimSpace(in.Room),
		WeekParity: NormalizeWeekParity(in.WeekParity),
	})
	d.UpdatedAt = resolveNow(now)
	return id
}

func (d *Diary) UpdateLessonByID(id int, in LessonInput, now time.Time) bool {
	startTime := strings.TrimSpace(in.StartTime)
	if mins, ok := parseClockMinutes(startTime); ok {
		startTime = formatClockMinutes(mins)
	}
	for i := range d.Schedule {
		if d.Schedule[i].ID == id {
			if in.Day >= 0 && in.Day < WeekdayCount {
				d.Schedule[i].Day = in.Day
			}
			d.Schedule[i].StartTime = startTime
			d.Schedule[i].Subject = strings.TrimSpace(in.Subject)
			d.Schedule[i].Room = strings.TrimSpace(in.Room)
			d.Schedule[i].WeekParity = NormalizeWeekParity(in.WeekParity)
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

// CycleLessonParityByID cycles a lesson's week parity: All -> Odd -> Even -> All.
func (d *Diary) CycleLessonParityByID(id int, now time.Time) (int, bool) {
	for i := range d.Schedule {
		if d.Schedule[i].ID == id {
			next := (NormalizeWeekParity(d.Schedule[i].WeekParity) + 1) % 3
			d.Schedule[i].WeekParity = next
			d.UpdatedAt = resolveNow(now)
			return next, true
		}
	}
	return WeekAll, false
}

// CopyDaySchedule clones lessons from fromDay onto toDay, skipping exact duplicates already on toDay.
func (d *Diary) CopyDaySchedule(fromDay, toDay int, now time.Time) int {
	if fromDay < 0 || fromDay >= WeekdayCount || toDay < 0 || toDay >= WeekdayCount || fromDay == toDay {
		return 0
	}
	src := d.LessonsForDay(fromDay, WeekAll)
	if len(src) == 0 {
		return 0
	}
	type lessonKey struct {
		start   string
		subject string
		parity  int
	}
	existing := make(map[lessonKey]struct{})
	for _, l := range d.LessonsForDay(toDay, WeekAll) {
		existing[lessonKey{start: l.StartTime, subject: strings.ToLower(l.Subject), parity: l.WeekParity}] = struct{}{}
	}
	added := 0
	for _, l := range src {
		k := lessonKey{start: l.StartTime, subject: strings.ToLower(l.Subject), parity: l.WeekParity}
		if _, dup := existing[k]; dup {
			continue
		}
		d.AddLesson(LessonInput{
			Day:        toDay,
			StartTime:  l.StartTime,
			Subject:    l.Subject,
			Room:       l.Room,
			WeekParity: l.WeekParity,
		}, now)
		existing[k] = struct{}{}
		added++
	}
	return added
}

func (d *Diary) DeleteLessonByID(id int, now time.Time) bool {
	for i := range d.Schedule {
		if d.Schedule[i].ID == id {
			d.Schedule = slices.Delete(d.Schedule, i, i+1)
			d.UpdatedAt = resolveNow(now)
			return true
		}
	}
	return false
}

// LessonsForDay returns lessons for weekday matching weekParity (WeekAll returns all).
func (d *Diary) LessonsForDay(day, weekParity int) []Lesson {
	weekParity = NormalizeWeekParity(weekParity)
	res := make([]Lesson, 0)
	for _, l := range d.Schedule {
		if l.Day != day {
			continue
		}
		if weekParity != WeekAll && l.WeekParity != WeekAll && l.WeekParity != weekParity {
			continue
		}
		res = append(res, l)
	}
	slices.SortFunc(res, func(a, b Lesson) int {
		if c := cmp.Compare(a.StartTime, b.StartTime); c != 0 {
			return c
		}
		if c := cmp.Compare(a.WeekParity, b.WeekParity); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return res
}

func (d *Diary) FilterGrades(period int, query string, sortMode GradeSortMode) []Grade {
	year := d.ActiveYear()
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]Grade, 0, len(d.Grades))
	for _, g := range d.Grades {
		if g.AcademicYear != year {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(g.Subject), q) &&
			!strings.Contains(strings.ToLower(g.Category), q) &&
			!strings.Contains(strings.ToLower(g.Comment), q) {
			continue
		}
		res = append(res, g)
	}

	slices.SortStableFunc(res, func(a, b Grade) int {
		switch sortMode {
		case SortBySubjectAsc:
			if c := cmp.Compare(a.Subject, b.Subject); c != 0 {
				return c
			}
			return b.Date.Compare(a.Date)
		case SortByValueDesc:
			if c := cmp.Compare(b.Value, a.Value); c != 0 {
				return c
			}
			return cmp.Compare(b.Weight, a.Weight)
		case SortByWeightDesc:
			if c := cmp.Compare(b.Weight, a.Weight); c != 0 {
				return c
			}
			return cmp.Compare(b.Value, a.Value)
		default:
			if c := b.Date.Compare(a.Date); c != 0 {
				return c
			}
			return cmp.Compare(b.ID, a.ID)
		}
	})
	return res
}

func (d *Diary) FilterGradesAndRemarks(period int, query string, sortMode GradeSortMode) []GradeListEntry {
	grades := d.FilterGrades(period, query, sortMode)
	remarks := d.FilterRemarks(period, query)

	res := make([]GradeListEntry, 0, len(grades)+len(remarks))
	for _, g := range grades {
		res = append(res, GradeListEntry{IsRemark: false, Grade: g})
	}
	for _, r := range remarks {
		res = append(res, GradeListEntry{IsRemark: true, Remark: r})
	}

	slices.SortStableFunc(res, func(a, b GradeListEntry) int {
		switch sortMode {
		case SortBySubjectAsc:
			if c := cmp.Compare(a.Subject(), b.Subject()); c != 0 {
				return c
			}
			return b.Date().Compare(a.Date())
		case SortByValueDesc:
			if a.IsRemark != b.IsRemark {
				if !a.IsRemark {
					return -1
				}
				return 1
			}
			if !a.IsRemark {
				if c := cmp.Compare(b.Grade.Value, a.Grade.Value); c != 0 {
					return c
				}
				return cmp.Compare(b.Grade.Weight, a.Grade.Weight)
			}
			return b.Date().Compare(a.Date())
		case SortByWeightDesc:
			if a.IsRemark != b.IsRemark {
				if !a.IsRemark {
					return -1
				}
				return 1
			}
			if !a.IsRemark {
				if c := cmp.Compare(b.Grade.Weight, a.Grade.Weight); c != 0 {
					return c
				}
				return cmp.Compare(b.Grade.Value, a.Grade.Value)
			}
			return b.Date().Compare(a.Date())
		default:
			if c := b.Date().Compare(a.Date()); c != 0 {
				return c
			}
			if a.IsRemark != b.IsRemark {
				if a.IsRemark {
					return -1
				}
				return 1
			}
			return cmp.Compare(b.ID(), a.ID())
		}
	})
	return res
}

func (d *Diary) FilterHomeworks(query string, hideDone bool) []Homework {
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]Homework, 0, len(d.Homeworks))
	for _, h := range d.Homeworks {
		if hideDone && h.Done {
			continue
		}
		if q != "" {
			matched := strings.Contains(strings.ToLower(h.Subject), q) ||
				strings.Contains(strings.ToLower(h.Task), q)
			if !matched {
				for _, st := range h.Subtasks {
					if strings.Contains(strings.ToLower(st.Title), q) {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		res = append(res, h)
	}
	slices.SortStableFunc(res, func(a, b Homework) int {
		if a.Done != b.Done {
			if !a.Done {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(a.DueDate, b.DueDate); c != 0 {
			return c
		}
		if a.Priority != b.Priority {
			if a.Priority {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return res
}
