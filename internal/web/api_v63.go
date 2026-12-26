package web

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"ediary/internal/domain"
	"ediary/internal/ocr"
)

func (s *Server) registerV63Routes() {
	// Local offline system OCR (Apple Vision / Windows WinRT / Tesseract)
	s.mux.HandleFunc("GET /api/v1/ocr/status", s.requireAuth(s.handleOCRStatus))
	s.mux.HandleFunc("POST /api/v1/ocr/recognize", s.requireAuth(s.handleOCRRecognize))
	s.mux.HandleFunc("POST /api/v1/ocr/models/download", s.requireAuth(s.handleOCRDownloadModels))
	s.mux.HandleFunc("DELETE /api/v1/ocr/models", s.requireAuth(s.handleOCRDeleteModels))
	s.mux.HandleFunc("POST /api/v1/ocr/process-deferred", s.requireAuth(s.handleOCRProcessDeferred))

	// Smart homework parser & 1-click actions (all undo-logged in BEGIN IMMEDIATE tx)
	s.mux.HandleFunc("POST /api/v1/homeworks/parse", s.requireAuth(s.handleParseHomework))
	s.mux.HandleFunc("POST /api/v1/homeworks/{id}/apply-subtasks", s.requireAuth(s.handleApplyParsedSubtasks))
	s.mux.HandleFunc("POST /api/v1/homeworks/{id}/create-exam", s.requireAuth(s.handleCreateExamFromHW))
	s.mux.HandleFunc("POST /api/v1/homeworks/{id}/dismiss-assessment", s.requireAuth(s.handleDismissHWAssessment))
	s.mux.HandleFunc("POST /api/v1/homeworks/{id}/append-text", s.requireAuth(s.handleAppendHWText))

	// Desktop print report helper (bypasses WKWebView window.open / window.print limitations)
	s.mux.HandleFunc("POST /api/v1/print/html", s.requireAuth(s.handlePrintHTML))
}

