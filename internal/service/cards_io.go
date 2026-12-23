package service

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ediary/internal/domain"
)

// CardImportReport summarizes the outcome of importing Anki TSV or Markdown flashcards.
type CardImportReport struct {
	Format       string   `json:"format"`
	Added        int      `json:"added"`
	Skipped      int      `json:"skipped"`
	Errors       int      `json:"errors"`
	ErrorDetails []string `json:"error_details,omitempty"`
}

// DetectCardFormat resolves "tsv" or "md" from an explicit format hint or filename extension.
func DetectCardFormat(formatOrFilename string) string {
	low := strings.ToLower(strings.TrimSpace(formatOrFilename))
	switch {
	case low == "tsv" || low == "anki" || low == "txt" || strings.HasSuffix(low, ".tsv") || strings.HasSuffix(low, ".txt"):
		return "tsv"
	case low == "md" || low == "markdown" || strings.HasSuffix(low, ".md") || strings.HasSuffix(low, ".markdown"):
		return "md"
	}
	switch strings.ToLower(filepath.Ext(low)) {
	case ".tsv", ".txt":
		return "tsv"
	case ".md", ".markdown":
		return "md"
	default:
		return ""
	}
}

func escapeTSVField(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.ReplaceAll(s, "\n", `\n`)
	return strings.TrimSpace(s)
}

func unescapeTSVField(s string) string {
	s = strings.ReplaceAll(s, `\n`, "\n")
	s = strings.ReplaceAll(s, `\t`, "\t")
	return strings.TrimSpace(s)
}

// ExportCardsTSV encodes ReviewCards as an Anki-compatible TSV deck:
// Front\tBack\tTags\tSubject (converting {{ans}} to Anki {{c1::ans}}).
func ExportCardsTSV(cards []domain.ReviewCard) []byte {
	var b strings.Builder
	b.WriteString("#separator:tab\n")
	b.WriteString("#html:false\n")
	b.WriteString("#columns:Front\tBack\tTags\tSubject\n")
	for _, c := range cards {
		front := escapeTSVField(domain.FormatAnkiCloze(c.Prompt))
		back := escapeTSVField(c.Answer)
		tags := strings.Join(domain.NormalizeTags(c.Tags), " ")
		subj := escapeTSVField(c.Subject)
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\n", front, back, tags, subj)
	}
	return []byte(b.String())
}

// ExportCardsMarkdown encodes ReviewCards as clean Markdown flashcards grouped by subject.
func ExportCardsMarkdown(cards []domain.ReviewCard) []byte {
	if len(cards) == 0 {
		return []byte("# Flashcards\n")
	}
	sorted := slices.Clone(cards)
	slices.SortStableFunc(sorted, func(a, b domain.ReviewCard) int {
		if c := strings.Compare(strings.ToLower(a.Subject), strings.ToLower(b.Subject)); c != 0 {
			return c
		}
		return a.ID - b.ID
	})

	var b strings.Builder
	curSubj := ""
	for _, c := range sorted {
		subj := strings.TrimSpace(c.Subject)
		if subj == "" {
			subj = "General"
		}
		if !strings.EqualFold(subj, curSubj) {
			if curSubj != "" {
				b.WriteByte('\n')
			}
			fmt.Fprintf(&b, "## %s\n\n", subj)
			curSubj = subj
		}
		prompt := strings.TrimSpace(c.Prompt)
		ans := strings.TrimSpace(c.Answer)
		if ans == "" && domain.HasCloze(prompt) {
			fmt.Fprintf(&b, "- %s\n", prompt)
		} else {
			fmt.Fprintf(&b, "Q: %s\nA: %s\n", prompt, ans)
		}
		if len(c.Tags) > 0 {
			fmt.Fprintf(&b, "Tags: %s\n", strings.Join(domain.NormalizeTags(c.Tags), ", "))
		}
		b.WriteByte('\n')
	}
	return []byte(strings.TrimRight(b.String(), "\n") + "\n")
}

// ExportCardsByFormat exports filtered active-year ReviewCards in "tsv" or "md" format.
func ExportCardsByFormat(d *domain.Diary, format, subject, deck string, now time.Time) (data []byte, suggestedName, contentType string, err error) {
	if d == nil {
		return nil, "", "", fmt.Errorf("%w: diary is nil", ErrInvalidInput)
	}
	fmtKey := DetectCardFormat(format)
	if fmtKey == "" {
		return nil, "", "", fmt.Errorf("%w: unsupported card export format %q (use tsv or md)", ErrInvalidInput, format)
	}
	now = resolveNow(now)
	cards := d.BuildCramQueue(domain.CramFilter{Subject: subject, Deck: deck})
	slices.SortFunc(cards, func(a, b domain.ReviewCard) int {
		if c := strings.Compare(strings.ToLower(a.Subject), strings.ToLower(b.Subject)); c != 0 {
			return c
		}
		return a.ID - b.ID
	})
	stamp := now.Format("2006-01-02")
	if fmtKey == "tsv" {
		return ExportCardsTSV(cards), fmt.Sprintf("ediary_cards_%s.tsv", stamp), "text/tab-separated-values; charset=utf-8", nil
	}
	return ExportCardsMarkdown(cards), fmt.Sprintf("ediary_cards_%s.md", stamp), "text/markdown; charset=utf-8", nil
}

