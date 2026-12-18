package storage

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

// Export atomically writes a localized report in JSON (.json), Markdown (.md), or CSV (.csv).
func Export(d *domain.Diary, quarter int, filename string, tr i18n.Catalog) (string, error) {
	filename = strings.TrimSpace(filename)
	if filename == "" {
		filename = fmt.Sprintf("diary_export_%s.json", time.Now().Format("2006-01-02_15-04-05"))
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		filename += ".json"
		ext = ".json"
	}

	switch ext {
	case ".json":
		return filename, exportJSON(d, quarter, filename, tr)
	case ".md":
		return filename, exportMarkdown(d, quarter, filename, tr)
	case ".csv":
		return filename, exportCSV(d, quarter, filename, tr)
	default:
		return "", fmt.Errorf("unsupported export format %q (available: .json, .md, .csv)", ext)
	}
}

func exportJSON(d *domain.Diary, quarter int, filename string, tr i18n.Catalog) error {
	payload := domain.ExportPayload{
		ExportedAt: time.Now(),
		Period:     tr.QuarterLabel(quarter),
		OverallAvg: d.OverallAverage(quarter),
		Stats:      d.SubjectStats(quarter, ""),
		Diary:      *d,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filename, data)
}

func exportMarkdown(d *domain.Diary, quarter int, filename string, tr i18n.Catalog) error {
	var b strings.Builder
	now := time.Now()
	stats := d.SubjectStats(quarter, "")

	fmt.Fprintf(&b, tr.ReportTitleFmt, d.Owner)
	fmt.Fprintf(&b, "- **%s:** %s\n", tr.PeriodLabel, tr.QuarterLabel(quarter))
	fmt.Fprintf(&b, "- **%s:** %.2f\n", tr.ReportOverallAvg, d.OverallAverage(quarter))
	fmt.Fprintf(&b, "- **%s:** %.2f / %.2f / %.2f\n", tr.ReportThresholds, d.Settings.Threshold3, d.Settings.Threshold4, d.Settings.Threshold5)
	fmt.Fprintf(&b, "- **%s:** %s\n\n", tr.GeneratedLabel, now.Format("2006-01-02 15:04"))

	b.WriteString(tr.ReportStatsSec)
	fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s |\n",
		tr.ColSubject, tr.ColGrade, tr.ColAvg, tr.ColFinal,
		fmt.Sprintf(tr.ColToFmt, d.Settings.Threshold3),
		fmt.Sprintf(tr.ColToFmt, d.Settings.Threshold4),
		fmt.Sprintf(tr.ColToFmt, d.Settings.Threshold5),
	)
	b.WriteString("|---|---:|---:|---:|---|---|---|\n")

	for _, s := range stats {
		fmt.Fprintf(&b, "| %s | %d | %.2f | %d | %s | %s | %s |\n",
			s.Subject, s.Count, s.Average, s.QuarterGrade,
			formatMDTarget(s.Targets[0], tr), formatMDTarget(s.Targets[1], tr), formatMDTarget(s.Targets[2], tr),
		)
	}

	grades := d.FilterGrades(quarter, "", domain.SortByDateDesc)
	if len(grades) > 0 {
		b.WriteString(tr.ReportGradesSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n",
			tr.ColDate, tr.ColQuarter, tr.ColSubject, tr.ColGrade, tr.ColWeight, tr.ColComment)
		b.WriteString("|---|---:|---|---:|---:|---|\n")
		for _, g := range grades {
			fmt.Fprintf(&b, "| %s | %d | %s | %d | ×%d | %s |\n",
				g.Date.Format("2006-01-02"), g.Quarter, g.Subject, g.Value, g.Weight, g.Comment)
		}
	}

	exams := d.FilterExams("", true, now)
	if len(exams) > 0 {
		b.WriteString(tr.ReportExamsSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
			tr.ColDate, tr.ColType, tr.ColSubject, tr.ColTitleNotes, tr.ColReady)
		b.WriteString("|---|---|---|---|---|\n")
		for _, ex := range exams {
			prep := tr.NoWord
			if ex.Prepared {
				prep = tr.YesWord
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
				ex.Date, ex.Kind, ex.Subject, ex.Title, prep)
		}
	}

	if len(d.Notes) > 0 {
		b.WriteString(tr.ReportNotesSec)
		fmt.Fprintf(&b, "| %s | %s | %s |\n", tr.ColSubject, tr.ColTeacher, tr.ColNotes)
		b.WriteString("|---|---|---|\n")
		for _, n := range d.Notes {
			fmt.Fprintf(&b, "| %s | %s | %s |\n", n.Subject, n.Teacher, n.Notes)
		}
	}

	return writeFileAtomic(filename, []byte(b.String()))
}

