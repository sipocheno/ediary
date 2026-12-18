package tui

import (
	"fmt"
	"strings"

	"ediary/internal/domain"
)

// renderWeeklyChart draws a multi-row half-block bar chart of weekly average progression (2.0..5.0).
func (m Model) renderWeeklyChart(selectedSubject string) string {
	boxW := m.boxWidth(92)
	const colWidth = 7
	maxWeeks := max(3, (boxW-12)/colWidth)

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

	points := m.diary.WeeklyAverages(m.quarterFilter, scopeSubject, maxWeeks, m.includeDrafts)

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

	// Seven rows spanning 2.0 to 5.0 in 0.5 steps, with 0.25 half-block resolution.
	const chartRows = 7
	for r := chartRows - 1; r >= 0; r-- {
		topVal := 2.0 + float64(r)*0.5
		lowVal := topVal - 0.5

		b.WriteString(m.theme.Muted.Render(fmt.Sprintf("%3.1f │", topVal)))
		for _, pt := range points {
			val := chartPointValue(pt, m.chartCumulative)
			sum, weight := pt.CumSum, pt.CumWeight
			if !m.chartCumulative {
				sum, weight = pt.WeekSum, pt.WeekWeight
			}
			qGrade := domain.QuarterGrade(sum, weight, m.diary.Settings)
			barStyle := m.theme.GradeStyle(qGrade)

			b.WriteString("  ")
			switch {
			case val >= topVal-0.125:
				b.WriteString(barStyle.Render("███"))
			case val >= lowVal+0.125:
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
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(" %-5s ", pt.Label)))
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
		qGrade := domain.QuarterGrade(sum, weight, m.diary.Settings)
		b.WriteString(m.theme.GradeStyle(qGrade).Render(fmt.Sprintf(" %4.2f  ", val)))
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
