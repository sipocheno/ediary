package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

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

func (m Model) draftsStateLabel() string {
	if m.includeDrafts {
		return m.tr.YesWord
	}
	return m.tr.NoWord
}

func formatScenarioMix(sc domain.QuarterScenario) string {
	parts := make([]string, 0, 4)
	if sc.Count5 > 0 {
		parts = append(parts, fmt.Sprintf("%d×«5»", sc.Count5))
	}
	if sc.Count4 > 0 {
		parts = append(parts, fmt.Sprintf("%d×«4»", sc.Count4))
	}
	if sc.Count3 > 0 {
		parts = append(parts, fmt.Sprintf("%d×«3»", sc.Count3))
	}
	if sc.Count2 > 0 {
		parts = append(parts, fmt.Sprintf("%d×«2»", sc.Count2))
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " + ")
}

func (m Model) renderDashboard() string {
	now := time.Now()
	dash := m.diary.Dashboard(m.quarterFilter, now, m.includeDrafts)
	totalW := m.boxWidth(104)
	innerW := max(34, totalW-6)

	var top strings.Builder
	top.WriteString(m.theme.SectionTitle.Render(truncate(fmt.Sprintf(m.tr.DashTitle, m.diary.Owner, now.Format("2006-01-02")), innerW)))
	top.WriteString("\n\n")
	fmt.Fprintf(&top, m.tr.DashAvg, m.tr.QuarterLabel(m.quarterFilter))
	overallQ := domain.QuarterGrade(dash.OverallSum, dash.OverallWeight, m.diary.Settings)
	top.WriteString(m.theme.GradeStyle(overallQ).Render(fmt.Sprintf("%.2f", dash.OverallAvg)))
	top.WriteString("  •  ")
	fmt.Fprintf(&top, m.tr.DashGrades, dash.TotalGrades)
	if dash.ActiveRemarks > 0 {
		top.WriteString("  •  ")
		top.WriteString(m.theme.Urgent.Render(fmt.Sprintf(m.tr.DashRemarks, dash.ActiveRemarks)))
	}
	top.WriteString("  •  ")
	fmt.Fprintf(&top, m.tr.DashActiveHW, dash.ActiveHW)
	if dash.OverdueHW > 0 {
		top.WriteString("  •  ")
		top.WriteString(m.theme.Urgent.Render(fmt.Sprintf(m.tr.DashOverdue, dash.OverdueHW)))
	}
	if m.isCompact() {
		top.WriteByte('\n')
	} else {
		top.WriteString("  •  ")
	}
	fmt.Fprintf(&top, m.tr.DashStudyMetric, m.tr.FormatDuration(dash.Study.TodayMinutes))
	if dash.Study.StreakDays > 0 {
		top.WriteString("  •  ")
		top.WriteString(m.theme.Grade5.Render(fmt.Sprintf(m.tr.DashStreakMetric, dash.Study.StreakDays)))
	}

	// Left column: Grade distribution + Today's bi-weekly schedule + 30-day drift & anomalies.
	var left strings.Builder
	left.WriteString(m.theme.SectionTitle.Render(m.tr.DashDistribution))
	left.WriteByte('\n')
	if dash.TotalGrades == 0 {
		left.WriteString(m.theme.Muted.Render(m.tr.DashNoGradesYet))
		left.WriteByte('\n')
	} else {
		minVal := 2
		if dash.Distribution[1] > 0 {
			minVal = 1
		}
		barLen := 16
		if m.isCompact() {
			barLen = 12
		}
		for val := 5; val >= minVal; val-- {
			cnt := dash.Distribution[val]
			pct := (cnt * 100) / dash.TotalGrades
			filled := (pct * barLen) / 100
			bar := strings.Repeat("█", filled) + strings.Repeat("░", barLen-filled)
			left.WriteString("  ")
			left.WriteString(m.theme.GradeStyle(val).Render(fmt.Sprintf("«%d» ", val)))
			left.WriteString(m.theme.GradeStyle(val).Render(bar))
			left.WriteString(m.theme.Muted.Render(fmt.Sprintf(" %2d (%2d%%)", cnt, pct)))
			left.WriteByte('\n')
		}
	}
	left.WriteByte('\n')

	if dash.DayIndex >= 0 {
		left.WriteString(m.theme.SectionTitle.Render(fmt.Sprintf(
			m.tr.DashSchedule,
			m.tr.Weekdays[dash.DayIndex],
			m.tr.WeekParityShort[dash.WeekParity],
		)))
	} else {
		left.WriteString(m.theme.SectionTitle.Render(m.tr.DashScheduleSun))
	}
	left.WriteByte('\n')
	if len(dash.TodayLessons) == 0 {
		left.WriteString(m.theme.Muted.Render(m.tr.DashNoLessons))
		left.WriteByte('\n')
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
			line := fmt.Sprintf("%s%d. %s %-18s %s %s", marker, i+1, l.StartTime, truncate(l.Subject, 17), m.tr.RoomShort, room)
			left.WriteString(st.Render(truncate(line, innerW)))
			left.WriteByte('\n')
		}
	}
	left.WriteByte('\n')

	left.WriteString(m.theme.SectionTitle.Render(m.tr.DashDriftSec))
	left.WriteByte('\n')
	if len(dash.DriftAlerts) == 0 {
		left.WriteString(m.theme.StatusOK.Render(truncate(m.tr.DashNoDrift, innerW)))
		left.WriteByte('\n')
	} else {
		limit := min(3, len(dash.DriftAlerts))
		for i := range limit {
			st := dash.DriftAlerts[i]
			left.WriteString("  ")
			left.WriteString(m.theme.Urgent.Render("! "))
			left.WriteString(m.theme.RowNormal.Render(fmt.Sprintf("%-13s ", truncate(st.Subject, 12))))
			var tags []string
			if st.HasDrift && st.Drift30d <= -0.30 {
				tags = append(tags, m.theme.StatusErr.Render(fmt.Sprintf("%+.2f", st.Drift30d)))
			}
			if len(st.Anomalies) > 0 {
				w := st.Anomalies[0]
				tags = append(tags, m.theme.Soon.Render(fmt.Sprintf("«%d»×%s (%.2f)", w.Value, domain.FormatWeight(w.Weight), w.Impact)))
			}
			left.WriteString(strings.Join(tags, " • "))
			left.WriteByte('\n')
		}
	}

	// Right column: Smart Priority Queue ("Do Next") + Upcoming Exams + Focus Subjects.
	var right strings.Builder
	right.WriteString(m.theme.SectionTitle.Render(truncate(m.tr.DashQueueSec, innerW)))
	right.WriteByte('\n')
	if len(dash.SmartQueue) == 0 {
		right.WriteString(m.theme.StatusOK.Render(truncate(m.tr.DashQueueEmpty, innerW)))
		right.WriteByte('\n')
	} else {
		limit := min(4, len(dash.SmartQueue))
		for i := range limit {
			it := dash.SmartQueue[i]
			tag := m.tr.QueueTagHW
			tagStyle := m.theme.Grade4
			if it.Kind == domain.TargetKindExam {
				tag = m.tr.QueueTagExam
				tagStyle = m.theme.Urgent
			}
			scoreStyle := m.theme.Soon
			if it.Score >= 100 {
				scoreStyle = m.theme.Urgent
			}

			reasons := make([]string, 0, min(2, len(it.Reasons)))
			for j := range min(2, len(it.Reasons)) {
				reasons = append(reasons, m.tr.FormatQueueReason(it.Reasons[j]))
			}
			meta := strings.Join(reasons, ",")
			if it.FocusMinutes > 0 {
				if meta != "" {
					meta += " "
				}
				meta += "⏱" + m.tr.FormatDuration(it.FocusMinutes)
			}

			right.WriteString(fmt.Sprintf("  %d. ", i+1))
			right.WriteString(scoreStyle.Render(fmt.Sprintf("%-4s", fmt.Sprintf(m.tr.QueueScoreFmt, it.Score))))
			right.WriteByte(' ')
			right.WriteString(tagStyle.Render(fmt.Sprintf("[%-4s]", tag)))
			right.WriteByte(' ')
			subjLimit, titleLimit := 11, 17
			if m.isCompact() {
				subjLimit, titleLimit = 9, 13
			}
			right.WriteString(m.theme.RowNormal.Render(fmt.Sprintf("%s: %s", truncate(it.Subject, subjLimit), truncate(it.Title, titleLimit))))
			if meta != "" && !m.isCompact() {
				right.WriteByte(' ')
				right.WriteString(m.theme.Muted.Render("(" + truncate(meta, 16) + ")"))
			}
			right.WriteByte('\n')
		}
	}
	right.WriteByte('\n')

	right.WriteString(m.theme.SectionTitle.Render(m.tr.DashExams))
	right.WriteByte('\n')
	if len(dash.UpcomingExams) == 0 {
		right.WriteString(m.theme.StatusOK.Render(m.tr.DashNoExams))
		right.WriteByte('\n')
	} else {
		limit := min(3, len(dash.UpcomingExams))
		for i := range limit {
			ex := dash.UpcomingExams[i]
			cdText, cdStyle := m.theme.ExamCountdownStyle(ex.Date, ex.Prepared, now, m.tr)
			right.WriteString("  ")
			if ex.Prepared {
				right.WriteString(m.theme.StatusOK.Render("[✓] "))
			} else {
				right.WriteString(m.theme.Muted.Render("[ ] "))
			}
			right.WriteString(cdStyle.Render(fmt.Sprintf("%-12s", cdText)))
			right.WriteByte(' ')
			right.WriteString(m.theme.RowNormal.Render(fmt.Sprintf("%s — %s", truncate(ex.Subject, 13), truncate(ex.Title, 18))))
			right.WriteByte('\n')
		}
	}
	right.WriteByte('\n')

	right.WriteString(m.theme.SectionTitle.Render(truncate(m.tr.DashFocus, innerW)))
	right.WriteByte('\n')
	if len(dash.RiskSubjects) == 0 {
		right.WriteString(m.theme.StatusOK.Render(truncate(m.tr.DashAllSafe, innerW)))
		right.WriteByte('\n')
	} else {
		for _, st := range dash.RiskSubjects {
			right.WriteString("  • ")
			right.WriteString(m.theme.RowNormal.Render(fmt.Sprintf("%-15s", truncate(st.Subject, 14))))
			right.WriteByte(' ')
			right.WriteString(m.theme.GradeStyle(st.QuarterGrade).Render(fmt.Sprintf("%.2f («%d»)", st.Average, st.QuarterGrade)))
			right.WriteString("  ")
			switch {
			case st.PersonalGoal >= 3 && st.QuarterGrade < st.PersonalGoal:
				need := st.Targets[st.PersonalGoal-3].NeedBy5
				if need > 0 {
					right.WriteString(m.theme.Soon.Render(fmt.Sprintf(m.tr.GoalMissFmt, st.PersonalGoal, need)))
				}
			case st.QuarterGrade <= 3 && st.Targets[1].NeedBy5 > 0:
				right.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ToGrade4Fmt, st.Targets[1].NeedBy5)))
			case st.QuarterGrade == 4 && st.Targets[2].NeedBy5 > 0:
				right.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ToGrade5Fmt, st.Targets[2].NeedBy5)))
			}
			right.WriteByte('\n')
		}
	}

	var out strings.Builder
	out.WriteString(top.String())
	out.WriteString("\n\n")
	if totalW >= 96 {
		leftCol := lipgloss.NewStyle().Width(44).PaddingRight(2).Render(strings.TrimRight(left.String(), "\n"))
		rightCol := lipgloss.NewStyle().Width(totalW - 50).Render(strings.TrimRight(right.String(), "\n"))
		out.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, leftCol, rightCol))
	} else {
		out.WriteString(strings.TrimRight(left.String(), "\n"))
		out.WriteString("\n\n")
		out.WriteString(strings.TrimRight(right.String(), "\n"))
	}

	return m.theme.Box.Width(totalW).Render(out.String())
}

