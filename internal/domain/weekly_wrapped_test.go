package domain

import (
	"testing"
	"time"
)

func TestWeeklyReviewStreakAndSnapshotInvariants(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*3600)
	now := time.Date(2026, 10, 18, 18, 0, 0, 0, loc) // Sunday
	cfg := DefaultSettings(now)
	cfg.FocusWeeklyGoalMin = 0 // disabled
	cfg.FocusDailyGoalMin = 0  // disabled
	d := NewEmptyDiary("Alice", cfg, DefaultYearConfig("2026/2027"), now)

	// Two consecutive completed reviews: previous week and current week.
	prevMon := WeekStartMonday(now.AddDate(0, 0, -7))
	curMon := WeekStartMonday(now)
	d.UpsertWeeklyReviewForWeek(WeeklyReviewInput{WeekStart: prevMon, HealthScore: 60}, now.AddDate(0, 0, -7))
	d.UpsertWeeklyReviewForWeek(WeeklyReviewInput{WeekStart: curMon, HealthScore: 78, WinNote: "Finished lab"}, now)

	if streak := d.ReviewStreak(now); streak != 2 {
		t.Fatalf("expected streak 2, got %d", streak)
	}

	// Future study session must be excluded from snapshot & health.
	d.StudySessions = append(d.StudySessions, StudySession{
		ID:           1,
		AcademicYear: d.ActiveYear(),
		Subject:      "Math",
		Minutes:      120,
		CompletedAt:  now.AddDate(0, 0, 2),
	})
	snap := d.BuildWeeklyReviewSnapshot(WeeklyReviewSnapshotOptions{}, now)
	if !snap.AlreadyCompleted {
		t.Fatalf("expected current week to be marked completed")
	}
	if snap.FocusWeeklyGoalMin != 0 || snap.FocusWeekPercent != 0 {
		t.Fatalf("FocusWeeklyGoalMin==0 must stay disabled, got goal=%d pct=%d", snap.FocusWeeklyGoalMin, snap.FocusWeekPercent)
	}
	if !snap.HasHealthDelta || snap.HealthDelta != snap.Health.Score-60 {
		t.Fatalf("unexpected health delta: has=%v delta=%d health=%d", snap.HasHealthDelta, snap.HealthDelta, snap.Health.Score)
	}
	if snap.Report.FocusMinutes != 0 {
		t.Fatalf("future study session leaked into focus minutes: %d", snap.Report.FocusMinutes)
	}
}

func TestBuildWrappedReportFrozenAndFullYear(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, loc)
	cfg := DefaultSettings(now)
	cfg.FocusWeeklyGoalMin = 0 // must stay 0
	cfg.RestWeekdays = []int{6}
	yc := DefaultYearConfig("2026/2027")
	yc.GradingScale = Scale5
	d := NewEmptyDiary("Bob", cfg, yc, now)

	// Add grades in Period 1 showing upward progress in Math, then freeze P1 on 5-point scale.
	for i, val := range []int{300, 300, 500, 500} {
		d.AddGrade(GradeInput{
			Subject:  "Math",
			Value100: val,
			Weight:   1.0,
			Period:   1,
			Date:     time.Date(2026, 9, 1+i*5, 10, 0, 0, 0, loc),
		}, now)
	}
	if _, ok := d.FreezePeriod(1, now); !ok {
		t.Fatalf("FreezePeriod(1) failed")
	}

	// Change current year grading scale to 100-point AFTER freezing P1.
	for i := range d.Years {
		if d.Years[i].Year == d.ActiveYear() {
			d.Years[i].GradingScale = Scale100
		}
	}

	// Add a future study session (should be filtered out) and valid sessions.
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 60, CompletedAt: time.Date(2026, 10, 5, 16, 0, 0, 0, loc)}, now)
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 90, CompletedAt: now.AddDate(0, 0, 3)}, now)

	// Frozen period 1 must strictly use its archived Scale5 snapshot and NOT run raw regression breakthrough.
	frozenRep := BuildWrappedReport(d, d.ActiveYear(), 1, now)
	if !frozenRep.IsFrozen {
		t.Fatalf("expected period 1 to be frozen")
	}
	if frozenRep.GradingScale != Scale5 {
		t.Fatalf("expected frozen period scale %q, got %q", Scale5, frozenRep.GradingScale)
	}
	if frozenRep.HasBreakthrough {
		t.Fatalf("frozen period must not compute breakthrough regression")
	}
	if frozenRep.FocusWeeklyGoalMin != 0 {
		t.Fatalf("expected FocusWeeklyGoalMin == 0, got %d", frozenRep.FocusWeeklyGoalMin)
	}
	if frozenRep.TotalFocusMin != 60 {
		t.Fatalf("future study session must be filtered out; got %d min", frozenRep.TotalFocusMin)
	}

	// Restore Scale5 for the full-year breakthrough check (Scale100 span=100 has minDelta=3.0).
	for i := range d.Years {
		if d.Years[i].Year == d.ActiveYear() {
			d.Years[i].GradingScale = Scale5
		}
	}
	// Full year (period 0) computes breakthrough across periods / halves cleanly.
	yearRep := BuildWrappedReport(d, d.ActiveYear(), 0, now)
	if yearRep.IsFrozen {
		t.Fatalf("full year should not be marked frozen")
	}
	if yearRep.TotalGrades != 4 {
		t.Fatalf("expected 4 grades in year report, got %d", yearRep.TotalGrades)
	}
	if !yearRep.HasBreakthrough || yearRep.BreakthroughSubject != "Math" {
		t.Fatalf("expected Math breakthrough in year report, got has=%v subj=%q", yearRep.HasBreakthrough, yearRep.BreakthroughSubject)
	}
}
