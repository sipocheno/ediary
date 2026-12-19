package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

type paletteItemKind int

const (
	palKindQuick paletteItemKind = iota
	palKindTab
	palKindAction
	palKindFilter
	palKindSubject
	palKindHW
	palKindExam
)

type paletteItem struct {
	kind     paletteItemKind
	cat      string
	title    string
	subtitle string
	tab      activeTab
	actionID string
	subject  string
	targetID int
	quick    parsedQuickCmd
}

func (m Model) openPaletteModal() (tea.Model, tea.Cmd) {
	m.mode = modePalette
	m.paletteCursor = 0

	ti := textinput.New()
	ti.Placeholder = m.tr.PhPalette
	ti.CharLimit = 140
	ti.SetWidth(max(20, m.boxWidth(84)-10))
	ti.SetStyles(textinput.DefaultStyles(m.theme.IsDark))
	cmd := ti.Focus()
	m.paletteInput = ti
	return m, cmd
}

func (m Model) buildPaletteItems(now time.Time) []paletteItem {
	items := make([]paletteItem, 0, 72)
	scale := m.diary.Settings.GradingScale

	// 1. Navigation tabs.
	for i, name := range m.tr.Tabs {
		items = append(items, paletteItem{
			kind:     palKindTab,
			cat:      m.tr.PalCatNav,
			title:    name,
			subtitle: fmt.Sprintf("[%d]", i+1),
			tab:      activeTab(i),
		})
	}

	// 2. Global actions.
	actions := []struct {
		id, title, hint string
	}{
		{"years", m.tr.PalActYears, "Y"},
		{"bells", m.tr.PalActBells, "7 + g"},
		{"scale", m.tr.PalActScale, "S"},
		{"calendar", m.tr.PalActCalendar, "K"},
		{"attendance", m.tr.PalActAttendance, "A"},
		{"remarks", m.tr.PalActRemarks, "M"},
		{"yank", m.tr.PalActYank, "y"},
		{"snapshots", m.tr.PalActSnapshots, "Z"},
		{"week_cycle", m.tr.PalActWeekCycle, "7 + w"},
		{"weight_profile", m.tr.PalActWeightProf, "W"},
		{"focus_top", m.tr.PalActFocusTop, "F"},
		{"calc", m.tr.PalActCalc, "c"},
		{"scenarios", m.tr.PalActScenarios, "c + Tab"},
		{"matrix", m.tr.PalActMatrix, "5 + v"},
		{"drafts", m.tr.PalActDrafts, "P"},
		{"history", m.tr.PalActHistory, "U"},
		{"notify", m.tr.PalActNotify, "N"},
		{"backup", m.tr.PalActBackup, "b"},
		{"backups", m.tr.PalActBackups, "B"},
		{"export", m.tr.PalActExport, "e"},
		{"import", m.tr.PalActImport, "i"},
		{"lang", m.tr.PalActLang, "L"},
		{"theme", m.tr.PalActTheme, "t"},
		{"clear_filters", m.tr.PalActClearFlt, "Esc"},
	}
	for _, act := range actions {
		items = append(items, paletteItem{
			kind:     palKindAction,
			cat:      m.tr.PalCatAction,
			title:    act.title,
			subtitle: act.hint,
			actionID: act.id,
		})
	}

	// 3. Quick hot filters.
	filters := []struct {
		id, title, hint string
	}{
		{"flt_remarks", m.tr.QFilterRemarks, "2 + !"},
		{"flt_overdue_hw", m.tr.QFilterOverdueHW, "3 + o"},
		{"flt_prio_hw", m.tr.QFilterPrioHW, "3 + !"},
		{"flt_risk_stats", m.tr.QFilterRiskStats, "5 + o"},
		{"flt_exams_7d", m.tr.QFilterExams7d, "4 + o"},
		{"flt_drafts", m.tr.QFilterDrafts, "2 + o"},
	}
	for _, flt := range filters {
		items = append(items, paletteItem{
			kind:     palKindFilter,
			cat:      m.tr.PalCatFilter,
			title:    flt.title,
			subtitle: flt.hint,
			actionID: flt.id,
		})
	}

	// 4. Subjects -> jump directly into calculator for that subject.
	for _, st := range m.cachedSubjectStatsFor(m.periodFilter, "", m.includeDrafts, now) {
		items = append(items, paletteItem{
			kind:     palKindSubject,
			cat:      m.tr.PalCatSubject,
			title:    st.Subject,
			subtitle: fmt.Sprintf("%s («%s») • %s", domain.FormatAverage(st.Average, scale), domain.FormatGradeValue(st.PeriodGrade, scale), fmt.Sprintf(m.tr.PalSubjOpenFmt, st.Subject)),
			subject:  st.Subject,
		})
	}

	// 5. Active homework items -> jump and select in Homework tab.
	for _, h := range m.diary.FilterHomeworks("", true) {
		items = append(items, paletteItem{
			kind:     palKindHW,
			cat:      m.tr.PalCatHW,
			title:    fmt.Sprintf("%s — %s", h.Subject, h.Task),
			subtitle: h.DueDate,
			targetID: h.ID,
		})
	}

	// 6. Upcoming exams -> jump and select in Exams tab.
	for _, ex := range m.diary.FilterExams("", true, now) {
		items = append(items, paletteItem{
			kind:     palKindExam,
			cat:      m.tr.PalCatExam,
			title:    fmt.Sprintf("%s — %s", ex.Subject, ex.Title),
			subtitle: fmt.Sprintf("%s • %s", ex.Date, ex.Kind),
			targetID: ex.ID,
		})
	}

	return items
}

