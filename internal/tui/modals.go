package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/storage"
)

// Grade / Remark modal field indices (Category placed before Weight so weight auto-fills naturally).
const (
	gradeFieldSubject = iota
	gradeFieldValue
	gradeFieldCategory
	gradeFieldWeight
	gradeFieldQuarter
	gradeFieldDate
	gradeFieldComment
	gradeFieldDraftOrResolved
)

func (m Model) inputWidth() int {
	return max(24, m.boxWidth(74)-10)
}

func newTextInput(placeholder string, charLimit, width int, isDark bool) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.CharLimit = charLimit
	ti.SetWidth(width)
	ti.SetStyles(textinput.DefaultStyles(isDark))
	return ti
}

// focusField moves keyboard focus to a specific modal input field (e.g. on validation error).
func (m *Model) focusField(idx int) tea.Cmd {
	if idx < 0 || idx >= len(m.inputs) {
		return nil
	}
	prev := m.focusIndex
	m.inputs[m.focusIndex].Blur()
	m.focusIndex = idx

	// When stepping out of Category into an empty Weight field, pre-fill the category's standard weight.
	if (m.mode == modeAddGrade || m.mode == modeEditGrade) &&
		prev == gradeFieldCategory && idx == gradeFieldWeight &&
		len(m.inputs) > gradeFieldWeight &&
		strings.TrimSpace(m.inputs[gradeFieldWeight].Value()) == "" {
		if defW := domain.DefaultWeightForCategory(m.inputs[gradeFieldCategory].Value()); defW > 0 {
			m.inputs[gradeFieldWeight].SetValue(domain.FormatWeight(defW))
		}
	}

	return m.inputs[m.focusIndex].Focus()
}

// subjectFieldIndex returns the text input index that represents a subject name, or -1.
func (m Model) subjectFieldIndex() int {
	switch m.mode {
	case modeAddGrade, modeEditGrade, modeAddHW, modeEditHW, modeAddExam, modeEditExam,
		modeAddAttendance, modeEditAttendance, modeRenameSubject, modeLogStudy:
		return 0
	case modeAddLesson, modeEditLesson:
		return 1
	default:
		return -1
	}
}

// subjectSuggestion returns the first prefix-matching existing subject name.
func (m Model) subjectSuggestion() string {
	idx := m.subjectFieldIndex()
	if idx < 0 || idx != m.focusIndex || idx >= len(m.inputs) {
		return ""
	}
	cur := strings.TrimSpace(m.inputs[idx].Value())
	if cur == "" {
		return ""
	}
	low := strings.ToLower(cur)
	for _, subj := range m.diary.UniqueSubjects() {
		sLow := strings.ToLower(subj)
		if strings.HasPrefix(sLow, low) && sLow != low {
			return subj
		}
	}
	return ""
}

func (m Model) openGradeModal(existing *domain.Grade) (tea.Model, tea.Cmd) {
	now := m.now()
	m.focusIndex = 0
	m.editIsRemark = false
	m.editRemarkResolved = false
	w, dark := m.inputWidth(), m.theme.IsDark
	subj := newTextInput(m.tr.PhSubject, 40, w, dark)
	val := newTextInput(m.tr.PhGrade, 12, w, dark)
	catIn := newTextInput(m.tr.PhCategory, 20, w, dark)
	weight := newTextInput(m.tr.PhWeight, 5, w, dark)
	quarter := newTextInput(m.tr.PhQuarter, 1, w, dark)
	dateIn := newTextInput(m.tr.PhDate, 10, w, dark)
	comm := newTextInput(m.tr.PhComment, 140, w, dark)
	draftIn := newTextInput(m.tr.PhDraft, 5, w, dark)

	if existing != nil {
		m.mode = modeEditGrade
		m.editID = existing.ID
		subj.SetValue(existing.Subject)
		val.SetValue(strconv.Itoa(existing.Value))
		catIn.SetValue(existing.Category)
		weight.SetValue(domain.FormatWeight(existing.Weight))
		quarter.SetValue(strconv.Itoa(existing.Quarter))
		dateIn.SetValue(existing.Date.Format("2006-01-02"))
		comm.SetValue(existing.Comment)
		if existing.Draft {
			draftIn.SetValue(m.tr.YesWord)
		} else {
			draftIn.SetValue(m.tr.NoWord)
		}
	} else {
		m.mode = modeAddGrade
		m.editID = 0
		defaultQ := m.quarterFilter
		if defaultQ == 0 {
			defaultQ = domain.DefaultQuarter(now)
		}
		quarter.SetValue(strconv.Itoa(defaultQ))
		dateIn.SetValue(now.Format("2006-01-02"))
		draftIn.SetValue(m.tr.NoWord)
	}

	cmd := subj.Focus()
	m.inputs = []textinput.Model{subj, val, catIn, weight, quarter, dateIn, comm, draftIn}
	return m, cmd
}

// openRemarkModal opens the grade modal pre-filled with "!" to log a new standalone Remark.
func (m Model) openRemarkModal() (tea.Model, tea.Cmd) {
	updated, cmd := m.openGradeModal(nil)
	res := updated.(Model)
	res.inputs[gradeFieldValue].SetValue("!")
	return res, cmd
}