func (s *Server) handlePrintHTML(w http.ResponseWriter, r *http.Request) {
	if s.desktop.OnPrintHTML == nil {
		writeJSONError(w, http.StatusNotImplemented, "desktop print handler unavailable")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	var req struct {
		Title string `json:"title"`
		HTML  string `json:"html"`
	}
	if err := decodeJSONBodyLimit(r, &req, 2<<20); err != nil || strings.TrimSpace(req.HTML) == "" {
		writeJSONError(w, http.StatusBadRequest, "html is required")
		return
	}
	if err := s.desktop.OnPrintHTML(strings.TrimSpace(req.Title), req.HTML); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) ocrRecognizer() ocr.Recognizer {
	if s.ocrRec != nil {
		return s.ocrRec
	}
	return ocr.Default()
}

func (s *Server) handleOCRStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), ocr.DefaultTimeout)
	defer cancel()
	st := s.ocrRecognizer().Status(ctx)
	pending := 0
	if sq := s.sqliteStore(); sq != nil {
		if list, err := sq.ListAttachments(0); err == nil {
			for _, a := range list {
				if strings.HasPrefix(strings.ToLower(a.MimeType), "image/") && a.SourceKind == "deferred-ocr" {
					pending++
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"available":            st.Available,
		"engine":               st.Engine,
		"languages":            st.Languages,
		"hint":                 st.Hint,
		"deferred_queue_count": pending,
	})
}

func (s *Server) handleOCRDownloadModels(w http.ResponseWriter, r *http.Request) {
	if s.rejectIfOffline(w) {
		return
	}
	var req struct {
		Languages []string `json:"languages"`
	}
	_ = decodeJSONBody(r, &req)
	ctx, cancel := context.WithTimeout(r.Context(), 2*ocr.DefaultTimeout)
	defer cancel()
	if err := ocr.DownloadAndroidModels(ctx, req.Languages); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleOCRDeleteModels(w http.ResponseWriter, _ *http.Request) {
	if err := ocr.DeleteAndroidModels(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleOCRProcessDeferred runs local PC OCR across synced image attachments queued from mobile.
func (s *Server) handleOCRProcessDeferred(w http.ResponseWriter, r *http.Request) {
	rec := s.ocrRecognizer()
	st := rec.Status(r.Context())
	if !st.Available {
		writeJSONError(w, http.StatusServiceUnavailable, ocr.ErrUnavailable.Error())
		return
	}
	sq := s.sqliteStore()
	if sq == nil {
		writeJSON(w, http.StatusOK, map[string]any{"processed": 0, "skipped": 0})
		return
	}
	list, err := sq.ListAttachments(0)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	processed, skipped := 0, 0
	now := s.now()
	for _, a := range list {
		if !strings.HasPrefix(strings.ToLower(a.MimeType), "image/") || a.SourceKind != "deferred-ocr" {
			continue
		}
		_, raw, rErr := sq.ReadAttachment(a.ID)
		if rErr != nil {
			skipped++
			continue
		}
		res, oErr := ocr.RecognizeWithLogging(r.Context(), rec, raw, a.MimeType)
		if oErr != nil || strings.TrimSpace(res.Text) == "" {
			skipped++
			continue
		}
		text := strings.TrimSpace(res.Text)
		updatedHW := false
		_, uErr := s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Deferred OCR attachment #%d", a.ID), func(d *domain.Diary) error {
			for i := range d.Homeworks {
				if d.Homeworks[i].ID == a.HomeworkID && d.Homeworks[i].AcademicYear == d.ActiveYear() {
					if strings.TrimSpace(d.Homeworks[i].Notes) == "" {
						d.Homeworks[i].Notes = text
					} else if !strings.Contains(d.Homeworks[i].Notes, text) {
						d.Homeworks[i].Notes += "\n\n" + text
					}
					d.Homeworks[i].UpdatedAt = now.UTC()
					updatedHW = true
					break
				}
			}
			return nil
		})
		if uErr == nil && updatedHW {
			_ = sq.UpdateAttachmentSourceKind(a.ID, "ocr-done")
			processed++
		} else {
			skipped++
		}
	}
	if processed > 0 {
		s.notifyChange()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"processed": processed,
		"skipped":   skipped,
		"engine":    st.Engine,
	})
}

func (s *Server) handleOCRRecognize(w http.ResponseWriter, r *http.Request) {
	var (
		data     []byte
		mimeType string
		subject  string
		dueDate  string
	)

	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, ocr.MaxImageBytes+(1<<20))
		if err := r.ParseMultipartForm(ocr.MaxImageBytes + (1 << 20)); err != nil {
			writeJSONError(w, http.StatusRequestEntityTooLarge, ocr.ErrImageTooLarge.Error())
			return
		}
		defer func() {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
		}()
		subject = strings.TrimSpace(r.FormValue("subject"))
		dueDate = strings.TrimSpace(r.FormValue("due_date"))

		// Allow attachment_id inside multipart as well.
		if attIDStr := strings.TrimSpace(r.FormValue("attachment_id")); attIDStr != "" {
			var err error
			data, mimeType, err = s.readAttachmentForOCR(attIDStr)
			if err != nil {
				writeJSONError(w, http.StatusNotFound, err.Error())
				return
			}
		} else {
			file, hdr, err := r.FormFile("image")
			if err != nil {
				file, hdr, err = r.FormFile("file")
			}
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, "image file or attachment_id is required")
				return
			}
			defer file.Close()
			if hdr != nil {
				mimeType = hdr.Header.Get("Content-Type")
			}
			raw, err := io.ReadAll(io.LimitReader(file, ocr.MaxImageBytes+1))
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, "failed to read uploaded image")
				return
			}
			data = raw
		}
	} else {
		var req struct {
			AttachmentID int64  `json:"attachment_id"`
			ImageB64     string `json:"image_b64"`
			MimeType     string `json:"mime_type"`
			Subject      string `json:"subject"`
			DueDate      string `json:"due_date"`
		}
		if err := decodeJSONBodyLimit(r, &req, 24<<20); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
			return
		}
		subject = strings.TrimSpace(req.Subject)
		dueDate = strings.TrimSpace(req.DueDate)
		mimeType = strings.TrimSpace(req.MimeType)

		if req.AttachmentID > 0 {
			var err error
			data, mimeType, err = s.readAttachmentForOCR(strconv.FormatInt(req.AttachmentID, 10))
			if err != nil {
				writeJSONError(w, http.StatusNotFound, err.Error())
				return
			}
		} else if strings.TrimSpace(req.ImageB64) != "" {
			b64 := strings.TrimSpace(req.ImageB64)
			if idx := strings.Index(b64, ","); idx > 0 && strings.HasPrefix(b64[:idx], "data:") {
				b64 = b64[idx+1:]
			}
			raw, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid base64 image")
				return
			}
			data = raw
		} else {
			writeJSONError(w, http.StatusBadRequest, "attachment_id or image is required")
			return
		}
	}

	res, err := ocr.RecognizeWithLogging(r.Context(), s.ocrRecognizer(), data, mimeType)
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, ocr.ErrUnavailable):
			status = http.StatusServiceUnavailable
		case errors.Is(err, ocr.ErrEmptyImage):
			status = http.StatusBadRequest
		case errors.Is(err, ocr.ErrImageTooLarge):
			status = http.StatusRequestEntityTooLarge
		case errors.Is(err, ocr.ErrUnsupportedFormat):
			status = http.StatusUnsupportedMediaType
		case errors.Is(err, context.DeadlineExceeded):
			status = http.StatusGatewayTimeout
		}
		writeJSONError(w, status, err.Error())
		return
	}

	parsed := domain.ParseHomeworkText(res.Text, subject, dueDate)
	writeJSON(w, http.StatusOK, map[string]any{
		"text":       res.Text,
		"lines":      res.Lines,
		"engine":     res.Engine,
		"confidence": res.Confidence,
		"parsed":     parsed,
	})
}

