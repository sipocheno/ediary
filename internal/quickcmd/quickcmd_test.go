package quickcmd

import (
	"slices"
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
			name:   "add fractional grade with weight category draft and comment",
			raw:    `add "computer science" 4.5 x2 @test draft Unit 12:30 test`,
			lang:   i18n.LangEN,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindGrade || c.Subject != "Computer Science" || c.Value100 != 450 || c.Weight != 2.0 ||
					c.Category != domain.GradeCatTest || !c.Draft || c.Text != "Unit 12:30 test" {
					t.Fatalf("unexpected grade cmd: %+v", c)
				}
			},
		},
		{
			name:   "add grade RU with Cyrillic x weight and plus mark",
			raw:    `оценка физика 4+ х1,5 Контрольная`,
			lang:   i18n.LangRU,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindGrade || c.Subject != "Физика" || c.Value100 != 425 || c.Weight != 1.5 || c.Text != "Контрольная" {
					t.Fatalf("unexpected RU Cyrillic weight cmd: %+v", c)
				}
			},
		},
		{
			name:   "add grade RU auto-weight from category on 100-point fractional scale",
			raw:    `/оценка@ediary_bot физика 92.5% @кр черновик Итоговая работа`,
			lang:   i18n.LangRU,
			scale:  domain.Scale100,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindGrade || c.Subject != "Физика" || c.Value100 != 9250 || c.Weight != 2.0 ||
					c.Category != domain.GradeCatTest || !c.Draft || c.Text != "Итоговая работа" {
					t.Fatalf("unexpected RU grade cmd: %+v", c)
				}
			},
		},
		{
			name:   "add grade GPA4 letter with minus",
			raw:    `add mathematics A- @exam Final`,
			lang:   i18n.LangEN,
			scale:  domain.ScaleGPA4,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindGrade || c.Subject != "Mathematics" || c.Value100 != 370 || c.Weight != 3.0 || c.Category != domain.GradeCatExam {
					t.Fatalf("unexpected GPA4 cmd: %+v", c)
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
			name:   "hw with relative date priority recurrence est_minutes and tags EN",
			raw:    `/hw Mathematics +3d ! @weekly ~45m #algebra #lab Solve #12-18`,
			lang:   i18n.LangEN,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindHW || c.DueDate != "2026-12-23" || !c.Priority ||
					c.Recurrence != domain.RecurrenceWeekly || c.EstMinutes != 45 ||
					!slices.Equal(c.Tags, []string{"algebra", "lab"}) || c.Text != "Solve #12-18" {
					t.Fatalf("unexpected HW EN cmd: %+v", c)
				}
			},
		},
		{
			name:   "hw RU tomorrow weekdays recurrence and est_minutes",
			raw:    `дз "русский язык" завтра @будни ~30м #сочинение Упражнение 45`,
			lang:   i18n.LangRU,
			scale:  domain.Scale5,
			wantOK: true,
			checkFunc: func(t *testing.T, c Command) {
				if c.Kind != KindHW || c.Subject != "Русский язык" || c.DueDate != "2026-12-21" ||
					c.Recurrence != domain.RecurrenceWeekdays || c.EstMinutes != 30 ||
					!slices.Equal(c.Tags, []string{"сочинение"}) || c.Text != "Упражнение 45" {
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

func TestParseCLIColonFormatsAndApply(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)
	tr := i18n.Get(i18n.LangEN)
	opts5 := Options{GradingScale: domain.Scale5, Now: now, Catalog: tr}

	cmdDraft, err := ParseCLIGrade("Math:4.5::@test Unit 12:30:draft", opts5)
	if err != nil || cmdDraft.Value100 != 450 || cmdDraft.Weight != 2.0 || cmdDraft.Category != domain.GradeCatTest || !cmdDraft.Draft || cmdDraft.Text != "Unit 12:30" {
		t.Fatalf("unexpected draft grade parse: cmd=%+v err=%v", cmdDraft, err)
	}

	cmdHW, err := ParseCLIHW("Math:+2d:! @weekly ~40m #lab Solve: ch. 4", opts5)
	if err != nil || cmdHW.DueDate != "2026-12-22" || !cmdHW.Priority ||
		cmdHW.Recurrence != domain.RecurrenceWeekly || cmdHW.EstMinutes != 40 ||
		!slices.Equal(cmdHW.Tags, []string{"lab"}) || cmdHW.Text != "Solve: ch. 4" {
		t.Fatalf("unexpected CLI HW parse: cmd=%+v err=%v", cmdHW, err)
	}

	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	applyOpts := ApplyOptions{Now: now, Catalog: tr}
	resG := Apply(d, cmdDraft, applyOpts)
	resH := Apply(d, cmdHW, applyOpts)
	if resG.ID <= 0 || resH.ID <= 0 || len(d.Grades) != 1 || len(d.Homeworks) != 1 || d.Homeworks[0].EstMinutes != 40 {
		t.Fatalf("Apply failed: g=%+v h=%+v", resG, resH)
	}
}

func TestParseRespectsCallerTimezone(t *testing.T) {
	tokyo := time.FixedZone("JST", 9*3600)
	// 2026-12-22 20:00 UTC == 2026-12-23 05:00 JST
	now := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC).In(tokyo)
	if got, ok := ParseRelativeDate("today", now); !ok || got != "2026-12-23" {
		t.Fatalf("expected today=2026-12-23 in JST, got %q ok=%v", got, ok)
	}
	cmd, errMsg, ok := Parse("hw Math solve problems", Options{GradingScale: domain.Scale5, Now: now, Subjects: []string{"Math"}})
	if !ok || cmd.DueDate != "2026-12-24" {
		t.Fatalf("expected default hw DueDate=2026-12-24 in JST, got %q ok=%v err=%q", cmd.DueDate, ok, errMsg)
	}
}
