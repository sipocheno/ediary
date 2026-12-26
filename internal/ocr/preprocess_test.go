package ocr

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func makeBoardPNG(bg, fg color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 200, 80))
	for y := range 80 {
		for x := range 200 {
			img.SetRGBA(x, y, bg)
		}
	}
	// Draw crisp chalk strokes representing text lines.
	for x := 20; x < 180; x += 6 {
		for y := 22; y < 34; y++ {
			img.SetRGBA(x, y, fg)
			img.SetRGBA(x+1, y, fg)
		}
		for y := 48; y < 60; y++ {
			img.SetRGBA(x, y, fg)
			img.SetRGBA(x+1, y, fg)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestPreprocessForOCR_DetectsDarkChalkboard(t *testing.T) {
	// Dark green school chalkboard with white chalk text.
	raw := makeBoardPNG(color.RGBA{R: 28, G: 58, B: 42, A: 255}, color.RGBA{R: 235, G: 240, B: 235, A: 255})
	prep, ok := PreprocessForOCR(raw)
	if !ok {
		t.Fatal("expected preprocessing to succeed")
	}
	if !prep.IsDarkBoard {
		t.Fatal("expected dark green chalkboard to be detected as dark board")
	}
	if len(prep.EnhancedPNG) == 0 || len(prep.InvertedPNG) == 0 {
		t.Fatal("expected both enhanced and inverted PNG outputs")
	}
	if prep.Width != 400 || prep.Height != 160 {
		t.Fatalf("expected 2x upscale to 400x160, got %dx%d", prep.Width, prep.Height)
	}
}

func TestPreprocessForOCR_LightPaperSkipsInvert(t *testing.T) {
	raw := makeBoardPNG(color.RGBA{R: 245, G: 244, B: 240, A: 255}, color.RGBA{R: 25, G: 25, B: 28, A: 255})
	prep, ok := PreprocessForOCR(raw)
	if !ok {
		t.Fatal("expected preprocessing to succeed")
	}
	if prep.IsDarkBoard {
		t.Fatal("light paper background should not trigger chalkboard invert")
	}
	if len(prep.InvertedPNG) != 0 {
		t.Fatal("did not expect inverted variant for light document")
	}
}

func TestScoreOCRResult_PrefersCleanCyrillic(t *testing.T) {
	noisy := Result{Text: "@#$% !@# abc", Confidence: 0.4}
	clean := Result{Text: "Алгебра: упр. 214, 215 (а, б); § 14 читать", Confidence: 0.92}
	if ScoreOCRResult(clean) <= ScoreOCRResult(noisy) {
		t.Fatalf("expected clean Cyrillic score > noisy score (%f <= %f)", ScoreOCRResult(clean), ScoreOCRResult(noisy))
	}
}

func TestCleanOCRLine_StripsNonRuEnJunkAndKeepsURLs(t *testing.T) {
	got := CleanOCRLine("Алгебра 漢∆é∑ № 214 § 5 https://example.com/a?x=1&y=2")
	want := "Алгебра № 214 § 5 https://example.com/a?x=1&y=2"
	if got != want {
		t.Fatalf("CleanOCRLine mismatch:\ngot:  %q\nwant: %q", got, want)
	}
	if junk := CleanOCRLine("漢字 ∑ ∆ √ ~ |"); junk != "" {
		t.Fatalf("expected pure junk line to be dropped, got %q", junk)
	}
}
