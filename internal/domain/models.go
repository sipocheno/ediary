package domain

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// CurrentSchemaVersion identifies the v3.1 data layout (Attendance table + Grade.Category).
	CurrentSchemaVersion = 4

	WeekdayCount   = 6 // Monday (0) through Saturday (5)
	MinWeight      = 0.1
	MaxWeight      = 10.0
	TargetKindHW   = "hw"
	TargetKindExam = "exam"

	// Bi-weekly schedule parity constants.
	WeekAll  = 0 // Every week
	WeekOdd  = 1 // Odd ISO week (Numerator / Числитель)
	WeekEven = 2 // Even ISO week (Denominator / Знаменатель)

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
	AttendAbsent  = "absent"  // Unexcused absence (A / Н)
	AttendExcused = "excused" // Excused absence (E / У)
	AttendSick    = "sick"    // Medical / sick leave (S / Б)
	AttendLate    = "late"    // Tardiness (L / О)

	// AttendanceUnexcusedWarnThreshold triggers a warning when unexcused missed lessons reach this count.
	AttendanceUnexcusedWarnThreshold = 3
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
	case "hw", "homework", "home", "дз", "дом", "домашняя", "домашка":
		return GradeCatHW
	case "cw", "class", "classwork", "oral", "board", "урок", "ур", "класс", "ответ", "доска":
		return GradeCatClasswork
	case "quiz", "lab", "check", "сам", "самостоятельная", "проверочная", "лаб", "лабораторная":
		return GradeCatQuiz
	case "test", "unit", "control", "контр", "контрольная", "кр", "к/р", "диктант":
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

func boolPtr(v bool) *bool { return &v }

// Settings stores user-configurable preferences, rounding thresholds, weight scale, and OS alerts.
type Settings struct {
	Language      string  `json:"language"`                 // "en" (default) or "ru"
	Theme         string  `json:"theme"`                    // "auto", "light", "dark"
	WeightProfile string  `json:"weight_profile,omitempty"` // "school", "university", "flat"
	Threshold3    float64 `json:"threshold_3"`              // default 2.50
	Threshold4    float64 `json:"threshold_4"`              // default 3.50
	Threshold5    float64 `json:"threshold_5"`              // default 4.50
	Notifications *bool   `json:"notifications,omitempty"`  // nil/true = OS alerts enabled
}

