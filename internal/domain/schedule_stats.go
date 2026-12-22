package domain

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

func (d *Diary) ScheduleGapsForDay(day, weekParity, minMinutes int) []ScheduleGap {
	if minMinutes <= 0 {
		minMinutes = DefaultScheduleGapMinMinutes
	}
	lessons := d.LessonsForDay(day, weekParity)
	if len(lessons) < 2 {
		return nil
	}

	type slot struct {
		lesson Lesson
		start  int
		end    int
		endStr string
	}
	slots := make([]slot, 0, len(lessons))
	for _, l := range lessons {
		st, okS := parseClockMinutes(l.StartTime)
		endStr := d.LessonEndTime(l.StartTime)
		en, okE := parseClockMinutes(endStr)
		if !okS || !okE || en <= st {
			continue
		}
		slots = append(slots, slot{lesson: l, start: st, end: en, endStr: endStr})
	}
	if len(slots) < 2 {
		return nil
	}

	var gaps []ScheduleGap
	curEnd := slots[0].end
	curEndStr := slots[0].endStr
	curSubj := slots[0].lesson.Subject
	for i := 1; i < len(slots); i++ {
		if slots[i].start > curEnd {
			diff := slots[i].start - curEnd
			if diff >= minMinutes {
				gaps = append(gaps, ScheduleGap{
					Day:           day,
					StartTime:     curEndStr,
					EndTime:       slots[i].lesson.StartTime,
					Minutes:       diff,
					BeforeSubject: curSubj,
					AfterSubject:  slots[i].lesson.Subject,
				})
			}
		}
		if slots[i].end > curEnd {
			curEnd = slots[i].end
			curEndStr = slots[i].endStr
			curSubj = slots[i].lesson.Subject
		}
	}
	return gaps
}

func (d *Diary) LiveLessonStatus(now time.Time) LiveLessonInfo {
	localNow := resolveNow(now)
	year := d.ActiveYear()

	if hol, isHol := d.IsHoliday(year, localNow); isHol {
		return LiveLessonInfo{State: LiveLessonNone, OnHoliday: true, HolidayName: hol.Name}
	}

	effLessons := d.EffectiveLessonsForDateInYear(year, localNow)
	if len(effLessons) == 0 {
		return LiveLessonInfo{State: LiveLessonNone}
	}

	type slot struct {
		lesson Lesson
		num    int
		start  int
		end    int
		endStr string
	}
	slots := make([]slot, 0, len(effLessons))
	for _, el := range effLessons {
		st, okS := parseClockMinutes(el.StartTime)
		endStr := d.LessonEndTimeForYear(year, el.StartTime)
		en, okE := parseClockMinutes(endStr)
		if !okS || !okE || en <= st {
			continue
		}
		slots = append(slots, slot{
			lesson: el.Lesson,
			num:    d.LessonBellNumberForYear(year, el.StartTime),
			start:  st,
			end:    en,
			endStr: endStr,
		})
	}
	if len(slots) == 0 {
		return LiveLessonInfo{State: LiveLessonNone}
	}

	nowMin := localNow.Hour()*60 + localNow.Minute()

	for i, s := range slots {
		if nowMin >= s.start && nowMin < s.end {
			cur := s.lesson
			info := LiveLessonInfo{
				State:               LiveLessonInClass,
				CurrentLesson:       &cur,
				CurrentLessonNumber: s.num,
				CurrentEndTime:      s.endStr,
				MinutesLeft:         s.end - nowMin,
			}
			for j := i + 1; j < len(slots); j++ {
				if slots[j].start >= s.end {
					nxt := slots[j].lesson
					info.NextLesson = &nxt
					info.NextLessonNumber = slots[j].num
					info.NextEndTime = slots[j].endStr
					info.NextStartsIn = slots[j].start - nowMin
					break
				}
			}
			return info
		}
	}

	if nowMin < slots[0].start {
		diff := slots[0].start - nowMin
		if diff <= 60 {
			nxt := slots[0].lesson
			return LiveLessonInfo{
				State:            LiveLessonUpcoming,
				NextLesson:       &nxt,
				NextLessonNumber: slots[0].num,
				NextEndTime:      slots[0].endStr,
				MinutesLeft:      diff,
				NextStartsIn:     diff,
			}
		}
		return LiveLessonInfo{State: LiveLessonNone}
	}

	maxEnd := slots[0].end
	for i := 1; i < len(slots); i++ {
		if nowMin >= maxEnd && nowMin < slots[i].start {
			nxt := slots[i].lesson
			diff := slots[i].start - nowMin
			return LiveLessonInfo{
				State:            LiveLessonBreak,
				NextLesson:       &nxt,
				NextLessonNumber: slots[i].num,
				NextEndTime:      slots[i].endStr,
				MinutesLeft:      diff,
				NextStartsIn:     diff,
			}
		}
		if slots[i].end > maxEnd {
			maxEnd = slots[i].end
		}
	}

	return LiveLessonInfo{State: LiveLessonNone}
}