func (m Model) formatGradeEntryStyle(e domain.GradeListEntry, sel bool) (valLabel, comment string, valStyle lipgloss.Style, textAccent *lipgloss.Style) {
	if e.IsRemark {
		r := e.Remark
		if r.Resolved {
			st := m.theme.Muted
			if sel {
				return "! [✓]", r.Text, m.theme.StatusOK, nil
			}
			return "! [✓]", r.Text, m.theme.Muted, &st
		}
		return "!", r.Text, m.theme.Urgent, nil
	}

	g := e.Grade
	valLabel = fmt.Sprintf("%d", g.Value)
	if domain.NormalizeWeight(g.Weight) != 1.0 {
		valLabel = fmt.Sprintf("%d (×%s)", g.Value, domain.FormatWeight(g.Weight))
	}
	comment = g.Comment
	if g.Draft {
		if comment == "" {
			comment = "[~]"
		} else {
			comment = "[~] " + comment
		}
	}
	valStyle = m.theme.GradeStyle(g.Value)
	if g.Draft && !sel {
		st := m.theme.Muted
		textAccent = &st
		valStyle = m.theme.Soon
	}
	return valLabel, comment, valStyle, textAccent
}

func (m Model) renderGrades() string {
	var b strings.Builder
	entries := m.visibleGrades()
	compact := m.isCompact()
	maxLine := max(36, m.width-6)

	note := fmt.Sprintf(m.tr.SortPrefix, m.tr.SortLabels[m.sortMode], m.draftsStateLabel())
	b.WriteString(m.theme.Muted.Render(truncate(note, maxLine)))
	b.WriteString("\n\n")

	if compact {
		commW := max(12, min(22, maxLine-41))
		header := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(2).Render(""),
			lipgloss.NewStyle().Width(11).Render(m.tr.ColDate),
			lipgloss.NewStyle().Width(16).Render(m.tr.ColSubject),
			lipgloss.NewStyle().Width(12).Render(m.tr.ColGrade),
			lipgloss.NewStyle().Width(commW).Render(m.tr.ColComment),
		)
		b.WriteString(m.theme.TableHeader.Render(header))
		b.WriteByte('\n')

		if len(entries) == 0 {
			b.WriteString(m.theme.Muted.Render(m.tr.NoGrades))
			return b.String()
		}

		start, end := visibleWindow(len(entries), m.gradeCursor, m.gradesMaxRows())
		for i := start; i < end; i++ {
			e := entries[i]
			sel := i == m.gradeCursor
			prefix := "  "
			if sel {
				prefix = "▸ "
			}
			valLabel, comment, gStyle, textAccent := m.formatGradeEntryStyle(e, sel)
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, textAccent).Render(prefix),
				m.theme.Cell(11, sel, textAccent).Render(e.Date().Format("2006-01-02")),
				m.theme.Cell(16, sel, textAccent).Render(truncate(e.Subject(), 14)),
				m.theme.Cell(12, sel, &gStyle).Render(valLabel),
				m.theme.Cell(commW, sel, textAccent).Render(truncate(comment, max(6, commW-2))),
			)
			b.WriteString(row)
			b.WriteByte('\n')
		}

		if end < len(entries) || start > 0 {
			b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ShowingRange, start+1, end, len(entries))))
			b.WriteByte('\n')
		}
		return b.String()
	}

	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(11).Render(m.tr.ColDate),
		lipgloss.NewStyle().Width(5).Render(m.tr.ColQuarter),
		lipgloss.NewStyle().Width(20).Render(m.tr.ColSubject),
		lipgloss.NewStyle().Width(12).Render(m.tr.ColGrade),
		lipgloss.NewStyle().Width(36).Render(m.tr.ColComment),
	)
	b.WriteString(m.theme.TableHeader.Render(header))
	b.WriteByte('\n')

	if len(entries) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.NoGrades))
		return b.String()
	}

	start, end := visibleWindow(len(entries), m.gradeCursor, m.gradesMaxRows())
	for i := start; i < end; i++ {
		e := entries[i]
		sel := i == m.gradeCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		valLabel, comment, gStyle, textAccent := m.formatGradeEntryStyle(e, sel)
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, textAccent).Render(prefix),
			m.theme.Cell(11, sel, textAccent).Render(e.Date().Format("2006-01-02")),
			m.theme.Cell(5, sel, textAccent).Render(fmt.Sprintf(m.tr.QuarterShortFmt, e.Quarter())),
			m.theme.Cell(20, sel, textAccent).Render(truncate(e.Subject(), 18)),
			m.theme.Cell(12, sel, &gStyle).Render(valLabel),
			m.theme.Cell(36, sel, textAccent).Render(truncate(comment, 34)),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	if end < len(entries) || start > 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ShowingRange, start+1, end, len(entries))))
		b.WriteByte('\n')
	}
	return b.String()
}

