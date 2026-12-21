package domain

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
)

type idCounters struct {
	subject    int
	grade      int
	remark     int
	attendance int
	hw         int
	lesson     int
	exam       int
	session    int
	holiday    int
	override   int
	prepTrack  int
	reviewCard int
}

// Diary is the v5.0.0 root aggregate holding all academic years, canonical subject directory,
// year-scoped operational records, exam prep tracks, SM-2 review cards, and settings.
type Diary struct {
	SchemaVersion     int                `json:"schema_version"`
	Owner             string             `json:"owner"`
	Settings          Settings           `json:"settings"`
	ActiveTimer       *TimerState        `json:"active_timer,omitempty"`
	Years             []YearConfig       `json:"years"`
	Subjects          []Subject          `json:"subjects,omitempty"`
	PeriodRanges      []PeriodRange      `json:"period_ranges,omitempty"`
	Holidays          []Holiday          `json:"holidays,omitempty"`
	UpdatedAt         time.Time          `json:"updated_at"`
	Grades            []Grade            `json:"grades"`
	Remarks           []Remark           `json:"remarks,omitempty"`
	Attendance        []Attendance       `json:"attendance,omitempty"`
	Homeworks         []Homework         `json:"homeworks"`
	Schedule          []Lesson           `json:"schedule"`
	ScheduleOverrides []ScheduleOverride `json:"schedule_overrides,omitempty"`
	BellSchedule      []BellSlot         `json:"bell_schedule,omitempty"`
	Exams             []Exam             `json:"exams"`
	ExamPrepTracks    []ExamPrepTrack    `json:"exam_prep_tracks,omitempty"`
	ReviewCards       []ReviewCard       `json:"review_cards,omitempty"`
	StudySessions     []StudySession     `json:"study_sessions,omitempty"`
	PeriodSnapshots   []PeriodSnapshot   `json:"period_snapshots,omitempty"`

	// Process-local state (never serialized into SQLite/JSON).
	viewYear    string
	mutationSeq uint64
	ids         idCounters
}

// MutationSeq returns a monotonically increasing in-memory mutation counter used by viewCache.
func (d *Diary) MutationSeq() uint64 {
	if d == nil {
		return 0
	}
	return d.mutationSeq
}

func (d *Diary) touch(now time.Time) {
	d.UpdatedAt = resolveNow(now)
	d.mutationSeq++
}

// NewEmptyDiary creates a clean personal diary initialized with the user's chosen settings and default bells.
func NewEmptyDiary(owner string, cfg Settings, yc YearConfig, now time.Time) *Diary {
	now = resolveNow(now)
	cfg.Normalize(now)
	if strings.TrimSpace(yc.Year) == "" {
		yc.Year = cfg.OperationalYear
	}
	yc.Normalize(now)
	cfg.OperationalYear = yc.Year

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
		BellSchedule:  DefaultBellSchedule(yc.Year),
	}
	d.Normalize(now)
	return d
}

