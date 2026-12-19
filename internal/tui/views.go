package tui

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

func truncate(s string, maxRunes int) string {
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

func formatScenarioMix(sc domain.PeriodScenario, scale string) string {
	parts := make([]string, 0, 4)
	for i := 3; i >= 0; i-- {
		if sc.Counts[i] > 0 {
			parts = append(parts, fmt.Sprintf("%d×«%s»", sc.Counts[i], domain.FormatGradeValue(sc.Marks[i], scale)))
		}
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " + ")
}

func (m Model) renderDashboard() string {
	now := m.now()
	dash := m.cachedDashboard(now)
	scale := m.diary.Settings.GradingScale
	spec := m.diary.Settings.ScaleSpec()
	pMode := m.diary.Settings.PeriodMode
	totalW := m.boxWidth(104)
	innerW := max(20, totalW-6)

	var top strings.Builder
	top.WriteString(m.theme.SectionTitle.Render(truncate(fmt.Sprintf(m.tr.DashTitle, m.diary.Owner, m.diary.ActiveYear(), now.Format("2006-01-02")), innerW)))
	top.WriteString("\n\n")
	fmt.Fprintf(&top, m.tr.DashAvg, m.tr.PeriodLabel(m.periodFilter, pMode))
	top.WriteString(m.theme.TierStyle(dash.OverallTier).Render(domain.FormatAverage(dash.OverallAvg, scale)))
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

	// Live lesson / break banner.
	switch dash.LiveLesson.State {
	case domain.LiveLessonInClass:
		line := fmt.Sprintf(m.tr.LiveInClassDashFmt, dash.LiveLesson.CurrentLesson.Subject, dash.LiveLesson.CurrentEndTime, dash.LiveLesson.MinutesLeft)
		if dash.LiveLesson.NextLesson != nil {
			line += fmt.Sprintf(m.tr.LiveInClassNextSuffix, dash.LiveLesson.NextLesson.Subject, dash.LiveLesson.NextLesson.StartTime)
		}
		top.WriteByte('\n')
		top.WriteString(m.theme.StatusOK.Render("▶ " + truncate(line, max(16, innerW-2))))
	case domain.LiveLessonBreak:
		line := fmt.Sprintf(m.tr.LiveBreakDashFmt, dash.LiveLesson.MinutesLeft, dash.LiveLesson.NextLesson.Subject, dash.LiveLesson.NextLesson.StartTime)
		top.WriteByte('\n')
		top.WriteString(m.theme.Soon.Render("☕ " + truncate(line, max(16, innerW-2))))
	case domain.LiveLessonUpcoming:
		line := fmt.Sprintf(m.tr.LiveUpcomingDashFmt, dash.LiveLesson.MinutesLeft, dash.LiveLesson.NextLesson.Subject, dash.LiveLesson.NextLesson.StartTime)
		top.WriteByte('\n')
		top.WriteString(m.theme.Grade4.Render("⏰ " + truncate(line, max(16, innerW-2))))
	}

	// Left column: Grade distribution + Today's schedule + 30-day drift & conflicts.
	var left strings.Builder
	left.WriteString(m.theme.SectionTitle.Render(m.tr.DashDistribution))
	left.WriteByte('\n')
	if dash.TotalGrades == 0 {
		left.WriteString(m.theme.Muted.Render(m.tr.DashNoGradesYet))
		left.WriteByte('\n')
	} else {
		barLen := 16
		if m.isCompact() {
			barLen = 10
		}
		for _, bk := range dash.Buckets {
			pct := (bk.Count * 100) / dash.TotalGrades
			filled := (pct * barLen) / 100
			bar := strings.Repeat("█", filled) + strings.Repeat("░", barLen-filled)
			st := m.theme.TierStyle(bk.Tier)
			left.WriteString("  ")
			left.WriteString(st.Render(fmt.Sprintf("%-6s ", bk.Label)))
			left.WriteString(st.Render(bar))
			left.WriteString(m.theme.Muted.Render(fmt.Sprintf(" %2d (%2d%%)", bk.Count, pct)))
			left.WriteByte('\n')
		}
	}
	left.WriteByte('\n')

	if dash.DayIndex >= 0 {
		left.WriteString(m.theme.SectionTitle.Render(truncate(fmt.Sprintf(
			m.tr.DashSchedule,
			m.tr.Weekdays[dash.DayIndex],
			m.tr.WeekParityShort[dash.WeekParity],
		), innerW)))
	} else {
		left.WriteString(m.theme.SectionTitle.Render(truncate(m.tr.DashScheduleSun, innerW)))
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
			if dash.LiveLesson.State == domain.LiveLessonInClass && dash.LiveLesson.CurrentLesson != nil && dash.LiveLesson.CurrentLesson.ID == l.ID {
				marker = "▶ "
				st = m.theme.StatusOK
				nextHighlighted = true
			} else if !nextHighlighted && l.StartTime >= curTime {
				marker = "▸ "
				st = m.theme.Soon
				nextHighlighted = true
			}
			room := l.Room
			if room == "" {
				room = "—"
			}
			timeStr := l.StartTime
			if !m.isCompact() {
				if endStr := m.diary.LessonEndTime(l.StartTime); endStr != "" {
					timeStr = fmt.Sprintf("%s–%s", l.StartTime, endStr)
				}
			}
			line := fmt.Sprintf("%s%d. %s %-14s %s %s", marker, i+1, timeStr, truncate(l.Subject, 13), m.tr.RoomShort, room)
			left.WriteString(st.Render(truncate(line, innerW)))
			left.WriteByte('\n')
		}
	}
	left.WriteByte('\n')

	left.WriteString(m.theme.SectionTitle.Render(truncate(m.tr.DashDriftSec, innerW)))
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
			if st.HasDrift && st.Drift30d <= -spec.DriftThreshold {
				tags = append(tags, m.theme.StatusErr.Render(fmt.Sprintf("%+.2f", st.Drift30d)))
			}
			if len(st.Anomalies) > 0 {
				w := st.Anomalies[0]
				tags = append(tags, m.theme.Soon.Render(fmt.Sprintf("«%s»×%s (%.2f)", domain.FormatGradeValue(w.Value, scale), domain.FormatWeight(w.Weight), w.Impact)))
			}
			left.WriteString(strings.Join(tags, " • "))
			left.WriteByte('\n')
		}
	}

	if len(dash.Conflicts) > 0 {
		left.WriteByte('\n')
		left.WriteString(m.theme.Urgent.Render(truncate(m.tr.DashConflictsSec, innerW)))
		left.WriteByte('\n')
		limit := min(2, len(dash.Conflicts))
		for i := range limit {
			c := dash.Conflicts[i]
			line := "  ⚠ " + fmt.Sprintf(m.tr.ConflictLineFmt, m.tr.ShortWeekdays[c.Day], c.StartTime, c.LessonA.Subject, c.LessonB.Subject)
			left.WriteString(m.theme.Urgent.Render(truncate(line, innerW)))
			left.WriteByte('\n')
		}
	}

	// Right column: Smart Priority Queue ("Do Next") + Upcoming Exams + Overloads + Focus Subjects.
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

	right.WriteString(m.theme.SectionTitle.Render(truncate(m.tr.DashExams, innerW)))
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

	if len(dash.Overloads) > 0 {
		right.WriteByte('\n')
		right.WriteString(m.theme.Soon.Render(truncate(m.tr.DashOverloadsSec, innerW)))
		right.WriteByte('\n')
		limit := min(2, len(dash.Overloads))
		for i := range limit {
			ov := dash.Overloads[i]
			line := "  ⚠ " + fmt.Sprintf(m.tr.OverloadLineFmt, ov.Date, ov.Exams, ov.Homeworks)
			right.WriteString(m.theme.Urgent.Render(truncate(line, innerW)))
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
		topMarkLbl := domain.FormatGradeValue(spec.QuickMarks[3], scale)
		for _, st := range dash.RiskSubjects {
			right.WriteString("  • ")
			right.WriteString(m.theme.RowNormal.Render(fmt.Sprintf("%-15s", truncate(st.Subject, 14))))
			right.WriteByte(' ')
			right.WriteString(m.theme.TierStyle(st.Tier).Render(fmt.Sprintf("%s («%s»)", domain.FormatAverage(st.Average, scale), domain.FormatGradeValue(st.PeriodGrade, scale))))
			right.WriteString("  ")
			switch {
			case st.PersonalGoal >= spec.MinGoal && st.PeriodGrade < st.PersonalGoal:
				goalThr100 := st.PersonalGoal * 100
				if scale == domain.Scale5 || scale == domain.ScaleGPA4 {
					tierIdx := domain.ScaleTierForValue(st.PersonalGoal, m.diary.Settings)
					if tierIdx >= 1 && tierIdx <= 3 {
						goalThr100 = m.diary.Settings.ThresholdHundredths(tierIdx)
					}
				}
				if need := domain.GradesNeededFor(st.WeightedSum, st.TotalWeight, goalThr100, spec.QuickMarks[3], 100); need > 0 {
					right.WriteString(m.theme.Soon.Render(fmt.Sprintf(m.tr.GoalMissFmt, domain.FormatGradeValue(st.PersonalGoal, scale), need, topMarkLbl)))
				}
			case st.Tier <= 1 && len(st.Targets) > 1 && st.Targets[1].NeedCounts[0] > 0:
				right.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ToTargetFmt, domain.FormatGradeValue(st.Targets[1].TargetGrade, scale), st.Targets[1].NeedCounts[0], topMarkLbl)))
			case st.Tier == 2 && len(st.Targets) > 2 && st.Targets[2].NeedCounts[0] > 0:
				right.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ToTargetFmt, domain.FormatGradeValue(st.Targets[2].TargetGrade, scale), st.Targets[2].NeedCounts[0], topMarkLbl)))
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
	scale := m.diary.Settings.GradingScale
	valLabel = domain.FormatGradeValue(g.Value, scale)
	if domain.NormalizeWeight(g.Weight) != 1.0 {
		valLabel = fmt.Sprintf("%s (×%s)", valLabel, domain.FormatWeight(g.Weight))
	}

	var prefixTags []string
	if g.Draft {
		prefixTags = append(prefixTags, "[~]")
	}
	if g.Category != "" {
		if shortCat := m.tr.FormatGradeCategoryShort(g.Category); shortCat != "" {
			prefixTags = append(prefixTags, "["+shortCat+"]")
		}
	}
	comment = g.Comment
	if len(prefixTags) > 0 {
		tagStr := strings.Join(prefixTags, " ")
		if comment == "" {
			comment = tagStr
		} else {
			comment = tagStr + " " + comment
		}
	}

	valStyle = m.theme.GradeStyle(g.Value, m.diary.Settings)
	if g.Draft && !sel {
		st := m.theme.Muted
		textAccent = &st
		valStyle = m.theme.Soon
	}
	return valLabel, comment, valStyle, textAccent
}

