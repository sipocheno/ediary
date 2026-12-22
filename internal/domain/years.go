package domain

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"
)

// OperationalYear returns the shared working academic year persisted in DB (used by Bot, Reminders, Web, default CLI).
func (d *Diary) OperationalYear() string {
	if strings.TrimSpace(d.Settings.OperationalYear) != "" {
		return d.Settings.OperationalYear
	}
	if len(d.Years) > 0 {
		return d.Years[len(d.Years)-1].Year
	}
	return DefaultAcademicYear(time.Now())
}

// ViewYear returns the process-local viewed academic year (falls back to OperationalYear).
func (d *Diary) ViewYear() string {
	if strings.TrimSpace(d.viewYear) != "" {
		return d.viewYear
	}
	return d.OperationalYear()
}

// ActiveYear returns the currently viewed academic year (alias of ViewYear for readability across queries).
func (d *Diary) ActiveYear() string {
	return d.ViewYear()
}

// IsOperationalYear reports whether the currently viewed year is the shared OperationalYear.
func (d *Diary) IsOperationalYear() bool {
	return d.ViewYear() == d.OperationalYear()
}

// HasAcademicYear reports whether year is registered in d.Years.
func (d *Diary) HasAcademicYear(year string) bool {
	norm := strings.ReplaceAll(strings.TrimSpace(year), "-", "/")
	if norm == "" {
		return false
	}
	for _, yc := range d.Years {
		if yc.Year == norm {
			return true
		}
	}
	return false
}

// SetViewYear switches the local viewed academic year without mutating Settings.OperationalYear on disk.
func (d *Diary) SetViewYear(year string) bool {
	norm := strings.ReplaceAll(strings.TrimSpace(year), "-", "/")
	if !d.HasAcademicYear(norm) {
		return false
	}
	d.viewYear = norm
	d.mutationSeq++
	return true
}

// SetOperationalYear promotes year to the shared operational academic year (registering it if needed).
func (d *Diary) SetOperationalYear(year string, now time.Time) bool {
	if strings.TrimSpace(year) == "" {
		return false
	}
	clean := d.EnsureAcademicYear(year, now)
	d.Settings.OperationalYear = clean
	d.viewYear = clean
	d.touch(now)
	return true
}

// YearConfigFor returns the YearConfig for year (or a default config if not registered yet).
func (d *Diary) YearConfigFor(year string) YearConfig {
	year = strings.TrimSpace(year)
	for _, yc := range d.Years {
		if yc.Year == year {
			return yc
		}
	}
	return DefaultYearConfig(year)
}

// ActiveYearConfig returns the YearConfig for the currently viewed academic year.
func (d *Diary) ActiveYearConfig() YearConfig {
	return d.YearConfigFor(d.ActiveYear())
}

// UpdateActiveYearConfig mutates the active academic year's grading/period settings safely.
func (d *Diary) UpdateActiveYearConfig(fn func(*YearConfig), now time.Time) {
	now = resolveNow(now)
	year := d.ActiveYear()
	for i := range d.Years {
		if d.Years[i].Year == year {
			fn(&d.Years[i])
			d.Years[i].Normalize(now)
			d.touch(now)
			return
		}
	}
	yc := DefaultYearConfig(year)
	fn(&yc)
	yc.Normalize(now)
	d.Years = append(d.Years, yc)
	slices.SortFunc(d.Years, func(a, b YearConfig) int {
		return cmp.Compare(a.Year, b.Year)
	})
	d.touch(now)
}

// EnsureAcademicYear guarantees year exists in d.Years (inheriting active year's scale/mode) without switching OperationalYear.
func (d *Diary) EnsureAcademicYear(year string, now time.Time) string {
	now = resolveNow(now)
	clean := NormalizeAcademicYear(year, now)
	for _, yc := range d.Years {
		if yc.Year == clean {
			return clean
		}
	}
	base := d.ActiveYearConfig()
	base.Year = clean
	base.Normalize(now)
	d.Years = append(d.Years, base)
	slices.SortFunc(d.Years, func(a, b YearConfig) int {
		return cmp.Compare(a.Year, b.Year)
	})
	d.touch(now)
	return clean
}

