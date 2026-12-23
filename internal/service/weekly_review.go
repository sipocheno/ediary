package service

import (
	"fmt"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/storage"
)

const (
	TriageActionDone       = "done"
	TriageActionReschedule = "reschedule"
	TriageActionDelete     = "delete"
	TriageActionKeep       = "keep"
)

// TriageRequest describes a single homework triage action inside Guided Weekly Review.
type TriageRequest struct {
	ID      int    `json:"id"`
	Action  string `json:"action"`   // done | reschedule | delete | keep
	DueDate string `json:"due_date"` // tomorrow | next_lesson | +3d | YYYY-MM-DD (for reschedule)
}

// TriageResult summarizes the outcome of one triage action.
type TriageResult struct {
	ID         int    `json:"id"`
	Action     string `json:"action"`
	NewDueDate string `json:"new_due_date,omitempty"`
	Spawned    bool   `json:"spawned,omitzero"`
	SpawnedID  int    `json:"spawned_id,omitzero"`
	Changed    bool   `json:"changed"`
}

// CompleteWeeklyReviewRequest holds parameters for finalizing the current week's Guided Weekly Review.
type CompleteWeeklyReviewRequest struct {
	WeekStart       string `json:"week_start,omitempty"`
	Period          int    `json:"period,omitzero"`
	IncludeDrafts   bool   `json:"include_drafts,omitzero"`
	OverdueResolved int    `json:"overdue_resolved,omitzero"`
	WinNote         string `json:"win_note,omitempty"`
	FocusNote       string `json:"focus_note,omitempty"`
	// Optional pointer overrides so explicit 0 / false are respected.
	DailyBudgetMin  *int  `json:"daily_budget_min,omitempty"`
	RespectRestDays *bool `json:"respect_rest_days,omitempty"`
}

// NextLessonDateForSubject returns the nearest real YYYY-MM-DD date strictly after afterDate
// on which subject appears in the active year's effective schedule (accounting for week parity,
// one-off overrides, and holidays). Falls back to afterDate+1 day if no lesson is found within 28 days.
func NextLessonDateForSubject(d *domain.Diary, subject string, afterDate time.Time) string {
	loc := afterDate.Location()
	if loc == nil {
		loc = time.Local
	}
	base := afterDate
	if base.IsZero() {
		base = time.Now()
	}
	base = base.In(loc)
	fallback := time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
	if d == nil {
		return fallback.Format("2006-01-02")
	}
	target := strings.TrimSpace(subject)
	if target == "" {
		return fallback.Format("2006-01-02")
	}
	year := d.ActiveYear()
	for offset := 1; offset <= 28; offset++ {
		cand := time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, offset)
		if _, isHol := d.IsHoliday(year, cand); isHol {
			continue
		}
		for _, el := range d.EffectiveLessonsForDateInYear(year, cand) {
			if strings.EqualFold(strings.TrimSpace(el.Subject), target) {
				return cand.Format("2006-01-02")
			}
		}
	}
	return fallback.Format("2006-01-02")
}

