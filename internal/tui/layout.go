package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

// ── Cached Domain Accessors ──────────────────────────────────────────────────

func (m Model) cachedDashboard(now time.Time) domain.DashboardSummary {
	return m.cache.Dashboard(m.diary, m.periodFilter, now, m.includeDrafts, m.attendanceWarnThreshold())
}

func (m Model) cachedSubjectStats(now time.Time) []domain.SubjectStat {
	return m.cache.SubjectStats(m.diary, m.periodFilter, m.filters.searchQuery, m.includeDrafts, now)
}

func (m Model) cachedSubjectStatsFor(period int, query string, includeDrafts bool, now time.Time) []domain.SubjectStat {
	return m.cache.SubjectStats(m.diary, period, query, includeDrafts, now)
}

func (m Model) cachedCategoryStats(subject string) []domain.CategoryStat {
	return m.cache.CategoryStats(m.diary, m.periodFilter, subject, m.includeDrafts)
}

func (m Model) cachedAnnualMatrix() []domain.AnnualSubjectRow {
	return m.cache.AnnualMatrix(m.diary, m.filters.searchQuery, m.includeDrafts)
}

func (m Model) cachedSmartQueue(now time.Time) []domain.ActionItem {
	return m.cache.SmartQueue(m.diary, m.periodFilter, m.includeDrafts, now)
}

func (m Model) cachedStudyAnalytics(now time.Time) domain.StudySummary {
	return m.cache.StudyAnalytics(m.diary, now)
}

func (m Model) cachedStudyMinutesByTarget() map[domain.StudyTargetKey]int {
	return m.cache.StudyMinutesByTarget(m.diary)
}

func (m Model) cachedOverallAverage() float64 {
	return m.cache.OverallAverage(m.diary, m.periodFilter, m.includeDrafts)
}

func (m Model) cachedWeeklyAverages(subject string, maxWeeks int) []domain.WeeklyPoint {
	return m.cache.WeeklyAverages(m.diary, m.periodFilter, subject, maxWeeks, m.includeDrafts)
}

func (m Model) cachedStudyHeatmap(now time.Time, weeks int, subject string) domain.StudyHeatmap {
	return m.cache.StudyHeatmap(m.diary, now, weeks, subject)
}

func (m Model) cachedMonthCalendar(year int, month time.Month, now time.Time) domain.MonthCalendarData {
	return m.cache.MonthCalendar(m.diary, year, month, now)
}

func (m Model) cachedAttendanceAnalytics() domain.AttendanceSummary {
	return m.cache.AttendanceAnalytics(m.diary, m.periodFilter, m.attendanceWarnThreshold())
}

func (m Model) cachedScheduleConflicts() []domain.ScheduleConflict {
	return m.cache.ScheduleConflicts(m.diary)
}

func (m Model) cachedLiveLessonStatus(now time.Time) domain.LiveLessonInfo {
	return m.cache.LiveLessonStatus(m.diary, now)
}

func (m Model) cachedYearSummaries() []domain.YearSummary {
	return m.cache.YearSummaries(m.diary, m.includeDrafts)
}

// ── Dashboard Interactive Items & Responsive Viewport Geometry ───────────────

func (m Model) dashboardInteractiveItems(now time.Time) []dashItem {
	dash := m.cachedDashboard(now)
	items := make([]dashItem, 0, 14)
	if !dash.IsArchiveYear {
		limit := min(6, len(dash.SmartQueue))
		for i := range limit {
			it := dash.SmartQueue[i]
			kind := dashItemQueueHW
			if it.Kind == domain.TargetKindExam {
				kind = dashItemQueueExam
			}
			items = append(items, dashItem{
				kind:    kind,
				id:      it.ID,
				subject: it.Subject,
				title:   it.Title,
			})
		}
	}
	for _, st := range dash.RiskSubjects {
		items = append(items, dashItem{
			kind:    dashItemRiskSubject,
			subject: st.Subject,
		})
	}
	if !dash.IsArchiveYear {
		for _, l := range dash.TodayLessons {
			items = append(items, dashItem{
				kind:    dashItemTodayLesson,
				id:      l.ID,
				subject: l.Subject,
			})
		}
	}
	return items
}

