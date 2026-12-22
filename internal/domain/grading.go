package domain

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
)

// PeriodGrade computes the final period mark (in Value100) using exact 64-bit integer arithmetic,
// keeping discrete marks strictly consistent with YearConfig.Thresholds on all 5 scales.
func PeriodGrade(weightedSum, totalWeight int64, yc YearConfig) int {
	if totalWeight <= 0 {
		return 0
	}
	spec := yc.ScaleSpec()
	switch spec.ID {
	case Scale5:
		switch ScaleTierFromWeighted(weightedSum, totalWeight, yc) {
		case 3:
			return 500
		case 2:
			return 400
		case 1:
			return 300
		default:
			return 200
		}
	case ScaleGPA4:
		switch ScaleTierFromWeighted(weightedSum, totalWeight, yc) {
		case 3:
			return 400
		case 2:
			return 300
		case 1:
			return 200
		default:
			if weightedSum >= 50*totalWeight {
				return 100
			}
			return 0
		}
	default:
		roundedInt := (2*weightedSum + 100*totalWeight) / (200 * totalWeight)
		rounded := int(roundedInt * 100)
		rounded = max(spec.Min100, min(spec.Max100, rounded))

		for tier := 3; tier >= 1; tier-- {
			thr100 := int64(yc.ThresholdHundredths(tier))
			thrCeil := ((thr100 + 99) / 100) * 100
			if weightedSum < thr100*totalWeight && int64(rounded) >= thrCeil {
				rounded = max(spec.Min100, int(thrCeil)-100)
			}
		}
		return rounded
	}
}

// GradesNeededFor computes the minimum count of incomingGrade100 (weight in hundredths)
// required to reach at least threshold100 (in hundredths).
func GradesNeededFor(weightedSum, totalWeight int64, threshold100, incomingGrade100, incomingWeight100 int) int {
	if incomingWeight100 <= 0 {
		incomingWeight100 = 100
	}
	if totalWeight <= 0 {
		if incomingGrade100 >= threshold100 {
			return 1
		}
		return -1
	}
	deficit := int64(threshold100)*totalWeight - weightedSum
	if deficit <= 0 {
		return 0
	}
	step := int64(incomingWeight100) * int64(incomingGrade100-threshold100)
	if step <= 0 {
		return -1
	}
	return int((deficit + step - 1) / step)
}

// SafetyMarginFor computes how many lower marks (badGrade100 with badWeight100 in hundredths)
// can be received while remaining at or above threshold100.
func SafetyMarginFor(weightedSum, totalWeight int64, threshold100, badGrade100, badWeight100 int) int {
	if totalWeight <= 0 {
		return 0
	}
	if badWeight100 <= 0 {
		badWeight100 = 100
	}
	surplus := weightedSum - int64(threshold100)*totalWeight
	if surplus < 0 {
		return 0
	}
	loss := int64(badWeight100) * int64(threshold100-badGrade100)
	if loss <= 0 {
		return -1
	}
	return int(surplus / loss)
}

