package domain

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"
)

func TestGradingScalesExactMathAndFormatting(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)

	yc100 := DefaultYearConfig("2026/2027")
	yc100.ApplyGradingScale(Scale100)
	if v, ok := ParseGradeValue("92%", Scale100); !ok || v != 92 {
		t.Fatalf("expected ParseGradeValue('92%%', Scale100) = 92, got %d ok=%v", v, ok)
	}
	if got := FormatGradeValue(92, Scale100); got != "92%" {
		t.Fatalf("expected '92%%', got %q", got)
	}
	if got := PeriodGrade(8950, 100, yc100); got != 90 {
		t.Fatalf("expected exact half-up rounding 89.5 -> 90, got %d", got)
	}
	if tier := ScaleTierFromWeighted(8950, 100, yc100); tier != 2 {
		t.Fatalf("89.50 must stay tier 2 below 90.00 threshold, got %d", tier)
	}
	rep100 := SolvePeriodScenarios(8000, 100, 3, yc100, 2, 1.0)
	if !rep100.Reachable || len(rep100.Scenarios) == 0 {
		t.Fatalf("expected reachable 100-point scenarios: %+v", rep100)
	}

	ycGPA := DefaultYearConfig("2026/2027")
	ycGPA.ApplyGradingScale(ScaleGPA4)
	if v, ok := ParseGradeValue("A", ScaleGPA4); !ok || v != 4 {
		t.Fatalf("expected A -> 4, got %d ok=%v", v, ok)
	}
	if v, ok := ParseGradeValue("f", ScaleGPA4); !ok || v != 0 {
		t.Fatalf("expected f -> 0, got %d ok=%v", v, ok)
	}
	if got := FormatGradeValue(3, ScaleGPA4); got != "B" {
		t.Fatalf("expected 3 -> 'B', got %q", got)
	}
	dGPA := NewEmptyDiary("Alex", DefaultSettings(now), ycGPA, now)
	dGPA.AddGrade(GradeInput{Subject: "CS", Value: 4, Weight: 1.0, Period: 2, Comment: "Project", Date: now}, now)
	dGPA.AddGrade(GradeInput{Subject: "CS", Value: 3, Weight: 1.0, Period: 2, Comment: "Quiz", Date: now}, now)
	statsGPA := dGPA.SubjectStats(2, "", false, now)
	if len(statsGPA) != 1 || statsGPA[0].PeriodGrade != 4 || statsGPA[0].Tier != 3 {
		t.Fatalf("expected 3.50 GPA -> A (4, tier 3), got %+v", statsGPA)
	}

	for _, sc := range []string{Scale10, Scale12} {
		yc := DefaultYearConfig("2026/2027")
		yc.ApplyGradingScale(sc)
		spec := yc.ScaleSpec()
		if !yc.ValidThresholds() {
			t.Fatalf("default thresholds invalid for scale %s", sc)
		}
		if _, ok := ParseGradeValue(fmt.Sprintf("%d", spec.Max+1), sc); ok {
			t.Fatalf("expected out-of-range value to fail for scale %s", sc)
		}
		rep := SolvePeriodScenarios(spec.QuickMarks[1]*200, 200, 3, yc, 5, 1.0)
		if !rep.Reachable || len(rep.Scenarios) == 0 {
			t.Fatalf("expected reachable scenarios for scale %s: %+v", sc, rep)
		}
	}
}

