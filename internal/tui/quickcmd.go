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
	attKind    string
	lessons    int
	minutes    int
	text       string
	preview    string
}

// formatScaleRange returns a concise human-readable range hint for the active grading scale.
func formatScaleRange(scale string) string {
	switch domain.NormalizeGradingScale(scale) {
	case domain.Scale10:
		return "1–10"
	case domain.Scale12:
		return "1–12"
	case domain.Scale100:
		return "0–100%"
	case domain.ScaleGPA4:
		return "F–A / 0–4"
	default:
		return "1–5"
	}
}

// formatGoalRange returns a concise personal-goal range hint for the active grading scale.
func formatGoalRange(scale string) string {
	switch domain.NormalizeGradingScale(scale) {
	case domain.Scale10:
		return "5–10"
	case domain.Scale12:
		return "5–12"
	case domain.Scale100:
		return "60–100%"
	case domain.ScaleGPA4:
		return "C–A / 2–4"
	default:
		return "3–5"
	}
}

// splitQuickArgs splits a command line into tokens while respecting double and single quotes.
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
	low := strings.ToLower(strings.TrimSpace(tok))
	switch low {
	case "today", "сегодня":
		return now.Format("2006-01-02"), true
	case "tomorrow", "tmrw", "завтра":
		return now.AddDate(0, 0, 1).Format("2006-01-02"), true
	}
	if strings.HasPrefix(low, "+") && (strings.HasSuffix(low, "d") || strings.HasSuffix(low, "д")) {
		numStr := strings.TrimSuffix(strings.TrimSuffix(low[1:], "d"), "д")
		if days, err := strconv.Atoi(numStr); err == nil && days >= 0 && days <= 365 {
			return now.AddDate(0, 0, days).Format("2006-01-02"), true
		}
	}
	if _, err := time.Parse("2006-01-02", low); err == nil {
		return low, true
	}
	return "", false
}

