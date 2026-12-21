package tui

import (
	"errors"
	"fmt"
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

const Version = "5.0.0"

// Base layout coordinates (derived dynamically when header/tabs wrap on narrow screens).
const (
	layoutLeftPad = 2
	headerBarY    = 1
	compactWidth  = 80

	externalSyncInterval = 2 * time.Second
)

var (
	// errNoOpMutation signals commitUpdate to roll back without writing or recording Undo history.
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

type dashRowBound struct {
	itemIdx int
	x0      int
	x1      int
	y       int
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

// syncTickMsg polls config.diary_revision every 2 seconds to detect external writes (Telegram bot / CLI / Web).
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

func WithOpenURLFunc(fn func(target string) error) ModelOption {
	return func(m *Model) {
		if fn != nil {
			m.openURLFn = fn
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

// WithSessionYear sets the local viewed academic year for this TUI session without altering
// the shared OperationalYear persisted for Telegram bot and CLI.
func WithSessionYear(year string) ModelOption {
	return func(m *Model) {
		year = strings.TrimSpace(year)
		if year == "" {
			return
		}
		norm := m.diary.EnsureAcademicYear(year, m.now())
		m.viewYear = norm
		m.diary.SetViewYear(norm)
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
	redoStack    []*domain.Diary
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
	openURLFn    func(target string) error
	nowFn        func() time.Time

	lastDiaryRev        int64
	pendingExternalSync bool

	viewYear         string // local TUI browsed academic year (never hijacks OperationalYear)
	savedLanguage    string
	overrideLanguage bool

	tab           activeTab
	activeOverlay overlay
	pendingG      bool

	periodFilter    int // 0 = all periods, 1..PeriodCount = specific period
	scheduleWeek    int // 0 = all weeks, 1 = odd (numerator), 2 = even (denominator)
	scheduleGrid    bool
	sortMode        domain.GradeSortMode
	statsSort       domain.StatsSortMode
	filters         filterState
	hideDoneHW      bool
	hidePastExams   bool
	includeDrafts   bool
	statsMatrix     bool
	statsCompare    bool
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
		openURLFn:       notify.OpenURL,
		nowFn:           time.Now,
		viewYear:        d.ActiveYear(),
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
	if m.viewYear != "" && m.diary.HasAcademicYear(m.viewYear) {
		m.diary.SetViewYear(m.viewYear)
	} else {
		m.viewYear = m.diary.OperationalYear()
		m.diary.SetViewYear(m.viewYear)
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

func (m Model) hasPersistentUndo() bool {
	_, ok := m.store.(storage.UndoStore)
	return ok
}

func (m Model) undoCount() int {
	if us, ok := m.store.(storage.UndoStore); ok {
		if recs, err := us.ListUndoLog(50); err == nil {
			return len(recs)
		}
	}
	return m.history.UndoLen()
}

func (m Model) redoCount() int {
	if m.hasPersistentUndo() {
		return len(m.redoStack)
	}
	return m.history.RedoLen()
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
	case *formOverlay, *importPreviewOverlay, *csvMapperOverlay, *confirmOverlay:
		return true
	default:
		return false
	}
}

func (m *Model) openOverlay(ov overlay) {
	m.pendingG = false
	m.activeOverlay = ov
	if m.pendingExternalSync && !m.isSyncDeferred() {
		m.syncFromExternalStore(true)
	}
}

func (m *Model) closeOverlay() {
	m.pendingG = false
	m.activeOverlay = nil
	if m.pendingExternalSync {
		m.syncFromExternalStore(true)
	}
}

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

// syncFromExternalStore reloads the latest diary snapshot written by Telegram bot, CLI, or Web UI,
// preserving local TUI ViewYear, session -lang override, and running/paused Pomodoro timer.
func (m *Model) syncFromExternalStore(notifyStatus bool) bool {
	if m.store == nil {
		return false
	}
	reloaded, newRev, err := m.store.Reload()
	if err != nil {
		return false
	}

	sessionLang := m.diary.Settings.Language
	if m.focus.hasActiveTimer() {
		reloaded.ActiveTimer = m.buildTimerState()
	}

	if m.viewYear != "" && reloaded.HasAcademicYear(m.viewYear) {
		reloaded.SetViewYear(m.viewYear)
	} else {
		m.viewYear = reloaded.OperationalYear()
		reloaded.SetViewYear(m.viewYear)
	}
	if m.overrideLanguage && sessionLang != "" {
		m.savedLanguage = reloaded.Settings.Language
		reloaded.Settings.Language = i18n.NormalizeLang(sessionLang)
	}

	m.diary = reloaded
	m.lastDiaryRev = newRev
	m.pendingExternalSync = false
	if !m.hasPersistentUndo() {
		m.history.Clear()
	}
	m.redoStack = nil
	m.clearSelections()
	m.syncPreferences()
	m.validateActiveOverlayAfterSync()
	m.clampCursors()
	if notifyStatus {
		m.setStatus(m.tr.Status.SyncedExternal, false)
	}
	return true
}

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

func (m Model) fireEventHook(event, subject, detail string) tea.Cmd {
	hook := strings.TrimSpace(m.appCfg.OnEventHook)
	if hook == "" {
		return nil
	}
	return func() tea.Msg {
		_ = notify.RunEventHook(hook, event, subject, detail)
		return nil
	}
}

func (m *Model) setStatus(msg string, isErr bool) {
	m.statusMsg = msg
	m.isError = isErr
}

func (m *Model) syncPreferences() {
	m.theme = NewTheme(m.diary.Settings.Theme, m.terminalDark, m.themeReg)
	m.tr = i18n.Get(m.diary.Settings.Language)
	if m.viewYear != "" && m.diary.HasAcademicYear(m.viewYear) {
		m.diary.SetViewYear(m.viewYear)
	} else {
		m.viewYear = m.diary.OperationalYear()
		m.diary.SetViewYear(m.viewYear)
	}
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

// commitUpdate executes fn atomically inside Store.UpdateWithMeta (BEGIN IMMEDIATE for SQLite),
// preserving local TUI ViewYear, session -lang override, and Pomodoro state.
// For SQLiteStore, Undo history is persisted atomically in undo_log; for JSONStore, in-memory History is updated.
func (m *Model) commitUpdate(recordHistory bool, fn func(*domain.Diary) (string, error)) bool {
	return m.commitUpdateWithOrigin(recordHistory, domain.OriginTUI, fn)
}

func (m *Model) commitUpdateWithOrigin(recordHistory bool, origin string, fn func(*domain.Diary) (string, error)) bool {
	now := m.now()
	prevLocal := m.diary
	curViewYear := m.viewYear
	if curViewYear == "" && prevLocal != nil {
		curViewYear = prevLocal.ActiveYear()
	}
	sessionLang := ""
	if prevLocal != nil {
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
			m.history.PushLabeledWithOrigin(preSnap, origin, msg, now)
		}
		m.redoStack = nil
		m.viewYear = m.diary.ActiveYear()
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
		diskLang        string
		nextViewYear    string
	)

	undoOrigin := ""
	if recordHistory {
		undoOrigin = origin
	}

	updated, err := m.store.UpdateWithMeta(undoOrigin, "", func(d *domain.Diary) error {
		diskLang = d.Settings.Language
		if curViewYear != "" && d.HasAcademicYear(curViewYear) {
			d.SetViewYear(curViewYear)
		} else {
			d.SetViewYear(d.OperationalYear())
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
		nextViewYear = d.ActiveYear()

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

	// Update label on the most recent SQLite undo_log entry if available, or push to in-memory history for JSONStore.
	if recordHistory {
		if us, ok := m.store.(storage.UndoStore); ok {
			if recs, lErr := us.ListUndoLog(1); lErr == nil && len(recs) == 1 && recs[0].Label == "" && statusMsg != "" {
				// Re-stamp with human-readable label cleanly.
				_ = us.DeleteUndoEntry(recs[0].ID)
				_ = us.PushUndo(origin, statusMsg, recs[0].Snapshot, now)
			}
		} else {
			if externalChanged {
				m.history.Clear()
			}
			if preSnap != nil {
				m.history.PushLabeledWithOrigin(preSnap, origin, statusMsg, now)
			}
		}
		m.redoStack = nil
	}

	if nextViewYear != "" && updated.HasAcademicYear(nextViewYear) {
		m.viewYear = nextViewYear
		updated.SetViewYear(nextViewYear)
	} else {
		m.viewYear = updated.OperationalYear()
		updated.SetViewYear(m.viewYear)
	}
	if m.overrideLanguage && sessionLang != "" {
		m.savedLanguage = diskLang
		updated.Settings.Language = i18n.NormalizeLang(sessionLang)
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

// applyUndoOrRedo atomically reverts or re-applies changes via Store.Update / persistent SQLite undo_log (Bug #24 fix).
// If the latest persistent undo entry originated externally ([TG]/[CLI]/[WEB]), quick `u` warns the user to use [U].
func (m *Model) applyUndoOrRedo(isRedo bool) {
	now := m.now()

	if us, ok := m.store.(storage.UndoStore); ok {
		if isRedo {
			if len(m.redoStack) == 0 {
				m.setStatus(m.tr.Status.RedoEmpty, true)
				return
			}
			target := m.redoStack[len(m.redoStack)-1]
			if m.commitUpdateWithOrigin(true, domain.OriginTUI, func(d *domain.Diary) (string, error) {
				cp := target.Clone()
				if m.focus.hasActiveTimer() {
					cp.ActiveTimer = m.buildTimerState()
				}
				*d = *cp
				return m.tr.Status.RedoOK, nil
			}) {
				m.redoStack = m.redoStack[:len(m.redoStack)-1]
				m.clearSelections()
			}
			return
		}

		recs, err := us.ListUndoLog(1)
		if err != nil || len(recs) == 0 {
			m.setStatus(m.tr.Status.UndoEmpty, true)
			return
		}
		top := recs[0]
		if top.Origin != "" && top.Origin != domain.OriginTUI {
			m.setStatus(fmt.Sprintf(m.tr.History.ExternalUndoWarn, top.Origin), true)
			return
		}

		currentBefore := m.diary.Clone()
		if m.commitUpdate(false, func(d *domain.Diary) (string, error) {
			cp := top.Snapshot.Clone()
			if m.focus.hasActiveTimer() {
				cp.ActiveTimer = m.buildTimerState()
			}
			*d = *cp
			return m.tr.Status.UndoOK, nil
		}) {
			_ = us.DeleteUndoEntry(top.ID)
			m.redoStack = append(m.redoStack, currentBefore)
			m.clearSelections()
		}
		return
	}

	// Fallback for JSONStore or nil store (tests): atomic Store.Update using in-memory History.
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

	okMsg := m.tr.Status.UndoOK
	if isRedo {
		okMsg = m.tr.Status.RedoOK
	}
	m.commitUpdate(false, func(d *domain.Diary) (string, error) {
		cp := target.Clone()
		if m.focus.hasActiveTimer() {
			cp.ActiveTimer = m.buildTimerState()
		}
		*d = *cp
		return okMsg, nil
	})
	m.clearSelections()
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
	case m.diary.IsOperationalYear() && !live.OnHoliday && live.State == domain.LiveLessonInClass:
		subjLabel := m.tr.FormatLessonShort(live.CurrentLessonNumber, live.CurrentLesson.Subject)
		badge := fmt.Sprintf(m.tr.Bells.TitleBadgeClassFmt, subjLabel, live.MinutesLeft)
		v.WindowTitle = fmt.Sprintf("[%s] ediary v%s — %s", badge, Version, m.diary.Owner)
	case m.diary.IsOperationalYear() && !live.OnHoliday && live.State == domain.LiveLessonBreak:
		badge := fmt.Sprintf(m.tr.Bells.TitleBadgeBreakFmt, live.MinutesLeft)
		v.WindowTitle = fmt.Sprintf("[%s] ediary v%s — %s", badge, Version, m.diary.Owner)
	default:
		v.WindowTitle = fmt.Sprintf("ediary v%s — %s", Version, m.diary.Owner)
	}
	return v
}
