package domain

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	// CurrentSchemaVersion identifies the SQLite/JSON schema (user_version = 22).
	// Forward migrations are maintained starting from v18 -> v19 -> v20 -> v21 -> v22; older (< v18) DBs are quarantined.
	CurrentSchemaVersion = 22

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

	// Subject grading calculation modes.
	SyllabusModePoints     = "points"     // Classic per-grade weighted average
	SyllabusModeCategories = "categories" // Category rubric percentage weights (e.g. HW 20%, Test 50%, Exam 30%)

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

	// Exam preparation topic mastery statuses.
	TopicStatusTodo     = "todo"
	TopicStatusProgress = "progress"
	TopicStatusMastered = "mastered"

	// Mutation origin labels for persistent Undo/Redo log.
	OriginTUI  = "TUI"
	OriginTG   = "TG"
	OriginCLI  = "CLI"
	OriginWeb  = "WEB"
	OriginMCP  = "MCP"
	OriginSync = "SYNC"

	// AttendanceUnexcusedWarnThreshold triggers a warning when unexcused missed lessons reach this count.
	AttendanceUnexcusedWarnThreshold = 3

	// DefaultLessonDurationMin is used when a lesson's start time does not match any BellSlot.
	DefaultLessonDurationMin = 45

	// Default Pomodoro focus goals (minutes).
	DefaultFocusDailyGoalMin  = 60
	DefaultFocusWeeklyGoalMin = 300

	// SM-2 defaults for spaced repetition cards.
	DefaultSM2Ease = 2.50
	MinSM2Ease     = 1.30
)

// AllGradeCategories lists the canonical non-empty grade work categories in display order.
var AllGradeCategories = []string{
	GradeCatHW,
	GradeCatClasswork,
	GradeCatQuiz,
	GradeCatTest,
	GradeCatExam,
}

// GradeSortMode determines the ordering of entries in the grades table.
type GradeSortMode int

const (
	SortByDateDesc GradeSortMode = iota
	SortBySubjectAsc
	SortByValueDesc
	SortByWeightDesc
)

// StatsSortMode determines the ordering of subjects on the Statistics tab.
type StatsSortMode int

const (
	StatsSortSubject StatsSortMode = iota
	StatsSortAvgDesc
	StatsSortAvgAsc
	StatsSortRisk
	StatsSortDrift
	StatsSortCredits
)

const StatsSortCount = 6

func resolveNow(now time.Time) time.Time {
	if now.IsZero() {
		return time.Now()
	}
	return now
}

func resolveLocation(t time.Time) *time.Location {
	if loc := t.Location(); loc != nil {
		return loc
	}
	return time.Local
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
	_, isoWeek := resolveNow(t).ISOWeek()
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
	mo := resolveNow(t).Month()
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
	local := resolveNow(t)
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

// NormalizeSyllabusMode canonicalizes a subject's grading calculation mode.
func NormalizeSyllabusMode(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case SyllabusModeCategories, "rubric", "category", "cat":
		return SyllabusModeCategories
	default:
		return SyllabusModePoints
	}
}

// NormalizeTopicStatus validates an ExamTopic status (default: todo).
func NormalizeTopicStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case TopicStatusProgress, "in_progress", "wip":
		return TopicStatusProgress
	case TopicStatusMastered, "done", "ok":
		return TopicStatusMastered
	default:
		return TopicStatusTodo
	}
}

// NextTopicStatus cycles todo -> progress -> mastered -> todo.
func NextTopicStatus(s string) string {
	switch NormalizeTopicStatus(s) {
	case TopicStatusTodo:
		return TopicStatusProgress
	case TopicStatusProgress:
		return TopicStatusMastered
	default:
		return TopicStatusTodo
	}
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
	localNow := resolveNow(now)
	loc := resolveLocation(localNow)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)

	base, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(dueStr), loc)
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
		return 1.0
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

