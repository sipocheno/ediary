package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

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
	yc := m.diary.EffectiveYearConfig(m.periodFilter)
	valLabel = domain.FormatGradeValue(g.Value100, yc.GradingScale)
	if domain.NormalizeWeight(g.Weight) != 1.0 {
		valLabel = fmt.Sprintf("%s (×%s)", valLabel, domain.FormatWeight(g.Weight))
	}

	var prefixTags []string
	if e.Dropped {
		prefixTags = append(prefixTags, m.tr.Grades.DroppedTag)
	}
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

	valStyle = m.theme.GradeStyle(g.Value100, yc)
	if (g.Draft || e.Dropped) && !sel {
		st := m.theme.Muted
		textAccent = &st
		if g.Draft {
			valStyle = m.theme.Soon
		} else {
			valStyle = m.theme.Muted
		}
	}
	return valLabel, comment, valStyle, textAccent
}

func (m Model) gradesColWidths() (compact bool, dateW, pW, subjW, gradeW, commW int) {
	avail := m.availableContentWidth()
	if !m.isCompact() {
		dateW, pW, gradeW = 11, 5, 14
		subjW = min(30, max(20, avail*22/100))
		commW = max(24, avail-2-dateW-pW-subjW-gradeW)
		return false, dateW, pW, subjW, gradeW, commW
	}
	if avail >= 56 {
		return true, 11, 0, 16, 12, max(10, avail-41)
	}
	return true, 11, 0, 12, 9, max(8, avail-34)
}

func (m Model) gradesTableHeader() string {
	compact, dateW, pW, subjW, gradeW, commW := m.gradesColWidths()
	if compact {
		header := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(2).Render(""),
			lipgloss.NewStyle().Width(dateW).Render(truncate(m.tr.Cols.Date, dateW-1)),
			lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.Cols.Subject, subjW-1)),
			lipgloss.NewStyle().Width(gradeW).Render(truncate(m.tr.Cols.Grade, gradeW-1)),
			lipgloss.NewStyle().Width(commW).Render(truncate(m.tr.Cols.Comment, commW-1)),
		)
		return m.theme.TableHeader.Render(header)
	}
	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(dateW).Render(m.tr.Cols.Date),
		lipgloss.NewStyle().Width(pW).Render(m.tr.Cols.Period),
		lipgloss.NewStyle().Width(subjW).Render(m.tr.Cols.Subject),
		lipgloss.NewStyle().Width(gradeW).Render(m.tr.Cols.Grade),
		lipgloss.NewStyle().Width(commW).Render(m.tr.Cols.Comment),
	)
	return m.theme.TableHeader.Render(header)
}

func (m Model) renderGrades() string {
	var b strings.Builder
	entries := m.visibleGrades()
	pMode := m.diary.ActiveYearConfig().PeriodMode
	compact, dateW, pW, subjW, gradeW, commW := m.gradesColWidths()
	maxLine := m.availableContentWidth()

	if len(m.selGrades) > 0 {
		banner := fmt.Sprintf(m.tr.Bulk.BannerFmt, len(m.selGrades), m.tr.Bulk.HintGrades)
		b.WriteString(m.theme.FilterBadge.Render(truncate(banner, maxLine)))
	} else {
		note := fmt.Sprintf(m.tr.Nav.SortPrefix, m.tr.Nav.SortLabels[m.sortMode], m.draftsStateLabel())
		b.WriteString(m.theme.Muted.Render(truncate(note, maxLine)))
	}
	b.WriteString("\n\n")

	b.WriteString(m.gradesTableHeader())
	b.WriteByte('\n')

	if len(entries) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.Stats.NoGrades))
		return b.String()
	}

	start, end := visibleWindow(len(entries), m.gradeCursor, m.gradesMaxRows())
	for i := start; i < end; i++ {
		e := entries[i]
		sel := i == m.gradeCursor
		marked := m.selGrades[gradeSelKey{isRemark: e.IsRemark, id: e.ID()}]
		prefix := rowSelectPrefix(sel, marked)
		valLabel, comment, gStyle, textAccent := m.formatGradeEntryStyle(e, sel)
		prefixAccent := textAccent
		if marked {
			st := m.theme.Soon
			prefixAccent = &st
		}
		if compact {
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, prefixAccent).Render(prefix),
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
			m.theme.Cell(2, sel, prefixAccent).Render(prefix),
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
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(entries))))
		b.WriteByte('\n')
	}
	return b.String()
}

