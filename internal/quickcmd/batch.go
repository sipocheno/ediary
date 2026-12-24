package quickcmd

import (
	"strings"
)

// BatchItem holds one successfully parsed line from ParseBatch.
type BatchItem struct {
	Line    int     `json:"line"`
	Raw     string  `json:"raw"`
	Command Command `json:"command"`
	Preview string  `json:"preview"`
}

// BatchError reports a parse error on a specific 1-based input line.
type BatchError struct {
	Line    int    `json:"line"`
	Raw     string `json:"raw"`
	Message string `json:"message"`
}

// BatchPreview summarizes a multi-line quick-add batch before committing changes.
type BatchPreview struct {
	ParsedItems []BatchItem  `json:"parsed_items"`
	Errors      []BatchError `json:"errors,omitempty"`
}

// ParseBatch parses a multi-line block of quick-add commands (skipping blank lines and # comments)
// and returns structured previews plus line-numbered errors.
func ParseBatch(text string, opts Options) BatchPreview {
	out := BatchPreview{
		ParsedItems: []BatchItem{},
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for idx, raw := range lines {
		lineNum := idx + 1
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		// Strip leading bullet markers (e.g. copied from Telegram/school chat).
		for _, bullet := range []string{"- ", "* ", "• "} {
			if strings.HasPrefix(trimmed, bullet) {
				trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, bullet))
				break
			}
		}
		if trimmed == "" {
			continue
		}
		cmd, hint, ok := Parse(trimmed, opts)
		if !ok {
			msg := hint
			if msg == "" {
				msg = "unrecognized command verb (use add/hw/exam/lesson/rem/att/study)"
			}
			out.Errors = append(out.Errors, BatchError{
				Line:    lineNum,
				Raw:     trimmed,
				Message: msg,
			})
			continue
		}
		out.ParsedItems = append(out.ParsedItems, BatchItem{
			Line:    lineNum,
			Raw:     trimmed,
			Command: cmd,
			Preview: cmd.Preview,
		})
	}
	return out
}
