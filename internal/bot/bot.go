package bot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/storage"
)

const (
	stateKeyOffset      = "update_offset"
	stateKeyMorningDate = "last_morning_date"
	stateKeyEveningDate = "last_evening_date"
	stateKeyLessonAlert = "last_lesson_alert"
	stateKeyReminders   = "reminders_enabled"
)

// Options configures constructing a local Telegram Bot instance.
type Options struct {
	Store     *storage.SQLiteStore
	Config    config.Config
	Token     string
	ForcePair bool
	Stdout    io.Writer
	Stderr    io.Writer
	NowFn     func() time.Time
}

// Bot runs the local Telegram long-polling daemon, inline menu FSM, slash commands, and reminder scheduler.
type Bot struct {
	store     *storage.SQLiteStore
	client    *Client
	cfg       config.Config
	auth      *authorizer
	sessions  *sessionStore
	forcePair bool
	stdout    io.Writer
	stderr    io.Writer
	nowFn     func() time.Time

	diaryMu     sync.Mutex
	cachedDiary *domain.Diary
	cachedDV    int64
	botUser     User

	pollBackoffInitial time.Duration
	pollBackoffMax     time.Duration
	schedInterval      time.Duration
}

// New creates and validates a local Telegram Bot bound to a SQLiteStore.
func New(opts Options) (*Bot, error) {
	if opts.Store == nil {
		return nil, fmt.Errorf("SQLite store is required for Telegram bot")
	}
	nowFn := opts.NowFn
	if nowFn == nil {
		nowFn = time.Now
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}

	client, err := NewClient(
		opts.Config.Telegram.APIBaseURL,
		opts.Token,
		opts.Config.Telegram.ProxyURL,
		opts.Config.Telegram.PollTimeoutSec,
	)
	if err != nil {
		return nil, err
	}

	auth, err := newAuthorizer(opts.Store, opts.Config.Telegram.AllowedUserIDs, nowFn)
	if err != nil {
		return nil, fmt.Errorf("load bot users: %w", err)
	}

	b := &Bot{
		store:              opts.Store,
		client:             client,
		cfg:                opts.Config,
		auth:               auth,
		sessions:           newSessionStore(nowFn),
		forcePair:          opts.ForcePair,
		stdout:             stdout,
		stderr:             stderr,
		nowFn:              nowFn,
		pollBackoffInitial: time.Second,
		pollBackoffMax:     30 * time.Second,
		schedInterval:      30 * time.Second,
	}
	return b, nil
}

func (b *Bot) now() time.Time {
	if b.nowFn != nil {
		return b.nowFn()
	}
	return time.Now()
}

func (b *Bot) withDiary(write bool, fn func(*domain.Diary) error) error {
	b.diaryMu.Lock()
	defer b.diaryMu.Unlock()

	if write || b.cachedDiary == nil {
		d, dv, err := b.store.Reload()
		if err != nil {
			return err
		}
		b.cachedDiary = d
		b.cachedDV = dv
	} else {
		dv, err := b.store.DataVersion()
		if err != nil {
			return err
		}
		if dv != b.cachedDV {
			d, newDV, err := b.store.Reload()
			if err != nil {
				return err
			}
			b.cachedDiary = d
			b.cachedDV = newDV
		}
	}

	if err := fn(b.cachedDiary); err != nil {
		return err
	}
	if write {
		if err := b.store.Save(b.cachedDiary); err != nil {
			b.cachedDiary = nil
			return err
		}
		if dv, err := b.store.DataVersion(); err == nil {
			b.cachedDV = dv
		}
	}
	return nil
}

func (b *Bot) remindersEnabled() bool {
	if raw, err := b.store.GetBotState(stateKeyReminders); err == nil && raw != "" {
		return raw == "1" || strings.EqualFold(raw, "true")
	}
	return b.cfg.Telegram.Reminders.Enabled
}

func (b *Bot) toggleRemindersEnabled() bool {
	next := !b.remindersEnabled()
	val := "0"
	if next {
		val = "1"
	}
	_ = b.store.SetBotState(stateKeyReminders, val)
	return next
}

func (b *Bot) syncCommands(ctx context.Context, lang string) {
	tr := i18n.Get(lang)
	cmds := []BotCommand{
		{Command: "menu", Description: tr.Bot.CmdMenu},
		{Command: "now", Description: tr.Bot.CmdNow},
		{Command: "today", Description: tr.Bot.CmdToday},
		{Command: "add", Description: tr.Bot.CmdAdd},
		{Command: "hw", Description: tr.Bot.CmdHW},
		{Command: "exam", Description: tr.Bot.CmdExam},
		{Command: "lesson", Description: tr.Bot.CmdLesson},
		{Command: "rem", Description: tr.Bot.CmdRem},
		{Command: "att", Description: tr.Bot.CmdAtt},
		{Command: "study", Description: tr.Bot.CmdStudy},
		{Command: "stats", Description: tr.Bot.CmdStats},
		{Command: "unpair", Description: tr.Bot.CmdUnpair},
		{Command: "cancel", Description: tr.Bot.CmdCancel},
	}
	if err := b.client.SetMyCommands(ctx, cmds); err != nil && ctx.Err() == nil {
		fmt.Fprintf(b.stderr, "Warning: failed to register Telegram bot commands: %v\n", err)
	}
}