func (m Model) gradesColWidths() (compact bool, dateW, pW, subjW, gradeW, commW int) {
	if !m.isCompact() {
		return false, 11, 5, 20, 13, 35
	}
	avail := m.availableContentWidth()
	if avail >= 56 {
		return true, 11, 0, 16, 12, max(10, min(22, avail-41))
	}
	return true, 11, 0, 12, 9, max(8, avail-34)
}

func (m Model) gradesTableHeader() string {
	compact, dateW, pW, subjW, gradeW, commW := m.gradesColWidths()
	if compact {
		header := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(2).Render(""),
			lipgloss.NewStyle().Width(dateW).Render(truncate(m.tr.ColDate, dateW-1)),
			lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.ColSubject, subjW-1)),
			lipgloss.NewStyle().Width(gradeW).Render(truncate(m.tr.ColGrade, gradeW-1)),
			lipgloss.NewStyle().Width(commW).Render(truncate(m.tr.ColComment, commW-1)),
		)
		return m.theme.TableHeader.Render(header)
	}
	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(dateW).Render(m.tr.ColDate),
		lipgloss.NewStyle().Width(pW).Render(m.tr.ColPeriod),
		lipgloss.NewStyle().Width(subjW).Render(m.tr.ColSubject),
		lipgloss.NewStyle().Width(gradeW).Render(m.tr.ColGrade),
		lipgloss.NewStyle().Width(commW).Render(m.tr.ColComment),
	)
	return m.theme.TableHeader.Render(header)
}

