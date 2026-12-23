package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

type bellsOverlay struct {
	cursor int
}

func (m *Model) openBellsOverlay(selectLessonNum int) tea.Cmd {
	ov := &bellsOverlay{}
	for i, bs := range m.diary.ActiveBells() {
		if bs.LessonNumber == selectLessonNum {
			ov.cursor = i
			break
		}
	}
	m.openOverlay(ov)
	return nil
}

func (o *bellsOverlay) maxRows(m Model) int {
	return max(5, min(12, m.height-18))
}

func (o *bellsOverlay) headerBlock(m Model, innerW int) string {
	return m.theme.SectionTitle.Render(m.tr.Bells.Modal) + "\n" +
		m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.Bells.HeaderFmt, m.diary.Settings.LessonDurationMin), innerW))
}

func (o *bellsOverlay) firstRowY(m Model) int {
	innerW := max(24, m.boxWidth(76)-6)
	return m.overlayBodyStartY(o.headerBlock(m, innerW))
}

func (m *Model) openBellForm(existing *domain.BellSlot) tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	numIn := newTextInput(m.tr.Bells.PhNum, 2, w, dark)
	startIn := newTextInput(m.tr.Forms.PhStartTime, 5, w, dark)
	endIn := newTextInput(m.tr.Bells.PhEnd, 5, w, dark)

	title := m.tr.Bells.ModalAdd
	oldNum := 0
	if existing != nil {
		title = m.tr.Bells.ModalEdit
		oldNum = existing.LessonNumber
		numIn.SetValue(strconv.Itoa(existing.LessonNumber))
		startIn.SetValue(existing.StartTime)
		endIn.SetValue(existing.EndTime)
	} else {
		nextNum := 1
		bells := m.diary.ActiveBells()
		if n := len(bells); n > 0 {
			nextNum = min(20, bells[n-1].LessonNumber+1)
		}
		numIn.SetValue(strconv.Itoa(nextNum))
		startIn.SetValue("08:30")
		endIn.SetValue("09:15")
	}

	form := &formOverlay{
		title: title,
		fields: []formField{
			{id: "num", label: m.tr.Bells.LblNum, input: numIn},
			{id: "start", label: m.tr.Bells.LblStart, input: startIn},
			{id: "end", label: m.tr.Bells.LblEnd, input: endIn},
		},
		onCancel: func(m *Model) {
			m.openBellsOverlay(oldNum)
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			num, errN := strconv.Atoi(strings.TrimSpace(f.value("num")))
			if errN != nil || num < 1 || num > 20 {
				m.setStatus(m.tr.Bells.ErrNum, true)
				return f.focusByID("num")
			}
			tStart, errS := time.Parse("15:04", strings.TrimSpace(f.value("start")))
			if errS != nil {
				m.setStatus(m.tr.Errors.TimeFormat, true)
				return f.focusByID("start")
			}
			tEnd, errE := time.Parse("15:04", strings.TrimSpace(f.value("end")))
			if errE != nil || !tEnd.After(tStart) {
				m.setStatus(m.tr.Bells.ErrOrder, true)
				return f.focusByID("end")
			}
			if !m.commitMutation(func() {
				if oldNum > 0 && oldNum != num {
					m.diary.DeleteBellSlot(oldNum, now)
				}
				m.diary.UpsertBellSlot(num, tStart.Format("15:04"), tEnd.Format("15:04"), now)
			}, fmt.Sprintf(m.tr.Bells.StatusSaved, num, tStart.Format("15:04"), tEnd.Format("15:04"))) {
				return nil
			}
			return m.openBellsOverlay(num)
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (o *bellsOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	bells := m.diary.ActiveBells()
	if len(bells) > 0 && o.cursor >= len(bells) {
		o.cursor = len(bells) - 1
	}

	switch msg.String() {
	case "esc", "q", "g":
		m.closeOverlay()
	case "up", "k":
		if o.cursor > 0 {
			o.cursor--
		}
	case "down", "j":
		if o.cursor < len(bells)-1 {
			o.cursor++
		}
	case "a":
		return m.openBellForm(nil)
	case "r", "enter":
		if len(bells) > 0 {
			slot := bells[o.cursor]
			return m.openBellForm(&slot)
		}
	case "d", "delete":
		if len(bells) > 0 {
			num := bells[o.cursor].LessonNumber
			m.commitMutation(func() {
				m.diary.DeleteBellSlot(num, m.now())
			}, m.tr.Bells.StatusDeleted)
			if o.cursor >= len(m.diary.ActiveBells()) && o.cursor > 0 {
				o.cursor--
			}
		}
	case "R":
		m.commitMutation(func() {
			m.diary.ResetBellSchedule(m.now())
		}, m.tr.Bells.StatusReset)
		o.cursor = 0
	}
	return nil
}

func (o *bellsOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *bellsOverlay) SyncTheme(*Model)                  {}
func (o *bellsOverlay) Footer(m Model) string             { return m.tr.Bells.Footer }

func (o *bellsOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < len(m.diary.ActiveBells())-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *bellsOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	bells := m.diary.ActiveBells()
	start, end := visibleWindow(len(bells), o.cursor, o.maxRows(*m))
	relRow := msg.Y - o.firstRowY(*m)
	if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
		alreadySel := o.cursor == idx
		o.cursor = idx
		if alreadySel {
			slot := bells[idx]
			return m.openBellForm(&slot)
		}
	}
	return nil
}

func (o *bellsOverlay) View(m Model) string {
	bells := m.diary.ActiveBells()
	boxW := m.boxWidth(76)
	innerW := max(24, boxW-6)
	header := o.headerBlock(m, innerW)

	if len(bells) == 0 {
		return m.renderOverlayFrame(boxW, header, m.theme.Muted.Render(truncate(m.tr.Bells.Empty, innerW)))
	}

	cur := max(0, min(len(bells)-1, o.cursor))
	start, end := visibleWindow(len(bells), cur, o.maxRows(m))

	var body strings.Builder
	for i := start; i < end; i++ {
		slot := bells[i]
		sel := i == cur
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		numStyle := m.theme.PeriodBadge
		timeRange := fmt.Sprintf("%s – %s", slot.StartTime, slot.EndTime)
		numW := min(12, max(6, innerW-12))
		timeW := max(10, innerW-2-numW)
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(numW, sel, &numStyle).Render(truncate(fmt.Sprintf("%s #%d", m.tr.Bells.ColNum, slot.LessonNumber), max(4, numW-1))),
			m.theme.Cell(timeW, sel, nil).Render(truncate(timeRange, timeW)),
		)
		body.WriteString(row)
		body.WriteByte('\n')
	}

	if end < len(bells) || start > 0 {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(bells))))
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}
