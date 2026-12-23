package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/quickcmd"
)

type attendanceOverlay struct {
	cursor int
}

func (m *Model) openAttendanceOverlay(selectID int) tea.Cmd {
	ov := &attendanceOverlay{}
	if selectID > 0 {
		for i, a := range m.diary.FilterAttendance(m.periodFilter, m.filters.searchQuery) {
			if a.ID == selectID {
				ov.cursor = i
				break
			}
		}
	}
	m.openOverlay(ov)
	return nil
}

func (o *attendanceOverlay) maxRows(m Model) int {
	return max(5, min(10, m.height-20))
}

func (o *attendanceOverlay) headerBlock(m Model, innerW int) string {
	summary := m.cachedAttendanceAnalytics()
	pMode := m.diary.ActiveYearConfig().PeriodMode

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(m.tr.Attendance.Modal))
	b.WriteByte('\n')
	header := fmt.Sprintf(
		m.tr.Attendance.HeaderFmt,
		m.tr.PeriodLabel(m.periodFilter, pMode),
		summary.TotalLessons, summary.AbsentLessons,
		summary.SickLessons, summary.ExcusedLessons, summary.LateCount,
	)
	b.WriteString(m.theme.Muted.Render(truncate(header, innerW)))

	if summary.WarningSubjects > 0 {
		warns := make([]string, 0, summary.WarningSubjects)
		for _, st := range summary.BySubject {
			if st.Warning {
				warns = append(warns, fmt.Sprintf("%s (%d)", st.Subject, st.AbsentLessons))
			}
		}
		b.WriteByte('\n')
		b.WriteString(m.theme.Urgent.Render(truncate(fmt.Sprintf(m.tr.Attendance.WarnFmt, m.attendanceWarnThreshold(), strings.Join(warns, ", ")), innerW)))
	}
	return b.String()
}

func (o *attendanceOverlay) firstRowY(m Model) int {
	innerW := max(24, m.boxWidth(88)-6)
	return m.overlayBodyStartY(o.headerBlock(m, innerW))
}

func (o *attendanceOverlay) selectID(m Model, id int) {
	items := m.diary.FilterAttendance(m.periodFilter, m.filters.searchQuery)
	for i, a := range items {
		if a.ID == id {
			o.cursor = i
			return
		}
	}
	if len(items) == 0 {
		o.cursor = 0
	} else if o.cursor >= len(items) {
		o.cursor = len(items) - 1
	}
}

func (m *Model) openAttendanceForm(existing *domain.Attendance) tea.Cmd {
	now := m.now()
	w, dark := m.inputWidth(), m.theme.IsDark
	yc := m.diary.ActiveYearConfig()
	maxP := yc.PeriodCount()

	subj := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	kind := newTextInput(m.tr.Attendance.PhKind, 16, w, dark)
	lessons := newTextInput(m.tr.Attendance.PhLessons, 2, w, dark)
	period := newTextInput(fmt.Sprintf(m.tr.Forms.PhPeriodFmt, maxP), 1, w, dark)
	dateIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	reason := newTextInput(m.tr.Attendance.PhReason, 120, w, dark)

	title := m.tr.Attendance.ModalAdd
	editID := 0
	if existing != nil {
		title = m.tr.Attendance.ModalEdit
		editID = existing.ID
		subj.SetValue(existing.Subject)
		kind.SetValue(existing.Kind)
		lessons.SetValue(strconv.Itoa(existing.Lessons))
		period.SetValue(strconv.Itoa(existing.Period))
		dateIn.SetValue(existing.Date.Format("2006-01-02"))
		reason.SetValue(existing.Reason)
	} else {
		if curSubj := m.currentSelectedSubject(); curSubj != "" {
			subj.SetValue(curSubj)
		}
		kind.SetValue(domain.AttendAbsent)
		lessons.SetValue("1")
		p := m.periodFilter
		if p < 1 || p > maxP {
			p = m.diary.PeriodForDate(m.diary.ActiveYear(), now)
		}
		period.SetValue(strconv.Itoa(p))
		dateIn.SetValue(now.Format("2006-01-02"))
	}

	form := &formOverlay{
		title: title,
		fields: []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "kind", label: m.tr.Attendance.LblKind, input: kind},
			{id: "lessons", label: m.tr.Attendance.LblLessons, input: lessons},
			{id: "period", label: fmt.Sprintf(m.tr.Forms.LblPeriodFmt, maxP), input: period},
			{id: "date", label: m.tr.Forms.LblDate, input: dateIn},
			{id: "reason", label: m.tr.Attendance.LblReason, input: reason},
		},
		onCancel: func(m *Model) {
			m.openAttendanceOverlay(editID)
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			maxP := m.diary.ActiveYearConfig().PeriodCount()

			// Bug #25 fix: normalize subject casing against existing subjects.
			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			if subject == "" {
				m.setStatus(m.tr.Errors.SubjectEmpty, true)
				return f.focusByID("subject")
			}
			kindVal, okKind := domain.ParseAttendanceKind(f.value("kind"))
			if !okKind {
				m.setStatus(m.tr.Attendance.ErrKind, true)
				return f.focusByID("kind")
			}
			lessonsVal, errL := strconv.Atoi(strings.TrimSpace(f.value("lessons")))
			if errL != nil || lessonsVal < 1 || lessonsVal > 10 {
				m.setStatus(m.tr.Attendance.ErrLessons, true)
				return f.focusByID("lessons")
			}
			pVal, errP := strconv.Atoi(strings.TrimSpace(f.value("period")))
			if errP != nil || pVal < 1 || pVal > maxP {
				m.setStatus(fmt.Sprintf(m.tr.Errors.PeriodRange, maxP), true)
				return f.focusByID("period")
			}
			attDate := now
			if ds := strings.TrimSpace(f.value("date")); ds != "" {
				parsed, err := time.ParseInLocation("2006-01-02", ds, now.Location())
				if err != nil {
					m.setStatus(m.tr.Errors.DateFormat, true)
					return f.focusByID("date")
				}
				attDate = parsed
			}

			in := domain.AttendanceInput{
				Subject: subject,
				Kind:    kindVal,
				Lessons: lessonsVal,
				Period:  pVal,
				Reason:  strings.TrimSpace(f.value("reason")),
				Date:    attDate,
			}
			var targetID int
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					targetID = editID
					if !d.UpdateAttendanceByID(targetID, in, now) {
						return "", errRecordNotFound
					}
					return m.tr.Attendance.StatusUpdated, nil
				}
				targetID = d.AddAttendance(in, now)
				return fmt.Sprintf(m.tr.Attendance.StatusAdded, m.tr.FormatAttendanceKind(kindVal), lessonsVal, subject), nil
			})
			if !ok {
				return nil
			}
			return m.openAttendanceOverlay(targetID)
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (o *attendanceOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	items := m.diary.FilterAttendance(m.periodFilter, m.filters.searchQuery)
	if len(items) > 0 && o.cursor >= len(items) {
		o.cursor = len(items) - 1
	}

	switch msg.String() {
	case "esc", "q", "A":
		m.closeOverlay()

	case "up", "k":
		if o.cursor > 0 {
			o.cursor--
		}

	case "down", "j":
		if o.cursor < len(items)-1 {
			o.cursor++
		}

	case "space", " ":
		if len(items) > 0 {
			id := items[o.cursor].ID
			if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.CycleAttendanceKindByID(id, m.now()) {
					return "", errRecordNotFound
				}
				return m.tr.Attendance.StatusCycled, nil
			}) {
				o.selectID(*m, id)
			} else {
				o.selectID(*m, 0)
			}
		}

	case "a":
		return m.openAttendanceForm(nil)

	case "r":
		if len(items) > 0 {
			a := items[o.cursor]
			return m.openAttendanceForm(&a)
		}

	case "d", "delete":
		if len(items) > 0 {
			id := items[o.cursor].ID
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.DeleteAttendanceByID(id, m.now()) {
					return "", errRecordNotFound
				}
				return m.tr.Attendance.StatusDeleted, nil
			})
			o.selectID(*m, 0)
		}

	case "y":
		if len(items) > 0 {
			a := items[o.cursor]
			text := fmt.Sprintf("%s [%s ×%d] %s — %s",
				a.Date.Format("2006-01-02"), m.tr.FormatAttendanceKind(a.Kind), a.Lessons, a.Subject, a.Reason)
			return m.yankText(a.Subject, strings.TrimSpace(text))
		}
	}
	return nil
}

