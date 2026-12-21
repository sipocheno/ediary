package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

type yearsOverlay struct {
	cursor int
}

func shortScaleBadge(scale string) string {
	switch domain.NormalizeGradingScale(scale) {
	case domain.Scale10:
		return "10pt"
	case domain.Scale12:
		return "12pt"
	case domain.Scale100:
		return "100%"
	case domain.ScaleGPA4:
		return "GPA4"
	default:
		return "5pt"
	}
}

func (m *Model) openYearsOverlay(selectYear string) tea.Cmd {
	summaries := m.cachedYearSummaries()
	cur := 0
	for i, ys := range summaries {
		if (selectYear != "" && ys.Year == selectYear) || (selectYear == "" && ys.Active) {
			cur = i
			break
		}
	}
	m.openOverlay(&yearsOverlay{cursor: cur})
	return nil
}

func (o *yearsOverlay) maxRows(m Model) int {
	return max(5, min(10, m.height-18))
}

func (o *yearsOverlay) headerBlock(m Model, innerW int) string {
	yc := m.diary.ActiveYearConfig()
	sub := fmt.Sprintf(
		m.tr.Periods.YearsHeaderFmt,
		m.diary.ActiveYear(),
		m.diary.OperationalYear(),
		m.tr.PeriodModeLabel(yc.PeriodMode),
	)
	return m.theme.SectionTitle.Render(truncate(m.tr.Periods.ModalYears, innerW)) + "\n" +
		m.theme.Muted.Render(truncate(sub, innerW))
}

func (o *yearsOverlay) firstRowY(m Model) int {
	innerW := max(24, m.boxWidth(86)-6)
	return m.overlayBodyStartY(o.headerBlock(m, innerW))
}

func (m *Model) openAddYearForm() tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	ti := newTextInput(m.tr.Periods.PhNewYear, 20, w, dark)
	ti.SetValue(domain.DefaultAcademicYear(m.now().AddDate(1, 0, 0)))

	copySubj := newTextInput(m.tr.Forms.PhYesNo, 5, w, dark)
	copySubj.SetValue(m.tr.Nav.YesWord)

	copyBells := newTextInput(m.tr.Forms.PhYesNo, 5, w, dark)
	copyBells.SetValue(m.tr.Nav.YesWord)

	form := &formOverlay{
		title: m.tr.Periods.ModalAddYear,
		fields: []formField{
			{id: "year", label: m.tr.Periods.LblNewYear, input: ti},
			{id: "copy_subj", label: m.tr.Periods.LblCopySubj, input: copySubj},
			{id: "copy_bells", label: m.tr.Periods.LblCopyBells, input: copyBells},
		},
		onCancel: func(m *Model) {
			m.openYearsOverlay("")
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			raw := strings.TrimSpace(f.value("year"))
			if raw == "" {
				m.setStatus(m.tr.Periods.ErrYearFormat, true)
				return f.focusByID("year")
			}
			normYear := domain.NormalizeAcademicYear(raw, now)
			cSubj := parseYesNo(f.value("copy_subj"))
			cBells := parseYesNo(f.value("copy_bells"))
			if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				_, _ = d.AddAcademicYear(normYear, d.OperationalYear(), cSubj, cBells, true, now)
				m.periodFilter = 0
				return fmt.Sprintf(m.tr.Periods.StatusYearAdded, normYear), nil
			}) {
				m.viewYear = normYear
				m.diary.SetViewYear(normYear)
			}
			return m.openYearsOverlay(normYear)
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openRenameYearForm(oldYear string) tea.Cmd {
	ti := newTextInput(m.tr.Periods.PhNewYear, 20, m.inputWidth(), m.theme.IsDark)
	ti.SetValue(oldYear)
	ti.CursorEnd()

	form := &formOverlay{
		title: fmt.Sprintf(m.tr.Periods.ModalRenameYear, oldYear),
		fields: []formField{
			{id: "year", label: m.tr.Periods.LblNewYear, input: ti},
		},
		onCancel: func(m *Model) {
			m.openYearsOverlay(oldYear)
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			raw := strings.TrimSpace(f.value("year"))
			if raw == "" {
				m.setStatus(m.tr.Periods.ErrYearFormat, true)
				return f.focusByID("year")
			}
			var renamed string
			var dupErr bool
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				var okRename bool
				renamed, okRename = d.RenameAcademicYear(oldYear, raw, now)
				if !okRename {
					dupErr = true
					return "", errNoOpMutation
				}
				return fmt.Sprintf(m.tr.Periods.StatusYearRenamed, oldYear, renamed), nil
			})
			if !ok {
				if dupErr {
					m.setStatus(m.tr.Periods.ErrYearRenameDup, true)
					return f.focusByID("year")
				}
				return m.openYearsOverlay(oldYear)
			}
			if m.viewYear == oldYear {
				m.viewYear = renamed
				m.diary.SetViewYear(renamed)
			}
			return m.openYearsOverlay(renamed)
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

// switchViewYear changes only the local TUI ViewYear without hijacking OperationalYear for Telegram bot/CLI (Bug #19 fix).
func (m *Model) switchViewYear(year string) {
	if year == "" || year == m.diary.ActiveYear() {
		return
	}
	if !m.diary.SetViewYear(year) {
		return
	}
	m.viewYear = year
	m.periodFilter = 0
	m.clearSelections()
	m.syncPreferences()
	m.clampCursors()
	m.setStatus(fmt.Sprintf(m.tr.Periods.StatusYearSwitched, year, m.diary.OperationalYear()), false)
}

func (m *Model) setOperationalAcademicYear(year string) {
	if year == "" || year == m.diary.OperationalYear() {
		return
	}
	if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
		d.SetOperationalYear(year, m.now())
		return fmt.Sprintf(m.tr.Periods.StatusPrimaryYearSet, year), nil
	}) {
		m.viewYear = year
		m.diary.SetViewYear(year)
	}
}