func (m Model) renderGrades() string {
	var b strings.Builder
	entries := m.visibleGrades()
	pMode := m.diary.Settings.PeriodMode
	compact, dateW, pW, subjW, gradeW, commW := m.gradesColWidths()
	maxLine := m.availableContentWidth()

	note := fmt.Sprintf(m.tr.SortPrefix, m.tr.SortLabels[m.sortMode], m.draftsStateLabel())
	b.WriteString(m.theme.Muted.Render(truncate(note, maxLine)))
	b.WriteString("\n\n")

	b.WriteString(m.gradesTableHeader())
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
		if compact {
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, textAccent).Render(prefix),
				m.theme.Cell(dateW, sel, textAccent).Render(e.Date().Format("2006-01-02")),
				m.theme.Cell(subjW, sel, textAccent).Render(truncate(e.Subject(), max(4, subjW-2))),
				m.theme.Cell(gradeW, sel, &gStyle).Render(truncate(valLabel, max(3, gradeW-1))),
				m.theme.Cell(commW, sel, textAccent).Render(truncate(comment, max(4, commW-2))),
			)
			b.WriteString(row)
			b.WriteByte('\n')
			continue
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, textAccent).Render(prefix),
			m.theme.Cell(dateW, sel, textAccent).Render(e.Date().Format("2006-01-02")),
			m.theme.Cell(pW, sel, textAccent).Render(m.tr.PeriodShort(e.Period(), pMode)),
			m.theme.Cell(subjW, sel, textAccent).Render(truncate(e.Subject(), subjW-2)),
			m.theme.Cell(gradeW, sel, &gStyle).Render(truncate(valLabel, gradeW-1)),
			m.theme.Cell(commW, sel, textAccent).Render(truncate(comment, commW-2)),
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

func (m Model) homeworkColWidths() (statusW, dueW, subjW, taskW int) {
	if !m.isCompact() {
		return 9, 15, 19, 46
	}
	avail := m.availableContentWidth()
	if avail >= 56 {
		return 7, 12, 14, max(12, min(32, avail-35))
	}
	return 6, 11, 11, max(10, avail-30)
}

func (m Model) homeworkTableHeader() string {
	statusW, dueW, subjW, taskW := m.homeworkColWidths()
	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(statusW).Render(truncate(m.tr.ColStatus, statusW-1)),
		lipgloss.NewStyle().Width(dueW).Render(truncate(m.tr.ColDue, dueW-1)),
		lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.ColSubject, subjW-1)),
		lipgloss.NewStyle().Width(taskW).Render(truncate(m.tr.ColTask, taskW-1)),
	)
	return m.theme.TableHeader.Render(header)
}

func (m Model) renderHomework() string {
	var b strings.Builder
	now := m.now()
	hws := m.visibleHomeworks(now)
	statusW, dueW, subjW, taskW := m.homeworkColWidths()
	maxLine := m.availableContentWidth()

	filterNote := m.tr.HWAllNote
	if m.hideDoneHW {
		filterNote = m.tr.HWHiddenNote
	}
	b.WriteString(m.theme.Muted.Render(truncate(filterNote, maxLine)))
	b.WriteString("\n\n")

	b.WriteString(m.homeworkTableHeader())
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
		if doneSub, totalSub := h.SubtaskProgress(); totalSub > 0 {
			taskDesc = fmt.Sprintf("%s [%d/%d]", taskDesc, doneSub, totalSub)
		}
		if recTag := m.tr.RecurrenceShort(h.Recurrence); recTag != "" {
			taskDesc = fmt.Sprintf("%s %s", taskDesc, recTag)
		}
		if mins := m.diary.StudyMinutesForTarget(domain.TargetKindHW, h.ID); mins > 0 {
			taskDesc = fmt.Sprintf("%s [⏱ %s]", taskDesc, m.tr.FormatDuration(mins))
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, textAccent).Render(prefix),
			m.theme.Cell(statusW, sel, statusStyle).Render(truncate(statusMark, max(3, statusW-1))),
			m.theme.Cell(dueW, sel, &dueStyle).Render(truncate(dueText, max(4, dueW-1))),
			m.theme.Cell(subjW, sel, textAccent).Render(truncate(h.Subject, max(4, subjW-2))),
			m.theme.Cell(taskW, sel, textAccent).Render(truncate(taskDesc, max(4, taskW-2))),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}
	return b.String()
}

func (m Model) examsColWidths() (compact bool, readyW, leftW, dateW, kindW, subjW, descW int) {
	if !m.isCompact() {
		return false, 6, 15, 11, 13, 17, 32
	}
	avail := m.availableContentWidth()
	if avail >= 56 {
		return true, 5, 12, 0, 0, 14, max(12, min(28, avail-33))
	}
	return true, 5, 10, 0, 0, 11, max(10, avail-28)
}

func (m Model) examsTableHeader() string {
	compact, readyW, leftW, dateW, kindW, subjW, descW := m.examsColWidths()
	if compact {
		header := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(2).Render(""),
			lipgloss.NewStyle().Width(readyW).Render(truncate(m.tr.ColReady, readyW-1)),
			lipgloss.NewStyle().Width(leftW).Render(truncate(m.tr.ColLeft, leftW-1)),
			lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.ColSubject, subjW-1)),
			lipgloss.NewStyle().Width(descW).Render(truncate(m.tr.ColTitleNotes, descW-1)),
		)
		return m.theme.TableHeader.Render(header)
	}
	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(readyW).Render(m.tr.ColReady),
		lipgloss.NewStyle().Width(leftW).Render(m.tr.ColLeft),
		lipgloss.NewStyle().Width(dateW).Render(m.tr.ColDate),
		lipgloss.NewStyle().Width(kindW).Render(m.tr.ColType),
		lipgloss.NewStyle().Width(subjW).Render(m.tr.ColSubject),
		lipgloss.NewStyle().Width(descW).Render(m.tr.ColTitleNotes),
	)
	return m.theme.TableHeader.Render(header)
}