func TestCreditWeightedGPAAnnualCreditsAndGlobalGPAPlanner(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	yc := DefaultYearConfig("2026/2027")
	yc.ApplyGradingScale(ScaleGPA4)
	yc.PeriodWeights = [4]float64{1.0, 2.0, 1.0, 1.0}

	d := NewEmptyDiary("Alex", DefaultSettings(now), yc, now)
	d.AddGrade(GradeInput{Subject: "Math", Value: 4, Weight: 1, Period: 1, Date: now}, now)
	d.AddGrade(GradeInput{Subject: "History", Value: 2, Weight: 1, Period: 1, Date: now}, now)
	d.AddGrade(GradeInput{Subject: "Art", Value: 3, Weight: 1, Period: 1, Date: now}, now)
	d.UpsertSubjectNote("Math", "Dr. A", "", 4, 6.0, now)
	d.UpsertSubjectNote("History", "Dr. B", "", 3, 2.0, now)

	dash := d.Dashboard(0, now, false)
	cg := dash.CreditGPA
	if !cg.Valid || math.Abs(cg.Avg-3.50) > 0.001 || cg.Tier != 3 || cg.TotalCredits != 8.0 || cg.CoveredSubjects != 2 || cg.TotalSubjects != 3 {
		t.Fatalf("unexpected credit-weighted GPA summary: %+v", cg)
	}

	d.AddGrade(GradeInput{Subject: "History", Value: 4, Weight: 1, Period: 2, Date: now}, now)
	rows := d.AnnualMatrix("", false)
	annCG := AnnualCreditGPA(rows, yc)
	if !annCG.Valid || annCG.CoveredSubjects != 2 || annCG.TotalSubjects != 3 {
		t.Fatalf("unexpected AnnualCreditGPA: %+v", annCG)
	}

	stats := d.SubjectStats(0, "", false, now)
	plan := PlanGlobalGPA(stats, yc, 1.0, 3.85, true)
	if !plan.UseCredits || !plan.Reachable || len(plan.Items) != 2 || plan.Items[0].Subject != "History" || plan.Items[0].MetricDelta <= 0 {
		t.Fatalf("unexpected credit GlobalGPAPlan: %+v", plan)
	}
	if len(plan.GreedyPlan) == 0 || plan.GreedyPlan[0].Subject != "History" {
		t.Fatalf("expected History in greedy plan: %+v", plan.GreedyPlan)
	}

	stdPlan := PlanGlobalGPA(stats, yc, 1.0, 3.80, false)
	if stdPlan.UseCredits || !stdPlan.Reachable || len(stdPlan.Items) != 3 {
		t.Fatalf("unexpected standard GlobalGPAPlan: %+v", stdPlan)
	}
}

func TestScheduleGapsCopyDayParityAndYearRenameDelete(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)

	l1 := d.AddLesson(LessonInput{Day: 0, StartTime: "08:30", Subject: "Mathematics", Room: "304"}, now)
	d.AddLesson(LessonInput{Day: 0, StartTime: "09:25", Subject: "Physics", Room: "212"}, now)
	d.AddLesson(LessonInput{Day: 0, StartTime: "11:25", Subject: "History", Room: "105"}, now)

	// Out-of-bounds day in AddLesson must clamp safely; UpdateLessonByID must update Day.
	clampedID := d.AddLesson(LessonInput{Day: 99, StartTime: "12:25", Subject: "Art", Room: "101"}, now)
	if l, ok := d.GetLessonByID(clampedID); !ok || l.Day != 0 {
		t.Fatalf("expected invalid Day=99 to clamp to 0, got %+v", l)
	}
	d.UpdateLessonByID(clampedID, LessonInput{Day: 4, StartTime: "12:25", Subject: "Art", Room: "102"}, now)
	if l, ok := d.GetLessonByID(clampedID); !ok || l.Day != 4 || l.Room != "102" {
		t.Fatalf("expected UpdateLessonByID to update Day=4, got %+v", l)
	}

	gaps := d.ScheduleGapsForDay(0, WeekAll, DefaultScheduleGapMinMinutes)
	if len(gaps) != 1 || gaps[0].StartTime != "10:10" || gaps[0].EndTime != "11:25" || gaps[0].Minutes != 75 {
		t.Fatalf("unexpected ScheduleGapsForDay: %+v", gaps)
	}

	nextP, ok := d.CycleLessonParityByID(l1, now)
	if !ok || nextP != WeekOdd {
		t.Fatalf("expected WeekOdd after first parity cycle, got %d ok=%v", nextP, ok)
	}

	if added := d.CopyDaySchedule(0, 2, now); added != 3 {
		t.Fatalf("expected 3 copied lessons, got %d", added)
	}
	if added := d.CopyDaySchedule(0, 2, now); added != 0 {
		t.Fatalf("expected 0 duplicate lessons on second copy, got %d", added)
	}

	d.AddAcademicYear("2025/2026", false, now)
	d.AddGrade(GradeInput{AcademicYear: "2025/2026", Subject: "Physics", Value: 5, Weight: 1, Period: 1, Date: now}, now)
	renamed, ok := d.RenameAcademicYear("2025/2026", "2024-2025", now)
	if !ok || renamed != "2024/2025" || d.Grades[0].AcademicYear != "2024/2025" {
		t.Fatalf("RenameAcademicYear failed: ok=%v renamed=%q grades=%+v", ok, renamed, d.Grades)
	}
	if !d.DeleteAcademicYear("2024/2025", now) || len(d.Years) != 1 || len(d.Grades) != 0 {
		t.Fatalf("DeleteAcademicYear failed: years=%v grades=%d", d.Years, len(d.Grades))
	}
	if d.DeleteAcademicYear("2026/2027", now) {
		t.Fatalf("DeleteAcademicYear must refuse to delete the last remaining year")
	}
}

