package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/clipboard"
	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/notify"
	"ediary/internal/storage"
)

const Version = "4.0.0"

// Base layout coordinates (derived dynamically when header/tabs wrap on narrow screens).
const (
	layoutLeftPad = 2
	headerBarY    = 1
	compactWidth  = 80
)

type activeTab int

const (
	tabDashboard activeTab = iota
	tabGrades
	tabHomework
	tabExams
	tabStats
	tabFocus
	tabSchedule
	tabSettings
)

const tabCount = 8

type uiMode int

const (
	modeNormal uiMode = iota
	modeAddGrade
	modeEditGrade
	modeAddHW
	modeEditHW
	modeAddExam
	modeEditExam
	modeAddLesson
	modeEditLesson
	modeAddAttendance
	modeEditAttendance
	modeAddBell
	modeEditBell
	modeAddSubtask
	modeAddYear
	modeEditSubjectNote
	modeRenameSubject
	modeLogStudy
	modeEditSettings
	modeCalculator
	modeBackups
	modePalette
	modeHistory
	modeRemarks
	modeAttendance
	modeBells
	modeSubtasks
	modeYears
	modeCalendar
	modeImportPreview
	modeSnapshots
	modeFilter
	modeExport
	modeImport
	modeHelp
)

type headerAction int

const (
	headerNone headerAction = iota
	headerYear
	headerPeriod
	headerLang
	headerLiveLesson
	headerRemarks
	headerAttendance
	headerDrafts
	headerQuickFilter
	headerFilter
	headerFocus
)

type headerSegment struct {
	text   string
	action headerAction
}

type tabSegment struct {
	text string
	tab  activeTab
}

type scheduleAction int

const (
	schedActionNone scheduleAction = iota
	schedActionDay
	schedActionWeek
)

type scheduleSegment struct {
	text   string
	action scheduleAction
	dayIdx int
}

// clockTickMsg refreshes the live lesson/break status every 30 seconds.
type clockTickMsg time.Time

func scheduleClockTick() tea.Cmd {
	return tea.Tick(30*time.Second, func(t time.Time) tea.Msg {
		return clockTickMsg(t)
	})
}

// Model is the root Bubble Tea v2 application state.
type Model struct {
	diary        *domain.Diary
	history      *domain.History
	store        storage.Store
	cache        *viewCache
	theme        Theme
	tr           i18n.Catalog
	terminalDark bool
	notifyFn     func(title, body string) error
	copyFn       func(text string) error
	nowFn        func() time.Time

	tab  activeTab
	mode uiMode

	periodFilter    int // 0 = all periods, 1..PeriodCount = specific period
	scheduleWeek    int // 0 = all weeks, 1 = odd (numerator), 2 = even (denominator)
	sortMode        domain.GradeSortMode
	searchQuery     string
	hideDoneHW      bool
	hidePastExams   bool
	includeDrafts   bool // true = include draft/forecast grades in live stats
	statsMatrix     bool // true = Period & Annual matrix, false = targets + weekly chart
	chartOverall    bool
	chartCumulative bool

	// Quick hot filters (toggled via 'o' / '!' without opening a modal).
	onlyDraftGrades bool
	onlyRemarks     bool
	onlyOverdueHW   bool
	onlyPriorityHW  bool
	onlyExams7d     bool
	onlyRiskStats   bool

	gradeCursor      int
	hwCursor         int
	examCursor       int
	statCursor       int
	calcCursor       int  // isolated from statCursor so onlyRiskStats never corrupts calculator selection
	calcFiltered     bool // true when calculator was opened under active onlyRiskStats filter
	dayCursor        int
	lessonCursor     int
	bellCursor       int
	subtaskCursor    int
	yearCursor       int
	backupCursor     int
	paletteCursor    int
	historyCursor    int
	remarksCursor    int
	attendanceCursor int
	snapshotCursor   int
	calDate          time.Time

	focus focusState

	editID             int
	editBellNum        int
	subtaskHWID        int
	editIsRemark       bool
	editRemarkResolved bool
	noteSubject        string
	renameSubject      string
	calcWeightIdx      int
	calcScenarios      bool
	calcRemaining      int
	simGrades          []domain.SimulatedGrade
	backups            []storage.BackupInfo
	pendingImport      *storage.ImportPreview

	inputs       []textinput.Model
	focusIndex   int
	paletteInput textinput.Model

	statusMsg string
	isError   bool
	width     int
	height    int
}

// NewModel initializes the TUI state from a loaded diary and storage backend.
func NewModel(d *domain.Diary, store storage.Store) Model {
	todayDay := int(time.Now().Weekday()) - 1
	if todayDay < 0 || todayDay >= domain.WeekdayCount {
		todayDay = 0
	}
	tr := i18n.Get(d.Settings.Language)
	const defaultDark = true
	m := Model{
		diary:           d,
		history:         domain.NewHistory(50),
		store:           store,
		cache:           newViewCache(),
		theme:           NewTheme(d.Settings.Theme, defaultDark),
		tr:              tr,
		terminalDark:    defaultDark,
		notifyFn:        notify.Send,
		copyFn:          clipboard.Write,
		nowFn:           time.Now,
		tab:             tabDashboard,
		mode:            modeNormal,
		scheduleWeek:    domain.WeekAll,
		hidePastExams:   true,
		chartCumulative: true,
		dayCursor:       todayDay,
		focus:           newFocusState(),
		calcRemaining:   4,
		statusMsg:       fmt.Sprintf(tr.StatusLoaded, Version, store.Path(), store.Kind()),
		width:           112,
		height:          40,
	}
	m.resetCalcWeightIdx()
	return m
}

func (m Model) now() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

// SetNowFunc overrides the wall-clock source (useful for deterministic tests and golden snapshots).
func (m *Model) SetNowFunc(fn func() time.Time) {
	if fn == nil {
		m.nowFn = time.Now
	} else {
		m.nowFn = fn
	}
	if m.cache != nil {
		m.cache.Invalidate()
	}
}

// SetIncludeDrafts sets initial draft-forecast preview mode (e.g. from CLI -include-drafts).
func (m *Model) SetIncludeDrafts(include bool) {
	m.includeDrafts = include
	m.clampCursors()
}

// SetNotifyFunc overrides or disables (when nil) the OS notification dispatcher.
func (m *Model) SetNotifyFunc(fn func(title, body string) error) {
	m.notifyFn = fn
}

// SetCopyFunc overrides the clipboard writer (useful for unit tests).
func (m *Model) SetCopyFunc(fn func(text string) error) {
	if fn == nil {
		m.copyFn = clipboard.Write
	} else {
		m.copyFn = fn
	}
}

// SetInitialStatus overrides the startup status bar message (e.g. after DB recovery).
func (m *Model) SetInitialStatus(msg string) {
	if strings.TrimSpace(msg) != "" {
		m.statusMsg = msg
		m.isError = false
	}
}

// Init queries the terminal background color and starts the lightweight 30-second clock ticker.
func (m Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, scheduleClockTick())
}

// Cached domain aggregation accessors.

func (m Model) cachedDashboard(now time.Time) domain.DashboardSummary {
	return m.cache.Dashboard(m.diary, m.periodFilter, now, m.includeDrafts)
}

func (m Model) cachedSubjectStats(now time.Time) []domain.SubjectStat {
	return m.cache.SubjectStats(m.diary, m.periodFilter, m.searchQuery, m.includeDrafts, now)
}

func (m Model) cachedSubjectStatsFor(period int, query string, includeDrafts bool, now time.Time) []domain.SubjectStat {
	return m.cache.SubjectStats(m.diary, period, query, includeDrafts, now)
}

func (m Model) cachedCategoryStats(subject string) []domain.CategoryStat {
	return m.cache.CategoryStats(m.diary, m.periodFilter, subject, m.includeDrafts)
}

func (m Model) cachedAnnualMatrix() []domain.AnnualSubjectRow {
	return m.cache.AnnualMatrix(m.diary, m.searchQuery, m.includeDrafts)
}

func (m Model) cachedSmartQueue(now time.Time) []domain.ActionItem {
	return m.cache.SmartQueue(m.diary, m.periodFilter, m.includeDrafts, now)
}

