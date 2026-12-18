package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/storage"
)

const Version = "2.6.0"

// Layout coordinates used to map terminal mouse clicks accurately to UI regions.
const (
	layoutLeftPad  = 2
	headerBarY     = 1
	tabBarY        = 3
	scheduleDayY   = 5
	tableFirstRowY = 9
)

var calcWeightPresets = []float64{0.5, 1.0, 1.5, 2.0, 3.0}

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
	modeEditSubjectNote
	modeRenameSubject
	modeLogStudy
	modeEditSettings
	modeCalculator
	modeBackups
	modeFilter
	modeExport
	modeImport
	modeHelp
)

type headerAction int

const (
	headerNone headerAction = iota
	headerQuarter
	headerLang
	headerDrafts
	headerFilter
	headerFocus
)

type headerSegment struct {
	text   string
	action headerAction
}

// Model is the root Bubble Tea v2 application state.
type Model struct {
	diary        *domain.Diary
	history      *domain.History
	store        storage.Store
	theme        Theme
	tr           i18n.Catalog
	terminalDark bool

	tab  activeTab
	mode uiMode

	quarterFilter   int // 0 = all quarters, 1..4 = specific quarter
	sortMode        domain.GradeSortMode
	searchQuery     string
	hideDoneHW      bool
	hidePastExams   bool
	includeDrafts   bool // true = include draft/forecast grades in live stats
	statsMatrix     bool // true = Q1–Q4 & Annual matrix, false = targets + weekly chart
	chartOverall    bool
	chartCumulative bool

	gradeCursor  int
	hwCursor     int
	examCursor   int
	statCursor   int
	dayCursor    int
	lessonCursor int
	backupCursor int

	focus focusState

	editID        int
	noteSubject   string
	renameSubject string
	calcWeightIdx int
	calcScenarios bool
	calcRemaining int
	simGrades     []domain.SimulatedGrade
	backups       []storage.BackupInfo

	inputs     []textinput.Model
	focusIndex int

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
	return Model{
		diary:           d,
		history:         domain.NewHistory(50),
		store:           store,
		theme:           NewTheme(d.Settings.Theme, defaultDark),
		tr:              tr,
		terminalDark:    defaultDark,
		tab:             tabDashboard,
		mode:            modeNormal,
		hidePastExams:   true,
		chartCumulative: true,
		dayCursor:       todayDay,
		focus:           newFocusState(),
		calcWeightIdx:   1, // default weight 1.0
		calcRemaining:   4, // default remaining graded works in Scenarios mode
		statusMsg:       fmt.Sprintf(tr.StatusLoaded, Version, store.Path(), store.Kind()),
		width:           112,
		height:          40,
	}
}

// SetIncludeDrafts sets initial draft-forecast preview mode (e.g. from CLI -include-drafts).
func (m *Model) SetIncludeDrafts(include bool) {
	m.includeDrafts = include
	m.clampCursors()
}

// Init queries the terminal background color so "auto" theme adapts accurately.
func (m Model) Init() tea.Cmd {
	return tea.RequestBackgroundColor
}

func (m Model) calcWeight() float64 {
	return calcWeightPresets[m.calcWeightIdx%len(calcWeightPresets)]
}

func (m *Model) setStatus(msg string, isErr bool) {
	m.statusMsg = msg
	m.isError = isErr
}

func (m *Model) syncPreferences() {
	m.theme = NewTheme(m.diary.Settings.Theme, m.terminalDark)
	m.tr = i18n.Get(m.diary.Settings.Language)
	for i := range m.inputs {
		m.inputs[i].SetStyles(textinput.DefaultStyles(m.theme.IsDark))
	}
}

func (m Model) boxWidth(preferred int) int {
	avail := m.width - 6
	if avail < 44 {
		avail = 44
	}
	return min(preferred, avail)
}

func (m Model) gradesMaxRows() int { return max(5, m.height-16) }
func (m Model) hwMaxRows() int     { return max(5, m.height-16) }
func (m Model) examsMaxRows() int  { return max(5, m.height-16) }
func (m Model) focusMaxRows() int  { return max(4, min(6, m.height-28)) }