func (m Model) selectedDashItem(now time.Time) (dashItem, bool) {
	items := m.dashboardInteractiveItems(now)
	if len(items) == 0 || m.dashCursor < 0 || m.dashCursor >= len(items) {
		return dashItem{}, false
	}
	return items[m.dashCursor], true
}

func (m Model) isCompact() bool {
	return m.width < compactWidth
}

func (m Model) availableContentWidth() int {
	return max(24, m.width-layoutLeftPad*2)
}

// fullWidth returns the full responsive content width for primary tabs (Dashboard, Focus, Settings, Charts).
func (m Model) fullWidth() int {
	pad := layoutLeftPad * 2
	if m.width < 56 {
		pad = 4
	}
	return max(24, m.width-pad)
}

// boxWidth returns a scaled width for modals/dialogs, expanding smoothly on wider terminals while staying readable.
func (m Model) boxWidth(preferred int) int {
	avail := m.fullWidth()
	if avail <= preferred {
		return avail
	}
	expanded := min(avail, max(preferred, (avail*82)/100))
	return min(expanded, preferred+36)
}

func (m Model) tabBarRowY() int {
	return headerBarY + len(m.renderedHeaderRows()) + 1
}

func (m Model) contentStartY() int {
	return m.tabBarRowY() + len(m.renderedTabRows()) + 1
}

func (m Model) scheduleDayRowY() int {
	return m.contentStartY()
}

func (m Model) tableFirstRowYForTab(tab activeTab) int {
	switch tab {
	case tabSchedule:
		if m.scheduleGrid {
			return m.contentStartY() + 3
		}
		return m.contentStartY() + len(m.renderedScheduleBarRows()) + 1 + lipgloss.Height(m.scheduleTableHeader())
	case tabGrades:
		return m.contentStartY() + 2 + lipgloss.Height(m.gradesTableHeader())
	case tabHomework:
		return m.contentStartY() + 2 + lipgloss.Height(m.homeworkTableHeader())
	case tabExams:
		return m.contentStartY() + 2 + lipgloss.Height(m.examsTableHeader())
	case tabStats:
		if m.statsCompare {
			return m.contentStartY() + 2 + lipgloss.Height(m.statsCompareTableHeader())
		}
		if m.statsMatrix {
			return m.contentStartY() + 2 + lipgloss.Height(m.statsMatrixTableHeader())
		}
		return m.contentStartY() + 2 + lipgloss.Height(m.statsTableHeader())
	default:
		return m.contentStartY() + 4
	}
}

func (m Model) tableFirstRowRowY() int {
	return m.tableFirstRowYForTab(m.tab)
}

func (m Model) chromeExtraLines() int {
	return max(0, m.contentStartY()-5)
}

func (m Model) gradesMaxRows() int   { return max(5, m.height-16-m.chromeExtraLines()) }
func (m Model) hwMaxRows() int       { return max(5, m.height-16-m.chromeExtraLines()) }
func (m Model) examsMaxRows() int    { return max(5, m.height-16-m.chromeExtraLines()) }
func (m Model) scheduleMaxRows() int { return max(5, m.height-16-m.chromeExtraLines()) }
func (m Model) focusMaxRows() int    { return max(4, m.height-27-m.chromeExtraLines()) }

func (m Model) statsMaxRows() int {
	if m.statsMatrix || m.statsCompare {
		return max(5, m.height-18-m.chromeExtraLines())
	}
	return max(4, m.height-34-m.chromeExtraLines())
}

// ── Multi-Select & Filter Helpers ────────────────────────────────────────────

func (m *Model) clearSelections() {
	clear(m.selGrades)
	clear(m.selHW)
	clear(m.selExams)
}

