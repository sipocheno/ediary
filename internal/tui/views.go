package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"ediary/internal/config"
	"ediary/internal/domain"
)

// truncate clips s so its rendered terminal cell width never exceeds maxWidth.
func truncate(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	r := []rune(s)
	if maxWidth == 1 {
		for k := 1; k <= len(r); k++ {
			if lipgloss.Width(string(r[:k])) > 1 {
				if k == 1 {
					return "…"
				}
				return string(r[:k-1])
			}
		}
		return "…"
	}
	best := 0
	for k := 1; k <= len(r); k++ {
		if lipgloss.Width(string(r[:k])+"…") <= maxWidth {
			best = k
		} else {
			break
		}
	}
	if best == 0 {
		return "…"
	}
	return string(r[:best]) + "…"
}

func visibleWindow(total, cursor, maxRows int) (int, int) {
	if maxRows < 1 {
		maxRows = 1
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

func rowSelectPrefix(sel, marked bool) string {
	switch {
	case sel && marked:
		return "▸*"
	case sel:
		return "▸ "
	case marked:
		return " *"
	default:
		return "  "
	}
}

func (m Model) draftsStateLabel() string {
	if m.includeDrafts {
		return m.tr.Nav.YesWord
	}
	return m.tr.Nav.NoWord
}

func formatScenarioMix(sc domain.PeriodScenario, scale string) string {
	if len(sc.Items) == 0 {
		return "—"
	}
	parts := make([]string, 0, len(sc.Items))
	for _, it := range sc.Items {
		if it.Count > 0 {
			parts = append(parts, fmt.Sprintf("%d×«%s»", it.Count, domain.FormatGradeValue(it.Mark100, scale)))
		}
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " + ")
}

func (m Model) renderDashboard() string {
	out, _ := m.buildDashboard(m.now())
	return out
}

func (m Model) dashboardRowBounds(now time.Time) []dashRowBound {
	_, bounds := m.buildDashboard(now)
	return bounds
}

func (m Model) buildDashboard(now time.Time) (string, []dashRowBound) {
	nowLocal := now.In(time.Local)
	dash := m.cachedDashboard(now)
	allItems := m.dashboardInteractiveItems(now)
	selItem, hasSel := m.selectedDashItem(now)
	yc := m.diary.EffectiveYearConfig(m.periodFilter)
	scale := yc.GradingScale
	spec := yc.ScaleSpec()
	totalW := m.boxWidth(104)
	innerW := max(20, totalW-6)

	sideBySide := totalW >= 96
	leftW := innerW
	rightW := innerW
	if sideBySide {
		leftW = 42
		rightW = max(30, totalW-50)
	}

	itemIdxOf := func(kind dashItemKind, id int, subj string) int {
		for idx, it := range allItems {
			if it.kind == kind && ((id > 0 && it.id == id) || (id == 0 && it.subject == subj)) {
				return idx
			}
		}
		return -1
	}

	var top strings.Builder
	top.WriteString(m.theme.SectionTitle.Render(truncate(fmt.Sprintf(m.tr.Dash.Title, m.diary.Owner, m.diary.ActiveYear(), nowLocal.Format("2006-01-02")), innerW)))
	top.WriteString("\n\n")
	fmt.Fprintf(&top, m.tr.Dash.Avg, m.tr.PeriodLabel(m.periodFilter, yc.PeriodMode))
	top.WriteString(m.theme.TierStyle(dash.OverallTier).Render(domain.FormatAverage(dash.OverallAvg, scale)))
	if dash.CreditGPA.Valid {
		top.WriteString("  •  ")
		top.WriteString(m.theme.TierStyle(dash.CreditGPA.Tier).Render(fmt.Sprintf(
			m.tr.Dash.CreditGPAFmt,
			domain.FormatAverage(dash.CreditGPA.Avg, scale),
			domain.FormatCredits(dash.CreditGPA.TotalCredits),
			dash.CreditGPA.CoveredSubjects,
			dash.CreditGPA.TotalSubjects,
		)))
	}
	top.WriteString("  •  ")
	fmt.Fprintf(&top, m.tr.Dash.Grades, dash.TotalGrades)
	if dash.ActiveRemarks > 0 {
		top.WriteString("  •  ")
		top.WriteString(m.theme.Urgent.Render(fmt.Sprintf(m.tr.Dash.Remarks, dash.ActiveRemarks)))
	}
	if !dash.IsArchiveYear {
		top.WriteString("  •  ")
		fmt.Fprintf(&top, m.tr.Dash.ActiveHW, dash.ActiveHW)
		if dash.OverdueHW > 0 {
			top.WriteString("  •  ")
			top.WriteString(m.theme.Urgent.Render(fmt.Sprintf(m.tr.Dash.Overdue, dash.OverdueHW)))
		}
		if dash.DueReviews > 0 {
			top.WriteString("  •  ")
			top.WriteString(m.theme.Soon.Render(fmt.Sprintf(m.tr.Dash.DueReviewsFmt, dash.DueReviews)))
		}
	}
	if m.isCompact() {
		top.WriteByte('\n')
	} else {
		top.WriteString("  •  ")
	}
	fmt.Fprintf(&top, m.tr.Dash.StudyMetric, m.tr.FormatDuration(dash.Study.TodayMinutes))
	if dash.Study.StreakDays > 0 {
		top.WriteString("  •  ")
		top.WriteString(m.theme.TierStyle(3).Render(fmt.Sprintf(m.tr.Dash.StreakMetric, dash.Study.StreakDays)))
	}
	if !dash.IsArchiveYear && dash.Workload.Level != "" && dash.Workload.Level != domain.WorkloadLow {
		wlStyle := m.theme.TierStyle(2)
		if dash.Workload.Level == domain.WorkloadHigh {
			wlStyle = m.theme.Soon
		} else if dash.Workload.Level == domain.WorkloadBurnoutRisk {
			wlStyle = m.theme.Urgent
		}
		wlText := fmt.Sprintf(m.tr.Dash.WorkloadFmt, m.tr.FormatWorkloadLevel(dash.Workload.Level), dash.Workload.ExamsNext14d, m.tr.FormatDuration(dash.Workload.FocusWeekMin))
		top.WriteByte('\n')
		top.WriteString(wlStyle.Render(truncate("⚡ "+wlText, innerW)))
	}

	if m.diary.Settings.FocusDailyGoalMin > 0 || m.diary.Settings.FocusWeeklyGoalMin > 0 {
		barW := 8
		if m.isCompact() {
			barW = 5
		}
		var goalParts []string
		if g := m.diary.Settings.FocusDailyGoalMin; g > 0 {
			gb, pct := renderGoalBar(dash.Study.TodayMinutes, g, barW)
			lbl := fmt.Sprintf(m.tr.Dash.FocusGoalDailyFmt, m.tr.FormatDuration(dash.Study.TodayMinutes), m.tr.FormatDuration(g), pct)
			goalParts = append(goalParts, fmt.Sprintf("%s %s", gb, lbl))
		}
		if g := m.diary.Settings.FocusWeeklyGoalMin; g > 0 && !m.isCompact() {
			gb, pct := renderGoalBar(dash.Study.WeekMinutes, g, barW)
			lbl := fmt.Sprintf(m.tr.Dash.FocusGoalWeeklyFmt, m.tr.FormatDuration(dash.Study.WeekMinutes), m.tr.FormatDuration(g), pct)
			goalParts = append(goalParts, fmt.Sprintf("%s %s", gb, lbl))
		}
		if len(goalParts) > 0 {
			st := m.theme.TierStyle(2)
			if m.diary.Settings.FocusDailyGoalMin > 0 && dash.Study.TodayMinutes >= m.diary.Settings.FocusDailyGoalMin {
				st = m.theme.StatusOK
			}
			top.WriteByte('\n')
			top.WriteString(st.Render(truncate("⏱ "+strings.Join(goalParts, "  •  "), innerW)))
		}
	}

	if dash.PeriodFrozen {
		top.WriteByte('\n')
		top.WriteString(m.theme.StatusOK.Render(truncate(fmt.Sprintf(m.tr.Dash.FrozenPeriodNote, m.tr.PeriodLabel(m.periodFilter, yc.PeriodMode)), innerW)))
	}

	if dash.IsArchiveYear {
		top.WriteByte('\n')
		top.WriteString(m.theme.Soon.Render(truncate(m.tr.Dash.ArchiveNote, innerW)))
	} else if dash.LiveLesson.OnHoliday {
		top.WriteByte('\n')
		top.WriteString(m.theme.StatusOK.Render(truncate("🌴 "+fmt.Sprintf(m.tr.Bells.HolidayDashFmt, dash.LiveLesson.HolidayName), innerW)))
	} else {
		switch dash.LiveLesson.State {
		case domain.LiveLessonInClass:
			line := m.tr.FormatInClassDash(dash.LiveLesson.CurrentLessonNumber, dash.LiveLesson.CurrentLesson.Subject, dash.LiveLesson.CurrentEndTime, dash.LiveLesson.MinutesLeft)
			if dash.LiveLesson.NextLesson != nil {
				line += fmt.Sprintf(m.tr.Bells.InClassNextSuffix, m.tr.FormatLessonShort(dash.LiveLesson.NextLessonNumber, dash.LiveLesson.NextLesson.Subject), dash.LiveLesson.NextLesson.StartTime)
			}
			top.WriteByte('\n')
			top.WriteString(m.theme.StatusOK.Render("▶ " + truncate(line, max(16, innerW-2))))
		case domain.LiveLessonBreak:
			line := fmt.Sprintf(m.tr.Bells.BreakDashFmt, dash.LiveLesson.MinutesLeft, m.tr.FormatLessonShort(dash.LiveLesson.NextLessonNumber, dash.LiveLesson.NextLesson.Subject), dash.LiveLesson.NextLesson.StartTime)
			top.WriteByte('\n')
			top.WriteString(m.theme.Soon.Render("☕ " + truncate(line, max(16, innerW-3))))
		case domain.LiveLessonUpcoming:
			line := fmt.Sprintf(m.tr.Bells.UpcomingDashFmt, dash.LiveLesson.MinutesLeft, m.tr.FormatLessonShort(dash.LiveLesson.NextLessonNumber, dash.LiveLesson.NextLesson.Subject), dash.LiveLesson.NextLesson.StartTime)
			top.WriteByte('\n')
			top.WriteString(m.theme.TierStyle(2).Render("⏰ " + truncate(line, max(16, innerW-3))))
		}
	}

	// Track row offsets relative to each column for exact mouse hit-testing (Bug #27 fix).
	var leftLines []string
	var rightLines []string
	type relBound struct {
		itemIdx int
		relY    int
	}
	var leftBounds []relBound
	var rightBounds []relBound

	// Left column: Grade distribution + Today's schedule + 30-day drift & conflicts.
	leftLines = append(leftLines, m.theme.SectionTitle.Render(truncate(m.tr.Dash.Distribution, leftW)))
	bucketsTotal := 0
	for _, bk := range dash.Buckets {
		bucketsTotal += bk.Count
	}
	if bucketsTotal == 0 {
		leftLines = append(leftLines, m.theme.Muted.Render(truncate(m.tr.Dash.NoGradesYet, leftW)))
	} else {
		barLen := min(16, max(6, leftW-21))
		for _, bk := range dash.Buckets {
			pct := (bk.Count * 100) / bucketsTotal
			filled := (pct * barLen) / 100
			bar := strings.Repeat("█", filled) + strings.Repeat("░", barLen-filled)
			st := m.theme.TierStyle(bk.Tier)
			leftLines = append(leftLines, "  "+st.Render(fmt.Sprintf("%-6s ", truncate(bk.Label, 6)))+st.Render(bar)+m.theme.Muted.Render(fmt.Sprintf(" %2d (%2d%%)", bk.Count, pct)))
		}
	}
	leftLines = append(leftLines, "")

	if !dash.IsArchiveYear {
		if dash.DayIndex >= 0 {
			leftLines = append(leftLines, m.theme.SectionTitle.Render(truncate(fmt.Sprintf(
				m.tr.Dash.Schedule,
				m.tr.Nav.Weekdays[dash.DayIndex],
				m.tr.Schedule.WeekParityShort[dash.WeekParity],
			), leftW)))
		} else {
			leftLines = append(leftLines, m.theme.SectionTitle.Render(truncate(m.tr.Dash.ScheduleSun, leftW)))
		}
		if len(dash.TodayLessons) == 0 {
			leftLines = append(leftLines, m.theme.Muted.Render(truncate(m.tr.Dash.NoLessons, leftW)))
		} else {
			curTime := nowLocal.Format("15:04")
			nextHighlighted := false
			for i, l := range dash.TodayLessons {
				isSel := hasSel && selItem.kind == dashItemTodayLesson && selItem.id == l.ID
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
				if isSel {
					if marker == "  " {
						marker = "▸ "
					}
					st = m.theme.RowSelected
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
				lessonNum := i + 1
				if bellNum := m.diary.LessonBellNumber(l.StartTime); bellNum > 0 {
					lessonNum = bellNum
				}
				subjDisp := l.Subject
				if l.Overridden {
					subjDisp += " " + m.tr.Schedule.OverrideTag
				}
				line := fmt.Sprintf("%s%d. %s %-14s %s %s", marker, lessonNum, timeStr, truncate(subjDisp, 13), m.tr.Dash.RoomShort, room)
				if idx := itemIdxOf(dashItemTodayLesson, l.ID, ""); idx >= 0 {
					leftBounds = append(leftBounds, relBound{itemIdx: idx, relY: len(leftLines)})
				}
				leftLines = append(leftLines, st.Render(truncate(line, leftW)))
			}
		}
		leftLines = append(leftLines, "")
	}

	leftLines = append(leftLines, m.theme.SectionTitle.Render(truncate(m.tr.Dash.DriftSec, leftW)))
	if len(dash.DriftAlerts) == 0 {
		leftLines = append(leftLines, m.theme.StatusOK.Render(truncate(m.tr.Dash.NoDrift, leftW)))
	} else {
		limit := min(3, len(dash.DriftAlerts))
		for i := range limit {
			st := dash.DriftAlerts[i]
			var plainTags []string
			if st.HasDrift && st.Drift30d <= -spec.DriftThreshold {
				plainTags = append(plainTags, fmt.Sprintf("%+.2f", st.Drift30d))
			}
			if len(st.Anomalies) > 0 {
				w := st.Anomalies[0]
				plainTags = append(plainTags, fmt.Sprintf("«%s»×%s (%.2f)", domain.FormatGradeValue(w.Value100, scale), domain.FormatWeight(w.Weight), w.Impact))
			}
			subjW := min(13, max(8, leftW/3))
			tagsText := truncate(strings.Join(plainTags, " • "), max(8, leftW-4-subjW-1))
			tagStyle := m.theme.Soon
			if st.HasDrift && st.Drift30d <= -spec.DriftThreshold {
				tagStyle = m.theme.StatusErr
			}
			leftLines = append(leftLines, "  "+m.theme.Urgent.Render("! ")+
				m.theme.RowNormal.Render(fmt.Sprintf("%-*s ", subjW, truncate(st.Subject, subjW-1)))+
				tagStyle.Render(tagsText))
		}
	}

	if len(dash.Conflicts) > 0 {
		leftLines = append(leftLines, "", m.theme.Urgent.Render(truncate(m.tr.Calendar.DashConflictsSec, leftW)))
		limit := min(2, len(dash.Conflicts))
		for i := range limit {
			c := dash.Conflicts[i]
			line := "  ⚠ " + fmt.Sprintf(m.tr.Calendar.ConflictLineFmt, m.tr.Nav.ShortWeekdays[c.Day], c.StartTime, c.LessonA.Subject, c.LessonB.Subject)
			leftLines = append(leftLines, m.theme.Urgent.Render(truncate(line, leftW)))
		}
	}

	// Right column: Smart Priority Queue + Upcoming Exams + Overloads + Focus Subjects.
	if !dash.IsArchiveYear {
		rightLines = append(rightLines, m.theme.SectionTitle.Render(truncate(m.tr.Dash.QueueSec, rightW)))
		if len(dash.SmartQueue) == 0 {
			rightLines = append(rightLines, m.theme.StatusOK.Render(truncate(m.tr.Dash.QueueEmpty, rightW)))
		} else {
			limit := min(4, len(dash.SmartQueue))
			for i := range limit {
				it := dash.SmartQueue[i]
				expectedKind := dashItemQueueHW
				if it.Kind == domain.TargetKindExam {
					expectedKind = dashItemQueueExam
				}
				isSel := hasSel && selItem.kind == expectedKind && selItem.id == it.ID

				tag := m.tr.Dash.QueueTagHW
				tagStyle := m.theme.TierStyle(2)
				if it.Kind == domain.TargetKindExam {
					tag = m.tr.Dash.QueueTagExam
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
				} else if it.EstMinutes > 0 {
					if meta != "" {
						meta += " "
					}
					meta += "~" + m.tr.FormatDuration(it.EstMinutes)
				}

				lead := "  "
				bodyStyle := m.theme.RowNormal
				if isSel {
					lead = "▸ "
					bodyStyle = m.theme.RowSelected
				}
				prefixNum := fmt.Sprintf("%s%d. ", lead, i+1)
				scoreStr := fmt.Sprintf("%-4s", fmt.Sprintf(m.tr.Dash.QueueScoreFmt, it.Score))
				tagStr := fmt.Sprintf("[%-4s]", truncate(tag, 4))
				usedW := lipgloss.Width(prefixNum) + lipgloss.Width(scoreStr) + 1 + lipgloss.Width(tagStr) + 1
				remW := max(8, rightW-usedW)

				metaPart := ""
				if meta != "" && !m.isCompact() && remW >= 26 {
					maxMeta := min(14, remW/3)
					metaPart = " (" + truncate(meta, maxMeta) + ")"
					remW = max(8, remW-lipgloss.Width(metaPart))
				}

				subjMax := min(12, max(6, remW-10))
				bodyText := truncate(fmt.Sprintf("%s: %s", truncate(it.Subject, subjMax), it.Title), remW)

				var lineB strings.Builder
				if isSel {
					lineB.WriteString(m.theme.RowSelected.Render(prefixNum))
				} else {
					lineB.WriteString(prefixNum)
				}
				lineB.WriteString(scoreStyle.Render(scoreStr))
				lineB.WriteByte(' ')
				lineB.WriteString(tagStyle.Render(tagStr))
				lineB.WriteByte(' ')
				lineB.WriteString(bodyStyle.Render(bodyText))
				if metaPart != "" {
					lineB.WriteString(m.theme.Muted.Render(metaPart))
				}
				if idx := itemIdxOf(expectedKind, it.ID, ""); idx >= 0 {
					rightBounds = append(rightBounds, relBound{itemIdx: idx, relY: len(rightLines)})
				}
				rightLines = append(rightLines, lineB.String())
			}
		}
		rightLines = append(rightLines, "")

		rightLines = append(rightLines, m.theme.SectionTitle.Render(truncate(m.tr.Dash.Exams, rightW)))
		if len(dash.UpcomingExams) == 0 {
			rightLines = append(rightLines, m.theme.StatusOK.Render(truncate(m.tr.Dash.NoExams, rightW)))
		} else {
			limit := min(3, len(dash.UpcomingExams))
			for i := range limit {
				ex := dash.UpcomingExams[i]
				cdText, cdStyle := m.theme.ExamCountdownStyle(ex.Date, ex.Prepared, now, m.tr)
				cdCell := fmt.Sprintf("%-12s", truncate(cdText, 12))
				remW := max(8, rightW-6-lipgloss.Width(cdCell)-1)
				subjMax := min(12, max(6, remW-8))
				examLine := truncate(fmt.Sprintf("%s — %s", truncate(ex.Subject, subjMax), ex.Title), remW)

				prefixMark := m.theme.Muted.Render("[ ] ")
				if ex.Prepared {
					prefixMark = m.theme.StatusOK.Render("[✓] ")
				}
				rightLines = append(rightLines, "  "+prefixMark+cdStyle.Render(cdCell)+" "+m.theme.RowNormal.Render(examLine))
			}
		}

		if len(dash.Overloads) > 0 {
			rightLines = append(rightLines, "", m.theme.Soon.Render(truncate(m.tr.Calendar.DashOverloadsSec, rightW)))
			limit := min(2, len(dash.Overloads))
			for i := range limit {
				ov := dash.Overloads[i]
				line := "  ⚠ " + fmt.Sprintf(m.tr.Calendar.OverloadLineFmt, ov.Date, ov.Exams, ov.Homeworks)
				rightLines = append(rightLines, m.theme.Urgent.Render(truncate(line, rightW)))
			}
		}
		rightLines = append(rightLines, "")
	}

	rightLines = append(rightLines, m.theme.SectionTitle.Render(truncate(m.tr.Dash.Focus, rightW)))
	if len(dash.RiskSubjects) == 0 {
		rightLines = append(rightLines, m.theme.StatusOK.Render(truncate(m.tr.Dash.AllSafe, rightW)))
	} else {
		topMarkLbl := domain.FormatGradeValue(spec.QuickMarks100[3], scale)
		for _, st := range dash.RiskSubjects {
			isSel := hasSel && selItem.kind == dashItemRiskSubject && selItem.subject == st.Subject
			subjW := min(15, max(8, rightW*32/100))
			avgPart := fmt.Sprintf("%s («%s»)", domain.FormatAverage(st.Average, scale), domain.FormatGradeValue(st.PeriodGrade100, scale))
			usedW := 4 + subjW + 1 + lipgloss.Width(avgPart) + 2
			remW := max(0, rightW-usedW)

			var lineB strings.Builder
			if isSel {
				lineB.WriteString(m.theme.RowSelected.Render("▸ • "))
				lineB.WriteString(m.theme.RowSelected.Render(fmt.Sprintf("%-*s", subjW, truncate(st.Subject, subjW-1))))
			} else {
				lineB.WriteString("  • ")
				lineB.WriteString(m.theme.RowNormal.Render(fmt.Sprintf("%-*s", subjW, truncate(st.Subject, subjW-1))))
			}
			lineB.WriteByte(' ')
			lineB.WriteString(m.theme.TierStyle(st.Tier).Render(avgPart))
			if remW >= 6 {
				lineB.WriteString("  ")
				switch {
				case st.PersonalGoal100 >= spec.MinGoal100 && !st.GoalMet && st.GoalNeedTop > 0:
					lineB.WriteString(m.theme.Soon.Render(truncate(fmt.Sprintf(m.tr.Dash.GoalMissFmt, domain.FormatGradeValue(st.PersonalGoal100, scale), st.GoalNeedTop, topMarkLbl), remW)))
				case st.Tier <= 1 && len(st.Targets) > 1 && st.Targets[1].NeedTop > 0:
					lineB.WriteString(m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.Dash.ToTargetFmt, domain.FormatGradeValue(st.Targets[1].TargetGrade100, scale), st.Targets[1].NeedTop, topMarkLbl), remW)))
				case st.Tier == 2 && len(st.Targets) > 2 && st.Targets[2].NeedTop > 0:
					lineB.WriteString(m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.Dash.ToTargetFmt, domain.FormatGradeValue(st.Targets[2].TargetGrade100, scale), st.Targets[2].NeedTop, topMarkLbl), remW)))
				}
			}
			if idx := itemIdxOf(dashItemRiskSubject, 0, st.Subject); idx >= 0 {
				rightBounds = append(rightBounds, relBound{itemIdx: idx, relY: len(rightLines)})
			}
			rightLines = append(rightLines, lineB.String())
		}
	}

	topStr := top.String()
	leftStr := strings.Join(leftLines, "\n")
	rightStr := strings.Join(rightLines, "\n")

	// Compute absolute screen bounds inside Box (border=1, padding top=1, left=2 -> +3 X, +2 Y).
	baseX := layoutLeftPad + 3
	colsBaseY := m.contentStartY() + 2 + lipgloss.Height(topStr) + 1
	bounds := make([]dashRowBound, 0, len(leftBounds)+len(rightBounds))
	if sideBySide {
		for _, lb := range leftBounds {
			bounds = append(bounds, dashRowBound{itemIdx: lb.itemIdx, x0: baseX, x1: baseX + 42, y: colsBaseY + lb.relY})
		}
		for _, rb := range rightBounds {
			bounds = append(bounds, dashRowBound{itemIdx: rb.itemIdx, x0: baseX + 44, x1: baseX + 44 + rightW, y: colsBaseY + rb.relY})
		}
	} else {
		for _, lb := range leftBounds {
			bounds = append(bounds, dashRowBound{itemIdx: lb.itemIdx, x0: baseX, x1: baseX + innerW, y: colsBaseY + lb.relY})
		}
		rightBaseY := colsBaseY + len(leftLines) + 1
		for _, rb := range rightBounds {
			bounds = append(bounds, dashRowBound{itemIdx: rb.itemIdx, x0: baseX, x1: baseX + innerW, y: rightBaseY + rb.relY})
		}
	}

	var out strings.Builder
	out.WriteString(topStr)
	out.WriteString("\n\n")
	if sideBySide {
		leftCol := lipgloss.NewStyle().Width(44).PaddingRight(2).Render(leftStr)
		rightCol := lipgloss.NewStyle().Width(rightW).Render(rightStr)
		out.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, leftCol, rightCol))
	} else {
		out.WriteString(leftStr)
		out.WriteString("\n\n")
		out.WriteString(rightStr)
	}

	return m.theme.Box.Width(totalW).Render(out.String()), bounds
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
			taskDesc += " 🔗"
		}
		mins := focusByTarget[domain.StudyTargetKey{Kind: domain.TargetKindHW, ID: h.ID}]
		switch {
		case mins > 0 && h.EstMinutes > 0:
			taskDesc = fmt.Sprintf("%s [⏱ %s/%s]", taskDesc, m.tr.FormatDuration(mins), m.tr.FormatDuration(h.EstMinutes))
		case mins > 0:
			taskDesc = fmt.Sprintf("%s [⏱ %s]", taskDesc, m.tr.FormatDuration(mins))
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
			desc = fmt.Sprintf("%s [⏱ %s]", desc, m.tr.FormatDuration(mins))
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

func (m Model) formatCompactTarget(req domain.TargetRequirement, scale string) (string, *lipgloss.Style) {
	if req.Reached {
		st := m.theme.StatusOK
		return m.tr.Calc.ReachedTag, &st
	}
	if req.NeedTop > 0 {
		return fmt.Sprintf("+%d×«%s»", req.NeedTop, domain.FormatGradeValue(req.TopMark100, scale)), nil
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
	t := m.diary.EffectiveYearConfig(m.periodFilter).Thresholds
	if compact {
		header := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(2).Render(""),
			lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.Cols.Subject, subjW-1)),
			lipgloss.NewStyle().Width(avgW).Render(truncate(m.tr.Cols.Avg, avgW-1)),
			lipgloss.NewStyle().Width(finalW).Render(truncate(m.tr.Cols.Final, finalW-1)),
			lipgloss.NewStyle().Width(driftW).Render(truncate(m.tr.Cols.Drift, driftW-1)),
			lipgloss.NewStyle().Width(toTopW).Render(truncate(fmt.Sprintf(m.tr.Cols.ToFmt, t[2]), toTopW-1)),
			lipgloss.NewStyle().Width(trendW).Render(truncate(m.tr.Cols.Trend, trendW-1)),
		)
		return m.theme.TableHeader.Render(header)
	}
	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(subjW).Render(m.tr.Cols.Subject),
		lipgloss.NewStyle().Width(avgW).Render(m.tr.Cols.Avg),
		lipgloss.NewStyle().Width(finalW).Render(m.tr.Cols.Final),
		lipgloss.NewStyle().Width(driftW).Render(m.tr.Cols.Drift),
		lipgloss.NewStyle().Width(10).Render(truncate(fmt.Sprintf(m.tr.Cols.ToFmt, t[0]), 9)),
		lipgloss.NewStyle().Width(10).Render(truncate(fmt.Sprintf(m.tr.Cols.ToFmt, t[1]), 9)),
		lipgloss.NewStyle().Width(toTopW).Render(truncate(fmt.Sprintf(m.tr.Cols.ToFmt, t[2]), toTopW-1)),
		lipgloss.NewStyle().Width(trendW).Render(m.tr.Cols.Trend),
		lipgloss.NewStyle().Width(14).Render(m.tr.Cols.Progress),
	)
	return m.theme.TableHeader.Render(header)
}

