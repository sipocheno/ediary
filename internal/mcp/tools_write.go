package mcp

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/quickcmd"
	"ediary/internal/service"
	"ediary/internal/storage"
)

var writeAnn = ToolAnnotations{
	ReadOnlyHint:    false,
	DestructiveHint: false,
	OpenWorldHint:   false,
}

var destructiveAnn = ToolAnnotations{
	ReadOnlyHint:    false,
	DestructiveHint: true,
	OpenWorldHint:   false,
}

var writeToolNames = map[string]bool{
	"add_grade":            true,
	"add_homework":         true,
	"toggle_homework":      true,
	"add_review_card":      true,
	"log_study_session":    true,
	"quick_command":        true,
	"quick_command_batch":  true,
	"log_reading_progress": true,
	"undo_last":            true,
}

func isWriteToolName(name string) bool {
	return writeToolNames[name]
}

func (s *Server) registerWriteTools() {
	s.registerTool(Tool{
		Name:        "add_grade",
		Description: "Add a weighted grade or teacher remark (!) in the operational academic year. Frozen periods are rejected.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"subject":  map[string]any{"type": "string", "description": "Subject name."},
				"value":    map[string]any{"type": "string", "description": "Grade value (e.g. '5', '4.5', 'A-') or '!' for a remark."},
				"weight":   map[string]any{"type": "number", "description": "Optional weight (0.1-10.0; auto from category if omitted)."},
				"category": map[string]any{"type": "string", "description": "Optional category (hw, classwork, quiz, test, exam)."},
				"comment":  map[string]any{"type": "string", "description": "Optional comment or remark text."},
				"period":   map[string]any{"type": "integer", "description": "Optional period (1..PeriodCount; auto from date if omitted)."},
				"draft":    map[string]any{"type": "boolean", "description": "True to store as draft/forecast grade."},
			},
			"required":             []string{"subject", "value"},
			"additionalProperties": false,
		},
		Annotations: writeAnn,
	}, s.toolAddGrade)

	s.registerTool(Tool{
		Name:        "add_homework",
		Description: "Add a homework assignment with optional subtasks, recurrence, tags, and time estimate.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"subject":     map[string]any{"type": "string"},
				"text":        map[string]any{"type": "string"},
				"due_date":    map[string]any{"type": "string", "description": "YYYY-MM-DD (default: tomorrow)."},
				"priority":    map[string]any{"type": "boolean"},
				"recurrence":  map[string]any{"type": "string", "description": "Optional: weekly, biweekly, weekdays."},
				"est_minutes": map[string]any{"type": "integer", "description": "Optional estimated effort in minutes."},
				"tags":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"subtasks":    map[string]any{"type": "array", "description": "Optional subtask titles (strings) or milestone objects {title, due_date, est_minutes}."},
			},
			"required":             []string{"subject", "text"},
			"additionalProperties": false,
		},
		Annotations: writeAnn,
	}, s.toolAddHomework)

	s.registerTool(Tool{
		Name:        "toggle_homework",
		Description: "Toggle completion status of a homework assignment by ID in the active academic year (spawns next recurring occurrence when completing).",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"id": map[string]any{"type": "integer", "description": "Homework ID."},
			},
			"required":             []string{"id"},
			"additionalProperties": false,
		},
		Annotations: writeAnn,
	}, s.toolToggleHomework)

	s.registerTool(Tool{
		Name:        "add_review_card",
		Description: "Create an SM-2 spaced repetition flashcard (supports Cloze {{answer}} / {{answer::hint}} syntax) with exact duplicate protection.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"subject":  map[string]any{"type": "string"},
				"question": map[string]any{"type": "string"},
				"answer":   map[string]any{"type": "string"},
				"deck":     map[string]any{"type": "string"},
				"tags":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			},
			"required":             []string{"subject", "question"},
			"additionalProperties": false,
		},
		Annotations: writeAnn,
	}, s.toolAddReviewCard)

	s.registerTool(Tool{
		Name:        "log_study_session",
		Description: "Log a completed focus/study session into the active academic year.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"subject": map[string]any{"type": "string"},
				"minutes": map[string]any{"type": "integer", "description": "Duration in minutes (1-600)."},
				"note":    map[string]any{"type": "string"},
			},
			"required":             []string{"minutes"},
			"additionalProperties": false,
		},
		Annotations: writeAnn,
	}, s.toolLogStudySession)

	s.registerTool(Tool{
		Name:        "quick_command",
		Description: "Execute an ediary quick-add command via the shared parser (e.g. 'add Math 5 x2', 'hw Physics +2d ! Lab').",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"command": map[string]any{"type": "string"},
				"dry_run": map[string]any{"type": "boolean", "description": "When true, parse and preview without writing."},
			},
			"required":             []string{"command"},
			"additionalProperties": false,
		},
		Annotations: writeAnn,
	}, s.toolQuickCommand)

	s.registerTool(Tool{
		Name:        "quick_command_batch",
		Description: "Parse and optionally apply multiple newline-separated quick-add commands in one atomic [MCP] transaction.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"commands": map[string]any{"type": "string", "description": "Newline-separated quick-add commands."},
				"dry_run":  map[string]any{"type": "boolean", "description": "When true, return BatchPreview without mutating diary."},
			},
			"required":             []string{"commands"},
			"additionalProperties": false,
		},
		Annotations: writeAnn,
	}, s.toolQuickCommandBatch)

	s.registerTool(Tool{
		Name:        "log_reading_progress",
		Description: "Increment or decrement completed units on a Reading Pacer item (logged under [MCP] in undo_log).",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"id":    map[string]any{"type": "integer", "description": "Reading item ID."},
				"delta": map[string]any{"type": "integer", "description": "Units delta (e.g. 5 or -2, default: 1)."},
			},
			"required":             []string{"id"},
			"additionalProperties": false,
		},
		Annotations: writeAnn,
	}, s.toolLogReadingProgress)

	s.registerTool(Tool{
		Name:        "undo_last",
		Description: "Undo the latest [MCP] mutation in undo_log while preserving ActiveTimer. Refuses non-[MCP] entries unless allow_external=true.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"allow_external": map[string]any{"type": "boolean", "description": "Allow undoing a change created by [TUI]/[TG]/[WEB]/[CLI]."},
			},
			"additionalProperties": false,
		},
		Annotations: destructiveAnn,
	}, s.toolUndoLast)
}

