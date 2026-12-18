package domain

import (
	"testing"
	"time"
)

func TestGradesNeededFor(t *testing.T) {
	tests := []struct {
		name           string
		wSum, wTotal   int
		threshold100   int
		incomingGrade  int
		incomingWeight int
		want           int
	}{
		{"4.00 to 4.50 with 5x1", 8, 2, 450, 5, 1, 2},
		{"4.00 to 4.50 with 5x2", 8, 2, 450, 5, 2, 1},
		{"4.00 to custom 4.65 with 5x1", 8, 2, 465, 5, 1, 4},
		{"already at exact 4.50 boundary", 9, 2, 450, 5, 1, 0},
		{"unreachable 4.50 with 4s", 8, 2, 450, 4, 1, -1},
		{"3.00 to 3.50 with 4x1", 6, 2, 350, 4, 1, 2},
		{"empty subject to 4.50 with 5", 0, 0, 450, 5, 1, 1},
		{"empty subject to 4.50 with 4", 0, 0, 450, 4, 1, -1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := GradesNeededFor(tc.wSum, tc.wTotal, tc.threshold100, tc.incomingGrade, tc.incomingWeight)
			if got != tc.want {
				t.Fatalf("GradesNeededFor(%d, %d, %d, %d, %d) = %d, want %d",
					tc.wSum, tc.wTotal, tc.threshold100, tc.incomingGrade, tc.incomingWeight, got, tc.want)
			}
		})
	}
}

