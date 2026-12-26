package domain

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

const (
	ReadingKindBook   = "book"
	ReadingKindCourse = "course"
	ReadingKindNotes  = "notes"
	ReadingKindPDF    = "pdf"

	ReadingStatusActive = "active"
	ReadingStatusDone   = "done"
	ReadingStatusPaused = "paused"

	TimeboxKindHW        = "hw"
	TimeboxKindMilestone = "milestone"
	TimeboxKindExam      = "exam"
	TimeboxKindReview    = "review"
	TimeboxKindReading   = "reading"
)

func normalizeReadingKind(k string) string {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case ReadingKindCourse:
		return ReadingKindCourse
	case ReadingKindNotes:
		return ReadingKindNotes
	case ReadingKindPDF:
		return ReadingKindPDF
	default:
		return ReadingKindBook
	}
}

func normalizeReadingUnit(u string) string {
	switch strings.ToLower(strings.TrimSpace(u)) {
	case "chapters", "chapter", "гл", "главы":
		return "chapters"
	case "lectures", "lecture", "лекции":
		return "lectures"
	case "lessons", "lesson", "уроки":
		return "lessons"
	default:
		return "pages"
	}
}

func normalizeReadingStatus(st string, done, total int) string {
	if done >= total && total > 0 {
		return ReadingStatusDone
	}
	switch strings.ToLower(strings.TrimSpace(st)) {
	case ReadingStatusDone:
		return ReadingStatusDone
	case ReadingStatusPaused:
		return ReadingStatusPaused
	default:
		return ReadingStatusActive
	}
}

func normalizeTimeboxKind(k string) string {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case TimeboxKindMilestone:
		return TimeboxKindMilestone
	case TimeboxKindExam:
		return TimeboxKindExam
	case TimeboxKindReview:
		return TimeboxKindReview
	case TimeboxKindReading:
		return TimeboxKindReading
	default:
		return TimeboxKindHW
	}
}

// ReadingPace holds computed daily pacing metrics for one ReadingItem.
type ReadingPace struct {
	RemainingUnits int     `json:"remaining_units"`
	StudyDaysLeft  int     `json:"study_days_left"`
	UnitsPerDay    float64 `json:"units_per_day"`
	MinutesPerDay  int     `json:"minutes_per_day"`
	ProgressPct    int     `json:"progress_pct"`
	EffectiveDue   string  `json:"effective_due,omitempty"`
	Behind         bool    `json:"behind,omitzero"`
}

// ComputeReadingPace calculates remaining units, study days (excluding holidays and rest_weekdays),
// recommended units/day, and estimated daily minutes for item.
func (d *Diary) ComputeReadingPace(item ReadingItem, now time.Time) ReadingPace {
	now = resolveNow(now)
	loc := resolveLocation(now)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)

	total := max(1, item.TotalUnits)
	done := max(0, min(total, item.CompletedUnits))
	rem := total - done
	pct := (done * 100) / total
	pace := ReadingPace{
		RemainingUnits: rem,
		ProgressPct:    pct,
	}
	if rem == 0 || item.Status == ReadingStatusDone {
		return pace
	}

	dueStr := strings.TrimSpace(item.DueDate)
	if dueStr == "" && item.ExamTrackID > 0 {
		if tr, ok := d.GetExamPrepTrackByID(item.ExamTrackID); ok && tr.ExamDate != "" {
			dueStr = tr.ExamDate
		}
	}
	pace.EffectiveDue = dueStr

	minPerUnit := item.EstMinPerUnit
	if minPerUnit <= 0 {
		switch item.UnitLabel {
		case "chapters":
			minPerUnit = 25
		case "lectures", "lessons":
			minPerUnit = 35
		default:
			minPerUnit = 2
		}
	}

	if dueStr == "" {
		pace.StudyDaysLeft = 0
		pace.UnitsPerDay = float64(min(rem, 5))
		pace.MinutesPerDay = max(10, min(90, int(math.Round(pace.UnitsPerDay*float64(minPerUnit)))))
		return pace
	}

	dueTime, err := time.ParseInLocation("2006-01-02", dueStr, loc)
	if err != nil {
		return pace
	}
	if dueTime.Before(today) {
		pace.Behind = true
		pace.StudyDaysLeft = 1
		pace.UnitsPerDay = float64(rem)
		pace.MinutesPerDay = max(15, min(180, rem*minPerUnit))
		return pace
	}

	year := d.ActiveYear()
	studyDays := 0
	for cur := today; !cur.After(dueTime); cur = cur.AddDate(0, 0, 1) {
		if _, isHol := d.IsHolidayDate(year, cur.Format("2006-01-02")); isHol {
			continue
		}
		wd := (int(cur.Weekday()) + 6) % 7 // Mon=0..Sun=6
		if slices.Contains(d.Settings.RestWeekdays, wd) {
			continue
		}
		studyDays++
	}
	if studyDays == 0 {
		studyDays = 1
	}
	upd := float64(rem) / float64(studyDays)
	if math.IsNaN(upd) || math.IsInf(upd, 0) {
		upd = 1
	}
	pace.StudyDaysLeft = studyDays
	pace.UnitsPerDay = math.Round(upd*10) / 10
	pace.MinutesPerDay = max(5, min(180, int(math.Ceil(upd))*minPerUnit))
	if pace.UnitsPerDay > 30 && item.UnitLabel == "pages" {
		pace.Behind = true
	}
	return pace
}

