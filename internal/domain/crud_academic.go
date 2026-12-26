package domain

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

func idSet(ids []int) map[int]struct{} {
	m := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		m[id] = struct{}{}
	}
	return m
}

// ── Academic Calendar: Period Ranges & Holidays ──────────────────────────────

// PeriodRangesForYear returns configured exact period date ranges for year sorted by Period.
func (d *Diary) PeriodRangesForYear(year string) []PeriodRange {
	out := make([]PeriodRange, 0, 4)
	for _, pr := range d.PeriodRanges {
		if pr.AcademicYear == year {
			out = append(out, pr)
		}
	}
	slices.SortFunc(out, func(a, b PeriodRange) int {
		return cmp.Compare(a.Period, b.Period)
	})
	return out
}

// PeriodForDate determines the academic period (1..PeriodCount) for timestamp t in year,
// consulting exact PeriodRanges first and falling back to calendar-month heuristics.
func (d *Diary) PeriodForDate(year string, t time.Time) int {
	t = resolveNow(t)
	dateStr := t.Format("2006-01-02")
	yc := d.YearConfigFor(year)
	maxP := yc.PeriodCount()

	for _, pr := range d.PeriodRanges {
		if pr.AcademicYear == year && pr.Period >= 1 && pr.Period <= maxP {
			if dateStr >= pr.StartDate && dateStr <= pr.EndDate {
				return pr.Period
			}
		}
	}
	return DefaultPeriod(t, yc.PeriodMode)
}

// UpsertPeriodRange creates or updates exact start/end dates for period in year.
func (d *Diary) UpsertPeriodRange(year string, period int, startDate, endDate string, now time.Time) bool {
	now = resolveNow(now)
	if strings.TrimSpace(year) == "" {
		year = d.ActiveYear()
	}
	year = d.EnsureAcademicYear(year, now)
	maxP := d.YearConfigFor(year).PeriodCount()
	if period < 1 || period > maxP {
		return false
	}
	startDate = strings.TrimSpace(startDate)
	endDate = strings.TrimSpace(endDate)
	if _, err := time.Parse("2006-01-02", startDate); err != nil {
		return false
	}
	if _, err := time.Parse("2006-01-02", endDate); err != nil || endDate < startDate {
		return false
	}
	for i := range d.PeriodRanges {
		if d.PeriodRanges[i].AcademicYear == year && d.PeriodRanges[i].Period == period {
			d.PeriodRanges[i].StartDate = startDate
			d.PeriodRanges[i].EndDate = endDate
			d.touch(now)
			return true
		}
	}
	d.PeriodRanges = append(d.PeriodRanges, PeriodRange{
		AcademicYear: year,
		Period:       period,
		StartDate:    startDate,
		EndDate:      endDate,
	})
	slices.SortFunc(d.PeriodRanges, func(a, b PeriodRange) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.Period, b.Period)
	})
	d.touch(now)
	return true
}

// DeletePeriodRange removes an exact period range override for (year, period).
func (d *Diary) DeletePeriodRange(year string, period int, now time.Time) bool {
	if strings.TrimSpace(year) == "" {
		year = d.ActiveYear()
	}
	for i := range d.PeriodRanges {
		if d.PeriodRanges[i].AcademicYear == year && d.PeriodRanges[i].Period == period {
			d.PeriodRanges = slices.Delete(d.PeriodRanges, i, i+1)
			d.touch(now)
			return true
		}
	}
	return false
}

