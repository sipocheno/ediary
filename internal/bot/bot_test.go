package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
	method string
	body   map[string]any
	kb     *InlineKeyboardMarkup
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

		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)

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
		f.calls = append(f.calls, recordedCall{method: method, body: body, kb: kb})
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
		case "sendMessage":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"result": map[string]any{
					"message_id": msgID,
					"chat":       map[string]any{"id": body["chat_id"]},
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

func hasCallbackButton(kb *InlineKeyboardMarkup, target string) bool {
	if kb == nil {
		return false
	}
	for _, row := range kb.InlineKeyboard {
		for _, b := range row {
			if b.CallbackData == target {
				return true
			}
		}
	}
	return false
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

func TestBotHomeFormattingGradesButtonAndLessonTimePickerBack(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	b, fake, _, _ := newTestBot(t, now, []int64{101}, nil)
	ctx := context.Background()

	// 1. /menu must render clean average without literal "%s" and include nav:gr:0 button.
	b.ProcessUpdate(ctx, Update{
		UpdateID: 1,
		Message: &Message{
			MessageID: 1,
			From:      &User{ID: 101, FirstName: "Alex"},
			Chat:      Chat{ID: 101},
			Text:      "/menu",
		},
	})
	last, ok := fake.lastTextCall()
	if !ok {
		t.Fatalf("expected sendMessage for /menu")
	}
	homeText := fmt.Sprint(last.body["text"])
	if strings.Contains(homeText, "%s") {
		t.Fatalf("renderHome leaked literal %%s: %q", homeText)
	}
	if !hasCallbackButton(last.kb, "nav:gr:0") {
		t.Fatalf("renderHome missing reachable nav:gr:0 grades button: %+v", last.kb)
	}

	// 2. Clicking nav:gr:0 renders the Grades screen cleanly.
	b.ProcessUpdate(ctx, Update{
		CallbackQuery: &CallbackQuery{
			ID:      "gr1",
			From:    User{ID: 101, FirstName: "Alex"},
			Message: &Message{MessageID: 100, Chat: Chat{ID: 101}},
			Data:    "nav:gr:0",
		},
	})
	last, _ = fake.lastTextCall()
	if !strings.Contains(fmt.Sprint(last.body["text"]), "Recent Grades") {
		t.Fatalf("expected Recent Grades screen, got: %v", last.body["text"])
	}

	// 3. Adding a lesson on Wednesday (day=2) with Odd parity (1): Back button must return to nav:sc:2:1.
	b.ProcessUpdate(ctx, Update{
		CallbackQuery: &CallbackQuery{
			ID:      "sc1",
			From:    User{ID: 101, FirstName: "Alex"},
			Message: &Message{MessageID: 100, Chat: Chat{ID: 101}},
			Data:    "nav:sc:2:1",
		},
	})
	b.ProcessUpdate(ctx, Update{
		CallbackQuery: &CallbackQuery{
			ID:      "sc2",
			From:    User{ID: 101, FirstName: "Alex"},
			Message: &Message{MessageID: 100, Chat: Chat{ID: 101}},
			Data:    "la:d:2",
		},
	})
	last, _ = fake.lastTextCall()
	if !hasCallbackButton(last.kb, "nav:sc:2:1") {
		t.Fatalf("renderLessonTimePicker Back button must target nav:sc:2:1, got %+v", last.kb)
	}
	assertAllCallbackDataValid(t, fake.allCalls())
}

func TestBotRunFatalOn409ConflictAnd401Unauthorized(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)

	for _, tc := range []struct {
		name       string
		status     int
		errCode    int
		desc       string
		wantSubstr string
	}{
		{"409 conflict", http.StatusConflict, 409, "Conflict: terminated by other getUpdates request", "409"},
		{"401 unauthorized", http.StatusUnauthorized, 401, "Unauthorized", "authentication error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, fake, _, _ := newTestBot(t, now, []int64{101}, nil)
			pollCalls := 0
			fake.customReply = func(method string, _ map[string]any) (int, any, bool) {
				if method == "getUpdates" {
					pollCalls++
					return tc.status, map[string]any{
						"ok":          false,
						"error_code":  tc.errCode,
						"description": tc.desc,
					}, true
				}
				return 0, nil, false
			}

			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()

			err := b.Run(ctx)
			if err == nil || !strings.Contains(err.Error(), tc.wantSubstr) {
				t.Fatalf("expected immediate fatal error containing %q, got %v", tc.wantSubstr, err)
			}
			if pollCalls != 1 {
				t.Fatalf("expected Run() to abort on first fatal poll error without retrying, got %d poll calls", pollCalls)
			}
		})
	}
}

