package mcp

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/service"
	"ediary/internal/storage"
)

var readOnlyAnn = ToolAnnotations{
	ReadOnlyHint:    true,
	DestructiveHint: false,
	OpenWorldHint:   false,
}

func (s *Server) registerReadTools() {
	s.registerTool(Tool{
		Name:        "get_summary",
		Description: "Get academic diary summary for the active year: overall average, credit GPA, active/overdue homework, SM-2 due reviews, focus progress and goals.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"period":         map[string]any{"type": "integer", "description": "Optional period filter (0 = all, 1..4)."},
				"include_drafts": map[string]any{"type": "boolean", "description": "Include draft/forecast grades."},
			},
			"additionalProperties": false,
		},
		Annotations: readOnlyAnn,
	}, s.toolGetSummary)

	s.registerTool(Tool{
		Name:        "get_health_and_insights",
		Description: "Compute AcademicHealthReport (0-100 score, A-D grade, 5-component breakdown), subject forecasts, and StudyInsights.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"period":         map[string]any{"type": "integer", "description": "Optional period filter (0 = all, 1..4)."},
				"include_drafts": map[string]any{"type": "boolean", "description": "Include draft/forecast grades."},
			},
			"additionalProperties": false,
		},
		Annotations: readOnlyAnn,
	}, s.toolGetHealthAndInsights)

	s.registerTool(Tool{
		Name:        "list_grades",
		Description: "List weighted grades and/or teacher remarks (!) for the active academic year.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"subject":        map[string]any{"type": "string", "description": "Optional subject filter."},
				"period":         map[string]any{"type": "integer", "description": "Optional period filter (0 = all, 1..4)."},
				"include_drafts": map[string]any{"type": "boolean", "description": "Include draft/forecast grades."},
				"remarks_only":   map[string]any{"type": "boolean", "description": "Return only teacher remarks (!)."},
			},
			"additionalProperties": false,
		},
		Annotations: readOnlyAnn,
	}, s.toolListGrades)

	s.registerTool(Tool{
		Name:        "list_homeworks",
		Description: "List homework assignments filtered by status (active, done, overdue, all), subject, or tag.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"status":  map[string]any{"type": "string", "enum": []string{"active", "done", "overdue", "all"}, "description": "Filter status (default: active)."},
				"subject": map[string]any{"type": "string", "description": "Optional subject filter."},
				"tag":     map[string]any{"type": "string", "description": "Optional tag filter (with or without #)."},
			},
			"additionalProperties": false,
		},
		Annotations: readOnlyAnn,
	}, s.toolListHomeworks)

	s.registerTool(Tool{
		Name:        "list_exams",
		Description: "List upcoming tests/exams and optionally ExamPrepTrack topic matrices and mock exam logs.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"upcoming_days":  map[string]any{"type": "integer", "description": "Optional horizon in days (0 = all upcoming/active)."},
				"include_tracks": map[string]any{"type": "boolean", "description": "Include ExamPrepTrack matrices and mock attempts (default: true)."},
			},
			"additionalProperties": false,
		},
		Annotations: readOnlyAnn,
	}, s.toolListExams)

	s.registerTool(Tool{
		Name:        "get_schedule",
		Description: "Get effective class schedule for a calendar date (YYYY-MM-DD), honoring bell slots, week parity, overrides, and holidays.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"date": map[string]any{"type": "string", "description": "Calendar date YYYY-MM-DD (default: today)."},
			},
			"additionalProperties": false,
		},
		Annotations: readOnlyAnn,
	}, s.toolGetSchedule)

	s.registerTool(Tool{
		Name:        "get_week_plan",
		Description: "Generate the adaptive multi-day WeekStudyPlan balancing post-class free windows, deadlines, exam prep errors, and SM-2 reviews.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"days":         map[string]any{"type": "integer", "description": "Plan horizon in days (1-14, default 7)."},
				"budget_min":   map[string]any{"type": "integer", "description": "Daily study budget in minutes (0 = auto)."},
				"respect_rest": map[string]any{"type": "boolean", "description": "Skip rest weekdays (default: true)."},
				"format":       map[string]any{"type": "string", "enum": []string{"json", "markdown"}, "description": "Output format (default: json)."},
			},
			"additionalProperties": false,
		},
		Annotations: readOnlyAnn,
	}, s.toolGetWeekPlan)

	s.registerTool(Tool{
		Name:        "calc_what_if",
		Description: "Simulate hypothetical future grades and compute exact safety margins using Value100 math without modifying the database.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"subject": map[string]any{"type": "string", "description": "Target subject name."},
				"period":  map[string]any{"type": "integer", "description": "Optional period (0 = all, 1..4)."},
				"hypothetical_grades": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string"},
					"description": "Hypothetical grade strings (e.g. [\"5\", \"4.5\", \"A-\"]).",
				},
				"weight":         map[string]any{"type": "number", "description": "Weight for hypothetical grades (default 1.0)."},
				"include_drafts": map[string]any{"type": "boolean", "description": "Include existing draft grades."},
			},
			"required":             []string{"subject"},
			"additionalProperties": false,
		},
		Annotations: readOnlyAnn,
	}, s.toolCalcWhatIf)

	s.registerTool(Tool{
		Name:        "list_review_cards",
		Description: "List SM-2 spaced repetition flashcards (supports Cloze cards, decks, tags, lapses).",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"due_only": map[string]any{"type": "boolean", "description": "Return only cards due today or overdue."},
				"subject":  map[string]any{"type": "string", "description": "Optional subject filter."},
				"limit":    map[string]any{"type": "integer", "description": "Maximum number of cards to return (default: 50)."},
			},
			"additionalProperties": false,
		},
		Annotations: readOnlyAnn,
	}, s.toolListReviewCards)

	s.registerTool(Tool{
		Name:        "search_diary",
		Description: "Full-text search across all entities in the active academic year (grades, remarks, HW, exams, lessons, holidays, sessions, prep tracks, cards).",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string", "description": "Search query string."},
				"limit": map[string]any{"type": "integer", "description": "Maximum hits to return (default: 25)."},
			},
			"required":             []string{"query"},
			"additionalProperties": false,
		},
		Annotations: readOnlyAnn,
	}, s.toolSearchDiary)

	s.registerTool(Tool{
		Name:        "get_workload_forecast",
		Description: "Build a 30- or 60-day forward-looking study workload heatmap with peak crunch weeks and early-start tips (honors holidays, rest days, and milestone subtasks).",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"days": map[string]any{"type": "integer", "enum": []int{30, 60}, "description": "Forecast horizon in days (30 or 60, default: 30)."},
			},
			"additionalProperties": false,
		},
		Annotations: readOnlyAnn,
	}, s.toolGetWorkloadForecast)

	s.registerTool(Tool{
		Name:        "list_reading",
		Description: "List Reading Pacer items (books, courses, PDFs, notes) with computed daily pace (units/day, minutes/day, holidays/rest aware).",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"status": map[string]any{"type": "string", "enum": []string{"active", "done", "paused", "all"}, "description": "Optional status filter."},
				"query":  map[string]any{"type": "string", "description": "Optional substring filter."},
			},
			"additionalProperties": false,
		},
		Annotations: readOnlyAnn,
	}, s.toolListReading)

	s.registerTool(Tool{
		Name:        "parse_homework_text",
		Description: "Parse raw homework text offline (RU/EN) into suggested checklist subtasks, estimated minutes, and an optional detected upcoming assessment/test.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"text":     map[string]any{"type": "string", "description": "Raw homework text to analyze."},
				"subject":  map[string]any{"type": "string", "description": "Optional subject name."},
				"due_date": map[string]any{"type": "string", "description": "Optional due date (YYYY-MM-DD)."},
			},
			"required":             []string{"text"},
			"additionalProperties": false,
		},
		Annotations: readOnlyAnn,
	}, s.toolParseHomeworkText)
}

