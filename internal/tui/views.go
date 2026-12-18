package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"ediary/internal/domain"
)

func truncate(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	if maxRunes <= 1 {
		return string(r[:maxRunes])
	}
	return string(r[:maxRunes-1]) + "…"
}

func visibleWindow(total, cursor, maxRows int) (int, int) {
	if maxRows < 5 {
		maxRows = 5
	}
	if total <= maxRows {
		return 0, total
	}
	start := cursor - maxRows/2
	if start < 0 {
		start = 0
	}
	end := start + maxRows
	if end > total {
		end = total
		start = end - maxRows
	}
	return start, end
}

func (m Model) renderDashboard() string {
	now := time.Now()
	dash := m.diary.Dashboard(m.quarterFilter, now)
	w := m.boxWidth(92)

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(fmt.Sprintf(m.tr.DashTitle, m.diary.Owner, now.Format("2006-01-02"))))
	b.WriteString("\n\n")

	// Section 1: Key metrics using exact integer weighted totals for grade coloring.
	b.WriteString(fmt.Sprintf(m.tr.DashAvg, m.tr.QuarterLabel(m.quarterFilter)))
	overallQ := domain.QuarterGrade(dash.OverallSum, dash.OverallWeight, m.diary.Settings)
	b.WriteString(m.theme.GradeStyle(overallQ).Render(fmt.Sprintf("%.2f", dash.OverallAvg)))
	b.WriteString("  •  ")
	b.WriteString(fmt.Sprintf(m.tr.DashGrades, dash.TotalGrades))
	b.WriteString("  •  ")
	b.WriteString(fmt.Sprintf(m.tr.DashActiveHW, dash.ActiveHW))
	if dash.OverdueHW > 0 {
		b.WriteString("  •  ")
		b.WriteString(m.theme.Urgent.Render(fmt.Sprintf(m.tr.DashOverdue, dash.OverdueHW)))
	}
	b.WriteString("\n\n")

	// Section 2: Grade distribution summary.
	b.WriteString(m.theme.SectionTitle.Render(m.tr.DashDistribution))
	b.WriteByte('\n')
	if dash.TotalGrades == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.DashNoGradesYet))
		b.WriteByte('\n')
	} else {
		b.WriteString("  ")
		for val := 5; val >= 1; val-- {
			cnt := dash.Distribution[val]
			pct := (cnt * 100) / dash.TotalGrades
			b.WriteString(m.theme.GradeStyle(val).Render(fmt.Sprintf("«%d»: %d", val, cnt)))
			b.WriteString(m.theme.Muted.Render(fmt.Sprintf(" (%d%%)", pct)))
			if val > 1 {
				b.WriteString("   ")
			}
		}
		b.WriteByte('\n')
	}
	b.WriteByte('\n')

	// Section 3: Today's schedule.
	if dash.DayIndex >= 0 {
		b.WriteString(m.theme.SectionTitle.Render(fmt.Sprintf(m.tr.DashSchedule, m.tr.Weekdays[dash.DayIndex])))
	} else {
		b.WriteString(m.theme.SectionTitle.Render(m.tr.DashScheduleSun))
	}
	b.WriteByte('\n')

	if len(dash.TodayLessons) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.DashNoLessons))
		b.WriteByte('\n')
	} else {
		curTime := now.Format("15:04")
		nextHighlighted := false
		for i, l := range dash.TodayLessons {
			marker := "  "
			st := m.theme.RowNormal
			if !nextHighlighted && l.StartTime >= curTime {
				marker = "▸ "
				st = m.theme.Soon
				nextHighlighted = true
			}
			room := l.Room
			if room == "" {
				room = "—"
			}
			b.WriteString(st.Render(fmt.Sprintf("%s%d. %s  %-22s  %s %s", marker, i+1, l.StartTime, truncate(l.Subject, 20), m.tr.RoomShort, room)))
			b.WriteByte('\n')
		}
	}
	b.WriteByte('\n')

	// Section 4: Upcoming & urgent homework.
	b.WriteString(m.theme.SectionTitle.Render(m.tr.DashUrgentHW))
	b.WriteByte('\n')
	if len(dash.UrgentHWs) == 0 {
		b.WriteString(m.theme.StatusOK.Render(m.tr.DashNoUrgentHW))
		b.WriteByte('\n')
	} else {
		limit := min(4, len(dash.UrgentHWs))
		for i := 0; i < limit; i++ {
			h := dash.UrgentHWs[i]
			dueText, dueStyle := m.theme.DeadlineStyle(h.DueDate, h.Done, now, m.tr)
			b.WriteString("  ")
			if h.Priority {
				b.WriteString(m.theme.Urgent.Render("! "))
			} else {
				b.WriteString("• ")
			}
			b.WriteString(dueStyle.Render(fmt.Sprintf("%-13s", dueText)))
			b.WriteByte(' ')
			b.WriteString(m.theme.RowNormal.Render(fmt.Sprintf("%s — %s", truncate(h.Subject, 16), truncate(h.Task, 40))))
			b.WriteByte('\n')
		}
	}
	b.WriteByte('\n')

	// Section 5: Upcoming tests & exams with countdown.
	b.WriteString(m.theme.SectionTitle.Render(m.tr.DashExams))
	b.WriteByte('\n')
	if len(dash.UpcomingExams) == 0 {
		b.WriteString(m.theme.StatusOK.Render(m.tr.DashNoExams))
		b.WriteByte('\n')
	} else {
		limit := min(4, len(dash.UpcomingExams))
		for i := 0; i < limit; i++ {
			ex := dash.UpcomingExams[i]
			cdText, cdStyle := m.theme.ExamCountdownStyle(ex.Date, ex.Prepared, now, m.tr)
			b.WriteString("  ")
			if ex.Prepared {
				b.WriteString(m.theme.StatusOK.Render("[✓] "))
			} else {
				b.WriteString(m.theme.Muted.Render("[ ] "))
			}
			b.WriteString(cdStyle.Render(fmt.Sprintf("%-14s", cdText)))
			b.WriteByte(' ')
			b.WriteString(m.theme.RowNormal.Render(fmt.Sprintf("%s [%s] — %s",
				truncate(ex.Subject, 15), truncate(ex.Kind, 11), truncate(ex.Title, 30))))
			b.WriteByte('\n')
		}
	}
	b.WriteByte('\n')

	// Section 6: Subjects to watch.
	b.WriteString(m.theme.SectionTitle.Render(m.tr.DashFocus))
	b.WriteByte('\n')
	if len(dash.RiskSubjects) == 0 {
		b.WriteString(m.theme.StatusOK.Render(m.tr.DashAllSafe))
		b.WriteByte('\n')
	} else {
		for _, st := range dash.RiskSubjects {
			b.WriteString("  • ")
			b.WriteString(m.theme.RowNormal.Render(fmt.Sprintf("%-18s", truncate(st.Subject, 17))))
			b.WriteByte(' ')
			b.WriteString(m.theme.GradeStyle(st.QuarterGrade).Render(fmt.Sprintf("%.2f («%d»)", st.Average, st.QuarterGrade)))
			b.WriteString("  ")
			if st.QuarterGrade <= 3 && st.Targets[1].NeedBy5 > 0 {
				b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ToGrade4Fmt, st.Targets[1].NeedBy5)))
			} else if st.QuarterGrade == 4 && st.Targets[2].NeedBy5 > 0 {
				b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ToGrade5Fmt, st.Targets[2].NeedBy5)))
			}
			b.WriteByte('\n')
		}
	}

	return m.theme.Box.Width(w).Render(strings.TrimRight(b.String(), "\n"))
}

