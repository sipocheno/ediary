package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/storage"
)

// ── 1. Remarks (!) Viewer Modal ──────────────────────────────────────────────

func (m Model) remarksMaxRows() int {
	return max(4, min(8, m.height-22))
}

func (m Model) openRemarksModal() (tea.Model, tea.Cmd) {
	m.remarksCursor = 0
	m.mode = modeRemarks
	return m, nil
}

func (m Model) updateRemarks(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	remarks := m.diary.FilterRemarks(m.quarterFilter, m.searchQuery)

	switch msg.String() {
	case "esc", "q", "M":
		m.mode = modeNormal

	case "up", "k":
		if m.remarksCursor > 0 {
			m.remarksCursor--
		}

	case "down", "j":
		if m.remarksCursor < len(remarks)-1 {
			m.remarksCursor++
		}

	case "space", " ":
		if len(remarks) > 0 && m.remarksCursor < len(remarks) {
			id := remarks[m.remarksCursor].ID
			m.commitMutation(func() {
				m.diary.ToggleRemarkResolvedByID(id)
			}, m.tr.StatusRemarkResolved)
			m.selectRemarkByID(id)
		}

	case "a":
		return m.openRemarkModal()

	case "r":
		if len(remarks) > 0 && m.remarksCursor < len(remarks) {
			r := remarks[m.remarksCursor]
			return m.openRemarkEditModal(&r)
		}

	case "d", "delete":
		if len(remarks) > 0 && m.remarksCursor < len(remarks) {
			id := remarks[m.remarksCursor].ID
			m.commitMutation(func() {
				m.diary.DeleteRemarkByID(id)
			}, m.tr.StatusRemarkDeleted)
		}

	case "y":
		if len(remarks) > 0 && m.remarksCursor < len(remarks) {
			r := remarks[m.remarksCursor]
			text := fmt.Sprintf("[%s] [!] %s: %s", r.Date.Format("2006-01-02"), r.Subject, r.Text)
			return m, m.yankText(r.Subject, text)
		}
	}
	return m, nil
}

func (m Model) renderRemarks() string {
	remarks := m.diary.FilterRemarks(m.quarterFilter, m.searchQuery)
	activeCnt := 0
	for _, r := range remarks {
		if !r.Resolved {
			activeCnt++
		}
	}

	boxW := m.boxWidth(86)
	innerW := max(20, boxW-6)

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(m.tr.ModalRemarks))
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.RemarksHeaderFmt, m.tr.QuarterLabel(m.quarterFilter), activeCnt, len(remarks)), innerW)))
	b.WriteString("\n\n")

	if len(remarks) == 0 {
		b.WriteString(m.theme.StatusOK.Render(m.tr.RemarksEmpty))
		return m.theme.Modal.Width(boxW).Render(b.String())
	}

	if m.remarksCursor >= len(remarks) {
		m.remarksCursor = len(remarks) - 1
	}

	start, end := visibleWindow(len(remarks), m.remarksCursor, m.remarksMaxRows())

	subjW := 16
	textW := max(10, innerW-2-11-5-4-subjW)

	for i := start; i < end; i++ {
		r := remarks[i]
		sel := i == m.remarksCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		mark := "[!]"
		markStyle := m.theme.Urgent
		var textAccent *lipgloss.Style
		if r.Resolved {
			mark = "[✓]"
			markStyle = m.theme.StatusOK
			if !sel {
				st := m.theme.Muted
				textAccent = &st
			}
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, textAccent).Render(prefix),
			m.theme.Cell(4, sel, &markStyle).Render(mark),
			m.theme.Cell(11, sel, textAccent).Render(r.Date.Format("2006-01-02")),
			m.theme.Cell(5, sel, textAccent).Render(fmt.Sprintf(m.tr.QuarterShortFmt, r.Quarter)),
			m.theme.Cell(subjW, sel, textAccent).Render(truncate(r.Subject, subjW-2)),
			m.theme.Cell(textW, sel, textAccent).Render(truncate(r.Text, max(6, textW-2))),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	if end < len(remarks) || start > 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ShowingRange, start+1, end, len(remarks))))
		b.WriteByte('\n')
	}

	// Full wrapped text of the currently highlighted remark.
	selected := remarks[m.remarksCursor]
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(m.tr.RemarksDetailLabel))
	b.WriteByte('\n')
	detailHeader := fmt.Sprintf("[!] %s • %s (%s)", selected.Subject, selected.Date.Format("2006-01-02"), fmt.Sprintf(m.tr.QuarterShortFmt, selected.Quarter))
	if selected.Resolved {
		detailHeader += " " + m.tr.RemarkResolvedTag
		b.WriteString(m.theme.StatusOK.Render(detailHeader))
	} else {
		b.WriteString(m.theme.Urgent.Render(detailHeader))
	}
	b.WriteByte('\n')
	b.WriteString(lipgloss.NewStyle().Width(innerW).Render(m.theme.RowNormal.Render(selected.Text)))

	return m.theme.Modal.Width(boxW).Render(strings.TrimRight(b.String(), "\n"))
}