func TestBotPairingLockoutExpiryAndUnauthorizedSilence(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	b, fake, st, curNow := newTestBot(t, now, nil, nil)
	ctx := context.Background()

	// 1. Unauthorized user before any pairing code exists -> silently ignored.
	b.ProcessUpdate(ctx, Update{
		UpdateID: 1,
		Message: &Message{
			MessageID: 1,
			From:      &User{ID: 777, FirstName: "Stranger"},
			Chat:      Chat{ID: 777},
			Text:      "/start",
		},
	})
	if len(fake.allCalls()) != 0 {
		t.Fatalf("expected 0 API calls for unauthorized user, got %d", len(fake.allCalls()))
	}

	// 2. Generate pair code, test 5 failed attempts -> lockout; 6th attempt silently ignored.
	code, err := b.auth.GeneratePairCode()
	if err != nil || len(code) != 7 {
		t.Fatalf("unexpected pair code %q err=%v", code, err)
	}
	for i := range 5 {
		b.ProcessUpdate(ctx, Update{
			UpdateID: int64(10 + i),
			Message: &Message{
				MessageID: 10 + i,
				From:      &User{ID: 777, FirstName: "Stranger"},
				Chat:      Chat{ID: 777},
				Text:      "/pair 000-000",
			},
		})
	}
	last, ok := fake.lastTextCall()
	if !ok || !strings.Contains(fmt.Sprint(last.body["text"]), "Too many failed") {
		t.Fatalf("expected lockout message after 5 bad attempts, got %+v", last.body)
	}
	if b.auth.IsAuthorized(777) {
		t.Fatalf("stranger must not be authorized after lockout")
	}
	fake.reset()
	b.ProcessUpdate(ctx, Update{
		UpdateID: 16,
		Message: &Message{
			MessageID: 16,
			From:      &User{ID: 777, FirstName: "Stranger"},
			Chat:      Chat{ID: 777},
			Text:      "/pair 000-000",
		},
	})
	if len(fake.allCalls()) != 0 {
		t.Fatalf("expected 0 API calls after pair flow was locked/closed, got %d", len(fake.allCalls()))
	}

	// 3. Expired TTL check.
	code2, _ := b.auth.GeneratePairCode()
	*curNow = now.Add(11 * time.Minute)
	fake.reset()
	b.ProcessUpdate(ctx, Update{
		UpdateID: 20,
		Message: &Message{
			MessageID: 20,
			From:      &User{ID: 555, FirstName: "Owner"},
			Chat:      Chat{ID: 555},
			Text:      "/pair " + code2,
		},
	})
	last, ok = fake.lastTextCall()
	if !ok || !strings.Contains(fmt.Sprint(last.body["text"]), "expired") {
		t.Fatalf("expected expired message, got %+v", last.body)
	}

	// 4. Successful pairing persists to bot_users, burns code, and renders home menu.
	code3, _ := b.auth.GeneratePairCode()
	fake.reset()
	b.ProcessUpdate(ctx, Update{
		UpdateID: 30,
		Message: &Message{
			MessageID: 30,
			From:      &User{ID: 555, Username: "owner", FirstName: "Alex"},
			Chat:      Chat{ID: 555},
			Text:      "/pair " + code3,
		},
	})
	if !b.auth.IsAuthorized(555) {
		t.Fatalf("expected user 555 to be authorized after valid /pair")
	}
	users, err := st.ListBotUsers()
	if err != nil || len(users) != 1 || users[0].UserID != 555 {
		t.Fatalf("expected persisted bot_user 555, got %+v err=%v", users, err)
	}
	// Another user trying the burned code is silently ignored.
	fake.reset()
	b.ProcessUpdate(ctx, Update{
		UpdateID: 31,
		Message: &Message{
			MessageID: 31,
			From:      &User{ID: 888, FirstName: "Other"},
			Chat:      Chat{ID: 888},
			Text:      "/pair " + code3,
		},
	})
	if len(fake.allCalls()) != 0 {
		t.Fatalf("expected 0 API calls after pair code was burned, got %d", len(fake.allCalls()))
	}
}