func (m Model) statsMaxRows() int {
	if m.statsMatrix {
		return max(5, m.height-18)
	}
	return max(4, min(6, m.height-34))
}

func (m Model) statsItemCount() int {
	if m.statsMatrix {
		return len(m.diary.AnnualMatrix(m.searchQuery, m.includeDrafts))
	}
	return len(m.diary.SubjectStats(m.quarterFilter, m.searchQuery, m.includeDrafts, time.Now()))
}

func (m *Model) clampCursors() {
	if n := len(m.diary.FilterGrades(m.quarterFilter, m.searchQuery, m.sortMode)); n == 0 {
		m.gradeCursor = 0
	} else if m.gradeCursor >= n {
		m.gradeCursor = n - 1
	}

	if n := len(m.diary.FilterHomeworks(m.searchQuery, m.hideDoneHW)); n == 0 {
		m.hwCursor = 0
	} else if m.hwCursor >= n {
		m.hwCursor = n - 1
	}

	if n := len(m.diary.FilterExams(m.searchQuery, m.hidePastExams, time.Now())); n == 0 {
		m.examCursor = 0
	} else if m.examCursor >= n {
		m.examCursor = n - 1
	}

	if n := m.statsItemCount(); n == 0 {
		m.statCursor = 0
	} else if m.statCursor >= n {
		m.statCursor = n - 1
	}

	if n := len(m.diary.RecentStudySessions(m.searchQuery)); n == 0 {
		m.focus.sessionCursor = 0
	} else if m.focus.sessionCursor >= n {
		m.focus.sessionCursor = n - 1
	}

	if n := len(m.focusSubjectOptions()); m.focus.subjectIdx >= n {
		m.focus.subjectIdx = 0
	}

	if n := len(m.diary.LessonsForDay(m.dayCursor)); n == 0 {
		m.lessonCursor = 0
	} else if m.lessonCursor >= n {
		m.lessonCursor = n - 1
	}

	if len(m.backups) == 0 {
		m.backupCursor = 0
	} else if m.backupCursor >= len(m.backups) {
		m.backupCursor = len(m.backups) - 1
	}
}

func (m *Model) selectGradeByID(id int) {
	for i, g := range m.diary.FilterGrades(m.quarterFilter, m.searchQuery, m.sortMode) {
		if g.ID == id {
			m.gradeCursor = i
			return
		}
	}
	m.clampCursors()
}

func (m *Model) selectHWByID(id int) {
	for i, h := range m.diary.FilterHomeworks(m.searchQuery, m.hideDoneHW) {
		if h.ID == id {
			m.hwCursor = i
			return
		}
	}
	m.clampCursors()
}

func (m *Model) selectExamByID(id int) {
	for i, ex := range m.diary.FilterExams(m.searchQuery, m.hidePastExams, time.Now()) {
		if ex.ID == id {
			m.examCursor = i
			return
		}
	}
	m.clampCursors()
}

func (m *Model) selectLessonByID(id int) {
	for i, l := range m.diary.LessonsForDay(m.dayCursor) {
		if l.ID == id {
			m.lessonCursor = i
			return
		}
	}
	m.clampCursors()
}

