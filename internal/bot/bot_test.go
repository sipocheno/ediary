package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
)

type recordedCall struct {
	method      string
	contentType string
	rawBody     string
	body        map[string]any
	kb          *InlineKeyboardMarkup
}

type fakeTGServer struct {
	srv         *httptest.Server
	mu          sync.Mutex
	calls       []recordedCall
	nextMsgID   int
	customReply func(method string, body map[string]any) (status int, resp any, handled bool)
}

func newFakeTGServer(t *testing.T) *fakeTGServer {
	t.Helper()
	f := &fakeTGServer{nextMsgID: 100}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		idx := strings.LastIndex(r.URL.Path, "/")
		method := r.URL.Path[idx+1:]
		ct := r.Header.Get("Content-Type")
		rawBytes, _ := io.ReadAll(r.Body)

		var body map[string]any
		if strings.HasPrefix(ct, "application/json") {
			_ = json.Unmarshal(rawBytes, &body)
		}

		var kb *InlineKeyboardMarkup
		if rawRM, ok := body["reply_markup"]; ok && rawRM != nil {
			if rmBytes, err := json.Marshal(rawRM); err == nil {
				var parsed InlineKeyboardMarkup
				if json.Unmarshal(rmBytes, &parsed) == nil {
					kb = &parsed
				}
			}
		}

		f.mu.Lock()
		f.calls = append(f.calls, recordedCall{method: method, contentType: ct, rawBody: string(rawBytes), body: body, kb: kb})
		custom := f.customReply
		msgID := f.nextMsgID
		f.nextMsgID++
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if custom != nil {
			if status, resp, handled := custom(method, body); handled {
				w.WriteHeader(status)
				_ = json.NewEncoder(w).Encode(resp)
				return
			}
		}

		switch method {
		case "getMe":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"result": map[string]any{
					"id": 999, "is_bot": true, "first_name": "ediary", "username": "ediary_test_bot",
				},
			})
		case "sendMessage", "sendDocument":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"result": map[string]any{
					"message_id": msgID,
					"chat":       map[string]any{"id": 101},
					"text":       body["text"],
				},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeTGServer) reset() {
	f.mu.Lock()
	f.calls = nil
	f.mu.Unlock()
}

func (f *fakeTGServer) allCalls() []recordedCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]recordedCall, len(f.calls))
	copy(out, f.calls)
	return out
}

func (f *fakeTGServer) lastTextCall() (recordedCall, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.calls) - 1; i >= 0; i-- {
		if f.calls[i].method == "sendMessage" || f.calls[i].method == "editMessageText" {
			return f.calls[i], true
		}
	}
	return recordedCall{}, false
}

func assertAllCallbackDataValid(t *testing.T, calls []recordedCall) {
	t.Helper()
	for _, c := range calls {
		if c.kb == nil {
			continue
		}
		for _, row := range c.kb.InlineKeyboard {
			for _, b := range row {
				if !ValidateCallbackData(b.CallbackData) {
					t.Fatalf("invalid callback_data %q (%d bytes) on button %q", b.CallbackData, len(b.CallbackData), b.Text)
				}
			}
		}
	}
}

func newTestBot(t *testing.T, now time.Time, allowed []int64, configure func(*domain.Diary, *config.Config)) (*Bot, *fakeTGServer, *storage.SQLiteStore, *time.Time) {
	t.Helper()
	fake := newFakeTGServer(t)
	dbPath := filepath.Join(t.TempDir(), "bot.db")
	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	d := domain.NewDemoDiary("en", now)
	cfg := config.Default()
	cfg.Telegram.APIBaseURL = fake.srv.URL
	cfg.Telegram.AllowedUserIDs = allowed
	if configure != nil {
		configure(d, &cfg)
	}
	if err := st.Save(d); err != nil {
		t.Fatalf("Save initial diary: %v", err)
	}

	curNow := now
	var out, errBuf bytes.Buffer
	b, err := New(Options{
		Store:  st,
		Config: cfg,
		Token:  "123:super-secret-token",
		Stdout: &out,
		Stderr: &errBuf,
		NowFn:  func() time.Time { return curNow },
	})
	if err != nil {
		t.Fatalf("bot.New: %v", err)
	}
	b.client.retryInitial = 5 * time.Millisecond
	b.client.retryMax = 20 * time.Millisecond
	return b, fake, st, &curNow
}

