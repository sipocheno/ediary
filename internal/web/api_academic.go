package web

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/service"
	"ediary/internal/storage"
)

func (s *Server) handleGetSummary(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	now := s.now()
	tr := i18n.Get(d.Settings.Language)
	sum := storage.BuildConsoleSummaryJSON(d, period, now, includeDrafts, s.cfg.AttendanceWarnThreshold, tr)
	yc := d.EffectiveYearConfig(period)

	pCount := yc.PeriodCount()
	frozen := make([]int, 0, pCount)
	for p := 1; p <= pCount; p++ {
		if d.IsPeriodFrozen(p) {
			frozen = append(frozen, p)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"summary":        sum,
		"thresholds":     yc.Thresholds,
		"period_count":   pCount,
		"frozen_periods": frozen,
		"language":       d.Settings.Language,
		"annual":         d.AnnualMatrix("", includeDrafts),
		"weekly":         d.WeeklyAverages(period, "", 16, includeDrafts),
		"subjects":       d.SubjectsForActiveYear(),
		"years":          d.YearSummaries(includeDrafts),
		"scale_spec":     yc.ScaleSpec(),
	})
}

func (s *Server) handleGetStats(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	now := s.now()
	yc := d.EffectiveYearConfig(period)
	subj := strings.TrimSpace(r.URL.Query().Get("subject"))

	pCount := yc.PeriodCount()
	pB := period
	if pB < 2 || pB > pCount {
		pB = min(pCount, max(2, d.PeriodForDate(d.ActiveYear(), now)))
	}
	pA := max(1, pB-1)

	writeJSON(w, http.StatusOK, map[string]any{
		"stats":      d.SubjectStats(period, subj, includeDrafts, now),
		"weekly":     d.WeeklyAverages(period, subj, 16, includeDrafts),
		"annual":     d.AnnualMatrix(subj, includeDrafts),
		"compare":    d.ComparePeriods(pA, pB, includeDrafts, now),
		"compare_a":  pA,
		"compare_b":  pB,
		"categories": d.CategoryStats(period, subj, includeDrafts),
		"attendance": d.AttendanceAnalyticsWithThreshold(period, s.cfg.AttendanceWarnThreshold),
		"scale":      yc.GradingScale,
		"scale_spec": yc.ScaleSpec(),
		"thresholds": yc.Thresholds,
	})
}

func (s *Server) handleGetGrades(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	q := r.URL.Query().Get("q")
	subj := strings.TrimSpace(r.URL.Query().Get("subject"))

	grades := d.FilterGrades(period, q, domain.SortByDateDesc)
	filtered := make([]domain.Grade, 0, len(grades))
	for _, g := range grades {
		if g.Draft && !includeDrafts {
			continue
		}
		if subj != "" && !strings.EqualFold(g.Subject, subj) {
			continue
		}
		filtered = append(filtered, g)
	}
	remarks := d.FilterRemarks(period, q)
	if subj != "" {
		remFiltered := make([]domain.Remark, 0, len(remarks))
		for _, rm := range remarks {
			if strings.EqualFold(rm.Subject, subj) {
				remFiltered = append(remFiltered, rm)
			}
		}
		remarks = remFiltered
	}

	yc := d.EffectiveYearConfig(period)
	pCount := yc.PeriodCount()
	frozen := make([]int, 0, pCount)
	for p := 1; p <= pCount; p++ {
		if d.IsPeriodFrozen(p) {
			frozen = append(frozen, p)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"grades":         filtered,
		"remarks":        remarks,
		"dropped_ids":    d.DroppedGradeIDs(period, includeDrafts),
		"scale":          yc.GradingScale,
		"frozen_periods": frozen,
	})
}

