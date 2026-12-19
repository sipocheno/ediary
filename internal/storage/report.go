package storage

import (
	"archive/zip"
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

// Export atomically writes a localized report using the current wall-clock time.
func Export(d *domain.Diary, quarter int, filename string, includeDrafts bool, tr i18n.Catalog) (string, error) {
	return ExportAt(d, quarter, filename, includeDrafts, time.Now(), tr)
}

// ExportAt atomically writes a localized report in JSON (.json), Markdown (.md),
// HTML (.html), CSV (.csv), iCalendar (.ics), or a complete all-in-one ZIP archive (.zip)
// evaluated deterministically at timestamp now.
func ExportAt(d *domain.Diary, quarter int, filename string, includeDrafts bool, now time.Time, tr i18n.Catalog) (string, error) {
	if now.IsZero() {
		now = time.Now()
	}
	filename = ExpandUserPath(filename)
	if filename == "" {
		filename = fmt.Sprintf("diary_export_%s.json", now.Format("2006-01-02_15-04-05"))
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		filename += ".json"
		ext = ".json"
	}

	switch ext {
	case ".json":
		data, err := buildJSONBytes(d, quarter, includeDrafts, now, tr)
		if err != nil {
			return "", err
		}
		return filename, writeFileAtomic(filename, data)

	case ".md":
		data := buildMarkdownBytes(d, quarter, includeDrafts, now, tr)
		return filename, writeFileAtomic(filename, data)

	case ".html", ".htm":
		data := buildHTMLBytes(d, quarter, includeDrafts, now, tr)
		return filename, writeFileAtomic(filename, data)

	case ".csv":
		data, err := buildCSVBytes(d, quarter, tr)
		if err != nil {
			return "", err
		}
		return filename, writeFileAtomic(filename, data)

	case ".ics":
		data := buildICSBytes(d, now, tr)
		return filename, writeFileAtomic(filename, data)

	case ".zip":
		data, err := buildZIPBundleBytes(d, quarter, includeDrafts, now, tr)
		if err != nil {
			return "", err
		}
		return filename, writeFileAtomic(filename, data)

	default:
		return "", fmt.Errorf("unsupported export format %q (available: .json, .md, .html, .csv, .ics, .zip)", ext)
	}
}

func buildZIPBundleBytes(d *domain.Diary, quarter int, includeDrafts bool, now time.Time, tr i18n.Catalog) ([]byte, error) {
	jsonBytes, err := buildJSONBytes(d, quarter, includeDrafts, now, tr)
	if err != nil {
		return nil, err
	}
	csvBytes, err := buildCSVBytes(d, quarter, tr)
	if err != nil {
		return nil, err
	}
	mdBytes := buildMarkdownBytes(d, quarter, includeDrafts, now, tr)
	htmlBytes := buildHTMLBytes(d, quarter, includeDrafts, now, tr)
	icsBytes := buildICSBytes(d, now, tr)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	files := []struct {
		name string
		data []byte
	}{
		{"diary.json", jsonBytes},
		{"report.md", mdBytes},
		{"report.html", htmlBytes},
		{"grades.csv", csvBytes},
		{"schedule.ics", icsBytes},
	}

	for _, f := range files {
		hdr := &zip.FileHeader{
			Name:     f.name,
			Method:   zip.Deflate,
			Modified: now,
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			_ = zw.Close()
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildJSONBytes(d *domain.Diary, quarter int, includeDrafts bool, now time.Time, tr i18n.Catalog) ([]byte, error) {
	payload := domain.ExportPayload{
		ExportedAt:    now,
		Period:        tr.QuarterLabel(quarter),
		IncludeDrafts: includeDrafts,
		OverallAvg:    d.OverallAverage(quarter, includeDrafts),
		Stats:         d.SubjectStats(quarter, "", includeDrafts, now),
		Categories:    d.CategoryStats(quarter, "", includeDrafts),
		Annual:        d.AnnualMatrix("", includeDrafts),
		Attendance:    d.AttendanceAnalytics(quarter),
		Study:         d.StudyAnalytics(now),
		Diary:         *d,
	}
	return json.MarshalIndent(payload, "", "  ")
}

var mdCellEscaper = strings.NewReplacer(
	`|`, `\|`,
	"\r\n", " ",
	"\n", " ",
	"\r", " ",
)

func escapeMDCell(s string) string {
	return mdCellEscaper.Replace(strings.TrimSpace(s))
}

func buildMarkdownBytes(d *domain.Diary, quarter int, includeDrafts bool, now time.Time, tr i18n.Catalog) []byte {
	var b strings.Builder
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
			escapeMDCell(s.Subject), s.Count, s.Average, s.QuarterGrade, driftStr,
			formatMDTarget(s.Targets[0], tr), formatMDTarget(s.Targets[1], tr), formatMDTarget(s.Targets[2], tr),
		)
	}

	cats := d.CategoryStats(quarter, "", includeDrafts)
	if len(cats) > 0 {
		b.WriteString(tr.ReportCatSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", tr.ColCategory, tr.ColGrade, tr.ColAvg, tr.ReportShareCol)
		b.WriteString("|---|---:|---:|---:|\n")
		for _, c := range cats {
			fmt.Fprintf(&b, "| %s | %d | %.2f | %d%% |\n",
				escapeMDCell(tr.FormatGradeCategory(c.Category)), c.Count, c.Average, c.WeightSharePct)
		}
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
					escapeMDCell(r.Subject),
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
			fmt.Fprintf(&b, "- **%s:** %s\n", escapeMDCell(s.Subject), strings.Join(details, " • "))
		}
	}

	b.WriteString(tr.ReportFormulaSec)
	b.WriteString(tr.ReportFormulaIntro)
	b.WriteString(tr.ReportFormulaAvg)
	fmt.Fprintf(&b, tr.ReportFormulaRound, d.Settings.Threshold5, d.Settings.Threshold4, d.Settings.Threshold3)
	b.WriteString(tr.ReportFormulaNeeded)

	numericGrades := d.FilterGrades(quarter, "", domain.SortByDateDesc)
	if len(numericGrades) > 0 {
		b.WriteString(tr.ReportGradesSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n",
			tr.ColDate, tr.ColQuarter, tr.ColSubject, tr.ColGrade, tr.ColWeight, tr.ColCategory, tr.ColDraft, tr.ColComment)
		b.WriteString("|---|---:|---|---:|---:|---|---|---|\n")
		for _, g := range numericGrades {
			draftMark := tr.NoWord
			if g.Draft {
				draftMark = tr.YesWord
			}
			catStr := "—"
			if g.Category != "" {
				catStr = tr.FormatGradeCategoryShort(g.Category)
			}
			fmt.Fprintf(&b, "| %s | %d | %s | %d | ×%s | %s | %s | %s |\n",
				g.Date.Format("2006-01-02"), g.Quarter, escapeMDCell(g.Subject), g.Value, domain.FormatWeight(g.Weight),
				escapeMDCell(catStr), draftMark, escapeMDCell(g.Comment))
		}
	}

	remarks := d.FilterRemarks(quarter, "")
	if len(remarks) > 0 {
		b.WriteString(tr.ReportRemarksSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
			tr.ColDate, tr.ColQuarter, tr.ColSubject, tr.ColStatus, tr.ColComment)
		b.WriteString("|---|---:|---|---|---|\n")
		for _, r := range remarks {
			st := "!"
			if r.Resolved {
				st = tr.RemarkResolvedTag
			}
			fmt.Fprintf(&b, "| %s | %d | %s | %s | %s |\n",
				r.Date.Format("2006-01-02"), r.Quarter, escapeMDCell(r.Subject), st, escapeMDCell(r.Text))
		}
	}

	attList := d.FilterAttendance(quarter, "")
	if len(attList) > 0 {
		b.WriteString(tr.ReportAttSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n",
			tr.ColDate, tr.ColQuarter, tr.ColSubject, tr.ColStatus, tr.ColLessons, tr.ColReason)
		b.WriteString("|---|---:|---|---|---:|---|\n")
		for _, a := range attList {
			fmt.Fprintf(&b, "| %s | %d | %s | %s | %d | %s |\n",
				a.Date.Format("2006-01-02"), a.Quarter, escapeMDCell(a.Subject),
				escapeMDCell(tr.FormatAttendanceKind(a.Kind)), a.Lessons, escapeMDCell(a.Reason))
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
				ex.Date, escapeMDCell(ex.Kind), escapeMDCell(ex.Subject), escapeMDCell(ex.Title), prep)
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
			fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", escapeMDCell(n.Subject), escapeMDCell(n.Teacher), goal, escapeMDCell(n.Notes))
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
			fmt.Fprintf(&b, "| %s | %s |\n", escapeMDCell(st.Subject), tr.FormatDuration(st.Minutes))
		}

		if len(study.ByTarget) > 0 {
			b.WriteString(tr.ReportLinkedSec)
			fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", tr.ColType, tr.ColSubject, tr.ColTitleNotes, tr.ColMinutes)
			b.WriteString("|---|---|---|---:|\n")
			for _, lt := range study.ByTarget {
				tag := tr.QueueTagHW
				if lt.TargetKind == domain.TargetKindExam {
					tag = tr.QueueTagExam
				}
				fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", tag, escapeMDCell(lt.Subject), escapeMDCell(lt.TargetTitle), tr.FormatDuration(lt.Minutes))
			}
		}
	}

	return []byte(b.String())
}

func formatMDQuarterCell(c domain.QuarterCell) string {
	if c.Count == 0 && !c.Frozen {
		return "—"
	}
	if c.Frozen {
		return fmt.Sprintf("%d* (%.2f)", c.QuarterGrade, c.Average)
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

func buildCSVBytes(d *domain.Diary, quarter int, tr i18n.Catalog) ([]byte, error) {
	var buf bytes.Buffer
	// Write UTF-8 BOM so Excel and Numbers detect Unicode encoding automatically.
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	w := csv.NewWriter(&buf)
	if err := w.Write([]string{tr.ColDate, tr.ColQuarter, tr.ColSubject, tr.ColGrade, tr.ColWeight, tr.ColComment, tr.ColDraft, tr.ColCategory}); err != nil {
		return nil, err
	}
	for _, entry := range d.FilterGradesAndRemarks(quarter, "", domain.SortByDateDesc) {
		var row []string
		if entry.IsRemark {
			r := entry.Remark
			status := tr.NoWord
			if r.Resolved {
				status = tr.RemarkResolvedTag
			}
			row = []string{
				r.Date.Format("2006-01-02"),
				strconv.Itoa(r.Quarter),
				r.Subject,
				"!",
				"",
				r.Text,
				status,
				"",
			}
		} else {
			g := entry.Grade
			draftStr := tr.NoWord
			if g.Draft {
				draftStr = tr.YesWord
			}
			row = []string{
				g.Date.Format("2006-01-02"),
				strconv.Itoa(g.Quarter),
				g.Subject,
				strconv.Itoa(g.Value),
				domain.FormatWeight(g.Weight),
				g.Comment,
				draftStr,
				g.Category,
			}
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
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

// buildICSBytes builds an RFC 5545 iCalendar payload containing weekly and bi-weekly (INTERVAL=2)
// lessons, upcoming exams, and active homework deadlines with 1-day VALARM reminders.
func buildICSBytes(d *domain.Diary, now time.Time, tr i18n.Catalog) []byte {
	dtStamp := now.UTC().Format("20060102T150405Z")

	localNow := now.In(time.Local)
	wd := int(localNow.Weekday())
	if wd == 0 {
		wd = 7
	}
	weekMonday := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, -(wd - 1))
	curParity := domain.CurrentWeekParity(weekMonday)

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

			lessonDate := dayDate
			rrule := fmt.Sprintf("RRULE:FREQ=WEEKLY;BYDAY=%s", icsWeekdays[day])
			summary := l.Subject
			if l.WeekParity == domain.WeekOdd || l.WeekParity == domain.WeekEven {
				if l.WeekParity != curParity {
					lessonDate = dayDate.AddDate(0, 0, 7)
				}
				rrule = fmt.Sprintf("RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=%s", icsWeekdays[day])
				summary = fmt.Sprintf("%s (%s)", l.Subject, tr.WeekParityShort[l.WeekParity])
			}

			start := time.Date(lessonDate.Year(), lessonDate.Month(), lessonDate.Day(), parsed.Hour(), parsed.Minute(), 0, 0, time.Local)
			end := start.Add(45 * time.Minute)

			writeICSLine(&b, "BEGIN:VEVENT")
			writeICSLine(&b, fmt.Sprintf("UID:ediary-lesson-%d@ediary.local", l.ID))
			writeICSLine(&b, fmt.Sprintf("DTSTAMP:%s", dtStamp))
			writeICSLine(&b, fmt.Sprintf("DTSTART:%s", start.Format("20060102T150405")))
			writeICSLine(&b, fmt.Sprintf("DTEND:%s", end.Format("20060102T150405")))
			writeICSLine(&b, rrule)
			writeICSLine(&b, fmt.Sprintf("SUMMARY:%s", escapeICS(summary)))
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
	return []byte(b.String())
}

// FormatConsoleSummary builds a localized plain-text summary for the -summary CLI flag.
func FormatConsoleSummary(d *domain.Diary, quarter int, now time.Time, includeDrafts bool, tr i18n.Catalog) string {
	if now.IsZero() {
		now = time.Now()
	}
	var b strings.Builder
	dash := d.Dashboard(quarter, now, includeDrafts)

	fmt.Fprintf(&b, tr.SummaryHeaderFmt, d.Owner, tr.QuarterLabel(quarter))
	fmt.Fprintf(&b, tr.SummaryMetrics, dash.OverallAvg, dash.TotalGrades, dash.ActiveRemarks, dash.ActiveHW, dash.OverdueHW)
	if dash.Attendance.TotalRecords > 0 {
		fmt.Fprintf(&b, tr.SummaryAttLine,
			dash.Attendance.TotalLessons, dash.Attendance.AbsentLessons,
			dash.Attendance.SickLessons, dash.Attendance.ExcusedLessons, dash.Attendance.LateCount)
	}
	fmt.Fprintf(&b, tr.SummaryStudyLine,
		tr.FormatDuration(dash.Study.TodayMinutes),
		tr.FormatDuration(dash.Study.WeekMinutes),
		dash.Study.StreakDays,
	)

	if len(dash.Conflicts) > 0 {
		b.WriteString(tr.SummaryConflicts)
		for _, c := range dash.Conflicts {
			fmt.Fprintf(&b, "  ! "+tr.ConflictLineFmt+"\n", tr.ShortWeekdays[c.Day], c.StartTime, c.LessonA.Subject, c.LessonB.Subject)
		}
		b.WriteByte('\n')
	}

	if len(dash.Overloads) > 0 {
		b.WriteString(tr.SummaryOverloads)
		for _, ov := range dash.Overloads {
			fmt.Fprintf(&b, "  ! "+tr.OverloadLineFmt+"\n", ov.Date, ov.Exams, ov.Homeworks)
		}
		b.WriteByte('\n')
	}

	if len(dash.SmartQueue) > 0 {
		b.WriteString(tr.SummaryQueue)
		limit := min(5, len(dash.SmartQueue))
		for i := range limit {
			item := dash.SmartQueue[i]
			tag := tr.QueueTagHW
			if item.Kind == domain.TargetKindExam {
				tag = tr.QueueTagExam
			}
			reasons := make([]string, 0, len(item.Reasons))
			for _, r := range item.Reasons {
				reasons = append(reasons, tr.FormatQueueReason(r))
			}
			focusNote := ""
			if item.FocusMinutes > 0 {
				focusNote = fmt.Sprintf(" [⏱ %s]", tr.FormatDuration(item.FocusMinutes))
			}
			reasonNote := ""
			if len(reasons) > 0 {
				reasonNote = " (" + strings.Join(reasons, ", ") + ")"
			}
			fmt.Fprintf(&b, "  %d. [%s %s] %s — %s (%s)%s%s\n",
				i+1, fmt.Sprintf(tr.QueueScoreFmt, item.Score), tag,
				item.Subject, item.Title, item.DueDate, focusNote, reasonNote,
			)
		}
		b.WriteByte('\n')
	}

	if dash.DayIndex >= 0 && len(dash.TodayLessons) > 0 {
		fmt.Fprintf(&b, tr.SummaryLessons, tr.Weekdays[dash.DayIndex], tr.WeekParityLabels[dash.WeekParity])
		for i, l := range dash.TodayLessons {
			room := l.Room
			if room == "" {
				room = "—"
			}
			paritySuffix := ""
			if l.WeekParity != domain.WeekAll {
				paritySuffix = fmt.Sprintf(" [%s]", tr.WeekParityShort[l.WeekParity])
			}
			fmt.Fprintf(&b, "  %d. %s  %s%s (%s %s)\n", i+1, l.StartTime, l.Subject, paritySuffix, tr.RoomShort, room)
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
