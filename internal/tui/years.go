package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

func (m Model) yearsMaxRows() int {
	return max(5, min(10, m.height-18))
}

func (m Model) yearsFirstRowY() int {
	// contentStartY + Modal border(1) + pad(1) + title(1) + header(1) + blank(1) = +5.
	return m.contentStartY() + 5
}

func (m Model) openYearsModal() (tea.Model, tea.Cmd) {
	summaries := m.cachedYearSummaries()
	m.yearCursor = 0
	for i, ys := range summaries {
		if ys.Active {
			m.yearCursor = i
			break
		}
	}
	m.mode = modeYears
	return m, nil
}

func (m Model) openAddYearModal() (tea.Model, tea.Cmd) {
	m.mode = modeAddYear
	m.focusIndex = 0
	ti := newTextInput(m.tr.PhNewYear, 20, m.inputWidth(), m.theme.IsDark)
	ti.SetValue(domain.DefaultAcademicYear(m.now().AddDate(1, 0, 0)))
	cmd := ti.Focus()
	m.inputs = []textinput.Model{ti}
	return m, cmd
}

func (m *Model) activateAcademicYear(year string) {
	if year == "" || year == m.diary.ActiveYear() {
		return
	}
	m.commitMutation(func() {
		m.diary.SetActiveYear(year)
		m.periodFilter = 0
	}, fmt.Sprintf(m.tr.StatusYearSwitched, year))
}

func (m *Model) cyclePeriodMode() {
	next := domain.NextPeriodMode(m.diary.Settings.PeriodMode)
	maxP := domain.PeriodCount(next)
	m.commitMutation(func() {
		m.diary.Settings.PeriodMode = next
		if m.periodFilter > maxP {
			m.periodFilter = 0
		}
	}, fmt.Sprintf(m.tr.StatusPeriodModeSet, m.tr.PeriodModeLabel(next)))
}

func (m Model) updateYears(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	summaries := m.cachedYearSummaries()

	switch msg.String() {
	case "esc", "q", "Y":
		m.mode = modeNormal

	case "up", "k":
		if m.yearCursor > 0 {
			m.yearCursor--
		}

	case "down", "j":
		if m.yearCursor < len(summaries)-1 {
			m.yearCursor++
		}

	case "enter":
		if len(summaries) > 0 && m.yearCursor < len(summaries) {
			m.activateAcademicYear(summaries[m.yearCursor].Year)
			m.mode = modeNormal
		}

	case "a":
		return m.openAddYearModal()

	case "p":
		m.cyclePeriodMode()
	}

	return m, nil
}

func (m Model) renderYears() string {
	summaries := m.cachedYearSummaries()
	scale := m.diary.Settings.GradingScale

	boxW := m.boxWidth(86)
	innerW := max(24, boxW-6)

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(m.tr.ModalYears))
	b.WriteByte('\n')
	header := fmt.Sprintf(
		m.tr.YearsHeaderFmt,
		m.diary.ActiveYear(),
		m.tr.PeriodModeLabel(m.diary.Settings.PeriodMode),
		m.tr.GradingScaleLabel(scale),
	)
	b.WriteString(m.theme.Muted.Render(truncate(header, innerW)))
	b.WriteString("\n\n")

	if len(summaries) == 0 {
		return m.theme.Modal.Width(boxW).Render(strings.TrimRight(b.String(), "\n"))
	}

	if m.yearCursor >= len(summaries) {
		m.yearCursor = len(summaries) - 1
	}

	start, end := visibleWindow(len(summaries), m.yearCursor, m.yearsMaxRows())
	metaW := max(18, innerW-20)

	for i := start; i < end; i++ {
		ys := summaries[i]
		sel := i == m.yearCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		mark := "  "
		markStyle := m.theme.Muted
		if ys.Active {
			mark = "★ "
			markStyle = m.theme.StatusOK
		}
		avgStr := "—"
		if ys.GradeCount > 0 {
			avgStr = domain.FormatAverage(ys.OverallAvg, scale)
		}
		meta := fmt.Sprintf(
			m.tr.YearRowMetaFmt,
			avgStr, ys.GradeCount, ys.RemarkCount, ys.AttendanceCount, ys.FrozenPeriods,
		)
		tierStyle := m.theme.Muted
		if ys.GradeCount > 0 {
			tierStyle = m.theme.TierStyle(ys.OverallTier)
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(3, sel, &markStyle).Render(mark),
			m.theme.Cell(13, sel, nil).Render(ys.Year),
			m.theme.Cell(metaW, sel, &tierStyle).Render(truncate(meta, max(10, metaW-1))),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	if end < len(summaries) || start > 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ShowingRange, start+1, end, len(summaries))))
	}

	return m.theme.Modal.Width(boxW).Render(strings.TrimRight(b.String(), "\n"))
}
