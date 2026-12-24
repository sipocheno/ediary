package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

type subtasksOverlay struct {
	hwID   int
	cursor int
}

func (m *Model) openSubtasksOverlay(hwID, selectIdx int) tea.Cmd {
	hw, ok := m.diary.GetHomeworkByID(hwID)
	if !ok {
		return nil
	}
	cur := 0
	if len(hw.Subtasks) > 0 {
		cur = max(0, min(len(hw.Subtasks)-1, selectIdx))
	}
	m.openOverlay(&subtasksOverlay{hwID: hwID, cursor: cur})
	return nil
}

func (o *subtasksOverlay) maxRows(m Model) int {
	return max(5, min(12, m.height-18))
}

func (o *subtasksOverlay) headerBlock(m Model, hw domain.Homework, innerW int) string {
	done, total := hw.SubtaskProgress()
	sub := fmt.Sprintf(m.tr.Homework.SubtasksHeaderFmt, hw.Subject, hw.Task, done, total)
	return m.theme.SectionTitle.Render(m.tr.Homework.ModalSubtasks) + "\n" +
		m.theme.Muted.Render(truncate(sub, innerW))
}

func (o *subtasksOverlay) firstRowY(m Model) int {
	hw, ok := m.diary.GetHomeworkByID(o.hwID)
	if !ok {
		return m.contentStartY() + 2
	}
	innerW := max(24, m.boxWidth(82)-6)
	return m.overlayBodyStartY(o.headerBlock(m, hw, innerW))
}

func (m *Model) openSubtaskForm(hwID int, existing *domain.Subtask, returnIdx int) tea.Cmd {
	ru := m.diary.Settings.Language == "ru"
	ti := newTextInput(m.tr.Homework.PhSubtaskTitle, 100, m.inputWidth(), m.theme.IsDark)
	dueLbl := "Milestone due date (optional YYYY-MM-DD):"
	estLbl := "Estimated minutes (optional 0-1440):"
	if ru {
		dueLbl = "Дедлайн вехи (необяз. ГГГГ-ММ-ДД):"
		estLbl = "Оценка минут (необяз. 0-1440):"
	}
	di := newTextInput("YYYY-MM-DD", 10, m.inputWidth(), m.theme.IsDark)
	ei := newTextInput("0", 4, m.inputWidth(), m.theme.IsDark)
	title := m.tr.Homework.ModalAddSubtask
	editSubID := 0
	if existing != nil {
		title = m.tr.Homework.ModalEditSubtask
		editSubID = existing.ID
		ti.SetValue(existing.Title)
		ti.CursorEnd()
		di.SetValue(existing.DueDate)
		if existing.EstMinutes > 0 {
			ei.SetValue(fmt.Sprintf("%d", existing.EstMinutes))
		}
	}

	form := &formOverlay{
		title: title,
		fields: []formField{
			{id: "title", label: m.tr.Homework.LblSubtaskTitle, input: ti},
			{id: "due", label: dueLbl, input: di},
			{id: "est", label: estLbl, input: ei},
		},
		onCancel: func(m *Model) {
			if _, ok := m.diary.GetHomeworkByID(hwID); ok {
				m.openSubtasksOverlay(hwID, returnIdx)
			} else {
				m.closeOverlay()
			}
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			text := strings.TrimSpace(f.value("title"))
			if text == "" {
				m.setStatus(m.tr.Homework.ErrSubtaskEmpty, true)
				return f.focusByID("title")
			}
			dueStr := strings.TrimSpace(f.value("due"))
			estMin := 0
			if rawE := strings.TrimSpace(f.value("est")); rawE != "" {
				if _, err := fmt.Sscanf(rawE, "%d", &estMin); err != nil || estMin < 0 || estMin > 1440 {
					estMin = 0
				}
			}
			now := m.now()
			if editSubID > 0 {
				okSave := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.UpdateSubtask(hwID, editSubID, text, dueStr, estMin, now) {
						return "", errRecordNotFound
					}
					return m.tr.Homework.StatusSubtaskUpdated, nil
				})
				if !okSave {
					return nil
				}
				if _, ok := m.diary.GetHomeworkByID(hwID); !ok {
					m.closeOverlay()
					return nil
				}
				return m.openSubtasksOverlay(hwID, returnIdx)
			}
			okSave := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if _, ok := d.AddSubtaskWithMeta(hwID, text, dueStr, estMin, now); !ok {
					return "", errRecordNotFound
				}
				return m.tr.Homework.StatusSubtaskAdded, nil
			})
			if !okSave {
				return nil
			}
			hw, ok := m.diary.GetHomeworkByID(hwID)
			if !ok {
				m.closeOverlay()
				return nil
			}
			idx := 0
			if len(hw.Subtasks) > 0 {
				idx = len(hw.Subtasks) - 1
			}
			return m.openSubtasksOverlay(hwID, idx)
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (o *subtasksOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	hw, ok := m.diary.GetHomeworkByID(o.hwID)
	if !ok {
		m.closeOverlay()
		return nil
	}
	if len(hw.Subtasks) > 0 && o.cursor >= len(hw.Subtasks) {
		o.cursor = len(hw.Subtasks) - 1
	}

	switch msg.String() {
	case "esc", "q", "s":
		m.closeOverlay()
	case "up", "k":
		if o.cursor > 0 {
			o.cursor--
		}
	case "down", "j":
		if o.cursor < len(hw.Subtasks)-1 {
			o.cursor++
		}
	case "K", "shift+up":
		if len(hw.Subtasks) > 1 && o.cursor > 0 {
			subID := hw.Subtasks[o.cursor].ID
			if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.MoveSubtask(o.hwID, subID, -1, m.now()) {
					return "", errNoOpMutation
				}
				return m.tr.Homework.StatusSubtaskMoved, nil
			}) {
				o.cursor--
			} else if _, exists := m.diary.GetHomeworkByID(o.hwID); !exists {
				m.closeOverlay()
			}
		}
	case "J", "shift+down":
		if len(hw.Subtasks) > 1 && o.cursor < len(hw.Subtasks)-1 {
			subID := hw.Subtasks[o.cursor].ID
			if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.MoveSubtask(o.hwID, subID, 1, m.now()) {
					return "", errNoOpMutation
				}
				return m.tr.Homework.StatusSubtaskMoved, nil
			}) {
				o.cursor++
			} else if _, exists := m.diary.GetHomeworkByID(o.hwID); !exists {
				m.closeOverlay()
			}
		}
	case "space", " ", "enter":
		if len(hw.Subtasks) > 0 {
			subID := hw.Subtasks[o.cursor].ID
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.ToggleSubtask(o.hwID, subID, m.now()) {
					return "", errRecordNotFound
				}
				return m.tr.Homework.StatusSubtaskToggled, nil
			})
			if _, exists := m.diary.GetHomeworkByID(o.hwID); !exists {
				m.closeOverlay()
			}
		}
	case "a":
		return m.openSubtaskForm(o.hwID, nil, o.cursor)
	case "r":
		if len(hw.Subtasks) > 0 {
			st := hw.Subtasks[o.cursor]
			return m.openSubtaskForm(o.hwID, &st, o.cursor)
		}
	case "d", "delete":
		if len(hw.Subtasks) > 0 {
			subID := hw.Subtasks[o.cursor].ID
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.DeleteSubtask(o.hwID, subID, m.now()) {
					return "", errRecordNotFound
				}
				return m.tr.Homework.StatusSubtaskDeleted, nil
			})
			updated, exists := m.diary.GetHomeworkByID(o.hwID)
			if !exists {
				m.closeOverlay()
				return nil
			}
			if o.cursor >= len(updated.Subtasks) && o.cursor > 0 {
				o.cursor = len(updated.Subtasks) - 1
			}
		}
	}
	return nil
}

