package domain

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

// ── Bell Schedule (year-scoped) ──────────────────────────────────────────────

func (d *Diary) BellsForYear(year string) []BellSlot {
	out := make([]BellSlot, 0, 8)
	for _, bs := range d.BellSchedule {
		if bs.AcademicYear == year {
			out = append(out, bs)
		}
	}
	slices.SortFunc(out, func(a, b BellSlot) int {
		return cmp.Compare(a.LessonNumber, b.LessonNumber)
	})
	return out
}

func (d *Diary) ActiveBells() []BellSlot {
	return d.BellsForYear(d.ActiveYear())
}

func (d *Diary) LessonBellNumberForYear(year, startTime string) int {
	startM, ok := parseClockMinutes(startTime)
	if !ok {
		return 0
	}
	canonicalStart := formatClockMinutes(startM)
	for _, bs := range d.BellSchedule {
		if bs.AcademicYear == year && bs.StartTime == canonicalStart {
			return bs.LessonNumber
		}
	}
	return 0
}

func (d *Diary) LessonBellNumber(startTime string) int {
	return d.LessonBellNumberForYear(d.ActiveYear(), startTime)
}

func (d *Diary) LessonEndTimeForYear(year, startTime string) string {
	startM, ok := parseClockMinutes(startTime)
	if !ok {
		return ""
	}
	canonicalStart := formatClockMinutes(startM)
	for _, bs := range d.BellSchedule {
		if bs.AcademicYear == year && bs.StartTime == canonicalStart {
			return bs.EndTime
		}
	}
	dur := d.Settings.LessonDurationMin
	if dur < 15 || dur > 180 {
		dur = DefaultLessonDurationMin
	}
	if startM+dur >= 24*60 {
		return formatClockMinutes(24*60 - 1)
	}
	return formatClockMinutes(startM + dur)
}

func (d *Diary) LessonEndTime(startTime string) string {
	return d.LessonEndTimeForYear(d.ActiveYear(), startTime)
}

func (d *Diary) UpsertBellSlotForYear(year string, lessonNum int, startTime, endTime string, now time.Time) bool {
	if lessonNum < 1 || lessonNum > 20 {
		return false
	}
	startM, okS := parseClockMinutes(startTime)
	endM, okE := parseClockMinutes(endTime)
	if !okS || !okE || endM <= startM {
		return false
	}
	year = d.EnsureAcademicYear(year, now)
	slot := BellSlot{
		AcademicYear: year,
		LessonNumber: lessonNum,
		StartTime:    formatClockMinutes(startM),
		EndTime:      formatClockMinutes(endM),
	}
	for i := range d.BellSchedule {
		if d.BellSchedule[i].AcademicYear == year && d.BellSchedule[i].LessonNumber == lessonNum {
			d.BellSchedule[i] = slot
			d.touch(now)
			return true
		}
	}
	d.BellSchedule = append(d.BellSchedule, slot)
	slices.SortFunc(d.BellSchedule, func(a, b BellSlot) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.LessonNumber, b.LessonNumber)
	})
	d.touch(now)
	return true
}

func (d *Diary) UpsertBellSlot(lessonNum int, startTime, endTime string, now time.Time) bool {
	return d.UpsertBellSlotForYear(d.ActiveYear(), lessonNum, startTime, endTime, now)
}

func (d *Diary) DeleteBellSlot(lessonNum int, now time.Time) bool {
	year := d.ActiveYear()
	for i := range d.BellSchedule {
		if d.BellSchedule[i].AcademicYear == year && d.BellSchedule[i].LessonNumber == lessonNum {
			d.BellSchedule = slices.Delete(d.BellSchedule, i, i+1)
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) ResetBellSchedule(now time.Time) {
	year := d.ActiveYear()
	d.BellSchedule = slices.DeleteFunc(d.BellSchedule, func(bs BellSlot) bool {
		return bs.AcademicYear == year
	})
	d.BellSchedule = append(d.BellSchedule, DefaultBellSchedule(year)...)
	slices.SortFunc(d.BellSchedule, func(a, b BellSlot) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.LessonNumber, b.LessonNumber)
	})
	d.touch(now)
}

// ── Schedule Lessons & Single-Date Overrides (year-scoped) ───────────────────

func (d *Diary) GetLessonByID(id int) (Lesson, bool) {
	for _, l := range d.Schedule {
		if l.ID == id {
			return l, true
		}
	}
	return Lesson{}, false
}

func (d *Diary) AddLesson(in LessonInput, now time.Time) int {
	now = resolveNow(now)
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	day := in.Day
	if day < 0 || day >= WeekdayCount {
		day = 0
	}
	startTime := strings.TrimSpace(in.StartTime)
	mins, ok := parseClockMinutes(startTime)
	if !ok {
		return 0
	}
	startTime = formatClockMinutes(mins)
	subj := d.EnsureSubject(year, in.Subject, now)
	id := d.nextLessonID()
	d.Schedule = append(d.Schedule, Lesson{
		ID:           id,
		AcademicYear: year,
		Day:          day,
		StartTime:    startTime,
		SubjectID:    subj.ID,
		Subject:      subj.Name,
		Room:         strings.TrimSpace(in.Room),
		WeekParity:   NormalizeWeekParity(in.WeekParity),
		UpdatedAt:    now.UTC(),
	})
	d.touch(now)
	return id
}