// SolvePeriodScenarios computes reachability, exact minimum average needed, and realistic grade
// combinations across the full active grading scale over remainingLessons.
func SolvePeriodScenarios(weightedSum, totalWeight int64, tier int, yc YearConfig, remainingLessons int, gradeWeight float64) ScenarioReport {
	remainingLessons = max(1, min(20, remainingLessons))
	spec := yc.ScaleSpec()
	thr100 := int64(yc.ThresholdHundredths(tier))
	w := NormalizeWeight(gradeWeight)
	w100 := int64(WeightHundredths(w))

	newTotalW := totalWeight + int64(remainingLessons)*w100
	maxSum := weightedSum + int64(remainingLessons)*int64(spec.Max100)*w100
	maxPossibleAvg := 0.0
	if newTotalW > 0 {
		maxPossibleAvg = float64(maxSum) / (float64(newTotalW) * 100.0)
	}

	targetGrade100 := spec.TargetMarks100[max(0, min(2, tier-1))]
	report := ScenarioReport{
		Tier:             tier,
		TargetGrade100:   targetGrade100,
		Threshold:        float64(thr100) / 100.0,
		RemainingLessons: remainingLessons,
		GradeWeight:      w,
		AlreadyReached:   totalWeight > 0 && weightedSum >= thr100*totalWeight,
		MaxPossibleAvg:   maxPossibleAvg,
	}

	if maxSum < thr100*newTotalW {
		report.Reachable = false
		return report
	}
	report.Reachable = true

	deficit := thr100*newTotalW - weightedSum
	minSum100 := int64(remainingLessons) * int64(spec.Min100)
	if deficit > 0 {
		needed := (deficit + w100 - 1) / w100
		if needed > minSum100 {
			minSum100 = needed
		}
	}
	report.MinRequiredAvg = float64(minSum100) / (float64(remainingLessons) * 100.0)

	const stepUnit = 100
	minIntSum := (minSum100 + stepUnit - 1) / stepUnit
	minUnit := int64(spec.Min)
	maxUnit := int64(spec.Max)
	if minIntSum < int64(remainingLessons)*minUnit {
		minIntSum = int64(remainingLessons) * minUnit
	}
	if minIntSum > int64(remainingLessons)*maxUnit {
		minIntSum = int64(remainingLessons) * maxUnit
	}

	seenKey := make(map[string]struct{})
	addCombo := func(items []ScenarioMarkCount) {
		var clean []ScenarioMarkCount
		var sumUnits int64
		totalCnt := 0
		for _, it := range items {
			if it.Count <= 0 {
				continue
			}
			clean = append(clean, it)
			sumUnits += int64(it.Mark100) * int64(it.Count)
			totalCnt += it.Count
		}
		if totalCnt != remainingLessons {
			return
		}
		finalSum := weightedSum + sumUnits*w100
		if finalSum < thr100*newTotalW {
			return
		}
		slices.SortFunc(clean, func(a, b ScenarioMarkCount) int {
			return cmp.Compare(b.Mark100, a.Mark100)
		})
		var keyB strings.Builder
		for _, it := range clean {
			fmt.Fprintf(&keyB, "%d:%d;", it.Mark100, it.Count)
		}
		key := keyB.String()
		if _, dup := seenKey[key]; dup {
			return
		}
		seenKey[key] = struct{}{}
		report.Scenarios = append(report.Scenarios, PeriodScenario{
			Items:    clean,
			FinalAvg: float64(finalSum) / (float64(newTotalW) * 100.0),
		})
	}

	baseUnit := minIntSum / int64(remainingLessons)
	rem := int(minIntSum % int64(remainingLessons))
	if rem == 0 {
		addCombo([]ScenarioMarkCount{{Mark100: int(baseUnit) * 100, Count: remainingLessons}})
	} else {
		addCombo([]ScenarioMarkCount{
			{Mark100: int(baseUnit+1) * 100, Count: rem},
			{Mark100: int(baseUnit) * 100, Count: remainingLessons - rem},
		})
	}

	if spec.ID == Scale5 || spec.ID == ScaleGPA4 {
		marks := make([]int, 0, spec.Max-spec.Min+1)
		for v := spec.Min; v <= spec.Max; v++ {
			marks = append(marks, v)
		}
		var dfs func(idx, left int, curSum int64, counts []int)
		var bestCombos [][]int
		counts := make([]int, len(marks))
		dfs = func(idx, left int, curSum int64, counts []int) {
			if len(bestCombos) >= 16 {
				return
			}
			if idx == len(marks)-1 {
				counts[idx] = left
				if curSum+int64(left*marks[idx]) == minIntSum {
					bestCombos = append(bestCombos, slices.Clone(counts))
				}
				counts[idx] = 0
				return
			}
			for c := 0; c <= left; c++ {
				remLeft := left - c
				nextSum := curSum + int64(c*marks[idx])
				minRest := nextSum + int64(remLeft*marks[idx+1])
				maxRest := nextSum + int64(remLeft*marks[len(marks)-1])
				if minIntSum < minRest || minIntSum > maxRest {
					continue
				}
				counts[idx] = c
				dfs(idx+1, remLeft, nextSum, counts)
			}
			counts[idx] = 0
		}
		dfs(0, remainingLessons, 0, counts)
		for _, cArr := range bestCombos {
			items := make([]ScenarioMarkCount, 0, len(marks))
			for i, cnt := range cArr {
				if cnt > 0 {
					items = append(items, ScenarioMarkCount{Mark100: marks[i] * 100, Count: cnt})
				}
			}
			addCombo(items)
		}
	} else if remainingLessons >= 2 {
		for highCnt := 1; highCnt < remainingLessons; highCnt++ {
			restCnt := remainingLessons - highCnt
			restSum := minIntSum - int64(highCnt)*maxUnit
			if restSum < int64(restCnt)*minUnit {
				continue
			}
			loUnit := restSum / int64(restCnt)
			loRem := int(restSum % int64(restCnt))
			if loUnit > maxUnit || (loRem > 0 && loUnit+1 > maxUnit) {
				continue
			}
			items := []ScenarioMarkCount{{Mark100: int(maxUnit) * 100, Count: highCnt}}
			if loRem > 0 {
				if int(loUnit+1) == int(maxUnit) {
					items[0].Count += loRem
				} else {
					items = append(items, ScenarioMarkCount{Mark100: int(loUnit+1) * 100, Count: loRem})
				}
				if restCnt-loRem > 0 {
					items = append(items, ScenarioMarkCount{Mark100: int(loUnit) * 100, Count: restCnt - loRem})
				}
			} else if int(loUnit) == int(maxUnit) {
				items[0].Count += restCnt
			} else {
				items = append(items, ScenarioMarkCount{Mark100: int(loUnit) * 100, Count: restCnt})
			}
			addCombo(items)
		}
	}

	if len(report.Scenarios) > 4 {
		report.Scenarios = report.Scenarios[:4]
	}
	return report
}

func buildTargets(wSum, wTotal int64, yc YearConfig) []TargetRequirement {
	spec := yc.ScaleSpec()
	topMark100 := spec.QuickMarks100[3]
	targets := make([]TargetRequirement, 0, 3)
	for tier := 1; tier <= 3; tier++ {
		thr100 := yc.ThresholdHundredths(tier)
		targets = append(targets, TargetRequirement{
			Tier:           tier,
			TargetGrade100: spec.TargetMarks100[tier-1],
			Threshold:      float64(thr100) / 100.0,
			Reached:        wTotal > 0 && wSum >= int64(thr100)*wTotal,
			TopMark100:     topMark100,
			NeedTop:        GradesNeededFor(wSum, wTotal, thr100, topMark100, 100),
		})
	}
	return targets
}

func evaluateGoal(wSum, wTotal int64, periodGrade100, personalGoal100 int, yc YearConfig) (met bool, needTop int) {
	spec := yc.ScaleSpec()
	if personalGoal100 < spec.MinGoal100 || personalGoal100 > spec.Max100 {
		return false, 0
	}
	if periodGrade100 >= personalGoal100 {
		return true, 0
	}
	thr100 := yc.GoalThresholdHundredths(personalGoal100)
	return false, GradesNeededFor(wSum, wTotal, thr100, spec.QuickMarks100[3], 100)
}