func (m Model) renderGrades() string {
	var b strings.Builder
	grades := m.diary.FilterGrades(m.quarterFilter, m.searchQuery, m.sortMode)

	b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.SortPrefix, m.tr.SortLabels[m.sortMode])))
	b.WriteString("\n\n")

	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(11).Render(m.tr.ColDate),
		lipgloss.NewStyle().Width(5).Render(m.tr.ColQuarter),
		lipgloss.NewStyle().Width(20).Render(m.tr.ColSubject),
		lipgloss.NewStyle().Width(10).Render(m.tr.ColGrade),
		lipgloss.NewStyle().Width(38).Render(m.tr.ColComment),
	)
	b.WriteString(m.theme.TableHeader.Render(header))
	b.WriteByte('\n')

	if len(grades) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.NoGrades))
		return b.String()
	}

	start, end := visibleWindow(len(grades), m.gradeCursor, m.gradesMaxRows())
	for i := start; i < end; i++ {
		g := grades[i]
		sel := i == m.gradeCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}

		valLabel := fmt.Sprintf("%d", g.Value)
		if g.Weight > 1 {
			valLabel = fmt.Sprintf("%d (×%d)", g.Value, g.Weight)
		}
		gStyle := m.theme.GradeStyle(g.Value)

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(11, sel, nil).Render(g.Date.Format("2006-01-02")),
			m.theme.Cell(5, sel, nil).Render(fmt.Sprintf("Q%d", g.Quarter)),
			m.theme.Cell(20, sel, nil).Render(truncate(g.Subject, 18)),
			m.theme.Cell(10, sel, &gStyle).Render(valLabel),
			m.theme.Cell(38, sel, nil).Render(truncate(g.Comment, 36)),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	if end < len(grades) || start > 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ShowingRange, start+1, end, len(grades))))
		b.WriteByte('\n')
	}
	return b.String()
}

