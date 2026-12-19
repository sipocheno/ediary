package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func (m Model) subtasksMaxRows() int {
	return max(5, min(12, m.height-18))
}

func (m Model) subtasksFirstRowY() int {
	// contentStartY + Modal border(1) + pad(1) + title(1) + header(1) + blank(1) = +5.
	return m.contentStartY() + 5
}

func (m Model) openSubtasksModal(hwID int) (tea.Model, tea.Cmd) {
	if _, ok := m.diary.GetHomeworkByID(hwID); !ok {
		return m, nil
	}
	m.subtaskHWID = hwID
	m.subtaskCursor = 0
	m.mode = modeSubtasks
	return m, nil
}

func (m Model) openAddSubtaskModal() (tea.Model, tea.Cmd) {
	m.mode = modeAddSubtask
	m.focusIndex = 0
	ti := newTextInput(m.tr.PhSubtaskTitle, 100, m.inputWidth(), m.theme.IsDark)
	cmd := ti.Focus()
	m.inputs = []textinput.Model{ti}
	return m, cmd
}

func (m Model) updateSubtasks(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	hw, ok := m.diary.GetHomeworkByID(m.subtaskHWID)
	if !ok {
		m.mode = modeNormal
		return m, nil
	}

	switch msg.String() {
	case "esc", "q", "s":
		m.mode = modeNormal

	case "up", "k":
		if m.subtaskCursor > 0 {
			m.subtaskCursor--
		}

	case "down", "j":
		if m.subtaskCursor < len(hw.Subtasks)-1 {
			m.subtaskCursor++
		}

	case "space", " ", "enter":
		if len(hw.Subtasks) > 0 && m.subtaskCursor < len(hw.Subtasks) {
			subID := hw.Subtasks[m.subtaskCursor].ID
			hwID := hw.ID
			m.commitMutation(func() {
				m.diary.ToggleSubtask(hwID, subID)
			}, m.tr.StatusSubtaskToggled)
		}

	case "a":
		return m.openAddSubtaskModal()

	case "d", "delete":
		if len(hw.Subtasks) > 0 && m.subtaskCursor < len(hw.Subtasks) {
			subID := hw.Subtasks[m.subtaskCursor].ID
			hwID := hw.ID
			m.commitMutation(func() {
				m.diary.DeleteSubtask(hwID, subID)
			}, m.tr.StatusSubtaskDeleted)
		}
	}

	return m, nil
}

func (m Model) renderSubtasks() string {
	hw, ok := m.diary.GetHomeworkByID(m.subtaskHWID)
	if !ok {
		return ""
	}
	done, total := hw.SubtaskProgress()

	boxW := m.boxWidth(82)
	innerW := max(24, boxW-6)

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(m.tr.ModalSubtasks))
	b.WriteByte('\n')
	header := fmt.Sprintf(m.tr.SubtasksHeaderFmt, hw.Subject, hw.Task, done, total)
	b.WriteString(m.theme.Muted.Render(truncate(header, innerW)))
	b.WriteString("\n\n")

	if total == 0 {
		b.WriteString(m.theme.Muted.Render(truncate(m.tr.SubtasksEmpty, innerW)))
		return m.theme.Modal.Width(boxW).Render(b.String())
	}

	if m.subtaskCursor >= total {
		m.subtaskCursor = total - 1
	}

	start, end := visibleWindow(total, m.subtaskCursor, m.subtasksMaxRows())
	titleW := max(14, innerW-8)

	for i := start; i < end; i++ {
		st := hw.Subtasks[i]
		sel := i == m.subtaskCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		box := "[ ]"
		boxStyle := m.theme.RowNormal
		var textAccent *lipgloss.Style
		if st.Done {
			box = "[✓]"
			boxStyle = m.theme.StatusOK
			if !sel {
				mu := m.theme.Muted
				textAccent = &mu
			}
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, textAccent).Render(prefix),
			m.theme.Cell(5, sel, &boxStyle).Render(box),
			m.theme.Cell(titleW, sel, textAccent).Render(truncate(st.Title, max(6, titleW-1))),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	if end < total || start > 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ShowingRange, start+1, end, total)))
	}

	return m.theme.Modal.Width(boxW).Render(strings.TrimRight(b.String(), "\n"))
}