// SimulateSubject applies hypothetical grades on top of an existing subject statistic without mutating base.
// When the subject uses SyllabusModeCategories and a simulated grade specifies a category, the rubric
// category weights are recalculated accurately; unconfigured categories increment UncategorizedCount.
func SimulateSubject(base SubjectStat, extra []SimulatedGrade, yc YearConfig) SubjectStat {
	res := base
	res.Trend100 = slices.Clone(base.Trend100)
	res.CategoryWeights = maps.Clone(base.CategoryWeights)
	res.RubricCats = slices.Clone(base.RubricCats)

	isRubric := NormalizeSyllabusMode(base.SyllabusMode) == SyllabusModeCategories && len(base.CategoryWeights) > 0
	hasCategorizedSim := false
	for _, sg := range extra {
		if NormalizeGradeCategory(sg.Category) != GradeCatNone {
			hasCategorizedSim = true
			break
		}
	}

	if isRubric && hasCategorizedSim {
		type catAcc struct {
			count int
			sum   int64
			w     int64
		}
		byCat := make(map[string]*catAcc, len(base.RubricCats)+len(extra))
		var realKeptW int64
		for _, c := range base.RubricCats {
			if c.TotalWeight <= 0 {
				continue
			}
			byCat[c.Category] = &catAcc{count: c.Count, sum: c.WeightedSum, w: c.TotalWeight}
			realKeptW += c.TotalWeight
		}

		var genericExtras []SimulatedGrade
		for _, sg := range extra {
			w100 := int64(WeightHundredths(sg.Weight))
			res.Count++
			if res.Count == 1 || sg.Value100 < res.Min100 {
				res.Min100 = sg.Value100
			}
			if res.Count == 1 || sg.Value100 > res.Max100 {
				res.Max100 = sg.Value100
			}
			res.Trend100 = append(res.Trend100, sg.Value100)

			cat := NormalizeGradeCategory(sg.Category)
			if cat == GradeCatNone {
				genericExtras = append(genericExtras, sg)
				continue
			}
			if cw, ok := base.CategoryWeights[cat]; !ok || cw <= 0 {
				res.UncategorizedCount++
				continue
			}
			a, ok := byCat[cat]
			if !ok {
				a = &catAcc{}
				byCat[cat] = a
			}
			a.count++
			a.sum += int64(sg.Value100) * w100
			a.w += w100
			realKeptW += w100
		}

		if len(byCat) > 0 && realKeptW > 0 {
			var rubricSum, rubricWeight int64
			var rebuiltCats []CategoryStat
			for _, cat := range AllGradeCategories {
				a, ok := byCat[cat]
				if !ok || a.w <= 0 {
					continue
				}
				cw100 := int64(math.Round(base.CategoryWeights[cat] * 100))
				if cw100 <= 0 {
					continue
				}
				catAvg100 := (2*a.sum + a.w) / (2 * a.w)
				rubricSum += catAvg100 * cw100
				rubricWeight += cw100
				rebuiltCats = append(rebuiltCats, CategoryStat{
					Category:    cat,
					Count:       a.count,
					WeightedSum: a.sum,
					TotalWeight: a.w,
					Average:     float64(a.sum) / (float64(a.w) * 100.0),
				})
			}
			if rubricWeight > 0 {
				res.RubricApplied = true
				res.RubricCats = rebuiltCats
				res.TotalWeight = realKeptW
				res.WeightedSum = int64(math.Round((float64(rubricSum) / float64(rubricWeight)) * float64(realKeptW)))
			}
		}

		for _, sg := range genericExtras {
			w100 := int64(WeightHundredths(sg.Weight))
			res.WeightedSum += int64(sg.Value100) * w100
			res.TotalWeight += w100
		}
	} else {
		for _, sg := range extra {
			w100 := int64(WeightHundredths(sg.Weight))
			res.WeightedSum += int64(sg.Value100) * w100
			res.TotalWeight += w100
			res.Count++
			if res.Count == 1 || sg.Value100 < res.Min100 {
				res.Min100 = sg.Value100
			}
			if res.Count == 1 || sg.Value100 > res.Max100 {
				res.Max100 = sg.Value100
			}
			res.Trend100 = append(res.Trend100, sg.Value100)
		}
	}

	if len(res.Trend100) > 10 {
		res.Trend100 = res.Trend100[len(res.Trend100)-10:]
	}
	if res.TotalWeight > 0 {
		res.Average = float64(res.WeightedSum) / (float64(res.TotalWeight) * 100.0)
	}
	if res.Count > 0 {
		res.AvgWeight = (float64(res.TotalWeight) / 100.0) / float64(res.Count)
	}
	res.PeriodGrade100 = PeriodGrade(res.WeightedSum, res.TotalWeight, yc)
	res.Tier = ScaleTierFromWeighted(res.WeightedSum, res.TotalWeight, yc)
	res.GoalMet, res.GoalNeedTop = evaluateGoal(res.WeightedSum, res.TotalWeight, res.PeriodGrade100, res.PersonalGoal100, yc)
	res.Targets = buildTargets(res.WeightedSum, res.TotalWeight, yc)
	return res
}

// ── Drop Lowest N (strictly per-period) & Syllabus Category Rubric Engine ────

type gradeItem struct {
	grade Grade
	w100  int64
}

type subjectTotals struct {
	wSum               int64
	wTotal             int64
	heavyW             int64
	droppedCount       int
	droppedIDs         map[int]bool
	uncategorizedCount int
	rubricApplied      bool
	rubricCats         []CategoryStat
}

// selectDroppedIndicesPerPeriod drops the lowest N marks inside each academic period independently,
// ensuring SubjectStats(0), OverallAverage(0), DroppedGradeIDs(0), and AnnualMatrix agree identically.
func selectDroppedIndicesPerPeriod(items []gradeItem, dropLowest int) map[int]bool {
	if dropLowest <= 0 || len(items) <= 1 {
		return nil
	}
	byPeriod := make(map[int][]int)
	for i, it := range items {
		byPeriod[it.grade.Period] = append(byPeriod[it.grade.Period], i)
	}
	var dropped map[int]bool
	for _, idxs := range byPeriod {
		if len(idxs) <= 1 {
			continue
		}
		dropCnt := min(dropLowest, len(idxs)-1)
		slices.SortStableFunc(idxs, func(a, b int) int {
			ga, gb := items[a].grade, items[b].grade
			if c := cmp.Compare(ga.Value100, gb.Value100); c != 0 {
				return c
			}
			if c := cmp.Compare(items[b].w100, items[a].w100); c != 0 {
				return c
			}
			if c := ga.Date.Compare(gb.Date); c != 0 {
				return c
			}
			return cmp.Compare(ga.ID, gb.ID)
		})
		if dropped == nil {
			dropped = make(map[int]bool, dropCnt)
		}
		for i := range dropCnt {
			dropped[idxs[i]] = true
		}
	}
	return dropped
}

