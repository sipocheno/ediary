package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/quickcmd"
	"ediary/internal/storage"
)

func parseSlashCommand(text string) (cmd, args string, isSlash bool) {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "/") {
		return "", "", false
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return "", "", false
	}
	head := strings.TrimPrefix(fields[0], "/")
	if at := strings.IndexByte(head, '@'); at > 0 {
		head = head[:at]
	}
	cmd = strings.ToLower(strings.TrimSpace(head))
	rest := strings.TrimSpace(strings.TrimPrefix(trimmed, fields[0]))
	return cmd, rest, cmd != ""
}

func (b *Bot) handleMessage(ctx context.Context, msg *Message) {
	if msg == nil || msg.From == nil {
		return
	}
	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return
	}

	cmd, args, isSlash := parseSlashCommand(text)

	// Unauthorized users: only /pair works while a pairing code is active; everything else is silently ignored.
	if !b.auth.IsAuthorized(msg.From.ID) {
		if isSlash && cmd == "pair" && b.auth.HasActivePairFlow() {
			b.handlePairCommand(ctx, msg, args)
		}
		return
	}

	b.auth.EnsureChatRecorded(*msg.From, msg.Chat.ID)
	sess, _ := b.sessions.Get(msg.Chat.ID)

	if !isSlash {
		if sess.awaiting != inputNone {
			b.handleTextInput(ctx, msg, sess)
		}
		return
	}

	wasAwaiting := sess.awaiting != inputNone
	sess.clearInput()

	var (
		outText  string
		outKB    *InlineKeyboardMarkup
		useMenu  bool
		forceNew bool
	)

	switch cmd {
	case "pair":
		tr := i18n.Get(b.diaryLang())
		outText = esc(tr.Bot.PairAlready)

	case "unpair":
		if b.auth.IsStaticAllowed(msg.From.ID) {
			tr := i18n.Get(b.diaryLang())
			outText = esc(tr.Bot.UnpairStaticNote)
		} else {
			_ = b.withDiary(false, func(d *domain.Diary) error {
				outText, outKB = b.renderUnpairConfirm(d)
				return nil
			})
			useMenu = true
			forceNew = true
		}

	case "cancel":
		_ = b.withDiary(false, func(d *domain.Diary) error {
			tr := i18n.Get(d.Settings.Language)
			if wasAwaiting {
				homeText, homeKB := b.renderHome(d, sess)
				outText = esc(tr.Bot.ActionCanceled) + "\n\n" + homeText
				outKB = homeKB
				useMenu = true
			} else {
				outText = esc(tr.Bot.ActionCanceled)
			}
			return nil
		})

	case "start", "menu":
		_ = b.withDiary(false, func(d *domain.Diary) error {
			outText, outKB = b.renderHome(d, sess)
			return nil
		})
		useMenu = true
		forceNew = true

	case "now":
		_ = b.withDiary(false, func(d *domain.Diary) error {
			outText, outKB = b.renderNow(d, sess)
			return nil
		})
		useMenu = true
		forceNew = true

	case "today":
		_ = b.withDiary(false, func(d *domain.Diary) error {
			outText, outKB = b.renderToday(d, sess.includeDrafts)
			return nil
		})
		useMenu = true
		forceNew = true

	case "stats":
		b.handleStatsCommand(ctx, msg.Chat.ID, sess, args)
		return

	case "calc":
		b.handleCalcCommand(ctx, msg.Chat.ID, sess, args)
		return

	case "focus":
		_ = b.withDiary(false, func(d *domain.Diary) error {
			outText, outKB = b.renderFocus(d)
			return nil
		})
		useMenu = true
		forceNew = true

	case "review":
		sess.review = reviewDraft{}
		_ = b.withDiary(false, func(d *domain.Diary) error {
			outText, outKB = b.renderReview(d, sess)
			return nil
		})
		useMenu = true
		forceNew = true

	case "export":
		b.handleExportCommand(ctx, msg.Chat.ID, sess, args)
		return

	case "mute":
		b.handleMuteCommand(ctx, msg.Chat.ID, args)
		return

	case "add", "grade", "оценка",
		"hw", "дз",
		"exam", "экз", "экзамен",
		"lesson", "урок",
		"rem", "remark", "замечание",
		"att", "attend", "пропуск",
		"study", "focus_log", "фокус":
		b.handleQuickSlashCommand(ctx, msg.Chat.ID, sess, text)
		return

	default:
		tr := i18n.Get(b.diaryLang())
		outText = esc(tr.Bot.UnknownCmd)
		outKB = &InlineKeyboardMarkup{
			InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.OpenMenuBtn, "nav:home")}},
		}
	}

	if outText == "" {
		return
	}
	if useMenu {
		_ = b.sendOrEditMenu(ctx, msg.Chat.ID, sess, outText, outKB, forceNew)
	} else {
		_, _ = b.client.SendMessage(ctx, msg.Chat.ID, outText, outKB)
	}
}

