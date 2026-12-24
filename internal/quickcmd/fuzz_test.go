package quickcmd

import (
	"testing"
	"time"
)

func FuzzParseAndBatch(f *testing.F) {
	seeds := []string{
		"hw Math Solve 1..5 due tomorrow",
		"дз Физика §12 на пт ! ~45m #lab",
		"g Math 5 x2 test",
		"оц Русский 4+ вес 1.5",
		"ex CS Midterm in 2 weeks",
		"focus Math 25m",
		"hw Math A\nhw Physics B due mon\ninvalid line\n\ndз История §3 через 2 недели",
		`hw "Quoted Subject" "Multi word task" due next mon`,
	}
	for _, s := range seeds {
		f.Add(s)
	}
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	opts := Options{Now: now, GradingScale: "5"}
	f.Fuzz(func(t *testing.T, input string) {
		_, _, _ = Parse(input, opts)
		_, _ = ParseRelativeDate(input, now)
		_ = SplitArgs(input)
		_ = ParseBatch(input, opts)
	})
}
