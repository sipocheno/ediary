package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"ediary/internal/domain"
)

type quickCmdKind int

const (
	quickCmdNone quickCmdKind = iota
	quickCmdGrade
	quickCmdHW
	quickCmdRemark
	quickCmdAttendance
	quickCmdStudy
	quickCmdExam
	quickCmdLesson
)

// parsedQuickCmd holds a validated one-line quick-entry command typed into the Command Palette.
type parsedQuickCmd struct {
	kind       quickCmdKind
	subject    string
	value      int
	weight     float64
	category   string
	draft      bool
	priority   bool
	recurrence string
	dueDate    string
	examKind   string
	room       string
	day        int
	startTime  string
	weekParity int
	attKind    string
	lessons    int
	minutes    int
	text       string
	preview    string
}

func splitQuickArgs(input string) []string {
	var args []string
	var cur strings.Builder
	var quote rune
	inToken := false

	for _, r := range input {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			inToken = true
		case r == ' ' || r == '\t':
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
		default:
			cur.WriteRune(r)
			inToken = true
		}
	}
	if inToken {
		args = append(args, cur.String())
	}
	return args
}

func (m Model) resolveSubjectCasing(raw string) string {
	raw = strings.TrimSpace(raw)
	for _, s := range m.diary.UniqueSubjects() {
		if strings.EqualFold(s, raw) {
			return s
		}
	}
	return raw
}

func parseRelativeDueToken(tok string, now time.Time) (string, bool) {
	localNow := now.In(time.Local)
	low := strings.ToLower(strings.TrimSpace(tok))
	switch low {
	case "today", "сегодня":
		return localNow.Format("2006-01-02"), true
	case "tomorrow", "tmrw", "завтра":
		return localNow.AddDate(0, 0, 1).Format("2006-01-02"), true
	}
	if strings.HasPrefix(low, "+") && (strings.HasSuffix(low, "d") || strings.HasSuffix(low, "д")) {
		numStr := strings.TrimSuffix(strings.TrimSuffix(low[1:], "d"), "д")
		if days, err := strconv.Atoi(numStr); err == nil && days >= 0 && days <= 365 {
			return localNow.AddDate(0, 0, days).Format("2006-01-02"), true
		}
	}
	if _, err := time.Parse("2006-01-02", low); err == nil {
		return low, true
	}
	return "", false
}

func parseWeekdayToken(tok string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(tok)) {
	case "1", "mon", "monday", "пн", "понедельник":
		return 0, true
	case "2", "tue", "tues", "tuesday", "вт", "вторник":
		return 1, true
	case "3", "wed", "wednesday", "ср", "среда":
		return 2, true
	case "4", "thu", "thur", "thursday", "чт", "четверг":
		return 3, true
	case "5", "fri", "friday", "пт", "пятница":
		return 4, true
	case "6", "sat", "saturday", "сб", "суббота":
		return 5, true
	default:
		return 0, false
	}
}