func (s *Server) toolGetSummary(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Period        int  `json:"period"`
		IncludeDrafts bool `json:"include_drafts"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	d, err := s.loadDiary()
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	if p.Period < 0 || p.Period > d.ActiveYearConfig().PeriodCount() {
		return errorToolResult(fmt.Sprintf("period must be between 0 and %d", d.ActiveYearConfig().PeriodCount())), nil
	}
	now := s.now()
	tr := s.catalog(d)
	sum := storage.BuildConsoleSummaryJSON(d, p.Period, now, p.IncludeDrafts, s.cfg.AttendanceWarnThreshold, tr)
	// Never alter Settings.FocusDailyGoalMin / FocusWeeklyGoalMin (0 = disabled).
	goals := d.ComputeFocusGoalProgress(now, d.Settings.FocusDailyGoalMin, d.Settings.FocusWeeklyGoalMin)
	return jsonToolResult(map[string]any{
		"summary":       sum,
		"goal_progress": goals,
	}), nil
}

func (s *Server) toolGetHealthAndInsights(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Period        int  `json:"period"`
		IncludeDrafts bool `json:"include_drafts"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	d, err := s.loadDiary()
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	if p.Period < 0 || p.Period > d.ActiveYearConfig().PeriodCount() {
		return errorToolResult(fmt.Sprintf("period must be between 0 and %d", d.ActiveYearConfig().PeriodCount())), nil
	}
	now := s.now()
	health := d.ComputeAcademicHealth(p.Period, p.IncludeDrafts, d.Settings.FocusDailyGoalMin, d.Settings.FocusWeeklyGoalMin, s.cfg.AttendanceWarnThreshold, now)
	insights := d.ComputeStudyInsights(now, p.Period, p.IncludeDrafts)
	return jsonToolResult(map[string]any{
		"health":   health,
		"insights": insights,
	}), nil
}

