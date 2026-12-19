package tui

import (
	"fmt"
	"strings"

	"ediary/internal/domain"
)

func formatChartYLabel(val float64, scale string, maxVal float64) string {
	switch {
	case scale == domain.Scale100:
		return fmt.Sprintf("%3.0f │", val)
	case maxVal >= 10:
		return fmt.Sprintf("%4.1f│", val)
	default:
		return fmt.Sprintf("%3.1f │", val)
	}
}

// renderWeeklyChart draws a scale-aware multi-row half-block bar chart of weekly average progression.
func (m Model) renderWeeklyChart(selectedSubject string) string {
	boxW := m.boxWidth(92)
	const colWidth = 7
	maxWeeks := max(3, (boxW-12)/colWidth)

	scale := m.diary.Settings.GradingScale
	spec := m.diary.Settings.ScaleSpec()

	scopeSubject := selectedSubject
	scopeLabel := selectedSubject
	if m.chartOverall || scopeSubject == "" {
		scopeSubject = ""
		scopeLabel = m.tr.ChartAllSubj
	}

	modeLabel := m.tr.ChartModeCum
	if !m.chartCumulative {
		modeLabel = m.tr.ChartModeWeek
	}

	points := m.cachedWeeklyAverages(scopeSubject, maxWeeks)

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(fmt.Sprintf(m.tr.ChartTitleFmt, scopeLabel, modeLabel)))

	if len(points) >= 2 {
		firstVal := chartPointValue(points[0], m.chartCumulative)
		lastVal := chartPointValue(points[len(points)-1], m.chartCumulative)
		delta := lastVal - firstVal
		b.WriteString("   ")
		switch {
		case delta > 0.005:
			b.WriteString(m.theme.StatusOK.Render(fmt.Sprintf("+%.2f ↑", delta)))
		case delta < -0.005:
			b.WriteString(m.theme.StatusErr.Render(fmt.Sprintf("%.2f ↓", delta)))
		default:
			b.WriteString(m.theme.Muted.Render("0.00 →"))
		}
	}
	b.WriteString("\n\n")

	if len(points) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.ChartEmpty))
		return m.theme.Box.Width(boxW).Render(b.String())
	}

	// Dynamic Y-axis driven by the active grading scale specification.
	chartRows := max(3, spec.ChartRows)
	step := spec.ChartStep
	for r := chartRows - 1; r >= 0; r-- {
		topVal := spec.ChartMin + float64(r)*step
		lowVal := topVal - step

		b.WriteString(m.theme.Muted.Render(formatChartYLabel(topVal, scale, spec.ChartMax)))
		for _, pt := range points {
			val := chartPointValue(pt, m.chartCumulative)
			sum, weight := pt.CumSum, pt.CumWeight
			if !m.chartCumulative {
				sum, weight = pt.WeekSum, pt.WeekWeight
			}
			tier := domain.ScaleTierFromWeighted(sum, weight, m.diary.Settings)
			barStyle := m.theme.TierStyle(tier)

			b.WriteString("  ")
			switch {
			case val >= topVal-step*0.25:
				b.WriteString(barStyle.Render("███"))
			case val >= lowVal+step*0.25:
				b.WriteString(barStyle.Render("▄▄▄"))
			default:
				b.WriteString("   ")
			}
			b.WriteString("  ")
		}
		b.WriteByte('\n')
	}

	// Horizontal axis.
	b.WriteString(m.theme.Muted.Render("    └"))
	b.WriteString(m.theme.Muted.Render(strings.Repeat("─", len(points)*colWidth+1)))
	b.WriteByte('\n')

	// Week start dates (DD.MM).
	b.WriteString("     ")
	for _, pt := range points {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(" %-6s", pt.Label)))
	}
	b.WriteByte('\n')

	// Exact average values beneath each bar.
	b.WriteString("     ")
	for _, pt := range points {
		val := chartPointValue(pt, m.chartCumulative)
		sum, weight := pt.CumSum, pt.CumWeight
		if !m.chartCumulative {
			sum, weight = pt.WeekSum, pt.WeekWeight
		}
		tier := domain.ScaleTierFromWeighted(sum, weight, m.diary.Settings)
		valStr := truncate(domain.FormatAverage(val, scale), 6)
		b.WriteString(m.theme.TierStyle(tier).Render(fmt.Sprintf(" %-6s", valStr)))
	}
	b.WriteString("\n\n")
	b.WriteString(m.theme.Muted.Render(m.tr.ChartHint))

	return m.theme.Box.Width(boxW).Render(b.String())
}

func chartPointValue(pt domain.WeeklyPoint, cumulative bool) float64 {
	if cumulative {
		return pt.CumulativeAvg
	}
	return pt.WeekAvg
}
