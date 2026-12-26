package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/service"
)

// ── Homeworks & Subtasks ─────────────────────────────────────────────────────

func (s *Server) handleGetHomeworks(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	hideDone := r.URL.Query().Get("active") == "1"
	tag := r.URL.Query().Get("tag")
	hws := d.FilterHomeworksByTag(r.URL.Query().Get("q"), tag, hideDone)
	ru := d.Settings.Language != "en"
	type parsedEntry struct {
		domain.HomeworkParseResult
		AssessmentExists bool `json:"assessment_exists,omitzero"`
	}
	parsed := make(map[string]parsedEntry)
	for _, hw := range hws {
		if hw.Done {
			continue
		}
		res := domain.ParseHomeworkText(hw.Task, hw.Subject, hw.DueDate)
		hasSubtasks := len(res.SuggestedSubtasks) >= 2 && len(hw.Subtasks) == 0
		hasAssess := res.DetectedAssessment != nil && !hw.DismissedAssessment
		if !hasSubtasks && !hasAssess {
			continue
		}
		entry := parsedEntry{HomeworkParseResult: res}
		if res.DetectedAssessment != nil {
			kindLabel := domain.ExamKindForAssessment(res.DetectedAssessment.Kind, ru)
			entry.AssessmentExists = d.HasMatchingExam(hw.Subject, hw.DueDate, kindLabel)
			if entry.AssessmentExists && !hasSubtasks {
				continue
			}
		}
		parsed[strconv.Itoa(hw.ID)] = entry
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"homeworks": hws,
		"tags":      d.AllHomeworkTags(),
		"parsed":    parsed,
	})
}

type hwPayload struct {
	Subject    string   `json:"subject"`
	Task       string   `json:"task"`
	DueDate    string   `json:"due_date"`
	Priority   bool     `json:"priority"`
	Recurrence string   `json:"recurrence"`
	EstMinutes int      `json:"est_minutes"`
	Tags       []string `json:"tags"`
	Link       string   `json:"link"`
}

func (s *Server) handlePostHomework(w http.ResponseWriter, r *http.Request) {
	var req hwPayload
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
		due = now.AddDate(0, 0, 1).Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", due); err != nil {
		writeJSONError(w, http.StatusBadRequest, "due_date must be YYYY-MM-DD")
		return
	}

	if link := strings.TrimSpace(req.Link); link != "" {
		u, uErr := url.Parse(link)
		if uErr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			writeJSONError(w, http.StatusBadRequest, "link must be an http:// or https:// URL")
			return
		}
	}

	var created domain.Homework
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: add homework "+req.Subject, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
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
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handlePutHomework(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework id")
		return
	}
	var req hwPayload
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Subject) == "" || strings.TrimSpace(req.Task) == "" {
		writeJSONError(w, http.StatusBadRequest, "subject and task are required")
		return
	}
	if strings.TrimSpace(req.DueDate) != "" {
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(req.DueDate)); err != nil {
			writeJSONError(w, http.StatusBadRequest, "due_date must be YYYY-MM-DD")
			return
		}
	}

	if link := strings.TrimSpace(req.Link); link != "" {
		u, uErr := url.Parse(link)
		if uErr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			writeJSONError(w, http.StatusBadRequest, "link must be an http:// or https:// URL")
			return
		}
	}

	var updated domain.Homework
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: edit homework #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if hw, ok := d.GetHomeworkByID(id); !ok || hw.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("homework #%d not found in active year", id)
		}
		if !d.UpdateHomeworkByID(id, domain.HomeworkInput{
			Subject:    req.Subject,
			Task:       req.Task,
			DueDate:    req.DueDate,
			Priority:   req.Priority,
			Recurrence: req.Recurrence,
			EstMinutes: req.EstMinutes,
			Tags:       req.Tags,
			Link:       req.Link,
		}, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("homework #%d not found", id)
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
	s.notifyChange()
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleToggleHomework(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework id")
		return
	}
	var updated domain.Homework
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: toggle homework #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if hw, ok := d.GetHomeworkByID(id); !ok || hw.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("homework #%d not found in active year", id)
		}
		ok, _, _ := d.ToggleHomeworkByID(id, s.now())
		if !ok {
			statusErr = http.StatusNotFound
			return fmt.Errorf("homework #%d not found", id)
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
	s.notifyChange()
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleClearDoneHomeworks(w http.ResponseWriter, r *http.Request) {
	removed := 0
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: clear completed homework", func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		removed = d.ClearDoneHomeworks(s.now())
		return nil
	})
	if err != nil {
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	if removed > 0 {
		s.notifyChange()
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": removed})
}

func (s *Server) handleDeleteHomework(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework id")
		return
	}
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete homework #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if hw, ok := d.GetHomeworkByID(id); !ok || hw.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("homework #%d not found in active year", id)
		}
		if !d.DeleteHomeworkByID(id, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("homework #%d not found", id)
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

func (s *Server) handlePostSubtask(w http.ResponseWriter, r *http.Request) {
	hwID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || hwID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework id")
		return
	}
	var req struct {
		Title      string `json:"title"`
		DueDate    string `json:"due_date"`
		EstMinutes int    `json:"est_minutes"`
	}
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.Title) == "" {
		writeJSONError(w, http.StatusBadRequest, "subtask title is required")
		return
	}
	var updated domain.Homework
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: add subtask to HW #%d", hwID), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if hw, ok := d.GetHomeworkByID(hwID); !ok || hw.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("homework #%d not found in active year", hwID)
		}
		if _, ok := d.AddSubtaskWithMeta(hwID, req.Title, req.DueDate, req.EstMinutes, s.now()); !ok {
			statusErr = http.StatusNotFound
			return fmt.Errorf("homework #%d not found", hwID)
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
	writeJSON(w, http.StatusCreated, updated)
}