func (m Model) renderHomework() string {
	var b strings.Builder
	hws := m.diary.FilterHomeworks(m.searchQuery, m.hideDoneHW)
	now := time.Now()

	filterNote := m.tr.HWAllNote
	if m.hideDoneHW {
		filterNote = m.tr.HWHiddenNote
	}
	b.WriteString(m.theme.Muted.Render(filterNote))
	b.WriteString("\n\n")

	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(9).Render(m.tr.ColStatus),
		lipgloss.NewStyle().Width(15).Render(m.tr.ColDue),
		lipgloss.NewStyle().Width(19).Render(m.tr.ColSubject),
		lipgloss.NewStyle().Width(42).Render(m.tr.ColTask),
	)
	b.WriteString(m.theme.TableHeader.Render(header))
	b.WriteByte('\n')

	if len(hws) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.NoHW))
		return b.String()
	}

	start, end := visibleWindow(len(hws), m.hwCursor, m.hwMaxRows())
	for i := start; i < end; i++ {
		h := hws[i]
		sel := i == m.hwCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}

		var statusStyle *lipgloss.Style
		statusMark := "[ ]"
		switch {
		case h.Done:
			statusMark = "[✓]"
			st := m.theme.Muted
			statusStyle = &st
		case h.Priority:
			statusMark = "[ ] !"
			st := m.theme.Urgent
			statusStyle = &st
		}

		dueText, dueStyle := m.theme.DeadlineStyle(h.DueDate, h.Done, now, m.tr)
		var textAccent *lipgloss.Style
		if h.Done && !sel {
			st := m.theme.Muted
			textAccent = &st
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, textAccent).Render(prefix),
			m.theme.Cell(9, sel, statusStyle).Render(statusMark),
			m.theme.Cell(15, sel, &dueStyle).Render(dueText),
			m.theme.Cell(19, sel, textAccent).Render(truncate(h.Subject, 17)),
			m.theme.Cell(42, sel, textAccent).Render(truncate(h.Task, 40)),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}
	return b.String()
}

func (m Model) renderExams() string {
	var b strings.Builder
	now := time.Now()
	exams := m.diary.FilterExams(m.searchQuery, m.hidePastExams, now)

	filterNote := m.tr.ExamsUpNote
	if !m.hidePastExams {
		filterNote = m.tr.ExamsAllNote
	}
	b.WriteString(m.theme.Muted.Render(filterNote))
	b.WriteString("\n\n")

	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(6).Render(m.tr.ColReady),
		lipgloss.NewStyle().Width(15).Render(m.tr.ColLeft),
		lipgloss.NewStyle().Width(11).Render(m.tr.ColDate),
		lipgloss.NewStyle().Width(13).Render(m.tr.ColType),
		lipgloss.NewStyle().Width(17).Render(m.tr.ColSubject),
		lipgloss.NewStyle().Width(30).Render(m.tr.ColTitleNotes),
	)
	b.WriteString(m.theme.TableHeader.Render(header))
	b.WriteByte('\n')

	if len(exams) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.NoExams))
		return b.String()
	}

	start, end := visibleWindow(len(exams), m.examCursor, m.examsMaxRows())
	for i := start; i < end; i++ {
		ex := exams[i]
		sel := i == m.examCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}

		days, ok := domain.DaysUntilDue(ex.Date, now)
		isPast := ok && days < 0

		prepMark := "[ ]"
		var prepStyle *lipgloss.Style
		if ex.Prepared {
			prepMark = "[✓]"
			st := m.theme.StatusOK
			prepStyle = &st
		}

		cdText, cdStyle := m.theme.ExamCountdownStyle(ex.Date, ex.Prepared, now, m.tr)
		var textAccent *lipgloss.Style
		if isPast && !sel {
			st := m.theme.Muted
			textAccent = &st
		}

		desc := ex.Title
		if ex.Notes != "" {
			desc = fmt.Sprintf("%s (%s)", ex.Title, ex.Notes)
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, textAccent).Render(prefix),
			m.theme.Cell(6, sel, prepStyle).Render(prepMark),
			m.theme.Cell(15, sel, &cdStyle).Render(cdText),
			m.theme.Cell(11, sel, textAccent).Render(ex.Date),
			m.theme.Cell(13, sel, textAccent).Render(truncate(ex.Kind, 11)),
			m.theme.Cell(17, sel, textAccent).Render(truncate(ex.Subject, 15)),
			m.theme.Cell(30, sel, textAccent).Render(truncate(desc, 28)),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	if end < len(exams) || start > 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ShowingRange, start+1, end, len(exams))))
		b.WriteByte('\n')
	}
	return b.String()
}

