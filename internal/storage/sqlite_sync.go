package storage

import (
	"database/sql"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"ediary/internal/domain"
)

var allDiaryTableNames = []string{
	"academic_years",
	"subjects",
	"period_ranges",
	"holidays",
	"grades",
	"final_grades",
	"remarks",
	"attendance",
	"homeworks",
	"schedule",
	"schedule_overrides",
	"bell_schedule",
	"activities",
	"exams",
	"exam_prep_tracks",
	"review_cards",
	"study_sessions",
	"period_snapshots",
	"weekly_reviews",
	"reading_items",
	"pinned_timeboxes",
	"sync_tombstones",
}

func tableColumnsTx(tx *connTx, table string) (map[string]bool, error) {
	rows, err := tx.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := make(map[string]bool)
	for rows.Next() {
		var (
			cid        int
			name, ctyp string
			notNull    int
			dflt       sql.NullString
			pk         int
		)
		if err := rows.Scan(&cid, &name, &ctyp, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols[strings.ToLower(name)] = true
	}
	return cols, rows.Err()
}

func loadSyncUIDMapTx(tx *connTx, table string) map[int]string {
	cols, err := tableColumnsTx(tx, table)
	if err != nil || !cols["sync_uid"] {
		return nil
	}
	rows, err := tx.Query("SELECT id, sync_uid FROM " + table + " WHERE sync_uid != ''")
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := make(map[int]string)
	for rows.Next() {
		var id int
		var uid string
		if rows.Scan(&id, &uid) == nil && uid != "" {
			out[id] = uid
		}
	}
	return out
}

func loadDiaryTx(tx *connTx, now time.Time) (diary *domain.Diary, rawBeforeNorm *domain.Diary, rev int64, found bool, err error) {
	var owner, settingsJSON, timerJSON, updatedStr string
	err = tx.QueryRow(`SELECT owner, settings_json, active_timer_json, updated_at, diary_revision FROM config WHERE id = 1`).Scan(
		&owner, &settingsJSON, &timerJSON, &updatedStr, &rev,
	)
	if err == sql.ErrNoRows {
		return nil, nil, 0, false, nil
	}
	if err != nil {
		return nil, nil, 0, false, err
	}

	d := &domain.Diary{
		SchemaVersion: domain.CurrentSchemaVersion,
		Owner:         owner,
		Settings:      domain.DefaultSettings(now),
	}
	if err := json.Unmarshal([]byte(settingsJSON), &d.Settings); err != nil {
		return nil, nil, 0, false, fmt.Errorf("%w: decode settings: %v", ErrDatabaseCorrupted, err)
	}
	if strings.TrimSpace(timerJSON) != "" {
		var ts domain.TimerState
		if err := json.Unmarshal([]byte(timerJSON), &ts); err != nil {
			return nil, nil, 0, false, fmt.Errorf("%w: decode active timer: %v", ErrDatabaseCorrupted, err)
		}
		d.ActiveTimer = &ts
	}
	if t, err := parseStoredTime(updatedStr); err == nil {
		d.UpdatedAt = t
	}

	// academic_years
	if rows, err := tx.Query(`SELECT year, grading_scale, period_mode, threshold_1, threshold_2, threshold_3, period_weights FROM academic_years ORDER BY year ASC`); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var yc domain.YearConfig
			var pwJSON string
			if err := rows.Scan(&yc.Year, &yc.GradingScale, &yc.PeriodMode, &yc.Thresholds[0], &yc.Thresholds[1], &yc.Thresholds[2], &pwJSON); err != nil {
				return nil, nil, 0, false, err
			}
			yc.PeriodWeights = [4]float64{1, 1, 1, 1}
			if strings.TrimSpace(pwJSON) != "" {
				if err := json.Unmarshal([]byte(pwJSON), &yc.PeriodWeights); err != nil {
					return nil, nil, 0, false, fmt.Errorf("%w: decode year %q period_weights: %v", ErrDatabaseCorrupted, yc.Year, err)
				}
			}
			d.Years = append(d.Years, yc)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// subjects (university BRS columns added in schema v21; tolerated gracefully for read-only v18..v20)
	sCols, err := tableColumnsTx(tx, "subjects")
	if err != nil {
		return nil, nil, 0, false, err
	}
	sHasUni := sCols["checkpoints_json"]
	sQuery := `SELECT id, academic_year, name, teacher, color, credits, target_grade_100, syllabus_mode, category_weights, drop_lowest, notes, updated_at FROM subjects ORDER BY academic_year ASC, name ASC`
	if sHasUni {
		sQuery = `SELECT id, academic_year, name, teacher, color, credits, target_grade_100, syllabus_mode, category_weights, drop_lowest, notes, attestation_type, max_points, brs_pass, brs_good, brs_excellent, retakes_count, session_date, session_room, checkpoints_json, updated_at FROM subjects ORDER BY academic_year ASC, name ASC`
	}
	if rows, err := tx.Query(sQuery); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var s domain.Subject
			var cwJSON, cpJSON, updStr string
			var scanErr error
			if sHasUni {
				scanErr = rows.Scan(&s.ID, &s.AcademicYear, &s.Name, &s.Teacher, &s.Color, &s.Credits, &s.TargetGrade100, &s.SyllabusMode, &cwJSON, &s.DropLowest, &s.Notes, &s.AttestationType, &s.MaxPoints, &s.BRSPass, &s.BRSGood, &s.BRSExcellent, &s.RetakesCount, &s.SessionDate, &s.SessionRoom, &cpJSON, &updStr)
			} else {
				scanErr = rows.Scan(&s.ID, &s.AcademicYear, &s.Name, &s.Teacher, &s.Color, &s.Credits, &s.TargetGrade100, &s.SyllabusMode, &cwJSON, &s.DropLowest, &s.Notes, &updStr)
			}
			if scanErr != nil {
				return nil, nil, 0, false, scanErr
			}
			if strings.TrimSpace(cwJSON) != "" && cwJSON != "{}" {
				if err := json.Unmarshal([]byte(cwJSON), &s.CategoryWeights); err != nil {
					return nil, nil, 0, false, fmt.Errorf("%w: decode subject #%d category_weights: %v", ErrDatabaseCorrupted, s.ID, err)
				}
			}
			if strings.TrimSpace(cpJSON) != "" && cpJSON != "[]" {
				if err := json.Unmarshal([]byte(cpJSON), &s.Checkpoints); err != nil {
					return nil, nil, 0, false, fmt.Errorf("%w: decode subject #%d checkpoints: %v", ErrDatabaseCorrupted, s.ID, err)
				}
			}
			if t, err := parseStoredTime(updStr); err == nil {
				s.UpdatedAt = t
			}
			d.Subjects = append(d.Subjects, s)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// period_ranges
	if rows, err := tx.Query(`SELECT academic_year, period, name, start_date, end_date FROM period_ranges ORDER BY academic_year ASC, period ASC`); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var pr domain.PeriodRange
			if err := rows.Scan(&pr.AcademicYear, &pr.Period, &pr.Name, &pr.StartDate, &pr.EndDate); err != nil {
				return nil, nil, 0, false, err
			}
			d.PeriodRanges = append(d.PeriodRanges, pr)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// holidays
	if rows, err := tx.Query(`SELECT id, academic_year, name, start_date, end_date FROM holidays ORDER BY academic_year ASC, start_date ASC, id ASC`); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var h domain.Holiday
			if err := rows.Scan(&h.ID, &h.AcademicYear, &h.Name, &h.StartDate, &h.EndDate); err != nil {
				return nil, nil, 0, false, err
			}
			d.Holidays = append(d.Holidays, h)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// grades
	gCols, err := tableColumnsTx(tx, "grades")
	if err != nil {
		return nil, nil, 0, false, err
	}
	gHasUpd := gCols["updated_at"]
	gQ := `SELECT id, academic_year, subject_id, subject, value_100, weight, period, category, comment, draft, date FROM grades ORDER BY id ASC`
	if gHasUpd {
		gQ = `SELECT id, academic_year, subject_id, subject, value_100, weight, period, category, comment, draft, date, updated_at FROM grades ORDER BY id ASC`
	}
	if rows, err := tx.Query(gQ); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var g domain.Grade
			var draft int
			var dateStr, updStr string
			if gHasUpd {
				err = rows.Scan(&g.ID, &g.AcademicYear, &g.SubjectID, &g.Subject, &g.Value100, &g.Weight, &g.Period, &g.Category, &g.Comment, &draft, &dateStr, &updStr)
			} else {
				err = rows.Scan(&g.ID, &g.AcademicYear, &g.SubjectID, &g.Subject, &g.Value100, &g.Weight, &g.Period, &g.Category, &g.Comment, &draft, &dateStr)
			}
			if err != nil {
				return nil, nil, 0, false, err
			}
			g.Draft = draft != 0
			if t, err := parseStoredTime(dateStr); err == nil {
				g.Date = t
			}
			if updStr != "" {
				if t, err := parseStoredTime(updStr); err == nil {
					g.UpdatedAt = t
				}
			}
			d.Grades = append(d.Grades, g)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// final_grades
	if rows, err := tx.Query(`SELECT id, academic_year, subject_id, subject, kind, period, value_100, raw_value, source, comment, updated_at FROM final_grades ORDER BY id ASC`); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var fg domain.FinalGrade
			var updStr string
			if err := rows.Scan(&fg.ID, &fg.AcademicYear, &fg.SubjectID, &fg.Subject, &fg.Kind, &fg.Period, &fg.Value100, &fg.RawValue, &fg.Source, &fg.Comment, &updStr); err != nil {
				return nil, nil, 0, false, err
			}
			if updStr != "" {
				if t, tErr := parseStoredTime(updStr); tErr == nil {
					fg.UpdatedAt = t
				}
			}
			d.FinalGrades = append(d.FinalGrades, fg)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// remarks
	if rows, err := tx.Query(`SELECT id, academic_year, subject_id, subject, period, text, topic, resolved, date, updated_at FROM remarks ORDER BY id ASC`); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var r domain.Remark
			var resolved int
			var dateStr, updStr string
			if err := rows.Scan(&r.ID, &r.AcademicYear, &r.SubjectID, &r.Subject, &r.Period, &r.Text, &r.Topic, &resolved, &dateStr, &updStr); err != nil {
				return nil, nil, 0, false, err
			}
			r.Resolved = resolved != 0
			if t, err := parseStoredTime(dateStr); err == nil {
				r.Date = t
			}
			if updStr != "" {
				if t, err := parseStoredTime(updStr); err == nil {
					r.UpdatedAt = t
				}
			}
			d.Remarks = append(d.Remarks, r)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// attendance
	atCols, err := tableColumnsTx(tx, "attendance")
	if err != nil {
		return nil, nil, 0, false, err
	}
	atHasUpd := atCols["updated_at"]
	atQ := `SELECT id, academic_year, subject_id, subject, period, kind, lessons, reason, date FROM attendance ORDER BY id ASC`
	if atHasUpd {
		atQ = `SELECT id, academic_year, subject_id, subject, period, kind, lessons, reason, date, updated_at FROM attendance ORDER BY id ASC`
	}
	if rows, err := tx.Query(atQ); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var a domain.Attendance
			var dateStr, updStr string
			if atHasUpd {
				err = rows.Scan(&a.ID, &a.AcademicYear, &a.SubjectID, &a.Subject, &a.Period, &a.Kind, &a.Lessons, &a.Reason, &dateStr, &updStr)
			} else {
				err = rows.Scan(&a.ID, &a.AcademicYear, &a.SubjectID, &a.Subject, &a.Period, &a.Kind, &a.Lessons, &a.Reason, &dateStr)
			}
			if err != nil {
				return nil, nil, 0, false, err
			}
			if t, err := parseStoredTime(dateStr); err == nil {
				a.Date = t
			}
			if updStr != "" {
				if t, err := parseStoredTime(updStr); err == nil {
					a.UpdatedAt = t
				}
			}
			d.Attendance = append(d.Attendance, a)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// homeworks (dismissed_assessment added in schema v20; tolerated as 0 when reading v18/v19 read-only)
	hwCols, err := tableColumnsTx(tx, "homeworks")
	if err != nil {
		return nil, nil, 0, false, err
	}
	hwHasDismissed := hwCols["dismissed_assessment"]
	hwQ := `SELECT id, academic_year, subject_id, subject, task, due_date, priority, done, recurrence, est_minutes, tags, link, notes, subtasks, created, updated_at FROM homeworks ORDER BY id ASC`
	if hwHasDismissed {
		hwQ = `SELECT id, academic_year, subject_id, subject, task, due_date, priority, done, recurrence, est_minutes, tags, link, notes, dismissed_assessment, subtasks, created, updated_at FROM homeworks ORDER BY id ASC`
	}
	if rows, err := tx.Query(hwQ); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var h domain.Homework
			var prio, done, dismissed int
			var tagsJSON, subJSON, createdStr, updStr string
			var scanErr error
			if hwHasDismissed {
				scanErr = rows.Scan(&h.ID, &h.AcademicYear, &h.SubjectID, &h.Subject, &h.Task, &h.DueDate, &prio, &done, &h.Recurrence, &h.EstMinutes, &tagsJSON, &h.Link, &h.Notes, &dismissed, &subJSON, &createdStr, &updStr)
			} else {
				scanErr = rows.Scan(&h.ID, &h.AcademicYear, &h.SubjectID, &h.Subject, &h.Task, &h.DueDate, &prio, &done, &h.Recurrence, &h.EstMinutes, &tagsJSON, &h.Link, &h.Notes, &subJSON, &createdStr, &updStr)
			}
			if scanErr != nil {
				return nil, nil, 0, false, scanErr
			}
			h.Priority = prio != 0
			h.Done = done != 0
			h.DismissedAssessment = dismissed != 0
			if tagsJSON != "" && tagsJSON != "[]" {
				if err := json.Unmarshal([]byte(tagsJSON), &h.Tags); err != nil {
					return nil, nil, 0, false, fmt.Errorf("%w: decode homework #%d tags: %v", ErrDatabaseCorrupted, h.ID, err)
				}
			}
			if subJSON != "" && subJSON != "[]" {
				if err := json.Unmarshal([]byte(subJSON), &h.Subtasks); err != nil {
					return nil, nil, 0, false, fmt.Errorf("%w: decode homework #%d subtasks: %v", ErrDatabaseCorrupted, h.ID, err)
				}
			}
			if t, err := parseStoredTime(createdStr); err == nil {
				h.Created = t
			}
			if updStr != "" {
				if t, err := parseStoredTime(updStr); err == nil {
					h.UpdatedAt = t
				}
			}
			d.Homeworks = append(d.Homeworks, h)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// schedule
	scCols, err := tableColumnsTx(tx, "schedule")
	if err != nil {
		return nil, nil, 0, false, err
	}
	scHasUpd := scCols["updated_at"]
	scQ := `SELECT id, academic_year, day, start_time, subject_id, subject, room, week_parity FROM schedule ORDER BY id ASC`
	if scHasUpd {
		scQ = `SELECT id, academic_year, day, start_time, subject_id, subject, room, week_parity, updated_at FROM schedule ORDER BY id ASC`
	}
	if rows, err := tx.Query(scQ); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var l domain.Lesson
			var updStr string
			if scHasUpd {
				err = rows.Scan(&l.ID, &l.AcademicYear, &l.Day, &l.StartTime, &l.SubjectID, &l.Subject, &l.Room, &l.WeekParity, &updStr)
			} else {
				err = rows.Scan(&l.ID, &l.AcademicYear, &l.Day, &l.StartTime, &l.SubjectID, &l.Subject, &l.Room, &l.WeekParity)
			}
			if err != nil {
				return nil, nil, 0, false, err
			}
			if updStr != "" {
				if t, err := parseStoredTime(updStr); err == nil {
					l.UpdatedAt = t
				}
			}
			d.Schedule = append(d.Schedule, l)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// schedule_overrides
	if rows, err := tx.Query(`SELECT id, academic_year, date, lesson_id, canceled, start_time, subject_id, subject, room, notes FROM schedule_overrides ORDER BY date ASC, id ASC`); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var ov domain.ScheduleOverride
			var canc int
			if err := rows.Scan(&ov.ID, &ov.AcademicYear, &ov.Date, &ov.LessonID, &canc, &ov.StartTime, &ov.SubjectID, &ov.Subject, &ov.Room, &ov.Notes); err != nil {
				return nil, nil, 0, false, err
			}
			ov.Canceled = canc != 0
			d.ScheduleOverrides = append(d.ScheduleOverrides, ov)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// bell_schedule
	if rows, err := tx.Query(`SELECT academic_year, lesson_number, start_time, end_time FROM bell_schedule ORDER BY academic_year ASC, lesson_number ASC`); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var bs domain.BellSlot
			if err := rows.Scan(&bs.AcademicYear, &bs.LessonNumber, &bs.StartTime, &bs.EndTime); err != nil {
				return nil, nil, 0, false, err
			}
			d.BellSchedule = append(d.BellSchedule, bs)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// activities (schema v19; tolerated as empty when reading a v18 DB read-only)
	if actCols, aErr := tableColumnsTx(tx, "activities"); aErr == nil && len(actCols) > 0 {
		if rows, err := tx.Query(`SELECT id, academic_year, title, category, day, start_time, end_time, location, color, notes, enabled, updated_at FROM activities ORDER BY id ASC`); err != nil {
			return nil, nil, 0, false, err
		} else {
			defer rows.Close()
			for rows.Next() {
				var a domain.Activity
				var en int
				var updStr string
				if err := rows.Scan(&a.ID, &a.AcademicYear, &a.Title, &a.Category, &a.Day, &a.StartTime, &a.EndTime, &a.Location, &a.Color, &a.Notes, &en, &updStr); err != nil {
					return nil, nil, 0, false, err
				}
				a.Enabled = en != 0
				if updStr != "" {
					if t, err := parseStoredTime(updStr); err == nil {
						a.UpdatedAt = t
					}
				}
				d.Activities = append(d.Activities, a)
			}
			if err := rows.Err(); err != nil {
				return nil, nil, 0, false, err
			}
		}
	}

	// exams
	exCols, err := tableColumnsTx(tx, "exams")
	if err != nil {
		return nil, nil, 0, false, err
	}
	exHasUpd := exCols["updated_at"]
	exQ := `SELECT id, academic_year, subject_id, subject, title, kind, date, room, notes, prepared, created FROM exams ORDER BY id ASC`
	if exHasUpd {
		exQ = `SELECT id, academic_year, subject_id, subject, title, kind, date, room, notes, prepared, created, updated_at FROM exams ORDER BY id ASC`
	}
	if rows, err := tx.Query(exQ); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var ex domain.Exam
			var prep int
			var createdStr, updStr string
			if exHasUpd {
				err = rows.Scan(&ex.ID, &ex.AcademicYear, &ex.SubjectID, &ex.Subject, &ex.Title, &ex.Kind, &ex.Date, &ex.Room, &ex.Notes, &prep, &createdStr, &updStr)
			} else {
				err = rows.Scan(&ex.ID, &ex.AcademicYear, &ex.SubjectID, &ex.Subject, &ex.Title, &ex.Kind, &ex.Date, &ex.Room, &ex.Notes, &prep, &createdStr)
			}
			if err != nil {
				return nil, nil, 0, false, err
			}
			ex.Prepared = prep != 0
			if t, err := parseStoredTime(createdStr); err == nil {
				ex.Created = t
			}
			if updStr != "" {
				if t, err := parseStoredTime(updStr); err == nil {
					ex.UpdatedAt = t
				}
			}
			d.Exams = append(d.Exams, ex)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// exam_prep_tracks
	if rows, err := tx.Query(`SELECT id, academic_year, exam_id, subject_id, subject, title, exam_type, target_score, max_score, exam_date, topics, mocks, updated_at FROM exam_prep_tracks ORDER BY id ASC`); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var tr domain.ExamPrepTrack
			var topicsJSON, mocksJSON, updStr string
			if err := rows.Scan(&tr.ID, &tr.AcademicYear, &tr.ExamID, &tr.SubjectID, &tr.Subject, &tr.Title, &tr.ExamType, &tr.TargetScore, &tr.MaxScore, &tr.ExamDate, &topicsJSON, &mocksJSON, &updStr); err != nil {
				return nil, nil, 0, false, err
			}
			if topicsJSON != "" && topicsJSON != "[]" {
				if err := json.Unmarshal([]byte(topicsJSON), &tr.Topics); err != nil {
					return nil, nil, 0, false, fmt.Errorf("%w: decode prep track #%d topics: %v", ErrDatabaseCorrupted, tr.ID, err)
				}
			}
			if mocksJSON != "" && mocksJSON != "[]" {
				if err := json.Unmarshal([]byte(mocksJSON), &tr.Mocks); err != nil {
					return nil, nil, 0, false, fmt.Errorf("%w: decode prep track #%d mocks: %v", ErrDatabaseCorrupted, tr.ID, err)
				}
			}
			if t, err := parseStoredTime(updStr); err == nil {
				tr.UpdatedAt = t
			}
			d.ExamPrepTracks = append(d.ExamPrepTracks, tr)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// review_cards (schema v18 — no legacy v13-v17 compatibility branches)
	if rows, err := tx.Query(`SELECT id, academic_year, subject_id, subject, deck, tags, prompt, answer, source_grade_id, source_exam_id, source_prep_track_id, source_mock_id, exam_track_id, topic_id, interval_days, ease_factor, repetitions, lapses, total_reviews, next_review, last_review, created_at, updated_at, scheduler, stability, difficulty, card_state FROM review_cards ORDER BY id ASC`); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var rc domain.ReviewCard
			var tagsJSON, lastStr, createdStr, updStr string
			if err := rows.Scan(&rc.ID, &rc.AcademicYear, &rc.SubjectID, &rc.Subject, &rc.Deck, &tagsJSON, &rc.Prompt, &rc.Answer, &rc.SourceGradeID, &rc.SourceExamID, &rc.SourcePrepTrackID, &rc.SourceMockID, &rc.ExamTrackID, &rc.TopicID, &rc.IntervalDays, &rc.EaseFactor, &rc.Repetitions, &rc.Lapses, &rc.TotalReviews, &rc.NextReview, &lastStr, &createdStr, &updStr, &rc.Scheduler, &rc.Stability, &rc.Difficulty, &rc.State); err != nil {
				return nil, nil, 0, false, err
			}
			if tagsJSON != "" && tagsJSON != "[]" {
				if err := json.Unmarshal([]byte(tagsJSON), &rc.Tags); err != nil {
					return nil, nil, 0, false, fmt.Errorf("%w: decode review card #%d tags: %v", ErrDatabaseCorrupted, rc.ID, err)
				}
			}
			if t, err := parseStoredTime(lastStr); err == nil {
				rc.LastReview = t
			}
			if t, err := parseStoredTime(createdStr); err == nil {
				rc.CreatedAt = t
			}
			if updStr != "" {
				if t, err := parseStoredTime(updStr); err == nil {
					rc.UpdatedAt = t
				}
			}
			d.ReviewCards = append(d.ReviewCards, rc)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// study_sessions
	ssCols, err := tableColumnsTx(tx, "study_sessions")
	if err != nil {
		return nil, nil, 0, false, err
	}
	ssHasUpd := ssCols["updated_at"]
	ssQ := `SELECT id, academic_year, subject_id, subject, minutes, notes, target_kind, target_id, target_title, completed_at FROM study_sessions ORDER BY id ASC`
	if ssHasUpd {
		ssQ = `SELECT id, academic_year, subject_id, subject, minutes, notes, target_kind, target_id, target_title, completed_at, updated_at FROM study_sessions ORDER BY id ASC`
	}
	if rows, err := tx.Query(ssQ); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var sess domain.StudySession
			var compStr, updStr string
			if ssHasUpd {
				err = rows.Scan(&sess.ID, &sess.AcademicYear, &sess.SubjectID, &sess.Subject, &sess.Minutes, &sess.Notes, &sess.TargetKind, &sess.TargetID, &sess.TargetTitle, &compStr, &updStr)
			} else {
				err = rows.Scan(&sess.ID, &sess.AcademicYear, &sess.SubjectID, &sess.Subject, &sess.Minutes, &sess.Notes, &sess.TargetKind, &sess.TargetID, &sess.TargetTitle, &compStr)
			}
			if err != nil {
				return nil, nil, 0, false, err
			}
			if t, err := parseStoredTime(compStr); err == nil {
				sess.CompletedAt = t
			}
			if updStr != "" {
				if t, err := parseStoredTime(updStr); err == nil {
					sess.UpdatedAt = t
				}
			}
			d.StudySessions = append(d.StudySessions, sess)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// period_snapshots
	if rows, err := tx.Query(`SELECT academic_year, period, grading_scale, threshold_1, threshold_2, threshold_3, frozen_at, overall_avg, subjects, buckets FROM period_snapshots ORDER BY academic_year ASC, period ASC`); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var snap domain.PeriodSnapshot
			var frozenStr, subjectsJSON, bucketsJSON string
			if err := rows.Scan(
				&snap.AcademicYear, &snap.Period, &snap.GradingScale,
				&snap.Thresholds[0], &snap.Thresholds[1], &snap.Thresholds[2],
				&frozenStr, &snap.OverallAvg, &subjectsJSON, &bucketsJSON,
			); err != nil {
				return nil, nil, 0, false, err
			}
			if t, err := parseStoredTime(frozenStr); err == nil {
				snap.FrozenAt = t
			}
			if subjectsJSON != "" {
				if err := json.Unmarshal([]byte(subjectsJSON), &snap.Subjects); err != nil {
					return nil, nil, 0, false, fmt.Errorf("%w: decode period snapshot %s P%d subjects: %v", ErrDatabaseCorrupted, snap.AcademicYear, snap.Period, err)
				}
			}
			if bucketsJSON != "" && bucketsJSON != "[]" {
				if err := json.Unmarshal([]byte(bucketsJSON), &snap.Buckets); err != nil {
					return nil, nil, 0, false, fmt.Errorf("%w: decode period snapshot %s P%d buckets: %v", ErrDatabaseCorrupted, snap.AcademicYear, snap.Period, err)
				}
			}
			d.PeriodSnapshots = append(d.PeriodSnapshots, snap)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// weekly_reviews (schema v18)
	if rows, err := tx.Query(`SELECT id, academic_year, week_start, completed_at, health_score, focus_minutes, grades_count, done_homeworks, overdue_resolved, win_note, focus_note, updated_at FROM weekly_reviews ORDER BY week_start DESC, id DESC`); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var wr domain.WeeklyReview
			var compStr, updStr string
			if err := rows.Scan(
				&wr.ID, &wr.AcademicYear, &wr.WeekStart, &compStr,
				&wr.HealthScore, &wr.FocusMinutes, &wr.GradesCount,
				&wr.DoneHomeworks, &wr.OverdueResolved, &wr.WinNote, &wr.FocusNote, &updStr,
			); err != nil {
				return nil, nil, 0, false, err
			}
			if t, err := parseStoredTime(compStr); err == nil {
				wr.CompletedAt = t
			}
			if updStr != "" {
				if t, err := parseStoredTime(updStr); err == nil {
					wr.UpdatedAt = t
				}
			}
			d.WeeklyReviews = append(d.WeeklyReviews, wr)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// reading_items (schema v18)
	if rows, err := tx.Query(`SELECT id, academic_year, subject, title, kind, unit_label, total_units, completed_units, due_date, exam_track_id, est_min_per_unit, status, link, notes, updated_at FROM reading_items ORDER BY id ASC`); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var r domain.ReadingItem
			var updStr string
			if err := rows.Scan(&r.ID, &r.AcademicYear, &r.Subject, &r.Title, &r.Kind, &r.UnitLabel, &r.TotalUnits, &r.CompletedUnits, &r.DueDate, &r.ExamTrackID, &r.EstMinPerUnit, &r.Status, &r.Link, &r.Notes, &updStr); err != nil {
				return nil, nil, 0, false, err
			}
			if updStr != "" {
				if t, err := parseStoredTime(updStr); err == nil {
					r.UpdatedAt = t
				}
			}
			d.ReadingItems = append(d.ReadingItems, r)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// pinned_timeboxes (schema v18)
	if rows, err := tx.Query(`SELECT id, academic_year, date, start_min, duration_min, kind, ref_id, subject, title, updated_at FROM pinned_timeboxes ORDER BY date ASC, start_min ASC, id ASC`); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var p domain.PinnedTimebox
			var updStr string
			if err := rows.Scan(&p.ID, &p.AcademicYear, &p.Date, &p.StartMin, &p.DurationMin, &p.Kind, &p.RefID, &p.Subject, &p.Title, &updStr); err != nil {
				return nil, nil, 0, false, err
			}
			if updStr != "" {
				if t, err := parseStoredTime(updStr); err == nil {
					p.UpdatedAt = t
				}
			}
			d.PinnedTimeboxes = append(d.PinnedTimeboxes, p)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// sync_tombstones (schema v18..v22)
	tbCols, _ := tableColumnsTx(tx, "sync_tombstones")
	tbHasUID := tbCols["entity_uid"]
	tbQ := `SELECT entity_type, entity_id, deleted_at FROM sync_tombstones ORDER BY entity_type ASC, entity_id ASC`
	if tbHasUID {
		tbQ = `SELECT entity_type, entity_id, entity_uid, deleted_at FROM sync_tombstones ORDER BY entity_type ASC, entity_id ASC`
	}
	if rows, err := tx.Query(tbQ); err != nil {
		return nil, nil, 0, false, err
	} else {
		defer rows.Close()
		for rows.Next() {
			var tb domain.SyncTombstone
			var delStr string
			var scanErr error
			if tbHasUID {
				scanErr = rows.Scan(&tb.EntityType, &tb.EntityID, &tb.EntityUID, &delStr)
			} else {
				scanErr = rows.Scan(&tb.EntityType, &tb.EntityID, &delStr)
			}
			if scanErr != nil {
				return nil, nil, 0, false, scanErr
			}
			if t, err := parseStoredTime(delStr); err == nil {
				tb.DeletedAt = t
			}
			d.Tombstones = append(d.Tombstones, tb)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, false, err
		}
	}

	// Populate sync_uid columns (schema v22; gracefully empty on read-only v18..v21 DBs).
	if m := loadSyncUIDMapTx(tx, "grades"); len(m) > 0 {
		for i := range d.Grades {
			d.Grades[i].SyncUID = m[d.Grades[i].ID]
		}
	}
	if m := loadSyncUIDMapTx(tx, "final_grades"); len(m) > 0 {
		for i := range d.FinalGrades {
			d.FinalGrades[i].SyncUID = m[d.FinalGrades[i].ID]
		}
	}
	if m := loadSyncUIDMapTx(tx, "remarks"); len(m) > 0 {
		for i := range d.Remarks {
			d.Remarks[i].SyncUID = m[d.Remarks[i].ID]
		}
	}
	if m := loadSyncUIDMapTx(tx, "attendance"); len(m) > 0 {
		for i := range d.Attendance {
			d.Attendance[i].SyncUID = m[d.Attendance[i].ID]
		}
	}
	if m := loadSyncUIDMapTx(tx, "homeworks"); len(m) > 0 {
		for i := range d.Homeworks {
			d.Homeworks[i].SyncUID = m[d.Homeworks[i].ID]
		}
	}
	if m := loadSyncUIDMapTx(tx, "schedule"); len(m) > 0 {
		for i := range d.Schedule {
			d.Schedule[i].SyncUID = m[d.Schedule[i].ID]
		}
	}
	if m := loadSyncUIDMapTx(tx, "activities"); len(m) > 0 {
		for i := range d.Activities {
			d.Activities[i].SyncUID = m[d.Activities[i].ID]
		}
	}
	if m := loadSyncUIDMapTx(tx, "exams"); len(m) > 0 {
		for i := range d.Exams {
			d.Exams[i].SyncUID = m[d.Exams[i].ID]
		}
	}
	if m := loadSyncUIDMapTx(tx, "review_cards"); len(m) > 0 {
		for i := range d.ReviewCards {
			d.ReviewCards[i].SyncUID = m[d.ReviewCards[i].ID]
		}
	}
	if m := loadSyncUIDMapTx(tx, "study_sessions"); len(m) > 0 {
		for i := range d.StudySessions {
			d.StudySessions[i].SyncUID = m[d.StudySessions[i].ID]
		}
	}
	if m := loadSyncUIDMapTx(tx, "weekly_reviews"); len(m) > 0 {
		for i := range d.WeeklyReviews {
			d.WeeklyReviews[i].SyncUID = m[d.WeeklyReviews[i].ID]
		}
	}
	if m := loadSyncUIDMapTx(tx, "reading_items"); len(m) > 0 {
		for i := range d.ReadingItems {
			d.ReadingItems[i].SyncUID = m[d.ReadingItems[i].ID]
		}
	}
	if m := loadSyncUIDMapTx(tx, "pinned_timeboxes"); len(m) > 0 {
		for i := range d.PinnedTimeboxes {
			d.PinnedTimeboxes[i].SyncUID = m[d.PinnedTimeboxes[i].ID]
		}
	}

	beforeNorm := d.Clone()
	d.Normalize(now)
	return d, beforeNorm, rev, true, nil
}

func saveConfigTx(tx *connTx, d *domain.Diary, revision int64) error {
	rawSettings, err := json.Marshal(d.Settings)
	if err != nil {
		return err
	}
	timerJSON := ""
	if d.ActiveTimer != nil {
		rawTimer, err := json.Marshal(d.ActiveTimer)
		if err != nil {
			return err
		}
		timerJSON = string(rawTimer)
	}
	_, err = tx.Exec(`
		INSERT INTO config(id, owner, settings_json, active_timer_json, updated_at, diary_revision)
		VALUES(1, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			owner             = excluded.owner,
			settings_json     = excluded.settings_json,
			active_timer_json = excluded.active_timer_json,
			updated_at        = excluded.updated_at,
			diary_revision    = excluded.diary_revision
	`, d.Owner, string(rawSettings), timerJSON, d.UpdatedAt.Format(time.RFC3339Nano), revision)
	return err
}

type tableSyncSpec[T any, K comparable] struct {
	key        func(T) K
	equal      func(a, b T) bool
	deleteSQL  string
	deleteArgs func(K) []any
	upsertSQL  string
	upsertArgs func(T) ([]any, error)
}

func syncTableTx[T any, K comparable](tx *connTx, prev, cur []T, spec tableSyncSpec[T, K]) error {
	if len(prev) == len(cur) {
		same := true
		for i := range cur {
			if !spec.equal(prev[i], cur[i]) {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}

	prevByKey := make(map[K]T, len(prev))
	for _, item := range prev {
		prevByKey[spec.key(item)] = item
	}
	curKeys := make(map[K]struct{}, len(cur))
	for _, item := range cur {
		curKeys[spec.key(item)] = struct{}{}
	}

	var delStmt *sql.Stmt
	defer func() {
		if delStmt != nil {
			_ = delStmt.Close()
		}
	}()
	for _, item := range prev {
		k := spec.key(item)
		if _, exists := curKeys[k]; !exists {
			if delStmt == nil {
				var err error
				delStmt, err = tx.Prepare(spec.deleteSQL)
				if err != nil {
					return err
				}
			}
			if _, err := delStmt.Exec(spec.deleteArgs(k)...); err != nil {
				return err
			}
		}
	}

	var upsertStmt *sql.Stmt
	defer func() {
		if upsertStmt != nil {
			_ = upsertStmt.Close()
		}
	}()
	for _, item := range cur {
		k := spec.key(item)
		if old, exists := prevByKey[k]; exists && spec.equal(old, item) {
			continue
		}
		if upsertStmt == nil {
			var err error
			upsertStmt, err = tx.Prepare(spec.upsertSQL)
			if err != nil {
				return err
			}
		}
		args, err := spec.upsertArgs(item)
		if err != nil {
			return err
		}
		if _, err := upsertStmt.Exec(args...); err != nil {
			return err
		}
	}
	return nil
}

type yearPeriodKey struct {
	year   string
	period int
}

type yearBellKey struct {
	year string
	num  int
}

func subjectsRowEqual(a, b domain.Subject) bool {
	return a.ID == b.ID && a.AcademicYear == b.AcademicYear && a.Name == b.Name &&
		a.Teacher == b.Teacher && a.Color == b.Color && a.Credits == b.Credits &&
		a.TargetGrade100 == b.TargetGrade100 && a.SyllabusMode == b.SyllabusMode &&
		a.DropLowest == b.DropLowest && a.Notes == b.Notes &&
		a.AttestationType == b.AttestationType && a.MaxPoints == b.MaxPoints &&
		a.BRSPass == b.BRSPass && a.BRSGood == b.BRSGood && a.BRSExcellent == b.BRSExcellent &&
		a.RetakesCount == b.RetakesCount && a.SessionDate == b.SessionDate && a.SessionRoom == b.SessionRoom &&
		slices.Equal(a.Checkpoints, b.Checkpoints) &&
		maps.Equal(a.CategoryWeights, b.CategoryWeights) && a.UpdatedAt.Equal(b.UpdatedAt)
}

// syncSubjectsTx performs two-phase deletion-before-upsert so swapping subject names or restoring
// undo snapshots with different IDs never triggers UNIQUE(academic_year, name) violations.
func syncSubjectsTx(tx *connTx, prev, cur []domain.Subject) error {
	if len(prev) == len(cur) {
		same := true
		for i := range cur {
			if !subjectsRowEqual(prev[i], cur[i]) {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}

	prevByID := make(map[int]domain.Subject, len(prev))
	for _, s := range prev {
		prevByID[s.ID] = s
	}
	curByID := make(map[int]domain.Subject, len(cur))
	for _, s := range cur {
		curByID[s.ID] = s
	}

	delByID, err := tx.Prepare(`DELETE FROM subjects WHERE id = ?`)
	if err != nil {
		return err
	}
	defer delByID.Close()

	for _, old := range prev {
		nxt, exists := curByID[old.ID]
		if !exists || old.AcademicYear != nxt.AcademicYear || old.Name != nxt.Name {
			if _, err := delByID.Exec(old.ID); err != nil {
				return err
			}
		}
	}

	delByName, err := tx.Prepare(`DELETE FROM subjects WHERE academic_year = ? AND name = ? AND id <> ?`)
	if err != nil {
		return err
	}
	defer delByName.Close()

	upsertStmt, err := tx.Prepare(`INSERT INTO subjects(id, academic_year, name, teacher, color, credits, target_grade_100, syllabus_mode, category_weights, drop_lowest, notes, attestation_type, max_points, brs_pass, brs_good, brs_excellent, retakes_count, session_date, session_room, checkpoints_json, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			academic_year    = excluded.academic_year,
			name             = excluded.name,
			teacher          = excluded.teacher,
			color            = excluded.color,
			credits          = excluded.credits,
			target_grade_100 = excluded.target_grade_100,
			syllabus_mode    = excluded.syllabus_mode,
			category_weights = excluded.category_weights,
			drop_lowest      = excluded.drop_lowest,
			notes            = excluded.notes,
			attestation_type = excluded.attestation_type,
			max_points       = excluded.max_points,
			brs_pass         = excluded.brs_pass,
			brs_good         = excluded.brs_good,
			brs_excellent    = excluded.brs_excellent,
			retakes_count    = excluded.retakes_count,
			session_date     = excluded.session_date,
			session_room     = excluded.session_room,
			checkpoints_json = excluded.checkpoints_json,
			updated_at       = excluded.updated_at`)
	if err != nil {
		return err
	}
	defer upsertStmt.Close()

	for _, s := range cur {
		if old, exists := prevByID[s.ID]; exists && subjectsRowEqual(old, s) {
			continue
		}
		if _, err := delByName.Exec(s.AcademicYear, s.Name, s.ID); err != nil {
			return err
		}
		cwJSON := ""
		if len(s.CategoryWeights) > 0 {
			raw, err := json.Marshal(s.CategoryWeights)
			if err != nil {
				return err
			}
			cwJSON = string(raw)
		}
		cpJSON := "[]"
		if len(s.Checkpoints) > 0 {
			raw, err := json.Marshal(s.Checkpoints)
			if err != nil {
				return err
			}
			cpJSON = string(raw)
		}
		if _, err := upsertStmt.Exec(
			s.ID, s.AcademicYear, s.Name, s.Teacher, s.Color,
			domain.NormalizeCredits(s.Credits), s.TargetGrade100,
			domain.NormalizeSyllabusMode(s.SyllabusMode), cwJSON,
			s.DropLowest, s.Notes,
			s.AttestationType, s.MaxPoints, s.BRSPass, s.BRSGood, s.BRSExcellent,
			s.RetakesCount, s.SessionDate, s.SessionRoom, cpJSON,
			s.UpdatedAt.Format(time.RFC3339Nano),
		); err != nil {
			return err
		}
	}
	return nil
}

func syncAllTablesTx(tx *connTx, prev, cur *domain.Diary) error {
	if err := syncTableTx(tx, prev.Years, cur.Years, tableSyncSpec[domain.YearConfig, string]{
		key:        func(y domain.YearConfig) string { return y.Year },
		equal:      func(a, b domain.YearConfig) bool { return a == b },
		deleteSQL:  `DELETE FROM academic_years WHERE year = ?`,
		deleteArgs: func(k string) []any { return []any{k} },
		upsertSQL: `INSERT INTO academic_years(year, grading_scale, period_mode, threshold_1, threshold_2, threshold_3, period_weights)
			VALUES(?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(year) DO UPDATE SET
				grading_scale  = excluded.grading_scale,
				period_mode    = excluded.period_mode,
				threshold_1    = excluded.threshold_1,
				threshold_2    = excluded.threshold_2,
				threshold_3    = excluded.threshold_3,
				period_weights = excluded.period_weights`,
		upsertArgs: func(y domain.YearConfig) ([]any, error) {
			pwRaw, err := json.Marshal(y.PeriodWeights)
			if err != nil {
				return nil, err
			}
			return []any{y.Year, y.GradingScale, y.PeriodMode, y.Thresholds[0], y.Thresholds[1], y.Thresholds[2], string(pwRaw)}, nil
		},
	}); err != nil {
		return err
	}

	// Subjects: delete-then-upsert on ID; if a subject was renamed into a swapped name, remove stale rows cleanly.
	if err := syncSubjectsTx(tx, prev.Subjects, cur.Subjects); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.PeriodRanges, cur.PeriodRanges, tableSyncSpec[domain.PeriodRange, yearPeriodKey]{
		key:        func(p domain.PeriodRange) yearPeriodKey { return yearPeriodKey{year: p.AcademicYear, period: p.Period} },
		equal:      func(a, b domain.PeriodRange) bool { return a == b },
		deleteSQL:  `DELETE FROM period_ranges WHERE academic_year = ? AND period = ?`,
		deleteArgs: func(k yearPeriodKey) []any { return []any{k.year, k.period} },
		upsertSQL: `INSERT INTO period_ranges(academic_year, period, name, start_date, end_date)
			VALUES(?, ?, ?, ?, ?)
			ON CONFLICT(academic_year, period) DO UPDATE SET
				name       = excluded.name,
				start_date = excluded.start_date,
				end_date   = excluded.end_date`,
		upsertArgs: func(p domain.PeriodRange) ([]any, error) {
			return []any{p.AcademicYear, p.Period, p.Name, p.StartDate, p.EndDate}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.FinalGrades, cur.FinalGrades, tableSyncSpec[domain.FinalGrade, int]{
		key: func(f domain.FinalGrade) int { return f.ID },
		equal: func(a, b domain.FinalGrade) bool {
			return a.ID == b.ID && a.SyncUID == b.SyncUID && a.AcademicYear == b.AcademicYear && a.SubjectID == b.SubjectID &&
				a.Subject == b.Subject && a.Kind == b.Kind && a.Period == b.Period &&
				a.Value100 == b.Value100 && a.RawValue == b.RawValue && a.Source == b.Source &&
				a.Comment == b.Comment && a.UpdatedAt.Equal(b.UpdatedAt)
		},
		deleteSQL:  `DELETE FROM final_grades WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO final_grades(id, sync_uid, academic_year, subject_id, subject, kind, period, value_100, raw_value, source, comment, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				sync_uid      = excluded.sync_uid,
				academic_year = excluded.academic_year,
				subject_id    = excluded.subject_id,
				subject       = excluded.subject,
				kind          = excluded.kind,
				period        = excluded.period,
				value_100     = excluded.value_100,
				raw_value     = excluded.raw_value,
				source        = excluded.source,
				comment       = excluded.comment,
				updated_at    = excluded.updated_at`,
		upsertArgs: func(f domain.FinalGrade) ([]any, error) {
			upd := ""
			if !f.UpdatedAt.IsZero() {
				upd = f.UpdatedAt.UTC().Format(time.RFC3339Nano)
			}
			return []any{f.ID, f.SyncUID, f.AcademicYear, f.SubjectID, f.Subject, f.Kind, f.Period, f.Value100, f.RawValue, f.Source, f.Comment, upd}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Holidays, cur.Holidays, tableSyncSpec[domain.Holiday, int]{
		key:        func(h domain.Holiday) int { return h.ID },
		equal:      func(a, b domain.Holiday) bool { return a == b },
		deleteSQL:  `DELETE FROM holidays WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO holidays(id, academic_year, name, start_date, end_date)
			VALUES(?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				academic_year = excluded.academic_year,
				name          = excluded.name,
				start_date    = excluded.start_date,
				end_date      = excluded.end_date`,
		upsertArgs: func(h domain.Holiday) ([]any, error) {
			return []any{h.ID, h.AcademicYear, h.Name, h.StartDate, h.EndDate}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Grades, cur.Grades, tableSyncSpec[domain.Grade, int]{
		key: func(g domain.Grade) int { return g.ID },
		equal: func(a, b domain.Grade) bool {
			return a.ID == b.ID && a.SyncUID == b.SyncUID && a.AcademicYear == b.AcademicYear &&
				a.SubjectID == b.SubjectID && a.Subject == b.Subject &&
				a.Value100 == b.Value100 && domain.NormalizeWeight(a.Weight) == domain.NormalizeWeight(b.Weight) &&
				a.Period == b.Period && a.Category == b.Category &&
				a.Comment == b.Comment && a.Draft == b.Draft && a.Date.Equal(b.Date) && a.UpdatedAt.Equal(b.UpdatedAt)
		},
		deleteSQL:  `DELETE FROM grades WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO grades(id, sync_uid, academic_year, subject_id, subject, value_100, weight, period, category, comment, draft, date, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				sync_uid      = excluded.sync_uid,
				academic_year = excluded.academic_year,
				subject_id    = excluded.subject_id,
				subject       = excluded.subject,
				value_100     = excluded.value_100,
				weight        = excluded.weight,
				period        = excluded.period,
				category      = excluded.category,
				comment       = excluded.comment,
				draft         = excluded.draft,
				date          = excluded.date,
				updated_at    = excluded.updated_at`,
		upsertArgs: func(g domain.Grade) ([]any, error) {
			upd := ""
			if !g.UpdatedAt.IsZero() {
				upd = g.UpdatedAt.UTC().Format(time.RFC3339Nano)
			}
			return []any{
				g.ID, g.SyncUID, g.AcademicYear, g.SubjectID, g.Subject, g.Value100,
				domain.NormalizeWeight(g.Weight), g.Period, domain.NormalizeGradeCategory(g.Category),
				g.Comment, boolToInt(g.Draft), g.Date.Format(time.RFC3339Nano), upd,
			}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Remarks, cur.Remarks, tableSyncSpec[domain.Remark, int]{
		key: func(r domain.Remark) int { return r.ID },
		equal: func(a, b domain.Remark) bool {
			return a.ID == b.ID && a.SyncUID == b.SyncUID && a.AcademicYear == b.AcademicYear &&
				a.SubjectID == b.SubjectID && a.Subject == b.Subject &&
				a.Period == b.Period && a.Text == b.Text && a.Topic == b.Topic && a.Resolved == b.Resolved && a.Date.Equal(b.Date) && a.UpdatedAt.Equal(b.UpdatedAt)
		},
		deleteSQL:  `DELETE FROM remarks WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO remarks(id, sync_uid, academic_year, subject_id, subject, period, text, topic, resolved, date, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				sync_uid      = excluded.sync_uid,
				academic_year = excluded.academic_year,
				subject_id    = excluded.subject_id,
				subject       = excluded.subject,
				period        = excluded.period,
				text          = excluded.text,
				topic         = excluded.topic,
				resolved      = excluded.resolved,
				date          = excluded.date,
				updated_at    = excluded.updated_at`,
		upsertArgs: func(r domain.Remark) ([]any, error) {
			upd := ""
			if !r.UpdatedAt.IsZero() {
				upd = r.UpdatedAt.UTC().Format(time.RFC3339Nano)
			}
			return []any{r.ID, r.SyncUID, r.AcademicYear, r.SubjectID, r.Subject, r.Period, r.Text, r.Topic, boolToInt(r.Resolved), r.Date.Format(time.RFC3339Nano), upd}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Attendance, cur.Attendance, tableSyncSpec[domain.Attendance, int]{
		key: func(a domain.Attendance) int { return a.ID },
		equal: func(a, b domain.Attendance) bool {
			return a.ID == b.ID && a.SyncUID == b.SyncUID && a.AcademicYear == b.AcademicYear &&
				a.SubjectID == b.SubjectID && a.Subject == b.Subject &&
				a.Period == b.Period && a.Kind == b.Kind && a.Lessons == b.Lessons &&
				a.Reason == b.Reason && a.Date.Equal(b.Date) && a.UpdatedAt.Equal(b.UpdatedAt)
		},
		deleteSQL:  `DELETE FROM attendance WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO attendance(id, sync_uid, academic_year, subject_id, subject, period, kind, lessons, reason, date, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				sync_uid      = excluded.sync_uid,
				academic_year = excluded.academic_year,
				subject_id    = excluded.subject_id,
				subject       = excluded.subject,
				period        = excluded.period,
				kind          = excluded.kind,
				lessons       = excluded.lessons,
				reason        = excluded.reason,
				date          = excluded.date,
				updated_at    = excluded.updated_at`,
		upsertArgs: func(a domain.Attendance) ([]any, error) {
			upd := ""
			if !a.UpdatedAt.IsZero() {
				upd = a.UpdatedAt.UTC().Format(time.RFC3339Nano)
			}
			return []any{a.ID, a.SyncUID, a.AcademicYear, a.SubjectID, a.Subject, a.Period, a.Kind, a.Lessons, a.Reason, a.Date.Format(time.RFC3339Nano), upd}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Homeworks, cur.Homeworks, tableSyncSpec[domain.Homework, int]{
		key: func(h domain.Homework) int { return h.ID },
		equal: func(a, b domain.Homework) bool {
			return a.ID == b.ID && a.SyncUID == b.SyncUID && a.AcademicYear == b.AcademicYear &&
				a.SubjectID == b.SubjectID && a.Subject == b.Subject &&
				a.Task == b.Task && a.DueDate == b.DueDate && a.Priority == b.Priority &&
				a.Done == b.Done && a.Recurrence == b.Recurrence && a.EstMinutes == b.EstMinutes &&
				a.Link == b.Link && a.Notes == b.Notes && a.DismissedAssessment == b.DismissedAssessment && slices.Equal(a.Tags, b.Tags) &&
				slices.Equal(a.Subtasks, b.Subtasks) && a.Created.Equal(b.Created) && a.UpdatedAt.Equal(b.UpdatedAt)
		},
		deleteSQL:  `DELETE FROM homeworks WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO homeworks(id, sync_uid, academic_year, subject_id, subject, task, due_date, priority, done, recurrence, est_minutes, tags, link, notes, dismissed_assessment, subtasks, created, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				sync_uid             = excluded.sync_uid,
				academic_year        = excluded.academic_year,
				subject_id           = excluded.subject_id,
				subject              = excluded.subject,
				task                 = excluded.task,
				due_date             = excluded.due_date,
				priority             = excluded.priority,
				done                 = excluded.done,
				recurrence           = excluded.recurrence,
				est_minutes          = excluded.est_minutes,
				tags                 = excluded.tags,
				link                 = excluded.link,
				notes                = excluded.notes,
				dismissed_assessment = excluded.dismissed_assessment,
				subtasks             = excluded.subtasks,
				created              = excluded.created,
				updated_at           = excluded.updated_at`,
		upsertArgs: func(h domain.Homework) ([]any, error) {
			tagsJSON := "[]"
			if len(h.Tags) > 0 {
				raw, err := json.Marshal(h.Tags)
				if err != nil {
					return nil, err
				}
				tagsJSON = string(raw)
			}
			subJSON := "[]"
			if len(h.Subtasks) > 0 {
				raw, err := json.Marshal(h.Subtasks)
				if err != nil {
					return nil, err
				}
				subJSON = string(raw)
			}
			upd := ""
			if !h.UpdatedAt.IsZero() {
				upd = h.UpdatedAt.UTC().Format(time.RFC3339Nano)
			}
			return []any{
				h.ID, h.SyncUID, h.AcademicYear, h.SubjectID, h.Subject, h.Task, h.DueDate,
				boolToInt(h.Priority), boolToInt(h.Done), domain.NormalizeRecurrence(h.Recurrence),
				h.EstMinutes, tagsJSON, h.Link, h.Notes, boolToInt(h.DismissedAssessment), subJSON, h.Created.Format(time.RFC3339Nano), upd,
			}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Schedule, cur.Schedule, tableSyncSpec[domain.Lesson, int]{
		key: func(l domain.Lesson) int { return l.ID },
		equal: func(a, b domain.Lesson) bool {
			return a.ID == b.ID && a.SyncUID == b.SyncUID && a.AcademicYear == b.AcademicYear &&
				a.Day == b.Day && a.StartTime == b.StartTime && a.SubjectID == b.SubjectID &&
				a.Subject == b.Subject && a.Room == b.Room && a.WeekParity == b.WeekParity &&
				a.UpdatedAt.Equal(b.UpdatedAt)
		},
		deleteSQL:  `DELETE FROM schedule WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO schedule(id, sync_uid, academic_year, day, start_time, subject_id, subject, room, week_parity, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				sync_uid      = excluded.sync_uid,
				academic_year = excluded.academic_year,
				day           = excluded.day,
				start_time    = excluded.start_time,
				subject_id    = excluded.subject_id,
				subject       = excluded.subject,
				room          = excluded.room,
				week_parity   = excluded.week_parity,
				updated_at    = excluded.updated_at`,
		upsertArgs: func(l domain.Lesson) ([]any, error) {
			upd := ""
			if !l.UpdatedAt.IsZero() {
				upd = l.UpdatedAt.UTC().Format(time.RFC3339Nano)
			}
			return []any{l.ID, l.SyncUID, l.AcademicYear, l.Day, l.StartTime, l.SubjectID, l.Subject, l.Room, domain.NormalizeWeekParity(l.WeekParity), upd}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.ScheduleOverrides, cur.ScheduleOverrides, tableSyncSpec[domain.ScheduleOverride, int]{
		key:        func(ov domain.ScheduleOverride) int { return ov.ID },
		equal:      func(a, b domain.ScheduleOverride) bool { return a == b },
		deleteSQL:  `DELETE FROM schedule_overrides WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO schedule_overrides(id, academic_year, date, lesson_id, canceled, start_time, subject_id, subject, room, notes)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				academic_year = excluded.academic_year,
				date          = excluded.date,
				lesson_id     = excluded.lesson_id,
				canceled      = excluded.canceled,
				start_time    = excluded.start_time,
				subject_id    = excluded.subject_id,
				subject       = excluded.subject,
				room          = excluded.room,
				notes         = excluded.notes`,
		upsertArgs: func(ov domain.ScheduleOverride) ([]any, error) {
			return []any{ov.ID, ov.AcademicYear, ov.Date, ov.LessonID, boolToInt(ov.Canceled), ov.StartTime, ov.SubjectID, ov.Subject, ov.Room, ov.Notes}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.BellSchedule, cur.BellSchedule, tableSyncSpec[domain.BellSlot, yearBellKey]{
		key:        func(bs domain.BellSlot) yearBellKey { return yearBellKey{year: bs.AcademicYear, num: bs.LessonNumber} },
		equal:      func(a, b domain.BellSlot) bool { return a == b },
		deleteSQL:  `DELETE FROM bell_schedule WHERE academic_year = ? AND lesson_number = ?`,
		deleteArgs: func(k yearBellKey) []any { return []any{k.year, k.num} },
		upsertSQL: `INSERT INTO bell_schedule(academic_year, lesson_number, start_time, end_time)
			VALUES(?, ?, ?, ?)
			ON CONFLICT(academic_year, lesson_number) DO UPDATE SET
				start_time = excluded.start_time,
				end_time   = excluded.end_time`,
		upsertArgs: func(bs domain.BellSlot) ([]any, error) {
			return []any{bs.AcademicYear, bs.LessonNumber, bs.StartTime, bs.EndTime}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Activities, cur.Activities, tableSyncSpec[domain.Activity, int]{
		key: func(a domain.Activity) int { return a.ID },
		equal: func(a, b domain.Activity) bool {
			return a.ID == b.ID && a.SyncUID == b.SyncUID && a.AcademicYear == b.AcademicYear && a.Title == b.Title &&
				a.Category == b.Category && a.Day == b.Day && a.StartTime == b.StartTime &&
				a.EndTime == b.EndTime && a.Location == b.Location && a.Color == b.Color &&
				a.Notes == b.Notes && a.Enabled == b.Enabled && a.UpdatedAt.Equal(b.UpdatedAt)
		},
		deleteSQL:  `DELETE FROM activities WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO activities(id, sync_uid, academic_year, title, category, day, start_time, end_time, location, color, notes, enabled, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				sync_uid      = excluded.sync_uid,
				academic_year = excluded.academic_year,
				title         = excluded.title,
				category      = excluded.category,
				day           = excluded.day,
				start_time    = excluded.start_time,
				end_time      = excluded.end_time,
				location      = excluded.location,
				color         = excluded.color,
				notes         = excluded.notes,
				enabled       = excluded.enabled,
				updated_at    = excluded.updated_at`,
		upsertArgs: func(a domain.Activity) ([]any, error) {
			upd := ""
			if !a.UpdatedAt.IsZero() {
				upd = a.UpdatedAt.UTC().Format(time.RFC3339Nano)
			}
			return []any{a.ID, a.SyncUID, a.AcademicYear, a.Title, a.Category, a.Day, a.StartTime, a.EndTime, a.Location, a.Color, a.Notes, boolToInt(a.Enabled), upd}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.Exams, cur.Exams, tableSyncSpec[domain.Exam, int]{
		key: func(ex domain.Exam) int { return ex.ID },
		equal: func(a, b domain.Exam) bool {
			return a.ID == b.ID && a.SyncUID == b.SyncUID && a.AcademicYear == b.AcademicYear &&
				a.SubjectID == b.SubjectID && a.Subject == b.Subject &&
				a.Title == b.Title && a.Kind == b.Kind && a.Date == b.Date &&
				a.Room == b.Room && a.Notes == b.Notes && a.Prepared == b.Prepared && a.Created.Equal(b.Created) && a.UpdatedAt.Equal(b.UpdatedAt)
		},
		deleteSQL:  `DELETE FROM exams WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO exams(id, sync_uid, academic_year, subject_id, subject, title, kind, date, room, notes, prepared, created, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				sync_uid      = excluded.sync_uid,
				academic_year = excluded.academic_year,
				subject_id    = excluded.subject_id,
				subject       = excluded.subject,
				title         = excluded.title,
				kind          = excluded.kind,
				date          = excluded.date,
				room          = excluded.room,
				notes         = excluded.notes,
				prepared      = excluded.prepared,
				created       = excluded.created,
				updated_at    = excluded.updated_at`,
		upsertArgs: func(ex domain.Exam) ([]any, error) {
			upd := ""
			if !ex.UpdatedAt.IsZero() {
				upd = ex.UpdatedAt.UTC().Format(time.RFC3339Nano)
			}
			return []any{ex.ID, ex.SyncUID, ex.AcademicYear, ex.SubjectID, ex.Subject, ex.Title, ex.Kind, ex.Date, ex.Room, ex.Notes, boolToInt(ex.Prepared), ex.Created.Format(time.RFC3339Nano), upd}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.ExamPrepTracks, cur.ExamPrepTracks, tableSyncSpec[domain.ExamPrepTrack, int]{
		key: func(tr domain.ExamPrepTrack) int { return tr.ID },
		equal: func(a, b domain.ExamPrepTrack) bool {
			if a.ID != b.ID || a.AcademicYear != b.AcademicYear || a.ExamID != b.ExamID ||
				a.SubjectID != b.SubjectID || a.Subject != b.Subject || a.Title != b.Title ||
				a.ExamType != b.ExamType || a.TargetScore != b.TargetScore || a.MaxScore != b.MaxScore ||
				a.ExamDate != b.ExamDate || !a.UpdatedAt.Equal(b.UpdatedAt) ||
				!slices.Equal(a.Topics, b.Topics) || len(a.Mocks) != len(b.Mocks) {
				return false
			}
			for i := range a.Mocks {
				m1, m2 := a.Mocks[i], b.Mocks[i]
				if m1.ID != m2.ID || m1.Date != m2.Date || m1.RawScore != m2.RawScore ||
					m1.ScaledScore != m2.ScaledScore || m1.DurationMin != m2.DurationMin ||
					m1.DurationSec != m2.DurationSec || m1.Notes != m2.Notes ||
					!slices.Equal(m1.Mistakes, m2.Mistakes) || !m1.RecordedAt.Equal(m2.RecordedAt) {
					return false
				}
			}
			return true
		},
		deleteSQL:  `DELETE FROM exam_prep_tracks WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO exam_prep_tracks(id, academic_year, exam_id, subject_id, subject, title, exam_type, target_score, max_score, exam_date, topics, mocks, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				academic_year = excluded.academic_year,
				exam_id       = excluded.exam_id,
				subject_id    = excluded.subject_id,
				subject       = excluded.subject,
				title         = excluded.title,
				exam_type     = excluded.exam_type,
				target_score  = excluded.target_score,
				max_score     = excluded.max_score,
				exam_date     = excluded.exam_date,
				topics        = excluded.topics,
				mocks         = excluded.mocks,
				updated_at    = excluded.updated_at`,
		upsertArgs: func(tr domain.ExamPrepTrack) ([]any, error) {
			topicsJSON := "[]"
			if len(tr.Topics) > 0 {
				raw, err := json.Marshal(tr.Topics)
				if err != nil {
					return nil, err
				}
				topicsJSON = string(raw)
			}
			mocksJSON := "[]"
			if len(tr.Mocks) > 0 {
				raw, err := json.Marshal(tr.Mocks)
				if err != nil {
					return nil, err
				}
				mocksJSON = string(raw)
			}
			return []any{
				tr.ID, tr.AcademicYear, tr.ExamID, tr.SubjectID, tr.Subject, tr.Title,
				tr.ExamType, tr.TargetScore, tr.MaxScore, tr.ExamDate,
				topicsJSON, mocksJSON, tr.UpdatedAt.Format(time.RFC3339Nano),
			}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.ReviewCards, cur.ReviewCards, tableSyncSpec[domain.ReviewCard, int]{
		key: func(rc domain.ReviewCard) int { return rc.ID },
		equal: func(a, b domain.ReviewCard) bool {
			return a.ID == b.ID && a.SyncUID == b.SyncUID && a.AcademicYear == b.AcademicYear &&
				a.SubjectID == b.SubjectID && a.Subject == b.Subject &&
				a.Deck == b.Deck && slices.Equal(a.Tags, b.Tags) &&
				a.Prompt == b.Prompt && a.Answer == b.Answer &&
				a.SourceGradeID == b.SourceGradeID && a.SourceExamID == b.SourceExamID &&
				a.SourcePrepTrackID == b.SourcePrepTrackID && a.SourceMockID == b.SourceMockID &&
				a.ExamTrackID == b.ExamTrackID && a.TopicID == b.TopicID &&
				a.IntervalDays == b.IntervalDays && a.EaseFactor == b.EaseFactor &&
				a.Repetitions == b.Repetitions && a.Lapses == b.Lapses &&
				a.TotalReviews == b.TotalReviews && a.NextReview == b.NextReview &&
				a.Scheduler == b.Scheduler && a.Stability == b.Stability &&
				a.Difficulty == b.Difficulty && a.State == b.State &&
				a.LastReview.Equal(b.LastReview) && a.CreatedAt.Equal(b.CreatedAt) && a.UpdatedAt.Equal(b.UpdatedAt)
		},
		deleteSQL:  `DELETE FROM review_cards WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO review_cards(id, sync_uid, academic_year, subject_id, subject, deck, tags, prompt, answer, source_grade_id, source_exam_id, source_prep_track_id, source_mock_id, exam_track_id, topic_id, interval_days, ease_factor, repetitions, lapses, total_reviews, next_review, last_review, created_at, updated_at, scheduler, stability, difficulty, card_state)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				sync_uid             = excluded.sync_uid,
				academic_year        = excluded.academic_year,
				subject_id           = excluded.subject_id,
				subject              = excluded.subject,
				deck                 = excluded.deck,
				tags                 = excluded.tags,
				prompt               = excluded.prompt,
				answer               = excluded.answer,
				source_grade_id      = excluded.source_grade_id,
				source_exam_id       = excluded.source_exam_id,
				source_prep_track_id = excluded.source_prep_track_id,
				source_mock_id       = excluded.source_mock_id,
				exam_track_id        = excluded.exam_track_id,
				topic_id             = excluded.topic_id,
				interval_days        = excluded.interval_days,
				ease_factor          = excluded.ease_factor,
				repetitions          = excluded.repetitions,
				lapses               = excluded.lapses,
				total_reviews        = excluded.total_reviews,
				next_review          = excluded.next_review,
				last_review          = excluded.last_review,
				created_at           = excluded.created_at,
				updated_at           = excluded.updated_at,
				scheduler            = excluded.scheduler,
				stability            = excluded.stability,
				difficulty           = excluded.difficulty,
				card_state           = excluded.card_state`,
		upsertArgs: func(rc domain.ReviewCard) ([]any, error) {
			tagsJSON := "[]"
			if len(rc.Tags) > 0 {
				raw, err := json.Marshal(rc.Tags)
				if err != nil {
					return nil, err
				}
				tagsJSON = string(raw)
			}
			lastStr := ""
			if !rc.LastReview.IsZero() {
				lastStr = rc.LastReview.Format(time.RFC3339Nano)
			}
			upd := ""
			if !rc.UpdatedAt.IsZero() {
				upd = rc.UpdatedAt.UTC().Format(time.RFC3339Nano)
			}
			return []any{
				rc.ID, rc.SyncUID, rc.AcademicYear, rc.SubjectID, rc.Subject, rc.Deck, tagsJSON, rc.Prompt, rc.Answer,
				rc.SourceGradeID, rc.SourceExamID, rc.SourcePrepTrackID, rc.SourceMockID,
				rc.ExamTrackID, rc.TopicID, rc.IntervalDays, rc.EaseFactor, rc.Repetitions,
				rc.Lapses, rc.TotalReviews, rc.NextReview, lastStr, rc.CreatedAt.Format(time.RFC3339Nano), upd,
				rc.Scheduler, rc.Stability, rc.Difficulty, rc.State,
			}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.StudySessions, cur.StudySessions, tableSyncSpec[domain.StudySession, int]{
		key: func(s domain.StudySession) int { return s.ID },
		equal: func(a, b domain.StudySession) bool {
			return a.ID == b.ID && a.SyncUID == b.SyncUID && a.AcademicYear == b.AcademicYear &&
				a.SubjectID == b.SubjectID && a.Subject == b.Subject &&
				a.Minutes == b.Minutes && a.Notes == b.Notes &&
				a.TargetKind == b.TargetKind && a.TargetID == b.TargetID &&
				a.TargetTitle == b.TargetTitle && a.CompletedAt.Equal(b.CompletedAt) && a.UpdatedAt.Equal(b.UpdatedAt)
		},
		deleteSQL:  `DELETE FROM study_sessions WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO study_sessions(id, sync_uid, academic_year, subject_id, subject, minutes, notes, target_kind, target_id, target_title, completed_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				sync_uid      = excluded.sync_uid,
				academic_year = excluded.academic_year,
				subject_id    = excluded.subject_id,
				subject       = excluded.subject,
				minutes       = excluded.minutes,
				notes         = excluded.notes,
				target_kind   = excluded.target_kind,
				target_id     = excluded.target_id,
				target_title  = excluded.target_title,
				completed_at  = excluded.completed_at,
				updated_at    = excluded.updated_at`,
		upsertArgs: func(s domain.StudySession) ([]any, error) {
			upd := ""
			if !s.UpdatedAt.IsZero() {
				upd = s.UpdatedAt.UTC().Format(time.RFC3339Nano)
			}
			return []any{s.ID, s.SyncUID, s.AcademicYear, s.SubjectID, s.Subject, s.Minutes, s.Notes, s.TargetKind, s.TargetID, s.TargetTitle, s.CompletedAt.Format(time.RFC3339Nano), upd}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.PeriodSnapshots, cur.PeriodSnapshots, tableSyncSpec[domain.PeriodSnapshot, yearPeriodKey]{
		key: func(snap domain.PeriodSnapshot) yearPeriodKey {
			return yearPeriodKey{year: snap.AcademicYear, period: snap.Period}
		},
		equal: func(a, b domain.PeriodSnapshot) bool {
			return a.AcademicYear == b.AcademicYear && a.Period == b.Period &&
				a.GradingScale == b.GradingScale && a.Thresholds == b.Thresholds &&
				a.OverallAvg == b.OverallAvg && a.FrozenAt.Equal(b.FrozenAt) &&
				slices.Equal(a.Subjects, b.Subjects) && slices.Equal(a.Buckets, b.Buckets)
		},
		deleteSQL:  `DELETE FROM period_snapshots WHERE academic_year = ? AND period = ?`,
		deleteArgs: func(k yearPeriodKey) []any { return []any{k.year, k.period} },
		upsertSQL: `INSERT INTO period_snapshots(academic_year, period, grading_scale, threshold_1, threshold_2, threshold_3, frozen_at, overall_avg, subjects, buckets)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(academic_year, period) DO UPDATE SET
				grading_scale = excluded.grading_scale,
				threshold_1   = excluded.threshold_1,
				threshold_2   = excluded.threshold_2,
				threshold_3   = excluded.threshold_3,
				frozen_at     = excluded.frozen_at,
				overall_avg   = excluded.overall_avg,
				subjects      = excluded.subjects,
				buckets       = excluded.buckets`,
		upsertArgs: func(snap domain.PeriodSnapshot) ([]any, error) {
			rawSubj, err := json.Marshal(snap.Subjects)
			if err != nil {
				return nil, err
			}
			bucketsJSON := "[]"
			if len(snap.Buckets) > 0 {
				rawBuckets, err := json.Marshal(snap.Buckets)
				if err != nil {
					return nil, err
				}
				bucketsJSON = string(rawBuckets)
			}
			return []any{
				snap.AcademicYear, snap.Period, snap.GradingScale,
				snap.Thresholds[0], snap.Thresholds[1], snap.Thresholds[2],
				snap.FrozenAt.Format(time.RFC3339Nano), snap.OverallAvg, string(rawSubj), bucketsJSON,
			}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.WeeklyReviews, cur.WeeklyReviews, tableSyncSpec[domain.WeeklyReview, int]{
		key: func(wr domain.WeeklyReview) int { return wr.ID },
		equal: func(a, b domain.WeeklyReview) bool {
			return a.ID == b.ID && a.SyncUID == b.SyncUID && a.AcademicYear == b.AcademicYear &&
				a.WeekStart == b.WeekStart && a.CompletedAt.Equal(b.CompletedAt) &&
				a.HealthScore == b.HealthScore && a.FocusMinutes == b.FocusMinutes &&
				a.GradesCount == b.GradesCount && a.DoneHomeworks == b.DoneHomeworks &&
				a.OverdueResolved == b.OverdueResolved && a.WinNote == b.WinNote &&
				a.FocusNote == b.FocusNote && a.UpdatedAt.Equal(b.UpdatedAt)
		},
		deleteSQL:  `DELETE FROM weekly_reviews WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO weekly_reviews(id, sync_uid, academic_year, week_start, completed_at, health_score, focus_minutes, grades_count, done_homeworks, overdue_resolved, win_note, focus_note, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				sync_uid         = excluded.sync_uid,
				academic_year    = excluded.academic_year,
				week_start       = excluded.week_start,
				completed_at     = excluded.completed_at,
				health_score     = excluded.health_score,
				focus_minutes    = excluded.focus_minutes,
				grades_count     = excluded.grades_count,
				done_homeworks   = excluded.done_homeworks,
				overdue_resolved = excluded.overdue_resolved,
				win_note         = excluded.win_note,
				focus_note       = excluded.focus_note,
				updated_at       = excluded.updated_at`,
		upsertArgs: func(wr domain.WeeklyReview) ([]any, error) {
			upd := ""
			if !wr.UpdatedAt.IsZero() {
				upd = wr.UpdatedAt.UTC().Format(time.RFC3339Nano)
			}
			return []any{
				wr.ID, wr.SyncUID, wr.AcademicYear, wr.WeekStart, wr.CompletedAt.Format(time.RFC3339Nano),
				wr.HealthScore, wr.FocusMinutes, wr.GradesCount, wr.DoneHomeworks,
				wr.OverdueResolved, wr.WinNote, wr.FocusNote, upd,
			}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.ReadingItems, cur.ReadingItems, tableSyncSpec[domain.ReadingItem, int]{
		key: func(r domain.ReadingItem) int { return r.ID },
		equal: func(a, b domain.ReadingItem) bool {
			return a.ID == b.ID && a.SyncUID == b.SyncUID && a.AcademicYear == b.AcademicYear &&
				a.Subject == b.Subject && a.Title == b.Title && a.Kind == b.Kind &&
				a.UnitLabel == b.UnitLabel && a.TotalUnits == b.TotalUnits &&
				a.CompletedUnits == b.CompletedUnits && a.DueDate == b.DueDate &&
				a.ExamTrackID == b.ExamTrackID && a.EstMinPerUnit == b.EstMinPerUnit &&
				a.Status == b.Status && a.Link == b.Link && a.Notes == b.Notes &&
				a.UpdatedAt.Equal(b.UpdatedAt)
		},
		deleteSQL:  `DELETE FROM reading_items WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO reading_items(id, sync_uid, academic_year, subject, title, kind, unit_label, total_units, completed_units, due_date, exam_track_id, est_min_per_unit, status, link, notes, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				sync_uid         = excluded.sync_uid,
				academic_year    = excluded.academic_year,
				subject          = excluded.subject,
				title            = excluded.title,
				kind             = excluded.kind,
				unit_label       = excluded.unit_label,
				total_units      = excluded.total_units,
				completed_units  = excluded.completed_units,
				due_date         = excluded.due_date,
				exam_track_id    = excluded.exam_track_id,
				est_min_per_unit = excluded.est_min_per_unit,
				status           = excluded.status,
				link             = excluded.link,
				notes            = excluded.notes,
				updated_at       = excluded.updated_at`,
		upsertArgs: func(r domain.ReadingItem) ([]any, error) {
			upd := ""
			if !r.UpdatedAt.IsZero() {
				upd = r.UpdatedAt.UTC().Format(time.RFC3339Nano)
			}
			return []any{
				r.ID, r.SyncUID, r.AcademicYear, r.Subject, r.Title, r.Kind, r.UnitLabel, r.TotalUnits,
				r.CompletedUnits, r.DueDate, r.ExamTrackID, r.EstMinPerUnit, r.Status, r.Link, r.Notes, upd,
			}, nil
		},
	}); err != nil {
		return err
	}

	if err := syncTableTx(tx, prev.PinnedTimeboxes, cur.PinnedTimeboxes, tableSyncSpec[domain.PinnedTimebox, int]{
		key: func(p domain.PinnedTimebox) int { return p.ID },
		equal: func(a, b domain.PinnedTimebox) bool {
			return a.ID == b.ID && a.SyncUID == b.SyncUID && a.AcademicYear == b.AcademicYear &&
				a.Date == b.Date && a.StartMin == b.StartMin && a.DurationMin == b.DurationMin &&
				a.Kind == b.Kind && a.RefID == b.RefID && a.Subject == b.Subject &&
				a.Title == b.Title && a.UpdatedAt.Equal(b.UpdatedAt)
		},
		deleteSQL:  `DELETE FROM pinned_timeboxes WHERE id = ?`,
		deleteArgs: func(k int) []any { return []any{k} },
		upsertSQL: `INSERT INTO pinned_timeboxes(id, sync_uid, academic_year, date, start_min, duration_min, kind, ref_id, subject, title, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				sync_uid      = excluded.sync_uid,
				academic_year = excluded.academic_year,
				date          = excluded.date,
				start_min     = excluded.start_min,
				duration_min  = excluded.duration_min,
				kind          = excluded.kind,
				ref_id        = excluded.ref_id,
				subject       = excluded.subject,
				title         = excluded.title,
				updated_at    = excluded.updated_at`,
		upsertArgs: func(p domain.PinnedTimebox) ([]any, error) {
			upd := ""
			if !p.UpdatedAt.IsZero() {
				upd = p.UpdatedAt.UTC().Format(time.RFC3339Nano)
			}
			return []any{
				p.ID, p.SyncUID, p.AcademicYear, p.Date, p.StartMin, p.DurationMin, p.Kind, p.RefID, p.Subject, p.Title, upd,
			}, nil
		},
	}); err != nil {
		return err
	}

	type tombstoneKey struct {
		typ string
		key string
	}
	tKeyFor := func(tb domain.SyncTombstone) string {
		if tb.EntityUID != "" {
			return "uid:" + tb.EntityUID
		}
		return fmt.Sprintf("id:%d", tb.EntityID)
	}
	return syncTableTx(tx, prev.Tombstones, cur.Tombstones, tableSyncSpec[domain.SyncTombstone, tombstoneKey]{
		key: func(tb domain.SyncTombstone) tombstoneKey {
			return tombstoneKey{typ: tb.EntityType, key: tKeyFor(tb)}
		},
		equal: func(a, b domain.SyncTombstone) bool {
			return a.EntityType == b.EntityType && a.EntityID == b.EntityID && a.EntityUID == b.EntityUID && a.DeletedAt.Equal(b.DeletedAt)
		},
		deleteSQL:  `DELETE FROM sync_tombstones WHERE entity_type = ? AND tombstone_key = ?`,
		deleteArgs: func(k tombstoneKey) []any { return []any{k.typ, k.key} },
		upsertSQL: `INSERT INTO sync_tombstones(entity_type, tombstone_key, entity_id, entity_uid, deleted_at)
			VALUES(?, ?, ?, ?, ?)
			ON CONFLICT(entity_type, tombstone_key) DO UPDATE SET
				entity_id  = excluded.entity_id,
				entity_uid = excluded.entity_uid,
				deleted_at = excluded.deleted_at`,
		upsertArgs: func(tb domain.SyncTombstone) ([]any, error) {
			return []any{tb.EntityType, tKeyFor(tb), tb.EntityID, tb.EntityUID, tb.DeletedAt.UTC().Format(time.RFC3339Nano)}, nil
		},
	})
}
