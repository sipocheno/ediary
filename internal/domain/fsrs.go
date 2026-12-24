package domain

import (
	"math"
	"slices"
	"strings"
	"time"
)

const (
	ReviewAlgoSM2   = "sm2"
	ReviewAlgoFSRS6 = "fsrs6"

	CardStateNew        = "new"
	CardStateLearning   = "learning"
	CardStateReview     = "review"
	CardStateRelearning = "relearning"

	DefaultFSRSRetention = 0.90
	MinFSRSRetention     = 0.70
	MaxFSRSRetention     = 0.97

	fsrsMinDifficulty = 1.0
	fsrsMaxDifficulty = 10.0
	fsrsMinStability  = 0.1
	fsrsMaxInterval   = 36500
)

// Default FSRS-6 21-parameter weights (open-spaced-repetition standard defaults).
var fsrs6DefaultWeights = [21]float64{
	0.212, 1.2931, 2.3065, 8.2956,
	6.4133, 0.8334, 3.0194, 0.001,
	1.8722, 0.1666, 0.796, 1.4835,
	0.0614, 0.2629, 1.6483, 0.6014,
	1.8729, 0.5425, 0.0912, 0.0658,
	0.1542,
}

func finiteOr(v, fallback float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fallback
	}
	return v
}

func clampFSRSRetention(r float64) float64 {
	r = finiteOr(r, DefaultFSRSRetention)
	if r < MinFSRSRetention || r > MaxFSRSRetention {
		return DefaultFSRSRetention
	}
	return r
}

func fsrsDecayAndFactor() (decay, factor float64) {
	decay = -fsrs6DefaultWeights[20]
	if decay >= -0.05 || decay < -2.0 {
		decay = -0.1542
	}
	factor = math.Pow(0.9, 1.0/decay) - 1.0
	return decay, factor
}

// FSRSRetrievability returns estimated recall probability R in [0, 1] after elapsedDays
// for stability S (days). Safe against zero/NaN/Inf inputs.
func FSRSRetrievability(stability, elapsedDays float64) float64 {
	s := finiteOr(stability, 0)
	if s <= 0 {
		return 0
	}
	t := max(0, finiteOr(elapsedDays, 0))
	decay, factor := fsrsDecayAndFactor()
	r := math.Pow(1.0+factor*(t/s), decay)
	if math.IsNaN(r) || math.IsInf(r, 0) {
		return 0
	}
	return max(0.0, min(1.0, r))
}

// CardRetrievability returns a card's current recall probability R in [0, 1] at now.
// For cards without initialized FSRS stability, estimates from SM-2 IntervalDays.
func CardRetrievability(c ReviewCard, now time.Time) float64 {
	now = resolveNow(now)
	if c.TotalReviews == 0 && c.Repetitions == 0 && c.Stability <= 0 {
		return 0
	}
	s := c.Stability
	if s <= 0 {
		s = math.Max(1.0, float64(c.IntervalDays))
	}
	elapsed := 0.0
	if !c.LastReview.IsZero() {
		elapsed = now.Sub(c.LastReview).Hours() / 24.0
	} else if c.IntervalDays > 0 {
		elapsed = float64(c.IntervalDays)
	}
	return FSRSRetrievability(s, max(0, elapsed))
}

// SM2ToFSRS6 converts existing SM-2 scheduling state into initial FSRS-6 Stability/Difficulty
// without resetting NextReview.
func SM2ToFSRS6(c *ReviewCard) {
	if c == nil {
		return
	}
	if c.Stability > 0 && c.Difficulty >= fsrsMinDifficulty {
		if c.State == "" {
			c.State = CardStateReview
		}
		return
	}
	ef := finiteOr(c.EaseFactor, DefaultSM2Ease)
	if ef < MinSM2Ease {
		ef = DefaultSM2Ease
	}
	// Higher ease factor maps to lower difficulty [1..10].
	diff := 10.0 - (ef-1.3)/(3.5-1.3)*8.0
	c.Difficulty = max(fsrsMinDifficulty, min(fsrsMaxDifficulty, math.Round(diff*100)/100))

	if c.IntervalDays > 0 {
		c.Stability = max(fsrsMinStability, min(float64(fsrsMaxInterval), float64(c.IntervalDays)))
		c.State = CardStateReview
	} else if c.TotalReviews > 0 {
		c.Stability = fsrs6DefaultWeights[0]
		c.State = CardStateLearning
	} else {
		c.Stability = 0
		c.State = CardStateNew
	}
}

