package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	FinalKindPeriod = "period" // Quarter / Trimester / Semester final grade
	FinalKindYear   = "year"   // Annual final grade
	FinalKindExam   = "exam"   // Exam attestation grade
	FinalKindFinal  = "final"  // Overall final grade (diploma/certificate)
)

// FinalGrade stores an official final/attestation grade separately from regular grades
// so it NEVER distorts current weighted averages, GPA, or What-If calculations.
type FinalGrade struct {
	ID           int       `json:"id"`
	SyncUID      string    `json:"sync_uid,omitempty"`
	AcademicYear string    `json:"academic_year"`
	SubjectID    int       `json:"subject_id,omitzero"`
	Subject      string    `json:"subject"`
	Kind         string    `json:"kind"`              // period | year | exam | final
	Period       int       `json:"period"`            // 1..PeriodCount for kind=period, 0 otherwise
	Value100     int       `json:"value_100"`         // 0 if non-numeric (use RawValue)
	RawValue     string    `json:"raw_value"`         // e.g. "5", "4", "зач", "осв"
	Source       string    `json:"source,omitempty"`  // manual | sync
	Comment      string    `json:"comment,omitempty"` // optional portal label (e.g. "1 полугодие")
	UpdatedAt    time.Time `json:"updated_at,omitzero"`
}

// GradeBreakdownItem describes one grade's exact contribution to a subject weighted average.
type GradeBreakdownItem struct {
	ID         int     `json:"id"`
	Date       string  `json:"date"`
	Value100   int     `json:"value_100"`
	Weight     float64 `json:"weight"`
	Weight100  int     `json:"weight_100"`
	Product    int64   `json:"product"` // Value100 * Weight100
	Category   string  `json:"category,omitempty"`
	Comment    string  `json:"comment,omitempty"`
	Period     int     `json:"period"`
	Dropped    bool    `json:"dropped,omitzero"`
	Draft      bool    `json:"draft,omitzero"`
	IncludedIn bool    `json:"included"`
}

// SubjectBreakdown exposes the exact numerator, denominator, and formula for 1:1 portal reconciliation.
type SubjectBreakdown struct {
	Subject       string               `json:"subject"`
	Period        int                  `json:"period"`
	PeriodMode    string               `json:"period_mode"`
	SyllabusMode  string               `json:"syllabus_mode"`
	DropLowest    int                  `json:"drop_lowest,omitzero"`
	Items         []GradeBreakdownItem `json:"items"`
	WeightedSum   int64                `json:"weighted_sum"`
	TotalWeight   int64                `json:"total_weight"`
	Average       float64              `json:"average"`
	Formula       string               `json:"formula"`
	FinalGrades   []FinalGrade         `json:"final_grades,omitempty"`
	RemarksCount  int                  `json:"remarks_count"`
	IncludedCount int                  `json:"included_count"`
}

// BorderlineItem highlights a subject close to a rounding threshold (e.g. 4.40..4.49 or 3.40..3.49).
type BorderlineItem struct {
	Subject     string  `json:"subject"`
	Period      int     `json:"period"`
	Average     float64 `json:"average"`
	Threshold   float64 `json:"threshold"`
	TargetGrade int     `json:"target_grade_100"`
	Gap         float64 `json:"gap"`
	NeededMarks int     `json:"needed_marks"`
	NeededMarkV int     `json:"needed_mark_100"`
	Direction   string  `json:"direction"` // "below" (push up) | "above" (protect)
	GradesCount int     `json:"grades_count"`
}

// NormalizeFinalKind validates final grade kind.
func NormalizeFinalKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case FinalKindYear, "annual", "год", "годовая":
		return FinalKindYear
	case FinalKindExam, "экз", "экзамен":
		return FinalKindExam
	case FinalKindFinal, "итог", "итоговая":
		return FinalKindFinal
	default:
		return FinalKindPeriod
	}
}

