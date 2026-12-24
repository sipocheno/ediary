package domain

import (
	"math"
	"testing"
	"time"
)

func TestFSRS6EngineAndSM2ConversionAndCram(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	cfg := DefaultSettings(now)
	cfg.ReviewAlgorithm = ReviewAlgoFSRS6
	cfg.FSRSDesiredRetention = 0.90
	d := NewEmptyDiary("FSRS", cfg, DefaultYearConfig("2026/2027"), now)

	id1 := d.AddReviewCard(ReviewCardInput{Subject: "Math", Prompt: "2+2?", Answer: "4"}, now)
	id2 := d.AddReviewCard(ReviewCardInput{Subject: "Physics", Prompt: "F=?", Answer: "ma"}, now)

	// Rating Good then Easy must increase stability and keep values finite.
	c1, ok := d.ReviewCardGrade(id1, 3, now)
	if !ok || c1.Scheduler != ReviewAlgoFSRS6 || c1.Stability <= 0 || math.IsNaN(c1.Stability) || math.IsInf(c1.Stability, 0) {
		t.Fatalf("unexpected first FSRS-6 Good step: %+v ok=%v", c1, ok)
	}
	s1 := c1.Stability
	later := now.AddDate(0, 0, c1.IntervalDays)
	c1b, _ := d.ReviewCardGrade(id1, 4, later)
	if c1b.Stability <= s1 || c1b.IntervalDays < 1 || c1b.IntervalDays > fsrsMaxInterval {
		t.Fatalf("expected stability growth on Easy: before=%.2f after=%+v", s1, c1b)
	}
	// Rating Again must lower stability and increment Lapses.
	c1c, _ := d.ReviewCardGrade(id1, 1, later.AddDate(0, 0, c1b.IntervalDays))
	if c1c.Stability >= c1b.Stability || c1c.Lapses != 1 || c1c.State != CardStateRelearning {
		t.Fatalf("expected forget drop on Again: prev=%.2f after=%+v", c1b.Stability, c1c)
	}

	// SM-2 -> FSRS-6 conversion keeps NextReview intact.
	origDue := "2026-12-30"
	d.ReviewCards[1].IntervalDays = 10
	d.ReviewCards[1].EaseFactor = 2.6
	d.ReviewCards[1].NextReview = origDue
	d.ReviewCards[1].TotalReviews = 3
	if conv := d.ConvertReviewCardsToFSRS6(now); conv == 0 {
		t.Fatalf("expected card %d converted", id2)
	}
	got2, _ := d.GetReviewCardByID(id2)
	if got2.NextReview != origDue || got2.Stability <= 0 || got2.Difficulty < 1 || got2.Difficulty > 10 {
		t.Fatalf("unexpected SM-2 -> FSRS-6 conversion: %+v", got2)
	}

	// Cram mode must NEVER mutate SM-2 or FSRS fields.
	before := got2
	q := d.BuildCramQueue(CramFilter{Subject: "Physics"})
	if len(q) != 1 || q[0].ID != id2 {
		t.Fatalf("unexpected cram queue: %+v", q)
	}
	q[0].Stability = 999
	after, _ := d.GetReviewCardByID(id2)
	if after.Stability != before.Stability || after.NextReview != before.NextReview || after.IntervalDays != before.IntervalDays {
		t.Fatalf("Cram mutated original card: before=%+v after=%+v", before, after)
	}

	// Preview intervals and retrievability stay valid and finite.
	piv := PreviewReviewIntervals(after, ReviewAlgoFSRS6, 0.90, now)
	for i, iv := range piv {
		if iv < 1 || iv > fsrsMaxInterval {
			t.Fatalf("invalid preview interval[%d]=%d", i, iv)
		}
	}
	r := CardRetrievability(after, now)
	if r < 0 || r > 1 || math.IsNaN(r) {
		t.Fatalf("invalid retrievability: %v", r)
	}
}

