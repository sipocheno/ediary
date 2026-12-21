package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
)

func newTestWebServer(t *testing.T) (*Server, *httptest.Server, *storage.SQLiteStore, time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	dbPath := filepath.Join(t.TempDir(), "web.db")
	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	d := domain.NewDemoDiary("en", now)
	if err := st.Save(d); err != nil {
		t.Fatalf("Save demo diary: %v", err)
	}

	srv, err := New(Options{
		Store:        st,
		Config:       config.Default(),
		Addr:         "127.0.0.1:0",
		Token:        "test-bearer-token-123456",
		NowFn:        func() time.Time { return now },
		PollInterval: 30 * time.Millisecond,
		PingInterval: 100 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, ts, st, now
}

func doAuthReq(t *testing.T, method, url, token string, body any) *http.Response {
	t.Helper()
	var r io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		r = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("HTTP %s %s: %v", method, url, err)
	}
	return resp
}

func TestWebCookieAuthCSRFFrozenDeleteTimerReviewAndPrepAPI(t *testing.T) {
	srv, ts, st, now := newTestWebServer(t)

	// 1. Embedded HTML + CSS + JS assets served cleanly.
	for _, p := range []string{"/", "/assets/styles.css", "/assets/app.js"} {
		resp, err := http.Get(ts.URL + p)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s failed: resp=%+v err=%v", p, resp, err)
		}
		_ = resp.Body.Close()
	}

	// 2. Cookie session exchange via POST /api/v1/auth + CSRF protection against cross-origin Origin.
	authResp := doAuthReq(t, http.MethodPost, ts.URL+"/api/v1/auth", "", map[string]string{"token": srv.Token()})
	if authResp.StatusCode != http.StatusOK || len(authResp.Cookies()) == 0 {
		t.Fatalf("POST /api/v1/auth failed: status=%d cookies=%d", authResp.StatusCode, len(authResp.Cookies()))
	}
	sessCookie := authResp.Cookies()[0]
	_ = authResp.Body.Close()

	// Cross-origin POST must be rejected with 403 Forbidden.
	evilReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/focus", strings.NewReader(`{"subject":"Math","minutes":20}`))
	evilReq.AddCookie(sessCookie)
	evilReq.Header.Set("Origin", "https://evil.example")
	evilResp, _ := http.DefaultClient.Do(evilReq)
	_ = evilResp.Body.Close()
	if evilResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-origin POST, got %d", evilResp.StatusCode)
	}

	// Same-origin GET /api/v1/summary using only HttpOnly cookie succeeds.
	ckReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/summary", nil)
	ckReq.AddCookie(sessCookie)
	ckResp, _ := http.DefaultClient.Do(ckReq)
	_ = ckResp.Body.Close()
	if ckResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with session cookie, got %d", ckResp.StatusCode)
	}

	// 3. POST/PUT grade -> create SM-2 card from grade -> freeze period 2 -> DELETE grade returns 409 Conflict!
	postGr := doAuthReq(t, http.MethodPost, ts.URL+"/api/v1/grades", srv.Token(), map[string]any{
		"subject": "Physics", "value": "4.5", "weight": 2.0, "period": 2, "category": "test", "comment": "Midterm",
	})
	var createdGrade domain.Grade
	_ = json.NewDecoder(postGr.Body).Decode(&createdGrade)
	_ = postGr.Body.Close()
	if postGr.StatusCode != http.StatusCreated || createdGrade.Value100 != 450 {
		t.Fatalf("POST grade failed: status=%d grade=%+v", postGr.StatusCode, createdGrade)
	}

	putGr := doAuthReq(t, http.MethodPut, fmt.Sprintf("%s/api/v1/grades/%d", ts.URL, createdGrade.ID), srv.Token(), map[string]any{
		"subject": "Physics", "value": "4", "weight": 2.0, "period": 2, "category": "test", "comment": "Midterm revised",
	})
	_ = putGr.Body.Close()
	if putGr.StatusCode != http.StatusOK {
		t.Fatalf("PUT grade failed: status=%d", putGr.StatusCode)
	}

	// Create SM-2 review card directly from grade.
	cardResp := doAuthReq(t, http.MethodPost, fmt.Sprintf("%s/api/v1/grades/%d/review-card", ts.URL, createdGrade.ID), srv.Token(), map[string]any{
		"answer": "Review Newton laws",
	})
	var createdCard domain.ReviewCard
	_ = json.NewDecoder(cardResp.Body).Decode(&createdCard)
	_ = cardResp.Body.Close()
	if cardResp.StatusCode != http.StatusCreated || createdCard.SourceGradeID != createdGrade.ID {
		t.Fatalf("grade->review-card failed: status=%d card=%+v", cardResp.StatusCode, createdCard)
	}

	// Rate SM-2 card via API.
	rateResp := doAuthReq(t, http.MethodPost, fmt.Sprintf("%s/api/v1/review/%d/rate", ts.URL, createdCard.ID), srv.Token(), map[string]any{"rating": 3})
	_ = rateResp.Body.Close()
	if rateResp.StatusCode != http.StatusOK {
		t.Fatalf("POST review rate failed: %d", rateResp.StatusCode)
	}

	// Freeze period 2 -> DELETE grade in frozen period must return 409 Conflict!
	_, _ = st.Update(func(d *domain.Diary) error {
		d.FreezePeriod(2, now)
		return nil
	})
	delFrozen := doAuthReq(t, http.MethodDelete, fmt.Sprintf("%s/api/v1/grades/%d", ts.URL, createdGrade.ID), srv.Token(), nil)
	_ = delFrozen.Body.Close()
	if delFrozen.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict deleting grade in frozen period, got %d", delFrozen.StatusCode)
	}

	// 4. Shared Pomodoro timer start -> pause -> finish via API.
	for _, act := range []string{"start", "pause", "finish"} {
		resp := doAuthReq(t, http.MethodPost, ts.URL+"/api/v1/focus/timer", srv.Token(), map[string]any{
			"action": act, "subject": "Mathematics",
		})
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("timer action %q failed: %d", act, resp.StatusCode)
		}
	}

	// 5. Subtasks, schedule override, and exam prep track endpoints.
	hwResp := doAuthReq(t, http.MethodPost, ts.URL+"/api/v1/homeworks", srv.Token(), map[string]any{
		"subject": "Mathematics", "task": "Problem set", "due_date": "2026-12-23", "tags": []string{"algebra"},
	})
	var hw domain.Homework
	_ = json.NewDecoder(hwResp.Body).Decode(&hw)
	_ = hwResp.Body.Close()
	subResp := doAuthReq(t, http.MethodPost, fmt.Sprintf("%s/api/v1/homeworks/%d/subtasks", ts.URL, hw.ID), srv.Token(), map[string]any{"title": "Part 1"})
	_ = subResp.Body.Close()
	if subResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST subtask failed: %d", subResp.StatusCode)
	}

	ovResp := doAuthReq(t, http.MethodPost, ts.URL+"/api/v1/schedule/overrides", srv.Token(), map[string]any{
		"date": "2026-12-22", "start_time": "12:00", "subject": "Robotics", "room": "404",
	})
	_ = ovResp.Body.Close()
	if ovResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST override failed: %d", ovResp.StatusCode)
	}

	expResp := doAuthReq(t, http.MethodGet, ts.URL+"/api/v1/export?format=obsidian", srv.Token(), nil)
	expBody, _ := io.ReadAll(expResp.Body)
	_ = expResp.Body.Close()
	if expResp.StatusCode != http.StatusOK || !strings.Contains(string(expBody), "type: ediary-snapshot") {
		t.Fatalf("GET /api/v1/export?format=obsidian failed: status=%d", expResp.StatusCode)
	}
}

func TestWebSSERevisionStreamOnExternalWrite(t *testing.T) {
	srv, ts, st, now := newTestWebServer(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/v1/events?token="+srv.Token(), nil)
	if err != nil {
		t.Fatalf("NewRequest SSE: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("SSE connect: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("unexpected SSE headers: status=%d ct=%q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	scanner := bufio.NewScanner(resp.Body)
	readDataLine := func() string {
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data:") {
				return line
			}
		}
		return ""
	}

	first := readDataLine()
	if !strings.Contains(first, `"revision":`) {
		t.Fatalf("expected initial SSE revision event, got %q", first)
	}

	_, _ = st.Update(func(d *domain.Diary) error {
		d.AddRemark(domain.RemarkInput{Subject: "Physics", Period: 2, Text: "SSE trigger", Date: now}, now)
		return nil
	})

	second := readDataLine()
	if second == "" || second == first {
		t.Fatalf("expected updated SSE revision after external write: first=%q second=%q", first, second)
	}
}
