package domain

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ParsedSubtask represents a single checklist item suggested by ParseHomeworkText.
type ParsedSubtask struct {
	Title      string `json:"title"`
	EstMinutes int    `json:"est_minutes,omitzero"`
}

// ParsedAssessment represents an upcoming test, exam, quiz, dictation, or lab detected in homework text.
type ParsedAssessment struct {
	Kind      string `json:"kind"`       // "control", "quiz", "essay", "lab"
	KindLabel string `json:"kind_label"` // Human-friendly Russian label (also mapped in UI by kind)
	Title     string `json:"title"`
	Subject   string `json:"subject,omitempty"`
	DueDate   string `json:"due_date,omitempty"`
	Topic     string `json:"topic,omitempty"`
	Matched   string `json:"matched,omitempty"`
}

// HomeworkParseResult contains structured suggestions extracted offline from raw homework text.
type HomeworkParseResult struct {
	SuggestedSubtasks   []ParsedSubtask   `json:"suggested_subtasks,omitempty"`
	SuggestedEstMinutes int               `json:"suggested_est_minutes,omitzero"`
	DetectedAssessment  *ParsedAssessment `json:"detected_assessment,omitempty"`
}

const (
	AssessmentKindControl = "control"
	AssessmentKindQuiz    = "quiz"
	AssessmentKindEssay   = "essay"
	AssessmentKindLab     = "lab"
)

// ExamKindForAssessment returns the localized Exam.Kind label stored in Diary.Exams.
func ExamKindForAssessment(kind string, ru bool) string {
	switch kind {
	case AssessmentKindControl:
		if ru {
			return "Контрольная работа"
		}
		return "Control work"
	case AssessmentKindQuiz:
		if ru {
			return "Самостоятельная / Тест"
		}
		return "Quiz / Test"
	case AssessmentKindEssay:
		if ru {
			return "Диктант / Сочинение"
		}
		return "Dictation / Essay"
	case AssessmentKindLab:
		if ru {
			return "Зачёт / Лабораторная"
		}
		return "Lab / Oral exam"
	default:
		if ru {
			return "Проверочная работа"
		}
		return "Test"
	}
}

