package bot

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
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
	b.client.maxRetryAfter = 20 * time.Millisecond
	return b, fake, st, &curNow
}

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

func TestBotV52WeekSearchCardGradeToSM2MuteUnmutePersistenceAndDoubleTapGuard(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	b, fake, st, _ := newTestBot(t, now, []int64{101}, nil)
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

	// 1. /week renders Weekly Review.
	send(1, "/week")
	last, _ := fake.lastTextCall()
	if !strings.Contains(fmt.Sprint(last.body["text"]), "Weekly Review") {
		t.Fatalf("expected Weekly Review from /week, got: %v", last.body["text"])
	}

	// 2. /search finds grades/exams/lessons.
	send(2, "/search Trigonometry")
	last, _ = fake.lastTextCall()
	if !strings.Contains(fmt.Sprint(last.body["text"]), "Trigonometric equations") {
		t.Fatalf("expected /search to find Trigonometry exam, got: %v", last.body["text"])
	}

	// 3. /card creates an SM-2 flashcard (multi-word subject supported without quotes).
	d0, _ := st.Load()
	origCards := len(d0.ReviewCards)
	send(3, "/card Computer Science What is BFS? | Breadth-first search")
	d1, _ := st.Load()
	if len(d1.ReviewCards) != origCards+1 || d1.ReviewCards[len(d1.ReviewCards)-1].Subject != "Computer Science" ||
		d1.ReviewCards[len(d1.ReviewCards)-1].Answer != "Breadth-first search" {
		t.Fatalf("unexpected /card result: %+v", d1.ReviewCards)
	}

	// 4. Subject card `scard:sm2` creates SM-2 card linked to grade.
	phys, _ := d1.GetSubject("Physics")
	var physGradeID int
	for _, g := range d1.Grades {
		if g.Subject == "Physics" && !g.Draft {
			physGradeID = g.ID
			break
		}
	}
	cb("sm1", fmt.Sprintf("scard:sm2:%d:%d", phys.ID, physGradeID))
	d2, _ := st.Load()
	if len(d2.ReviewCards) != origCards+2 || d2.ReviewCards[len(d2.ReviewCards)-1].SourceGradeID != physGradeID {
		t.Fatalf("expected scard:sm2 to create linked review card, got %+v", d2.ReviewCards)
	}

	// 5. Double-tap guard on `ga:save`: clicking save twice adds ONLY ONE grade.
	origGrades := len(d2.Grades)
	cb("g1", fmt.Sprintf("ga:s:%d", phys.ID))
	cb("g2", "ga:v:500")
	cb("g3", "ga:save")
	cb("g4", "ga:save") // duplicate tap must NOT insert a second grade
	d3, _ := st.Load()
	if len(d3.Grades) != origGrades+1 {
		t.Fatalf("double-tap ga:save created duplicate grade: before=%d after=%d", origGrades, len(d3.Grades))
	}

	// 6. /mute invalid arg shows usage; /mute 2д works; cfg:rem unmutes WITHOUT turning reminders off!
	send(4, "/mute invalid_duration")
	if b.isMuted(now) {
		t.Fatalf("invalid /mute arg should not activate mute")
	}
	send(5, "/mute 2д")
	if !b.isMuted(now) {
		t.Fatalf("expected /mute 2д to activate mute")
	}
	cb("rem1", "cfg:rem")
	if b.isMuted(now) || !b.remindersEnabled() {
		t.Fatalf("cfg:rem while muted must unmute and keep remindersEnabled=true (muted=%v enabled=%v)", b.isMuted(now), b.remindersEnabled())
	}

	// 7. Persistent chat period & includeDrafts survive bot restart (new sessionStore).
	cb("st1", "nav:st:2")
	cb("dr1", "cfg:drafts:st")
	b.sessions = newSessionStore(b.nowFn) // simulate restart
	restoredSess := b.getSession(101)
	if restoredSess.period != 2 || !restoredSess.includeDrafts {
		t.Fatalf("chat session prefs not persisted in bot_state: period=%d drafts=%v", restoredSess.period, restoredSess.includeDrafts)
	}

	assertAllCallbackDataValid(t, fake.allCalls())
}

