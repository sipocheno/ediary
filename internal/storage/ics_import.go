package storage

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"ediary/internal/domain"
)

// ICSImportResult holds lessons, inferred bell slots, exams, and homeworks parsed from an RFC 5545 .ics file.
type ICSImportResult struct {
	Lessons     []domain.Lesson
	Bells       []domain.BellSlot
	Exams       []domain.Exam
	Homeworks   []domain.Homework
	SkippedRows int
}

type rawICSEvent struct {
	summary     string
	location    string
	description string
	rrule       string
	dtStartVal  string
	dtStartPar  string
	dtEndVal    string
	dtEndPar    string
	status      string
}

// windowsTZToIANA maps common Windows / Microsoft Outlook TZID names to IANA time zones (Bug #8A fix).
var windowsTZToIANA = map[string]string{
	"utc":                            "UTC",
	"gmt standard time":              "Europe/London",
	"w. europe standard time":        "Europe/Berlin",
	"central europe standard time":   "Europe/Budapest",
	"romance standard time":          "Europe/Paris",
	"central european standard time": "Europe/Warsaw",
	"e. europe standard time":        "Europe/Chisinau",
	"fle standard time":              "Europe/Kyiv",
	"gtb standard time":              "Europe/Bucharest",
	"turkey standard time":           "Europe/Istanbul",
	"russian standard time":          "Europe/Moscow",
	"kaliningrad standard time":      "Europe/Kaliningrad",
	"russia time zone 3":             "Europe/Samara",
	"ekaterinburg standard time":     "Asia/Yekaterinburg",
	"n. central asia standard time":  "Asia/Novosibirsk",
	"north asia standard time":       "Asia/Krasnoyarsk",
	"north asia east standard time":  "Asia/Irkutsk",
	"yakutsk standard time":          "Asia/Yakutsk",
	"vladivostok standard time":      "Asia/Vladivostok",
	"eastern standard time":          "America/New_York",
	"central standard time":          "America/Chicago",
	"mountain standard time":         "America/Denver",
	"pacific standard time":          "America/Los_Angeles",
	"china standard time":            "Asia/Shanghai",
	"tokyo standard time":            "Asia/Tokyo",
	"korea standard time":            "Asia/Seoul",
	"india standard time":            "Asia/Kolkata",
	"aus eastern standard time":      "Australia/Sydney",
}

func unfoldICSLines(raw []byte) []string {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	rawLines := strings.Split(text, "\n")

	out := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') && len(out) > 0 {
			out[len(out)-1] += line[1:]
			continue
		}
		out = append(out, line)
	}
	return out
}

func splitICSPropLine(line string) (head, val string, ok bool) {
	inQuotes := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			inQuotes = !inQuotes
		case ':':
			if !inQuotes && i > 0 {
				return line[:i], line[i+1:], true
			}
		}
	}
	return "", "", false
}

func unescapeICSText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	escaped := false
	for _, r := range s {
		if escaped {
			switch r {
			case 'n', 'N':
				b.WriteByte('\n')
			case ',', ';', '\\':
				b.WriteRune(r)
			default:
				b.WriteByte('\\')
				b.WriteRune(r)
			}
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		b.WriteRune(r)
	}
	if escaped {
		b.WriteByte('\\')
	}
	return strings.TrimSpace(b.String())
}

// parseICSOffset parses a TZOFFSETTO value such as "+0300" or "-0500" into seconds east of UTC.
func parseICSOffset(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if len(s) != 5 && len(s) != 7 {
		return 0, false
	}
	sign := 1
	switch s[0] {
	case '+':
		sign = 1
	case '-':
		sign = -1
	default:
		return 0, false
	}
	hh, errH := strconv.Atoi(s[1:3])
	mm, errM := strconv.Atoi(s[3:5])
	if errH != nil || errM != nil || hh > 14 || mm > 59 {
		return 0, false
	}
	ss := 0
	if len(s) == 7 {
		var errS error
		ss, errS = strconv.Atoi(s[5:7])
		if errS != nil || ss > 59 {
			return 0, false
		}
	}
	return sign * (hh*3600 + mm*60 + ss), true
}