// NewDemoDiary creates a starter v5.0.0 dataset localized to lang ("en" default or "ru").
func NewDemoDiary(lang string, now time.Time) *Diary {
	now = resolveNow(now)
	cfg := DefaultSettings(now)
	cfg.Language = lang
	cfg.OperationalYear = DefaultAcademicYear(now)
	cfg.Normalize(now)

	year := cfg.OperationalYear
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
			BellSchedule:  DefaultBellSchedule(year),
			Subjects: []Subject{
				{ID: 1, AcademicYear: year, Name: "Математика", Teacher: "Иванова Е.В.", TargetGrade100: 500, Notes: "Контрольные имеют вес ×2, домашние ×0.5", UpdatedAt: now},
				{ID: 2, AcademicYear: year, Name: "Физика", Teacher: "Петров А.С.", TargetGrade100: 500, Notes: "Добирать баллы на задачах и лабораторных", UpdatedAt: now},
				{ID: 3, AcademicYear: year, Name: "Информатика", Teacher: "Смирнов Д.И.", TargetGrade100: 500, UpdatedAt: now},
				{ID: 4, AcademicYear: year, Name: "Русский язык", UpdatedAt: now},
				{ID: 5, AcademicYear: year, Name: "История", UpdatedAt: now},
			},
			Grades: []Grade{
				{ID: 1, AcademicYear: year, Subject: "Математика", Value100: 500, Weight: 1, Period: prevP, Category: GradeCatClasswork, Comment: "Входная работа", Date: now.AddDate(0, 0, -44)},
				{ID: 2, AcademicYear: year, Subject: "Математика", Value100: 400, Weight: 0.5, Period: p, Category: GradeCatHW, Comment: "Домашняя работа", Date: now.AddDate(0, 0, -24)},
				{ID: 3, AcademicYear: year, Subject: "Математика", Value100: 450, Weight: 1, Period: p, Category: GradeCatQuiz, Comment: "Самостоятельная", Date: now.AddDate(0, 0, -17)},
				{ID: 4, AcademicYear: year, Subject: "Математика", Value100: 500, Weight: 2, Period: p, Category: GradeCatTest, Comment: "Контрольная работа", Date: now.AddDate(0, 0, -9)},
				{ID: 5, AcademicYear: year, Subject: "Математика", Value100: 500, Weight: 1, Period: p, Category: GradeCatClasswork, Comment: "Ответ у доски", Date: now.AddDate(0, 0, -1)},
				{ID: 6, AcademicYear: year, Subject: "Информатика", Value100: 400, Weight: 1, Period: p, Category: GradeCatQuiz, Comment: "Алгоритмы", Date: now.AddDate(0, 0, -19)},
				{ID: 7, AcademicYear: year, Subject: "Информатика", Value100: 500, Weight: 2, Period: p, Category: GradeCatTest, Comment: "Практика по Go", Date: now.AddDate(0, 0, -4)},
				{ID: 8, AcademicYear: year, Subject: "Физика", Value100: 500, Weight: 1, Period: prevP, Category: GradeCatClasswork, Comment: "Механика", Date: now.AddDate(0, 0, -41)},
				{ID: 9, AcademicYear: year, Subject: "Физика", Value100: 300, Weight: 1.5, Period: p, Category: GradeCatQuiz, Comment: "Проверочная", Date: now.AddDate(0, 0, -15)},
				{ID: 10, AcademicYear: year, Subject: "Физика", Value100: 400, Weight: 1, Period: p, Category: GradeCatClasswork, Comment: "Лабораторная", Date: now.AddDate(0, 0, -7)},
				{ID: 11, AcademicYear: year, Subject: "Физика", Value100: 500, Weight: 2, Period: p, Category: GradeCatExam, Comment: "Прогноз за зачет", Draft: true, Date: now},
				{ID: 12, AcademicYear: year, Subject: "Русский язык", Value100: 500, Weight: 1, Period: prevP, Category: GradeCatClasswork, Comment: "Изложение", Date: now.AddDate(0, 0, -38)},
				{ID: 13, AcademicYear: year, Subject: "Русский язык", Value100: 300, Weight: 2, Period: p, Category: GradeCatTest, Comment: "Диктант", Date: now.AddDate(0, 0, -10)},
				{ID: 14, AcademicYear: prevYear, Subject: "Математика", Value100: 500, Weight: 2, Period: 4, Category: GradeCatExam, Comment: "Итоговая за год", Date: now.AddDate(-1, 0, 0)},
				{ID: 15, AcademicYear: prevYear, Subject: "Физика", Value100: 400, Weight: 2, Period: 4, Category: GradeCatTest, Comment: "Годовая контрольная", Date: now.AddDate(-1, 0, 0)},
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
					ID: 1, AcademicYear: year, Subject: "Математика", Task: "Решить задачи №12–18", DueDate: now.Format("2006-01-02"), Priority: true, Done: false, Recurrence: RecurrenceWeekly, EstMinutes: 45, Tags: []string{"algebra"},
					Subtasks: []Subtask{
						{ID: 1, Title: "Номера 12–14", Done: true},
						{ID: 2, Title: "Номера 15–18", Done: false},
					},
					Created: now,
				},
				{ID: 2, AcademicYear: year, Subject: "Информатика", Task: "Проверить релиз ediary v5.0.0", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false, EstMinutes: 30, Tags: []string{"project"}, Created: now},
				{ID: 3, AcademicYear: year, Subject: "История", Task: "Конспект §14", DueDate: now.AddDate(0, 0, -1).Format("2006-01-02"), Priority: false, Done: true, Created: now},
			},
			Schedule: []Lesson{
				{ID: 1, AcademicYear: year, Day: 0, StartTime: "08:30", Subject: "Математика", Room: "304", WeekParity: WeekAll},
				{ID: 2, AcademicYear: year, Day: 0, StartTime: "09:25", Subject: "Физика", Room: "212", WeekParity: WeekAll},
				{ID: 3, AcademicYear: year, Day: 0, StartTime: "10:25", Subject: "Информатика", Room: "401", WeekParity: WeekOdd},
				{ID: 13, AcademicYear: year, Day: 0, StartTime: "10:25", Subject: "Физика (практикум)", Room: "214", WeekParity: WeekEven},
				{ID: 4, AcademicYear: year, Day: 1, StartTime: "08:30", Subject: "Русский язык", Room: "108"},
				{ID: 5, AcademicYear: year, Day: 1, StartTime: "09:25", Subject: "Математика", Room: "304"},
				{ID: 6, AcademicYear: year, Day: 2, StartTime: "08:30", Subject: "Физика", Room: "212"},
				{ID: 7, AcademicYear: year, Day: 2, StartTime: "09:25", Subject: "История", Room: "205"},
				{ID: 8, AcademicYear: year, Day: 3, StartTime: "08:30", Subject: "Математика", Room: "304"},
				{ID: 9, AcademicYear: year, Day: 3, StartTime: "09:25", Subject: "Информатика", Room: "401"},
				{ID: 10, AcademicYear: year, Day: 4, StartTime: "08:30", Subject: "Русский язык", Room: "108"},
				{ID: 11, AcademicYear: year, Day: 4, StartTime: "09:25", Subject: "Математика", Room: "304"},
				{ID: 12, AcademicYear: year, Day: 4, StartTime: "10:25", Subject: "Информатика", Room: "401"},
			},
			Exams: []Exam{
				{ID: 1, AcademicYear: year, Subject: "Математика", Title: "Тригонометрические уравнения", Kind: "Контрольная", Date: now.AddDate(0, 0, 2).Format("2006-01-02"), Room: "304", Notes: "Формулы двойного угла", Prepared: false, Created: now},
				{ID: 2, AcademicYear: year, Subject: "Физика", Title: "Законы сохранения", Kind: "Зачет", Date: now.AddDate(0, 0, 6).Format("2006-01-02"), Room: "212", Notes: "Импульс и энергия", Prepared: true, Created: now},
				{ID: 3, AcademicYear: year, Subject: "Информатика", Title: "Итоговая работа за период", Kind: "Экзамен", Date: now.AddDate(0, 0, 14).Format("2006-01-02"), Room: "401", Notes: "Графы и ДП", Prepared: false, Created: now},
			},
			ExamPrepTracks: []ExamPrepTrack{
				{
					ID: 1, AcademicYear: year, Subject: "Информатика", Title: "ЕГЭ по информатике", ExamType: "ЕГЭ",
					TargetScore: 95, MaxScore: 100, ExamDate: now.AddDate(0, 5, 0).Format("2006-01-02"),
					Topics: []ExamTopic{
						{ID: 1, Title: "Графы и кратчайшие пути", Status: TopicStatusMastered},
						{ID: 2, Title: "Динамическое программирование", Status: TopicStatusProgress},
						{ID: 3, Title: "Теория игр (задания 19–21)", Status: TopicStatusTodo},
					},
					Mocks: []MockAttempt{
						{ID: 1, Date: now.AddDate(0, 0, -14).Format("2006-01-02"), RawScore: 22, ScaledScore: 80, DurationMin: 210, Notes: "Пробник №1", RecordedAt: now.AddDate(0, 0, -14)},
						{ID: 2, Date: now.AddDate(0, 0, -3).Format("2006-01-02"), RawScore: 25, ScaledScore: 88, DurationMin: 200, Notes: "Пробник №2", RecordedAt: now.AddDate(0, 0, -3)},
					},
					UpdatedAt: now,
				},
			},
			ReviewCards: []ReviewCard{
				{
					ID: 1, AcademicYear: year, Subject: "Физика",
					Prompt:       "Когда сохраняется механическая энергия системы?",
					Answer:       "В замкнутой системе при отсутствии неконсервативных (диссипативных) сил вроде трения.",
					IntervalDays: 0, EaseFactor: DefaultSM2Ease, Repetitions: 0,
					NextReview: now.Format("2006-01-02"), CreatedAt: now,
				},
			},
			StudySessions: []StudySession{
				{ID: 1, AcademicYear: year, Subject: "Математика", Minutes: 20, Notes: "Повторение формул", CompletedAt: now.AddDate(0, 0, -64)},
				{ID: 2, AcademicYear: year, Subject: "Информатика", Minutes: 50, Notes: "Сортировки", CompletedAt: now.AddDate(0, 0, -57)},
				{ID: 3, AcademicYear: year, Subject: "Физика", Minutes: 75, Notes: "Кинематика", CompletedAt: now.AddDate(0, 0, -49)},
				{ID: 4, AcademicYear: year, Subject: "Математика", Minutes: 125, Notes: "Пробная контрольная", CompletedAt: now.AddDate(0, 0, -42)},
				{ID: 5, AcademicYear: year, Subject: "Русский язык", Minutes: 15, Notes: "Орфография", CompletedAt: now.AddDate(0, 0, -36)},
				{ID: 6, AcademicYear: year, Subject: "Информатика", Minutes: 50, Notes: "Деревья и кучи", CompletedAt: now.AddDate(0, 0, -29)},
				{ID: 7, AcademicYear: year, Subject: "Математика", Minutes: 90, Notes: "Логарифмы", CompletedAt: now.AddDate(0, 0, -21)},
				{ID: 8, AcademicYear: year, Subject: "Физика", Minutes: 45, Notes: "Динамика", CompletedAt: now.AddDate(0, 0, -14)},
				{ID: 9, AcademicYear: year, Subject: "Информатика", Minutes: 130, Notes: "Разбор олимпиадных задач", CompletedAt: now.AddDate(0, 0, -9)},
				{ID: 10, AcademicYear: year, Subject: "Математика", Minutes: 50, Notes: "Уравнения", CompletedAt: now.AddDate(0, 0, -5)},
				{ID: 11, AcademicYear: year, Subject: "Физика", Minutes: 25, Notes: "Задачи", CompletedAt: now.AddDate(0, 0, -2)},
				{ID: 12, AcademicYear: year, Subject: "Математика", Minutes: 65, Notes: "Тригонометрия", TargetKind: TargetKindExam, TargetID: 1, TargetTitle: "Тригонометрические уравнения", CompletedAt: now.AddDate(0, 0, -1)},
				{ID: 13, AcademicYear: year, Subject: "Информатика", Minutes: 50, Notes: "Алгоритмы на графах", TargetKind: TargetKindExam, TargetID: 3, TargetTitle: "Итоговая работа за период", CompletedAt: now.Add(-2 * time.Hour)},
				{ID: 14, AcademicYear: year, Subject: "Математика", Minutes: 25, Notes: "Номера 12–15", TargetKind: TargetKindHW, TargetID: 1, TargetTitle: "Решить задачи №12–18", CompletedAt: now.Add(-30 * time.Minute)},
			},
		}
	} else {
		d = &Diary{
			SchemaVersion: CurrentSchemaVersion,
			Owner:         "Student",
			Settings:      cfg,
			Years:         []YearConfig{ycPrev, ycCur},
			UpdatedAt:     now,
			BellSchedule:  DefaultBellSchedule(year),
			Subjects: []Subject{
				{ID: 1, AcademicYear: year, Name: "Mathematics", Teacher: "Dr. Smith", TargetGrade100: 500, Notes: "Unit tests carry ×2 weight, homework ×0.5", UpdatedAt: now},
				{ID: 2, AcademicYear: year, Name: "Physics", Teacher: "Prof. Clark", TargetGrade100: 500, Notes: "Focus on lab reports and problem sets", UpdatedAt: now},
				{ID: 3, AcademicYear: year, Name: "Computer Science", Teacher: "Dr. Lin", TargetGrade100: 500, UpdatedAt: now},
				{ID: 4, AcademicYear: year, Name: "Literature", UpdatedAt: now},
				{ID: 5, AcademicYear: year, Name: "History", UpdatedAt: now},
			},
			Grades: []Grade{
				{ID: 1, AcademicYear: year, Subject: "Mathematics", Value100: 500, Weight: 1, Period: prevP, Category: GradeCatClasswork, Comment: "Baseline test", Date: now.AddDate(0, 0, -44)},
				{ID: 2, AcademicYear: year, Subject: "Mathematics", Value100: 400, Weight: 0.5, Period: p, Category: GradeCatHW, Comment: "Homework check", Date: now.AddDate(0, 0, -24)},
				{ID: 3, AcademicYear: year, Subject: "Mathematics", Value100: 450, Weight: 1, Period: p, Category: GradeCatQuiz, Comment: "Quiz", Date: now.AddDate(0, 0, -17)},
				{ID: 4, AcademicYear: year, Subject: "Mathematics", Value100: 500, Weight: 2, Period: p, Category: GradeCatTest, Comment: "Unit test", Date: now.AddDate(0, 0, -9)},
				{ID: 5, AcademicYear: year, Subject: "Mathematics", Value100: 500, Weight: 1, Period: p, Category: GradeCatClasswork, Comment: "Board work", Date: now.AddDate(0, 0, -1)},
				{ID: 6, AcademicYear: year, Subject: "Computer Science", Value100: 400, Weight: 1, Period: p, Category: GradeCatQuiz, Comment: "Algorithms lab", Date: now.AddDate(0, 0, -19)},
				{ID: 7, AcademicYear: year, Subject: "Computer Science", Value100: 500, Weight: 2, Period: p, Category: GradeCatTest, Comment: "Go TUI project", Date: now.AddDate(0, 0, -4)},
				{ID: 8, AcademicYear: year, Subject: "Physics", Value100: 500, Weight: 1, Period: prevP, Category: GradeCatClasswork, Comment: "Mechanics", Date: now.AddDate(0, 0, -41)},
				{ID: 9, AcademicYear: year, Subject: "Physics", Value100: 300, Weight: 1.5, Period: p, Category: GradeCatQuiz, Comment: "Oral quiz", Date: now.AddDate(0, 0, -15)},
				{ID: 10, AcademicYear: year, Subject: "Physics", Value100: 400, Weight: 1, Period: p, Category: GradeCatClasswork, Comment: "Lab report", Date: now.AddDate(0, 0, -7)},
				{ID: 11, AcademicYear: year, Subject: "Physics", Value100: 500, Weight: 2, Period: p, Category: GradeCatExam, Comment: "Forecast exam", Draft: true, Date: now},
				{ID: 12, AcademicYear: year, Subject: "Literature", Value100: 500, Weight: 1, Period: prevP, Category: GradeCatClasswork, Comment: "Reading log", Date: now.AddDate(0, 0, -38)},
				{ID: 13, AcademicYear: year, Subject: "Literature", Value100: 300, Weight: 2, Period: p, Category: GradeCatTest, Comment: "Essay", Date: now.AddDate(0, 0, -10)},
				{ID: 14, AcademicYear: prevYear, Subject: "Mathematics", Value100: 500, Weight: 2, Period: 4, Category: GradeCatExam, Comment: "Year final", Date: now.AddDate(-1, 0, 0)},
				{ID: 15, AcademicYear: prevYear, Subject: "Physics", Value100: 400, Weight: 2, Period: 4, Category: GradeCatTest, Comment: "Year test", Date: now.AddDate(-1, 0, 0)},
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
					ID: 1, AcademicYear: year, Subject: "Mathematics", Task: "Solve problems #12–18", DueDate: now.Format("2006-01-02"), Priority: true, Done: false, Recurrence: RecurrenceWeekly, EstMinutes: 45, Tags: []string{"algebra"},
					Subtasks: []Subtask{
						{ID: 1, Title: "Problems 12–14", Done: true},
						{ID: 2, Title: "Problems 15–18", Done: false},
					},
					Created: now,
				},
				{ID: 2, AcademicYear: year, Subject: "Computer Science", Task: "Ship ediary v5.0.0 release", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false, EstMinutes: 30, Tags: []string{"project"}, Created: now},
				{ID: 3, AcademicYear: year, Subject: "History", Task: "Outline chapter 14", DueDate: now.AddDate(0, 0, -1).Format("2006-01-02"), Priority: false, Done: true, Created: now},
			},
			Schedule: []Lesson{
				{ID: 1, AcademicYear: year, Day: 0, StartTime: "08:30", Subject: "Mathematics", Room: "304", WeekParity: WeekAll},
				{ID: 2, AcademicYear: year, Day: 0, StartTime: "09:25", Subject: "Physics", Room: "212", WeekParity: WeekAll},
				{ID: 3, AcademicYear: year, Day: 0, StartTime: "10:25", Subject: "Computer Science", Room: "401", WeekParity: WeekOdd},
				{ID: 13, AcademicYear: year, Day: 0, StartTime: "10:25", Subject: "Physics Lab", Room: "214", WeekParity: WeekEven},
				{ID: 4, AcademicYear: year, Day: 1, StartTime: "08:30", Subject: "Literature", Room: "108"},
				{ID: 5, AcademicYear: year, Day: 1, StartTime: "09:25", Subject: "Mathematics", Room: "304"},
				{ID: 6, AcademicYear: year, Day: 2, StartTime: "08:30", Subject: "Physics", Room: "212"},
				{ID: 7, AcademicYear: year, Day: 2, StartTime: "09:25", Subject: "History", Room: "205"},
				{ID: 8, AcademicYear: year, Day: 3, StartTime: "08:30", Subject: "Mathematics", Room: "304"},
				{ID: 9, AcademicYear: year, Day: 3, StartTime: "09:25", Subject: "Computer Science", Room: "401"},
				{ID: 10, AcademicYear: year, Day: 4, StartTime: "08:30", Subject: "Literature", Room: "108"},
				{ID: 11, AcademicYear: year, Day: 4, StartTime: "09:25", Subject: "Mathematics", Room: "304"},
				{ID: 12, AcademicYear: year, Day: 4, StartTime: "10:25", Subject: "Computer Science", Room: "401"},
			},
			Exams: []Exam{
				{ID: 1, AcademicYear: year, Subject: "Mathematics", Title: "Trigonometric equations", Kind: "Test", Date: now.AddDate(0, 0, 2).Format("2006-01-02"), Room: "304", Notes: "Double-angle identities", Prepared: false, Created: now},
				{ID: 2, AcademicYear: year, Subject: "Physics", Title: "Conservation laws", Kind: "Quiz", Date: now.AddDate(0, 0, 6).Format("2006-01-02"), Room: "212", Notes: "Momentum and energy", Prepared: true, Created: now},
				{ID: 3, AcademicYear: year, Subject: "Computer Science", Title: "Period final exam", Kind: "Exam", Date: now.AddDate(0, 0, 14).Format("2006-01-02"), Room: "401", Notes: "Graphs and dynamic programming", Prepared: false, Created: now},
			},
			ExamPrepTracks: []ExamPrepTrack{
				{
					ID: 1, AcademicYear: year, Subject: "Computer Science", Title: "CS National Exam", ExamType: "Exam",
					TargetScore: 95, MaxScore: 100, ExamDate: now.AddDate(0, 5, 0).Format("2006-01-02"),
					Topics: []ExamTopic{
						{ID: 1, Title: "Graphs & shortest paths", Status: TopicStatusMastered},
						{ID: 2, Title: "Dynamic programming", Status: TopicStatusProgress},
						{ID: 3, Title: "Game theory", Status: TopicStatusTodo},
					},
					Mocks: []MockAttempt{
						{ID: 1, Date: now.AddDate(0, 0, -14).Format("2006-01-02"), RawScore: 22, ScaledScore: 80, DurationMin: 210, Notes: "Mock #1", RecordedAt: now.AddDate(0, 0, -14)},
						{ID: 2, Date: now.AddDate(0, 0, -3).Format("2006-01-02"), RawScore: 25, ScaledScore: 88, DurationMin: 200, Notes: "Mock #2", RecordedAt: now.AddDate(0, 0, -3)},
					},
					UpdatedAt: now,
				},
			},
			ReviewCards: []ReviewCard{
				{
					ID: 1, AcademicYear: year, Subject: "Physics",
					Prompt:       "When is total mechanical energy conserved?",
					Answer:       "In an isolated system with no non-conservative (dissipative) forces such as friction.",
					IntervalDays: 0, EaseFactor: DefaultSM2Ease, Repetitions: 0,
					NextReview: now.Format("2006-01-02"), CreatedAt: now,
				},
			},
			StudySessions: []StudySession{
				{ID: 1, AcademicYear: year, Subject: "Mathematics", Minutes: 20, Notes: "Formula review", CompletedAt: now.AddDate(0, 0, -64)},
				{ID: 2, AcademicYear: year, Subject: "Computer Science", Minutes: 50, Notes: "Sorting algorithms", CompletedAt: now.AddDate(0, 0, -57)},
				{ID: 3, AcademicYear: year, Subject: "Physics", Minutes: 75, Notes: "Kinematics", CompletedAt: now.AddDate(0, 0, -49)},
				{ID: 4, AcademicYear: year, Subject: "Mathematics", Minutes: 125, Notes: "Mock unit test", CompletedAt: now.AddDate(0, 0, -42)},
				{ID: 5, AcademicYear: year, Subject: "Literature", Minutes: 15, Notes: "Essay outline", CompletedAt: now.AddDate(0, 0, -36)},
				{ID: 6, AcademicYear: year, Subject: "Computer Science", Minutes: 50, Notes: "Trees and heaps", CompletedAt: now.AddDate(0, 0, -29)},
				{ID: 7, AcademicYear: year, Subject: "Mathematics", Minutes: 90, Notes: "Logarithms", CompletedAt: now.AddDate(0, 0, -21)},
				{ID: 8, AcademicYear: year, Subject: "Physics", Minutes: 45, Notes: "Dynamics", CompletedAt: now.AddDate(0, 0, -14)},
				{ID: 9, AcademicYear: year, Subject: "Computer Science", Minutes: 130, Notes: "Contest problem set", CompletedAt: now.AddDate(0, 0, -9)},
				{ID: 10, AcademicYear: year, Subject: "Mathematics", Minutes: 50, Notes: "Equations", CompletedAt: now.AddDate(0, 0, -5)},
				{ID: 11, AcademicYear: year, Subject: "Physics", Minutes: 25, Notes: "Problem set", CompletedAt: now.AddDate(0, 0, -2)},
				{ID: 12, AcademicYear: year, Subject: "Mathematics", Minutes: 65, Notes: "Trigonometry identities", TargetKind: TargetKindExam, TargetID: 1, TargetTitle: "Trigonometric equations", CompletedAt: now.AddDate(0, 0, -1)},
				{ID: 13, AcademicYear: year, Subject: "Computer Science", Minutes: 50, Notes: "Graph algorithms", TargetKind: TargetKindExam, TargetID: 3, TargetTitle: "Period final exam", CompletedAt: now.Add(-2 * time.Hour)},
				{ID: 14, AcademicYear: year, Subject: "Mathematics", Minutes: 25, Notes: "Problems 12–15", TargetKind: TargetKindHW, TargetID: 1, TargetTitle: "Solve problems #12–18", CompletedAt: now.Add(-30 * time.Minute)},
			},
		}
	}
	d.Normalize(now)
	return d
}