func (b *Bot) loadUpdateOffset() int64 {
	raw, err := b.store.GetBotState(stateKeyOffset)
	if err != nil || strings.TrimSpace(raw) == "" {
		return 0
	}
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func (b *Bot) saveUpdateOffset(offset int64) {
	if offset <= 0 {
		return
	}
	_ = b.store.SetBotState(stateKeyOffset, strconv.FormatInt(offset, 10))
}

// Run validates the bot token, prints pairing instructions when needed, registers commands,
// launches the background reminder scheduler, and polls Telegram until ctx is canceled.
func (b *Bot) Run(ctx context.Context) error {
	me, err := b.client.GetMe(ctx)
	if err != nil {
		return fmt.Errorf("telegram getMe failed: %w", err)
	}
	b.botUser = me

	handle := me.Username
	if handle != "" {
		handle = "@" + handle
	} else {
		handle = me.FirstName
	}

	if b.forcePair || b.auth.NeedsPairing() {
		code, err := b.auth.GeneratePairCode()
		if err != nil {
			return err
		}
		fmt.Fprintf(b.stdout, "ediary bot %s is ready.\n", handle)
		fmt.Fprintf(b.stdout, "Send this command to the bot within 10 minutes to link your Telegram account:\n")
		fmt.Fprintf(b.stdout, "  /pair %s\n", code)
	} else {
		fmt.Fprintf(b.stdout, "ediary bot %s is running (DB: %s). Press Ctrl+C to stop.\n", handle, b.store.Path())
	}

	lang := i18n.LangEN
	_ = b.withDiary(false, func(d *domain.Diary) error {
		lang = d.Settings.Language
		return nil
	})
	b.syncCommands(ctx, lang)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		b.runScheduler(ctx)
	}()

	offset := b.loadUpdateOffset()
	pollTimeout := b.cfg.Telegram.PollTimeoutSec
	if pollTimeout < 1 {
		pollTimeout = config.DefaultTelegramPollTimeout
	}
	backoff := b.pollBackoffInitial
	if backoff <= 0 {
		backoff = time.Second
	}
	maxBackoff := b.pollBackoffMax
	if maxBackoff <= 0 {
		maxBackoff = 30 * time.Second
	}

	for {
		if ctx.Err() != nil {
			break
		}
		updates, err := b.client.GetUpdates(ctx, offset, pollTimeout)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			wait := backoff
			var apiErr *APIError
			if errors.As(err, &apiErr) && apiErr.RetryAfter > 0 {
				wait = min(maxBackoff, time.Duration(apiErr.RetryAfter)*time.Second)
			}
			fmt.Fprintf(b.stderr, "Telegram poll error (retrying in %s): %v\n", wait, err)
			if sleepErr := sleepWithContext(ctx, wait); sleepErr != nil {
				break
			}
			backoff = min(maxBackoff, backoff*2)
			continue
		}

		backoff = b.pollBackoffInitial
		if backoff <= 0 {
			backoff = time.Second
		}

		for _, upd := range updates {
			if upd.UpdateID >= offset {
				offset = upd.UpdateID + 1
				b.saveUpdateOffset(offset)
			}
			b.ProcessUpdate(ctx, upd)
		}
	}

	wg.Wait()
	return nil
}

// ProcessUpdate handles a single Telegram Update (message or callback_query).
func (b *Bot) ProcessUpdate(ctx context.Context, upd Update) {
	if upd.CallbackQuery != nil {
		b.handleCallback(ctx, upd.CallbackQuery)
		return
	}
	if upd.Message != nil {
		b.handleMessage(ctx, upd.Message)
	}
}

func (b *Bot) sendOrEditMenu(ctx context.Context, chatID int64, sess *chatSession, htmlText string, kb *InlineKeyboardMarkup, forceNew bool) error {
	if !forceNew && sess != nil && sess.menuMessageID > 0 {
		err := b.client.EditMessageText(ctx, chatID, sess.menuMessageID, htmlText, kb)
		if err == nil {
			return nil
		}
		// Fallback to a fresh message if the original menu message was deleted or too old.
	}
	msg, err := b.client.SendMessage(ctx, chatID, htmlText, kb)
	if err != nil {
		return err
	}
	if sess != nil && msg.MessageID > 0 {
		sess.menuMessageID = msg.MessageID
	}
	return nil
}
