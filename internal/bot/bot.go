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
	stateKeyOffset         = "update_offset"
	stateKeyMorningDate    = "last_morning_date"
	stateKeyEveningDate    = "last_evening_date"
	stateKeyLessonAlert    = "last_lesson_alert"
	stateKeyWeeklyReminder = "last_weekly_reminder"
	stateKeyReminders      = "reminders_enabled"
	stateKeyMutedUntil     = "reminders_muted_until"

	// Suppress stderr spam and backoff escalation for up to this many consecutive transient EOF drops.
	silentEOFThreshold = 2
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

// Bot runs the local Telegram long-polling daemon, ID-based inline menu FSM, slash commands, and reminder scheduler.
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
	tzLoc     *time.Location // non-nil when config.Timezone is explicitly configured

	diaryMu     sync.Mutex
	cachedDiary *domain.Diary
	cachedRev   int64
	lastCmdLang string
	botUser     User

	pollBackoffInitial time.Duration
	pollBackoffMax     time.Duration
	pollEOFWait        time.Duration
	schedInterval      time.Duration
}

// New creates and validates a local Telegram Bot bound to a SQLiteStore.
func New(opts Options) (*Bot, error) {
	if opts.Store == nil {
		return nil, fmt.Errorf("SQLite store is required for Telegram bot")
	}
	baseNow := opts.NowFn
	if baseNow == nil {
		baseNow = time.Now
	}
	var tzLoc *time.Location
	if strings.TrimSpace(opts.Config.Timezone) != "" {
		tzLoc = opts.Config.Location()
	}
	effectiveNow := func() time.Time {
		t := baseNow()
		if tzLoc != nil {
			return t.In(tzLoc)
		}
		return t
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

	auth, err := newAuthorizer(opts.Store, opts.Config.Telegram.AllowedUserIDs, effectiveNow)
	if err != nil {
		return nil, fmt.Errorf("load bot users: %w", err)
	}

	return &Bot{
		store:              opts.Store,
		client:             client,
		cfg:                opts.Config,
		auth:               auth,
		sessions:           newSessionStore(effectiveNow),
		forcePair:          opts.ForcePair,
		stdout:             stdout,
		stderr:             stderr,
		nowFn:              effectiveNow,
		tzLoc:              tzLoc,
		pollBackoffInitial: time.Second,
		pollBackoffMax:     30 * time.Second,
		pollEOFWait:        250 * time.Millisecond,
		schedInterval:      30 * time.Second,
	}, nil
}

func (b *Bot) now() time.Time {
	if b.nowFn != nil {
		return b.nowFn()
	}
	if b.tzLoc != nil {
		return time.Now().In(b.tzLoc)
	}
	return time.Now()
}

func chatPeriodKey(chatID int64) string {
	return fmt.Sprintf("chat:%d:period", chatID)
}

func chatDraftsKey(chatID int64) string {
	return fmt.Sprintf("chat:%d:drafts", chatID)
}

// getSession retrieves or initializes a chatSession and hydrates persisted period / includeDrafts
// filters from SQLite bot_state so restarts never wipe user filters.
func (b *Bot) getSession(chatID int64) *chatSession {
	sess, existed := b.sessions.Get(chatID)
	if !existed {
		if rawP, err := b.store.GetBotState(chatPeriodKey(chatID)); err == nil && rawP != "" {
			if p, errP := strconv.Atoi(strings.TrimSpace(rawP)); errP == nil && p >= 0 {
				if d, _, lErr := b.store.Reload(); lErr == nil && d != nil {
					if maxP := d.ActiveYearConfig().PeriodCount(); p > maxP {
						p = 0
					}
				}
				sess.period = p
			}
		}
		if rawD, err := b.store.GetBotState(chatDraftsKey(chatID)); err == nil && rawD != "" {
			sess.includeDrafts = rawD == "1" || strings.EqualFold(rawD, "true")
		}
	}
	return sess
}

func (b *Bot) saveSessionPrefs(chatID int64, sess *chatSession) {
	if sess == nil || chatID == 0 {
		return
	}
	_ = b.store.SetBotState(chatPeriodKey(chatID), strconv.Itoa(sess.period))
	draftVal := "0"
	if sess.includeDrafts {
		draftVal = "1"
	}
	_ = b.store.SetBotState(chatDraftsKey(chatID), draftVal)
}

// readDiary returns an isolated clone of the latest diary pinned to OperationalYear.
// All mutexes are released before returning so renderers can safely query bot_state without deadlocks.
func (b *Bot) readDiary() (*domain.Diary, error) {
	b.diaryMu.Lock()
	defer b.diaryMu.Unlock()

	if b.cachedDiary == nil {
		d, rev, err := b.store.Reload()
		if err != nil {
			return nil, err
		}
		d.SetViewYear(d.OperationalYear())
		b.cachedDiary = d
		b.cachedRev = rev
	} else {
		rev, err := b.store.DiaryRevision()
		if err != nil {
			return nil, err
		}
		if rev != b.cachedRev {
			d, newRev, err := b.store.Reload()
			if err != nil {
				return nil, err
			}
			d.SetViewYear(d.OperationalYear())
			b.cachedDiary = d
			b.cachedRev = newRev
		}
	}
	cp := b.cachedDiary.Clone()
	cp.SetViewYear(cp.OperationalYear())
	return cp, nil
}

// mutateDiary runs fn inside an atomic SQLite BEGIN IMMEDIATE transaction and returns
// a cloned post-commit snapshot strictly AFTER releasing b.diaryMu and SQLiteStore.mu.
func (b *Bot) mutateDiary(label string, fn func(*domain.Diary) error) (*domain.Diary, error) {
	b.diaryMu.Lock()
	defer b.diaryMu.Unlock()

	updated, err := b.store.UpdateWithMeta(domain.OriginTG, label, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		return fn(d)
	})
	if err != nil {
		b.cachedDiary = nil
		return nil, err
	}
	updated.SetViewYear(updated.OperationalYear())
	b.cachedDiary = updated
	if rev, revErr := b.store.DiaryRevision(); revErr == nil {
		b.cachedRev = rev
	} else {
		b.cachedDiary = nil
		b.cachedRev = 0
	}
	cp := updated.Clone()
	cp.SetViewYear(cp.OperationalYear())
	return cp, nil
}

