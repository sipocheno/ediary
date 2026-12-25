package web

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/storage"
)

func (s *Server) calendarToken() string {
	cfg := s.currentConfig()
	tok, _ := cfg.ResolveCalendarToken()
	return tok
}

func (s *Server) calendarTokenMatches(cand string) bool {
	ct := s.calendarToken()
	if ct == "" || cand == "" {
		return false
	}
	return len(cand) == len(ct) && subtle.ConstantTimeCompare([]byte(cand), []byte(ct)) == 1
}

// handleCalendarICS serves a read-only RFC 5545 subscription feed protected strictly by
// the isolated web.calendar_token (never accepts web.token, and calendar_token never grants API access).
func (s *Server) handleCalendarICS(w http.ResponseWriter, r *http.Request) {
	if s.calendarToken() == "" {
		writeJSONError(w, http.StatusNotFound, "calendar feed is disabled (configure web.calendar_token or EDIARY_CALENDAR_TOKEN)")
		return
	}
	cand := ""
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		cand = strings.TrimSpace(auth[7:])
	} else {
		cand = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	if !s.calendarTokenMatches(cand) {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized: invalid calendar token")
		return
	}

	includeReading := r.URL.Query().Get("reading") == "1" || strings.EqualFold(r.URL.Query().Get("reading"), "true")
	rev, _ := s.store.DiaryRevision()
	etag := fmt.Sprintf(`"ediary-ics-v%d-r%v"`, rev, includeReading)
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm != "" && inm == etag {
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "private, max-age=60")
		w.WriteHeader(http.StatusNotModified)
		return
	}

	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	tr := i18n.Get(d.Settings.Language)
	ics := storage.BuildLiveICSBytes(d, includeReading, s.now(), tr)
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="ediary.ics"`)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, max-age=60")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(ics)
}

func (s *Server) handleRotateCalendarToken(w http.ResponseWriter, r *http.Request) {
	tok, err := GenerateToken()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.updateConfig(func(c *config.Config) {
		c.Web.CalendarToken = tok
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"calendar_token": tok,
		"feed_path":      "/api/v1/calendar.ics?token=" + tok,
	})
}

// ── Reading Pacer API ────────────────────────────────────────────────────────

type readingItemDTO struct {
	domain.ReadingItem
	Pace domain.ReadingPace `json:"pace"`
}

func (s *Server) handleGetReading(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	now := s.now()
	status := r.URL.Query().Get("status")
	q := r.URL.Query().Get("q")
	items := d.FilterReadingItems(status, q)
	out := make([]readingItemDTO, len(items))
	for i, it := range items {
		out[i] = readingItemDTO{
			ReadingItem: it,
			Pace:        d.ComputeReadingPace(it, now),
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "count": len(out)})
}

func (s *Server) handlePostReading(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Subject        string `json:"subject"`
		Title          string `json:"title"`
		Kind           string `json:"kind"`
		UnitLabel      string `json:"unit_label"`
		TotalUnits     int    `json:"total_units"`
		CompletedUnits int    `json:"completed_units"`
		DueDate        string `json:"due_date"`
		ExamTrackID    int    `json:"exam_track_id"`
		EstMinPerUnit  int    `json:"est_min_per_unit"`
		Status         string `json:"status"`
		Link           string `json:"link"`
		Notes          string `json:"notes"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Title) == "" {
		writeJSONError(w, http.StatusBadRequest, "title is required")
		return
	}
	var created readingItemDTO
	var statusErr int
	now := s.now()
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: add reading item", func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		id := d.AddReadingItem(domain.ReadingItemInput{
			Subject:        req.Subject,
			Title:          req.Title,
			Kind:           req.Kind,
			UnitLabel:      req.UnitLabel,
			TotalUnits:     req.TotalUnits,
			CompletedUnits: req.CompletedUnits,
			DueDate:        req.DueDate,
			ExamTrackID:    req.ExamTrackID,
			EstMinPerUnit:  req.EstMinPerUnit,
			Status:         req.Status,
			Link:           req.Link,
			Notes:          req.Notes,
		}, now)
		if it, ok := d.GetReadingItemByID(id); ok {
			created = readingItemDTO{ReadingItem: it, Pace: d.ComputeReadingPace(it, now)}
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
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handlePutReading(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid reading id")
		return
	}
	var req struct {
		Subject        *string `json:"subject"`
		Title          *string `json:"title"`
		Kind           *string `json:"kind"`
		UnitLabel      *string `json:"unit_label"`
		TotalUnits     *int    `json:"total_units"`
		CompletedUnits *int    `json:"completed_units"`
		DueDate        *string `json:"due_date"`
		ExamTrackID    *int    `json:"exam_track_id"`
		EstMinPerUnit  *int    `json:"est_min_per_unit"`
		Status         *string `json:"status"`
		Link           *string `json:"link"`
		Notes          *string `json:"notes"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	var updated readingItemDTO
	var statusErr int
	now := s.now()
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: update reading #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		cur, ok := d.GetReadingItemByID(id)
		if !ok || cur.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("reading item #%d not found", id)
		}
		in := domain.ReadingItemInput{
			Subject: cur.Subject, Title: cur.Title, Kind: cur.Kind, UnitLabel: cur.UnitLabel,
			TotalUnits: cur.TotalUnits, CompletedUnits: cur.CompletedUnits, DueDate: cur.DueDate,
			ExamTrackID: cur.ExamTrackID, EstMinPerUnit: cur.EstMinPerUnit, Status: cur.Status,
			Link: cur.Link, Notes: cur.Notes,
		}
		if req.Subject != nil {
			in.Subject = *req.Subject
		}
		if req.Title != nil {
			in.Title = *req.Title
		}
		if req.Kind != nil {
			in.Kind = *req.Kind
		}
		if req.UnitLabel != nil {
			in.UnitLabel = *req.UnitLabel
		}
		if req.TotalUnits != nil {
			in.TotalUnits = *req.TotalUnits
		}
		if req.CompletedUnits != nil {
			in.CompletedUnits = *req.CompletedUnits
		}
		if req.DueDate != nil {
			in.DueDate = *req.DueDate
		}
		if req.ExamTrackID != nil {
			in.ExamTrackID = *req.ExamTrackID
		}
		if req.EstMinPerUnit != nil {
			in.EstMinPerUnit = *req.EstMinPerUnit
		}
		if req.Status != nil {
			in.Status = *req.Status
		}
		if req.Link != nil {
			in.Link = *req.Link
		}
		if req.Notes != nil {
			in.Notes = *req.Notes
		}
		d.UpdateReadingItemByID(id, in, now)
		if it, ok := d.GetReadingItemByID(id); ok {
			updated = readingItemDTO{ReadingItem: it, Pace: d.ComputeReadingPace(it, now)}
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

func (s *Server) handleProgressReading(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid reading id")
		return
	}
	var req struct {
		Delta int `json:"delta"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if req.Delta == 0 {
		req.Delta = 1
	}
	var updated readingItemDTO
	var statusErr int
	now := s.now()
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: reading progress #%d (%+d)", id, req.Delta), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		it, ok := d.AdjustReadingProgress(id, req.Delta, now)
		if !ok {
			statusErr = http.StatusNotFound
			return fmt.Errorf("reading item #%d not found", id)
		}
		updated = readingItemDTO{ReadingItem: it, Pace: d.ComputeReadingPace(it, now)}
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

func (s *Server) handleDeleteReading(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid reading id")
		return
	}
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete reading #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if !d.DeleteReadingItemByID(id, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("reading item #%d not found", id)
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
	writeJSON(w, http.StatusOK, map[string]int{"deleted": id})
}

// ── Pinned Timeboxes API (Day Timeline Drag-and-Drop) ────────────────────────

func (s *Server) handleGetTimeboxes(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))
	items := d.PinnedTimeboxesForDate(dateStr)
	if items == nil {
		items = []domain.PinnedTimebox{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"timeboxes": items, "count": len(items)})
}