func (m Model) renderHomework() string {
	var b strings.Builder
	now := time.Now()
	hws := m.visibleHomeworks(now)
	compact := m.isCompact()
	maxLine := max(36, m.width-6)

	filterNote := m.tr.HWAllNote
	if m.hideDoneHW {
		filterNote = m.tr.HWHiddenNote
	}
	b.WriteString(m.theme.Muted.Render(truncate(filterNote, maxLine)))
	b.WriteString("\n\n")

	statusW, dueW, subjW, taskW := 9, 15, 19, 44
	if compact {
		statusW, dueW, subjW = 7, 12, 14
		taskW = max(16, min(32, maxLine-2-statusW-dueW-subjW))
	}

	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(statusW).Render(m.tr.ColStatus),
		lipgloss.NewStyle().Width(dueW).Render(m.tr.ColDue),
		lipgloss.NewStyle().Width(subjW).Render(m.tr.ColSubject),
		lipgloss.NewStyle().Width(taskW).Render(m.tr.ColTask),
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

		taskDesc := h.Task
		if mins := m.diary.StudyMinutesForTarget(domain.TargetKindHW, h.ID); mins > 0 {
			taskDesc = fmt.Sprintf("%s [⏱ %s]", h.Task, m.tr.FormatDuration(mins))
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, textAccent).Render(prefix),
			m.theme.Cell(statusW, sel, statusStyle).Render(statusMark),
			m.theme.Cell(dueW, sel, &dueStyle).Render(truncate(dueText, dueW-1)),
			m.theme.Cell(subjW, sel, textAccent).Render(truncate(h.Subject, subjW-2)),
			m.theme.Cell(taskW, sel, textAccent).Render(truncate(taskDesc, taskW-2)),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}
	return b.String()
}