// openRemarkEditModal opens the grade modal bound to an existing Remark entity,
// exposing the Resolved toggle in field 7 alongside Subject, Quarter, Date, and Text.
func (m Model) openRemarkEditModal(existing *domain.Remark) (tea.Model, tea.Cmd) {
	updated, cmd := m.openGradeModal(nil)
	res := updated.(Model)
	res.mode = modeEditGrade
	res.editID = existing.ID
	res.editIsRemark = true
	res.editRemarkResolved = existing.Resolved
	res.inputs[gradeFieldSubject].SetValue(existing.Subject)
	res.inputs[gradeFieldValue].SetValue("!")
	res.inputs[gradeFieldQuarter].SetValue(strconv.Itoa(existing.Quarter))
	res.inputs[gradeFieldDate].SetValue(existing.Date.Format("2006-01-02"))
	res.inputs[gradeFieldComment].SetValue(existing.Text)
	res.inputs[gradeFieldDraftOrResolved].Placeholder = res.tr.PhRemarkResolved
	if existing.Resolved {
		res.inputs[gradeFieldDraftOrResolved].SetValue(res.tr.YesWord)
	} else {
		res.inputs[gradeFieldDraftOrResolved].SetValue(res.tr.NoWord)
	}
	return res, cmd
}

func (m Model) openHWModal(existing *domain.Homework) (tea.Model, tea.Cmd) {
	now := m.now()
	m.focusIndex = 0
	w, dark := m.inputWidth(), m.theme.IsDark
	subj := newTextInput(m.tr.PhSubject, 40, w, dark)
	task := newTextInput(m.tr.PhTask, 100, w, dark)
	due := newTextInput(m.tr.PhDate, 10, w, dark)
	prio := newTextInput(m.tr.PhYesNo, 5, w, dark)

	if existing != nil {
		m.mode = modeEditHW
		m.editID = existing.ID
		subj.SetValue(existing.Subject)
		task.SetValue(existing.Task)
		due.SetValue(existing.DueDate)
		if existing.Priority {
			prio.SetValue(m.tr.YesWord)
		} else {
			prio.SetValue(m.tr.NoWord)
		}
	} else {
		m.mode = modeAddHW
		m.editID = 0
		due.SetValue(now.AddDate(0, 0, 1).Format("2006-01-02"))
		prio.SetValue(m.tr.NoWord)
	}

	cmd := subj.Focus()
	m.inputs = []textinput.Model{subj, task, due, prio}
	return m, cmd
}

func (m Model) openExamModal(existing *domain.Exam) (tea.Model, tea.Cmd) {
	now := m.now()
	m.focusIndex = 0
	w, dark := m.inputWidth(), m.theme.IsDark
	subj := newTextInput(m.tr.PhSubject, 40, w, dark)
	title := newTextInput(m.tr.PhExamTitle, 80, w, dark)
	kind := newTextInput(m.tr.PhExamKind, 24, w, dark)
	dateIn := newTextInput(m.tr.PhDate, 10, w, dark)
	room := newTextInput(m.tr.PhRoom, 15, w, dark)
	notes := newTextInput(m.tr.PhExamNotes, 100, w, dark)

	if existing != nil {
		m.mode = modeEditExam
		m.editID = existing.ID
		subj.SetValue(existing.Subject)
		title.SetValue(existing.Title)
		kind.SetValue(existing.Kind)
		dateIn.SetValue(existing.Date)
		room.SetValue(existing.Room)
		notes.SetValue(existing.Notes)
	} else {
		m.mode = modeAddExam
		m.editID = 0
		kind.SetValue(m.tr.DefaultKind)
		dateIn.SetValue(now.AddDate(0, 0, 7).Format("2006-01-02"))
	}

	cmd := subj.Focus()
	m.inputs = []textinput.Model{subj, title, kind, dateIn, room, notes}
	return m, cmd
}

func (m Model) openLessonModal(existing *domain.Lesson) (tea.Model, tea.Cmd) {
	m.focusIndex = 0
	w, dark := m.inputWidth(), m.theme.IsDark
	start := newTextInput(m.tr.PhStartTime, 5, w, dark)
	subj := newTextInput(m.tr.PhSubject, 40, w, dark)
	room := newTextInput(m.tr.PhRoom, 15, w, dark)
	parity := newTextInput(m.tr.PhWeekParity, 16, w, dark)

	if existing != nil {
		m.mode = modeEditLesson
		m.editID = existing.ID
		start.SetValue(existing.StartTime)
		subj.SetValue(existing.Subject)
		room.SetValue(existing.Room)
		parity.SetValue(strconv.Itoa(existing.WeekParity))
	} else {
		m.mode = modeAddLesson
		m.editID = 0
		start.SetValue("08:30")
		parity.SetValue(strconv.Itoa(m.scheduleWeek))
	}

	cmd := start.Focus()
	m.inputs = []textinput.Model{start, subj, room, parity}
	return m, cmd
}

