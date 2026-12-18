package domain

import (
	"testing"
	"time"
)

func TestGradesNeededForFractionalWeights(t *testing.T) {
	tests := []struct {
		name              string
		wSum100, wTot100  int
		threshold100      int
		incomingGrade     int
		incomingWeight100 int
		want              int
	}{
		{"4.00 to 4.50 with 5x1.0", 800, 200, 450, 5, 100, 2},
		{"4.00 to 4.50 with 5x0.5", 800, 200, 450, 5, 50, 4},
		{"4.00 to 4.50 with 5x2.0", 800, 200, 450, 5, 200, 1},
		{"4.00 to custom 4.65 with 5x1.0", 800, 200, 465, 5, 100, 4},
		{"already at exact 4.50 boundary", 900, 200, 450, 5, 100, 0},
		{"unreachable 4.50 with 4s", 800, 200, 450, 4, 100, -1},
		{"3.00 to 3.50 with 4x1.5", 600, 200, 350, 4, 150, 2},
		{"empty subject to 4.50 with 5", 0, 0, 450, 5, 100, 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := GradesNeededFor(tc.wSum100, tc.wTot100, tc.threshold100, tc.incomingGrade, tc.incomingWeight100)
			if got != tc.want {
				t.Fatalf("GradesNeededFor(%d, %d, %d, %d, %d) = %d, want %d",
					tc.wSum100, tc.wTot100, tc.threshold100, tc.incomingGrade, tc.incomingWeight100, got, tc.want)
			}
		})
	}
}

