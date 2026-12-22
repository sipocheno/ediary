package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

func (m Model) formatCompactTarget(req domain.TargetRequirement, scale string) (string, *lipgloss.Style) {
	if req.Reached {
		st := m.theme.StatusOK
		return m.tr.Calc.ReachedTag, &st
	}
	if req.NeedTop > 0 {
		return fmt.Sprintf("+%d×«%s»", req.NeedTop, domain.FormatGradeValue(req.TopMark100, scale)), nil
	}
	st := m.theme.Muted
	return "—", &st
}

func (m Model) statsColWidths() (compact bool, subjW, avgW, finalW, driftW, toTopW, trendW, barColW int) {
	avail := m.availableContentWidth()
	if !m.isCompact() {
		avgW, finalW, driftW, toTopW, trendW = 7, 7, 7, 10, 10
		fixed := 2 + avgW + finalW + driftW + 10 + 10 + toTopW + trendW
		extra := max(0, avail-fixed-17-14)
		subjW = min(30, 17+extra/2)
		barColW = min(28, 14+extra-(subjW-17))
		return false, subjW, avgW, finalW, driftW, toTopW, trendW, barColW
	}
	if avail >= 59 {
		return true, 16, 7, 6, 7, 10, 10, 0
	}
	return true, 12, 6, 5, 6, 8, 7, 0
}

func (m Model) statsTableHeader() string {
	compact, subjW, avgW, finalW, driftW, toTopW, trendW, barColW := m.statsColWidths()
	t := m.diary.EffectiveYearConfig(m.periodFilter).Thresholds
	if compact {
		header := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(2).Render(""),
			lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.Cols.Subject, subjW-1)),
			lipgloss.NewStyle().Width(avgW).Render(truncate(m.tr.Cols.Avg, avgW-1)),
			lipgloss.NewStyle().Width(finalW).Render(truncate(m.tr.Cols.Final, finalW-1)),
			lipgloss.NewStyle().Width(driftW).Render(truncate(m.tr.Cols.Drift, driftW-1)),
			lipgloss.NewStyle().Width(toTopW).Render(truncate(fmt.Sprintf(m.tr.Cols.ToFmt, t[2]), toTopW-1)),
			lipgloss.NewStyle().Width(trendW).Render(truncate(m.tr.Cols.Trend, trendW-1)),
		)
		return m.theme.TableHeader.Render(header)
	}
	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(subjW).Render(m.tr.Cols.Subject),
		lipgloss.NewStyle().Width(avgW).Render(m.tr.Cols.Avg),
		lipgloss.NewStyle().Width(finalW).Render(m.tr.Cols.Final),
		lipgloss.NewStyle().Width(driftW).Render(m.tr.Cols.Drift),
		lipgloss.NewStyle().Width(10).Render(truncate(fmt.Sprintf(m.tr.Cols.ToFmt, t[0]), 9)),
		lipgloss.NewStyle().Width(10).Render(truncate(fmt.Sprintf(m.tr.Cols.ToFmt, t[1]), 9)),
		lipgloss.NewStyle().Width(toTopW).Render(truncate(fmt.Sprintf(m.tr.Cols.ToFmt, t[2]), toTopW-1)),
		lipgloss.NewStyle().Width(trendW).Render(m.tr.Cols.Trend),
		lipgloss.NewStyle().Width(barColW).Render(m.tr.Cols.Progress),
	)
	return m.theme.TableHeader.Render(header)
}