func (s *Server) handleToggleSubtask(w http.ResponseWriter, r *http.Request) {
	hwID, err1 := strconv.Atoi(r.PathValue("id"))
	subID, err2 := strconv.Atoi(r.PathValue("sid"))
	if err1 != nil || err2 != nil || hwID <= 0 || subID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework or subtask id")
		return
	}
	var updated domain.Homework
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: toggle subtask #%d/%d", hwID, subID), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if hw, ok := d.GetHomeworkByID(hwID); !ok || hw.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("homework #%d not found in active year", hwID)
		}
		if !d.ToggleSubtask(hwID, subID, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("subtask not found")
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

func (s *Server) handleDeleteSubtask(w http.ResponseWriter, r *http.Request) {
	hwID, err1 := strconv.Atoi(r.PathValue("id"))
	subID, err2 := strconv.Atoi(r.PathValue("sid"))
	if err1 != nil || err2 != nil || hwID <= 0 || subID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework or subtask id")
		return
	}
	var updated domain.Homework
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete subtask #%d/%d", hwID, subID), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if hw, ok := d.GetHomeworkByID(hwID); !ok || hw.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("homework #%d not found in active year", hwID)
		}
		if !d.DeleteSubtask(hwID, subID, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("subtask not found")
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

// ── Exams & Exam Prep Tracks ─────────────────────────────────────────────────

func (s *Server) handleGetExams(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	hidePast := r.URL.Query().Get("upcoming") == "1"
	q := r.URL.Query().Get("q")
	writeJSON(w, http.StatusOK, map[string]any{
		"exams":       d.FilterExams(q, hidePast, s.now()),
		"prep_tracks": d.FilterExamPrepTracks(q),
	})
}

type examPayload struct {
	Subject string `json:"subject"`
	Title   string `json:"title"`
	Kind    string `json:"kind"`
	Date    string `json:"date"`
	Room    string `json:"room"`
	Notes   string `json:"notes"`
}

func (s *Server) handlePostExam(w http.ResponseWriter, r *http.Request) {
	var req examPayload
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
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: add exam "+req.Subject, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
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
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handlePutExam(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid exam id")
		return
	}
	var req examPayload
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
	var updated domain.Exam
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: edit exam #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if ex, ok := d.GetExamByID(id); !ok || ex.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("exam #%d not found in active year", id)
		}
		if !d.UpdateExamByID(id, domain.ExamInput{
			Subject: req.Subject,
			Title:   req.Title,
			Kind:    req.Kind,
			Date:    req.Date,
			Room:    req.Room,
			Notes:   req.Notes,
		}, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("exam #%d not found", id)
		}
		updated, _ = d.GetExamByID(id)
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

func (s *Server) handleToggleExam(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid exam id")
		return
	}
	var updated domain.Exam
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: toggle exam #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if ex, ok := d.GetExamByID(id); !ok || ex.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("exam #%d not found in active year", id)
		}
		if !d.ToggleExamPreparedByID(id, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("exam #%d not found", id)
		}
		updated, _ = d.GetExamByID(id)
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