func (m Model) renderStats() string {
	if m.statsCompare {
		return m.renderStatsCompare()
	}
	if m.statsMatrix {
		return m.renderStatsMatrix()
	}

	var b strings.Builder
	now := m.now()
	yc := m.diary.EffectiveYearConfig(m.periodFilter)
	scale := yc.GradingScale
	spec := yc.ScaleSpec()
	stats := m.visibleSubjectStats(now)
	compact, subjW, avgW, finalW, driftW, toTopW, trendW := m.statsColWidths()
	maxLine := m.availableContentWidth()

	totalGrades := 0
	var sumW, totW int64
	for _, s := range stats {
		totalGrades += s.Count
		sumW += s.WeightedSum
		totW += s.TotalWeight
	}
	summaryAvg := 0.0
	if totW > 0 {
		summaryAvg = float64(sumW) / (float64(totW) * 100.0)
	}

	summary := fmt.Sprintf(
		m.tr.Stats.SummaryFmt,
		m.tr.PeriodLabel(m.periodFilter, yc.PeriodMode), totalGrades,
		domain.FormatAverage(summaryAvg, scale),
		m.tr.Stats.SortLabels[m.statsSort],
		m.draftsStateLabel(),
	)
	if cg := domain.CreditWeightedGPA(stats, yc); cg.Valid {
		summary += " • " + fmt.Sprintf(m.tr.Dash.CreditGPAFmt, domain.FormatAverage(cg.Avg, scale), domain.FormatCredits(cg.TotalCredits), cg.CoveredSubjects, cg.TotalSubjects)
	}
	b.WriteString(lipgloss.NewStyle().Bold(true).Render(truncate(summary, maxLine)))
	b.WriteString("\n\n")

	if len(stats) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.Stats.NoStats))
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
		finalMark := fmt.Sprintf("«%s»", domain.FormatGradeValue(s.PeriodGrade100, scale))
		if s.Frozen {
			finalMark += "*"
		}
		tTopText, tTopStyle := m.formatCompactTarget(s.Targets[2], scale)

		if compact {
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(subjW, sel, nil).Render(truncate(s.Subject, max(4, subjW-2))),
				m.theme.Cell(avgW, sel, nil).Render(truncate(domain.FormatAverage(s.Average, scale), avgW-1)),
				m.theme.Cell(finalW, sel, &tierStyle).Render(truncate(finalMark, finalW)),
				m.theme.Cell(driftW, sel, &driftStyle).Render(truncate(driftText, max(3, driftW-1))),
				m.theme.Cell(toTopW, sel, tTopStyle).Render(truncate(tTopText, max(4, toTopW-1))),
				m.theme.Cell(trendW, sel, &tierStyle).Render(truncate(Sparkline(s.Trend100, scale), max(4, trendW-1))),
			)
			b.WriteString(row)
			b.WriteByte('\n')
			continue
		}

		filled := int(domain.ScaleNormRatio(s.Average, scale) * 12)
		filled = max(0, min(12, filled))
		bar := strings.Repeat("█", filled) + strings.Repeat("░", 12-filled)
		t1Text, t1Style := m.formatCompactTarget(s.Targets[0], scale)
		t2Text, t2Style := m.formatCompactTarget(s.Targets[1], scale)

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(subjW, sel, nil).Render(truncate(s.Subject, subjW-2)),
			m.theme.Cell(avgW, sel, nil).Render(truncate(domain.FormatAverage(s.Average, scale), avgW-1)),
			m.theme.Cell(finalW, sel, &tierStyle).Render(truncate(finalMark, finalW)),
			m.theme.Cell(driftW, sel, &driftStyle).Render(driftText),
			m.theme.Cell(10, sel, t1Style).Render(truncate(t1Text, 9)),
			m.theme.Cell(10, sel, t2Style).Render(truncate(t2Text, 9)),
			m.theme.Cell(toTopW, sel, tTopStyle).Render(truncate(tTopText, toTopW-1)),
			m.theme.Cell(trendW, sel, &tierStyle).Render(Sparkline(s.Trend100, scale)),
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
		if meta, ok := m.diary.GetSubject(selectedSubj); ok && meta.HasMetadata() {
			var parts []string
			if selectedStat.PersonalGoal100 >= spec.MinGoal100 {
				goalLbl := domain.FormatGradeValue(selectedStat.PersonalGoal100, scale)
				switch {
				case selectedStat.GoalMet:
					parts = append(parts, fmt.Sprintf(m.tr.Dash.GoalMetTag, goalLbl))
				case selectedStat.GoalNeedTop > 0:
					parts = append(parts, fmt.Sprintf(m.tr.Dash.GoalMissFmt, goalLbl, selectedStat.GoalNeedTop, domain.FormatGradeValue(spec.QuickMarks100[3], scale)))
				default:
					parts = append(parts, fmt.Sprintf("%s «%s»: %s", m.tr.Cols.Target, goalLbl, m.tr.Calc.Unreachable))
				}
			}
			if meta.Credits > 0 {
				parts = append(parts, fmt.Sprintf(m.tr.SubjectCard.CreditsBadgeFmt, domain.FormatCredits(meta.Credits)))
			}
			if domain.NormalizeSyllabusMode(meta.SyllabusMode) == domain.SyllabusModeCategories {
				parts = append(parts, m.tr.SubjectCard.SyllabusBadgeFmt)
			}
			if meta.DropLowest > 0 {
				parts = append(parts, fmt.Sprintf(m.tr.SubjectCard.DropBadgeFmt, meta.DropLowest))
			}
			if meta.Teacher != "" {
				parts = append(parts, fmt.Sprintf("%s: %s", m.tr.Cols.Teacher, meta.Teacher))
			}
			if meta.Notes != "" {
				parts = append(parts, meta.Notes)
			}
			line := fmt.Sprintf(m.tr.Stats.SubjectNoteLine, selectedSubj, strings.Join(parts, " • "))
			b.WriteString(m.theme.RowNormal.Render(truncate(line, maxLine)))
		} else {
			b.WriteString(m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.Stats.NoSubjectNote, selectedSubj), maxLine)))
		}
		b.WriteByte('\n')

		analyticsParts := []string{
			fmt.Sprintf(m.tr.Stats.DriftAlertLineFmt, selectedSubj, selectedStat.AvgWeight, selectedStat.HeavyWeightPct),
		}
		if selectedStat.HasDrift {
			analyticsParts = append(analyticsParts, fmt.Sprintf(m.tr.Stats.WeightProfileFmt,
				selectedStat.Drift30d,
				domain.FormatAverage(selectedStat.Recent30dAvg, scale),
				domain.FormatAverage(selectedStat.PriorAvg, scale),
			))
		}
		if len(selectedStat.Anomalies) > 0 {
			w := selectedStat.Anomalies[0]
			analyticsParts = append(analyticsParts, fmt.Sprintf(m.tr.Stats.AnomalyTagFmt,
				len(selectedStat.Anomalies),
				domain.FormatGradeValue(w.Value100, scale),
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
			b.WriteString(m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.Grades.CatBreakdownLineFmt, selectedSubj, strings.Join(catParts, " • ")), maxLine)))
			b.WriteByte('\n')
		}
	}

	b.WriteByte('\n')
	b.WriteString(m.renderWeeklyChart(selectedSubj))
	b.WriteByte('\n')

	return b.String()
}