func resolveICSTimezone(tzid string, vtzOffsets map[string]int) *time.Location {
	tzid = strings.Trim(strings.TrimSpace(tzid), `"`)
	if tzid == "" {
		return time.Local
	}
	if loc, err := time.LoadLocation(tzid); err == nil {
		return loc
	}
	if iana, ok := windowsTZToIANA[strings.ToLower(tzid)]; ok {
		if loc, err := time.LoadLocation(iana); err == nil {
			return loc
		}
	}
	if off, ok := vtzOffsets[strings.ToLower(tzid)]; ok {
		return time.FixedZone(tzid, off)
	}
	// Handle explicit UTC+HH:MM / UTC-HH:MM labels.
	upper := strings.ToUpper(tzid)
	if strings.HasPrefix(upper, "UTC") && len(upper) >= 6 {
		rest := strings.ReplaceAll(upper[3:], ":", "")
		if off, ok := parseICSOffset(rest); ok {
			return time.FixedZone(tzid, off)
		}
	}
	return time.Local
}

func parseICSTimestamp(val, params string, vtzOffsets map[string]int) (t time.Time, allDay bool, ok bool) {
	val = strings.TrimSpace(val)
	if val == "" {
		return time.Time{}, false, false
	}

	loc := time.Local
	upperPar := strings.ToUpper(params)
	if strings.Contains(upperPar, "VALUE=DATE") && !strings.Contains(upperPar, "VALUE=DATE-TIME") {
		allDay = true
	}
	for _, part := range strings.Split(params, ";") {
		if idx := strings.IndexByte(part, '='); idx > 0 {
			k := strings.ToUpper(strings.TrimSpace(part[:idx]))
			v := strings.Trim(strings.TrimSpace(part[idx+1:]), `"`)
			if k == "TZID" && v != "" {
				loc = resolveICSTimezone(v, vtzOffsets)
			}
		}
	}

	if len(val) == 8 {
		parsed, err := time.ParseInLocation("20060102", val, time.Local)
		if err != nil {
			return time.Time{}, false, false
		}
		return parsed, true, true
	}
	if strings.HasSuffix(val, "Z") {
		parsed, err := time.Parse("20060102T150405Z", val)
		if err != nil {
			return time.Time{}, false, false
		}
		return parsed.In(time.Local), false, true
	}
	parsed, err := time.ParseInLocation("20060102T150405", val, loc)
	if err != nil {
		return time.Time{}, false, false
	}
	return parsed.In(time.Local), allDay, true
}

func parseRRULE(rrule string) map[string]string {
	out := make(map[string]string)
	for _, part := range strings.Split(strings.TrimSpace(rrule), ";") {
		if idx := strings.IndexByte(part, '='); idx > 0 {
			k := strings.ToUpper(strings.TrimSpace(part[:idx]))
			v := strings.ToUpper(strings.TrimSpace(part[idx+1:]))
			out[k] = v
		}
	}
	return out
}

func icsWeekdayIndex(code string) (int, bool) {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "MO":
		return 0, true
	case "TU":
		return 1, true
	case "WE":
		return 2, true
	case "TH":
		return 3, true
	case "FR":
		return 4, true
	case "SA":
		return 5, true
	default:
		return 0, false
	}
}

func cleanICSLocation(loc string) string {
	s := strings.TrimSpace(loc)
	low := strings.ToLower(s)
	for _, pref := range []string{"rm.", "rm ", "room ", "каб.", "каб ", "ауд.", "ауд "} {
		if strings.HasPrefix(low, pref) {
			return strings.TrimSpace(s[len(pref):])
		}
	}
	return s
}

