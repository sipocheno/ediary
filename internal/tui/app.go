package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/clipboard"
	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/notify"
	"ediary/internal/storage"
)

const Version = "4.4.1"

// Base layout coordinates (derived dynamically when header/tabs wrap on narrow screens).
const (
	layoutLeftPad = 2
	headerBarY    = 1
	compactWidth  = 80

	externalSyncInterval = 2 * time.Second
)

var (
	// errNoOpMutation signals commitUpdate to roll back without writing or pushing to Undo history.
	errNoOpMutation = errors.New("no-op mutation")
	// errRecordNotFound signals that an edited entity was deleted externally before form submission.
	errRecordNotFound = errors.New("record not found")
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

type headerAction int

const (
	headerNone headerAction = iota
	headerYear
	headerPeriod
	headerSnapshots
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

type gradeSelKey struct {
	isRemark bool
	id       int
}

type dashItemKind int

const (
	dashItemQueueHW dashItemKind = iota
	dashItemQueueExam
	dashItemRiskSubject
	dashItemTodayLesson
)

// dashItem identifies one navigable interactive item on the Dashboard tab.
type dashItem struct {
	kind    dashItemKind
	id      int
	subject string
	title   string
}

// filterState groups search and quick hot filters into a dedicated value struct.
type filterState struct {
	searchQuery     string
	onlyDraftGrades bool
	onlyRemarks     bool
	onlyOverdueHW   bool
	onlyPriorityHW  bool
	onlyExams7d     bool
	onlyRiskStats   bool
}

func (f filterState) hasQuick() bool {
	return f.onlyDraftGrades || f.onlyRemarks || f.onlyOverdueHW || f.onlyPriorityHW || f.onlyExams7d || f.onlyRiskStats
}

func (f filterState) hasAny() bool {
	return f.searchQuery != "" || f.hasQuick()
}

func (f *filterState) clearQuick() {
	f.onlyDraftGrades = false
	f.onlyRemarks = false
	f.onlyOverdueHW = false
	f.onlyPriorityHW = false
	f.onlyExams7d = false
	f.onlyRiskStats = false
}

func (f *filterState) clearAll() {
	f.searchQuery = ""
	f.clearQuick()
}

// clockTickMsg refreshes live lesson/break status and clamps date-dependent cursors every 30 seconds.
type clockTickMsg time.Time

func scheduleClockTick() tea.Cmd {
	return tea.Tick(30*time.Second, func(t time.Time) tea.Msg {
		return clockTickMsg(t)
	})
}

// syncTickMsg polls config.diary_revision every 2 seconds to detect external writes (Telegram bot / CLI).
type syncTickMsg time.Time

func scheduleSyncTick() tea.Cmd {
	return tea.Tick(externalSyncInterval, func(t time.Time) tea.Msg {
		return syncTickMsg(t)
	})
}

// ModelOption configures NewModel cleanly without post-construction mutation boilerplate.
type ModelOption func(*Model)

func WithThemeRegistry(reg *ThemeRegistry) ModelOption {
	return func(m *Model) { m.themeReg = reg }
}

func WithAppConfig(cfg config.Config) ModelOption {
	return func(m *Model) { m.appCfg = cfg }
}

func WithConfigStatus(st config.LoadStatus) ModelOption {
	return func(m *Model) { m.cfgStatus = st }
}

func WithNowFunc(fn func() time.Time) ModelOption {
	return func(m *Model) {
		if fn != nil {
			m.nowFn = fn
		}
	}
}

func WithNotifyFunc(fn func(title, body string) error) ModelOption {
	return func(m *Model) { m.notifyFn = fn }
}

func WithCopyFunc(fn func(text string) error) ModelOption {
	return func(m *Model) {
		if fn != nil {
			m.copyFn = fn
		}
	}
}

func WithIncludeDrafts(include bool) ModelOption {
	return func(m *Model) { m.includeDrafts = include }
}

func WithInitialStatus(msg string) ModelOption {
	return func(m *Model) {
		if strings.TrimSpace(msg) != "" {
			m.statusMsg = msg
			m.isError = false
		}
	}
}

// WithSessionYear overrides the viewed academic year for this session only without overwriting
// the stored ActiveYear on disk unless the user explicitly switches years inside the TUI.
func WithSessionYear(year string) ModelOption {
	return func(m *Model) {
		year = strings.TrimSpace(year)
		if year == "" {
			return
		}
		m.savedActiveYear = m.diary.Settings.ActiveYear
		m.overrideActiveYear = true
		norm := m.diary.EnsureAcademicYear(year, m.now())
		m.diary.Settings.ActiveYear = norm
	}
}

// WithSessionLang overrides the UI language for this session only without overwriting
// the stored Language on disk unless the user explicitly toggles language inside the TUI.
func WithSessionLang(lang string) ModelOption {
	return func(m *Model) {
		lang = strings.TrimSpace(lang)
		if lang == "" {
			return
		}
		m.savedLanguage = m.diary.Settings.Language
		m.overrideLanguage = true
		m.diary.Settings.Language = i18n.NormalizeLang(lang)
		m.tr = i18n.Get(m.diary.Settings.Language)
	}
}

// Model is the root Bubble Tea v2 application state.
// Modal overlays and input forms are delegated polymorphically via activeOverlay.
type Model struct {
	diary        *domain.Diary
	history      *domain.History
	store        storage.Store
	cache        *viewCache
	appCfg       config.Config
	cfgStatus    config.LoadStatus
	themeReg     *ThemeRegistry
	theme        Theme
	tr           i18n.Catalog
	terminalDark bool
	notifyFn     func(title, body string) error
	copyFn       func(text string) error
	nowFn        func() time.Time

	lastDiaryRev        int64
	pendingExternalSync bool

	savedActiveYear    string
	overrideActiveYear bool
	savedLanguage      string
	overrideLanguage   bool

	tab           activeTab
	activeOverlay overlay

	periodFilter    int // 0 = all periods, 1..PeriodCount = specific period
	scheduleWeek    int // 0 = all weeks, 1 = odd (numerator), 2 = even (denominator)
	sortMode        domain.GradeSortMode
	filters         filterState
	hideDoneHW      bool
	hidePastExams   bool
	includeDrafts   bool
	statsMatrix     bool
	chartOverall    bool
	chartCumulative bool

	dashCursor   int
	gradeCursor  int
	hwCursor     int
	examCursor   int
	statCursor   int
	dayCursor    int
	lessonCursor int

	selGrades map[gradeSelKey]bool
	selHW     map[int]bool
	selExams  map[int]bool

	focus focusState

	statusMsg string
	isError   bool
	width     int
	height    int
}

// NewModel initializes the TUI state from a loaded diary, storage backend, and optional overrides.
func NewModel(d *domain.Diary, store storage.Store, opts ...ModelOption) Model {
	const defaultDark = true
	tr := i18n.Get(d.Settings.Language)
	m := Model{
		diary:           d,
		history:         domain.NewHistory(50),
		store:           store,
		cache:           newViewCache(),
		appCfg:          config.Default(),
		themeReg:        NewThemeRegistry(),
		tr:              tr,
		terminalDark:    defaultDark,
		notifyFn:        notify.Send,
		copyFn:          clipboard.Write,
		nowFn:           time.Now,
		tab:             tabDashboard,
		scheduleWeek:    domain.WeekAll,
		hidePastExams:   true,
		chartCumulative: true,
		selGrades:       make(map[gradeSelKey]bool),
		selHW:           make(map[int]bool),
		selExams:        make(map[int]bool),
		width:           112,
		height:          40,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&m)
		}
	}
	m.focus = newFocusState(m.appCfg.PomodoroPresets)
	if m.statusMsg == "" {
		if m.cfgStatus.Warning != "" {
			m.statusMsg = m.cfgStatus.Warning
			m.isError = true
		} else if store != nil {
			m.statusMsg = fmt.Sprintf(m.tr.Status.Loaded, Version, store.Path(), store.Kind())
		}
	}
	m.restorePersistedTimer()
	if store != nil {
		if rev, err := store.DiaryRevision(); err == nil {
			m.lastDiaryRev = rev
		}
	}

	todayDay := int(m.now().In(time.Local).Weekday()) - 1
	if todayDay < 0 || todayDay >= domain.WeekdayCount {
		todayDay = 0
	}
	m.dayCursor = todayDay
	m.theme = NewTheme(d.Settings.Theme, m.terminalDark, m.themeReg)
	m.clampCursors()
	return m
}

