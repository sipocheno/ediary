package storage

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

// ExportOptions configures deterministic report export.
type ExportOptions struct {
	Period                  int
	Filename                string
	IncludeDrafts           bool
	AttendanceWarnThreshold int
	Now                     time.Time
}

// ConsoleSummaryJSON is the machine-readable payload printed by `-summary -format json`
// for status-bar integrations (tmux, SketchyBar, Waybar, Starship).
type ConsoleSummaryJSON struct {
	GeneratedAt        time.Time                 `json:"generated_at"`
	Owner              string                    `json:"owner"`
	AcademicYear       string                    `json:"academic_year"`
	IsArchiveYear      bool                      `json:"is_archive_year"`
	Period             string                    `json:"period"`
	PeriodFrozen       bool                      `json:"period_frozen"`
	GradingScale       string                    `json:"grading_scale"`
	PeriodMode         string                    `json:"period_mode"`
	OverallAvg         float64                   `json:"overall_avg"`
	OverallTier        int                       `json:"overall_tier"`
	CreditGPA          *domain.CreditGPASummary  `json:"credit_gpa,omitempty"`
	TotalGrades        int                       `json:"total_grades"`
	ActiveRemarks      int                       `json:"active_remarks"`
	ActiveHW           int                       `json:"active_hw"`
	OverdueHW          int                       `json:"overdue_hw"`
	DueReviews         int                       `json:"due_reviews"`
	LiveLesson         domain.LiveLessonInfo     `json:"live_lesson"`
	ActiveTimer        *domain.TimerState        `json:"active_timer,omitempty"`
	FocusTodayMin      int                       `json:"focus_today_min"`
	FocusWeekMin       int                       `json:"focus_week_min"`
	FocusDailyGoalMin  int                       `json:"focus_daily_goal_min"`
	FocusWeeklyGoalMin int                       `json:"focus_weekly_goal_min"`
	StreakDays         int                       `json:"streak_days"`
	Workload           domain.WorkloadReport     `json:"workload"`
	Attendance         domain.AttendanceSummary  `json:"attendance"`
	Conflicts          []domain.ScheduleConflict `json:"conflicts,omitempty"`
	Overloads          []domain.DayLoad          `json:"overloads,omitempty"`
	SmartQueue         []domain.ActionItem       `json:"smart_queue,omitempty"`
	TodayLessons       []domain.EffectiveLesson  `json:"today_lessons,omitempty"`
	SubjectStats       []domain.SubjectStat      `json:"subject_stats,omitempty"`
}

// ExportBytes builds an in-memory export payload for Telegram sendDocument, Web API downloads, and disk Export.
func ExportBytes(d *domain.Diary, format string, opts ExportOptions, tr i18n.Catalog) (data []byte, suggestedName, contentType string, err error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	attWarn := opts.AttendanceWarnThreshold
	if attWarn <= 0 {
		attWarn = domain.AttendanceUnexcusedWarnThreshold
	}
	stamp := now.Format("2006-01-02")

	switch strings.ToLower(strings.TrimPrefix(strings.TrimSpace(format), ".")) {
	case "json":
		data, err = buildJSONBytes(d, opts.Period, opts.IncludeDrafts, attWarn, now, tr)
		return data, fmt.Sprintf("ediary_%s.json", stamp), "application/json", err
	case "md", "markdown":
		return buildMarkdownBytes(d, opts.Period, opts.IncludeDrafts, now, tr),
			fmt.Sprintf("ediary_report_%s.md", stamp), "text/markdown; charset=utf-8", nil
	case "obsidian", "obsidian.md":
		return buildObsidianMarkdownBytes(d, opts.Period, opts.IncludeDrafts, now, tr),
			fmt.Sprintf("ediary_%s.obsidian.md", stamp), "text/markdown; charset=utf-8", nil
	case "html", "htm":
		return buildHTMLBytes(d, opts.Period, opts.IncludeDrafts, attWarn, now, tr),
			fmt.Sprintf("ediary_report_%s.html", stamp), "text/html; charset=utf-8", nil
	case "csv":
		data, err = buildCSVBytes(d, opts.Period, opts.IncludeDrafts, tr)
		return data, fmt.Sprintf("ediary_grades_%s.csv", stamp), "text/csv; charset=utf-8", err
	case "ics":
		return buildICSBytes(d, now, tr),
			fmt.Sprintf("ediary_schedule_%s.ics", stamp), "text/calendar; charset=utf-8", nil
	case "zip":
		data, err = buildZIPBundleBytes(d, opts.Period, opts.IncludeDrafts, attWarn, now, tr)
		return data, fmt.Sprintf("ediary_bundle_%s.zip", stamp), "application/zip", err
	case "wrapped", "wrapped.html":
		wr := domain.BuildWrappedReport(d, d.ActiveYear(), opts.Period, now)
		data, err = BuildWrappedHTMLBytes(wr, tr)
		return data, fmt.Sprintf("ediary_wrapped_%s.html", stamp), "text/html; charset=utf-8", err
	case "wrapped.md":
		wr := domain.BuildWrappedReport(d, d.ActiveYear(), opts.Period, now)
		data = BuildWrappedMarkdownBytes(wr, tr)
		return data, fmt.Sprintf("ediary_wrapped_%s.md", stamp), "text/markdown; charset=utf-8", nil
	default:
		return nil, "", "", fmt.Errorf("unsupported export format %q (available: json, md, obsidian, html, csv, ics, zip, wrapped, wrapped.md)", format)
	}
}

// Export atomically writes a localized report in JSON (.json), Markdown (.md), Obsidian Markdown (.obsidian.md),
// HTML (.html), CSV (.csv), iCalendar (.ics), or a complete 5-file ZIP archive (.zip).
func Export(d *domain.Diary, opts ExportOptions, tr i18n.Catalog) (string, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	filename := ExpandUserPath(opts.Filename)
	if filename == "" {
		filename = fmt.Sprintf("diary_export_%s.json", now.Format("2006-01-02_15-04-05"))
	}

	low := strings.ToLower(filename)
	var fmtKey string
	switch {
	case strings.HasSuffix(low, ".obsidian.md"):
		fmtKey = "obsidian"
	case strings.HasSuffix(low, ".wrapped.html"):
		fmtKey = "wrapped"
	case strings.HasSuffix(low, ".wrapped.md"):
		fmtKey = "wrapped.md"
	default:
		ext := strings.ToLower(filepath.Ext(filename))
		if ext == "" {
			filename += ".json"
			ext = ".json"
		}
		fmtKey = strings.TrimPrefix(ext, ".")
	}

	data, _, _, err := ExportBytes(d, fmtKey, opts, tr)
	if err != nil {
		return "", err
	}
	return filename, writeFileAtomic(filename, data, exportFilePerm)
}

func formatReportPeriodWeights(yc domain.YearConfig) string {
	n := yc.PeriodCount()
	parts := make([]string, n)
	for i := range n {
		parts[i] = domain.FormatWeight(yc.PeriodWeight(i + 1))
	}
	return strings.Join(parts, ", ")
}