func (m Model) renderExams() string {
	var b strings.Builder
	now := time.Now()
	exams := m.visibleExams(now)
	compact := m.isCompact()
	maxLine := max(36, m.width-6)

	filterNote := m.tr.ExamsUpNote
	if !m.hidePastExams {
		filterNote = m.tr.ExamsAllNote
	}
	b.WriteString(m.theme.Muted.Render(truncate(filterNote, maxLine)))
	b.WriteString("\n\n")

	if compact {
		descW := max(16, min(28, maxLine-33))
		header := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(2).Render(""),
			lipgloss.NewStyle().Width(5).Render(m.tr.ColReady),
			lipgloss.NewStyle().Width(12).Render(m.tr.ColLeft),
			lipgloss.NewStyle().Width(14).Render(m.tr.ColSubject),
			lipgloss.NewStyle().Width(descW).Render(m.tr.ColTitleNotes),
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
			if mins := m.diary.StudyMinutesForTarget(domain.TargetKindExam, ex.ID); mins > 0 {
				desc = fmt.Sprintf("%s [⏱ %s]", desc, m.tr.FormatDuration(mins))
			}

			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, textAccent).Render(prefix),
				m.theme.Cell(5, sel, prepStyle).Render(prepMark),
				m.theme.Cell(12, sel, &cdStyle).Render(truncate(cdText, 11)),
				m.theme.Cell(14, sel, textAccent).Render(truncate(ex.Subject, 12)),
				m.theme.Cell(descW, sel, textAccent).Render(truncate(desc, max(8, descW-2))),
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

	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(6).Render(m.tr.ColReady),
		lipgloss.NewStyle().Width(15).Render(m.tr.ColLeft),
		lipgloss.NewStyle().Width(11).Render(m.tr.ColDate),
		lipgloss.NewStyle().Width(13).Render(m.tr.ColType),
		lipgloss.NewStyle().Width(17).Render(m.tr.ColSubject),
		lipgloss.NewStyle().Width(32).Render(m.tr.ColTitleNotes),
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
		if mins := m.diary.StudyMinutesForTarget(domain.TargetKindExam, ex.ID); mins > 0 {
			desc = fmt.Sprintf("%s [⏱ %s]", desc, m.tr.FormatDuration(mins))
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, textAccent).Render(prefix),
			m.theme.Cell(6, sel, prepStyle).Render(prepMark),
			m.theme.Cell(15, sel, &cdStyle).Render(cdText),
			m.theme.Cell(11, sel, textAccent).Render(ex.Date),
			m.theme.Cell(13, sel, textAccent).Render(truncate(ex.Kind, 11)),
			m.theme.Cell(17, sel, textAccent).Render(truncate(ex.Subject, 15)),
			m.theme.Cell(32, sel, textAccent).Render(truncate(desc, 30)),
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
	if m.statsMatrix {
		return m.renderStatsMatrix()
	}

	var b strings.Builder
	now := time.Now()
	stats := m.visibleSubjectStats(now)
	compact := m.isCompact()
	maxLine := max(36, m.width-6)

	totalGrades := 0
	for _, s := range stats {
		totalGrades += s.Count
	}

	summary := fmt.Sprintf(
		m.tr.StatsSummaryFmt,
		m.tr.QuarterLabel(m.quarterFilter), totalGrades,
		m.diary.OverallAverage(m.quarterFilter, m.includeDrafts),
		m.draftsStateLabel(),
	)
	b.WriteString(lipgloss.NewStyle().Bold(true).Render(truncate(summary, maxLine)))
	b.WriteString("\n\n")

	if len(stats) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.NoStats))
		return b.String()
	}

	if compact {
		header := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(2).Render(""),
			lipgloss.NewStyle().Width(17).Render(m.tr.ColSubject),
			lipgloss.NewStyle().Width(7).Render(m.tr.ColAvg),
			lipgloss.NewStyle().Width(6).Render(m.tr.ColFinal),
			lipgloss.NewStyle().Width(7).Render(m.tr.ColDrift),
			lipgloss.NewStyle().Width(10).Render(fmt.Sprintf(m.tr.ColToFmt, m.diary.Settings.Threshold5)),
			lipgloss.NewStyle().Width(10).Render(m.tr.ColTrend),
		)
		b.WriteString(m.theme.TableHeader.Render(header))
	} else {
		header := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(2).Render(""),
			lipgloss.NewStyle().Width(17).Render(m.tr.ColSubject),
			lipgloss.NewStyle().Width(7).Render(m.tr.ColAvg),
			lipgloss.NewStyle().Width(6).Render(m.tr.ColFinal),
			lipgloss.NewStyle().Width(7).Render(m.tr.ColDrift),
			lipgloss.NewStyle().Width(9).Render(fmt.Sprintf(m.tr.ColToFmt, m.diary.Settings.Threshold3)),
			lipgloss.NewStyle().Width(9).Render(fmt.Sprintf(m.tr.ColToFmt, m.diary.Settings.Threshold4)),
			lipgloss.NewStyle().Width(9).Render(fmt.Sprintf(m.tr.ColToFmt, m.diary.Settings.Threshold5)),
			lipgloss.NewStyle().Width(10).Render(m.tr.ColTrend),
			lipgloss.NewStyle().Width(14).Render(m.tr.ColProgress),
		)
		b.WriteString(m.theme.TableHeader.Render(header))
	}
	b.WriteByte('\n')

	start, end := visibleWindow(len(stats), m.statCursor, m.statsMaxRows())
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
			if s.Drift30d >= 0.25 {
				driftStyle = m.theme.StatusOK
			} else if s.Drift30d <= -0.25 {
				driftStyle = m.theme.StatusErr
			}
		case len(s.Anomalies) > 0:
			driftText = "!"
			driftStyle = m.theme.Urgent
		}

		qStyle := m.theme.GradeStyle(s.QuarterGrade)
		t5Text, t5Style := m.formatCompactTarget(s.Targets[2])

		if compact {
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(17, sel, nil).Render(truncate(s.Subject, 15)),
				m.theme.Cell(7, sel, nil).Render(fmt.Sprintf("%.2f", s.Average)),
				m.theme.Cell(6, sel, &qStyle).Render(fmt.Sprintf("«%d»", s.QuarterGrade)),
				m.theme.Cell(7, sel, &driftStyle).Render(driftText),
				m.theme.Cell(10, sel, t5Style).Render(t5Text),
				m.theme.Cell(10, sel, &qStyle).Render(Sparkline(s.Trend)),
			)
			b.WriteString(row)
			b.WriteByte('\n')
			continue
		}

		filled := int((s.Average / 5.0) * 12)
		filled = max(0, min(12, filled))
		bar := strings.Repeat("█", filled) + strings.Repeat("░", 12-filled)
		t3Text, t3Style := m.formatCompactTarget(s.Targets[0])
		t4Text, t4Style := m.formatCompactTarget(s.Targets[1])

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(17, sel, nil).Render(truncate(s.Subject, 15)),
			m.theme.Cell(7, sel, nil).Render(fmt.Sprintf("%.2f", s.Average)),
			m.theme.Cell(6, sel, &qStyle).Render(fmt.Sprintf("«%d»", s.QuarterGrade)),
			m.theme.Cell(7, sel, &driftStyle).Render(driftText),
			m.theme.Cell(9, sel, t3Style).Render(t3Text),
			m.theme.Cell(9, sel, t4Style).Render(t4Text),
			m.theme.Cell(9, sel, t5Style).Render(t5Text),
			m.theme.Cell(10, sel, &qStyle).Render(Sparkline(s.Trend)),
			m.theme.Cell(14, sel, &qStyle).Render(bar),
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
		if note, ok := m.diary.GetSubjectNote(selectedSubj); ok {
			var parts []string
			if note.TargetGrade >= 3 {
				if selectedStat.QuarterGrade >= note.TargetGrade {
					parts = append(parts, fmt.Sprintf(m.tr.GoalMetTag, note.TargetGrade))
				} else {
					need := selectedStat.Targets[note.TargetGrade-3].NeedBy5
					parts = append(parts, fmt.Sprintf(m.tr.GoalMissFmt, note.TargetGrade, need))
				}
			}
			if note.Teacher != "" {
				parts = append(parts, fmt.Sprintf("%s: %s", m.tr.ColTeacher, note.Teacher))
			}
			if note.Notes != "" {
				parts = append(parts, note.Notes)
			}
			line := fmt.Sprintf(m.tr.SubjectNoteLine, selectedSubj, strings.Join(parts, " • "))
			b.WriteString(m.theme.RowNormal.Render(truncate(line, maxLine)))
		} else {
			b.WriteString(m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.NoSubjectNote, selectedSubj), maxLine)))
		}
		b.WriteByte('\n')

		analyticsParts := []string{
			fmt.Sprintf(m.tr.DriftAlertLineFmt, selectedSubj, selectedStat.AvgWeight, selectedStat.HeavyWeightPct),
		}
		if selectedStat.HasDrift {
			analyticsParts = append(analyticsParts, fmt.Sprintf(m.tr.WeightProfileFmt, selectedStat.Drift30d, selectedStat.Recent30dAvg, selectedStat.PriorAvg))
		}
		if len(selectedStat.Anomalies) > 0 {
			w := selectedStat.Anomalies[0]
			analyticsParts = append(analyticsParts, fmt.Sprintf(m.tr.AnomalyTagFmt, len(selectedStat.Anomalies), w.Value, domain.FormatWeight(w.Weight), w.Date, w.Impact))
		}
		analyticsStyle := m.theme.Muted
		if (selectedStat.HasDrift && selectedStat.Drift30d <= -0.30) || len(selectedStat.Anomalies) > 0 {
			analyticsStyle = m.theme.Soon
		}
		b.WriteString(analyticsStyle.Render(truncate(strings.Join(analyticsParts, " • "), maxLine)))
		b.WriteByte('\n')
	}

	b.WriteByte('\n')
	b.WriteString(m.renderWeeklyChart(selectedSubj))
	b.WriteByte('\n')

	return b.String()
}