func (m Model) renderStats() string {
	if m.statsCompare {
		return m.renderStatsCompare()
	}
	if m.statsMatrix {
		return m.renderStatsMatrix()
	}

	var b strings.Builder
	now := m.now()
	yc := m.diary.EffectiveYearConfig(m.periodFilter)
	scale := yc.GradingScale
	spec := yc.ScaleSpec()
	stats := m.visibleSubjectStats(now)
	compact, subjW, avgW, finalW, driftW, toTopW, trendW, barColW := m.statsColWidths()
	maxLine := m.availableContentWidth()

	totalGrades := 0
	var sumW, totW int64
	for _, s := range stats {
		totalGrades += s.Count
		sumW += s.WeightedSum
		totW += s.TotalWeight
	}
	summaryAvg := 0.0
	if totW > 0 {
		summaryAvg = float64(sumW) / (float64(totW) * 100.0)
	}

	summary := fmt.Sprintf(
		m.tr.Stats.SummaryFmt,
		m.tr.PeriodLabel(m.periodFilter, yc.PeriodMode), totalGrades,
		domain.FormatAverage(summaryAvg, scale),
		m.tr.Stats.SortLabels[m.statsSort],
		m.draftsStateLabel(),
	)
	if cg := domain.CreditWeightedGPA(stats, yc); cg.Valid {
		summary += " • " + fmt.Sprintf(m.tr.Dash.CreditGPAFmt, domain.FormatAverage(cg.Avg, scale), domain.FormatCredits(cg.TotalCredits), cg.CoveredSubjects, cg.TotalSubjects)
	}
	b.WriteString(lipgloss.NewStyle().Bold(true).Render(truncate(summary, maxLine)))
	b.WriteString("\n\n")

	if len(stats) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.Stats.NoStats))
		return b.String()
	}

	b.WriteString(m.statsTableHeader())
	b.WriteByte('\n')

	start, end := visibleWindow(len(stats), m.statCursor, m.statsMaxRows())
	barLen := max(8, barColW-2)
	for i := start; i < end; i++ {
		s := stats[i]
		sel := i == m.statCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}

		driftText := "—"
		driftStyle := m.theme.Muted
		switch {
		case s.HasDrift:
			driftText = fmt.Sprintf("%+.2f", s.Drift30d)
			if s.Drift30d >= spec.DriftThreshold {
				driftStyle = m.theme.StatusOK
			} else if s.Drift30d <= -spec.DriftThreshold {
				driftStyle = m.theme.StatusErr
			}
		case len(s.Anomalies) > 0:
			driftText = "!"
			driftStyle = m.theme.Urgent
		}

		tierStyle := m.theme.TierStyle(s.Tier)
		finalMark := fmt.Sprintf("«%s»", domain.FormatGradeValue(s.PeriodGrade100, scale))
		if s.Frozen {
			finalMark += "*"
		}
		tTopText, tTopStyle := m.formatCompactTarget(s.Targets[2], scale)

		if compact {
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(subjW, sel, nil).Render(truncate(s.Subject, max(4, subjW-2))),
				m.theme.Cell(avgW, sel, nil).Render(truncate(domain.FormatAverage(s.Average, scale), avgW-1)),
				m.theme.Cell(finalW, sel, &tierStyle).Render(truncate(finalMark, finalW)),
				m.theme.Cell(driftW, sel, &driftStyle).Render(truncate(driftText, max(3, driftW-1))),
				m.theme.Cell(toTopW, sel, tTopStyle).Render(truncate(tTopText, max(4, toTopW-1))),
				m.theme.Cell(trendW, sel, &tierStyle).Render(truncate(Sparkline(s.Trend100, scale), max(4, trendW-1))),
			)
			b.WriteString(row)
			b.WriteByte('\n')
			continue
		}

		filled := max(0, min(barLen, int(domain.ScaleNormRatio(s.Average, scale)*float64(barLen))))
		bar := strings.Repeat("█", filled) + strings.Repeat("░", barLen-filled)
		t1Text, t1Style := m.formatCompactTarget(s.Targets[0], scale)
		t2Text, t2Style := m.formatCompactTarget(s.Targets[1], scale)

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(subjW, sel, nil).Render(truncate(s.Subject, subjW-2)),
			m.theme.Cell(avgW, sel, nil).Render(truncate(domain.FormatAverage(s.Average, scale), avgW-1)),
			m.theme.Cell(finalW, sel, &tierStyle).Render(truncate(finalMark, finalW)),
			m.theme.Cell(driftW, sel, &driftStyle).Render(driftText),
			m.theme.Cell(10, sel, t1Style).Render(truncate(t1Text, 9)),
			m.theme.Cell(10, sel, t2Style).Render(truncate(t2Text, 9)),
			m.theme.Cell(toTopW, sel, tTopStyle).Render(truncate(tTopText, toTopW-1)),
			m.theme.Cell(trendW, sel, &tierStyle).Render(Sparkline(s.Trend100, scale)),
			m.theme.Cell(barColW, sel, &tierStyle).Render(bar),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	selectedSubj := ""
	var selectedStat domain.SubjectStat
	if m.statCursor >= 0 && m.statCursor < len(stats) {
		selectedStat = stats[m.statCursor]
		selectedSubj = selectedStat.Subject
	}

	if selectedSubj != "" {
		b.WriteByte('\n')
		if meta, ok := m.diary.GetSubject(selectedSubj); ok && meta.HasMetadata() {
			var parts []string
			if selectedStat.PersonalGoal100 >= spec.MinGoal100 {
				goalLbl := domain.FormatGradeValue(selectedStat.PersonalGoal100, scale)
				switch {
				case selectedStat.GoalMet:
					parts = append(parts, fmt.Sprintf(m.tr.Dash.GoalMetTag, goalLbl))
				case selectedStat.GoalNeedTop > 0:
					parts = append(parts, fmt.Sprintf(m.tr.Dash.GoalMissFmt, goalLbl, selectedStat.GoalNeedTop, domain.FormatGradeValue(spec.QuickMarks100[3], scale)))
				default:
					parts = append(parts, fmt.Sprintf("%s «%s»: %s", m.tr.Cols.Target, goalLbl, m.tr.Calc.Unreachable))
				}
			}
			if meta.Credits > 0 {
				parts = append(parts, fmt.Sprintf(m.tr.SubjectCard.CreditsBadgeFmt, domain.FormatCredits(meta.Credits)))
			}
			if domain.NormalizeSyllabusMode(meta.SyllabusMode) == domain.SyllabusModeCategories {
				parts = append(parts, m.tr.SubjectCard.SyllabusBadgeFmt)
			}
			if meta.DropLowest > 0 {
				parts = append(parts, fmt.Sprintf(m.tr.SubjectCard.DropBadgeFmt, meta.DropLowest))
			}
			if meta.Teacher != "" {
				parts = append(parts, fmt.Sprintf("%s: %s", m.tr.Cols.Teacher, meta.Teacher))
			}
			if meta.Notes != "" {
				parts = append(parts, meta.Notes)
			}
			line := fmt.Sprintf(m.tr.Stats.SubjectNoteLine, selectedSubj, strings.Join(parts, " • "))
			b.WriteString(m.theme.RowNormal.Render(truncate(line, maxLine)))
		} else {
			b.WriteString(m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.Stats.NoSubjectNote, selectedSubj), maxLine)))
		}
		b.WriteByte('\n')

		if selectedStat.UncategorizedCount > 0 {
			warn := strings.TrimSpace(fmt.Sprintf(m.tr.Calc.UncatWarnFmt, selectedStat.UncategorizedCount))
			b.WriteString(m.theme.Soon.Render("  " + truncate(warn, max(12, maxLine-2))))
			b.WriteByte('\n')
		}

		analyticsParts := []string{
			fmt.Sprintf(m.tr.Stats.DriftAlertLineFmt, selectedSubj, selectedStat.AvgWeight, selectedStat.HeavyWeightPct),
		}
		if selectedStat.HasDrift {
			analyticsParts = append(analyticsParts, fmt.Sprintf(m.tr.Stats.WeightProfileFmt,
				selectedStat.Drift30d,
				domain.FormatAverage(selectedStat.Recent30dAvg, scale),
				domain.FormatAverage(selectedStat.PriorAvg, scale),
			))
		}
		if len(selectedStat.Anomalies) > 0 {
			w := selectedStat.Anomalies[0]
			analyticsParts = append(analyticsParts, fmt.Sprintf(m.tr.Stats.AnomalyTagFmt,
				len(selectedStat.Anomalies),
				domain.FormatGradeValue(w.Value100, scale),
				domain.FormatWeight(w.Weight),
				w.Date, w.Impact,
			))
		}
		analyticsStyle := m.theme.Muted
		if (selectedStat.HasDrift && selectedStat.Drift30d <= -spec.DriftThreshold) || len(selectedStat.Anomalies) > 0 {
			analyticsStyle = m.theme.Soon
		}
		b.WriteString(analyticsStyle.Render(truncate(strings.Join(analyticsParts, " • "), maxLine)))
		b.WriteByte('\n')

		if cats := m.cachedCategoryStats(selectedSubj); len(cats) > 0 {
			catParts := make([]string, 0, len(cats))
			for _, c := range cats {
				catParts = append(catParts, fmt.Sprintf("%s %s (%d)", m.tr.FormatGradeCategoryShort(c.Category), domain.FormatAverage(c.Average, scale), c.Count))
			}
			b.WriteString(m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.Grades.CatBreakdownLineFmt, selectedSubj, strings.Join(catParts, " • ")), maxLine)))
			b.WriteByte('\n')
		}
	}

	b.WriteByte('\n')
	b.WriteString(m.renderWeeklyChart(selectedSubj))
	b.WriteByte('\n')

	return b.String()
}

