package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/service"
)

// ── 1. Daily & 7-Day Adaptive Study Planner Overlay ─────────────────────────

type dayPlanOverlay struct {
	cursor       int
	weekMode     bool
	forecastMode bool
	forecastDays int
	budgetMin    int  // 0 = auto
	respectRest  bool // default true (initialized on open)
}

func (m *Model) openDayPlanOverlay() tea.Cmd {
	m.openOverlay(&dayPlanOverlay{respectRest: true})
	return nil
}

func (o *dayPlanOverlay) weekPlan(m Model) domain.WeekStudyPlan {
	opts := domain.DefaultWeekPlanOptions()
	opts.DailyBudgetMin = o.budgetMin
	opts.RespectRestDays = o.respectRest
	return service.BuildWeekPlan(m.diary, opts, m.periodFilter, m.includeDrafts, m.now())
}

func (o *dayPlanOverlay) weekBlocks(plan domain.WeekStudyPlan) []domain.PlannedBlock {
	var out []domain.PlannedBlock
	for _, day := range plan.Days {
		out = append(out, day.Blocks...)
	}
	return out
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

func (o *dayPlanOverlay) weekHeaderBlock(m Model, plan domain.WeekStudyPlan, innerW int) string {
	ru := m.diary.Settings.Language == i18n.LangRU
	title := "7-Day Adaptive Study Plan"
	sub := fmt.Sprintf("%s → %s  •  %s / %s  •  budget %s/d",
		plan.StartDate, plan.EndDate,
		m.tr.FormatDuration(plan.TotalPlannedMin),
		m.tr.FormatDuration(plan.TotalCapacityMin),
		m.tr.FormatDuration(plan.DailyBudgetMin),
	)
	if ru {
		title = "Адаптивный план на 7 дней"
		sub = fmt.Sprintf("%s → %s  •  %s / %s  •  бюджет %s/дн",
			plan.StartDate, plan.EndDate,
			m.tr.FormatDuration(plan.TotalPlannedMin),
			m.tr.FormatDuration(plan.TotalCapacityMin),
			m.tr.FormatDuration(plan.DailyBudgetMin),
		)
	}
	if plan.UnscheduledCount > 0 {
		if ru {
			sub += fmt.Sprintf("  •  +%d вне плана", plan.UnscheduledCount)
		} else {
			sub += fmt.Sprintf("  •  +%d unscheduled", plan.UnscheduledCount)
		}
	}
	return m.theme.SectionTitle.Render(truncate(title, innerW)) + "\n" +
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

func (o *dayPlanOverlay) launchPlannedBlock(m *Model, blk domain.PlannedBlock) tea.Cmd {
	m.closeOverlay()
	if blk.Kind == domain.TargetKindReview {
		m.openReviewOverlay()
		return nil
	}
	m.focusOnTarget(blk.Kind, blk.TargetID, blk.Subject, blk.Title)
	if !m.focus.running {
		cmd := m.toggleFocusTimer()
		if cmd != nil {
			m.setStatus(fmt.Sprintf(m.tr.DayPlan.StatusStart, truncate(blk.Title, 32)), false)
		}
		return cmd
	}
	return nil
}

func (o *dayPlanOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	if msg.String() == "f" {
		o.forecastMode = !o.forecastMode
		if o.forecastDays != 30 && o.forecastDays != 60 {
			o.forecastDays = 30
		}
		o.cursor = 0
		return nil
	}
	if o.forecastMode {
		fc := domain.BuildWorkloadForecast(m.diary, m.now(), o.forecastDays, m.now())
		switch msg.String() {
		case "esc", "q", "D":
			m.closeOverlay()
		case "d":
			if o.forecastDays == 60 {
				o.forecastDays = 30
			} else {
				o.forecastDays = 60
			}
			o.cursor = 0
		case "left", "h", "up", "k":
			if o.cursor > 0 {
				o.cursor--
			}
		case "right", "l", "down", "j":
			if o.cursor < len(fc.Days)-1 {
				o.cursor++
			}
		}
		return nil
	}
	if msg.String() == "w" {
		o.weekMode = !o.weekMode
		o.cursor = 0
		return nil
	}
	if msg.String() == "y" {
		wp := o.weekPlan(*m)
		md := service.FormatWeekPlanMarkdown(wp, m.tr)
		return m.yankText(wp.StartDate+".."+wp.EndDate, md)
	}
	if o.weekMode {
		wp := o.weekPlan(*m)
		blks := o.weekBlocks(wp)
		if len(blks) > 0 && o.cursor >= len(blks) {
			o.cursor = len(blks) - 1
		}
		switch msg.String() {
		case "esc", "q", "D":
			m.closeOverlay()
		case "up", "k":
			if o.cursor > 0 {
				o.cursor--
			}
		case "down", "j":
			if o.cursor < len(blks)-1 {
				o.cursor++
			}
		case "+", "=":
			base := o.budgetMin
			if base == 0 {
				base = wp.DailyBudgetMin
			}
			o.budgetMin = min(360, base+30)
		case "-":
			base := o.budgetMin
			if base == 0 {
				base = wp.DailyBudgetMin
			}
			o.budgetMin = max(30, base-30)
		case "r":
			o.respectRest = !o.respectRest
			o.cursor = 0
		case " ":
			if len(blks) > 0 && blks[o.cursor].Kind == domain.TargetKindHW && blks[o.cursor].TargetID > 0 {
				hwID := blks[o.cursor].TargetID
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					ok, _, _ := d.ToggleHomeworkByID(hwID, m.now())
					if !ok {
						return "", errRecordNotFound
					}
					return m.tr.Homework.StatusToggled, nil
				})
			}
		case "enter", "F":
			if len(blks) > 0 {
				return o.launchPlannedBlock(m, blks[o.cursor])
			}
		}
		return nil
	}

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
func (o *dayPlanOverlay) Footer(m Model) string {
	ru := m.diary.Settings.Language == i18n.LangRU
	if o.forecastMode {
		if ru {
			return "←/→ день • d 30/60д • f план • Esc закрыть"
		}
		return "←/→ day • d 30/60d • f plan • Esc close"
	}
	if o.weekMode {
		if ru {
			return "j/k выбор • Enter фокус • Space готово • +/- бюджет • r выходные • f прогноз • y MD • w день • Esc закрыть"
		}
		return "j/k move • Enter focus • Space done • +/- budget • r rest • f forecast • y MD • w day • Esc close"
	}
	if ru {
		return m.tr.DayPlan.Footer + " • w неделя • f прогноз • y MD"
	}
	return m.tr.DayPlan.Footer + " • w week • f forecast • y MD"
}

func (o *dayPlanOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if o.weekMode {
		return nil
	}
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
	var total int
	if o.weekMode {
		total = len(o.weekBlocks(o.weekPlan(*m)))
	} else {
		total = len(m.diary.PlanStudyDay(m.now(), m.periodFilter, m.includeDrafts).Blocks)
	}
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < total-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *dayPlanOverlay) View(m Model) string {
	if o.forecastMode {
		return o.viewForecast(m)
	}
	if o.weekMode {
		return o.viewWeek(m)
	}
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

func (o *dayPlanOverlay) viewForecast(m Model) string {
	days := o.forecastDays
	if days != 60 {
		days = 30
	}
	fc := domain.BuildWorkloadForecast(m.diary, m.now(), days, m.now())
	ru := m.diary.Settings.Language == i18n.LangRU
	boxW := m.boxWidth(92)
	innerW := max(28, boxW-6)

	title := fmt.Sprintf("Future Workload Forecast (%dd)", days)
	if ru {
		title = fmt.Sprintf("Тепловая карта будущего (%d дн.)", days)
	}
	sub := fmt.Sprintf("%s → %s • Total %s • Max %s", fc.StartDate, fc.EndDate, m.tr.FormatDuration(fc.TotalMinutes), m.tr.FormatDuration(fc.MaxDayMinutes))
	header := m.theme.SectionTitle.Render(truncate(title, innerW)) + "\n" + m.theme.Muted.Render(truncate(sub, innerW))

	var body strings.Builder
	glyphs := [5]string{"·", "░", "▒", "▓", "█"}
	cur := max(0, min(len(fc.Days)-1, o.cursor))
	for i, dy := range fc.Days {
		g := glyphs[max(0, min(4, dy.Level))]
		cell := g
		if i == cur {
			cell = "[" + g + "]"
		}
		if dy.Level >= 3 {
			body.WriteString(m.theme.Urgent.Render(cell))
		} else if dy.Level == 2 {
			body.WriteString(m.theme.Soon.Render(cell))
		} else if dy.Level == 1 {
			body.WriteString(m.theme.StatusOK.Render(cell))
		} else {
			body.WriteString(m.theme.Muted.Render(cell))
		}
		body.WriteByte(' ')
		if (i+1)%10 == 0 {
			body.WriteByte('\n')
		}
	}
	body.WriteString("\n\n")
	sel := fc.Days[cur]
	wd := m.tr.Nav.CalWeekdays[sel.Weekday%len(m.tr.Nav.CalWeekdays)]
	selHead := fmt.Sprintf("%s (%s) — %s", sel.Date, wd, m.tr.FormatDuration(sel.Minutes))
	if sel.IsHoliday {
		selHead += " • " + sel.HolidayName
	}
	body.WriteString(m.theme.SectionTitle.Render(truncate(selHead, innerW)) + "\n")
	if len(sel.Items) == 0 {
		body.WriteString(m.theme.Muted.Render("  —\n"))
	} else {
		for _, it := range sel.Items {
			line := fmt.Sprintf("  • [%s] %s: %s (%s)", it.Kind, it.Subject, it.Title, m.tr.FormatDuration(it.EstMinutes))
			body.WriteString(truncate(line, innerW) + "\n")
		}
	}
	if len(fc.PeakWeeks) > 0 {
		body.WriteByte('\n')
		pk := fc.PeakWeeks[0]
		pkLbl := fmt.Sprintf("Peak week: %s..%s (%s, %d ex)", pk.StartDate, pk.EndDate, m.tr.FormatDuration(pk.Minutes), pk.ExamsDue)
		if ru {
			pkLbl = fmt.Sprintf("Пиковая неделя: %s..%s (%s, экз: %d)", pk.StartDate, pk.EndDate, m.tr.FormatDuration(pk.Minutes), pk.ExamsDue)
		}
		body.WriteString(m.theme.Soon.Render(truncate(pkLbl, innerW)) + "\n")
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}

func (o *dayPlanOverlay) viewWeek(m Model) string {
	wp := o.weekPlan(m)
	boxW := m.boxWidth(92)
	innerW := max(28, boxW-6)
	header := o.weekHeaderBlock(m, wp, innerW)
	ru := m.diary.Settings.Language == i18n.LangRU

	var body strings.Builder
	blockIdx := 0
	cur := o.cursor
	totalBlks := len(o.weekBlocks(wp))
	if totalBlks > 0 && cur >= totalBlks {
		cur = totalBlks - 1
	}
	for _, day := range wp.Days {
		wd := m.tr.Nav.CalWeekdays[day.Weekday%len(m.tr.Nav.CalWeekdays)]
		loadBar := tuiBar(min(100, day.LoadPercent), 8)
		dayTag := fmt.Sprintf("%s %s", wd, day.Date[5:])
		meta := fmt.Sprintf("%s %s/%s", loadBar, m.tr.FormatDuration(day.PlannedMin), m.tr.FormatDuration(day.CapacityMin))
		titleStyle := m.theme.SectionTitle
		switch {
		case day.IsHoliday:
			meta = day.HolidayName
			titleStyle = m.theme.Muted
		case day.IsRestDay && wp.RespectRestDays:
			if ru {
				meta = "выходной"
			} else {
				meta = "rest day"
			}
			titleStyle = m.theme.Muted
		case day.Overloaded:
			titleStyle = m.theme.Urgent
		}
		if day.IsToday {
			dayTag += " *"
		}
		body.WriteString(titleStyle.Render(truncate(fmt.Sprintf("%s  %s", dayTag, meta), innerW)))
		body.WriteByte('\n')

		if len(day.Blocks) == 0 {
			free := "Free"
			if ru {
				free = "Свободно"
			}
			body.WriteString(m.theme.Muted.Render("  " + free))
			body.WriteByte('\n')
			continue
		}
		for _, blk := range day.Blocks {
			sel := blockIdx == cur
			prefix := "  "
			if sel {
				prefix = "▸ "
			}
			tag := m.tr.Dash.QueueTagHW
			if blk.Kind == domain.TargetKindExam {
				tag = m.tr.Dash.QueueTagExam
			} else if blk.Kind == domain.TargetKindReview {
				tag = "SM2"
			}
			line := fmt.Sprintf("%s–%s (%s) [%s] %s: %s",
				blk.StartTime, blk.EndTime, m.tr.FormatDuration(blk.Minutes), tag, blk.Subject, blk.Title)
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(max(16, innerW-2), sel, nil).Render(truncate(line, max(14, innerW-4))),
			)
			body.WriteString(row)
			body.WriteByte('\n')
			blockIdx++
		}
	}
	if len(wp.Tips) > 0 {
		body.WriteByte('\n')
		body.WriteString(m.theme.Muted.Render(truncate("💡 "+wp.Tips[0], innerW)))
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
