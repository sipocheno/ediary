package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/i18n"
)

type focusTarget struct {
	kind    string
	id      int
	subject string
	title   string
}

type focusTickMsg struct {
	id int
	at time.Time
}

func scheduleFocusTick(id int) tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return focusTickMsg{id: id, at: t}
	})
}

type focusState struct {
	presets          []config.PomodoroPreset
	presetIdx        int
	onBreak          bool
	running          bool
	remaining        time.Duration
	total            time.Duration
	deadline         time.Time
	timerUpdatedAt   time.Time
	tickID           int
	subject          string
	sessionCursor    int
	heatmapBySubject bool
	targetKind       string
	targetID         int
	targetTitle      string
	selectedDate     string
}

func newFocusState(presets []config.PomodoroPreset) focusState {
	if len(presets) == 0 {
		presets = config.Default().PomodoroPresets
	} else {
		presets = slices.Clone(presets)
	}
	d := time.Duration(presets[0].Work) * time.Minute
	return focusState{
		presets:   presets,
		presetIdx: 0,
		remaining: d,
		total:     d,
	}
}

func (f focusState) currentPreset() config.PomodoroPreset {
	if len(f.presets) == 0 {
		return config.PomodoroPreset{Work: 25, Break: 5}
	}
	return f.presets[f.presetIdx%len(f.presets)]
}

func (f focusState) formatClock() string {
	secs := max(0, int(f.remaining.Round(time.Second).Seconds()))
	return fmt.Sprintf("%02d:%02d", secs/60, secs%60)
}

func (f focusState) hasActiveTimer() bool {
	return f.running || f.remaining < f.total || f.onBreak
}

func (f *focusState) resetPhase() {
	f.running = false
	f.deadline = time.Time{}
	f.tickID++
	p := f.currentPreset()
	if f.onBreak {
		f.total = time.Duration(p.Break) * time.Minute
	} else {
		f.total = time.Duration(p.Work) * time.Minute
	}
	f.remaining = f.total
}

func (f *focusState) clearTarget() {
	f.targetKind = ""
	f.targetID = 0
	f.targetTitle = ""
}

func renderGoalBar(done, goal, width int) (bar string, pct int) {
	if goal <= 0 {
		return "", 0
	}
	pct = min(999, (done*100)/goal)
	filled := max(0, min(width, (done*width)/goal))
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled), pct
}

func (m Model) buildTimerState() *domain.TimerState {
	upd := m.focus.timerUpdatedAt
	if upd.IsZero() {
		upd = m.now()
	}
	switch {
	case m.focus.running && !m.focus.deadline.IsZero():
		rem := max(0, int(m.focus.deadline.Sub(m.now()).Round(time.Second).Seconds()))
		return &domain.TimerState{
			Running:      true,
			OnBreak:      m.focus.onBreak,
			PresetIdx:    m.focus.presetIdx,
			RemainingSec: rem,
			Deadline:     m.focus.deadline,
			Subject:      m.focus.subject,
			TargetKind:   m.focus.targetKind,
			TargetID:     m.focus.targetID,
			TargetTitle:  m.focus.targetTitle,
			UpdatedAt:    upd,
		}
	case m.focus.remaining < m.focus.total || m.focus.onBreak:
		rem := max(0, int(m.focus.remaining.Round(time.Second).Seconds()))
		if rem > 0 {
			return &domain.TimerState{
				Running:      false,
				OnBreak:      m.focus.onBreak,
				PresetIdx:    m.focus.presetIdx,
				RemainingSec: rem,
				Subject:      m.focus.subject,
				TargetKind:   m.focus.targetKind,
				TargetID:     m.focus.targetID,
				TargetTitle:  m.focus.targetTitle,
				UpdatedAt:    upd,
			}
		}
		return nil
	default:
		return nil
	}
}

// syncTimerFromExternal reconciles m.focus with ActiveTimer written by Telegram bot or Web UI.
func (m *Model) syncTimerFromExternal(reloaded *domain.Diary) tea.Cmd {
	if reloaded == nil {
		return nil
	}
	now := m.now()
	ext := reloaded.ActiveTimer
	if ext != nil {
		extTS := ext.UpdatedAt
		if extTS.IsZero() {
			extTS = reloaded.UpdatedAt
		}
		if !m.focus.hasActiveTimer() || extTS.After(m.focus.timerUpdatedAt) {
			if len(m.focus.presets) > 0 {
				m.focus.presetIdx = max(0, ext.PresetIdx) % len(m.focus.presets)
			}
			m.focus.onBreak = ext.OnBreak
			m.focus.subject = ext.Subject
			m.focus.targetKind = ext.TargetKind
			m.focus.targetID = ext.TargetID
			m.focus.targetTitle = ext.TargetTitle
			m.focus.timerUpdatedAt = extTS

			p := m.focus.currentPreset()
			phaseDur := time.Duration(p.Work) * time.Minute
			if m.focus.onBreak {
				phaseDur = time.Duration(p.Break) * time.Minute
			}
			m.focus.total = phaseDur

			if ext.Running && !ext.Deadline.IsZero() {
				rem := ext.Deadline.Sub(now)
				if rem > 0 {
					m.focus.running = true
					m.focus.deadline = ext.Deadline
					m.focus.remaining = min(phaseDur, rem)
					m.focus.tickID++
					return scheduleFocusTick(m.focus.tickID)
				}
			}
			m.focus.running = false
			m.focus.deadline = time.Time{}
			m.focus.tickID++
			if ext.RemainingSec > 0 {
				m.focus.remaining = min(phaseDur, time.Duration(ext.RemainingSec)*time.Second)
			} else {
				m.focus.remaining = phaseDur
			}
			return nil
		}
		reloaded.ActiveTimer = m.buildTimerState()
		return nil
	}

	if m.focus.hasActiveTimer() {
		if reloaded.UpdatedAt.After(m.focus.timerUpdatedAt) {
			m.focus.onBreak = false
			m.focus.resetPhase()
			m.focus.timerUpdatedAt = reloaded.UpdatedAt
			return nil
		}
		reloaded.ActiveTimer = m.buildTimerState()
	}
	return nil
}

