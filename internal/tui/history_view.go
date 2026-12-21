package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/storage"
)

const maxHistoryLogEntries = 20

type historyOverlay struct {
	cursor int
}

func (m *Model) openHistoryOverlay() tea.Cmd {
	m.openOverlay(&historyOverlay{})
	return nil
}

func (o *historyOverlay) maxRows(m Model) int {
	return max(5, min(10, m.height-18))
}

func (o *historyOverlay) entries(m Model) ([]domain.HistoryEntryInfo, []domain.UndoRecord) {
	if us, ok := m.store.(storage.UndoStore); ok {
		recs, err := us.ListUndoLog(maxHistoryLogEntries)
		if err != nil || len(recs) == 0 {
			return nil, nil
		}
		out := make([]domain.HistoryEntryInfo, 0, len(recs))
		for i, r := range recs {
			orig := r.Origin
			if orig == "" {
				orig = domain.OriginTUI
			}
			out = append(out, domain.HistoryEntryInfo{
				ID:        r.ID,
				StepsBack: i + 1,
				Origin:    orig,
				Label:     r.Label,
				Timestamp: r.CreatedAt,
				Diff:      domain.DiffDiaries(m.diary, r.Snapshot),
			})
		}
		return out, recs
	}
	return m.history.UndoEntries(m.diary, maxHistoryLogEntries), nil
}

func (o *historyOverlay) headerBlock(m Model, innerW int) string {
	sub := fmt.Sprintf(m.tr.History.HeaderFmt, m.undoCount(), m.redoCount())
	return m.theme.SectionTitle.Render(m.tr.History.Modal) + "\n" +
		m.theme.Muted.Render(truncate(sub, innerW))
}

func (o *historyOverlay) firstRowY(m Model) int {
	innerW := max(36, m.boxWidth(88)-6)
	return m.overlayBodyStartY(o.headerBlock(m, innerW))
}

func (o *historyOverlay) restoreSelected(m *Model) {
	entries, recs := o.entries(*m)
	if len(entries) == 0 || o.cursor >= len(entries) {
		return
	}

	if us, ok := m.store.(storage.UndoStore); ok && len(recs) > o.cursor {
		targetRec := recs[o.cursor]
		stepsBack := entries[o.cursor].StepsBack
		currentBefore := m.diary.Clone()
		if m.commitUpdate(false, func(d *domain.Diary) (string, error) {
			cp := targetRec.Snapshot.Clone()
			if m.focus.hasActiveTimer() {
				cp.ActiveTimer = m.buildTimerState()
			}
			*d = *cp
			return fmt.Sprintf(m.tr.History.RestoredFmt, stepsBack), nil
		}) {
			_ = us.DeleteUndoEntry(targetRec.ID)
			m.redoStack = append(m.redoStack, currentBefore)
			m.clearSelections()
		}
		m.closeOverlay()
		return
	}

	stepsBack := entries[o.cursor].StepsBack
	restored, count, ok := m.history.RestoreUndoAt(stepsBack, m.diary, m.now())
	if !ok {
		m.setStatus(m.tr.Status.UndoEmpty, true)
		return
	}
	m.commitUpdate(false, func(d *domain.Diary) (string, error) {
		cp := restored.Clone()
		if m.focus.hasActiveTimer() {
			cp.ActiveTimer = m.buildTimerState()
		}
		*d = *cp
		return fmt.Sprintf(m.tr.History.RestoredFmt, count), nil
	})
	m.clearSelections()
	m.closeOverlay()
}

func (o *historyOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	entries, _ := o.entries(*m)
	if len(entries) > 0 && o.cursor >= len(entries) {
		o.cursor = len(entries) - 1
	}

	switch msg.String() {
	case "esc", "q", "U":
		m.closeOverlay()

	case "up", "k":
		if o.cursor > 0 {
			o.cursor--
		}

	case "down", "j":
		if o.cursor < len(entries)-1 {
			o.cursor++
		}

	case "ctrl+r":
		m.applyUndoOrRedo(true)

	case "enter":
		o.restoreSelected(m)
	}
	return nil
}

func (o *historyOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *historyOverlay) SyncTheme(*Model)                  {}
func (o *historyOverlay) Footer(m Model) string             { return m.tr.Footers.History }

func (o *historyOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	entries, _ := o.entries(*m)
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < len(entries)-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *historyOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	entries, _ := o.entries(*m)
	start, end := visibleWindow(len(entries), o.cursor, o.maxRows(*m))
	relRow := msg.Y - o.firstRowY(*m)
	if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
		alreadySel := o.cursor == idx
		o.cursor = idx
		if alreadySel {
			o.restoreSelected(m)
		}
	}
	return nil
}