func (m Model) selectionCountForTab(tab activeTab) int {
	switch tab {
	case tabGrades:
		return len(m.selGrades)
	case tabHomework:
		return len(m.selHW)
	case tabExams:
		return len(m.selExams)
	default:
		return 0
	}
}

func (m Model) selectedGradeIDs() (gradeIDs, remarkIDs []int) {
	for k := range m.selGrades {
		if k.isRemark {
			remarkIDs = append(remarkIDs, k.id)
		} else {
			gradeIDs = append(gradeIDs, k.id)
		}
	}
	return gradeIDs, remarkIDs
}

func (m Model) selectedHWIDs() []int {
	ids := make([]int, 0, len(m.selHW))
	for id := range m.selHW {
		ids = append(ids, id)
	}
	return ids
}

func (m Model) selectedExamIDs() []int {
	ids := make([]int, 0, len(m.selExams))
	for id := range m.selExams {
		ids = append(ids, id)
	}
	return ids
}

func (m *Model) switchTab(t activeTab) {
	m.pendingG = false
	if m.tab != t {
		m.clearSelections()
		m.tab = t
	}
}

func (m *Model) notifyQuickFilter(label string, active bool) {
	if active {
		m.setStatus(fmt.Sprintf(m.tr.Stats.StatusQFilterOn, label), false)
	} else {
		m.setStatus(fmt.Sprintf(m.tr.Stats.StatusQFilterOff, label), false)
	}
}

func (m *Model) clearAllFilters() {
	m.filters.clearAll()
	m.clearSelections()
	m.clampCursors()
}

func (m Model) activeQuickFilterSummary() string {
	tags := make([]string, 0, 7)
	if m.filters.hwTag != "" {
		tags = append(tags, fmt.Sprintf(m.tr.Homework.QFilterTagFmt, m.filters.hwTag))
	}
	if m.filters.onlyDraftGrades {
		tags = append(tags, m.tr.Stats.QFilterDrafts)
	}
	if m.filters.onlyRemarks {
		tags = append(tags, m.tr.Grades.QFilterRemarks)
	}
	if m.filters.onlyOverdueHW {
		tags = append(tags, m.tr.Stats.QFilterOverdueHW)
	}
	if m.filters.onlyPriorityHW {
		tags = append(tags, m.tr.Stats.QFilterPrioHW)
	}
	if m.filters.onlyExams7d {
		tags = append(tags, m.tr.Stats.QFilterExams7d)
	}
	if m.filters.onlyRiskStats {
		tags = append(tags, m.tr.Stats.QFilterRiskStats)
	}
	return strings.Join(tags, " • ")
}

// ── Visible Collection Filters & Cursor Management ───────────────────────────

