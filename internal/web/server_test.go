package web

import (
	"bufio"
	"bytes"
	"encoding/json/v2"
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

func newTestWebServer(t *testing.T, now time.Time) (*Server, *httptest.Server, *storage.SQLiteStore) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "web.db")
	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	d := domain.NewDemoDiary("en", now)
	d.AddAcademicYear("2025/2026", d.OperationalYear(), true, false, false, now)
	if err := st.Save(d); err != nil {
		t.Fatalf("Save demo: %v", err)
	}

	cfg := config.Default()
	srv, err := New(Options{
		Store:        st,
		Config:       cfg,
		Token:        "test-secret-token-123456",
		NowFn:        func() time.Time { return now },
		PollInterval: 50 * time.Millisecond,
		PingInterval: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		srv.Close()
		ts.Close()
	})
	return srv, ts, st
}

func doReq(t *testing.T, method, url, token string, body any) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Do %s %s: %v", method, url, err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return resp, raw
}

func TestWebAuthQueryTokenRestrictionAndAssets(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local)
	srv, ts, _ := newTestWebServer(t, now)

	// Verify built Vite SPA shell, PWA assets, and safe Service Worker.
	idxResp, idxRaw := doReq(t, http.MethodGet, ts.URL+"/", "", nil)
	if idxResp.StatusCode != http.StatusOK || !strings.Contains(string(idxRaw), "id=\"root\"") {
		t.Fatalf("GET / failed: %d", idxResp.StatusCode)
	}
	for _, f := range []string{"/manifest.json", "/icon.svg", "/sw.js"} {
		resp, raw := doReq(t, http.MethodGet, ts.URL+f, "", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s returned %d", f, resp.StatusCode)
		}
		if f == "/sw.js" && !strings.Contains(string(raw), `"/api/"`) {
			t.Fatalf("sw.js must explicitly skip caching /api/ routes")
		}
	}
	// Verify every hashed asset referenced by index.html serves with 200.
	idxStr := string(idxRaw)
	for _, attr := range []string{`src="/assets/`, `href="/assets/`} {
		pos := 0
		for {
			i := strings.Index(idxStr[pos:], attr)
			if i < 0 {
				break
			}
			start := pos + i + len(attr) - len("/assets/")
			end := strings.IndexByte(idxStr[start:], '"')
			if end < 0 {
				break
			}
			assetURL := ts.URL + idxStr[start:start+end]
			resp, _ := doReq(t, http.MethodGet, assetURL, "", nil)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET %s returned %d", assetURL, resp.StatusCode)
			}
			pos = start + end
		}
	}

	// ?token= query param must be rejected on regular API routes (allowed only on /api/v1/events).
	resp, _ := doReq(t, http.MethodGet, ts.URL+"/api/v1/summary?token="+srv.Token(), "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for ?token= on /api/v1/summary, got %d", resp.StatusCode)
	}

	// Valid Bearer token works.
	resp, raw := doReq(t, http.MethodGet, ts.URL+"/api/v1/summary", srv.Token(), nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "weekly_review") {
		t.Fatalf("GET /api/v1/summary failed: %d %s", resp.StatusCode, string(raw))
	}
}