func (m Model) renderStatsCompare() string {
	yc := m.diary.ActiveYearConfig()
	scale := yc.GradingScale
	pA, pB := m.comparePeriodPair()
	rows := m.diary.ComparePeriods(pA, pB, m.includeDrafts, m.now())
	maxLine := m.availableContentWidth()

	var b strings.Builder
	title := fmt.Sprintf(m.tr.Stats.CompareTitleFmt, m.tr.PeriodShort(pA, yc.PeriodMode), m.tr.PeriodShort(pB, yc.PeriodMode))
	b.WriteString(m.theme.SectionTitle.Render(truncate(title, maxLine)))
	b.WriteString("\n\n")

	if len(rows) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.Stats.CompareEmpty))
		return b.String()
	}

	subjW := min(22, max(12, maxLine-36))
	hdr := m.theme.TableHeader.Render(lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.Cols.Subject, subjW-1)),
		lipgloss.NewStyle().Width(10).Render(m.tr.PeriodShort(pA, yc.PeriodMode)),
		lipgloss.NewStyle().Width(10).Render(m.tr.PeriodShort(pB, yc.PeriodMode)),
		lipgloss.NewStyle().Width(12).Render(m.tr.Cols.Delta),
	))
	b.WriteString(hdr)
	b.WriteByte('\n')

	start, end := visibleWindow(len(rows), m.statCursor, m.statsMaxRows())
	for i := start; i < end; i++ {
		r := rows[i]
		sel := i == m.statCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		aStr, bStr, dStr := "—", "—", "—"
		dStyle := m.theme.Muted
		if r.HasA {
			aStr = domain.FormatAverage(r.AvgA, scale)
		}
		if r.HasB {
			bStr = domain.FormatAverage(r.AvgB, scale)
		}
		if r.HasA && r.HasB {
			switch {
			case r.Delta > 0.005:
				dStr = fmt.Sprintf("%+.2f ↑", r.Delta)
				dStyle = m.theme.StatusOK
			case r.Delta < -0.005:
				dStr = fmt.Sprintf("%+.2f ↓", r.Delta)
				dStyle = m.theme.StatusErr
			default:
				dStr = "0.00 →"
			}
		}
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(subjW, sel, nil).Render(truncate(r.Subject, max(6, subjW-2))),
			m.theme.Cell(10, sel, nil).Render(aStr),
			m.theme.Cell(10, sel, nil).Render(bStr),
			m.theme.Cell(12, sel, &dStyle).Render(dStr),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}
	return b.String()
}