// ── 2. Import Diff Preview Modal (JSON / CSV) ────────────────────────────────

func (m Model) openImportPreviewModal(preview *storage.ImportPreview) (tea.Model, tea.Cmd) {
	m.pendingImport = preview
	m.mode = modeImportPreview
	return m, nil
}

func (m Model) updateImportPreview(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.pendingImport = nil
		m.mode = modeNormal
		m.setStatus(m.tr.StatusCanceled, false)
		return m, nil

	case "enter":
		if m.pendingImport == nil {
			m.mode = modeNormal
			return m, nil
		}
		p := m.pendingImport

		if p.Kind == storage.ImportKindCSV {
			m.pendingImport = nil
			total := len(p.CSVGrades) + len(p.CSVRemarks)
			msgText := fmt.Sprintf(m.tr.StatusCSVImported, total)
			if p.SkippedRows > 0 {
				msgText = fmt.Sprintf(m.tr.StatusCSVImportSkip, total, p.SkippedRows)
			}
			m.commitMutation(func() {
				for _, g := range p.CSVGrades {
					m.diary.AddGradeWithCategory(g.Subject, g.Value, g.Weight, g.Quarter, g.Category, g.Comment, g.Date, g.Draft)
				}
				for _, r := range p.CSVRemarks {
					id := m.diary.AddRemark(r.Subject, r.Quarter, r.Text, r.Date)
					if r.Resolved {
						m.diary.ToggleRemarkResolvedByID(id)
					}
				}
			}, msgText)
			m.mode = modeNormal
			return m, nil
		}

		// JSON full diary replacement: require an on-disk safety backup before overwriting.
		if _, err := m.store.Backup(); err != nil {
			m.setStatus(fmt.Sprintf(m.tr.StatusImportBackupErr, err), true)
			return m, nil
		}
		m.pendingImport = nil
		m.history.PushLabeled(m.diary, m.tr.StatusImported)
		m.diary = p.ImportedDiary
		m.syncPreferences()
		m.clampCursors()
		m.saveAndNotify(m.tr.StatusImported)
		m.mode = modeNormal
		return m, nil
	}
	return m, nil
}

func (m Model) renderImportPreview() string {
	p := m.pendingImport
	if p == nil {
		return ""
	}
	boxW := m.boxWidth(84)
	innerW := max(20, boxW-6)

	kindLabel := m.tr.ImportPreviewKindJSON
	if p.Kind == storage.ImportKindCSV {
		kindLabel = m.tr.ImportPreviewKindCSV
	}

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(m.tr.ModalImportPreview))
	b.WriteString("\n\n")
	b.WriteString(m.theme.RowNormal.Render(truncate(fmt.Sprintf(m.tr.ImportPreviewFileFmt, p.Path, kindLabel), innerW)))
	b.WriteString("\n\n")

	if p.Kind == storage.ImportKindCSV {
		b.WriteString("  • ")
		b.WriteString(m.theme.StatusOK.Render(fmt.Sprintf(m.tr.ImportPreviewGrades, p.GradesToAdd)))
		b.WriteByte('\n')
		if p.RemarksToAdd > 0 {
			b.WriteString("  • ")
			b.WriteString(m.theme.Urgent.Render(fmt.Sprintf(m.tr.ImportPreviewRemarks, p.RemarksToAdd)))
			b.WriteByte('\n')
		}
		if p.SkippedRows > 0 {
			b.WriteString("  • ")
			b.WriteString(m.theme.Soon.Render(fmt.Sprintf(m.tr.ImportPreviewSkipped, p.SkippedRows)))
			b.WriteByte('\n')
		}
	} else {
		b.WriteString("  • ")
		b.WriteString(m.theme.Soon.Render(m.formatDiaryDiff(p.Diff)))
		b.WriteByte('\n')
		if p.ThresholdsChanged {
			b.WriteString("  • ")
			b.WriteString(m.theme.Urgent.Render(fmt.Sprintf(
				m.tr.ImportPreviewThresh,
				p.OldThresholds[0], p.OldThresholds[1], p.OldThresholds[2],
				p.NewThresholds[0], p.NewThresholds[1], p.NewThresholds[2],
			)))
			b.WriteByte('\n')
		}
	}

	newSubjText := m.tr.ImportPreviewNoNew
	if len(p.NewSubjects) > 0 {
		newSubjText = strings.Join(p.NewSubjects, ", ")
	}
	b.WriteString("  • ")
	b.WriteString(m.theme.RowNormal.Render(truncate(fmt.Sprintf(m.tr.ImportPreviewNewSubj, newSubjText), max(12, innerW-4))))
	b.WriteString("\n\n")
	b.WriteString(m.theme.Muted.Render(truncate(m.tr.ImportPreviewConfirm, innerW)))

	return m.theme.Modal.Width(boxW).Render(strings.TrimRight(b.String(), "\n"))
}

