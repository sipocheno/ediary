package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/storage"
)

// ── 1. Remarks (!) Viewer Overlay ────────────────────────────────────────────

type remarksOverlay struct {
	cursor int
}

func (m *Model) openRemarksOverlay(selectID int) tea.Cmd {
	ov := &remarksOverlay{}
	if selectID > 0 {
		for i, r := range m.diary.FilterRemarks(m.periodFilter, m.filters.searchQuery) {
			if r.ID == selectID {
				ov.cursor = i
				break
			}
		}
	}
	m.openOverlay(ov)
	return nil
}

func (o *remarksOverlay) maxRows(m Model) int {
	return max(4, min(8, m.height-22))
}

func (o *remarksOverlay) headerBlock(m Model, remarks []domain.Remark, innerW int) string {
	activeCnt := 0
	for _, r := range remarks {
		if !r.Resolved {
			activeCnt++
		}
	}
	sub := fmt.Sprintf(m.tr.Grades.RemarksHeaderFmt, m.tr.PeriodLabel(m.periodFilter, m.diary.ActiveYearConfig().PeriodMode), activeCnt, len(remarks))
	return m.theme.SectionTitle.Render(truncate(m.tr.Grades.ModalRemarks, innerW)) + "\n" +
		m.theme.Muted.Render(truncate(sub, innerW))
}

func (o *remarksOverlay) firstRowY(m Model, remarks []domain.Remark) int {
	innerW := max(20, m.boxWidth(86)-6)
	return m.overlayBodyStartY(o.headerBlock(m, remarks, innerW))
}

func (o *remarksOverlay) selectID(m Model, id int) {
	remarks := m.diary.FilterRemarks(m.periodFilter, m.filters.searchQuery)
	for i, r := range remarks {
		if r.ID == id {
			o.cursor = i
			return
		}
	}
	if len(remarks) == 0 {
		o.cursor = 0
	} else if o.cursor >= len(remarks) {
		o.cursor = len(remarks) - 1
	}
}

func (o *remarksOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	remarks := m.diary.FilterRemarks(m.periodFilter, m.filters.searchQuery)
	if len(remarks) > 0 && o.cursor >= len(remarks) {
		o.cursor = len(remarks) - 1
	}

	switch msg.String() {
	case "esc", "q", "M":
		m.closeOverlay()

	case "up", "k":
		if o.cursor > 0 {
			o.cursor--
		}
	case "C":
		if len(remarks) > 0 {
			return m.openReviewCardFormFromRemark(remarks[o.cursor], true)
		}

	case "down", "j":
		if o.cursor < len(remarks)-1 {
			o.cursor++
		}

	case "space", " ":
		if len(remarks) > 0 {
			id := remarks[o.cursor].ID
			if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.ToggleRemarkResolvedByID(id, m.now()) {
					return "", errRecordNotFound
				}
				return m.tr.Grades.StatusRemarkRes, nil
			}) {
				o.selectID(*m, id)
			} else {
				o.selectID(*m, 0)
			}
		}

	case "a":
		return m.openRemarkForm(nil, true)

	case "r":
		if len(remarks) > 0 {
			r := remarks[o.cursor]
			return m.openRemarkForm(&r, true)
		}

	case "d", "delete":
		if len(remarks) > 0 {
			id := remarks[o.cursor].ID
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.DeleteRemarkByID(id, m.now()) {
					return "", errRecordNotFound
				}
				return m.tr.Grades.StatusRemarkDeleted, nil
			})
			o.selectID(*m, 0)
		}

	case "y":
		if len(remarks) > 0 {
			r := remarks[o.cursor]
			text := fmt.Sprintf("[%s] [!] %s: %s", r.Date.Format("2006-01-02"), r.Subject, r.Text)
			return m.yankText(r.Subject, text)
		}
	}
	return nil
}

