package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	// TargetKindReview marks a grouped SM-2 / FSRS-6 spaced repetition block in WeekStudyPlan.
	TargetKindReview = "review"
	// TargetKindReading marks a Reading Pacer block in WeekStudyPlan.
	TargetKindReading = "reading"
)

// WeekPlanOptions configures the multi-day adaptive study scheduler.
type WeekPlanOptions struct {
	Days            int  `json:"days"`              // 1..14, default 7
	DailyBudgetMin  int  `json:"daily_budget_min"`  // 0 = auto (Settings.FocusDailyGoalMin or 90)
	StartHour       int  `json:"start_hour"`        // 5..20, default 9
	EndHour         int  `json:"end_hour"`          // StartHour+1..24, default 22
	BreakMin        int  `json:"break_min"`         // 0..60, default 10
	RespectRestDays bool `json:"respect_rest_days"` // skip Settings.RestWeekdays
}

// DefaultWeekPlanOptions returns sensible defaults for a 7-day plan.
func DefaultWeekPlanOptions() WeekPlanOptions {
	return WeekPlanOptions{
		Days:            7,
		DailyBudgetMin:  0,
		StartHour:       9,
		EndHour:         22,
		BreakMin:        10,
		RespectRestDays: true,
	}
}

// Normalize clamps option fields into safe bounds.
func (o *WeekPlanOptions) Normalize() {
	if o.Days <= 0 {
		o.Days = 7
	} else if o.Days > 14 {
		o.Days = 14
	}
	if o.StartHour < 5 || o.StartHour > 20 {
		o.StartHour = 9
	}
	if o.EndHour <= o.StartHour || o.EndHour > 24 {
		o.EndHour = 22
		if o.EndHour <= o.StartHour {
			o.EndHour = min(24, o.StartHour+2)
		}
	}
	if o.BreakMin < 0 {
		o.BreakMin = 0
	} else if o.BreakMin > 60 {
		o.BreakMin = 60
	}
	if o.DailyBudgetMin < 0 {
		o.DailyBudgetMin = 0
	} else if o.DailyBudgetMin > 600 {
		o.DailyBudgetMin = 600
	}
}

// PlannedBlock is a single scheduled (or unscheduled) focus block inside a WeekStudyPlan.
type PlannedBlock struct {
	Date          string `json:"date"`       // YYYY-MM-DD (empty if unscheduled)
	StartTime     string `json:"start_time"` // HH:MM
	EndTime       string `json:"end_time"`   // HH:MM
	Minutes       int    `json:"minutes"`
	Kind          string `json:"kind"`      // "hw", "exam", "review"
	TargetID      int    `json:"target_id"` // HW or Exam ID (0 for grouped review)
	SubtaskID     int    `json:"subtask_id,omitzero"`
	Subject       string `json:"subject"`
	Title         string `json:"title"`
	DueDate       string `json:"due_date"`
	Priority      bool   `json:"priority"`
	Overdue       bool   `json:"overdue"`
	AtRisk        bool   `json:"at_risk"`
	ErrorPriority bool   `json:"error_priority,omitzero"`
	ErrorCount    int    `json:"error_count,omitzero"`
	Calibrated    bool   `json:"calibrated,omitzero"`
	Pinned        bool   `json:"pinned,omitzero"`
	PinnedID      int    `json:"pinned_id,omitzero"`
}

// DayPlanSlot represents one calendar day's capacity, lesson load, and assigned study blocks.
type DayPlanSlot struct {
	Date          string         `json:"date"`
	Weekday       int            `json:"weekday"` // 0=Mon..6=Sun
	IsToday       bool           `json:"is_today"`
	IsRestDay     bool           `json:"is_rest_day"`
	IsHoliday     bool           `json:"is_holiday"`
	HolidayName   string         `json:"holiday_name,omitempty"`
	LessonsCount  int            `json:"lessons_count"`
	LastLessonEnd string         `json:"last_lesson_end,omitempty"`
	WindowStart   string         `json:"window_start"`
	WindowEnd     string         `json:"window_end"`
	CapacityMin   int            `json:"capacity_min"`
	PlannedMin    int            `json:"planned_min"`
	LoadPercent   int            `json:"load_percent"`
	Overloaded    bool           `json:"overloaded"`
	ExamsDue      int            `json:"exams_due"`
	HWDue         int            `json:"hw_due"`
	Blocks        []PlannedBlock `json:"blocks"`
}