func (m Model) openSubjectNoteModal(subject string) (tea.Model, tea.Cmd) {
	m.mode = modeEditSubjectNote
	m.noteSubject = subject
	m.focusIndex = 0
	w, dark := m.inputWidth(), m.theme.IsDark

	teacher := newTextInput(m.tr.PhTeacher, 60, w, dark)
	goal := newTextInput(m.tr.PhTargetGrade, 1, w, dark)
	notes := newTextInput(m.tr.PhNotes, 160, w, dark)
	if existing, ok := m.diary.GetSubjectNote(subject); ok {
		teacher.SetValue(existing.Teacher)
		if existing.TargetGrade >= 3 && existing.TargetGrade <= 5 {
			goal.SetValue(strconv.Itoa(existing.TargetGrade))
		}
		notes.SetValue(existing.Notes)
	}

	cmd := teacher.Focus()
	m.inputs = []textinput.Model{teacher, goal, notes}
	return m, cmd
}

func (m Model) openRenameSubjectModal(subject string) (tea.Model, tea.Cmd) {
	m.mode = modeRenameSubject
	m.renameSubject = subject
	m.focusIndex = 0

	in := newTextInput(m.tr.PhSubject, 40, m.inputWidth(), m.theme.IsDark)
	in.SetValue(subject)
	in.CursorEnd()
	cmd := in.Focus()
	m.inputs = []textinput.Model{in}
	return m, cmd
}

func (m Model) openLogStudyModal() (tea.Model, tea.Cmd) {
	m.mode = modeLogStudy
	m.focusIndex = 0
	w, dark := m.inputWidth(), m.theme.IsDark

	subj := newTextInput(m.tr.PhSubject, 40, w, dark)
	subj.SetValue(m.currentFocusSubject())
	mins := newTextInput(m.tr.PhStudyMin, 3, w, dark)
	mins.SetValue(strconv.Itoa(m.focus.currentPreset().workMin))
	notes := newTextInput(m.tr.PhComment, 80, w, dark)

	cmd := subj.Focus()
	m.inputs = []textinput.Model{subj, mins, notes}
	return m, cmd
}

func (m Model) openSettingsModal() (tea.Model, tea.Cmd) {
	m.mode = modeEditSettings
	m.focusIndex = 0
	w, dark := m.inputWidth(), m.theme.IsDark

	owner := newTextInput(m.tr.PhOwner, 40, w, dark)
	owner.SetValue(m.diary.Owner)

	t3 := newTextInput("2.50", 5, w, dark)
	t3.SetValue(fmt.Sprintf("%.2f", m.diary.Settings.Threshold3))

	t4 := newTextInput("3.50", 5, w, dark)
	t4.SetValue(fmt.Sprintf("%.2f", m.diary.Settings.Threshold4))

	t5 := newTextInput("4.50", 5, w, dark)
	t5.SetValue(fmt.Sprintf("%.2f", m.diary.Settings.Threshold5))

	cmd := owner.Focus()
	m.inputs = []textinput.Model{owner, t3, t4, t5}
	return m, cmd
}

func (m Model) openFilterModal() (tea.Model, tea.Cmd) {
	m.mode = modeFilter
	m.focusIndex = 0

	q := newTextInput(m.tr.PhFilter, 50, m.inputWidth(), m.theme.IsDark)
	q.SetValue(m.searchQuery)
	cmd := q.Focus()
	m.inputs = []textinput.Model{q}
	return m, cmd
}

func (m Model) openExportModal() (tea.Model, tea.Cmd) {
	now := m.now()
	m.mode = modeExport
	m.focusIndex = 0

	f := newTextInput(m.tr.PhExport, 1024, m.inputWidth(), m.theme.IsDark)
	if m.tab == tabSchedule || m.tab == tabExams {
		f.SetValue(fmt.Sprintf("ediary_calendar_%s.ics", now.Format("2006-01-02")))
	} else {
		f.SetValue(fmt.Sprintf("diary_export_%s.json", now.Format("2006-01-02_15-04-05")))
	}
	cmd := f.Focus()
	m.inputs = []textinput.Model{f}
	return m, cmd
}

func (m Model) openImportModal() (tea.Model, tea.Cmd) {
	m.mode = modeImport
	m.focusIndex = 0

	f := newTextInput(m.tr.PhImport, 1024, m.inputWidth(), m.theme.IsDark)
	cmd := f.Focus()
	m.inputs = []textinput.Model{f}
	return m, cmd
}

func (m Model) isGradeModalRemark() bool {
	return (m.mode == modeAddGrade || m.mode == modeEditGrade) &&
		len(m.inputs) > gradeFieldDraftOrResolved &&
		isRemarkInput(m.inputs[gradeFieldValue].Value())
}

// isGradeModalFieldHidden reports whether a grade-modal field should be hidden and skipped.
// Category (2) and Weight (3) are hidden for remarks; field 7 is hidden on quick-add remark and shown as Resolved on edit.
func (m Model) isGradeModalFieldHidden(idx int) bool {
	if !m.isGradeModalRemark() {
		return false
	}
	if idx == gradeFieldCategory || idx == gradeFieldWeight {
		return true
	}
	if idx == gradeFieldDraftOrResolved && m.mode == modeAddGrade {
		return true
	}
	return false
}