type parsedCard struct {
	subject string
	deck    string
	tags    []string
	prompt  string
	answer  string
}

func splitCardTags(raw string) []string {
	raw = strings.ReplaceAll(raw, ",", " ")
	raw = strings.ReplaceAll(raw, ";", " ")
	return domain.NormalizeTags(strings.Fields(raw))
}

// ImportCards parses Anki TSV or Markdown flashcards and appends unique cards into d.ActiveYear().
// Deduplication matches (AcademicYear, case-insensitive Subject, normalized Prompt).
func ImportCards(d *domain.Diary, formatOrFilename string, data []byte, defaultSubject string, now time.Time) (CardImportReport, error) {
	if d == nil {
		return CardImportReport{}, fmt.Errorf("%w: diary is nil", ErrInvalidInput)
	}
	now = resolveNow(now)
	fmtKey := DetectCardFormat(formatOrFilename)
	text := strings.TrimPrefix(string(data), "\xEF\xBB\xBF")
	if fmtKey == "" {
		if strings.Contains(text, "\t") {
			fmtKey = "tsv"
		} else {
			fmtKey = "md"
		}
	}
	defaultSubj := strings.TrimSpace(defaultSubject)
	if defaultSubj == "" {
		defaultSubj = "General"
	}

	var (
		parsed []parsedCard
		rep    = CardImportReport{Format: fmtKey}
	)
	if fmtKey == "tsv" {
		parsed, rep = parseAnkiTSV(text, defaultSubj)
	} else {
		parsed, rep = parseMarkdownFlashcards(text, defaultSubj)
	}

	year := d.ActiveYear()
	type dedupKey struct {
		subjLow string
		prompt  string
	}
	existing := make(map[dedupKey]struct{}, len(d.ReviewCards))
	for _, rc := range d.ReviewCards {
		if rc.AcademicYear != year {
			continue
		}
		existing[dedupKey{
			subjLow: strings.ToLower(strings.TrimSpace(rc.Subject)),
			prompt:  domain.NormalizeCardPromptKey(rc.Prompt),
		}] = struct{}{}
	}

	for _, pc := range parsed {
		subj := strings.TrimSpace(pc.subject)
		if subj == "" {
			subj = defaultSubj
		}
		prompt := domain.NormalizeAnkiCloze(strings.TrimSpace(pc.prompt))
		if prompt == "" {
			rep.Errors++
			continue
		}
		k := dedupKey{
			subjLow: strings.ToLower(subj),
			prompt:  domain.NormalizeCardPromptKey(prompt),
		}
		if _, dup := existing[k]; dup {
			rep.Skipped++
			continue
		}
		id := d.AddReviewCard(domain.ReviewCardInput{
			AcademicYear: year,
			Subject:      subj,
			Deck:         strings.TrimSpace(pc.deck),
			Tags:         pc.tags,
			Prompt:       prompt,
			Answer:       strings.TrimSpace(pc.answer),
		}, now)
		if id > 0 {
			existing[k] = struct{}{}
			rep.Added++
		} else {
			rep.Errors++
		}
	}
	return rep, nil
}