func (m *Model) persistFocusTimer(silent bool) bool {
	if m.diary == nil {
		return true
	}
	m.focus.timerUpdatedAt = m.now()
	ts := m.buildTimerState()
	if ts == nil && m.diary.ActiveTimer == nil {
		return true
	}
	prevTimer := m.diary.ActiveTimer
	m.diary.ActiveTimer = ts
	if m.store == nil {
		return true
	}

	prevLocal := m.diary
	curViewYear := m.viewYear
	sessionLang := prevLocal.Settings.Language

	var (
		externalChanged bool
		diskLang        string
	)
	updated, err := m.store.Update(func(d *domain.Diary) error {
		diskLang = d.Settings.Language
		if curViewYear != "" && d.HasAcademicYear(curViewYear) {
			d.SetViewYear(curViewYear)
		}
		if m.overrideLanguage && sessionLang != "" {
			d.Settings.Language = i18n.NormalizeLang(sessionLang)
		}
		if !domain.DiffDiaries(prevLocal, d).IsEmpty() {
			externalChanged = true
		}
		d.ActiveTimer = ts
		if m.overrideLanguage && diskLang != "" {
			d.Settings.Language = diskLang
		}
		return nil
	})
	if err != nil {
		m.diary.ActiveTimer = prevTimer
		if !silent {
			m.setStatus(fmt.Sprintf(m.tr.Status.SaveErr, err), true)
		}
		return false
	}

	if curViewYear != "" && updated.HasAcademicYear(curViewYear) {
		updated.SetViewYear(curViewYear)
	}
	if m.overrideLanguage && sessionLang != "" {
		m.savedLanguage = diskLang
		updated.Settings.Language = i18n.NormalizeLang(sessionLang)
	}
	if rev, revErr := m.store.DiaryRevision(); revErr == nil {
		m.lastDiaryRev = rev
	}
	if externalChanged {
		if m.isSyncDeferred() {
			m.pendingExternalSync = true
		} else {
			m.diary = updated
			if !m.hasPersistentUndo() {
				m.history.Clear()
				m.redoStack = nil
			}
			m.clearSelections()
			m.syncPreferences()
			m.validateActiveOverlayAfterSync()
			m.clampCursors()
		}
	} else {
		m.diary = updated
	}
	return true
}