func buildZIPBundleBytes(d *domain.Diary, period int, includeDrafts bool, attWarn int, now time.Time, tr i18n.Catalog) ([]byte, error) {
	jsonBytes, err := buildJSONBytes(d, period, includeDrafts, attWarn, now, tr)
	if err != nil {
		return nil, err
	}
	csvBytes, err := buildCSVBytes(d, period, includeDrafts, tr)
	if err != nil {
		return nil, err
	}
	mdBytes := buildMarkdownBytes(d, period, includeDrafts, now, tr)
	htmlBytes := buildHTMLBytes(d, period, includeDrafts, attWarn, now, tr)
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

func buildJSONBytes(d *domain.Diary, period int, includeDrafts bool, attWarn int, now time.Time, tr i18n.Catalog) ([]byte, error) {
	yc := d.EffectiveYearConfig(period)
	stats := d.SubjectStats(period, "", includeDrafts, now)
	cg := domain.CreditWeightedGPA(stats, yc)
	payload := domain.ExportPayload{
		ExportedAt:    now,
		AcademicYear:  d.ActiveYear(),
		Period:        tr.PeriodLabel(period, yc.PeriodMode),
		GradingScale:  yc.GradingScale,
		PeriodMode:    yc.PeriodMode,
		IncludeDrafts: includeDrafts,
		OverallAvg:    d.OverallAverage(period, includeDrafts),
		Stats:         stats,
		Categories:    d.CategoryStats(period, "", includeDrafts),
		Annual:        d.AnnualMatrix("", includeDrafts),
		Attendance:    d.AttendanceAnalyticsWithThreshold(period, attWarn),
		Study:         d.StudyAnalytics(now),
		Diary:         *d,
	}
	if cg.Valid {
		payload.CreditGPA = &cg
	}
	return json.Marshal(payload, jsontext.WithIndent("  "))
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

// buildObsidianMarkdownBytes produces an Obsidian-compatible Markdown note with YAML frontmatter,
// Obsidian Tasks checklist syntax (`- [ ] ... 📅 YYYY-MM-DD`), tags, and grade averages (Part III.8).
func buildObsidianMarkdownBytes(d *domain.Diary, period int, includeDrafts bool, now time.Time, tr i18n.Catalog) []byte {
	yc := d.EffectiveYearConfig(period)
	scale := yc.GradingScale
	stats := d.SubjectStats(period, "", includeDrafts, now)
	overall := d.OverallAverage(period, includeDrafts)

	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "type: ediary-snapshot\n")
	fmt.Fprintf(&b, "owner: %q\n", d.Owner)
	fmt.Fprintf(&b, "academic_year: %q\n", d.ActiveYear())
	fmt.Fprintf(&b, "period: %q\n", tr.PeriodLabel(period, yc.PeriodMode))
	fmt.Fprintf(&b, "scale: %q\n", scale)
	fmt.Fprintf(&b, "overall_avg: %.2f\n", overall)
	fmt.Fprintf(&b, "updated: %s\n", now.Format("2006-01-02"))
	b.WriteString("tags:\n  - ediary\n  - study\n---\n\n")

	fmt.Fprintf(&b, tr.Report.ObsidianTitleFmt, d.Owner, d.ActiveYear())
	fmt.Fprintf(&b, "> **%s:** %s (%s)\n\n", tr.Report.OverallAvg, domain.FormatAverage(overall, scale), tr.PeriodLabel(period, yc.PeriodMode))

	hws := d.FilterHomeworks("", false)
	if len(hws) > 0 {
		b.WriteString(tr.Report.HWSec)
		for _, h := range hws {
			box := "[ ]"
			if h.Done {
				box = "[x]"
			}
			prio := ""
			if h.Priority {
				prio = " ⏫"
			}
			rec := ""
			switch h.Recurrence {
			case domain.RecurrenceWeekly:
				rec = " 🔁 every week"
			case domain.RecurrenceBiweekly:
				rec = " 🔁 every 2 weeks"
			case domain.RecurrenceWeekdays:
				rec = " 🔁 every weekday"
			}
			tagStr := ""
			for _, tg := range h.Tags {
				tagStr += " #" + tg
			}
			fmt.Fprintf(&b, "- %s **%s** — %s%s%s%s 📅 %s <!-- ediary:hw:%d -->\n", box, escapeMDCell(h.Subject), escapeMDCell(h.Task), prio, tagStr, rec, h.DueDate, h.ID)
			for _, st := range h.Subtasks {
				sbox := "[ ]"
				if st.Done {
					sbox = "[x]"
				}
				msSuffix := ""
				if st.DueDate != "" {
					msSuffix += " 📅 " + st.DueDate
				}
				if st.EstMinutes > 0 {
					msSuffix += fmt.Sprintf(" (~%dm)", st.EstMinutes)
				}
				fmt.Fprintf(&b, "  - %s %s%s\n", sbox, escapeMDCell(st.Title), msSuffix)
			}
		}
		b.WriteByte('\n')
	}

	exams := d.FilterExams("", true, now)
	if len(exams) > 0 {
		b.WriteString(tr.Report.ExamsSec)
		for _, ex := range exams {
			box := "[ ]"
			if ex.Prepared {
				box = "[x]"
			}
			fmt.Fprintf(&b, "- %s [%s] **%s** — %s 📅 %s #exam\n", box, escapeMDCell(ex.Kind), escapeMDCell(ex.Subject), escapeMDCell(ex.Title), ex.Date)
		}
		b.WriteByte('\n')
	}

	if len(stats) > 0 {
		b.WriteString(tr.Report.StatsSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", tr.Cols.Subject, tr.Cols.Grade, tr.Cols.Avg, tr.Cols.Final)
		b.WriteString("|---|---:|---:|---:|\n")
		for _, s := range stats {
			fmt.Fprintf(&b, "| [[%s]] | %d | %s | %s |\n",
				escapeMDCell(s.Subject), s.Count,
				domain.FormatAverage(s.Average, scale),
				domain.FormatGradeValue(s.PeriodGrade100, scale),
			)
		}
	}

	return []byte(b.String())
}

func buildMarkdownBytes(d *domain.Diary, period int, includeDrafts bool, now time.Time, tr i18n.Catalog) []byte {
	var b strings.Builder
	yc := d.EffectiveYearConfig(period)
	activeYC := d.ActiveYearConfig()
	activeScale := activeYC.GradingScale
	scale := yc.GradingScale
	spec := yc.ScaleSpec()
	pMode := yc.PeriodMode
	pCount := yc.PeriodCount()
	stats := d.SubjectStats(period, "", includeDrafts, now)
	cg := domain.CreditWeightedGPA(stats, yc)

	draftsState := tr.Report.DraftsExcl
	if includeDrafts {
		draftsState = tr.Report.DraftsIncl
	}

	fmt.Fprintf(&b, tr.Report.TitleFmt, d.Owner, d.ActiveYear())
	fmt.Fprintf(&b, "- **%s:** %s\n", tr.Nav.PeriodWord, tr.PeriodLabel(period, pMode))
	fmt.Fprintf(&b, "- **%s:** %s\n", tr.Report.ScaleLabel, tr.GradingScaleLabel(scale))
	fmt.Fprintf(&b, "- **%s:** %s\n", tr.Report.OverallAvg, domain.FormatAverage(d.OverallAverage(period, includeDrafts), scale))
	if cg.Valid {
		fmt.Fprintf(&b, "- **%s:** %s (%s, %d/%d)\n",
			tr.Report.CreditGPALabel,
			domain.FormatAverage(cg.Avg, scale),
			domain.FormatCredits(cg.TotalCredits),
			cg.CoveredSubjects, cg.TotalSubjects,
		)
	}
	if yc.HasCustomPeriodWeights() {
		fmt.Fprintf(&b, "- **%s:** %s\n", tr.Report.PeriodWeightsLabel, formatReportPeriodWeights(yc))
	}
	fmt.Fprintf(&b, "- **%s:** %.2f / %.2f / %.2f\n", tr.Report.Thresholds, yc.Thresholds[0], yc.Thresholds[1], yc.Thresholds[2])
	fmt.Fprintf(&b, "- **%s:** %s\n", tr.Report.DraftsMode, draftsState)
	fmt.Fprintf(&b, "- **%s:** %s\n\n", tr.Nav.GeneratedLabel, now.Format("2006-01-02 15:04"))

	b.WriteString(tr.Report.StatsSec)
	fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n",
		tr.Cols.Subject, tr.Cols.Grade, tr.Cols.Avg, tr.Cols.Final, tr.Cols.Drift,
		fmt.Sprintf(tr.Cols.ToFmt, yc.Thresholds[0]),
		fmt.Sprintf(tr.Cols.ToFmt, yc.Thresholds[1]),
		fmt.Sprintf(tr.Cols.ToFmt, yc.Thresholds[2]),
	)
	b.WriteString("|---|---:|---:|---:|---:|---|---|---|\n")

	for _, s := range stats {
		driftStr := "—"
		if s.HasDrift {
			driftStr = fmt.Sprintf("%+.2f", s.Drift30d)
		}
		fmt.Fprintf(&b, "| %s | %d | %s | %s | %s | %s | %s | %s |\n",
			escapeMDCell(s.Subject), s.Count,
			domain.FormatAverage(s.Average, scale),
			domain.FormatGradeValue(s.PeriodGrade100, scale),
			driftStr,
			formatMDTarget(s.Targets[0], scale, tr),
			formatMDTarget(s.Targets[1], scale, tr),
			formatMDTarget(s.Targets[2], scale, tr),
		)
	}

	cats := d.CategoryStats(period, "", includeDrafts)
	if len(cats) > 0 {
		b.WriteString(tr.Report.CatSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", tr.Grades.ColCategory, tr.Cols.Grade, tr.Cols.Avg, tr.Report.ShareCol)
		b.WriteString("|---|---:|---:|---:|\n")
		for _, c := range cats {
			fmt.Fprintf(&b, "| %s | %d | %s | %d%% |\n",
				escapeMDCell(tr.FormatGradeCategory(c.Category)), c.Count,
				domain.FormatAverage(c.Average, scale), c.WeightSharePct)
		}
	}

	if period == 0 {
		matrix := d.AnnualMatrix("", includeDrafts)
		if len(matrix) > 0 {
			b.WriteString(tr.Report.AnnualSec)
			if annCG := domain.AnnualCreditGPA(matrix, yc); annCG.Valid {
				fmt.Fprintf(&b, "- **%s:** %s (%s, %d/%d)\n\n",
					tr.Report.CreditGPALabel,
					domain.FormatAverage(annCG.Avg, scale),
					domain.FormatCredits(annCG.TotalCredits),
					annCG.CoveredSubjects, annCG.TotalSubjects,
				)
			}
			fmt.Fprintf(&b, "| %s |", tr.Cols.Subject)
			for i := range pCount {
				fmt.Fprintf(&b, " %s |", tr.PeriodShort(i+1, pMode))
			}
			fmt.Fprintf(&b, " %s | %s |\n", tr.Cols.YearAvg, tr.Cols.Annual)

			b.WriteString("|---|")
			for range pCount {
				b.WriteString("---|")
			}
			b.WriteString("---:|---:|\n")

			for _, r := range matrix {
				fmt.Fprintf(&b, "| %s |", escapeMDCell(r.Subject))
				for i := range pCount {
					fmt.Fprintf(&b, " %s |", formatMDPeriodCell(r.Periods[i], scale))
				}
				yrStr := "—"
				annStr := "—"
				if r.HasAnnual {
					yrStr = domain.FormatAverage(r.YearWeighted, scale)
					annStr = domain.FormatGradeValue(r.AnnualGrade100, scale)
				}
				fmt.Fprintf(&b, " %s | %s |\n", yrStr, annStr)
			}
		}
	}

	var flagged []domain.SubjectStat
	for _, s := range stats {
		if (s.HasDrift && (s.Drift30d <= -spec.DriftThreshold || s.Drift30d >= spec.DriftThreshold)) || len(s.Anomalies) > 0 {
			flagged = append(flagged, s)
		}
	}
	if len(flagged) > 0 {
		b.WriteString(tr.Report.DriftSec)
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
			fmt.Fprintf(&b, "- **%s:** %s\n", escapeMDCell(s.Subject), strings.Join(details, " • "))
		}
	}

	b.WriteString(tr.Report.FormulaSec)
	b.WriteString(tr.Report.FormulaIntro)
	b.WriteString(tr.Report.FormulaAvg)
	fmt.Fprintf(&b, tr.Report.FormulaRound, yc.Thresholds[0], yc.Thresholds[1], yc.Thresholds[2], tr.GradingScaleLabel(scale))
	b.WriteString(tr.Report.FormulaNeeded)

	allGrades := d.FilterGrades(period, "", domain.SortByDateDesc)
	numericGrades := make([]domain.Grade, 0, len(allGrades))
	for _, g := range allGrades {
		if g.Draft && !includeDrafts {
			continue
		}
		numericGrades = append(numericGrades, g)
	}
	if len(numericGrades) > 0 {
		b.WriteString(tr.Report.GradesSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n",
			tr.Cols.Date, tr.Cols.Period, tr.Cols.Subject, tr.Cols.Grade, tr.Cols.Weight, tr.Grades.ColCategory, tr.Cols.Draft, tr.Cols.Comment)
		b.WriteString("|---|---:|---|---:|---:|---|---|---|\n")
		for _, g := range numericGrades {
			draftMark := tr.Nav.NoWord
			if g.Draft {
				draftMark = tr.Nav.YesWord
			}
			catStr := "—"
			if g.Category != "" {
				catStr = tr.FormatGradeCategoryShort(g.Category)
			}
			fmt.Fprintf(&b, "| %s | %d | %s | %s | ×%s | %s | %s | %s |\n",
				g.Date.Format("2006-01-02"), g.Period, escapeMDCell(g.Subject),
				domain.FormatGradeValue(g.Value100, scale),
				domain.FormatWeight(g.Weight),
				escapeMDCell(catStr), draftMark, escapeMDCell(g.Comment))
		}
	}

	remarks := d.FilterRemarks(period, "")
	if len(remarks) > 0 {
		b.WriteString(tr.Report.RemarksSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
			tr.Cols.Date, tr.Cols.Period, tr.Cols.Subject, tr.Cols.Status, tr.Cols.Comment)
		b.WriteString("|---|---:|---|---|---|\n")
		for _, r := range remarks {
			st := "!"
			if r.Resolved {
				st = tr.Grades.RemarkResolvedTag
			}
			fmt.Fprintf(&b, "| %s | %d | %s | %s | %s |\n",
				r.Date.Format("2006-01-02"), r.Period, escapeMDCell(r.Subject), st, escapeMDCell(r.Text))
		}
	}

	attList := d.FilterAttendance(period, "")
	if len(attList) > 0 {
		b.WriteString(tr.Report.AttSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n",
			tr.Cols.Date, tr.Cols.Period, tr.Cols.Subject, tr.Cols.Status, tr.Attendance.ColLessons, tr.Attendance.ColReason)
		b.WriteString("|---|---:|---|---|---:|---|\n")
		for _, a := range attList {
			fmt.Fprintf(&b, "| %s | %d | %s | %s | %d | %s |\n",
				a.Date.Format("2006-01-02"), a.Period, escapeMDCell(a.Subject),
				escapeMDCell(tr.FormatAttendanceKind(a.Kind)), a.Lessons, escapeMDCell(a.Reason))
		}
	}

	activeHW := d.FilterHomeworks("", true)
	if len(activeHW) > 0 {
		b.WriteString(tr.Report.HWSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", tr.Cols.Due, tr.Cols.Subject, tr.Cols.Task, tr.Report.SubtasksCol)
		b.WriteString("|---|---|---|---|\n")
		for _, h := range activeHW {
			taskLabel := escapeMDCell(h.Task)
			if h.Priority {
				taskLabel = "[!] " + taskLabel
			}
			if rec := tr.RecurrenceShort(h.Recurrence); rec != "" {
				taskLabel += " " + rec
			}
			subCell := "—"
			if doneSub, totalSub := h.SubtaskProgress(); totalSub > 0 {
				items := make([]string, 0, totalSub)
				for _, st := range h.Subtasks {
					box := "[ ]"
					if st.Done {
						box = "[x]"
					}
					items = append(items, fmt.Sprintf("%s %s", box, escapeMDCell(st.Title)))
				}
				subCell = fmt.Sprintf("[%d/%d] %s", doneSub, totalSub, strings.Join(items, "; "))
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", h.DueDate, escapeMDCell(h.Subject), taskLabel, subCell)
		}
	}

	exams := d.FilterExams("", true, now)
	if len(exams) > 0 {
		b.WriteString(tr.Report.ExamsSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
			tr.Cols.Date, tr.Cols.Type, tr.Cols.Subject, tr.Cols.TitleNotes, tr.Cols.Ready)
		b.WriteString("|---|---|---|---|---|\n")
		for _, ex := range exams {
			prep := tr.Nav.NoWord
			if ex.Prepared {
				prep = tr.Nav.YesWord
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
				ex.Date, escapeMDCell(ex.Kind), escapeMDCell(ex.Subject), escapeMDCell(ex.Title), prep)
		}
	}

	var metaSubjects []domain.Subject
	for _, s := range d.SubjectsForActiveYear() {
		if s.HasMetadata() {
			metaSubjects = append(metaSubjects, s)
		}
	}
	if len(metaSubjects) > 0 {
		b.WriteString(tr.Report.NotesSec)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", tr.Cols.Subject, tr.Cols.Teacher, tr.Cols.Target, tr.Cols.Credits, tr.Cols.Notes)
		b.WriteString("|---|---|---:|---:|---|\n")
		activeSpec := activeYC.ScaleSpec()
		for _, s := range metaSubjects {
			goal := "—"
			if s.TargetGrade100 >= activeSpec.MinGoal100 {
				goal = domain.FormatGradeValue(s.TargetGrade100, activeScale)
			}
			cred := "—"
			if s.Credits > 0 {
				cred = domain.FormatCredits(s.Credits)
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", escapeMDCell(s.Name), escapeMDCell(s.Teacher), goal, cred, escapeMDCell(s.Notes))
		}
	}

	study := d.StudyAnalytics(now)
	if study.TotalCount > 0 {
		b.WriteString(tr.Report.StudySec)
		fmt.Fprintf(&b, "- **%s** | **%s** | **%s**\n\n",
			fmt.Sprintf(tr.Focus.TodayLabel, tr.FormatDuration(study.TodayMinutes)),
			fmt.Sprintf(tr.Focus.WeekLabel, tr.FormatDuration(study.WeekMinutes)),
			fmt.Sprintf(tr.Focus.StreakLabel, study.StreakDays),
		)
		fmt.Fprintf(&b, "| %s | %s |\n", tr.Cols.Subject, tr.Cols.Minutes)
		b.WriteString("|---|---:|\n")
		for _, st := range study.BySubject {
			fmt.Fprintf(&b, "| %s | %s |\n", escapeMDCell(tr.FormatStudySubject(st.Subject)), tr.FormatDuration(st.Minutes))
		}

		if len(study.ByTarget) > 0 {
			b.WriteString(tr.Report.LinkedSec)
			fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", tr.Cols.Type, tr.Cols.Subject, tr.Cols.TitleNotes, tr.Cols.Minutes)
			b.WriteString("|---|---|---|---:|\n")
			for _, lt := range study.ByTarget {
				tag := tr.Dash.QueueTagHW
				if lt.TargetKind == domain.TargetKindExam {
					tag = tr.Dash.QueueTagExam
				}
				fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", tag, escapeMDCell(tr.FormatStudySubject(lt.Subject)), escapeMDCell(lt.TargetTitle), tr.FormatDuration(lt.Minutes))
			}
		}
	}

	return []byte(b.String())
}

func formatMDPeriodCell(c domain.PeriodCell, fallbackScale string) string {
	if !c.HasData && !c.Frozen {
		return "—"
	}
	scale := c.GradingScale
	if scale == "" {
		scale = fallbackScale
	}
	mark := domain.FormatGradeValue(c.PeriodGrade100, scale)
	avg := domain.FormatAverage(c.Average, scale)
	if c.Frozen {
		return fmt.Sprintf("%s* (%s)", mark, avg)
	}
	return fmt.Sprintf("%s (%s)", mark, avg)
}

func formatMDTarget(req domain.TargetRequirement, scale string, tr i18n.Catalog) string {
	if req.Reached {
		return tr.Report.Reached
	}
	if req.NeedTop > 0 {
		return fmt.Sprintf("+%d×«%s»", req.NeedTop, domain.FormatGradeValue(req.TopMark100, scale))
	}
	return "—"
}

// buildCSVBytes uses EffectiveYearConfig(period) so frozen periods exported in CSV preserve their original scale (Bug #7C fix).
func buildCSVBytes(d *domain.Diary, period int, includeDrafts bool, tr i18n.Catalog) ([]byte, error) {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	w := csv.NewWriter(&buf)
	if err := w.Write([]string{tr.Cols.Date, tr.Cols.Period, tr.Cols.Subject, tr.Cols.Grade, tr.Cols.Weight, tr.Cols.Comment, tr.Cols.Draft, tr.Grades.ColCategory}); err != nil {
		return nil, err
	}
	scale := d.EffectiveYearConfig(period).GradingScale
	for _, entry := range d.FilterGradesAndRemarks(period, "", domain.SortByDateDesc) {
		var row []string
		if entry.IsRemark {
			r := entry.Remark
			status := tr.Nav.NoWord
			if r.Resolved {
				status = tr.Grades.RemarkResolvedTag
			}
			row = []string{
				r.Date.Format("2006-01-02"),
				strconv.Itoa(r.Period),
				r.Subject,
				"!",
				"",
				r.Text,
				status,
				"",
			}
		} else {
			g := entry.Grade
			if g.Draft && !includeDrafts {
				continue
			}
			draftStr := tr.Nav.NoWord
			if g.Draft {
				draftStr = tr.Nav.YesWord
			}
			row = []string{
				g.Date.Format("2006-01-02"),
				strconv.Itoa(g.Period),
				g.Subject,
				domain.FormatGradeValue(g.Value100, scale),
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
	const maxOctets = 75
	if len(line) <= maxOctets {
		b.WriteString(line)
		b.WriteString("\r\n")
		return
	}
	limit := maxOctets
	curLen := 0
	for _, r := range line {
		rLen := utf8.RuneLen(r)
		if curLen > 0 && curLen+rLen > limit {
			b.WriteString("\r\n ")
			curLen = 0
			limit = maxOctets - 1
		}
		b.WriteRune(r)
		curLen += rLen
	}
	b.WriteString("\r\n")
}

func hwRecurrenceRRULE(rec string) string {
	switch domain.NormalizeRecurrence(rec) {
	case domain.RecurrenceWeekly:
		return "RRULE:FREQ=WEEKLY"
	case domain.RecurrenceBiweekly:
		return "RRULE:FREQ=WEEKLY;INTERVAL=2"
	case domain.RecurrenceWeekdays:
		return "RRULE:FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"
	default:
		return ""
	}
}

func buildICSBytes(d *domain.Diary, now time.Time, tr i18n.Catalog) []byte {
	dtStamp := now.UTC().Format("20060102T150405Z")

	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	localNow := now.In(loc)
	wd := int(localNow.Weekday())
	if wd == 0 {
		wd = 7
	}
	weekMonday := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -(wd - 1))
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
		for _, l := range d.LessonsForDay(day, domain.WeekAll) {
			parsedStart, err := time.Parse("15:04", l.StartTime)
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
				summary = fmt.Sprintf("%s (%s)", l.Subject, tr.Schedule.WeekParityShort[l.WeekParity])
			}

			start := time.Date(lessonDate.Year(), lessonDate.Month(), lessonDate.Day(), parsedStart.Hour(), parsedStart.Minute(), 0, 0, loc)
			end := start.Add(time.Duration(d.Settings.LessonDurationMin) * time.Minute)
			if endStr := d.LessonEndTime(l.StartTime); endStr != "" {
				if parsedEnd, err := time.Parse("15:04", endStr); err == nil {
					cand := time.Date(lessonDate.Year(), lessonDate.Month(), lessonDate.Day(), parsedEnd.Hour(), parsedEnd.Minute(), 0, 0, loc)
					if cand.After(start) {
						end = cand
					}
				}
			}

			writeICSLine(&b, "BEGIN:VEVENT")
			writeICSLine(&b, fmt.Sprintf("UID:ediary-lesson-%d@ediary.local", l.ID))
			writeICSLine(&b, fmt.Sprintf("DTSTAMP:%s", dtStamp))
			writeICSLine(&b, fmt.Sprintf("DTSTART:%s", start.Format("20060102T150405")))
			writeICSLine(&b, fmt.Sprintf("DTEND:%s", end.Format("20060102T150405")))
			writeICSLine(&b, rrule)
			writeICSLine(&b, fmt.Sprintf("SUMMARY:%s", escapeICS(summary)))
			if l.Room != "" {
				writeICSLine(&b, fmt.Sprintf("LOCATION:%s %s", escapeICS(tr.Dash.RoomShort), escapeICS(l.Room)))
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
			writeICSLine(&b, fmt.Sprintf("LOCATION:%s %s", escapeICS(tr.Dash.RoomShort), escapeICS(ex.Room)))
		}
		if ex.Notes != "" {
			writeICSLine(&b, fmt.Sprintf("DESCRIPTION:%s", escapeICS(ex.Notes)))
		}
		writeICSLine(&b, "BEGIN:VALARM")
		writeICSLine(&b, "ACTION:DISPLAY")
		writeICSLine(&b, fmt.Sprintf("DESCRIPTION:%s: %s", escapeICS(tr.Report.ICSReminderDesc), escapeICS(summary)))
		writeICSLine(&b, "TRIGGER:-P1D")
		writeICSLine(&b, "END:VALARM")
		writeICSLine(&b, "BEGIN:VALARM")
		writeICSLine(&b, "ACTION:DISPLAY")
		writeICSLine(&b, fmt.Sprintf("DESCRIPTION:%s: %s", escapeICS(tr.Report.ICSReminderDesc), escapeICS(summary)))
		writeICSLine(&b, "TRIGGER:-PT2H")
		writeICSLine(&b, "END:VALARM")
		writeICSLine(&b, "END:VEVENT")
	}

	for _, h := range d.FilterHomeworks("", true) {
		dueDate, err := time.Parse("2006-01-02", h.DueDate)
		if err != nil {
			continue
		}
		summary := fmt.Sprintf("%s: %s — %s", tr.Report.ICSHWPrefix, h.Subject, h.Task)
		writeICSLine(&b, "BEGIN:VEVENT")
		writeICSLine(&b, fmt.Sprintf("UID:ediary-hw-%d@ediary.local", h.ID))
		writeICSLine(&b, fmt.Sprintf("DTSTAMP:%s", dtStamp))
		writeICSLine(&b, fmt.Sprintf("DTSTART;VALUE=DATE:%s", dueDate.Format("20060102")))
		writeICSLine(&b, fmt.Sprintf("DTEND;VALUE=DATE:%s", dueDate.AddDate(0, 0, 1).Format("20060102")))
		if rr := hwRecurrenceRRULE(h.Recurrence); rr != "" {
			writeICSLine(&b, rr)
		}
		writeICSLine(&b, fmt.Sprintf("SUMMARY:%s", escapeICS(summary)))
		if len(h.Subtasks) > 0 {
			lines := make([]string, 0, len(h.Subtasks))
			for _, st := range h.Subtasks {
				box := "[ ]"
				if st.Done {
					box = "[x]"
				}
				lines = append(lines, fmt.Sprintf("%s %s", box, st.Title))
			}
			writeICSLine(&b, fmt.Sprintf("DESCRIPTION:%s", escapeICS(strings.Join(lines, "\n"))))
		}
		writeICSLine(&b, "BEGIN:VALARM")
		writeICSLine(&b, "ACTION:DISPLAY")
		writeICSLine(&b, fmt.Sprintf("DESCRIPTION:%s: %s", escapeICS(tr.Report.ICSReminderDesc), escapeICS(summary)))
		writeICSLine(&b, "TRIGGER:-P1D")
		writeICSLine(&b, "END:VALARM")
		writeICSLine(&b, "END:VEVENT")
	}

	writeICSLine(&b, "END:VCALENDAR")
	return []byte(b.String())
}

// BuildLiveICSBytes emits a live subscription RFC 5545 calendar feed containing lessons,
// homeworks (with subtask milestones), exams, pinned timeboxes, and optional reading deadlines.
// By design it NEVER includes grades or remarks.
func BuildLiveICSBytes(d *domain.Diary, includeReading bool, now time.Time, tr i18n.Catalog) []byte {
	base := string(buildICSBytes(d, now, tr))
	endIdx := strings.LastIndex(base, "END:VCALENDAR")
	if endIdx < 0 {
		return []byte(base)
	}
	var extra strings.Builder
	dtStamp := now.UTC().Format("20060102T150405Z")
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}

	// Pinned timeboxes (exact start/end time slots).
	for _, tb := range d.PinnedTimeboxesForDate("") {
		dayDate, err := time.ParseInLocation("2006-01-02", tb.Date, loc)
		if err != nil {
			continue
		}
		start := dayDate.Add(time.Duration(tb.StartMin) * time.Minute)
		end := start.Add(time.Duration(tb.DurationMin) * time.Minute)
		summary := tb.Title
		if tb.Subject != "" {
			summary = fmt.Sprintf("[%s] %s", tb.Subject, tb.Title)
		}
		writeICSLine(&extra, "BEGIN:VEVENT")
		writeICSLine(&extra, fmt.Sprintf("UID:ediary-timebox-%d@ediary.local", tb.ID))
		writeICSLine(&extra, fmt.Sprintf("DTSTAMP:%s", dtStamp))
		writeICSLine(&extra, fmt.Sprintf("DTSTART:%s", start.Format("20060102T150405")))
		writeICSLine(&extra, fmt.Sprintf("DTEND:%s", end.Format("20060102T150405")))
		writeICSLine(&extra, fmt.Sprintf("SUMMARY:%s", escapeICS(summary)))
		writeICSLine(&extra, "END:VEVENT")
	}

	// Milestone subtasks with explicit due dates.
	for _, h := range d.FilterHomeworks("", true) {
		for _, st := range h.Subtasks {
			if st.Done || strings.TrimSpace(st.DueDate) == "" {
				continue
			}
			msDate, err := time.Parse("2006-01-02", st.DueDate)
			if err != nil {
				continue
			}
			summary := fmt.Sprintf("[%s] %s — %s", h.Subject, h.Task, st.Title)
			writeICSLine(&extra, "BEGIN:VEVENT")
			writeICSLine(&extra, fmt.Sprintf("UID:ediary-milestone-%d-%d@ediary.local", h.ID, st.ID))
			writeICSLine(&extra, fmt.Sprintf("DTSTAMP:%s", dtStamp))
			writeICSLine(&extra, fmt.Sprintf("DTSTART;VALUE=DATE:%s", msDate.Format("20060102")))
			writeICSLine(&extra, fmt.Sprintf("DTEND;VALUE=DATE:%s", msDate.AddDate(0, 0, 1).Format("20060102")))
			writeICSLine(&extra, fmt.Sprintf("SUMMARY:%s", escapeICS(summary)))
			writeICSLine(&extra, "END:VEVENT")
		}
	}

	// Personal extracurricular activities ("My Activities") for the next 28 days.
	year := d.ActiveYear()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	for _, act := range d.ActivitiesForYear(year) {
		if !act.Enabled {
			continue
		}
		var sh, sm int
		if _, err := fmt.Sscanf(act.StartTime, "%d:%d", &sh, &sm); err != nil {
			continue
		}
		dur := act.DurationMin()
		// Find next matching weekday on or after today.
		targetWD := (act.Day + 1) % 7 // 0=Mon->time.Monday(1), 6=Sun->time.Sunday(0)
		offset := (targetWD - int(today.Weekday()) + 7) % 7
		first := today.AddDate(0, 0, offset).Add(time.Duration(sh*60+sm) * time.Minute)
		end := first.Add(time.Duration(dur) * time.Minute)
		writeICSLine(&extra, "BEGIN:VEVENT")
		writeICSLine(&extra, fmt.Sprintf("UID:ediary-activity-%d@ediary.local", act.ID))
		writeICSLine(&extra, fmt.Sprintf("DTSTAMP:%s", dtStamp))
		writeICSLine(&extra, fmt.Sprintf("DTSTART:%s", first.Format("20060102T150405")))
		writeICSLine(&extra, fmt.Sprintf("DTEND:%s", end.Format("20060102T150405")))
		writeICSLine(&extra, "RRULE:FREQ=WEEKLY;COUNT=12")
		writeICSLine(&extra, fmt.Sprintf("SUMMARY:%s", escapeICS(act.Title)))
		if act.Location != "" {
			writeICSLine(&extra, fmt.Sprintf("LOCATION:%s", escapeICS(act.Location)))
		}
		if act.Notes != "" {
			writeICSLine(&extra, fmt.Sprintf("DESCRIPTION:%s", escapeICS(act.Notes)))
		}
		writeICSLine(&extra, "BEGIN:VALARM")
		writeICSLine(&extra, "ACTION:DISPLAY")
		writeICSLine(&extra, fmt.Sprintf("DESCRIPTION:%s: %s", escapeICS(tr.Report.ICSReminderDesc), escapeICS(act.Title)))
		writeICSLine(&extra, "TRIGGER:-PT1H")
		writeICSLine(&extra, "END:VALARM")
		writeICSLine(&extra, "END:VEVENT")
	}

	// University session exams from Subject.SessionDate with VALARM reminders.
	for _, sub := range d.SubjectsForYear(year) {
		if strings.TrimSpace(sub.SessionDate) == "" {
			continue
		}
		sessDate, err := time.Parse("2006-01-02", strings.TrimSpace(sub.SessionDate))
		if err != nil {
			continue
		}
		summary := fmt.Sprintf("[Session] %s", sub.Name)
		writeICSLine(&extra, "BEGIN:VEVENT")
		writeICSLine(&extra, fmt.Sprintf("UID:ediary-session-%d@ediary.local", sub.ID))
		writeICSLine(&extra, fmt.Sprintf("DTSTAMP:%s", dtStamp))
		writeICSLine(&extra, fmt.Sprintf("DTSTART;VALUE=DATE:%s", sessDate.Format("20060102")))
		writeICSLine(&extra, fmt.Sprintf("DTEND;VALUE=DATE:%s", sessDate.AddDate(0, 0, 1).Format("20060102")))
		writeICSLine(&extra, fmt.Sprintf("SUMMARY:%s", escapeICS(summary)))
		if sub.SessionRoom != "" {
			writeICSLine(&extra, fmt.Sprintf("LOCATION:%s %s", escapeICS(tr.Dash.RoomShort), escapeICS(sub.SessionRoom)))
		}
		writeICSLine(&extra, "BEGIN:VALARM")
		writeICSLine(&extra, "ACTION:DISPLAY")
		writeICSLine(&extra, fmt.Sprintf("DESCRIPTION:%s: %s", escapeICS(tr.Report.ICSReminderDesc), escapeICS(summary)))
		writeICSLine(&extra, "TRIGGER:-P1D")
		writeICSLine(&extra, "END:VALARM")
		writeICSLine(&extra, "END:VEVENT")
	}

	// Optional Reading Pacer deadlines.
	if includeReading {
		for _, ri := range d.FilterReadingItems(domain.ReadingStatusActive, "") {
			pace := d.ComputeReadingPace(ri, now)
			if pace.EffectiveDue == "" {
				continue
			}
			rDate, err := time.Parse("2006-01-02", pace.EffectiveDue)
			if err != nil {
				continue
			}
			summary := fmt.Sprintf("[Reading] %s (%d/%d %s)", ri.Title, ri.CompletedUnits, ri.TotalUnits, ri.UnitLabel)
			writeICSLine(&extra, "BEGIN:VEVENT")
			writeICSLine(&extra, fmt.Sprintf("UID:ediary-reading-%d@ediary.local", ri.ID))
			writeICSLine(&extra, fmt.Sprintf("DTSTAMP:%s", dtStamp))
			writeICSLine(&extra, fmt.Sprintf("DTSTART;VALUE=DATE:%s", rDate.Format("20060102")))
			writeICSLine(&extra, fmt.Sprintf("DTEND;VALUE=DATE:%s", rDate.AddDate(0, 0, 1).Format("20060102")))
			writeICSLine(&extra, fmt.Sprintf("SUMMARY:%s", escapeICS(summary)))
			writeICSLine(&extra, "END:VEVENT")
		}
	}

	return []byte(base[:endIdx] + extra.String() + base[endIdx:])
}

// BuildConsoleSummaryJSON builds the structured summary payload shared by CLI `-summary -format json` and Web UI.
func BuildConsoleSummaryJSON(d *domain.Diary, period int, now time.Time, includeDrafts bool, attWarnThreshold int, tr i18n.Catalog) ConsoleSummaryJSON {
	if now.IsZero() {
		now = time.Now()
	}
	yc := d.EffectiveYearConfig(period)
	dash := d.DashboardWithWarnThreshold(period, now, includeDrafts, attWarnThreshold)
	stats := d.SubjectStats(period, "", includeDrafts, now)

	out := ConsoleSummaryJSON{
		GeneratedAt:        now,
		Owner:              d.Owner,
		AcademicYear:       d.ActiveYear(),
		IsArchiveYear:      dash.IsArchiveYear,
		Period:             tr.PeriodLabel(period, yc.PeriodMode),
		PeriodFrozen:       dash.PeriodFrozen,
		GradingScale:       yc.GradingScale,
		PeriodMode:         yc.PeriodMode,
		OverallAvg:         dash.OverallAvg,
		OverallTier:        dash.OverallTier,
		TotalGrades:        dash.TotalGrades,
		ActiveRemarks:      dash.ActiveRemarks,
		ActiveHW:           dash.ActiveHW,
		OverdueHW:          dash.OverdueHW,
		DueReviews:         dash.DueReviews,
		LiveLesson:         dash.LiveLesson,
		ActiveTimer:        d.ActiveTimer,
		FocusTodayMin:      dash.Study.TodayMinutes,
		FocusWeekMin:       dash.Study.WeekMinutes,
		FocusDailyGoalMin:  d.Settings.FocusDailyGoalMin,
		FocusWeeklyGoalMin: d.Settings.FocusWeeklyGoalMin,
		StreakDays:         dash.Study.StreakDays,
		Workload:           dash.Workload,
		Attendance:         dash.Attendance,
		Conflicts:          dash.Conflicts,
		Overloads:          dash.Overloads,
		SmartQueue:         dash.SmartQueue,
		TodayLessons:       dash.TodayLessons,
		SubjectStats:       stats,
	}
	if dash.CreditGPA.Valid {
		cg := dash.CreditGPA
		out.CreditGPA = &cg
	}
	return out
}

// FormatConsoleSummaryJSON renders a machine-readable JSON summary for `-summary -format json`.
func FormatConsoleSummaryJSON(d *domain.Diary, period int, now time.Time, includeDrafts bool, attWarnThreshold int, tr i18n.Catalog) ([]byte, error) {
	out := BuildConsoleSummaryJSON(d, period, now, includeDrafts, attWarnThreshold, tr)
	raw, err := json.Marshal(out, jsontext.WithIndent("  "))
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// FormatConsoleSummary builds a localized plain-text summary for the -summary CLI flag.
func FormatConsoleSummary(d *domain.Diary, period int, now time.Time, includeDrafts bool, attWarnThreshold int, tr i18n.Catalog) string {
	if now.IsZero() {
		now = time.Now()
	}
	yc := d.EffectiveYearConfig(period)
	scale := yc.GradingScale
	var b strings.Builder
	dash := d.DashboardWithWarnThreshold(period, now, includeDrafts, attWarnThreshold)

	fmt.Fprintf(&b, tr.Report.SummaryHeaderFmt, d.Owner, d.ActiveYear(), tr.PeriodLabel(period, yc.PeriodMode))
	fmt.Fprintf(&b, tr.Report.SummaryMetrics,
		domain.FormatAverage(dash.OverallAvg, scale),
		dash.TotalGrades, dash.ActiveRemarks, dash.ActiveHW, dash.OverdueHW,
	)
	if dash.CreditGPA.Valid {
		fmt.Fprintf(&b, tr.Report.SummaryCreditGPA,
			domain.FormatAverage(dash.CreditGPA.Avg, scale),
			domain.FormatCredits(dash.CreditGPA.TotalCredits),
			dash.CreditGPA.CoveredSubjects, dash.CreditGPA.TotalSubjects,
		)
	}

	if dash.LiveLesson.OnHoliday {
		fmt.Fprintf(&b, tr.Bells.HolidayDashFmt+"\n", dash.LiveLesson.HolidayName)
	} else {
		switch dash.LiveLesson.State {
		case domain.LiveLessonInClass:
			line := tr.FormatInClassDash(dash.LiveLesson.CurrentLessonNumber, dash.LiveLesson.CurrentLesson.Subject, dash.LiveLesson.CurrentEndTime, dash.LiveLesson.MinutesLeft)
			if dash.LiveLesson.NextLesson != nil {
				line += fmt.Sprintf(tr.Bells.InClassNextSuffix, tr.FormatLessonShort(dash.LiveLesson.NextLessonNumber, dash.LiveLesson.NextLesson.Subject), dash.LiveLesson.NextLesson.StartTime)
			}
			b.WriteString(line + "\n")
		case domain.LiveLessonBreak:
			fmt.Fprintf(&b, tr.Bells.BreakDashFmt+"\n", dash.LiveLesson.MinutesLeft, tr.FormatLessonShort(dash.LiveLesson.NextLessonNumber, dash.LiveLesson.NextLesson.Subject), dash.LiveLesson.NextLesson.StartTime)
		case domain.LiveLessonUpcoming:
			fmt.Fprintf(&b, tr.Bells.UpcomingDashFmt+"\n", dash.LiveLesson.MinutesLeft, tr.FormatLessonShort(dash.LiveLesson.NextLessonNumber, dash.LiveLesson.NextLesson.Subject), dash.LiveLesson.NextLesson.StartTime)
		}
	}

	if dash.Attendance.TotalRecords > 0 {
		fmt.Fprintf(&b, tr.Report.SummaryAttLine,
			dash.Attendance.TotalLessons, dash.Attendance.AbsentLessons,
			dash.Attendance.SickLessons, dash.Attendance.ExcusedLessons, dash.Attendance.LateCount)
	}

	var goalParts []string
	if g := d.Settings.FocusDailyGoalMin; g > 0 {
		pct := min(999, (dash.Study.TodayMinutes*100)/g)
		goalParts = append(goalParts, fmt.Sprintf(tr.Dash.FocusGoalDailyFmt, tr.FormatDuration(dash.Study.TodayMinutes), tr.FormatDuration(g), pct))
	}
	if g := d.Settings.FocusWeeklyGoalMin; g > 0 {
		pct := min(999, (dash.Study.WeekMinutes*100)/g)
		goalParts = append(goalParts, fmt.Sprintf(tr.Dash.FocusGoalWeeklyFmt, tr.FormatDuration(dash.Study.WeekMinutes), tr.FormatDuration(g), pct))
	}
	if len(goalParts) > 0 {
		fmt.Fprintf(&b, "%s | %s\n\n", strings.Join(goalParts, " | "), fmt.Sprintf(tr.Focus.StreakLabel, dash.Study.StreakDays))
	} else {
		fmt.Fprintf(&b, tr.Report.SummaryStudyLine,
			tr.FormatDuration(dash.Study.TodayMinutes),
			tr.FormatDuration(dash.Study.WeekMinutes),
			dash.Study.StreakDays,
		)
	}

	if len(dash.Conflicts) > 0 {
		b.WriteString(tr.Calendar.SummaryConflicts)
		for _, c := range dash.Conflicts {
			fmt.Fprintf(&b, "  ! "+tr.Calendar.ConflictLineFmt+"\n", tr.Nav.ShortWeekdays[c.Day], c.StartTime, c.LessonA.Subject, c.LessonB.Subject)
		}
		b.WriteByte('\n')
	}

	if len(dash.Overloads) > 0 {
		b.WriteString(tr.Calendar.SummaryOverloads)
		for _, ov := range dash.Overloads {
			fmt.Fprintf(&b, "  ! "+tr.Calendar.OverloadLineFmt+"\n", ov.Date, ov.Exams, ov.Homeworks)
		}
		b.WriteByte('\n')
	}

	if len(dash.SmartQueue) > 0 {
		b.WriteString(tr.Report.SummaryQueue)
		limit := min(5, len(dash.SmartQueue))
		for i := range limit {
			item := dash.SmartQueue[i]
			tag := tr.Dash.QueueTagHW
			if item.Kind == domain.TargetKindExam {
				tag = tr.Dash.QueueTagExam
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
				i+1, fmt.Sprintf(tr.Dash.QueueScoreFmt, item.Score), tag,
				item.Subject, item.Title, item.DueDate, focusNote, reasonNote,
			)
		}
		b.WriteByte('\n')
	}

	if dash.DayIndex >= 0 && len(dash.TodayLessons) > 0 {
		fmt.Fprintf(&b, tr.Report.SummaryLessons, tr.Nav.Weekdays[dash.DayIndex], tr.Schedule.WeekParityLabels[dash.WeekParity])
		for i, l := range dash.TodayLessons {
			room := l.Room
			if room == "" {
				room = "—"
			}
			paritySuffix := ""
			if l.WeekParity != domain.WeekAll {
				paritySuffix = fmt.Sprintf(" [%s]", tr.Schedule.WeekParityShort[l.WeekParity])
			}
			if l.Overridden {
				paritySuffix += " " + tr.Schedule.OverrideTag
			}
			timeRange := l.StartTime
			if endStr := d.LessonEndTime(l.StartTime); endStr != "" {
				timeRange = fmt.Sprintf("%s–%s", l.StartTime, endStr)
			}
			fmt.Fprintf(&b, "  %d. %s  %s%s (%s %s)\n", i+1, timeRange, l.Subject, paritySuffix, tr.Dash.RoomShort, room)
		}
		b.WriteByte('\n')
	}

	if len(dash.DriftAlerts) > 0 {
		fmt.Fprintf(&b, "%s:\n", tr.Dash.DriftSec)
		for _, st := range dash.DriftAlerts {
			var parts []string
			if st.HasDrift {
				parts = append(parts, fmt.Sprintf(tr.Stats.WeightProfileFmt,
					st.Drift30d,
					domain.FormatAverage(st.Recent30dAvg, scale),
					domain.FormatAverage(st.PriorAvg, scale),
				))
			}
			if len(st.Anomalies) > 0 {
				w := st.Anomalies[0]
				parts = append(parts, fmt.Sprintf(tr.Stats.AnomalyTagFmt,
					len(st.Anomalies),
					domain.FormatGradeValue(w.Value100, scale),
					domain.FormatWeight(w.Weight),
					w.Date, w.Impact,
				))
			}
			fmt.Fprintf(&b, "  ! %-16s  %s\n", st.Subject, strings.Join(parts, " • "))
		}
		b.WriteByte('\n')
	}

	stats := d.SubjectStats(period, "", includeDrafts, now)
	if len(stats) > 0 {
		b.WriteString(tr.Report.SummaryStats)
		for _, s := range stats {
			fmt.Fprintf(&b, "  %-18s  %s («%s»)  %s: %s\n",
				s.Subject,
				domain.FormatAverage(s.Average, scale),
				domain.FormatGradeValue(s.PeriodGrade100, scale),
				fmt.Sprintf(tr.Cols.ToFmt, yc.Thresholds[2]),
				formatMDTarget(s.Targets[2], scale, tr))
		}
	}

	return b.String()
}