func (s *Server) handleDeleteExam(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid exam id")
		return
	}
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete exam #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if ex, ok := d.GetExamByID(id); !ok || ex.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("exam #%d not found in active year", id)
		}
		if !d.DeleteExamByID(id, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("exam #%d not found", id)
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

type prepTrackPayload struct {
	Subject     string `json:"subject"`
	Title       string `json:"title"`
	ExamType    string `json:"exam_type"`
	TargetScore int    `json:"target_score"`
	MaxScore    int    `json:"max_score"`
	ExamDate    string `json:"exam_date"`
}

func (s *Server) handlePostPrepTrack(w http.ResponseWriter, r *http.Request) {
	var req prepTrackPayload
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Subject) == "" {
		writeJSONError(w, http.StatusBadRequest, "subject is required")
		return
	}
	if strings.TrimSpace(req.ExamDate) != "" {
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(req.ExamDate)); err != nil {
			writeJSONError(w, http.StatusBadRequest, "exam_date must be YYYY-MM-DD")
			return
		}
	}
	var created domain.ExamPrepTrack
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: add exam prep "+req.Subject, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		id := d.AddExamPrepTrack(domain.ExamPrepTrackInput{
			Subject:     req.Subject,
			Title:       req.Title,
			ExamType:    req.ExamType,
			TargetScore: req.TargetScore,
			MaxScore:    req.MaxScore,
			ExamDate:    req.ExamDate,
		}, s.now())
		created, _ = d.GetExamPrepTrackByID(id)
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

func (s *Server) handlePutPrepTrack(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid prep track id")
		return
	}
	var req prepTrackPayload
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Subject) == "" {
		writeJSONError(w, http.StatusBadRequest, "subject is required")
		return
	}
	if strings.TrimSpace(req.ExamDate) != "" {
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(req.ExamDate)); err != nil {
			writeJSONError(w, http.StatusBadRequest, "exam_date must be YYYY-MM-DD")
			return
		}
	}
	var updated domain.ExamPrepTrack
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: edit prep track #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if tr, ok := d.GetExamPrepTrackByID(id); !ok || tr.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("prep track #%d not found in active year", id)
		}
		if !d.UpdateExamPrepTrackByID(id, domain.ExamPrepTrackInput{
			Subject:     req.Subject,
			Title:       req.Title,
			ExamType:    req.ExamType,
			TargetScore: req.TargetScore,
			MaxScore:    req.MaxScore,
			ExamDate:    req.ExamDate,
		}, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("prep track #%d not found", id)
		}
		updated, _ = d.GetExamPrepTrackByID(id)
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