func (m Model) filteredPaletteItems(now time.Time) (matched []paletteItem, total int) {
	all := m.buildPaletteItems(now)
	total = len(all)

	rawQuery := strings.TrimSpace(m.paletteInput.Value())
	if rawQuery == "" {
		return all, total
	}

	matched = make([]paletteItem, 0, len(all)+1)
	if qCmd, _, ok := m.parseQuickCommandDetailed(rawQuery, now); ok {
		matched = append(matched, paletteItem{
			kind:     palKindQuick,
			cat:      m.tr.PalCatQuick,
			title:    qCmd.preview,
			subtitle: m.tr.PalQuickHint,
			quick:    qCmd,
		})
	}

	tokens := strings.Fields(strings.ToLower(rawQuery))
	for _, it := range all {
		haystack := strings.ToLower(it.cat + " " + it.title + " " + it.subtitle)
		ok := true
		for _, tok := range tokens {
			if !strings.Contains(haystack, tok) {
				ok = false
				break
			}
		}
		if ok {
			matched = append(matched, it)
		}
	}
	return matched, total
}

func (m Model) updatePalette(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	now := m.now()
	items, _ := m.filteredPaletteItems(now)

	switch msg.String() {
	case "esc":
		m.mode = modeNormal
		return m, nil

	case "up", "ctrl+p":
		if len(items) > 0 {
			m.paletteCursor = (m.paletteCursor + len(items) - 1) % len(items)
		}
		return m, nil

	case "down", "ctrl+n":
		if len(items) > 0 {
			m.paletteCursor = (m.paletteCursor + 1) % len(items)
		}
		return m, nil

	case "enter":
		if len(items) == 0 {
			if _, hint, ok := m.parseQuickCommandDetailed(m.paletteInput.Value(), now); !ok && hint != "" {
				m.setStatus(hint, true)
				return m, nil
			}
			m.mode = modeNormal
			return m, nil
		}
		if m.paletteCursor >= len(items) {
			m.paletteCursor = 0
		}
		return m.executePaletteItem(items[m.paletteCursor], now)
	}

	var cmd tea.Cmd
	m.paletteInput, cmd = m.paletteInput.Update(msg)
	m.paletteCursor = 0
	return m, cmd
}

