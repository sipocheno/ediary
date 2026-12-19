package storage

import (
	"fmt"
	"html"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

func gradeHexColor(grade int) string {
	switch {
	case grade >= 5:
		return "#059669"
	case grade == 4:
		return "#0284c7"
	case grade == 3:
		return "#d97706"
	default:
		return "#dc2626"
	}
}

func heatmapHexColor(level int) string {
	palette := [5]string{"#e5e7eb", "#9be9a8", "#40c463", "#30a14e", "#216e39"}
	return palette[max(0, min(4, level))]
}

func buildSubjectAvgSVG(stats []domain.SubjectStat, cfg domain.Settings) string {
	if len(stats) == 0 {
		return ""
	}
	const (
		width    = 680
		leftPad  = 160
		rightPad = 70
		rowH     = 28
		topPad   = 22
		botPad   = 22
	)
	barMaxW := width - leftPad - rightPad
	height := topPad + len(stats)*rowH + botPad

	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %d %d" width="100%%" style="max-width:%dpx;height:auto" role="img" aria-label="Subject averages">`, width, height, width)

	thresholds := []struct {
		val   float64
		color string
		label string
	}{
		{cfg.Threshold3, "#d97706", fmt.Sprintf("%.2f", cfg.Threshold3)},
		{cfg.Threshold4, "#0284c7", fmt.Sprintf("%.2f", cfg.Threshold4)},
		{cfg.Threshold5, "#059669", fmt.Sprintf("%.2f", cfg.Threshold5)},
	}
	for _, th := range thresholds {
		x := leftPad + int((th.val/5.0)*float64(barMaxW))
		fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="1" stroke-dasharray="3,3" opacity="0.65"/>`,
			x, topPad-4, x, height-botPad+4, th.color)
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="10" fill="%s" text-anchor="middle">%s</text>`,
			x, topPad-8, th.color, th.label)
	}

	for i, s := range stats {
		y := topPad + i*rowH
		bw := max(4, int((s.Average/5.0)*float64(barMaxW)))
		color := gradeHexColor(s.QuarterGrade)
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="12" fill="#1f2937" text-anchor="end">%s</text>`,
			leftPad-10, y+15, html.EscapeString(s.Subject))
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="16" rx="3" fill="#f3f4f6"/>`,
			leftPad, y+3, barMaxW)
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="16" rx="3" fill="%s"/>`,
			leftPad, y+3, bw, color)
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="11" font-weight="600" fill="%s">%.2f (%d)</text>`,
			leftPad+barMaxW+8, y+15, color, s.Average, s.QuarterGrade)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func buildDistributionSVG(dist [6]int, total int) string {
	if total == 0 {
		return ""
	}
	const (
		width  = 340
		height = 148
		left   = 36
		barMax = 210
	)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %d %d" width="100%%" style="max-width:%dpx;height:auto" role="img" aria-label="Grade distribution">`, width, height, width)
	row := 0
	for val := 5; val >= 1; val-- {
		if val == 1 && dist[1] == 0 {
			continue
		}
		y := 12 + row*26
		cnt := dist[val]
		pct := (cnt * 100) / total
		bw := (cnt * barMax) / total
		color := gradeHexColor(val)
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="12" font-weight="700" fill="%s" text-anchor="end">%d</text>`,
			left-8, y+14, color, val)
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="16" rx="3" fill="#f3f4f6"/>`, left, y+2, barMax)
		if bw > 0 {
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="16" rx="3" fill="%s"/>`, left, y+2, bw, color)
		}
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="11" fill="#4b5563">%d (%d%%)</text>`, left+barMax+8, y+14, cnt, pct)
		row++
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func buildHeatmapSVG(hm domain.StudyHeatmap, tr i18n.Catalog) string {
	const (
		cell   = 13
		gap    = 3
		left   = 34
		top    = 18
		height = top + 7*(cell+gap) + 8
	)
	width := left + hm.Weeks*(cell+gap) + 12

	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %d %d" width="100%%" style="max-width:%dpx;height:auto" role="img" aria-label="Study activity heatmap">`, width, height, width)

	var prevMonth time.Month
	for w, ws := range hm.WeekStarts {
		mo := ws.Month()
		if w == 0 && len(hm.WeekStarts) > 1 && hm.WeekStarts[1].Month() != mo {
			continue
		}
		if mo != prevMonth {
			x := left + w*(cell+gap)
			fmt.Fprintf(&b, `<text x="%d" y="12" font-size="10" fill="#6b7280">%s</text>`, x, html.EscapeString(tr.ShortMonths[mo-1]))
			prevMonth = mo
		}
	}

	for day := range 7 {
		if day == 0 || day == 2 || day == 4 {
			y := top + day*(cell+gap) + 10
			fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="9" fill="#6b7280" text-anchor="end">%s</text>`,
				left-6, y, html.EscapeString(tr.ShortWeekdays[day]))
		}
		for w := range hm.Weeks {
			c := hm.Columns[w][day]
			if c.Future {
				continue
			}
			x := left + w*(cell+gap)
			y := top + day*(cell+gap)
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" rx="2" fill="%s"><title>%s: %dm</title></rect>`,
				x, y, cell, cell, heatmapHexColor(c.Level), html.EscapeString(c.Date), c.Minutes)
		}
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// buildHTMLBytes produces a standalone zero-JS HTML report with embedded SVG charts and print-to-PDF styling.
func buildHTMLBytes(d *domain.Diary, quarter int, includeDrafts bool, now time.Time, tr i18n.Catalog) []byte {
	if now.IsZero() {
		now = time.Now()
	}
	stats := d.SubjectStats(quarter, "", includeDrafts, now)
	cats := d.CategoryStats(quarter, "", includeDrafts)
	att := d.AttendanceAnalytics(quarter)
	study := d.StudyAnalytics(now)
	hm := d.StudyHeatmap(now, 12, "")
	dist := d.GradeDistribution(quarter, includeDrafts)

	wSum, wTotal := d.OverallWeightedTotals(quarter, includeDrafts)
	overall := 0.0
	overallColor := "#64748b"
	if wTotal > 0 {
		overall = float64(wSum) / float64(wTotal)
		overallColor = gradeHexColor(domain.QuarterGrade(wSum, wTotal, d.Settings))
	}

	totalGrades := 0
	for v := 1; v <= 5; v++ {
		totalGrades += dist[v]
	}

	draftsState := tr.ReportDraftsExcl
	if includeDrafts {
		draftsState = tr.ReportDraftsIncl
	}

	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"" + html.EscapeString(tr.LangCode) + "\">\n<head>\n")
	b.WriteString("<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">\n")
	fmt.Fprintf(&b, "<title>ediary — %s (%s)</title>\n", html.EscapeString(d.Owner), html.EscapeString(tr.QuarterLabel(quarter)))
	b.WriteString(`<style>
:root{--bg:#f8fafc;--card:#ffffff;--ink:#0f172a;--muted:#64748b;--border:#e2e8f0;--accent:#4338ca;--ok:#059669;--warn:#d97706;--err:#dc2626}
*{box-sizing:border-box}
body{margin:0;padding:28px 20px;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;background:var(--bg);color:var(--ink);line-height:1.45}
.wrap{max-width:980px;margin:0 auto}
header{display:flex;flex-wrap:wrap;justify-content:space-between;align-items:baseline;border-bottom:2px solid var(--border);padding-bottom:12px;margin-bottom:20px}
h1{margin:0;font-size:24px;color:var(--accent)}
.meta{font-size:13px;color:var(--muted)}
.cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:12px;margin-bottom:20px}
.card{background:var(--card);border:1px solid var(--border);border-radius:10px;padding:14px 16px}
.card .lbl{font-size:12px;color:var(--muted);text-transform:uppercase;letter-spacing:.04em}
.card .val{font-size:22px;font-weight:700;margin-top:4px}
.grid2{display:grid;grid-template-columns:repeat(auto-fit,minmax(320px,1fr));gap:16px;margin-bottom:20px}
section{background:var(--card);border:1px solid var(--border);border-radius:10px;padding:16px 18px;margin-bottom:18px;break-inside:avoid}
h2{margin:0 0 12px;font-size:16px;color:var(--accent)}
table{width:100%;border-collapse:collapse;font-size:13px}
th,td{padding:7px 9px;border-bottom:1px solid var(--border);text-align:left}
th{font-weight:600;color:var(--muted);background:#f8fafc}
td.num,th.num{text-align:right;font-variant-numeric:tabular-nums}
.badge{display:inline-block;padding:2px 7px;border-radius:999px;font-size:11px;font-weight:600}
.b-ok{background:#d1fae5;color:#065f46}.b-warn{background:#fef3c7;color:#92400e}.b-err{background:#fee2e2;color:#991b1b}.b-info{background:#e0e7ff;color:#3730a3}
@media print{body{background:#fff;padding:0}.card,section{border-color:#cbd5e1;box-shadow:none}}
</style>
</head>
<body>
<div class="wrap">
`)

	fmt.Fprintf(&b, "<header><h1>%s — %s</h1><div class=\"meta\">%s: %s • %s: %.2f/%.2f/%.2f • %s: %s • %s: %s</div></header>\n",
		html.EscapeString(tr.AppTitle), html.EscapeString(d.Owner),
		html.EscapeString(tr.PeriodLabel), html.EscapeString(tr.QuarterLabel(quarter)),
		html.EscapeString(tr.ReportThresholds), d.Settings.Threshold3, d.Settings.Threshold4, d.Settings.Threshold5,
		html.EscapeString(tr.ReportDraftsMode), html.EscapeString(draftsState),
		html.EscapeString(tr.GeneratedLabel), html.EscapeString(now.Format("2006-01-02 15:04")),
	)

	// KPI summary cards.
	b.WriteString(`<div class="cards">`)
	fmt.Fprintf(&b, `<div class="card"><div class="lbl">%s</div><div class="val" style="color:%s">%.2f</div></div>`,
		html.EscapeString(tr.ReportOverallAvg), overallColor, overall)
	fmt.Fprintf(&b, `<div class="card"><div class="lbl">%s</div><div class="val">%d</div></div>`,
		html.EscapeString(tr.ColGrade), totalGrades)
	fmt.Fprintf(&b, `<div class="card"><div class="lbl">%s</div><div class="val" style="color:var(--err)">%d / %d</div></div>`,
		html.EscapeString(tr.RemarkWord), d.ActiveRemarkCount(quarter), d.RemarkCount(quarter))
	fmt.Fprintf(&b, `<div class="card"><div class="lbl">%s</div><div class="val">%d (%d)</div></div>`,
		html.EscapeString(tr.ModalAttendance), att.TotalLessons, att.AbsentLessons)
	fmt.Fprintf(&b, `<div class="card"><div class="lbl">%s</div><div class="val" style="color:var(--ok)">%s</div></div>`,
		html.EscapeString(tr.ColMinutes), html.EscapeString(tr.FormatDuration(study.TotalMinutes)))
	b.WriteString("</div>\n")

	// Visual charts.
	if len(stats) > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n", html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.ReportStatsSec, "# \n"))))
		b.WriteString(buildSubjectAvgSVG(stats, d.Settings))
		b.WriteString("</section>\n")
	}

	b.WriteString(`<div class="grid2">`)
	if totalGrades > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n", html.EscapeString(tr.DashDistribution))
		b.WriteString(buildDistributionSVG(dist, totalGrades))
		b.WriteString("</section>")
	}
	b.WriteString("<section>")
	fmt.Fprintf(&b, "<h2>%s</h2>\n", html.EscapeString(fmt.Sprintf(tr.HeatmapTitleFmt, hm.Weeks, tr.ChartAllSubj)))
	b.WriteString(buildHeatmapSVG(hm, tr))
	fmt.Fprintf(&b, `<div class="meta" style="margin-top:8px">%s</div>`,
		html.EscapeString(fmt.Sprintf(tr.HeatmapSummaryFmt, hm.ActiveDays, hm.Weeks, tr.FormatDuration(hm.TotalMinutes), tr.FormatDuration(hm.MaxMinutes))))
	b.WriteString("</section></div>\n")

	// Subject stats table.
	if len(stats) > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n<table><thead><tr><th>%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th><th>%s</th><th>%s</th></tr></thead><tbody>\n",
			html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.ReportStatsSec, "# \n"))),
			html.EscapeString(tr.ColSubject), html.EscapeString(tr.ColGrade), html.EscapeString(tr.ColAvg),
			html.EscapeString(tr.ColFinal), html.EscapeString(tr.ColDrift),
			html.EscapeString(fmt.Sprintf(tr.ColToFmt, d.Settings.Threshold4)),
			html.EscapeString(fmt.Sprintf(tr.ColToFmt, d.Settings.Threshold5)),
		)
		for _, s := range stats {
			driftStr := "—"
			if s.HasDrift {
				driftStr = fmt.Sprintf("%+.2f", s.Drift30d)
			}
			fmt.Fprintf(&b, "<tr><td>%s</td><td class=\"num\">%d</td><td class=\"num\">%.2f</td><td class=\"num\" style=\"font-weight:700;color:%s\">%d</td><td class=\"num\">%s</td><td>%s</td><td>%s</td></tr>\n",
				html.EscapeString(s.Subject), s.Count, s.Average, gradeHexColor(s.QuarterGrade), s.QuarterGrade,
				html.EscapeString(driftStr),
				html.EscapeString(formatMDTarget(s.Targets[1], tr)),
				html.EscapeString(formatMDTarget(s.Targets[2], tr)),
			)
		}
		b.WriteString("</tbody></table></section>\n")
	}

	// Category breakdown table.
	if len(cats) > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n<table><thead><tr><th>%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th></tr></thead><tbody>\n",
			html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.ReportCatSec, "# \n"))),
			html.EscapeString(tr.ColCategory), html.EscapeString(tr.ColGrade),
			html.EscapeString(tr.ColAvg), html.EscapeString(tr.ReportShareCol),
		)
		for _, c := range cats {
			fmt.Fprintf(&b, "<tr><td>%s</td><td class=\"num\">%d</td><td class=\"num\">%.2f</td><td class=\"num\">%d%%</td></tr>\n",
				html.EscapeString(tr.FormatGradeCategory(c.Category)), c.Count, c.Average, c.WeightSharePct)
		}
		b.WriteString("</tbody></table></section>\n")
	}

	// Q1-Q4 annual matrix when exporting all quarters.
	if quarter == 0 {
		matrix := d.AnnualMatrix("", includeDrafts)
		if len(matrix) > 0 {
			b.WriteString("<section>")
			fmt.Fprintf(&b, "<h2>%s</h2>\n<table><thead><tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th></tr></thead><tbody>\n",
				html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.ReportAnnualSec, "# \n"))),
				html.EscapeString(tr.ColSubject),
				html.EscapeString(fmt.Sprintf(tr.QuarterShortFmt, 1)),
				html.EscapeString(fmt.Sprintf(tr.QuarterShortFmt, 2)),
				html.EscapeString(fmt.Sprintf(tr.QuarterShortFmt, 3)),
				html.EscapeString(fmt.Sprintf(tr.QuarterShortFmt, 4)),
				html.EscapeString(tr.ColYearAvg), html.EscapeString(tr.ColAnnual),
			)
			for _, r := range matrix {
				fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td class=\"num\">%.2f</td><td class=\"num\" style=\"font-weight:700;color:%s\">%d</td></tr>\n",
					html.EscapeString(r.Subject),
					html.EscapeString(formatMDQuarterCell(r.Quarters[0])),
					html.EscapeString(formatMDQuarterCell(r.Quarters[1])),
					html.EscapeString(formatMDQuarterCell(r.Quarters[2])),
					html.EscapeString(formatMDQuarterCell(r.Quarters[3])),
					r.YearWeighted, gradeHexColor(r.AnnualGrade), r.AnnualGrade,
				)
			}
			b.WriteString("</tbody></table></section>\n")
		}
	}

	// Attendance table.
	attList := d.FilterAttendance(quarter, "")
	if len(attList) > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n<table><thead><tr><th>%s</th><th class=\"num\">%s</th><th>%s</th><th>%s</th><th class=\"num\">%s</th><th>%s</th></tr></thead><tbody>\n",
			html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.ReportAttSec, "# \n"))),
			html.EscapeString(tr.ColDate), html.EscapeString(tr.ColQuarter), html.EscapeString(tr.ColSubject),
			html.EscapeString(tr.ColStatus), html.EscapeString(tr.ColLessons), html.EscapeString(tr.ColReason),
		)
		for _, a := range attList {
			badgeCls := "b-info"
			switch a.Kind {
			case domain.AttendAbsent:
				badgeCls = "b-err"
			case domain.AttendLate:
				badgeCls = "b-warn"
			case domain.AttendExcused, domain.AttendSick:
				badgeCls = "b-ok"
			}
			fmt.Fprintf(&b, "<tr><td>%s</td><td class=\"num\">%d</td><td>%s</td><td><span class=\"badge %s\">%s</span></td><td class=\"num\">%d</td><td>%s</td></tr>\n",
				html.EscapeString(a.Date.Format("2006-01-02")), a.Quarter, html.EscapeString(a.Subject),
				badgeCls, html.EscapeString(tr.FormatAttendanceKind(a.Kind)), a.Lessons, html.EscapeString(a.Reason),
			)
		}
		b.WriteString("</tbody></table></section>\n")
	}

	// Remarks table.
	remarks := d.FilterRemarks(quarter, "")
	if len(remarks) > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n<table><thead><tr><th>%s</th><th class=\"num\">%s</th><th>%s</th><th>%s</th><th>%s</th></tr></thead><tbody>\n",
			html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.ReportRemarksSec, "# \n"))),
			html.EscapeString(tr.ColDate), html.EscapeString(tr.ColQuarter), html.EscapeString(tr.ColSubject),
			html.EscapeString(tr.ColStatus), html.EscapeString(tr.ColComment),
		)
		for _, r := range remarks {
			badge := `<span class="badge b-err">!</span>`
			if r.Resolved {
				badge = fmt.Sprintf(`<span class="badge b-ok">%s</span>`, html.EscapeString(tr.RemarkResolvedTag))
			}
			fmt.Fprintf(&b, "<tr><td>%s</td><td class=\"num\">%d</td><td>%s</td><td>%s</td><td>%s</td></tr>\n",
				html.EscapeString(r.Date.Format("2006-01-02")), r.Quarter, html.EscapeString(r.Subject), badge, html.EscapeString(r.Text))
		}
		b.WriteString("</tbody></table></section>\n")
	}

	b.WriteString("</div>\n</body>\n</html>\n")
	return []byte(b.String())
}
