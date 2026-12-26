package web

import (
	"bytes"
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
)

func TestOfflineModeGuardsNetworkEndpoints(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "diary.db")
	st, err := storage.OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer st.Close()

	cfg := config.Default()
	srv, err := New(Options{
		Store:  st,
		Config: cfg,
		Token:  "test-tok",
		NowFn:  time.Now,
		Desktop: DesktopHooks{
			Version:    "7.1.0",
			ConfigPath: filepath.Join(dir, "config.json"),
			BaseDBPath: dbPath,
		},
	})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	defer srv.Close()

	doReq := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer test-tok")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec
	}

	// Enable offline mode.
	rec := doReq(http.MethodPatch, "/api/v1/config", `{"offline_mode":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch offline_mode: %d %s", rec.Code, rec.Body.String())
	}
	if !srv.IsOfflineMode() {
		t.Fatalf("expected server IsOfflineMode() == true")
	}

	// app/info reports offline_mode.
	infoRec := doReq(http.MethodGet, "/api/v1/app/info", "")
	if infoRec.Code != http.StatusOK {
		t.Fatalf("app info: %d", infoRec.Code)
	}
	var info struct {
		OfflineMode bool `json:"offline_mode"`
	}
	if err := json.Unmarshal(infoRec.Body.Bytes(), &info); err != nil || !info.OfflineMode {
		t.Fatalf("expected offline_mode=true in app info, got %s (err=%v)", infoRec.Body.String(), err)
	}

	// Network endpoints must return 409 Conflict with offline:true.
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/v1/providers/sync-all", `{}`},
		{http.MethodPost, "/api/v1/sync/peer", `{"url":"http://127.0.0.1:9999/#token=abc"}`},
		{http.MethodPost, "/api/v1/sync/relay/sync", `{}`},
		{http.MethodGet, "/api/v1/sync/discover", ""},
	} {
		r := doReq(tc.method, tc.path, tc.body)
		if r.Code != http.StatusConflict {
			t.Fatalf("%s %s expected 409 in offline mode, got %d (%s)", tc.method, tc.path, r.Code, r.Body.String())
		}
	}

	// Auto update check skips network when offline.
	upd := doReq(http.MethodGet, "/api/v1/updates", "")
	if upd.Code != http.StatusOK {
		t.Fatalf("updates: %d", upd.Code)
	}
	var uRes struct {
		Offline   bool `json:"offline"`
		Available bool `json:"available"`
	}
	_ = json.Unmarshal(upd.Body.Bytes(), &uRes)
	if !uRes.Offline || uRes.Available {
		t.Fatalf("expected offline=true available=false, got %s", upd.Body.String())
	}

	// Disable offline mode.
	rec = doReq(http.MethodPatch, "/api/v1/config", `{"offline_mode":false}`)
	if rec.Code != http.StatusOK || srv.IsOfflineMode() {
		t.Fatalf("expected offline mode disabled, got code=%d offline=%v", rec.Code, srv.IsOfflineMode())
	}
}

func TestMultiProfileSyncIsolation(t *testing.T) {
	dir := t.TempDir()
	baseDB := filepath.Join(dir, "diary.db")
	st, err := storage.OpenSQLite(baseDB, "ru")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer st.Close()
	_, _ = st.Update(func(d *domain.Diary) error {
		d.Owner = "LocalParent"
		d.AddGrade(domain.GradeInput{Subject: "History", Value100: 500, Weight: 1, Period: 1, Date: time.Now()}, time.Now())
		return nil
	})

	srv, err := New(Options{
		Store:  st,
		Config: config.Default(),
		Token:  "tok",
		NowFn:  time.Now,
		Desktop: DesktopHooks{
			Version:    "7.1.0",
			ConfigPath: filepath.Join(dir, "config.json"),
			BaseDBPath: baseDB,
		},
	})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	defer srv.Close()

	// Merge remote child-a snapshot into isolated profile child-a.
	now := time.Now()
	cfg := domain.DefaultSettings(now)
	cfg.Language = "ru"
	childDiary := domain.NewEmptyDiary("ChildA", cfg, domain.DefaultYearConfig(cfg.OperationalYear), now)
	childDiary.AddGrade(domain.GradeInput{Subject: "Math", Value100: 400, Weight: 1, Period: 1, Date: now}, now)
	raw, _ := json.Marshal(childDiary)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/sync/merge?profile_id=child-a&create=1&profile_name=Child%20A", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer tok")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("merge child-a: %d %s", rec.Code, rec.Body.String())
	}

	// Verify local DB was NOT polluted with ChildA's Math grade.
	localAfter, _ := st.Load()
	for _, g := range localAfter.Grades {
		if g.Subject == "Math" {
			t.Fatalf("local profile was polluted by child-a sync merge")
		}
	}

	// Verify /api/v1/sync/profiles lists both profiles without exposing db_path.
	pReq := httptest.NewRequest(http.MethodGet, "/api/v1/sync/profiles", nil)
	pReq.Header.Set("Authorization", "Bearer tok")
	pRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(pRec, pReq)
	if pRec.Code != http.StatusOK {
		t.Fatalf("sync profiles: %d %s", pRec.Code, pRec.Body.String())
	}
	if bytes.Contains(pRec.Body.Bytes(), []byte("db_path")) {
		t.Fatalf("sync profiles leaked filesystem db_path: %s", pRec.Body.String())
	}
	var pRes struct {
		Profiles []struct {
			ID string `json:"id"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(pRec.Body.Bytes(), &pRes); err != nil {
		t.Fatalf("unmarshal sync profiles: %v", err)
	}
	if len(pRes.Profiles) < 2 {
		t.Fatalf("expected >= 2 isolated profiles, got %s", pRec.Body.String())
	}
}

