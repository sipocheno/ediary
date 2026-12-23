package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/service"
)

type weeklyReviewOverlay struct {
	step            int // 0..3
	scroll          int
	triageCursor    int
	overdueResolved int
	dailyBudgetMin  int
	respectRest     bool
	budgetInit      bool
	winNote         string
	focusNote       string
}

func (m *Model) openWeeklyReviewOverlay() tea.Cmd {
	ov := &weeklyReviewOverlay{
		respectRest:    true,
		dailyBudgetMin: m.diary.Settings.FocusDailyGoalMin,
		budgetInit:     true,
	}
	if cur, ok := m.diary.WeeklyReviewForWeek(domain.WeekStartMonday(m.now())); ok {
		ov.winNote = cur.WinNote
		ov.focusNote = cur.FocusNote
	}
	m.openOverlay(ov)
	return nil
}

func (o *weeklyReviewOverlay) maxRows(m Model) int {
	return max(8, m.height-m.contentStartY()-13)
}

func (o *weeklyReviewOverlay) snapshot(m Model) domain.WeeklyReviewSnapshot {
	opts := domain.DefaultWeekPlanOptions()
	if o.budgetInit {
		opts.DailyBudgetMin = o.dailyBudgetMin
	}
	opts.RespectRestDays = o.respectRest
	return m.diary.BuildWeeklyReviewSnapshot(domain.WeeklyReviewSnapshotOptions{
		Period:           m.periodFilter,
		IncludeDrafts:    m.includeDrafts,
		AttWarnThreshold: m.appCfg.AttendanceWarnThreshold,
		PlanOptions:      opts,
	}, m.now())
}