func (m Model) formatDiaryDiff(diff domain.DiaryDiff) string {
	parts := make([]string, 0, 16)
	add := func(delta int, name string) {
		if delta != 0 {
			parts = append(parts, fmt.Sprintf("%+d %s", delta, name))
		}
	}
	add(diff.GradesDelta, m.tr.History.DiffGrades)
	add(diff.RemarksDelta, m.tr.History.DiffRemarks)
	add(diff.AttendanceDelta, m.tr.History.DiffAtt)
	add(diff.HWDelta, m.tr.History.DiffHW)
	add(diff.ExamsDelta, m.tr.History.DiffExams)
	add(diff.LessonsDelta, m.tr.History.DiffLessons)
	add(diff.OverridesDelta, m.tr.History.DiffOverrides)
	add(diff.BellsDelta, m.tr.History.DiffBells)
	add(diff.SubjectsDelta, m.tr.History.DiffSubjects)
	add(diff.HolidaysDelta, m.tr.History.DiffHolidays)
	add(diff.PrepTracksDelta, m.tr.History.DiffPrep)
	add(diff.ReviewCardsDelta, m.tr.History.DiffReview)
	add(diff.SessionsDelta, m.tr.History.DiffSess)
	add(diff.SnapshotsDelta, m.tr.History.DiffSnaps)
	add(diff.YearsDelta, m.tr.History.DiffYears)
	if diff.SettingsChanged {
		parts = append(parts, m.tr.History.DiffSet)
	}
	if len(parts) == 0 {
		if diff.ContentEdited {
			return m.tr.History.DiffEdited
		}
		return m.tr.History.DiffNoChg
	}
	return strings.Join(parts, ", ")
}

func (o *historyOverlay) View(m Model) string {
	entries, _ := o.entries(m)
	boxW := m.boxWidth(88)
	innerW := max(36, boxW-6)
	header := o.headerBlock(m, innerW)

	if len(entries) == 0 {
		return m.renderOverlayFrame(boxW, header, m.theme.Muted.Render(m.tr.History.Empty))
	}

	cur := max(0, min(len(entries)-1, o.cursor))
	start, end := visibleWindow(len(entries), cur, o.maxRows(m))

	origW := 7
	labelW := max(14, (innerW-16-origW)*55/100)
	diffW := max(10, innerW-16-origW-labelW)

	var body strings.Builder
	for i := start; i < end; i++ {
		e := entries[i]
		sel := i == cur
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		lbl := e.Label
		if lbl == "" {
			lbl = m.tr.History.DefaultLbl
		}
		orig := e.Origin
		if orig == "" {
			orig = domain.OriginTUI
		}
		origStyle := m.theme.FilterBadge
		if orig != domain.OriginTUI {
			origStyle = m.theme.SimBadge
		}
		diffText := m.formatDiaryDiff(e.Diff)
		stepStyle := m.theme.PeriodBadge
		diffStyle := m.theme.Soon
		if e.Diff.IsEmpty() {
			diffStyle = m.theme.Muted
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(5, sel, &stepStyle).Render(fmt.Sprintf("-%d", e.StepsBack)),
			m.theme.Cell(origW, sel, &origStyle).Render("["+orig+"]"),
			m.theme.Cell(9, sel, nil).Render(e.Timestamp.Format("15:04:05")),
			m.theme.Cell(labelW, sel, nil).Render(truncate(lbl, max(8, labelW-2))),
			m.theme.Cell(diffW, sel, &diffStyle).Render(truncate(diffText, max(8, diffW-1))),
		)
		body.WriteString(row)
		body.WriteByte('\n')
	}

	if end < len(entries) || start > 0 {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(entries))))
		body.WriteByte('\n')
	}

	selected := entries[cur]
	selLabel := selected.Label
	if selLabel == "" {
		selLabel = m.tr.History.DefaultLbl
	}
	body.WriteByte('\n')
	body.WriteString(m.theme.FilterBadge.Render(fmt.Sprintf("-%d [%s]", selected.StepsBack, selected.Origin)))
	body.WriteByte(' ')
	body.WriteString(m.theme.RowNormal.Render(truncate(selLabel, max(14, innerW/2))))
	body.WriteString("  →  ")
	body.WriteString(m.theme.Soon.Render(m.formatDiaryDiff(selected.Diff)))

	return m.renderOverlayFrame(boxW, header, body.String())
}