func TestBotExpiredSessionSafetyAndStaticUnpairNote(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	b, fake, st, _ := newTestBot(t, now, []int64{101}, nil)
	ctx := context.Background()
	user := User{ID: 101, FirstName: "Alex"}
	cb := func(id, data string) {
		b.ProcessUpdate(ctx, Update{
			CallbackQuery: &CallbackQuery{
				ID:      id,
				From:    user,
				Message: &Message{MessageID: 100, Chat: Chat{ID: 101}},
				Data:    data,
			},
		})
	}

	dBefore, _ := st.Load()
	origLessons := len(dBefore.Schedule)
	origAtt := len(dBefore.Attendance)

	// Clicking stale skip or subject-index buttons after a restart/TTL expiry must not insert
	// empty records and must emit SessionExpired for every button.
	for i, data := range []string{"la:r:skip", "raa:skip", "hwa:s:0", "rar:s:0", "raa:s:0", "la:s:0"} {
		b.sessions.Delete(101)
		cb(fmt.Sprintf("e%d", i+1), data)
	}

	dAfter, _ := st.Load()
	if len(dAfter.Schedule) != origLessons || len(dAfter.Attendance) != origAtt {
		t.Fatalf("expired session callbacks created empty records: lessons %d->%d att %d->%d",
			origLessons, len(dAfter.Schedule), origAtt, len(dAfter.Attendance))
	}

	expiredToasts := 0
	for _, c := range fake.allCalls() {
		if c.method == "answerCallbackQuery" && strings.Contains(fmt.Sprint(c.body["text"]), "Session expired") {
			expiredToasts++
		}
	}
	if expiredToasts != 6 {
		t.Fatalf("expected 6 SessionExpired toasts, got %d", expiredToasts)
	}

	// Static allowed_user_ids user receives explanatory note on /unpair instead of fake unlink.
	fake.reset()
	b.ProcessUpdate(ctx, Update{
		UpdateID: 50,
		Message: &Message{
			MessageID: 50,
			From:      &user,
			Chat:      Chat{ID: 101},
			Text:      "/unpair",
		},
	})
	last, _ := fake.lastTextCall()
	if !strings.Contains(fmt.Sprint(last.body["text"]), "allowed_user_ids") {
		t.Fatalf("expected static allowed_user_ids note on /unpair, got %v", last.body["text"])
	}
}

