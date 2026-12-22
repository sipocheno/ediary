package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"ediary/internal/config"
	"ediary/internal/domain"
)

func (m Model) scheduleColWidths() (compact bool, numW, timeW, weekW, subjW, roomW int) {
	avail := m.availableContentWidth()
	if !m.isCompact() {
		numW, timeW, weekW = 5, 13, 8
		roomW = min(20, max(12, avail*14/100))
		subjW = max(24, avail-2-numW-timeW-weekW-roomW)
		return false, numW, timeW, weekW, subjW, roomW
	}
	return true, 4, 7, 0, max(14, avail-21), 8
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

func (m Model) renderScheduleGrid() string {
	now := m.now()
	availW := m.availableContentWidth()
	bells := m.diary.ActiveBells()
	live := m.cachedLiveLessonStatus(now)
	todayIdx := int(now.Weekday()) - 1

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
	slices.Sort(slotStarts)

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
	boxW := m.fullWidth()
	innerW := max(24, boxW-6)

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

	tzLabel := m.appCfg.Timezone
	if tzLabel == "" {
		tzLabel = "Local"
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

	storePath, storeKind := ":memory:", "memory"
	if m.store != nil {
		storePath, storeKind = m.store.Path(), m.store.Kind()
	}

	var raw strings.Builder
	fmt.Fprintf(&raw, m.tr.Settings.Owner, m.diary.Owner)
	fmt.Fprintf(&raw, m.tr.Settings.Storage, storePath, storeKind)
	fmt.Fprintf(&raw, m.tr.Settings.ConfigPath, cfgPath, cfgState)
	fmt.Fprintf(&raw, m.tr.Settings.TimezoneLine, tzLabel)
	fmt.Fprintf(&raw, m.tr.Settings.ActiveYear, m.diary.ActiveYear(), m.diary.OperationalYear())
	fmt.Fprintf(&raw, m.tr.Settings.PeriodMode, m.tr.PeriodModeLabel(yc.PeriodMode))
	fmt.Fprintf(&raw, m.tr.Settings.PeriodWeights, formatPeriodWeights(yc))
	fmt.Fprintf(&raw, m.tr.Settings.GradingScale, m.tr.GradingScaleLabel(yc.GradingScale))
	fmt.Fprintf(&raw, m.tr.Settings.Theme, m.theme.Name)
	fmt.Fprintf(&raw, m.tr.Settings.Language, m.tr.LangName)
	fmt.Fprintf(&raw, m.tr.Settings.WeightProfile, m.tr.WeightProfileLabel(m.diary.Settings.WeightProfile))
	fmt.Fprintf(&raw, m.tr.Settings.LessonDur, m.diary.Settings.LessonDurationMin)
	fmt.Fprintf(&raw, m.tr.Settings.FocusGoals, dailyGoalStr, weeklyGoalStr)
	fmt.Fprintf(&raw, m.tr.Settings.Notify, notifyLabel)
	fmt.Fprintf(&raw, m.tr.Settings.TelegramLine, tgStatus)
	fmt.Fprintf(&raw, m.tr.Settings.ConfirmLine, confirmLabel)
	fmt.Fprintf(&raw, m.tr.Settings.ThreshFmt, yc.Thresholds[0], yc.Thresholds[1], yc.Thresholds[2])
	fmt.Fprintf(&raw, m.tr.Settings.UndoRedo, m.undoCount(), m.redoCount())
	fmt.Fprintf(&raw, m.tr.Settings.Subjects, len(m.diary.SubjectsForActiveYear()))
	fmt.Fprintf(&raw, m.tr.Settings.Notes, metaCount)
	fmt.Fprintf(&raw, m.tr.Settings.Snapshots, m.diary.ActiveYearSnapshotsCount(), yc.PeriodCount())
	fmt.Fprintf(&raw, m.tr.Settings.StudyTotals, m.tr.FormatDuration(study.TotalMinutes), study.TotalCount)

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(truncate(fmt.Sprintf(m.tr.Settings.TitleFmt, Version), innerW)))
	b.WriteString("\n\n")
	for _, line := range strings.Split(strings.TrimRight(raw.String(), "\n"), "\n") {
		b.WriteString(truncate(line, innerW))
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(truncate(m.tr.Settings.Hint1, innerW)))
	b.WriteByte('\n')
	b.WriteString(m.theme.Muted.Render(truncate(m.tr.Settings.Hint2, innerW)))

	return m.theme.Box.Width(boxW).Render(strings.TrimRight(b.String(), "\n"))
}
