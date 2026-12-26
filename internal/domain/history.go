package domain

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// UndoRecord represents one persisted entry in SQLite undo_log (including full decompressed Snapshot).
type UndoRecord struct {
	ID        int64
	Origin    string // OriginTUI, OriginTG, OriginCLI, OriginWeb, OriginMCP
	Label     string
	CreatedAt time.Time
	Diff      DiaryDiff
	Snapshot  *Diary
}

// UndoMeta represents lightweight undo_log metadata read without decompressing state_blob.
type UndoMeta struct {
	ID        int64     `json:"id"`
	Origin    string    `json:"origin"`
	Label     string    `json:"label"`
	CreatedAt time.Time `json:"created_at"`
	Diff      DiaryDiff `json:"diff"`
}

type historyEntry struct {
	snapshot  *Diary
	origin    string
	label     string
	timestamp time.Time
}

// DiaryDiff summarizes structural differences between two Diary snapshots (target minus base).
type DiaryDiff struct {
	GradesDelta          int  `json:"grades,omitzero"`
	FinalGradesDelta     int  `json:"final_grades,omitzero"`
	RemarksDelta         int  `json:"remarks,omitzero"`
	AttendanceDelta      int  `json:"attendance,omitzero"`
	HWDelta              int  `json:"hw,omitzero"`
	ExamsDelta           int  `json:"exams,omitzero"`
	LessonsDelta         int  `json:"lessons,omitzero"`
	ActivitiesDelta      int  `json:"activities,omitzero"`
	OverridesDelta       int  `json:"overrides,omitzero"`
	BellsDelta           int  `json:"bells,omitzero"`
	SubjectsDelta        int  `json:"subjects,omitzero"`
	HolidaysDelta        int  `json:"holidays,omitzero"`
	RangesDelta          int  `json:"ranges,omitzero"`
	PrepTracksDelta      int  `json:"prep_tracks,omitzero"`
	ReviewCardsDelta     int  `json:"review_cards,omitzero"`
	SessionsDelta        int  `json:"sessions,omitzero"`
	SnapshotsDelta       int  `json:"snapshots,omitzero"`
	WeeklyReviewsDelta   int  `json:"weekly_reviews,omitzero"`
	ReadingItemsDelta    int  `json:"reading_items,omitzero"`
	PinnedTimeboxesDelta int  `json:"pinned_timeboxes,omitzero"`
	TombstonesDelta      int  `json:"tombstones,omitzero"`
	YearsDelta           int  `json:"years,omitzero"`
	SettingsChanged      bool `json:"settings_changed,omitzero"`
	ContentEdited        bool `json:"content_edited,omitzero"`
}

func (d DiaryDiff) HasCountDeltas() bool {
	return d.GradesDelta != 0 || d.FinalGradesDelta != 0 || d.RemarksDelta != 0 || d.AttendanceDelta != 0 ||
		d.HWDelta != 0 || d.ExamsDelta != 0 || d.LessonsDelta != 0 || d.ActivitiesDelta != 0 || d.OverridesDelta != 0 ||
		d.BellsDelta != 0 || d.SubjectsDelta != 0 || d.HolidaysDelta != 0 || d.RangesDelta != 0 ||
		d.PrepTracksDelta != 0 || d.ReviewCardsDelta != 0 || d.SessionsDelta != 0 ||
		d.SnapshotsDelta != 0 || d.WeeklyReviewsDelta != 0 || d.ReadingItemsDelta != 0 || d.PinnedTimeboxesDelta != 0 || d.TombstonesDelta != 0 || d.YearsDelta != 0
}

func (d DiaryDiff) IsEmpty() bool {
	return !d.HasCountDeltas() && !d.SettingsChanged && !d.ContentEdited
}

func subjectsEqual(a, b []Subject) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].Name != b[i].Name || a[i].Teacher != b[i].Teacher ||
			a[i].Color != b[i].Color || a[i].Credits != b[i].Credits ||
			a[i].TargetGrade100 != b[i].TargetGrade100 || a[i].SyllabusMode != b[i].SyllabusMode ||
			a[i].DropLowest != b[i].DropLowest || a[i].Notes != b[i].Notes ||
			a[i].AttestationType != b[i].AttestationType || a[i].MaxPoints != b[i].MaxPoints ||
			a[i].BRSPass != b[i].BRSPass || a[i].BRSGood != b[i].BRSGood ||
			a[i].BRSExcellent != b[i].BRSExcellent || a[i].RetakesCount != b[i].RetakesCount ||
			a[i].SessionDate != b[i].SessionDate || a[i].SessionRoom != b[i].SessionRoom ||
			!slices.Equal(a[i].Checkpoints, b[i].Checkpoints) ||
			!maps.Equal(a[i].CategoryWeights, b[i].CategoryWeights) ||
			!a[i].UpdatedAt.Equal(b[i].UpdatedAt) {
			return false
		}
	}
	return true
}

