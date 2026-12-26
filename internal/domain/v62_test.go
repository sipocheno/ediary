package domain

import (
	"testing"
	"time"
)

func TestAttestatGrade11AndGrade9Rules(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	d := NewEmptyDiary("Анна", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	// Seed 10th and 11th grade marks for Алгебра: [4,5,5,5,5,5] -> mean 4.83 -> 5
	for _, m := range []int{400, 500, 500} {
		d.UpsertFinalGrade(FinalGrade{AcademicYear: "2025/2026", Subject: "Алгебра", Kind: FinalKindPeriod, Value100: m}, now)
	}
	d.UpsertFinalGrade(FinalGrade{AcademicYear: "2026/2027", Subject: "Алгебра", Kind: FinalKindYear, Value100: 500}, now)
	// Физика: [4,5] -> mean 4.50 -> mathematically rounds UP to 5!
	d.UpsertFinalGrade(FinalGrade{AcademicYear: "2025/2026", Subject: "Физика", Kind: FinalKindYear, Value100: 400}, now)
	d.UpsertFinalGrade(FinalGrade{AcademicYear: "2026/2027", Subject: "Физика", Kind: FinalKindYear, Value100: 500}, now)
	// История: 4 (single 4 -> Silver eligible, not Gold)
	d.UpsertFinalGrade(FinalGrade{AcademicYear: "2026/2027", Subject: "История", Kind: FinalKindYear, Value100: 400}, now)

	rep := ComputeAttestat(d, 11, nil)
	if rep.FivesCount != 2 || rep.FoursCount != 1 {
		t.Fatalf("expected 2 fives and 1 four, got %+v", rep)
	}
	if rep.GoldEligible || !rep.SilverEligible {
		t.Fatalf("expected silver eligible and not gold with 1 four: %+v", rep)
	}

	// What-if override История -> 5 unlocks Gold!
	repGold := ComputeAttestat(d, 11, map[string]int{"История": 5})
	if !repGold.GoldEligible || repGold.Average != 5.0 {
		t.Fatalf("expected gold eligible with what-if override, got %+v", repGold)
	}

	// Grade 9: year=4, exam=5 -> (4+5)/2 = 4.5 -> 5!
	d9 := NewEmptyDiary("Пётр", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	d9.UpsertFinalGrade(FinalGrade{AcademicYear: "2026/2027", Subject: "Математика", Kind: FinalKindYear, Value100: 400}, now)
	d9.UpsertFinalGrade(FinalGrade{AcademicYear: "2026/2027", Subject: "Математика", Kind: FinalKindExam, Value100: 500}, now)
	rep9 := ComputeAttestat(d9, 9, nil)
	if len(rep9.Subjects) != 1 || rep9.Subjects[0].FinalMark != 5 || !rep9.GoldEligible {
		t.Fatalf("expected grade 9 (4+5)/2=5 gold, got %+v", rep9)
	}
}

func TestActivitiesSubtractPlannerCapacity(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC) // Monday
	d := NewEmptyDiary("Макс", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)
	opts := DefaultWeekPlanOptions()
	opts.Days = 1
	opts.DailyBudgetMin = 240
	opts.StartHour = 15
	opts.EndHour = 19 // 4h window = 240m available; 2h activity leaves 120m!

	before := d.ComputeWeekPlan(opts, 0, false, now)
	d.AddActivity(ActivityInput{
		Title:     "Тренировка",
		Category:  ActivityCatSport,
		Day:       0, // Monday
		StartTime: "16:00",
		EndTime:   "18:00",
	}, now)
	after := d.ComputeWeekPlan(opts, 0, false, now)
	if after.Days[0].CapacityMin != before.Days[0].CapacityMin-120 {
		t.Fatalf("expected activity to subtract 120m capacity: before=%d after=%d",
			before.Days[0].CapacityMin, after.Days[0].CapacityMin)
	}
}
