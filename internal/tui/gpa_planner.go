package tui

import (
	"fmt"
	"math"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

type gpaPlannerOverlay struct {
	cursor     int
	useCredits bool
	weightIdx  int
	targetAvg  float64
}

func (m *Model) openGPAPlannerOverlay() tea.Cmd {
	now := m.now()
	stats := m.cachedSubjectStatsFor(m.periodFilter, "", m.includeDrafts, now)
	if len(stats) == 0 {
		m.setStatus(strings.TrimSpace(m.tr.Planner.NoData), true)
		return nil
	}

	yc := m.diary.EffectiveYearConfig(m.periodFilter)
	cg := domain.CreditWeightedGPA(stats, yc)
	ov := &gpaPlannerOverlay{
		useCredits: cg.Valid,
	}
	ov.resetWeightIdx(m)
	initial := domain.PlanGlobalGPA(stats, yc, ov.currentWeight(*m), 0, ov.useCredits)
	ov.targetAvg = initial.TargetAvg
	m.openOverlay(ov)
	return nil
}

func (o *gpaPlannerOverlay) resetWeightIdx(m *Model) {
	presets := m.diary.Settings.WeightPresets()
	o.weightIdx = 0
	for i, w := range presets {
		if w == 1.0 {
			o.weightIdx = i
			return
		}
	}
}

func (o *gpaPlannerOverlay) currentWeight(m Model) float64 {
	presets := m.diary.Settings.WeightPresets()
	if len(presets) == 0 {
		return 1.0
	}
	return presets[o.weightIdx%len(presets)]
}

func (o *gpaPlannerOverlay) targetStep(scale string) float64 {
	switch domain.NormalizeGradingScale(scale) {
	case domain.Scale100:
		return 1.0
	case domain.Scale10, domain.Scale12:
		return 0.25
	default:
		return 0.10
	}
}

func (o *gpaPlannerOverlay) maxRows(m Model) int {
	return max(5, min(10, m.height-21))
}

func (o *gpaPlannerOverlay) computePlan(m Model) (domain.GlobalGPAPlan, domain.YearConfig, domain.CreditGPASummary) {
	stats := m.cachedSubjectStatsFor(m.periodFilter, "", m.includeDrafts, m.now())
	yc := m.diary.EffectiveYearConfig(m.periodFilter)
	cg := domain.CreditWeightedGPA(stats, yc)
	plan := domain.PlanGlobalGPA(stats, yc, o.currentWeight(m), o.targetAvg, o.useCredits)
	return plan, yc, cg
}

type plannerHeaderLayout struct {
	rendered   string
	overallX0  int
	overallX1  int
	creditX0   int
	creditX1   int
	headerRowY int
}

func (o *gpaPlannerOverlay) buildHeaderLayout(m Model, plan domain.GlobalGPAPlan, boxW int) plannerHeaderLayout {
	innerW := max(24, boxW-6)
	overallLbl := m.tr.Planner.ModeOverall
	creditLbl := m.tr.Planner.ModeCredit
	if innerW < 46 {
		overallLbl = "AVG"
		creditLbl = "CR"
	}

	modeOverall := m.theme.TabInactive.Render(overallLbl)
	modeCredit := m.theme.TabInactive.Render(creditLbl)
	if plan.UseCredits {
		modeCredit = m.theme.TabActive.Render(creditLbl)
	} else {
		modeOverall = m.theme.TabActive.Render(overallLbl)
	}

	ovW := lipgloss.Width(modeOverall)
	crW := lipgloss.Width(modeCredit)
	titleMax := max(8, innerW-ovW-crW-3)
	titlePart := m.theme.SectionTitle.Render(truncate(m.tr.Planner.Modal, titleMax))

	x := layoutLeftPad + 3 + lipgloss.Width(titlePart) + 2

	return plannerHeaderLayout{
		rendered:   lipgloss.JoinHorizontal(lipgloss.Center, titlePart, "  ", modeOverall, " ", modeCredit),
		overallX0:  x,
		overallX1:  x + ovW,
		creditX0:   x + ovW + 1,
		creditX1:   x + ovW + 1 + crW,
		headerRowY: m.contentStartY() + 2,
	}
}

func (o *gpaPlannerOverlay) summaryBlock(m Model, plan domain.GlobalGPAPlan, yc domain.YearConfig, cg domain.CreditGPASummary, innerW int) string {
	scale := yc.GradingScale
	topLbl := domain.FormatGradeValue(plan.TopMark100, scale)
	var b strings.Builder

	hdr := fmt.Sprintf(
		m.tr.Planner.HeaderFmt,
		domain.FormatAverage(plan.CurrentAvg, scale),
		domain.FormatAverage(plan.TargetAvg, scale),
		domain.FormatWeight(plan.GradeWeight),
		topLbl,
	)
	b.WriteString(m.theme.TierStyle(plan.CurrentTier).Render(truncate(hdr, innerW)))
	b.WriteByte('\n')

	switch {
	case plan.AlreadyMet:
		b.WriteString(m.theme.StatusOK.Render(truncate(m.tr.Planner.AlreadyMet, innerW)))
	case plan.Reachable && len(plan.GreedyPlan) > 0:
		steps := make([]string, 0, len(plan.GreedyPlan))
		for _, st := range plan.GreedyPlan {
			steps = append(steps, fmt.Sprintf("%d× %s", st.Count, st.Subject))
		}
		line := fmt.Sprintf(
			m.tr.Planner.GreedyPlanFmt,
			plan.TotalMarksReq, topLbl,
			domain.FormatAverage(plan.ProjectedAvg, scale),
			strings.Join(steps, " + "),
		)
		b.WriteString(m.theme.StatusOK.Render(truncate(line, innerW)))
	default:
		line := fmt.Sprintf(m.tr.Planner.UnreachableFmt, domain.FormatAverage(plan.ProjectedAvg, scale))
		b.WriteString(m.theme.StatusErr.Render(truncate(line, innerW)))
	}

	if !cg.Valid {
		b.WriteByte('\n')
		b.WriteString(m.theme.Muted.Render(truncate(m.tr.Planner.NoCreditsNote, innerW)))
	}
	return b.String()
}

func (o *gpaPlannerOverlay) colWidths(innerW int, useCredits bool) (subjW, avgW, credW, impactW, soloW int) {
	if innerW < 52 {
		avgW = 6
		impactW = 8
		soloW = 8
		if useCredits {
			credW = 5
		}
		subjW = max(8, innerW-2-avgW-credW-impactW-soloW)
		return subjW, avgW, credW, impactW, soloW
	}
	avgW = 8
	impactW = 10
	soloW = 11
	if useCredits {
		credW = 7
	}
	subjW = max(12, innerW-2-avgW-credW-impactW-soloW)
	return subjW, avgW, credW, impactW, soloW
}

func (o *gpaPlannerOverlay) tableHeader(m Model, innerW int, useCredits bool) string {
	subjW, avgW, credW, impactW, soloW := o.colWidths(innerW, useCredits)
	cols := []string{
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.Cols.Subject, subjW-1)),
		lipgloss.NewStyle().Width(avgW).Render(truncate(m.tr.Cols.Avg, avgW-1)),
	}
	if credW > 0 {
		cols = append(cols, lipgloss.NewStyle().Width(credW).Render(truncate(m.tr.Cols.Credits, credW-1)))
	}
	cols = append(cols,
		lipgloss.NewStyle().Width(impactW).Render(truncate(m.tr.Planner.ColImpact, impactW-1)),
		lipgloss.NewStyle().Width(soloW).Render(truncate(m.tr.Planner.ColSolo, soloW-1)),
	)
	return m.theme.TableHeader.Render(lipgloss.JoinHorizontal(lipgloss.Top, cols...))
}