func TestBulkOperationsAndUpdateStudySession(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)

	g1 := d.AddGrade(GradeInput{Subject: "Math", Value: 5, Weight: 1, Period: 1, Date: now}, now)
	g2 := d.AddGrade(GradeInput{Subject: "Math", Value: 4, Weight: 1, Period: 1, Date: now}, now)
	r1 := d.AddRemark(RemarkInput{Subject: "Math", Period: 1, Text: "Talked", Date: now}, now)

	if moved := d.MoveGradesToPeriod([]int{g1, g2}, []int{r1}, 2, now); moved != 3 {
		t.Fatalf("expected 3 moved entries, got %d", moved)
	}
	if toggled := d.ToggleDraftBulk([]int{g1}, now); toggled != 1 || !d.Grades[0].Draft {
		t.Fatalf("ToggleDraftBulk failed: toggled=%d", toggled)
	}
	if removed := d.DeleteGradesBulk([]int{g2}, []int{r1}, now); removed != 2 || len(d.Grades) != 1 || len(d.Remarks) != 0 {
		t.Fatalf("DeleteGradesBulk failed: removed=%d", removed)
	}

	h1 := d.AddHomework(HomeworkInput{Subject: "Math", Task: "T1", DueDate: "2026-12-20"}, now)
	h2 := d.AddHomework(HomeworkInput{Subject: "Math", Task: "T2", DueDate: "2026-12-21"}, now)
	if done := d.CompleteHomeworksBulk([]int{h1, h2}, now); done != 2 {
		t.Fatalf("CompleteHomeworksBulk expected 2, got %d", done)
	}
	if removed := d.DeleteHomeworksBulk([]int{h1}, now); removed != 1 || len(d.Homeworks) != 1 {
		t.Fatalf("DeleteHomeworksBulk failed")
	}

	e1 := d.AddExam(ExamInput{Subject: "Math", Title: "E1", Date: "2026-12-25"}, now)
	if changed := d.SetExamsPreparedBulk([]int{e1}, true, now); changed != 1 || !d.Exams[0].Prepared {
		t.Fatalf("SetExamsPreparedBulk failed")
	}
	if removed := d.DeleteExamsBulk([]int{e1}, now); removed != 1 || len(d.Exams) != 0 {
		t.Fatalf("DeleteExamsBulk failed")
	}

	s1 := d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 25, Notes: "Old", CompletedAt: now}, now)
	if !d.UpdateStudySessionByID(s1, StudySessionInput{Subject: "Physics", Minutes: 45, Notes: "Updated"}, now) {
		t.Fatalf("UpdateStudySessionByID failed")
	}
	if d.StudySessions[0].Subject != "Physics" || d.StudySessions[0].Minutes != 45 || d.StudySessions[0].Notes != "Updated" {
		t.Fatalf("unexpected updated study session: %+v", d.StudySessions[0])
	}
}

