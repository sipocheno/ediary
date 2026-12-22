package domain

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

func CreditWeightedGPA(stats []SubjectStat, yc YearConfig) CreditGPASummary {
	var weightedSum, totalCredits float64
	var sum100, cred100Total int64
	covered, total := 0, 0

	for _, s := range stats {
		if s.TotalWeight <= 0 {
			continue
		}
		total++
		if s.Credits <= 0 {
			continue
		}
		covered++
		weightedSum += s.Average * s.Credits
		totalCredits += s.Credits

		c100 := int64(math.Round(s.Credits * 100))
		avg100 := int64(math.Round(s.Average * 100))
		sum100 += avg100 * c100
		cred100Total += c100
	}
	if covered == 0 || totalCredits <= 0 || cred100Total <= 0 {
		return CreditGPASummary{TotalSubjects: total}
	}

	avg := weightedSum / totalCredits
	totalCredits = math.Round(totalCredits*100) / 100
	tier := ScaleTierFromWeighted(sum100, cred100Total, yc)
	return CreditGPASummary{
		Avg:             avg,
		Tier:            tier,
		TotalCredits:    totalCredits,
		CoveredSubjects: covered,
		TotalSubjects:   total,
		Valid:           true,
	}
}

func AnnualCreditGPA(rows []AnnualSubjectRow, yc YearConfig) CreditGPASummary {
	var weightedSum, totalCredits float64
	var sum100, cred100Total int64
	covered, total := 0, 0

	for _, r := range rows {
		if !r.HasAnnual {
			continue
		}
		total++
		if r.Credits <= 0 {
			continue
		}
		covered++
		weightedSum += r.AnnualAvg * r.Credits
		totalCredits += r.Credits

		c100 := int64(math.Round(r.Credits * 100))
		avg100 := int64(math.Round(r.AnnualAvg * 100))
		sum100 += avg100 * c100
		cred100Total += c100
	}
	if covered == 0 || totalCredits <= 0 || cred100Total <= 0 {
		return CreditGPASummary{TotalSubjects: total}
	}

	avg := weightedSum / totalCredits
	totalCredits = math.Round(totalCredits*100) / 100
	tier := ScaleTierFromWeighted(sum100, cred100Total, yc)
	return CreditGPASummary{
		Avg:             avg,
		Tier:            tier,
		TotalCredits:    totalCredits,
		CoveredSubjects: covered,
		TotalSubjects:   total,
		Valid:           true,
	}
}