func (o *weeklyReviewOverlay) buildLines(m Model, innerW int) (header string, lines []string, plain string) {
	snap := o.snapshot(m)
	wr := snap.Report
	scale := wr.GradingScale

	badge := m.tr.WeeklyReview.PendingBadge
	badgeStyle := m.theme.Soon
	if snap.AlreadyCompleted {
		badge = m.tr.WeeklyReview.DoneBadge
		badgeStyle = m.theme.StatusOK
	}

	stepTitles := [4]string{
		m.tr.WeeklyReview.Step1Title,
		m.tr.WeeklyReview.Step2Title,
		m.tr.WeeklyReview.Step3Title,
		m.tr.WeeklyReview.Step4Title,
	}
	var pills strings.Builder
	for i := range 4 {
		label := fmt.Sprintf(" %d ", i+1)
		if i == o.step {
			pills.WriteString(m.theme.TabActive.Render(label))
		} else {
			pills.WriteString(m.theme.Muted.Render(label))
		}
		if i < 3 {
			pills.WriteByte(' ')
		}
	}

	titleLine := m.theme.SectionTitle.Render(truncate(m.tr.WeeklyReview.Modal, max(16, innerW-12))) + "  " + badgeStyle.Render("["+badge+"]")
	metaLine := fmt.Sprintf(m.tr.WeeklyReview.HeaderFmt, snap.WeekStart, snap.WeekEnd, snap.AcademicYear) +
		"  •  " + fmt.Sprintf(m.tr.WeeklyReview.StreakFmt, snap.StreakWeeks)
	stepLine := pills.String() + "  " + m.theme.SectionTitle.Render(truncate(fmt.Sprintf(m.tr.WeeklyReview.StepFmt, o.step+1, stepTitles[o.step]), max(16, innerW-18)))
	header = titleLine + "\n" + m.theme.Muted.Render(truncate(metaLine, innerW)) + "\n" + stepLine

	var plainB strings.Builder
	fmt.Fprintf(&plainB, "%s (%s – %s)\n", m.tr.WeeklyReview.Modal, snap.WeekStart, snap.WeekEnd)

	add := func(rendered, raw string) {
		lines = append(lines, rendered)
		if raw != "" {
			plainB.WriteString(raw + "\n")
		}
	}

	switch o.step {
	case 0:
		gradeLine := fmt.Sprintf(
			m.tr.WeeklyReview.GradesLineFmt,
			wr.GradesCount,
			domain.FormatAverage(wr.GradesAvg, scale),
			domain.FormatAverage(wr.OverallAvgNow, scale),
		)
		if wr.HasPriorOverall {
			gradeLine += fmt.Sprintf(m.tr.WeeklyReview.DeltaFmt, wr.OverallDelta)
		}
		gradeStyle := m.theme.TierStyle(wr.OverallTier)
		if wr.GradesCount == 0 {
			gradeStyle = m.theme.RowNormal
		}
		add("  "+gradeStyle.Render(truncate(gradeLine, max(16, innerW-2))), gradeLine)

		healthLine := fmt.Sprintf(m.tr.WeeklyReview.HealthFmt, snap.Health.Score, snap.Health.Grade)
		if snap.HasHealthDelta {
			healthLine += fmt.Sprintf(m.tr.WeeklyReview.HealthDeltaFmt, snap.HealthDelta)
		}
		hStyle := m.theme.StatusOK
		if snap.Health.Score < 50 {
			hStyle = m.theme.Urgent
		} else if snap.Health.Score < 70 {
			hStyle = m.theme.Soon
		}
		add("  "+hStyle.Render(truncate(healthLine, max(16, innerW-2))), healthLine)

		hwLine := fmt.Sprintf(m.tr.WeeklyReview.HWLineFmt, wr.CompletedHWCount, wr.ActiveHWCount, wr.OverdueHWCount)
		hwStyle := m.theme.RowNormal
		if wr.OverdueHWCount > 0 {
			hwStyle = m.theme.Soon
		}
		add("  "+hwStyle.Render(truncate(hwLine, max(16, innerW-2))), hwLine)

		focusLine := fmt.Sprintf(
			m.tr.WeeklyReview.FocusLineFmt,
			m.tr.FormatDuration(wr.FocusMinutes),
			m.tr.FormatSignedDuration(wr.FocusDeltaMin),
			wr.StreakDays,
		)
		focusStyle := m.theme.StatusOK
		if wr.FocusDeltaMin < 0 {
			focusStyle = m.theme.Soon
		}
		add("  "+focusStyle.Render(truncate(focusLine, max(16, innerW-2))), focusLine)

		goalLine := m.tr.WeeklyReview.FocusGoalOff
		if snap.FocusWeeklyGoalMin > 0 {
			goalLine = fmt.Sprintf(m.tr.WeeklyReview.FocusGoalFmt, m.tr.FormatDuration(snap.FocusWeeklyGoalMin), snap.FocusWeekPercent)
		}
		add("  "+m.theme.Muted.Render(truncate(goalLine, max(16, innerW-2))), goalLine)

		revLine := fmt.Sprintf(m.tr.WeeklyReview.ReviewLineFmt, wr.ReviewsCompleted, wr.ReviewsDue)
		add("  "+m.theme.RowNormal.Render(truncate(revLine, max(16, innerW-2))), revLine)

		absLine := fmt.Sprintf(m.tr.WeeklyReview.AbsRemFmt, snap.NewAbsencesCount, snap.NewRemarksCount)
		add("  "+m.theme.Muted.Render(truncate(absLine, max(16, innerW-2))), absLine)

		lines = append(lines, "", m.theme.SectionTitle.Render(truncate(m.tr.WeeklyReview.SecSubjects, innerW)))
		if len(wr.SubjectDeltas) == 0 {
			add(m.theme.Muted.Render(truncate(m.tr.WeeklyReview.NoGrades, innerW)), "")
		} else {
			for _, sd := range wr.SubjectDeltas {
				deltaStr := ""
				if sd.HasPrior {
					deltaStr = fmt.Sprintf(" (%+.2f)", sd.Delta)
				}
				subjW := min(18, max(8, innerW/4))
				subjCell := lipgloss.NewStyle().Width(subjW).Render(truncate(sd.Subject, subjW-1))
				raw := fmt.Sprintf("  • %s %2d× → %s%s", subjCell, sd.Count, domain.FormatAverage(sd.WeekAvg, scale), deltaStr)
				add(m.theme.TierStyle(sd.Tier).Render(truncate(raw, innerW)), strings.TrimSpace(raw))
			}
		}

		lines = append(lines, "", m.theme.SectionTitle.Render(truncate(m.tr.WeeklyReview.SecFocus, innerW)))
		if len(wr.FocusBySubject) == 0 {
			add(m.theme.Muted.Render(truncate(m.tr.WeeklyReview.NoFocus, innerW)), "")
		} else {
			maxM := wr.FocusBySubject[0].Minutes
			barW := min(22, max(6, innerW-36))
			limit := min(6, len(wr.FocusBySubject))
			for i := range limit {
				fs := wr.FocusBySubject[i]
				w := 0
				if maxM > 0 {
					w = max(1, (fs.Minutes*barW)/maxM)
				}
				bar := strings.Repeat("█", w) + strings.Repeat("░", barW-w)
				subjName := m.tr.FormatStudySubject(fs.Subject)
				subjCell := lipgloss.NewStyle().Width(16).Render(truncate(subjName, 15))
				rendered := "  " + m.theme.RowNormal.Render(subjCell+" ") +
					m.theme.TierStyle(2).Render(bar) +
					m.theme.Muted.Render(" "+m.tr.FormatDuration(fs.Minutes))
				add(rendered, fmt.Sprintf("%s: %s", subjName, m.tr.FormatDuration(fs.Minutes)))
			}
		}

	case 1:
		add(m.theme.Muted.Render(truncate("  "+m.tr.WeeklyReview.TriageHint, innerW)), "")
		lines = append(lines, "")
		if len(snap.TriageItems) == 0 {
			add(m.theme.StatusOK.Render(truncate(m.tr.WeeklyReview.TriageEmpty, innerW)), m.tr.WeeklyReview.TriageEmpty)
		} else {
			o.triageCursor = max(0, min(len(snap.TriageItems)-1, o.triageCursor))
			subjW := min(14, max(8, innerW/5))
			for i, h := range snap.TriageItems {
				prefix := "  "
				if i == o.triageCursor {
					prefix = "▸ "
				}
				dueLbl := h.DueDate
				days, ok := domain.DaysUntilDue(h.DueDate, m.now())
				tag := " "
				st := m.theme.RowNormal
				if ok && days < 0 {
					tag = "!"
					dueLbl = fmt.Sprintf("%dd late", -days)
					if m.diary.Settings.Language == "ru" {
						dueLbl = fmt.Sprintf("-%dд", -days)
					}
					st = m.theme.Urgent
				} else if ok && days == 0 {
					tag = "•"
					dueLbl = "today"
					if m.diary.Settings.Language == "ru" {
						dueLbl = "сегодня"
					}
					st = m.theme.Soon
				}
				subjCell := lipgloss.NewStyle().Width(subjW).Render(truncate(h.Subject, subjW-1))
				taskW := max(10, innerW-subjW-lipgloss.Width(dueLbl)-14)
				raw := fmt.Sprintf("%s[%s] %s  %s  (%s)", prefix, tag, subjCell, truncate(h.Task, taskW), dueLbl)
				if i == o.triageCursor {
					st = m.theme.RowSelected
				}
				add(st.Render(truncate(raw, innerW)), strings.TrimSpace(raw))
			}
		}

	case 2:
		dueLine := fmt.Sprintf(m.tr.WeeklyReview.RiskDueCardsFmt, snap.DueReviewsCount)
		dueSt := m.theme.StatusOK
		if snap.DueReviewsCount > 5 {
			dueSt = m.theme.Soon
		}
		add("  "+dueSt.Render(truncate(dueLine, max(16, innerW-2))), dueLine)

		lines = append(lines, "", m.theme.SectionTitle.Render(truncate(m.tr.WeeklyReview.SecPriority, innerW)))
		if len(snap.AtRiskSubjects) == 0 {
			add(m.theme.StatusOK.Render(truncate(m.tr.WeeklyReview.RiskEmpty, innerW)), m.tr.WeeklyReview.RiskEmpty)
		} else {
			for _, fc := range snap.AtRiskSubjects {
				raw := fmt.Sprintf("  • %s — %s (%s, %s)", fc.Subject, domain.FormatAverage(fc.CurrentAvg, scale), fc.Risk, fc.Trend)
				st := m.theme.Soon
				if fc.Risk == "at_risk" {
					st = m.theme.Urgent
				}
				add(st.Render(truncate(raw, innerW)), strings.TrimSpace(raw))
			}
		}

		if len(snap.AttendanceWarnings) > 0 {
			lines = append(lines, "", m.theme.SectionTitle.Render(truncate(m.tr.WeeklyReview.RiskAttSec, innerW)))
			for _, aw := range snap.AttendanceWarnings {
				raw := fmt.Sprintf("  ! %s: %d", aw.Subject, aw.AbsentLessons)
				add(m.theme.Urgent.Render(truncate(raw, innerW)), strings.TrimSpace(raw))
			}
		}

		if len(snap.UpcomingExams) > 0 {
			lines = append(lines, "", m.theme.SectionTitle.Render(truncate(m.tr.WeeklyReview.RiskExamsSec, innerW)))
			for _, ex := range snap.UpcomingExams {
				raw := fmt.Sprintf("  • %s — %s: %s", ex.Date, ex.Subject, ex.Title)
				add(m.theme.RowNormal.Render(truncate(raw, innerW)), strings.TrimSpace(raw))
			}
		}

	case 3:
		restLbl := m.tr.WeeklyReview.PlanRestOff
		if o.respectRest {
			restLbl = m.tr.WeeklyReview.PlanRestOn
		}
		budgetLine := fmt.Sprintf(m.tr.WeeklyReview.PlanBudgetFmt, m.tr.FormatDuration(snap.NextWeekPlan.DailyBudgetMin), restLbl)
		add("  "+m.theme.SectionTitle.Render(truncate(budgetLine, max(16, innerW-2))), budgetLine)
		lines = append(lines, "")

		for _, day := range snap.NextWeekPlan.Days {
			wd := m.tr.Nav.CalWeekdays[day.Weekday%len(m.tr.Nav.CalWeekdays)]
			var info string
			switch {
			case day.IsHoliday:
				info = day.HolidayName
			case day.IsRestDay && snap.NextWeekPlan.RespectRestDays:
				info = "rest"
				if m.diary.Settings.Language == "ru" {
					info = "отдых"
				}
			default:
				info = fmt.Sprintf("%s / %s (%d blk)", m.tr.FormatDuration(day.PlannedMin), m.tr.FormatDuration(day.CapacityMin), len(day.Blocks))
			}
			wdCell := lipgloss.NewStyle().Width(5).Render(wd)
			raw := fmt.Sprintf("  %s %s  %s", day.Date, wdCell, info)
			add(m.theme.RowNormal.Render(truncate(raw, innerW)), strings.TrimSpace(raw))
		}

		lines = append(lines, "")
		winVal := o.winNote
		if winVal == "" {
			winVal = "—"
		}
		focVal := o.focusNote
		if focVal == "" {
			focVal = "—"
		}
		add("  "+m.theme.Muted.Render(truncate(m.tr.WeeklyReview.WinNoteLbl+": "+winVal, max(16, innerW-2))), "")
		add("  "+m.theme.Muted.Render(truncate(m.tr.WeeklyReview.FocusNoteLbl+": "+focVal, max(16, innerW-2))), "")
	}

	return header, lines, strings.TrimSpace(plainB.String())
}