func gradesEqual(a, b []Grade) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].SyncUID != b[i].SyncUID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].SubjectID != b[i].SubjectID || a[i].Subject != b[i].Subject ||
			a[i].Value100 != b[i].Value100 || a[i].Weight != b[i].Weight ||
			a[i].Period != b[i].Period || a[i].Category != b[i].Category ||
			a[i].Comment != b[i].Comment || a[i].Draft != b[i].Draft ||
			!a[i].Date.Equal(b[i].Date) {
			return false
		}
	}
	return true
}

func finalGradesEqual(a, b []FinalGrade) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].SyncUID != b[i].SyncUID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].SubjectID != b[i].SubjectID || a[i].Subject != b[i].Subject ||
			a[i].Kind != b[i].Kind || a[i].Period != b[i].Period ||
			a[i].Value100 != b[i].Value100 || a[i].RawValue != b[i].RawValue ||
			a[i].Source != b[i].Source || a[i].Comment != b[i].Comment ||
			!a[i].UpdatedAt.Equal(b[i].UpdatedAt) {
			return false
		}
	}
	return true
}

func remarksEqual(a, b []Remark) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].SyncUID != b[i].SyncUID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].SubjectID != b[i].SubjectID || a[i].Subject != b[i].Subject ||
			a[i].Period != b[i].Period || a[i].Text != b[i].Text ||
			a[i].Topic != b[i].Topic ||
			a[i].Resolved != b[i].Resolved || !a[i].Date.Equal(b[i].Date) {
			return false
		}
	}
	return true
}

func attendanceEqual(a, b []Attendance) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].SyncUID != b[i].SyncUID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].SubjectID != b[i].SubjectID || a[i].Subject != b[i].Subject ||
			a[i].Period != b[i].Period || a[i].Kind != b[i].Kind ||
			a[i].Lessons != b[i].Lessons || a[i].Reason != b[i].Reason ||
			!a[i].Date.Equal(b[i].Date) {
			return false
		}
	}
	return true
}

func homeworksEqual(a, b []Homework) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].SyncUID != b[i].SyncUID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].SubjectID != b[i].SubjectID || a[i].Subject != b[i].Subject ||
			a[i].Task != b[i].Task || a[i].DueDate != b[i].DueDate ||
			a[i].Priority != b[i].Priority || a[i].Done != b[i].Done ||
			a[i].Recurrence != b[i].Recurrence || a[i].EstMinutes != b[i].EstMinutes ||
			a[i].Link != b[i].Link || a[i].Notes != b[i].Notes || a[i].DismissedAssessment != b[i].DismissedAssessment || !a[i].Created.Equal(b[i].Created) ||
			!slices.Equal(a[i].Tags, b[i].Tags) || !slices.Equal(a[i].Subtasks, b[i].Subtasks) {
			return false
		}
	}
	return true
}

func examsEqual(a, b []Exam) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].SyncUID != b[i].SyncUID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].SubjectID != b[i].SubjectID || a[i].Subject != b[i].Subject ||
			a[i].Title != b[i].Title || a[i].Kind != b[i].Kind ||
			a[i].Date != b[i].Date || a[i].Room != b[i].Room ||
			a[i].Notes != b[i].Notes || a[i].Prepared != b[i].Prepared ||
			!a[i].Created.Equal(b[i].Created) {
			return false
		}
	}
	return true
}

