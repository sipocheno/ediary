package domain

import (
	"cmp"
	"slices"
	"strings"
)

// AttestatSubjectRow holds the final certificate mark breakdown for one subject.
type AttestatSubjectRow struct {
	Subject       string `json:"subject"`
	Components    []int  `json:"components,omitempty"` // individual integer marks used (2..5)
	PeriodMarks   []int  `json:"period_marks,omitempty"`
	YearMark      int    `json:"year_mark,omitzero"`
	ExamMark      int    `json:"exam_mark,omitzero"`
	RawMean100    int    `json:"raw_mean_100,omitzero"` // exact mean in hundredths
	FinalMark     int    `json:"final_mark,omitzero"`   // rounded Russian certificate mark (2..5)
	Source        string `json:"source"`                // final_grades | current_avg | what_if | missing
	IsOverridden  bool   `json:"is_overridden,omitzero"`
	AtRiskForFive bool   `json:"at_risk_for_five,omitzero"`
}

// AttestatReport summarizes the Russian 9th or 11th grade certificate & medal eligibility.
type AttestatReport struct {
	GradeLevel       int                  `json:"grade_level"` // 9 or 11
	Subjects         []AttestatSubjectRow `json:"subjects"`
	Average          float64              `json:"average"`
	Average100       int                  `json:"average_100"`
	FivesCount       int                  `json:"fives_count"`
	FoursCount       int                  `json:"fours_count"`
	ThreesOrLowCount int                  `json:"threes_or_low_count"`
	MissingCount     int                  `json:"missing_count"`
	GoldEligible     bool                 `json:"gold_eligible"`
	SilverEligible   bool                 `json:"silver_eligible"`
	NeededForGold    int                  `json:"needed_for_gold"`
	NeededForSilver  int                  `json:"needed_for_silver"`
	AtRiskSubjects   []string             `json:"at_risk_subjects,omitempty"`
	MissingSubjects  []string             `json:"missing_subjects,omitempty"`
}

// mathRoundMean100 computes mathematical rounding (half up) from integer hundredths to 2..5.
// Example: 450 -> 5, 449 -> 4, 350 -> 4.
func mathRoundMean100(mean100 int) int {
	if mean100 <= 0 {
		return 0
	}
	r := (mean100 + 50) / 100
	if r < 2 {
		return 2
	}
	if r > 5 {
		return 5
	}
	return r
}

func exactMean100(vals []int) int {
	if len(vals) == 0 {
		return 0
	}
	sum := 0
	for _, v := range vals {
		sum += v * 100
	}
	// Nearest integer hundredth (half up).
	return (sum + len(vals)/2) / len(vals)
}

