package tui

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/quickcmd"
	"ediary/internal/storage"
)

func (m *Model) openHWForm(existing *domain.Homework) tea.Cmd {
	return m.openHWFormFor(existing, "", false)
}

func (m *Model) openHWFormFor(existing *domain.Homework, prefillSubj string, returnToCard bool) tea.Cmd {
	now := m.now()
	w, dark := m.inputWidth(), m.theme.IsDark

	subj := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	task := newTextInput(m.tr.Forms.PhTask, 120, w, dark)
	due := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	prio := newTextInput(m.tr.Forms.PhYesNo, 5, w, dark)
	rec := newTextInput(m.tr.Homework.PhRecurrence, 16, w, dark)
	est := newTextInput(m.tr.Homework.PhEstMin, 4, w, dark)
	tagsIn := newTextInput(m.tr.Homework.PhTags, 60, w, dark)
	linkIn := newTextInput(m.tr.Homework.PhLink, 240, w, dark)

	title := m.tr.Forms.ModalAddHW
	editID := 0
	startFocus := 0
	if existing != nil {
		title = m.tr.Forms.ModalEditHW
		editID = existing.ID
		subj.SetValue(existing.Subject)
		task.SetValue(existing.Task)
		due.SetValue(existing.DueDate)
		if existing.Priority {
			prio.SetValue(m.tr.Nav.YesWord)
		} else {
			prio.SetValue(m.tr.Nav.NoWord)
		}
		rec.SetValue(existing.Recurrence)
		if existing.EstMinutes > 0 {
			est.SetValue(strconv.Itoa(existing.EstMinutes))
		}
		if len(existing.Tags) > 0 {
			tagged := make([]string, len(existing.Tags))
			for i, tg := range existing.Tags {
				tagged[i] = "#" + tg
			}
			tagsIn.SetValue(strings.Join(tagged, " "))
		}
		linkIn.SetValue(existing.Link)
	} else {
		if strings.TrimSpace(prefillSubj) != "" {
			subj.SetValue(prefillSubj)
			startFocus = 1
		}
		due.SetValue(now.AddDate(0, 0, 1).Format("2006-01-02"))
		prio.SetValue(m.tr.Nav.NoWord)
	}

	form := &formOverlay{
		title: title,
		fields: []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "task", label: m.tr.Forms.LblTask, input: task},
			{id: "due", label: m.tr.Forms.LblDueDate, input: due},
			{id: "priority", label: m.tr.Forms.LblPriority, input: prio},
			{id: "recurrence", label: m.tr.Homework.LblRecurrence, input: rec},
			{id: "est", label: m.tr.Homework.LblEstMin, input: est},
			{id: "tags", label: m.tr.Homework.LblTags, input: tagsIn},
			{id: "link", label: m.tr.Homework.LblLink, input: linkIn},
		},
		onCancel: func(m *Model) {
			if returnToCard && prefillSubj != "" {
				m.openSubjectCardOverlay(prefillSubj)
			} else {
				m.closeOverlay()
			}
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			taskText := strings.TrimSpace(f.value("task"))
			dueStr := strings.TrimSpace(f.value("due"))
			rawRec := strings.TrimSpace(f.value("recurrence"))
			recVal := domain.NormalizeRecurrence(rawRec)

			if subject == "" {
				m.setStatus(m.tr.Errors.HWFields, true)
				return f.focusByID("subject")
			}
			if taskText == "" {
				m.setStatus(m.tr.Errors.HWFields, true)
				return f.focusByID("task")
			}
			if dueStr == "" {
				dueStr = now.AddDate(0, 0, 1).Format("2006-01-02")
			} else if _, err := time.Parse("2006-01-02", dueStr); err != nil {
				m.setStatus(m.tr.Errors.DateFormat, true)
				return f.focusByID("due")
			}
			if rawRec != "" && recVal == domain.RecurrenceNone &&
				!strings.EqualFold(rawRec, "none") && !strings.EqualFold(rawRec, "нет") {
				m.setStatus(m.tr.Homework.ErrRecurrence, true)
				return f.focusByID("recurrence")
			}
			estMin := 0
			if rawEst := strings.TrimSpace(f.value("est")); rawEst != "" {
				v, err := strconv.Atoi(rawEst)
				if err != nil || v < 0 || v > 1440 {
					m.setStatus(m.tr.Homework.ErrEstMin, true)
					return f.focusByID("est")
				}
				estMin = v
			}
			rawTags := strings.FieldsFunc(f.value("tags"), func(r rune) bool {
				return r == ' ' || r == ',' || r == ';' || r == '\t'
			})

			in := domain.HomeworkInput{
				Subject:    subject,
				Task:       taskText,
				DueDate:    dueStr,
				Priority:   parseYesNo(f.value("priority")),
				Recurrence: recVal,
				EstMinutes: estMin,
				Tags:       domain.NormalizeTags(rawTags),
				Link:       strings.TrimSpace(f.value("link")),
			}
			var targetID int
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					targetID = editID
					if !d.UpdateHomeworkByID(targetID, in, now) {
						return "", errRecordNotFound
					}
					return m.tr.Homework.StatusUpdated, nil
				}
				targetID = d.AddHomework(in, now)
				return fmt.Sprintf(m.tr.Homework.StatusAdded, subject), nil
			})
			if !ok {
				return nil
			}
			m.selectHWByID(targetID)
			if returnToCard {
				return m.openSubjectCardOverlay(subject)
			}
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(startFocus)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openExamForm(existing *domain.Exam) tea.Cmd {
	now := m.now()
	w, dark := m.inputWidth(), m.theme.IsDark

	subj := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	titleIn := newTextInput(m.tr.Forms.PhExamTitle, 80, w, dark)
	kind := newTextInput(m.tr.Forms.PhExamKind, 24, w, dark)
	dateIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	room := newTextInput(m.tr.Forms.PhRoom, 15, w, dark)
	notes := newTextInput(m.tr.Forms.PhExamNotes, 100, w, dark)

	title := m.tr.Forms.ModalAddExam
	editID := 0
	if existing != nil {
		title = m.tr.Forms.ModalEditExam
		editID = existing.ID
		subj.SetValue(existing.Subject)
		titleIn.SetValue(existing.Title)
		kind.SetValue(existing.Kind)
		dateIn.SetValue(existing.Date)
		room.SetValue(existing.Room)
		notes.SetValue(existing.Notes)
	} else {
		kind.SetValue(m.tr.Nav.DefaultKind)
		dateIn.SetValue(now.AddDate(0, 0, 7).Format("2006-01-02"))
	}

	form := &formOverlay{
		title: title,
		fields: []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "title", label: m.tr.Forms.LblExamTitle, input: titleIn},
			{id: "kind", label: m.tr.Forms.LblExamKind, input: kind},
			{id: "date", label: m.tr.Forms.LblDate, input: dateIn},
			{id: "room", label: m.tr.Forms.LblRoom, input: room},
			{id: "notes", label: m.tr.Forms.LblExamNotes, input: notes},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			exTitle := strings.TrimSpace(f.value("title"))
			dateStr := strings.TrimSpace(f.value("date"))

			if subject == "" {
				m.setStatus(m.tr.Errors.ExamFields, true)
				return f.focusByID("subject")
			}
			if exTitle == "" {
				m.setStatus(m.tr.Errors.ExamFields, true)
				return f.focusByID("title")
			}
			if _, err := time.Parse("2006-01-02", dateStr); err != nil {
				m.setStatus(m.tr.Errors.DateFormat, true)
				return f.focusByID("date")
			}

			in := domain.ExamInput{
				Subject: subject,
				Title:   exTitle,
				Kind:    strings.TrimSpace(f.value("kind")),
				Date:    dateStr,
				Room:    strings.TrimSpace(f.value("room")),
				Notes:   strings.TrimSpace(f.value("notes")),
			}
			var targetID int
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					targetID = editID
					if !d.UpdateExamByID(targetID, in, now) {
						return "", errRecordNotFound
					}
					return m.tr.Status.ExamUpdated, nil
				}
				targetID = d.AddExam(in, now)
				return fmt.Sprintf(m.tr.Status.ExamAdded, exTitle, dateStr), nil
			})
			if !ok {
				return nil
			}
			m.selectExamByID(targetID)
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openLessonForm(existing *domain.Lesson) tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark

	start := newTextInput(m.tr.Forms.PhStartTime, 5, w, dark)
	subj := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	room := newTextInput(m.tr.Forms.PhRoom, 15, w, dark)
	parity := newTextInput(m.tr.Schedule.PhWeekParity, 16, w, dark)

	title := fmt.Sprintf(m.tr.Forms.ModalAddLesson, m.tr.Nav.Weekdays[m.dayCursor])
	editID := 0
	day := m.dayCursor
	if existing != nil {
		dIdx := existing.Day
		if dIdx < 0 || dIdx >= len(m.tr.Nav.Weekdays) {
			dIdx = m.dayCursor
		}
		title = fmt.Sprintf(m.tr.Forms.ModalEditLesson, m.tr.Nav.Weekdays[dIdx])
		editID = existing.ID
		day = existing.Day
		start.SetValue(existing.StartTime)
		subj.SetValue(existing.Subject)
		room.SetValue(existing.Room)
		parity.SetValue(strconv.Itoa(existing.WeekParity))
	} else {
		start.SetValue("08:30")
		parity.SetValue(strconv.Itoa(m.scheduleWeek))
	}

	form := &formOverlay{
		title: title,
		fields: []formField{
			{id: "start", label: m.tr.Forms.LblStartTime, input: start},
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "room", label: m.tr.Forms.LblRoom, input: room},
			{id: "parity", label: m.tr.Schedule.LblWeekParity, input: parity},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			startStr := strings.TrimSpace(f.value("start"))
			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			parityVal, okParity := quickcmd.ParseWeekParity(f.value("parity"))

			if _, err := time.Parse("15:04", startStr); err != nil {
				m.setStatus(m.tr.Errors.TimeFormat, true)
				return f.focusByID("start")
			}
			if subject == "" {
				m.setStatus(m.tr.Errors.SubjectEmpty, true)
				return f.focusByID("subject")
			}
			if !okParity {
				m.setStatus(m.tr.Schedule.ErrWeekParity, true)
				return f.focusByID("parity")
			}

			in := domain.LessonInput{
				Day:        day,
				StartTime:  startStr,
				Subject:    subject,
				Room:       strings.TrimSpace(f.value("room")),
				WeekParity: parityVal,
			}
			var targetID int
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					targetID = editID
					if !d.UpdateLessonByID(targetID, in, now) {
						return "", errRecordNotFound
					}
					return m.tr.Schedule.StatusUpdated, nil
				}
				targetID = d.AddLesson(in, now)
				return fmt.Sprintf(m.tr.Schedule.StatusAdded, subject, m.tr.Nav.Weekdays[day]), nil
			})
			if !ok {
				return nil
			}
			m.selectLessonByID(targetID)
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openScheduleOverrideForm(selected *domain.Lesson) tea.Cmd {
	return m.openScheduleOverrideFormEx(selected, false)
}