func (o *gpaPlannerOverlay) firstRowY(m Model) int {
	boxW := m.boxWidth(90)
	innerW := max(24, boxW-6)
	plan, yc, cg := o.computePlan(m)
	hdr := o.buildHeaderLayout(m, plan, boxW)
	sumBlock := o.summaryBlock(m, plan, yc, cg, innerW)
	tblHdr := o.tableHeader(m, innerW, plan.UseCredits)
	return m.overlayBodyStartY(hdr.rendered) + lipgloss.Height(sumBlock) + 1 + lipgloss.Height(tblHdr)
}

func (o *gpaPlannerOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	plan, yc, cg := o.computePlan(*m)
	spec := yc.ScaleSpec()
	step := o.targetStep(yc.GradingScale)
	if len(plan.Items) > 0 && o.cursor >= len(plan.Items) {
		o.cursor = len(plan.Items) - 1
	}

	switch msg.String() {
	case "esc", "q", "G":
		m.closeOverlay()

	case "up", "k":
		if o.cursor > 0 {
			o.cursor--
		}

	case "down", "j":
		if o.cursor < len(plan.Items)-1 {
			o.cursor++
		}

	case "tab":
		if !cg.Valid {
			m.setStatus(m.tr.Planner.NoCreditsNote, true)
			return nil
		}
		o.useCredits = !o.useCredits
		o.cursor = 0

	case "+", "=":
		o.targetAvg = math.Min(float64(spec.Max), math.Round((o.targetAvg+step)*100)/100)

	case "-", "_":
		o.targetAvg = math.Max(float64(spec.Min), math.Round((o.targetAvg-step)*100)/100)

	case "w":
		if presets := m.diary.Settings.WeightPresets(); len(presets) > 0 {
			o.weightIdx = (o.weightIdx + 1) % len(presets)
		}

	case "W":
		m.cycleWeightProfile()
		o.resetWeightIdx(m)

	case "enter":
		if len(plan.Items) > 0 && o.cursor < len(plan.Items) {
			return m.openCalculatorForSubject(plan.Items[o.cursor].Subject, false)
		}
	}
	return nil
}

