package domain

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// SimulatedGrade represents a hypothetical grade used in the What-If calculator.
type SimulatedGrade struct {
	Value  int `json:"value"`
	Weight int `json:"weight"`
}

// TargetRequirement describes how many incoming grades are needed to reach a quarter threshold.
type TargetRequirement struct {
	TargetGrade int     `json:"target_grade"` // 3, 4, or 5
	Threshold   float64 `json:"threshold"`
	Reached     bool    `json:"reached"`
	NeedBy5     int     `json:"need_by_5"` // 0 = already reached, -1 = unreachable
	NeedBy4     int     `json:"need_by_4"`
	NeedBy3     int     `json:"need_by_3"`
}

// SubjectStat aggregates weighted grades, sparkline trend, personal goal, and quarter targets.
type SubjectStat struct {
	Subject      string              `json:"subject"`
	Count        int                 `json:"count"`
	WeightedSum  int                 `json:"weighted_sum"`
	TotalWeight  int                 `json:"total_weight"`
	Average      float64             `json:"average"`
	QuarterGrade int                 `json:"quarter_grade"`
	PersonalGoal int                 `json:"personal_goal,omitempty"` // 0 = unset, or 3..5
	Min          int                 `json:"min"`
	Max          int                 `json:"max"`
	Trend        []int               `json:"trend"`
	Targets      []TargetRequirement `json:"targets"`
}

// QuarterCell holds the aggregated weighted average and rounded grade for one subject in one quarter.
type QuarterCell struct {
	Count        int     `json:"count"`
	WeightedSum  int     `json:"weighted_sum"`
	TotalWeight  int     `json:"total_weight"`
	Average      float64 `json:"average"`
	QuarterGrade int     `json:"quarter_grade"` // 0 when no grades exist in this quarter
}

// AnnualSubjectRow summarizes all four quarters (Q1–Q4) and the computed annual grade for a subject.
type AnnualSubjectRow struct {
	Subject       string         `json:"subject"`
	Quarters      [4]QuarterCell `json:"quarters"` // 0=Q1 .. 3=Q4
	QuartersCount int            `json:"quarters_count"`
	AnnualAvg     float64        `json:"annual_avg"`    // arithmetic mean of existing quarter final grades
	AnnualGrade   int            `json:"annual_grade"`  // rounded annual mark using user thresholds
	YearWeighted  float64        `json:"year_weighted"` // weighted mean of all raw grades across the year
	PersonalGoal  int            `json:"personal_goal,omitempty"`
}

// WeeklyPoint holds weekly and cumulative weighted averages for a single calendar week.
type WeeklyPoint struct {
	WeekKey       string  `json:"week_key"` // YYYY-MM-DD (Monday)
	Label         string  `json:"label"`    // DD.MM
	WeekAvg       float64 `json:"week_avg"`
	CumulativeAvg float64 `json:"cumulative_avg"`
	WeekSum       int     `json:"week_sum"`
	WeekWeight    int     `json:"week_weight"`
	CumSum        int     `json:"cum_sum"`
	CumWeight     int     `json:"cum_weight"`
	GradeCount    int     `json:"grade_count"`
}

// StudyStat aggregates focus time spent on a single subject.
type StudyStat struct {
	Subject  string `json:"subject"`
	Sessions int    `json:"sessions"`
	Minutes  int    `json:"minutes"`
}

// StudySummary aggregates daily/weekly/total focus time, streak, and per-subject breakdown.
type StudySummary struct {
	TodayMinutes int         `json:"today_minutes"`
	WeekMinutes  int         `json:"week_minutes"`
	TotalMinutes int         `json:"total_minutes"`
	TotalCount   int         `json:"total_count"`
	StreakDays   int         `json:"streak_days"`
	BySubject    []StudyStat `json:"by_subject"`
}

// HeatmapCell represents a single calendar day in the GitHub-style study activity grid.
type HeatmapCell struct {
	Date    string `json:"date"`    // YYYY-MM-DD
	Minutes int    `json:"minutes"` // total study minutes on this day
	Level   int    `json:"level"`   // intensity bucket 0..4
	Future  bool   `json:"future"`  // true for remaining days after today in the current week
}

