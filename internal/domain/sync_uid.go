package domain

import (
	"crypto/rand"
	"fmt"
	"strings"
)

// NewSyncUID generates a random RFC 4122 UUID v4 used as a globally unique,
// collision-free identifier for multi-device offline LWW synchronization.
func NewSyncUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// TombstoneKey returns the canonical deduplication key for a SyncTombstone.
// Prefers EntityUID when set so deletions never collide across devices with overlapping integer IDs.
func (tb SyncTombstone) Key() string {
	et := strings.ToLower(strings.TrimSpace(tb.EntityType))
	if uid := strings.TrimSpace(tb.EntityUID); uid != "" {
		return et + ":uid:" + uid
	}
	return fmt.Sprintf("%s:id:%d", et, tb.EntityID)
}

// EnsureSyncUIDs assigns a fresh UUID v4 to every synced entity that lacks one.
// Called at the end of Diary.Normalize so legacy/migrated records become collision-safe automatically.
func (d *Diary) EnsureSyncUIDs() {
	if d == nil {
		return
	}
	for i := range d.Grades {
		if d.Grades[i].SyncUID == "" {
			d.Grades[i].SyncUID = NewSyncUID()
		}
	}
	for i := range d.FinalGrades {
		if d.FinalGrades[i].SyncUID == "" {
			d.FinalGrades[i].SyncUID = NewSyncUID()
		}
	}
	for i := range d.Remarks {
		if d.Remarks[i].SyncUID == "" {
			d.Remarks[i].SyncUID = NewSyncUID()
		}
	}
	for i := range d.Attendance {
		if d.Attendance[i].SyncUID == "" {
			d.Attendance[i].SyncUID = NewSyncUID()
		}
	}
	for i := range d.Homeworks {
		if d.Homeworks[i].SyncUID == "" {
			d.Homeworks[i].SyncUID = NewSyncUID()
		}
	}
	for i := range d.Schedule {
		if d.Schedule[i].SyncUID == "" {
			d.Schedule[i].SyncUID = NewSyncUID()
		}
	}
	for i := range d.Activities {
		if d.Activities[i].SyncUID == "" {
			d.Activities[i].SyncUID = NewSyncUID()
		}
	}
	for i := range d.Exams {
		if d.Exams[i].SyncUID == "" {
			d.Exams[i].SyncUID = NewSyncUID()
		}
	}
	for i := range d.ReviewCards {
		if d.ReviewCards[i].SyncUID == "" {
			d.ReviewCards[i].SyncUID = NewSyncUID()
		}
	}
	for i := range d.StudySessions {
		if d.StudySessions[i].SyncUID == "" {
			d.StudySessions[i].SyncUID = NewSyncUID()
		}
	}
	for i := range d.WeeklyReviews {
		if d.WeeklyReviews[i].SyncUID == "" {
			d.WeeklyReviews[i].SyncUID = NewSyncUID()
		}
	}
	for i := range d.ReadingItems {
		if d.ReadingItems[i].SyncUID == "" {
			d.ReadingItems[i].SyncUID = NewSyncUID()
		}
	}
	for i := range d.PinnedTimeboxes {
		if d.PinnedTimeboxes[i].SyncUID == "" {
			d.PinnedTimeboxes[i].SyncUID = NewSyncUID()
		}
	}
}
