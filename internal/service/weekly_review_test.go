package service

import (
	"errors"
	"testing"
	"time"

	"ediary/internal/domain"
)

func TestNextLessonDateForSubjectParityOverridesHolidays(t *testing.T) {
	loc := time.UTC
	// Monday 2026-10-12 is ISO week 42 (EVEN week).
	mon := time.Date(2026, 10, 12, 9, 0, 0, 0, loc)
	d := domain.NewEmptyDiary("Test", domain.DefaultSettings(mon), domain.DefaultYearConfig("2026/2027"), mon)

	// Physics only on Wednesday (day=2) in ODD weeks (next week = 2026-10-21).
	d.AddLesson(domain.LessonInput{Day: 2, StartTime: "09:00", Subject: "Physics", WeekParity: domain.WeekOdd}, mon)
	// Put a holiday on 2026-10-21 so it must skip to the next odd week? Wait, 2026-10-28 is even, so 2026-11-04!
	if got := NextLessonDateForSubject(d, "Physics", mon); got != "2026-10-21" {
		t.Fatalf("expected odd-week Wednesday 2026-10-21, got %s", got)
	}
	d.AddHoliday(domain.HolidayInput{Name: "Autumn Break", StartDate: "2026-10-21", EndDate: "2026-10-21"}, mon)
	if got := NextLessonDateForSubject(d, "Physics", mon); got != "2026-11-04" {
		t.Fatalf("expected holiday-skipped odd Wednesday 2026-11-04, got %s", got)
	}

	// Extra one-off override tomorrow (2026-10-13) brings Physics forward.
	d.AddScheduleOverride(domain.ScheduleOverrideInput{Date: "2026-10-13", StartTime: "10:00", Subject: "Physics"}, mon)
	if got := NextLessonDateForSubject(d, "Physics", mon); got != "2026-10-13" {
		t.Fatalf("expected override date 2026-10-13, got %s", got)
	}

	// Unknown subject falls back to +1 day.
	if got := NextLessonDateForSubject(d, "Astronomy", mon); got != "2026-10-13" {
		t.Fatalf("expected +1d fallback 2026-10-13, got %s", got)
	}
}

func TestTriageHomeworkAndCompleteWeeklyReview(t *testing.T) {
	now := time.Date(2026, 10, 18, 15, 0, 0, 0, time.UTC)
	d := domain.NewEmptyDiary("Test", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)

	// Homework in active year (recurring weekly).
	hwID := d.AddHomework(domain.HomeworkInput{
		Subject:    "Math",
		Task:       "Sheet #5",
		DueDate:    "2026-10-15",
		Recurrence: domain.RecurrenceWeekly,
	}, now)

	// Homework in another year must be rejected.
	otherID := d.AddHomework(domain.HomeworkInput{
		AcademicYear: "2025/2026",
		Subject:      "History",
		Task:         "Old essay",
		DueDate:      "2025-10-15",
	}, now)
	if _, err := TriageHomework(d, TriageRequest{ID: otherID, Action: TriageActionDone}, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for foreign-year HW, got %v", err)
	}

	// Reschedule active HW to tomorrow.
	res, err := TriageHomework(d, TriageRequest{ID: hwID, Action: TriageActionReschedule, DueDate: "tomorrow"}, now)
	if err != nil || !res.Changed || res.NewDueDate != "2026-10-19" {
		t.Fatalf("unexpected reschedule result: %+v err=%v", res, err)
	}

	// Mark done -> spawns next recurring HW.
	res, err = TriageHomework(d, TriageRequest{ID: hwID, Action: TriageActionDone}, now)
	if err != nil || !res.Changed || !res.Spawned || res.SpawnedID <= 0 {
		t.Fatalf("expected recurring spawn on done, got %+v err=%v", res, err)
	}

	// CompleteWeeklyReview respects explicit DailyBudgetMin == 0 pointer override.
	zero := 0
	rec, err := CompleteWeeklyReview(d, CompleteWeeklyReviewRequest{
		OverdueResolved: 1,
		WinNote:         "Cleared backlog",
		FocusNote:       "Prepare physics",
		DailyBudgetMin:  &zero,
	}, now)
	if err != nil {
		t.Fatalf("CompleteWeeklyReview failed: %v", err)
	}
	if d.Settings.FocusDailyGoalMin != 0 {
		t.Fatalf("expected FocusDailyGoalMin==0 after explicit override, got %d", d.Settings.FocusDailyGoalMin)
	}
	if rec.WinNote != "Cleared backlog" || rec.OverdueResolved != 1 {
		t.Fatalf("unexpected saved review: %+v", rec)
	}
}
