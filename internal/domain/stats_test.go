package domain

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"
)

func TestFractionalGradesPlusMinusGPA4AndUnifiedThresholds(t *testing.T) {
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

	rep100 := SolvePeriodScenarios(8000*100, 100, 3, yc100, 2, 1.0)
	if !rep100.Reachable || len(rep100.Scenarios) == 0 || math.Abs(rep100.MinRequiredAvg-95.0) > 0.01 {
		t.Fatalf("unexpected 100-point scenario report: %+v", rep100)
	}
	yc10 := DefaultYearConfig("2026/2027")
	yc10.ApplyGradingScale(Scale10)
	rep10 := SolvePeriodScenarios(800*100, 100, 3, yc10, 2, 1.0)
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

	yc5 := DefaultYearConfig("2026/2027")
	rep5 := SolvePeriodScenarios(500*400, 400, 1, yc5, 2, 1.0)
	if !rep5.Reachable || !rep5.AlreadyReached || len(rep5.Scenarios) == 0 || rep5.Scenarios[0].Items[0].Mark100 != 100 {
		t.Fatalf("expected Scale5 solver to allow mark 1 (100) when maintaining low tier, got %+v", rep5)
	}
}

func TestSyllabusCategoryWeightsNormalizedAgainstOtherSubjects(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)

	// Math uses syllabus rubric (HW 20%, Test 80%) + drop 1 lowest.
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

	// Physics uses normal points mode: 2 grades of weight 1.0 averaging 5.00.
	d.AddGrade(GradeInput{Subject: "Physics", Value100: 500, Weight: 1, Period: 2, Date: now.AddDate(0, 0, -2)}, now)
	d.AddGrade(GradeInput{Subject: "Physics", Value100: 500, Weight: 1, Period: 2, Date: now.AddDate(0, 0, -1)}, now)

	dropped := d.DroppedGradeIDs(2, false)
	if !dropped[gLow] || len(dropped) != 1 {
		t.Fatalf("expected grade #%d (2) to be dropped, got %+v", gLow, dropped)
	}

	// Math kept grades: HW=5.0 (20%), Test=4.0 (80%) => 4.20 with normalized real weight 2.0 (200),
	// NOT 100.0 (10000). Combined with Physics (5.00, weight 2.0), OverallAverage must be 4.60!
	stats := d.SubjectStats(2, "", false, now)
	if len(stats) != 2 {
		t.Fatalf("expected 2 subjects, got %d", len(stats))
	}
	mathStat := stats[0]
	if mathStat.Subject != "Math" || mathStat.DroppedCount != 1 || math.Abs(mathStat.Average-4.20) > 0.001 || mathStat.TotalWeight != 200 {
		t.Fatalf("unexpected normalized Math rubric stat: %+v", mathStat)
	}
	if avg := d.OverallAverage(2, false); math.Abs(avg-4.60) > 0.01 {
		t.Fatalf("rubric weight skew bug: expected OverallAverage=4.60, got %.3f", avg)
	}

	// SimulateSubject adding one 5 (weight 1.0) to Math (avg 4.20, real weight 2.0) -> (4.20*2 + 5)/3 = 4.47.
	sim := SimulateSubject(mathStat, []SimulatedGrade{{Value100: 500, Weight: 1.0}}, d.ActiveYearConfig())
	if math.Abs(sim.Average-4.4667) > 0.01 {
		t.Fatalf("SimulateSubject on rubric subject skewed: got %.3f want ~4.47", sim.Average)
	}
}