func TestBotGradeWizardUndoAndCallbackDataLimitWithLongRussianSubjects(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	longSubj := "История мировой художественной культуры и искусства (углублённый курс)"
	b, fake, st, _ := newTestBot(t, now, []int64{101}, func(d *domain.Diary, _ *config.Config) {
		d.Settings.Language = "ru"
		d.AddGrade(domain.GradeInput{Subject: longSubj, Value: 4, Weight: 1, Period: 2, Date: now}, now)
	})
	ctx := context.Background()
	user := User{ID: 101, FirstName: "Alex"}
	cb := func(id, data string) {
		b.ProcessUpdate(ctx, Update{
			CallbackQuery: &CallbackQuery{
				ID:      id,
				From:    user,
				Message: &Message{MessageID: 100, Chat: Chat{ID: 101}},
				Data:    data,
			},
		})
	}

	// Open grade wizard -> choose long Russian subject -> choose mark 5 -> choose Test x2 -> save.
	cb("q1", "ga:start")
	last, _ := fake.lastTextCall()
	var subjCB string
	for _, row := range last.kb.InlineKeyboard {
		for _, button := range row {
			if strings.HasPrefix(button.Text, "История мировой") {
				subjCB = button.CallbackData
			}
		}
	}
	if subjCB == "" {
		t.Fatalf("long Russian subject button not found in wizard keyboard")
	}

	cb("q2", subjCB)
	cb("q3", "ga:v:5")
	cb("q4", "ga:w:test:200")
	cb("q5", "ga:save")

	assertAllCallbackDataValid(t, fake.allCalls())

	reloaded, err := st.Load()
	if err != nil {
		t.Fatalf("reload DB: %v", err)
	}
	var addedID int
	for _, g := range reloaded.Grades {
		if g.Subject == longSubj && g.Value == 5 && g.Weight == 2.0 {
			addedID = g.ID
		}
	}
	if addedID == 0 {
		t.Fatalf("expected grade 5 (x2) for long Russian subject to be saved in SQLite")
	}

	// Undo via inline button ga:undo:<id>.
	cb("q6", fmt.Sprintf("ga:undo:%d", addedID))
	reloaded2, _ := st.Load()
	if _, stillThere := reloaded2.GetGradeByID(addedID); stillThere {
		t.Fatalf("expected ga:undo:%d to remove the grade from SQLite", addedID)
	}

	ansCount := 0
	for _, c := range fake.allCalls() {
		if c.method == "answerCallbackQuery" {
			ansCount++
		}
	}
	if ansCount != 6 {
		t.Fatalf("expected 6 answerCallbackQuery calls, got %d", ansCount)
	}
}

func TestBotScheduleAndHomeworkRecurringSubtaskCallbacks(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	b, fake, st, _ := newTestBot(t, now, []int64{101}, nil)
	ctx := context.Background()
	user := User{ID: 101, FirstName: "Alex"}
	cb := func(id, data string) {
		b.ProcessUpdate(ctx, Update{
			CallbackQuery: &CallbackQuery{
				ID:      id,
				From:    user,
				Message: &Message{MessageID: 100, Chat: Chat{ID: 101}},
				Data:    data,
			},
		})
	}

	// 1. Schedule: open Monday -> open lesson #1 -> cycle parity -> add lesson on Wed -> delete lesson #1.
	cb("s1", "nav:sc:0:0")
	cb("s2", "le:v:1")
	cb("s3", "le:par:1")
	d1, _ := st.Load()
	if l, ok := d1.GetLessonByID(1); !ok || l.WeekParity != domain.WeekOdd {
		t.Fatalf("expected lesson #1 parity to cycle to Odd, got %+v ok=%v", l, ok)
	}

	origLessonCount := len(d1.Schedule)
	cb("s4", "la:d:2")
	cb("s5", "la:t:0")
	cb("s6", "la:s:0")
	cb("s7", "la:r:skip")
	d2, _ := st.Load()
	if len(d2.Schedule) != origLessonCount+1 {
		t.Fatalf("expected new lesson added via wizard, got %d vs %d", len(d2.Schedule), origLessonCount)
	}

	cb("s8", "le:del:1")
	cb("s9", "le:delok:1")
	d3, _ := st.Load()
	if _, still := d3.GetLessonByID(1); still {
		t.Fatalf("expected lesson #1 to be deleted")
	}

	// 2. Homework: toggle subtask #2 on recurring HW #1, then complete HW #1 -> spawns next weekly HW.
	origHWCount := len(d3.Homeworks)
	cb("h1", "hw:v:1")
	cb("h2", "hw:sub:1:2")
	d4, _ := st.Load()
	hw1, _ := d4.GetHomeworkByID(1)
	if !hw1.Subtasks[1].Done {
		t.Fatalf("expected subtask #2 to be toggled done")
	}

	cb("h3", "hw:done:1")
	d5, _ := st.Load()
	hw1After, _ := d5.GetHomeworkByID(1)
	if !hw1After.Done || len(d5.Homeworks) != origHWCount+1 {
		t.Fatalf("expected recurring HW completion to spawn next occurrence: done=%v count=%d (orig %d)", hw1After.Done, len(d5.Homeworks), origHWCount)
	}

	assertAllCallbackDataValid(t, fake.allCalls())
}

