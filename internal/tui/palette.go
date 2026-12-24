package tui

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/quickcmd"
	"ediary/internal/service"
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
	quick    quickcmd.Command
}

// paletteOverlay caches its item list and incremental filter results across frames.
type paletteOverlay struct {
	input          textinput.Model
	cursor         int
	cachedDiary    *domain.Diary
	cachedSeq      uint64
	cachedYear     string
	cachedDay      string
	cachedLang     string
	cachedPeriod   int
	cachedDrafts   bool
	cachedBuilt    bool
	allItems       []paletteItem
	cachedQuery    string
	cachedFiltered []paletteItem
}

func (m *Model) openPaletteOverlay() tea.Cmd {
	ti := textinput.New()
	ti.Placeholder = m.tr.Palette.Ph
	ti.CharLimit = 140
	ti.SetWidth(max(20, m.boxWidth(86)-10))
	ti.SetStyles(textinput.DefaultStyles(m.theme.IsDark))
	cmd := ti.Focus()
	m.openOverlay(&paletteOverlay{input: ti})
	return cmd
}

func (m Model) quickCmdOptions(now time.Time) quickcmd.Options {
	return quickcmd.Options{
		GradingScale:      m.diary.ActiveYearConfig().GradingScale,
		Subjects:          m.diary.UniqueSubjects(),
		DefaultExamKind:   m.tr.Nav.DefaultKind,
		WeightForCategory: m.defaultWeightForCategory,
		Now:               now,
		Catalog:           m.tr,
		AllowBareVerb:     false,
	}
}

func (m *Model) executeQuickCmd(cmd quickcmd.Command, now time.Time) tea.Cmd {
	yc := m.diary.ActiveYearConfig()
	statusMsg := quickcmd.FormatStatus(cmd, yc.GradingScale, m.tr)
	var (
		res       quickcmd.ApplyResult
		frozenLbl string
	)

	ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
		applyOpts := quickcmd.ApplyOptions{
			Period:  m.periodFilter,
			Now:     now,
			Catalog: m.tr,
		}
		if cmd.Kind == quickcmd.KindGrade {
			yr, targetP := quickcmd.ResolveTargetPeriod(d, applyOpts)
			id, err := service.AddGrade(d, domain.GradeInput{
				AcademicYear: yr,
				Subject:      cmd.Subject,
				Value100:     cmd.Value100,
				Weight:       cmd.Weight,
				Period:       targetP,
				Category:     cmd.Category,
				Comment:      cmd.Text,
				Draft:        cmd.Draft,
				Date:         now,
			}, now)
			if err != nil {
				if errors.Is(err, service.ErrFrozenPeriod) {
					frozenLbl = m.tr.PeriodLabel(targetP, d.YearConfigFor(yr).PeriodMode)
					return "", errNoOpMutation
				}
				return "", err
			}
			res = quickcmd.ApplyResult{Kind: quickcmd.KindGrade, ID: id, Period: targetP, StatusMessage: statusMsg}
			return statusMsg, nil
		}
		res = quickcmd.Apply(d, cmd, applyOpts)
		return statusMsg, nil
	})
	if !ok {
		if frozenLbl != "" {
			m.setStatus(fmt.Sprintf(m.tr.Grades.ErrFrozenPeriod, frozenLbl), true)
		}
		return nil
	}

	switch res.Kind {
	case quickcmd.KindGrade:
		m.switchTab(tabGrades)
		m.selectEntryByID(false, res.ID)
		return m.fireEventHook("grade_added", cmd.Subject, domain.FormatGradeValue(cmd.Value100, yc.GradingScale))
	case quickcmd.KindRemark:
		m.switchTab(tabGrades)
		m.selectEntryByID(true, res.ID)
	case quickcmd.KindHW:
		m.switchTab(tabHomework)
		m.selectHWByID(res.ID)
	case quickcmd.KindExam:
		m.switchTab(tabExams)
		m.selectExamByID(res.ID)
	case quickcmd.KindLesson:
		m.switchTab(tabSchedule)
		m.dayCursor = res.Day
		m.selectLessonByID(res.ID)
	case quickcmd.KindStudy:
		m.switchTab(tabFocus)
		m.focus.sessionCursor = 0
	case quickcmd.KindAttendance:
		return m.openAttendanceOverlay(res.ID)
	}
	return nil
}

