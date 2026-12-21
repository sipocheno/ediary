package quickcmd

import (
	"testing"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

func TestParseAllSevenCommandsENAndRU(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)
	subjects := []string{"Mathematics", "Computer Science", "Физика", "Русский язык"}

	tests := []struct {
		name      string
		raw       string
		lang      string
		scale     string
		wantOK    bool
		wantHint  bool
		checkFunc func(t *testing.T, cmd Command)
	}{
		{
			name:   "add grade with weight category draft and comment",
			raw:    `add "computer science" 5 x2 @test draft Unit 12:30 test`,
			lang:   i18n.LangEN,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindGrade || c.Subject != "Computer Science" || c.Value != 5 || c.Weight != 2.0 ||
					c.Category != domain.GradeCatTest || !c.Draft || c.Text != "Unit 12:30 test" {
					t.Fatalf("unexpected grade cmd: %+v", c)
				}
			},
		},
		{
			name:   "add grade RU with Cyrillic x weight",
			raw:    `оценка физика 5 х1,5 Контрольная`,
			lang:   i18n.LangRU,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindGrade || c.Subject != "Физика" || c.Value != 5 || c.Weight != 1.5 || c.Text != "Контрольная" {
					t.Fatalf("unexpected RU Cyrillic weight cmd: %+v", c)
				}
			},
		},
		{
			name:   "add grade RU auto-weight from category on 100-point scale",
			raw:    `/оценка@ediary_bot физика 92% @кр черновик Итоговая работа`,
			lang:   i18n.LangRU,
			scale:  domain.Scale100,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindGrade || c.Subject != "Физика" || c.Value != 92 || c.Weight != 2.0 ||
					c.Category != domain.GradeCatTest || !c.Draft || c.Text != "Итоговая работа" {
					t.Fatalf("unexpected RU grade cmd: %+v", c)
				}
			},
		},
		{
			name:   "add grade GPA4 letter",
			raw:    `add mathematics A @exam Final`,
			lang:   i18n.LangEN,
			scale:  domain.ScaleGPA4,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindGrade || c.Subject != "Mathematics" || c.Value != 4 || c.Weight != 3.0 || c.Category != domain.GradeCatExam {
					t.Fatalf("unexpected GPA4 cmd: %+v", c)
				}
			},
		},
		{
			name:   "add grade 10-point and 12-point scales",
			raw:    `add mathematics 11 ×1,5 Lab`,
			lang:   i18n.LangEN,
			scale:  domain.Scale12,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindGrade || c.Value != 11 || c.Weight != 1.5 || c.Text != "Lab" {
					t.Fatalf("unexpected Scale12 cmd: %+v", c)
				}
			},
		},
		{
			name:   "add remark via add !",
			raw:    `add физика ! Забыл тетрадь`,
			lang:   i18n.LangRU,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindRemark || c.Subject != "Физика" || c.Text != "Забыл тетрадь" {
					t.Fatalf("unexpected remark via add !: %+v", c)
				}
			},
		},
		{
			name:   "hw with relative date priority and recurrence EN",
			raw:    `/hw Mathematics +3d ! @weekly Solve #12-18`,
			lang:   i18n.LangEN,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindHW || c.DueDate != "2026-12-23" || !c.Priority ||
					c.Recurrence != domain.RecurrenceWeekly || c.Text != "Solve #12-18" {
					t.Fatalf("unexpected HW EN cmd: %+v", c)
				}
			},
		},
		{
			name:   "hw RU tomorrow and weekdays recurrence",
			raw:    `дз "русский язык" завтра @будни Упражнение 45`,
			lang:   i18n.LangRU,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindHW || c.Subject != "Русский язык" || c.DueDate != "2026-12-21" ||
					c.Recurrence != domain.RecurrenceWeekdays || c.Text != "Упражнение 45" {
					t.Fatalf("unexpected HW RU cmd: %+v", c)
				}
			},
		},
		{
			name:   "exam EN with room and kind",
			raw:    `exam Mathematics +5d @Exam room:304 Trigonometry final`,
			lang:   i18n.LangEN,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindExam || c.DueDate != "2026-12-25" || c.ExamKind != "Exam" ||
					c.Room != "304" || c.Text != "Trigonometry final" {
					t.Fatalf("unexpected exam EN cmd: %+v", c)
				}
			},
		},
		{
			name:   "exam RU with каб:",
			raw:    `экз Физика сегодня @Зачет каб:212 Механика`,
			lang:   i18n.LangRU,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindExam || c.DueDate != "2026-12-20" || c.ExamKind != "Зачет" ||
					c.Room != "212" || c.Text != "Механика" {
					t.Fatalf("unexpected exam RU cmd: %+v", c)
				}
			},
		},
		{
			name:   "lesson EN with parity and room",
			raw:    `lesson wed 8:30 "Computer Science" odd 401`,
			lang:   i18n.LangEN,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindLesson || c.Day != 2 || c.StartTime != "08:30" ||
					c.Subject != "Computer Science" || c.WeekParity != domain.WeekOdd || c.Room != "401" {
					t.Fatalf("unexpected lesson EN cmd: %+v", c)
				}
			},
		},
		{
			name:   "lesson RU with знам parity",
			raw:    `урок пт 10:25 Физика знам 212`,
			lang:   i18n.LangRU,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindLesson || c.Day != 4 || c.StartTime != "10:25" ||
					c.WeekParity != domain.WeekEven || c.Room != "212" {
					t.Fatalf("unexpected lesson RU cmd: %+v", c)
				}
			},
		},
		{
			name:   "rem standalone command",
			raw:    `rem Physics Talked during lab`,
			lang:   i18n.LangEN,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindRemark || c.Subject != "Physics" || c.Text != "Talked during lab" {
					t.Fatalf("unexpected rem cmd: %+v", c)
				}
			},
		},
		{
			name:   "att RU with lesson count and reason",
			raw:    `пропуск Физика б 2 Справка ОРВИ`,
			lang:   i18n.LangRU,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindAttendance || c.Subject != "Физика" || c.AttKind != domain.AttendSick ||
					c.Lessons != 2 || c.Text != "Справка ОРВИ" {
					t.Fatalf("unexpected att RU cmd: %+v", c)
				}
			},
		},
		{
			name:   "study EN general study normalized to empty subject",
			raw:    `study "General Study" 45 Reading notes`,
			lang:   i18n.LangEN,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindStudy || c.Subject != "" || c.Minutes != 45 || c.Text != "Reading notes" {
					t.Fatalf("unexpected study cmd: %+v", c)
				}
			},
		},
		{
			name:     "invalid grade out of 5-point scale returns hint",
			raw:      `add Mathematics 9`,
			lang:     i18n.LangEN,
			scale:    domain.Scale5,
			wantOK:   false,
			wantHint: true,
		},
		{
			name:     "invalid study minutes returns hint",
			raw:      `study Mathematics 999`,
			lang:     i18n.LangEN,
			scale:    domain.Scale5,
			wantOK:   false,
			wantHint: true,
		},
		{
			name:     "invalid attendance kind returns hint",
			raw:      `att Physics unknown`,
			lang:     i18n.LangEN,
			scale:    domain.Scale5,
			wantOK:   false,
			wantHint: true,
		},
		{
			name:     "invalid lesson time returns hint",
			raw:      `lesson mon 99:99 Math`,
			lang:     i18n.LangEN,
			scale:    domain.Scale5,
			wantOK:   false,
			wantHint: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cmd, hint, ok := Parse(tc.raw, Options{
				GradingScale: tc.scale,
				Subjects:     subjects,
				Now:          now,
				Catalog:      i18n.Get(tc.lang),
			})
			if ok != tc.wantOK {
				t.Fatalf("Parse(%q): got ok=%v hint=%q, want ok=%v", tc.raw, ok, hint, tc.wantOK)
			}
			if tc.wantHint && hint == "" {
				t.Fatalf("Parse(%q): expected non-empty hint on error", tc.raw)
			}
			if tc.checkFunc != nil {
				tc.checkFunc(t, cmd)
			}
		})
	}
}