// Clone creates a deep copy of the diary for immutable snapshots.
func (d *Diary) Clone() *Diary {
	if d == nil {
		return nil
	}
	cp := *d
	cp.Settings.RestWeekdays = slices.Clone(d.Settings.RestWeekdays)
	if d.ActiveTimer != nil {
		ts := *d.ActiveTimer
		cp.ActiveTimer = &ts
	}
	cp.Years = slices.Clone(d.Years)
	cp.PeriodRanges = slices.Clone(d.PeriodRanges)
	cp.Holidays = slices.Clone(d.Holidays)
	cp.Grades = slices.Clone(d.Grades)
	cp.Remarks = slices.Clone(d.Remarks)
	cp.Attendance = slices.Clone(d.Attendance)
	cp.Schedule = slices.Clone(d.Schedule)
	cp.ScheduleOverrides = slices.Clone(d.ScheduleOverrides)
	cp.BellSchedule = slices.Clone(d.BellSchedule)
	cp.Exams = slices.Clone(d.Exams)
	cp.ReviewCards = slices.Clone(d.ReviewCards)
	cp.StudySessions = slices.Clone(d.StudySessions)

	if len(d.Subjects) > 0 {
		cp.Subjects = make([]Subject, len(d.Subjects))
		for i, s := range d.Subjects {
			s.CategoryWeights = maps.Clone(s.CategoryWeights)
			cp.Subjects[i] = s
		}
	}
	if len(d.Homeworks) > 0 {
		cp.Homeworks = make([]Homework, len(d.Homeworks))
		for i, h := range d.Homeworks {
			h.Tags = slices.Clone(h.Tags)
			h.Subtasks = slices.Clone(h.Subtasks)
			cp.Homeworks[i] = h
		}
	}
	if len(d.ExamPrepTracks) > 0 {
		cp.ExamPrepTracks = make([]ExamPrepTrack, len(d.ExamPrepTracks))
		for i, tr := range d.ExamPrepTracks {
			tr.Topics = slices.Clone(tr.Topics)
			tr.Mocks = slices.Clone(tr.Mocks)
			cp.ExamPrepTracks[i] = tr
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

func nextIDFrom[T any](counter *int, slice []T, getID func(T) int) int {
	if *counter <= 0 {
		*counter = 1
		for _, item := range slice {
			if id := getID(item); id >= *counter {
				*counter = id + 1
			}
		}
	}
	id := *counter
	*counter++
	return id
}

func (d *Diary) nextSubjectID() int {
	return nextIDFrom(&d.ids.subject, d.Subjects, func(s Subject) int { return s.ID })
}
func (d *Diary) nextGradeID() int {
	return nextIDFrom(&d.ids.grade, d.Grades, func(g Grade) int { return g.ID })
}
func (d *Diary) nextRemarkID() int {
	return nextIDFrom(&d.ids.remark, d.Remarks, func(r Remark) int { return r.ID })
}
func (d *Diary) nextAttendanceID() int {
	return nextIDFrom(&d.ids.attendance, d.Attendance, func(a Attendance) int { return a.ID })
}
func (d *Diary) nextHWID() int {
	return nextIDFrom(&d.ids.hw, d.Homeworks, func(h Homework) int { return h.ID })
}
func (d *Diary) nextLessonID() int {
	return nextIDFrom(&d.ids.lesson, d.Schedule, func(l Lesson) int { return l.ID })
}
func (d *Diary) nextExamID() int {
	return nextIDFrom(&d.ids.exam, d.Exams, func(e Exam) int { return e.ID })
}
func (d *Diary) nextSessionID() int {
	return nextIDFrom(&d.ids.session, d.StudySessions, func(s StudySession) int { return s.ID })
}
func (d *Diary) nextHolidayID() int {
	return nextIDFrom(&d.ids.holiday, d.Holidays, func(h Holiday) int { return h.ID })
}
func (d *Diary) nextOverrideID() int {
	return nextIDFrom(&d.ids.override, d.ScheduleOverrides, func(o ScheduleOverride) int { return o.ID })
}
func (d *Diary) nextPrepTrackID() int {
	return nextIDFrom(&d.ids.prepTrack, d.ExamPrepTracks, func(t ExamPrepTrack) int { return t.ID })
}
func (d *Diary) nextReviewCardID() int {
	return nextIDFrom(&d.ids.reviewCard, d.ReviewCards, func(c ReviewCard) int { return c.ID })
}

func cleanCategoryWeightsMap(m map[string]float64) map[string]float64 {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]float64, len(m))
	for k, v := range m {
		cat := NormalizeGradeCategory(k)
		if cat == GradeCatNone || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			continue
		}
		out[cat] = math.Round(v*100) / 100
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Normalize enforces non-destructive v5.0.0 data invariants: valid configs, canonical Subject directory
// links, unique positive IDs, and consistent year registration — without clamping existing grade values.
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

	opYear := d.Settings.OperationalYear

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
			y = opYear
		}
		norm := NormalizeAcademicYear(y, now)
		if _, ok := yearMap[norm]; !ok {
			yearMap[norm] = DefaultYearConfig(norm)
		}
		return norm
	}
	ensureYear(opYear)

	// 1. Canonical Subjects directory (scoped per academic year, case-insensitive uniqueness).
	type subjLookupKey struct {
		year    string
		nameLow string
	}
	maxSubjID := 0
	for _, s := range d.Subjects {
		if s.ID > maxSubjID {
			maxSubjID = s.ID
		}
	}
	d.ids.subject = max(d.ids.subject, maxSubjID+1)
	seenSubjIDs := make(map[int]struct{}, len(d.Subjects))
	subjByKey := make(map[subjLookupKey]Subject, len(d.Subjects)+16)
	subjByID := make(map[int]Subject, len(d.Subjects)+16)

	for _, s := range d.Subjects {
		s.Name = strings.TrimSpace(s.Name)
		if s.Name == "" {
			continue
		}
		s.AcademicYear = ensureYear(s.AcademicYear)
		s.Teacher = strings.TrimSpace(s.Teacher)
		s.Color = strings.TrimSpace(s.Color)
		s.Notes = strings.TrimSpace(s.Notes)
		s.Credits = NormalizeCredits(s.Credits)
		if s.TargetGrade100 < 0 {
			s.TargetGrade100 = 0
		}
		s.SyllabusMode = NormalizeSyllabusMode(s.SyllabusMode)
		s.CategoryWeights = cleanCategoryWeightsMap(s.CategoryWeights)
		s.DropLowest = max(0, min(10, s.DropLowest))
		if s.UpdatedAt.IsZero() {
			s.UpdatedAt = now
		}
		k := subjLookupKey{year: s.AcademicYear, nameLow: strings.ToLower(s.Name)}
		if _, dupName := subjByKey[k]; dupName {
			continue
		}
		if s.ID <= 0 {
			s.ID = d.nextSubjectID()
		} else if _, dupID := seenSubjIDs[s.ID]; dupID {
			s.ID = d.nextSubjectID()
		}
		seenSubjIDs[s.ID] = struct{}{}
		subjByKey[k] = s
		subjByID[s.ID] = s
	}

	resolveSubj := func(year string, id int, name string) (int, string) {
		name = strings.TrimSpace(name)
		if id > 0 {
			if existing, ok := subjByID[id]; ok && existing.AcademicYear == year {
				if name == "" || strings.EqualFold(existing.Name, name) {
					return existing.ID, existing.Name
				}
			}
		}
		if name == "" {
			return 0, ""
		}
		k := subjLookupKey{year: year, nameLow: strings.ToLower(name)}
		if existing, ok := subjByKey[k]; ok {
			return existing.ID, existing.Name
		}
		created := Subject{
			ID:           d.nextSubjectID(),
			AcademicYear: year,
			Name:         name,
			SyllabusMode: SyllabusModePoints,
			UpdatedAt:    now,
		}
		seenSubjIDs[created.ID] = struct{}{}
		subjByKey[k] = created
		subjByID[created.ID] = created
		return created.ID, created.Name
	}

	// 2. PeriodRanges
	type prKey struct {
		year   string
		period int
	}
	prMap := make(map[prKey]PeriodRange, len(d.PeriodRanges))
	for _, pr := range d.PeriodRanges {
		if pr.Period < 1 || pr.Period > 4 {
			continue
		}
		pr.AcademicYear = ensureYear(pr.AcademicYear)
		pr.StartDate = strings.TrimSpace(pr.StartDate)
		pr.EndDate = strings.TrimSpace(pr.EndDate)
		if _, err1 := time.Parse("2006-01-02", pr.StartDate); err1 != nil {
			continue
		}
		if _, err2 := time.Parse("2006-01-02", pr.EndDate); err2 != nil || pr.EndDate < pr.StartDate {
			continue
		}
		prMap[prKey{year: pr.AcademicYear, period: pr.Period}] = pr
	}
	if len(prMap) > 0 {
		d.PeriodRanges = make([]PeriodRange, 0, len(prMap))
		for _, pr := range prMap {
			d.PeriodRanges = append(d.PeriodRanges, pr)
		}
		slices.SortFunc(d.PeriodRanges, func(a, b PeriodRange) int {
			if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
				return c
			}
			return cmp.Compare(a.Period, b.Period)
		})
	} else {
		d.PeriodRanges = nil
	}

	// 3. Holidays
	maxHolID := 0
	for _, h := range d.Holidays {
		if h.ID > maxHolID {
			maxHolID = h.ID
		}
	}
	d.ids.holiday = max(d.ids.holiday, maxHolID+1)
	seenHolIDs := make(map[int]struct{}, len(d.Holidays))
	cleanHolidays := make([]Holiday, 0, len(d.Holidays))
	for _, h := range d.Holidays {
		h.Name = strings.TrimSpace(h.Name)
		h.StartDate = strings.TrimSpace(h.StartDate)
		h.EndDate = strings.TrimSpace(h.EndDate)
		if h.Name == "" {
			continue
		}
		if _, err1 := time.Parse("2006-01-02", h.StartDate); err1 != nil {
			continue
		}
		if _, err2 := time.Parse("2006-01-02", h.EndDate); err2 != nil || h.EndDate < h.StartDate {
			continue
		}
		h.AcademicYear = ensureYear(h.AcademicYear)
		if h.ID <= 0 {
			h.ID = d.nextHolidayID()
		} else if _, dup := seenHolIDs[h.ID]; dup {
			h.ID = d.nextHolidayID()
		}
		seenHolIDs[h.ID] = struct{}{}
		cleanHolidays = append(cleanHolidays, h)
	}
	slices.SortFunc(cleanHolidays, func(a, b Holiday) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		if c := cmp.Compare(a.StartDate, b.StartDate); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	d.Holidays = cleanHolidays

	// 4. Grades (never destructively clamp Value100 or Period).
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
		g.AcademicYear = ensureYear(g.AcademicYear)
		g.SubjectID, g.Subject = resolveSubj(g.AcademicYear, g.SubjectID, g.Subject)
		if g.Subject == "" {
			continue
		}
		g.Category = NormalizeGradeCategory(g.Category)
		g.Comment = strings.TrimSpace(g.Comment)
		g.Weight = NormalizeWeight(g.Weight)
		if g.Period < 1 {
			g.Period = 1
		}
		if g.Value100 < 0 {
			g.Value100 = 0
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

	// 5. Remarks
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
		r.AcademicYear = ensureYear(r.AcademicYear)
		r.SubjectID, r.Subject = resolveSubj(r.AcademicYear, r.SubjectID, r.Subject)
		r.Text = strings.TrimSpace(r.Text)
		if r.Subject == "" && r.Text == "" {
			continue
		}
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

	// 6. Attendance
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
		a.AcademicYear = ensureYear(a.AcademicYear)
		a.SubjectID, a.Subject = resolveSubj(a.AcademicYear, a.SubjectID, a.Subject)
		a.Reason = strings.TrimSpace(a.Reason)
		if a.Subject == "" {
			continue
		}
		a.Kind = NormalizeAttendanceKind(a.Kind)
		a.Lessons = max(1, min(10, a.Lessons))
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

	// 7. Homeworks & Subtasks (year-scoped)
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
		h.AcademicYear = ensureYear(h.AcademicYear)
		h.SubjectID, h.Subject = resolveSubj(h.AcademicYear, h.SubjectID, h.Subject)
		h.Task = strings.TrimSpace(h.Task)
		h.DueDate = strings.TrimSpace(h.DueDate)
		h.Link = strings.TrimSpace(h.Link)
		if h.Subject == "" && h.Task == "" {
			continue
		}
		h.Recurrence = NormalizeRecurrence(h.Recurrence)
		if h.EstMinutes < 0 {
			h.EstMinutes = 0
		} else if h.EstMinutes > 1440 {
			h.EstMinutes = 1440
		}
		h.Tags = NormalizeTags(h.Tags)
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

	// 8. Schedule (year-scoped)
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
		l.AcademicYear = ensureYear(l.AcademicYear)
		l.SubjectID, l.Subject = resolveSubj(l.AcademicYear, l.SubjectID, l.Subject)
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

	// 9. ScheduleOverrides (year-scoped)
	maxOvID := 0
	for _, ov := range d.ScheduleOverrides {
		if ov.ID > maxOvID {
			maxOvID = ov.ID
		}
	}
	d.ids.override = max(d.ids.override, maxOvID+1)
	seenOvIDs := make(map[int]struct{}, len(d.ScheduleOverrides))
	cleanOv := make([]ScheduleOverride, 0, len(d.ScheduleOverrides))
	for _, ov := range d.ScheduleOverrides {
		ov.Date = strings.TrimSpace(ov.Date)
		if _, err := time.Parse("2006-01-02", ov.Date); err != nil {
			continue
		}
		ov.AcademicYear = ensureYear(ov.AcademicYear)
		if strings.TrimSpace(ov.Subject) != "" || ov.SubjectID > 0 {
			ov.SubjectID, ov.Subject = resolveSubj(ov.AcademicYear, ov.SubjectID, ov.Subject)
		}
		if strings.TrimSpace(ov.StartTime) != "" {
			if mins, ok := parseClockMinutes(ov.StartTime); ok {
				ov.StartTime = formatClockMinutes(mins)
			} else {
				ov.StartTime = ""
			}
		}
		ov.Room = strings.TrimSpace(ov.Room)
		ov.Notes = strings.TrimSpace(ov.Notes)
		if ov.LessonID <= 0 && (ov.Canceled || ov.Subject == "" || ov.StartTime == "") {
			continue
		}
		if ov.ID <= 0 {
			ov.ID = d.nextOverrideID()
		} else if _, dup := seenOvIDs[ov.ID]; dup {
			ov.ID = d.nextOverrideID()
		}
		seenOvIDs[ov.ID] = struct{}{}
		cleanOv = append(cleanOv, ov)
	}
	slices.SortFunc(cleanOv, func(a, b ScheduleOverride) int {
		if c := cmp.Compare(a.Date, b.Date); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	d.ScheduleOverrides = cleanOv

	// 10. BellSchedule (year-scoped)
	if len(d.BellSchedule) > 0 {
		type bellKey struct {
			year string
			num  int
		}
		seenBells := make(map[bellKey]BellSlot, len(d.BellSchedule))
		for _, bs := range d.BellSchedule {
			if bs.LessonNumber < 1 || bs.LessonNumber > 20 {
				continue
			}
			startM, okS := parseClockMinutes(bs.StartTime)
			endM, okE := parseClockMinutes(bs.EndTime)
			if !okS || !okE || endM <= startM {
				continue
			}
			bs.AcademicYear = ensureYear(bs.AcademicYear)
			bs.StartTime = formatClockMinutes(startM)
			bs.EndTime = formatClockMinutes(endM)
			seenBells[bellKey{year: bs.AcademicYear, num: bs.LessonNumber}] = bs
		}
		d.BellSchedule = make([]BellSlot, 0, len(seenBells))
		for _, bs := range seenBells {
			d.BellSchedule = append(d.BellSchedule, bs)
		}
		slices.SortFunc(d.BellSchedule, func(a, b BellSlot) int {
			if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
				return c
			}
			return cmp.Compare(a.LessonNumber, b.LessonNumber)
		})
	}

	// 11. Exams (year-scoped)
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
		ex.AcademicYear = ensureYear(ex.AcademicYear)
		ex.SubjectID, ex.Subject = resolveSubj(ex.AcademicYear, ex.SubjectID, ex.Subject)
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

	// 12. ExamPrepTracks (year-scoped)
	maxTrackID := 0
	for _, tr := range d.ExamPrepTracks {
		if tr.ID > maxTrackID {
			maxTrackID = tr.ID
		}
	}
	d.ids.prepTrack = max(d.ids.prepTrack, maxTrackID+1)
	seenTrackIDs := make(map[int]struct{}, len(d.ExamPrepTracks))
	cleanTracks := make([]ExamPrepTrack, 0, len(d.ExamPrepTracks))
	for _, tr := range d.ExamPrepTracks {
		tr.AcademicYear = ensureYear(tr.AcademicYear)
		tr.SubjectID, tr.Subject = resolveSubj(tr.AcademicYear, tr.SubjectID, tr.Subject)
		tr.Title = strings.TrimSpace(tr.Title)
		tr.ExamType = strings.TrimSpace(tr.ExamType)
		tr.ExamDate = strings.TrimSpace(tr.ExamDate)
		if tr.Title == "" && tr.Subject == "" {
			continue
		}
		if tr.Title == "" {
			tr.Title = tr.Subject
		}
		if tr.MaxScore <= 0 {
			tr.MaxScore = 100
		}
		tr.TargetScore = max(0, min(tr.MaxScore, tr.TargetScore))
		if tr.UpdatedAt.IsZero() {
			tr.UpdatedAt = now
		}
		if tr.ID <= 0 {
			tr.ID = d.nextPrepTrackID()
		} else if _, dup := seenTrackIDs[tr.ID]; dup {
			tr.ID = d.nextPrepTrackID()
		}
		seenTrackIDs[tr.ID] = struct{}{}

		if len(tr.Topics) > 0 {
			nextTop := 1
			for _, tp := range tr.Topics {
				if tp.ID >= nextTop {
					nextTop = tp.ID + 1
				}
			}
			cleanTops := make([]ExamTopic, 0, len(tr.Topics))
			seenTop := make(map[int]struct{}, len(tr.Topics))
			for _, tp := range tr.Topics {
				tp.Title = strings.TrimSpace(tp.Title)
				if tp.Title == "" {
					continue
				}
				tp.Status = NormalizeTopicStatus(tp.Status)
				if tp.ID <= 0 {
					tp.ID = nextTop
					nextTop++
				} else if _, dup := seenTop[tp.ID]; dup {
					tp.ID = nextTop
					nextTop++
				}
				seenTop[tp.ID] = struct{}{}
				cleanTops = append(cleanTops, tp)
			}
			tr.Topics = cleanTops
		}

		if len(tr.Mocks) > 0 {
			nextMock := 1
			for _, mk := range tr.Mocks {
				if mk.ID >= nextMock {
					nextMock = mk.ID + 1
				}
			}
			cleanMocks := make([]MockAttempt, 0, len(tr.Mocks))
			seenMk := make(map[int]struct{}, len(tr.Mocks))
			for _, mk := range tr.Mocks {
				mk.Date = strings.TrimSpace(mk.Date)
				if mk.Date == "" {
					mk.Date = now.Format("2006-01-02")
				}
				mk.ScaledScore = max(0, min(tr.MaxScore, mk.ScaledScore))
				mk.Notes = strings.TrimSpace(mk.Notes)
				if mk.RecordedAt.IsZero() {
					mk.RecordedAt = now
				}
				if mk.ID <= 0 {
					mk.ID = nextMock
					nextMock++
				} else if _, dup := seenMk[mk.ID]; dup {
					mk.ID = nextMock
					nextMock++
				}
				seenMk[mk.ID] = struct{}{}
				cleanMocks = append(cleanMocks, mk)
			}
			tr.Mocks = cleanMocks
		}
		cleanTracks = append(cleanTracks, tr)
	}
	d.ExamPrepTracks = cleanTracks

	// 13. ReviewCards (SM-2, year-scoped)
	maxCardID := 0
	for _, rc := range d.ReviewCards {
		if rc.ID > maxCardID {
			maxCardID = rc.ID
		}
	}
	d.ids.reviewCard = max(d.ids.reviewCard, maxCardID+1)
	seenCardIDs := make(map[int]struct{}, len(d.ReviewCards))
	cleanCards := make([]ReviewCard, 0, len(d.ReviewCards))
	for _, rc := range d.ReviewCards {
		rc.AcademicYear = ensureYear(rc.AcademicYear)
		rc.SubjectID, rc.Subject = resolveSubj(rc.AcademicYear, rc.SubjectID, rc.Subject)
		rc.Prompt = strings.TrimSpace(rc.Prompt)
		rc.Answer = strings.TrimSpace(rc.Answer)
		if rc.Prompt == "" {
			continue
		}
		if math.IsNaN(rc.EaseFactor) || math.IsInf(rc.EaseFactor, 0) || rc.EaseFactor < MinSM2Ease {
			rc.EaseFactor = DefaultSM2Ease
		}
		if rc.IntervalDays < 0 {
			rc.IntervalDays = 0
		}
		if rc.Repetitions < 0 {
			rc.Repetitions = 0
		}
		if rc.CreatedAt.IsZero() {
			rc.CreatedAt = now
		}
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(rc.NextReview)); err != nil {
			rc.NextReview = now.Format("2006-01-02")
		}
		if rc.ID <= 0 {
			rc.ID = d.nextReviewCardID()
		} else if _, dup := seenCardIDs[rc.ID]; dup {
			rc.ID = d.nextReviewCardID()
		}
		seenCardIDs[rc.ID] = struct{}{}
		cleanCards = append(cleanCards, rc)
	}
	d.ReviewCards = cleanCards

	// 14. StudySessions (year-scoped)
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
		s.AcademicYear = ensureYear(s.AcademicYear)
		if strings.TrimSpace(s.Subject) != "" || s.SubjectID > 0 {
			s.SubjectID, s.Subject = resolveSubj(s.AcademicYear, s.SubjectID, s.Subject)
		} else {
			s.SubjectID = 0
			s.Subject = ""
		}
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

	// 15. PeriodSnapshots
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
		for i := range snap.Subjects {
			_, canon := resolveSubj(snap.AcademicYear, 0, snap.Subjects[i].Subject)
			if canon != "" {
				snap.Subjects[i].Subject = canon
			}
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

	// Final sorted Subjects slice.
	d.Subjects = make([]Subject, 0, len(subjByKey))
	for _, s := range subjByKey {
		d.Subjects = append(d.Subjects, s)
	}
	slices.SortFunc(d.Subjects, func(a, b Subject) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})

	// Final sorted Years slice.
	d.Years = make([]YearConfig, 0, len(yearMap))
	for _, yc := range yearMap {
		d.Years = append(d.Years, yc)
	}
	slices.SortFunc(d.Years, func(a, b YearConfig) int {
		return cmp.Compare(a.Year, b.Year)
	})

	if d.viewYear != "" {
		if _, ok := yearMap[d.viewYear]; !ok {
			d.viewYear = d.Settings.OperationalYear
		}
	}
}

// ── Academic Year & ViewYear / OperationalYear Management ────────────────────

// OperationalYear returns the shared working academic year persisted in DB (used by Bot, Reminders, default CLI).
func (d *Diary) OperationalYear() string {
	if strings.TrimSpace(d.Settings.OperationalYear) != "" {
		return d.Settings.OperationalYear
	}
	if len(d.Years) > 0 {
		return d.Years[len(d.Years)-1].Year
	}
	return DefaultAcademicYear(time.Now())
}

// ViewYear returns the process-local viewed academic year (falls back to OperationalYear).
func (d *Diary) ViewYear() string {
	if strings.TrimSpace(d.viewYear) != "" {
		return d.viewYear
	}
	return d.OperationalYear()
}

// ActiveYear returns the currently viewed academic year (alias of ViewYear for readability across queries).
func (d *Diary) ActiveYear() string {
	return d.ViewYear()
}

// IsOperationalYear reports whether the currently viewed year is the shared OperationalYear.
func (d *Diary) IsOperationalYear() bool {
	return d.ViewYear() == d.OperationalYear()
}

// HasAcademicYear reports whether year is registered in d.Years.
func (d *Diary) HasAcademicYear(year string) bool {
	norm := strings.ReplaceAll(strings.TrimSpace(year), "-", "/")
	if norm == "" {
		return false
	}
	for _, yc := range d.Years {
		if yc.Year == norm {
			return true
		}
	}
	return false
}

// SetViewYear switches the local viewed academic year without mutating Settings.OperationalYear on disk.
func (d *Diary) SetViewYear(year string) bool {
	norm := strings.ReplaceAll(strings.TrimSpace(year), "-", "/")
	if !d.HasAcademicYear(norm) {
		return false
	}
	d.viewYear = norm
	d.mutationSeq++
	return true
}

// SetOperationalYear promotes year to the shared operational academic year (registering it if needed).
func (d *Diary) SetOperationalYear(year string, now time.Time) bool {
	if strings.TrimSpace(year) == "" {
		return false
	}
	clean := d.EnsureAcademicYear(year, now)
	d.Settings.OperationalYear = clean
	d.viewYear = clean
	d.touch(now)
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

// ActiveYearConfig returns the YearConfig for the currently viewed academic year.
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
			d.touch(now)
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
	d.touch(now)
}

// EnsureAcademicYear guarantees year exists in d.Years (inheriting active year's scale/mode) without switching OperationalYear.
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
	d.touch(now)
	return clean
}

