package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

type focusPreset struct {
	workMin  int
	breakMin int
}

var focusPresets = []focusPreset{
	{workMin: 25, breakMin: 5},
	{workMin: 50, breakMin: 10},
	{workMin: 15, breakMin: 3},
}

type focusTarget struct {
	kind    string // "", domain.TargetKindHW, or domain.TargetKindExam
	id      int
	subject string
	title   string
}

// focusTickMsg drives the 1-second Pomodoro countdown.
// Stale ticks from paused or reset runs are discarded via tickID.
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
	presetIdx        int
	onBreak          bool
	running          bool
	remaining        time.Duration
	total            time.Duration
	deadline         time.Time
	tickID           int
	subject          string // "" = General Study (name-based so RenameSubject never shifts selection)
	sessionCursor    int
	heatmapBySubject bool
	targetKind       string
	targetID         int
	targetTitle      string
	selectedDate     string
}

func newFocusState() focusState {
	d := time.Duration(focusPresets[0].workMin) * time.Minute
	return focusState{
		presetIdx: 0,
		remaining: d,
		total:     d,
	}
}

func (f focusState) currentPreset() focusPreset {
	return focusPresets[f.presetIdx%len(focusPresets)]
}

func (f focusState) formatClock() string {
	secs := max(0, int(f.remaining.Round(time.Second).Seconds()))
	return fmt.Sprintf("%02d:%02d", secs/60, secs%60)
}

func (f *focusState) resetPhase() {
	f.running = false
	f.deadline = time.Time{}
	f.tickID++
	p := f.currentPreset()
	if f.onBreak {
		f.total = time.Duration(p.breakMin) * time.Minute
	} else {
		f.total = time.Duration(p.workMin) * time.Minute
	}
	f.remaining = f.total
}

func (f *focusState) clearTarget() {
	f.targetKind = ""
	f.targetID = 0
	f.targetTitle = ""
}

// syncFocusTarget reconciles any linked homework/exam against the current diary state:
// updates title/subject after edits or renames, and clears the link if the item was deleted or completed.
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
	opts = append(opts, m.tr.FocusGeneralSubj)
	opts = append(opts, subjects...)
	return opts
}

func (m Model) currentFocusSubject() string {
	if m.focus.subject == "" {
		return m.tr.FocusGeneralSubj
	}
	return m.focus.subject
}