func (m Model) now() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

func (m Model) attendanceWarnThreshold() int {
	if m.appCfg.AttendanceWarnThreshold > 0 {
		return m.appCfg.AttendanceWarnThreshold
	}
	return domain.AttendanceUnexcusedWarnThreshold
}

func (m Model) defaultWeightForCategory(cat string) float64 {
	return m.appCfg.DefaultWeightForCategory(cat)
}

func (m Model) isEditingForm() bool {
	_, ok := m.activeOverlay.(*formOverlay)
	return ok
}

func (m Model) isSyncDeferred() bool {
	if m.activeOverlay == nil {
		return false
	}
	switch m.activeOverlay.(type) {
	case *formOverlay, *importPreviewOverlay:
		return true
	default:
		return false
	}
}

func (m *Model) openOverlay(ov overlay) {
	m.activeOverlay = ov
	if m.pendingExternalSync && !m.isSyncDeferred() {
		m.syncFromExternalStore(true)
	}
}

func (m *Model) closeOverlay() {
	m.activeOverlay = nil
	if m.pendingExternalSync {
		m.syncFromExternalStore(true)
	}
}

// validateActiveOverlayAfterSync closes or reconciles overlays whose backing records
// were removed or shifted by an external Telegram/CLI write.
func (m *Model) validateActiveOverlayAfterSync() {
	if m.activeOverlay == nil {
		return
	}
	switch ov := m.activeOverlay.(type) {
	case *subtasksOverlay:
		if _, ok := m.diary.GetHomeworkByID(ov.hwID); !ok {
			m.activeOverlay = nil
		}
	case *calcOverlay:
		stats := ov.subjectStats(*m, m.now())
		if len(stats) == 0 {
			m.activeOverlay = nil
			return
		}
		ov.reconcileSubject(stats)
	}
}

// syncFromExternalStore reloads the latest diary snapshot written by an external process (Telegram bot or CLI),
// preserving any running or paused local Pomodoro timer and CLI session overrides,
// clearing Undo/Redo history so `u` can never clobber external writes, and validating active overlays.
func (m *Model) syncFromExternalStore(notifyStatus bool) bool {
	if m.store == nil {
		return false
	}
	reloaded, newRev, err := m.store.Reload()
	if err != nil {
		return false
	}

	sessionYear := m.diary.Settings.ActiveYear
	sessionLang := m.diary.Settings.Language
	if m.focus.hasActiveTimer() {
		reloaded.ActiveTimer = m.buildTimerState()
	}

	if m.overrideActiveYear && sessionYear != "" {
		m.savedActiveYear = reloaded.Settings.ActiveYear
		norm := reloaded.EnsureAcademicYear(sessionYear, m.now())
		reloaded.Settings.ActiveYear = norm
	}
	if m.overrideLanguage && sessionLang != "" {
		m.savedLanguage = reloaded.Settings.Language
		reloaded.Settings.Language = i18n.NormalizeLang(sessionLang)
	}

	m.diary = reloaded
	m.lastDiaryRev = newRev
	m.pendingExternalSync = false
	m.history.Clear()
	m.clearSelections()
	m.syncPreferences()
	m.validateActiveOverlayAfterSync()
	m.clampCursors()
	if notifyStatus {
		m.setStatus(m.tr.Status.SyncedExternal, false)
	}
	return true
}

// handleSyncTick checks config.diary_revision (via PRAGMA data_version pre-check) and reloads
// only when another process actually modified diary data (ignoring bot_state/bot_users writes).
func (m *Model) handleSyncTick() {
	if m.store == nil {
		return
	}
	rev, err := m.store.DiaryRevision()
	if err != nil || rev == m.lastDiaryRev {
		return
	}
	if m.isSyncDeferred() {
		m.pendingExternalSync = true
		return
	}
	m.syncFromExternalStore(true)
}

// Init queries the terminal background color, starts the 30-second clock ticker and 2-second sync ticker,
// and resumes Pomodoro ticking if a running timer was restored from disk.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{
		tea.RequestBackgroundColor,
		scheduleClockTick(),
		scheduleSyncTick(),
	}
	if m.focus.running {
		cmds = append(cmds, scheduleFocusTick(m.focus.tickID))
	}
	return tea.Batch(cmds...)
}

// Cached domain aggregation accessors.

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

