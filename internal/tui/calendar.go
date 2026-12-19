package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

func (m Model) openCalendarModal() (tea.Model, tea.Cmd) {
	if m.calDate.IsZero() {
		now := m.now().In(time.Local)
		m.calDate = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	}
	m.mode = modeCalendar
	return m, nil
}

func (m Model) calendarCellWidth() int {
	innerW := max(24, m.boxWidth(88)-6)
	if innerW < 72 {
		return max(5, innerW/7)
	}
	return 10
}

func (m Model) calendarGridOrigin() (gridX, gridY int) {
	// ContainerPad left(2) + Modal border(1) + Modal left pad(2) = 5.
	gridX = layoutLeftPad + 3
	// contentStartY + Modal border(1) + Modal pad(1) + title(1) + header(1) + blank(1) + wdHeaderWithBorder(2) = +7.
	gridY = m.contentStartY() + 7
	return gridX, gridY
}

func (m *Model) handleCalendarClick(x, y int, now time.Time) bool {
	sel := m.calDate
	if sel.IsZero() {
		sel = now.In(time.Local)
	}
	cal := m.cachedMonthCalendar(sel.Year(), sel.Month(), now)
	gridX, gridY := m.calendarGridOrigin()
	cellW := m.calendarCellWidth()

	weekIdx := y - gridY
	if weekIdx < 0 || weekIdx >= len(cal.Weeks) {
		return false
	}
	colOffset := x - gridX
	if colOffset < 0 {
		return false
	}
	dayIdx := colOffset / cellW
	if dayIdx < 0 || dayIdx >= 7 {
		return false
	}

	target := cal.Weeks[weekIdx][dayIdx]
	parsed, err := time.ParseInLocation("2006-01-02", target.Date, time.Local)
	if err != nil {
		return false
	}
	m.calDate = parsed
	return true
}

func (m Model) updateCalendar(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.calDate.IsZero() {
		now := m.now().In(time.Local)
		m.calDate = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	}

	switch msg.String() {
	case "esc", "q", "K":
		m.mode = modeNormal

	case "left", "h":
		m.calDate = m.calDate.AddDate(0, 0, -1)

	case "right", "l":
		m.calDate = m.calDate.AddDate(0, 0, 1)

	case "up", "k":
		m.calDate = m.calDate.AddDate(0, 0, -7)

	case "down", "j":
		m.calDate = m.calDate.AddDate(0, 0, 7)

	case "[", "pgup":
		m.calDate = m.calDate.AddDate(0, -1, 0)

	case "]", "pgdown":
		m.calDate = m.calDate.AddDate(0, 1, 0)

	case "0":
		now := m.now().In(time.Local)
		m.calDate = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)

	case "y":
		day, ok := m.selectedCalendarDay()
		if !ok {
			m.setStatus(m.tr.StatusCopyEmpty, true)
			return m, nil
		}
		text := m.formatCalendarAgendaText(day)
		return m, m.yankText(day.Date, text)
	}

	return m, nil
}

func (m Model) selectedCalendarDay() (domain.CalendarDay, bool) {
	now := m.now()
	sel := m.calDate
	if sel.IsZero() {
		sel = now.In(time.Local)
	}
	cal := m.cachedMonthCalendar(sel.Year(), sel.Month(), now)
	selKey := sel.Format("2006-01-02")
	for _, week := range cal.Weeks {
		for _, day := range week {
			if day.Date == selKey {
				return day, true
			}
		}
	}
	return domain.CalendarDay{}, false
}