func prepTracksEqual(a, b []ExamPrepTrack) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].ExamID != b[i].ExamID || a[i].SubjectID != b[i].SubjectID ||
			a[i].Subject != b[i].Subject || a[i].Title != b[i].Title ||
			a[i].ExamType != b[i].ExamType || a[i].TargetScore != b[i].TargetScore ||
			a[i].MaxScore != b[i].MaxScore || a[i].ExamDate != b[i].ExamDate ||
			!a[i].UpdatedAt.Equal(b[i].UpdatedAt) || !slices.Equal(a[i].Topics, b[i].Topics) ||
			len(a[i].Mocks) != len(b[i].Mocks) {
			return false
		}
		for j := range a[i].Mocks {
			m1, m2 := a[i].Mocks[j], b[i].Mocks[j]
			if m1.ID != m2.ID || m1.Date != m2.Date || m1.RawScore != m2.RawScore ||
				m1.ScaledScore != m2.ScaledScore || m1.DurationMin != m2.DurationMin ||
				m1.DurationSec != m2.DurationSec || m1.Notes != m2.Notes ||
				!slices.Equal(m1.Mistakes, m2.Mistakes) || !m1.RecordedAt.Equal(m2.RecordedAt) {
				return false
			}
		}
	}
	return true
}

func reviewCardsEqual(a, b []ReviewCard) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].SyncUID != b[i].SyncUID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].SubjectID != b[i].SubjectID || a[i].Subject != b[i].Subject ||
			a[i].Deck != b[i].Deck || !slices.Equal(a[i].Tags, b[i].Tags) ||
			a[i].Prompt != b[i].Prompt || a[i].Answer != b[i].Answer ||
			a[i].SourceGradeID != b[i].SourceGradeID || a[i].SourceExamID != b[i].SourceExamID ||
			a[i].SourcePrepTrackID != b[i].SourcePrepTrackID || a[i].SourceMockID != b[i].SourceMockID ||
			a[i].ExamTrackID != b[i].ExamTrackID || a[i].TopicID != b[i].TopicID ||
			a[i].IntervalDays != b[i].IntervalDays || a[i].EaseFactor != b[i].EaseFactor ||
			a[i].Repetitions != b[i].Repetitions || a[i].Lapses != b[i].Lapses ||
			a[i].Scheduler != b[i].Scheduler || a[i].Stability != b[i].Stability ||
			a[i].Difficulty != b[i].Difficulty || a[i].State != b[i].State ||
			a[i].TotalReviews != b[i].TotalReviews || a[i].NextReview != b[i].NextReview ||
			!a[i].LastReview.Equal(b[i].LastReview) || !a[i].CreatedAt.Equal(b[i].CreatedAt) {
			return false
		}
	}
	return true
}

func sessionsEqual(a, b []StudySession) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].SyncUID != b[i].SyncUID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].SubjectID != b[i].SubjectID || a[i].Subject != b[i].Subject ||
			a[i].Minutes != b[i].Minutes || a[i].Notes != b[i].Notes ||
			a[i].TargetKind != b[i].TargetKind || a[i].TargetID != b[i].TargetID ||
			a[i].TargetTitle != b[i].TargetTitle || !a[i].CompletedAt.Equal(b[i].CompletedAt) {
			return false
		}
	}
	return true
}

func snapshotsEqual(a, b []PeriodSnapshot) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].AcademicYear != b[i].AcademicYear || a[i].Period != b[i].Period ||
			a[i].GradingScale != b[i].GradingScale || a[i].Thresholds != b[i].Thresholds ||
			a[i].OverallAvg != b[i].OverallAvg || !a[i].FrozenAt.Equal(b[i].FrozenAt) {
			return false
		}
		if !slices.Equal(a[i].Subjects, b[i].Subjects) || !slices.Equal(a[i].Buckets, b[i].Buckets) {
			return false
		}
	}
	return true
}

func weeklyReviewsEqual(a, b []WeeklyReview) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].SyncUID != b[i].SyncUID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].WeekStart != b[i].WeekStart || !a[i].CompletedAt.Equal(b[i].CompletedAt) ||
			a[i].HealthScore != b[i].HealthScore || a[i].FocusMinutes != b[i].FocusMinutes ||
			a[i].GradesCount != b[i].GradesCount || a[i].DoneHomeworks != b[i].DoneHomeworks ||
			a[i].OverdueResolved != b[i].OverdueResolved || a[i].WinNote != b[i].WinNote ||
			a[i].FocusNote != b[i].FocusNote {
			return false
		}
	}
	return true
}

func activitiesEqual(a, b []Activity) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].SyncUID != b[i].SyncUID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].Title != b[i].Title || a[i].Category != b[i].Category || a[i].Day != b[i].Day ||
			a[i].StartTime != b[i].StartTime || a[i].EndTime != b[i].EndTime ||
			a[i].Location != b[i].Location || a[i].Color != b[i].Color ||
			a[i].Notes != b[i].Notes || a[i].Enabled != b[i].Enabled ||
			!a[i].UpdatedAt.Equal(b[i].UpdatedAt) {
			return false
		}
	}
	return true
}