func TestDeferredOCRQueueCount(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "diary.db")
	st, err := storage.OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer st.Close()
	var hwID int
	_, _ = st.Update(func(d *domain.Diary) error {
		hwID = d.AddHomework(domain.HomeworkInput{Subject: "Physics", Task: "Photo", DueDate: "2026-12-27"}, time.Now())
		return nil
	})

	srv, err := New(Options{
		Store:   st,
		Config:  config.Default(),
		Token:   "tok",
		NowFn:   time.Now,
		Desktop: DesktopHooks{Version: "7.1.0", BaseDBPath: dbPath},
	})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	defer srv.Close()

	// Upload minimal 1x1 PNG tagged deferred-ocr.
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 13}
	body, _ := json.Marshal(map[string]string{
		"name":        "board.png",
		"mime_type":   "image/png",
		"data_b64":    base64.StdEncoding.EncodeToString(pngBytes),
		"source_kind": "deferred-ocr",
	})
	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeworks/"+itoa(hwID)+"/attachments", bytes.NewReader(body))
	upReq.Header.Set("Authorization", "Bearer tok")
	upReq.Header.Set("Content-Type", "application/json")
	upRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusOK {
		t.Fatalf("upload attachment: %d %s", upRec.Code, upRec.Body.String())
	}

	stReq := httptest.NewRequest(http.MethodGet, "/api/v1/ocr/status", nil)
	stReq.Header.Set("Authorization", "Bearer tok")
	stRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(stRec, stReq)
	if stRec.Code != http.StatusOK {
		t.Fatalf("ocr status: %d %s", stRec.Code, stRec.Body.String())
	}
	var ocrRes struct {
		DeferredQueueCount int `json:"deferred_queue_count"`
	}
	_ = json.Unmarshal(stRec.Body.Bytes(), &ocrRes)
	if ocrRes.DeferredQueueCount != 1 {
		t.Fatalf("expected deferred_queue_count=1, got %s", stRec.Body.String())
	}
}