func (m Model) formatCalendarAgendaText(day domain.CalendarDay) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", day.Date)
	if day.Overloaded {
		fmt.Fprintf(&b, "%s\n", m.tr.CalendarOverloadTag)
	}
	for _, ex := range day.Exams {
		fmt.Fprintf(&b, "- [%s] %s — %s\n", m.tr.QueueTagExam, ex.Subject, ex.Title)
	}
	for _, h := range day.Homeworks {
		mark := "[ ]"
		if h.Done {
			mark = "[✓]"
		}
		fmt.Fprintf(&b, "- %s %s: %s\n", mark, h.Subject, h.Task)
	}
	for _, r := range day.Remarks {
		fmt.Fprintf(&b, "- [!] %s: %s\n", r.Subject, r.Text)
	}
	for _, a := range day.Attendance {
		fmt.Fprintf(&b, "- [%s ×%d] %s %s\n", m.tr.FormatAttendanceShort(a.Kind), a.Lessons, a.Subject, a.Reason)
	}
	if day.StudyMinutes > 0 {
		fmt.Fprintf(&b, "- ⏱ %s\n", m.tr.FormatDuration(day.StudyMinutes))
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m Model) renderCalendar() string {
	now := m.now()
	sel := m.calDate
	if sel.IsZero() {
		sel = now.In(time.Local)
	}
	selKey := sel.Format("2006-01-02")
	cal := m.cachedMonthCalendar(sel.Year(), sel.Month(), now)

	boxW := m.boxWidth(88)
	innerW := max(24, boxW-6)
	cellW := m.calendarCellWidth()

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(m.tr.ModalCalendar))
	b.WriteByte('\n')
	headerLine := fmt.Sprintf(
		m.tr.CalendarHeaderFmt,
		m.tr.FullMonths[cal.Month-1], cal.Year,
		cal.TotalExams, cal.TotalHW, cal.OverloadedCount,
	)
	b.WriteString(m.theme.RowNormal.Render(truncate(headerLine, innerW)))
	b.WriteString("\n\n")

	// Weekday column headers (Mon..Sun).
	wdCells := make([]string, 7)
	for i := range 7 {
		st := m.theme.TableHeader
		if i >= 5 {
			st = m.theme.TableHeader.Foreground(m.theme.Muted.GetForeground())
		}
		wdCells[i] = st.Width(cellW).Render(fmt.Sprintf(" %-*s", cellW-1, m.tr.CalWeekdays[i]))
	}
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, wdCells...))
	b.WriteByte('\n')

	var selectedDay domain.CalendarDay
	for _, week := range cal.Weeks {
		rowCells := make([]string, 7)
		for dIdx, day := range week {
			isSel := day.Date == selKey
			if isSel {
				selectedDay = day
			}

			var markers strings.Builder
			if day.Overloaded {
				markers.WriteByte('!')
			}
			if len(day.Exams) > 0 {
				markers.WriteByte('E')
			}
			activeHW := 0
			for _, h := range day.Homeworks {
				if !h.Done {
					activeHW++
				}
			}
			if activeHW > 0 {
				markers.WriteByte('H')
			}
			if len(day.Attendance) > 0 {
				markers.WriteByte('A')
			}
			if day.StudyMinutes > 0 {
				markers.WriteString("•")
			}

			label := fmt.Sprintf(" %2d", day.Day)
			if markers.Len() > 0 {
				label = fmt.Sprintf(" %2d %s", day.Day, markers.String())
			}
			label = truncate(label, cellW)

			var accent *lipgloss.Style
			switch {
			case !day.InMonth:
				st := m.theme.Muted
				accent = &st
			case day.Overloaded:
				st := m.theme.Urgent
				accent = &st
			case len(day.Exams) > 0:
				st := m.theme.Soon
				accent = &st
			case day.IsToday:
				st := m.theme.Grade5
				accent = &st
			case activeHW > 0:
				st := m.theme.Grade4
				accent = &st
			}

			rowCells[dIdx] = m.theme.Cell(cellW, isSel, accent).Render(label)
		}
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, rowCells...))
		b.WriteByte('\n')
	}

	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(truncate(m.tr.CalendarLegend, innerW)))
	b.WriteString("\n\n")

	// Selected day agenda.
	dayHdr := fmt.Sprintf(m.tr.CalendarDayHeaderFmt, selectedDay.Date)
	b.WriteString(m.theme.SectionTitle.Render(dayHdr))
	if selectedDay.Overloaded {
		b.WriteString("  ")
		b.WriteString(m.theme.Urgent.Render(m.tr.CalendarOverloadTag))
	}
	b.WriteByte('\n')

	hasItems := false
	for _, ex := range selectedDay.Exams {
		hasItems = true
		mark := "[ ]"
		if ex.Prepared {
			mark = "[✓]"
		}
		line := fmt.Sprintf("  %s [%s] %s — %s (%s)", mark, m.tr.QueueTagExam, ex.Subject, ex.Title, ex.Kind)
		b.WriteString(m.theme.Urgent.Render(truncate(line, innerW)))
		b.WriteByte('\n')
	}
	for _, h := range selectedDay.Homeworks {
		hasItems = true
		mark := "[ ]"
		st := m.theme.RowNormal
		if h.Done {
			mark = "[✓]"
			st = m.theme.Muted
		} else if h.Priority {
			mark = "[!] "
			st = m.theme.Soon
		}
		line := fmt.Sprintf("  %s [%s] %s — %s", mark, m.tr.QueueTagHW, h.Subject, h.Task)
		b.WriteString(st.Render(truncate(line, innerW)))
		b.WriteByte('\n')
	}
	for _, r := range selectedDay.Remarks {
		hasItems = true
		line := fmt.Sprintf("  [!] %s — %s", r.Subject, r.Text)
		b.WriteString(m.theme.Urgent.Render(truncate(line, innerW)))
		b.WriteByte('\n')
	}
	for _, a := range selectedDay.Attendance {
		hasItems = true
		line := fmt.Sprintf("  [%s ×%d] %s — %s", m.tr.FormatAttendanceShort(a.Kind), a.Lessons, a.Subject, a.Reason)
		b.WriteString(m.theme.Soon.Render(truncate(line, innerW)))
		b.WriteByte('\n')
	}
	if selectedDay.StudyMinutes > 0 {
		hasItems = true
		line := fmt.Sprintf("  ⏱ %s", m.tr.FormatDuration(selectedDay.StudyMinutes))
		b.WriteString(m.theme.StatusOK.Render(truncate(line, innerW)))
		b.WriteByte('\n')
	}
	if !hasItems {
		b.WriteString(m.theme.Muted.Render(truncate(m.tr.CalendarDayEmpty, innerW)))
	}

	return m.theme.Modal.Width(boxW).Render(strings.TrimRight(b.String(), "\n"))
}