var (
	reURL           = regexp.MustCompile(`https?://[^\s<>"')\]};]+`)
	reHWHeader      = regexp.MustCompile(`(?i)^\s*(?:домашнее\s+задание|д\s*[./]\s*з\.?|дз|homework|h\s*/\s*w|hw)\s*[:–—-]+\s*`)
	reNumberedItem  = regexp.MustCompile(`(?m)(?:^|[\s;])(\d{1,2})[.)]\s*`)
	reBulletPrefix  = regexp.MustCompile(`^\s*(?:[-–—•*·▪◦|+]+|\d{1,2}[.)])\s*`)
	reDecimalDot    = regexp.MustCompile(`(\d)\.(\d)`)
	reEllipsis      = regexp.MustCompile(`\.{2,}`)
	reMultiSpace    = regexp.MustCompile(`[ \t]{2,}`)
	reTrailDangling = regexp.MustCompile(`(?i)[\s,;:–—-]+(?:и|а|но|или|также|ещё|еще|плюс|потом|затем|далее|and|also|plus|then|finally)?[\s,;:–—-]*$`)
	reLeadDangling  = regexp.MustCompile(`(?i)^[\s,;:–—-]+(?:и|а|но|или|также|ещё|еще|плюс|потом|затем|далее|and|also|plus|then|finally)\s+`)
	reLeadConjWord  = regexp.MustCompile(`(?i)^(?:и|а|но|или|также|ещё|еще|потом|затем|далее|and|also|then)\s+`)
	reParenGroup    = regexp.MustCompile(`\([^()]{1,120}\)`)
	reNewListStart  = regexp.MustCompile(`^\s*(?:[-–—•*·▪◦]|\d{1,2}[.)])\s*`)
	reSubjectPrefix = regexp.MustCompile(`^[\p{Lu}][\p{L}\s-]{2,28}:\s+`)
	reActionLead    = regexp.MustCompile(`(?i)^(?:прочитать|читать|прочтите|ответить|отвечать|пересказ(?:ать|ывать)?|выучить|заучить|учить|повторить|подготовиться|подготовка|решить|выполнить|сделать|написать|составить|выписать|перевести|принести|взять|не\s+забыть|подписать|посмотреть|посмотри|пройти|доделать|закончить|разобрать|изучить|оформить|начертить|построить|заполнить|подчеркнуть|найти|вычислить|записать|вклеить|read|answer|memorize|learn|review|prepare|solve|complete|write|translate|bring|watch|draw|sketch|finish|study|outline)\b`)

	// School abbreviations whose periods must not trigger sentence splits (multi-dot forms first).
	reSchoolAbbr = regexp.MustCompile(`(?i)(?:^|[\s(])(т\.д\.|т\.п\.|к\.р\.|с\.р\.|л\.р\.|р\.о\.|упр\.|стр\.|пар\.|глав\.|гл\.|зад\.|рис\.|табл\.|см\.|обр\.|искл\.|ед\.|мн\.|вып\.|лаб\.|раб\.|кл\.|дз\.|с\.|п\.|ч\.|в\.|г\.|р\.|ex\.|pp\.|ch\.|fig\.|tab\.|no\.|sec\.|dr\.|mr\.|mrs\.|p\.)`)

	// Semantic action boundaries inside a single run-on string (RE2 \b is ASCII-only, so match Cyrillic explicitly).
	// Requires comma or coordinating conjunction so trailing modifiers like "§ 12, стр. 45 читать" stay intact.
	reActionStart = regexp.MustCompile(`(?i)(?:,\s+|\s+(?:и|а\s+также|также|ещё|еще|плюс|потом|затем)\s+)(прочитать|читать|прочтите|ответить|отвечать|пересказ(?:ать|ывать)?|выучить|заучить|учить|повторить|подготовиться|подготовка|решить|выполнить|сделать|написать|составить|выписать|перевести|принести|взять|не\s+забыть|подписать|посмотреть|посмотри|пройти|доделать|закончить|разобрать|изучить|оформить|начертить|построить|заполнить|подчеркнуть|найти|вычислить|записать|вклеить|read|answer|memorize|learn\s+by\s+heart|review|prepare\s+for|solve|complete|write|translate|bring|watch|draw|sketch|fill\s+in|finish|study|outline)(?:$|[\s,;:.!?()])`)

	// Negative patterns that indicate past work, error correction, or notebook logistics (never a future assessment).
	reNegativeAssessment = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(?:(?:сделать|выполнить|провести)\s+)?работ[ауеыой]\s+над\s+ошибками(?:\s+(?:по|в|после)\s+(?:контрольн\p{L}*|к/р|к\.р\.?|самостоятельн\p{L}*|с/р|с\.р\.?|проверочн\p{L}*|диктант\p{L}*|тест\p{L}*|лаб(?:\.|ораторн\p{L}*)?|л/р|зач[её]т\p{L}*|изложен\p{L}*|сочинен\p{L}*))?`),
		regexp.MustCompile(`(?i)(?:^|[\s,;.(])(?:р/о|р\.\s*о\.)(?:\s+(?:по|в|после)\s+(?:контрольн\p{L}*|к/р|к\.р\.?|самостоятельн\p{L}*|с/р|с\.р\.?|проверочн\p{L}*|диктант\p{L}*|тест\p{L}*|лаб(?:\.|ораторн\p{L}*)?|л/р|зач[её]т\p{L}*|изложен\p{L}*|сочинен\p{L}*))?(?:$|[\s,;.)])`),
		regexp.MustCompile(`(?i)после\s+(?:контрольн\p{L}*|к/р|к\.р\.?|самостоятельн\p{L}*|с/р|с\.р\.?|проверочн\p{L}*|диктант\p{L}*|тест\p{L}*|тестирован\p{L}*|лаб(?:\.|ораторн\p{L}*)?|л/р|зач[её]т\p{L}*|изложен\p{L}*|сочинен\p{L}*|эссе|впр|мцко|пробник\p{L}*)`),
		regexp.MustCompile(`(?i)(?:исправ(?:ить|ьте|ление)|переписать|анализ|разбор)\s+(?:ошибок\s+(?:в|по)\s+)?(?:контрольн\p{L}*|к/р|к\.р\.?|самостоятельн\p{L}*|с/р|с\.р\.?|проверочн\p{L}*|диктант\p{L}*|тест\p{L}*|лаб(?:\.|ораторн\p{L}*)?|л/р|зач[её]т\p{L}*)`),
		regexp.MustCompile(`(?i)ошибк[иа]\s+(?:в|из|по)\s+(?:контрольн\p{L}*|к/р|к\.р\.?|самостоятельн\p{L}*|с/р|с\.р\.?|проверочн\p{L}*|диктант\p{L}*|тест\p{L}*|лаб(?:\.|ораторн\p{L}*)?|л/р)`),
		regexp.MustCompile(`(?i)(?:подписать|проверить|сдать|принести|обернуть|завести)\s+тетрад[ьию](?:\s+для\s+(?:контрольн\p{L}*|к/р|к\.р\.?|самостоятельн\p{L}*|с/р|с\.р\.?|лаб(?:\.|ораторн\p{L}*)?|л/р|проверочн\p{L}*|работ\p{L}*))?`),
		regexp.MustCompile(`(?i)тетрад[ьию]\s+для\s+(?:контрольн\p{L}*|к/р|к\.р\.?|самостоятельн\p{L}*|с/р|с\.р\.?|лаб(?:\.|ораторн\p{L}*)?|л/р|проверочн\p{L}*)`),
		regexp.MustCompile(`(?i)\bafter\s+(?:the\s+)?(?:test|exam|quiz|midterm|lab|essay|dictation)\b`),
		regexp.MustCompile(`(?i)\b(?:error\s+correction|corrections?\s+(?:for|from|of)|submit\s+notebook|sign\s+notebook|check\s+notebook|notebook\s+for\s+(?:tests|exams|labs))\b`),
		regexp.MustCompile(`(?i)\b(?:fix|correct)\s+(?:the\s+)?(?:test|exam|quiz|lab)\b`),
	}

	// Positive assessment patterns ordered by specificity.
	assessmentPatterns = []struct {
		kind string
		re   *regexp.Regexp
	}{
		{
			kind: AssessmentKindControl,
			re:   regexp.MustCompile(`(?i)(?:(?:^|[\s,;.(«"])(?:к/р|к\.р\.?|впр|мцко)(?:$|[\s,;.)»"!:])|контрольн\p{L}*|итогов\p{L}*\s+(?:тест\p{L}*|работ\p{L}*|проверочн\p{L}*)|административн\p{L}*\s+работ\p{L}*|пробник\p{L}*|пробн\p{L}*\s+экзамен\p{L}*|\b(?:midterm|final\s+(?:test|exam)|exam)\b)`),
		},
		{
			kind: AssessmentKindLab,
			re:   regexp.MustCompile(`(?i)(?:(?:^|[\s,;.(«"])(?:л/р|л\.р\.?)(?:$|[\s,;.)»"!:])|зач[её]т\p{L}*|коллоквиум\p{L}*|лабораторн\p{L}*\s+работ\p{L}*|лаб\.\s*работ\p{L}*|практическ\p{L}*\s+работ\p{L}*|защит\p{L}*\s+проект\p{L}*|\b(?:lab\s+work|laboratory\s+work|colloquium)\b)`),
		},
		{
			kind: AssessmentKindEssay,
			re:   regexp.MustCompile(`(?i)(?:диктант\p{L}*|изложен\p{L}*|сочинен\p{L}*|эссе|\b(?:dictation|essay)\b)`),
		},
		{
			kind: AssessmentKindQuiz,
			re:   regexp.MustCompile(`(?i)(?:(?:^|[\s,;.(«"])(?:с/р|с\.р\.?)(?:$|[\s,;.)»"!:])|самостоятельн\p{L}*|проверочн\p{L}*|тест\s+по\s+тем\p{L}*|мини-?тест\p{L}*|тестирован\p{L}*|\bquiz\b)`),
		},
	}

	reTopicQuoted = regexp.MustCompile(`(?i)(?:по\s+тем[еы]|по\s+разделу|по\s+главе|on\s+topic|on\s+chapter)[:\s]*[«"“]([^»"”]{2,80})[»"”]`)
	reTopicPlain  = regexp.MustCompile(`(?i)(?:по\s+тем[еы]|по\s+разделу|по\s+главе|по\s+параграф(?:у|ам)|по\s+§|on\s+topic|on\s+chapter)[:\s]+([^.;\n!?]{2,70})`)
)

type textMasker struct {
	tokens []string
}

func (m *textMasker) mask(s string) string {
	const prefix = "\x00M"
	const suffix = "M\x00"
	replace := func(val string) string {
		idx := len(m.tokens)
		m.tokens = append(m.tokens, val)
		return prefix + itoaSmall(idx) + suffix
	}

	// 1. URLs first so dots, semicolons, and parens inside URLs stay intact.
	s = reURL.ReplaceAllStringFunc(s, replace)
	// 2. Parenthetical clarifications like (а, б, в) or (1-3).
	s = reParenGroup.ReplaceAllStringFunc(s, replace)
	// 3. Ellipses and decimals.
	s = reEllipsis.ReplaceAllStringFunc(s, replace)
	s = reDecimalDot.ReplaceAllStringFunc(s, replace)
	// 4. Common school abbreviations with dots.
	s = reSchoolAbbr.ReplaceAllStringFunc(s, func(match string) string {
		if len(match) > 0 && (match[0] == ' ' || match[0] == '\t' || match[0] == '\n' || match[0] == '(') {
			return match[:1] + replace(match[1:])
		}
		return replace(match)
	})
	return s
}

func (m *textMasker) unmask(s string) string {
	for i := len(m.tokens) - 1; i >= 0; i-- {
		ph := "\x00M" + itoaSmall(i) + "M\x00"
		s = strings.ReplaceAll(s, ph, m.tokens[i])
	}
	return s
}

func itoaSmall(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// ParseHomeworkText deterministically analyzes raw homework text (RU/EN) completely offline,
// returning suggested checklist subtasks, a time estimate, and an optional detected assessment.
func ParseHomeworkText(text, subject, dueDate string) HomeworkParseResult {
	raw := strings.TrimSpace(text)
	if raw == "" {
		return HomeworkParseResult{}
	}

	// Normalize line endings, strip OCR chalkboard header ("Д/з:", "HW:"), and merge soft-wrapped lines.
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	norm = reHWHeader.ReplaceAllString(norm, "")
	norm = mergeWrappedOCRLines(norm)

	var masker textMasker
	masked := masker.mask(norm)

	// Split inline numbered lists like "1. foo 2. bar" or "1) foo 2) bar" onto separate lines.
	// Guard against matching a lone year/number by checking we have at least "1" or "2".
	maskedLines := strings.Split(masked, "\n")
	var stage1 []string
	for _, line := range maskedLines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		// Break inline numbered items only if there are 2+ markers or a marker after text.
		matches := reNumberedItem.FindAllStringIndex(trimmed, -1)
		if len(matches) >= 2 {
			last := 0
			for i, idx := range matches {
				if i > 0 && idx[0] > last {
					part := strings.TrimSpace(trimmed[last:idx[0]])
					if part != "" {
						stage1 = append(stage1, part)
					}
					last = idx[0]
				}
			}
			tail := strings.TrimSpace(trimmed[last:])
			if tail != "" {
				stage1 = append(stage1, tail)
			}
		} else {
			stage1 = append(stage1, trimmed)
		}
	}

	// Split each line by semicolons and unmasked sentence boundaries (". ", "! ", "? ").
	var stage2 []string
	for _, line := range stage1 {
		for _, semi := range strings.Split(line, ";") {
			for _, sent := range splitSentences(semi) {
				sent = strings.TrimSpace(sent)
				if sent != "" {
					stage2 = append(stage2, sent)
				}
			}
		}
	}

	// Split single run-on sentences at clear action-verb boundaries (reading / writing / memorizing / bringing / preparing).
	var stage3 []string
	for _, chunk := range stage2 {
		parts := splitSemanticClauses(chunk)
		stage3 = append(stage3, parts...)
	}

	// Separate standalone trailing/leading URLs when paired with text.
	var stage4 []string
	for _, chunk := range stage3 {
		unmasked := strings.TrimSpace(masker.unmask(chunk))
		if unmasked == "" {
			continue
		}
		urlLocs := reURL.FindAllStringIndex(unmasked, -1)
		if len(urlLocs) == 1 && len(unmasked) > (urlLocs[0][1]-urlLocs[0][0])+12 {
			before := strings.TrimSpace(unmasked[:urlLocs[0][0]])
			u := strings.TrimSpace(unmasked[urlLocs[0][0]:urlLocs[0][1]])
			after := strings.TrimSpace(unmasked[urlLocs[0][1]:])
			if urlLocs[0][1] == len(unmasked) || after == "" || strings.HasPrefix(after, ".") {
				before = cleanSubtaskText(before)
				if before != "" {
					stage4 = append(stage4, before)
				}
				stage4 = append(stage4, u)
				continue
			}
		}
		stage4 = append(stage4, unmasked)
	}

	// Final cleanup, deduplication, capitalization, and time estimation.
	seen := make(map[string]struct{}, len(stage4))
	subtasks := make([]ParsedSubtask, 0, len(stage4))
	totalEst := 0
	for _, item := range stage4 {
		cleaned := cleanSubtaskText(item)
		if cleaned == "" {
			continue
		}
		// Skip lone punctuation or ultra-short garbage fragments (except URLs/numbers like "§5").
		if utf8.RuneCountInString(cleaned) < 2 {
			continue
		}
		key := strings.ToLower(cleaned)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		est := estimateSubtaskMinutes(cleaned)
		totalEst += est
		subtasks = append(subtasks, ParsedSubtask{
			Title:      capitalizeFirst(cleaned),
			EstMinutes: est,
		})
	}

	res := HomeworkParseResult{}
	// Anti-noise: never suggest a pointless 1-item checklist.
	if len(subtasks) >= 2 {
		res.SuggestedSubtasks = subtasks
		res.SuggestedEstMinutes = clampEstimate(totalEst)
	} else {
		est := estimateSubtaskMinutes(raw)
		if est > 0 {
			res.SuggestedEstMinutes = clampEstimate(est)
		}
	}

	res.DetectedAssessment = detectAssessment(raw, subject, dueDate)
	return res
}

func mergeWrappedOCRLines(text string) string {
	rawLines := strings.Split(text, "\n")
	merged := make([]string, 0, len(rawLines))
	for _, raw := range rawLines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		// Replace OCR pipe artifacts around list items.
		line = strings.Trim(line, "|")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(merged) == 0 {
			merged = append(merged, line)
			continue
		}
		prev := merged[len(merged)-1]
		prevEndsClause := strings.HasSuffix(prev, ";") || strings.HasSuffix(prev, ".") || strings.HasSuffix(prev, "!") || strings.HasSuffix(prev, "?")
		isNewItem := reNewListStart.MatchString(line) || reSubjectPrefix.MatchString(line)
		isContinuation := strings.HasPrefix(line, "(") ||
			reLeadConjWord.MatchString(line) ||
			(!isNewItem && !prevEndsClause && !reActionLead.MatchString(line) && startsLowerOrDigit(line))
		if isContinuation && !isNewItem {
			merged[len(merged)-1] = strings.TrimSpace(prev) + " " + line
			continue
		}
		merged = append(merged, line)
	}
	return strings.Join(merged, "\n")
}

func startsLowerOrDigit(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLower(r) || unicode.IsDigit(r)
}

func splitSentences(s string) []string {
	var out []string
	start := 0
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '.' || r == '!' || r == '?' {
			// Split when followed by whitespace and a non-whitespace start of next clause.
			if i+1 < len(runes) && (runes[i+1] == ' ' || runes[i+1] == '\t') {
				nextIdx := i + 1
				for nextIdx < len(runes) && (runes[nextIdx] == ' ' || runes[nextIdx] == '\t') {
					nextIdx++
				}
				if nextIdx < len(runes) {
					// Avoid splitting on standalone single-letter initials like "А. С. Пушкин".
					if r == '.' && i > start && unicode.IsUpper(runes[i-1]) && (i-1 == start || !unicode.IsLetter(runes[i-2])) {
						continue
					}
					part := string(runes[start : i+1])
					// Avoid splitting when the period ends a short 1-digit list marker at start ("1.").
					trimmedPart := strings.TrimSpace(part)
					if r == '.' && len(trimmedPart) <= 3 && isAllDigits(strings.TrimSuffix(trimmedPart, ".")) {
						continue
					}
					out = append(out, strings.TrimSpace(part))
					start = nextIdx
					i = nextIdx - 1
				}
			}
		}
	}
	tail := strings.TrimSpace(string(runes[start:]))
	if tail != "" {
		out = append(out, tail)
	}
	return out
}

func splitSemanticClauses(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	// Strip leading bullet/number before inspecting action clauses.
	s = reBulletPrefix.ReplaceAllString(s, "")
	matches := reActionStart.FindAllStringSubmatchIndex(s, -1)
	if len(matches) == 0 {
		return []string{s}
	}
	var out []string
	last := 0
	for _, m := range matches {
		// m[2] is the start of the action verb itself.
		verbStart := m[2]
		if verbStart <= last {
			continue
		}
		prefix := strings.TrimSpace(s[last:m[0]])
		prefix = cleanSubtaskText(prefix)
		// Only split if the left-hand side already looks like a real task (not just "Не забудьте").
		if utf8.RuneCountInString(prefix) >= 4 && !isWeakLeadIn(prefix) {
			out = append(out, prefix)
			last = verbStart
		}
	}
	tail := strings.TrimSpace(s[last:])
	if tail != "" {
		out = append(out, tail)
	}
	if len(out) == 0 {
		return []string{s}
	}
	return out
}

func isWeakLeadIn(s string) bool {
	lo := strings.ToLower(strings.TrimSpace(s))
	switch lo {
	case "надо", "нужно", "необходимо", "дома", "к уроку", "на завтра", "задание", "дз", "д/з", "обязательно", "please", "also", "homework":
		return true
	default:
		return false
	}
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func cleanSubtaskText(s string) string {
	s = strings.TrimSpace(s)
	s = reBulletPrefix.ReplaceAllString(s, "")
	// Keep URLs completely untouched after stripping surrounding whitespace.
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return strings.TrimRight(s, ".,;:")
	}
	s = reMultiSpace.ReplaceAllString(s, " ")
	s = reLeadDangling.ReplaceAllString(s, "")
	// Trim trailing punctuation unless it closes a known abbreviation or parenthesis.
	s = strings.TrimRight(s, ";,")
	s = reTrailDangling.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	// Strip a trailing lone period (while preserving short abbreviations like "т.д.").
	if strings.HasSuffix(s, ".") && !strings.HasSuffix(strings.ToLower(s), "т.д.") && !strings.HasSuffix(strings.ToLower(s), "т.п.") {
		s = strings.TrimSuffix(s, ".")
	}
	return strings.TrimSpace(s)
}

func capitalizeFirst(s string) string {
	if s == "" || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError && size == 0 {
		return s
	}
	if unicode.IsLetter(r) && unicode.IsLower(r) {
		return string(unicode.ToUpper(r)) + s[size:]
	}
	return s
}

func estimateSubtaskMinutes(s string) int {
	lo := strings.ToLower(s)
	if strings.HasPrefix(lo, "http://") || strings.HasPrefix(lo, "https://") {
		return 10
	}
	switch {
	case containsAny(lo, "сочинен", "эссе", "реферат", "доклад", "проект", "презентац", "изложен", "essay", "report", "project", "presentation"):
		return 45
	case containsAny(lo, "подготов", "к/р", "к.р.", "контрольн", "зачёт", "зачет", "экзамен", "впр", "мцко", "пробник", "prepare", "midterm", "final exam", "final test"):
		return 30
	case containsAny(lo, "лабораторн", "л/р", "практическ", "lab work", "laboratory"):
		return 25
	case containsAny(lo, "выучить", "наизусть", "заучить", "пересказ", "стих", "memorize", "learn by heart", "recite"):
		return 20
	case containsAny(lo, "прочитать", "читать", "прочтите", "§", "параграф", "пар.", "стр.", "глав", "гл.", "read", "chapter"):
		return 15
	case containsAny(lo, "принести", "взять", "подписать", "обернуть", "bring"):
		return 5
	case containsAny(lo, "упр.", "№", "зад.", "задач", "номер", "решить", "написать", "составить", "выписать", "перевести", "сделать", "выполнить", "exercise", "problem", "solve", "write", "translate"):
		return 10
	default:
		return 10
	}
}

func containsAny(s string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}

func clampEstimate(minTotal int) int {
	if minTotal <= 0 {
		return 0
	}
	if minTotal < 10 {
		return 10
	}
	if minTotal > 180 {
		return 180
	}
	return minTotal
}

func detectAssessment(raw, subject, dueDate string) *ParsedAssessment {
	// Strip URLs so paths like /quiz or /exam never trigger false positives.
	stripped := reURL.ReplaceAllString(strings.ReplaceAll(raw, "\r\n", "\n"), " ")
	// Mask abbreviations (like к.р. / с.р. / р.о.) before splitting sentences.
	var masker textMasker
	masked := masker.mask(stripped)
	// Split on newlines and sentence boundaries so negative phrasing in one sentence
	// never hides a real upcoming assessment in another sentence.
	segments := strings.FieldsFunc(masked, func(r rune) bool {
		return r == '\n' || r == ';'
	})
	var expanded []string
	for _, seg := range segments {
		for _, sent := range splitSentences(seg) {
			expanded = append(expanded, masker.unmask(sent))
		}
	}

	for _, seg := range expanded {
		cleaned := seg
		for _, neg := range reNegativeAssessment {
			cleaned = neg.ReplaceAllString(cleaned, " ")
		}
		cleaned = strings.TrimSpace(reMultiSpace.ReplaceAllString(cleaned, " "))
		if cleaned == "" {
			continue
		}
		for _, pat := range assessmentPatterns {
			m := pat.re.FindString(cleaned)
			if m == "" {
				continue
			}
			topic := extractTopic(cleaned)
			label := ExamKindForAssessment(pat.kind, true)
			title := label
			if topic != "" {
				title = label + ": " + topic
			}
			return &ParsedAssessment{
				Kind:      pat.kind,
				KindLabel: label,
				Title:     title,
				Subject:   strings.TrimSpace(subject),
				DueDate:   strings.TrimSpace(dueDate),
				Topic:     topic,
				Matched:   strings.TrimSpace(m),
			}
		}
	}
	return nil
}

func extractTopic(s string) string {
	if m := reTopicQuoted.FindStringSubmatch(s); len(m) >= 2 {
		return truncateTopic(m[1])
	}
	if m := reTopicPlain.FindStringSubmatch(s); len(m) >= 2 {
		raw := strings.TrimSpace(m[1])
		// Strip trailing parenthetical reminders or "на оценку".
		raw = strings.TrimRight(raw, ".,;:!?")
		return truncateTopic(raw)
	}
	return ""
}

func truncateTopic(s string) string {
	s = strings.TrimSpace(s)
	s = reMultiSpace.ReplaceAllString(s, " ")
	s = strings.Trim(s, `«»"'“”.,;:`)
	runes := []rune(s)
	if len(runes) > 80 {
		return strings.TrimSpace(string(runes[:80])) + "…"
	}
	return s
}

// HasMatchingExam checks whether d already has an exam matching (subject, date, kind/title)
// in the active academic year, preventing duplicate 1-click creations.
func (d *Diary) HasMatchingExam(subject, date, kind string) bool {
	year := d.ActiveYear()
	subj := strings.TrimSpace(subject)
	dt := strings.TrimSpace(date)
	kd := strings.TrimSpace(kind)
	for _, ex := range d.Exams {
		if ex.AcademicYear != year {
			continue
		}
		if !strings.EqualFold(ex.Subject, subj) || ex.Date != dt {
			continue
		}
		if kd == "" || strings.EqualFold(ex.Kind, kd) {
			return true
		}
	}
	return false
}