func fsrsInitStability(rating int) float64 {
	return max(fsrsMinStability, fsrs6DefaultWeights[max(1, min(4, rating))-1])
}

func fsrsInitDifficulty(rating int) float64 {
	w4, w5 := fsrs6DefaultWeights[3], fsrs6DefaultWeights[4]
	d := w4 - math.Exp(w5*float64(rating-1)) + 1.0
	return max(fsrsMinDifficulty, min(fsrsMaxDifficulty, finiteOr(d, 5.0)))
}

func fsrsNextDifficulty(d float64, rating int) float64 {
	w6, w7 := fsrs6DefaultWeights[5], fsrs6DefaultWeights[6]
	deltaD := -w6 * float64(rating-3)
	damped := d + deltaD*((10.0-d)/9.0)
	d0Easy := fsrsInitDifficulty(4)
	next := w7*d0Easy + (1.0-w7)*damped
	return max(fsrsMinDifficulty, min(fsrsMaxDifficulty, finiteOr(next, d)))
}

func fsrsNextRecallStability(d, s, r float64, rating int) float64 {
	w := fsrs6DefaultWeights
	hardPenalty := 1.0
	if rating == 2 {
		hardPenalty = w[15]
	}
	easyBonus := 1.0
	if rating == 4 {
		easyBonus = w[16]
	}
	inc := math.Exp(w[8]) *
		(11.0 - d) *
		math.Pow(max(fsrsMinStability, s), -w[9]) *
		(math.Exp(w[10]*(1.0-r)) - 1.0) *
		hardPenalty *
		easyBonus
	next := s * (1.0 + inc)
	return max(fsrsMinStability, min(float64(fsrsMaxInterval), finiteOr(next, s)))
}

func fsrsNextForgetStability(d, s, r float64) float64 {
	w := fsrs6DefaultWeights
	next := w[11] *
		math.Pow(max(fsrsMinDifficulty, d), -w[12]) *
		(math.Pow(max(fsrsMinStability, s)+1.0, w[13]) - 1.0) *
		math.Exp(w[14]*(1.0-r))
	return max(fsrsMinStability, min(s, finiteOr(next, fsrsMinStability)))
}

func fsrsIntervalDays(stability, retention float64) int {
	retention = clampFSRSRetention(retention)
	decay, factor := fsrsDecayAndFactor()
	s := max(fsrsMinStability, finiteOr(stability, fsrsMinStability))
	ivl := (s / factor) * (math.Pow(retention, 1.0/decay) - 1.0)
	if math.IsNaN(ivl) || math.IsInf(ivl, 0) || ivl < 1.0 {
		return 1
	}
	return max(1, min(fsrsMaxInterval, int(math.Round(ivl))))
}