func (m Model) cachedStudyAnalytics(now time.Time) domain.StudySummary {
	return m.cache.StudyAnalytics(m.diary, now)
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
	return m.cache.AttendanceAnalytics(m.diary, m.periodFilter)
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

// isCompact activates narrow-window layout (<80 columns) for tmux splits and small terminals.
func (m Model) isCompact() bool {
	return m.width < compactWidth
}

func (m Model) availableContentWidth() int {
	return max(24, m.width-layoutLeftPad*2)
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
		return m.contentStartY() + len(m.renderedScheduleBarRows()) + 1 + lipgloss.Height(m.scheduleTableHeader())
	case tabGrades:
		return m.contentStartY() + 2 + lipgloss.Height(m.gradesTableHeader())
	case tabHomework:
		return m.contentStartY() + 2 + lipgloss.Height(m.homeworkTableHeader())
	case tabExams:
		return m.contentStartY() + 2 + lipgloss.Height(m.examsTableHeader())
	case tabStats:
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

func (m *Model) resetCalcWeightIdx() {
	presets := m.diary.Settings.WeightPresets()
	m.calcWeightIdx = 0
	for i, w := range presets {
		if w == 1.0 {
			m.calcWeightIdx = i
			return
		}
	}
}

func (m Model) calcWeight() float64 {
	presets := m.diary.Settings.WeightPresets()
	if len(presets) == 0 {
		return 1.0
	}
	return presets[m.calcWeightIdx%len(presets)]
}

func (m *Model) cycleWeightProfile() {
	next := domain.NextWeightProfile(m.diary.Settings.WeightProfile)
	msg := fmt.Sprintf(m.tr.StatusWeightProf, m.tr.WeightProfileLabel(next))
	m.commitMutation(func() {
		m.diary.Settings.WeightProfile = next
		m.resetCalcWeightIdx()
	}, msg)
}

func (m *Model) cycleGradingScale() {
	next := domain.NextGradingScale(m.diary.Settings.GradingScale)
	msg := fmt.Sprintf(m.tr.StatusScaleChanged, m.tr.GradingScaleLabel(next))
	m.commitMutation(func() {
		m.diary.Settings.ApplyGradingScale(next)
		m.simGrades = nil
	}, msg)
}

func (m *Model) setStatus(msg string, isErr bool) {
	m.statusMsg = msg
	m.isError = isErr
}

// yankText writes text to the native OS clipboard and falls back to terminal OSC 52
// (tea.SetClipboard) when native clipboard binaries are unavailable.
func (m *Model) yankText(label, text string) tea.Cmd {
	text = strings.TrimSpace(text)
	if text == "" {
		m.setStatus(m.tr.StatusCopyEmpty, true)
		return nil
	}
	if m.copyFn != nil {
		if err := m.copyFn(text); err == nil {
			m.setStatus(fmt.Sprintf(m.tr.StatusCopied, truncate(label, 42)), false)
			return nil
		}
	}
	m.setStatus(fmt.Sprintf(m.tr.StatusCopied, truncate(label, 42)), false)
	return tea.SetClipboard(text)
}

func (m *Model) yankCurrentContext() tea.Cmd {
	now := m.now()
	scale := m.diary.Settings.GradingScale
	pMode := m.diary.Settings.PeriodMode

	switch m.tab {
	case tabDashboard:
		dash := m.cachedDashboard(now)
		var b strings.Builder
		fmt.Fprintf(&b, "%s (%s) — %s (%s)", m.diary.Owner, m.diary.ActiveYear(), domain.FormatAverage(dash.OverallAvg, scale), m.tr.PeriodLabel(m.periodFilter, pMode))
		if len(dash.TodayLessons) > 0 {
			b.WriteString("\n")
			for i, l := range dash.TodayLessons {
				endStr := m.diary.LessonEndTime(l.StartTime)
				if endStr != "" {
					fmt.Fprintf(&b, "%d. %s–%s %s\n", i+1, l.StartTime, endStr, l.Subject)
				} else {
					fmt.Fprintf(&b, "%d. %s %s\n", i+1, l.StartTime, l.Subject)
				}
			}
		}
		return m.yankText(m.diary.Owner, b.String())

	case tabGrades:
		entries := m.visibleGrades()
		if len(entries) == 0 || m.gradeCursor >= len(entries) {
			m.setStatus(m.tr.StatusCopyEmpty, true)
			return nil
		}
		e := entries[m.gradeCursor]
		if e.IsRemark {
			r := e.Remark
			text := fmt.Sprintf("[%s] [!] %s: %s", r.Date.Format("2006-01-02"), r.Subject, r.Text)
			return m.yankText(r.Subject, text)
		}
		g := e.Grade
		text := fmt.Sprintf("[%s] %s: %s (×%s) %s", g.Date.Format("2006-01-02"), g.Subject, domain.FormatGradeValue(g.Value, scale), domain.FormatWeight(g.Weight), g.Comment)
		return m.yankText(g.Subject, strings.TrimSpace(text))

	case tabHomework:
		hws := m.visibleHomeworks(now)
		if len(hws) == 0 || m.hwCursor >= len(hws) {
			m.setStatus(m.tr.StatusCopyEmpty, true)
			return nil
		}
		h := hws[m.hwCursor]
		text := fmt.Sprintf("%s (%s): %s", h.Subject, h.DueDate, h.Task)
		return m.yankText(h.Subject, text)

	case tabExams:
		exams := m.visibleExams(now)
		if len(exams) == 0 || m.examCursor >= len(exams) {
			m.setStatus(m.tr.StatusCopyEmpty, true)
			return nil
		}
		ex := exams[m.examCursor]
		text := fmt.Sprintf("[%s] %s (%s): %s", ex.Kind, ex.Subject, ex.Date, ex.Title)
		if ex.Notes != "" {
			text += " — " + ex.Notes
		}
		return m.yankText(ex.Subject, text)

	case tabStats:
		if m.statsMatrix {
			rows := m.visibleAnnualMatrix()
			if len(rows) == 0 || m.statCursor >= len(rows) {
				m.setStatus(m.tr.StatusCopyEmpty, true)
				return nil
			}
			r := rows[m.statCursor]
			text := fmt.Sprintf("%s: Year %s («%s»)", r.Subject, domain.FormatAverage(r.YearWeighted, scale), domain.FormatGradeValue(r.AnnualGrade, scale))
			return m.yankText(r.Subject, text)
		}
		stats := m.visibleSubjectStats(now)
		if len(stats) == 0 || m.statCursor >= len(stats) {
			m.setStatus(m.tr.StatusCopyEmpty, true)
			return nil
		}
		s := stats[m.statCursor]
		text := fmt.Sprintf("%s: %s («%s», %d grades)", s.Subject, domain.FormatAverage(s.Average, scale), domain.FormatGradeValue(s.PeriodGrade, scale), s.Count)
		return m.yankText(s.Subject, text)

	case tabSchedule:
		lessons := m.visibleLessons()
		if len(lessons) == 0 {
			m.setStatus(m.tr.StatusCopyEmpty, true)
			return nil
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%s (%s):\n", m.tr.Weekdays[m.dayCursor], m.tr.WeekParityLabels[m.scheduleWeek])
		for i, l := range lessons {
			room := ""
			if l.Room != "" {
				room = fmt.Sprintf(" (%s %s)", m.tr.RoomShort, l.Room)
			}
			timeStr := l.StartTime
			if endStr := m.diary.LessonEndTime(l.StartTime); endStr != "" {
				timeStr = fmt.Sprintf("%s–%s", l.StartTime, endStr)
			}
			fmt.Fprintf(&b, "%d. %s %s%s\n", i+1, timeStr, l.Subject, room)
		}
		return m.yankText(m.tr.Weekdays[m.dayCursor], b.String())

	case tabFocus:
		study := m.cachedStudyAnalytics(now)
		text := fmt.Sprintf("%s • %s • %s",
			fmt.Sprintf(m.tr.FocusTodayLabel, m.tr.FormatDuration(study.TodayMinutes)),
			fmt.Sprintf(m.tr.FocusWeekLabel, m.tr.FormatDuration(study.WeekMinutes)),
			fmt.Sprintf(m.tr.FocusStreakLabel, study.StreakDays),
		)
		return m.yankText(m.tr.FocusTitle, text)

	default:
		text := fmt.Sprintf("%s — %s", m.diary.Owner, domain.FormatAverage(m.cachedOverallAverage(), scale))
		return m.yankText(m.diary.Owner, text)
	}
}

func (m *Model) notifyQuickFilter(label string, active bool) {
	if active {
		m.setStatus(fmt.Sprintf(m.tr.StatusQFilterOn, label), false)
	} else {
		m.setStatus(fmt.Sprintf(m.tr.StatusQFilterOff, label), false)
	}
}

func (m Model) hasQuickFilter() bool {
	return m.onlyDraftGrades || m.onlyRemarks || m.onlyOverdueHW || m.onlyPriorityHW || m.onlyExams7d || m.onlyRiskStats
}

func (m Model) hasAnyFilter() bool {
	return m.searchQuery != "" || m.hasQuickFilter()
}

func (m *Model) clearAllFilters() {
	m.searchQuery = ""
	m.onlyDraftGrades = false
	m.onlyRemarks = false
	m.onlyOverdueHW = false
	m.onlyPriorityHW = false
	m.onlyExams7d = false
	m.onlyRiskStats = false
	m.calcFiltered = false
	m.clampCursors()
}

func (m Model) activeQuickFilterSummary() string {
	tags := make([]string, 0, 6)
	if m.onlyDraftGrades {
		tags = append(tags, m.tr.QFilterDrafts)
	}
	if m.onlyRemarks {
		tags = append(tags, m.tr.QFilterRemarks)
	}
	if m.onlyOverdueHW {
		tags = append(tags, m.tr.QFilterOverdueHW)
	}
	if m.onlyPriorityHW {
		tags = append(tags, m.tr.QFilterPrioHW)
	}
	if m.onlyExams7d {
		tags = append(tags, m.tr.QFilterExams7d)
	}
	if m.onlyRiskStats {
		tags = append(tags, m.tr.QFilterRiskStats)
	}
	return strings.Join(tags, " • ")
}

func (m *Model) cycleScheduleWeek() {
	m.scheduleWeek = (m.scheduleWeek + 1) % 3
	m.lessonCursor = 0
	m.clampCursors()
	m.setStatus(fmt.Sprintf(m.tr.StatusWeekSet, m.tr.WeekParityLabels[m.scheduleWeek]), false)
}

func (m *Model) syncPreferences() {
	m.theme = NewTheme(m.diary.Settings.Theme, m.terminalDark)
	m.tr = i18n.Get(m.diary.Settings.Language)
	if maxP := m.diary.Settings.PeriodCount(); m.periodFilter > maxP {
		m.periodFilter = 0
	}
	presets := m.diary.Settings.WeightPresets()
	if len(presets) == 0 || m.calcWeightIdx >= len(presets) {
		m.resetCalcWeightIdx()
	}
	for i := range m.inputs {
		m.inputs[i].SetStyles(textinput.DefaultStyles(m.theme.IsDark))
	}
	m.paletteInput.SetStyles(textinput.DefaultStyles(m.theme.IsDark))
	if m.cache != nil {
		m.cache.Invalidate()
	}
}

func (m Model) boxWidth(preferred int) int {
	pad := 6
	if m.width < 56 {
		pad = 4
	}
	avail := max(24, m.width-pad)
	return min(preferred, avail)
}

func (m Model) gradesMaxRows() int   { return max(5, m.height-16-m.chromeExtraLines()) }
func (m Model) hwMaxRows() int       { return max(5, m.height-16-m.chromeExtraLines()) }
func (m Model) examsMaxRows() int    { return max(5, m.height-16-m.chromeExtraLines()) }
func (m Model) scheduleMaxRows() int { return max(5, m.height-16-m.chromeExtraLines()) }
func (m Model) focusMaxRows() int    { return max(4, min(6, m.height-28-m.chromeExtraLines())) }

func (m Model) statsMaxRows() int {
	if m.statsMatrix {
		return max(5, m.height-18-m.chromeExtraLines())
	}
	return max(4, min(6, m.height-35-m.chromeExtraLines()))
}

// visibleGrades returns unified grades + remarks filtered by period, search, sort, drafts, and remarks.
func (m Model) visibleGrades() []domain.GradeListEntry {
	entries := m.diary.FilterGradesAndRemarks(m.periodFilter, m.searchQuery, m.sortMode)
	if !m.onlyDraftGrades && !m.onlyRemarks {
		return entries
	}
	out := make([]domain.GradeListEntry, 0, len(entries))
	for _, e := range entries {
		if m.onlyRemarks && !e.IsRemark {
			continue
		}
		if m.onlyDraftGrades && (e.IsRemark || !e.Grade.Draft) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// visibleLessons returns lessons for the selected weekday and bi-weekly parity filter.
func (m Model) visibleLessons() []domain.Lesson {
	return m.diary.LessonsForDayWeek(m.dayCursor, m.scheduleWeek)
}

// visibleHomeworks applies search, hide-done, overdue-only, and priority-only hot filters.
func (m Model) visibleHomeworks(now time.Time) []domain.Homework {
	hws := m.diary.FilterHomeworks(m.searchQuery, m.hideDoneHW)
	if !m.onlyOverdueHW && !m.onlyPriorityHW {
		return hws
	}
	out := make([]domain.Homework, 0, len(hws))
	for _, h := range hws {
		if m.onlyOverdueHW {
			days, ok := domain.DaysUntilDue(h.DueDate, now)
			if h.Done || !ok || days >= 0 {
				continue
			}
		}
		if m.onlyPriorityHW && !h.Priority {
			continue
		}
		out = append(out, h)
	}
	return out
}

// visibleExams applies search, hide-past, and <=7-day upcoming hot filters.
func (m Model) visibleExams(now time.Time) []domain.Exam {
	exams := m.diary.FilterExams(m.searchQuery, m.hidePastExams, now)
	if !m.onlyExams7d {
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

// visibleSubjectStats applies period, search, drafts, and the risk/below-goal/drift hot filter.
func (m Model) visibleSubjectStats(now time.Time) []domain.SubjectStat {
	stats := m.cachedSubjectStats(now)
	if !m.onlyRiskStats {
		return stats
	}
	spec := m.diary.Settings.ScaleSpec()
	out := make([]domain.SubjectStat, 0, len(stats))
	for _, s := range stats {
		belowGoal := s.PersonalGoal >= spec.MinGoal && s.PeriodGrade < s.PersonalGoal
		drifting := s.HasDrift && s.Drift30d <= -spec.DriftThreshold
		if s.Tier <= 1 || belowGoal || drifting || len(s.Anomalies) > 0 {
			out = append(out, s)
		}
	}
	return out
}

// calcSubjectStats returns the subject slice currently browsed inside the Calculator.
func (m Model) calcSubjectStats(now time.Time) []domain.SubjectStat {
	if m.calcFiltered && m.onlyRiskStats {
		if filtered := m.visibleSubjectStats(now); len(filtered) > 0 {
			return filtered
		}
	}
	return m.cachedSubjectStats(now)
}

// visibleAnnualMatrix applies search, drafts, and the risk/below-goal hot filter to period matrix rows.
func (m Model) visibleAnnualMatrix() []domain.AnnualSubjectRow {
	rows := m.cachedAnnualMatrix()
	if !m.onlyRiskStats {
		return rows
	}
	spec := m.diary.Settings.ScaleSpec()
	out := make([]domain.AnnualSubjectRow, 0, len(rows))
	for _, r := range rows {
		belowGoal := r.PersonalGoal >= spec.MinGoal && r.AnnualGrade < r.PersonalGoal
		if r.AnnualTier <= 1 || belowGoal {
			out = append(out, r)
		}
	}
	return out
}

func (m Model) statsItemCount() int {
	if m.statsMatrix {
		return len(m.visibleAnnualMatrix())
	}
	return len(m.visibleSubjectStats(m.now()))
}

func (m *Model) clampCursors() {
	now := m.now()
	if n := len(m.visibleGrades()); n == 0 {
		m.gradeCursor = 0
	} else if m.gradeCursor >= n {
		m.gradeCursor = n - 1
	}

	if n := len(m.visibleHomeworks(now)); n == 0 {
		m.hwCursor = 0
	} else if m.hwCursor >= n {
		m.hwCursor = n - 1
	}

	if n := len(m.visibleExams(now)); n == 0 {
		m.examCursor = 0
	} else if m.examCursor >= n {
		m.examCursor = n - 1
	}

	if n := m.statsItemCount(); n == 0 {
		m.statCursor = 0
	} else if m.statCursor >= n {
		m.statCursor = n - 1
	}

	if n := len(m.calcSubjectStats(now)); n == 0 {
		m.calcCursor = 0
	} else if m.calcCursor >= n {
		m.calcCursor = n - 1
	}

	if n := len(m.diary.RecentStudySessions(m.searchQuery)); n == 0 {
		m.focus.sessionCursor = 0
	} else if m.focus.sessionCursor >= n {
		m.focus.sessionCursor = n - 1
	}

	m.syncFocusTarget()
	if m.focus.subject != "" && !slices.Contains(m.diary.UniqueSubjects(), m.focus.subject) {
		m.focus.subject = ""
	}

	if n := len(m.visibleLessons()); n == 0 {
		m.lessonCursor = 0
	} else if m.lessonCursor >= n {
		m.lessonCursor = n - 1
	}

	if n := len(m.diary.BellSchedule); n == 0 {
		m.bellCursor = 0
	} else if m.bellCursor >= n {
		m.bellCursor = n - 1
	}

	if hw, ok := m.diary.GetHomeworkByID(m.subtaskHWID); !ok || len(hw.Subtasks) == 0 {
		m.subtaskCursor = 0
	} else if m.subtaskCursor >= len(hw.Subtasks) {
		m.subtaskCursor = len(hw.Subtasks) - 1
	}

	if n := len(m.cachedYearSummaries()); n == 0 {
		m.yearCursor = 0
	} else if m.yearCursor >= n {
		m.yearCursor = n - 1
	}

	if len(m.backups) == 0 {
		m.backupCursor = 0
	} else if m.backupCursor >= len(m.backups) {
		m.backupCursor = len(m.backups) - 1
	}

	if n := len(m.history.UndoEntries(m.diary, maxHistoryLogEntries)); n == 0 {
		m.historyCursor = 0
	} else if m.historyCursor >= n {
		m.historyCursor = n - 1
	}

	if n := len(m.diary.FilterRemarks(m.periodFilter, m.searchQuery)); n == 0 {
		m.remarksCursor = 0
	} else if m.remarksCursor >= n {
		m.remarksCursor = n - 1
	}

	if n := len(m.diary.FilterAttendance(m.periodFilter, m.searchQuery)); n == 0 {
		m.attendanceCursor = 0
	} else if m.attendanceCursor >= n {
		m.attendanceCursor = n - 1
	}

	if maxP := m.diary.Settings.PeriodCount(); m.snapshotCursor >= maxP {
		m.snapshotCursor = max(0, maxP-1)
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

func (m *Model) selectRemarkByID(id int) {
	for i, r := range m.diary.FilterRemarks(m.periodFilter, m.searchQuery) {
		if r.ID == id {
			m.remarksCursor = i
			return
		}
	}
	m.clampCursors()
}

func (m *Model) commitMutation(mutate func(), okMsg string) {
	m.history.PushLabeled(m.diary, okMsg)
	mutate()
	if m.cache != nil {
		m.cache.Invalidate()
	}
	m.clampCursors()
	m.saveAndNotify(okMsg)
}

func (m *Model) saveAndNotify(okMsg string) {
	if err := m.store.Save(m.diary); err != nil {
		m.setStatus(fmt.Sprintf(m.tr.StatusSaveErr, err), true)
		return
	}
	m.setStatus(okMsg, false)
}

func (m *Model) cycleTheme() {
	names := AllThemeNames()
	idx := 0
	for i, name := range names {
		if strings.EqualFold(name, m.theme.Name) {
			idx = i
			break
		}
	}
	next := names[(idx+1)%len(names)]
	m.diary.Settings.Theme = next
	m.syncPreferences()
	m.saveAndNotify(fmt.Sprintf(m.tr.StatusThemeSet, next))
}

func (m *Model) toggleLanguage() {
	next := i18n.NextLang(m.diary.Settings.Language)
	m.diary.Settings.Language = next
	m.syncPreferences()
	m.saveAndNotify(fmt.Sprintf(m.tr.StatusLangSet, m.tr.LangName))
}

func (m *Model) toggleNotifications() {
	next := !m.diary.Settings.Notifications
	m.diary.Settings.Notifications = next
	if next {
		m.saveAndNotify(m.tr.StatusNotifyOn)
	} else {
		m.saveAndNotify(m.tr.StatusNotifyOff)
	}
}

func (m *Model) toggleDraftPreview() {
	m.includeDrafts = !m.includeDrafts
	m.clampCursors()
	if m.includeDrafts {
		m.setStatus(m.tr.StatusDraftsOn, false)
	} else {
		m.setStatus(m.tr.StatusDraftsOff, false)
	}
}

func (m *Model) createBackup() {
	path, err := m.store.Backup()
	if err != nil {
		m.setStatus(fmt.Sprintf(m.tr.StatusBackupErr, err), true)
		return
	}
	m.setStatus(fmt.Sprintf(m.tr.StatusBackupOK, path), false)
}

func (m *Model) toggleHomeworkComplete(id int) {
	now := m.now()
	snap := m.diary.Clone()
	ok, spawned, spawnedID := m.diary.ToggleHomeworkByID(id, now)
	if !ok {
		return
	}
	msg := m.tr.StatusHWToggled
	if spawned {
		if nextHW, found := m.diary.GetHomeworkByID(spawnedID); found {
			msg = fmt.Sprintf(m.tr.StatusHWSpawnedFmt, nextHW.DueDate)
		}
	}
	m.history.PushLabeled(snap, msg)
	if m.cache != nil {
		m.cache.Invalidate()
	}
	m.clampCursors()
	m.saveAndNotify(msg)
	if spawned {
		m.selectHWByID(spawnedID)
	} else if !m.hideDoneHW {
		m.selectHWByID(id)
	}
}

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

// renderedHeaderRows builds wrapped header badge rows that never overflow narrow terminals.
func (m Model) renderedHeaderRows() [][]headerSegment {
	now := m.now()
	availW := m.availableContentWidth()
	scale := m.diary.Settings.GradingScale
	pMode := m.diary.Settings.PeriodMode

	titleText := m.tr.AppTitle
	if m.isCompact() {
		titleText = "EDIARY"
	}

	avgStr := domain.FormatAverage(m.cachedOverallAverage(), scale)
	primaryItems := []headerSegment{
		{text: m.theme.AppTitle.Render(titleText), action: headerNone},
		{text: m.theme.Badge.Render(fmt.Sprintf(m.tr.AvgBadge, avgStr)), action: headerNone},
		{text: m.theme.FilterBadge.Render(m.diary.ActiveYear()), action: headerYear},
		{text: m.theme.QuarterBadge.Render(m.tr.PeriodLabel(m.periodFilter, pMode)), action: headerPeriod},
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

	secondaryItems := make([]headerSegment, 0, 7)
	live := m.cachedLiveLessonStatus(now)
	switch live.State {
	case domain.LiveLessonInClass:
		lbl := fmt.Sprintf(m.tr.LiveInClassHeaderFmt, truncate(live.CurrentLesson.Subject, 14), live.MinutesLeft)
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.FilterBadge.Render(lbl),
			action: headerLiveLesson,
		})
	case domain.LiveLessonBreak:
		lbl := fmt.Sprintf(m.tr.LiveBreakHeaderFmt, live.MinutesLeft, truncate(live.NextLesson.Subject, 12))
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.QuarterBadge.Render(lbl),
			action: headerLiveLesson,
		})
	case domain.LiveLessonUpcoming:
		lbl := fmt.Sprintf(m.tr.LiveUpcomingHeaderFmt, live.MinutesLeft, truncate(live.NextLesson.Subject, 12))
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.QuarterBadge.Render(lbl),
			action: headerLiveLesson,
		})
	}

	if remCount := m.diary.ActiveRemarkCount(m.periodFilter); remCount > 0 {
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.Urgent.Padding(0, 1).Render(fmt.Sprintf(m.tr.RemarksBadgeFmt, remCount)),
			action: headerRemarks,
		})
	}
	if unexcused := m.diary.UnexcusedAttendanceCount(m.periodFilter); unexcused > 0 {
		st := m.theme.Soon
		if unexcused >= domain.AttendanceUnexcusedWarnThreshold {
			st = m.theme.Urgent
		}
		secondaryItems = append(secondaryItems, headerSegment{
			text:   st.Padding(0, 1).Render(fmt.Sprintf(m.tr.AttendanceBadgeFmt, unexcused)),
			action: headerAttendance,
		})
	}
	if m.includeDrafts {
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.SimBadge.Render(fmt.Sprintf(m.tr.DraftsBadgeFmt, m.diary.DraftGradeCount(m.periodFilter))),
			action: headerDrafts,
		})
	}
	if m.focus.running {
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.FilterBadge.Render("⏱ " + m.focus.formatClock()),
			action: headerFocus,
		})
	}
	if qf := m.activeQuickFilterSummary(); qf != "" {
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.QuarterBadge.Render(truncate(qf, min(26, max(12, availW-4)))),
			action: headerQuickFilter,
		})
	}
	if m.searchQuery != "" {
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.FilterBadge.Render(truncate(fmt.Sprintf(m.tr.FilterBadge, m.searchQuery), max(12, availW-4))),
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
	labels := m.tr.Tabs
	if m.isCompact() {
		labels = m.tr.ShortTabs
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
	out := make([]string, len(m.tr.ShortWeekdays))
	for i, d := range m.tr.ShortWeekdays {
		if i == m.dayCursor {
			out[i] = m.theme.QuarterBadge.Render(fmt.Sprintf(" %s ", d))
		} else {
			out[i] = m.theme.Muted.Render(fmt.Sprintf(" %s ", d))
		}
	}
	return out
}

func (m Model) renderedScheduleBarRows() [][]scheduleSegment {
	availW := m.availableContentWidth()
	dayRow := make([]scheduleSegment, 0, domain.WeekdayCount+3)
	dayRow = append(dayRow, scheduleSegment{text: m.tr.DayPrefix, action: schedActionNone})
	for i, chip := range m.renderedScheduleDays() {
		dayRow = append(dayRow, scheduleSegment{text: chip, action: schedActionDay, dayIdx: i})
	}

	weekLabel := m.tr.WeekParityLabels[m.scheduleWeek]
	if m.isCompact() {
		weekLabel = m.tr.WeekParityShort[m.scheduleWeek]
	}
	weekBadge := scheduleSegment{
		text:   m.theme.SimBadge.Render(fmt.Sprintf(m.tr.WeekFilterFmt, weekLabel)),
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

func (m Model) currentSelectedSubject() string {
	now := m.now()
	switch m.tab {
	case tabStats:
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

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.BackgroundColorMsg:
		m.terminalDark = msg.IsDark()
		m.syncPreferences()
		return m, nil

	case clockTickMsg:
		return m, scheduleClockTick()

	case focusTickMsg:
		cmd := m.handleFocusTick(msg)
		return m, cmd

	case tea.MouseWheelMsg:
		return m.updateMouseWheel(msg)

	case tea.MouseClickMsg:
		return m.updateMouseClick(msg)

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case modeHelp:
			if msg.String() == "esc" || msg.String() == "?" || msg.String() == "q" || msg.String() == "enter" {
				m.mode = modeNormal
			}
			return m, nil
		case modeCalculator:
			return m.updateCalculator(msg)
		case modeBackups:
			return m.updateBackups(msg)
		case modePalette:
			return m.updatePalette(msg)
		case modeHistory:
			return m.updateHistory(msg)
		case modeRemarks:
			return m.updateRemarks(msg)
		case modeAttendance:
			return m.updateAttendance(msg)
		case modeBells:
			return m.updateBells(msg)
		case modeSubtasks:
			return m.updateSubtasks(msg)
		case modeYears:
			return m.updateYears(msg)
		case modeCalendar:
			return m.updateCalendar(msg)
		case modeImportPreview:
			return m.updateImportPreview(msg)
		case modeSnapshots:
			return m.updateSnapshots(msg)
		case modeNormal:
			return m.updateNormal(msg)
		default:
			return m.updateModal(msg)
		}
	}

	if m.mode == modePalette {
		var cmd tea.Cmd
		m.paletteInput, cmd = m.paletteInput.Update(msg)
		return m, cmd
	}
	if m.mode != modeNormal && m.mode != modeCalculator && m.mode != modeBackups && m.mode != modeHistory &&
		m.mode != modeRemarks && m.mode != modeAttendance && m.mode != modeBells && m.mode != modeSubtasks &&
		m.mode != modeYears && m.mode != modeCalendar && m.mode != modeImportPreview &&
		m.mode != modeSnapshots && m.mode != modeHelp && len(m.inputs) > 0 {
		var cmd tea.Cmd
		m.inputs[m.focusIndex], cmd = m.inputs[m.focusIndex].Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) updateMouseWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	switch m.mode {
	case modeBackups:
		switch msg.Button {
		case tea.MouseWheelUp:
			if m.backupCursor > 0 {
				m.backupCursor--
			}
		case tea.MouseWheelDown:
			if m.backupCursor < len(m.backups)-1 {
				m.backupCursor++
			}
		}
		return m, nil

	case modePalette:
		items, _ := m.filteredPaletteItems(m.now())
		switch msg.Button {
		case tea.MouseWheelUp:
			if m.paletteCursor > 0 {
				m.paletteCursor--
			}
		case tea.MouseWheelDown:
			if m.paletteCursor < len(items)-1 {
				m.paletteCursor++
			}
		}
		return m, nil

	case modeHistory:
		entries := m.history.UndoEntries(m.diary, maxHistoryLogEntries)
		switch msg.Button {
		case tea.MouseWheelUp:
			if m.historyCursor > 0 {
				m.historyCursor--
			}
		case tea.MouseWheelDown:
			if m.historyCursor < len(entries)-1 {
				m.historyCursor++
			}
		}
		return m, nil

	case modeRemarks:
		remarks := m.diary.FilterRemarks(m.periodFilter, m.searchQuery)
		switch msg.Button {
		case tea.MouseWheelUp:
			if m.remarksCursor > 0 {
				m.remarksCursor--
			}
		case tea.MouseWheelDown:
			if m.remarksCursor < len(remarks)-1 {
				m.remarksCursor++
			}
		}
		return m, nil

	case modeAttendance:
		items := m.diary.FilterAttendance(m.periodFilter, m.searchQuery)
		switch msg.Button {
		case tea.MouseWheelUp:
			if m.attendanceCursor > 0 {
				m.attendanceCursor--
			}
		case tea.MouseWheelDown:
			if m.attendanceCursor < len(items)-1 {
				m.attendanceCursor++
			}
		}
		return m, nil

	case modeBells:
		switch msg.Button {
		case tea.MouseWheelUp:
			if m.bellCursor > 0 {
				m.bellCursor--
			}
		case tea.MouseWheelDown:
			if m.bellCursor < len(m.diary.BellSchedule)-1 {
				m.bellCursor++
			}
		}
		return m, nil

	case modeSubtasks:
		if hw, ok := m.diary.GetHomeworkByID(m.subtaskHWID); ok {
			switch msg.Button {
			case tea.MouseWheelUp:
				if m.subtaskCursor > 0 {
					m.subtaskCursor--
				}
			case tea.MouseWheelDown:
				if m.subtaskCursor < len(hw.Subtasks)-1 {
					m.subtaskCursor++
				}
			}
		}
		return m, nil

	case modeYears:
		summaries := m.cachedYearSummaries()
		switch msg.Button {
		case tea.MouseWheelUp:
			if m.yearCursor > 0 {
				m.yearCursor--
			}
		case tea.MouseWheelDown:
			if m.yearCursor < len(summaries)-1 {
				m.yearCursor++
			}
		}
		return m, nil

	case modeCalendar:
		if !m.calDate.IsZero() {
			switch msg.Button {
			case tea.MouseWheelUp:
				m.calDate = m.calDate.AddDate(0, -1, 0)
			case tea.MouseWheelDown:
				m.calDate = m.calDate.AddDate(0, 1, 0)
			}
		}
		return m, nil

	case modeSnapshots:
		maxP := m.diary.Settings.PeriodCount()
		switch msg.Button {
		case tea.MouseWheelUp:
			if m.snapshotCursor > 0 {
				m.snapshotCursor--
			}
		case tea.MouseWheelDown:
			if m.snapshotCursor < maxP-1 {
				m.snapshotCursor++
			}
		}
		return m, nil

	case modeCalculator:
		stats := m.calcSubjectStats(m.now())
		switch msg.Button {
		case tea.MouseWheelUp:
			if len(stats) > 0 {
				m.calcCursor = (m.calcCursor + len(stats) - 1) % len(stats)
				m.simGrades = nil
			}
		case tea.MouseWheelDown:
			if len(stats) > 0 {
				m.calcCursor = (m.calcCursor + 1) % len(stats)
				m.simGrades = nil
			}
		}
		return m, nil

	case modeNormal:
		switch msg.Button {
		case tea.MouseWheelUp:
			m.moveCursor(-1)
		case tea.MouseWheelDown:
			m.moveCursor(1)
		}
	}
	return m, nil
}

func (m Model) updateMouseClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	now := m.now()

	switch m.mode {
	case modeHelp:
		if msg.Button == tea.MouseLeft {
			m.mode = modeNormal
		}
		return m, nil

	case modeCalendar:
		if msg.Button == tea.MouseLeft {
			m.handleCalendarClick(msg.X, msg.Y, now)
		}
		return m, nil

	case modeAttendance:
		if msg.Button == tea.MouseLeft || msg.Button == tea.MouseRight {
			items := m.diary.FilterAttendance(m.periodFilter, m.searchQuery)
			start, end := visibleWindow(len(items), m.attendanceCursor, m.attendanceMaxRows())
			relRow := msg.Y - m.attendanceFirstRowY()
			if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
				alreadySel := m.attendanceCursor == idx
				m.attendanceCursor = idx
				if alreadySel || msg.Button == tea.MouseRight {
					id := items[idx].ID
					m.commitMutation(func() { m.diary.CycleAttendanceKindByID(id) }, m.tr.StatusAttCycled)
					m.selectAttendanceByID(id)
				}
			}
		}
		return m, nil

	case modeBells:
		if msg.Button == tea.MouseLeft {
			bells := m.diary.BellSchedule
			start, end := visibleWindow(len(bells), m.bellCursor, m.bellsMaxRows())
			relRow := msg.Y - m.bellsFirstRowY()
			if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
				alreadySel := m.bellCursor == idx
				m.bellCursor = idx
				if alreadySel {
					slot := bells[idx]
					return m.openBellFormModal(&slot)
				}
			}
		}
		return m, nil

	case modeSubtasks:
		if msg.Button == tea.MouseLeft || msg.Button == tea.MouseRight {
			if hw, ok := m.diary.GetHomeworkByID(m.subtaskHWID); ok {
				start, end := visibleWindow(len(hw.Subtasks), m.subtaskCursor, m.subtasksMaxRows())
				relRow := msg.Y - m.subtasksFirstRowY()
				if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
					alreadySel := m.subtaskCursor == idx
					m.subtaskCursor = idx
					if alreadySel || msg.Button == tea.MouseRight {
						subID := hw.Subtasks[idx].ID
						hwID := hw.ID
						m.commitMutation(func() { m.diary.ToggleSubtask(hwID, subID) }, m.tr.StatusSubtaskToggled)
					}
				}
			}
		}
		return m, nil

	case modeYears:
		if msg.Button == tea.MouseLeft {
			summaries := m.cachedYearSummaries()
			start, end := visibleWindow(len(summaries), m.yearCursor, m.yearsMaxRows())
			relRow := msg.Y - m.yearsFirstRowY()
			if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
				alreadySel := m.yearCursor == idx
				m.yearCursor = idx
				if alreadySel {
					m.activateAcademicYear(summaries[idx].Year)
					m.mode = modeNormal
				}
			}
		}
		return m, nil

	case modeRemarks:
		if msg.Button == tea.MouseLeft || msg.Button == tea.MouseRight {
			remarks := m.diary.FilterRemarks(m.periodFilter, m.searchQuery)
			start, end := visibleWindow(len(remarks), m.remarksCursor, m.remarksMaxRows())
			firstRowY := m.contentStartY() + 5
			relRow := msg.Y - firstRowY
			if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
				alreadySel := m.remarksCursor == idx
				m.remarksCursor = idx
				if alreadySel || msg.Button == tea.MouseRight {
					id := remarks[idx].ID
					m.commitMutation(func() { m.diary.ToggleRemarkResolvedByID(id) }, m.tr.StatusRemarkResolved)
					m.selectRemarkByID(id)
				}
			}
		}
		return m, nil

	case modePalette:
		if msg.Button == tea.MouseLeft {
			items, _ := m.filteredPaletteItems(now)
			start, end := visibleWindow(len(items), m.paletteCursor, m.paletteMaxRows())
			relRow := msg.Y - m.paletteListFirstRowY(now)
			if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
				alreadySel := m.paletteCursor == idx
				m.paletteCursor = idx
				if alreadySel {
					return m.executePaletteItem(items[idx], now)
				}
			}
		}
		return m, nil

	case modeHistory:
		if msg.Button == tea.MouseLeft {
			entries := m.history.UndoEntries(m.diary, maxHistoryLogEntries)
			maxRows := max(5, min(10, m.height-18))
			start, end := visibleWindow(len(entries), m.historyCursor, maxRows)
			firstRowY := m.contentStartY() + 5
			relRow := msg.Y - firstRowY
			if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
				alreadySel := m.historyCursor == idx
				m.historyCursor = idx
				if alreadySel {
					stepsBack := entries[idx].StepsBack
					if restored, count, ok := m.history.RestoreUndoAt(stepsBack, m.diary); ok {
						m.diary = restored
						m.syncPreferences()
						m.clampCursors()
						m.saveAndNotify(fmt.Sprintf(m.tr.HistoryRestoredFmt, count))
						m.mode = modeNormal
					}
				}
			}
		}
		return m, nil

	case modeBackups:
		if msg.Button == tea.MouseLeft {
			firstRowY := m.contentStartY() + 4
			relRow := msg.Y - firstRowY
			if relRow >= 0 && relRow < len(m.backups) {
				m.backupCursor = relRow
			}
		}
		return m, nil

	case modeSnapshots:
		if msg.Button == tea.MouseLeft {
			firstRowY := m.contentStartY() + 5
			relRow := msg.Y - firstRowY
			if relRow >= 0 && relRow < m.diary.Settings.PeriodCount() {
				m.snapshotCursor = relRow
			}
		}
		return m, nil
	}

	if m.mode != modeNormal {
		return m, nil
	}

	// Click on header badges (supports wrapped rows in narrow terminals).
	headerRows := m.renderedHeaderRows()
	if msg.Button == tea.MouseLeft && msg.Y >= headerBarY && msg.Y < headerBarY+len(headerRows) {
		row := headerRows[msg.Y-headerBarY]
		x := layoutLeftPad
		for _, seg := range row {
			w := lipgloss.Width(seg.text)
			if msg.X >= x && msg.X < x+w {
				switch seg.action {
				case headerYear:
					return m.openYearsModal()
				case headerPeriod:
					maxP := m.diary.Settings.PeriodCount()
					m.periodFilter = (m.periodFilter + 1) % (maxP + 1)
					m.clampCursors()
					m.setStatus(fmt.Sprintf(m.tr.StatusPeriodSet, m.tr.PeriodLabel(m.periodFilter, m.diary.Settings.PeriodMode)), false)
					return m, nil
				case headerLang:
					m.toggleLanguage()
					return m, nil
				case headerLiveLesson:
					m.tab = tabSchedule
					todayDay := int(now.In(time.Local).Weekday()) - 1
					if todayDay >= 0 && todayDay < domain.WeekdayCount {
						m.dayCursor = todayDay
						m.scheduleWeek = domain.CurrentWeekParity(now)
						m.lessonCursor = 0
					}
					return m, nil
				case headerRemarks:
					return m.openRemarksModal()
				case headerAttendance:
					return m.openAttendanceModal()
				case headerDrafts:
					m.toggleDraftPreview()
					return m, nil
				case headerQuickFilter:
					m.onlyDraftGrades = false
					m.onlyRemarks = false
					m.onlyOverdueHW = false
					m.onlyPriorityHW = false
					m.onlyExams7d = false
					m.onlyRiskStats = false
					m.calcFiltered = false
					m.clampCursors()
					m.setStatus(m.tr.StatusAllFiltersClr, false)
					return m, nil
				case headerFocus:
					m.tab = tabFocus
					return m, nil
				case headerFilter:
					m.searchQuery = ""
					m.clampCursors()
					m.setStatus(m.tr.StatusFilterCleared, false)
					return m, nil
				}
			}
			x += w
		}
	}

	// Click on the top tab bar (supports wrapped rows in ultra-narrow terminals).
	tabRows := m.renderedTabRows()
	tabY := m.tabBarRowY()
	if msg.Button == tea.MouseLeft && msg.Y >= tabY && msg.Y < tabY+len(tabRows) {
		row := tabRows[msg.Y-tabY]
		x := layoutLeftPad
		for _, seg := range row {
			w := lipgloss.Width(seg.text)
			if msg.X >= x && msg.X < x+w {
				m.tab = seg.tab
				return m, nil
			}
			x += w
		}
	}

	// Click on any square in the study activity heatmap on the Focus tab.
	if m.tab == tabFocus && msg.Button == tea.MouseLeft {
		if m.handleFocusHeatmapClick(msg.X, msg.Y, now) {
			return m, nil
		}
	}

	// Click strictly within weekday chips or the Week-parity badge in the Schedule tab.
	if m.tab == tabSchedule && msg.Button == tea.MouseLeft {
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

	// Click on table rows.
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
					m.setStatus(fmt.Sprintf(m.tr.RemarkPopupFmt, r.Subject, r.Date.Format("2006-01-02"), r.Text), false)
					if alreadySelected || msg.Button == tea.MouseRight {
						m.selectRemarkByID(r.ID)
						m.mode = modeRemarks
					}
					return m, nil
				}
				if msg.Button == tea.MouseRight {
					id := e.Grade.ID
					m.commitMutation(func() { m.diary.ToggleGradeDraftByID(id) }, m.tr.StatusDraftToggled)
					m.selectEntryByID(false, id)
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
					m.commitMutation(func() { m.diary.ToggleHomeworkPriorityByID(id) }, m.tr.StatusHWPrioToggled)
					m.selectHWByID(id)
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
					m.commitMutation(func() { m.diary.ToggleExamPreparedByID(id) }, m.tr.StatusExamToggled)
					m.selectExamByID(id)
				}
			}

		case tabStats:
			total := m.statsItemCount()
			start, end := visibleWindow(total, m.statCursor, m.statsMaxRows())
			if idx := start + relRow; idx >= start && idx < end {
				alreadySelected := m.statCursor == idx
				m.statCursor = idx
				if msg.Button == tea.MouseRight || alreadySelected {
					return m.openCalculator()
				}
			}

		case tabSchedule:
			lessons := m.visibleLessons()
			start, end := visibleWindow(len(lessons), m.lessonCursor, m.scheduleMaxRows())
			if idx := start + relRow; idx >= start && idx < end {
				m.lessonCursor = idx
			}
		}
	}

	return m, nil
}