func TestSafetyMarginFor(t *testing.T) {
	tests := []struct {
		name         string
		wSum, wTotal int
		threshold100 int
		badGrade     int
		badWeight    int
		want         int
	}{
		{"4.67 margin for 4x1 above 4.50", 14, 3, 450, 4, 1, 1},
		{"exact 4.50 boundary has zero margin", 9, 2, 450, 4, 1, 0},
		{"below threshold has zero margin", 8, 2, 450, 4, 1, 0},
		{"5 cannot drop average below 4.50", 15, 3, 450, 5, 1, -1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := SafetyMarginFor(tc.wSum, tc.wTotal, tc.threshold100, tc.badGrade, tc.badWeight)
			if got != tc.want {
				t.Fatalf("SafetyMarginFor = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestSimulateSubjectAndSettingsNormalize(t *testing.T) {
	cfg := Settings{Language: "de", Theme: "invalid", Threshold3: 4.0, Threshold4: 3.0, Threshold5: 4.5}
	cfg.Normalize()
	if cfg.Language != "en" || cfg.Theme != "auto" || cfg.Threshold3 != 2.50 || cfg.Threshold4 != 3.50 || cfg.Threshold5 != 4.50 {
		t.Fatalf("unexpected normalized settings: %+v", cfg)
	}

	base := SubjectStat{Subject: "Mathematics", Count: 2, WeightedSum: 8, TotalWeight: 2, Average: 4.0, QuarterGrade: 4, Min: 4, Max: 4, Trend: []int{4, 4}}
	sim := SimulateSubject(base, []SimulatedGrade{{Value: 5, Weight: 2}}, cfg)
	if sim.QuarterGrade != 5 || sim.Average != 4.5 {
		t.Fatalf("unexpected simulation result: avg=%.2f q=%d", sim.Average, sim.QuarterGrade)
	}
	if len(base.Trend) != 2 || len(sim.Trend) != 3 {
		t.Fatalf("base trend mutated or sim trend invalid: base=%v sim=%v", base.Trend, sim.Trend)
	}
}

func TestAnnualMatrix(t *testing.T) {
	d := &Diary{
		Settings: DefaultSettings(),
		Grades: []Grade{
			{ID: 1, Subject: "Mathematics", Value: 5, Weight: 1, Quarter: 1, Date: time.Now()},
			{ID: 2, Subject: "Mathematics", Value: 4, Weight: 1, Quarter: 1, Date: time.Now()}, // Q1: 4.50 -> 5
			{ID: 3, Subject: "Mathematics", Value: 4, Weight: 1, Quarter: 2, Date: time.Now()}, // Q2: 4.00 -> 4
			{ID: 4, Subject: "Mathematics", Value: 5, Weight: 2, Quarter: 3, Date: time.Now()}, // Q3: 5.00 -> 5
			{ID: 5, Subject: "Mathematics", Value: 5, Weight: 1, Quarter: 4, Date: time.Now()}, // Q4: 5.00 -> 5
			{ID: 6, Subject: "Physics", Value: 3, Weight: 1, Quarter: 1, Date: time.Now()},     // Q1: 3.00 -> 3
			{ID: 7, Subject: "Physics", Value: 4, Weight: 1, Quarter: 2, Date: time.Now()},     // Q2: 4.00 -> 4
		},
	}
	d.UpsertSubjectNote("Mathematics", "Dr. Smith", "", 5)

	rows := d.AnnualMatrix("")
	if len(rows) != 2 {
		t.Fatalf("expected 2 subjects in annual matrix, got %d", len(rows))
	}

	mathRow := rows[0]
	if mathRow.Subject != "Mathematics" || mathRow.QuartersCount != 4 || mathRow.AnnualGrade != 5 || mathRow.PersonalGoal != 5 {
		t.Fatalf("unexpected Math annual row: %+v", mathRow)
	}
	if mathRow.Quarters[0].QuarterGrade != 5 || mathRow.Quarters[1].QuarterGrade != 4 ||
		mathRow.Quarters[2].QuarterGrade != 5 || mathRow.Quarters[3].QuarterGrade != 5 {
		t.Fatalf("unexpected Math quarter grades: %+v", mathRow.Quarters)
	}

	physRow := rows[1]
	// Physics has Q1=3, Q2=4 -> avg 3.50 -> AnnualGrade 4; Q3 & Q4 empty.
	if physRow.QuartersCount != 2 || physRow.AnnualAvg != 3.5 || physRow.AnnualGrade != 4 || physRow.Quarters[2].Count != 0 {
		t.Fatalf("unexpected Physics annual row: %+v", physRow)
	}

	filtered := d.AnnualMatrix("phys")
	if len(filtered) != 1 || filtered[0].Subject != "Physics" {
		t.Fatalf("unexpected filtered matrix: %+v", filtered)
	}
}

func TestWeeklyAveragesNotesGoalsAndRename(t *testing.T) {
	d := &Diary{
		Settings: DefaultSettings(),
		Grades: []Grade{
			{ID: 1, Subject: "Mathematics", Value: 3, Weight: 1, Quarter: 2, Date: time.Date(2026, 11, 4, 10, 0, 0, 0, time.Local)},
			{ID: 2, Subject: "Mathematics", Value: 5, Weight: 1, Quarter: 2, Date: time.Date(2026, 11, 11, 10, 0, 0, 0, time.Local)},
			{ID: 3, Subject: "Mathematics", Value: 5, Weight: 2, Quarter: 2, Date: time.Date(2026, 11, 18, 10, 0, 0, 0, time.Local)},
		},
	}

	pts := d.WeeklyAverages(2, "Mathematics", 10)
	if len(pts) != 3 || pts[0].Label != "02.11" || pts[2].CumulativeAvg != 4.5 {
		t.Fatalf("unexpected weekly buckets: %+v", pts)
	}

	d.UpsertSubjectNote("Mathematics", "Dr. Smith", "Focus on trigonometry", 5)
	d.AddStudySession("Mathematics", 25, "Practice", time.Now())

	updated := d.RenameSubject("Mathematics", "Algebra")
	if updated != 5 {
		t.Fatalf("expected 5 updated records (3 grades + 1 note + 1 study session), got %d", updated)
	}
	note, ok := d.GetSubjectNote("Algebra")
	if !ok || note.Teacher != "Dr. Smith" || note.TargetGrade != 5 {
		t.Fatalf("expected moved subject note with goal, got ok=%v note=%+v", ok, note)
	}
	if deleted := d.UpsertSubjectNote("Algebra", "", "", 0); !deleted {
		t.Fatalf("expected clearing all fields to delete note")
	}
}

func TestStudyAnalyticsAndStreak(t *testing.T) {
	now := time.Date(2026, 12, 18, 18, 0, 0, 0, time.Local)
	d := &Diary{Settings: DefaultSettings()}
	d.AddStudySession("Physics", 25, "", now.AddDate(0, 0, -2))
	d.AddStudySession("Mathematics", 50, "", now.AddDate(0, 0, -1))
	d.AddStudySession("Mathematics", 25, "", now.Add(-1*time.Hour))
	d.AddStudySession("History", 30, "", now.AddDate(0, 0, -5))

	summary := d.StudyAnalytics(now)
	if summary.TodayMinutes != 25 || summary.TotalMinutes != 130 || summary.TotalCount != 4 {
		t.Fatalf("unexpected totals: %+v", summary)
	}
	if summary.StreakDays != 3 {
		t.Fatalf("expected 3-day streak, got %d", summary.StreakDays)
	}
	if len(summary.BySubject) != 3 || summary.BySubject[0].Subject != "Mathematics" || summary.BySubject[0].Minutes != 75 {
		t.Fatalf("unexpected per-subject breakdown: %+v", summary.BySubject)
	}
}

func TestStudyHeatmap(t *testing.T) {
	now := time.Date(2026, 12, 18, 16, 0, 0, 0, time.Local)
	d := &Diary{Settings: DefaultSettings()}

	d.AddStudySession("Mathematics", 15, "", time.Date(2026, 12, 14, 10, 0, 0, 0, time.Local))
	d.AddStudySession("Mathematics", 30, "", time.Date(2026, 12, 15, 10, 0, 0, 0, time.Local))
	d.AddStudySession("Physics", 75, "", time.Date(2026, 12, 16, 10, 0, 0, 0, time.Local))
	d.AddStudySession("Mathematics", 60, "", time.Date(2026, 12, 18, 9, 0, 0, 0, time.Local))
	d.AddStudySession("Physics", 70, "", time.Date(2026, 12, 18, 14, 0, 0, 0, time.Local))
	d.AddStudySession("History", 50, "", now.AddDate(0, 0, -100))

	hm := d.StudyHeatmap(now, 12, "")
	if hm.Weeks != 12 || len(hm.Columns) != 12 || len(hm.WeekStarts) != 12 {
		t.Fatalf("unexpected heatmap dimensions: weeks=%d cols=%d", hm.Weeks, len(hm.Columns))
	}
	if hm.ActiveDays != 4 || hm.TotalMinutes != 250 || hm.MaxMinutes != 130 {
		t.Fatalf("unexpected heatmap aggregates: active=%d total=%d max=%d", hm.ActiveDays, hm.TotalMinutes, hm.MaxMinutes)
	}

	lastWeek := hm.Columns[11]
	if lastWeek[0].Level != 1 || lastWeek[1].Level != 2 || lastWeek[2].Level != 3 || lastWeek[3].Level != 0 || lastWeek[4].Level != 4 {
		t.Fatalf("unexpected intensity levels in current week: %+v", lastWeek)
	}
	if !lastWeek[5].Future || !lastWeek[6].Future {
		t.Fatalf("expected Saturday and Sunday of current week to be marked Future")
	}

	mathHM := d.StudyHeatmap(now, 12, "Mathematics")
	if mathHM.ActiveDays != 3 || mathHM.TotalMinutes != 105 || mathHM.Columns[11][4].Level != 3 {
		t.Fatalf("unexpected subject-filtered heatmap: active=%d total=%d friLevel=%d",
			mathHM.ActiveDays, mathHM.TotalMinutes, mathHM.Columns[11][4].Level)
	}
}

func TestHistoryUndoRedo(t *testing.T) {
	h := NewHistory(10)
	d := NewDemoDiary("en")
	origCount := len(d.Grades)

	h.Push(d)
	d.DeleteGradeByID(d.Grades[0].ID)
	if len(d.Grades) != origCount-1 {
		t.Fatalf("expected grade deletion")
	}

	restored, ok := h.Undo(d)
	if !ok || len(restored.Grades) != origCount {
		t.Fatalf("undo failed: ok=%v len=%d", ok, len(restored.Grades))
	}

	redone, ok := h.Redo(restored)
	if !ok || len(redone.Grades) != origCount-1 {
		t.Fatalf("redo failed: ok=%v len=%d", ok, len(redone.Grades))
	}
}