func (s *Server) handleDeletePrepTrack(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid prep track id")
		return
	}
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete prep track #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if tr, ok := d.GetExamPrepTrackByID(id); !ok || tr.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("prep track #%d not found in active year", id)
		}
		if !d.DeleteExamPrepTrackByID(id, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("prep track #%d not found", id)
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

func (s *Server) handlePostPrepTopic(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid prep track id")
		return
	}
	var req struct {
		Title string `json:"title"`
	}
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.Title) == "" {
		writeJSONError(w, http.StatusBadRequest, "topic title is required")
		return
	}
	var updated domain.ExamPrepTrack
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: add topic to track #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if tr, ok := d.GetExamPrepTrackByID(id); !ok || tr.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("prep track #%d not found in active year", id)
		}
		if _, ok := d.AddExamTopic(id, req.Title, s.now()); !ok {
			statusErr = http.StatusNotFound
			return fmt.Errorf("prep track #%d not found", id)
		}
		updated, _ = d.GetExamPrepTrackByID(id)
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
	writeJSON(w, http.StatusCreated, updated)
}

func (s *Server) handlePutPrepTopic(w http.ResponseWriter, r *http.Request) {
	id, err1 := strconv.Atoi(r.PathValue("id"))
	tid, err2 := strconv.Atoi(r.PathValue("tid"))
	if err1 != nil || err2 != nil || id <= 0 || tid <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid track or topic id")
		return
	}
	var req struct {
		Title string `json:"title"`
	}
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.Title) == "" {
		writeJSONError(w, http.StatusBadRequest, "topic title is required")
		return
	}
	var updated domain.ExamPrepTrack
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: edit topic #%d/%d", id, tid), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if tr, ok := d.GetExamPrepTrackByID(id); !ok || tr.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("prep track #%d not found in active year", id)
		}
		if !d.UpdateExamTopicTitle(id, tid, req.Title, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("topic not found")
		}
		updated, _ = d.GetExamPrepTrackByID(id)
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

func (s *Server) handleCyclePrepTopic(w http.ResponseWriter, r *http.Request) {
	id, err1 := strconv.Atoi(r.PathValue("id"))
	tid, err2 := strconv.Atoi(r.PathValue("tid"))
	if err1 != nil || err2 != nil || id <= 0 || tid <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid track or topic id")
		return
	}
	var updated domain.ExamPrepTrack
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: cycle topic #%d/%d", id, tid), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if tr, ok := d.GetExamPrepTrackByID(id); !ok || tr.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("prep track #%d not found in active year", id)
		}
		if _, ok := d.CycleExamTopicStatus(id, tid, s.now()); !ok {
			statusErr = http.StatusNotFound
			return fmt.Errorf("topic not found")
		}
		updated, _ = d.GetExamPrepTrackByID(id)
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

func (s *Server) handleDeletePrepTopic(w http.ResponseWriter, r *http.Request) {
	id, err1 := strconv.Atoi(r.PathValue("id"))
	tid, err2 := strconv.Atoi(r.PathValue("tid"))
	if err1 != nil || err2 != nil || id <= 0 || tid <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid track or topic id")
		return
	}
	var updated domain.ExamPrepTrack
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete topic #%d/%d", id, tid), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if tr, ok := d.GetExamPrepTrackByID(id); !ok || tr.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("prep track #%d not found in active year", id)
		}
		if !d.DeleteExamTopic(id, tid, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("topic not found")
		}
		updated, _ = d.GetExamPrepTrackByID(id)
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

type mockPayload struct {
	Date        string `json:"date"`
	RawScore    int    `json:"raw_score"`
	ScaledScore int    `json:"scaled_score"`
	DurationMin int    `json:"duration_min"`
	Notes       string `json:"notes"`
}

func (s *Server) handlePostPrepMock(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid prep track id")
		return
	}
	var req mockPayload
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Date) != "" {
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(req.Date)); err != nil {
			writeJSONError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
			return
		}
	}
	var updated domain.ExamPrepTrack
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: log mock on track #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if tr, ok := d.GetExamPrepTrackByID(id); !ok || tr.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("prep track #%d not found in active year", id)
		}
		if _, ok := d.AddMockAttempt(id, domain.MockAttemptInput{
			Date:        req.Date,
			RawScore:    req.RawScore,
			ScaledScore: req.ScaledScore,
			DurationMin: req.DurationMin,
			Notes:       req.Notes,
		}, s.now()); !ok {
			statusErr = http.StatusNotFound
			return fmt.Errorf("prep track #%d not found", id)
		}
		updated, _ = d.GetExamPrepTrackByID(id)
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
	writeJSON(w, http.StatusCreated, updated)
}

