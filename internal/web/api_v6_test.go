package web

import (
	"bytes"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"ediary/internal/config"
	"ediary/internal/secrets"
	"ediary/internal/storage"
)

func TestWebV6EndpointsAndDesktopAutoAuth(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "diary.db")
	cfgPath := filepath.Join(dir, "config.json")
	st, err := storage.OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer st.Close()

	cfg := config.Default()
	cfg.Telegram.Token = "12345:SECRETTOKEN"
	srv, err := New(Options{
		Store:  st,
		Config: cfg,
		Token:  "test-bearer-token-v6",
		Desktop: DesktopHooks{
			Version:          "6.1.0",
			DesktopMode:      true,
			AutoAuthLoopback: true,
			ConfigPath:       cfgPath,
			Secrets:          secrets.NewDefault(cfgPath),
		},
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	defer srv.Close()

	handler := srv.Handler()

	// 1. Desktop loopback GET / sets HttpOnly session cookie automatically.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8765/", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / returned %d", rec.Code)
	}
	var sessionCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName {
			sessionCookie = c
		}
	}
	if sessionCookie == nil || !sessionCookie.HttpOnly || sessionCookie.Value != "test-bearer-token-v6" {
		t.Fatalf("expected auto-auth HttpOnly session cookie on loopback desktop request, got %+v", sessionCookie)
	}

	// DNS-rebinding check: loopback remote with non-loopback Host must NOT receive session cookie!
	reqRebind := httptest.NewRequest(http.MethodGet, "http://evil.example/", nil)
	reqRebind.RemoteAddr = "127.0.0.1:54321"
	recRebind := httptest.NewRecorder()
	handler.ServeHTTP(recRebind, reqRebind)
	for _, c := range recRebind.Result().Cookies() {
		if c.Name == sessionCookieName {
			t.Fatalf("DNS rebinding host must NOT receive auto-auth session cookie")
		}
	}

	// Non-loopback GET / must NOT inject session cookie!
	reqLan := httptest.NewRequest(http.MethodGet, "/", nil)
	reqLan.RemoteAddr = "192.168.1.42:54321"
	recLan := httptest.NewRecorder()
	handler.ServeHTTP(recLan, reqLan)
	for _, c := range recLan.Result().Cookies() {
		if c.Name == sessionCookieName {
			t.Fatalf("non-loopback request must never receive auto-auth cookie!")
		}
	}

	// 2. GET /api/v1/providers returns spb active + 4 coming_soon placeholders.
	pReq := httptest.NewRequest(http.MethodGet, "/api/v1/providers", nil)
	pReq.AddCookie(sessionCookie)
	pRec := httptest.NewRecorder()
	handler.ServeHTTP(pRec, pReq)
	if pRec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/providers returned %d: %s", pRec.Code, pRec.Body.String())
	}
	var pBody struct {
		Providers []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(pRec.Body.Bytes(), &pBody); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(pBody.Providers) != 5 || pBody.Providers[0].ID != "spb" || pBody.Providers[0].Status != "active" {
		t.Fatalf("unexpected providers: %+v", pBody.Providers)
	}

	// 3. Coming soon provider auth returns 501 cleanly (dnevnikru is coming_soon; mes is now active in v6.1.0).
	csReq := httptest.NewRequest(http.MethodPost, "/api/v1/providers/dnevnikru/auth", bytes.NewBufferString(`{"input":"abc"}`))
	csReq.AddCookie(sessionCookie)
	csRec := httptest.NewRecorder()
	handler.ServeHTTP(csRec, csReq)
	if csRec.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501 for coming_soon provider, got %d", csRec.Code)
	}

	// 4. GET /api/v1/config must never leak Telegram/Web/Provider secrets.
	cReq := httptest.NewRequest(http.MethodGet, "/api/v1/config", nil)
	cReq.AddCookie(sessionCookie)
	cRec := httptest.NewRecorder()
	handler.ServeHTTP(cRec, cReq)
	if strings.Contains(cRec.Body.String(), "SECRETTOKEN") {
		t.Fatalf("GET /api/v1/config leaked secret token!")
	}

	// 5. PATCH /api/v1/config updates UI mode & theme.
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/v1/config", bytes.NewBufferString(`{"ui_mode":"advanced","theme":"nord"}`))
	patchReq.AddCookie(sessionCookie)
	patchRec := httptest.NewRecorder()
	handler.ServeHTTP(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("PATCH /api/v1/config returned %d: %s", patchRec.Code, patchRec.Body.String())
	}

	// 6. POST /api/v1/onboarding/complete seeds demo diary.
	onbReq := httptest.NewRequest(http.MethodPost, "/api/v1/onboarding/complete", bytes.NewBufferString(`{"mode":"demo","language":"ru"}`))
	onbReq.AddCookie(sessionCookie)
	onbRec := httptest.NewRecorder()
	handler.ServeHTTP(onbRec, onbReq)
	if onbRec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/onboarding/complete returned %d: %s", onbRec.Code, onbRec.Body.String())
	}
	infoReq := httptest.NewRequest(http.MethodGet, "/api/v1/app/info", nil)
	infoReq.AddCookie(sessionCookie)
	infoRec := httptest.NewRecorder()
	handler.ServeHTTP(infoRec, infoReq)
	if !strings.Contains(infoRec.Body.String(), `"onboarding_needed":false`) {
		t.Fatalf("expected onboarding_needed:false, got %s", infoRec.Body.String())
	}
	// Verify v6.1.0 presets, final grades isolation, breakdown formula, and remarks separation.
	prReq := httptest.NewRequest(http.MethodGet, "/api/v1/exams/presets", nil)
	prReq.AddCookie(sessionCookie)
	prRec := httptest.NewRecorder()
	handler.ServeHTTP(prRec, prReq)
	if prRec.Code != http.StatusOK || !strings.Contains(prRec.Body.String(), "ege-math-prof") || !strings.Contains(prRec.Body.String(), "oge-math") {
		t.Fatalf("GET /api/v1/exams/presets failed: %d %s", prRec.Code, prRec.Body.String())
	}

	// Add a remark and a final grade — neither may affect subject breakdown average!
	gAdd := httptest.NewRequest(http.MethodPost, "/api/v1/grades", bytes.NewBufferString(`{"subject":"Алгебра","value":"5","weight":2}`))
	gAdd.AddCookie(sessionCookie)
	handler.ServeHTTP(httptest.NewRecorder(), gAdd)

	rAdd := httptest.NewRequest(http.MethodPost, "/api/v1/remarks", bytes.NewBufferString(`{"subject":"Алгебра","text":"Забыл тетрадь","period":1}`))
	rAdd.AddCookie(sessionCookie)
	handler.ServeHTTP(httptest.NewRecorder(), rAdd)

	fAdd := httptest.NewRequest(http.MethodPost, "/api/v1/final-grades", bytes.NewBufferString(`{"subject":"Алгебра","kind":"period","period":1,"raw_value":"2"}`))
	fAdd.AddCookie(sessionCookie)
	handler.ServeHTTP(httptest.NewRecorder(), fAdd)

	bdReq := httptest.NewRequest(http.MethodGet, "/api/v1/grades/breakdown?subject=Алгебра", nil)
	bdReq.AddCookie(sessionCookie)
	bdRec := httptest.NewRecorder()
	handler.ServeHTTP(bdRec, bdReq)
	if bdRec.Code != http.StatusOK || !strings.Contains(bdRec.Body.String(), `"average":5`) || !strings.Contains(bdRec.Body.String(), `"remarks_count":1`) {
		t.Fatalf("remarks/final grade polluted breakdown: %d %s", bdRec.Code, bdRec.Body.String())
	}
}