func parseAnkiTSV(text, defaultSubj string) ([]parsedCard, CardImportReport) {
	rep := CardImportReport{Format: "tsv"}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var out []parsedCard
	for i, rawLine := range lines {
		line := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(strings.TrimRight(rawLine, "\r"), "\t")
		if len(cols) < 2 {
			// Single-column cloze card is allowed; otherwise report error.
			only := unescapeTSVField(cols[0])
			if domain.HasCloze(only) {
				out = append(out, parsedCard{
					subject: defaultSubj,
					prompt:  domain.NormalizeAnkiCloze(only),
				})
				continue
			}
			rep.Errors++
			if len(rep.ErrorDetails) < 10 {
				rep.ErrorDetails = append(rep.ErrorDetails, fmt.Sprintf("line %d: expected at least 2 tab-separated columns", i+1))
			}
			continue
		}
		front := domain.NormalizeAnkiCloze(unescapeTSVField(cols[0]))
		back := unescapeTSVField(cols[1])
		if front == "" {
			rep.Errors++
			if len(rep.ErrorDetails) < 10 {
				rep.ErrorDetails = append(rep.ErrorDetails, fmt.Sprintf("line %d: empty front field", i+1))
			}
			continue
		}
		// Skip header row if literally "Front\tBack".
		if i == 0 && strings.EqualFold(front, "Front") && strings.EqualFold(back, "Back") {
			continue
		}
		var tags []string
		if len(cols) >= 3 {
			tags = splitCardTags(unescapeTSVField(cols[2]))
		}
		subj := defaultSubj
		if len(cols) >= 4 {
			if s := unescapeTSVField(cols[3]); s != "" {
				subj = s
			}
		}
		out = append(out, parsedCard{
			subject: subj,
			tags:    tags,
			prompt:  front,
			answer:  back,
		})
	}
	return out, rep
}

func parseMarkdownFlashcards(text, defaultSubj string) ([]parsedCard, CardImportReport) {
	rep := CardImportReport{Format: "md"}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	curSubj := defaultSubj
	curDeck := ""

	var (
		out      []parsedCard
		inQA     bool
		qaPrompt strings.Builder
		qaAnswer strings.Builder
		qaTags   []string
		readingA bool
	)

	flushQA := func() {
		if !inQA {
			return
		}
		p := strings.TrimSpace(qaPrompt.String())
		a := strings.TrimSpace(qaAnswer.String())
		if p != "" {
			out = append(out, parsedCard{
				subject: curSubj,
				deck:    curDeck,
				tags:    qaTags,
				prompt:  domain.NormalizeAnkiCloze(p),
				answer:  a,
			})
		} else {
			rep.Errors++
		}
		inQA = false
		readingA = false
		qaPrompt.Reset()
		qaAnswer.Reset()
		qaTags = nil
	}

	for _, raw := range lines {
		trimmed := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if trimmed == "" {
			if inQA && readingA {
				flushQA()
			}
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			flushQA()
			curSubj = strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			if curSubj == "" {
				curSubj = defaultSubj
			}
			continue
		}
		if strings.HasPrefix(trimmed, "# ") {
			flushQA()
			continue
		}
		if low := strings.ToLower(trimmed); strings.HasPrefix(low, "deck:") {
			flushQA()
			curDeck = strings.TrimSpace(trimmed[5:])
			continue
		}
		if low := strings.ToLower(trimmed); strings.HasPrefix(low, "tags:") {
			tags := splitCardTags(trimmed[5:])
			if inQA {
				qaTags = append(qaTags, tags...)
			} else if len(out) > 0 {
				out[len(out)-1].tags = domain.NormalizeTags(append(out[len(out)-1].tags, tags...))
			}
			continue
		}
		if strings.HasPrefix(trimmed, "Q:") || strings.HasPrefix(trimmed, "q:") {
			flushQA()
			inQA = true
			readingA = false
			qaPrompt.WriteString(strings.TrimSpace(trimmed[2:]))
			continue
		}
		if inQA && (strings.HasPrefix(trimmed, "A:") || strings.HasPrefix(trimmed, "a:")) {
			readingA = true
			qaAnswer.WriteString(strings.TrimSpace(trimmed[2:]))
			continue
		}
		if inQA {
			if readingA {
				if qaAnswer.Len() > 0 {
					qaAnswer.WriteByte('\n')
				}
				qaAnswer.WriteString(trimmed)
			} else {
				if qaPrompt.Len() > 0 {
					qaPrompt.WriteByte('\n')
				}
				qaPrompt.WriteString(trimmed)
			}
			continue
		}

		// Single-line markdown formats: "- Front :: Back", "Front :: Back", or "- {{cloze}}".
		body := trimmed
		if strings.HasPrefix(body, "- ") || strings.HasPrefix(body, "* ") {
			body = strings.TrimSpace(body[2:])
		}
		if sep := strings.Index(body, " :: "); sep >= 0 {
			front := domain.NormalizeAnkiCloze(strings.TrimSpace(body[:sep]))
			back := strings.TrimSpace(body[sep+4:])
			if front != "" {
				out = append(out, parsedCard{
					subject: curSubj,
					deck:    curDeck,
					prompt:  front,
					answer:  back,
				})
			} else {
				rep.Errors++
			}
			continue
		}
		if domain.HasCloze(body) {
			out = append(out, parsedCard{
				subject: curSubj,
				deck:    curDeck,
				prompt:  domain.NormalizeAnkiCloze(body),
			})
			continue
		}
	}
	flushQA()
	return out, rep
}