func (m Model) visibleGrades() []domain.GradeListEntry {
	entries := m.diary.FilterGradesAndRemarks(m.periodFilter, m.filters.searchQuery, m.sortMode)
	droppedIDs := m.diary.DroppedGradeIDs(m.periodFilter, m.includeDrafts)
	if len(droppedIDs) > 0 {
		for i := range entries {
			if !entries[i].IsRemark && droppedIDs[entries[i].Grade.ID] {
				entries[i].Dropped = true
			}
		}
	}
	if !m.filters.onlyDraftGrades && !m.filters.onlyRemarks {
		return entries
	}
	out := make([]domain.GradeListEntry, 0, len(entries))
	for _, e := range entries {
		if m.filters.onlyRemarks && !e.IsRemark {
			continue
		}
		if m.filters.onlyDraftGrades && (e.IsRemark || !e.Grade.Draft) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func (m Model) visibleLessons() []domain.Lesson {
	return m.diary.LessonsForDay(m.dayCursor, m.scheduleWeek)
}

func (m Model) visibleHomeworks(now time.Time) []domain.Homework {
	hws := m.diary.FilterHomeworksByTag(m.filters.searchQuery, m.filters.hwTag, m.hideDoneHW)
	if !m.filters.onlyOverdueHW && !m.filters.onlyPriorityHW {
		return hws
	}
	out := make([]domain.Homework, 0, len(hws))
	for _, h := range hws {
		if m.filters.onlyOverdueHW {
			days, ok := domain.DaysUntilDue(h.DueDate, now)
			if h.Done || !ok || days >= 0 {
				continue
			}
		}
		if m.filters.onlyPriorityHW && !h.Priority {
			continue
		}
		out = append(out, h)
	}
	return out
}

func (m Model) visibleExams(now time.Time) []domain.Exam {
	exams := m.diary.FilterExams(m.filters.searchQuery, m.hidePastExams, now)
	if !m.filters.onlyExams7d {
		return exams
	}
	out := make([]domain.Exam, 0, len(exams))
	for _, ex := range exams {
		days, ok := domain.DaysUntilDue(ex.Date, now)
		if !ok || days < 0 || days > 7 {
			continue
		}
		out = append(out, ex)
	}
	return out
}

func (m Model) visibleSubjectStats(now time.Time) []domain.SubjectStat {
	raw := m.cachedSubjectStats(now)
	stats := slices.Clone(raw)
	if m.filters.onlyRiskStats {
		spec := m.diary.EffectiveYearConfig(m.periodFilter).ScaleSpec()
		filtered := make([]domain.SubjectStat, 0, len(stats))
		for _, s := range stats {
			belowGoal := s.PersonalGoal100 >= spec.MinGoal100 && !s.GoalMet
			drifting := s.HasDrift && s.Drift30d <= -spec.DriftThreshold
			if s.Tier <= 1 || belowGoal || drifting || len(s.Anomalies) > 0 {
				filtered = append(filtered, s)
			}
		}
		stats = filtered
	}
	if m.statsSort != domain.StatsSortSubject {
		domain.SortSubjectStats(stats, m.statsSort)
	}
	return stats
}

func (m Model) visibleAnnualMatrix() []domain.AnnualSubjectRow {
	rows := m.cachedAnnualMatrix()
	if !m.filters.onlyRiskStats {
		return rows
	}
	spec := m.diary.ActiveYearConfig().ScaleSpec()
	out := make([]domain.AnnualSubjectRow, 0, len(rows))
	for _, r := range rows {
		belowGoal := r.HasAnnual && r.PersonalGoal100 >= spec.MinGoal100 && r.AnnualGrade100 < r.PersonalGoal100
		if (r.HasAnnual && r.AnnualTier <= 1) || belowGoal {
			out = append(out, r)
		}
	}
	return out
}

func (m Model) comparePeriodPair() (int, int) {
	yc := m.diary.ActiveYearConfig()
	maxP := yc.PeriodCount()
	pairCount := max(1, maxP-1)
	if m.comparePairIdx >= 0 && m.comparePairIdx < pairCount {
		return m.comparePairIdx + 1, m.comparePairIdx + 2
	}
	pB := m.periodFilter
	if pB < 2 || pB > maxP {
		pB = min(maxP, max(2, m.diary.PeriodForDate(m.diary.ActiveYear(), m.now())))
	}
	return pB - 1, pB
}

func (m Model) compareYearPair() (string, string, bool) {
	n := len(m.diary.Years)
	if n < 2 {
		return "", "", false
	}
	pairCount := n - 1
	idx := m.comparePairIdx
	if idx < 0 || idx >= pairCount {
		idx = pairCount - 1
	}
	return m.diary.Years[idx].Year, m.diary.Years[idx+1].Year, true
}

func (m *Model) stepComparePair(delta int) {
	if m.statsCompareYears {
		pairCount := len(m.diary.Years) - 1
		if pairCount < 1 {
			return
		}
		cur := m.comparePairIdx
		if cur < 0 || cur >= pairCount {
			cur = pairCount - 1
		}
		m.comparePairIdx = (cur + delta + pairCount) % pairCount
		m.clampCursors()
		return
	}
	pairCount := m.diary.ActiveYearConfig().PeriodCount() - 1
	if pairCount < 1 {
		return
	}
	pA, _ := m.comparePeriodPair()
	cur := max(0, min(pairCount-1, pA-1))
	m.comparePairIdx = (cur + delta + pairCount) % pairCount
	m.clampCursors()
}

func (m Model) compareRows(now time.Time) []domain.PeriodDeltaRow {
	if m.statsCompareYears {
		yA, yB, ok := m.compareYearPair()
		if !ok {
			return nil
		}
		return m.diary.CompareYears(yA, yB, m.includeDrafts, now)
	}
	pA, pB := m.comparePeriodPair()
	return m.diary.ComparePeriods(pA, pB, m.includeDrafts, now)
}

func (m Model) statsItemCount() int {
	if m.statsCompare {
		return len(m.compareRows(m.now()))
	}
	if m.statsMatrix {
		return len(m.visibleAnnualMatrix())
	}
	return len(m.visibleSubjectStats(m.now()))
}

func (m *Model) clampCursors() {
	now := m.now()

	if n := len(m.dashboardInteractiveItems(now)); n == 0 {
		m.dashCursor = 0
	} else {
		m.dashCursor = max(0, min(n-1, m.dashCursor))
	}

	if n := len(m.visibleGrades()); n == 0 {
		m.gradeCursor = 0
	} else {
		m.gradeCursor = max(0, min(n-1, m.gradeCursor))
	}

	if n := len(m.visibleHomeworks(now)); n == 0 {
		m.hwCursor = 0
	} else {
		m.hwCursor = max(0, min(n-1, m.hwCursor))
	}

	if n := len(m.visibleExams(now)); n == 0 {
		m.examCursor = 0
	} else {
		m.examCursor = max(0, min(n-1, m.examCursor))
	}

	if n := m.statsItemCount(); n == 0 {
		m.statCursor = 0
	} else {
		m.statCursor = max(0, min(n-1, m.statCursor))
	}

	if n := len(m.diary.RecentStudySessions(m.filters.searchQuery)); n == 0 {
		m.focus.sessionCursor = 0
	} else {
		m.focus.sessionCursor = max(0, min(n-1, m.focus.sessionCursor))
	}

	m.syncFocusTarget()
	if m.focus.subject != "" && !slices.Contains(m.diary.UniqueSubjects(), m.focus.subject) {
		m.focus.subject = ""
	}

	if n := len(m.visibleLessons()); n == 0 {
		m.lessonCursor = 0
	} else {
		m.lessonCursor = max(0, min(n-1, m.lessonCursor))
	}
}

func (m *Model) selectEntryByID(isRemark bool, id int) {
	for i, e := range m.visibleGrades() {
		if e.IsRemark == isRemark && e.ID() == id {
			m.gradeCursor = i
			return
		}
	}
	m.clampCursors()
}

func (m *Model) selectHWByID(id int) {
	for i, h := range m.visibleHomeworks(m.now()) {
		if h.ID == id {
			m.hwCursor = i
			return
		}
	}
	m.clampCursors()
}

func (m *Model) selectExamByID(id int) {
	for i, ex := range m.visibleExams(m.now()) {
		if ex.ID == id {
			m.examCursor = i
			return
		}
	}
	m.clampCursors()
}

func (m *Model) selectLessonByID(id int) {
	for i, l := range m.visibleLessons() {
		if l.ID == id {
			m.lessonCursor = i
			return
		}
	}
	m.clampCursors()
}

func (m *Model) selectSessionByID(id int) {
	for i, s := range m.diary.RecentStudySessions(m.filters.searchQuery) {
		if s.ID == id {
			m.focus.sessionCursor = i
			return
		}
	}
	m.clampCursors()
}

func (m Model) currentSelectedSubject() string {
	now := m.now()
	switch m.tab {
	case tabDashboard:
		if item, ok := m.selectedDashItem(now); ok {
			return item.subject
		}
	case tabStats:
		if m.statsCompare {
			rows := m.compareRows(now)
			if m.statCursor >= 0 && m.statCursor < len(rows) {
				return rows[m.statCursor].Subject
			}
			return ""
		}
		if m.statsMatrix {
			rows := m.visibleAnnualMatrix()
			if m.statCursor >= 0 && m.statCursor < len(rows) {
				return rows[m.statCursor].Subject
			}
			return ""
		}
		stats := m.visibleSubjectStats(now)
		if m.statCursor >= 0 && m.statCursor < len(stats) {
			return stats[m.statCursor].Subject
		}
	case tabGrades:
		entries := m.visibleGrades()
		if m.gradeCursor >= 0 && m.gradeCursor < len(entries) {
			return entries[m.gradeCursor].Subject()
		}
	case tabHomework:
		hws := m.visibleHomeworks(now)
		if m.hwCursor >= 0 && m.hwCursor < len(hws) {
			return hws[m.hwCursor].Subject
		}
	case tabExams:
		exams := m.visibleExams(now)
		if m.examCursor >= 0 && m.examCursor < len(exams) {
			return exams[m.examCursor].Subject
		}
	case tabFocus:
		if m.focus.subject != "" {
			return m.focus.subject
		}
	case tabSchedule:
		lessons := m.visibleLessons()
		if m.lessonCursor >= 0 && m.lessonCursor < len(lessons) {
			return lessons[m.lessonCursor].Subject
		}
	}
	return ""
}

// ── Header, Tab Bar & Schedule Bar Layout Builders ───────────────────────────

func wrapHeaderSegments(segs []headerSegment, maxW int, spaceBetween bool) [][]headerSegment {
	if len(segs) == 0 {
		return nil
	}
	rows := make([][]headerSegment, 0, 2)
	var cur []headerSegment
	curW := 0

	for _, s := range segs {
		sw := lipgloss.Width(s.text)
		sepW := 0
		if len(cur) > 0 && spaceBetween {
			sepW = 1
		}
		if len(cur) > 0 && curW+sepW+sw > maxW {
			rows = append(rows, cur)
			cur = nil
			curW = 0
			sepW = 0
		}
		if sepW > 0 {
			cur = append(cur, headerSegment{text: " ", action: headerNone})
			curW++
		}
		cur = append(cur, s)
		curW += sw
	}
	if len(cur) > 0 {
		rows = append(rows, cur)
	}
	return rows
}

func (m Model) renderedHeaderRows() [][]headerSegment {
	now := m.now()
	availW := m.availableContentWidth()
	yc := m.diary.EffectiveYearConfig(m.periodFilter)
	scale := yc.GradingScale
	pMode := yc.PeriodMode

	titleText := m.tr.Nav.AppTitle
	if m.isCompact() {
		titleText = "EDIARY"
	}

	avgStr := domain.FormatAverage(m.cachedOverallAverage(), scale)
	primaryItems := []headerSegment{
		{text: m.theme.AppTitle.Render(titleText), action: headerNone},
		{text: m.theme.Badge.Render(fmt.Sprintf(m.tr.Nav.AvgBadge, avgStr)), action: headerNone},
		{text: m.theme.FilterBadge.Render(m.diary.ActiveYear()), action: headerYear},
		{text: m.theme.PeriodBadge.Render(m.tr.PeriodLabel(m.periodFilter, pMode)), action: headerPeriod},
		{text: m.theme.SimBadge.Render(strings.ToUpper(m.tr.LangCode)), action: headerLang},
	}

	primaryInline := []headerSegment{
		primaryItems[0],
		primaryItems[1],
		primaryItems[2],
		{text: " ", action: headerNone},
		primaryItems[3],
		{text: " ", action: headerNone},
		primaryItems[4],
	}
	primInlineW := 0
	for _, s := range primaryInline {
		primInlineW += lipgloss.Width(s.text)
	}

	secondaryItems := make([]headerSegment, 0, 9)
	if !m.diary.IsOperationalYear() {
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.Soon.Padding(0, 1).Render(m.tr.Nav.ArchiveYearBadge),
			action: headerYear,
		})
	} else {
		live := m.cachedLiveLessonStatus(now)
		if live.OnHoliday {
			secondaryItems = append(secondaryItems, headerSegment{
				text:   m.theme.StatusOK.Padding(0, 1).Render("* " + m.tr.Nav.HolidayBadge),
				action: headerYear,
			})
		} else {
			switch live.State {
			case domain.LiveLessonInClass:
				lbl := m.tr.FormatInClassHeader(live.CurrentLessonNumber, truncate(live.CurrentLesson.Subject, 14), live.MinutesLeft)
				secondaryItems = append(secondaryItems, headerSegment{
					text:   m.theme.FilterBadge.Render(lbl),
					action: headerLiveLesson,
				})
			case domain.LiveLessonBreak:
				nextLbl := truncate(m.tr.FormatLessonShort(live.NextLessonNumber, live.NextLesson.Subject), 14)
				lbl := fmt.Sprintf(m.tr.Bells.BreakHeaderFmt, live.MinutesLeft, nextLbl)
				secondaryItems = append(secondaryItems, headerSegment{
					text:   m.theme.PeriodBadge.Render(lbl),
					action: headerLiveLesson,
				})
			case domain.LiveLessonUpcoming:
				nextLbl := truncate(m.tr.FormatLessonShort(live.NextLessonNumber, live.NextLesson.Subject), 14)
				lbl := fmt.Sprintf(m.tr.Bells.UpcomingHeaderFmt, live.MinutesLeft, nextLbl)
				secondaryItems = append(secondaryItems, headerSegment{
					text:   m.theme.PeriodBadge.Render(lbl),
					action: headerLiveLesson,
				})
			}
		}
	}

	if m.periodFilter > 0 && m.diary.IsPeriodFrozen(m.periodFilter) {
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.StatusOK.Padding(0, 1).Render(m.tr.Periods.FrozenBadge),
			action: headerSnapshots,
		})
	}

	if remCount := m.diary.ActiveRemarkCount(m.periodFilter); remCount > 0 {
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.Urgent.Padding(0, 1).Render(fmt.Sprintf(m.tr.Nav.RemarksBadgeFmt, remCount)),
			action: headerRemarks,
		})
	}
	if unexcused := m.diary.UnexcusedAttendanceCount(m.periodFilter); unexcused > 0 {
		st := m.theme.Soon
		if unexcused >= m.attendanceWarnThreshold() {
			st = m.theme.Urgent
		}
		secondaryItems = append(secondaryItems, headerSegment{
			text:   st.Padding(0, 1).Render(fmt.Sprintf(m.tr.Nav.AttendanceBadgeFmt, unexcused)),
			action: headerAttendance,
		})
	}
	if m.includeDrafts {
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.SimBadge.Render(fmt.Sprintf(m.tr.Nav.DraftsBadgeFmt, m.diary.DraftGradeCount(m.periodFilter))),
			action: headerDrafts,
		})
	}
	if m.focus.running {
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.FilterBadge.Render("● " + m.focus.formatClock()),
			action: headerFocus,
		})
	}
	if qf := m.activeQuickFilterSummary(); qf != "" {
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.PeriodBadge.Render(truncate(qf, min(32, max(12, availW-4)))),
			action: headerQuickFilter,
		})
	}
	if m.filters.searchQuery != "" {
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.FilterBadge.Render(truncate(fmt.Sprintf(m.tr.Nav.FilterBadge, m.filters.searchQuery), max(12, availW-4))),
			action: headerFilter,
		})
	}

	var rows [][]headerSegment
	if primInlineW <= availW {
		if len(secondaryItems) == 0 {
			return [][]headerSegment{primaryInline}
		}
		secRows := wrapHeaderSegments(secondaryItems, availW, true)
		if !m.isCompact() && len(secRows) == 1 {
			secW := 0
			for _, s := range secRows[0] {
				secW += lipgloss.Width(s.text)
			}
			if primInlineW+1+secW <= availW {
				combined := make([]headerSegment, 0, len(primaryInline)+1+len(secRows[0]))
				combined = append(combined, primaryInline...)
				combined = append(combined, headerSegment{text: " ", action: headerNone})
				combined = append(combined, secRows[0]...)
				return [][]headerSegment{combined}
			}
		}
		rows = append(rows, primaryInline)
		rows = append(rows, secRows...)
		return rows
	}

	rows = append(rows, wrapHeaderSegments(primaryItems, availW, true)...)
	if len(secondaryItems) > 0 {
		rows = append(rows, wrapHeaderSegments(secondaryItems, availW, true)...)
	}
	return rows
}

