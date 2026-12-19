package domain

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestRemarksSeparateEntityResolveAndLegacyMigration(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := &Diary{
		Settings: DefaultSettings(),
		Grades: []Grade{
			{ID: 1, Subject: "Physics", Value: 5, Weight: 1.0, Quarter: 2, Comment: "Lab", Date: now.AddDate(0, 0, -3)},
			{ID: 2, Subject: "Physics", Value: 4, Weight: 1.0, Quarter: 2, Comment: "Quiz", Date: now.AddDate(0, 0, -1)},
			// Simulate legacy v2.9 remark stored inside Grades slice.
			{ID: 3, Subject: "Biology", Value: 0, Weight: 1.0, Quarter: 2, Comment: "Legacy remark", LegacyIsRemark: true, Date: now.AddDate(0, 0, -2)},
		},
	}

	d.Normalize()
	if len(d.Grades) != 2 || len(d.Remarks) != 1 || d.Remarks[0].Subject != "Biology" || d.Remarks[0].Text != "Legacy remark" {
		t.Fatalf("legacy remark migration failed: grades=%+v remarks=%+v", d.Grades, d.Remarks)
	}

	avgBefore := d.OverallAverage(2, false)
	remID := d.AddRemark("Physics", 2, "Forgot lab notebook", now)

	if got := d.OverallAverage(2, false); got != avgBefore {
		t.Fatalf("remarks must never affect OverallAverage: got %.4f want %.4f", got, avgBefore)
	}
	if d.ActiveRemarkCount(2) != 2 || d.RemarkCount(2) != 2 {
		t.Fatalf("expected 2 active/total remarks, got %d/%d", d.ActiveRemarkCount(2), d.RemarkCount(2))
	}

	// Resolving a remark lowers ActiveRemarkCount while keeping RemarkCount and sorting unresolved first.
	d.ToggleRemarkResolvedByID(remID)
	if d.ActiveRemarkCount(2) != 1 || d.RemarkCount(2) != 2 {
		t.Fatalf("expected 1 active / 2 total after resolve, got %d/%d", d.ActiveRemarkCount(2), d.RemarkCount(2))
	}
	filtered := d.FilterRemarks(2, "")
	if len(filtered) != 2 || filtered[0].Resolved || !filtered[1].Resolved {
		t.Fatalf("expected unresolved remark sorted before resolved: %+v", filtered)
	}

	// Merged Grades & Remarks list includes both entities cleanly.
	merged := d.FilterGradesAndRemarks(2, "", SortByDateDesc)
	if len(merged) != 4 {
		t.Fatalf("expected 4 merged entries (2 grades + 2 remarks), got %d", len(merged))
	}
}

func TestWeightProfilesAndSemanticDiffTimeEquality(t *testing.T) {
	cfg := DefaultSettings()
	if len(cfg.WeightPresets()) != 5 || cfg.WeightPresets()[0] != 0.5 {
		t.Fatalf("unexpected default school weight presets: %v", cfg.WeightPresets())
	}
	cfg.WeightProfile = NextWeightProfile(cfg.WeightProfile)
	if cfg.WeightProfile != WeightProfileUniversity || cfg.WeightPresets()[4] != 5.0 {
		t.Fatalf("unexpected university weight presets: %s %v", cfg.WeightProfile, cfg.WeightPresets())
	}
	cfg.WeightProfile = NextWeightProfile(cfg.WeightProfile)
	if cfg.WeightProfile != WeightProfileFlat || len(cfg.WeightPresets()) != 1 {
		t.Fatalf("unexpected flat weight presets: %s %v", cfg.WeightProfile, cfg.WeightPresets())
	}

	// Semantic diff must ignore monotonic clock differences on identical instants.
	d1 := NewDemoDiary("en")
	d2 := d1.Clone()
	for i := range d2.Grades {
		d2.Grades[i].Date = d2.Grades[i].Date.Round(0) // strips monotonic clock reading
	}
	for i := range d2.Remarks {
		d2.Remarks[i].Date = d2.Remarks[i].Date.Round(0)
	}
	for i := range d2.StudySessions {
		d2.StudySessions[i].CompletedAt = d2.StudySessions[i].CompletedAt.Round(0)
	}
	if diff := DiffDiaries(d1, d2); !diff.IsEmpty() {
		t.Fatalf("expected empty semantic diff when only monotonic clock differs, got %+v", diff)
	}
}

func TestBiWeeklyScheduleFiltering(t *testing.T) {
	d := &Diary{Settings: DefaultSettings()}
	d.AddLesson(0, "08:30", "Mathematics", "304", WeekAll)
	d.AddLesson(0, "09:25", "Computer Science", "401", WeekOdd)
	d.AddLesson(0, "09:25", "Physics Lab", "214", WeekEven)

	if got := len(d.LessonsForDayWeek(0, WeekAll)); got != 3 {
		t.Fatalf("expected 3 lessons for WeekAll, got %d", got)
	}
	odd := d.LessonsForDayWeek(0, WeekOdd)
	if len(odd) != 2 || odd[1].Subject != "Computer Science" {
		t.Fatalf("unexpected odd-week schedule: %+v", odd)
	}
	even := d.LessonsForDayWeek(0, WeekEven)
	if len(even) != 2 || even[1].Subject != "Physics Lab" {
		t.Fatalf("unexpected even-week schedule: %+v", even)
	}

	oddDate := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local) // ISO week 51
	if CurrentWeekParity(oddDate) != WeekOdd || CurrentWeekParity(oddDate.AddDate(0, 0, 7)) != WeekEven {
		t.Fatalf("unexpected CurrentWeekParity calculation")
	}
}