func (m Model) renderExams() string {
	var b strings.Builder
	now := m.now()
	exams := m.visibleExams(now)
	compact, readyW, leftW, dateW, kindW, subjW, descW := m.examsColWidths()
	maxLine := m.availableContentWidth()

	filterNote := m.tr.ExamsUpNote
	if !m.hidePastExams {
		filterNote = m.tr.ExamsAllNote
	}
	b.WriteString(m.theme.Muted.Render(truncate(filterNote, maxLine)))
	b.WriteString("\n\n")

	b.WriteString(m.examsTableHeader())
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
		if !compact && ex.Notes != "" {
			desc = fmt.Sprintf("%s (%s)", ex.Title, ex.Notes)
		}
		if mins := m.diary.StudyMinutesForTarget(domain.TargetKindExam, ex.ID); mins > 0 {
			desc = fmt.Sprintf("%s [⏱ %s]", desc, m.tr.FormatDuration(mins))
		}

		if compact {
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, textAccent).Render(prefix),
				m.theme.Cell(readyW, sel, prepStyle).Render(prepMark),
				m.theme.Cell(leftW, sel, &cdStyle).Render(truncate(cdText, max(4, leftW-1))),
				m.theme.Cell(subjW, sel, textAccent).Render(truncate(ex.Subject, max(4, subjW-2))),
				m.theme.Cell(descW, sel, textAccent).Render(truncate(desc, max(4, descW-2))),
			)
			b.WriteString(row)
			b.WriteByte('\n')
			continue
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, textAccent).Render(prefix),
			m.theme.Cell(readyW, sel, prepStyle).Render(prepMark),
			m.theme.Cell(leftW, sel, &cdStyle).Render(cdText),
			m.theme.Cell(dateW, sel, textAccent).Render(ex.Date),
			m.theme.Cell(kindW, sel, textAccent).Render(truncate(ex.Kind, kindW-2)),
			m.theme.Cell(subjW, sel, textAccent).Render(truncate(ex.Subject, subjW-2)),
			m.theme.Cell(descW, sel, textAccent).Render(truncate(desc, descW-2)),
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
	if req.NeedCounts[0] > 0 {
		return fmt.Sprintf("+%d×«%s»", req.NeedCounts[0], domain.FormatGradeValue(req.NeedMarks[0], m.diary.Settings.GradingScale)), nil
	}
	st := m.theme.Muted
	return "—", &st
}

func (m Model) statsColWidths() (compact bool, subjW, avgW, finalW, driftW, toTopW, trendW int) {
	if !m.isCompact() {
		return false, 17, 7, 7, 7, 10, 10
	}
	if m.availableContentWidth() >= 59 {
		return true, 16, 7, 6, 7, 10, 10
	}
	return true, 12, 6, 5, 6, 8, 7
}

func (m Model) statsTableHeader() string {
	compact, subjW, avgW, finalW, driftW, toTopW, trendW := m.statsColWidths()
	t := m.diary.Settings.Thresholds
	if compact {
		header := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(2).Render(""),
			lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.ColSubject, subjW-1)),
			lipgloss.NewStyle().Width(avgW).Render(truncate(m.tr.ColAvg, avgW-1)),
			lipgloss.NewStyle().Width(finalW).Render(truncate(m.tr.ColFinal, finalW-1)),
			lipgloss.NewStyle().Width(driftW).Render(truncate(m.tr.ColDrift, driftW-1)),
			lipgloss.NewStyle().Width(toTopW).Render(truncate(fmt.Sprintf(m.tr.ColToFmt, t[2]), toTopW-1)),
			lipgloss.NewStyle().Width(trendW).Render(truncate(m.tr.ColTrend, trendW-1)),
		)
		return m.theme.TableHeader.Render(header)
	}
	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(subjW).Render(m.tr.ColSubject),
		lipgloss.NewStyle().Width(avgW).Render(m.tr.ColAvg),
		lipgloss.NewStyle().Width(finalW).Render(m.tr.ColFinal),
		lipgloss.NewStyle().Width(driftW).Render(m.tr.ColDrift),
		lipgloss.NewStyle().Width(10).Render(truncate(fmt.Sprintf(m.tr.ColToFmt, t[0]), 9)),
		lipgloss.NewStyle().Width(10).Render(truncate(fmt.Sprintf(m.tr.ColToFmt, t[1]), 9)),
		lipgloss.NewStyle().Width(toTopW).Render(truncate(fmt.Sprintf(m.tr.ColToFmt, t[2]), toTopW-1)),
		lipgloss.NewStyle().Width(trendW).Render(m.tr.ColTrend),
		lipgloss.NewStyle().Width(14).Render(m.tr.ColProgress),
	)
	return m.theme.TableHeader.Render(header)
}