// TriageHomework applies one Guided Weekly Review triage action against a homework item
// strictly scoped to d.ActiveYear().
func TriageHomework(d *domain.Diary, req TriageRequest, now time.Time) (TriageResult, error) {
	if d == nil {
		return TriageResult{}, ErrInvalidInput
	}
	now = resolveNow(now)
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	localNow := now.In(loc)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)

	hw, ok := d.GetHomeworkByID(req.ID)
	if !ok || hw.AcademicYear != d.ActiveYear() {
		return TriageResult{}, fmt.Errorf("%w: homework #%d not found in active year", ErrNotFound, req.ID)
	}

	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case TriageActionKeep:
		return TriageResult{ID: req.ID, Action: action, Changed: false}, nil

	case TriageActionDone:
		if hw.Done {
			return TriageResult{ID: req.ID, Action: action, Changed: false}, nil
		}
		okToggle, spawned, spawnedID := d.ToggleHomeworkByID(req.ID, localNow)
		if !okToggle {
			return TriageResult{}, ErrNotFound
		}
		return TriageResult{
			ID:        req.ID,
			Action:    action,
			Spawned:   spawned,
			SpawnedID: spawnedID,
			Changed:   true,
		}, nil

	case TriageActionDelete:
		if !d.DeleteHomeworkByID(req.ID, localNow) {
			return TriageResult{}, ErrNotFound
		}
		return TriageResult{ID: req.ID, Action: action, Changed: true}, nil

	case TriageActionReschedule:
		rawDue := strings.ToLower(strings.TrimSpace(req.DueDate))
		var targetDate string
		switch rawDue {
		case "", "tomorrow", "tmrw":
			targetDate = today.AddDate(0, 0, 1).Format("2006-01-02")
		case "next_lesson", "lesson":
			targetDate = NextLessonDateForSubject(d, hw.Subject, today)
		case "+3d", "3d":
			targetDate = today.AddDate(0, 0, 3).Format("2006-01-02")
		default:
			if parsed, err := time.ParseInLocation("2006-01-02", rawDue, loc); err == nil {
				targetDate = parsed.Format("2006-01-02")
			} else {
				return TriageResult{}, fmt.Errorf("%w: invalid due_date %q", ErrInvalidInput, req.DueDate)
			}
		}
		in := domain.HomeworkInput{
			AcademicYear: hw.AcademicYear,
			Subject:      hw.Subject,
			Task:         hw.Task,
			DueDate:      targetDate,
			Priority:     hw.Priority,
			Recurrence:   hw.Recurrence,
			EstMinutes:   hw.EstMinutes,
			Tags:         hw.Tags,
			Link:         hw.Link,
		}
		if !d.UpdateHomeworkByID(req.ID, in, localNow) {
			return TriageResult{}, ErrNotFound
		}
		return TriageResult{
			ID:         req.ID,
			Action:     action,
			NewDueDate: targetDate,
			Changed:    true,
		}, nil

	default:
		return TriageResult{}, fmt.Errorf("%w: unknown triage action %q", ErrInvalidInput, req.Action)
	}
}

// CompleteWeeklyReview records the completed Guided Weekly Review snapshot atomically
// and optionally updates Settings.FocusDailyGoalMin when DailyBudgetMin is explicitly provided.
func CompleteWeeklyReview(d *domain.Diary, req CompleteWeeklyReviewRequest, now time.Time) (domain.WeeklyReview, error) {
	if d == nil {
		return domain.WeeklyReview{}, ErrInvalidInput
	}
	localNow := resolveNow(now)
	if req.DailyBudgetMin != nil {
		v := max(0, min(600, *req.DailyBudgetMin))
		d.Settings.FocusDailyGoalMin = v
	}
	ws := strings.TrimSpace(req.WeekStart)
	if ws == "" {
		ws = domain.WeekStartMonday(localNow)
	}
	snap := d.BuildWeeklyReviewSnapshot(domain.WeeklyReviewSnapshotOptions{
		Period:        req.Period,
		IncludeDrafts: req.IncludeDrafts,
	}, localNow)
	rec := d.UpsertWeeklyReviewForWeek(domain.WeeklyReviewInput{
		AcademicYear:    d.ActiveYear(),
		WeekStart:       ws,
		HealthScore:     snap.Health.Score,
		FocusMinutes:    snap.Report.FocusMinutes,
		GradesCount:     snap.Report.GradesCount,
		DoneHomeworks:   snap.Report.CompletedHWCount,
		OverdueResolved: max(0, req.OverdueResolved),
		WinNote:         strings.TrimSpace(req.WinNote),
		FocusNote:       strings.TrimSpace(req.FocusNote),
	}, localNow)
	return rec, nil
}

// FormatWrappedMarkdown renders an Academic Wrapped report as shareable Markdown.
func FormatWrappedMarkdown(rep domain.WrappedReport, tr i18n.Catalog) string {
	return string(storage.BuildWrappedMarkdownBytes(rep, tr))
}
