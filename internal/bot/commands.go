package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/quickcmd"
	"ediary/internal/service"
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
		} else if d, err := b.readDiary(); err == nil {
			outText, outKB = b.renderUnpairConfirm(d)
			useMenu = true
			forceNew = true
		}

	case "cancel":
		if d, err := b.readDiary(); err == nil {
			tr := i18n.Get(d.Settings.Language)
			if wasAwaiting {
				homeText, homeKB := b.renderHome(d, sess)
				outText = esc(tr.Bot.ActionCanceled) + "\n\n" + homeText
				outKB = homeKB
				useMenu = true
			} else {
				outText = esc(tr.Bot.ActionCanceled)
			}
		}

	case "start", "menu":
		if d, err := b.readDiary(); err == nil {
			outText, outKB = b.renderHome(d, sess)
			useMenu = true
			forceNew = true
		}

	case "now":
		if d, err := b.readDiary(); err == nil {
			outText, outKB = b.renderNow(d, sess)
			useMenu = true
			forceNew = true
		}

	case "today":
		if d, err := b.readDiary(); err == nil {
			outText, outKB = b.renderToday(d, sess.includeDrafts)
			useMenu = true
			forceNew = true
		}

	case "stats":
		b.handleStatsCommand(ctx, msg.Chat.ID, sess, args)
		return

	case "calc":
		b.handleCalcCommand(ctx, msg.Chat.ID, sess, args)
		return

	case "focus":
		if d, err := b.readDiary(); err == nil {
			outText, outKB = b.renderFocus(d)
			useMenu = true
			forceNew = true
		}

	case "review":
		sess.review = reviewDraft{}
		if d, err := b.readDiary(); err == nil {
			outText, outKB = b.renderReview(d, sess)
			useMenu = true
			forceNew = true
		}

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
		if d, err := b.readDiary(); err == nil {
			homeText, homeKB := b.renderHome(d, sess)
			welcome := esc(tr.Bot.PairOK) + "\n\n" + homeText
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
	d, err := b.readDiary()
	if err != nil {
		return
	}
	tr := i18n.Get(d.Settings.Language)
	q := strings.TrimSpace(subjectQuery)
	if q == "" {
		outText, outKB := b.renderStats(d, sess)
		_ = b.sendOrEditMenu(ctx, chatID, sess, outText, outKB, true)
		return
	}

	subj, ok := findSubjectByQuery(d, q)
	if !ok {
		outText := esc(tr.Bot.ErrNotFound)
		outKB := &InlineKeyboardMarkup{
			InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnStats, fmt.Sprintf("nav:st:%d", sess.period))}},
		}
		_, _ = b.client.SendMessage(ctx, chatID, outText, outKB)
		return
	}

	if outText, outKB, okCard := b.renderSubjectCard(d, sess, subj.ID); okCard {
		_ = b.sendOrEditMenu(ctx, chatID, sess, outText, outKB, true)
	}
}

func (b *Bot) handleCalcCommand(ctx context.Context, chatID int64, sess *chatSession, subjectQuery string) {
	d, err := b.readDiary()
	if err != nil {
		return
	}
	q := strings.TrimSpace(subjectQuery)
	if q != "" {
		if subj, ok := findSubjectByQuery(d, q); ok {
			sess.calc = calcDraft{subjectID: subj.ID}
			outText, outKB := b.renderCalc(d, sess)
			_ = b.sendOrEditMenu(ctx, chatID, sess, outText, outKB, true)
			return
		}
	}
	sess.calc = calcDraft{}
	outText, outKB := b.renderCalcSubjPicker(d, 0)
	_ = b.sendOrEditMenu(ctx, chatID, sess, outText, outKB, true)
}