// AddAcademicYear registers a new academic year with optional copying of subjects and bell schedule
// from copyFromYear (defaults to OperationalYear if blank).
func (d *Diary) AddAcademicYear(year, copyFromYear string, copySubjects, copyBells, makeOperational bool, now time.Time) (string, bool) {
	if strings.TrimSpace(year) == "" {
		return "", false
	}
	now = resolveNow(now)
	clean := NormalizeAcademicYear(year, now)
	existed := d.HasAcademicYear(clean)
	clean = d.EnsureAcademicYear(clean, now)

	srcYear := strings.TrimSpace(copyFromYear)
	if srcYear == "" {
		srcYear = d.OperationalYear()
	}
	if !existed && srcYear != clean {
		if copySubjects {
			for _, s := range d.SubjectsForYear(srcYear) {
				d.UpsertSubjectMeta(SubjectMetaInput{
					AcademicYear:    clean,
					Name:            s.Name,
					Teacher:         s.Teacher,
					Color:           s.Color,
					Credits:         s.Credits,
					TargetGrade100:  s.TargetGrade100,
					SyllabusMode:    s.SyllabusMode,
					CategoryWeights: maps.Clone(s.CategoryWeights),
					DropLowest:      s.DropLowest,
					Notes:           s.Notes,
				}, now)
			}
		}
		if copyBells {
			srcBells := d.BellsForYear(srcYear)
			if len(srcBells) == 0 {
				srcBells = DefaultBellSchedule(clean)
			}
			for _, bs := range srcBells {
				d.UpsertBellSlotForYear(clean, bs.LessonNumber, bs.StartTime, bs.EndTime, now)
			}
		} else if len(d.BellsForYear(clean)) == 0 {
			for _, bs := range DefaultBellSchedule(clean) {
				d.UpsertBellSlotForYear(clean, bs.LessonNumber, bs.StartTime, bs.EndTime, now)
			}
		}
	}

	d.viewYear = clean
	if makeOperational {
		d.Settings.OperationalYear = clean
	}
	d.touch(now)
	return clean, true
}

