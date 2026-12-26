package storage

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// mergeByUID merges local and remote slices using SyncUID LWW matching and returns
// (mergedSlice, remoteOldIDToMergedID, newlyMergedUIDs).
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
) ([]T, map[int]int, map[string]bool) {
	tsLookup := func(item T) (time.Time, bool) {
		if uid := getUID(item); uid != "" {
			if delAt, ok := tombstones[entityType+":uid:"+uid]; ok {
				return delAt, true
			}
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

	idMap := make(map[int]int, len(remote))
	fromRemote := make(map[string]bool)
	out := make([]T, 0, len(keys))
	for _, k := range keys {
		lv, hasL := lMap[k]
		rv, hasR := rMap[k]
		switch {
		case hasL && hasR:
			origRID := getID(rv)
			delAt, isDel := tsLookup(lv)
			lt, rt := getUpd(lv), getUpd(rv)
			best := lv
			bestT := lt
			if !equal(lv, rv) {
				rep.ConflictsResolved++
				if newerTime(rt, lt) {
					setID(&rv, getID(lv))
					best = rv
					bestT = rt
					rep.Updated++
					if u := getUID(rv); u != "" {
						fromRemote[u] = true
					}
				}
			}
			if origRID > 0 {
				idMap[origRID] = getID(best)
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
			origRID := getID(rv)
			delAt, isDel := tsLookup(rv)
			if isDel && (getUpd(rv).IsZero() || delAt.After(getUpd(rv))) {
				rep.Deleted++
				continue
			}
			if rid := origRID; rid <= 0 || usedIDs[rid] {
				maxID++
				setID(&rv, maxID)
			}
			finalID := getID(rv)
			usedIDs[finalID] = true
			if origRID > 0 {
				idMap[origRID] = finalID
			}
			if u := getUID(rv); u != "" {
				fromRemote[u] = true
			}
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
	return out, idMap, fromRemote
}

func mergeSubjectsLWW(local, remote []domain.Subject, rep *SyncReport) []domain.Subject {
	type sKey struct{ year, name string }
	keyOf := func(s domain.Subject) sKey {
		return sKey{year: s.AcademicYear, name: strings.ToLower(strings.TrimSpace(s.Name))}
	}
	lMap := make(map[sKey]domain.Subject, len(local))
	usedIDs := make(map[int]bool, len(local)+len(remote))
	maxID := 0
	for _, s := range local {
		lMap[keyOf(s)] = s
		if s.ID > 0 {
			usedIDs[s.ID] = true
			if s.ID > maxID {
				maxID = s.ID
			}
		}
	}
	rMap := make(map[sKey]domain.Subject, len(remote))
	for _, s := range remote {
		rMap[keyOf(s)] = s
		if s.ID > maxID {
			maxID = s.ID
		}
	}
	all := make(map[sKey]struct{}, len(lMap)+len(rMap))
	for k := range lMap {
		all[k] = struct{}{}
	}
	for k := range rMap {
		all[k] = struct{}{}
	}
	out := make([]domain.Subject, 0, len(all))
	for k := range all {
		ls, hasL := lMap[k]
		rs, hasR := rMap[k]
		switch {
		case hasL && hasR:
			eq := ls.Teacher == rs.Teacher && ls.Color == rs.Color && ls.Credits == rs.Credits &&
				ls.TargetGrade100 == rs.TargetGrade100 && ls.SyllabusMode == rs.SyllabusMode &&
				ls.DropLowest == rs.DropLowest && ls.Notes == rs.Notes &&
				ls.AttestationType == rs.AttestationType && ls.MaxPoints == rs.MaxPoints &&
				ls.BRSPass == rs.BRSPass && ls.BRSGood == rs.BRSGood && ls.BRSExcellent == rs.BRSExcellent &&
				ls.RetakesCount == rs.RetakesCount && ls.SessionDate == rs.SessionDate &&
				ls.SessionRoom == rs.SessionRoom && maps.Equal(ls.CategoryWeights, rs.CategoryWeights) &&
				slices.Equal(ls.Checkpoints, rs.Checkpoints)
			if !eq {
				rep.ConflictsResolved++
				if newerTime(rs.UpdatedAt, ls.UpdatedAt) {
					rs.ID = ls.ID
					out = append(out, rs)
					rep.Updated++
					continue
				}
			}
			out = append(out, ls)
		case hasL:
			out = append(out, ls)
		default:
			if rs.ID <= 0 || usedIDs[rs.ID] {
				maxID++
				rs.ID = maxID
			}
			usedIDs[rs.ID] = true
			out = append(out, rs)
			rep.Merged++
		}
	}
	return out
}

func mergeExamPrepTracksLWW(local, remote []domain.ExamPrepTrack, examMap map[int]int, rep *SyncReport) ([]domain.ExamPrepTrack, map[int]int) {
	type tKey struct{ year, title, examType string }
	keyOf := func(tr domain.ExamPrepTrack) tKey {
		return tKey{
			year:     tr.AcademicYear,
			title:    strings.ToLower(strings.TrimSpace(tr.Title)),
			examType: strings.ToLower(strings.TrimSpace(tr.ExamType)),
		}
	}
	lMap := make(map[tKey]domain.ExamPrepTrack, len(local))
	usedIDs := make(map[int]bool, len(local)+len(remote))
	maxID := 0
	for _, tr := range local {
		lMap[keyOf(tr)] = tr
		if tr.ID > 0 {
			usedIDs[tr.ID] = true
			if tr.ID > maxID {
				maxID = tr.ID
			}
		}
	}
	rMap := make(map[tKey]domain.ExamPrepTrack, len(remote))
	for _, tr := range remote {
		rMap[keyOf(tr)] = tr
		if tr.ID > maxID {
			maxID = tr.ID
		}
	}
	all := make(map[tKey]struct{}, len(lMap)+len(rMap))
	for k := range lMap {
		all[k] = struct{}{}
	}
	for k := range rMap {
		all[k] = struct{}{}
	}
	trackMap := make(map[int]int, len(remote))
	out := make([]domain.ExamPrepTrack, 0, len(all))
	for k := range all {
		lt, hasL := lMap[k]
		rt, hasR := rMap[k]
		switch {
		case hasL && hasR:
			origRID := rt.ID
			if newerTime(rt.UpdatedAt, lt.UpdatedAt) {
				rt.ID = lt.ID
				if rt.ExamID > 0 {
					if mapped, ok := examMap[rt.ExamID]; ok {
						rt.ExamID = mapped
					}
				}
				out = append(out, rt)
				rep.Updated++
			} else {
				out = append(out, lt)
			}
			if origRID > 0 {
				trackMap[origRID] = lt.ID
			}
		case hasL:
			out = append(out, lt)
		default:
			origRID := rt.ID
			if rt.ID <= 0 || usedIDs[rt.ID] {
				maxID++
				rt.ID = maxID
			}
			usedIDs[rt.ID] = true
			if rt.ExamID > 0 {
				if mapped, ok := examMap[rt.ExamID]; ok {
					rt.ExamID = mapped
				}
			}
			if origRID > 0 {
				trackMap[origRID] = rt.ID
			}
			out = append(out, rt)
			rep.Merged++
		}
	}
	return out, trackMap
}

func remapID(m map[int]int, id int) int {
	if id <= 0 {
		return 0
	}
	if next, ok := m[id]; ok {
		return next
	}
	return id
}

// MergeDiariesLWW deterministically merges remote into local using Last-Write-Wins timestamps,
// globally unique sync_uid matching (preventing ID=1 collisions across fresh offline devices),
// foreign-key remapping when colliding integer IDs are renumbered, full auxiliary table merges,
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

	// Merge academic years, period ranges, bells, holidays, and subjects.
	yearSeen := make(map[string]bool, len(local.Years))
	for _, y := range local.Years {
		yearSeen[y.Year] = true
	}
	for _, y := range remote.Years {
		if !yearSeen[y.Year] {
			merged.Years = append(merged.Years, y)
			yearSeen[y.Year] = true
		}
	}

	type ypKey struct {
		year   string
		period int
	}
	prSeen := make(map[ypKey]bool, len(local.PeriodRanges))
	for _, pr := range local.PeriodRanges {
		prSeen[ypKey{pr.AcademicYear, pr.Period}] = true
	}
	for _, pr := range remote.PeriodRanges {
		k := ypKey{pr.AcademicYear, pr.Period}
		if !prSeen[k] {
			merged.PeriodRanges = append(merged.PeriodRanges, pr)
			prSeen[k] = true
		}
	}

	snapSeen := make(map[ypKey]bool, len(local.PeriodSnapshots))
	for _, sn := range local.PeriodSnapshots {
		snapSeen[ypKey{sn.AcademicYear, sn.Period}] = true
	}
	for _, sn := range remote.PeriodSnapshots {
		k := ypKey{sn.AcademicYear, sn.Period}
		if !snapSeen[k] {
			merged.PeriodSnapshots = append(merged.PeriodSnapshots, sn)
			snapSeen[k] = true
		}
	}

	type ybKey struct {
		year string
		num  int
	}
	bellSeen := make(map[ybKey]bool, len(local.BellSchedule))
	for _, bs := range local.BellSchedule {
		bellSeen[ybKey{bs.AcademicYear, bs.LessonNumber}] = true
	}
	for _, bs := range remote.BellSchedule {
		k := ybKey{bs.AcademicYear, bs.LessonNumber}
		if !bellSeen[k] {
			merged.BellSchedule = append(merged.BellSchedule, bs)
			bellSeen[k] = true
		}
	}

	type holKey struct{ year, name, start string }
	holSeen := make(map[holKey]bool, len(local.Holidays))
	maxHolID := 0
	for _, h := range local.Holidays {
		holSeen[holKey{h.AcademicYear, h.Name, h.StartDate}] = true
		if h.ID > maxHolID {
			maxHolID = h.ID
		}
	}
	for _, h := range remote.Holidays {
		k := holKey{h.AcademicYear, h.Name, h.StartDate}
		if !holSeen[k] {
			maxHolID++
			h.ID = maxHolID
			merged.Holidays = append(merged.Holidays, h)
			holSeen[k] = true
		}
	}

	merged.Subjects = mergeSubjectsLWW(local.Subjects, remote.Subjects, &rep)

	var gradeMap, hwMap, examMap, lessonMap, cardMap, readingMap map[int]int
	var cardFromRemote, sessFromRemote, timeboxFromRemote, readingFromRemote map[string]bool

	merged.Grades, gradeMap, _ = mergeByUID("grade", local.Grades, remote.Grades,
		func(g domain.Grade) int { return g.ID },
		func(g *domain.Grade, id int) { g.ID = id },
		func(g domain.Grade) string { return g.SyncUID },
		func(g domain.Grade) time.Time { return g.UpdatedAt },
		func(a, b domain.Grade) bool {
			return a.AcademicYear == b.AcademicYear && a.Value100 == b.Value100 && a.Subject == b.Subject &&
				a.Weight == b.Weight && a.Period == b.Period && a.Category == b.Category &&
				a.Comment == b.Comment && a.Draft == b.Draft && a.Date.Equal(b.Date)
		}, tsMap, &rep)

	merged.FinalGrades, _, _ = mergeByUID("final_grade", local.FinalGrades, remote.FinalGrades,
		func(f domain.FinalGrade) int { return f.ID },
		func(f *domain.FinalGrade, id int) { f.ID = id },
		func(f domain.FinalGrade) string { return f.SyncUID },
		func(f domain.FinalGrade) time.Time { return f.UpdatedAt },
		func(a, b domain.FinalGrade) bool {
			return a.AcademicYear == b.AcademicYear && a.Subject == b.Subject && a.Kind == b.Kind &&
				a.Period == b.Period && a.Value100 == b.Value100 && a.RawValue == b.RawValue &&
				a.Source == b.Source && a.Comment == b.Comment
		}, tsMap, &rep)

	merged.Remarks, _, _ = mergeByUID("remark", local.Remarks, remote.Remarks,
		func(r domain.Remark) int { return r.ID },
		func(r *domain.Remark, id int) { r.ID = id },
		func(r domain.Remark) string { return r.SyncUID },
		func(r domain.Remark) time.Time { return r.UpdatedAt },
		func(a, b domain.Remark) bool {
			return a.AcademicYear == b.AcademicYear && a.Subject == b.Subject && a.Period == b.Period &&
				a.Text == b.Text && a.Topic == b.Topic && a.Resolved == b.Resolved && a.Date.Equal(b.Date)
		}, tsMap, &rep)

	merged.Attendance, _, _ = mergeByUID("attendance", local.Attendance, remote.Attendance,
		func(a domain.Attendance) int { return a.ID },
		func(a *domain.Attendance, id int) { a.ID = id },
		func(a domain.Attendance) string { return a.SyncUID },
		func(a domain.Attendance) time.Time { return a.UpdatedAt },
		func(a, b domain.Attendance) bool {
			return a.AcademicYear == b.AcademicYear && a.Subject == b.Subject && a.Period == b.Period &&
				a.Kind == b.Kind && a.Lessons == b.Lessons && a.Reason == b.Reason && a.Date.Equal(b.Date)
		}, tsMap, &rep)

	merged.Schedule, lessonMap, _ = mergeByUID("lesson", local.Schedule, remote.Schedule,
		func(l domain.Lesson) int { return l.ID },
		func(l *domain.Lesson, id int) { l.ID = id },
		func(l domain.Lesson) string { return l.SyncUID },
		func(l domain.Lesson) time.Time { return l.UpdatedAt },
		func(a, b domain.Lesson) bool {
			return a.AcademicYear == b.AcademicYear && a.Day == b.Day && a.StartTime == b.StartTime &&
				a.Subject == b.Subject && a.Room == b.Room && a.WeekParity == b.WeekParity
		}, tsMap, &rep)

	// Merge schedule overrides remapping base LessonID.
	type ovKey struct {
		year, date string
		lessonID   int
		start      string
	}
	ovSeen := make(map[ovKey]bool, len(local.ScheduleOverrides))
	maxOvID := 0
	for _, ov := range local.ScheduleOverrides {
		ovSeen[ovKey{ov.AcademicYear, ov.Date, ov.LessonID, ov.StartTime}] = true
		if ov.ID > maxOvID {
			maxOvID = ov.ID
		}
	}
	for _, ov := range remote.ScheduleOverrides {
		ov.LessonID = remapID(lessonMap, ov.LessonID)
		k := ovKey{ov.AcademicYear, ov.Date, ov.LessonID, ov.StartTime}
		if !ovSeen[k] {
			maxOvID++
			ov.ID = maxOvID
			merged.ScheduleOverrides = append(merged.ScheduleOverrides, ov)
			ovSeen[k] = true
		}
	}

	merged.Activities, _, _ = mergeByUID("activity", local.Activities, remote.Activities,
		func(a domain.Activity) int { return a.ID },
		func(a *domain.Activity, id int) { a.ID = id },
		func(a domain.Activity) string { return a.SyncUID },
		func(a domain.Activity) time.Time { return a.UpdatedAt },
		func(a, b domain.Activity) bool {
			return a.AcademicYear == b.AcademicYear && a.Title == b.Title && a.Category == b.Category &&
				a.Day == b.Day && a.StartTime == b.StartTime && a.EndTime == b.EndTime &&
				a.Location == b.Location && a.Color == b.Color && a.Notes == b.Notes && a.Enabled == b.Enabled
		}, tsMap, &rep)

	merged.Homeworks, hwMap, _ = mergeByUID("homework", local.Homeworks, remote.Homeworks,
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

	merged.Exams, examMap, _ = mergeByUID("exam", local.Exams, remote.Exams,
		func(e domain.Exam) int { return e.ID },
		func(e *domain.Exam, id int) { e.ID = id },
		func(e domain.Exam) string { return e.SyncUID },
		func(e domain.Exam) time.Time { return e.UpdatedAt },
		func(a, b domain.Exam) bool {
			return a.AcademicYear == b.AcademicYear && a.Subject == b.Subject && a.Title == b.Title &&
				a.Kind == b.Kind && a.Date == b.Date && a.Room == b.Room &&
				a.Prepared == b.Prepared && a.Notes == b.Notes
		}, tsMap, &rep)

	var trackMap map[int]int
	merged.ExamPrepTracks, trackMap = mergeExamPrepTracksLWW(local.ExamPrepTracks, remote.ExamPrepTracks, examMap, &rep)

	merged.ReviewCards, cardMap, cardFromRemote = mergeByUID("review_card", local.ReviewCards, remote.ReviewCards,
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
			return a.AcademicYear == b.AcademicYear && a.Subject == b.Subject && a.Deck == b.Deck &&
				slices.Equal(a.Tags, b.Tags) && a.Prompt == b.Prompt && a.Answer == b.Answer &&
				a.IntervalDays == b.IntervalDays && a.EaseFactor == b.EaseFactor &&
				a.Repetitions == b.Repetitions && a.Lapses == b.Lapses && a.TotalReviews == b.TotalReviews &&
				a.Scheduler == b.Scheduler && a.Stability == b.Stability && a.Difficulty == b.Difficulty &&
				a.State == b.State && a.NextReview == b.NextReview
		}, tsMap, &rep)

	for i := range merged.ReviewCards {
		if cardFromRemote[merged.ReviewCards[i].SyncUID] {
			merged.ReviewCards[i].SourceGradeID = remapID(gradeMap, merged.ReviewCards[i].SourceGradeID)
			merged.ReviewCards[i].SourceExamID = remapID(examMap, merged.ReviewCards[i].SourceExamID)
			merged.ReviewCards[i].SourcePrepTrackID = remapID(trackMap, merged.ReviewCards[i].SourcePrepTrackID)
			merged.ReviewCards[i].ExamTrackID = remapID(trackMap, merged.ReviewCards[i].ExamTrackID)
		}
	}

	merged.StudySessions, _, sessFromRemote = mergeByUID("study_session", local.StudySessions, remote.StudySessions,
		func(s domain.StudySession) int { return s.ID },
		func(s *domain.StudySession, id int) { s.ID = id },
		func(s domain.StudySession) string { return s.SyncUID },
		func(s domain.StudySession) time.Time { return s.UpdatedAt },
		func(a, b domain.StudySession) bool {
			return a.AcademicYear == b.AcademicYear && a.Subject == b.Subject && a.Minutes == b.Minutes &&
				a.Notes == b.Notes && a.TargetKind == b.TargetKind && a.TargetTitle == b.TargetTitle &&
				a.CompletedAt.Equal(b.CompletedAt)
		}, tsMap, &rep)

	for i := range merged.StudySessions {
		if sessFromRemote[merged.StudySessions[i].SyncUID] {
			switch merged.StudySessions[i].TargetKind {
			case domain.TargetKindHW:
				merged.StudySessions[i].TargetID = remapID(hwMap, merged.StudySessions[i].TargetID)
			case domain.TargetKindExam:
				merged.StudySessions[i].TargetID = remapID(examMap, merged.StudySessions[i].TargetID)
			}
		}
	}

	merged.WeeklyReviews, _, _ = mergeByUID("weekly_review", local.WeeklyReviews, remote.WeeklyReviews,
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
			return a.AcademicYear == b.AcademicYear && a.WeekStart == b.WeekStart &&
				a.HealthScore == b.HealthScore && a.FocusMinutes == b.FocusMinutes &&
				a.GradesCount == b.GradesCount && a.DoneHomeworks == b.DoneHomeworks &&
				a.OverdueResolved == b.OverdueResolved && a.WinNote == b.WinNote && a.FocusNote == b.FocusNote
		}, tsMap, &rep)

	merged.ReadingItems, readingMap, readingFromRemote = mergeByUID("reading_item", local.ReadingItems, remote.ReadingItems,
		func(r domain.ReadingItem) int { return r.ID },
		func(r *domain.ReadingItem, id int) { r.ID = id },
		func(r domain.ReadingItem) string { return r.SyncUID },
		func(r domain.ReadingItem) time.Time { return r.UpdatedAt },
		func(a, b domain.ReadingItem) bool {
			return a.AcademicYear == b.AcademicYear && a.Subject == b.Subject && a.Title == b.Title &&
				a.Kind == b.Kind && a.UnitLabel == b.UnitLabel && a.TotalUnits == b.TotalUnits &&
				a.CompletedUnits == b.CompletedUnits && a.DueDate == b.DueDate &&
				a.EstMinPerUnit == b.EstMinPerUnit && a.Status == b.Status && a.Link == b.Link && a.Notes == b.Notes
		}, tsMap, &rep)

	for i := range merged.ReadingItems {
		if readingFromRemote[merged.ReadingItems[i].SyncUID] {
			merged.ReadingItems[i].ExamTrackID = remapID(trackMap, merged.ReadingItems[i].ExamTrackID)
		}
	}

	merged.PinnedTimeboxes, _, timeboxFromRemote = mergeByUID("pinned_timebox", local.PinnedTimeboxes, remote.PinnedTimeboxes,
		func(p domain.PinnedTimebox) int { return p.ID },
		func(p *domain.PinnedTimebox, id int) { p.ID = id },
		func(p domain.PinnedTimebox) string { return p.SyncUID },
		func(p domain.PinnedTimebox) time.Time { return p.UpdatedAt },
		func(a, b domain.PinnedTimebox) bool {
			return a.AcademicYear == b.AcademicYear && a.Date == b.Date && a.StartMin == b.StartMin &&
				a.DurationMin == b.DurationMin && a.Kind == b.Kind && a.Subject == b.Subject && a.Title == b.Title
		}, tsMap, &rep)

	for i := range merged.PinnedTimeboxes {
		if timeboxFromRemote[merged.PinnedTimeboxes[i].SyncUID] {
			switch merged.PinnedTimeboxes[i].Kind {
			case "hw":
				merged.PinnedTimeboxes[i].RefID = remapID(hwMap, merged.PinnedTimeboxes[i].RefID)
			case "exam":
				merged.PinnedTimeboxes[i].RefID = remapID(examMap, merged.PinnedTimeboxes[i].RefID)
			case "reading":
				merged.PinnedTimeboxes[i].RefID = remapID(readingMap, merged.PinnedTimeboxes[i].RefID)
			case "review":
				merged.PinnedTimeboxes[i].RefID = remapID(cardMap, merged.PinnedTimeboxes[i].RefID)
			}
		}
	}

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
