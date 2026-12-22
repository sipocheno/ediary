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

func TestSyllabusCategoryWeightsUncategorizedAndCategorizedWhatIf(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)

	// Math uses syllabus rubric (HW 20%, Test 80%) + drop 1 lowest per period.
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
	// Uncategorized grade (not in rubric): counted transparently in UncategorizedCount.
	d.AddGrade(GradeInput{Subject: "Math", Value100: 300, Weight: 1, Period: 2, Category: GradeCatClasswork, Date: now}, now)

	// Physics uses normal points mode: 2 grades of weight 1.0 averaging 5.00.
	d.AddGrade(GradeInput{Subject: "Physics", Value100: 500, Weight: 1, Period: 2, Date: now.AddDate(0, 0, -2)}, now)
	d.AddGrade(GradeInput{Subject: "Physics", Value100: 500, Weight: 1, Period: 2, Date: now.AddDate(0, 0, -1)}, now)

	dropped := d.DroppedGradeIDs(2, false)
	if !dropped[gLow] || len(dropped) != 1 {
		t.Fatalf("expected grade #%d (2) to be dropped, got %+v", gLow, dropped)
	}

	stats := d.SubjectStats(2, "", false, now)
	if len(stats) != 2 {
		t.Fatalf("expected 2 subjects, got %d", len(stats))
	}
	mathStat := stats[0]
	if mathStat.Subject != "Math" || mathStat.DroppedCount != 1 || mathStat.UncategorizedCount != 1 || !mathStat.RubricApplied {
		t.Fatalf("unexpected rubric transparency fields: %+v", mathStat)
	}
	if math.Abs(mathStat.Average-4.20) > 0.001 || mathStat.TotalWeight != 200 {
		t.Fatalf("unexpected normalized Math rubric stat: %+v", mathStat)
	}
	if avg := d.OverallAverage(2, false); math.Abs(avg-4.60) > 0.01 {
		t.Fatalf("rubric weight skew bug: expected OverallAverage=4.60, got %.3f", avg)
	}

	// Categorized What-If: adding one 5 (weight 1.0) in Test category raises Test avg from 4.0 -> 4.5,
	// so rubric avg becomes 5.0*0.20 + 4.5*0.80 = 4.60!
	simTest := SimulateSubject(mathStat, []SimulatedGrade{{Value100: 500, Weight: 1.0, Category: GradeCatTest}}, d.ActiveYearConfig())
	if math.Abs(simTest.Average-4.60) > 0.01 {
		t.Fatalf("categorized What-If Test failed: got %.3f want 4.60", simTest.Average)
	}
	// Adding a grade in an unconfigured category (quiz) increments UncategorizedCount and leaves rubric avg unchanged.
	simUncat := SimulateSubject(mathStat, []SimulatedGrade{{Value100: 500, Weight: 1.0, Category: GradeCatQuiz}}, d.ActiveYearConfig())
	if simUncat.UncategorizedCount != 2 || math.Abs(simUncat.Average-4.20) > 0.01 {
		t.Fatalf("unconfigured category What-If mismatch: uncat=%d avg=%.3f", simUncat.UncategorizedCount, simUncat.Average)
	}
}

func TestDropLowestPerPeriodConsistencyWithAnnualMatrix(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	d.UpsertSubjectMeta(SubjectMetaInput{Name: "Math", DropLowest: 1}, now)

	// Period 1: [2, 5] -> drops 2 -> avg 5.00
	gDropP1 := d.AddGrade(GradeInput{Subject: "Math", Value100: 200, Weight: 1, Period: 1, Date: now.AddDate(0, 0, -40)}, now)
	d.AddGrade(GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 1, Date: now.AddDate(0, 0, -35)}, now)
	// Period 2: [3, 5] -> drops 3 -> avg 5.00
	gDropP2 := d.AddGrade(GradeInput{Subject: "Math", Value100: 300, Weight: 1, Period: 2, Date: now.AddDate(0, 0, -5)}, now)
	d.AddGrade(GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 2, Date: now}, now)

	droppedAll := d.DroppedGradeIDs(0, false)
	if len(droppedAll) != 2 || !droppedAll[gDropP1] || !droppedAll[gDropP2] {
		t.Fatalf("expected 1 dropped grade per period (2 total), got %+v", droppedAll)
	}

	statsAll := d.SubjectStats(0, "", false, now)
	matrix := d.AnnualMatrix("", false)
	if len(statsAll) != 1 || len(matrix) != 1 {
		t.Fatalf("expected 1 subject in stats and matrix")
	}
	if math.Abs(statsAll[0].Average-matrix[0].YearWeighted) > 0.001 || math.Abs(statsAll[0].Average-5.0) > 0.001 {
		t.Fatalf("SubjectStats(0) avg %.3f != AnnualMatrix YearWeighted %.3f", statsAll[0].Average, matrix[0].YearWeighted)
	}
}