func (m Model) renderStatsMatrix() string {
	var b strings.Builder
	rows := m.visibleAnnualMatrix()
	compact := m.isCompact()
	maxLine := max(36, m.width-6)

	annualSum, annualCnt := 0, 0
	for _, r := range rows {
		if r.AnnualGrade > 0 {
			annualSum += r.AnnualGrade
			annualCnt++
		}
	}
	annualGPA := 0.0
	if annualCnt > 0 {
		annualGPA = float64(annualSum) / float64(annualCnt)
	}

	summary := fmt.Sprintf(m.tr.MatrixHeaderFmt, len(rows), annualGPA, m.draftsStateLabel())
	b.WriteString(lipgloss.NewStyle().Bold(true).Render(truncate(summary, maxLine)))
	b.WriteString("\n\n")

	if len(rows) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.NoStats))
		return b.String()
	}

	subjW, qW, yrW, annW, goalW := 20, 12, 9, 7, 9
	if compact {
		subjW, qW, yrW, annW, goalW = 15, 6, 7, 6, 7
	}

	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(subjW).Render(m.tr.ColSubject),
		lipgloss.NewStyle().Width(qW).Render(fmt.Sprintf(m.tr.QuarterShortFmt, 1)),
		lipgloss.NewStyle().Width(qW).Render(fmt.Sprintf(m.tr.QuarterShortFmt, 2)),
		lipgloss.NewStyle().Width(qW).Render(fmt.Sprintf(m.tr.QuarterShortFmt, 3)),
		lipgloss.NewStyle().Width(qW).Render(fmt.Sprintf(m.tr.QuarterShortFmt, 4)),
		lipgloss.NewStyle().Width(yrW).Render(m.tr.ColYearAvg),
		lipgloss.NewStyle().Width(annW).Render(m.tr.ColAnnual),
		lipgloss.NewStyle().Width(goalW).Render(m.tr.ColTarget),
	)
	b.WriteString(m.theme.TableHeader.Render(header))
	b.WriteByte('\n')

	start, end := visibleWindow(len(rows), m.statCursor, m.statsMaxRows())
	for i := start; i < end; i++ {
		r := rows[i]
		sel := i == m.statCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}

		var qCells [4]string
		for q := range 4 {
			c := r.Quarters[q]
			if c.Count == 0 && !c.Frozen {
				st := m.theme.Muted
				qCells[q] = m.theme.Cell(qW, sel, &st).Render("—")
			} else {
				st := m.theme.GradeStyle(c.QuarterGrade)
				lock := ""
				if c.Frozen {
					lock = "*"
				}
				valText := fmt.Sprintf("%d%s (%.2f)", c.QuarterGrade, lock, c.Average)
				if compact {
					valText = fmt.Sprintf("«%d»%s", c.QuarterGrade, lock)
				}
				qCells[q] = m.theme.Cell(qW, sel, &st).Render(valText)
			}
		}

		annStyle := m.theme.GradeStyle(r.AnnualGrade)
		goalText := "—"
		goalAccent := m.theme.Muted
		if r.PersonalGoal >= 3 {
			if r.AnnualGrade >= r.PersonalGoal {
				goalText = fmt.Sprintf("★«%d»", r.PersonalGoal)
				goalAccent = m.theme.StatusOK
			} else {
				goalText = fmt.Sprintf("→«%d»", r.PersonalGoal)
				goalAccent = m.theme.Soon
			}
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(subjW, sel, nil).Render(truncate(r.Subject, subjW-2)),
			qCells[0],
			qCells[1],
			qCells[2],
			qCells[3],
			m.theme.Cell(yrW, sel, nil).Render(fmt.Sprintf("%.2f", r.YearWeighted)),
			m.theme.Cell(annW, sel, &annStyle).Render(fmt.Sprintf("«%d»", r.AnnualGrade)),
			m.theme.Cell(goalW, sel, &goalAccent).Render(goalText),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	if end < len(rows) || start > 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ShowingRange, start+1, end, len(rows))))
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(truncate(m.tr.MatrixFooterFmt, maxLine)))
	b.WriteByte('\n')
	return b.String()
}