func (d *Diary) ScheduleConflicts() []ScheduleConflict {
	year := d.ActiveYear()
	var conflicts []ScheduleConflict
	for day := range WeekdayCount {
		lessons := d.LessonsForDayInYear(year, day, WeekAll)
		for i := 0; i < len(lessons); i++ {
			for j := i + 1; j < len(lessons); j++ {
				a, b := lessons[i], lessons[j]
				if a.StartTime != b.StartTime {
					continue
				}
				pa := NormalizeWeekParity(a.WeekParity)
				pb := NormalizeWeekParity(b.WeekParity)
				if pa == WeekAll || pb == WeekAll || pa == pb {
					conflicts = append(conflicts, ScheduleConflict{
						Day:       day,
						StartTime: a.StartTime,
						LessonA:   a,
						LessonB:   b,
					})
				}
			}
		}
	}
	return conflicts
}

func (d *Diary) OverloadedDays(now time.Time) []DayLoad {
	now = resolveNow(now)
	year := d.ActiveYear()
	byDate := make(map[string]*DayLoad)
	addDate := func(dateStr string) *DayLoad {
		dl, ok := byDate[dateStr]
		if !ok {
			dl = &DayLoad{Date: dateStr}
			byDate[dateStr] = dl
		}
		return dl
	}

	for _, ex := range d.Exams {
		if ex.AcademicYear != year {
			continue
		}
		days, ok := DaysUntilDue(ex.Date, now)
		if !ok || days < 0 {
			continue
		}
		dl := addDate(ex.Date)
		dl.Exams++
		dl.Total++
	}
	for _, h := range d.Homeworks {
		if h.AcademicYear != year || h.Done {
			continue
		}
		days, ok := DaysUntilDue(h.DueDate, now)
		if !ok || days < 0 {
			continue
		}
		dl := addDate(h.DueDate)
		dl.Homeworks++
		dl.Total++
	}

	out := make([]DayLoad, 0)
	for _, dl := range byDate {
		if dl.Exams >= 2 || dl.Total >= 3 {
			out = append(out, *dl)
		}
	}
	slices.SortFunc(out, func(a, b DayLoad) int {
		return cmp.Compare(a.Date, b.Date)
	})
	return out
}

func (d *Diary) AttendanceAnalytics(period int) AttendanceSummary {
	return d.AttendanceAnalyticsWithThreshold(period, AttendanceUnexcusedWarnThreshold)
}

