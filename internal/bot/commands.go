package bot

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/quickcmd"
	"ediary/internal/service"
	"ediary/internal/storage"
)

func parseSlashCommandForBot(text, botUsername string) (cmd, args string, isSlash bool) {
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
		target := head[at+1:]
		if botUsername != "" && !strings.EqualFold(target, botUsername) {
			return "", "", false
		}
		head = head[:at]
	}
	cmd = strings.ToLower(strings.TrimSpace(head))
	rest := strings.TrimSpace(strings.TrimPrefix(trimmed, fields[0]))
	return cmd, rest, cmd != ""
}

func parseSlashCommand(text string) (cmd, args string, isSlash bool) {
	return parseSlashCommandForBot(text, "")
}

func undoCmdDesc(lang string) string {
	if lang == i18n.LangRU {
		return "Отменить последнее изменение"
	}
	return "Undo the last change"
}

func goalCmdDesc(lang string) string {
	if lang == i18n.LangRU {
		return "Прогресс целей фокуса и предметов"
	}
	return "Focus & subject goal progress"
}

func healthCmdDesc(lang string) string {
	if lang == i18n.LangRU {
		return "Индекс успеваемости и прогноз"
	}
	return "Academic health score & forecast"
}

func planCmdDesc(lang string) string {
	if lang == i18n.LangRU {
		return "Адаптивный план учёбы на 7 дней"
	}
	return "7-day adaptive study plan"
}

func botProgressBar(pct, width int) string {
	if width <= 0 {
		width = 10
	}
	pct = max(0, min(100, pct))
	filled := (pct*width + 50) / 100
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

func (b *Bot) handleMessage(ctx context.Context, msg *Message) {
	if msg == nil || msg.From == nil {
		return
	}
	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return
	}

	b.diaryMu.Lock()
	botUsername := b.botUser.Username
	b.diaryMu.Unlock()
	cmd, args, isSlash := parseSlashCommandForBot(text, botUsername)

	if !b.auth.IsAuthorized(msg.From.ID) {
		if isSlash && cmd == "pair" && b.auth.HasActivePairFlow() {
			b.handlePairCommand(ctx, msg, args)
		}
		return
	}

	b.auth.EnsureChatRecorded(*msg.From, msg.Chat.ID, msg.Chat.Type)
	sess := b.getSession(msg.Chat.ID)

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

	case "week":
		if d, err := b.readDiary(); err == nil {
			outText, outKB = b.renderWeeklyReview(d, sess)
			useMenu = true
			forceNew = true
		}

	case "weekly":
		if d, err := b.readDiary(); err == nil {
			outText, outKB = b.renderGuidedWeekly(d, sess)
			useMenu = true
			forceNew = true
		}

	case "wrapped":
		if d, err := b.readDiary(); err == nil {
			period := sess.period
			if args != "" {
				if p, pErr := strconv.Atoi(strings.TrimSpace(args)); pErr == nil && p >= 0 && p <= d.ActiveYearConfig().PeriodCount() {
					period = p
				}
			}
			outText, outKB = b.renderWrappedCard(d, period)
			useMenu = true
			forceNew = true
		}

	case "search", "find", "поиск":
		b.handleSearchCommand(ctx, msg.Chat.ID, sess, args)
		return

	case "card", "карточка":
		b.handleCardCommand(ctx, msg.Chat.ID, sess, args)
		return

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

	case "goal", "goals":
		if d, err := b.readDiary(); err == nil {
			outText, outKB = b.renderGoals(d, sess)
			useMenu = true
			forceNew = true
		}

	case "health", "forecast":
		if d, err := b.readDiary(); err == nil {
			outText, outKB = b.renderHealth(d, sess)
			useMenu = true
			forceNew = true
		}

	case "plan", "planner":
		if d, err := b.readDiary(); err == nil {
			if strings.EqualFold(strings.TrimSpace(args), "forecast") {
				outText, outKB = b.renderWorkloadForecast(d)
			} else {
				outText, outKB = b.renderWeekPlan(d, sess)
			}
			useMenu = true
			forceNew = true
		}

	case "reading", "чтение":
		if d, err := b.readDiary(); err == nil {
			outText, outKB = b.renderReading(d)
			useMenu = true
			forceNew = true
		}

	case "undo":
		b.handleUndoCommand(ctx, msg.Chat.ID, sess)
		return

	case "review":
		sess.review = reviewDraft{}
		if d, err := b.readDiary(); err == nil {
			fields := strings.Fields(args)
			if len(fields) > 0 && strings.EqualFold(fields[0], "cram") {
				subj := strings.TrimSpace(strings.TrimPrefix(args, fields[0]))
				cards := d.BuildCramQueue(domain.CramFilter{Subject: subj})
				q := make([]int, len(cards))
				for i, c := range cards {
					q[i] = c.ID
				}
				sess.review = reviewDraft{
					cram:        true,
					cramSubject: subj,
					cramQueue:   q,
				}
			}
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
		"study", "фокус":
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
		_ = b.store.SetBotState("pair_code", "")
		sess := b.getSession(msg.Chat.ID)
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

func (b *Bot) handleSearchCommand(ctx context.Context, chatID int64, sess *chatSession, rawQuery string) {
	d, err := b.readDiary()
	if err != nil {
		return
	}
	tr := i18n.Get(d.Settings.Language)
	q := strings.TrimSpace(rawQuery)
	if q == "" {
		_, _ = b.client.SendMessage(ctx, chatID, "<code>"+esc(tr.Bot.SearchUsage)+"</code>", nil)
		return
	}

	hits := d.GlobalSearch(q, b.now())
	var sb strings.Builder
	fmt.Fprintf(&sb, tr.Bot.SearchTitleFmt+"\n\n", esc(q), len(hits))
	if len(hits) == 0 {
		sb.WriteString("<i>" + esc(tr.Bot.SearchEmpty) + "</i>\n")
	} else {
		limit := min(12, len(hits))
		for i := range limit {
			h := hits[i]
			icon := "•"
			switch h.Kind {
			case domain.HitGrade:
				icon = "📘"
			case domain.HitRemark:
				icon = "❗"
			case domain.HitAttendance:
				icon = "📋"
			case domain.HitHomework:
				icon = "📝"
			case domain.HitExam:
				icon = "🎓"
			case domain.HitSubject:
				icon = "📚"
			case domain.HitLesson:
				icon = "🕒"
			case domain.HitHoliday:
				icon = "🌴"
			case domain.HitSession:
				icon = "⏱"
			case domain.HitPrepTrack:
				icon = "🎯"
			case domain.HitReviewCard:
				icon = "🧠"
			}
			line := fmt.Sprintf("%s <b>%s</b>", icon, esc(truncateRunes(h.Title, 52)))
			if h.Date != "" {
				line += fmt.Sprintf(" <code>%s</code>", esc(h.Date))
			}
			if h.Detail != "" {
				line += " — " + esc(truncateRunes(h.Detail, 48))
			}
			sb.WriteString(line + "\n")
		}
	}

	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.OpenMenuBtn, "nav:home")}},
	}
	_ = b.sendOrEditMenu(ctx, chatID, sess, sb.String(), kb, true)
}