func (m *Model) commitMutation(mutate func(), okMsg string) {
	m.history.Push(m.diary)
	mutate()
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
	idx := 0
	for i, name := range ThemeOrder {
		if name == m.theme.Name {
			idx = i
			break
		}
	}
	next := ThemeOrder[(idx+1)%len(ThemeOrder)]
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

func (m Model) renderedHeaderSegments() []headerSegment {
	segs := []headerSegment{
		{text: m.theme.AppTitle.Render(m.tr.AppTitle), action: headerNone},
		{text: m.theme.Badge.Render(fmt.Sprintf(m.tr.AvgBadge, m.diary.OverallAverage(m.quarterFilter, m.includeDrafts))), action: headerNone},
		{text: m.theme.QuarterBadge.Render(m.tr.QuarterLabel(m.quarterFilter)), action: headerQuarter},
		{text: " ", action: headerNone},
		{text: m.theme.SimBadge.Render(strings.ToUpper(m.tr.LangCode)), action: headerLang},
	}
	if m.includeDrafts {
		segs = append(segs,
			headerSegment{text: " ", action: headerNone},
			headerSegment{text: m.theme.SimBadge.Render(fmt.Sprintf(m.tr.DraftsBadgeFmt, m.diary.DraftGradeCount(m.quarterFilter))), action: headerDrafts},
		)
	}
	if m.focus.running {
		segs = append(segs,
			headerSegment{text: " ", action: headerNone},
			headerSegment{text: m.theme.FilterBadge.Render("⏱ " + m.focus.formatClock()), action: headerFocus},
		)
	}
	if m.searchQuery != "" {
		segs = append(segs,
			headerSegment{text: " ", action: headerNone},
			headerSegment{text: m.theme.FilterBadge.Render(fmt.Sprintf(m.tr.FilterBadge, m.searchQuery)), action: headerFilter},
		)
	}
	return segs
}

func (m Model) renderedTabBar() []string {
	out := make([]string, len(m.tr.Tabs))
	for i, t := range m.tr.Tabs {
		if activeTab(i) == m.tab {
			out[i] = m.theme.TabActive.Render(t)
		} else {
			out[i] = m.theme.TabInactive.Render(t)
		}
	}
	return out
}

// renderedScheduleDays renders weekday chips used by both View() and mouse hit-testing.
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

func (m Model) currentSelectedSubject() string {
	switch m.tab {
	case tabStats:
		if m.statsMatrix {
			rows := m.diary.AnnualMatrix(m.searchQuery, m.includeDrafts)
			if m.statCursor >= 0 && m.statCursor < len(rows) {
				return rows[m.statCursor].Subject
			}
			return ""
		}
		stats := m.diary.SubjectStats(m.quarterFilter, m.searchQuery, m.includeDrafts, time.Now())
		if m.statCursor >= 0 && m.statCursor < len(stats) {
			return stats[m.statCursor].Subject
		}
	case tabGrades:
		grades := m.diary.FilterGrades(m.quarterFilter, m.searchQuery, m.sortMode)
		if m.gradeCursor >= 0 && m.gradeCursor < len(grades) {
			return grades[m.gradeCursor].Subject
		}
	case tabHomework:
		hws := m.diary.FilterHomeworks(m.searchQuery, m.hideDoneHW)
		if m.hwCursor >= 0 && m.hwCursor < len(hws) {
			return hws[m.hwCursor].Subject
		}
	case tabExams:
		exams := m.diary.FilterExams(m.searchQuery, m.hidePastExams, time.Now())
		if m.examCursor >= 0 && m.examCursor < len(exams) {
			return exams[m.examCursor].Subject
		}
	case tabFocus:
		if m.focus.subjectIdx > 0 {
			return m.currentFocusSubject()
		}
	case tabSchedule:
		lessons := m.diary.LessonsForDay(m.dayCursor)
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
		case modeNormal:
			return m.updateNormal(msg)
		default:
			return m.updateModal(msg)
		}
	}

	if m.mode != modeNormal && m.mode != modeCalculator && m.mode != modeBackups && m.mode != modeHelp && len(m.inputs) > 0 {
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

	case modeCalculator:
		stats := m.diary.SubjectStats(m.quarterFilter, m.searchQuery, m.includeDrafts, time.Now())
		switch msg.Button {
		case tea.MouseWheelUp:
			if len(stats) > 0 {
				m.statCursor = (m.statCursor + len(stats) - 1) % len(stats)
				m.simGrades = nil
			}
		case tea.MouseWheelDown:
			if len(stats) > 0 {
				m.statCursor = (m.statCursor + 1) % len(stats)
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
	if m.mode == modeHelp {
		if msg.Button == tea.MouseLeft {
			m.mode = modeNormal
		}
		return m, nil
	}

	if m.mode != modeNormal {
		return m, nil
	}

	// Click on header badges (Quarter, EN/RU, Drafts preview, live Focus timer, active search filter).
	if msg.Button == tea.MouseLeft && msg.Y == headerBarY {
		x := layoutLeftPad
		for _, seg := range m.renderedHeaderSegments() {
			w := lipgloss.Width(seg.text)
			if msg.X >= x && msg.X < x+w {
				switch seg.action {
				case headerQuarter:
					m.quarterFilter = (m.quarterFilter + 1) % 5
					m.clampCursors()
					m.setStatus(fmt.Sprintf(m.tr.StatusPeriodSet, m.tr.QuarterLabel(m.quarterFilter)), false)
					return m, nil
				case headerLang:
					m.toggleLanguage()
					return m, nil
				case headerDrafts:
					m.toggleDraftPreview()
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

	// Click on the top tab bar.
	if msg.Button == tea.MouseLeft && msg.Y == tabBarY {
		x := layoutLeftPad
		for i, rendered := range m.renderedTabBar() {
			w := lipgloss.Width(rendered)
			if msg.X >= x && msg.X < x+w {
				m.tab = activeTab(i)
				return m, nil
			}
			x += w
		}
	}

	// Click on weekday chips in the Schedule tab using exact rendered widths.
	if m.tab == tabSchedule && msg.Button == tea.MouseLeft && msg.Y == scheduleDayY {
		x := layoutLeftPad + lipgloss.Width(m.tr.DayPrefix)
		for i, chip := range m.renderedScheduleDays() {
			w := lipgloss.Width(chip)
			if msg.X >= x && msg.X < x+w {
				m.dayCursor = i
				m.lessonCursor = 0
				return m, nil
			}
			x += w
		}
	}

	// Click on table rows.
	if msg.Y >= tableFirstRowY && (msg.Button == tea.MouseLeft || msg.Button == tea.MouseRight) {
		relRow := msg.Y - tableFirstRowY
		switch m.tab {
		case tabGrades:
			grades := m.diary.FilterGrades(m.quarterFilter, m.searchQuery, m.sortMode)
			start, end := visibleWindow(len(grades), m.gradeCursor, m.gradesMaxRows())
			if idx := start + relRow; idx >= start && idx < end {
				m.gradeCursor = idx
				if msg.Button == tea.MouseRight {
					id := grades[idx].ID
					m.commitMutation(func() { m.diary.ToggleGradeDraftByID(id) }, m.tr.StatusDraftToggled)
					m.selectGradeByID(id)
				}
			}

		case tabHomework:
			hws := m.diary.FilterHomeworks(m.searchQuery, m.hideDoneHW)
			start, end := visibleWindow(len(hws), m.hwCursor, m.hwMaxRows())
			if idx := start + relRow; idx >= start && idx < end {
				m.hwCursor = idx
				id := hws[idx].ID
				if msg.Button == tea.MouseRight {
					m.commitMutation(func() { m.diary.ToggleHomeworkPriorityByID(id) }, m.tr.StatusHWPrioToggled)
					m.selectHWByID(id)
				} else if msg.X >= layoutLeftPad+2 && msg.X <= layoutLeftPad+10 {
					m.commitMutation(func() { m.diary.ToggleHomeworkByID(id) }, m.tr.StatusHWToggled)
					if !m.hideDoneHW {
						m.selectHWByID(id)
					}
				}
			}

		case tabExams:
			exams := m.diary.FilterExams(m.searchQuery, m.hidePastExams, time.Now())
			start, end := visibleWindow(len(exams), m.examCursor, m.examsMaxRows())
			if idx := start + relRow; idx >= start && idx < end {
				m.examCursor = idx
				if msg.Button == tea.MouseRight || (msg.X >= layoutLeftPad+2 && msg.X <= layoutLeftPad+8) {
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
			lessons := m.diary.LessonsForDay(m.dayCursor)
			if relRow >= 0 && relRow < len(lessons) {
				m.lessonCursor = relRow
			}
		}
	}

	return m, nil
}

func (m *Model) moveCursor(delta int) {
	switch m.tab {
	case tabGrades:
		n := len(m.diary.FilterGrades(m.quarterFilter, m.searchQuery, m.sortMode))
		if n > 0 {
			m.gradeCursor = max(0, min(n-1, m.gradeCursor+delta))
		}
	case tabHomework:
		n := len(m.diary.FilterHomeworks(m.searchQuery, m.hideDoneHW))
		if n > 0 {
			m.hwCursor = max(0, min(n-1, m.hwCursor+delta))
		}
	case tabExams:
		n := len(m.diary.FilterExams(m.searchQuery, m.hidePastExams, time.Now()))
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
		n := len(m.diary.LessonsForDay(m.dayCursor))
		if n > 0 {
			m.lessonCursor = max(0, min(n-1, m.lessonCursor+delta))
		}
	}
}

func (m Model) updateNormal(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit

	case "?":
		m.mode = modeHelp
		return m, nil

	case "esc":
		if m.searchQuery != "" {
			m.searchQuery = ""
			m.clampCursors()
			m.setStatus(m.tr.StatusFilterCleared, false)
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
			opts := m.focusSubjectOptions()
			m.focus.subjectIdx = (m.focus.subjectIdx + len(opts) - 1) % len(opts)
		default:
			m.tab = (m.tab + tabCount - 1) % tabCount
		}

	case "right", "l":
		switch m.tab {
		case tabSchedule:
			m.dayCursor = (m.dayCursor + 1) % domain.WeekdayCount
			m.lessonCursor = 0
		case tabFocus:
			opts := m.focusSubjectOptions()
			m.focus.subjectIdx = (m.focus.subjectIdx + 1) % len(opts)
		default:
			m.tab = (m.tab + 1) % tabCount
		}

	case "0":
		if m.tab == tabSchedule {
			todayDay := int(time.Now().Weekday()) - 1
			if todayDay < 0 || todayDay >= domain.WeekdayCount {
				todayDay = 0
			}
			m.dayCursor = todayDay
			m.lessonCursor = 0
			m.setStatus(fmt.Sprintf(m.tr.StatusTodayJump, m.tr.Weekdays[todayDay]), false)
		}

	case "[":
		m.quarterFilter = (m.quarterFilter + 4) % 5
		m.clampCursors()
		m.setStatus(fmt.Sprintf(m.tr.StatusPeriodSet, m.tr.QuarterLabel(m.quarterFilter)), false)

	case "]":
		m.quarterFilter = (m.quarterFilter + 1) % 5
		m.clampCursors()
		m.setStatus(fmt.Sprintf(m.tr.StatusPeriodSet, m.tr.QuarterLabel(m.quarterFilter)), false)

	case "P":
		m.toggleDraftPreview()

	case "D":
		if m.tab == tabGrades {
			grades := m.diary.FilterGrades(m.quarterFilter, m.searchQuery, m.sortMode)
			if len(grades) > 0 {
				id := grades[m.gradeCursor].ID
				m.commitMutation(func() { m.diary.ToggleGradeDraftByID(id) }, m.tr.StatusDraftToggled)
				m.selectGradeByID(id)
			}
		}

	case "s":
		switch m.tab {
		case tabGrades:
			m.sortMode = (m.sortMode + 1) % 4
			m.setStatus(fmt.Sprintf(m.tr.StatusSortSet, m.tr.SortLabels[m.sortMode]), false)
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
		}

	case "X":
		if m.tab == tabHomework {
			m.history.Push(m.diary)
			removed := m.diary.ClearDoneHomeworks()
			if removed == 0 {
				_, _ = m.history.Undo(nil)
				m.setStatus(m.tr.StatusHWNoneClear, true)
			} else {
				m.clampCursors()
				m.saveAndNotify(fmt.Sprintf(m.tr.StatusHWCleared, removed))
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
			grades := m.diary.FilterGrades(m.quarterFilter, m.searchQuery, m.sortMode)
			if len(grades) > 0 {
				g := grades[m.gradeCursor]
				return m.openGradeModal(&g)
			}
		case tabHomework:
			hws := m.diary.FilterHomeworks(m.searchQuery, m.hideDoneHW)
			if len(hws) > 0 {
				h := hws[m.hwCursor]
				return m.openHWModal(&h)
			}
		case tabExams:
			exams := m.diary.FilterExams(m.searchQuery, m.hidePastExams, time.Now())
			if len(exams) > 0 {
				ex := exams[m.examCursor]
				return m.openExamModal(&ex)
			}
		case tabSchedule:
			lessons := m.diary.LessonsForDay(m.dayCursor)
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
			hws := m.diary.FilterHomeworks(m.searchQuery, m.hideDoneHW)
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
		case tabHomework:
			hws := m.diary.FilterHomeworks(m.searchQuery, m.hideDoneHW)
			if len(hws) > 0 {
				id := hws[m.hwCursor].ID
				m.commitMutation(func() { m.diary.ToggleHomeworkByID(id) }, m.tr.StatusHWToggled)
				if !m.hideDoneHW {
					m.selectHWByID(id)
				}
			}
		case tabExams:
			exams := m.diary.FilterExams(m.searchQuery, m.hidePastExams, time.Now())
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
		case tabHomework:
			hws := m.diary.FilterHomeworks(m.searchQuery, m.hideDoneHW)
			if len(hws) > 0 {
				id := hws[m.hwCursor].ID
				m.commitMutation(func() { m.diary.ToggleHomeworkByID(id) }, m.tr.StatusHWToggled)
				if !m.hideDoneHW {
					m.selectHWByID(id)
				}
			}
		case tabExams:
			exams := m.diary.FilterExams(m.searchQuery, m.hidePastExams, time.Now())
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
			grades := m.diary.FilterGrades(m.quarterFilter, m.searchQuery, m.sortMode)
			if len(grades) > 0 {
				id := grades[m.gradeCursor].ID
				m.commitMutation(func() { m.diary.DeleteGradeByID(id) }, m.tr.StatusGradeDeleted)
			}
		case tabHomework:
			hws := m.diary.FilterHomeworks(m.searchQuery, m.hideDoneHW)
			if len(hws) > 0 {
				id := hws[m.hwCursor].ID
				m.commitMutation(func() { m.diary.DeleteHomeworkByID(id) }, m.tr.StatusHWDeleted)
			}
		case tabExams:
			exams := m.diary.FilterExams(m.searchQuery, m.hidePastExams, time.Now())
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
			lessons := m.diary.LessonsForDay(m.dayCursor)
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
		m.history.Push(m.diary)
		m.diary = restored
		m.syncPreferences()
		m.clampCursors()
		m.saveAndNotify(fmt.Sprintf(m.tr.StatusRestored, target.Name))
		m.mode = modeNormal
	}
	return m, nil
}

func (m Model) openCalculator() (tea.Model, tea.Cmd) {
	stats := m.diary.SubjectStats(m.quarterFilter, m.searchQuery, m.includeDrafts, time.Now())
	if len(stats) == 0 {
		m.setStatus(m.tr.StatusNoCalcData, true)
		return m, nil
	}
	// Align calculator subject with the currently highlighted subject in Grades or Matrix view.
	if subj := m.currentSelectedSubject(); subj != "" {
		for i, s := range stats {
			if s.Subject == subj {
				m.statCursor = i
				break
			}
		}
	}
	if m.statCursor >= len(stats) {
		m.statCursor = 0
	}
	m.simGrades = nil
	m.mode = modeCalculator
	return m, nil
}

func (m Model) updateCalculator(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	stats := m.diary.SubjectStats(m.quarterFilter, m.searchQuery, m.includeDrafts, time.Now())
	switch msg.String() {
	case "esc", "q", "c":
		m.simGrades = nil
		m.mode = modeNormal

	case "tab":
		m.calcScenarios = !m.calcScenarios

	case "left", "h", "up", "k":
		if len(stats) > 0 {
			m.statCursor = (m.statCursor + len(stats) - 1) % len(stats)
			m.simGrades = nil
		}

	case "right", "l", "down", "j":
		if len(stats) > 0 {
			m.statCursor = (m.statCursor + 1) % len(stats)
			m.simGrades = nil
		}

	case "w":
		m.calcWeightIdx = (m.calcWeightIdx + 1) % len(calcWeightPresets)

	case "+", "=":
		if m.calcScenarios && m.calcRemaining < 20 {
			m.calcRemaining++
		}

	case "-", "_":
		if m.calcScenarios && m.calcRemaining > 1 {
			m.calcRemaining--
		}

	case "2":
		if !m.calcScenarios {
			m.simGrades = append(m.simGrades, domain.SimulatedGrade{Value: 2, Weight: m.calcWeight()})
		}
	case "3":
		if !m.calcScenarios {
			m.simGrades = append(m.simGrades, domain.SimulatedGrade{Value: 3, Weight: m.calcWeight()})
		}
	case "4":
		if !m.calcScenarios {
			m.simGrades = append(m.simGrades, domain.SimulatedGrade{Value: 4, Weight: m.calcWeight()})
		}
	case "5":
		if !m.calcScenarios {
			m.simGrades = append(m.simGrades, domain.SimulatedGrade{Value: 5, Weight: m.calcWeight()})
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
		if m.statCursor >= 0 && m.statCursor < len(stats) {
			subj := stats[m.statCursor].Subject
			q := m.quarterFilter
			if q == 0 {
				q = domain.DefaultQuarter(time.Now())
			}
			count := len(m.simGrades)
			simCopy := append([]domain.SimulatedGrade(nil), m.simGrades...)
			m.commitMutation(func() {
				now := time.Now()
				for _, sg := range simCopy {
					m.diary.AddGrade(subj, sg.Value, sg.Weight, q, "", now, false)
				}
			}, fmt.Sprintf(m.tr.StatusSimApplied, count, subj))
			m.simGrades = nil
		}
	}
	return m, nil
}

// View returns the declarative Bubble Tea v2 view with alt-screen, mouse mode, and live window title.
func (m Model) View() tea.View {
	var b strings.Builder

	// Row 1: Header badges.
	segs := m.renderedHeaderSegments()
	headerTexts := make([]string, len(segs))
	for i, s := range segs {
		headerTexts[i] = s.text
	}
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Center, headerTexts...))
	b.WriteString("\n\n")

	// Row 3: Tab bar.
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, m.renderedTabBar()...))
	b.WriteString("\n\n")

	// Row 5+: Active screen or modal overlay.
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
	case modeHelp:
		b.WriteString(m.renderHelp())
	default:
		b.WriteString(m.renderModal())
	}

	// Status bar.
	b.WriteByte('\n')
	if m.statusMsg != "" {
		if m.isError {
			b.WriteString(m.theme.StatusErr.Render("✖", m.statusMsg))
		} else {
			b.WriteString(m.theme.StatusOK.Render("✔", m.statusMsg))
		}
		b.WriteByte('\n')
	}

	// Contextual footer hint.
	switch m.mode {
	case modeNormal:
		help := m.tr.FooterDefault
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
		b.WriteString(m.theme.Help.Render(help))
	case modeCalculator:
		if m.calcScenarios {
			b.WriteString(m.theme.Help.Render(m.tr.FooterCalcScenarios))
		} else {
			b.WriteString(m.theme.Help.Render(m.tr.FooterCalc))
		}
	case modeBackups:
		b.WriteString(m.theme.Help.Render(m.tr.FooterBackups))
	case modeHelp:
		b.WriteString(m.theme.Help.Render(m.tr.FooterHelp))
	default:
		b.WriteString(m.theme.Help.Render(m.tr.FooterModal))
	}

	v := tea.NewView(m.theme.ContainerPad.Render(b.String()))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	if m.focus.running {
		v.WindowTitle = fmt.Sprintf("[%s] ediary v%s — %s", m.focus.formatClock(), Version, m.diary.Owner)
	} else {
		v.WindowTitle = fmt.Sprintf("ediary v%s — %s", Version, m.diary.Owner)
	}
	return v
}