func (o *weeklyReviewOverlay) applyTriage(m *Model, action, dueDate string) tea.Cmd {
	snap := o.snapshot(*m)
	if len(snap.TriageItems) == 0 {
		return nil
	}
	o.triageCursor = max(0, min(len(snap.TriageItems)-1, o.triageCursor))
	target := snap.TriageItems[o.triageCursor]
	var res service.TriageResult
	ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
		var err error
		res, err = service.TriageHomework(d, service.TriageRequest{
			ID:      target.ID,
			Action:  action,
			DueDate: dueDate,
		}, m.now())
		return fmt.Sprintf("Weekly triage: %s #%d", action, target.ID), err
	})
	if ok && res.Changed {
		if action == service.TriageActionDone || action == service.TriageActionDelete {
			o.overdueResolved++
		}
		msg := fmt.Sprintf("%s: %s", target.Subject, action)
		if res.NewDueDate != "" {
			msg = fmt.Sprintf("%s → %s", target.Subject, res.NewDueDate)
		}
		m.setStatus(msg, false)
	}
	return nil
}

func (o *weeklyReviewOverlay) openNoteForm(m *Model, isWin bool) tea.Cmd {
	title := m.tr.WeeklyReview.WinNoteLbl
	val := o.winNote
	if !isWin {
		title = m.tr.WeeklyReview.FocusNoteLbl
		val = o.focusNote
	}
	ti := newTextInput("...", 300, m.inputWidth(), m.theme.IsDark)
	ti.SetValue(val)
	ti.Focus()
	fo := &formOverlay{
		title: title,
		fields: []formField{
			{id: "note", label: title, input: ti},
		},
		onCancel: func(m *Model) {
			m.openOverlay(o)
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			v := strings.TrimSpace(f.value("note"))
			if isWin {
				o.winNote = v
			} else {
				o.focusNote = v
			}
			m.openOverlay(o)
			return nil
		},
	}
	m.openOverlay(fo)
	return nil
}

