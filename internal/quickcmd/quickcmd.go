package quickcmd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

// Kind identifies the target entity created by a parsed quick command.
type Kind int

const (
	KindNone Kind = iota
	KindGrade
	KindHW
	KindRemark
	KindAttendance
	KindStudy
	KindExam
	KindLesson
)

// Options configures quick-command parsing across TUI Command Palette, CLI, and Telegram bot.
type Options struct {
	GradingScale      string
	Subjects          []string
	DefaultExamKind   string
	WeightForCategory func(string) float64
	Now               time.Time
	Catalog           i18n.Catalog
	// AllowBareVerb reports syntax hints even for bare verbs without trailing whitespace
	// (enabled for Telegram slash-commands, disabled for TUI fuzzy palette search).
	AllowBareVerb bool
}

// Command holds a validated quick-entry command ready to preview or apply to a domain.Diary.
type Command struct {
	Kind       Kind
	Subject    string
	Value100   int
	Weight     float64
	Category   string
	Draft      bool
	Priority   bool
	Recurrence string
	EstMinutes int
	Tags       []string
	DueDate    string
	ExamKind   string
	Room       string
	Day        int
	StartTime  string
	WeekParity int
	AttKind    string
	Lessons    int
	Minutes    int
	Text       string
	Preview    string
}

// ApplyOptions configures executing a parsed Command against a domain.Diary.
type ApplyOptions struct {
	AcademicYear string // optional; defaults to diary.ActiveYear()
	Period       int    // 0 = auto-infer from Now and PeriodRanges / PeriodMode
	Now          time.Time
	Catalog      i18n.Catalog
}

// ApplyResult describes the record created by Apply.
type ApplyResult struct {
	Kind          Kind
	ID            int
	Day           int
	Period        int
	StatusMessage string
}

func resolveNow(now time.Time) time.Time {
	if now.IsZero() {
		return time.Now()
	}
	return now
}

func resolveCatalog(tr i18n.Catalog) i18n.Catalog {
	if tr.LangCode == "" {
		return i18n.Get(i18n.LangEN)
	}
	return tr
}

func resolveWeightFn(fn func(string) float64) func(string) float64 {
	if fn != nil {
		return fn
	}
	return domain.DefaultWeightForCategory
}