func (o *remarksOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *remarksOverlay) SyncTheme(*Model)                  {}
func (o *remarksOverlay) Footer(m Model) string             { return m.tr.Footers.Remarks }

func (o *remarksOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	remarks := m.diary.FilterRemarks(m.periodFilter, m.filters.searchQuery)
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < len(remarks)-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *remarksOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft && msg.Button != tea.MouseRight {
		return nil
	}
	remarks := m.diary.FilterRemarks(m.periodFilter, m.filters.searchQuery)
	start, end := visibleWindow(len(remarks), o.cursor, o.maxRows(*m))
	relRow := msg.Y - o.firstRowY(*m, remarks)
	if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
		alreadySel := o.cursor == idx
		o.cursor = idx
		if alreadySel || msg.Button == tea.MouseRight {
			id := remarks[idx].ID
			if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.ToggleRemarkResolvedByID(id, m.now()) {
					return "", errRecordNotFound
				}
				return m.tr.Grades.StatusRemarkRes, nil
			}) {
				o.selectID(*m, id)
			} else {
				o.selectID(*m, 0)
			}
		}
	}
	return nil
}

func (o *remarksOverlay) View(m Model) string {
	remarks := m.diary.FilterRemarks(m.periodFilter, m.filters.searchQuery)
	pMode := m.diary.ActiveYearConfig().PeriodMode

	boxW := m.boxWidth(86)
	innerW := max(20, boxW-6)
	header := o.headerBlock(m, remarks, innerW)

	if len(remarks) == 0 {
		return m.renderOverlayFrame(boxW, header, m.theme.StatusOK.Render(truncate(m.tr.Grades.RemarksEmpty, innerW)))
	}

	cur := max(0, min(len(remarks)-1, o.cursor))
	start, end := visibleWindow(len(remarks), cur, o.maxRows(m))

	subjW := min(16, max(10, innerW/4))
	textW := max(10, innerW-2-11-5-4-subjW)

	var body strings.Builder
	for i := start; i < end; i++ {
		r := remarks[i]
		sel := i == cur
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
			m.theme.Cell(subjW, sel, textAccent).Render(truncate(r.Subject, max(4, subjW-2))),
			m.theme.Cell(textW, sel, textAccent).Render(truncate(r.Text, max(6, textW-2))),
		)
		body.WriteString(row)
		body.WriteByte('\n')
	}

	if end < len(remarks) || start > 0 {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(remarks))))
		body.WriteByte('\n')
	}

	selected := remarks[cur]
	body.WriteByte('\n')
	body.WriteString(m.theme.Muted.Render(m.tr.Grades.RemarksDetailLabel))
	body.WriteByte('\n')
	detailHeader := fmt.Sprintf("[!] %s • %s (%s)", selected.Subject, selected.Date.Format("2006-01-02"), m.tr.PeriodShort(selected.Period, pMode))
	if selected.Resolved {
		detailHeader += " " + m.tr.Grades.RemarkResolvedTag
		body.WriteString(m.theme.StatusOK.Render(truncate(detailHeader, innerW)))
	} else {
		body.WriteString(m.theme.Urgent.Render(truncate(detailHeader, innerW)))
	}
	body.WriteByte('\n')
	body.WriteString(lipgloss.NewStyle().Width(innerW).Render(m.theme.RowNormal.Render(selected.Text)))

	return m.renderOverlayFrame(boxW, header, body.String())
}

// ── 2. Import Diff Preview Overlay (JSON / Portal CSV / iCalendar ICS) ───────

type importPreviewOverlay struct {
	preview *storage.ImportPreview
}

func (m *Model) openImportPreviewOverlay(preview *storage.ImportPreview) {
	m.openOverlay(&importPreviewOverlay{preview: preview})
}

