package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
)

const sessionCookieName = "ediary_session"

//go:embed assets/*
var embeddedAssets embed.FS

// Options configures the local HTTP dashboard and JSON REST API server.
type Options struct {
	Store        storage.Store
	Config       config.Config
	Addr         string
	Token        string
	NowFn        func() time.Time
	PollInterval time.Duration
	PingInterval time.Duration
	ShowQR       bool
}

// Server serves the embedded dashboard and authenticated /api/v1 JSON + SSE endpoints.
type Server struct {
	store        storage.Store
	cfg          config.Config
	addr         string
	token        string
	nowFn        func() time.Time
	tzLoc        *time.Location
	pollInterval time.Duration
	pingInterval time.Duration
	showQR       bool
	broker       *sseBroker
	mux          *http.ServeMux
}

// GenerateToken returns a cryptographically random 32-byte hex Bearer token.
func GenerateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate web bearer token: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// New constructs a validated Web Server bound to opts.Store.
func New(opts Options) (*Server, error) {
	if opts.Store == nil {
		return nil, fmt.Errorf("storage.Store is required for web server")
	}
	addr := strings.TrimSpace(opts.Addr)
	if addr == "" {
		addr = strings.TrimSpace(opts.Config.Web.Addr)
	}
	if addr == "" {
		addr = config.DefaultWebAddr
	}

	token := strings.TrimSpace(opts.Token)
	if token == "" {
		var err error
		token, err = GenerateToken()
		if err != nil {
			return nil, err
		}
	}

	baseNow := opts.NowFn
	if baseNow == nil {
		baseNow = time.Now
	}
	var tzLoc *time.Location
	if strings.TrimSpace(opts.Config.Timezone) != "" {
		tzLoc = opts.Config.Location()
	}
	nowFn := func() time.Time {
		t := baseNow()
		if tzLoc != nil {
			return t.In(tzLoc)
		}
		return t
	}

	pollInt := opts.PollInterval
	if pollInt <= 0 {
		pollInt = 1500 * time.Millisecond
	}
	pingInt := opts.PingInterval
	if pingInt <= 0 {
		pingInt = 25 * time.Second
	}

	s := &Server{
		store:        opts.Store,
		cfg:          opts.Config,
		addr:         addr,
		token:        token,
		nowFn:        nowFn,
		tzLoc:        tzLoc,
		pollInterval: pollInt,
		pingInterval: pingInt,
		showQR:       opts.ShowQR,
		broker:       newSSEBroker(opts.Store, pollInt),
		mux:          http.NewServeMux(),
	}
	s.registerRoutes()
	return s, nil
}

// Addr returns the configured bind address.
func (s *Server) Addr() string { return s.addr }

// Token returns the active Bearer authentication token.
func (s *Server) Token() string { return s.token }

// Handler returns the root http.Handler (suitable for httptest.NewServer).
func (s *Server) Handler() http.Handler {
	return s.withSecurityHeaders(s.mux)
}

// Close releases background SSE broker resources.
func (s *Server) Close() {
	if s.broker != nil {
		s.broker.closeAll()
	}
}

// Run starts listening on s.addr and gracefully shuts down when ctx is canceled.
func (s *Server) Run(ctx context.Context, stdout io.Writer) error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.addr, err)
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	if stdout != nil {
		listenAddr := ln.Addr().String()
		fmt.Fprintf(stdout, "ediary web UI listening on http://%s\n", listenAddr)
		if !IsLoopbackListenAddr(listenAddr) {
			fmt.Fprintf(stdout, "SECURITY WARNING: %s is exposed on a non-loopback interface without TLS. Use HTTPS reverse proxy or firewall rules.\n", listenAddr)
		}
		fmt.Fprintf(stdout, "API Bearer token: %s\n", s.token)
		openURL := fmt.Sprintf("http://%s/#token=%s", listenAddr, s.token)
		fmt.Fprintf(stdout, "Open in browser: %s\n", openURL)
		if s.showQR {
			qrURL := openURL
			if IsLoopbackListenAddr(listenAddr) {
				fmt.Fprintf(stdout, "Note: %s is loopback-only (use -web-addr 0.0.0.0:8765 to open from your phone).\n", listenAddr)
			} else if _, port, err := net.SplitHostPort(listenAddr); err == nil {
				if lanIP := DetectLANIP(); lanIP != "" {
					qrURL = fmt.Sprintf("http://%s:%s/#token=%s", lanIP, port, s.token)
					fmt.Fprintf(stdout, "LAN URL for phone: %s\n", qrURL)
				}
			}
			if qrText, qErr := FormatTerminalQR(qrURL); qErr == nil {
				fmt.Fprint(stdout, qrText)
			}
		}
		fmt.Fprintf(stdout, "Press Ctrl+C to stop.\n")
	}

	errCh := make(chan error, 1)
	go func() {
		if serveErr := srv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		s.Close()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		return nil
	case err := <-errCh:
		s.Close()
		return err
	}
}

