package tui

import (
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"ediary/internal/domain"
	"ediary/internal/service"
)

func (m Model) updateNormal(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	now := m.now()
	m.clampCursors()
	key := msg.String()

	if m.pendingG {
		m.pendingG = false
		if key == "g" {
			m.jumpCursorEdge(false)
			return m, nil
		}
	}

	switch key {
	case "q":
		m.persistFocusTimer(true)
		return m, tea.Quit

	case "?":
		m.openOverlay(&helpOverlay{})
		return m, nil

	case "ctrl+f":
		cmd := m.openGlobalSearchOverlay()
		return m, cmd

	case "ctrl+g":
		cmd := m.openGPAPlannerOverlay()
		return m, cmd

	case ":", "ctrl+p":
		cmd := m.openPaletteOverlay()
		return m, cmd

	case "W":
		cmd := m.openWeeklyReviewOverlay()
		return m, cmd

	case "E":
		cmd := m.openReviewOverlay()
		return m, cmd

	case "T":
		if m.tab == tabSettings {
			cmd := m.openTGSettingsOverlay()
			return m, cmd
		}

	case "G":
		m.jumpCursorEdge(true)
		return m, nil

	case "home":
		m.jumpCursorEdge(false)
	case "end":
		m.jumpCursorEdge(true)
	case "ctrl+d", "pgdown":
		m.moveCursor(m.halfPageStep())
	case "ctrl+u", "pgup":
		m.moveCursor(-m.halfPageStep())

	case "I":
		subj := m.currentSelectedSubject()
		if subj == "" {
			m.setStatus(m.tr.Errors.NoSubjectPick, true)
			return m, nil
		}
		cmd := m.openSubjectCardOverlay(subj)
		return m, cmd

	case "Y":
		cmd := m.openYearsOverlay("")
		return m, cmd

	case "S":
		m.cycleGradingScale()

	case "U":
		cmd := m.openHistoryOverlay()
		return m, cmd

	case "M":
		cmd := m.openRemarksOverlay(0)
		return m, cmd

	case "A":
		cmd := m.openAttendanceOverlay(0)
		return m, cmd

	case "K":
		cmd := m.openCalendarOverlay()
		return m, cmd

	case "y":
		return m, m.yankCurrentContext()

	case "Z":
		cmd := m.openSnapshotsOverlay()
		return m, cmd

	case "#":
		if m.tab == tabHomework {
			m.cycleHomeworkTagFilter()
		}

	case "esc":
		if m.selectionCountForTab(m.tab) > 0 {
			m.clearSelections()
			m.setStatus(m.tr.Bulk.StatusCleared, false)
			return m, nil
		}
		if m.filters.hasAny() {
			hadQuick := m.filters.hasQuick()
			m.clearAllFilters()
			if hadQuick {
				m.setStatus(m.tr.Stats.StatusAllFiltersClr, false)
			} else {
				m.setStatus(m.tr.Status.FilterCleared, false)
			}
			return m, nil
		}
		if m.tab == tabStats && m.statsCompare {
			m.statsCompare = false
			m.clampCursors()
			m.setStatus(m.tr.Stats.StatusTargets, false)
		}

	case "tab":
		if m.tab == tabStats && m.statsCompare {
			m.statsCompareYears = !m.statsCompareYears
			m.comparePairIdx = -1
			m.statCursor = 0
			m.clampCursors()
			return m, nil
		}
		m.switchTab((m.tab + 1) % tabCount)
	case "shift+tab":
		m.switchTab((m.tab + tabCount - 1) % tabCount)
	case "1":
		m.switchTab(tabDashboard)
	case "2":
		m.switchTab(tabGrades)
	case "3":
		m.switchTab(tabHomework)
	case "4":
		m.switchTab(tabExams)
	case "5":
		m.switchTab(tabStats)
	case "6":
		m.switchTab(tabFocus)
	case "7":
		m.switchTab(tabSchedule)
	case "8":
		m.switchTab(tabSettings)

	case "left", "h":
		switch {
		case m.tab == tabStats && m.statsCompare:
			m.stepComparePair(-1)
		case m.tab == tabSchedule:
			m.dayCursor = (m.dayCursor + domain.WeekdayCount - 1) % domain.WeekdayCount
			m.lessonCursor = 0
		case m.tab == tabFocus:
			m.cycleFocusSubject(-1)
		default:
			m.switchTab((m.tab + tabCount - 1) % tabCount)
		}

	case "right", "l":
		switch {
		case m.tab == tabStats && m.statsCompare:
			m.stepComparePair(1)
		case m.tab == tabSchedule:
			m.dayCursor = (m.dayCursor + 1) % domain.WeekdayCount
			m.lessonCursor = 0
		case m.tab == tabFocus:
			m.cycleFocusSubject(1)
		default:
			m.switchTab((m.tab + 1) % tabCount)
		}

	case "w":
		switch m.tab {
		case tabStats:
			cmd := m.openWrappedOverlay()
			return m, cmd
		case tabSchedule:
			m.cycleScheduleWeek()
		case tabSettings:
			m.cycleWeightProfile()
		}

	case "C":
		switch m.tab {
		case tabSettings:
			cmd := m.openConfigEditorOverlay()
			return m, cmd
		case tabSchedule:
			cmd := m.openCopyDayForm(m.dayCursor)
			return m, cmd
		case tabGrades:
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) {
				e := entries[m.gradeCursor]
				if e.IsRemark {
					cmd := m.openReviewCardFormFromRemark(e.Remark, false)
					return m, cmd
				}
				cmd := m.openReviewCardFormFromGrade(e.Grade, false)
				return m, cmd
			}
		}

	case "0":
		if m.tab == tabSchedule {
			todayDay := int(now.Weekday()) - 1
			if todayDay < 0 || todayDay >= domain.WeekdayCount {
				todayDay = 0
			}
			m.dayCursor = todayDay
			m.scheduleWeek = domain.CurrentWeekParity(now)
			m.lessonCursor = 0
			m.setStatus(fmt.Sprintf(m.tr.Schedule.StatusTodayJump, m.tr.Nav.Weekdays[todayDay]), false)
		}

	case "[":
		yc := m.diary.ActiveYearConfig()
		maxP := yc.PeriodCount()
		m.periodFilter = (m.periodFilter + maxP) % (maxP + 1)
		m.clearSelections()
		m.clampCursors()
		m.setStatus(fmt.Sprintf(m.tr.Status.PeriodSet, m.tr.PeriodLabel(m.periodFilter, yc.PeriodMode)), false)

	case "]":
		yc := m.diary.ActiveYearConfig()
		maxP := yc.PeriodCount()
		m.periodFilter = (m.periodFilter + 1) % (maxP + 1)
		m.clearSelections()
		m.clampCursors()
		m.setStatus(fmt.Sprintf(m.tr.Status.PeriodSet, m.tr.PeriodLabel(m.periodFilter, yc.PeriodMode)), false)

	case "o":
		switch m.tab {
		case tabGrades:
			m.filters.onlyDraftGrades = !m.filters.onlyDraftGrades
			if m.filters.onlyDraftGrades {
				m.filters.onlyRemarks = false
			}
			m.clearSelections()
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterDrafts, m.filters.onlyDraftGrades)
		case tabHomework:
			m.filters.onlyOverdueHW = !m.filters.onlyOverdueHW
			m.clearSelections()
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterOverdueHW, m.filters.onlyOverdueHW)
		case tabExams:
			m.filters.onlyExams7d = !m.filters.onlyExams7d
			m.clearSelections()
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterExams7d, m.filters.onlyExams7d)
		case tabStats:
			m.filters.onlyRiskStats = !m.filters.onlyRiskStats
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterRiskStats, m.filters.onlyRiskStats)
		case tabSchedule:
			var sel *domain.Lesson
			if !m.scheduleGrid {
				lessons := m.visibleLessons()
				if m.lessonCursor >= 0 && m.lessonCursor < len(lessons) {
					cp := lessons[m.lessonCursor]
					sel = &cp
				}
			}
			cmd := m.openScheduleOverrideForm(sel)
			return m, cmd
		}

	case "O":
		switch m.tab {
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				link := strings.TrimSpace(hws[m.hwCursor].Link)
				if link == "" {
					m.setStatus(m.tr.Homework.StatusLinkEmpty, true)
					return m, nil
				}
				if m.openURLFn != nil {
					if err := m.openURLFn(link); err != nil {
						m.setStatus(fmt.Sprintf(m.tr.Homework.StatusLinkErr, err), true)
						return m, nil
					}
				}
				m.setStatus(fmt.Sprintf(m.tr.Homework.StatusLinkOpened, truncate(link, 44)), false)
			}
		case tabSchedule:
			cmd := m.openOverridesOverlay()
			return m, cmd
		}

	case "!":
		switch m.tab {
		case tabGrades:
			m.filters.onlyRemarks = !m.filters.onlyRemarks
			if m.filters.onlyRemarks {
				m.filters.onlyDraftGrades = false
			}
			m.clearSelections()
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Grades.QFilterRemarks, m.filters.onlyRemarks)
		case tabHomework:
			m.filters.onlyPriorityHW = !m.filters.onlyPriorityHW
			m.clearSelections()
			m.clampCursors()
			m.notifyQuickFilter(m.tr.Stats.QFilterPrioHW, m.filters.onlyPriorityHW)
		}

	case "P":
		if m.tab == tabExams {
			cmd := m.openExamPrepOverlay()
			return m, cmd
		}
		m.toggleDraftPreview()

	case "N":
		m.toggleNotifications()

	case "F":
		switch m.tab {
		case tabDashboard:
			if !m.diary.IsOperationalYear() {
				m.setStatus(m.tr.Focus.StatusNoItem, true)
				return m, nil
			}
			if item, ok := m.selectedDashItem(now); ok && (item.kind == dashItemQueueHW || item.kind == dashItemQueueExam) {
				tKind := domain.TargetKindHW
				if item.kind == dashItemQueueExam {
					tKind = domain.TargetKindExam
				}
				m.focusOnTarget(tKind, item.id, item.subject, item.title)
				return m, nil
			}
			queue := m.cachedSmartQueue(now)
			if len(queue) == 0 {
				m.setStatus(m.tr.Focus.StatusNoItem, true)
			} else {
				top := queue[0]
				m.focusOnTarget(top.Kind, top.ID, top.Subject, top.Title)
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if len(hws) == 0 || m.hwCursor >= len(hws) {
				m.setStatus(m.tr.Focus.StatusNoItem, true)
			} else {
				h := hws[m.hwCursor]
				m.focusOnTarget(domain.TargetKindHW, h.ID, h.Subject, h.Task)
			}
		case tabExams:
			exams := m.visibleExams(now)
			if len(exams) == 0 || m.examCursor >= len(exams) {
				m.setStatus(m.tr.Focus.StatusNoItem, true)
			} else {
				ex := exams[m.examCursor]
				m.focusOnTarget(domain.TargetKindExam, ex.ID, ex.Subject, ex.Title)
			}
		}

	case "D":
		switch m.tab {
		case tabDashboard:
			cmd := m.openDayPlanOverlay()
			return m, cmd
		case tabGrades:
			if len(m.selGrades) > 0 {
				gradeIDs, _ := m.selectedGradeIDs()
				if len(gradeIDs) == 0 {
					m.clearSelections()
					m.setStatus(m.tr.Bulk.StatusNoChange, false)
					return m, nil
				}
				var frozenLbl string
				var noOp bool
				changed := 0
				ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					n, err := service.ToggleDraftBulk(d, gradeIDs, now)
					if errors.Is(err, service.ErrFrozenPeriod) {
						frozenLbl = m.frozenPeriodLabelForGrades(d, gradeIDs)
						return "", errNoOpMutation
					}
					if err != nil {
						return "", err
					}
					changed = n
					if changed == 0 {
						noOp = true
						return "", errNoOpMutation
					}
					return fmt.Sprintf(m.tr.Bulk.StatusDraftToggled, changed), nil
				})
				if frozenLbl != "" {
					m.setStatus(fmt.Sprintf(m.tr.Grades.ErrFrozenPeriod, frozenLbl), true)
					m.clearSelections()
				} else if !ok && noOp {
					m.setStatus(m.tr.Bulk.StatusNoChange, false)
					m.clearSelections()
				} else if ok {
					m.clearSelections()
				}
				return m, nil
			}
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) && !entries[m.gradeCursor].IsRemark {
				id := entries[m.gradeCursor].Grade.ID
				var frozenLbl string
				if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					err := service.ToggleGradeDraft(d, id, now)
					if errors.Is(err, service.ErrFrozenPeriod) {
						frozenLbl = m.frozenPeriodLabelForGrades(d, []int{id})
						return "", errNoOpMutation
					}
					if errors.Is(err, service.ErrNotFound) {
						return "", errRecordNotFound
					}
					return m.tr.Grades.StatusDraftToggled, err
				}) {
					m.selectEntryByID(false, id)
				} else if frozenLbl != "" {
					m.setStatus(fmt.Sprintf(m.tr.Grades.ErrFrozenPeriod, frozenLbl), true)
				}
			}
		}

	case ">":
		if m.tab == tabGrades && len(m.selGrades) > 0 {
			gradeIDs, remarkIDs := m.selectedGradeIDs()
			cmd := m.openBulkMovePeriodForm(gradeIDs, remarkIDs)
			return m, cmd
		}

	case "s":
		switch m.tab {
		case tabGrades:
			m.sortMode = (m.sortMode + 1) % 4
			m.setStatus(fmt.Sprintf(m.tr.Status.SortSet, m.tr.Nav.SortLabels[m.sortMode]), false)
		case tabStats:
			m.statsSort = (m.statsSort + 1) % domain.StatsSortCount
			m.clampCursors()
			m.setStatus(fmt.Sprintf(m.tr.Stats.StatusStatsSort, m.tr.Stats.SortLabels[m.statsSort]), false)
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				cmd := m.openSubtasksOverlay(hws[m.hwCursor].ID, 0)
				return m, cmd
			}
		case tabFocus:
			m.skipFocusPhase()
		}

	case "v":
		switch m.tab {
		case tabStats:
			m.statsCompare = false
			m.statsMatrix = !m.statsMatrix
			m.clampCursors()
			if m.statsMatrix {
				m.setStatus(m.tr.Stats.StatusMatrix, false)
			} else {
				m.setStatus(m.tr.Stats.StatusTargets, false)
			}
		case tabSchedule:
			m.scheduleGrid = !m.scheduleGrid
			if m.scheduleGrid {
				m.setStatus(m.tr.Schedule.StatusGridOn, false)
			} else {
				m.setStatus(m.tr.Schedule.StatusGridOff, false)
			}
		case tabGrades:
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) {
				e := entries[m.gradeCursor]
				k := gradeSelKey{isRemark: e.IsRemark, id: e.ID()}
				if m.selGrades[k] {
					delete(m.selGrades, k)
				} else {
					m.selGrades[k] = true
				}
				m.moveCursor(1)
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				id := hws[m.hwCursor].ID
				if m.selHW[id] {
					delete(m.selHW, id)
				} else {
					m.selHW[id] = true
				}
				m.moveCursor(1)
			}
		case tabExams:
			exams := m.visibleExams(now)
			if m.examCursor >= 0 && m.examCursor < len(exams) {
				id := exams[m.examCursor].ID
				if m.selExams[id] {
					delete(m.selExams, id)
				} else {
					m.selExams[id] = true
				}
				m.moveCursor(1)
			}
		}

	case "V":
		switch m.tab {
		case tabGrades:
			entries := m.visibleGrades()
			if len(m.selGrades) == len(entries) && len(entries) > 0 {
				clear(m.selGrades)
				m.setStatus(m.tr.Bulk.StatusCleared, false)
			} else if len(entries) > 0 {
				clear(m.selGrades)
				for _, e := range entries {
					m.selGrades[gradeSelKey{isRemark: e.IsRemark, id: e.ID()}] = true
				}
				m.setStatus(fmt.Sprintf(m.tr.Bulk.StatusSelectedAll, len(entries)), false)
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if len(m.selHW) == len(hws) && len(hws) > 0 {
				clear(m.selHW)
				m.setStatus(m.tr.Bulk.StatusCleared, false)
			} else if len(hws) > 0 {
				clear(m.selHW)
				for _, h := range hws {
					m.selHW[h.ID] = true
				}
				m.setStatus(fmt.Sprintf(m.tr.Bulk.StatusSelectedAll, len(hws)), false)
			}
		case tabExams:
			exams := m.visibleExams(now)
			if len(m.selExams) == len(exams) && len(exams) > 0 {
				clear(m.selExams)
				m.setStatus(m.tr.Bulk.StatusCleared, false)
			} else if len(exams) > 0 {
				clear(m.selExams)
				for _, ex := range exams {
					m.selExams[ex.ID] = true
				}
				m.setStatus(fmt.Sprintf(m.tr.Bulk.StatusSelectedAll, len(exams)), false)
			}
		}

	case "x":
		switch m.tab {
		case tabFocus:
			m.focus.resetPhase()
			if m.persistFocusTimer(false) {
				m.setStatus(m.tr.Focus.StatusReset, false)
			}
		case tabStats:
			m.statsCompare = !m.statsCompare
			if m.statsCompare {
				m.statsMatrix = false
				m.comparePairIdx = -1
				m.setStatus(m.tr.Stats.StatusCompareOn, false)
			} else {
				m.setStatus(m.tr.Stats.StatusTargets, false)
			}
			m.clampCursors()
		}

	case "g":
		switch m.tab {
		case tabStats:
			m.chartOverall = !m.chartOverall
			if m.chartOverall {
				m.setStatus(m.tr.Stats.StatusChartAll, false)
			} else {
				m.setStatus(m.tr.Stats.StatusChartSubj, false)
			}
		case tabFocus:
			m.toggleFocusHeatmapScope()
		case tabSchedule:
			cmd := m.openBellsOverlay(0)
			return m, cmd
		default:
			m.pendingG = true
		}

	case "m":
		if m.tab == tabStats {
			m.chartCumulative = !m.chartCumulative
			if m.chartCumulative {
				m.setStatus(m.tr.Stats.StatusChartCum, false)
			} else {
				m.setStatus(m.tr.Stats.StatusChartWeek, false)
			}
		}

	case "f":
		switch m.tab {
		case tabGrades:
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) {
				subj := entries[m.gradeCursor].Subject()
				if strings.EqualFold(m.filters.searchQuery, subj) {
					m.filters.searchQuery = ""
					m.clearSelections()
					m.clampCursors()
					m.setStatus(m.tr.Status.FilterCleared, false)
				} else {
					m.filters.searchQuery = subj
					m.clearSelections()
					m.clampCursors()
					m.setStatus(fmt.Sprintf(m.tr.Grades.StatusSubjFilterOn, subj), false)
				}
			}
		case tabHomework:
			m.hideDoneHW = !m.hideDoneHW
			m.clearSelections()
			m.clampCursors()
			if m.hideDoneHW {
				m.setStatus(m.tr.Homework.StatusHidden, false)
			} else {
				m.setStatus(m.tr.Homework.StatusShown, false)
			}
		case tabExams:
			m.hidePastExams = !m.hidePastExams
			m.clearSelections()
			m.clampCursors()
			if m.hidePastExams {
				m.setStatus(m.tr.Status.ExamsUpOnly, false)
			} else {
				m.setStatus(m.tr.Status.ExamsAll, false)
			}
		case tabFocus:
			m.cycleFocusTarget()
		}

	case "X":
		if m.tab == tabHomework {
			doneCnt := 0
			for _, h := range m.diary.FilterHomeworks("", false) {
				if h.Done {
					doneCnt++
				}
			}
			if doneCnt == 0 {
				m.setStatus(m.tr.Homework.StatusNoneClear, true)
				return m, nil
			}
			runClear := func(m *Model) tea.Cmd {
				removed := 0
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					removed = d.ClearDoneHomeworks(m.now())
					if removed == 0 {
						return "", errNoOpMutation
					}
					return fmt.Sprintf(m.tr.Homework.StatusCleared, removed), nil
				})
				if removed > 0 {
					m.clearSelections()
				}
				return nil
			}
			if m.appCfg.ConfirmDestructive {
				m.openConfirmOverlay(fmt.Sprintf(m.tr.Confirm.ClearDoneHWFmt, doneCnt), runClear)
				return m, nil
			}
			return m, runClear(&m)
		}

	case "t":
		m.cycleTheme()

	case "L":
		m.toggleLanguage()

	case "b":
		m.createBackup()

	case "B":
		cmd := m.openBackupsOverlay()
		return m, cmd

	case "n":
		subj := m.currentSelectedSubject()
		if subj == "" {
			m.setStatus(m.tr.Errors.NoSubjectPick, true)
			return m, nil
		}
		cmd := m.openSubjectNoteForm(subj)
		return m, cmd

	case "R":
		subj := m.currentSelectedSubject()
		if subj == "" {
			m.setStatus(m.tr.Errors.NoSubjectPick, true)
			return m, nil
		}
		cmd := m.openRenameSubjectForm(subj)
		return m, cmd

	case "u":
		m.applyUndoOrRedo(false)

	case "ctrl+r":
		m.applyUndoOrRedo(true)

	case "up", "k":
		m.moveCursor(-1)

	case "down", "j":
		m.moveCursor(1)

	case "a":
		switch m.tab {
		case tabHomework:
			cmd := m.openHWForm(nil)
			return m, cmd
		case tabExams:
			cmd := m.openExamForm(nil)
			return m, cmd
		case tabFocus:
			cmd := m.openLogStudyForm()
			return m, cmd
		case tabSchedule:
			cmd := m.openLessonForm(nil)
			return m, cmd
		case tabSettings:
			cmd := m.openSettingsForm()
			return m, cmd
		default:
			m.switchTab(tabGrades)
			cmd := m.openGradeForm(nil)
			return m, cmd
		}

	case "r":
		switch m.tab {
		case tabGrades:
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) {
				e := entries[m.gradeCursor]
				if e.IsRemark {
					r := e.Remark
					cmd := m.openRemarkForm(&r, false)
					return m, cmd
				}
				g := e.Grade
				cmd := m.openGradeForm(&g)
				return m, cmd
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				h := hws[m.hwCursor]
				cmd := m.openHWForm(&h)
				return m, cmd
			}
		case tabExams:
			exams := m.visibleExams(now)
			if m.examCursor >= 0 && m.examCursor < len(exams) {
				ex := exams[m.examCursor]
				cmd := m.openExamForm(&ex)
				return m, cmd
			}
		case tabFocus:
			sessions := m.diary.RecentStudySessions(m.filters.searchQuery)
			if m.focus.sessionCursor >= 0 && m.focus.sessionCursor < len(sessions) {
				s := sessions[m.focus.sessionCursor]
				cmd := m.openEditStudyForm(&s)
				return m, cmd
			}
		case tabSchedule:
			if !m.scheduleGrid {
				lessons := m.visibleLessons()
				if m.lessonCursor >= 0 && m.lessonCursor < len(lessons) {
					l := lessons[m.lessonCursor]
					cmd := m.openLessonForm(&l)
					return m, cmd
				}
			}
		case tabSettings:
			cmd := m.openSettingsForm()
			return m, cmd
		}

	case "p":
		switch m.tab {
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				id := hws[m.hwCursor].ID
				if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.ToggleHomeworkPriorityByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Homework.StatusPrioToggled, nil
				}) {
					m.selectHWByID(id)
				}
			}
		case tabFocus:
			m.cycleFocusPreset()
		case tabSchedule:
			if !m.scheduleGrid {
				lessons := m.visibleLessons()
				if m.lessonCursor >= 0 && m.lessonCursor < len(lessons) {
					id := lessons[m.lessonCursor].ID
					if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						nextP, ok := d.CycleLessonParityByID(id, now)
						if !ok {
							return "", errRecordNotFound
						}
						return fmt.Sprintf(m.tr.Schedule.StatusParityCycled, m.tr.Schedule.WeekParityLabels[nextP]), nil
					}) {
						m.selectLessonByID(id)
					}
				}
			}
		}

	case "space", " ":
		switch m.tab {
		case tabDashboard:
			m.toggleDashItemDone(now)
		case tabGrades:
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) && entries[m.gradeCursor].IsRemark {
				id := entries[m.gradeCursor].Remark.ID
				if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.ToggleRemarkResolvedByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Grades.StatusRemarkRes, nil
				}) {
					m.selectEntryByID(true, id)
				}
			}
		case tabHomework:
			if len(m.selHW) > 0 {
				ids := m.selectedHWIDs()
				done := 0
				var noOp bool
				ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					done = d.CompleteHomeworksBulk(ids, now)
					if done == 0 {
						noOp = true
						return "", errNoOpMutation
					}
					return fmt.Sprintf(m.tr.Bulk.StatusHWCompleted, done), nil
				})
				if !ok && noOp {
					m.setStatus(m.tr.Bulk.StatusNoChange, false)
					m.clearSelections()
				} else if ok {
					m.clearSelections()
				}
				return m, nil
			}
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				m.toggleHomeworkComplete(hws[m.hwCursor].ID)
			}
		case tabExams:
			if len(m.selExams) > 0 {
				ids := m.selectedExamIDs()
				changed := 0
				var noOp bool
				ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					changed = d.SetExamsPreparedBulk(ids, true, now)
					if changed == 0 {
						noOp = true
						return "", errNoOpMutation
					}
					return fmt.Sprintf(m.tr.Bulk.StatusExamsReady, changed), nil
				})
				if !ok && noOp {
					m.setStatus(m.tr.Bulk.StatusNoChange, false)
					m.clearSelections()
				} else if ok {
					m.clearSelections()
				}
				return m, nil
			}
			exams := m.visibleExams(now)
			if m.examCursor >= 0 && m.examCursor < len(exams) {
				id := exams[m.examCursor].ID
				if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.ToggleExamPreparedByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Status.ExamToggled, nil
				}) {
					m.selectExamByID(id)
				}
			}
		case tabFocus:
			cmd := m.toggleFocusTimer()
			return m, cmd
		}

	case "enter":
		switch m.tab {
		case tabDashboard:
			cmd := m.activateDashItem(now)
			return m, cmd
		case tabGrades:
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) {
				e := entries[m.gradeCursor]
				if e.IsRemark {
					r := e.Remark
					m.setStatus(fmt.Sprintf(m.tr.Grades.RemarkPopupFmt, r.Subject, r.Date.Format("2006-01-02"), r.Text), false)
					cmd := m.openRemarksOverlay(r.ID)
					return m, cmd
				}
				cmd := m.openSubjectCardOverlay(e.Grade.Subject)
				return m, cmd
			}
		case tabHomework:
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				m.toggleHomeworkComplete(hws[m.hwCursor].ID)
			}
		case tabExams:
			exams := m.visibleExams(now)
			if m.examCursor >= 0 && m.examCursor < len(exams) {
				id := exams[m.examCursor].ID
				if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.ToggleExamPreparedByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Status.ExamToggled, nil
				}) {
					m.selectExamByID(id)
				}
			}
		case tabStats:
			cmd := m.openCalculatorForSubject(m.currentSelectedSubject(), false)
			return m, cmd
		case tabFocus:
			cmd := m.toggleFocusTimer()
			return m, cmd
		case tabSettings:
			cmd := m.openSettingsForm()
			return m, cmd
		}

	case "c":
		cmd := m.openCalculatorForSubject(m.currentSelectedSubject(), false)
		return m, cmd

	case "/":
		cmd := m.openFilterForm()
		return m, cmd

	case "d", "delete":
		switch m.tab {
		case tabGrades:
			if len(m.selGrades) > 0 {
				gradeIDs, remarkIDs := m.selectedGradeIDs()
				cnt := len(gradeIDs) + len(remarkIDs)
				runDel := func(m *Model) tea.Cmd {
					var frozenLbl string
					var noOp bool
					removed := 0
					ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						n, err := service.DeleteGradesBulk(d, gradeIDs, remarkIDs, m.now())
						if errors.Is(err, service.ErrFrozenPeriod) {
							frozenLbl = m.frozenPeriodLabelForGrades(d, gradeIDs)
							return "", errNoOpMutation
						}
						if err != nil {
							return "", err
						}
						removed = n
						if removed == 0 {
							noOp = true
							return "", errNoOpMutation
						}
						return fmt.Sprintf(m.tr.Bulk.StatusDeleted, removed), nil
					})
					if frozenLbl != "" {
						m.setStatus(fmt.Sprintf(m.tr.Grades.ErrFrozenPeriod, frozenLbl), true)
						m.clearSelections()
					} else if !ok && noOp {
						m.setStatus(m.tr.Bulk.StatusNoChange, false)
						m.clearSelections()
					} else if ok {
						m.clearSelections()
					}
					return nil
				}
				if m.appCfg.ConfirmDestructive {
					m.openConfirmOverlay(fmt.Sprintf(m.tr.Confirm.DeleteBulkFmt, cnt), runDel)
					return m, nil
				}
				return m, runDel(&m)
			}
			entries := m.visibleGrades()
			if m.gradeCursor >= 0 && m.gradeCursor < len(entries) {
				e := entries[m.gradeCursor]
				if e.IsRemark {
					id := e.Remark.ID
					m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						if !d.DeleteRemarkByID(id, now) {
							return "", errRecordNotFound
						}
						return m.tr.Grades.StatusRemarkDeleted, nil
					})
				} else {
					id := e.Grade.ID
					var frozenLbl string
					if !m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						err := service.DeleteGrade(d, id, now)
						if errors.Is(err, service.ErrFrozenPeriod) {
							frozenLbl = m.frozenPeriodLabelForGrades(d, []int{id})
							return "", errNoOpMutation
						}
						if errors.Is(err, service.ErrNotFound) {
							return "", errRecordNotFound
						}
						return m.tr.Grades.StatusDeleted, err
					}) && frozenLbl != "" {
						m.setStatus(fmt.Sprintf(m.tr.Grades.ErrFrozenPeriod, frozenLbl), true)
					}
				}
			}
		case tabHomework:
			if len(m.selHW) > 0 {
				ids := m.selectedHWIDs()
				runDel := func(m *Model) tea.Cmd {
					removed := 0
					var noOp bool
					ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						removed = d.DeleteHomeworksBulk(ids, m.now())
						if removed == 0 {
							noOp = true
							return "", errNoOpMutation
						}
						return fmt.Sprintf(m.tr.Bulk.StatusDeleted, removed), nil
					})
					if !ok && noOp {
						m.setStatus(m.tr.Bulk.StatusNoChange, false)
						m.clearSelections()
					} else if ok {
						m.clearSelections()
					}
					return nil
				}
				if m.appCfg.ConfirmDestructive {
					m.openConfirmOverlay(fmt.Sprintf(m.tr.Confirm.DeleteBulkFmt, len(ids)), runDel)
					return m, nil
				}
				return m, runDel(&m)
			}
			hws := m.visibleHomeworks(now)
			if m.hwCursor >= 0 && m.hwCursor < len(hws) {
				id := hws[m.hwCursor].ID
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.DeleteHomeworkByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Homework.StatusDeleted, nil
				})
			}
		case tabExams:
			if len(m.selExams) > 0 {
				ids := m.selectedExamIDs()
				runDel := func(m *Model) tea.Cmd {
					removed := 0
					var noOp bool
					ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						removed = d.DeleteExamsBulk(ids, m.now())
						if removed == 0 {
							noOp = true
							return "", errNoOpMutation
						}
						return fmt.Sprintf(m.tr.Bulk.StatusDeleted, removed), nil
					})
					if !ok && noOp {
						m.setStatus(m.tr.Bulk.StatusNoChange, false)
						m.clearSelections()
					} else if ok {
						m.clearSelections()
					}
					return nil
				}
				if m.appCfg.ConfirmDestructive {
					m.openConfirmOverlay(fmt.Sprintf(m.tr.Confirm.DeleteBulkFmt, len(ids)), runDel)
					return m, nil
				}
				return m, runDel(&m)
			}
			exams := m.visibleExams(now)
			if m.examCursor >= 0 && m.examCursor < len(exams) {
				id := exams[m.examCursor].ID
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.DeleteExamByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Status.ExamDeleted, nil
				})
			}
		case tabFocus:
			sessions := m.diary.RecentStudySessions(m.filters.searchQuery)
			if m.focus.sessionCursor >= 0 && m.focus.sessionCursor < len(sessions) {
				id := sessions[m.focus.sessionCursor].ID
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.DeleteStudySessionByID(id, now) {
						return "", errRecordNotFound
					}
					return m.tr.Focus.StatusDeleted, nil
				})
			}
		case tabSchedule:
			if !m.scheduleGrid {
				lessons := m.visibleLessons()
				if m.lessonCursor >= 0 && m.lessonCursor < len(lessons) {
					id := lessons[m.lessonCursor].ID
					m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						if !d.DeleteLessonByID(id, now) {
							return "", errRecordNotFound
						}
						return m.tr.Schedule.StatusDeleted, nil
					})
				}
			}
		}

	case "e":
		cmd := m.openExportForm()
		return m, cmd

	case "i":
		cmd := m.openImportForm()
		return m, cmd
	}

	return m, nil
}