func (m Model) executePaletteItem(it paletteItem, now time.Time) (tea.Model, tea.Cmd) {
	m.mode = modeNormal

	switch it.kind {
	case palKindQuick:
		m.executeQuickCommand(it.quick, now)
		return m, nil

	case palKindTab:
		m.tab = it.tab
		m.clampCursors()
		return m, nil

	case palKindAction:
		switch it.actionID {
		case "years":
			return m.openYearsModal()
		case "bells":
			return m.openBellsModal()
		case "scale":
			m.cycleGradingScale()
		case "calendar":
			return m.openCalendarModal()
		case "attendance":
			return m.openAttendanceModal()
		case "remarks":
			return m.openRemarksModal()
		case "yank":
			return m, m.yankCurrentContext()
		case "snapshots":
			return m.openSnapshotsModal()
		case "week_cycle":
			m.tab = tabSchedule
			m.cycleScheduleWeek()
		case "weight_profile":
			m.cycleWeightProfile()
		case "focus_top":
			queue := m.cachedSmartQueue(now)
			if len(queue) == 0 {
				m.setStatus(m.tr.StatusFocusNoItem, true)
			} else {
				top := queue[0]
				m.focusOnTarget(top.Kind, top.ID, top.Subject, top.Title)
			}
		case "calc":
			m.calcScenarios = false
			return m.openCalculator()
		case "scenarios":
			m.calcScenarios = true
			return m.openCalculator()
		case "matrix":
			m.tab = tabStats
			m.statsMatrix = !m.statsMatrix
			m.clampCursors()
			if m.statsMatrix {
				m.setStatus(m.tr.StatusStatsMatrix, false)
			} else {
				m.setStatus(m.tr.StatusStatsTargets, false)
			}
		case "drafts":
			m.toggleDraftPreview()
		case "history":
			return m.openHistoryModal()
		case "notify":
			m.toggleNotifications()
		case "backup":
			m.createBackup()
		case "backups":
			return m.openBackupsModal()
		case "export":
			return m.openExportModal()
		case "import":
			return m.openImportModal()
		case "lang":
			m.toggleLanguage()
		case "theme":
			m.cycleTheme()
		case "clear_filters":
			m.clearAllFilters()
			m.setStatus(m.tr.StatusAllFiltersClr, false)
		}
		return m, nil

	case palKindFilter:
		switch it.actionID {
		case "flt_remarks":
			m.tab = tabGrades
			m.onlyRemarks = !m.onlyRemarks
			if m.onlyRemarks {
				m.onlyDraftGrades = false
			}
			m.clampCursors()
			m.notifyQuickFilter(m.tr.QFilterRemarks, m.onlyRemarks)
		case "flt_overdue_hw":
			m.tab = tabHomework
			m.onlyOverdueHW = !m.onlyOverdueHW
			m.clampCursors()
			m.notifyQuickFilter(m.tr.QFilterOverdueHW, m.onlyOverdueHW)
		case "flt_prio_hw":
			m.tab = tabHomework
			m.onlyPriorityHW = !m.onlyPriorityHW
			m.clampCursors()
			m.notifyQuickFilter(m.tr.QFilterPrioHW, m.onlyPriorityHW)
		case "flt_risk_stats":
			m.tab = tabStats
			m.onlyRiskStats = !m.onlyRiskStats
			m.clampCursors()
			m.notifyQuickFilter(m.tr.QFilterRiskStats, m.onlyRiskStats)
		case "flt_exams_7d":
			m.tab = tabExams
			m.onlyExams7d = !m.onlyExams7d
			m.clampCursors()
			m.notifyQuickFilter(m.tr.QFilterExams7d, m.onlyExams7d)
		case "flt_drafts":
			m.tab = tabGrades
			m.onlyDraftGrades = !m.onlyDraftGrades
			if m.onlyDraftGrades {
				m.onlyRemarks = false
			}
			m.clampCursors()
			m.notifyQuickFilter(m.tr.QFilterDrafts, m.onlyDraftGrades)
		}
		return m, nil

	case palKindSubject:
		m.tab = tabStats
		m.statsMatrix = false
		m.onlyRiskStats = false
		m.searchQuery = ""
		return m.openCalculatorForSubject(it.subject)

	case palKindHW:
		m.tab = tabHomework
		m.searchQuery = ""
		m.onlyOverdueHW = false
		m.onlyPriorityHW = false
		m.hideDoneHW = false
		m.selectHWByID(it.targetID)
		return m, nil

	case palKindExam:
		m.tab = tabExams
		m.searchQuery = ""
		m.onlyExams7d = false
		m.hidePastExams = false
		m.selectExamByID(it.targetID)
		return m, nil
	}

	return m, nil
}

