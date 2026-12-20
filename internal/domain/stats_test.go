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

	// 1. 100-point percentage scale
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

	// 2. 4.0 GPA / ECTS letter scale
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

	// 3. 10-point and 12-point scales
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

func TestCreditWeightedGPAAndPeriodWeightsAndMixedScaleMatrix(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	yc := DefaultYearConfig("2026/2027")
	yc.ApplyGradingScale(ScaleGPA4)
	yc.PeriodWeights = [4]float64{1.0, 2.0, 1.0, 1.0}

	d := NewEmptyDiary("Alex", DefaultSettings(now), yc, now)
	// Math: avg 4.0, 6 ECTS; History: avg 2.0, 2 ECTS -> Credit GPA = (4*6 + 2*2) / 8 = 3.50 (tier 3).
	d.AddGrade(GradeInput{Subject: "Math", Value: 4, Weight: 1, Period: 1, Date: now}, now)
	d.AddGrade(GradeInput{Subject: "History", Value: 2, Weight: 1, Period: 1, Date: now}, now)
	d.UpsertSubjectNote("Math", "Dr. A", "", 4, 6.0, now)
	d.UpsertSubjectNote("History", "Dr. B", "", 3, 2.0, now)

	dash := d.Dashboard(0, now, false)
	if !dash.HasCreditGPA || math.Abs(dash.CreditGPA-3.50) > 0.001 || dash.CreditGPATier != 3 || dash.TotalCredits != 8.0 {
		t.Fatalf("unexpected credit-weighted GPA: %+v", dash)
	}

	// PeriodWeights test: History has P1=2 (weight 1.0) and P2=4 (weight 2.0) -> weighted annual avg = (2*1 + 4*2)/3 = 3.33 -> grade 3 (B).
	d.AddGrade(GradeInput{Subject: "History", Value: 4, Weight: 1, Period: 2, Date: now}, now)
	rows := d.AnnualMatrix("History", false)
	if len(rows) != 1 || math.Abs(rows[0].AnnualAvg-10.0/3.0) > 0.01 || rows[0].AnnualGrade != 3 {
		t.Fatalf("expected period-weighted annual avg 3.33 (grade 3), got %+v", rows)
	}

	// Mixed scales in AnnualMatrix: freeze P1 under GPA4, then switch year to Scale10 and add P2=9.
	if _, ok := d.FreezePeriod(1, now); !ok {
		t.Fatalf("FreezePeriod(1) failed")
	}
	d.UpdateActiveYearConfig(func(y *YearConfig) {
		y.ApplyGradingScale(Scale10)
	}, now)
	d.AddGrade(GradeInput{Subject: "Math", Value: 9, Weight: 1, Period: 2, Date: now}, now)
	mixedRows := d.AnnualMatrix("Math", false)
	if len(mixedRows) != 1 || mixedRows[0].Periods[0].GradingScale != ScaleGPA4 || mixedRows[0].Periods[1].GradingScale != Scale10 || mixedRows[0].AnnualGrade != 9 {
		t.Fatalf("mixed-scale AnnualMatrix failed to isolate incompatible frozen period: %+v", mixedRows)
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
	if len(rows) != 1 || rows[0].YearWeighted != d.OverallAverage(0, false) {
		t.Fatalf("AnnualMatrix YearWeighted (%.2f) diverged from OverallAverage (%.2f)", rows[0].YearWeighted, d.OverallAverage(0, false))
	}

	d.UpdateActiveYearConfig(func(yc *YearConfig) {
		yc.ApplyGradingScale(Scale100)
		yc.PeriodMode = PeriodModeQuarters
	}, now)
	if avg := d.OverallAverage(0, false); avg != 88.5 {
		t.Fatalf("expected restored 100-point average 88.5, got %.2f", avg)
	}
}

func TestFrozenPeriodSnapshotImmutabilityAndScalePreservation(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	gID := d.AddGrade(GradeInput{Subject: "Physics", Value: 5, Weight: 1.0, Period: 1, Date: now}, now)
	snap, ok := d.FreezePeriod(1, now)
	if !ok || snap.GradingScale != Scale5 {
		t.Fatalf("expected frozen snapshot with scale5, got ok=%v snap=%+v", ok, snap)
	}

	d.UpdateGradeByID(gID, GradeInput{Subject: "Physics", Value: 2, Weight: 1.0, Period: 1, Date: now}, now)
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
	if !dash.PeriodFrozen || dash.OverallAvg != 5.0 {
		t.Fatalf("Dashboard(1) must reflect frozen period: %+v", dash)
	}

	d.RenameSubject("Physics", "Applied Physics", now)
	if slices.Contains(d.UniqueSubjects(), "Physics") || !slices.Contains(d.UniqueSubjects(), "Applied Physics") {
		t.Fatalf("RenameSubject failed to update frozen snapshot subject: %v", d.UniqueSubjects())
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

	if d.Schedule[0].StartTime != "08:30" {
		t.Fatalf("expected AddLesson to canonicalize '8:30' -> '08:30', got %q", d.Schedule[0].StartTime)
	}
	if got := d.LessonEndTime("08:30"); got != "09:15" {
		t.Fatalf("expected BellSchedule end time 09:15, got %q", got)
	}
	if got := d.LessonEndTime("16:00"); got != "16:50" {
		t.Fatalf("expected fallback LessonDurationMin end time 16:50, got %q", got)
	}

	mon := func(h, m int) time.Time {
		return time.Date(2026, 12, 21, h, m, 0, 0, time.Local)
	}

	if st := d.LiveLessonStatus(mon(8, 0)); st.State != LiveLessonUpcoming || st.MinutesLeft != 30 || st.NextLesson.Subject != "Mathematics" {
		t.Fatalf("unexpected upcoming status: %+v", st)
	}
	if st := d.LiveLessonStatus(mon(8, 50)); st.State != LiveLessonInClass || st.CurrentLesson.Subject != "Mathematics" || st.MinutesLeft != 25 || st.NextLesson == nil || st.NextLesson.Subject != "Physics" {
		t.Fatalf("unexpected in_class status: %+v", st)
	}
	if st := d.LiveLessonStatus(mon(9, 18)); st.State != LiveLessonBreak || st.MinutesLeft != 7 || st.NextLesson.Subject != "Physics" {
		t.Fatalf("unexpected break status: %+v", st)
	}
	sun := time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local)
	if st := d.LiveLessonStatus(sun); st.State != LiveLessonNone {
		t.Fatalf("expected no live lesson on Sunday, got %+v", st)
	}
}

func TestHomeworkSubtasksEditMoveAndRecurrence(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.Local) // Friday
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

	// Edit title and reorder subtasks.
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

func TestMultiYearIsolationPrimaryYearArchiveRenameAndPeriodModes(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	cfg := DefaultSettings(now)
	cfg.ActiveYear = "2025/2026"
	cfg.PrimaryYear = "2025/2026"
	ycOld := DefaultYearConfig("2025/2026")
	ycOld.PeriodMode = PeriodModeTrimesters
	d := NewEmptyDiary("Alex", cfg, ycOld, now)

	d.AddGrade(GradeInput{Subject: "Physics", Value: 5, Weight: 1.0, Period: 1, Comment: "T1", Date: now.AddDate(-1, 0, 0)}, now)
	d.AddGrade(GradeInput{Subject: "Physics", Value: 4, Weight: 1.0, Period: 2, Comment: "T2", Date: now.AddDate(-1, 0, 0)}, now)
	d.AddRemark(RemarkInput{Subject: "Physics", Period: 1, Text: "Old remark", Date: now.AddDate(-1, 0, 0)}, now)
	d.AddAttendance(AttendanceInput{Subject: "Physics", Kind: AttendAbsent, Lessons: 2, Period: 1, Reason: "Old absence", Date: now.AddDate(-1, 0, 0)}, now)
	d.UpsertSubjectNote("Physics", "Old Teacher", "Old note", 5, 4.0, now)
	if _, ok := d.FreezePeriod(1, now); !ok {
		t.Fatalf("FreezePeriod(1) failed for 2025/2026")
	}
	if _, ok := d.FreezePeriod(4, now); ok {
		t.Fatalf("trimester mode must reject period 4")
	}

	d.AddAcademicYear("2027/2028", false, now)
	if !d.IsPrimaryYear() || d.Dashboard(0, now, false).IsArchiveYear {
		t.Fatalf("pre-registering a future year must not turn current PrimaryYear into archive")
	}

	d.SetActiveYear("2026/2027", now)
	d.UpdateActiveYearConfig(func(yc *YearConfig) {
		yc.ApplyGradingScale(Scale10)
		yc.PeriodMode = PeriodModeQuarters
	}, now)
	d.AddGrade(GradeInput{Subject: "Physics", Value: 9, Weight: 1.0, Period: 1, Comment: "New Q1", Date: now}, now)
	d.AddHomework(HomeworkInput{Subject: "Physics", Task: "Current HW", DueDate: "2026-12-20"}, now)
	d.UpsertSubjectNote("Physics", "New Teacher", "Current note", 9, 5.0, now)

	if got := d.OverallAverage(0, false); got != 9.0 {
		t.Fatalf("expected isolated 2026/2027 avg 9.0, got %.2f", got)
	}
	if d.RemarkCount(0) != 0 || d.UnexcusedAttendanceCount(0) != 0 || d.ActiveYearSnapshotsCount() != 0 {
		t.Fatalf("2026/2027 should not see 2025/2026 remarks/attendance/snapshots")
	}

	d.SetActiveYear("2025/2026", now)
	if yc := d.ActiveYearConfig(); yc.GradingScale != Scale5 || yc.PeriodMode != PeriodModeTrimesters {
		t.Fatalf("expected 2025/2026 to keep its own YearConfig, got %+v", yc)
	}
	dashArch := d.Dashboard(0, now, false)
	if !dashArch.IsArchiveYear || dashArch.ActiveHW != 0 || len(dashArch.SmartQueue) != 0 {
		t.Fatalf("archive year dashboard should hide current operational HW/SmartQueue: %+v", dashArch)
	}
	d.RenameSubject("Physics", "Old Physics", now)
	if d.Homeworks[0].Subject != "Physics" {
		t.Fatalf("renaming subject in archive year must not modify primary year's homework")
	}
	if note, ok := d.GetSubjectNote("Old Physics"); !ok || note.Teacher != "Old Teacher" || note.Credits != 4.0 {
		t.Fatalf("archive note/credits should be renamed independently")
	}
}

func TestStudyHeatmapAcrossYearBoundary(t *testing.T) {
	now := time.Date(2027, 1, 3, 12, 0, 0, 0, time.Local) // Sunday Jan 3, 2027
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 45, CompletedAt: time.Date(2026, 12, 31, 18, 0, 0, 0, time.Local)}, now)
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 30, CompletedAt: time.Date(2027, 1, 2, 10, 0, 0, 0, time.Local)}, now)

	hm := d.StudyHeatmap(now, 4, "")
	if hm.ActiveDays != 2 || hm.TotalMinutes != 75 || hm.MaxMinutes != 45 {
		t.Fatalf("unexpected year-boundary StudyHeatmap totals: %+v", hm)
	}
	foundDec31, foundJan2 := false, false
	for _, col := range hm.Columns {
		for _, cell := range col {
			if cell.Date == "2026-12-31" && cell.Minutes == 45 {
				foundDec31 = true
			}
			if cell.Date == "2027-01-02" && cell.Minutes == 30 {
				foundJan2 = true
			}
		}
	}
	if !foundDec31 || !foundJan2 {
		t.Fatalf("StudyHeatmap missed year-boundary sessions: dec31=%v jan2=%v", foundDec31, foundJan2)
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
		t.Fatalf("expected March 2026 to have 6 calendar weeks (including Mar 30-31 across spring DST), got %d", len(cal.Weeks))
	}
	foundMar31 := false
	for _, wk := range cal.Weeks {
		for _, day := range wk {
			if day.Date == "2026-03-31" && day.InMonth {
				foundMar31 = true
			}
		}
	}
	if !foundMar31 {
		t.Fatalf("March 31, 2026 missing from MonthCalendar grid")
	}
}