func TestGoalThresholdContinuousAndCustomScale5(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)

	yc100 := DefaultYearConfig("2026/2027")
	yc100.ApplyGradingScale(Scale100)
	d100 := NewEmptyDiary("Alex", DefaultSettings(now), yc100, now)
	d100.AddGrade(GradeInput{Subject: "CS", Value: 99, Weight: 1.0, Period: 2, Date: now}, now)
	d100.UpsertSubjectNote("CS", "", "", 100, 0, now)
	st100 := d100.SubjectStats(2, "", false, now)
	if len(st100) != 1 || st100[0].GoalMet || st100[0].GoalNeedTop != 1 {
		t.Fatalf("expected 99%% -> goal 100%% to need 1x 100%%, got met=%v need=%d", st100[0].GoalMet, st100[0].GoalNeedTop)
	}

	yc5 := DefaultYearConfig("2026/2027")
	yc5.Thresholds = [3]float64{2.50, 4.10, 4.80}
	if got := yc5.GoalThresholdHundredths(4); got != 410 {
		t.Fatalf("expected goal 4 threshold 410 with custom thresholds, got %d", got)
	}
	d5 := NewEmptyDiary("Alex", DefaultSettings(now), yc5, now)
	d5.AddGrade(GradeInput{Subject: "Math", Value: 4, Weight: 1.0, Period: 2, Date: now}, now)
	d5.UpsertSubjectNote("Math", "", "", 4, 0, now)
	st5 := d5.SubjectStats(2, "", false, now)
	if len(st5) != 1 || st5[0].GoalMet || st5[0].GoalNeedTop != 1 {
		t.Fatalf("expected avg 4.00 with custom threshold 4.10 to need 1x 5 for goal 4, got met=%v need=%d", st5[0].GoalMet, st5[0].GoalNeedTop)
	}
}

func TestNonDestructiveScaleAndPeriodSwitchingAndBuckets(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	yc100 := DefaultYearConfig("2026/2027")
	yc100.ApplyGradingScale(Scale100)
	d := NewEmptyDiary("Alex", DefaultSettings(now), yc100, now)
	d.AddGrade(GradeInput{Subject: "Math", Value: 92, Weight: 1, Period: 4, Date: now}, now)
	d.AddGrade(GradeInput{Subject: "Math", Value: 85, Weight: 1, Period: 3, Date: now}, now)
	d.UpsertSubjectNote("Math", "", "", 90, 4.0, now)

	d.UpdateActiveYearConfig(func(yc *YearConfig) {
		yc.ApplyGradingScale(Scale5)
		yc.PeriodMode = PeriodModeSemesters
	}, now)
	d.Normalize(now)

	if d.Grades[0].Value != 92 || d.Grades[0].Period != 4 || d.Grades[1].Value != 85 || d.Grades[1].Period != 3 {
		t.Fatalf("Normalize destructively modified grade values/periods: %+v", d.Grades)
	}

	dash := d.Dashboard(0, now, false)
	bucketTotal := 0
	for _, bk := range dash.Buckets {
		bucketTotal += bk.Count
	}
	if bucketTotal != dash.TotalGrades || bucketTotal != 2 {
		t.Fatalf("bucket sum (%d) must match TotalGrades (%d) after scale switch", bucketTotal, dash.TotalGrades)
	}

	rows := d.AnnualMatrix("", false)
	if len(rows) != 1 || !rows[0].HasAnnual || rows[0].YearWeighted != d.OverallAverage(0, false) {
		t.Fatalf("AnnualMatrix YearWeighted (%.2f) / HasAnnual (%v) diverged from OverallAverage (%.2f)", rows[0].YearWeighted, rows[0].HasAnnual, d.OverallAverage(0, false))
	}
	if annCG := AnnualCreditGPA(rows, d.ActiveYearConfig()); !annCG.Valid || annCG.CoveredSubjects != 1 {
		t.Fatalf("expected AnnualCreditGPA to include extra-period subject when HasAnnual=true: %+v", annCG)
	}

	d.UpdateActiveYearConfig(func(yc *YearConfig) {
		yc.ApplyGradingScale(Scale100)
		yc.PeriodMode = PeriodModeQuarters
	}, now)
	if avg := d.OverallAverage(0, false); avg != 88.5 {
		t.Fatalf("expected restored 100-point average 88.5, got %.2f", avg)
	}
}

