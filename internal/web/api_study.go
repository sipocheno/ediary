package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/service"
	"ediary/internal/storage"
)

// ── Focus Sessions & Synchronized Pomodoro Timer ─────────────────────────────

func (s *Server) handleGetFocus(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	now := s.now()
	dailyGoal, weeklyGoal := s.effectiveFocusGoals(d)
	writeJSON(w, http.StatusOK, map[string]any{
		"analytics":     d.StudyAnalytics(now),
		"goal_progress": d.ComputeFocusGoalProgress(now, dailyGoal, weeklyGoal),
		"insights":      d.ComputeStudyInsights(now, period, includeDrafts),
		"active_timer":  d.ActiveTimer,
		"sessions":      d.RecentStudySessions(r.URL.Query().Get("q")),
		"heatmap":       d.StudyHeatmap(now, 12, strings.TrimSpace(r.URL.Query().Get("subject"))),
		"day_plan":      d.PlanStudyDay(now, period, includeDrafts),
		"presets":       service.DefaultPresets(s.currentConfig().PomodoroPresets),
		"server_now":    now,
	})
}

func (s *Server) handleGetWeekPlan(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	opts := domain.DefaultWeekPlanOptions()
	q := r.URL.Query()
	if v, err := strconv.Atoi(strings.TrimSpace(q.Get("days"))); err == nil && v > 0 {
		opts.Days = v
	}
	if v, err := strconv.Atoi(strings.TrimSpace(q.Get("budget"))); err == nil && v >= 0 {
		opts.DailyBudgetMin = v
	}
	if v, err := strconv.Atoi(strings.TrimSpace(q.Get("start_hour"))); err == nil && v > 0 {
		opts.StartHour = v
	}
	if v, err := strconv.Atoi(strings.TrimSpace(q.Get("end_hour"))); err == nil && v > 0 {
		opts.EndHour = v
	}
	if v, err := strconv.Atoi(strings.TrimSpace(q.Get("break_min"))); err == nil && v >= 0 {
		opts.BreakMin = v
	}
	if raw := strings.TrimSpace(q.Get("respect_rest")); raw != "" {
		opts.RespectRestDays = raw != "0" && !strings.EqualFold(raw, "false")
	}
	plan := service.BuildWeekPlan(d, opts, period, includeDrafts, s.now())
	tr := i18n.Get(d.Settings.Language)
	writeJSON(w, http.StatusOK, map[string]any{
		"plan":     plan,
		"markdown": service.FormatWeekPlanMarkdown(plan, tr),
	})
}

func (s *Server) handlePostPlanStart(w http.ResponseWriter, r *http.Request) {
	var blk domain.PlannedBlock
	if err := decodeJSONBody(r, &blk); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	now := s.now()
	var (
		timerOut  *domain.TimerState
		statusErr int
	)
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: start planned focus "+strings.TrimSpace(blk.Subject), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if err := service.StartPlannedBlockTimer(d, s.currentConfig().PomodoroPresets, blk, now); err != nil {
			statusErr = serviceErrHTTPStatus(err)
			return err
		}
		if d.ActiveTimer != nil {
			cp := *d.ActiveTimer
			timerOut = &cp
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
	writeJSON(w, http.StatusOK, map[string]any{
		"active_timer": timerOut,
		"server_now":   now,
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
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: log focus %dm", req.Minutes), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		createdID = d.AddStudySession(domain.StudySessionInput{
			Subject:     req.Subject,
			Minutes:     req.Minutes,
			Notes:       req.Notes,
			CompletedAt: now,
		}, now)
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
	writeJSON(w, http.StatusCreated, map[string]any{"id": createdID, "minutes": req.Minutes})
}

