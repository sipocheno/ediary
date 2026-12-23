package mcp

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"

	"ediary/internal/domain"
	"ediary/internal/service"
	"ediary/internal/storage"
)

func (s *Server) listResources() []Resource {
	return []Resource{
		{
			URI:         "ediary://summary",
			Name:        "Diary Summary",
			Description: "Current academic year dashboard summary, averages, deadlines, and focus goals.",
			MimeType:    "application/json",
		},
		{
			URI:         "ediary://schedule/today",
			Name:        "Today's Schedule",
			Description: "Effective lessons for today including bell times, parity, overrides, and holidays.",
			MimeType:    "application/json",
		},
		{
			URI:         "ediary://plan/week",
			Name:        "7-Day Study Plan",
			Description: "Adaptive 7-day WeekStudyPlan rendered as Markdown.",
			MimeType:    "text/markdown",
		},
		{
			URI:         "ediary://review/due",
			Name:        "Due SM-2 Review Cards",
			Description: "Flashcards scheduled for review today.",
			MimeType:    "application/json",
		},
		{
			URI:         "ediary://exams/tracks",
			Name:        "Exam Prep Tracks",
			Description: "Active exam preparation tracks with topic matrices and mock logs.",
			MimeType:    "application/json",
		},
	}
}

func (s *Server) readResource(uri string) (ReadResourceResult, *RPCError) {
	d, err := s.loadDiary()
	if err != nil {
		return ReadResourceResult{}, &RPCError{Code: CodeInternalError, Message: err.Error()}
	}
	now := s.now()
	tr := s.catalog(d)

	encodeJSON := func(v any) (ReadResourceResult, *RPCError) {
		raw, mErr := json.Marshal(v, jsontext.WithIndent("  "))
		if mErr != nil {
			return ReadResourceResult{}, &RPCError{Code: CodeInternalError, Message: mErr.Error()}
		}
		return ReadResourceResult{
			Contents: []ResourceContent{{URI: uri, MimeType: "application/json", Text: string(raw)}},
		}, nil
	}

	switch uri {
	case "ediary://summary":
		sum := storage.BuildConsoleSummaryJSON(d, 0, now, false, s.cfg.AttendanceWarnThreshold, tr)
		return encodeJSON(sum)

	case "ediary://schedule/today":
		hol, isHol := d.IsHoliday(d.ActiveYear(), now)
		lessons := d.EffectiveLessonsForDate(now)
		if lessons == nil {
			lessons = []domain.EffectiveLesson{}
		}
		return encodeJSON(map[string]any{
			"date":         now.Format("2006-01-02"),
			"weekday":      now.Weekday().String(),
			"is_holiday":   isHol,
			"holiday_name": hol.Name,
			"lessons":      lessons,
			"bells":        d.ActiveBells(),
		})

	case "ediary://plan/week":
		plan := service.BuildWeekPlan(d, domain.DefaultWeekPlanOptions(), 0, false, now)
		md := service.FormatWeekPlanMarkdown(plan, tr)
		return ReadResourceResult{
			Contents: []ResourceContent{{URI: uri, MimeType: "text/markdown", Text: md}},
		}, nil

	case "ediary://review/due":
		due := d.FilterReviewCards("", true, now)
		if due == nil {
			due = []domain.ReviewCard{}
		}
		return encodeJSON(map[string]any{
			"count": len(due),
			"cards": due,
		})

	case "ediary://exams/tracks":
		tracks := d.FilterExamPrepTracks("")
		if tracks == nil {
			tracks = []domain.ExamPrepTrack{}
		}
		return encodeJSON(map[string]any{
			"academic_year": d.ActiveYear(),
			"tracks":        tracks,
		})

	default:
		return ReadResourceResult{}, &RPCError{Code: CodeInvalidParams, Message: fmt.Sprintf("unknown resource URI %q", uri)}
	}
}
