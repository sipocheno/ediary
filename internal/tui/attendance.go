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

func (m Model) attendanceMaxRows() int {
	return max(5, min(10, m.height-20))
}

func (m Model) attendanceFirstRowY() int {
	// contentStartY + Modal border(1) + pad(1) + title(1) + header(1) + blank(1) = +5 (+1 when warning banner shown).
	y := m.contentStartY() + 5
	if m.cachedAttendanceAnalytics().WarningSubjects > 0 {
		y++
	}
	return y
}

func (m Model) openAttendanceModal() (tea.Model, tea.Cmd) {
	m.attendanceCursor = 0
	m.mode = modeAttendance
	return m, nil
}

func (m *Model) selectAttendanceByID(id int) {
	for i, a := range m.diary.FilterAttendance(m.periodFilter, m.searchQuery) {
		if a.ID == id {
			m.attendanceCursor = i
			return
		}
	}
	m.clampCursors()
}

func (m Model) openAttendanceFormModal(existing *domain.Attendance) (tea.Model, tea.Cmd) {
	now := m.now()
	m.focusIndex = 0
	w, dark := m.inputWidth(), m.theme.IsDark
	maxP := m.diary.Settings.PeriodCount()

	subj := newTextInput(m.tr.PhSubject, 40, w, dark)
	kind := newTextInput(m.tr.PhAttKind, 16, w, dark)
	lessons := newTextInput(m.tr.PhAttLessons, 2, w, dark)
	period := newTextInput(fmt.Sprintf(m.tr.PhPeriodFmt, maxP), 1, w, dark)
	dateIn := newTextInput(m.tr.PhDate, 10, w, dark)
	reason := newTextInput(m.tr.PhAttReason, 120, w, dark)

	if existing != nil {
		m.mode = modeEditAttendance
		m.editID = existing.ID
		subj.SetValue(existing.Subject)
		kind.SetValue(existing.Kind)
		lessons.SetValue(strconv.Itoa(existing.Lessons))
		period.SetValue(strconv.Itoa(existing.Period))
		dateIn.SetValue(existing.Date.Format("2006-01-02"))
		reason.SetValue(existing.Reason)
	} else {
		m.mode = modeAddAttendance
		m.editID = 0
		if curSubj := m.currentSelectedSubject(); curSubj != "" {
			subj.SetValue(curSubj)
		}
		kind.SetValue(domain.AttendAbsent)
		lessons.SetValue("1")
		p := m.periodFilter
		if p < 1 || p > maxP {
			p = domain.DefaultPeriod(now, m.diary.Settings.PeriodMode)
		}
		period.SetValue(strconv.Itoa(p))
		dateIn.SetValue(now.Format("2006-01-02"))
	}

	cmd := subj.Focus()
	m.inputs = []textinput.Model{subj, kind, lessons, period, dateIn, reason}
	return m, cmd
}

func (m Model) updateAttendance(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	items := m.diary.FilterAttendance(m.periodFilter, m.searchQuery)

	switch msg.String() {
	case "esc", "q", "A":
		m.mode = modeNormal

	case "up", "k":
		if m.attendanceCursor > 0 {
			m.attendanceCursor--
		}

	case "down", "j":
		if m.attendanceCursor < len(items)-1 {
			m.attendanceCursor++
		}

	case "space", " ":
		if len(items) > 0 && m.attendanceCursor < len(items) {
			id := items[m.attendanceCursor].ID
			m.commitMutation(func() {
				m.diary.CycleAttendanceKindByID(id)
			}, m.tr.StatusAttCycled)
			m.selectAttendanceByID(id)
		}

	case "a":
		return m.openAttendanceFormModal(nil)

	case "r":
		if len(items) > 0 && m.attendanceCursor < len(items) {
			a := items[m.attendanceCursor]
			return m.openAttendanceFormModal(&a)
		}

	case "d", "delete":
		if len(items) > 0 && m.attendanceCursor < len(items) {
			id := items[m.attendanceCursor].ID
			m.commitMutation(func() {
				m.diary.DeleteAttendanceByID(id)
			}, m.tr.StatusAttDeleted)
		}

	case "y":
		if len(items) > 0 && m.attendanceCursor < len(items) {
			a := items[m.attendanceCursor]
			text := fmt.Sprintf("%s [%s ×%d] %s — %s",
				a.Date.Format("2006-01-02"), m.tr.FormatAttendanceKind(a.Kind), a.Lessons, a.Subject, a.Reason)
			return m, m.yankText(a.Subject, strings.TrimSpace(text))
		}
	}

	return m, nil
}

