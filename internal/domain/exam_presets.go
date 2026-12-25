package domain

import "strings"

// ExamPresetScoreStep maps a primary score range to a secondary (100-pt or 5-pt) score.
type ExamPresetScoreStep struct {
	Primary   int `json:"primary"`
	Secondary int `json:"secondary"`
}

// ExamPreset describes a built-in OGE or EGE template ready to create an ExamPrepTrack in 1 click.
type ExamPreset struct {
	ID            string                `json:"id"`
	ExamType      string                `json:"exam_type"` // "ЕГЭ" | "ОГЭ"
	Subject       string                `json:"subject"`
	Title         string                `json:"title"`
	MaxPrimary    int                   `json:"max_primary"`
	MaxSecondary  int                   `json:"max_secondary"` // 100 or 5
	PassThreshold int                   `json:"pass_threshold"`
	GoodThreshold int                   `json:"good_threshold"`
	TopThreshold  int                   `json:"top_threshold"`
	Topics        []string              `json:"topics"`
	Scale         []ExamPresetScoreStep `json:"scale"`
}

func linearScale(maxPrimary, maxSecondary int) []ExamPresetScoreStep {
	if maxPrimary <= 0 {
		return nil
	}
	steps := make([]ExamPresetScoreStep, 0, maxPrimary+1)
	for p := 0; p <= maxPrimary; p++ {
		sec := int(float64(p)/float64(maxPrimary)*float64(maxSecondary) + 0.5)
		if sec > maxSecondary {
			sec = maxSecondary
		}
		steps = append(steps, ExamPresetScoreStep{Primary: p, Secondary: sec})
	}
	return steps
}

func grade5Scale(t3, t4, t5, maxP int) []ExamPresetScoreStep {
	steps := make([]ExamPresetScoreStep, 0, maxP+1)
	for p := 0; p <= maxP; p++ {
		g := 2
		switch {
		case p >= t5:
			g = 5
		case p >= t4:
			g = 4
		case p >= t3:
			g = 3
		}
		steps = append(steps, ExamPresetScoreStep{Primary: p, Secondary: g})
	}
	return steps
}

// ConvertPrimaryScore converts a raw primary mock score into the preset's secondary scale.
func (p ExamPreset) ConvertPrimaryScore(primary int) int {
	if primary <= 0 {
		if len(p.Scale) > 0 {
			return p.Scale[0].Secondary
		}
		return 0
	}
	for _, s := range p.Scale {
		if s.Primary == primary {
			return s.Secondary
		}
	}
	if len(p.Scale) > 0 && primary >= p.Scale[len(p.Scale)-1].Primary {
		return p.Scale[len(p.Scale)-1].Secondary
	}
	if p.MaxPrimary <= 0 {
		return 0
	}
	return int(float64(primary)/float64(p.MaxPrimary)*float64(p.MaxSecondary) + 0.5)
}