func (m Model) statsCompareLabels() (colA, colB string) {
	if m.statsCompareYears {
		if yA, yB, ok := m.compareYearPair(); ok {
			return yA, yB
		}
		return "—", "—"
	}
	yc := m.diary.ActiveYearConfig()
	pA, pB := m.comparePeriodPair()
	return m.tr.PeriodShort(pA, yc.PeriodMode), m.tr.PeriodShort(pB, yc.PeriodMode)
}

func (m Model) statsCompareColWidths() (subjW, colW, deltaW int) {
	maxLine := m.availableContentWidth()
	colW = 11
	deltaW = 14
	if maxLine < 56 {
		colW = 8
		deltaW = 10
	}
	subjW = min(34, max(12, maxLine-2-colW*2-deltaW))
	return subjW, colW, deltaW
}

func (m Model) statsCompareTableHeader() string {
	colA, colB := m.statsCompareLabels()
	subjW, colW, deltaW := m.statsCompareColWidths()
	return m.theme.TableHeader.Render(lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.Cols.Subject, subjW-1)),
		lipgloss.NewStyle().Width(colW).Render(truncate(colA, colW-1)),
		lipgloss.NewStyle().Width(colW).Render(truncate(colB, colW-1)),
		lipgloss.NewStyle().Width(deltaW).Render(truncate(m.tr.Cols.Delta, deltaW-1)),
	))
}

