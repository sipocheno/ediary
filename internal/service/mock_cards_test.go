package service

import (
	"strings"
	"testing"
	"time"

	"ediary/internal/domain"
)

func TestCompleteMockRunPipeline(t *testing.T) {
	loc := time.FixedZone("MSK", 3*3600)
	now := time.Date(2026, 12, 22, 18, 30, 0, 0, loc)
	d := NewEmptyDiaryForTest(now)

	trID := d.AddExamPrepTrack(domain.ExamPrepTrackInput{
		Subject:     "Mathematics",
		Title:       "EGE Math",
		ExamType:    "ЕГЭ",
		TargetScore: 86,
		MaxScore:    100,
	}, now)
	tp1, _ := d.AddExamTopic(trID, "Parameters", now)
	_, _ = d.CycleExamTopicStatus(trID, tp1, now) // progress
	_, _ = d.CycleExamTopicStatus(trID, tp1, now) // mastered

	req := CompleteMockRunRequest{
		TrackID:     trID,
		Date:        now.Format("2006-01-02"),
		RawScore:    24,
		ScaledScore: 80,
		DurationSec: 5400, // 90m
		Notes:       "Variant 4",
		Mistakes: []domain.MockMistake{
			{TopicID: tp1, Note: "Lost boundary root"},
			{TopicTitle: "Stereometry", Note: "Wrong dihedral angle"},
		},
		CreateCards: true,
		LogFocus:    true,
	}

	res, err := CompleteMockRun(d, req, now)
	if err != nil {
		t.Fatalf("CompleteMockRun: %v", err)
	}
	if res.CreatedCards != 2 || res.SkippedDupCards != 0 || res.DemotedTopics != 1 || !res.FocusLogged || res.FocusMinutes != 90 {
		t.Fatalf("unexpected CompleteMockRun result: %+v", res)
	}
	// Mastered topic must be demoted to progress.
	if res.Track.Topics[0].Status != domain.TopicStatusProgress {
		t.Fatalf("expected topic demoted to progress, got %q", res.Track.Topics[0].Status)
	}
	// Cards must be linked to track & topic.
	if len(d.ReviewCards) != 2 || d.ReviewCards[0].ExamTrackID != trID || d.ReviewCards[0].TopicID != tp1 {
		t.Fatalf("unexpected review cards: %+v", d.ReviewCards)
	}
	// Focus session must preserve now.Location().
	if len(d.StudySessions) != 1 || d.StudySessions[0].Minutes != 90 || d.StudySessions[0].CompletedAt.Location().String() != loc.String() {
		t.Fatalf("unexpected study session: %+v", d.StudySessions)
	}

	// Re-running with same mistakes must deduplicate cards.
	res2, err := CompleteMockRun(d, req, now)
	if err != nil {
		t.Fatalf("second CompleteMockRun: %v", err)
	}
	if res2.CreatedCards != 0 || res2.SkippedDupCards != 2 {
		t.Fatalf("expected 0 created / 2 skipped on duplicate mistakes, got %+v", res2)
	}
}

func TestImportExportCardsAnkiTSVAndMarkdown(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	d := NewEmptyDiaryForTest(now)

	tsv := strings.Join([]string{
		"#separator:tab",
		"Capital of {{c1::France::country}} is {{c2::Paris}}\tEurope\tgeo exam\tGeography",
		"2+2\t4\tbasic\tMath",
		"2+2\t4\tbasic\tMath", // duplicate
		"bad line without tab or cloze",
	}, "\n")

	rep, err := ImportCards(d, "deck.tsv", []byte(tsv), "General", now)
	if err != nil {
		t.Fatalf("ImportCards TSV: %v", err)
	}
	if rep.Added != 2 || rep.Skipped != 1 || rep.Errors != 1 {
		t.Fatalf("unexpected TSV report: %+v", rep)
	}
	if d.ReviewCards[0].Prompt != "Capital of {{France::country}} is {{Paris}}" {
		t.Fatalf("Anki cloze not normalized: %q", d.ReviewCards[0].Prompt)
	}

	// Export back to Anki TSV and check {{c1::...}}.
	exportedTSV := string(ExportCardsTSV(d.ReviewCards))
	if !strings.Contains(exportedTSV, "{{c1::France::country}}") || !strings.Contains(exportedTSV, "{{c2::Paris}}") {
		t.Fatalf("ExportCardsTSV missing Anki cloze markers:\n%s", exportedTSV)
	}

	// Markdown import (Q:/A:, ::, standalone cloze).
	md := `## Physics
Q: Speed of light?
A: ~3e8 m/s
Tags: optics, exam

- Ohm's law :: U = I * R
- Force equals {{m * a}}
`
	mdRep, err := ImportCards(d, "physics.md", []byte(md), "General", now)
	if err != nil {
		t.Fatalf("ImportCards MD: %v", err)
	}
	if mdRep.Added != 3 || mdRep.Skipped != 0 || mdRep.Errors != 0 {
		t.Fatalf("unexpected MD report: %+v", mdRep)
	}

	// Re-export Markdown and re-import into same diary -> all skipped!
	mdOut := ExportCardsMarkdown(d.ReviewCards)
	reRep, err := ImportCards(d, "out.md", mdOut, "General", now)
	if err != nil {
		t.Fatalf("re-import MD: %v", err)
	}
	if reRep.Added != 0 || reRep.Skipped != 5 {
		t.Fatalf("expected 0 added / 5 skipped on MD round-trip, got %+v", reRep)
	}
}

func NewEmptyDiaryForTest(now time.Time) *domain.Diary {
	return domain.NewEmptyDiary("Test", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
}
