package domain

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// ForecastItem describes one task, milestone subtask, or exam contributing to a forecast day's workload.
type ForecastItem struct {
	Kind       string `json:"kind"` // "hw", "milestone", "exam", "prep"
	TargetID   int    `json:"target_id"`
	SubtaskID  int    `json:"subtask_id,omitzero"`
	Subject    string `json:"subject"`
	Title      string `json:"title"`
	DueDate    string `json:"due_date"`
	EstMinutes int    `json:"est_minutes"`
	Priority   bool   `json:"priority,omitzero"`
}

// ForecastDay summarizes predicted academic load for a single calendar day.
type ForecastDay struct {
	Date         string         `json:"date"`
	Weekday      int            `json:"weekday"` // 0=Mon..6=Sun
	Level        int            `json:"level"`   // 0..4 heatmap intensity
	Minutes      int            `json:"minutes"`
	LessonsCount int            `json:"lessons_count"`
	HWDue        int            `json:"hw_due"`
	ExamsDue     int            `json:"exams_due"`
	IsHoliday    bool           `json:"is_holiday,omitzero"`
	HolidayName  string         `json:"holiday_name,omitempty"`
	IsRestDay    bool           `json:"is_rest_day,omitzero"`
	Items        []ForecastItem `json:"items,omitempty"`
}

// ForecastPeakWeek identifies a 7-day rolling crunch window in the forecast horizon.
type ForecastPeakWeek struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Minutes   int    `json:"minutes"`
	ExamsDue  int    `json:"exams_due"`
	HWDue     int    `json:"hw_due"`
}

// WorkloadForecast holds a 30- or 60-day forward-looking study load heatmap and crunch-week alerts.
type WorkloadForecast struct {
	StartDate      string             `json:"start_date"`
	EndDate        string             `json:"end_date"`
	DaysCount      int                `json:"days_count"`
	TotalMinutes   int                `json:"total_minutes"`
	MaxDayMinutes  int                `json:"max_day_minutes"`
	PeakWeeks      []ForecastPeakWeek `json:"peak_weeks,omitempty"`
	StartEarlyTips []ForecastItem     `json:"start_early_tips,omitempty"`
	Days           []ForecastDay      `json:"days"`
}

