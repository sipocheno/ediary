package service

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
)

func TestGradeServiceFrozenAndScaleValidation(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)

	if _, err := AddGrade(d, domain.GradeInput{Subject: "Math", Value100: 9500, Weight: 1, Period: 1}, now); !errors.Is(err, ErrScaleMismatch) {
		t.Fatalf("expected ErrScaleMismatch, got %v", err)
	}

	gID, err := AddGrade(d, domain.GradeInput{Subject: "Math", Value100: 450, Weight: 2, Period: 1, Comment: "Quiz"}, now)
	if err != nil || gID <= 0 {
		t.Fatalf("AddGrade failed: id=%d err=%v", gID, err)
	}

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

	g2, err := AddGrade(d, domain.GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 2}, now)
	if err != nil {
		t.Fatalf("AddGrade P2 failed: %v", err)
	}
	if _, err := MoveGradesToPeriod(d, []int{g2}, nil, 1, now); !errors.Is(err, ErrFrozenPeriod) {
		t.Fatalf("expected ErrFrozenPeriod moving into frozen period, got %v", err)
	}
}

func TestTimerLifecyclePauseResumeSameSubjectAndEmptyPresetsSafety(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)

	ts := StartTimer(d, nil, 0, "Physics", "", 0, "", now)
	if !ts.Running || ts.RemainingSec != 25*60 || ts.Subject != "Physics" || ts.UpdatedAt.IsZero() {
		t.Fatalf("unexpected started timer: %+v", ts)
	}

	// Pause after 5 minutes -> 20 minutes remaining.
	paused, ok := PauseTimer(d, now.Add(5*time.Minute))
	if !ok || paused.Running || paused.RemainingSec != 20*60 {
		t.Fatalf("unexpected paused timer: %+v ok=%v", paused, ok)
	}

	// Web UI regression fix: StartTimer with matching subject ("Physics") and presetIdx (0) MUST resume at 20m, not reset to 25m.
	resumedSame := StartTimer(d, nil, 0, "Physics", "", 0, "", now.Add(6*time.Minute))
	if !resumedSame.Running || resumedSame.RemainingSec != 20*60 {
		t.Fatalf("expected StartTimer with same subject/preset to resume 20m, got %+v", resumedSame)
	}

	// Pause again after 2m -> 18m left, then switching subject to "Math" starts a fresh 25m timer.
	PauseTimer(d, now.Add(8*time.Minute))
	freshMath := StartTimer(d, nil, 0, "Math", "", 0, "", now.Add(9*time.Minute))
	if !freshMath.Running || freshMath.Subject != "Math" || freshMath.RemainingSec != 25*60 {
		t.Fatalf("expected switching subject on paused timer to start fresh 25m, got %+v", freshMath)
	}

	// CompleteExpiredTimer with empty presets logs session without panicking.
	if exp, _, _, _ := CompleteExpiredTimer(d, nil, "Pomodoro", now.Add(20*time.Minute)); exp {
		t.Fatalf("timer should not be expired yet")
	}
	exp, wasBreak, mins, subj := CompleteExpiredTimer(d, []config.PomodoroPreset{}, "Pomodoro", now.Add(40*time.Minute))
	if !exp || wasBreak || mins != 25 || subj != "Math" || d.ActiveTimer != nil || len(d.StudySessions) != 1 {
		t.Fatalf("unexpected timer expiry result: exp=%v brk=%v mins=%d subj=%q sessions=%d", exp, wasBreak, mins, subj, len(d.StudySessions))
	}
}

func TestCreateReviewCardsFromGradeRemarkAndMock(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)

	gID := d.AddGrade(domain.GradeInput{Subject: "Physics", Value100: 300, Weight: 2, Period: 2, Comment: "Kinematics test", Date: now}, now)
	rID := d.AddRemark(domain.RemarkInput{Subject: "Physics", Period: 2, Text: "Forgot units", Date: now}, now)
	trID := d.AddExamPrepTrack(domain.ExamPrepTrackInput{Subject: "Physics", Title: "ЕГЭ Физика", ExamType: "ЕГЭ", TargetScore: 90, MaxScore: 100}, now)
	mkID, _ := d.AddMockAttempt(trID, domain.MockAttemptInput{Date: "2026-12-20", ScaledScore: 76, Notes: "Missed #28 optics"}, now)

	c1, err := CreateReviewCardFromGrade(d, gID, "", "Use SI units", now)
	if err != nil || c1.SourceGradeID != gID || !strings.Contains(c1.Prompt, "Kinematics test") || c1.Answer != "Use SI units" {
		t.Fatalf("CreateReviewCardFromGrade failed: card=%+v err=%v", c1, err)
	}

	c2, err := CreateReviewCardFromRemark(d, rID, "", "Double-check meters/sec", now)
	if err != nil || !strings.Contains(c2.Prompt, "Forgot units") || c2.Subject != "Physics" {
		t.Fatalf("CreateReviewCardFromRemark failed: card=%+v err=%v", c2, err)
	}

	c3, err := CreateReviewCardFromMock(d, trID, mkID, "", "Review thin lens formula", now)
	if err != nil || c3.SourcePrepTrackID != trID || c3.SourceMockID != mkID || !strings.Contains(c3.Prompt, "76/100") || !strings.Contains(c3.Prompt, "Missed #28 optics") {
		t.Fatalf("CreateReviewCardFromMock failed: card=%+v err=%v", c3, err)
	}
}