// RenameAcademicYear renames oldYear to newYear across all year-scoped tables and settings.
func (d *Diary) RenameAcademicYear(oldYear, newYear string, now time.Time) (string, bool) {
	now = resolveNow(now)
	oldYear = strings.TrimSpace(oldYear)
	if oldYear == "" || strings.TrimSpace(newYear) == "" {
		return "", false
	}
	cleanNew := NormalizeAcademicYear(newYear, now)
	if cleanNew == oldYear || d.HasAcademicYear(cleanNew) {
		return "", false
	}
	oldIdx := -1
	for i, yc := range d.Years {
		if yc.Year == oldYear {
			oldIdx = i
			break
		}
	}
	if oldIdx < 0 {
		return "", false
	}

	d.Years[oldIdx].Year = cleanNew
	slices.SortFunc(d.Years, func(a, b YearConfig) int {
		return cmp.Compare(a.Year, b.Year)
	})
	for i := range d.Subjects {
		if d.Subjects[i].AcademicYear == oldYear {
			d.Subjects[i].AcademicYear = cleanNew
		}
	}
	slices.SortFunc(d.Subjects, func(a, b Subject) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	for i := range d.PeriodRanges {
		if d.PeriodRanges[i].AcademicYear == oldYear {
			d.PeriodRanges[i].AcademicYear = cleanNew
		}
	}
	for i := range d.Holidays {
		if d.Holidays[i].AcademicYear == oldYear {
			d.Holidays[i].AcademicYear = cleanNew
		}
	}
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
	for i := range d.Homeworks {
		if d.Homeworks[i].AcademicYear == oldYear {
			d.Homeworks[i].AcademicYear = cleanNew
		}
	}
	for i := range d.Schedule {
		if d.Schedule[i].AcademicYear == oldYear {
			d.Schedule[i].AcademicYear = cleanNew
		}
	}
	for i := range d.ScheduleOverrides {
		if d.ScheduleOverrides[i].AcademicYear == oldYear {
			d.ScheduleOverrides[i].AcademicYear = cleanNew
		}
	}
	for i := range d.BellSchedule {
		if d.BellSchedule[i].AcademicYear == oldYear {
			d.BellSchedule[i].AcademicYear = cleanNew
		}
	}
	for i := range d.Exams {
		if d.Exams[i].AcademicYear == oldYear {
			d.Exams[i].AcademicYear = cleanNew
		}
	}
	for i := range d.ExamPrepTracks {
		if d.ExamPrepTracks[i].AcademicYear == oldYear {
			d.ExamPrepTracks[i].AcademicYear = cleanNew
		}
	}
	for i := range d.ReviewCards {
		if d.ReviewCards[i].AcademicYear == oldYear {
			d.ReviewCards[i].AcademicYear = cleanNew
		}
	}
	for i := range d.StudySessions {
		if d.StudySessions[i].AcademicYear == oldYear {
			d.StudySessions[i].AcademicYear = cleanNew
		}
	}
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
	if d.Settings.OperationalYear == oldYear {
		d.Settings.OperationalYear = cleanNew
	}
	if d.viewYear == oldYear {
		d.viewYear = cleanNew
	}
	d.touch(now)
	return cleanNew, true
}

// DeleteAcademicYear removes year and all records belonging to it when at least one other year remains.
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
	d.Subjects = slices.DeleteFunc(d.Subjects, func(s Subject) bool { return s.AcademicYear == year })
	d.PeriodRanges = slices.DeleteFunc(d.PeriodRanges, func(p PeriodRange) bool { return p.AcademicYear == year })
	d.Holidays = slices.DeleteFunc(d.Holidays, func(h Holiday) bool { return h.AcademicYear == year })
	d.Grades = slices.DeleteFunc(d.Grades, func(g Grade) bool { return g.AcademicYear == year })
	d.Remarks = slices.DeleteFunc(d.Remarks, func(r Remark) bool { return r.AcademicYear == year })
	d.Attendance = slices.DeleteFunc(d.Attendance, func(a Attendance) bool { return a.AcademicYear == year })
	d.Homeworks = slices.DeleteFunc(d.Homeworks, func(h Homework) bool { return h.AcademicYear == year })
	d.Schedule = slices.DeleteFunc(d.Schedule, func(l Lesson) bool { return l.AcademicYear == year })
	d.ScheduleOverrides = slices.DeleteFunc(d.ScheduleOverrides, func(o ScheduleOverride) bool { return o.AcademicYear == year })
	d.BellSchedule = slices.DeleteFunc(d.BellSchedule, func(b BellSlot) bool { return b.AcademicYear == year })
	d.Exams = slices.DeleteFunc(d.Exams, func(e Exam) bool { return e.AcademicYear == year })
	d.ExamPrepTracks = slices.DeleteFunc(d.ExamPrepTracks, func(t ExamPrepTrack) bool { return t.AcademicYear == year })
	d.ReviewCards = slices.DeleteFunc(d.ReviewCards, func(c ReviewCard) bool { return c.AcademicYear == year })
	d.StudySessions = slices.DeleteFunc(d.StudySessions, func(s StudySession) bool { return s.AcademicYear == year })
	d.PeriodSnapshots = slices.DeleteFunc(d.PeriodSnapshots, func(s PeriodSnapshot) bool { return s.AcademicYear == year })

	fallback := d.Years[len(d.Years)-1].Year
	if d.Settings.OperationalYear == year {
		d.Settings.OperationalYear = fallback
	}
	if d.viewYear == year {
		d.viewYear = fallback
	}
	d.touch(now)
	return true
}