func (o *weeklyReviewOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	boxW := m.boxWidth(88)
	innerW := max(24, boxW-6)
	_, lines, plain := o.buildLines(*m, innerW)
	maxScroll := max(0, len(lines)-o.maxRows(*m))
	o.scroll = max(0, min(maxScroll, o.scroll))

	switch msg.String() {
	case "esc", "q", "W":
		m.closeOverlay()
		return nil
	case "left", "h", "shift+tab":
		if o.step > 0 {
			o.step--
			o.scroll = 0
		}
		return nil
	case "right", "l", "tab":
		if o.step < 3 {
			o.step++
			o.scroll = 0
		}
		return nil
	case "y":
		return m.yankText(m.tr.WeeklyReview.Modal, plain)
	}

	switch o.step {
	case 0, 2:
		switch msg.String() {
		case "up", "k":
			if o.scroll > 0 {
				o.scroll--
			}
		case "down", "j":
			if o.scroll < maxScroll {
				o.scroll++
			}
		case "enter":
			o.step++
			o.scroll = 0
		}

	case 1:
		snap := o.snapshot(*m)
		switch msg.String() {
		case "up", "k":
			if o.triageCursor > 0 {
				o.triageCursor--
			}
		case "down", "j":
			if o.triageCursor < len(snap.TriageItems)-1 {
				o.triageCursor++
			}
		case "space", " ":
			return o.applyTriage(m, service.TriageActionDone, "")
		case "n":
			return o.applyTriage(m, service.TriageActionReschedule, "next_lesson")
		case "t":
			return o.applyTriage(m, service.TriageActionReschedule, "tomorrow")
		case "+", "=":
			return o.applyTriage(m, service.TriageActionReschedule, "+3d")
		case "d", "x":
			return o.applyTriage(m, service.TriageActionDelete, "")
		case "enter":
			o.step = 2
			o.scroll = 0
		}

	case 3:
		switch msg.String() {
		case "-", "_":
			o.dailyBudgetMin = max(0, o.dailyBudgetMin-15)
			o.budgetInit = true
		case "+", "=":
			o.dailyBudgetMin = min(600, o.dailyBudgetMin+15)
			o.budgetInit = true
		case "r":
			o.respectRest = !o.respectRest
		case "w":
			return o.openNoteForm(m, true)
		case "f":
			return o.openNoteForm(m, false)
		case "ctrl+s", "enter":
			budget := o.dailyBudgetMin
			rest := o.respectRest
			var saved domain.WeeklyReview
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				var err error
				saved, err = service.CompleteWeeklyReview(d, service.CompleteWeeklyReviewRequest{
					Period:          m.periodFilter,
					IncludeDrafts:   m.includeDrafts,
					OverdueResolved: o.overdueResolved,
					WinNote:         o.winNote,
					FocusNote:       o.focusNote,
					DailyBudgetMin:  &budget,
					RespectRestDays: &rest,
				}, m.now())
				return "Complete weekly review", err
			})
			if ok {
				streak := m.diary.ReviewStreak(m.now())
				m.setStatus(fmt.Sprintf(m.tr.WeeklyReview.SavedStatus, saved.WeekStart, streak), false)
				m.closeOverlay()
			}
		}
	}
	return nil
}