func (m *Model) restorePersistedTimer() {
	if m.diary == nil || m.diary.ActiveTimer == nil {
		return
	}
	ts := *m.diary.ActiveTimer
	if len(m.focus.presets) > 0 {
		m.focus.presetIdx = max(0, ts.PresetIdx) % len(m.focus.presets)
	}
	m.focus.onBreak = ts.OnBreak
	m.focus.subject = ts.Subject
	m.focus.targetKind = ts.TargetKind
	m.focus.targetID = ts.TargetID
	m.focus.targetTitle = ts.TargetTitle
	m.focus.timerUpdatedAt = ts.UpdatedAt
	if m.focus.timerUpdatedAt.IsZero() {
		m.focus.timerUpdatedAt = m.diary.UpdatedAt
	}

	p := m.focus.currentPreset()
	phaseDur := time.Duration(p.Work) * time.Minute
	if m.focus.onBreak {
		phaseDur = time.Duration(p.Break) * time.Minute
	}
	m.focus.total = phaseDur

	now := m.now()
	if ts.Running && !ts.Deadline.IsZero() {
		rem := ts.Deadline.Sub(now)
		if rem > 0 {
			m.syncFocusTarget()
			m.focus.running = true
			m.focus.deadline = ts.Deadline
			m.focus.remaining = min(phaseDur, rem)
			m.focus.tickID++
			if !m.isError {
				m.setStatus(fmt.Sprintf(m.tr.Focus.StatusRestored, m.focus.formatClock()), false)
			}
			return
		}
		loggedKind, loggedID, loggedTitle := ts.TargetKind, ts.TargetID, ts.TargetTitle
		loggedSubj := ts.Subject
		m.diary.ActiveTimer = nil
		if !ts.OnBreak {
			m.focus.onBreak = true
			m.focus.resetPhase()
			m.focus.timerUpdatedAt = now
			m.syncFocusTarget()
			nextTimer := m.buildTimerState()
			if m.store != nil {
				sessionLang := m.diary.Settings.Language
				if updated, err := m.store.UpdateWithMeta(domain.OriginTUI, "Offline Pomodoro", func(d *domain.Diary) error {
					d.ActiveTimer = nextTimer
					d.AddStudySession(domain.StudySessionInput{
						Subject:     loggedSubj,
						Minutes:     p.Work,
						Notes:       "Pomodoro",
						TargetKind:  loggedKind,
						TargetID:    loggedID,
						TargetTitle: loggedTitle,
						CompletedAt: ts.Deadline,
					}, now)
					return nil
				}); err == nil {
					if m.overrideLanguage && sessionLang != "" {
						m.savedLanguage = updated.Settings.Language
						updated.Settings.Language = i18n.NormalizeLang(sessionLang)
					}
					if m.viewYear != "" && updated.HasAcademicYear(m.viewYear) {
						updated.SetViewYear(m.viewYear)
					}
					m.diary = updated
				} else {
					m.diary.AddStudySession(domain.StudySessionInput{
						Subject:     loggedSubj,
						Minutes:     p.Work,
						Notes:       "Pomodoro",
						TargetKind:  loggedKind,
						TargetID:    loggedID,
						TargetTitle: loggedTitle,
						CompletedAt: ts.Deadline,
					}, now)
					m.setStatus(fmt.Sprintf(m.tr.Status.SaveErr, err), true)
					return
				}
			} else {
				m.diary.AddStudySession(domain.StudySessionInput{
					Subject:     loggedSubj,
					Minutes:     p.Work,
					Notes:       "Pomodoro",
					TargetKind:  loggedKind,
					TargetID:    loggedID,
					TargetTitle: loggedTitle,
					CompletedAt: ts.Deadline,
				}, now)
			}
			if m.cache != nil {
				m.cache.Invalidate()
			}
			if !m.isError {
				m.setStatus(fmt.Sprintf(m.tr.Focus.StatusFinishedOffline, p.Work, m.tr.FormatStudySubject(loggedSubj)), false)
			}
		} else {
			m.focus.onBreak = false
			m.focus.resetPhase()
			m.syncFocusTarget()
			m.persistFocusTimer(false)
			if !m.isError {
				m.setStatus(m.tr.Focus.StatusBrkDone, false)
			}
		}
		return
	}

	m.syncFocusTarget()
	if ts.RemainingSec > 0 {
		m.focus.running = false
		m.focus.deadline = time.Time{}
		m.focus.remaining = min(phaseDur, time.Duration(ts.RemainingSec)*time.Second)
	}
}

func (m *Model) syncFocusTarget() {
	if m.focus.targetKind == "" || m.focus.targetID <= 0 {
		return
	}
	switch m.focus.targetKind {
	case domain.TargetKindHW:
		for _, h := range m.diary.Homeworks {
			if h.ID == m.focus.targetID {
				if h.Done {
					m.focus.clearTarget()
					return
				}
				m.focus.targetTitle = h.Task
				m.focus.subject = h.Subject
				return
			}
		}
		m.focus.clearTarget()

	case domain.TargetKindExam:
		for _, ex := range m.diary.Exams {
			if ex.ID == m.focus.targetID {
				if ex.Prepared {
					m.focus.clearTarget()
					return
				}
				m.focus.targetTitle = ex.Title
				m.focus.subject = ex.Subject
				return
			}
		}
		m.focus.clearTarget()

	default:
		m.focus.clearTarget()
	}
}

func (m Model) focusSubjectOptions() []string {
	subjects := m.diary.UniqueSubjects()
	opts := make([]string, 0, len(subjects)+1)
	opts = append(opts, m.tr.Focus.GeneralSubj)
	opts = append(opts, subjects...)
	return opts
}

func (m Model) currentFocusSubject() string {
	return m.tr.FormatStudySubject(m.focus.subject)
}

func (m *Model) setFocusSubjectByName(subject string) {
	subject = strings.TrimSpace(subject)
	if subject == "" || subject == m.tr.Focus.GeneralSubj {
		m.focus.subject = ""
		return
	}
	for _, s := range m.diary.UniqueSubjects() {
		if strings.EqualFold(s, subject) {
			m.focus.subject = s
			return
		}
	}
	m.focus.subject = ""
}

func (m *Model) cycleFocusSubject(delta int) {
	opts := m.focusSubjectOptions()
	if len(opts) == 0 {
		m.focus.subject = ""
		return
	}
	curIdx := 0
	if m.focus.subject != "" {
		for i := 1; i < len(opts); i++ {
			if opts[i] == m.focus.subject {
				curIdx = i
				break
			}
		}
	}
	nextIdx := (curIdx + delta%len(opts) + len(opts)) % len(opts)
	if nextIdx == 0 {
		m.focus.subject = ""
	} else {
		m.focus.subject = opts[nextIdx]
	}
	m.focus.clearTarget()
	m.focus.selectedDate = ""
}

func (m Model) focusTargetOptions(now time.Time) []focusTarget {
	queue := m.cachedSmartQueue(now)
	opts := make([]focusTarget, 0, len(queue)+1)
	opts = append(opts, focusTarget{})
	for _, it := range queue {
		opts = append(opts, focusTarget{
			kind:    it.Kind,
			id:      it.ID,
			subject: it.Subject,
			title:   it.Title,
		})
	}
	return opts
}

func (m Model) formatTargetBadge(kind, title string) string {
	tag := m.tr.Dash.QueueTagHW
	if kind == domain.TargetKindExam {
		tag = m.tr.Dash.QueueTagExam
	}
	return fmt.Sprintf("[%s] %s", tag, title)
}

