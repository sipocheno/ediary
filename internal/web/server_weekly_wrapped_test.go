package web

import (
	"bytes"
	"encoding/json/v2"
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

func TestWebWeeklyReviewAndWrappedEndpoints(t *testing.T) {
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	dbPath := filepath.Join(t.TempDir(), "web_ww.db")
	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()

	if _, err := st.UpdateWithMeta(domain.OriginWeb, "seed", func(d *domain.Diary) error {
		d.Settings.FocusWeeklyGoalMin = 0
		d.AddHomework(domain.HomeworkInput{
			Subject: "Math",
			Task:    "Overdue problem set",
			DueDate: "2026-10-15",
		}, now)
		d.AddGrade(domain.GradeInput{
			Subject:  "Math",
			Value100: 500,
			Weight:   1.0,
			Period:   1,
			Date:     now,
		}, now)
		return nil
	}); err != nil {
		t.Fatalf("seed diary: %v", err)
	}

	srv, err := New(Options{
		Store:  st,
		Config: config.Default(),
		Token:  "test-token-ww",
		NowFn:  func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	defer srv.Close()

	handler := srv.Handler()
	doReq := func(method, target string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+srv.token)
		if len(body) > 0 {
			req.Header.Set("Content-Type", "application/json")
		}
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}

	// 1. GET /api/v1/review/weekly
	rr := doReq(http.MethodGet, "/api/v1/review/weekly", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/review/weekly = %d: %s", rr.Code, rr.Body.String())
	}
	var snap domain.WeeklyReviewSnapshot
	if err := json.Unmarshal(rr.Body.Bytes(), &snap); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if len(snap.TriageItems) != 1 {
		t.Fatalf("expected 1 triage item, got %d", len(snap.TriageItems))
	}
	if snap.FocusWeeklyGoalMin != 0 {
		t.Fatalf("expected disabled FocusWeeklyGoalMin == 0, got %d", snap.FocusWeeklyGoalMin)
	}

	// 2. POST /api/v1/review/weekly/triage
	triageBody, _ := json.Marshal(map[string]any{
		"id":     snap.TriageItems[0].ID,
		"action": "done",
	})
	rr = doReq(http.MethodPost, "/api/v1/review/weekly/triage", triageBody)
	if rr.Code != http.StatusOK {
		t.Fatalf("POST triage = %d: %s", rr.Code, rr.Body.String())
	}

	// 3. POST /api/v1/review/weekly/complete (explicit daily_budget_min: 0)
	compBody, _ := json.Marshal(map[string]any{
		"overdue_resolved": 1,
		"win_note":         "Done!",
		"daily_budget_min": 0,
	})
	rr = doReq(http.MethodPost, "/api/v1/review/weekly/complete", compBody)
	if rr.Code != http.StatusOK {
		t.Fatalf("POST complete = %d: %s", rr.Code, rr.Body.String())
	}

	// 4. GET /api/v1/wrapped?period=0
	rr = doReq(http.MethodGet, "/api/v1/wrapped?period=0", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/wrapped = %d: %s", rr.Code, rr.Body.String())
	}

	// 5. GET /api/v1/export?format=wrapped&period=0
	rr = doReq(http.MethodGet, "/api/v1/export?format=wrapped&period=0", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET wrapped export = %d: %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "<svg") || strings.Contains(strings.ToLower(rr.Body.String()), "<script") {
		t.Fatalf("unexpected wrapped HTML export body")
	}
}
