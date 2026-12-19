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
	// CurrentSchemaVersion identifies the clean v4.0 SQLite/JSON schema (user_version = 5).
	CurrentSchemaVersion = 5

	WeekdayCount   = 6 // Monday (0) through Saturday (5)
	MinWeight      = 0.1
	MaxWeight      = 10.0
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
)

// GradeSortMode determines the ordering of entries in the grades table.
type GradeSortMode int

const (
	SortByDateDesc GradeSortMode = iota
	SortBySubjectAsc
	SortByValueDesc
	SortByWeightDesc
)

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
	_, isoWeek := t.In(time.Local).ISOWeek()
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
	mo := t.In(time.Local).Month()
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
	if t.IsZero() {
		t = time.Now()
	}
	local := t.In(time.Local)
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
	s = strings.ReplaceAll(s, "-", "/")
	return s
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

// NextRecurrenceDate computes the next due date string (YYYY-MM-DD) for a recurring homework item.
func NextRecurrenceDate(dueStr, recurrence string, now time.Time) string {
	base, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(dueStr), time.Local)
	if err != nil {
		if now.IsZero() {
			now = time.Now()
		}
		localNow := now.In(time.Local)
		base = time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.Local)
	}

	switch NormalizeRecurrence(recurrence) {
	case RecurrenceWeekly:
		return base.AddDate(0, 0, 7).Format("2006-01-02")
	case RecurrenceBiweekly:
		return base.AddDate(0, 0, 14).Format("2006-01-02")
	case RecurrenceWeekdays:
		next := base.AddDate(0, 0, 1)
		for next.Weekday() == time.Saturday || next.Weekday() == time.Sunday {
			next = next.AddDate(0, 0, 1)
		}
		return next.Format("2006-01-02")
	default:
		return base.Format("2006-01-02")
	}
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

// NextWeightProfile cycles through School -> University -> Flat weight preset scales.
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

// Settings stores user-configurable preferences, grading scale, period mode, thresholds, and OS alerts.
type Settings struct {
	Language          string     `json:"language"`            // "en" or "ru"
	Theme             string     `json:"theme"`               // built-in or custom theme name
	GradingScale      string     `json:"grading_scale"`       // "5", "10", "12", "100", "gpa4"
	PeriodMode        string     `json:"period_mode"`         // "quarters", "trimesters", "semesters"
	ActiveYear        string     `json:"active_year"`         // e.g. "2026/2027"
	WeightProfile     string     `json:"weight_profile"`      // "school", "university", "flat"
	Thresholds        [3]float64 `json:"thresholds"`          // [0]=Pass, [1]=Good, [2]=Excellent
	LessonDurationMin int        `json:"lesson_duration_min"` // 15..180, default 45
	Notifications     bool       `json:"notifications"`       // true = OS Pomodoro alerts enabled
}

// DefaultSettings returns default v4.0 settings (English, 5-point scale, 4 quarters, alerts ON).
func DefaultSettings() Settings {
	return Settings{
		Language:          "en",
		Theme:             "auto",
		GradingScale:      Scale5,
		PeriodMode:        PeriodModeQuarters,
		ActiveYear:        DefaultAcademicYear(time.Now()),
		WeightProfile:     WeightProfileSchool,
		Thresholds:        GetScaleSpec(Scale5).DefaultThresholds,
		LessonDurationMin: DefaultLessonDurationMin,
		Notifications:     true,
	}
}

// ScaleSpec returns the ScaleSpec for the currently configured grading scale.
func (s Settings) ScaleSpec() ScaleSpec {
	return GetScaleSpec(s.GradingScale)
}

// PeriodCount returns the number of periods per academic year (4, 3, or 2).
func (s Settings) PeriodCount() int {
	return PeriodCount(s.PeriodMode)
}

