package domain

import (
	"testing"
	"time"
)

func TestComputeWeekPlan_SchedulesBeforeDeadlinesAndRespectsRestAndHolidays(t *testing.T) {
	loc := time.FixedZone("MSK", 3*3600)
	// Monday 2026-12-21 10:00
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, loc)
	cfg := DefaultSettings(now)
	cfg.Language = "en"
	cfg.FocusDailyGoalMin = 90
	cfg.RestWeekdays = []int{6} // Sunday protected
	yc := DefaultYearConfig(DefaultAcademicYear(now))
	d := NewEmptyDiary("Alex", cfg, yc, now)

	// Add a lesson on Monday ending at 12:30 so today's window starts at 13:00.
	d.AddLesson(LessonInput{Day: 0, StartTime: "11:45", Subject: "Math", Room: "101"}, now)
	// Mark Wednesday (2026-12-23) as a holiday.
	d.AddHoliday(HolidayInput{Name: "Winter Break Day", StartDate: "2026-12-23", EndDate: "2026-12-23"}, now)

	// Add homeworks and an exam.
	d.AddHomework(HomeworkInput{Subject: "Math", Task: "Problems 1-10", DueDate: "2026-12-22", EstMinutes: 45, Priority: true}, now)
	d.AddHomework(HomeworkInput{Subject: "History", Task: "Essay", DueDate: "2026-12-25", EstMinutes: 120}, now)
	d.AddExam(ExamInput{Subject: "Physics", Title: "Midterm", Date: "2026-12-26"}, now)

	opts := DefaultWeekPlanOptions()
	opts.RespectRestDays = true
	plan := d.ComputeWeekPlan(opts, 0, false, now)

	if len(plan.Days) != 7 {
		t.Fatalf("expected 7 days, got %d", len(plan.Days))
	}
	if plan.Days[0].WindowStart != "13:00" {
		t.Fatalf("expected Monday window start 13:00 after 11:45+45m+30m, got %s", plan.Days[0].WindowStart)
	}
	if !plan.Days[2].IsHoliday || plan.Days[2].CapacityMin != 0 || len(plan.Days[2].Blocks) != 0 {
		t.Fatalf("expected Wednesday holiday with 0 capacity and 0 blocks, got %+v", plan.Days[2])
	}
	if !plan.Days[6].IsRestDay || plan.Days[6].CapacityMin != 0 || len(plan.Days[6].Blocks) != 0 {
		t.Fatalf("expected Sunday rest day with 0 capacity and 0 blocks, got %+v", plan.Days[6])
	}
	if plan.TotalPlannedMin == 0 {
		t.Fatalf("expected planned minutes > 0")
	}
	if plan.UnscheduledCount != 0 {
		t.Fatalf("expected all tasks to fit in 7-day plan, got %d unscheduled (%+v)", plan.UnscheduledCount, plan.Unscheduled)
	}
}

func TestComputeWeekPlan_FlagsUnscheduledWhenBudgetTooSmall(t *testing.T) {
	loc := time.FixedZone("UTC", 0)
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, loc)
	cfg := DefaultSettings(now)
	yc := DefaultYearConfig(DefaultAcademicYear(now))
	d := NewEmptyDiary("Alex", cfg, yc, now)

	d.AddHomework(HomeworkInput{Subject: "Math", Task: "Big project", DueDate: "2026-12-22", EstMinutes: 180}, now)
	opts := DefaultWeekPlanOptions()
	opts.Days = 2
	opts.DailyBudgetMin = 30
	plan := d.ComputeWeekPlan(opts, 0, false, now)

	if plan.UnscheduledCount == 0 {
		t.Fatalf("expected unscheduled blocks when 180m work exceeds 60m capacity")
	}
	if len(plan.Tips) == 0 {
		t.Fatalf("expected actionable tip for unscheduled blocks")
	}
}