func (m Model) updateModal(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		if m.mode == modeAddAttendance || m.mode == modeEditAttendance {
			m.mode = modeAttendance
		} else {
			m.mode = modeNormal
		}
		m.setStatus(m.tr.StatusCanceled, false)
		return m, nil

	case "ctrl+e":
		if sugg := m.subjectSuggestion(); sugg != "" {
			m.inputs[m.focusIndex].SetValue(sugg)
			m.inputs[m.focusIndex].CursorEnd()
			return m, nil
		}

	case "right":
		// Accept autocomplete when the cursor is already at the end of the subject input.
		if sugg := m.subjectSuggestion(); sugg != "" {
			curRunes := len([]rune(m.inputs[m.focusIndex].Value()))
			if m.inputs[m.focusIndex].Position() >= curRunes {
				m.inputs[m.focusIndex].SetValue(sugg)
				m.inputs[m.focusIndex].CursorEnd()
				return m, nil
			}
		}

	case "tab", "down":
		if len(m.inputs) > 1 {
			next := (m.focusIndex + 1) % len(m.inputs)
			for range len(m.inputs) {
				if !m.isGradeModalFieldHidden(next) {
					break
				}
				next = (next + 1) % len(m.inputs)
			}
			return m, m.focusField(next)
		}
		return m, nil

	case "shift+tab", "up":
		if len(m.inputs) > 1 {
			prev := (m.focusIndex + len(m.inputs) - 1) % len(m.inputs)
			for range len(m.inputs) {
				if !m.isGradeModalFieldHidden(prev) {
					break
				}
				prev = (prev + len(m.inputs) - 1) % len(m.inputs)
			}
			return m, m.focusField(prev)
		}
		return m, nil

	case "enter":
		next := m.focusIndex + 1
		for next < len(m.inputs) && m.isGradeModalFieldHidden(next) {
			next++
		}
		if next < len(m.inputs) {
			return m, m.focusField(next)
		}
		return m.submitModal()

	case "ctrl+s":
		return m.submitModal()
	}

	var cmd tea.Cmd
	m.inputs[m.focusIndex], cmd = m.inputs[m.focusIndex].Update(msg)
	return m, cmd
}

func parseYesNo(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "yes" || s == "y" || s == "да" || s == "д" || s == "1" || s == "!" || s == "+" || s == "~" || s == "true"
}

func parseDecimal(s string) (float64, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", ".")
	return strconv.ParseFloat(s, 64)
}

func parseWeekParityInput(s string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "0", "all", "every", "все", "обе":
		return domain.WeekAll, true
	case "1", "odd", "num", "numerator", "числ", "числитель", "неч", "нечетная":
		return domain.WeekOdd, true
	case "2", "even", "den", "denominator", "знам", "знаменатель", "чет", "четная":
		return domain.WeekEven, true
	default:
		return domain.WeekAll, false
	}
}

func isRemarkInput(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "!", "remark", "замечание":
		return true
	default:
		return false
	}
}