func (o *importPreviewOverlay) applyJSONReplacement(m *Model, p *storage.ImportPreview) tea.Cmd {
	if m.store != nil && m.store.Path() != ":memory:" && storage.FileExists(m.store.Path()) {
		if _, err := m.store.Backup(); err != nil {
			m.setStatus(fmt.Sprintf(m.tr.Import.StatusBackupErr, err), true)
			return nil
		}
	}
	// Bug #31 fix: commit JSON import atomically via commitUpdate while preserving any active Pomodoro timer.
	if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
		cp := p.ImportedDiary.Clone()
		if m.focus.hasActiveTimer() {
			cp.ActiveTimer = m.buildTimerState()
		}
		*d = *cp
		return m.tr.Import.StatusImported, nil
	}) {
		m.overrideLanguage = false
		m.viewYear = m.diary.OperationalYear()
		m.diary.SetViewYear(m.viewYear)
		m.clearSelections()
		m.syncPreferences()
		m.clampCursors()
		m.closeOverlay()
	}
	return nil
}

func (o *importPreviewOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc", "q":
		m.closeOverlay()
		m.setStatus(m.tr.Status.Canceled, false)
		return nil

	case "space", " ":
		if o.preview != nil && o.preview.Kind == storage.ImportKindCSV {
			o.preview.SkipDuplicates = !o.preview.SkipDuplicates
		}
		return nil

	case "enter":
		p := o.preview
		if p == nil {
			m.closeOverlay()
			return nil
		}

		if p.Kind == storage.ImportKindICS {
			now := m.now()
			if len(p.ICSLessons) == 0 && len(p.ICSBells) == 0 && len(p.ICSExams) == 0 && len(p.ICSHW) == 0 {
				m.setStatus(m.tr.Import.StatusICSNone, false)
				m.closeOverlay()
				return nil
			}
			msgText := fmt.Sprintf(m.tr.Import.StatusICSFmt, len(p.ICSLessons), len(p.ICSBells), len(p.ICSExams), len(p.ICSHW))
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				for _, l := range p.ICSLessons {
					d.AddLesson(domain.LessonInput{
						Day:        l.Day,
						StartTime:  l.StartTime,
						Subject:    l.Subject,
						Room:       l.Room,
						WeekParity: l.WeekParity,
					}, now)
				}
				for _, bs := range p.ICSBells {
					d.UpsertBellSlot(bs.LessonNumber, bs.StartTime, bs.EndTime, now)
				}
				for _, ex := range p.ICSExams {
					d.AddExam(domain.ExamInput{
						Subject: ex.Subject,
						Title:   ex.Title,
						Kind:    ex.Kind,
						Date:    ex.Date,
						Room:    ex.Room,
						Notes:   ex.Notes,
					}, now)
				}
				for _, h := range p.ICSHW {
					hwID := d.AddHomework(domain.HomeworkInput{
						Subject:    h.Subject,
						Task:       h.Task,
						DueDate:    h.DueDate,
						Priority:   h.Priority,
						Recurrence: h.Recurrence,
					}, now)
					for _, st := range h.Subtasks {
						if subID, ok := d.AddSubtask(hwID, st.Title, now); ok && st.Done {
							d.ToggleSubtask(hwID, subID, now)
						}
					}
				}
				return msgText, nil
			})
			m.closeOverlay()
			return nil
		}

		if p.Kind == storage.ImportKindCSV {
			now := m.now()
			grades := p.EffectiveGrades()
			remarks := p.EffectiveRemarks()
			total := len(grades) + len(remarks)
			skippedDups := 0
			if p.SkipDuplicates {
				skippedDups = p.DuplicateCount
			}
			if total == 0 {
				m.setStatus(fmt.Sprintf(m.tr.Import.StatusCSVNoNew, skippedDups, p.SkippedRows), false)
				m.closeOverlay()
				return nil
			}
			msgText := fmt.Sprintf(m.tr.Import.StatusCSVFmt, total, skippedDups, p.SkippedRows)

			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				for _, g := range grades {
					d.AddGrade(domain.GradeInput{
						Subject: g.Subject, Value100: g.Value100, Weight: g.Weight,
						Period: g.Period, Category: g.Category, Comment: g.Comment,
						Date: g.Date, Draft: g.Draft,
					}, now)
				}
				for _, r := range remarks {
					d.AddRemark(domain.RemarkInput{
						Subject: r.Subject, Period: r.Period, Text: r.Text,
						Resolved: r.Resolved, Date: r.Date,
					}, now)
				}
				return msgText, nil
			})
			m.closeOverlay()
			return nil
		}

		// JSON full diary replacement.
		return o.applyJSONReplacement(m, p)
	}
	return nil
}