// Regression test: toggling language via inline button `cfg:lang` must complete immediately without deadlocking SQLiteStore.mu.
func TestBotLangSwitchNoDeadlock(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	b, fake, st, _ := newTestBot(t, now, []int64{101}, nil)
	ctx := context.Background()
	user := User{ID: 101, FirstName: "Alex"}

	done := make(chan struct{})
	go func() {
		defer close(done)
		b.ProcessUpdate(ctx, Update{
			CallbackQuery: &CallbackQuery{
				ID:      "lang1",
				From:    user,
				Message: &Message{MessageID: 100, Chat: Chat{ID: 101}},
				Data:    "cfg:lang",
			},
		})
		b.ProcessUpdate(ctx, Update{
			CallbackQuery: &CallbackQuery{
				ID:      "lang2",
				From:    user,
				Message: &Message{MessageID: 100, Chat: Chat{ID: 101}},
				Data:    "cfg:lang",
			},
		})
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("DEADLOCK regression: cfg:lang hung while switching language!")
	}

	d, _ := st.Load()
	if d.Settings.Language != "en" {
		t.Fatalf("expected en -> ru -> en round-trip, got %q", d.Settings.Language)
	}
	var setCmdCount int
	for _, c := range fake.allCalls() {
		if c.method == "setMyCommands" {
			setCmdCount++
		}
	}
	if setCmdCount != 2 {
		t.Fatalf("expected 2 setMyCommands calls on 2 language toggles, got %d", setCmdCount)
	}
}

func TestRuntimeUnpairIDBasedSubjectSafetyFrozenAndScaleValidation(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	b, fake, st, _ := newTestBot(t, now, nil, nil)
	ctx := context.Background()

	code, _ := b.auth.GeneratePairCode()
	b.ProcessUpdate(ctx, Update{
		UpdateID: 1,
		Message:  &Message{MessageID: 1, From: &User{ID: 555, FirstName: "Alex"}, Chat: Chat{ID: 555}, Text: "/pair " + code},
	})
	if !b.auth.IsAuthorized(555) {
		t.Fatalf("expected user 555 authorized")
	}

	extStore, err := storage.OpenSQLite(st.Path(), "en")
	if err != nil {
		t.Fatalf("open extStore: %v", err)
	}
	defer extStore.Close()
	if err := extStore.ClearBotUsers(); err != nil {
		t.Fatalf("ClearBotUsers: %v", err)
	}
	fake.reset()
	b.ProcessUpdate(ctx, Update{
		UpdateID: 2,
		Message:  &Message{MessageID: 2, From: &User{ID: 555, FirstName: "Alex"}, Chat: Chat{ID: 555}, Text: "/menu"},
	})
	if len(fake.allCalls()) != 0 {
		t.Fatalf("unpaired user still received bot reply without daemon restart")
	}

	_ = st.UpsertBotUser(storage.BotUser{UserID: 555, ChatID: 555, FirstName: "Alex", PairedAt: now})

	d0, _ := st.Load()
	phys, ok := d0.GetSubject("Physics")
	if !ok {
		t.Fatalf("expected Physics in demo diary")
	}
	_, _ = extStore.Update(func(d *domain.Diary) error {
		d.EnsureSubject(d.OperationalYear(), "Algebra", now)
		return nil
	})
	b.ProcessUpdate(ctx, Update{
		CallbackQuery: &CallbackQuery{
			ID:      "c1",
			From:    User{ID: 555, FirstName: "Alex"},
			Message: &Message{MessageID: 100, Chat: Chat{ID: 555}},
			Data:    fmt.Sprintf("ga:s:%d", phys.ID),
		},
	})
	last, _ := fake.lastTextCall()
	if !strings.Contains(fmt.Sprint(last.body["text"]), "Physics") {
		t.Fatalf("ID-based callback did not pick Physics: %v", last.body["text"])
	}

	fake.reset()
	b.ProcessUpdate(ctx, Update{
		CallbackQuery: &CallbackQuery{
			ID:      "c2",
			From:    User{ID: 555, FirstName: "Alex"},
			Message: &Message{MessageID: 100, Chat: Chat{ID: 555}},
			Data:    "ga:v:9500",
		},
	})
	sawAlert := false
	for _, c := range fake.allCalls() {
		if c.method == "answerCallbackQuery" && strings.Contains(fmt.Sprint(c.body["text"]), "outside") {
			sawAlert = true
		}
	}
	if !sawAlert {
		t.Fatalf("out-of-scale value 9500 on Scale5 was not rejected")
	}

	// Freeze period 2 -> both /add and scard:del must refuse to mutate grades in frozen period 2.
	_, _ = st.Update(func(d *domain.Diary) error {
		d.FreezePeriod(2, now)
		return nil
	})
	dBefore, _ := st.Load()
	origGrades := len(dBefore.Grades)
	var p2GradeID int
	for _, g := range dBefore.Grades {
		if g.Period == 2 && g.Subject == "Physics" {
			p2GradeID = g.ID
			break
		}
	}

	fake.reset()
	b.ProcessUpdate(ctx, Update{
		UpdateID: 10,
		Message:  &Message{MessageID: 10, From: &User{ID: 555, FirstName: "Alex"}, Chat: Chat{ID: 555}, Text: "/add Mathematics 5"},
	})
	b.ProcessUpdate(ctx, Update{
		CallbackQuery: &CallbackQuery{
			ID:      "c3",
			From:    User{ID: 555, FirstName: "Alex"},
			Message: &Message{MessageID: 100, Chat: Chat{ID: 555}},
			Data:    fmt.Sprintf("scard:del:%d:%d", phys.ID, p2GradeID),
		},
	})
	dAfter, _ := st.Load()
	if len(dAfter.Grades) != origGrades {
		t.Fatalf("frozen period 2 was mutated via /add or scard:del: before=%d after=%d", origGrades, len(dAfter.Grades))
	}
	assertAllCallbackDataValid(t, fake.allCalls())
}

