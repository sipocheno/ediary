package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/quickcmd"
)

func (b *Bot) handleTextInput(ctx context.Context, msg *Message, sess *chatSession) {
	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return
	}
	chatID := msg.Chat.ID
	now := b.now()

	var outText string
	var outKB *InlineKeyboardMarkup

	failSave := func(err error) {
		fmt.Fprintf(b.stderr, "Bot text-input save error: %v\n", err)
		tr := i18n.Get(b.diaryLang())
		outText = esc(tr.Bot.ErrSaveFailed)
		outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.OpenMenuBtn, "nav:home")}}}
	}

	switch sess.awaiting {
	case inputGradeSubj:
		sess.grade.subject = text
		sess.clearInput()
		d, err := b.readDiary()
		if err != nil {
			failSave(err)
			break
		}
		sess.grade.subject = quickcmd.ResolveSubjectCasing(text, d.UniqueSubjects())
		outText, outKB = b.renderGradeValStep(d, sess)

	case inputGradeVal:
		d, err := b.readDiary()
		if err != nil {
			failSave(err)
			break
		}
		tr := i18n.Get(d.Settings.Language)
		scale := d.ActiveYearConfig().GradingScale
		val100, ok := domain.ParseGradeValue(text, scale)
		if !ok {
			outText = fmt.Sprintf(tr.Bot.InvalidInputFmt, esc(fmt.Sprintf(tr.Errors.GradeRangeFmt, domain.FormatScaleRange(scale))))
			outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "ga:start")}}}
			break
		}
		sess.grade.value100 = val100
		sess.grade.hasValue = true
		sess.clearInput()
		outText, outKB = b.renderGradeOptsStep(d, sess)

	case inputGradeComment:
		if text == "-" {
			sess.grade.comment = ""
		} else {
			sess.grade.comment = text
		}
		sess.clearInput()
		d, err := b.readDiary()
		if err != nil {
			failSave(err)
			break
		}
		outText, outKB = b.renderGradeOptsStep(d, sess)

	case inputLessonTime:
		parsed, err := time.Parse("15:04", text)
		if err != nil {
			d, rErr := b.readDiary()
			if rErr != nil {
				failSave(rErr)
				break
			}
			tr := i18n.Get(d.Settings.Language)
			outText = fmt.Sprintf(tr.Bot.InvalidInputFmt, esc(tr.Errors.TimeFormat))
			outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("nav:sc:%d:%d", sess.schedDay, sess.schedParity))}}}
			break
		}
		hhmm := parsed.Format("15:04")
		sess.clearInput()
		if sess.lesson.editID > 0 {
			editID := sess.lesson.editID
			var found bool
			updated, err := b.mutateDiary("Update lesson time", func(d *domain.Diary) error {
				l, ok := d.GetLessonByID(editID)
				if !ok || l.AcademicYear != d.ActiveYear() {
					return nil
				}
				found = true
				d.UpdateLessonByID(editID, domain.LessonInput{
					Day: l.Day, StartTime: hhmm, Subject: l.Subject, Room: l.Room, WeekParity: l.WeekParity,
				}, now)
				return nil
			})
			if err != nil {
				failSave(err)
			} else if !found {
				outText, outKB = b.renderSchedule(updated, sess)
			} else {
				outText, outKB, _ = b.renderLessonCard(updated, sess, editID)
			}
		} else {
			sess.lesson.startTime = hhmm
			d, rErr := b.readDiary()
			if rErr != nil {
				failSave(rErr)
				break
			}
			outText, outKB = b.renderLessonSubjPicker(d, sess, 0, 0)
		}

	case inputLessonSubj:
		sess.clearInput()
		if sess.lesson.editID > 0 {
			editID := sess.lesson.editID
			var found bool
			updated, err := b.mutateDiary("Update lesson subject", func(d *domain.Diary) error {
				l, ok := d.GetLessonByID(editID)
				if !ok || l.AcademicYear != d.ActiveYear() {
					return nil
				}
				found = true
				subj := quickcmd.ResolveSubjectCasing(text, d.UniqueSubjects())
				d.UpdateLessonByID(editID, domain.LessonInput{
					Day: l.Day, StartTime: l.StartTime, Subject: subj, Room: l.Room, WeekParity: l.WeekParity,
				}, now)
				return nil
			})
			if err != nil {
				failSave(err)
			} else if !found {
				outText, outKB = b.renderSchedule(updated, sess)
			} else {
				outText, outKB, _ = b.renderLessonCard(updated, sess, editID)
			}
		} else {
			d, err := b.readDiary()
			if err != nil {
				failSave(err)
				break
			}
			sess.lesson.subject = quickcmd.ResolveSubjectCasing(text, d.UniqueSubjects())
			sess.awaiting = inputLessonRoom
			outText, outKB = b.renderLessonRoomStep(d, sess)
		}

	case inputLessonRoom:
		room := text
		if room == "-" {
			room = ""
		}
		sess.clearInput()
		if sess.lesson.editID > 0 {
			editID := sess.lesson.editID
			var found bool
			updated, err := b.mutateDiary("Update lesson room", func(d *domain.Diary) error {
				l, ok := d.GetLessonByID(editID)
				if !ok || l.AcademicYear != d.ActiveYear() {
					return nil
				}
				found = true
				d.UpdateLessonByID(editID, domain.LessonInput{
					Day: l.Day, StartTime: l.StartTime, Subject: l.Subject, Room: room, WeekParity: l.WeekParity,
				}, now)
				return nil
			})
			if err != nil {
				failSave(err)
			} else if !found {
				outText, outKB = b.renderSchedule(updated, sess)
			} else {
				outText, outKB, _ = b.renderLessonCard(updated, sess, editID)
			}
		} else {
			if strings.TrimSpace(sess.lesson.subject) == "" || strings.TrimSpace(sess.lesson.startTime) == "" {
				if d, err := b.readDiary(); err == nil {
					outText, outKB = b.renderSchedule(d, sess)
				}
				break
			}
			draft := sess.lesson
			updated, err := b.mutateDiary("Add lesson", func(d *domain.Diary) error {
				d.AddLesson(domain.LessonInput{
					Day:        draft.day,
					StartTime:  draft.startTime,
					Subject:    draft.subject,
					Room:       room,
					WeekParity: draft.parity,
				}, now)
				return nil
			})
			if err != nil {
				failSave(err)
			} else {
				sess.lesson = lessonWizardDraft{}
				sess.schedDay = draft.day
				outText, outKB = b.renderSchedule(updated, sess)
			}
		}

	case inputHWSubj:
		d, err := b.readDiary()
		if err != nil {
			failSave(err)
			return
		}
		sess.clearInput()
		sess.hw = hwWizardDraft{subject: quickcmd.ResolveSubjectCasing(text, d.UniqueSubjects())}
		outText, outKB = b.renderHWDuePicker(d, sess)

	case inputHWDue:
		dueStr, ok := quickcmd.ParseRelativeDate(text, now)
		d, err := b.readDiary()
		if err != nil {
			failSave(err)
			return
		}
		tr := i18n.Get(d.Settings.Language)
		if !ok {
			outText = fmt.Sprintf(tr.Bot.InvalidInputFmt, esc(tr.Errors.DateFormat))
			outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:hw:0")}}}
			break
		}
		sess.hw.dueDate = dueStr
		sess.awaiting = inputHWTask
		outText = esc(tr.Bot.AskHWTask)
		outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:hw:0")}}}

	case inputHWTask:
		d, err := b.readDiary()
		if err != nil {
			failSave(err)
			return
		}
		sess.hw.task = text
		sess.clearInput()
		outText, outKB = b.renderHWOptsStep(d, sess)

	case inputSubtaskTitle:
		hwID := sess.hw.subtaskHWID
		sess.clearInput()
		updated, err := b.mutateDiary("Add subtask", func(d *domain.Diary) error {
			hw, ok := d.GetHomeworkByID(hwID)
			if !ok || hw.AcademicYear != d.ActiveYear() {
				return nil
			}
			_, _ = d.AddSubtask(hwID, text, now)
			return nil
		})
		if err != nil {
			failSave(err)
		} else {
			var ok bool
			outText, outKB, ok = b.renderHomeworkCard(updated, sess, hwID)
			if !ok {
				outText, outKB = b.renderHomeworks(updated, sess)
			}
		}

	case inputExamSubj:
		d, err := b.readDiary()
		if err != nil {
			failSave(err)
			return
		}
		sess.clearInput()
		tr := i18n.Get(d.Settings.Language)
		sess.exam = examWizardDraft{
			subject: quickcmd.ResolveSubjectCasing(text, d.UniqueSubjects()),
			kind:    tr.Nav.DefaultKind,
		}
		outText, outKB = b.renderExamDatePicker(d, sess)

	case inputExamDate:
		dateStr, ok := quickcmd.ParseRelativeDate(text, now)
		d, err := b.readDiary()
		if err != nil {
			failSave(err)
			return
		}
		tr := i18n.Get(d.Settings.Language)
		if !ok {
			outText = fmt.Sprintf(tr.Bot.InvalidInputFmt, esc(tr.Errors.DateFormat))
			outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:ex:0")}}}
			break
		}
		sess.exam.date = dateStr
		sess.awaiting = inputExamTitle
		outText = esc(tr.Bot.AskExamTitle)
		outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:ex:0")}}}

	case inputExamTitle:
		sess.clearInput()
		if sess.exam.subject == "" || sess.exam.date == "" {
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderExams(d, sess)
			}
			break
		}
		draft := sess.exam
		updated, err := b.mutateDiary("Add exam", func(d *domain.Diary) error {
			d.AddExam(domain.ExamInput{
				Subject: draft.subject,
				Title:   text,
				Kind:    draft.kind,
				Date:    draft.date,
			}, now)
			return nil
		})
		if err != nil {
			failSave(err)
		} else {
			sess.exam = examWizardDraft{}
			outText, outKB = b.renderExams(updated, sess)
		}

	case inputRemSubj:
		d, err := b.readDiary()
		if err != nil {
			failSave(err)
			return
		}
		sess.awaiting = inputRemText
		sess.rem.subject = quickcmd.ResolveSubjectCasing(text, d.UniqueSubjects())
		tr := i18n.Get(d.Settings.Language)
		outText = fmt.Sprintf("❗ <b>%s</b>\n%s", esc(sess.rem.subject), esc(tr.Bot.AskRemarkText))
		outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:ra")}}}

	case inputRemText:
		sess.clearInput()
		if strings.TrimSpace(sess.rem.subject) == "" {
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderRemarksAndAttendance(d, sess)
			}
			break
		}
		draftSubj := sess.rem.subject
		updated, err := b.mutateDiary("Add remark", func(d *domain.Diary) error {
			yc := d.ActiveYearConfig()
			p := sess.period
			if p < 1 || p > yc.PeriodCount() {
				p = d.PeriodForDate(d.ActiveYear(), now)
			}
			d.AddRemark(domain.RemarkInput{
				Subject: draftSubj,
				Period:  p,
				Text:    text,
				Date:    now,
			}, now)
			return nil
		})
		if err != nil {
			failSave(err)
		} else {
			sess.rem = remWizardDraft{}
			outText, outKB = b.renderRemarksAndAttendance(updated, sess)
		}

	case inputAttSubj:
		d, err := b.readDiary()
		if err != nil {
			failSave(err)
			return
		}
		sess.clearInput()
		sess.att = attWizardDraft{subject: quickcmd.ResolveSubjectCasing(text, d.UniqueSubjects())}
		outText, outKB = b.renderAttKindPicker(d, sess)

	case inputAttReason:
		reason := text
		if reason == "-" {
			reason = ""
		}
		sess.clearInput()
		if strings.TrimSpace(sess.att.subject) == "" || strings.TrimSpace(sess.att.kind) == "" {
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderRemarksAndAttendance(d, sess)
			}
			break
		}
		draft := sess.att
		updated, err := b.mutateDiary("Log attendance", func(d *domain.Diary) error {
			yc := d.ActiveYearConfig()
			p := sess.period
			if p < 1 || p > yc.PeriodCount() {
				p = d.PeriodForDate(d.ActiveYear(), now)
			}
			d.AddAttendance(domain.AttendanceInput{
				Subject: draft.subject,
				Kind:    draft.kind,
				Lessons: max(1, draft.lessons),
				Period:  p,
				Reason:  reason,
				Date:    now,
			}, now)
			return nil
		})
		if err != nil {
			failSave(err)
		} else {
			sess.att = attWizardDraft{}
			outText, outKB = b.renderRemarksAndAttendance(updated, sess)
		}

	default:
		return
	}

	if outText != "" {
		if msg.MessageID > 0 {
			_ = b.client.DeleteMessage(ctx, chatID, msg.MessageID)
		}
		_ = b.sendOrEditMenu(ctx, chatID, sess, outText, outKB, false)
	}
}