func (m *Model) cyclePeriodMode() {
	next := domain.NextPeriodMode(m.diary.ActiveYearConfig().PeriodMode)
	maxP := domain.PeriodCount(next)
	m.commitUpdate(true, func(d *domain.Diary) (string, error) {
		d.UpdateActiveYearConfig(func(yc *domain.YearConfig) {
			yc.PeriodMode = next
		}, m.now())
		if m.periodFilter > maxP {
			m.periodFilter = 0
		}
		return fmt.Sprintf(m.tr.Periods.StatusPeriodModeSet, m.tr.PeriodModeLabel(next)), nil
	})
}

func (o *yearsOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	summaries := m.cachedYearSummaries()
	if len(summaries) > 0 && o.cursor >= len(summaries) {
		o.cursor = len(summaries) - 1
	}

	switch msg.String() {
	case "esc", "q", "Y":
		m.closeOverlay()
	case "up", "k":
		if o.cursor > 0 {
			o.cursor--
		}
	case "down", "j":
		if o.cursor < len(summaries)-1 {
			o.cursor++
		}
	case "enter":
		if len(summaries) > 0 {
			m.switchViewYear(summaries[o.cursor].Year)
			m.closeOverlay()
		}
	case "m":
		if len(summaries) > 0 {
			m.setOperationalAcademicYear(summaries[o.cursor].Year)
		}
	case "a":
		return m.openAddYearForm()
	case "h":
		return m.openHolidaysOverlay()
	case "r":
		if len(summaries) > 0 {
			return m.openRenameYearForm(summaries[o.cursor].Year)
		}
	case "d", "delete":
		if len(summaries) <= 1 {
			m.setStatus(m.tr.Periods.ErrYearDeleteLast, true)
			return nil
		}
		target := summaries[o.cursor].Year
		doDelete := func(m *Model) tea.Cmd {
			m.clearSelections()
			if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.DeleteAcademicYear(target, m.now()) {
					return "", errRecordNotFound
				}
				m.periodFilter = 0
				return fmt.Sprintf(m.tr.Periods.StatusYearDeleted, target), nil
			}) {
				if m.viewYear == target {
					m.viewYear = m.diary.OperationalYear()
					m.diary.SetViewYear(m.viewYear)
				}
			}
			return m.openYearsOverlay("")
		}
		if m.appCfg.ConfirmDestructive {
			m.openConfirmOverlayWithCancel(
				fmt.Sprintf(m.tr.Confirm.DeleteYearFmt, target),
				doDelete,
				func(m *Model) { m.openYearsOverlay(target) },
			)
			return nil
		}
		return doDelete(m)
	case "p":
		m.cyclePeriodMode()
	}
	return nil
}

func (o *yearsOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *yearsOverlay) SyncTheme(*Model)                  {}
func (o *yearsOverlay) Footer(m Model) string             { return m.tr.Periods.FooterYears }

func (o *yearsOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	summaries := m.cachedYearSummaries()
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < len(summaries)-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *yearsOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	summaries := m.cachedYearSummaries()
	start, end := visibleWindow(len(summaries), o.cursor, o.maxRows(*m))
	relRow := msg.Y - o.firstRowY(*m)
	if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
		alreadySel := o.cursor == idx
		o.cursor = idx
		if alreadySel {
			m.switchViewYear(summaries[idx].Year)
			m.closeOverlay()
		}
	}
	return nil
}

func (o *yearsOverlay) View(m Model) string {
	summaries := m.cachedYearSummaries()
	boxW := m.boxWidth(86)
	innerW := max(24, boxW-6)
	header := o.headerBlock(m, innerW)

	if len(summaries) == 0 {
		return m.renderOverlayFrame(boxW, header, "")
	}

	cur := max(0, min(len(summaries)-1, o.cursor))
	start, end := visibleWindow(len(summaries), cur, o.maxRows(m))
	yearW := 13
	metaW := max(10, innerW-2-3-yearW)

	var body strings.Builder
	for i := start; i < end; i++ {
		ys := summaries[i]
		sel := i == cur
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		mark := "  "
		markStyle := m.theme.Muted
		if ys.Active {
			mark = "★ "
			markStyle = m.theme.StatusOK
		}
		avgStr := "—"
		if ys.GradeCount > 0 {
			avgStr = domain.FormatAverage(ys.OverallAvg, ys.GradingScale)
		}
		meta := fmt.Sprintf(
			m.tr.Periods.YearRowMetaFmt,
			shortScaleBadge(ys.GradingScale), avgStr, ys.GradeCount, ys.RemarkCount, ys.AttendanceCount, ys.FrozenPeriods,
		)
		if ys.Operational {
			meta = m.tr.Periods.PrimaryTag + " " + meta
		}
		tierStyle := m.theme.Muted
		if ys.GradeCount > 0 {
			tierStyle = m.theme.TierStyle(ys.OverallTier)
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(3, sel, &markStyle).Render(mark),
			m.theme.Cell(yearW, sel, nil).Render(truncate(ys.Year, yearW-1)),
			m.theme.Cell(metaW, sel, &tierStyle).Render(truncate(meta, max(6, metaW-1))),
		)
		body.WriteString(row)
		body.WriteByte('\n')
	}

	if end < len(summaries) || start > 0 {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(summaries))))
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}