// DiffDiaries computes the delta of moving from snapshot base to snapshot target.
func DiffDiaries(base, target *Diary) DiaryDiff {
	if base == nil || target == nil {
		return DiaryDiff{}
	}

	yearConfigEdited := len(base.Years) == len(target.Years) && !slices.Equal(base.Years, target.Years)

	diff := DiaryDiff{
		GradesDelta:          len(target.Grades) - len(base.Grades),
		FinalGradesDelta:     len(target.FinalGrades) - len(base.FinalGrades),
		RemarksDelta:         len(target.Remarks) - len(base.Remarks),
		AttendanceDelta:      len(target.Attendance) - len(base.Attendance),
		HWDelta:              len(target.Homeworks) - len(base.Homeworks),
		ExamsDelta:           len(target.Exams) - len(base.Exams),
		LessonsDelta:         len(target.Schedule) - len(base.Schedule),
		ActivitiesDelta:      len(target.Activities) - len(base.Activities),
		OverridesDelta:       len(target.ScheduleOverrides) - len(base.ScheduleOverrides),
		BellsDelta:           len(target.BellSchedule) - len(base.BellSchedule),
		SubjectsDelta:        len(target.Subjects) - len(base.Subjects),
		HolidaysDelta:        len(target.Holidays) - len(base.Holidays),
		RangesDelta:          len(target.PeriodRanges) - len(base.PeriodRanges),
		PrepTracksDelta:      len(target.ExamPrepTracks) - len(base.ExamPrepTracks),
		ReviewCardsDelta:     len(target.ReviewCards) - len(base.ReviewCards),
		SessionsDelta:        len(target.StudySessions) - len(base.StudySessions),
		SnapshotsDelta:       len(target.PeriodSnapshots) - len(base.PeriodSnapshots),
		WeeklyReviewsDelta:   len(target.WeeklyReviews) - len(base.WeeklyReviews),
		ReadingItemsDelta:    len(target.ReadingItems) - len(base.ReadingItems),
		PinnedTimeboxesDelta: len(target.PinnedTimeboxes) - len(base.PinnedTimeboxes),
		TombstonesDelta:      len(target.Tombstones) - len(base.Tombstones),
		YearsDelta:           len(target.Years) - len(base.Years),
		SettingsChanged:      base.Owner != target.Owner || !base.Settings.Equal(target.Settings) || yearConfigEdited,
	}

	if !diff.HasCountDeltas() && !diff.SettingsChanged {
		diff.ContentEdited = !subjectsEqual(base.Subjects, target.Subjects) ||
			!gradesEqual(base.Grades, target.Grades) ||
			!finalGradesEqual(base.FinalGrades, target.FinalGrades) ||
			!remarksEqual(base.Remarks, target.Remarks) ||
			!attendanceEqual(base.Attendance, target.Attendance) ||
			!homeworksEqual(base.Homeworks, target.Homeworks) ||
			!examsEqual(base.Exams, target.Exams) ||
			!slices.Equal(base.Schedule, target.Schedule) ||
			!activitiesEqual(base.Activities, target.Activities) ||
			!slices.Equal(base.ScheduleOverrides, target.ScheduleOverrides) ||
			!slices.Equal(base.BellSchedule, target.BellSchedule) ||
			!slices.Equal(base.Holidays, target.Holidays) ||
			!slices.Equal(base.PeriodRanges, target.PeriodRanges) ||
			!prepTracksEqual(base.ExamPrepTracks, target.ExamPrepTracks) ||
			!reviewCardsEqual(base.ReviewCards, target.ReviewCards) ||
			!sessionsEqual(base.StudySessions, target.StudySessions) ||
			!snapshotsEqual(base.PeriodSnapshots, target.PeriodSnapshots) ||
			!weeklyReviewsEqual(base.WeeklyReviews, target.WeeklyReviews) ||
			!slices.Equal(base.ReadingItems, target.ReadingItems) ||
			!slices.Equal(base.PinnedTimeboxes, target.PinnedTimeboxes)
	}
	return diff
}

// HistoryEntryInfo describes one undoable mutation entry for the Undo History Log view.
type HistoryEntryInfo struct {
	ID        int64
	StepsBack int
	Origin    string
	Label     string
	Timestamp time.Time
	Diff      DiaryDiff
}