func (m *Model) setFocusSubjectByName(subject string) {
	subject = strings.TrimSpace(subject)
	if subject == "" || subject == m.tr.FocusGeneralSubj {
		m.focus.subject = ""
		return
	}
	for _, s := range m.diary.UniqueSubjects() {
		if s == subject {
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

// focusTargetOptions returns active HW and unprepared upcoming exams ordered by SmartQueue priority.
func (m Model) focusTargetOptions(now time.Time) []focusTarget {
	queue := m.cachedSmartQueue(now)
	opts := make([]focusTarget, 0, len(queue)+1)
	opts = append(opts, focusTarget{}) // index 0 = unlinked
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
	tag := m.tr.QueueTagHW
	if kind == domain.TargetKindExam {
		tag = m.tr.QueueTagExam
	}
	return fmt.Sprintf("[%s] %s", tag, title)
}

func (m *Model) cycleFocusTarget() {
	opts := m.focusTargetOptions(m.now())
	if len(opts) <= 1 {
		m.focus.clearTarget()
		m.setStatus(m.tr.StatusFocusNoItem, true)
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
		m.setStatus(fmt.Sprintf(m.tr.StatusFocusTarget, m.tr.FocusTargetNone), false)
		return
	}

	m.focus.targetKind = next.kind
	m.focus.targetID = next.id
	m.focus.targetTitle = next.title
	m.setFocusSubjectByName(next.subject)
	m.setStatus(fmt.Sprintf(m.tr.StatusFocusTarget, m.formatTargetBadge(next.kind, next.title)), false)
}

func (m *Model) focusOnTarget(kind string, id int, subject, title string) {
	m.focus.targetKind = kind
	m.focus.targetID = id
	m.focus.targetTitle = title
	m.setFocusSubjectByName(subject)
	m.tab = tabFocus

	tag := m.tr.QueueTagHW
	if kind == domain.TargetKindExam {
		tag = m.tr.QueueTagExam
	}
	m.setStatus(fmt.Sprintf(m.tr.StatusFocusJump, tag, subject, truncate(title, 34)), false)
}

func (m *Model) toggleFocusTimer() tea.Cmd {
	now := m.now()
	if m.focus.running {
		if !m.focus.deadline.IsZero() {
			m.focus.remaining = max(0, m.focus.deadline.Sub(now))
		}
		m.focus.running = false
		m.focus.deadline = time.Time{}
		m.focus.tickID++
		m.setStatus(m.tr.StatusFocusPaused, false)
		return nil
	}
	if m.focus.remaining <= 0 {
		m.focus.resetPhase()
	}
	m.focus.running = true
	m.focus.deadline = now.Add(m.focus.remaining)
	m.focus.tickID++
	phase := m.tr.FocusPhaseWork
	if m.focus.onBreak {
		phase = m.tr.FocusPhaseBreak
	}
	m.setStatus(fmt.Sprintf(m.tr.StatusFocusStarted, phase), false)
	return scheduleFocusTick(m.focus.tickID)
}

func (m Model) notifyCmd(title, body string) tea.Cmd {
	if !m.diary.Settings.NotificationsEnabled() || m.notifyFn == nil {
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
	now := msg.at
	if now.IsZero() {
		now = m.now()
	}

	// Compute remaining time from absolute deadline so laptop sleep/suspend never causes drift.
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
		m.syncFocusTarget()
		subj := m.currentFocusSubject()
		mins := p.workMin
		tKind, tID, tTitle := m.focus.targetKind, m.focus.targetID, m.focus.targetTitle
		m.commitMutation(func() {
			m.diary.AddLinkedStudySession(subj, mins, "Pomodoro", now, tKind, tID, tTitle)
		}, fmt.Sprintf(m.tr.StatusFocusDone, mins, subj))
		m.focus.onBreak = true
		m.focus.total = time.Duration(p.breakMin) * time.Minute
		m.focus.remaining = m.focus.total

		label := subj
		if tTitle != "" {
			label = fmt.Sprintf("%s (%s)", subj, tTitle)
		}
		return m.notifyCmd(
			m.tr.NotifyWorkTitle,
			fmt.Sprintf(m.tr.NotifyWorkBodyFmt, mins, label, p.breakMin),
		)
	}

	m.focus.onBreak = false
	m.focus.total = time.Duration(p.workMin) * time.Minute
	m.focus.remaining = m.focus.total
	m.setStatus(m.tr.StatusBreakDone, false)
	return m.notifyCmd(m.tr.NotifyBreakTitle, m.tr.NotifyBreakBody)
}

func (m *Model) cycleFocusPreset() {
	m.focus.presetIdx = (m.focus.presetIdx + 1) % len(focusPresets)
	m.focus.onBreak = false
	m.focus.resetPhase()
	p := m.focus.currentPreset()
	m.setStatus(fmt.Sprintf(m.tr.StatusFocusPreset, p.workMin, p.breakMin), false)
}

func (m *Model) skipFocusPhase() {
	m.focus.onBreak = !m.focus.onBreak
	m.focus.resetPhase()
	phase := m.tr.FocusPhaseWork
	if m.focus.onBreak {
		phase = m.tr.FocusPhaseBreak
	}
	m.setStatus(fmt.Sprintf(m.tr.StatusFocusSkipped, phase), false)
}

func (m *Model) toggleFocusHeatmapScope() {
	m.focus.heatmapBySubject = !m.focus.heatmapBySubject
	m.focus.selectedDate = ""
	if m.focus.heatmapBySubject {
		m.setStatus(fmt.Sprintf(m.tr.StatusHeatmapSubj, m.currentFocusSubject()), false)
	} else {
		m.setStatus(m.tr.StatusHeatmapAll, false)
	}
}

func (m Model) focusHeatmapScopeSubject() string {
	if !m.focus.heatmapBySubject {
		return ""
	}
	return m.currentFocusSubject()
}

func (m Model) focusHeatmapWeeks() int {
	totalW := m.boxWidth(104)
	innerW := max(12, totalW-6)
	return min(12, max(4, (innerW-4)/2))
}

func (m Model) renderFocusTop(study domain.StudySummary, innerW int) string {
	p := m.focus.currentPreset()

	phaseBadge := m.theme.AppTitle.Render(m.tr.FocusPhaseWork)
	if m.focus.onBreak {
		phaseBadge = m.theme.FilterBadge.Render(m.tr.FocusPhaseBreak)
	}

	stateText := m.tr.FocusStateIdle
	stateStyle := m.theme.Muted
	switch {
	case m.focus.running:
		stateText = m.tr.FocusStateRunning
		stateStyle = m.theme.StatusOK
	case m.focus.remaining < m.focus.total:
		stateText = m.tr.FocusStatePaused
		stateStyle = m.theme.Soon
	}

	notifyBadge := m.theme.Muted.Render(m.tr.FocusNotifyOff)
	if m.diary.Settings.NotificationsEnabled() && m.notifyFn != nil {
		notifyBadge = m.theme.StatusOK.Render(m.tr.FocusNotifyOn)
	}

	barW := min(26, max(8, innerW-36))
	progress := 0.0
	if m.focus.total > 0 {
		progress = 1.0 - (float64(m.focus.remaining) / float64(m.focus.total))
	}
	filled := max(0, min(barW, int(progress*float64(barW))))
	bar := strings.Repeat("█", filled) + strings.Repeat("░", barW-filled)

	clockStyle := m.theme.Grade4
	if m.focus.running {
		clockStyle = m.theme.StatusOK
	} else if m.focus.onBreak {
		clockStyle = m.theme.Soon
	}

	var top strings.Builder
	titleText := m.tr.FocusTitle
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
	top.WriteString(clockStyle.Render(fmt.Sprintf("⏱ %s", m.focus.formatClock())))
	top.WriteString("  ")
	top.WriteString(clockStyle.Render(bar))
	top.WriteString("  ")
	top.WriteString(m.theme.Muted.Render(fmt.Sprintf("%d/%d%s", p.workMin, p.breakMin, m.tr.FocusMinShort)))
	top.WriteString("\n\n")

	subjLimit := max(8, min(20, innerW-48))
	if m.isCompact() {
		subjLimit = max(8, min(14, innerW-26))
	}
	subjLabel := truncate(m.currentFocusSubject(), subjLimit)
	top.WriteString("  ")
	top.WriteString(m.theme.Muted.Render(m.tr.FocusSubjectLabel))
	top.WriteString(m.theme.QuarterBadge.Render(fmt.Sprintf("◀ %s ▶", subjLabel)))
	if innerW < 46 {
		top.WriteString("\n  ")
	} else {
		top.WriteByte(' ')
	}
	top.WriteString(m.theme.RowNormal.Render(fmt.Sprintf(m.tr.FocusTodayLabel, m.tr.FormatDuration(study.TodayMinutes))))
	if !m.isCompact() {
		top.WriteString(" • ")
		top.WriteString(m.theme.RowNormal.Render(fmt.Sprintf(m.tr.FocusWeekLabel, m.tr.FormatDuration(study.WeekMinutes))))
	}
	top.WriteString(" • ")
	top.WriteString(m.theme.Grade5.Render(fmt.Sprintf(m.tr.FocusStreakLabel, study.StreakDays)))
	top.WriteByte('\n')

	top.WriteString("  ")
	top.WriteString(m.theme.Muted.Render(m.tr.FocusTargetLabel))
	if m.focus.targetKind != "" && m.focus.targetID > 0 {
		badge := m.formatTargetBadge(m.focus.targetKind, m.focus.targetTitle)
		mins := m.diary.StudyMinutesForTarget(m.focus.targetKind, m.focus.targetID)
		if mins > 0 {
			badge = fmt.Sprintf("%s (⏱ %s)", badge, m.tr.FormatDuration(mins))
		}
		top.WriteString(m.theme.SimBadge.Render(truncate(badge, max(12, innerW-16))))
	} else {
		top.WriteString(m.theme.Muted.Render(truncate(m.tr.FocusTargetNone, max(12, innerW-16))))
	}
	top.WriteByte('\n')

	top.WriteString(m.theme.Muted.Render(truncate(m.tr.FocusControlsNote, max(18, innerW-2))))
	return lipgloss.NewStyle().Width(innerW).Render(top.String())
}

// focusHeatmapOrigin returns the exact terminal (X, Y) coordinates of cell (week=0, day=0 Mon) on the Focus tab.
func (m Model) focusHeatmapOrigin(now time.Time) (gridX, gridY int) {
	totalW := m.boxWidth(104)
	innerW := max(20, totalW-6)
	topBlock := m.renderFocusTop(m.cachedStudyAnalytics(now), innerW)
	topLines := lipgloss.Height(topBlock)

	gridY = m.contentStartY() + 2 + topLines + 1 + 2
	gridX = layoutLeftPad + 3 + 4
	return gridX, gridY
}

// handleFocusHeatmapClick maps a left-click to a heatmap day and reports its details in the status bar.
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
	sessions := m.diary.StudySessionsOnDate(cell.Date, scopeSubj)
	if len(sessions) == 0 || cell.Minutes == 0 {
		m.setStatus(fmt.Sprintf(m.tr.HeatmapDayEmptyFmt, cell.Date), false)
		return true
	}

	parts := make([]string, 0, min(3, len(sessions)))
	for i := range min(3, len(sessions)) {
		s := sessions[i]
		item := fmt.Sprintf("%s %s", s.Subject, m.tr.FormatDuration(s.Minutes))
		if s.TargetTitle != "" {
			item = fmt.Sprintf("%s [%s] %s", s.Subject, truncate(s.TargetTitle, 16), m.tr.FormatDuration(s.Minutes))
		}
		parts = append(parts, item)
	}
	if len(sessions) > 3 {
		parts = append(parts, fmt.Sprintf("+%d", len(sessions)-3))
	}

	m.setStatus(fmt.Sprintf(
		m.tr.HeatmapDayInfoFmt,
		cell.Date,
		m.tr.FormatDuration(cell.Minutes),
		len(sessions),
		strings.Join(parts, ", "),
	), false)
	return true
}

func (m Model) renderStudyHeatmap(now time.Time, maxW int) string {
	scopeSubj := m.focusHeatmapScopeSubject()
	scopeLabel := m.tr.ChartAllSubj
	if scopeSubj != "" {
		scopeLabel = truncate(scopeSubj, 14)
	}

	weeks := m.focusHeatmapWeeks()
	hm := m.cachedStudyHeatmap(now, weeks, scopeSubj)

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(truncate(fmt.Sprintf(m.tr.HeatmapTitleFmt, hm.Weeks, scopeLabel), max(20, maxW))))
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
			lbl := m.tr.ShortMonths[mo-1]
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
			b.WriteString(m.theme.Muted.Render(fmt.Sprintf("%-3s ", m.tr.ShortWeekdays[day])))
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
	b.WriteString(m.theme.Muted.Render(m.tr.HeatmapLess))
	b.WriteByte(' ')
	for lvl := range 5 {
		b.WriteString(m.theme.HeatmapStyle(lvl).Render("■"))
		b.WriteByte(' ')
	}
	b.WriteString(m.theme.Muted.Render(m.tr.HeatmapMore))
	b.WriteByte('\n')

	b.WriteString("  ")
	b.WriteString(m.theme.Muted.Render(truncate(m.tr.HeatmapScaleHint, max(18, maxW-2))))
	b.WriteByte('\n')

	b.WriteString("  ")
	b.WriteString(m.theme.RowNormal.Render(truncate(fmt.Sprintf(
		m.tr.HeatmapSummaryFmt,
		hm.ActiveDays,
		hm.Weeks,
		m.tr.FormatDuration(hm.TotalMinutes),
		m.tr.FormatDuration(hm.MaxMinutes),
	), max(18, maxW-2))))
	b.WriteByte('\n')
	b.WriteString("  ")
	b.WriteString(m.theme.Muted.Render(truncate(m.tr.HeatmapClickHint, max(18, maxW-2))))

	return b.String()
}

func (m Model) renderFocus() string {
	now := m.now()
	study := m.cachedStudyAnalytics(now)
	sessions := m.diary.RecentStudySessions(m.searchQuery)
	totalW := m.boxWidth(104)
	innerW := max(20, totalW-6)

	topStr := m.renderFocusTop(study, innerW)
	leftMaxW := innerW
	if totalW >= 96 {
		leftMaxW = 40
	}
	leftText := m.renderStudyHeatmap(now, leftMaxW)

	var right strings.Builder
	right.WriteString(m.theme.SectionTitle.Render(m.tr.FocusBySubjectSec))
	right.WriteByte('\n')
	if len(study.BySubject) == 0 {
		right.WriteString(m.theme.Muted.Render(truncate(m.tr.FocusNoSessions, innerW)))
		right.WriteByte('\n')
	} else {
		maxMin := study.BySubject[0].Minutes
		limit := min(4, len(study.BySubject))
		barW := 14
		if m.isCompact() {
			barW = 8
		}
		for i := range limit {
			st := study.BySubject[i]
			w := 0
			if maxMin > 0 {
				w = max(1, (st.Minutes*barW)/maxMin)
			}
			sBar := strings.Repeat("█", w) + strings.Repeat("░", barW-w)
			right.WriteString("  ")
			right.WriteString(m.theme.RowNormal.Render(fmt.Sprintf("%-15s ", truncate(st.Subject, 14))))
			right.WriteString(m.theme.Grade4.Render(sBar))
			right.WriteString(m.theme.Muted.Render(fmt.Sprintf(" %s", m.tr.FormatDuration(st.Minutes))))
			right.WriteByte('\n')
		}
	}

	right.WriteByte('\n')
	right.WriteString(m.theme.SectionTitle.Render(m.tr.FocusRecentSec))
	right.WriteByte('\n')
	if len(sessions) == 0 {
		right.WriteString(m.theme.Muted.Render(truncate(m.tr.FocusNoSessions, innerW)))
		right.WriteByte('\n')
	} else {
		descW := 31
		if totalW < 96 {
			descW = max(10, min(31, innerW-21))
		}
		start, end := visibleWindow(len(sessions), m.focus.sessionCursor, m.focusMaxRows())
		for i := start; i < end; i++ {
			sess := sessions[i]
			sel := i == m.focus.sessionCursor
			prefix := "  "
			if sel {
				prefix = "▸ "
			}
			desc := sess.Subject
			switch {
			case sess.TargetTitle != "":
				desc = fmt.Sprintf("%s • %s", sess.Subject, m.formatTargetBadge(sess.TargetKind, sess.TargetTitle))
			case sess.Notes != "":
				desc = fmt.Sprintf("%s — %s", sess.Subject, sess.Notes)
			}
			gStyle := m.theme.Grade5
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(12, sel, nil).Render(sess.CompletedAt.Format("01-02 15:04")),
				m.theme.Cell(7, sel, &gStyle).Render(m.tr.FormatDuration(sess.Minutes)),
				m.theme.Cell(descW, sel, nil).Render(truncate(desc, max(6, descW-2))),
			)
			right.WriteString(row)
			right.WriteByte('\n')
		}
	}

	var out strings.Builder
	out.WriteString(topStr)
	out.WriteString("\n\n")
	if totalW >= 96 {
		leftCol := lipgloss.NewStyle().Width(42).PaddingRight(2).Render(leftText)
		rightCol := lipgloss.NewStyle().Width(totalW - 48).Render(strings.TrimRight(right.String(), "\n"))
		out.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, leftCol, rightCol))
	} else {
		out.WriteString(leftText)
		out.WriteString("\n\n")
		out.WriteString(strings.TrimRight(right.String(), "\n"))
	}

	return m.theme.Box.Width(totalW).Render(out.String())
}
