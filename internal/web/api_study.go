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
		"heatmap":      d.StudyHeatmap(now, 12, strings.TrimSpace(r.URL.Query().Get("subject"))),
		"day_plan":     d.PlanStudyDay(now, 0, false),
		"presets":      service.DefaultPresets(s.cfg.PomodoroPresets),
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

func (s *Server) handleDeleteFocus(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid session id")
		return
	}
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete focus #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		found = d.DeleteStudySessionByID(id, s.now())
		if !found {
			return fmt.Errorf("session #%d not found", id)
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

func (s *Server) handleFocusTimer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action      string `json:"action"` // start, pause, reset, finish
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
			timerOut = service.StartTimer(d, s.cfg.PomodoroPresets, pIdx, req.Subject, req.TargetKind, req.TargetID, req.TargetTitle, now)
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
			logged, _, loggedM, _ = service.FinishTimer(d, s.cfg.PomodoroPresets, "Pomodoro (Web)", now)
			return nil
		})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	default:
		writeJSONError(w, http.StatusBadRequest, "action must be start, pause, reset, or finish")
		return
	}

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
	writeJSON(w, http.StatusOK, map[string]any{
		"due":         due,
		"all":         all,
		"due_count":   len(due),
		"total_count": len(all),
	})
}

func (s *Server) handlePostReview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Subject string `json:"subject"`
		Prompt  string `json:"prompt"`
		Answer  string `json:"answer"`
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
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: add review card "+req.Subject, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		id := d.AddReviewCard(domain.ReviewCardInput{
			Subject: req.Subject,
			Prompt:  req.Prompt,
			Answer:  req.Answer,
		}, s.now())
		created, _ = d.GetReviewCardByID(id)
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handlePutReview(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid card id")
		return
	}
	var req struct {
		Subject string `json:"subject"`
		Prompt  string `json:"prompt"`
		Answer  string `json:"answer"`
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
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: edit review card #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		found = d.UpdateReviewCardByID(id, domain.ReviewCardInput{
			Subject: req.Subject,
			Prompt:  req.Prompt,
			Answer:  req.Answer,
		}, s.now())
		if !found {
			return fmt.Errorf("review card #%d not found", id)
		}
		updated, _ = d.GetReviewCardByID(id)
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
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: SM-2 review #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		updated, found = d.ReviewCardGradeSM2(id, req.Rating, s.now())
		if !found {
			return fmt.Errorf("review card #%d not found", id)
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
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteReview(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid card id")
		return
	}
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete review card #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		found = d.DeleteReviewCardByID(id, s.now())
		if !found {
			return fmt.Errorf("review card #%d not found", id)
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
