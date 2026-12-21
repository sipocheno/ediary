package bot

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/quickcmd"
)

func (b *Bot) handleCallback(ctx context.Context, cq *CallbackQuery) {
	// Silently ignore callbacks from unauthorized users.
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
	b.auth.EnsureChatRecorded(cq.From, chatID)

	sess, _ := b.sessions.Get(chatID)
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
		_ = b.withDiary(false, func(d *domain.Diary) error {
			tr := i18n.Get(d.Settings.Language)
			switch parts[1] {
			case "home":
				outText, outKB = b.renderHome(d, sess)
			case "now":
				outText, outKB = b.renderNow(d, sess)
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
						sess.period = per
					}
				}
				outText, outKB = b.renderStats(d, sess)
			case "ra":
				outText, outKB = b.renderRemarksAndAttendance(d, sess)
			case "cfg":
				outText, outKB = b.renderSettings(d, sess)
			default:
				toast = tr.Bot.ErrNotFound
			}
			return nil
		})

	case "ga":
		if len(parts) < 2 {
			return
		}
		switch parts[1] {
		case "start":
			_ = b.withDiary(false, func(d *domain.Diary) error {
				yc := d.ActiveYearConfig()
				p := sess.period
				if p < 1 || p > yc.PeriodCount() {
					p = domain.DefaultPeriod(b.now(), yc.PeriodMode)
				}
				sess.grade = gradeWizardDraft{weight: 1.0, period: p}
				outText, outKB = b.renderGradeSubjStep(d, sess, 0)
				return nil
			})

		case "sp":
			page := 0
			if len(parts) >= 3 {
				page, _ = strconv.Atoi(parts[2])
			}
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderGradeSubjStep(d, sess, page)
				return nil
			})

		case "s":
			if len(parts) < 3 {
				return
			}
			if parts[2] == "new" {
				sess.awaiting = inputGradeSubj
				_ = b.withDiary(false, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					outText = esc(tr.Bot.AskSubjectName)
					outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "ga:start")}}}
					return nil
				})
			} else if idx, err := strconv.Atoi(parts[2]); err == nil {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					subj, ok := sess.subjectAt(idx)
					if !ok {
						toast = tr.Bot.SessionExpired
						outText, outKB = b.renderGradeSubjStep(d, sess, 0)
						return nil
					}
					yc := d.ActiveYearConfig()
					p := sess.period
					if p < 1 || p > yc.PeriodCount() {
						p = domain.DefaultPeriod(b.now(), yc.PeriodMode)
					}
					sess.grade = gradeWizardDraft{subject: subj, weight: 1.0, period: p}
					outText, outKB = b.renderGradeValStep(d, sess)
					return nil
				})
			}

		case "v":
			if len(parts) < 3 {
				return
			}
			if parts[2] == "custom" {
				if sess.grade.subject == "" {
					_ = b.withDiary(false, func(d *domain.Diary) error {
						toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
						outText, outKB = b.renderGradeSubjStep(d, sess, 0)
						return nil
					})
					break
				}
				sess.awaiting = inputGradeVal
				_ = b.withDiary(false, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					scale := d.ActiveYearConfig().GradingScale
					outText = esc(fmt.Sprintf(tr.Bot.AskCustomGradeFmt, domain.FormatScaleRange(scale)))
					outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "ga:start")}}}
					return nil
				})
			} else if val, err := strconv.Atoi(parts[2]); err == nil {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					if sess.grade.subject == "" {
						toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
						outText, outKB = b.renderGradeSubjStep(d, sess, 0)
						return nil
					}
					sess.grade.value = val
					sess.grade.hasValue = true
					outText, outKB = b.renderGradeOptsStep(d, sess)
					return nil
				})
			}

		case "w":
			if len(parts) >= 4 {
				if sess.grade.subject == "" || !sess.grade.hasValue {
					_ = b.withDiary(false, func(d *domain.Diary) error {
						toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
						outText, outKB = b.renderGradeSubjStep(d, sess, 0)
						return nil
					})
					break
				}
				cat := domain.NormalizeGradeCategory(parts[2])
				w100, _ := strconv.Atoi(parts[3])
				sess.grade.category = cat
				if w100 > 0 {
					sess.grade.weight = domain.NormalizeWeight(float64(w100) / 100.0)
				}
				_ = b.withDiary(false, func(d *domain.Diary) error {
					outText, outKB = b.renderGradeOptsStep(d, sess)
					return nil
				})
			}

		case "draft":
			if sess.grade.subject == "" || !sess.grade.hasValue {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderGradeSubjStep(d, sess, 0)
					return nil
				})
				break
			}
			sess.grade.draft = !sess.grade.draft
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderGradeOptsStep(d, sess)
				return nil
			})

		case "per":
			if sess.grade.subject == "" || !sess.grade.hasValue {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderGradeSubjStep(d, sess, 0)
					return nil
				})
				break
			}
			_ = b.withDiary(false, func(d *domain.Diary) error {
				maxP := d.ActiveYearConfig().PeriodCount()
				sess.grade.period = (sess.grade.period % maxP) + 1
				outText, outKB = b.renderGradeOptsStep(d, sess)
				return nil
			})

		case "comm":
			if sess.grade.subject == "" || !sess.grade.hasValue {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderGradeSubjStep(d, sess, 0)
					return nil
				})
				break
			}
			sess.awaiting = inputGradeComment
			_ = b.withDiary(false, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				outText = esc(tr.Bot.AskComment)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("ga:v:%d", sess.grade.value))}}}
				return nil
			})

		case "save":
			if sess.grade.subject == "" || !sess.grade.hasValue {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderHome(d, sess)
					return nil
				})
			} else {
				now := b.now()
				var addedID int
				if err := b.withDiary(true, func(d *domain.Diary) error {
					addedID = d.AddGrade(domain.GradeInput{
						Subject:  sess.grade.subject,
						Value:    sess.grade.value,
						Weight:   sess.grade.weight,
						Period:   sess.grade.period,
						Category: sess.grade.category,
						Comment:  sess.grade.comment,
						Draft:    sess.grade.draft,
						Date:     now,
					}, now)
					outText, outKB = b.renderGradeSaved(d, sess, addedID, sess.grade.subject, sess.grade.value, sess.grade.weight, sess.grade.period)
					return nil
				}); err != nil {
					failSave(err)
				}
			}

		case "undo":
			if len(parts) >= 3 {
				if id, err := strconv.Atoi(parts[2]); err == nil {
					if err := b.withDiary(true, func(d *domain.Diary) error {
						tr := i18n.Get(d.Settings.Language)
						if d.DeleteGradeByID(id, b.now()) {
							toast = tr.Bot.GradeUndone
						} else {
							toast = tr.Bot.GradeUndoMissing
						}
						outText, outKB = b.renderHome(d, sess)
						return nil
					}); err != nil {
						failSave(err)
					}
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
			_ = b.withDiary(false, func(d *domain.Diary) error {
				text, kb, ok := b.renderLessonCard(d, sess, lessonID)
				if !ok {
					toast = i18n.Get(d.Settings.Language).Bot.ErrNotFound
					outText, outKB = b.renderSchedule(d, sess)
					return nil
				}
				outText, outKB = text, kb
				return nil
			})

		case "par":
			if err := b.withDiary(true, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				nextP, ok := d.CycleLessonParityByID(lessonID, b.now())
				if !ok {
					toast = tr.Bot.ErrNotFound
					outText, outKB = b.renderSchedule(d, sess)
					return nil
				}
				toast = tr.Schedule.WeekParityLabels[nextP]
				outText, outKB, _ = b.renderLessonCard(d, sess, lessonID)
				return nil
			}); err != nil {
				failSave(err)
			}

		case "tm":
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderLessonTimePicker(d, sess, lessonID)
				return nil
			})

		case "ts":
			if len(parts) >= 4 {
				if slotIdx, err := strconv.Atoi(parts[3]); err == nil {
					if err := b.withDiary(true, func(d *domain.Diary) error {
						tr := i18n.Get(d.Settings.Language)
						l, ok := d.GetLessonByID(lessonID)
						if !ok || slotIdx < 0 || slotIdx >= len(d.BellSchedule) {
							toast = tr.Bot.ErrNotFound
							outText, outKB = b.renderSchedule(d, sess)
							return nil
						}
						d.UpdateLessonByID(lessonID, domain.LessonInput{
							Day:        l.Day,
							StartTime:  d.BellSchedule[slotIdx].StartTime,
							Subject:    l.Subject,
							Room:       l.Room,
							WeekParity: l.WeekParity,
						}, b.now())
						toast = tr.Bot.LessonUpdated
						outText, outKB, _ = b.renderLessonCard(d, sess, lessonID)
						return nil
					}); err != nil {
						failSave(err)
					}
				}
			}

		case "tc":
			sess.lesson.editID = lessonID
			sess.awaiting = inputLessonTime
			_ = b.withDiary(false, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				outText = esc(tr.Bot.AskTime)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("le:v:%d", lessonID))}}}
				return nil
			})

		case "rm":
			sess.lesson.editID = lessonID
			sess.awaiting = inputLessonRoom
			_ = b.withDiary(false, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				outText = esc(tr.Bot.AskRoom)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("le:v:%d", lessonID))}}}
				return nil
			})

		case "sb":
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderLessonSubjPicker(d, sess, lessonID, 0)
				return nil
			})

		case "sp":
			page := 0
			if len(parts) >= 4 {
				page, _ = strconv.Atoi(parts[3])
			}
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderLessonSubjPicker(d, sess, lessonID, page)
				return nil
			})

		case "sn":
			sess.lesson.editID = lessonID
			sess.awaiting = inputLessonSubj
			_ = b.withDiary(false, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				outText = esc(tr.Bot.AskSubjectName)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("le:v:%d", lessonID))}}}
				return nil
			})

		case "ss":
			if len(parts) >= 4 {
				if subjIdx, err := strconv.Atoi(parts[3]); err == nil {
					if err := b.withDiary(true, func(d *domain.Diary) error {
						tr := i18n.Get(d.Settings.Language)
						l, ok := d.GetLessonByID(lessonID)
						if !ok {
							toast = tr.Bot.ErrNotFound
							outText, outKB = b.renderSchedule(d, sess)
							return nil
						}
						subj, okS := sess.subjectAt(subjIdx)
						if !okS {
							toast = tr.Bot.SessionExpired
							outText, outKB = b.renderLessonSubjPicker(d, sess, lessonID, 0)
							return nil
						}
						d.UpdateLessonByID(lessonID, domain.LessonInput{
							Day:        l.Day,
							StartTime:  l.StartTime,
							Subject:    subj,
							Room:       l.Room,
							WeekParity: l.WeekParity,
						}, b.now())
						toast = tr.Bot.LessonUpdated
						outText, outKB, _ = b.renderLessonCard(d, sess, lessonID)
						return nil
					}); err != nil {
						failSave(err)
					}
				}
			}

		case "del":
			_ = b.withDiary(false, func(d *domain.Diary) error {
				text, kb, ok := b.renderLessonDeleteConfirm(d, lessonID)
				if !ok {
					toast = i18n.Get(d.Settings.Language).Bot.ErrNotFound
					outText, outKB = b.renderSchedule(d, sess)
					return nil
				}
				outText, outKB = text, kb
				return nil
			})

		case "delok":
			if err := b.withDiary(true, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				if d.DeleteLessonByID(lessonID, b.now()) {
					toast = tr.Bot.LessonDeleted
				} else {
					toast = tr.Bot.ErrNotFound
				}
				outText, outKB = b.renderSchedule(d, sess)
				return nil
			}); err != nil {
				failSave(err)
			}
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
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderLessonTimePicker(d, sess, 0)
				return nil
			})

		case "t":
			if len(parts) < 3 {
				return
			}
			if parts[2] == "custom" {
				sess.lesson.editID = 0
				sess.awaiting = inputLessonTime
				_ = b.withDiary(false, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					outText = esc(tr.Bot.AskTime)
					outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("nav:sc:%d:%d", sess.lesson.day, sess.schedParity))}}}
					return nil
				})
			} else if slotIdx, err := strconv.Atoi(parts[2]); err == nil {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					if slotIdx < 0 || slotIdx >= len(d.BellSchedule) {
						toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
						outText, outKB = b.renderLessonTimePicker(d, sess, 0)
						return nil
					}
					sess.lesson.startTime = d.BellSchedule[slotIdx].StartTime
					outText, outKB = b.renderLessonSubjPicker(d, sess, 0, 0)
					return nil
				})
			}

		case "sp":
			page := 0
			if len(parts) >= 3 {
				page, _ = strconv.Atoi(parts[2])
			}
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderLessonSubjPicker(d, sess, 0, page)
				return nil
			})

		case "s":
			if len(parts) < 3 {
				return
			}
			if parts[2] == "new" {
				if sess.lesson.startTime == "" {
					_ = b.withDiary(false, func(d *domain.Diary) error {
						toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
						outText, outKB = b.renderSchedule(d, sess)
						return nil
					})
					break
				}
				sess.lesson.editID = 0
				sess.awaiting = inputLessonSubj
				_ = b.withDiary(false, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					outText = esc(tr.Bot.AskSubjectName)
					outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("nav:sc:%d:%d", sess.lesson.day, sess.schedParity))}}}
					return nil
				})
			} else if idx, err := strconv.Atoi(parts[2]); err == nil {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					subj, ok := sess.subjectAt(idx)
					if !ok || sess.lesson.startTime == "" {
						toast = tr.Bot.SessionExpired
						outText, outKB = b.renderSchedule(d, sess)
						return nil
					}
					sess.lesson.subject = subj
					sess.lesson.editID = 0
					sess.awaiting = inputLessonRoom
					outText, outKB = b.renderLessonRoomStep(d, sess)
					return nil
				})
			}

		case "r":
			if len(parts) >= 3 && parts[2] == "skip" {
				if strings.TrimSpace(sess.lesson.subject) == "" || strings.TrimSpace(sess.lesson.startTime) == "" {
					_ = b.withDiary(false, func(d *domain.Diary) error {
						toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
						outText, outKB = b.renderSchedule(d, sess)
						return nil
					})
					break
				}
				now := b.now()
				if err := b.withDiary(true, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					d.AddLesson(domain.LessonInput{
						Day:        sess.lesson.day,
						StartTime:  sess.lesson.startTime,
						Subject:    sess.lesson.subject,
						Room:       "",
						WeekParity: sess.lesson.parity,
					}, now)
					sess.schedDay = sess.lesson.day
					toast = tr.Bot.LessonUpdated
					outText, outKB = b.renderSchedule(d, sess)
					return nil
				}); err != nil {
					failSave(err)
				}
			}
		}

	case "hw":
		if len(parts) < 2 {
			return
		}
		if parts[1] == "add" {
			sess.hw = hwWizardDraft{}
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderHWSubjPicker(d, sess, 0)
				return nil
			})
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
			_ = b.withDiary(false, func(d *domain.Diary) error {
				text, kb, ok := b.renderHomeworkCard(d, sess, hwID)
				if !ok {
					toast = i18n.Get(d.Settings.Language).Bot.ErrNotFound
					outText, outKB = b.renderHomeworks(d, sess)
					return nil
				}
				outText, outKB = text, kb
				return nil
			})

		case "done":
			now := b.now()
			if err := b.withDiary(true, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				hwBefore, existed := d.GetHomeworkByID(hwID)
				if !existed {
					toast = tr.Bot.ErrNotFound
					outText, outKB = b.renderHomeworks(d, sess)
					return nil
				}
				_, spawned, spawnedID := d.ToggleHomeworkByID(hwID, now)
				if spawned {
					if nextHW, ok := d.GetHomeworkByID(spawnedID); ok {
						toast = fmt.Sprintf(tr.Bot.HWSpawnedFmt, nextHW.DueDate)
					}
				} else if !hwBefore.Done {
					toast = fmt.Sprintf(tr.Bot.HWCompletedFmt, truncateRunes(hwBefore.Subject, 24))
				} else {
					toast = tr.Homework.StatusToggled
				}
				outText, outKB = b.renderHomeworks(d, sess)
				return nil
			}); err != nil {
				failSave(err)
			}

		case "prio":
			if err := b.withDiary(true, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				if d.ToggleHomeworkPriorityByID(hwID, b.now()) {
					toast = tr.Homework.StatusPrioToggled
					outText, outKB, _ = b.renderHomeworkCard(d, sess, hwID)
				} else {
					toast = tr.Bot.ErrNotFound
					outText, outKB = b.renderHomeworks(d, sess)
				}
				return nil
			}); err != nil {
				failSave(err)
			}

		case "sub":
			if len(parts) >= 4 {
				if subID, err := strconv.Atoi(parts[3]); err == nil {
					if err := b.withDiary(true, func(d *domain.Diary) error {
						tr := i18n.Get(d.Settings.Language)
						if d.ToggleSubtask(hwID, subID, b.now()) {
							toast = tr.Homework.StatusSubtaskToggled
							outText, outKB, _ = b.renderHomeworkCard(d, sess, hwID)
						} else {
							toast = tr.Bot.ErrNotFound
							outText, outKB = b.renderHomeworks(d, sess)
						}
						return nil
					}); err != nil {
						failSave(err)
					}
				}
			}

		case "addsub":
			sess.hw.subtaskHWID = hwID
			sess.awaiting = inputSubtaskTitle
			_ = b.withDiary(false, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				outText = esc(tr.Bot.AskSubtaskTitle)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("hw:v:%d", hwID))}}}
				return nil
			})

		case "del":
			if err := b.withDiary(true, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				if d.DeleteHomeworkByID(hwID, b.now()) {
					toast = tr.Bot.HWDeleted
				} else {
					toast = tr.Bot.ErrNotFound
				}
				outText, outKB = b.renderHomeworks(d, sess)
				return nil
			}); err != nil {
				failSave(err)
			}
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
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderHWSubjPicker(d, sess, page)
				return nil
			})

		case "s":
			if len(parts) < 3 {
				return
			}
			if parts[2] == "new" {
				sess.awaiting = inputHWSubj
				_ = b.withDiary(false, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					outText = esc(tr.Bot.AskSubjectName)
					outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:hw:0")}}}
					return nil
				})
			} else if idx, err := strconv.Atoi(parts[2]); err == nil {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					subj, ok := sess.subjectAt(idx)
					if !ok {
						toast = tr.Bot.SessionExpired
						outText, outKB = b.renderHWSubjPicker(d, sess, 0)
						return nil
					}
					sess.hw = hwWizardDraft{subject: subj}
					outText, outKB = b.renderHWDuePicker(d, sess)
					return nil
				})
			}

		case "d":
			if len(parts) < 3 {
				return
			}
			if sess.hw.subject == "" {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderHWSubjPicker(d, sess, 0)
					return nil
				})
				break
			}
			if parts[2] == "c" {
				sess.awaiting = inputHWDue
				_ = b.withDiary(false, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					outText = esc(tr.Bot.AskHWDate)
					outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:hw:0")}}}
					return nil
				})
			} else if days, err := strconv.Atoi(parts[2]); err == nil {
				sess.hw.dueDate = b.now().In(time.Local).AddDate(0, 0, days).Format("2006-01-02")
				sess.awaiting = inputHWTask
				_ = b.withDiary(false, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					outText = esc(tr.Bot.AskHWTask)
					outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:hw:0")}}}
					return nil
				})
			}

		case "prio":
			if sess.hw.subject == "" || sess.hw.task == "" {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderHomeworks(d, sess)
					return nil
				})
				break
			}
			sess.hw.priority = !sess.hw.priority
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderHWOptsStep(d, sess)
				return nil
			})

		case "rec":
			if sess.hw.subject == "" || sess.hw.task == "" {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderHomeworks(d, sess)
					return nil
				})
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
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderHWOptsStep(d, sess)
				return nil
			})

		case "save":
			if sess.hw.subject == "" || sess.hw.task == "" {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderHomeworks(d, sess)
					return nil
				})
			} else {
				now := b.now()
				if err := b.withDiary(true, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					d.AddHomework(domain.HomeworkInput{
						Subject:    sess.hw.subject,
						Task:       sess.hw.task,
						DueDate:    sess.hw.dueDate,
						Priority:   sess.hw.priority,
						Recurrence: sess.hw.recurrence,
					}, now)
					toast = fmt.Sprintf(tr.Homework.StatusAdded, sess.hw.subject)
					outText, outKB = b.renderHomeworks(d, sess)
					return nil
				}); err != nil {
					failSave(err)
				}
			}
		}

	case "ex":
		if len(parts) < 3 {
			return
		}
		exID, err := strconv.Atoi(parts[2])
		if err != nil {
			return
		}
		switch parts[1] {
		case "prep":
			if err := b.withDiary(true, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				if d.ToggleExamPreparedByID(exID, b.now()) {
					toast = tr.Bot.ExamToggled
				} else {
					toast = tr.Bot.ErrNotFound
				}
				outText, outKB = b.renderExams(d, sess)
				return nil
			}); err != nil {
				failSave(err)
			}
		case "del":
			if err := b.withDiary(true, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				if d.DeleteExamByID(exID, b.now()) {
					toast = tr.Bot.ExamDeleted
				} else {
					toast = tr.Bot.ErrNotFound
				}
				outText, outKB = b.renderExams(d, sess)
				return nil
			}); err != nil {
				failSave(err)
			}
		}

	case "scard":
		if len(parts) < 2 {
			return
		}
		if parts[1] == "del" && len(parts) >= 4 {
			subjIdx, errS := strconv.Atoi(parts[2])
			gradeID, errG := strconv.Atoi(parts[3])
			if errS == nil && errG == nil {
				if err := b.withDiary(true, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					if d.DeleteGradeByID(gradeID, b.now()) {
						toast = tr.Bot.GradeUndone
					} else {
						toast = tr.Bot.GradeUndoMissing
					}
					text, kb, ok := b.renderSubjectCard(d, sess, subjIdx)
					if !ok {
						outText, outKB = b.renderStats(d, sess)
						return nil
					}
					outText, outKB = text, kb
					return nil
				}); err != nil {
					failSave(err)
				}
			}
		} else if subjIdx, err := strconv.Atoi(parts[1]); err == nil {
			_ = b.withDiary(false, func(d *domain.Diary) error {
				text, kb, ok := b.renderSubjectCard(d, sess, subjIdx)
				if !ok {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderStats(d, sess)
					return nil
				}
				outText, outKB = text, kb
				return nil
			})
		}

	case "ra":
		if len(parts) < 2 {
			return
		}
		switch parts[1] {
		case "rem":
			sess.rem = remWizardDraft{}
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderRemSubjPicker(d, sess, 0)
				return nil
			})
		case "att":
			sess.att = attWizardDraft{}
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderAttSubjPicker(d, sess, 0)
				return nil
			})
		case "res":
			if len(parts) >= 3 {
				if remID, err := strconv.Atoi(parts[2]); err == nil {
					if err := b.withDiary(true, func(d *domain.Diary) error {
						tr := i18n.Get(d.Settings.Language)
						if d.ToggleRemarkResolvedByID(remID, b.now()) {
							toast = tr.Grades.StatusRemarkRes
						} else {
							toast = tr.Bot.ErrNotFound
						}
						outText, outKB = b.renderRemarksAndAttendance(d, sess)
						return nil
					}); err != nil {
						failSave(err)
					}
				}
			}
		}

	case "rar":
		if len(parts) < 3 {
			return
		}
		switch parts[1] {
		case "sp":
			page, _ := strconv.Atoi(parts[2])
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderRemSubjPicker(d, sess, page)
				return nil
			})
		case "s":
			if parts[2] == "new" {
				sess.awaiting = inputRemSubj
				_ = b.withDiary(false, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					outText = esc(tr.Bot.AskSubjectName)
					outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:ra")}}}
					return nil
				})
			} else if idx, err := strconv.Atoi(parts[2]); err == nil {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					subj, ok := sess.subjectAt(idx)
					if !ok {
						toast = tr.Bot.SessionExpired
						outText, outKB = b.renderRemSubjPicker(d, sess, 0)
						return nil
					}
					sess.rem.subject = subj
					sess.awaiting = inputRemText
					outText = fmt.Sprintf("❗ <b>%s</b>\n%s", esc(subj), esc(tr.Bot.AskRemarkText))
					outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:ra")}}}
					return nil
				})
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
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderAttSubjPicker(d, sess, page)
				return nil
			})
		case "s":
			if len(parts) < 3 {
				return
			}
			if parts[2] == "new" {
				sess.awaiting = inputAttSubj
				_ = b.withDiary(false, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					outText = esc(tr.Bot.AskSubjectName)
					outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:ra")}}}
					return nil
				})
			} else if idx, err := strconv.Atoi(parts[2]); err == nil {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					tr := i18n.Get(d.Settings.Language)
					subj, ok := sess.subjectAt(idx)
					if !ok {
						toast = tr.Bot.SessionExpired
						outText, outKB = b.renderAttSubjPicker(d, sess, 0)
						return nil
					}
					sess.att = attWizardDraft{subject: subj}
					outText, outKB = b.renderAttKindPicker(d, sess)
					return nil
				})
			}
		case "k":
			if len(parts) >= 3 {
				if sess.att.subject == "" {
					_ = b.withDiary(false, func(d *domain.Diary) error {
						toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
						outText, outKB = b.renderAttSubjPicker(d, sess, 0)
						return nil
					})
					break
				}
				sess.att.kind = domain.NormalizeAttendanceKind(parts[2])
				_ = b.withDiary(false, func(d *domain.Diary) error {
					outText, outKB = b.renderAttLessonsPicker(d, sess)
					return nil
				})
			}
		case "n":
			if len(parts) >= 3 {
				if sess.att.subject == "" || sess.att.kind == "" {
					_ = b.withDiary(false, func(d *domain.Diary) error {
						toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
						outText, outKB = b.renderAttSubjPicker(d, sess, 0)
						return nil
					})
					break
				}
				if n, err := strconv.Atoi(parts[2]); err == nil && n >= 1 && n <= 10 {
					sess.att.lessons = n
					sess.awaiting = inputAttReason
					_ = b.withDiary(false, func(d *domain.Diary) error {
						outText, outKB = b.renderAttReasonPrompt(d)
						return nil
					})
				}
			}
		case "skip":
			if strings.TrimSpace(sess.att.subject) == "" || strings.TrimSpace(sess.att.kind) == "" {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					toast = i18n.Get(d.Settings.Language).Bot.SessionExpired
					outText, outKB = b.renderRemarksAndAttendance(d, sess)
					return nil
				})
				break
			}
			now := b.now()
			if err := b.withDiary(true, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				yc := d.ActiveYearConfig()
				p := sess.period
				if p < 1 || p > yc.PeriodCount() {
					p = domain.DefaultPeriod(now, yc.PeriodMode)
				}
				d.AddAttendance(domain.AttendanceInput{
					Subject: sess.att.subject,
					Kind:    sess.att.kind,
					Lessons: max(1, sess.att.lessons),
					Period:  p,
					Date:    now,
				}, now)
				toast = fmt.Sprintf(tr.Attendance.StatusAdded, tr.FormatAttendanceKind(sess.att.kind), max(1, sess.att.lessons), sess.att.subject)
				outText, outKB = b.renderRemarksAndAttendance(d, sess)
				return nil
			}); err != nil {
				failSave(err)
			}
		}

	case "cfg":
		if len(parts) < 2 {
			return
		}
		switch parts[1] {
		case "lang":
			if err := b.withDiary(true, func(d *domain.Diary) error {
				next := i18n.NextLang(d.Settings.Language)
				d.Settings.Language = next
				syncCmdLang = next
				outText, outKB = b.renderSettings(d, sess)
				return nil
			}); err != nil {
				failSave(err)
			}
		case "drafts":
			sess.includeDrafts = !sess.includeDrafts
			_ = b.withDiary(false, func(d *domain.Diary) error {
				if len(parts) >= 3 && parts[2] == "st" {
					outText, outKB = b.renderStats(d, sess)
				} else {
					outText, outKB = b.renderSettings(d, sess)
				}
				return nil
			})
		case "rem":
			b.toggleRemindersEnabled()
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderSettings(d, sess)
				return nil
			})
		case "unpair":
			if b.auth.IsStaticAllowed(cq.From.ID) {
				tr := i18n.Get(b.diaryLang())
				toast = tr.Bot.UnpairStaticNote
				showAlert = true
				return
			}
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderUnpairConfirm(d)
				return nil
			})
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
		_ = b.withDiary(false, func(d *domain.Diary) error {
			sess.grade.subject = quickcmd.ResolveSubjectCasing(text, d.UniqueSubjects())
			outText, outKB = b.renderGradeValStep(d, sess)
			return nil
		})

	case inputGradeVal:
		_ = b.withDiary(false, func(d *domain.Diary) error {
			tr := i18n.Get(d.Settings.Language)
			scale := d.ActiveYearConfig().GradingScale
			val, ok := domain.ParseGradeValue(text, scale)
			if !ok {
				outText = fmt.Sprintf(tr.Bot.InvalidInputFmt, esc(fmt.Sprintf(tr.Errors.GradeRangeFmt, domain.FormatScaleRange(scale))))
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "ga:start")}}}
				return nil
			}
			sess.grade.value = val
			sess.grade.hasValue = true
			sess.clearInput()
			outText, outKB = b.renderGradeOptsStep(d, sess)
			return nil
		})

	case inputGradeComment:
		if text == "-" {
			sess.grade.comment = ""
		} else {
			sess.grade.comment = text
		}
		sess.clearInput()
		_ = b.withDiary(false, func(d *domain.Diary) error {
			outText, outKB = b.renderGradeOptsStep(d, sess)
			return nil
		})

	case inputLessonTime:
		parsed, err := time.Parse("15:04", text)
		if err != nil {
			_ = b.withDiary(false, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				outText = fmt.Sprintf(tr.Bot.InvalidInputFmt, esc(tr.Errors.TimeFormat))
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, fmt.Sprintf("nav:sc:%d:%d", sess.schedDay, sess.schedParity))}}}
				return nil
			})
		} else {
			hhmm := parsed.Format("15:04")
			sess.clearInput()
			if sess.lesson.editID > 0 {
				editID := sess.lesson.editID
				if err := b.withDiary(true, func(d *domain.Diary) error {
					l, ok := d.GetLessonByID(editID)
					if !ok {
						outText, outKB = b.renderSchedule(d, sess)
						return nil
					}
					d.UpdateLessonByID(editID, domain.LessonInput{
						Day: l.Day, StartTime: hhmm, Subject: l.Subject, Room: l.Room, WeekParity: l.WeekParity,
					}, now)
					outText, outKB, _ = b.renderLessonCard(d, sess, editID)
					return nil
				}); err != nil {
					failSave(err)
				}
			} else {
				sess.lesson.startTime = hhmm
				_ = b.withDiary(false, func(d *domain.Diary) error {
					outText, outKB = b.renderLessonSubjPicker(d, sess, 0, 0)
					return nil
				})
			}
		}

	case inputLessonSubj:
		sess.clearInput()
		if sess.lesson.editID > 0 {
			editID := sess.lesson.editID
			if err := b.withDiary(true, func(d *domain.Diary) error {
				l, ok := d.GetLessonByID(editID)
				if !ok {
					outText, outKB = b.renderSchedule(d, sess)
					return nil
				}
				subj := quickcmd.ResolveSubjectCasing(text, d.UniqueSubjects())
				d.UpdateLessonByID(editID, domain.LessonInput{
					Day: l.Day, StartTime: l.StartTime, Subject: subj, Room: l.Room, WeekParity: l.WeekParity,
				}, now)
				outText, outKB, _ = b.renderLessonCard(d, sess, editID)
				return nil
			}); err != nil {
				failSave(err)
			}
		} else {
			_ = b.withDiary(false, func(d *domain.Diary) error {
				sess.lesson.subject = quickcmd.ResolveSubjectCasing(text, d.UniqueSubjects())
				sess.awaiting = inputLessonRoom
				outText, outKB = b.renderLessonRoomStep(d, sess)
				return nil
			})
		}

	case inputLessonRoom:
		room := text
		if room == "-" {
			room = ""
		}
		sess.clearInput()
		if sess.lesson.editID > 0 {
			editID := sess.lesson.editID
			if err := b.withDiary(true, func(d *domain.Diary) error {
				l, ok := d.GetLessonByID(editID)
				if !ok {
					outText, outKB = b.renderSchedule(d, sess)
					return nil
				}
				d.UpdateLessonByID(editID, domain.LessonInput{
					Day: l.Day, StartTime: l.StartTime, Subject: l.Subject, Room: room, WeekParity: l.WeekParity,
				}, now)
				outText, outKB, _ = b.renderLessonCard(d, sess, editID)
				return nil
			}); err != nil {
				failSave(err)
			}
		} else {
			if strings.TrimSpace(sess.lesson.subject) == "" || strings.TrimSpace(sess.lesson.startTime) == "" {
				_ = b.withDiary(false, func(d *domain.Diary) error {
					outText, outKB = b.renderSchedule(d, sess)
					return nil
				})
				break
			}
			if err := b.withDiary(true, func(d *domain.Diary) error {
				d.AddLesson(domain.LessonInput{
					Day:        sess.lesson.day,
					StartTime:  sess.lesson.startTime,
					Subject:    sess.lesson.subject,
					Room:       room,
					WeekParity: sess.lesson.parity,
				}, now)
				sess.schedDay = sess.lesson.day
				outText, outKB = b.renderSchedule(d, sess)
				return nil
			}); err != nil {
				failSave(err)
			}
		}

	case inputHWSubj:
		sess.clearInput()
		_ = b.withDiary(false, func(d *domain.Diary) error {
			sess.hw = hwWizardDraft{subject: quickcmd.ResolveSubjectCasing(text, d.UniqueSubjects())}
			outText, outKB = b.renderHWDuePicker(d, sess)
			return nil
		})

	case inputHWDue:
		dueStr, ok := quickcmd.ParseRelativeDate(text, now)
		if !ok {
			_ = b.withDiary(false, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				outText = fmt.Sprintf(tr.Bot.InvalidInputFmt, esc(tr.Errors.DateFormat))
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:hw:0")}}}
				return nil
			})
		} else {
			sess.hw.dueDate = dueStr
			sess.awaiting = inputHWTask
			_ = b.withDiary(false, func(d *domain.Diary) error {
				tr := i18n.Get(d.Settings.Language)
				outText = esc(tr.Bot.AskHWTask)
				outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:hw:0")}}}
				return nil
			})
		}

	case inputHWTask:
		sess.hw.task = text
		sess.clearInput()
		_ = b.withDiary(false, func(d *domain.Diary) error {
			outText, outKB = b.renderHWOptsStep(d, sess)
			return nil
		})

	case inputSubtaskTitle:
		hwID := sess.hw.subtaskHWID
		sess.clearInput()
		if err := b.withDiary(true, func(d *domain.Diary) error {
			_, _ = d.AddSubtask(hwID, text, now)
			var ok bool
			outText, outKB, ok = b.renderHomeworkCard(d, sess, hwID)
			if !ok {
				outText, outKB = b.renderHomeworks(d, sess)
			}
			return nil
		}); err != nil {
			failSave(err)
		}

	case inputRemSubj:
		sess.awaiting = inputRemText
		_ = b.withDiary(false, func(d *domain.Diary) error {
			sess.rem.subject = quickcmd.ResolveSubjectCasing(text, d.UniqueSubjects())
			tr := i18n.Get(d.Settings.Language)
			outText = fmt.Sprintf("❗ <b>%s</b>\n%s", esc(sess.rem.subject), esc(tr.Bot.AskRemarkText))
			outKB = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnCancel, "nav:ra")}}}
			return nil
		})

	case inputRemText:
		sess.clearInput()
		if strings.TrimSpace(sess.rem.subject) == "" {
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderRemarksAndAttendance(d, sess)
				return nil
			})
			break
		}
		if err := b.withDiary(true, func(d *domain.Diary) error {
			yc := d.ActiveYearConfig()
			p := sess.period
			if p < 1 || p > yc.PeriodCount() {
				p = domain.DefaultPeriod(now, yc.PeriodMode)
			}
			d.AddRemark(domain.RemarkInput{
				Subject: sess.rem.subject,
				Period:  p,
				Text:    text,
				Date:    now,
			}, now)
			outText, outKB = b.renderRemarksAndAttendance(d, sess)
			return nil
		}); err != nil {
			failSave(err)
		}

	case inputAttSubj:
		sess.clearInput()
		_ = b.withDiary(false, func(d *domain.Diary) error {
			sess.att = attWizardDraft{subject: quickcmd.ResolveSubjectCasing(text, d.UniqueSubjects())}
			outText, outKB = b.renderAttKindPicker(d, sess)
			return nil
		})

	case inputAttReason:
		reason := text
		if reason == "-" {
			reason = ""
		}
		sess.clearInput()
		if strings.TrimSpace(sess.att.subject) == "" || strings.TrimSpace(sess.att.kind) == "" {
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderRemarksAndAttendance(d, sess)
				return nil
			})
			break
		}
		if err := b.withDiary(true, func(d *domain.Diary) error {
			yc := d.ActiveYearConfig()
			p := sess.period
			if p < 1 || p > yc.PeriodCount() {
				p = domain.DefaultPeriod(now, yc.PeriodMode)
			}
			d.AddAttendance(domain.AttendanceInput{
				Subject: sess.att.subject,
				Kind:    sess.att.kind,
				Lessons: max(1, sess.att.lessons),
				Period:  p,
				Reason:  reason,
				Date:    now,
			}, now)
			outText, outKB = b.renderRemarksAndAttendance(d, sess)
			return nil
		}); err != nil {
			failSave(err)
		}

	default:
		return
	}

	if outText != "" {
		// Clean up user's text prompt message when possible, then update the single menu message.
		if msg.MessageID > 0 {
			_ = b.client.DeleteMessage(ctx, chatID, msg.MessageID)
		}
		_ = b.sendOrEditMenu(ctx, chatID, sess, outText, outKB, false)
	}
}