// AddAcademicYear registers a new academic year with optional copying of subjects and bell schedule
// from copyFromYear (defaults to OperationalYear if blank).
func (d *Diary) AddAcademicYear(year, copyFromYear string, copySubjects, copyBells, makeOperational bool, now time.Time) (string, bool) {
	if strings.TrimSpace(year) == "" {
		return "", false
	}
	now = resolveNow(now)
	clean := NormalizeAcademicYear(year, now)
	existed := d.HasAcademicYear(clean)
	srcYear := strings.TrimSpace(copyFromYear)
	if srcYear == "" {
		srcYear = d.OperationalYear()
	}
	if !existed {
		base := d.ActiveYearConfig()
		if srcYear != "" && d.HasAcademicYear(srcYear) {
			base = d.YearConfigFor(srcYear)
		}
		base.Year = clean
		base.Normalize(now)
		d.Years = append(d.Years, base)
		slices.SortFunc(d.Years, func(a, b YearConfig) int {
			return cmp.Compare(a.Year, b.Year)
		})
		d.touch(now)
	}
	if !existed && srcYear != clean {
		if copySubjects {
			for _, s := range d.SubjectsForYear(srcYear) {
				d.UpsertSubjectMeta(SubjectMetaInput{
					AcademicYear:    clean,
					Name:            s.Name,
					Teacher:         s.Teacher,
					Color:           s.Color,
					Credits:         s.Credits,
					TargetGrade100:  s.TargetGrade100,
					SyllabusMode:    s.SyllabusMode,
					CategoryWeights: maps.Clone(s.CategoryWeights),
					DropLowest:      s.DropLowest,
					Notes:           s.Notes,
				}, now)
			}
		}
		if copyBells {
			srcBells := d.BellsForYear(srcYear)
			if len(srcBells) == 0 {
				srcBells = DefaultBellSchedule(clean)
			}
			for _, bs := range srcBells {
				d.UpsertBellSlotForYear(clean, bs.LessonNumber, bs.StartTime, bs.EndTime, now)
			}
		} else if len(d.BellsForYear(clean)) == 0 {
			for _, bs := range DefaultBellSchedule(clean) {
				d.UpsertBellSlotForYear(clean, bs.LessonNumber, bs.StartTime, bs.EndTime, now)
			}
		}
	}

	d.viewYear = clean
	if makeOperational {
		d.Settings.OperationalYear = clean
	}
	d.touch(now)
	return clean, true
}

// RenameAcademicYear renames oldYear to newYear across all year-scoped tables and settings.
func (d *Diary) RenameAcademicYear(oldYear, newYear string, now time.Time) (string, bool) {
	now = resolveNow(now)
	oldYear = strings.TrimSpace(oldYear)
	if oldYear == "" || strings.TrimSpace(newYear) == "" {
		return "", false
	}
	cleanNew := NormalizeAcademicYear(newYear, now)
	if cleanNew == oldYear || d.HasAcademicYear(cleanNew) {
		return "", false
	}
	oldIdx := -1
	for i, yc := range d.Years {
		if yc.Year == oldYear {
			oldIdx = i
			break
		}
	}
	if oldIdx < 0 {
		return "", false
	}

	d.Years[oldIdx].Year = cleanNew
	slices.SortFunc(d.Years, func(a, b YearConfig) int {
		return cmp.Compare(a.Year, b.Year)
	})
	for i := range d.Subjects {
		if d.Subjects[i].AcademicYear == oldYear {
			d.Subjects[i].AcademicYear = cleanNew
		}
	}
	slices.SortFunc(d.Subjects, func(a, b Subject) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	for i := range d.PeriodRanges {
		if d.PeriodRanges[i].AcademicYear == oldYear {
			d.PeriodRanges[i].AcademicYear = cleanNew
		}
	}
	for i := range d.Holidays {
		if d.Holidays[i].AcademicYear == oldYear {
			d.Holidays[i].AcademicYear = cleanNew
		}
	}
	for i := range d.Grades {
		if d.Grades[i].AcademicYear == oldYear {
			d.Grades[i].AcademicYear = cleanNew
		}
	}
	for i := range d.Remarks {
		if d.Remarks[i].AcademicYear == oldYear {
			d.Remarks[i].AcademicYear = cleanNew
		}
	}
	for i := range d.Attendance {
		if d.Attendance[i].AcademicYear == oldYear {
			d.Attendance[i].AcademicYear = cleanNew
		}
	}
	for i := range d.Homeworks {
		if d.Homeworks[i].AcademicYear == oldYear {
			d.Homeworks[i].AcademicYear = cleanNew
		}
	}
	for i := range d.Schedule {
		if d.Schedule[i].AcademicYear == oldYear {
			d.Schedule[i].AcademicYear = cleanNew
		}
	}
	for i := range d.ScheduleOverrides {
		if d.ScheduleOverrides[i].AcademicYear == oldYear {
			d.ScheduleOverrides[i].AcademicYear = cleanNew
		}
	}
	for i := range d.BellSchedule {
		if d.BellSchedule[i].AcademicYear == oldYear {
			d.BellSchedule[i].AcademicYear = cleanNew
		}
	}
	for i := range d.Exams {
		if d.Exams[i].AcademicYear == oldYear {
			d.Exams[i].AcademicYear = cleanNew
		}
	}
	for i := range d.ExamPrepTracks {
		if d.ExamPrepTracks[i].AcademicYear == oldYear {
			d.ExamPrepTracks[i].AcademicYear = cleanNew
		}
	}
	for i := range d.ReviewCards {
		if d.ReviewCards[i].AcademicYear == oldYear {
			d.ReviewCards[i].AcademicYear = cleanNew
		}
	}
	for i := range d.StudySessions {
		if d.StudySessions[i].AcademicYear == oldYear {
			d.StudySessions[i].AcademicYear = cleanNew
		}
	}
	for i := range d.PeriodSnapshots {
		if d.PeriodSnapshots[i].AcademicYear == oldYear {
			d.PeriodSnapshots[i].AcademicYear = cleanNew
		}
	}
	slices.SortFunc(d.PeriodSnapshots, func(a, b PeriodSnapshot) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.Period, b.Period)
	})
	if d.Settings.OperationalYear == oldYear {
		d.Settings.OperationalYear = cleanNew
	}
	if d.viewYear == oldYear {
		d.viewYear = cleanNew
	}
	d.touch(now)
	return cleanNew, true
}