func (s *Server) now() time.Time {
	if s.nowFn != nil {
		return s.nowFn()
	}
	if s.tzLoc != nil {
		return time.Now().In(s.tzLoc)
	}
	return time.Now()
}

func (s *Server) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /", s.handleIndex)
	s.mux.HandleFunc("GET /sw.js", s.handleServiceWorker)
	s.mux.HandleFunc("GET /assets/{file}", s.handleAsset)

	// Session cookie exchange (keeps secrets out of URLs & localStorage).
	s.mux.HandleFunc("POST /api/v1/auth", s.checkCSRF(s.handleAuth))
	s.mux.HandleFunc("POST /api/v1/logout", s.checkCSRF(s.handleLogout))

	// Academic API
	s.mux.HandleFunc("GET /api/v1/summary", s.requireAuth(s.handleGetSummary))
	s.mux.HandleFunc("GET /api/v1/stats", s.requireAuth(s.handleGetStats))
	s.mux.HandleFunc("GET /api/v1/grades", s.requireAuth(s.handleGetGrades))
	s.mux.HandleFunc("POST /api/v1/grades", s.requireAuth(s.handlePostGrade))
	s.mux.HandleFunc("POST /api/v1/grades/bulk", s.requireAuth(s.handleBulkGrades))
	s.mux.HandleFunc("PUT /api/v1/grades/{id}", s.requireAuth(s.handlePutGrade))
	s.mux.HandleFunc("DELETE /api/v1/grades/{id}", s.requireAuth(s.handleDeleteGrade))
	s.mux.HandleFunc("POST /api/v1/grades/{id}/review-card", s.requireAuth(s.handleGradeToReviewCard))

	s.mux.HandleFunc("POST /api/v1/remarks", s.requireAuth(s.handlePostRemark))
	s.mux.HandleFunc("POST /api/v1/remarks/{id}/toggle", s.requireAuth(s.handleToggleRemark))
	s.mux.HandleFunc("DELETE /api/v1/remarks/{id}", s.requireAuth(s.handleDeleteRemark))
	s.mux.HandleFunc("POST /api/v1/remarks/{id}/review-card", s.requireAuth(s.handleRemarkToReviewCard))

	s.mux.HandleFunc("PUT /api/v1/subjects/{id}", s.requireAuth(s.handlePutSubject))
	s.mux.HandleFunc("POST /api/v1/periods/{period}/freeze", s.requireAuth(s.handleFreezePeriod))
	s.mux.HandleFunc("DELETE /api/v1/periods/{period}/freeze", s.requireAuth(s.handleUnfreezePeriod))

	// Planning API (HW, Subtasks, Exams, Exam Prep, Schedule & Overrides)
	s.mux.HandleFunc("GET /api/v1/homeworks", s.requireAuth(s.handleGetHomeworks))
	s.mux.HandleFunc("POST /api/v1/homeworks", s.requireAuth(s.handlePostHomework))
	s.mux.HandleFunc("PUT /api/v1/homeworks/{id}", s.requireAuth(s.handlePutHomework))
	s.mux.HandleFunc("POST /api/v1/homeworks/{id}/toggle", s.requireAuth(s.handleToggleHomework))
	s.mux.HandleFunc("DELETE /api/v1/homeworks/done", s.requireAuth(s.handleClearDoneHomeworks))
	s.mux.HandleFunc("DELETE /api/v1/homeworks/{id}", s.requireAuth(s.handleDeleteHomework))
	s.mux.HandleFunc("POST /api/v1/homeworks/{id}/subtasks", s.requireAuth(s.handlePostSubtask))
	s.mux.HandleFunc("PUT /api/v1/homeworks/{id}/subtasks/{sid}", s.requireAuth(s.handlePutSubtask))
	s.mux.HandleFunc("POST /api/v1/homeworks/{id}/subtasks/{sid}/toggle", s.requireAuth(s.handleToggleSubtask))
	s.mux.HandleFunc("DELETE /api/v1/homeworks/{id}/subtasks/{sid}", s.requireAuth(s.handleDeleteSubtask))

	s.mux.HandleFunc("GET /api/v1/exams", s.requireAuth(s.handleGetExams))
	s.mux.HandleFunc("POST /api/v1/exams", s.requireAuth(s.handlePostExam))
	s.mux.HandleFunc("PUT /api/v1/exams/{id}", s.requireAuth(s.handlePutExam))
	s.mux.HandleFunc("POST /api/v1/exams/{id}/toggle", s.requireAuth(s.handleToggleExam))
	s.mux.HandleFunc("DELETE /api/v1/exams/{id}", s.requireAuth(s.handleDeleteExam))

	s.mux.HandleFunc("POST /api/v1/prep-tracks", s.requireAuth(s.handlePostPrepTrack))
	s.mux.HandleFunc("PUT /api/v1/prep-tracks/{id}", s.requireAuth(s.handlePutPrepTrack))
	s.mux.HandleFunc("DELETE /api/v1/prep-tracks/{id}", s.requireAuth(s.handleDeletePrepTrack))
	s.mux.HandleFunc("POST /api/v1/prep-tracks/{id}/topics", s.requireAuth(s.handlePostPrepTopic))
	s.mux.HandleFunc("PUT /api/v1/prep-tracks/{id}/topics/{tid}", s.requireAuth(s.handlePutPrepTopic))
	s.mux.HandleFunc("POST /api/v1/prep-tracks/{id}/topics/{tid}/cycle", s.requireAuth(s.handleCyclePrepTopic))
	s.mux.HandleFunc("DELETE /api/v1/prep-tracks/{id}/topics/{tid}", s.requireAuth(s.handleDeletePrepTopic))
	s.mux.HandleFunc("POST /api/v1/prep-tracks/{id}/mocks", s.requireAuth(s.handlePostPrepMock))
	s.mux.HandleFunc("PUT /api/v1/prep-tracks/{id}/mocks/{mid}", s.requireAuth(s.handlePutPrepMock))
	s.mux.HandleFunc("DELETE /api/v1/prep-tracks/{id}/mocks/{mid}", s.requireAuth(s.handleDeletePrepMock))
	s.mux.HandleFunc("POST /api/v1/prep-tracks/{id}/mocks/{mid}/review-card", s.requireAuth(s.handleMockToReviewCard))
	s.mux.HandleFunc("POST /api/v1/prep-tracks/{id}/mock-run", s.requireAuth(s.handlePostMockRun))
	s.mux.HandleFunc("POST /api/v1/exams/tracks/{id}/mock-run", s.requireAuth(s.handlePostMockRun))

	s.mux.HandleFunc("GET /api/v1/schedule", s.requireAuth(s.handleGetSchedule))
	s.mux.HandleFunc("POST /api/v1/schedule", s.requireAuth(s.handlePostLesson))
	s.mux.HandleFunc("PUT /api/v1/schedule/{id}", s.requireAuth(s.handlePutLesson))
	s.mux.HandleFunc("DELETE /api/v1/schedule/{id}", s.requireAuth(s.handleDeleteLesson))
	s.mux.HandleFunc("POST /api/v1/schedule/overrides", s.requireAuth(s.handlePostOverride))
	s.mux.HandleFunc("DELETE /api/v1/schedule/overrides/{id}", s.requireAuth(s.handleDeleteOverride))

	// Study, SM-2 Review, Export & Tools
	s.mux.HandleFunc("GET /api/v1/focus", s.requireAuth(s.handleGetFocus))
	s.mux.HandleFunc("POST /api/v1/focus", s.requireAuth(s.handlePostFocus))
	s.mux.HandleFunc("DELETE /api/v1/focus/{id}", s.requireAuth(s.handleDeleteFocus))
	s.mux.HandleFunc("POST /api/v1/focus/timer", s.requireAuth(s.handleFocusTimer))

	s.mux.HandleFunc("GET /api/v1/review", s.requireAuth(s.handleGetReview))
	s.mux.HandleFunc("GET /api/v1/review/cram", s.requireAuth(s.handleGetReviewCram))
	s.mux.HandleFunc("POST /api/v1/review/import", s.requireAuth(s.handleImportReview))
	s.mux.HandleFunc("GET /api/v1/review/export", s.requireAuth(s.handleExportReview))
	s.mux.HandleFunc("POST /api/v1/review", s.requireAuth(s.handlePostReview))
	s.mux.HandleFunc("PUT /api/v1/review/{id}", s.requireAuth(s.handlePutReview))
	s.mux.HandleFunc("POST /api/v1/review/{id}/rate", s.requireAuth(s.handleRateReview))
	s.mux.HandleFunc("DELETE /api/v1/review/{id}", s.requireAuth(s.handleDeleteReview))

	s.mux.HandleFunc("GET /api/v1/search", s.requireAuth(s.handleSearch))
	s.mux.HandleFunc("POST /api/v1/quickcmd", s.requireAuth(s.handleQuickCmd))
	s.mux.HandleFunc("POST /api/v1/quickcmd/batch", s.requireAuth(s.handlePostQuickCmdBatch))
	s.mux.HandleFunc("GET /api/v1/themes", s.requireAuth(s.handleGetThemes))
	s.mux.HandleFunc("GET /api/v1/forecast", s.requireAuth(s.handleGetForecast))
	s.mux.HandleFunc("POST /api/v1/calc", s.requireAuth(s.handleCalc))
	s.mux.HandleFunc("GET /api/v1/gpa-plan", s.requireAuth(s.handleGPAPlan))
	s.mux.HandleFunc("GET /api/v1/weekly-review", s.requireAuth(s.handleWeeklyReview))
	s.mux.HandleFunc("GET /api/v1/review/weekly", s.requireAuth(s.handleGetGuidedWeeklyReview))
	s.mux.HandleFunc("POST /api/v1/review/weekly/triage", s.requireAuth(s.handlePostWeeklyTriage))
	s.mux.HandleFunc("POST /api/v1/review/weekly/complete", s.requireAuth(s.handlePostWeeklyComplete))
	s.mux.HandleFunc("GET /api/v1/wrapped", s.requireAuth(s.handleGetWrapped))
	s.mux.HandleFunc("GET /api/v1/health", s.requireAuth(s.handleGetHealth))

	s.mux.HandleFunc("GET /api/v1/attendance", s.requireAuth(s.handleGetAttendance))
	s.mux.HandleFunc("POST /api/v1/attendance", s.requireAuth(s.handlePostAttendance))
	s.mux.HandleFunc("PUT /api/v1/attendance/{id}", s.requireAuth(s.handlePutAttendance))
	s.mux.HandleFunc("POST /api/v1/attendance/{id}/cycle", s.requireAuth(s.handleCycleAttendance))
	s.mux.HandleFunc("DELETE /api/v1/attendance/{id}", s.requireAuth(s.handleDeleteAttendance))

	s.mux.HandleFunc("PATCH /api/v1/settings", s.requireAuth(s.handlePatchSettings))
	s.mux.HandleFunc("GET /api/v1/history", s.requireAuth(s.handleGetHistory))
	s.mux.HandleFunc("POST /api/v1/undo", s.requireAuth(s.handleUndo))

	s.mux.HandleFunc("GET /api/v1/export", s.requireAuth(s.handleExport))
	s.mux.HandleFunc("GET /api/v1/calendar.ics", s.handleCalendarICS)
	s.mux.HandleFunc("POST /api/v1/calendar/rotate-token", s.requireAuth(s.handleRotateCalendarToken))
	s.mux.HandleFunc("GET /api/v1/reading", s.requireAuth(s.handleGetReading))
	s.mux.HandleFunc("POST /api/v1/reading", s.requireAuth(s.handlePostReading))
	s.mux.HandleFunc("PUT /api/v1/reading/{id}", s.requireAuth(s.handlePutReading))
	s.mux.HandleFunc("PATCH /api/v1/reading/{id}", s.requireAuth(s.handlePutReading))
	s.mux.HandleFunc("POST /api/v1/reading/{id}/progress", s.requireAuth(s.handleProgressReading))
	s.mux.HandleFunc("DELETE /api/v1/reading/{id}", s.requireAuth(s.handleDeleteReading))
	s.mux.HandleFunc("GET /api/v1/plan/timeboxes", s.requireAuth(s.handleGetTimeboxes))
	s.mux.HandleFunc("POST /api/v1/plan/timeboxes", s.requireAuth(s.handlePostTimebox))
	s.mux.HandleFunc("PUT /api/v1/plan/timeboxes/{id}", s.requireAuth(s.handlePutTimebox))
	s.mux.HandleFunc("PATCH /api/v1/plan/timeboxes/{id}", s.requireAuth(s.handlePutTimebox))
	s.mux.HandleFunc("DELETE /api/v1/plan/timeboxes/{id}", s.requireAuth(s.handleDeleteTimebox))
	s.mux.HandleFunc("GET /api/v1/plan/week", s.requireAuth(s.handleGetWeekPlan))
	s.mux.HandleFunc("POST /api/v1/plan/start", s.requireAuth(s.handlePostPlanStart))
	s.mux.HandleFunc("GET /api/v1/events", s.requireAuthSSE(s.handleSSE))
}