// computeSubjectWeightedTotals computes exact weighted totals for a subject's grades.
// DropLowest is applied per period; when SyllabusModeCategories is active, the rubric average is scaled
// to the real weight of categorized kept grades and any uncategorized kept grades are counted explicitly.
func computeSubjectWeightedTotals(items []gradeItem, subj Subject) subjectTotals {
	var res subjectTotals
	droppedIdx := selectDroppedIndicesPerPeriod(items, subj.DropLowest)
	if len(droppedIdx) > 0 {
		res.droppedIDs = make(map[int]bool, len(droppedIdx))
	}
	kept := make([]gradeItem, 0, len(items))
	for i, it := range items {
		if droppedIdx[i] {
			res.droppedCount++
			res.droppedIDs[it.grade.ID] = true
			continue
		}
		kept = append(kept, it)
	}

	if NormalizeSyllabusMode(subj.SyllabusMode) == SyllabusModeCategories && len(subj.CategoryWeights) > 0 {
		type catAcc struct {
			count int
			sum   int64
			w     int64
		}
		byCat := make(map[string]*catAcc)
		var realKeptW int64
		for _, it := range kept {
			cat := NormalizeGradeCategory(it.grade.Category)
			if cat == GradeCatNone {
				res.uncategorizedCount++
				continue
			}
			if cw, configured := subj.CategoryWeights[cat]; !configured || cw <= 0 {
				res.uncategorizedCount++
				continue
			}
			a, ok := byCat[cat]
			if !ok {
				a = &catAcc{}
				byCat[cat] = a
			}
			a.count++
			a.sum += int64(it.grade.Value100) * it.w100
			a.w += it.w100
			realKeptW += it.w100
		}
		if len(byCat) > 0 && realKeptW > 0 {
			var rubricSum, rubricWeight int64
			for _, cat := range AllGradeCategories {
				a, ok := byCat[cat]
				if !ok || a.w <= 0 {
					continue
				}
				cw100 := int64(math.Round(subj.CategoryWeights[cat] * 100))
				if cw100 <= 0 {
					continue
				}
				catAvg100 := (2*a.sum + a.w) / (2 * a.w)
				rubricSum += catAvg100 * cw100
				rubricWeight += cw100
				res.rubricCats = append(res.rubricCats, CategoryStat{
					Category:    cat,
					Count:       a.count,
					WeightedSum: a.sum,
					TotalWeight: a.w,
					Average:     float64(a.sum) / (float64(a.w) * 100.0),
				})
			}
			if rubricWeight > 0 {
				res.rubricApplied = true
				res.wTotal = realKeptW
				res.wSum = int64(math.Round((float64(rubricSum) / float64(rubricWeight)) * float64(realKeptW)))
				for _, it := range kept {
					if it.w100 > 100 {
						res.heavyW += it.w100
					}
				}
				return res
			}
		}
	}

	for _, it := range kept {
		res.wSum += int64(it.grade.Value100) * it.w100
		res.wTotal += it.w100
		if it.w100 > 100 {
			res.heavyW += it.w100
		}
	}
	return res
}