func (o *paletteOverlay) Resize(m *Model) {
	o.input.SetWidth(max(20, m.boxWidth(86)-10))
}

func isWordBoundaryRune(r rune) bool {
	return unicode.IsSpace(r) || r == '/' || r == '-' || r == '_' || r == '(' || r == '[' || r == ':' || r == '.'
}

func fuzzyTokenScore(token, text string) (int, bool) {
	if token == "" {
		return 0, true
	}

	if idx := strings.Index(text, token); idx >= 0 {
		score := 140 + len([]rune(token))*6
		if idx == 0 {
			score += 45
		} else {
			prevRunes := []rune(text[:idx])
			if len(prevRunes) > 0 && isWordBoundaryRune(prevRunes[len(prevRunes)-1]) {
				score += 25
			}
		}
		score -= min(30, idx)
		return score, true
	}

	qRunes := []rune(token)
	tRunes := []rune(text)
	qLen, tLen := len(qRunes), len(tRunes)
	if qLen > tLen {
		return 0, false
	}

	const negInf = -1 << 20
	prev := make([]int, tLen)
	cur := make([]int, tLen)

	matchedAny := false
	for ti := range tLen {
		if tRunes[ti] == qRunes[0] {
			sc := 12 - min(20, ti)
			if ti == 0 || isWordBoundaryRune(tRunes[ti-1]) {
				sc += 24
			}
			prev[ti] = sc
			matchedAny = true
		} else {
			prev[ti] = negInf
		}
	}
	if !matchedAny {
		return 0, false
	}

	for qi := 1; qi < qLen; qi++ {
		matchedAny = false
		for ti := range tLen {
			cur[ti] = negInf
			if tRunes[ti] != qRunes[qi] {
				continue
			}
			boundaryBonus := 0
			if ti == 0 || isWordBoundaryRune(tRunes[ti-1]) {
				boundaryBonus = 24
			}
			best := negInf
			for pi := 0; pi < ti; pi++ {
				if prev[pi] == negInf {
					continue
				}
				var cand int
				if pi == ti-1 {
					cand = prev[pi] + 12 + 18 + boundaryBonus
				} else {
					gap := ti - pi - 1
					cand = prev[pi] + 12 - min(15, gap*2) + boundaryBonus
				}
				if cand > best {
					best = cand
				}
			}
			if best != negInf {
				cur[ti] = best
				matchedAny = true
			}
		}
		if !matchedAny {
			return 0, false
		}
		prev, cur = cur, prev
	}

	best := negInf
	for _, sc := range prev {
		if sc > best {
			best = sc
		}
	}
	if best == negInf {
		return 0, false
	}
	return best, true
}

func fuzzyMatchItem(tokens []string, it paletteItem) (int, bool) {
	titleLow := strings.ToLower(it.title)
	fullLow := strings.ToLower(it.cat + " " + it.title + " " + it.subtitle)
	total := 0
	for _, tok := range tokens {
		if sc, ok := fuzzyTokenScore(tok, titleLow); ok {
			total += sc + 30
			continue
		}
		if sc, ok := fuzzyTokenScore(tok, fullLow); ok {
			total += sc
			continue
		}
		return 0, false
	}
	return total, true
}