func TestLiveLessonOverlapHolidaysOverridesAndStreakProtection(t *testing.T) {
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

	live := d.LiveLessonStatus(mon(10, 5))
	if live.State != LiveLessonBreak || live.MinutesLeft != 10 || live.NextLesson == nil || live.NextLesson.Subject != "Physics" {
		t.Fatalf("expected 10m break before Physics after overlapping lessons, got %+v", live)
	}

	d.AddScheduleOverride(ScheduleOverrideInput{Date: "2026-12-21", LessonID: l1, Canceled: true, Notes: "Teacher ill"}, mon(8, 0))
	d.AddScheduleOverride(ScheduleOverrideInput{Date: "2026-12-21", StartTime: "11:15", Subject: "Robotics", Room: "404"}, mon(8, 0))
	if ovs := d.OverridesForActiveYear(); len(ovs) != 2 {
		t.Fatalf("expected 2 overrides in OverridesForActiveYear, got %d", len(ovs))
	}
	eff := d.EffectiveLessonsForDate(mon(8, 0))
	if len(eff) != 3 || eff[0].Subject != "OverlapLab" || eff[2].Subject != "Robotics" || !eff[2].Extra {
		t.Fatalf("unexpected effective lessons with overrides: %+v", eff)
	}

	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 30, CompletedAt: time.Date(2026, 12, 18, 18, 0, 0, 0, time.Local)}, mon(8, 0))
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 30, CompletedAt: time.Date(2026, 12, 19, 18, 0, 0, 0, time.Local)}, mon(8, 0))
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 45, CompletedAt: mon(9, 0)}, mon(9, 0))
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 120, CompletedAt: time.Date(2026, 12, 23, 12, 0, 0, 0, time.Local)}, mon(9, 0))

	study := d.StudyAnalytics(mon(10, 0))
	if study.StreakDays != 3 {
		t.Fatalf("expected streak=3 across Sunday rest day, got %d", study.StreakDays)
	}
	if study.WeekMinutes != 45 {
		t.Fatalf("future study session polluted WeekMinutes: got %d want 45", study.WeekMinutes)
	}

	d.AddHoliday(HolidayInput{Name: "Winter Break", StartDate: "2026-12-21", EndDate: "2026-12-31"}, mon(8, 0))
	holLive := d.LiveLessonStatus(mon(10, 20))
	if holLive.State != LiveLessonNone || !holLive.OnHoliday || holLive.HolidayName != "Winter Break" {
		t.Fatalf("expected LiveLessonNone with OnHoliday=true during holiday, got %+v", holLive)
	}
}

func TestOperationalYearIsolationTagsRenameAndRecurringHWDedup(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	d.AddHomework(HomeworkInput{Subject: "Math", Task: "Sheet", DueDate: "2026-12-19", Recurrence: RecurrenceWeekly, Tags: []string{"algebra", "exam"}, EstMinutes: 30}, now)
	d.AddHomework(HomeworkInput{Subject: "Physics", Task: "Lab", DueDate: "2026-12-20", Tags: []string{"lab"}}, now)

	// Tag listing and filtering.
	if tags := d.AllHomeworkTags(); !slices.Equal(tags, []string{"algebra", "exam", "lab"}) {
		t.Fatalf("unexpected AllHomeworkTags: %v", tags)
	}
	if filtered := d.FilterHomeworksByTag("", "#algebra", true); len(filtered) != 1 || filtered[0].Subject != "Math" {
		t.Fatalf("unexpected FilterHomeworksByTag: %+v", filtered)
	}

	// PlanStudyDay shrinks block to 15m when FocusMinutes >= EstMinutes.
	hwID := d.Homeworks[0].ID
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 40, TargetKind: TargetKindHW, TargetID: hwID, CompletedAt: now}, now)
	plan := d.PlanStudyDay(now, 0, false)
	if len(plan.Blocks) == 0 || plan.Blocks[0].Minutes != 15 {
		t.Fatalf("expected over-focused HW block to shrink to 15m, got %+v", plan.Blocks)
	}

	d.AddAcademicYear("2025/2026", "2026/2027", false, false, false, now)
	if d.OperationalYear() != "2026/2027" || d.ViewYear() != "2025/2026" {
		t.Fatalf("unexpected year state: op=%q view=%q", d.OperationalYear(), d.ViewYear())
	}
	if calArchive := d.MonthCalendar(2026, time.December, now); calArchive.TotalHW != 0 {
		t.Fatalf("expected 0 HW in archive year calendar, got %d", calArchive.TotalHW)
	}

	// Rename & delete archive year.
	if renamed, ok := d.RenameAcademicYear("2025/2026", "2024/2025", now); !ok || renamed != "2024/2025" {
		t.Fatalf("RenameAcademicYear failed: %q ok=%v", renamed, ok)
	}
	if !d.DeleteAcademicYear("2024/2025", now) || len(d.Years) != 1 {
		t.Fatalf("DeleteAcademicYear failed: years=%+v", d.Years)
	}

	d.SetViewYear("2026/2027")
	ok, spawned, hw2 := d.ToggleHomeworkByID(hwID, now)
	if !ok || !spawned || hw2 == 0 {
		t.Fatalf("expected first recurring completion to spawn next HW")
	}
	d.ToggleHomeworkByID(hw2, now)
	d.ToggleHomeworkByID(hwID, now)
	if _, spawnedDup, _ := d.ToggleHomeworkByID(hwID, now); spawnedDup {
		t.Fatalf("re-completing recurring HW spawned duplicate")
	}
}

