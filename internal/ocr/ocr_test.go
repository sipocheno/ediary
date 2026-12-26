package ocr

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"ediary/internal/logging"
)

type stubRecognizer struct {
	status Status
	res    Result
	err    error
}

func (s stubRecognizer) Status(_ context.Context) Status { return s.status }
func (s stubRecognizer) Recognize(_ context.Context, _ []byte, _ string) (Result, error) {
	return s.res, s.err
}

func makeTinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestValidateImage(t *testing.T) {
	if err := ValidateImage(nil, "image/png"); !errors.Is(err, ErrEmptyImage) {
		t.Fatalf("expected ErrEmptyImage, got %v", err)
	}
	if err := ValidateImage([]byte("not an image at all"), "image/png"); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("expected ErrUnsupportedFormat, got %v", err)
	}
	oversized := make([]byte, MaxImageBytes+1)
	if err := ValidateImage(oversized, "image/png"); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("expected ErrImageTooLarge, got %v", err)
	}
	validPNG := makeTinyPNG(t)
	if err := ValidateImage(validPNG, "image/png"); err != nil {
		t.Fatalf("expected valid png, got %v", err)
	}
	// JPEG magic header
	if err := ValidateImage([]byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10}, ""); err != nil {
		t.Fatalf("expected valid jpeg magic, got %v", err)
	}
	// WebP magic header
	if err := ValidateImage([]byte("RIFF\x00\x00\x00\x00WEBP"), ""); err != nil {
		t.Fatalf("expected valid webp magic, got %v", err)
	}
	// HEIC magic header
	if err := ValidateImage([]byte("\x00\x00\x00\x18ftypheic\x00\x00"), ""); err != nil {
		t.Fatalf("expected valid heic magic, got %v", err)
	}
}

func TestSortPositionedLines_ReadingOrder(t *testing.T) {
	items := []positionedLine{
		// Bottom line (y=0.1), out of left-to-right order
		{text: "мире", x: 0.5, y: 0.1, w: 0.2, h: 0.08, conf: 0.9},
		{text: "в", x: 0.3, y: 0.11, w: 0.08, h: 0.08, conf: 0.8},
		// Top line (y=0.8), out of left-to-right order
		{text: "ДЗ", x: 0.4, y: 0.8, w: 0.15, h: 0.08, conf: 1.0},
		{text: "1.", x: 0.1, y: 0.81, w: 0.08, h: 0.08, conf: 0.95},
		// Middle line (y=0.45)
		{text: "§12 читать", x: 0.1, y: 0.45, w: 0.4, h: 0.08, conf: 0.9},
	}
	lines, conf := sortPositionedLines(items)
	if len(lines) != 3 {
		t.Fatalf("expected 3 grouped lines, got %d: %#v", len(lines), lines)
	}
	if lines[0] != "1. ДЗ" || lines[1] != "§12 читать" || lines[2] != "в мире" {
		t.Fatalf("unexpected reading order: %#v", lines)
	}
	if conf < 0.85 || conf > 1.0 {
		t.Fatalf("unexpected confidence: %v", conf)
	}
}

func TestRecognizeWithLogging_NeverLogsRecognizedText(t *testing.T) {
	logDir := t.TempDir()
	lg, err := logging.Init(logDir)
	if err != nil {
		t.Fatalf("init logger: %v", err)
	}
	defer lg.Close()

	secretText := "СЕКРЕТНЫЙ_ТЕКСТ_ИЗ_ДНЕВНИКА_987654"
	rec := stubRecognizer{
		status: Status{Available: true, Engine: "MockOCR"},
		res: Result{
			Text:       secretText,
			Lines:      []string{secretText},
			Engine:     "MockOCR",
			Confidence: 0.99,
		},
	}
	res, err := RecognizeWithLogging(context.Background(), rec, makeTinyPNG(t), "image/png")
	if err != nil {
		t.Fatalf("recognize: %v", err)
	}
	if res.Text != secretText {
		t.Fatalf("expected secretText back to caller, got %q", res.Text)
	}
	recent, err := lg.ReadRecent(64 << 10)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if strings.Contains(recent, secretText) {
		t.Fatalf("PRIVACY VIOLATION: recognized OCR text leaked into log: %s", recent)
	}
	if !strings.Contains(recent, "recognize ok") || !strings.Contains(recent, "MockOCR") {
		t.Fatalf("expected metadata entry in log, got: %s", recent)
	}
}

func TestRecognizeWithLogging_RespectsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rec := stubRecognizer{
		status: Status{Available: true, Engine: "MockOCR"},
		err:    context.Canceled,
	}
	_, err := RecognizeWithLogging(ctx, rec, makeTinyPNG(t), "image/png")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