// dashboardInteractiveItems returns the ordered list of keyboard-navigable items on tabDashboard:
// Smart Queue (up to 4), Subjects to watch (RiskSubjects), and Today's Lessons.
func (m Model) dashboardInteractiveItems(now time.Time) []dashItem {
	dash := m.cachedDashboard(now)
	items := make([]dashItem, 0, 12)
	if !dash.IsArchiveYear {
		limit := min(4, len(dash.SmartQueue))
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

// Multi-select helpers.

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
	if m.tab != t {
		m.clearSelections()
		m.tab = t
	}
}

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

func (m *Model) setStatus(msg string, isErr bool) {
	m.statusMsg = msg
	m.isError = isErr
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
		activeScale := m.diary.ActiveYearConfig().GradingScale
		text := fmt.Sprintf("[%s] %s: %s (×%s) %s", g.Date.Format("2006-01-02"), g.Subject, domain.FormatGradeValue(g.Value, activeScale), domain.FormatWeight(g.Weight), g.Comment)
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
			return m.yankText(r.Subject, fmt.Sprintf("%s: Year %s («%s»)", r.Subject, domain.FormatAverage(r.YearWeighted, activeScale), domain.FormatGradeValue(r.AnnualGrade, activeScale)))
		}
		stats := m.visibleSubjectStats(now)
		if len(stats) == 0 || m.statCursor < 0 || m.statCursor >= len(stats) {
			m.setStatus(m.tr.Status.CopyEmpty, true)
			return nil
		}
		s := stats[m.statCursor]
		return m.yankText(s.Subject, fmt.Sprintf("%s: %s («%s», %d grades)", s.Subject, domain.FormatAverage(s.Average, scale), domain.FormatGradeValue(s.PeriodGrade, scale), s.Count))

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
	tags := make([]string, 0, 6)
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

func (m *Model) cycleScheduleWeek() {
	m.scheduleWeek = (m.scheduleWeek + 1) % 3
	m.lessonCursor = 0
	m.clampCursors()
	m.setStatus(fmt.Sprintf(m.tr.Schedule.StatusWeekSet, m.tr.Schedule.WeekParityLabels[m.scheduleWeek]), false)
}

func (m *Model) syncPreferences() {
	m.theme = NewTheme(m.diary.Settings.Theme, m.terminalDark, m.themeReg)
	m.tr = i18n.Get(m.diary.Settings.Language)
	if maxP := m.diary.ActiveYearConfig().PeriodCount(); m.periodFilter > maxP {
		m.periodFilter = 0
	}
	if m.activeOverlay != nil {
		m.activeOverlay.SyncTheme(m)
	}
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

func (m Model) visibleGrades() []domain.GradeListEntry {
	entries := m.diary.FilterGradesAndRemarks(m.periodFilter, m.filters.searchQuery, m.sortMode)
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
	hws := m.diary.FilterHomeworks(m.filters.searchQuery, m.hideDoneHW)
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
	stats := m.cachedSubjectStats(now)
	if !m.filters.onlyRiskStats {
		return stats
	}
	spec := m.diary.EffectiveYearConfig(m.periodFilter).ScaleSpec()
	out := make([]domain.SubjectStat, 0, len(stats))
	for _, s := range stats {
		belowGoal := s.PersonalGoal >= spec.MinGoal && !s.GoalMet
		drifting := s.HasDrift && s.Drift30d <= -spec.DriftThreshold
		if s.Tier <= 1 || belowGoal || drifting || len(s.Anomalies) > 0 {
			out = append(out, s)
		}
	}
	return out
}

func (m Model) visibleAnnualMatrix() []domain.AnnualSubjectRow {
	rows := m.cachedAnnualMatrix()
	if !m.filters.onlyRiskStats {
		return rows
	}
	spec := m.diary.ActiveYearConfig().ScaleSpec()
	out := make([]domain.AnnualSubjectRow, 0, len(rows))
	for _, r := range rows {
		belowGoal := r.HasAnnual && r.PersonalGoal >= spec.MinGoal && r.AnnualGrade < r.PersonalGoal
		if (r.HasAnnual && r.AnnualTier <= 1) || belowGoal {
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

func (m *Model) saveDiary() error {
	if m.store == nil {
		return nil
	}
	var err error
	if !m.overrideActiveYear && !m.overrideLanguage {
		err = m.store.Save(m.diary)
	} else {
		toSave := m.diary.Clone()
		if m.overrideActiveYear && m.savedActiveYear != "" {
			toSave.Settings.ActiveYear = m.savedActiveYear
		}
		if m.overrideLanguage && m.savedLanguage != "" {
			toSave.Settings.Language = m.savedLanguage
		}
		err = m.store.Save(toSave)
		if err == nil {
			m.diary.UpdatedAt = toSave.UpdatedAt
		}
	}
	if err == nil {
		if rev, revErr := m.store.DiaryRevision(); revErr == nil {
			m.lastDiaryRev = rev
		}
		m.pendingExternalSync = false
	}
	return err
}

// commitUpdate executes fn atomically inside Store.Update (BEGIN IMMEDIATE for SQLite),
// preserving session -year/-lang overrides and active/paused Pomodoro state,
// clearing stale Undo history if an external process committed beforehand, and recording Undo history when recordHistory is true.
func (m *Model) commitUpdate(recordHistory bool, fn func(*domain.Diary) (string, error)) bool {
	now := m.now()
	prevLocal := m.diary
	sessionYear := ""
	sessionLang := ""
	if prevLocal != nil {
		sessionYear = prevLocal.Settings.ActiveYear
		sessionLang = prevLocal.Settings.Language
	}

	if m.store == nil {
		preSnap := m.diary.Clone()
		msg, err := fn(m.diary)
		if err != nil {
			if errors.Is(err, errRecordNotFound) {
				m.setStatus(m.tr.Errors.RecordNotFound, true)
			} else if !errors.Is(err, errNoOpMutation) {
				m.setStatus(fmt.Sprintf(m.tr.Status.SaveErr, err), true)
			}
			return false
		}
		if recordHistory {
			m.history.PushLabeled(preSnap, msg, now)
		}
		m.syncPreferences()
		m.clampCursors()
		if msg != "" {
			m.setStatus(msg, false)
		}
		return true
	}

	var (
		preSnap         *domain.Diary
		externalChanged bool
		statusMsg       string
		diskYear        string
		diskLang        string
	)

	updated, err := m.store.Update(func(d *domain.Diary) error {
		diskYear = d.Settings.ActiveYear
		diskLang = d.Settings.Language
		if m.overrideActiveYear && sessionYear != "" {
			norm := d.EnsureAcademicYear(sessionYear, now)
			d.Settings.ActiveYear = norm
		}
		if m.overrideLanguage && sessionLang != "" {
			d.Settings.Language = i18n.NormalizeLang(sessionLang)
		}
		if m.focus.hasActiveTimer() {
			d.ActiveTimer = m.buildTimerState()
		}

		preSnap = d.Clone()
		if prevLocal != nil && !domain.DiffDiaries(prevLocal, preSnap).IsEmpty() {
			externalChanged = true
		}

		msg, fnErr := fn(d)
		if fnErr != nil {
			return fnErr
		}
		statusMsg = msg

		if m.overrideActiveYear && diskYear != "" {
			d.Settings.ActiveYear = diskYear
		}
		if m.overrideLanguage && diskLang != "" {
			d.Settings.Language = diskLang
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errRecordNotFound) {
			if externalChanged || m.pendingExternalSync {
				m.syncFromExternalStore(false)
			}
			m.setStatus(m.tr.Errors.RecordNotFound, true)
			return false
		}
		if errors.Is(err, errNoOpMutation) {
			if externalChanged || m.pendingExternalSync {
				m.syncFromExternalStore(false)
			}
			return false
		}
		m.setStatus(fmt.Sprintf(m.tr.Status.SaveErr, err), true)
		return false
	}

	if m.overrideActiveYear && sessionYear != "" {
		m.savedActiveYear = diskYear
		norm := updated.EnsureAcademicYear(sessionYear, now)
		updated.Settings.ActiveYear = norm
	}
	if m.overrideLanguage && sessionLang != "" {
		m.savedLanguage = diskLang
		updated.Settings.Language = i18n.NormalizeLang(sessionLang)
	}

	if externalChanged {
		m.history.Clear()
	}
	if recordHistory && preSnap != nil {
		m.history.PushLabeled(preSnap, statusMsg, now)
	}

	m.diary = updated
	if rev, revErr := m.store.DiaryRevision(); revErr == nil {
		m.lastDiaryRev = rev
	}
	m.pendingExternalSync = false
	m.syncPreferences()
	m.clampCursors()
	if statusMsg != "" {
		m.setStatus(statusMsg, false)
	}
	return true
}

func (m *Model) commitMutation(mutate func(), okMsg string) bool {
	return m.commitUpdate(true, func(d *domain.Diary) (string, error) {
		orig := m.diary
		m.diary = d
		defer func() { m.diary = orig }()
		mutate()
		return okMsg, nil
	})
}

func (m *Model) saveAndNotify(okMsg string) {
	if err := m.saveDiary(); err != nil {
		m.setStatus(fmt.Sprintf(m.tr.Status.SaveErr, err), true)
		return
	}
	m.setStatus(okMsg, false)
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
	m.overrideLanguage = false
	m.commitUpdate(false, func(d *domain.Diary) (string, error) {
		d.Settings.Language = next
		return fmt.Sprintf(i18n.Get(next).Status.LangSet, i18n.Get(next).LangName), nil
	})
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

func (m *Model) applyUndoOrRedo(isRedo bool) {
	if m.store != nil {
		if rev, err := m.store.DiaryRevision(); err == nil && rev != m.lastDiaryRev {
			m.syncFromExternalStore(true)
			return
		}
	}
	now := m.now()
	var target *domain.Diary
	var ok bool
	if isRedo {
		target, ok = m.history.Redo(m.diary, now)
		if !ok {
			m.setStatus(m.tr.Status.RedoEmpty, true)
			return
		}
	} else {
		target, ok = m.history.Undo(m.diary, now)
		if !ok {
			m.setStatus(m.tr.Status.UndoEmpty, true)
			return
		}
	}

	if m.focus.hasActiveTimer() {
		target.ActiveTimer = m.buildTimerState()
	}
	m.diary = target
	m.clearSelections()
	m.syncPreferences()
	m.clampCursors()
	if isRedo {
		m.saveAndNotify(m.tr.Status.RedoOK)
	} else {
		m.saveAndNotify(m.tr.Status.UndoOK)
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
	if !m.diary.IsPrimaryYear() {
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.Soon.Padding(0, 1).Render(m.tr.Nav.ArchiveYearBadge),
			action: headerYear,
		})
	} else {
		live := m.cachedLiveLessonStatus(now)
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

	if m.periodFilter > 0 {
		if _, frozen := m.diary.GetPeriodSnapshot(m.periodFilter); frozen {
			secondaryItems = append(secondaryItems, headerSegment{
				text:   m.theme.StatusOK.Padding(0, 1).Render(m.tr.Periods.FrozenBadge),
				action: headerSnapshots,
			})
		}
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
			text:   m.theme.FilterBadge.Render("⏱ " + m.focus.formatClock()),
			action: headerFocus,
		})
	}
	if qf := m.activeQuickFilterSummary(); qf != "" {
		secondaryItems = append(secondaryItems, headerSegment{
			text:   m.theme.PeriodBadge.Render(truncate(qf, min(26, max(12, availW-4)))),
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

func (m Model) currentSelectedSubject() string {
	now := m.now()
	switch m.tab {
	case tabDashboard:
		if item, ok := m.selectedDashItem(now); ok {
			return item.subject
		}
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
		if r, ok := m.activeOverlay.(resizableOverlay); ok {
			r.Resize(&m)
		}
		return m, nil

	case tea.BackgroundColorMsg:
		m.terminalDark = msg.IsDark()
		m.syncPreferences()
		return m, nil

	case clockTickMsg:
		m.clampCursors()
		return m, scheduleClockTick()

	case syncTickMsg:
		m.handleSyncTick()
		return m, scheduleSyncTick()

	case focusTickMsg:
		cmd := m.handleFocusTick(msg)
		return m, cmd

	case tea.MouseWheelMsg:
		if m.activeOverlay != nil {
			cmd := m.activeOverlay.HandleWheel(&m, msg)
			return m, cmd
		}
		switch msg.Button {
		case tea.MouseWheelUp:
			m.moveCursor(-1)
		case tea.MouseWheelDown:
			m.moveCursor(1)
		}
		return m, nil

	case tea.MouseClickMsg:
		if m.activeOverlay != nil {
			cmd := m.activeOverlay.HandleClick(&m, msg)
			return m, cmd
		}
		return m.updateMouseClick(msg)

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			m.persistFocusTimer(true)
			return m, tea.Quit
		}
		if m.activeOverlay != nil {
			cmd := m.activeOverlay.UpdateKey(&m, msg)
			return m, cmd
		}
		return m.updateNormal(msg)
	}

	if m.activeOverlay != nil {
		cmd := m.activeOverlay.UpdateMsg(&m, msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) updateMouseClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	now := m.now()

	// Click on header badges.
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

	// Click on top tab bar.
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

	// Click on Focus heatmap or Recent focus sessions list.
	if m.tab == tabFocus && msg.Button == tea.MouseLeft {
		if m.handleFocusHeatmapClick(msg.X, msg.Y, now) {
			return m, nil
		}
		if m.handleFocusSessionClick(msg.X, msg.Y, now) {
			return m, nil
		}
	}

	// Click on Schedule weekday chips or Week-parity badge.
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
					m.setStatus(fmt.Sprintf(m.tr.Grades.RemarkPopupFmt, r.Subject, r.Date.Format("2006-01-02"), r.Text), false)
					if alreadySelected || msg.Button == tea.MouseRight {
						cmd := m.openRemarksOverlay(r.ID)
						return m, cmd
					}
					return m, nil
				}
				if msg.Button == tea.MouseRight {
					id := e.Grade.ID
					if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						if !d.ToggleGradeDraftByID(id, now) {
							return "", errRecordNotFound
						}
						return m.tr.Grades.StatusDraftToggled, nil
					}) {
						m.selectEntryByID(false, id)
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
		n := len(m.visibleLessons())
		if n > 0 {
			m.lessonCursor = max(0, min(n-1, m.lessonCursor+delta))
		}
	}
}

func (m Model) updateNormal(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	now := m.now()
	m.clampCursors()

	switch msg.String() {
	case "q":
		m.persistFocusTimer(true)
		return m, tea.Quit

	case "?":
		m.openOverlay(&helpOverlay{})
		return m, nil

	case ":", "ctrl+p":
		cmd := m.openPaletteOverlay()
		return m, cmd

	case "G":
		cmd := m.openGPAPlannerOverlay()
		return m, cmd

	case "I":
		subj := m.currentSelectedSubject()
		if subj == "" {
			m.setStatus(m.tr.Errors.NoSubjectPick, true)
			return m, nil
		}
		cmd := m.openSubjectCardOverlay(subj)
		return m, cmd

	case "Y":
		cmd := m.openYearsOverlay("")
		return m, cmd

	case "S":
		m.cycleGradingScale()

	case "U":
		cmd := m.openHistoryOverlay()
		return m, cmd

	case "M":
		cmd := m.openRemarksOverlay(0)
		return m, cmd

	case "A":
		cmd := m.openAttendanceOverlay(0)
		return m, cmd

	case "K":
		cmd := m.openCalendarOverlay()
		return m, cmd

	case "y":
		return m, m.yankCurrentContext()

	case "Z":
		cmd := m.openSnapshotsOverlay()
		return m, cmd

	case "W":
		m.cycleWeightProfile()

	case "esc":
		if m.selectionCountForTab(m.tab) > 0 {
			m.clearSelections()
			m.setStatus(m.tr.Bulk.StatusCleared, false)
			return m, nil
		}
		if m.filters.hasAny() {
			hadQuick := m.filters.hasQuick()
			m.clearAllFilters()
			if hadQuick {
				m.setStatus(m.tr.Stats.StatusAllFiltersClr, false)
			} else {
				m.setStatus(m.tr.Status.FilterCleared, false)
			}
		}

	case "tab":
		m.switchTab((m.tab + 1) % tabCount)
	case "shift+tab":
		m.switchTab((m.tab + tabCount - 1) % tabCount)
	case "1":
		m.switchTab(tabDashboard)
	case "2":
		m.switchTab(tabGrades)
	case "3":
		m.switchTab(tabHomework)
	case "4":
		m.switchTab(tabExams)
	case "5":
		m.switchTab(tabStats)
	case "6":
		m.switchTab(tabFocus)
	case "7":
		m.switchTab(tabSchedule)
	case "8":
		m.switchTab(tabSettings)

	case "left", "h":
		switch m.tab {
		case tabSchedule:
			m.dayCursor = (m.dayCursor + domain.WeekdayCount - 1) % domain.WeekdayCount
			m.lessonCursor = 0
		case tabFocus:
			m.cycleFocusSubject(-1)
		default:
			m.switchTab((m.tab + tabCount - 1) % tabCount)
		}

	case "right", "l":
		switch m.tab {
		case tabSchedule:
			m.dayCursor = (m.dayCursor + 1) % domain.WeekdayCount
			m.lessonCursor = 0
		case tabFocus:
			m.cycleFocusSubject(1)
		default:
			m.switchTab((m.tab + 1) % tabCount)
		}

	case "w":
		if m.tab == tabSchedule {
			m.cycleScheduleWeek()
		}

	case "C":
		if m.tab == tabSchedule {
			cmd := m.openCopyDayForm(m.dayCursor)
			return m, cmd
		}

	case "0":
		if m.tab == tabSchedule {
			todayDay := int(now.In(time.Local).Weekday()) - 1
			if todayDay < 0 || todayDay >= domain.WeekdayCount {
				todayDay = 0
			}
			m.dayCursor = todayDay
			m.scheduleWeek = domain.CurrentWeekParity(now)
			m.lessonCursor = 0
			m.setStatus(fmt.Sprintf(m.tr.Schedule.StatusTodayJump, m.tr.Nav.Weekdays[todayDay]), false)
		}

	case "[":
		yc := m.diary.ActiveYearConfig()
		maxP := yc.PeriodCount()
		m.periodFilter = (m.periodFilter + maxP) % (maxP + 1)
		m.clearSelections()
		m.clampCursors()
		m.setStatus(fmt.Sprintf(m.tr.Status.PeriodSet, m.tr.PeriodLabel(m.periodFilter, yc.PeriodMode)), false)

	case "]":
		yc := m.diary.ActiveYearConfig()
		maxP := yc.PeriodCount()
		m.periodFilter = (m.periodFilter + 1) % (maxP + 1)
		m.clearSelections()
		m.clampCursors()
		m.setStatus(fmt.Sprintf(m.tr.Status.PeriodSet, m.tr.PeriodLabel(m.periodFilter, yc.PeriodMode)), false)

	case "o":
		switch m.tab {
		case tabGrades:
			m.filters.onlyDraftGrades = !m.filters.onlyDraftGrades
			if m.filters.onlyDraftGrades {
				m.filters.onlyRemarks = false
			}
			m.clearSelections()
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterDrafts, m.filters.onlyDraftGrades)
		case tabHomework:
			m.filters.onlyOverdueHW = !m.filters.onlyOverdueHW
			m.clearSelections()
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterOverdueHW, m.filters.onlyOverdueHW)
		case tabExams:
			m.filters.onlyExams7d = !m.filters.onlyExams7d
			m.clearSelections()
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterExams7d, m.filters.onlyExams7d)
		case tabStats:
			m.filters.onlyRiskStats = !m.filters.onlyRiskStats
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterRiskStats, m.filters.onlyRiskStats)
		}

	case "!":
		switch m.tab {
		case tabGrades:
			m.filters.onlyRemarks = !m.filters.onlyRemarks
			if m.filters.onlyRemarks {
				m.filters.onlyDraftGrades = false
			}
			m.clearSelections()
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Grades.QFilterRemarks, m.filters.onlyRemarks)
		case tabHomework:
			m.filters.onlyPriorityHW = !m.filters.onlyPriorityHW
			m.clearSelections()
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterPrioHW, m.filters.onlyPriorityHW)
		}

	case "P":
		m.toggleDraftPreview()

	case "N":
		m.toggleNotifications()

	case "F":
		switch m.tab {
		case tabDashboard:
			if !m.diary.IsPrimaryYear() {
				m.setStatus(m.tr.Focus.StatusNoItem, true)
				return m, nil
			}
			if item, ok := m.selectedDashItem(now); ok && (item.kind == dashItemQueueHW || item.kind == dashItemQueueExam) {
				tKind := domain.TargetKindHW
				if item.kind == dashItemQueueExam {
					tKind = domain.TargetKindExam
				}
				m.focusOnTarget(tKind, item.id, item.subject, item.title)
				return m, nil
			}
			queue := m.cachedSmartQueue(now)
			if len(queue) == 0 {
				m.setStatus(m.tr.Focus.StatusNoItem, true)
			} else {
				top := queue[0]
				m.focusOnTarget(top.Kind, top.ID, top.Subject, top.Title)
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if len(hws) == 0 || m.hwCursor >= len(hws) {
				m.setStatus(m.tr.Focus.StatusNoItem, true)
			} else {
				h := hws[m.hwCursor]
				m.focusOnTarget(domain.TargetKindHW, h.ID, h.Subject, h.Task)
			}
		case tabExams:
			exams := m.visibleExams(now)
			if len(exams) == 0 || m.examCursor >= len(exams) {
				m.setStatus(m.tr.Focus.StatusNoItem, true)
			} else {
				ex := exams[m.examCursor]
				m.focusOnTarget(domain.TargetKindExam, ex.ID, ex.Subject, ex.Title)
			}
		}

	case "D":
		if m.tab == tabGrades {
			if len(m.selGrades) > 0 {
				gradeIDs, _ := m.selectedGradeIDs()
				if len(gradeIDs) == 0 {
					m.clearSelections()
					m.setStatus(m.tr.Bulk.StatusNoChange, false)
					return m, nil
				}
				changed := 0
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					changed = d.ToggleDraftBulk(gradeIDs, now)
					if changed == 0 {
						return "", errNoOpMutation
					}
					return fmt.Sprintf(m.tr.Bulk.StatusDraftToggled, changed), nil
				})
				if changed == 0 {
					m.setStatus(m.tr.Bulk.StatusNoChange, false)
				}
				m.clearSelections()
				return m, nil
			}
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) && !entries[m.gradeCursor].IsRemark {
				id := entries[m.gradeCursor].Grade.ID
				if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.ToggleGradeDraftByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Grades.StatusDraftToggled, nil
				}) {
					m.selectEntryByID(false, id)
				}
			}
		}

	case ">":
		if m.tab == tabGrades && len(m.selGrades) > 0 {
			gradeIDs, remarkIDs := m.selectedGradeIDs()
			cmd := m.openBulkMovePeriodForm(gradeIDs, remarkIDs)
			return m, cmd
		}

	case "s":
		switch m.tab {
		case tabGrades:
			m.sortMode = (m.sortMode + 1) % 4
			m.setStatus(fmt.Sprintf(m.tr.Status.SortSet, m.tr.Nav.SortLabels[m.sortMode]), false)
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				cmd := m.openSubtasksOverlay(hws[m.hwCursor].ID, 0)
				return m, cmd
			}
		case tabFocus:
			m.skipFocusPhase()
		}

	case "v":
		switch m.tab {
		case tabStats:
			m.statsMatrix = !m.statsMatrix
			m.clampCursors()
			if m.statsMatrix {
				m.setStatus(m.tr.Stats.StatusMatrix, false)
			} else {
				m.setStatus(m.tr.Stats.StatusTargets, false)
			}
		case tabGrades:
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) {
				e := entries[m.gradeCursor]
				k := gradeSelKey{isRemark: e.IsRemark, id: e.ID()}
				if m.selGrades[k] {
					delete(m.selGrades, k)
				} else {
					m.selGrades[k] = true
				}
				m.moveCursor(1)
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				id := hws[m.hwCursor].ID
				if m.selHW[id] {
					delete(m.selHW, id)
				} else {
					m.selHW[id] = true
				}
				m.moveCursor(1)
			}
		case tabExams:
			exams := m.visibleExams(now)
			if m.examCursor >= 0 && m.examCursor < len(exams) {
				id := exams[m.examCursor].ID
				if m.selExams[id] {
					delete(m.selExams, id)
				} else {
					m.selExams[id] = true
				}
				m.moveCursor(1)
			}
		}

	case "V":
		switch m.tab {
		case tabGrades:
			entries := m.visibleGrades()
			if len(m.selGrades) == len(entries) && len(entries) > 0 {
				clear(m.selGrades)
				m.setStatus(m.tr.Bulk.StatusCleared, false)
			} else if len(entries) > 0 {
				clear(m.selGrades)
				for _, e := range entries {
					m.selGrades[gradeSelKey{isRemark: e.IsRemark, id: e.ID()}] = true
				}
				m.setStatus(fmt.Sprintf(m.tr.Bulk.StatusSelectedAll, len(entries)), false)
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if len(m.selHW) == len(hws) && len(hws) > 0 {
				clear(m.selHW)
				m.setStatus(m.tr.Bulk.StatusCleared, false)
			} else if len(hws) > 0 {
				clear(m.selHW)
				for _, h := range hws {
					m.selHW[h.ID] = true
				}
				m.setStatus(fmt.Sprintf(m.tr.Bulk.StatusSelectedAll, len(hws)), false)
			}
		case tabExams:
			exams := m.visibleExams(now)
			if len(m.selExams) == len(exams) && len(exams) > 0 {
				clear(m.selExams)
				m.setStatus(m.tr.Bulk.StatusCleared, false)
			} else if len(exams) > 0 {
				clear(m.selExams)
				for _, ex := range exams {
					m.selExams[ex.ID] = true
				}
				m.setStatus(fmt.Sprintf(m.tr.Bulk.StatusSelectedAll, len(exams)), false)
			}
		}

	case "x":
		if m.tab == tabFocus {
			m.focus.resetPhase()
			if m.persistFocusTimer(false) {
				m.setStatus(m.tr.Focus.StatusReset, false)
			}
		}

	case "g":
		switch m.tab {
		case tabStats:
			m.chartOverall = !m.chartOverall
			if m.chartOverall {
				m.setStatus(m.tr.Stats.StatusChartAll, false)
			} else {
				m.setStatus(m.tr.Stats.StatusChartSubj, false)
			}
		case tabFocus:
			m.toggleFocusHeatmapScope()
		case tabSchedule:
			cmd := m.openBellsOverlay(0)
			return m, cmd
		}

	case "m":
		if m.tab == tabStats {
			m.chartCumulative = !m.chartCumulative
			if m.chartCumulative {
				m.setStatus(m.tr.Stats.StatusChartCum, false)
			} else {
				m.setStatus(m.tr.Stats.StatusChartWeek, false)
			}
		}

	case "f":
		switch m.tab {
		case tabGrades:
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) {
				subj := entries[m.gradeCursor].Subject()
				if strings.EqualFold(m.filters.searchQuery, subj) {
					m.filters.searchQuery = ""
					m.clearSelections()
					m.clampCursors()
					m.setStatus(m.tr.Status.FilterCleared, false)
				} else {
					m.filters.searchQuery = subj
					m.clearSelections()
					m.clampCursors()
					m.setStatus(fmt.Sprintf(m.tr.Grades.StatusSubjFilterOn, subj), false)
				}
			}
		case tabHomework:
			m.hideDoneHW = !m.hideDoneHW
			m.clearSelections()
			m.clampCursors()
			if m.hideDoneHW {
				m.setStatus(m.tr.Homework.StatusHidden, false)
			} else {
				m.setStatus(m.tr.Homework.StatusShown, false)
			}
		case tabExams:
			m.hidePastExams = !m.hidePastExams
			m.clearSelections()
			m.clampCursors()
			if m.hidePastExams {
				m.setStatus(m.tr.Status.ExamsUpOnly, false)
			} else {
				m.setStatus(m.tr.Status.ExamsAll, false)
			}
		case tabFocus:
			m.cycleFocusTarget()
		}

	case "X":
		if m.tab == tabHomework {
			removed := 0
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				removed = d.ClearDoneHomeworks(now)
				if removed == 0 {
					return "", errNoOpMutation
				}
				return fmt.Sprintf(m.tr.Homework.StatusCleared, removed), nil
			})
			if removed == 0 {
				m.setStatus(m.tr.Homework.StatusNoneClear, true)
			} else {
				m.clearSelections()
			}
		}

	case "t":
		m.cycleTheme()

	case "L":
		m.toggleLanguage()

	case "b":
		m.createBackup()

	case "B":
		cmd := m.openBackupsOverlay()
		return m, cmd

	case "n":
		subj := m.currentSelectedSubject()
		if subj == "" {
			m.setStatus(m.tr.Errors.NoSubjectPick, true)
			return m, nil
		}
		cmd := m.openSubjectNoteForm(subj)
		return m, cmd

	case "R":
		subj := m.currentSelectedSubject()
		if subj == "" {
			m.setStatus(m.tr.Errors.NoSubjectPick, true)
			return m, nil
		}
		cmd := m.openRenameSubjectForm(subj)
		return m, cmd

	case "u":
		m.applyUndoOrRedo(false)

	case "ctrl+r":
		m.applyUndoOrRedo(true)

	case "up", "k":
		m.moveCursor(-1)

	case "down", "j":
		m.moveCursor(1)

	case "a":
		switch m.tab {
		case tabHomework:
			cmd := m.openHWForm(nil)
			return m, cmd
		case tabExams:
			cmd := m.openExamForm(nil)
			return m, cmd
		case tabFocus:
			cmd := m.openLogStudyForm()
			return m, cmd
		case tabSchedule:
			cmd := m.openLessonForm(nil)
			return m, cmd
		case tabSettings:
			cmd := m.openSettingsForm()
			return m, cmd
		default:
			m.switchTab(tabGrades)
			cmd := m.openGradeForm(nil)
			return m, cmd
		}

	case "r":
		switch m.tab {
		case tabGrades:
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) {
				e := entries[m.gradeCursor]
				if e.IsRemark {
					r := e.Remark
					cmd := m.openRemarkForm(&r, false)
					return m, cmd
				}
				g := e.Grade
				cmd := m.openGradeForm(&g)
				return m, cmd
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				h := hws[m.hwCursor]
				cmd := m.openHWForm(&h)
				return m, cmd
			}
		case tabExams:
			exams := m.visibleExams(now)
			if m.examCursor >= 0 && m.examCursor < len(exams) {
				ex := exams[m.examCursor]
				cmd := m.openExamForm(&ex)
				return m, cmd
			}
		case tabFocus:
			sessions := m.diary.RecentStudySessions(m.filters.searchQuery)
			if m.focus.sessionCursor >= 0 && m.focus.sessionCursor < len(sessions) {
				s := sessions[m.focus.sessionCursor]
				cmd := m.openEditStudyForm(&s)
				return m, cmd
			}
		case tabSchedule:
			lessons := m.visibleLessons()
			if m.lessonCursor >= 0 && m.lessonCursor < len(lessons) {
				l := lessons[m.lessonCursor]
				cmd := m.openLessonForm(&l)
				return m, cmd
			}
		case tabSettings:
			cmd := m.openSettingsForm()
			return m, cmd
		}

	case "p":
		switch m.tab {
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				id := hws[m.hwCursor].ID
				if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.ToggleHomeworkPriorityByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Homework.StatusPrioToggled, nil
				}) {
					m.selectHWByID(id)
				}
			}
		case tabFocus:
			m.cycleFocusPreset()
		case tabSchedule:
			lessons := m.visibleLessons()
			if m.lessonCursor >= 0 && m.lessonCursor < len(lessons) {
				id := lessons[m.lessonCursor].ID
				if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					nextP, ok := d.CycleLessonParityByID(id, now)
					if !ok {
						return "", errRecordNotFound
					}
					return fmt.Sprintf(m.tr.Schedule.StatusParityCycled, m.tr.Schedule.WeekParityLabels[nextP]), nil
				}) {
					m.selectLessonByID(id)
				}
			}
		}

	case "space", " ":
		switch m.tab {
		case tabDashboard:
			if item, ok := m.selectedDashItem(now); ok {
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
		case tabGrades:
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) && entries[m.gradeCursor].IsRemark {
				id := entries[m.gradeCursor].Remark.ID
				if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.ToggleRemarkResolvedByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Grades.StatusRemarkRes, nil
				}) {
					m.selectEntryByID(true, id)
				}
			}
		case tabHomework:
			if len(m.selHW) > 0 {
				ids := m.selectedHWIDs()
				done := 0
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					done = d.CompleteHomeworksBulk(ids, now)
					if done == 0 {
						return "", errNoOpMutation
					}
					return fmt.Sprintf(m.tr.Bulk.StatusHWCompleted, done), nil
				})
				if done == 0 {
					m.setStatus(m.tr.Bulk.StatusNoChange, false)
				}
				m.clearSelections()
				return m, nil
			}
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				m.toggleHomeworkComplete(hws[m.hwCursor].ID)
			}
		case tabExams:
			if len(m.selExams) > 0 {
				ids := m.selectedExamIDs()
				changed := 0
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					changed = d.SetExamsPreparedBulk(ids, true, now)
					if changed == 0 {
						return "", errNoOpMutation
					}
					return fmt.Sprintf(m.tr.Bulk.StatusExamsReady, changed), nil
				})
				if changed == 0 {
					m.setStatus(m.tr.Bulk.StatusNoChange, false)
				}
				m.clearSelections()
				return m, nil
			}
			exams := m.visibleExams(now)
			if m.examCursor >= 0 && m.examCursor < len(exams) {
				id := exams[m.examCursor].ID
				if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.ToggleExamPreparedByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Status.ExamToggled, nil
				}) {
					m.selectExamByID(id)
				}
			}
		case tabFocus:
			cmd := m.toggleFocusTimer()
			return m, cmd
		}

	case "enter":
		switch m.tab {
		case tabDashboard:
			if item, ok := m.selectedDashItem(now); ok {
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
					cmd := m.openSubjectCardOverlay(item.subject)
					return m, cmd
				case dashItemTodayLesson:
					todayDay := int(now.In(time.Local).Weekday()) - 1
					if todayDay >= 0 && todayDay < domain.WeekdayCount {
						m.switchTab(tabSchedule)
						m.dayCursor = todayDay
						m.scheduleWeek = domain.CurrentWeekParity(now)
						m.selectLessonByID(item.id)
					}
				}
			}
		case tabGrades:
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) {
				e := entries[m.gradeCursor]
				if e.IsRemark {
					r := e.Remark
					m.setStatus(fmt.Sprintf(m.tr.Grades.RemarkPopupFmt, r.Subject, r.Date.Format("2006-01-02"), r.Text), false)
					cmd := m.openRemarksOverlay(r.ID)
					return m, cmd
				}
				cmd := m.openSubjectCardOverlay(e.Grade.Subject)
				return m, cmd
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				m.toggleHomeworkComplete(hws[m.hwCursor].ID)
			}
		case tabExams:
			exams := m.visibleExams(now)
			if m.examCursor >= 0 && m.examCursor < len(exams) {
				id := exams[m.examCursor].ID
				if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.ToggleExamPreparedByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Status.ExamToggled, nil
				}) {
					m.selectExamByID(id)
				}
			}
		case tabStats:
			cmd := m.openCalculatorForSubject(m.currentSelectedSubject(), false)
			return m, cmd
		case tabFocus:
			cmd := m.toggleFocusTimer()
			return m, cmd
		case tabSettings:
			cmd := m.openSettingsForm()
			return m, cmd
		}

	case "c":
		cmd := m.openCalculatorForSubject(m.currentSelectedSubject(), false)
		return m, cmd

	case "/":
		cmd := m.openFilterForm()
		return m, cmd

	case "d", "delete":
		switch m.tab {
		case tabGrades:
			if len(m.selGrades) > 0 {
				gradeIDs, remarkIDs := m.selectedGradeIDs()
				removed := 0
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					removed = d.DeleteGradesBulk(gradeIDs, remarkIDs, now)
					if removed == 0 {
						return "", errNoOpMutation
					}
					return fmt.Sprintf(m.tr.Bulk.StatusDeleted, removed), nil
				})
				if removed == 0 {
					m.setStatus(m.tr.Bulk.StatusNoChange, false)
				}
				m.clearSelections()
				return m, nil
			}
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) {
				e := entries[m.gradeCursor]
				if e.IsRemark {
					id := e.Remark.ID
					m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						if !d.DeleteRemarkByID(id, now) {
							return "", errRecordNotFound
						}
						return m.tr.Grades.StatusRemarkDeleted, nil
					})
				} else {
					id := e.Grade.ID
					m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						if !d.DeleteGradeByID(id, now) {
							return "", errRecordNotFound
						}
						return m.tr.Grades.StatusDeleted, nil
					})
				}
			}
		case tabHomework:
			if len(m.selHW) > 0 {
				ids := m.selectedHWIDs()
				removed := 0
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					removed = d.DeleteHomeworksBulk(ids, now)
					if removed == 0 {
						return "", errNoOpMutation
					}
					return fmt.Sprintf(m.tr.Bulk.StatusDeleted, removed), nil
				})
				if removed == 0 {
					m.setStatus(m.tr.Bulk.StatusNoChange, false)
				}
				m.clearSelections()
				return m, nil
			}
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				id := hws[m.hwCursor].ID
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.DeleteHomeworkByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Homework.StatusDeleted, nil
				})
			}
		case tabExams:
			if len(m.selExams) > 0 {
				ids := m.selectedExamIDs()
				removed := 0
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					removed = d.DeleteExamsBulk(ids, now)
					if removed == 0 {
						return "", errNoOpMutation
					}
					return fmt.Sprintf(m.tr.Bulk.StatusDeleted, removed), nil
				})
				if removed == 0 {
					m.setStatus(m.tr.Bulk.StatusNoChange, false)
				}
				m.clearSelections()
				return m, nil
			}
			exams := m.visibleExams(now)
			if m.examCursor >= 0 && m.examCursor < len(exams) {
				id := exams[m.examCursor].ID
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.DeleteExamByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Status.ExamDeleted, nil
				})
			}
		case tabFocus:
			sessions := m.diary.RecentStudySessions(m.filters.searchQuery)
			if m.focus.sessionCursor >= 0 && m.focus.sessionCursor < len(sessions) {
				id := sessions[m.focus.sessionCursor].ID
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.DeleteStudySessionByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Focus.StatusDeleted, nil
				})
			}
		case tabSchedule:
			lessons := m.visibleLessons()
			if m.lessonCursor >= 0 && m.lessonCursor < len(lessons) {
				id := lessons[m.lessonCursor].ID
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.DeleteLessonByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Schedule.StatusDeleted, nil
				})
			}
		}

	case "e":
		cmd := m.openExportForm()
		return m, cmd

	case "i":
		cmd := m.openImportForm()
		return m, cmd
	}

	return m, nil
}

