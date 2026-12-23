package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/service"
	"ediary/internal/storage"
)

type wrappedOverlay struct {
	scroll int
}

func (m *Model) openWrappedOverlay() tea.Cmd {
	m.openOverlay(&wrappedOverlay{})
	return nil
}

func (o *wrappedOverlay) maxRows(m Model) int {
	return max(8, m.height-m.contentStartY()-12)
}

func (o *wrappedOverlay) buildLines(m Model, innerW int) (header string, lines []string, md string) {
	rep := domain.BuildWrappedReport(m.diary, m.diary.ActiveYear(), m.periodFilter, m.now())
	md = service.FormatWrappedMarkdown(rep, m.tr)
	archTitle, archDesc := storage.WrappedArchetypeText(rep.Archetype, m.tr)
	periodLbl := m.tr.PeriodLabel(rep.Period, rep.PeriodMode)

	header = m.theme.SectionTitle.Render(truncate(m.tr.Wrapped.Modal+" — "+archTitle, innerW)) + "\n" +
		m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.Wrapped.SubtitleFmt, rep.AcademicYear, periodLbl, rep.GradingScale, rep.TotalGrades), innerW))

	add := func(rendered string) {
		lines = append(lines, rendered)
	}

	if rep.IsFrozen {
		add("  " + m.theme.Soon.Render(truncate(m.tr.Wrapped.FrozenBanner, max(16, innerW-2))))
	}
	add("  " + m.theme.StatusOK.Render(truncate(archDesc, max(16, innerW-2))))
	add("")

	overallVal := "—"
	if rep.TotalGrades > 0 {
		overallVal = domain.FormatAverage(rep.OverallAvg, rep.GradingScale)
	}
	add("  " + m.theme.TierStyle(rep.OverallTier).Render(truncate(fmt.Sprintf(m.tr.Wrapped.OverallFmt, overallVal), max(16, innerW-2))))
	if rep.CreditGPA != nil && rep.CreditGPA.Valid {
		add("  " + m.theme.RowNormal.Render(truncate(fmt.Sprintf(m.tr.Wrapped.CreditGPAFmt, domain.FormatAverage(rep.CreditGPA.Avg, rep.GradingScale)), max(16, innerW-2))))
	}
	add("  " + m.theme.RowNormal.Render(truncate(fmt.Sprintf(m.tr.Wrapped.FocusFmt, m.tr.FormatDuration(rep.TotalFocusMin), rep.TotalSessions), max(16, innerW-2))))
	add("  " + m.theme.RowNormal.Render(truncate(fmt.Sprintf(m.tr.Wrapped.StreakFmt, rep.LongestStreakDays), max(16, innerW-2))))
	add("  " + m.theme.RowNormal.Render(truncate(fmt.Sprintf(m.tr.Wrapped.HWFmt, rep.DoneHW, rep.TotalHW, rep.HWCompletionPct), max(16, innerW-2))))
	if rep.BestSubject != "" {
		add("  " + m.theme.TierStyle(3).Render(truncate(fmt.Sprintf(m.tr.Wrapped.BestSubjFmt, rep.BestSubject, domain.FormatAverage(rep.BestSubjectAvg, rep.GradingScale)), max(16, innerW-2))))
	}
	if rep.HasBreakthrough {
		add("  " + m.theme.StatusOK.Render(truncate(fmt.Sprintf(m.tr.Wrapped.BreakthroughF, rep.BreakthroughSubject, rep.BreakthroughDelta), max(16, innerW-2))))
	}
	if rep.HasBestWeekday || rep.HasPeakHour {
		peakTxt := ""
		if rep.HasBestWeekday {
			peakTxt = m.tr.Nav.CalWeekdays[rep.BestWeekday%len(m.tr.Nav.CalWeekdays)]
		}
		if rep.HasPeakHour {
			if peakTxt != "" {
				peakTxt += " • "
			}
			peakTxt += fmt.Sprintf("%02d:00", rep.PeakHour)
		}
		add("  " + m.theme.RowNormal.Render(truncate(fmt.Sprintf(m.tr.Wrapped.PeakFmt, peakTxt), max(16, innerW-2))))
	}
	mockLine := fmt.Sprintf(m.tr.Wrapped.MocksFmt, rep.MocksCount)
	if rep.HasMockGain {
		mockLine += fmt.Sprintf(" (%+d)", rep.MockGain)
	}
	add("  " + m.theme.RowNormal.Render(truncate(mockLine, max(16, innerW-2))))
	add("  " + m.theme.RowNormal.Render(truncate(fmt.Sprintf(m.tr.Wrapped.ReviewFmt, rep.ReviewCardsMastered, rep.ReviewCardsTotal, rep.ReviewCardsReviewed), max(16, innerW-2))))
	attTotal := rep.Attendance.AbsentLessons + rep.Attendance.ExcusedLessons + rep.Attendance.SickLessons
	add("  " + m.theme.RowNormal.Render(truncate(fmt.Sprintf(m.tr.Wrapped.AttFmt, attTotal, rep.Attendance.AbsentLessons), max(16, innerW-2))))

	add("")
	add(m.theme.SectionTitle.Render(truncate(m.tr.Wrapped.SecSubjects, innerW)))
	if len(rep.Subjects) == 0 {
		add(m.theme.Muted.Render(truncate(m.tr.Wrapped.NoData, innerW)))
	} else {
		barW := min(22, max(6, innerW-38))
		subjW := min(18, max(8, innerW/4))
		for _, s := range rep.Subjects {
			ratio := domain.ScaleNormRatio(s.Average, rep.GradingScale)
			filled := max(1, int(ratio*float64(barW)))
			filled = min(barW, filled)
			bar := strings.Repeat("█", filled) + strings.Repeat("░", barW-filled)
			subjCell := lipgloss.NewStyle().Width(subjW).Render(truncate(s.Subject, subjW-1))
			line := "  " + m.theme.RowNormal.Render(subjCell+" ") +
				m.theme.TierStyle(s.Tier).Render(bar) +
				m.theme.TierStyle(s.Tier).Render(" "+domain.FormatAverage(s.Average, rep.GradingScale))
			add(line)
		}
	}

	return header, lines, md
}