func (m *Model) cycleFocusTarget() {
	opts := m.focusTargetOptions(m.now())
	if len(opts) <= 1 {
		m.focus.clearTarget()
		m.setStatus(m.tr.Focus.StatusNoItem, true)
		return
	}

	curIdx := 0
	for i := 1; i < len(opts); i++ {
		if opts[i].kind == m.focus.targetKind && opts[i].id == m.focus.targetID {
			curIdx = i
			break
		}
	}
	next := opts[(curIdx+1)%len(opts)]
	if next.kind == "" {
		m.focus.clearTarget()
		m.setStatus(fmt.Sprintf(m.tr.Focus.StatusTarget, m.tr.Focus.TargetNone), false)
		return
	}

	m.focus.targetKind = next.kind
	m.focus.targetID = next.id
	m.focus.targetTitle = next.title
	m.setFocusSubjectByName(next.subject)
	m.setStatus(fmt.Sprintf(m.tr.Focus.StatusTarget, m.formatTargetBadge(next.kind, next.title)), false)
}

func (m *Model) focusOnTarget(kind string, id int, subject, title string) {
	m.focus.targetKind = kind
	m.focus.targetID = id
	m.focus.targetTitle = title
	m.setFocusSubjectByName(subject)
	m.switchTab(tabFocus)

	tag := m.tr.Dash.QueueTagHW
	if kind == domain.TargetKindExam {
		tag = m.tr.Dash.QueueTagExam
	}
	m.setStatus(fmt.Sprintf(m.tr.Focus.StatusJump, tag, subject, truncate(title, 34)), false)
}

func (m *Model) toggleFocusTimer() tea.Cmd {
	now := m.now()
	prevFocus := m.focus

	if m.focus.running {
		if !m.focus.deadline.IsZero() {
			m.focus.remaining = max(0, m.focus.deadline.Sub(now))
		}
		m.focus.running = false
		m.focus.deadline = time.Time{}
		m.focus.tickID++
		if !m.persistFocusTimer(false) {
			m.focus = prevFocus
			return nil
		}
		m.setStatus(m.tr.Focus.StatusPause, false)
		return nil
	}

	if m.focus.remaining <= 0 {
		m.focus.resetPhase()
	}
	m.focus.running = true
	m.focus.deadline = now.Add(m.focus.remaining)
	m.focus.tickID++
	phase := m.tr.Focus.PhaseWork
	if m.focus.onBreak {
		phase = m.tr.Focus.PhaseBreak
	}
	if !m.persistFocusTimer(false) {
		m.focus = prevFocus
		return nil
	}
	m.setStatus(fmt.Sprintf(m.tr.Focus.StatusStart, phase), false)
	return scheduleFocusTick(m.focus.tickID)
}

func (m Model) notifyCmd(title, body string) tea.Cmd {
	if !m.diary.Settings.Notifications || m.notifyFn == nil {
		return nil
	}
	fn := m.notifyFn
	return func() tea.Msg {
		_ = fn(title, body)
		return nil
	}
}

func (m *Model) handleFocusTick(msg focusTickMsg) tea.Cmd {
	if !m.focus.running || msg.id != m.focus.tickID {
		return nil
	}
	now := m.now()

	if !m.focus.deadline.IsZero() {
		m.focus.remaining = m.focus.deadline.Sub(now)
	} else {
		m.focus.remaining -= time.Second
	}
	if m.focus.remaining > 0 {
		return scheduleFocusTick(m.focus.tickID)
	}

	m.focus.running = false
	m.focus.deadline = time.Time{}
	m.focus.remaining = 0
	m.focus.tickID++
	p := m.focus.currentPreset()

	if !m.focus.onBreak {
		storedSubj := m.focus.subject
		displaySubj := m.currentFocusSubject()
		mins := p.Work
		tKind, tID, tTitle := m.focus.targetKind, m.focus.targetID, m.focus.targetTitle

		prevFocus := m.focus
		m.focus.onBreak = true
		m.focus.total = time.Duration(p.Break) * time.Minute
		m.focus.remaining = m.focus.total
		m.focus.timerUpdatedAt = now
		nextTimer := m.buildTimerState()

		if !m.commitUpdate(true, func(d *domain.Diary) (string, error) {
			d.ActiveTimer = nextTimer
			d.AddStudySession(domain.StudySessionInput{
				Subject:     storedSubj,
				Minutes:     mins,
				Notes:       "Pomodoro",
				TargetKind:  tKind,
				TargetID:    tID,
				TargetTitle: tTitle,
				CompletedAt: now,
			}, now)
			return fmt.Sprintf(m.tr.Focus.StatusDone, mins, displaySubj), nil
		}) {
			m.focus = prevFocus
			return nil
		}
		m.syncFocusTarget()

		label := displaySubj
		if tTitle != "" {
			label = fmt.Sprintf("%s (%s)", displaySubj, tTitle)
		}
		return tea.Batch(
			m.notifyCmd(m.tr.Focus.NotifyWorkT, fmt.Sprintf(m.tr.Focus.NotifyWorkB, mins, label, p.Break)),
			m.fireEventHook("pomodoro_complete", displaySubj, fmt.Sprintf("%dm", mins)),
		)
	}

	m.focus.onBreak = false
	m.focus.total = time.Duration(p.Work) * time.Minute
	m.focus.remaining = m.focus.total
	if m.persistFocusTimer(false) {
		m.setStatus(m.tr.Focus.StatusBrkDone, false)
	}
	return m.notifyCmd(m.tr.Focus.NotifyBreakT, m.tr.Focus.NotifyBreakB)
}