func (m Model) homeworkColWidths() (statusW, dueW, subjW, taskW int) {
	avail := m.availableContentWidth()
	if !m.isCompact() {
		statusW, dueW = 9, 15
		subjW = min(28, max(19, avail*20/100))
		taskW = max(30, avail-2-statusW-dueW-subjW)
		return statusW, dueW, subjW, taskW
	}
	if avail >= 56 {
		return 7, 12, 14, max(12, avail-35)
	}
	return 6, 11, 11, max(10, avail-30)
}

func (m Model) homeworkTableHeader() string {
	statusW, dueW, subjW, taskW := m.homeworkColWidths()
	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(statusW).Render(truncate(m.tr.Cols.Status, statusW-1)),
		lipgloss.NewStyle().Width(dueW).Render(truncate(m.tr.Cols.Due, dueW-1)),
		lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.Cols.Subject, subjW-1)),
		lipgloss.NewStyle().Width(taskW).Render(truncate(m.tr.Cols.Task, taskW-1)),
	)
	return m.theme.TableHeader.Render(header)
}

func (m Model) renderHomework() string {
	var b strings.Builder
	now := m.now()
	hws := m.visibleHomeworks(now)
	focusByTarget := m.cachedStudyMinutesByTarget()
	statusW, dueW, subjW, taskW := m.homeworkColWidths()
	maxLine := m.availableContentWidth()

	if len(m.selHW) > 0 {
		banner := fmt.Sprintf(m.tr.Bulk.BannerFmt, len(m.selHW), m.tr.Bulk.HintHW)
		b.WriteString(m.theme.FilterBadge.Render(truncate(banner, maxLine)))
	} else {
		filterNote := m.tr.Homework.AllNote
		if m.hideDoneHW {
			filterNote = m.tr.Homework.HiddenNote
		}
		b.WriteString(m.theme.Muted.Render(truncate(filterNote, maxLine)))
	}
	b.WriteString("\n\n")

	b.WriteString(m.homeworkTableHeader())
	b.WriteByte('\n')

	if len(hws) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.Stats.NoHW))
		return b.String()
	}

	start, end := visibleWindow(len(hws), m.hwCursor, m.hwMaxRows())
	for i := start; i < end; i++ {
		h := hws[i]
		sel := i == m.hwCursor
		marked := m.selHW[h.ID]
		prefix := rowSelectPrefix(sel, marked)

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
		prefixAccent := textAccent
		if marked {
			st := m.theme.Soon
			prefixAccent = &st
		}

		taskDesc := h.Task
		if doneSub, totalSub := h.SubtaskProgress(); totalSub > 0 {
			taskDesc = fmt.Sprintf("%s [%d/%d]", taskDesc, doneSub, totalSub)
		}
		if recTag := m.tr.RecurrenceShort(h.Recurrence); recTag != "" {
			taskDesc = fmt.Sprintf("%s %s", taskDesc, recTag)
		}
		for _, tg := range h.Tags {
			taskDesc += " #" + tg
		}
		if h.Link != "" {
			taskDesc += " [link]"
		}
		mins := focusByTarget[domain.StudyTargetKey{Kind: domain.TargetKindHW, ID: h.ID}]
		switch {
		case mins > 0 && h.EstMinutes > 0:
			taskDesc = fmt.Sprintf("%s [%s/%s]", taskDesc, m.tr.FormatDuration(mins), m.tr.FormatDuration(h.EstMinutes))
		case mins > 0:
			taskDesc = fmt.Sprintf("%s [%s]", taskDesc, m.tr.FormatDuration(mins))
		case h.EstMinutes > 0:
			taskDesc = fmt.Sprintf("%s [~%s]", taskDesc, m.tr.FormatDuration(h.EstMinutes))
		}

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, prefixAccent).Render(prefix),
			m.theme.Cell(statusW, sel, statusStyle).Render(truncate(statusMark, max(3, statusW-1))),
			m.theme.Cell(dueW, sel, &dueStyle).Render(truncate(dueText, max(4, dueW-1))),
			m.theme.Cell(subjW, sel, textAccent).Render(truncate(h.Subject, max(4, subjW-2))),
			m.theme.Cell(taskW, sel, textAccent).Render(truncate(taskDesc, max(4, taskW-2))),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	if end < len(hws) || start > 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(hws))))
		b.WriteByte('\n')
	}
	return b.String()
}