func stripLessonParitySuffix(summary string) (cleaned string, parityHint int) {
	cleaned = strings.TrimSpace(summary)
	parityHint = domain.WeekAll
	suffixes := []struct {
		suffix string
		parity int
	}{
		{" (Odd)", domain.WeekOdd},
		{" (odd)", domain.WeekOdd},
		{" [Odd]", domain.WeekOdd},
		{" (Числ)", domain.WeekOdd},
		{" [Числ]", domain.WeekOdd},
		{" (Even)", domain.WeekEven},
		{" (even)", domain.WeekEven},
		{" [Even]", domain.WeekEven},
		{" (Знам)", domain.WeekEven},
		{" [Знам]", domain.WeekEven},
	}
	for _, sf := range suffixes {
		if strings.HasSuffix(cleaned, sf.suffix) {
			return strings.TrimSpace(strings.TrimSuffix(cleaned, sf.suffix)), sf.parity
		}
	}
	return cleaned, domain.WeekAll
}

func parseICSHWDescriptionSubtasks(desc string) []domain.Subtask {
	if strings.TrimSpace(desc) == "" {
		return nil
	}
	var subs []domain.Subtask
	nextID := 1
	for _, line := range strings.Split(desc, "\n") {
		l := strings.TrimSpace(line)
		var title string
		done := false
		matched := false
		for _, pref := range []string{"[x] ", "[X] ", "[✓] "} {
			if rest, ok := strings.CutPrefix(l, pref); ok {
				title = strings.TrimSpace(rest)
				done = true
				matched = true
				break
			}
		}
		if !matched {
			if rest, ok := strings.CutPrefix(l, "[ ] "); ok {
				title = strings.TrimSpace(rest)
				done = false
				matched = true
			}
		}
		if matched && title != "" {
			subs = append(subs, domain.Subtask{ID: nextID, Title: title, Done: done})
			nextID++
		}
	}
	return subs
}

func parseICSHWRecurrence(rr map[string]string) string {
	if rr["FREQ"] != "WEEKLY" {
		return domain.RecurrenceNone
	}
	if rr["BYDAY"] == "MO,TU,WE,TH,FR" {
		return domain.RecurrenceWeekdays
	}
	if rr["INTERVAL"] == "2" {
		return domain.RecurrenceBiweekly
	}
	return domain.RecurrenceWeekly
}

// splitSubjectAndBody prioritizes strong separators (" — ", ": ") before " - " so hyphenated subjects
// like "English - B2 — Essay" are never split prematurely (Bug #8B fix).
func splitSubjectAndBody(s string) (subj, body string, ok bool) {
	for _, sep := range []string{" — ", " – ", ": ", " - "} {
		if idx := strings.Index(s, sep); idx > 0 {
			left := strings.TrimSpace(s[:idx])
			right := strings.TrimSpace(s[idx+len(sep):])
			if left != "" && right != "" {
				return left, right, true
			}
		}
	}
	return "", "", false
}