// applyFSRS6Step computes next FSRS-6 state without mutating the input card.
func applyFSRS6Step(c ReviewCard, rating int, desiredRetention float64, now time.Time) ReviewCard {
	rating = max(1, min(4, rating))
	now = resolveNow(now)
	desiredRetention = clampFSRSRetention(desiredRetention)

	next := c
	if next.Stability <= 0 || next.Difficulty < fsrsMinDifficulty {
		SM2ToFSRS6(&next)
	}
	isNew := next.TotalReviews == 0 || next.State == "" || next.State == CardStateNew || next.Stability <= 0

	next.Scheduler = ReviewAlgoFSRS6
	next.TotalReviews++

	var ivl int
	if isNew {
		next.Stability = fsrsInitStability(rating)
		next.Difficulty = fsrsInitDifficulty(rating)
		switch rating {
		case 1:
			next.Lapses++
			next.Repetitions = 0
			next.State = CardStateLearning
			ivl = 1
		case 2:
			next.Repetitions = 1
			next.State = CardStateLearning
			ivl = max(1, fsrsIntervalDays(next.Stability, desiredRetention))
		case 3:
			next.Repetitions = 1
			next.State = CardStateReview
			ivl = max(1, fsrsIntervalDays(next.Stability, desiredRetention))
		case 4:
			next.Repetitions = 2
			next.State = CardStateReview
			ivl = max(2, fsrsIntervalDays(next.Stability, desiredRetention))
		}
	} else {
		elapsed := 0.0
		if !next.LastReview.IsZero() {
			elapsed = max(0, now.Sub(next.LastReview).Hours()/24.0)
		} else if next.IntervalDays > 0 {
			elapsed = float64(next.IntervalDays)
		}
		r := FSRSRetrievability(next.Stability, elapsed)
		if rating == 1 {
			next.Lapses++
			next.Repetitions = 0
			next.Difficulty = fsrsNextDifficulty(next.Difficulty, 1)
			next.Stability = fsrsNextForgetStability(next.Difficulty, next.Stability, r)
			next.State = CardStateRelearning
			ivl = 1
		} else {
			next.Repetitions++
			next.Difficulty = fsrsNextDifficulty(next.Difficulty, rating)
			next.Stability = fsrsNextRecallStability(next.Difficulty, next.Stability, r, rating)
			next.State = CardStateReview
			ivl = max(1, fsrsIntervalDays(next.Stability, desiredRetention))
			if rating == 4 && ivl < next.IntervalDays+1 {
				ivl = min(fsrsMaxInterval, next.IntervalDays+1)
			}
		}
	}

	next.Stability = math.Round(next.Stability*100) / 100
	next.Difficulty = math.Round(next.Difficulty*100) / 100
	next.IntervalDays = max(1, min(fsrsMaxInterval, ivl))
	loc := resolveLocation(now)
	nextDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, next.IntervalDays)
	next.NextReview = nextDay.Format("2006-01-02")
	next.LastReview = now
	next.UpdatedAt = now.UTC()
	return next
}

// ReviewCardGrade grades a card using the diary's configured ReviewAlgorithm ("sm2" or "fsrs6").
func (d *Diary) ReviewCardGrade(id int, rating int, now time.Time) (ReviewCard, bool) {
	if strings.EqualFold(d.Settings.ReviewAlgorithm, ReviewAlgoFSRS6) {
		return d.ReviewCardGradeFSRS6(id, rating, now)
	}
	return d.ReviewCardGradeSM2(id, rating, now)
}

// ReviewCardGradeFSRS6 applies FSRS-6 scheduling with optional light load-balancing across nearby days.
func (d *Diary) ReviewCardGradeFSRS6(id int, rating int, now time.Time) (ReviewCard, bool) {
	now = resolveNow(now)
	loc := resolveLocation(now)
	for i := range d.ReviewCards {
		if d.ReviewCards[i].ID == id {
			updated := applyFSRS6Step(d.ReviewCards[i], rating, d.Settings.FSRSDesiredRetention, now)
			// Deterministic +/-1 day load balancing for intervals >= 7 days.
			if updated.IntervalDays >= 7 {
				baseDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, updated.IntervalDays)
				bestDate := updated.NextReview
				bestIvl := updated.IntervalDays
				bestCount := d.countCardsDueOn(bestDate, id)
				for _, delta := range []int{-1, 1} {
					candIvl := updated.IntervalDays + delta
					if candIvl < 6 || candIvl > fsrsMaxInterval {
						continue
					}
					candDate := baseDay.AddDate(0, 0, delta).Format("2006-01-02")
					cnt := d.countCardsDueOn(candDate, id)
					if cnt < bestCount {
						bestCount = cnt
						bestDate = candDate
						bestIvl = candIvl
					}
				}
				updated.NextReview = bestDate
				updated.IntervalDays = bestIvl
			}
			d.ReviewCards[i] = updated
			d.touch(now)
			return updated, true
		}
	}
	return ReviewCard{}, false
}

