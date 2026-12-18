package domain

import (
	"math"
	"sort"
	"strings"
	"time"
)

const WeekdayCount = 6 // Monday (0) through Saturday (5)

// GradeSortMode determines the ordering of grades in the grades table.
type GradeSortMode int

const (
	SortByDateDesc GradeSortMode = iota
	SortBySubjectAsc
	SortByValueDesc
	SortByWeightDesc
)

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

// Grade represents a single weighted academic mark.
type Grade struct {
	ID      int       `json:"id"`
	Subject string    `json:"subject"`
	Value   int       `json:"value"`   // 1..5
	Weight  int       `json:"weight"`  // 1..3
	Quarter int       `json:"quarter"` // 1..4
	Comment string    `json:"comment,omitempty"`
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

// SubjectNote stores teacher info and freeform notes attached to a subject.
type SubjectNote struct {
	Subject   string    `json:"subject"`
	Teacher   string    `json:"teacher,omitempty"`
	Notes     string    `json:"notes,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Diary is the root aggregate holding all user records and settings.
type Diary struct {
	Owner        string        `json:"owner"`
	Settings     Settings      `json:"settings"`
	UpdatedAt    time.Time     `json:"updated_at"`
	NextGradeID  int           `json:"next_grade_id"`
	NextHWID     int           `json:"next_hw_id"`
	NextLessonID int           `json:"next_lesson_id"`
	NextExamID   int           `json:"next_exam_id"`
	Grades       []Grade       `json:"grades"`
	Homeworks    []Homework    `json:"homeworks"`
	Schedule     []Lesson      `json:"schedule"`
	Exams        []Exam        `json:"exams"`
	Notes        []SubjectNote `json:"subject_notes,omitempty"`
}

// NewDemoDiary creates a starter dataset localized to lang ("en" default or "ru").
func NewDemoDiary(lang string) *Diary {
	now := time.Now()
	q := DefaultQuarter(now)
	cfg := DefaultSettings()
	cfg.Language = lang
	cfg.Normalize()

	if cfg.Language == "ru" {
		return &Diary{
			Owner:        "Ученик",
			Settings:     cfg,
			UpdatedAt:    now,
			NextGradeID:  11,
			NextHWID:     4,
			NextLessonID: 13,
			NextExamID:   4,
			Grades: []Grade{
				{ID: 1, Subject: "Математика", Value: 4, Weight: 1, Quarter: q, Comment: "Домашняя работа", Date: now.AddDate(0, 0, -24)},
				{ID: 2, Subject: "Математика", Value: 4, Weight: 1, Quarter: q, Comment: "Самостоятельная", Date: now.AddDate(0, 0, -17)},
				{ID: 3, Subject: "Математика", Value: 5, Weight: 2, Quarter: q, Comment: "Контрольная работа", Date: now.AddDate(0, 0, -9)},
				{ID: 4, Subject: "Математика", Value: 5, Weight: 1, Quarter: q, Comment: "Ответ у доски", Date: now.AddDate(0, 0, -1)},
				{ID: 5, Subject: "Информатика", Value: 4, Weight: 1, Quarter: q, Comment: "Алгоритмы", Date: now.AddDate(0, 0, -19)},
				{ID: 6, Subject: "Информатика", Value: 5, Weight: 2, Quarter: q, Comment: "Практика по Go", Date: now.AddDate(0, 0, -4)},
				{ID: 7, Subject: "Физика", Value: 3, Weight: 1, Quarter: q, Comment: "Опрос", Date: now.AddDate(0, 0, -15)},
				{ID: 8, Subject: "Физика", Value: 4, Weight: 1, Quarter: q, Comment: "Лабораторная", Date: now.AddDate(0, 0, -7)},
				{ID: 9, Subject: "Физика", Value: 5, Weight: 1, Quarter: q, Comment: "Задачи", Date: now.AddDate(0, 0, -1)},
				{ID: 10, Subject: "Русский язык", Value: 3, Weight: 2, Quarter: q, Comment: "Диктант", Date: now.AddDate(0, 0, -10)},
			},
			Homeworks: []Homework{
				{ID: 1, Subject: "Математика", Task: "Решить задачи №12–18", DueDate: now.Format("2006-01-02"), Priority: true, Done: false, Created: now},
				{ID: 2, Subject: "Информатика", Task: "Проверить релиз ediary v2.1", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false, Created: now},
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
				{Subject: "Математика", Teacher: "Иванова Е.В.", Notes: "Контрольные имеют вес ×2, порог пятерки 4.50", UpdatedAt: now},
			},
		}
	}

	return &Diary{
		Owner:        "Student",
		Settings:     cfg,
		UpdatedAt:    now,
		NextGradeID:  11,
		NextHWID:     4,
		NextLessonID: 13,
		NextExamID:   4,
		Grades: []Grade{
			{ID: 1, Subject: "Mathematics", Value: 4, Weight: 1, Quarter: q, Comment: "Homework check", Date: now.AddDate(0, 0, -24)},
			{ID: 2, Subject: "Mathematics", Value: 4, Weight: 1, Quarter: q, Comment: "Quiz", Date: now.AddDate(0, 0, -17)},
			{ID: 3, Subject: "Mathematics", Value: 5, Weight: 2, Quarter: q, Comment: "Unit test", Date: now.AddDate(0, 0, -9)},
			{ID: 4, Subject: "Mathematics", Value: 5, Weight: 1, Quarter: q, Comment: "Board work", Date: now.AddDate(0, 0, -1)},
			{ID: 5, Subject: "Computer Science", Value: 4, Weight: 1, Quarter: q, Comment: "Algorithms lab", Date: now.AddDate(0, 0, -19)},
			{ID: 6, Subject: "Computer Science", Value: 5, Weight: 2, Quarter: q, Comment: "Go TUI project", Date: now.AddDate(0, 0, -4)},
			{ID: 7, Subject: "Physics", Value: 3, Weight: 1, Quarter: q, Comment: "Oral quiz", Date: now.AddDate(0, 0, -15)},
			{ID: 8, Subject: "Physics", Value: 4, Weight: 1, Quarter: q, Comment: "Lab report", Date: now.AddDate(0, 0, -7)},
			{ID: 9, Subject: "Physics", Value: 5, Weight: 1, Quarter: q, Comment: "Problem set", Date: now.AddDate(0, 0, -1)},
			{ID: 10, Subject: "Literature", Value: 3, Weight: 2, Quarter: q, Comment: "Essay", Date: now.AddDate(0, 0, -10)},
		},
		Homeworks: []Homework{
			{ID: 1, Subject: "Mathematics", Task: "Solve problems #12–18", DueDate: now.Format("2006-01-02"), Priority: true, Done: false, Created: now},
			{ID: 2, Subject: "Computer Science", Task: "Finish ediary v2.1 release", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false, Created: now},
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
			{Subject: "Mathematics", Teacher: "Dr. Smith", Notes: "Unit tests carry ×2 weight; keep weekly practice steady", UpdatedAt: now},
		},
	}
}

// Clone creates a deep copy of the diary for immutable Undo/Redo snapshots.
func (d *Diary) Clone() *Diary {
	if d == nil {
		return nil
	}
	cp := *d
	cp.Grades = append([]Grade(nil), d.Grades...)
	cp.Homeworks = append([]Homework(nil), d.Homeworks...)
	cp.Schedule = append([]Lesson(nil), d.Schedule...)
	cp.Exams = append([]Exam(nil), d.Exams...)
	cp.Notes = append([]SubjectNote(nil), d.Notes...)
	return &cp
}

// Normalize repairs missing defaults, trims subject names, and fixes ID counters after loading data.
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
		if d.Grades[i].Weight < 1 || d.Grades[i].Weight > 3 {
			d.Grades[i].Weight = 1
		}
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

	// Deduplicate and sort subject notes.
	seenNotes := make(map[string]SubjectNote, len(d.Notes))
	for _, n := range d.Notes {
		subj := strings.TrimSpace(n.Subject)
		if subj == "" {
			continue
		}
		n.Subject = subj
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
		sort.Slice(d.Notes, func(i, j int) bool {
			return d.Notes[i].Subject < d.Notes[j].Subject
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
	res := make([]string, 0, len(seen))
	for s := range seen {
		res = append(res, s)
	}
	sort.Strings(res)
	return res
}

// RenameSubject renames a subject across grades, homework, exams, schedule, and subject notes.
// Returns the total number of updated records.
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

	// Merge or move subject note if one exists under oldName.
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
			if d.Notes[oldIdx].Notes != "" {
				if d.Notes[newIdx].Notes == "" {
					d.Notes[newIdx].Notes = d.Notes[oldIdx].Notes
				} else if !strings.Contains(d.Notes[newIdx].Notes, d.Notes[oldIdx].Notes) {
					d.Notes[newIdx].Notes += "; " + d.Notes[oldIdx].Notes
				}
			}
			d.Notes[newIdx].UpdatedAt = time.Now()
			d.Notes = append(d.Notes[:oldIdx], d.Notes[oldIdx+1:]...)
		} else {
			d.Notes[oldIdx].Subject = newName
			d.Notes[oldIdx].UpdatedAt = time.Now()
			sort.Slice(d.Notes, func(i, j int) bool {
				return d.Notes[i].Subject < d.Notes[j].Subject
			})
		}
		updated++
	}

	if updated > 0 {
		d.UpdatedAt = time.Now()
	}
	return updated
}

// GetSubjectNote retrieves the note attached to a subject, if any.
func (d *Diary) GetSubjectNote(subject string) (SubjectNote, bool) {
	subject = strings.TrimSpace(subject)
	for _, n := range d.Notes {
		if n.Subject == subject {
			return n, true
		}
	}
	return SubjectNote{}, false
}

// UpsertSubjectNote creates or updates a subject note, or deletes it if both fields are empty.
func (d *Diary) UpsertSubjectNote(subject, teacher, notes string) (deleted bool) {
	subject = strings.TrimSpace(subject)
	teacher = strings.TrimSpace(teacher)
	notes = strings.TrimSpace(notes)
	if subject == "" {
		return false
	}
	if teacher == "" && notes == "" {
		return d.DeleteSubjectNote(subject)
	}

	now := time.Now()
	for i := range d.Notes {
		if d.Notes[i].Subject == subject {
			d.Notes[i].Teacher = teacher
			d.Notes[i].Notes = notes
			d.Notes[i].UpdatedAt = now
			d.UpdatedAt = now
			return false
		}
	}
	d.Notes = append(d.Notes, SubjectNote{
		Subject:   subject,
		Teacher:   teacher,
		Notes:     notes,
		UpdatedAt: now,
	})
	sort.Slice(d.Notes, func(i, j int) bool {
		return d.Notes[i].Subject < d.Notes[j].Subject
	})
	d.UpdatedAt = now
	return false
}

// DeleteSubjectNote removes the note attached to a subject.
func (d *Diary) DeleteSubjectNote(subject string) bool {
	subject = strings.TrimSpace(subject)
	for i := range d.Notes {
		if d.Notes[i].Subject == subject {
			d.Notes = append(d.Notes[:i], d.Notes[i+1:]...)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) AddGrade(subject string, value, weight, quarter int, comment string, date time.Time) int {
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
		Weight:  weight,
		Quarter: quarter,
		Comment: comment,
		Date:    date,
	})
	d.NextGradeID++
	d.UpdatedAt = time.Now()
	return id
}

func (d *Diary) UpdateGradeByID(id int, subject string, value, weight, quarter int, comment string, date time.Time) bool {
	for i := range d.Grades {
		if d.Grades[i].ID == id {
			d.Grades[i].Subject = strings.TrimSpace(subject)
			d.Grades[i].Value = value
			d.Grades[i].Weight = weight
			d.Grades[i].Quarter = quarter
			d.Grades[i].Comment = comment
			if !date.IsZero() {
				d.Grades[i].Date = date
			}
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) DeleteGradeByID(id int) bool {
	for i := range d.Grades {
		if d.Grades[i].ID == id {
			d.Grades = append(d.Grades[:i], d.Grades[i+1:]...)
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
			d.Homeworks = append(d.Homeworks[:i], d.Homeworks[i+1:]...)
			d.UpdatedAt = time.Now()
			return true
		}
	}
	return false
}

func (d *Diary) ClearDoneHomeworks() int {
	kept := make([]Homework, 0, len(d.Homeworks))
	removed := 0
	for _, h := range d.Homeworks {
		if h.Done {
			removed++
			continue
		}
		kept = append(kept, h)
	}
	if removed > 0 {
		d.Homeworks = kept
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
			d.Exams = append(d.Exams[:i], d.Exams[i+1:]...)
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

	sort.SliceStable(res, func(i, j int) bool {
		di, oki := DaysUntilDue(res[i].Date, now)
		dj, okj := DaysUntilDue(res[j].Date, now)
		pastI := oki && di < 0
		pastJ := okj && dj < 0
		if pastI != pastJ {
			return !pastI
		}
		if res[i].Date != res[j].Date {
			if pastI {
				return res[i].Date > res[j].Date
			}
			return res[i].Date < res[j].Date
		}
		return res[i].ID < res[j].ID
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
			d.Schedule = append(d.Schedule[:i], d.Schedule[i+1:]...)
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
	sort.Slice(res, func(i, j int) bool {
		if res[i].StartTime == res[j].StartTime {
			return res[i].ID < res[j].ID
		}
		return res[i].StartTime < res[j].StartTime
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

	sort.SliceStable(res, func(i, j int) bool {
		switch sortMode {
		case SortBySubjectAsc:
			if res[i].Subject != res[j].Subject {
				return res[i].Subject < res[j].Subject
			}
			return res[i].Date.After(res[j].Date)
		case SortByValueDesc:
			if res[i].Value != res[j].Value {
				return res[i].Value > res[j].Value
			}
			return res[i].Weight > res[j].Weight
		case SortByWeightDesc:
			if res[i].Weight != res[j].Weight {
				return res[i].Weight > res[j].Weight
			}
			return res[i].Value > res[j].Value
		default:
			if !res[i].Date.Equal(res[j].Date) {
				return res[i].Date.After(res[j].Date)
			}
			return res[i].ID > res[j].ID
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
	sort.SliceStable(res, func(i, j int) bool {
		if res[i].Done != res[j].Done {
			return !res[i].Done
		}
		if res[i].DueDate != res[j].DueDate {
			return res[i].DueDate < res[j].DueDate
		}
		return res[i].Priority && !res[j].Priority
	})
	return res
}
