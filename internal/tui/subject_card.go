package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

type subjectCardOverlay struct {
	subject string
	scroll  int
}

func (m *Model) openSubjectCardOverlay(subject string) tea.Cmd {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		m.setStatus(m.tr.Errors.NoSubjectPick, true)
		return nil
	}
	m.openOverlay(&subjectCardOverlay{subject: subject})
	return nil
}

func (o *subjectCardOverlay) maxRows(m Model) int {
	return max(6, m.height-m.contentStartY()-12)
}

func (o *subjectCardOverlay) subjectPosition(m Model) (idx, total int, subjects []string) {
	subjects = m.diary.UniqueSubjects()
	total = len(subjects)
	for i, s := range subjects {
		if s == o.subject {
			return i, total, subjects
		}
	}
	if total == 0 {
		return 0, 1, []string{o.subject}
	}
	return 0, total, subjects
}

func (o *subjectCardOverlay) buildLines(m Model, innerW int, now time.Time) (header string, lines []string, plainSummary string) {
	yc := m.diary.EffectiveYearConfig(m.periodFilter)
	scale := yc.GradingScale
	spec := yc.ScaleSpec()
	pMode := yc.PeriodMode

	var stat *domain.SubjectStat
	for _, s := range m.cachedSubjectStatsFor(m.periodFilter, "", m.includeDrafts, now) {
		if s.Subject == o.subject {
			cp := s
			stat = &cp
			break
		}
	}

	note, hasNote := m.diary.GetSubjectNote(o.subject)
	posIdx, posTotal, _ := o.subjectPosition(m)

	title := fmt.Sprintf(m.tr.SubjectCard.ModalFmt, strings.ToUpper(o.subject), posIdx+1, max(1, posTotal))
	headerParts := []string{m.theme.SectionTitle.Render(truncate(title, max(16, innerW-22)))}
	if hasNote && note.Credits > 0 {
		headerParts = append(headerParts, "  ", m.theme.SimBadge.Render(fmt.Sprintf(m.tr.SubjectCard.CreditsBadgeFmt, domain.FormatCredits(note.Credits))))
	}
	if stat != nil && stat.Frozen {
		headerParts = append(headerParts, " ", m.theme.StatusOK.Padding(0, 1).Render(m.tr.Periods.FrozenBadge))
	}
	header = lipgloss.JoinHorizontal(lipgloss.Center, headerParts...)

	var plain strings.Builder
	fmt.Fprintf(&plain, "%s (%s • %s)\n", o.subject, m.diary.ActiveYear(), m.tr.PeriodLabel(m.periodFilter, pMode))

	add := func(s string) {
		lines = append(lines, s)
	}

	// 1. Academic summary & targets
	if stat != nil {
		avgStr := domain.FormatAverage(stat.Average, scale)
		finalStr := domain.FormatGradeValue(stat.PeriodGrade, scale)
		spark := Sparkline(stat.Trend, scale)
		summaryLine := fmt.Sprintf("  %s: %s → «%s»  (%d)  %s",
			m.tr.Cols.Avg, avgStr, finalStr, stat.Count, spark)
		add(m.theme.TierStyle(stat.Tier).Render(truncate(summaryLine, innerW)))
		fmt.Fprintf(&plain, "%s: %s («%s», %d)\n", m.tr.Cols.Avg, avgStr, finalStr, stat.Count)

		if stat.PersonalGoal >= spec.MinGoal {
			goalLbl := domain.FormatGradeValue(stat.PersonalGoal, scale)
			var goalLine string
			var goalStyle lipgloss.Style
			switch {
			case stat.GoalMet:
				goalLine = "  " + fmt.Sprintf(m.tr.Dash.GoalMetTag, goalLbl)
				goalStyle = m.theme.StatusOK
			case stat.GoalNeedTop > 0:
				goalLine = "  " + fmt.Sprintf(m.tr.Dash.GoalMissFmt, goalLbl, stat.GoalNeedTop, domain.FormatGradeValue(spec.QuickMarks[3], scale))
				goalStyle = m.theme.Soon
			default:
				goalLine = fmt.Sprintf("  %s «%s»: %s", m.tr.Cols.Target, goalLbl, m.tr.Calc.Unreachable)
				goalStyle = m.theme.Muted
			}
			add(goalStyle.Render(truncate(goalLine, innerW)))
		}

		if stat.HasDrift || len(stat.Anomalies) > 0 {
			var parts []string
			if stat.HasDrift {
				parts = append(parts, fmt.Sprintf(m.tr.Stats.WeightProfileFmt,
					stat.Drift30d,
					domain.FormatAverage(stat.Recent30dAvg, scale),
					domain.FormatAverage(stat.PriorAvg, scale),
				))
			}
			if len(stat.Anomalies) > 0 {
				w := stat.Anomalies[0]
				parts = append(parts, fmt.Sprintf(m.tr.Stats.AnomalyTagFmt,
					len(stat.Anomalies),
					domain.FormatGradeValue(w.Value, scale),
					domain.FormatWeight(w.Weight),
					w.Date, w.Impact,
				))
			}
			stStyle := m.theme.Muted
			if (stat.HasDrift && stat.Drift30d <= -spec.DriftThreshold) || len(stat.Anomalies) > 0 {
				stStyle = m.theme.Soon
			}
			add(stStyle.Render("  " + truncate(strings.Join(parts, " • "), max(12, innerW-2))))
		}

		if cats := m.cachedCategoryStats(o.subject); len(cats) > 0 {
			catParts := make([]string, 0, len(cats))
			for _, c := range cats {
				catParts = append(catParts, fmt.Sprintf("%s %s (%d)", m.tr.FormatGradeCategoryShort(c.Category), domain.FormatAverage(c.Average, scale), c.Count))
			}
			add(m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.Grades.CatBreakdownLineFmt, o.subject, strings.Join(catParts, " • ")), innerW)))
		}
	} else {
		add(m.theme.Muted.Render(truncate(m.tr.SubjectCard.NoGrades, innerW)))
	}

	// 2. Subject Note / Teacher / Credits
	if hasNote && (note.Teacher != "" || note.Notes != "") {
		var parts []string
		if note.Teacher != "" {
			parts = append(parts, fmt.Sprintf("%s: %s", m.tr.Cols.Teacher, note.Teacher))
		}
		if note.Notes != "" {
			parts = append(parts, note.Notes)
		}
		noteText := strings.Join(parts, " • ")
		add(m.theme.RowNormal.Render("  " + truncate(noteText, max(12, innerW-2))))
		fmt.Fprintf(&plain, "%s\n", noteText)
	}

	// 3. Recent grades
	add("")
	add(m.theme.SectionTitle.Render(m.tr.SubjectCard.SecGrades))
	var subjGrades []domain.Grade
	for _, g := range m.diary.FilterGrades(m.periodFilter, "", domain.SortByDateDesc) {
		if g.Subject == o.subject {
			subjGrades = append(subjGrades, g)
		}
	}
	if len(subjGrades) == 0 {
		add(m.theme.Muted.Render(m.tr.SubjectCard.EmptyNone))
	} else {
		activeYC := m.diary.ActiveYearConfig()
		limit := min(8, len(subjGrades))
		for i := range limit {
			g := subjGrades[i]
			valLbl := domain.FormatGradeValue(g.Value, activeYC.GradingScale)
			if domain.NormalizeWeight(g.Weight) != 1.0 {
				valLbl = fmt.Sprintf("%s×%s", valLbl, domain.FormatWeight(g.Weight))
			}
			var meta []string
			if g.Draft {
				meta = append(meta, "[~]")
			}
			if g.Category != "" {
				if short := m.tr.FormatGradeCategoryShort(g.Category); short != "" {
					meta = append(meta, "["+short+"]")
				}
			}
			if g.Comment != "" {
				meta = append(meta, g.Comment)
			}
			gStyle := m.theme.GradeStyle(g.Value, activeYC)
			if g.Draft {
				gStyle = m.theme.Soon
			}
			tail := strings.Join(meta, " ")
			row := fmt.Sprintf("  %s  %-3s  ", g.Date.Format("2006-01-02"), m.tr.PeriodShort(g.Period, pMode))
			add(m.theme.Muted.Render(row) +
				gStyle.Render(fmt.Sprintf("%-9s", truncate(valLbl, 9))) + " " +
				m.theme.RowNormal.Render(truncate(tail, max(8, innerW-lipgloss.Width(row)-10))))
		}
	}

	// 4. Remarks (!)
	var subjRemarks []domain.Remark
	for _, r := range m.diary.FilterRemarks(m.periodFilter, "") {
		if r.Subject == o.subject {
			subjRemarks = append(subjRemarks, r)
		}
	}
	if len(subjRemarks) > 0 {
		add("")
		add(m.theme.SectionTitle.Render(m.tr.SubjectCard.SecRemarks))
		for _, r := range subjRemarks {
			st := m.theme.Urgent
			mark := "[!]"
			if r.Resolved {
				st = m.theme.Muted
				mark = "[✓]"
			}
			line := fmt.Sprintf("  %s %s %s", mark, r.Date.Format("2006-01-02"), r.Text)
			add(st.Render(truncate(line, innerW)))
			fmt.Fprintf(&plain, "%s %s: %s\n", mark, r.Date.Format("2006-01-02"), r.Text)
		}
	}

	// 5. Attendance
	att := m.cachedAttendanceAnalytics()
	for _, st := range att.BySubject {
		if st.Subject == o.subject {
			add("")
			add(m.theme.SectionTitle.Render(m.tr.SubjectCard.SecAttendance))
			attLine := fmt.Sprintf(m.tr.SubjectCard.AttSummaryFmt, st.TotalLessons, st.AbsentLessons, st.SickLessons, st.ExcusedLessons, st.LateCount)
			attStyle := m.theme.RowNormal
			if st.Warning {
				attStyle = m.theme.Urgent
			}
			add(attStyle.Render(truncate(attLine, innerW)))
			fmt.Fprintf(&plain, "%s\n", strings.TrimSpace(attLine))
			break
		}
	}

	// 6. Active homework & upcoming exams (PrimaryYear only)
	if m.diary.IsPrimaryYear() {
		var subjHW []domain.Homework
		for _, h := range m.diary.FilterHomeworks("", true) {
			if h.Subject == o.subject {
				subjHW = append(subjHW, h)
			}
		}
		if len(subjHW) > 0 {
			add("")
			add(m.theme.SectionTitle.Render(m.tr.SubjectCard.SecHomework))
			for _, h := range subjHW {
				dueLbl, dueStyle := m.theme.DeadlineStyle(h.DueDate, h.Done, now, m.tr)
				desc := h.Task
				if doneSub, totalSub := h.SubtaskProgress(); totalSub > 0 {
					desc = fmt.Sprintf("%s [%d/%d]", desc, doneSub, totalSub)
				}
				if h.Priority {
					desc = "! " + desc
				}
				prefix := "  " + dueStyle.Render(fmt.Sprintf("%-11s", truncate(dueLbl, 11))) + " "
				add(prefix + m.theme.RowNormal.Render(truncate(desc, max(8, innerW-14))))
			}
		}

		var subjExams []domain.Exam
		for _, ex := range m.diary.FilterExams("", true, now) {
			if ex.Subject == o.subject {
				subjExams = append(subjExams, ex)
			}
		}
		if len(subjExams) > 0 {
			add("")
			add(m.theme.SectionTitle.Render(m.tr.SubjectCard.SecExams))
			for _, ex := range subjExams {
				cdText, cdStyle := m.theme.ExamCountdownStyle(ex.Date, ex.Prepared, now, m.tr)
				mark := "[ ]"
				if ex.Prepared {
					mark = "[✓]"
				}
				prefix := fmt.Sprintf("  %s ", mark)
				add(m.theme.Muted.Render(prefix) +
					cdStyle.Render(fmt.Sprintf("%-12s", truncate(cdText, 12))) + " " +
					m.theme.RowNormal.Render(truncate(fmt.Sprintf("%s (%s)", ex.Title, ex.Kind), max(8, innerW-19))))
			}
		}
	}

	// 7. Focus time
	study := m.cachedStudyAnalytics(now)
	for _, st := range study.BySubject {
		if st.Subject == o.subject {
			add("")
			add(m.theme.SectionTitle.Render(m.tr.SubjectCard.SecFocus))
			focusLine := fmt.Sprintf(m.tr.SubjectCard.FocusTotalFmt, m.tr.FormatDuration(st.Minutes), st.Sessions)
			add(m.theme.StatusOK.Render(truncate(focusLine, innerW)))
			fmt.Fprintf(&plain, "%s\n", strings.TrimSpace(focusLine))
			break
		}
	}

	return header, lines, strings.TrimSpace(plain.String())
}