func TestStudyAnalyticsGeneralSessionEmptySubject(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	d.AddStudySession(StudySessionInput{Subject: "", Minutes: 25, Notes: "Pomodoro", CompletedAt: now}, now)
	if len(d.UniqueSubjects()) != 0 {
		t.Fatalf("general study session must not pollute UniqueSubjects: %v", d.UniqueSubjects())
	}
	summary := d.StudyAnalytics(now)
	if len(summary.BySubject) != 1 || summary.BySubject[0].Subject != "" || summary.BySubject[0].Minutes != 25 {
		t.Fatalf("expected empty Subject for general study session in StudyAnalytics, got %+v", summary.BySubject)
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

func TestScheduleConflictsOverloadsAndHistoryBellsDiff(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	d.AddLesson(LessonInput{Day: 0, StartTime: "08:30", Subject: "CS", Room: "401", WeekParity: WeekOdd}, now)
	d.AddLesson(LessonInput{Day: 0, StartTime: "08:30", Subject: "Physics Lab", Room: "214", WeekParity: WeekEven}, now)
	if len(d.ScheduleConflicts()) != 0 {
		t.Fatalf("odd/even bi-weekly lessons should not conflict")
	}
	d.AddLesson(LessonInput{Day: 0, StartTime: "08:30", Subject: "Mathematics", Room: "304", WeekParity: WeekAll}, now)
	if len(d.ScheduleConflicts()) != 2 {
		t.Fatalf("expected 2 schedule conflicts")
	}

	h := NewHistory(10)
	h.PushLabeled(d, "Added bell slot", now)
	d.UpsertBellSlot(8, "15:10", "15:55", now)
	entries := h.UndoEntries(d, 5)
	if len(entries) != 1 || entries[0].Diff.BellsDelta != -1 {
		t.Fatalf("expected BellsDelta=-1 in undo diff, got %+v", entries[0].Diff)
	}

	beforeAddYear := d.Clone()
	d.AddAcademicYear("2028/2029", false, now)
	diffY := DiffDiaries(beforeAddYear, d)
	if diffY.YearsDelta != 1 || diffY.SettingsChanged {
		t.Fatalf("unexpected diff for non-active year add: %+v", diffY)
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