func (o *gpaPlannerOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *gpaPlannerOverlay) SyncTheme(*Model)                  {}
func (o *gpaPlannerOverlay) Footer(m Model) string             { return m.tr.Planner.Footer }

func (o *gpaPlannerOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	plan, _, _ := o.computePlan(*m)
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < len(plan.Items)-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *gpaPlannerOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	plan, _, cg := o.computePlan(*m)
	boxW := m.boxWidth(90)
	hdr := o.buildHeaderLayout(*m, plan, boxW)
	if msg.Y == hdr.headerRowY {
		if msg.X >= hdr.overallX0 && msg.X < hdr.overallX1 {
			o.useCredits = false
			o.cursor = 0
			return nil
		}
		if msg.X >= hdr.creditX0 && msg.X < hdr.creditX1 {
			if !cg.Valid {
				m.setStatus(m.tr.Planner.NoCreditsNote, true)
				return nil
			}
			o.useCredits = true
			o.cursor = 0
			return nil
		}
	}

	if len(plan.Items) == 0 {
		return nil
	}
	start, end := visibleWindow(len(plan.Items), o.cursor, o.maxRows(*m))
	relRow := msg.Y - o.firstRowY(*m)
	if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
		alreadySel := o.cursor == idx
		o.cursor = idx
		if alreadySel {
			return m.openCalculatorForSubject(plan.Items[idx].Subject, false)
		}
	}
	return nil
}

func (o *gpaPlannerOverlay) View(m Model) string {
	plan, yc, cg := o.computePlan(m)
	scale := yc.GradingScale
	topLbl := domain.FormatGradeValue(plan.TopMark100, scale)

	boxW := m.boxWidth(90)
	innerW := max(24, boxW-6)
	hdr := o.buildHeaderLayout(m, plan, boxW)

	if len(plan.Items) == 0 {
		return m.renderOverlayFrame(boxW, hdr.rendered, m.theme.Muted.Render(m.tr.Planner.NoData))
	}

	var body strings.Builder
	body.WriteString(o.summaryBlock(m, plan, yc, cg, innerW))
	body.WriteString("\n\n")
	body.WriteString(o.tableHeader(m, innerW, plan.UseCredits))
	body.WriteByte('\n')

	subjW, avgW, credW, impactW, soloW := o.colWidths(innerW, plan.UseCredits)
	cur := max(0, min(len(plan.Items)-1, o.cursor))
	start, end := visibleWindow(len(plan.Items), cur, o.maxRows(m))

	for i := start; i < end; i++ {
		it := plan.Items[i]
		sel := i == cur
		prefix := "  "
		if sel {
			prefix = "▸ "
		}

		deltaStr := fmt.Sprintf("%+.3f", it.MetricDelta)
		if scale == domain.Scale100 {
			deltaStr = fmt.Sprintf("%+.2f%%", it.MetricDelta)
		}
		deltaStyle := m.theme.Muted
		if it.MetricDelta > 0.0005 {
			deltaStyle = m.theme.StatusOK
		}

		soloStr := "—"
		soloStyle := m.theme.Muted
		switch {
		case plan.AlreadyMet:
			soloStr = m.tr.Calc.ReachedTag
			soloStyle = m.theme.StatusOK
		case it.SoloNeeded > 0:
			soloStr = fmt.Sprintf(m.tr.Planner.SoloNeedFmt, it.SoloNeeded, topLbl)
			soloStyle = m.theme.TierStyle(2)
		}

		cols := []string{
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(subjW, sel, nil).Render(truncate(it.Subject, max(4, subjW-2))),
			m.theme.Cell(avgW, sel, nil).Render(truncate(domain.FormatAverage(it.CurrentAvg, scale), avgW-1)),
		}
		if credW > 0 {
			cols = append(cols, m.theme.Cell(credW, sel, nil).Render(truncate(domain.FormatCredits(it.Credits), credW-1)))
		}
		cols = append(cols,
			m.theme.Cell(impactW, sel, &deltaStyle).Render(truncate(deltaStr, impactW-1)),
			m.theme.Cell(soloW, sel, &soloStyle).Render(truncate(soloStr, soloW-1)),
		)
		body.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, cols...))
		body.WriteByte('\n')
	}

	if end < len(plan.Items) || start > 0 {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(plan.Items))))
	}
	return m.renderOverlayFrame(boxW, hdr.rendered, body.String())
}