// ApplyGradingScale switches the grading scale and resets thresholds to that scale's canonical defaults.
func (s *Settings) ApplyGradingScale(scale string) {
	s.GradingScale = NormalizeGradingScale(scale)
	s.Thresholds = GetScaleSpec(s.GradingScale).DefaultThresholds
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

// ThresholdHundredths converts tier threshold (1=Pass, 2=Good, 3=Excellent) to exact integer hundredths.
func (s Settings) ThresholdHundredths(tier int) int {
	if tier < 1 || tier > 3 {
		return 0
	}
	return int(math.Round(s.Thresholds[tier-1] * 100))
}

// ValidThresholds reports whether Thresholds satisfy strict ascending order inside the scale bounds.
func (s Settings) ValidThresholds() bool {
	spec := GetScaleSpec(s.GradingScale)
	t := s.Thresholds
	return t[0] > float64(spec.Min) && t[0] < t[1] && t[1] < t[2] && t[2] <= float64(spec.Max)
}

// Normalize enforces valid invariants across all settings fields.
func (s *Settings) Normalize() {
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

	s.GradingScale = NormalizeGradingScale(s.GradingScale)
	s.PeriodMode = NormalizePeriodMode(s.PeriodMode)
	s.ActiveYear = NormalizeAcademicYear(s.ActiveYear, time.Now())

	switch strings.ToLower(strings.TrimSpace(s.WeightProfile)) {
	case WeightProfileUniversity:
		s.WeightProfile = WeightProfileUniversity
	case WeightProfileFlat:
		s.WeightProfile = WeightProfileFlat
	default:
		s.WeightProfile = WeightProfileSchool
	}

	if !s.ValidThresholds() {
		s.Thresholds = GetScaleSpec(s.GradingScale).DefaultThresholds
	}

	if s.LessonDurationMin < 15 || s.LessonDurationMin > 180 {
		s.LessonDurationMin = DefaultLessonDurationMin
	}
}

// DaysUntilDue returns calendar days from now (evaluated in local timezone) until dueStr (YYYY-MM-DD).
// Negative values indicate the date has already passed.
func DaysUntilDue(dueStr string, now time.Time) (int, bool) {
	due, err := time.Parse("2006-01-02", dueStr)
	if err != nil {
		return 0, false
	}
	localNow := now.In(time.Local)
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

// Remark represents a teacher remark (!) stored separately from grades so it never affects averages.
type Remark struct {
	ID           int       `json:"id"`
	AcademicYear string    `json:"academic_year"`
	Subject      string    `json:"subject"`
	Period       int       `json:"period"` // 1..PeriodCount
	Text         string    `json:"text"`
	Resolved     bool      `json:"resolved,omitempty"`
	Date         time.Time `json:"date"`
}

// Attendance represents an absence or tardiness record stored separately from grades.
type Attendance struct {
	ID           int       `json:"id"`
	AcademicYear string    `json:"academic_year"`
	Subject      string    `json:"subject"`
	Period       int       `json:"period"`  // 1..PeriodCount
	Kind         string    `json:"kind"`    // "absent", "excused", "sick", "late"
	Lessons      int       `json:"lessons"` // class periods affected (1..10)
	Reason       string    `json:"reason,omitempty"`
	Date         time.Time `json:"date"`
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

// Lesson represents a weekly or bi-weekly class slot (0=every week, 1=odd/numerator, 2=even/denominator).
type Lesson struct {
	ID         int    `json:"id"`
	Day        int    `json:"day"`        // 0=Mon .. 5=Sat
	StartTime  string `json:"start_time"` // HH:MM
	Subject    string `json:"subject"`
	Room       string `json:"room,omitempty"`
	WeekParity int    `json:"week_parity,omitempty"` // 0=all, 1=odd, 2=even
}

// SubjectNote stores teacher info, personal target grade (0 = unset), and notes for a subject.
type SubjectNote struct {
	Subject     string    `json:"subject"`
	Teacher     string    `json:"teacher,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	TargetGrade int       `json:"target_grade,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// StudySession records a completed Pomodoro or manual study block, optionally linked to a HW or Exam.
type StudySession struct {
	ID          int       `json:"id"`
	Subject     string    `json:"subject"`
	Minutes     int       `json:"minutes"`
	Notes       string    `json:"notes,omitempty"`
	TargetKind  string    `json:"target_kind,omitempty"`  // "", "hw", or "exam"
	TargetID    int       `json:"target_id,omitempty"`    // Homework.ID or Exam.ID
	TargetTitle string    `json:"target_title,omitempty"` // Snapshot of task/exam title
	CompletedAt time.Time `json:"completed_at"`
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

// PeriodSnapshot archives a closed academic period so retroactive edits never alter historical results.
type PeriodSnapshot struct {
	AcademicYear string                  `json:"academic_year"`
	Period       int                     `json:"period"` // 1..PeriodCount
	FrozenAt     time.Time               `json:"frozen_at"`
	OverallAvg   float64                 `json:"overall_avg"`
	Subjects     []PeriodSnapshotSubject `json:"subjects"`
}

// Diary is the root aggregate holding all user records, bell schedule, snapshots, and settings.
type Diary struct {
	SchemaVersion    int              `json:"schema_version"`
	Owner            string           `json:"owner"`
	Settings         Settings         `json:"settings"`
	Years            []string         `json:"years,omitempty"`
	UpdatedAt        time.Time        `json:"updated_at"`
	NextGradeID      int              `json:"next_grade_id"`
	NextRemarkID     int              `json:"next_remark_id"`
	NextAttendanceID int              `json:"next_attendance_id"`
	NextHWID         int              `json:"next_hw_id"`
	NextLessonID     int              `json:"next_lesson_id"`
	NextExamID       int              `json:"next_exam_id"`
	NextSessionID    int              `json:"next_session_id"`
	Grades           []Grade          `json:"grades"`
	Remarks          []Remark         `json:"remarks,omitempty"`
	Attendance       []Attendance     `json:"attendance,omitempty"`
	Homeworks        []Homework       `json:"homeworks"`
	Schedule         []Lesson         `json:"schedule"`
	BellSchedule     []BellSlot       `json:"bell_schedule,omitempty"`
	Exams            []Exam           `json:"exams"`
	Notes            []SubjectNote    `json:"subject_notes,omitempty"`
	StudySessions    []StudySession   `json:"study_sessions,omitempty"`
	PeriodSnapshots  []PeriodSnapshot `json:"period_snapshots,omitempty"`
}

// NewEmptyDiary creates a clean personal diary initialized with the user's chosen settings and default bells.
func NewEmptyDiary(owner string, cfg Settings) *Diary {
	now := time.Now()
	cfg.Normalize()
	owner = strings.TrimSpace(owner)
	if owner == "" {
		if cfg.Language == "ru" {
			owner = "Ученик"
		} else {
			owner = "Student"
		}
	}
	d := &Diary{
		SchemaVersion:    CurrentSchemaVersion,
		Owner:            owner,
		Settings:         cfg,
		Years:            []string{cfg.ActiveYear},
		UpdatedAt:        now,
		NextGradeID:      1,
		NextRemarkID:     1,
		NextAttendanceID: 1,
		NextHWID:         1,
		NextLessonID:     1,
		NextExamID:       1,
		NextSessionID:    1,
		BellSchedule:     DefaultBellSchedule(),
	}
	d.Normalize()
	return d
}

// NewDemoDiary creates a starter v4.0 dataset localized to lang ("en" default or "ru"),
// showcasing categories, fractional weights, draft forecast, remarks (!), attendance,
// subtasks, recurring homework, bell schedule, bi-weekly lessons, linked sessions, and multi-year history.
func NewDemoDiary(lang string) *Diary {
	now := time.Now()
	cfg := DefaultSettings()
	cfg.Language = lang
	cfg.ActiveYear = DefaultAcademicYear(now)
	cfg.Normalize()

	year := cfg.ActiveYear
	prevYear := DefaultAcademicYear(now.AddDate(-1, 0, 0))
	p := DefaultPeriod(now, cfg.PeriodMode)
	prevP := max(1, p-1)

	if cfg.Language == "ru" {
		return &Diary{
			SchemaVersion:    CurrentSchemaVersion,
			Owner:            "Ученик",
			Settings:         cfg,
			Years:            []string{prevYear, year},
			UpdatedAt:        now,
			NextGradeID:      16,
			NextRemarkID:     2,
			NextAttendanceID: 3,
			NextHWID:         4,
			NextLessonID:     14,
			NextExamID:       4,
			NextSessionID:    15,
			BellSchedule:     DefaultBellSchedule(),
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
				{ID: 2, Subject: "Информатика", Task: "Проверить релиз ediary v4.0", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false, Created: now},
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
				{Subject: "Математика", Teacher: "Иванова Е.В.", TargetGrade: 5, Notes: "Контрольные имеют вес ×2, домашние ×0.5", UpdatedAt: now},
				{Subject: "Физика", Teacher: "Петров А.С.", TargetGrade: 5, Notes: "Добирать баллы на задачах и лабораторных", UpdatedAt: now},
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
	}

	return &Diary{
		SchemaVersion:    CurrentSchemaVersion,
		Owner:            "Student",
		Settings:         cfg,
		Years:            []string{prevYear, year},
		UpdatedAt:        now,
		NextGradeID:      16,
		NextRemarkID:     2,
		NextAttendanceID: 3,
		NextHWID:         4,
		NextLessonID:     14,
		NextExamID:       4,
		NextSessionID:    15,
		BellSchedule:     DefaultBellSchedule(),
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
			{ID: 2, Subject: "Computer Science", Task: "Ship ediary v4.0 release", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false, Created: now},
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
			{Subject: "Mathematics", Teacher: "Dr. Smith", TargetGrade: 5, Notes: "Unit tests carry ×2 weight, homework ×0.5", UpdatedAt: now},
			{Subject: "Physics", Teacher: "Prof. Clark", TargetGrade: 5, Notes: "Focus on lab reports and problem sets", UpdatedAt: now},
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

// Clone creates a deep copy of the diary for immutable Undo/Redo snapshots.
func (d *Diary) Clone() *Diary {
	if d == nil {
		return nil
	}
	cp := *d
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
			cp.PeriodSnapshots[i] = snap
		}
	}
	return &cp
}

// Normalize enforces v4.0 data invariants: defaults, valid ranges, sorted lists, and unique positive IDs.
func (d *Diary) Normalize() {
	now := time.Now()
	d.SchemaVersion = CurrentSchemaVersion
	d.Settings.Normalize()

	if strings.TrimSpace(d.Owner) == "" {
		if d.Settings.Language == "ru" {
			d.Owner = "Ученик"
		} else {
			d.Owner = "Student"
		}
	}

	spec := d.Settings.ScaleSpec()
	maxPeriods := d.Settings.PeriodCount()
	activeYear := d.Settings.ActiveYear

	// Grades
	if d.NextGradeID <= 0 {
		d.NextGradeID = 1
	}
	for _, g := range d.Grades {
		if g.ID >= d.NextGradeID {
			d.NextGradeID = g.ID + 1
		}
	}
	seenGradeIDs := make(map[int]struct{}, len(d.Grades))
	cleanGrades := make([]Grade, 0, len(d.Grades))
	for _, g := range d.Grades {
		g.Subject = strings.TrimSpace(g.Subject)
		if g.Subject == "" {
			continue
		}
		g.AcademicYear = NormalizeAcademicYear(g.AcademicYear, now)
		g.Category = NormalizeGradeCategory(g.Category)
		g.Comment = strings.TrimSpace(g.Comment)
		g.Weight = NormalizeWeight(g.Weight)
		if g.Period < 1 || g.Period > maxPeriods {
			g.Period = max(1, min(maxPeriods, g.Period))
		}
		if g.Date.IsZero() {
			g.Date = now
		}
		if g.Value < spec.Min {
			g.Value = spec.Min
		} else if g.Value > spec.Max {
			g.Value = spec.Max
		}
		if g.ID <= 0 {
			g.ID = d.NextGradeID
			d.NextGradeID++
		} else if _, dup := seenGradeIDs[g.ID]; dup {
			g.ID = d.NextGradeID
			d.NextGradeID++
		}
		seenGradeIDs[g.ID] = struct{}{}
		cleanGrades = append(cleanGrades, g)
	}
	d.Grades = cleanGrades

	// Remarks
	if d.NextRemarkID <= 0 {
		d.NextRemarkID = 1
	}
	for _, r := range d.Remarks {
		if r.ID >= d.NextRemarkID {
			d.NextRemarkID = r.ID + 1
		}
	}
	seenRemarkIDs := make(map[int]struct{}, len(d.Remarks))
	cleanRemarks := make([]Remark, 0, len(d.Remarks))
	for _, r := range d.Remarks {
		r.Subject = strings.TrimSpace(r.Subject)
		r.Text = strings.TrimSpace(r.Text)
		if r.Subject == "" && r.Text == "" {
			continue
		}
		r.AcademicYear = NormalizeAcademicYear(r.AcademicYear, now)
		if r.Period < 1 || r.Period > maxPeriods {
			r.Period = max(1, min(maxPeriods, r.Period))
		}
		if r.Date.IsZero() {
			r.Date = now
		}
		if r.ID <= 0 {
			r.ID = d.NextRemarkID
			d.NextRemarkID++
		} else if _, dup := seenRemarkIDs[r.ID]; dup {
			r.ID = d.NextRemarkID
			d.NextRemarkID++
		}
		seenRemarkIDs[r.ID] = struct{}{}
		cleanRemarks = append(cleanRemarks, r)
	}
	d.Remarks = cleanRemarks

	// Attendance
	if d.NextAttendanceID <= 0 {
		d.NextAttendanceID = 1
	}
	for _, a := range d.Attendance {
		if a.ID >= d.NextAttendanceID {
			d.NextAttendanceID = a.ID + 1
		}
	}
	seenAttIDs := make(map[int]struct{}, len(d.Attendance))
	cleanAtt := make([]Attendance, 0, len(d.Attendance))
	for _, a := range d.Attendance {
		a.Subject = strings.TrimSpace(a.Subject)
		a.Reason = strings.TrimSpace(a.Reason)
		if a.Subject == "" {
			continue
		}
		a.AcademicYear = NormalizeAcademicYear(a.AcademicYear, now)
		a.Kind = NormalizeAttendanceKind(a.Kind)
		if a.Lessons < 1 {
			a.Lessons = 1
		} else if a.Lessons > 10 {
			a.Lessons = 10
		}
		if a.Date.IsZero() {
			a.Date = now
		}
		if a.Period < 1 || a.Period > maxPeriods {
			a.Period = DefaultPeriod(a.Date, d.Settings.PeriodMode)
		}
		if a.ID <= 0 {
			a.ID = d.NextAttendanceID
			d.NextAttendanceID++
		} else if _, dup := seenAttIDs[a.ID]; dup {
			a.ID = d.NextAttendanceID
			d.NextAttendanceID++
		}
		seenAttIDs[a.ID] = struct{}{}
		cleanAtt = append(cleanAtt, a)
	}
	d.Attendance = cleanAtt

	// Homeworks & Subtasks
	if d.NextHWID <= 0 {
		d.NextHWID = 1
	}
	for _, h := range d.Homeworks {
		if h.ID >= d.NextHWID {
			d.NextHWID = h.ID + 1
		}
	}
	seenHWIDs := make(map[int]struct{}, len(d.Homeworks))
	for i := range d.Homeworks {
		d.Homeworks[i].Subject = strings.TrimSpace(d.Homeworks[i].Subject)
		d.Homeworks[i].Task = strings.TrimSpace(d.Homeworks[i].Task)
		d.Homeworks[i].Recurrence = NormalizeRecurrence(d.Homeworks[i].Recurrence)
		if d.Homeworks[i].Created.IsZero() {
			d.Homeworks[i].Created = now
		}
		if d.Homeworks[i].ID <= 0 {
			d.Homeworks[i].ID = d.NextHWID
			d.NextHWID++
		} else if _, dup := seenHWIDs[d.Homeworks[i].ID]; dup {
			d.Homeworks[i].ID = d.NextHWID
			d.NextHWID++
		}
		seenHWIDs[d.Homeworks[i].ID] = struct{}{}

		if len(d.Homeworks[i].Subtasks) > 0 {
			nextSubID := 1
			for _, st := range d.Homeworks[i].Subtasks {
				if st.ID >= nextSubID {
					nextSubID = st.ID + 1
				}
			}
			seenSub := make(map[int]struct{}, len(d.Homeworks[i].Subtasks))
			cleanSubs := make([]Subtask, 0, len(d.Homeworks[i].Subtasks))
			for _, st := range d.Homeworks[i].Subtasks {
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
			d.Homeworks[i].Subtasks = cleanSubs
		}
	}

	// Schedule
	if d.NextLessonID <= 0 {
		d.NextLessonID = 1
	}
	for _, l := range d.Schedule {
		if l.ID >= d.NextLessonID {
			d.NextLessonID = l.ID + 1
		}
	}
	seenLessonIDs := make(map[int]struct{}, len(d.Schedule))
	for i := range d.Schedule {
		d.Schedule[i].Subject = strings.TrimSpace(d.Schedule[i].Subject)
		d.Schedule[i].WeekParity = NormalizeWeekParity(d.Schedule[i].WeekParity)
		if d.Schedule[i].Day < 0 || d.Schedule[i].Day >= WeekdayCount {
			d.Schedule[i].Day = 0
		}
		if d.Schedule[i].ID <= 0 {
			d.Schedule[i].ID = d.NextLessonID
			d.NextLessonID++
		} else if _, dup := seenLessonIDs[d.Schedule[i].ID]; dup {
			d.Schedule[i].ID = d.NextLessonID
			d.NextLessonID++
		}
		seenLessonIDs[d.Schedule[i].ID] = struct{}{}
	}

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
	if d.NextExamID <= 0 {
		d.NextExamID = 1
	}
	for _, ex := range d.Exams {
		if ex.ID >= d.NextExamID {
			d.NextExamID = ex.ID + 1
		}
	}
	seenExamIDs := make(map[int]struct{}, len(d.Exams))
	for i := range d.Exams {
		d.Exams[i].Subject = strings.TrimSpace(d.Exams[i].Subject)
		if strings.TrimSpace(d.Exams[i].Kind) == "" {
			d.Exams[i].Kind = "Test"
		}
		if d.Exams[i].Created.IsZero() {
			d.Exams[i].Created = now
		}
		if d.Exams[i].ID <= 0 {
			d.Exams[i].ID = d.NextExamID
			d.NextExamID++
		} else if _, dup := seenExamIDs[d.Exams[i].ID]; dup {
			d.Exams[i].ID = d.NextExamID
			d.NextExamID++
		}
		seenExamIDs[d.Exams[i].ID] = struct{}{}
	}

	// StudySessions
	if d.NextSessionID <= 0 {
		d.NextSessionID = 1
	}
	for _, s := range d.StudySessions {
		if s.ID >= d.NextSessionID {
			d.NextSessionID = s.ID + 1
		}
	}
	seenSessIDs := make(map[int]struct{}, len(d.StudySessions))
	validSessions := make([]StudySession, 0, len(d.StudySessions))
	for _, s := range d.StudySessions {
		if s.Minutes <= 0 {
			continue
		}
		s.Subject = strings.TrimSpace(s.Subject)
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
			s.ID = d.NextSessionID
			d.NextSessionID++
		} else if _, dup := seenSessIDs[s.ID]; dup {
			s.ID = d.NextSessionID
			d.NextSessionID++
		}
		seenSessIDs[s.ID] = struct{}{}
		validSessions = append(validSessions, s)
	}
	d.StudySessions = validSessions

	// SubjectNotes
	seenNotes := make(map[string]SubjectNote, len(d.Notes))
	for _, n := range d.Notes {
		subj := strings.TrimSpace(n.Subject)
		if subj == "" {
			continue
		}
		n.Subject = subj
		if n.TargetGrade < spec.MinGoal || n.TargetGrade > spec.Max {
			n.TargetGrade = 0
		}
		if n.UpdatedAt.IsZero() {
			n.UpdatedAt = now
		}
		seenNotes[subj] = n
	}
	if len(seenNotes) > 0 {
		d.Notes = make([]SubjectNote, 0, len(seenNotes))
		for _, n := range seenNotes {
			d.Notes = append(d.Notes, n)
		}
		slices.SortFunc(d.Notes, func(a, b SubjectNote) int {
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
		if snap.Period < 1 || snap.Period > 4 {
			continue
		}
		snap.AcademicYear = NormalizeAcademicYear(snap.AcademicYear, now)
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

	// AcademicYears registry (always includes ActiveYear + any years referenced by records).
	yearSet := map[string]struct{}{activeYear: {}}
	for _, y := range d.Years {
		if clean := strings.TrimSpace(y); clean != "" {
			yearSet[NormalizeAcademicYear(clean, now)] = struct{}{}
		}
	}
	for _, g := range d.Grades {
		yearSet[g.AcademicYear] = struct{}{}
	}
	for _, r := range d.Remarks {
		yearSet[r.AcademicYear] = struct{}{}
	}
	for _, a := range d.Attendance {
		yearSet[a.AcademicYear] = struct{}{}
	}
	for _, snap := range d.PeriodSnapshots {
		yearSet[snap.AcademicYear] = struct{}{}
	}
	d.Years = make([]string, 0, len(yearSet))
	for y := range yearSet {
		d.Years = append(d.Years, y)
	}
	slices.Sort(d.Years)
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

// LessonEndTime returns the end time (HH:MM) for a lesson starting at startTime.
// It checks BellSchedule first and falls back to startTime + Settings.LessonDurationMin.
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
func (d *Diary) UpsertBellSlot(lessonNum int, startTime, endTime string) bool {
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
			d.UpdatedAt = time.Now()
			return true
		}
	}
	d.BellSchedule = append(d.BellSchedule, slot)
	slices.SortFunc(d.BellSchedule, func(a, b BellSlot) int {
		return cmp.Compare(a.LessonNumber, b.LessonNumber)
	})
	d.UpdatedAt = time.Now()
	return true
}

// DeleteBellSlot removes a bell schedule slot by lesson number.
func (d *Diary) DeleteBellSlot(lessonNum int) bool {
	for i := range d.BellSchedule {
		if d.BellSchedule[i].LessonNumber == lessonNum {
			d.BellSchedule = slices.Delete(d.BellSchedule, i, i+1)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

// ResetBellSchedule restores the standard 7-lesson bell schedule.
func (d *Diary) ResetBellSchedule() {
	d.BellSchedule = DefaultBellSchedule()
	d.UpdatedAt = time.Now()
}

// AcademicYears returns all registered and referenced academic years sorted ascending.
func (d *Diary) AcademicYears() []string {
	seen := map[string]struct{}{}
	if y := strings.TrimSpace(d.Settings.ActiveYear); y != "" {
		seen[y] = struct{}{}
	}
	for _, y := range d.Years {
		if clean := strings.TrimSpace(y); clean != "" {
			seen[clean] = struct{}{}
		}
	}
	for _, g := range d.Grades {
		if g.AcademicYear != "" {
			seen[g.AcademicYear] = struct{}{}
		}
	}
	for _, r := range d.Remarks {
		if r.AcademicYear != "" {
			seen[r.AcademicYear] = struct{}{}
		}
	}
	for _, a := range d.Attendance {
		if a.AcademicYear != "" {
			seen[a.AcademicYear] = struct{}{}
		}
	}
	for _, snap := range d.PeriodSnapshots {
		if snap.AcademicYear != "" {
			seen[snap.AcademicYear] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for y := range seen {
		out = append(out, y)
	}
	slices.Sort(out)
	return out
}

// AddAcademicYear registers a new academic year (and optionally switches to it if switchActive is true).
func (d *Diary) AddAcademicYear(year string, switchActive bool) (string, bool) {
	clean := strings.TrimSpace(year)
	if clean == "" {
		return "", false
	}
	clean = NormalizeAcademicYear(clean, time.Now())
	if !slices.Contains(d.Years, clean) {
		d.Years = append(d.Years, clean)
		slices.Sort(d.Years)
	}
	if switchActive {
		d.Settings.ActiveYear = clean
	}
	d.UpdatedAt = time.Now()
	return clean, true
}

// SetActiveYear switches the active academic year (auto-registering it if needed).
func (d *Diary) SetActiveYear(year string) bool {
	_, ok := d.AddAcademicYear(year, true)
	return ok
}

// ActiveYear returns the currently active academic year.
func (d *Diary) ActiveYear() string {
	if strings.TrimSpace(d.Settings.ActiveYear) == "" {
		return DefaultAcademicYear(time.Now())
	}
	return d.Settings.ActiveYear
}

// UniqueSubjects returns a sorted list of distinct subjects in the active year and shared sections.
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
	for _, h := range d.Homeworks {
		add(h.Subject)
	}
	for _, l := range d.Schedule {
		add(l.Subject)
	}
	for _, ex := range d.Exams {
		add(ex.Subject)
	}
	for _, n := range d.Notes {
		add(n.Subject)
	}
	for _, s := range d.StudySessions {
		add(s.Subject)
	}
	for _, snap := range d.PeriodSnapshots {
		if snap.AcademicYear == year {
			for _, sub := range snap.Subjects {
				add(sub.Subject)
			}
		}
	}
	res := make([]string, 0, len(seen))
	for s := range seen {
		res = append(res, s)
	}
	slices.Sort(res)
	return res
}

// DraftGradeCount returns the number of forecast/draft grades in the active year and period (0 = all).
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

// RemarkCount returns the total number of teacher remarks (!) in the active year and period (0 = all).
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

// ActiveRemarkCount returns the number of unresolved teacher remarks (!) in the active year and period (0 = all).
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

// UnexcusedAttendanceCount returns total unexcused missed lessons in active year and period (0 = all).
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

// AddAttendance records an absence or tardiness entry scoped to the active academic year.
func (d *Diary) AddAttendance(subject, kind string, lessons, period int, reason string, date time.Time) int {
	if d.NextAttendanceID <= 0 {
		d.NextAttendanceID = 1
	}
	if date.IsZero() {
		date = time.Now()
	}
	maxP := d.Settings.PeriodCount()
	if period < 1 || period > maxP {
		period = DefaultPeriod(date, d.Settings.PeriodMode)
	}
	lessons = max(1, min(10, lessons))
	id := d.NextAttendanceID
	d.Attendance = append(d.Attendance, Attendance{
		ID:           id,
		AcademicYear: d.ActiveYear(),
		Subject:      strings.TrimSpace(subject),
		Period:       period,
		Kind:         NormalizeAttendanceKind(kind),
		Lessons:      lessons,
		Reason:       strings.TrimSpace(reason),
		Date:         date,
	})
	d.NextAttendanceID++
	d.UpdatedAt = time.Now()
	return id
}

func (d *Diary) UpdateAttendanceByID(id int, subject, kind string, lessons, period int, reason string, date time.Time) bool {
	lessons = max(1, min(10, lessons))
	maxP := d.Settings.PeriodCount()
	for i := range d.Attendance {
		if d.Attendance[i].ID == id {
			d.Attendance[i].Subject = strings.TrimSpace(subject)
			d.Attendance[i].Kind = NormalizeAttendanceKind(kind)
			d.Attendance[i].Lessons = lessons
			if period >= 1 && period <= maxP {
				d.Attendance[i].Period = period
			}
			d.Attendance[i].Reason = strings.TrimSpace(reason)
			if !date.IsZero() {
				d.Attendance[i].Date = date
			}
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) CycleAttendanceKindByID(id int) bool {
	for i := range d.Attendance {
		if d.Attendance[i].ID == id {
			d.Attendance[i].Kind = NextAttendanceKind(d.Attendance[i].Kind)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) DeleteAttendanceByID(id int) bool {
	for i := range d.Attendance {
		if d.Attendance[i].ID == id {
			d.Attendance = slices.Delete(d.Attendance, i, i+1)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

// GetPeriodSnapshot retrieves the archived snapshot for period in the active academic year, if frozen.
func (d *Diary) GetPeriodSnapshot(period int) (PeriodSnapshot, bool) {
	year := d.ActiveYear()
	for _, snap := range d.PeriodSnapshots {
		if snap.AcademicYear == year && snap.Period == period {
			return snap, true
		}
	}
	return PeriodSnapshot{}, false
}

// ActiveYearSnapshotsCount returns how many periods are frozen in the active academic year.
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

// UnfreezePeriod deletes the archived snapshot for period in the active academic year.
func (d *Diary) UnfreezePeriod(period int) bool {
	year := d.ActiveYear()
	for i := range d.PeriodSnapshots {
		if d.PeriodSnapshots[i].AcademicYear == year && d.PeriodSnapshots[i].Period == period {
			d.PeriodSnapshots = slices.Delete(d.PeriodSnapshots, i, i+1)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

// RenameSubject renames a subject across active-year records and shared sections.
// Archived PeriodSnapshots remain intentionally immutable.
func (d *Diary) RenameSubject(oldName, newName string) int {
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if oldName == "" || newName == "" || oldName == newName {
		return 0
	}

	year := d.ActiveYear()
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

	oldIdx, newIdx := -1, -1
	for i := range d.Notes {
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
			if d.Notes[oldIdx].Notes != "" {
				if d.Notes[newIdx].Notes == "" {
					d.Notes[newIdx].Notes = d.Notes[oldIdx].Notes
				} else if !strings.Contains(d.Notes[newIdx].Notes, d.Notes[oldIdx].Notes) {
					d.Notes[newIdx].Notes += "; " + d.Notes[oldIdx].Notes
				}
			}
			d.Notes[newIdx].UpdatedAt = time.Now()
			d.Notes = slices.Delete(d.Notes, oldIdx, oldIdx+1)
		} else {
			d.Notes[oldIdx].Subject = newName
			d.Notes[oldIdx].UpdatedAt = time.Now()
			slices.SortFunc(d.Notes, func(a, b SubjectNote) int {
				return cmp.Compare(a.Subject, b.Subject)
			})
		}
		updated++
	}

	if updated > 0 {
		d.UpdatedAt = time.Now()
	}
	return updated
}

// GetSubjectNote retrieves the note and personal goal attached to a subject, if any.
func (d *Diary) GetSubjectNote(subject string) (SubjectNote, bool) {
	subject = strings.TrimSpace(subject)
	for _, n := range d.Notes {
		if n.Subject == subject {
			return n, true
		}
	}
	return SubjectNote{}, false
}

// UpsertSubjectNote creates or updates a subject note/goal, or deletes it if all fields are empty.
func (d *Diary) UpsertSubjectNote(subject, teacher, notes string, targetGrade int) (deleted bool) {
	subject = strings.TrimSpace(subject)
	teacher = strings.TrimSpace(teacher)
	notes = strings.TrimSpace(notes)
	spec := d.Settings.ScaleSpec()
	if targetGrade < spec.MinGoal || targetGrade > spec.Max {
		targetGrade = 0
	}
	if subject == "" {
		return false
	}
	if teacher == "" && notes == "" && targetGrade == 0 {
		return d.DeleteSubjectNote(subject)
	}

	now := time.Now()
	for i := range d.Notes {
		if d.Notes[i].Subject == subject {
			d.Notes[i].Teacher = teacher
			d.Notes[i].Notes = notes
			d.Notes[i].TargetGrade = targetGrade
			d.Notes[i].UpdatedAt = now
			d.UpdatedAt = now
			return false
		}
	}
	d.Notes = append(d.Notes, SubjectNote{
		Subject:     subject,
		Teacher:     teacher,
		Notes:       notes,
		TargetGrade: targetGrade,
		UpdatedAt:   now,
	})
	slices.SortFunc(d.Notes, func(a, b SubjectNote) int {
		return cmp.Compare(a.Subject, b.Subject)
	})
	d.UpdatedAt = now
	return false
}

// DeleteSubjectNote removes the note attached to a subject.
func (d *Diary) DeleteSubjectNote(subject string) bool {
	subject = strings.TrimSpace(subject)
	for i := range d.Notes {
		if d.Notes[i].Subject == subject {
			d.Notes = slices.Delete(d.Notes, i, i+1)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

// AddStudySession logs a standalone study/focus session without a linked homework/exam target.
func (d *Diary) AddStudySession(subject string, minutes int, notes string, completedAt time.Time) int {
	return d.AddLinkedStudySession(subject, minutes, notes, completedAt, "", 0, "")
}

// AddLinkedStudySession logs a completed study/focus session optionally bound to a homework or exam.
func (d *Diary) AddLinkedStudySession(subject string, minutes int, notes string, completedAt time.Time, targetKind string, targetID int, targetTitle string) int {
	if d.NextSessionID <= 0 {
		d.NextSessionID = 1
	}
	if completedAt.IsZero() {
		completedAt = time.Now()
	}
	targetKind = strings.ToLower(strings.TrimSpace(targetKind))
	if targetKind != TargetKindHW && targetKind != TargetKindExam {
		targetKind = ""
		targetID = 0
		targetTitle = ""
	}
	id := d.NextSessionID
	d.StudySessions = append(d.StudySessions, StudySession{
		ID:          id,
		Subject:     strings.TrimSpace(subject),
		Minutes:     minutes,
		Notes:       strings.TrimSpace(notes),
		TargetKind:  targetKind,
		TargetID:    targetID,
		TargetTitle: strings.TrimSpace(targetTitle),
		CompletedAt: completedAt,
	})
	d.NextSessionID++
	d.UpdatedAt = time.Now()
	return id
}

// StudyMinutesForTarget returns total focus minutes logged against a specific HW or Exam.
func (d *Diary) StudyMinutesForTarget(kind string, id int) int {
	if kind == "" || id <= 0 {
		return 0
	}
	total := 0
	for _, s := range d.StudySessions {
		if s.TargetKind == kind && s.TargetID == id {
			total += s.Minutes
		}
	}
	return total
}

// StudySessionsOnDate returns sessions completed on dateStr (YYYY-MM-DD), optionally filtered by subject.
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

// DeleteStudySessionByID deletes a recorded study session by ID.
func (d *Diary) DeleteStudySessionByID(id int) bool {
	for i := range d.StudySessions {
		if d.StudySessions[i].ID == id {
			d.StudySessions = slices.Delete(d.StudySessions, i, i+1)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

// RecentStudySessions returns study sessions ordered newest first (optional search filter).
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

func (d *Diary) AddGrade(subject string, value int, weight float64, period int, comment string, date time.Time, draft bool) int {
	return d.AddGradeWithCategory(subject, value, weight, period, GradeCatNone, comment, date, draft)
}

func (d *Diary) AddGradeWithCategory(subject string, value int, weight float64, period int, category, comment string, date time.Time, draft bool) int {
	if d.NextGradeID <= 0 {
		d.NextGradeID = 1
	}
	if date.IsZero() {
		date = time.Now()
	}
	maxP := d.Settings.PeriodCount()
	if period < 1 || period > maxP {
		period = DefaultPeriod(date, d.Settings.PeriodMode)
	}
	spec := d.Settings.ScaleSpec()
	value = max(spec.Min, min(spec.Max, value))

	id := d.NextGradeID
	d.Grades = append(d.Grades, Grade{
		ID:           id,
		AcademicYear: d.ActiveYear(),
		Subject:      strings.TrimSpace(subject),
		Value:        value,
		Weight:       NormalizeWeight(weight),
		Period:       period,
		Category:     NormalizeGradeCategory(category),
		Comment:      strings.TrimSpace(comment),
		Draft:        draft,
		Date:         date,
	})
	d.NextGradeID++
	d.UpdatedAt = time.Now()
	return id
}

func (d *Diary) UpdateGradeWithCategoryByID(id int, subject string, value int, weight float64, period int, category, comment string, date time.Time, draft bool) bool {
	maxP := d.Settings.PeriodCount()
	spec := d.Settings.ScaleSpec()
	value = max(spec.Min, min(spec.Max, value))
	for i := range d.Grades {
		if d.Grades[i].ID == id {
			d.Grades[i].Subject = strings.TrimSpace(subject)
			d.Grades[i].Value = value
			d.Grades[i].Weight = NormalizeWeight(weight)
			if period >= 1 && period <= maxP {
				d.Grades[i].Period = period
			}
			d.Grades[i].Category = NormalizeGradeCategory(category)
			d.Grades[i].Comment = strings.TrimSpace(comment)
			d.Grades[i].Draft = draft
			if !date.IsZero() {
				d.Grades[i].Date = date
			}
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

// ToggleGradeDraftByID flips a numeric grade between official and draft/forecast status.
func (d *Diary) ToggleGradeDraftByID(id int) bool {
	for i := range d.Grades {
		if d.Grades[i].ID == id {
			d.Grades[i].Draft = !d.Grades[i].Draft
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) DeleteGradeByID(id int) bool {
	for i := range d.Grades {
		if d.Grades[i].ID == id {
			d.Grades = slices.Delete(d.Grades, i, i+1)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

// AddRemark appends a standalone teacher remark (!) scoped to the active academic year.
func (d *Diary) AddRemark(subject string, period int, text string, date time.Time) int {
	if d.NextRemarkID <= 0 {
		d.NextRemarkID = 1
	}
	if date.IsZero() {
		date = time.Now()
	}
	maxP := d.Settings.PeriodCount()
	if period < 1 || period > maxP {
		period = DefaultPeriod(date, d.Settings.PeriodMode)
	}
	id := d.NextRemarkID
	d.Remarks = append(d.Remarks, Remark{
		ID:           id,
		AcademicYear: d.ActiveYear(),
		Subject:      strings.TrimSpace(subject),
		Period:       period,
		Text:         strings.TrimSpace(text),
		Date:         date,
	})
	d.NextRemarkID++
	d.UpdatedAt = time.Now()
	return id
}

func (d *Diary) UpdateRemarkByID(id int, subject string, period int, text string, date time.Time, resolved bool) bool {
	maxP := d.Settings.PeriodCount()
	for i := range d.Remarks {
		if d.Remarks[i].ID == id {
			d.Remarks[i].Subject = strings.TrimSpace(subject)
			if period >= 1 && period <= maxP {
				d.Remarks[i].Period = period
			}
			d.Remarks[i].Text = strings.TrimSpace(text)
			d.Remarks[i].Resolved = resolved
			if !date.IsZero() {
				d.Remarks[i].Date = date
			}
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) ToggleRemarkResolvedByID(id int) bool {
	for i := range d.Remarks {
		if d.Remarks[i].ID == id {
			d.Remarks[i].Resolved = !d.Remarks[i].Resolved
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) DeleteRemarkByID(id int) bool {
	for i := range d.Remarks {
		if d.Remarks[i].ID == id {
			d.Remarks = slices.Delete(d.Remarks, i, i+1)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) AddHomework(subject, task, dueDate string, priority bool) int {
	return d.AddHomeworkWithRecurrence(subject, task, dueDate, priority, RecurrenceNone)
}

func (d *Diary) AddHomeworkWithRecurrence(subject, task, dueDate string, priority bool, recurrence string) int {
	if d.NextHWID <= 0 {
		d.NextHWID = 1
	}
	id := d.NextHWID
	d.Homeworks = append(d.Homeworks, Homework{
		ID:         id,
		Subject:    strings.TrimSpace(subject),
		Task:       strings.TrimSpace(task),
		DueDate:    strings.TrimSpace(dueDate),
		Priority:   priority,
		Done:       false,
		Recurrence: NormalizeRecurrence(recurrence),
		Created:    time.Now(),
	})
	d.NextHWID++
	d.UpdatedAt = time.Now()
	return id
}

func (d *Diary) UpdateHomeworkByID(id int, subject, task, dueDate string, priority bool, recurrence string) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == id {
			d.Homeworks[i].Subject = strings.TrimSpace(subject)
			d.Homeworks[i].Task = strings.TrimSpace(task)
			d.Homeworks[i].DueDate = strings.TrimSpace(dueDate)
			d.Homeworks[i].Priority = priority
			d.Homeworks[i].Recurrence = NormalizeRecurrence(recurrence)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

// GetHomeworkByID retrieves a homework item by ID.
func (d *Diary) GetHomeworkByID(id int) (Homework, bool) {
	for _, h := range d.Homeworks {
		if h.ID == id {
			return h, true
		}
	}
	return Homework{}, false
}

// ToggleHomeworkByID flips a homework's Done state. When a recurring assignment is marked Done,
// it atomically spawns the next occurrence with reset subtasks (undoable in a single Undo step).
func (d *Diary) ToggleHomeworkByID(id int, now time.Time) (ok, spawned bool, spawnedID int) {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == id {
			wasDone := d.Homeworks[i].Done
			d.Homeworks[i].Done = !wasDone
			if !wasDone && d.Homeworks[i].Recurrence != RecurrenceNone {
				src := d.Homeworks[i]
				nextDue := NextRecurrenceDate(src.DueDate, src.Recurrence, now)
				if d.NextHWID <= 0 {
					d.NextHWID = 1
				}
				newID := d.NextHWID
				d.NextHWID++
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
					Created:    time.Now(),
				})
				spawned = true
				spawnedID = newID
			}
			d.UpdatedAt = time.Now()
			return true, spawned, spawnedID
		}
	}
	return false, false, 0
}

// AddSubtask appends a new checklist subtask to homework hwID.
func (d *Diary) AddSubtask(hwID int, title string) (int, bool) {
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
			d.UpdatedAt = time.Now()
			return nextID, true
		}
	}
	return 0, false
}

// ToggleSubtask flips a subtask's Done checkbox inside homework hwID.
func (d *Diary) ToggleSubtask(hwID, subID int) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == hwID {
			for j := range d.Homeworks[i].Subtasks {
				if d.Homeworks[i].Subtasks[j].ID == subID {
					d.Homeworks[i].Subtasks[j].Done = !d.Homeworks[i].Subtasks[j].Done
					d.UpdatedAt = time.Now()
					return true
				}
			}
			return false
		}
	}
	return false
}

// DeleteSubtask removes a subtask from homework hwID.
func (d *Diary) DeleteSubtask(hwID, subID int) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == hwID {
			for j := range d.Homeworks[i].Subtasks {
				if d.Homeworks[i].Subtasks[j].ID == subID {
					d.Homeworks[i].Subtasks = slices.Delete(d.Homeworks[i].Subtasks, j, j+1)
					d.UpdatedAt = time.Now()
					return true
				}
			}
			return false
		}
	}
	return false
}

func (d *Diary) ToggleHomeworkPriorityByID(id int) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == id {
			d.Homeworks[i].Priority = !d.Homeworks[i].Priority
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) DeleteHomeworkByID(id int) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == id {
			d.Homeworks = slices.Delete(d.Homeworks, i, i+1)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) ClearDoneHomeworks() int {
	origLen := len(d.Homeworks)
	d.Homeworks = slices.DeleteFunc(d.Homeworks, func(h Homework) bool {
		return h.Done
	})
	removed := origLen - len(d.Homeworks)
	if removed > 0 {
		d.UpdatedAt = time.Now()
	}
	return removed
}

func (d *Diary) AddExam(subject, title, kind, date, room, notes string) int {
	if d.NextExamID <= 0 {
		d.NextExamID = 1
	}
	if strings.TrimSpace(kind) == "" {
		kind = "Test"
	}
	id := d.NextExamID
	d.Exams = append(d.Exams, Exam{
		ID:       id,
		Subject:  strings.TrimSpace(subject),
		Title:    title,
		Kind:     kind,
		Date:     date,
		Room:     room,
		Notes:    notes,
		Prepared: false,
		Created:  time.Now(),
	})
	d.NextExamID++
	d.UpdatedAt = time.Now()
	return id
}

func (d *Diary) UpdateExamByID(id int, subject, title, kind, date, room, notes string) bool {
	if strings.TrimSpace(kind) == "" {
		kind = "Test"
	}
	for i := range d.Exams {
		if d.Exams[i].ID == id {
			d.Exams[i].Subject = strings.TrimSpace(subject)
			d.Exams[i].Title = title
			d.Exams[i].Kind = kind
			d.Exams[i].Date = date
			d.Exams[i].Room = room
			d.Exams[i].Notes = notes
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) ToggleExamPreparedByID(id int) bool {
	for i := range d.Exams {
		if d.Exams[i].ID == id {
			d.Exams[i].Prepared = !d.Exams[i].Prepared
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) DeleteExamByID(id int) bool {
	for i := range d.Exams {
		if d.Exams[i].ID == id {
			d.Exams = slices.Delete(d.Exams, i, i+1)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

// FilterExams filters and sorts exams: upcoming first (ascending), then past (descending).
func (d *Diary) FilterExams(query string, hidePast bool, now time.Time) []Exam {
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

func (d *Diary) AddLesson(day int, startTime, subject, room string, weekParity int) int {
	if d.NextLessonID <= 0 {
		d.NextLessonID = 1
	}
	id := d.NextLessonID
	d.Schedule = append(d.Schedule, Lesson{
		ID:         id,
		Day:        day,
		StartTime:  startTime,
		Subject:    strings.TrimSpace(subject),
		Room:       room,
		WeekParity: NormalizeWeekParity(weekParity),
	})
	d.NextLessonID++
	d.UpdatedAt = time.Now()
	return id
}

func (d *Diary) UpdateLessonByID(id int, startTime, subject, room string, weekParity int) bool {
	for i := range d.Schedule {
		if d.Schedule[i].ID == id {
			d.Schedule[i].StartTime = startTime
			d.Schedule[i].Subject = strings.TrimSpace(subject)
			d.Schedule[i].Room = room
			d.Schedule[i].WeekParity = NormalizeWeekParity(weekParity)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) DeleteLessonByID(id int) bool {
	for i := range d.Schedule {
		if d.Schedule[i].ID == id {
			d.Schedule = slices.Delete(d.Schedule, i, i+1)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

// LessonsForDay returns all lessons on a weekday across all week parities.
func (d *Diary) LessonsForDay(day int) []Lesson {
	return d.LessonsForDayWeek(day, WeekAll)
}

// LessonsForDayWeek returns lessons for a weekday matching weekParity.
func (d *Diary) LessonsForDayWeek(day, weekParity int) []Lesson {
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

// FilterGrades returns active-year numeric grades filtered by period and query, ordered by sortMode.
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

// FilterGradesAndRemarks merges active-year numeric grades and remarks (!) into a unified sorted slice.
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

// FilterHomeworks searches subject, task description, and subtask titles.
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
