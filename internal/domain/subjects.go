package domain

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"
)

// SubjectsForYear returns all registered subjects in year, sorted by Name.
func (d *Diary) SubjectsForYear(year string) []Subject {
	out := make([]Subject, 0)
	for _, s := range d.Subjects {
		if s.AcademicYear == year {
			out = append(out, s)
		}
	}
	return out
}

// SubjectsForActiveYear returns all registered subjects in the currently viewed academic year.
func (d *Diary) SubjectsForActiveYear() []Subject {
	return d.SubjectsForYear(d.ActiveYear())
}

// UniqueSubjects returns sorted distinct subject names in the currently viewed academic year.
func (d *Diary) UniqueSubjects() []string {
	subjs := d.SubjectsForActiveYear()
	res := make([]string, len(subjs))
	for i, s := range subjs {
		res[i] = s.Name
	}
	return res
}

// GetSubject retrieves a subject by name (case-insensitive) in the active academic year.
func (d *Diary) GetSubject(name string) (Subject, bool) {
	return d.GetSubjectForYear(d.ActiveYear(), name)
}

// GetSubjectForYear retrieves a subject by name (case-insensitive) in year.
func (d *Diary) GetSubjectForYear(year, name string) (Subject, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Subject{}, false
	}
	for _, s := range d.Subjects {
		if s.AcademicYear == year && strings.EqualFold(s.Name, name) {
			return s, true
		}
	}
	return Subject{}, false
}

// GetSubjectByID retrieves a subject by its unique numeric ID.
func (d *Diary) GetSubjectByID(id int) (Subject, bool) {
	for _, s := range d.Subjects {
		if s.ID == id {
			return s, true
		}
	}
	return Subject{}, false
}

// EnsureSubject guarantees a subject exists in year (matching case-insensitively to prevent duplicates)
// and returns the canonical Subject record with its stable ID and casing.
func (d *Diary) EnsureSubject(year, name string, now time.Time) Subject {
	now = resolveNow(now)
	year = d.EnsureAcademicYear(year, now)
	name = strings.TrimSpace(name)
	if name == "" {
		return Subject{}
	}
	for _, s := range d.Subjects {
		if s.AcademicYear == year && strings.EqualFold(s.Name, name) {
			return s
		}
	}
	created := Subject{
		ID:           d.nextSubjectID(),
		AcademicYear: year,
		Name:         name,
		SyllabusMode: SyllabusModePoints,
		UpdatedAt:    now,
	}
	d.Subjects = append(d.Subjects, created)
	slices.SortFunc(d.Subjects, func(a, b Subject) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	d.touch(now)
	return created
}

// UpsertSubjectMeta updates teacher, credits, target goal, syllabus rubric, drop-lowest, and notes
// on a subject in in.AcademicYear (or active year), creating the subject if needed.
func (d *Diary) UpsertSubjectMeta(in SubjectMetaInput, now time.Time) (Subject, bool) {
	now = resolveNow(now)
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Subject{}, false
	}
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	yc := d.YearConfigFor(year)
	spec := yc.ScaleSpec()

	subj := d.EnsureSubject(year, name, now)
	target := in.TargetGrade100
	if target < spec.MinGoal100 || target > spec.Max100 {
		target = 0
	}
	for i := range d.Subjects {
		if d.Subjects[i].ID == subj.ID {
			d.Subjects[i].Teacher = strings.TrimSpace(in.Teacher)
			d.Subjects[i].Color = strings.TrimSpace(in.Color)
			d.Subjects[i].Credits = NormalizeCredits(in.Credits)
			d.Subjects[i].TargetGrade100 = target
			d.Subjects[i].SyllabusMode = NormalizeSyllabusMode(in.SyllabusMode)
			d.Subjects[i].CategoryWeights = cleanCategoryWeightsMap(in.CategoryWeights)
			d.Subjects[i].DropLowest = max(0, min(10, in.DropLowest))
			d.Subjects[i].Notes = strings.TrimSpace(in.Notes)
			d.Subjects[i].UpdatedAt = now
			d.touch(now)
			return d.Subjects[i], true
		}
	}
	return Subject{}, false
}