// ── Canonical Subject Directory CRUD ─────────────────────────────────────────

// SubjectsForYear returns all registered subjects in year, sorted by Name.
func (d *Diary) SubjectsForYear(year string) []Subject {
	out := make([]Subject, 0)
	for _, s := range d.Subjects {
		if s.AcademicYear == year {
			out = append(out, s)
		}
	}
	return out
}

// SubjectsForActiveYear returns all registered subjects in the currently viewed academic year.
func (d *Diary) SubjectsForActiveYear() []Subject {
	return d.SubjectsForYear(d.ActiveYear())
}

// UniqueSubjects returns sorted distinct subject names in the currently viewed academic year.
func (d *Diary) UniqueSubjects() []string {
	subjs := d.SubjectsForActiveYear()
	res := make([]string, len(subjs))
	for i, s := range subjs {
		res[i] = s.Name
	}
	return res
}

// GetSubject retrieves a subject by name (case-insensitive) in the active academic year.
func (d *Diary) GetSubject(name string) (Subject, bool) {
	return d.GetSubjectForYear(d.ActiveYear(), name)
}

// GetSubjectForYear retrieves a subject by name (case-insensitive) in year.
func (d *Diary) GetSubjectForYear(year, name string) (Subject, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Subject{}, false
	}
	for _, s := range d.Subjects {
		if s.AcademicYear == year && strings.EqualFold(s.Name, name) {
			return s, true
		}
	}
	return Subject{}, false
}