func (s *Server) toolAddGrade(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Subject  string  `json:"subject"`
		Value    string  `json:"value"`
		Weight   float64 `json:"weight"`
		Category string  `json:"category"`
		Comment  string  `json:"comment"`
		Period   int     `json:"period"`
		Draft    bool    `json:"draft"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	subj := strings.TrimSpace(p.Subject)
	valStr := strings.TrimSpace(p.Value)
	if subj == "" || valStr == "" {
		return errorToolResult("subject and value are required"), nil
	}
	now := s.now()

	if valStr == "!" {
		var created domain.Remark
		_, err := s.mutateDiary("MCP: add remark "+subj, func(d *domain.Diary) error {
			period := p.Period
			if period == 0 {
				period = d.PeriodForDate(d.ActiveYear(), now)
			}
			id := d.AddRemark(domain.RemarkInput{
				Subject: subj,
				Period:  period,
				Text:    p.Comment,
				Date:    now,
			}, now)
			created, _ = d.GetRemarkByID(id)
			return nil
		})
		if err != nil {
			return errorToolResult(err.Error()), nil
		}
		return jsonToolResult(map[string]any{"kind": "remark", "remark": created}), nil
	}

	var created domain.Grade
	var scale string
	_, err := s.mutateDiary("MCP: add grade "+subj, func(d *domain.Diary) error {
		yc := d.ActiveYearConfig()
		scale = yc.GradingScale
		val100, ok := domain.ParseGradeValue(valStr, scale)
		if !ok {
			return fmt.Errorf("invalid grade value %q for scale %s", valStr, domain.FormatScaleRange(scale))
		}
		cat := domain.NormalizeGradeCategory(p.Category)
		w := p.Weight
		if w <= 0 {
			if defW := s.cfg.DefaultWeightForCategory(cat); defW > 0 {
				w = defW
			} else {
				w = 1.0
			}
		}
		id, addErr := service.AddGrade(d, domain.GradeInput{
			Subject:  subj,
			Value100: val100,
			Weight:   w,
			Period:   p.Period,
			Category: cat,
			Comment:  p.Comment,
			Draft:    p.Draft,
			Date:     now,
		}, now)
		if addErr != nil {
			return addErr
		}
		created, _ = d.GetGradeByID(id)
		return nil
	})
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	return jsonToolResult(map[string]any{
		"kind":  "grade",
		"value": domain.FormatGradeValue(created.Value100, scale),
		"scale": scale,
		"grade": created,
	}), nil
}

func (s *Server) toolAddHomework(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Subject    string           `json:"subject"`
		Text       string           `json:"text"`
		DueDate    string           `json:"due_date"`
		Priority   bool             `json:"priority"`
		Recurrence string           `json:"recurrence"`
		EstMinutes int              `json:"est_minutes"`
		Tags       []string         `json:"tags"`
		Subtasks   []jsontext.Value `json:"subtasks"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	subj := strings.TrimSpace(p.Subject)
	text := strings.TrimSpace(p.Text)
	if subj == "" || text == "" {
		return errorToolResult("subject and text are required"), nil
	}
	now := s.now()
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	due := strings.TrimSpace(p.DueDate)
	if due == "" {
		due = now.AddDate(0, 0, 1).Format("2006-01-02")
	} else if _, err := time.ParseInLocation("2006-01-02", due, loc); err != nil {
		return errorToolResult("due_date must be YYYY-MM-DD"), nil
	}

	var created domain.Homework
	_, err := s.mutateDiary("MCP: add homework "+subj, func(d *domain.Diary) error {
		id := d.AddHomework(domain.HomeworkInput{
			Subject:    subj,
			Task:       text,
			DueDate:    due,
			Priority:   p.Priority,
			Recurrence: p.Recurrence,
			EstMinutes: p.EstMinutes,
			Tags:       p.Tags,
		}, now)
		for _, rawSub := range p.Subtasks {
			sTrim := strings.TrimSpace(string(rawSub))
			if sTrim == "" {
				continue
			}
			if strings.HasPrefix(sTrim, "\"") {
				var title string
				if uErr := decodeStrictParams(rawSub, &title); uErr == nil && strings.TrimSpace(title) != "" {
					_, _ = d.AddSubtask(id, title, now)
				}
			} else {
				var ms struct {
					Title      string `json:"title"`
					DueDate    string `json:"due_date"`
					EstMinutes int    `json:"est_minutes"`
				}
				if uErr := decodeStrictParams(rawSub, &ms); uErr == nil && strings.TrimSpace(ms.Title) != "" {
					_, _ = d.AddSubtaskWithMeta(id, ms.Title, ms.DueDate, ms.EstMinutes, now)
				}
			}
		}
		created, _ = d.GetHomeworkByID(id)
		return nil
	})
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	return jsonToolResult(created), nil
}