func TestCalcWhatIfPlanGPAAndApplyImportFrozenGuard(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)

	d.UpsertSubjectMeta(domain.SubjectMetaInput{
		Name:         "Math",
		SyllabusMode: domain.SyllabusModeCategories,
		CategoryWeights: map[string]float64{
			domain.GradeCatHW:   20,
			domain.GradeCatTest: 80,
		},
	}, now)
	d.AddGrade(domain.GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 2, Category: domain.GradeCatHW, Date: now}, now)
	d.AddGrade(domain.GradeInput{Subject: "Math", Value100: 400, Weight: 1, Period: 2, Category: domain.GradeCatTest, Date: now}, now)

	calcRes, err := CalcWhatIf(d, CalcWhatIfRequest{
		Subject:          "Math",
		Period:           2,
		GradeWeight:      1.0,
		RemainingLessons: 2,
		Simulated:        []domain.SimulatedGrade{{Value100: 500, Weight: 1.0, Category: domain.GradeCatTest}},
	}, now)
	if err != nil {
		t.Fatalf("CalcWhatIf failed: %v", err)
	}
	if math.Abs(calcRes.Base.Average-4.20) > 0.01 || math.Abs(calcRes.Simulated.Average-4.60) > 0.01 || len(calcRes.Tiers) != 3 || len(calcRes.Scenarios) != 3 {
		t.Fatalf("unexpected CalcWhatIf result: %+v", calcRes)
	}

	plan, _ := PlanGPA(d, 2, false, 1.0, 4.50, false, now)
	if plan.AlreadyMet || !plan.Reachable || len(plan.Items) != 1 {
		t.Fatalf("unexpected PlanGPA result: %+v", plan)
	}

	// Freeze period 2 -> ApplyImport for CSV must skip period 2 grades while importing period 3 grades and remarks.
	d.FreezePeriod(2, now)
	prev := &storage.ImportPreview{
		Kind:           storage.ImportKindCSV,
		SkipDuplicates: true,
		UniqueGrades: []domain.Grade{
			{Subject: "Math", Value100: 300, Weight: 1, Period: 2, Date: now},
			{Subject: "Physics", Value100: 500, Weight: 1, Period: 3, Date: now},
		},
		UniqueRemarks: []domain.Remark{
			{Subject: "Physics", Period: 3, Text: "Great lab", Date: now},
		},
	}
	res, err := ApplyImport(d, prev, now)
	if err != nil {
		t.Fatalf("ApplyImport failed: %v", err)
	}
	if res.AddedGrades != 1 || res.SkippedFrozenGrades != 1 || res.AddedRemarks != 1 {
		t.Fatalf("expected 1 added grade, 1 skipped frozen grade, 1 remark; got %+v", res)
	}
}

func TestFinishTimerUsesPlannedMinutesAfterPresetChange(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	initialPresets := []config.PomodoroPreset{{Work: 50, Break: 10}, {Work: 25, Break: 5}}
	ts := StartTimer(d, initialPresets, 0, "Math", "", 0, "", now)
	if ts == nil || ts.PlannedMin != 50 {
		t.Fatalf("expected PlannedMin=50, got %+v", ts)
	}
	// User reorders/changes presets while timer is running.
	newPresets := []config.PomodoroPreset{{Work: 15, Break: 3}}
	logged, wasBreak, mins, subj := FinishTimer(d, newPresets, "Pomodoro", now.Add(50*time.Minute))
	if !logged || wasBreak || mins != 50 || subj != "Math" {
		t.Fatalf("expected FinishTimer to log original 50m, got logged=%v break=%v mins=%d subj=%q", logged, wasBreak, mins, subj)
	}
}
