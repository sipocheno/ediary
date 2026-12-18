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

// Export atomically writes a localized report in JSON (.json), Markdown (.md), CSV (.csv), or iCalendar (.ics).
func Export(d *domain.Diary, quarter int, filename string, includeDrafts bool, tr i18n.Catalog) (string, error) {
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
		return filename, exportJSON(d, quarter, filename, includeDrafts, tr)
	case ".md":
		return filename, exportMarkdown(d, quarter, filename, includeDrafts, tr)
	case ".csv":
		return filename, exportCSV(d, quarter, filename, tr)
	case ".ics":
		return filename, exportICS(d, filename, tr)
	default:
		return "", fmt.Errorf("unsupported export format %q (available: .json, .md, .csv, .ics)", ext)
	}
}

func exportJSON(d *domain.Diary, quarter int, filename string, includeDrafts bool, tr i18n.Catalog) error {
	now := time.Now()
	payload := domain.ExportPayload{
		ExportedAt:    now,
		Period:        tr.QuarterLabel(quarter),
		IncludeDrafts: includeDrafts,
		OverallAvg:    d.OverallAverage(quarter, includeDrafts),
		Stats:         d.SubjectStats(quarter, "", includeDrafts, now),
		Annual:        d.AnnualMatrix("", includeDrafts),
		Study:         d.StudyAnalytics(now),
		Diary:         *d,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filename, data)
}

