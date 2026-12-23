package storage

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

type wrappedSVGSubjectRow struct {
	Label      string
	FullName   string
	Y          int
	TextY      int
	BarY       int
	BarW       int
	Color      string
	ValueText  string
	FocusLabel string
}

type wrappedSVGThreshold struct {
	X     int
	Color string
	Label string
}

type wrappedSVGBucketRow struct {
	Label  string
	Y      int
	TextY  int
	BarY   int
	BarW   int
	Color  string
	Count  int
	PctTxt string
}

type wrappedSVGWeekdayCol struct {
	Label   string
	X       int
	LabelX  int
	BarY    int
	BarH    int
	ValY    int
	ValTxt  string
	Color   string
	Minutes int
}

type wrappedTemplateData struct {
	Lang             string
	Title            string
	Subtitle         string
	BadgeText        string
	ArchetypeTitle   string
	ArchetypeDesc    string
	FrozenBanner     string
	PeriodLabel      string
	ScaleLabel       string
	OverallLabel     string
	OverallValue     string
	CreditGPALabel   string
	CreditGPAValue   string
	HasCreditGPA     bool
	FocusLabel       string
	FocusValue       string
	StreakLabel      string
	StreakValue      string
	HWLabel          string
	HWValue          string
	BestSubjLabel    string
	BestSubjValue    string
	BreakthroughLbl  string
	BreakthroughVal  string
	HasBreakthrough  bool
	PeakLabel        string
	PeakValue        string
	MocksLabel       string
	MocksValue       string
	ReviewLabel      string
	ReviewValue      string
	AttendanceLabel  string
	AttendanceValue  string
	GoalLabel        string
	GoalValue        string
	HasGoal          bool
	FooterText       string
	SubjectsTitle    string
	DistTitle        string
	WeekdayTitle     string
	NoDataText       string
	SubjectHeight    int
	SubjectBarX      int
	SubjectBarMaxW   int
	SubjectBotY      int
	SubjectRows      []wrappedSVGSubjectRow
	SubjectThresh    []wrappedSVGThreshold
	DistHeight       int
	DistRows         []wrappedSVGBucketRow
	WeekdayCols      []wrappedSVGWeekdayCol
	HasFocusActivity bool
}

