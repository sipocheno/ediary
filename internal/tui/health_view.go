package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

type healthOverlay struct {
	cursor int
}

func (m *Model) openHealthOverlay() tea.Cmd {
	m.openOverlay(&healthOverlay{})
	return nil
}

func (o *healthOverlay) Title(m Model) string {
	if m.diary.Settings.Language == i18n.LangRU {
		return "Индекс успеваемости и прогноз"
	}
	return "Academic Health & Forecast"
}

func (o *healthOverlay) effectiveGoals(m Model) (int, int) {
	return m.diary.Settings.FocusDailyGoalMin, m.diary.Settings.FocusWeeklyGoalMin
}

func (o *healthOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	daily, weekly := o.effectiveGoals(*m)
	h := m.diary.ComputeAcademicHealth(m.periodFilter, m.includeDrafts, daily, weekly, m.appCfg.AttendanceWarnThreshold, m.now())
	n := len(h.Forecasts)
	switch msg.String() {
	case "esc", "q":
		m.closeOverlay()
	case "up", "k":
		if o.cursor > 0 {
			o.cursor--
		}
	case "down", "j":
		if o.cursor < n-1 {
			o.cursor++
		}
	case "enter":
		if o.cursor >= 0 && o.cursor < n {
			subj := h.Forecasts[o.cursor].Subject
			m.closeOverlay()
			m.switchTab(tabStats)
			return m.openCalculatorForSubject(subj, false)
		}
	}
	return nil
}