func (m Model) renderStatsCompare() string {
	yc := m.diary.ActiveYearConfig()
	scale := yc.GradingScale
	maxLine := m.availableContentWidth()
	colA, colB := m.statsCompareLabels()

	var b strings.Builder
	if m.statsCompareYears {
		if _, _, ok := m.compareYearPair(); !ok {
			b.WriteString(m.theme.SectionTitle.Render(truncate(fmt.Sprintf(m.tr.Stats.CompareYearsTitleFmt, "—", "—"), maxLine)))
			b.WriteString("\n\n")
			b.WriteString(m.theme.Muted.Render(m.tr.Stats.CompareYearsEmpty))
			return b.String()
		}
		title := fmt.Sprintf(m.tr.Stats.CompareYearsTitleFmt, colA, colB)
		b.WriteString(m.theme.SectionTitle.Render(truncate(title, maxLine)))
	} else {
		title := fmt.Sprintf(m.tr.Stats.CompareTitleFmt, colA, colB)
		b.WriteString(m.theme.SectionTitle.Render(truncate(title, maxLine)))
	}
	b.WriteString("\n\n")

	rows := m.compareRows(m.now())
	if len(rows) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.Stats.CompareEmpty))
		return b.String()
	}

	b.WriteString(m.statsCompareTableHeader())
	b.WriteByte('\n')

	subjW, colW, deltaW := m.statsCompareColWidths()
	scaleA := scale
	scaleB := scale
	if m.statsCompareYears {
		if yA, yB, ok := m.compareYearPair(); ok {
			scaleA = m.diary.YearConfigFor(yA).GradingScale
			scaleB = m.diary.YearConfigFor(yB).GradingScale
		}
	}

	start, end := visibleWindow(len(rows), m.statCursor, m.statsMaxRows())
	for i := start; i < end; i++ {
		r := rows[i]
		sel := i == m.statCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		aStr, bStr, dStr := "—", "—", "—"
		dStyle := m.theme.Muted
		if r.HasA {
			aStr = domain.FormatAverage(r.AvgA, scaleA)
		}
		if r.HasB {
			bStr = domain.FormatAverage(r.AvgB, scaleB)
		}
		if r.HasA && r.HasB && scaleA == scaleB {
			switch {
			case r.Delta > 0.005:
				dStr = fmt.Sprintf("%+.2f ↑", r.Delta)
				dStyle = m.theme.StatusOK
			case r.Delta < -0.005:
				dStr = fmt.Sprintf("%+.2f ↓", r.Delta)
				dStyle = m.theme.StatusErr
			default:
				dStr = "0.00 →"
			}
		}
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(subjW, sel, nil).Render(truncate(r.Subject, max(6, subjW-2))),
			m.theme.Cell(colW, sel, nil).Render(truncate(aStr, max(4, colW-1))),
			m.theme.Cell(colW, sel, nil).Render(truncate(bStr, max(4, colW-1))),
			m.theme.Cell(deltaW, sel, &dStyle).Render(truncate(dStr, max(4, deltaW-1))),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}
	return b.String()
}

