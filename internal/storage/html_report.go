package storage

import (
	"fmt"
	"html"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

func tierHexColor(tier int) string {
	switch {
	case tier >= 3:
		return "#059669"
	case tier == 2:
		return "#0284c7"
	case tier == 1:
		return "#d97706"
	default:
		return "#dc2626"
	}
}

func heatmapHexColor(level int) string {
	palette := [5]string{"#e5e7eb", "#9be9a8", "#40c463", "#30a14e", "#216e39"}
	return palette[max(0, min(4, level))]
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	if maxRunes == 1 {
		return string(r[:1])
	}
	return string(r[:maxRunes-1]) + "…"
}

func buildSubjectAvgSVG(stats []domain.SubjectStat, yc domain.YearConfig) string {
	if len(stats) == 0 {
		return ""
	}
	const (
		width    = 680
		leftPad  = 160
		rightPad = 92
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
		{yc.Thresholds[0], "#d97706", domain.FormatAverage(yc.Thresholds[0], yc.GradingScale)},
		{yc.Thresholds[1], "#0284c7", domain.FormatAverage(yc.Thresholds[1], yc.GradingScale)},
		{yc.Thresholds[2], "#059669", domain.FormatAverage(yc.Thresholds[2], yc.GradingScale)},
	}

	for _, th := range thresholds {
		ratio := domain.ScaleNormRatio(th.val, yc.GradingScale)
		x := leftPad + int(ratio*float64(barMaxW))
		fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="1" stroke-dasharray="3,3" opacity="0.65"/>`,
			x, topPad-4, x, height-botPad+4, th.color)
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="10" fill="%s" text-anchor="middle">%s</text>`,
			x, topPad-8, th.color, html.EscapeString(th.label))
	}

	for i, s := range stats {
		y := topPad + i*rowH
		ratio := domain.ScaleNormRatio(s.Average, yc.GradingScale)
		bw := max(4, int(ratio*float64(barMaxW)))
		color := tierHexColor(s.Tier)
		label := truncateRunes(s.Subject, 20)
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="12" fill="#1f2937" text-anchor="end"><title>%s</title>%s</text>`,
			leftPad-10, y+15, html.EscapeString(s.Subject), html.EscapeString(label))
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="16" rx="3" fill="#f3f4f6"/>`,
			leftPad, y+3, barMaxW)
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="16" rx="3" fill="%s"/>`,
			leftPad, y+3, bw, color)
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="11" font-weight="600" fill="%s">%s (%s)</text>`,
			leftPad+barMaxW+8, y+15, color,
			html.EscapeString(domain.FormatAverage(s.Average, yc.GradingScale)),
			html.EscapeString(domain.FormatGradeValue(s.PeriodGrade100, yc.GradingScale)),
		)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func buildDistributionSVG(buckets []domain.GradeBucket, total int) string {
	if total == 0 || len(buckets) == 0 {
		return ""
	}
	const (
		width  = 360
		left   = 58
		barMax = 200
	)
	height := 16 + len(buckets)*26 + 8

	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %d %d" width="100%%" style="max-width:%dpx;height:auto" role="img" aria-label="Grade distribution">`, width, height, width)
	for row, bk := range buckets {
		y := 12 + row*26
		pct := (bk.Count * 100) / total
		bw := (bk.Count * barMax) / total
		color := tierHexColor(bk.Tier)
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="11" font-weight="700" fill="%s" text-anchor="end">%s</text>`,
			left-8, y+14, color, html.EscapeString(bk.Label))
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="16" rx="3" fill="#f3f4f6"/>`, left, y+2, barMax)
		if bw > 0 {
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="16" rx="3" fill="%s"/>`, left, y+2, bw, color)
		}
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="11" fill="#4b5563">%d (%d%%)</text>`, left+barMax+8, y+14, bk.Count, pct)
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
			fmt.Fprintf(&b, `<text x="%d" y="12" font-size="10" fill="#6b7280">%s</text>`, x, html.EscapeString(tr.Nav.ShortMonths[mo-1]))
			prevMonth = mo
		}
	}

	for day := range 7 {
		if day == 0 || day == 2 || day == 4 {
			y := top + day*(cell+gap) + 10
			fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="9" fill="#6b7280" text-anchor="end">%s</text>`,
				left-6, y, html.EscapeString(tr.Nav.ShortWeekdays[day]))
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

// buildHTMLBytes produces a standalone zero-JS HTML report with embedded SVG charts,
// Focus Time Summary & Linked Study Sessions (Bug #7B fix), and strict year-scoping (Bug #7A fix).
func buildHTMLBytes(d *domain.Diary, period int, includeDrafts bool, attWarnThreshold int, now time.Time, tr i18n.Catalog) []byte {
	if now.IsZero() {
		now = time.Now()
	}
	if attWarnThreshold <= 0 {
		attWarnThreshold = domain.AttendanceUnexcusedWarnThreshold
	}
	yc := d.EffectiveYearConfig(period)
	activeYC := d.ActiveYearConfig()
	scale := yc.GradingScale
	spec := yc.ScaleSpec()
	pMode := yc.PeriodMode
	pCount := yc.PeriodCount()
	stats := d.SubjectStats(period, "", includeDrafts, now)
	cg := domain.CreditWeightedGPA(stats, yc)
	cats := d.CategoryStats(period, "", includeDrafts)
	att := d.AttendanceAnalyticsWithThreshold(period, attWarnThreshold)
	study := d.StudyAnalytics(now)
	hm := d.StudyHeatmap(now, 12, "")
	buckets := d.GradeBuckets(period, includeDrafts)

	_, periodFrozen := d.GetPeriodSnapshot(period)
	if period <= 0 {
		periodFrozen = false
	}

	wSum, wTotal := d.OverallWeightedTotals(period, includeDrafts)
	overall := 0.0
	overallColor := "#64748b"
	if wTotal > 0 {
		overall = float64(wSum) / (float64(wTotal) * 100.0)
		overallColor = tierHexColor(domain.ScaleTierFromWeighted(wSum, wTotal, yc))
	}

	bucketsTotal := 0
	for _, bk := range buckets {
		bucketsTotal += bk.Count
	}
	totalGrades := bucketsTotal
	if periodFrozen {
		totalGrades = 0
		for _, s := range stats {
			totalGrades += s.Count
		}
	}

	draftsState := tr.Report.DraftsExcl
	if includeDrafts {
		draftsState = tr.Report.DraftsIncl
	}

	attCardVal := fmt.Sprintf("%d (%d)", att.TotalLessons, att.AbsentLessons)
	if att.LateCount > 0 {
		attCardVal = fmt.Sprintf("%d (%s:%d %s:%d)",
			att.TotalLessons,
			tr.Attendance.ShortAbsent, att.AbsentLessons,
			tr.Attendance.ShortLate, att.LateCount,
		)
	}
	attValStyle := ""
	if att.WarningSubjects > 0 {
		attValStyle = ` style="color:var(--err)"`
	}

	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"" + html.EscapeString(tr.LangCode) + "\">\n<head>\n")
	b.WriteString("<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">\n")
	fmt.Fprintf(&b, "<title>ediary — %s (%s • %s)</title>\n",
		html.EscapeString(d.Owner),
		html.EscapeString(d.ActiveYear()),
		html.EscapeString(tr.PeriodLabel(period, pMode)),
	)
	b.WriteString(`<style>
:root{--bg:#f8fafc;--card:#ffffff;--ink:#0f172a;--muted:#64748b;--border:#e2e8f0;--accent:#4338ca;--ok:#059669;--warn:#d97706;--err:#dc2626}
*{box-sizing:border-box}
body{margin:0;padding:28px 20px;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;background:var(--bg);color:var(--ink);line-height:1.45}
.wrap{max-width:980px;margin:0 auto}
header{display:flex;flex-wrap:wrap;justify-content:space-between;align-items:baseline;border-bottom:2px solid var(--border);padding-bottom:12px;margin-bottom:20px}
h1{margin:0;font-size:24px;color:var(--accent)}
h3{margin:14px 0 8px;font-size:14px;color:var(--ink)}
.meta{font-size:13px;color:var(--muted)}
.cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:12px;margin-bottom:20px}
.card{background:var(--card);border:1px solid var(--border);border-radius:10px;padding:14px 16px}
.card .lbl{font-size:12px;color:var(--muted);text-transform:uppercase;letter-spacing:.04em}
.card .val{font-size:22px;font-weight:700;margin-top:4px}
.grid2{display:grid;grid-template-columns:repeat(auto-fit,minmax(320px,1fr));gap:16px;margin-bottom:20px}
section{background:var(--card);border:1px solid var(--border);border-radius:10px;padding:16px 18px;margin-bottom:18px;break-inside:avoid}
h2{margin:0 0 12px;font-size:16px;color:var(--accent)}
table{width:100%;border-collapse:collapse;font-size:13px}
th,td{padding:7px 9px;border-bottom:1px solid var(--border);text-align:left;vertical-align:top}
th{font-weight:600;color:var(--muted);background:#f8fafc}
td.num,th.num{text-align:right;font-variant-numeric:tabular-nums}
.badge{display:inline-block;padding:2px 7px;border-radius:999px;font-size:11px;font-weight:600}
.b-ok{background:#d1fae5;color:#065f46}.b-warn{background:#fef3c7;color:#92400e}.b-err{background:#fee2e2;color:#991b1b}.b-info{background:#e0e7ff;color:#3730a3}
.warn-banner{background:#fef2f2;border:1px solid #fecaca;color:#991b1b;border-radius:8px;padding:8px 12px;margin-bottom:10px;font-size:13px}
ul.subs{margin:4px 0 0;padding-left:18px;font-size:12px;color:var(--muted)}
ul.subs li.done{text-decoration:line-through;opacity:.7}
ul.alerts{margin:0;padding-left:18px;font-size:13px}
ul.alerts li{margin-bottom:6px}
@media print{body{background:#fff;padding:0}.card,section{border-color:#cbd5e1;box-shadow:none}}
</style>
</head>
<body>
<div class="wrap">
`)

	pwMeta := ""
	if yc.HasCustomPeriodWeights() {
		pwMeta = fmt.Sprintf(" • %s: %s", html.EscapeString(tr.Report.PeriodWeightsLabel), html.EscapeString(formatReportPeriodWeights(yc)))
	}
	fmt.Fprintf(&b, "<header><h1>%s — %s</h1><div class=\"meta\">%s: %s • %s: %s • %s: %s%s • %s: %.2f/%.2f/%.2f • %s: %s • %s: %s</div></header>\n",
		html.EscapeString(tr.Nav.AppTitle), html.EscapeString(d.Owner),
		html.EscapeString(tr.Nav.YearWord), html.EscapeString(d.ActiveYear()),
		html.EscapeString(tr.Nav.PeriodWord), html.EscapeString(tr.PeriodLabel(period, pMode)),
		html.EscapeString(tr.Report.ScaleLabel), html.EscapeString(tr.GradingScaleLabel(scale)),
		pwMeta,
		html.EscapeString(tr.Report.Thresholds), yc.Thresholds[0], yc.Thresholds[1], yc.Thresholds[2],
		html.EscapeString(tr.Report.DraftsMode), html.EscapeString(draftsState),
		html.EscapeString(tr.Nav.GeneratedLabel), html.EscapeString(now.Format("2006-01-02 15:04")),
	)

	b.WriteString(`<div class="cards">`)
	fmt.Fprintf(&b, `<div class="card"><div class="lbl">%s</div><div class="val" style="color:%s">%s</div></div>`,
		html.EscapeString(tr.Report.OverallAvg), overallColor, html.EscapeString(domain.FormatAverage(overall, scale)))
	if cg.Valid {
		fmt.Fprintf(&b, `<div class="card"><div class="lbl">%s</div><div class="val" style="color:%s">%s <span class="meta">(%s, %d/%d)</span></div></div>`,
			html.EscapeString(tr.Report.CreditGPALabel), tierHexColor(cg.Tier),
			html.EscapeString(domain.FormatAverage(cg.Avg, scale)),
			html.EscapeString(domain.FormatCredits(cg.TotalCredits)),
			cg.CoveredSubjects, cg.TotalSubjects)
	}
	fmt.Fprintf(&b, `<div class="card"><div class="lbl">%s</div><div class="val">%d</div></div>`,
		html.EscapeString(tr.Cols.Grade), totalGrades)
	fmt.Fprintf(&b, `<div class="card"><div class="lbl">%s</div><div class="val" style="color:var(--err)">%d / %d</div></div>`,
		html.EscapeString(tr.Grades.RemarkWord), d.ActiveRemarkCount(period), d.RemarkCount(period))
	fmt.Fprintf(&b, `<div class="card"><div class="lbl">%s</div><div class="val"%s>%s</div></div>`,
		html.EscapeString(tr.Attendance.Modal), attValStyle, html.EscapeString(attCardVal))
	fmt.Fprintf(&b, `<div class="card"><div class="lbl">%s</div><div class="val" style="color:var(--ok)">%s</div></div>`,
		html.EscapeString(tr.Cols.Minutes), html.EscapeString(tr.FormatDuration(study.TotalMinutes)))
	b.WriteString("</div>\n")

	if len(stats) > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n", html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.Report.StatsSec, "# \n"))))
		b.WriteString(buildSubjectAvgSVG(stats, yc))
		b.WriteString("</section>\n")
	}

	b.WriteString(`<div class="grid2">`)
	if bucketsTotal > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n", html.EscapeString(tr.Dash.Distribution))
		b.WriteString(buildDistributionSVG(buckets, bucketsTotal))
		b.WriteString("</section>")
	}
	b.WriteString("<section>")
	fmt.Fprintf(&b, "<h2>%s</h2>\n", html.EscapeString(fmt.Sprintf(tr.Focus.HeatmapTitle, hm.Weeks, tr.Stats.ChartAllSubj)))
	b.WriteString(buildHeatmapSVG(hm, tr))
	fmt.Fprintf(&b, `<div class="meta" style="margin-top:8px">%s</div>`,
		html.EscapeString(fmt.Sprintf(tr.Focus.HeatmapSum, hm.ActiveDays, hm.Weeks, tr.FormatDuration(hm.TotalMinutes), tr.FormatDuration(hm.MaxMinutes))))
	b.WriteString("</section></div>\n")

	if len(stats) > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n<table><thead><tr><th>%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th><th>%s</th><th>%s</th></tr></thead><tbody>\n",
			html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.Report.StatsSec, "# \n"))),
			html.EscapeString(tr.Cols.Subject), html.EscapeString(tr.Cols.Grade), html.EscapeString(tr.Cols.Avg),
			html.EscapeString(tr.Cols.Final), html.EscapeString(tr.Cols.Drift),
			html.EscapeString(fmt.Sprintf(tr.Cols.ToFmt, yc.Thresholds[1])),
			html.EscapeString(fmt.Sprintf(tr.Cols.ToFmt, yc.Thresholds[2])),
		)
		for _, s := range stats {
			driftStr := "—"
			if s.HasDrift {
				driftStr = fmt.Sprintf("%+.2f", s.Drift30d)
			}
			subjHTML := html.EscapeString(s.Subject)
			if s.Credits > 0 {
				subjHTML += fmt.Sprintf(` <span class="badge b-info">%s</span>`, html.EscapeString(fmt.Sprintf(tr.SubjectCard.CreditsBadgeFmt, domain.FormatCredits(s.Credits))))
			}
			fmt.Fprintf(&b, "<tr><td>%s</td><td class=\"num\">%d</td><td class=\"num\">%s</td><td class=\"num\" style=\"font-weight:700;color:%s\">%s</td><td class=\"num\">%s</td><td>%s</td><td>%s</td></tr>\n",
				subjHTML, s.Count,
				html.EscapeString(domain.FormatAverage(s.Average, scale)),
				tierHexColor(s.Tier),
				html.EscapeString(domain.FormatGradeValue(s.PeriodGrade100, scale)),
				html.EscapeString(driftStr),
				html.EscapeString(formatMDTarget(s.Targets[1], scale, tr)),
				html.EscapeString(formatMDTarget(s.Targets[2], scale, tr)),
			)
		}
		b.WriteString("</tbody></table></section>\n")
	}

	var flagged []domain.SubjectStat
	for _, s := range stats {
		if (s.HasDrift && (s.Drift30d <= -spec.DriftThreshold || s.Drift30d >= spec.DriftThreshold)) || len(s.Anomalies) > 0 {
			flagged = append(flagged, s)
		}
	}
	if len(flagged) > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n<ul class=\"alerts\">\n",
			html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.Report.DriftSec, "# \n"))))
		for _, s := range flagged {
			var details []string
			if s.HasDrift {
				details = append(details, fmt.Sprintf(tr.Stats.WeightProfileFmt,
					s.Drift30d,
					domain.FormatAverage(s.Recent30dAvg, scale),
					domain.FormatAverage(s.PriorAvg, scale),
				))
			}
			if len(s.Anomalies) > 0 {
				worst := s.Anomalies[0]
				details = append(details, fmt.Sprintf(tr.Stats.AnomalyTagFmt,
					len(s.Anomalies),
					domain.FormatGradeValue(worst.Value100, scale),
					domain.FormatWeight(worst.Weight),
					worst.Date, worst.Impact,
				))
			}
			fmt.Fprintf(&b, "<li><strong>%s:</strong> %s</li>\n",
				html.EscapeString(s.Subject), html.EscapeString(strings.Join(details, " • ")))
		}
		b.WriteString("</ul></section>\n")
	}

	if len(cats) > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n<table><thead><tr><th>%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th></tr></thead><tbody>\n",
			html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.Report.CatSec, "# \n"))),
			html.EscapeString(tr.Grades.ColCategory), html.EscapeString(tr.Cols.Grade),
			html.EscapeString(tr.Cols.Avg), html.EscapeString(tr.Report.ShareCol),
		)
		for _, c := range cats {
			fmt.Fprintf(&b, "<tr><td>%s</td><td class=\"num\">%d</td><td class=\"num\">%s</td><td class=\"num\">%d%%</td></tr>\n",
				html.EscapeString(tr.FormatGradeCategory(c.Category)), c.Count,
				html.EscapeString(domain.FormatAverage(c.Average, scale)), c.WeightSharePct)
		}
		b.WriteString("</tbody></table></section>\n")
	}

	if period == 0 {
		matrix := d.AnnualMatrix("", includeDrafts)
		if len(matrix) > 0 {
			b.WriteString("<section>")
			fmt.Fprintf(&b, "<h2>%s</h2>\n", html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.Report.AnnualSec, "# \n"))))
			if annCG := domain.AnnualCreditGPA(matrix, yc); annCG.Valid {
				fmt.Fprintf(&b, `<div class="meta" style="margin-bottom:8px">%s: <strong style="color:%s">%s</strong> (%s, %d/%d)</div>`,
					html.EscapeString(tr.Report.CreditGPALabel), tierHexColor(annCG.Tier),
					html.EscapeString(domain.FormatAverage(annCG.Avg, scale)),
					html.EscapeString(domain.FormatCredits(annCG.TotalCredits)),
					annCG.CoveredSubjects, annCG.TotalSubjects)
			}
			fmt.Fprintf(&b, "<table><thead><tr><th>%s</th>", html.EscapeString(tr.Cols.Subject))
			for i := range pCount {
				fmt.Fprintf(&b, "<th>%s</th>", html.EscapeString(tr.PeriodShort(i+1, pMode)))
			}
			fmt.Fprintf(&b, "<th class=\"num\">%s</th><th class=\"num\">%s</th></tr></thead><tbody>\n",
				html.EscapeString(tr.Cols.YearAvg), html.EscapeString(tr.Cols.Annual))
			for _, r := range matrix {
				fmt.Fprintf(&b, "<tr><td>%s</td>", html.EscapeString(r.Subject))
				for i := range pCount {
					fmt.Fprintf(&b, "<td>%s</td>", html.EscapeString(formatMDPeriodCell(r.Periods[i], scale)))
				}
				if r.HasAnnual {
					fmt.Fprintf(&b, "<td class=\"num\">%s</td><td class=\"num\" style=\"font-weight:700;color:%s\">%s</td></tr>\n",
						html.EscapeString(domain.FormatAverage(r.YearWeighted, scale)),
						tierHexColor(r.AnnualTier),
						html.EscapeString(domain.FormatGradeValue(r.AnnualGrade100, scale)),
					)
				} else {
					b.WriteString("<td class=\"num\">—</td><td class=\"num\">—</td></tr>\n")
				}
			}
			b.WriteString("</tbody></table></section>\n")
		}
	}

	allGrades := d.FilterGrades(period, "", domain.SortByDateDesc)
	numericGrades := make([]domain.Grade, 0, len(allGrades))
	for _, g := range allGrades {
		if g.Draft && !includeDrafts {
			continue
		}
		numericGrades = append(numericGrades, g)
	}
	if len(numericGrades) > 0 {
		droppedIDs := d.DroppedGradeIDs(period, includeDrafts)
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n<table><thead><tr><th>%s</th><th class=\"num\">%s</th><th>%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th><th>%s</th><th>%s</th></tr></thead><tbody>\n",
			html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.Report.GradesSec, "# \n"))),
			html.EscapeString(tr.Cols.Date), html.EscapeString(tr.Cols.Period), html.EscapeString(tr.Cols.Subject),
			html.EscapeString(tr.Cols.Grade), html.EscapeString(tr.Cols.Weight),
			html.EscapeString(tr.Grades.ColCategory), html.EscapeString(tr.Cols.Comment),
		)
		for _, g := range numericGrades {
			catStr := "—"
			if g.Category != "" {
				catStr = tr.FormatGradeCategoryShort(g.Category)
			}
			commHTML := html.EscapeString(g.Comment)
			if droppedIDs[g.ID] {
				commHTML = fmt.Sprintf(`<span class="badge b-info">%s</span> `, html.EscapeString(tr.Grades.DroppedTag)) + commHTML
			}
			if g.Draft {
				commHTML = `<span class="badge b-warn">~</span> ` + commHTML
			}
			fmt.Fprintf(&b, "<tr><td>%s</td><td class=\"num\">%d</td><td>%s</td><td class=\"num\" style=\"font-weight:700;color:%s\">%s</td><td class=\"num\">×%s</td><td>%s</td><td>%s</td></tr>\n",
				html.EscapeString(g.Date.Format("2006-01-02")), g.Period,
				html.EscapeString(g.Subject),
				tierHexColor(domain.ScaleTierForValue(g.Value100, yc)),
				html.EscapeString(domain.FormatGradeValue(g.Value100, scale)),
				html.EscapeString(domain.FormatWeight(g.Weight)),
				html.EscapeString(catStr), commHTML,
			)
		}
		b.WriteString("</tbody></table></section>\n")
	}

	activeHW := d.FilterHomeworks("", true)
	if len(activeHW) > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n<table><thead><tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th></tr></thead><tbody>\n",
			html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.Report.HWSec, "# \n"))),
			html.EscapeString(tr.Cols.Due), html.EscapeString(tr.Cols.Subject),
			html.EscapeString(tr.Cols.Task), html.EscapeString(tr.Report.SubtasksCol),
		)
		for _, h := range activeHW {
			var badges strings.Builder
			if h.Priority {
				badges.WriteString(`<span class="badge b-err">!</span> `)
			}
			if rec := tr.RecurrenceShort(h.Recurrence); rec != "" {
				fmt.Fprintf(&badges, `<span class="badge b-info">%s</span> `, html.EscapeString(rec))
			}
			for _, tg := range h.Tags {
				fmt.Fprintf(&badges, `<span class="badge b-info">#%s</span> `, html.EscapeString(tg))
			}

			var subHTML strings.Builder
			if doneSub, totalSub := h.SubtaskProgress(); totalSub > 0 {
				fmt.Fprintf(&subHTML, `<span class="badge b-ok">%d/%d</span><ul class="subs">`, doneSub, totalSub)
				for _, st := range h.Subtasks {
					cls := ""
					mark := "☐ "
					if st.Done {
						cls = ` class="done"`
						mark = "☑ "
					}
					fmt.Fprintf(&subHTML, `<li%s>%s%s</li>`, cls, mark, html.EscapeString(st.Title))
				}
				subHTML.WriteString("</ul>")
			} else {
				subHTML.WriteString("—")
			}

			fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s%s</td><td>%s</td></tr>\n",
				html.EscapeString(h.DueDate),
				html.EscapeString(h.Subject),
				badges.String(),
				html.EscapeString(h.Task),
				subHTML.String(),
			)
		}
		b.WriteString("</tbody></table></section>\n")
	}

	exams := d.FilterExams("", true, now)
	if len(exams) > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n<table><thead><tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th></tr></thead><tbody>\n",
			html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.Report.ExamsSec, "# \n"))),
			html.EscapeString(tr.Cols.Date), html.EscapeString(tr.Cols.Type),
			html.EscapeString(tr.Cols.Subject), html.EscapeString(tr.Cols.TitleNotes),
			html.EscapeString(tr.Cols.Ready),
		)
		for _, ex := range exams {
			prepBadge := fmt.Sprintf(`<span class="badge b-warn">%s</span>`, html.EscapeString(tr.Nav.NoWord))
			if ex.Prepared {
				prepBadge = fmt.Sprintf(`<span class="badge b-ok">%s</span>`, html.EscapeString(tr.Nav.YesWord))
			}
			titleHTML := html.EscapeString(ex.Title)
			if ex.Notes != "" {
				titleHTML += fmt.Sprintf(`<div class="meta">%s</div>`, html.EscapeString(ex.Notes))
			}
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>\n",
				html.EscapeString(ex.Date), html.EscapeString(ex.Kind),
				html.EscapeString(ex.Subject), titleHTML, prepBadge,
			)
		}
		b.WriteString("</tbody></table></section>\n")
	}

	var metaSubjects []domain.Subject
	for _, s := range d.SubjectsForActiveYear() {
		if s.HasMetadata() {
			metaSubjects = append(metaSubjects, s)
		}
	}
	if len(metaSubjects) > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n<table><thead><tr><th>%s</th><th>%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th><th>%s</th></tr></thead><tbody>\n",
			html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.Report.NotesSec, "# \n"))),
			html.EscapeString(tr.Cols.Subject), html.EscapeString(tr.Cols.Teacher),
			html.EscapeString(tr.Cols.Target), html.EscapeString(tr.Cols.Credits),
			html.EscapeString(tr.Cols.Notes),
		)
		activeSpec := activeYC.ScaleSpec()
		for _, s := range metaSubjects {
			goal := "—"
			if s.TargetGrade100 >= activeSpec.MinGoal100 {
				goal = domain.FormatGradeValue(s.TargetGrade100, activeYC.GradingScale)
			}
			cred := "—"
			if s.Credits > 0 {
				cred = domain.FormatCredits(s.Credits)
			}
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td class=\"num\">%s</td><td class=\"num\">%s</td><td>%s</td></tr>\n",
				html.EscapeString(s.Name), html.EscapeString(s.Teacher),
				html.EscapeString(goal), html.EscapeString(cred),
				html.EscapeString(s.Notes),
			)
		}
		b.WriteString("</tbody></table></section>\n")
	}

	// Academic Health Score & Grade Forecast
	health := d.ComputeAcademicHealth(period, includeDrafts, d.Settings.FocusDailyGoalMin, d.Settings.FocusWeeklyGoalMin, attWarnThreshold, now)
	if len(health.Forecasts) > 0 || study.TotalCount > 0 {
		b.WriteString("<section>")
		hColor := "#059669"
		if health.Score < 50 {
			hColor = "#dc2626"
		} else if health.Score < 70 {
			hColor = "#d97706"
		} else if health.Score < 85 {
			hColor = "#0284c7"
		}
		hTitle := "Academic Health & Forecast"
		hBreakdownFmt := "GPA %d/35 • HW %d/25 • Focus %d/20 • Attendance %d/10 • Review %d/10"
		colCurrent, colProjected, colTrend, colStatus := "Current", "Projected", "Trend", "Status"
		riskLabel := func(r string) string {
			return strings.ReplaceAll(r, "_", " ")
		}
		if tr.LangCode == "ru" {
			hTitle = "Индекс успеваемости и прогноз"
			hBreakdownFmt = "Средний балл %d/35 • ДЗ %d/25 • Фокус %d/20 • Посещаемость %d/10 • Повторение %d/10"
			colCurrent, colProjected, colTrend, colStatus = "Текущий", "Прогноз", "Тренд", "Статус"
			riskLabel = func(r string) string {
				switch r {
				case "strong":
					return "отлично"
				case "on_track":
					return "в норме"
				case "borderline":
					return "на грани"
				case "at_risk":
					return "риск"
				default:
					return strings.ReplaceAll(r, "_", " ")
				}
			}
		}
		fmt.Fprintf(&b, "<h2>%s <span class=\"badge\" style=\"background:%s;color:#fff;margin-left:6px\">%d/100 (%s)</span></h2>\n",
			html.EscapeString(hTitle), hColor, health.Score, html.EscapeString(health.Grade))
		fmt.Fprintf(&b, `<div class="meta" style="margin-bottom:10px">`+hBreakdownFmt+`</div>`+"\n",
			health.GPAScore, health.HWScore, health.FocusScore, health.AttendanceScore, health.ReviewScore)
		if len(health.Forecasts) > 0 {
			fmt.Fprintf(&b, "<table><thead><tr><th>%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th><th class=\"num\">%s</th><th>%s</th></tr></thead><tbody>\n",
				html.EscapeString(tr.Cols.Subject),
				html.EscapeString(colCurrent),
				html.EscapeString(colProjected),
				html.EscapeString(colTrend),
				html.EscapeString(colStatus))
			for _, fc := range health.Forecasts {
				arrow := "→"
				if fc.Trend == "up" {
					arrow = "↑"
				} else if fc.Trend == "down" {
					arrow = "↓"
				}
				fmt.Fprintf(&b, "<tr><td>%s</td><td class=\"num\">%s</td><td class=\"num\"><strong>%s</strong></td><td class=\"num\">%s</td><td>%s</td></tr>\n",
					html.EscapeString(fc.Subject),
					html.EscapeString(domain.FormatAverage(fc.CurrentAvg, health.GradingScale)),
					html.EscapeString(domain.FormatAverage(fc.ProjectedAvg, health.GradingScale)),
					arrow,
					html.EscapeString(riskLabel(fc.Risk)),
				)
			}
			b.WriteString("</tbody></table>")
		}
		b.WriteString("</section>\n")
	}

	// Focus Time Summary & Linked Study Sessions (Bug #7B fix).
	if study.TotalCount > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n", html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.Report.StudySec, "# \n"))))
		fmt.Fprintf(&b, `<div class="meta" style="margin-bottom:10px">%s • %s • %s</div>`+"\n",
			html.EscapeString(fmt.Sprintf(tr.Focus.TodayLabel, tr.FormatDuration(study.TodayMinutes))),
			html.EscapeString(fmt.Sprintf(tr.Focus.WeekLabel, tr.FormatDuration(study.WeekMinutes))),
			html.EscapeString(fmt.Sprintf(tr.Focus.StreakLabel, study.StreakDays)),
		)
		fmt.Fprintf(&b, "<table><thead><tr><th>%s</th><th class=\"num\">%s</th></tr></thead><tbody>\n",
			html.EscapeString(tr.Cols.Subject), html.EscapeString(tr.Cols.Minutes))
		for _, st := range study.BySubject {
			fmt.Fprintf(&b, "<tr><td>%s</td><td class=\"num\">%s</td></tr>\n",
				html.EscapeString(tr.FormatStudySubject(st.Subject)),
				html.EscapeString(tr.FormatDuration(st.Minutes)),
			)
		}
		b.WriteString("</tbody></table>\n")

		if len(study.ByTarget) > 0 {
			fmt.Fprintf(&b, "<h3>%s</h3>\n", html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.Report.LinkedSec, "# \n"))))
			fmt.Fprintf(&b, "<table><thead><tr><th>%s</th><th>%s</th><th>%s</th><th class=\"num\">%s</th></tr></thead><tbody>\n",
				html.EscapeString(tr.Cols.Type), html.EscapeString(tr.Cols.Subject),
				html.EscapeString(tr.Cols.TitleNotes), html.EscapeString(tr.Cols.Minutes))
			for _, lt := range study.ByTarget {
				tag := tr.Dash.QueueTagHW
				if lt.TargetKind == domain.TargetKindExam {
					tag = tr.Dash.QueueTagExam
				}
				fmt.Fprintf(&b, "<tr><td><span class=\"badge b-info\">%s</span></td><td>%s</td><td>%s</td><td class=\"num\">%s</td></tr>\n",
					html.EscapeString(tag),
					html.EscapeString(tr.FormatStudySubject(lt.Subject)),
					html.EscapeString(lt.TargetTitle),
					html.EscapeString(tr.FormatDuration(lt.Minutes)),
				)
			}
			b.WriteString("</tbody></table>\n")
		}
		b.WriteString("</section>\n")
	}

	attList := d.FilterAttendance(period, "")
	if len(attList) > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n", html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.Report.AttSec, "# \n"))))
		if att.WarningSubjects > 0 {
			warns := make([]string, 0, att.WarningSubjects)
			for _, st := range att.BySubject {
				if st.Warning {
					warns = append(warns, fmt.Sprintf("%s (%d)", st.Subject, st.AbsentLessons))
				}
			}
			fmt.Fprintf(&b, `<div class="warn-banner">%s</div>`+"\n",
				html.EscapeString(strings.TrimSpace(fmt.Sprintf(tr.Attendance.WarnFmt, attWarnThreshold, strings.Join(warns, ", ")))))
		}
		fmt.Fprintf(&b, "<table><thead><tr><th>%s</th><th class=\"num\">%s</th><th>%s</th><th>%s</th><th class=\"num\">%s</th><th>%s</th></tr></thead><tbody>\n",
			html.EscapeString(tr.Cols.Date), html.EscapeString(tr.Cols.Period), html.EscapeString(tr.Cols.Subject),
			html.EscapeString(tr.Cols.Status), html.EscapeString(tr.Attendance.ColLessons), html.EscapeString(tr.Attendance.ColReason),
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
				html.EscapeString(a.Date.Format("2006-01-02")), a.Period, html.EscapeString(a.Subject),
				badgeCls, html.EscapeString(tr.FormatAttendanceKind(a.Kind)), a.Lessons, html.EscapeString(a.Reason),
			)
		}
		b.WriteString("</tbody></table></section>\n")
	}

	remarks := d.FilterRemarks(period, "")
	if len(remarks) > 0 {
		b.WriteString("<section>")
		fmt.Fprintf(&b, "<h2>%s</h2>\n<table><thead><tr><th>%s</th><th class=\"num\">%s</th><th>%s</th><th>%s</th><th>%s</th></tr></thead><tbody>\n",
			html.EscapeString(strings.TrimSpace(strings.TrimLeft(tr.Report.RemarksSec, "# \n"))),
			html.EscapeString(tr.Cols.Date), html.EscapeString(tr.Cols.Period), html.EscapeString(tr.Cols.Subject),
			html.EscapeString(tr.Cols.Status), html.EscapeString(tr.Cols.Comment),
		)
		for _, r := range remarks {
			badge := `<span class="badge b-err">!</span>`
			if r.Resolved {
				badge = fmt.Sprintf(`<span class="badge b-ok">%s</span>`, html.EscapeString(tr.Grades.RemarkResolvedTag))
			}
			fmt.Fprintf(&b, "<tr><td>%s</td><td class=\"num\">%d</td><td>%s</td><td>%s</td><td>%s</td></tr>\n",
				html.EscapeString(r.Date.Format("2006-01-02")), r.Period, html.EscapeString(r.Subject), badge, html.EscapeString(r.Text))
		}
		b.WriteString("</tbody></table></section>\n")
	}

	b.WriteString("</div>\n</body>\n</html>\n")
	return []byte(b.String())
}