func (b *Bot) diaryLang() string {
	d, err := b.readDiary()
	if err != nil || d == nil {
		return i18n.LangEN
	}
	return d.Settings.Language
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

func (b *Bot) mutedUntil() time.Time {
	raw, err := b.store.GetBotState(stateKeyMutedUntil)
	if err != nil || strings.TrimSpace(raw) == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}
	}
	if b.tzLoc != nil {
		return t.In(b.tzLoc)
	}
	return t
}

func (b *Bot) isMuted(now time.Time) bool {
	until := b.mutedUntil()
	return !until.IsZero() && now.Before(until)
}

func (b *Bot) setMutedUntil(until time.Time) {
	if until.IsZero() {
		_ = b.store.SetBotState(stateKeyMutedUntil, "")
		return
	}
	_ = b.store.SetBotState(stateKeyMutedUntil, until.Format(time.RFC3339))
}

func (b *Bot) syncCommands(ctx context.Context, lang string) {
	lang = i18n.NormalizeLang(lang)
	tr := i18n.Get(lang)
	cmds := []BotCommand{
		{Command: "menu", Description: tr.Bot.CmdMenu},
		{Command: "now", Description: tr.Bot.CmdNow},
		{Command: "today", Description: tr.Bot.CmdToday},
		{Command: "week", Description: tr.Bot.CmdWeek},
		{Command: "search", Description: tr.Bot.CmdSearch},
		{Command: "card", Description: tr.Bot.CmdCard},
		{Command: "add", Description: tr.Bot.CmdAdd},
		{Command: "hw", Description: tr.Bot.CmdHW},
		{Command: "exam", Description: tr.Bot.CmdExam},
		{Command: "lesson", Description: tr.Bot.CmdLesson},
		{Command: "rem", Description: tr.Bot.CmdRem},
		{Command: "att", Description: tr.Bot.CmdAtt},
		{Command: "study", Description: tr.Bot.CmdStudy},
		{Command: "stats", Description: tr.Bot.CmdStats},
		{Command: "calc", Description: tr.Bot.CmdCalc},
		{Command: "focus", Description: tr.Bot.CmdFocus},
		{Command: "plan", Description: planCmdDesc(lang)},
		{Command: "goal", Description: goalCmdDesc(lang)},
		{Command: "health", Description: healthCmdDesc(lang)},
		{Command: "review", Description: tr.Bot.CmdReview},
		{Command: "undo", Description: undoCmdDesc(lang)},
		{Command: "export", Description: tr.Bot.CmdExport},
		{Command: "mute", Description: tr.Bot.CmdMute},
		{Command: "unpair", Description: tr.Bot.CmdUnpair},
		{Command: "cancel", Description: tr.Bot.CmdCancel},
	}
	if err := b.client.SetMyCommands(ctx, cmds); err != nil && ctx.Err() == nil {
		fmt.Fprintf(b.stderr, "Warning: failed to register Telegram bot commands: %v\n", err)
		return
	}
	b.diaryMu.Lock()
	b.lastCmdLang = lang
	b.diaryMu.Unlock()
}