func TestReadingPacerAndPinnedTimeboxesNoOverlap(t *testing.T) {
	now := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC) // Monday
	cfg := DefaultSettings(now)
	cfg.RestWeekdays = []int{6} // Sunday
	cfg.FocusDailyGoalMin = 180
	d := NewEmptyDiary("Plan", cfg, DefaultYearConfig("2026/2027"), now)

	// Holiday on Wednesday 2026-12-23 reduces study days.
	d.AddHoliday(HolidayInput{Name: "Break", StartDate: "2026-12-23", EndDate: "2026-12-23"}, now)
	rID := d.AddReadingItem(ReadingItemInput{
		Subject:       "History",
		Title:         "World History Vol 1",
		Kind:          ReadingKindBook,
		UnitLabel:     "pages",
		TotalUnits:    60,
		DueDate:       "2026-12-27", // Mon..Sun (7 days - 1 holiday - 1 Sunday = 5 study days -> 12 p/day)
		EstMinPerUnit: 2,
	}, now)
	it, ok := d.GetReadingItemByID(rID)
	if !ok {
		t.Fatalf("missing reading item")
	}
	pace := d.ComputeReadingPace(it, now)
	if pace.StudyDaysLeft != 5 || pace.UnitsPerDay != 12 {
		t.Fatalf("unexpected reading pace (expected 5 days, 12 pages/day): %+v", pace)
	}

	// Pin a 60m block at 10:00..11:00 on Monday; auto blocks must NOT overlap [600, 660).
	if _, ok := d.AddPinnedTimebox(PinnedTimeboxInput{
		Date:        "2026-12-21",
		StartMin:    600,
		DurationMin: 60,
		Kind:        TimeboxKindHW,
		Subject:     "Math",
		Title:       "Pinned Block",
	}, now); !ok {
		t.Fatalf("failed to add pinned timebox")
	}
	d.AddHomework(HomeworkInput{Subject: "Physics", Task: "HW1", DueDate: "2026-12-21", EstMinutes: 45}, now)
	plan := d.ComputeWeekPlan(WeekPlanOptions{Days: 3, StartHour: 9, EndHour: 22, DailyBudgetMin: 180, RespectRestDays: true}, 0, false, now)
	if len(plan.Days) == 0 {
		t.Fatalf("empty plan")
	}
	blocks := plan.Days[0].Blocks
	var foundPinned, foundReading bool
	for i, a := range blocks {
		if a.Pinned && a.Title == "Pinned Block" {
			foundPinned = true
		}
		if a.Kind == TargetKindReading && a.TargetID == rID {
			foundReading = true
		}
		aStart, _ := parseClockMinutes(a.StartTime)
		aEnd, _ := parseClockMinutes(a.EndTime)
		for j := i + 1; j < len(blocks); j++ {
			bStart, _ := parseClockMinutes(blocks[j].StartTime)
			bEnd, _ := parseClockMinutes(blocks[j].EndTime)
			if aStart < bEnd && aEnd > bStart {
				t.Fatalf("overlapping blocks on day 0: %+v and %+v", a, blocks[j])
			}
		}
	}
	if !foundPinned {
		t.Fatalf("expected pinned timebox in day 0 blocks: %+v", blocks)
	}
	if !foundReading {
		// Reading may spill to day 1 or stay on day 0 depending on budget; check across days.
		for _, dy := range plan.Days {
			for _, b := range dy.Blocks {
				if b.Kind == TargetKindReading && b.TargetID == rID {
					foundReading = true
				}
			}
		}
		if !foundReading {
			t.Fatalf("expected Reading Pacer block scheduled in week plan: %+v", plan.Days)
		}
	}

	fc := BuildWorkloadForecast(d, now, 30, now)
	if fc.Days[2].IsHoliday && len(fc.Days[2].Items) > 0 {
		for _, fi := range fc.Days[2].Items {
			if fi.Kind == "reading" {
				t.Fatalf("reading should not be loaded onto holiday: %+v", fc.Days[2])
			}
		}
	}
}