func (m *Model) cycleFocusPreset() {
	if len(m.focus.presets) == 0 {
		m.focus.presets = config.Default().PomodoroPresets
	}
	prev := m.focus
	m.focus.presetIdx = (m.focus.presetIdx + 1) % len(m.focus.presets)
	m.focus.onBreak = false
	m.focus.resetPhase()
	p := m.focus.currentPreset()
	if !m.persistFocusTimer(false) {
		m.focus = prev
		return
	}
	m.setStatus(fmt.Sprintf(m.tr.Focus.StatusPreset, p.Work, p.Break), false)
}

func (m *Model) skipFocusPhase() {
	prev := m.focus
	m.focus.onBreak = !m.focus.onBreak
	m.focus.resetPhase()
	phase := m.tr.Focus.PhaseWork
	if m.focus.onBreak {
		phase = m.tr.Focus.PhaseBreak
	}
	if !m.persistFocusTimer(false) {
		m.focus = prev
		return
	}
	m.setStatus(fmt.Sprintf(m.tr.Focus.StatusSkip, phase), false)
}

func (m *Model) toggleFocusHeatmapScope() {
	m.focus.selectedDate = ""
	if m.focus.subject == "" {
		m.focus.heatmapBySubject = false
		m.setStatus(m.tr.Focus.StatusHmAll, false)
		return
	}
	m.focus.heatmapBySubject = !m.focus.heatmapBySubject
	if m.focus.heatmapBySubject {
		m.setStatus(fmt.Sprintf(m.tr.Focus.StatusHmSubj, m.focus.subject), false)
	} else {
		m.setStatus(m.tr.Focus.StatusHmAll, false)
	}
}

func (m Model) focusHeatmapScopeSubject() string {
	if !m.focus.heatmapBySubject || m.focus.subject == "" {
		return ""
	}
	return m.focus.subject
}

func (m Model) focusHeatmapWeeks() int {
	totalW := m.fullWidth()
	innerW := max(12, totalW-6)
	if totalW >= 96 {
		return 12
	}
	return min(12, max(4, (innerW-4)/2))
}

