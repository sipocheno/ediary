package tui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"ediary/internal/domain"
	"ediary/internal/quickcmd"
	"ediary/internal/service"
)

func (m *Model) openGradeForm(existing *domain.Grade) tea.Cmd {
	return m.openGradeFormFor(existing, "", false)
}

func (m *Model) openGradeFormFor(existing *domain.Grade, prefillSubj string, returnToCard bool) tea.Cmd {
	now := m.now()
	w, dark := m.inputWidth(), m.theme.IsDark
	yc := m.diary.ActiveYearConfig()
	scale := yc.GradingScale
	maxP := yc.PeriodCount()

	subj := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	val := newTextInput(fmt.Sprintf(m.tr.Forms.PhGradeFmt, domain.FormatScaleRange(scale)), 12, w, dark)
	cat := newTextInput(m.tr.Grades.PhCategory, 20, w, dark)
	weight := newTextInput(m.tr.Forms.PhWeight, 5, w, dark)
	period := newTextInput(fmt.Sprintf(m.tr.Forms.PhPeriodFmt, maxP), 1, w, dark)
	dateIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	comm := newTextInput(m.tr.Forms.PhComment, 140, w, dark)
	draft := newTextInput(m.tr.Forms.PhDraft, 5, w, dark)

	title := m.tr.Forms.ModalAddGrade
	editID := 0
	startFocus := 0
	weightAutoFilled := existing == nil
	if existing != nil {
		title = m.tr.Forms.ModalEditGrade
		editID = existing.ID
		subj.SetValue(existing.Subject)
		val.SetValue(domain.FormatGradeValue(existing.Value100, scale))
		cat.SetValue(existing.Category)
		weight.SetValue(domain.FormatWeight(existing.Weight))
		period.SetValue(strconv.Itoa(existing.Period))
		dateIn.SetValue(existing.Date.Format("2006-01-02"))
		comm.SetValue(existing.Comment)
		if existing.Draft {
			draft.SetValue(m.tr.Nav.YesWord)
		} else {
			draft.SetValue(m.tr.Nav.NoWord)
		}
	} else {
		if strings.TrimSpace(prefillSubj) != "" {
			subj.SetValue(prefillSubj)
			startFocus = 1
		}
		defaultP := m.periodFilter
		if defaultP < 1 || defaultP > maxP {
			defaultP = m.diary.PeriodForDate(m.diary.ActiveYear(), now)
		}
		period.SetValue(strconv.Itoa(defaultP))
		dateIn.SetValue(now.Format("2006-01-02"))
		draft.SetValue(m.tr.Nav.NoWord)
	}

	form := &formOverlay{
		title: title,
		fields: []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "value", label: fmt.Sprintf(m.tr.Forms.LblGradeValFmt, domain.FormatScaleRange(scale)), input: val},
			{id: "category", label: m.tr.Grades.LblCategory, input: cat},
			{id: "weight", label: m.tr.Forms.LblWeight, input: weight},
			{id: "period", label: fmt.Sprintf(m.tr.Forms.LblPeriodFmt, maxP), input: period},
			{id: "date", label: m.tr.Forms.LblDate, input: dateIn},
			{id: "comment", label: m.tr.Forms.LblComment, input: comm},
			{id: "draft", label: m.tr.Forms.LblDraft, input: draft},
		},
		onCancel: func(m *Model) {
			if returnToCard && prefillSubj != "" {
				m.openSubjectCardOverlay(prefillSubj)
			} else {
				m.closeOverlay()
			}
		},
		onFieldEdit: func(f *formOverlay, fieldID string) {
			switch fieldID {
			case "weight":
				weightAutoFilled = strings.TrimSpace(f.value("weight")) == ""
			case "category":
				if weightAutoFilled || strings.TrimSpace(f.value("weight")) == "" {
					if defW := m.defaultWeightForCategory(f.value("category")); defW > 0 {
						f.setValue("weight", domain.FormatWeight(defW))
						weightAutoFilled = true
					} else if weightAutoFilled {
						f.setValue("weight", "")
					}
				}
			}
		},
		onStep: func(f *formOverlay, prevID, nextID string) {
			if prevID == "category" && nextID == "weight" && (weightAutoFilled || strings.TrimSpace(f.value("weight")) == "") {
				if defW := m.defaultWeightForCategory(f.value("category")); defW > 0 {
					f.setValue("weight", domain.FormatWeight(defW))
					weightAutoFilled = true
				}
			}
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			yc := m.diary.ActiveYearConfig()
			scale := yc.GradingScale
			maxP := yc.PeriodCount()

			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			if subject == "" {
				m.setStatus(m.tr.Errors.SubjectEmpty, true)
				return f.focusByID("subject")
			}
			parsedVal100, okVal := domain.ParseGradeValue(f.value("value"), scale)
			if !okVal {
				m.setStatus(fmt.Sprintf(m.tr.Errors.GradeRangeFmt, domain.FormatScaleRange(scale)), true)
				return f.focusByID("value")
			}
			rawCat := strings.TrimSpace(f.value("category"))
			category := domain.NormalizeGradeCategory(rawCat)
			if rawCat != "" && category == domain.GradeCatNone &&
				!strings.EqualFold(rawCat, "none") && !strings.EqualFold(rawCat, "нет") &&
				rawCat != "-" && rawCat != "—" {
				m.setStatus(m.tr.Errors.CategoryInvalid, true)
				return f.focusByID("category")
			}
			wVal := 1.0
			if rawW := strings.TrimSpace(f.value("weight")); rawW == "" {
				if defW := m.defaultWeightForCategory(category); defW > 0 {
					wVal = defW
				}
			} else {
				var errW error
				wVal, errW = parseDecimal(rawW)
				if errW != nil || wVal < domain.MinWeight || wVal > domain.MaxWeight {
					m.setStatus(m.tr.Errors.WeightRange, true)
					return f.focusByID("weight")
				}
			}
			pVal, errP := strconv.Atoi(strings.TrimSpace(f.value("period")))
			if errP != nil || pVal < 1 || pVal > maxP {
				m.setStatus(fmt.Sprintf(m.tr.Errors.PeriodRange, maxP), true)
				return f.focusByID("period")
			}
			gradeDate := now
			if ds := strings.TrimSpace(f.value("date")); ds != "" {
				parsed, err := time.ParseInLocation("2006-01-02", ds, now.Location())
				if err != nil {
					m.setStatus(m.tr.Errors.DateFormat, true)
					return f.focusByID("date")
				}
				gradeDate = parsed
			}

			in := domain.GradeInput{
				Subject:  subject,
				Value100: parsedVal100,
				Weight:   wVal,
				Period:   pVal,
				Category: category,
				Comment:  strings.TrimSpace(f.value("comment")),
				Draft:    parseYesNo(f.value("draft")),
				Date:     gradeDate,
			}

			var targetID int
			var frozenLbl string
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					targetID = editID
					if err := service.UpdateGrade(d, targetID, in, now); err != nil {
						if errors.Is(err, service.ErrFrozenPeriod) {
							frozenLbl = m.tr.PeriodLabel(pVal, d.ActiveYearConfig().PeriodMode)
							if orig, found := d.GetGradeByID(targetID); found && d.IsPeriodFrozenForYear(orig.AcademicYear, orig.Period) {
								frozenLbl = m.tr.PeriodLabel(orig.Period, d.YearConfigFor(orig.AcademicYear).PeriodMode)
							}
							return "", errNoOpMutation
						}
						if errors.Is(err, service.ErrNotFound) {
							return "", errRecordNotFound
						}
						return "", err
					}
					return m.tr.Grades.StatusUpdated, nil
				}
				id, err := service.AddGrade(d, in, now)
				if err != nil {
					if errors.Is(err, service.ErrFrozenPeriod) {
						frozenLbl = m.tr.PeriodLabel(pVal, d.ActiveYearConfig().PeriodMode)
						return "", errNoOpMutation
					}
					return "", err
				}
				targetID = id
				return fmt.Sprintf(m.tr.Grades.StatusAdded, domain.FormatGradeValue(parsedVal100, scale), domain.FormatWeight(wVal), subject), nil
			})
			if !ok && frozenLbl != "" {
				m.setStatus(fmt.Sprintf(m.tr.Grades.ErrFrozenPeriod, frozenLbl), true)
				return f.focusByID("period")
			}

			var hookCmd tea.Cmd
			if ok {
				m.selectEntryByID(false, targetID)
				if editID == 0 {
					hookCmd = m.fireEventHook("grade_added", subject, domain.FormatGradeValue(parsedVal100, scale))
				}
				if returnToCard {
					return tea.Batch(hookCmd, m.openSubjectCardOverlay(subject))
				}
				m.closeOverlay()
				return hookCmd
			}
			if frozenLbl != "" {
				return nil
			}
			return nil
		},
	}

	cmd := form.focusIndex(startFocus)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openRemarkForm(existing *domain.Remark, returnToRemarks bool) tea.Cmd {
	return m.openRemarkFormFor(existing, "", returnToRemarks, false)
}

