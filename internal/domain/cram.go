package domain

import (
	"cmp"
	"slices"
	"strings"
)

const (
	// LeechLapseThreshold marks a card as problematic ("leech") when rated Again at least this many times.
	LeechLapseThreshold = 2

	// HardEaseThreshold marks a previously reviewed card as difficult when EaseFactor drops below this value.
	HardEaseThreshold = 2.20
)

// IsHardReviewCard reports whether c is a problematic / "leech" card (Lapses >= 2 or low EF after reviews).
func IsHardReviewCard(c ReviewCard) bool {
	if c.Lapses >= LeechLapseThreshold {
		return true
	}
	return c.TotalReviews > 0 && c.EaseFactor > 0 && c.EaseFactor < HardEaseThreshold
}

// NormalizeCardPromptKey returns a canonical deduplication key for a card prompt.
func NormalizeCardPromptKey(prompt string) string {
	p := NormalizeAnkiCloze(strings.TrimSpace(prompt))
	fields := strings.Fields(strings.ToLower(p))
	return strings.Join(fields, " ")
}

// CramFilter defines non-destructive pre-exam sprint filtering criteria.
type CramFilter struct {
	Subject     string `json:"subject,omitempty"`
	ExamTrackID int    `json:"exam_track_id,omitzero"`
	Deck        string `json:"deck,omitempty"`
	Tag         string `json:"tag,omitempty"`
	HardOnly    bool   `json:"hard_only,omitzero"`
	Query       string `json:"query,omitempty"`
}

// BuildCramQueue returns active-year cards matching filter ordered hardest-first
// (most lapses, lowest ease factor, earliest ID). It never mutates the diary or SM-2 schedule.
func (d *Diary) BuildCramQueue(filter CramFilter) []ReviewCard {
	if d == nil {
		return nil
	}
	year := d.ActiveYear()
	subjLow := strings.ToLower(strings.TrimSpace(filter.Subject))
	deckLow := strings.ToLower(strings.TrimSpace(filter.Deck))
	tagLow := strings.ToLower(strings.TrimLeft(strings.TrimSpace(filter.Tag), "#"))
	qLow := strings.ToLower(strings.TrimSpace(filter.Query))

	out := make([]ReviewCard, 0, len(d.ReviewCards))
	for _, rc := range d.ReviewCards {
		if rc.AcademicYear != year {
			continue
		}
		if subjLow != "" && !strings.EqualFold(rc.Subject, filter.Subject) {
			continue
		}
		if filter.ExamTrackID > 0 {
			trackID := rc.ExamTrackID
			if trackID == 0 {
				trackID = rc.SourcePrepTrackID
			}
			if trackID != filter.ExamTrackID {
				continue
			}
		}
		if deckLow != "" && strings.ToLower(strings.TrimSpace(rc.Deck)) != deckLow {
			continue
		}
		if tagLow != "" && !slices.Contains(rc.Tags, tagLow) {
			continue
		}
		if filter.HardOnly && !IsHardReviewCard(rc) {
			continue
		}
		if qLow != "" &&
			!strings.Contains(strings.ToLower(rc.Subject), qLow) &&
			!strings.Contains(strings.ToLower(rc.Prompt), qLow) &&
			!strings.Contains(strings.ToLower(rc.Answer), qLow) &&
			!strings.Contains(strings.ToLower(rc.Deck), qLow) &&
			!strings.Contains(strings.ToLower(strings.Join(rc.Tags, " ")), qLow) {
			continue
		}
		cp := rc
		cp.Tags = slices.Clone(rc.Tags)
		out = append(out, cp)
	}

	slices.SortStableFunc(out, func(a, b ReviewCard) int {
		if c := cmp.Compare(b.Lapses, a.Lapses); c != 0 {
			return c
		}
		if a.EaseFactor != b.EaseFactor {
			return cmp.Compare(a.EaseFactor, b.EaseFactor)
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

// AllReviewDecks returns sorted distinct non-empty deck names for the active academic year.
func (d *Diary) AllReviewDecks() []string {
	if d == nil {
		return nil
	}
	year := d.ActiveYear()
	seen := make(map[string]struct{})
	for _, rc := range d.ReviewCards {
		if rc.AcademicYear != year {
			continue
		}
		deck := strings.TrimSpace(rc.Deck)
		if deck != "" {
			seen[deck] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for deck := range seen {
		out = append(out, deck)
	}
	slices.Sort(out)
	return out
}

// AllReviewTags returns sorted distinct tags across active-year SM-2 review cards.
func (d *Diary) AllReviewTags() []string {
	if d == nil {
		return nil
	}
	year := d.ActiveYear()
	seen := make(map[string]struct{})
	for _, rc := range d.ReviewCards {
		if rc.AcademicYear != year {
			continue
		}
		for _, tg := range rc.Tags {
			if tg != "" {
				seen[tg] = struct{}{}
			}
		}
	}
	out := make([]string, 0, len(seen))
	for tg := range seen {
		out = append(out, tg)
	}
	slices.Sort(out)
	return out
}

// HardReviewCount returns the count of active-year leech / low-EF review cards.
func (d *Diary) HardReviewCount() int {
	if d == nil {
		return 0
	}
	year := d.ActiveYear()
	n := 0
	for _, rc := range d.ReviewCards {
		if rc.AcademicYear == year && IsHardReviewCard(rc) {
			n++
		}
	}
	return n
}