func (o *paletteOverlay) ensureItemsCached(m Model, now time.Time) []paletteItem {
	seq := m.diary.MutationSeq()
	year := m.diary.ActiveYear()
	day := now.Format("2006-01-02")
	lang := m.diary.Settings.Language
	if o.cachedBuilt && o.cachedDiary == m.diary && o.cachedSeq == seq && o.cachedYear == year && o.cachedDay == day && o.cachedLang == lang && o.cachedPeriod == m.periodFilter && o.cachedDrafts == m.includeDrafts {
		return o.allItems
	}
	o.allItems = o.buildItems(m, now)
	o.cachedDiary = m.diary
	o.cachedSeq = seq
	o.cachedYear = year
	o.cachedDay = day
	o.cachedLang = lang
	o.cachedPeriod = m.periodFilter
	o.cachedDrafts = m.includeDrafts
	o.cachedBuilt = true
	o.cachedQuery = "\x00invalidated"
	return o.allItems
}

func (o *paletteOverlay) buildItems(m Model, now time.Time) []paletteItem {
	items := make([]paletteItem, 0, 96)
	scale := m.diary.EffectiveYearConfig(m.periodFilter).GradingScale

	for i, name := range m.tr.Nav.Tabs {
		items = append(items, paletteItem{
			kind:     palKindTab,
			cat:      m.tr.Palette.CatNav,
			title:    name,
			subtitle: fmt.Sprintf("[%d]", i+1),
			tab:      activeTab(i),
		})
	}

	actions := []struct {
		id, title, hint string
	}{
		{"weekly_review", m.tr.Palette.ActWeeklyReview, "W"},
		{"wrapped", m.tr.Palette.ActWrapped, "5 + w"},
		{"batch_quickcmd", func() string {
			if m.diary.Settings.Language == i18n.LangRU {
				return "Пакетный ввод из буфера (предпросмотр)"
			}
			return "Batch Quick-Add from clipboard (preview)"
		}(), "Ctrl+V"},
		{"health_forecast", func() string {
			if m.diary.Settings.Language == i18n.LangRU {
				return "Индекс успеваемости и прогноз"
			}
			return "Academic Health & Forecast"
		}(), "Health"},
		{"gpa_planner", m.tr.Palette.ActGPAPlanner, "Ctrl+G"},
		{"config_editor", m.tr.Palette.ActConfigEditor, "8 + C"},
		{"tg_settings", m.tr.Palette.ActTGSettings, "8 + T"},
		{"global_find", m.tr.Palette.ActGlobalFind, "Ctrl+F"},
		{"day_plan", m.tr.Palette.ActDayPlan, "1 + D"},
		{"exam_prep", m.tr.Palette.ActExamPrep, "4 + P"},
		{"review_cards", m.tr.Palette.ActReviewCards, "E"},
		{"holidays", m.tr.Palette.ActHolidays, "Y + h"},
		{"overrides", m.tr.Palette.ActOverrides, "7 + O"},
		{"subject_card", m.tr.Palette.ActSubjectCard, "I"},
		{"years", m.tr.Palette.ActYears, "Y"},
		{"bells", m.tr.Palette.ActBells, "7 + g"},
		{"copy_day", m.tr.Palette.ActCopyDay, "7 + C"},
		{"scale", m.tr.Palette.ActScale, "S"},
		{"calendar", m.tr.Palette.ActCalendar, "K"},
		{"attendance", m.tr.Palette.ActAttendance, "A"},
		{"remarks", m.tr.Palette.ActRemarks, "M"},
		{"yank", m.tr.Palette.ActYank, "y"},
		{"snapshots", m.tr.Palette.ActSnapshots, "Z"},
		{"week_cycle", m.tr.Palette.ActWeekCycle, "7 + w"},
		{"weight_profile", m.tr.Palette.ActWeightProf, "8 + w"},
		{"focus_top", m.tr.Palette.ActFocusTop, "F"},
		{"calc", m.tr.Palette.ActCalc, "c"},
		{"scenarios", m.tr.Palette.ActScenarios, "c + Tab"},
		{"matrix", m.tr.Palette.ActMatrix, "5 + v"},
		{"drafts", m.tr.Palette.ActDrafts, "P"},
		{"history", m.tr.Palette.ActHistory, "U"},
		{"notify", m.tr.Palette.ActNotify, "N"},
		{"backup", m.tr.Palette.ActBackup, "b"},
		{"backups", m.tr.Palette.ActBackups, "B"},
		{"export", m.tr.Palette.ActExport, "e"},
		{"import", m.tr.Palette.ActImport, "i"},
		{"lang", m.tr.Palette.ActLang, "L"},
		{"theme", m.tr.Palette.ActTheme, "t"},
		{"clear_filters", m.tr.Palette.ActClearFlt, "Esc"},
	}
	for _, act := range actions {
		items = append(items, paletteItem{
			kind:     palKindAction,
			cat:      m.tr.Palette.CatAction,
			title:    act.title,
			subtitle: act.hint,
			actionID: act.id,
		})
	}

	filters := []struct {
		id, title, hint string
	}{
		{"flt_remarks", m.tr.Grades.QFilterRemarks, "2 + !"},
		{"flt_overdue_hw", m.tr.Stats.QFilterOverdueHW, "3 + o"},
		{"flt_prio_hw", m.tr.Stats.QFilterPrioHW, "3 + !"},
		{"flt_risk_stats", m.tr.Stats.QFilterRiskStats, "5 + o"},
		{"flt_exams_7d", m.tr.Stats.QFilterExams7d, "4 + o"},
		{"flt_drafts", m.tr.Stats.QFilterDrafts, "2 + o"},
	}
	for _, flt := range filters {
		items = append(items, paletteItem{
			kind:     palKindFilter,
			cat:      m.tr.Palette.CatFilter,
			title:    flt.title,
			subtitle: flt.hint,
			actionID: flt.id,
		})
	}

	for _, st := range m.cachedSubjectStatsFor(m.periodFilter, "", m.includeDrafts, now) {
		items = append(items, paletteItem{
			kind:     palKindSubject,
			cat:      m.tr.Palette.CatSubject,
			title:    st.Subject,
			subtitle: fmt.Sprintf("%s («%s») • %s", domain.FormatAverage(st.Average, scale), domain.FormatGradeValue(st.PeriodGrade100, scale), fmt.Sprintf(m.tr.Palette.SubjOpenFmt, st.Subject)),
			subject:  st.Subject,
		})
	}

	for _, h := range m.diary.FilterHomeworks("", true) {
		items = append(items, paletteItem{
			kind:     palKindHW,
			cat:      m.tr.Palette.CatHW,
			title:    fmt.Sprintf("%s — %s", h.Subject, h.Task),
			subtitle: h.DueDate,
			targetID: h.ID,
		})
	}

	for _, ex := range m.diary.FilterExams("", true, now) {
		items = append(items, paletteItem{
			kind:     palKindExam,
			cat:      m.tr.Palette.CatExam,
			title:    fmt.Sprintf("%s — %s", ex.Subject, ex.Title),
			subtitle: fmt.Sprintf("%s • %s", ex.Date, ex.Kind),
			targetID: ex.ID,
		})
	}

	return items
}