// View returns the declarative Bubble Tea v2 view with alt-screen, mouse mode, and live window title.
func (m Model) View() tea.View {
	var b strings.Builder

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

	if m.activeOverlay != nil {
		b.WriteString(m.activeOverlay.View(m))
	} else {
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
	}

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

	var help string
	if m.activeOverlay != nil {
		help = m.activeOverlay.Footer(m)
	} else {
		help = m.tr.Footers.Default
		switch m.tab {
		case tabGrades:
			help = m.tr.Footers.Grades
		case tabHomework:
			help = m.tr.Footers.HW
		case tabExams:
			help = m.tr.Footers.Exams
		case tabStats:
			help = m.tr.Footers.Stats
		case tabFocus:
			help = m.tr.Footers.Focus
		case tabSchedule:
			help = m.tr.Footers.Schedule
		case tabSettings:
			help = m.tr.Footers.Settings
		}
	}
	b.WriteString(m.theme.Help.Render(truncate(help, max(20, m.width-6))))

	v := tea.NewView(m.theme.ContainerPad.Render(b.String()))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion

	live := m.cachedLiveLessonStatus(m.now())
	switch {
	case m.focus.running:
		v.WindowTitle = fmt.Sprintf("[%s] ediary v%s — %s", m.focus.formatClock(), Version, m.diary.Owner)
	case m.diary.IsPrimaryYear() && live.State == domain.LiveLessonInClass:
		subjLabel := m.tr.FormatLessonShort(live.CurrentLessonNumber, live.CurrentLesson.Subject)
		badge := fmt.Sprintf(m.tr.Bells.TitleBadgeClassFmt, subjLabel, live.MinutesLeft)
		v.WindowTitle = fmt.Sprintf("[%s] ediary v%s — %s", badge, Version, m.diary.Owner)
	case m.diary.IsPrimaryYear() && live.State == domain.LiveLessonBreak:
		badge := fmt.Sprintf(m.tr.Bells.TitleBadgeBreakFmt, live.MinutesLeft)
		v.WindowTitle = fmt.Sprintf("[%s] ediary v%s — %s", badge, Version, m.diary.Owner)
	default:
		v.WindowTitle = fmt.Sprintf("ediary v%s — %s", Version, m.diary.Owner)
	}
	return v
}