func (m Model) submitModal() (tea.Model, tea.Cmd) {
	now := m.now()
	switch m.mode {
	case modeAddGrade, modeEditGrade:
		subject := strings.TrimSpace(m.inputs[gradeFieldSubject].Value())
		valStr := strings.TrimSpace(m.inputs[gradeFieldValue].Value())
		quarter, errQ := strconv.Atoi(strings.TrimSpace(m.inputs[gradeFieldQuarter].Value()))
		dateStr := strings.TrimSpace(m.inputs[gradeFieldDate].Value())
		comment := strings.TrimSpace(m.inputs[gradeFieldComment].Value())

		if subject == "" {
			m.setStatus(m.tr.ErrSubjectEmpty, true)
			return m, m.focusField(gradeFieldSubject)
		}

		isRemark := isRemarkInput(valStr)
		val := 0
		weight := 1.0
		draft := false
		category := domain.GradeCatNone
		if !isRemark {
			var errVal error
			val, errVal = strconv.Atoi(valStr)
			if errVal != nil || val < 1 || val > 5 {
				m.setStatus(m.tr.ErrGradeRange, true)
				return m, m.focusField(gradeFieldValue)
			}
			category = domain.NormalizeGradeCategory(m.inputs[gradeFieldCategory].Value())
			rawW := strings.TrimSpace(m.inputs[gradeFieldWeight].Value())
			if rawW == "" {
				if defW := domain.DefaultWeightForCategory(category); defW > 0 {
					weight = defW
				}
			} else {
				var errW error
				weight, errW = parseDecimal(rawW)
				if errW != nil || weight < domain.MinWeight || weight > domain.MaxWeight {
					m.setStatus(m.tr.ErrWeightRange, true)
					return m, m.focusField(gradeFieldWeight)
				}
			}
			draft = parseYesNo(m.inputs[gradeFieldDraftOrResolved].Value())
		}

		if errQ != nil || quarter < 1 || quarter > 4 {
			m.setStatus(m.tr.ErrQuarterRange, true)
			return m, m.focusField(gradeFieldQuarter)
		}

		gradeDate := now
		if dateStr != "" {
			parsed, err := time.ParseInLocation("2006-01-02", dateStr, time.Local)
			if err != nil {
				m.setStatus(m.tr.ErrDateFormat, true)
				return m, m.focusField(gradeFieldDate)
			}
			gradeDate = parsed
		}

		if isRemark && comment == "" {
			m.setStatus(m.tr.ErrRemarkText, true)
			return m, m.focusField(gradeFieldComment)
		}

		var targetID int
		switch {
		case m.mode == modeEditGrade && m.editIsRemark && isRemark:
			targetID = m.editID
			resolved := m.editRemarkResolved
			if rawRes := strings.TrimSpace(m.inputs[gradeFieldDraftOrResolved].Value()); rawRes != "" {
				resolved = parseYesNo(rawRes)
			}
			m.commitMutation(func() {
				m.diary.UpdateRemarkByID(targetID, subject, quarter, comment, gradeDate, resolved)
			}, m.tr.StatusRemarkUpdated)
		case m.mode == modeEditGrade && m.editIsRemark && !isRemark:
			oldID := m.editID
			m.commitMutation(func() {
				m.diary.DeleteRemarkByID(oldID)
				// Reset draft to false so the old remark's Resolved field does not bleed into the new grade.
				targetID = m.diary.AddGradeWithCategory(subject, val, weight, quarter, category, comment, gradeDate, false)
			}, m.tr.StatusGradeUpdated)
		case m.mode == modeEditGrade && !m.editIsRemark && isRemark:
			oldID := m.editID
			m.commitMutation(func() {
				m.diary.DeleteGradeByID(oldID)
				// Always create an active remark so the old grade's Draft field does not bleed into Resolved.
				targetID = m.diary.AddRemark(subject, quarter, comment, gradeDate)
			}, fmt.Sprintf(m.tr.StatusRemarkAdded, subject))
		case m.mode == modeEditGrade:
			targetID = m.editID
			m.commitMutation(func() {
				m.diary.UpdateGradeWithCategoryByID(targetID, subject, val, weight, quarter, category, comment, gradeDate, draft)
			}, m.tr.StatusGradeUpdated)
		case isRemark:
			m.commitMutation(func() {
				targetID = m.diary.AddRemark(subject, quarter, comment, gradeDate)
			}, fmt.Sprintf(m.tr.StatusRemarkAdded, subject))
		default:
			m.commitMutation(func() {
				targetID = m.diary.AddGradeWithCategory(subject, val, weight, quarter, category, comment, gradeDate, draft)
			}, fmt.Sprintf(m.tr.StatusGradeAdded, val, domain.FormatWeight(weight), subject))
		}
		m.selectEntryByID(isRemark, targetID)
		m.mode = modeNormal

	case modeAddAttendance, modeEditAttendance:
		subject := strings.TrimSpace(m.inputs[0].Value())
		kindStr := strings.TrimSpace(m.inputs[1].Value())
		lessons, errL := strconv.Atoi(strings.TrimSpace(m.inputs[2].Value()))
		quarter, errQ := strconv.Atoi(strings.TrimSpace(m.inputs[3].Value()))
		dateStr := strings.TrimSpace(m.inputs[4].Value())
		reason := strings.TrimSpace(m.inputs[5].Value())

		if subject == "" {
			m.setStatus(m.tr.ErrSubjectEmpty, true)
			return m, m.focusField(0)
		}
		kind, okKind := domain.ParseAttendanceKind(kindStr)
		if !okKind {
			m.setStatus(m.tr.ErrAttKind, true)
			return m, m.focusField(1)
		}
		if errL != nil || lessons < 1 || lessons > 10 {
			m.setStatus(m.tr.ErrAttLessons, true)
			return m, m.focusField(2)
		}
		if errQ != nil || quarter < 1 || quarter > 4 {
			m.setStatus(m.tr.ErrQuarterRange, true)
			return m, m.focusField(3)
		}
		attDate := now
		if dateStr != "" {
			parsed, err := time.ParseInLocation("2006-01-02", dateStr, time.Local)
			if err != nil {
				m.setStatus(m.tr.ErrDateFormat, true)
				return m, m.focusField(4)
			}
			attDate = parsed
		}

		var targetID int
		if m.mode == modeEditAttendance {
			targetID = m.editID
			m.commitMutation(func() {
				m.diary.UpdateAttendanceByID(targetID, subject, kind, lessons, quarter, reason, attDate)
			}, m.tr.StatusAttUpdated)
		} else {
			m.commitMutation(func() {
				targetID = m.diary.AddAttendance(subject, kind, lessons, quarter, reason, attDate)
			}, fmt.Sprintf(m.tr.StatusAttAdded, m.tr.FormatAttendanceKind(kind), lessons, subject))
		}
		m.selectAttendanceByID(targetID)
		m.mode = modeAttendance

	case modeAddHW, modeEditHW:
		subject := strings.TrimSpace(m.inputs[0].Value())
		task := strings.TrimSpace(m.inputs[1].Value())
		due := strings.TrimSpace(m.inputs[2].Value())
		priority := parseYesNo(m.inputs[3].Value())

		if subject == "" {
			m.setStatus(m.tr.ErrHWFields, true)
			return m, m.focusField(0)
		}
		if task == "" {
			m.setStatus(m.tr.ErrHWFields, true)
			return m, m.focusField(1)
		}
		if due == "" {
			due = now.AddDate(0, 0, 1).Format("2006-01-02")
		} else if _, err := time.Parse("2006-01-02", due); err != nil {
			m.setStatus(m.tr.ErrDateFormat, true)
			return m, m.focusField(2)
		}

		var targetID int
		if m.mode == modeEditHW {
			targetID = m.editID
			m.commitMutation(func() {
				m.diary.UpdateHomeworkByID(targetID, subject, task, due, priority)
			}, m.tr.StatusHWUpdated)
		} else {
			m.commitMutation(func() {
				targetID = m.diary.AddHomework(subject, task, due, priority)
			}, fmt.Sprintf(m.tr.StatusHWAdded, subject))
		}
		m.selectHWByID(targetID)
		m.mode = modeNormal

	case modeAddExam, modeEditExam:
		subject := strings.TrimSpace(m.inputs[0].Value())
		title := strings.TrimSpace(m.inputs[1].Value())
		kind := strings.TrimSpace(m.inputs[2].Value())
		dateStr := strings.TrimSpace(m.inputs[3].Value())
		room := strings.TrimSpace(m.inputs[4].Value())
		notes := strings.TrimSpace(m.inputs[5].Value())

		if subject == "" {
			m.setStatus(m.tr.ErrExamFields, true)
			return m, m.focusField(0)
		}
		if title == "" {
			m.setStatus(m.tr.ErrExamFields, true)
			return m, m.focusField(1)
		}
		if _, err := time.Parse("2006-01-02", dateStr); err != nil {
			m.setStatus(m.tr.ErrDateFormat, true)
			return m, m.focusField(3)
		}

		var targetID int
		if m.mode == modeEditExam {
			targetID = m.editID
			m.commitMutation(func() {
				m.diary.UpdateExamByID(targetID, subject, title, kind, dateStr, room, notes)
			}, m.tr.StatusExamUpdated)
		} else {
			m.commitMutation(func() {
				targetID = m.diary.AddExam(subject, title, kind, dateStr, room, notes)
			}, fmt.Sprintf(m.tr.StatusExamAdded, title, dateStr))
		}
		m.selectExamByID(targetID)
		m.mode = modeNormal

	case modeAddLesson, modeEditLesson:
		start := strings.TrimSpace(m.inputs[0].Value())
		subject := strings.TrimSpace(m.inputs[1].Value())
		room := strings.TrimSpace(m.inputs[2].Value())
		parity, okParity := parseWeekParityInput(m.inputs[3].Value())

		if _, err := time.Parse("15:04", start); err != nil {
			m.setStatus(m.tr.ErrTimeFormat, true)
			return m, m.focusField(0)
		}
		if subject == "" {
			m.setStatus(m.tr.ErrSubjectEmpty, true)
			return m, m.focusField(1)
		}
		if !okParity {
			m.setStatus(m.tr.ErrWeekParity, true)
			return m, m.focusField(3)
		}

		var targetID int
		if m.mode == modeEditLesson {
			targetID = m.editID
			m.commitMutation(func() {
				m.diary.UpdateLessonByID(targetID, start, subject, room, parity)
			}, m.tr.StatusLessonUpdated)
		} else {
			day := m.dayCursor
			m.commitMutation(func() {
				targetID = m.diary.AddLesson(day, start, subject, room, parity)
			}, fmt.Sprintf(m.tr.StatusLessonAdded, subject, m.tr.Weekdays[day]))
		}
		m.selectLessonByID(targetID)
		m.mode = modeNormal

	case modeEditSubjectNote:
		teacher := strings.TrimSpace(m.inputs[0].Value())
		goalStr := strings.TrimSpace(m.inputs[1].Value())
		notes := strings.TrimSpace(m.inputs[2].Value())

		targetGrade := 0
		if goalStr != "" {
			g, err := strconv.Atoi(goalStr)
			if err != nil || g < 3 || g > 5 {
				m.setStatus(m.tr.ErrTargetRange, true)
				return m, m.focusField(1)
			}
			targetGrade = g
		}

		snap := m.diary.Clone()
		deleted := m.diary.UpsertSubjectNote(m.noteSubject, teacher, notes, targetGrade)
		if m.cache != nil {
			m.cache.Invalidate()
		}
		m.clampCursors()
		var okMsg string
		if deleted {
			okMsg = fmt.Sprintf(m.tr.StatusNoteDeleted, m.noteSubject)
		} else {
			okMsg = fmt.Sprintf(m.tr.StatusNoteSaved, m.noteSubject)
		}
		m.history.PushLabeled(snap, okMsg)
		m.saveAndNotify(okMsg)
		m.mode = modeNormal

	case modeRenameSubject:
		newName := strings.TrimSpace(m.inputs[0].Value())
		if newName == "" || newName == m.renameSubject {
			m.setStatus(m.tr.ErrSameSubject, true)
			return m, m.focusField(0)
		}
		oldName := m.renameSubject
		var count int
		m.commitMutation(func() {
			count = m.diary.RenameSubject(oldName, newName)
			if m.focus.subject == oldName {
				m.focus.subject = newName
			}
		}, fmt.Sprintf(m.tr.StatusSubjRenamed, oldName, newName, count))
		m.mode = modeNormal

	case modeLogStudy:
		subject := strings.TrimSpace(m.inputs[0].Value())
		mins, errM := strconv.Atoi(strings.TrimSpace(m.inputs[1].Value()))
		notes := strings.TrimSpace(m.inputs[2].Value())

		if subject == "" {
			m.setStatus(m.tr.ErrSubjectEmpty, true)
			return m, m.focusField(0)
		}
		if errM != nil || mins < 1 || mins > 600 {
			m.setStatus(m.tr.ErrMinutesRange, true)
			return m, m.focusField(1)
		}

		m.commitMutation(func() {
			m.diary.AddStudySession(subject, mins, notes, now)
		}, fmt.Sprintf(m.tr.StatusFocusLogged, mins, subject))
		m.focus.sessionCursor = 0
		m.mode = modeNormal

	case modeEditSettings:
		owner := strings.TrimSpace(m.inputs[0].Value())
		t3, err3 := parseDecimal(m.inputs[1].Value())
		t4, err4 := parseDecimal(m.inputs[2].Value())
		t5, err5 := parseDecimal(m.inputs[3].Value())

		if owner == "" {
			m.setStatus(m.tr.ErrOwnerEmpty, true)
			return m, m.focusField(0)
		}
		if err3 != nil {
			m.setStatus(m.tr.ErrThreshOrder, true)
			return m, m.focusField(1)
		}
		if err4 != nil {
			m.setStatus(m.tr.ErrThreshOrder, true)
			return m, m.focusField(2)
		}
		if err5 != nil || !(t3 > 1.0 && t3 < t4 && t4 < t5 && t5 <= 5.0) {
			m.setStatus(m.tr.ErrThreshOrder, true)
			return m, m.focusField(3)
		}
		m.commitMutation(func() {
			m.diary.Owner = owner
			m.diary.Settings.Threshold3 = t3
			m.diary.Settings.Threshold4 = t4
			m.diary.Settings.Threshold5 = t5
		}, m.tr.StatusSettingsSaved)
		m.mode = modeNormal

	case modeFilter:
		m.searchQuery = strings.TrimSpace(m.inputs[0].Value())
		m.clampCursors()
		if m.searchQuery == "" {
			m.setStatus(m.tr.StatusFilterCleared, false)
		} else {
			m.setStatus(fmt.Sprintf(m.tr.StatusFilterSet, m.searchQuery), false)
		}
		m.mode = modeNormal

	case modeExport:
		outFile, err := storage.ExportAt(m.diary, m.quarterFilter, m.inputs[0].Value(), m.includeDrafts, now, m.tr)
		if err != nil {
			m.setStatus(fmt.Sprintf(m.tr.StatusExportErr, err), true)
			return m, m.focusField(0)
		}
		m.mode = modeNormal
		m.setStatus(fmt.Sprintf(m.tr.StatusExported, outFile), false)

	case modeImport:
		path := strings.TrimSpace(m.inputs[0].Value())
		preview, err := storage.PreviewImport(m.diary, path)
		if err != nil {
			m.setStatus(fmt.Sprintf(m.tr.StatusImportErr, err), true)
			return m, m.focusField(0)
		}
		return m.openImportPreviewModal(preview)
	}

	return m, nil
}