// DeleteAcademicYear removes year and all records belonging to it when at least one other year remains.
func (d *Diary) DeleteAcademicYear(year string, now time.Time) bool {
	now = resolveNow(now)
	year = strings.TrimSpace(year)
	if len(d.Years) <= 1 || year == "" {
		return false
	}
	idx := -1
	for i, yc := range d.Years {
		if yc.Year == year {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}

	d.Years = slices.Delete(d.Years, idx, idx+1)
	d.Subjects = slices.DeleteFunc(d.Subjects, func(s Subject) bool { return s.AcademicYear == year })
	d.PeriodRanges = slices.DeleteFunc(d.PeriodRanges, func(p PeriodRange) bool { return p.AcademicYear == year })
	d.Holidays = slices.DeleteFunc(d.Holidays, func(h Holiday) bool { return h.AcademicYear == year })
	d.Grades = slices.DeleteFunc(d.Grades, func(g Grade) bool { return g.AcademicYear == year })
	d.Remarks = slices.DeleteFunc(d.Remarks, func(r Remark) bool { return r.AcademicYear == year })
	d.Attendance = slices.DeleteFunc(d.Attendance, func(a Attendance) bool { return a.AcademicYear == year })
	d.Homeworks = slices.DeleteFunc(d.Homeworks, func(h Homework) bool { return h.AcademicYear == year })
	d.Schedule = slices.DeleteFunc(d.Schedule, func(l Lesson) bool { return l.AcademicYear == year })
	d.ScheduleOverrides = slices.DeleteFunc(d.ScheduleOverrides, func(o ScheduleOverride) bool { return o.AcademicYear == year })
	d.BellSchedule = slices.DeleteFunc(d.BellSchedule, func(b BellSlot) bool { return b.AcademicYear == year })
	d.Exams = slices.DeleteFunc(d.Exams, func(e Exam) bool { return e.AcademicYear == year })
	d.ExamPrepTracks = slices.DeleteFunc(d.ExamPrepTracks, func(t ExamPrepTrack) bool { return t.AcademicYear == year })
	d.ReviewCards = slices.DeleteFunc(d.ReviewCards, func(c ReviewCard) bool { return c.AcademicYear == year })
	d.StudySessions = slices.DeleteFunc(d.StudySessions, func(s StudySession) bool { return s.AcademicYear == year })
	d.PeriodSnapshots = slices.DeleteFunc(d.PeriodSnapshots, func(s PeriodSnapshot) bool { return s.AcademicYear == year })

	fallback := d.Years[len(d.Years)-1].Year
	if d.Settings.OperationalYear == year {
		d.Settings.OperationalYear = fallback
		d.ActiveTimer = nil
	}
	if d.viewYear == year {
		d.viewYear = fallback
	}
	d.touch(now)
	return true
}