// parseQuickCommandDetailed parses a quick-add command and returns a syntax hint when incomplete/invalid.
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
	scale := m.diary.Settings.GradingScale

	switch verb {
	case "add", "grade", "оценка":
		if !hasSpace && len(tokens) == 1 {
			return parsedQuickCmd{}, "", false
		}
		if len(tokens) < 3 {
			return parsedQuickCmd{}, m.tr.QuickHintGrade, false
		}
		subj := m.resolveSubjectCasing(tokens[1])
		if subj == "" {
			return parsedQuickCmd{}, m.tr.QuickHintGrade, false
		}
		if tokens[2] == "!" {
			if len(tokens) < 4 {
				return parsedQuickCmd{}, m.tr.QuickHintRem, false
			}
			text := strings.TrimSpace(strings.Join(tokens[3:], " "))
			if text == "" {
				return parsedQuickCmd{}, m.tr.QuickHintRem, false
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
			errMsg := fmt.Sprintf(m.tr.ErrGradeRangeFmt, formatScaleRange(scale))
			return parsedQuickCmd{}, errMsg + " • " + m.tr.QuickHintGrade, false
		}

		weight := 1.0
		explicitWeight := false
		category := domain.GradeCatNone
		draft := false
		var commentParts []string

		for _, tok := range tokens[3:] {
			low := strings.ToLower(tok)
			if strings.HasPrefix(low, "x") || strings.HasPrefix(low, "×") {
				wStr := strings.ReplaceAll(strings.TrimLeft(low, "x×"), ",", ".")
				if w, errW := strconv.ParseFloat(wStr, 64); errW == nil && w >= domain.MinWeight && w <= domain.MaxWeight {
					weight = domain.NormalizeWeight(w)
					explicitWeight = true
					continue
				}
			}
			if strings.HasPrefix(low, "@") && len(low) > 1 {
				if cat := domain.NormalizeGradeCategory(low[1:]); cat != domain.GradeCatNone {
					category = cat
					continue
				}
			}
			if low == "draft" || low == "~" || low == "черновик" {
				draft = true
				continue
			}
			commentParts = append(commentParts, tok)
		}

		if !explicitWeight && category != domain.GradeCatNone {
			if defW := domain.DefaultWeightForCategory(category); defW > 0 {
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
			return parsedQuickCmd{}, m.tr.QuickHintHW, false
		}
		subj := m.resolveSubjectCasing(tokens[1])
		if subj == "" {
			return parsedQuickCmd{}, m.tr.QuickHintHW, false
		}
		dueDate := now.AddDate(0, 0, 1).Format("2006-01-02")
		priority := false
		recurrence := domain.RecurrenceNone
		var taskParts []string

		for _, tok := range tokens[2:] {
			if tok == "!" {
				priority = true
				continue
			}
			if strings.HasPrefix(tok, "@") && len(tok) > 1 {
				if rec := domain.NormalizeRecurrence(tok[1:]); rec != domain.RecurrenceNone {
					recurrence = rec
					continue
				}
			}
			if len(taskParts) == 0 {
				if parsedDate, ok := parseRelativeDueToken(tok, now); ok {
					dueDate = parsedDate
					continue
				}
			}
			taskParts = append(taskParts, tok)
		}
		task := strings.TrimSpace(strings.Join(taskParts, " "))
		if task == "" {
			return parsedQuickCmd{}, m.tr.QuickHintHW, false
		}

		var badges strings.Builder
		if priority {
			badges.WriteString(" [!]")
		}
		if recurrence != domain.RecurrenceNone {
			badges.WriteString(" [" + m.tr.RecurrenceShort(recurrence) + "]")
		}
		return parsedQuickCmd{
			kind:       quickCmdHW,
			subject:    subj,
			dueDate:    dueDate,
			priority:   priority,
			recurrence: recurrence,
			text:       task,
			preview:    fmt.Sprintf("+ %s %s%s (%s): %s", m.tr.QueueTagHW, subj, badges.String(), dueDate, task),
		}, "", true

	case "rem", "remark", "замечание", "!":
		if !hasSpace && len(tokens) == 1 {
			return parsedQuickCmd{}, "", false
		}
		if len(tokens) < 3 {
			return parsedQuickCmd{}, m.tr.QuickHintRem, false
		}
		subj := m.resolveSubjectCasing(tokens[1])
		text := strings.TrimSpace(strings.Join(tokens[2:], " "))
		if subj == "" || text == "" {
			return parsedQuickCmd{}, m.tr.QuickHintRem, false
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
			return parsedQuickCmd{}, m.tr.QuickHintAtt, false
		}
		subj := m.resolveSubjectCasing(tokens[1])
		if subj == "" {
			return parsedQuickCmd{}, m.tr.QuickHintAtt, false
		}
		attKind, ok := domain.ParseAttendanceKind(tokens[2])
		if !ok {
			return parsedQuickCmd{}, m.tr.ErrAttKind + " • " + m.tr.QuickHintAtt, false
		}
		lessons := 1
		reasonIdx := 3
		if len(tokens) >= 4 {
			if n, err := strconv.Atoi(tokens[3]); err == nil {
				if n < 1 || n > 10 {
					return parsedQuickCmd{}, m.tr.ErrAttLessons, false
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
			return parsedQuickCmd{}, m.tr.QuickHintStudy, false
		}
		subj := m.resolveSubjectCasing(tokens[1])
		mins, err := strconv.Atoi(tokens[2])
		if subj == "" || err != nil || mins < 1 || mins > 600 {
			return parsedQuickCmd{}, m.tr.ErrMinutesRange + " • " + m.tr.QuickHintStudy, false
		}
		notes := ""
		if len(tokens) >= 4 {
			notes = strings.TrimSpace(strings.Join(tokens[3:], " "))
		}
		preview := fmt.Sprintf("+ ⏱ %s %s", m.tr.FormatDuration(mins), subj)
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
	p := m.periodFilter
	maxP := m.diary.Settings.PeriodCount()
	if p < 1 || p > maxP {
		p = domain.DefaultPeriod(now, m.diary.Settings.PeriodMode)
	}
	scale := m.diary.Settings.GradingScale

	switch cmd.kind {
	case quickCmdGrade:
		var id int
		m.commitMutation(func() {
			id = m.diary.AddGradeWithCategory(cmd.subject, cmd.value, cmd.weight, p, cmd.category, cmd.text, now, cmd.draft)
		}, fmt.Sprintf(m.tr.StatusGradeAdded, domain.FormatGradeValue(cmd.value, scale), domain.FormatWeight(cmd.weight), cmd.subject))
		m.tab = tabGrades
		m.selectEntryByID(false, id)

	case quickCmdHW:
		var id int
		m.commitMutation(func() {
			id = m.diary.AddHomeworkWithRecurrence(cmd.subject, cmd.text, cmd.dueDate, cmd.priority, cmd.recurrence)
		}, fmt.Sprintf(m.tr.StatusHWAdded, cmd.subject))
		m.tab = tabHomework
		m.selectHWByID(id)

	case quickCmdRemark:
		var id int
		m.commitMutation(func() {
			id = m.diary.AddRemark(cmd.subject, p, cmd.text, now)
		}, fmt.Sprintf(m.tr.StatusRemarkAdded, cmd.subject))
		m.tab = tabGrades
		m.selectEntryByID(true, id)

	case quickCmdAttendance:
		var id int
		m.commitMutation(func() {
			id = m.diary.AddAttendance(cmd.subject, cmd.attKind, cmd.lessons, p, cmd.text, now)
		}, fmt.Sprintf(m.tr.StatusAttAdded, m.tr.FormatAttendanceKind(cmd.attKind), cmd.lessons, cmd.subject))
		m.selectAttendanceByID(id)

	case quickCmdStudy:
		m.commitMutation(func() {
			m.diary.AddStudySession(cmd.subject, cmd.minutes, cmd.text, now)
		}, fmt.Sprintf(m.tr.StatusFocusLogged, cmd.minutes, cmd.subject))
		m.tab = tabFocus
		m.focus.sessionCursor = 0
	}
}