func (s *Server) readAttachmentForOCR(idStr string) ([]byte, string, error) {
	sq := s.sqliteStore()
	if sq == nil {
		return nil, "", errors.New("attachments unavailable")
	}
	id, err := strconv.ParseInt(strings.TrimSpace(idStr), 10, 64)
	if err != nil || id <= 0 {
		return nil, "", errors.New("invalid attachment_id")
	}
	att, raw, err := sq.ReadAttachment(id)
	if err != nil {
		return nil, "", errors.New("attachment not found")
	}
	return raw, att.MimeType, nil
}

func (s *Server) handleParseHomework(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text    string `json:"text"`
		Subject string `json:"subject"`
		DueDate string `json:"due_date"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	writeJSON(w, http.StatusOK, domain.ParseHomeworkText(req.Text, req.Subject, req.DueDate))
}

func (s *Server) handleApplyParsedSubtasks(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework id")
		return
	}
	var req struct {
		Subtasks   []domain.ParsedSubtask `json:"subtasks"`
		EstMinutes *int                   `json:"est_minutes"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	now := s.now()
	var (
		updated   domain.Homework
		added     int
		statusErr int
	)
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: split homework #%d into subtasks", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		hwIdx := -1
		for i := range d.Homeworks {
			if d.Homeworks[i].ID == id && d.Homeworks[i].AcademicYear == d.ActiveYear() {
				hwIdx = i
				break
			}
		}
		if hwIdx < 0 {
			statusErr = http.StatusNotFound
			return fmt.Errorf("homework #%d not found in active year", id)
		}

		items := req.Subtasks
		estSuggestion := 0
		if len(items) == 0 {
			parsed := domain.ParseHomeworkText(d.Homeworks[hwIdx].Task, d.Homeworks[hwIdx].Subject, d.Homeworks[hwIdx].DueDate)
			items = parsed.SuggestedSubtasks
			estSuggestion = parsed.SuggestedEstMinutes
		}
		if len(items) == 0 {
			statusErr = http.StatusBadRequest
			return errors.New("no subtasks to apply")
		}

		existing := make(map[string]struct{}, len(d.Homeworks[hwIdx].Subtasks))
		for _, st := range d.Homeworks[hwIdx].Subtasks {
			existing[strings.ToLower(strings.TrimSpace(st.Title))] = struct{}{}
		}
		sumEst := 0
		for _, st := range items {
			title := strings.TrimSpace(st.Title)
			if title == "" {
				continue
			}
			key := strings.ToLower(title)
			if _, dup := existing[key]; dup {
				continue
			}
			existing[key] = struct{}{}
			est := max(0, min(1440, st.EstMinutes))
			if _, ok := d.AddSubtaskWithMeta(id, title, "", est, now); ok {
				added++
				sumEst += est
			}
		}
		if added > 0 && d.Homeworks[hwIdx].EstMinutes == 0 {
			if req.EstMinutes != nil && *req.EstMinutes > 0 {
				d.Homeworks[hwIdx].EstMinutes = max(10, min(180, *req.EstMinutes))
			} else if estSuggestion > 0 {
				d.Homeworks[hwIdx].EstMinutes = estSuggestion
			} else if sumEst > 0 {
				d.Homeworks[hwIdx].EstMinutes = max(10, min(180, sumEst))
			}
		}
		updated, _ = d.GetHomeworkByID(id)
		return nil
	})
	if err != nil {
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	if added > 0 {
		s.notifyChange()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"homework": updated,
		"added":    added,
	})
}

