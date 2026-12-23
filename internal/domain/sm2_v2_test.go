package domain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestClozeParserAndRenderer(t *testing.T) {
	// Plain text.
	if HasCloze("Simple question") {
		t.Fatal("expected plain text to have no cloze")
	}
	if got := RenderClozeMasked("Simple question"); got != "Simple question" {
		t.Fatalf("unexpected plain masked: %q", got)
	}

	// Cyrillic + multiple clozes + hint.
	src := "Столица {{России::страна}} — {{Москва}}, формула воды {{H2O}}."
	if !HasCloze(src) {
		t.Fatal("expected cloze to be detected")
	}
	if got := RenderClozeMasked(src); got != "Столица [страна] — [...], формула воды [...]." {
		t.Fatalf("unexpected masked: %q", got)
	}
	if got := RenderClozeRevealed(src); got != "Столица России — Москва, формула воды H2O." {
		t.Fatalf("unexpected revealed: %q", got)
	}
	wantAns := []string{"России", "Москва", "H2O"}
	if got := ExtractClozeAnswers(src); !slices.Equal(got, wantAns) {
		t.Fatalf("answers mismatch: got %v want %v", got, wantAns)
	}

	// Anki round-trip normalization.
	anki := "F = {{c1::m·a::сила}} and E = {{c2::mc^2}}"
	norm := NormalizeAnkiCloze(anki)
	if norm != "F = {{m·a::сила}} and E = {{mc^2}}" {
		t.Fatalf("NormalizeAnkiCloze got %q", norm)
	}
	if back := FormatAnkiCloze(norm); back != anki {
		t.Fatalf("FormatAnkiCloze round-trip got %q want %q", back, anki)
	}

	// Malformed / empty braces stay literal safely.
	cases := []struct {
		in   string
		want string
	}{
		{"Empty {{}} and {{   }}", "Empty {{}} and {{   }}"},
		{"Unclosed {{abc", "Unclosed {{abc"},
		{"Stray }} brace", "Stray }} brace"},
		{"Broken {{outer {{inner}}", "Broken {{outer [...]"},
	}
	for _, tc := range cases {
		if got := RenderClozeMasked(tc.in); got != tc.want {
			t.Errorf("RenderClozeMasked(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCramFilterAndSM2LapsesInvariant(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)

	id1 := d.AddReviewCard(ReviewCardInput{Subject: "Math", Deck: "Calc", Tags: []string{"exam", "hard"}, Prompt: "Derivative of sin(x)", Answer: "cos(x)", ExamTrackID: 1}, now)
	id2 := d.AddReviewCard(ReviewCardInput{Subject: "Physics", Deck: "Optics", Tags: []string{"lab"}, Prompt: "Snell law {{n1 sin a1 = n2 sin a2}}", ExamTrackID: 2}, now)

	// Mark card 1 as Again twice -> becomes leech (Lapses=2).
	_, _ = d.ReviewCardGradeSM2(id1, 1, now)
	c1, _ := d.ReviewCardGradeSM2(id1, 1, now)
	if c1.Lapses != 2 || c1.TotalReviews != 2 {
		t.Fatalf("expected Lapses=2 TotalReviews=2, got %+v", c1)
	}
	if !IsHardReviewCard(c1) {
		t.Fatal("expected card 1 to be classified as hard/leech")
	}

	// Build Cram queue with various filters and verify SM-2 state is untouched.
	hardQ := d.BuildCramQueue(CramFilter{HardOnly: true})
	if len(hardQ) != 1 || hardQ[0].ID != id1 {
		t.Fatalf("expected only leech card in HardOnly cram, got %+v", hardQ)
	}
	trackQ := d.BuildCramQueue(CramFilter{ExamTrackID: 2})
	if len(trackQ) != 1 || trackQ[0].ID != id2 {
		t.Fatalf("expected only track 2 card, got %+v", trackQ)
	}
	tagQ := d.BuildCramQueue(CramFilter{Tag: "#exam"})
	if len(tagQ) != 1 || tagQ[0].ID != id1 {
		t.Fatalf("expected only #exam card, got %+v", tagQ)
	}

	// Mutating returned slice must not mutate diary.
	hardQ[0].IntervalDays = 999
	hardQ[0].Tags[0] = "corrupt"
	after, _ := d.GetReviewCardByID(id1)
	if after.IntervalDays != c1.IntervalDays || after.EaseFactor != c1.EaseFactor || after.NextReview != c1.NextReview || after.Tags[0] != "exam" {
		t.Fatalf("Cram mutated SM-2 card state: before=%+v after=%+v", c1, after)
	}
}

func TestWeekStudyPlanPrioritizesMockErrorsAndLeeches(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	d := NewEmptyDiary("Alex", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)

	// Add an exam prep track with a recent mock error (no Exam row needed!).
	trID := d.AddExamPrepTrack(ExamPrepTrackInput{
		Subject:     "Informatics",
		Title:       "EGE CS",
		ExamType:    "ЕГЭ",
		TargetScore: 90,
		MaxScore:    100,
		ExamDate:    now.AddDate(0, 0, 5).Format("2006-01-02"),
	}, now)
	tpID, _ := d.AddExamTopic(trID, "DP", now)
	_, _ = d.AddMockAttempt(trID, MockAttemptInput{
		Date:        now.Format("2006-01-02"),
		ScaledScore: 70,
		Mistakes:    []MockMistake{{TopicID: tpID, TopicTitle: "DP", Note: "Base case bug"}},
	}, now)

	// Add a leech card.
	rcID := d.AddReviewCard(ReviewCardInput{
		Subject:     "Informatics",
		Prompt:      "DP complexity",
		ExamTrackID: trID,
	}, now)
	_, _ = d.ReviewCardGradeSM2(rcID, 1, now)
	_, _ = d.ReviewCardGradeSM2(rcID, 1, now)
	// Make card due today again for planner review block.
	d.ReviewCards[0].NextReview = now.Format("2006-01-02")

	plan := d.ComputeWeekPlan(DefaultWeekPlanOptions(), 0, false, now)
	foundErrTrack := false
	foundErrReview := false
	for _, day := range plan.Days {
		for _, blk := range day.Blocks {
			if blk.Kind == TargetKindExam && blk.Subject == "Informatics" && blk.ErrorPriority && blk.ErrorCount >= 2 {
				foundErrTrack = true
			}
			if blk.Kind == TargetKindReview && blk.ErrorPriority && strings.Contains(blk.Title, "hard") {
				foundErrReview = true
			}
		}
	}
	if !foundErrTrack {
		t.Fatalf("expected error-prioritized exam prep block in plan: %+v", plan.Days)
	}
	if !foundErrReview {
		t.Fatalf("expected leech-aware review block in plan: %+v", plan.Days)
	}
}
