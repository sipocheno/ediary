package web

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/quickcmd"
	"ediary/internal/service"
	"ediary/internal/storage"
)

// ── Global Search & Quick-Add Command Palette ────────────────────────────────

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	hits := d.GlobalSearch(q, s.now())
	if hits == nil {
		hits = []domain.SearchHit{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"query": q,
		"hits":  hits,
		"count": len(hits),
	})
}

func (s *Server) handleQuickCmd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Input   string `json:"input"`
		Period  int    `json:"period"`
		Preview bool   `json:"preview"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	input := strings.TrimSpace(req.Input)
	if input == "" {
		writeJSONError(w, http.StatusBadRequest, "input is required")
		return
	}
	now := s.now()

	if req.Preview {
		d, _, _, err := s.loadOperationalDiary(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if wErr := checkWritableYear(r, d); wErr != nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":      false,
				"preview": "",
				"hint":    wErr.Error(),
			})
			return
		}
		tr := i18n.Get(d.Settings.Language)
		parsed, hint, ok := quickcmd.Parse(input, quickcmd.Options{
			GradingScale:      d.ActiveYearConfig().GradingScale,
			Subjects:          d.UniqueSubjects(),
			DefaultExamKind:   tr.Nav.DefaultKind,
			WeightForCategory: s.currentConfig().DefaultWeightForCategory,
			Now:               now,
			Catalog:           tr,
			AllowBareVerb:     true,
		})
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      ok,
			"preview": parsed.Preview,
			"hint":    hint,
		})
		return
	}

	var (
		res       quickcmd.ApplyResult
		statusErr int
	)
	_, err := s.store.UpdateLabeled(domain.OriginWeb, func(d *domain.Diary) (string, error) {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return "", wErr
		}
		tr := i18n.Get(d.Settings.Language)
		parsed, hint, ok := quickcmd.Parse(input, quickcmd.Options{
			GradingScale:      d.ActiveYearConfig().GradingScale,
			Subjects:          d.UniqueSubjects(),
			DefaultExamKind:   tr.Nav.DefaultKind,
			WeightForCategory: s.currentConfig().DefaultWeightForCategory,
			Now:               now,
			Catalog:           tr,
			AllowBareVerb:     true,
		})
		if !ok {
			statusErr = http.StatusBadRequest
			if hint != "" {
				return "", errors.New(hint)
			}
			return "", fmt.Errorf("unrecognized quick command")
		}

		applyOpts := quickcmd.ApplyOptions{
			Period:  req.Period,
			Now:     now,
			Catalog: tr,
		}
		if parsed.Kind == quickcmd.KindGrade {
			yr, targetP := quickcmd.ResolveTargetPeriod(d, applyOpts)
			id, addErr := service.AddGrade(d, domain.GradeInput{
				AcademicYear: yr,
				Subject:      parsed.Subject,
				Value100:     parsed.Value100,
				Weight:       parsed.Weight,
				Period:       targetP,
				Category:     parsed.Category,
				Comment:      parsed.Text,
				Draft:        parsed.Draft,
				Date:         now,
			}, now)
			if addErr != nil {
				statusErr = serviceErrHTTPStatus(addErr)
				return "", addErr
			}
			res = quickcmd.ApplyResult{
				Kind:          quickcmd.KindGrade,
				ID:            id,
				Period:        targetP,
				StatusMessage: quickcmd.FormatStatus(parsed, d.YearConfigFor(yr).GradingScale, tr),
			}
			return parsed.Preview, nil
		}

		res = quickcmd.Apply(d, parsed, applyOpts)
		return parsed.Preview, nil
	})
	if err != nil {
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":      true,
		"id":      res.ID,
		"message": res.StatusMessage,
	})
}

// ── Exact Backend What-If Calculator, GPA Planner & Weekly Review ────────────

func (s *Server) handleCalc(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	var raw struct {
		service.CalcWhatIfRequest
		PeriodSet        *int  `json:"period"`
		IncludeDraftsSet *bool `json:"include_drafts"`
	}
	if err := decodeJSONBody(r, &raw); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	req := raw.CalcWhatIfRequest
	if raw.PeriodSet != nil {
		req.Period = *raw.PeriodSet
	} else {
		req.Period = period
	}
	if raw.IncludeDraftsSet != nil {
		req.IncludeDrafts = *raw.IncludeDraftsSet
	} else {
		req.IncludeDrafts = includeDrafts
	}

	res, err := service.CalcWhatIf(d, req, s.now())
	if err != nil {
		writeJSONError(w, serviceErrHTTPStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGPAPlan(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	weight := 1.0
	if wStr := strings.TrimSpace(r.URL.Query().Get("weight")); wStr != "" {
		if v, errV := strconv.ParseFloat(wStr, 64); errV == nil && v >= domain.MinWeight && v <= domain.MaxWeight {
			weight = v
		}
	}
	targetAvg := 0.0
	if tStr := strings.TrimSpace(r.URL.Query().Get("target")); tStr != "" {
		v, errV := strconv.ParseFloat(tStr, 64)
		if errV != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			writeJSONError(w, http.StatusBadRequest, "invalid target average")
			return
		}
		targetAvg = v
	}
	useCredits := r.URL.Query().Get("credits") == "1" || strings.EqualFold(r.URL.Query().Get("credits"), "true")

	plan, cg := service.PlanGPA(d, period, includeDrafts, weight, targetAvg, useCredits, s.now())
	writeJSON(w, http.StatusOK, map[string]any{
		"plan":       plan,
		"credit_gpa": cg,
		"scale":      d.EffectiveYearConfig(period).GradingScale,
	})
}

func (s *Server) handleWeeklyReview(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, service.WeeklyReview(d, s.now(), period, includeDrafts))
}

// ── Attendance CRUD ──────────────────────────────────────────────────────────

func (s *Server) handleGetAttendance(w http.ResponseWriter, r *http.Request) {
	d, period, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	q := r.URL.Query().Get("q")
	cfg := s.currentConfig()
	writeJSON(w, http.StatusOK, map[string]any{
		"records":        d.FilterAttendance(period, q),
		"summary":        d.AttendanceAnalyticsWithThreshold(period, cfg.AttendanceWarnThreshold),
		"warn_threshold": cfg.AttendanceWarnThreshold,
	})
}

type attendancePayload struct {
	Subject string `json:"subject"`
	Kind    string `json:"kind"`
	Lessons int    `json:"lessons"`
	Period  int    `json:"period"`
	Reason  string `json:"reason"`
	Date    string `json:"date"`
}

func (s *Server) handlePostAttendance(w http.ResponseWriter, r *http.Request) {
	var req attendancePayload
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Subject) == "" {
		writeJSONError(w, http.StatusBadRequest, "subject is required")
		return
	}
	kind, okKind := domain.ParseAttendanceKind(req.Kind)
	if !okKind {
		writeJSONError(w, http.StatusBadRequest, "kind must be absent, excused, sick, or late")
		return
	}
	if req.Lessons <= 0 {
		req.Lessons = 1
	}
	if req.Lessons > 10 {
		writeJSONError(w, http.StatusBadRequest, "lessons must be between 1 and 10")
		return
	}
	now := s.now()
	attDate := now
	if ds := strings.TrimSpace(req.Date); ds != "" {
		parsed, err := time.ParseInLocation("2006-01-02", ds, now.Location())
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
			return
		}
		attDate = parsed
	}

	var created domain.Attendance
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: log attendance "+req.Subject, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		id := d.AddAttendance(domain.AttendanceInput{
			Subject: req.Subject,
			Kind:    kind,
			Lessons: req.Lessons,
			Period:  req.Period,
			Reason:  req.Reason,
			Date:    attDate,
		}, now)
		created, _ = d.GetAttendanceByID(id)
		return nil
	})
	if err != nil {
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handlePutAttendance(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid attendance id")
		return
	}
	var req attendancePayload
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Subject) == "" {
		writeJSONError(w, http.StatusBadRequest, "subject is required")
		return
	}
	kind, okKind := domain.ParseAttendanceKind(req.Kind)
	if !okKind {
		writeJSONError(w, http.StatusBadRequest, "kind must be absent, excused, sick, or late")
		return
	}
	if req.Lessons < 1 || req.Lessons > 10 {
		writeJSONError(w, http.StatusBadRequest, "lessons must be between 1 and 10")
		return
	}
	now := s.now()
	var attDate time.Time
	if ds := strings.TrimSpace(req.Date); ds != "" {
		parsed, err := time.ParseInLocation("2006-01-02", ds, now.Location())
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
			return
		}
		attDate = parsed
	}

	var updated domain.Attendance
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: edit attendance #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if a, ok := d.GetAttendanceByID(id); !ok || a.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("attendance #%d not found in active year", id)
		}
		if !d.UpdateAttendanceByID(id, domain.AttendanceInput{
			Subject: req.Subject,
			Kind:    kind,
			Lessons: req.Lessons,
			Period:  req.Period,
			Reason:  req.Reason,
			Date:    attDate,
		}, now) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("attendance #%d not found", id)
		}
		updated, _ = d.GetAttendanceByID(id)
		return nil
	})
	if err != nil {
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleCycleAttendance(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid attendance id")
		return
	}
	var updated domain.Attendance
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: cycle attendance #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if a, ok := d.GetAttendanceByID(id); !ok || a.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("attendance #%d not found in active year", id)
		}
		if !d.CycleAttendanceKindByID(id, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("attendance #%d not found", id)
		}
		updated, _ = d.GetAttendanceByID(id)
		return nil
	})
	if err != nil {
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteAttendance(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid attendance id")
		return
	}
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete attendance #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if a, ok := d.GetAttendanceByID(id); !ok || a.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("attendance #%d not found in active year", id)
		}
		if !d.DeleteAttendanceByID(id, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("attendance #%d not found", id)
		}
		return nil
	})
	if err != nil {
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

// ── Settings Sync (Language / Operational Year / Scale / Period Mode) ────────

func (s *Server) handlePatchSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Language             *string  `json:"language"`
		OperationalYear      *string  `json:"operational_year"`
		GradingScale         *string  `json:"grading_scale"`
		PeriodMode           *string  `json:"period_mode"`
		FocusGoalDailyMin    *int     `json:"focus_goal_daily_min"`
		FocusGoalWeeklyMin   *int     `json:"focus_goal_weekly_min"`
		ReviewAlgorithm      *string  `json:"review_algorithm"`
		FSRSDesiredRetention *float64 `json:"fsrs_desired_retention"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	now := s.now()
	var (
		outLang string
		outYear string
		outAlgo string
		outRet  float64
		status  int
	)
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: update settings", func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if req.Language != nil {
			d.Settings.Language = i18n.NormalizeLang(*req.Language)
		}
		if req.OperationalYear != nil {
			y := strings.TrimSpace(*req.OperationalYear)
			if !d.HasAcademicYear(y) {
				status = http.StatusNotFound
				return fmt.Errorf("academic year %q not found", y)
			}
			d.SetOperationalYear(y, now)
		}
		if req.GradingScale != nil {
			d.UpdateActiveYearConfig(func(yc *domain.YearConfig) {
				yc.ApplyGradingScale(*req.GradingScale)
			}, now)
		}
		if req.PeriodMode != nil {
			d.UpdateActiveYearConfig(func(yc *domain.YearConfig) {
				yc.PeriodMode = domain.NormalizePeriodMode(*req.PeriodMode)
			}, now)
		}
		if req.FocusGoalDailyMin != nil {
			v := *req.FocusGoalDailyMin
			if v < 0 || v > 1440 {
				status = http.StatusBadRequest
				return fmt.Errorf("focus_goal_daily_min must be 0..1440")
			}
			d.Settings.FocusDailyGoalMin = v
		}
		if req.FocusGoalWeeklyMin != nil {
			v := *req.FocusGoalWeeklyMin
			if v < 0 || v > 10080 {
				status = http.StatusBadRequest
				return fmt.Errorf("focus_goal_weekly_min must be 0..10080")
			}
			d.Settings.FocusWeeklyGoalMin = v
		}
		if req.ReviewAlgorithm != nil {
			a := strings.ToLower(strings.TrimSpace(*req.ReviewAlgorithm))
			if a != domain.ReviewAlgoSM2 && a != domain.ReviewAlgoFSRS6 {
				status = http.StatusBadRequest
				return fmt.Errorf("review_algorithm must be sm2 or fsrs6")
			}
			d.Settings.ReviewAlgorithm = a
			if a == domain.ReviewAlgoFSRS6 {
				d.ConvertReviewCardsToFSRS6(now)
			}
		}
		if req.FSRSDesiredRetention != nil {
			v := *req.FSRSDesiredRetention
			if v < domain.MinFSRSRetention || v > domain.MaxFSRSRetention {
				status = http.StatusBadRequest
				return fmt.Errorf("fsrs_desired_retention must be %.2f..%.2f", domain.MinFSRSRetention, domain.MaxFSRSRetention)
			}
			d.Settings.FSRSDesiredRetention = v
		}
		outLang = d.Settings.Language
		outYear = d.OperationalYear()
		outAlgo = d.Settings.ReviewAlgorithm
		outRet = d.Settings.FSRSDesiredRetention
		return nil
	})
	if err != nil {
		if status == 0 {
			status = http.StatusInternalServerError
		}
		writeJSONError(w, status, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]any{
		"language":               outLang,
		"operational_year":       outYear,
		"review_algorithm":       outAlgo,
		"fsrs_desired_retention": outRet,
	})
}