func (m Model) formatCompactTarget(req domain.TargetRequirement) (string, *lipgloss.Style) {
	if req.Reached {
		st := m.theme.StatusOK
		return m.tr.CalcReachedTag, &st
	}
	if req.NeedBy5 > 0 {
		return fmt.Sprintf("+%d×«5»", req.NeedBy5), nil
	}
	st := m.theme.Muted
	return "—", &st
}

func (m Model) renderStats() string {
	var b strings.Builder

	doneHW := 0
	for _, h := range m.diary.Homeworks {
		if h.Done {
			doneHW++
		}
	}
	stats := m.diary.SubjectStats(m.quarterFilter, m.searchQuery)
	totalGrades := len(m.diary.FilterGrades(m.quarterFilter, m.searchQuery, m.sortMode))

	summary := fmt.Sprintf(
		m.tr.StatsSummaryFmt,
		m.tr.QuarterLabel(m.quarterFilter), totalGrades, doneHW, len(m.diary.Homeworks),
		m.diary.OverallAverage(m.quarterFilter),
		m.diary.Settings.Threshold3, m.diary.Settings.Threshold4, m.diary.Settings.Threshold5,
	)
	b.WriteString(lipgloss.NewStyle().Bold(true).Render(truncate(summary, max(40, m.width-6))))
	b.WriteString("\n\n")

	if len(stats) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.NoStats))
		return b.String()
	}

	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(19).Render(m.tr.ColSubject),
		lipgloss.NewStyle().Width(8).Render(m.tr.ColAvg),
		lipgloss.NewStyle().Width(7).Render(m.tr.ColFinal),
		lipgloss.NewStyle().Width(10).Render(fmt.Sprintf(m.tr.ColToFmt, m.diary.Settings.Threshold3)),
		lipgloss.NewStyle().Width(10).Render(fmt.Sprintf(m.tr.ColToFmt, m.diary.Settings.Threshold4)),
		lipgloss.NewStyle().Width(10).Render(fmt.Sprintf(m.tr.ColToFmt, m.diary.Settings.Threshold5)),
		lipgloss.NewStyle().Width(10).Render(m.tr.ColTrend),
		lipgloss.NewStyle().Width(16).Render(m.tr.ColProgress),
	)
	b.WriteString(m.theme.TableHeader.Render(header))
	b.WriteByte('\n')

	start, end := visibleWindow(len(stats), m.statCursor, m.statsMaxRows())
	for i := start; i < end; i++ {
		s := stats[i]
		sel := i == m.statCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}

		filled := int((s.Average / 5.0) * 12)
		filled = max(0, min(12, filled))
		bar := strings.Repeat("█", filled) + strings.Repeat("░", 12-filled)

		qStyle := m.theme.GradeStyle(s.QuarterGrade)
		t3Text, t3Style := m.formatCompactTarget(s.Targets[0])
		t4Text, t4Style := m.formatCompactTarget(s.Targets[1])
		t5Text, t5Style := m.formatCompactTarget(s.Targets[2])

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(19, sel, nil).Render(truncate(s.Subject, 17)),
			m.theme.Cell(8, sel, nil).Render(fmt.Sprintf("%.2f", s.Average)),
			m.theme.Cell(7, sel, &qStyle).Render(fmt.Sprintf("«%d»", s.QuarterGrade)),
			m.theme.Cell(10, sel, t3Style).Render(t3Text),
			m.theme.Cell(10, sel, t4Style).Render(t4Text),
			m.theme.Cell(10, sel, t5Style).Render(t5Text),
			m.theme.Cell(10, sel, &qStyle).Render(Sparkline(s.Trend)),
			m.theme.Cell(16, sel, &qStyle).Render(bar),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	selectedSubj := ""
	if m.statCursor >= 0 && m.statCursor < len(stats) {
		selectedSubj = stats[m.statCursor].Subject
	}

	// Display attached subject note (teacher / comments) for the selected subject.
	if selectedSubj != "" {
		b.WriteByte('\n')
		if note, ok := m.diary.GetSubjectNote(selectedSubj); ok {
			var parts []string
			if note.Teacher != "" {
				parts = append(parts, fmt.Sprintf("%s: %s", m.tr.ColTeacher, note.Teacher))
			}
			if note.Notes != "" {
				parts = append(parts, note.Notes)
			}
			line := fmt.Sprintf(m.tr.SubjectNoteLine, selectedSubj, strings.Join(parts, " • "))
			b.WriteString(m.theme.RowNormal.Render(truncate(line, max(44, m.width-6))))
		} else {
			b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.NoSubjectNote, selectedSubj)))
		}
		b.WriteByte('\n')
	}

	b.WriteByte('\n')
	b.WriteString(m.renderWeeklyChart(selectedSubj))
	b.WriteByte('\n')

	return b.String()
}

