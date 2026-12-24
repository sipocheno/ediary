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

func TestWebV56ThemesForecastBatchSubtaskAndPWA(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	st, err := storage.OpenSQLite(filepath.Join(t.TempDir(), "web_v56.db"), "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()
	srv, err := New(Options{
		Store:  st,
		Config: config.Default(),
		Token:  "tok-v56",
		NowFn:  func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	defer srv.Close()
	h := srv.Handler()

	doReq := func(method, target string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.MarshalWrite(&buf, body)
		}
		req := httptest.NewRequest(method, target, &buf)
		req.Header.Set("Authorization", "Bearer tok-v56")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	// PWA assets
	for _, p := range []string{"/sw.js", "/assets/manifest.json", "/assets/icon.svg"} {
		rr := doReq(http.MethodGet, p, nil)
		if rr.Code != http.StatusOK || rr.Body.Len() == 0 {
			t.Fatalf("GET %s = %d", p, rr.Code)
		}
	}

	// GET /api/v1/themes
	if rr := doReq(http.MethodGet, "/api/v1/themes", nil); rr.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/themes = %d", rr.Code)
	}

	// Batch quickcmd dry_run + apply
	rr := doReq(http.MethodPost, "/api/v1/quickcmd/batch", map[string]any{
		"text":    "hw Math +2d Lab #1\nhw Physics tomorrow Read ch 3",
		"dry_run": true,
	})
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "dry_run") {
		t.Fatalf("batch dry_run = %d: %s", rr.Code, rr.Body.String())
	}
	rr = doReq(http.MethodPost, "/api/v1/quickcmd/batch", map[string]any{
		"text": "hw Math +2d Lab #1\nhw Physics tomorrow Read ch 3",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("batch apply = %d: %s", rr.Code, rr.Body.String())
	}

	// Forecast 60d
	rr = doReq(http.MethodGet, "/api/v1/forecast?days=60", nil)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"days_count":60`) {
		t.Fatalf("GET forecast = %d: %s", rr.Code, rr.Body.String())
	}

	// Subtask milestone create + update
	d, _ := st.Load()
	hwID := d.Homeworks[0].ID
	rr = doReq(http.MethodPost, "/api/v1/homeworks/"+itoa(hwID)+"/subtasks", map[string]any{
		"title":       "Draft",
		"due_date":    "2026-12-21",
		"est_minutes": 25,
	})
	if rr.Code != http.StatusCreated && rr.Code != http.StatusOK {
		t.Fatalf("POST subtask = %d: %s", rr.Code, rr.Body.String())
	}
	// Terminal QR helper sanity
	if qr, err := FormatTerminalQR("http://192.168.1.5:8765/#token=abc"); err != nil || len(qr) < 40 {
		t.Fatalf("FormatTerminalQR failed: %v len=%d", err, len(qr))
	}
	_ = domain.CurrentSchemaVersion
}

func itoa(n int) string {
	return string(bytes.TrimSpace(func() []byte {
		var b bytes.Buffer
		_ = json.MarshalWrite(&b, n)
		return b.Bytes()
	}()))
}