func TestBotClient429Retry409ConflictTokenRedactionTransientEOFAndSOCKS5(t *testing.T) {
	// 1. 429 RetryAfter succeeds on retry; token is redacted on network errors.
	var attempts atomic.Int32
	fake := newFakeTGServer(t)
	fake.customReply = func(method string, _ map[string]any) (int, any, bool) {
		if method == "getMe" && attempts.Add(1) == 1 {
			return http.StatusTooManyRequests, map[string]any{
				"ok":          false,
				"error_code":  429,
				"description": "Too Many Requests: retry later",
				"parameters":  map[string]any{"retry_after": 1},
			}, true
		}
		return 0, nil, false
	}

	const secretTok = "999999:TOP_SECRET_BOT_TOKEN"
	client, err := NewClient(fake.srv.URL, secretTok, "", 5)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	client.retryInitial = 5 * time.Millisecond
	client.retryMax = 10 * time.Millisecond
	client.maxRetryAfter = 15 * time.Millisecond

	u, err := client.GetMe(context.Background())
	if err != nil || u.Username != "ediary_test_bot" || attempts.Load() != 2 {
		t.Fatalf("expected 429 retry to succeed on attempt 2: u=%+v attempts=%d err=%v", u, attempts.Load(), err)
	}

	// Verify pollTransport has DisableKeepAlives=true.
	if tr, ok := client.pollClient.Transport.(*http.Transport); !ok || !tr.DisableKeepAlives {
		t.Fatalf("expected pollTransport.DisableKeepAlives=true")
	}

	// Verify token redaction on transport error.
	badClient, _ := NewClient("http://127.0.0.1:1", secretTok, "", 5)
	badClient.maxRetries = 0
	_, badErr := badClient.GetMe(context.Background())
	if badErr == nil || strings.Contains(badErr.Error(), secretTok) {
		t.Fatalf("token leaked into error string: %v", badErr)
	}

	// 2. Run() handles transient EOF quietly (no stderr spam) and exits cleanly on 409 conflict.
	var pollCalls atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	eofSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/getMe") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"id": 1, "is_bot": true, "username": "eof_bot"}})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/setMyCommands") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/getUpdates") {
			n := pollCalls.Add(1)
			if n <= 2 {
				// Simulate sudden NAT/proxy socket drop -> io.EOF / io.ErrUnexpectedEOF.
				if hj, ok := w.(http.Hijacker); ok {
					conn, _, err := hj.Hijack()
					if err == nil {
						_ = conn.Close()
						return
					}
				}
			}
			w.Header().Set("Content-Type", "application/json")
			if n == 3 {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": []any{}})
				return
			}
			// 4th call returns 409 conflict -> Run must exit with 409 error.
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": 409, "description": "Conflict: terminated by other getUpdates"})
		}
	}))
	defer eofSrv.Close()
	defer cancel()

	dbPath := filepath.Join(t.TempDir(), "eof.db")
	st, _ := storage.OpenSQLite(dbPath, "en")
	defer st.Close()
	_, _ = st.Load()

	cfg := config.Default()
	cfg.Telegram.APIBaseURL = eofSrv.URL
	cfg.Telegram.AllowedUserIDs = []int64{101}
	var outBuf, errBuf bytes.Buffer
	b, err := New(Options{Store: st, Config: cfg, Token: secretTok, Stdout: &outBuf, Stderr: &errBuf})
	if err != nil {
		t.Fatalf("bot.New: %v", err)
	}
	b.pollEOFWait = 5 * time.Millisecond
	b.pollBackoffInitial = 5 * time.Millisecond
	b.schedInterval = time.Hour

	runErr := b.Run(ctx)
	if runErr == nil || !strings.Contains(runErr.Error(), "409") {
		t.Fatalf("expected 409 conflict error from Run, got %v", runErr)
	}
	if errBuf.Len() != 0 {
		t.Fatalf("expected zero stderr spam for 2 transient EOF drops, got: %q", errBuf.String())
	}

	// 3. Pure-Go SOCKS5 proxy dialer test (RFC 1928 + RFC 1929 username/password auth).
	proxyAddr := startMockSOCKS5Server(t, "alex", "s3cr3t")
	socksClient, err := NewClient(fake.srv.URL, secretTok, "socks5h://alex:s3cr3t@"+proxyAddr, 5)
	if err != nil {
		t.Fatalf("NewClient with socks5h: %v", err)
	}
	attempts.Store(10) // skip 429 branch
	uSocks, err := socksClient.GetMe(context.Background())
	if err != nil || uSocks.Username != "ediary_test_bot" {
		t.Fatalf("GetMe via SOCKS5 failed: u=%+v err=%v", uSocks, err)
	}
	badAuthClient, _ := NewClient(fake.srv.URL, secretTok, "socks5://alex:wrong@"+proxyAddr, 5)
	badAuthClient.maxRetries = 0
	if _, err := badAuthClient.GetMe(context.Background()); err == nil || !strings.Contains(err.Error(), "authentication rejected") {
		t.Fatalf("expected SOCKS5 auth rejection error, got %v", err)
	}
}