func (m Model) parseQuickCommandDetailed(raw string, now time.Time) (parsedQuickCmd, string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return parsedQuickCmd{}, "", false
	}
	tokens := splitQuickArgs(trimmed)
	if len(tokens) == 0 {
		return parsedQuickCmd{}, "", false
	}

	verb := strings.ToLower(strings.TrimPrefix(tokens[0], ":"))
	hasSpace := strings.ContainsAny(trimmed, " \t")
	scale := m.diary.ActiveYearConfig().GradingScale

	switch verb {
	case "add", "grade", "оценка":
		if !hasSpace && len(tokens) == 1 {
			return parsedQuickCmd{}, "", false
		}
		if len(tokens) < 3 {
			return parsedQuickCmd{}, m.tr.Palette.HintGrade, false
		}
		subj := m.resolveSubjectCasing(tokens[1])
		if subj == "" {
			return parsedQuickCmd{}, m.tr.Palette.HintGrade, false
		}
		if tokens[2] == "!" {
			if len(tokens) < 4 {
				return parsedQuickCmd{}, m.tr.Palette.HintRem, false
			}
			text := strings.TrimSpace(strings.Join(tokens[3:], " "))
			if text == "" {
				return parsedQuickCmd{}, m.tr.Palette.HintRem, false
			}
			return parsedQuickCmd{
				kind:    quickCmdRemark,
				subject: subj,
				text:    text,
				preview: fmt.Sprintf("[!] %s — %s", subj, text),
			}, "", true
		}

		val, okVal := domain.ParseGradeValue(tokens[2], scale)
		if !okVal {
			errMsg := fmt.Sprintf(m.tr.Errors.GradeRangeFmt, domain.FormatScaleRange(scale))
			return parsedQuickCmd{}, errMsg + " • " + m.tr.Palette.HintGrade, false
		}

		weight := 1.0
		explicitWeight := false
		category := domain.GradeCatNone
		draft := false
		var commentParts []string

		for _, tok := range tokens[3:] {
			if len(commentParts) == 0 {
				low := strings.ToLower(tok)
				if !explicitWeight && (strings.HasPrefix(low, "x") || strings.HasPrefix(low, "×")) {
					wStr := strings.ReplaceAll(strings.TrimLeft(low, "x×"), ",", ".")
					if w, errW := strconv.ParseFloat(wStr, 64); errW == nil && w >= domain.MinWeight && w <= domain.MaxWeight {
						weight = domain.NormalizeWeight(w)
						explicitWeight = true
						continue
					}
				}
				if category == domain.GradeCatNone && strings.HasPrefix(low, "@") && len(low) > 1 {
					if cat := domain.NormalizeGradeCategory(low[1:]); cat != domain.GradeCatNone {
						category = cat
						continue
					}
				}
				if !draft && (low == "draft" || low == "~" || low == "черновик") {
					draft = true
					continue
				}
			}
			commentParts = append(commentParts, tok)
		}

		if !explicitWeight && category != domain.GradeCatNone {
			if defW := m.defaultWeightForCategory(category); defW > 0 {
				weight = defW
			}
		}

		comment := strings.Join(commentParts, " ")
		preview := fmt.Sprintf("+ %s: %s (×%s)", subj, domain.FormatGradeValue(val, scale), domain.FormatWeight(weight))
		if category != domain.GradeCatNone {
			preview += " [" + m.tr.FormatGradeCategoryShort(category) + "]"
		}
		if draft {
			preview += " [~]"
		}
		if comment != "" {
			preview += " — " + comment
		}

		return parsedQuickCmd{
			kind:     quickCmdGrade,
			subject:  subj,
			value:    val,
			weight:   weight,
			category: category,
			draft:    draft,
			text:     comment,
			preview:  preview,
		}, "", true

	case "hw", "дз":
		if !hasSpace && len(tokens) == 1 {
			return parsedQuickCmd{}, "", false
		}
		if len(tokens) < 3 {
			return parsedQuickCmd{}, m.tr.Palette.HintHW, false
		}
		subj := m.resolveSubjectCasing(tokens[1])
		if subj == "" {
			return parsedQuickCmd{}, m.tr.Palette.HintHW, false
		}
		dueDate := now.In(time.Local).AddDate(0, 0, 1).Format("2006-01-02")
		dueExplicit := false
		priority := false
		recurrence := domain.RecurrenceNone
		var taskParts []string

		for _, tok := range tokens[2:] {
			if len(taskParts) == 0 {
				if !priority && tok == "!" {
					priority = true
					continue
				}
				if recurrence == domain.RecurrenceNone && strings.HasPrefix(tok, "@") && len(tok) > 1 {
					if rec := domain.NormalizeRecurrence(tok[1:]); rec != domain.RecurrenceNone {
						recurrence = rec
						continue
					}
				}
				if !dueExplicit {
					if parsedDate, ok := parseRelativeDueToken(tok, now); ok {
						dueDate = parsedDate
						dueExplicit = true
						continue
					}
				}
			}
			taskParts = append(taskParts, tok)
		}
		task := strings.TrimSpace(strings.Join(taskParts, " "))
		if task == "" {
			return parsedQuickCmd{}, m.tr.Palette.HintHW, false
		}

		var badges strings.Builder
		if priority {
			badges.WriteString(" [!]")
		}
		if recurrence != domain.RecurrenceNone {
			badges.WriteString(" [")
			badges.WriteString(m.tr.RecurrenceShort(recurrence))
			badges.WriteByte(']')
		}
		return parsedQuickCmd{
			kind:       quickCmdHW,
			subject:    subj,
			dueDate:    dueDate,
			priority:   priority,
			recurrence: recurrence,
			text:       task,
			preview:    fmt.Sprintf("+ %s %s%s (%s): %s", m.tr.Dash.QueueTagHW, subj, badges.String(), dueDate, task),
		}, "", true

	case "exam", "экз", "экзамен":
		if !hasSpace && len(tokens) == 1 {
			return parsedQuickCmd{}, "", false
		}
		if len(tokens) < 3 {
			return parsedQuickCmd{}, m.tr.Palette.HintExam, false
		}
		subj := m.resolveSubjectCasing(tokens[1])
		if subj == "" {
			return parsedQuickCmd{}, m.tr.Palette.HintExam, false
		}
		exDate := now.In(time.Local).AddDate(0, 0, 7).Format("2006-01-02")
		dateExplicit := false
		exKind := m.tr.Nav.DefaultKind
		kindExplicit := false
		room := ""
		var titleParts []string

		for _, tok := range tokens[2:] {
			if len(titleParts) == 0 {
				low := strings.ToLower(tok)
				if !dateExplicit {
					if parsedDate, ok := parseRelativeDueToken(tok, now); ok {
						exDate = parsedDate
						dateExplicit = true
						continue
					}
				}
				if !kindExplicit && strings.HasPrefix(tok, "@") && len(tok) > 1 {
					exKind = strings.TrimSpace(tok[1:])
					kindExplicit = true
					continue
				}
				if room == "" && strings.HasPrefix(low, "room:") && len(tok) > 5 {
					room = strings.TrimSpace(tok[5:])
					continue
				}
				if room == "" && strings.HasPrefix(low, "каб:") && len([]rune(tok)) > 4 {
					room = strings.TrimSpace(string([]rune(tok)[4:]))
					continue
				}
			}
			titleParts = append(titleParts, tok)
		}
		title := strings.TrimSpace(strings.Join(titleParts, " "))
		if title == "" {
			return parsedQuickCmd{}, m.tr.Palette.HintExam, false
		}
		preview := fmt.Sprintf("+ [%s] %s (%s): %s", exKind, subj, exDate, title)
		if room != "" {
			preview += fmt.Sprintf(" (%s %s)", m.tr.Dash.RoomShort, room)
		}
		return parsedQuickCmd{
			kind:     quickCmdExam,
			subject:  subj,
			dueDate:  exDate,
			examKind: exKind,
			room:     room,
			text:     title,
			preview:  preview,
		}, "", true

	case "lesson", "урок":
		if !hasSpace && len(tokens) == 1 {
			return parsedQuickCmd{}, "", false
		}
		if len(tokens) < 4 {
			return parsedQuickCmd{}, m.tr.Palette.HintLesson, false
		}
		dayIdx, okDay := parseWeekdayToken(tokens[1])
		if !okDay {
			return parsedQuickCmd{}, m.tr.Palette.HintLesson, false
		}
		parsedTime, errT := time.Parse("15:04", strings.TrimSpace(tokens[2]))
		if errT != nil {
			return parsedQuickCmd{}, m.tr.Errors.TimeFormat + " • " + m.tr.Palette.HintLesson, false
		}
		startStr := parsedTime.Format("15:04")
		subj := m.resolveSubjectCasing(tokens[3])
		if subj == "" {
			return parsedQuickCmd{}, m.tr.Palette.HintLesson, false
		}
		parity := domain.WeekAll
		paritySet := false
		var roomParts []string
		for _, tok := range tokens[4:] {
			if !paritySet && len(roomParts) == 0 {
				if p, ok := parseWeekParityInput(tok); ok {
					parity = p
					paritySet = true
					continue
				}
			}
			roomParts = append(roomParts, tok)
		}
		room := strings.TrimSpace(strings.Join(roomParts, " "))
		preview := fmt.Sprintf("+ %s %s %s", m.tr.Nav.ShortWeekdays[dayIdx], startStr, subj)
		if parity != domain.WeekAll {
			preview += fmt.Sprintf(" [%s]", m.tr.Schedule.WeekParityShort[parity])
		}
		if room != "" {
			preview += fmt.Sprintf(" (%s %s)", m.tr.Dash.RoomShort, room)
		}
		return parsedQuickCmd{
			kind:       quickCmdLesson,
			day:        dayIdx,
			startTime:  startStr,
			subject:    subj,
			weekParity: parity,
			room:       room,
			preview:    preview,
		}, "", true

	case "rem", "remark", "замечание", "!":
		if !hasSpace && len(tokens) == 1 {
			return parsedQuickCmd{}, "", false
		}
		if len(tokens) < 3 {
			return parsedQuickCmd{}, m.tr.Palette.HintRem, false
		}
		subj := m.resolveSubjectCasing(tokens[1])
		text := strings.TrimSpace(strings.Join(tokens[2:], " "))
		if subj == "" || text == "" {
			return parsedQuickCmd{}, m.tr.Palette.HintRem, false
		}
		return parsedQuickCmd{
			kind:    quickCmdRemark,
			subject: subj,
			text:    text,
			preview: fmt.Sprintf("[!] %s — %s", subj, text),
		}, "", true

	case "att", "attend", "пропуск":
		if !hasSpace && len(tokens) == 1 {
			return parsedQuickCmd{}, "", false
		}
		if len(tokens) < 3 {
			return parsedQuickCmd{}, m.tr.Palette.HintAtt, false
		}
		subj := m.resolveSubjectCasing(tokens[1])
		if subj == "" {
			return parsedQuickCmd{}, m.tr.Palette.HintAtt, false
		}
		attKind, ok := domain.ParseAttendanceKind(tokens[2])
		if !ok {
			return parsedQuickCmd{}, m.tr.Attendance.ErrKind + " • " + m.tr.Palette.HintAtt, false
		}
		lessons := 1
		reasonIdx := 3
		if len(tokens) >= 4 {
			if n, err := strconv.Atoi(tokens[3]); err == nil {
				if n < 1 || n > 10 {
					return parsedQuickCmd{}, m.tr.Attendance.ErrLessons, false
				}
				lessons = n
				reasonIdx = 4
			}
		}
		reason := ""
		if reasonIdx < len(tokens) {
			reason = strings.TrimSpace(strings.Join(tokens[reasonIdx:], " "))
		}
		preview := fmt.Sprintf("+ [%s ×%d] %s", m.tr.FormatAttendanceShort(attKind), lessons, subj)
		if reason != "" {
			preview += " — " + reason
		}
		return parsedQuickCmd{
			kind:    quickCmdAttendance,
			subject: subj,
			attKind: attKind,
			lessons: lessons,
			text:    reason,
			preview: preview,
		}, "", true

	case "study", "focus", "фокус":
		if !hasSpace && len(tokens) == 1 {
			return parsedQuickCmd{}, "", false
		}
		if len(tokens) < 3 {
			return parsedQuickCmd{}, m.tr.Palette.HintStudy, false
		}
		subj := m.resolveSubjectCasing(tokens[1])
		mins, err := strconv.Atoi(tokens[2])
		if subj == "" || err != nil || mins < 1 || mins > 600 {
			return parsedQuickCmd{}, m.tr.Errors.MinutesRange + " • " + m.tr.Palette.HintStudy, false
		}
		if strings.EqualFold(subj, m.tr.Focus.GeneralSubj) ||
			strings.EqualFold(subj, "General Study") ||
			strings.EqualFold(subj, "Общая учеба") {
			subj = ""
		}
		notes := ""
		if len(tokens) >= 4 {
			notes = strings.TrimSpace(strings.Join(tokens[3:], " "))
		}
		preview := fmt.Sprintf("+ ⏱ %s %s", m.tr.FormatDuration(mins), m.tr.FormatStudySubject(subj))
		if notes != "" {
			preview += " — " + notes
		}
		return parsedQuickCmd{
			kind:    quickCmdStudy,
			subject: subj,
			minutes: mins,
			text:    notes,
			preview: preview,
		}, "", true
	}

	return parsedQuickCmd{}, "", false
}