func (m Model) renderCalculator() string {
	stats := m.diary.SubjectStats(m.quarterFilter, m.searchQuery)
	if len(stats) == 0 {
		return ""
	}
	if m.statCursor >= len(stats) {
		m.statCursor = 0
	}
	base := stats[m.statCursor]
	sim := domain.SimulateSubject(base, m.simGrades, m.diary.Settings)

	var b strings.Builder
	title := fmt.Sprintf(m.tr.CalcTitleFmt, strings.ToUpper(base.Subject), m.statCursor+1, len(stats))
	b.WriteString(m.theme.SectionTitle.Render(title))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, m.tr.CalcActualFmt,
		m.theme.GradeStyle(base.QuarterGrade).Render(fmt.Sprintf("%.2f → «%d»", base.Average, base.QuarterGrade)),
		base.WeightedSum, base.TotalWeight, base.Count,
		m.theme.GradeStyle(base.QuarterGrade).Render(Sparkline(base.Trend)),
	)

	b.WriteString(m.tr.CalcSimLabel)
	if len(m.simGrades) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.CalcSimEmpty))
		b.WriteByte('\n')
	} else {
		chips := make([]string, len(m.simGrades))
		for i, sg := range m.simGrades {
			if sg.Weight > 1 {
				chips[i] = m.theme.SimBadge.Render(fmt.Sprintf("%d×%d", sg.Value, sg.Weight))
			} else {
				chips[i] = m.theme.SimBadge.Render(fmt.Sprintf("%d", sg.Value))
			}
		}
		b.WriteString(strings.Join(chips, " "))
		b.WriteByte('\n')

		delta := sim.Average - base.Average
		sign := "+"
		if delta < 0 {
			sign = ""
		}
		fmt.Fprintf(&b, m.tr.CalcForecastFmt,
			m.theme.GradeStyle(sim.QuarterGrade).Render(fmt.Sprintf("%.2f → «%d»", sim.Average, sim.QuarterGrade)),
			sign, delta,
			m.theme.GradeStyle(sim.QuarterGrade).Render(Sparkline(sim.Trend)),
		)
	}

	fmt.Fprintf(&b, m.tr.CalcWeightFmt,
		m.theme.QuarterBadge.Render(fmt.Sprintf("×%d", m.calcWeight)),
	)

	type rowSpec struct {
		target     int
		threshold  float64
		options    []int
		marginMark int
	}
	specs := []rowSpec{
		{target: 3, threshold: m.diary.Settings.Threshold3, options: []int{5, 4, 3}, marginMark: 2},
		{target: 4, threshold: m.diary.Settings.Threshold4, options: []int{5, 4}, marginMark: 3},
		{target: 5, threshold: m.diary.Settings.Threshold5, options: []int{5}, marginMark: 4},
	}

	for _, sp := range specs {
		thr100 := m.diary.Settings.ThresholdHundredths(sp.target)
		b.WriteString(m.theme.GradeStyle(sp.target).Render(fmt.Sprintf(m.tr.CalcGoalFmt, sp.target, sp.threshold)))

		if sim.WeightedSum*100 >= thr100*sim.TotalWeight {
			margin := domain.SafetyMarginFor(sim.WeightedSum, sim.TotalWeight, thr100, sp.marginMark, m.calcWeight)
			b.WriteString(m.theme.StatusOK.Render(m.tr.CalcReached))
			switch {
			case margin == 0:
				b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.CalcMarginZero, sp.marginMark, m.calcWeight)))
			case margin > 0:
				b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.CalcMarginAllow, margin, sp.marginMark, m.calcWeight)))
			}
			b.WriteByte('\n')
			continue
		}

		parts := make([]string, 0, len(sp.options))
		for _, g := range sp.options {
			n := domain.GradesNeededFor(sim.WeightedSum, sim.TotalWeight, thr100, g, m.calcWeight)
			if n > 0 {
				parts = append(parts, fmt.Sprintf(m.tr.CalcNeedItemFmt, n, g))
			}
		}
		if len(parts) == 0 {
			b.WriteString(m.theme.StatusErr.Render(m.tr.CalcUnreachable))
			b.WriteByte('\n')
		} else {
			fmt.Fprintf(&b, m.tr.CalcNeedFmt, strings.Join(parts, m.tr.CalcOrWord), m.calcWeight)
		}
	}

	return m.theme.Modal.Width(m.boxWidth(88)).Render(strings.TrimRight(b.String(), "\n"))
}