func startMockSOCKS5Server(t *testing.T, expectUser, expectPass string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("socks5 listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				var hdr [2]byte
				if _, err := io.ReadFull(conn, hdr[:]); err != nil || hdr[0] != 0x05 {
					return
				}
				methods := make([]byte, hdr[1])
				if _, err := io.ReadFull(conn, methods); err != nil {
					return
				}
				_, _ = conn.Write([]byte{0x05, 0x02}) // require user/pass

				var ah [2]byte
				if _, err := io.ReadFull(conn, ah[:]); err != nil {
					return
				}
				uBuf := make([]byte, ah[1])
				_, _ = io.ReadFull(conn, uBuf)
				var pLen [1]byte
				_, _ = io.ReadFull(conn, pLen[:])
				pBuf := make([]byte, pLen[0])
				_, _ = io.ReadFull(conn, pBuf)
				if string(uBuf) != expectUser || string(pBuf) != expectPass {
					_, _ = conn.Write([]byte{0x01, 0x01})
					return
				}
				_, _ = conn.Write([]byte{0x01, 0x00})

				var req [4]byte
				if _, err := io.ReadFull(conn, req[:]); err != nil {
					return
				}
				var host string
				switch req[3] {
				case 0x01:
					var ip [4]byte
					_, _ = io.ReadFull(conn, ip[:])
					host = net.IP(ip[:]).String()
				case 0x03:
					var dl [1]byte
					_, _ = io.ReadFull(conn, dl[:])
					dom := make([]byte, dl[0])
					_, _ = io.ReadFull(conn, dom)
					host = string(dom)
				case 0x04:
					var ip [16]byte
					_, _ = io.ReadFull(conn, ip[:])
					host = net.IP(ip[:]).String()
				}
				var portBuf [2]byte
				_, _ = io.ReadFull(conn, portBuf[:])
				port := binary.BigEndian.Uint16(portBuf[:])

				target, err := net.DialTimeout("tcp", net.JoinHostPort(host, fmt.Sprintf("%d", port)), 5*time.Second)
				if err != nil {
					_, _ = conn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
					return
				}
				defer target.Close()
				_, _ = conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0})

				done := make(chan struct{}, 2)
				go func() { _, _ = io.Copy(target, conn); done <- struct{}{} }()
				go func() { _, _ = io.Copy(conn, target); done <- struct{}{} }()
				<-done
			}(c)
		}
	}()
	return ln.Addr().String()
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