func (s *Server) handlePutPrepMock(w http.ResponseWriter, r *http.Request) {
	id, err1 := strconv.Atoi(r.PathValue("id"))
	mid, err2 := strconv.Atoi(r.PathValue("mid"))
	if err1 != nil || err2 != nil || id <= 0 || mid <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid track or mock id")
		return
	}
	var req mockPayload
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Date) != "" {
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(req.Date)); err != nil {
			writeJSONError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
			return
		}
	}
	var updated domain.ExamPrepTrack
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: edit mock #%d/%d", id, mid), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if tr, ok := d.GetExamPrepTrackByID(id); !ok || tr.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("prep track #%d not found in active year", id)
		}
		if !d.UpdateMockAttempt(id, mid, domain.MockAttemptInput{
			Date:        req.Date,
			RawScore:    req.RawScore,
			ScaledScore: req.ScaledScore,
			DurationMin: req.DurationMin,
			Notes:       req.Notes,
		}, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("mock attempt not found")
		}
		updated, _ = d.GetExamPrepTrackByID(id)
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

func (s *Server) handleDeletePrepMock(w http.ResponseWriter, r *http.Request) {
	id, err1 := strconv.Atoi(r.PathValue("id"))
	mid, err2 := strconv.Atoi(r.PathValue("mid"))
	if err1 != nil || err2 != nil || id <= 0 || mid <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid track or mock id")
		return
	}
	var updated domain.ExamPrepTrack
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete mock #%d/%d", id, mid), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if tr, ok := d.GetExamPrepTrackByID(id); !ok || tr.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("prep track #%d not found in active year", id)
		}
		if !d.DeleteMockAttempt(id, mid, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("mock attempt not found")
		}
		updated, _ = d.GetExamPrepTrackByID(id)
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

func (s *Server) handleMockToReviewCard(w http.ResponseWriter, r *http.Request) {
	id, err1 := strconv.Atoi(r.PathValue("id"))
	mid, err2 := strconv.Atoi(r.PathValue("mid"))
	if err1 != nil || err2 != nil || id <= 0 || mid <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid track or mock id")
		return
	}
	var req struct {
		Prompt string `json:"prompt"`
		Answer string `json:"answer"`
	}
	_ = decodeJSONBody(r, &req)

	var card domain.ReviewCard
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: review card from mock #%d/%d", id, mid), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if tr, ok := d.GetExamPrepTrackByID(id); !ok || tr.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("prep track #%d not found in active year", id)
		}
		c, cErr := service.CreateReviewCardFromMock(d, id, mid, req.Prompt, req.Answer, s.now())
		if cErr != nil {
			statusErr = serviceErrHTTPStatus(cErr)
			return cErr
		}
		card = c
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
	writeJSON(w, http.StatusCreated, card)
}

func (s *Server) handlePostMockRun(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid prep track id")
		return
	}
	var req service.CompleteMockRunRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	req.TrackID = id
	now := s.now()
	var (
		res       service.CompleteMockRunResult
		statusErr int
	)
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: complete mock run on track #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		out, cErr := service.CompleteMockRun(d, req, now)
		if cErr != nil {
			statusErr = serviceErrHTTPStatus(cErr)
			return cErr
		}
		res = out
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
	writeJSON(w, http.StatusCreated, res)
}

// ── Schedule & Single-Date Overrides ─────────────────────────────────────────

