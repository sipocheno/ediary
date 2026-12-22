package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

// ── 1. Daily Study Auto-Planner Overlay ──────────────────────────────────────

type dayPlanOverlay struct {
	cursor int
}

func (m *Model) openDayPlanOverlay() tea.Cmd {
	m.openOverlay(&dayPlanOverlay{})
	return nil
}

func (o *dayPlanOverlay) headerBlock(m Model, plan domain.DayStudyPlan, innerW int) string {
	sub := fmt.Sprintf(
		m.tr.DayPlan.HeaderFmt,
		plan.Date, plan.WindowStart, plan.WindowEnd,
		m.tr.FormatDuration(plan.PlannedMinutes),
		m.tr.FormatDuration(plan.TargetMinutes),
	)
	return m.theme.SectionTitle.Render(truncate(m.tr.DayPlan.Modal, innerW)) + "\n" +
		m.theme.Muted.Render(truncate(sub, innerW))
}

func (o *dayPlanOverlay) launchBlock(m *Model, blk domain.StudyBlock) tea.Cmd {
	m.closeOverlay()
	m.focusOnTarget(blk.Item.Kind, blk.Item.ID, blk.Item.Subject, blk.Item.Title)
	if !m.focus.running {
		cmd := m.toggleFocusTimer()
		if cmd != nil {
			m.setStatus(fmt.Sprintf(m.tr.DayPlan.StatusStart, truncate(blk.Item.Title, 32)), false)
		}
		return cmd
	}
	return nil
}

func (o *dayPlanOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	plan := m.diary.PlanStudyDay(m.now(), m.periodFilter, m.includeDrafts)
	if len(plan.Blocks) > 0 && o.cursor >= len(plan.Blocks) {
		o.cursor = len(plan.Blocks) - 1
	}

	switch msg.String() {
	case "esc", "q", "D":
		m.closeOverlay()
	case "up", "k":
		if o.cursor > 0 {
			o.cursor--
		}
	case "down", "j":
		if o.cursor < len(plan.Blocks)-1 {
			o.cursor++
		}
	case "enter", "F":
		if len(plan.Blocks) > 0 {
			return o.launchBlock(m, plan.Blocks[o.cursor])
		}
	}
	return nil
}

func (o *dayPlanOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *dayPlanOverlay) SyncTheme(*Model)                  {}
func (o *dayPlanOverlay) Footer(m Model) string             { return m.tr.DayPlan.Footer }

func (o *dayPlanOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft && msg.Button != tea.MouseRight {
		return nil
	}
	plan := m.diary.PlanStudyDay(m.now(), m.periodFilter, m.includeDrafts)
	if len(plan.Blocks) == 0 {
		return nil
	}
	innerW := max(24, m.boxWidth(88)-6)
	firstY := m.overlayBodyStartY(o.headerBlock(*m, plan, innerW))
	rel := msg.Y - firstY
	if rel >= 0 && rel < len(plan.Blocks) {
		already := o.cursor == rel
		o.cursor = rel
		if already || msg.Button == tea.MouseRight {
			return o.launchBlock(m, plan.Blocks[rel])
		}
	}
	return nil
}

func (o *dayPlanOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	plan := m.diary.PlanStudyDay(m.now(), m.periodFilter, m.includeDrafts)
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < len(plan.Blocks)-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *dayPlanOverlay) View(m Model) string {
	plan := m.diary.PlanStudyDay(m.now(), m.periodFilter, m.includeDrafts)
	boxW := m.boxWidth(88)
	innerW := max(24, boxW-6)
	header := o.headerBlock(m, plan, innerW)

	if len(plan.Blocks) == 0 {
		return m.renderOverlayFrame(boxW, header, m.theme.Muted.Render(truncate(m.tr.DayPlan.Empty, innerW)))
	}

	cur := max(0, min(len(plan.Blocks)-1, o.cursor))
	var body strings.Builder
	for i, blk := range plan.Blocks {
		sel := i == cur
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		tag := m.tr.Dash.QueueTagHW
		if blk.Item.Kind == domain.TargetKindExam {
			tag = m.tr.Dash.QueueTagExam
		}
		line := fmt.Sprintf(
			m.tr.DayPlan.BlockFmt,
			blk.StartTime, blk.EndTime, m.tr.FormatDuration(blk.Minutes),
			tag, blk.Item.Subject, blk.Item.Title,
		)
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(max(16, innerW-2), sel, nil).Render(truncate(line, max(14, innerW-4))),
		)
		body.WriteString(row)
		body.WriteByte('\n')
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}