func TestBotSlashCommands(t *testing.T) {
	// Monday 08:50 -> Lesson #1 Mathematics (08:30-09:15) is live!
	now := time.Date(2026, 12, 21, 8, 50, 0, 0, time.Local)
	b, fake, st, _ := newTestBot(t, now, []int64{101}, nil)
	ctx := context.Background()
	send := func(id int, txt string) {
		b.ProcessUpdate(ctx, Update{
			UpdateID: int64(id),
			Message: &Message{
				MessageID: id,
				From:      &User{ID: 101, FirstName: "Alex"},
				Chat:      Chat{ID: 101},
				Text:      txt,
			},
		})
	}

	send(1, "/now")
	last, _ := fake.lastTextCall()
	if !strings.Contains(fmt.Sprint(last.body["text"]), "Lesson 1: Mathematics") {
		t.Fatalf("expected /now to include bell lesson number, got: %v", last.body["text"])
	}

	send(2, "/today")
	last, _ = fake.lastTextCall()
	if !strings.Contains(fmt.Sprint(last.body["text"]), "Mathematics") {
		t.Fatalf("expected /today to include today's schedule, got: %v", last.body["text"])
	}

	send(3, "/add Physics 5 x2 @test Slash unit test")
	send(4, "/hw Mathematics +2d ! @weekly Slash HW task")
	send(5, "/lesson sat 10:25 Biology odd 105")
	send(6, "/stats Mathematics")
	last, _ = fake.lastTextCall()
	if !strings.Contains(fmt.Sprint(last.body["text"]), "Mathematics") {
		t.Fatalf("expected /stats Mathematics card, got: %v", last.body["text"])
	}

	d, _ := st.Load()
	foundGrade, foundHW, foundLesson := false, false, false
	for _, g := range d.Grades {
		if g.Subject == "Physics" && g.Comment == "Slash unit test" && g.Weight == 2.0 {
			foundGrade = true
		}
	}
	for _, h := range d.Homeworks {
		if h.Subject == "Mathematics" && h.Task == "Slash HW task" && h.Priority {
			foundHW = true
		}
	}
	for _, l := range d.Schedule {
		if l.Day == 5 && l.Subject == "Biology" && l.Room == "105" && l.WeekParity == domain.WeekOdd {
			foundLesson = true
		}
	}
	if !foundGrade || !foundHW || !foundLesson {
		t.Fatalf("slash commands did not persist: grade=%v hw=%v lesson=%v", foundGrade, foundHW, foundLesson)
	}
}