// BuildWorkloadForecast predicts daily study workload across 30 or 60 days starting from startDate,
// honoring lesson parity, overrides, holidays, rest_weekdays, ExamPrepTrack, and milestone subtasks.
func BuildWorkloadForecast(d *Diary, startDate time.Time, days int, now time.Time) WorkloadForecast {
	if days != 60 {
		days = 30
	}
	base := startDate
	if base.IsZero() {
		base = resolveNow(now)
	}
	loc := resolveLocation(base)
	base = time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, loc)
	end := base.AddDate(0, 0, days-1)

	out := WorkloadForecast{
		StartDate: base.Format("2006-01-02"),
		EndDate:   end.Format("2006-01-02"),
		DaysCount: days,
		Days:      make([]ForecastDay, days),
	}
	if d == nil {
		return out
	}

	year := d.ActiveYear()
	cal := TimeCalibration{OverallRatio: 1.0}
	if d.Settings.UseTimeCalibration {
		cal = d.ComputeTimeCalibration(resolveNow(now))
	}
	scaleMin := func(subject string, mins int) int {
		if mins <= 0 {
			return 0
		}
		if d.Settings.UseTimeCalibration {
			if f, ok := cal.FactorForSubject(subject); ok {
				return max(10, int(float64(mins)*f+0.5))
			}
		}
		return mins
	}

	idxByDate := make(map[string]int, days)
	for i := range days {
		dayDate := base.AddDate(0, 0, i)
		ds := dayDate.Format("2006-01-02")
		idxByDate[ds] = i
		hol, isHol := d.IsHoliday(year, dayDate)
		effLessons := d.EffectiveLessonsForDateInYear(year, dayDate)
		out.Days[i] = ForecastDay{
			Date:         ds,
			Weekday:      (int(dayDate.Weekday()) + 6) % 7,
			LessonsCount: len(effLessons),
			IsHoliday:    isHol,
			HolidayName:  hol.Name,
			IsRestDay:    d.IsRestDay(dayDate),
		}
	}

	addItem := func(dateStr string, item ForecastItem) {
		idx, ok := idxByDate[dateStr]
		if !ok {
			return
		}
		out.Days[idx].Items = append(out.Days[idx].Items, item)
		out.Days[idx].Minutes += item.EstMinutes
		switch item.Kind {
		case "exam", "prep":
			out.Days[idx].ExamsDue++
		default:
			out.Days[idx].HWDue++
		}
	}

	// Homeworks and milestone subtasks.
	for _, h := range d.Homeworks {
		if h.AcademicYear != year || h.Done {
			continue
		}
		hasMilestones := false
		for _, st := range h.Subtasks {
			if st.Done || strings.TrimSpace(st.DueDate) == "" {
				continue
			}
			hasMilestones = true
			est := st.EstMinutes
			if est <= 0 {
				est = 25
			}
			addItem(st.DueDate, ForecastItem{
				Kind:       "milestone",
				TargetID:   h.ID,
				SubtaskID:  st.ID,
				Subject:    h.Subject,
				Title:      h.Task + " — " + st.Title,
				DueDate:    st.DueDate,
				EstMinutes: scaleMin(h.Subject, est),
				Priority:   h.Priority,
			})
		}
		if !hasMilestones && h.DueDate != "" {
			est := h.EstMinutes
			if est <= 0 {
				est = 30
			}
			addItem(h.DueDate, ForecastItem{
				Kind:       "hw",
				TargetID:   h.ID,
				Subject:    h.Subject,
				Title:      h.Task,
				DueDate:    h.DueDate,
				EstMinutes: scaleMin(h.Subject, est),
				Priority:   h.Priority,
			})
		}
	}

	// Upcoming exams + prep tracks.
	for _, ex := range d.Exams {
		if ex.AcademicYear != year || ex.Prepared || ex.Date == "" {
			continue
		}
		addItem(ex.Date, ForecastItem{
			Kind:       "exam",
			TargetID:   ex.ID,
			Subject:    ex.Subject,
			Title:      ex.Title,
			DueDate:    ex.Date,
			EstMinutes: 60,
			Priority:   true,
		})
	}
	for _, trk := range d.ExamPrepTracks {
		if trk.AcademicYear != year || trk.ExamDate == "" {
			continue
		}
		mastered, _, total, _ := trk.MasteryStats()
		remTopics := total - mastered
		if remTopics <= 0 {
			continue
		}
		addItem(trk.ExamDate, ForecastItem{
			Kind:       "prep",
			TargetID:   trk.ID,
			Subject:    trk.Subject,
			Title:      trk.Title,
			DueDate:    trk.ExamDate,
			EstMinutes: min(240, remTopics*20),
			Priority:   true,
		})
	}

	// Active Reading Pacer items contribute daily minutes on study days up to EffectiveDue.
	for _, ri := range d.ReadingItems {
		if ri.AcademicYear != year || ri.Status != ReadingStatusActive || ri.CompletedUnits >= ri.TotalUnits {
			continue
		}
		pace := d.ComputeReadingPace(ri, resolveNow(now))
		dailyMin := min(60, max(10, pace.MinutesPerDay))
		for i := range out.Days {
			dy := &out.Days[i]
			if dy.IsHoliday || dy.IsRestDay {
				continue
			}
			if pace.EffectiveDue != "" && dy.Date > pace.EffectiveDue {
				break
			}
			dy.Minutes += dailyMin
			dy.Items = append(dy.Items, ForecastItem{
				Kind:       "reading",
				TargetID:   ri.ID,
				Subject:    ri.Subject,
				Title:      ri.Title,
				DueDate:    pace.EffectiveDue,
				EstMinutes: dailyMin,
				Priority:   pace.Behind,
			})
		}
	}

	// Compute heatmap intensity 0..4 and totals.
	for i := range out.Days {
		dy := &out.Days[i]
		// Add small baseline load from class count only if not holiday.
		loadMin := dy.Minutes
		out.TotalMinutes += loadMin
		if loadMin > out.MaxDayMinutes {
			out.MaxDayMinutes = loadMin
		}
		switch {
		case loadMin == 0:
			dy.Level = 0
		case loadMin <= 45:
			dy.Level = 1
		case loadMin <= 90:
			dy.Level = 2
		case loadMin <= 150:
			dy.Level = 3
		default:
			dy.Level = 4
		}
	}

	// Identify non-overlapping crunch weeks (7-day windows with >= 180 min or >= 2 exams).
	for start := 0; start+6 < days; start += 7 {
		var wMin, wEx, wHW int
		for j := start; j <= start+6; j++ {
			wMin += out.Days[j].Minutes
			wEx += out.Days[j].ExamsDue
			wHW += out.Days[j].HWDue
		}
		if wMin >= 180 || wEx >= 2 {
			out.PeakWeeks = append(out.PeakWeeks, ForecastPeakWeek{
				StartDate: out.Days[start].Date,
				EndDate:   out.Days[start+6].Date,
				Minutes:   wMin,
				ExamsDue:  wEx,
				HWDue:     wHW,
			})
		}
	}
	slices.SortFunc(out.PeakWeeks, func(a, b ForecastPeakWeek) int {
		if c := cmp.Compare(b.Minutes, a.Minutes); c != 0 {
			return c
		}
		return cmp.Compare(a.StartDate, b.StartDate)
	})

	// Recommend up to 5 heavy/high-priority items to start early.
	var cands []ForecastItem
	for _, dy := range out.Days {
		for _, it := range dy.Items {
			if it.EstMinutes >= 45 || it.Priority || it.Kind == "exam" || it.Kind == "prep" {
				cands = append(cands, it)
			}
		}
	}
	slices.SortFunc(cands, func(a, b ForecastItem) int {
		if a.Priority != b.Priority {
			if a.Priority {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(b.EstMinutes, a.EstMinutes); c != 0 {
			return c
		}
		return cmp.Compare(a.DueDate, b.DueDate)
	})
	if len(cands) > 5 {
		cands = cands[:5]
	}
	out.StartEarlyTips = cands
	return out
}