func (o *importPreviewOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd             { return nil }
func (o *importPreviewOverlay) HandleClick(*Model, tea.MouseClickMsg) tea.Cmd { return nil }
func (o *importPreviewOverlay) HandleWheel(*Model, tea.MouseWheelMsg) tea.Cmd { return nil }
func (o *importPreviewOverlay) SyncTheme(*Model)                              {}

func (o *importPreviewOverlay) Footer(m Model) string {
	if o.preview != nil && o.preview.Kind == storage.ImportKindCSV {
		return m.tr.Import.FooterCSV
	}
	return m.tr.Import.FooterPreview
}

func (o *importPreviewOverlay) View(m Model) string {
	p := o.preview
	if p == nil {
		return ""
	}
	boxW := m.boxWidth(86)
	innerW := max(20, boxW-6)

	kindLabel := m.tr.Import.KindJSON
	switch p.Kind {
	case storage.ImportKindCSV:
		kindLabel = m.tr.Import.KindCSV
	case storage.ImportKindICS:
		kindLabel = m.tr.Import.KindICS
	}
	header := m.theme.SectionTitle.Render(truncate(m.tr.Import.ModalPreview, innerW)) + "\n" +
		m.theme.RowNormal.Render(truncate(fmt.Sprintf(m.tr.Import.FileFmt, p.Path, kindLabel), innerW))

	var body strings.Builder
	switch p.Kind {
	case storage.ImportKindICS:
		body.WriteString("  • ")
		body.WriteString(m.theme.StatusOK.Render(truncate(fmt.Sprintf(m.tr.Import.ICSLessonsFmt, len(p.ICSLessons), p.ICSLessonDups), max(12, innerW-4))))
		body.WriteByte('\n')
		if len(p.ICSBells) > 0 {
			body.WriteString("  • ")
			body.WriteString(m.theme.PeriodBadge.Render(fmt.Sprintf(m.tr.Import.ICSBellsFmt, len(p.ICSBells))))
			body.WriteByte('\n')
		}
		if len(p.ICSExams) > 0 {
			body.WriteString("  • ")
			body.WriteString(m.theme.Soon.Render(fmt.Sprintf(m.tr.Import.ICSExamsFmt, len(p.ICSExams))))
			body.WriteByte('\n')
		}
		if len(p.ICSHW) > 0 {
			body.WriteString("  • ")
			body.WriteString(m.theme.TierStyle(2).Render(fmt.Sprintf(m.tr.Import.ICSHWFmt, len(p.ICSHW))))
			body.WriteByte('\n')
		}
		if p.SkippedRows > 0 {
			body.WriteString("  • ")
			body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Import.Skipped, p.SkippedRows)))
			body.WriteByte('\n')
		}

	case storage.ImportKindCSV:
		grades := p.EffectiveGrades()
		remarks := p.EffectiveRemarks()

		body.WriteString("  • ")
		body.WriteString(m.theme.PeriodBadge.Render(truncate(fmt.Sprintf(m.tr.Import.Portal, m.tr.PortalProfileLabel(p.PortalProfile)), max(12, innerW-4))))
		body.WriteByte('\n')

		if p.Encoding != "" {
			body.WriteString("  • ")
			body.WriteString(m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.Import.EncodingFmt, p.Encoding), max(12, innerW-4))))
			body.WriteByte('\n')
		}

		body.WriteString("  • ")
		body.WriteString(m.theme.StatusOK.Render(fmt.Sprintf(m.tr.Import.Grades, len(grades))))
		body.WriteByte('\n')

		if len(remarks) > 0 {
			body.WriteString("  • ")
			body.WriteString(m.theme.Urgent.Render(fmt.Sprintf(m.tr.Import.Remarks, len(remarks))))
			body.WriteByte('\n')
		}

		if p.DuplicateCount > 0 {
			dupState := m.tr.Import.SkipOff
			dupStyle := m.theme.Urgent
			if p.SkipDuplicates {
				dupState = m.tr.Import.SkipOn
				dupStyle = m.theme.Soon
			}
			body.WriteString("  • ")
			body.WriteString(dupStyle.Render(truncate(fmt.Sprintf(m.tr.Import.DupsFmt, p.DuplicateCount, dupState), max(12, innerW-4))))
			body.WriteByte('\n')
		}

		if p.SkippedRows > 0 {
			body.WriteString("  • ")
			body.WriteString(m.theme.Soon.Render(fmt.Sprintf(m.tr.Import.Skipped, p.SkippedRows)))
			body.WriteByte('\n')
		}

	default:
		body.WriteString("  • ")
		body.WriteString(m.theme.Soon.Render(truncate(m.formatDiaryDiff(p.Diff), max(12, innerW-4))))
		body.WriteByte('\n')
		if p.ThresholdsChanged {
			body.WriteString("  • ")
			body.WriteString(m.theme.Urgent.Render(truncate(fmt.Sprintf(
				m.tr.Import.Thresh,
				p.OldThresholds[0], p.OldThresholds[1], p.OldThresholds[2],
				p.NewThresholds[0], p.NewThresholds[1], p.NewThresholds[2],
			), max(12, innerW-4))))
			body.WriteByte('\n')
		}
	}

	newSubjText := m.tr.Import.NoNew
	if len(p.NewSubjects) > 0 {
		newSubjText = strings.Join(p.NewSubjects, ", ")
	}
	body.WriteString("  • ")
	body.WriteString(m.theme.RowNormal.Render(truncate(fmt.Sprintf(m.tr.Import.NewSubj, newSubjText), max(12, innerW-4))))
	body.WriteString("\n\n")
	body.WriteString(m.theme.Muted.Render(truncate(m.tr.Import.Confirm, innerW)))

	return m.renderOverlayFrame(boxW, header, body.String())
}