func TestBotSchedulerIdempotencyEmptySundayMidnightWindowAndBackToBackAlert(t *testing.T) {
	// 1. Midnight wrap-around check: target 23:58 evaluated at 00:01 must match!
	afterMidnight := time.Date(2026, 12, 22, 0, 1, 0, 0, time.Local)
	if !inReminderWindow(afterMidnight, "23:58") {
		t.Fatalf("expected inReminderWindow(00:01, '23:58') to be true")
	}
	if got := reminderWindowDateKey(afterMidnight, "23:58"); got != "2026-12-21" {
		t.Fatalf("expected logical date key 2026-12-21 for 00:01 in 23:58 window, got %q", got)
	}
	if inReminderWindow(time.Date(2026, 12, 22, 0, 5, 0, 0, time.Local), "23:58") {
		t.Fatalf("expected 00:05 to be outside 5-minute window starting at 23:58")
	}

	// 2. Empty Sunday -> must NOT send empty morning digest.
	sunday := time.Date(2026, 12, 20, 7, 30, 0, 0, time.Local)
	bEmpty, fakeEmpty, stEmpty, _ := newTestBot(t, sunday, nil, func(d *domain.Diary, cfg *config.Config) {
		d.Homeworks = nil
		d.Exams = nil
		d.Schedule = nil
		cfg.Telegram.Reminders = config.TelegramRemindersConfig{
			Enabled:     true,
			MorningTime: "07:30",
			EveningTime: "19:30",
		}
	})
	_ = stEmpty.UpsertBotUser(storage.BotUser{UserID: 101, ChatID: 101, FirstName: "Alex", PairedAt: sunday})
	bEmpty.auth.mu.Lock()
	_ = bEmpty.auth.reloadPairedLocked()
	bEmpty.auth.mu.Unlock()
	bEmpty.checkReminders(context.Background())
	if len(fakeEmpty.allCalls()) != 0 {
		t.Fatalf("expected 0 sends for empty Sunday morning digest, got %d", len(fakeEmpty.allCalls()))
	}

	// 3. Monday reminders: morning digest, back-to-back lesson alert, evening digest with TomorrowExamsHeader,
	//    and retry after transient network failure.
	now := time.Date(2026, 12, 21, 7, 30, 0, 0, time.Local)
	b, fake, st, curNow := newTestBot(t, now, nil, func(d *domain.Diary, cfg *config.Config) {
		// Add back-to-back lessons (0-minute break): 16:00-16:45 -> 16:45-17:30.
		d.AddLesson(domain.LessonInput{Day: 0, StartTime: "16:00", Subject: "Club", Room: "101"}, now)
		d.AddLesson(domain.LessonInput{Day: 0, StartTime: "16:45", Subject: "Chess", Room: "102"}, now)
		// Add an exam tomorrow (2026-12-22).
		d.AddExam(domain.ExamInput{Subject: "Physics", Title: "Tomorrow Quiz", Kind: "Quiz", Date: "2026-12-22"}, now)
		cfg.Telegram.Reminders = config.TelegramRemindersConfig{
			Enabled:         true,
			MorningTime:     "07:30",
			EveningTime:     "19:30",
			BeforeLessonMin: 5,
		}
	})
	_ = st.UpsertBotUser(storage.BotUser{UserID: 101, ChatID: 101, FirstName: "Alex", PairedAt: now})
	b.auth.mu.Lock()
	_ = b.auth.reloadPairedLocked()
	b.auth.mu.Unlock()

	ctx := context.Background()

	// Morning digest: fail first attempt with 500 -> must NOT mark sent; succeed on next tick.
	failFirst := true
	fake.customReply = func(method string, _ map[string]any) (int, any, bool) {
		if method == "sendMessage" && failFirst {
			return http.StatusInternalServerError, map[string]any{
				"ok": false, "error_code": 500, "description": "temporary outage",
			}, true
		}
		return 0, nil, false
	}
	b.checkReminders(ctx)
	failFirst = false
	fake.reset()

	b.checkReminders(ctx)
	b.checkReminders(ctx)
	if cnt := len(fake.allCalls()); cnt != 1 {
		t.Fatalf("expected exactly 1 morning digest send after recovery, got %d", cnt)
	}

	// Back-to-back lesson alert at 16:42 (3 min before 16:45 Chess while still in Club).
	fake.reset()
	*curNow = time.Date(2026, 12, 21, 16, 42, 0, 0, time.Local)
	b.checkReminders(ctx)
	b.checkReminders(ctx)
	calls := fake.allCalls()
	if len(calls) != 1 || !strings.Contains(fmt.Sprint(calls[0].body["text"]), "Chess") {
		t.Fatalf("expected 1 before-lesson alert for back-to-back Chess lesson, got %+v", calls)
	}

	// Evening digest at 19:31 must use "Exams tomorrow" header (not "next 3 days").
	fake.reset()
	*curNow = time.Date(2026, 12, 21, 19, 31, 0, 0, time.Local)
	b.checkReminders(ctx)
	b.checkReminders(ctx)
	calls = fake.allCalls()
	if len(calls) != 1 {
		t.Fatalf("expected exactly 1 evening digest send, got %d", len(calls))
	}
	eveText := fmt.Sprint(calls[0].body["text"])
	if !strings.Contains(eveText, "Exams tomorrow") || strings.Contains(eveText, "next 3 days") {
		t.Fatalf("expected TomorrowExamsHeader in evening digest, got: %s", eveText)
	}
}

