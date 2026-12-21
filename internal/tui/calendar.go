package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

type calendarOverlay struct {
	date time.Time
}

func shiftMonth(d time.Time, deltaMonths int) time.Time {
	firstOfTarget := time.Date(d.Year(), d.Month()+time.Month(deltaMonths), 1, 0, 0, 0, 0, time.Local)
	lastDay := firstOfTarget.AddDate(0, 1, -1).Day()
	day := min(d.Day(), lastDay)
	return time.Date(firstOfTarget.Year(), firstOfTarget.Month(), day, 0, 0, 0, 0, time.Local)
}

func (m *Model) openCalendarOverlay() tea.Cmd {
	now := m.now().In(time.Local)
	d := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	m.openOverlay(&calendarOverlay{date: d})
	return nil
}

func (o *calendarOverlay) cellWidth(m Model) int {
	innerW := max(24, m.boxWidth(88)-6)
	if innerW < 72 {
		return max(5, innerW/7)
	}
	return 10
}

func (o *calendarOverlay) headerBlock(m Model, cal domain.MonthCalendarData, innerW int) string {
	headerLine := fmt.Sprintf(
		m.tr.Calendar.HeaderFmt,
		m.tr.Nav.FullMonths[cal.Month-1], cal.Year,
		cal.TotalExams, cal.TotalHW, cal.OverloadedCount,
	)
	return m.theme.SectionTitle.Render(m.tr.Calendar.Modal) + "\n" +
		m.theme.RowNormal.Render(truncate(headerLine, innerW))
}

func (o *calendarOverlay) weekdayHeader(m Model, cellW int) string {
	wdCells := make([]string, 7)
	for i := range 7 {
		st := m.theme.TableHeader
		if i >= 5 {
			st = m.theme.TableHeader.Foreground(m.theme.Muted.GetForeground())
		}
		wdCells[i] = st.Width(cellW).Render(fmt.Sprintf(" %-*s", cellW-1, m.tr.Nav.CalWeekdays[i]))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, wdCells...)
}

func (o *calendarOverlay) gridOrigin(m Model, now time.Time) (gridX, gridY int) {
	sel := o.date
	if sel.IsZero() {
		sel = now.In(time.Local)
	}
	cal := m.cachedMonthCalendar(sel.Year(), sel.Month(), now)
	innerW := max(24, m.boxWidth(88)-6)
	cellW := o.cellWidth(m)

	gridX = layoutLeftPad + 3
	gridY = m.overlayBodyStartY(o.headerBlock(m, cal, innerW)) + lipgloss.Height(o.weekdayHeader(m, cellW))
	return gridX, gridY
}

