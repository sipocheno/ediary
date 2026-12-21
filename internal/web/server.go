package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/storage"
)

//go:embed assets/index.html
var embeddedAssets embed.FS

// Options configures the local HTTP dashboard and JSON REST API server.
type Options struct {
	Store        storage.Store
	Config       config.Config
	Addr         string
	Token        string
	NowFn        func() time.Time
	PollInterval time.Duration
}

// Server serves the embedded dashboard and authenticated /api/v1 JSON + SSE endpoints.
type Server struct {
	store        storage.Store
	cfg          config.Config
	addr         string
	token        string
	nowFn        func() time.Time
	pollInterval time.Duration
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

	nowFn := opts.NowFn
	if nowFn == nil {
		nowFn = time.Now
	}
	pollInt := opts.PollInterval
	if pollInt <= 0 {
		pollInt = 1500 * time.Millisecond
	}

	s := &Server{
		store:        opts.Store,
		cfg:          opts.Config,
		addr:         addr,
		token:        token,
		nowFn:        nowFn,
		pollInterval: pollInt,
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
		fmt.Fprintf(stdout, "ediary web UI listening on http://%s\n", ln.Addr().String())
		fmt.Fprintf(stdout, "API Bearer token: %s\n", s.token)
		fmt.Fprintf(stdout, "Open in browser: http://%s/#token=%s\n", ln.Addr().String(), s.token)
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
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		return nil
	case err := <-errCh:
		return err
	}
}

func (s *Server) now() time.Time {
	if s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

func (s *Server) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /", s.handleIndex)

	// Authenticated REST API & SSE
	s.mux.HandleFunc("GET /api/v1/summary", s.requireAuth(s.handleGetSummary))
	s.mux.HandleFunc("GET /api/v1/grades", s.requireAuth(s.handleGetGrades))
	s.mux.HandleFunc("POST /api/v1/grades", s.requireAuth(s.handlePostGrade))
	s.mux.HandleFunc("DELETE /api/v1/grades/{id}", s.requireAuth(s.handleDeleteGrade))

	s.mux.HandleFunc("GET /api/v1/homeworks", s.requireAuth(s.handleGetHomeworks))
	s.mux.HandleFunc("POST /api/v1/homeworks", s.requireAuth(s.handlePostHomework))
	s.mux.HandleFunc("POST /api/v1/homeworks/{id}/toggle", s.requireAuth(s.handleToggleHomework))
	s.mux.HandleFunc("DELETE /api/v1/homeworks/{id}", s.requireAuth(s.handleDeleteHomework))

	s.mux.HandleFunc("GET /api/v1/exams", s.requireAuth(s.handleGetExams))
	s.mux.HandleFunc("POST /api/v1/exams", s.requireAuth(s.handlePostExam))
	s.mux.HandleFunc("POST /api/v1/exams/{id}/toggle", s.requireAuth(s.handleToggleExam))
	s.mux.HandleFunc("DELETE /api/v1/exams/{id}", s.requireAuth(s.handleDeleteExam))

	s.mux.HandleFunc("GET /api/v1/schedule", s.requireAuth(s.handleGetSchedule))
	s.mux.HandleFunc("POST /api/v1/schedule", s.requireAuth(s.handlePostLesson))
	s.mux.HandleFunc("DELETE /api/v1/schedule/{id}", s.requireAuth(s.handleDeleteLesson))

	s.mux.HandleFunc("GET /api/v1/focus", s.requireAuth(s.handleGetFocus))
	s.mux.HandleFunc("POST /api/v1/focus", s.requireAuth(s.handlePostFocus))

	s.mux.HandleFunc("GET /api/v1/export", s.requireAuth(s.handleExport))
	s.mux.HandleFunc("GET /api/v1/events", s.requireAuth(s.handleSSE))
}

func (s *Server) extractToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	// Query fallback is needed for browser EventSource (SSE) and direct export downloads.
	if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
		return q
	}
	return ""
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cand := s.extractToken(r)
		if len(cand) != len(s.token) || subtle.ConstantTimeCompare([]byte(cand), []byte(s.token)) != 1 {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized: valid Bearer token required")
			return
		}
		next(w, r)
	}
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