func (m Model) renderStats() string {
	if m.statsMatrix {
		return m.renderStatsMatrix()
	}

	var b strings.Builder
	now := m.now()
	scale := m.diary.Settings.GradingScale
	spec := m.diary.Settings.ScaleSpec()
	pMode := m.diary.Settings.PeriodMode
	stats := m.visibleSubjectStats(now)
	compact, subjW, avgW, finalW, driftW, toTopW, trendW := m.statsColWidths()
	maxLine := m.availableContentWidth()

	totalGrades := 0
	for _, s := range stats {
		totalGrades += s.Count
	}

	summary := fmt.Sprintf(
		m.tr.StatsSummaryFmt,
		m.tr.PeriodLabel(m.periodFilter, pMode), totalGrades,
		domain.FormatAverage(m.cachedOverallAverage(), scale),
		m.draftsStateLabel(),
	)
	b.WriteString(lipgloss.NewStyle().Bold(true).Render(truncate(summary, maxLine)))
	b.WriteString("\n\n")

	if len(stats) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.NoStats))
		return b.String()
	}

	b.WriteString(m.statsTableHeader())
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
			if s.Drift30d >= spec.DriftThreshold {
				driftStyle = m.theme.StatusOK
			} else if s.Drift30d <= -spec.DriftThreshold {
				driftStyle = m.theme.StatusErr
			}
		case len(s.Anomalies) > 0:
			driftText = "!"
			driftStyle = m.theme.Urgent
		}

		tierStyle := m.theme.TierStyle(s.Tier)
		finalMark := fmt.Sprintf("«%s»", domain.FormatGradeValue(s.PeriodGrade, scale))
		tTopText, tTopStyle := m.formatCompactTarget(s.Targets[2])

		if compact {
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(subjW, sel, nil).Render(truncate(s.Subject, max(4, subjW-2))),
				m.theme.Cell(avgW, sel, nil).Render(truncate(domain.FormatAverage(s.Average, scale), avgW-1)),
				m.theme.Cell(finalW, sel, &tierStyle).Render(truncate(finalMark, finalW)),
				m.theme.Cell(driftW, sel, &driftStyle).Render(truncate(driftText, max(3, driftW-1))),
				m.theme.Cell(toTopW, sel, tTopStyle).Render(truncate(tTopText, max(4, toTopW-1))),
				m.theme.Cell(trendW, sel, &tierStyle).Render(truncate(Sparkline(s.Trend, scale), max(4, trendW-1))),
			)
			b.WriteString(row)
			b.WriteByte('\n')
			continue
		}

		filled := int(domain.ScaleNormRatio(s.Average, scale) * 12)
		filled = max(0, min(12, filled))
		bar := strings.Repeat("█", filled) + strings.Repeat("░", 12-filled)
		t1Text, t1Style := m.formatCompactTarget(s.Targets[0])
		t2Text, t2Style := m.formatCompactTarget(s.Targets[1])

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(subjW, sel, nil).Render(truncate(s.Subject, subjW-2)),
			m.theme.Cell(avgW, sel, nil).Render(truncate(domain.FormatAverage(s.Average, scale), avgW-1)),
			m.theme.Cell(finalW, sel, &tierStyle).Render(truncate(finalMark, finalW)),
			m.theme.Cell(driftW, sel, &driftStyle).Render(driftText),
			m.theme.Cell(10, sel, t1Style).Render(truncate(t1Text, 9)),
			m.theme.Cell(10, sel, t2Style).Render(truncate(t2Text, 9)),
			m.theme.Cell(toTopW, sel, tTopStyle).Render(truncate(tTopText, toTopW-1)),
			m.theme.Cell(trendW, sel, &tierStyle).Render(Sparkline(s.Trend, scale)),
			m.theme.Cell(14, sel, &tierStyle).Render(bar),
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
			if note.TargetGrade >= spec.MinGoal {
				goalLbl := domain.FormatGradeValue(note.TargetGrade, scale)
				if selectedStat.PeriodGrade >= note.TargetGrade {
					parts = append(parts, fmt.Sprintf(m.tr.GoalMetTag, goalLbl))
				} else {
					goalThr100 := note.TargetGrade * 100
					if scale == domain.Scale5 || scale == domain.ScaleGPA4 {
						tierIdx := domain.ScaleTierForValue(note.TargetGrade, m.diary.Settings)
						if tierIdx >= 1 && tierIdx <= 3 {
							goalThr100 = m.diary.Settings.ThresholdHundredths(tierIdx)
						}
					}
					if need := domain.GradesNeededFor(selectedStat.WeightedSum, selectedStat.TotalWeight, goalThr100, spec.QuickMarks[3], 100); need > 0 {
						parts = append(parts, fmt.Sprintf(m.tr.GoalMissFmt, goalLbl, need, domain.FormatGradeValue(spec.QuickMarks[3], scale)))
					} else {
						parts = append(parts, fmt.Sprintf("%s «%s»: %s", m.tr.ColTarget, goalLbl, m.tr.CalcUnreachable))
					}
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
			analyticsParts = append(analyticsParts, fmt.Sprintf(m.tr.WeightProfileFmt,
				selectedStat.Drift30d,
				domain.FormatAverage(selectedStat.Recent30dAvg, scale),
				domain.FormatAverage(selectedStat.PriorAvg, scale),
			))
		}
		if len(selectedStat.Anomalies) > 0 {
			w := selectedStat.Anomalies[0]
			analyticsParts = append(analyticsParts, fmt.Sprintf(m.tr.AnomalyTagFmt,
				len(selectedStat.Anomalies),
				domain.FormatGradeValue(w.Value, scale),
				domain.FormatWeight(w.Weight),
				w.Date, w.Impact,
			))
		}
		analyticsStyle := m.theme.Muted
		if (selectedStat.HasDrift && selectedStat.Drift30d <= -spec.DriftThreshold) || len(selectedStat.Anomalies) > 0 {
			analyticsStyle = m.theme.Soon
		}
		b.WriteString(analyticsStyle.Render(truncate(strings.Join(analyticsParts, " • "), maxLine)))
		b.WriteByte('\n')

		if cats := m.cachedCategoryStats(selectedSubj); len(cats) > 0 {
			catParts := make([]string, 0, len(cats))
			for _, c := range cats {
				catParts = append(catParts, fmt.Sprintf("%s %s (%d)", m.tr.FormatGradeCategoryShort(c.Category), domain.FormatAverage(c.Average, scale), c.Count))
			}
			b.WriteString(m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.CatBreakdownLineFmt, selectedSubj, strings.Join(catParts, " • ")), maxLine)))
			b.WriteByte('\n')
		}
	}

	b.WriteByte('\n')
	b.WriteString(m.renderWeeklyChart(selectedSubj))
	b.WriteByte('\n')

	return b.String()
}

func (m Model) statsMatrixColWidths() (compact bool, subjW, pW, yrW, annW, goalW int) {
	if !m.isCompact() {
		return false, 20, 13, 9, 8, 9
	}
	if m.availableContentWidth() >= 61 {
		return true, 15, 6, 7, 6, 7
	}
	return true, 11, 5, 6, 5, 0
}