// ImportICS parses an RFC 5545 .ics calendar file into recurring lessons, inferred bell slots,
// homework deadlines (with recurrence & subtasks), and exams/tests.
func ImportICS(filename string) (ICSImportResult, error) {
	filename = ExpandUserPath(filename)
	if filename == "" {
		return ICSImportResult{}, fmt.Errorf("ICS file path is required")
	}
	raw, err := os.ReadFile(filename)
	if err != nil {
		return ICSImportResult{}, err
	}
	if !bytes.Contains(bytes.ToUpper(raw), []byte("BEGIN:VCALENDAR")) {
		return ICSImportResult{}, fmt.Errorf("invalid ICS file: missing BEGIN:VCALENDAR")
	}

	lines := unfoldICSLines(raw)
	vtzOffsets := make(map[string]int)
	var events []rawICSEvent
	var cur rawICSEvent
	inEvent := false
	inAlarm := false
	inVTimezone := false
	inStandard := false
	inDaylight := false
	curTZID := ""
	vtzHasStandard := make(map[string]bool)

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		upper := strings.ToUpper(trimmed)
		switch upper {
		case "BEGIN:VTIMEZONE":
			inVTimezone = true
			inStandard = false
			inDaylight = false
			curTZID = ""
			continue
		case "END:VTIMEZONE":
			inVTimezone = false
			inStandard = false
			inDaylight = false
			curTZID = ""
			continue
		case "BEGIN:STANDARD":
			if inVTimezone {
				inStandard = true
				inDaylight = false
			}
			continue
		case "END:STANDARD":
			inStandard = false
			continue
		case "BEGIN:DAYLIGHT":
			if inVTimezone {
				inDaylight = true
				inStandard = false
			}
			continue
		case "END:DAYLIGHT":
			inDaylight = false
			continue
		case "BEGIN:VEVENT":
			inEvent = true
			inAlarm = false
			cur = rawICSEvent{}
			continue
		case "END:VEVENT":
			if inEvent {
				events = append(events, cur)
			}
			inEvent = false
			inAlarm = false
			continue
		case "BEGIN:VALARM":
			inAlarm = true
			continue
		case "END:VALARM":
			inAlarm = false
			continue
		}

		if inVTimezone {
			if head, val, okLine := splitICSPropLine(line); okLine {
				prop := strings.ToUpper(strings.TrimSpace(head))
				if semi := strings.IndexByte(prop, ';'); semi >= 0 {
					prop = prop[:semi]
				}
				switch prop {
				case "TZID":
					curTZID = strings.Trim(strings.TrimSpace(val), `"`)
				case "TZOFFSETTO":
					if curTZID != "" {
						if off, okOff := parseICSOffset(val); okOff {
							key := strings.ToLower(curTZID)
							if inStandard {
								vtzOffsets[key] = off
								vtzHasStandard[key] = true
							} else if inDaylight || !vtzHasStandard[key] {
								if _, exists := vtzOffsets[key]; !exists {
									vtzOffsets[key] = off
								}
							}
						}
					}
				}
			}
			continue
		}

		if !inEvent || inAlarm {
			continue
		}

		propHead, propVal, okLine := splitICSPropLine(line)
		if !okLine {
			continue
		}

		propName := strings.ToUpper(strings.TrimSpace(propHead))
		propParams := ""
		if semiIdx := strings.IndexByte(propHead, ';'); semiIdx >= 0 {
			propName = strings.ToUpper(strings.TrimSpace(propHead[:semiIdx]))
			propParams = propHead[semiIdx+1:]
		}

		switch propName {
		case "SUMMARY":
			cur.summary = unescapeICSText(propVal)
		case "LOCATION":
			cur.location = unescapeICSText(propVal)
		case "DESCRIPTION":
			cur.description = unescapeICSText(propVal)
		case "RRULE":
			cur.rrule = strings.TrimSpace(propVal)
		case "DTSTART":
			cur.dtStartVal = strings.TrimSpace(propVal)
			cur.dtStartPar = propParams
		case "DTEND":
			cur.dtEndVal = strings.TrimSpace(propVal)
			cur.dtEndPar = propParams
		case "STATUS":
			cur.status = strings.TrimSpace(propVal)
		}
	}

	var res ICSImportResult
	type bellSpan struct {
		start string
		end   string
	}
	bellMap := make(map[string]bellSpan)

	for _, ev := range events {
		if strings.EqualFold(ev.status, "CANCELLED") {
			res.SkippedRows++
			continue
		}
		if ev.summary == "" {
			res.SkippedRows++
			continue
		}
		startTime, allDay, okStart := parseICSTimestamp(ev.dtStartVal, ev.dtStartPar, vtzOffsets)
		if !okStart {
			res.SkippedRows++
			continue
		}
		endTime, _, okEnd := parseICSTimestamp(ev.dtEndVal, ev.dtEndPar, vtzOffsets)
		rr := parseRRULE(ev.rrule)

		// 1. Recurring weekly/bi-weekly timed events -> Lessons + Bell schedule inference.
		if !allDay && rr["FREQ"] == "WEEKLY" {
			days := make([]int, 0, 6)
			if byDay := rr["BYDAY"]; byDay != "" {
				seenDays := [domain.WeekdayCount]bool{}
				for _, tok := range strings.Split(byDay, ",") {
					if dIdx, ok := icsWeekdayIndex(tok); ok && dIdx >= 0 && dIdx < domain.WeekdayCount && !seenDays[dIdx] {
						seenDays[dIdx] = true
						days = append(days, dIdx)
					}
				}
			}
			if len(days) == 0 {
				wd := int(startTime.Weekday()) - 1
				if wd >= 0 && wd < domain.WeekdayCount {
					days = append(days, wd)
				}
			}
			if len(days) == 0 {
				res.SkippedRows++
				continue
			}

			subj, parityHint := stripLessonParitySuffix(ev.summary)
			parity := parityHint
			if interval, err := strconv.Atoi(rr["INTERVAL"]); err == nil && interval == 2 {
				if parity == domain.WeekAll {
					parity = domain.CurrentWeekParity(startTime)
				}
			}

			startHHMM := startTime.Format("15:04")
			room := cleanICSLocation(ev.location)
			for _, dayIdx := range days {
				res.Lessons = append(res.Lessons, domain.Lesson{
					Day:        dayIdx,
					StartTime:  startHHMM,
					Subject:    subj,
					Room:       room,
					WeekParity: parity,
				})
			}

			if okEnd && endTime.After(startTime) {
				dur := int(endTime.Sub(startTime).Minutes())
				if dur >= 15 && dur <= 240 {
					endHHMM := endTime.Format("15:04")
					if _, exists := bellMap[startHHMM]; !exists {
						bellMap[startHHMM] = bellSpan{start: startHHMM, end: endHHMM}
					}
				}
			}
			continue
		}

		// 2. Homework events (summary starts with "HW:" or "ДЗ:").
		lowSum := strings.ToLower(ev.summary)
		isHW := strings.HasPrefix(lowSum, "hw:") || strings.HasPrefix(lowSum, "дз:")
		if isHW {
			colonIdx := strings.IndexByte(ev.summary, ':')
			rest := strings.TrimSpace(ev.summary[colonIdx+1:])
			subj, task, okSplit := splitSubjectAndBody(rest)
			if !okSplit {
				subj = "General"
				task = rest
			}
			if task == "" {
				res.SkippedRows++
				continue
			}
			res.Homeworks = append(res.Homeworks, domain.Homework{
				Subject:    subj,
				Task:       task,
				DueDate:    startTime.Format("2006-01-02"),
				Recurrence: parseICSHWRecurrence(rr),
				Subtasks:   parseICSHWDescriptionSubtasks(ev.description),
			})
			continue
		}

		// 3. Exam / test / deadline events.
		kind := "Test"
		body := ev.summary
		if strings.HasPrefix(body, "[") {
			if closeIdx := strings.IndexByte(body, ']'); closeIdx > 1 {
				kind = strings.TrimSpace(body[1:closeIdx])
				body = strings.TrimSpace(body[closeIdx+1:])
			}
		}
		subj, title, okSplit := splitSubjectAndBody(body)
		if !okSplit {
			subj = body
			title = body
		}
		if subj == "" {
			res.SkippedRows++
			continue
		}
		res.Exams = append(res.Exams, domain.Exam{
			Subject: subj,
			Title:   title,
			Kind:    kind,
			Date:    startTime.Format("2006-01-02"),
			Room:    cleanICSLocation(ev.location),
			Notes:   ev.description,
		})
	}

	if len(bellMap) > 0 {
		spans := make([]bellSpan, 0, len(bellMap))
		for _, sp := range bellMap {
			spans = append(spans, sp)
		}
		slices.SortFunc(spans, func(a, b bellSpan) int {
			return cmp.Compare(a.start, b.start)
		})
		for i, sp := range spans {
			if i >= 20 {
				break
			}
			res.Bells = append(res.Bells, domain.BellSlot{
				LessonNumber: i + 1,
				StartTime:    sp.start,
				EndTime:      sp.end,
			})
		}
	}

	if len(res.Lessons) == 0 && len(res.Exams) == 0 && len(res.Homeworks) == 0 {
		return ICSImportResult{}, fmt.Errorf("no valid lessons, exams, or homework found in ICS")
	}
	return res, nil
}