func (m *Model) openRemarkFormFor(existing *domain.Remark, prefillSubj string, returnToRemarks, returnToCard bool) tea.Cmd {
	now := m.now()
	w, dark := m.inputWidth(), m.theme.IsDark
	yc := m.diary.ActiveYearConfig()
	maxP := yc.PeriodCount()

	subj := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	period := newTextInput(fmt.Sprintf(m.tr.Forms.PhPeriodFmt, maxP), 1, w, dark)
	dateIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	textIn := newTextInput(m.tr.Forms.PhRemarkText, 140, w, dark)
	resIn := newTextInput(m.tr.Forms.PhRemarkResolved, 5, w, dark)

	title := m.tr.Grades.ModalAddRemark
	editID := 0
	startFocus := 0
	var fields []formField
	if existing != nil {
		title = m.tr.Grades.ModalEditRemark
		editID = existing.ID
		subj.SetValue(existing.Subject)
		period.SetValue(strconv.Itoa(existing.Period))
		dateIn.SetValue(existing.Date.Format("2006-01-02"))
		textIn.SetValue(existing.Text)
		if existing.Resolved {
			resIn.SetValue(m.tr.Nav.YesWord)
		} else {
			resIn.SetValue(m.tr.Nav.NoWord)
		}
		fields = []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "period", label: fmt.Sprintf(m.tr.Forms.LblPeriodFmt, maxP), input: period},
			{id: "date", label: m.tr.Forms.LblDate, input: dateIn},
			{id: "text", label: m.tr.Forms.LblRemarkText, input: textIn},
			{id: "resolved", label: m.tr.Forms.LblRemarkResolved, input: resIn},
		}
	} else {
		if strings.TrimSpace(prefillSubj) != "" {
			subj.SetValue(prefillSubj)
			startFocus = 3
		} else if curSubj := m.currentSelectedSubject(); curSubj != "" {
			subj.SetValue(curSubj)
		}
		defaultP := m.periodFilter
		if defaultP < 1 || defaultP > maxP {
			defaultP = m.diary.PeriodForDate(m.diary.ActiveYear(), now)
		}
		period.SetValue(strconv.Itoa(defaultP))
		dateIn.SetValue(now.Format("2006-01-02"))
		fields = []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "period", label: fmt.Sprintf(m.tr.Forms.LblPeriodFmt, maxP), input: period},
			{id: "date", label: m.tr.Forms.LblDate, input: dateIn},
			{id: "text", label: m.tr.Forms.LblRemarkText, input: textIn},
		}
	}

	form := &formOverlay{
		title:  title,
		fields: fields,
		onCancel: func(m *Model) {
			switch {
			case returnToCard && prefillSubj != "":
				m.openSubjectCardOverlay(prefillSubj)
			case returnToRemarks:
				m.openRemarksOverlay(editID)
			default:
				m.closeOverlay()
			}
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			maxP := m.diary.ActiveYearConfig().PeriodCount()

			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			if subject == "" {
				m.setStatus(m.tr.Errors.SubjectEmpty, true)
				return f.focusByID("subject")
			}
			pVal, errP := strconv.Atoi(strings.TrimSpace(f.value("period")))
			if errP != nil || pVal < 1 || pVal > maxP {
				m.setStatus(fmt.Sprintf(m.tr.Errors.PeriodRange, maxP), true)
				return f.focusByID("period")
			}
			remDate := now
			if ds := strings.TrimSpace(f.value("date")); ds != "" {
				parsed, err := time.ParseInLocation("2006-01-02", ds, now.Location())
				if err != nil {
					m.setStatus(m.tr.Errors.DateFormat, true)
					return f.focusByID("date")
				}
				remDate = parsed
			}
			text := strings.TrimSpace(f.value("text"))
			if text == "" {
				m.setStatus(m.tr.Errors.RemarkText, true)
				return f.focusByID("text")
			}

			in := domain.RemarkInput{
				Subject:  subject,
				Period:   pVal,
				Text:     text,
				Resolved: editID > 0 && parseYesNo(f.value("resolved")),
				Date:     remDate,
			}
			var targetID int
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					targetID = editID
					if !d.UpdateRemarkByID(targetID, in, now) {
						return "", errRecordNotFound
					}
					return m.tr.Grades.StatusRemarkUpdated, nil
				}
				targetID = d.AddRemark(in, now)
				return fmt.Sprintf(m.tr.Grades.StatusRemarkAdded, subject), nil
			})

			switch {
			case !ok:
				return nil
			case returnToCard:
				return m.openSubjectCardOverlay(subject)
			case returnToRemarks:
				m.openRemarksOverlay(targetID)
			default:
				m.selectEntryByID(true, targetID)
				m.closeOverlay()
			}
			return nil
		},
	}

	cmd := form.focusIndex(startFocus)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openBulkMovePeriodForm(gradeIDs, remarkIDs []int) tea.Cmd {
	maxP := m.diary.ActiveYearConfig().PeriodCount()
	pIn := newTextInput(fmt.Sprintf(m.tr.Forms.PhPeriodFmt, maxP), 1, m.inputWidth(), m.theme.IsDark)
	total := len(gradeIDs) + len(remarkIDs)

	form := &formOverlay{
		title: fmt.Sprintf(m.tr.Bulk.ModalMovePeriod, total),
		fields: []formField{
			{id: "period", label: fmt.Sprintf(m.tr.Forms.LblPeriodFmt, maxP), input: pIn},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			yc := m.diary.ActiveYearConfig()
			pVal, err := strconv.Atoi(strings.TrimSpace(f.value("period")))
			if err != nil || pVal < 1 || pVal > yc.PeriodCount() {
				m.setStatus(fmt.Sprintf(m.tr.Errors.PeriodRange, yc.PeriodCount()), true)
				return f.focusByID("period")
			}
			now := m.now()
			var noOp bool
			var frozenLbl string
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				moved, mErr := service.MoveGradesToPeriod(d, gradeIDs, remarkIDs, pVal, now)
				if errors.Is(mErr, service.ErrFrozenPeriod) {
					if d.IsPeriodFrozen(pVal) {
						frozenLbl = m.tr.PeriodLabel(pVal, d.ActiveYearConfig().PeriodMode)
					} else {
						frozenLbl = m.frozenPeriodLabelForGrades(d, gradeIDs)
					}
					return "", errNoOpMutation
				}
				if mErr != nil {
					return "", mErr
				}
				if moved == 0 {
					noOp = true
					return "", errNoOpMutation
				}
				return fmt.Sprintf(m.tr.Bulk.StatusMovedPeriod, moved, m.tr.PeriodLabel(pVal, d.ActiveYearConfig().PeriodMode)), nil
			})
			if !ok {
				if frozenLbl != "" {
					m.setStatus(fmt.Sprintf(m.tr.Grades.ErrFrozenPeriod, frozenLbl), true)
					return f.focusByID("period")
				}
				if noOp {
					m.setStatus(m.tr.Bulk.StatusNoChange, false)
					m.clearSelections()
					m.closeOverlay()
				}
				return nil
			}
			m.clearSelections()
			m.closeOverlay()
			return nil
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openSubjectNoteForm(subject string) tea.Cmd {
	return m.openSubjectNoteFormFor(subject, false)
}

func (m *Model) openSubjectNoteFormFor(subject string, returnToCard bool) tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	yc := m.diary.ActiveYearConfig()
	scale := yc.GradingScale
	spec := yc.ScaleSpec()

	teacher := newTextInput(m.tr.Forms.PhTeacher, 60, w, dark)
	goal := newTextInput(fmt.Sprintf(m.tr.Forms.PhTargetGradeFmt, domain.FormatGoalRange(scale)), 8, w, dark)
	credits := newTextInput(m.tr.Forms.PhCredits, 6, w, dark)
	sylMode := newTextInput(m.tr.Grades.PhSyllabusMode, 16, w, dark)
	catW := newTextInput(m.tr.Grades.PhCategoryWeights, 80, w, dark)
	dropIn := newTextInput(m.tr.Grades.PhDropLowest, 2, w, dark)
	notes := newTextInput(m.tr.Forms.PhNotes, 160, w, dark)

	sylMode.SetValue(domain.SyllabusModePoints)
	dropIn.SetValue("0")
	if existing, ok := m.diary.GetSubject(subject); ok {
		teacher.SetValue(existing.Teacher)
		if existing.TargetGrade100 >= spec.MinGoal100 && existing.TargetGrade100 <= spec.Max100 {
			goal.SetValue(domain.FormatGradeValue(existing.TargetGrade100, scale))
		}
		if existing.Credits > 0 {
			credits.SetValue(domain.FormatCredits(existing.Credits))
		}
		sylMode.SetValue(domain.NormalizeSyllabusMode(existing.SyllabusMode))
		catW.SetValue(formatCategoryRubricWeights(existing.CategoryWeights))
		dropIn.SetValue(strconv.Itoa(existing.DropLowest))
		notes.SetValue(existing.Notes)
	}

	form := &formOverlay{
		title: fmt.Sprintf(m.tr.Forms.ModalSubjectNote, subject),
		fields: []formField{
			{id: "teacher", label: m.tr.Forms.LblTeacher, input: teacher},
			{id: "goal", label: fmt.Sprintf(m.tr.Forms.LblTargetGradeFmt, domain.FormatGoalRange(scale)), input: goal},
			{id: "credits", label: m.tr.Forms.LblCredits, input: credits},
			{id: "syllabus", label: m.tr.Grades.LblSyllabusMode, input: sylMode},
			{id: "cat_weights", label: m.tr.Grades.LblCategoryWeights, input: catW},
			{id: "drop_lowest", label: m.tr.Grades.LblDropLowest, input: dropIn},
			{id: "notes", label: m.tr.Forms.LblNotes, input: notes},
		},
		onCancel: func(m *Model) {
			if returnToCard {
				m.openSubjectCardOverlay(subject)
			} else {
				m.closeOverlay()
			}
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			yc := m.diary.ActiveYearConfig()
			spec := yc.ScaleSpec()
			goalStr := strings.TrimSpace(f.value("goal"))
			targetGrade100 := 0
			if goalStr != "" {
				g, ok := domain.ParseGradeValue(goalStr, yc.GradingScale)
				if !ok || g < spec.MinGoal100 || g > spec.Max100 {
					m.setStatus(m.tr.Errors.TargetRange, true)
					return f.focusByID("goal")
				}
				targetGrade100 = g
			}
			credVal := 0.0
			if credStr := strings.TrimSpace(f.value("credits")); credStr != "" {
				c, errC := parseDecimal(credStr)
				if errC != nil || c < domain.MinCredits || c > domain.MaxCredits {
					m.setStatus(m.tr.Errors.CreditsRange, true)
					return f.focusByID("credits")
				}
				credVal = domain.NormalizeCredits(c)
			}
			cwMap, okCW := parseCategoryRubricWeights(f.value("cat_weights"))
			if !okCW {
				m.setStatus(m.tr.Grades.ErrCategoryWeights, true)
				return f.focusByID("cat_weights")
			}
			dropVal := 0
			if ds := strings.TrimSpace(f.value("drop_lowest")); ds != "" {
				v, err := strconv.Atoi(ds)
				if err != nil || v < 0 || v > 10 {
					m.setStatus(m.tr.Grades.ErrDropLowest, true)
					return f.focusByID("drop_lowest")
				}
				dropVal = v
			}

			if !m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				d.UpsertSubjectMeta(domain.SubjectMetaInput{
					Name:            subject,
					Teacher:         f.value("teacher"),
					Credits:         credVal,
					TargetGrade100:  targetGrade100,
					SyllabusMode:    domain.NormalizeSyllabusMode(f.value("syllabus")),
					CategoryWeights: cwMap,
					DropLowest:      dropVal,
					Notes:           f.value("notes"),
				}, now)
				return fmt.Sprintf(m.tr.Status.NoteSaved, subject), nil
			}) {
				return nil
			}
			if returnToCard {
				return m.openSubjectCardOverlay(subject)
			}
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openRenameSubjectForm(oldName string) tea.Cmd {
	in := newTextInput(m.tr.Forms.PhSubject, 40, m.inputWidth(), m.theme.IsDark)
	in.SetValue(oldName)
	in.CursorEnd()

	form := &formOverlay{
		title: fmt.Sprintf(m.tr.Forms.ModalRenameSubj, oldName),
		fields: []formField{
			{id: "name", label: m.tr.Forms.LblNewSubject, input: in, isSubject: true},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			newName := strings.TrimSpace(f.value("name"))
			if newName == "" || newName == oldName {
				m.setStatus(m.tr.Errors.SameSubject, true)
				return f.focusByID("name")
			}
			var noOp bool
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				count := d.RenameSubject(oldName, newName, now)
				if count == 0 {
					noOp = true
					return "", errNoOpMutation
				}
				return fmt.Sprintf(m.tr.Status.SubjRenamed, oldName, newName, count), nil
			})
			if !ok {
				if noOp {
					m.setStatus(fmt.Sprintf(m.tr.Status.SubjRenameNone, oldName), false)
					m.closeOverlay()
				}
				return nil
			}
			if m.focus.subject == oldName && m.diary.IsOperationalYear() {
				m.focus.subject = newName
			}
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}