func (s *Server) handleGetSchedule(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	parity := domain.WeekAll
	if pStr := strings.TrimSpace(r.URL.Query().Get("parity")); pStr != "" {
		if p, pErr := strconv.Atoi(pStr); pErr == nil {
			parity = domain.NormalizeWeekParity(p)
		}
	}
	byDay := make([][]domain.Lesson, domain.WeekdayCount)
	allByDay := make([][]domain.Lesson, domain.WeekdayCount)
	for day := range domain.WeekdayCount {
		byDay[day] = d.LessonsForDay(day, parity)
		allByDay[day] = d.LessonsForDay(day, domain.WeekAll)
	}
	now := s.now()
	todayIdx := int(now.Weekday()) - 1
	if todayIdx < 0 || todayIdx >= domain.WeekdayCount {
		todayIdx = -1
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"days":        byDay,
		"all_days":    allByDay,
		"today":       d.EffectiveLessonsForDate(now),
		"today_idx":   todayIdx,
		"live_lesson": d.LiveLessonStatus(now),
		"bells":       d.ActiveBells(),
		"conflicts":   d.ScheduleConflicts(),
		"holidays":    d.HolidaysForYear(d.ActiveYear()),
		"overrides":   d.OverridesForActiveYear(),
		"week_parity": domain.CurrentWeekParity(now),
	})
}

type lessonPayload struct {
	Day        int    `json:"day"`
	StartTime  string `json:"start_time"`
	Subject    string `json:"subject"`
	Room       string `json:"room"`
	WeekParity int    `json:"week_parity"`
}

func (s *Server) handlePostLesson(w http.ResponseWriter, r *http.Request) {
	var req lessonPayload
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
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: add lesson "+req.Subject, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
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
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handlePutLesson(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid lesson id")
		return
	}
	var req lessonPayload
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
	var updated domain.Lesson
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: edit lesson #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if l, ok := d.GetLessonByID(id); !ok || l.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("lesson #%d not found in active year", id)
		}
		if !d.UpdateLessonByID(id, domain.LessonInput{
			Day:        req.Day,
			StartTime:  req.StartTime,
			Subject:    req.Subject,
			Room:       req.Room,
			WeekParity: req.WeekParity,
		}, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("lesson #%d not found", id)
		}
		updated, _ = d.GetLessonByID(id)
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

func (s *Server) handleDeleteLesson(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid lesson id")
		return
	}
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete lesson #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if l, ok := d.GetLessonByID(id); !ok || l.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("lesson #%d not found in active year", id)
		}
		if !d.DeleteLessonByID(id, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("lesson #%d not found", id)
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

func (s *Server) handlePostOverride(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Date      string `json:"date"`
		LessonID  int    `json:"lesson_id"`
		Canceled  bool   `json:"canceled"`
		StartTime string `json:"start_time"`
		Subject   string `json:"subject"`
		Room      string `json:"room"`
		Notes     string `json:"notes"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if _, err := time.Parse("2006-01-02", strings.TrimSpace(req.Date)); err != nil {
		writeJSONError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
		return
	}
	var createdID int
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: schedule override "+req.Date, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if req.LessonID > 0 {
			if l, ok := d.GetLessonByID(req.LessonID); !ok || l.AcademicYear != d.ActiveYear() {
				statusErr = http.StatusNotFound
				return fmt.Errorf("lesson #%d not found", req.LessonID)
			}
		}
		createdID = d.AddScheduleOverride(domain.ScheduleOverrideInput{
			Date:      req.Date,
			LessonID:  req.LessonID,
			Canceled:  req.Canceled,
			StartTime: req.StartTime,
			Subject:   req.Subject,
			Room:      req.Room,
			Notes:     req.Notes,
		}, s.now())
		if createdID == 0 {
			statusErr = http.StatusBadRequest
			return fmt.Errorf("invalid schedule override parameters")
		}
		return nil
	})
	if err != nil {
		if statusErr == 0 {
			statusErr = http.StatusBadRequest
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusCreated, map[string]any{"id": createdID})
}

func (s *Server) handleDeleteOverride(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid override id")
		return
	}
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete override #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		foundOv := false
		for _, ov := range d.ScheduleOverrides {
			if ov.ID == id && ov.AcademicYear == d.ActiveYear() {
				foundOv = true
				break
			}
		}
		if !foundOv {
			statusErr = http.StatusNotFound
			return fmt.Errorf("override #%d not found in active year", id)
		}
		if !d.DeleteScheduleOverrideByID(id, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("override #%d not found", id)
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