// StudyHeatmap holds a Mon–Sun weekly matrix of study activity for the last N weeks.
type StudyHeatmap struct {
	Weeks        int              `json:"weeks"`
	WeekStarts   []time.Time      `json:"week_starts"` // Monday timestamp for each column
	Columns      [][7]HeatmapCell `json:"columns"`     // [weekIdx][0=Mon .. 6=Sun]
	ActiveDays   int              `json:"active_days"`
	TotalMinutes int              `json:"total_minutes"`
	MaxMinutes   int              `json:"max_minutes"`
}

// DashboardSummary aggregates data rendered on the daily overview tab and CLI summary.
type DashboardSummary struct {
	Now           time.Time
	DayIndex      int // 0..5, or -1 for Sunday
	TodayLessons  []Lesson
	UrgentHWs     []Homework
	UpcomingExams []Exam
	ActiveHW      int
	DoneHW        int
	OverdueHW     int
	OverallSum    int
	OverallWeight int
	OverallAvg    float64
	TotalGrades   int
	Distribution  [6]int // counts indexed by grade value 1..5
	RiskSubjects  []SubjectStat
	Study         StudySummary
}

// ExportPayload is the envelope written when exporting a full JSON report.
type ExportPayload struct {
	ExportedAt time.Time          `json:"exported_at"`
	Period     string             `json:"period"`
	OverallAvg float64            `json:"overall_average"`
	Stats      []SubjectStat      `json:"subject_stats"`
	Annual     []AnnualSubjectRow `json:"annual_matrix,omitempty"`
	Study      StudySummary       `json:"study_summary"`
	Diary      Diary              `json:"diary"`
}

// AnnualMatrix builds a Q1–Q4 and annual grade matrix for every subject matching query.
func (d *Diary) AnnualMatrix(query string) []AnnualSubjectRow {
	type qAcc struct {
		count  int
		wSum   int
		wTotal int
	}
	type subjAcc struct {
		q      [4]qAcc
		ySum   int
		yTotal int
	}

	q := strings.ToLower(strings.TrimSpace(query))
	grouped := make(map[string]*subjAcc)

	for _, g := range d.Grades {
		if q != "" && !strings.Contains(strings.ToLower(g.Subject), q) {
			continue
		}
		qi := g.Quarter - 1
		if qi < 0 || qi > 3 {
			continue
		}
		w := g.Weight
		if w <= 0 {
			w = 1
		}
		acc, ok := grouped[g.Subject]
		if !ok {
			acc = &subjAcc{}
			grouped[g.Subject] = acc
		}
		acc.q[qi].count++
		acc.q[qi].wSum += g.Value * w
		acc.q[qi].wTotal += w
		acc.ySum += g.Value * w
		acc.yTotal += w
	}

	rows := make([]AnnualSubjectRow, 0, len(grouped))
	for subj, acc := range grouped {
		row := AnnualSubjectRow{Subject: subj}
		if acc.yTotal > 0 {
			row.YearWeighted = float64(acc.ySum) / float64(acc.yTotal)
		}
		if note, ok := d.GetSubjectNote(subj); ok {
			row.PersonalGoal = note.TargetGrade
		}

		qGradeSum := 0
		for i := range 4 {
			qa := acc.q[i]
			if qa.wTotal <= 0 {
				continue
			}
			qGrade := QuarterGrade(qa.wSum, qa.wTotal, d.Settings)
			row.Quarters[i] = QuarterCell{
				Count:        qa.count,
				WeightedSum:  qa.wSum,
				TotalWeight:  qa.wTotal,
				Average:      float64(qa.wSum) / float64(qa.wTotal),
				QuarterGrade: qGrade,
			}
			qGradeSum += qGrade
			row.QuartersCount++
		}
		if row.QuartersCount > 0 {
			row.AnnualAvg = float64(qGradeSum) / float64(row.QuartersCount)
			row.AnnualGrade = QuarterGrade(qGradeSum, row.QuartersCount, d.Settings)
		}
		rows = append(rows, row)
	}

	slices.SortFunc(rows, func(a, b AnnualSubjectRow) int {
		return cmp.Compare(a.Subject, b.Subject)
	})
	return rows
}