func (o *healthOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd             { return nil }
func (o *healthOverlay) HandleClick(*Model, tea.MouseClickMsg) tea.Cmd { return nil }
func (o *healthOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	if msg.Button == tea.MouseWheelUp && o.cursor > 0 {
		o.cursor--
	} else if msg.Button == tea.MouseWheelDown {
		daily, weekly := o.effectiveGoals(*m)
		h := m.diary.ComputeAcademicHealth(m.periodFilter, m.includeDrafts, daily, weekly, m.appCfg.AttendanceWarnThreshold, m.now())
		if o.cursor < len(h.Forecasts)-1 {
			o.cursor++
		}
	}
	return nil
}
func (o *healthOverlay) SyncTheme(*Model) {}
func (o *healthOverlay) Resize(*Model)    {}
func (o *healthOverlay) Footer(m Model) string {
	if m.diary.Settings.Language == i18n.LangRU {
		return "j/k выбор • Enter калькулятор • Esc закрыть"
	}
	return "j/k move • Enter open What-If • Esc close"
}

func tuiBar(pct, width int) string {
	width = max(4, width)
	pct = max(0, min(100, pct))
	filled := (pct*width + 50) / 100
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

func (o *healthOverlay) View(m Model) string {
	now := m.now()
	daily, weekly := o.effectiveGoals(m)
	h := m.diary.ComputeAcademicHealth(m.periodFilter, m.includeDrafts, daily, weekly, m.appCfg.AttendanceWarnThreshold, now)
	ins := m.diary.ComputeStudyInsights(now, m.periodFilter, m.includeDrafts)
	ru := m.diary.Settings.Language == i18n.LangRU

	boxW := m.boxWidth(84)
	innerW := max(32, boxW-6)

	scoreTier := 3
	if h.Score < 50 {
		scoreTier = 0
	} else if h.Score < 70 {
		scoreTier = 1
	} else if h.Score < 85 {
		scoreTier = 2
	}

	header := m.theme.SectionTitle.Render(truncate(o.Title(m), innerW-16)) +
		"  " + m.theme.TierStyle(scoreTier).Render(fmt.Sprintf("%d/100 (%s)", h.Score, h.Grade))

	var body strings.Builder
	barW := max(8, min(20, innerW-24))
	type barRow struct {
		lbl  string
		val  int
		maxV int
	}
	rows := []barRow{
		{"GPA", h.GPAScore, 35},
		{"HW", h.HWScore, 25},
		{"Focus", h.FocusScore, 20},
		{"Attend.", h.AttendanceScore, 10},
		{"Reviews", h.ReviewScore, 10},
	}
	if ru {
		rows = []barRow{
			{"Баллы", h.GPAScore, 35},
			{"ДЗ", h.HWScore, 25},
			{"Фокус", h.FocusScore, 20},
			{"Пропуски", h.AttendanceScore, 10},
			{"Повтор", h.ReviewScore, 10},
		}
	}
	for _, r := range rows {
		pct := (r.val * 100) / max(1, r.maxV)
		lbl := lipgloss.NewStyle().Width(9).Render(r.lbl)
		line := fmt.Sprintf("%s %s %2d/%-2d", lbl, tuiBar(pct, barW), r.val, r.maxV)
		body.WriteString(truncate(line, innerW))
		body.WriteByte('\n')
	}

	if ins.HasData {
		peak := "—"
		if ins.HasPeakHour {
			peak = fmt.Sprintf("%02d:00", ins.PeakHour)
		}
		dayLbl := "—"
		if ins.HasBestWeekday {
			dayLbl = m.tr.Nav.CalWeekdays[ins.BestWeekday]
		}
		info := fmt.Sprintf("Peak %s  •  Best %s  •  Avg %s", peak, dayLbl, m.tr.FormatDuration(ins.AvgSessionMin))
		if ru {
			info = fmt.Sprintf("Пик %s  •  Лучший день %s  •  Ср. %s", peak, dayLbl, m.tr.FormatDuration(ins.AvgSessionMin))
		}
		body.WriteByte('\n')
		body.WriteString(m.theme.Muted.Render(truncate(info, innerW)))
		body.WriteByte('\n')
		if ins.Calibration != nil && ins.Calibration.HasData {
			calTxt := fmt.Sprintf("Time calibration: %.2f× (%d samples, %s)", ins.Calibration.OverallRatio, ins.Calibration.Samples, ins.Calibration.Recommendation)
			if ru {
				calTxt = fmt.Sprintf("Калибровка времени: %.2f× (выборка: %d, %s)", ins.Calibration.OverallRatio, ins.Calibration.Samples, ins.Calibration.Recommendation)
			}
			body.WriteString(m.theme.Muted.Render(truncate(calTxt, innerW)))
			body.WriteByte('\n')
		}
	}

	body.WriteByte('\n')
	if len(h.Forecasts) == 0 {
		empty := "No grades yet for forecasting"
		if ru {
			empty = "Пока нет оценок для прогноза"
		}
		body.WriteString(m.theme.Muted.Render(empty))
	} else {
		maxRows := max(4, min(10, m.height-18))
		cur := max(0, min(len(h.Forecasts)-1, o.cursor))
		start, end := visibleWindow(len(h.Forecasts), cur, maxRows)
		subjW := max(12, innerW-30)
		for i := start; i < end; i++ {
			fc := h.Forecasts[i]
			sel := i == cur
			prefix := "  "
			if sel {
				prefix = "▸ "
			}
			arrow := "→"
			if fc.Trend == "up" {
				arrow = "↑"
			} else if fc.Trend == "down" {
				arrow = "↓"
			}
			riskLbl := strings.ReplaceAll(fc.Risk, "_", " ")
			if ru {
				switch fc.Risk {
				case "strong":
					riskLbl = "отлично"
				case "on_track":
					riskLbl = "в норме"
				case "borderline":
					riskLbl = "на грани"
				case "at_risk":
					riskLbl = "риск"
				}
			}
			subjCell := lipgloss.NewStyle().Width(subjW).Render(truncate(fc.Subject, subjW))
			line := fmt.Sprintf("%s%s  %s→%s  %s  %s",
				prefix,
				subjCell,
				domain.FormatAverage(fc.CurrentAvg, h.GradingScale),
				domain.FormatAverage(fc.ProjectedAvg, h.GradingScale),
				arrow,
				riskLbl,
			)
			st := m.theme.TierStyle(fc.Tier)
			if sel {
				st = st.Bold(true).Underline(true)
			}
			body.WriteString(st.Render(lipgloss.NewStyle().MaxWidth(innerW).Render(line)))
			if i+1 < end {
				body.WriteByte('\n')
			}
		}
	}

	hint := "j/k move • Enter open What-If • Esc close"
	if ru {
		hint = "j/k выбор • Enter калькулятор • Esc закрыть"
	}
	footer := m.theme.Muted.Render(truncate(hint, innerW))
	return m.renderOverlayFrame(boxW, header, body.String()+"\n\n"+footer)
}