func parseCardCommandArgs(raw string, subjects []string) (subject, prompt, answer string, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", "", false
	}
	left := raw
	if bar := strings.IndexByte(raw, '|'); bar >= 0 {
		left = strings.TrimSpace(raw[:bar])
		answer = strings.TrimSpace(raw[bar+1:])
	}
	if left == "" {
		return "", "", "", false
	}

	// Prefer longest case-insensitive prefix match against existing multi-word subjects.
	bestRuneLen := 0
	for _, s := range subjects {
		sRunes := []rune(s)
		if len(sRunes) <= bestRuneLen {
			continue
		}
		idx := 0
		matched := true
		for _, sr := range sRunes {
			if idx >= len(left) {
				matched = false
				break
			}
			lr, sz := utf8.DecodeRuneInString(left[idx:])
			if !strings.EqualFold(string(lr), string(sr)) {
				matched = false
				break
			}
			idx += sz
		}
		if matched && idx < len(left) && (left[idx] == ' ' || left[idx] == '\t') {
			subject = s
			prompt = strings.TrimSpace(left[idx:])
			bestRuneLen = len(sRunes)
		}
	}
	if subject != "" && prompt != "" {
		return subject, prompt, answer, true
	}

	tokens := quickcmd.SplitArgs(left)
	if len(tokens) < 2 {
		return "", "", "", false
	}
	subject = quickcmd.ResolveSubjectCasing(tokens[0], subjects)
	prompt = strings.TrimSpace(strings.Join(tokens[1:], " "))
	if subject == "" || prompt == "" {
		return "", "", "", false
	}
	return subject, prompt, answer, true
}

