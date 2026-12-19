package domain

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestGradingScalesExactMathAndFormatting(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)

	// 1. 100-point percentage scale
	cfg100 := DefaultSettings()
	cfg100.ApplyGradingScale(Scale100)
	if v, ok := ParseGradeValue("92%", Scale100); !ok || v != 92 {
		t.Fatalf("expected ParseGradeValue('92%%', Scale100) = 92, got %d ok=%v", v, ok)
	}
	if got := FormatGradeValue(92, Scale100); got != "92%" {
		t.Fatalf("expected '92%%', got %q", got)
	}
	if got := PeriodGrade(8950, 100, cfg100); got != 90 {
		t.Fatalf("expected exact half-up rounding 89.5 -> 90, got %d", got)
	}
	if tier := ScaleTierFromWeighted(8950, 100, cfg100); tier != 2 {
		t.Fatalf("89.50 must stay tier 2 below 90.00 threshold, got %d", tier)
	}
	rep100 := SolvePeriodScenarios(8000, 100, 3, cfg100, 2, 1.0)
	if !rep100.Reachable || len(rep100.Scenarios) == 0 {
		t.Fatalf("expected reachable 100-point scenarios: %+v", rep100)
	}

	// 2. 4.0 GPA / ECTS letter scale
	cfgGPA := DefaultSettings()
	cfgGPA.ApplyGradingScale(ScaleGPA4)
	if v, ok := ParseGradeValue("A", ScaleGPA4); !ok || v != 4 {
		t.Fatalf("expected A -> 4, got %d ok=%v", v, ok)
	}
	if v, ok := ParseGradeValue("f", ScaleGPA4); !ok || v != 0 {
		t.Fatalf("expected f -> 0, got %d ok=%v", v, ok)
	}
	if got := FormatGradeValue(3, ScaleGPA4); got != "B" {
		t.Fatalf("expected 3 -> 'B', got %q", got)
	}
	dGPA := NewEmptyDiary("Alex", cfgGPA)
	dGPA.AddGrade("CS", 4, 1.0, 2, "Project", now, false)
	dGPA.AddGrade("CS", 3, 1.0, 2, "Quiz", now, false)
	statsGPA := dGPA.SubjectStats(2, "", false, now)
	if len(statsGPA) != 1 || statsGPA[0].PeriodGrade != 4 || statsGPA[0].Tier != 3 {
		t.Fatalf("expected 3.50 GPA -> A (4, tier 3), got %+v", statsGPA)
	}

	// 3. 10-point and 12-point scales
	for _, sc := range []string{Scale10, Scale12} {
		cfg := DefaultSettings()
		cfg.ApplyGradingScale(sc)
		spec := cfg.ScaleSpec()
		if !cfg.ValidThresholds() {
			t.Fatalf("default thresholds invalid for scale %s", sc)
		}
		if _, ok := ParseGradeValue(fmt.Sprintf("%d", spec.Max+1), sc); ok {
			t.Fatalf("expected out-of-range value to fail for scale %s", sc)
		}
		rep := SolvePeriodScenarios(spec.QuickMarks[1]*200, 200, 3, cfg, 5, 1.0)
		if !rep.Reachable || len(rep.Scenarios) == 0 {
			t.Fatalf("expected reachable scenarios for scale %s: %+v", sc, rep)
		}
	}
}

func TestBellScheduleAndLiveLessonStatus(t *testing.T) {
	cfg := DefaultSettings()
	cfg.LessonDurationMin = 50
	d := NewEmptyDiary("Alex", cfg)
	// Monday (2026-12-21 is ISO week 52 -> Even).
	d.AddLesson(0, "08:30", "Mathematics", "304", WeekAll)
	d.AddLesson(0, "09:25", "Physics", "212", WeekEven)
	d.AddLesson(0, "09:25", "CS", "401", WeekOdd)
	d.AddLesson(0, "16:00", "Club", "105", WeekAll) // not in BellSchedule -> uses LessonDurationMin=50

	if got := d.LessonEndTime("08:30"); got != "09:15" {
		t.Fatalf("expected BellSchedule end time 09:15, got %q", got)
	}
	if got := d.LessonEndTime("16:00"); got != "16:50" {
		t.Fatalf("expected fallback LessonDurationMin end time 16:50, got %q", got)
	}

	mon := func(h, m int) time.Time {
		return time.Date(2026, 12, 21, h, m, 0, 0, time.Local)
	}

	// 08:00 -> upcoming (30 min before 08:30)
	if st := d.LiveLessonStatus(mon(8, 0)); st.State != LiveLessonUpcoming || st.MinutesLeft != 30 || st.NextLesson.Subject != "Mathematics" {
		t.Fatalf("unexpected upcoming status: %+v", st)
	}
	// 08:50 -> in_class (25 min left, next is Physics on Even week)
	if st := d.LiveLessonStatus(mon(8, 50)); st.State != LiveLessonInClass || st.CurrentLesson.Subject != "Mathematics" || st.MinutesLeft != 25 || st.NextLesson == nil || st.NextLesson.Subject != "Physics" {
		t.Fatalf("unexpected in_class status: %+v", st)
	}
	// 09:18 -> break (7 min until Physics at 09:25)
	if st := d.LiveLessonStatus(mon(9, 18)); st.State != LiveLessonBreak || st.MinutesLeft != 7 || st.NextLesson.Subject != "Physics" {
		t.Fatalf("unexpected break status: %+v", st)
	}
	// Sunday -> none
	sun := time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local)
	if st := d.LiveLessonStatus(sun); st.State != LiveLessonNone {
		t.Fatalf("expected no live lesson on Sunday, got %+v", st)
	}
}