func (d *Diary) AttendanceAnalyticsWithThreshold(period, warnThreshold int) AttendanceSummary {
	if warnThreshold <= 0 {
		warnThreshold = AttendanceUnexcusedWarnThreshold
	}
	year := d.ActiveYear()
	summary := AttendanceSummary{}
	bySubj := make(map[string]*SubjectAttendanceStat)

	for _, a := range d.Attendance {
		if a.AcademicYear != year {
			continue
		}
		if period > 0 && a.Period != period {
			continue
		}
		lessons := max(1, a.Lessons)
		summary.TotalRecords++
		st, ok := bySubj[a.Subject]
		if !ok {
			st = &SubjectAttendanceStat{Subject: a.Subject}
			bySubj[a.Subject] = st
		}

		switch NormalizeAttendanceKind(a.Kind) {
		case AttendExcused:
			summary.ExcusedLessons += lessons
			summary.TotalLessons += lessons
			st.ExcusedLessons += lessons
			st.TotalLessons += lessons
		case AttendSick:
			summary.SickLessons += lessons
			summary.TotalLessons += lessons
			st.SickLessons += lessons
			st.TotalLessons += lessons
		case AttendLate:
			summary.LateCount += lessons
			st.LateCount += lessons
		default:
			summary.AbsentLessons += lessons
			summary.TotalLessons += lessons
			st.AbsentLessons += lessons
			st.TotalLessons += lessons
		}
	}

	if len(bySubj) > 0 {
		summary.BySubject = make([]SubjectAttendanceStat, 0, len(bySubj))
		for _, st := range bySubj {
			if st.AbsentLessons >= warnThreshold {
				st.Warning = true
				summary.WarningSubjects++
			}
			summary.BySubject = append(summary.BySubject, *st)
		}
		slices.SortFunc(summary.BySubject, func(a, b SubjectAttendanceStat) int {
			if c := cmp.Compare(b.AbsentLessons, a.AbsentLessons); c != 0 {
				return c
			}
			if c := cmp.Compare(b.TotalLessons, a.TotalLessons); c != 0 {
				return c
			}
			return cmp.Compare(a.Subject, b.Subject)
		})
	}
	return summary
}

func (d *Diary) MonthCalendar(year int, month time.Month, now time.Time) MonthCalendarData {
	localNow := resolveNow(now)
	loc := resolveLocation(localNow)
	activeYear := d.ActiveYear()
	todayKey := localNow.Format("2006-01-02")

	firstDay := time.Date(year, month, 1, 0, 0, 0, 0, loc)
	lastDay := firstDay.AddDate(0, 1, -1)
	gridStart := mondayOfWeek(firstDay)
	gridEndMon := mondayOfWeek(lastDay)

	gridStartUTC := time.Date(gridStart.Year(), gridStart.Month(), gridStart.Day(), 0, 0, 0, 0, time.UTC)
	gridEndUTC := time.Date(gridEndMon.Year(), gridEndMon.Month(), gridEndMon.Day(), 0, 0, 0, 0, time.UTC)
	totalWeeks := int(gridEndUTC.Sub(gridStartUTC).Hours()/(24*7)) + 1

	examsByDate := make(map[string][]Exam)
	for _, ex := range d.Exams {
		if ex.AcademicYear == activeYear {
			examsByDate[ex.Date] = append(examsByDate[ex.Date], ex)
		}
	}
	hwsByDate := make(map[string][]Homework)
	for _, h := range d.Homeworks {
		if h.AcademicYear == activeYear {
			hwsByDate[h.DueDate] = append(hwsByDate[h.DueDate], h)
		}
	}
	remarksByDate := make(map[string][]Remark)
	for _, r := range d.Remarks {
		if r.AcademicYear == activeYear {
			key := r.Date.In(loc).Format("2006-01-02")
			remarksByDate[key] = append(remarksByDate[key], r)
		}
	}
	attByDate := make(map[string][]Attendance)
	for _, a := range d.Attendance {
		if a.AcademicYear == activeYear {
			key := a.Date.In(loc).Format("2006-01-02")
			attByDate[key] = append(attByDate[key], a)
		}
	}
	ovByDate := make(map[string][]ScheduleOverride)
	for _, ov := range d.ScheduleOverrides {
		if ov.AcademicYear == activeYear {
			ovByDate[ov.Date] = append(ovByDate[ov.Date], ov)
		}
	}
	studyByDate := make(map[string]int)
	for _, s := range d.StudySessions {
		if s.AcademicYear == activeYear && s.Minutes > 0 {
			key := s.CompletedAt.In(loc).Format("2006-01-02")
			studyByDate[key] += s.Minutes
		}
	}

	cal := MonthCalendarData{
		Year:  year,
		Month: month,
		Weeks: make([][7]CalendarDay, totalWeeks),
	}

	for w := range totalWeeks {
		for dayIdx := range 7 {
			cur := gridStart.AddDate(0, 0, w*7+dayIdx)
			key := cur.Format("2006-01-02")
			inMonth := cur.Month() == month && cur.Year() == year

			exs := examsByDate[key]
			hws := hwsByDate[key]
			activeHW := 0
			for _, h := range hws {
				if !h.Done {
					activeHW++
				}
			}
			overloaded := len(exs) >= 2 || len(exs)+activeHW >= 3
			holName := ""
			if hol, isHol := d.IsHolidayDate(activeYear, key); isHol {
				holName = hol.Name
			}

			if inMonth {
				cal.TotalExams += len(exs)
				cal.TotalHW += activeHW
				if overloaded {
					cal.OverloadedCount++
				}
			}

			cal.Weeks[w][dayIdx] = CalendarDay{
				Date:         key,
				Day:          cur.Day(),
				InMonth:      inMonth,
				IsToday:      key == todayKey,
				HolidayName:  holName,
				Exams:        exs,
				Homeworks:    hws,
				Remarks:      remarksByDate[key],
				Attendance:   attByDate[key],
				Overrides:    ovByDate[key],
				StudyMinutes: studyByDate[key],
				Overloaded:   overloaded,
			}
		}
	}
	return cal
}

