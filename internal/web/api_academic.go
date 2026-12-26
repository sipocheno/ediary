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
	cfg := s.currentConfig()
	sum := storage.BuildConsoleSummaryJSON(d, period, now, includeDrafts, cfg.AttendanceWarnThreshold, tr)
	dash := d.DashboardWithWarnThreshold(period, now, includeDrafts, cfg.AttendanceWarnThreshold)
	yc := d.EffectiveYearConfig(period)

	pCount := yc.PeriodCount()
	frozen := make([]int, 0, pCount)
	for p := 1; p <= pCount; p++ {
		if d.IsPeriodFrozen(p) {
			frozen = append(frozen, p)
		}
	}

	dailyGoal, weeklyGoal := s.effectiveFocusGoals(d)
	health := d.ComputeAcademicHealth(period, includeDrafts, dailyGoal, weeklyGoal, cfg.AttendanceWarnThreshold, now)
	writeJSON(w, http.StatusOK, map[string]any{
		"summary":          sum,
		"goal_progress":    d.ComputeFocusGoalProgress(now, dailyGoal, weeklyGoal),
		"health":           health,
		"buckets":          dash.Buckets,
		"risk_subjects":    dash.RiskSubjects,
		"thresholds":       yc.Thresholds,
		"period_count":     pCount,
		"frozen_periods":   frozen,
		"language":         d.Settings.Language,
		"grading_scale":    yc.GradingScale,
		"period_mode":      yc.PeriodMode,
		"daily_goal_min":   dailyGoal,
		"weekly_goal_min":  weeklyGoal,
		"operational_year": d.OperationalYear(),
		"is_archive_year":  !d.IsOperationalYear(),
		"annual":           d.AnnualMatrix("", includeDrafts),
		"weekly":           d.WeeklyAverages(period, "", 16, includeDrafts),
		"weekly_review":    d.WeeklyReview(now, period, includeDrafts),
		"subjects":         d.SubjectsForActiveYear(),
		"years":            d.YearSummaries(includeDrafts),
		"scale_spec":       yc.ScaleSpec(),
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
	cmpMode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("compare_mode")))
	if cmpMode != "years" {
		cmpMode = "periods"
	}

	var (
		cmpRows []domain.PeriodDeltaRow
		cmpLblA string
		cmpLblB string
		scaleA  = yc.GradingScale
		scaleB  = yc.GradingScale
	)
	if cmpMode == "years" {
		yA := strings.TrimSpace(r.URL.Query().Get("year_a"))
		yB := strings.TrimSpace(r.URL.Query().Get("year_b"))
		if (yA == "" || yB == "") && len(d.Years) >= 2 {
			yA = d.Years[len(d.Years)-2].Year
			yB = d.Years[len(d.Years)-1].Year
		}
		if yA != "" && yB != "" {
			cmpLblA, cmpLblB = yA, yB
			scaleA = d.YearConfigFor(yA).GradingScale
			scaleB = d.YearConfigFor(yB).GradingScale
			cmpRows = d.CompareYears(yA, yB, includeDrafts, now)
		}
	} else {
		pA, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("compare_a")))
		pB, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("compare_b")))
		if pA < 1 || pA > pCount || pB < 1 || pB > pCount || pA == pB {
			pB = period
			if pB < 2 || pB > pCount {
				pB = min(pCount, max(2, d.PeriodForDate(d.ActiveYear(), now)))
			}
			pA = max(1, pB-1)
		}
		cmpLblA = fmt.Sprintf("P%d", pA)
		cmpLblB = fmt.Sprintf("P%d", pB)
		cmpRows = d.ComparePeriods(pA, pB, includeDrafts, now)
	}

	frozen := make([]int, 0, pCount)
	for p := 1; p <= pCount; p++ {
		if d.IsPeriodFrozen(p) {
			frozen = append(frozen, p)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"stats":          d.SubjectStats(period, subj, includeDrafts, now),
		"weekly":         d.WeeklyAverages(period, subj, 16, includeDrafts),
		"annual":         d.AnnualMatrix(subj, includeDrafts),
		"compare":        cmpRows,
		"compare_mode":   cmpMode,
		"compare_a":      cmpLblA,
		"compare_b":      cmpLblB,
		"scale_a":        scaleA,
		"scale_b":        scaleB,
		"categories":     d.CategoryStats(period, subj, includeDrafts),
		"attendance":     d.AttendanceAnalyticsWithThreshold(period, s.currentConfig().AttendanceWarnThreshold),
		"scale":          yc.GradingScale,
		"scale_spec":     yc.ScaleSpec(),
		"thresholds":     yc.Thresholds,
		"period_count":   pCount,
		"frozen_periods": frozen,
		"years":          d.YearSummaries(includeDrafts),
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
	Subject  string   `json:"subject"`
	Value    string   `json:"value"`
	Value100 *int     `json:"value_100"`
	Weight   *float64 `json:"weight"`
	Period   int      `json:"period"`
	Category string   `json:"category"`
	Comment  string   `json:"comment"`
	Draft    bool     `json:"draft"`
	Date     string   `json:"date"`
}

func (s *Server) parseGradeInput(d *domain.Diary, req gradePayload, now time.Time) (domain.GradeInput, int, error) {
	req.Subject = strings.TrimSpace(req.Subject)
	if req.Subject == "" {
		return domain.GradeInput{}, http.StatusBadRequest, fmt.Errorf("subject is required")
	}
	gradeDate := now
	if ds := strings.TrimSpace(req.Date); ds != "" {
		parsed, err := time.ParseInLocation("2006-01-02", ds, now.Location())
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
	weight := 1.0
	if req.Weight != nil && *req.Weight != 0 {
		if *req.Weight < domain.MinWeight || *req.Weight > domain.MaxWeight {
			return domain.GradeInput{}, http.StatusBadRequest, fmt.Errorf("weight must be between %.1f and %.1f", domain.MinWeight, domain.MaxWeight)
		}
		weight = domain.NormalizeWeight(*req.Weight)
	} else if defW := s.currentConfig().DefaultWeightForCategory(cat); defW > 0 {
		weight = defW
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
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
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
	s.notifyChange()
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
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if g, ok := d.GetGradeByID(id); !ok || g.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("grade #%d not found in active year", id)
		}
		in, code, pErr := s.parseGradeInput(d, req, now)
		if pErr != nil {
			statusErr = code
			return pErr
		}
		if strings.TrimSpace(req.Date) == "" {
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
	s.notifyChange()
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleBulkGrades(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action       string `json:"action"` // toggle_draft, move_period, delete
		GradeIDs     []int  `json:"grade_ids"`
		TargetPeriod int    `json:"target_period"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if len(req.GradeIDs) == 0 {
		writeJSONError(w, http.StatusBadRequest, "grade_ids must not be empty")
		return
	}
	now := s.now()
	affected := 0
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: bulk "+action+" grades", func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		activeYear := d.ActiveYear()
		validIDs := make([]int, 0, len(req.GradeIDs))
		for _, id := range req.GradeIDs {
			if g, ok := d.GetGradeByID(id); ok && g.AcademicYear == activeYear {
				validIDs = append(validIDs, id)
			}
		}
		if len(validIDs) == 0 {
			statusErr = http.StatusNotFound
			return fmt.Errorf("no matching grades in active year")
		}
		var opErr error
		switch action {
		case "toggle_draft":
			affected, opErr = service.ToggleDraftBulk(d, validIDs, now)
		case "move_period":
			affected, opErr = service.MoveGradesToPeriod(d, validIDs, nil, req.TargetPeriod, now)
		case "delete":
			affected, opErr = service.DeleteGradesBulk(d, validIDs, nil, now)
		default:
			statusErr = http.StatusBadRequest
			return fmt.Errorf("unknown bulk action %q", req.Action)
		}
		if opErr != nil {
			statusErr = serviceErrHTTPStatus(opErr)
			return opErr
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
	if affected > 0 {
		s.notifyChange()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "affected": affected})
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
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if g, ok := d.GetGradeByID(id); !ok || g.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("grade #%d not found in active year", id)
		}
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
	s.notifyChange()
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
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if g, ok := d.GetGradeByID(id); !ok || g.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("grade #%d not found in active year", id)
		}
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
	s.notifyChange()
	writeJSON(w, http.StatusCreated, card)
}

func (s *Server) handlePostRemark(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Subject string `json:"subject"`
		Period  int    `json:"period"`
		Text    string `json:"text"`
		Topic   string `json:"topic"`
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
		parsed, err := time.ParseInLocation("2006-01-02", ds, now.Location())
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
			return
		}
		remDate = parsed
	}

	var created domain.Remark
	var statusErr int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Web: add remark "+req.Subject, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		id := d.AddRemark(domain.RemarkInput{
			Subject: req.Subject,
			Period:  req.Period,
			Text:    req.Text,
			Topic:   req.Topic,
			Date:    remDate,
		}, now)
		created, _ = d.GetRemarkByID(id)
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

func (s *Server) handleToggleRemark(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid remark id")
		return
	}
	var updated domain.Remark
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: toggle remark #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if rm, ok := d.GetRemarkByID(id); !ok || rm.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("remark #%d not found in active year", id)
		}
		if !d.ToggleRemarkResolvedByID(id, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("remark #%d not found", id)
		}
		updated, _ = d.GetRemarkByID(id)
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

func (s *Server) handleDeleteRemark(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid remark id")
		return
	}
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: delete remark #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if rm, ok := d.GetRemarkByID(id); !ok || rm.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("remark #%d not found in active year", id)
		}
		if !d.DeleteRemarkByID(id, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("remark #%d not found", id)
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
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if rm, ok := d.GetRemarkByID(id); !ok || rm.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("remark #%d not found in active year", id)
		}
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
	s.notifyChange()
	writeJSON(w, http.StatusCreated, card)
}

func (s *Server) handlePutSubject(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid subject id")
		return
	}
	var req struct {
		Teacher         string             `json:"teacher"`
		Credits         float64            `json:"credits"`
		TargetGrade     string             `json:"target_grade"`
		TargetGrade100  *int               `json:"target_grade_100"`
		SyllabusMode    string             `json:"syllabus_mode"`
		CategoryWeights map[string]float64 `json:"category_weights"`
		DropLowest      int                `json:"drop_lowest"`
		Notes           string             `json:"notes"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if req.DropLowest < 0 || req.DropLowest > 10 {
		writeJSONError(w, http.StatusBadRequest, "drop_lowest must be between 0 and 10")
		return
	}
	if req.Credits != 0 && (req.Credits < domain.MinCredits || req.Credits > domain.MaxCredits) {
		writeJSONError(w, http.StatusBadRequest, "credits must be 0 or between 0.5 and 30.0")
		return
	}

	var updated domain.Subject
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: edit subject #%d", id), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		existing, ok := d.GetSubjectByID(id)
		if !ok || existing.AcademicYear != d.ActiveYear() {
			statusErr = http.StatusNotFound
			return fmt.Errorf("subject #%d not found", id)
		}
		yc := d.ActiveYearConfig()
		target100 := 0
		if req.TargetGrade100 != nil {
			target100 = *req.TargetGrade100
		} else if strings.TrimSpace(req.TargetGrade) != "" {
			v, okV := domain.ParseGradeValue(req.TargetGrade, yc.GradingScale)
			if !okV {
				statusErr = http.StatusBadRequest
				return fmt.Errorf("invalid target_grade %q for scale %s", req.TargetGrade, yc.GradingScale)
			}
			target100 = v
		}

		sub, okUp := d.UpsertSubjectMeta(domain.SubjectMetaInput{
			AcademicYear:    existing.AcademicYear,
			Name:            existing.Name,
			Teacher:         req.Teacher,
			Credits:         req.Credits,
			TargetGrade100:  target100,
			SyllabusMode:    req.SyllabusMode,
			CategoryWeights: req.CategoryWeights,
			DropLowest:      req.DropLowest,
			Notes:           req.Notes,
		}, s.now())
		if !okUp {
			statusErr = http.StatusInternalServerError
			return fmt.Errorf("failed to update subject #%d", id)
		}
		updated = sub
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

func (s *Server) handleFreezePeriod(w http.ResponseWriter, r *http.Request) {
	period, err := strconv.Atoi(r.PathValue("period"))
	if err != nil || period <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid period")
		return
	}
	var snap domain.PeriodSnapshot
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: freeze P%d", period), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		var ok bool
		snap, ok = d.FreezePeriod(period, s.now())
		if !ok {
			statusErr = http.StatusBadRequest
			return fmt.Errorf("cannot freeze period %d (no official grades or invalid period)", period)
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
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleUnfreezePeriod(w http.ResponseWriter, r *http.Request) {
	period, err := strconv.Atoi(r.PathValue("period"))
	if err != nil || period <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid period")
		return
	}
	var statusErr int
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Web: unfreeze P%d", period), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			statusErr = http.StatusConflict
			return wErr
		}
		if !d.UnfreezePeriod(period, s.now()) {
			statusErr = http.StatusNotFound
			return fmt.Errorf("period %d is not frozen", period)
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
	writeJSON(w, http.StatusOK, map[string]any{"unfrozen": period})
}