// ── 2. Academic Calendar: Holidays & Period Date Ranges Overlay ──────────────

type holidaysOverlay struct {
	cursor int
}

func (m *Model) openHolidaysOverlay() tea.Cmd {
	m.openOverlay(&holidaysOverlay{})
	return nil
}

func (m *Model) openAddHolidayForm() tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	now := m.now()
	nameIn := newTextInput(m.tr.Periods.PhHolidayName, 60, w, dark)
	startIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	startIn.SetValue(now.Format("2006-01-02"))
	endIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	endIn.SetValue(now.AddDate(0, 0, 7).Format("2006-01-02"))

	form := &formOverlay{
		title: m.tr.Periods.ModalAddHoliday,
		fields: []formField{
			{id: "name", label: m.tr.Periods.LblHolidayName, input: nameIn},
			{id: "start", label: m.tr.Periods.LblStartDate, input: startIn},
			{id: "end", label: m.tr.Periods.LblEndDate, input: endIn},
		},
		onCancel: func(m *Model) { m.openHolidaysOverlay() },
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			name := strings.TrimSpace(f.value("name"))
			if name == "" {
				m.setStatus(m.tr.Errors.SubjectEmpty, true)
				return f.focusByID("name")
			}
			st := strings.TrimSpace(f.value("start"))
			en := strings.TrimSpace(f.value("end"))
			if _, err := time.Parse("2006-01-02", st); err != nil {
				m.setStatus(m.tr.Errors.DateFormat, true)
				return f.focusByID("start")
			}
			if _, err := time.Parse("2006-01-02", en); err != nil || en < st {
				m.setStatus(m.tr.Periods.ErrDateRangeOrder, true)
				return f.focusByID("end")
			}
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				d.AddHoliday(domain.HolidayInput{Name: name, StartDate: st, EndDate: en}, m.now())
				return fmt.Sprintf(m.tr.Periods.StatusHolidayAdded, name), nil
			})
			return m.openHolidaysOverlay()
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openEditPeriodRangeForm() tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	yc := m.diary.ActiveYearConfig()
	maxP := yc.PeriodCount()
	pIn := newTextInput(fmt.Sprintf(m.tr.Forms.PhPeriodFmt, maxP), 1, w, dark)
	pIn.SetValue("1")
	startIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	endIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)

	form := &formOverlay{
		title: m.tr.Periods.ModalEditPeriodRange,
		fields: []formField{
			{id: "period", label: fmt.Sprintf(m.tr.Forms.LblPeriodFmt, maxP), input: pIn},
			{id: "start", label: m.tr.Periods.LblStartDate, input: startIn},
			{id: "end", label: m.tr.Periods.LblEndDate, input: endIn},
		},
		onCancel: func(m *Model) { m.openHolidaysOverlay() },
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			pVal, errP := strconv.Atoi(strings.TrimSpace(f.value("period")))
			if errP != nil || pVal < 1 || pVal > maxP {
				m.setStatus(fmt.Sprintf(m.tr.Errors.PeriodRange, maxP), true)
				return f.focusByID("period")
			}
			st := strings.TrimSpace(f.value("start"))
			en := strings.TrimSpace(f.value("end"))
			if st == "" && en == "" {
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					d.DeletePeriodRange(d.ActiveYear(), pVal, m.now())
					return fmt.Sprintf(m.tr.Periods.StatusRangeDeleted, pVal), nil
				})
				return m.openHolidaysOverlay()
			}
			if _, err := time.Parse("2006-01-02", st); err != nil {
				m.setStatus(m.tr.Errors.DateFormat, true)
				return f.focusByID("start")
			}
			if _, err := time.Parse("2006-01-02", en); err != nil || en < st {
				m.setStatus(m.tr.Periods.ErrDateRangeOrder, true)
				return f.focusByID("end")
			}
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				d.UpsertPeriodRange(d.ActiveYear(), pVal, st, en, m.now())
				return fmt.Sprintf(m.tr.Periods.StatusRangeSaved, pVal), nil
			})
			return m.openHolidaysOverlay()
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (o *holidaysOverlay) headerBlock(m Model, year string, innerW int) string {
	return m.theme.SectionTitle.Render(truncate(fmt.Sprintf("%s • %s", m.tr.Periods.ModalHolidays, year), innerW)) + "\n" +
		m.theme.Muted.Render(truncate(m.tr.Periods.HolidaysHeader, innerW))
}