func TestQuarterSnapshotsFreezeUnfreezeAndRetroactiveProtection(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := &Diary{Settings: DefaultSettings()}
	id1 := d.AddGrade("Mathematics", 5, 1.0, 1, "Test", now.AddDate(0, -2, 0), false)
	d.AddGrade("Mathematics", 4, 1.0, 2, "Quiz", now, false)

	snap, ok := d.FreezeQuarter(1, now)
	if !ok || snap.Quarter != 1 || snap.Subjects[0].QuarterGrade != 5 {
		t.Fatalf("FreezeQuarter(1) failed: ok=%v snap=%+v", ok, snap)
	}

	d.DeleteGradeByID(id1)
	d.AddGrade("Mathematics", 2, 3.0, 1, "Retroactive edit", now, false)

	rows := d.AnnualMatrix("", false)
	if len(rows) != 1 || !rows[0].Quarters[0].Frozen || rows[0].Quarters[0].QuarterGrade != 5 || rows[0].AnnualGrade != 5 {
		t.Fatalf("frozen Q1 cell should resist retroactive edits: %+v", rows)
	}

	if !d.UnfreezeQuarter(1) {
		t.Fatalf("expected UnfreezeQuarter(1) to return true")
	}
	rowsLive := d.AnnualMatrix("", false)
	if rowsLive[0].Quarters[0].Frozen || rowsLive[0].Quarters[0].QuarterGrade != 2 {
		t.Fatalf("expected unfrozen Q1 to reflect live grade 2: %+v", rowsLive[0].Quarters[0])
	}
}

func TestGradesNeededForFractionalWeightsAndScenarios(t *testing.T) {
	if got := GradesNeededFor(800, 200, 450, 5, 50); got != 4 {
		t.Fatalf("expected 4 grades of 5x0.5 to lift 4.00->4.50, got %d", got)
	}
	if got := SafetyMarginFor(1400, 300, 450, 4, 50); got != 2 {
		t.Fatalf("expected margin of 2x(4x0.5) above 4.50, got %d", got)
	}

	rep := SolveQuarterScenarios(800, 200, 5, 450, 6, 1.0)
	if !rep.Reachable || len(rep.Scenarios) < 2 || rep.Scenarios[0].Count5 != 4 || rep.Scenarios[0].Count4 != 2 {
		t.Fatalf("unexpected scenarios: %+v", rep)
	}
	if unreach := SolveQuarterScenarios(800, 200, 5, 450, 1, 1.0); unreach.Reachable {
		t.Fatalf("expected unreachable in 1 work")
	}
}

func TestSmartQueueRankingAndHistoryDiff(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := &Diary{
		Settings: DefaultSettings(),
		Grades: []Grade{
			{ID: 1, Subject: "Physics", Value: 5, Weight: 1, Quarter: 2, Date: now.AddDate(0, 0, -40)},
			{ID: 2, Subject: "Physics", Value: 2, Weight: 2, Quarter: 2, Date: now.AddDate(0, 0, -2)},
			{ID: 3, Subject: "History", Value: 5, Weight: 1, Quarter: 2, Date: now.AddDate(0, 0, -5)},
		},
		Homeworks: []Homework{
			{ID: 1, Subject: "History", Task: "Read chapter", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: false, Done: false},
			{ID: 2, Subject: "Physics", Task: "Lab problems", DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"), Priority: true, Done: false},
		},
	}

	queue := d.SmartQueue(2, false, now)
	if len(queue) != 2 || queue[0].Subject != "Physics" || !slices.Contains(queue[0].Reasons, "risk") {
		t.Fatalf("unexpected SmartQueue ordering: %+v", queue)
	}

	h := NewHistory(20)
	h.PushLabeled(d, "Added remark")
	d.AddRemark("Physics", 2, "Late to class", now)
	entries := h.UndoEntries(d, 10)
	if len(entries) != 1 || entries[0].Diff.RemarksDelta != -1 || entries[0].Diff.GradesDelta != 0 {
		t.Fatalf("expected RemarksDelta=-1 GradesDelta=0 in undo diff, got %+v", entries[0].Diff)
	}
}

// ── Performance Benchmarks (go test -bench=. ./internal/domain) ──────────────

func newLargeBenchmarkDiary(gradeCount, sessionCount int) (*Diary, time.Time) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.Local)
	d := &Diary{Settings: DefaultSettings()}
	subjects := []string{"Mathematics", "Physics", "Computer Science", "Literature", "History", "Chemistry", "Biology", "English"}

	for i := range gradeCount {
		subj := subjects[i%len(subjects)]
		val := 2 + (i % 4)
		weight := []float64{0.5, 1.0, 1.5, 2.0}[i%4]
		quarter := 1 + (i % 4)
		d.AddGrade(subj, val, weight, quarter, "Benchmark grade", now.AddDate(0, 0, -(i%120)), i%17 == 0)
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