func (s *Server) toolListGrades(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Subject       string `json:"subject"`
		Period        int    `json:"period"`
		IncludeDrafts bool   `json:"include_drafts"`
		RemarksOnly   bool   `json:"remarks_only"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	d, err := s.loadDiary()
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	now := s.now()
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	subj := strings.TrimSpace(p.Subject)

	type gradeView struct {
		ID       int     `json:"id"`
		Subject  string  `json:"subject"`
		Value    string  `json:"value"`
		Value100 int     `json:"value_100"`
		Scale    string  `json:"scale"`
		Weight   float64 `json:"weight"`
		Period   int     `json:"period"`
		Category string  `json:"category,omitempty"`
		Comment  string  `json:"comment,omitempty"`
		Draft    bool    `json:"draft,omitzero"`
		Date     string  `json:"date"`
	}

	var grades []gradeView
	if !p.RemarksOnly {
		for _, g := range d.FilterGrades(p.Period, "", domain.SortByDateDesc) {
			if g.Draft && !p.IncludeDrafts {
				continue
			}
			if subj != "" && !strings.EqualFold(g.Subject, subj) {
				continue
			}
			scale := d.EffectiveYearConfig(g.Period).GradingScale
			grades = append(grades, gradeView{
				ID:       g.ID,
				Subject:  g.Subject,
				Value:    domain.FormatGradeValue(g.Value100, scale),
				Value100: g.Value100,
				Scale:    scale,
				Weight:   g.Weight,
				Period:   g.Period,
				Category: g.Category,
				Comment:  g.Comment,
				Draft:    g.Draft,
				Date:     g.Date.In(loc).Format("2006-01-02"),
			})
		}
	}
	if grades == nil {
		grades = []gradeView{}
	}

	var remarks []domain.Remark
	for _, r := range d.FilterRemarks(p.Period, "") {
		if subj != "" && !strings.EqualFold(r.Subject, subj) {
			continue
		}
		remarks = append(remarks, r)
	}
	if remarks == nil {
		remarks = []domain.Remark{}
	}

	return jsonToolResult(map[string]any{
		"academic_year": d.ActiveYear(),
		"grades":        grades,
		"remarks":       remarks,
	}), nil
}

func (s *Server) toolListHomeworks(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Status  string `json:"status"`
		Subject string `json:"subject"`
		Tag     string `json:"tag"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	d, err := s.loadDiary()
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	now := s.now()
	status := strings.ToLower(strings.TrimSpace(p.Status))
	if status == "" {
		status = "active"
	}
	subj := strings.TrimSpace(p.Subject)

	var out []domain.Homework
	for _, h := range d.FilterHomeworksByTag("", p.Tag, false) {
		if subj != "" && !strings.EqualFold(h.Subject, subj) {
			continue
		}
		switch status {
		case "active":
			if h.Done {
				continue
			}
		case "done":
			if !h.Done {
				continue
			}
		case "overdue":
			days, ok := domain.DaysUntilDue(h.DueDate, now)
			if h.Done || !ok || days >= 0 {
				continue
			}
		case "all":
			// include all
		default:
			return errorToolResult("status must be one of: active, done, overdue, all"), nil
		}
		out = append(out, h)
	}
	if out == nil {
		out = []domain.Homework{}
	}
	return jsonToolResult(map[string]any{
		"academic_year": d.ActiveYear(),
		"status":        status,
		"count":         len(out),
		"homeworks":     out,
	}), nil
}

