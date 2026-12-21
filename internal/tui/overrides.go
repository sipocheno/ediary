package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

type overridesOverlay struct {
	cursor int
}

func (m *Model) openOverridesOverlay() tea.Cmd {
	m.openOverlay(&overridesOverlay{})
	return nil
}

func (o *overridesOverlay) maxRows(m Model) int {
	return max(5, min(12, m.height-18))
}

func (o *overridesOverlay) headerBlock(m Model, innerW int) string {
	return m.theme.SectionTitle.Render(truncate(m.tr.Schedule.ModalOverrides, innerW)) + "\n" +
		m.theme.Muted.Render(truncate(m.tr.Schedule.OverridesHeader, innerW))
}

func (o *overridesOverlay) firstRowY(m Model) int {
	innerW := max(24, m.boxWidth(88)-6)
	return m.overlayBodyStartY(o.headerBlock(m, innerW))
}

func (o *overridesOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	ovs := m.diary.OverridesForActiveYear()
	if len(ovs) > 0 && o.cursor >= len(ovs) {
		o.cursor = len(ovs) - 1
	}

	switch msg.String() {
	case "esc", "q", "O":
		m.closeOverlay()
	case "up", "k":
		if o.cursor > 0 {
			o.cursor--
		}
	case "down", "j":
		if o.cursor < len(ovs)-1 {
			o.cursor++
		}
	case "a":
		return m.openScheduleOverrideFormEx(nil, true)
	case "d", "delete":
		if len(ovs) > 0 {
			id := ovs[o.cursor].ID
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.DeleteScheduleOverrideByID(id, m.now()) {
					return "", errRecordNotFound
				}
				return m.tr.Schedule.StatusOvDeleted, nil
			})
			if o.cursor > 0 && o.cursor >= len(m.diary.OverridesForActiveYear()) {
				o.cursor--
			}
		}
	}
	return nil
}

func (o *overridesOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *overridesOverlay) SyncTheme(*Model)                  {}
func (o *overridesOverlay) Footer(m Model) string             { return m.tr.Schedule.FooterOverrides }

func (o *overridesOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	ovs := m.diary.OverridesForActiveYear()
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < len(ovs)-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *overridesOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	ovs := m.diary.OverridesForActiveYear()
	start, end := visibleWindow(len(ovs), o.cursor, o.maxRows(*m))
	relRow := msg.Y - o.firstRowY(*m)
	if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
		o.cursor = idx
	}
	return nil
}

func (o *overridesOverlay) View(m Model) string {
	ovs := m.diary.OverridesForActiveYear()
	boxW := m.boxWidth(88)
	innerW := max(24, boxW-6)
	header := o.headerBlock(m, innerW)

	if len(ovs) == 0 {
		return m.renderOverlayFrame(boxW, header, m.theme.Muted.Render(truncate(m.tr.Schedule.OverridesEmpty, innerW)))
	}

	cur := max(0, min(len(ovs)-1, o.cursor))
	start, end := visibleWindow(len(ovs), cur, o.maxRows(m))

	var body strings.Builder
	for i := start; i < end; i++ {
		ov := ovs[i]
		sel := i == cur
		prefix := "  "
		if sel {
			prefix = "▸ "
		}

		tag := m.tr.Schedule.OverrideTag
		tagStyle := m.theme.Soon
		if ov.Canceled {
			tag = m.tr.Schedule.CanceledTag
			tagStyle = m.theme.Urgent
		}

		subj := ov.Subject
		startT := ov.StartTime
		if ov.LessonID > 0 {
			if base, ok := m.diary.GetLessonByID(ov.LessonID); ok {
				if subj == "" {
					subj = base.Subject
				}
				if startT == "" {
					startT = base.StartTime
				}
			}
		}

		var desc strings.Builder
		if startT != "" {
			desc.WriteString(startT + " ")
		}
		desc.WriteString(subj)
		if ov.Room != "" {
			fmt.Fprintf(&desc, " (%s %s)", m.tr.Dash.RoomShort, ov.Room)
		}
		if ov.Notes != "" {
			desc.WriteString(" — " + ov.Notes)
		}

		descW := max(12, innerW-2-11-12)
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(11, sel, nil).Render(ov.Date),
			m.theme.Cell(12, sel, &tagStyle).Render(truncate(tag, 11)),
			m.theme.Cell(descW, sel, nil).Render(truncate(desc.String(), max(6, descW-1))),
		)
		body.WriteString(row)
		body.WriteByte('\n')
	}

	if end < len(ovs) || start > 0 {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(ovs))))
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}