// RenameSubject renames (or merges) a subject inside the currently viewed academic year
// across all year-scoped collections and snapshots.
func (d *Diary) RenameSubject(oldName, newName string, now time.Time) int {
	now = resolveNow(now)
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if oldName == "" || newName == "" || oldName == newName {
		return 0
	}

	year := d.ActiveYear()
	ycYear := d.YearConfigFor(year)

	oldIdx, newIdx := -1, -1
	for i := range d.Subjects {
		if d.Subjects[i].AcademicYear != year {
			continue
		}
		if strings.EqualFold(d.Subjects[i].Name, oldName) {
			oldIdx = i
		} else if strings.EqualFold(d.Subjects[i].Name, newName) {
			newIdx = i
		}
	}
	if oldIdx < 0 {
		return 0
	}

	oldSubj := d.Subjects[oldIdx]
	targetID := oldSubj.ID
	targetName := newName
	updated := 1

	if newIdx >= 0 {
		dst := &d.Subjects[newIdx]
		targetID = dst.ID
		targetName = dst.Name
		if dst.Teacher == "" {
			dst.Teacher = oldSubj.Teacher
		}
		if dst.Color == "" {
			dst.Color = oldSubj.Color
		}
		if dst.TargetGrade100 == 0 {
			dst.TargetGrade100 = oldSubj.TargetGrade100
		}
		if dst.Credits == 0 {
			dst.Credits = oldSubj.Credits
		}
		if dst.DropLowest == 0 {
			dst.DropLowest = oldSubj.DropLowest
		}
		if len(dst.CategoryWeights) == 0 && len(oldSubj.CategoryWeights) > 0 {
			dst.CategoryWeights = maps.Clone(oldSubj.CategoryWeights)
			dst.SyllabusMode = oldSubj.SyllabusMode
		}
		if oldSubj.Notes != "" {
			if dst.Notes == "" {
				dst.Notes = oldSubj.Notes
			} else if !strings.Contains(dst.Notes, oldSubj.Notes) {
				dst.Notes += "; " + oldSubj.Notes
			}
		}
		dst.UpdatedAt = now
		d.Subjects = slices.Delete(d.Subjects, oldIdx, oldIdx+1)
	} else {
		d.Subjects[oldIdx].Name = newName
		d.Subjects[oldIdx].UpdatedAt = now
	}
	slices.SortFunc(d.Subjects, func(a, b Subject) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})

	matchesOld := func(itemYear string, subjID int, subjName string) bool {
		return itemYear == year && (subjID == oldSubj.ID || strings.EqualFold(subjName, oldSubj.Name))
	}

	for i := range d.Grades {
		if matchesOld(d.Grades[i].AcademicYear, d.Grades[i].SubjectID, d.Grades[i].Subject) {
			d.Grades[i].SubjectID = targetID
			d.Grades[i].Subject = targetName
			updated++
		}
	}
	for i := range d.Remarks {
		if matchesOld(d.Remarks[i].AcademicYear, d.Remarks[i].SubjectID, d.Remarks[i].Subject) {
			d.Remarks[i].SubjectID = targetID
			d.Remarks[i].Subject = targetName
			updated++
		}
	}
	for i := range d.Attendance {
		if matchesOld(d.Attendance[i].AcademicYear, d.Attendance[i].SubjectID, d.Attendance[i].Subject) {
			d.Attendance[i].SubjectID = targetID
			d.Attendance[i].Subject = targetName
			updated++
		}
	}
	for i := range d.Homeworks {
		if matchesOld(d.Homeworks[i].AcademicYear, d.Homeworks[i].SubjectID, d.Homeworks[i].Subject) {
			d.Homeworks[i].SubjectID = targetID
			d.Homeworks[i].Subject = targetName
			updated++
		}
	}
	for i := range d.Exams {
		if matchesOld(d.Exams[i].AcademicYear, d.Exams[i].SubjectID, d.Exams[i].Subject) {
			d.Exams[i].SubjectID = targetID
			d.Exams[i].Subject = targetName
			updated++
		}
	}
	for i := range d.Schedule {
		if matchesOld(d.Schedule[i].AcademicYear, d.Schedule[i].SubjectID, d.Schedule[i].Subject) {
			d.Schedule[i].SubjectID = targetID
			d.Schedule[i].Subject = targetName
			updated++
		}
	}
	for i := range d.ScheduleOverrides {
		if matchesOld(d.ScheduleOverrides[i].AcademicYear, d.ScheduleOverrides[i].SubjectID, d.ScheduleOverrides[i].Subject) {
			d.ScheduleOverrides[i].SubjectID = targetID
			d.ScheduleOverrides[i].Subject = targetName
			updated++
		}
	}
	for i := range d.ExamPrepTracks {
		if matchesOld(d.ExamPrepTracks[i].AcademicYear, d.ExamPrepTracks[i].SubjectID, d.ExamPrepTracks[i].Subject) {
			d.ExamPrepTracks[i].SubjectID = targetID
			d.ExamPrepTracks[i].Subject = targetName
			updated++
		}
	}
	for i := range d.ReviewCards {
		if matchesOld(d.ReviewCards[i].AcademicYear, d.ReviewCards[i].SubjectID, d.ReviewCards[i].Subject) {
			d.ReviewCards[i].SubjectID = targetID
			d.ReviewCards[i].Subject = targetName
			updated++
		}
	}
	for i := range d.StudySessions {
		if matchesOld(d.StudySessions[i].AcademicYear, d.StudySessions[i].SubjectID, d.StudySessions[i].Subject) {
			d.StudySessions[i].SubjectID = targetID
			d.StudySessions[i].Subject = targetName
			updated++
		}
	}
	if d.ActiveTimer != nil && d.IsOperationalYear() && (d.ActiveTimer.SubjectID == oldSubj.ID || strings.EqualFold(d.ActiveTimer.Subject, oldSubj.Name)) {
		d.ActiveTimer.SubjectID = targetID
		d.ActiveTimer.Subject = targetName
		updated++
	}

	for i := range d.PeriodSnapshots {
		if d.PeriodSnapshots[i].AcademicYear != year {
			continue
		}
		subs := d.PeriodSnapshots[i].Subjects
		oIdx, nIdx := -1, -1
		for j := range subs {
			if strings.EqualFold(subs[j].Subject, oldSubj.Name) {
				oIdx = j
			} else if strings.EqualFold(subs[j].Subject, targetName) {
				nIdx = j
			}
		}
		if oIdx < 0 {
			continue
		}
		if nIdx >= 0 {
			snapYC := d.PeriodSnapshots[i].YearConfig(ycYear)
			merged := subs[nIdx]
			merged.Count += subs[oIdx].Count
			merged.WeightedSum += subs[oIdx].WeightedSum
			merged.TotalWeight += subs[oIdx].TotalWeight
			if merged.TotalWeight > 0 {
				merged.Average = float64(merged.WeightedSum) / (float64(merged.TotalWeight) * 100.0)
				merged.PeriodGrade100 = PeriodGrade(merged.WeightedSum, merged.TotalWeight, snapYC)
			}
			subs[nIdx] = merged
			subs = slices.Delete(subs, oIdx, oIdx+1)
		} else {
			subs[oIdx].Subject = targetName
		}
		slices.SortFunc(subs, func(a, b PeriodSnapshotSubject) int {
			return cmp.Compare(a.Subject, b.Subject)
		})
		d.PeriodSnapshots[i].Subjects = subs
		updated++
	}

	d.touch(now)
	return updated
}