func (b *Bot) handleCardCommand(ctx context.Context, chatID int64, sess *chatSession, rawArgs string) {
	snap, err := b.readDiary()
	if err != nil {
		return
	}
	tr := i18n.Get(snap.Settings.Language)
	subj, prompt, answer, ok := parseCardCommandArgs(rawArgs, snap.UniqueSubjects())
	if !ok {
		_, _ = b.client.SendMessage(ctx, chatID, "<code>"+esc(tr.Bot.CardUsage)+"</code>", nil)
		return
	}

	now := b.now()
	updated, err := b.mutateDiary("Add SM-2 card "+subj, func(d *domain.Diary) error {
		d.AddReviewCard(domain.ReviewCardInput{
			Subject: subj,
			Prompt:  prompt,
			Answer:  answer,
		}, now)
		return nil
	})
	if err != nil {
		fmt.Fprintf(b.stderr, "Bot /card save error: %v\n", err)
		_, _ = b.client.SendMessage(ctx, chatID, esc(tr.Bot.ErrSaveFailed), nil)
		return
	}
	curTr := i18n.Get(updated.Settings.Language)
	outText := fmt.Sprintf("%s\n📘 <b>%s</b>\n%s", esc(curTr.Bot.CardCreatedOK), esc(subj), esc(prompt))
	if answer != "" {
		outText += "\n💡 " + esc(answer)
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(curTr.Bot.BtnReview, "nav:rv"), btn(curTr.Bot.OpenMenuBtn, "nav:home")},
		},
	}
	_ = b.sendOrEditMenu(ctx, chatID, sess, outText, kb, true)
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

	if format == "anki" || format == "tsv" {
		data, filename, _, errExp := service.ExportCardsByFormat(d, "tsv", "", "", b.now())
		if errExp != nil {
			_, _ = b.client.SendMessage(ctx, chatID, fmt.Sprintf(tr.Bot.InvalidInputFmt, esc(errExp.Error())), nil)
			return
		}
		caption := fmt.Sprintf(tr.Bot.ExportSentFmt, "ANKI TSV")
		if _, err := b.client.SendDocument(ctx, chatID, filename, data, caption); err != nil {
			fmt.Fprintf(b.stderr, "Bot sendDocument error: %v\n", err)
			_, _ = b.client.SendMessage(ctx, chatID, esc(tr.Bot.ErrSaveFailed), nil)
		}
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

func parseMuteDuration(raw string) (time.Duration, bool) {
	arg := strings.ToLower(strings.TrimSpace(raw))
	if arg == "" {
		return 24 * time.Hour, true
	}
	const maxMute = 30 * 24 * time.Hour

	// Normalize Russian unit suffixes (д/ч/м) to d/h/m.
	arg = strings.NewReplacer("д", "d", "ч", "h", "м", "m").Replace(arg)
	if strings.HasSuffix(arg, "d") {
		numStr := strings.TrimSuffix(arg, "d")
		days, err := strconv.Atoi(numStr)
		if err != nil || days <= 0 {
			return 0, false
		}
		if days >= 30 {
			return maxMute, true
		}
		return time.Duration(days) * 24 * time.Hour, true
	}
	parsed, err := time.ParseDuration(arg)
	if err != nil || parsed <= 0 {
		return 0, false
	}
	return min(maxMute, parsed), true
}

func (b *Bot) handleMuteCommand(ctx context.Context, chatID int64, rawArg string) {
	tr := i18n.Get(b.diaryLang())
	arg := strings.ToLower(strings.TrimSpace(rawArg))

	if arg == "off" || arg == "0" || arg == "выкл" {
		b.setMutedUntil(time.Time{})
		_, _ = b.client.SendMessage(ctx, chatID, esc(tr.Bot.MuteOff), nil)
		return
	}

	dur, ok := parseMuteDuration(arg)
	if !ok {
		_, _ = b.client.SendMessage(ctx, chatID, "<code>"+esc(tr.Bot.MuteUsage)+"</code>", nil)
		return
	}

	until := b.now().Add(dur)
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

	// Support multiline batch input for /hw and /add with preview + confirm button.
	if strings.Contains(rawText, "\n") {
		cleaned := strings.TrimPrefix(strings.TrimSpace(rawText), "/")
		sess.batchText = cleaned
		txt, kb := b.handleBatchQuickPreview(snap, sess, cleaned)
		_ = b.sendOrEditMenu(ctx, chatID, sess, txt, kb, true)
		return
	}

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