// BuiltinExamPresets returns all 10 EGE + 5 OGE built-in templates.
func BuiltinExamPresets() []ExamPreset {
	return []ExamPreset{
		// ── EGE (10 subjects) ──
		{
			ID: "ege-russian", ExamType: "ЕГЭ", Subject: "Русский язык", Title: "ЕГЭ — Русский язык",
			MaxPrimary: 50, MaxSecondary: 100, PassThreshold: 24, GoodThreshold: 60, TopThreshold: 80,
			Topics: []string{
				"1–3: Работа с текстом и стили", "4: Орфоэпия", "5–6: Паронимы и лексика",
				"7–8: Морфология и синтаксис", "9–15: Орфография", "16–21: Пунктуация",
				"22–26: Анализ текста", "27: Сочинение ЕГЭ",
			},
			Scale: linearScale(50, 100),
		},
		{
			ID: "ege-math-prof", ExamType: "ЕГЭ", Subject: "Профильная математика", Title: "ЕГЭ — Профильная математика",
			MaxPrimary: 32, MaxSecondary: 100, PassThreshold: 27, GoodThreshold: 64, TopThreshold: 80,
			Topics: []string{
				"1–3: Планиметрия, векторы, стереометрия", "4–5: Теория вероятностей", "6–7: Уравнения и выражения",
				"8: Производная и графики", "9–11: Текстовые и прикладные задачи", "12: Наибольшее/наименьшее значение",
				"13: Тригонометрическое уравнение", "14: Стереометрия (2 часть)", "15: Неравенство",
				"16: Экономическая задача", "17: Планиметрия (2 часть)", "18: Параметр", "19: Теория чисел",
			},
			Scale: []ExamPresetScoreStep{
				{0, 0}, {1, 6}, {2, 11}, {3, 17}, {4, 22}, {5, 27}, {6, 34}, {7, 40}, {8, 46}, {9, 52},
				{10, 58}, {11, 64}, {12, 70}, {13, 72}, {14, 74}, {15, 76}, {16, 78}, {17, 80}, {18, 82},
				{19, 84}, {20, 86}, {21, 88}, {22, 90}, {23, 92}, {24, 94}, {25, 95}, {26, 96}, {27, 97},
				{28, 98}, {29, 99}, {30, 100}, {31, 100}, {32, 100},
			},
		},
		{
			ID: "ege-math-base", ExamType: "ЕГЭ", Subject: "Базовая математика", Title: "ЕГЭ — Базовая математика",
			MaxPrimary: 21, MaxSecondary: 5, PassThreshold: 3, GoodThreshold: 4, TopThreshold: 5,
			Topics: []string{
				"1–6: Прикладные вычисления", "7–9: Уравнения, функции, площади", "10–13: Геометрия и стереометрия",
				"14–16: Дроби, проценты, степени", "17–21: Логика и олимпиадные задачи",
			},
			Scale: grade5Scale(7, 12, 17, 21),
		},
		{
			ID: "ege-cs", ExamType: "ЕГЭ", Subject: "Информатика", Title: "ЕГЭ — Информатика",
			MaxPrimary: 29, MaxSecondary: 100, PassThreshold: 40, GoodThreshold: 65, TopThreshold: 82,
			Topics: []string{
				"1–2: Графы и таблицы истинности", "3–5: Базы данных, кодирование, алгоритмы",
				"6–8: Черепаха, объём информации, комбинаторика", "9–11: Таблицы, строки, пароли",
				"12–15: Исполнители, IP-адреса, системы счисления, логика", "16–17: Рекурсия и обработка файлов",
				"18: Динамическое программирование", "19–21: Теория игр", "22–23: Процессы и перебор",
				"24–25: Обработка строк и делители", "26: Сортировка и жадные алгоритмы", "27: Кластеризация / анализ данных",
			},
			Scale: linearScale(29, 100),
		},
		{
			ID: "ege-physics", ExamType: "ЕГЭ", Subject: "Физика", Title: "ЕГЭ — Физика",
			MaxPrimary: 45, MaxSecondary: 100, PassThreshold: 36, GoodThreshold: 62, TopThreshold: 80,
			Topics: []string{
				"1–6: Механика", "7–10: МКТ и термодинамика", "11–16: Электродинамика и оптика",
				"17–20: Квантовая физика, погрешности, теория", "21–26: Расчётные задачи 2 части",
			},
			Scale: linearScale(45, 100),
		},
		{
			ID: "ege-social", ExamType: "ЕГЭ", Subject: "Обществознание", Title: "ЕГЭ — Обществознание",
			MaxPrimary: 58, MaxSecondary: 100, PassThreshold: 42, GoodThreshold: 65, TopThreshold: 82,
			Topics: []string{
				"1–4: Человек и общество", "5–7: Экономика", "8–9: Социальные отношения",
				"10–13: Политика и Конституция", "14–16: Право", "17–25: Текст, график, план, обоснование",
			},
			Scale: linearScale(58, 100),
		},
		{
			ID: "ege-english", ExamType: "ЕГЭ", Subject: "Английский язык", Title: "ЕГЭ — Английский язык",
			MaxPrimary: 82, MaxSecondary: 100, PassThreshold: 22, GoodThreshold: 65, TopThreshold: 82,
			Topics: []string{
				"1–9: Аудирование", "10–18: Чтение", "19–36: Грамматика и лексика",
				"37: Электронное письмо", "38: Проект (график/таблица)", "Устная часть (1–4)",
			},
			Scale: linearScale(82, 100),
		},
		{
			ID: "ege-history", ExamType: "ЕГЭ", Subject: "История", Title: "ЕГЭ — История",
			MaxPrimary: 42, MaxSecondary: 100, PassThreshold: 32, GoodThreshold: 62, TopThreshold: 80,
			Topics: []string{
				"1–8: Даты, термины, ВОВ, культура", "9–12: Историческая карта", "13–17: Работа с источниками",
				"18–21: Причинно-следственные связи и сравнение",
			},
			Scale: linearScale(42, 100),
		},
		{
			ID: "ege-chemistry", ExamType: "ЕГЭ", Subject: "Химия", Title: "ЕГЭ — Химия",
			MaxPrimary: 56, MaxSecondary: 100, PassThreshold: 36, GoodThreshold: 65, TopThreshold: 82,
			Topics: []string{
				"1–5: Строение атома и химическая связь", "6–9: Неорганическая химия", "10–16: Органическая химия",
				"17–25: Реакции, скорость, гидролиз, лаборатория", "26–34: Задачи 2 части и цепочки",
			},
			Scale: linearScale(56, 100),
		},
		{
			ID: "ege-biology", ExamType: "ЕГЭ", Subject: "Биология", Title: "ЕГЭ — Биология",
			MaxPrimary: 57, MaxSecondary: 100, PassThreshold: 36, GoodThreshold: 65, TopThreshold: 80,
			Topics: []string{
				"1–8: Клетка, биохимия, генетика", "9–16: Ботаника, зоология, анатомия",
				"17–21: Эволюция, экология, анализ таблиц", "22–28: Эксперимент, биосинтез, генетика (2 часть)",
			},
			Scale: linearScale(57, 100),
		},
		// ── OGE (5 subjects) ──
		{
			ID: "oge-russian", ExamType: "ОГЭ", Subject: "Русский язык", Title: "ОГЭ — Русский язык",
			MaxPrimary: 37, MaxSecondary: 5, PassThreshold: 3, GoodThreshold: 4, TopThreshold: 5,
			Topics: []string{
				"1: Сжатое изложение", "2–5: Синтаксический и орфографический анализ",
				"6–9: Пунктуация и грамматика", "10–12: Анализ текста и лексика", "13: Сочинение",
			},
			Scale: grade5Scale(15, 26, 33, 37),
		},
		{
			ID: "oge-math", ExamType: "ОГЭ", Subject: "Математика", Title: "ОГЭ — Математика",
			MaxPrimary: 31, MaxSecondary: 5, PassThreshold: 3, GoodThreshold: 4, TopThreshold: 5,
			Topics: []string{
				"1–5: Практико-ориентированные задачи", "6–14: Алгебра (1 часть)", "15–19: Геометрия (1 часть)",
				"20–22: Алгебра (2 часть)", "23–25: Геометрия (2 часть)",
			},
			Scale: grade5Scale(8, 15, 22, 31),
		},
		{
			ID: "oge-cs", ExamType: "ОГЭ", Subject: "Информатика", Title: "ОГЭ — Информатика",
			MaxPrimary: 21, MaxSecondary: 5, PassThreshold: 3, GoodThreshold: 4, TopThreshold: 5,
			Topics: []string{
				"1–6: Объём информации, логика, графы, алгоритмы", "7–10: Файлы, запросы, системы счисления",
				"11–12: Поиск в тексте и каталогах", "13–14: Презентация/текст и таблицы", "15–16: Кумир / Python",
			},
			Scale: grade5Scale(5, 11, 17, 21),
		},
		{
			ID: "oge-physics", ExamType: "ОГЭ", Subject: "Физика", Title: "ОГЭ — Физика",
			MaxPrimary: 39, MaxSecondary: 5, PassThreshold: 3, GoodThreshold: 4, TopThreshold: 5,
			Topics: []string{
				"1–10: Механика и тепловые явления", "11–16: Электричество, магнетизм, оптика",
				"17: Лабораторная работа", "18–22: Качественные и расчётные задачи",
			},
			Scale: grade5Scale(10, 20, 31, 39),
		},
		{
			ID: "oge-social", ExamType: "ОГЭ", Subject: "Обществознание", Title: "ОГЭ — Обществознание",
			MaxPrimary: 37, MaxSecondary: 5, PassThreshold: 3, GoodThreshold: 4, TopThreshold: 5,
			Topics: []string{
				"1–5: Человек, общество, духовная культура", "6–9: Экономика", "10–14: Социология и политика",
				"15–20: Право и анализ ситуаций", "21–24: Работа с текстом",
			},
			Scale: grade5Scale(14, 24, 32, 37),
		},
	}
}

// FindExamPreset returns a built-in preset by ID.
func FindExamPreset(id string) (ExamPreset, bool) {
	needle := strings.ToLower(strings.TrimSpace(id))
	for _, p := range BuiltinExamPresets() {
		if p.ID == needle {
			return p, true
		}
	}
	return ExamPreset{}, false
}
