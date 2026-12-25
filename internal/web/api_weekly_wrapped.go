package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"ediary/internal/domain"
	"ediary/internal/service"
)

func (s *Server) handleGetGuidedWeeklyReview(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	planOpts := domain.DefaultWeekPlanOptions()
	if rawBudget := strings.TrimSpace(r.URL.Query().Get("budget_min")); rawBudget != "" {
		if v, errV := strconv.Atoi(rawBudget); errV == nil && v >= 0 && v <= 600 {
			planOpts.DailyBudgetMin = v
		}
	}
	if rawRest := strings.TrimSpace(r.URL.Query().Get("respect_rest")); rawRest != "" {
		planOpts.RespectRestDays = rawRest != "0" && !strings.EqualFold(rawRest, "false")
	}
	snap := d.BuildWeeklyReviewSnapshot(domain.WeeklyReviewSnapshotOptions{
		Period:           period,
		IncludeDrafts:    includeDrafts,
		AttWarnThreshold: s.currentConfig().AttendanceWarnThreshold,
		PlanOptions:      planOpts,
	}, s.now())
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handlePostWeeklyTriage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID      int                     `json:"id"`
		Action  string                  `json:"action"`
		DueDate string                  `json:"due_date"`
		Items   []service.TriageRequest `json:"items"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	reqs := body.Items
	if len(reqs) == 0 && body.ID > 0 {
		reqs = []service.TriageRequest{{
			ID:      body.ID,
			Action:  body.Action,
			DueDate: body.DueDate,
		}}
	}
	if len(reqs) == 0 {
		writeJSONError(w, http.StatusBadRequest, "homework id or items required")
		return
	}

	now := s.now()
	var results []service.TriageResult
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: weekly triage (%d)", len(reqs)), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		for _, item := range reqs {
			res, tErr := service.TriageHomework(d, item, now)
			if tErr != nil {
				statusErr = serviceErrHTTPStatus(tErr)
				return tErr
			}
			results = append(results, res)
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
		"ok":      true,
		"results": results,
	})
}

func (s *Server) handlePostWeeklyComplete(w http.ResponseWriter, r *http.Request) {
	_, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	var raw struct {
		WeekStart       string `json:"week_start"`
		Period          *int   `json:"period"`
		IncludeDrafts   *bool  `json:"include_drafts"`
		OverdueResolved int    `json:"overdue_resolved"`
		WinNote         string `json:"win_note"`
		FocusNote       string `json:"focus_note"`
		DailyBudgetMin  *int   `json:"daily_budget_min"`
		RespectRestDays *bool  `json:"respect_rest_days"`
	}
	if err := decodeJSONBody(r, &raw); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	req := service.CompleteWeeklyReviewRequest{
		WeekStart:       raw.WeekStart,
		Period:          period,
		IncludeDrafts:   includeDrafts,
		OverdueResolved: raw.OverdueResolved,
		WinNote:         raw.WinNote,
		FocusNote:       raw.FocusNote,
		DailyBudgetMin:  raw.DailyBudgetMin,
		RespectRestDays: raw.RespectRestDays,
	}
	if raw.Period != nil {
		req.Period = *raw.Period
	}
	if raw.IncludeDrafts != nil {
		req.IncludeDrafts = *raw.IncludeDrafts
	}

	now := s.now()
	var saved domain.WeeklyReview
	var streak int
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, "Web: complete weekly review", func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		var cErr error
		saved, cErr = service.CompleteWeeklyReview(d, req, now)
		if cErr != nil {
			statusErr = serviceErrHTTPStatus(cErr)
			return cErr
		}
		streak = d.ReviewStreak(now)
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
		"ok":           true,
		"review":       saved,
		"streak_weeks": streak,
	})
}

func (s *Server) handleGetWrapped(w http.ResponseWriter, r *http.Request) {
	d, period, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if rawP := strings.TrimSpace(r.URL.Query().Get("period")); rawP != "" {
		if v, errV := strconv.Atoi(rawP); errV == nil && v >= 0 {
			period = v
		}
	}
	rep := domain.BuildWrappedReport(d, d.ActiveYear(), period, s.now())
	writeJSON(w, http.StatusOK, rep)
}