// DroppedGradeIDs returns the set of Grade.IDs currently excluded by each subject's per-period DropLowest rule.
func (d *Diary) DroppedGradeIDs(period int, includeDrafts bool) map[int]bool {
	year := d.ActiveYear()
	if period > 0 && d.IsPeriodFrozenForYear(year, period) {
		return nil
	}
	subjs := make(map[string]Subject)
	for _, s := range d.Subjects {
		if s.AcademicYear == year && s.DropLowest > 0 {
			subjs[s.Name] = s
		}
	}
	if len(subjs) == 0 {
		return nil
	}
	grouped := make(map[string][]gradeItem)
	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		if period == 0 && d.IsPeriodFrozenForYear(year, g.Period) {
			continue
		}
		if _, hasDrop := subjs[g.Subject]; hasDrop {
			grouped[g.Subject] = append(grouped[g.Subject], gradeItem{grade: g, w100: int64(WeightHundredths(g.Weight))})
		}
	}
	out := make(map[int]bool)
	for name, items := range grouped {
		tot := computeSubjectWeightedTotals(items, subjs[name])
		for id := range tot.droppedIDs {
			out[id] = true
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (d *Diary) EffectiveYearConfig(period int) YearConfig {
	yc := d.ActiveYearConfig()
	if period > 0 {
		if snap, ok := d.GetPeriodSnapshotForYear(yc.Year, period); ok {
			return snap.YearConfig(yc)
		}
	}
	return yc
}

func (d *Diary) YearSummaries(includeDrafts bool) []YearSummary {
	active := d.ActiveYear()
	op := d.OperationalYear()
	out := make([]YearSummary, 0, len(d.Years))

	for _, yc := range d.Years {
		wSum, wTotal := d.liveOverallWeightedTotalsForYear(yc.Year, 0, includeDrafts)
		var gCnt, rCnt, aCnt, snapCnt int
		for _, g := range d.Grades {
			if g.AcademicYear != yc.Year || (g.Draft && !includeDrafts) {
				continue
			}
			gCnt++
		}
		for _, r := range d.Remarks {
			if r.AcademicYear == yc.Year {
				rCnt++
			}
		}
		for _, a := range d.Attendance {
			if a.AcademicYear == yc.Year {
				aCnt++
			}
		}
		for _, s := range d.PeriodSnapshots {
			if s.AcademicYear == yc.Year {
				snapCnt++
			}
		}
		avg := 0.0
		tier := 0
		if wTotal > 0 {
			avg = float64(wSum) / (float64(wTotal) * 100.0)
			tier = ScaleTierFromWeighted(wSum, wTotal, yc)
		}
		out = append(out, YearSummary{
			Year:            yc.Year,
			GradingScale:    yc.GradingScale,
			PeriodMode:      yc.PeriodMode,
			Active:          yc.Year == active,
			Operational:     yc.Year == op,
			GradeCount:      gCnt,
			RemarkCount:     rCnt,
			AttendanceCount: aCnt,
			FrozenPeriods:   snapCnt,
			OverallAvg:      avg,
			OverallTier:     tier,
		})
	}
	return out
}

func (d *Diary) CategoryStats(period int, subject string, includeDrafts bool) []CategoryStat {
	type acc struct {
		count  int
		wSum   int64
		wTotal int64
	}
	year := d.ActiveYear()
	if period > 0 && d.IsPeriodFrozenForYear(year, period) {
		return nil
	}
	filterSubj := strings.TrimSpace(subject)
	grouped := make(map[string]*acc)
	var grandWeight int64

	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		if filterSubj != "" && !strings.EqualFold(g.Subject, filterSubj) {
			continue
		}
		cat := NormalizeGradeCategory(g.Category)
		if cat == GradeCatNone {
			continue
		}
		w100 := int64(WeightHundredths(g.Weight))
		grandWeight += w100
		a, ok := grouped[cat]
		if !ok {
			a = &acc{}
			grouped[cat] = a
		}
		a.count++
		a.wSum += int64(g.Value100) * w100
		a.wTotal += w100
	}

	if len(grouped) == 0 {
		return nil
	}

	out := make([]CategoryStat, 0, len(grouped))
	for _, cat := range AllGradeCategories {
		a, ok := grouped[cat]
		if !ok || a.wTotal <= 0 {
			continue
		}
		share := 0
		if grandWeight > 0 {
			share = int((a.wTotal * 100) / grandWeight)
		}
		out = append(out, CategoryStat{
			Category:       cat,
			Count:          a.count,
			WeightedSum:    a.wSum,
			TotalWeight:    a.wTotal,
			Average:        float64(a.wSum) / (float64(a.wTotal) * 100.0),
			WeightSharePct: share,
		})
	}
	return out
}

// ── Period Freezing, Buckets & Subject Statistics ────────────────────────────

func (d *Diary) FreezePeriod(period int, now time.Time) (PeriodSnapshot, bool) {
	return d.FreezePeriodForYear(d.ActiveYear(), period, now)
}

func (d *Diary) FreezePeriodForYear(year string, period int, now time.Time) (PeriodSnapshot, bool) {
	now = resolveNow(now)
	year = d.EnsureAcademicYear(year, now)
	yc := d.YearConfigFor(year)
	if period < 1 || period > yc.PeriodCount() {
		return PeriodSnapshot{}, false
	}

	stats := d.liveSubjectStatsForYear(year, period, "", false, now)
	if len(stats) == 0 {
		return PeriodSnapshot{}, false
	}

	subjects := make([]PeriodSnapshotSubject, 0, len(stats))
	for _, st := range stats {
		subjects = append(subjects, PeriodSnapshotSubject{
			Subject:        st.Subject,
			Count:          st.Count,
			WeightedSum:    st.WeightedSum,
			TotalWeight:    st.TotalWeight,
			Average:        st.Average,
			PeriodGrade100: st.PeriodGrade100,
		})
	}
	slices.SortFunc(subjects, func(a, b PeriodSnapshotSubject) int {
		return cmp.Compare(a.Subject, b.Subject)
	})

	sum10000, w100 := d.liveOverallWeightedTotalsForYear(year, period, false)
	avg := 0.0
	if w100 > 0 {
		avg = float64(sum10000) / (float64(w100) * 100.0)
	}

	snap := PeriodSnapshot{
		AcademicYear: year,
		Period:       period,
		GradingScale: yc.GradingScale,
		Thresholds:   yc.Thresholds,
		FrozenAt:     now,
		OverallAvg:   avg,
		Subjects:     subjects,
		Buckets:      d.liveGradeBucketsForYear(year, period, false, yc),
	}

	replaced := false
	for i := range d.PeriodSnapshots {
		if d.PeriodSnapshots[i].AcademicYear == year && d.PeriodSnapshots[i].Period == period {
			d.PeriodSnapshots[i] = snap
			replaced = true
			break
		}
	}
	if !replaced {
		d.PeriodSnapshots = append(d.PeriodSnapshots, snap)
		slices.SortFunc(d.PeriodSnapshots, func(a, b PeriodSnapshot) int {
			if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
				return c
			}
			return cmp.Compare(a.Period, b.Period)
		})
	}
	d.touch(now)
	return snap, true
}

func (d *Diary) liveOverallWeightedTotalsForYear(year string, period int, includeDrafts bool) (sum10000, weight100 int64) {
	subjs := make(map[string]Subject)
	hasCustom := false
	for _, s := range d.Subjects {
		if s.AcademicYear == year {
			subjs[s.Name] = s
			if s.DropLowest > 0 || (NormalizeSyllabusMode(s.SyllabusMode) == SyllabusModeCategories && len(s.CategoryWeights) > 0) {
				hasCustom = true
			}
		}
	}

	if !hasCustom {
		for _, g := range d.Grades {
			if g.AcademicYear != year || (g.Draft && !includeDrafts) {
				continue
			}
			if period > 0 && g.Period != period {
				continue
			}
			w100 := int64(WeightHundredths(g.Weight))
			sum10000 += int64(g.Value100) * w100
			weight100 += w100
		}
		return sum10000, weight100
	}

	grouped := make(map[string][]gradeItem)
	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		grouped[g.Subject] = append(grouped[g.Subject], gradeItem{grade: g, w100: int64(WeightHundredths(g.Weight))})
	}
	for name, items := range grouped {
		tot := computeSubjectWeightedTotals(items, subjs[name])
		sum10000 += tot.wSum
		weight100 += tot.wTotal
	}
	return sum10000, weight100
}

