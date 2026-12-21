package domain

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"
)

func TestFractionalGradesPlusMinusGPA4AndUnifiedThresholds(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)

	// Fractional and +/- parsing on Scale5.
	if v, ok := ParseGradeValue("4.5", Scale5); !ok || v != 450 {
		t.Fatalf("expected 4.5 -> 450, got %d ok=%v", v, ok)
	}
	if v, ok := ParseGradeValue("4+", Scale5); !ok || v != 425 {
		t.Fatalf("expected 4+ -> 425, got %d ok=%v", v, ok)
	}
	if v, ok := ParseGradeValue("5-", Scale5); !ok || v != 475 {
		t.Fatalf("expected 5- -> 475, got %d ok=%v", v, ok)
	}
	if got := FormatGradeValue(450, Scale5); got != "4.5" {
		t.Fatalf("expected FormatGradeValue(450, Scale5) = '4.5', got %q", got)
	}

	// GPA4 +/- letters.
	for _, tc := range []struct {
		raw  string
		want int
		fmtS string
	}{
		{"A+", 400, "A"},
		{"A-", 370, "A-"},
		{"B+", 330, "B+"},
		{"B-", 270, "B-"},
		{"C+", 230, "C+"},
		{"D-", 70, "D-"},
		{"f", 0, "F"},
	} {
		v, ok := ParseGradeValue(tc.raw, ScaleGPA4)
		if !ok || v != tc.want {
			t.Fatalf("ParseGradeValue(%q, gpa4): got %d ok=%v want %d", tc.raw, v, ok, tc.want)
		}
		if got := FormatGradeValue(v, ScaleGPA4); got != tc.fmtS {
			t.Fatalf("FormatGradeValue(%d, gpa4): got %q want %q", v, got, tc.fmtS)
		}
	}

	// Bug #9 fix: 89.6% on Scale100 (threshold 90.00) must NOT report PeriodGrade=90% while being Tier 2.
	yc100 := DefaultYearConfig("2026/2027")
	yc100.ApplyGradingScale(Scale100)
	if v, ok := ParseGradeValue("87.5%", Scale100); !ok || v != 8750 {
		t.Fatalf("expected 87.5%% -> 8750, got %d ok=%v", v, ok)
	}
	pg896 := PeriodGrade(8960*100, 100, yc100)
	tier896 := ScaleTierFromWeighted(8960*100, 100, yc100)
	if pg896 != 8900 || tier896 != 2 {
		t.Fatalf("expected 89.6%% -> PeriodGrade=8900 (89%%) and Tier=2, got pg=%d tier=%d", pg896, tier896)
	}
	if pg900 := PeriodGrade(9000*100, 100, yc100); pg900 != 9000 {
		t.Fatalf("expected 90.0%% -> PeriodGrade=9000 (90%%), got %d", pg900)
	}

	// Bug #10 fix: SolvePeriodScenarios works across full active scale (including intermediate marks & 1 on Scale5).
	rep100 := SolvePeriodScenarios(8000*100, 100, 3, yc100, 2, 1.0)
	if !rep100.Reachable || len(rep100.Scenarios) == 0 || math.Abs(rep100.MinRequiredAvg-95.0) > 0.01 {
		t.Fatalf("unexpected 100-point scenario report: %+v", rep100)
	}
	yc10 := DefaultYearConfig("2026/2027")
	yc10.ApplyGradingScale(Scale10)
	rep10 := SolvePeriodScenarios(800*100, 100, 3, yc10, 2, 1.0) // need avg 8.50 over 3 works => sum >= 25.5 => 17.5 over 2 => 9 + 9
	if !rep10.Reachable || len(rep10.Scenarios) == 0 {
		t.Fatalf("expected reachable 10-point scenarios: %+v", rep10)
	}
	found9 := false
	for _, sc := range rep10.Scenarios {
		for _, it := range sc.Items {
			if it.Mark100 == 900 {
				found9 = true
			}
		}
	}
	if !found9 {
		t.Fatalf("expected intermediate mark 9 (900) in Scale10 scenarios, got %+v", rep10.Scenarios)
	}

	// Scale5 already high: solver can propose a mix including 1 when maintaining threshold.
	yc5 := DefaultYearConfig("2026/2027")
	rep5 := SolvePeriodScenarios(500*400, 400, 1, yc5, 2, 1.0) // 4x5, target >= 2.50 over 6 works -> sum>=15 -> 0 needed -> 2x1 allowed!
	if !rep5.Reachable || !rep5.AlreadyReached || len(rep5.Scenarios) == 0 || rep5.Scenarios[0].Items[0].Mark100 != 100 {
		t.Fatalf("expected Scale5 solver to allow mark 1 (100) when maintaining low tier, got %+v", rep5)
	}

	_ = now
}