func (s *Server) toolToggleHomework(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		ID int `json:"id"`
	}
	if err := decodeStrictParams(args, &p); err != nil || p.ID <= 0 {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: "positive homework id is required"}
	}
	now := s.now()
	var (
		updated   domain.Homework
		spawned   bool
		spawnedID int
	)
	_, err := s.mutateDiary(fmt.Sprintf("MCP: toggle homework #%d", p.ID), func(d *domain.Diary) error {
		hw, ok := d.GetHomeworkByID(p.ID)
		if !ok || hw.AcademicYear != d.ActiveYear() {
			return fmt.Errorf("homework #%d not found in active year %s", p.ID, d.ActiveYear())
		}
		_, spawned, spawnedID = d.ToggleHomeworkByID(p.ID, now)
		updated, _ = d.GetHomeworkByID(p.ID)
		return nil
	})
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	return jsonToolResult(map[string]any{
		"homework":   updated,
		"spawned":    spawned,
		"spawned_id": spawnedID,
	}), nil
}

func (s *Server) toolAddReviewCard(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Subject  string   `json:"subject"`
		Question string   `json:"question"`
		Answer   string   `json:"answer"`
		Deck     string   `json:"deck"`
		Tags     []string `json:"tags"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	subj := strings.TrimSpace(p.Subject)
	question := domain.NormalizeAnkiCloze(strings.TrimSpace(p.Question))
	if subj == "" || question == "" {
		return errorToolResult("subject and question are required"), nil
	}
	now := s.now()
	var (
		created domain.ReviewCard
		skipped bool
	)
	_, err := s.mutateDiary("MCP: add review card "+subj, func(d *domain.Diary) error {
		key := domain.NormalizeCardPromptKey(question)
		year := d.ActiveYear()
		for _, rc := range d.ReviewCards {
			if rc.AcademicYear == year && strings.EqualFold(rc.Subject, subj) && domain.NormalizeCardPromptKey(rc.Prompt) == key {
				created = rc
				skipped = true
				return nil
			}
		}
		id := d.AddReviewCard(domain.ReviewCardInput{
			Subject: subj,
			Deck:    p.Deck,
			Tags:    p.Tags,
			Prompt:  question,
			Answer:  p.Answer,
		}, now)
		created, _ = d.GetReviewCardByID(id)
		return nil
	})
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	return jsonToolResult(map[string]any{
		"created": !skipped,
		"skipped": skipped,
		"card":    created,
	}), nil
}

func (s *Server) toolLogStudySession(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Subject string `json:"subject"`
		Minutes int    `json:"minutes"`
		Note    string `json:"note"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	if p.Minutes < 1 || p.Minutes > 600 {
		return errorToolResult("minutes must be between 1 and 600"), nil
	}
	now := s.now()
	var sessionID int
	_, err := s.mutateDiary(fmt.Sprintf("MCP: log focus %dm", p.Minutes), func(d *domain.Diary) error {
		sessionID = d.AddStudySession(domain.StudySessionInput{
			Subject:     p.Subject,
			Minutes:     p.Minutes,
			Notes:       p.Note,
			CompletedAt: now,
		}, now)
		if sessionID == 0 {
			return fmt.Errorf("failed to log study session")
		}
		return nil
	})
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	return jsonToolResult(map[string]any{
		"id":      sessionID,
		"subject": strings.TrimSpace(p.Subject),
		"minutes": p.Minutes,
	}), nil
}