func TestWebV52EndpointsValidationArchiveProtectionAndSSE(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local)
	srv, ts, st := newTestWebServer(t, now)
	tok := srv.Token()

	// 1. Weight > 10 returns 400 (instead of silently clamping to 1.0).
	resp, _ := doReq(t, http.MethodPost, ts.URL+"/api/v1/grades", tok, map[string]any{
		"subject": "Mathematics", "value": "5", "weight": 25.0, "period": 2,
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for weight=25, got %d", resp.StatusCode)
	}

	// 2. Writing while viewing an archived year returns 409 Conflict.
	resp, _ = doReq(t, http.MethodPost, ts.URL+"/api/v1/grades?year=2025/2026", tok, map[string]any{
		"subject": "Mathematics", "value": "5", "weight": 1.0, "period": 2,
	})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 for write on archived year, got %d", resp.StatusCode)
	}

	// 3. Invalid lesson_id in schedule override returns 404.
	resp, _ = doReq(t, http.MethodPost, ts.URL+"/api/v1/schedule/overrides", tok, map[string]any{
		"date": "2026-12-22", "lesson_id": 99999, "canceled": true,
	})
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown lesson_id in override, got %d", resp.StatusCode)
	}

	// 4. Search & QuickCmd (preview + execute).
	resp, raw := doReq(t, http.MethodGet, ts.URL+"/api/v1/search?q=Trigonometry", tok, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "Trigonometric") {
		t.Fatalf("GET /api/v1/search failed: %d %s", resp.StatusCode, string(raw))
	}
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/quickcmd", tok, map[string]any{
		"input": "add Physics 5 x2", "period": 2, "preview": true,
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("POST /api/v1/quickcmd preview failed: %d %s", resp.StatusCode, string(raw))
	}
	resp, _ = doReq(t, http.MethodPost, ts.URL+"/api/v1/quickcmd", tok, map[string]any{
		"input": "add Physics 5 x2", "period": 2, "preview": false,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v1/quickcmd execute failed: %d", resp.StatusCode)
	}

	// 5. What-If Calc, GPA Planner, Weekly Review.
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/calc", tok, map[string]any{
		"subject": "Mathematics", "period": 0, "grade_weight": 1.0,
		"simulated": []map[string]any{{"value_100": 500, "weight": 2.0}},
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"tiers"`) {
		t.Fatalf("POST /api/v1/calc failed: %d %s", resp.StatusCode, string(raw))
	}
	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/v1/gpa-plan?weight=1&target=4.8", tok, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"plan"`) {
		t.Fatalf("GET /api/v1/gpa-plan failed: %d %s", resp.StatusCode, string(raw))
	}
	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/v1/weekly-review", tok, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"grades_count"`) {
		t.Fatalf("GET /api/v1/weekly-review failed: %d %s", resp.StatusCode, string(raw))
	}

	// 6. Attendance CRUD + cycle.
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/attendance", tok, map[string]any{
		"subject": "Physics", "kind": "absent", "lessons": 2, "period": 2, "reason": "Bus",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v1/attendance failed: %d %s", resp.StatusCode, string(raw))
	}
	var att domain.Attendance
	_ = json.Unmarshal(raw, &att)
	resp, raw = doReq(t, http.MethodPost, fmt.Sprintf("%s/api/v1/attendance/%d/cycle", ts.URL, att.ID), tok, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"excused"`) {
		t.Fatalf("POST /api/v1/attendance/{id}/cycle failed: %d %s", resp.StatusCode, string(raw))
	}

	// 7. Subject metadata PUT, Period Freeze/Unfreeze, Settings PATCH.
	d0, _ := st.Load()
	subj := d0.SubjectsForActiveYear()[0]
	resp, _ = doReq(t, http.MethodPut, fmt.Sprintf("%s/api/v1/subjects/%d", ts.URL, subj.ID), tok, map[string]any{
		"teacher": "Dr. Smith", "credits": 4.0, "drop_lowest": 1, "syllabus_mode": "points",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/v1/subjects/{id} failed: %d", resp.StatusCode)
	}
	resp, _ = doReq(t, http.MethodPost, ts.URL+"/api/v1/periods/1/freeze", tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/periods/1/freeze failed: %d", resp.StatusCode)
	}
	resp, _ = doReq(t, http.MethodDelete, ts.URL+"/api/v1/periods/1/freeze", tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /api/v1/periods/1/freeze failed: %d", resp.StatusCode)
	}
	resp, raw = doReq(t, http.MethodPatch, ts.URL+"/api/v1/settings", tok, map[string]any{"language": "ru"})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"ru"`) {
		t.Fatalf("PATCH /api/v1/settings failed: %d %s", resp.StatusCode, string(raw))
	}

	// 8. Pomodoro pause -> resume keeps remaining time.
	resp, _ = doReq(t, http.MethodPost, ts.URL+"/api/v1/focus/timer", tok, map[string]any{
		"action": "start", "subject": "Physics", "preset_idx": 0,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("timer start failed: %d", resp.StatusCode)
	}
	resp, _ = doReq(t, http.MethodPost, ts.URL+"/api/v1/focus/timer", tok, map[string]any{"action": "pause"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("timer pause failed: %d", resp.StatusCode)
	}
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/focus/timer", tok, map[string]any{"action": "resume"})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"running":true`) {
		t.Fatalf("timer resume failed: %d %s", resp.StatusCode, string(raw))
	}

	// 9. SSE stream delivers initial revision and instant broadcast on mutation.
	sseReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/events?token="+tok, nil)
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil || sseResp.StatusCode != http.StatusOK {
		t.Fatalf("SSE connect failed: resp=%v err=%v", sseResp, err)
	}
	defer sseResp.Body.Close()

	reader := bufio.NewReader(sseResp.Body)
	line1, err := reader.ReadString('\n')
	if err != nil || !strings.HasPrefix(line1, "event: revision") {
		t.Fatalf("expected initial SSE event: revision, got %q err=%v", line1, err)
	}
	_, _ = reader.ReadString('\n') // data line
	_, _ = reader.ReadString('\n') // blank line

	// Trigger mutation -> SSE broker immediately pushes a second revision event.
	resp, _ = doReq(t, http.MethodPost, ts.URL+"/api/v1/focus", tok, map[string]any{"subject": "Physics", "minutes": 25})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v1/focus failed: %d", resp.StatusCode)
	}
	lineNext, err := reader.ReadString('\n')
	if err != nil || !strings.HasPrefix(lineNext, "event: revision") {
		t.Fatalf("expected broadcast SSE revision after mutation, got %q err=%v", lineNext, err)
	}
}

