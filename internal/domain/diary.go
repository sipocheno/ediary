package domain

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
)

type idCounters struct {
	subject       int
	grade         int
	remark        int
	attendance    int
	hw            int
	lesson        int
	exam          int
	session       int
	holiday       int
	override      int
	prepTrack     int
	reviewCard    int
	weeklyReview  int
	readingItem   int
	pinnedTimebox int
	finalGrade    int
	activity      int
}

// Diary is the root aggregate holding all academic years, canonical subject directory,
// year-scoped operational records, exam prep tracks, SM-2 review cards, and settings.
type Diary struct {
	SchemaVersion     int                `json:"schema_version"`
	Owner             string             `json:"owner"`
	Settings          Settings           `json:"settings"`
	ActiveTimer       *TimerState        `json:"active_timer,omitempty"`
	Years             []YearConfig       `json:"years"`
	Subjects          []Subject          `json:"subjects,omitempty"`
	PeriodRanges      []PeriodRange      `json:"period_ranges,omitempty"`
	Holidays          []Holiday          `json:"holidays,omitempty"`
	UpdatedAt         time.Time          `json:"updated_at"`
	Grades            []Grade            `json:"grades"`
	Remarks           []Remark           `json:"remarks,omitempty"`
	Attendance        []Attendance       `json:"attendance,omitempty"`
	Homeworks         []Homework         `json:"homeworks"`
	Schedule          []Lesson           `json:"schedule"`
	ScheduleOverrides []ScheduleOverride `json:"schedule_overrides,omitempty"`
	BellSchedule      []BellSlot         `json:"bell_schedule,omitempty"`
	Activities        []Activity         `json:"activities,omitempty"`
	Exams             []Exam             `json:"exams"`
	ExamPrepTracks    []ExamPrepTrack    `json:"exam_prep_tracks,omitempty"`
	ReviewCards       []ReviewCard       `json:"review_cards,omitempty"`
	StudySessions     []StudySession     `json:"study_sessions,omitempty"`
	FinalGrades       []FinalGrade       `json:"final_grades,omitempty"`
	PeriodSnapshots   []PeriodSnapshot   `json:"period_snapshots,omitempty"`
	WeeklyReviews     []WeeklyReview     `json:"weekly_reviews,omitempty"`
	ReadingItems      []ReadingItem      `json:"reading_items,omitempty"`
	PinnedTimeboxes   []PinnedTimebox    `json:"pinned_timeboxes,omitempty"`
	Tombstones        []SyncTombstone    `json:"tombstones,omitempty"`

	// Process-local state (never serialized into SQLite/JSON).
	viewYear    string
	mutationSeq uint64
	ids         idCounters
}

// MutationSeq returns a monotonically increasing in-memory mutation counter used by viewCache.
func (d *Diary) MutationSeq() uint64 {
	if d == nil {
		return 0
	}
	return d.mutationSeq
}

func (d *Diary) touch(now time.Time) {
	d.UpdatedAt = resolveNow(now)
	d.mutationSeq++
}

// RecordTombstone logs a deleted entity for deterministic LWW multi-device sync.
// Automatically attaches the matching entity's SyncUID when present in the diary.
func (d *Diary) RecordTombstone(entityType string, id int, now time.Time) {
	if d == nil || id <= 0 {
		return
	}
	d.RecordTombstoneUID(entityType, id, d.findSyncUID(entityType, id), now)
}

// RecordTombstoneUID logs a deleted entity with an explicit SyncUID for collision-free LWW sync.
func (d *Diary) RecordTombstoneUID(entityType string, id int, uid string, now time.Time) {
	if d == nil || (id <= 0 && strings.TrimSpace(uid) == "") {
		return
	}
	et := strings.ToLower(strings.TrimSpace(entityType))
	if et == "" {
		return
	}
	uid = strings.TrimSpace(uid)
	ts := resolveNow(now).UTC()
	for i := range d.Tombstones {
		match := false
		if uid != "" && d.Tombstones[i].EntityUID != "" {
			match = d.Tombstones[i].EntityType == et && d.Tombstones[i].EntityUID == uid
		} else {
			match = d.Tombstones[i].EntityType == et && d.Tombstones[i].EntityID == id && d.Tombstones[i].EntityUID == uid
		}
		if match {
			if ts.After(d.Tombstones[i].DeletedAt) {
				d.Tombstones[i].DeletedAt = ts
			}
			return
		}
	}
	d.Tombstones = append(d.Tombstones, SyncTombstone{
		EntityType: et,
		EntityID:   id,
		EntityUID:  uid,
		DeletedAt:  ts,
	})
}

func (d *Diary) findSyncUID(entityType string, id int) string {
	switch strings.ToLower(strings.TrimSpace(entityType)) {
	case "grade":
		for _, x := range d.Grades {
			if x.ID == id {
				return x.SyncUID
			}
		}
	case "final_grade":
		for _, x := range d.FinalGrades {
			if x.ID == id {
				return x.SyncUID
			}
		}
	case "remark":
		for _, x := range d.Remarks {
			if x.ID == id {
				return x.SyncUID
			}
		}
	case "attendance":
		for _, x := range d.Attendance {
			if x.ID == id {
				return x.SyncUID
			}
		}
	case "homework":
		for _, x := range d.Homeworks {
			if x.ID == id {
				return x.SyncUID
			}
		}
	case "lesson":
		for _, x := range d.Schedule {
			if x.ID == id {
				return x.SyncUID
			}
		}
	case "activity":
		for _, x := range d.Activities {
			if x.ID == id {
				return x.SyncUID
			}
		}
	case "exam":
		for _, x := range d.Exams {
			if x.ID == id {
				return x.SyncUID
			}
		}
	case "review_card":
		for _, x := range d.ReviewCards {
			if x.ID == id {
				return x.SyncUID
			}
		}
	case "study_session":
		for _, x := range d.StudySessions {
			if x.ID == id {
				return x.SyncUID
			}
		}
	case "weekly_review":
		for _, x := range d.WeeklyReviews {
			if x.ID == id {
				return x.SyncUID
			}
		}
	case "reading_item":
		for _, x := range d.ReadingItems {
			if x.ID == id {
				return x.SyncUID
			}
		}
	case "pinned_timebox":
		for _, x := range d.PinnedTimeboxes {
			if x.ID == id {
				return x.SyncUID
			}
		}
	}
	return ""
}

