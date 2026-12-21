package domain

import (
	"slices"
	"strings"
	"time"
)

type historyEntry struct {
	snapshot  *Diary
	label     string
	timestamp time.Time
}

// DiaryDiff summarizes structural differences between two Diary snapshots (target minus base).
type DiaryDiff struct {
	GradesDelta     int
	RemarksDelta    int
	AttendanceDelta int
	HWDelta         int
	ExamsDelta      int
	LessonsDelta    int
	BellsDelta      int
	NotesDelta      int
	SessionsDelta   int
	SnapshotsDelta  int
	YearsDelta      int
	SettingsChanged bool
	ContentEdited   bool
}

func (d DiaryDiff) HasCountDeltas() bool {
	return d.GradesDelta != 0 || d.RemarksDelta != 0 || d.AttendanceDelta != 0 ||
		d.HWDelta != 0 || d.ExamsDelta != 0 || d.LessonsDelta != 0 || d.BellsDelta != 0 ||
		d.NotesDelta != 0 || d.SessionsDelta != 0 || d.SnapshotsDelta != 0 || d.YearsDelta != 0
}

func (d DiaryDiff) IsEmpty() bool {
	return !d.HasCountDeltas() && !d.SettingsChanged && !d.ContentEdited
}

func gradesEqual(a, b []Grade) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].Subject != b[i].Subject || a[i].Value != b[i].Value ||
			a[i].Weight != b[i].Weight || a[i].Period != b[i].Period ||
			a[i].Category != b[i].Category || a[i].Comment != b[i].Comment ||
			a[i].Draft != b[i].Draft || !a[i].Date.Equal(b[i].Date) {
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
		if a[i].ID != b[i].ID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].Subject != b[i].Subject || a[i].Period != b[i].Period ||
			a[i].Text != b[i].Text || a[i].Resolved != b[i].Resolved || !a[i].Date.Equal(b[i].Date) {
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
		if a[i].ID != b[i].ID || a[i].AcademicYear != b[i].AcademicYear ||
			a[i].Subject != b[i].Subject || a[i].Period != b[i].Period ||
			a[i].Kind != b[i].Kind || a[i].Lessons != b[i].Lessons || a[i].Reason != b[i].Reason ||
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
		if a[i].ID != b[i].ID || a[i].Subject != b[i].Subject || a[i].Task != b[i].Task ||
			a[i].DueDate != b[i].DueDate || a[i].Priority != b[i].Priority ||
			a[i].Done != b[i].Done || a[i].Recurrence != b[i].Recurrence ||
			!a[i].Created.Equal(b[i].Created) ||
			!slices.Equal(a[i].Subtasks, b[i].Subtasks) {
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
		if a[i].ID != b[i].ID || a[i].Subject != b[i].Subject || a[i].Title != b[i].Title ||
			a[i].Kind != b[i].Kind || a[i].Date != b[i].Date || a[i].Room != b[i].Room ||
			a[i].Notes != b[i].Notes || a[i].Prepared != b[i].Prepared ||
			!a[i].Created.Equal(b[i].Created) {
			return false
		}
	}
	return true
}

