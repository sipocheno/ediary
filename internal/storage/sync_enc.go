package storage

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"ediary/internal/domain"
)

const SyncPacketFileName = "ediary-sync.enc"

// SyncReport summarizes a serverless encrypted LWW merge run against ediary-sync.enc.
type SyncReport struct {
	PacketPath        string `json:"packet_path"`
	SchemaVersion     int    `json:"schema_version,omitzero"`
	Merged            int    `json:"merged"`
	Updated           int    `json:"updated"`
	Deleted           int    `json:"deleted"`
	ConflictsResolved int    `json:"conflicts_resolved"`
	DryRun            bool   `json:"dry_run,omitzero"`
	CreatedPacket     bool   `json:"created_packet,omitzero"`
}

func newerTime(a, b time.Time) bool {
	if a.IsZero() && !b.IsZero() {
		return false
	}
	if !a.IsZero() && b.IsZero() {
		return true
	}
	return a.After(b)
}

func mergeByID[T any](
	entityType string,
	local, remote []T,
	getID func(T) int,
	getUpd func(T) time.Time,
	equal func(T, T) bool,
	tombstones map[string]time.Time,
	rep *SyncReport,
) []T {
	tsKey := func(id int) string {
		return fmt.Sprintf("%s:%d", entityType, id)
	}
	lMap := make(map[int]T, len(local))
	for _, x := range local {
		lMap[getID(x)] = x
	}
	rMap := make(map[int]T, len(remote))
	for _, x := range remote {
		rMap[getID(x)] = x
	}
	allIDs := make(map[int]struct{}, len(lMap)+len(rMap))
	for id := range lMap {
		allIDs[id] = struct{}{}
	}
	for id := range rMap {
		allIDs[id] = struct{}{}
	}
	ids := make([]int, 0, len(allIDs))
	for id := range allIDs {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	out := make([]T, 0, len(ids))
	for _, id := range ids {
		delAt, isDel := tombstones[tsKey(id)]
		lv, hasL := lMap[id]
		rv, hasR := rMap[id]
		switch {
		case hasL && hasR:
			lt, rt := getUpd(lv), getUpd(rv)
			best := lv
			bestT := lt
			if !equal(lv, rv) {
				rep.ConflictsResolved++
				if newerTime(rt, lt) {
					best = rv
					bestT = rt
					rep.Updated++
				}
			}
			if isDel && (bestT.IsZero() || delAt.After(bestT)) {
				rep.Deleted++
				continue
			}
			out = append(out, best)
		case hasL:
			if isDel && (getUpd(lv).IsZero() || delAt.After(getUpd(lv))) {
				rep.Deleted++
				continue
			}
			out = append(out, lv)
		case hasR:
			if isDel && (getUpd(rv).IsZero() || delAt.After(getUpd(rv))) {
				rep.Deleted++
				continue
			}
			out = append(out, rv)
			rep.Merged++
		}
	}
	return out
}

// MergeDiariesLWW deterministically merges remote into local using Last-Write-Wins timestamps
// and sync_tombstones dominance (deletion wins if tombstone.DeletedAt > record.UpdatedAt).
func MergeDiariesLWW(local, remote *domain.Diary, now time.Time) (*domain.Diary, SyncReport) {
	rep := SyncReport{}
	if local == nil && remote == nil {
		return nil, rep
	}
	if local == nil {
		return remote.Clone(), rep
	}
	if remote == nil {
		return local.Clone(), rep
	}

	merged := local.Clone()

	// Union tombstones keeping latest deletion timestamp per (entity_type, entity_id).
	tsMap := make(map[string]time.Time)
	tsSlice := make(map[string]domain.SyncTombstone)
	addTS := func(tb domain.SyncTombstone) {
		k := fmt.Sprintf("%s:%d", tb.EntityType, tb.EntityID)
		if prev, ok := tsMap[k]; !ok || tb.DeletedAt.After(prev) {
			tsMap[k] = tb.DeletedAt
			tsSlice[k] = tb
		}
	}
	for _, tb := range local.Tombstones {
		addTS(tb)
	}
	for _, tb := range remote.Tombstones {
		addTS(tb)
	}
	merged.Tombstones = make([]domain.SyncTombstone, 0, len(tsSlice))
	for _, tb := range tsSlice {
		merged.Tombstones = append(merged.Tombstones, tb)
	}

	merged.Grades = mergeByID("grade", local.Grades, remote.Grades,
		func(g domain.Grade) int { return g.ID },
		func(g domain.Grade) time.Time { return g.UpdatedAt },
		func(a, b domain.Grade) bool {
			return a.Value100 == b.Value100 && a.Subject == b.Subject && a.Weight == b.Weight &&
				a.Period == b.Period && a.Comment == b.Comment && a.Draft == b.Draft
		}, tsMap, &rep)

	merged.Remarks = mergeByID("remark", local.Remarks, remote.Remarks,
		func(r domain.Remark) int { return r.ID },
		func(r domain.Remark) time.Time { return r.UpdatedAt },
		func(a, b domain.Remark) bool {
			return a.Subject == b.Subject && a.Period == b.Period && a.Text == b.Text && a.Resolved == b.Resolved
		}, tsMap, &rep)

	merged.Attendance = mergeByID("attendance", local.Attendance, remote.Attendance,
		func(a domain.Attendance) int { return a.ID },
		func(a domain.Attendance) time.Time { return a.UpdatedAt },
		func(a, b domain.Attendance) bool {
			return a.Subject == b.Subject && a.Period == b.Period && a.Kind == b.Kind &&
				a.Lessons == b.Lessons && a.Reason == b.Reason
		}, tsMap, &rep)

	merged.Schedule = mergeByID("lesson", local.Schedule, remote.Schedule,
		func(l domain.Lesson) int { return l.ID },
		func(l domain.Lesson) time.Time { return l.UpdatedAt },
		func(a, b domain.Lesson) bool {
			return a.Day == b.Day && a.StartTime == b.StartTime && a.Subject == b.Subject &&
				a.Room == b.Room && a.WeekParity == b.WeekParity
		}, tsMap, &rep)

	merged.Homeworks = mergeByID("homework", local.Homeworks, remote.Homeworks,
		func(h domain.Homework) int { return h.ID },
		func(h domain.Homework) time.Time { return h.UpdatedAt },
		func(a, b domain.Homework) bool {
			return a.Task == b.Task && a.Done == b.Done && a.DueDate == b.DueDate &&
				a.Priority == b.Priority && slices.Equal(a.Subtasks, b.Subtasks)
		}, tsMap, &rep)

	merged.Exams = mergeByID("exam", local.Exams, remote.Exams,
		func(e domain.Exam) int { return e.ID },
		func(e domain.Exam) time.Time { return e.UpdatedAt },
		func(a, b domain.Exam) bool {
			return a.Title == b.Title && a.Date == b.Date && a.Prepared == b.Prepared && a.Notes == b.Notes
		}, tsMap, &rep)

	merged.ReviewCards = mergeByID("review_card", local.ReviewCards, remote.ReviewCards,
		func(c domain.ReviewCard) int { return c.ID },
		func(c domain.ReviewCard) time.Time {
			if !c.UpdatedAt.IsZero() {
				return c.UpdatedAt
			}
			return c.LastReview
		},
		func(a, b domain.ReviewCard) bool {
			return a.Prompt == b.Prompt && a.Answer == b.Answer &&
				a.IntervalDays == b.IntervalDays && a.Repetitions == b.Repetitions && a.Lapses == b.Lapses
		}, tsMap, &rep)

	merged.StudySessions = mergeByID("study_session", local.StudySessions, remote.StudySessions,
		func(s domain.StudySession) int { return s.ID },
		func(s domain.StudySession) time.Time { return s.UpdatedAt },
		func(a, b domain.StudySession) bool {
			return a.Subject == b.Subject && a.Minutes == b.Minutes && a.CompletedAt.Equal(b.CompletedAt)
		}, tsMap, &rep)

	merged.WeeklyReviews = mergeByID("weekly_review", local.WeeklyReviews, remote.WeeklyReviews,
		func(w domain.WeeklyReview) int { return w.ID },
		func(w domain.WeeklyReview) time.Time {
			if !w.UpdatedAt.IsZero() {
				return w.UpdatedAt
			}
			return w.CompletedAt
		},
		func(a, b domain.WeeklyReview) bool {
			return a.WeekStart == b.WeekStart && a.WinNote == b.WinNote && a.FocusNote == b.FocusNote && a.HealthScore == b.HealthScore
		}, tsMap, &rep)

	merged.ReadingItems = mergeByID("reading_item", local.ReadingItems, remote.ReadingItems,
		func(r domain.ReadingItem) int { return r.ID },
		func(r domain.ReadingItem) time.Time { return r.UpdatedAt },
		func(a, b domain.ReadingItem) bool { return a == b }, tsMap, &rep)

	merged.PinnedTimeboxes = mergeByID("pinned_timebox", local.PinnedTimeboxes, remote.PinnedTimeboxes,
		func(p domain.PinnedTimebox) int { return p.ID },
		func(p domain.PinnedTimebox) time.Time { return p.UpdatedAt },
		func(a, b domain.PinnedTimebox) bool { return a == b }, tsMap, &rep)

	merged.Normalize(now)
	return merged, rep
}

// SyncEncryptedDir synchronizes store with an encrypted JSON v2 packet ediary-sync.enc inside syncDir
// (AES-256-GCM + PBKDF2-HMAC-SHA256 200k iterations), creating a local backup before applying edits
// and logging mutations under [SYNC] in undo_log.
func SyncEncryptedDir(store Store, syncDir, passphrase string, dryRun bool, now time.Time) (SyncReport, error) {
	syncDir = ExpandUserPath(syncDir)
	if syncDir == "" {
		return SyncReport{}, fmt.Errorf("sync directory path is required")
	}
	if err := os.MkdirAll(syncDir, 0o700); err != nil {
		return SyncReport{}, fmt.Errorf("create sync dir: %w", err)
	}
	packetPath := filepath.Join(syncDir, SyncPacketFileName)
	rep := SyncReport{PacketPath: packetPath, DryRun: dryRun}

	local, err := store.Load()
	if err != nil {
		return rep, err
	}

	var remote *domain.Diary
	if rawBlob, rErr := os.ReadFile(packetPath); rErr == nil {
		plain, dErr := DecryptBytes(rawBlob, passphrase)
		if dErr != nil {
			return rep, dErr
		}
		var rDiary domain.Diary
		if jErr := json.Unmarshal(plain, &rDiary); jErr != nil {
			return rep, fmt.Errorf("%w: decode sync packet: %v", ErrDatabaseCorrupted, jErr)
		}
		if rDiary.SchemaVersion > domain.CurrentSchemaVersion {
			return rep, fmt.Errorf("sync packet uses newer schema v%d (this binary supports up to v%d); upgrade ediary before syncing to prevent data loss", rDiary.SchemaVersion, domain.CurrentSchemaVersion)
		}
		rep.SchemaVersion = rDiary.SchemaVersion
		rDiary.Normalize(now)
		remote = &rDiary
	} else if os.IsNotExist(rErr) {
		rep.CreatedPacket = true
		rep.SchemaVersion = domain.CurrentSchemaVersion
	} else {
		return rep, rErr
	}

	merged, mergeRep := MergeDiariesLWW(local, remote, now)
	rep.Merged = mergeRep.Merged
	rep.Updated = mergeRep.Updated
	rep.Deleted = mergeRep.Deleted
	rep.ConflictsResolved = mergeRep.ConflictsResolved

	if dryRun {
		return rep, nil
	}

	// Safety backup before mutating local DB.
	if remote != nil && (rep.Merged > 0 || rep.Updated > 0 || rep.Deleted > 0) {
		if _, bErr := store.Backup(); bErr != nil {
			return rep, fmt.Errorf("safety backup before sync: %w", bErr)
		}
		if _, err := store.UpdateWithMeta(domain.OriginSync, "Encrypted folder sync", func(d *domain.Diary) error {
			*d = *merged.Clone()
			return nil
		}); err != nil {
			return rep, err
		}
	}

	// Atomically write updated encrypted packet back to syncDir.
	plainBytes, err := json.Marshal(merged)
	if err != nil {
		return rep, err
	}
	sealed, err := EncryptBytes(plainBytes, passphrase)
	if err != nil {
		return rep, err
	}
	if err := writeFileAtomic(packetPath, sealed, privateFilePerm); err != nil {
		return rep, err
	}
	return rep, nil
}