// SplitArgs splits a command line into tokens, supporting single and double quoted segments.
func SplitArgs(input string) []string {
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

// ResolveSubjectCasing returns the canonical casing of an existing subject if matched case-insensitively.
func ResolveSubjectCasing(raw string, subjects []string) string {
	raw = strings.TrimSpace(raw)
	for _, s := range subjects {
		if strings.EqualFold(s, raw) {
			return s
		}
	}
	return raw
}

// ParseRelativeDate parses today/tomorrow/+Nd/+Nw, EN/RU weekday names (e.g. mon, fri, пн, пятница,
// в среду, на пт, next mon), or YYYY-MM-DD into a YYYY-MM-DD string relative to now in now.Location().
func ParseRelativeDate(tok string, now time.Time) (string, bool) {
	localNow := resolveNow(now)
	loc := localNow.Location()
	if loc == nil {
		loc = time.Local
	}
	base := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	low := strings.ToLower(strings.TrimSpace(tok))
	switch low {
	case "today", "сегодня":
		return base.Format("2006-01-02"), true
	case "tomorrow", "tmrw", "завтра":
		return base.AddDate(0, 0, 1).Format("2006-01-02"), true
	}
	if strings.HasPrefix(low, "+") && (strings.HasSuffix(low, "d") || strings.HasSuffix(low, "д")) {
		numStr := strings.TrimSuffix(strings.TrimSuffix(low[1:], "d"), "д")
		if days, err := strconv.Atoi(numStr); err == nil && days >= 0 && days <= 365 {
			return base.AddDate(0, 0, days).Format("2006-01-02"), true
		}
	}
	if strings.HasPrefix(low, "+") && (strings.HasSuffix(low, "w") || strings.HasSuffix(low, "н")) {
		numStr := strings.TrimSuffix(strings.TrimSuffix(low[1:], "w"), "н")
		if weeks, err := strconv.Atoi(numStr); err == nil && weeks >= 0 && weeks <= 52 {
			return base.AddDate(0, 0, weeks*7).Format("2006-01-02"), true
		}
	}
	if _, err := time.ParseInLocation("2006-01-02", low, loc); err == nil {
		return low, true
	}
	// Strip optional Russian/English leading prepositions ("на ", "в ", "next ").
	clean := low
	for _, pref := range []string{"на ", "в ", "во ", "next "} {
		if strings.HasPrefix(clean, pref) {
			clean = strings.TrimSpace(strings.TrimPrefix(clean, pref))
			break
		}
	}
	// Check phrases like "in 2 weeks" / "через 2 недели" / "через неделю".
	switch clean {
	case "через неделю", "in a week", "next week":
		return base.AddDate(0, 0, 7).Format("2006-01-02"), true
	case "через 2 недели", "через две недели", "in 2 weeks", "in two weeks":
		return base.AddDate(0, 0, 14).Format("2006-01-02"), true
	}
	var targetWD time.Weekday
	foundWD := true
	switch clean {
	case "mon", "monday", "пн", "понедельник":
		targetWD = time.Monday
	case "tue", "tues", "tuesday", "вт", "вторник":
		targetWD = time.Tuesday
	case "wed", "wednesday", "ср", "среда", "среду":
		targetWD = time.Wednesday
	case "thu", "thur", "thurs", "thursday", "чт", "четверг":
		targetWD = time.Thursday
	case "fri", "friday", "пт", "пятница", "пятницу":
		targetWD = time.Friday
	case "sat", "saturday", "сб", "суббота", "субботу":
		targetWD = time.Saturday
	case "sun", "sunday", "вс", "воскресенье":
		targetWD = time.Sunday
	default:
		foundWD = false
	}
	if foundWD {
		delta := (int(targetWD) - int(base.Weekday()) + 7) % 7
		if delta == 0 {
			delta = 7 // nearest upcoming occurrence
		}
		return base.AddDate(0, 0, delta).Format("2006-01-02"), true
	}
	return "", false
}

// ParseRelativeDateWithDefault parses raw date syntax, defaulting to now + defaultDays when raw is blank.
func ParseRelativeDateWithDefault(raw string, defaultDays int, now time.Time) (string, error) {
	localNow := resolveNow(now)
	if strings.TrimSpace(raw) == "" {
		return localNow.AddDate(0, 0, defaultDays).Format("2006-01-02"), nil
	}
	if parsed, ok := ParseRelativeDate(raw, localNow); ok {
		return parsed, nil
	}
	return "", fmt.Errorf("invalid date %q (use YYYY-MM-DD, +Nd, today, tomorrow, or blank)", raw)
}

// ParseEstMinutes parses homework duration tokens like "~30m", "~45м", or "~2h".
func ParseEstMinutes(tok string) (int, bool) {
	low := strings.ToLower(strings.TrimSpace(tok))
	if !strings.HasPrefix(low, "~") || len(low) < 2 {
		return 0, false
	}
	body := low[1:]
	if strings.HasSuffix(body, "h") || strings.HasSuffix(body, "ч") {
		num := strings.TrimSuffix(strings.TrimSuffix(body, "h"), "ч")
		if h, err := strconv.Atoi(num); err == nil && h >= 1 && h <= 24 {
			return h * 60, true
		}
		return 0, false
	}
	body = strings.TrimSuffix(strings.TrimSuffix(body, "m"), "м")
	if m, err := strconv.Atoi(body); err == nil && m >= 1 && m <= 1440 {
		return m, true
	}
	return 0, false
}

// ParseWeekday parses EN/RU weekday names or 1..6 into a 0-based weekday index (0=Mon .. 5=Sat).
func ParseWeekday(tok string) (int, bool) {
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

// ParseWeekParity parses EN/RU bi-weekly parity tokens into domain.WeekAll, WeekOdd, or WeekEven.
func ParseWeekParity(tok string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(tok)) {
	case "", "0", "all", "every", "все", "обе":
		return domain.WeekAll, true
	case "1", "odd", "num", "numerator", "числ", "числитель", "неч", "нечетная":
		return domain.WeekOdd, true
	case "2", "even", "den", "denominator", "знам", "знаменатель", "чет", "четная":
		return domain.WeekEven, true
	default:
		return domain.WeekAll, false
	}
}

func isGeneralStudySubject(subj string, tr i18n.Catalog) bool {
	return strings.EqualFold(subj, tr.Focus.GeneralSubj) ||
		strings.EqualFold(subj, "General Study") ||
		strings.EqualFold(subj, "Общая учеба")
}

func normalizeVerb(tok string) string {
	v := strings.TrimPrefix(tok, ":")
	v = strings.TrimPrefix(v, "/")
	if at := strings.IndexByte(v, '@'); at > 0 {
		v = v[:at]
	}
	return strings.ToLower(v)
}

func hasWeightPrefix(low string) bool {
	return strings.HasPrefix(low, "x") || strings.HasPrefix(low, "×") || strings.HasPrefix(low, "х")
}

// Parse parses a space-separated quick command (TUI Command Palette or Telegram slash-command).
// It returns (cmd, hintOrError, ok). When ok is false and hintOrError is non-empty,
// the input started with a known quick-command verb but was incomplete or invalid.
func Parse(raw string, opts Options) (Command, string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return Command{}, "", false
	}
	tokens := SplitArgs(trimmed)
	if len(tokens) == 0 {
		return Command{}, "", false
	}

	tr := resolveCatalog(opts.Catalog)
	now := resolveNow(opts.Now)
	scale := domain.NormalizeGradingScale(opts.GradingScale)
	weightFn := resolveWeightFn(opts.WeightForCategory)
	defaultKind := strings.TrimSpace(opts.DefaultExamKind)
	if defaultKind == "" {
		defaultKind = tr.Nav.DefaultKind
	}

	verb := normalizeVerb(tokens[0])
	hasSpace := strings.ContainsAny(trimmed, " \t")

	switch verb {
	case "add", "grade", "оценка":
		if !opts.AllowBareVerb && !hasSpace && len(tokens) == 1 {
			return Command{}, "", false
		}
		if len(tokens) < 3 {
			return Command{}, tr.Palette.HintGrade, false
		}
		subj := ResolveSubjectCasing(tokens[1], opts.Subjects)
		if subj == "" {
			return Command{}, tr.Palette.HintGrade, false
		}
		if tokens[2] == "!" || strings.EqualFold(tokens[2], "remark") || strings.EqualFold(tokens[2], "замечание") {
			if len(tokens) < 4 {
				return Command{}, tr.Palette.HintRem, false
			}
			text := strings.TrimSpace(strings.Join(tokens[3:], " "))
			if text == "" {
				return Command{}, tr.Palette.HintRem, false
			}
			return Command{
				Kind:    KindRemark,
				Subject: subj,
				Text:    text,
				Preview: fmt.Sprintf("[!] %s — %s", subj, text),
			}, "", true
		}

		val100, okVal := domain.ParseGradeValue(tokens[2], scale)
		if !okVal {
			errMsg := fmt.Sprintf(tr.Errors.GradeRangeFmt, domain.FormatScaleRange(scale))
			return Command{}, errMsg + " • " + tr.Palette.HintGrade, false
		}

		weight := 1.0
		explicitWeight := false
		category := domain.GradeCatNone
		draft := false
		var commentParts []string

		for _, tok := range tokens[3:] {
			if len(commentParts) == 0 {
				low := strings.ToLower(tok)
				if !explicitWeight && hasWeightPrefix(low) {
					wStr := strings.ReplaceAll(strings.TrimLeft(low, "x×х"), ",", ".")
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
				if !draft && (low == "draft" || low == "~" || low == "черновик" || low == "черн") {
					draft = true
					continue
				}
			}
			commentParts = append(commentParts, tok)
		}

		if !explicitWeight && category != domain.GradeCatNone {
			if defW := weightFn(category); defW > 0 {
				weight = defW
			}
		}

		comment := strings.Join(commentParts, " ")
		preview := fmt.Sprintf("+ %s: %s (×%s)", subj, domain.FormatGradeValue(val100, scale), domain.FormatWeight(weight))
		if category != domain.GradeCatNone {
			preview += " [" + tr.FormatGradeCategoryShort(category) + "]"
		}
		if draft {
			preview += " [~]"
		}
		if comment != "" {
			preview += " — " + comment
		}

		return Command{
			Kind:     KindGrade,
			Subject:  subj,
			Value100: val100,
			Weight:   weight,
			Category: category,
			Draft:    draft,
			Text:     comment,
			Preview:  preview,
		}, "", true

	case "hw", "дз":
		if !opts.AllowBareVerb && !hasSpace && len(tokens) == 1 {
			return Command{}, "", false
		}
		if len(tokens) < 3 {
			return Command{}, tr.Palette.HintHW, false
		}
		subj := ResolveSubjectCasing(tokens[1], opts.Subjects)
		if subj == "" {
			return Command{}, tr.Palette.HintHW, false
		}
		dueDate := now.AddDate(0, 0, 1).Format("2006-01-02")
		dueExplicit := false
		priority := false
		recurrence := domain.RecurrenceNone
		estMin := 0
		var tags []string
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
				if estMin == 0 {
					if m, okEst := ParseEstMinutes(tok); okEst {
						estMin = m
						continue
					}
				}
				if strings.HasPrefix(tok, "#") && len(tok) > 1 {
					tags = append(tags, tok[1:])
					continue
				}
				if !dueExplicit {
					if parsedDate, ok := ParseRelativeDate(tok, now); ok {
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
			return Command{}, tr.Palette.HintHW, false
		}
		tags = domain.NormalizeTags(tags)

		var badges strings.Builder
		if priority {
			badges.WriteString(" [!]")
		}
		if recurrence != domain.RecurrenceNone {
			badges.WriteString(" [")
			badges.WriteString(tr.RecurrenceShort(recurrence))
			badges.WriteByte(']')
		}
		if estMin > 0 {
			badges.WriteString(" [~")
			badges.WriteString(tr.FormatDuration(estMin))
			badges.WriteByte(']')
		}
		for _, tg := range tags {
			badges.WriteString(" #")
			badges.WriteString(tg)
		}
		return Command{
			Kind:       KindHW,
			Subject:    subj,
			DueDate:    dueDate,
			Priority:   priority,
			Recurrence: recurrence,
			EstMinutes: estMin,
			Tags:       tags,
			Text:       task,
			Preview:    fmt.Sprintf("+ %s %s%s (%s): %s", tr.Dash.QueueTagHW, subj, badges.String(), dueDate, task),
		}, "", true

	case "exam", "экз", "экзамен":
		if !opts.AllowBareVerb && !hasSpace && len(tokens) == 1 {
			return Command{}, "", false
		}
		if len(tokens) < 3 {
			return Command{}, tr.Palette.HintExam, false
		}
		subj := ResolveSubjectCasing(tokens[1], opts.Subjects)
		if subj == "" {
			return Command{}, tr.Palette.HintExam, false
		}
		exDate := now.AddDate(0, 0, 7).Format("2006-01-02")
		dateExplicit := false
		exKind := defaultKind
		kindExplicit := false
		room := ""
		var titleParts []string

		for _, tok := range tokens[2:] {
			if len(titleParts) == 0 {
				low := strings.ToLower(tok)
				if !dateExplicit {
					if parsedDate, ok := ParseRelativeDate(tok, now); ok {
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
			return Command{}, tr.Palette.HintExam, false
		}
		preview := fmt.Sprintf("+ [%s] %s (%s): %s", exKind, subj, exDate, title)
		if room != "" {
			preview += fmt.Sprintf(" (%s %s)", tr.Dash.RoomShort, room)
		}
		return Command{
			Kind:     KindExam,
			Subject:  subj,
			DueDate:  exDate,
			ExamKind: exKind,
			Room:     room,
			Text:     title,
			Preview:  preview,
		}, "", true

	case "lesson", "урок":
		if !opts.AllowBareVerb && !hasSpace && len(tokens) == 1 {
			return Command{}, "", false
		}
		if len(tokens) < 4 {
			return Command{}, tr.Palette.HintLesson, false
		}
		dayIdx, okDay := ParseWeekday(tokens[1])
		if !okDay {
			return Command{}, tr.Palette.HintLesson, false
		}
		parsedTime, errT := time.Parse("15:04", strings.TrimSpace(tokens[2]))
		if errT != nil {
			return Command{}, tr.Errors.TimeFormat + " • " + tr.Palette.HintLesson, false
		}
		startStr := parsedTime.Format("15:04")
		subj := ResolveSubjectCasing(tokens[3], opts.Subjects)
		if subj == "" {
			return Command{}, tr.Palette.HintLesson, false
		}
		parity := domain.WeekAll
		paritySet := false
		var roomParts []string
		for _, tok := range tokens[4:] {
			if !paritySet && len(roomParts) == 0 {
				if p, ok := ParseWeekParity(tok); ok {
					parity = p
					paritySet = true
					continue
				}
			}
			roomParts = append(roomParts, tok)
		}
		room := strings.TrimSpace(strings.Join(roomParts, " "))
		preview := fmt.Sprintf("+ %s %s %s", tr.Nav.ShortWeekdays[dayIdx], startStr, subj)
		if parity != domain.WeekAll {
			preview += fmt.Sprintf(" [%s]", tr.Schedule.WeekParityShort[parity])
		}
		if room != "" {
			preview += fmt.Sprintf(" (%s %s)", tr.Dash.RoomShort, room)
		}
		return Command{
			Kind:       KindLesson,
			Day:        dayIdx,
			StartTime:  startStr,
			Subject:    subj,
			WeekParity: parity,
			Room:       room,
			Preview:    preview,
		}, "", true

	case "rem", "remark", "замечание", "!":
		if !opts.AllowBareVerb && !hasSpace && len(tokens) == 1 {
			return Command{}, "", false
		}
		if len(tokens) < 3 {
			return Command{}, tr.Palette.HintRem, false
		}
		subj := ResolveSubjectCasing(tokens[1], opts.Subjects)
		text := strings.TrimSpace(strings.Join(tokens[2:], " "))
		if subj == "" || text == "" {
			return Command{}, tr.Palette.HintRem, false
		}
		return Command{
			Kind:    KindRemark,
			Subject: subj,
			Text:    text,
			Preview: fmt.Sprintf("[!] %s — %s", subj, text),
		}, "", true

	case "att", "attend", "пропуск":
		if !opts.AllowBareVerb && !hasSpace && len(tokens) == 1 {
			return Command{}, "", false
		}
		if len(tokens) < 3 {
			return Command{}, tr.Palette.HintAtt, false
		}
		subj := ResolveSubjectCasing(tokens[1], opts.Subjects)
		if subj == "" {
			return Command{}, tr.Palette.HintAtt, false
		}
		attKind, ok := domain.ParseAttendanceKind(tokens[2])
		if !ok {
			return Command{}, tr.Attendance.ErrKind + " • " + tr.Palette.HintAtt, false
		}
		lessons := 1
		reasonIdx := 3
		if len(tokens) >= 4 {
			if n, err := strconv.Atoi(tokens[3]); err == nil {
				if n < 1 || n > 10 {
					return Command{}, tr.Attendance.ErrLessons, false
				}
				lessons = n
				reasonIdx = 4
			}
		}
		reason := ""
		if reasonIdx < len(tokens) {
			reason = strings.TrimSpace(strings.Join(tokens[reasonIdx:], " "))
		}
		preview := fmt.Sprintf("+ [%s ×%d] %s", tr.FormatAttendanceShort(attKind), lessons, subj)
		if reason != "" {
			preview += " — " + reason
		}
		return Command{
			Kind:    KindAttendance,
			Subject: subj,
			AttKind: attKind,
			Lessons: lessons,
			Text:    reason,
			Preview: preview,
		}, "", true

	case "study", "focus", "фокус":
		if !opts.AllowBareVerb && !hasSpace && len(tokens) == 1 {
			return Command{}, "", false
		}
		if len(tokens) < 3 {
			return Command{}, tr.Palette.HintStudy, false
		}
		subj := ResolveSubjectCasing(tokens[1], opts.Subjects)
		mins, err := strconv.Atoi(tokens[2])
		if subj == "" || err != nil || mins < 1 || mins > 600 {
			return Command{}, tr.Errors.MinutesRange + " • " + tr.Palette.HintStudy, false
		}
		if isGeneralStudySubject(subj, tr) {
			subj = ""
		}
		notes := ""
		if len(tokens) >= 4 {
			notes = strings.TrimSpace(strings.Join(tokens[3:], " "))
		}
		preview := fmt.Sprintf("+ ⏱ %s %s", tr.FormatDuration(mins), tr.FormatStudySubject(subj))
		if notes != "" {
			preview += " — " + notes
		}
		return Command{
			Kind:    KindStudy,
			Subject: subj,
			Minutes: mins,
			Text:    notes,
			Preview: preview,
		}, "", true
	}

	return Command{}, "", false
}

// ── Colon-delimited CLI parsers (unified with Command) ───────────────────────

func parseDraftFlag(token string, emptyComment bool) (draft bool, matched bool) {
	switch strings.ToLower(strings.TrimSpace(token)) {
	case "draft", "true", "yes", "да", "черновик":
		return true, true
	case "false", "no", "нет":
		return false, true
	case "1":
		if emptyComment {
			return true, true
		}
		return false, false
	case "0":
		if emptyComment {
			return false, true
		}
		return false, false
	default:
		return false, false
	}
}

func extractCommentCategory(comment string) (cat, cleaned string) {
	comment = strings.TrimSpace(comment)
	if !strings.HasPrefix(comment, "@") {
		return domain.GradeCatNone, comment
	}
	spaceIdx := strings.IndexAny(comment, " \t")
	var tag, rest string
	if spaceIdx < 0 {
		tag = comment[1:]
	} else {
		tag = comment[1:spaceIdx]
		rest = strings.TrimSpace(comment[spaceIdx+1:])
	}
	norm := domain.NormalizeGradeCategory(tag)
	if norm == domain.GradeCatNone {
		return domain.GradeCatNone, comment
	}
	return norm, rest
}

// ParseCLIGrade parses `-quick-grade "Subject:Value[:Weight[:[@cat ]Comment[:draft]]]"` or `"Subject:!:Text"`.
func ParseCLIGrade(spec string, opts Options) (Command, error) {
	weightFn := resolveWeightFn(opts.WeightForCategory)
	scale := domain.NormalizeGradingScale(opts.GradingScale)

	parts := strings.SplitN(spec, ":", 4)
	if len(parts) < 2 {
		return Command{}, fmt.Errorf("expected format \"Subject:Value[:Weight[:Comment[:draft]]]\" or \"Subject:!:Remark text\"")
	}
	subject := ResolveSubjectCasing(parts[0], opts.Subjects)
	if subject == "" {
		return Command{}, fmt.Errorf("subject name cannot be empty")
	}

	valToken := strings.TrimSpace(parts[1])
	if valToken == "!" || strings.EqualFold(valToken, "remark") || strings.EqualFold(valToken, "замечание") {
		rest := strings.SplitN(spec, ":", 3)
		if len(rest) < 3 || strings.TrimSpace(rest[2]) == "" {
			return Command{}, fmt.Errorf("remark requires text: \"Subject:!:Remark text\"")
		}
		return Command{
			Kind:    KindRemark,
			Subject: subject,
			Weight:  1.0,
			Text:    strings.TrimSpace(rest[2]),
		}, nil
	}

	val100, okVal := domain.ParseGradeValue(valToken, scale)
	if !okVal {
		return Command{}, fmt.Errorf("grade value %q is outside active scale %s (%s) or '!' for remark",
			valToken, scale, domain.FormatScaleRange(scale))
	}

	weight := 1.0
	explicitWeight := false
	if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
		wStr := strings.ReplaceAll(strings.TrimSpace(parts[2]), ",", ".")
		w, parseErr := strconv.ParseFloat(wStr, 64)
		if parseErr != nil || w < domain.MinWeight || w > domain.MaxWeight {
			return Command{}, fmt.Errorf("weight must be between %.1f and %.1f", domain.MinWeight, domain.MaxWeight)
		}
		weight = domain.NormalizeWeight(w)
		explicitWeight = true
	}

	var comment string
	var draft bool
	if len(parts) == 4 {
		rest := parts[3]
		if lastColon := strings.LastIndex(rest, ":"); lastColon >= 0 {
			prefix := strings.TrimSpace(rest[:lastColon])
			tail := rest[lastColon+1:]
			if flagVal, ok := parseDraftFlag(tail, prefix == ""); ok {
				comment = prefix
				draft = flagVal
			} else {
				comment = strings.TrimSpace(rest)
			}
		} else {
			comment = strings.TrimSpace(rest)
		}
	}

	category, comment := extractCommentCategory(comment)
	if !explicitWeight && category != domain.GradeCatNone {
		if defW := weightFn(category); defW > 0 {
			weight = defW
		}
	}

	return Command{
		Kind:     KindGrade,
		Subject:  subject,
		Value100: val100,
		Weight:   weight,
		Category: category,
		Draft:    draft,
		Text:     comment,
	}, nil
}

// ParseCLIHW parses `-add-hw "Subject:[DueDate|+Nd|today|tomorrow]:[! ][@weekly ][~30m ][#tag ]Task"`.
func ParseCLIHW(spec string, opts Options) (Command, error) {
	now := resolveNow(opts.Now)
	parts := strings.SplitN(spec, ":", 3)
	if len(parts) < 3 {
		return Command{}, fmt.Errorf("expected format \"Subject:[DueDate|+Nd|today|tomorrow]:[! ][@weekly ][~30m ][#tag ]Task\"")
	}
	subject := ResolveSubjectCasing(parts[0], opts.Subjects)
	if subject == "" {
		return Command{}, fmt.Errorf("subject name cannot be empty")
	}
	dueStr, err := ParseRelativeDateWithDefault(parts[1], 1, now)
	if err != nil {
		return Command{}, err
	}

	rest := strings.TrimSpace(parts[2])
	priority := false
	recurrence := domain.RecurrenceNone
	estMin := 0
	var tags []string
	for {
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			break
		}
		tok := fields[0]
		if !priority && tok == "!" {
			priority = true
			rest = strings.TrimSpace(strings.TrimPrefix(rest, tok))
			continue
		}
		if recurrence == domain.RecurrenceNone && strings.HasPrefix(tok, "@") && len(tok) > 1 {
			if rec := domain.NormalizeRecurrence(tok[1:]); rec != domain.RecurrenceNone {
				recurrence = rec
				rest = strings.TrimSpace(strings.TrimPrefix(rest, tok))
				continue
			}
		}
		if estMin == 0 {
			if m, okEst := ParseEstMinutes(tok); okEst {
				estMin = m
				rest = strings.TrimSpace(strings.TrimPrefix(rest, tok))
				continue
			}
		}
		if strings.HasPrefix(tok, "#") && len(tok) > 1 {
			tags = append(tags, tok[1:])
			rest = strings.TrimSpace(strings.TrimPrefix(rest, tok))
			continue
		}
		break
	}
	if rest == "" {
		return Command{}, fmt.Errorf("homework task description cannot be empty")
	}
	return Command{
		Kind:       KindHW,
		Subject:    subject,
		DueDate:    dueStr,
		Priority:   priority,
		Recurrence: recurrence,
		EstMinutes: estMin,
		Tags:       domain.NormalizeTags(tags),
		Text:       rest,
	}, nil
}

// ParseCLIExam parses `-add-exam "Subject:[Date|+Nd|today|tomorrow]:[Kind]:[room:Room ]Title"`.
func ParseCLIExam(spec string, opts Options) (Command, error) {
	now := resolveNow(opts.Now)
	tr := resolveCatalog(opts.Catalog)
	defaultKind := strings.TrimSpace(opts.DefaultExamKind)
	if defaultKind == "" {
		defaultKind = tr.Nav.DefaultKind
	}

	parts := strings.SplitN(spec, ":", 4)
	if len(parts) < 4 {
		return Command{}, fmt.Errorf("expected format \"Subject:[Date|+Nd|today|tomorrow]:[Kind]:[room:Room ]Title\"")
	}
	subject := ResolveSubjectCasing(parts[0], opts.Subjects)
	if subject == "" {
		return Command{}, fmt.Errorf("subject name cannot be empty")
	}
	dateStr, err := ParseRelativeDateWithDefault(parts[1], 7, now)
	if err != nil {
		return Command{}, err
	}
	kind := strings.TrimSpace(parts[2])
	if kind == "" {
		kind = defaultKind
	}

	rest := strings.TrimSpace(parts[3])
	room := ""
	if fields := strings.Fields(rest); len(fields) > 0 {
		first := fields[0]
		low := strings.ToLower(first)
		if strings.HasPrefix(low, "room:") && len(first) > 5 {
			room = strings.TrimSpace(first[5:])
			rest = strings.TrimSpace(strings.TrimPrefix(rest, first))
		} else if strings.HasPrefix(low, "каб:") && len([]rune(first)) > 4 {
			room = strings.TrimSpace(string([]rune(first)[4:]))
			rest = strings.TrimSpace(strings.TrimPrefix(rest, first))
		}
	}
	if rest == "" {
		return Command{}, fmt.Errorf("exam title cannot be empty")
	}
	return Command{
		Kind:     KindExam,
		Subject:  subject,
		DueDate:  dateStr,
		ExamKind: kind,
		Room:     room,
		Text:     rest,
	}, nil
}

// ParseCLIStudy parses `-log-study "Subject:Minutes[:Notes]"`.
func ParseCLIStudy(spec string, opts Options) (Command, error) {
	tr := resolveCatalog(opts.Catalog)
	parts := strings.SplitN(spec, ":", 3)
	if len(parts) < 2 {
		return Command{}, fmt.Errorf("expected format \"Subject:Minutes[:Notes]\"")
	}
	subject := ResolveSubjectCasing(parts[0], opts.Subjects)
	if subject == "" {
		return Command{}, fmt.Errorf("subject name cannot be empty")
	}
	if isGeneralStudySubject(subject, tr) {
		subject = ""
	}
	minutes, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil || minutes < 1 || minutes > 600 {
		return Command{}, fmt.Errorf("minutes must be an integer from 1 to 600")
	}
	notes := ""
	if len(parts) == 3 {
		notes = strings.TrimSpace(parts[2])
	}
	return Command{
		Kind:    KindStudy,
		Subject: subject,
		Minutes: minutes,
		Text:    notes,
	}, nil
}

// ParseCLIAttendance parses `-log-attendance "Subject:Kind[:Lessons[:Reason]]"`.
func ParseCLIAttendance(spec string, opts Options) (Command, error) {
	parts := strings.SplitN(spec, ":", 4)
	if len(parts) < 2 {
		return Command{}, fmt.Errorf("expected format \"Subject:Kind[:Lessons[:Reason]]\" (kind: absent/excused/sick/late)")
	}
	subject := ResolveSubjectCasing(parts[0], opts.Subjects)
	if subject == "" {
		return Command{}, fmt.Errorf("subject name cannot be empty")
	}
	kind, ok := domain.ParseAttendanceKind(parts[1])
	if !ok {
		return Command{}, fmt.Errorf("unknown attendance kind %q (use absent, excused, sick, or late)", strings.TrimSpace(parts[1]))
	}
	lessons := 1
	if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
		n, parseErr := strconv.Atoi(strings.TrimSpace(parts[2]))
		if parseErr != nil || n < 1 || n > 10 {
			return Command{}, fmt.Errorf("lessons must be an integer from 1 to 10")
		}
		lessons = n
	}
	reason := ""
	if len(parts) == 4 {
		reason = strings.TrimSpace(parts[3])
	}
	return Command{
		Kind:    KindAttendance,
		Subject: subject,
		AttKind: kind,
		Lessons: lessons,
		Text:    reason,
	}, nil
}

// ResolveTargetPeriod determines the canonical (academicYear, period) that Apply will write to.
func ResolveTargetPeriod(d *domain.Diary, opts ApplyOptions) (year string, period int) {
	now := resolveNow(opts.Now)
	year = d.ActiveYear()
	if strings.TrimSpace(opts.AcademicYear) != "" {
		year = domain.NormalizeAcademicYear(opts.AcademicYear, now)
	}
	yc := d.YearConfigFor(year)
	period = opts.Period
	if period < 1 || period > yc.PeriodCount() {
		period = d.PeriodForDate(year, now)
	}
	return year, period
}

// FormatStatus returns the localized confirmation message for a Command.
func FormatStatus(cmd Command, gradingScale string, tr i18n.Catalog) string {
	tr = resolveCatalog(tr)
	scale := domain.NormalizeGradingScale(gradingScale)
	switch cmd.Kind {
	case KindGrade:
		return fmt.Sprintf(tr.Grades.StatusAdded, domain.FormatGradeValue(cmd.Value100, scale), domain.FormatWeight(cmd.Weight), cmd.Subject)
	case KindRemark:
		return fmt.Sprintf(tr.Grades.StatusRemarkAdded, cmd.Subject)
	case KindHW:
		return fmt.Sprintf(tr.Homework.StatusAdded, cmd.Subject)
	case KindExam:
		return fmt.Sprintf(tr.Status.ExamAdded, cmd.Text, cmd.DueDate)
	case KindLesson:
		return fmt.Sprintf(tr.Schedule.StatusAdded, cmd.Subject, tr.Nav.Weekdays[cmd.Day])
	case KindAttendance:
		return fmt.Sprintf(tr.Attendance.StatusAdded, tr.FormatAttendanceKind(cmd.AttKind), cmd.Lessons, cmd.Subject)
	case KindStudy:
		return fmt.Sprintf(tr.Focus.StatusLogged, cmd.Minutes, tr.FormatStudySubject(cmd.Subject))
	default:
		return ""
	}
}

// Apply executes cmd against d and returns the created record ID, resolved period, and localized confirmation status.
func Apply(d *domain.Diary, cmd Command, opts ApplyOptions) ApplyResult {
	now := resolveNow(opts.Now)
	tr := resolveCatalog(opts.Catalog)

	year := d.ActiveYear()
	if strings.TrimSpace(opts.AcademicYear) != "" {
		year = d.EnsureAcademicYear(opts.AcademicYear, now)
	}
	yc := d.YearConfigFor(year)
	p := opts.Period
	if p < 1 || p > yc.PeriodCount() {
		p = d.PeriodForDate(year, now)
	}

	res := ApplyResult{
		Kind:          cmd.Kind,
		Day:           cmd.Day,
		Period:        p,
		StatusMessage: FormatStatus(cmd, yc.GradingScale, tr),
	}

	switch cmd.Kind {
	case KindGrade:
		res.ID = d.AddGrade(domain.GradeInput{
			AcademicYear: year,
			Subject:      cmd.Subject,
			Value100:     cmd.Value100,
			Weight:       cmd.Weight,
			Period:       p,
			Category:     cmd.Category,
			Comment:      cmd.Text,
			Draft:        cmd.Draft,
			Date:         now,
		}, now)

	case KindRemark:
		res.ID = d.AddRemark(domain.RemarkInput{
			AcademicYear: year,
			Subject:      cmd.Subject,
			Period:       p,
			Text:         cmd.Text,
			Date:         now,
		}, now)

	case KindHW:
		res.ID = d.AddHomework(domain.HomeworkInput{
			AcademicYear: year,
			Subject:      cmd.Subject,
			Task:         cmd.Text,
			DueDate:      cmd.DueDate,
			Priority:     cmd.Priority,
			Recurrence:   cmd.Recurrence,
			EstMinutes:   cmd.EstMinutes,
			Tags:         cmd.Tags,
		}, now)

	case KindExam:
		res.ID = d.AddExam(domain.ExamInput{
			AcademicYear: year,
			Subject:      cmd.Subject,
			Title:        cmd.Text,
			Kind:         cmd.ExamKind,
			Date:         cmd.DueDate,
			Room:         cmd.Room,
		}, now)

	case KindLesson:
		res.ID = d.AddLesson(domain.LessonInput{
			AcademicYear: year,
			Day:          cmd.Day,
			StartTime:    cmd.StartTime,
			Subject:      cmd.Subject,
			Room:         cmd.Room,
			WeekParity:   cmd.WeekParity,
		}, now)

	case KindAttendance:
		res.ID = d.AddAttendance(domain.AttendanceInput{
			AcademicYear: year,
			Subject:      cmd.Subject,
			Kind:         cmd.AttKind,
			Lessons:      cmd.Lessons,
			Period:       p,
			Reason:       cmd.Text,
			Date:         now,
		}, now)

	case KindStudy:
		res.ID = d.AddStudySession(domain.StudySessionInput{
			AcademicYear: year,
			Subject:      cmd.Subject,
			Minutes:      cmd.Minutes,
			Notes:        cmd.Text,
			CompletedAt:  now,
		}, now)
	}

	return res
}