func (m Model) renderSchedule() string {
	var b strings.Builder

	dayTabs := make([]string, len(m.tr.ShortWeekdays))
	for i, d := range m.tr.ShortWeekdays {
		if i == m.dayCursor {
			dayTabs[i] = m.theme.QuarterBadge.Render(fmt.Sprintf(" %s ", d))
		} else {
			dayTabs[i] = m.theme.Muted.Render(fmt.Sprintf(" %s ", d))
		}
	}
	b.WriteString(m.tr.DayPrefix)
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Center, dayTabs...))
	b.WriteString("   ")
	b.WriteString(lipgloss.NewStyle().Bold(true).Render(fmt.Sprintf("(%s)", m.tr.Weekdays[m.dayCursor])))
	b.WriteString("\n\n")

	lessons := m.diary.LessonsForDay(m.dayCursor)

	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(5).Render(m.tr.ColNum),
		lipgloss.NewStyle().Width(10).Render(m.tr.ColTime),
		lipgloss.NewStyle().Width(28).Render(m.tr.ColSubject),
		lipgloss.NewStyle().Width(12).Render(m.tr.ColRoom),
	)
	b.WriteString(m.theme.TableHeader.Render(header))
	b.WriteByte('\n')

	if len(lessons) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.NoLessons))
		return b.String()
	}

	for i, l := range lessons {
		sel := i == m.lessonCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		room := l.Room
		if room == "" {
			room = "—"
		}
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(5, sel, nil).Render(fmt.Sprintf("%d.", i+1)),
			m.theme.Cell(10, sel, nil).Render(l.StartTime),
			m.theme.Cell(28, sel, nil).Render(truncate(l.Subject, 26)),
			m.theme.Cell(12, sel, nil).Render(truncate(room, 10)),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}
	return b.String()
}

func (m Model) renderSettings() string {
	var b strings.Builder

	b.WriteString(m.theme.SectionTitle.Render(fmt.Sprintf(m.tr.SettingsTitleFmt, Version)))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, m.tr.SetOwner, m.diary.Owner)
	fmt.Fprintf(&b, m.tr.SetStorage, m.store.Path(), m.store.Kind())
	fmt.Fprintf(&b, m.tr.SetTheme, m.theme.Name)
	fmt.Fprintf(&b, m.tr.SetLanguage, m.tr.LangName)
	fmt.Fprintf(&b, m.tr.SetThresh3, m.diary.Settings.Threshold3)
	fmt.Fprintf(&b, m.tr.SetThresh4, m.diary.Settings.Threshold4)
	fmt.Fprintf(&b, m.tr.SetThresh5, m.diary.Settings.Threshold5)
	fmt.Fprintf(&b, m.tr.SetUndoRedo, m.history.UndoLen(), m.history.RedoLen())
	fmt.Fprintf(&b, m.tr.SetSubjects, len(m.diary.UniqueSubjects()))
	fmt.Fprintf(&b, m.tr.SetNotes, len(m.diary.Notes))

	b.WriteString(m.theme.Muted.Render(m.tr.SettingsHint1))
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(m.tr.SettingsHint2))

	return m.theme.Box.Width(m.boxWidth(88)).Render(strings.TrimRight(b.String(), "\n"))
}
