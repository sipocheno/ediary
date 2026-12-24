package quickcmd

import (
	"testing"
	"time"
)

func TestWeekdayRelativeDatesAndParseBatch(t *testing.T) {
	// Monday 2026-10-12 in UTC+3
	loc := time.FixedZone("UTC+3", 3*3600)
	now := time.Date(2026, 10, 12, 10, 0, 0, 0, loc)

	cases := []struct {
		tok  string
		want string
	}{
		{"fri", "2026-10-16"},
		{"пт", "2026-10-16"},
		{"на пт", "2026-10-16"},
		{"в среду", "2026-10-14"},
		{"next mon", "2026-10-19"},
		{"+2w", "2026-10-26"},
		{"через 2 недели", "2026-10-26"},
		{"in 2 weeks", "2026-10-26"},
	}
	for _, tc := range cases {
		got, ok := ParseRelativeDate(tc.tok, now)
		if !ok || got != tc.want {
			t.Fatalf("ParseRelativeDate(%q) = (%q, %v), want (%q, true)", tc.tok, got, ok, tc.want)
		}
	}

	batch := `
# Comment line

- hw Math +2d Problem set #1
• hw Physics tomorrow Lab report
bad command without verb
`
	prev := ParseBatch(batch, Options{GradingScale: "5", Now: now, AllowBareVerb: true})
	if len(prev.ParsedItems) != 2 {
		t.Fatalf("expected 2 parsed items, got %d (%+v)", len(prev.ParsedItems), prev)
	}
	if len(prev.Errors) != 1 || prev.Errors[0].Line != 6 {
		t.Fatalf("expected 1 error on line 6, got %+v", prev.Errors)
	}
}