// ── 3. Period Snapshots (Archive) Overlay ────────────────────────────────────

type snapshotsOverlay struct {
	cursor int
}

func (m *Model) openSnapshotsOverlay() tea.Cmd {
	yc := m.diary.ActiveYearConfig()
	pCount := yc.PeriodCount()
	cur := max(0, min(pCount-1, m.diary.PeriodForDate(m.diary.ActiveYear(), m.now())-1))
	if m.periodFilter >= 1 && m.periodFilter <= pCount {
		cur = m.periodFilter - 1
	}
	m.openOverlay(&snapshotsOverlay{cursor: cur})
	return nil
}

func (o *snapshotsOverlay) headerBlock(m Model, innerW int) string {
	return m.theme.SectionTitle.Render(truncate(fmt.Sprintf("%s • %s", m.tr.Periods.ModalSnapshots, m.diary.ActiveYear()), innerW)) + "\n" +
		m.theme.Muted.Render(truncate(m.tr.Periods.SnapshotsHeader, innerW))
}

func (o *snapshotsOverlay) firstRowY(m Model) int {
	innerW := max(20, m.boxWidth(86)-6)
	return m.overlayBodyStartY(o.headerBlock(m, innerW))
}

func (o *snapshotsOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	now := m.now()
	yc := m.diary.ActiveYearConfig()
	pCount := yc.PeriodCount()
	pMode := yc.PeriodMode
	if o.cursor >= pCount {
		o.cursor = max(0, pCount-1)
	}

	switch msg.String() {
	case "esc", "q", "Z":
		m.closeOverlay()

	case "up", "k":
		if o.cursor > 0 {
			o.cursor--
		}

	case "down", "j":
		if o.cursor < pCount-1 {
			o.cursor++
		}

	case "enter":
		p := o.cursor + 1
		pLabel := m.tr.PeriodLabel(p, pMode)
		var noData bool
		if !m.commitUpdate(true, func(d *domain.Diary) (string, error) {
			if _, ok := d.FreezePeriod(p, now); !ok {
				noData = true
				return "", errNoOpMutation
			}
			return fmt.Sprintf(m.tr.Periods.StatusPeriodFrozen, pLabel), nil
		}) && noData {
			m.setStatus(fmt.Sprintf(m.tr.Periods.StatusPeriodNoData, pLabel), true)
		}

	case "d", "delete":
		p := o.cursor + 1
		pLabel := m.tr.PeriodLabel(p, pMode)
		m.commitUpdate(true, func(d *domain.Diary) (string, error) {
			if !d.UnfreezePeriod(p, now) {
				return "", errNoOpMutation
			}
			return fmt.Sprintf(m.tr.Periods.StatusPeriodUnfroz, pLabel), nil
		})
	}
	return nil
}