func (b *Bot) handleExportCommand(ctx context.Context, chatID int64, sess *chatSession, rawFormat string) {
	d, err := b.readDiary()
	if err != nil {
		return
	}
	tr := i18n.Get(d.Settings.Language)
	format := strings.ToLower(strings.TrimSpace(rawFormat))
	if format == "" {
		_, _ = b.client.SendMessage(ctx, chatID, esc(tr.Bot.ExportUsage), nil)
		return
	}

	data, filename, _, errExp := storage.ExportBytes(d, format, storage.ExportOptions{
		Period:                  sess.period,
		IncludeDrafts:           sess.includeDrafts,
		AttendanceWarnThreshold: b.cfg.AttendanceWarnThreshold,
		Now:                     b.now(),
	}, tr)
	if errExp != nil {
		_, _ = b.client.SendMessage(ctx, chatID, fmt.Sprintf(tr.Bot.InvalidInputFmt, esc(errExp.Error())), nil)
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
	snap, err := b.readDiary()
	if err != nil {
		return
	}
	lang := snap.Settings.Language
	tr := i18n.Get(lang)

	parsed, hint, ok := quickcmd.Parse(rawText, quickcmd.Options{
		GradingScale:      snap.ActiveYearConfig().GradingScale,
		Subjects:          snap.UniqueSubjects(),
		DefaultExamKind:   tr.Nav.DefaultKind,
		WeightForCategory: b.cfg.DefaultWeightForCategory,
		Now:               now,
		Catalog:           tr,
		AllowBareVerb:     true,
	})
	if !ok {
		if hint != "" {
			_, _ = b.client.SendMessage(ctx, chatID, "<code>"+esc(hint)+"</code>", nil)
		}
		return
	}

	var (
		res       quickcmd.ApplyResult
		frozenLbl string
		scaleHint string
	)
	updated, err := b.mutateDiary(parsed.Preview, func(d *domain.Diary) error {
		curTr := i18n.Get(d.Settings.Language)
		applyOpts := quickcmd.ApplyOptions{
			Period:  sess.period,
			Now:     now,
			Catalog: curTr,
		}
		if parsed.Kind == quickcmd.KindGrade {
			yr, targetP := quickcmd.ResolveTargetPeriod(d, applyOpts)
			yc := d.YearConfigFor(yr)
			id, addErr := service.AddGrade(d, domain.GradeInput{
				AcademicYear: yr,
				Subject:      parsed.Subject,
				Value100:     parsed.Value100,
				Weight:       parsed.Weight,
				Period:       targetP,
				Category:     parsed.Category,
				Comment:      parsed.Text,
				Draft:        parsed.Draft,
				Date:         now,
			}, now)
			if addErr != nil {
				if errors.Is(addErr, service.ErrFrozenPeriod) {
					frozenLbl = curTr.PeriodLabel(targetP, yc.PeriodMode)
				} else if errors.Is(addErr, service.ErrScaleMismatch) {
					scaleHint = domain.FormatScaleRange(yc.GradingScale)
				}
				return addErr
			}
			res = quickcmd.ApplyResult{
				Kind:          quickcmd.KindGrade,
				ID:            id,
				Period:        targetP,
				StatusMessage: quickcmd.FormatStatus(parsed, yc.GradingScale, curTr),
			}
			return nil
		}
		res = quickcmd.Apply(d, parsed, applyOpts)
		return nil
	})
	if err != nil {
		if errors.Is(err, service.ErrFrozenPeriod) {
			_, _ = b.client.SendMessage(ctx, chatID, esc(fmt.Sprintf(tr.Bot.FrozenPeriodWarn, frozenLbl)), nil)
			return
		}
		if errors.Is(err, service.ErrScaleMismatch) {
			_, _ = b.client.SendMessage(ctx, chatID, esc(fmt.Sprintf(tr.Bot.ScaleMismatchErr, scaleHint)), nil)
			return
		}
		fmt.Fprintf(b.stderr, "Bot save error: %v\n", err)
		_, _ = b.client.SendMessage(ctx, chatID, esc(tr.Bot.ErrSaveFailed), nil)
		return
	}

	curTr := i18n.Get(updated.Settings.Language)
	if parsed.Kind == quickcmd.KindGrade {
		outText, outKB := b.renderGradeSaved(updated, sess, res.ID, parsed.Subject, parsed.Value100, parsed.Weight, res.Period)
		_ = b.sendOrEditMenu(ctx, chatID, sess, outText, outKB, true)
		return
	}
	outText := "✅ " + esc(res.StatusMessage)
	outKB := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{{btn(curTr.Bot.OpenMenuBtn, "nav:home")}},
	}
	_ = b.sendOrEditMenu(ctx, chatID, sess, outText, outKB, true)
}