func (s *Server) loadOperationalDiary(r *http.Request) (*domain.Diary, int, bool, error) {
	d, _, err := s.store.Reload()
	if err != nil {
		return nil, 0, false, err
	}
	d.SetViewYear(d.OperationalYear())
	if y := strings.TrimSpace(r.URL.Query().Get("year")); y != "" {
		if !d.SetViewYear(y) {
			return nil, 0, false, fmt.Errorf("academic year %q not found", y)
		}
	}
	period := 0
	if pStr := strings.TrimSpace(r.URL.Query().Get("period")); pStr != "" {
		p, errP := strconv.Atoi(pStr)
		if errP != nil || p < 0 || p > d.ActiveYearConfig().PeriodCount() {
			return nil, 0, false, fmt.Errorf("invalid period %q", pStr)
		}
		period = p
	}
	includeDrafts := r.URL.Query().Get("drafts") == "1" || strings.EqualFold(r.URL.Query().Get("drafts"), "true")
	return d, period, includeDrafts, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSONBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

// ── GET /api/v1/summary ──────────────────────────────────────────────────────

func (s *Server) handleGetSummary(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	tr := i18n.Get(d.Settings.Language)
	raw, err := storage.FormatConsoleSummaryJSON(d, period, s.now(), includeDrafts, s.cfg.AttendanceWarnThreshold, tr)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var sum storage.ConsoleSummaryJSON
	_ = json.Unmarshal(raw, &sum)

	yc := d.EffectiveYearConfig(period)
	writeJSON(w, http.StatusOK, map[string]any{
		"summary":    sum,
		"thresholds": yc.Thresholds,
		"annual":     d.AnnualMatrix("", includeDrafts),
		"subjects":   d.SubjectsForActiveYear(),
		"years":      d.YearSummaries(includeDrafts),
		"scale_spec": yc.ScaleSpec(),
	})
}

// ── /api/v1/grades ───────────────────────────────────────────────────────────

func (s *Server) handleGetGrades(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	q := r.URL.Query().Get("q")
	grades := d.FilterGrades(period, q, domain.SortByDateDesc)
	if !includeDrafts {
		filtered := make([]domain.Grade, 0, len(grades))
		for _, g := range grades {
			if !g.Draft {
				filtered = append(filtered, g)
			}
		}
		grades = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"grades":      grades,
		"remarks":     d.FilterRemarks(period, q),
		"dropped_ids": d.DroppedGradeIDs(period, includeDrafts),
		"scale":       d.EffectiveYearConfig(period).GradingScale,
	})
}

