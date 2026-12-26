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

const Version = "6.2.1"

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
	hwTag           string
	onlyDraftGrades bool
	onlyRemarks     bool
	onlyOverdueHW   bool
	onlyPriorityHW  bool
	onlyExams7d     bool
	onlyRiskStats   bool
}

func (f filterState) hasQuick() bool {
	return f.hwTag != "" || f.onlyDraftGrades || f.onlyRemarks || f.onlyOverdueHW || f.onlyPriorityHW || f.onlyExams7d || f.onlyRiskStats
}

func (f filterState) hasAny() bool {
	return f.searchQuery != "" || f.hasQuick()
}

func (f *filterState) clearQuick() {
	f.hwTag = ""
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

type clockTickMsg time.Time

func scheduleClockTick() tea.Cmd {
	return tea.Tick(30*time.Second, func(t time.Time) tea.Msg {
		return clockTickMsg(t)
	})
}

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

func WithSessionYear(year string) ModelOption {
	return func(m *Model) {
		year = strings.TrimSpace(year)
		if year == "" {
			return
		}
		if m.diary.SetViewYear(year) {
			m.viewYear = m.diary.ActiveYear()
		}
	}
}

func WithSessionPeriod(period int) ModelOption {
	return func(m *Model) {
		maxP := m.diary.ActiveYearConfig().PeriodCount()
		if period >= 0 && period <= maxP {
			m.periodFilter = period
		}
	}
}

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
	pendingCmds         []tea.Cmd

	viewYear         string
	savedLanguage    string
	overrideLanguage bool

	tab           activeTab
	activeOverlay overlay
	pendingG      bool

	periodFilter      int
	scheduleWeek      int
	scheduleGrid      bool
	sortMode          domain.GradeSortMode
	statsSort         domain.StatsSortMode
	filters           filterState
	hideDoneHW        bool
	hidePastExams     bool
	includeDrafts     bool
	statsMatrix       bool
	statsCompare      bool
	statsCompareYears bool
	comparePairIdx    int
	chartOverall      bool
	chartCumulative   bool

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
		comparePairIdx:  -1,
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
	if maxP := m.diary.ActiveYearConfig().PeriodCount(); m.periodFilter > maxP || m.periodFilter < 0 {
		m.periodFilter = 0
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

	todayDay := int(m.now().Weekday()) - 1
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

func (m *Model) enqueueCmd(cmd tea.Cmd) {
	if cmd != nil {
		m.pendingCmds = append(m.pendingCmds, cmd)
	}
}

func (m *Model) drainPendingCmds(cmd tea.Cmd) tea.Cmd {
	if len(m.pendingCmds) == 0 {
		return cmd
	}
	cmds := make([]tea.Cmd, 0, len(m.pendingCmds)+1)
	if cmd != nil {
		cmds = append(cmds, cmd)
	}
	cmds = append(cmds, m.pendingCmds...)
	m.pendingCmds = nil
	return tea.Batch(cmds...)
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
		if cnt, err := us.UndoCount(); err == nil {
			return cnt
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
		if _, cmd := m.syncFromExternalStore(true); cmd != nil {
			m.enqueueCmd(cmd)
		}
	}
}

func (m *Model) closeOverlay() {
	m.pendingG = false
	m.activeOverlay = nil
	if m.pendingExternalSync {
		if _, cmd := m.syncFromExternalStore(true); cmd != nil {
			m.enqueueCmd(cmd)
		}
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

// syncFromExternalStore reloads the latest diary written by Telegram bot, CLI, or Web UI,
// preserving local TUI ViewYear and session -lang override while syncing shared Pomodoro ActiveTimer state.
func (m *Model) syncFromExternalStore(notifyStatus bool) (bool, tea.Cmd) {
	if m.store == nil {
		return false, nil
	}
	reloaded, newRev, err := m.store.Reload()
	if err != nil {
		return false, nil
	}

	sessionLang := m.diary.Settings.Language
	timerCmd := m.syncTimerFromExternal(reloaded)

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
	return true, timerCmd
}

func (m *Model) handleSyncTick() tea.Cmd {
	if m.store == nil {
		return nil
	}
	rev, err := m.store.DiaryRevision()
	if err != nil || rev == m.lastDiaryRev {
		return nil
	}
	if m.isSyncDeferred() {
		m.pendingExternalSync = true
		return nil
	}
	_, cmd := m.syncFromExternalStore(true)
	return cmd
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

func (m *Model) commitUpdate(recordHistory bool, fn func(*domain.Diary) (string, error)) bool {
	return m.commitUpdateInternal(recordHistory, domain.OriginTUI, false, fn)
}

func (m *Model) commitUpdateInternal(recordHistory bool, origin string, preserveRedo bool, fn func(*domain.Diary) (string, error)) bool {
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
			m.diary = preSnap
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
		if !preserveRedo {
			m.redoStack = nil
		}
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

	updated, err := m.store.UpdateLabeled(undoOrigin, func(d *domain.Diary) (string, error) {
		diskLang = d.Settings.Language
		if curViewYear != "" && d.HasAcademicYear(curViewYear) {
			d.SetViewYear(curViewYear)
		} else {
			d.SetViewYear(d.OperationalYear())
		}
		if m.overrideLanguage && sessionLang != "" {
			d.Settings.Language = i18n.NormalizeLang(sessionLang)
		}
		if m.focus.hasActiveTimer() && (d.ActiveTimer == nil || !d.ActiveTimer.UpdatedAt.After(m.focus.timerUpdatedAt)) {
			d.ActiveTimer = m.buildTimerState()
		}

		preSnap = d.Clone()
		if prevLocal != nil && !domain.DiffDiaries(prevLocal, preSnap).IsEmpty() {
			externalChanged = true
		}

		msg, fnErr := fn(d)
		if fnErr != nil {
			return "", fnErr
		}
		statusMsg = msg
		nextViewYear = d.ActiveYear()

		if m.overrideLanguage && diskLang != "" {
			d.Settings.Language = diskLang
		}
		return statusMsg, nil
	})
	if err != nil {
		if errors.Is(err, errRecordNotFound) {
			if externalChanged || m.pendingExternalSync {
				if _, cmd := m.syncFromExternalStore(false); cmd != nil {
					m.enqueueCmd(cmd)
				}
			}
			m.setStatus(m.tr.Errors.RecordNotFound, true)
			return false
		}
		if errors.Is(err, errNoOpMutation) {
			if externalChanged || m.pendingExternalSync {
				if _, cmd := m.syncFromExternalStore(false); cmd != nil {
					m.enqueueCmd(cmd)
				}
			}
			return false
		}
		m.setStatus(fmt.Sprintf(m.tr.Status.SaveErr, err), true)
		return false
	}

	if recordHistory {
		if !m.hasPersistentUndo() {
			if externalChanged {
				m.history.Clear()
			}
			if preSnap != nil {
				m.history.PushLabeledWithOrigin(preSnap, origin, statusMsg, now)
			}
		}
		if !preserveRedo {
			m.redoStack = nil
		}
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

func (m *Model) applyRestoredUndo(res storage.RestoreUndoResult, okMsg string) {
	sessionLang := ""
	if m.diary != nil {
		sessionLang = m.diary.Settings.Language
	}
	restored := res.Restored
	if m.viewYear != "" && restored.HasAcademicYear(m.viewYear) {
		restored.SetViewYear(m.viewYear)
	} else {
		m.viewYear = restored.OperationalYear()
		restored.SetViewYear(m.viewYear)
	}
	if m.overrideLanguage && sessionLang != "" {
		m.savedLanguage = restored.Settings.Language
		restored.Settings.Language = i18n.NormalizeLang(sessionLang)
	}

	m.diary = restored
	if m.store != nil {
		if rev, err := m.store.DiaryRevision(); err == nil {
			m.lastDiaryRev = rev
		}
	}
	m.pendingExternalSync = false
	if res.Previous != nil {
		m.redoStack = append(m.redoStack, res.Previous.Clone())
	}
	m.clearSelections()
	m.syncPreferences()
	m.clampCursors()
	if okMsg != "" {
		m.setStatus(okMsg, false)
	}
}

// applyUndoOrRedo atomically reverts or re-applies changes via SQLite UndoStore.RestoreUndo or in-memory History.
func (m *Model) applyUndoOrRedo(isRedo bool) {
	now := m.now()

	if us, ok := m.store.(storage.UndoStore); ok {
		if isRedo {
			if len(m.redoStack) == 0 {
				m.setStatus(m.tr.Status.RedoEmpty, true)
				return
			}
			target := m.redoStack[len(m.redoStack)-1]
			remainingRedo := slices.Clone(m.redoStack[:len(m.redoStack)-1])
			if m.commitUpdateInternal(true, domain.OriginTUI, true, func(d *domain.Diary) (string, error) {
				cp := target.Clone()
				cp.ActiveTimer = m.buildTimerState()
				*d = *cp
				return m.tr.Status.RedoOK, nil
			}) {
				m.redoStack = remainingRedo
				m.clearSelections()
			}
			return
		}

		res, err := us.RestoreUndo(storage.RestoreUndoOptions{
			ExpectedOrigin: domain.OriginTUI,
			PreserveTimer:  true,
			TimerOverride:  m.buildTimerState(),
		})
		if err != nil {
			switch {
			case errors.Is(err, storage.ErrUndoEmpty):
				m.setStatus(m.tr.Status.UndoEmpty, true)
			case errors.Is(err, storage.ErrExternalUndo):
				m.setStatus(fmt.Sprintf(m.tr.History.ExternalUndoWarn, res.Meta.Origin), true)
			default:
				m.setStatus(fmt.Sprintf(m.tr.Status.SaveErr, err), true)
			}
			return
		}
		m.applyRestoredUndo(res, m.tr.Status.UndoOK)
		return
	}

	savedHistory := m.history.Clone()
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
	if !m.commitUpdateInternal(false, domain.OriginTUI, true, func(d *domain.Diary) (string, error) {
		cp := target.Clone()
		cp.ActiveTimer = m.buildTimerState()
		*d = *cp
		return okMsg, nil
	}) {
		m.history = savedHistory
		return
	}
	m.clearSelections()
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if r, ok := m.activeOverlay.(resizableOverlay); ok {
			r.Resize(&m)
		}

	case tea.BackgroundColorMsg:
		m.terminalDark = msg.IsDark()
		m.syncPreferences()

	case clockTickMsg:
		m.clampCursors()
		cmd = scheduleClockTick()

	case syncTickMsg:
		cmd = tea.Batch(scheduleSyncTick(), m.handleSyncTick())

	case focusTickMsg:
		cmd = m.handleFocusTick(msg)

	case tea.MouseWheelMsg:
		if m.activeOverlay != nil {
			cmd = m.activeOverlay.HandleWheel(&m, msg)
		} else {
			switch msg.Button {
			case tea.MouseWheelUp:
				m.moveCursor(-1)
			case tea.MouseWheelDown:
				m.moveCursor(1)
			}
		}

	case tea.MouseClickMsg:
		if m.activeOverlay != nil {
			cmd = m.activeOverlay.HandleClick(&m, msg)
		} else {
			var nextModel tea.Model
			nextModel, cmd = m.updateMouseClick(msg)
			m = nextModel.(Model)
		}

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			m.persistFocusTimer(true)
			return m, tea.Quit
		}
		if m.activeOverlay != nil {
			cmd = m.activeOverlay.UpdateKey(&m, msg)
		} else {
			var nextModel tea.Model
			nextModel, cmd = m.updateNormal(msg)
			m = nextModel.(Model)
		}

	default:
		if m.activeOverlay != nil {
			cmd = m.activeOverlay.UpdateMsg(&m, msg)
		}
	}

	return m, m.drainPendingCmds(cmd)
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