func (m Model) renderCalculator() string {
	stats := m.diary.SubjectStats(m.quarterFilter, m.searchQuery, m.includeDrafts, time.Now())
	if len(stats) == 0 {
		return ""
	}
	idx := m.calcCursor
	if idx < 0 || idx >= len(stats) {
		idx = 0
	}
	base := stats[idx]
	sim := domain.SimulateSubject(base, m.simGrades, m.diary.Settings)
	w := m.calcWeight()
	w100 := domain.WeightHundredths(w)
	wStr := domain.FormatWeight(w)

	var b strings.Builder
	title := fmt.Sprintf(m.tr.CalcTitleFmt, strings.ToUpper(base.Subject), idx+1, len(stats))
	modeWhatIf := m.theme.TabInactive.Render(m.tr.CalcModeWhatIf)
	modeScen := m.theme.TabInactive.Render(m.tr.CalcModeScenarios)
	if m.calcScenarios {
		modeScen = m.theme.TabActive.Render(m.tr.CalcModeScenarios)
	} else {
		modeWhatIf = m.theme.TabActive.Render(m.tr.CalcModeWhatIf)
	}

	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Center,
		m.theme.SectionTitle.Render(truncate(title, max(24, m.boxWidth(92)-30))),
		"  ",
		modeWhatIf,
		" ",
		modeScen,
	))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, m.tr.CalcActualFmt,
		m.theme.GradeStyle(base.QuarterGrade).Render(fmt.Sprintf("%.2f → «%d»", base.Average, base.QuarterGrade)),
		float64(base.WeightedSum)/100.0, float64(base.TotalWeight)/100.0, base.Count,
		m.theme.GradeStyle(base.QuarterGrade).Render(Sparkline(base.Trend)),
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

	if m.calcScenarios {
		fmt.Fprintf(&b, m.tr.ScenHeaderFmt,
			m.theme.QuarterBadge.Render(strconv.Itoa(m.calcRemaining)),
			wStr,
		)

		for _, sp := range specs {
			thr100 := m.diary.Settings.ThresholdHundredths(sp.target)
			rep := domain.SolveQuarterScenarios(base.WeightedSum, base.TotalWeight, sp.target, thr100, m.calcRemaining, w)
			b.WriteString(m.theme.GradeStyle(sp.target).Render(fmt.Sprintf(m.tr.CalcGoalFmt, sp.target, sp.threshold)))

			switch {
			case !rep.Reachable:
				b.WriteString(m.theme.StatusErr.Render(fmt.Sprintf(m.tr.ScenUnreachableFmt, rep.RemainingLessons, rep.MaxPossibleAvg)))
			case len(rep.Scenarios) == 0:
				b.WriteString(m.theme.Muted.Render(m.tr.ScenNoMixes))
				b.WriteByte('\n')
			case rep.AlreadyReached:
				first := rep.Scenarios[0]
				b.WriteString(m.theme.StatusOK.Render(fmt.Sprintf(m.tr.ScenAlreadyNote, formatScenarioMix(first), first.FinalAvg)))
			default:
				limit := min(3, len(rep.Scenarios))
				combos := make([]string, 0, limit)
				for i := range limit {
					sc := rep.Scenarios[i]
					combos = append(combos, fmt.Sprintf("%s (→ %.2f)", formatScenarioMix(sc), sc.FinalAvg))
				}
				b.WriteString(m.theme.RowNormal.Render(strings.Join(combos, m.tr.CalcOrWord)))
				b.WriteByte('\n')
			}
		}

		b.WriteByte('\n')
		b.WriteString(m.theme.Muted.Render("  " + m.tr.CalcTabHint))
		return m.theme.Modal.Width(m.boxWidth(92)).Render(strings.TrimRight(b.String(), "\n"))
	}

	b.WriteString(m.tr.CalcSimLabel)
	if len(m.simGrades) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.CalcSimEmpty))
		b.WriteByte('\n')
	} else {
		chips := make([]string, len(m.simGrades))
		for i, sg := range m.simGrades {
			if domain.NormalizeWeight(sg.Weight) != 1.0 {
				chips[i] = m.theme.SimBadge.Render(fmt.Sprintf("%d×%s", sg.Value, domain.FormatWeight(sg.Weight)))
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
		m.theme.QuarterBadge.Render("×"+wStr),
	)

	for _, sp := range specs {
		thr100 := m.diary.Settings.ThresholdHundredths(sp.target)
		b.WriteString(m.theme.GradeStyle(sp.target).Render(fmt.Sprintf(m.tr.CalcGoalFmt, sp.target, sp.threshold)))

		if sim.WeightedSum*100 >= thr100*sim.TotalWeight {
			margin := domain.SafetyMarginFor(sim.WeightedSum, sim.TotalWeight, thr100, sp.marginMark, w100)
			b.WriteString(m.theme.StatusOK.Render(m.tr.CalcReached))
			switch {
			case margin == 0:
				b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.CalcMarginZero, sp.marginMark, wStr)))
			case margin > 0:
				b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.CalcMarginAllow, margin, sp.marginMark, wStr)))
			}
			b.WriteByte('\n')
			continue
		}

		parts := make([]string, 0, len(sp.options))
		for _, g := range sp.options {
			n := domain.GradesNeededFor(sim.WeightedSum, sim.TotalWeight, thr100, g, w100)
			if n > 0 {
				parts = append(parts, fmt.Sprintf(m.tr.CalcNeedItemFmt, n, g))
			}
		}
		if len(parts) == 0 {
			b.WriteString(m.theme.StatusErr.Render(m.tr.CalcUnreachable))
			b.WriteByte('\n')
		} else {
			fmt.Fprintf(&b, m.tr.CalcNeedFmt, strings.Join(parts, m.tr.CalcOrWord), wStr)
		}
	}

	return m.theme.Modal.Width(m.boxWidth(92)).Render(strings.TrimRight(b.String(), "\n"))
}

