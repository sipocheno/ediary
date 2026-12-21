package bot

import (
	"context"
	"fmt"
	"strings"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/quickcmd"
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

	// Handle unauthorized users strictly: only /pair works during an active pair flow;
	// everything else is silently ignored so the private diary never reveals itself.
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

	// Any slash command exits an active text-input step.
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

	case "add", "grade", "оценка",
		"hw", "дз",
		"exam", "экз", "экзамен",
		"lesson", "урок",
		"rem", "remark", "замечание",
		"att", "attend", "пропуск",
		"study", "focus", "фокус":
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

		subjects := d.UniqueSubjects()
		sess.setSubjects(subjects)
		matchedIdx := -1
		lowQ := strings.ToLower(q)
		for i, s := range subjects {
			if strings.EqualFold(s, q) {
				matchedIdx = i
				break
			}
		}
		if matchedIdx < 0 {
			for i, s := range subjects {
				if strings.HasPrefix(strings.ToLower(s), lowQ) {
					matchedIdx = i
					break
				}
			}
		}
		if matchedIdx < 0 {
			for i, s := range subjects {
				if strings.Contains(strings.ToLower(s), lowQ) {
					matchedIdx = i
					break
				}
			}
		}
		if matchedIdx < 0 {
			outText = esc(tr.Bot.ErrNotFound)
			outKB = &InlineKeyboardMarkup{
				InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnStats, fmt.Sprintf("nav:st:%d", sess.period))}},
			}
			return nil
		}

		text, kb, ok := b.renderSubjectCard(d, sess, matchedIdx)
		if ok {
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

func (b *Bot) handleQuickSlashCommand(ctx context.Context, chatID int64, sess *chatSession, rawText string) {
	now := b.now()
	var parsed quickcmd.Command
	var hint string
	var ok bool
	var lang string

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
		return nil
	})

	if !ok {
		if hint != "" {
			_, _ = b.client.SendMessage(ctx, chatID, "<code>"+esc(hint)+"</code>", nil)
		}
		return
	}

	var outText string
	var outKB *InlineKeyboardMarkup
	err := b.withDiary(true, func(d *domain.Diary) error {
		tr := i18n.Get(d.Settings.Language)
		res := quickcmd.Apply(d, parsed, quickcmd.ApplyOptions{
			Period:  sess.period,
			Now:     now,
			Catalog: tr,
		})

		if parsed.Kind == quickcmd.KindGrade {
			outText, outKB = b.renderGradeSaved(d, sess, res.ID, parsed.Subject, parsed.Value, parsed.Weight, sess.period)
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