func (m Model) statsMatrixColWidths() (compact bool, subjW, pW, yrW, annW, goalW int) {
	avail := m.availableContentWidth()
	yc := m.diary.ActiveYearConfig()
	pCount := yc.PeriodCount()

	if !m.isCompact() {
		pW = 13
		if yc.GradingScale == domain.Scale100 {
			pW = 15
		}
		yrW, annW, goalW = 9, 8, 9
		fixed := 2 + pCount*pW + yrW + annW + goalW
		if fixed+16 <= avail {
			return false, min(20, avail-fixed), pW, yrW, annW, goalW
		}
		yrW, annW, goalW = 8, 7, 8
		pW = max(10, (avail-2-14-yrW-annW-goalW)/max(1, pCount))
		return false, 14, pW, yrW, annW, goalW
	}
	if avail >= 61 {
		pW = 6
		if yc.GradingScale == domain.Scale100 {
			pW = 7
		}
		subjW = max(10, min(15, avail-2-pCount*pW-7-6-7))
		return true, subjW, pW, 7, 6, 7
	}
	pW = 5
	if yc.GradingScale == domain.Scale100 {
		pW = 6
	}
	subjW = max(8, min(11, avail-2-pCount*pW-6-5))
	return true, subjW, pW, 6, 5, 0
}