func (o *paletteOverlay) filteredItems(m Model, now time.Time) (matched []paletteItem, total int) {
	all := o.ensureItemsCached(m, now)
	total = len(all)

	rawQuery := strings.TrimSpace(o.input.Value())
	if rawQuery == o.cachedQuery {
		return o.cachedFiltered, total
	}
	if rawQuery == "" {
		o.cachedQuery = ""
		o.cachedFiltered = all
		return all, total
	}

	matched = make([]paletteItem, 0, len(all)+1)
	if qCmd, _, ok := quickcmd.Parse(rawQuery, m.quickCmdOptions(now)); ok {
		matched = append(matched, paletteItem{
			kind:     palKindQuick,
			cat:      m.tr.Palette.CatQuick,
			title:    qCmd.Preview,
			subtitle: m.tr.Palette.QuickHint,
			quick:    qCmd,
		})
	}

	type scoredItem struct {
		item  paletteItem
		score int
	}
	tokens := strings.Fields(strings.ToLower(rawQuery))
	scored := make([]scoredItem, 0, len(all))
	for _, it := range all {
		if sc, ok := fuzzyMatchItem(tokens, it); ok {
			scored = append(scored, scoredItem{item: it, score: sc})
		}
	}
	slices.SortStableFunc(scored, func(a, b scoredItem) int {
		return cmp.Compare(b.score, a.score)
	})
	for _, si := range scored {
		matched = append(matched, si.item)
	}
	o.cachedQuery = rawQuery
	o.cachedFiltered = matched
	return matched, total
}

