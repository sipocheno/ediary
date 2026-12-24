package bot

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/service"
)

func (b *Bot) handleCallback(ctx context.Context, cq *CallbackQuery) {
	if !b.auth.IsAuthorized(cq.From.ID) {
		return
	}

	toast := ""
	showAlert := false
	defer func() {
		_ = b.client.AnswerCallbackQuery(ctx, cq.ID, toast, showAlert)
	}()

	if cq.Message == nil {
		return
	}
	chatID := cq.Message.Chat.ID
	msgID := cq.Message.MessageID
	b.auth.EnsureChatRecorded(cq.From, chatID, cq.Message.Chat.Type)

	sess := b.getSession(chatID)
	sess.menuMessageID = msgID
	sess.clearInput()

	parts := strings.Split(strings.TrimSpace(cq.Data), ":")
	if len(parts) == 0 {
		return
	}

	var outText string
	var outKB *InlineKeyboardMarkup
	var syncCmdLang string

	failSave := func(err error) {
		fmt.Fprintf(b.stderr, "Bot callback save error (%s): %v\n", cq.Data, err)
		tr := i18n.Get(b.diaryLang())
		toast = tr.Bot.ErrSaveFailed
		showAlert = true
		outText = ""
		outKB = nil
		syncCmdLang = ""
	}

	switch parts[0] {
	case "nav":
		if len(parts) < 2 {
			return
		}
		d, err := b.readDiary()
		if err != nil {
			failSave(err)
			return
		}
		tr := i18n.Get(d.Settings.Language)
		switch parts[1] {
		case "home":
			outText, outKB = b.renderHome(d, sess)
		case "now":
			outText, outKB = b.renderNow(d, sess)
		case "wk":
			outText, outKB = b.renderWeeklyReview(d, sess)
		case "gr":
			if len(parts) >= 3 {
				if p, err := strconv.Atoi(parts[2]); err == nil {
					sess.gradesPage = p
				}
			}
			outText, outKB = b.renderGrades(d, sess)
		case "hw":
			if len(parts) >= 3 {
				if p, err := strconv.Atoi(parts[2]); err == nil {
					sess.hwPage = p
				}
			}
			outText, outKB = b.renderHomeworks(d, sess)
		case "ex":
			if len(parts) >= 3 {
				if p, err := strconv.Atoi(parts[2]); err == nil {
					sess.examsPage = p
				}
			}
			outText, outKB = b.renderExams(d, sess)
		case "sc":
			if len(parts) >= 3 {
				if day, err := strconv.Atoi(parts[2]); err == nil && day >= 0 && day < domain.WeekdayCount {
					sess.schedDay = day
				}
			}
			if len(parts) >= 4 {
				if par, err := strconv.Atoi(parts[3]); err == nil {
					sess.schedParity = domain.NormalizeWeekParity(par)
				}
			}
			outText, outKB = b.renderSchedule(d, sess)
		case "st":
			if len(parts) >= 3 {
				if per, err := strconv.Atoi(parts[2]); err == nil && per >= 0 && per <= d.ActiveYearConfig().PeriodCount() {
					if sess.period != per {
						sess.period = per
						b.saveSessionPrefs(chatID, sess)
					}
				}
			}
			outText, outKB = b.renderStats(d, sess)
		case "calc":
			sess.calc = calcDraft{}
			outText, outKB = b.renderCalcSubjPicker(d, 0)
		case "fo":
			outText, outKB = b.renderFocus(d)
		case "pl":
			outText, outKB = b.renderWeekPlan(d, sess)
		case "rv":
			sess.review = reviewDraft{}
			outText, outKB = b.renderReview(d, sess)
		case "ra":
			outText, outKB = b.renderRemarksAndAttendance(d, sess)
		case "cfg":
			outText, outKB = b.renderSettings(d, sess)
		default:
			toast = tr.Bot.ErrNotFound
		}

	case "rd":
		if len(parts) >= 3 {
			id, errID := strconv.Atoi(parts[1])
			delta, errD := strconv.Atoi(parts[2])
			if errID == nil && errD == nil && id > 0 && delta != 0 {
				var okAdj bool
				d, err := b.mutateDiary(fmt.Sprintf("TG: reading #%d (%+d)", id, delta), func(d *domain.Diary) error {
					_, okAdj = d.AdjustReadingProgress(id, delta, b.now())
					return nil
				})
				if err != nil {
					failSave(err)
					return
				}
				if okAdj {
					toast = fmt.Sprintf("+%d", delta)
				}
				outText, outKB = b.renderReading(d)
			}
		}

	case "sc":
		if len(parts) >= 2 && parts[1] == "bells" {
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderBells(d, sess)
			}
		}

	case "wkw":
		var wErr error
		outText, outKB, toast, wErr = b.handleWeeklyCallback(ctx, sess, parts)
		if wErr != nil {
			failSave(wErr)
			return
		}

	case "wrp":
		if len(parts) >= 3 && parts[1] == "dl" {
			period, _ := strconv.Atoi(parts[2])
			if err := b.handleWrappedDownload(ctx, chatID, period); err != nil {
				failSave(err)
			}
			return
		}

	case "qb":
		if len(parts) >= 2 && parts[1] == "save" && strings.TrimSpace(sess.batchText) != "" {
			txt := sess.batchText
			sess.batchText = ""
			d, cnt, bErr := b.applyBatchQuickText(txt)
			if bErr != nil {
				failSave(bErr)
				return
			}
			toast = fmt.Sprintf("+%d", cnt)
			outText, outKB = b.renderHome(d, sess)
		}

	case "ga":
		if len(parts) < 2 {
			return
		}
		switch parts[1] {
		case "start":
			if d, err := b.readDiary(); err == nil {
				yc := d.ActiveYearConfig()
				p := sess.period
				if p < 1 || p > yc.PeriodCount() {
					p = d.PeriodForDate(d.ActiveYear(), b.now())
				}
				sess.grade = gradeWizardDraft{weight: 1.0, period: p}
				outText, outKB = b.renderGradeSubjStep(d, sess, 0)
			}

		case "sp":
			page := 0
			if len(parts) >= 3 {
				page, _ = strconv.Atoi(parts[2])
			}
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderGradeSubjStep(d, sess, page)
			}

		case "s":
			if len(parts) < 3 {
				return
			}
			d, err := b.readDiary()
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(d.Settings.Language)
			if parts[2] == "new" {
				sess.awaiting = inputGradeSubj
				outText = esc(tr.Bot.AskSubjectName)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "ga:start")}}}
			} else if subjID, err := strconv.Atoi(parts[2]); err == nil {
				subj, ok := d.GetSubjectByID(subjID)
				if !ok || subj.AcademicYear != d.ActiveYear() {
					toast = tr.Bot.SessionExpired
					outText, outKB = b.renderGradeSubjStep(d, sess, 0)
					break
				}
				yc := d.ActiveYearConfig()
				p := sess.period
				if p < 1 || p > yc.PeriodCount() {
					p = d.PeriodForDate(d.ActiveYear(), b.now())
				}
				sess.grade = gradeWizardDraft{subject: subj.Name, weight: 1.0, period: p}
				outText, outKB = b.renderGradeValStep(d, sess)
			}

		case "v":
			if len(parts) < 3 {
				return
			}
			d, err := b.readDiary()
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(d.Settings.Language)
			if sess.grade.subject == "" {
				toast = tr.Bot.SessionExpired
				outText, outKB = b.renderGradeSubjStep(d, sess, 0)
				break
			}
			if parts[2] == "custom" {
				sess.awaiting = inputGradeVal
				scale := d.ActiveYearConfig().GradingScale
				outText = esc(fmt.Sprintf(tr.Bot.AskCustomGradeFmt, domain.FormatScaleRange(scale)))
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "ga:start")}}}
			} else if val100, err := strconv.Atoi(parts[2]); err == nil {
				yc := d.ActiveYearConfig()
				spec := yc.ScaleSpec()
				if val100 < spec.Min100 || val100 > spec.Max100 {
					toast = fmt.Sprintf(tr.Bot.ScaleMismatchErr, domain.FormatScaleRange(yc.GradingScale))
					showAlert = true
					outText, outKB = b.renderGradeValStep(d, sess)
					break
				}
				sess.grade.value100 = val100
				sess.grade.hasValue = true
				outText, outKB = b.renderGradeOptsStep(d, sess)
			}

		case "w":
			if len(parts) >= 4 {
				d, err := b.readDiary()
				if err != nil {
					failSave(err)
					return
				}
				if sess.grade.subject == "" || !sess.grade.hasValue {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderGradeSubjStep(d, sess, 0)
					break
				}
				cat := domain.NormalizeGradeCategory(parts[2])
				w100, _ := strconv.Atoi(parts[3])
				sess.grade.category = cat
				if w100 > 0 {
					sess.grade.weight = domain.NormalizeWeight(float64(w100) / 100.0)
				}
				outText, outKB = b.renderGradeOptsStep(d, sess)
			}

		case "draft":
			d, err := b.readDiary()
			if err != nil {
				failSave(err)
				return
			}
			if sess.grade.subject == "" || !sess.grade.hasValue {
				toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
				outText, outKB = b.renderGradeSubjStep(d, sess, 0)
				break
			}
			sess.grade.draft = !sess.grade.draft
			outText, outKB = b.renderGradeOptsStep(d, sess)

		case "per":
			d, err := b.readDiary()
			if err != nil {
				failSave(err)
				return
			}
			if sess.grade.subject == "" || !sess.grade.hasValue {
				toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
				outText, outKB = b.renderGradeSubjStep(d, sess, 0)
				break
			}
			maxP := d.ActiveYearConfig().PeriodCount()
			sess.grade.period = (sess.grade.period % maxP) + 1
			outText, outKB = b.renderGradeOptsStep(d, sess)

		case "comm":
			d, err := b.readDiary()
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(d.Settings.Language)
			if sess.grade.subject == "" || !sess.grade.hasValue {
				toast = tr.Bot.SessionExpired
				outText, outKB = b.renderGradeSubjStep(d, sess, 0)
				break
			}
			sess.awaiting = inputGradeComment
			outText = esc(tr.Bot.AskComment)
			outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("ga:v:%d", sess.grade.value100))}}}

		case "save":
			if sess.grade.subject == "" || !sess.grade.hasValue {
				if d, err := b.readDiary(); err == nil {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderHome(d, sess)
				}
				break
			}
			draft := sess.grade
			now := b.now()
			var (
				addedID   int
				frozenLbl string
				scaleHint string
			)
			updated, err := b.mutateDiary("Grade "+draft.subject, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				yc := d.ActiveYearConfig()
				id, addErr := service.AddGrade(d, domain.GradeInput{
					Subject:  draft.subject,
					Value100: draft.value100,
					Weight:   draft.weight,
					Period:   draft.period,
					Category: draft.category,
					Comment:  draft.comment,
					Draft:    draft.draft,
					Date:     now,
				}, now)
				if addErr != nil {
					if errors.Is(addErr, service.ErrFrozenPeriod) {
						frozenLbl = tr.PeriodLabel(draft.period, yc.PeriodMode)
					} else if errors.Is(addErr, service.ErrScaleMismatch) {
						scaleHint = domain.FormatScaleRange(yc.GradingScale)
					}
					return addErr
				}
				addedID = id
				return nil
			})
			if err != nil {
				if errors.Is(err, service.ErrScaleMismatch) {
					if d, rErr := b.readDiary(); rErr == nil {
						toast = fmt.Sprintf(i18n.Get(d.Settings.Language).Bot.ScaleMismatchErr, scaleHint)
						showAlert = true
						outText, outKB = b.renderGradeValStep(d, sess)
					}
					break
				}
				if errors.Is(err, service.ErrFrozenPeriod) {
					if d, rErr := b.readDiary(); rErr == nil {
						toast = fmt.Sprintf(i18n.Get(d.Settings.Language).Bot.FrozenPeriodWarn, frozenLbl)
						showAlert = true
						outText, outKB = b.renderGradeOptsStep(d, sess)
					}
					break
				}
				failSave(err)
				return
			}
			sess.grade = gradeWizardDraft{}
			outText, outKB = b.renderGradeSaved(updated, sess, addedID, draft.subject, draft.value100, draft.weight, draft.period)

		case "undo":
			if len(parts) >= 3 {
				if id, err := strconv.Atoi(parts[2]); err == nil {
					var frozenLbl string
					updated, err := b.mutateDiary("Undo grade", func(d *domain.Diary) error {
						delErr := service.DeleteGrade(d, id, b.now())
						if errors.Is(delErr, service.ErrFrozenPeriod) {
							if g, ok := d.GetGradeByID(id); ok {
								yc := d.YearConfigFor(g.AcademicYear)
								frozenLbl = i18n.Get(d.Settings.Language).PeriodLabel(g.Period, yc.PeriodMode)
							}
							return delErr
						}
						return delErr
					})
					if err != nil {
						if errors.Is(err, service.ErrFrozenPeriod) {
							if d, rErr := b.readDiary(); rErr == nil {
								toast = fmt.Sprintf(i18n.Get(d.Settings.Language).Bot.FrozenPeriodWarn, frozenLbl)
								showAlert = true
								outText, outKB = b.renderHome(d, sess)
							}
							break
						}
						if errors.Is(err, service.ErrNotFound) {
							if d, rErr := b.readDiary(); rErr == nil {
								toast = i18n.Get(d.Settings.Language).Bot.GradeUndoMissing
								outText, outKB = b.renderHome(d, sess)
							}
							break
						}
						failSave(err)
						return
					}
					toast = i18n.Get(updated.Settings.Language).Bot.GradeUndone
					outText, outKB = b.renderHome(updated, sess)
				}
			}
		}

	case "le":
		if len(parts) < 3 {
			return
		}
		lessonID, err := strconv.Atoi(parts[2])
		if err != nil {
			return
		}
		switch parts[1] {
		case "v":
			if d, err := b.readDiary(); err == nil {
				text, kb, ok := b.renderLessonCard(d, sess, lessonID)
				if !ok {
					toast = i18n.Get(d.Settings.Language).Bot.ErrNotFound
					outText, outKB = b.renderSchedule(d, sess)
					break
				}
				outText, outKB = text, kb
			}

		case "par":
			var nextP int
			var found bool
			updated, err := b.mutateDiary("Cycle lesson parity", func(d *domain.Diary) error {
				nextP, found = d.CycleLessonParityByID(lessonID, b.now())
				return nil
			})
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(updated.Settings.Language)
			if !found {
				toast = tr.Bot.ErrNotFound
				outText, outKB = b.renderSchedule(updated, sess)
			} else {
				toast = tr.Schedule.WeekParityLabels[nextP]
				outText, outKB, _ = b.renderLessonCard(updated, sess, lessonID)
			}

		case "ov":
			now := b.now()
			todayStr := now.Format("2006-01-02")
			var found bool
			updated, err := b.mutateDiary("Cancel lesson today", func(d *domain.Diary) error {
				if _, ok := d.GetLessonByID(lessonID); !ok {
					return nil
				}
				found = true
				d.AddScheduleOverride(domain.ScheduleOverrideInput{
					Date:     todayStr,
					LessonID: lessonID,
					Canceled: true,
				}, now)
				return nil
			})
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(updated.Settings.Language)
			if !found {
				toast = tr.Bot.ErrNotFound
			} else {
				toast = fmt.Sprintf(tr.Bot.OverrideCanceledOK, todayStr)
			}
			outText, outKB = b.renderSchedule(updated, sess)

		case "tm":
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderLessonTimePicker(d, sess, lessonID)
			}

		case "ts":
			if len(parts) >= 4 {
				if bellNum, err := strconv.Atoi(parts[3]); err == nil {
					var found bool
					updated, err := b.mutateDiary("Update lesson time", func(d *domain.Diary) error {
						l, ok := d.GetLessonByID(lessonID)
						if !ok || l.AcademicYear != d.ActiveYear() {
							return nil
						}
						startTime := ""
						for _, bs := range d.ActiveBells() {
							if bs.LessonNumber == bellNum {
								startTime = bs.StartTime
								break
							}
						}
						if startTime == "" {
							return nil
						}
						found = true
						d.UpdateLessonByID(lessonID, domain.LessonInput{
							Day: l.Day, StartTime: startTime, Subject: l.Subject, Room: l.Room, WeekParity: l.WeekParity,
						}, b.now())
						return nil
					})
					if err != nil {
						failSave(err)
						return
					}
					tr := i18n.Get(updated.Settings.Language)
					if !found {
						toast = tr.Bot.ErrNotFound
						outText, outKB = b.renderSchedule(updated, sess)
					} else {
						toast = tr.Bot.LessonUpdated
						outText, outKB, _ = b.renderLessonCard(updated, sess, lessonID)
					}
				}
			}

		case "tc":
			sess.lesson = lessonWizardDraft{editID: lessonID}
			sess.awaiting = inputLessonTime
			if d, err := b.readDiary(); err == nil {
				tr := i18n.Get(d.Settings.Language)
				outText = esc(tr.Bot.AskTime)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("le:v:%d", lessonID))}}}
			}

		case "rm":
			sess.lesson = lessonWizardDraft{editID: lessonID}
			sess.awaiting = inputLessonRoom
			if d, err := b.readDiary(); err == nil {
				tr := i18n.Get(d.Settings.Language)
				outText = esc(tr.Bot.AskRoom)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("le:v:%d", lessonID))}}}
			}

		case "sb":
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderLessonSubjPicker(d, sess, lessonID, 0)
			}

		case "sp":
			page := 0
			if len(parts) >= 4 {
				page, _ = strconv.Atoi(parts[3])
			}
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderLessonSubjPicker(d, sess, lessonID, page)
			}

		case "sn":
			sess.lesson = lessonWizardDraft{editID: lessonID}
			sess.awaiting = inputLessonSubj
			if d, err := b.readDiary(); err == nil {
				tr := i18n.Get(d.Settings.Language)
				outText = esc(tr.Bot.AskSubjectName)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("le:v:%d", lessonID))}}}
			}

		case "ss":
			if len(parts) >= 4 {
				if subjID, err := strconv.Atoi(parts[3]); err == nil {
					var (
						lessonFound bool
						subjFound   bool
					)
					updated, err := b.mutateDiary("Update lesson subject", func(d *domain.Diary) error {
						l, ok := d.GetLessonByID(lessonID)
						if !ok || l.AcademicYear != d.ActiveYear() {
							return nil
						}
						lessonFound = true
						subj, okS := d.GetSubjectByID(subjID)
						if !okS || subj.AcademicYear != d.ActiveYear() {
							return nil
						}
						subjFound = true
						d.UpdateLessonByID(lessonID, domain.LessonInput{
							Day: l.Day, StartTime: l.StartTime, Subject: subj.Name, Room: l.Room, WeekParity: l.WeekParity,
						}, b.now())
						return nil
					})
					if err != nil {
						failSave(err)
						return
					}
					tr := i18n.Get(updated.Settings.Language)
					switch {
					case !lessonFound:
						toast = tr.Bot.ErrNotFound
						outText, outKB = b.renderSchedule(updated, sess)
					case !subjFound:
						toast = tr.Bot.SessionExpired
						outText, outKB = b.renderLessonSubjPicker(updated, sess, lessonID, 0)
					default:
						toast = tr.Bot.LessonUpdated
						outText, outKB, _ = b.renderLessonCard(updated, sess, lessonID)
					}
				}
			}

		case "del":
			if d, err := b.readDiary(); err == nil {
				text, kb, ok := b.renderLessonDeleteConfirm(d, lessonID)
				if !ok {
					toast = i18n.Get(d.Settings.Language).Bot.ErrNotFound
					outText, outKB = b.renderSchedule(d, sess)
					break
				}
				outText, outKB = text, kb
			}

		case "delok":
			var deleted bool
			updated, err := b.mutateDiary("Delete lesson", func(d *domain.Diary) error {
				l, ok := d.GetLessonByID(lessonID)
				if !ok || l.AcademicYear != d.ActiveYear() {
					return nil
				}
				deleted = d.DeleteLessonByID(lessonID, b.now())
				return nil
			})
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(updated.Settings.Language)
			if deleted {
				toast = tr.Bot.LessonDeleted
			} else {
				toast = tr.Bot.ErrNotFound
			}
			outText, outKB = b.renderSchedule(updated, sess)
		}

	case "la":
		if len(parts) < 2 {
			return
		}
		switch parts[1] {
		case "d":
			day := sess.schedDay
			if len(parts) >= 3 {
				if v, err := strconv.Atoi(parts[2]); err == nil && v >= 0 && v < domain.WeekdayCount {
					day = v
				}
			}
			sess.lesson = lessonWizardDraft{day: day, parity: sess.schedParity}
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderLessonTimePicker(d, sess, 0)
			}

		case "t":
			if len(parts) < 3 {
				return
			}
			d, err := b.readDiary()
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(d.Settings.Language)
			if parts[2] == "custom" {
				sess.lesson.editID = 0
				sess.awaiting = inputLessonTime
				outText = esc(tr.Bot.AskTime)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("nav:sc:%d:%d", sess.lesson.day, sess.schedParity))}}}
			} else if bellNum, err := strconv.Atoi(parts[2]); err == nil {
				startTime := ""
				for _, bs := range d.ActiveBells() {
					if bs.LessonNumber == bellNum {
						startTime = bs.StartTime
						break
					}
				}
				if startTime == "" {
					toast = tr.Bot.SessionExpired
					outText, outKB = b.renderLessonTimePicker(d, sess, 0)
					break
				}
				sess.lesson.startTime = startTime
				outText, outKB = b.renderLessonSubjPicker(d, sess, 0, 0)
			}

		case "sp":
			page := 0
			if len(parts) >= 3 {
				page, _ = strconv.Atoi(parts[2])
			}
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderLessonSubjPicker(d, sess, 0, page)
			}

		case "s":
			if len(parts) < 3 {
				return
			}
			d, err := b.readDiary()
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(d.Settings.Language)
			if parts[2] == "new" {
				if sess.lesson.startTime == "" {
					toast = tr.Bot.SessionExpired
					outText, outKB = b.renderSchedule(d, sess)
					break
				}
				sess.lesson.editID = 0
				sess.awaiting = inputLessonSubj
				outText = esc(tr.Bot.AskSubjectName)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("nav:sc:%d:%d", sess.lesson.day, sess.schedParity))}}}
			} else if subjID, err := strconv.Atoi(parts[2]); err == nil {
				subj, ok := d.GetSubjectByID(subjID)
				if !ok || subj.AcademicYear != d.ActiveYear() || sess.lesson.startTime == "" {
					toast = tr.Bot.SessionExpired
					outText, outKB = b.renderSchedule(d, sess)
					break
				}
				sess.lesson.subject = subj.Name
				sess.lesson.editID = 0
				sess.awaiting = inputLessonRoom
				outText, outKB = b.renderLessonRoomStep(d, sess)
			}

		case "r":
			if len(parts) >= 3 && parts[2] == "skip" {
				if sess.lesson.editID != 0 || strings.TrimSpace(sess.lesson.subject) == "" || strings.TrimSpace(sess.lesson.startTime) == "" {
					if d, err := b.readDiary(); err == nil {
						toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
						outText, outKB = b.renderSchedule(d, sess)
					}
					break
				}
				draft := sess.lesson
				now := b.now()
				updated, err := b.mutateDiary("Add lesson", func(d *domain.Diary) error {
					d.AddLesson(domain.LessonInput{
						Day:        draft.day,
						StartTime:  draft.startTime,
						Subject:    draft.subject,
						Room:       "",
						WeekParity: draft.parity,
					}, now)
					return nil
				})
				if err != nil {
					failSave(err)
					return
				}
				sess.lesson = lessonWizardDraft{}
				sess.schedDay = draft.day
				toast = i18n.Get(updated.Settings.Language).Bot.LessonUpdated
				outText, outKB = b.renderSchedule(updated, sess)
			}
		}

	case "hw":
		if len(parts) < 2 {
			return
		}
		if parts[1] == "add" {
			sess.hw = hwWizardDraft{}
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderHWSubjPicker(d, sess, 0)
			}
			break
		}
		if len(parts) < 3 {
			return
		}
		hwID, err := strconv.Atoi(parts[2])
		if err != nil {
			return
		}
		switch parts[1] {
		case "v":
			if d, err := b.readDiary(); err == nil {
				text, kb, ok := b.renderHomeworkCard(d, sess, hwID)
				if !ok {
					toast = i18n.Get(d.Settings.Language).Bot.ErrNotFound
					outText, outKB = b.renderHomeworks(d, sess)
					break
				}
				outText, outKB = text, kb
			}

		case "done":
			now := b.now()
			var (
				hwBefore  domain.Homework
				existed   bool
				spawned   bool
				spawnedID int
			)
			updated, err := b.mutateDiary("Toggle homework", func(d *domain.Diary) error {
				hwBefore, existed = d.GetHomeworkByID(hwID)
				if !existed {
					return nil
				}
				_, spawned, spawnedID = d.ToggleHomeworkByID(hwID, now)
				return nil
			})
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(updated.Settings.Language)
			if !existed {
				toast = tr.Bot.ErrNotFound
			} else if spawned {
				if nextHW, ok := updated.GetHomeworkByID(spawnedID); ok {
					toast = fmt.Sprintf(tr.Bot.HWSpawnedFmt, nextHW.DueDate)
				}
			} else if !hwBefore.Done {
				toast = fmt.Sprintf(tr.Bot.HWCompletedFmt, truncateRunes(hwBefore.Subject, 24))
			} else {
				toast = tr.Homework.StatusToggled
			}
			outText, outKB = b.renderHomeworks(updated, sess)

		case "prio":
			var found bool
			updated, err := b.mutateDiary("Toggle homework priority", func(d *domain.Diary) error {
				found = d.ToggleHomeworkPriorityByID(hwID, b.now())
				return nil
			})
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(updated.Settings.Language)
			if found {
				toast = tr.Homework.StatusPrioToggled
				outText, outKB, _ = b.renderHomeworkCard(updated, sess, hwID)
			} else {
				toast = tr.Bot.ErrNotFound
				outText, outKB = b.renderHomeworks(updated, sess)
			}

		case "sub":
			if len(parts) >= 4 {
				if subID, err := strconv.Atoi(parts[3]); err == nil {
					var found bool
					updated, err := b.mutateDiary("Toggle subtask", func(d *domain.Diary) error {
						found = d.ToggleSubtask(hwID, subID, b.now())
						return nil
					})
					if err != nil {
						failSave(err)
						return
					}
					tr := i18n.Get(updated.Settings.Language)
					if found {
						toast = tr.Homework.StatusSubtaskToggled
						outText, outKB, _ = b.renderHomeworkCard(updated, sess, hwID)
					} else {
						toast = tr.Bot.ErrNotFound
						outText, outKB = b.renderHomeworks(updated, sess)
					}
				}
			}

		case "addsub":
			sess.hw.subtaskHWID = hwID
			sess.awaiting = inputSubtaskTitle
			if d, err := b.readDiary(); err == nil {
				tr := i18n.Get(d.Settings.Language)
				outText = esc(tr.Bot.AskSubtaskTitle)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("hw:v:%d", hwID))}}}
			}

		case "del":
			var deleted bool
			updated, err := b.mutateDiary("Delete homework", func(d *domain.Diary) error {
				deleted = d.DeleteHomeworkByID(hwID, b.now())
				return nil
			})
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(updated.Settings.Language)
			if deleted {
				toast = tr.Bot.HWDeleted
			} else {
				toast = tr.Bot.ErrNotFound
			}
			outText, outKB = b.renderHomeworks(updated, sess)
		}

	case "hwa":
		if len(parts) < 2 {
			return
		}
		switch parts[1] {
		case "sp":
			page := 0
			if len(parts) >= 3 {
				page, _ = strconv.Atoi(parts[2])
			}
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderHWSubjPicker(d, sess, page)
			}

		case "s":
			if len(parts) < 3 {
				return
			}
			d, err := b.readDiary()
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(d.Settings.Language)
			if parts[2] == "new" {
				sess.awaiting = inputHWSubj
				outText = esc(tr.Bot.AskSubjectName)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:hw:0")}}}
			} else if subjID, err := strconv.Atoi(parts[2]); err == nil {
				subj, ok := d.GetSubjectByID(subjID)
				if !ok || subj.AcademicYear != d.ActiveYear() {
					toast = tr.Bot.SessionExpired
					outText, outKB = b.renderHWSubjPicker(d, sess, 0)
					break
				}
				sess.hw = hwWizardDraft{subject: subj.Name}
				outText, outKB = b.renderHWDuePicker(d, sess)
			}

		case "d":
			if len(parts) < 3 {
				return
			}
			d, err := b.readDiary()
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(d.Settings.Language)
			if sess.hw.subject == "" {
				toast = tr.Bot.SessionExpired
				outText, outKB = b.renderHWSubjPicker(d, sess, 0)
				break
			}
			if parts[2] == "c" {
				sess.awaiting = inputHWDue
				outText = esc(tr.Bot.AskHWDate)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:hw:0")}}}
			} else if days, err := strconv.Atoi(parts[2]); err == nil {
				sess.hw.dueDate = b.now().AddDate(0, 0, days).Format("2006-01-02")
				sess.awaiting = inputHWTask
				outText = esc(tr.Bot.AskHWTask)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:hw:0")}}}
			}

		case "prio":
			d, err := b.readDiary()
			if err != nil {
				failSave(err)
				return
			}
			if sess.hw.subject == "" || sess.hw.task == "" {
				toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
				outText, outKB = b.renderHomeworks(d, sess)
				break
			}
			sess.hw.priority = !sess.hw.priority
			outText, outKB = b.renderHWOptsStep(d, sess)

		case "rec":
			d, err := b.readDiary()
			if err != nil {
				failSave(err)
				return
			}
			if sess.hw.subject == "" || sess.hw.task == "" {
				toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
				outText, outKB = b.renderHomeworks(d, sess)
				break
			}
			switch sess.hw.recurrence {
			case domain.RecurrenceNone:
				sess.hw.recurrence = domain.RecurrenceWeekly
			case domain.RecurrenceWeekly:
				sess.hw.recurrence = domain.RecurrenceBiweekly
			case domain.RecurrenceBiweekly:
				sess.hw.recurrence = domain.RecurrenceWeekdays
			default:
				sess.hw.recurrence = domain.RecurrenceNone
			}
			outText, outKB = b.renderHWOptsStep(d, sess)

		case "save":
			if sess.hw.subject == "" || sess.hw.task == "" {
				if d, err := b.readDiary(); err == nil {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderHomeworks(d, sess)
				}
				break
			}
			draft := sess.hw
			now := b.now()
			updated, err := b.mutateDiary("Add homework", func(d *domain.Diary) error {
				d.AddHomework(domain.HomeworkInput{
					Subject:    draft.subject,
					Task:       draft.task,
					DueDate:    draft.dueDate,
					Priority:   draft.priority,
					Recurrence: draft.recurrence,
				}, now)
				return nil
			})
			if err != nil {
				failSave(err)
				return
			}
			sess.hw = hwWizardDraft{}
			toast = fmt.Sprintf(i18n.Get(updated.Settings.Language).Homework.StatusAdded, draft.subject)
			outText, outKB = b.renderHomeworks(updated, sess)
		}

	case "ex":
		if len(parts) < 2 {
			return
		}
		if parts[1] == "add" {
			sess.exam = examWizardDraft{}
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderExamSubjPicker(d, sess, 0)
			}
			break
		}
		if len(parts) < 3 {
			return
		}
		exID, err := strconv.Atoi(parts[2])
		if err != nil {
			return
		}
		switch parts[1] {
		case "prep":
			var found bool
			updated, err := b.mutateDiary("Toggle exam readiness", func(d *domain.Diary) error {
				found = d.ToggleExamPreparedByID(exID, b.now())
				return nil
			})
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(updated.Settings.Language)
			if found {
				toast = tr.Bot.ExamToggled
			} else {
				toast = tr.Bot.ErrNotFound
			}
			outText, outKB = b.renderExams(updated, sess)

		case "del":
			var deleted bool
			updated, err := b.mutateDiary("Delete exam", func(d *domain.Diary) error {
				deleted = d.DeleteExamByID(exID, b.now())
				return nil
			})
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(updated.Settings.Language)
			if deleted {
				toast = tr.Bot.ExamDeleted
			} else {
				toast = tr.Bot.ErrNotFound
			}
			outText, outKB = b.renderExams(updated, sess)
		}

	case "exa":
		if len(parts) < 3 {
			return
		}
		d, err := b.readDiary()
		if err != nil {
			failSave(err)
			return
		}
		tr := i18n.Get(d.Settings.Language)
		switch parts[1] {
		case "sp":
			page, _ := strconv.Atoi(parts[2])
			outText, outKB = b.renderExamSubjPicker(d, sess, page)
		case "s":
			if parts[2] == "new" {
				sess.awaiting = inputExamSubj
				outText = esc(tr.Bot.AskSubjectName)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:ex:0")}}}
			} else if subjID, err := strconv.Atoi(parts[2]); err == nil {
				subj, ok := d.GetSubjectByID(subjID)
				if !ok || subj.AcademicYear != d.ActiveYear() {
					toast = tr.Bot.SessionExpired
					outText, outKB = b.renderExamSubjPicker(d, sess, 0)
					break
				}
				sess.exam = examWizardDraft{subject: subj.Name, kind: tr.Nav.DefaultKind}
				outText, outKB = b.renderExamDatePicker(d, sess)
			}
		case "d":
			if sess.exam.subject == "" {
				toast = tr.Bot.SessionExpired
				outText, outKB = b.renderExamSubjPicker(d, sess, 0)
				break
			}
			if parts[2] == "c" {
				sess.awaiting = inputExamDate
				outText = esc(tr.Bot.AskHWDate)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:ex:0")}}}
			} else if days, err := strconv.Atoi(parts[2]); err == nil {
				sess.exam.date = b.now().AddDate(0, 0, days).Format("2006-01-02")
				sess.awaiting = inputExamTitle
				outText = esc(tr.Bot.AskExamTitle)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:ex:0")}}}
			}
		}

	case "scard":
		if len(parts) < 2 {
			return
		}
		if parts[1] == "sm2" && len(parts) >= 4 {
			subjID, errS := strconv.Atoi(parts[2])
			gradeID, errG := strconv.Atoi(parts[3])
			if errS == nil && errG == nil {
				updated, err := b.mutateDiary("SM-2 card from grade", func(d *domain.Diary) error {
					_, cErr := service.CreateReviewCardFromGrade(d, gradeID, "", "", b.now())
					return cErr
				})
				if err != nil {
					if errors.Is(err, service.ErrNotFound) {
						if d, rErr := b.readDiary(); rErr == nil {
							toast = i18n.Get(d.Settings.Language).Bot.ErrNotFound
							outText, outKB, _ = b.renderSubjectCard(d, sess, subjID)
						}
						break
					}
					failSave(err)
					return
				}
				toast = i18n.Get(updated.Settings.Language).Bot.CardCreatedOK
				if text, kb, ok := b.renderSubjectCard(updated, sess, subjID); ok {
					outText, outKB = text, kb
				} else {
					outText, outKB = b.renderStats(updated, sess)
				}
			}
		} else if parts[1] == "del" && len(parts) >= 4 {
			subjID, errS := strconv.Atoi(parts[2])
			gradeID, errG := strconv.Atoi(parts[3])
			if errS == nil && errG == nil {
				var frozenLbl string
				updated, err := b.mutateDiary("Delete grade", func(d *domain.Diary) error {
					delErr := service.DeleteGrade(d, gradeID, b.now())
					if errors.Is(delErr, service.ErrFrozenPeriod) {
						if g, ok := d.GetGradeByID(gradeID); ok {
							yc := d.YearConfigFor(g.AcademicYear)
							frozenLbl = i18n.Get(d.Settings.Language).PeriodLabel(g.Period, yc.PeriodMode)
						}
					}
					return delErr
				})
				if err != nil {
					if errors.Is(err, service.ErrFrozenPeriod) {
						if d, rErr := b.readDiary(); rErr == nil {
							toast = fmt.Sprintf(i18n.Get(d.Settings.Language).Bot.FrozenPeriodWarn, frozenLbl)
							showAlert = true
							if text, kb, ok := b.renderSubjectCard(d, sess, subjID); ok {
								outText, outKB = text, kb
							} else {
								outText, outKB = b.renderStats(d, sess)
							}
						}
						break
					}
					if errors.Is(err, service.ErrNotFound) {
						if d, rErr := b.readDiary(); rErr == nil {
							toast = i18n.Get(d.Settings.Language).Bot.GradeUndoMissing
							if text, kb, ok := b.renderSubjectCard(d, sess, subjID); ok {
								outText, outKB = text, kb
							} else {
								outText, outKB = b.renderStats(d, sess)
							}
						}
						break
					}
					failSave(err)
					return
				}
				toast = i18n.Get(updated.Settings.Language).Bot.GradeUndone
				if text, kb, ok := b.renderSubjectCard(updated, sess, subjID); ok {
					outText, outKB = text, kb
				} else {
					outText, outKB = b.renderStats(updated, sess)
				}
			}
		} else if subjID, err := strconv.Atoi(parts[1]); err == nil {
			if d, err := b.readDiary(); err == nil {
				text, kb, ok := b.renderSubjectCard(d, sess, subjID)
				if !ok {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderStats(d, sess)
					break
				}
				outText, outKB = text, kb
			}
		}

	case "calc":
		if len(parts) < 2 {
			return
		}
		d, err := b.readDiary()
		if err != nil {
			failSave(err)
			return
		}
		switch parts[1] {
		case "sp":
			page := 0
			if len(parts) >= 3 {
				page, _ = strconv.Atoi(parts[2])
			}
			outText, outKB = b.renderCalcSubjPicker(d, page)
		case "s":
			if len(parts) >= 3 {
				if subjID, err := strconv.Atoi(parts[2]); err == nil {
					sess.calc = calcDraft{subjectID: subjID}
					outText, outKB = b.renderCalc(d, sess)
				}
			}
		case "a":
			if len(parts) >= 3 {
				if val100, err := strconv.Atoi(parts[2]); err == nil && sess.calc.subjectID > 0 {
					spec := d.EffectiveYearConfig(clampSessionPeriod(d, sess)).ScaleSpec()
					if val100 >= spec.Min100 && val100 <= spec.Max100 {
						sess.calc.simGrades = append(sess.calc.simGrades, domain.SimulatedGrade{Value100: val100, Weight: 1.0})
					} else {
						toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					}
					outText, outKB = b.renderCalc(d, sess)
				}
			}
		case "clr":
			sess.calc.simGrades = nil
			outText, outKB = b.renderCalc(d, sess)
		}

	case "td":
		if len(parts) >= 3 && parts[1] == "hw" {
			hwID, err := strconv.Atoi(parts[2])
			if err != nil || hwID <= 0 {
				return
			}
			now := b.now()
			found := false
			updated, mutErr := b.mutateDiary("Complete homework", func(d *domain.Diary) error {
				hw, ok := d.GetHomeworkByID(hwID)
				if !ok || hw.AcademicYear != d.ActiveYear() {
					return nil
				}
				found = true
				_, _, _ = d.ToggleHomeworkByID(hwID, now)
				return nil
			})
			if mutErr != nil {
				failSave(mutErr)
				return
			}
			tr := i18n.Get(updated.Settings.Language)
			if !found {
				toast = tr.Bot.ErrNotFound
			} else {
				toast = tr.Homework.StatusToggled
			}
			outText, outKB = b.renderToday(updated, sess.includeDrafts)
		}

	case "fo":
		if len(parts) < 2 {
			return
		}
		now := b.now()
		var updated *domain.Diary
		var mutErr error
		switch parts[1] {
		case "start":
			updated, mutErr = b.mutateDiary("Pomodoro start", func(d *domain.Diary) error {
				service.StartTimer(d, b.cfg.PomodoroPresets, -1, "", "", 0, "", now)
				return nil
			})
		case "p":
			pIdx := 0
			if len(parts) >= 3 {
				if idx, err := strconv.Atoi(parts[2]); err == nil && idx >= 0 {
					pIdx = idx
				}
			}
			updated, mutErr = b.mutateDiary("Pomodoro start preset", func(d *domain.Diary) error {
				service.StartTimer(d, b.cfg.PomodoroPresets, pIdx, "", "", 0, "", now)
				return nil
			})
		case "s":
			if len(parts) >= 3 {
				if subjID, err := strconv.Atoi(parts[2]); err == nil && subjID > 0 {
					updated, mutErr = b.mutateDiary("Pomodoro start subject", func(d *domain.Diary) error {
						sm, ok := d.GetSubjectByID(subjID)
						if !ok || sm.AcademicYear != d.ActiveYear() {
							return service.ErrNotFound
						}
						if d.ActiveTimer != nil && d.ActiveTimer.Running && d.ActiveTimer.Subject != sm.Name {
							return nil
						}
						presetIdx := 0
						if d.ActiveTimer != nil && !d.ActiveTimer.Running && d.ActiveTimer.RemainingSec > 0 && d.ActiveTimer.Subject == sm.Name {
							presetIdx = -1
						}
						service.StartTimer(d, b.cfg.PomodoroPresets, presetIdx, sm.Name, "", 0, "", now)
						return nil
					})
					if errors.Is(mutErr, service.ErrNotFound) {
						toast = i18n.Get(b.diaryLang()).Bot.ErrNotFound
						mutErr = nil
					}
				}
			}
		case "pause":
			updated, mutErr = b.mutateDiary("Pomodoro pause", func(d *domain.Diary) error {
				service.PauseTimer(d, now)
				return nil
			})
		case "reset":
			updated, mutErr = b.mutateDiary("Pomodoro reset", func(d *domain.Diary) error {
				service.ResetTimer(d, now)
				return nil
			})
		case "done":
			updated, mutErr = b.mutateDiary("Pomodoro finish", func(d *domain.Diary) error {
				service.FinishTimer(d, b.cfg.PomodoroPresets, "Pomodoro (TG)", now)
				return nil
			})
		}
		if mutErr != nil {
			failSave(mutErr)
			return
		}
		if updated != nil {
			outText, outKB = b.renderFocus(updated)
		}

	case "rv":
		if len(parts) < 3 {
			return
		}
		cardID, err := strconv.Atoi(parts[2])
		if err != nil {
			return
		}
		switch parts[1] {
		case "rev":
			sess.review.cardID = cardID
			sess.review.revealed = true
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderReview(d, sess)
			}
		case "ca": // Cram Again: move card to tail of non-destructive queue (SM-2 schedule untouched).
			if sess.review.cram && len(sess.review.cramQueue) > 0 {
				var rest []int
				found := false
				for _, id := range sess.review.cramQueue {
					if id == cardID && !found {
						found = true
						continue
					}
					rest = append(rest, id)
				}
				if found {
					sess.review.cramQueue = append(rest, cardID)
				}
				sess.review.cardID = 0
				sess.review.revealed = false
				if d, err := b.readDiary(); err == nil {
					toast = i18n.Get(d.Settings.Language).Bot.ReviewCramRequeued
					outText, outKB = b.renderReview(d, sess)
				}
			}
		case "cg": // Cram Got It: remove card from queue (SM-2 schedule untouched).
			if sess.review.cram && len(sess.review.cramQueue) > 0 {
				var rest []int
				for _, id := range sess.review.cramQueue {
					if id != cardID {
						rest = append(rest, id)
					}
				}
				sess.review.cramQueue = rest
				sess.review.cardID = 0
				sess.review.revealed = false
				if d, err := b.readDiary(); err == nil {
					outText, outKB = b.renderReview(d, sess)
				}
			}
		case "r":
			if len(parts) >= 4 {
				if rating, errR := strconv.Atoi(parts[3]); errR == nil {
					var ratedCard domain.ReviewCard
					var okRate bool
					updated, err := b.mutateDiary("SM-2 review", func(d *domain.Diary) error {
						c, ok := d.GetReviewCardByID(cardID)
						if !ok || c.AcademicYear != d.ActiveYear() {
							return nil
						}
						ratedCard, okRate = d.ReviewCardGrade(cardID, rating, b.now())
						return nil
					})
					if err != nil {
						failSave(err)
						return
					}
					if okRate {
						tr := i18n.Get(updated.Settings.Language)
						toast = fmt.Sprintf(tr.Review.StatusRatedFmt, ratedCard.IntervalDays, ratedCard.NextReview)
					}
					sess.review = reviewDraft{}
					outText, outKB = b.renderReview(updated, sess)
				}
			}
		}

	case "ra":
		if len(parts) < 2 {
			return
		}
		switch parts[1] {
		case "rem":
			sess.rem = remWizardDraft{}
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderRemSubjPicker(d, 0)
			}
		case "att":
			sess.att = attWizardDraft{}
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderAttSubjPicker(d, 0)
			}
		case "res":
			if len(parts) >= 3 {
				if remID, err := strconv.Atoi(parts[2]); err == nil {
					var okRes bool
					updated, err := b.mutateDiary("Resolve remark", func(d *domain.Diary) error {
						rm, ok := d.GetRemarkByID(remID)
						if !ok || rm.AcademicYear != d.ActiveYear() {
							return nil
						}
						okRes = d.ToggleRemarkResolvedByID(remID, b.now())
						return nil
					})
					if err != nil {
						failSave(err)
						return
					}
					tr := i18n.Get(updated.Settings.Language)
					if okRes {
						toast = tr.Grades.StatusRemarkRes
					} else {
						toast = tr.Bot.ErrNotFound
					}
					outText, outKB = b.renderRemarksAndAttendance(updated, sess)
				}
			}
		}

	case "rar":
		if len(parts) < 3 {
			return
		}
		d, err := b.readDiary()
		if err != nil {
			failSave(err)
			return
		}
		tr := i18n.Get(d.Settings.Language)
		switch parts[1] {
		case "sp":
			page, _ := strconv.Atoi(parts[2])
			outText, outKB = b.renderRemSubjPicker(d, page)
		case "s":
			if parts[2] == "new" {
				sess.awaiting = inputRemSubj
				outText = esc(tr.Bot.AskSubjectName)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:ra")}}}
			} else if subjID, err := strconv.Atoi(parts[2]); err == nil {
				subj, ok := d.GetSubjectByID(subjID)
				if !ok || subj.AcademicYear != d.ActiveYear() {
					toast = tr.Bot.SessionExpired
					outText, outKB = b.renderRemSubjPicker(d, 0)
					break
				}
				sess.rem.subject = subj.Name
				sess.awaiting = inputRemText
				outText = fmt.Sprintf("❗ <b>%s</b>\n%s", esc(subj.Name), esc(tr.Bot.AskRemarkText))
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:ra")}}}
			}
		}

	case "raa":
		if len(parts) < 2 {
			return
		}
		switch parts[1] {
		case "sp":
			page := 0
			if len(parts) >= 3 {
				page, _ = strconv.Atoi(parts[2])
			}
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderAttSubjPicker(d, page)
			}
		case "s":
			if len(parts) < 3 {
				return
			}
			d, err := b.readDiary()
			if err != nil {
				failSave(err)
				return
			}
			tr := i18n.Get(d.Settings.Language)
			if parts[2] == "new" {
				sess.awaiting = inputAttSubj
				outText = esc(tr.Bot.AskSubjectName)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:ra")}}}
			} else if subjID, err := strconv.Atoi(parts[2]); err == nil {
				subj, ok := d.GetSubjectByID(subjID)
				if !ok || subj.AcademicYear != d.ActiveYear() {
					toast = tr.Bot.SessionExpired
					outText, outKB = b.renderAttSubjPicker(d, 0)
					break
				}
				sess.att = attWizardDraft{subject: subj.Name}
				outText, outKB = b.renderAttKindPicker(d, sess)
			}
		case "k":
			if len(parts) >= 3 {
				d, err := b.readDiary()
				if err != nil {
					failSave(err)
					return
				}
				if sess.att.subject == "" {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderAttSubjPicker(d, 0)
					break
				}
				sess.att.kind = domain.NormalizeAttendanceKind(parts[2])
				outText, outKB = b.renderAttLessonsPicker(d, sess)
			}
		case "n":
			if len(parts) >= 3 {
				d, err := b.readDiary()
				if err != nil {
					failSave(err)
					return
				}
				if sess.att.subject == "" || sess.att.kind == "" {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderAttSubjPicker(d, 0)
					break
				}
				if n, err := strconv.Atoi(parts[2]); err == nil && n >= 1 && n <= 10 {
					sess.att.lessons = n
					sess.awaiting = inputAttReason
					outText, outKB = b.renderAttReasonPrompt(d)
				}
			}
		case "skip":
			if strings.TrimSpace(sess.att.subject) == "" || strings.TrimSpace(sess.att.kind) == "" {
				if d, err := b.readDiary(); err == nil {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderRemarksAndAttendance(d, sess)
				}
				break
			}
			draft := sess.att
			now := b.now()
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
					Date:    now,
				}, now)
				return nil
			})
			if err != nil {
				failSave(err)
				return
			}
			sess.att = attWizardDraft{}
			tr := i18n.Get(updated.Settings.Language)
			toast = fmt.Sprintf(tr.Attendance.StatusAdded, tr.FormatAttendanceKind(draft.kind), max(1, draft.lessons), draft.subject)
			outText, outKB = b.renderRemarksAndAttendance(updated, sess)
		}

	case "cfg":
		if len(parts) < 2 {
			return
		}
		switch parts[1] {
		case "lang":
			var nextLang string
			updated, err := b.mutateDiary("Switch language", func(d *domain.Diary) error {
				nextLang = i18n.NextLang(d.Settings.Language)
				d.Settings.Language = nextLang
				return nil
			})
			if err != nil {
				failSave(err)
				return
			}
			syncCmdLang = nextLang
			outText, outKB = b.renderSettings(updated, sess)

		case "drafts":
			sess.includeDrafts = !sess.includeDrafts
			b.saveSessionPrefs(chatID, sess)
			if d, err := b.readDiary(); err == nil {
				if len(parts) >= 3 && parts[2] == "st" {
					outText, outKB = b.renderStats(d, sess)
				} else {
					outText, outKB = b.renderSettings(d, sess)
				}
			}

		case "rem":
			// When muted, unmute first instead of inverting reminders_enabled to OFF.
			if b.isMuted(b.now()) {
				b.setMutedUntil(time.Time{})
				if !b.remindersEnabled() {
					b.toggleRemindersEnabled()
				}
				if d, err := b.readDiary(); err == nil {
					toast = i18n.Get(d.Settings.Language).Bot.MuteOff
					outText, outKB = b.renderSettings(d, sess)
				}
			} else {
				b.toggleRemindersEnabled()
				if d, err := b.readDiary(); err == nil {
					outText, outKB = b.renderSettings(d, sess)
				}
			}

		case "mute24":
			until := b.now().Add(24 * time.Hour)
			b.setMutedUntil(until)
			if d, err := b.readDiary(); err == nil {
				tr := i18n.Get(d.Settings.Language)
				toast = fmt.Sprintf(tr.Bot.MuteSetFmt, until.Format("2006-01-02 15:04"))
				outText, outKB = b.renderSettings(d, sess)
			}

		case "unpair":
			if b.auth.IsStaticAllowed(cq.From.ID) {
				tr := i18n.Get(b.diaryLang())
				toast = tr.Bot.UnpairStaticNote
				showAlert = true
				return
			}
			if d, err := b.readDiary(); err == nil {
				outText, outKB = b.renderUnpairConfirm(d)
			}

		case "unpairok":
			if b.auth.IsStaticAllowed(cq.From.ID) {
				tr := i18n.Get(b.diaryLang())
				toast = tr.Bot.UnpairStaticNote
				showAlert = true
				return
			}
			doneMsg := i18n.Get(b.diaryLang()).Bot.UnpairDone
			if err := b.auth.Unpair(cq.From.ID); err != nil {
				failSave(err)
				return
			}
			b.sessions.Delete(chatID)
			_ = b.client.EditMessageText(ctx, chatID, msgID, esc(doneMsg), nil)
			return
		}
	}

	if outText != "" {
		_ = b.sendOrEditMenu(ctx, chatID, sess, outText, outKB, false)
	}
	if syncCmdLang != "" {
		b.syncCommands(ctx, syncCmdLang)
	}
}