func TestFrozenPeriodSnapshotImmutabilityBucketsAndScalePreservation(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	d.ActiveTimer = &TimerState{Running: true, Subject: "Physics", RemainingSec: 600}
	gID := d.AddGrade(GradeInput{Subject: "Physics", Value: 5, Weight: 1.0, Period: 1, Category: GradeCatTest, Date: now}, now)
	snap, ok := d.FreezePeriod(1, now)
	if !ok || snap.GradingScale != Scale5 || len(snap.Buckets) == 0 {
		t.Fatalf("expected frozen snapshot with scale5 and buckets, got ok=%v snap=%+v", ok, snap)
	}

	d.UpdateGradeByID(gID, GradeInput{Subject: "Physics", Value: 2, Weight: 1.0, Period: 1, Date: now}, now)
	d.AddGrade(GradeInput{Subject: "Physics", Value: 3, Weight: 1.0, Period: 1, Date: now}, now)
	d.UpdateActiveYearConfig(func(yc *YearConfig) {
		yc.ApplyGradingScale(Scale10)
	}, now)

	if avg := d.OverallAverage(1, false); avg != 5.0 {
		t.Fatalf("frozen period average must remain 5.00, got %.2f", avg)
	}
	effYC := d.EffectiveYearConfig(1)
	if effYC.GradingScale != Scale5 {
		t.Fatalf("EffectiveYearConfig(1) must preserve frozen Scale5, got %q", effYC.GradingScale)
	}
	stats := d.SubjectStats(1, "", false, now)
	if len(stats) != 1 || !stats[0].Frozen || stats[0].PeriodGrade != 5 || stats[0].Average != 5.0 {
		t.Fatalf("unexpected frozen period stats: %+v", stats)
	}
	dash := d.Dashboard(1, now, false)
	if !dash.PeriodFrozen || dash.OverallAvg != 5.0 || dash.TotalGrades != 1 {
		t.Fatalf("Dashboard(1) must reflect frozen period: %+v", dash)
	}
	bucketSum := 0
	for _, bk := range dash.Buckets {
		bucketSum += bk.Count
		if bk.Label == "5" && bk.Count != 1 {
			t.Fatalf("expected frozen bucket '5' count=1, got %+v", dash.Buckets)
		}
	}
	if bucketSum != dash.TotalGrades {
		t.Fatalf("frozen period bucket sum (%d) must match TotalGrades (%d)", bucketSum, dash.TotalGrades)
	}
	if cats := d.CategoryStats(1, "", false); len(cats) != 0 {
		t.Fatalf("expected CategoryStats to return nil for frozen period, got %+v", cats)
	}
	if wk := d.WeeklyAverages(1, "", 12, false); len(wk) != 0 {
		t.Fatalf("expected WeeklyAverages to return nil for frozen period, got %+v", wk)
	}

	// AnnualMatrix must not assign a fake 0 annual grade when only a mismatched-scale frozen period exists.
	rows := d.AnnualMatrix("", false)
	if len(rows) != 1 || rows[0].HasAnnual {
		t.Fatalf("expected HasAnnual=false for mismatched-scale frozen-only subject, got %+v", rows)
	}

	d.RenameSubject("Physics", "Applied Physics", now)
	if slices.Contains(d.UniqueSubjects(), "Physics") || !slices.Contains(d.UniqueSubjects(), "Applied Physics") {
		t.Fatalf("RenameSubject failed to update frozen snapshot subject: %v", d.UniqueSubjects())
	}
	if d.ActiveTimer.Subject != "Applied Physics" {
		t.Fatalf("RenameSubject failed to update ActiveTimer.Subject: got %q", d.ActiveTimer.Subject)
	}
}