func (m *Model) openScheduleOverrideFormEx(selected *domain.Lesson, returnToOverrides bool) tea.Cmd {
	now := m.now()
	w, dark := m.inputWidth(), m.theme.IsDark

	dateIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	dateIn.SetValue(now.Format("2006-01-02"))
	cancIn := newTextInput(m.tr.Forms.PhYesNo, 5, w, dark)
	cancIn.SetValue(m.tr.Nav.NoWord)
	startIn := newTextInput(m.tr.Forms.PhStartTime, 5, w, dark)
	subjIn := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	roomIn := newTextInput(m.tr.Forms.PhRoom, 15, w, dark)
	notesIn := newTextInput(m.tr.Schedule.PhOvNotes, 80, w, dark)

	lessonID := 0
	if selected != nil {
		lessonID = selected.ID
		startIn.SetValue(selected.StartTime)
		subjIn.SetValue(selected.Subject)
		roomIn.SetValue(selected.Room)
	} else {
		startIn.SetValue("08:30")
	}

	form := &formOverlay{
		title: m.tr.Schedule.ModalOverride,
		fields: []formField{
			{id: "date", label: m.tr.Schedule.LblOvDate, input: dateIn},
			{id: "canceled", label: m.tr.Schedule.LblOvCanceled, input: cancIn},
			{id: "start", label: m.tr.Forms.LblStartTime, input: startIn},
			{id: "subject", label: m.tr.Forms.LblSubject, input: subjIn, isSubject: true},
			{id: "room", label: m.tr.Forms.LblRoom, input: roomIn},
			{id: "notes", label: m.tr.Schedule.LblOvNotes, input: notesIn},
		},
		onCancel: func(m *Model) {
			if returnToOverrides {
				m.openOverridesOverlay()
			} else {
				m.closeOverlay()
			}
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			dateStr := strings.TrimSpace(f.value("date"))
			if _, err := time.Parse("2006-01-02", dateStr); err != nil {
				m.setStatus(m.tr.Errors.DateFormat, true)
				return f.focusByID("date")
			}
			canceled := parseYesNo(f.value("canceled"))
			startStr := strings.TrimSpace(f.value("start"))
			if !canceled && startStr != "" {
				if _, err := time.Parse("15:04", startStr); err != nil {
					m.setStatus(m.tr.Errors.TimeFormat, true)
					return f.focusByID("start")
				}
			}
			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			if lessonID == 0 {
				if canceled {
					msg := "A new extra lesson cannot be marked canceled"
					if m.diary.Settings.Language == i18n.LangRU {
						msg = "Новый дополнительный урок нельзя пометить отменённым"
					}
					m.setStatus(msg, true)
					return f.focusByID("canceled")
				}
				if startStr == "" {
					m.setStatus(m.tr.Errors.TimeFormat, true)
					return f.focusByID("start")
				}
				if subject == "" {
					m.setStatus(m.tr.Errors.SubjectEmpty, true)
					return f.focusByID("subject")
				}
			}
			if !m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				id := d.AddScheduleOverride(domain.ScheduleOverrideInput{
					Date:      dateStr,
					LessonID:  lessonID,
					Canceled:  canceled,
					StartTime: startStr,
					Subject:   subject,
					Room:      strings.TrimSpace(f.value("room")),
					Notes:     strings.TrimSpace(f.value("notes")),
				}, m.now())
				if id == 0 {
					return "", errNoOpMutation
				}
				return fmt.Sprintf(m.tr.Schedule.StatusOvSaved, dateStr), nil
			}) {
				return nil
			}
			if returnToOverrides {
				return m.openOverridesOverlay()
			}
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openCopyDayForm(fromDay int) tea.Cmd {
	targetIn := newTextInput(m.tr.Schedule.PhTargetDay, 20, m.inputWidth(), m.theme.IsDark)
	nextDay := (fromDay + 1) % domain.WeekdayCount
	targetIn.SetValue(strconv.Itoa(nextDay + 1))

	form := &formOverlay{
		title: fmt.Sprintf(m.tr.Schedule.ModalCopyDay, m.tr.Nav.Weekdays[fromDay]),
		fields: []formField{
			{id: "day", label: m.tr.Schedule.LblTargetDay, input: targetIn},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			toDay, ok := quickcmd.ParseWeekday(f.value("day"))
			if !ok || toDay == fromDay {
				m.setStatus(m.tr.Schedule.ErrTargetDay, true)
				return f.focusByID("day")
			}
			now := m.now()
			var noOp bool
			updated := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				added := d.CopyDaySchedule(fromDay, toDay, now)
				if added == 0 {
					noOp = true
					return "", errNoOpMutation
				}
				return fmt.Sprintf(m.tr.Schedule.StatusDayCopied, added, m.tr.Nav.Weekdays[fromDay], m.tr.Nav.Weekdays[toDay]), nil
			})
			if !updated {
				if noOp {
					m.setStatus(fmt.Sprintf(m.tr.Schedule.StatusDayCopyNone, m.tr.Nav.Weekdays[toDay]), false)
					m.closeOverlay()
				}
				return nil
			}
			m.dayCursor = toDay
			m.lessonCursor = 0
			m.clampCursors()
			m.closeOverlay()
			return nil
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openLogStudyForm() tea.Cmd {
	return m.openStudyForm(nil)
}

func (m *Model) openEditStudyForm(existing *domain.StudySession) tea.Cmd {
	return m.openStudyForm(existing)
}

func (m *Model) openStudyForm(existing *domain.StudySession) tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark

	subj := newTextInput(m.tr.Focus.GeneralSubj, 40, w, dark)
	mins := newTextInput(m.tr.Forms.PhStudyMin, 3, w, dark)
	notes := newTextInput(m.tr.Forms.PhComment, 80, w, dark)

	title := m.tr.Forms.ModalLogStudy
	editID := 0
	if existing != nil {
		title = m.tr.Forms.ModalEditStudy
		editID = existing.ID
		subj.SetValue(existing.Subject)
		mins.SetValue(strconv.Itoa(existing.Minutes))
		notes.SetValue(existing.Notes)
	} else {
		subj.SetValue(m.focus.subject)
		mins.SetValue(strconv.Itoa(m.focus.currentPreset().Work))
	}

	form := &formOverlay{
		title: title,
		fields: []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "minutes", label: m.tr.Forms.LblStudyMin, input: mins},
			{id: "notes", label: m.tr.Forms.LblComment, input: notes},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			if strings.EqualFold(subject, m.tr.Focus.GeneralSubj) ||
				strings.EqualFold(subject, "General Study") ||
				strings.EqualFold(subject, "Общая учеба") {
				subject = ""
			}
			minsVal, errM := strconv.Atoi(strings.TrimSpace(f.value("minutes")))
			if errM != nil || minsVal < 1 || minsVal > 600 {
				m.setStatus(m.tr.Errors.MinutesRange, true)
				return f.focusByID("minutes")
			}
			notesVal := strings.TrimSpace(f.value("notes"))
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					if !d.UpdateStudySessionByID(editID, domain.StudySessionInput{
						Subject: subject,
						Minutes: minsVal,
						Notes:   notesVal,
					}, now) {
						return "", errRecordNotFound
					}
					return m.tr.Focus.StatusUpdated, nil
				}
				d.AddStudySession(domain.StudySessionInput{
					Subject:     subject,
					Minutes:     minsVal,
					Notes:       notesVal,
					CompletedAt: now,
				}, now)
				return fmt.Sprintf(m.tr.Focus.StatusLogged, minsVal, m.tr.FormatStudySubject(subject)), nil
			})
			if !ok {
				return nil
			}
			if editID > 0 {
				m.selectSessionByID(editID)
			} else {
				m.focus.sessionCursor = 0
			}
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openSettingsForm() tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	yc := m.diary.ActiveYearConfig()
	spec := yc.ScaleSpec()

	owner := newTextInput(m.tr.Forms.PhOwner, 40, w, dark)
	owner.SetValue(m.diary.Owner)
	t1 := newTextInput(fmt.Sprintf("%.2f", spec.DefaultThresholds[0]), 6, w, dark)
	t1.SetValue(fmt.Sprintf("%.2f", yc.Thresholds[0]))
	t2 := newTextInput(fmt.Sprintf("%.2f", spec.DefaultThresholds[1]), 6, w, dark)
	t2.SetValue(fmt.Sprintf("%.2f", yc.Thresholds[1]))
	t3 := newTextInput(fmt.Sprintf("%.2f", spec.DefaultThresholds[2]), 6, w, dark)
	t3.SetValue(fmt.Sprintf("%.2f", yc.Thresholds[2]))
	pw := newTextInput(m.tr.Forms.PhPeriodWeights, 32, w, dark)
	pw.SetValue(formatPeriodWeights(yc))
	dur := newTextInput(m.tr.Forms.PhLessonDur, 3, w, dark)
	dur.SetValue(strconv.Itoa(m.diary.Settings.LessonDurationMin))
	dailyGoal := newTextInput(m.tr.Forms.PhFocusDailyGoal, 4, w, dark)
	dailyGoal.SetValue(strconv.Itoa(m.diary.Settings.FocusDailyGoalMin))
	weeklyGoal := newTextInput(m.tr.Forms.PhFocusWeeklyGoal, 5, w, dark)
	weeklyGoal.SetValue(strconv.Itoa(m.diary.Settings.FocusWeeklyGoalMin))

	form := &formOverlay{
		title: m.tr.Forms.ModalSettings,
		fields: []formField{
			{id: "owner", label: m.tr.Forms.LblOwner, input: owner},
			{id: "t1", label: fmt.Sprintf(m.tr.Forms.LblThreshFmt, domain.FormatGradeValue(spec.TargetMarks100[0], yc.GradingScale)), input: t1},
			{id: "t2", label: fmt.Sprintf(m.tr.Forms.LblThreshFmt, domain.FormatGradeValue(spec.TargetMarks100[1], yc.GradingScale)), input: t2},
			{id: "t3", label: fmt.Sprintf(m.tr.Forms.LblThreshFmt, domain.FormatGradeValue(spec.TargetMarks100[2], yc.GradingScale)), input: t3},
			{id: "period_weights", label: m.tr.Forms.LblPeriodWeights, input: pw},
			{id: "dur", label: m.tr.Forms.LblLessonDur, input: dur},
			{id: "focus_daily", label: m.tr.Forms.LblFocusDailyGoal, input: dailyGoal},
			{id: "focus_weekly", label: m.tr.Forms.LblFocusWeeklyGoal, input: weeklyGoal},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			ownerVal := strings.TrimSpace(f.value("owner"))
			if ownerVal == "" {
				m.setStatus(m.tr.Errors.OwnerEmpty, true)
				return f.focusByID("owner")
			}
			v1, err1 := parseDecimal(f.value("t1"))
			if err1 != nil {
				m.setStatus(m.tr.Errors.ThreshOrder, true)
				return f.focusByID("t1")
			}
			v2, err2 := parseDecimal(f.value("t2"))
			if err2 != nil {
				m.setStatus(m.tr.Errors.ThreshOrder, true)
				return f.focusByID("t2")
			}
			v3, err3 := parseDecimal(f.value("t3"))
			v1 = math.Round(v1*100) / 100
			v2 = math.Round(v2*100) / 100
			v3 = math.Round(v3*100) / 100
			probe := m.diary.ActiveYearConfig()
			probe.Thresholds = [3]float64{v1, v2, v3}
			if err3 != nil || !probe.ValidThresholds() {
				m.setStatus(m.tr.Errors.ThreshOrder, true)
				return f.focusByID("t3")
			}
			pCount := probe.PeriodCount()
			pWeights, okPW := parsePeriodWeights(f.value("period_weights"), pCount)
			if !okPW {
				m.setStatus(fmt.Sprintf(m.tr.Errors.PeriodWeights, pCount), true)
				return f.focusByID("period_weights")
			}
			durVal, errD := strconv.Atoi(strings.TrimSpace(f.value("dur")))
			if errD != nil || durVal < 15 || durVal > 180 {
				m.setStatus(m.tr.Errors.LessonDur, true)
				return f.focusByID("dur")
			}
			dailyVal, errDaily := strconv.Atoi(strings.TrimSpace(f.value("focus_daily")))
			if errDaily != nil || dailyVal < 0 || dailyVal > 1440 {
				m.setStatus(m.tr.Errors.FocusGoalRange, true)
				return f.focusByID("focus_daily")
			}
			weeklyVal, errWeekly := strconv.Atoi(strings.TrimSpace(f.value("focus_weekly")))
			if errWeekly != nil || weeklyVal < 0 || weeklyVal > 10080 {
				m.setStatus(m.tr.Errors.FocusGoalRange, true)
				return f.focusByID("focus_weekly")
			}

			if !m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				d.Owner = ownerVal
				d.Settings.LessonDurationMin = durVal
				d.Settings.FocusDailyGoalMin = dailyVal
				d.Settings.FocusWeeklyGoalMin = weeklyVal
				d.UpdateActiveYearConfig(func(yc *domain.YearConfig) {
					yc.Thresholds = [3]float64{v1, v2, v3}
					yc.PeriodWeights = pWeights
				}, now)
				return m.tr.Settings.StatusSaved, nil
			}) {
				return nil
			}
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openFilterForm() tea.Cmd {
	q := newTextInput(m.tr.Forms.PhFilter, 50, m.inputWidth(), m.theme.IsDark)
	q.SetValue(m.filters.searchQuery)

	form := &formOverlay{
		title: m.tr.Forms.ModalFilter,
		fields: []formField{
			{id: "query", label: m.tr.Forms.LblFilterQuery, input: q},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			m.filters.searchQuery = strings.TrimSpace(f.value("query"))
			m.clearSelections()
			m.clampCursors()
			if m.filters.searchQuery == "" {
				m.setStatus(m.tr.Status.FilterCleared, false)
			} else {
				m.setStatus(fmt.Sprintf(m.tr.Status.FilterSet, m.filters.searchQuery), false)
			}
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openExportForm() tea.Cmd {
	now := m.now()
	fIn := newTextInput(m.tr.Forms.PhExport, 1024, m.inputWidth(), m.theme.IsDark)
	if m.tab == tabSchedule || m.tab == tabExams {
		fIn.SetValue(fmt.Sprintf("ediary_calendar_%s.ics", now.Format("2006-01-02")))
	} else {
		fIn.SetValue(fmt.Sprintf("diary_export_%s.json", now.Format("2006-01-02_15-04-05")))
	}

	form := &formOverlay{
		title: m.tr.Forms.ModalExport,
		fields: []formField{
			{id: "path", label: m.tr.Forms.LblExportFile, input: fIn, isPath: true},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			outFile, err := storage.Export(m.diary, storage.ExportOptions{
				Period:                  m.periodFilter,
				Filename:                f.value("path"),
				IncludeDrafts:           m.includeDrafts,
				AttendanceWarnThreshold: m.attendanceWarnThreshold(),
				Now:                     m.now(),
			}, m.tr)
			if err != nil {
				m.setStatus(fmt.Sprintf(m.tr.Status.ExportErr, err), true)
				return f.focusByID("path")
			}
			m.closeOverlay()
			m.setStatus(fmt.Sprintf(m.tr.Status.Exported, outFile), false)
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openImportForm() tea.Cmd {
	fIn := newTextInput(m.tr.Forms.PhImport, 1024, m.inputWidth(), m.theme.IsDark)

	form := &formOverlay{
		title: m.tr.Forms.ModalImport,
		fields: []formField{
			{id: "path", label: m.tr.Forms.LblImportFile, input: fIn, isPath: true},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			path := strings.TrimSpace(f.value("path"))
			preview, err := storage.PreviewImport(m.diary, path, m.periodFilter, m.defaultWeightForCategory, m.now())
			if err != nil {
				if errors.Is(err, storage.ErrCSVNeedsMapping) {
					return m.openCSVMapperOverlay(path)
				}
				m.setStatus(fmt.Sprintf(m.tr.Status.ImportErr, err), true)
				return f.focusByID("path")
			}
			m.openImportPreviewOverlay(preview)
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}