func (s *Server) toolListExams(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		UpcomingDays  int   `json:"upcoming_days"`
		IncludeTracks *bool `json:"include_tracks"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	d, err := s.loadDiary()
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	now := s.now()
	includeTracks := true
	if p.IncludeTracks != nil {
		includeTracks = *p.IncludeTracks
	}
	var exams []domain.Exam
	for _, ex := range d.FilterExams("", p.UpcomingDays > 0, now) {
		if p.UpcomingDays > 0 {
			days, ok := domain.DaysUntilDue(ex.Date, now)
			if !ok || days < 0 || days > p.UpcomingDays {
				continue
			}
		}
		exams = append(exams, ex)
	}
	if exams == nil {
		exams = []domain.Exam{}
	}
	out := map[string]any{
		"academic_year": d.ActiveYear(),
		"exams":         exams,
	}
	if includeTracks {
		out["prep_tracks"] = d.FilterExamPrepTracks("")
	}
	return jsonToolResult(out), nil
}

func (s *Server) toolGetSchedule(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Date string `json:"date"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	d, err := s.loadDiary()
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	now := s.now()
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	target := now
	if ds := strings.TrimSpace(p.Date); ds != "" {
		parsed, pErr := time.ParseInLocation("2006-01-02", ds, loc)
		if pErr != nil {
			return errorToolResult("date must be YYYY-MM-DD"), nil
		}
		target = parsed
	}
	dateStr := target.Format("2006-01-02")
	hol, isHol := d.IsHoliday(d.ActiveYear(), target)
	lessons := d.EffectiveLessonsForDate(target)
	if lessons == nil {
		lessons = []domain.EffectiveLesson{}
	}
	return jsonToolResult(map[string]any{
		"academic_year": d.ActiveYear(),
		"date":          dateStr,
		"weekday":       target.Weekday().String(),
		"week_parity":   domain.CurrentWeekParity(target),
		"is_holiday":    isHol,
		"holiday_name":  hol.Name,
		"lessons":       lessons,
		"bells":         d.ActiveBells(),
	}), nil
}

func (s *Server) toolGetWeekPlan(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Days        int    `json:"days"`
		BudgetMin   int    `json:"budget_min"`
		RespectRest *bool  `json:"respect_rest"`
		Format      string `json:"format"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	d, err := s.loadDiary()
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	opts := domain.DefaultWeekPlanOptions()
	if p.Days > 0 {
		opts.Days = p.Days
	}
	if p.BudgetMin > 0 {
		opts.DailyBudgetMin = p.BudgetMin
	}
	if p.RespectRest != nil {
		opts.RespectRestDays = *p.RespectRest
	}
	plan := service.BuildWeekPlan(d, opts, 0, false, s.now())
	if strings.EqualFold(strings.TrimSpace(p.Format), "markdown") {
		return textToolResult(service.FormatWeekPlanMarkdown(plan, s.catalog(d))), nil
	}
	return jsonToolResult(plan), nil
}

func (s *Server) toolCalcWhatIf(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Subject            string   `json:"subject"`
		Period             int      `json:"period"`
		HypotheticalGrades []string `json:"hypothetical_grades"`
		Weight             float64  `json:"weight"`
		IncludeDrafts      bool     `json:"include_drafts"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	d, err := s.loadDiary()
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	w := p.Weight
	if w <= 0 {
		w = 1.0
	}
	yc := d.EffectiveYearConfig(p.Period)
	sim := make([]domain.SimulatedGrade, 0, len(p.HypotheticalGrades))
	for _, raw := range p.HypotheticalGrades {
		v, ok := domain.ParseGradeValue(raw, yc.GradingScale)
		if !ok {
			return errorToolResult(fmt.Sprintf("invalid hypothetical grade %q for scale %s", raw, yc.GradingScale)), nil
		}
		sim = append(sim, domain.SimulatedGrade{Value100: v, Weight: w})
	}
	res, err := service.CalcWhatIf(d, service.CalcWhatIfRequest{
		Subject:       p.Subject,
		Period:        p.Period,
		IncludeDrafts: p.IncludeDrafts,
		GradeWeight:   w,
		Simulated:     sim,
	}, s.now())
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	return jsonToolResult(res), nil
}