// DeduplicateICSAgainstDiary filters out lessons, bells, exams, and homeworks already present in d.ActiveYear().
func DeduplicateICSAgainstDiary(d *domain.Diary, res ICSImportResult) (unique ICSImportResult, lessonDups, totalDups int) {
	type lessonKey struct {
		day     int
		start   string
		subject string
		parity  int
	}
	type examKey struct {
		date    string
		subject string
		title   string
	}
	type hwKey struct {
		due     string
		subject string
		task    string
	}

	seenLessons := make(map[lessonKey]struct{})
	seenBellStarts := make(map[string]struct{})
	usedBellNums := make(map[int]struct{})
	seenExams := make(map[examKey]struct{})
	seenHWs := make(map[hwKey]struct{})

	if d != nil {
		year := d.ActiveYear()
		for _, l := range d.Schedule {
			if l.AcademicYear == year {
				seenLessons[lessonKey{day: l.Day, start: l.StartTime, subject: strings.ToLower(l.Subject), parity: domain.NormalizeWeekParity(l.WeekParity)}] = struct{}{}
			}
		}
		for _, bs := range d.BellsForYear(year) {
			seenBellStarts[bs.StartTime] = struct{}{}
			usedBellNums[bs.LessonNumber] = struct{}{}
		}
		for _, ex := range d.Exams {
			if ex.AcademicYear == year {
				seenExams[examKey{date: ex.Date, subject: strings.ToLower(ex.Subject), title: strings.ToLower(ex.Title)}] = struct{}{}
			}
		}
		for _, h := range d.Homeworks {
			if h.AcademicYear == year {
				seenHWs[hwKey{due: h.DueDate, subject: strings.ToLower(h.Subject), task: strings.ToLower(h.Task)}] = struct{}{}
			}
		}
	}

	unique.SkippedRows = res.SkippedRows

	for _, l := range res.Lessons {
		k := lessonKey{day: l.Day, start: l.StartTime, subject: strings.ToLower(l.Subject), parity: domain.NormalizeWeekParity(l.WeekParity)}
		if _, dup := seenLessons[k]; dup {
			lessonDups++
			totalDups++
			continue
		}
		seenLessons[k] = struct{}{}
		unique.Lessons = append(unique.Lessons, l)
	}

	nextBellNum := 1
	for _, bs := range res.Bells {
		if _, exists := seenBellStarts[bs.StartTime]; exists {
			continue
		}
		for nextBellNum <= 20 {
			if _, used := usedBellNums[nextBellNum]; !used {
				break
			}
			nextBellNum++
		}
		if nextBellNum > 20 {
			break
		}
		bs.LessonNumber = nextBellNum
		usedBellNums[nextBellNum] = struct{}{}
		seenBellStarts[bs.StartTime] = struct{}{}
		unique.Bells = append(unique.Bells, bs)
		nextBellNum++
	}

	for _, ex := range res.Exams {
		k := examKey{date: ex.Date, subject: strings.ToLower(ex.Subject), title: strings.ToLower(ex.Title)}
		if _, dup := seenExams[k]; dup {
			totalDups++
			continue
		}
		seenExams[k] = struct{}{}
		unique.Exams = append(unique.Exams, ex)
	}

	for _, h := range res.Homeworks {
		k := hwKey{due: h.DueDate, subject: strings.ToLower(h.Subject), task: strings.ToLower(h.Task)}
		if _, dup := seenHWs[k]; dup {
			totalDups++
			continue
		}
		seenHWs[k] = struct{}{}
		unique.Homeworks = append(unique.Homeworks, h)
	}

	return unique, lessonDups, totalDups
}