func TestSafetyMarginForFractionalWeights(t *testing.T) {
	tests := []struct {
		name             string
		wSum100, wTot100 int
		threshold100     int
		badGrade         int
		badWeight100     int
		want             int
	}{
		{"4.67 margin for 4x1.0 above 4.50", 1400, 300, 450, 4, 100, 1},
		{"4.67 margin for 4x0.5 above 4.50", 1400, 300, 450, 4, 50, 2},
		{"exact 4.50 boundary has zero margin", 900, 200, 450, 4, 100, 0},
		{"below threshold has zero margin", 800, 200, 450, 4, 100, 0},
		{"5 cannot drop average below 4.50", 1500, 300, 450, 5, 100, -1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := SafetyMarginFor(tc.wSum100, tc.wTot100, tc.threshold100, tc.badGrade, tc.badWeight100)
			if got != tc.want {
				t.Fatalf("SafetyMarginFor = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestSolveQuarterScenarios(t *testing.T) {
	// Current: 4.00 with weight 2.0 (wSum100=800, wTot100=200). Target 4.50 with 6 lessons of weight 1.0.
	// Needed sum over 6 works = 28 -> valid minimal mixes: 4x5+2x4 and 5x5+1x3.
	rep := SolveQuarterScenarios(800, 200, 5, 450, 6, 1.0)
	if !rep.Reachable || len(rep.Scenarios) < 2 {
		t.Fatalf("expected >=2 reachable scenarios, got reachable=%v scenarios=%+v", rep.Reachable, rep.Scenarios)
	}
	if rep.Scenarios[0].Count5 != 4 || rep.Scenarios[0].Count4 != 2 || rep.Scenarios[0].FinalAvg < 4.5 {
		t.Fatalf("unexpected primary scenario: %+v", rep.Scenarios[0])
	}
	if rep.Scenarios[1].Count5 != 5 || rep.Scenarios[1].Count3 != 1 {
		t.Fatalf("unexpected secondary scenario with 3s: %+v", rep.Scenarios[1])
	}

	// Unreachable with only 1 lesson of weight 1.0 (max = 1300/300 = 4.33 < 4.50).
	unreach := SolveQuarterScenarios(800, 200, 5, 450, 1, 1.0)
	if unreach.Reachable {
		t.Fatalf("expected unreachable in 1 lesson, got %+v", unreach)
	}
}

func TestDriftAnomaliesAndDraftIsolation(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.Local)
	d := &Diary{
		Settings: DefaultSettings(),
		Grades: []Grade{
			{ID: 1, Subject: "Physics", Value: 5, Weight: 1.0, Quarter: 2, Date: now.AddDate(0, 0, -40)},
			{ID: 2, Subject: "Physics", Value: 5, Weight: 1.0, Quarter: 2, Date: now.AddDate(0, 0, -35)},
			{ID: 3, Subject: "Physics", Value: 5, Weight: 1.0, Quarter: 2, Date: now.AddDate(0, 0, -10)},
			{ID: 4, Subject: "Physics", Value: 2, Weight: 2.0, Quarter: 2, Comment: "Failed test", Date: now.AddDate(0, 0, -2)},
			{ID: 5, Subject: "Physics", Value: 5, Weight: 3.0, Quarter: 2, Comment: "Forecast retake", Draft: true, Date: now},
		},
	}

	// Official stats (drafts excluded): prior avg = 5.0, recent 30d avg = (5*1 + 2*2)/3 = 3.0 -> drift = -2.0.
	official := d.SubjectStats(2, "", false, now)
	if len(official) != 1 {
		t.Fatalf("expected 1 subject stat, got %d", len(official))
	}
	st := official[0]
	if st.Count != 4 || !st.HasDrift || st.Drift30d > -1.9 {
		t.Fatalf("expected strong negative 30d drift excluding draft, got count=%d hasDrift=%v drift=%.2f", st.Count, st.HasDrift, st.Drift30d)
	}
	if len(st.Anomalies) == 0 || st.Anomalies[0].GradeID != 4 {
		t.Fatalf("expected grade #4 (value 2, weight 2.0) to be flagged as anomaly, got %+v", st.Anomalies)
	}
	if st.HeavyWeightPct != 40 { // weight 2.0 out of 5.0 = 40%
		t.Fatalf("expected HeavyWeightPct=40, got %d", st.HeavyWeightPct)
	}

	// Draft preview enabled: count becomes 5 and average rises significantly.
	withDrafts := d.SubjectStats(2, "", true, now)
	if withDrafts[0].Count != 5 || withDrafts[0].Average <= st.Average {
		t.Fatalf("expected draft grade to increase count and average: official=%.2f draft=%.2f", st.Average, withDrafts[0].Average)
	}
}

func TestSimulateSubjectAndSettingsNormalize(t *testing.T) {
	cfg := Settings{Language: "de", Theme: "invalid", Threshold3: 4.0, Threshold4: 3.0, Threshold5: 4.5}
	cfg.Normalize()
	if cfg.Language != "en" || cfg.Theme != "auto" || cfg.Threshold3 != 2.50 || cfg.Threshold4 != 3.50 || cfg.Threshold5 != 4.50 {
		t.Fatalf("unexpected normalized settings: %+v", cfg)
	}

	base := SubjectStat{Subject: "Mathematics", Count: 2, WeightedSum: 800, TotalWeight: 200, Average: 4.0, QuarterGrade: 4, Min: 4, Max: 4, Trend: []int{4, 4}}
	sim := SimulateSubject(base, []SimulatedGrade{{Value: 5, Weight: 2.0}}, cfg)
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
			{ID: 2, Subject: "Mathematics", Value: 4, Weight: 1, Quarter: 1, Date: time.Now()},
			{ID: 3, Subject: "Mathematics", Value: 4, Weight: 1, Quarter: 2, Date: time.Now()},
			{ID: 4, Subject: "Mathematics", Value: 5, Weight: 2, Quarter: 3, Date: time.Now()},
			{ID: 5, Subject: "Mathematics", Value: 5, Weight: 1, Quarter: 4, Date: time.Now()},
			{ID: 6, Subject: "Physics", Value: 3, Weight: 1, Quarter: 1, Date: time.Now()},
			{ID: 7, Subject: "Physics", Value: 4, Weight: 1, Quarter: 2, Date: time.Now()},
		},
	}
	d.UpsertSubjectNote("Mathematics", "Dr. Smith", "", 5)

	rows := d.AnnualMatrix("", false)
	if len(rows) != 2 || rows[0].AnnualGrade != 5 || rows[1].AnnualGrade != 4 {
		t.Fatalf("unexpected annual matrix: %+v", rows)
	}
}

func TestStudyAnalyticsHeatmapAndHistory(t *testing.T) {
	now := time.Date(2026, 12, 18, 16, 0, 0, 0, time.Local)
	d := NewDemoDiary("en")

	summary := d.StudyAnalytics(now)
	if summary.TotalCount == 0 || summary.TotalMinutes <= 0 {
		t.Fatalf("expected seeded study analytics, got %+v", summary)
	}

	hm := d.StudyHeatmap(now, 12, "")
	if hm.Weeks != 12 || hm.ActiveDays == 0 {
		t.Fatalf("expected active 12-week heatmap, got %+v", hm)
	}

	h := NewHistory(10)
	origCount := len(d.Grades)
	h.Push(d)
	d.DeleteGradeByID(d.Grades[0].ID)
	restored, ok := h.Undo(d)
	if !ok || len(restored.Grades) != origCount {
		t.Fatalf("undo failed: ok=%v len=%d", ok, len(restored.Grades))
	}
}