func notesEqual(a, b []SubjectNote) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].AcademicYear != b[i].AcademicYear || a[i].Subject != b[i].Subject ||
			a[i].Teacher != b[i].Teacher || a[i].Notes != b[i].Notes ||
			a[i].TargetGrade != b[i].TargetGrade || a[i].Credits != b[i].Credits ||
			!a[i].UpdatedAt.Equal(b[i].UpdatedAt) {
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
		if a[i].ID != b[i].ID || a[i].Subject != b[i].Subject || a[i].Minutes != b[i].Minutes ||
			a[i].Notes != b[i].Notes || a[i].TargetKind != b[i].TargetKind ||
			a[i].TargetID != b[i].TargetID || a[i].TargetTitle != b[i].TargetTitle ||
			!a[i].CompletedAt.Equal(b[i].CompletedAt) {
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

// DiffDiaries computes the delta of moving from snapshot base to snapshot target.
func DiffDiaries(base, target *Diary) DiaryDiff {
	if base == nil || target == nil {
		return DiaryDiff{}
	}

	yearConfigEdited := len(base.Years) == len(target.Years) && !slices.Equal(base.Years, target.Years)

	diff := DiaryDiff{
		GradesDelta:     len(target.Grades) - len(base.Grades),
		RemarksDelta:    len(target.Remarks) - len(base.Remarks),
		AttendanceDelta: len(target.Attendance) - len(base.Attendance),
		HWDelta:         len(target.Homeworks) - len(base.Homeworks),
		ExamsDelta:      len(target.Exams) - len(base.Exams),
		LessonsDelta:    len(target.Schedule) - len(base.Schedule),
		BellsDelta:      len(target.BellSchedule) - len(base.BellSchedule),
		NotesDelta:      len(target.Notes) - len(base.Notes),
		SessionsDelta:   len(target.StudySessions) - len(base.StudySessions),
		SnapshotsDelta:  len(target.PeriodSnapshots) - len(base.PeriodSnapshots),
		YearsDelta:      len(target.Years) - len(base.Years),
		SettingsChanged: base.Owner != target.Owner || base.Settings != target.Settings || yearConfigEdited,
	}

	if !diff.HasCountDeltas() && !diff.SettingsChanged {
		diff.ContentEdited = !gradesEqual(base.Grades, target.Grades) ||
			!remarksEqual(base.Remarks, target.Remarks) ||
			!attendanceEqual(base.Attendance, target.Attendance) ||
			!homeworksEqual(base.Homeworks, target.Homeworks) ||
			!examsEqual(base.Exams, target.Exams) ||
			!slices.Equal(base.Schedule, target.Schedule) ||
			!slices.Equal(base.BellSchedule, target.BellSchedule) ||
			!notesEqual(base.Notes, target.Notes) ||
			!sessionsEqual(base.StudySessions, target.StudySessions) ||
			!snapshotsEqual(base.PeriodSnapshots, target.PeriodSnapshots)
	}
	return diff
}

// HistoryEntryInfo describes one undoable mutation entry for the Undo History Log view.
type HistoryEntryInfo struct {
	StepsBack int
	Label     string
	Timestamp time.Time
	Diff      DiaryDiff
}

// History maintains a bounded stack of labeled diary snapshots for Undo/Redo and diff inspection.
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

// Clear drops all Undo and Redo entries (e.g. after syncing external DB mutations).
func (h *History) Clear() {
	h.undoStack = nil
	h.redoStack = nil
}

// PushLabeled records a timestamped, human-labeled snapshot before a mutation and clears redo history.
func (h *History) PushLabeled(snapshot *Diary, label string, now time.Time) {
	if snapshot == nil {
		return
	}
	h.undoStack = append(h.undoStack, historyEntry{
		snapshot:  snapshot.Clone(),
		label:     strings.TrimSpace(label),
		timestamp: resolveNow(now),
	})
	if len(h.undoStack) > h.maxSize {
		h.undoStack = h.undoStack[1:]
	}
	h.redoStack = nil
}

// Undo pops the previous snapshot and pushes current onto the redo stack.
func (h *History) Undo(current *Diary, now time.Time) (*Diary, bool) {
	if len(h.undoStack) == 0 {
		return nil, false
	}
	prev := h.undoStack[len(h.undoStack)-1]
	h.undoStack = h.undoStack[:len(h.undoStack)-1]
	if current != nil {
		h.redoStack = append(h.redoStack, historyEntry{
			snapshot:  current.Clone(),
			label:     prev.label,
			timestamp: resolveNow(now),
		})
	}
	return prev.snapshot, true
}

// Redo re-applies the most recently undone snapshot.
func (h *History) Redo(current *Diary, now time.Time) (*Diary, bool) {
	if len(h.redoStack) == 0 {
		return nil, false
	}
	next := h.redoStack[len(h.redoStack)-1]
	h.redoStack = h.redoStack[:len(h.redoStack)-1]
	if current != nil {
		h.undoStack = append(h.undoStack, historyEntry{
			snapshot:  current.Clone(),
			label:     next.label,
			timestamp: resolveNow(now),
		})
	}
	return next.snapshot, true
}

// UndoEntries returns up to limit recent undo steps (newest first) with live diffs vs. current.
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
			Label:     entry.label,
			Timestamp: entry.timestamp,
			Diff:      DiffDiaries(current, entry.snapshot),
		})
	}
	return out
}

// RestoreUndoAt reverts stepsBack mutations, preserving intermediate states on the redo stack.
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