func (m Model) statsMatrixColWidths() (compact bool, subjW, pW, yrW, annW, goalW int) {
	avail := m.availableContentWidth()
	yc := m.diary.ActiveYearConfig()
	pCount := yc.PeriodCount()

	if !m.isCompact() {
		pW = 14
		if yc.GradingScale == domain.Scale100 {
			pW = 16
		}
		yrW, annW, goalW = 9, 8, 9
		fixed := 2 + pCount*pW + yrW + annW + goalW
		if fixed+16 <= avail {
			return false, min(32, avail-fixed), pW, yrW, annW, goalW
		}
		yrW, annW, goalW = 8, 7, 8
		pW = max(10, (avail-2-14-yrW-annW-goalW)/max(1, pCount))
		return false, 14, pW, yrW, annW, goalW
	}
	if avail >= 61 {
		pW = 6
		if yc.GradingScale == domain.Scale100 {
			pW = 7
		}
		subjW = max(10, min(15, avail-2-pCount*pW-7-6-7))
		return true, subjW, pW, 7, 6, 7
	}
	pW = 5
	if yc.GradingScale == domain.Scale100 {
		pW = 6
	}
	subjW = max(8, min(11, avail-2-pCount*pW-6-5))
	return true, subjW, pW, 6, 5, 0
}

func (m Model) statsMatrixTableHeader() string {
	_, subjW, pW, yrW, annW, goalW := m.statsMatrixColWidths()
	yc := m.diary.ActiveYearConfig()
	pCount := yc.PeriodCount()
	cols := []string{
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.Cols.Subject, subjW-1)),
	}
	for i := range pCount {
		cols = append(cols, lipgloss.NewStyle().Width(pW).Render(m.tr.PeriodShort(i+1, yc.PeriodMode)))
	}
	cols = append(cols,
		lipgloss.NewStyle().Width(yrW).Render(truncate(m.tr.Cols.YearAvg, yrW-1)),
		lipgloss.NewStyle().Width(annW).Render(truncate(m.tr.Cols.Annual, annW-1)),
	)
	if goalW > 0 {
		cols = append(cols, lipgloss.NewStyle().Width(goalW).Render(truncate(m.tr.Cols.Target, goalW-1)))
	}
	return m.theme.TableHeader.Render(lipgloss.JoinHorizontal(lipgloss.Top, cols...))
}