func TestHomeworkSubtasksAndRecurrenceAtomicSpawn(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.Local) // Friday
	d := NewEmptyDiary("Alex", DefaultSettings())

	hwID := d.AddHomeworkWithRecurrence("Mathematics", "Practice sheet", "2026-12-18", true, RecurrenceWeekdays)
	s1, ok1 := d.AddSubtask(hwID, "Part A")
	_, ok2 := d.AddSubtask(hwID, "Part B")
	if !ok1 || !ok2 {
		t.Fatalf("failed to add subtasks")
	}
	d.ToggleSubtask(hwID, s1)

	// Subtask titles must be searchable via FilterHomeworks.
	if res := d.FilterHomeworks("Part B", true); len(res) != 1 || res[0].ID != hwID {
		t.Fatalf("expected subtask search match, got %+v", res)
	}

	h, _ := d.GetHomeworkByID(hwID)
	done, total := h.SubtaskProgress()
	if done != 1 || total != 2 {
		t.Fatalf("expected subtask progress 1/2, got %d/%d", done, total)
	}

	// Completing Friday weekdays-recurring HW must spawn Monday 2026-12-21 with reset subtasks.
	hist := NewHistory(10)
	hist.PushLabeled(d, "Complete recurring HW")
	ok, spawned, newID := d.ToggleHomeworkByID(hwID, now)
	if !ok || !spawned || newID == 0 {
		t.Fatalf("expected recurring HW completion to spawn next occurrence")
	}
	nextHW, found := d.GetHomeworkByID(newID)
	if !found || nextHW.DueDate != "2026-12-21" || nextHW.Done || len(nextHW.Subtasks) != 2 || nextHW.Subtasks[0].Done {
		t.Fatalf("unexpected spawned recurring HW: %+v", nextHW)
	}

	// Single Undo must revert both completion and spawned occurrence.
	prev, okUndo := hist.Undo(d)
	if !okUndo || len(prev.Homeworks) != 1 || prev.Homeworks[0].Done {
		t.Fatalf("single Undo must revert recurring HW completion + spawn: %+v", prev.Homeworks)
	}
}

func TestMultiYearIsolationAndPeriodModes(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	cfg := DefaultSettings()
	cfg.PeriodMode = PeriodModeTrimesters
	cfg.ActiveYear = "2025/2026"
	d := NewEmptyDiary("Alex", cfg)

	d.AddGrade("Physics", 5, 1.0, 1, "T1", now.AddDate(-1, 0, 0), false)
	d.AddGrade("Physics", 4, 1.0, 2, "T2", now.AddDate(-1, 0, 0), false)
	d.AddRemark("Physics", 1, "Old remark", now.AddDate(-1, 0, 0))
	d.AddAttendance("Physics", AttendAbsent, 2, 1, "Old absence", now.AddDate(-1, 0, 0))
	if _, ok := d.FreezePeriod(1, now); !ok {
		t.Fatalf("FreezePeriod(1) failed for 2025/2026")
	}
	if _, ok := d.FreezePeriod(4, now); ok {
		t.Fatalf("trimester mode must reject period 4")
	}

	// Switch to 2026/2027 -> old year records must be completely isolated.
	d.SetActiveYear("2026/2027")
	d.AddGrade("Physics", 3, 1.0, 1, "New T1", now, false)

	if got := d.OverallAverage(0, false); got != 3.0 {
		t.Fatalf("expected isolated 2026/2027 avg 3.0, got %.2f", got)
	}
	if d.RemarkCount(0) != 0 || d.UnexcusedAttendanceCount(0) != 0 || d.ActiveYearSnapshotsCount() != 0 {
		t.Fatalf("2026/2027 should not see 2025/2026 remarks/attendance/snapshots")
	}

	rows := d.AnnualMatrix("", false)
	if len(rows) != 1 || rows[0].PeriodCount != 3 || rows[0].Periods[0].Frozen {
		t.Fatalf("expected 3-period unfrozen matrix for 2026/2027: %+v", rows)
	}

	// Switch back to 2025/2026 -> frozen T1 snapshot must still be intact.
	d.SetActiveYear("2025/2026")
	rowsOld := d.AnnualMatrix("", false)
	if len(rowsOld) != 1 || !rowsOld[0].Periods[0].Frozen || rowsOld[0].Periods[0].PeriodGrade != 5 {
		t.Fatalf("expected frozen T1 snapshot intact for 2025/2026: %+v", rowsOld)
	}

	summaries := d.YearSummaries(false)
	if len(summaries) != 2 {
		t.Fatalf("expected 2 academic year summaries, got %+v", summaries)
	}
}