func TestLiveLessonOverlapHolidaysOverridesAndTimezoneAwareStreak(t *testing.T) {
	tz := time.FixedZone("UTC+3", 3*3600)
	mon := func(h, m int) time.Time {
		return time.Date(2026, 12, 21, h, m, 0, 0, tz)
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

	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 30, CompletedAt: time.Date(2026, 12, 18, 18, 0, 0, 0, tz)}, mon(8, 0))
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 30, CompletedAt: time.Date(2026, 12, 19, 18, 0, 0, 0, tz)}, mon(8, 0))
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 45, CompletedAt: mon(9, 0)}, mon(9, 0))
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 120, CompletedAt: time.Date(2026, 12, 23, 12, 0, 0, 0, tz)}, mon(9, 0))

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

func TestOperationalYearDeleteClearsActiveTimerAndRecurringHW(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	d.ActiveTimer = &TimerState{Running: true, Subject: "Math", RemainingSec: 1200}
	d.AddHomework(HomeworkInput{Subject: "Math", Task: "Sheet", DueDate: "2026-12-19", Recurrence: RecurrenceWeekly, Tags: []string{"algebra", "exam"}, EstMinutes: 30}, now)
	d.AddHomework(HomeworkInput{Subject: "Physics", Task: "Lab", DueDate: "2026-12-20", Tags: []string{"lab"}}, now)

	if tags := d.AllHomeworkTags(); !slices.Equal(tags, []string{"algebra", "exam", "lab"}) {
		t.Fatalf("unexpected AllHomeworkTags: %v", tags)
	}
	if filtered := d.FilterHomeworksByTag("", "#algebra", true); len(filtered) != 1 || filtered[0].Subject != "Math" {
		t.Fatalf("unexpected FilterHomeworksByTag: %+v", filtered)
	}

	d.AddAcademicYear("2025/2026", "2026/2027", false, false, false, now)
	// Deleting OperationalYear ("2026/2027") must clear ActiveTimer so stale timer doesn't leak into 2025/2026.
	if !d.DeleteAcademicYear("2026/2027", now) || d.ActiveTimer != nil || d.OperationalYear() != "2025/2026" {
		t.Fatalf("DeleteAcademicYear did not clear ActiveTimer or switch OperationalYear: timer=%+v op=%q", d.ActiveTimer, d.OperationalYear())
	}
}

func TestWeeklyReviewAndExpandedGlobalSearch(t *testing.T) {
	now := time.Date(2026, 12, 22, 16, 0, 0, 0, time.Local)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)

	// Prior grades (more than 7 days ago): Physics 4, Math 4 -> prior avg 4.00.
	d.AddGrade(GradeInput{Subject: "Physics", Value100: 400, Weight: 1, Period: 2, Date: now.AddDate(0, 0, -14)}, now)
	d.AddGrade(GradeInput{Subject: "Math", Value100: 400, Weight: 1, Period: 2, Date: now.AddDate(0, 0, -10)}, now)
	// This week: Math 5, Physics 2 -> overall drops slightly, Physics becomes top priority.
	d.AddGrade(GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 2, Date: now.AddDate(0, 0, -2)}, now)
	d.AddGrade(GradeInput{Subject: "Physics", Value100: 200, Weight: 2, Period: 2, Date: now.AddDate(0, 0, -1)}, now)

	hw1 := d.AddHomework(HomeworkInput{Subject: "Math", Task: "Done sheet", DueDate: now.Format("2006-01-02")}, now)
	d.ToggleHomeworkByID(hw1, now)
	d.AddHomework(HomeworkInput{Subject: "Physics", Task: "Overdue lab", DueDate: now.AddDate(0, 0, -1).Format("2006-01-02")}, now)
	d.AddExam(ExamInput{Subject: "Physics", Title: "Optics test", Date: now.AddDate(0, 0, 3).Format("2006-01-02")}, now)

	// Focus: 60m this week vs 40m previous week -> +20m delta.
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 60, CompletedAt: now.Add(-2 * time.Hour)}, now)
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 40, CompletedAt: now.AddDate(0, 0, -9)}, now)

	// SM-2 card reviewed today.
	cID := d.AddReviewCard(ReviewCardInput{Subject: "Physics", Prompt: "Snell law", Answer: "n1 sin1 = n2 sin2"}, now)
	d.ReviewCardGradeSM2(cID, 3, now)

	// Lesson & holiday for expanded GlobalSearch.
	d.AddLesson(LessonInput{Day: 1, StartTime: "09:25", Subject: "Physics", Room: "Lab-404"}, now)
	d.AddHoliday(HolidayInput{Name: "New Year Break", StartDate: "2026-12-28", EndDate: "2027-01-08"}, now)

	wr := d.WeeklyReview(now, 0, false)
	if wr.GradesCount != 2 || !wr.HasPriorOverall || wr.OverallDelta >= 0 {
		t.Fatalf("unexpected WeeklyReview grade metrics: %+v", wr)
	}
	if wr.CompletedHWCount != 1 || wr.ActiveHWCount != 1 || wr.OverdueHWCount != 1 {
		t.Fatalf("unexpected WeeklyReview HW counts: %+v", wr)
	}
	if wr.FocusMinutes != 60 || wr.PrevFocusMinutes != 40 || wr.FocusDeltaMin != 20 || wr.ReviewsCompleted != 1 {
		t.Fatalf("unexpected WeeklyReview focus/review metrics: %+v", wr)
	}
	if wr.TopPriority == nil || wr.TopPriority.Subject != "Physics" || wr.TopPriority.UpcomingEx != 1 {
		t.Fatalf("expected Physics as TopPriority, got %+v", wr.TopPriority)
	}

	if hits := d.GlobalSearch("Lab-404", now); len(hits) != 1 || hits[0].Kind != HitLesson {
		t.Fatalf("expected GlobalSearch to match Lesson room, got %+v", hits)
	}
	if hits := d.GlobalSearch("New Year", now); len(hits) != 1 || hits[0].Kind != HitHoliday {
		t.Fatalf("expected GlobalSearch to match Holiday, got %+v", hits)
	}
}