func (d *Diary) overallWeightedTotalsForYear(year string, period int, includeDrafts bool) (sum10000, weight100 int64) {
	if period > 0 {
		if snap, ok := d.GetPeriodSnapshotForYear(year, period); ok {
			for _, sub := range snap.Subjects {
				sum10000 += sub.WeightedSum
				weight100 += sub.TotalWeight
			}
			return sum10000, weight100
		}
	}
	return d.liveOverallWeightedTotalsForYear(year, period, includeDrafts)
}

func (d *Diary) OverallWeightedTotals(period int, includeDrafts bool) (sum10000, weight100 int64) {
	return d.overallWeightedTotalsForYear(d.ActiveYear(), period, includeDrafts)
}

func (d *Diary) OverallAverage(period int, includeDrafts bool) float64 {
	sum10000, weight100 := d.OverallWeightedTotals(period, includeDrafts)
	if weight100 == 0 {
		return 0
	}
	return float64(sum10000) / (float64(weight100) * 100.0)
}

func (d *Diary) LiveOverallAverage(period int, includeDrafts bool) float64 {
	sum10000, weight100 := d.liveOverallWeightedTotalsForYear(d.ActiveYear(), period, includeDrafts)
	if weight100 == 0 {
		return 0
	}
	return float64(sum10000) / (float64(weight100) * 100.0)
}

func (d *Diary) liveGradeBucketsForYear(year string, period int, includeDrafts bool, yc YearConfig) []GradeBucket {
	spec := yc.ScaleSpec()

	switch spec.ID {
	case Scale5:
		var counts [6]int
		for _, g := range d.Grades {
			if g.AcademicYear != year || (g.Draft && !includeDrafts) {
				continue
			}
			if period > 0 && g.Period != period {
				continue
			}
			rounded := (g.Value100 + 50) / 100
			clamped := max(1, min(5, rounded))
			counts[clamped]++
		}
		minVal := 2
		if counts[1] > 0 {
			minVal = 1
		}
		buckets := make([]GradeBucket, 0, 5)
		for v := 5; v >= minVal; v-- {
			buckets = append(buckets, GradeBucket{
				Label: FormatGradeValue(v*100, Scale5),
				Tier:  ScaleTierForValue(v*100, yc),
				Count: counts[v],
			})
		}
		return buckets

	case ScaleGPA4:
		var counts [5]int
		for _, g := range d.Grades {
			if g.AcademicYear != year || (g.Draft && !includeDrafts) {
				continue
			}
			if period > 0 && g.Period != period {
				continue
			}
			rounded := (g.Value100 + 50) / 100
			clamped := max(0, min(4, rounded))
			counts[clamped]++
		}
		buckets := make([]GradeBucket, 0, 5)
		for v := 4; v >= 0; v-- {
			if v == 0 && counts[0] == 0 {
				continue
			}
			buckets = append(buckets, GradeBucket{
				Label: FormatGradeValue(v*100, ScaleGPA4),
				Tier:  ScaleTierForValue(v*100, yc),
				Count: counts[v],
			})
		}
		return buckets

	default:
		var tiers [4]int
		for _, g := range d.Grades {
			if g.AcademicYear != year || (g.Draft && !includeDrafts) {
				continue
			}
			if period > 0 && g.Period != period {
				continue
			}
			tiers[ScaleTierForValue(g.Value100, yc)]++
		}
		return tierBucketsFromCounts(tiers, yc)
	}
}

func tierBucketsFromCounts(tiers [4]int, yc YearConfig) []GradeBucket {
	spec := yc.ScaleSpec()
	t := yc.Thresholds
	fmtBound := func(v float64) string {
		if spec.ID == Scale100 {
			return fmt.Sprintf("%.0f%%", v)
		}
		return fmt.Sprintf("%.1f", v)
	}
	return []GradeBucket{
		{Label: ">=" + fmtBound(t[2]), Tier: 3, Count: tiers[3]},
		{Label: ">=" + fmtBound(t[1]), Tier: 2, Count: tiers[2]},
		{Label: ">=" + fmtBound(t[0]), Tier: 1, Count: tiers[1]},
		{Label: "<" + fmtBound(t[0]), Tier: 0, Count: tiers[0]},
	}
}

func fallbackSnapshotBuckets(snap PeriodSnapshot, snapYC YearConfig) []GradeBucket {
	spec := snapYC.ScaleSpec()
	switch spec.ID {
	case Scale5:
		var counts [6]int
		for _, sub := range snap.Subjects {
			clamped := max(1, min(5, (sub.PeriodGrade100+50)/100))
			counts[clamped] += max(0, sub.Count)
		}
		minVal := 2
		if counts[1] > 0 {
			minVal = 1
		}
		buckets := make([]GradeBucket, 0, 5)
		for v := 5; v >= minVal; v-- {
			buckets = append(buckets, GradeBucket{
				Label: FormatGradeValue(v*100, Scale5),
				Tier:  ScaleTierForValue(v*100, snapYC),
				Count: counts[v],
			})
		}
		return buckets
	case ScaleGPA4:
		var counts [5]int
		for _, sub := range snap.Subjects {
			clamped := max(0, min(4, (sub.PeriodGrade100+50)/100))
			counts[clamped] += max(0, sub.Count)
		}
		buckets := make([]GradeBucket, 0, 5)
		for v := 4; v >= 0; v-- {
			if v == 0 && counts[0] == 0 {
				continue
			}
			buckets = append(buckets, GradeBucket{
				Label: FormatGradeValue(v*100, ScaleGPA4),
				Tier:  ScaleTierForValue(v*100, snapYC),
				Count: counts[v],
			})
		}
		return buckets
	default:
		var tiers [4]int
		for _, sub := range snap.Subjects {
			tier := ScaleTierForValue(sub.PeriodGrade100, snapYC)
			if sub.TotalWeight > 0 {
				tier = ScaleTierFromWeighted(sub.WeightedSum, sub.TotalWeight, snapYC)
			}
			tiers[tier] += max(0, sub.Count)
		}
		return tierBucketsFromCounts(tiers, snapYC)
	}
}