func TestBotV2CalcFocusReviewExportAndHolidaySchedule(t *testing.T) {
	now := time.Date(2026, 12, 21, 7, 30, 0, 0, time.Local)
	b, fake, st, curNow := newTestBot(t, now, []int64{101}, func(_ *domain.Diary, cfg *config.Config) {
		cfg.PomodoroPresets = nil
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

	send(1, "/calc Mathematics")
	cb("q1", "calc:a:500")
	last, _ := fake.lastTextCall()
	if !strings.Contains(fmt.Sprint(last.body["text"]), "Simulated:") {
		t.Fatalf("expected /calc simulation output, got: %v", last.body["text"])
	}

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

	send(3, "/review")
	dRev, _ := st.Load()
	cardID := dRev.ReviewCards[0].ID
	cb("q4", fmt.Sprintf("rv:rev:%d", cardID))
	cb("q5", fmt.Sprintf("rv:r:%d:3", cardID))
	dRevAfter, _ := st.Load()
	if dRevAfter.ReviewCards[0].Repetitions != 1 || dRevAfter.ReviewCards[0].IntervalDays != 1 {
		t.Fatalf("expected SM-2 review to update card, got %+v", dRevAfter.ReviewCards[0])
	}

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

	_, _ = st.Update(func(d *domain.Diary) error {
		d.AddHoliday(domain.HolidayInput{Name: "Single Day Break", StartDate: "2026-12-21", EndDate: "2026-12-21"}, *curNow)
		return nil
	})
	fake.reset()
	b.checkReminders(ctx)
	if len(fake.allCalls()) != 0 {
		t.Fatalf("expected morning digest silenced on holiday, got %d calls", len(fake.allCalls()))
	}
	*curNow = time.Date(2026, 12, 21, 19, 30, 0, 0, time.Local)
	fake.reset()
	b.checkReminders(ctx)
	if len(fake.allCalls()) == 0 {
		t.Fatalf("expected evening digest on last evening of holiday before school day")
	}
	if err := errors.New(""); err == nil {
		t.Fatalf("unreachable")
	}
}

func TestBugfixRegressionsBot(t *testing.T) {
	// 1. Proxy credentials redacted in NewClient errors.
	_, err := NewClient("https://api.telegram.org", "tok123", "socks5://user:supersecret@:1080", 10)
	if err == nil || strings.Contains(err.Error(), "supersecret") {
		t.Fatalf("expected error with redacted proxy password, got: %v", err)
	}

	// 2. parseMuteDuration clamps huge day counts instead of overflowing int64 negative.
	dur, ok := parseMuteDuration("200000d")
	if !ok || dur != 30*24*time.Hour {
		t.Fatalf("expected 200000d clamped to 30d, got dur=%v ok=%v", dur, ok)
	}

	// 3. TruncateTelegramHTML counts UTF-16 code units (astral emojis = 2 units each).
	emojiMsg := strings.Repeat("📚", 6) // 6 runes, 12 UTF-16 units
	clipped := TruncateTelegramHTML(emojiMsg, 10)
	if utf16Len(clipped) > 10 {
		t.Fatalf("expected UTF-16 length <= 10, got %d (%q)", utf16Len(clipped), clipped)
	}

	// 4. parseSlashCommandForBot ignores commands directed to another bot in groups.
	if _, _, ok := parseSlashCommandForBot("/stats@other_bot", "my_ediary_bot"); ok {
		t.Fatalf("expected command addressed to @other_bot to be ignored")
	}
	if cmd, _, ok := parseSlashCommandForBot("/stats@my_ediary_bot", "my_ediary_bot"); !ok || cmd != "stats" {
		t.Fatalf("expected command addressed to @my_ediary_bot to match, got cmd=%q ok=%v", cmd, ok)
	}
}