func TestSyllabusCategoryWeightsAndDropLowestN(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)

	// Configure Math: drop 1 lowest grade + syllabus categories (HW 20%, Test 80%).
	d.UpsertSubjectMeta(SubjectMetaInput{
		Name:         "Math",
		SyllabusMode: SyllabusModeCategories,
		CategoryWeights: map[string]float64{
			GradeCatHW:   20,
			GradeCatTest: 80,
		},
		DropLowest: 1,
	}, now)

	gLow := d.AddGrade(GradeInput{Subject: "Math", Value100: 200, Weight: 1, Period: 2, Category: GradeCatHW, Date: now.AddDate(0, 0, -5)}, now)
	d.AddGrade(GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 2, Category: GradeCatHW, Date: now.AddDate(0, 0, -3)}, now)
	d.AddGrade(GradeInput{Subject: "Math", Value100: 400, Weight: 1, Period: 2, Category: GradeCatTest, Date: now.AddDate(0, 0, -1)}, now)

	dropped := d.DroppedGradeIDs(2, false)
	if !dropped[gLow] || len(dropped) != 1 {
		t.Fatalf("expected grade #%d (2) to be dropped, got %+v", gLow, dropped)
	}

	// Kept grades: HW = 5.0 (20%), Test = 4.0 (80%) -> 5*0.2 + 4*0.8 = 4.20!
	stats := d.SubjectStats(2, "", false, now)
	if len(stats) != 1 || stats[0].DroppedCount != 1 || math.Abs(stats[0].Average-4.20) > 0.001 {
		t.Fatalf("expected syllabus+drop average 4.20 (dropped=1), got %+v", stats)
	}
	if avg := d.OverallAverage(2, false); math.Abs(avg-4.20) > 0.001 {
		t.Fatalf("expected OverallAverage to honor syllabus+drop (4.20), got %.3f", avg)
	}
}

func TestLiveLessonOverlapHolidaysOverridesAndStreakProtection(t *testing.T) {
	// Monday 2026-12-21
	mon := func(h, m int) time.Time {
		return time.Date(2026, 12, 21, h, m, 0, 0, time.Local)
	}
	cfg := DefaultSettings(mon(8, 0))
	cfg.LessonDurationMin = 45
	d := NewEmptyDiary("Alex", cfg, DefaultYearConfig("2026/2027"), mon(8, 0))
	d.BellSchedule = []BellSlot{
		{AcademicYear: "2026/2027", LessonNumber: 1, StartTime: "08:30", EndTime: "09:15"},
		{AcademicYear: "2026/2027", LessonNumber: 2, StartTime: "09:00", EndTime: "10:00"},
		{AcademicYear: "2026/2027", LessonNumber: 3, StartTime: "10:15", EndTime: "11:00"},
	}

	l1 := d.AddLesson(LessonInput{Day: 0, StartTime: "08:30", Subject: "Math", Room: "304"}, mon(8, 0))
	d.AddLesson(LessonInput{Day: 0, StartTime: "09:00", Subject: "OverlapLab", Room: "201"}, mon(8, 0))
	d.AddLesson(LessonInput{Day: 0, StartTime: "10:15", Subject: "Physics", Room: "212"}, mon(8, 0))

	// Bug #11 fix: at 10:05, after overlapping 08:30-09:15 and 09:00-10:00, we are on a 10m break before Physics (10:15).
	live := d.LiveLessonStatus(mon(10, 5))
	if live.State != LiveLessonBreak || live.MinutesLeft != 10 || live.NextLesson == nil || live.NextLesson.Subject != "Physics" {
		t.Fatalf("expected 10m break before Physics after overlapping lessons, got %+v", live)
	}

	// ScheduleOverride: cancel Math on 2026-12-21 and add an extra lesson at 11:15.
	d.AddScheduleOverride(ScheduleOverrideInput{Date: "2026-12-21", LessonID: l1, Canceled: true, Notes: "Teacher ill"}, mon(8, 0))
	d.AddScheduleOverride(ScheduleOverrideInput{Date: "2026-12-21", StartTime: "11:15", Subject: "Robotics", Room: "404"}, mon(8, 0))
	eff := d.EffectiveLessonsForDate(mon(8, 0))
	if len(eff) != 3 || eff[0].Subject != "OverlapLab" || eff[2].Subject != "Robotics" || !eff[2].Extra {
		t.Fatalf("unexpected effective lessons with overrides: %+v", eff)
	}

	// Holiday silences LiveLessonStatus and protects study streak!
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 30, CompletedAt: time.Date(2026, 12, 18, 18, 0, 0, 0, time.Local)}, mon(8, 0)) // Fri
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 30, CompletedAt: time.Date(2026, 12, 19, 18, 0, 0, 0, time.Local)}, mon(8, 0)) // Sat
	// Sun Dec 20 is in RestWeekdays (6) by default -> streak stays alive on Mon Dec 21!
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 45, CompletedAt: mon(9, 0)}, mon(9, 0))
	// Bug #14 fix: future session (Dec 23) must NOT be counted in WeekMinutes.
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 120, CompletedAt: time.Date(2026, 12, 23, 12, 0, 0, 0, time.Local)}, mon(9, 0))

	study := d.StudyAnalytics(mon(10, 0))
	if study.StreakDays != 3 {
		t.Fatalf("expected streak=3 across Sunday rest day, got %d", study.StreakDays)
	}
	if study.WeekMinutes != 45 {
		t.Fatalf("future study session polluted WeekMinutes: got %d want 45", study.WeekMinutes)
	}

	// Adding holiday covering Dec 21 pauses live lessons.
	d.AddHoliday(HolidayInput{Name: "Winter Break", StartDate: "2026-12-21", EndDate: "2026-12-31"}, mon(8, 0))
	holLive := d.LiveLessonStatus(mon(10, 20))
	if holLive.State != LiveLessonNone || !holLive.OnHoliday || holLive.HolidayName != "Winter Break" {
		t.Fatalf("expected LiveLessonNone with OnHoliday=true during holiday, got %+v", holLive)
	}
}

