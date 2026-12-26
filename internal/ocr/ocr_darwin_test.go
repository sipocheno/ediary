//go:build darwin && desktop

package ocr

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppleVisionOCR_RussianAndEnglish(t *testing.T) {
	pngBytes, err := os.ReadFile(filepath.Join("testdata", "sample_ru_en.png"))
	if err != nil {
		t.Fatalf("read sample PNG fixture: %v", err)
	}

	rec := Default()
	st := rec.Status(context.Background())
	if !st.Available || st.Engine != "Apple Vision" {
		t.Fatalf("unexpected darwin OCR status: %+v", st)
	}

	res, err := RecognizeWithLogging(context.Background(), rec, pngBytes, "image/png")
	if err != nil {
		t.Fatalf("Apple Vision OCR failed: %v", err)
	}
	lower := strings.ToLower(res.Text)
	if !strings.Contains(lower, "task") || !strings.Contains(lower, "214") || !strings.Contains(lower, "chapter") {
		t.Fatalf("expected English tokens in Vision OCR output, got: %q", res.Text)
	}
	if !strings.Contains(lower, "алгебра") || !strings.Contains(lower, "параграф") {
		t.Fatalf("expected Russian tokens in Vision OCR output, got: %q", res.Text)
	}
	if len(res.Lines) < 2 {
		t.Fatalf("expected at least 2 lines in reading order, got: %#v", res.Lines)
	}
}