func (o *paletteOverlay) maxRows(m Model) int {
	return max(5, min(10, m.height-18))
}

func (o *paletteOverlay) headerBlock(m Model, matchedCount, total int, innerW int, now time.Time) string {
	_, quickHint, quickOK := quickcmd.Parse(o.input.Value(), m.quickCmdOptions(now))
	cntText := fmt.Sprintf(m.tr.Palette.CountFmt, matchedCount, total)
	titleMax := max(10, innerW-lipgloss.Width(cntText)-3)

	var b strings.Builder
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Center,
		m.theme.SectionTitle.Render(truncate(m.tr.Palette.Modal, titleMax)),
		"   ",
		m.theme.Muted.Render(cntText),
	))
	b.WriteString("\n\n")
	b.WriteString(o.input.View())
	if !quickOK && quickHint != "" {
		b.WriteString("\n\n")
		b.WriteString(m.theme.Soon.Render("  " + truncate(quickHint, max(16, innerW-2))))
	}
	return b.String()
}

func (o *paletteOverlay) listFirstRowY(m Model, now time.Time) int {
	items, total := o.filteredItems(m, now)
	innerW := max(20, m.boxWidth(86)-6)
	return m.overlayBodyStartY(o.headerBlock(m, len(items), total, innerW, now))
}