// GetSubjectByID retrieves a subject by its unique numeric ID.
func (d *Diary) GetSubjectByID(id int) (Subject, bool) {
	for _, s := range d.Subjects {
		if s.ID == id {
			return s, true
		}
	}
	return Subject{}, false
}

// EnsureSubject guarantees a subject exists in year (matching case-insensitively to prevent duplicates)
// and returns the canonical Subject record with its stable ID and casing.
func (d *Diary) EnsureSubject(year, name string, now time.Time) Subject {
	now = resolveNow(now)
	year = d.EnsureAcademicYear(year, now)
	name = strings.TrimSpace(name)
	if name == "" {
		return Subject{}
	}
	for _, s := range d.Subjects {
		if s.AcademicYear == year && strings.EqualFold(s.Name, name) {
			return s
		}
	}
	created := Subject{
		ID:           d.nextSubjectID(),
		AcademicYear: year,
		Name:         name,
		SyllabusMode: SyllabusModePoints,
		UpdatedAt:    now,
	}
	d.Subjects = append(d.Subjects, created)
	slices.SortFunc(d.Subjects, func(a, b Subject) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	d.touch(now)
	return created
}

// UpsertSubjectMeta updates teacher, credits, target goal, syllabus rubric, drop-lowest, and notes
// on a subject in in.AcademicYear (or active year), creating the subject if needed.
func (d *Diary) UpsertSubjectMeta(in SubjectMetaInput, now time.Time) (Subject, bool) {
	now = resolveNow(now)
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Subject{}, false
	}
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	yc := d.YearConfigFor(year)
	spec := yc.ScaleSpec()

	subj := d.EnsureSubject(year, name, now)
	target := in.TargetGrade100
	if target < spec.MinGoal100 || target > spec.Max100 {
		target = 0
	}
	for i := range d.Subjects {
		if d.Subjects[i].ID == subj.ID {
			d.Subjects[i].Teacher = strings.TrimSpace(in.Teacher)
			d.Subjects[i].Color = strings.TrimSpace(in.Color)
			d.Subjects[i].Credits = NormalizeCredits(in.Credits)
			d.Subjects[i].TargetGrade100 = target
			d.Subjects[i].SyllabusMode = NormalizeSyllabusMode(in.SyllabusMode)
			d.Subjects[i].CategoryWeights = cleanCategoryWeightsMap(in.CategoryWeights)
			d.Subjects[i].DropLowest = max(0, min(10, in.DropLowest))
			d.Subjects[i].Notes = strings.TrimSpace(in.Notes)
			d.Subjects[i].UpdatedAt = now
			d.touch(now)
			return d.Subjects[i], true
		}
	}
	return Subject{}, false
}