func (o *weeklyReviewOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd             { return nil }
func (o *weeklyReviewOverlay) HandleClick(*Model, tea.MouseClickMsg) tea.Cmd { return nil }
func (o *weeklyReviewOverlay) SyncTheme(*Model)                              {}

func (o *weeklyReviewOverlay) Footer(m Model) string {
	switch o.step {
	case 1:
		return m.tr.WeeklyReview.TriageFooter
	case 3:
		return m.tr.WeeklyReview.SaveFooter
	default:
		return m.tr.WeeklyReview.WizFooter
	}
}

func (o *weeklyReviewOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	boxW := m.boxWidth(88)
	innerW := max(24, boxW-6)
	_, lines, _ := o.buildLines(*m, innerW)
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

func (o *weeklyReviewOverlay) View(m Model) string {
	boxW := m.boxWidth(88)
	innerW := max(24, boxW-6)
	header, lines, _ := o.buildLines(m, innerW)

	maxR := o.maxRows(m)
	maxScroll := max(0, len(lines)-maxR)
	start := max(0, min(maxScroll, o.scroll))
	end := min(len(lines), start+maxR)

	var body strings.Builder
	body.WriteString(header)
	body.WriteString("\n\n")
	for i := start; i < end; i++ {
		body.WriteString(lines[i])
		body.WriteByte('\n')
	}
	if len(lines) > maxR {
		body.WriteString("\n")
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf("  %d–%d / %d", start+1, end, len(lines))))
	}
	body.WriteString("\n\n")
	body.WriteString(m.theme.Muted.Render(truncate(o.Footer(m), innerW)))
	return m.theme.Modal.Width(boxW).Render(body.String())
}