func (m Model) renderModal() string {
	var title string
	var labels []string

	switch m.mode {
	case modeAddGrade:
		title = m.tr.ModalAddGrade
		labels = []string{m.tr.LblSubject, m.tr.LblGradeVal, m.tr.LblCategory, m.tr.LblWeight, m.tr.LblQuarter, m.tr.LblDate, m.tr.LblComment, m.tr.LblDraft}
	case modeEditGrade:
		title = m.tr.ModalEditGrade
		lastToggle := m.tr.LblDraft
		if m.isGradeModalRemark() {
			lastToggle = m.tr.LblRemarkResolved
		}
		labels = []string{m.tr.LblSubject, m.tr.LblGradeVal, m.tr.LblCategory, m.tr.LblWeight, m.tr.LblQuarter, m.tr.LblDate, m.tr.LblComment, lastToggle}
	case modeAddAttendance:
		title = m.tr.ModalAddAtt
		labels = []string{m.tr.LblSubject, m.tr.LblAttKind, m.tr.LblAttLessons, m.tr.LblQuarter, m.tr.LblDate, m.tr.LblAttReason}
	case modeEditAttendance:
		title = m.tr.ModalEditAtt
		labels = []string{m.tr.LblSubject, m.tr.LblAttKind, m.tr.LblAttLessons, m.tr.LblQuarter, m.tr.LblDate, m.tr.LblAttReason}
	case modeAddHW:
		title = m.tr.ModalAddHW
		labels = []string{m.tr.LblSubject, m.tr.LblTask, m.tr.LblDueDate, m.tr.LblPriority}
	case modeEditHW:
		title = m.tr.ModalEditHW
		labels = []string{m.tr.LblSubject, m.tr.LblTask, m.tr.LblDueDate, m.tr.LblPriority}
	case modeAddExam:
		title = m.tr.ModalAddExam
		labels = []string{m.tr.LblSubject, m.tr.LblExamTitle, m.tr.LblExamKind, m.tr.LblDate, m.tr.LblRoom, m.tr.LblExamNotes}
	case modeEditExam:
		title = m.tr.ModalEditExam
		labels = []string{m.tr.LblSubject, m.tr.LblExamTitle, m.tr.LblExamKind, m.tr.LblDate, m.tr.LblRoom, m.tr.LblExamNotes}
	case modeAddLesson:
		title = fmt.Sprintf(m.tr.ModalAddLesson, m.tr.Weekdays[m.dayCursor])
		labels = []string{m.tr.LblStartTime, m.tr.LblSubject, m.tr.LblRoom, m.tr.LblWeekParity}
	case modeEditLesson:
		title = fmt.Sprintf(m.tr.ModalEditLesson, m.tr.Weekdays[m.dayCursor])
		labels = []string{m.tr.LblStartTime, m.tr.LblSubject, m.tr.LblRoom, m.tr.LblWeekParity}
	case modeEditSubjectNote:
		title = fmt.Sprintf(m.tr.ModalSubjectNote, m.noteSubject)
		labels = []string{m.tr.LblTeacher, m.tr.LblTargetGrade, m.tr.LblNotes}
	case modeRenameSubject:
		title = fmt.Sprintf(m.tr.ModalRenameSubj, m.renameSubject)
		labels = []string{m.tr.LblNewSubject}
	case modeLogStudy:
		title = m.tr.ModalLogStudy
		labels = []string{m.tr.LblSubject, m.tr.LblStudyMin, m.tr.LblComment}
	case modeEditSettings:
		title = m.tr.ModalSettings
		labels = []string{m.tr.LblOwner, m.tr.LblThresh3, m.tr.LblThresh4, m.tr.LblThresh5}
	case modeFilter:
		title = m.tr.ModalFilter
		labels = []string{m.tr.LblFilterQuery}
	case modeExport:
		title = m.tr.ModalExport
		labels = []string{m.tr.LblExportFile}
	case modeImport:
		title = m.tr.ModalImport
		labels = []string{m.tr.LblImportFile}
	}

	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(title))
	b.WriteString("\n\n")

	subjIdx := m.subjectFieldIndex()
	sugg := m.subjectSuggestion()

	for i, lbl := range labels {
		if m.isGradeModalFieldHidden(i) {
			continue
		}
		b.WriteString(m.theme.Muted.Render(lbl))
		b.WriteByte('\n')
		b.WriteString(m.inputs[i].View())
		if i == subjIdx && sugg != "" {
			b.WriteByte('\n')
			b.WriteString(m.theme.FilterBadge.Render(fmt.Sprintf("→ %s", sugg)))
		}
		b.WriteString("\n\n")
	}

	return m.theme.Modal.Width(m.boxWidth(74)).Render(strings.TrimRight(b.String(), "\n"))
}

