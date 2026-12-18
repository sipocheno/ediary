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
	WeekdayCount = 6 // Monday (0) through Saturday (5)
	MinWeight    = 0.1
	MaxWeight    = 10.0
)

// GradeSortMode determines the ordering of grades in the grades table.
type GradeSortMode int

const (
	SortByDateDesc GradeSortMode = iota
	SortBySubjectAsc
	SortByValueDesc
	SortByWeightDesc
)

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

// Settings stores user-configurable preferences and rounding thresholds.
type Settings struct {
	Language   string  `json:"language"`    // "en" (default) or "ru"
	Theme      string  `json:"theme"`       // "auto", "light", "dark"
	Threshold3 float64 `json:"threshold_3"` // default 2.50
	Threshold4 float64 `json:"threshold_4"` // default 3.50
	Threshold5 float64 `json:"threshold_5"` // default 4.50
}

// DefaultSettings returns default application settings (English UI, standard 0.5 thresholds).
func DefaultSettings() Settings {
	return Settings{
		Language:   "en",
		Theme:      "auto",
		Threshold3: 2.50,
		Threshold4: 3.50,
		Threshold5: 4.50,
	}
}

// DefaultQuarter infers the academic quarter (1..4) from a calendar date.
func DefaultQuarter(t time.Time) int {
	switch t.Month() {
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

// DaysUntilDue returns calendar days from now until dueStr (YYYY-MM-DD).
// Negative values indicate the date has already passed.
func DaysUntilDue(dueStr string, now time.Time) (int, bool) {
	due, err := time.Parse("2006-01-02", dueStr)
	if err != nil {
		return 0, false
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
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

// Normalize enforces valid theme, language, and strictly increasing threshold invariants.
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

	if !(s.Threshold3 > 1.0 && s.Threshold3 < s.Threshold4 && s.Threshold4 < s.Threshold5 && s.Threshold5 <= 5.0) {
		s.Threshold3 = 2.50
		s.Threshold4 = 3.50
		s.Threshold5 = 4.50
	}
}

// Grade represents a single weighted academic mark (official or draft/forecast).
type Grade struct {
	ID      int       `json:"id"`
	Subject string    `json:"subject"`
	Value   int       `json:"value"`   // 1..5
	Weight  float64   `json:"weight"`  // 0.1..10.0 (e.g. 0.5, 1, 1.5, 2, 3)
	Quarter int       `json:"quarter"` // 1..4
	Comment string    `json:"comment,omitempty"`
	Draft   bool      `json:"draft,omitempty"` // true = forecast/draft excluded from official stats by default
	Date    time.Time `json:"date"`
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

// Lesson represents a recurring weekly class slot.
type Lesson struct {
	ID        int    `json:"id"`
	Day       int    `json:"day"`        // 0=Mon .. 5=Sat
	StartTime string `json:"start_time"` // HH:MM
	Subject   string `json:"subject"`
	Room      string `json:"room,omitempty"`
}

// SubjectNote stores teacher info, personal target grade (0 or 3..5), and notes for a subject.
type SubjectNote struct {
	Subject     string    `json:"subject"`
	Teacher     string    `json:"teacher,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	TargetGrade int       `json:"target_grade,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// StudySession records a completed Pomodoro or manual study block.
type StudySession struct {
	ID          int       `json:"id"`
	Subject     string    `json:"subject"`
	Minutes     int       `json:"minutes"`
	Notes       string    `json:"notes,omitempty"`
	CompletedAt time.Time `json:"completed_at"`
}

// Diary is the root aggregate holding all user records and settings.
type Diary struct {
	Owner         string         `json:"owner"`
	Settings      Settings       `json:"settings"`
	UpdatedAt     time.Time      `json:"updated_at"`
	NextGradeID   int            `json:"next_grade_id"`
	NextHWID      int            `json:"next_hw_id"`
	NextLessonID  int            `json:"next_lesson_id"`
	NextExamID    int            `json:"next_exam_id"`
	NextSessionID int            `json:"next_session_id"`
	Grades        []Grade        `json:"grades"`
	Homeworks     []Homework     `json:"homeworks"`
	Schedule      []Lesson       `json:"schedule"`
	Exams         []Exam         `json:"exams"`
	Notes         []SubjectNote  `json:"subject_notes,omitempty"`
	StudySessions []StudySession `json:"study_sessions,omitempty"`
}

// NewDemoDiary creates a starter dataset localized to lang ("en" default or "ru"),
// including fractional weights, a forecast draft grade, and >30d history for drift analytics.
func NewDemoDiary(lang string) *Diary {
	now := time.Now()
	q := DefaultQuarter(now)
	prevQ := max(1, q-1)
	cfg := DefaultSettings()
	cfg.Language = lang
	cfg.Normalize()

	if cfg.Language == "ru" {
		return &Diary{
			Owner:         "Ученик",
			Settings:      cfg,
			UpdatedAt:     now,
			NextGradeID:   14,
			NextHWID:      4,
			NextLessonID:  13,
			NextExamID:    4,
			NextSessionID: 15,
			Grades: []Grade{
				{ID: 1, Subject: "Математика", Value: 5, Weight: 1, Quarter: prevQ, Comment: "Входная работа", Date: now.AddDate(0, 0, -44)},
				{ID: 2, Subject: "Математика", Value: 4, Weight: 0.5, Quarter: q, Comment: "Домашняя работа", Date: now.AddDate(0, 0, -24)},
				{ID: 3, Subject: "Математика", Value: 4, Weight: 1, Quarter: q, Comment: "Самостоятельная", Date: now.AddDate(0, 0, -17)},
				{ID: 4, Subject: "Математика", Value: 5, Weight: 2, Quarter: q, Comment: "Контрольная работа", Date: now.AddDate(0, 0, -9)},
				{ID: 5, Subject: "Математика", Value: 5, Weight: 1, Quarter: q, Comment: "Ответ у доски", Date: now.AddDate(0, 0, -1)},
				{ID: 6, Subject: "Информатика", Value: 4, Weight: 1, Quarter: q, Comment: "Алгоритмы", Date: now.AddDate(0, 0, -19)},
				{ID: 7, Subject: "Информатика", Value: 5, Weight: 2, Quarter: q, Comment: "Практика по Go", Date: now.AddDate(0, 0, -4)},
				{ID: 8, Subject: "Физика", Value: 5, Weight: 1, Quarter: prevQ, Comment: "Механика", Date: now.AddDate(0, 0, -41)},
				{ID: 9, Subject: "Физика", Value: 3, Weight: 1.5, Quarter: q, Comment: "Проверочная", Date: now.AddDate(0, 0, -15)},
				{ID: 10, Subject: "Физика", Value: 4, Weight: 1, Quarter: q, Comment: "Лабораторная", Date: now.AddDate(0, 0, -7)},
				{ID: 11, Subject: "Физика", Value: 5, Weight: 2, Quarter: q, Comment: "Прогноз за зачет", Draft: true, Date: now},
				{ID: 12, Subject: "Русский язык", Value: 5, Weight: 1, Quarter: prevQ, Comment: "Изложение", Date: now.AddDate(0, 0, -38)},
				{ID: 13, Subject: "Русский язык", Value: 3, Weight: 2, Quarter: q, Comment: "Диктант", Date: now.AddDate(0, 0, -10)},
			},
			Homeworks: []Homework{
				{ID: 1, Subject: "Математика", Task: "Решить задачи №12–18", DueDate: now.Format("2006-01-02"), Priority: true, Done: false, Created: now},
				{ID: 2, Subject: "Информатика", Task: "Проверить релиз ediary v2.6", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false, Created: now},
				{ID: 3, Subject: "История", Task: "Конспект §14", DueDate: now.AddDate(0, 0, -1).Format("2006-01-02"), Priority: false, Done: true, Created: now},
			},
			Schedule: []Lesson{
				{ID: 1, Day: 0, StartTime: "08:30", Subject: "Математика", Room: "304"},
				{ID: 2, Day: 0, StartTime: "09:25", Subject: "Физика", Room: "212"},
				{ID: 3, Day: 0, StartTime: "10:25", Subject: "Информатика", Room: "401"},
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
				{ID: 12, Subject: "Математика", Minutes: 65, Notes: "Тригонометрия", CompletedAt: now.AddDate(0, 0, -1)},
				{ID: 13, Subject: "Информатика", Minutes: 50, Notes: "Алгоритмы на графах", CompletedAt: now.Add(-2 * time.Hour)},
				{ID: 14, Subject: "Физика", Minutes: 25, Notes: "Задачи на импульс", CompletedAt: now.Add(-30 * time.Minute)},
			},
		}
	}

	return &Diary{
		Owner:         "Student",
		Settings:      cfg,
		UpdatedAt:     now,
		NextGradeID:   14,
		NextHWID:      4,
		NextLessonID:  13,
		NextExamID:    4,
		NextSessionID: 15,
		Grades: []Grade{
			{ID: 1, Subject: "Mathematics", Value: 5, Weight: 1, Quarter: prevQ, Comment: "Baseline test", Date: now.AddDate(0, 0, -44)},
			{ID: 2, Subject: "Mathematics", Value: 4, Weight: 0.5, Quarter: q, Comment: "Homework check", Date: now.AddDate(0, 0, -24)},
			{ID: 3, Subject: "Mathematics", Value: 4, Weight: 1, Quarter: q, Comment: "Quiz", Date: now.AddDate(0, 0, -17)},
			{ID: 4, Subject: "Mathematics", Value: 5, Weight: 2, Quarter: q, Comment: "Unit test", Date: now.AddDate(0, 0, -9)},
			{ID: 5, Subject: "Mathematics", Value: 5, Weight: 1, Quarter: q, Comment: "Board work", Date: now.AddDate(0, 0, -1)},
			{ID: 6, Subject: "Computer Science", Value: 4, Weight: 1, Quarter: q, Comment: "Algorithms lab", Date: now.AddDate(0, 0, -19)},
			{ID: 7, Subject: "Computer Science", Value: 5, Weight: 2, Quarter: q, Comment: "Go TUI project", Date: now.AddDate(0, 0, -4)},
			{ID: 8, Subject: "Physics", Value: 5, Weight: 1, Quarter: prevQ, Comment: "Mechanics", Date: now.AddDate(0, 0, -41)},
			{ID: 9, Subject: "Physics", Value: 3, Weight: 1.5, Quarter: q, Comment: "Oral quiz", Date: now.AddDate(0, 0, -15)},
			{ID: 10, Subject: "Physics", Value: 4, Weight: 1, Quarter: q, Comment: "Lab report", Date: now.AddDate(0, 0, -7)},
			{ID: 11, Subject: "Physics", Value: 5, Weight: 2, Quarter: q, Comment: "Forecast exam", Draft: true, Date: now},
			{ID: 12, Subject: "Literature", Value: 5, Weight: 1, Quarter: prevQ, Comment: "Reading log", Date: now.AddDate(0, 0, -38)},
			{ID: 13, Subject: "Literature", Value: 3, Weight: 2, Quarter: q, Comment: "Essay", Date: now.AddDate(0, 0, -10)},
		},
		Homeworks: []Homework{
			{ID: 1, Subject: "Mathematics", Task: "Solve problems #12–18", DueDate: now.Format("2006-01-02"), Priority: true, Done: false, Created: now},
			{ID: 2, Subject: "Computer Science", Task: "Ship ediary v2.6 analytics", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false, Created: now},
			{ID: 3, Subject: "History", Task: "Outline chapter 14", DueDate: now.AddDate(0, 0, -1).Format("2006-01-02"), Priority: false, Done: true, Created: now},
		},
		Schedule: []Lesson{
			{ID: 1, Day: 0, StartTime: "08:30", Subject: "Mathematics", Room: "304"},
			{ID: 2, Day: 0, StartTime: "09:25", Subject: "Physics", Room: "212"},
			{ID: 3, Day: 0, StartTime: "10:25", Subject: "Computer Science", Room: "401"},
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
			{ID: 12, Subject: "Mathematics", Minutes: 65, Notes: "Trigonometry identities", CompletedAt: now.AddDate(0, 0, -1)},
			{ID: 13, Subject: "Computer Science", Minutes: 50, Notes: "Graph algorithms", CompletedAt: now.Add(-2 * time.Hour)},
			{ID: 14, Subject: "Physics", Minutes: 25, Notes: "Momentum problems", CompletedAt: now.Add(-30 * time.Minute)},
		},
	}
}

// Clone creates a deep copy of the diary for immutable Undo/Redo snapshots.
func (d *Diary) Clone() *Diary {
	if d == nil {
		return nil
	}
	cp := *d
	cp.Grades = slices.Clone(d.Grades)
	cp.Homeworks = slices.Clone(d.Homeworks)
	cp.Schedule = slices.Clone(d.Schedule)
	cp.Exams = slices.Clone(d.Exams)
	cp.Notes = slices.Clone(d.Notes)
	cp.StudySessions = slices.Clone(d.StudySessions)
	return &cp
}

// Normalize repairs missing defaults, trims subject names, normalizes weights, and fixes ID counters.
func (d *Diary) Normalize() {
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
	for i := range d.Grades {
		d.Grades[i].Subject = strings.TrimSpace(d.Grades[i].Subject)
		d.Grades[i].Weight = NormalizeWeight(d.Grades[i].Weight)
		if d.Grades[i].Quarter < 1 || d.Grades[i].Quarter > 4 {
			d.Grades[i].Quarter = 1
		}
		if d.Grades[i].Date.IsZero() {
			d.Grades[i].Date = time.Now()
		}
		if d.Grades[i].ID >= d.NextGradeID {
			d.NextGradeID = d.Grades[i].ID + 1
		}
	}

	if d.NextHWID <= 0 {
		d.NextHWID = 1
	}
	for i := range d.Homeworks {
		d.Homeworks[i].Subject = strings.TrimSpace(d.Homeworks[i].Subject)
		if d.Homeworks[i].ID >= d.NextHWID {
			d.NextHWID = d.Homeworks[i].ID + 1
		}
	}

	if d.NextLessonID <= 0 {
		d.NextLessonID = 1
	}
	for i := range d.Schedule {
		d.Schedule[i].Subject = strings.TrimSpace(d.Schedule[i].Subject)
		if d.Schedule[i].Day < 0 || d.Schedule[i].Day >= WeekdayCount {
			d.Schedule[i].Day = 0
		}
		if d.Schedule[i].ID >= d.NextLessonID {
			d.NextLessonID = d.Schedule[i].ID + 1
		}
	}

	if d.NextExamID <= 0 {
		d.NextExamID = 1
	}
	for i := range d.Exams {
		d.Exams[i].Subject = strings.TrimSpace(d.Exams[i].Subject)
		if strings.TrimSpace(d.Exams[i].Kind) == "" {
			d.Exams[i].Kind = "Test"
		}
		if d.Exams[i].Created.IsZero() {
			d.Exams[i].Created = time.Now()
		}
		if d.Exams[i].ID >= d.NextExamID {
			d.NextExamID = d.Exams[i].ID + 1
		}
	}

	if d.NextSessionID <= 0 {
		d.NextSessionID = 1
	}
	validSessions := make([]StudySession, 0, len(d.StudySessions))
	for _, s := range d.StudySessions {
		if s.Minutes <= 0 {
			continue
		}
		s.Subject = strings.TrimSpace(s.Subject)
		if s.CompletedAt.IsZero() {
			s.CompletedAt = time.Now()
		}
		if s.ID <= 0 {
			s.ID = d.NextSessionID
			d.NextSessionID++
		} else if s.ID >= d.NextSessionID {
			d.NextSessionID = s.ID + 1
		}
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

// RenameSubject renames a subject across grades, homework, exams, schedule, notes, and focus sessions.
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

// AddStudySession logs a completed study/focus session.
func (d *Diary) AddStudySession(subject string, minutes int, notes string, completedAt time.Time) int {
	if d.NextSessionID <= 0 {
		d.NextSessionID = 1
	}
	if completedAt.IsZero() {
		completedAt = time.Now()
	}
	id := d.NextSessionID
	d.StudySessions = append(d.StudySessions, StudySession{
		ID:          id,
		Subject:     strings.TrimSpace(subject),
		Minutes:     minutes,
		Notes:       strings.TrimSpace(notes),
		CompletedAt: completedAt,
	})
	d.NextSessionID++
	d.UpdatedAt = time.Now()
	return id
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
			!strings.Contains(strings.ToLower(s.Notes), q) {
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
	if d.NextGradeID <= 0 {
		d.NextGradeID = 1
	}
	if date.IsZero() {
		date = time.Now()
	}
	id := d.NextGradeID
	d.Grades = append(d.Grades, Grade{
		ID:      id,
		Subject: strings.TrimSpace(subject),
		Value:   value,
		Weight:  NormalizeWeight(weight),
		Quarter: quarter,
		Comment: comment,
		Draft:   draft,
		Date:    date,
	})
	d.NextGradeID++
	d.UpdatedAt = time.Now()
	return id
}

func (d *Diary) UpdateGradeByID(id int, subject string, value int, weight float64, quarter int, comment string, date time.Time, draft bool) bool {
	for i := range d.Grades {
		if d.Grades[i].ID == id {
			d.Grades[i].Subject = strings.TrimSpace(subject)
			d.Grades[i].Value = value
			d.Grades[i].Weight = NormalizeWeight(weight)
			d.Grades[i].Quarter = quarter
			d.Grades[i].Comment = comment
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

// ToggleGradeDraftByID flips a grade between official and draft/forecast status.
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

func (d *Diary) AddLesson(day int, startTime, subject, room string) int {
	if d.NextLessonID <= 0 {
		d.NextLessonID = 1
	}
	id := d.NextLessonID
	d.Schedule = append(d.Schedule, Lesson{
		ID:        id,
		Day:       day,
		StartTime: startTime,
		Subject:   strings.TrimSpace(subject),
		Room:      room,
	})
	d.NextLessonID++
	d.UpdatedAt = time.Now()
	return id
}

func (d *Diary) UpdateLessonByID(id int, startTime, subject, room string) bool {
	for i := range d.Schedule {
		if d.Schedule[i].ID == id {
			d.Schedule[i].StartTime = startTime
			d.Schedule[i].Subject = strings.TrimSpace(subject)
			d.Schedule[i].Room = room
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

func (d *Diary) LessonsForDay(day int) []Lesson {
	res := make([]Lesson, 0)
	for _, l := range d.Schedule {
		if l.Day == day {
			res = append(res, l)
		}
	}
	slices.SortFunc(res, func(a, b Lesson) int {
		if c := cmp.Compare(a.StartTime, b.StartTime); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return res
}

func (d *Diary) FilterGrades(quarter int, query string, sortMode GradeSortMode) []Grade {
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]Grade, 0, len(d.Grades))
	for _, g := range d.Grades {
		if quarter > 0 && g.Quarter != quarter {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(g.Subject), q) &&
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
