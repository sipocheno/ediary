package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
)

func TestGradeServiceFrozenAndScaleValidation(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)

	// Scale mismatch rejected.
	if _, err := AddGrade(d, domain.GradeInput{Subject: "Math", Value100: 9500, Weight: 1, Period: 1}, now); !errors.Is(err, ErrScaleMismatch) {
		t.Fatalf("expected ErrScaleMismatch, got %v", err)
	}

	// Valid add in period 1.
	gID, err := AddGrade(d, domain.GradeInput{Subject: "Math", Value100: 450, Weight: 2, Period: 1, Comment: "Quiz"}, now)
	if err != nil || gID <= 0 {
		t.Fatalf("AddGrade failed: id=%d err=%v", gID, err)
	}

	// Freeze period 1 -> Add, Update, ToggleDraft, Delete, Bulk ops must all return ErrFrozenPeriod.
	d.FreezePeriod(1, now)

	if _, err := AddGrade(d, domain.GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 1}, now); !errors.Is(err, ErrFrozenPeriod) {
		t.Fatalf("expected ErrFrozenPeriod on AddGrade, got %v", err)
	}
	if err := UpdateGrade(d, gID, domain.GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 1}, now); !errors.Is(err, ErrFrozenPeriod) {
		t.Fatalf("expected ErrFrozenPeriod on UpdateGrade, got %v", err)
	}
	if err := ToggleGradeDraft(d, gID, now); !errors.Is(err, ErrFrozenPeriod) {
		t.Fatalf("expected ErrFrozenPeriod on ToggleGradeDraft, got %v", err)
	}
	if err := DeleteGrade(d, gID, now); !errors.Is(err, ErrFrozenPeriod) {
		t.Fatalf("expected ErrFrozenPeriod on DeleteGrade, got %v", err)
	}
	if _, err := DeleteGradesBulk(d, []int{gID}, nil, now); !errors.Is(err, ErrFrozenPeriod) {
		t.Fatalf("expected ErrFrozenPeriod on DeleteGradesBulk, got %v", err)
	}
	if _, err := MoveGradesToPeriod(d, []int{gID}, nil, 2, now); !errors.Is(err, ErrFrozenPeriod) {
		t.Fatalf("expected ErrFrozenPeriod moving out of frozen period, got %v", err)
	}

	// Adding to unfrozen period 2, then trying to move into frozen period 1 must also fail.
	g2, err := AddGrade(d, domain.GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 2}, now)
	if err != nil {
		t.Fatalf("AddGrade P2 failed: %v", err)
	}
	if _, err := MoveGradesToPeriod(d, []int{g2}, nil, 1, now); !errors.Is(err, ErrFrozenPeriod) {
		t.Fatalf("expected ErrFrozenPeriod moving into frozen period, got %v", err)
	}
}

func TestTimerLifecycleAndEmptyPresetsSafety(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)

	// Empty presets slice must never panic.
	ts := StartTimer(d, nil, 0, "Physics", "", 0, "", now)
	if !ts.Running || ts.RemainingSec != 25*60 || ts.Subject != "Physics" || ts.UpdatedAt.IsZero() {
		t.Fatalf("unexpected started timer: %+v", ts)
	}

	// Pause after 5 minutes.
	paused, ok := PauseTimer(d, now.Add(5*time.Minute))
	if !ok || paused.Running || paused.RemainingSec != 20*60 {
		t.Fatalf("unexpected paused timer: %+v ok=%v", paused, ok)
	}

	// Resume paused timer with presetIdx=-1, subject="".
	resumed := StartTimer(d, nil, -1, "", "", 0, "", now.Add(6*time.Minute))
	if !resumed.Running || resumed.RemainingSec != 20*60 {
		t.Fatalf("unexpected resumed timer: %+v", resumed)
	}

	// CompleteExpiredTimer before deadline is no-op; at deadline logs session and clears ActiveTimer.
	if exp, _, _, _ := CompleteExpiredTimer(d, nil, "Pomodoro", now.Add(10*time.Minute)); exp {
		t.Fatalf("timer should not be expired yet")
	}
	exp, wasBreak, mins, subj := CompleteExpiredTimer(d, []config.PomodoroPreset{}, "Pomodoro", now.Add(30*time.Minute))
	if !exp || wasBreak || mins != 25 || subj != "Physics" || d.ActiveTimer != nil || len(d.StudySessions) != 1 {
		t.Fatalf("unexpected timer expiry result: exp=%v brk=%v mins=%d subj=%q sessions=%d", exp, wasBreak, mins, subj, len(d.StudySessions))
	}
}

func TestCreateReviewCardsFromGradeAndRemark(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)

	gID := d.AddGrade(domain.GradeInput{Subject: "Physics", Value100: 300, Weight: 2, Period: 2, Comment: "Kinematics test", Date: now}, now)
	rID := d.AddRemark(domain.RemarkInput{Subject: "Physics", Period: 2, Text: "Forgot units", Date: now}, now)

	c1, err := CreateReviewCardFromGrade(d, gID, "", "Use SI units", now)
	if err != nil || c1.SourceGradeID != gID || !strings.Contains(c1.Prompt, "Kinematics test") || c1.Answer != "Use SI units" {
		t.Fatalf("CreateReviewCardFromGrade failed: card=%+v err=%v", c1, err)
	}

	c2, err := CreateReviewCardFromRemark(d, rID, "", "Double-check meters/sec", now)
	if err != nil || !strings.Contains(c2.Prompt, "Forgot units") || c2.Subject != "Physics" {
		t.Fatalf("CreateReviewCardFromRemark failed: card=%+v err=%v", c2, err)
	}
}