func (m Model) statsMatrixTableHeader() string {
	_, subjW, pW, yrW, annW, goalW := m.statsMatrixColWidths()
	pCount := m.diary.Settings.PeriodCount()
	pMode := m.diary.Settings.PeriodMode
	cols := []string{
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.ColSubject, subjW-1)),
	}
	for i := range pCount {
		cols = append(cols, lipgloss.NewStyle().Width(pW).Render(m.tr.PeriodShort(i+1, pMode)))
	}
	cols = append(cols,
		lipgloss.NewStyle().Width(yrW).Render(truncate(m.tr.ColYearAvg, yrW-1)),
		lipgloss.NewStyle().Width(annW).Render(truncate(m.tr.ColAnnual, annW-1)),
	)
	if goalW > 0 {
		cols = append(cols, lipgloss.NewStyle().Width(goalW).Render(truncate(m.tr.ColTarget, goalW-1)))
	}
	return m.theme.TableHeader.Render(lipgloss.JoinHorizontal(lipgloss.Top, cols...))
}

func (m Model) renderStatsMatrix() string {
	var b strings.Builder
	scale := m.diary.Settings.GradingScale
	spec := m.diary.Settings.ScaleSpec()
	pCount := m.diary.Settings.PeriodCount()
	pMode := m.diary.Settings.PeriodMode
	rows := m.visibleAnnualMatrix()
	compact, subjW, pW, yrW, annW, goalW := m.statsMatrixColWidths()
	maxLine := m.availableContentWidth()

	annualSum, annualCnt := 0, 0
	for _, r := range rows {
		if r.FilledCount > 0 {
			annualSum += r.AnnualGrade
			annualCnt++
		}
	}
	annualGPA := 0.0
	if annualCnt > 0 {
		annualGPA = float64(annualSum) / float64(annualCnt)
	}

	summary := fmt.Sprintf(
		m.tr.MatrixHeaderFmt,
		m.tr.PeriodModeLabel(pMode),
		len(rows),
		domain.FormatAverage(annualGPA, scale),
		m.draftsStateLabel(),
	)
	b.WriteString(lipgloss.NewStyle().Bold(true).Render(truncate(summary, maxLine)))
	b.WriteString("\n\n")

	if len(rows) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.NoStats))
		return b.String()
	}

	b.WriteString(m.statsMatrixTableHeader())
	b.WriteByte('\n')

	start, end := visibleWindow(len(rows), m.statCursor, m.statsMaxRows())
	for i := start; i < end; i++ {
		r := rows[i]
		sel := i == m.statCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}

		cols := make([]string, 0, pCount+5)
		cols = append(cols,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(subjW, sel, nil).Render(truncate(r.Subject, max(4, subjW-2))),
		)
		for pi := range pCount {
			c := r.Periods[pi]
			if !c.HasData && !c.Frozen {
				st := m.theme.Muted
				cols = append(cols, m.theme.Cell(pW, sel, &st).Render("—"))
				continue
			}
			st := m.theme.TierStyle(c.Tier)
			lock := ""
			if c.Frozen {
				lock = "*"
			}
			mark := domain.FormatGradeValue(c.PeriodGrade, scale)
			valText := fmt.Sprintf("%s%s (%s)", mark, lock, domain.FormatAverage(c.Average, scale))
			if compact {
				valText = fmt.Sprintf("«%s»%s", mark, lock)
			}
			cols = append(cols, m.theme.Cell(pW, sel, &st).Render(truncate(valText, max(4, pW-1))))
		}

		annStyle := m.theme.TierStyle(r.AnnualTier)
		cols = append(cols,
			m.theme.Cell(yrW, sel, nil).Render(truncate(domain.FormatAverage(r.YearWeighted, scale), yrW-1)),
			m.theme.Cell(annW, sel, &annStyle).Render(truncate(fmt.Sprintf("«%s»", domain.FormatGradeValue(r.AnnualGrade, scale)), annW)),
		)
		if goalW > 0 {
			goalText := "—"
			goalAccent := m.theme.Muted
			if r.PersonalGoal >= spec.MinGoal {
				gLbl := domain.FormatGradeValue(r.PersonalGoal, scale)
				if r.AnnualGrade >= r.PersonalGoal {
					goalText = fmt.Sprintf("★«%s»", gLbl)
					goalAccent = m.theme.StatusOK
				} else {
					goalText = fmt.Sprintf("→«%s»", gLbl)
					goalAccent = m.theme.Soon
				}
			}
			cols = append(cols, m.theme.Cell(goalW, sel, &goalAccent).Render(truncate(goalText, goalW-1)))
		}

		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, cols...))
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
	now := m.now()
	stats := m.calcSubjectStats(now)
	if len(stats) == 0 {
		return ""
	}
	idx := m.calcCursor
	if idx < 0 || idx >= len(stats) {
		idx = 0
	}
	base := stats[idx]
	scale := m.diary.Settings.GradingScale
	spec := m.diary.Settings.ScaleSpec()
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
		m.theme.SectionTitle.Render(truncate(title, max(18, m.boxWidth(92)-30))),
		"  ",
		modeWhatIf,
		" ",
		modeScen,
	))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, m.tr.CalcActualFmt,
		m.theme.TierStyle(base.Tier).Render(fmt.Sprintf("%s → «%s»", domain.FormatAverage(base.Average, scale), domain.FormatGradeValue(base.PeriodGrade, scale))),
		float64(base.WeightedSum)/100.0, float64(base.TotalWeight)/100.0, base.Count,
		m.theme.TierStyle(base.Tier).Render(Sparkline(base.Trend, scale)),
	)

	type rowSpec struct {
		tier       int
		target     int
		threshold  float64
		options    []int
		marginMark int
	}
	specs := []rowSpec{
		{
			tier:       1,
			target:     spec.TargetMarks[0],
			threshold:  m.diary.Settings.Thresholds[0],
			options:    []int{spec.QuickMarks[3], spec.QuickMarks[2], spec.QuickMarks[1]},
			marginMark: spec.MarginMarks[0],
		},
		{
			tier:       2,
			target:     spec.TargetMarks[1],
			threshold:  m.diary.Settings.Thresholds[1],
			options:    []int{spec.QuickMarks[3], spec.QuickMarks[2]},
			marginMark: spec.MarginMarks[1],
		},
		{
			tier:       3,
			target:     spec.TargetMarks[2],
			threshold:  m.diary.Settings.Thresholds[2],
			options:    []int{spec.QuickMarks[3]},
			marginMark: spec.MarginMarks[2],
		},
	}

	if m.calcScenarios {
		fmt.Fprintf(&b, m.tr.ScenHeaderFmt,
			m.theme.QuarterBadge.Render(strconv.Itoa(m.calcRemaining)),
			wStr,
		)

		for _, sp := range specs {
			rep := domain.SolvePeriodScenarios(base.WeightedSum, base.TotalWeight, sp.tier, m.diary.Settings, m.calcRemaining, w)
			b.WriteString(m.theme.TierStyle(sp.tier).Render(fmt.Sprintf(m.tr.CalcGoalFmt, domain.FormatGradeValue(sp.target, scale), sp.threshold)))

			switch {
			case !rep.Reachable:
				b.WriteString(m.theme.StatusErr.Render(fmt.Sprintf(m.tr.ScenUnreachableFmt, rep.RemainingLessons, domain.FormatAverage(rep.MaxPossibleAvg, scale))))
			case len(rep.Scenarios) == 0:
				b.WriteString(m.theme.Muted.Render(m.tr.ScenNoMixes))
				b.WriteByte('\n')
			case rep.AlreadyReached:
				first := rep.Scenarios[0]
				b.WriteString(m.theme.StatusOK.Render(fmt.Sprintf(m.tr.ScenAlreadyNote, formatScenarioMix(first, scale), domain.FormatAverage(first.FinalAvg, scale))))
			default:
				limit := min(3, len(rep.Scenarios))
				combos := make([]string, 0, limit)
				for i := range limit {
					sc := rep.Scenarios[i]
					combos = append(combos, fmt.Sprintf("%s (→ %s)", formatScenarioMix(sc, scale), domain.FormatAverage(sc.FinalAvg, scale)))
				}
				b.WriteString(m.theme.RowNormal.Render(strings.Join(combos, m.tr.CalcOrWord)))
				b.WriteByte('\n')
			}
		}

		b.WriteByte('\n')
		b.WriteString(m.theme.Muted.Render("  " + m.tr.CalcTabHint))
		return m.theme.Modal.Width(m.boxWidth(92)).Render(strings.TrimRight(b.String(), "\n"))
	}

	quickHint := fmt.Sprintf(
		m.tr.CalcSimHintFmt,
		domain.FormatGradeValue(spec.QuickMarks[0], scale),
		domain.FormatGradeValue(spec.QuickMarks[1], scale),
		domain.FormatGradeValue(spec.QuickMarks[2], scale),
		domain.FormatGradeValue(spec.QuickMarks[3], scale),
	)

	b.WriteString(m.tr.CalcSimLabel)
	if len(m.simGrades) == 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.CalcSimEmpty, quickHint)))
		b.WriteByte('\n')
	} else {
		chips := make([]string, len(m.simGrades))
		for i, sg := range m.simGrades {
			lbl := domain.FormatGradeValue(sg.Value, scale)
			if domain.NormalizeWeight(sg.Weight) != 1.0 {
				chips[i] = m.theme.SimBadge.Render(fmt.Sprintf("%s×%s", lbl, domain.FormatWeight(sg.Weight)))
			} else {
				chips[i] = m.theme.SimBadge.Render(lbl)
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
			m.theme.TierStyle(sim.Tier).Render(fmt.Sprintf("%s → «%s»", domain.FormatAverage(sim.Average, scale), domain.FormatGradeValue(sim.PeriodGrade, scale))),
			sign, delta,
			m.theme.TierStyle(sim.Tier).Render(Sparkline(sim.Trend, scale)),
		)
	}

	fmt.Fprintf(&b, m.tr.CalcWeightFmt, m.theme.QuarterBadge.Render("×"+wStr))

	for _, sp := range specs {
		thr100 := m.diary.Settings.ThresholdHundredths(sp.tier)
		b.WriteString(m.theme.TierStyle(sp.tier).Render(fmt.Sprintf(m.tr.CalcGoalFmt, domain.FormatGradeValue(sp.target, scale), sp.threshold)))

		if sim.WeightedSum*100 >= thr100*sim.TotalWeight {
			margin := domain.SafetyMarginFor(sim.WeightedSum, sim.TotalWeight, thr100, sp.marginMark, w100)
			marginLbl := domain.FormatGradeValue(sp.marginMark, scale)
			b.WriteString(m.theme.StatusOK.Render(m.tr.CalcReached))
			switch {
			case margin == 0:
				b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.CalcMarginZero, marginLbl, wStr)))
			case margin > 0:
				b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.CalcMarginAllow, margin, marginLbl, wStr)))
			}
			b.WriteByte('\n')
			continue
		}

		parts := make([]string, 0, len(sp.options))
		for _, g := range sp.options {
			n := domain.GradesNeededFor(sim.WeightedSum, sim.TotalWeight, thr100, g, w100)
			if n > 0 {
				parts = append(parts, fmt.Sprintf(m.tr.CalcNeedItemFmt, n, domain.FormatGradeValue(g, scale)))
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

func (m Model) scheduleColWidths() (compact bool, numW, timeW, weekW, subjW, roomW int) {
	if !m.isCompact() {
		return false, 5, 13, 8, 28, 12
	}
	avail := m.availableContentWidth()
	return true, 4, 7, 0, max(14, min(24, avail-21)), 8
}

func (m Model) scheduleTableHeader() string {
	compact, numW, timeW, weekW, subjW, roomW := m.scheduleColWidths()
	if compact {
		header := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(2).Render(""),
			lipgloss.NewStyle().Width(numW).Render(m.tr.ColNum),
			lipgloss.NewStyle().Width(timeW).Render(truncate(m.tr.ColTime, timeW-1)),
			lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.ColSubject, subjW-1)),
			lipgloss.NewStyle().Width(roomW).Render(truncate(m.tr.ColRoom, roomW-1)),
		)
		return m.theme.TableHeader.Render(header)
	}
	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(numW).Render(m.tr.ColNum),
		lipgloss.NewStyle().Width(timeW).Render(m.tr.ColTime),
		lipgloss.NewStyle().Width(weekW).Render(m.tr.ColWeek),
		lipgloss.NewStyle().Width(subjW).Render(m.tr.ColSubject),
		lipgloss.NewStyle().Width(roomW).Render(m.tr.ColRoom),
	)
	return m.theme.TableHeader.Render(header)
}