// StudyHeatmapLevel maps daily study minutes to a 5-step intensity bucket (0..4):
// 0 = none, 1 = 1–24m, 2 = 25–59m, 3 = 60–119m, 4 = 120m+.
func StudyHeatmapLevel(minutes int) int {
	switch {
	case minutes <= 0:
		return 0
	case minutes < 25:
		return 1
	case minutes < 60:
		return 2
	case minutes < 120:
		return 3
	default:
		return 4
	}
}

// StudyHeatmap builds a GitHub-contributions-style Mon–Sun grid covering the last N weeks
// ending with the week containing now. Pass an empty subject for overall activity across all subjects.
func (d *Diary) StudyHeatmap(now time.Time, weeks int, subject string) StudyHeatmap {
	if weeks <= 0 {
		weeks = 12
	}
	filterSubj := strings.TrimSpace(subject)

	localNow := now.In(time.Local)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.Local)
	endMonday := mondayOfWeek(today)
	startMonday := endMonday.AddDate(0, 0, -(weeks-1)*7)

	dailyMinutes := make(map[string]int)
	for _, s := range d.StudySessions {
		if s.Minutes <= 0 {
			continue
		}
		if filterSubj != "" && s.Subject != filterSubj {
			continue
		}
		t := s.CompletedAt.In(time.Local)
		if t.Before(startMonday) {
			continue
		}
		key := t.Format("2006-01-02")
		dailyMinutes[key] += s.Minutes
	}

	hm := StudyHeatmap{
		Weeks:      weeks,
		WeekStarts: make([]time.Time, weeks),
		Columns:    make([][7]HeatmapCell, weeks),
	}

	for w := range weeks {
		colMonday := startMonday.AddDate(0, 0, w*7)
		hm.WeekStarts[w] = colMonday
		for day := range 7 {
			cellDate := colMonday.AddDate(0, 0, day)
			key := cellDate.Format("2006-01-02")
			future := cellDate.After(today)
			mins := 0
			if !future {
				mins = dailyMinutes[key]
				if mins > 0 {
					hm.ActiveDays++
					hm.TotalMinutes += mins
					if mins > hm.MaxMinutes {
						hm.MaxMinutes = mins
					}
				}
			}
			hm.Columns[w][day] = HeatmapCell{
				Date:    key,
				Minutes: mins,
				Level:   StudyHeatmapLevel(mins),
				Future:  future,
			}
		}
	}

	return hm
}

// QuarterGrade computes the resulting quarter mark using exact integer-hundredths thresholds.
func QuarterGrade(weightedSum, totalWeight int, cfg Settings) int {
	if totalWeight <= 0 {
		return 0
	}
	s100 := weightedSum * 100
	switch {
	case s100 >= cfg.ThresholdHundredths(5)*totalWeight:
		return 5
	case s100 >= cfg.ThresholdHundredths(4)*totalWeight:
		return 4
	case s100 >= cfg.ThresholdHundredths(3)*totalWeight:
		return 3
	default:
		return 2
	}
}

// GradesNeededFor computes the minimum count of incomingGrade (with incomingWeight)
// required to reach at least threshold100 (in hundredths, e.g. 450 for 4.50).
func GradesNeededFor(weightedSum, totalWeight, threshold100, incomingGrade, incomingWeight int) int {
	if incomingWeight <= 0 {
		incomingWeight = 1
	}
	if totalWeight <= 0 {
		if incomingGrade*100 >= threshold100 {
			return 1
		}
		return -1
	}
	deficit := threshold100*totalWeight - weightedSum*100
	if deficit <= 0 {
		return 0
	}
	step := incomingWeight * (incomingGrade*100 - threshold100)
	if step <= 0 {
		return -1
	}
	return (deficit + step - 1) / step
}