func TestExamPrepEditsSM2ComparisonsAndSort(t *testing.T) {
	now := time.Date(2026, 12, 21, 14, 0, 0, 0, time.Local)
	d := NewDemoDiary("en", now)

	cardID := d.AddReviewCard(ReviewCardInput{
		Subject: "Mathematics", Prompt: "sin^2 + cos^2 = ?", Answer: "1",
		SourcePrepTrackID: 1, SourceMockID: 2,
	}, now)
	c0, _ := d.GetReviewCardByID(cardID)
	if c0.SourcePrepTrackID != 1 || c0.SourceMockID != 2 {
		t.Fatalf("expected SourcePrepTrackID=1 SourceMockID=2, got %+v", c0)
	}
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

func TestBugfixRegressionsDomain(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*3600)
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, loc)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)

	// 1. WeeklyReview uses DropLowest for prior baseline so 0 new grades yields delta 0.
	d.UpsertSubjectMeta(SubjectMetaInput{Name: "Math", DropLowest: 1, Color: "#ff0000"}, now)
	d.AddGrade(GradeInput{Subject: "Math", Value100: 200, Weight: 1, Period: 1, Date: now.AddDate(0, 0, -14)}, now)
	d.AddGrade(GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 1, Date: now.AddDate(0, 0, -10)}, now)
	wr := d.WeeklyReview(now, 1, false)
	if !wr.HasPriorOverall || math.Abs(wr.OverallAvgBefore-5.0) > 1e-6 || math.Abs(wr.OverallDelta) > 1e-6 {
		t.Fatalf("expected prior avg 5.00 and delta 0.00 with DropLowest=1, got before=%.2f delta=%.2f", wr.OverallAvgBefore, wr.OverallDelta)
	}

	// 2. StudySessionsOnDate honors caller timezone.
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 30, CompletedAt: time.Date(2026, 12, 22, 22, 30, 0, 0, time.UTC)}, now)
	if got := d.StudySessionsOnDate("2026-12-23", "Math", now); len(got) != 1 {
		t.Fatalf("expected 1 session on 2026-12-23 in UTC+3, got %d", len(got))
	}

	// 3. RenameSubject merge preserves old Color.
	d.UpsertSubjectMeta(SubjectMetaInput{Name: "Mathematics"}, now)
	d.RenameSubject("Math", "Mathematics", now)
	if m, ok := d.GetSubject("Mathematics"); !ok || m.Color != "#ff0000" {
		t.Fatalf("expected merged color #ff0000, got ok=%v color=%q", ok, m.Color)
	}

	// 4. AddAcademicYear inherits copyFromYear config instead of viewed archive year.
	d.UpdateActiveYearConfig(func(yc *YearConfig) { yc.GradingScale = Scale100 }, now)
	d.UpsertSubjectMeta(SubjectMetaInput{Name: "Physics", TargetGrade100: 8500}, now)
	d.AddAcademicYear("2025/2026", "", false, false, false, now)
	for i := range d.Years {
		if d.Years[i].Year == "2025/2026" {
			d.Years[i].GradingScale = Scale5
		}
	}
	d.SetViewYear("2025/2026")
	d.AddAcademicYear("2027/2028", "2026/2027", true, false, false, now)
	if yc := d.YearConfigFor("2027/2028"); yc.GradingScale != Scale100 {
		t.Fatalf("expected new year to inherit Scale100 from copyFromYear, got %s", yc.GradingScale)
	}

	// 5. History.Undo/Redo advance MutationSeq past current.
	h := NewHistory(10)
	h.PushLabeled(d, "snap", now)
	d.AddRemark(RemarkInput{Subject: "Physics", Period: 1, Text: "note", Date: now}, now)
	curSeq := d.MutationSeq()
	restored, ok := h.Undo(d, now)
	if !ok || restored.MutationSeq() <= curSeq {
		t.Fatalf("expected Undo to bump MutationSeq past %d, got ok=%v seq=%d", curSeq, ok, restored.MutationSeq())
	}
}