func exportMarkdown(d *domain.Diary, quarter int, filename string, includeDrafts bool, tr i18n.Catalog) error {
	var b strings.Builder
	now := time.Now()
	stats := d.SubjectStats(quarter, "", includeDrafts, now)

	draftsState := tr.ReportDraftsExcl
	if includeDrafts {
		draftsState = tr.ReportDraftsIncl
	}

	fmt.Fprintf(&b, tr.ReportTitleFmt, d.Owner)
	fmt.Fprintf(&b, "- **%s:** %s\n", tr.PeriodLabel, tr.QuarterLabel(quarter))
	fmt.Fprintf(&b, "- **%s:** %.2f\n", tr.ReportOverallAvg, d.OverallAverage(quarter, includeDrafts))
	fmt.Fprintf(&b, "- **%s:** %.2f / %.2f / %.2f\n", tr.ReportThresholds, d.Settings.Threshold3, d.Settings.Threshold4, d.Settings.Threshold5)
	fmt.Fprintf(&b, "- **%s:** %s\n", tr.ReportDraftsMode, draftsState)
	fmt.Fprintf(&b, "- **%s:** %s\n\n", tr.GeneratedLabel, now.Format("2006-01-02 15:04"))

	b.WriteString(tr.ReportStatsSec)
	fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n",
		tr.ColSubject, tr.ColGrade, tr.ColAvg, tr.ColFinal, tr.ColDrift,
		fmt.Sprintf(tr.ColToFmt, d.Settings.Threshold3),
		fmt.Sprintf(tr.ColToFmt, d.Settings.Threshold4),
		fmt.Sprintf(tr.ColToFmt, d.Settings.Threshold5),
	)
	b.WriteString("|---|---:|---:|---:|---:|---|---|---|\n")

	for _, s := range stats {
		driftStr := "—"
		if s.HasDrift {
			driftStr = fmt.Sprintf("%+.2f", s.Drift30d)
		}
		fmt.Fprintf(&b, "| %s | %d | %.2f | %d | %s | %s | %s | %s |\n",
			s.Subject, s.Count, s.Average, s.QuarterGrade, driftStr,
			formatMDTarget(s.Targets[0], tr), formatMDTarget(s.Targets[1], tr), formatMDTarget(s.Targets[2], tr),
		)
	}

	if quarter == 0 {
		matrix := d.AnnualMatrix("", includeDrafts)
		if len(matrix) > 0 {
			b.WriteString(tr.ReportAnnualSec)
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s |\n",
				tr.ColSubject,
				fmt.Sprintf(tr.QuarterShortFmt, 1),
				fmt.Sprintf(tr.QuarterShortFmt, 2),
				fmt.Sprintf(tr.QuarterShortFmt, 3),
				fmt.Sprintf(tr.QuarterShortFmt, 4),
				tr.ColYearAvg,
				tr.ColAnnual,
			)
			b.WriteString("|---|---|---|---|---|---:|---:|\n")
			for _, r := range matrix {
				fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %.2f | %d |\n",
					r.Subject,
					formatMDQuarterCell(r.Quarters[0]),
					formatMDQuarterCell(r.Quarters[1]),
					formatMDQuarterCell(r.Quarters[2]),
					formatMDQuarterCell(r.Quarters[3]),
					r.YearWeighted,
					r.AnnualGrade,
				)
			}
		}
	}

	// 30-day drift & anomaly detection section.
	var flagged []domain.SubjectStat
	for _, s := range stats {
		if (s.HasDrift && (s.Drift30d <= -0.30 || s.Drift30d >= 0.30)) || len(s.Anomalies) > 0 {
			flagged = append(flagged, s)
		}
	}
	if len(flagged) > 0 {
		b.WriteString(tr.ReportDriftSec)
		for _, s := range flagged {
			var details []string
			if s.HasDrift {
				details = append(details, fmt.Sprintf(tr.WeightProfileFmt, s.Drift30d, s.Recent30dAvg, s.PriorAvg))
			}
			if len(s.Anomalies) > 0 {
				worst := s.Anomalies[0]
				details = append(details, fmt.Sprintf(tr.AnomalyTagFmt, len(s.Anomalies), worst.Value, domain.FormatWeight(worst.Weight), worst.Date, worst.Impact))
			}
			fmt.Fprintf(&b, "- **%s:** %s\n", s.Subject, strings.Join(details, " • "))
		}
	}

	// Calculation formulas reference section.
	b.WriteString(tr.ReportFormulaSec)
	b.WriteString(tr.ReportFormulaIntro)
	b.WriteString(tr.ReportFormulaAvg)
	fmt.Fprintf(&b, tr.ReportFormulaRound, d.Settings.Threshold5, d.Settings.Threshold4, d.Settings.Threshold3)
	b.WriteString(tr.ReportFormulaNeeded)

	grades := d.FilterGrades(quarter, "", domain.SortByDateDesc)
	if len(grades) > 0 {
		b.WriteString(tr.ReportGradesSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s |\n",
			tr.ColDate, tr.ColQuarter, tr.ColSubject, tr.ColGrade, tr.ColWeight, tr.ColDraft, tr.ColComment)
		b.WriteString("|---|---:|---|---:|---:|---|---|\n")
		for _, g := range grades {
			draftMark := tr.NoWord
			if g.Draft {
				draftMark = tr.YesWord
			}
			fmt.Fprintf(&b, "| %s | %d | %s | %d | ×%s | %s | %s |\n",
				g.Date.Format("2006-01-02"), g.Quarter, g.Subject, g.Value, domain.FormatWeight(g.Weight), draftMark, g.Comment)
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
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", tr.ColSubject, tr.ColTeacher, tr.ColTarget, tr.ColNotes)
		b.WriteString("|---|---|---:|---|\n")
		for _, n := range d.Notes {
			goal := "—"
			if n.TargetGrade >= 3 {
				goal = strconv.Itoa(n.TargetGrade)
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", n.Subject, n.Teacher, goal, n.Notes)
		}
	}

	study := d.StudyAnalytics(now)
	if study.TotalCount > 0 {
		b.WriteString(tr.ReportStudySec)
		fmt.Fprintf(&b, "- **%s** | **%s** | **%s**\n\n",
			fmt.Sprintf(tr.FocusTodayLabel, tr.FormatDuration(study.TodayMinutes)),
			fmt.Sprintf(tr.FocusWeekLabel, tr.FormatDuration(study.WeekMinutes)),
			fmt.Sprintf(tr.FocusStreakLabel, study.StreakDays),
		)
		fmt.Fprintf(&b, "| %s | %s |\n", tr.ColSubject, tr.ColMinutes)
		b.WriteString("|---|---:|\n")
		for _, st := range study.BySubject {
			fmt.Fprintf(&b, "| %s | %s |\n", st.Subject, tr.FormatDuration(st.Minutes))
		}
	}

	return writeFileAtomic(filename, []byte(b.String()))
}

func formatMDQuarterCell(c domain.QuarterCell) string {
	if c.Count == 0 {
		return "—"
	}
	return fmt.Sprintf("%d (%.2f)", c.QuarterGrade, c.Average)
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
	if err := w.Write([]string{tr.ColDate, tr.ColQuarter, tr.ColSubject, tr.ColGrade, tr.ColWeight, tr.ColComment, tr.ColDraft}); err != nil {
		return err
	}
	for _, g := range d.FilterGrades(quarter, "", domain.SortByDateDesc) {
		draftStr := tr.NoWord
		if g.Draft {
			draftStr = tr.YesWord
		}
		row := []string{
			g.Date.Format("2006-01-02"),
			strconv.Itoa(g.Quarter),
			g.Subject,
			strconv.Itoa(g.Value),
			domain.FormatWeight(g.Weight),
			g.Comment,
			draftStr,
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

var icsWeekdays = [6]string{"MO", "TU", "WE", "TH", "FR", "SA"}

func escapeICS(s string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`;`, `\;`,
		`,`, `\,`,
		"\r\n", `\n`,
		"\n", `\n`,
	)
	return replacer.Replace(strings.TrimSpace(s))
}

func writeICSLine(b *strings.Builder, line string) {
	b.WriteString(line)
	b.WriteString("\r\n")
}

// exportICS writes an RFC 5545 iCalendar file containing the weekly schedule (recurring VEVENTs),
// upcoming exams, and active homework deadlines with 1-day VALARM reminders.
func exportICS(d *domain.Diary, filename string, tr i18n.Catalog) error {
	now := time.Now()
	dtStamp := now.UTC().Format("20060102T150405Z")

	localNow := now.In(time.Local)
	wd := int(localNow.Weekday())
	if wd == 0 {
		wd = 7
	}
	weekMonday := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, -(wd - 1))

	var b strings.Builder
	writeICSLine(&b, "BEGIN:VCALENDAR")
	writeICSLine(&b, "VERSION:2.0")
	writeICSLine(&b, "PRODID:-//ediary//Academic Diary//EN")
	writeICSLine(&b, "CALSCALE:GREGORIAN")
	writeICSLine(&b, "METHOD:PUBLISH")
	writeICSLine(&b, fmt.Sprintf("X-WR-CALNAME:ediary - %s", escapeICS(d.Owner)))

	for day := range domain.WeekdayCount {
		dayDate := weekMonday.AddDate(0, 0, day)
		for _, l := range d.LessonsForDay(day) {
			parsed, err := time.Parse("15:04", l.StartTime)
			if err != nil {
				continue
			}
			start := time.Date(dayDate.Year(), dayDate.Month(), dayDate.Day(), parsed.Hour(), parsed.Minute(), 0, 0, time.Local)
			end := start.Add(45 * time.Minute)

			writeICSLine(&b, "BEGIN:VEVENT")
			writeICSLine(&b, fmt.Sprintf("UID:ediary-lesson-%d@ediary.local", l.ID))
			writeICSLine(&b, fmt.Sprintf("DTSTAMP:%s", dtStamp))
			writeICSLine(&b, fmt.Sprintf("DTSTART:%s", start.Format("20060102T150405")))
			writeICSLine(&b, fmt.Sprintf("DTEND:%s", end.Format("20060102T150405")))
			writeICSLine(&b, fmt.Sprintf("RRULE:FREQ=WEEKLY;BYDAY=%s", icsWeekdays[day]))
			writeICSLine(&b, fmt.Sprintf("SUMMARY:%s", escapeICS(l.Subject)))
			if l.Room != "" {
				writeICSLine(&b, fmt.Sprintf("LOCATION:%s %s", escapeICS(tr.RoomShort), escapeICS(l.Room)))
			}
			writeICSLine(&b, "END:VEVENT")
		}
	}

	for _, ex := range d.FilterExams("", true, now) {
		exDate, err := time.Parse("2006-01-02", ex.Date)
		if err != nil {
			continue
		}
		summary := fmt.Sprintf("[%s] %s — %s", ex.Kind, ex.Subject, ex.Title)
		writeICSLine(&b, "BEGIN:VEVENT")
		writeICSLine(&b, fmt.Sprintf("UID:ediary-exam-%d@ediary.local", ex.ID))
		writeICSLine(&b, fmt.Sprintf("DTSTAMP:%s", dtStamp))
		writeICSLine(&b, fmt.Sprintf("DTSTART;VALUE=DATE:%s", exDate.Format("20060102")))
		writeICSLine(&b, fmt.Sprintf("DTEND;VALUE=DATE:%s", exDate.AddDate(0, 0, 1).Format("20060102")))
		writeICSLine(&b, fmt.Sprintf("SUMMARY:%s", escapeICS(summary)))
		if ex.Room != "" {
			writeICSLine(&b, fmt.Sprintf("LOCATION:%s %s", escapeICS(tr.RoomShort), escapeICS(ex.Room)))
		}
		if ex.Notes != "" {
			writeICSLine(&b, fmt.Sprintf("DESCRIPTION:%s", escapeICS(ex.Notes)))
		}
		writeICSLine(&b, "BEGIN:VALARM")
		writeICSLine(&b, "ACTION:DISPLAY")
		writeICSLine(&b, fmt.Sprintf("DESCRIPTION:%s: %s", escapeICS(tr.ICSReminderDesc), escapeICS(summary)))
		writeICSLine(&b, "TRIGGER:-P1D")
		writeICSLine(&b, "END:VALARM")
		writeICSLine(&b, "END:VEVENT")
	}

	for _, h := range d.FilterHomeworks("", true) {
		dueDate, err := time.Parse("2006-01-02", h.DueDate)
		if err != nil {
			continue
		}
		summary := fmt.Sprintf("%s: %s — %s", tr.ICSHWPrefix, h.Subject, h.Task)
		writeICSLine(&b, "BEGIN:VEVENT")
		writeICSLine(&b, fmt.Sprintf("UID:ediary-hw-%d@ediary.local", h.ID))
		writeICSLine(&b, fmt.Sprintf("DTSTAMP:%s", dtStamp))
		writeICSLine(&b, fmt.Sprintf("DTSTART;VALUE=DATE:%s", dueDate.Format("20060102")))
		writeICSLine(&b, fmt.Sprintf("DTEND;VALUE=DATE:%s", dueDate.AddDate(0, 0, 1).Format("20060102")))
		writeICSLine(&b, fmt.Sprintf("SUMMARY:%s", escapeICS(summary)))
		writeICSLine(&b, "BEGIN:VALARM")
		writeICSLine(&b, "ACTION:DISPLAY")
		writeICSLine(&b, fmt.Sprintf("DESCRIPTION:%s: %s", escapeICS(tr.ICSReminderDesc), escapeICS(summary)))
		writeICSLine(&b, "TRIGGER:-P1D")
		writeICSLine(&b, "END:VALARM")
		writeICSLine(&b, "END:VEVENT")
	}

	writeICSLine(&b, "END:VCALENDAR")
	return writeFileAtomic(filename, []byte(b.String()))
}

// FormatConsoleSummary builds a localized plain-text summary for the -summary CLI flag.
func FormatConsoleSummary(d *domain.Diary, quarter int, now time.Time, includeDrafts bool, tr i18n.Catalog) string {
	var b strings.Builder
	dash := d.Dashboard(quarter, now, includeDrafts)

	fmt.Fprintf(&b, tr.SummaryHeaderFmt, d.Owner, tr.QuarterLabel(quarter))
	fmt.Fprintf(&b, tr.SummaryMetrics, dash.OverallAvg, dash.TotalGrades, dash.ActiveHW, dash.OverdueHW)
	fmt.Fprintf(&b, tr.SummaryStudyLine,
		tr.FormatDuration(dash.Study.TodayMinutes),
		tr.FormatDuration(dash.Study.WeekMinutes),
		dash.Study.StreakDays,
	)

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

	if len(dash.DriftAlerts) > 0 {
		fmt.Fprintf(&b, "%s:\n", tr.DashDriftSec)
		for _, st := range dash.DriftAlerts {
			var parts []string
			if st.HasDrift {
				parts = append(parts, fmt.Sprintf(tr.WeightProfileFmt, st.Drift30d, st.Recent30dAvg, st.PriorAvg))
			}
			if len(st.Anomalies) > 0 {
				w := st.Anomalies[0]
				parts = append(parts, fmt.Sprintf(tr.AnomalyTagFmt, len(st.Anomalies), w.Value, domain.FormatWeight(w.Weight), w.Date, w.Impact))
			}
			fmt.Fprintf(&b, "  ! %-16s  %s\n", st.Subject, strings.Join(parts, " • "))
		}
		b.WriteByte('\n')
	}

	stats := d.SubjectStats(quarter, "", includeDrafts, now)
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
