package domain

import (
	"testing"
)

func FuzzCloze(f *testing.F) {
	seeds := []string{
		"",
		"Plain text",
		"F = {{m*a}}",
		"Water is {{H2O::chemical formula}}",
		"Anki {{c1::answer}} and {{c2::two::hint}}",
		"Broken {{unclosed and {{nested {{ok}}",
		"{{}} {{   }} {{::hint}} {{ans::}}",
		"Кириллица {{ответ::подсказка}} и {{{тройные}}}",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		segs := ParseCloze(input)
		_ = HasCloze(input)
		_ = RenderClozeMasked(input)
		_ = RenderClozeRevealed(input)
		_ = ExtractClozeAnswers(input)
		norm := NormalizeAnkiCloze(input)
		_ = FormatAnkiCloze(norm)
		// Sanity: no cloze segment may have empty answer.
		for _, seg := range segs {
			if seg.IsCloze && seg.Answer == "" {
				t.Fatalf("empty cloze answer for input %q", input)
			}
		}
	})
}

func FuzzParseGradeAllScales(f *testing.F) {
	seeds := []string{"5", "4.5", "4-", "3+", "100", "92.5", "A-", "B+", "2.0", "1,3", "", "NaN", "Inf", "-5", "999"}
	for _, s := range seeds {
		f.Add(s)
	}
	scales := []string{Scale5, Scale10, Scale12, Scale100, ScaleGPA4}
	f.Fuzz(func(t *testing.T, input string) {
		for _, sc := range scales {
			val, ok := ParseGradeValue(input, sc)
			if ok {
				spec := GetScaleSpec(sc)
				if val < spec.Min100 || val > spec.Max100 {
					t.Fatalf("scale %s parsed %q out of range: %d not in [%d,%d]", sc, input, val, spec.Min100, spec.Max100)
				}
				_ = FormatGradeValue(val, sc)
			}
		}
	})
}