func (m Model) renderStatsMatrix() string {
	var b strings.Builder
	yc := m.diary.ActiveYearConfig()
	scale := yc.GradingScale
	spec := yc.ScaleSpec()
	rows := m.visibleAnnualMatrix()
	compact, subjW, pW, yrW, annW, goalW := m.statsMatrixColWidths()
	maxLine := m.availableContentWidth()

	finalsAvg, weightedAvg := domain.AnnualSummaryAverages(rows)

	summary := fmt.Sprintf(
		m.tr.Stats.MatrixHeaderFmt,
		m.tr.PeriodModeLabel(yc.PeriodMode),
		len(rows),
		domain.FormatAverage(finalsAvg, scale),
		domain.FormatAverage(weightedAvg, scale),
		m.draftsStateLabel(),
	)
	if annCG := domain.AnnualCreditGPA(rows, yc); annCG.Valid {
		summary += " • " + fmt.Sprintf(m.tr.Dash.CreditGPAFmt, domain.FormatAverage(annCG.Avg, scale), domain.FormatCredits(annCG.TotalCredits), annCG.CoveredSubjects, annCG.TotalSubjects)
	}
	b.WriteString(lipgloss.NewStyle().Bold(true).Render(truncate(summary, maxLine)))
	b.WriteString("\n\n")

	if len(rows) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.Stats.NoStats))
		return b.String()
	}

	b.WriteString(m.statsMatrixTableHeader())
	b.WriteByte('\n')

	start, end := visibleWindow(len(rows), m.statCursor, m.statsMaxRows())
	for i := start; i < end; i++ {
		r := rows[i]
		sel := i == m.statCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}

		cols := make([]string, 0, len(r.Periods)+5)
		cols = append(cols,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(subjW, sel, nil).Render(truncate(r.Subject, max(4, subjW-2))),
		)
		for _, c := range r.Periods {
			if !c.HasData && !c.Frozen {
				st := m.theme.Muted
				cols = append(cols, m.theme.Cell(pW, sel, &st).Render("—"))
				continue
			}
			cellScale := c.GradingScale
			if cellScale == "" {
				cellScale = scale
			}
			st := m.theme.TierStyle(c.Tier)
			lock := ""
			if c.Frozen {
				lock = "*"
			}
			mark := domain.FormatGradeValue(c.PeriodGrade100, cellScale)
			valText := fmt.Sprintf("%s%s (%s)", mark, lock, domain.FormatAverage(c.Average, cellScale))
			if compact {
				if pW <= 6 && cellScale == domain.Scale100 {
					valText = fmt.Sprintf("%s%s", mark, lock)
				} else {
					valText = fmt.Sprintf("«%s»%s", mark, lock)
				}
			}
			cols = append(cols, m.theme.Cell(pW, sel, &st).Render(truncate(valText, max(4, pW-1))))
		}

		if r.HasAnnual {
			annStyle := m.theme.TierStyle(r.AnnualTier)
			annVal := fmt.Sprintf("«%s»", domain.FormatGradeValue(r.AnnualGrade100, scale))
			if compact && scale == domain.Scale100 && annW <= 6 {
				annVal = domain.FormatGradeValue(r.AnnualGrade100, scale)
			}
			cols = append(cols,
				m.theme.Cell(yrW, sel, nil).Render(truncate(domain.FormatAverage(r.YearWeighted, scale), yrW-1)),
				m.theme.Cell(annW, sel, &annStyle).Render(truncate(annVal, annW)),
			)
		} else {
			mu := m.theme.Muted
			cols = append(cols,
				m.theme.Cell(yrW, sel, &mu).Render("—"),
				m.theme.Cell(annW, sel, &mu).Render("—"),
			)
		}

		if goalW > 0 {
			goalText := "—"
			goalAccent := m.theme.Muted
			if r.HasAnnual && r.PersonalGoal100 >= spec.MinGoal100 {
				gLbl := domain.FormatGradeValue(r.PersonalGoal100, scale)
				if r.AnnualGrade100 >= r.PersonalGoal100 {
					goalText = fmt.Sprintf("★«%s»", gLbl)
					goalAccent = m.theme.StatusOK
				} else {
					goalText = fmt.Sprintf("→«%s»", gLbl)
					goalAccent = m.theme.Soon
				}
			}
			cols = append(cols, m.theme.Cell(goalW, sel, &goalAccent).Render(truncate(goalText, goalW-1)))
		}

		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, cols...))
		b.WriteByte('\n')
	}

	if end < len(rows) || start > 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(rows))))
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(truncate(m.tr.Stats.MatrixFooterFmt, maxLine)))
	b.WriteByte('\n')
	return b.String()
}