func TestParseBareVerbMode(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)
	_, hintPalette, ok := Parse("add", Options{Now: now, Catalog: i18n.Get(i18n.LangEN), AllowBareVerb: false})
	if ok || hintPalette != "" {
		t.Fatalf("expected palette bare verb to yield no hint, got ok=%v hint=%q", ok, hintPalette)
	}
	_, hintBot, ok := Parse("/add", Options{Now: now, Catalog: i18n.Get(i18n.LangEN), AllowBareVerb: true})
	if ok || hintBot == "" {
		t.Fatalf("expected bot bare verb to yield syntax hint, got ok=%v hint=%q", ok, hintBot)
	}
}

func TestParseCLIColonFormatsAndApply(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)
	tr := i18n.Get(i18n.LangEN)
	opts5 := Options{GradingScale: domain.Scale5, Now: now, Catalog: tr}

	// Ratio 2:1 in comment must not be misread as draft flag.
	cmdRatio, err := ParseCLIGrade("Physics:4:1:Ratio 2:1", opts5)
	if err != nil || cmdRatio.Draft || cmdRatio.Text != "Ratio 2:1" {
		t.Fatalf("unexpected ratio parse: cmd=%+v err=%v", cmdRatio, err)
	}

	// Category auto-weight + time colon + draft suffix.
	cmdDraft, err := ParseCLIGrade("Math:5::@test Unit 12:30:draft", opts5)
	if err != nil || cmdDraft.Value != 5 || cmdDraft.Weight != 2.0 || cmdDraft.Category != domain.GradeCatTest || !cmdDraft.Draft || cmdDraft.Text != "Unit 12:30" {
		t.Fatalf("unexpected draft grade parse: cmd=%+v err=%v", cmdDraft, err)
	}

	// Remark preserves colons.
	cmdRem, err := ParseCLIGrade("Physics:!:Late at 08:45: bring note", opts5)
	if err != nil || cmdRem.Kind != KindRemark || cmdRem.Text != "Late at 08:45: bring note" {
		t.Fatalf("unexpected remark parse: cmd=%+v err=%v", cmdRem, err)
	}

	// Scale 100 and Scale 10.
	cmd100, err := ParseCLIGrade("CS:95%::@exam Final", Options{GradingScale: domain.Scale100, Now: now, Catalog: tr})
	if err != nil || cmd100.Value != 95 || cmd100.Weight != 3.0 {
		t.Fatalf("unexpected scale100 parse: cmd=%+v err=%v", cmd100, err)
	}
	cmd10, err := ParseCLIGrade("CS:9:1.5:Lab", Options{GradingScale: domain.Scale10, Now: now, Catalog: tr})
	if err != nil || cmd10.Value != 9 || cmd10.Weight != 1.5 {
		t.Fatalf("unexpected scale10 parse: cmd=%+v err=%v", cmd10, err)
	}

	// HW, Exam, Study, Attendance colon formats.
	cmdHW, err := ParseCLIHW("Math:+2d:! @weekly Solve: ch. 4", opts5)
	if err != nil || cmdHW.DueDate != "2026-12-22" || !cmdHW.Priority || cmdHW.Recurrence != domain.RecurrenceWeekly || cmdHW.Text != "Solve: ch. 4" {
		t.Fatalf("unexpected CLI HW parse: cmd=%+v err=%v", cmdHW, err)
	}
	cmdExam, err := ParseCLIExam("Physics:2026-12-25:Exam:room:212 Mechanics: final", opts5)
	if err != nil || cmdExam.Room != "212" || cmdExam.Text != "Mechanics: final" {
		t.Fatalf("unexpected CLI Exam parse: cmd=%+v err=%v", cmdExam, err)
	}
	cmdStudy, err := ParseCLIStudy("Math:45:Part 1: integrals", opts5)
	if err != nil || cmdStudy.Minutes != 45 || cmdStudy.Text != "Part 1: integrals" {
		t.Fatalf("unexpected CLI Study parse: cmd=%+v err=%v", cmdStudy, err)
	}
	cmdAtt, err := ParseCLIAttendance("Physics:sick:2:Flu note 10:00", opts5)
	if err != nil || cmdAtt.AttKind != domain.AttendSick || cmdAtt.Lessons != 2 || cmdAtt.Text != "Flu note 10:00" {
		t.Fatalf("unexpected CLI Attendance parse: cmd=%+v err=%v", cmdAtt, err)
	}

	// Execute all commands via Apply against a fresh diary.
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	applyOpts := ApplyOptions{Now: now, Catalog: tr}
	for _, c := range []Command{cmdDraft, cmdRem, cmdHW, cmdExam, cmdStudy, cmdAtt} {
		res := Apply(d, c, applyOpts)
		if res.ID <= 0 || res.StatusMessage == "" {
			t.Fatalf("Apply failed for %+v: res=%+v", c, res)
		}
	}
	cmdLesson, _, ok := Parse("lesson mon 08:30 Math 304", opts5)
	if !ok {
		t.Fatalf("expected valid lesson cmd")
	}
	resLesson := Apply(d, cmdLesson, applyOpts)
	if resLesson.ID <= 0 || len(d.Schedule) != 1 {
		t.Fatalf("Apply lesson failed: %+v", resLesson)
	}
	if len(d.Grades) != 1 || len(d.Remarks) != 1 || len(d.Homeworks) != 1 || len(d.Exams) != 1 || len(d.StudySessions) != 1 || len(d.Attendance) != 1 {
		t.Fatalf("expected 1 record in each diary collection after Apply")
	}
}