func (o *holidaysOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	hols := m.diary.HolidaysForYear(m.diary.ActiveYear())
	if len(hols) > 0 && o.cursor >= len(hols) {
		o.cursor = len(hols) - 1
	}

	switch msg.String() {
	case "esc", "q":
		m.closeOverlay()
	case "up", "k":
		if o.cursor > 0 {
			o.cursor--
		}
	case "down", "j":
		if o.cursor < len(hols)-1 {
			o.cursor++
		}
	case "a":
		return m.openAddHolidayForm()
	case "p":
		return m.openEditPeriodRangeForm()
	case "d", "delete":
		if len(hols) > 0 {
			id := hols[o.cursor].ID
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.DeleteHolidayByID(id, m.now()) {
					return "", errRecordNotFound
				}
				return m.tr.Periods.StatusHolidayDeleted, nil
			})
		}
	}
	return nil
}

func (o *holidaysOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *holidaysOverlay) SyncTheme(*Model)                  {}
func (o *holidaysOverlay) Footer(m Model) string             { return m.tr.Periods.FooterHolidays }

func (o *holidaysOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	year := m.diary.ActiveYear()
	hols := m.diary.HolidaysForYear(year)
	if len(hols) == 0 {
		return nil
	}
	innerW := max(24, m.boxWidth(86)-6)
	firstY := m.overlayBodyStartY(o.headerBlock(*m, year, innerW))
	rel := msg.Y - firstY
	if rel >= 0 && rel < len(hols) {
		o.cursor = rel
	}
	return nil
}

func (o *holidaysOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	hols := m.diary.HolidaysForYear(m.diary.ActiveYear())
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < len(hols)-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *holidaysOverlay) View(m Model) string {
	year := m.diary.ActiveYear()
	yc := m.diary.ActiveYearConfig()
	hols := m.diary.HolidaysForYear(year)
	ranges := m.diary.PeriodRangesForYear(year)

	boxW := m.boxWidth(86)
	innerW := max(24, boxW-6)
	header := o.headerBlock(m, year, innerW)

	var body strings.Builder
	if len(hols) == 0 {
		body.WriteString(m.theme.Muted.Render(truncate(m.tr.Periods.HolidaysEmpty, innerW)))
		body.WriteByte('\n')
	} else {
		cur := max(0, min(len(hols)-1, o.cursor))
		for i, h := range hols {
			sel := i == cur
			prefix := "  "
			if sel {
				prefix = "▸ "
			}
			line := fmt.Sprintf("🌴 %s – %s  %s", h.StartDate, h.EndDate, h.Name)
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(max(16, innerW-2), sel, nil).Render(truncate(line, max(14, innerW-4))),
			)
			body.WriteString(row)
			body.WriteByte('\n')
		}
	}

	body.WriteByte('\n')
	body.WriteString(m.theme.SectionTitle.Render(truncate(m.tr.Periods.PeriodRangesHeader, innerW)))
	body.WriteByte('\n')
	byP := make(map[int]domain.PeriodRange, len(ranges))
	for _, r := range ranges {
		byP[r.Period] = r
	}
	for p := 1; p <= yc.PeriodCount(); p++ {
		lbl := m.tr.PeriodLabel(p, yc.PeriodMode)
		if r, ok := byP[p]; ok {
			body.WriteString(m.theme.StatusOK.Render(fmt.Sprintf("  %-14s %s – %s", truncate(lbl, 13), r.StartDate, r.EndDate)))
		} else {
			body.WriteString(m.theme.Muted.Render(fmt.Sprintf("  %-14s (auto)", truncate(lbl, 13))))
		}
		body.WriteByte('\n')
	}

	return m.renderOverlayFrame(boxW, header, body.String())
}