func (m *Model) moveCursor(delta int) {
	now := m.now()
	switch m.tab {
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
		n := len(m.diary.RecentStudySessions(m.searchQuery))
		if n > 0 {
			m.focus.sessionCursor = max(0, min(n-1, m.focus.sessionCursor+delta))
		}
	case tabSchedule:
		n := len(m.visibleLessons())
		if n > 0 {
			m.lessonCursor = max(0, min(n-1, m.lessonCursor+delta))
		}
	}
}

func (m Model) updateNormal(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	now := m.now()
	switch msg.String() {
	case "q":
		return m, tea.Quit

	case "?":
		m.mode = modeHelp
		return m, nil

	case ":", "ctrl+p":
		return m.openPaletteModal()

	case "Y":
		return m.openYearsModal()

	case "S":
		m.cycleGradingScale()

	case "U":
		return m.openHistoryModal()

	case "M":
		return m.openRemarksModal()

	case "A":
		return m.openAttendanceModal()

	case "K":
		return m.openCalendarModal()

	case "y":
		return m, m.yankCurrentContext()

	case "Z":
		return m.openSnapshotsModal()

	case "W":
		m.cycleWeightProfile()

	case "esc":
		if m.hasAnyFilter() {
			hadQuick := m.hasQuickFilter()
			m.clearAllFilters()
			if hadQuick {
				m.setStatus(m.tr.StatusAllFiltersClr, false)
			} else {
				m.setStatus(m.tr.StatusFilterCleared, false)
			}
		}

	case "tab":
		m.tab = (m.tab + 1) % tabCount
	case "shift+tab":
		m.tab = (m.tab + tabCount - 1) % tabCount
	case "1":
		m.tab = tabDashboard
	case "2":
		m.tab = tabGrades
	case "3":
		m.tab = tabHomework
	case "4":
		m.tab = tabExams
	case "5":
		m.tab = tabStats
	case "6":
		m.tab = tabFocus
	case "7":
		m.tab = tabSchedule
	case "8":
		m.tab = tabSettings

	case "left", "h":
		switch m.tab {
		case tabSchedule:
			m.dayCursor = (m.dayCursor + domain.WeekdayCount - 1) % domain.WeekdayCount
			m.lessonCursor = 0
		case tabFocus:
			m.cycleFocusSubject(-1)
		default:
			m.tab = (m.tab + tabCount - 1) % tabCount
		}

	case "right", "l":
		switch m.tab {
		case tabSchedule:
			m.dayCursor = (m.dayCursor + 1) % domain.WeekdayCount
			m.lessonCursor = 0
		case tabFocus:
			m.cycleFocusSubject(1)
		default:
			m.tab = (m.tab + 1) % tabCount
		}

	case "w":
		if m.tab == tabSchedule {
			m.cycleScheduleWeek()
		}

	case "0":
		if m.tab == tabSchedule {
			todayDay := int(now.Weekday()) - 1
			if todayDay < 0 || todayDay >= domain.WeekdayCount {
				todayDay = 0
			}
			m.dayCursor = todayDay
			m.scheduleWeek = domain.CurrentWeekParity(now)
			m.lessonCursor = 0
			m.setStatus(fmt.Sprintf(m.tr.StatusTodayJump, m.tr.Weekdays[todayDay]), false)
		}

	case "[":
		maxP := m.diary.Settings.PeriodCount()
		m.periodFilter = (m.periodFilter + maxP) % (maxP + 1)
		m.clampCursors()
		m.setStatus(fmt.Sprintf(m.tr.StatusPeriodSet, m.tr.PeriodLabel(m.periodFilter, m.diary.Settings.PeriodMode)), false)

	case "]":
		maxP := m.diary.Settings.PeriodCount()
		m.periodFilter = (m.periodFilter + 1) % (maxP + 1)
		m.clampCursors()
		m.setStatus(fmt.Sprintf(m.tr.StatusPeriodSet, m.tr.PeriodLabel(m.periodFilter, m.diary.Settings.PeriodMode)), false)

	case "o":
		switch m.tab {
		case tabGrades:
			m.onlyDraftGrades = !m.onlyDraftGrades
			if m.onlyDraftGrades {
				m.onlyRemarks = false
			}
			m.clampCursors()
			m.notifyQuickFilter(m.tr.QFilterDrafts, m.onlyDraftGrades)
		case tabHomework:
			m.onlyOverdueHW = !m.onlyOverdueHW
			m.clampCursors()
			m.notifyQuickFilter(m.tr.QFilterOverdueHW, m.onlyOverdueHW)
		case tabExams:
			m.onlyExams7d = !m.onlyExams7d
			m.clampCursors()
			m.notifyQuickFilter(m.tr.QFilterExams7d, m.onlyExams7d)
		case tabStats:
			m.onlyRiskStats = !m.onlyRiskStats
			m.clampCursors()
			m.notifyQuickFilter(m.tr.QFilterRiskStats, m.onlyRiskStats)
		}

	case "!":
		switch m.tab {
		case tabGrades:
			m.onlyRemarks = !m.onlyRemarks
			if m.onlyRemarks {
				m.onlyDraftGrades = false
			}
			m.clampCursors()
			m.notifyQuickFilter(m.tr.QFilterRemarks, m.onlyRemarks)
		case tabHomework:
			m.onlyPriorityHW = !m.onlyPriorityHW
			m.clampCursors()
			m.notifyQuickFilter(m.tr.QFilterPrioHW, m.onlyPriorityHW)
		}

	case "P":
		m.toggleDraftPreview()

	case "N":
		m.toggleNotifications()

	case "F":
		switch m.tab {
		case tabDashboard:
			queue := m.cachedSmartQueue(now)
			if len(queue) == 0 {
				m.setStatus(m.tr.StatusFocusNoItem, true)
			} else {
				top := queue[0]
				m.focusOnTarget(top.Kind, top.ID, top.Subject, top.Title)
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if len(hws) == 0 {
				m.setStatus(m.tr.StatusFocusNoItem, true)
			} else {
				h := hws[m.hwCursor]
				m.focusOnTarget(domain.TargetKindHW, h.ID, h.Subject, h.Task)
			}
		case tabExams:
			exams := m.visibleExams(now)
			if len(exams) == 0 {
				m.setStatus(m.tr.StatusFocusNoItem, true)
			} else {
				ex := exams[m.examCursor]
				m.focusOnTarget(domain.TargetKindExam, ex.ID, ex.Subject, ex.Title)
			}
		}

	case "D":
		if m.tab == tabGrades {
			entries := m.visibleGrades()
			if len(entries) > 0 && !entries[m.gradeCursor].IsRemark {
				id := entries[m.gradeCursor].Grade.ID
				m.commitMutation(func() { m.diary.ToggleGradeDraftByID(id) }, m.tr.StatusDraftToggled)
				m.selectEntryByID(false, id)
			}
		}

	case "s":
		switch m.tab {
		case tabGrades:
			m.sortMode = (m.sortMode + 1) % 4
			m.setStatus(fmt.Sprintf(m.tr.StatusSortSet, m.tr.SortLabels[m.sortMode]), false)
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if len(hws) > 0 && m.hwCursor < len(hws) {
				return m.openSubtasksModal(hws[m.hwCursor].ID)
			}
		case tabFocus:
			m.skipFocusPhase()
		}

	case "v":
		if m.tab == tabStats {
			m.statsMatrix = !m.statsMatrix
			m.clampCursors()
			if m.statsMatrix {
				m.setStatus(m.tr.StatusStatsMatrix, false)
			} else {
				m.setStatus(m.tr.StatusStatsTargets, false)
			}
		}

	case "x":
		if m.tab == tabFocus {
			m.focus.resetPhase()
			m.setStatus(m.tr.StatusFocusReset, false)
		}

	case "g":
		switch m.tab {
		case tabStats:
			m.chartOverall = !m.chartOverall
			if m.chartOverall {
				m.setStatus(m.tr.StatusChartAll, false)
			} else {
				m.setStatus(m.tr.StatusChartSubj, false)
			}
		case tabFocus:
			m.toggleFocusHeatmapScope()
		case tabSchedule:
			return m.openBellsModal()
		}

	case "m":
		if m.tab == tabStats {
			m.chartCumulative = !m.chartCumulative
			if m.chartCumulative {
				m.setStatus(m.tr.StatusChartCum, false)
			} else {
				m.setStatus(m.tr.StatusChartWeek, false)
			}
		}

	case "f":
		switch m.tab {
		case tabHomework:
			m.hideDoneHW = !m.hideDoneHW
			m.clampCursors()
			if m.hideDoneHW {
				m.setStatus(m.tr.StatusHWHidden, false)
			} else {
				m.setStatus(m.tr.StatusHWShown, false)
			}
		case tabExams:
			m.hidePastExams = !m.hidePastExams
			m.clampCursors()
			if m.hidePastExams {
				m.setStatus(m.tr.StatusExamsUpOnly, false)
			} else {
				m.setStatus(m.tr.StatusExamsAll, false)
			}
		case tabFocus:
			m.cycleFocusTarget()
		}

	case "X":
		if m.tab == tabHomework {
			snap := m.diary.Clone()
			removed := m.diary.ClearDoneHomeworks()
			if removed == 0 {
				m.setStatus(m.tr.StatusHWNoneClear, true)
			} else {
				msg := fmt.Sprintf(m.tr.StatusHWCleared, removed)
				m.history.PushLabeled(snap, msg)
				if m.cache != nil {
					m.cache.Invalidate()
				}
				m.clampCursors()
				m.saveAndNotify(msg)
			}
		}

	case "t":
		m.cycleTheme()

	case "L":
		m.toggleLanguage()

	case "b":
		m.createBackup()

	case "B":
		return m.openBackupsModal()

	case "n":
		subj := m.currentSelectedSubject()
		if subj == "" {
			m.setStatus(m.tr.ErrNoSubjectPick, true)
			return m, nil
		}
		return m.openSubjectNoteModal(subj)

	case "R":
		subj := m.currentSelectedSubject()
		if subj == "" {
			m.setStatus(m.tr.ErrNoSubjectPick, true)
			return m, nil
		}
		return m.openRenameSubjectModal(subj)

	case "u":
		if prev, ok := m.history.Undo(m.diary); ok {
			m.diary = prev
			m.syncPreferences()
			m.clampCursors()
			m.saveAndNotify(m.tr.StatusUndoOK)
		} else {
			m.setStatus(m.tr.StatusUndoEmpty, true)
		}

	case "ctrl+r":
		if next, ok := m.history.Redo(m.diary); ok {
			m.diary = next
			m.syncPreferences()
			m.clampCursors()
			m.saveAndNotify(m.tr.StatusRedoOK)
		} else {
			m.setStatus(m.tr.StatusRedoEmpty, true)
		}

	case "up", "k":
		m.moveCursor(-1)

	case "down", "j":
		m.moveCursor(1)

	case "a":
		switch m.tab {
		case tabHomework:
			return m.openHWModal(nil)
		case tabExams:
			return m.openExamModal(nil)
		case tabFocus:
			return m.openLogStudyModal()
		case tabSchedule:
			return m.openLessonModal(nil)
		case tabSettings:
			return m.openSettingsModal()
		default:
			m.tab = tabGrades
			return m.openGradeModal(nil)
		}

	case "r":
		switch m.tab {
		case tabGrades:
			entries := m.visibleGrades()
			if len(entries) > 0 {
				e := entries[m.gradeCursor]
				if e.IsRemark {
					r := e.Remark
					return m.openRemarkEditModal(&r)
				}
				g := e.Grade
				return m.openGradeModal(&g)
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if len(hws) > 0 {
				h := hws[m.hwCursor]
				return m.openHWModal(&h)
			}
		case tabExams:
			exams := m.visibleExams(now)
			if len(exams) > 0 {
				ex := exams[m.examCursor]
				return m.openExamModal(&ex)
			}
		case tabSchedule:
			lessons := m.visibleLessons()
			if len(lessons) > 0 {
				l := lessons[m.lessonCursor]
				return m.openLessonModal(&l)
			}
		case tabSettings:
			return m.openSettingsModal()
		}

	case "p":
		switch m.tab {
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if len(hws) > 0 {
				id := hws[m.hwCursor].ID
				m.commitMutation(func() { m.diary.ToggleHomeworkPriorityByID(id) }, m.tr.StatusHWPrioToggled)
				m.selectHWByID(id)
			}
		case tabFocus:
			m.cycleFocusPreset()
		}

	case "space", " ":
		switch m.tab {
		case tabGrades:
			entries := m.visibleGrades()
			if len(entries) > 0 && entries[m.gradeCursor].IsRemark {
				id := entries[m.gradeCursor].Remark.ID
				m.commitMutation(func() { m.diary.ToggleRemarkResolvedByID(id) }, m.tr.StatusRemarkResolved)
				m.selectEntryByID(true, id)
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if len(hws) > 0 {
				m.toggleHomeworkComplete(hws[m.hwCursor].ID)
			}
		case tabExams:
			exams := m.visibleExams(now)
			if len(exams) > 0 {
				id := exams[m.examCursor].ID
				m.commitMutation(func() { m.diary.ToggleExamPreparedByID(id) }, m.tr.StatusExamToggled)
				m.selectExamByID(id)
			}
		case tabFocus:
			cmd := m.toggleFocusTimer()
			return m, cmd
		}

	case "enter":
		switch m.tab {
		case tabGrades:
			entries := m.visibleGrades()
			if len(entries) > 0 && entries[m.gradeCursor].IsRemark {
				r := entries[m.gradeCursor].Remark
				m.setStatus(fmt.Sprintf(m.tr.RemarkPopupFmt, r.Subject, r.Date.Format("2006-01-02"), r.Text), false)
				m.selectRemarkByID(r.ID)
				m.mode = modeRemarks
				return m, nil
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if len(hws) > 0 {
				m.toggleHomeworkComplete(hws[m.hwCursor].ID)
			}
		case tabExams:
			exams := m.visibleExams(now)
			if len(exams) > 0 {
				id := exams[m.examCursor].ID
				m.commitMutation(func() { m.diary.ToggleExamPreparedByID(id) }, m.tr.StatusExamToggled)
				m.selectExamByID(id)
			}
		case tabStats:
			return m.openCalculator()
		case tabFocus:
			cmd := m.toggleFocusTimer()
			return m, cmd
		case tabSettings:
			return m.openSettingsModal()
		}

	case "c":
		return m.openCalculator()

	case "/":
		return m.openFilterModal()

	case "d", "delete":
		switch m.tab {
		case tabGrades:
			entries := m.visibleGrades()
			if len(entries) > 0 {
				e := entries[m.gradeCursor]
				if e.IsRemark {
					id := e.Remark.ID
					m.commitMutation(func() { m.diary.DeleteRemarkByID(id) }, m.tr.StatusRemarkDeleted)
				} else {
					id := e.Grade.ID
					m.commitMutation(func() { m.diary.DeleteGradeByID(id) }, m.tr.StatusGradeDeleted)
				}
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if len(hws) > 0 {
				id := hws[m.hwCursor].ID
				m.commitMutation(func() { m.diary.DeleteHomeworkByID(id) }, m.tr.StatusHWDeleted)
			}
		case tabExams:
			exams := m.visibleExams(now)
			if len(exams) > 0 {
				id := exams[m.examCursor].ID
				m.commitMutation(func() { m.diary.DeleteExamByID(id) }, m.tr.StatusExamDeleted)
			}
		case tabFocus:
			sessions := m.diary.RecentStudySessions(m.searchQuery)
			if len(sessions) > 0 {
				id := sessions[m.focus.sessionCursor].ID
				m.commitMutation(func() { m.diary.DeleteStudySessionByID(id) }, m.tr.StatusFocusDeleted)
			}
		case tabSchedule:
			lessons := m.visibleLessons()
			if len(lessons) > 0 {
				id := lessons[m.lessonCursor].ID
				m.commitMutation(func() { m.diary.DeleteLessonByID(id) }, m.tr.StatusLessonDeleted)
			}
		}

	case "e":
		return m.openExportModal()

	case "i":
		return m.openImportModal()
	}

	return m, nil
}

func (m Model) openBackupsModal() (tea.Model, tea.Cmd) {
	list, err := storage.ListBackups(m.store.Path())
	if err != nil {
		m.setStatus(fmt.Sprintf(m.tr.StatusBackupErr, err), true)
		return m, nil
	}
	m.backups = list
	m.backupCursor = 0
	m.mode = modeBackups
	return m, nil
}

func (m Model) updateBackups(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q", "B":
		m.mode = modeNormal
	case "up", "k":
		if m.backupCursor > 0 {
			m.backupCursor--
		}
	case "down", "j":
		if m.backupCursor < len(m.backups)-1 {
			m.backupCursor++
		}
	case "b":
		m.createBackup()
		if list, err := storage.ListBackups(m.store.Path()); err == nil {
			m.backups = list
			m.backupCursor = 0
		}
	case "enter":
		if len(m.backups) == 0 || m.backupCursor >= len(m.backups) {
			return m, nil
		}
		target := m.backups[m.backupCursor]
		restored, err := storage.LoadBackup(target.Path)
		if err != nil {
			m.setStatus(fmt.Sprintf(m.tr.StatusRestoreErr, err), true)
			return m, nil
		}
		msg := fmt.Sprintf(m.tr.StatusRestored, target.Name)
		m.history.PushLabeled(m.diary, msg)
		m.diary = restored
		m.syncPreferences()
		m.clampCursors()
		m.saveAndNotify(msg)
		m.mode = modeNormal
	}
	return m, nil
}

func (m Model) openCalculatorForSubject(subject string) (tea.Model, tea.Cmd) {
	now := m.now()
	m.calcFiltered = false
	var stats []domain.SubjectStat

	if m.onlyRiskStats {
		filtered := m.visibleSubjectStats(now)
		if len(filtered) > 0 {
			if subject == "" {
				m.calcFiltered = true
				stats = filtered
			} else {
				for _, s := range filtered {
					if s.Subject == subject {
						m.calcFiltered = true
						stats = filtered
						break
					}
				}
			}
		}
	}
	if !m.calcFiltered {
		stats = m.cachedSubjectStats(now)
	}
	if len(stats) == 0 {
		m.setStatus(m.tr.StatusNoCalcData, true)
		return m, nil
	}
	m.calcCursor = 0
	if subject != "" {
		for i, s := range stats {
			if s.Subject == subject {
				m.calcCursor = i
				break
			}
		}
	}
	m.simGrades = nil
	m.mode = modeCalculator
	return m, nil
}

func (m Model) openCalculator() (tea.Model, tea.Cmd) {
	return m.openCalculatorForSubject(m.currentSelectedSubject())
}

func (m Model) updateCalculator(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	now := m.now()
	stats := m.calcSubjectStats(now)
	spec := m.diary.Settings.ScaleSpec()

	switch msg.String() {
	case "esc", "q", "c":
		m.simGrades = nil
		m.calcFiltered = false
		m.mode = modeNormal

	case "tab":
		m.calcScenarios = !m.calcScenarios

	case "left", "h", "up", "k":
		if len(stats) > 0 {
			m.calcCursor = (m.calcCursor + len(stats) - 1) % len(stats)
			m.simGrades = nil
		}

	case "right", "l", "down", "j":
		if len(stats) > 0 {
			m.calcCursor = (m.calcCursor + 1) % len(stats)
			m.simGrades = nil
		}

	case "w":
		presets := m.diary.Settings.WeightPresets()
		if len(presets) > 0 {
			m.calcWeightIdx = (m.calcWeightIdx + 1) % len(presets)
		}

	case "W":
		m.cycleWeightProfile()

	case "+", "=":
		if m.calcScenarios && m.calcRemaining < 20 {
			m.calcRemaining++
		}

	case "-", "_":
		if m.calcScenarios && m.calcRemaining > 1 {
			m.calcRemaining--
		}

	case "1":
		if !m.calcScenarios {
			m.simGrades = append(m.simGrades, domain.SimulatedGrade{Value: spec.QuickMarks[0], Weight: m.calcWeight()})
		}
	case "2":
		if !m.calcScenarios {
			m.simGrades = append(m.simGrades, domain.SimulatedGrade{Value: spec.QuickMarks[1], Weight: m.calcWeight()})
		}
	case "3":
		if !m.calcScenarios {
			m.simGrades = append(m.simGrades, domain.SimulatedGrade{Value: spec.QuickMarks[2], Weight: m.calcWeight()})
		}
	case "4":
		if !m.calcScenarios {
			m.simGrades = append(m.simGrades, domain.SimulatedGrade{Value: spec.QuickMarks[3], Weight: m.calcWeight()})
		}

	case "backspace", "u":
		if !m.calcScenarios && len(m.simGrades) > 0 {
			m.simGrades = m.simGrades[:len(m.simGrades)-1]
		}

	case "x":
		if !m.calcScenarios {
			m.simGrades = nil
		}

	case "A":
		if m.calcScenarios {
			return m, nil
		}
		if len(m.simGrades) == 0 {
			m.setStatus(m.tr.StatusSimEmptyApply, true)
			return m, nil
		}
		if m.calcCursor >= 0 && m.calcCursor < len(stats) {
			subj := stats[m.calcCursor].Subject
			p := m.periodFilter
			if p == 0 {
				p = domain.DefaultPeriod(now, m.diary.Settings.PeriodMode)
			}
			count := len(m.simGrades)
			simCopy := append([]domain.SimulatedGrade(nil), m.simGrades...)
			m.commitMutation(func() {
				for _, sg := range simCopy {
					m.diary.AddGrade(subj, sg.Value, sg.Weight, p, "", now, false)
				}
			}, fmt.Sprintf(m.tr.StatusSimApplied, count, subj))
			m.simGrades = nil

			if m.calcFiltered && len(m.visibleSubjectStats(now)) == 0 {
				m.calcFiltered = false
			}
			updatedStats := m.calcSubjectStats(now)
			if len(updatedStats) == 0 {
				m.calcFiltered = false
				m.mode = modeNormal
			} else {
				found := false
				for i, s := range updatedStats {
					if s.Subject == subj {
						m.calcCursor = i
						found = true
						break
					}
				}
				if !found && m.calcFiltered {
					m.calcFiltered = false
					for i, s := range m.cachedSubjectStats(now) {
						if s.Subject == subj {
							m.calcCursor = i
							break
						}
					}
				}
			}
		}
	}
	return m, nil
}

// View returns the declarative Bubble Tea v2 view with alt-screen, mouse mode, and live window title.
func (m Model) View() tea.View {
	var b strings.Builder

	// Header badges (wraps automatically across rows on narrow screens).
	for i, row := range m.renderedHeaderRows() {
		if i > 0 {
			b.WriteByte('\n')
		}
		texts := make([]string, len(row))
		for j, s := range row {
			texts[j] = s.text
		}
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Center, texts...))
	}
	b.WriteString("\n\n")

	// Tab bar (compact labels below 80 columns, wrapped across rows below 56 columns).
	for i, row := range m.renderedTabRows() {
		if i > 0 {
			b.WriteByte('\n')
		}
		texts := make([]string, len(row))
		for j, s := range row {
			texts[j] = s.text
		}
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, texts...))
	}
	b.WriteString("\n\n")

	// Active screen or modal overlay.
	switch m.mode {
	case modeNormal:
		switch m.tab {
		case tabDashboard:
			b.WriteString(m.renderDashboard())
		case tabGrades:
			b.WriteString(m.renderGrades())
		case tabHomework:
			b.WriteString(m.renderHomework())
		case tabExams:
			b.WriteString(m.renderExams())
		case tabStats:
			b.WriteString(m.renderStats())
		case tabFocus:
			b.WriteString(m.renderFocus())
		case tabSchedule:
			b.WriteString(m.renderSchedule())
		case tabSettings:
			b.WriteString(m.renderSettings())
		}
	case modeCalculator:
		b.WriteString(m.renderCalculator())
	case modeBackups:
		b.WriteString(m.renderBackups())
	case modePalette:
		b.WriteString(m.renderPalette())
	case modeHistory:
		b.WriteString(m.renderHistory())
	case modeRemarks:
		b.WriteString(m.renderRemarks())
	case modeAttendance:
		b.WriteString(m.renderAttendance())
	case modeBells:
		b.WriteString(m.renderBells())
	case modeSubtasks:
		b.WriteString(m.renderSubtasks())
	case modeYears:
		b.WriteString(m.renderYears())
	case modeCalendar:
		b.WriteString(m.renderCalendar())
	case modeImportPreview:
		b.WriteString(m.renderImportPreview())
	case modeSnapshots:
		b.WriteString(m.renderSnapshots())
	case modeHelp:
		b.WriteString(m.renderHelp())
	default:
		b.WriteString(m.renderModal())
	}

	// Status bar.
	b.WriteByte('\n')
	if m.statusMsg != "" {
		msg := truncate(m.statusMsg, max(20, m.width-8))
		if m.isError {
			b.WriteString(m.theme.StatusErr.Render("✖", msg))
		} else {
			b.WriteString(m.theme.StatusOK.Render("✔", msg))
		}
		b.WriteByte('\n')
	}

	// Contextual footer hint.
	var help string
	switch m.mode {
	case modeNormal:
		help = m.tr.FooterDefault
		switch m.tab {
		case tabGrades:
			help = m.tr.FooterGrades
		case tabHomework:
			help = m.tr.FooterHW
		case tabExams:
			help = m.tr.FooterExams
		case tabStats:
			help = m.tr.FooterStats
		case tabFocus:
			help = m.tr.FooterFocus
		case tabSchedule:
			help = m.tr.FooterSchedule
		case tabSettings:
			help = m.tr.FooterSettings
		}
	case modeCalculator:
		if m.calcScenarios {
			help = m.tr.FooterCalcScenarios
		} else {
			help = m.tr.FooterCalc
		}
	case modeBackups:
		help = m.tr.FooterBackups
	case modePalette:
		help = m.tr.FooterPalette
	case modeHistory:
		help = m.tr.FooterHistory
	case modeRemarks:
		help = m.tr.FooterRemarks
	case modeAttendance:
		help = m.tr.FooterAttendance
	case modeBells:
		help = m.tr.FooterBells
	case modeSubtasks:
		help = m.tr.FooterSubtasks
	case modeYears:
		help = m.tr.FooterYears
	case modeCalendar:
		help = m.tr.FooterCalendar
	case modeImportPreview:
		if m.pendingImport != nil && m.pendingImport.Kind == storage.ImportKindCSV {
			help = m.tr.FooterImportCSV
		} else {
			help = m.tr.FooterImportPreview
		}
	case modeSnapshots:
		help = m.tr.FooterSnapshots
	case modeHelp:
		help = m.tr.FooterHelp
	default:
		help = m.tr.FooterModal
	}
	b.WriteString(m.theme.Help.Render(truncate(help, max(20, m.width-6))))

	v := tea.NewView(m.theme.ContainerPad.Render(b.String()))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion

	live := m.cachedLiveLessonStatus(m.now())
	switch {
	case m.focus.running:
		v.WindowTitle = fmt.Sprintf("[%s] ediary v%s — %s", m.focus.formatClock(), Version, m.diary.Owner)
	case live.State == domain.LiveLessonInClass:
		badge := fmt.Sprintf(m.tr.LiveBadgeTitleClassFmt, live.CurrentLesson.Subject, live.MinutesLeft)
		v.WindowTitle = fmt.Sprintf("[%s] ediary v%s — %s", badge, Version, m.diary.Owner)
	case live.State == domain.LiveLessonBreak:
		badge := fmt.Sprintf(m.tr.LiveBadgeTitleBreakFmt, live.MinutesLeft)
		v.WindowTitle = fmt.Sprintf("[%s] ediary v%s — %s", badge, Version, m.diary.Owner)
	default:
		v.WindowTitle = fmt.Sprintf("ediary v%s — %s", Version, m.diary.Owner)
	}
	return v
}