func (m Model) renderSchedule() string {
	var b strings.Builder

	for i, row := range m.renderedScheduleBarRows() {
		if i > 0 {
			b.WriteByte('\n')
		}
		texts := make([]string, len(row))
		for j, seg := range row {
			texts[j] = seg.text
		}
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Center, texts...))
	}
	b.WriteString("\n\n")

	lessons := m.visibleLessons()
	compact, numW, timeW, weekW, subjW, roomW := m.scheduleColWidths()

	b.WriteString(m.scheduleTableHeader())
	b.WriteByte('\n')

	if len(lessons) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.NoLessons))
	} else {
		start, end := visibleWindow(len(lessons), m.lessonCursor, m.scheduleMaxRows())
		for i := start; i < end; i++ {
			l := lessons[i]
			sel := i == m.lessonCursor
			prefix := "  "
			if sel {
				prefix = "▸ "
			}
			room := l.Room
			if room == "" {
				room = "—"
			}
			if compact {
				subjText := l.Subject
				if l.WeekParity != domain.WeekAll {
					subjText = fmt.Sprintf("%s [%s]", l.Subject, m.tr.WeekParityShort[l.WeekParity])
				}
				row := lipgloss.JoinHorizontal(lipgloss.Top,
					m.theme.Cell(2, sel, nil).Render(prefix),
					m.theme.Cell(numW, sel, nil).Render(fmt.Sprintf("%d.", i+1)),
					m.theme.Cell(timeW, sel, nil).Render(l.StartTime),
					m.theme.Cell(subjW, sel, nil).Render(truncate(subjText, max(4, subjW-2))),
					m.theme.Cell(roomW, sel, nil).Render(truncate(room, max(3, roomW-2))),
				)
				b.WriteString(row)
				b.WriteByte('\n')
				continue
			}

			timeRange := l.StartTime
			if endStr := m.diary.LessonEndTime(l.StartTime); endStr != "" {
				timeRange = fmt.Sprintf("%s–%s", l.StartTime, endStr)
			}
			weekText := "—"
			weekStyle := m.theme.Muted
			if l.WeekParity != domain.WeekAll {
				weekText = m.tr.WeekParityShort[l.WeekParity]
				weekStyle = m.theme.Soon
			}
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(numW, sel, nil).Render(fmt.Sprintf("%d.", i+1)),
				m.theme.Cell(timeW, sel, nil).Render(timeRange),
				m.theme.Cell(weekW, sel, &weekStyle).Render(weekText),
				m.theme.Cell(subjW, sel, nil).Render(truncate(l.Subject, subjW-2)),
				m.theme.Cell(roomW, sel, nil).Render(truncate(room, roomW-2)),
			)
			b.WriteString(row)
			b.WriteByte('\n')
		}

		if end < len(lessons) || start > 0 {
			b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ShowingRange, start+1, end, len(lessons))))
			b.WriteByte('\n')
		}
	}

	if conflicts := m.cachedScheduleConflicts(); len(conflicts) > 0 {
		first := conflicts[0]
		summary := fmt.Sprintf(m.tr.ConflictLineFmt, m.tr.ShortWeekdays[first.Day], first.StartTime, first.LessonA.Subject, first.LessonB.Subject)
		b.WriteByte('\n')
		b.WriteString(m.theme.Urgent.Render(truncate(fmt.Sprintf(m.tr.ScheduleConflictBannerFmt, len(conflicts), summary), m.availableContentWidth())))
		b.WriteByte('\n')
	}

	return b.String()
}

