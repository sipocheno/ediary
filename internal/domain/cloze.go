package domain

import (
	"regexp"
	"strconv"
	"strings"
)

// ClozeSegment represents either plain literal text or a {{answer}} / {{answer::hint}} cloze deletion.
type ClozeSegment struct {
	Text    string
	Answer  string
	Hint    string
	IsCloze bool
	Index   int // 1-based index for cloze segments, 0 for plain text
}

var ankiClozePrefixRe = regexp.MustCompile(`^c\d+::`)

// HasCloze reports whether text contains at least one valid non-empty {{...}} cloze deletion.
func HasCloze(text string) bool {
	for _, seg := range ParseCloze(text) {
		if seg.IsCloze {
			return true
		}
	}
	return false
}

// ParseCloze splits text into ordered plain-text and cloze segments.
// Empty ({{}}), whitespace-only ({{   }}), or unclosed ({{abc) braces are kept as literal text.
// Anki syntax {{c1::answer}} and {{c1::answer::hint}} are transparently accepted.
func ParseCloze(text string) []ClozeSegment {
	if text == "" {
		return nil
	}
	if !strings.Contains(text, "{{") {
		return []ClozeSegment{{Text: text}}
	}

	var out []ClozeSegment
	appendLiteral := func(lit string) {
		if lit == "" {
			return
		}
		if len(out) > 0 && !out[len(out)-1].IsCloze {
			out[len(out)-1].Text += lit
			return
		}
		out = append(out, ClozeSegment{Text: lit})
	}

	idx := 0
	pos := 0
	for pos < len(text) {
		openRel := strings.Index(text[pos:], "{{")
		if openRel < 0 {
			appendLiteral(text[pos:])
			break
		}
		open := pos + openRel
		appendLiteral(text[pos:open])

		innerStart := open + 2
		closeRel := strings.Index(text[innerStart:], "}}")
		if closeRel < 0 {
			// Unclosed "{{" — treat the remainder as literal text.
			appendLiteral(text[open:])
			break
		}
		closeIdx := innerStart + closeRel
		rawToken := text[open : closeIdx+2]
		inner := text[innerStart:closeIdx]

		// Handle malformed nested opening inside an unclosed token, e.g. "{{broken {{ok}}".
		if nested := strings.LastIndex(inner, "{{"); nested >= 0 {
			appendLiteral(text[open : innerStart+nested])
			pos = innerStart + nested
			continue
		}

		// Strip optional Anki cloze marker (e.g. "c1::").
		cleaned := ankiClozePrefixRe.ReplaceAllString(inner, "")
		ans := cleaned
		hint := ""
		if sep := strings.Index(cleaned, "::"); sep >= 0 {
			ans = cleaned[:sep]
			hint = strings.TrimSpace(cleaned[sep+2:])
		}
		ans = strings.TrimSpace(ans)
		if ans == "" {
			appendLiteral(rawToken)
			pos = closeIdx + 2
			continue
		}

		idx++
		out = append(out, ClozeSegment{
			Text:    rawToken,
			Answer:  ans,
			Hint:    hint,
			IsCloze: true,
			Index:   idx,
		})
		pos = closeIdx + 2
	}
	return out
}

// RenderClozeMasked renders cloze deletions as [...] or [hint].
func RenderClozeMasked(text string) string {
	segs := ParseCloze(text)
	if len(segs) == 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(len(text))
	for _, seg := range segs {
		if !seg.IsCloze {
			b.WriteString(seg.Text)
			continue
		}
		if seg.Hint != "" {
			b.WriteByte('[')
			b.WriteString(seg.Hint)
			b.WriteByte(']')
		} else {
			b.WriteString("[...]")
		}
	}
	return b.String()
}

// RenderClozeRevealed renders cloze deletions with their answers revealed inline.
func RenderClozeRevealed(text string) string {
	segs := ParseCloze(text)
	if len(segs) == 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(len(text))
	for _, seg := range segs {
		if !seg.IsCloze {
			b.WriteString(seg.Text)
			continue
		}
		b.WriteString(seg.Answer)
	}
	return b.String()
}

// ExtractClozeAnswers returns all cloze answers in order.
func ExtractClozeAnswers(text string) []string {
	var out []string
	for _, seg := range ParseCloze(text) {
		if seg.IsCloze {
			out = append(out, seg.Answer)
		}
	}
	return out
}

// NormalizeAnkiCloze converts Anki cloze syntax {{c1::answer}} / {{c2::answer::hint}}
// into ediary's canonical {{answer}} / {{answer::hint}} syntax.
func NormalizeAnkiCloze(text string) string {
	if !strings.Contains(text, "{{") {
		return text
	}
	segs := ParseCloze(text)
	if len(segs) == 0 {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	for _, seg := range segs {
		if !seg.IsCloze {
			b.WriteString(seg.Text)
			continue
		}
		b.WriteString("{{")
		b.WriteString(seg.Answer)
		if seg.Hint != "" {
			b.WriteString("::")
			b.WriteString(seg.Hint)
		}
		b.WriteString("}}")
	}
	return b.String()
}

// FormatAnkiCloze converts ediary {{answer}} / {{answer::hint}} deletions into
// Anki numbered cloze syntax {{c1::answer}} / {{c2::answer::hint}}.
func FormatAnkiCloze(text string) string {
	if !strings.Contains(text, "{{") {
		return text
	}
	segs := ParseCloze(text)
	if len(segs) == 0 {
		return text
	}
	var b strings.Builder
	b.Grow(len(text) + 8)
	n := 0
	for _, seg := range segs {
		if !seg.IsCloze {
			b.WriteString(seg.Text)
			continue
		}
		n++
		b.WriteString("{{c")
		b.WriteString(strconv.Itoa(n))
		b.WriteString("::")
		b.WriteString(seg.Answer)
		if seg.Hint != "" {
			b.WriteString("::")
			b.WriteString(seg.Hint)
		}
		b.WriteString("}}")
	}
	return b.String()
}