func PlanGlobalGPA(stats []SubjectStat, yc YearConfig, gradeWeight, targetAvg float64, useCredits bool) GlobalGPAPlan {
	spec := yc.ScaleSpec()
	topMark100 := spec.QuickMarks100[3]
	w := NormalizeWeight(gradeWeight)
	w100 := int64(WeightHundredths(w))

	creditSummary := CreditWeightedGPA(stats, yc)
	if useCredits && !creditSummary.Valid {
		useCredits = false
	}

	type subjState struct {
		subject string
		wSum    int64
		wTotal  int64
		credits float64
	}
	active := make([]subjState, 0, len(stats))
	for _, s := range stats {
		if s.TotalWeight <= 0 {
			continue
		}
		if useCredits && s.Credits <= 0 {
			continue
		}
		active = append(active, subjState{
			subject: s.Subject,
			wSum:    s.WeightedSum,
			wTotal:  s.TotalWeight,
			credits: s.Credits,
		})
	}

	evalMetric := func(states []subjState) (avg float64, tier int) {
		if len(states) == 0 {
			return 0, 0
		}
		if useCredits {
			var num, den float64
			var s100, c100Tot int64
			for _, st := range states {
				sAvg := float64(st.wSum) / (float64(st.wTotal) * 100.0)
				num += sAvg * st.credits
				den += st.credits
				c100 := int64(math.Round(st.credits * 100))
				s100 += int64(math.Round(sAvg*100)) * c100
				c100Tot += c100
			}
			if den <= 0 {
				return 0, 0
			}
			return num / den, ScaleTierFromWeighted(s100, c100Tot, yc)
		}
		var totSum, totW int64
		for _, st := range states {
			totSum += st.wSum
			totW += st.wTotal
		}
		if totW <= 0 {
			return 0, 0
		}
		return float64(totSum) / (float64(totW) * 100.0), ScaleTierFromWeighted(totSum, totW, yc)
	}

	curAvg, curTier := evalMetric(active)
	if targetAvg <= 0 {
		switch {
		case curAvg+1e-9 < yc.Thresholds[0]:
			targetAvg = yc.Thresholds[0]
		case curAvg+1e-9 < yc.Thresholds[1]:
			targetAvg = yc.Thresholds[1]
		default:
			targetAvg = yc.Thresholds[2]
		}
	}
	targetAvg = math.Round(targetAvg*100) / 100

	plan := GlobalGPAPlan{
		UseCredits:   useCredits,
		TopMark100:   topMark100,
		GradeWeight:  w,
		CurrentAvg:   curAvg,
		CurrentTier:  curTier,
		TargetAvg:    targetAvg,
		AlreadyMet:   len(active) > 0 && curAvg+1e-9 >= targetAvg,
		ProjectedAvg: curAvg,
	}
	if len(active) == 0 {
		return plan
	}

	const maxSoloMarks = 20
	items := make([]GPAImpactItem, 0, len(active))
	for i, st := range active {
		curSubjAvg := float64(st.wSum) / (float64(st.wTotal) * 100.0)
		newSubjAvg := float64(st.wSum+int64(topMark100)*w100) / (float64(st.wTotal+w100) * 100.0)

		trial := slices.Clone(active)
		trial[i].wSum += int64(topMark100) * w100
		trial[i].wTotal += w100
		afterAvg, _ := evalMetric(trial)

		solo := 0
		if !plan.AlreadyMet {
			solo = -1
			simSolo := slices.Clone(active)
			for n := 1; n <= maxSoloMarks; n++ {
				simSolo[i].wSum += int64(topMark100) * w100
				simSolo[i].wTotal += w100
				a, _ := evalMetric(simSolo)
				if a+1e-9 >= targetAvg {
					solo = n
					break
				}
			}
		}

		items = append(items, GPAImpactItem{
			Subject:       st.subject,
			CurrentAvg:    curSubjAvg,
			NewSubjectAvg: newSubjAvg,
			Credits:       st.credits,
			TotalWeight:   float64(st.wTotal) / 100.0,
			MetricBefore:  curAvg,
			MetricAfter:   afterAvg,
			MetricDelta:   afterAvg - curAvg,
			SoloNeeded:    solo,
		})
	}

	slices.SortStableFunc(items, func(a, b GPAImpactItem) int {
		if math.Abs(a.MetricDelta-b.MetricDelta) > 1e-9 {
			return cmp.Compare(b.MetricDelta, a.MetricDelta)
		}
		if c := cmp.Compare(a.CurrentAvg, b.CurrentAvg); c != 0 {
			return c
		}
		return cmp.Compare(a.Subject, b.Subject)
	})
	plan.Items = items

	if plan.AlreadyMet {
		plan.Reachable = true
		return plan
	}

	const maxGreedySteps = 15
	sim := slices.Clone(active)
	stepCounts := make(map[string]int)
	stepOrder := make([]string, 0, len(active))
	for step := 1; step <= maxGreedySteps; step++ {
		baseAvg, _ := evalMetric(sim)
		bestIdx := -1
		bestAvg := baseAvg
		for i := range sim {
			sim[i].wSum += int64(topMark100) * w100
			sim[i].wTotal += w100
			cand, _ := evalMetric(sim)
			sim[i].wSum -= int64(topMark100) * w100
			sim[i].wTotal -= w100
			if cand > bestAvg+1e-12 {
				bestAvg = cand
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			break
		}
		sim[bestIdx].wSum += int64(topMark100) * w100
		sim[bestIdx].wTotal += w100
		subj := sim[bestIdx].subject
		if stepCounts[subj] == 0 {
			stepOrder = append(stepOrder, subj)
		}
		stepCounts[subj]++
		plan.TotalMarksReq = step
		plan.ProjectedAvg = bestAvg
		if bestAvg+1e-9 >= targetAvg {
			plan.Reachable = true
			break
		}
	}

	if plan.Reachable {
		for _, subj := range stepOrder {
			plan.GreedyPlan = append(plan.GreedyPlan, GPAGreedyStep{
				Subject: subj,
				Count:   stepCounts[subj],
			})
		}
		slices.SortStableFunc(plan.GreedyPlan, func(a, b GPAGreedyStep) int {
			if c := cmp.Compare(b.Count, a.Count); c != 0 {
				return c
			}
			return cmp.Compare(a.Subject, b.Subject)
		})
	}
	return plan
}

func (d *Diary) AnnualMatrix(query string, includeDrafts bool) []AnnualSubjectRow {
	type pAcc struct {
		count    int
		wSum     int64
		wTotal   int64
		frozen   bool
		pGrade   int
		pAvg     float64
		yc       YearConfig
		rawItems []gradeItem
	}
	type subjAcc struct {
		periods    []pAcc
		extraSum   int64
		extraTotal int64
	}

	year := d.ActiveYear()
	yc := d.YearConfigFor(year)
	spec := yc.ScaleSpec()
	pCount := yc.PeriodCount()
	q := strings.ToLower(strings.TrimSpace(query))
	grouped := make(map[string]*subjAcc)
	getAcc := func(subj string) *subjAcc {
		s, ok := grouped[subj]
		if !ok {
			s = &subjAcc{periods: make([]pAcc, pCount)}
			grouped[subj] = s
		}
		return s
	}

	subjByName := make(map[string]Subject)
	for _, s := range d.Subjects {
		if s.AcademicYear == year {
			subjByName[s.Name] = s
		}
	}

	frozenPeriod := make([]bool, pCount)
	for period := 1; period <= pCount; period++ {
		snap, ok := d.GetPeriodSnapshotForYear(year, period)
		if !ok {
			continue
		}
		pi := period - 1
		frozenPeriod[pi] = true
		snapYC := snap.YearConfig(yc)
		for _, sub := range snap.Subjects {
			if q != "" && !strings.Contains(strings.ToLower(sub.Subject), q) {
				continue
			}
			acc := getAcc(sub.Subject)
			acc.periods[pi] = pAcc{
				count:  sub.Count,
				wSum:   sub.WeightedSum,
				wTotal: sub.TotalWeight,
				frozen: true,
				pGrade: sub.PeriodGrade100,
				pAvg:   sub.Average,
				yc:     snapYC,
			}
		}
	}

	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(g.Subject), q) {
			continue
		}
		pi := g.Period - 1
		w100 := int64(WeightHundredths(g.Weight))
		if pi >= 0 && pi < pCount {
			if frozenPeriod[pi] {
				continue
			}
			acc := getAcc(g.Subject)
			acc.periods[pi].count++
			acc.periods[pi].rawItems = append(acc.periods[pi].rawItems, gradeItem{grade: g, w100: w100})
			acc.periods[pi].yc = yc
		} else if pi >= pCount {
			acc := getAcc(g.Subject)
			acc.extraSum += int64(g.Value100) * w100
			acc.extraTotal += w100
		}
	}

	rows := make([]AnnualSubjectRow, 0, len(grouped))
	for subjName, acc := range grouped {
		row := AnnualSubjectRow{
			Subject: subjName,
			Periods: make([]PeriodCell, pCount),
		}
		meta := subjByName[subjName]
		if meta.TargetGrade100 >= spec.MinGoal100 && meta.TargetGrade100 <= spec.Max100 {
			row.PersonalGoal100 = meta.TargetGrade100
		}
		row.Credits = NormalizeCredits(meta.Credits)

		var pWeightedSum, pWeightTotal int64
		var ySum, yTotal int64
		customPW := yc.HasCustomPeriodWeights()
		if !customPW {
			ySum, yTotal = acc.extraSum, acc.extraTotal
		}

		for i := range pCount {
			pa := acc.periods[i]
			if !pa.frozen && len(pa.rawItems) > 0 {
				tot := computeSubjectWeightedTotals(pa.rawItems, meta)
				pa.wSum, pa.wTotal = tot.wSum, tot.wTotal
			}
			if pa.wTotal <= 0 && !pa.frozen {
				continue
			}
			cellYC := pa.yc
			if cellYC.GradingScale == "" {
				cellYC = yc
			}
			var pGrade100 int
			var pAvg float64
			var tier int
			if pa.frozen {
				pGrade100 = pa.pGrade
				pAvg = pa.pAvg
				if pa.wTotal > 0 {
					tier = ScaleTierFromWeighted(pa.wSum, pa.wTotal, cellYC)
				} else {
					tier = ScaleTierForValue(pGrade100, cellYC)
				}
			} else {
				pGrade100 = PeriodGrade(pa.wSum, pa.wTotal, cellYC)
				pAvg = float64(pa.wSum) / (float64(pa.wTotal) * 100.0)
				tier = ScaleTierFromWeighted(pa.wSum, pa.wTotal, cellYC)
			}
			row.Periods[i] = PeriodCell{
				Count:          pa.count,
				WeightedSum:    pa.wSum,
				TotalWeight:    pa.wTotal,
				Average:        pAvg,
				PeriodGrade100: pGrade100,
				Tier:           tier,
				GradingScale:   cellYC.GradingScale,
				HasData:        true,
				Frozen:         pa.frozen,
			}
			row.FilledCount++
			if cellYC.GradingScale == yc.GradingScale {
				pw100 := int64(WeightHundredths(yc.PeriodWeight(i + 1)))
				pWeightedSum += int64(pGrade100) * pw100
				pWeightTotal += pw100
				if yc.HasCustomPeriodWeights() && pa.wTotal > 0 {
					pAvg100 := (2*pa.wSum + pa.wTotal) / (2 * pa.wTotal)
					ySum += pAvg100 * pw100
					yTotal += pw100
				} else {
					ySum += pa.wSum
					yTotal += pa.wTotal
				}
			}
		}

		if customPW && acc.extraTotal > 0 {
			extraAvg100 := (2*acc.extraSum + acc.extraTotal) / (2 * acc.extraTotal)
			ySum += extraAvg100 * 100
			yTotal += 100
		}

		if yTotal > 0 {
			row.YearWeighted = float64(ySum) / (float64(yTotal) * 100.0)
		}
		if pWeightTotal > 0 {
			row.HasAnnual = true
			row.AnnualAvg = float64(pWeightedSum) / (float64(pWeightTotal) * 100.0)
			row.AnnualGrade100 = PeriodGrade(pWeightedSum, pWeightTotal, yc)
			row.AnnualTier = ScaleTierFromWeighted(pWeightedSum, pWeightTotal, yc)
		} else if yTotal > 0 {
			row.HasAnnual = true
			row.AnnualAvg = row.YearWeighted
			row.AnnualGrade100 = PeriodGrade(ySum, yTotal, yc)
			row.AnnualTier = ScaleTierFromWeighted(ySum, yTotal, yc)
		}
		rows = append(rows, row)
	}

	slices.SortFunc(rows, func(a, b AnnualSubjectRow) int {
		return cmp.Compare(a.Subject, b.Subject)
	})
	return rows
}