func (m *Model) executeQuickCommand(cmd parsedQuickCmd, now time.Time) {
	yc := m.diary.ActiveYearConfig()
	p := m.periodFilter
	if p < 1 || p > yc.PeriodCount() {
		p = domain.DefaultPeriod(now, yc.PeriodMode)
	}
	scale := yc.GradingScale

	switch cmd.kind {
	case quickCmdGrade:
		var id int
		m.commitMutation(func() {
			id = m.diary.AddGrade(domain.GradeInput{
				Subject: cmd.subject, Value: cmd.value, Weight: cmd.weight,
				Period: p, Category: cmd.category, Comment: cmd.text,
				Date: now, Draft: cmd.draft,
			}, now)
		}, fmt.Sprintf(m.tr.Grades.StatusAdded, domain.FormatGradeValue(cmd.value, scale), domain.FormatWeight(cmd.weight), cmd.subject))
		m.tab = tabGrades
		m.selectEntryByID(false, id)

	case quickCmdHW:
		var id int
		m.commitMutation(func() {
			id = m.diary.AddHomework(domain.HomeworkInput{
				Subject: cmd.subject, Task: cmd.text, DueDate: cmd.dueDate,
				Priority: cmd.priority, Recurrence: cmd.recurrence,
			}, now)
		}, fmt.Sprintf(m.tr.Homework.StatusAdded, cmd.subject))
		m.tab = tabHomework
		m.selectHWByID(id)

	case quickCmdExam:
		var id int
		m.commitMutation(func() {
			id = m.diary.AddExam(domain.ExamInput{
				Subject: cmd.subject, Title: cmd.text, Kind: cmd.examKind,
				Date: cmd.dueDate, Room: cmd.room,
			}, now)
		}, fmt.Sprintf(m.tr.Status.ExamAdded, cmd.text, cmd.dueDate))
		m.tab = tabExams
		m.selectExamByID(id)

	case quickCmdLesson:
		var id int
		m.commitMutation(func() {
			id = m.diary.AddLesson(domain.LessonInput{
				Day: cmd.day, StartTime: cmd.startTime, Subject: cmd.subject,
				Room: cmd.room, WeekParity: cmd.weekParity,
			}, now)
		}, fmt.Sprintf(m.tr.Schedule.StatusAdded, cmd.subject, m.tr.Nav.Weekdays[cmd.day]))
		m.tab = tabSchedule
		m.dayCursor = cmd.day
		m.selectLessonByID(id)

	case quickCmdRemark:
		var id int
		m.commitMutation(func() {
			id = m.diary.AddRemark(domain.RemarkInput{
				Subject: cmd.subject, Period: p, Text: cmd.text, Date: now,
			}, now)
		}, fmt.Sprintf(m.tr.Grades.StatusRemarkAdded, cmd.subject))
		m.tab = tabGrades
		m.selectEntryByID(true, id)

	case quickCmdAttendance:
		m.commitMutation(func() {
			m.diary.AddAttendance(domain.AttendanceInput{
				Subject: cmd.subject, Kind: cmd.attKind, Lessons: cmd.lessons,
				Period: p, Reason: cmd.text, Date: now,
			}, now)
		}, fmt.Sprintf(m.tr.Attendance.StatusAdded, m.tr.FormatAttendanceKind(cmd.attKind), cmd.lessons, cmd.subject))

	case quickCmdStudy:
		m.commitMutation(func() {
			m.diary.AddStudySession(domain.StudySessionInput{
				Subject: cmd.subject, Minutes: cmd.minutes, Notes: cmd.text, CompletedAt: now,
			}, now)
		}, fmt.Sprintf(m.tr.Focus.StatusLogged, cmd.minutes, m.tr.FormatStudySubject(cmd.subject)))
		m.tab = tabFocus
		m.focus.sessionCursor = 0
	}
}