// RenameSubject renames (or merges) a subject inside the currently viewed academic year
// across all year-scoped collections and snapshots.
func (d *Diary) RenameSubject(oldName, newName string, now time.Time) int {
	now = resolveNow(now)
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if oldName == "" || newName == "" || oldName == newName {
		return 0
	}

	year := d.ActiveYear()
	ycYear := d.YearConfigFor(year)

	oldIdx, newIdx := -1, -1
	for i := range d.Subjects {
		if d.Subjects[i].AcademicYear != year {
			continue
		}
		if strings.EqualFold(d.Subjects[i].Name, oldName) {
			oldIdx = i
		} else if strings.EqualFold(d.Subjects[i].Name, newName) {
			newIdx = i
		}
	}
	if oldIdx < 0 {
		return 0
	}

	oldSubj := d.Subjects[oldIdx]
	targetID := oldSubj.ID
	targetName := newName
	updated := 1

	if newIdx >= 0 {
		// Merge metadata into existing target subject and remove old duplicate entry.
		dst := &d.Subjects[newIdx]
		targetID = dst.ID
		targetName = dst.Name
		if dst.Teacher == "" {
			dst.Teacher = oldSubj.Teacher
		}
		if dst.TargetGrade100 == 0 {
			dst.TargetGrade100 = oldSubj.TargetGrade100
		}
		if dst.Credits == 0 {
			dst.Credits = oldSubj.Credits
		}
		if dst.DropLowest == 0 {
			dst.DropLowest = oldSubj.DropLowest
		}
		if len(dst.CategoryWeights) == 0 && len(oldSubj.CategoryWeights) > 0 {
			dst.CategoryWeights = maps.Clone(oldSubj.CategoryWeights)
			dst.SyllabusMode = oldSubj.SyllabusMode
		}
		if oldSubj.Notes != "" {
			if dst.Notes == "" {
				dst.Notes = oldSubj.Notes
			} else if !strings.Contains(dst.Notes, oldSubj.Notes) {
				dst.Notes += "; " + oldSubj.Notes
			}
		}
		dst.UpdatedAt = now
		d.Subjects = slices.Delete(d.Subjects, oldIdx, oldIdx+1)
	} else {
		d.Subjects[oldIdx].Name = newName
		d.Subjects[oldIdx].UpdatedAt = now
	}
	slices.SortFunc(d.Subjects, func(a, b Subject) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})

	matchesOld := func(itemYear string, subjID int, subjName string) bool {
		return itemYear == year && (subjID == oldSubj.ID || strings.EqualFold(subjName, oldSubj.Name))
	}

	for i := range d.Grades {
		if matchesOld(d.Grades[i].AcademicYear, d.Grades[i].SubjectID, d.Grades[i].Subject) {
			d.Grades[i].SubjectID = targetID
			d.Grades[i].Subject = targetName
			updated++
		}
	}
	for i := range d.Remarks {
		if matchesOld(d.Remarks[i].AcademicYear, d.Remarks[i].SubjectID, d.Remarks[i].Subject) {
			d.Remarks[i].SubjectID = targetID
			d.Remarks[i].Subject = targetName
			updated++
		}
	}
	for i := range d.Attendance {
		if matchesOld(d.Attendance[i].AcademicYear, d.Attendance[i].SubjectID, d.Attendance[i].Subject) {
			d.Attendance[i].SubjectID = targetID
			d.Attendance[i].Subject = targetName
			updated++
		}
	}
	for i := range d.Homeworks {
		if matchesOld(d.Homeworks[i].AcademicYear, d.Homeworks[i].SubjectID, d.Homeworks[i].Subject) {
			d.Homeworks[i].SubjectID = targetID
			d.Homeworks[i].Subject = targetName
			updated++
		}
	}
	for i := range d.Exams {
		if matchesOld(d.Exams[i].AcademicYear, d.Exams[i].SubjectID, d.Exams[i].Subject) {
			d.Exams[i].SubjectID = targetID
			d.Exams[i].Subject = targetName
			updated++
		}
	}
	for i := range d.Schedule {
		if matchesOld(d.Schedule[i].AcademicYear, d.Schedule[i].SubjectID, d.Schedule[i].Subject) {
			d.Schedule[i].SubjectID = targetID
			d.Schedule[i].Subject = targetName
			updated++
		}
	}
	for i := range d.ScheduleOverrides {
		if matchesOld(d.ScheduleOverrides[i].AcademicYear, d.ScheduleOverrides[i].SubjectID, d.ScheduleOverrides[i].Subject) {
			d.ScheduleOverrides[i].SubjectID = targetID
			d.ScheduleOverrides[i].Subject = targetName
			updated++
		}
	}
	for i := range d.ExamPrepTracks {
		if matchesOld(d.ExamPrepTracks[i].AcademicYear, d.ExamPrepTracks[i].SubjectID, d.ExamPrepTracks[i].Subject) {
			d.ExamPrepTracks[i].SubjectID = targetID
			d.ExamPrepTracks[i].Subject = targetName
			updated++
		}
	}
	for i := range d.ReviewCards {
		if matchesOld(d.ReviewCards[i].AcademicYear, d.ReviewCards[i].SubjectID, d.ReviewCards[i].Subject) {
			d.ReviewCards[i].SubjectID = targetID
			d.ReviewCards[i].Subject = targetName
			updated++
		}
	}
	for i := range d.StudySessions {
		if matchesOld(d.StudySessions[i].AcademicYear, d.StudySessions[i].SubjectID, d.StudySessions[i].Subject) {
			d.StudySessions[i].SubjectID = targetID
			d.StudySessions[i].Subject = targetName
			updated++
		}
	}
	if d.ActiveTimer != nil && d.IsOperationalYear() && (d.ActiveTimer.SubjectID == oldSubj.ID || strings.EqualFold(d.ActiveTimer.Subject, oldSubj.Name)) {
		d.ActiveTimer.SubjectID = targetID
		d.ActiveTimer.Subject = targetName
		updated++
	}

	for i := range d.PeriodSnapshots {
		if d.PeriodSnapshots[i].AcademicYear != year {
			continue
		}
		subs := d.PeriodSnapshots[i].Subjects
		oIdx, nIdx := -1, -1
		for j := range subs {
			if strings.EqualFold(subs[j].Subject, oldSubj.Name) {
				oIdx = j
			} else if strings.EqualFold(subs[j].Subject, targetName) {
				nIdx = j
			}
		}
		if oIdx < 0 {
			continue
		}
		if nIdx >= 0 {
			snapYC := d.PeriodSnapshots[i].YearConfig(ycYear)
			merged := subs[nIdx]
			merged.Count += subs[oIdx].Count
			merged.WeightedSum += subs[oIdx].WeightedSum
			merged.TotalWeight += subs[oIdx].TotalWeight
			if merged.TotalWeight > 0 {
				merged.Average = float64(merged.WeightedSum) / (float64(merged.TotalWeight) * 100.0)
				merged.PeriodGrade100 = PeriodGrade(merged.WeightedSum, merged.TotalWeight, snapYC)
			}
			subs[nIdx] = merged
			subs = slices.Delete(subs, oIdx, oIdx+1)
		} else {
			subs[oIdx].Subject = targetName
		}
		slices.SortFunc(subs, func(a, b PeriodSnapshotSubject) int {
			return cmp.Compare(a.Subject, b.Subject)
		})
		d.PeriodSnapshots[i].Subjects = subs
		updated++
	}

	d.touch(now)
	return updated
}