func StudyHeatmapLevel(minutes int) int {
	switch {
	case minutes <= 0:
		return 0
	case minutes < 25:
		return 1
	case minutes < 60:
		return 2
	case minutes < 120:
		return 3
	default:
		return 4
	}
}

func (d *Diary) StudyHeatmap(now time.Time, weeks int, subject string) StudyHeatmap {
	if weeks <= 0 {
		weeks = 12
	}
	year := d.ActiveYear()
	filterSubj := strings.TrimSpace(subject)

	localNow := resolveNow(now)
	loc := resolveLocation(localNow)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	endMonday := mondayOfWeek(today)
	startMonday := endMonday.AddDate(0, 0, -(weeks-1)*7)

	dailyMinutes := make(map[string]int)
	for _, s := range d.StudySessions {
		if s.AcademicYear != year || s.Minutes <= 0 {
			continue
		}
		if filterSubj != "" && !strings.EqualFold(s.Subject, filterSubj) {
			continue
		}
		t := s.CompletedAt.In(loc)
		if t.Before(startMonday) {
			continue
		}
		key := t.Format("2006-01-02")
		dailyMinutes[key] += s.Minutes
	}

	hm := StudyHeatmap{
		Weeks:      weeks,
		WeekStarts: make([]time.Time, weeks),
		Columns:    make([][7]HeatmapCell, weeks),
	}

	for w := range weeks {
		colMonday := startMonday.AddDate(0, 0, w*7)
		hm.WeekStarts[w] = colMonday
		for day := range 7 {
			cellDate := colMonday.AddDate(0, 0, day)
			key := cellDate.Format("2006-01-02")
			future := cellDate.After(today)
			mins := 0
			if !future {
				mins = dailyMinutes[key]
				if mins > 0 {
					hm.ActiveDays++
					hm.TotalMinutes += mins
					if mins > hm.MaxMinutes {
						hm.MaxMinutes = mins
					}
				}
			}
			hm.Columns[w][day] = HeatmapCell{
				Date:    key,
				Minutes: mins,
				Level:   StudyHeatmapLevel(mins),
				Future:  future,
			}
		}
	}

	return hm
}