func TestBotV2CalcFocusReviewExportMuteEmptyPresetsAndHolidaySchedule(t *testing.T) {
	now := time.Date(2026, 12, 21, 7, 30, 0, 0, time.Local)
	b, fake, st, curNow := newTestBot(t, now, []int64{101}, func(_ *domain.Diary, cfg *config.Config) {
		cfg.PomodoroPresets = nil // verify empty PomodoroPresets never panics on completion
	})
	ctx := context.Background()
	user := User{ID: 101, FirstName: "Alex"}

	send := func(id int, txt string) {
		b.ProcessUpdate(ctx, Update{
			UpdateID: int64(id),
			Message:  &Message{MessageID: id, From: &user, Chat: Chat{ID: 101}, Text: txt},
		})
	}
	cb := func(id, data string) {
		b.ProcessUpdate(ctx, Update{
			CallbackQuery: &CallbackQuery{ID: id, From: user, Message: &Message{MessageID: 100, Chat: Chat{ID: 101}}, Data: data},
		})
	}

	// 1. /calc Mathematics -> +5.
	send(1, "/calc Mathematics")
	cb("q1", "calc:a:500")
	last, _ := fake.lastTextCall()
	if !strings.Contains(fmt.Sprint(last.body["text"]), "Simulated:") {
		t.Fatalf("expected /calc simulation output, got: %v", last.body["text"])
	}

	// 2. /focus -> start -> expire via scheduler with empty PomodoroPresets (no %0 panic!).
	d0, _ := st.Load()
	origSess := len(d0.StudySessions)
	send(2, "/focus")
	cb("q2", "fo:start")
	*curNow = curNow.Add(30 * time.Minute)
	b.checkPomodoroCompletion(ctx, b.auth.PairedChats(), *curNow)
	d2, _ := st.Load()
	if d2.ActiveTimer != nil || len(d2.StudySessions) != origSess+1 {
		t.Fatalf("expected expired timer to log study session without panic, timer=%+v sessions=%d", d2.ActiveTimer, len(d2.StudySessions))
	}
	*curNow = now

	// 3. /review -> reveal -> rate Good (3).
	send(3, "/review")
	dRev, _ := st.Load()
	cardID := dRev.ReviewCards[0].ID
	cb("q4", fmt.Sprintf("rv:rev:%d", cardID))
	cb("q5", fmt.Sprintf("rv:r:%d:3", cardID))
	dRevAfter, _ := st.Load()
	if dRevAfter.ReviewCards[0].Repetitions != 1 || dRevAfter.ReviewCards[0].IntervalDays != 1 {
		t.Fatalf("expected SM-2 review to update card, got %+v", dRevAfter.ReviewCards[0])
	}

	// 4. /export html -> sends multipart sendDocument.
	fake.reset()
	send(4, "/export html")
	sentDoc := false
	for _, c := range fake.allCalls() {
		if c.method == "sendDocument" && strings.Contains(c.contentType, "multipart/form-data") && strings.Contains(c.rawBody, "<svg") {
			sentDoc = true
		}
	}
	if !sentDoc {
		t.Fatalf("expected /export html to upload HTML report via sendDocument multipart")
	}

	// 5. /mute & Holiday silence: today=Dec 21 is last day of holiday, tomorrow=Dec 22 is school day.
	send(5, "/mute 24h")
	if !b.isMuted(*curNow) {
		t.Fatalf("expected /mute 24h to activate mute")
	}
	send(6, "/mute off")
	if b.isMuted(*curNow) {
		t.Fatalf("expected /mute off to clear mute")
	}

	_, _ = st.Update(func(d *domain.Diary) error {
		d.AddHoliday(domain.HolidayInput{Name: "Single Day Break", StartDate: "2026-12-21", EndDate: "2026-12-21"}, *curNow)
		return nil
	})
	// Morning (07:30 on holiday Dec 21) -> silenced.
	fake.reset()
	b.checkReminders(ctx)
	if len(fake.allCalls()) != 0 {
		t.Fatalf("expected morning digest silenced on holiday, got %d calls", len(fake.allCalls()))
	}
	// Evening (19:30 on last holiday day Dec 21, when tomorrow Dec 22 is a school day) -> evening digest MUST fire!
	*curNow = time.Date(2026, 12, 21, 19, 30, 0, 0, time.Local)
	fake.reset()
	b.checkReminders(ctx)
	if len(fake.allCalls()) == 0 {
		t.Fatalf("expected evening digest on last evening of holiday before school day")
	}

	// 6. Midnight rollover and external language change sync.
	*curNow = time.Date(2026, 12, 22, 8, 0, 0, 0, time.Local)
	sess, _ := b.sessions.Get(101)
	if sess.schedDay != 1 {
		t.Fatalf("schedDay did not roll over to Tuesday (1), got %d", sess.schedDay)
	}

	b.lastCmdLang = "en"
	_, _ = st.Update(func(d *domain.Diary) error {
		d.Settings.Language = "ru"
		return nil
	})
	fake.reset()
	b.syncCommandsIfLangChanged(ctx)
	syncedCmds := false
	for _, c := range fake.allCalls() {
		if c.method == "setMyCommands" {
			syncedCmds = true
		}
	}
	if !syncedCmds {
		t.Fatalf("external language switch did not call setMyCommands")
	}

	assertAllCallbackDataValid(t, fake.allCalls())
}

func TestHTMLTruncationPreservesValidTags(t *testing.T) {
	deepHTML := "<b><i><u><code>" + strings.Repeat("Привет &amp; Hello ", 300) + "</code></u></i></b>"
	for _, limit := range []int{25, 64, MaxMessageRunes} {
		clipped := TruncateTelegramHTML(deepHTML, limit)
		if got := utf8.RuneCountInString(clipped); got > limit {
			t.Fatalf("TruncateTelegramHTML(limit=%d) exceeded limit: got %d", limit, got)
		}
		if strings.Contains(clipped, "<code>") && !strings.Contains(clipped, "</code>") {
			t.Fatalf("TruncateTelegramHTML(limit=%d) failed to close <code>", limit)
		}
	}
}
