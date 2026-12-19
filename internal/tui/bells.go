package tui

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

func (m Model) bellsMaxRows() int {
	return max(5, min(12, m.height-18))
}

func (m Model) bellsFirstRowY() int {
	// contentStartY + Modal border(1) + pad(1) + title(1) + header(1) + blank(1) = +5.
	return m.contentStartY() + 5
}

func (m Model) openBellsModal() (tea.Model, tea.Cmd) {
	m.bellCursor = 0
	m.mode = modeBells
	return m, nil
}

func (m Model) openBellFormModal(existing *domain.BellSlot) (tea.Model, tea.Cmd) {
	m.focusIndex = 0
	w, dark := m.inputWidth(), m.theme.IsDark

	numIn := newTextInput(m.tr.PhBellNum, 2, w, dark)
	startIn := newTextInput(m.tr.PhStartTime, 5, w, dark)
	endIn := newTextInput(m.tr.PhBellEnd, 5, w, dark)

	if existing != nil {
		m.mode = modeEditBell
		m.editBellNum = existing.LessonNumber
		numIn.SetValue(strconv.Itoa(existing.LessonNumber))
		startIn.SetValue(existing.StartTime)
		endIn.SetValue(existing.EndTime)
	} else {
		m.mode = modeAddBell
		m.editBellNum = 0
		nextNum := 1
		if n := len(m.diary.BellSchedule); n > 0 {
			nextNum = min(20, m.diary.BellSchedule[n-1].LessonNumber+1)
		}
		numIn.SetValue(strconv.Itoa(nextNum))
		startIn.SetValue("08:30")
		endIn.SetValue("09:15")
	}

	cmd := numIn.Focus()
	m.inputs = []textinput.Model{numIn, startIn, endIn}
	return m, cmd
}

func (m Model) updateBells(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	bells := m.diary.BellSchedule

	switch msg.String() {
	case "esc", "q", "g":
		m.mode = modeNormal

	case "up", "k":
		if m.bellCursor > 0 {
			m.bellCursor--
		}

	case "down", "j":
		if m.bellCursor < len(bells)-1 {
			m.bellCursor++
		}

	case "a":
		return m.openBellFormModal(nil)

	case "r", "enter":
		if len(bells) > 0 && m.bellCursor < len(bells) {
			slot := bells[m.bellCursor]
			return m.openBellFormModal(&slot)
		}

	case "d", "delete":
		if len(bells) > 0 && m.bellCursor < len(bells) {
			num := bells[m.bellCursor].LessonNumber
			m.commitMutation(func() {
				m.diary.DeleteBellSlot(num)
			}, m.tr.StatusBellDeleted)
		}

	case "R":
		m.commitMutation(func() {
			m.diary.ResetBellSchedule()
		}, m.tr.StatusBellsReset)
		m.bellCursor = 0
	}

	return m, nil
}

func (m Model) renderBells() string {
	bells := m.diary.BellSchedule
	boxW := m.boxWidth(76)
	innerW := max(24, boxW-6)

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(m.tr.ModalBells))
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.BellsHeaderFmt, m.diary.Settings.LessonDurationMin), innerW)))
	b.WriteString("\n\n")

	if len(bells) == 0 {
		b.WriteString(m.theme.Muted.Render(truncate(m.tr.BellsEmpty, innerW)))
		return m.theme.Modal.Width(boxW).Render(b.String())
	}

	if m.bellCursor >= len(bells) {
		m.bellCursor = len(bells) - 1
	}

	start, end := visibleWindow(len(bells), m.bellCursor, m.bellsMaxRows())
	for i := start; i < end; i++ {
		slot := bells[i]
		sel := i == m.bellCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		numStyle := m.theme.QuarterBadge
		timeRange := fmt.Sprintf("%s – %s", slot.StartTime, slot.EndTime)
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(12, sel, &numStyle).Render(fmt.Sprintf("%s #%d", m.tr.ColBellNum, slot.LessonNumber)),
			m.theme.Cell(max(16, innerW-16), sel, nil).Render(timeRange),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	if end < len(bells) || start > 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ShowingRange, start+1, end, len(bells))))
	}

	return m.theme.Modal.Width(boxW).Render(strings.TrimRight(b.String(), "\n"))
}