func (d *Diary) countCardsDueOn(dateStr string, excludeID int) int {
	year := d.ActiveYear()
	n := 0
	for _, rc := range d.ReviewCards {
		if rc.ID != excludeID && rc.AcademicYear == year && rc.NextReview == dateStr {
			n++
		}
	}
	return n
}

// PreviewReviewIntervals returns predicted intervals (days) for ratings 1..4 without mutating state.
func PreviewReviewIntervals(c ReviewCard, algo string, desiredRetention float64, now time.Time) [4]int {
	var out [4]int
	now = resolveNow(now)
	if strings.EqualFold(algo, ReviewAlgoFSRS6) {
		for r := 1; r <= 4; r++ {
			next := applyFSRS6Step(c, r, desiredRetention, now)
			out[r-1] = next.IntervalDays
		}
		return out
	}
	tmp := Diary{ReviewCards: []ReviewCard{{
		ID: 1, IntervalDays: c.IntervalDays, EaseFactor: c.EaseFactor,
		Repetitions: c.Repetitions, Lapses: c.Lapses, TotalReviews: c.TotalReviews,
	}}}
	for r := 1; r <= 4; r++ {
		cp := tmp.Clone()
		res, _ := cp.ReviewCardGradeSM2(1, r, now)
		out[r-1] = max(1, res.IntervalDays)
	}
	return out
}

// ConvertReviewCardsToFSRS6 migrates all active-year review cards to FSRS-6 fields without resetting NextReview.
func (d *Diary) ConvertReviewCardsToFSRS6(now time.Time) int {
	now = resolveNow(now)
	year := d.ActiveYear()
	n := 0
	for i := range d.ReviewCards {
		if d.ReviewCards[i].AcademicYear != year {
			continue
		}
		if d.ReviewCards[i].Scheduler != ReviewAlgoFSRS6 || d.ReviewCards[i].Stability <= 0 {
			SM2ToFSRS6(&d.ReviewCards[i])
			d.ReviewCards[i].Scheduler = ReviewAlgoFSRS6
			d.ReviewCards[i].UpdatedAt = now.UTC()
			n++
		}
	}
	if n > 0 {
		d.touch(now)
	}
	return n
}

// ReviewDayForecast holds the predicted review card count for one upcoming calendar day.
type ReviewDayForecast struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

// ReviewForecast7Days counts active-year review cards scheduled across the next days (default 7).
func (d *Diary) ReviewForecast7Days(now time.Time, days int) []ReviewDayForecast {
	if days <= 0 {
		days = 7
	}
	now = resolveNow(now)
	loc := resolveLocation(now)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	todayKey := today.Format("2006-01-02")
	year := d.ActiveYear()
	out := make([]ReviewDayForecast, days)
	indexByDate := make(map[string]int, days)
	for i := range days {
		key := today.AddDate(0, 0, i).Format("2006-01-02")
		out[i] = ReviewDayForecast{Date: key}
		indexByDate[key] = i
	}
	for _, rc := range d.ReviewCards {
		if rc.AcademicYear != year {
			continue
		}
		if rc.NextReview <= todayKey {
			out[0].Count++
			continue
		}
		if idx, ok := indexByDate[rc.NextReview]; ok {
			out[idx].Count++
		}
	}
	return out
}

// SortCardsByPriority orders cards due soonest / lowest retrievability first (pure helper).
func SortCardsByPriority(cards []ReviewCard, now time.Time) {
	slices.SortStableFunc(cards, func(a, b ReviewCard) int {
		if a.NextReview != b.NextReview {
			if a.NextReview < b.NextReview {
				return -1
			}
			return 1
		}
		ra := CardRetrievability(a, now)
		rb := CardRetrievability(b, now)
		if ra < rb {
			return -1
		}
		if ra > rb {
			return 1
		}
		return a.ID - b.ID
	})
}