func TestExamPrepEditsSM2ComparisonsWorkloadAndGlobalSearch(t *testing.T) {
	now := time.Date(2026, 12, 21, 14, 0, 0, 0, time.Local)
	d := NewDemoDiary("en", now)

	// SM-2 review progression.
	cardID := d.AddReviewCard(ReviewCardInput{Subject: "Mathematics", Prompt: "sin^2 + cos^2 = ?", Answer: "1"}, now)
	c1, ok := d.ReviewCardGradeSM2(cardID, 3, now)
	if !ok || c1.IntervalDays != 1 || c1.Repetitions != 1 {
		t.Fatalf("unexpected SM-2 step 1: %+v", c1)
	}
	c2, _ := d.ReviewCardGradeSM2(cardID, 3, now.AddDate(0, 0, 1))
	if c2.IntervalDays != 6 || c2.Repetitions != 2 {
		t.Fatalf("unexpected SM-2 step 2: %+v", c2)
	}
	c3, _ := d.ReviewCardGradeSM2(cardID, 1, now.AddDate(0, 0, 7))
	if c3.IntervalDays != 1 || c3.Repetitions != 0 || c3.EaseFactor >= DefaultSM2Ease {
		t.Fatalf("unexpected SM-2 reset: %+v", c3)
	}

	// ExamPrepTrack topics & mock updates.
	trackID := d.AddExamPrepTrack(ExamPrepTrackInput{
		Subject: "Mathematics", Title: "Calculus Final", ExamType: "Exam", TargetScore: 90, MaxScore: 100, ExamDate: "2027-05-20",
	}, now)
	t1, _ := d.AddExamTopic(trackID, "Integrals", now)
	if !d.UpdateExamTopicTitle(trackID, t1, "Definite Integrals", now) {
		t.Fatalf("UpdateExamTopicTitle failed")
	}
	d.CycleExamTopicStatus(trackID, t1, now)
	d.CycleExamTopicStatus(trackID, t1, now)
	m1, _ := d.AddMockAttempt(trackID, MockAttemptInput{Date: "2026-12-20", RawScore: 28, ScaledScore: 86, DurationMin: 180}, now)
	if !d.UpdateMockAttempt(trackID, m1, MockAttemptInput{Date: "2026-12-20", RawScore: 29, ScaledScore: 92, DurationMin: 175, Notes: "Updated"}, now) {
		t.Fatalf("UpdateMockAttempt failed")
	}
	tr, _ := d.GetExamPrepTrackByID(trackID)
	mCnt, _, tot, pct := tr.MasteryStats()
	if mCnt != 1 || tot != 1 || pct != 100 || len(tr.Mocks) != 1 || tr.Mocks[0].ScaledScore != 92 || tr.Topics[0].Title != "Definite Integrals" {
		t.Fatalf("unexpected ExamPrepTrack state: %+v", tr)
	}

	if deltas := d.ComparePeriods(1, 2, false, now); len(deltas) == 0 {
		t.Fatalf("expected non-empty ComparePeriods result")
	}
	stats := d.SubjectStats(0, "", false, now)
	SortSubjectStats(stats, StatsSortAvgDesc)
	if len(stats) >= 2 && stats[0].Average < stats[1].Average {
		t.Fatalf("SortSubjectStats(StatsSortAvgDesc) did not sort descending")
	}
	if wl := d.AnalyzeWorkload(0, false, now); wl.Level == "" {
		t.Fatalf("expected populated WorkloadReport level")
	}
	if hits := d.GlobalSearch("sin^2", now); len(hits) != 1 || hits[0].Kind != HitReviewCard {
		t.Fatalf("expected GlobalSearch to locate ReviewCard, got %+v", hits)
	}
	if !slices.Contains(d.UniqueSubjects(), "Mathematics") {
		t.Fatalf("expected Mathematics in UniqueSubjects")
	}
}

func TestGradeSortDeterministicTieBreakersAndPeriodRanges(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)

	if !d.UpsertPeriodRange("2026/2027", 1, "2026-12-01", "2026-12-31", now) {
		t.Fatalf("UpsertPeriodRange failed")
	}
	if p := d.PeriodForDate("2026/2027", now); p != 1 {
		t.Fatalf("expected custom PeriodRange to resolve Dec 19 -> Period 1, got %d", p)
	}

	gOld := d.AddGrade(GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 1, Date: now.AddDate(0, 0, -5)}, now)
	gNew := d.AddGrade(GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 1, Date: now}, now)
	sorted := d.FilterGrades(1, "", SortByValueDesc)
	if len(sorted) != 2 || sorted[0].ID != gNew || sorted[1].ID != gOld {
		t.Fatalf("expected newest grade first on equal value tie-break, got %+v", sorted)
	}
}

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