func (o *calendarOverlay) selectedDay(m Model, now time.Time) (domain.CalendarDay, bool) {
	sel := o.date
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

func (o *calendarOverlay) formatAgendaText(m Model, day domain.CalendarDay) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", day.Date)
	if day.HolidayName != "" {
		fmt.Fprintf(&b, m.tr.Calendar.HolidayTagFmt+"\n", day.HolidayName)
	}
	if day.Overloaded {
		fmt.Fprintf(&b, "%s\n", m.tr.Calendar.OverloadTag)
	}
	for _, ov := range day.Overrides {
		if ov.Canceled {
			fmt.Fprintf(&b, "- %s #%d %s\n", m.tr.Schedule.CanceledTag, ov.LessonID, ov.Notes)
		} else {
			fmt.Fprintf(&b, "- %s %s %s %s\n", m.tr.Schedule.OverrideTag, ov.StartTime, ov.Subject, ov.Notes)
		}
	}
	for _, ex := range day.Exams {
		fmt.Fprintf(&b, "- [%s] %s — %s\n", m.tr.Dash.QueueTagExam, ex.Subject, ex.Title)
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

func (o *calendarOverlay) ensureDate(m *Model) {
	if o.date.IsZero() {
		now := m.now().In(time.Local)
		o.date = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	}
}

func (o *calendarOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	o.ensureDate(m)

	switch msg.String() {
	case "esc", "q", "K":
		m.closeOverlay()
	case "left", "h":
		o.date = o.date.AddDate(0, 0, -1)
	case "right", "l":
		o.date = o.date.AddDate(0, 0, 1)
	case "up", "k":
		o.date = o.date.AddDate(0, 0, -7)
	case "down", "j":
		o.date = o.date.AddDate(0, 0, 7)
	case "[", "pgup":
		o.date = shiftMonth(o.date, -1)
	case "]", "pgdown":
		o.date = shiftMonth(o.date, 1)
	case "0":
		now := m.now().In(time.Local)
		o.date = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	case "y":
		day, ok := o.selectedDay(*m, m.now())
		if !ok {
			m.setStatus(m.tr.Status.CopyEmpty, true)
			return nil
		}
		return m.yankText(day.Date, o.formatAgendaText(*m, day))
	}
	return nil
}

func (o *calendarOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *calendarOverlay) SyncTheme(*Model)                  {}
func (o *calendarOverlay) Footer(m Model) string             { return m.tr.Calendar.Footer }

func (o *calendarOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	o.ensureDate(m)
	switch msg.Button {
	case tea.MouseWheelUp:
		o.date = shiftMonth(o.date, -1)
	case tea.MouseWheelDown:
		o.date = shiftMonth(o.date, 1)
	}
	return nil
}

func (o *calendarOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	now := m.now()
	o.ensureDate(m)
	cal := m.cachedMonthCalendar(o.date.Year(), o.date.Month(), now)
	gridX, gridY := o.gridOrigin(*m, now)
	cellW := o.cellWidth(*m)

	weekIdx := msg.Y - gridY
	if weekIdx < 0 || weekIdx >= len(cal.Weeks) {
		return nil
	}
	colOffset := msg.X - gridX
	if colOffset < 0 {
		return nil
	}
	dayIdx := colOffset / cellW
	if dayIdx < 0 || dayIdx >= 7 {
		return nil
	}

	target := cal.Weeks[weekIdx][dayIdx]
	if parsed, err := time.ParseInLocation("2006-01-02", target.Date, time.Local); err == nil {
		o.date = parsed
	}
	return nil
}

func (o *calendarOverlay) View(m Model) string {
	now := m.now()
	sel := o.date
	if sel.IsZero() {
		sel = now.In(time.Local)
	}
	selKey := sel.Format("2006-01-02")
	cal := m.cachedMonthCalendar(sel.Year(), sel.Month(), now)

	boxW := m.boxWidth(88)
	innerW := max(24, boxW-6)
	cellW := o.cellWidth(m)
	header := o.headerBlock(m, cal, innerW)

	var body strings.Builder
	body.WriteString(o.weekdayHeader(m, cellW))
	body.WriteByte('\n')

	selectedDay := domain.CalendarDay{Date: selKey}
	for _, week := range cal.Weeks {
		rowCells := make([]string, 7)
		for dIdx, day := range week {
			isSel := day.Date == selKey
			if isSel {
				selectedDay = day
			}

			var markers strings.Builder
			if day.HolidayName != "" {
				markers.WriteByte('*')
			}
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
			case day.HolidayName != "":
				st := m.theme.StatusOK
				accent = &st
			case len(day.Exams) > 0:
				st := m.theme.Soon
				accent = &st
			case day.IsToday:
				st := m.theme.TierStyle(3)
				accent = &st
			case activeHW > 0:
				st := m.theme.TierStyle(2)
				accent = &st
			}

			rowCells[dIdx] = m.theme.Cell(cellW, isSel, accent).Render(label)
		}
		body.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, rowCells...))
		body.WriteByte('\n')
	}

	body.WriteByte('\n')
	body.WriteString(m.theme.Muted.Render(truncate(m.tr.Calendar.Legend, innerW)))
	body.WriteString("\n\n")

	dayHdr := fmt.Sprintf(m.tr.Calendar.DayHeaderFmt, selectedDay.Date)
	body.WriteString(m.theme.SectionTitle.Render(dayHdr))
	if selectedDay.HolidayName != "" {
		body.WriteString("  ")
		body.WriteString(m.theme.StatusOK.Render(fmt.Sprintf(m.tr.Calendar.HolidayTagFmt, selectedDay.HolidayName)))
	}
	if selectedDay.Overloaded {
		body.WriteString("  ")
		body.WriteString(m.theme.Urgent.Render(m.tr.Calendar.OverloadTag))
	}
	body.WriteByte('\n')

	hasItems := selectedDay.HolidayName != ""
	for _, ov := range selectedDay.Overrides {
		hasItems = true
		var line string
		if ov.Canceled {
			line = fmt.Sprintf("  %s #%d %s", m.tr.Schedule.CanceledTag, ov.LessonID, ov.Notes)
		} else {
			line = fmt.Sprintf("  %s %s %s %s", m.tr.Schedule.OverrideTag, ov.StartTime, ov.Subject, ov.Notes)
		}
		body.WriteString(m.theme.Soon.Render(truncate(line, innerW)))
		body.WriteByte('\n')
	}
	for _, ex := range selectedDay.Exams {
		hasItems = true
		mark := "[ ]"
		if ex.Prepared {
			mark = "[✓]"
		}
		line := fmt.Sprintf("  %s [%s] %s — %s (%s)", mark, m.tr.Dash.QueueTagExam, ex.Subject, ex.Title, ex.Kind)
		body.WriteString(m.theme.Urgent.Render(truncate(line, innerW)))
		body.WriteByte('\n')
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
		line := fmt.Sprintf("  %s [%s] %s — %s", mark, m.tr.Dash.QueueTagHW, h.Subject, h.Task)
		body.WriteString(st.Render(truncate(line, innerW)))
		body.WriteByte('\n')
	}
	for _, r := range selectedDay.Remarks {
		hasItems = true
		line := fmt.Sprintf("  [!] %s — %s", r.Subject, r.Text)
		body.WriteString(m.theme.Urgent.Render(truncate(line, innerW)))
		body.WriteByte('\n')
	}
	for _, a := range selectedDay.Attendance {
		hasItems = true
		line := fmt.Sprintf("  [%s ×%d] %s — %s", m.tr.FormatAttendanceShort(a.Kind), a.Lessons, a.Subject, a.Reason)
		body.WriteString(m.theme.Soon.Render(truncate(line, innerW)))
		body.WriteByte('\n')
	}
	if selectedDay.StudyMinutes > 0 {
		hasItems = true
		line := fmt.Sprintf("  ⏱ %s", m.tr.FormatDuration(selectedDay.StudyMinutes))
		body.WriteString(m.theme.StatusOK.Render(truncate(line, innerW)))
		body.WriteByte('\n')
	}
	if !hasItems {
		body.WriteString(m.theme.Muted.Render(truncate(m.tr.Calendar.DayEmpty, innerW)))
	}

	return m.renderOverlayFrame(boxW, header, body.String())
}