// FilterReadingItems returns active-year reading items sorted active-first then due date.
func (d *Diary) FilterReadingItems(statusFilter, query string) []ReadingItem {
	year := d.ActiveYear()
	sf := strings.ToLower(strings.TrimSpace(statusFilter))
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]ReadingItem, 0, len(d.ReadingItems))
	for _, r := range d.ReadingItems {
		if r.AcademicYear != year {
			continue
		}
		if sf != "" && sf != "all" && r.Status != sf {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(r.Title), q) &&
			!strings.Contains(strings.ToLower(r.Subject), q) &&
			!strings.Contains(strings.ToLower(r.Notes), q) {
			continue
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b ReadingItem) int {
		rank := func(s string) int {
			switch s {
			case ReadingStatusActive:
				return 0
			case ReadingStatusPaused:
				return 1
			default:
				return 2
			}
		}
		if c := cmp.Compare(rank(a.Status), rank(b.Status)); c != 0 {
			return c
		}
		if a.DueDate != b.DueDate {
			if a.DueDate == "" {
				return 1
			}
			if b.DueDate == "" {
				return -1
			}
			return cmp.Compare(a.DueDate, b.DueDate)
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

func (d *Diary) GetReadingItemByID(id int) (ReadingItem, bool) {
	for _, r := range d.ReadingItems {
		if r.ID == id {
			return r, true
		}
	}
	return ReadingItem{}, false
}

func (d *Diary) AddReadingItem(in ReadingItemInput, now time.Time) int {
	now = resolveNow(now)
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return 0
	}
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	total := max(1, in.TotalUnits)
	done := max(0, min(total, in.CompletedUnits))
	due := strings.TrimSpace(in.DueDate)
	if due != "" {
		if _, err := time.Parse("2006-01-02", due); err != nil {
			due = ""
		}
	}
	subj := strings.TrimSpace(in.Subject)
	if subj != "" {
		subj = d.EnsureSubject(year, subj, now).Name
	}
	id := d.nextReadingItemID()
	d.ReadingItems = append(d.ReadingItems, ReadingItem{
		ID:             id,
		AcademicYear:   year,
		Subject:        subj,
		Title:          title,
		Kind:           normalizeReadingKind(in.Kind),
		UnitLabel:      normalizeReadingUnit(in.UnitLabel),
		TotalUnits:     total,
		CompletedUnits: done,
		DueDate:        due,
		ExamTrackID:    max(0, in.ExamTrackID),
		EstMinPerUnit:  max(0, min(300, in.EstMinPerUnit)),
		Status:         normalizeReadingStatus(in.Status, done, total),
		Link:           strings.TrimSpace(in.Link),
		Notes:          strings.TrimSpace(in.Notes),
		UpdatedAt:      now.UTC(),
	})
	d.touch(now)
	return id
}

func (d *Diary) UpdateReadingItemByID(id int, in ReadingItemInput, now time.Time) bool {
	now = resolveNow(now)
	year := d.ActiveYear()
	for i := range d.ReadingItems {
		if d.ReadingItems[i].ID != id || d.ReadingItems[i].AcademicYear != year {
			continue
		}
		if title := strings.TrimSpace(in.Title); title != "" {
			d.ReadingItems[i].Title = title
		}
		if subj := strings.TrimSpace(in.Subject); subj != "" {
			d.ReadingItems[i].Subject = d.EnsureSubject(year, subj, now).Name
		}
		if in.Kind != "" {
			d.ReadingItems[i].Kind = normalizeReadingKind(in.Kind)
		}
		if in.UnitLabel != "" {
			d.ReadingItems[i].UnitLabel = normalizeReadingUnit(in.UnitLabel)
		}
		if in.TotalUnits > 0 {
			d.ReadingItems[i].TotalUnits = in.TotalUnits
		}
		d.ReadingItems[i].CompletedUnits = max(0, min(d.ReadingItems[i].TotalUnits, in.CompletedUnits))
		if due := strings.TrimSpace(in.DueDate); due == "" {
			d.ReadingItems[i].DueDate = ""
		} else if _, err := time.Parse("2006-01-02", due); err == nil {
			d.ReadingItems[i].DueDate = due
		}
		d.ReadingItems[i].ExamTrackID = max(0, in.ExamTrackID)
		d.ReadingItems[i].EstMinPerUnit = max(0, min(300, in.EstMinPerUnit))
		d.ReadingItems[i].Status = normalizeReadingStatus(in.Status, d.ReadingItems[i].CompletedUnits, d.ReadingItems[i].TotalUnits)
		d.ReadingItems[i].Link = strings.TrimSpace(in.Link)
		d.ReadingItems[i].Notes = strings.TrimSpace(in.Notes)
		d.ReadingItems[i].UpdatedAt = now.UTC()
		d.touch(now)
		return true
	}
	return false
}

// AdjustReadingProgress increments (or decrements) CompletedUnits for an active-year ReadingItem.
func (d *Diary) AdjustReadingProgress(id, delta int, now time.Time) (ReadingItem, bool) {
	now = resolveNow(now)
	year := d.ActiveYear()
	for i := range d.ReadingItems {
		if d.ReadingItems[i].ID != id || d.ReadingItems[i].AcademicYear != year {
			continue
		}
		r := &d.ReadingItems[i]
		r.CompletedUnits = max(0, min(r.TotalUnits, r.CompletedUnits+delta))
		if r.CompletedUnits >= r.TotalUnits {
			r.Status = ReadingStatusDone
		} else if r.Status == ReadingStatusDone {
			r.Status = ReadingStatusActive
		}
		r.UpdatedAt = now.UTC()
		d.touch(now)
		return *r, true
	}
	return ReadingItem{}, false
}

func (d *Diary) DeleteReadingItemByID(id int, now time.Time) bool {
	year := d.ActiveYear()
	for i := range d.ReadingItems {
		if d.ReadingItems[i].ID == id && d.ReadingItems[i].AcademicYear == year {
			uid := d.ReadingItems[i].SyncUID
			d.ReadingItems = slices.Delete(d.ReadingItems, i, i+1)
			d.RecordTombstoneUID("reading_item", id, uid, now)
			d.touch(now)
			return true
		}
	}
	return false
}

// ── Pinned Timeboxes CRUD (year-scoped) ──────────────────────────────────────

func (d *Diary) PinnedTimeboxesForDate(dateStr string) []PinnedTimebox {
	year := d.ActiveYear()
	var out []PinnedTimebox
	for _, p := range d.PinnedTimeboxes {
		if p.AcademicYear == year && (dateStr == "" || p.Date == dateStr) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b PinnedTimebox) int {
		if c := cmp.Compare(a.Date, b.Date); c != 0 {
			return c
		}
		if c := cmp.Compare(a.StartMin, b.StartMin); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

func (d *Diary) AddPinnedTimebox(in PinnedTimeboxInput, now time.Time) (int, bool) {
	now = resolveNow(now)
	dateStr := strings.TrimSpace(in.Date)
	if _, err := time.Parse("2006-01-02", dateStr); err != nil {
		return 0, false
	}
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	startMin := max(0, min(1439, in.StartMin))
	// Snap to 15-minute grid.
	startMin = (startMin / 15) * 15
	durMin := max(15, min(720, in.DurationMin))
	id := d.nextPinnedTimeboxID()
	d.PinnedTimeboxes = append(d.PinnedTimeboxes, PinnedTimebox{
		ID:           id,
		AcademicYear: year,
		Date:         dateStr,
		StartMin:     startMin,
		DurationMin:  durMin,
		Kind:         normalizeTimeboxKind(in.Kind),
		RefID:        max(0, in.RefID),
		Subject:      strings.TrimSpace(in.Subject),
		Title:        strings.TrimSpace(in.Title),
		UpdatedAt:    now.UTC(),
	})
	d.touch(now)
	return id, true
}

func (d *Diary) UpdatePinnedTimeboxByID(id int, in PinnedTimeboxInput, now time.Time) bool {
	now = resolveNow(now)
	year := d.ActiveYear()
	for i := range d.PinnedTimeboxes {
		if d.PinnedTimeboxes[i].ID != id || d.PinnedTimeboxes[i].AcademicYear != year {
			continue
		}
		p := &d.PinnedTimeboxes[i]
		if dateStr := strings.TrimSpace(in.Date); dateStr != "" {
			if _, err := time.Parse("2006-01-02", dateStr); err == nil {
				p.Date = dateStr
			}
		}
		if in.StartMin >= 0 && in.StartMin < 1440 {
			p.StartMin = (in.StartMin / 15) * 15
		}
		if in.DurationMin >= 15 && in.DurationMin <= 720 {
			p.DurationMin = in.DurationMin
		}
		if in.Kind != "" {
			p.Kind = normalizeTimeboxKind(in.Kind)
		}
		if strings.TrimSpace(in.Subject) != "" {
			p.Subject = strings.TrimSpace(in.Subject)
		}
		if strings.TrimSpace(in.Title) != "" {
			p.Title = strings.TrimSpace(in.Title)
		}
		p.UpdatedAt = now.UTC()
		d.touch(now)
		return true
	}
	return false
}

func (d *Diary) DeletePinnedTimeboxByID(id int, now time.Time) bool {
	year := d.ActiveYear()
	for i := range d.PinnedTimeboxes {
		if d.PinnedTimeboxes[i].ID == id && d.PinnedTimeboxes[i].AcademicYear == year {
			uid := d.PinnedTimeboxes[i].SyncUID
			d.PinnedTimeboxes = slices.Delete(d.PinnedTimeboxes, i, i+1)
			d.RecordTombstoneUID("pinned_timebox", id, uid, now)
			d.touch(now)
			return true
		}
	}
	return false
}