func (m Model) paletteCategoryStyle(kind paletteItemKind) lipgloss.Style {
	switch kind {
	case palKindQuick:
		return m.theme.StatusOK
	case palKindTab:
		return m.theme.QuarterBadge
	case palKindAction:
		return m.theme.SimBadge
	case palKindFilter:
		return m.theme.FilterBadge
	case palKindSubject:
		return m.theme.Grade5
	case palKindHW:
		return m.theme.Grade4
	case palKindExam:
		return m.theme.Urgent
	default:
		return m.theme.Muted
	}
}

func (m Model) paletteMaxRows() int {
	return max(5, min(10, m.height-18))
}

func (m Model) paletteListFirstRowY(now time.Time) int {
	// contentStartY + Modal border(1) + Modal pad(1) + title(1) + blank(1) + input(1) + blank(1) = +6.
	y := m.contentStartY() + 6
	if _, hint, ok := m.parseQuickCommandDetailed(m.paletteInput.Value(), now); !ok && hint != "" {
		y += 2
	}
	return y
}

func (m Model) renderPalette() string {
	now := m.now()
	items, total := m.filteredPaletteItems(now)
	_, quickHint, quickOK := m.parseQuickCommandDetailed(m.paletteInput.Value(), now)

	boxW := m.boxWidth(86)
	innerW := max(20, boxW-6)

	var b strings.Builder
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Center,
		m.theme.SectionTitle.Render(m.tr.ModalPalette),
		"   ",
		m.theme.Muted.Render(fmt.Sprintf(m.tr.PaletteCountFmt, len(items), total)),
	))
	b.WriteString("\n\n")
	b.WriteString(m.paletteInput.View())
	b.WriteString("\n\n")

	if !quickOK && quickHint != "" {
		b.WriteString(m.theme.Soon.Render("  " + truncate(quickHint, max(16, innerW-2))))
		b.WriteString("\n\n")
	}

	if len(items) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.PaletteEmpty))
		return m.theme.Modal.Width(boxW).Render(b.String())
	}

	if m.paletteCursor >= len(items) {
		m.paletteCursor = 0
	}
	start, end := visibleWindow(len(items), m.paletteCursor, m.paletteMaxRows())

	titleW := max(14, (innerW-12)*60/100)
	subW := max(8, innerW-12-titleW)

	for i := start; i < end; i++ {
		it := items[i]
		sel := i == m.paletteCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		catStyle := m.paletteCategoryStyle(it.kind)
		subStyle := m.theme.Muted
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(8, sel, &catStyle).Render(fmt.Sprintf("[%s]", it.cat)),
			m.theme.Cell(titleW, sel, nil).Render(truncate(it.title, max(6, titleW-2))),
			m.theme.Cell(subW, sel, &subStyle).Render(truncate(it.subtitle, max(4, subW-1))),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	if end < len(items) || start > 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.ShowingRange, start+1, end, len(items))))
	}

	return m.theme.Modal.Width(boxW).Render(strings.TrimRight(b.String(), "\n"))
}
