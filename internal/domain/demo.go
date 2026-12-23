package domain

import "time"

// NewDemoDiary creates a starter dataset localized to lang ("en" default or "ru").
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
				{ID: 2, AcademicYear: year, Subject: "Информатика", Task: "Проверить релиз ediary v5.5.0", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false, EstMinutes: 30, Tags: []string{"project"}, Created: now},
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
				{ID: 2, AcademicYear: year, Subject: "Computer Science", Task: "Ship ediary v5.5.0 release", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false, EstMinutes: 30, Tags: []string{"project"}, Created: now},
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
