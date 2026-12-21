package tui

import (
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/service"
)

func (m Model) updateMouseClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	now := m.now()

	// 1. Click on header badges.
	headerRows := m.renderedHeaderRows()
	if msg.Button == tea.MouseLeft && msg.Y >= headerBarY && msg.Y < headerBarY+len(headerRows) {
		row := headerRows[msg.Y-headerBarY]
		x := layoutLeftPad
		for _, seg := range row {
			w := lipgloss.Width(seg.text)
			if msg.X >= x && msg.X < x+w {
				switch seg.action {
				case headerYear:
					cmd := m.openYearsOverlay("")
					return m, cmd
				case headerPeriod:
					yc := m.diary.ActiveYearConfig()
					m.periodFilter = (m.periodFilter + 1) % (yc.PeriodCount() + 1)
					m.clearSelections()
					m.clampCursors()
					m.setStatus(fmt.Sprintf(m.tr.Status.PeriodSet, m.tr.PeriodLabel(m.periodFilter, yc.PeriodMode)), false)
					return m, nil
				case headerSnapshots:
					cmd := m.openSnapshotsOverlay()
					return m, cmd
				case headerLang:
					m.toggleLanguage()
					return m, nil
				case headerLiveLesson:
					m.switchTab(tabSchedule)
					todayDay := int(now.In(time.Local).Weekday()) - 1
					if todayDay >= 0 && todayDay < domain.WeekdayCount {
						m.dayCursor = todayDay
						m.scheduleWeek = domain.CurrentWeekParity(now)
						m.lessonCursor = 0
					}
					return m, nil
				case headerRemarks:
					cmd := m.openRemarksOverlay(0)
					return m, cmd
				case headerAttendance:
					cmd := m.openAttendanceOverlay(0)
					return m, cmd
				case headerDrafts:
					m.toggleDraftPreview()
					return m, nil
				case headerQuickFilter:
					m.filters.clearQuick()
					m.clearSelections()
					m.clampCursors()
					m.setStatus(m.tr.Stats.StatusAllFiltersClr, false)
					return m, nil
				case headerFocus:
					m.switchTab(tabFocus)
					return m, nil
				case headerFilter:
					m.filters.searchQuery = ""
					m.clearSelections()
					m.clampCursors()
					m.setStatus(m.tr.Status.FilterCleared, false)
					return m, nil
				}
			}
			x += w
		}
	}

	// 2. Click on top tab bar.
	tabRows := m.renderedTabRows()
	tabY := m.tabBarRowY()
	if msg.Button == tea.MouseLeft && msg.Y >= tabY && msg.Y < tabY+len(tabRows) {
		row := tabRows[msg.Y-tabY]
		x := layoutLeftPad
		for _, seg := range row {
			w := lipgloss.Width(seg.text)
			if msg.X >= x && msg.X < x+w {
				m.switchTab(seg.tab)
				return m, nil
			}
			x += w
		}
	}

	// 3. Click on interactive Dashboard widgets.
	if m.tab == tabDashboard && (msg.Button == tea.MouseLeft || msg.Button == tea.MouseRight) {
		for _, b := range m.dashboardRowBounds(now) {
			if msg.Y == b.y && msg.X >= b.x0 && msg.X < b.x1 {
				alreadySel := m.dashCursor == b.itemIdx
				m.dashCursor = b.itemIdx
				if msg.Button == tea.MouseRight {
					m.toggleDashItemDone(now)
					return m, nil
				}
				if alreadySel {
					cmd := m.activateDashItem(now)
					return m, cmd
				}
				return m, nil
			}
		}
	}

	// 4. Click on Focus heatmap or Recent focus sessions list.
	if m.tab == tabFocus && msg.Button == tea.MouseLeft {
		if m.handleFocusHeatmapClick(msg.X, msg.Y, now) {
			return m, nil
		}
		if m.handleFocusSessionClick(msg.X, msg.Y, now) {
			return m, nil
		}
	}

	// 5. Click on Schedule weekday chips or Week-parity badge.
	if m.tab == tabSchedule && !m.scheduleGrid && msg.Button == tea.MouseLeft {
		schedRows := m.renderedScheduleBarRows()
		baseY := m.scheduleDayRowY()
		if msg.Y >= baseY && msg.Y < baseY+len(schedRows) {
			row := schedRows[msg.Y-baseY]
			x := layoutLeftPad
			for _, seg := range row {
				w := lipgloss.Width(seg.text)
				if msg.X >= x && msg.X < x+w {
					switch seg.action {
					case schedActionDay:
						m.dayCursor = seg.dayIdx
						m.lessonCursor = 0
						return m, nil
					case schedActionWeek:
						m.cycleScheduleWeek()
						return m, nil
					}
				}
				x += w
			}
		}
	}

	// 6. Click on table rows.
	firstRowY := m.tableFirstRowRowY()
	if msg.Y >= firstRowY && (msg.Button == tea.MouseLeft || msg.Button == tea.MouseRight) {
		relRow := msg.Y - firstRowY
		switch m.tab {
		case tabGrades:
			entries := m.visibleGrades()
			start, end := visibleWindow(len(entries), m.gradeCursor, m.gradesMaxRows())
			if idx := start + relRow; idx >= start && idx < end {
				alreadySelected := m.gradeCursor == idx
				m.gradeCursor = idx
				e := entries[idx]
				if e.IsRemark {
					r := e.Remark
					m.setStatus(fmt.Sprintf(m.tr.Grades.RemarkPopupFmt, r.Subject, r.Date.Format("2006-01-02"), r.Text), false)
					if alreadySelected || msg.Button == tea.MouseRight {
						cmd := m.openRemarksOverlay(r.ID)
						return m, cmd
					}
					return m, nil
				}
				if msg.Button == tea.MouseRight {
					id := e.Grade.ID
					var frozenLbl string
					if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						err := service.ToggleGradeDraft(d, id, now)
						if errors.Is(err, service.ErrFrozenPeriod) {
							if g, ok := d.GetGradeByID(id); ok {
								frozenLbl = m.tr.PeriodLabel(g.Period, d.YearConfigFor(g.AcademicYear).PeriodMode)
							}
							return "", errNoOpMutation
						}
						if errors.Is(err, service.ErrNotFound) {
							return "", errRecordNotFound
						}
						return m.tr.Grades.StatusDraftToggled, err
					}) {
						m.selectEntryByID(false, id)
					} else if frozenLbl != "" {
						m.setStatus(fmt.Sprintf(m.tr.Grades.ErrFrozenPeriod, frozenLbl), true)
					}
				}
			}

		case tabHomework:
			hws := m.visibleHomeworks(now)
			start, end := visibleWindow(len(hws), m.hwCursor, m.hwMaxRows())
			if idx := start + relRow; idx >= start && idx < end {
				m.hwCursor = idx
				id := hws[idx].ID
				statusW, _, _, _ := m.homeworkColWidths()
				if msg.Button == tea.MouseRight {
					if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						if !d.ToggleHomeworkPriorityByID(id, now) {
							return "", errRecordNotFound
						}
						return m.tr.Homework.StatusPrioToggled, nil
					}) {
						m.selectHWByID(id)
					}
				} else if msg.X >= layoutLeftPad+2 && msg.X < layoutLeftPad+2+statusW {
					m.toggleHomeworkComplete(id)
				}
			}

		case tabExams:
			exams := m.visibleExams(now)
			start, end := visibleWindow(len(exams), m.examCursor, m.examsMaxRows())
			if idx := start + relRow; idx >= start && idx < end {
				m.examCursor = idx
				_, readyW, _, _, _, _, _ := m.examsColWidths()
				if msg.Button == tea.MouseRight || (msg.X >= layoutLeftPad+2 && msg.X < layoutLeftPad+2+readyW) {
					id := exams[idx].ID
					if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						if !d.ToggleExamPreparedByID(id, now) {
							return "", errRecordNotFound
						}
						return m.tr.Status.ExamToggled, nil
					}) {
						m.selectExamByID(id)
					}
				}
			}

		case tabStats:
			total := m.statsItemCount()
			start, end := visibleWindow(total, m.statCursor, m.statsMaxRows())
			if idx := start + relRow; idx >= start && idx < end {
				alreadySelected := m.statCursor == idx
				m.statCursor = idx
				if msg.Button == tea.MouseRight || alreadySelected {
					cmd := m.openCalculatorForSubject(m.currentSelectedSubject(), false)
					return m, cmd
				}
			}

		case tabSchedule:
			if !m.scheduleGrid {
				lessons := m.visibleLessons()
				start, end := visibleWindow(len(lessons), m.lessonCursor, m.scheduleMaxRows())
				if idx := start + relRow; idx >= start && idx < end {
					m.lessonCursor = idx
				}
			}
		}
	}

	return m, nil
}