func (s *Server) handleDeleteFocus(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid session id")
		return
	}
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete focus #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		found := false
		for _, ss := range d.StudySessions {
			if ss.ID == id && ss.AcademicYear == d.ActiveYear() {
				found = true
				break
			}
		}
		if !found {
			statusErr = http.StatusNotFound
			return fmt.Errorf("session #%d not found in active year", id)
		}
		if !d.DeleteStudySessionByID(id, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("session #%d not found", id)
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

func (s *Server) handleFocusTimer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action      string `json:"action"` // start, resume, pause, reset, finish
		Subject     string `json:"subject"`
		PresetIdx   *int   `json:"preset_idx"`
		TargetKind  string `json:"target_kind"`
		TargetID    int    `json:"target_id"`
		TargetTitle string `json:"target_title"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	now := s.now()

	var (
		timerOut *domain.TimerState
		logged   bool
		loggedM  int
	)
	switch action {
	case "start":
		pIdx := -1
		if req.PresetIdx != nil {
			pIdx = *req.PresetIdx
		}
		_, err := s.store.Update(func(d *domain.Diary) error {
			d.SetViewYear(d.OperationalYear())
			timerOut = service.StartTimer(d, s.currentConfig().PomodoroPresets, pIdx, req.Subject, req.TargetKind, req.TargetID, req.TargetTitle, now)
			return nil
		})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	case "resume":
		_, err := s.store.Update(func(d *domain.Diary) error {
			d.SetViewYear(d.OperationalYear())
			var ok bool
			timerOut, ok = service.ResumeTimer(d, now)
			if !ok {
				pIdx := -1
				if req.PresetIdx != nil {
					pIdx = *req.PresetIdx
				}
				timerOut = service.StartTimer(d, s.currentConfig().PomodoroPresets, pIdx, req.Subject, req.TargetKind, req.TargetID, req.TargetTitle, now)
			}
			return nil
		})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	case "pause":
		_, err := s.store.Update(func(d *domain.Diary) error {
			d.SetViewYear(d.OperationalYear())
			timerOut, _ = service.PauseTimer(d, now)
			return nil
		})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	case "reset":
		_, err := s.store.Update(func(d *domain.Diary) error {
			d.SetViewYear(d.OperationalYear())
			service.ResetTimer(d, now)
			return nil
		})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	case "finish":
		_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: finish Pomodoro", func(d *domain.Diary) error {
			d.SetViewYear(d.OperationalYear())
			logged, _, loggedM, _ = service.FinishTimer(d, s.currentConfig().PomodoroPresets, "Pomodoro (Web)", now)
			return nil
		})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	default:
		writeJSONError(w, http.StatusBadRequest, "action must be start, resume, pause, reset, or finish")
		return
	}

	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]any{
		"active_timer":   timerOut,
		"logged":         logged,
		"logged_minutes": loggedM,
		"server_now":     now,
	})
}

// ── SM-2 Spaced Repetition Review Cards ──────────────────────────────────────

func (s *Server) handleGetReview(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	now := s.now()
	q := r.URL.Query().Get("q")
	due := d.FilterReviewCards(q, true, now)
	all := d.FilterReviewCards(q, false, now)
	algo := d.Settings.ReviewAlgorithm
	if algo == "" {
		algo = domain.ReviewAlgoSM2
	}
	ret := d.Settings.FSRSDesiredRetention
	if ret <= 0 {
		ret = domain.DefaultFSRSRetention
	}
	type reviewCardDTO struct {
		domain.ReviewCard
		Retrievability   float64 `json:"retrievability"`
		PreviewIntervals [4]int  `json:"preview_intervals"`
	}
	enrich := func(cards []domain.ReviewCard) []reviewCardDTO {
		out := make([]reviewCardDTO, len(cards))
		for i, c := range cards {
			out[i] = reviewCardDTO{
				ReviewCard:       c,
				Retrievability:   domain.CardRetrievability(c, now),
				PreviewIntervals: domain.PreviewReviewIntervals(c, algo, ret, now),
			}
		}
		return out
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"due":               enrich(due),
		"all":               enrich(all),
		"due_count":         len(due),
		"total_count":       len(all),
		"hard_count":        d.HardReviewCount(),
		"decks":             d.AllReviewDecks(),
		"tags":              d.AllReviewTags(),
		"tracks":            d.FilterExamPrepTracks(""),
		"algorithm":         algo,
		"desired_retention": ret,
		"forecast_7d":       d.ReviewForecast7Days(now, 7),
	})
}

func (s *Server) handleGetReviewCram(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	q := r.URL.Query()
	var trackID int
	if raw := strings.TrimSpace(q.Get("track_id")); raw != "" {
		if v, pErr := strconv.Atoi(raw); pErr == nil && v > 0 {
			trackID = v
		}
	}
	hardOnly := q.Get("hard_only") == "1" || strings.EqualFold(q.Get("hard_only"), "true")
	cards := d.BuildCramQueue(domain.CramFilter{
		Subject:     strings.TrimSpace(q.Get("subject")),
		ExamTrackID: trackID,
		Deck:        strings.TrimSpace(q.Get("deck")),
		Tag:         strings.TrimSpace(q.Get("tag")),
		HardOnly:    hardOnly,
		Query:       strings.TrimSpace(q.Get("q")),
	})
	if cards == nil {
		cards = []domain.ReviewCard{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"cards":           cards,
		"count":           len(cards),
		"non_destructive": true,
	})
}

func (s *Server) handleImportReview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Format         string `json:"format"`
		Filename       string `json:"filename"`
		Content        string `json:"content"`
		DefaultSubject string `json:"default_subject"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		writeJSONError(w, http.StatusBadRequest, "content is required")
		return
	}
	fmtHint := strings.TrimSpace(req.Format)
	if fmtHint == "" {
		fmtHint = strings.TrimSpace(req.Filename)
	}
	var (
		rep       service.CardImportReport
		statusErr int
	)
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: import flashcards", func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		out, iErr := service.ImportCards(d, fmtHint, []byte(req.Content), req.DefaultSubject, s.now())
		if iErr != nil {
			statusErr = serviceErrHTTPStatus(iErr)
			return iErr
		}
		rep = out
		return nil
	})
	if err != nil {
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	if rep.Added > 0 {
		s.notifyChange()
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleExportReview(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	q := r.URL.Query()
	format := strings.TrimSpace(q.Get("format"))
	if format == "" {
		format = "tsv"
	}
	data, filename, contentType, err := service.ExportCardsByFormat(d, format, q.Get("subject"), q.Get("deck"), s.now())
	if err != nil {
		writeJSONError(w, serviceErrHTTPStatus(err), err.Error())
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (s *Server) handlePostReview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Subject     string   `json:"subject"`
		Deck        string   `json:"deck"`
		Tags        []string `json:"tags"`
		Prompt      string   `json:"prompt"`
		Answer      string   `json:"answer"`
		ExamTrackID int      `json:"exam_track_id"`
		TopicID     int      `json:"topic_id"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Subject) == "" || strings.TrimSpace(req.Prompt) == "" {
		writeJSONError(w, http.StatusBadRequest, "subject and prompt are required")
		return
	}
	var created domain.ReviewCard
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: add review card "+req.Subject, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		id := d.AddReviewCard(domain.ReviewCardInput{
			Subject:     req.Subject,
			Deck:        req.Deck,
			Tags:        req.Tags,
			Prompt:      req.Prompt,
			Answer:      req.Answer,
			ExamTrackID: req.ExamTrackID,
			TopicID:     req.TopicID,
		}, s.now())
		created, _ = d.GetReviewCardByID(id)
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

func (s *Server) handlePutReview(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid card id")
		return
	}
	var req struct {
		Subject     string   `json:"subject"`
		Deck        string   `json:"deck"`
		Tags        []string `json:"tags"`
		Prompt      string   `json:"prompt"`
		Answer      string   `json:"answer"`
		ExamTrackID int      `json:"exam_track_id"`
		TopicID     int      `json:"topic_id"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Subject) == "" || strings.TrimSpace(req.Prompt) == "" {
		writeJSONError(w, http.StatusBadRequest, "subject and prompt are required")
		return
	}
	var updated domain.ReviewCard
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: edit review card #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if c, ok := d.GetReviewCardByID(id); !ok || c.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("review card #%d not found in active year", id)
		}
		if !d.UpdateReviewCardByID(id, domain.ReviewCardInput{
			Subject:     req.Subject,
			Deck:        req.Deck,
			Tags:        req.Tags,
			Prompt:      req.Prompt,
			Answer:      req.Answer,
			ExamTrackID: req.ExamTrackID,
			TopicID:     req.TopicID,
		}, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("review card #%d not found", id)
		}
		updated, _ = d.GetReviewCardByID(id)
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

func (s *Server) handleRateReview(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid card id")
		return
	}
	var req struct {
		Rating int `json:"rating"`
	}
	if err := decodeJSONBody(r, &req); err != nil || req.Rating < 1 || req.Rating > 4 {
		writeJSONError(w, http.StatusBadRequest, "rating must be 1..4")
		return
	}
	var updated domain.ReviewCard
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: SM-2 review #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if c, ok := d.GetReviewCardByID(id); !ok || c.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("review card #%d not found in active year", id)
		}
		var found bool
		updated, found = d.ReviewCardGrade(id, req.Rating, s.now())
		if !found {
			statusErr = http.StatusNotFound
			return fmt.Errorf("review card #%d not found", id)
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
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteReview(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid card id")
		return
	}
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete review card #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if c, ok := d.GetReviewCardByID(id); !ok || c.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("review card #%d not found in active year", id)
		}
		if !d.DeleteReviewCardByID(id, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("review card #%d not found", id)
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

// ── Export ───────────────────────────────────────────────────────────────────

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
		AttendanceWarnThreshold: s.currentConfig().AttendanceWarnThreshold,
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