func (m Model) renderSettings() string {
	var b strings.Builder
	study := m.cachedStudyAnalytics(m.now())

	notifyLabel := m.tr.NoWord
	if m.diary.Settings.Notifications && m.notifyFn != nil {
		notifyLabel = m.tr.YesWord
	}

	b.WriteString(m.theme.SectionTitle.Render(fmt.Sprintf(m.tr.SettingsTitleFmt, Version)))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, m.tr.SetOwner, m.diary.Owner)
	fmt.Fprintf(&b, m.tr.SetStorage, m.store.Path(), m.store.Kind())
	fmt.Fprintf(&b, m.tr.SetActiveYear, m.diary.ActiveYear())
	fmt.Fprintf(&b, m.tr.SetPeriodMode, m.tr.PeriodModeLabel(m.diary.Settings.PeriodMode))
	fmt.Fprintf(&b, m.tr.SetGradingScale, m.tr.GradingScaleLabel(m.diary.Settings.GradingScale))
	fmt.Fprintf(&b, m.tr.SetTheme, m.theme.Name)
	fmt.Fprintf(&b, m.tr.SetLanguage, m.tr.LangName)
	fmt.Fprintf(&b, m.tr.SetWeightProfile, m.tr.WeightProfileLabel(m.diary.Settings.WeightProfile))
	fmt.Fprintf(&b, m.tr.SetLessonDur, m.diary.Settings.LessonDurationMin)
	fmt.Fprintf(&b, m.tr.SetNotify, notifyLabel)
	fmt.Fprintf(&b, m.tr.SetThreshFmt, m.diary.Settings.Thresholds[0], m.diary.Settings.Thresholds[1], m.diary.Settings.Thresholds[2])
	fmt.Fprintf(&b, m.tr.SetUndoRedo, m.history.UndoLen(), m.history.RedoLen())
	fmt.Fprintf(&b, m.tr.SetSubjects, len(m.diary.UniqueSubjects()))
	fmt.Fprintf(&b, m.tr.SetNotes, len(m.diary.Notes))
	fmt.Fprintf(&b, m.tr.SetSnapshots, m.diary.ActiveYearSnapshotsCount(), m.diary.Settings.PeriodCount())
	fmt.Fprintf(&b, m.tr.SetStudyTotals, m.tr.FormatDuration(study.TotalMinutes), study.TotalCount)

	b.WriteString(m.theme.Muted.Render(m.tr.SettingsHint1))
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(m.tr.SettingsHint2))

	return m.theme.Box.Width(m.boxWidth(92)).Render(strings.TrimRight(b.String(), "\n"))
}
