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
	remarks := m.diary.FilterRemarks(m.periodFilter, m.searchQuery)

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
	remarks := m.diary.FilterRemarks(m.periodFilter, m.searchQuery)
	pMode := m.diary.Settings.PeriodMode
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
	b.WriteString(m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.RemarksHeaderFmt, m.tr.PeriodLabel(m.periodFilter, pMode), activeCnt, len(remarks)), innerW)))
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
			m.theme.Cell(5, sel, textAccent).Render(m.tr.PeriodShort(r.Period, pMode)),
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

	selected := remarks[m.remarksCursor]
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(m.tr.RemarksDetailLabel))
	b.WriteByte('\n')
	detailHeader := fmt.Sprintf("[!] %s • %s (%s)", selected.Subject, selected.Date.Format("2006-01-02"), m.tr.PeriodShort(selected.Period, pMode))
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

// ── 2. Import Diff Preview Modal (JSON / Portal CSV + Deduplication) ─────────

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

	case "space", " ":
		if m.pendingImport != nil && m.pendingImport.Kind == storage.ImportKindCSV {
			m.pendingImport.SkipDuplicates = !m.pendingImport.SkipDuplicates
		}
		return m, nil

	case "enter":
		if m.pendingImport == nil {
			m.mode = modeNormal
			return m, nil
		}
		p := m.pendingImport

		if p.Kind == storage.ImportKindCSV {
			m.pendingImport = nil
			grades := p.EffectiveGrades()
			remarks := p.EffectiveRemarks()
			total := len(grades) + len(remarks)
			skippedDups := 0
			if p.SkipDuplicates {
				skippedDups = p.DuplicateCount
			}

			var msgText string
			switch {
			case skippedDups > 0:
				msgText = fmt.Sprintf(m.tr.StatusCSVImportDups, total, skippedDups, p.SkippedRows)
			case p.SkippedRows > 0:
				msgText = fmt.Sprintf(m.tr.StatusCSVImportSkip, total, p.SkippedRows)
			default:
				msgText = fmt.Sprintf(m.tr.StatusCSVImported, total)
			}

			m.commitMutation(func() {
				for _, g := range grades {
					m.diary.AddGradeWithCategory(g.Subject, g.Value, g.Weight, g.Period, g.Category, g.Comment, g.Date, g.Draft)
				}
				for _, r := range remarks {
					id := m.diary.AddRemark(r.Subject, r.Period, r.Text, r.Date)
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
	boxW := m.boxWidth(86)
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
		grades := p.EffectiveGrades()
		remarks := p.EffectiveRemarks()

		b.WriteString("  • ")
		b.WriteString(m.theme.QuarterBadge.Render(fmt.Sprintf(m.tr.ImportPreviewPortal, m.tr.PortalProfileLabel(p.PortalProfile))))
		b.WriteByte('\n')

		b.WriteString("  • ")
		b.WriteString(m.theme.StatusOK.Render(fmt.Sprintf(m.tr.ImportPreviewGrades, len(grades))))
		b.WriteByte('\n')

		if len(remarks) > 0 {
			b.WriteString("  • ")
			b.WriteString(m.theme.Urgent.Render(fmt.Sprintf(m.tr.ImportPreviewRemarks, len(remarks))))
			b.WriteByte('\n')
		}

		if p.DuplicateCount > 0 {
			dupState := m.tr.ImportPreviewSkipOff
			dupStyle := m.theme.Urgent
			if p.SkipDuplicates {
				dupState = m.tr.ImportPreviewSkipOn
				dupStyle = m.theme.Soon
			}
			b.WriteString("  • ")
			b.WriteString(dupStyle.Render(truncate(fmt.Sprintf(m.tr.ImportPreviewDupsFmt, p.DuplicateCount, dupState), max(12, innerW-4))))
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

// ── 3. Period Snapshots (Archive) Modal ──────────────────────────────────────

func (m Model) openSnapshotsModal() (tea.Model, tea.Cmd) {
	pCount := m.diary.Settings.PeriodCount()
	if m.periodFilter >= 1 && m.periodFilter <= pCount {
		m.snapshotCursor = m.periodFilter - 1
	} else {
		m.snapshotCursor = max(0, min(pCount-1, domain.DefaultPeriod(m.now(), m.diary.Settings.PeriodMode)-1))
	}
	m.mode = modeSnapshots
	return m, nil
}

func (m Model) updateSnapshots(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	now := m.now()
	pCount := m.diary.Settings.PeriodCount()
	pMode := m.diary.Settings.PeriodMode

	switch msg.String() {
	case "esc", "q", "Z":
		m.mode = modeNormal

	case "up", "k":
		if m.snapshotCursor > 0 {
			m.snapshotCursor--
		}

	case "down", "j":
		if m.snapshotCursor < pCount-1 {
			m.snapshotCursor++
		}

	case "enter":
		p := m.snapshotCursor + 1
		pLabel := m.tr.PeriodLabel(p, pMode)
		if len(m.cachedSubjectStatsFor(p, "", false, now)) == 0 {
			m.setStatus(fmt.Sprintf(m.tr.StatusPeriodNoData, pLabel), true)
			return m, nil
		}
		m.commitMutation(func() {
			_, _ = m.diary.FreezePeriod(p, now)
		}, fmt.Sprintf(m.tr.StatusPeriodFrozen, pLabel))

	case "d", "delete":
		p := m.snapshotCursor + 1
		if _, ok := m.diary.GetPeriodSnapshot(p); ok {
			pLabel := m.tr.PeriodLabel(p, pMode)
			m.commitMutation(func() {
				m.diary.UnfreezePeriod(p)
			}, fmt.Sprintf(m.tr.StatusPeriodUnfroz, pLabel))
		}
	}
	return m, nil
}

func (m Model) renderSnapshots() string {
	now := m.now()
	pCount := m.diary.Settings.PeriodCount()
	pMode := m.diary.Settings.PeriodMode
	scale := m.diary.Settings.GradingScale

	boxW := m.boxWidth(86)
	innerW := max(20, boxW-6)

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(fmt.Sprintf("%s • %s", m.tr.ModalSnapshots, m.diary.ActiveYear())))
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(truncate(m.tr.SnapshotsHeader, innerW)))
	b.WriteString("\n\n")

	if m.snapshotCursor >= pCount {
		m.snapshotCursor = pCount - 1
	}

	for i := range pCount {
		p := i + 1
		sel := i == m.snapshotCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}

		var info string
		var accent lipgloss.Style
		if snap, ok := m.diary.GetPeriodSnapshot(p); ok {
			info = fmt.Sprintf(m.tr.SnapshotFrozenFmt, domain.FormatAverage(snap.OverallAvg, scale), len(snap.Subjects), snap.FrozenAt.Format("2006-01-02 15:04"))
			accent = m.theme.StatusOK
		} else if stats := m.cachedSubjectStatsFor(p, "", false, now); len(stats) > 0 {
			avg := m.cache.OverallAverage(m.diary, p, false)
			info = fmt.Sprintf(m.tr.SnapshotLiveFmt, domain.FormatAverage(avg, scale), len(stats))
			accent = m.theme.RowNormal
		} else {
			info = m.tr.SnapshotEmptyPeriod
			accent = m.theme.Muted
		}

		pLabel := m.tr.PeriodLabel(p, pMode)
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(14, sel, nil).Render(truncate(pLabel, 13)),
			m.theme.Cell(max(16, innerW-16), sel, &accent).Render(truncate(info, max(14, innerW-18))),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	return m.theme.Modal.Width(boxW).Render(strings.TrimRight(b.String(), "\n"))
}