func (m Model) renderFocusTop(study domain.StudySummary, innerW int) string {
	p := m.focus.currentPreset()

	phaseBadge := m.theme.AppTitle.Render(m.tr.Focus.PhaseWork)
	if m.focus.onBreak {
		phaseBadge = m.theme.FilterBadge.Render(m.tr.Focus.PhaseBreak)
	}

	stateText := m.tr.Focus.StateIdle
	stateStyle := m.theme.Muted
	switch {
	case m.focus.running:
		stateText = m.tr.Focus.StateRunning
		stateStyle = m.theme.StatusOK
	case m.focus.remaining < m.focus.total:
		stateText = m.tr.Focus.StatePaused
		stateStyle = m.theme.Soon
	}

	notifyBadge := m.theme.Muted.Render(m.tr.Focus.NotifyOff)
	if m.diary.Settings.Notifications && m.notifyFn != nil {
		notifyBadge = m.theme.StatusOK.Render(m.tr.Focus.NotifyOn)
	}

	barW := min(44, max(8, innerW-36))
	progress := 0.0
	if m.focus.total > 0 {
		progress = 1.0 - (float64(m.focus.remaining) / float64(m.focus.total))
	}
	filled := max(0, min(barW, int(progress*float64(barW))))
	bar := strings.Repeat("█", filled) + strings.Repeat("░", barW-filled)

	clockStyle := m.theme.TierStyle(2)
	if m.focus.running {
		clockStyle = m.theme.StatusOK
	} else if m.focus.onBreak {
		clockStyle = m.theme.Soon
	}

	var top strings.Builder
	titleText := m.tr.Focus.Title
	if m.isCompact() {
		titleText = "POMODORO"
	}
	headerParts := []string{
		m.theme.SectionTitle.Render(titleText),
		"  ",
		phaseBadge,
		"  ",
		stateStyle.Render(stateText),
	}
	if innerW >= 48 {
		headerParts = append(headerParts, "  ", notifyBadge)
	}
	top.WriteString(lipgloss.JoinHorizontal(lipgloss.Center, headerParts...))
	top.WriteString("\n\n")

	top.WriteString("  ")
	top.WriteString(clockStyle.Render(fmt.Sprintf("● %s", m.focus.formatClock())))
	top.WriteString("  ")
	top.WriteString(clockStyle.Render(bar))
	top.WriteString("  ")
	top.WriteString(m.theme.Muted.Render(fmt.Sprintf("%d/%d%s", p.Work, p.Break, m.tr.Focus.MinShort)))
	top.WriteString("\n\n")

	subjLimit := max(10, min(28, innerW-48))
	if m.isCompact() {
		subjLimit = max(8, min(14, innerW-26))
	}
	subjLabel := truncate(m.currentFocusSubject(), subjLimit)
	top.WriteString("  ")
	top.WriteString(m.theme.Muted.Render(m.tr.Focus.SubjectLabel))
	top.WriteString(m.theme.PeriodBadge.Render(fmt.Sprintf("◀ %s ▶", subjLabel)))
	if innerW < 46 {
		top.WriteString("\n  ")
	} else {
		top.WriteByte(' ')
	}
	top.WriteString(m.theme.RowNormal.Render(fmt.Sprintf(m.tr.Focus.TodayLabel, m.tr.FormatDuration(study.TodayMinutes))))
	if !m.isCompact() {
		top.WriteString(" • ")
		top.WriteString(m.theme.RowNormal.Render(fmt.Sprintf(m.tr.Focus.WeekLabel, m.tr.FormatDuration(study.WeekMinutes))))
	}
	top.WriteString(" • ")
	top.WriteString(m.theme.TierStyle(3).Render(fmt.Sprintf(m.tr.Focus.StreakLabel, study.StreakDays)))
	top.WriteByte('\n')

	dailyGoal := m.diary.Settings.FocusDailyGoalMin
	weeklyGoal := m.diary.Settings.FocusWeeklyGoalMin
	if dailyGoal > 0 || weeklyGoal > 0 {
		gBarW := 12
		if m.isCompact() {
			gBarW = 6
		}
		var goalSegs []string
		if dailyGoal > 0 {
			gb, pct := renderGoalBar(study.TodayMinutes, dailyGoal, gBarW)
			st := m.theme.TierStyle(2)
			if pct >= 100 {
				st = m.theme.StatusOK
			}
			lbl := fmt.Sprintf(m.tr.Focus.GoalDailyFmt, m.tr.FormatDuration(study.TodayMinutes), m.tr.FormatDuration(dailyGoal), pct)
			if m.isCompact() {
				lbl = fmt.Sprintf(m.tr.Dash.FocusGoalDailyFmt, m.tr.FormatDuration(study.TodayMinutes), m.tr.FormatDuration(dailyGoal), pct)
			}
			goalSegs = append(goalSegs, st.Render(gb)+" "+m.theme.RowNormal.Render(lbl))
		}
		if weeklyGoal > 0 && !m.isCompact() {
			gb, pct := renderGoalBar(study.WeekMinutes, weeklyGoal, gBarW)
			st := m.theme.TierStyle(2)
			if pct >= 100 {
				st = m.theme.StatusOK
			}
			lbl := fmt.Sprintf(m.tr.Focus.GoalWeeklyFmt, m.tr.FormatDuration(study.WeekMinutes), m.tr.FormatDuration(weeklyGoal), pct)
			goalSegs = append(goalSegs, st.Render(gb)+" "+m.theme.RowNormal.Render(lbl))
		}
		if len(goalSegs) > 0 {
			top.WriteString("  ")
			top.WriteString(strings.Join(goalSegs, "   "))
			top.WriteByte('\n')
		}
	}

	top.WriteString("  ")
	top.WriteString(m.theme.Muted.Render(m.tr.Focus.TargetLabel))
	if m.focus.targetKind != "" && m.focus.targetID > 0 {
		badge := m.formatTargetBadge(m.focus.targetKind, m.focus.targetTitle)
		mins := m.cachedStudyMinutesByTarget()[domain.StudyTargetKey{Kind: m.focus.targetKind, ID: m.focus.targetID}]
		if mins > 0 {
			badge = fmt.Sprintf("%s (%s)", badge, m.tr.FormatDuration(mins))
		}
		top.WriteString(m.theme.SimBadge.Render(truncate(badge, max(12, innerW-16))))
	} else {
		top.WriteString(m.theme.Muted.Render(truncate(m.tr.Focus.TargetNone, max(12, innerW-16))))
	}
	top.WriteByte('\n')

	top.WriteString(m.theme.Muted.Render(truncate(m.tr.Focus.ControlsNote, max(18, innerW-2))))
	return lipgloss.NewStyle().Width(innerW).Render(top.String())
}

func (m Model) renderFocusBySubject(study domain.StudySummary, rightColW int) string {
	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(truncate(m.tr.Focus.BySubjectSec, rightColW)))
	b.WriteByte('\n')
	if len(study.BySubject) == 0 {
		b.WriteString(m.theme.Muted.Render(truncate(m.tr.Focus.NoSessions, rightColW)))
	} else {
		maxMin := study.BySubject[0].Minutes
		limit := min(5, len(study.BySubject))
		subjColW := min(24, max(10, rightColW/3))
		barW := min(28, max(6, rightColW-subjColW-14))
		for i := range limit {
			st := study.BySubject[i]
			w := 0
			if maxMin > 0 {
				w = max(1, (st.Minutes*barW)/maxMin)
			}
			sBar := strings.Repeat("█", w) + strings.Repeat("░", barW-w)
			subjName := m.tr.FormatStudySubject(st.Subject)
			b.WriteString("  ")
			b.WriteString(m.theme.RowNormal.Render(fmt.Sprintf("%-*s ", subjColW, truncate(subjName, subjColW-1))))
			b.WriteString(m.theme.TierStyle(2).Render(sBar))
			b.WriteString(m.theme.Muted.Render(fmt.Sprintf(" %s", m.tr.FormatDuration(st.Minutes))))
			if i+1 < limit {
				b.WriteByte('\n')
			}
		}
	}
	return b.String()
}