// ComputeSubjectBreakdown returns a transparent 1:1 calculation breakdown for subject.
// Remarks, attendance, and final grades are strictly excluded from WeightedSum and TotalWeight.
func (d *Diary) ComputeSubjectBreakdown(subject string, period int, includeDrafts bool) SubjectBreakdown {
	year := d.ActiveYear()
	yc := d.EffectiveYearConfig(period)
	sub := strings.TrimSpace(subject)
	droppedSet := d.DroppedGradeIDs(period, includeDrafts)

	var (
		items       []GradeBreakdownItem
		weightedSum int64
		totalWeight int64
		includedCnt int
	)

	for _, g := range d.Grades {
		if g.AcademicYear != year || !strings.EqualFold(g.Subject, sub) {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		if g.Draft && !includeDrafts {
			continue
		}
		if g.Value100 <= 0 {
			continue
		}
		w100 := WeightHundredths(g.Weight)
		dropped := droppedSet[g.ID]
		included := !dropped
		prod := int64(g.Value100) * int64(w100)
		if included {
			weightedSum += prod
			totalWeight += int64(w100)
			includedCnt++
		}
		items = append(items, GradeBreakdownItem{
			ID:         g.ID,
			Date:       g.Date.Format("2006-01-02"),
			Value100:   g.Value100,
			Weight:     NormalizeWeight(g.Weight),
			Weight100:  w100,
			Product:    prod,
			Category:   g.Category,
			Comment:    g.Comment,
			Period:     g.Period,
			Dropped:    dropped,
			Draft:      g.Draft,
			IncludedIn: included,
		})
	}

	slices.SortFunc(items, func(a, b GradeBreakdownItem) int {
		if a.Date != b.Date {
			if a.Date > b.Date {
				return -1
			}
			return 1
		}
		return b.ID - a.ID
	})

	avg := 0.0
	formula := "0 / 0 = —"
	if totalWeight > 0 {
		avg = float64(weightedSum) / (float64(totalWeight) * 100.0)
		formula = fmt.Sprintf("%.2f / %.2f = %.2f", float64(weightedSum)/10000.0, float64(totalWeight)/100.0, avg)
	}

	remarksCnt := 0
	for _, rm := range d.Remarks {
		if rm.AcademicYear == year && strings.EqualFold(rm.Subject, sub) && (period == 0 || rm.Period == period) {
			remarksCnt++
		}
	}

	var subMeta *Subject
	for i := range d.Subjects {
		if d.Subjects[i].AcademicYear == year && strings.EqualFold(d.Subjects[i].Name, sub) {
			subMeta = &d.Subjects[i]
			break
		}
	}
	mode := SyllabusModePoints
	dropLowest := 0
	if subMeta != nil {
		mode = NormalizeSyllabusMode(subMeta.SyllabusMode)
		dropLowest = subMeta.DropLowest
	}

	return SubjectBreakdown{
		Subject:       sub,
		Period:        period,
		PeriodMode:    yc.PeriodMode,
		SyllabusMode:  mode,
		DropLowest:    dropLowest,
		Items:         items,
		WeightedSum:   weightedSum,
		TotalWeight:   totalWeight,
		Average:       avg,
		Formula:       formula,
		RemarksCount:  remarksCnt,
		IncludedCount: includedCnt,
	}
}

// ComputeBorderlineRadar finds subjects within 0.15 below a rounding threshold (push-up opportunities)
// or within 0.08 above a threshold (fragile lead to protect).
func (d *Diary) ComputeBorderlineRadar(period int, includeDrafts bool) []BorderlineItem {
	year := d.ActiveYear()
	yc := d.EffectiveYearConfig(period)
	spec := yc.ScaleSpec()

	subjects := d.UniqueSubjects()
	var out []BorderlineItem
	for _, sub := range subjects {
		br := d.ComputeSubjectBreakdown(sub, period, includeDrafts)
		if br.TotalWeight <= 0 || br.IncludedCount == 0 {
			continue
		}
		for tier := 3; tier >= 1; tier-- {
			thr := yc.Thresholds[tier-1]
			thr100 := yc.ThresholdHundredths(tier)
			target100 := spec.TargetMarks100[tier-1]
			diff := br.Average - thr
			if diff >= -0.15 && diff < 0 {
				need := GradesNeededFor(br.WeightedSum, br.TotalWeight, thr100, spec.Max100, 100)
				out = append(out, BorderlineItem{
					Subject:     sub,
					Period:      period,
					Average:     br.Average,
					Threshold:   thr,
					TargetGrade: target100,
					Gap:         -diff,
					NeededMarks: need,
					NeededMarkV: spec.Max100,
					Direction:   "below",
					GradesCount: br.IncludedCount,
				})
				break
			}
			if diff >= 0 && diff <= 0.08 {
				out = append(out, BorderlineItem{
					Subject:     sub,
					Period:      period,
					Average:     br.Average,
					Threshold:   thr,
					TargetGrade: target100,
					Gap:         diff,
					NeededMarks: 0,
					NeededMarkV: spec.Max100,
					Direction:   "above",
					GradesCount: br.IncludedCount,
				})
				break
			}
		}
	}
	slices.SortFunc(out, func(a, b BorderlineItem) int {
		if a.Direction != b.Direction {
			if a.Direction == "below" {
				return -1
			}
			return 1
		}
		if a.Gap < b.Gap {
			return -1
		}
		if a.Gap > b.Gap {
			return 1
		}
		return strings.Compare(a.Subject, b.Subject)
	})
	_ = year
	return out
}

// UpsertFinalGrade adds or updates an official final/attestation grade isolated from current averages.
func (d *Diary) UpsertFinalGrade(in FinalGrade, now time.Time) int {
	now = resolveNow(now)
	year := strings.TrimSpace(in.AcademicYear)
	if year == "" {
		year = d.ActiveYear()
	}
	year = d.EnsureAcademicYear(year, now)
	sub := d.EnsureSubject(year, strings.TrimSpace(in.Subject), now)
	kind := NormalizeFinalKind(in.Kind)
	period := in.Period
	if kind != FinalKindPeriod {
		period = 0
	} else {
		maxP := d.YearConfigFor(year).PeriodCount()
		if period < 1 {
			period = 1
		} else if maxP > 0 && period > maxP {
			period = maxP
		}
	}
	rawVal := strings.TrimSpace(in.RawValue)
	if rawVal == "" && in.Value100 > 0 {
		rawVal = FormatGradeValue(in.Value100, d.YearConfigFor(year).GradingScale)
	}
	source := strings.TrimSpace(in.Source)
	if source == "" {
		source = "manual"
	}

	for i := range d.FinalGrades {
		fg := &d.FinalGrades[i]
		if fg.AcademicYear == year && strings.EqualFold(fg.Subject, sub.Name) && fg.Kind == kind && fg.Period == period {
			fg.SubjectID = sub.ID
			fg.Value100 = in.Value100
			fg.RawValue = rawVal
			fg.Source = source
			fg.Comment = strings.TrimSpace(in.Comment)
			fg.UpdatedAt = now
			d.touch(now)
			return fg.ID
		}
	}

	id := nextIDFrom(&d.ids.finalGrade, d.FinalGrades, func(f FinalGrade) int { return f.ID })
	d.FinalGrades = append(d.FinalGrades, FinalGrade{
		ID:           id,
		AcademicYear: year,
		SubjectID:    sub.ID,
		Subject:      sub.Name,
		Kind:         kind,
		Period:       period,
		Value100:     in.Value100,
		RawValue:     rawVal,
		Source:       source,
		Comment:      strings.TrimSpace(in.Comment),
		UpdatedAt:    now,
	})
	d.touch(now)
	return id
}

// DeleteFinalGradeByID deletes a final grade record by ID inside the active academic year.
func (d *Diary) DeleteFinalGradeByID(id int, now time.Time) bool {
	year := d.ActiveYear()
	for i := range d.FinalGrades {
		if d.FinalGrades[i].ID == id && d.FinalGrades[i].AcademicYear == year {
			uid := d.FinalGrades[i].SyncUID
			d.FinalGrades = slices.Delete(d.FinalGrades, i, i+1)
			d.RecordTombstoneUID("final_grade", id, uid, now)
			d.touch(now)
			return true
		}
	}
	return false
}

// FinalGradesForYear returns all final/attestation grades scoped to year.
func (d *Diary) FinalGradesForYear(year string) []FinalGrade {
	if strings.TrimSpace(year) == "" {
		year = d.ActiveYear()
	}
	var out []FinalGrade
	for _, fg := range d.FinalGrades {
		if fg.AcademicYear == year {
			out = append(out, fg)
		}
	}
	return out
}

// PeriodDisplayName returns the portal-provided period label if available, or a localized fallback.
func (d *Diary) PeriodDisplayName(year string, period int, lang string) string {
	if strings.TrimSpace(year) == "" {
		year = d.ActiveYear()
	}
	for _, pr := range d.PeriodRanges {
		if pr.AcademicYear == year && pr.Period == period && strings.TrimSpace(pr.Name) != "" {
			return strings.TrimSpace(pr.Name)
		}
	}
	yc := d.YearConfigFor(year)
	ru := strings.EqualFold(lang, "ru")
	switch NormalizePeriodMode(yc.PeriodMode) {
	case PeriodModeSemesters:
		if ru {
			return fmt.Sprintf("%d полугодие", period)
		}
		return fmt.Sprintf("Semester %d", period)
	case PeriodModeTrimesters:
		if ru {
			return fmt.Sprintf("%d триместр", period)
		}
		return fmt.Sprintf("Trimester %d", period)
	default:
		if ru {
			return fmt.Sprintf("%d четверть", period)
		}
		return fmt.Sprintf("Quarter %d", period)
	}
}
