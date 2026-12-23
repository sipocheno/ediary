package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/i18n"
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
	nowLocal := now
	dash := m.cachedDashboard(now)
	allItems := m.dashboardInteractiveItems(now)
	selItem, hasSel := m.selectedDashItem(now)
	yc := m.diary.EffectiveYearConfig(m.periodFilter)
	scale := yc.GradingScale
	spec := yc.ScaleSpec()

	totalW := m.fullWidth()
	innerW := max(20, totalW-6)

	sideBySide := totalW >= 96
	leftW := innerW
	rightW := innerW
	if sideBySide {
		leftW = min(56, max(40, (innerW*42)/100))
		rightW = max(30, innerW-leftW-2)
	}

	itemIdxOf := func(kind dashItemKind, id int, subj string) int {
		for idx, it := range allItems {
			if it.kind != kind {
				continue
			}
			if kind == dashItemRiskSubject {
				if it.subject == subj {
					return idx
				}
			} else if it.id == id {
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
	health := m.diary.ComputeAcademicHealth(m.periodFilter, m.includeDrafts, m.diary.Settings.FocusDailyGoalMin, m.diary.Settings.FocusWeeklyGoalMin, m.appCfg.AttendanceWarnThreshold, now)
	healthTier := 3
	if health.Score < 50 {
		healthTier = 0
	} else if health.Score < 70 {
		healthTier = 1
	} else if health.Score < 85 {
		healthTier = 2
	}
	healthLbl := fmt.Sprintf("Health %d/100 (%s)", health.Score, health.Grade)
	if m.diary.Settings.Language == i18n.LangRU {
		healthLbl = fmt.Sprintf("Индекс %d/100 (%s)", health.Score, health.Grade)
	}
	top.WriteString("  •  ")
	top.WriteString(m.theme.TierStyle(healthTier).Render(healthLbl))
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
		top.WriteString(wlStyle.Render(truncate("~ "+wlText, innerW)))
	}
	if !dash.IsArchiveYear && m.diary != nil && !m.diary.HasWeeklyReviewForWeek(nowLocal) {
		top.WriteByte('\n')
		top.WriteString(m.theme.Soon.Render(truncate("◎ "+m.tr.WeeklyReview.DashBanner, innerW)))
	}

	if m.diary.Settings.FocusDailyGoalMin > 0 || m.diary.Settings.FocusWeeklyGoalMin > 0 {
		barW := 10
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
			top.WriteString(st.Render(truncate("● "+strings.Join(goalParts, "  •  "), innerW)))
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
		top.WriteString(m.theme.StatusOK.Render(truncate("* "+fmt.Sprintf(m.tr.Bells.HolidayDashFmt, dash.LiveLesson.HolidayName), innerW)))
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
			top.WriteString(m.theme.Soon.Render("~ " + truncate(line, max(16, innerW-2))))
		case domain.LiveLessonUpcoming:
			line := fmt.Sprintf(m.tr.Bells.UpcomingDashFmt, dash.LiveLesson.MinutesLeft, m.tr.FormatLessonShort(dash.LiveLesson.NextLessonNumber, dash.LiveLesson.NextLesson.Subject), dash.LiveLesson.NextLesson.StartTime)
			top.WriteByte('\n')
			top.WriteString(m.theme.TierStyle(2).Render("» " + truncate(line, max(16, innerW-2))))
		}
	}

	// Measure topStr with explicit innerW wrapping so mouse Y-offsets stay exact on narrow viewports.
	topStr := lipgloss.NewStyle().Width(innerW).Render(top.String())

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
		barLen := min(24, max(6, leftW-21))
		for _, bk := range dash.Buckets {
			pct := (bk.Count * 100) / bucketsTotal
			filled := (pct * barLen) / 100
			bar := strings.Repeat("█", filled) + strings.Repeat("░", barLen-filled)
			st := m.theme.TierStyle(bk.Tier)
			lblCell := lipgloss.NewStyle().Width(7).Render(truncate(bk.Label, 6))
			leftLines = append(leftLines, "  "+st.Render(lblCell)+st.Render(bar)+m.theme.Muted.Render(fmt.Sprintf(" %2d (%2d%%)", bk.Count, pct)))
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
			subjSlotW := min(24, max(12, leftW-26))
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
				subjCell := lipgloss.NewStyle().Width(subjSlotW).Render(truncate(subjDisp, max(8, subjSlotW-1)))
				line := fmt.Sprintf("%s%d. %s %s %s %s", marker, lessonNum, timeStr, subjCell, m.tr.Dash.RoomShort, room)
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
			subjW := min(16, max(8, leftW/3))
			tagsText := truncate(strings.Join(plainTags, " • "), max(8, leftW-4-subjW-1))
			tagStyle := m.theme.Soon
			if st.HasDrift && st.Drift30d <= -spec.DriftThreshold {
				tagStyle = m.theme.StatusErr
			}
			leftLines = append(leftLines, "  "+m.theme.Urgent.Render("! ")+
				m.theme.RowNormal.Render(lipgloss.NewStyle().Width(subjW+1).Render(truncate(st.Subject, subjW-1)))+
				tagStyle.Render(tagsText))
		}
	}

	if len(dash.Conflicts) > 0 {
		leftLines = append(leftLines, "", m.theme.Urgent.Render(truncate(m.tr.Calendar.DashConflictsSec, leftW)))
		limit := min(2, len(dash.Conflicts))
		for i := range limit {
			c := dash.Conflicts[i]
			line := "  ! " + fmt.Sprintf(m.tr.Calendar.ConflictLineFmt, m.tr.Nav.ShortWeekdays[c.Day], c.StartTime, c.LessonA.Subject, c.LessonB.Subject)
			leftLines = append(leftLines, m.theme.Urgent.Render(truncate(line, leftW)))
		}
	}

	// Right column: Smart Priority Queue + Upcoming Exams + Overloads + Focus Subjects.
	if !dash.IsArchiveYear {
		rightLines = append(rightLines, m.theme.SectionTitle.Render(truncate(m.tr.Dash.QueueSec, rightW)))
		if len(dash.SmartQueue) == 0 {
			rightLines = append(rightLines, m.theme.StatusOK.Render(truncate(m.tr.Dash.QueueEmpty, rightW)))
		} else {
			limit := min(6, len(dash.SmartQueue))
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

				reasons := make([]string, 0, min(2, len(it.Reasons))+1)
				for j := range min(2, len(it.Reasons)) {
					reasons = append(reasons, m.tr.FormatQueueReason(it.Reasons[j]))
				}
				if it.FocusMinutes > 0 {
					reasons = append(reasons, m.tr.FormatDuration(it.FocusMinutes))
				} else if it.EstMinutes > 0 {
					reasons = append(reasons, "~"+m.tr.FormatDuration(it.EstMinutes))
				}
				meta := strings.Join(reasons, ", ")

				lead := "  "
				bodyStyle := m.theme.RowNormal
				if isSel {
					lead = "▸ "
					bodyStyle = m.theme.RowSelected
				}
				prefixNum := fmt.Sprintf("%s%d. ", lead, i+1)
				scoreStr := lipgloss.NewStyle().Width(4).Render(fmt.Sprintf(m.tr.Dash.QueueScoreFmt, it.Score))
				tagStr := "[" + lipgloss.NewStyle().Width(4).Render(truncate(tag, 4)) + "]"
				usedW := lipgloss.Width(prefixNum) + lipgloss.Width(scoreStr) + 1 + lipgloss.Width(tagStr) + 1
				remW := max(8, rightW-usedW)

				metaPart := ""
				if meta != "" && !m.isCompact() && remW >= 24 {
					maxMeta := min(26, remW/3)
					metaPart = " (" + truncate(meta, maxMeta) + ")"
					remW = max(8, remW-lipgloss.Width(metaPart))
				}

				subjMax := min(22, max(6, remW/3))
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
			limit := min(4, len(dash.UpcomingExams))
			for i := range limit {
				ex := dash.UpcomingExams[i]
				cdText, cdStyle := m.theme.ExamCountdownStyle(ex.Date, ex.Prepared, now, m.tr)
				cdCell := lipgloss.NewStyle().Width(12).Render(truncate(cdText, 12))
				remW := max(8, rightW-6-lipgloss.Width(cdCell)-1)
				subjMax := min(20, max(6, remW/3))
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
				line := "  ! " + fmt.Sprintf(m.tr.Calendar.OverloadLineFmt, ov.Date, ov.Exams, ov.Homeworks)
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
			subjW := min(22, max(8, rightW*32/100))
			avgPart := fmt.Sprintf("%s («%s»)", domain.FormatAverage(st.Average, scale), domain.FormatGradeValue(st.PeriodGrade100, scale))
			usedW := 4 + subjW + 1 + lipgloss.Width(avgPart) + 2
			remW := max(0, rightW-usedW)

			var lineB strings.Builder
			subjCell := lipgloss.NewStyle().Width(subjW).Render(truncate(st.Subject, subjW-1))
			if isSel {
				lineB.WriteString(m.theme.RowSelected.Render("▸ • "))
				lineB.WriteString(m.theme.RowSelected.Render(subjCell))
			} else {
				lineB.WriteString("  • ")
				lineB.WriteString(m.theme.RowNormal.Render(subjCell))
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

	leftStr := strings.Join(leftLines, "\n")
	rightStr := strings.Join(rightLines, "\n")

	baseX := layoutLeftPad + 3
	colsBaseY := m.contentStartY() + 2 + lipgloss.Height(topStr) + 1
	bounds := make([]dashRowBound, 0, len(leftBounds)+len(rightBounds))
	if sideBySide {
		for _, lb := range leftBounds {
			bounds = append(bounds, dashRowBound{itemIdx: lb.itemIdx, x0: baseX, x1: baseX + leftW, y: colsBaseY + lb.relY})
		}
		for _, rb := range rightBounds {
			bounds = append(bounds, dashRowBound{itemIdx: rb.itemIdx, x0: baseX + leftW + 2, x1: baseX + leftW + 2 + rightW, y: colsBaseY + rb.relY})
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
		leftCol := lipgloss.NewStyle().Width(leftW + 2).PaddingRight(2).Render(leftStr)
		rightCol := lipgloss.NewStyle().Width(rightW).Render(rightStr)
		out.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, leftCol, rightCol))
	} else {
		out.WriteString(leftStr)
		out.WriteString("\n\n")
		out.WriteString(rightStr)
	}

	return m.theme.Box.Width(totalW).Render(out.String()), bounds
}