func (o *subjectCardOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	boxW := m.boxWidth(90)
	innerW := max(24, boxW-6)
	_, lines, plain := o.buildLines(*m, innerW, m.now())
	maxR := o.maxRows(*m)
	maxScroll := max(0, len(lines)-maxR)
	o.scroll = max(0, min(maxScroll, o.scroll))

	switch msg.String() {
	case "esc", "q", "I":
		m.closeOverlay()
	case "left", "h":
		idx, total, subjects := o.subjectPosition(*m)
		if total > 1 {
			o.subject = subjects[(idx+total-1)%total]
			o.scroll = 0
		}
	case "right", "l":
		idx, total, subjects := o.subjectPosition(*m)
		if total > 1 {
			o.subject = subjects[(idx+1)%total]
			o.scroll = 0
		}
	case "up", "k":
		if o.scroll > 0 {
			o.scroll--
		}
	case "down", "j":
		if o.scroll < maxScroll {
			o.scroll++
		}
	case "pgup", "b":
		o.scroll = max(0, o.scroll-maxR)
	case "pgdown", "f", "space", " ":
		o.scroll = min(maxScroll, o.scroll+maxR)
	case "home", "g":
		o.scroll = 0
	case "end", "G":
		o.scroll = maxScroll
	case "c":
		return m.openCalculatorForSubject(o.subject, false)
	case "n":
		return m.openSubjectNoteFormFor(o.subject, true)
	case "a":
		return m.openGradeFormFor(nil, o.subject, true)
	case "H":
		return m.openHWFormFor(nil, o.subject, true)
	case "M":
		return m.openRemarkFormFor(nil, o.subject, false, true)
	case "F":
		m.setFocusSubjectByName(o.subject)
		m.focus.clearTarget()
		m.switchTab(tabFocus)
		m.closeOverlay()
		return nil
	case "y":
		return m.yankText(o.subject, plain)
	}
	return nil
}