// DefaultSettings returns default application settings (English UI, standard 0.5 thresholds, alerts ON).
func DefaultSettings() Settings {
	return Settings{
		Language:      "en",
		Theme:         "auto",
		WeightProfile: WeightProfileSchool,
		Threshold3:    2.50,
		Threshold4:    3.50,
		Threshold5:    4.50,
		Notifications: boolPtr(true),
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

// NotificationsEnabled reports whether OS-level Pomodoro notifications are active.
func (s Settings) NotificationsEnabled() bool {
	if s.Notifications == nil {
		return true
	}
	return *s.Notifications
}

// SetNotifications updates the OS notification preference.
func (s *Settings) SetNotifications(enabled bool) {
	s.Notifications = boolPtr(enabled)
}

// DefaultQuarter infers the academic quarter (1..4) from a calendar date.
func DefaultQuarter(t time.Time) int {
	switch t.In(time.Local).Month() {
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

// ThresholdHundredths converts a threshold (e.g. 4.65) to integer hundredths (465)
// for exact integer arithmetic without floating-point rounding drift.
func (s Settings) ThresholdHundredths(target int) int {
	switch target {
	case 3:
		return int(math.Round(s.Threshold3 * 100))
	case 4:
		return int(math.Round(s.Threshold4 * 100))
	case 5:
		return int(math.Round(s.Threshold5 * 100))
	default:
		return target*100 - 50
	}
}

// Normalize enforces valid theme, language, weight profile, notifications, and threshold invariants.
func (s *Settings) Normalize() {
	switch strings.ToLower(strings.TrimSpace(s.Language)) {
	case "ru":
		s.Language = "ru"
	default:
		s.Language = "en"
	}

	switch s.Theme {
	case "auto", "light", "dark":
	default:
		s.Theme = "auto"
	}

	switch strings.ToLower(strings.TrimSpace(s.WeightProfile)) {
	case WeightProfileUniversity:
		s.WeightProfile = WeightProfileUniversity
	case WeightProfileFlat:
		s.WeightProfile = WeightProfileFlat
	default:
		s.WeightProfile = WeightProfileSchool
	}

	if !(s.Threshold3 > 1.0 && s.Threshold3 < s.Threshold4 && s.Threshold4 < s.Threshold5 && s.Threshold5 <= 5.0) {
		s.Threshold3 = 2.50
		s.Threshold4 = 3.50
		s.Threshold5 = 4.50
	}

	if s.Notifications == nil {
		s.Notifications = boolPtr(true)
	}
}

// Grade represents a single numeric weighted academic mark (official or draft/forecast).
// LegacyIsRemark is populated only when loading pre-v3.0 JSON files and auto-migrated into Diary.Remarks.
type Grade struct {
	ID             int       `json:"id"`
	Subject        string    `json:"subject"`
	Value          int       `json:"value"`   // 1..5
	Weight         float64   `json:"weight"`  // 0.1..10.0
	Quarter        int       `json:"quarter"` // 1..4
	Category       string    `json:"category,omitempty"`
	Comment        string    `json:"comment,omitempty"`
	Draft          bool      `json:"draft,omitempty"`     // true = forecast/draft excluded from official stats
	LegacyIsRemark bool      `json:"is_remark,omitempty"` // v2.9 migration shim; cleared on Normalize
	Date           time.Time `json:"date"`
}

// Remark represents a teacher remark (!) stored separately from numeric grades so it never affects averages.
type Remark struct {
	ID       int       `json:"id"`
	Subject  string    `json:"subject"`
	Quarter  int       `json:"quarter"` // 1..4
	Text     string    `json:"text"`
	Resolved bool      `json:"resolved,omitempty"`
	Date     time.Time `json:"date"`
}

// Attendance represents an absence or tardiness record stored separately from grades.
type Attendance struct {
	ID      int       `json:"id"`
	Subject string    `json:"subject"`
	Quarter int       `json:"quarter"` // 1..4
	Kind    string    `json:"kind"`    // "absent", "excused", "sick", "late"
	Lessons int       `json:"lessons"` // class periods affected (1..10)
	Reason  string    `json:"reason,omitempty"`
	Date    time.Time `json:"date"`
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

func (e GradeListEntry) Quarter() int {
	if e.IsRemark {
		return e.Remark.Quarter
	}
	return e.Grade.Quarter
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

// Homework represents an assignment with a due date and optional priority flag.
type Homework struct {
	ID       int       `json:"id"`
	Subject  string    `json:"subject"`
	Task     string    `json:"task"`
	DueDate  string    `json:"due_date"` // YYYY-MM-DD
	Priority bool      `json:"priority"`
	Done     bool      `json:"done"`
	Created  time.Time `json:"created"`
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

// SubjectNote stores teacher info, personal target grade (0 or 3..5), and notes for a subject.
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

// QuarterSnapshotSubject stores frozen per-subject stats captured at the end of a quarter.
type QuarterSnapshotSubject struct {
	Subject      string  `json:"subject"`
	Count        int     `json:"count"`
	WeightedSum  int     `json:"weighted_sum_100"`
	TotalWeight  int     `json:"total_weight_100"`
	Average      float64 `json:"average"`
	QuarterGrade int     `json:"quarter_grade"`
}

// QuarterSnapshot archives a closed quarter so retroactive edits do not alter historical results.
type QuarterSnapshot struct {
	Quarter    int                      `json:"quarter"` // 1..4
	FrozenAt   time.Time                `json:"frozen_at"`
	OverallAvg float64                  `json:"overall_avg"`
	Subjects   []QuarterSnapshotSubject `json:"subjects"`
}

// Diary is the root aggregate holding all user records, remarks, attendance, snapshots, and settings.
type Diary struct {
	SchemaVersion    int               `json:"schema_version"`
	Owner            string            `json:"owner"`
	Settings         Settings          `json:"settings"`
	UpdatedAt        time.Time         `json:"updated_at"`
	NextGradeID      int               `json:"next_grade_id"`
	NextRemarkID     int               `json:"next_remark_id"`
	NextAttendanceID int               `json:"next_attendance_id,omitempty"`
	NextHWID         int               `json:"next_hw_id"`
	NextLessonID     int               `json:"next_lesson_id"`
	NextExamID       int               `json:"next_exam_id"`
	NextSessionID    int               `json:"next_session_id"`
	Grades           []Grade           `json:"grades"`
	Remarks          []Remark          `json:"remarks,omitempty"`
	Attendance       []Attendance      `json:"attendance,omitempty"`
	Homeworks        []Homework        `json:"homeworks"`
	Schedule         []Lesson          `json:"schedule"`
	Exams            []Exam            `json:"exams"`
	Notes            []SubjectNote     `json:"subject_notes,omitempty"`
	StudySessions    []StudySession    `json:"study_sessions,omitempty"`
	QuarterSnapshots []QuarterSnapshot `json:"quarter_snapshots,omitempty"`
}

// NewDemoDiary creates a starter dataset localized to lang ("en" default or "ru"),
// including grade categories, fractional weights, draft forecast, remark (!), attendance, bi-weekly lessons, and linked sessions.
func NewDemoDiary(lang string) *Diary {
	now := time.Now()
	q := DefaultQuarter(now)
	prevQ := max(1, q-1)
	cfg := DefaultSettings()
	cfg.Language = lang
	cfg.Normalize()

	if cfg.Language == "ru" {
		return &Diary{
			SchemaVersion:    CurrentSchemaVersion,
			Owner:            "Ученик",
			Settings:         cfg,
			UpdatedAt:        now,
			NextGradeID:      14,
			NextRemarkID:     2,
			NextAttendanceID: 3,
			NextHWID:         4,
			NextLessonID:     14,
			NextExamID:       4,
			NextSessionID:    15,
			Grades: []Grade{
				{ID: 1, Subject: "Математика", Value: 5, Weight: 1, Quarter: prevQ, Category: GradeCatClasswork, Comment: "Входная работа", Date: now.AddDate(0, 0, -44)},
				{ID: 2, Subject: "Математика", Value: 4, Weight: 0.5, Quarter: q, Category: GradeCatHW, Comment: "Домашняя работа", Date: now.AddDate(0, 0, -24)},
				{ID: 3, Subject: "Математика", Value: 4, Weight: 1, Quarter: q, Category: GradeCatQuiz, Comment: "Самостоятельная", Date: now.AddDate(0, 0, -17)},
				{ID: 4, Subject: "Математика", Value: 5, Weight: 2, Quarter: q, Category: GradeCatTest, Comment: "Контрольная работа", Date: now.AddDate(0, 0, -9)},
				{ID: 5, Subject: "Математика", Value: 5, Weight: 1, Quarter: q, Category: GradeCatClasswork, Comment: "Ответ у доски", Date: now.AddDate(0, 0, -1)},
				{ID: 6, Subject: "Информатика", Value: 4, Weight: 1, Quarter: q, Category: GradeCatQuiz, Comment: "Алгоритмы", Date: now.AddDate(0, 0, -19)},
				{ID: 7, Subject: "Информатика", Value: 5, Weight: 2, Quarter: q, Category: GradeCatTest, Comment: "Практика по Go", Date: now.AddDate(0, 0, -4)},
				{ID: 8, Subject: "Физика", Value: 5, Weight: 1, Quarter: prevQ, Category: GradeCatClasswork, Comment: "Механика", Date: now.AddDate(0, 0, -41)},
				{ID: 9, Subject: "Физика", Value: 3, Weight: 1.5, Quarter: q, Category: GradeCatQuiz, Comment: "Проверочная", Date: now.AddDate(0, 0, -15)},
				{ID: 10, Subject: "Физика", Value: 4, Weight: 1, Quarter: q, Category: GradeCatClasswork, Comment: "Лабораторная", Date: now.AddDate(0, 0, -7)},
				{ID: 11, Subject: "Физика", Value: 5, Weight: 2, Quarter: q, Category: GradeCatExam, Comment: "Прогноз за зачет", Draft: true, Date: now},
				{ID: 12, Subject: "Русский язык", Value: 5, Weight: 1, Quarter: prevQ, Category: GradeCatClasswork, Comment: "Изложение", Date: now.AddDate(0, 0, -38)},
				{ID: 13, Subject: "Русский язык", Value: 3, Weight: 2, Quarter: q, Category: GradeCatTest, Comment: "Диктант", Date: now.AddDate(0, 0, -10)},
			},
			Remarks: []Remark{
				{ID: 1, Subject: "Физика", Quarter: q, Text: "Забыл тетрадь для лабораторных работ, принести на следующий урок", Date: now.AddDate(0, 0, -2)},
			},
			Attendance: []Attendance{
				{ID: 1, Subject: "Физика", Quarter: q, Kind: AttendSick, Lessons: 2, Reason: "ОРВИ (справка)", Date: now.AddDate(0, 0, -11)},
				{ID: 2, Subject: "История", Quarter: q, Kind: AttendLate, Lessons: 1, Reason: "Опоздание на 10 мин", Date: now.AddDate(0, 0, -3)},
			},
			Homeworks: []Homework{
				{ID: 1, Subject: "Математика", Task: "Решить задачи №12–18", DueDate: now.Format("2006-01-02"), Priority: true, Done: false, Created: now},
				{ID: 2, Subject: "Информатика", Task: "Проверить релиз ediary v3.1", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false, Created: now},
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
				{ID: 3, Subject: "Информатика", Title: "Итоговая работа за четверть", Kind: "Экзамен", Date: now.AddDate(0, 0, 14).Format("2006-01-02"), Room: "401", Notes: "Графы и ДП", Prepared: false, Created: now},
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
				{ID: 13, Subject: "Информатика", Minutes: 50, Notes: "Алгоритмы на графах", TargetKind: TargetKindExam, TargetID: 3, TargetTitle: "Итоговая работа за четверть", CompletedAt: now.Add(-2 * time.Hour)},
				{ID: 14, Subject: "Математика", Minutes: 25, Notes: "Номера 12–15", TargetKind: TargetKindHW, TargetID: 1, TargetTitle: "Решить задачи №12–18", CompletedAt: now.Add(-30 * time.Minute)},
			},
		}
	}

	return &Diary{
		SchemaVersion:    CurrentSchemaVersion,
		Owner:            "Student",
		Settings:         cfg,
		UpdatedAt:        now,
		NextGradeID:      14,
		NextRemarkID:     2,
		NextAttendanceID: 3,
		NextHWID:         4,
		NextLessonID:     14,
		NextExamID:       4,
		NextSessionID:    15,
		Grades: []Grade{
			{ID: 1, Subject: "Mathematics", Value: 5, Weight: 1, Quarter: prevQ, Category: GradeCatClasswork, Comment: "Baseline test", Date: now.AddDate(0, 0, -44)},
			{ID: 2, Subject: "Mathematics", Value: 4, Weight: 0.5, Quarter: q, Category: GradeCatHW, Comment: "Homework check", Date: now.AddDate(0, 0, -24)},
			{ID: 3, Subject: "Mathematics", Value: 4, Weight: 1, Quarter: q, Category: GradeCatQuiz, Comment: "Quiz", Date: now.AddDate(0, 0, -17)},
			{ID: 4, Subject: "Mathematics", Value: 5, Weight: 2, Quarter: q, Category: GradeCatTest, Comment: "Unit test", Date: now.AddDate(0, 0, -9)},
			{ID: 5, Subject: "Mathematics", Value: 5, Weight: 1, Quarter: q, Category: GradeCatClasswork, Comment: "Board work", Date: now.AddDate(0, 0, -1)},
			{ID: 6, Subject: "Computer Science", Value: 4, Weight: 1, Quarter: q, Category: GradeCatQuiz, Comment: "Algorithms lab", Date: now.AddDate(0, 0, -19)},
			{ID: 7, Subject: "Computer Science", Value: 5, Weight: 2, Quarter: q, Category: GradeCatTest, Comment: "Go TUI project", Date: now.AddDate(0, 0, -4)},
			{ID: 8, Subject: "Physics", Value: 5, Weight: 1, Quarter: prevQ, Category: GradeCatClasswork, Comment: "Mechanics", Date: now.AddDate(0, 0, -41)},
			{ID: 9, Subject: "Physics", Value: 3, Weight: 1.5, Quarter: q, Category: GradeCatQuiz, Comment: "Oral quiz", Date: now.AddDate(0, 0, -15)},
			{ID: 10, Subject: "Physics", Value: 4, Weight: 1, Quarter: q, Category: GradeCatClasswork, Comment: "Lab report", Date: now.AddDate(0, 0, -7)},
			{ID: 11, Subject: "Physics", Value: 5, Weight: 2, Quarter: q, Category: GradeCatExam, Comment: "Forecast exam", Draft: true, Date: now},
			{ID: 12, Subject: "Literature", Value: 5, Weight: 1, Quarter: prevQ, Category: GradeCatClasswork, Comment: "Reading log", Date: now.AddDate(0, 0, -38)},
			{ID: 13, Subject: "Literature", Value: 3, Weight: 2, Quarter: q, Category: GradeCatTest, Comment: "Essay", Date: now.AddDate(0, 0, -10)},
		},
		Remarks: []Remark{
			{ID: 1, Subject: "Physics", Quarter: q, Text: "Forgot lab notebook — bring signed copy to the next class", Date: now.AddDate(0, 0, -2)},
		},
		Attendance: []Attendance{
			{ID: 1, Subject: "Physics", Quarter: q, Kind: AttendSick, Lessons: 2, Reason: "Medical note", Date: now.AddDate(0, 0, -11)},
			{ID: 2, Subject: "History", Quarter: q, Kind: AttendLate, Lessons: 1, Reason: "Late by 10 min", Date: now.AddDate(0, 0, -3)},
		},
		Homeworks: []Homework{
			{ID: 1, Subject: "Mathematics", Task: "Solve problems #12–18", DueDate: now.Format("2006-01-02"), Priority: true, Done: false, Created: now},
			{ID: 2, Subject: "Computer Science", Task: "Ship ediary v3.1 release", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false, Created: now},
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
			{ID: 3, Subject: "Computer Science", Title: "Quarter final exam", Kind: "Exam", Date: now.AddDate(0, 0, 14).Format("2006-01-02"), Room: "401", Notes: "Graphs and dynamic programming", Prepared: false, Created: now},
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
			{ID: 13, Subject: "Computer Science", Minutes: 50, Notes: "Graph algorithms", TargetKind: TargetKindExam, TargetID: 3, TargetTitle: "Quarter final exam", CompletedAt: now.Add(-2 * time.Hour)},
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
	cp.Settings.Notifications = boolPtr(d.Settings.NotificationsEnabled())
	cp.Grades = slices.Clone(d.Grades)
	cp.Remarks = slices.Clone(d.Remarks)
	cp.Attendance = slices.Clone(d.Attendance)
	cp.Homeworks = slices.Clone(d.Homeworks)
	cp.Schedule = slices.Clone(d.Schedule)
	cp.Exams = slices.Clone(d.Exams)
	cp.Notes = slices.Clone(d.Notes)
	cp.StudySessions = slices.Clone(d.StudySessions)
	if len(d.QuarterSnapshots) > 0 {
		cp.QuarterSnapshots = make([]QuarterSnapshot, len(d.QuarterSnapshots))
		for i, snap := range d.QuarterSnapshots {
			snap.Subjects = slices.Clone(snap.Subjects)
			cp.QuarterSnapshots[i] = snap
		}
	}
	return &cp
}

// Normalize upgrades legacy data, repairs defaults, trims names, and guarantees unique positive IDs.
func (d *Diary) Normalize() {
	d.SchemaVersion = CurrentSchemaVersion
	d.Settings.Normalize()
	if strings.TrimSpace(d.Owner) == "" {
		if d.Settings.Language == "ru" {
			d.Owner = "Ученик"
		} else {
			d.Owner = "Student"
		}
	}

	if d.NextGradeID <= 0 {
		d.NextGradeID = 1
	}
	for _, g := range d.Grades {
		if !(g.LegacyIsRemark || g.Value == 0) && g.ID >= d.NextGradeID {
			d.NextGradeID = g.ID + 1
		}
	}
	if d.NextRemarkID <= 0 {
		d.NextRemarkID = 1
	}
	for _, r := range d.Remarks {
		if r.ID >= d.NextRemarkID {
			d.NextRemarkID = r.ID + 1
		}
	}

	// Migrate legacy v2.9 remarks stored inside Grades into dedicated Diary.Remarks
	// and deduplicate Grade IDs so SQLite UPSERT never overwrites colliding rows.
	seenGradeIDs := make(map[int]struct{}, len(d.Grades))
	cleanGrades := make([]Grade, 0, len(d.Grades))
	for _, g := range d.Grades {
		g.Subject = strings.TrimSpace(g.Subject)
		g.Category = NormalizeGradeCategory(g.Category)
		g.Comment = strings.TrimSpace(g.Comment)
		if g.Quarter < 1 || g.Quarter > 4 {
			g.Quarter = 1
		}
		if g.Date.IsZero() {
			g.Date = time.Now()
		}
		if g.LegacyIsRemark || g.Value == 0 {
			d.Remarks = append(d.Remarks, Remark{
				ID:      d.NextRemarkID,
				Subject: g.Subject,
				Quarter: g.Quarter,
				Text:    g.Comment,
				Date:    g.Date,
			})
			d.NextRemarkID++
			continue
		}
		g.LegacyIsRemark = false
		g.Weight = NormalizeWeight(g.Weight)
		if g.Value < 1 {
			g.Value = 1
		} else if g.Value > 5 {
			g.Value = 5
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

	seenRemarkIDs := make(map[int]struct{}, len(d.Remarks))
	cleanRemarks := make([]Remark, 0, len(d.Remarks))
	for _, r := range d.Remarks {
		r.Subject = strings.TrimSpace(r.Subject)
		r.Text = strings.TrimSpace(r.Text)
		if r.Subject == "" && r.Text == "" {
			continue
		}
		if r.Quarter < 1 || r.Quarter > 4 {
			r.Quarter = 1
		}
		if r.Date.IsZero() {
			r.Date = time.Now()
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
		a.Kind = NormalizeAttendanceKind(a.Kind)
		if a.Lessons < 1 {
			a.Lessons = 1
		} else if a.Lessons > 10 {
			a.Lessons = 10
		}
		if a.Date.IsZero() {
			a.Date = time.Now()
		}
		if a.Quarter < 1 || a.Quarter > 4 {
			a.Quarter = DefaultQuarter(a.Date)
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
		if d.Homeworks[i].Created.IsZero() {
			d.Homeworks[i].Created = time.Now()
		}
		if d.Homeworks[i].ID <= 0 {
			d.Homeworks[i].ID = d.NextHWID
			d.NextHWID++
		} else if _, dup := seenHWIDs[d.Homeworks[i].ID]; dup {
			d.Homeworks[i].ID = d.NextHWID
			d.NextHWID++
		}
		seenHWIDs[d.Homeworks[i].ID] = struct{}{}
	}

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
			d.Exams[i].Created = time.Now()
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
			s.CompletedAt = time.Now()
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

	seenNotes := make(map[string]SubjectNote, len(d.Notes))
	for _, n := range d.Notes {
		subj := strings.TrimSpace(n.Subject)
		if subj == "" {
			continue
		}
		n.Subject = subj
		if n.TargetGrade < 3 || n.TargetGrade > 5 {
			n.TargetGrade = 0
		}
		if n.UpdatedAt.IsZero() {
			n.UpdatedAt = time.Now()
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

	seenSnaps := make(map[int]QuarterSnapshot, len(d.QuarterSnapshots))
	for _, snap := range d.QuarterSnapshots {
		if snap.Quarter < 1 || snap.Quarter > 4 {
			continue
		}
		if snap.FrozenAt.IsZero() {
			snap.FrozenAt = time.Now()
		}
		slices.SortFunc(snap.Subjects, func(a, b QuarterSnapshotSubject) int {
			return cmp.Compare(a.Subject, b.Subject)
		})
		seenSnaps[snap.Quarter] = snap
	}
	if len(seenSnaps) > 0 {
		d.QuarterSnapshots = make([]QuarterSnapshot, 0, len(seenSnaps))
		for _, snap := range seenSnaps {
			d.QuarterSnapshots = append(d.QuarterSnapshots, snap)
		}
		slices.SortFunc(d.QuarterSnapshots, func(a, b QuarterSnapshot) int {
			return cmp.Compare(a.Quarter, b.Quarter)
		})
	} else {
		d.QuarterSnapshots = nil
	}
}

// UniqueSubjects returns a sorted list of all distinct subject names across all sections.
func (d *Diary) UniqueSubjects() []string {
	seen := make(map[string]struct{})
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" {
			seen[s] = struct{}{}
		}
	}
	for _, g := range d.Grades {
		add(g.Subject)
	}
	for _, r := range d.Remarks {
		add(r.Subject)
	}
	for _, a := range d.Attendance {
		add(a.Subject)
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
	for _, snap := range d.QuarterSnapshots {
		for _, sub := range snap.Subjects {
			add(sub.Subject)
		}
	}
	res := make([]string, 0, len(seen))
	for s := range seen {
		res = append(res, s)
	}
	slices.Sort(res)
	return res
}

// DraftGradeCount returns the number of forecast/draft grades in the given quarter (0 = all).
func (d *Diary) DraftGradeCount(quarter int) int {
	count := 0
	for _, g := range d.Grades {
		if !g.Draft {
			continue
		}
		if quarter > 0 && g.Quarter != quarter {
			continue
		}
		count++
	}
	return count
}

// RemarkCount returns the total number of teacher remarks (!) in the given quarter (0 = all).
func (d *Diary) RemarkCount(quarter int) int {
	count := 0
	for _, r := range d.Remarks {
		if quarter > 0 && r.Quarter != quarter {
			continue
		}
		count++
	}
	return count
}

// ActiveRemarkCount returns the number of unresolved teacher remarks (!) in the given quarter (0 = all).
func (d *Diary) ActiveRemarkCount(quarter int) int {
	count := 0
	for _, r := range d.Remarks {
		if r.Resolved {
			continue
		}
		if quarter > 0 && r.Quarter != quarter {
			continue
		}
		count++
	}
	return count
}

// UnexcusedAttendanceCount returns total unexcused missed lessons in quarter (0 = all).
func (d *Diary) UnexcusedAttendanceCount(quarter int) int {
	total := 0
	for _, a := range d.Attendance {
		if a.Kind != AttendAbsent {
			continue
		}
		if quarter > 0 && a.Quarter != quarter {
			continue
		}
		total += max(1, a.Lessons)
	}
	return total
}

// FilterRemarks returns remarks matching quarter and query: active (unresolved) first, then newest first.
func (d *Diary) FilterRemarks(quarter int, query string) []Remark {
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]Remark, 0, len(d.Remarks))
	for _, r := range d.Remarks {
		if quarter > 0 && r.Quarter != quarter {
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

// FilterAttendance returns attendance records matching quarter and query, newest first.
func (d *Diary) FilterAttendance(quarter int, query string) []Attendance {
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]Attendance, 0, len(d.Attendance))
	for _, a := range d.Attendance {
		if quarter > 0 && a.Quarter != quarter {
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

// AddAttendance records an absence or tardiness entry isolated from grade math.
func (d *Diary) AddAttendance(subject, kind string, lessons, quarter int, reason string, date time.Time) int {
	if d.NextAttendanceID <= 0 {
		d.NextAttendanceID = 1
	}
	if date.IsZero() {
		date = time.Now()
	}
	if quarter < 1 || quarter > 4 {
		quarter = DefaultQuarter(date)
	}
	lessons = max(1, min(10, lessons))
	id := d.NextAttendanceID
	d.Attendance = append(d.Attendance, Attendance{
		ID:      id,
		Subject: strings.TrimSpace(subject),
		Quarter: quarter,
		Kind:    NormalizeAttendanceKind(kind),
		Lessons: lessons,
		Reason:  strings.TrimSpace(reason),
		Date:    date,
	})
	d.NextAttendanceID++
	d.UpdatedAt = time.Now()
	return id
}

func (d *Diary) UpdateAttendanceByID(id int, subject, kind string, lessons, quarter int, reason string, date time.Time) bool {
	lessons = max(1, min(10, lessons))
	for i := range d.Attendance {
		if d.Attendance[i].ID == id {
			d.Attendance[i].Subject = strings.TrimSpace(subject)
			d.Attendance[i].Kind = NormalizeAttendanceKind(kind)
			d.Attendance[i].Lessons = lessons
			if quarter >= 1 && quarter <= 4 {
				d.Attendance[i].Quarter = quarter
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

// GetQuarterSnapshot retrieves the archived snapshot for quarter (1..4), if frozen.
func (d *Diary) GetQuarterSnapshot(quarter int) (QuarterSnapshot, bool) {
	for _, snap := range d.QuarterSnapshots {
		if snap.Quarter == quarter {
			return snap, true
		}
	}
	return QuarterSnapshot{}, false
}

// UnfreezeQuarter deletes the archived snapshot for quarter (1..4), returning it to live computation.
func (d *Diary) UnfreezeQuarter(quarter int) bool {
	for i := range d.QuarterSnapshots {
		if d.QuarterSnapshots[i].Quarter == quarter {
			d.QuarterSnapshots = slices.Delete(d.QuarterSnapshots, i, i+1)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

// RenameSubject renames a subject across grades, remarks, attendance, homework, exams, schedule, notes, and focus sessions.
// Archived QuarterSnapshots remain intentionally immutable.
func (d *Diary) RenameSubject(oldName, newName string) int {
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if oldName == "" || newName == "" || oldName == newName {
		return 0
	}

	updated := 0
	for i := range d.Grades {
		if d.Grades[i].Subject == oldName {
			d.Grades[i].Subject = newName
			updated++
		}
	}
	for i := range d.Remarks {
		if d.Remarks[i].Subject == oldName {
			d.Remarks[i].Subject = newName
			updated++
		}
	}
	for i := range d.Attendance {
		if d.Attendance[i].Subject == oldName {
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
	if targetGrade < 3 || targetGrade > 5 {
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

func (d *Diary) AddGrade(subject string, value int, weight float64, quarter int, comment string, date time.Time, draft bool) int {
	return d.AddGradeWithCategory(subject, value, weight, quarter, GradeCatNone, comment, date, draft)
}

func (d *Diary) AddGradeWithCategory(subject string, value int, weight float64, quarter int, category, comment string, date time.Time, draft bool) int {
	if d.NextGradeID <= 0 {
		d.NextGradeID = 1
	}
	if date.IsZero() {
		date = time.Now()
	}
	id := d.NextGradeID
	d.Grades = append(d.Grades, Grade{
		ID:       id,
		Subject:  strings.TrimSpace(subject),
		Value:    value,
		Weight:   NormalizeWeight(weight),
		Quarter:  quarter,
		Category: NormalizeGradeCategory(category),
		Comment:  strings.TrimSpace(comment),
		Draft:    draft,
		Date:     date,
	})
	d.NextGradeID++
	d.UpdatedAt = time.Now()
	return id
}

func (d *Diary) UpdateGradeByID(id int, subject string, value int, weight float64, quarter int, comment string, date time.Time, draft bool) bool {
	for i := range d.Grades {
		if d.Grades[i].ID == id {
			return d.UpdateGradeWithCategoryByID(id, subject, value, weight, quarter, d.Grades[i].Category, comment, date, draft)
		}
	}
	return false
}

func (d *Diary) UpdateGradeWithCategoryByID(id int, subject string, value int, weight float64, quarter int, category, comment string, date time.Time, draft bool) bool {
	for i := range d.Grades {
		if d.Grades[i].ID == id {
			d.Grades[i].Subject = strings.TrimSpace(subject)
			d.Grades[i].Value = value
			d.Grades[i].Weight = NormalizeWeight(weight)
			d.Grades[i].Quarter = quarter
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

// AddRemark appends a standalone teacher remark (!) that never enters grade average math.
func (d *Diary) AddRemark(subject string, quarter int, text string, date time.Time) int {
	if d.NextRemarkID <= 0 {
		d.NextRemarkID = 1
	}
	if date.IsZero() {
		date = time.Now()
	}
	if quarter < 1 || quarter > 4 {
		quarter = DefaultQuarter(date)
	}
	id := d.NextRemarkID
	d.Remarks = append(d.Remarks, Remark{
		ID:      id,
		Subject: strings.TrimSpace(subject),
		Quarter: quarter,
		Text:    strings.TrimSpace(text),
		Date:    date,
	})
	d.NextRemarkID++
	d.UpdatedAt = time.Now()
	return id
}

func (d *Diary) UpdateRemarkByID(id int, subject string, quarter int, text string, date time.Time, resolved bool) bool {
	for i := range d.Remarks {
		if d.Remarks[i].ID == id {
			d.Remarks[i].Subject = strings.TrimSpace(subject)
			d.Remarks[i].Quarter = quarter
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

// ToggleRemarkResolvedByID flips a remark's resolved state.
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
	if d.NextHWID <= 0 {
		d.NextHWID = 1
	}
	id := d.NextHWID
	d.Homeworks = append(d.Homeworks, Homework{
		ID:       id,
		Subject:  strings.TrimSpace(subject),
		Task:     task,
		DueDate:  dueDate,
		Priority: priority,
		Done:     false,
		Created:  time.Now(),
	})
	d.NextHWID++
	d.UpdatedAt = time.Now()
	return id
}

func (d *Diary) UpdateHomeworkByID(id int, subject, task, dueDate string, priority bool) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == id {
			d.Homeworks[i].Subject = strings.TrimSpace(subject)
			d.Homeworks[i].Task = task
			d.Homeworks[i].DueDate = dueDate
			d.Homeworks[i].Priority = priority
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) ToggleHomeworkByID(id int) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == id {
			d.Homeworks[i].Done = !d.Homeworks[i].Done
			d.UpdatedAt = time.Now()
			return true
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

// LessonsForDayWeek returns lessons for a weekday matching weekParity:
// WeekAll returns all lessons; WeekOdd/WeekEven return every-week (0) + matching parity lessons.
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

// FilterGrades returns numeric grades filtered by quarter and query, ordered by sortMode.
func (d *Diary) FilterGrades(quarter int, query string, sortMode GradeSortMode) []Grade {
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]Grade, 0, len(d.Grades))
	for _, g := range d.Grades {
		if quarter > 0 && g.Quarter != quarter {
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

// FilterGradesAndRemarks merges numeric grades and remarks (!) into a unified sorted slice for the Grades tab.
func (d *Diary) FilterGradesAndRemarks(quarter int, query string, sortMode GradeSortMode) []GradeListEntry {
	grades := d.FilterGrades(quarter, query, sortMode)
	remarks := d.FilterRemarks(quarter, query)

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
		if q != "" &&
			!strings.Contains(strings.ToLower(h.Subject), q) &&
			!strings.Contains(strings.ToLower(h.Task), q) {
			continue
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
		return 0
	})
	return res
}