// WeekStudyPlan holds a deadline-aware multi-day workload & focus schedule.
type WeekStudyPlan struct {
	StartDate        string          `json:"start_date"`
	EndDate          string          `json:"end_date"`
	DailyBudgetMin   int             `json:"daily_budget_min"`
	RespectRestDays  bool            `json:"respect_rest_days"`
	TotalCapacityMin int             `json:"total_capacity_min"`
	TotalPlannedMin  int             `json:"total_planned_min"`
	TodayMinutesDone int             `json:"today_minutes_done"`
	OverloadedDays   int             `json:"overloaded_days"`
	UnscheduledCount int             `json:"unscheduled_count"`
	UnscheduledMin   int             `json:"unscheduled_min"`
	Days             []DayPlanSlot   `json:"days"`
	Unscheduled      []PlannedBlock  `json:"unscheduled,omitempty"`
	Tips             []string        `json:"tips,omitempty"`
	Options          WeekPlanOptions `json:"options"`
}

// ComputeWeekPlan builds a balanced multi-day study schedule across real free post-class windows,
// respecting bi-weekly schedules, overrides, holidays, rest days, exam prep tracks, and SM-2 reviews.
func (d *Diary) ComputeWeekPlan(opts WeekPlanOptions, period int, includeDrafts bool, now time.Time) WeekStudyPlan {
	opts.Normalize()
	if d == nil {
		return WeekStudyPlan{Options: opts}
	}

	localNow := resolveNow(now)
	loc := resolveLocation(localNow)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	todayStr := today.Format("2006-01-02")
	year := d.ActiveYear()

	budget := opts.DailyBudgetMin
	if budget <= 0 {
		if d.Settings.FocusDailyGoalMin > 0 {
			budget = d.Settings.FocusDailyGoalMin
		} else {
			budget = 90
		}
	}

	study := d.StudyAnalytics(localNow)
	endLimit := opts.EndHour * 60
	nowMin := ((localNow.Hour()*60 + localNow.Minute() + 4) / 5) * 5

	// Prepare per-day slots with real free windows.
	days := make([]DayPlanSlot, opts.Days)
	cursors := make([]int, opts.Days)
	hwDueByDate := make(map[string]int)
	examDueByDate := make(map[string]int)

	for _, h := range d.Homeworks {
		if h.AcademicYear == year && !h.Done && h.DueDate != "" {
			hwDueByDate[h.DueDate]++
		}
	}
	for _, ex := range d.Exams {
		if ex.AcademicYear == year && !ex.Prepared && ex.Date != "" {
			examDueByDate[ex.Date]++
		}
	}

	totalCap := 0
	for i := range opts.Days {
		dayDate := today.AddDate(0, 0, i)
		dateStr := dayDate.Format("2006-01-02")
		wd := (int(dayDate.Weekday()) + 6) % 7 // Mon=0..Sun=6
		hol, isHol := d.IsHoliday(year, dayDate)
		isRest := d.IsRestDay(dayDate)

		effLessons := d.EffectiveLessonsForDateInYear(year, dayDate)
		lastEnd := 0
		lastEndStr := ""
		for _, el := range effLessons {
			if endStr := d.LessonEndTimeForYear(year, el.StartTime); endStr != "" {
				if endM, ok := parseClockMinutes(endStr); ok && endM > lastEnd {
					lastEnd = endM
					lastEndStr = endStr
				}
			}
		}

		startMin := opts.StartHour * 60
		if lastEnd > 0 && lastEnd+30 > startMin {
			startMin = lastEnd + 30
		}
		if i == 0 && nowMin > startMin {
			startMin = nowMin
		}
		if startMin > endLimit {
			startMin = endLimit
		}

		avail := max(0, endLimit-startMin)
		// Subtract enabled extracurricular activities ("My Activities") overlapping the study window as busy slots.
		for _, act := range d.Activities {
			if !act.Enabled || act.Day != wd || (act.AcademicYear != "" && act.AcademicYear != year) {
				continue
			}
			actStart, ok1 := parseClockMinutes(act.StartTime)
			if !ok1 {
				continue
			}
			actEnd := actStart + act.DurationMin()
			ovStart := max(startMin, actStart)
			ovEnd := min(endLimit, actEnd)
			if ovEnd > ovStart {
				avail = max(0, avail-(ovEnd-ovStart))
			}
		}
		capMin := min(budget, avail)
		if i == 0 {
			capMin = max(0, min(budget-study.TodayMinutes, avail))
		}
		if isHol || (opts.RespectRestDays && isRest) {
			capMin = 0
		}
		totalCap += capMin

		cursors[i] = startMin
		days[i] = DayPlanSlot{
			Date:          dateStr,
			Weekday:       wd,
			IsToday:       i == 0,
			IsRestDay:     isRest,
			IsHoliday:     isHol,
			HolidayName:   hol.Name,
			LessonsCount:  len(effLessons),
			LastLessonEnd: lastEndStr,
			WindowStart:   formatClockMinutes(startMin),
			WindowEnd:     formatClockMinutes(endLimit),
			CapacityMin:   capMin,
			ExamsDue:      examDueByDate[dateStr],
			HWDue:         hwDueByDate[dateStr],
			Blocks:        []PlannedBlock{},
		}
	}

	// Build risk-subject set so struggling subjects get priority.
	atRisk := make(map[string]bool)
	for _, st := range d.SubjectStats(period, "", includeDrafts, localNow) {
		if st.Tier <= 1 || (st.PersonalGoal100 > 0 && !st.GoalMet) {
			atRisk[strings.ToLower(strings.TrimSpace(st.Subject))] = true
		}
	}

	// Build exam prep topic remaining minutes & recent mock mistake counts by subject/track.
	prepRemBySubj := make(map[string]int)
	mockErrBySubj := make(map[string]int)
	mockErrByTrack := make(map[int]int)
	recentCutoff := today.AddDate(0, 0, -30).Format("2006-01-02")
	for _, trk := range d.ExamPrepTracks {
		if trk.AcademicYear != year {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(trk.Subject))
		mastered, _, total, _ := trk.MasteryStats()
		remTopics := total - mastered
		if remTopics > 0 {
			prepRemBySubj[key] += remTopics * 20
		}
		errCount := 0
		for _, mk := range trk.Mocks {
			if mk.Date >= recentCutoff && len(mk.Mistakes) > 0 {
				errCount += len(mk.Mistakes)
			}
		}
		if errCount > 0 {
			mockErrByTrack[trk.ID] += errCount
			mockErrBySubj[key] += errCount
			prepRemBySubj[key] += errCount * 15
		}
	}

	// Count leech SM-2 review cards (Lapses >= 2) per subject and exam track.
	leechBySubj := make(map[string]int)
	leechByTrack := make(map[int]int)
	totalLeeches := 0
	for _, rc := range d.ReviewCards {
		if rc.AcademicYear != year || rc.Lapses < LeechLapseThreshold {
			continue
		}
		totalLeeches++
		key := strings.ToLower(strings.TrimSpace(rc.Subject))
		leechBySubj[key]++
		trID := rc.ExamTrackID
		if trID == 0 {
			trID = rc.SourcePrepTrackID
		}
		if trID > 0 {
			leechByTrack[trID]++
		}
	}

	focusByTarget := d.StudyMinutesByTarget()
	horizonEnd := today.AddDate(0, 0, opts.Days+7).Format("2006-01-02")
	coveredSubjects := make(map[string]bool)
	coveredTrackIDs := make(map[int]bool)

	var work []PlannedBlock

	cal := TimeCalibration{OverallRatio: 1.0}
	if d.Settings.UseTimeCalibration {
		cal = d.ComputeTimeCalibration(localNow)
	}

	// 1. Active Homeworks (split into individual milestone blocks when undone subtasks have DueDate).
	for _, h := range d.Homeworks {
		if h.AcademicYear != year || h.Done {
			continue
		}
		risk := atRisk[strings.ToLower(strings.TrimSpace(h.Subject))]
		calFactor, hasCal := 1.0, false
		if d.Settings.UseTimeCalibration {
			calFactor, hasCal = cal.FactorForSubject(h.Subject)
		}

		var milestones []Subtask
		for _, st := range h.Subtasks {
			if !st.Done && strings.TrimSpace(st.DueDate) != "" {
				milestones = append(milestones, st)
			}
		}
		if len(milestones) > 0 {
			for _, st := range milestones {
				est := st.EstMinutes
				if est <= 0 {
					est = 25
				}
				if hasCal {
					est = max(15, int(float64(est)*calFactor+0.5))
				}
				est = min(est, 120)
				overdue := st.DueDate < todayStr
				work = append(work, PlannedBlock{
					Minutes:    est,
					Kind:       TargetKindHW,
					TargetID:   h.ID,
					SubtaskID:  st.ID,
					Subject:    h.Subject,
					Title:      h.Task + " — " + st.Title,
					DueDate:    st.DueDate,
					Priority:   h.Priority,
					Overdue:    overdue,
					AtRisk:     risk,
					Calibrated: hasCal,
				})
			}
			continue
		}

		est := h.EstMinutes
		if est <= 0 {
			est = 30
		}
		spent := focusByTarget[StudyTargetKey{Kind: TargetKindHW, ID: h.ID}]
		rem := est - spent
		if hasCal && rem > 0 {
			rem = int(float64(rem)*calFactor + 0.5)
		}
		if rem < 15 {
			rem = 15
		}
		rem = min(rem, 180)
		overdue := h.DueDate != "" && h.DueDate < todayStr

		for rem > 0 {
			chunk := rem
			if rem > 75 {
				chunk = 60
			}
			work = append(work, PlannedBlock{
				Minutes:    chunk,
				Kind:       TargetKindHW,
				TargetID:   h.ID,
				Subject:    h.Subject,
				Title:      h.Task,
				DueDate:    h.DueDate,
				Priority:   h.Priority,
				Overdue:    overdue,
				AtRisk:     risk,
				Calibrated: hasCal,
			})
			rem -= chunk
		}
	}

	// 2. Upcoming unprepared Exams within horizon.
	for _, ex := range d.Exams {
		if ex.AcademicYear != year || ex.Prepared {
			continue
		}
		if ex.Date != "" && ex.Date > horizonEnd {
			continue
		}
		subjKey := strings.ToLower(strings.TrimSpace(ex.Subject))
		coveredSubjects[subjKey] = true
		est := 45
		if pRem := prepRemBySubj[subjKey]; pRem > 0 {
			est = min(180, max(45, pRem))
		}
		spent := focusByTarget[StudyTargetKey{Kind: TargetKindExam, ID: ex.ID}]
		rem := est - spent
		if rem < 20 {
			rem = 20
		}
		errCnt := mockErrBySubj[subjKey] + leechBySubj[subjKey]
		risk := atRisk[subjKey] || errCnt > 0
		overdue := ex.Date != "" && ex.Date < todayStr

		for rem > 0 {
			chunk := rem
			if rem > 75 {
				chunk = 60
			}
			work = append(work, PlannedBlock{
				Minutes:       chunk,
				Kind:          TargetKindExam,
				TargetID:      ex.ID,
				Subject:       ex.Subject,
				Title:         ex.Title,
				DueDate:       ex.Date,
				Priority:      true,
				Overdue:       overdue,
				AtRisk:        risk,
				ErrorPriority: errCnt > 0,
				ErrorCount:    errCnt,
			})
			rem -= chunk
		}
	}

	// 2b. ExamPrepTracks with recent mock errors or leeches (even without a linked Exam inside horizon).
	for _, trk := range d.ExamPrepTracks {
		if trk.AcademicYear != year {
			continue
		}
		subjKey := strings.ToLower(strings.TrimSpace(trk.Subject))
		if coveredTrackIDs[trk.ID] || coveredSubjects[subjKey] {
			continue
		}
		errCnt := mockErrByTrack[trk.ID] + leechByTrack[trk.ID] + leechBySubj[subjKey]
		if errCnt <= 0 {
			continue
		}
		coveredTrackIDs[trk.ID] = true
		dueDate := trk.ExamDate
		if dueDate == "" || dueDate > horizonEnd {
			dueDate = today.AddDate(0, 0, min(opts.Days-1, 3)).Format("2006-01-02")
		}
		overdue := trk.ExamDate != "" && trk.ExamDate < todayStr
		est := min(120, max(30, errCnt*20))
		title := trk.Title
		if d.Settings.Language == "ru" {
			title = fmt.Sprintf("%s (разбор ошибок: %d)", trk.Title, errCnt)
		} else {
			title = fmt.Sprintf("%s (error drill: %d)", trk.Title, errCnt)
		}
		work = append(work, PlannedBlock{
			Minutes:       min(60, est),
			Kind:          TargetKindExam,
			TargetID:      trk.ExamID,
			Subject:       trk.Subject,
			Title:         title,
			DueDate:       dueDate,
			Priority:      true,
			Overdue:       overdue,
			AtRisk:        true,
			ErrorPriority: true,
			ErrorCount:    errCnt,
		})
	}

	// 3. Grouped SM-2 / FSRS-6 Review block when cards are due (or leeches need attention).
	if dueCount := d.DueReviewCount(localNow); dueCount > 0 {
		algoLabel := "SM-2"
		if strings.EqualFold(d.Settings.ReviewAlgorithm, ReviewAlgoFSRS6) {
			algoLabel = "FSRS-6"
		}
		title := fmt.Sprintf("%s Review (%d cards)", algoLabel, dueCount)
		if d.Settings.Language == "ru" {
			title = fmt.Sprintf("Повторение %s (%d карт.)", algoLabel, dueCount)
		}
		if totalLeeches > 0 {
			if d.Settings.Language == "ru" {
				title = fmt.Sprintf("Повторение %s (%d карт., сложных: %d)", algoLabel, dueCount, totalLeeches)
			} else {
				title = fmt.Sprintf("%s Review (%d cards, %d hard)", algoLabel, dueCount, totalLeeches)
			}
		}
		work = append(work, PlannedBlock{
			Minutes:       min(35, max(15, dueCount*2+totalLeeches*2)),
			Kind:          TargetKindReview,
			TargetID:      0,
			Subject:       algoLabel,
			Title:         title,
			DueDate:       todayStr,
			Priority:      totalLeeches > 0,
			Overdue:       false,
			AtRisk:        totalLeeches > 0,
			ErrorPriority: totalLeeches > 0,
			ErrorCount:    totalLeeches,
		})
	}

	// 3b. Active Reading Pacer items get one daily reading block sized by ComputeReadingPace.
	for _, ri := range d.ReadingItems {
		if ri.AcademicYear != year || ri.Status != ReadingStatusActive || ri.CompletedUnits >= ri.TotalUnits {
			continue
		}
		pace := d.ComputeReadingPace(ri, localNow)
		mins := min(60, max(10, pace.MinutesPerDay))
		title := ri.Title
		if pace.UnitsPerDay > 0 {
			title = fmt.Sprintf("%s (~%.1f %s)", ri.Title, pace.UnitsPerDay, ri.UnitLabel)
		}
		subj := ri.Subject
		if subj == "" {
			subj = "Reading"
		}
		work = append(work, PlannedBlock{
			Minutes:  mins,
			Kind:     TargetKindReading,
			TargetID: ri.ID,
			Subject:  subj,
			Title:    title,
			DueDate:  pace.EffectiveDue,
			Priority: pace.Behind,
			Overdue:  pace.Behind,
		})
	}

	// Sort work pool: overdue first, then earliest due date, then error-priority, then risk/priority, then longer blocks.
	slices.SortStableFunc(work, func(a, b PlannedBlock) int {
		if a.Overdue != b.Overdue {
			if a.Overdue {
				return -1
			}
			return 1
		}
		aDue := a.DueDate
		if aDue == "" {
			aDue = "9999-12-31"
		}
		bDue := b.DueDate
		if bDue == "" {
			bDue = "9999-12-31"
		}
		if c := cmp.Compare(aDue, bDue); c != 0 {
			return c
		}
		if a.ErrorPriority != b.ErrorPriority {
			if a.ErrorPriority {
				return -1
			}
			return 1
		}
		if a.ErrorCount != b.ErrorCount {
			return cmp.Compare(b.ErrorCount, a.ErrorCount)
		}
		if a.AtRisk != b.AtRisk {
			if a.AtRisk {
				return -1
			}
			return 1
		}
		if a.Priority != b.Priority {
			if a.Priority {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.Minutes, a.Minutes)
	})

	// Pre-reserve PinnedTimeboxes so automatic blocks NEVER overlap user-pinned slots.
	type busyInterval struct{ start, end int }
	busyByDay := make([][]busyInterval, opts.Days)
	pinnedKeys := make(map[string]bool)
	totalPlanned := 0
	for i := range days {
		tbs := d.PinnedTimeboxesForDate(days[i].Date)
		for _, tb := range tbs {
			endMin := min(24*60, tb.StartMin+tb.DurationMin)
			busyByDay[i] = append(busyByDay[i], busyInterval{start: tb.StartMin, end: endMin})
			days[i].Blocks = append(days[i].Blocks, PlannedBlock{
				Date:      tb.Date,
				StartTime: formatClockMinutes(tb.StartMin),
				EndTime:   formatClockMinutes(endMin),
				Minutes:   tb.DurationMin,
				Kind:      tb.Kind,
				TargetID:  tb.RefID,
				Subject:   tb.Subject,
				Title:     tb.Title,
				Pinned:    true,
				PinnedID:  tb.ID,
			})
			days[i].PlannedMin += tb.DurationMin
			totalPlanned += tb.DurationMin
			if tb.RefID > 0 {
				pinnedKeys[fmt.Sprintf("%s:%d", tb.Kind, tb.RefID)] = true
			}
		}
		slices.SortFunc(busyByDay[i], func(a, b busyInterval) int {
			return cmp.Compare(a.start, b.start)
		})
	}

	// Skip unpinned duplicates of already-pinned items so they aren't double-scheduled.
	filteredWork := work[:0]
	for _, blk := range work {
		if blk.TargetID > 0 && pinnedKeys[fmt.Sprintf("%s:%d", blk.Kind, blk.TargetID)] {
			continue
		}
		filteredWork = append(filteredWork, blk)
	}
	work = filteredWork

	// Schedule greedily onto earliest non-overlapping free window on/before deadline.
	var unscheduled []PlannedBlock
	unschedMin := 0

	findStart := func(dayIdx, dur int) (int, bool) {
		slot := days[dayIdx]
		if slot.CapacityMin <= 0 || slot.PlannedMin+dur > slot.CapacityMin {
			return 0, false
		}
		cand := cursors[dayIdx]
		if len(slot.Blocks) > 0 {
			hasUnpinned := false
			for _, b := range slot.Blocks {
				if !b.Pinned {
					hasUnpinned = true
					break
				}
			}
			if hasUnpinned {
				cand += opts.BreakMin
			}
		}
		for {
			if cand+dur > endLimit {
				return 0, false
			}
			bumped := false
			for _, iv := range busyByDay[dayIdx] {
				if cand < iv.end && cand+dur > iv.start {
					cand = iv.end + opts.BreakMin
					bumped = true
					break
				}
			}
			if !bumped {
				return cand, true
			}
		}
	}

	placeBlock := func(dayIdx, start int, blk PlannedBlock) {
		blk.Date = days[dayIdx].Date
		blk.StartTime = formatClockMinutes(start)
		blk.EndTime = formatClockMinutes(start + blk.Minutes)
		cursors[dayIdx] = start + blk.Minutes
		busyByDay[dayIdx] = append(busyByDay[dayIdx], busyInterval{start: start, end: start + blk.Minutes})
		days[dayIdx].Blocks = append(days[dayIdx].Blocks, blk)
		days[dayIdx].PlannedMin += blk.Minutes
		totalPlanned += blk.Minutes
	}

	for _, blk := range work {
		placed := false
		// Pass 1: fit on or before deadline (or any day if overdue/no deadline).
		for i := range days {
			if !blk.Overdue && blk.DueDate != "" && days[i].Date > blk.DueDate {
				break
			}
			if start, ok := findStart(i, blk.Minutes); ok {
				placeBlock(i, start, blk)
				placed = true
				break
			}
		}
		// Pass 2: if due soon and earlier days are full, spill to earliest available day in the week.
		if !placed && blk.DueDate != "" {
			for i := range days {
				if start, ok := findStart(i, blk.Minutes); ok {
					placeBlock(i, start, blk)
					placed = true
					break
				}
			}
		}
		if !placed {
			unscheduled = append(unscheduled, blk)
			unschedMin += blk.Minutes
		}
	}

	for i := range days {
		slices.SortStableFunc(days[i].Blocks, func(a, b PlannedBlock) int {
			return cmp.Compare(a.StartTime, b.StartTime)
		})
	}

	overloadedDays := 0
	for i := range days {
		if days[i].CapacityMin > 0 {
			days[i].LoadPercent = min(200, (days[i].PlannedMin*100)/days[i].CapacityMin)
		} else if days[i].PlannedMin > 0 {
			days[i].LoadPercent = 100
		}
		if days[i].ExamsDue+days[i].HWDue >= 3 || (days[i].CapacityMin > 0 && days[i].PlannedMin > days[i].CapacityMin) {
			days[i].Overloaded = true
			overloadedDays++
		}
	}

	plan := WeekStudyPlan{
		StartDate:        days[0].Date,
		EndDate:          days[len(days)-1].Date,
		DailyBudgetMin:   budget,
		RespectRestDays:  opts.RespectRestDays,
		TotalCapacityMin: totalCap,
		TotalPlannedMin:  totalPlanned,
		TodayMinutesDone: study.TodayMinutes,
		OverloadedDays:   overloadedDays,
		UnscheduledCount: len(unscheduled),
		UnscheduledMin:   unschedMin,
		Days:             days,
		Unscheduled:      unscheduled,
		Options:          opts,
	}
	plan.Tips = buildWeekPlanTips(plan, d.Settings.Language == "ru")
	return plan
}

func buildWeekPlanTips(p WeekStudyPlan, ru bool) []string {
	var tips []string
	if p.UnscheduledCount > 0 {
		if ru {
			tips = append(tips, fmt.Sprintf("Не поместилось задач: %d (%d мин). Увеличьте дневной бюджет или отключите пропуск выходных.", p.UnscheduledCount, p.UnscheduledMin))
		} else {
			tips = append(tips, fmt.Sprintf("%d task block(s) (%dm) did not fit this week. Raise daily budget or include rest days.", p.UnscheduledCount, p.UnscheduledMin))
		}
	}
	if p.OverloadedDays > 0 {
		if ru {
			tips = append(tips, fmt.Sprintf("Перегруженных дней по дедлайнам: %d. Попробуйте перенести часть подготовки заранее.", p.OverloadedDays))
		} else {
			tips = append(tips, fmt.Sprintf("%d day(s) have heavy deadline clusters (3+ items). Start prep blocks earlier.", p.OverloadedDays))
		}
	}
	if len(tips) == 0 && p.TotalPlannedMin > 0 {
		if ru {
			tips = append(tips, "Отличный баланс: все задачи распределены по свободным окнам без перегрузки.")
		} else {
			tips = append(tips, "Balanced week: every active task fits inside your free post-class windows.")
		}
	}
	return tips
}
