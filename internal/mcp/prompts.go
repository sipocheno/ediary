package mcp

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strings"

	"ediary/internal/domain"
	"ediary/internal/service"
)

func (s *Server) listPrompts() []Prompt {
	return []Prompt{
		{
			Name:        "weekly_study_coach",
			Description: "Assemble AcademicHealth, overdue homework, WeekStudyPlan, and due SM-2 queue for a weekly coaching review.",
		},
		{
			Name:        "exam_prep_audit",
			Description: "Audit an ExamPrepTrack's topic matrix, mock exam trend, and subject grades to pinpoint weak areas.",
			Arguments: []PromptArgument{
				{Name: "track", Description: "Optional exam prep track title or subject.", Required: false},
			},
		},
		{
			Name:        "flashcards_from_notes",
			Description: "Template for converting study notes into compact SM-2 / Cloze flashcards and saving them via add_review_card.",
			Arguments: []PromptArgument{
				{Name: "subject", Description: "Subject name for the flashcards.", Required: true},
			},
		},
	}
}

func (s *Server) getPrompt(name string, args map[string]string) (GetPromptResult, *RPCError) {
	d, err := s.loadDiary()
	if err != nil {
		return GetPromptResult{}, &RPCError{Code: CodeInternalError, Message: err.Error()}
	}
	now := s.now()
	tr := s.catalog(d)

	switch name {
	case "weekly_study_coach":
		health := d.ComputeAcademicHealth(0, false, d.Settings.FocusDailyGoalMin, d.Settings.FocusWeeklyGoalMin, s.cfg.AttendanceWarnThreshold, now)
		plan := service.BuildWeekPlan(d, domain.DefaultWeekPlanOptions(), 0, false, now)
		due := d.FilterReviewCards("", true, now)
		var overdue []domain.Homework
		for _, h := range d.FilterHomeworks("", true) {
			if days, ok := domain.DaysUntilDue(h.DueDate, now); ok && days < 0 {
				overdue = append(overdue, h)
			}
		}
		hJSON, _ := json.Marshal(health, jsontext.WithIndent("  "))
		odJSON, _ := json.Marshal(overdue, jsontext.WithIndent("  "))
		planMD := service.FormatWeekPlanMarkdown(plan, tr)
		body := fmt.Sprintf(
			"You are my academic study coach. Review my current ediary state and give concrete, prioritized advice for this week.\n\n"+
				"## Academic Health\n```json\n%s\n```\n\n"+
				"## Overdue Homework (%d)\n```json\n%s\n```\n\n"+
				"## Due SM-2 Cards: %d\n\n"+
				"## 7-Day Adaptive Plan\n%s",
			string(hJSON), len(overdue), string(odJSON), len(due), planMD,
		)
		return GetPromptResult{
			Description: "Weekly coaching snapshot from ediary",
			Messages:    []PromptMessage{{Role: "user", Content: ContentBlock{Type: "text", Text: body}}},
		}, nil

	case "exam_prep_audit":
		query := strings.TrimSpace(args["track"])
		tracks := d.FilterExamPrepTracks(query)
		if len(tracks) == 0 && query != "" {
			tracks = d.FilterExamPrepTracks("")
		}
		trJSON, _ := json.Marshal(tracks, jsontext.WithIndent("  "))
		stats := d.SubjectStats(0, "", false, now)
		stJSON, _ := json.Marshal(stats, jsontext.WithIndent("  "))
		body := fmt.Sprintf(
			"Audit my exam preparation progress and identify the highest-leverage topics to drill next based on mock errors and grades.\n\n"+
				"## Exam Prep Tracks\n```json\n%s\n```\n\n"+
				"## Subject Grades Overview\n```json\n%s\n```",
			string(trJSON), string(stJSON),
		)
		return GetPromptResult{
			Description: "Exam preparation audit snapshot",
			Messages:    []PromptMessage{{Role: "user", Content: ContentBlock{Type: "text", Text: body}}},
		}, nil

	case "flashcards_from_notes":
		subj := strings.TrimSpace(args["subject"])
		if subj == "" {
			subj = "General"
		}
		body := fmt.Sprintf(
			"Convert the study notes I share below into concise, atomic SM-2 flashcards for subject **%s**.\n"+
				"- Prefer Cloze syntax `{{answer}}` or `{{answer::hint}}` for formulas, dates, and definitions.\n"+
				"- Keep each card focused on one fact or pitfall.\n"+
				"- When write tools are enabled (`-mcp-write`), save the approved cards using `add_review_card` with subject=%q.\n\n"+
				"Paste your notes here:",
			subj, subj,
		)
		return GetPromptResult{
			Description: "Flashcard generation template",
			Messages:    []PromptMessage{{Role: "user", Content: ContentBlock{Type: "text", Text: body}}},
		}, nil

	default:
		return GetPromptResult{}, &RPCError{Code: CodeInvalidParams, Message: fmt.Sprintf("unknown prompt %q", name)}
	}
}