// ── Persistent Undo History (SQLite UndoStore) ───────────────────────────────

func (s *Server) handleGetHistory(w http.ResponseWriter, r *http.Request) {
	us, ok := s.store.(storage.UndoStore)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"supported": false, "entries": []domain.UndoMeta{}})
		return
	}
	limit := 20
	if lStr := strings.TrimSpace(r.URL.Query().Get("limit")); lStr != "" {
		if v, err := strconv.Atoi(lStr); err == nil && v >= 1 && v <= 100 {
			limit = v
		}
	}
	entries, err := us.ListUndoMeta(limit)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if entries == nil {
		entries = []domain.UndoMeta{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"supported": true,
		"entries":   entries,
	})
}

func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request) {
	us, ok := s.store.(storage.UndoStore)
	if !ok {
		writeJSONError(w, http.StatusNotImplemented, "undo history requires SQLite storage")
		return
	}
	var req struct {
		TargetID int64 `json:"target_id"`
	}
	_ = decodeJSONBody(r, &req)
	var opts storage.RestoreUndoOptions
	opts.TargetID = req.TargetID
	if cur, lErr := s.store.Load(); lErr == nil && cur != nil {
		opts.PreserveTimer = true
		if cur.ActiveTimer != nil {
			cp := *cur.ActiveTimer
			opts.TimerOverride = &cp
		}
	}
	res, err := us.RestoreUndo(opts)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrUndoEmpty):
			writeJSONError(w, http.StatusConflict, "undo log is empty")
		case errors.Is(err, storage.ErrUndoNotFound):
			writeJSONError(w, http.StatusNotFound, "undo entry not found")
		default:
			writeJSONError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"popped": res.Popped,
		"meta":   res.Meta,
	})
}

func (s *Server) handleGetHealth(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	dailyGoal, weeklyGoal := s.effectiveFocusGoals(d)
	report := d.ComputeAcademicHealth(period, includeDrafts, dailyGoal, weeklyGoal, s.currentConfig().AttendanceWarnThreshold, s.now())
	writeJSON(w, http.StatusOK, report)
}