func (d *Diary) GradeBuckets(period int, includeDrafts bool) []GradeBucket {
	year := d.ActiveYear()
	yc := d.EffectiveYearConfig(period)
	if period > 0 {
		if snap, ok := d.GetPeriodSnapshotForYear(year, period); ok {
			if len(snap.Buckets) > 0 {
				return slices.Clone(snap.Buckets)
			}
			return fallbackSnapshotBuckets(snap, yc)
		}
	}
	return d.liveGradeBucketsForYear(year, period, includeDrafts, yc)
}

func (d *Diary) SubjectStats(period int, query string, includeDrafts bool, now time.Time) []SubjectStat {
	return d.subjectStatsForYear(d.ActiveYear(), period, query, includeDrafts, now)
}

func (d *Diary) LiveSubjectStats(period int, query string, includeDrafts bool, now time.Time) []SubjectStat {
	return d.liveSubjectStatsForYear(d.ActiveYear(), period, query, includeDrafts, now)
}

func (d *Diary) subjectStatsForYear(year string, period int, query string, includeDrafts bool, now time.Time) []SubjectStat {
	if period > 0 {
		if snap, ok := d.GetPeriodSnapshotForYear(year, period); ok {
			return d.snapshotSubjectStats(snap, query)
		}
	}
	return d.liveSubjectStatsForYear(year, period, query, includeDrafts, now)
}

func (d *Diary) snapshotSubjectStats(snap PeriodSnapshot, query string) []SubjectStat {
	baseYC := d.YearConfigFor(snap.AcademicYear)
	snapYC := snap.YearConfig(baseYC)
	spec := snapYC.ScaleSpec()
	q := strings.ToLower(strings.TrimSpace(query))

	subjByName := make(map[string]Subject)
	for _, s := range d.Subjects {
		if s.AcademicYear == snap.AcademicYear {
			subjByName[s.Name] = s
		}
	}

	stats := make([]SubjectStat, 0, len(snap.Subjects))
	for _, sub := range snap.Subjects {
		if q != "" && !strings.Contains(strings.ToLower(sub.Subject), q) {
			continue
		}
		avg := sub.Average
		if sub.TotalWeight > 0 {
			avg = float64(sub.WeightedSum) / (float64(sub.TotalWeight) * 100.0)
		}
		avgW := 0.0
		if sub.Count > 0 {
			avgW = (float64(sub.TotalWeight) / 100.0) / float64(sub.Count)
		}
		tier := ScaleTierForValue(sub.PeriodGrade100, snapYC)
		if sub.TotalWeight > 0 {
			tier = ScaleTierFromWeighted(sub.WeightedSum, sub.TotalWeight, snapYC)
		}

		personalGoal100 := 0
		credits := 0.0
		subjID := 0
		if meta, ok := subjByName[sub.Subject]; ok {
			subjID = meta.ID
			if meta.TargetGrade100 >= spec.MinGoal100 && meta.TargetGrade100 <= spec.Max100 {
				personalGoal100 = meta.TargetGrade100
			}
			credits = NormalizeCredits(meta.Credits)
		}
		goalMet, goalNeedTop := evaluateGoal(sub.WeightedSum, sub.TotalWeight, sub.PeriodGrade100, personalGoal100, snapYC)

		stats = append(stats, SubjectStat{
			SubjectID:       subjID,
			Subject:         sub.Subject,
			Count:           sub.Count,
			WeightedSum:     sub.WeightedSum,
			TotalWeight:     sub.TotalWeight,
			Average:         avg,
			AvgWeight:       avgW,
			PeriodGrade100:  sub.PeriodGrade100,
			Tier:            tier,
			PersonalGoal100: personalGoal100,
			Credits:         credits,
			GoalMet:         goalMet,
			GoalNeedTop:     goalNeedTop,
			Targets:         buildTargets(sub.WeightedSum, sub.TotalWeight, snapYC),
			Frozen:          true,
		})
	}
	slices.SortFunc(stats, func(a, b SubjectStat) int {
		return cmp.Compare(a.Subject, b.Subject)
	})
	return stats
}