var wrappedHTMLTmpl = template.Must(template.New("wrapped").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Title}}</title>
<style>
  :root {
    --bg: #f8fafc; --card: #ffffff; --text: #0f172a; --muted: #64748b;
    --border: #e2e8f0; --accent: #2563eb; --accent-soft: #dbeafe;
    --ok: #059669; --warn: #d97706;
  }
  * { box-sizing: border-box; }
  body {
    margin: 0; padding: 28px 16px;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
    background: var(--bg); color: var(--text); line-height: 1.45;
  }
  .wrap { max-width: 880px; margin: 0 auto; }
  .hero {
    background: linear-gradient(135deg, #0f172a 0%, #1e3a8a 60%, #0369a1 100%);
    color: #fff; border-radius: 18px; padding: 28px 32px; margin-bottom: 18px;
  }
  .hero-badge {
    display: inline-block; padding: 4px 12px; border-radius: 999px;
    background: rgba(255,255,255,.16); font-size: 12px; font-weight: 600; letter-spacing: .04em;
    margin-bottom: 10px;
  }
  .hero h1 { margin: 0 0 6px; font-size: 30px; letter-spacing: -0.02em; }
  .hero .sub { opacity: .88; font-size: 14px; }
  .archetype {
    margin-top: 18px; padding: 14px 16px; border-radius: 12px;
    background: rgba(255,255,255,.12); border: 1px solid rgba(255,255,255,.22);
  }
  .archetype strong { display: block; font-size: 17px; margin-bottom: 2px; }
  .archetype span { font-size: 13px; opacity: .92; }
  .frozen {
    margin-top: 12px; padding: 8px 12px; border-radius: 8px;
    background: rgba(251,191,36,.22); border: 1px solid rgba(251,191,36,.5);
    font-size: 12px; font-weight: 600;
  }
  .grid {
    display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
    gap: 12px; margin-bottom: 18px;
  }
  .kpi {
    background: var(--card); border: 1px solid var(--border); border-radius: 14px;
    padding: 16px 18px;
  }
  .kpi .lbl { font-size: 11px; text-transform: uppercase; letter-spacing: .05em; color: var(--muted); font-weight: 600; }
  .kpi .val { font-size: 22px; font-weight: 700; margin-top: 6px; color: var(--text); }
  .card {
    background: var(--card); border: 1px solid var(--border); border-radius: 14px;
    padding: 20px 22px; margin-bottom: 16px;
  }
  .card h2 { margin: 0 0 14px; font-size: 16px; color: var(--text); }
  .two { display: grid; grid-template-columns: repeat(auto-fit, minmax(320px, 1fr)); gap: 16px; }
  .muted { color: var(--muted); font-size: 13px; }
  .foot { text-align: center; color: var(--muted); font-size: 12px; margin-top: 20px; }
  @media print {
    body { background: #fff; padding: 0; }
    .hero { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
    .card, .kpi { break-inside: avoid; }
  }
</style>
</head>
<body>
<main class="wrap">
  <section class="hero">
    <div class="hero-badge">{{.BadgeText}} • {{.PeriodLabel}} • {{.ScaleLabel}}</div>
    <h1>{{.Title}}</h1>
    <div class="sub">{{.Subtitle}}</div>
    <div class="archetype">
      <strong>{{.ArchetypeTitle}}</strong>
      <span>{{.ArchetypeDesc}}</span>
    </div>
    {{if .FrozenBanner}}<div class="frozen">{{.FrozenBanner}}</div>{{end}}
  </section>

  <section class="grid">
    <div class="kpi"><div class="lbl">{{.OverallLabel}}</div><div class="val">{{.OverallValue}}</div></div>
    {{if .HasCreditGPA}}<div class="kpi"><div class="lbl">{{.CreditGPALabel}}</div><div class="val">{{.CreditGPAValue}}</div></div>{{end}}
    <div class="kpi"><div class="lbl">{{.FocusLabel}}</div><div class="val">{{.FocusValue}}</div></div>
    <div class="kpi"><div class="lbl">{{.StreakLabel}}</div><div class="val">{{.StreakValue}}</div></div>
    <div class="kpi"><div class="lbl">{{.HWLabel}}</div><div class="val">{{.HWValue}}</div></div>
    <div class="kpi"><div class="lbl">{{.BestSubjLabel}}</div><div class="val">{{.BestSubjValue}}</div></div>
    {{if .HasBreakthrough}}<div class="kpi"><div class="lbl">{{.BreakthroughLbl}}</div><div class="val">{{.BreakthroughVal}}</div></div>{{end}}
    <div class="kpi"><div class="lbl">{{.PeakLabel}}</div><div class="val">{{.PeakValue}}</div></div>
    <div class="kpi"><div class="lbl">{{.MocksLabel}}</div><div class="val">{{.MocksValue}}</div></div>
    <div class="kpi"><div class="lbl">{{.ReviewLabel}}</div><div class="val">{{.ReviewValue}}</div></div>
    <div class="kpi"><div class="lbl">{{.AttendanceLabel}}</div><div class="val">{{.AttendanceValue}}</div></div>
    {{if .HasGoal}}<div class="kpi"><div class="lbl">{{.GoalLabel}}</div><div class="val">{{.GoalValue}}</div></div>{{end}}
  </section>

  <section class="card">
    <h2>{{.SubjectsTitle}}</h2>
    {{if .SubjectRows}}
    <svg viewBox="0 0 700 {{.SubjectHeight}}" width="100%" style="max-width:700px;height:auto" role="img" aria-label="{{.SubjectsTitle}}">
      {{range .SubjectThresh}}
      <line x1="{{.X}}" y1="18" x2="{{.X}}" y2="{{$.SubjectBotY}}" stroke="{{.Color}}" stroke-width="1" stroke-dasharray="3,3" opacity="0.6"/>
      <text x="{{.X}}" y="13" font-size="10" fill="{{.Color}}" text-anchor="middle">{{.Label}}</text>
      {{end}}
      {{range .SubjectRows}}
      <text x="160" y="{{.TextY}}" font-size="12" fill="#0f172a" text-anchor="end"><title>{{.FullName}}</title>{{.Label}}</text>
      <rect x="{{$.SubjectBarX}}" y="{{.BarY}}" width="{{$.SubjectBarMaxW}}" height="16" rx="4" fill="#f1f5f9"/>
      <rect x="{{$.SubjectBarX}}" y="{{.BarY}}" width="{{.BarW}}" height="16" rx="4" fill="{{.Color}}"/>
      <text x="606" y="{{.TextY}}" font-size="11" font-weight="600" fill="{{.Color}}">{{.ValueText}}</text>
      {{end}}
    </svg>
    {{else}}
    <p class="muted">{{.NoDataText}}</p>
    {{end}}
  </section>

  <div class="two">
    <section class="card">
      <h2>{{.DistTitle}}</h2>
      {{if .DistRows}}
      <svg viewBox="0 0 360 {{.DistHeight}}" width="100%" style="max-width:360px;height:auto" role="img" aria-label="{{.DistTitle}}">
        {{range .DistRows}}
        <text x="54" y="{{.TextY}}" font-size="11" fill="#0f172a" text-anchor="end">{{.Label}}</text>
        <rect x="64" y="{{.BarY}}" width="200" height="16" rx="4" fill="#f1f5f9"/>
        <rect x="64" y="{{.BarY}}" width="{{.BarW}}" height="16" rx="4" fill="{{.Color}}"/>
        <text x="272" y="{{.TextY}}" font-size="11" fill="#334155">{{.Count}} ({{.PctTxt}})</text>
        {{end}}
      </svg>
      {{else}}
      <p class="muted">{{.NoDataText}}</p>
      {{end}}
    </section>

    <section class="card">
      <h2>{{.WeekdayTitle}}</h2>
      {{if .HasFocusActivity}}
      <svg viewBox="0 0 360 190" width="100%" style="max-width:360px;height:auto" role="img" aria-label="{{.WeekdayTitle}}">
        <line x1="16" y1="152" x2="344" y2="152" stroke="#cbd5e1" stroke-width="1"/>
        {{range .WeekdayCols}}
        <text x="{{.LabelX}}" y="{{.ValY}}" font-size="10" fill="#475569" text-anchor="middle">{{.ValTxt}}</text>
        <rect x="{{.X}}" y="{{.BarY}}" width="34" height="{{.BarH}}" rx="5" fill="{{.Color}}"/>
        <text x="{{.LabelX}}" y="170" font-size="11" font-weight="600" fill="#0f172a" text-anchor="middle">{{.Label}}</text>
        {{end}}
      </svg>
      {{else}}
      <p class="muted">{{.NoDataText}}</p>
      {{end}}
    </section>
  </div>

  <footer class="foot">{{.FooterText}}</footer>
</main>
</body>
</html>
`))

// WrappedArchetypeText returns localized title and description for a deterministic WrappedArchetype.
func WrappedArchetypeText(a domain.WrappedArchetype, tr i18n.Catalog) (title, desc string) {
	ru := tr.LangCode == i18n.LangRU
	switch a.Code {
	case "review_master":
		if ru {
			return "Мастер повторений", "Устойчивая работа с интервальным повторением SM-2 и высокая доля усвоенных карточек."
		}
		return "Spaced-Repetition Master", "Consistent SM-2 review cadence with a strong share of mastered cards."
	case "breakthrough_hunter":
		if ru {
			if a.Subject != "" {
				return "Охотник за прорывом", "Самый заметный рывок по предмету «" + a.Subject + "»."
			}
			return "Охотник за прорывом", "Заметный положительный рост результатов за выбранный период."
		}
		if a.Subject != "" {
			return "Breakthrough Hunter", "Standout upward momentum in " + a.Subject + "."
		}
		return "Breakthrough Hunter", "Clear upward score momentum across the period."
	case "steady_marathoner":
		if ru {
			return "Стабильный марафонец", "Длинная серия учебных дней и дисциплинированное закрытие домашних заданий."
		}
		return "Steady Marathoner", "Long study streak and disciplined homework completion."
	case "focus_sprinter":
		if ru {
			if a.Subject != "" {
				return "Спринтер фокуса", "Высокая концентрация и большой объём глубокой работы (лидер: " + a.Subject + ")."
			}
			return "Спринтер фокуса", "Высокий объём сфокусированной работы по таймеру Pomodoro."
		}
		if a.Subject != "" {
			return "Focus Sprinter", "Strong deep-work output led by " + a.Subject + "."
		}
		return "Focus Sprinter", "High volume of focused Pomodoro study sessions."
	case "all_rounder":
		if ru {
			return "Сбалансированный стратег", "Ровный прогресс по предметам, заданиям и учебным привычкам."
		}
		return "Balanced Strategist", "Steady all-around balance across grades, tasks, and habits."
	default:
		if ru {
			return "Старт сезона", "Добавь оценки, задания или фокус-сессии — и здесь появится твой стиль учёбы."
		}
		return "Fresh Start", "Log grades, homework, or focus sessions to unlock your study archetype."
	}
}

// BuildWrappedHTMLBytes renders a standalone zero-JS HTML/SVG Academic Wrapped card using html/template.
func BuildWrappedHTMLBytes(rep domain.WrappedReport, tr i18n.Catalog) ([]byte, error) {
	ru := tr.LangCode == i18n.LangRU
	periodLabel := tr.PeriodLabel(rep.Period, rep.PeriodMode)
	archTitle, archDesc := WrappedArchetypeText(rep.Archetype, tr)

	var (
		badgeText       = "ACADEMIC WRAPPED"
		title           string
		subtitle        string
		frozenBanner    string
		overallLabel    string
		creditGPALabel  string
		focusLabel      string
		streakLabel     string
		hwLabel         string
		bestSubjLabel   string
		breakthroughLbl string
		peakLabel       string
		mocksLabel      string
		reviewLabel     string
		attLabel        string
		goalLabel       string
		subjectsTitle   string
		distTitle       string
		weekdayTitle    string
		noDataText      string
		footerText      string
	)

	if ru {
		title = fmt.Sprintf("Итоги %s — %s", rep.AcademicYear, rep.Owner)
		subtitle = fmt.Sprintf("Сформировано %s • Оценок: %d", rep.GeneratedAt.Format("2006-01-02 15:04"), rep.TotalGrades)
		if rep.IsFrozen {
			frozenBanner = "Замороженный период — использованы архивная шкала и пороги снимка."
		}
		overallLabel = "Средний балл"
		creditGPALabel = "Кредитный GPA"
		focusLabel = "Время фокуса"
		streakLabel = "Лучшая серия"
		hwLabel = "Домашние задания"
		bestSubjLabel = "Лучший предмет"
		breakthroughLbl = "Прорыв периода"
		peakLabel = "Пик продуктивности"
		mocksLabel = "Пробники"
		reviewLabel = "Карточки SM-2"
		attLabel = "Посещаемость"
		goalLabel = "Недельная цель"
		subjectsTitle = "Предметы"
		distTitle = "Распределение оценок"
		weekdayTitle = "Фокус по дням недели"
		noDataText = "Пока недостаточно данных для графика."
		footerText = fmt.Sprintf("ediary Academic Wrapped • %s • Без JS и внешних ресурсов", rep.AcademicYear)
	} else {
		title = fmt.Sprintf("%s Wrapped — %s", rep.AcademicYear, rep.Owner)
		subtitle = fmt.Sprintf("Generated %s • Grades: %d", rep.GeneratedAt.Format("2006-01-02 15:04"), rep.TotalGrades)
		if rep.IsFrozen {
			frozenBanner = "Frozen period — rendered with archived snapshot scale and thresholds."
		}
		overallLabel = "Overall Average"
		creditGPALabel = "Credit GPA"
		focusLabel = "Focus Time"
		streakLabel = "Longest Streak"
		hwLabel = "Homework Done"
		bestSubjLabel = "Top Subject"
		breakthroughLbl = "Breakthrough"
		peakLabel = "Peak Window"
		mocksLabel = "Mock Exams"
		reviewLabel = "SM-2 Cards"
		attLabel = "Attendance"
		goalLabel = "Weekly Goal"
		subjectsTitle = "Subjects"
		distTitle = "Grade Distribution"
		weekdayTitle = "Focus by Weekday"
		noDataText = "Not enough data yet."
		footerText = fmt.Sprintf("ediary Academic Wrapped • %s • Standalone zero-JS HTML/SVG", rep.AcademicYear)
	}

	overallVal := "—"
	if rep.TotalGrades > 0 {
		overallVal = domain.FormatAverage(rep.OverallAvg, rep.GradingScale)
	}
	creditVal := ""
	hasCredit := rep.CreditGPA != nil && rep.CreditGPA.Valid
	if hasCredit {
		creditVal = domain.FormatAverage(rep.CreditGPA.Avg, rep.GradingScale)
	}
	streakVal := fmt.Sprintf("%d d", rep.LongestStreakDays)
	if ru {
		streakVal = fmt.Sprintf("%d дн.", rep.LongestStreakDays)
	}
	hwVal := fmt.Sprintf("%d/%d (%d%%)", rep.DoneHW, rep.TotalHW, rep.HWCompletionPct)
	bestSubjVal := "—"
	if rep.BestSubject != "" {
		bestSubjVal = fmt.Sprintf("%s (%s)", truncateRunes(rep.BestSubject, 18), domain.FormatAverage(rep.BestSubjectAvg, rep.GradingScale))
	}
	breakthroughVal := ""
	if rep.HasBreakthrough {
		breakthroughVal = fmt.Sprintf("%s (+%.2f)", truncateRunes(rep.BreakthroughSubject, 16), rep.BreakthroughDelta)
	}
	peakVal := "—"
	if rep.HasBestWeekday && rep.HasPeakHour {
		wd := tr.Nav.CalWeekdays[rep.BestWeekday%len(tr.Nav.CalWeekdays)]
		peakVal = fmt.Sprintf("%s • %02d:00", wd, rep.PeakHour)
	} else if rep.HasBestWeekday {
		peakVal = tr.Nav.CalWeekdays[rep.BestWeekday%len(tr.Nav.CalWeekdays)]
	} else if rep.HasPeakHour {
		peakVal = fmt.Sprintf("%02d:00", rep.PeakHour)
	}
	mocksVal := fmt.Sprintf("%d", rep.MocksCount)
	if rep.HasMockGain {
		mocksVal = fmt.Sprintf("%d (%+d)", rep.MocksCount, rep.MockGain)
	}
	reviewVal := fmt.Sprintf("%d/%d", rep.ReviewCardsMastered, rep.ReviewCardsTotal)
	attTotal := rep.Attendance.AbsentLessons + rep.Attendance.ExcusedLessons + rep.Attendance.SickLessons
	attVal := fmt.Sprintf("%d", attTotal)
	if ru {
		attVal = fmt.Sprintf("%d ур. (%d неув.)", attTotal, rep.Attendance.AbsentLessons)
	} else {
		attVal = fmt.Sprintf("%d (%d unexc.)", attTotal, rep.Attendance.AbsentLessons)
	}
	hasGoal := rep.FocusWeeklyGoalMin > 0
	goalVal := ""
	if hasGoal {
		goalVal = tr.FormatDuration(rep.FocusWeeklyGoalMin)
	}

	// Build Subject SVG bars.
	const (
		subjBarX    = 170
		subjBarMaxW = 426
		subjRowH    = 28
		subjTop     = 22
	)
	subjHeight := subjTop + len(rep.Subjects)*subjRowH + 16
	subjBotY := subjHeight - 10
	threshDefs := []struct {
		val   float64
		color string
	}{
		{rep.Thresholds[0], "#d97706"},
		{rep.Thresholds[1], "#0284c7"},
		{rep.Thresholds[2], "#059669"},
	}
	var threshRows []wrappedSVGThreshold
	for _, td := range threshDefs {
		ratio := domain.ScaleNormRatio(td.val, rep.GradingScale)
		threshRows = append(threshRows, wrappedSVGThreshold{
			X:     subjBarX + int(ratio*float64(subjBarMaxW)),
			Color: td.color,
			Label: domain.FormatAverage(td.val, rep.GradingScale),
		})
	}
	var subjRows []wrappedSVGSubjectRow
	for i, s := range rep.Subjects {
		y := subjTop + i*subjRowH
		ratio := domain.ScaleNormRatio(s.Average, rep.GradingScale)
		bw := max(4, int(ratio*float64(subjBarMaxW)))
		subjRows = append(subjRows, wrappedSVGSubjectRow{
			Label:     truncateRunes(s.Subject, 20),
			FullName:  s.Subject,
			Y:         y,
			TextY:     y + 15,
			BarY:      y + 3,
			BarW:      bw,
			Color:     tierHexColor(s.Tier),
			ValueText: fmt.Sprintf("%s (%s)", domain.FormatAverage(s.Average, rep.GradingScale), domain.FormatGradeValue(s.PeriodGrade100, rep.GradingScale)),
		})
	}

	// Build Distribution SVG.
	var distRows []wrappedSVGBucketRow
	distTotal := 0
	for _, bk := range rep.Buckets {
		distTotal += bk.Count
	}
	if distTotal > 0 {
		for i, bk := range rep.Buckets {
			y := 12 + i*26
			pct := (bk.Count * 100) / distTotal
			bw := (bk.Count * 200) / distTotal
			if bk.Count > 0 && bw < 4 {
				bw = 4
			}
			distRows = append(distRows, wrappedSVGBucketRow{
				Label:  bk.Label,
				Y:      y,
				TextY:  y + 12,
				BarY:   y,
				BarW:   bw,
				Color:  tierHexColor(bk.Tier),
				Count:  bk.Count,
				PctTxt: fmt.Sprintf("%d%%", pct),
			})
		}
	}
	distHeight := 16 + len(distRows)*26 + 8

	// Build Focus by Weekday SVG (7 days Mon..Sun using tr.Nav.CalWeekdays).
	maxWD := 0
	for _, m := range rep.FocusByWeekday {
		if m > maxWD {
			maxWD = m
		}
	}
	hasFocusActivity := maxWD > 0
	var wdCols []wrappedSVGWeekdayCol
	for i := range 7 {
		m := rep.FocusByWeekday[i]
		x := 20 + i*47
		barH := 0
		if maxWD > 0 && m > 0 {
			barH = max(6, (m*110)/maxWD)
		}
		barY := 152 - barH
		color := "#cbd5e1"
		if m > 0 {
			color = "#2563eb"
			if rep.HasBestWeekday && i == rep.BestWeekday {
				color = "#059669"
			}
		}
		valTxt := ""
		if m > 0 {
			if m >= 60 {
				valTxt = fmt.Sprintf("%.1fh", float64(m)/60.0)
			} else {
				valTxt = fmt.Sprintf("%dm", m)
			}
		}
		wdLbl := tr.Nav.CalWeekdays[i%len(tr.Nav.CalWeekdays)]
		wdCols = append(wdCols, wrappedSVGWeekdayCol{
			Label:   wdLbl,
			X:       x,
			LabelX:  x + 17,
			BarY:    barY,
			BarH:    barH,
			ValY:    barY - 5,
			ValTxt:  valTxt,
			Color:   color,
			Minutes: m,
		})
	}

	lang := "en"
	if ru {
		lang = "ru"
	}
	data := wrappedTemplateData{
		Lang:             lang,
		Title:            title,
		Subtitle:         subtitle,
		BadgeText:        badgeText,
		ArchetypeTitle:   archTitle,
		ArchetypeDesc:    archDesc,
		FrozenBanner:     frozenBanner,
		PeriodLabel:      periodLabel,
		ScaleLabel:       rep.GradingScale,
		OverallLabel:     overallLabel,
		OverallValue:     overallVal,
		CreditGPALabel:   creditGPALabel,
		CreditGPAValue:   creditVal,
		HasCreditGPA:     hasCredit,
		FocusLabel:       focusLabel,
		FocusValue:       tr.FormatDuration(rep.TotalFocusMin),
		StreakLabel:      streakLabel,
		StreakValue:      streakVal,
		HWLabel:          hwLabel,
		HWValue:          hwVal,
		BestSubjLabel:    bestSubjLabel,
		BestSubjValue:    bestSubjVal,
		BreakthroughLbl:  breakthroughLbl,
		BreakthroughVal:  breakthroughVal,
		HasBreakthrough:  rep.HasBreakthrough,
		PeakLabel:        peakLabel,
		PeakValue:        peakVal,
		MocksLabel:       mocksLabel,
		MocksValue:       mocksVal,
		ReviewLabel:      reviewLabel,
		ReviewValue:      reviewVal,
		AttendanceLabel:  attLabel,
		AttendanceValue:  attVal,
		GoalLabel:        goalLabel,
		GoalValue:        goalVal,
		HasGoal:          hasGoal,
		FooterText:       footerText,
		SubjectsTitle:    subjectsTitle,
		DistTitle:        distTitle,
		WeekdayTitle:     weekdayTitle,
		NoDataText:       noDataText,
		SubjectHeight:    subjHeight,
		SubjectBarX:      subjBarX,
		SubjectBarMaxW:   subjBarMaxW,
		SubjectBotY:      subjBotY,
		SubjectRows:      subjRows,
		SubjectThresh:    threshRows,
		DistHeight:       distHeight,
		DistRows:         distRows,
		WeekdayCols:      wdCols,
		HasFocusActivity: hasFocusActivity,
	}

	var buf bytes.Buffer
	if err := wrappedHTMLTmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// BuildWrappedMarkdownBytes renders a shareable Markdown summary of an Academic Wrapped report.
func BuildWrappedMarkdownBytes(rep domain.WrappedReport, tr i18n.Catalog) []byte {
	ru := tr.LangCode == i18n.LangRU
	periodLabel := tr.PeriodLabel(rep.Period, rep.PeriodMode)
	archTitle, archDesc := WrappedArchetypeText(rep.Archetype, tr)

	var b strings.Builder
	if ru {
		fmt.Fprintf(&b, "# Итоги %s (%s) — %s\n\n", rep.AcademicYear, periodLabel, rep.Owner)
		fmt.Fprintf(&b, "> **%s** — %s\n\n", archTitle, archDesc)
		if rep.IsFrozen {
			b.WriteString("_Замороженный период: шкала и пороги взяты из архивного снимка._\n\n")
		}
		if rep.TotalGrades > 0 {
			fmt.Fprintf(&b, "- **Средний балл:** %s (оценок: %d, шкала %s)\n", domain.FormatAverage(rep.OverallAvg, rep.GradingScale), rep.TotalGrades, rep.GradingScale)
		}
		if rep.CreditGPA != nil && rep.CreditGPA.Valid {
			fmt.Fprintf(&b, "- **Кредитный GPA:** %s\n", domain.FormatAverage(rep.CreditGPA.Avg, rep.GradingScale))
		}
		fmt.Fprintf(&b, "- **Фокус:** %s (%d сесс., лучшая серия: %d дн.)\n", tr.FormatDuration(rep.TotalFocusMin), rep.TotalSessions, rep.LongestStreakDays)
		fmt.Fprintf(&b, "- **Домашние задания:** %d/%d (%d%%)\n", rep.DoneHW, rep.TotalHW, rep.HWCompletionPct)
		if rep.BestSubject != "" {
			fmt.Fprintf(&b, "- **Лучший предмет:** %s (%s)\n", rep.BestSubject, domain.FormatAverage(rep.BestSubjectAvg, rep.GradingScale))
		}
		if rep.HasBreakthrough {
			fmt.Fprintf(&b, "- **Прорыв периода:** %s (+%.2f)\n", rep.BreakthroughSubject, rep.BreakthroughDelta)
		}
		if rep.HasBestWeekday {
			wd := tr.Nav.CalWeekdays[rep.BestWeekday%len(tr.Nav.CalWeekdays)]
			fmt.Fprintf(&b, "- **Самый продуктивный день:** %s (%s)\n", wd, tr.FormatDuration(rep.BestWeekdayMin))
		}
		if rep.HasPeakHour {
			fmt.Fprintf(&b, "- **Пиковый час:** %02d:00\n", rep.PeakHour)
		}
		if rep.MocksCount > 0 {
			fmt.Fprintf(&b, "- **Пробники:** %d", rep.MocksCount)
			if rep.HasMockGain {
				fmt.Fprintf(&b, " (прирост %+d)", rep.MockGain)
			}
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "- **Карточки SM-2:** %d освоено из %d (повторялись: %d)\n", rep.ReviewCardsMastered, rep.ReviewCardsTotal, rep.ReviewCardsReviewed)
		if rep.FocusWeeklyGoalMin > 0 {
			fmt.Fprintf(&b, "- **Недельная цель фокуса:** %s\n", tr.FormatDuration(rep.FocusWeeklyGoalMin))
		}
	} else {
		fmt.Fprintf(&b, "# %s Wrapped (%s) — %s\n\n", rep.AcademicYear, periodLabel, rep.Owner)
		fmt.Fprintf(&b, "> **%s** — %s\n\n", archTitle, archDesc)
		if rep.IsFrozen {
			b.WriteString("_Frozen period: rendered using the archived snapshot scale and thresholds._\n\n")
		}
		if rep.TotalGrades > 0 {
			fmt.Fprintf(&b, "- **Overall Average:** %s (%d grades, scale %s)\n", domain.FormatAverage(rep.OverallAvg, rep.GradingScale), rep.TotalGrades, rep.GradingScale)
		}
		if rep.CreditGPA != nil && rep.CreditGPA.Valid {
			fmt.Fprintf(&b, "- **Credit GPA:** %s\n", domain.FormatAverage(rep.CreditGPA.Avg, rep.GradingScale))
		}
		fmt.Fprintf(&b, "- **Focus:** %s (%d sessions, longest streak: %d d)\n", tr.FormatDuration(rep.TotalFocusMin), rep.TotalSessions, rep.LongestStreakDays)
		fmt.Fprintf(&b, "- **Homework:** %d/%d (%d%%)\n", rep.DoneHW, rep.TotalHW, rep.HWCompletionPct)
		if rep.BestSubject != "" {
			fmt.Fprintf(&b, "- **Top Subject:** %s (%s)\n", rep.BestSubject, domain.FormatAverage(rep.BestSubjectAvg, rep.GradingScale))
		}
		if rep.HasBreakthrough {
			fmt.Fprintf(&b, "- **Breakthrough:** %s (+%.2f)\n", rep.BreakthroughSubject, rep.BreakthroughDelta)
		}
		if rep.HasBestWeekday {
			wd := tr.Nav.CalWeekdays[rep.BestWeekday%len(tr.Nav.CalWeekdays)]
			fmt.Fprintf(&b, "- **Most Productive Day:** %s (%s)\n", wd, tr.FormatDuration(rep.BestWeekdayMin))
		}
		if rep.HasPeakHour {
			fmt.Fprintf(&b, "- **Peak Hour:** %02d:00\n", rep.PeakHour)
		}
		if rep.MocksCount > 0 {
			fmt.Fprintf(&b, "- **Mock Exams:** %d", rep.MocksCount)
			if rep.HasMockGain {
				fmt.Fprintf(&b, " (gain %+d)", rep.MockGain)
			}
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "- **SM-2 Cards:** %d mastered / %d total (%d reviewed)\n", rep.ReviewCardsMastered, rep.ReviewCardsTotal, rep.ReviewCardsReviewed)
		if rep.FocusWeeklyGoalMin > 0 {
			fmt.Fprintf(&b, "- **Weekly Focus Goal:** %s\n", tr.FormatDuration(rep.FocusWeeklyGoalMin))
		}
	}

	if len(rep.Subjects) > 0 {
		b.WriteByte('\n')
		if ru {
			b.WriteString("## Предметы\n\n")
		} else {
			b.WriteString("## Subjects\n\n")
		}
		for _, s := range rep.Subjects {
			fmt.Fprintf(&b, "- **%s**: %s (%d)\n", s.Subject, domain.FormatAverage(s.Average, rep.GradingScale), s.Count)
		}
	}
	return []byte(strings.TrimSpace(b.String()) + "\n")
}