func TestOperationalYearIsolationCalendarScopingAndRecurringHWDedup(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	d.AddHomework(HomeworkInput{Subject: "Math", Task: "Sheet", DueDate: "2026-12-19", Recurrence: RecurrenceWeekly}, now)
	d.AddAcademicYear("2025/2026", "2026/2027", false, false, false, now)

	// Switching ViewYear to 2025/2026 must NOT alter OperationalYear (Bug #19 fix)
	// and MonthCalendar must NOT show 2026/2027 HW in 2025/2026 (Bug #16 fix).
	if d.OperationalYear() != "2026/2027" || d.ViewYear() != "2025/2026" {
		t.Fatalf("unexpected year state: op=%q view=%q", d.OperationalYear(), d.ViewYear())
	}
	calArchive := d.MonthCalendar(2026, time.December, now)
	if calArchive.TotalHW != 0 {
		t.Fatalf("expected 0 HW in archive year calendar, got %d", calArchive.TotalHW)
	}

	// Switch back to 2026/2027 and test Bug #13 fix (re-toggling completed recurring HW when next is also Done).
	d.SetViewYear("2026/2027")
	hw1 := d.Homeworks[0].ID
	ok, spawned, hw2 := d.ToggleHomeworkByID(hw1, now)
	if !ok || !spawned || hw2 == 0 {
		t.Fatalf("expected first recurring completion to spawn next HW")
	}
	// Complete hw2 (so it's Done), then un-complete and re-complete hw1 -> must NOT spawn duplicate for hw2's date!
	d.ToggleHomeworkByID(hw2, now)
	d.ToggleHomeworkByID(hw1, now) // reopen hw1
	_, spawnedDup, _ := d.ToggleHomeworkByID(hw1, now)
	if spawnedDup {
		t.Fatalf("Bug #13 regression: re-completing hw1 spawned duplicate even though next occurrence exists (done)")
	}
}