func (m Model) renderedTabBar() []string {
	labels := m.tr.Nav.Tabs
	if m.isCompact() {
		labels = m.tr.Nav.ShortTabs
	}
	out := make([]string, len(labels))
	for i, t := range labels {
		if activeTab(i) == m.tab {
			out[i] = m.theme.TabActive.Render(t)
		} else {
			out[i] = m.theme.TabInactive.Render(t)
		}
	}
	return out
}

func (m Model) renderedTabRows() [][]tabSegment {
	availW := m.availableContentWidth()
	rendered := m.renderedTabBar()
	rows := make([][]tabSegment, 0, 2)
	var cur []tabSegment
	curW := 0

	for i, text := range rendered {
		tw := lipgloss.Width(text)
		if len(cur) > 0 && curW+tw > availW {
			rows = append(rows, cur)
			cur = nil
			curW = 0
		}
		cur = append(cur, tabSegment{text: text, tab: activeTab(i)})
		curW += tw
	}
	if len(cur) > 0 {
		rows = append(rows, cur)
	}
	return rows
}

func (m Model) renderedScheduleDays() []string {
	out := make([]string, len(m.tr.Nav.ShortWeekdays))
	for i, d := range m.tr.Nav.ShortWeekdays {
		if i == m.dayCursor {
			out[i] = m.theme.PeriodBadge.Render(fmt.Sprintf(" %s ", d))
		} else {
			out[i] = m.theme.Muted.Render(fmt.Sprintf(" %s ", d))
		}
	}
	return out
}