func (o *attendanceOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *attendanceOverlay) SyncTheme(*Model)                  {}
func (o *attendanceOverlay) Footer(m Model) string             { return m.tr.Attendance.Footer }

func (o *attendanceOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	items := m.diary.FilterAttendance(m.periodFilter, m.filters.searchQuery)
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < len(items)-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *attendanceOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft && msg.Button != tea.MouseRight {
		return nil
	}
	items := m.diary.FilterAttendance(m.periodFilter, m.filters.searchQuery)
	start, end := visibleWindow(len(items), o.cursor, o.maxRows(*m))
	relRow := msg.Y - o.firstRowY(*m)
	if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
		alreadySel := o.cursor == idx
		o.cursor = idx
		if alreadySel || msg.Button == tea.MouseRight {
			id := items[idx].ID
			if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.CycleAttendanceKindByID(id, m.now()) {
					return "", errRecordNotFound
				}
				return m.tr.Attendance.StatusCycled, nil
			}) {
				o.selectID(*m, id)
			} else {
				o.selectID(*m, 0)
			}
		}
	}
	return nil
}

func (m Model) attendanceKindStyle(kind string) lipgloss.Style {
	switch domain.NormalizeAttendanceKind(kind) {
	case domain.AttendAbsent:
		return m.theme.Urgent
	case domain.AttendLate:
		return m.theme.Soon
	case domain.AttendExcused:
		return m.theme.TierStyle(2)
	default:
		return m.theme.StatusOK
	}
}

func (o *attendanceOverlay) View(m Model) string {
	items := m.diary.FilterAttendance(m.periodFilter, m.filters.searchQuery)
	pMode := m.diary.ActiveYearConfig().PeriodMode

	boxW := m.boxWidth(88)
	innerW := max(24, boxW-6)
	header := o.headerBlock(m, innerW)

	if len(items) == 0 {
		return m.renderOverlayFrame(boxW, header, m.theme.StatusOK.Render(m.tr.Attendance.Empty))
	}

	cur := max(0, min(len(items)-1, o.cursor))
	start, end := visibleWindow(len(items), cur, o.maxRows(m))

	subjW := min(16, max(8, innerW-36))
	reasonW := max(4, innerW-2-11-5-7-5-subjW)

	var body strings.Builder
	for i := start; i < end; i++ {
		a := items[i]
		sel := i == cur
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
		body.WriteString(row)
		body.WriteByte('\n')
	}

	if end < len(items) || start > 0 {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(items))))
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}