// SafetyMarginFor computes how many lower marks (badGrade with badWeight) can be received
// while remaining at or above threshold100.
func SafetyMarginFor(weightedSum, totalWeight, threshold100, badGrade, badWeight int) int {
	if totalWeight <= 0 {
		return 0
	}
	if badWeight <= 0 {
		badWeight = 1
	}
	surplus := weightedSum*100 - threshold100*totalWeight
	if surplus < 0 {
		return 0
	}
	loss := badWeight * (threshold100 - badGrade*100)
	if loss <= 0 {
		return -1
	}
	return surplus / loss
}

func buildTargets(wSum, wTotal int, cfg Settings) []TargetRequirement {
	targets := make([]TargetRequirement, 0, 3)
	for _, t := range []int{3, 4, 5} {
		thr100 := cfg.ThresholdHundredths(t)
		targets = append(targets, TargetRequirement{
			TargetGrade: t,
			Threshold:   float64(thr100) / 100.0,
			Reached:     wTotal > 0 && wSum*100 >= thr100*wTotal,
			NeedBy5:     GradesNeededFor(wSum, wTotal, thr100, 5, 1),
			NeedBy4:     GradesNeededFor(wSum, wTotal, thr100, 4, 1),
			NeedBy3:     GradesNeededFor(wSum, wTotal, thr100, 3, 1),
		})
	}
	return targets
}

// SimulateSubject applies hypothetical grades on top of an existing subject statistic without mutating base.
func SimulateSubject(base SubjectStat, extra []SimulatedGrade, cfg Settings) SubjectStat {
	res := base
	res.Trend = slices.Clone(base.Trend)
	for _, sg := range extra {
		w := sg.Weight
		if w <= 0 {
			w = 1
		}
		res.WeightedSum += sg.Value * w
		res.TotalWeight += w
		res.Count++
		if sg.Value < res.Min || res.Min == 0 {
			res.Min = sg.Value
		}
		if sg.Value > res.Max {
			res.Max = sg.Value
		}
		res.Trend = append(res.Trend, sg.Value)
	}
	if len(res.Trend) > 10 {
		res.Trend = res.Trend[len(res.Trend)-10:]
	}
	if res.TotalWeight > 0 {
		res.Average = float64(res.WeightedSum) / float64(res.TotalWeight)
	}
	res.QuarterGrade = QuarterGrade(res.WeightedSum, res.TotalWeight, cfg)
	res.Targets = buildTargets(res.WeightedSum, res.TotalWeight, cfg)
	return res
}

// OverallWeightedTotals returns exact weighted sum and total weight for the selected quarter (0 = all).
func (d *Diary) OverallWeightedTotals(quarter int) (sum, weight int) {
	for _, g := range d.Grades {
		if quarter > 0 && g.Quarter != quarter {
			continue
		}
		w := g.Weight
		if w <= 0 {
			w = 1
		}
		sum += g.Value * w
		weight += w
	}
	return sum, weight
}

// OverallAverage computes the weighted arithmetic mean for the selected quarter (0 = all).
func (d *Diary) OverallAverage(quarter int) float64 {
	sum, weight := d.OverallWeightedTotals(quarter)
	if weight == 0 {
		return 0
	}
	return float64(sum) / float64(weight)
}

// GradeDistribution returns grade counts indexed by mark value (1..5).
func (d *Diary) GradeDistribution(quarter int) [6]int {
	var dist [6]int
	for _, g := range d.Grades {
		if quarter > 0 && g.Quarter != quarter {
			continue
		}
		if g.Value >= 1 && g.Value <= 5 {
			dist[g.Value]++
		}
	}
	return dist
}