func (m Model) renderBackups() string {
	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(m.tr.ModalBackups))
	b.WriteString("\n\n")

	if len(m.backups) == 0 {
		b.WriteString(m.theme.Muted.Render(m.tr.NoBackups))
		return m.theme.Modal.Width(m.boxWidth(78)).Render(b.String())
	}

	for i, bk := range m.backups {
		sel := i == m.backupCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		sizeKB := float64(bk.Size) / 1024.0
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(36, sel, nil).Render(truncate(bk.Name, 34)),
			m.theme.Cell(18, sel, nil).Render(bk.ModTime.Format("2006-01-02 15:04")),
			m.theme.Cell(12, sel, nil).Render(fmt.Sprintf("%.1f KB", sizeKB)),
		)
		b.WriteString(row)
		b.WriteByte('\n')
	}

	return m.theme.Modal.Width(m.boxWidth(78)).Render(strings.TrimRight(b.String(), "\n"))
}

func (m Model) renderHelp() string {
	var b strings.Builder
	b.WriteString(m.theme.SectionTitle.Render(fmt.Sprintf(m.tr.HelpTitleFmt, Version)))
	b.WriteString("\n\n")

	colKey := lipgloss.NewStyle().Width(32).Bold(true)
	for _, r := range m.tr.HelpRows {
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top,
			colKey.Render(r.Key),
			m.theme.RowNormal.Render(r.Desc),
		))
		b.WriteByte('\n')
	}

	return m.theme.Modal.Width(m.boxWidth(88)).Render(strings.TrimRight(b.String(), "\n"))
}