// History maintains a bounded in-memory stack of labeled diary snapshots (used by JSONStore and tests;
// SQLiteStore uses persistent undo_log records alongside HistoryEntryInfo).
type History struct {
	undoStack []historyEntry
	redoStack []historyEntry
	maxSize   int
}

func NewHistory(maxSize int) *History {
	if maxSize <= 0 {
		maxSize = 50
	}
	return &History{maxSize: maxSize}
}

func (h *History) Clear() {
	h.undoStack = nil
	h.redoStack = nil
}

// Clone returns a shallow copy of the undo/redo stacks (entry snapshots are immutable).
func (h *History) Clone() *History {
	if h == nil {
		return NewHistory(50)
	}
	return &History{
		undoStack: slices.Clone(h.undoStack),
		redoStack: slices.Clone(h.redoStack),
		maxSize:   h.maxSize,
	}
}

func (h *History) PushLabeled(snapshot *Diary, label string, now time.Time) {
	h.PushLabeledWithOrigin(snapshot, OriginTUI, label, now)
}

func (h *History) PushLabeledWithOrigin(snapshot *Diary, origin, label string, now time.Time) {
	if snapshot == nil {
		return
	}
	if strings.TrimSpace(origin) == "" {
		origin = OriginTUI
	}
	h.undoStack = append(h.undoStack, historyEntry{
		snapshot:  snapshot.Clone(),
		origin:    origin,
		label:     strings.TrimSpace(label),
		timestamp: resolveNow(now),
	})
	if len(h.undoStack) > h.maxSize {
		h.undoStack = h.undoStack[1:]
	}
	h.redoStack = nil
}

func (h *History) LastOrigin() string {
	if len(h.undoStack) == 0 {
		return ""
	}
	return h.undoStack[len(h.undoStack)-1].origin
}

func (h *History) Undo(current *Diary, now time.Time) (*Diary, bool) {
	if len(h.undoStack) == 0 {
		return nil, false
	}
	prev := h.undoStack[len(h.undoStack)-1]
	h.undoStack = h.undoStack[:len(h.undoStack)-1]
	if current != nil {
		if prev.snapshot != nil && prev.snapshot.mutationSeq <= current.mutationSeq {
			prev.snapshot.mutationSeq = current.mutationSeq + 1
		}
		h.redoStack = append(h.redoStack, historyEntry{
			snapshot:  current.Clone(),
			origin:    prev.origin,
			label:     prev.label,
			timestamp: resolveNow(now),
		})
	}
	return prev.snapshot, true
}

func (h *History) Redo(current *Diary, now time.Time) (*Diary, bool) {
	if len(h.redoStack) == 0 {
		return nil, false
	}
	next := h.redoStack[len(h.redoStack)-1]
	h.redoStack = h.redoStack[:len(h.redoStack)-1]
	if current != nil {
		if next.snapshot != nil && next.snapshot.mutationSeq <= current.mutationSeq {
			next.snapshot.mutationSeq = current.mutationSeq + 1
		}
		h.undoStack = append(h.undoStack, historyEntry{
			snapshot:  current.Clone(),
			origin:    next.origin,
			label:     next.label,
			timestamp: resolveNow(now),
		})
	}
	return next.snapshot, true
}

func (h *History) UndoEntries(current *Diary, limit int) []HistoryEntryInfo {
	n := len(h.undoStack)
	if n == 0 {
		return nil
	}
	if limit <= 0 || limit > n {
		limit = n
	}
	out := make([]HistoryEntryInfo, 0, limit)
	for i := range limit {
		entry := h.undoStack[n-1-i]
		out = append(out, HistoryEntryInfo{
			StepsBack: i + 1,
			Origin:    entry.origin,
			Label:     entry.label,
			Timestamp: entry.timestamp,
			Diff:      DiffDiaries(current, entry.snapshot),
		})
	}
	return out
}

func (h *History) RestoreUndoAt(stepsBack int, current *Diary, now time.Time) (*Diary, int, bool) {
	if stepsBack <= 0 || stepsBack > len(h.undoStack) {
		return nil, 0, false
	}
	cur := current
	applied := 0
	for range stepsBack {
		prev, ok := h.Undo(cur, now)
		if !ok {
			break
		}
		cur = prev
		applied++
	}
	return cur, applied, applied > 0
}

func (h *History) UndoLen() int { return len(h.undoStack) }
func (h *History) RedoLen() int { return len(h.redoStack) }