// NewEmptyDiary creates a clean personal diary initialized with the user's chosen settings and default bells.
func NewEmptyDiary(owner string, cfg Settings, yc YearConfig, now time.Time) *Diary {
	now = resolveNow(now)
	cfg.Normalize(now)
	if strings.TrimSpace(yc.Year) == "" {
		yc.Year = cfg.OperationalYear
	}
	yc.Normalize(now)
	cfg.OperationalYear = yc.Year

	owner = strings.TrimSpace(owner)
	if owner == "" {
		if cfg.Language == "ru" {
			owner = "Ученик"
		} else {
			owner = "Student"
		}
	}
	d := &Diary{
		SchemaVersion: CurrentSchemaVersion,
		Owner:         owner,
		Settings:      cfg,
		Years:         []YearConfig{yc},
		UpdatedAt:     now,
		BellSchedule:  DefaultBellSchedule(yc.Year),
	}
	d.Normalize(now)
	return d
}

// Clone creates a deep copy of the diary for immutable snapshots.
func (d *Diary) Clone() *Diary {
	if d == nil {
		return nil
	}
	cp := *d
	cp.Settings.RestWeekdays = slices.Clone(d.Settings.RestWeekdays)
	if d.ActiveTimer != nil {
		ts := *d.ActiveTimer
		cp.ActiveTimer = &ts
	}
	cp.Years = slices.Clone(d.Years)
	cp.PeriodRanges = slices.Clone(d.PeriodRanges)
	cp.Holidays = slices.Clone(d.Holidays)
	cp.Grades = slices.Clone(d.Grades)
	cp.Remarks = slices.Clone(d.Remarks)
	cp.Attendance = slices.Clone(d.Attendance)
	cp.Schedule = slices.Clone(d.Schedule)
	cp.ScheduleOverrides = slices.Clone(d.ScheduleOverrides)
	cp.BellSchedule = slices.Clone(d.BellSchedule)
	cp.Activities = slices.Clone(d.Activities)
	cp.Exams = slices.Clone(d.Exams)
	if len(d.ReviewCards) > 0 {
		cp.ReviewCards = make([]ReviewCard, len(d.ReviewCards))
		for i, rc := range d.ReviewCards {
			rc.Tags = slices.Clone(rc.Tags)
			cp.ReviewCards[i] = rc
		}
	}
	cp.StudySessions = slices.Clone(d.StudySessions)
	cp.FinalGrades = slices.Clone(d.FinalGrades)
	cp.WeeklyReviews = slices.Clone(d.WeeklyReviews)
	cp.ReadingItems = slices.Clone(d.ReadingItems)
	cp.PinnedTimeboxes = slices.Clone(d.PinnedTimeboxes)
	cp.Tombstones = slices.Clone(d.Tombstones)

	if len(d.Subjects) > 0 {
		cp.Subjects = make([]Subject, len(d.Subjects))
		for i, s := range d.Subjects {
			s.CategoryWeights = maps.Clone(s.CategoryWeights)
			s.Checkpoints = slices.Clone(s.Checkpoints)
			cp.Subjects[i] = s
		}
	}
	if len(d.Homeworks) > 0 {
		cp.Homeworks = make([]Homework, len(d.Homeworks))
		for i, h := range d.Homeworks {
			h.Tags = slices.Clone(h.Tags)
			h.Subtasks = slices.Clone(h.Subtasks)
			cp.Homeworks[i] = h
		}
	}
	if len(d.ExamPrepTracks) > 0 {
		cp.ExamPrepTracks = make([]ExamPrepTrack, len(d.ExamPrepTracks))
		for i, tr := range d.ExamPrepTracks {
			tr.Topics = slices.Clone(tr.Topics)
			if len(tr.Mocks) > 0 {
				tr.Mocks = make([]MockAttempt, len(tr.Mocks))
				for j, mk := range d.ExamPrepTracks[i].Mocks {
					mk.Mistakes = slices.Clone(mk.Mistakes)
					tr.Mocks[j] = mk
				}
			}
			cp.ExamPrepTracks[i] = tr
		}
	}
	if len(d.PeriodSnapshots) > 0 {
		cp.PeriodSnapshots = make([]PeriodSnapshot, len(d.PeriodSnapshots))
		for i, snap := range d.PeriodSnapshots {
			snap.Subjects = slices.Clone(snap.Subjects)
			snap.Buckets = slices.Clone(snap.Buckets)
			cp.PeriodSnapshots[i] = snap
		}
	}
	return &cp
}

func nextIDFrom[T any](counter *int, slice []T, getID func(T) int) int {
	if *counter <= 0 {
		*counter = 1
		for _, item := range slice {
			if id := getID(item); id >= *counter {
				*counter = id + 1
			}
		}
	}
	id := *counter
	*counter++
	return id
}

func (d *Diary) nextSubjectID() int {
	return nextIDFrom(&d.ids.subject, d.Subjects, func(s Subject) int { return s.ID })
}
func (d *Diary) nextGradeID() int {
	return nextIDFrom(&d.ids.grade, d.Grades, func(g Grade) int { return g.ID })
}
func (d *Diary) nextRemarkID() int {
	return nextIDFrom(&d.ids.remark, d.Remarks, func(r Remark) int { return r.ID })
}
func (d *Diary) nextAttendanceID() int {
	return nextIDFrom(&d.ids.attendance, d.Attendance, func(a Attendance) int { return a.ID })
}
func (d *Diary) nextHWID() int {
	return nextIDFrom(&d.ids.hw, d.Homeworks, func(h Homework) int { return h.ID })
}
func (d *Diary) nextLessonID() int {
	return nextIDFrom(&d.ids.lesson, d.Schedule, func(l Lesson) int { return l.ID })
}
func (d *Diary) nextExamID() int {
	return nextIDFrom(&d.ids.exam, d.Exams, func(e Exam) int { return e.ID })
}
func (d *Diary) nextSessionID() int {
	return nextIDFrom(&d.ids.session, d.StudySessions, func(s StudySession) int { return s.ID })
}
func (d *Diary) nextHolidayID() int {
	return nextIDFrom(&d.ids.holiday, d.Holidays, func(h Holiday) int { return h.ID })
}
func (d *Diary) nextOverrideID() int {
	return nextIDFrom(&d.ids.override, d.ScheduleOverrides, func(o ScheduleOverride) int { return o.ID })
}
func (d *Diary) nextPrepTrackID() int {
	return nextIDFrom(&d.ids.prepTrack, d.ExamPrepTracks, func(t ExamPrepTrack) int { return t.ID })
}
func (d *Diary) nextReviewCardID() int {
	return nextIDFrom(&d.ids.reviewCard, d.ReviewCards, func(c ReviewCard) int { return c.ID })
}
func (d *Diary) nextWeeklyReviewID() int {
	return nextIDFrom(&d.ids.weeklyReview, d.WeeklyReviews, func(w WeeklyReview) int { return w.ID })
}
func (d *Diary) nextReadingItemID() int {
	return nextIDFrom(&d.ids.readingItem, d.ReadingItems, func(r ReadingItem) int { return r.ID })
}
func (d *Diary) nextPinnedTimeboxID() int {
	return nextIDFrom(&d.ids.pinnedTimebox, d.PinnedTimeboxes, func(p PinnedTimebox) int { return p.ID })
}