type gradePayload struct {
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

func (s *Server) parseGradeInput(d *domain.Diary, req gradePayload, now time.Time) (domain.GradeInput, int, error) {
	req.Subject = strings.TrimSpace(req.Subject)
	if req.Subject == "" {
		return domain.GradeInput{}, http.StatusBadRequest, fmt.Errorf("subject is required")
	}
	gradeDate := now
	if ds := strings.TrimSpace(req.Date); ds != "" {
		parsed, err := time.ParseInLocation("2006-01-02", ds, time.Local)
		if err != nil {
			return domain.GradeInput{}, http.StatusBadRequest, fmt.Errorf("date must be YYYY-MM-DD")
		}
		gradeDate = parsed
	}

	yc := d.ActiveYearConfig()
	var val100 int
	if req.Value100 != nil {
		val100 = *req.Value100
	} else {
		v, ok := domain.ParseGradeValue(req.Value, yc.GradingScale)
		if !ok {
			return domain.GradeInput{}, http.StatusBadRequest, fmt.Errorf("invalid grade value %q for scale %s", req.Value, yc.GradingScale)
		}
		val100 = v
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
	return domain.GradeInput{
		Subject:  req.Subject,
		Value100: val100,
		Weight:   weight,
		Period:   req.Period,
		Category: cat,
		Comment:  req.Comment,
		Draft:    req.Draft,
		Date:     gradeDate,
	}, 0, nil
}

func serviceErrHTTPStatus(err error) int {
	switch {
	case errors.Is(err, service.ErrFrozenPeriod):
		return http.StatusConflict
	case errors.Is(err, service.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, service.ErrScaleMismatch), errors.Is(err, service.ErrInvalidInput):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

func (s *Server) handlePostGrade(w http.ResponseWriter, r *http.Request) {
	var req gradePayload
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	now := s.now()
	var created domain.Grade
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: add grade "+strings.TrimSpace(req.Subject), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		in, code, pErr := s.parseGradeInput(d, req, now)
		if pErr != nil {
			statusErr = code
			return pErr
		}
		id, addErr := service.AddGrade(d, in, now)
		if addErr != nil {
			statusErr = serviceErrHTTPStatus(addErr)
			return addErr
		}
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

func (s *Server) handlePutGrade(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid grade id")
		return
	}
	var req gradePayload
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	now := s.now()
	var updated domain.Grade
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: edit grade #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		in, code, pErr := s.parseGradeInput(d, req, now)
		if pErr != nil {
			statusErr = code
			return pErr
		}
		if req.Date == "" {
			in.Date = time.Time{}
		}
		if upErr := service.UpdateGrade(d, id, in, now); upErr != nil {
			statusErr = serviceErrHTTPStatus(upErr)
			return upErr
		}
		updated, _ = d.GetGradeByID(id)
		return nil
	})
	if err != nil {
		if statusErr == 0 {
			statusErr = http.StatusInternalServerError
		}
		writeJSONError(w, statusErr, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteGrade(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid grade id")
		return
	}
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete grade #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if delErr := service.DeleteGrade(d, id, s.now()); delErr != nil {
			statusErr = serviceErrHTTPStatus(delErr)
			return delErr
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
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) handleGradeToReviewCard(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid grade id")
		return
	}
	var req struct {
		Prompt string `json:"prompt"`
		Answer string `json:"answer"`
	}
	_ = decodeJSONBody(r, &req)

	var card domain.ReviewCard
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: review card from grade #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		c, cErr := service.CreateReviewCardFromGrade(d, id, req.Prompt, req.Answer, s.now())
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
	writeJSON(w, http.StatusCreated, card)
}

func (s *Server) handlePostRemark(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Subject string `json:"subject"`
		Period  int    `json:"period"`
		Text    string `json:"text"`
		Date    string `json:"date"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Subject) == "" || strings.TrimSpace(req.Text) == "" {
		writeJSONError(w, http.StatusBadRequest, "subject and text are required")
		return
	}
	now := s.now()
	remDate := now
	if ds := strings.TrimSpace(req.Date); ds != "" {
		parsed, err := time.ParseInLocation("2006-01-02", ds, time.Local)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
			return
		}
		remDate = parsed
	}

	var created domain.Remark
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: add remark "+req.Subject, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		id := d.AddRemark(domain.RemarkInput{
			Subject: req.Subject,
			Period:  req.Period,
			Text:    req.Text,
			Date:    remDate,
		}, now)
		created, _ = d.GetRemarkByID(id)
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleToggleRemark(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid remark id")
		return
	}
	var updated domain.Remark
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: toggle remark #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		found = d.ToggleRemarkResolvedByID(id, s.now())
		if !found {
			return fmt.Errorf("remark #%d not found", id)
		}
		updated, _ = d.GetRemarkByID(id)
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

func (s *Server) handleDeleteRemark(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid remark id")
		return
	}
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete remark #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		found = d.DeleteRemarkByID(id, s.now())
		if !found {
			return fmt.Errorf("remark #%d not found", id)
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

func (s *Server) handleRemarkToReviewCard(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid remark id")
		return
	}
	var req struct {
		Prompt string `json:"prompt"`
		Answer string `json:"answer"`
	}
	_ = decodeJSONBody(r, &req)

	var card domain.ReviewCard
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: review card from remark #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		c, cErr := service.CreateReviewCardFromRemark(d, id, req.Prompt, req.Answer, s.now())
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
	writeJSON(w, http.StatusCreated, card)
}