// ── 3. Quarter Snapshots (Archive) Modal ─────────────────────────────────────

func (m Model) openSnapshotsModal() (tea.Model, tea.Cmd) {
	if m.quarterFilter >= 1 && m.quarterFilter <= 4 {
		m.snapshotCursor = m.quarterFilter - 1
	} else {
		m.snapshotCursor = max(0, min(3, domain.DefaultQuarter(m.now())-1))
	}
	m.mode = modeSnapshots
	return m, nil
}

func (m Model) updateSnapshots(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	now := m.now()
	switch msg.String() {
	case "esc", "q", "Z":
		m.mode = modeNormal

	case "up", "k":
		if m.snapshotCursor > 0 {
			m.snapshotCursor--
		}

	case "down", "j":
		if m.snapshotCursor < 3 {
			m.snapshotCursor++
		}

	case "enter":
		q := m.snapshotCursor + 1
		if len(m.cachedSubjectStatsFor(q, "", false, now)) == 0 {
			m.setStatus(fmt.Sprintf(m.tr.StatusQuarterNoData, q), true)
			return m, nil
		}
		m.commitMutation(func() {
			_, _ = m.diary.FreezeQuarter(q, now)
		}, fmt.Sprintf(m.tr.StatusQuarterFrozen, q))

	case "d", "delete":
		q := m.snapshotCursor + 1
		if _, ok := m.diary.GetQuarterSnapshot(q); ok {
			m.commitMutation(func() {
				m.diary.UnfreezeQuarter(q)
			}, fmt.Sprintf(m.tr.StatusQuarterUnfroz, q))
		}
	}
	return m, nil
}

func (m Model) renderSnapshots() string {
	now := m.now()
	boxW := m.boxWidth(86)
	innerW := max(20, boxW-6)

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(m.tr.ModalSnapshots))
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(truncate(m.tr.SnapshotsHeader, innerW)))
	b.WriteString("\n\n")

	for i := range 4 {
		q := i + 1
		sel := i == m.snapshotCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}

		var info string
		var accent lipgloss.Style
		if snap, ok := m.diary.GetQuarterSnapshot(q); ok {
			info = fmt.Sprintf(m.tr.SnapshotFrozenFmt, snap.OverallAvg, len(snap.Subjects), snap.FrozenAt.Format("2006-01-02 15:04"))
			accent = m.theme.StatusOK
		} else if stats := m.cachedSubjectStatsFor(q, "", false, now); len(stats) > 0 {
			avg := m.cache.OverallAverage(m.diary, q, false)
			info = fmt.Sprintf(m.tr.SnapshotLiveFmt, avg, len(stats))
			accent = m.theme.RowNormal
		} else {
			info = m.tr.SnapshotEmptyQuarter
			accent = m.theme.Muted
		}

		qLabel := m.tr.QuarterLabel(q)
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(14, sel, nil).Render(qLabel),
			m.theme.Cell(max(16, innerW-16), sel, &accent).Render(truncate(info, max(14, innerW-18))),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	return m.theme.Modal.Width(boxW).Render(strings.TrimRight(b.String(), "\n"))
}