func (m Model) focusHeatmapOrigin(now time.Time) (gridX, gridY int) {
	totalW := m.fullWidth()
	innerW := max(20, totalW-6)
	topBlock := m.renderFocusTop(m.cachedStudyAnalytics(now), innerW)
	topLines := lipgloss.Height(topBlock)

	gridY = m.contentStartY() + 2 + topLines + 1 + 2
	gridX = layoutLeftPad + 3 + 4
	return gridX, gridY
}

func (m Model) focusSessionsOrigin(now time.Time) (sessX, sessY int) {
	totalW := m.fullWidth()
	innerW := max(20, totalW-6)
	study := m.cachedStudyAnalytics(now)
	topBlock := m.renderFocusTop(study, innerW)
	splitY := m.contentStartY() + 2 + lipgloss.Height(topBlock) + 1

	leftMaxW := innerW
	rightColW := innerW
	if totalW >= 96 {
		leftMaxW = 40
		rightColW = max(36, totalW-48)
	}
	bySubjBlock := m.renderFocusBySubject(study, rightColW)
	bySubjH := lipgloss.Height(bySubjBlock)

	if totalW >= 96 {
		sessX = layoutLeftPad + 3 + 42
		sessY = splitY + bySubjH + 2
		return sessX, sessY
	}
	leftText := m.renderStudyHeatmap(now, leftMaxW)
	sessX = layoutLeftPad + 3
	sessY = splitY + lipgloss.Height(leftText) + 1 + bySubjH + 2
	return sessX, sessY
}

func (m *Model) handleFocusSessionClick(x, y int, now time.Time) bool {
	sessions := m.diary.RecentStudySessions(m.filters.searchQuery)
	if len(sessions) == 0 {
		return false
	}
	sessX, sessY := m.focusSessionsOrigin(now)
	if x < sessX {
		return false
	}
	start, end := visibleWindow(len(sessions), m.focus.sessionCursor, m.focusMaxRows())
	relRow := y - sessY
	if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
		m.focus.sessionCursor = idx
		return true
	}
	return false
}

func (m *Model) handleFocusHeatmapClick(x, y int, now time.Time) bool {
	gridX, gridY := m.focusHeatmapOrigin(now)
	day := y - gridY
	if day < 0 || day >= 7 {
		return false
	}
	colOffset := x - gridX
	if colOffset < 0 {
		return false
	}
	week := colOffset / 2
	weeks := m.focusHeatmapWeeks()
	if week < 0 || week >= weeks {
		return false
	}

	scopeSubj := m.focusHeatmapScopeSubject()
	hm := m.cachedStudyHeatmap(now, weeks, scopeSubj)
	cell := hm.Columns[week][day]
	if cell.Future {
		return false
	}

	m.focus.selectedDate = cell.Date
	sessions := m.diary.StudySessionsOnDate(cell.Date, scopeSubj, now)
	if len(sessions) == 0 || cell.Minutes == 0 {
		m.setStatus(fmt.Sprintf(m.tr.Focus.HeatmapEmpty, cell.Date), false)
		return true
	}

	parts := make([]string, 0, min(3, len(sessions)))
	for i := range min(3, len(sessions)) {
		s := sessions[i]
		subjName := m.tr.FormatStudySubject(s.Subject)
		item := fmt.Sprintf("%s %s", subjName, m.tr.FormatDuration(s.Minutes))
		if s.TargetTitle != "" {
			item = fmt.Sprintf("%s [%s] %s", subjName, truncate(s.TargetTitle, 16), m.tr.FormatDuration(s.Minutes))
		}
		parts = append(parts, item)
	}
	if len(sessions) > 3 {
		parts = append(parts, fmt.Sprintf("+%d", len(sessions)-3))
	}

	m.setStatus(fmt.Sprintf(
		m.tr.Focus.HeatmapInfo,
		cell.Date,
		m.tr.FormatDuration(cell.Minutes),
		len(sessions),
		strings.Join(parts, ", "),
	), false)
	return true
}