func (s *Server) handlePostGrade(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Subject  string  `json:"subject"`
		Value    string  `json:"value"`
		Value100 *int    `json:"value_100"`
		Weight   float64 `json:"weight"`
		Period   int     `json:"period"`
		Category string  `json:"category"`
		Comment  string  `json:"comment"`
		Draft    bool    `json:"draft"`
		Date     string  `json:"date"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	req.Subject = strings.TrimSpace(req.Subject)
	if req.Subject == "" {
		writeJSONError(w, http.StatusBadRequest, "subject is required")
		return
	}

	now := s.now()
	gradeDate := now
	if ds := strings.TrimSpace(req.Date); ds != "" {
		parsed, err := time.ParseInLocation("2006-01-02", ds, time.Local)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
			return
		}
		gradeDate = parsed
	}

	var created domain.Grade
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: add grade "+req.Subject, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		yc := d.ActiveYearConfig()
		spec := yc.ScaleSpec()

		var val100 int
		if req.Value100 != nil {
			val100 = *req.Value100
			if val100 < spec.Min100 || val100 > spec.Max100 {
				statusErr = http.StatusBadRequest
				return fmt.Errorf("value_100 outside active scale %s", yc.GradingScale)
			}
		} else {
			v, ok := domain.ParseGradeValue(req.Value, yc.GradingScale)
			if !ok {
				statusErr = http.StatusBadRequest
				return fmt.Errorf("invalid grade value %q for scale %s", req.Value, yc.GradingScale)
			}
			val100 = v
		}

		p := req.Period
		if p <= 0 {
			p = d.PeriodForDate(d.ActiveYear(), gradeDate)
		}
		if p < 1 || p > yc.PeriodCount() {
			statusErr = http.StatusBadRequest
			return fmt.Errorf("period must be between 1 and %d", yc.PeriodCount())
		}
		if d.IsPeriodFrozen(p) {
			statusErr = http.StatusConflict
			return fmt.Errorf("period %d is frozen", p)
		}

		cat := domain.NormalizeGradeCategory(req.Category)
		weight := req.Weight
		if weight <= 0 {
			if defW := s.cfg.DefaultWeightForCategory(cat); defW > 0 {
				weight = defW
			} else {
				weight = 1.0
			}
		}

		id := d.AddGrade(domain.GradeInput{
			Subject:  req.Subject,
			Value100: val100,
			Weight:   weight,
			Period:   p,
			Category: cat,
			Comment:  req.Comment,
			Draft:    req.Draft,
			Date:     gradeDate,
		}, now)
		created, _ = d.GetGradeByID(id)
		return nil
	})
	if err != nil {
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleDeleteGrade(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid grade id")
		return
	}
	var deleted bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete grade #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		deleted = d.DeleteGradeByID(id, s.now())
		if !deleted {
			return fmt.Errorf("grade #%d not found", id)
		}
		return nil
	})
	if err != nil {
		if !deleted {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

// ── /api/v1/homeworks ────────────────────────────────────────────────────────

func (s *Server) handleGetHomeworks(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	hideDone := r.URL.Query().Get("active") == "1"
	writeJSON(w, http.StatusOK, map[string]any{
		"homeworks": d.FilterHomeworks(r.URL.Query().Get("q"), hideDone),
	})
}

func (s *Server) handlePostHomework(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Subject    string   `json:"subject"`
		Task       string   `json:"task"`
		DueDate    string   `json:"due_date"`
		Priority   bool     `json:"priority"`
		Recurrence string   `json:"recurrence"`
		EstMinutes int      `json:"est_minutes"`
		Tags       []string `json:"tags"`
		Link       string   `json:"link"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Subject) == "" || strings.TrimSpace(req.Task) == "" {
		writeJSONError(w, http.StatusBadRequest, "subject and task are required")
		return
	}
	now := s.now()
	due := strings.TrimSpace(req.DueDate)
	if due == "" {
		due = now.In(time.Local).AddDate(0, 0, 1).Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", due); err != nil {
		writeJSONError(w, http.StatusBadRequest, "due_date must be YYYY-MM-DD")
		return
	}

	var created domain.Homework
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: add homework "+req.Subject, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		id := d.AddHomework(domain.HomeworkInput{
			Subject:    req.Subject,
			Task:       req.Task,
			DueDate:    due,
			Priority:   req.Priority,
			Recurrence: req.Recurrence,
			EstMinutes: req.EstMinutes,
			Tags:       req.Tags,
			Link:       req.Link,
		}, now)
		created, _ = d.GetHomeworkByID(id)
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleToggleHomework(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework id")
		return
	}
	var updated domain.Homework
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: toggle homework #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		ok, _, _ := d.ToggleHomeworkByID(id, s.now())
		found = ok
		if !ok {
			return fmt.Errorf("homework #%d not found", id)
		}
		updated, _ = d.GetHomeworkByID(id)
		return nil
	})
	if err != nil {
		if !found {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteHomework(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework id")
		return
	}
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete homework #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		found = d.DeleteHomeworkByID(id, s.now())
		if !found {
			return fmt.Errorf("homework #%d not found", id)
		}
		return nil
	})
	if err != nil {
		if !found {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

// ── /api/v1/exams ────────────────────────────────────────────────────────────

func (s *Server) handleGetExams(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	hidePast := r.URL.Query().Get("upcoming") == "1"
	writeJSON(w, http.StatusOK, map[string]any{
		"exams":       d.FilterExams(r.URL.Query().Get("q"), hidePast, s.now()),
		"prep_tracks": d.FilterExamPrepTracks(r.URL.Query().Get("q")),
	})
}

func (s *Server) handlePostExam(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Subject string `json:"subject"`
		Title   string `json:"title"`
		Kind    string `json:"kind"`
		Date    string `json:"date"`
		Room    string `json:"room"`
		Notes   string `json:"notes"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Subject) == "" || strings.TrimSpace(req.Title) == "" {
		writeJSONError(w, http.StatusBadRequest, "subject and title are required")
		return
	}
	if _, err := time.Parse("2006-01-02", strings.TrimSpace(req.Date)); err != nil {
		writeJSONError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
		return
	}
	var created domain.Exam
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: add exam "+req.Subject, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		id := d.AddExam(domain.ExamInput{
			Subject: req.Subject,
			Title:   req.Title,
			Kind:    req.Kind,
			Date:    req.Date,
			Room:    req.Room,
			Notes:   req.Notes,
		}, s.now())
		created, _ = d.GetExamByID(id)
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleToggleExam(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid exam id")
		return
	}
	var updated domain.Exam
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: toggle exam #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		found = d.ToggleExamPreparedByID(id, s.now())
		if !found {
			return fmt.Errorf("exam #%d not found", id)
		}
		updated, _ = d.GetExamByID(id)
		return nil
	})
	if err != nil {
		if !found {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteExam(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid exam id")
		return
	}
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete exam #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		found = d.DeleteExamByID(id, s.now())
		if !found {
			return fmt.Errorf("exam #%d not found", id)
		}
		return nil
	})
	if err != nil {
		if !found {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

// ── /api/v1/schedule ─────────────────────────────────────────────────────────

func (s *Server) handleGetSchedule(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	byDay := make([][]domain.Lesson, domain.WeekdayCount)
	for day := range domain.WeekdayCount {
		byDay[day] = d.LessonsForDay(day, domain.WeekAll)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"days":      byDay,
		"today":     d.EffectiveLessonsForDate(s.now()),
		"bells":     d.ActiveBells(),
		"conflicts": d.ScheduleConflicts(),
		"holidays":  d.HolidaysForYear(d.ActiveYear()),
	})
}

func (s *Server) handlePostLesson(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Day        int    `json:"day"`
		StartTime  string `json:"start_time"`
		Subject    string `json:"subject"`
		Room       string `json:"room"`
		WeekParity int    `json:"week_parity"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if req.Day < 0 || req.Day >= domain.WeekdayCount || strings.TrimSpace(req.Subject) == "" {
		writeJSONError(w, http.StatusBadRequest, "valid day (0..5) and subject are required")
		return
	}
	if _, err := time.Parse("15:04", strings.TrimSpace(req.StartTime)); err != nil {
		writeJSONError(w, http.StatusBadRequest, "start_time must be HH:MM")
		return
	}
	var created domain.Lesson
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: add lesson "+req.Subject, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		id := d.AddLesson(domain.LessonInput{
			Day:        req.Day,
			StartTime:  req.StartTime,
			Subject:    req.Subject,
			Room:       req.Room,
			WeekParity: req.WeekParity,
		}, s.now())
		created, _ = d.GetLessonByID(id)
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleDeleteLesson(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid lesson id")
		return
	}
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete lesson #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		found = d.DeleteLessonByID(id, s.now())
		if !found {
			return fmt.Errorf("lesson #%d not found", id)
		}
		return nil
	})
	if err != nil {
		if !found {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

// ── /api/v1/focus ────────────────────────────────────────────────────────────

func (s *Server) handleGetFocus(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	now := s.now()
	writeJSON(w, http.StatusOK, map[string]any{
		"analytics":    d.StudyAnalytics(now),
		"active_timer": d.ActiveTimer,
		"sessions":     d.RecentStudySessions(r.URL.Query().Get("q")),
		"heatmap":      d.StudyHeatmap(now, 12, ""),
		"day_plan":     d.PlanStudyDay(now, 0, false),
	})
}

func (s *Server) handlePostFocus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Subject string `json:"subject"`
		Minutes int    `json:"minutes"`
		Notes   string `json:"notes"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if req.Minutes < 1 || req.Minutes > 600 {
		writeJSONError(w, http.StatusBadRequest, "minutes must be between 1 and 600")
		return
	}
	now := s.now()
	var createdID int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: log focus %dm", req.Minutes), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		createdID = d.AddStudySession(domain.StudySessionInput{
			Subject:     req.Subject,
			Minutes:     req.Minutes,
			Notes:       req.Notes,
			CompletedAt: now,
		}, now)
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": createdID, "minutes": req.Minutes})
}

// ── /api/v1/export & /api/v1/events (SSE) ────────────────────────────────────

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	format := strings.TrimSpace(r.URL.Query().Get("format"))
	if format == "" {
		format = "html"
	}
	tr := i18n.Get(d.Settings.Language)
	data, filename, contentType, err := storage.ExportBytes(d, format, storage.ExportOptions{
		Period:                  period,
		IncludeDrafts:           includeDrafts,
		AttendanceWarnThreshold: s.cfg.AttendanceWarnThreshold,
		Now:                     s.now(),
	}, tr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	lastRev, _ := s.store.DiaryRevision()
	fmt.Fprintf(w, "event: revision\ndata: {\"revision\":%d}\n\n", lastRev)
	flusher.Flush()

	ticker := time.NewTicker(s.pollInterval)
	defer ticker.Stop()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			rev, err := s.store.DiaryRevision()
			if err != nil {
				continue
			}
			if rev != lastRev {
				lastRev = rev
				fmt.Fprintf(w, "event: revision\ndata: {\"revision\":%d}\n\n", rev)
				flusher.Flush()
			}
		}
	}
}
