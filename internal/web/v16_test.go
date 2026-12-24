package web

import (
	"bytes"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
)

func TestCalendarICSTokenIsolationAndV16APIs(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	st, err := storage.OpenSQLite(t.TempDir()+"/web16.db", "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()

	cfg := config.Default()
	cfg.Web.CalendarToken = "cal-secret-token"
	srv, err := New(Options{
		Store:  st,
		Config: cfg,
		Token:  "web-secret-token",
		NowFn:  func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	defer srv.Close()
	h := srv.Handler()

	// Seed secret grade + remark.
	_, _ = st.UpdateWithMeta(domain.OriginTUI, "seed", func(d *domain.Diary) error {
		d.AddGrade(domain.GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 1, Comment: "PRIVATE_GRADE"}, now)
		d.AddRemark(domain.RemarkInput{Subject: "Math", Period: 1, Text: "PRIVATE_REMARK"}, now)
		return nil
	})

	// 1. calendar_token MUST NOT work on regular API routes!
	req := httptest.NewRequest(http.MethodGet, "/api/v1/summary", nil)
	req.Header.Set("Authorization", "Bearer cal-secret-token")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when calendar_token used on /api/v1/summary, got %d", rr.Code)
	}

	// 2. web.token MUST NOT work on /api/v1/calendar.ics!
	req = httptest.NewRequest(http.MethodGet, "/api/v1/calendar.ics?token=web-secret-token", nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when web.token used on calendar.ics, got %d", rr.Code)
	}

	// 3. Valid calendar_token returns RFC 5545 ICS with ETag and NO grades/remarks.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/calendar.ics?token=cal-secret-token&reading=1", nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 on calendar.ics, got %d: %s", rr.Code, rr.Body.String())
	}
	etag := rr.Header().Get("ETag")
	if etag == "" || !strings.Contains(rr.Body.String(), "BEGIN:VCALENDAR") {
		t.Fatalf("invalid ICS response: etag=%q body=%q", etag, rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), "PRIVATE_GRADE") || strings.Contains(rr.Body.String(), "PRIVATE_REMARK") {
		t.Fatalf("calendar.ics leaked private grade/remark!")
	}

	// 4. Conditional If-None-Match returns 304 Not Modified.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/calendar.ics?token=cal-secret-token&reading=1", nil)
	req.Header.Set("If-None-Match", etag)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotModified {
		t.Fatalf("expected 304 for matching ETag, got %d", rr.Code)
	}

	// 5. Reading Pacer CRUD + progress + timeboxes + FSRS-6 settings patch.
	body, _ := json.Marshal(map[string]any{"title": "Linear Algebra", "subject": "Math", "total_units": 20, "due_date": "2027-01-05"})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/reading", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer web-secret-token")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("POST /reading failed (%d): %s", rr.Code, rr.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/reading/1/progress", bytes.NewReader([]byte(`{"delta":5}`)))
	req.Header.Set("Authorization", "Bearer web-secret-token")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"completed_units":5`) {
		t.Fatalf("POST /reading/1/progress failed (%d): %s", rr.Code, rr.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/plan/timeboxes", bytes.NewReader([]byte(`{"date":"2026-12-24","start_min":600,"duration_min":30,"kind":"hw","subject":"Math","title":"Slot"}`)))
	req.Header.Set("Authorization", "Bearer web-secret-token")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("POST /plan/timeboxes failed (%d): %s", rr.Code, rr.Body.String())
	}

	req = httptest.NewRequest(http.MethodPatch, "/api/v1/settings", bytes.NewReader([]byte(`{"review_algorithm":"fsrs6","fsrs_desired_retention":0.88}`)))
	req.Header.Set("Authorization", "Bearer web-secret-token")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"fsrs6"`) {
		t.Fatalf("PATCH /settings fsrs6 failed (%d): %s", rr.Code, rr.Body.String())
	}
}