func (m Model) statsMatrixTableHeader() string {
	_, subjW, pW, yrW, annW, goalW := m.statsMatrixColWidths()
	yc := m.diary.ActiveYearConfig()
	pCount := yc.PeriodCount()
	cols := []string{
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.Cols.Subject, subjW-1)),
	}
	for i := range pCount {
		cols = append(cols, lipgloss.NewStyle().Width(pW).Render(m.tr.PeriodShort(i+1, yc.PeriodMode)))
	}
	cols = append(cols,
		lipgloss.NewStyle().Width(yrW).Render(truncate(m.tr.Cols.YearAvg, yrW-1)),
		lipgloss.NewStyle().Width(annW).Render(truncate(m.tr.Cols.Annual, annW-1)),
	)
	if goalW > 0 {
		cols = append(cols, lipgloss.NewStyle().Width(goalW).Render(truncate(m.tr.Cols.Target, goalW-1)))
	}
	return m.theme.TableHeader.Render(lipgloss.JoinHorizontal(lipgloss.Top, cols...))
}

func (m Model) renderStatsMatrix() string {
	var b strings.Builder
	yc := m.diary.ActiveYearConfig()
	scale := yc.GradingScale
	spec := yc.ScaleSpec()
	rows := m.visibleAnnualMatrix()
	compact, subjW, pW, yrW, annW, goalW := m.statsMatrixColWidths()
	maxLine := m.availableContentWidth()

	// Bug #15 fix: explicitly display both Finals avg and Weighted year avg.
	finalsAvg, weightedAvg := domain.AnnualSummaryAverages(rows)

	summary := fmt.Sprintf(
		m.tr.Stats.MatrixHeaderFmt,
		m.tr.PeriodModeLabel(yc.PeriodMode),
		len(rows),
		domain.FormatAverage(finalsAvg, scale),
		domain.FormatAverage(weightedAvg, scale),
		m.draftsStateLabel(),
	)
	if annCG := domain.AnnualCreditGPA(rows, yc); annCG.Valid {
		summary += " • " + fmt.Sprintf(m.tr.Dash.CreditGPAFmt, domain.FormatAverage(annCG.Avg, scale), domain.FormatCredits(annCG.TotalCredits), annCG.CoveredSubjects, annCG.TotalSubjects)
	}
	b.WriteString(lipgloss.NewStyle().Bold(true).Render(truncate(summary, maxLine)))
	b.WriteString("\n\n")

	if len(rows) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.Stats.NoStats))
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

		cols := make([]string, 0, len(r.Periods)+5)
		cols = append(cols,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(subjW, sel, nil).Render(truncate(r.Subject, max(4, subjW-2))),
		)
		for _, c := range r.Periods {
			if !c.HasData && !c.Frozen {
				st := m.theme.Muted
				cols = append(cols, m.theme.Cell(pW, sel, &st).Render("—"))
				continue
			}
			cellScale := c.GradingScale
			if cellScale == "" {
				cellScale = scale
			}
			st := m.theme.TierStyle(c.Tier)
			lock := ""
			if c.Frozen {
				lock = "*"
			}
			mark := domain.FormatGradeValue(c.PeriodGrade100, cellScale)
			valText := fmt.Sprintf("%s%s (%s)", mark, lock, domain.FormatAverage(c.Average, cellScale))
			if compact {
				if pW <= 6 && cellScale == domain.Scale100 {
					valText = fmt.Sprintf("%s%s", mark, lock)
				} else {
					valText = fmt.Sprintf("«%s»%s", mark, lock)
				}
			}
			cols = append(cols, m.theme.Cell(pW, sel, &st).Render(truncate(valText, max(4, pW-1))))
		}

		if r.HasAnnual {
			annStyle := m.theme.TierStyle(r.AnnualTier)
			annVal := fmt.Sprintf("«%s»", domain.FormatGradeValue(r.AnnualGrade100, scale))
			if compact && scale == domain.Scale100 && annW <= 6 {
				annVal = domain.FormatGradeValue(r.AnnualGrade100, scale)
			}
			cols = append(cols,
				m.theme.Cell(yrW, sel, nil).Render(truncate(domain.FormatAverage(r.YearWeighted, scale), yrW-1)),
				m.theme.Cell(annW, sel, &annStyle).Render(truncate(annVal, annW)),
			)
		} else {
			mu := m.theme.Muted
			cols = append(cols,
				m.theme.Cell(yrW, sel, &mu).Render("—"),
				m.theme.Cell(annW, sel, &mu).Render("—"),
			)
		}

		if goalW > 0 {
			goalText := "—"
			goalAccent := m.theme.Muted
			if r.HasAnnual && r.PersonalGoal100 >= spec.MinGoal100 {
				gLbl := domain.FormatGradeValue(r.PersonalGoal100, scale)
				if r.AnnualGrade100 >= r.PersonalGoal100 {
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
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(rows))))
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(truncate(m.tr.Stats.MatrixFooterFmt, maxLine)))
	b.WriteByte('\n')
	return b.String()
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
			lipgloss.NewStyle().Width(numW).Render(m.tr.Cols.Num),
			lipgloss.NewStyle().Width(timeW).Render(truncate(m.tr.Cols.Time, timeW-1)),
			lipgloss.NewStyle().Width(subjW).Render(truncate(m.tr.Cols.Subject, subjW-1)),
			lipgloss.NewStyle().Width(roomW).Render(truncate(m.tr.Cols.Room, roomW-1)),
		)
		return m.theme.TableHeader.Render(header)
	}
	header := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Width(numW).Render(m.tr.Cols.Num),
		lipgloss.NewStyle().Width(timeW).Render(m.tr.Cols.Time),
		lipgloss.NewStyle().Width(weekW).Render(m.tr.Cols.Week),
		lipgloss.NewStyle().Width(subjW).Render(m.tr.Cols.Subject),
		lipgloss.NewStyle().Width(roomW).Render(m.tr.Cols.Room),
	)
	return m.theme.TableHeader.Render(header)
}

