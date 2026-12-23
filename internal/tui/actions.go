package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

func (m *Model) cycleWeightProfile() {
	next := domain.NextWeightProfile(m.diary.Settings.WeightProfile)
	msg := fmt.Sprintf(m.tr.Scales.StatusWeightProf, m.tr.WeightProfileLabel(next))
	m.commitMutation(func() {
		m.diary.Settings.WeightProfile = next
	}, msg)
}

func (m *Model) cycleGradingScale() {
	next := domain.NextGradingScale(m.diary.ActiveYearConfig().GradingScale)
	msg := fmt.Sprintf(m.tr.Scales.StatusScaleChanged, m.tr.GradingScaleLabel(next))
	m.commitMutation(func() {
		m.diary.UpdateActiveYearConfig(func(yc *domain.YearConfig) {
			yc.ApplyGradingScale(next)
		}, m.now())
	}, msg)
}

func (m *Model) cycleScheduleWeek() {
	m.scheduleWeek = (m.scheduleWeek + 1) % 3
	m.lessonCursor = 0
	m.clampCursors()
	m.setStatus(fmt.Sprintf(m.tr.Schedule.StatusWeekSet, m.tr.Schedule.WeekParityLabels[m.scheduleWeek]), false)
}

func (m *Model) cycleHomeworkTagFilter() {
	tags := m.diary.AllHomeworkTags()
	if len(tags) == 0 {
		m.filters.hwTag = ""
		m.setStatus(m.tr.Homework.StatusNoTags, true)
		return
	}
	if m.filters.hwTag == "" {
		m.filters.hwTag = tags[0]
	} else {
		nextIdx := -1
		for i, tg := range tags {
			if tg == m.filters.hwTag {
				nextIdx = i + 1
				break
			}
		}
		if nextIdx < 0 || nextIdx >= len(tags) {
			m.filters.hwTag = ""
		} else {
			m.filters.hwTag = tags[nextIdx]
		}
	}
	m.clearSelections()
	m.clampCursors()
	if m.filters.hwTag == "" {
		m.setStatus(m.tr.Homework.StatusTagFilterOff, false)
	} else {
		m.setStatus(fmt.Sprintf(m.tr.Homework.StatusTagFilterOn, m.filters.hwTag), false)
	}
}

func (m *Model) cycleTheme() {
	names := m.themeReg.Names()
	idx := 0
	for i, name := range names {
		if strings.EqualFold(name, m.theme.Name) {
			idx = i
			break
		}
	}
	next := names[(idx+1)%len(names)]
	m.commitUpdate(false, func(d *domain.Diary) (string, error) {
		d.Settings.Theme = next
		return fmt.Sprintf(m.tr.Status.ThemeSet, next), nil
	})
}

func (m *Model) toggleLanguage() {
	next := i18n.NextLang(m.diary.Settings.Language)
	prevOverride := m.overrideLanguage
	m.overrideLanguage = false
	if m.commitUpdate(false, func(d *domain.Diary) (string, error) {
		d.Settings.Language = next
		return fmt.Sprintf(i18n.Get(next).Status.LangSet, i18n.Get(next).LangName), nil
	}) {
		m.diary.Settings.Language = next
		m.syncPreferences()
	} else {
		m.overrideLanguage = prevOverride
	}
}

func (m *Model) toggleNotifications() {
	m.commitUpdate(false, func(d *domain.Diary) (string, error) {
		d.Settings.Notifications = !d.Settings.Notifications
		if d.Settings.Notifications {
			return m.tr.Focus.StatusNotifOn, nil
		}
		return m.tr.Focus.StatusNotifOf, nil
	})
}

func (m *Model) toggleDraftPreview() {
	m.includeDrafts = !m.includeDrafts
	m.clampCursors()
	if m.includeDrafts {
		m.setStatus(m.tr.Grades.StatusDraftsOn, false)
	} else {
		m.setStatus(m.tr.Grades.StatusDraftsOff, false)
	}
}

func (m *Model) createBackup() {
	if m.store == nil {
		m.setStatus(m.tr.Errors.NoStorage, true)
		return
	}
	path, err := m.store.Backup()
	if err != nil {
		m.setStatus(fmt.Sprintf(m.tr.Status.BackupErr, err), true)
		return
	}
	m.setStatus(fmt.Sprintf(m.tr.Status.BackupOK, path), false)
}