func (d *Diary) StudyAnalytics(now time.Time) StudySummary {
	type targetKey struct {
		kind string
		id   int
	}
	year := d.ActiveYear()
	localNow := resolveNow(now)
	loc := resolveLocation(localNow)
	todayKey := localNow.Format("2006-01-02")
	endOfToday := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 23, 59, 59, 999999999, loc)
	weekStart := mondayOfWeek(localNow)

	summary := StudySummary{}
	bySubj := make(map[string]*StudyStat)
	byTarget := make(map[targetKey]*LinkedStudyStat)
	activeDays := make(map[string]struct{})

	for _, s := range d.StudySessions {
		if s.AcademicYear != year || s.Minutes <= 0 {
			continue
		}
		t := s.CompletedAt.In(loc)
		if t.After(endOfToday) {
			continue
		}
		dayKey := t.Format("2006-01-02")
		activeDays[dayKey] = struct{}{}

		summary.TotalMinutes += s.Minutes
		summary.TotalCount++
		if dayKey == todayKey {
			summary.TodayMinutes += s.Minutes
		}
		if !t.Before(weekStart) {
			summary.WeekMinutes += s.Minutes
		}

		subj := strings.TrimSpace(s.Subject)
		st, ok := bySubj[subj]
		if !ok {
			bySubj[subj] = &StudyStat{Subject: subj, Sessions: 1, Minutes: s.Minutes}
		} else {
			st.Sessions++
			st.Minutes += s.Minutes
		}

		if s.TargetKind != "" && s.TargetID > 0 {
			tk := targetKey{kind: s.TargetKind, id: s.TargetID}
			lt, ok := byTarget[tk]
			if !ok {
				byTarget[tk] = &LinkedStudyStat{
					TargetKind:  s.TargetKind,
					TargetID:    s.TargetID,
					Subject:     subj,
					TargetTitle: s.TargetTitle,
					Sessions:    1,
					Minutes:     s.Minutes,
				}
			} else {
				lt.Sessions++
				lt.Minutes += s.Minutes
				if lt.TargetTitle == "" && s.TargetTitle != "" {
					lt.TargetTitle = s.TargetTitle
				}
			}
		}
	}

	cursor := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	if _, ok := activeDays[cursor.Format("2006-01-02")]; !ok {
		cursor = cursor.AddDate(0, 0, -1)
	}
	for steps := 0; steps < 366; steps++ {
		key := cursor.Format("2006-01-02")
		if _, ok := activeDays[key]; ok {
			summary.StreakDays++
			cursor = cursor.AddDate(0, 0, -1)
			continue
		}
		if _, isHol := d.IsHolidayDate(year, key); isHol || d.IsRestDay(cursor) {
			cursor = cursor.AddDate(0, 0, -1)
			continue
		}
		break
	}

	summary.BySubject = make([]StudyStat, 0, len(bySubj))
	for _, st := range bySubj {
		summary.BySubject = append(summary.BySubject, *st)
	}
	slices.SortFunc(summary.BySubject, func(a, b StudyStat) int {
		if c := cmp.Compare(b.Minutes, a.Minutes); c != 0 {
			return c
		}
		return cmp.Compare(a.Subject, b.Subject)
	})

	if len(byTarget) > 0 {
		summary.ByTarget = make([]LinkedStudyStat, 0, len(byTarget))
		for _, lt := range byTarget {
			summary.ByTarget = append(summary.ByTarget, *lt)
		}
		slices.SortFunc(summary.ByTarget, func(a, b LinkedStudyStat) int {
			if c := cmp.Compare(b.Minutes, a.Minutes); c != 0 {
				return c
			}
			return cmp.Compare(a.TargetTitle, b.TargetTitle)
		})
	}
	return summary
}

