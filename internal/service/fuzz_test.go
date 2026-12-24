package service

import (
	"testing"
	"time"

	"ediary/internal/domain"
)

func FuzzImportCards(f *testing.F) {
	seeds := []struct {
		fmt  string
		data string
	}{
		{"tsv", "Q1\tA1\ttag1 tag2\tMath\n{{c1::H2O}}\tWater\n"},
		{"tsv", "\t\t\nonlyone\nbad\\t\\n\trow"},
		{"md", "## Physics\nQ: F = ?\nA: ma\n\nEnergy :: mc^2\n\nLight speed is {{c}}\n"},
		{"md", "Q: без ответа\n## \n:: empty\n{{}}"},
	}
	for _, s := range seeds {
		f.Add(s.fmt, s.data)
	}
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, format, payload string) {
		if format != "tsv" && format != "md" {
			format = "tsv"
		}
		d := domain.NewEmptyDiary("Fuzz", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
		_, _ = ImportCards(d, format, []byte(payload), "General", now)
	})
}