func (s *Server) handlePostTimebox(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Date        string `json:"date"`
		StartMin    int    `json:"start_min"`
		DurationMin int    `json:"duration_min"`
		Kind        string `json:"kind"`
		RefID       int    `json:"ref_id"`
		Subject     string `json:"subject"`
		Title       string `json:"title"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	req := domain.PinnedTimeboxInput{
		Date:        body.Date,
		StartMin:    body.StartMin,
		DurationMin: body.DurationMin,
		Kind:        body.Kind,
		RefID:       body.RefID,
		Subject:     body.Subject,
		Title:       body.Title,
	}
	var createdID int
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: pin timebox", func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		id, ok := d.AddPinnedTimebox(req, s.now())
		if !ok {
			statusErr = http.StatusBadRequest
			return fmt.Errorf("invalid timebox date")
		}
		createdID = id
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
	writeJSON(w, http.StatusCreated, map[string]int{"id": createdID})
}

func (s *Server) handlePutTimebox(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid timebox id")
		return
	}
	var req struct {
		Date        *string `json:"date"`
		StartMin    *int    `json:"start_min"`
		DurationMin *int    `json:"duration_min"`
		Kind        *string `json:"kind"`
		Subject     *string `json:"subject"`
		Title       *string `json:"title"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: update timebox #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		in := domain.PinnedTimeboxInput{StartMin: -1, DurationMin: -1}
		if req.Date != nil {
			in.Date = *req.Date
		}
		if req.StartMin != nil {
			in.StartMin = *req.StartMin
		}
		if req.DurationMin != nil {
			in.DurationMin = *req.DurationMin
		}
		if req.Kind != nil {
			in.Kind = *req.Kind
		}
		if req.Subject != nil {
			in.Subject = *req.Subject
		}
		if req.Title != nil {
			in.Title = *req.Title
		}
		if !d.UpdatePinnedTimeboxByID(id, in, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("timebox #%d not found", id)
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
	writeJSON(w, http.StatusOK, map[string]int{"id": id})
}

func (s *Server) handleDeleteTimebox(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid timebox id")
		return
	}
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete timebox #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if !d.DeletePinnedTimeboxByID(id, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("timebox #%d not found", id)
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
	writeJSON(w, http.StatusOK, map[string]int{"deleted": id})
}