func TestProfileIsolationBetweenLocalAndSyncedDBs(t *testing.T) {
	dir := t.TempDir()
	baseDB := filepath.Join(dir, "diary.db")
	cfgPath := filepath.Join(dir, "config.json")
	st, err := storage.OpenSQLite(baseDB, "ru")
	if err != nil {
		t.Fatalf("open base sqlite: %v", err)
	}
	sw := storage.NewSwitchableStore(st)
	defer sw.Close()

	srv, err := New(Options{
		Store:  sw,
		Config: config.Default(),
		Token:  "tok-prof",
		Desktop: DesktopHooks{
			Version:          "6.1.0",
			DesktopMode:      true,
			AutoAuthLoopback: true,
			BaseDBPath:       baseDB,
			ConfigPath:       cfgPath,
			Secrets:          secrets.NewDefault(cfgPath),
		},
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	defer srv.Close()

	// Seed a grade in the local profile DB.
	addGrade := func(sub string, v100 int) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/grades", bytes.NewBufferString(`{"subject":"`+sub+`","value":"5","weight":1}`))
		req.Header.Set("Authorization", "Bearer tok-prof")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			t.Fatalf("POST /api/v1/grades failed: %d %s", rec.Code, rec.Body.String())
		}
		_ = v100
	}
	addGrade("Демо-предмет", 500)

	// Connecting a synced account automatically isolates into profiles/spb-777.db!
	acctReq := httptest.NewRequest(http.MethodPost, "/api/v1/providers/accounts", bytes.NewBufferString(`{"provider":"spb","external_account_id":"777","display_name":"Артём","sync_now":false}`))
	acctReq.Header.Set("Authorization", "Bearer tok-prof")
	acctRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(acctRec, acctReq)
	if acctRec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/providers/accounts failed: %d %s", acctRec.Code, acctRec.Body.String())
	}

	// Synced profile must NOT contain the local demo grade!
	gReq := httptest.NewRequest(http.MethodGet, "/api/v1/grades", nil)
	gReq.Header.Set("Authorization", "Bearer tok-prof")
	gRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(gRec, gReq)
	if strings.Contains(gRec.Body.String(), "Демо-предмет") {
		t.Fatalf("local demo grade leaked into synced profile DB: %s", gRec.Body.String())
	}

	// Switching back to "local" restores the demo grade untouched!
	swReq := httptest.NewRequest(http.MethodPost, "/api/v1/profiles/switch", bytes.NewBufferString(`{"id":"local"}`))
	swReq.Header.Set("Authorization", "Bearer tok-prof")
	swRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(swRec, swReq)
	if swRec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/profiles/switch failed: %d %s", swRec.Code, swRec.Body.String())
	}
	gRec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(gRec2, gReq)
	if !strings.Contains(gRec2.Body.String(), "Демо-предмет") {
		t.Fatalf("expected demo grade preserved in local profile, got %s", gRec2.Body.String())
	}
}