func (b *Bot) handlePairCommand(ctx context.Context, msg *Message, args string) {
	tr := i18n.Get(b.diaryLang())

	code := strings.TrimSpace(args)
	if code == "" {
		_, _ = b.client.SendMessage(ctx, msg.Chat.ID, esc(tr.Bot.PairUsage), nil)
		return
	}

	res, triesLeft, err := b.auth.VerifyAndPair(*msg.From, msg.Chat.ID, code)
	if err != nil {
		fmt.Fprintf(b.stderr, "Pairing storage error: %v\n", err)
		return
	}

	switch res {
	case pairResultOK:
		sess, _ := b.sessions.Get(msg.Chat.ID)
		var welcome string
		var homeKB *InlineKeyboardMarkup
		_ = b.withDiary(false, func(d *domain.Diary) error {
			homeText, kb := b.renderHome(d, sess)
			welcome = esc(tr.Bot.PairOK) + "\n\n" + homeText
			homeKB = kb
			return nil
		})
		if welcome != "" {
			_ = b.sendOrEditMenu(ctx, msg.Chat.ID, sess, welcome, homeKB, true)
		}
	case pairResultInvalid:
		_, _ = b.client.SendMessage(ctx, msg.Chat.ID, esc(fmt.Sprintf(tr.Bot.PairInvalidFmt, triesLeft)), nil)
	case pairResultExpired:
		_, _ = b.client.SendMessage(ctx, msg.Chat.ID, esc(tr.Bot.PairExpired), nil)
	case pairResultLocked:
		_, _ = b.client.SendMessage(ctx, msg.Chat.ID, esc(tr.Bot.PairLocked), nil)
	}
}

func findSubjectByQuery(d *domain.Diary, q string) (domain.Subject, bool) {
	q = strings.TrimSpace(q)
	if q == "" {
		return domain.Subject{}, false
	}
	subjs := d.SubjectsForActiveYear()
	lowQ := strings.ToLower(q)
	for _, s := range subjs {
		if strings.EqualFold(s.Name, q) {
			return s, true
		}
	}
	for _, s := range subjs {
		if strings.HasPrefix(strings.ToLower(s.Name), lowQ) {
			return s, true
		}
	}
	for _, s := range subjs {
		if strings.Contains(strings.ToLower(s.Name), lowQ) {
			return s, true
		}
	}
	return domain.Subject{}, false
}

func (b *Bot) handleStatsCommand(ctx context.Context, chatID int64, sess *chatSession, subjectQuery string) {
	q := strings.TrimSpace(subjectQuery)
	var (
		outText string
		outKB   *InlineKeyboardMarkup
		useMenu bool
	)

	_ = b.withDiary(false, func(d *domain.Diary) error {
		tr := i18n.Get(d.Settings.Language)
		if q == "" {
			outText, outKB = b.renderStats(d, sess)
			useMenu = true
			return nil
		}

		subj, ok := findSubjectByQuery(d, q)
		if !ok {
			outText = esc(tr.Bot.ErrNotFound)
			outKB = &InlineKeyboardMarkup{
				InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnStats, fmt.Sprintf("nav:st:%d", sess.period))}},
			}
			return nil
		}

		text, kb, okCard := b.renderSubjectCard(d, sess, subj.ID)
		if okCard {
			outText, outKB = text, kb
			useMenu = true
		}
		return nil
	})

	if outText == "" {
		return
	}
	if useMenu {
		_ = b.sendOrEditMenu(ctx, chatID, sess, outText, outKB, true)
	} else {
		_, _ = b.client.SendMessage(ctx, chatID, outText, outKB)
	}
}

func (b *Bot) handleCalcCommand(ctx context.Context, chatID int64, sess *chatSession, subjectQuery string) {
	q := strings.TrimSpace(subjectQuery)
	var outText string
	var outKB *InlineKeyboardMarkup

	_ = b.withDiary(false, func(d *domain.Diary) error {
		if q != "" {
			if subj, ok := findSubjectByQuery(d, q); ok {
				sess.calc = calcDraft{subjectID: subj.ID}
				outText, outKB = b.renderCalc(d, sess)
				return nil
			}
		}
		sess.calc = calcDraft{}
		outText, outKB = b.renderCalcSubjPicker(d, 0)
		return nil
	})
	if outText != "" {
		_ = b.sendOrEditMenu(ctx, chatID, sess, outText, outKB, true)
	}
}

