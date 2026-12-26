package domain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseHomeworkText_Cases(t *testing.T) {
	tests := []struct {
		name           string
		text           string
		subject        string
		dueDate        string
		wantMinSubs    int
		wantMaxSubs    int // 0 = no upper check
		wantSubContain []string
		wantNoSplit    bool
		wantAssessKind string
		wantTopicSub   string
		wantNoAssess   bool
	}{
		// ── Short / no-split cases ───────────────────────────────────────────
		{
			name:         "empty text",
			text:         "   ",
			wantNoSplit:  true,
			wantNoAssess: true,
		},
		{
			name:         "single short exercise",
			text:         "упр. 214 (а, б)",
			subject:      "Алгебра",
			wantNoSplit:  true,
			wantNoAssess: true,
		},
		{
			name:         "single paragraph with abbreviations",
			text:         "§ 12, стр. 45-48 читать и т.д.",
			subject:      "История",
			wantNoSplit:  true,
			wantNoAssess: true,
		},
		{
			name:         "single URL only",
			text:         "https://resh.edu.ru/subject/lesson/1234/main/",
			wantNoSplit:  true,
			wantNoAssess: true,
		},
		{
			name:         "decimal number does not split",
			text:         "Решить задачу с коэффициентом 3.14 из учебника с. 15",
			wantNoSplit:  true,
			wantNoAssess: true,
		},
		{
			name:         "initials do not split",
			text:         "Прочитать рассказ А. С. Пушкина «Капитанская дочка»",
			wantNoSplit:  true,
			wantNoAssess: true,
		},

		// ── Walls of text / lists / URLs / semantic splits ───────────────────
		{
			name:           "classic Russian wall of text with semicolons",
			text:           "§ 14 читать, отвечать на вопросы; упр. 214, 215 (а, б, в); подготовиться к к/р по теме «Квадратные уравнения»",
			subject:        "Алгебра",
			dueDate:        "2027-02-10",
			wantMinSubs:    3,
			wantSubContain: []string{"§ 14", "упр. 214, 215 (а, б, в)", "к/р"},
			wantAssessKind: AssessmentKindControl,
			wantTopicSub:   "Квадратные уравнения",
		},
		{
			name:           "numbered list with dots",
			text:           "1. Прочитать § 5\n2. Выполнить упр. 12\n3. Выучить правила на стр. 30",
			subject:        "Физика",
			wantMinSubs:    3,
			wantMaxSubs:    3,
			wantSubContain: []string{"Прочитать § 5", "Выполнить упр. 12", "Выучить правила"},
			wantNoAssess:   true,
		},
		{
			name:           "inline numbered list with parens",
			text:           "1) упр. 10 (а, б) 2) упр. 11 (1-3) 3) выучить таблицу",
			wantMinSubs:    3,
			wantMaxSubs:    3,
			wantSubContain: []string{"упр. 10 (а, б)", "упр. 11 (1-3)", "выучить таблицу"},
			wantNoAssess:   true,
		},
		{
			name:           "bulleted list with dashes and URL",
			text:           "- Прочитать главу 2\n- Решить тест: https://example.com/quiz?a=1&b=2\n- Принести контурную карту",
			subject:        "География",
			wantMinSubs:    3,
			wantSubContain: []string{"https://example.com/quiz?a=1&b=2", "контурную карту"},
			wantNoAssess:   true,
		},
		{
			name:         "bulleted list with unicode dots",
			text:         "• Выучить стихотворение наизусть\n• Выписать метафоры в тетрадь",
			subject:      "Литература",
			wantMinSubs:  2,
			wantMaxSubs:  2,
			wantNoAssess: true,
		},
		{
			name:           "run-on sentence split by semantic actions",
			text:           "Прочитать § 7, выучить определения и решить задачи № 45, 46, принести транспортир",
			subject:        "Геометрия",
			wantMinSubs:    3,
			wantSubContain: []string{"§ 7", "определения", "транспортир"},
			wantNoAssess:   true,
		},
		{
			name:           "trailing URL separated cleanly",
			text:           "Пройти интерактивный тренажёр по ссылке https://uchi.ru/cards/9988",
			wantMinSubs:    2,
			wantSubContain: []string{"https://uchi.ru/cards/9988"},
			wantNoAssess:   true,
		},
		{
			name:           "English bulleted homework with essay",
			text:           "- Read chapter 4 (pp. 52-68)\n- Write an essay on climate change\n- Bring your lab notebook",
			subject:        "English",
			wantMinSubs:    3,
			wantAssessKind: AssessmentKindEssay,
		},
		{
			name:         "duplicate items are deduplicated",
			text:         "упр. 15\nупр. 15\n§ 3 читать",
			wantMinSubs:  2,
			wantMaxSubs:  2,
			wantNoAssess: true,
		},

		// ── All positive assessment types ────────────────────────────────────
		{
			name:           "control work abbreviation к.р.",
			text:           "Повторить § 10-12. В пятницу к.р. по теме «Дроби»",
			subject:        "Математика",
			wantMinSubs:    2,
			wantAssessKind: AssessmentKindControl,
			wantTopicSub:   "Дроби",
		},
		{
			name:           "full word контрольная работа",
			text:           "Подготовиться к контрольной работе по разделу Кинематика",
			wantNoSplit:    true,
			wantAssessKind: AssessmentKindControl,
			wantTopicSub:   "Кинематика",
		},
		{
			name:           "VPR detector",
			text:           "Решить вариант 3 ВПР по биологии",
			wantNoSplit:    true,
			wantAssessKind: AssessmentKindControl,
		},
		{
			name:           "mock exam пробник",
			text:           "Пробник ОГЭ по математике, принести чёрную гелевую ручку",
			wantMinSubs:    2,
			wantAssessKind: AssessmentKindControl,
		},
		{
			name:           "final test итоговый тест",
			text:           "Итоговый тест за полугодие по истории",
			wantNoSplit:    true,
			wantAssessKind: AssessmentKindControl,
		},
		{
			name:           "independent work с/р",
			text:           "с/р по § 8; выучить формулы",
			wantMinSubs:    2,
			wantAssessKind: AssessmentKindQuiz,
		},
		{
			name:           "quiz English",
			text:           "Review irregular verbs; short quiz on Friday",
			wantMinSubs:    2,
			wantAssessKind: AssessmentKindQuiz,
		},
		{
			name:           "dictation диктант",
			text:           "Повторить словарные слова, будет словарный диктант",
			wantNoSplit:    true,
			wantAssessKind: AssessmentKindEssay,
		},
		{
			name:           "composition сочинение",
			text:           "Написать сочинение по картине Шишкина",
			wantNoSplit:    true,
			wantAssessKind: AssessmentKindEssay,
		},
		{
			name:           "oral exam зачёт",
			text:           "Подготовить билеты к зачёту по геометрии",
			wantNoSplit:    true,
			wantAssessKind: AssessmentKindLab,
		},
		{
			name:           "lab work л/р",
			text:           "Оформить таблицу для л/р № 4",
			wantNoSplit:    true,
			wantAssessKind: AssessmentKindLab,
		},
		{
			name:           "practical work практическая работа",
			text:           "Практическая работа в Excel; принести флешку",
			wantMinSubs:    2,
			wantAssessKind: AssessmentKindLab,
		},

		// ── Negative false-positive filter cases ─────────────────────────────
		{
			name:         "negative: работа над ошибками after control",
			text:         "Выполнить работу над ошибками после контрольной работы",
			wantNoSplit:  true,
			wantNoAssess: true,
		},
		{
			name:         "negative: р/о abbreviation",
			text:         "р/о по диктанту, выучить слова",
			wantNoAssess: true,
		},
		{
			name:         "negative: р.о. with dots",
			text:         "Сделать р.о. в тетради для к/р",
			wantNoSplit:  true,
			wantNoAssess: true,
		},
		{
			name:         "negative: исправить к/р",
			text:         "Исправить к/р в тетради и показать родителям",
			wantNoAssess: true,
		},
		{
			name:         "negative: подписать тетрадь для контрольных",
			text:         "Принести и подписать тетрадь для контрольных работ",
			wantNoAssess: true,
		},
		{
			name:         "negative: сдать тетради после самостоятельной",
			text:         "Сдать тетрадь после самостоятельной работы",
			wantNoSplit:  true,
			wantNoAssess: true,
		},
		{
			name:         "negative: проверить тетрадь",
			text:         "Проверить тетрадь для лабораторных работ",
			wantNoSplit:  true,
			wantNoAssess: true,
		},
		{
			name:         "negative: English error correction after test",
			text:         "Error correction after the test; submit notebook",
			wantMinSubs:  2,
			wantNoAssess: true,
		},
		{
			name:           "mixed: negative first sentence does not suppress real upcoming test",
			text:           "Работа над ошибками после с/р. В понедельник будет к/р по теме «Логарифмы».",
			subject:        "Алгебра",
			wantMinSubs:    2,
			wantAssessKind: AssessmentKindControl,
			wantTopicSub:   "Логарифмы",
		},
		{
			name:           "chalkboard OCR: strips header and merges soft-wrapped continuation lines",
			text:           "Д/з:\n1. Прочитать § 14\nи ответить на вопросы 1-4\n2) Упр. 214\n(а, б, в)\n3. Начертить график в тетради",
			subject:        "Алгебра",
			wantMinSubs:    4,
			wantMaxSubs:    4,
			wantSubContain: []string{"Прочитать § 14", "Ответить на вопросы 1-4", "Упр. 214 (а, б, в)", "Начертить график"},
			wantNoAssess:   true,
		},
		{
			name:           "chalkboard OCR: action verbs answer/draw/fill split run-on line",
			text:           "ДЗ: выучить теорему Пифагора, начертить чертёж, заполнить таблицу в тетради",
			subject:        "Геометрия",
			wantMinSubs:    3,
			wantSubContain: []string{"выучить теорему Пифагора", "начертить чертёж", "заполнить таблицу"},
			wantNoAssess:   true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := ParseHomeworkText(tc.text, tc.subject, tc.dueDate)
			if tc.wantNoSplit && len(res.SuggestedSubtasks) != 0 {
				t.Fatalf("expected no subtasks (anti-noise), got %+v", res.SuggestedSubtasks)
			}
			if tc.wantMinSubs > 0 && len(res.SuggestedSubtasks) < tc.wantMinSubs {
				t.Fatalf("expected >= %d subtasks, got %d: %+v", tc.wantMinSubs, len(res.SuggestedSubtasks), res.SuggestedSubtasks)
			}
			if tc.wantMaxSubs > 0 && len(res.SuggestedSubtasks) > tc.wantMaxSubs {
				t.Fatalf("expected <= %d subtasks, got %d: %+v", tc.wantMaxSubs, len(res.SuggestedSubtasks), res.SuggestedSubtasks)
			}
			for _, needle := range tc.wantSubContain {
				found := slices.ContainsFunc(res.SuggestedSubtasks, func(st ParsedSubtask) bool {
					return strings.Contains(strings.ToLower(st.Title), strings.ToLower(needle))
				})
				if !found {
					t.Fatalf("expected a subtask containing %q, got %+v", needle, res.SuggestedSubtasks)
				}
			}
			if tc.wantNoAssess && res.DetectedAssessment != nil {
				t.Fatalf("expected NO detected assessment, got %+v", res.DetectedAssessment)
			}
			if tc.wantAssessKind != "" {
				if res.DetectedAssessment == nil {
					t.Fatalf("expected assessment kind %q, got nil", tc.wantAssessKind)
				}
				if res.DetectedAssessment.Kind != tc.wantAssessKind {
					t.Fatalf("expected assessment kind %q, got %q (%+v)", tc.wantAssessKind, res.DetectedAssessment.Kind, res.DetectedAssessment)
				}
				if tc.wantTopicSub != "" && !strings.Contains(res.DetectedAssessment.Topic, tc.wantTopicSub) {
					t.Fatalf("expected topic containing %q, got %q", tc.wantTopicSub, res.DetectedAssessment.Topic)
				}
				if tc.subject != "" && res.DetectedAssessment.Subject != tc.subject {
					t.Fatalf("expected subject %q, got %q", tc.subject, res.DetectedAssessment.Subject)
				}
				if tc.dueDate != "" && res.DetectedAssessment.DueDate != tc.dueDate {
					t.Fatalf("expected dueDate %q, got %q", tc.dueDate, res.DetectedAssessment.DueDate)
				}
			}
			if strings.TrimSpace(tc.text) != "" {
				if res.SuggestedEstMinutes < 10 || res.SuggestedEstMinutes > 180 {
					t.Fatalf("expected clamped estimate in [10,180], got %d", res.SuggestedEstMinutes)
				}
			}
		})
	}
}

func TestHasMatchingExam(t *testing.T) {
	d := NewDemoDiary("ru", ParseDemoTime())
	year := d.ActiveYear()
	_ = year
	d.Exams = nil
	d.AddExam(ExamInput{
		Subject: "Алгебра",
		Title:   "Контрольная работа: Дроби",
		Kind:    "Контрольная работа",
		Date:    "2027-02-10",
	}, ParseDemoTime())

	if !d.HasMatchingExam("алгебра", "2027-02-10", "Контрольная работа") {
		t.Fatal("expected matching exam to be detected case-insensitively")
	}
	if d.HasMatchingExam("Алгебра", "2027-02-11", "Контрольная работа") {
		t.Fatal("different date should not match")
	}
	if d.HasMatchingExam("Физика", "2027-02-10", "Контрольная работа") {
		t.Fatal("different subject should not match")
	}
}

func ParseDemoTime() time.Time {
	return time.Date(2027, 2, 1, 12, 0, 0, 0, time.UTC)
}