func (d *Diary) liveSubjectStatsForYear(year string, period int, query string, includeDrafts bool, now time.Time) []SubjectStat {
	now = resolveNow(now)

	type acc struct {
		count, min100, max100 int
		rawWeightTotal        int64
		items                 []gradeItem
	}
	yc := d.YearConfigFor(year)
	spec := yc.ScaleSpec()
	q := strings.ToLower(strings.TrimSpace(query))
	grouped := make(map[string]*acc)
	cutoff30 := now.AddDate(0, 0, -30)

	subjByName := make(map[string]Subject)
	for _, s := range d.Subjects {
		if s.AcademicYear == year {
			subjByName[s.Name] = s
		}
	}

	for _, g := range d.Grades {
		if g.AcademicYear != year || (g.Draft && !includeDrafts) {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(g.Subject), q) {
			continue
		}
		w100 := int64(WeightHundredths(g.Weight))
		a, ok := grouped[g.Subject]
		if !ok {
			a = &acc{min100: g.Value100, max100: g.Value100}
			grouped[g.Subject] = a
		}
		a.rawWeightTotal += w100
		a.count++
		if g.Value100 < a.min100 {
			a.min100 = g.Value100
		}
		if g.Value100 > a.max100 {
			a.max100 = g.Value100
		}
		a.items = append(a.items, gradeItem{grade: g, w100: w100})
	}

	stats := make([]SubjectStat, 0, len(grouped))
	for subjName, a := range grouped {
		slices.SortFunc(a.items, func(x, y gradeItem) int {
			if c := x.grade.Date.Compare(y.grade.Date); c != 0 {
				return c
			}
			return cmp.Compare(x.grade.ID, y.grade.ID)
		})
		start := max(0, len(a.items)-8)
		trend := make([]int, 0, len(a.items)-start)
		for _, it := range a.items[start:] {
			trend = append(trend, it.grade.Value100)
		}

		meta := subjByName[subjName]
		personalGoal100 := 0
		if meta.TargetGrade100 >= spec.MinGoal100 && meta.TargetGrade100 <= spec.Max100 {
			personalGoal100 = meta.TargetGrade100
		}
		credits := NormalizeCredits(meta.Credits)

		tot := computeSubjectWeightedTotals(a.items, meta)
		avg := 0.0
		if tot.wTotal > 0 {
			avg = float64(tot.wSum) / (float64(tot.wTotal) * 100.0)
		}
		heavyPct := 0
		if a.rawWeightTotal > 0 {
			heavyPct = int((tot.heavyW * 100) / a.rawWeightTotal)
		}

		var recSum, recW, priorSum, priorW int64
		for _, it := range a.items {
			if tot.droppedIDs[it.grade.ID] {
				continue
			}
			if !it.grade.Date.Before(cutoff30) {
				recSum += int64(it.grade.Value100) * it.w100
				recW += it.w100
			} else {
				priorSum += int64(it.grade.Value100) * it.w100
				priorW += it.w100
			}
		}

		var hasDrift bool
		var recentAvg, priorAvg, drift30d float64
		if recW > 0 {
			recentAvg = float64(recSum) / (float64(recW) * 100.0)
		}
		if priorW > 0 {
			priorAvg = float64(priorSum) / (float64(priorW) * 100.0)
		}
		if recW > 0 && priorW > 0 {
			hasDrift = true
			drift30d = recentAvg - priorAvg
		}

		var anomalies []GradeAnomaly
		if a.count-tot.droppedCount >= 3 {
			var rawKeptSum, rawKeptW int64
			for _, it := range a.items {
				if tot.droppedIDs[it.grade.ID] {
					continue
				}
				rawKeptSum += int64(it.grade.Value100) * it.w100
				rawKeptW += it.w100
			}
			baseAvg := 0.0
			if rawKeptW > 0 {
				baseAvg = float64(rawKeptSum) / (float64(rawKeptW) * 100.0)
			}
			for _, it := range a.items {
				if tot.droppedIDs[it.grade.ID] {
					continue
				}
				remW := rawKeptW - it.w100
				if remW <= 0 {
					continue
				}
				leaveOutAvg := float64(rawKeptSum-int64(it.grade.Value100)*it.w100) / (float64(remW) * 100.0)
				diffFromRest := float64(it.grade.Value100)/100.0 - leaveOutAvg
				impact := baseAvg - leaveOutAvg
				if diffFromRest <= spec.AnomalyDiff || impact <= spec.AnomalyImpact {
					anomalies = append(anomalies, GradeAnomaly{
						GradeID:     it.grade.ID,
						Value100:    it.grade.Value100,
						Weight:      NormalizeWeight(it.grade.Weight),
						Date:        it.grade.Date.Format("2006-01-02"),
						Comment:     it.grade.Comment,
						Impact:      impact,
						LeaveOutAvg: leaveOutAvg,
					})
				}
			}
			slices.SortFunc(anomalies, func(x, y GradeAnomaly) int {
				return cmp.Compare(x.Impact, y.Impact)
			})
		}

		pGrade100 := PeriodGrade(tot.wSum, tot.wTotal, yc)
		goalMet, goalNeedTop := evaluateGoal(tot.wSum, tot.wTotal, pGrade100, personalGoal100, yc)

		var cwCopy map[string]float64
		if NormalizeSyllabusMode(meta.SyllabusMode) == SyllabusModeCategories && len(meta.CategoryWeights) > 0 {
			cwCopy = maps.Clone(meta.CategoryWeights)
		}

		stats = append(stats, SubjectStat{
			SubjectID:          meta.ID,
			Subject:            subjName,
			Count:              a.count,
			DroppedCount:       tot.droppedCount,
			UncategorizedCount: tot.uncategorizedCount,
			SyllabusMode:       NormalizeSyllabusMode(meta.SyllabusMode),
			RubricApplied:      tot.rubricApplied,
			CategoryWeights:    cwCopy,
			RubricCats:         tot.rubricCats,
			WeightedSum:        tot.wSum,
			TotalWeight:        tot.wTotal,
			Average:            avg,
			AvgWeight:          (float64(a.rawWeightTotal) / 100.0) / float64(a.count),
			HeavyWeightPct:     heavyPct,
			PeriodGrade100:     pGrade100,
			Tier:               ScaleTierFromWeighted(tot.wSum, tot.wTotal, yc),
			PersonalGoal100:    personalGoal100,
			Credits:            credits,
			GoalMet:            goalMet,
			GoalNeedTop:        goalNeedTop,
			Min100:             a.min100,
			Max100:             a.max100,
			Trend100:           trend,
			Targets:            buildTargets(tot.wSum, tot.wTotal, yc),
			HasDrift:           hasDrift,
			Recent30dAvg:       recentAvg,
			PriorAvg:           priorAvg,
			Drift30d:           drift30d,
			Anomalies:          anomalies,
		})
	}

	slices.SortFunc(stats, func(a, b SubjectStat) int {
		return cmp.Compare(a.Subject, b.Subject)
	})
	return stats
}