func (o *subtasksOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *subtasksOverlay) SyncTheme(*Model)                  {}
func (o *subtasksOverlay) Footer(m Model) string             { return m.tr.Homework.FooterSubtasks }

func (o *subtasksOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	hw, ok := m.diary.GetHomeworkByID(o.hwID)
	if !ok {
		return nil
	}
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < len(hw.Subtasks)-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *subtasksOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft && msg.Button != tea.MouseRight {
		return nil
	}
	hw, ok := m.diary.GetHomeworkByID(o.hwID)
	if !ok {
		m.closeOverlay()
		return nil
	}
	start, end := visibleWindow(len(hw.Subtasks), o.cursor, o.maxRows(*m))
	relRow := msg.Y - o.firstRowY(*m)
	if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
		alreadySel := o.cursor == idx
		o.cursor = idx
		if alreadySel || msg.Button == tea.MouseRight {
			subID := hw.Subtasks[idx].ID
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.ToggleSubtask(o.hwID, subID, m.now()) {
					return "", errRecordNotFound
				}
				return m.tr.Homework.StatusSubtaskToggled, nil
			})
			if _, exists := m.diary.GetHomeworkByID(o.hwID); !exists {
				m.closeOverlay()
			}
		}
	}
	return nil
}

func (o *subtasksOverlay) View(m Model) string {
	hw, ok := m.diary.GetHomeworkByID(o.hwID)
	if !ok {
		return ""
	}
	boxW := m.boxWidth(82)
	innerW := max(24, boxW-6)
	header := o.headerBlock(m, hw, innerW)

	total := len(hw.Subtasks)
	if total == 0 {
		return m.renderOverlayFrame(boxW, header, m.theme.Muted.Render(truncate(m.tr.Homework.SubtasksEmpty, innerW)))
	}

	cur := max(0, min(total-1, o.cursor))
	start, end := visibleWindow(total, cur, o.maxRows(m))
	titleW := max(14, innerW-8)

	var body strings.Builder
	for i := start; i < end; i++ {
		st := hw.Subtasks[i]
		sel := i == cur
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
		body.WriteString(row)
		body.WriteByte('\n')
	}

	if end < total || start > 0 {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, total)))
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}