func TestBellScheduleAndLiveLessonStatus(t *testing.T) {
	now := time.Date(2026, 12, 21, 8, 0, 0, 0, time.Local)
	cfg := DefaultSettings(now)
	cfg.LessonDurationMin = 50
	d := NewEmptyDiary("Alex", cfg, DefaultYearConfig("2026/2027"), now)
	d.AddLesson(LessonInput{Day: 0, StartTime: "8:30", Subject: "Mathematics", Room: "304", WeekParity: WeekAll}, now)
	d.AddLesson(LessonInput{Day: 0, StartTime: "09:25", Subject: "Physics", Room: "212", WeekParity: WeekEven}, now)
	d.AddLesson(LessonInput{Day: 0, StartTime: "09:25", Subject: "CS", Room: "401", WeekParity: WeekOdd}, now)
	d.AddLesson(LessonInput{Day: 0, StartTime: "16:00", Subject: "Club", Room: "105", WeekParity: WeekAll}, now)
	// Back-to-back lesson (0-minute break after Club 16:00-16:50).
	d.AddLesson(LessonInput{Day: 0, StartTime: "16:50", Subject: "Chess", Room: "106", WeekParity: WeekAll}, now)

	if d.Schedule[0].StartTime != "08:30" {
		t.Fatalf("expected AddLesson to canonicalize '8:30' -> '08:30', got %q", d.Schedule[0].StartTime)
	}
	if got := d.LessonEndTime("08:30"); got != "09:15" {
		t.Fatalf("expected BellSchedule end time 09:15, got %q", got)
	}
	if got := d.LessonEndTime("16:00"); got != "16:50" {
		t.Fatalf("expected fallback LessonDurationMin end time 16:50, got %q", got)
	}
	if num := d.LessonBellNumber("08:30"); num != 1 {
		t.Fatalf("expected LessonBellNumber('08:30') = 1, got %d", num)
	}
	if num := d.LessonBellNumber("16:00"); num != 0 {
		t.Fatalf("expected LessonBellNumber('16:00') = 0, got %d", num)
	}

	mon := func(h, m int) time.Time {
		return time.Date(2026, 12, 21, h, m, 0, 0, time.Local)
	}

	if st := d.LiveLessonStatus(mon(8, 0)); st.State != LiveLessonUpcoming || st.MinutesLeft != 30 || st.NextStartsIn != 30 ||
		st.NextLesson.Subject != "Mathematics" || st.NextLessonNumber != 1 || st.CurrentLessonNumber != 0 {
		t.Fatalf("unexpected upcoming status: %+v", st)
	}
	if st := d.LiveLessonStatus(mon(8, 50)); st.State != LiveLessonInClass ||
		st.CurrentLesson.Subject != "Mathematics" || st.CurrentLessonNumber != 1 || st.MinutesLeft != 25 ||
		st.NextLesson == nil || st.NextLesson.Subject != "Physics" || st.NextLessonNumber != 2 || st.NextStartsIn != 35 {
		t.Fatalf("unexpected in_class status: %+v", st)
	}
	if st := d.LiveLessonStatus(mon(9, 18)); st.State != LiveLessonBreak || st.MinutesLeft != 7 || st.NextStartsIn != 7 ||
		st.NextLesson.Subject != "Physics" || st.NextLessonNumber != 2 || st.CurrentLessonNumber != 0 {
		t.Fatalf("unexpected break status: %+v", st)
	}
	if st := d.LiveLessonStatus(mon(16, 46)); st.State != LiveLessonInClass ||
		st.CurrentLesson.Subject != "Club" || st.NextLesson == nil || st.NextLesson.Subject != "Chess" || st.NextStartsIn != 4 {
		t.Fatalf("unexpected back-to-back lesson status: %+v", st)
	}
	sun := time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local)
	if st := d.LiveLessonStatus(sun); st.State != LiveLessonNone {
		t.Fatalf("expected no live lesson on Sunday, got %+v", st)
	}
}