func (b *Bot) syncCommandsIfLangChanged(ctx context.Context) {
	lang := b.diaryLang()
	b.diaryMu.Lock()
	changed := b.lastCmdLang != "" && b.lastCmdLang != lang
	b.diaryMu.Unlock()
	if changed {
		b.syncCommands(ctx, lang)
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
// launches the background reminder scheduler, and polls Telegram until ctx is canceled or a fatal API error occurs.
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

	if b.forcePair || (!b.auth.HasActivePairFlow() && b.auth.NeedsPairing()) {
		code, err := b.auth.GeneratePairCode()
		if err != nil {
			return err
		}
		_ = b.store.SetBotState("pair_code", code)
		fmt.Fprintf(b.stdout, "ediary bot %s is ready.\n", handle)
		fmt.Fprintf(b.stdout, "Send this command to the bot within 10 minutes to link your Telegram account:\n")
		fmt.Fprintf(b.stdout, "  /pair %s\n", code)
	} else {
		fmt.Fprintf(b.stdout, "ediary bot %s is running (DB: %s). Press Ctrl+C to stop.\n", handle, b.store.Path())
	}

	b.syncCommands(ctx, b.diaryLang())

	schedCtx, cancelSched := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		b.runScheduler(schedCtx)
	}()
	defer func() {
		cancelSched()
		wg.Wait()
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
	eofWait := b.pollEOFWait
	if eofWait <= 0 {
		eofWait = 250 * time.Millisecond
	}

	consecutiveEOFs := 0
	for {
		if ctx.Err() != nil {
			return nil
		}
		updates, err := b.client.GetUpdates(ctx, offset, pollTimeout)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var apiErr *APIError
			if errors.As(err, &apiErr) {
				if apiErr.IsConflict() {
					return fmt.Errorf("telegram polling conflict (409): another bot instance is already polling with this token: %w", apiErr)
				}
				if apiErr.IsFatalAuth() {
					return fmt.Errorf("telegram authentication error: %w", apiErr)
				}
			}

			// Quietly recover from occasional idle EOF drops on proxies/NAT without spamming stderr or ramping backoff.
			if isTransientEOF(err) {
				consecutiveEOFs++
				if consecutiveEOFs <= silentEOFThreshold {
					if sleepErr := sleepWithContext(ctx, eofWait); sleepErr != nil {
						return nil
					}
					continue
				}
			} else {
				consecutiveEOFs = 0
			}

			wait := backoff
			if apiErr != nil && apiErr.RetryAfter > 0 {
				wait = b.client.retryAfterWait(apiErr.RetryAfter)
			}
			fmt.Fprintf(b.stderr, "Telegram poll error (retrying in %s): %v\n", wait, err)
			if sleepErr := sleepWithContext(ctx, wait); sleepErr != nil {
				return nil
			}
			backoff = min(maxBackoff, backoff*2)
			continue
		}

		consecutiveEOFs = 0
		backoff = b.pollBackoffInitial
		if backoff <= 0 {
			backoff = time.Second
		}

		b.syncCommandsIfLangChanged(ctx)

		for _, upd := range updates {
			if upd.UpdateID >= offset {
				offset = upd.UpdateID + 1
				b.saveUpdateOffset(offset)
			}
			b.ProcessUpdate(ctx, upd)
		}
	}
}

// GeneratePairCode creates a fresh 6-digit pairing code and persists it in bot_state so GUI/API can show it.
func (b *Bot) GeneratePairCode() (string, error) {
	code, err := b.auth.GeneratePairCode()
	if err != nil {
		return "", err
	}
	_ = b.store.SetBotState("pair_code", code)
	return code, nil
}

// Username returns the connected Telegram bot username (empty until getMe succeeds).
func (b *Bot) Username() string {
	return b.botUser.Username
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