func (o *wrappedOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	boxW := m.boxWidth(88)
	innerW := max(24, boxW-6)
	_, lines, md := o.buildLines(*m, innerW)
	maxScroll := max(0, len(lines)-o.maxRows(*m))
	o.scroll = max(0, min(maxScroll, o.scroll))

	switch msg.String() {
	case "esc", "q", "w", "enter":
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
		return m.yankText(m.tr.Wrapped.Modal, md)
	case "e":
		rep := domain.BuildWrappedReport(m.diary, m.diary.ActiveYear(), m.periodFilter, m.now())
		raw, err := storage.BuildWrappedHTMLBytes(rep, m.tr)
		if err != nil {
			m.setStatus(err.Error(), true)
			return nil
		}
		name := fmt.Sprintf("ediary_wrapped_%s_p%d.html", strings.ReplaceAll(rep.AcademicYear, "/", "-"), rep.Period)
		outPath := filepath.Join(".", name)
		if err := os.WriteFile(outPath, raw, 0o644); err != nil {
			m.setStatus(err.Error(), true)
			return nil
		}
		m.setStatus(fmt.Sprintf(m.tr.Wrapped.ExportedStatus, outPath), false)
	}
	return nil
}

func (o *wrappedOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd             { return nil }
func (o *wrappedOverlay) HandleClick(*Model, tea.MouseClickMsg) tea.Cmd { return nil }
func (o *wrappedOverlay) SyncTheme(*Model)                              {}
func (o *wrappedOverlay) Footer(m Model) string                         { return m.tr.Wrapped.Footer }

func (o *wrappedOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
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

func (o *wrappedOverlay) View(m Model) string {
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