func TestHomeworkSubtasksEditMoveAndRecurrence(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)

	hwID := d.AddHomework(HomeworkInput{
		Subject: "Mathematics", Task: "Practice sheet", DueDate: "2026-12-18",
		Priority: true, Recurrence: RecurrenceWeekdays,
	}, now)
	s1, ok1 := d.AddSubtask(hwID, "Part A", now)
	s2, ok2 := d.AddSubtask(hwID, "Part B", now)
	if !ok1 || !ok2 {
		t.Fatalf("failed to add subtasks")
	}

	if !d.UpdateSubtaskTitle(hwID, s2, "Part B (updated)", now) {
		t.Fatalf("UpdateSubtaskTitle failed")
	}
	if !d.MoveSubtask(hwID, s2, -1, now) {
		t.Fatalf("MoveSubtask up failed")
	}
	if d.MoveSubtask(hwID, s2, -1, now) {
		t.Fatalf("MoveSubtask past top should return false")
	}
	hw, _ := d.GetHomeworkByID(hwID)
	if hw.Subtasks[0].ID != s2 || hw.Subtasks[0].Title != "Part B (updated)" {
		t.Fatalf("unexpected reordered/renamed subtasks: %+v", hw.Subtasks)
	}

	d.ToggleSubtask(hwID, s1, now)
	if res := d.FilterHomeworks("updated", true); len(res) != 1 || res[0].ID != hwID {
		t.Fatalf("expected subtask search match, got %+v", res)
	}

	hist := NewHistory(10)
	hist.PushLabeled(d, "Complete recurring HW", now)
	ok, spawned, newID := d.ToggleHomeworkByID(hwID, now)
	if !ok || !spawned || newID == 0 {
		t.Fatalf("expected recurring HW completion to spawn next occurrence")
	}
	nextHW, found := d.GetHomeworkByID(newID)
	if !found || nextHW.DueDate != "2026-12-21" || nextHW.Done || len(nextHW.Subtasks) != 2 || nextHW.Subtasks[0].Done {
		t.Fatalf("unexpected spawned recurring HW: %+v", nextHW)
	}

	d.ToggleHomeworkByID(hwID, now)
	_, spawnedAgain, _ := d.ToggleHomeworkByID(hwID, now)
	if spawnedAgain || len(d.Homeworks) != 2 {
		t.Fatalf("re-completing recurring HW must not duplicate existing next occurrence: count=%d", len(d.Homeworks))
	}

	if next := NextRecurrenceDate("2026-11-27", RecurrenceWeekly, now); next != "2026-12-25" {
		t.Fatalf("expected overdue weekly HW to advance to 2026-12-25, got %q", next)
	}

	prev, okUndo := hist.Undo(d, now)
	if !okUndo || len(prev.Homeworks) != 1 || prev.Homeworks[0].Done {
		t.Fatalf("single Undo must revert recurring HW completion + spawn: %+v", prev.Homeworks)
	}
}

func TestStudyHeatmapAcrossYearBoundary(t *testing.T) {
	now := time.Date(2027, 1, 3, 12, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 45, CompletedAt: time.Date(2026, 12, 31, 18, 0, 0, 0, time.Local)}, now)
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 30, CompletedAt: time.Date(2027, 1, 2, 10, 0, 0, 0, time.Local)}, now)

	hm := d.StudyHeatmap(now, 4, "")
	if hm.ActiveDays != 2 || hm.TotalMinutes != 75 || hm.MaxMinutes != 45 {
		t.Fatalf("unexpected year-boundary StudyHeatmap totals: %+v", hm)
	}
}