func (d *Diary) UpdateLessonByID(id int, in LessonInput, now time.Time) bool {
	now = resolveNow(now)
	startTime := strings.TrimSpace(in.StartTime)
	mins, ok := parseClockMinutes(startTime)
	if !ok {
		return false
	}
	startTime = formatClockMinutes(mins)
	for i := range d.Schedule {
		if d.Schedule[i].ID == id {
			subj := d.EnsureSubject(d.Schedule[i].AcademicYear, in.Subject, now)
			if in.Day >= 0 && in.Day < WeekdayCount {
				d.Schedule[i].Day = in.Day
			}
			d.Schedule[i].StartTime = startTime
			d.Schedule[i].SubjectID = subj.ID
			d.Schedule[i].Subject = subj.Name
			d.Schedule[i].Room = strings.TrimSpace(in.Room)
			d.Schedule[i].WeekParity = NormalizeWeekParity(in.WeekParity)
			d.Schedule[i].UpdatedAt = now.UTC()
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) CycleLessonParityByID(id int, now time.Time) (int, bool) {
	now = resolveNow(now)
	for i := range d.Schedule {
		if d.Schedule[i].ID == id {
			next := (NormalizeWeekParity(d.Schedule[i].WeekParity) + 1) % 3
			d.Schedule[i].WeekParity = next
			d.Schedule[i].UpdatedAt = now.UTC()
			d.touch(now)
			return next, true
		}
	}
	return WeekAll, false
}

func (d *Diary) CopyDaySchedule(fromDay, toDay int, now time.Time) int {
	if fromDay < 0 || fromDay >= WeekdayCount || toDay < 0 || toDay >= WeekdayCount || fromDay == toDay {
		return 0
	}
	year := d.ActiveYear()
	src := d.LessonsForDayInYear(year, fromDay, WeekAll)
	if len(src) == 0 {
		return 0
	}
	type lessonKey struct {
		start   string
		subject string
		parity  int
	}
	existing := make(map[lessonKey]struct{})
	for _, l := range d.LessonsForDayInYear(year, toDay, WeekAll) {
		existing[lessonKey{start: l.StartTime, subject: strings.ToLower(l.Subject), parity: l.WeekParity}] = struct{}{}
	}
	added := 0
	for _, l := range src {
		k := lessonKey{start: l.StartTime, subject: strings.ToLower(l.Subject), parity: l.WeekParity}
		if _, dup := existing[k]; dup {
			continue
		}
		d.AddLesson(LessonInput{
			AcademicYear: year,
			Day:          toDay,
			StartTime:    l.StartTime,
			Subject:      l.Subject,
			Room:         l.Room,
			WeekParity:   l.WeekParity,
		}, now)
		existing[k] = struct{}{}
		added++
	}
	return added
}

func (d *Diary) DeleteLessonByID(id int, now time.Time) bool {
	for i := range d.Schedule {
		if d.Schedule[i].ID == id {
			uid := d.Schedule[i].SyncUID
			d.Schedule = slices.Delete(d.Schedule, i, i+1)
			d.ScheduleOverrides = slices.DeleteFunc(d.ScheduleOverrides, func(ov ScheduleOverride) bool {
				return ov.LessonID == id
			})
			d.RecordTombstoneUID("lesson", id, uid, now)
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) LessonsForDayInYear(year string, day, weekParity int) []Lesson {
	weekParity = NormalizeWeekParity(weekParity)
	res := make([]Lesson, 0)
	for _, l := range d.Schedule {
		if l.AcademicYear != year || l.Day != day {
			continue
		}
		if weekParity != WeekAll && l.WeekParity != WeekAll && l.WeekParity != weekParity {
			continue
		}
		res = append(res, l)
	}
	slices.SortFunc(res, func(a, b Lesson) int {
		if c := cmp.Compare(a.StartTime, b.StartTime); c != 0 {
			return c
		}
		if c := cmp.Compare(a.WeekParity, b.WeekParity); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return res
}

func (d *Diary) LessonsForDay(day, weekParity int) []Lesson {
	return d.LessonsForDayInYear(d.ActiveYear(), day, weekParity)
}

// OverridesForDate returns all single-date schedule overrides for (year, YYYY-MM-DD).
func (d *Diary) OverridesForDate(year, dateStr string) []ScheduleOverride {
	out := make([]ScheduleOverride, 0)
	for _, ov := range d.ScheduleOverrides {
		if ov.AcademicYear == year && ov.Date == dateStr {
			out = append(out, ov)
		}
	}
	return out
}

// OverridesForActiveYear returns all single-date schedule overrides for the active academic year sorted by date.
func (d *Diary) OverridesForActiveYear() []ScheduleOverride {
	year := d.ActiveYear()
	out := make([]ScheduleOverride, 0)
	for _, ov := range d.ScheduleOverrides {
		if ov.AcademicYear == year {
			out = append(out, ov)
		}
	}
	slices.SortFunc(out, func(a, b ScheduleOverride) int {
		if c := cmp.Compare(a.Date, b.Date); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

// AddScheduleOverride inserts or replaces a single-date substitution, cancellation, or extra lesson.
func (d *Diary) AddScheduleOverride(in ScheduleOverrideInput, now time.Time) int {
	now = resolveNow(now)
	dateStr := strings.TrimSpace(in.Date)
	if _, err := time.Parse("2006-01-02", dateStr); err != nil {
		return 0
	}
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	startTime := strings.TrimSpace(in.StartTime)
	if startTime != "" {
		if mins, ok := parseClockMinutes(startTime); ok {
			startTime = formatClockMinutes(mins)
		} else {
			return 0
		}
	}
	var subjID int
	var subjName string
	if strings.TrimSpace(in.Subject) != "" {
		s := d.EnsureSubject(year, in.Subject, now)
		subjID, subjName = s.ID, s.Name
	}
	if in.LessonID <= 0 && (in.Canceled || subjName == "" || startTime == "") {
		return 0
	}

	// Replace existing override for the same (year, date, lesson_id) when LessonID > 0.
	if in.LessonID > 0 {
		for i := range d.ScheduleOverrides {
			ov := &d.ScheduleOverrides[i]
			if ov.AcademicYear == year && ov.Date == dateStr && ov.LessonID == in.LessonID {
				ov.Canceled = in.Canceled
				ov.StartTime = startTime
				ov.SubjectID = subjID
				ov.Subject = subjName
				ov.Room = strings.TrimSpace(in.Room)
				ov.Notes = strings.TrimSpace(in.Notes)
				d.touch(now)
				return ov.ID
			}
		}
	}

	id := d.nextOverrideID()
	d.ScheduleOverrides = append(d.ScheduleOverrides, ScheduleOverride{
		ID:           id,
		AcademicYear: year,
		Date:         dateStr,
		LessonID:     in.LessonID,
		Canceled:     in.Canceled,
		StartTime:    startTime,
		SubjectID:    subjID,
		Subject:      subjName,
		Room:         strings.TrimSpace(in.Room),
		Notes:        strings.TrimSpace(in.Notes),
	})
	slices.SortFunc(d.ScheduleOverrides, func(a, b ScheduleOverride) int {
		if c := cmp.Compare(a.Date, b.Date); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	d.touch(now)
	return id
}

func (d *Diary) DeleteScheduleOverrideByID(id int, now time.Time) bool {
	for i := range d.ScheduleOverrides {
		if d.ScheduleOverrides[i].ID == id {
			d.ScheduleOverrides = slices.Delete(d.ScheduleOverrides, i, i+1)
			d.touch(now)
			return true
		}
	}
	return false
}

// EffectiveLessonsForDateInYear resolves the real schedule for a calendar date after checking Holidays
// and applying single-date cancellations, substitutions, and extra lessons.
func (d *Diary) EffectiveLessonsForDateInYear(year string, date time.Time) []EffectiveLesson {
	local := resolveNow(date)
	dateStr := local.Format("2006-01-02")
	if _, isHol := d.IsHolidayDate(year, dateStr); isHol {
		return nil
	}

	overrides := d.OverridesForDate(year, dateStr)
	byLessonID := make(map[int]ScheduleOverride)
	var extras []ScheduleOverride
	for _, ov := range overrides {
		if ov.LessonID > 0 {
			byLessonID[ov.LessonID] = ov
		} else if !ov.Canceled && ov.Subject != "" && ov.StartTime != "" {
			extras = append(extras, ov)
		}
	}

	dayIdx := int(local.Weekday()) - 1
	var out []EffectiveLesson
	if dayIdx >= 0 && dayIdx < WeekdayCount {
		base := d.LessonsForDayInYear(year, dayIdx, CurrentWeekParity(local))
		out = make([]EffectiveLesson, 0, len(base)+len(extras))
		for _, l := range base {
			if ov, has := byLessonID[l.ID]; has {
				if ov.Canceled {
					continue
				}
				eff := EffectiveLesson{
					Lesson:     l,
					Overridden: true,
					OverrideID: ov.ID,
					Notes:      ov.Notes,
				}
				if ov.StartTime != "" {
					eff.StartTime = ov.StartTime
				}
				if ov.Subject != "" {
					eff.SubjectID = ov.SubjectID
					eff.Subject = ov.Subject
				}
				if ov.Room != "" {
					eff.Room = ov.Room
				}
				out = append(out, eff)
				continue
			}
			out = append(out, EffectiveLesson{Lesson: l})
		}
	}

	for _, ex := range extras {
		effDay := dayIdx
		if effDay < 0 || effDay >= WeekdayCount {
			effDay = 0
		}
		out = append(out, EffectiveLesson{
			Lesson: Lesson{
				ID:           -ex.ID,
				AcademicYear: year,
				Day:          effDay,
				StartTime:    ex.StartTime,
				SubjectID:    ex.SubjectID,
				Subject:      ex.Subject,
				Room:         ex.Room,
				WeekParity:   WeekAll,
			},
			Overridden: true,
			OverrideID: ex.ID,
			Extra:      true,
			Notes:      ex.Notes,
		})
	}

	slices.SortFunc(out, func(a, b EffectiveLesson) int {
		if c := cmp.Compare(a.StartTime, b.StartTime); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

func (d *Diary) EffectiveLessonsForDate(date time.Time) []EffectiveLesson {
	return d.EffectiveLessonsForDateInYear(d.ActiveYear(), date)
}

// ── Homeworks & Subtasks (year-scoped) ───────────────────────────────────────

func (d *Diary) GetHomeworkByID(id int) (Homework, bool) {
	for _, h := range d.Homeworks {
		if h.ID == id {
			return h, true
		}
	}
	return Homework{}, false
}

func (d *Diary) AddHomework(in HomeworkInput, now time.Time) int {
	now = resolveNow(now)
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	subj := d.EnsureSubject(year, in.Subject, now)
	est := max(0, min(1440, in.EstMinutes))
	id := d.nextHWID()
	d.Homeworks = append(d.Homeworks, Homework{
		ID:           id,
		AcademicYear: year,
		SubjectID:    subj.ID,
		Subject:      subj.Name,
		Task:         strings.TrimSpace(in.Task),
		DueDate:      strings.TrimSpace(in.DueDate),
		Priority:     in.Priority,
		Done:         false,
		Recurrence:   NormalizeRecurrence(in.Recurrence),
		EstMinutes:   est,
		Tags:         NormalizeTags(in.Tags),
		Link:         strings.TrimSpace(in.Link),
		Notes:        strings.TrimSpace(in.Notes),
		Created:      now,
		UpdatedAt:    now.UTC(),
	})
	d.touch(now)
	return id
}

func (d *Diary) UpdateHomeworkByID(id int, in HomeworkInput, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == id {
			subj := d.EnsureSubject(d.Homeworks[i].AcademicYear, in.Subject, now)
			d.Homeworks[i].SubjectID = subj.ID
			d.Homeworks[i].Subject = subj.Name
			d.Homeworks[i].Task = strings.TrimSpace(in.Task)
			d.Homeworks[i].DueDate = strings.TrimSpace(in.DueDate)
			d.Homeworks[i].Priority = in.Priority
			d.Homeworks[i].Recurrence = NormalizeRecurrence(in.Recurrence)
			d.Homeworks[i].EstMinutes = max(0, min(1440, in.EstMinutes))
			d.Homeworks[i].Tags = NormalizeTags(in.Tags)
			d.Homeworks[i].Link = strings.TrimSpace(in.Link)
			if in.Notes != "" {
				d.Homeworks[i].Notes = strings.TrimSpace(in.Notes)
			}
			if in.DismissedAssessment != nil {
				d.Homeworks[i].DismissedAssessment = *in.DismissedAssessment
			}
			d.Homeworks[i].UpdatedAt = now.UTC()
			d.touch(now)
			return true
		}
	}
	return false
}

// ToggleHomeworkByID flips a homework's Done state. Completing a recurring assignment
// atomically spawns the next occurrence with reset subtasks unless any task (done or active)
// already exists for that (Year, Subject, Task, Recurrence, DueDate) (Bug #13 fix).
func (d *Diary) ToggleHomeworkByID(id int, now time.Time) (ok, spawned bool, spawnedID int) {
	now = resolveNow(now)
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == id {
			wasDone := d.Homeworks[i].Done
			d.Homeworks[i].Done = !wasDone
			d.Homeworks[i].UpdatedAt = now.UTC()
			if !wasDone && d.Homeworks[i].Recurrence != RecurrenceNone {
				src := d.Homeworks[i]
				nextDue := NextRecurrenceDate(src.DueDate, src.Recurrence, now)
				duplicateExists := false
				for _, other := range d.Homeworks {
					if other.ID != src.ID &&
						other.AcademicYear == src.AcademicYear &&
						strings.EqualFold(other.Subject, src.Subject) &&
						other.Task == src.Task &&
						other.Recurrence == src.Recurrence &&
						other.DueDate == nextDue {
						duplicateExists = true
						break
					}
				}
				if !duplicateExists {
					newID := d.nextHWID()
					var clonedSubs []Subtask
					if len(src.Subtasks) > 0 {
						clonedSubs = make([]Subtask, len(src.Subtasks))
						for j, st := range src.Subtasks {
							clonedSubs[j] = Subtask{ID: j + 1, Title: st.Title, Done: false}
						}
					}
					d.Homeworks = append(d.Homeworks, Homework{
						ID:           newID,
						AcademicYear: src.AcademicYear,
						SubjectID:    src.SubjectID,
						Subject:      src.Subject,
						Task:         src.Task,
						DueDate:      nextDue,
						Priority:     src.Priority,
						Done:         false,
						Recurrence:   src.Recurrence,
						EstMinutes:   src.EstMinutes,
						Tags:         slices.Clone(src.Tags),
						Link:         src.Link,
						Subtasks:     clonedSubs,
						Created:      now,
						UpdatedAt:    now.UTC(),
					})
					spawned = true
					spawnedID = newID
				}
			}
			d.touch(now)
			return true, spawned, spawnedID
		}
	}
	return false, false, 0
}

func (d *Diary) AddSubtask(hwID int, title string, now time.Time) (int, bool) {
	return d.AddSubtaskWithMeta(hwID, title, "", 0, now)
}

func (d *Diary) AddSubtaskWithMeta(hwID int, title, dueDate string, estMin int, now time.Time) (int, bool) {
	title = strings.TrimSpace(title)
	if title == "" {
		return 0, false
	}
	dueDate = strings.TrimSpace(dueDate)
	if dueDate != "" {
		if _, err := time.Parse("2006-01-02", dueDate); err != nil {
			dueDate = ""
		}
	}
	if estMin < 0 {
		estMin = 0
	} else if estMin > 1440 {
		estMin = 1440
	}
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == hwID {
			nextID := 1
			for _, st := range d.Homeworks[i].Subtasks {
				if st.ID >= nextID {
					nextID = st.ID + 1
				}
			}
			d.Homeworks[i].Subtasks = append(d.Homeworks[i].Subtasks, Subtask{
				ID:         nextID,
				Title:      title,
				Done:       false,
				DueDate:    dueDate,
				EstMinutes: estMin,
			})
			d.Homeworks[i].UpdatedAt = resolveNow(now).UTC()
			d.touch(now)
			return nextID, true
		}
	}
	return 0, false
}

func (d *Diary) UpdateSubtaskTitle(hwID, subID int, title string, now time.Time) bool {
	title = strings.TrimSpace(title)
	if title == "" {
		return false
	}
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == hwID {
			for j := range d.Homeworks[i].Subtasks {
				if d.Homeworks[i].Subtasks[j].ID == subID {
					d.Homeworks[i].Subtasks[j].Title = title
					d.Homeworks[i].UpdatedAt = resolveNow(now).UTC()
					d.touch(now)
					return true
				}
			}
			return false
		}
	}
	return false
}

func (d *Diary) UpdateSubtask(hwID, subID int, title, dueDate string, estMin int, now time.Time) bool {
	title = strings.TrimSpace(title)
	if title == "" {
		return false
	}
	dueDate = strings.TrimSpace(dueDate)
	if dueDate != "" {
		if _, err := time.Parse("2006-01-02", dueDate); err != nil {
			dueDate = ""
		}
	}
	if estMin < 0 {
		estMin = 0
	} else if estMin > 1440 {
		estMin = 1440
	}
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == hwID {
			for j := range d.Homeworks[i].Subtasks {
				if d.Homeworks[i].Subtasks[j].ID == subID {
					d.Homeworks[i].Subtasks[j].Title = title
					d.Homeworks[i].Subtasks[j].DueDate = dueDate
					d.Homeworks[i].Subtasks[j].EstMinutes = estMin
					d.Homeworks[i].UpdatedAt = resolveNow(now).UTC()
					d.touch(now)
					return true
				}
			}
			return false
		}
	}
	return false
}

func (d *Diary) MoveSubtask(hwID, subID, delta int, now time.Time) bool {
	if delta == 0 {
		return false
	}
	step := 1
	if delta < 0 {
		step = -1
	}
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == hwID {
			subs := d.Homeworks[i].Subtasks
			for j := range subs {
				if subs[j].ID == subID {
					target := j + step
					if target < 0 || target >= len(subs) {
						return false
					}
					subs[j], subs[target] = subs[target], subs[j]
					d.Homeworks[i].UpdatedAt = resolveNow(now).UTC()
					d.touch(now)
					return true
				}
			}
			return false
		}
	}
	return false
}

func (d *Diary) ToggleSubtask(hwID, subID int, now time.Time) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == hwID {
			for j := range d.Homeworks[i].Subtasks {
				if d.Homeworks[i].Subtasks[j].ID == subID {
					d.Homeworks[i].Subtasks[j].Done = !d.Homeworks[i].Subtasks[j].Done
					d.Homeworks[i].UpdatedAt = resolveNow(now).UTC()
					d.touch(now)
					return true
				}
			}
			return false
		}
	}
	return false
}

func (d *Diary) DeleteSubtask(hwID, subID int, now time.Time) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == hwID {
			for j := range d.Homeworks[i].Subtasks {
				if d.Homeworks[i].Subtasks[j].ID == subID {
					d.Homeworks[i].Subtasks = slices.Delete(d.Homeworks[i].Subtasks, j, j+1)
					d.Homeworks[i].UpdatedAt = resolveNow(now).UTC()
					d.touch(now)
					return true
				}
			}
			return false
		}
	}
	return false
}

func (d *Diary) ToggleHomeworkPriorityByID(id int, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == id {
			d.Homeworks[i].Priority = !d.Homeworks[i].Priority
			d.Homeworks[i].UpdatedAt = now.UTC()
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) DeleteHomeworkByID(id int, now time.Time) bool {
	for i := range d.Homeworks {
		if d.Homeworks[i].ID == id {
			uid := d.Homeworks[i].SyncUID
			d.Homeworks = slices.Delete(d.Homeworks, i, i+1)
			for j := range d.StudySessions {
				if d.StudySessions[j].TargetKind == TargetKindHW && d.StudySessions[j].TargetID == id {
					d.StudySessions[j].TargetKind = ""
					d.StudySessions[j].TargetID = 0
					d.StudySessions[j].TargetTitle = ""
				}
			}
			if d.ActiveTimer != nil && d.ActiveTimer.TargetKind == TargetKindHW && d.ActiveTimer.TargetID == id {
				d.ActiveTimer.TargetKind = ""
				d.ActiveTimer.TargetID = 0
				d.ActiveTimer.TargetTitle = ""
			}
			d.RecordTombstoneUID("homework", id, uid, now)
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) ClearDoneHomeworks(now time.Time) int {
	now = resolveNow(now)
	year := d.ActiveYear()
	origLen := len(d.Homeworks)
	d.Homeworks = slices.DeleteFunc(d.Homeworks, func(h Homework) bool {
		if h.AcademicYear == year && h.Done {
			d.RecordTombstoneUID("homework", h.ID, h.SyncUID, now)
			return true
		}
		return false
	})
	removed := origLen - len(d.Homeworks)
	if removed > 0 {
		d.touch(now)
	}
	return removed
}

func (d *Diary) DeleteHomeworksBulk(hwIDs []int, now time.Time) int {
	now = resolveNow(now)
	hSet := idSet(hwIDs)
	orig := len(d.Homeworks)
	d.Homeworks = slices.DeleteFunc(d.Homeworks, func(h Homework) bool {
		if _, ok := hSet[h.ID]; ok {
			d.RecordTombstoneUID("homework", h.ID, h.SyncUID, now)
			return true
		}
		return false
	})
	removed := orig - len(d.Homeworks)
	if removed > 0 {
		d.touch(now)
	}
	return removed
}

func (d *Diary) CompleteHomeworksBulk(hwIDs []int, now time.Time) int {
	now = resolveNow(now)
	changed := 0
	for _, id := range hwIDs {
		hw, ok := d.GetHomeworkByID(id)
		if !ok || hw.Done {
			continue
		}
		if toggled, _, _ := d.ToggleHomeworkByID(id, now); toggled {
			changed++
		}
	}
	return changed
}

func (d *Diary) FilterHomeworks(query string, hideDone bool) []Homework {
	year := d.ActiveYear()
	q := strings.ToLower(strings.TrimSpace(query))
	tagQuery := strings.TrimPrefix(q, "#")
	res := make([]Homework, 0, len(d.Homeworks))
	for _, h := range d.Homeworks {
		if h.AcademicYear != year {
			continue
		}
		if hideDone && h.Done {
			continue
		}
		if q != "" {
			matched := strings.Contains(strings.ToLower(h.Subject), q) ||
				strings.Contains(strings.ToLower(h.Task), q)
			if !matched {
				for _, tag := range h.Tags {
					if strings.Contains(tag, tagQuery) {
						matched = true
						break
					}
				}
			}
			if !matched {
				for _, st := range h.Subtasks {
					if strings.Contains(strings.ToLower(st.Title), q) {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		res = append(res, h)
	}
	slices.SortStableFunc(res, func(a, b Homework) int {
		if a.Done != b.Done {
			if !a.Done {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(a.DueDate, b.DueDate); c != 0 {
			return c
		}
		if a.Priority != b.Priority {
			if a.Priority {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return res
}

// AllHomeworkTags returns sorted distinct homework tags present in the active academic year.
func (d *Diary) AllHomeworkTags() []string {
	year := d.ActiveYear()
	seen := make(map[string]struct{})
	for _, h := range d.Homeworks {
		if h.AcademicYear != year {
			continue
		}
		for _, tg := range h.Tags {
			seen[tg] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for tg := range seen {
		out = append(out, tg)
	}
	slices.Sort(out)
	return out
}

// FilterHomeworksByTag filters active-year homeworks by query, optional exact tag, and completion status.
func (d *Diary) FilterHomeworksByTag(query, tag string, hideDone bool) []Homework {
	hws := d.FilterHomeworks(query, hideDone)
	tag = strings.ToLower(strings.TrimLeft(strings.TrimSpace(tag), "#"))
	if tag == "" {
		return hws
	}
	out := make([]Homework, 0, len(hws))
	for _, h := range hws {
		if slices.Contains(h.Tags, tag) {
			out = append(out, h)
		}
	}
	return out
}

// ── Exams CRUD (year-scoped) ─────────────────────────────────────────────────

func (d *Diary) GetExamByID(id int) (Exam, bool) {
	for _, ex := range d.Exams {
		if ex.ID == id {
			return ex, true
		}
	}
	return Exam{}, false
}

func (d *Diary) AddExam(in ExamInput, now time.Time) int {
	now = resolveNow(now)
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		kind = "Test"
	}
	subj := d.EnsureSubject(year, in.Subject, now)
	id := d.nextExamID()
	d.Exams = append(d.Exams, Exam{
		ID:           id,
		AcademicYear: year,
		SubjectID:    subj.ID,
		Subject:      subj.Name,
		Title:        strings.TrimSpace(in.Title),
		Kind:         kind,
		Date:         strings.TrimSpace(in.Date),
		Room:         strings.TrimSpace(in.Room),
		Notes:        strings.TrimSpace(in.Notes),
		Prepared:     false,
		Created:      now,
		UpdatedAt:    now.UTC(),
	})
	d.touch(now)
	return id
}

func (d *Diary) UpdateExamByID(id int, in ExamInput, now time.Time) bool {
	now = resolveNow(now)
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		kind = "Test"
	}
	for i := range d.Exams {
		if d.Exams[i].ID == id {
			subj := d.EnsureSubject(d.Exams[i].AcademicYear, in.Subject, now)
			d.Exams[i].SubjectID = subj.ID
			d.Exams[i].Subject = subj.Name
			d.Exams[i].Title = strings.TrimSpace(in.Title)
			d.Exams[i].Kind = kind
			d.Exams[i].Date = strings.TrimSpace(in.Date)
			d.Exams[i].Room = strings.TrimSpace(in.Room)
			d.Exams[i].Notes = strings.TrimSpace(in.Notes)
			d.Exams[i].UpdatedAt = now.UTC()
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) ToggleExamPreparedByID(id int, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.Exams {
		if d.Exams[i].ID == id {
			d.Exams[i].Prepared = !d.Exams[i].Prepared
			d.Exams[i].UpdatedAt = now.UTC()
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) DeleteExamByID(id int, now time.Time) bool {
	for i := range d.Exams {
		if d.Exams[i].ID == id {
			uid := d.Exams[i].SyncUID
			d.Exams = slices.Delete(d.Exams, i, i+1)
			for j := range d.ExamPrepTracks {
				if d.ExamPrepTracks[j].ExamID == id {
					d.ExamPrepTracks[j].ExamID = 0
				}
			}
			for j := range d.ReviewCards {
				if d.ReviewCards[j].SourceExamID == id {
					d.ReviewCards[j].SourceExamID = 0
				}
			}
			for j := range d.StudySessions {
				if d.StudySessions[j].TargetKind == TargetKindExam && d.StudySessions[j].TargetID == id {
					d.StudySessions[j].TargetKind = ""
					d.StudySessions[j].TargetID = 0
					d.StudySessions[j].TargetTitle = ""
				}
			}
			if d.ActiveTimer != nil && d.ActiveTimer.TargetKind == TargetKindExam && d.ActiveTimer.TargetID == id {
				d.ActiveTimer.TargetKind = ""
				d.ActiveTimer.TargetID = 0
				d.ActiveTimer.TargetTitle = ""
			}
			d.RecordTombstoneUID("exam", id, uid, now)
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) DeleteExamsBulk(examIDs []int, now time.Time) int {
	now = resolveNow(now)
	eSet := idSet(examIDs)
	orig := len(d.Exams)
	d.Exams = slices.DeleteFunc(d.Exams, func(ex Exam) bool {
		if _, ok := eSet[ex.ID]; ok {
			d.RecordTombstoneUID("exam", ex.ID, ex.SyncUID, now)
			return true
		}
		return false
	})
	removed := orig - len(d.Exams)
	if removed > 0 {
		d.touch(now)
	}
	return removed
}

func (d *Diary) SetExamsPreparedBulk(examIDs []int, prepared bool, now time.Time) int {
	now = resolveNow(now)
	eSet := idSet(examIDs)
	changed := 0
	for i := range d.Exams {
		if _, ok := eSet[d.Exams[i].ID]; ok && d.Exams[i].Prepared != prepared {
			d.Exams[i].Prepared = prepared
			d.Exams[i].UpdatedAt = now.UTC()
			changed++
		}
	}
	if changed > 0 {
		d.touch(now)
	}
	return changed
}

func (d *Diary) FilterExams(query string, hidePast bool, now time.Time) []Exam {
	now = resolveNow(now)
	year := d.ActiveYear()
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]Exam, 0, len(d.Exams))
	for _, ex := range d.Exams {
		if ex.AcademicYear != year {
			continue
		}
		days, ok := DaysUntilDue(ex.Date, now)
		if hidePast && ok && days < 0 {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(ex.Subject), q) &&
			!strings.Contains(strings.ToLower(ex.Title), q) &&
			!strings.Contains(strings.ToLower(ex.Kind), q) &&
			!strings.Contains(strings.ToLower(ex.Notes), q) {
			continue
		}
		res = append(res, ex)
	}

	slices.SortStableFunc(res, func(a, b Exam) int {
		da, oka := DaysUntilDue(a.Date, now)
		db, okb := DaysUntilDue(b.Date, now)
		pastA := oka && da < 0
		pastB := okb && db < 0
		if pastA != pastB {
			if !pastA {
				return -1
			}
			return 1
		}
		if a.Date != b.Date {
			if pastA {
				return cmp.Compare(b.Date, a.Date)
			}
			return cmp.Compare(a.Date, b.Date)
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return res
}

// ── Exam Preparation Tracker (ЕГЭ / ОГЭ / SAT / Session) ─────────────────────

func (d *Diary) FilterExamPrepTracks(query string) []ExamPrepTrack {
	year := d.ActiveYear()
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]ExamPrepTrack, 0, len(d.ExamPrepTracks))
	for _, tr := range d.ExamPrepTracks {
		if tr.AcademicYear != year {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(tr.Subject), q) &&
			!strings.Contains(strings.ToLower(tr.Title), q) &&
			!strings.Contains(strings.ToLower(tr.ExamType), q) {
			continue
		}
		out = append(out, tr)
	}
	slices.SortStableFunc(out, func(a, b ExamPrepTrack) int {
		if a.ExamDate != b.ExamDate {
			if a.ExamDate == "" {
				return 1
			}
			if b.ExamDate == "" {
				return -1
			}
			return cmp.Compare(a.ExamDate, b.ExamDate)
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

func (d *Diary) GetExamPrepTrackByID(id int) (ExamPrepTrack, bool) {
	for _, tr := range d.ExamPrepTracks {
		if tr.ID == id {
			return tr, true
		}
	}
	return ExamPrepTrack{}, false
}

func (d *Diary) AddExamPrepTrack(in ExamPrepTrackInput, now time.Time) int {
	now = resolveNow(now)
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	subj := d.EnsureSubject(year, in.Subject, now)
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = subj.Name
	}
	maxScore := in.MaxScore
	if maxScore <= 0 {
		maxScore = 100
	}
	target := max(0, min(maxScore, in.TargetScore))
	id := d.nextPrepTrackID()
	d.ExamPrepTracks = append(d.ExamPrepTracks, ExamPrepTrack{
		ID:           id,
		AcademicYear: year,
		ExamID:       in.ExamID,
		SubjectID:    subj.ID,
		Subject:      subj.Name,
		Title:        title,
		ExamType:     strings.TrimSpace(in.ExamType),
		TargetScore:  target,
		MaxScore:     maxScore,
		ExamDate:     strings.TrimSpace(in.ExamDate),
		UpdatedAt:    now,
	})
	d.touch(now)
	return id
}

func (d *Diary) UpdateExamPrepTrackByID(id int, in ExamPrepTrackInput, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.ExamPrepTracks {
		if d.ExamPrepTracks[i].ID == id {
			subj := d.EnsureSubject(d.ExamPrepTracks[i].AcademicYear, in.Subject, now)
			maxScore := in.MaxScore
			if maxScore <= 0 {
				maxScore = 100
			}
			d.ExamPrepTracks[i].ExamID = in.ExamID
			d.ExamPrepTracks[i].SubjectID = subj.ID
			d.ExamPrepTracks[i].Subject = subj.Name
			if title := strings.TrimSpace(in.Title); title != "" {
				d.ExamPrepTracks[i].Title = title
			}
			d.ExamPrepTracks[i].ExamType = strings.TrimSpace(in.ExamType)
			d.ExamPrepTracks[i].MaxScore = maxScore
			d.ExamPrepTracks[i].TargetScore = max(0, min(maxScore, in.TargetScore))
			d.ExamPrepTracks[i].ExamDate = strings.TrimSpace(in.ExamDate)
			d.ExamPrepTracks[i].UpdatedAt = now
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) DeleteExamPrepTrackByID(id int, now time.Time) bool {
	for i := range d.ExamPrepTracks {
		if d.ExamPrepTracks[i].ID == id {
			d.ExamPrepTracks = slices.Delete(d.ExamPrepTracks, i, i+1)
			for j := range d.ReviewCards {
				if d.ReviewCards[j].ExamTrackID == id || d.ReviewCards[j].SourcePrepTrackID == id {
					d.ReviewCards[j].ExamTrackID = 0
					d.ReviewCards[j].SourcePrepTrackID = 0
					d.ReviewCards[j].SourceMockID = 0
					d.ReviewCards[j].TopicID = 0
				}
			}
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) AddExamTopic(trackID int, title string, now time.Time) (int, bool) {
	title = strings.TrimSpace(title)
	if title == "" {
		return 0, false
	}
	now = resolveNow(now)
	for i := range d.ExamPrepTracks {
		if d.ExamPrepTracks[i].ID == trackID {
			nextID := 1
			for _, tp := range d.ExamPrepTracks[i].Topics {
				if tp.ID >= nextID {
					nextID = tp.ID + 1
				}
			}
			d.ExamPrepTracks[i].Topics = append(d.ExamPrepTracks[i].Topics, ExamTopic{
				ID:     nextID,
				Title:  title,
				Status: TopicStatusTodo,
			})
			d.ExamPrepTracks[i].UpdatedAt = now
			d.touch(now)
			return nextID, true
		}
	}
	return 0, false
}

func (d *Diary) CycleExamTopicStatus(trackID, topicID int, now time.Time) (string, bool) {
	now = resolveNow(now)
	for i := range d.ExamPrepTracks {
		if d.ExamPrepTracks[i].ID == trackID {
			for j := range d.ExamPrepTracks[i].Topics {
				if d.ExamPrepTracks[i].Topics[j].ID == topicID {
					next := NextTopicStatus(d.ExamPrepTracks[i].Topics[j].Status)
					d.ExamPrepTracks[i].Topics[j].Status = next
					d.ExamPrepTracks[i].UpdatedAt = now
					d.touch(now)
					return next, true
				}
			}
			return "", false
		}
	}
	return "", false
}

func (d *Diary) DeleteExamTopic(trackID, topicID int, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.ExamPrepTracks {
		if d.ExamPrepTracks[i].ID == trackID {
			for j := range d.ExamPrepTracks[i].Topics {
				if d.ExamPrepTracks[i].Topics[j].ID == topicID {
					d.ExamPrepTracks[i].Topics = slices.Delete(d.ExamPrepTracks[i].Topics, j, j+1)
					for k := range d.ReviewCards {
						rc := &d.ReviewCards[k]
						if (rc.ExamTrackID == trackID || rc.SourcePrepTrackID == trackID) && rc.TopicID == topicID {
							rc.TopicID = 0
						}
					}
					d.ExamPrepTracks[i].UpdatedAt = now
					d.touch(now)
					return true
				}
			}
			return false
		}
	}
	return false
}

func sanitizeMockMistakes(in []MockMistake) []MockMistake {
	if len(in) == 0 {
		return nil
	}
	out := make([]MockMistake, 0, len(in))
	for _, ms := range in {
		ms.TopicTitle = strings.TrimSpace(ms.TopicTitle)
		ms.Note = strings.TrimSpace(ms.Note)
		if ms.TopicID < 0 {
			ms.TopicID = 0
		}
		if ms.TopicID == 0 && ms.TopicTitle == "" && ms.Note == "" {
			continue
		}
		out = append(out, ms)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeMockDuration(durMin, durSec int) (int, int) {
	sec := max(0, min(36000, durSec))
	mins := max(0, min(600, durMin))
	if mins == 0 && sec > 0 {
		mins = min(600, (sec+59)/60)
	}
	return mins, sec
}

func (d *Diary) AddMockAttempt(trackID int, in MockAttemptInput, now time.Time) (int, bool) {
	now = resolveNow(now)
	for i := range d.ExamPrepTracks {
		if d.ExamPrepTracks[i].ID == trackID {
			nextID := 1
			for _, mk := range d.ExamPrepTracks[i].Mocks {
				if mk.ID >= nextID {
					nextID = mk.ID + 1
				}
			}
			dateStr := strings.TrimSpace(in.Date)
			if _, err := time.Parse("2006-01-02", dateStr); err != nil {
				dateStr = now.Format("2006-01-02")
			}
			scaled := max(0, min(d.ExamPrepTracks[i].MaxScore, in.ScaledScore))
			durMin, durSec := normalizeMockDuration(in.DurationMin, in.DurationSec)
			d.ExamPrepTracks[i].Mocks = append(d.ExamPrepTracks[i].Mocks, MockAttempt{
				ID:          nextID,
				Date:        dateStr,
				RawScore:    max(0, in.RawScore),
				ScaledScore: scaled,
				DurationMin: durMin,
				DurationSec: durSec,
				Notes:       strings.TrimSpace(in.Notes),
				Mistakes:    sanitizeMockMistakes(in.Mistakes),
				RecordedAt:  now,
			})
			slices.SortFunc(d.ExamPrepTracks[i].Mocks, func(a, b MockAttempt) int {
				if c := cmp.Compare(a.Date, b.Date); c != 0 {
					return c
				}
				return cmp.Compare(a.ID, b.ID)
			})
			d.ExamPrepTracks[i].UpdatedAt = now
			d.touch(now)
			return nextID, true
		}
	}
	return 0, false
}

func (d *Diary) DeleteMockAttempt(trackID, mockID int, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.ExamPrepTracks {
		if d.ExamPrepTracks[i].ID == trackID {
			for j := range d.ExamPrepTracks[i].Mocks {
				if d.ExamPrepTracks[i].Mocks[j].ID == mockID {
					d.ExamPrepTracks[i].Mocks = slices.Delete(d.ExamPrepTracks[i].Mocks, j, j+1)
					for k := range d.ReviewCards {
						if (d.ReviewCards[k].SourcePrepTrackID == trackID || d.ReviewCards[k].ExamTrackID == trackID) && d.ReviewCards[k].SourceMockID == mockID {
							d.ReviewCards[k].SourceMockID = 0
						}
					}
					d.ExamPrepTracks[i].UpdatedAt = now
					d.touch(now)
					return true
				}
			}
			return false
		}
	}
	return false
}
func (d *Diary) UpdateExamTopicTitle(trackID, topicID int, title string, now time.Time) bool {
	title = strings.TrimSpace(title)
	if title == "" {
		return false
	}
	now = resolveNow(now)
	for i := range d.ExamPrepTracks {
		if d.ExamPrepTracks[i].ID == trackID {
			for j := range d.ExamPrepTracks[i].Topics {
				if d.ExamPrepTracks[i].Topics[j].ID == topicID {
					d.ExamPrepTracks[i].Topics[j].Title = title
					d.ExamPrepTracks[i].UpdatedAt = now
					d.touch(now)
					return true
				}
			}
			return false
		}
	}
	return false
}

func (d *Diary) UpdateMockAttempt(trackID, mockID int, in MockAttemptInput, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.ExamPrepTracks {
		if d.ExamPrepTracks[i].ID == trackID {
			for j := range d.ExamPrepTracks[i].Mocks {
				if d.ExamPrepTracks[i].Mocks[j].ID == mockID {
					dateStr := strings.TrimSpace(in.Date)
					if _, err := time.Parse("2006-01-02", dateStr); err == nil {
						d.ExamPrepTracks[i].Mocks[j].Date = dateStr
					}
					d.ExamPrepTracks[i].Mocks[j].RawScore = max(0, in.RawScore)
					d.ExamPrepTracks[i].Mocks[j].ScaledScore = max(0, min(d.ExamPrepTracks[i].MaxScore, in.ScaledScore))
					durMin, durSec := normalizeMockDuration(in.DurationMin, in.DurationSec)
					d.ExamPrepTracks[i].Mocks[j].DurationMin = durMin
					if in.DurationSec > 0 {
						d.ExamPrepTracks[i].Mocks[j].DurationSec = durSec
					}
					d.ExamPrepTracks[i].Mocks[j].Notes = strings.TrimSpace(in.Notes)
					if in.Mistakes != nil {
						d.ExamPrepTracks[i].Mocks[j].Mistakes = sanitizeMockMistakes(in.Mistakes)
					}
					slices.SortFunc(d.ExamPrepTracks[i].Mocks, func(a, b MockAttempt) int {
						if c := cmp.Compare(a.Date, b.Date); c != 0 {
							return c
						}
						return cmp.Compare(a.ID, b.ID)
					})
					d.ExamPrepTracks[i].UpdatedAt = now
					d.touch(now)
					return true
				}
			}
			return false
		}
	}
	return false
}

// ── Spaced Repetition SM-2 Review Cards (Error Journal) ──────────────────────

func (d *Diary) GetReviewCardByID(id int) (ReviewCard, bool) {
	for _, rc := range d.ReviewCards {
		if rc.ID == id {
			return rc, true
		}
	}
	return ReviewCard{}, false
}

func (d *Diary) FilterReviewCards(query string, dueOnly bool, now time.Time) []ReviewCard {
	now = resolveNow(now)
	todayKey := now.Format("2006-01-02")
	year := d.ActiveYear()
	q := strings.ToLower(strings.TrimSpace(query))

	out := make([]ReviewCard, 0, len(d.ReviewCards))
	for _, rc := range d.ReviewCards {
		if rc.AcademicYear != year {
			continue
		}
		if dueOnly && rc.NextReview > todayKey {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(rc.Subject), q) &&
			!strings.Contains(strings.ToLower(rc.Prompt), q) &&
			!strings.Contains(strings.ToLower(rc.Answer), q) &&
			!strings.Contains(strings.ToLower(rc.Deck), q) &&
			!strings.Contains(strings.ToLower(strings.Join(rc.Tags, " ")), q) {
			continue
		}
		out = append(out, rc)
	}
	slices.SortStableFunc(out, func(a, b ReviewCard) int {
		if c := cmp.Compare(a.NextReview, b.NextReview); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

func (d *Diary) DueReviewCount(now time.Time) int {
	return len(d.FilterReviewCards("", true, now))
}

func (d *Diary) AddReviewCard(in ReviewCardInput, now time.Time) int {
	now = resolveNow(now)
	prompt := NormalizeAnkiCloze(strings.TrimSpace(in.Prompt))
	if prompt == "" {
		return 0
	}
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	subj := d.EnsureSubject(year, in.Subject, now)
	trackID := in.ExamTrackID
	if trackID == 0 {
		trackID = in.SourcePrepTrackID
	}
	srcTrackID := in.SourcePrepTrackID
	if srcTrackID == 0 {
		srcTrackID = trackID
	}
	id := d.nextReviewCardID()
	d.ReviewCards = append(d.ReviewCards, ReviewCard{
		ID:                id,
		AcademicYear:      year,
		SubjectID:         subj.ID,
		Subject:           subj.Name,
		Deck:              strings.TrimSpace(in.Deck),
		Tags:              NormalizeTags(in.Tags),
		Prompt:            prompt,
		Answer:            strings.TrimSpace(in.Answer),
		SourceGradeID:     in.SourceGradeID,
		SourceExamID:      in.SourceExamID,
		SourcePrepTrackID: srcTrackID,
		SourceMockID:      in.SourceMockID,
		ExamTrackID:       max(0, trackID),
		TopicID:           max(0, in.TopicID),
		IntervalDays:      0,
		EaseFactor:        DefaultSM2Ease,
		Repetitions:       0,
		Lapses:            0,
		TotalReviews:      0,
		NextReview:        now.Format("2006-01-02"),
		CreatedAt:         now,
		UpdatedAt:         now.UTC(),
	})
	d.touch(now)
	return id
}

func (d *Diary) UpdateReviewCardByID(id int, in ReviewCardInput, now time.Time) bool {
	now = resolveNow(now)
	prompt := NormalizeAnkiCloze(strings.TrimSpace(in.Prompt))
	if prompt == "" {
		return false
	}
	for i := range d.ReviewCards {
		if d.ReviewCards[i].ID == id {
			subj := d.EnsureSubject(d.ReviewCards[i].AcademicYear, in.Subject, now)
			d.ReviewCards[i].SubjectID = subj.ID
			d.ReviewCards[i].Subject = subj.Name
			d.ReviewCards[i].Deck = strings.TrimSpace(in.Deck)
			d.ReviewCards[i].Tags = NormalizeTags(in.Tags)
			d.ReviewCards[i].Prompt = prompt
			d.ReviewCards[i].Answer = strings.TrimSpace(in.Answer)
			if in.ExamTrackID > 0 {
				d.ReviewCards[i].ExamTrackID = in.ExamTrackID
				d.ReviewCards[i].SourcePrepTrackID = in.ExamTrackID
			} else if in.ExamTrackID < 0 {
				d.ReviewCards[i].ExamTrackID = 0
				d.ReviewCards[i].SourcePrepTrackID = 0
			}
			if in.TopicID > 0 {
				d.ReviewCards[i].TopicID = in.TopicID
			} else if in.TopicID < 0 {
				d.ReviewCards[i].TopicID = 0
			}
			d.ReviewCards[i].UpdatedAt = now.UTC()
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) DeleteReviewCardByID(id int, now time.Time) bool {
	for i := range d.ReviewCards {
		if d.ReviewCards[i].ID == id {
			uid := d.ReviewCards[i].SyncUID
			d.ReviewCards = slices.Delete(d.ReviewCards, i, i+1)
			d.RecordTombstoneUID("review_card", id, uid, now)
			d.touch(now)
			return true
		}
	}
	return false
}

// ReviewCardGradeSM2 applies the SM-2 spaced repetition algorithm for rating 1..4
// (1=Again, 2=Hard, 3=Good, 4=Easy) and returns the updated card.
func (d *Diary) ReviewCardGradeSM2(id int, rating int, now time.Time) (ReviewCard, bool) {
	now = resolveNow(now)
	rating = max(1, min(4, rating))
	for i := range d.ReviewCards {
		if d.ReviewCards[i].ID == id {
			c := &d.ReviewCards[i]
			if c.EaseFactor < MinSM2Ease {
				c.EaseFactor = DefaultSM2Ease
			}

			c.TotalReviews++
			switch rating {
			case 1: // Again
				c.Lapses++
				c.Repetitions = 0
				c.IntervalDays = 1
				c.EaseFactor = math.Max(MinSM2Ease, math.Round((c.EaseFactor-0.20)*100)/100)
			case 2: // Hard
				if c.Repetitions == 0 {
					c.IntervalDays = 1
				} else {
					c.IntervalDays = max(1, int(math.Round(float64(c.IntervalDays)*1.2)))
				}
				c.Repetitions++
				c.EaseFactor = math.Max(MinSM2Ease, math.Round((c.EaseFactor-0.15)*100)/100)
			case 3: // Good
				switch c.Repetitions {
				case 0:
					c.IntervalDays = 1
				case 1:
					c.IntervalDays = 6
				default:
					c.IntervalDays = max(c.IntervalDays+1, int(math.Round(float64(c.IntervalDays)*c.EaseFactor)))
				}
				c.Repetitions++
			case 4: // Easy
				switch c.Repetitions {
				case 0:
					c.IntervalDays = 4
				case 1:
					c.IntervalDays = 8
				default:
					c.IntervalDays = max(c.IntervalDays+2, int(math.Round(float64(c.IntervalDays)*c.EaseFactor*1.3)))
				}
				c.Repetitions++
				c.EaseFactor = math.Min(3.50, math.Round((c.EaseFactor+0.15)*100)/100)
			}

			local := now
			loc := resolveLocation(local)
			nextDay := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, c.IntervalDays)
			c.NextReview = nextDay.Format("2006-01-02")
			c.LastReview = now
			c.UpdatedAt = now.UTC()
			d.touch(now)
			return *c, true
		}
	}
	return ReviewCard{}, false
}

// ── Study Sessions (year-scoped) ─────────────────────────────────────────────

// StudyTargetKey identifies a linked HW or Exam for O(1) focus-minute lookups.
type StudyTargetKey struct {
	Kind string
	ID   int
}

func (d *Diary) AddStudySession(in StudySessionInput, now time.Time) int {
	if in.Minutes < 1 || in.Minutes > 600 {
		return 0
	}
	now = resolveNow(now)
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	completedAt := resolveNow(in.CompletedAt)
	targetKind := strings.ToLower(strings.TrimSpace(in.TargetKind))
	targetID := in.TargetID
	targetTitle := strings.TrimSpace(in.TargetTitle)
	if targetKind != TargetKindHW && targetKind != TargetKindExam {
		targetKind = ""
		targetID = 0
		targetTitle = ""
	}
	var subjID int
	var subjName string
	if strings.TrimSpace(in.Subject) != "" {
		s := d.EnsureSubject(year, in.Subject, now)
		subjID, subjName = s.ID, s.Name
	}

	id := d.nextSessionID()
	d.StudySessions = append(d.StudySessions, StudySession{
		ID:           id,
		AcademicYear: year,
		SubjectID:    subjID,
		Subject:      subjName,
		Minutes:      in.Minutes,
		Notes:        strings.TrimSpace(in.Notes),
		TargetKind:   targetKind,
		TargetID:     targetID,
		TargetTitle:  targetTitle,
		CompletedAt:  completedAt,
		UpdatedAt:    now.UTC(),
	})
	d.touch(now)
	return id
}

func (d *Diary) UpdateStudySessionByID(id int, in StudySessionInput, now time.Time) bool {
	if in.Minutes < 1 || in.Minutes > 600 {
		return false
	}
	now = resolveNow(now)
	for i := range d.StudySessions {
		if d.StudySessions[i].ID == id {
			if strings.TrimSpace(in.Subject) != "" {
				s := d.EnsureSubject(d.StudySessions[i].AcademicYear, in.Subject, now)
				d.StudySessions[i].SubjectID = s.ID
				d.StudySessions[i].Subject = s.Name
			} else {
				d.StudySessions[i].SubjectID = 0
				d.StudySessions[i].Subject = ""
			}
			d.StudySessions[i].Minutes = in.Minutes
			d.StudySessions[i].Notes = strings.TrimSpace(in.Notes)
			if !in.CompletedAt.IsZero() {
				d.StudySessions[i].CompletedAt = in.CompletedAt
			}
			d.StudySessions[i].UpdatedAt = now.UTC()
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) DeleteStudySessionByID(id int, now time.Time) bool {
	for i := range d.StudySessions {
		if d.StudySessions[i].ID == id {
			uid := d.StudySessions[i].SyncUID
			d.StudySessions = slices.Delete(d.StudySessions, i, i+1)
			d.RecordTombstoneUID("study_session", id, uid, now)
			d.touch(now)
			return true
		}
	}
	return false
}

func (d *Diary) StudyMinutesByTarget() map[StudyTargetKey]int {
	year := d.ActiveYear()
	out := make(map[StudyTargetKey]int)
	for _, s := range d.StudySessions {
		if s.AcademicYear == year && s.TargetKind != "" && s.TargetID > 0 && s.Minutes > 0 {
			out[StudyTargetKey{Kind: s.TargetKind, ID: s.TargetID}] += s.Minutes
		}
	}
	return out
}

func (d *Diary) StudySessionsOnDate(dateStr, subject string, now ...time.Time) []StudySession {
	year := d.ActiveYear()
	var loc *time.Location
	if len(now) > 0 && !now[0].IsZero() {
		loc = resolveLocation(now[0])
	}
	filterSubj := strings.TrimSpace(subject)
	res := make([]StudySession, 0)
	for _, s := range d.StudySessions {
		if s.AcademicYear != year || s.Minutes <= 0 {
			continue
		}
		if filterSubj != "" && !strings.EqualFold(s.Subject, filterSubj) {
			continue
		}
		ct := s.CompletedAt
		if loc != nil {
			ct = ct.In(loc)
		}
		if ct.Format("2006-01-02") == dateStr {
			res = append(res, s)
		}
	}
	slices.SortStableFunc(res, func(a, b StudySession) int {
		if c := b.CompletedAt.Compare(a.CompletedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return res
}

func (d *Diary) RecentStudySessions(query string) []StudySession {
	year := d.ActiveYear()
	q := strings.ToLower(strings.TrimSpace(query))
	res := make([]StudySession, 0, len(d.StudySessions))
	for _, s := range d.StudySessions {
		if s.AcademicYear != year {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(s.Subject), q) &&
			!strings.Contains(strings.ToLower(s.Notes), q) &&
			!strings.Contains(strings.ToLower(s.TargetTitle), q) {
			continue
		}
		res = append(res, s)
	}
	slices.SortStableFunc(res, func(a, b StudySession) int {
		if !a.CompletedAt.Equal(b.CompletedAt) {
			if a.CompletedAt.After(b.CompletedAt) {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return res
}