func (m Model) attendanceKindStyle(kind string) lipgloss.Style {
	switch domain.NormalizeAttendanceKind(kind) {
	case domain.AttendAbsent:
		return m.theme.Urgent
	case domain.AttendLate:
		return m.theme.Soon
	case domain.AttendExcused:
		return m.theme.Grade4
	default:
		return m.theme.StatusOK
	}
}

func (m Model) renderAttendance() string {
	items := m.diary.FilterAttendance(m.periodFilter, m.searchQuery)
	summary := m.cachedAttendanceAnalytics()
	pMode := m.diary.Settings.PeriodMode

	boxW := m.boxWidth(88)
	innerW := max(24, boxW-6)

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(m.tr.ModalAttendance))
	b.WriteByte('\n')
	header := fmt.Sprintf(
		m.tr.AttendanceHeaderFmt,
		m.tr.PeriodLabel(m.periodFilter, pMode),
		summary.TotalLessons, summary.AbsentLessons,
		summary.SickLessons, summary.ExcusedLessons, summary.LateCount,
	)
	b.WriteString(m.theme.Muted.Render(truncate(header, innerW)))
	b.WriteByte('\n')

	if summary.WarningSubjects > 0 {
		warns := make([]string, 0, summary.WarningSubjects)
		for _, st := range summary.BySubject {
			if st.Warning {
				warns = append(warns, fmt.Sprintf("%s (%d)", st.Subject, st.AbsentLessons))
			}
		}
		b.WriteString(m.theme.Urgent.Render(truncate(fmt.Sprintf(m.tr.AttendanceWarnFmt, strings.Join(warns, ", ")), innerW)))
		b.WriteByte('\n')
	}
	b.WriteByte('\n')

	if len(items) == 0 {
		b.WriteString(m.theme.StatusOK.Render(m.tr.AttendanceEmpty))
		return m.theme.Modal.Width(boxW).Render(b.String())
	}

	if m.attendanceCursor >= len(items) {
		m.attendanceCursor = len(items) - 1
	}

	start, end := visibleWindow(len(items), m.attendanceCursor, m.attendanceMaxRows())

	subjW := 16
	reasonW := max(10, innerW-2-11-5-7-5-subjW)

	for i := start; i < end; i++ {
		a := items[i]
		sel := i == m.attendanceCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		kindStyle := m.attendanceKindStyle(a.Kind)
		badge := fmt.Sprintf("[%s]", m.tr.FormatAttendanceShort(a.Kind))
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(11, sel, nil).Render(a.Date.Format("2006-01-02")),
			m.theme.Cell(5, sel, nil).Render(m.tr.PeriodShort(a.Period, pMode)),
			m.theme.Cell(5, sel, &kindStyle).Render(badge),
			m.theme.Cell(5, sel, nil).Render(fmt.Sprintf("×%d", a.Lessons)),
			m.theme.Cell(subjW, sel, nil).Render(truncate(a.Subject, subjW-2)),
			m.theme.Cell(reasonW, sel, nil).Render(truncate(a.Reason, max(6, reasonW-2))),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	if end < len(items) || start > 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ShowingRange, start+1, end, len(items))))
	}

	return m.theme.Modal.Width(boxW).Render(strings.TrimRight(b.String(), "\n"))
}
