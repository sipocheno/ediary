package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

const maxHistoryLogEntries = 20

func (m Model) openHistoryModal() (tea.Model, tea.Cmd) {
	m.historyCursor = 0
	m.mode = modeHistory
	return m, nil
}

func (m Model) updateHistory(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	entries := m.history.UndoEntries(m.diary, maxHistoryLogEntries)

	switch msg.String() {
	case "esc", "q", "U":
		m.mode = modeNormal

	case "up", "k":
		if m.historyCursor > 0 {
			m.historyCursor--
		}

	case "down", "j":
		if m.historyCursor < len(entries)-1 {
			m.historyCursor++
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

	case "enter":
		if len(entries) == 0 || m.historyCursor >= len(entries) {
			return m, nil
		}
		stepsBack := entries[m.historyCursor].StepsBack
		restored, count, ok := m.history.RestoreUndoAt(stepsBack, m.diary)
		if !ok {
			m.setStatus(m.tr.StatusUndoEmpty, true)
			return m, nil
		}
		m.diary = restored
		m.syncPreferences()
		m.clampCursors()
		m.saveAndNotify(fmt.Sprintf(m.tr.HistoryRestoredFmt, count))
		m.mode = modeNormal
	}

	return m, nil
}

func (m Model) formatDiaryDiff(diff domain.DiaryDiff) string {
	parts := make([]string, 0, 12)
	add := func(delta int, name string) {
		if delta != 0 {
			parts = append(parts, fmt.Sprintf("%+d %s", delta, name))
		}
	}
	add(diff.GradesDelta, m.tr.DiffGrades)
	add(diff.RemarksDelta, m.tr.DiffRemarks)
	add(diff.AttendanceDelta, m.tr.DiffAttendance)
	add(diff.HWDelta, m.tr.DiffHW)
	add(diff.ExamsDelta, m.tr.DiffExams)
	add(diff.LessonsDelta, m.tr.DiffLessons)
	add(diff.BellsDelta, m.tr.DiffBells)
	add(diff.NotesDelta, m.tr.DiffNotes)
	add(diff.SessionsDelta, m.tr.DiffSessions)
	add(diff.SnapshotsDelta, m.tr.DiffSnapshots)
	add(diff.YearsDelta, m.tr.DiffYears)
	if diff.SettingsChanged {
		parts = append(parts, m.tr.DiffSettings)
	}
	if len(parts) == 0 {
		if diff.ContentEdited {
			return m.tr.DiffEdited
		}
		return m.tr.DiffNoChange
	}
	return strings.Join(parts, ", ")
}

func (m Model) renderHistory() string {
	entries := m.history.UndoEntries(m.diary, maxHistoryLogEntries)
	boxW := m.boxWidth(88)
	innerW := max(36, boxW-6)

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(m.tr.ModalHistory))
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.HistoryHeaderFmt, m.history.UndoLen(), m.history.RedoLen())))
	b.WriteString("\n\n")

	if len(entries) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.HistoryEmpty))
		return m.theme.Modal.Width(boxW).Render(b.String())
	}

	if m.historyCursor >= len(entries) {
		m.historyCursor = len(entries) - 1
	}

	maxRows := max(5, min(10, m.height-18))
	start, end := visibleWindow(len(entries), m.historyCursor, maxRows)

	labelW := max(16, (innerW-16)*55/100)
	diffW := max(12, innerW-16-labelW)

	for i := start; i < end; i++ {
		e := entries[i]
		sel := i == m.historyCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		lbl := e.Label
		if lbl == "" {
			lbl = m.tr.HistoryDefaultLbl
		}
		diffText := m.formatDiaryDiff(e.Diff)
		stepStyle := m.theme.QuarterBadge
		diffStyle := m.theme.Soon
		if e.Diff.IsEmpty() {
			diffStyle = m.theme.Muted
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(5, sel, &stepStyle).Render(fmt.Sprintf("-%d", e.StepsBack)),
			m.theme.Cell(9, sel, nil).Render(e.Timestamp.Format("15:04:05")),
			m.theme.Cell(labelW, sel, nil).Render(truncate(lbl, max(8, labelW-2))),
			m.theme.Cell(diffW, sel, &diffStyle).Render(truncate(diffText, max(8, diffW-1))),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	if end < len(entries) || start > 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ShowingRange, start+1, end, len(entries))))
		b.WriteByte('\n')
	}

	selected := entries[m.historyCursor]
	selLabel := selected.Label
	if selLabel == "" {
		selLabel = m.tr.HistoryDefaultLbl
	}
	b.WriteByte('\n')
	b.WriteString(m.theme.FilterBadge.Render(fmt.Sprintf("-%d", selected.StepsBack)))
	b.WriteByte(' ')
	b.WriteString(m.theme.RowNormal.Render(truncate(selLabel, max(16, innerW/2))))
	b.WriteString("  →  ")
	b.WriteString(m.theme.Soon.Render(m.formatDiaryDiff(selected.Diff)))

	return m.theme.Modal.Width(boxW).Render(strings.TrimRight(b.String(), "\n"))
}
