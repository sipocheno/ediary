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

func TestWebAuthIndexCRUDFrozenPeriodAndExport(t *testing.T) {
	srv, ts, st, now := newTestWebServer(t)

	// 1. Embedded HTML dashboard served at /.
	idxResp, err := http.Get(ts.URL + "/")
	if err != nil || idxResp.StatusCode != http.StatusOK {
		t.Fatalf("GET / failed: resp=%+v err=%v", idxResp, err)
	}
	idxBody, _ := io.ReadAll(idxResp.Body)
	_ = idxResp.Body.Close()
	if !strings.Contains(string(idxBody), "ediary v5.0.0") {
		t.Fatalf("GET / missing embedded dashboard content")
	}

	// 2. Bearer auth required on /api/v1/*.
	unauth := doAuthReq(t, http.MethodGet, ts.URL+"/api/v1/summary", "", nil)
	_ = unauth.Body.Close()
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauth.StatusCode)
	}
	badTok := doAuthReq(t, http.MethodGet, ts.URL+"/api/v1/summary", "wrong-token", nil)
	_ = badTok.Body.Close()
	if badTok.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 with wrong token, got %d", badTok.StatusCode)
	}

	// 3. GET /api/v1/summary with valid Bearer token.
	sumResp := doAuthReq(t, http.MethodGet, ts.URL+"/api/v1/summary", srv.Token(), nil)
	if sumResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/summary expected 200, got %d", sumResp.StatusCode)
	}
	var sumPayload map[string]any
	_ = json.NewDecoder(sumResp.Body).Decode(&sumPayload)
	_ = sumResp.Body.Close()
	if sumPayload["summary"] == nil || sumPayload["annual"] == nil {
		t.Fatalf("expected summary & annual in response: %+v", sumPayload)
	}

	// 4. POST /api/v1/grades (fractional 4.5) + DELETE /api/v1/grades/{id}.
	postGr := doAuthReq(t, http.MethodPost, ts.URL+"/api/v1/grades", srv.Token(), map[string]any{
		"subject":  "Physics",
		"value":    "4.5",
		"weight":   2.0,
		"period":   2,
		"category": "test",
		"comment":  "Web API test",
	})
	if postGr.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(postGr.Body)
		_ = postGr.Body.Close()
		t.Fatalf("POST /api/v1/grades expected 201, got %d: %s", postGr.StatusCode, string(raw))
	}
	var createdGrade domain.Grade
	_ = json.NewDecoder(postGr.Body).Decode(&createdGrade)
	_ = postGr.Body.Close()
	if createdGrade.ID <= 0 || createdGrade.Value100 != 450 {
		t.Fatalf("unexpected created grade: %+v", createdGrade)
	}

	delGr := doAuthReq(t, http.MethodDelete, fmt.Sprintf("%s/api/v1/grades/%d", ts.URL, createdGrade.ID), srv.Token(), nil)
	_ = delGr.Body.Close()
	if delGr.StatusCode != http.StatusOK {
		t.Fatalf("DELETE grade expected 200, got %d", delGr.StatusCode)
	}

	// 5. Frozen period must return 409 Conflict on POST /api/v1/grades.
	_, _ = st.Update(func(d *domain.Diary) error {
		d.FreezePeriod(2, now)
		return nil
	})
	frozenResp := doAuthReq(t, http.MethodPost, ts.URL+"/api/v1/grades", srv.Token(), map[string]any{
		"subject": "Physics",
		"value":   "5",
		"period":  2,
	})
	_ = frozenResp.Body.Close()
	if frozenResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when posting grade to frozen period, got %d", frozenResp.StatusCode)
	}

	// 6. POST/toggle/DELETE Homework & Exam & Focus & Obsidian export.
	postHW := doAuthReq(t, http.MethodPost, ts.URL+"/api/v1/homeworks", srv.Token(), map[string]any{
		"subject":  "Mathematics",
		"task":     "Web HW",
		"due_date": "2026-12-23",
	})
	var createdHW domain.Homework
	_ = json.NewDecoder(postHW.Body).Decode(&createdHW)
	_ = postHW.Body.Close()
	if postHW.StatusCode != http.StatusCreated || createdHW.ID <= 0 {
		t.Fatalf("POST homework failed: status=%d hw=%+v", postHW.StatusCode, createdHW)
	}
	togHW := doAuthReq(t, http.MethodPost, fmt.Sprintf("%s/api/v1/homeworks/%d/toggle", ts.URL, createdHW.ID), srv.Token(), nil)
	_ = togHW.Body.Close()
	if togHW.StatusCode != http.StatusOK {
		t.Fatalf("toggle homework expected 200, got %d", togHW.StatusCode)
	}

	postFocus := doAuthReq(t, http.MethodPost, ts.URL+"/api/v1/focus", srv.Token(), map[string]any{
		"subject": "Mathematics",
		"minutes": 30,
		"notes":   "Web focus",
	})
	_ = postFocus.Body.Close()
	if postFocus.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v1/focus expected 201, got %d", postFocus.StatusCode)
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

	// Trigger an external SQLite write -> SSE must push a newer revision event!
	_, _ = st.Update(func(d *domain.Diary) error {
		d.AddRemark(domain.RemarkInput{Subject: "Physics", Period: 2, Text: "SSE trigger", Date: now}, now)
		return nil
	})

	second := readDataLine()
	if second == "" || second == first {
		t.Fatalf("expected updated SSE revision after external write: first=%q second=%q", first, second)
	}
}