// SubjectStats builds per-subject statistics sorted alphabetically by subject name.
func (d *Diary) SubjectStats(quarter int, query string) []SubjectStat {
	type timedGrade struct {
		date  time.Time
		id    int
		value int
	}
	type acc struct {
		wSum, wTotal, count, min, max int
		items                         []timedGrade
	}
	q := strings.ToLower(strings.TrimSpace(query))
	grouped := make(map[string]*acc)

	for _, g := range d.Grades {
		if quarter > 0 && g.Quarter != quarter {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(g.Subject), q) {
			continue
		}
		w := g.Weight
		if w <= 0 {
			w = 1
		}
		a, ok := grouped[g.Subject]
		if !ok {
			grouped[g.Subject] = &acc{
				wSum:   g.Value * w,
				wTotal: w,
				count:  1,
				min:    g.Value,
				max:    g.Value,
				items:  []timedGrade{{date: g.Date, id: g.ID, value: g.Value}},
			}
			continue
		}
		a.wSum += g.Value * w
		a.wTotal += w
		a.count++
		if g.Value < a.min {
			a.min = g.Value
		}
		if g.Value > a.max {
			a.max = g.Value
		}
		a.items = append(a.items, timedGrade{date: g.Date, id: g.ID, value: g.Value})
	}

	stats := make([]SubjectStat, 0, len(grouped))
	for subj, a := range grouped {
		slices.SortFunc(a.items, func(x, y timedGrade) int {
			if c := x.date.Compare(y.date); c != 0 {
				return c
			}
			return cmp.Compare(x.id, y.id)
		})
		start := max(0, len(a.items)-8)
		trend := make([]int, 0, len(a.items)-start)
		for _, it := range a.items[start:] {
			trend = append(trend, it.value)
		}

		personalGoal := 0
		if note, ok := d.GetSubjectNote(subj); ok {
			personalGoal = note.TargetGrade
		}

		stats = append(stats, SubjectStat{
			Subject:      subj,
			Count:        a.count,
			WeightedSum:  a.wSum,
			TotalWeight:  a.wTotal,
			Average:      float64(a.wSum) / float64(a.wTotal),
			QuarterGrade: QuarterGrade(a.wSum, a.wTotal, d.Settings),
			PersonalGoal: personalGoal,
			Min:          a.min,
			Max:          a.max,
			Trend:        trend,
			Targets:      buildTargets(a.wSum, a.wTotal, d.Settings),
		})
	}

	slices.SortFunc(stats, func(a, b SubjectStat) int {
		return cmp.Compare(a.Subject, b.Subject)
	})
	return stats
}

func mondayOfWeek(t time.Time) time.Time {
	local := t.In(time.Local)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.Local)
	wd := int(midnight.Weekday())
	if wd == 0 {
		wd = 7
	}
	return midnight.AddDate(0, 0, -(wd - 1))
}

// WeeklyAverages groups grades into Monday–Sunday buckets.
// Passing an empty subject computes the overall average trend across all subjects.
func (d *Diary) WeeklyAverages(quarter int, subject string, maxWeeks int) []WeeklyPoint {
	type bucket struct {
		monday time.Time
		wSum   int
		wTotal int
		count  int
	}

	buckets := make(map[string]*bucket)
	for _, g := range d.Grades {
		if quarter > 0 && g.Quarter != quarter {
			continue
		}
		if subject != "" && g.Subject != subject {
			continue
		}
		w := g.Weight
		if w <= 0 {
			w = 1
		}
		mon := mondayOfWeek(g.Date)
		key := mon.Format("2006-01-02")
		b, ok := buckets[key]
		if !ok {
			buckets[key] = &bucket{monday: mon, wSum: g.Value * w, wTotal: w, count: 1}
			continue
		}
		b.wSum += g.Value * w
		b.wTotal += w
		b.count++
	}

	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	points := make([]WeeklyPoint, 0, len(keys))
	cumSum, cumWeight := 0, 0
	for _, k := range keys {
		b := buckets[k]
		cumSum += b.wSum
		cumWeight += b.wTotal
		points = append(points, WeeklyPoint{
			WeekKey:       k,
			Label:         b.monday.Format("02.01"),
			WeekAvg:       float64(b.wSum) / float64(b.wTotal),
			CumulativeAvg: float64(cumSum) / float64(cumWeight),
			WeekSum:       b.wSum,
			WeekWeight:    b.wTotal,
			CumSum:        cumSum,
			CumWeight:     cumWeight,
			GradeCount:    b.count,
		})
	}

	if maxWeeks > 0 && len(points) > maxWeeks {
		points = points[len(points)-maxWeeks:]
	}
	return points
}

