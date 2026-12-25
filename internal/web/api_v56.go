package web

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/quickcmd"
	"ediary/internal/service"
)

func (s *Server) handleServiceWorker(w http.ResponseWriter, _ *http.Request) {
	raw, err := embeddedAssets.ReadFile("assets/sw.js")
	if err != nil {
		http.NotFound(w, nil)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Service-Worker-Allowed", "/")
	_, _ = w.Write(raw)
}

func (s *Server) handleGetThemes(w http.ResponseWriter, _ *http.Request) {
	cfgPath := config.FilePath()
	themesPath := filepath.Join(filepath.Dir(cfgPath), "themes.json")
	raw, err := os.ReadFile(themesPath)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"themes": []any{}})
		return
	}
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"themes": []any{}, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"themes": parsed})
}

func (s *Server) handleGetForecast(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	days := 30
	if rawD := strings.TrimSpace(r.URL.Query().Get("days")); rawD == "60" {
		days = 60
	}
	now := s.now()
	fc := domain.BuildWorkloadForecast(d, now, days, now)
	writeJSON(w, http.StatusOK, fc)
}

func (s *Server) handlePutSubtask(w http.ResponseWriter, r *http.Request) {
	hwID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || hwID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework id")
		return
	}
	subID, err := strconv.Atoi(r.PathValue("sid"))
	if err != nil || subID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid subtask id")
		return
	}
	var req struct {
		Title      *string `json:"title"`
		DueDate    *string `json:"due_date"`
		EstMinutes *int    `json:"est_minutes"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	now := s.now()
	var statusErr int
	var updated domain.Homework
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: update subtask #%d/%d", hwID, subID), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		hw, ok := d.GetHomeworkByID(hwID)
		if !ok || hw.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return service.ErrNotFound
		}
		var curSub domain.Subtask
		found := false
		for _, st := range hw.Subtasks {
			if st.ID == subID {
				curSub = st
				found = true
				break
			}
		}
		if !found {
			statusErr = http.StatusNotFound
			return service.ErrNotFound
		}
		title := curSub.Title
		if req.Title != nil {
			title = *req.Title
		}
		due := curSub.DueDate
		if req.DueDate != nil {
			due = *req.DueDate
		}
		est := curSub.EstMinutes
		if req.EstMinutes != nil {
			est = *req.EstMinutes
		}
		if !d.UpdateSubtask(hwID, subID, title, due, est, now) {
			statusErr = http.StatusBadRequest
			return service.ErrInvalidInput
		}
		updated, _ = d.GetHomeworkByID(hwID)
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

func (s *Server) handlePostQuickCmdBatch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text   string `json:"text"`
		DryRun *bool  `json:"dry_run"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(body.Text) == "" {
		writeJSONError(w, http.StatusBadRequest, "text is required")
		return
	}
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	now := s.now()
	tr := i18n.Get(d.Settings.Language)
	prev := quickcmd.ParseBatch(body.Text, quickcmd.Options{
		GradingScale:      d.ActiveYearConfig().GradingScale,
		Subjects:          d.UniqueSubjects(),
		DefaultExamKind:   tr.Nav.DefaultKind,
		WeightForCategory: s.currentConfig().DefaultWeightForCategory,
		Now:               now,
		Catalog:           tr,
		AllowBareVerb:     true,
	})
	if body.DryRun != nil && *body.DryRun {
		writeJSON(w, http.StatusOK, map[string]any{
			"dry_run":      true,
			"parsed_items": prev.ParsedItems,
			"errors":       prev.Errors,
		})
		return
	}
	if len(prev.ParsedItems) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":  "no valid commands found",
			"errors": prev.Errors,
		})
		return
	}

	var statusErr int
	var applied []quickcmd.ApplyResult
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: batch quickcmd (%d)", len(prev.ParsedItems)), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		tr := i18n.Get(d.Settings.Language)
		applyOpts := quickcmd.ApplyOptions{Now: now, Catalog: tr}
		for _, it := range prev.ParsedItems {
			parsed := it.Command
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
					return addErr
				}
				applied = append(applied, quickcmd.ApplyResult{
					Kind:          quickcmd.KindGrade,
					ID:            id,
					Period:        targetP,
					StatusMessage: quickcmd.FormatStatus(parsed, d.YearConfigFor(yr).GradingScale, tr),
				})
				continue
			}
			applied = append(applied, quickcmd.Apply(d, parsed, applyOpts))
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
	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":            true,
		"applied_count": len(applied),
		"applied":       applied,
		"errors":        prev.Errors,
	})
}