// renderScheduleGrid renders the Weekly Matrix Grid (Bells 1..N × Mon..Sat, Part III.2).
func (m Model) renderScheduleGrid() string {
	now := m.now()
	availW := m.availableContentWidth()
	bells := m.diary.ActiveBells()
	live := m.cachedLiveLessonStatus(now)
	todayIdx := int(now.In(time.Local).Weekday()) - 1

	var b strings.Builder
	title := fmt.Sprintf(m.tr.Schedule.GridTitleFmt, m.tr.Schedule.WeekParityLabels[m.scheduleWeek])
	b.WriteString(m.theme.SectionTitle.Render(truncate(title, availW)))
	b.WriteString("\n\n")

	timeColW := 9
	dayColW := max(7, (availW-timeColW)/domain.WeekdayCount)
	hdrCols := make([]string, 0, domain.WeekdayCount+1)
	hdrCols = append(hdrCols, lipgloss.NewStyle().Width(timeColW).Render(m.tr.Cols.Time))
	for dIdx := range domain.WeekdayCount {
		lbl := m.tr.Nav.ShortWeekdays[dIdx]
		if dIdx == todayIdx {
			lbl = "•" + lbl + "•"
		}
		hdrCols = append(hdrCols, lipgloss.NewStyle().Width(dayColW).Render(truncate(lbl, dayColW-1)))
	}
	b.WriteString(m.theme.TableHeader.Render(lipgloss.JoinHorizontal(lipgloss.Top, hdrCols...)))
	b.WriteByte('\n')

	// Build slot times from ActiveBells + any custom start times present in schedule.
	slotStarts := make([]string, 0, len(bells)+4)
	slotSeen := make(map[string]bool)
	for _, bs := range bells {
		slotStarts = append(slotStarts, bs.StartTime)
		slotSeen[bs.StartTime] = true
	}
	for day := range domain.WeekdayCount {
		for _, l := range m.diary.LessonsForDay(day, m.scheduleWeek) {
			if !slotSeen[l.StartTime] {
				slotStarts = append(slotStarts, l.StartTime)
				slotSeen[l.StartTime] = true
			}
		}
	}

	// Lookup matrix: [day][startTime] -> lessons
	grid := make([][]domain.Lesson, domain.WeekdayCount)
	for day := range domain.WeekdayCount {
		grid[day] = m.diary.LessonsForDay(day, m.scheduleWeek)
	}

	for _, start := range slotStarts {
		num := m.diary.LessonBellNumber(start)
		tLbl := start
		if num > 0 {
			tLbl = fmt.Sprintf("%d %s", num, start)
		}
		rowCols := make([]string, 0, domain.WeekdayCount+1)
		rowCols = append(rowCols, m.theme.Muted.Width(timeColW).Render(truncate(tLbl, timeColW-1)))

		for day := range domain.WeekdayCount {
			var matched []domain.Lesson
			for _, l := range grid[day] {
				if l.StartTime == start {
					matched = append(matched, l)
				}
			}
			cellText := "—"
			cellStyle := m.theme.Muted
			if len(matched) == 1 {
				l := matched[0]
				cellText = l.Subject
				if l.Room != "" && dayColW >= 12 {
					cellText = fmt.Sprintf("%s (%s)", truncate(l.Subject, dayColW-6), l.Room)
				}
				cellStyle = m.theme.RowNormal
				if day == todayIdx && live.State == domain.LiveLessonInClass && live.CurrentLesson != nil && live.CurrentLesson.ID == l.ID {
					cellStyle = m.theme.StatusOK
				} else if l.WeekParity != domain.WeekAll {
					cellStyle = m.theme.Soon
				}
			} else if len(matched) > 1 {
				cellText = fmt.Sprintf("! %s/%s", truncate(matched[0].Subject, 4), truncate(matched[1].Subject, 4))
				cellStyle = m.theme.Urgent
			}
			rowCols = append(rowCols, cellStyle.Width(dayColW).Render(truncate(cellText, max(4, dayColW-1))))
		}
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, rowCols...))
		b.WriteByte('\n')
	}

	if conflicts := m.cachedScheduleConflicts(); len(conflicts) > 0 {
		first := conflicts[0]
		summary := fmt.Sprintf(m.tr.Calendar.ConflictLineFmt, m.tr.Nav.ShortWeekdays[first.Day], first.StartTime, first.LessonA.Subject, first.LessonB.Subject)
		b.WriteByte('\n')
		b.WriteString(m.theme.Urgent.Render(truncate(fmt.Sprintf(m.tr.Calendar.ConflictBannerFmt, len(conflicts), summary), availW)))
		b.WriteByte('\n')
	}
	return b.String()
}