func (m Model) renderedScheduleBarRows() [][]scheduleSegment {
	availW := m.availableContentWidth()
	dayRow := make([]scheduleSegment, 0, domain.WeekdayCount+3)
	dayRow = append(dayRow, scheduleSegment{text: m.tr.Nav.DayPrefix, action: schedActionNone})
	for i, chip := range m.renderedScheduleDays() {
		dayRow = append(dayRow, scheduleSegment{text: chip, action: schedActionDay, dayIdx: i})
	}

	weekLabel := m.tr.Schedule.WeekParityLabels[m.scheduleWeek]
	if m.isCompact() {
		weekLabel = m.tr.Schedule.WeekParityShort[m.scheduleWeek]
	}
	weekBadge := scheduleSegment{
		text:   m.theme.SimBadge.Render(fmt.Sprintf(m.tr.Schedule.WeekFilterFmt, weekLabel)),
		action: schedActionWeek,
	}

	dayW := 0
	for _, seg := range dayRow {
		dayW += lipgloss.Width(seg.text)
	}
	weekW := lipgloss.Width(weekBadge.text)

	if dayW+2+weekW <= availW {
		dayRow = append(dayRow, scheduleSegment{text: "  ", action: schedActionNone}, weekBadge)
		return [][]scheduleSegment{dayRow}
	}

	return [][]scheduleSegment{
		dayRow,
		{
			{text: "  ", action: schedActionNone},
			weekBadge,
		},
	}
}
