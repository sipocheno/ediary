package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"ediary/internal/domain"
)

type weeklyReviewOverlay struct {
	scroll int
}

func (m *Model) openWeeklyReviewOverlay() tea.Cmd {
	m.openOverlay(&weeklyReviewOverlay{})
	return nil
}

func (o *weeklyReviewOverlay) maxRows(m Model) int {
	return max(6, m.height-m.contentStartY()-12)
}

func (o *weeklyReviewOverlay) buildLines(m Model, innerW int) (header string, lines []string, plain string) {
	wr := m.diary.WeeklyReview(m.now(), m.periodFilter, m.includeDrafts)
	scale := wr.GradingScale

	header = m.theme.SectionTitle.Render(truncate(m.tr.WeeklyReview.Modal, innerW)) + "\n" +
		m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.WeeklyReview.HeaderFmt, wr.StartDate, wr.EndDate, wr.AcademicYear), innerW))

	var plainB strings.Builder
	fmt.Fprintf(&plainB, "%s (%s – %s)\n", m.tr.WeeklyReview.Modal, wr.StartDate, wr.EndDate)

	add := func(rendered, raw string) {
		lines = append(lines, rendered)
		if raw != "" {
			plainB.WriteString(raw + "\n")
		}
	}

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

	revLine := fmt.Sprintf(m.tr.WeeklyReview.ReviewLineFmt, wr.ReviewsCompleted, wr.ReviewsDue)
	add("  "+m.theme.RowNormal.Render(truncate(revLine, max(16, innerW-2))), revLine)

	// Subject momentum
	lines = append(lines, "", m.theme.SectionTitle.Render(truncate(m.tr.WeeklyReview.SecSubjects, innerW)))
	if len(wr.SubjectDeltas) == 0 {
		add(m.theme.Muted.Render(truncate(m.tr.WeeklyReview.NoGrades, innerW)), "")
	} else {
		for _, sd := range wr.SubjectDeltas {
			deltaStr := ""
			if sd.HasPrior {
				deltaStr = fmt.Sprintf(" (%+.2f)", sd.Delta)
			}
			raw := fmt.Sprintf("  • %-18s %2d× → %s%s", truncate(sd.Subject, 17), sd.Count, domain.FormatAverage(sd.WeekAvg, scale), deltaStr)
			st := m.theme.TierStyle(sd.Tier)
			add(st.Render(truncate(raw, innerW)), strings.TrimSpace(raw))
		}
	}

	// Focus breakdown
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
			raw := fmt.Sprintf("  %-16s %s %s", truncate(subjName, 15), bar, m.tr.FormatDuration(fs.Minutes))
			rendered := "  " + m.theme.RowNormal.Render(fmt.Sprintf("%-16s ", truncate(subjName, 15))) +
				m.theme.TierStyle(2).Render(bar) +
				m.theme.Muted.Render(" "+m.tr.FormatDuration(fs.Minutes))
			add(rendered, fmt.Sprintf("%s: %s", subjName, m.tr.FormatDuration(fs.Minutes)))
			_ = raw
		}
	}

	// Top priority subject
	lines = append(lines, "", m.theme.SectionTitle.Render(truncate(m.tr.WeeklyReview.SecPriority, innerW)))
	if wr.TopPriority == nil {
		add(m.theme.StatusOK.Render(truncate(m.tr.WeeklyReview.NoPriority, innerW)), "")
	} else {
		reasons := make([]string, 0, len(wr.TopPriority.Reasons))
		for _, r := range wr.TopPriority.Reasons {
			reasons = append(reasons, m.tr.FormatQueueReason(r))
		}
		prioLine := fmt.Sprintf(
			m.tr.WeeklyReview.PriorityFmt,
			wr.TopPriority.Subject,
			domain.FormatAverage(wr.TopPriority.Average, scale),
			wr.TopPriority.UpcomingHW,
			wr.TopPriority.UpcomingEx,
			strings.Join(reasons, ", "),
		)
		add("  "+m.theme.Soon.Render(truncate("▸ "+prioLine, max(16, innerW-2))), prioLine)
	}

	return header, lines, strings.TrimSpace(plainB.String())
}

func (o *weeklyReviewOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	boxW := m.boxWidth(88)
	innerW := max(24, boxW-6)
	_, lines, plain := o.buildLines(*m, innerW)
	maxScroll := max(0, len(lines)-o.maxRows(*m))
	o.scroll = max(0, min(maxScroll, o.scroll))

	switch msg.String() {
	case "esc", "q", "W", "enter":
		m.closeOverlay()
	case "up", "k":
		if o.scroll > 0 {
			o.scroll--
		}
	case "down", "j":
		if o.scroll < maxScroll {
			o.scroll++
		}
	case "y":
		return m.yankText(m.tr.WeeklyReview.Modal, plain)
	}
	return nil
}

func (o *weeklyReviewOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd             { return nil }
func (o *weeklyReviewOverlay) HandleClick(*Model, tea.MouseClickMsg) tea.Cmd { return nil }
func (o *weeklyReviewOverlay) SyncTheme(*Model)                              {}
func (o *weeklyReviewOverlay) Footer(m Model) string                         { return m.tr.WeeklyReview.Footer }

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
	for i := start; i < end; i++ {
		body.WriteString(lines[i])
		body.WriteByte('\n')
	}
	if start > 0 || end < len(lines) {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(lines))))
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}