// StudyAnalytics computes today's and this week's focus minutes, consecutive-day streak, and per-subject breakdown.
func (d *Diary) StudyAnalytics(now time.Time) StudySummary {
	localNow := now.In(time.Local)
	todayKey := localNow.Format("2006-01-02")
	weekStart := mondayOfWeek(localNow)

	summary := StudySummary{}
	bySubj := make(map[string]*StudyStat)
	activeDays := make(map[string]struct{})

	for _, s := range d.StudySessions {
		if s.Minutes <= 0 {
			continue
		}
		t := s.CompletedAt.In(time.Local)
		dayKey := t.Format("2006-01-02")
		activeDays[dayKey] = struct{}{}

		summary.TotalMinutes += s.Minutes
		summary.TotalCount++
		if dayKey == todayKey {
			summary.TodayMinutes += s.Minutes
		}
		if !t.Before(weekStart) {
			summary.WeekMinutes += s.Minutes
		}

		subj := s.Subject
		if subj == "" {
			subj = "General"
		}
		st, ok := bySubj[subj]
		if !ok {
			bySubj[subj] = &StudyStat{Subject: subj, Sessions: 1, Minutes: s.Minutes}
		} else {
			st.Sessions++
			st.Minutes += s.Minutes
		}
	}

	cursor := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.Local)
	if _, ok := activeDays[cursor.Format("2006-01-02")]; !ok {
		cursor = cursor.AddDate(0, 0, -1)
	}
	for {
		if _, ok := activeDays[cursor.Format("2006-01-02")]; !ok {
			break
		}
		summary.StreakDays++
		cursor = cursor.AddDate(0, 0, -1)
	}

	summary.BySubject = make([]StudyStat, 0, len(bySubj))
	for _, st := range bySubj {
		summary.BySubject = append(summary.BySubject, *st)
	}
	slices.SortFunc(summary.BySubject, func(a, b StudyStat) int {
		if c := cmp.Compare(b.Minutes, a.Minutes); c != 0 {
			return c
		}
		return cmp.Compare(a.Subject, b.Subject)
	})
	return summary
}

// Dashboard builds the overview summary for the given quarter and timestamp.
func (d *Diary) Dashboard(quarter int, now time.Time) DashboardSummary {
	dayIdx := int(now.Weekday()) - 1
	if dayIdx < 0 || dayIdx >= WeekdayCount {
		dayIdx = -1
	}

	wSum, wTotal := d.OverallWeightedTotals(quarter)
	avg := 0.0
	if wTotal > 0 {
		avg = float64(wSum) / float64(wTotal)
	}

	summary := DashboardSummary{
		Now:           now,
		DayIndex:      dayIdx,
		OverallSum:    wSum,
		OverallWeight: wTotal,
		OverallAvg:    avg,
		Distribution:  d.GradeDistribution(quarter),
		UpcomingExams: d.FilterExams("", true, now),
		Study:         d.StudyAnalytics(now),
	}
	if dayIdx >= 0 {
		summary.TodayLessons = d.LessonsForDay(dayIdx)
	}

	for _, g := range d.Grades {
		if quarter == 0 || g.Quarter == quarter {
			summary.TotalGrades++
		}
	}

	for _, h := range d.FilterHomeworks("", false) {
		if h.Done {
			summary.DoneHW++
			continue
		}
		summary.ActiveHW++
		days, ok := DaysUntilDue(h.DueDate, now)
		if ok && days < 0 {
			summary.OverdueHW++
		}
		if h.Priority || (ok && days <= 2) {
			summary.UrgentHWs = append(summary.UrgentHWs, h)
		}
	}

	for _, st := range d.SubjectStats(quarter, "") {
		if st.QuarterGrade <= 3 {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
			continue
		}
		if st.PersonalGoal >= 3 && st.QuarterGrade < st.PersonalGoal {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
			continue
		}
		if st.QuarterGrade == 4 && st.Targets[2].NeedBy5 > 0 && st.Targets[2].NeedBy5 <= 2 {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
		}
	}
	return summary
}