func cleanCategoryWeightsMap(m map[string]float64) map[string]float64 {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]float64, len(m))
	for k, v := range m {
		cat := NormalizeGradeCategory(k)
		if cat == GradeCatNone || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			continue
		}
		out[cat] = math.Round(v*100) / 100
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Normalize enforces non-destructive data invariants: valid configs, canonical Subject directory
// links, unique positive IDs, and consistent year registration — without clamping existing grade values.
func (d *Diary) Normalize(now time.Time) {
	now = resolveNow(now)
	d.SchemaVersion = CurrentSchemaVersion
	d.Settings.Normalize(now)

	if strings.TrimSpace(d.Owner) == "" {
		if d.Settings.Language == "ru" {
			d.Owner = "Ученик"
		} else {
			d.Owner = "Student"
		}
	}

	if d.ActiveTimer != nil && !d.ActiveTimer.Running && d.ActiveTimer.RemainingSec <= 0 {
		d.ActiveTimer = nil
	}

	opYear := d.Settings.OperationalYear

	yearMap := make(map[string]YearConfig, len(d.Years)+2)
	for _, yc := range d.Years {
		if strings.TrimSpace(yc.Year) == "" {
			continue
		}
		yc.Normalize(now)
		yearMap[yc.Year] = yc
	}
	ensureYear := func(y string) string {
		if strings.TrimSpace(y) == "" {
			y = opYear
		}
		norm := NormalizeAcademicYear(y, now)
		if _, ok := yearMap[norm]; !ok {
			yearMap[norm] = DefaultYearConfig(norm)
		}
		return norm
	}
	ensureYear(opYear)

	// 1. Canonical Subjects directory (scoped per academic year, case-insensitive uniqueness).
	type subjLookupKey struct {
		year    string
		nameLow string
	}
	maxSubjID := 0
	for _, s := range d.Subjects {
		if s.ID > maxSubjID {
			maxSubjID = s.ID
		}
	}
	d.ids.subject = max(d.ids.subject, maxSubjID+1)
	seenSubjIDs := make(map[int]struct{}, len(d.Subjects))
	subjByKey := make(map[subjLookupKey]Subject, len(d.Subjects)+16)
	subjByID := make(map[int]Subject, len(d.Subjects)+16)

	for _, s := range d.Subjects {
		s.Name = strings.TrimSpace(s.Name)
		if s.Name == "" {
			continue
		}
		s.AcademicYear = ensureYear(s.AcademicYear)
		s.Teacher = strings.TrimSpace(s.Teacher)
		s.Color = strings.TrimSpace(s.Color)
		s.Notes = strings.TrimSpace(s.Notes)
		s.Credits = NormalizeCredits(s.Credits)
		if s.TargetGrade100 < 0 {
			s.TargetGrade100 = 0
		}
		s.SyllabusMode = NormalizeSyllabusMode(s.SyllabusMode)
		s.CategoryWeights = cleanCategoryWeightsMap(s.CategoryWeights)
		s.DropLowest = max(0, min(10, s.DropLowest))
		if s.AttestationType != "" {
			s.AttestationType = NormalizeAttestationType(s.AttestationType)
		}
		if s.MaxPoints < 0 {
			s.MaxPoints = 0
		}
		if s.RetakesCount < 0 {
			s.RetakesCount = 0
		}
		s.SessionDate = strings.TrimSpace(s.SessionDate)
		s.SessionRoom = strings.TrimSpace(s.SessionRoom)
		if s.UpdatedAt.IsZero() {
			s.UpdatedAt = now
		}
		k := subjLookupKey{year: s.AcademicYear, nameLow: strings.ToLower(s.Name)}
		if _, dupName := subjByKey[k]; dupName {
			continue
		}
		if s.ID <= 0 {
			s.ID = d.nextSubjectID()
		} else if _, dupID := seenSubjIDs[s.ID]; dupID {
			s.ID = d.nextSubjectID()
		}
		seenSubjIDs[s.ID] = struct{}{}
		subjByKey[k] = s
		subjByID[s.ID] = s
	}

	resolveSubj := func(year string, id int, name string) (int, string) {
		name = strings.TrimSpace(name)
		if id > 0 {
			if existing, ok := subjByID[id]; ok && existing.AcademicYear == year {
				if name == "" || strings.EqualFold(existing.Name, name) {
					return existing.ID, existing.Name
				}
			}
		}
		if name == "" {
			return 0, ""
		}
		k := subjLookupKey{year: year, nameLow: strings.ToLower(name)}
		if existing, ok := subjByKey[k]; ok {
			return existing.ID, existing.Name
		}
		created := Subject{
			ID:           d.nextSubjectID(),
			AcademicYear: year,
			Name:         name,
			SyllabusMode: SyllabusModePoints,
			UpdatedAt:    now,
		}
		seenSubjIDs[created.ID] = struct{}{}
		subjByKey[k] = created
		subjByID[created.ID] = created
		return created.ID, created.Name
	}

	// 2. PeriodRanges
	type prKey struct {
		year   string
		period int
	}
	prMap := make(map[prKey]PeriodRange, len(d.PeriodRanges))
	for _, pr := range d.PeriodRanges {
		if pr.Period < 1 || pr.Period > 4 {
			continue
		}
		pr.AcademicYear = ensureYear(pr.AcademicYear)
		pr.StartDate = strings.TrimSpace(pr.StartDate)
		pr.EndDate = strings.TrimSpace(pr.EndDate)
		if _, err1 := time.Parse("2006-01-02", pr.StartDate); err1 != nil {
			continue
		}
		if _, err2 := time.Parse("2006-01-02", pr.EndDate); err2 != nil || pr.EndDate < pr.StartDate {
			continue
		}
		prMap[prKey{year: pr.AcademicYear, period: pr.Period}] = pr
	}
	if len(prMap) > 0 {
		d.PeriodRanges = make([]PeriodRange, 0, len(prMap))
		for _, pr := range prMap {
			d.PeriodRanges = append(d.PeriodRanges, pr)
		}
		slices.SortFunc(d.PeriodRanges, func(a, b PeriodRange) int {
			if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
				return c
			}
			return cmp.Compare(a.Period, b.Period)
		})
	} else {
		d.PeriodRanges = nil
	}

	// 3. Holidays
	maxHolID := 0
	for _, h := range d.Holidays {
		if h.ID > maxHolID {
			maxHolID = h.ID
		}
	}
	d.ids.holiday = max(d.ids.holiday, maxHolID+1)
	seenHolIDs := make(map[int]struct{}, len(d.Holidays))
	cleanHolidays := make([]Holiday, 0, len(d.Holidays))
	for _, h := range d.Holidays {
		h.Name = strings.TrimSpace(h.Name)
		h.StartDate = strings.TrimSpace(h.StartDate)
		h.EndDate = strings.TrimSpace(h.EndDate)
		if h.Name == "" {
			continue
		}
		if _, err1 := time.Parse("2006-01-02", h.StartDate); err1 != nil {
			continue
		}
		if _, err2 := time.Parse("2006-01-02", h.EndDate); err2 != nil || h.EndDate < h.StartDate {
			continue
		}
		h.AcademicYear = ensureYear(h.AcademicYear)
		if h.ID <= 0 {
			h.ID = d.nextHolidayID()
		} else if _, dup := seenHolIDs[h.ID]; dup {
			h.ID = d.nextHolidayID()
		}
		seenHolIDs[h.ID] = struct{}{}
		cleanHolidays = append(cleanHolidays, h)
	}
	slices.SortFunc(cleanHolidays, func(a, b Holiday) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		if c := cmp.Compare(a.StartDate, b.StartDate); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	d.Holidays = cleanHolidays

	// 4. Grades
	maxGradeID := 0
	for _, g := range d.Grades {
		if g.ID > maxGradeID {
			maxGradeID = g.ID
		}
	}
	d.ids.grade = max(d.ids.grade, maxGradeID+1)
	seenGradeIDs := make(map[int]struct{}, len(d.Grades))
	cleanGrades := make([]Grade, 0, len(d.Grades))
	for _, g := range d.Grades {
		g.AcademicYear = ensureYear(g.AcademicYear)
		g.SubjectID, g.Subject = resolveSubj(g.AcademicYear, g.SubjectID, g.Subject)
		if g.Subject == "" {
			continue
		}
		g.Category = NormalizeGradeCategory(g.Category)
		g.Comment = strings.TrimSpace(g.Comment)
		g.Weight = NormalizeWeight(g.Weight)
		if g.Period < 1 {
			g.Period = 1
		}
		if g.Value100 < 0 {
			g.Value100 = 0
		}
		if g.Date.IsZero() {
			g.Date = now
		}
		if g.ID <= 0 {
			g.ID = d.nextGradeID()
		} else if _, dup := seenGradeIDs[g.ID]; dup {
			g.ID = d.nextGradeID()
		}
		seenGradeIDs[g.ID] = struct{}{}
		cleanGrades = append(cleanGrades, g)
	}
	d.Grades = cleanGrades

	// 5. Remarks
	maxRemarkID := 0
	for _, r := range d.Remarks {
		if r.ID > maxRemarkID {
			maxRemarkID = r.ID
		}
	}
	d.ids.remark = max(d.ids.remark, maxRemarkID+1)
	seenRemarkIDs := make(map[int]struct{}, len(d.Remarks))
	cleanRemarks := make([]Remark, 0, len(d.Remarks))
	for _, r := range d.Remarks {
		r.AcademicYear = ensureYear(r.AcademicYear)
		r.SubjectID, r.Subject = resolveSubj(r.AcademicYear, r.SubjectID, r.Subject)
		r.Text = strings.TrimSpace(r.Text)
		if r.Subject == "" && r.Text == "" {
			continue
		}
		if r.Period < 1 {
			r.Period = 1
		}
		if r.Date.IsZero() {
			r.Date = now
		}
		if r.ID <= 0 {
			r.ID = d.nextRemarkID()
		} else if _, dup := seenRemarkIDs[r.ID]; dup {
			r.ID = d.nextRemarkID()
		}
		seenRemarkIDs[r.ID] = struct{}{}
		cleanRemarks = append(cleanRemarks, r)
	}
	d.Remarks = cleanRemarks

	// 6. Attendance
	maxAttID := 0
	for _, a := range d.Attendance {
		if a.ID > maxAttID {
			maxAttID = a.ID
		}
	}
	d.ids.attendance = max(d.ids.attendance, maxAttID+1)
	seenAttIDs := make(map[int]struct{}, len(d.Attendance))
	cleanAtt := make([]Attendance, 0, len(d.Attendance))
	for _, a := range d.Attendance {
		a.AcademicYear = ensureYear(a.AcademicYear)
		a.SubjectID, a.Subject = resolveSubj(a.AcademicYear, a.SubjectID, a.Subject)
		a.Reason = strings.TrimSpace(a.Reason)
		if a.Subject == "" {
			continue
		}
		a.Kind = NormalizeAttendanceKind(a.Kind)
		a.Lessons = max(1, min(10, a.Lessons))
		if a.Date.IsZero() {
			a.Date = now
		}
		if a.Period < 1 {
			a.Period = DefaultPeriod(a.Date, yearMap[a.AcademicYear].PeriodMode)
		}
		if a.ID <= 0 {
			a.ID = d.nextAttendanceID()
		} else if _, dup := seenAttIDs[a.ID]; dup {
			a.ID = d.nextAttendanceID()
		}
		seenAttIDs[a.ID] = struct{}{}
		cleanAtt = append(cleanAtt, a)
	}
	d.Attendance = cleanAtt

	// 7. Homeworks & Subtasks
	maxHWID := 0
	for _, h := range d.Homeworks {
		if h.ID > maxHWID {
			maxHWID = h.ID
		}
	}
	d.ids.hw = max(d.ids.hw, maxHWID+1)
	seenHWIDs := make(map[int]struct{}, len(d.Homeworks))
	cleanHW := make([]Homework, 0, len(d.Homeworks))
	for _, h := range d.Homeworks {
		h.AcademicYear = ensureYear(h.AcademicYear)
		h.SubjectID, h.Subject = resolveSubj(h.AcademicYear, h.SubjectID, h.Subject)
		h.Task = strings.TrimSpace(h.Task)
		h.DueDate = strings.TrimSpace(h.DueDate)
		h.Link = strings.TrimSpace(h.Link)
		if h.Subject == "" && h.Task == "" {
			continue
		}
		h.Recurrence = NormalizeRecurrence(h.Recurrence)
		if h.EstMinutes < 0 {
			h.EstMinutes = 0
		} else if h.EstMinutes > 1440 {
			h.EstMinutes = 1440
		}
		h.Tags = NormalizeTags(h.Tags)
		if h.Created.IsZero() {
			h.Created = now
		}
		if h.ID <= 0 {
			h.ID = d.nextHWID()
		} else if _, dup := seenHWIDs[h.ID]; dup {
			h.ID = d.nextHWID()
		}
		seenHWIDs[h.ID] = struct{}{}

		if len(h.Subtasks) > 0 {
			nextSubID := 1
			for _, st := range h.Subtasks {
				if st.ID >= nextSubID {
					nextSubID = st.ID + 1
				}
			}
			seenSub := make(map[int]struct{}, len(h.Subtasks))
			cleanSubs := make([]Subtask, 0, len(h.Subtasks))
			for _, st := range h.Subtasks {
				st.Title = strings.TrimSpace(st.Title)
				if st.Title == "" {
					continue
				}
				st.DueDate = strings.TrimSpace(st.DueDate)
				if st.DueDate != "" {
					if _, err := time.Parse("2006-01-02", st.DueDate); err != nil {
						st.DueDate = ""
					}
				}
				if st.EstMinutes < 0 {
					st.EstMinutes = 0
				} else if st.EstMinutes > 1440 {
					st.EstMinutes = 1440
				}
				if st.ID <= 0 {
					st.ID = nextSubID
					nextSubID++
				} else if _, dup := seenSub[st.ID]; dup {
					st.ID = nextSubID
					nextSubID++
				}
				seenSub[st.ID] = struct{}{}
				cleanSubs = append(cleanSubs, st)
			}
			h.Subtasks = cleanSubs
		}
		cleanHW = append(cleanHW, h)
	}
	d.Homeworks = cleanHW

	// 8. Schedule
	maxLessonID := 0
	for _, l := range d.Schedule {
		if l.ID > maxLessonID {
			maxLessonID = l.ID
		}
	}
	d.ids.lesson = max(d.ids.lesson, maxLessonID+1)
	seenLessonIDs := make(map[int]struct{}, len(d.Schedule))
	cleanSched := make([]Lesson, 0, len(d.Schedule))
	for _, l := range d.Schedule {
		l.AcademicYear = ensureYear(l.AcademicYear)
		l.SubjectID, l.Subject = resolveSubj(l.AcademicYear, l.SubjectID, l.Subject)
		if l.Subject == "" {
			continue
		}
		l.Room = strings.TrimSpace(l.Room)
		if mins, ok := parseClockMinutes(l.StartTime); ok {
			l.StartTime = formatClockMinutes(mins)
		} else {
			l.StartTime = strings.TrimSpace(l.StartTime)
		}
		l.WeekParity = NormalizeWeekParity(l.WeekParity)
		if l.Day < 0 || l.Day >= WeekdayCount {
			l.Day = 0
		}
		if l.ID <= 0 {
			l.ID = d.nextLessonID()
		} else if _, dup := seenLessonIDs[l.ID]; dup {
			l.ID = d.nextLessonID()
		}
		seenLessonIDs[l.ID] = struct{}{}
		cleanSched = append(cleanSched, l)
	}
	d.Schedule = cleanSched

	// 9. ScheduleOverrides
	maxOvID := 0
	for _, ov := range d.ScheduleOverrides {
		if ov.ID > maxOvID {
			maxOvID = ov.ID
		}
	}
	d.ids.override = max(d.ids.override, maxOvID+1)
	seenOvIDs := make(map[int]struct{}, len(d.ScheduleOverrides))
	cleanOv := make([]ScheduleOverride, 0, len(d.ScheduleOverrides))
	for _, ov := range d.ScheduleOverrides {
		ov.Date = strings.TrimSpace(ov.Date)
		if _, err := time.Parse("2006-01-02", ov.Date); err != nil {
			continue
		}
		ov.AcademicYear = ensureYear(ov.AcademicYear)
		if strings.TrimSpace(ov.Subject) != "" || ov.SubjectID > 0 {
			ov.SubjectID, ov.Subject = resolveSubj(ov.AcademicYear, ov.SubjectID, ov.Subject)
		}
		if strings.TrimSpace(ov.StartTime) != "" {
			if mins, ok := parseClockMinutes(ov.StartTime); ok {
				ov.StartTime = formatClockMinutes(mins)
			} else {
				ov.StartTime = ""
			}
		}
		ov.Room = strings.TrimSpace(ov.Room)
		ov.Notes = strings.TrimSpace(ov.Notes)
		if ov.LessonID <= 0 && (ov.Canceled || ov.Subject == "" || ov.StartTime == "") {
			continue
		}
		if ov.ID <= 0 {
			ov.ID = d.nextOverrideID()
		} else if _, dup := seenOvIDs[ov.ID]; dup {
			ov.ID = d.nextOverrideID()
		}
		seenOvIDs[ov.ID] = struct{}{}
		cleanOv = append(cleanOv, ov)
	}
	slices.SortFunc(cleanOv, func(a, b ScheduleOverride) int {
		if c := cmp.Compare(a.Date, b.Date); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	d.ScheduleOverrides = cleanOv

	// 10. BellSchedule
	if len(d.BellSchedule) > 0 {
		type bellKey struct {
			year string
			num  int
		}
		seenBells := make(map[bellKey]BellSlot, len(d.BellSchedule))
		for _, bs := range d.BellSchedule {
			if bs.LessonNumber < 1 || bs.LessonNumber > 20 {
				continue
			}
			startM, okS := parseClockMinutes(bs.StartTime)
			endM, okE := parseClockMinutes(bs.EndTime)
			if !okS || !okE || endM <= startM {
				continue
			}
			bs.AcademicYear = ensureYear(bs.AcademicYear)
			bs.StartTime = formatClockMinutes(startM)
			bs.EndTime = formatClockMinutes(endM)
			seenBells[bellKey{year: bs.AcademicYear, num: bs.LessonNumber}] = bs
		}
		d.BellSchedule = make([]BellSlot, 0, len(seenBells))
		for _, bs := range seenBells {
			d.BellSchedule = append(d.BellSchedule, bs)
		}
		slices.SortFunc(d.BellSchedule, func(a, b BellSlot) int {
			if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
				return c
			}
			return cmp.Compare(a.LessonNumber, b.LessonNumber)
		})
	}

	// 11. Exams
	maxExamID := 0
	for _, ex := range d.Exams {
		if ex.ID > maxExamID {
			maxExamID = ex.ID
		}
	}
	d.ids.exam = max(d.ids.exam, maxExamID+1)
	seenExamIDs := make(map[int]struct{}, len(d.Exams))
	cleanExams := make([]Exam, 0, len(d.Exams))
	for _, ex := range d.Exams {
		ex.AcademicYear = ensureYear(ex.AcademicYear)
		ex.SubjectID, ex.Subject = resolveSubj(ex.AcademicYear, ex.SubjectID, ex.Subject)
		ex.Title = strings.TrimSpace(ex.Title)
		ex.Date = strings.TrimSpace(ex.Date)
		ex.Room = strings.TrimSpace(ex.Room)
		ex.Notes = strings.TrimSpace(ex.Notes)
		if ex.Subject == "" && ex.Title == "" {
			continue
		}
		if strings.TrimSpace(ex.Kind) == "" {
			ex.Kind = "Test"
		} else {
			ex.Kind = strings.TrimSpace(ex.Kind)
		}
		if ex.Created.IsZero() {
			ex.Created = now
		}
		if ex.ID <= 0 {
			ex.ID = d.nextExamID()
		} else if _, dup := seenExamIDs[ex.ID]; dup {
			ex.ID = d.nextExamID()
		}
		seenExamIDs[ex.ID] = struct{}{}
		cleanExams = append(cleanExams, ex)
	}
	d.Exams = cleanExams

	// 12. ExamPrepTracks
	maxTrackID := 0
	for _, tr := range d.ExamPrepTracks {
		if tr.ID > maxTrackID {
			maxTrackID = tr.ID
		}
	}
	d.ids.prepTrack = max(d.ids.prepTrack, maxTrackID+1)
	seenTrackIDs := make(map[int]struct{}, len(d.ExamPrepTracks))
	cleanTracks := make([]ExamPrepTrack, 0, len(d.ExamPrepTracks))
	for _, tr := range d.ExamPrepTracks {
		tr.AcademicYear = ensureYear(tr.AcademicYear)
		tr.SubjectID, tr.Subject = resolveSubj(tr.AcademicYear, tr.SubjectID, tr.Subject)
		tr.Title = strings.TrimSpace(tr.Title)
		tr.ExamType = strings.TrimSpace(tr.ExamType)
		tr.ExamDate = strings.TrimSpace(tr.ExamDate)
		if tr.Title == "" && tr.Subject == "" {
			continue
		}
		if tr.Title == "" {
			tr.Title = tr.Subject
		}
		if tr.MaxScore <= 0 {
			tr.MaxScore = 100
		}
		tr.TargetScore = max(0, min(tr.MaxScore, tr.TargetScore))
		if tr.UpdatedAt.IsZero() {
			tr.UpdatedAt = now
		}
		if tr.ID <= 0 {
			tr.ID = d.nextPrepTrackID()
		} else if _, dup := seenTrackIDs[tr.ID]; dup {
			tr.ID = d.nextPrepTrackID()
		}
		seenTrackIDs[tr.ID] = struct{}{}

		if len(tr.Topics) > 0 {
			nextTop := 1
			for _, tp := range tr.Topics {
				if tp.ID >= nextTop {
					nextTop = tp.ID + 1
				}
			}
			cleanTops := make([]ExamTopic, 0, len(tr.Topics))
			seenTop := make(map[int]struct{}, len(tr.Topics))
			for _, tp := range tr.Topics {
				tp.Title = strings.TrimSpace(tp.Title)
				if tp.Title == "" {
					continue
				}
				tp.Status = NormalizeTopicStatus(tp.Status)
				if tp.ID <= 0 {
					tp.ID = nextTop
					nextTop++
				} else if _, dup := seenTop[tp.ID]; dup {
					tp.ID = nextTop
					nextTop++
				}
				seenTop[tp.ID] = struct{}{}
				cleanTops = append(cleanTops, tp)
			}
			tr.Topics = cleanTops
		}

		if len(tr.Mocks) > 0 {
			nextMock := 1
			for _, mk := range tr.Mocks {
				if mk.ID >= nextMock {
					nextMock = mk.ID + 1
				}
			}
			cleanMocks := make([]MockAttempt, 0, len(tr.Mocks))
			seenMk := make(map[int]struct{}, len(tr.Mocks))
			for _, mk := range tr.Mocks {
				mk.Date = strings.TrimSpace(mk.Date)
				if mk.Date == "" {
					mk.Date = now.Format("2006-01-02")
				}
				mk.ScaledScore = max(0, min(tr.MaxScore, mk.ScaledScore))
				if mk.DurationSec < 0 {
					mk.DurationSec = 0
				}
				if mk.DurationSec > 36000 {
					mk.DurationSec = 36000
				}
				if mk.DurationMin < 0 {
					mk.DurationMin = 0
				}
				if mk.DurationMin == 0 && mk.DurationSec > 0 {
					mk.DurationMin = min(600, (mk.DurationSec+59)/60)
				}
				mk.Notes = strings.TrimSpace(mk.Notes)
				if len(mk.Mistakes) > 0 {
					cleanMist := make([]MockMistake, 0, len(mk.Mistakes))
					for _, ms := range mk.Mistakes {
						ms.TopicTitle = strings.TrimSpace(ms.TopicTitle)
						ms.Note = strings.TrimSpace(ms.Note)
						if ms.TopicID < 0 {
							ms.TopicID = 0
						}
						if ms.TopicID == 0 && ms.TopicTitle == "" && ms.Note == "" {
							continue
						}
						cleanMist = append(cleanMist, ms)
					}
					mk.Mistakes = cleanMist
				}
				if mk.RecordedAt.IsZero() {
					mk.RecordedAt = now
				}
				if mk.ID <= 0 {
					mk.ID = nextMock
					nextMock++
				} else if _, dup := seenMk[mk.ID]; dup {
					mk.ID = nextMock
					nextMock++
				}
				seenMk[mk.ID] = struct{}{}
				cleanMocks = append(cleanMocks, mk)
			}
			tr.Mocks = cleanMocks
		}
		cleanTracks = append(cleanTracks, tr)
	}
	d.ExamPrepTracks = cleanTracks

	// 13. ReviewCards
	maxCardID := 0
	for _, rc := range d.ReviewCards {
		if rc.ID > maxCardID {
			maxCardID = rc.ID
		}
	}
	d.ids.reviewCard = max(d.ids.reviewCard, maxCardID+1)
	seenCardIDs := make(map[int]struct{}, len(d.ReviewCards))
	cleanCards := make([]ReviewCard, 0, len(d.ReviewCards))
	for _, rc := range d.ReviewCards {
		rc.AcademicYear = ensureYear(rc.AcademicYear)
		rc.SubjectID, rc.Subject = resolveSubj(rc.AcademicYear, rc.SubjectID, rc.Subject)
		rc.Deck = strings.TrimSpace(rc.Deck)
		rc.Tags = NormalizeTags(rc.Tags)
		rc.Prompt = strings.TrimSpace(rc.Prompt)
		rc.Answer = strings.TrimSpace(rc.Answer)
		if rc.Prompt == "" {
			continue
		}
		if rc.SourcePrepTrackID < 0 {
			rc.SourcePrepTrackID = 0
		}
		if rc.SourceMockID < 0 {
			rc.SourceMockID = 0
		}
		if rc.ExamTrackID < 0 {
			rc.ExamTrackID = 0
		}
		if rc.ExamTrackID == 0 && rc.SourcePrepTrackID > 0 {
			rc.ExamTrackID = rc.SourcePrepTrackID
		} else if rc.SourcePrepTrackID == 0 && rc.ExamTrackID > 0 {
			rc.SourcePrepTrackID = rc.ExamTrackID
		}
		if rc.TopicID < 0 {
			rc.TopicID = 0
		}
		if rc.Lapses < 0 {
			rc.Lapses = 0
		}
		if rc.TotalReviews < 0 {
			rc.TotalReviews = 0
		}
		if math.IsNaN(rc.EaseFactor) || math.IsInf(rc.EaseFactor, 0) || rc.EaseFactor < MinSM2Ease {
			rc.EaseFactor = DefaultSM2Ease
		}
		if rc.IntervalDays < 0 {
			rc.IntervalDays = 0
		}
		if rc.Repetitions < 0 {
			rc.Repetitions = 0
		}
		if rc.CreatedAt.IsZero() {
			rc.CreatedAt = now
		}
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(rc.NextReview)); err != nil {
			rc.NextReview = now.Format("2006-01-02")
		}
		if rc.ID <= 0 {
			rc.ID = d.nextReviewCardID()
		} else if _, dup := seenCardIDs[rc.ID]; dup {
			rc.ID = d.nextReviewCardID()
		}
		seenCardIDs[rc.ID] = struct{}{}
		cleanCards = append(cleanCards, rc)
	}
	d.ReviewCards = cleanCards

	// 14. StudySessions
	maxSessID := 0
	for _, s := range d.StudySessions {
		if s.ID > maxSessID {
			maxSessID = s.ID
		}
	}
	d.ids.session = max(d.ids.session, maxSessID+1)
	seenSessIDs := make(map[int]struct{}, len(d.StudySessions))
	validSessions := make([]StudySession, 0, len(d.StudySessions))
	for _, s := range d.StudySessions {
		if s.Minutes <= 0 {
			continue
		}
		s.AcademicYear = ensureYear(s.AcademicYear)
		if strings.TrimSpace(s.Subject) != "" || s.SubjectID > 0 {
			s.SubjectID, s.Subject = resolveSubj(s.AcademicYear, s.SubjectID, s.Subject)
		} else {
			s.SubjectID = 0
			s.Subject = ""
		}
		s.Notes = strings.TrimSpace(s.Notes)
		s.TargetTitle = strings.TrimSpace(s.TargetTitle)
		switch strings.ToLower(strings.TrimSpace(s.TargetKind)) {
		case TargetKindHW:
			s.TargetKind = TargetKindHW
		case TargetKindExam:
			s.TargetKind = TargetKindExam
		default:
			s.TargetKind = ""
			s.TargetID = 0
			s.TargetTitle = ""
		}
		if s.CompletedAt.IsZero() {
			s.CompletedAt = now
		}
		if s.ID <= 0 {
			s.ID = d.nextSessionID()
		} else if _, dup := seenSessIDs[s.ID]; dup {
			s.ID = d.nextSessionID()
		}
		seenSessIDs[s.ID] = struct{}{}
		validSessions = append(validSessions, s)
	}
	d.StudySessions = validSessions

	// 15. PeriodSnapshots
	type snapKey struct {
		year   string
		period int
	}
	seenSnaps := make(map[snapKey]PeriodSnapshot, len(d.PeriodSnapshots))
	for _, snap := range d.PeriodSnapshots {
		if snap.Period < 1 {
			continue
		}
		snap.AcademicYear = ensureYear(snap.AcademicYear)
		snapYC := snap.YearConfig(yearMap[snap.AcademicYear])
		snap.GradingScale = snapYC.GradingScale
		snap.Thresholds = snapYC.Thresholds
		if snap.FrozenAt.IsZero() {
			snap.FrozenAt = now
		}
		for i := range snap.Subjects {
			_, canon := resolveSubj(snap.AcademicYear, 0, snap.Subjects[i].Subject)
			if canon != "" {
				snap.Subjects[i].Subject = canon
			}
		}
		slices.SortFunc(snap.Subjects, func(a, b PeriodSnapshotSubject) int {
			return cmp.Compare(a.Subject, b.Subject)
		})
		seenSnaps[snapKey{year: snap.AcademicYear, period: snap.Period}] = snap
	}
	if len(seenSnaps) > 0 {
		d.PeriodSnapshots = make([]PeriodSnapshot, 0, len(seenSnaps))
		for _, snap := range seenSnaps {
			d.PeriodSnapshots = append(d.PeriodSnapshots, snap)
		}
		slices.SortFunc(d.PeriodSnapshots, func(a, b PeriodSnapshot) int {
			if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
				return c
			}
			return cmp.Compare(a.Period, b.Period)
		})
	} else {
		d.PeriodSnapshots = nil
	}

	// 16. WeeklyReviews (one record per academic_year + week_start)
	maxWRID := 0
	for _, wr := range d.WeeklyReviews {
		if wr.ID > maxWRID {
			maxWRID = wr.ID
		}
	}
	d.ids.weeklyReview = max(d.ids.weeklyReview, maxWRID+1)
	type wrKey struct {
		year      string
		weekStart string
	}
	seenWRIDs := make(map[int]struct{}, len(d.WeeklyReviews))
	wrByKey := make(map[wrKey]WeeklyReview, len(d.WeeklyReviews))
	for _, wr := range d.WeeklyReviews {
		wr.WeekStart = strings.TrimSpace(wr.WeekStart)
		if _, err := time.Parse("2006-01-02", wr.WeekStart); err != nil {
			continue
		}
		wr.AcademicYear = ensureYear(wr.AcademicYear)
		wr.HealthScore = max(0, min(100, wr.HealthScore))
		wr.FocusMinutes = max(0, wr.FocusMinutes)
		wr.GradesCount = max(0, wr.GradesCount)
		wr.DoneHomeworks = max(0, wr.DoneHomeworks)
		wr.OverdueResolved = max(0, wr.OverdueResolved)
		wr.WinNote = strings.TrimSpace(wr.WinNote)
		wr.FocusNote = strings.TrimSpace(wr.FocusNote)
		if wr.CompletedAt.IsZero() {
			wr.CompletedAt = now
		}
		k := wrKey{year: wr.AcademicYear, weekStart: wr.WeekStart}
		if prev, exists := wrByKey[k]; exists && prev.CompletedAt.After(wr.CompletedAt) {
			continue
		}
		if wr.ID <= 0 {
			wr.ID = d.nextWeeklyReviewID()
		} else if _, dup := seenWRIDs[wr.ID]; dup {
			wr.ID = d.nextWeeklyReviewID()
		}
		seenWRIDs[wr.ID] = struct{}{}
		wrByKey[k] = wr
	}
	if len(wrByKey) > 0 {
		d.WeeklyReviews = make([]WeeklyReview, 0, len(wrByKey))
		for _, wr := range wrByKey {
			d.WeeklyReviews = append(d.WeeklyReviews, wr)
		}
		slices.SortFunc(d.WeeklyReviews, func(a, b WeeklyReview) int {
			if c := cmp.Compare(b.WeekStart, a.WeekStart); c != 0 {
				return c
			}
			return cmp.Compare(b.ID, a.ID)
		})
	} else {
		d.WeeklyReviews = nil
	}

	// 17. SyncTombstones (latest deletion timestamp per entity_type + entity_uid/entity_id)
	tsMap := make(map[string]SyncTombstone, len(d.Tombstones))
	for _, tb := range d.Tombstones {
		tb.EntityType = strings.ToLower(strings.TrimSpace(tb.EntityType))
		tb.EntityUID = strings.TrimSpace(tb.EntityUID)
		if tb.EntityType == "" || (tb.EntityID <= 0 && tb.EntityUID == "") || tb.DeletedAt.IsZero() {
			continue
		}
		k := tb.Key()
		if prev, exists := tsMap[k]; !exists || tb.DeletedAt.After(prev.DeletedAt) {
			tsMap[k] = tb
		}
	}
	if len(tsMap) > 0 {
		d.Tombstones = make([]SyncTombstone, 0, len(tsMap))
		for _, tb := range tsMap {
			d.Tombstones = append(d.Tombstones, tb)
		}
		slices.SortFunc(d.Tombstones, func(a, b SyncTombstone) int {
			if c := cmp.Compare(a.EntityType, b.EntityType); c != 0 {
				return c
			}
			if c := cmp.Compare(a.EntityUID, b.EntityUID); c != 0 {
				return c
			}
			return cmp.Compare(a.EntityID, b.EntityID)
		})
	} else {
		d.Tombstones = nil
	}

	// 18. ReadingItems (normalized status/units/bounds)
	if len(d.ReadingItems) > 0 {
		seenR := make(map[int]struct{}, len(d.ReadingItems))
		outR := make([]ReadingItem, 0, len(d.ReadingItems))
		for _, r := range d.ReadingItems {
			if r.ID <= 0 {
				continue
			}
			if _, dup := seenR[r.ID]; dup {
				continue
			}
			seenR[r.ID] = struct{}{}
			r.AcademicYear = NormalizeAcademicYear(r.AcademicYear, now)
			r.Subject = strings.TrimSpace(r.Subject)
			r.Title = strings.TrimSpace(r.Title)
			r.Kind = normalizeReadingKind(r.Kind)
			r.UnitLabel = normalizeReadingUnit(r.UnitLabel)
			r.TotalUnits = max(1, r.TotalUnits)
			r.CompletedUnits = max(0, min(r.TotalUnits, r.CompletedUnits))
			r.Status = normalizeReadingStatus(r.Status, r.CompletedUnits, r.TotalUnits)
			outR = append(outR, r)
		}
		d.ReadingItems = outR
	}

	// 19. PinnedTimeboxes (normalized slot bounds)
	if len(d.PinnedTimeboxes) > 0 {
		seenP := make(map[int]struct{}, len(d.PinnedTimeboxes))
		outP := make([]PinnedTimebox, 0, len(d.PinnedTimeboxes))
		for _, p := range d.PinnedTimeboxes {
			if p.ID <= 0 {
				continue
			}
			if _, dup := seenP[p.ID]; dup {
				continue
			}
			seenP[p.ID] = struct{}{}
			p.AcademicYear = NormalizeAcademicYear(p.AcademicYear, now)
			p.StartMin = max(0, min(1439, p.StartMin))
			p.DurationMin = max(15, min(720, p.DurationMin))
			p.Kind = normalizeTimeboxKind(p.Kind)
			outP = append(outP, p)
		}
		slices.SortFunc(outP, func(a, b PinnedTimebox) int {
			if c := cmp.Compare(a.Date, b.Date); c != 0 {
				return c
			}
			if c := cmp.Compare(a.StartMin, b.StartMin); c != 0 {
				return c
			}
			return cmp.Compare(a.ID, b.ID)
		})
		d.PinnedTimeboxes = outP
	}

	// Final sorted Subjects slice.
	d.Subjects = make([]Subject, 0, len(subjByKey))
	for _, s := range subjByKey {
		d.Subjects = append(d.Subjects, s)
	}
	slices.SortFunc(d.Subjects, func(a, b Subject) int {
		if c := cmp.Compare(a.AcademicYear, b.AcademicYear); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})

	// Final sorted Years slice.
	d.Years = make([]YearConfig, 0, len(yearMap))
	for _, yc := range yearMap {
		d.Years = append(d.Years, yc)
	}
	slices.SortFunc(d.Years, func(a, b YearConfig) int {
		return cmp.Compare(a.Year, b.Year)
	})

	if d.viewYear != "" {
		if _, ok := yearMap[d.viewYear]; !ok {
			d.viewYear = d.Settings.OperationalYear
		}
	}

	// Ensure every synced record has a stable UUID v4 sync_uid.
	d.EnsureSyncUIDs()
}