func (m *Model) toggleHomeworkComplete(id int) {
	now := m.now()
	var spawned bool
	var spawnedID int
	ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
		toggled, sp, spID := d.ToggleHomeworkByID(id, now)
		if !toggled {
			return "", errRecordNotFound
		}
		spawned = sp
		spawnedID = spID
		if spawned {
			if nextHW, found := d.GetHomeworkByID(spawnedID); found {
				return fmt.Sprintf(m.tr.Homework.StatusSpawnedFmt, nextHW.DueDate), nil
			}
		}
		return m.tr.Homework.StatusToggled, nil
	})
	if !ok {
		return
	}
	if spawned {
		m.selectHWByID(spawnedID)
	} else if !m.hideDoneHW {
		m.selectHWByID(id)
	}
}

func (m *Model) yankText(label, text string) tea.Cmd {
	text = strings.TrimSpace(text)
	if text == "" {
		m.setStatus(m.tr.Status.CopyEmpty, true)
		return nil
	}
	if m.copyFn != nil {
		if err := m.copyFn(text); err == nil {
			m.setStatus(fmt.Sprintf(m.tr.Status.Copied, truncate(label, 42)), false)
			return nil
		}
	}
	m.setStatus(fmt.Sprintf(m.tr.Status.Copied, truncate(label, 42)), false)
	return tea.SetClipboard(text)
}