func (s *Server) effectiveFocusGoals(d *domain.Diary) (daily, weekly int) {
	if d != nil {
		return d.Settings.FocusDailyGoalMin, d.Settings.FocusWeeklyGoalMin
	}
	return s.cfg.FocusGoalDailyMin, s.cfg.FocusGoalWeeklyMin
}

func (s *Server) tokenMatches(cand string) bool {
	return len(cand) == len(s.token) && subtle.ConstantTimeCompare([]byte(cand), []byte(s.token)) == 1
}

func (s *Server) extractToken(r *http.Request, allowQuery bool) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if ck, err := r.Cookie(sessionCookieName); err == nil && strings.TrimSpace(ck.Value) != "" {
		return strings.TrimSpace(ck.Value)
	}
	if allowQuery {
		if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
			return q
		}
	}
	return ""
}

func isSameOriginRequest(r *http.Request) bool {
	if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs != "" {
		if sfs != "same-origin" && sfs != "none" {
			return false
		}
	}
	if orig := strings.TrimSpace(r.Header.Get("Origin")); orig != "" {
		u, err := url.Parse(orig)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			return false
		}
	}
	return true
}

func (s *Server) checkCSRF(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !isSameOriginRequest(r) {
			writeJSONError(w, http.StatusForbidden, "forbidden: cross-origin state-changing request rejected")
			return
		}
		next(w, r)
	}
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return s.checkCSRF(func(w http.ResponseWriter, r *http.Request) {
		if !s.tokenMatches(s.extractToken(r, false)) {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized: valid Bearer token or session required")
			return
		}
		next(w, r)
	})
}