func (s *Server) toolQuickCommand(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Command string `json:"command"`
		DryRun  bool   `json:"dry_run"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	cmdStr := strings.TrimSpace(p.Command)
	if cmdStr == "" {
		return errorToolResult("command is required"), nil
	}
	now := s.now()
	if p.DryRun {
		d, err := s.loadDiary()
		if err != nil {
			return errorToolResult(err.Error()), nil
		}
		tr := s.catalog(d)
		parsed, hint, ok := quickcmd.Parse(cmdStr, quickcmd.Options{
			GradingScale:      d.ActiveYearConfig().GradingScale,
			Subjects:          d.UniqueSubjects(),
			DefaultExamKind:   tr.Nav.DefaultKind,
			WeightForCategory: s.cfg.DefaultWeightForCategory,
			Now:               now,
			Catalog:           tr,
			AllowBareVerb:     true,
		})
		if !ok {
			if hint != "" {
				return errorToolResult(hint), nil
			}
			return errorToolResult(fmt.Sprintf("unrecognized quick command %q", cmdStr)), nil
		}
		return jsonToolResult(map[string]any{"dry_run": true, "preview": parsed.Preview, "command": parsed}), nil
	}
	var res quickcmd.ApplyResult
	_, err := s.mutateDiary("MCP: "+cmdStr, func(d *domain.Diary) error {
		tr := s.catalog(d)
		parsed, hint, ok := quickcmd.Parse(cmdStr, quickcmd.Options{
			GradingScale:      d.ActiveYearConfig().GradingScale,
			Subjects:          d.UniqueSubjects(),
			DefaultExamKind:   tr.Nav.DefaultKind,
			WeightForCategory: s.cfg.DefaultWeightForCategory,
			Now:               now,
			Catalog:           tr,
			AllowBareVerb:     true,
		})
		if !ok {
			if hint != "" {
				return errors.New(hint)
			}
			return fmt.Errorf("unrecognized quick command %q", cmdStr)
		}
		applyOpts := quickcmd.ApplyOptions{Now: now, Catalog: tr}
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
				return addErr
			}
			res = quickcmd.ApplyResult{
				Kind:          quickcmd.KindGrade,
				ID:            id,
				Period:        targetP,
				StatusMessage: quickcmd.FormatStatus(parsed, d.YearConfigFor(yr).GradingScale, tr),
			}
			return nil
		}
		res = quickcmd.Apply(d, parsed, applyOpts)
		return nil
	})
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	return jsonToolResult(map[string]any{
		"ok":      true,
		"id":      res.ID,
		"message": res.StatusMessage,
	}), nil
}

func (s *Server) toolQuickCommandBatch(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		Commands string `json:"commands"`
		DryRun   bool   `json:"dry_run"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	if strings.TrimSpace(p.Commands) == "" {
		return errorToolResult("commands is required"), nil
	}
	now := s.now()
	d, err := s.loadDiary()
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	tr := s.catalog(d)
	prev := quickcmd.ParseBatch(p.Commands, quickcmd.Options{
		GradingScale:      d.ActiveYearConfig().GradingScale,
		Subjects:          d.UniqueSubjects(),
		DefaultExamKind:   tr.Nav.DefaultKind,
		WeightForCategory: s.cfg.DefaultWeightForCategory,
		Now:               now,
		Catalog:           tr,
		AllowBareVerb:     true,
	})
	if p.DryRun {
		return jsonToolResult(map[string]any{
			"dry_run":      true,
			"parsed_items": prev.ParsedItems,
			"errors":       prev.Errors,
		}), nil
	}
	if len(prev.ParsedItems) == 0 {
		return errorToolResult("no valid commands in batch"), nil
	}
	var applied []quickcmd.ApplyResult
	_, err = s.mutateDiary(fmt.Sprintf("MCP: batch (%d)", len(prev.ParsedItems)), func(d *domain.Diary) error {
		tr := s.catalog(d)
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
					return fmt.Errorf("line %d: %w", it.Line, addErr)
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
		return errorToolResult(err.Error()), nil
	}
	return jsonToolResult(map[string]any{
		"applied_count": len(applied),
		"applied":       applied,
		"errors":        prev.Errors,
	}), nil
}

func (s *Server) toolUndoLast(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		AllowExternal bool `json:"allow_external"`
	}
	if err := decodeStrictParams(args, &p); err != nil {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: err.Error()}
	}
	us, ok := s.store.(storage.UndoStore)
	if !ok {
		return errorToolResult("undo_log requires SQLite storage"), nil
	}

	s.diaryMu.Lock()
	defer s.diaryMu.Unlock()

	var opts storage.RestoreUndoOptions
	if !p.AllowExternal {
		opts.ExpectedOrigin = domain.OriginMCP
	}
	if cur, lErr := s.store.Load(); lErr == nil && cur != nil {
		opts.PreserveTimer = true
		if cur.ActiveTimer != nil {
			cp := *cur.ActiveTimer
			opts.TimerOverride = &cp
		}
	}

	res, err := us.RestoreUndo(opts)
	if err != nil {
		if errors.Is(err, storage.ErrExternalUndo) {
			return errorToolResult(fmt.Sprintf("latest undo entry came from [%s]; pass allow_external=true to revert it", res.Meta.Origin)), nil
		}
		return errorToolResult(err.Error()), nil
	}

	_ = s.applyViewYear(res.Restored)
	s.cachedDiary = res.Restored
	if rev, revErr := s.store.DiaryRevision(); revErr == nil {
		s.cachedRev = rev
	} else {
		s.cachedDiary = nil
		s.cachedRev = 0
	}
	return jsonToolResult(map[string]any{
		"ok":     true,
		"popped": res.Popped,
		"meta":   res.Meta,
	}), nil
}

func (s *Server) toolLogReadingProgress(_ context.Context, args jsontext.Value) (CallToolResult, *RPCError) {
	var p struct {
		ID    int `json:"id"`
		Delta int `json:"delta"`
	}
	if err := decodeStrictParams(args, &p); err != nil || p.ID <= 0 {
		return CallToolResult{}, &RPCError{Code: CodeInvalidParams, Message: "positive reading item id is required"}
	}
	if p.Delta == 0 {
		p.Delta = 1
	}
	now := s.now()
	var updated domain.ReadingItem
	var pace domain.ReadingPace
	_, err := s.mutateDiary(fmt.Sprintf("MCP: reading #%d progress (%+d)", p.ID, p.Delta), func(d *domain.Diary) error {
		it, ok := d.AdjustReadingProgress(p.ID, p.Delta, now)
		if !ok {
			return fmt.Errorf("reading item #%d not found in active year %s", p.ID, d.ActiveYear())
		}
		updated = it
		pace = d.ComputeReadingPace(it, now)
		return nil
	})
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	return jsonToolResult(map[string]any{
		"item": updated,
		"pace": pace,
	}), nil
}