func (o *snapshotsOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *snapshotsOverlay) SyncTheme(*Model)                  {}
func (o *snapshotsOverlay) Footer(m Model) string             { return m.tr.Periods.FooterSnapshots }

func (o *snapshotsOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	maxP := m.diary.ActiveYearConfig().PeriodCount()
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < maxP-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *snapshotsOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	relRow := msg.Y - o.firstRowY(*m)
	if relRow >= 0 && relRow < m.diary.ActiveYearConfig().PeriodCount() {
		o.cursor = relRow
	}
	return nil
}

func (o *snapshotsOverlay) View(m Model) string {
	now := m.now()
	yc := m.diary.ActiveYearConfig()
	pCount := yc.PeriodCount()
	pMode := yc.PeriodMode
	scale := yc.GradingScale

	boxW := m.boxWidth(86)
	innerW := max(20, boxW-6)
	header := o.headerBlock(m, innerW)

	cur := max(0, min(pCount-1, o.cursor))
	var body strings.Builder
	for i := range pCount {
		p := i + 1
		sel := i == cur
		prefix := "  "
		if sel {
			prefix = "▸ "
		}

		var info string
		var accent lipgloss.Style
		if snap, ok := m.diary.GetPeriodSnapshot(p); ok {
			snapYC := snap.YearConfig(yc)
			info = fmt.Sprintf(
				m.tr.Periods.SnapshotFrozenFmt,
				domain.FormatAverage(snap.OverallAvg, snapYC.GradingScale),
				len(snap.Subjects),
				snap.FrozenAt.Format("2006-01-02 15:04"),
			)
			accent = m.theme.StatusOK
		} else if stats := m.diary.LiveSubjectStats(p, "", false, now); len(stats) > 0 {
			avg := m.diary.LiveOverallAverage(p, false)
			info = fmt.Sprintf(m.tr.Periods.SnapshotLiveFmt, domain.FormatAverage(avg, scale), len(stats))
			accent = m.theme.RowNormal
		} else {
			info = m.tr.Periods.SnapshotEmptyPeriod
			accent = m.theme.Muted
		}

		pLabel := m.tr.PeriodLabel(p, pMode)
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(14, sel, nil).Render(truncate(pLabel, 13)),
			m.theme.Cell(max(16, innerW-16), sel, &accent).Render(truncate(info, max(14, innerW-18))),
		)
		body.WriteString(row)
		body.WriteByte('\n')
	}

	return m.renderOverlayFrame(boxW, header, body.String())
}