// ComputeAttestat calculates the Russian school certificate (attestat) average and medal eligibility
// for gradeLevel 9 (OGE + year marks) or 11 (half-year & annual marks across 10th and 11th grade).
// Optional overrides map subject names (case-insensitive) to simulated final marks (2..5).
func ComputeAttestat(d *Diary, gradeLevel int, overrides map[string]int) AttestatReport {
	if gradeLevel != 9 {
		gradeLevel = 11
	}
	rep := AttestatReport{GradeLevel: gradeLevel}
	if d == nil {
		return rep
	}

	normOverrides := make(map[string]int, len(overrides))
	for k, v := range overrides {
		if v >= 2 && v <= 5 {
			normOverrides[strings.ToLower(strings.TrimSpace(k))] = v
		}
	}

	// Collect subjects from active year and any year that has final grades.
	subSet := map[string]string{} // lower -> display name
	activeYear := d.ActiveYear()
	for _, s := range d.SubjectsForYear(activeYear) {
		key := strings.ToLower(strings.TrimSpace(s.Name))
		if key != "" {
			subSet[key] = s.Name
		}
	}
	for _, fg := range d.FinalGrades {
		key := strings.ToLower(strings.TrimSpace(fg.Subject))
		if key != "" {
			if _, ok := subSet[key]; !ok {
				subSet[key] = fg.Subject
			}
		}
	}
	for _, g := range d.Grades {
		if g.AcademicYear != activeYear || g.Draft {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(g.Subject))
		if key != "" {
			if _, ok := subSet[key]; !ok {
				subSet[key] = g.Subject
			}
		}
	}

	// Sort distinct academic years descending so we pick the latest 1 (grade 9) or 2 (grade 11).
	yearSet := map[string]bool{}
	for _, fg := range d.FinalGrades {
		if fg.AcademicYear != "" {
			yearSet[fg.AcademicYear] = true
		}
	}
	if activeYear != "" {
		yearSet[activeYear] = true
	}
	years := make([]string, 0, len(yearSet))
	for y := range yearSet {
		years = append(years, y)
	}
	slices.Sort(years)
	relevantYears := map[string]bool{}
	if gradeLevel == 11 && len(years) >= 2 {
		relevantYears[years[len(years)-1]] = true
		relevantYears[years[len(years)-2]] = true
	} else if len(years) >= 1 {
		relevantYears[years[len(years)-1]] = true
	}

	sumFinal100 := 0
	countFinal := 0
	for key, displayName := range subSet {
		row := AttestatSubjectRow{Subject: displayName, Source: "missing"}
		var comps []int

		for _, fg := range d.FinalGrades {
			if strings.ToLower(strings.TrimSpace(fg.Subject)) != key {
				continue
			}
			if !relevantYears[fg.AcademicYear] && fg.AcademicYear != "" {
				continue
			}
			m := mathRoundMean100(fg.Value100)
			if m == 0 {
				continue
			}
			switch fg.Kind {
			case FinalKindPeriod:
				row.PeriodMarks = append(row.PeriodMarks, m)
				if gradeLevel == 11 {
					comps = append(comps, m)
				}
			case FinalKindYear:
				row.YearMark = m
				comps = append(comps, m)
			case FinalKindExam:
				row.ExamMark = m
				if gradeLevel == 9 {
					comps = append(comps, m)
				}
			case FinalKindFinal:
				if gradeLevel == 9 {
					row.FinalMark = m
					row.RawMean100 = m * 100
					row.Source = "final_grades"
				}
			}
		}

		// Grade 9: if exam mark exists with annual mark, final = round((year + exam)/2) (half up).
		// Grade 11: arithmetic mean of all half-year & annual marks across 10th and 11th grade (half up).
		if row.FinalMark == 0 && len(comps) > 0 {
			row.Components = comps
			row.RawMean100 = exactMean100(comps)
			row.FinalMark = mathRoundMean100(row.RawMean100)
			row.Source = "final_grades"
		}

		// Fallback to active year's current weighted average if no official final grade yet.
		if row.FinalMark == 0 {
			br := d.ComputeSubjectBreakdown(displayName, 0, false)
			if br.Average > 0 {
				m100 := int(br.Average*100 + 0.5)
				row.RawMean100 = m100
				row.FinalMark = mathRoundMean100(m100)
				row.Source = "current_avg"
			}
		}

		// What-if override takes top precedence for modeling.
		if ov, ok := normOverrides[key]; ok {
			row.FinalMark = ov
			row.RawMean100 = ov * 100
			row.Source = "what_if"
			row.IsOverridden = true
		}

		if row.FinalMark == 0 {
			rep.MissingCount++
			rep.MissingSubjects = append(rep.MissingSubjects, displayName)
		} else {
			sumFinal100 += row.FinalMark * 100
			countFinal++
			switch row.FinalMark {
			case 5:
				rep.FivesCount++
				if row.RawMean100 > 0 && row.RawMean100 < 475 {
					row.AtRiskForFive = true
					rep.AtRiskSubjects = append(rep.AtRiskSubjects, displayName)
				}
			case 4:
				rep.FoursCount++
				row.AtRiskForFive = true
				rep.AtRiskSubjects = append(rep.AtRiskSubjects, displayName)
			default:
				rep.ThreesOrLowCount++
				row.AtRiskForFive = true
				rep.AtRiskSubjects = append(rep.AtRiskSubjects, displayName)
			}
		}
		rep.Subjects = append(rep.Subjects, row)
	}

	slices.SortFunc(rep.Subjects, func(a, b AttestatSubjectRow) int {
		return cmp.Compare(strings.ToLower(a.Subject), strings.ToLower(b.Subject))
	})
	slices.Sort(rep.AtRiskSubjects)
	slices.Sort(rep.MissingSubjects)

	if countFinal > 0 {
		rep.Average100 = (sumFinal100 + countFinal/2) / countFinal
		rep.Average = float64(rep.Average100) / 100.0
	}

	if countFinal > 0 && rep.ThreesOrLowCount == 0 {
		if rep.FoursCount == 0 {
			rep.GoldEligible = true
			rep.SilverEligible = gradeLevel == 11
		} else if gradeLevel == 11 && rep.FoursCount <= 2 {
			rep.SilverEligible = true
		}
	}
	rep.NeededForGold = rep.FoursCount + rep.ThreesOrLowCount
	if gradeLevel == 11 {
		if rep.ThreesOrLowCount > 0 {
			rep.NeededForSilver = rep.ThreesOrLowCount
		} else if rep.FoursCount > 2 {
			rep.NeededForSilver = rep.FoursCount - 2
		}
	} else {
		rep.NeededForSilver = rep.NeededForGold
	}
	return rep
}