func (s *Server) handleCreateExamFromHW(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework id")
		return
	}
	var req struct {
		Kind  string `json:"kind"`
		Title string `json:"title"`
		Date  string `json:"date"`
		Room  string `json:"room"`
		Notes string `json:"notes"`
	}
	_ = decodeJSONBody(r, &req)

	now := s.now()
	var (
		exam      domain.Exam
		created   bool
		duplicate bool
		statusErr int
	)
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: create exam from homework #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		hw, ok := d.GetHomeworkByID(id)
		if !ok || hw.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("homework #%d not found in active year", id)
		}

		parsed := domain.ParseHomeworkText(hw.Task, hw.Subject, hw.DueDate)
		ru := d.Settings.Language != "en"
		kind := strings.TrimSpace(req.Kind)
		title := strings.TrimSpace(req.Title)
		date := strings.TrimSpace(req.Date)
		if date == "" {
			date = hw.DueDate
		}
		if kind == "" && parsed.DetectedAssessment != nil {
			kind = domain.ExamKindForAssessment(parsed.DetectedAssessment.Kind, ru)
		} else if kind != "" && (kind == domain.AssessmentKindControl || kind == domain.AssessmentKindQuiz || kind == domain.AssessmentKindEssay || kind == domain.AssessmentKindLab) {
			kind = domain.ExamKindForAssessment(kind, ru)
		}
		if kind == "" {
			kind = domain.ExamKindForAssessment(domain.AssessmentKindControl, ru)
		}
		if title == "" {
			if parsed.DetectedAssessment != nil {
				if parsed.DetectedAssessment.Topic != "" {
					title = kind + ": " + parsed.DetectedAssessment.Topic
				} else {
					title = kind
				}
			} else {
				title = kind
			}
		}

		if d.HasMatchingExam(hw.Subject, date, kind) {
			duplicate = true
			for _, ex := range d.Exams {
				if ex.AcademicYear == d.ActiveYear() && strings.EqualFold(ex.Subject, hw.Subject) && ex.Date == date && strings.EqualFold(ex.Kind, kind) {
					exam = ex
					break
				}
			}
			return nil
		}

		notes := strings.TrimSpace(req.Notes)
		if notes == "" {
			notes = hw.Task
		}
		exID := d.AddExam(domain.ExamInput{
			AcademicYear: hw.AcademicYear,
			Subject:      hw.Subject,
			Title:        title,
			Kind:         kind,
			Date:         date,
			Room:         strings.TrimSpace(req.Room),
			Notes:        notes,
		}, now)
		exam, _ = d.GetExamByID(exID)
		created = true
		return nil
	})
	if err != nil {
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	if created {
		s.notifyChange()
		writeJSON(w, http.StatusCreated, map[string]any{
			"created":   true,
			"duplicate": false,
			"exam":      exam,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"created":   false,
		"duplicate": duplicate,
		"exam":      exam,
	})
}

func (s *Server) handleDismissHWAssessment(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework id")
		return
	}
	var req struct {
		Dismissed *bool `json:"dismissed"`
	}
	_ = decodeJSONBody(r, &req)
	dismissed := true
	if req.Dismissed != nil {
		dismissed = *req.Dismissed
	}
	now := s.now()
	var (
		updated   domain.Homework
		statusErr int
	)
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: dismiss assessment hint #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		for i := range d.Homeworks {
			if d.Homeworks[i].ID == id && d.Homeworks[i].AcademicYear == d.ActiveYear() {
				d.Homeworks[i].DismissedAssessment = dismissed
				d.Homeworks[i].UpdatedAt = now.UTC()
				updated = d.Homeworks[i]
				return nil
			}
		}
		statusErr = http.StatusNotFound
		return fmt.Errorf("homework #%d not found", id)
	})
	if err != nil {
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "homework": updated})
}

func (s *Server) handleAppendHWText(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework id")
		return
	}
	var req struct {
		Text   string `json:"text"`
		Target string `json:"target"` // "notes" (default) or "task"
	}
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.Text) == "" {
		writeJSONError(w, http.StatusBadRequest, "text is required")
		return
	}
	target := strings.ToLower(strings.TrimSpace(req.Target))
	if target != "task" {
		target = "notes"
	}
	chunk := strings.TrimSpace(req.Text)
	now := s.now()
	var (
		updated   domain.Homework
		statusErr int
	)
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: add OCR text to homework #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		for i := range d.Homeworks {
			if d.Homeworks[i].ID == id && d.Homeworks[i].AcademicYear == d.ActiveYear() {
				if target == "task" {
					if strings.TrimSpace(d.Homeworks[i].Task) == "" {
						d.Homeworks[i].Task = chunk
					} else {
						d.Homeworks[i].Task = strings.TrimSpace(d.Homeworks[i].Task) + "\n" + chunk
					}
				} else {
					if strings.TrimSpace(d.Homeworks[i].Notes) == "" {
						d.Homeworks[i].Notes = chunk
					} else {
						d.Homeworks[i].Notes = strings.TrimSpace(d.Homeworks[i].Notes) + "\n\n" + chunk
					}
				}
				d.Homeworks[i].UpdatedAt = now.UTC()
				updated = d.Homeworks[i]
				return nil
			}
		}
		statusErr = http.StatusNotFound
		return fmt.Errorf("homework #%d not found", id)
	})
	if err != nil {
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "homework": updated})
}
