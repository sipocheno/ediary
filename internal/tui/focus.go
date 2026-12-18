package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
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
	tickID           int
	subjectIdx       int
	sessionCursor    int
	heatmapBySubject bool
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
	f.tickID++
	p := f.currentPreset()
	if f.onBreak {
		f.total = time.Duration(p.breakMin) * time.Minute
	} else {
		f.total = time.Duration(p.workMin) * time.Minute
	}
	f.remaining = f.total
}

func (m Model) focusSubjectOptions() []string {
	subjects := m.diary.UniqueSubjects()
	opts := make([]string, 0, len(subjects)+1)
	opts = append(opts, m.tr.FocusGeneralSubj)
	opts = append(opts, subjects...)
	return opts
}

func (m Model) currentFocusSubject() string {
	opts := m.focusSubjectOptions()
	if m.focus.subjectIdx < 0 || m.focus.subjectIdx >= len(opts) {
		return opts[0]
	}
	return opts[m.focus.subjectIdx]
}

func (m *Model) toggleFocusTimer() tea.Cmd {
	if m.focus.running {
		m.focus.running = false
		m.focus.tickID++
		m.setStatus(m.tr.StatusFocusPaused, false)
		return nil
	}
	if m.focus.remaining <= 0 {
		m.focus.resetPhase()
	}
	m.focus.running = true
	m.focus.tickID++
	phase := m.tr.FocusPhaseWork
	if m.focus.onBreak {
		phase = m.tr.FocusPhaseBreak
	}
	m.setStatus(fmt.Sprintf(m.tr.StatusFocusStarted, phase), false)
	return scheduleFocusTick(m.focus.tickID)
}

func (m *Model) handleFocusTick(msg focusTickMsg) tea.Cmd {
	if !m.focus.running || msg.id != m.focus.tickID {
		return nil
	}
	m.focus.remaining -= time.Second
	if m.focus.remaining > 0 {
		return scheduleFocusTick(m.focus.tickID)
	}

	// Phase completed.
	m.focus.running = false
	m.focus.tickID++
	p := m.focus.currentPreset()

	if !m.focus.onBreak {
		subj := m.currentFocusSubject()
		mins := p.workMin
		m.commitMutation(func() {
			m.diary.AddStudySession(subj, mins, "Pomodoro", msg.at)
		}, fmt.Sprintf(m.tr.StatusFocusDone, mins, subj))
		m.focus.onBreak = true
		m.focus.total = time.Duration(p.breakMin) * time.Minute
		m.focus.remaining = m.focus.total
		return nil
	}

	m.focus.onBreak = false
	m.focus.total = time.Duration(p.workMin) * time.Minute
	m.focus.remaining = m.focus.total
	m.setStatus(m.tr.StatusBreakDone, false)
	return nil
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
	if m.focus.heatmapBySubject {
		m.setStatus(fmt.Sprintf(m.tr.StatusHeatmapSubj, m.currentFocusSubject()), false)
	} else {
		m.setStatus(m.tr.StatusHeatmapAll, false)
	}
}

// renderStudyHeatmap draws a GitHub-style 12-week Mon–Sun contribution heatmap with 5 intensity levels.
func (m Model) renderStudyHeatmap(now time.Time) string {
	scopeSubj := ""
	scopeLabel := m.tr.ChartAllSubj
	if m.focus.heatmapBySubject {
		scopeSubj = m.currentFocusSubject()
		scopeLabel = truncate(scopeSubj, 14)
	}

	const weeks = 12
	hm := m.diary.StudyHeatmap(now, weeks, scopeSubj)

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(fmt.Sprintf(m.tr.HeatmapTitleFmt, scopeLabel)))
	b.WriteByte('\n')

	// Month labels aligned above 2-column week slots (4-column left margin for weekday labels).
	b.WriteString("    ")
	colPos := 0
	var prevMonth time.Month
	for w, ws := range hm.WeekStarts {
		mo := ws.Month()
		// Skip a partial first week when the next column starts a new month to avoid label crowding.
		if w == 0 && len(hm.WeekStarts) > 1 && hm.WeekStarts[1].Month() != mo {
			continue
		}
		targetPos := w * 2
		if mo != prevMonth && targetPos >= colPos {
			if targetPos > colPos {
				b.WriteString(strings.Repeat(" ", targetPos-colPos))
				colPos = targetPos
			}
			lbl := m.tr.ShortMonths[mo-1]
			b.WriteString(m.theme.Muted.Render(lbl))
			colPos += lipgloss.Width(lbl)
			prevMonth = mo
		}
	}
	b.WriteByte('\n')

	// Seven weekday rows (Mon=0 .. Sun=6); label Mon, Wed, and Fri in GitHub style.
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
			b.WriteString(m.theme.HeatmapStyle(cell.Level).Render("■"))
			b.WriteByte(' ')
		}
		b.WriteByte('\n')
	}

	// Intensity legend and minute bucket scale.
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
	b.WriteString(m.theme.Muted.Render(m.tr.HeatmapScaleHint))
	b.WriteByte('\n')

	b.WriteString("  ")
	b.WriteString(m.theme.RowNormal.Render(fmt.Sprintf(
		m.tr.HeatmapSummaryFmt,
		hm.ActiveDays,
		m.tr.FormatDuration(hm.TotalMinutes),
		m.tr.FormatDuration(hm.MaxMinutes),
	)))

	return b.String()
}