func (o *paletteOverlay) executeItem(m *Model, it paletteItem, now time.Time) tea.Cmd {
	m.closeOverlay()

	switch it.kind {
	case palKindQuick:
		return m.executeQuickCmd(it.quick, now)

	case palKindTab:
		m.switchTab(it.tab)
		m.clampCursors()
		return nil

	case palKindAction:
		switch it.actionID {
		case "weekly_review":
			return m.openWeeklyReviewOverlay()
		case "wrapped":
			return m.openWrappedOverlay()
		case "batch_quickcmd":
			return m.openBatchQuickCmdOverlay()
		case "health_forecast":
			return m.openHealthOverlay()
		case "config_editor":
			return m.openConfigEditorOverlay()
		case "tg_settings":
			return m.openTGSettingsOverlay()
		case "global_find":
			return m.openGlobalSearchOverlay()
		case "overrides":
			return m.openOverridesOverlay()
		case "day_plan":
			return m.openDayPlanOverlay()
		case "exam_prep":
			return m.openExamPrepOverlay()
		case "review_cards":
			return m.openReviewOverlay()
		case "holidays":
			return m.openHolidaysOverlay()
		case "subject_card":
			subj := m.currentSelectedSubject()
			if subj == "" {
				if all := m.diary.UniqueSubjects(); len(all) > 0 {
					subj = all[0]
				}
			}
			return m.openSubjectCardOverlay(subj)
		case "gpa_planner":
			return m.openGPAPlannerOverlay()
		case "years":
			return m.openYearsOverlay("")
		case "bells":
			return m.openBellsOverlay(0)
		case "copy_day":
			m.switchTab(tabSchedule)
			return m.openCopyDayForm(m.dayCursor)
		case "scale":
			m.cycleGradingScale()
		case "calendar":
			return m.openCalendarOverlay()
		case "attendance":
			return m.openAttendanceOverlay(0)
		case "remarks":
			return m.openRemarksOverlay(0)
		case "yank":
			return m.yankCurrentContext()
		case "snapshots":
			return m.openSnapshotsOverlay()
		case "week_cycle":
			m.switchTab(tabSchedule)
			m.cycleScheduleWeek()
		case "weight_profile":
			m.cycleWeightProfile()
		case "focus_top":
			if !m.diary.IsOperationalYear() {
				m.setStatus(m.tr.Focus.StatusNoItem, true)
				return nil
			}
			queue := m.cachedSmartQueue(now)
			if len(queue) == 0 {
				m.setStatus(m.tr.Focus.StatusNoItem, true)
			} else {
				top := queue[0]
				m.focusOnTarget(top.Kind, top.ID, top.Subject, top.Title)
			}
		case "calc":
			return m.openCalculatorForSubject(m.currentSelectedSubject(), false)
		case "scenarios":
			return m.openCalculatorForSubject(m.currentSelectedSubject(), true)
		case "matrix":
			m.switchTab(tabStats)
			m.statsCompare = false
			m.statsMatrix = !m.statsMatrix
			m.clampCursors()
			if m.statsMatrix {
				m.setStatus(m.tr.Stats.StatusMatrix, false)
			} else {
				m.setStatus(m.tr.Stats.StatusTargets, false)
			}
		case "drafts":
			m.toggleDraftPreview()
		case "history":
			return m.openHistoryOverlay()
		case "notify":
			m.toggleNotifications()
		case "backup":
			m.createBackup()
		case "backups":
			return m.openBackupsOverlay()
		case "export":
			return m.openExportForm()
		case "import":
			return m.openImportForm()
		case "lang":
			m.toggleLanguage()
		case "theme":
			m.cycleTheme()
		case "clear_filters":
			m.clearAllFilters()
			m.setStatus(m.tr.Stats.StatusAllFiltersClr, false)
		}
		return nil

	case palKindFilter:
		m.clearSelections()
		switch it.actionID {
		case "flt_remarks":
			m.switchTab(tabGrades)
			m.filters.onlyRemarks = !m.filters.onlyRemarks
			if m.filters.onlyRemarks {
				m.filters.onlyDraftGrades = false
			}
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Grades.QFilterRemarks, m.filters.onlyRemarks)
		case "flt_overdue_hw":
			m.switchTab(tabHomework)
			m.filters.onlyOverdueHW = !m.filters.onlyOverdueHW
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterOverdueHW, m.filters.onlyOverdueHW)
		case "flt_prio_hw":
			m.switchTab(tabHomework)
			m.filters.onlyPriorityHW = !m.filters.onlyPriorityHW
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterPrioHW, m.filters.onlyPriorityHW)
		case "flt_risk_stats":
			m.switchTab(tabStats)
			m.filters.onlyRiskStats = !m.filters.onlyRiskStats
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterRiskStats, m.filters.onlyRiskStats)
		case "flt_exams_7d":
			m.switchTab(tabExams)
			m.filters.onlyExams7d = !m.filters.onlyExams7d
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterExams7d, m.filters.onlyExams7d)
		case "flt_drafts":
			m.switchTab(tabGrades)
			m.filters.onlyDraftGrades = !m.filters.onlyDraftGrades
			if m.filters.onlyDraftGrades {
				m.filters.onlyRemarks = false
			}
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterDrafts, m.filters.onlyDraftGrades)
		}
		return nil

	case palKindSubject:
		m.switchTab(tabStats)
		m.statsMatrix = false
		m.statsCompare = false
		m.filters.onlyRiskStats = false
		m.filters.searchQuery = ""
		return m.openCalculatorForSubject(it.subject, false)

	case palKindHW:
		m.switchTab(tabHomework)
		m.filters.searchQuery = ""
		m.filters.onlyOverdueHW = false
		m.filters.onlyPriorityHW = false
		m.hideDoneHW = false
		m.selectHWByID(it.targetID)
		return nil

	case palKindExam:
		m.switchTab(tabExams)
		m.filters.searchQuery = ""
		m.filters.onlyExams7d = false
		m.hidePastExams = false
		m.selectExamByID(it.targetID)
		return nil
	}
	return nil
}