// HolidaysForYear returns all school holidays configured for year, sorted chronologically.
func (d *Diary) HolidaysForYear(year string) []Holiday {
	out := make([]Holiday, 0)
	for _, h := range d.Holidays {
		if h.AcademicYear == year {
			out = append(out, h)
		}
	}
	slices.SortFunc(out, func(a, b Holiday) int {
		if c := cmp.Compare(a.StartDate, b.StartDate); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

// IsHolidayDate reports whether YYYY-MM-DD falls inside any configured Holiday for year.
func (d *Diary) IsHolidayDate(year, dateStr string) (Holiday, bool) {
	for _, h := range d.Holidays {
		if h.AcademicYear == year && dateStr >= h.StartDate && dateStr <= h.EndDate {
			return h, true
		}
	}
	return Holiday{}, false
}

// IsHoliday reports whether timestamp t falls inside a Holiday in year.
func (d *Diary) IsHoliday(year string, t time.Time) (Holiday, bool) {
	return d.IsHolidayDate(year, resolveNow(t).Format("2006-01-02"))
}

// IsRestDay reports whether timestamp t falls on a configured rest weekday (Settings.RestWeekdays, 0=Mon..6=Sun).
func (d *Diary) IsRestDay(t time.Time) bool {
	local := resolveNow(t)
	wd := (int(local.Weekday()) + 6) % 7 // Mon=0 .. Sun=6
	return slices.Contains(d.Settings.RestWeekdays, wd)
}

// AddHoliday creates a new holiday interval scoped to in.AcademicYear (or active year).
func (d *Diary) AddHoliday(in HolidayInput, now time.Time) int {
	now = resolveNow(now)
	name := strings.TrimSpace(in.Name)
	startDate := strings.TrimSpace(in.StartDate)
	endDate := strings.TrimSpace(in.EndDate)
	if name == "" {
		return 0
	}
	if _, err := time.Parse("2006-01-02", startDate); err != nil {
		return 0
	}
	if _, err := time.Parse("2006-01-02", endDate); err != nil || endDate < startDate {
		return 0
	}
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	id := d.nextHolidayID()
	d.Holidays = append(d.Holidays, Holiday{
		ID:           id,
		AcademicYear: year,
		Name:         name,
		StartDate:    startDate,
		EndDate:      endDate,
	})
	slices.SortFunc(d.Holidays, func(a, b Holiday) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		if c := cmp.Compare(a.StartDate, b.StartDate); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	d.touch(now)
	return id
}

// UpdateHolidayByID updates an existing Holiday entry.
func (d *Diary) UpdateHolidayByID(id int, in HolidayInput, now time.Time) bool {
	name := strings.TrimSpace(in.Name)
	startDate := strings.TrimSpace(in.StartDate)
	endDate := strings.TrimSpace(in.EndDate)
	if name == "" {
		return false
	}
	if _, err := time.Parse("2006-01-02", startDate); err != nil {
		return false
	}
	if _, err := time.Parse("2006-01-02", endDate); err != nil || endDate < startDate {
		return false
	}
	for i := range d.Holidays {
		if d.Holidays[i].ID == id {
			d.Holidays[i].Name = name
			d.Holidays[i].StartDate = startDate
			d.Holidays[i].EndDate = endDate
			d.touch(now)
			return true
		}
	}
	return false
}

// DeleteHolidayByID removes a Holiday entry by ID.
func (d *Diary) DeleteHolidayByID(id int, now time.Time) bool {
	for i := range d.Holidays {
		if d.Holidays[i].ID == id {
			d.Holidays = slices.Delete(d.Holidays, i, i+1)
			d.touch(now)
			return true
		}
	}
	return false
}

// ── Grades CRUD & Filtering ──────────────────────────────────────────────────

func (d *Diary) GetGradeByID(id int) (Grade, bool) {
	for _, g := range d.Grades {
		if g.ID == id {
			return g, true
		}
	}
	return Grade{}, false
}

func (d *Diary) DraftGradeCount(period int) int {
	year := d.ActiveYear()
	count := 0
	for _, g := range d.Grades {
		if g.AcademicYear != year || !g.Draft {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		count++
	}
	return count
}

// AddGrade records a weighted numeric/fractional grade (Value100) scoped to in.AcademicYear (or active year).
func (d *Diary) AddGrade(in GradeInput, now time.Time) int {
	now = resolveNow(now)
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	yc := d.YearConfigFor(year)
	spec := yc.ScaleSpec()
	date := resolveNow(in.Date)
	period := in.Period
	if period < 1 || period > yc.PeriodCount() {
		period = d.PeriodForDate(year, date)
	}
	subj := d.EnsureSubject(year, in.Subject, now)
	val100 := max(spec.Min100, min(spec.Max100, in.Value100))

	id := d.nextGradeID()
	d.Grades = append(d.Grades, Grade{
		ID:           id,
		AcademicYear: year,
		SubjectID:    subj.ID,
		Subject:      subj.Name,
		Value100:     val100,
		Weight:       NormalizeWeight(in.Weight),
		Period:       period,
		Category:     NormalizeGradeCategory(in.Category),
		Comment:      strings.TrimSpace(in.Comment),
		Draft:        in.Draft,
		Date:         date,
		UpdatedAt:    now.UTC(),
	})
	d.touch(now)
	return id
}

func (d *Diary) UpdateGradeByID(id int, in GradeInput, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.Grades {
		if d.Grades[i].ID == id {
			year := d.Grades[i].AcademicYear
			yc := d.YearConfigFor(year)
			spec := yc.ScaleSpec()
			subj := d.EnsureSubject(year, in.Subject, now)
			d.Grades[i].SubjectID = subj.ID
			d.Grades[i].Subject = subj.Name
			d.Grades[i].Value100 = max(spec.Min100, min(spec.Max100, in.Value100))
			d.Grades[i].Weight = NormalizeWeight(in.Weight)
			if in.Period >= 1 && in.Period <= yc.PeriodCount() {
				d.Grades[i].Period = in.Period
			}
			d.Grades[i].Category = NormalizeGradeCategory(in.Category)
			d.Grades[i].Comment = strings.TrimSpace(in.Comment)
			d.Grades[i].Draft = in.Draft
			if !in.Date.IsZero() {
				d.Grades[i].Date = in.Date
			}
			d.Grades[i].UpdatedAt = now.UTC()
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) ToggleGradeDraftByID(id int, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.Grades {
		if d.Grades[i].ID == id {
			d.Grades[i].Draft = !d.Grades[i].Draft
			d.Grades[i].UpdatedAt = now.UTC()
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) DeleteGradeByID(id int, now time.Time) bool {
	for i := range d.Grades {
		if d.Grades[i].ID == id {
			uid := d.Grades[i].SyncUID
			d.Grades = slices.Delete(d.Grades, i, i+1)
			for j := range d.ReviewCards {
				if d.ReviewCards[j].SourceGradeID == id {
					d.ReviewCards[j].SourceGradeID = 0
				}
			}
			d.RecordTombstoneUID("grade", id, uid, now)
			d.touch(now)
			return true
		}
	}
	return false
}

// FilterGrades returns active-year grades matching period and query with deterministic tie-breakers (Bug #12 fix).
func (d *Diary) FilterGrades(period int, query string, sortMode GradeSortMode) []Grade {
	year := d.ActiveYear()
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]Grade, 0, len(d.Grades))
	for _, g := range d.Grades {
		if g.AcademicYear != year {
			continue
		}
		if period > 0 && g.Period != period {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(g.Subject), q) &&
			!strings.Contains(strings.ToLower(g.Category), q) &&
			!strings.Contains(strings.ToLower(g.Comment), q) {
			continue
		}
		res = append(res, g)
	}

	slices.SortStableFunc(res, func(a, b Grade) int {
		switch sortMode {
		case SortBySubjectAsc:
			if c := cmp.Compare(a.Subject, b.Subject); c != 0 {
				return c
			}
			if c := b.Date.Compare(a.Date); c != 0 {
				return c
			}
			return cmp.Compare(b.ID, a.ID)
		case SortByValueDesc:
			if c := cmp.Compare(b.Value100, a.Value100); c != 0 {
				return c
			}
			if c := cmp.Compare(b.Weight, a.Weight); c != 0 {
				return c
			}
			if c := b.Date.Compare(a.Date); c != 0 {
				return c
			}
			return cmp.Compare(b.ID, a.ID)
		case SortByWeightDesc:
			if c := cmp.Compare(b.Weight, a.Weight); c != 0 {
				return c
			}
			if c := cmp.Compare(b.Value100, a.Value100); c != 0 {
				return c
			}
			if c := b.Date.Compare(a.Date); c != 0 {
				return c
			}
			return cmp.Compare(b.ID, a.ID)
		default:
			if c := b.Date.Compare(a.Date); c != 0 {
				return c
			}
			return cmp.Compare(b.ID, a.ID)
		}
	})
	return res
}

// FilterGradesAndRemarks returns unified grades & remarks sorted deterministically with Date DESC, ID DESC tie-breakers.
func (d *Diary) FilterGradesAndRemarks(period int, query string, sortMode GradeSortMode) []GradeListEntry {
	grades := d.FilterGrades(period, query, sortMode)
	remarks := d.FilterRemarks(period, query)

	res := make([]GradeListEntry, 0, len(grades)+len(remarks))
	for _, g := range grades {
		res = append(res, GradeListEntry{IsRemark: false, Grade: g})
	}
	for _, r := range remarks {
		res = append(res, GradeListEntry{IsRemark: true, Remark: r})
	}

	slices.SortStableFunc(res, func(a, b GradeListEntry) int {
		switch sortMode {
		case SortBySubjectAsc:
			if c := cmp.Compare(a.Subject(), b.Subject()); c != 0 {
				return c
			}
			if c := b.Date().Compare(a.Date()); c != 0 {
				return c
			}
			return cmp.Compare(b.ID(), a.ID())
		case SortByValueDesc:
			if a.IsRemark != b.IsRemark {
				if !a.IsRemark {
					return -1
				}
				return 1
			}
			if !a.IsRemark {
				if c := cmp.Compare(b.Grade.Value100, a.Grade.Value100); c != 0 {
					return c
				}
				if c := cmp.Compare(b.Grade.Weight, a.Grade.Weight); c != 0 {
					return c
				}
			}
			if c := b.Date().Compare(a.Date()); c != 0 {
				return c
			}
			return cmp.Compare(b.ID(), a.ID())
		case SortByWeightDesc:
			if a.IsRemark != b.IsRemark {
				if !a.IsRemark {
					return -1
				}
				return 1
			}
			if !a.IsRemark {
				if c := cmp.Compare(b.Grade.Weight, a.Grade.Weight); c != 0 {
					return c
				}
				if c := cmp.Compare(b.Grade.Value100, a.Grade.Value100); c != 0 {
					return c
				}
			}
			if c := b.Date().Compare(a.Date()); c != 0 {
				return c
			}
			return cmp.Compare(b.ID(), a.ID())
		default:
			if c := b.Date().Compare(a.Date()); c != 0 {
				return c
			}
			if a.IsRemark != b.IsRemark {
				if a.IsRemark {
					return -1
				}
				return 1
			}
			return cmp.Compare(b.ID(), a.ID())
		}
	})
	return res
}

// ── Bulk Grade / Remark Operations ───────────────────────────────────────────

func (d *Diary) DeleteGradesBulk(gradeIDs, remarkIDs []int, now time.Time) int {
	now = resolveNow(now)
	gSet := idSet(gradeIDs)
	rSet := idSet(remarkIDs)
	origG, origR := len(d.Grades), len(d.Remarks)
	if len(gSet) > 0 {
		d.Grades = slices.DeleteFunc(d.Grades, func(g Grade) bool {
			if _, ok := gSet[g.ID]; ok {
				d.RecordTombstoneUID("grade", g.ID, g.SyncUID, now)
				return true
			}
			return false
		})
	}
	if len(rSet) > 0 {
		d.Remarks = slices.DeleteFunc(d.Remarks, func(r Remark) bool {
			if _, ok := rSet[r.ID]; ok {
				d.RecordTombstoneUID("remark", r.ID, r.SyncUID, now)
				return true
			}
			return false
		})
	}
	removed := (origG - len(d.Grades)) + (origR - len(d.Remarks))
	if len(gSet) > 0 && origG > len(d.Grades) {
		for j := range d.ReviewCards {
			if _, ok := gSet[d.ReviewCards[j].SourceGradeID]; ok {
				d.ReviewCards[j].SourceGradeID = 0
				d.ReviewCards[j].UpdatedAt = now.UTC()
			}
		}
	}
	if removed > 0 {
		d.touch(now)
	}
	return removed
}

func (d *Diary) ToggleDraftBulk(gradeIDs []int, now time.Time) int {
	now = resolveNow(now)
	gSet := idSet(gradeIDs)
	changed := 0
	for i := range d.Grades {
		if _, ok := gSet[d.Grades[i].ID]; ok {
			d.Grades[i].Draft = !d.Grades[i].Draft
			d.Grades[i].UpdatedAt = now.UTC()
			changed++
		}
	}
	if changed > 0 {
		d.touch(now)
	}
	return changed
}

func (d *Diary) MoveGradesToPeriod(gradeIDs, remarkIDs []int, period int, now time.Time) int {
	now = resolveNow(now)
	maxP := d.ActiveYearConfig().PeriodCount()
	if period < 1 || period > maxP {
		return 0
	}
	gSet := idSet(gradeIDs)
	rSet := idSet(remarkIDs)
	moved := 0
	for i := range d.Grades {
		if _, ok := gSet[d.Grades[i].ID]; ok && d.Grades[i].Period != period {
			d.Grades[i].Period = period
			d.Grades[i].UpdatedAt = now.UTC()
			moved++
		}
	}
	for i := range d.Remarks {
		if _, ok := rSet[d.Remarks[i].ID]; ok && d.Remarks[i].Period != period {
			d.Remarks[i].Period = period
			d.Remarks[i].UpdatedAt = now.UTC()
			moved++
		}
	}
	if moved > 0 {
		d.touch(now)
	}
	return moved
}

// ── Remarks CRUD ─────────────────────────────────────────────────────────────

func (d *Diary) GetRemarkByID(id int) (Remark, bool) {
	for _, r := range d.Remarks {
		if r.ID == id {
			return r, true
		}
	}
	return Remark{}, false
}

func (d *Diary) RemarkCount(period int) int {
	year := d.ActiveYear()
	count := 0
	for _, r := range d.Remarks {
		if r.AcademicYear != year {
			continue
		}
		if period > 0 && r.Period != period {
			continue
		}
		count++
	}
	return count
}

func (d *Diary) ActiveRemarkCount(period int) int {
	year := d.ActiveYear()
	count := 0
	for _, r := range d.Remarks {
		if r.AcademicYear != year || r.Resolved {
			continue
		}
		if period > 0 && r.Period != period {
			continue
		}
		count++
	}
	return count
}

func (d *Diary) FilterRemarks(period int, query string) []Remark {
	year := d.ActiveYear()
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]Remark, 0, len(d.Remarks))
	for _, r := range d.Remarks {
		if r.AcademicYear != year {
			continue
		}
		if period > 0 && r.Period != period {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(r.Subject), q) &&
			!strings.Contains(strings.ToLower(r.Text), q) {
			continue
		}
		res = append(res, r)
	}
	slices.SortStableFunc(res, func(a, b Remark) int {
		if a.Resolved != b.Resolved {
			if !a.Resolved {
				return -1
			}
			return 1
		}
		if c := b.Date.Compare(a.Date); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return res
}

func (d *Diary) AddRemark(in RemarkInput, now time.Time) int {
	now = resolveNow(now)
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	yc := d.YearConfigFor(year)
	date := resolveNow(in.Date)
	period := in.Period
	if period < 1 || period > yc.PeriodCount() {
		period = d.PeriodForDate(year, date)
	}
	subj := d.EnsureSubject(year, in.Subject, now)
	id := d.nextRemarkID()
	d.Remarks = append(d.Remarks, Remark{
		ID:           id,
		AcademicYear: year,
		SubjectID:    subj.ID,
		Subject:      subj.Name,
		Period:       period,
		Text:         strings.TrimSpace(in.Text),
		Topic:        strings.TrimSpace(in.Topic),
		Resolved:     in.Resolved,
		Date:         date,
		UpdatedAt:    now.UTC(),
	})
	d.touch(now)
	return id
}

func (d *Diary) UpdateRemarkByID(id int, in RemarkInput, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.Remarks {
		if d.Remarks[i].ID == id {
			year := d.Remarks[i].AcademicYear
			yc := d.YearConfigFor(year)
			subj := d.EnsureSubject(year, in.Subject, now)
			d.Remarks[i].SubjectID = subj.ID
			d.Remarks[i].Subject = subj.Name
			if in.Period >= 1 && in.Period <= yc.PeriodCount() {
				d.Remarks[i].Period = in.Period
			}
			d.Remarks[i].Text = strings.TrimSpace(in.Text)
			if strings.TrimSpace(in.Topic) != "" {
				d.Remarks[i].Topic = strings.TrimSpace(in.Topic)
			}
			d.Remarks[i].Resolved = in.Resolved
			if !in.Date.IsZero() {
				d.Remarks[i].Date = in.Date
			}
			d.Remarks[i].UpdatedAt = now.UTC()
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) ToggleRemarkResolvedByID(id int, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.Remarks {
		if d.Remarks[i].ID == id {
			d.Remarks[i].Resolved = !d.Remarks[i].Resolved
			d.Remarks[i].UpdatedAt = now.UTC()
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) DeleteRemarkByID(id int, now time.Time) bool {
	for i := range d.Remarks {
		if d.Remarks[i].ID == id {
			uid := d.Remarks[i].SyncUID
			d.Remarks = slices.Delete(d.Remarks, i, i+1)
			d.RecordTombstoneUID("remark", id, uid, now)
			d.touch(now)
			return true
		}
	}
	return false
}

// ── Attendance CRUD ──────────────────────────────────────────────────────────

func (d *Diary) GetAttendanceByID(id int) (Attendance, bool) {
	for _, a := range d.Attendance {
		if a.ID == id {
			return a, true
		}
	}
	return Attendance{}, false
}

func (d *Diary) UnexcusedAttendanceCount(period int) int {
	year := d.ActiveYear()
	total := 0
	for _, a := range d.Attendance {
		if a.AcademicYear != year || a.Kind != AttendAbsent {
			continue
		}
		if period > 0 && a.Period != period {
			continue
		}
		total += max(1, a.Lessons)
	}
	return total
}

func (d *Diary) FilterAttendance(period int, query string) []Attendance {
	year := d.ActiveYear()
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]Attendance, 0, len(d.Attendance))
	for _, a := range d.Attendance {
		if a.AcademicYear != year {
			continue
		}
		if period > 0 && a.Period != period {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(a.Subject), q) &&
			!strings.Contains(strings.ToLower(a.Kind), q) &&
			!strings.Contains(strings.ToLower(a.Reason), q) {
			continue
		}
		res = append(res, a)
	}
	slices.SortStableFunc(res, func(a, b Attendance) int {
		if c := b.Date.Compare(a.Date); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return res
}

func (d *Diary) AddAttendance(in AttendanceInput, now time.Time) int {
	now = resolveNow(now)
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	yc := d.YearConfigFor(year)
	date := resolveNow(in.Date)
	period := in.Period
	if period < 1 || period > yc.PeriodCount() {
		period = d.PeriodForDate(year, date)
	}
	subj := d.EnsureSubject(year, in.Subject, now)
	id := d.nextAttendanceID()
	d.Attendance = append(d.Attendance, Attendance{
		ID:           id,
		AcademicYear: year,
		SubjectID:    subj.ID,
		Subject:      subj.Name,
		Period:       period,
		Kind:         NormalizeAttendanceKind(in.Kind),
		Lessons:      max(1, min(10, in.Lessons)),
		Reason:       strings.TrimSpace(in.Reason),
		Date:         date,
		UpdatedAt:    now.UTC(),
	})
	d.touch(now)
	return id
}

func (d *Diary) UpdateAttendanceByID(id int, in AttendanceInput, now time.Time) bool {
	now = resolveNow(now)
	lessons := max(1, min(10, in.Lessons))
	for i := range d.Attendance {
		if d.Attendance[i].ID == id {
			year := d.Attendance[i].AcademicYear
			yc := d.YearConfigFor(year)
			subj := d.EnsureSubject(year, in.Subject, now)
			d.Attendance[i].SubjectID = subj.ID
			d.Attendance[i].Subject = subj.Name
			d.Attendance[i].Kind = NormalizeAttendanceKind(in.Kind)
			d.Attendance[i].Lessons = lessons
			if in.Period >= 1 && in.Period <= yc.PeriodCount() {
				d.Attendance[i].Period = in.Period
			}
			d.Attendance[i].Reason = strings.TrimSpace(in.Reason)
			if !in.Date.IsZero() {
				d.Attendance[i].Date = in.Date
			}
			d.Attendance[i].UpdatedAt = now.UTC()
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) CycleAttendanceKindByID(id int, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.Attendance {
		if d.Attendance[i].ID == id {
			d.Attendance[i].Kind = NextAttendanceKind(d.Attendance[i].Kind)
			d.Attendance[i].UpdatedAt = now.UTC()
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) DeleteAttendanceByID(id int, now time.Time) bool {
	for i := range d.Attendance {
		if d.Attendance[i].ID == id {
			uid := d.Attendance[i].SyncUID
			d.Attendance = slices.Delete(d.Attendance, i, i+1)
			d.RecordTombstoneUID("attendance", id, uid, now)
			d.touch(now)
			return true
		}
	}
	return false
}

// ── Period Snapshots Lookup & Unfreeze ───────────────────────────────────────

func (d *Diary) GetPeriodSnapshot(period int) (PeriodSnapshot, bool) {
	return d.GetPeriodSnapshotForYear(d.ActiveYear(), period)
}

func (d *Diary) GetPeriodSnapshotForYear(year string, period int) (PeriodSnapshot, bool) {
	for _, snap := range d.PeriodSnapshots {
		if snap.AcademicYear == year && snap.Period == period {
			return snap, true
		}
	}
	return PeriodSnapshot{}, false
}

func (d *Diary) IsPeriodFrozen(period int) bool {
	return d.IsPeriodFrozenForYear(d.ActiveYear(), period)
}

func (d *Diary) IsPeriodFrozenForYear(year string, period int) bool {
	if period <= 0 {
		return false
	}
	_, ok := d.GetPeriodSnapshotForYear(year, period)
	return ok
}

func (d *Diary) ActiveYearSnapshotsCount() int {
	year := d.ActiveYear()
	cnt := 0
	for _, snap := range d.PeriodSnapshots {
		if snap.AcademicYear == year {
			cnt++
		}
	}
	return cnt
}

func (d *Diary) UnfreezePeriod(period int, now time.Time) bool {
	year := d.ActiveYear()
	for i := range d.PeriodSnapshots {
		if d.PeriodSnapshots[i].AcademicYear == year && d.PeriodSnapshots[i].Period == period {
			d.PeriodSnapshots = slices.Delete(d.PeriodSnapshots, i, i+1)
			d.touch(now)
			return true
		}
	}
	return false
}