func (m Model) renderStudyHeatmap(now time.Time, maxW int) string {
	scopeSubj := m.focusHeatmapScopeSubject()
	scopeLabel := m.tr.Stats.ChartAllSubj
	if scopeSubj != "" {
		scopeLabel = truncate(scopeSubj, 14)
	}

	weeks := m.focusHeatmapWeeks()
	hm := m.cachedStudyHeatmap(now, weeks, scopeSubj)

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(truncate(fmt.Sprintf(m.tr.Focus.HeatmapTitle, hm.Weeks, scopeLabel), max(20, maxW))))
	b.WriteByte('\n')

	b.WriteString("    ")
	colPos := 0
	var prevMonth time.Month
	for w, ws := range hm.WeekStarts {
		mo := ws.Month()
		if w == 0 && len(hm.WeekStarts) > 1 && hm.WeekStarts[1].Month() != mo {
			continue
		}
		targetPos := w * 2
		if mo != prevMonth && targetPos >= colPos {
			lbl := m.tr.Nav.ShortMonths[mo-1]
			lblW := lipgloss.Width(lbl)
			if 4+targetPos+lblW > max(28, maxW) {
				break
			}
			if targetPos > colPos {
				b.WriteString(strings.Repeat(" ", targetPos-colPos))
				colPos = targetPos
			}
			b.WriteString(m.theme.Muted.Render(lbl))
			colPos += lblW
			prevMonth = mo
		}
	}
	b.WriteByte('\n')

	for day := range 7 {
		switch day {
		case 0, 2, 4:
			wdLbl := lipgloss.NewStyle().Width(4).Render(m.tr.Nav.ShortWeekdays[day])
			b.WriteString(m.theme.Muted.Render(wdLbl))
		default:
			b.WriteString("    ")
		}

		for w := range hm.Weeks {
			cell := hm.Columns[w][day]
			if cell.Future {
				b.WriteString("  ")
				continue
			}
			glyph := "■"
			st := m.theme.HeatmapStyle(cell.Level)
			if m.focus.selectedDate != "" && cell.Date == m.focus.selectedDate {
				glyph = "◆"
				st = m.theme.Soon
			}
			b.WriteString(st.Render(glyph))
			b.WriteByte(' ')
		}
		b.WriteByte('\n')
	}

	b.WriteString("  ")
	b.WriteString(m.theme.Muted.Render(m.tr.Focus.HeatmapLess))
	b.WriteByte(' ')
	for lvl := range 5 {
		b.WriteString(m.theme.HeatmapStyle(lvl).Render("■"))
		b.WriteByte(' ')
	}
	b.WriteString(m.theme.Muted.Render(m.tr.Focus.HeatmapMore))
	b.WriteByte('\n')

	b.WriteString("  ")
	b.WriteString(m.theme.Muted.Render(truncate(m.tr.Focus.HeatmapScale, max(18, maxW-2))))
	b.WriteByte('\n')

	b.WriteString("  ")
	b.WriteString(m.theme.RowNormal.Render(truncate(fmt.Sprintf(
		m.tr.Focus.HeatmapSum,
		hm.ActiveDays,
		hm.Weeks,
		m.tr.FormatDuration(hm.TotalMinutes),
		m.tr.FormatDuration(hm.MaxMinutes),
	), max(18, maxW-2))))
	b.WriteByte('\n')
	b.WriteString("  ")
	b.WriteString(m.theme.Muted.Render(truncate(m.tr.Focus.HeatmapClick, max(18, maxW-2))))

	return b.String()
}

func (m Model) renderFocus() string {
	now := m.now()
	study := m.cachedStudyAnalytics(now)
	sessions := m.diary.RecentStudySessions(m.filters.searchQuery)
	totalW := m.fullWidth()
	innerW := max(20, totalW-6)

	topStr := m.renderFocusTop(study, innerW)
	leftMaxW := innerW
	rightColW := innerW
	if totalW >= 96 {
		leftMaxW = 40
		rightColW = max(36, totalW-48)
	}
	leftText := m.renderStudyHeatmap(now, leftMaxW)

	var right strings.Builder
	right.WriteString(m.renderFocusBySubject(study, rightColW))
	right.WriteString("\n\n")
	right.WriteString(m.theme.SectionTitle.Render(truncate(m.tr.Focus.RecentSec, rightColW)))
	right.WriteByte('\n')
	if len(sessions) == 0 {
		right.WriteString(m.theme.Muted.Render(truncate(m.tr.Focus.NoSessions, rightColW)))
		right.WriteByte('\n')
	} else {
		descW := max(10, rightColW-2-12-8)
		start, end := visibleWindow(len(sessions), m.focus.sessionCursor, m.focusMaxRows())
		for i := start; i < end; i++ {
			sess := sessions[i]
			sel := i == m.focus.sessionCursor
			prefix := "  "
			if sel {
				prefix = "▸ "
			}
			subjName := m.tr.FormatStudySubject(sess.Subject)
			desc := subjName
			switch {
			case sess.TargetTitle != "" && sess.Notes != "" && sess.Notes != "Pomodoro":
				desc = fmt.Sprintf("%s • %s — %s", subjName, m.formatTargetBadge(sess.TargetKind, sess.TargetTitle), sess.Notes)
			case sess.TargetTitle != "":
				desc = fmt.Sprintf("%s • %s", subjName, m.formatTargetBadge(sess.TargetKind, sess.TargetTitle))
			case sess.Notes != "":
				desc = fmt.Sprintf("%s — %s", subjName, sess.Notes)
			}
			gStyle := m.theme.TierStyle(3)
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(12, sel, nil).Render(sess.CompletedAt.In(now.Location()).Format("01-02 15:04")),
				m.theme.Cell(8, sel, &gStyle).Render(truncate(m.tr.FormatDuration(sess.Minutes), 7)),
				m.theme.Cell(descW, sel, nil).Render(truncate(desc, max(6, descW-2))),
			)
			right.WriteString(row)
			right.WriteByte('\n')
		}
		if end < len(sessions) || start > 0 {
			right.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(sessions))))
			right.WriteByte('\n')
		}
	}

	var out strings.Builder
	out.WriteString(topStr)
	out.WriteString("\n\n")
	if totalW >= 96 {
		leftCol := lipgloss.NewStyle().Width(42).PaddingRight(2).Render(leftText)
		rightCol := lipgloss.NewStyle().Width(rightColW).Render(strings.TrimRight(right.String(), "\n"))
		out.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, leftCol, rightCol))
	} else {
		out.WriteString(leftText)
		out.WriteString("\n\n")
		out.WriteString(strings.TrimRight(right.String(), "\n"))
	}

	return m.theme.Box.Width(totalW).Render(out.String())
}