func TestRemarksAttendanceIsolationAndNormalizeIDs(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings())
	d.Grades = []Grade{
		{ID: 1, AcademicYear: d.ActiveYear(), Subject: "Physics", Value: 5, Weight: 1, Period: 2, Date: now},
		{ID: 1, AcademicYear: d.ActiveYear(), Subject: "Physics", Value: 4, Weight: 1, Period: 2, Date: now},
	}
	d.Normalize()
	if d.Grades[0].ID == d.Grades[1].ID {
		t.Fatalf("Normalize must deduplicate colliding grade IDs")
	}

	avgBefore := d.OverallAverage(2, false)
	remID := d.AddRemark("Physics", 2, "Forgot notebook", now)
	d.AddAttendance("Physics", AttendAbsent, 3, 2, "Skipped", now)

	if got := d.OverallAverage(2, false); got != avgBefore {
		t.Fatalf("remarks and attendance must never affect OverallAverage")
	}
	d.ToggleRemarkResolvedByID(remID)
	if d.ActiveRemarkCount(2) != 0 || d.RemarkCount(2) != 1 {
		t.Fatalf("expected 0 active / 1 total remarks after resolve")
	}

	att := d.AttendanceAnalytics(2)
	if att.WarningSubjects != 1 || att.AbsentLessons != 3 {
		t.Fatalf("expected unexcused absence warning at 3 lessons: %+v", att)
	}
}

func TestScheduleConflictsOverloadsAndHistoryBellsDiff(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings())
	d.AddLesson(0, "08:30", "CS", "401", WeekOdd)
	d.AddLesson(0, "08:30", "Physics Lab", "214", WeekEven)
	if len(d.ScheduleConflicts()) != 0 {
		t.Fatalf("odd/even bi-weekly lessons should not conflict")
	}
	d.AddLesson(0, "08:30", "Mathematics", "304", WeekAll)
	if len(d.ScheduleConflicts()) != 2 {
		t.Fatalf("expected 2 schedule conflicts")
	}

	h := NewHistory(10)
	h.PushLabeled(d, "Added bell slot")
	d.UpsertBellSlot(8, "15:10", "15:55")
	entries := h.UndoEntries(d, 5)
	if len(entries) != 1 || entries[0].Diff.BellsDelta != -1 {
		t.Fatalf("expected BellsDelta=-1 in undo diff, got %+v", entries[0].Diff)
	}

	d.AddExam("Mathematics", "T1", "Test", "2026-12-21", "304", "")
	d.AddExam("Physics", "T2", "Quiz", "2026-12-21", "212", "")
	if ov := d.OverloadedDays(now); len(ov) != 1 || ov[0].Exams != 2 {
		t.Fatalf("expected 1 overloaded day on 2026-12-21, got %+v", ov)
	}

	d.AddGrade("Physics", 5, 1, 2, "Old", now.AddDate(0, 0, -40), false)
	d.AddGrade("Physics", 2, 2, 2, "Drop", now.AddDate(0, 0, -2), false)
	d.AddHomework("Physics", "Review", now.AddDate(0, 0, 1).Format("2006-01-02"), true)
	queue := d.SmartQueue(2, false, now)
	if len(queue) == 0 || !slices.Contains(queue[0].Reasons, "risk") {
		t.Fatalf("expected risk reason in SmartQueue: %+v", queue)
	}
}

// ── Performance Benchmarks (go test -bench=. ./internal/domain) ──────────────

func newLargeBenchmarkDiary(gradeCount, sessionCount int) (*Diary, time.Time) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Bench", DefaultSettings())
	subjects := []string{"Mathematics", "Physics", "Computer Science", "Literature", "History", "Chemistry", "Biology", "English"}
	cats := []string{GradeCatHW, GradeCatClasswork, GradeCatQuiz, GradeCatTest}

	for i := range gradeCount {
		subj := subjects[i%len(subjects)]
		val := 2 + (i % 4)
		weight := []float64{0.5, 1.0, 1.5, 2.0}[i%4]
		period := 1 + (i % 4)
		d.AddGradeWithCategory(subj, val, weight, period, cats[i%len(cats)], "Benchmark grade", now.AddDate(0, 0, -(i%120)), i%17 == 0)
	}
	for i := range 40 {
		subj := subjects[i%len(subjects)]
		d.AddHomework(subj, fmt.Sprintf("Task #%d", i), now.AddDate(0, 0, (i%10)-3).Format("2006-01-02"), i%3 == 0)
	}
	for i := range sessionCount {
		subj := subjects[i%len(subjects)]
		d.AddStudySession(subj, 25+(i%3)*25, "Pomodoro", now.AddDate(0, 0, -(i%90)))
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

func BenchmarkSmartQueueAndHeatmap(b *testing.B) {
	d, now := newLargeBenchmarkDiary(1000, 500)
	b.ResetTimer()
	for range b.N {
		_ = d.SmartQueue(0, false, now)
		_ = d.StudyHeatmap(now, 12, "")
	}
}