func (m Model) renderFocus() string {
	now := time.Now()
	study := m.diary.StudyAnalytics(now)
	sessions := m.diary.RecentStudySessions(m.searchQuery)
	totalW := m.boxWidth(104)
	p := m.focus.currentPreset()

	// Phase and running state badges.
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

	// Progress bar for current countdown.
	const barW = 28
	progress := 0.0
	if m.focus.total > 0 {
		progress = 1.0 - (float64(m.focus.remaining) / float64(m.focus.total))
	}
	filled := max(0, min(barW, int(progress*barW)))
	bar := strings.Repeat("█", filled) + strings.Repeat("░", barW-filled)

	var top strings.Builder
	top.WriteString(lipgloss.JoinHorizontal(lipgloss.Center,
		m.theme.SectionTitle.Render(m.tr.FocusTitle),
		"  ",
		phaseBadge,
		"  ",
		stateStyle.Render(stateText),
	))
	top.WriteString("\n\n")

	clockStyle := m.theme.Grade4
	if m.focus.running {
		clockStyle = m.theme.StatusOK
	} else if m.focus.onBreak {
		clockStyle = m.theme.Soon
	}

	top.WriteString("  ")
	top.WriteString(clockStyle.Render(fmt.Sprintf("⏱  %s", m.focus.formatClock())))
	top.WriteString("   ")
	top.WriteString(clockStyle.Render(bar))
	top.WriteString("   ")
	top.WriteString(m.theme.Muted.Render(fmt.Sprintf("%s%d/%d%s", m.tr.FocusPresetLabel, p.workMin, p.breakMin, m.tr.FocusMinShort)))
	top.WriteString("\n\n")

	top.WriteString("  ")
	top.WriteString(m.theme.Muted.Render(m.tr.FocusSubjectLabel))
	top.WriteString(m.theme.QuarterBadge.Render(fmt.Sprintf("◀ %s ▶", m.currentFocusSubject())))
	top.WriteString("   ")
	top.WriteString(m.theme.RowNormal.Render(fmt.Sprintf(m.tr.FocusTodayLabel, m.tr.FormatDuration(study.TodayMinutes))))
	top.WriteString("  •  ")
	top.WriteString(m.theme.RowNormal.Render(fmt.Sprintf(m.tr.FocusWeekLabel, m.tr.FormatDuration(study.WeekMinutes))))
	top.WriteString("  •  ")
	top.WriteString(m.theme.Grade5.Render(fmt.Sprintf(m.tr.FocusStreakLabel, study.StreakDays)))
	top.WriteString("\n\n")
	top.WriteString(m.theme.Muted.Render(m.tr.FocusControlsNote))

	// Left panel: 12-week GitHub-style study activity heatmap.
	leftText := m.renderStudyHeatmap(now)

	// Right panel: Per-subject breakdown + recent focus sessions.
	var right strings.Builder
	right.WriteString(m.theme.SectionTitle.Render(m.tr.FocusBySubjectSec))
	right.WriteByte('\n')
	if len(study.BySubject) == 0 {
		right.WriteString(m.theme.Muted.Render(m.tr.FocusNoSessions))
		right.WriteByte('\n')
	} else {
		maxMin := study.BySubject[0].Minutes
		limit := min(4, len(study.BySubject))
		for i := range limit {
			st := study.BySubject[i]
			w := 0
			if maxMin > 0 {
				w = max(1, (st.Minutes*14)/maxMin)
			}
			sBar := strings.Repeat("█", w) + strings.Repeat("░", 14-w)
			right.WriteString("  ")
			right.WriteString(m.theme.RowNormal.Render(fmt.Sprintf("%-16s ", truncate(st.Subject, 15))))
			right.WriteString(m.theme.Grade4.Render(sBar))
			right.WriteString(m.theme.Muted.Render(fmt.Sprintf(" %s", m.tr.FormatDuration(st.Minutes))))
			right.WriteByte('\n')
		}
	}

	right.WriteByte('\n')
	right.WriteString(m.theme.SectionTitle.Render(m.tr.FocusRecentSec))
	right.WriteByte('\n')
	if len(sessions) == 0 {
		right.WriteString(m.theme.Muted.Render(m.tr.FocusNoSessions))
		right.WriteByte('\n')
	} else {
		start, end := visibleWindow(len(sessions), m.focus.sessionCursor, m.focusMaxRows())
		for i := start; i < end; i++ {
			sess := sessions[i]
			sel := i == m.focus.sessionCursor
			prefix := "  "
			if sel {
				prefix = "▸ "
			}
			noteSuffix := ""
			if sess.Notes != "" {
				noteSuffix = " — " + sess.Notes
			}
			gStyle := m.theme.Grade5
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(12, sel, nil).Render(sess.CompletedAt.Format("01-02 15:04")),
				m.theme.Cell(7, sel, &gStyle).Render(m.tr.FormatDuration(sess.Minutes)),
				m.theme.Cell(30, sel, nil).Render(truncate(sess.Subject+noteSuffix, 28)),
			)
			right.WriteString(row)
			right.WriteByte('\n')
		}
	}

	var out strings.Builder
	out.WriteString(top.String())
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