func (m Model) renderSchedule() string {
	var b strings.Builder

	b.WriteString(m.tr.DayPrefix)
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Center, m.renderedScheduleDays()...))
	b.WriteString("  ")
	weekLabel := m.tr.WeekParityLabels[m.scheduleWeek]
	if m.isCompact() {
		weekLabel = m.tr.WeekParityShort[m.scheduleWeek]
	}
	b.WriteString(m.theme.SimBadge.Render(fmt.Sprintf(m.tr.WeekFilterFmt, weekLabel)))
	b.WriteString("\n\n")

	lessons := m.visibleLessons()

	if m.isCompact() {
		numW, timeW, subjW, roomW := 4, 8, 22, 10
		header := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(2).Render(""),
			lipgloss.NewStyle().Width(numW).Render(m.tr.ColNum),
			lipgloss.NewStyle().Width(timeW).Render(m.tr.ColTime),
			lipgloss.NewStyle().Width(subjW).Render(m.tr.ColSubject),
			lipgloss.NewStyle().Width(roomW).Render(m.tr.ColRoom),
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
			subjText := l.Subject
			if l.WeekParity != domain.WeekAll {
				subjText = fmt.Sprintf("%s [%s]", l.Subject, m.tr.WeekParityShort[l.WeekParity])
			}
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(numW, sel, nil).Render(fmt.Sprintf("%d.", i+1)),
				m.theme.Cell(timeW, sel, nil).Render(l.StartTime),
				m.theme.Cell(subjW, sel, nil).Render(truncate(subjText, subjW-2)),
				m.theme.Cell(roomW, sel, nil).Render(truncate(room, roomW-2)),
			)
			b.WriteString(row)
			b.WriteByte('\n')
		}
		return b.String()
	}

	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(5).Render(m.tr.ColNum),
		lipgloss.NewStyle().Width(10).Render(m.tr.ColTime),
		lipgloss.NewStyle().Width(8).Render(m.tr.ColWeek),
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
		weekText := "—"
		weekStyle := m.theme.Muted
		if l.WeekParity != domain.WeekAll {
			weekText = m.tr.WeekParityShort[l.WeekParity]
			weekStyle = m.theme.Soon
		}
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(5, sel, nil).Render(fmt.Sprintf("%d.", i+1)),
			m.theme.Cell(10, sel, nil).Render(l.StartTime),
			m.theme.Cell(8, sel, &weekStyle).Render(weekText),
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
	study := m.diary.StudyAnalytics(time.Now())

	notifyLabel := m.tr.NoWord
	if m.diary.Settings.NotificationsEnabled() && m.notifyFn != nil {
		notifyLabel = m.tr.YesWord
	}

	b.WriteString(m.theme.SectionTitle.Render(fmt.Sprintf(m.tr.SettingsTitleFmt, Version)))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, m.tr.SetOwner, m.diary.Owner)
	fmt.Fprintf(&b, m.tr.SetStorage, m.store.Path(), m.store.Kind())
	fmt.Fprintf(&b, m.tr.SetTheme, m.theme.Name)
	fmt.Fprintf(&b, m.tr.SetLanguage, m.tr.LangName)
	fmt.Fprintf(&b, m.tr.SetWeightProfile, m.tr.WeightProfileLabel(m.diary.Settings.WeightProfile))
	fmt.Fprintf(&b, m.tr.SetNotify, notifyLabel)
	fmt.Fprintf(&b, m.tr.SetThresh3, m.diary.Settings.Threshold3)
	fmt.Fprintf(&b, m.tr.SetThresh4, m.diary.Settings.Threshold4)
	fmt.Fprintf(&b, m.tr.SetThresh5, m.diary.Settings.Threshold5)
	fmt.Fprintf(&b, m.tr.SetUndoRedo, m.history.UndoLen(), m.history.RedoLen())
	fmt.Fprintf(&b, m.tr.SetSubjects, len(m.diary.UniqueSubjects()))
	fmt.Fprintf(&b, m.tr.SetNotes, len(m.diary.Notes))
	fmt.Fprintf(&b, m.tr.SetSnapshots, len(m.diary.QuarterSnapshots))
	fmt.Fprintf(&b, m.tr.SetStudyTotals, m.tr.FormatDuration(study.TotalMinutes), study.TotalCount)

	b.WriteString(m.theme.Muted.Render(m.tr.SettingsHint1))
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(m.tr.SettingsHint2))

	return m.theme.Box.Width(m.boxWidth(88)).Render(strings.TrimRight(b.String(), "\n"))
}