func (m Model) renderSchedule() string {
	if m.scheduleGrid {
		return m.renderScheduleGrid()
	}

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
		b.WriteString(m.theme.Muted.Render(m.tr.Stats.NoLessons))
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
			lessonNum := i + 1
			if bellNum := m.diary.LessonBellNumber(l.StartTime); bellNum > 0 {
				lessonNum = bellNum
			}
			numLabel := fmt.Sprintf("%d.", lessonNum)
			if compact {
				subjText := l.Subject
				if l.WeekParity != domain.WeekAll {
					subjText = fmt.Sprintf("%s [%s]", l.Subject, m.tr.Schedule.WeekParityShort[l.WeekParity])
				}
				row := lipgloss.JoinHorizontal(lipgloss.Top,
					m.theme.Cell(2, sel, nil).Render(prefix),
					m.theme.Cell(numW, sel, nil).Render(numLabel),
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
				weekText = m.tr.Schedule.WeekParityShort[l.WeekParity]
				weekStyle = m.theme.Soon
			}
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(numW, sel, nil).Render(numLabel),
				m.theme.Cell(timeW, sel, nil).Render(timeRange),
				m.theme.Cell(weekW, sel, &weekStyle).Render(weekText),
				m.theme.Cell(subjW, sel, nil).Render(truncate(l.Subject, subjW-2)),
				m.theme.Cell(roomW, sel, nil).Render(truncate(room, roomW-2)),
			)
			b.WriteString(row)
			b.WriteByte('\n')
		}

		if end < len(lessons) || start > 0 {
			b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(lessons))))
			b.WriteByte('\n')
		}
	}

	if gaps := m.diary.ScheduleGapsForDay(m.dayCursor, m.scheduleWeek, domain.DefaultScheduleGapMinMinutes); len(gaps) > 0 {
		parts := make([]string, 0, len(gaps))
		for _, g := range gaps {
			parts = append(parts, fmt.Sprintf(m.tr.Schedule.GapItemFmt, g.StartTime, g.EndTime, m.tr.FormatDuration(g.Minutes)))
		}
		b.WriteByte('\n')
		b.WriteString(m.theme.TierStyle(2).Render(truncate(fmt.Sprintf(m.tr.Schedule.GapsBannerFmt, strings.Join(parts, " • ")), m.availableContentWidth())))
		b.WriteByte('\n')
	}

	if conflicts := m.cachedScheduleConflicts(); len(conflicts) > 0 {
		first := conflicts[0]
		summary := fmt.Sprintf(m.tr.Calendar.ConflictLineFmt, m.tr.Nav.ShortWeekdays[first.Day], first.StartTime, first.LessonA.Subject, first.LessonB.Subject)
		b.WriteByte('\n')
		b.WriteString(m.theme.Urgent.Render(truncate(fmt.Sprintf(m.tr.Calendar.ConflictBannerFmt, len(conflicts), summary), m.availableContentWidth())))
		b.WriteByte('\n')
	}

	return b.String()
}