func TestMonthCalendarSpringDSTIncludesLastWeek(t *testing.T) {
	if loc, err := time.LoadLocation("Europe/Berlin"); err == nil {
		oldLocal := time.Local
		time.Local = loc
		defer func() { time.Local = oldLocal }()
	}
	now := time.Date(2026, 3, 15, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2025/2026"), now)
	cal := d.MonthCalendar(2026, time.March, now)
	if len(cal.Weeks) != 6 {
		t.Fatalf("expected March 2026 to have 6 calendar weeks, got %d", len(cal.Weeks))
	}
}

func TestRemarksAttendanceConfigurableWarnThresholdAndNormalizeIDs(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	d.Grades = []Grade{
		{ID: 1, AcademicYear: "", Subject: "Physics", Value: 5, Weight: 1, Period: 2, Date: now},
		{ID: 1, AcademicYear: "", Subject: "Physics", Value: 4, Weight: 1, Period: 2, Date: now},
	}
	d.Normalize(now)
	if d.Grades[0].ID == d.Grades[1].ID {
		t.Fatalf("Normalize must deduplicate colliding grade IDs")
	}

	avgBefore := d.OverallAverage(2, false)
	remID := d.AddRemark(RemarkInput{Subject: "Physics", Period: 2, Text: "Forgot notebook", Date: now}, now)
	d.AddAttendance(AttendanceInput{Subject: "Physics", Kind: AttendAbsent, Lessons: 3, Period: 2, Reason: "Skipped", Date: now}, now)

	if got := d.OverallAverage(2, false); got != avgBefore {
		t.Fatalf("remarks and attendance must never affect OverallAverage")
	}
	d.ToggleRemarkResolvedByID(remID, now)
	if d.ActiveRemarkCount(2) != 0 || d.RemarkCount(2) != 1 {
		t.Fatalf("expected 0 active / 1 total remarks after resolve")
	}
	if att := d.AttendanceAnalyticsWithThreshold(2, 3); att.WarningSubjects != 1 {
		t.Fatalf("expected warning at threshold 3: %+v", att)
	}
	if att := d.AttendanceAnalyticsWithThreshold(2, 5); att.WarningSubjects != 0 {
		t.Fatalf("expected no warning at threshold 5: %+v", att)
	}
}

// ── Performance Benchmarks (go test -bench=. ./internal/domain) ──────────────

func newLargeBenchmarkDiary(gradeCount, sessionCount int) (*Diary, time.Time) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Bench", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	subjects := []string{"Mathematics", "Physics", "Computer Science", "Literature", "History", "Chemistry", "Biology", "English"}
	cats := []string{GradeCatHW, GradeCatClasswork, GradeCatQuiz, GradeCatTest}

	for i := range gradeCount {
		subj := subjects[i%len(subjects)]
		val := 2 + (i % 4)
		weight := []float64{0.5, 1.0, 1.5, 2.0}[i%4]
		period := 1 + (i % 4)
		d.AddGrade(GradeInput{
			Subject: subj, Value: val, Weight: weight, Period: period,
			Category: cats[i%len(cats)], Comment: "Benchmark grade",
			Date: now.AddDate(0, 0, -(i % 120)), Draft: i%17 == 0,
		}, now)
	}
	for i := range 40 {
		subj := subjects[i%len(subjects)]
		d.AddHomework(HomeworkInput{
			Subject: subj, Task: fmt.Sprintf("Task #%d", i),
			DueDate: now.AddDate(0, 0, (i%10)-3).Format("2006-01-02"), Priority: i%3 == 0,
		}, now)
	}
	for i := range sessionCount {
		subj := subjects[i%len(subjects)]
		d.AddStudySession(StudySessionInput{
			Subject: subj, Minutes: 25 + (i%3)*25, Notes: "Pomodoro",
			CompletedAt: now.AddDate(0, 0, -(i % 90)),
		}, now)
	}
	return d, now
}

func BenchmarkSubjectStats2000Grades(b *testing.B) {
	d, now := newLargeBenchmarkDiary(2000, 400)
	b.ResetTimer()
	for range b.N {
		_ = d.SubjectStats(0, "", false, now)
	}
}

func BenchmarkAnnualMatrix2000Grades(b *testing.B) {
	d, _ := newLargeBenchmarkDiary(2000, 400)
	b.ResetTimer()
	for range b.N {
		_ = d.AnnualMatrix("", false)
	}
}

func BenchmarkDashboard2000Grades(b *testing.B) {
	d, now := newLargeBenchmarkDiary(2000, 500)
	b.ResetTimer()
	for range b.N {
		_ = d.Dashboard(0, now, false)
	}
}

func BenchmarkSmartQueueAndHeatmap(b *testing.B) {
	d, now := newLargeBenchmarkDiary(1000, 500)
	b.ResetTimer()
	for range b.N {
		_ = d.SmartQueue(0, false, now)
		_ = d.StudyHeatmap(now, 12, "")
	}
}
