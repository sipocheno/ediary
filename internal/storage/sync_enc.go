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

func entityMatchKey(entityType, uid string, id int) string {
	if uid != "" {
		return entityType + ":uid:" + uid
	}
	return fmt.Sprintf("%s:id:%d", entityType, id)
}

func mergeByUID[T any](
	entityType string,
	local, remote []T,
	getID func(T) int,
	setID func(*T, int),
	getUID func(T) string,
	getUpd func(T) time.Time,
	equal func(T, T) bool,
	tombstones map[string]time.Time,
	rep *SyncReport,
) []T {
	tsLookup := func(item T) (time.Time, bool) {
		if uid := getUID(item); uid != "" {
			if delAt, ok := tombstones[entityType+":uid:"+uid]; ok {
				return delAt, true
			}
			// Legacy fallback: only match id-only tombstones if there is no uid match.
			return time.Time{}, false
		}
		if delAt, ok := tombstones[fmt.Sprintf("%s:id:%d", entityType, getID(item))]; ok {
			return delAt, true
		}
		return time.Time{}, false
	}

	lMap := make(map[string]T, len(local))
	usedIDs := make(map[int]bool, len(local)+len(remote))
	maxID := 0
	for _, x := range local {
		k := entityMatchKey(entityType, getUID(x), getID(x))
		lMap[k] = x
		if id := getID(x); id > 0 {
			usedIDs[id] = true
			if id > maxID {
				maxID = id
			}
		}
	}
	rMap := make(map[string]T, len(remote))
	for _, x := range remote {
		k := entityMatchKey(entityType, getUID(x), getID(x))
		rMap[k] = x
		if id := getID(x); id > maxID {
			maxID = id
		}
	}

	allKeys := make(map[string]struct{}, len(lMap)+len(rMap))
	for k := range lMap {
		allKeys[k] = struct{}{}
	}
	for k := range rMap {
		allKeys[k] = struct{}{}
	}
	keys := make([]string, 0, len(allKeys))
	for k := range allKeys {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	out := make([]T, 0, len(keys))
	for _, k := range keys {
		lv, hasL := lMap[k]
		rv, hasR := rMap[k]
		switch {
		case hasL && hasR:
			delAt, isDel := tsLookup(lv)
			lt, rt := getUpd(lv), getUpd(rv)
			best := lv
			bestT := lt
			if !equal(lv, rv) {
				rep.ConflictsResolved++
				if newerTime(rt, lt) {
					// Preserve local integer ID to keep internal foreign refs stable.
					setID(&rv, getID(lv))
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
			delAt, isDel := tsLookup(lv)
			if isDel && (getUpd(lv).IsZero() || delAt.After(getUpd(lv))) {
				rep.Deleted++
				continue
			}
			out = append(out, lv)
		case hasR:
			delAt, isDel := tsLookup(rv)
			if isDel && (getUpd(rv).IsZero() || delAt.After(getUpd(rv))) {
				rep.Deleted++
				continue
			}
			// Assign a collision-free integer ID if another distinct record already owns rv's ID.
			if rid := getID(rv); rid <= 0 || usedIDs[rid] {
				maxID++
				setID(&rv, maxID)
			}
			usedIDs[getID(rv)] = true
			out = append(out, rv)
			rep.Merged++
		}
	}
	slices.SortFunc(out, func(a, b T) int {
		if getID(a) < getID(b) {
			return -1
		}
		if getID(a) > getID(b) {
			return 1
		}
		return 0
	})
	return out
}

// MergeDiariesLWW deterministically merges remote into local using Last-Write-Wins timestamps,
// globally unique sync_uid matching (preventing ID=1 collisions across fresh offline devices),
// and sync_tombstones dominance (deletion wins if tombstone.DeletedAt > record.UpdatedAt).
func MergeDiariesLWW(local, remote *domain.Diary, now time.Time) (*domain.Diary, SyncReport) {
	rep := SyncReport{}
	if local == nil && remote == nil {
		return nil, rep
	}
	if local == nil {
		cp := remote.Clone()
		cp.Normalize(now)
		return cp, rep
	}
	if remote == nil {
		cp := local.Clone()
		cp.Normalize(now)
		return cp, rep
	}

	merged := local.Clone()

	// Union tombstones keeping latest deletion timestamp per tombstone Key().
	tsMap := make(map[string]time.Time)
	tsSlice := make(map[string]domain.SyncTombstone)
	addTS := func(tb domain.SyncTombstone) {
		k := tb.Key()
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

	merged.Grades = mergeByUID("grade", local.Grades, remote.Grades,
		func(g domain.Grade) int { return g.ID },
		func(g *domain.Grade, id int) { g.ID = id },
		func(g domain.Grade) string { return g.SyncUID },
		func(g domain.Grade) time.Time { return g.UpdatedAt },
		func(a, b domain.Grade) bool {
			return a.AcademicYear == b.AcademicYear && a.Value100 == b.Value100 && a.Subject == b.Subject &&
				a.Weight == b.Weight && a.Period == b.Period && a.Category == b.Category &&
				a.Comment == b.Comment && a.Draft == b.Draft && a.Date.Equal(b.Date)
		}, tsMap, &rep)

	merged.FinalGrades = mergeByUID("final_grade", local.FinalGrades, remote.FinalGrades,
		func(f domain.FinalGrade) int { return f.ID },
		func(f *domain.FinalGrade, id int) { f.ID = id },
		func(f domain.FinalGrade) string { return f.SyncUID },
		func(f domain.FinalGrade) time.Time { return f.UpdatedAt },
		func(a, b domain.FinalGrade) bool {
			return a.AcademicYear == b.AcademicYear && a.Subject == b.Subject && a.Kind == b.Kind &&
				a.Period == b.Period && a.Value100 == b.Value100 && a.RawValue == b.RawValue &&
				a.Source == b.Source && a.Comment == b.Comment
		}, tsMap, &rep)

	merged.Remarks = mergeByUID("remark", local.Remarks, remote.Remarks,
		func(r domain.Remark) int { return r.ID },
		func(r *domain.Remark, id int) { r.ID = id },
		func(r domain.Remark) string { return r.SyncUID },
		func(r domain.Remark) time.Time { return r.UpdatedAt },
		func(a, b domain.Remark) bool {
			return a.AcademicYear == b.AcademicYear && a.Subject == b.Subject && a.Period == b.Period &&
				a.Text == b.Text && a.Topic == b.Topic && a.Resolved == b.Resolved && a.Date.Equal(b.Date)
		}, tsMap, &rep)

	merged.Attendance = mergeByUID("attendance", local.Attendance, remote.Attendance,
		func(a domain.Attendance) int { return a.ID },
		func(a *domain.Attendance, id int) { a.ID = id },
		func(a domain.Attendance) string { return a.SyncUID },
		func(a domain.Attendance) time.Time { return a.UpdatedAt },
		func(a, b domain.Attendance) bool {
			return a.AcademicYear == b.AcademicYear && a.Subject == b.Subject && a.Period == b.Period &&
				a.Kind == b.Kind && a.Lessons == b.Lessons && a.Reason == b.Reason && a.Date.Equal(b.Date)
		}, tsMap, &rep)

	merged.Schedule = mergeByUID("lesson", local.Schedule, remote.Schedule,
		func(l domain.Lesson) int { return l.ID },
		func(l *domain.Lesson, id int) { l.ID = id },
		func(l domain.Lesson) string { return l.SyncUID },
		func(l domain.Lesson) time.Time { return l.UpdatedAt },
		func(a, b domain.Lesson) bool {
			return a.AcademicYear == b.AcademicYear && a.Day == b.Day && a.StartTime == b.StartTime &&
				a.Subject == b.Subject && a.Room == b.Room && a.WeekParity == b.WeekParity
		}, tsMap, &rep)

	merged.Activities = mergeByUID("activity", local.Activities, remote.Activities,
		func(a domain.Activity) int { return a.ID },
		func(a *domain.Activity, id int) { a.ID = id },
		func(a domain.Activity) string { return a.SyncUID },
		func(a domain.Activity) time.Time { return a.UpdatedAt },
		func(a, b domain.Activity) bool {
			return a.AcademicYear == b.AcademicYear && a.Title == b.Title && a.Category == b.Category &&
				a.Day == b.Day && a.StartTime == b.StartTime && a.EndTime == b.EndTime &&
				a.Location == b.Location && a.Color == b.Color && a.Notes == b.Notes && a.Enabled == b.Enabled
		}, tsMap, &rep)

	merged.Homeworks = mergeByUID("homework", local.Homeworks, remote.Homeworks,
		func(h domain.Homework) int { return h.ID },
		func(h *domain.Homework, id int) { h.ID = id },
		func(h domain.Homework) string { return h.SyncUID },
		func(h domain.Homework) time.Time { return h.UpdatedAt },
		func(a, b domain.Homework) bool {
			return a.AcademicYear == b.AcademicYear && a.Subject == b.Subject && a.Task == b.Task &&
				a.Done == b.Done && a.DueDate == b.DueDate && a.Priority == b.Priority &&
				a.Recurrence == b.Recurrence && a.EstMinutes == b.EstMinutes && a.Link == b.Link &&
				a.Notes == b.Notes && a.DismissedAssessment == b.DismissedAssessment &&
				slices.Equal(a.Tags, b.Tags) && slices.Equal(a.Subtasks, b.Subtasks)
		}, tsMap, &rep)

	merged.Exams = mergeByUID("exam", local.Exams, remote.Exams,
		func(e domain.Exam) int { return e.ID },
		func(e *domain.Exam, id int) { e.ID = id },
		func(e domain.Exam) string { return e.SyncUID },
		func(e domain.Exam) time.Time { return e.UpdatedAt },
		func(a, b domain.Exam) bool {
			return a.AcademicYear == b.AcademicYear && a.Subject == b.Subject && a.Title == b.Title &&
				a.Kind == b.Kind && a.Date == b.Date && a.Room == b.Room &&
				a.Prepared == b.Prepared && a.Notes == b.Notes
		}, tsMap, &rep)

	merged.ReviewCards = mergeByUID("review_card", local.ReviewCards, remote.ReviewCards,
		func(c domain.ReviewCard) int { return c.ID },
		func(c *domain.ReviewCard, id int) { c.ID = id },
		func(c domain.ReviewCard) string { return c.SyncUID },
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

	merged.StudySessions = mergeByUID("study_session", local.StudySessions, remote.StudySessions,
		func(s domain.StudySession) int { return s.ID },
		func(s *domain.StudySession, id int) { s.ID = id },
		func(s domain.StudySession) string { return s.SyncUID },
		func(s domain.StudySession) time.Time { return s.UpdatedAt },
		func(a, b domain.StudySession) bool {
			return a.Subject == b.Subject && a.Minutes == b.Minutes && a.CompletedAt.Equal(b.CompletedAt)
		}, tsMap, &rep)

	merged.WeeklyReviews = mergeByUID("weekly_review", local.WeeklyReviews, remote.WeeklyReviews,
		func(w domain.WeeklyReview) int { return w.ID },
		func(w *domain.WeeklyReview, id int) { w.ID = id },
		func(w domain.WeeklyReview) string { return w.SyncUID },
		func(w domain.WeeklyReview) time.Time {
			if !w.UpdatedAt.IsZero() {
				return w.UpdatedAt
			}
			return w.CompletedAt
		},
		func(a, b domain.WeeklyReview) bool {
			return a.WeekStart == b.WeekStart && a.WinNote == b.WinNote && a.FocusNote == b.FocusNote && a.HealthScore == b.HealthScore
		}, tsMap, &rep)

	merged.ReadingItems = mergeByUID("reading_item", local.ReadingItems, remote.ReadingItems,
		func(r domain.ReadingItem) int { return r.ID },
		func(r *domain.ReadingItem, id int) { r.ID = id },
		func(r domain.ReadingItem) string { return r.SyncUID },
		func(r domain.ReadingItem) time.Time { return r.UpdatedAt },
		func(a, b domain.ReadingItem) bool { return a == b }, tsMap, &rep)

	merged.PinnedTimeboxes = mergeByUID("pinned_timebox", local.PinnedTimeboxes, remote.PinnedTimeboxes,
		func(p domain.PinnedTimebox) int { return p.ID },
		func(p *domain.PinnedTimebox, id int) { p.ID = id },
		func(p domain.PinnedTimebox) string { return p.SyncUID },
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

	// Safety backup before mutating local DB (including when only tombstones changed).
	if remote != nil && (rep.Merged > 0 || rep.Updated > 0 || rep.Deleted > 0 || len(merged.Tombstones) != len(local.Tombstones)) {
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
