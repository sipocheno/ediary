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
	kind     quickCmdKind
	subject  string
	value    int
	weight   float64
	category string
	draft    bool
	priority bool
	dueDate  string
	attKind  string
	lessons  int
	minutes  int
	text     string
	preview  string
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

// parseQuickCommand recognizes one-line quick-add syntax inside the Command Palette:
//   - add <Subject> <1-5> [xWeight] [@category] [draft] [comment...]
//   - hw <Subject> [+Nd|today|tomorrow|YYYY-MM-DD] [!] <task...>
//   - rem <Subject> <remark text...>
//   - att <Subject> <absent|excused|sick|late> [lessons] [reason...]
//   - study <Subject> <minutes> [notes...]
func (m Model) parseQuickCommand(raw string, now time.Time) (parsedQuickCmd, bool) {
	tokens := splitQuickArgs(strings.TrimSpace(raw))
	if len(tokens) < 3 {
		return parsedQuickCmd{}, false
	}

	verb := strings.ToLower(strings.TrimPrefix(tokens[0], ":"))
	switch verb {
	case "add", "grade", "оценка":
		subj := m.resolveSubjectCasing(tokens[1])
		if subj == "" {
			return parsedQuickCmd{}, false
		}
		if tokens[2] == "!" {
			if len(tokens) < 4 {
				return parsedQuickCmd{}, false
			}
			text := strings.TrimSpace(strings.Join(tokens[3:], " "))
			if text == "" {
				return parsedQuickCmd{}, false
			}
			return parsedQuickCmd{
				kind:    quickCmdRemark,
				subject: subj,
				text:    text,
				preview: fmt.Sprintf("[!] %s — %s", subj, text),
			}, true
		}

		val, err := strconv.Atoi(tokens[2])
		if err != nil || val < 1 || val > 5 {
			return parsedQuickCmd{}, false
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
		preview := fmt.Sprintf("+ %s: %d (×%s)", subj, val, domain.FormatWeight(weight))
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
		}, true

	case "hw", "дз":
		subj := m.resolveSubjectCasing(tokens[1])
		if subj == "" {
			return parsedQuickCmd{}, false
		}
		dueDate := now.AddDate(0, 0, 1).Format("2006-01-02")
		priority := false
		var taskParts []string

		for _, tok := range tokens[2:] {
			if tok == "!" {
				priority = true
				continue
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
			return parsedQuickCmd{}, false
		}

		prioMark := ""
		if priority {
			prioMark = " [!]"
		}
		return parsedQuickCmd{
			kind:     quickCmdHW,
			subject:  subj,
			dueDate:  dueDate,
			priority: priority,
			text:     task,
			preview:  fmt.Sprintf("+ %s %s%s (%s): %s", m.tr.QueueTagHW, subj, prioMark, dueDate, task),
		}, true

	case "rem", "remark", "замечание", "!":
		subj := m.resolveSubjectCasing(tokens[1])
		text := strings.TrimSpace(strings.Join(tokens[2:], " "))
		if subj == "" || text == "" {
			return parsedQuickCmd{}, false
		}
		return parsedQuickCmd{
			kind:    quickCmdRemark,
			subject: subj,
			text:    text,
			preview: fmt.Sprintf("[!] %s — %s", subj, text),
		}, true

	case "att", "attend", "пропуск":
		subj := m.resolveSubjectCasing(tokens[1])
		if subj == "" {
			return parsedQuickCmd{}, false
		}
		attKind, ok := domain.ParseAttendanceKind(tokens[2])
		if !ok {
			return parsedQuickCmd{}, false
		}
		lessons := 1
		reasonIdx := 3
		if len(tokens) >= 4 {
			if n, err := strconv.Atoi(tokens[3]); err == nil && n >= 1 && n <= 10 {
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
		}, true

	case "study", "focus", "фокус":
		subj := m.resolveSubjectCasing(tokens[1])
		mins, err := strconv.Atoi(tokens[2])
		if subj == "" || err != nil || mins < 1 || mins > 600 {
			return parsedQuickCmd{}, false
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
		}, true
	}

	return parsedQuickCmd{}, false
}

func (m *Model) executeQuickCommand(cmd parsedQuickCmd, now time.Time) {
	q := m.quarterFilter
	if q < 1 || q > 4 {
		q = domain.DefaultQuarter(now)
	}

	switch cmd.kind {
	case quickCmdGrade:
		var id int
		m.commitMutation(func() {
			id = m.diary.AddGradeWithCategory(cmd.subject, cmd.value, cmd.weight, q, cmd.category, cmd.text, now, cmd.draft)
		}, fmt.Sprintf(m.tr.StatusGradeAdded, cmd.value, domain.FormatWeight(cmd.weight), cmd.subject))
		m.tab = tabGrades
		m.selectEntryByID(false, id)

	case quickCmdHW:
		var id int
		m.commitMutation(func() {
			id = m.diary.AddHomework(cmd.subject, cmd.text, cmd.dueDate, cmd.priority)
		}, fmt.Sprintf(m.tr.StatusHWAdded, cmd.subject))
		m.tab = tabHomework
		m.selectHWByID(id)

	case quickCmdRemark:
		var id int
		m.commitMutation(func() {
			id = m.diary.AddRemark(cmd.subject, q, cmd.text, now)
		}, fmt.Sprintf(m.tr.StatusRemarkAdded, cmd.subject))
		m.tab = tabGrades
		m.selectEntryByID(true, id)

	case quickCmdAttendance:
		var id int
		m.commitMutation(func() {
			id = m.diary.AddAttendance(cmd.subject, cmd.attKind, cmd.lessons, q, cmd.text, now)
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