func (o *subjectCardOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd             { return nil }
func (o *subjectCardOverlay) HandleClick(*Model, tea.MouseClickMsg) tea.Cmd { return nil }
func (o *subjectCardOverlay) SyncTheme(*Model)                              {}
func (o *subjectCardOverlay) Footer(m Model) string                         { return m.tr.SubjectCard.Footer }

func (o *subjectCardOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	boxW := m.boxWidth(90)
	innerW := max(24, boxW-6)
	_, lines, _ := o.buildLines(*m, innerW, m.now())
	maxScroll := max(0, len(lines)-o.maxRows(*m))
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.scroll > 0 {
			o.scroll--
		}
	case tea.MouseWheelDown:
		if o.scroll < maxScroll {
			o.scroll++
		}
	}
	return nil
}

func (o *subjectCardOverlay) View(m Model) string {
	boxW := m.boxWidth(90)
	innerW := max(24, boxW-6)
	header, lines, _ := o.buildLines(m, innerW, m.now())

	maxR := o.maxRows(m)
	maxScroll := max(0, len(lines)-maxR)
	start := max(0, min(maxScroll, o.scroll))
	end := min(len(lines), start+maxR)

	var body strings.Builder
	for i := start; i < end; i++ {
		body.WriteString(lines[i])
		body.WriteByte('\n')
	}
	if start > 0 || end < len(lines) {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(lines))))
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}