func (m *Model) yankCurrentContext() tea.Cmd {
	now := m.now()
	yc := m.diary.EffectiveYearConfig(m.periodFilter)
	scale := yc.GradingScale

	switch m.tab {
	case tabDashboard:
		dash := m.cachedDashboard(now)
		var b strings.Builder
		fmt.Fprintf(&b, "%s (%s) — %s (%s)", m.diary.Owner, m.diary.ActiveYear(), domain.FormatAverage(dash.OverallAvg, scale), m.tr.PeriodLabel(m.periodFilter, yc.PeriodMode))
		if len(dash.TodayLessons) > 0 {
			b.WriteString("\n")
			for i, l := range dash.TodayLessons {
				if endStr := m.diary.LessonEndTime(l.StartTime); endStr != "" {
					fmt.Fprintf(&b, "%d. %s–%s %s\n", i+1, l.StartTime, endStr, l.Subject)
				} else {
					fmt.Fprintf(&b, "%d. %s %s\n", i+1, l.StartTime, l.Subject)
				}
			}
		}
		return m.yankText(m.diary.Owner, b.String())

	case tabGrades:
		entries := m.visibleGrades()
		if len(entries) == 0 || m.gradeCursor < 0 || m.gradeCursor >= len(entries) {
			m.setStatus(m.tr.Status.CopyEmpty, true)
			return nil
		}
		e := entries[m.gradeCursor]
		if e.IsRemark {
			r := e.Remark
			text := fmt.Sprintf("[%s] [!] %s: %s", r.Date.Format("2006-01-02"), r.Subject, r.Text)
			return m.yankText(r.Subject, text)
		}
		g := e.Grade
		text := fmt.Sprintf("[%s] %s: %s (×%s) %s", g.Date.Format("2006-01-02"), g.Subject, domain.FormatGradeValue(g.Value100, scale), domain.FormatWeight(g.Weight), g.Comment)
		return m.yankText(g.Subject, strings.TrimSpace(text))

	case tabHomework:
		hws := m.visibleHomeworks(now)
		if len(hws) == 0 || m.hwCursor < 0 || m.hwCursor >= len(hws) {
			m.setStatus(m.tr.Status.CopyEmpty, true)
			return nil
		}
		h := hws[m.hwCursor]
		return m.yankText(h.Subject, fmt.Sprintf("%s (%s): %s", h.Subject, h.DueDate, h.Task))

	case tabExams:
		exams := m.visibleExams(now)
		if len(exams) == 0 || m.examCursor < 0 || m.examCursor >= len(exams) {
			m.setStatus(m.tr.Status.CopyEmpty, true)
			return nil
		}
		ex := exams[m.examCursor]
		text := fmt.Sprintf("[%s] %s (%s): %s", ex.Kind, ex.Subject, ex.Date, ex.Title)
		if ex.Notes != "" {
			text += " — " + ex.Notes
		}
		return m.yankText(ex.Subject, text)

	case tabStats:
		if m.statsCompare {
			rows := m.compareRows(now)
			if len(rows) == 0 || m.statCursor < 0 || m.statCursor >= len(rows) {
				m.setStatus(m.tr.Status.CopyEmpty, true)
				return nil
			}
			r := rows[m.statCursor]
			if m.statsCompareYears {
				if yA, yB, ok := m.compareYearPair(); ok {
					sA := m.diary.YearConfigFor(yA).GradingScale
					sB := m.diary.YearConfigFor(yB).GradingScale
					if sA != sB {
						return m.yankText(r.Subject, fmt.Sprintf("%s: %s → %s", r.Subject, domain.FormatAverage(r.AvgA, sA), domain.FormatAverage(r.AvgB, sB)))
					}
				}
			}
			return m.yankText(r.Subject, fmt.Sprintf("%s: %.2f → %.2f (%+.2f)", r.Subject, r.AvgA, r.AvgB, r.Delta))
		}
		if m.statsMatrix {
			rows := m.visibleAnnualMatrix()
			if len(rows) == 0 || m.statCursor < 0 || m.statCursor >= len(rows) {
				m.setStatus(m.tr.Status.CopyEmpty, true)
				return nil
			}
			r := rows[m.statCursor]
			activeScale := m.diary.ActiveYearConfig().GradingScale
			if !r.HasAnnual {
				return m.yankText(r.Subject, fmt.Sprintf("%s: —", r.Subject))
			}
			return m.yankText(r.Subject, fmt.Sprintf("%s: Year %s («%s»)", r.Subject, domain.FormatAverage(r.YearWeighted, activeScale), domain.FormatGradeValue(r.AnnualGrade100, activeScale)))
		}
		stats := m.visibleSubjectStats(now)
		if len(stats) == 0 || m.statCursor < 0 || m.statCursor >= len(stats) {
			m.setStatus(m.tr.Status.CopyEmpty, true)
			return nil
		}
		s := stats[m.statCursor]
		return m.yankText(s.Subject, fmt.Sprintf("%s: %s («%s», %d grades)", s.Subject, domain.FormatAverage(s.Average, scale), domain.FormatGradeValue(s.PeriodGrade100, scale), s.Count))

	case tabSchedule:
		lessons := m.visibleLessons()
		if len(lessons) == 0 {
			m.setStatus(m.tr.Status.CopyEmpty, true)
			return nil
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%s (%s):\n", m.tr.Nav.Weekdays[m.dayCursor], m.tr.Schedule.WeekParityLabels[m.scheduleWeek])
		for i, l := range lessons {
			room := ""
			if l.Room != "" {
				room = fmt.Sprintf(" (%s %s)", m.tr.Dash.RoomShort, l.Room)
			}
			timeStr := l.StartTime
			if endStr := m.diary.LessonEndTime(l.StartTime); endStr != "" {
				timeStr = fmt.Sprintf("%s–%s", l.StartTime, endStr)
			}
			num := i + 1
			if bellNum := m.diary.LessonBellNumber(l.StartTime); bellNum > 0 {
				num = bellNum
			}
			fmt.Fprintf(&b, "%d. %s %s%s\n", num, timeStr, l.Subject, room)
		}
		return m.yankText(m.tr.Nav.Weekdays[m.dayCursor], b.String())

	case tabFocus:
		study := m.cachedStudyAnalytics(now)
		text := fmt.Sprintf("%s • %s • %s",
			fmt.Sprintf(m.tr.Focus.TodayLabel, m.tr.FormatDuration(study.TodayMinutes)),
			fmt.Sprintf(m.tr.Focus.WeekLabel, m.tr.FormatDuration(study.WeekMinutes)),
			fmt.Sprintf(m.tr.Focus.StreakLabel, study.StreakDays),
		)
		return m.yankText(m.tr.Focus.Title, text)

	default:
		return m.yankText(m.diary.Owner, fmt.Sprintf("%s — %s", m.diary.Owner, domain.FormatAverage(m.cachedOverallAverage(), scale)))
	}
}

func (m *Model) moveCursor(delta int) {
	now := m.now()
	switch m.tab {
	case tabDashboard:
		n := len(m.dashboardInteractiveItems(now))
		if n > 0 {
			m.dashCursor = max(0, min(n-1, m.dashCursor+delta))
		}
	case tabGrades:
		n := len(m.visibleGrades())
		if n > 0 {
			m.gradeCursor = max(0, min(n-1, m.gradeCursor+delta))
		}
	case tabHomework:
		n := len(m.visibleHomeworks(now))
		if n > 0 {
			m.hwCursor = max(0, min(n-1, m.hwCursor+delta))
		}
	case tabExams:
		n := len(m.visibleExams(now))
		if n > 0 {
			m.examCursor = max(0, min(n-1, m.examCursor+delta))
		}
	case tabStats:
		n := m.statsItemCount()
		if n > 0 {
			m.statCursor = max(0, min(n-1, m.statCursor+delta))
		}
	case tabFocus:
		n := len(m.diary.RecentStudySessions(m.filters.searchQuery))
		if n > 0 {
			m.focus.sessionCursor = max(0, min(n-1, m.focus.sessionCursor+delta))
		}
	case tabSchedule:
		if !m.scheduleGrid {
			n := len(m.visibleLessons())
			if n > 0 {
				m.lessonCursor = max(0, min(n-1, m.lessonCursor+delta))
			}
		}
	}
}

func (m *Model) jumpCursorEdge(toEnd bool) {
	if toEnd {
		m.moveCursor(100000)
	} else {
		m.moveCursor(-100000)
	}
}

func (m Model) halfPageStep() int {
	switch m.tab {
	case tabGrades:
		return max(3, m.gradesMaxRows()/2)
	case tabHomework:
		return max(3, m.hwMaxRows()/2)
	case tabExams:
		return max(3, m.examsMaxRows()/2)
	case tabStats:
		return max(3, m.statsMaxRows()/2)
	case tabSchedule:
		return max(3, m.scheduleMaxRows()/2)
	default:
		return 5
	}
}

func (m *Model) activateDashItem(now time.Time) tea.Cmd {
	item, ok := m.selectedDashItem(now)
	if !ok {
		return nil
	}
	switch item.kind {
	case dashItemQueueHW:
		m.switchTab(tabHomework)
		m.hideDoneHW = false
		m.selectHWByID(item.id)
	case dashItemQueueExam:
		m.switchTab(tabExams)
		m.hidePastExams = false
		m.selectExamByID(item.id)
	case dashItemRiskSubject:
		return m.openSubjectCardOverlay(item.subject)
	case dashItemTodayLesson:
		if item.id < 0 {
			return m.openOverridesOverlay()
		}
		todayDay := int(now.Weekday()) - 1
		if todayDay >= 0 && todayDay < domain.WeekdayCount {
			m.switchTab(tabSchedule)
			m.dayCursor = todayDay
			m.scheduleWeek = domain.CurrentWeekParity(now)
			m.selectLessonByID(item.id)
		}
	}
	return nil
}

func (m *Model) toggleDashItemDone(now time.Time) {
	item, ok := m.selectedDashItem(now)
	if !ok {
		return
	}
	switch item.kind {
	case dashItemQueueHW:
		m.toggleHomeworkComplete(item.id)
	case dashItemQueueExam:
		m.commitUpdate(true, func(d *domain.Diary) (string, error) {
			if !d.ToggleExamPreparedByID(item.id, now) {
				return "", errRecordNotFound
			}
			return m.tr.Status.ExamToggled, nil
		})
	}
}

func (m Model) frozenPeriodLabelForGrades(d *domain.Diary, gradeIDs []int) string {
	for _, id := range gradeIDs {
		if g, ok := d.GetGradeByID(id); ok && d.IsPeriodFrozenForYear(g.AcademicYear, g.Period) {
			yc := d.YearConfigFor(g.AcademicYear)
			return m.tr.PeriodLabel(g.Period, yc.PeriodMode)
		}
	}
	yc := d.ActiveYearConfig()
	return m.tr.PeriodLabel(m.periodFilter, yc.PeriodMode)
}