func (m Model) renderSettings() string {
	var b strings.Builder
	study := m.cachedStudyAnalytics(m.now())
	yc := m.diary.ActiveYearConfig()

	notifyLabel := m.tr.Nav.NoWord
	if m.diary.Settings.Notifications && m.notifyFn != nil {
		notifyLabel = m.tr.Nav.YesWord
	}
	confirmLabel := m.tr.Nav.NoWord
	if m.appCfg.ConfirmDestructive {
		confirmLabel = m.tr.Nav.YesWord
	}

	dailyGoalStr := m.tr.Nav.NoWord
	if m.diary.Settings.FocusDailyGoalMin > 0 {
		dailyGoalStr = m.tr.FormatDuration(m.diary.Settings.FocusDailyGoalMin)
	}
	weeklyGoalStr := m.tr.Nav.NoWord
	if m.diary.Settings.FocusWeeklyGoalMin > 0 {
		weeklyGoalStr = m.tr.FormatDuration(m.diary.Settings.FocusWeeklyGoalMin)
	}
	cfgPath := m.cfgStatus.Path
	if cfgPath == "" {
		cfgPath = config.FilePath()
	}
	if cfgPath == "" {
		cfgPath = "~/.config/ediary/config.json"
	}
	cfgState := m.tr.Settings.ConfigDefault
	if m.cfgStatus.Warning != "" {
		cfgState = fmt.Sprintf(m.tr.Settings.ConfigWarning, truncate(m.cfgStatus.Warning, 42))
	} else if m.cfgStatus.Loaded {
		cfgState = m.tr.Settings.ConfigLoaded
	}

	tgTok, fromCfg := m.appCfg.ResolveTelegramToken()
	tgStatus := m.tr.TGSettings.TokenNotSet
	if tgTok != "" {
		tag := m.tr.TGSettings.TokenEnvTag
		if fromCfg {
			tag = m.tr.TGSettings.TokenConfigTag
		}
		tgStatus = config.MaskToken(tgTok) + " " + tag
	}

	metaCount := 0
	for _, s := range m.diary.SubjectsForActiveYear() {
		if s.HasMetadata() {
			metaCount++
		}
	}

	b.WriteString(m.theme.SectionTitle.Render(fmt.Sprintf(m.tr.Settings.TitleFmt, Version)))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, m.tr.Settings.Owner, m.diary.Owner)
	storePath, storeKind := ":memory:", "memory"
	if m.store != nil {
		storePath, storeKind = m.store.Path(), m.store.Kind()
	}
	fmt.Fprintf(&b, m.tr.Settings.Storage, storePath, storeKind)
	fmt.Fprintf(&b, m.tr.Settings.ConfigPath, cfgPath, cfgState)
	fmt.Fprintf(&b, m.tr.Settings.ActiveYear, m.diary.ActiveYear(), m.diary.OperationalYear())
	fmt.Fprintf(&b, m.tr.Settings.PeriodMode, m.tr.PeriodModeLabel(yc.PeriodMode))
	fmt.Fprintf(&b, m.tr.Settings.PeriodWeights, formatPeriodWeights(yc))
	fmt.Fprintf(&b, m.tr.Settings.GradingScale, m.tr.GradingScaleLabel(yc.GradingScale))
	fmt.Fprintf(&b, m.tr.Settings.Theme, m.theme.Name)
	fmt.Fprintf(&b, m.tr.Settings.Language, m.tr.LangName)
	fmt.Fprintf(&b, m.tr.Settings.WeightProfile, m.tr.WeightProfileLabel(m.diary.Settings.WeightProfile))
	fmt.Fprintf(&b, m.tr.Settings.LessonDur, m.diary.Settings.LessonDurationMin)
	fmt.Fprintf(&b, m.tr.Settings.FocusGoals, dailyGoalStr, weeklyGoalStr)
	fmt.Fprintf(&b, m.tr.Settings.Notify, notifyLabel)
	fmt.Fprintf(&b, m.tr.Settings.TelegramLine, tgStatus)
	fmt.Fprintf(&b, m.tr.Settings.ConfirmLine, confirmLabel)
	fmt.Fprintf(&b, m.tr.Settings.ThreshFmt, yc.Thresholds[0], yc.Thresholds[1], yc.Thresholds[2])
	fmt.Fprintf(&b, m.tr.Settings.UndoRedo, m.undoCount(), m.redoCount())
	fmt.Fprintf(&b, m.tr.Settings.Subjects, len(m.diary.SubjectsForActiveYear()))
	fmt.Fprintf(&b, m.tr.Settings.Notes, metaCount)
	fmt.Fprintf(&b, m.tr.Settings.Snapshots, m.diary.ActiveYearSnapshotsCount(), yc.PeriodCount())
	fmt.Fprintf(&b, m.tr.Settings.StudyTotals, m.tr.FormatDuration(study.TotalMinutes), study.TotalCount)

	b.WriteString(m.theme.Muted.Render(m.tr.Settings.Hint1))
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(m.tr.Settings.Hint2))

	return m.theme.Box.Width(m.boxWidth(92)).Render(strings.TrimRight(b.String(), "\n"))
}