// ComputeFocusGoalProgress calculates daily/weekly goal percentages, remaining minutes, and current/best study streaks.
func (d *Diary) ComputeFocusGoalProgress(now time.Time, dailyGoalMin, weeklyGoalMin int) FocusGoalProgress {
	localNow := resolveNow(now)
	loc := resolveLocation(localNow)
	year := d.ActiveYear()
	endOfToday := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 23, 59, 59, 999999999, loc)
	st := d.StudyAnalytics(localNow)

	activeDays := make(map[string]struct{})
	for _, s := range d.StudySessions {
		if s.AcademicYear != year || s.Minutes <= 0 {
			continue
		}
		t := s.CompletedAt.In(loc)
		if t.After(endOfToday) {
			continue
		}
		activeDays[t.Format("2006-01-02")] = struct{}{}
	}
	dayKeys := make([]string, 0, len(activeDays))
	for k := range activeDays {
		dayKeys = append(dayKeys, k)
	}
	slices.Sort(dayKeys)

	bestStreak := 0
	run := 0
	var prevDay time.Time
	for _, k := range dayKeys {
		curDay, err := time.ParseInLocation("2006-01-02", k, loc)
		if err != nil {
			continue
		}
		if prevDay.IsZero() {
			run = 1
		} else if prevDay.AddDate(0, 0, 1).Format("2006-01-02") == k {
			run++
		} else {
			// Treat contiguous holidays/rest days between two active days as non-breaking.
			bridged := true
			for step := prevDay.AddDate(0, 0, 1); step.Before(curDay); step = step.AddDate(0, 0, 1) {
				sk := step.Format("2006-01-02")
				if _, isHol := d.IsHolidayDate(year, sk); !isHol && !d.IsRestDay(step) {
					bridged = false
					break
				}
			}
			if bridged {
				run++
			} else {
				run = 1
			}
		}
		if run > bestStreak {
			bestStreak = run
		}
		prevDay = curDay
	}
	if st.StreakDays > bestStreak {
		bestStreak = st.StreakDays
	}

	p := FocusGoalProgress{
		TodayMinutes:   st.TodayMinutes,
		DailyGoalMin:   max(0, dailyGoalMin),
		WeekMinutes:    st.WeekMinutes,
		WeeklyGoalMin:  max(0, weeklyGoalMin),
		StreakDays:     st.StreakDays,
		BestStreakDays: bestStreak,
	}
	if p.DailyGoalMin > 0 {
		p.DailyPercent = min(100, (p.TodayMinutes*100)/p.DailyGoalMin)
		p.DailyRemaining = max(0, p.DailyGoalMin-p.TodayMinutes)
		p.DailyMet = p.TodayMinutes >= p.DailyGoalMin
	}
	if p.WeeklyGoalMin > 0 {
		p.WeeklyPercent = min(100, (p.WeekMinutes*100)/p.WeeklyGoalMin)
		p.WeekRemaining = max(0, p.WeeklyGoalMin-p.WeekMinutes)
		p.WeeklyMet = p.WeekMinutes >= p.WeeklyGoalMin
	}
	return p
}

func (d *Diary) SmartQueue(period int, includeDrafts bool, now time.Time) []ActionItem {
	stats := d.SubjectStats(period, "", includeDrafts, now)
	return d.smartQueueWithStats(stats, d.EffectiveYearConfig(period), now)
}