func (s *Server) toolListReviewCards(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		DueOnly bool   `json:"due_only"`
		Subject string `json:"subject"`
		Limit   int    `json:"limit"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	d, err := s.loadDiary()
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	limit := p.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	subj := strings.TrimSpace(p.Subject)
	now := s.now()
	algo := d.Settings.ReviewAlgorithm
	if algo == "" {
		algo = domain.ReviewAlgoSM2
	}
	type mcpCard struct {
		domain.ReviewCard
		Algorithm      string  `json:"algorithm"`
		Retrievability float64 `json:"retrievability"`
	}
	var out []mcpCard
	for _, rc := range d.FilterReviewCards("", p.DueOnly, now) {
		if subj != "" && !strings.EqualFold(rc.Subject, subj) {
			continue
		}
		cardAlgo := rc.Scheduler
		if cardAlgo == "" {
			cardAlgo = algo
		}
		out = append(out, mcpCard{
			ReviewCard:     rc,
			Algorithm:      cardAlgo,
			Retrievability: domain.CardRetrievability(rc, now),
		})
		if len(out) >= limit {
			break
		}
	}
	if out == nil {
		out = []mcpCard{}
	}
	return jsonToolResult(map[string]any{
		"academic_year": d.ActiveYear(),
		"algorithm":     algo,
		"count":         len(out),
		"cards":         out,
	}), nil
}

func (s *Server) toolSearchDiary(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	q := strings.TrimSpace(p.Query)
	if q == "" {
		return errorToolResult("query is required"), nil
	}
	d, err := s.loadDiary()
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	hits := d.GlobalSearch(q, s.now())
	limit := p.Limit
	if limit <= 0 {
		limit = 25
	}
	if len(hits) > limit {
		hits = hits[:limit]
	}
	if hits == nil {
		hits = []domain.SearchHit{}
	}
	return jsonToolResult(map[string]any{
		"query": q,
		"count": len(hits),
		"hits":  hits,
	}), nil
}

func (s *Server) toolGetWorkloadForecast(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Days int `json:"days"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	days := p.Days
	if days != 60 {
		days = 30
	}
	d, err := s.loadDiary()
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	now := s.now()
	fc := domain.BuildWorkloadForecast(d, now, days, now)
	return jsonToolResult(fc), nil
}

func (s *Server) toolListReading(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Status string `json:"status"`
		Query  string `json:"query"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	d, err := s.loadDiary()
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	now := s.now()
	items := d.FilterReadingItems(p.Status, p.Query)
	type readingView struct {
		domain.ReadingItem
		Pace domain.ReadingPace `json:"pace"`
	}
	out := make([]readingView, len(items))
	for i, it := range items {
		out[i] = readingView{ReadingItem: it, Pace: d.ComputeReadingPace(it, now)}
	}
	return jsonToolResult(map[string]any{
		"academic_year": d.ActiveYear(),
		"count":         len(out),
		"items":         out,
	}), nil
}

func (s *Server) toolParseHomeworkText(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Text    string `json:"text"`
		Subject string `json:"subject"`
		DueDate string `json:"due_date"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	res := domain.ParseHomeworkText(p.Text, p.Subject, p.DueDate)
	return jsonToolResult(res), nil
}