func TestBugfixRegressionsWeb(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local)
	srv, ts, st := newTestWebServer(t, now)
	tok := srv.Token()

	// Seed an archived year grade so we can verify ID-based endpoints cannot touch it.
	var archivedGradeID int
	_, _ = st.Update(func(d *domain.Diary) error {
		d.AddAcademicYear("2025/2026", "", false, false, false, now)
		archivedGradeID = d.AddGrade(domain.GradeInput{AcademicYear: "2025/2026", Subject: "History", Value100: 500, Period: 1, Date: now}, now)
		return nil
	})

	// 1. /api/v1/summary includes buckets and risk_subjects.
	resp, raw := doReq(t, http.MethodGet, ts.URL+"/api/v1/summary", tok, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"buckets"`) || !strings.Contains(string(raw), `"risk_subjects"`) {
		t.Fatalf("expected buckets and risk_subjects in summary, got %d %s", resp.StatusCode, string(raw))
	}

	// 2. Archived-year grade cannot be deleted via operational endpoint.
	resp, _ = doReq(t, http.MethodDelete, fmt.Sprintf("%s/api/v1/grades/%d", ts.URL, archivedGradeID), tok, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 deleting archived-year grade, got %d", resp.StatusCode)
	}

	// 3. Homework rejects javascript: links.
	resp, _ = doReq(t, http.MethodPost, ts.URL+"/api/v1/homeworks", tok, map[string]any{
		"subject": "Math",
		"task":    "Evil link",
		"link":    "javascript:alert(1)",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for javascript: link, got %d", resp.StatusCode)
	}

	// 4. GPA plan rejects non-finite target=Inf instead of returning 200 with empty body.
	resp, _ = doReq(t, http.MethodGet, ts.URL+"/api/v1/gpa-plan?target=Inf", tok, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for target=Inf, got %d", resp.StatusCode)
	}

	// 5. /api/v1/summary and /api/v1/focus include goal_progress.
	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/v1/summary", tok, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"goal_progress"`) {
		t.Fatalf("expected goal_progress in summary, got %d %s", resp.StatusCode, string(raw))
	}
	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/v1/focus", tok, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"goal_progress"`) || !strings.Contains(string(raw), `"insights"`) {
		t.Fatalf("expected goal_progress and insights in focus, got %d %s", resp.StatusCode, string(raw))
	}
	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/v1/schedule?parity=1", tok, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"all_days"`) {
		t.Fatalf("expected all_days in schedule response, got %d %s", resp.StatusCode, string(raw))
	}

	// 6. Clear done homeworks + History + Undo endpoints.
	resp, _ = doReq(t, http.MethodPost, ts.URL+"/api/v1/homeworks", tok, map[string]any{"subject": "Math", "task": "Done me"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create hw failed: %d", resp.StatusCode)
	}
	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/v1/history?limit=10", tok, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"entries"`) {
		t.Fatalf("GET /api/v1/history failed: %d %s", resp.StatusCode, string(raw))
	}
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/undo", tok, map[string]any{})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("POST /api/v1/undo failed: %d %s", resp.StatusCode, string(raw))
	}
	resp, _ = doReq(t, http.MethodDelete, ts.URL+"/api/v1/homeworks/done", tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /api/v1/homeworks/done failed: %d", resp.StatusCode)
	}

	// 7. v5.3.0: Health endpoint, Settings focus goals, and bulk grade actions.
	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/v1/health", tok, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"score"`) || !strings.Contains(string(raw), `"forecasts"`) {
		t.Fatalf("GET /api/v1/health failed: %d %s", resp.StatusCode, string(raw))
	}
	resp, _ = doReq(t, http.MethodPatch, ts.URL+"/api/v1/settings", tok, map[string]any{
		"focus_goal_daily_min":  90,
		"focus_goal_weekly_min": 420,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /api/v1/settings focus goals failed: %d", resp.StatusCode)
	}
	var gID int
	_, _ = st.Update(func(d *domain.Diary) error {
		gID = d.AddGrade(domain.GradeInput{Subject: "Math", Value100: 500, Period: 1, Date: now}, now)
		return nil
	})
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/grades/bulk", tok, map[string]any{
		"action":    "toggle_draft",
		"grade_ids": []int{gID},
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"affected":1`) {
		t.Fatalf("POST /api/v1/grades/bulk toggle_draft failed: %d %s", resp.StatusCode, string(raw))
	}
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/grades/bulk", tok, map[string]any{
		"action":        "move_period",
		"grade_ids":     []int{gID},
		"target_period": 2,
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"affected":1`) {
		t.Fatalf("POST /api/v1/grades/bulk move_period failed: %d %s", resp.StatusCode, string(raw))
	}
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/grades/bulk", tok, map[string]any{
		"action":    "delete",
		"grade_ids": []int{gID},
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"affected":1`) {
		t.Fatalf("POST /api/v1/grades/bulk delete failed: %d %s", resp.StatusCode, string(raw))
	}
}