func TestExamPrepSM2DayPlannerComparisonsWorkloadAndGlobalSearch(t *testing.T) {
	now := time.Date(2026, 12, 21, 14, 0, 0, 0, time.Local)
	d := NewDemoDiary("en", now)

	// 1. SM-2 review progression.
	cardID := d.AddReviewCard(ReviewCardInput{Subject: "Mathematics", Prompt: "sin^2 + cos^2 = ?", Answer: "1"}, now)
	c1, ok := d.ReviewCardGradeSM2(cardID, 3, now) // Good -> 1d
	if !ok || c1.IntervalDays != 1 || c1.Repetitions != 1 {
		t.Fatalf("unexpected SM-2 step 1: %+v", c1)
	}
	c2, _ := d.ReviewCardGradeSM2(cardID, 3, now.AddDate(0, 0, 1)) // Good -> 6d
	if c2.IntervalDays != 6 || c2.Repetitions != 2 {
		t.Fatalf("unexpected SM-2 step 2: %+v", c2)
	}
	c3, _ := d.ReviewCardGradeSM2(cardID, 1, now.AddDate(0, 0, 7)) // Again -> reset
	if c3.IntervalDays != 1 || c3.Repetitions != 0 || c3.EaseFactor >= DefaultSM2Ease {
		t.Fatalf("unexpected SM-2 reset: %+v", c3)
	}

	// 2. ExamPrepTrack topics & mocks.
	trackID := d.AddExamPrepTrack(ExamPrepTrackInput{
		Subject: "Mathematics", Title: "Calculus Final", ExamType: "Exam", TargetScore: 90, MaxScore: 100, ExamDate: "2027-05-20",
	}, now)
	t1, _ := d.AddExamTopic(trackID, "Integrals", now)
	d.CycleExamTopicStatus(trackID, t1, now)
	d.CycleExamTopicStatus(trackID, t1, now) // mastered
	d.AddMockAttempt(trackID, MockAttemptInput{Date: "2026-12-20", RawScore: 28, ScaledScore: 86, DurationMin: 180}, now)
	tr, _ := d.GetExamPrepTrackByID(trackID)
	mCnt, _, tot, pct := tr.MasteryStats()
	if mCnt != 1 || tot != 1 || pct != 100 || len(tr.Mocks) != 1 {
		t.Fatalf("unexpected ExamPrepTrack state: %+v", tr)
	}

	// 3. Auto Day Planner.
	plan := d.PlanStudyDay(now, 0, false)
	if len(plan.Blocks) == 0 || plan.PlannedMinutes <= 0 {
		t.Fatalf("expected non-empty DayStudyPlan, got %+v", plan)
	}

	// 4. Period comparison, sorting, workload, and global search.
	deltas := d.ComparePeriods(1, 2, false, now)
	if len(deltas) == 0 {
		t.Fatalf("expected non-empty ComparePeriods result")
	}
	stats := d.SubjectStats(0, "", false, now)
	SortSubjectStats(stats, StatsSortAvgDesc)
	if len(stats) >= 2 && stats[0].Average < stats[1].Average {
		t.Fatalf("SortSubjectStats(StatsSortAvgDesc) did not sort descending")
	}
	wl := d.AnalyzeWorkload(0, false, now)
	if wl.Level == "" {
		t.Fatalf("expected populated WorkloadReport level")
	}
	hits := d.GlobalSearch("sin^2", now)
	if len(hits) != 1 || hits[0].Kind != HitReviewCard {
		t.Fatalf("expected GlobalSearch to locate ReviewCard, got %+v", hits)
	}
	if !slices.Contains(d.UniqueSubjects(), "Mathematics") {
		t.Fatalf("expected Mathematics in UniqueSubjects")
	}
}

func TestGradeSortDeterministicTieBreakersAndPeriodRanges(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)

	// Custom PeriodRange overrides month heuristic.
	if !d.UpsertPeriodRange("2026/2027", 1, "2026-12-01", "2026-12-31", now) {
		t.Fatalf("UpsertPeriodRange failed")
	}
	if p := d.PeriodForDate("2026/2027", now); p != 1 {
		t.Fatalf("expected custom PeriodRange to resolve Dec 19 -> Period 1, got %d", p)
	}

	// Bug #12 fix: equal grade values sort deterministically by Date DESC, ID DESC.
	gOld := d.AddGrade(GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 1, Date: now.AddDate(0, 0, -5)}, now)
	gNew := d.AddGrade(GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 1, Date: now}, now)
	sorted := d.FilterGrades(1, "", SortByValueDesc)
	if len(sorted) != 2 || sorted[0].ID != gNew || sorted[1].ID != gOld {
		t.Fatalf("expected newest grade first on equal value tie-break, got %+v", sorted)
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
		val100 := (2 + (i % 4)) * 100
		weight := []float64{0.5, 1.0, 1.5, 2.0}[i%4]
		period := 1 + (i % 4)
		d.AddGrade(GradeInput{
			Subject: subj, Value100: val100, Weight: weight, Period: period,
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