// NormalizeTags cleans, deduplicates, and canonicalizes homework tags (stripping leading '#').
func NormalizeTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(tags))
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		t := strings.ToLower(strings.TrimLeft(strings.TrimSpace(raw), "#"))
		if t == "" {
			continue
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// DaysUntilDue returns calendar days from now (evaluated in now's location) until dueStr (YYYY-MM-DD).
func DaysUntilDue(dueStr string, now time.Time) (int, bool) {
	due, err := time.Parse("2006-01-02", strings.TrimSpace(dueStr))
	if err != nil {
		return 0, false
	}
	localNow := resolveNow(now)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.UTC)
	dueUTC := time.Date(due.Year(), due.Month(), due.Day(), 0, 0, 0, 0, time.UTC)
	return int(dueUTC.Sub(today).Hours() / 24), true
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

// Subject is the canonical per-academic-year subject directory entry referenced by all records.
type Subject struct {
	ID              int                `json:"id"`
	AcademicYear    string             `json:"academic_year"`
	Name            string             `json:"name"`
	Teacher         string             `json:"teacher,omitempty"`
	Color           string             `json:"color,omitempty"`
	Credits         float64            `json:"credits,omitzero"`
	TargetGrade100  int                `json:"target_grade_100,omitzero"`
	SyllabusMode    string             `json:"syllabus_mode,omitempty"`    // "points" (default) or "categories"
	CategoryWeights map[string]float64 `json:"category_weights,omitempty"` // relative percentages per category
	DropLowest      int                `json:"drop_lowest,omitzero"`       // 0..10 worst grades dropped per period
	Notes           string             `json:"notes,omitempty"`
	AttestationType string             `json:"attestation_type,omitempty"` // university: "exam" | "credit" | "diff_credit"
	MaxPoints       float64            `json:"max_points,omitzero"`        // university BRS max points (default 100)
	BRSPass         float64            `json:"brs_pass,omitzero"`          // university pass/credit threshold (default 60)
	BRSGood         float64            `json:"brs_good,omitzero"`          // university good (4) threshold (default 75)
	BRSExcellent    float64            `json:"brs_excellent,omitzero"`     // university excellent (5) threshold (default 90)
	RetakesCount    int                `json:"retakes_count,omitzero"`     // university retake counter
	SessionDate     string             `json:"session_date,omitempty"`     // university exam/credit date YYYY-MM-DD
	SessionRoom     string             `json:"session_room,omitempty"`     // university exam room
	Checkpoints     []CourseCheckpoint `json:"checkpoints,omitempty"`      // university BRS modules/labs/colloquiums
	UpdatedAt       time.Time          `json:"updated_at"`
}

// HasMetadata reports whether the subject has any user-edited teacher/goal/credits/syllabus/drop/notes.
func (s Subject) HasMetadata() bool {
	return s.Teacher != "" || s.Notes != "" || s.TargetGrade100 > 0 || s.Credits > 0 ||
		s.DropLowest > 0 || NormalizeSyllabusMode(s.SyllabusMode) == SyllabusModeCategories ||
		len(s.CategoryWeights) > 0 || s.Color != "" || s.AttestationType != "" ||
		len(s.Checkpoints) > 0 || s.SessionDate != "" || s.RetakesCount > 0
}

// SubjectMetaInput carries parameters for updating a subject's metadata, goal, credits, and rubric.
type SubjectMetaInput struct {
	AcademicYear    string // optional; defaults to ActiveYear()
	Name            string
	Teacher         string
	Color           string
	Credits         float64
	TargetGrade100  int
	SyllabusMode    string
	CategoryWeights map[string]float64
	DropLowest      int
	Notes           string
	AttestationType string
	MaxPoints       float64
	BRSPass         float64
	BRSGood         float64
	BRSExcellent    float64
	RetakesCount    int
	SessionDate     string
	SessionRoom     string
	Checkpoints     []CourseCheckpoint
}

// BellSlot maps a lesson number to its exact start and end times (HH:MM) for an academic year.
type BellSlot struct {
	AcademicYear string `json:"academic_year"`
	LessonNumber int    `json:"lesson_number"`
	StartTime    string `json:"start_time"` // HH:MM
	EndTime      string `json:"end_time"`   // HH:MM
}

// DefaultBellSchedule returns a standard 7-lesson school bell schedule scoped to year.
func DefaultBellSchedule(year string) []BellSlot {
	return []BellSlot{
		{AcademicYear: year, LessonNumber: 1, StartTime: "08:30", EndTime: "09:15"},
		{AcademicYear: year, LessonNumber: 2, StartTime: "09:25", EndTime: "10:10"},
		{AcademicYear: year, LessonNumber: 3, StartTime: "10:25", EndTime: "11:10"},
		{AcademicYear: year, LessonNumber: 4, StartTime: "11:25", EndTime: "12:10"},
		{AcademicYear: year, LessonNumber: 5, StartTime: "12:25", EndTime: "13:10"},
		{AcademicYear: year, LessonNumber: 6, StartTime: "13:20", EndTime: "14:05"},
		{AcademicYear: year, LessonNumber: 7, StartTime: "14:15", EndTime: "15:00"},
	}
}

// PeriodRange defines exact start and end dates (and optional portal display name) for one academic period.
type PeriodRange struct {
	AcademicYear string `json:"academic_year"`
	Period       int    `json:"period"`
	Name         string `json:"name,omitempty"`
	StartDate    string `json:"start_date"` // YYYY-MM-DD
	EndDate      string `json:"end_date"`   // YYYY-MM-DD
}

// Holiday defines a school break or vacation interval during which live lessons and alerts pause
// and focus streaks are protected.
type Holiday struct {
	ID           int    `json:"id"`
	AcademicYear string `json:"academic_year"`
	Name         string `json:"name"`
	StartDate    string `json:"start_date"` // YYYY-MM-DD
	EndDate      string `json:"end_date"`   // YYYY-MM-DD
}

// HolidayInput carries parameters for creating or updating a Holiday.
type HolidayInput struct {
	AcademicYear string
	Name         string
	StartDate    string
	EndDate      string
}

// ScheduleOverride records a single-date cancellation, substitution, room/time change, or extra lesson.
type ScheduleOverride struct {
	ID           int    `json:"id"`
	AcademicYear string `json:"academic_year"`
	Date         string `json:"date"`               // YYYY-MM-DD
	LessonID     int    `json:"lesson_id,omitzero"` // 0 = extra one-off lesson; >0 = overrides base Lesson.ID
	Canceled     bool   `json:"canceled,omitzero"`
	StartTime    string `json:"start_time,omitempty"` // HH:MM
	SubjectID    int    `json:"subject_id,omitzero"`
	Subject      string `json:"subject,omitempty"`
	Room         string `json:"room,omitempty"`
	Notes        string `json:"notes,omitempty"`
}

// ScheduleOverrideInput carries parameters for adding or updating a ScheduleOverride.
type ScheduleOverrideInput struct {
	AcademicYear string
	Date         string
	LessonID     int
	Canceled     bool
	StartTime    string
	Subject      string
	Room         string
	Notes        string
}

// TimerState persists a running or paused Pomodoro timer across restarts and TUI/Telegram/Web sync.
type TimerState struct {
	Running      bool      `json:"running"`
	OnBreak      bool      `json:"on_break"`
	PresetIdx    int       `json:"preset_idx"`
	PlannedMin   int       `json:"planned_min,omitzero"`
	RemainingSec int       `json:"remaining_sec"`
	Deadline     time.Time `json:"deadline,omitzero"`
	SubjectID    int       `json:"subject_id,omitzero"`
	Subject      string    `json:"subject,omitempty"`
	TargetKind   string    `json:"target_kind,omitempty"`
	TargetID     int       `json:"target_id,omitzero"`
	TargetTitle  string    `json:"target_title,omitempty"`
	UpdatedAt    time.Time `json:"updated_at,omitzero"`
}

// FocusGoalProgress summarizes daily and weekly focus progress against user-configured goals.
type FocusGoalProgress struct {
	TodayMinutes   int  `json:"today_minutes"`
	DailyGoalMin   int  `json:"daily_goal_min"`
	DailyPercent   int  `json:"daily_percent"`
	DailyRemaining int  `json:"daily_remaining_min"`
	DailyMet       bool `json:"daily_met"`
	WeekMinutes    int  `json:"week_minutes"`
	WeeklyGoalMin  int  `json:"weekly_goal_min"`
	WeeklyPercent  int  `json:"weekly_percent"`
	WeekRemaining  int  `json:"weekly_remaining_min"`
	WeeklyMet      bool `json:"weekly_met"`
	StreakDays     int  `json:"streak_days"`
	BestStreakDays int  `json:"best_streak_days"`
}

// YearConfig owns the grading scale, period mode, thresholds, and period weights for one academic year.
type YearConfig struct {
	Year          string     `json:"year"`
	GradingScale  string     `json:"grading_scale"`           // "5", "10", "12", "100", "gpa4"
	PeriodMode    string     `json:"period_mode"`             // "quarters", "trimesters", "semesters"
	Thresholds    [3]float64 `json:"thresholds"`              // [0]=Pass, [1]=Good, [2]=Excellent
	PeriodWeights [4]float64 `json:"period_weights,omitzero"` // relative weight of each period (default 1.0)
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

// GoalThresholdHundredths returns the exact hundredths threshold required for PeriodGrade >= goal100.
func (y YearConfig) GoalThresholdHundredths(goal100 int) int {
	spec := y.ScaleSpec()
	switch spec.ID {
	case Scale5:
		switch {
		case goal100 >= 500:
			return y.ThresholdHundredths(3)
		case goal100 >= 400:
			return y.ThresholdHundredths(2)
		case goal100 >= 300:
			return y.ThresholdHundredths(1)
		default:
			return max(spec.Min100, goal100)
		}
	case ScaleGPA4:
		switch {
		case goal100 >= 385:
			return y.ThresholdHundredths(3)
		case goal100 >= 285:
			return y.ThresholdHundredths(2)
		case goal100 >= 185:
			return y.ThresholdHundredths(1)
		case goal100 >= 85:
			return 50
		default:
			return max(spec.Min100, goal100)
		}
	default:
		base := max(spec.Min100, goal100-50)
		for tier := 1; tier <= 3; tier++ {
			thr100 := y.ThresholdHundredths(tier)
			thrCeilInt := ((thr100 + 99) / 100) * 100
			if goal100 == thrCeilInt && thr100 > base {
				base = thr100
			}
		}
		return base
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
			Tier:          1,
			TargetMark100: spec.TargetMarks100[0],
			Threshold:     y.Thresholds[0],
			Options100:    []int{spec.QuickMarks100[3], spec.QuickMarks100[2], spec.QuickMarks100[1]},
			MarginMark100: spec.MarginMarks100[0],
		},
		{
			Tier:          2,
			TargetMark100: spec.TargetMarks100[1],
			Threshold:     y.Thresholds[1],
			Options100:    []int{spec.QuickMarks100[3], spec.QuickMarks100[2]},
			MarginMark100: spec.MarginMarks100[1],
		},
		{
			Tier:          3,
			TargetMark100: spec.TargetMarks100[2],
			Threshold:     y.Thresholds[2],
			Options100:    []int{spec.QuickMarks100[3]},
			MarginMark100: spec.MarginMarks100[2],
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
	Language             string  `json:"language"`                        // "en" or "ru"
	Theme                string  `json:"theme"`                           // built-in or custom theme name
	OperationalYear      string  `json:"operational_year"`                // shared working year for Bot / CLI / default TUI view
	WeightProfile        string  `json:"weight_profile"`                  // "school", "university", "flat"
	LessonDurationMin    int     `json:"lesson_duration_min"`             // 15..180, default 45
	Notifications        bool    `json:"notifications"`                   // true = OS Pomodoro alerts enabled
	FocusDailyGoalMin    int     `json:"focus_daily_goal_min"`            // 0 = disabled, default 60
	FocusWeeklyGoalMin   int     `json:"focus_weekly_goal_min"`           // 0 = disabled, default 300
	RestWeekdays         []int   `json:"rest_weekdays"`                   // 0=Mon..6=Sun protected from streak decay
	UseTimeCalibration   bool    `json:"use_time_calibration,omitzero"`   // apply Pomodoro actual/est calibration in WeekStudyPlan
	ReviewAlgorithm      string  `json:"review_algorithm,omitempty"`      // "sm2" (default) or "fsrs6"
	FSRSDesiredRetention float64 `json:"fsrs_desired_retention,omitzero"` // 0.70..0.97, default 0.90
	AcademicMode         string  `json:"academic_mode,omitempty"`         // "school" (default) or "university"
}

// DefaultSettings returns default global settings.
func DefaultSettings(now time.Time) Settings {
	year := DefaultAcademicYear(now)
	return Settings{
		Language:           "en",
		Theme:              "auto",
		OperationalYear:    year,
		WeightProfile:      WeightProfileSchool,
		LessonDurationMin:  DefaultLessonDurationMin,
		Notifications:      true,
		FocusDailyGoalMin:  DefaultFocusDailyGoalMin,
		FocusWeeklyGoalMin: DefaultFocusWeeklyGoalMin,
		RestWeekdays:       []int{6}, // Sunday protected by default
	}
}

// Equal compares two Settings structs by value (including RestWeekdays slice).
func (s Settings) Equal(other Settings) bool {
	if s.Language != other.Language || s.Theme != other.Theme ||
		s.OperationalYear != other.OperationalYear || s.WeightProfile != other.WeightProfile ||
		s.LessonDurationMin != other.LessonDurationMin || s.Notifications != other.Notifications ||
		s.FocusDailyGoalMin != other.FocusDailyGoalMin || s.FocusWeeklyGoalMin != other.FocusWeeklyGoalMin ||
		s.UseTimeCalibration != other.UseTimeCalibration ||
		s.ReviewAlgorithm != other.ReviewAlgorithm || s.FSRSDesiredRetention != other.FSRSDesiredRetention ||
		s.AcademicMode != other.AcademicMode ||
		len(s.RestWeekdays) != len(other.RestWeekdays) {
		return false
	}
	for i := range s.RestWeekdays {
		if s.RestWeekdays[i] != other.RestWeekdays[i] {
			return false
		}
	}
	return true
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

	s.OperationalYear = NormalizeAcademicYear(s.OperationalYear, now)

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
	switch strings.ToLower(strings.TrimSpace(s.ReviewAlgorithm)) {
	case ReviewAlgoFSRS6:
		s.ReviewAlgorithm = ReviewAlgoFSRS6
	case "", ReviewAlgoSM2:
		s.ReviewAlgorithm = ReviewAlgoSM2
	default:
		s.ReviewAlgorithm = ReviewAlgoSM2
	}
	if s.FSRSDesiredRetention == 0 || math.IsNaN(s.FSRSDesiredRetention) || math.IsInf(s.FSRSDesiredRetention, 0) {
		s.FSRSDesiredRetention = DefaultFSRSRetention
	} else {
		s.FSRSDesiredRetention = max(MinFSRSRetention, min(MaxFSRSRetention, math.Round(s.FSRSDesiredRetention*100)/100))
	}
	if s.RestWeekdays != nil {
		seen := [7]bool{}
		clean := make([]int, 0, len(s.RestWeekdays))
		for _, wd := range s.RestWeekdays {
			if wd >= 0 && wd <= 6 && !seen[wd] {
				seen[wd] = true
				clean = append(clean, wd)
			}
		}
		s.RestWeekdays = clean
	} else {
		s.RestWeekdays = []int{}
	}
}

// Grade represents a single numeric/fractional weighted academic mark stored in hundredths (Value100).
type Grade struct {
	ID           int       `json:"id"`
	SyncUID      string    `json:"sync_uid,omitempty"`
	AcademicYear string    `json:"academic_year"`
	SubjectID    int       `json:"subject_id"`
	Subject      string    `json:"subject"`
	Value100     int       `json:"value_100"`
	Weight       float64   `json:"weight"` // 0.1..10.0
	Period       int       `json:"period"` // 1..PeriodCount
	Category     string    `json:"category,omitempty"`
	Comment      string    `json:"comment,omitempty"`
	Draft        bool      `json:"draft,omitzero"`
	Date         time.Time `json:"date"`
	UpdatedAt    time.Time `json:"updated_at,omitzero"`
}

// GradeInput carries parameters for adding or updating a Grade.
type GradeInput struct {
	AcademicYear string // optional; defaults to ActiveYear()
	Subject      string
	Value100     int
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
	SyncUID      string    `json:"sync_uid,omitempty"`
	AcademicYear string    `json:"academic_year"`
	SubjectID    int       `json:"subject_id"`
	Subject      string    `json:"subject"`
	Period       int       `json:"period"`
	Text         string    `json:"text"`
	Topic        string    `json:"topic,omitempty"`
	Resolved     bool      `json:"resolved,omitzero"`
	Date         time.Time `json:"date"`
	UpdatedAt    time.Time `json:"updated_at,omitzero"`
}

// RemarkInput carries parameters for adding or updating a Remark.
type RemarkInput struct {
	AcademicYear string // optional; defaults to ActiveYear()
	Subject      string
	Period       int
	Text         string
	Topic        string
	Resolved     bool
	Date         time.Time
}

// Attendance represents an absence or tardiness record stored separately from grades.
type Attendance struct {
	ID           int       `json:"id"`
	SyncUID      string    `json:"sync_uid,omitempty"`
	AcademicYear string    `json:"academic_year"`
	SubjectID    int       `json:"subject_id"`
	Subject      string    `json:"subject"`
	Period       int       `json:"period"`
	Kind         string    `json:"kind"`    // "absent", "excused", "sick", "late"
	Lessons      int       `json:"lessons"` // 1..10
	Reason       string    `json:"reason,omitempty"`
	Date         time.Time `json:"date"`
	UpdatedAt    time.Time `json:"updated_at,omitzero"`
}

// AttendanceInput carries parameters for adding or updating an Attendance record.
type AttendanceInput struct {
	AcademicYear string // optional; defaults to ActiveYear()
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
	Dropped  bool // true if excluded by subject's DropLowest rule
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

// Subtask represents a single checklist item inside a Homework assignment,
// optionally carrying a milestone due date and time estimate.
type Subtask struct {
	ID         int    `json:"id"`
	Title      string `json:"title"`
	Done       bool   `json:"done"`
	DueDate    string `json:"due_date,omitempty"`   // optional YYYY-MM-DD milestone deadline
	EstMinutes int    `json:"est_minutes,omitzero"` // optional 0 = unset, 1..1440
}

// Homework represents a year-scoped assignment with due date, priority, optional recurrence,
// estimated effort, tags, material link, and subtask checklist.
type Homework struct {
	ID                  int       `json:"id"`
	SyncUID             string    `json:"sync_uid,omitempty"`
	AcademicYear        string    `json:"academic_year"`
	SubjectID           int       `json:"subject_id"`
	Subject             string    `json:"subject"`
	Task                string    `json:"task"`
	DueDate             string    `json:"due_date"` // YYYY-MM-DD
	Priority            bool      `json:"priority"`
	Done                bool      `json:"done"`
	Recurrence          string    `json:"recurrence,omitempty"` // "", "weekly", "biweekly", "weekdays"
	EstMinutes          int       `json:"est_minutes,omitzero"` // 0 = unset, 1..1440
	Tags                []string  `json:"tags,omitempty"`
	Link                string    `json:"link,omitempty"`
	Notes               string    `json:"notes,omitempty"`
	DismissedAssessment bool      `json:"dismissed_assessment,omitzero"`
	Subtasks            []Subtask `json:"subtasks,omitempty"`
	Created             time.Time `json:"created"`
	UpdatedAt           time.Time `json:"updated_at,omitzero"`
}

// NearestMilestone returns the earliest undone subtask that has an explicit DueDate.
func (h Homework) NearestMilestone() (Subtask, bool) {
	var best Subtask
	found := false
	for _, st := range h.Subtasks {
		if st.Done || strings.TrimSpace(st.DueDate) == "" {
			continue
		}
		if !found || st.DueDate < best.DueDate || (st.DueDate == best.DueDate && st.ID < best.ID) {
			best = st
			found = true
		}
	}
	return best, found
}

// HomeworkInput carries parameters for adding or updating a Homework item.
type HomeworkInput struct {
	AcademicYear        string
	Subject             string
	Task                string
	DueDate             string
	Priority            bool
	Recurrence          string
	EstMinutes          int
	Tags                []string
	Link                string
	Notes               string
	DismissedAssessment *bool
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

// Exam represents a year-scoped upcoming test, quiz, or exam with a countdown.
type Exam struct {
	ID           int       `json:"id"`
	SyncUID      string    `json:"sync_uid,omitempty"`
	AcademicYear string    `json:"academic_year"`
	SubjectID    int       `json:"subject_id"`
	Subject      string    `json:"subject"`
	Title        string    `json:"title"`
	Kind         string    `json:"kind"`
	Date         string    `json:"date"` // YYYY-MM-DD
	Room         string    `json:"room,omitempty"`
	Notes        string    `json:"notes,omitempty"`
	Prepared     bool      `json:"prepared"`
	Created      time.Time `json:"created"`
	UpdatedAt    time.Time `json:"updated_at,omitzero"`
}

// ExamInput carries parameters for adding or updating an Exam.
type ExamInput struct {
	AcademicYear string
	Subject      string
	Title        string
	Kind         string
	Date         string
	Room         string
	Notes        string
}

// ExamTopic tracks mastery of one syllabus topic or task type in an ExamPrepTrack.
type ExamTopic struct {
	ID     int    `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"` // "todo", "progress", "mastered"
}

// MockMistake records one error made during a practice exam attempt, optionally linked to an ExamTopic.
type MockMistake struct {
	TopicID     int    `json:"topic_id,omitzero"`
	TopicTitle  string `json:"topic_title,omitempty"`
	Note        string `json:"note"`
	CardCreated bool   `json:"card_created,omitzero"`
}

// MockAttempt logs one practice exam / mock test attempt inside an ExamPrepTrack.
type MockAttempt struct {
	ID          int           `json:"id"`
	Date        string        `json:"date"` // YYYY-MM-DD
	RawScore    int           `json:"raw_score,omitzero"`
	ScaledScore int           `json:"scaled_score"`
	DurationMin int           `json:"duration_min,omitzero"`
	DurationSec int           `json:"duration_sec,omitzero"`
	Notes       string        `json:"notes,omitempty"`
	Mistakes    []MockMistake `json:"mistakes,omitempty"`
	RecordedAt  time.Time     `json:"recorded_at"`
}

// ExamPrepTrack tracks long-term exam preparation (ЕГЭ / ОГЭ / SAT / University session).
type ExamPrepTrack struct {
	ID           int           `json:"id"`
	AcademicYear string        `json:"academic_year"`
	ExamID       int           `json:"exam_id,omitzero"`
	SubjectID    int           `json:"subject_id,omitzero"`
	Subject      string        `json:"subject"`
	Title        string        `json:"title"`
	ExamType     string        `json:"exam_type,omitempty"` // e.g. "ЕГЭ", "ОГЭ", "SAT", "Session"
	TargetScore  int           `json:"target_score"`
	MaxScore     int           `json:"max_score"`
	ExamDate     string        `json:"exam_date,omitempty"` // YYYY-MM-DD
	Topics       []ExamTopic   `json:"topics,omitempty"`
	Mocks        []MockAttempt `json:"mocks,omitempty"`
	UpdatedAt    time.Time     `json:"updated_at"`
}

// MasteryStats returns (mastered, inProgress, total, percentMastered).
func (t ExamPrepTrack) MasteryStats() (mastered, inProgress, total, pct int) {
	total = len(t.Topics)
	for _, top := range t.Topics {
		switch NormalizeTopicStatus(top.Status) {
		case TopicStatusMastered:
			mastered++
		case TopicStatusProgress:
			inProgress++
		}
	}
	if total > 0 {
		pct = (mastered * 100) / total
	}
	return mastered, inProgress, total, pct
}

// LatestMock returns the most recently dated mock attempt if any exist.
func (t ExamPrepTrack) LatestMock() (MockAttempt, bool) {
	if len(t.Mocks) == 0 {
		return MockAttempt{}, false
	}
	best := t.Mocks[0]
	for _, m := range t.Mocks[1:] {
		if m.Date > best.Date || (m.Date == best.Date && m.ID > best.ID) {
			best = m
		}
	}
	return best, true
}

// ExamPrepTrackInput carries parameters for creating or updating an ExamPrepTrack.
type ExamPrepTrackInput struct {
	AcademicYear string
	ExamID       int
	Subject      string
	Title        string
	ExamType     string
	TargetScore  int
	MaxScore     int
	ExamDate     string
}

// MockAttemptInput carries parameters for logging a practice exam attempt.
type MockAttemptInput struct {
	Date        string
	RawScore    int
	ScaledScore int
	DurationMin int
	DurationSec int
	Notes       string
	Mistakes    []MockMistake
}

// ReviewCard is an error-journal / SM-2 v2 spaced repetition flashcard (supports Cloze {{ans}} / {{ans::hint}}).
type ReviewCard struct {
	ID                int       `json:"id"`
	SyncUID           string    `json:"sync_uid,omitempty"`
	AcademicYear      string    `json:"academic_year"`
	SubjectID         int       `json:"subject_id,omitzero"`
	Subject           string    `json:"subject"`
	Deck              string    `json:"deck,omitempty"`
	Tags              []string  `json:"tags,omitempty"`
	Prompt            string    `json:"prompt"`
	Answer            string    `json:"answer"`
	SourceGradeID     int       `json:"source_grade_id,omitzero"`
	SourceExamID      int       `json:"source_exam_id,omitzero"`
	SourcePrepTrackID int       `json:"source_prep_track_id,omitzero"`
	SourceMockID      int       `json:"source_mock_id,omitzero"`
	ExamTrackID       int       `json:"exam_track_id,omitzero"`
	TopicID           int       `json:"topic_id,omitzero"`
	IntervalDays      int       `json:"interval_days"`
	EaseFactor        float64   `json:"ease_factor"` // >= 1.30, default 2.50
	Repetitions       int       `json:"repetitions"`
	Lapses            int       `json:"lapses,omitzero"`
	TotalReviews      int       `json:"total_reviews,omitzero"`
	Scheduler         string    `json:"scheduler,omitempty"` // "", "sm2", or "fsrs6"
	Stability         float64   `json:"stability,omitzero"`  // FSRS-6 memory stability (days)
	Difficulty        float64   `json:"difficulty,omitzero"` // FSRS-6 difficulty [1..10]
	State             string    `json:"state,omitempty"`     // "", "new", "learning", "review", "relearning"
	NextReview        string    `json:"next_review"`         // YYYY-MM-DD
	LastReview        time.Time `json:"last_review,omitzero"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at,omitzero"`
}

// ReviewCardInput carries parameters for creating or editing a ReviewCard.
type ReviewCardInput struct {
	AcademicYear      string
	Subject           string
	Deck              string
	Tags              []string
	Prompt            string
	Answer            string
	SourceGradeID     int
	SourceExamID      int
	SourcePrepTrackID int
	SourceMockID      int
	ExamTrackID       int
	TopicID           int
}

// Lesson represents a weekly or bi-weekly class slot (0=every week, 1=odd/numerator, 2=even/denominator).
type Lesson struct {
	ID           int       `json:"id"`
	SyncUID      string    `json:"sync_uid,omitempty"`
	AcademicYear string    `json:"academic_year"`
	Day          int       `json:"day"`        // 0=Mon .. 5=Sat
	StartTime    string    `json:"start_time"` // HH:MM
	SubjectID    int       `json:"subject_id"`
	Subject      string    `json:"subject"`
	Room         string    `json:"room,omitempty"`
	WeekParity   int       `json:"week_parity,omitzero"` // 0=all, 1=odd, 2=even
	UpdatedAt    time.Time `json:"updated_at,omitzero"`
}

// LessonInput carries parameters for adding or updating a Lesson.
type LessonInput struct {
	AcademicYear string
	Day          int
	StartTime    string
	Subject      string
	Room         string
	WeekParity   int
}

// EffectiveLesson represents a resolved lesson for a specific calendar date after applying ScheduleOverrides.
type EffectiveLesson struct {
	Lesson
	Overridden bool   `json:"overridden,omitzero"`
	OverrideID int    `json:"override_id,omitzero"`
	Extra      bool   `json:"extra,omitzero"`
	Notes      string `json:"notes,omitempty"`
}

// StudySession records a completed Pomodoro or manual study block, optionally linked to a HW or Exam.
// An empty Subject represents general (non-subject-specific) study.
type StudySession struct {
	ID           int       `json:"id"`
	SyncUID      string    `json:"sync_uid,omitempty"`
	AcademicYear string    `json:"academic_year"`
	SubjectID    int       `json:"subject_id,omitzero"`
	Subject      string    `json:"subject"`
	Minutes      int       `json:"minutes"`
	Notes        string    `json:"notes,omitempty"`
	TargetKind   string    `json:"target_kind,omitempty"`
	TargetID     int       `json:"target_id,omitzero"`
	TargetTitle  string    `json:"target_title,omitempty"`
	CompletedAt  time.Time `json:"completed_at"`
	UpdatedAt    time.Time `json:"updated_at,omitzero"`
}

// StudySessionInput carries parameters for recording or updating a study session.
type StudySessionInput struct {
	AcademicYear string
	Subject      string
	Minutes      int
	Notes        string
	TargetKind   string
	TargetID     int
	TargetTitle  string
	CompletedAt  time.Time
}

// PeriodSnapshotSubject stores frozen per-subject stats captured at the end of an academic period.
type PeriodSnapshotSubject struct {
	Subject        string  `json:"subject"`
	Count          int     `json:"count"`
	WeightedSum    int64   `json:"weighted_sum_10000"`
	TotalWeight    int64   `json:"total_weight_100"`
	Average        float64 `json:"average"`
	PeriodGrade100 int     `json:"period_grade_100"`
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

// WeeklyReview records a completed Guided Weekly Review session for an ISO week.
type WeeklyReview struct {
	ID              int       `json:"id"`
	SyncUID         string    `json:"sync_uid,omitempty"`
	AcademicYear    string    `json:"academic_year"`
	WeekStart       string    `json:"week_start"` // YYYY-MM-DD (Monday of ISO week)
	CompletedAt     time.Time `json:"completed_at"`
	HealthScore     int       `json:"health_score"`
	FocusMinutes    int       `json:"focus_minutes"`
	GradesCount     int       `json:"grades_count"`
	DoneHomeworks   int       `json:"done_homeworks"`
	OverdueResolved int       `json:"overdue_resolved,omitzero"`
	WinNote         string    `json:"win_note,omitempty"`
	FocusNote       string    `json:"focus_note,omitempty"`
	UpdatedAt       time.Time `json:"updated_at,omitzero"`
}

// SyncTombstone records a deleted entity for deterministic LWW multi-device sync.
type SyncTombstone struct {
	EntityType string    `json:"entity_type"`
	EntityID   int       `json:"entity_id"`
	EntityUID  string    `json:"entity_uid,omitempty"`
	DeletedAt  time.Time `json:"deleted_at"`
}

// WeeklyReviewInput carries parameters for recording a WeeklyReview.
type WeeklyReviewInput struct {
	AcademicYear    string
	WeekStart       string
	HealthScore     int
	FocusMinutes    int
	GradesCount     int
	DoneHomeworks   int
	OverdueResolved int
	WinNote         string
	FocusNote       string
}

// ReadingItem tracks a textbook, course, PDF, or lecture note series for Reading Pacer.
type ReadingItem struct {
	ID             int       `json:"id"`
	SyncUID        string    `json:"sync_uid,omitempty"`
	AcademicYear   string    `json:"academic_year"`
	Subject        string    `json:"subject"`
	Title          string    `json:"title"`
	Kind           string    `json:"kind"`       // "book", "course", "notes", "pdf"
	UnitLabel      string    `json:"unit_label"` // "pages", "chapters", "lectures", "lessons"
	TotalUnits     int       `json:"total_units"`
	CompletedUnits int       `json:"completed_units"`
	DueDate        string    `json:"due_date,omitempty"` // YYYY-MM-DD
	ExamTrackID    int       `json:"exam_track_id,omitzero"`
	EstMinPerUnit  int       `json:"est_min_per_unit,omitzero"`
	Status         string    `json:"status"` // "active", "done", "paused"
	Link           string    `json:"link,omitempty"`
	Notes          string    `json:"notes,omitempty"`
	UpdatedAt      time.Time `json:"updated_at,omitzero"`
}

// ReadingItemInput carries parameters for creating or updating a ReadingItem.
type ReadingItemInput struct {
	AcademicYear   string
	Subject        string
	Title          string
	Kind           string
	UnitLabel      string
	TotalUnits     int
	CompletedUnits int
	DueDate        string
	ExamTrackID    int
	EstMinPerUnit  int
	Status         string
	Link           string
	Notes          string
}

// PinnedTimebox represents a user-pinned time slot on the daily timeline (drag-and-drop timeboxing).
type PinnedTimebox struct {
	ID           int       `json:"id"`
	SyncUID      string    `json:"sync_uid,omitempty"`
	AcademicYear string    `json:"academic_year"`
	Date         string    `json:"date"`      // YYYY-MM-DD
	StartMin     int       `json:"start_min"` // 0..1439 minutes from midnight
	DurationMin  int       `json:"duration_min"`
	Kind         string    `json:"kind"` // "hw", "milestone", "exam", "review", "reading"
	RefID        int       `json:"ref_id,omitzero"`
	Subject      string    `json:"subject"`
	Title        string    `json:"title"`
	UpdatedAt    time.Time `json:"updated_at,omitzero"`
}

// PinnedTimeboxInput carries parameters for creating or updating a PinnedTimebox.
type PinnedTimeboxInput struct {
	AcademicYear string
	Date         string
	StartMin     int
	DurationMin  int
	Kind         string
	RefID        int
	Subject      string
	Title        string
}