func AnnualSummaryAverages(rows []AnnualSubjectRow) (avgOfFinals, avgOfWeighted float64) {
	var finalsSum int64
	var weightedSum float64
	cnt := 0
	for _, r := range rows {
		if !r.HasAnnual {
			continue
		}
		finalsSum += int64(r.AnnualGrade100)
		weightedSum += r.YearWeighted
		cnt++
	}
	if cnt == 0 {
		return 0, 0
	}
	return float64(finalsSum) / (float64(cnt) * 100.0), weightedSum / float64(cnt)
}

func mondayOfWeek(t time.Time) time.Time {
	local := resolveNow(t)
	loc := resolveLocation(local)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	wd := int(midnight.Weekday())
	if wd == 0 {
		wd = 7
	}
	return midnight.AddDate(0, 0, -(wd - 1))
}

func (d *Diary) WeeklyAverages(period int, subject string, maxWeeks int, includeDrafts bool) []WeeklyPoint {
	type bucket struct {
		monday time.Time
		wSum   int64
		wTotal int64
		count  int
	}

	year := d.ActiveYear()
	if period > 0 && d.IsPeriodFrozenForYear(year, period) {
		return nil
	}
	buckets := make(map[string]*bucket)
	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		if subject != "" && !strings.EqualFold(g.Subject, subject) {
			continue
		}
		w100 := int64(WeightHundredths(g.Weight))
		mon := mondayOfWeek(g.Date)
		key := mon.Format("2006-01-02")
		b, ok := buckets[key]
		if !ok {
			buckets[key] = &bucket{monday: mon, wSum: int64(g.Value100) * w100, wTotal: w100, count: 1}
			continue
		}
		b.wSum += int64(g.Value100) * w100
		b.wTotal += w100
		b.count++
	}

	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	points := make([]WeeklyPoint, 0, len(keys))
	var cumSum, cumWeight int64
	for _, k := range keys {
		b := buckets[k]
		cumSum += b.wSum
		cumWeight += b.wTotal
		points = append(points, WeeklyPoint{
			WeekKey:       k,
			Label:         b.monday.Format("02.01"),
			WeekAvg:       float64(b.wSum) / (float64(b.wTotal) * 100.0),
			CumulativeAvg: float64(cumSum) / (float64(cumWeight) * 100.0),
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