func (b *Bot) handleExportCommand(ctx context.Context, chatID int64, sess *chatSession, rawFormat string) {
	format := strings.ToLower(strings.TrimSpace(rawFormat))
	var (
		tr       i18n.Catalog
		data     []byte
		filename string
		errExp   error
	)
	_ = b.withDiary(false, func(d *domain.Diary) error {
		tr = i18n.Get(d.Settings.Language)
		if format == "" {
			return nil
		}
		data, filename, _, errExp = storage.ExportBytes(d, format, storage.ExportOptions{
			Period:                  sess.period,
			IncludeDrafts:           sess.includeDrafts,
			AttendanceWarnThreshold: b.cfg.AttendanceWarnThreshold,
			Now:                     b.now(),
		}, tr)
		return nil
	})

	if format == "" || errExp != nil {
		msg := esc(tr.Bot.ExportUsage)
		if errExp != nil {
			msg = fmt.Sprintf(tr.Bot.InvalidInputFmt, esc(errExp.Error()))
		}
		_, _ = b.client.SendMessage(ctx, chatID, msg, nil)
		return
	}

	caption := fmt.Sprintf(tr.Bot.ExportSentFmt, esc(strings.ToUpper(format)))
	if _, err := b.client.SendDocument(ctx, chatID, filename, data, caption); err != nil {
		fmt.Fprintf(b.stderr, "Bot sendDocument error: %v\n", err)
		_, _ = b.client.SendMessage(ctx, chatID, esc(tr.Bot.ErrSaveFailed), nil)
	}
}

func (b *Bot) handleMuteCommand(ctx context.Context, chatID int64, rawArg string) {
	tr := i18n.Get(b.diaryLang())
	arg := strings.ToLower(strings.TrimSpace(rawArg))

	if arg == "off" || arg == "0" || arg == "выкл" {
		b.setMutedUntil(time.Time{})
		_, _ = b.client.SendMessage(ctx, chatID, esc(tr.Bot.MuteOff), nil)
		return
	}

	dur := 24 * time.Hour
	if arg != "" {
		if parsed, err := time.ParseDuration(arg); err == nil && parsed > 0 && parsed <= 30*24*time.Hour {
			dur = parsed
		} else if strings.HasSuffix(arg, "d") {
			if days, errD := time.ParseDuration(strings.TrimSuffix(arg, "d") + "h"); errD == nil && days > 0 {
				dur = min(30*24*time.Hour, days*24)
			}
		}
	}

	until := b.now().In(time.Local).Add(dur)
	b.setMutedUntil(until)
	_, _ = b.client.SendMessage(ctx, chatID, esc(fmt.Sprintf(tr.Bot.MuteSetFmt, until.Format("2006-01-02 15:04"))), nil)
}

func (b *Bot) handleQuickSlashCommand(ctx context.Context, chatID int64, sess *chatSession, rawText string) {
	now := b.now()
	var parsed quickcmd.Command
	var hint string
	var ok bool
	var lang string
	var frozenWarn string

	_ = b.withDiary(false, func(d *domain.Diary) error {
		lang = d.Settings.Language
		tr := i18n.Get(lang)
		parsed, hint, ok = quickcmd.Parse(rawText, quickcmd.Options{
			GradingScale:      d.ActiveYearConfig().GradingScale,
			Subjects:          d.UniqueSubjects(),
			DefaultExamKind:   tr.Nav.DefaultKind,
			WeightForCategory: b.cfg.DefaultWeightForCategory,
			Now:               now,
			Catalog:           tr,
			AllowBareVerb:     true,
		})
		// Bug #20 fix: block adding grades directly into a frozen period via /add.
		if ok && parsed.Kind == quickcmd.KindGrade {
			year, targetP := quickcmd.ResolveTargetPeriod(d, quickcmd.ApplyOptions{Period: sess.period, Now: now})
			if d.IsPeriodFrozenForYear(year, targetP) {
				frozenWarn = fmt.Sprintf(tr.Bot.FrozenPeriodWarn, tr.PeriodLabel(targetP, d.YearConfigFor(year).PeriodMode))
			}
		}
		return nil
	})

	if !ok {
		if hint != "" {
			_, _ = b.client.SendMessage(ctx, chatID, "<code>"+esc(hint)+"</code>", nil)
		}
		return
	}
	if frozenWarn != "" {
		_, _ = b.client.SendMessage(ctx, chatID, esc(frozenWarn), nil)
		return
	}

	var outText string
	var outKB *InlineKeyboardMarkup
	err := b.withDiaryLabeled(true, parsed.Preview, func(d *domain.Diary) error {
		tr := i18n.Get(d.Settings.Language)
		res := quickcmd.Apply(d, parsed, quickcmd.ApplyOptions{
			Period:  sess.period,
			Now:     now,
			Catalog: tr,
		})

		if parsed.Kind == quickcmd.KindGrade {
			outText, outKB = b.renderGradeSaved(d, sess, res.ID, parsed.Subject, parsed.Value100, parsed.Weight, res.Period)
			return nil
		}

		outText = "✅ " + esc(res.StatusMessage)
		outKB = &InlineKeyboardMarkup{
			InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.OpenMenuBtn, "nav:home")}},
		}
		return nil
	})
	if err != nil {
		fmt.Fprintf(b.stderr, "Bot save error: %v\n", err)
		tr := i18n.Get(lang)
		_, _ = b.client.SendMessage(ctx, chatID, esc(tr.Bot.ErrSaveFailed), nil)
		return
	}

	if outText != "" {
		_ = b.sendOrEditMenu(ctx, chatID, sess, outText, outKB, true)
	}
}