func (m Model) examsColWidths() (compact bool, readyW, leftW, dateW, kindW, subjW, descW int) {
	avail := m.availableContentWidth()
	if !m.isCompact() {
		readyW, leftW, dateW, kindW = 6, 15, 11, 13
		subjW = min(26, max(17, avail*18/100))
		descW = max(24, avail-2-readyW-leftW-dateW-kindW-subjW)
		return false, readyW, leftW, dateW, kindW, subjW, descW
	}
	if avail >= 56 {
		return true, 5, 12, 0, 0, 14, max(12, avail-33)
	}
	return true, 5, 10, 0, 0, 11, max(10, avail-28)
}

func (m Model) examsTableHeader() string {
	compact, readyW, leftW, dateW, kindW, subjW, descW := m.examsColWidths()
	if compact {
		header := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(2).Render(""),
			lipgloss.NewStyle().Width(readyW).Render(truncate(m.tr.Cols.Ready, readyW-1)),
			lipgloss.NewStyle().Width(leftW).Render(truncate(m.tr.Cols.Left, leftW-1)),
			lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.Cols.Subject, subjW-1)),
			lipgloss.NewStyle().Width(descW).Render(truncate(m.tr.Cols.TitleNotes, descW-1)),
		)
		return m.theme.TableHeader.Render(header)
	}
	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(readyW).Render(m.tr.Cols.Ready),
		lipgloss.NewStyle().Width(leftW).Render(m.tr.Cols.Left),
		lipgloss.NewStyle().Width(dateW).Render(m.tr.Cols.Date),
		lipgloss.NewStyle().Width(kindW).Render(m.tr.Cols.Type),
		lipgloss.NewStyle().Width(subjW).Render(m.tr.Cols.Subject),
		lipgloss.NewStyle().Width(descW).Render(m.tr.Cols.TitleNotes),
	)
	return m.theme.TableHeader.Render(header)
}

func (m Model) renderExams() string {
	var b strings.Builder
	now := m.now()
	exams := m.visibleExams(now)
	focusByTarget := m.cachedStudyMinutesByTarget()
	compact, readyW, leftW, dateW, kindW, subjW, descW := m.examsColWidths()
	maxLine := m.availableContentWidth()

	if len(m.selExams) > 0 {
		banner := fmt.Sprintf(m.tr.Bulk.BannerFmt, len(m.selExams), m.tr.Bulk.HintExams)
		b.WriteString(m.theme.FilterBadge.Render(truncate(banner, maxLine)))
	} else {
		filterNote := m.tr.Stats.ExamsUpNote
		if !m.hidePastExams {
			filterNote = m.tr.Stats.ExamsAllNote
		}
		b.WriteString(m.theme.Muted.Render(truncate(filterNote, maxLine)))
	}
	b.WriteString("\n\n")

	b.WriteString(m.examsTableHeader())
	b.WriteByte('\n')

	if len(exams) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.Stats.NoExams))
		return b.String()
	}

	start, end := visibleWindow(len(exams), m.examCursor, m.examsMaxRows())
	for i := start; i < end; i++ {
		ex := exams[i]
		sel := i == m.examCursor
		marked := m.selExams[ex.ID]
		prefix := rowSelectPrefix(sel, marked)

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
		prefixAccent := textAccent
		if marked {
			st := m.theme.Soon
			prefixAccent = &st
		}

		desc := ex.Title
		if !compact && ex.Notes != "" {
			desc = fmt.Sprintf("%s (%s)", ex.Title, ex.Notes)
		}
		if mins := focusByTarget[domain.StudyTargetKey{Kind: domain.TargetKindExam, ID: ex.ID}]; mins > 0 {
			desc = fmt.Sprintf("%s [%s]", desc, m.tr.FormatDuration(mins))
		}

		if compact {
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, prefixAccent).Render(prefix),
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
			m.theme.Cell(2, sel, prefixAccent).Render(prefix),
			m.theme.Cell(readyW, sel, prepStyle).Render(prepMark),
			m.theme.Cell(leftW, sel, &cdStyle).Render(truncate(cdText, leftW-1)),
			m.theme.Cell(dateW, sel, textAccent).Render(ex.Date),
			m.theme.Cell(kindW, sel, textAccent).Render(truncate(ex.Kind, kindW-2)),
			m.theme.Cell(subjW, sel, textAccent).Render(truncate(ex.Subject, subjW-2)),
			m.theme.Cell(descW, sel, textAccent).Render(truncate(desc, descW-2)),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	if end < len(exams) || start > 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(exams))))
		b.WriteByte('\n')
	}
	return b.String()
}