func formatMDTarget(req domain.TargetRequirement, tr i18n.Catalog) string {
	if req.Reached {
		return tr.ReportReached
	}
	if req.NeedBy5 > 0 {
		return fmt.Sprintf("+%d×«5»", req.NeedBy5)
	}
	return "—"
}

func exportCSV(d *domain.Diary, quarter int, filename string, tr i18n.Catalog) error {
	var buf bytes.Buffer
	// Write UTF-8 BOM so Excel and Numbers detect Unicode encoding automatically.
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	w := csv.NewWriter(&buf)
	if err := w.Write([]string{tr.ColDate, tr.ColQuarter, tr.ColSubject, tr.ColGrade, tr.ColWeight, tr.ColComment}); err != nil {
		return err
	}
	for _, g := range d.FilterGrades(quarter, "", domain.SortByDateDesc) {
		row := []string{
			g.Date.Format("2006-01-02"),
			strconv.Itoa(g.Quarter),
			g.Subject,
			strconv.Itoa(g.Value),
			strconv.Itoa(g.Weight),
			g.Comment,
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	return writeFileAtomic(filename, buf.Bytes())
}

// FormatConsoleSummary builds a localized plain-text summary for the -summary CLI flag.
func FormatConsoleSummary(d *domain.Diary, quarter int, now time.Time, tr i18n.Catalog) string {
	var b strings.Builder
	dash := d.Dashboard(quarter, now)

	fmt.Fprintf(&b, tr.SummaryHeaderFmt, d.Owner, tr.QuarterLabel(quarter))
	fmt.Fprintf(&b, tr.SummaryMetrics, dash.OverallAvg, dash.TotalGrades, dash.ActiveHW, dash.OverdueHW)

	if dash.DayIndex >= 0 && len(dash.TodayLessons) > 0 {
		fmt.Fprintf(&b, tr.SummaryLessons, tr.Weekdays[dash.DayIndex])
		for i, l := range dash.TodayLessons {
			room := l.Room
			if room == "" {
				room = "—"
			}
			fmt.Fprintf(&b, "  %d. %s  %s (%s %s)\n", i+1, l.StartTime, l.Subject, tr.RoomShort, room)
		}
		b.WriteByte('\n')
	}

	if len(dash.UrgentHWs) > 0 {
		b.WriteString(tr.SummaryHW)
		for _, h := range dash.UrgentHWs {
			flag := " "
			if h.Priority {
				flag = "!"
			}
			fmt.Fprintf(&b, "  [%s] %s — %s: %s\n", flag, h.DueDate, h.Subject, h.Task)
		}
		b.WriteByte('\n')
	}

	if len(dash.UpcomingExams) > 0 {
		b.WriteString(tr.SummaryExams)
		for _, ex := range dash.UpcomingExams {
			days, ok := domain.DaysUntilDue(ex.Date, now)
			mark := " "
			if ex.Prepared {
				mark = "✓"
			}
			fmt.Fprintf(&b, "  [%s] %-12s (%s) — %s [%s]: %s\n",
				mark, tr.FormatCountdown(ex.Date, days, ok), ex.Date, ex.Subject, ex.Kind, ex.Title)
		}
		b.WriteByte('\n')
	}

	stats := d.SubjectStats(quarter, "")
	if len(stats) > 0 {
		b.WriteString(tr.SummaryStats)
		for _, s := range stats {
			fmt.Fprintf(&b, "  %-18s  %.2f («%d»)  %s: %s\n",
				s.Subject, s.Average, s.QuarterGrade,
				fmt.Sprintf(tr.ColToFmt, d.Settings.Threshold5),
				formatMDTarget(s.Targets[2], tr))
		}
	}

	return b.String()
}