func (o *paletteOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	now := m.now()
	items, _ := o.filteredItems(*m, now)

	switch msg.String() {
	case "esc":
		m.closeOverlay()
		return nil

	case "up", "ctrl+p":
		if len(items) > 0 {
			o.cursor = (o.cursor + len(items) - 1) % len(items)
		}
		return nil

	case "down", "ctrl+n":
		if len(items) > 0 {
			o.cursor = (o.cursor + 1) % len(items)
		}
		return nil

	case "enter":
		if len(items) == 0 {
			if _, hint, ok := quickcmd.Parse(o.input.Value(), m.quickCmdOptions(now)); !ok && hint != "" {
				m.setStatus(hint, true)
				return nil
			}
			m.closeOverlay()
			return nil
		}
		if o.cursor >= len(items) {
			o.cursor = 0
		}
		return o.executeItem(m, items[o.cursor], now)
	}

	var cmd tea.Cmd
	o.input, cmd = o.input.Update(msg)
	o.cursor = 0
	return cmd
}

func (o *paletteOverlay) UpdateMsg(_ *Model, msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	o.input, cmd = o.input.Update(msg)
	return cmd
}

func (o *paletteOverlay) SyncTheme(m *Model) {
	o.input.SetStyles(textinput.DefaultStyles(m.theme.IsDark))
}

func (o *paletteOverlay) Footer(m Model) string { return m.tr.Footers.Palette }

func (o *paletteOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	items, _ := o.filteredItems(*m, m.now())
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < len(items)-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *paletteOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	now := m.now()
	items, _ := o.filteredItems(*m, now)
	start, end := visibleWindow(len(items), o.cursor, o.maxRows(*m))
	relRow := msg.Y - o.listFirstRowY(*m, now)
	if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
		alreadySel := o.cursor == idx
		o.cursor = idx
		if alreadySel {
			return o.executeItem(m, items[idx], now)
		}
	}
	return nil
}

func (m Model) paletteCategoryStyle(kind paletteItemKind) lipgloss.Style {
	switch kind {
	case palKindQuick:
		return m.theme.StatusOK
	case palKindTab:
		return m.theme.PeriodBadge
	case palKindAction:
		return m.theme.SimBadge
	case palKindFilter:
		return m.theme.FilterBadge
	case palKindSubject:
		return m.theme.TierStyle(3)
	case palKindHW:
		return m.theme.TierStyle(2)
	case palKindExam:
		return m.theme.Urgent
	default:
		return m.theme.Muted
	}
}

func (o *paletteOverlay) View(m Model) string {
	now := m.now()
	items, total := o.filteredItems(m, now)

	boxW := m.boxWidth(86)
	innerW := max(20, boxW-6)
	header := o.headerBlock(m, len(items), total, innerW, now)

	if len(items) == 0 {
		return m.renderOverlayFrame(boxW, header, m.theme.Muted.Render(m.tr.Palette.Empty))
	}

	cur := max(0, min(len(items)-1, o.cursor))
	start, end := visibleWindow(len(items), cur, o.maxRows(m))

	titleW := max(14, (innerW-12)*60/100)
	subW := max(8, innerW-12-titleW)

	var body strings.Builder
	for i := start; i < end; i++ {
		it := items[i]
		sel := i == cur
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
		body.WriteString(row)
		body.WriteByte('\n')
	}

	if end < len(items) || start > 0 {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(items))))
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}