func TestFocusGoalProgressAndAnnualOverflowCustomWeights(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 45, CompletedAt: now}, now)
	d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 30, CompletedAt: now.AddDate(0, 0, -1)}, now)
	// Older 3-day streak
	for _, off := range []int{-10, -11, -12} {
		d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 20, CompletedAt: now.AddDate(0, 0, off)}, now)
	}
	prog := d.ComputeFocusGoalProgress(now, 90, 200)
	if prog.TodayMinutes != 45 || prog.DailyPercent != 50 || prog.DailyRemaining != 45 || prog.DailyMet {
		t.Fatalf("unexpected daily progress: %+v", prog)
	}
	if prog.WeekMinutes != 45+30 || prog.BestStreakDays < 3 {
		t.Fatalf("unexpected weekly/streak progress: %+v", prog)
	}

	// AnnualMatrix with custom period weights and an overflow Q3 grade after switching to semesters.
	d2 := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	d2.AddGrade(GradeInput{Subject: "Math", Value100: 400, Weight: 1, Period: 1, Date: now}, now)
	d2.AddGrade(GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 2, Date: now}, now)
	// Overflow grade added in Q3 before switching to semesters, with huge raw weight (5.0).
	d2.AddGrade(GradeInput{Subject: "Math", Value100: 200, Weight: 5, Period: 3, Date: now}, now)
	d2.UpdateActiveYearConfig(func(yc *YearConfig) {
		yc.PeriodMode = PeriodModeSemesters
		yc.PeriodWeights = [4]float64{1, 2, 1, 1}
	}, now)
	rows := d2.AnnualMatrix("Math", false)
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	// (4.0*1 + 5.0*2 + 2.0*1) / 4 = 16/4 = 4.00
	if math.Abs(rows[0].YearWeighted-4.0) > 1e-6 {
		t.Fatalf("expected overflow bucket weighted as 1 period -> 4.00, got %.4f", rows[0].YearWeighted)
	}
}

func TestComputeSubjectForecastsAndAcademicHealth(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	// Declining Math grades: 5, 4, 3, 2
	for i, val := range []int{500, 400, 300, 200} {
		d.AddGrade(GradeInput{Subject: "Math", Value100: val, Weight: 1, Period: 1, Date: now.AddDate(0, 0, -10+i*2)}, now)
	}
	// Rising Physics grades: 3, 4, 5
	for i, val := range []int{300, 400, 500} {
		d.AddGrade(GradeInput{Subject: "Physics", Value100: val, Weight: 1, Period: 1, Date: now.AddDate(0, 0, -6+i*2)}, now)
	}
	h := d.ComputeAcademicHealth(1, false, 60, 300, 3, now)
	if h.Score < 0 || h.Score > 100 || len(h.Forecasts) != 2 {
		t.Fatalf("unexpected health report: %+v", h)
	}
	if h.Forecasts[0].Subject != "Math" || h.Forecasts[0].Trend != "down" || h.Forecasts[0].Risk != "at_risk" {
		t.Fatalf("expected Math declining at_risk first, got %+v", h.Forecasts[0])
	}
	if h.Forecasts[1].Subject != "Physics" || h.Forecasts[1].Trend != "up" {
		t.Fatalf("expected Physics trending up, got %+v", h.Forecasts[1])
	}

	// Study insights: peak hour, best weekday, top subject, and under-studied at-risk alert.
	d.AddStudySession(StudySessionInput{Subject: "Physics", Minutes: 90, CompletedAt: time.Date(2026, 12, 22, 18, 15, 0, 0, time.UTC)}, now)
	d.AddStudySession(StudySessionInput{Subject: "Physics", Minutes: 30, CompletedAt: time.Date(2026, 12, 22, 18, 45, 0, 0, time.UTC)}, now)
	ins := d.ComputeStudyInsights(now, 1, false)
	if !ins.HasData || !ins.HasPeakHour || ins.PeakHour != 18 || ins.TopSubject != "Physics" || ins.TopSubjectSharePct != 100 {
		t.Fatalf("unexpected study insights: %+v", ins)
	}
	if !slices.Contains(ins.UnderStudiedAtRisk, "Math") {
		t.Fatalf("expected Math flagged as under-studied at-risk, got %+v", ins.UnderStudiedAtRisk)
	}
}