func (d *Diary) smartQueueWithStats(statsList []SubjectStat, yc YearConfig, now time.Time) []ActionItem {
	now = resolveNow(now)
	year := d.ActiveYear()
	spec := yc.ScaleSpec()

	statsBySubj := make(map[string]SubjectStat, len(statsList))
	for _, st := range statsList {
		statsBySubj[st.Subject] = st
	}
	focusByTarget := d.StudyMinutesByTarget()

	scoreAcademicPressure := func(subject string) (int, []string) {
		st, ok := statsBySubj[subject]
		if !ok {
			return 0, nil
		}
		pts := 0
		var reasons []string
		if st.Tier <= 1 {
			pts += 30
			reasons = append(reasons, "risk")
		}
		if st.PersonalGoal100 >= spec.MinGoal100 && !st.GoalMet {
			pts += 25
			reasons = append(reasons, "goal")
		} else if st.Tier == 2 && len(st.Targets) > 2 && st.Targets[2].NeedTop > 0 && st.Targets[2].NeedTop <= 2 {
			pts += 15
			reasons = append(reasons, "near_top")
		}
		if st.HasDrift && st.Drift30d <= -spec.DriftThreshold {
			pts += 15
			reasons = append(reasons, "drift")
		}
		return pts, reasons
	}

	scoreDeadline := func(days int, hasDate bool) (int, string) {
		if !hasDate {
			return 10, ""
		}
		switch {
		case days < 0:
			return 100 + min(30, (-days)*5), "overdue"
		case days == 0:
			return 85, "due_today"
		case days == 1:
			return 65, "due_soon"
		case days <= 3:
			return 45, "due_soon"
		case days <= 7:
			return 25, ""
		default:
			return 10, ""
		}
	}

	items := make([]ActionItem, 0, len(d.Homeworks)+len(d.Exams))

	for _, h := range d.Homeworks {
		if h.AcademicYear != year || h.Done {
			continue
		}
		days, ok := DaysUntilDue(h.DueDate, now)
		score, dlReason := scoreDeadline(days, ok)
		reasons := make([]string, 0, 4)
		if dlReason != "" {
			reasons = append(reasons, dlReason)
		}
		if h.Priority {
			score += 30
			reasons = append(reasons, "priority")
		}
		acPts, acReasons := scoreAcademicPressure(h.Subject)
		score += acPts
		reasons = append(reasons, acReasons...)

		items = append(items, ActionItem{
			Kind:         TargetKindHW,
			ID:           h.ID,
			Subject:      h.Subject,
			Title:        h.Task,
			DueDate:      h.DueDate,
			DaysLeft:     days,
			HasDate:      ok,
			Priority:     h.Priority,
			EstMinutes:   h.EstMinutes,
			Score:        score,
			Reasons:      reasons,
			FocusMinutes: focusByTarget[StudyTargetKey{Kind: TargetKindHW, ID: h.ID}],
		})
	}

	for _, ex := range d.Exams {
		if ex.AcademicYear != year || ex.Prepared {
			continue
		}
		days, ok := DaysUntilDue(ex.Date, now)
		if ok && days < 0 {
			continue
		}
		score, dlReason := scoreDeadline(days, ok)
		score += 20
		reasons := make([]string, 0, 5)
		if dlReason != "" {
			reasons = append(reasons, dlReason)
		}
		reasons = append(reasons, "exam")
		acPts, acReasons := scoreAcademicPressure(ex.Subject)
		score += acPts
		reasons = append(reasons, acReasons...)

		items = append(items, ActionItem{
			Kind:         TargetKindExam,
			ID:           ex.ID,
			Subject:      ex.Subject,
			Title:        ex.Title,
			DueDate:      ex.Date,
			DaysLeft:     days,
			HasDate:      ok,
			EstMinutes:   45,
			Score:        score,
			Reasons:      reasons,
			FocusMinutes: focusByTarget[StudyTargetKey{Kind: TargetKindExam, ID: ex.ID}],
		})
	}

	slices.SortStableFunc(items, func(a, b ActionItem) int {
		if c := cmp.Compare(b.Score, a.Score); c != 0 {
			return c
		}
		if c := cmp.Compare(a.DueDate, b.DueDate); c != 0 {
			return c
		}
		if a.Kind != b.Kind {
			if a.Kind == TargetKindExam {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return items
}

func (d *Diary) Dashboard(period int, now time.Time, includeDrafts bool) DashboardSummary {
	return d.DashboardWithWarnThreshold(period, now, includeDrafts, AttendanceUnexcusedWarnThreshold)
}

func (d *Diary) DashboardWithWarnThreshold(period int, now time.Time, includeDrafts bool, attWarnThreshold int) DashboardSummary {
	now = resolveNow(now)
	year := d.ActiveYear()
	yc := d.EffectiveYearConfig(period)
	spec := yc.ScaleSpec()
	isOp := d.IsOperationalYear()

	_, periodFrozen := d.GetPeriodSnapshotForYear(year, period)
	if period <= 0 {
		periodFrozen = false
	}

	dayIdx := int(now.Weekday()) - 1
	if dayIdx < 0 || dayIdx >= WeekdayCount {
		dayIdx = -1
	}
	weekParity := CurrentWeekParity(now)

	wSum, wTotal := d.OverallWeightedTotals(period, includeDrafts)
	avg := 0.0
	tier := 0
	if wTotal > 0 {
		avg = float64(wSum) / (float64(wTotal) * 100.0)
		tier = ScaleTierFromWeighted(wSum, wTotal, yc)
	}

	stats := d.SubjectStats(period, "", includeDrafts, now)
	creditGPA := CreditWeightedGPA(stats, yc)
	study := d.StudyAnalytics(now)

	summary := DashboardSummary{
		Now:           now,
		IsArchiveYear: !isOp,
		PeriodFrozen:  periodFrozen,
		DayIndex:      dayIdx,
		WeekParity:    weekParity,
		OverallAvg:    avg,
		OverallTier:   tier,
		CreditGPA:     creditGPA,
		ActiveRemarks: d.ActiveRemarkCount(period),
		DueReviews:    d.DueReviewCount(now),
		Buckets:       d.GradeBuckets(period, includeDrafts),
		Attendance:    d.AttendanceAnalyticsWithThreshold(period, attWarnThreshold),
		Study:         study,
	}

	if isOp {
		summary.LiveLesson = d.LiveLessonStatus(now)
		summary.SmartQueue = d.smartQueueWithStats(stats, yc, now)
		summary.UpcomingExams = d.FilterExams("", true, now)
		summary.Conflicts = d.ScheduleConflicts()
		summary.Overloads = d.OverloadedDays(now)
		summary.TodayLessons = d.EffectiveLessonsForDateInYear(year, now)
		for _, h := range d.FilterHomeworks("", false) {
			if h.Done {
				continue
			}
			summary.ActiveHW++
			days, ok := DaysUntilDue(h.DueDate, now)
			if ok && days < 0 {
				summary.OverdueHW++
			}
		}
		summary.Workload = d.AnalyzeWorkload(period, includeDrafts, now)
	}

	if periodFrozen {
		for _, st := range stats {
			summary.TotalGrades += st.Count
		}
	} else {
		for _, g := range d.Grades {
			if g.AcademicYear != year || (g.Draft && !includeDrafts) {
				continue
			}
			if period == 0 || g.Period == period {
				summary.TotalGrades++
			}
		}
	}

	for _, st := range stats {
		if (st.HasDrift && st.Drift30d <= -spec.DriftThreshold) || len(st.Anomalies) > 0 {
			summary.DriftAlerts = append(summary.DriftAlerts, st)
		}
		if st.Tier <= 1 {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
			continue
		}
		if st.PersonalGoal100 >= spec.MinGoal100 && !st.GoalMet {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
			continue
		}
		if st.Tier == 2 && len(st.Targets) > 2 && st.Targets[2].NeedTop > 0 && st.Targets[2].NeedTop <= 2 {
			summary.RiskSubjects = append(summary.RiskSubjects, st)
		}
	}
	return summary
}