func TestClientTokenRedactionSocks5RejectionNotModifiedRetry429AndHTMLTruncation(t *testing.T) {
	// 1. NewClient rejects socks5:// proxy URL.
	if _, err := NewClient("https://api.telegram.org", "123:tok", "socks5://127.0.0.1:1080", 30); err == nil {
		t.Fatalf("expected NewClient to reject socks5:// proxy")
	}

	// 2. Transport error redacts bot token completely.
	closedSrv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	closedURL := closedSrv.URL
	closedSrv.Close()
	cClosed, err := NewClient(closedURL, "999999:TOP_SECRET_BOT_TOKEN", "", 5)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	cClosed.maxRetries = 0
	_, err = cClosed.GetMe(context.Background())
	if err == nil {
		t.Fatalf("expected transport error against closed server")
	}
	if strings.Contains(err.Error(), "TOP_SECRET_BOT_TOKEN") {
		t.Fatalf("bot token leaked into error string: %v", err)
	}

	// 3. "message is not modified" & 429 retry.
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	b, fake, _, _ := newTestBot(t, now, []int64{101}, nil)
	b.client.maxRetryAfter = 5 * time.Millisecond
	ctx := context.Background()

	sendAttempts := 0
	fake.customReply = func(method string, _ map[string]any) (int, any, bool) {
		switch method {
		case "editMessageText":
			return http.StatusBadRequest, map[string]any{
				"ok":          false,
				"error_code":  400,
				"description": "Bad Request: message is not modified: specified new message content is the same",
			}, true
		case "sendMessage":
			sendAttempts++
			if sendAttempts == 1 {
				return http.StatusTooManyRequests, map[string]any{
					"ok":          false,
					"error_code":  429,
					"description": "Too Many Requests: retry after 1",
					"parameters":  map[string]any{"retry_after": 1},
				}, true
			}
		}
		return 0, nil, false
	}

	if err := b.client.EditMessageText(ctx, 101, 55, "<b>same</b>", nil); err != nil {
		t.Fatalf("expected message-is-not-modified to return nil, got %v", err)
	}
	if _, err := b.client.SendMessage(ctx, 101, "<b>retry test</b>", nil); err != nil {
		t.Fatalf("expected 429 retry to succeed on 2nd attempt, got %v", err)
	}
	if sendAttempts != 2 {
		t.Fatalf("expected 2 sendMessage attempts after 429, got %d", sendAttempts)
	}

	// 4. HTML truncation strictly respects any maxRunes even with deep tag nesting.
	deepHTML := "<b><i><u><code>" + strings.Repeat("Привет &amp; Hello ", 300) + "</code></u></i></b>"
	for _, limit := range []int{25, 64, MaxMessageRunes} {
		clipped := TruncateTelegramHTML(deepHTML, limit)
		if got := utf8.RuneCountInString(clipped); got > limit {
			t.Fatalf("TruncateTelegramHTML(limit=%d) exceeded limit: got %d (%q)", limit, got, clipped)
		}
		if strings.Contains(clipped, "<code>") && !strings.Contains(clipped, "</code>") {
			t.Fatalf("TruncateTelegramHTML(limit=%d) failed to close <code>: %q", limit, clipped)
		}
	}
}