func (s *Server) requireAuthSSE(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.tokenMatches(s.extractToken(r, true)) {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized: valid Bearer token or session required")
			return
		}
		next(w, r)
	}
}

func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if !s.tokenMatches(strings.TrimSpace(req.Token)) {
		writeJSONError(w, http.StatusUnauthorized, "invalid token")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    s.token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	raw, err := embeddedAssets.ReadFile("assets/index.html")
	if err != nil {
		http.Error(w, "dashboard asset missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(raw)
}

func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request) {
	file := path.Base(strings.TrimSpace(r.PathValue("file")))
	var ct string
	switch file {
	case "styles.css":
		ct = "text/css; charset=utf-8"
	case "i18n.js", "charts.js", "views.js", "app.js", "sw.js":
		ct = "application/javascript; charset=utf-8"
	case "manifest.json":
		ct = "application/manifest+json; charset=utf-8"
	case "icon.svg":
		ct = "image/svg+xml"
	default:
		http.NotFound(w, r)
		return
	}
	raw, err := embeddedAssets.ReadFile("assets/" + file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(raw)
}

func requestedYear(r *http.Request) string {
	if y := strings.TrimSpace(r.URL.Query().Get("year")); y != "" {
		return y
	}
	return strings.TrimSpace(r.Header.Get("X-Ediary-Year"))
}

// checkWritableYear prevents accidental mutations while the user is browsing an archived academic year.
func checkWritableYear(r *http.Request, d *domain.Diary) error {
	y := requestedYear(r)
	if y == "" {
		return nil
	}
	norm := strings.ReplaceAll(y, "-", "/")
	if norm != d.OperationalYear() {
		return fmt.Errorf("cannot modify archived academic year %q (operational year is %q)", norm, d.OperationalYear())
	}
	return nil
}

func (s *Server) loadOperationalDiary(r *http.Request) (*domain.Diary, int, bool, error) {
	d, _, err := s.store.Reload()
	if err != nil {
		return nil, 0, false, err
	}
	d.SetViewYear(d.OperationalYear())
	if y := requestedYear(r); y != "" {
		if !d.SetViewYear(y) {
			return nil, 0, false, fmt.Errorf("academic year %q not found", y)
		}
	}
	period := 0
	if pStr := strings.TrimSpace(r.URL.Query().Get("period")); pStr != "" {
		p, errP := strconv.Atoi(pStr)
		if errP != nil || p < 0 {
			return nil, 0, false, fmt.Errorf("invalid period %q", pStr)
		}
		if p <= d.ActiveYearConfig().PeriodCount() {
			period = p
		}
	}
	includeDrafts := r.URL.Query().Get("drafts") == "1" || strings.EqualFold(r.URL.Query().Get("drafts"), "true")
	return d, period, includeDrafts, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, payload)
	_, _ = w.Write([]byte("\n"))
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSONBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.UnmarshalRead(io.LimitReader(r.Body, 1<<20), dst)
}
