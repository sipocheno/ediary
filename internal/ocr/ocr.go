package ocr

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"ediary/internal/logging"
)

const (
	// MaxImageBytes caps OCR input images at 15 MiB (matching hw_attachments limit).
	MaxImageBytes = 15 << 20
	// DefaultTimeout bounds any local OCR engine execution (allows Apple Vision cold start).
	DefaultTimeout = 45 * time.Second
)

var (
	// ErrUnavailable is returned when no local OCR engine is available on this device.
	ErrUnavailable = errors.New("local OCR is unavailable")
	// ErrImageTooLarge is returned when input bytes exceed MaxImageBytes.
	ErrImageTooLarge = errors.New("image exceeds maximum size (15 MB)")
	// ErrUnsupportedFormat is returned when input bytes are not a recognized image format.
	ErrUnsupportedFormat = errors.New("unsupported image format")
	// ErrEmptyImage is returned when input bytes are empty.
	ErrEmptyImage = errors.New("image is empty")
)

// Result contains plain text extracted locally from an image.
type Result struct {
	Text       string   `json:"text"`
	Lines      []string `json:"lines,omitempty"`
	Engine     string   `json:"engine"`
	Confidence float64  `json:"confidence,omitzero"`
}

// Status describes whether local OCR is ready on the current OS/device.
type Status struct {
	Available bool     `json:"available"`
	Engine    string   `json:"engine,omitempty"`
	Languages []string `json:"languages,omitempty"`
	Hint      string   `json:"hint,omitempty"`
}

// Recognizer performs offline optical character recognition on raw image bytes.
type Recognizer interface {
	Status(ctx context.Context) Status
	Recognize(ctx context.Context, imageBytes []byte, mimeType string) (Result, error)
}

// Default returns the platform's local OCR recognizer.
func Default() Recognizer {
	return defaultRecognizer()
}

// ValidateImage enforces non-empty input, MaxImageBytes limit, and image magic-byte checks.
func ValidateImage(data []byte, mimeType string) error {
	if len(data) == 0 {
		return ErrEmptyImage
	}
	if len(data) > MaxImageBytes {
		return ErrImageTooLarge
	}
	if detectImageFormat(data) != "" {
		return nil
	}
	// Reject clearly non-image payloads even if client claims an image mime type.
	mt := strings.ToLower(strings.TrimSpace(mimeType))
	if mt != "" && !strings.HasPrefix(mt, "image/") {
		return ErrUnsupportedFormat
	}
	return ErrUnsupportedFormat
}

func detectImageFormat(data []byte) string {
	switch {
	case len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}):
		return "image/png"
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return "image/jpeg"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp"
	case len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return "image/gif"
	case len(data) >= 2 && string(data[:2]) == "BM":
		return "image/bmp"
	case len(data) >= 4 && ((string(data[:4]) == "II*\x00") || (string(data[:4]) == "MM\x00*")):
		return "image/tiff"
	case len(data) >= 12 && string(data[4:8]) == "ftyp":
		brand := string(data[8:12])
		switch brand {
		case "heic", "heix", "hevc", "hevx", "heim", "heis", "hevm", "hevs", "mif1", "msf1":
			return "image/heic"
		case "avif", "avis":
			return "image/avif"
		}
	}
	return ""
}

// RecognizeWithLogging validates input, enforces DefaultTimeout, invokes r, and logs
// ONLY non-sensitive metadata (engine, byte size, duration, line count, error type).
// Recognized text and raw image bytes are NEVER written to logs.
func RecognizeWithLogging(ctx context.Context, r Recognizer, data []byte, mimeType string) (Result, error) {
	if r == nil {
		return Result{}, ErrUnavailable
	}
	if err := ValidateImage(data, mimeType); err != nil {
		logging.Logf("warn", "ocr", "rejected image (bytes=%d, err=%v)", len(data), err)
		return Result{}, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, DefaultTimeout)
		defer cancel()
	}
	start := time.Now()
	res, err := r.Recognize(ctx, data, mimeType)
	durMs := time.Since(start).Milliseconds()
	if err != nil {
		// Log only metadata and error category; never include OCR text or raw bytes.
		errCode := "engine_error"
		switch {
		case errors.Is(err, ErrUnavailable):
			errCode = "unavailable"
		case errors.Is(err, context.DeadlineExceeded):
			errCode = "timeout"
		case errors.Is(err, context.Canceled):
			errCode = "canceled"
		case errors.Is(err, ErrImageTooLarge):
			errCode = "too_large"
		case errors.Is(err, ErrUnsupportedFormat):
			errCode = "unsupported_format"
		}
		logging.Logf("warn", "ocr", "recognize failed (bytes=%d, dur_ms=%d, code=%s)", len(data), durMs, errCode)
		return Result{}, err
	}
	logging.Logf("info", "ocr", "recognize ok (engine=%s, bytes=%d, dur_ms=%d, lines=%d)",
		res.Engine, len(data), durMs, len(res.Lines))
	return res, nil
}

// positionedLine stores normalized Vision-style bounding box coordinates where
// Y increases bottom-to-top (0..1) and X increases left-to-right (0..1).
type positionedLine struct {
	text       string
	x, y, w, h float64
	conf       float64
}

// sortPositionedLines orders OCR text boxes in natural reading order:
// top-to-bottom rows, then left-to-right within each row.
func sortPositionedLines(items []positionedLine) ([]string, float64) {
	if len(items) == 0 {
		return nil, 0
	}
	work := make([]positionedLine, 0, len(items))
	var confSum float64
	for _, it := range items {
		txt := strings.TrimSpace(it.text)
		if txt == "" {
			continue
		}
		it.text = txt
		work = append(work, it)
		confSum += it.conf
	}
	if len(work) == 0 {
		return nil, 0
	}

	// First sort top-to-bottom by vertical center descending.
	slices.SortFunc(work, func(a, b positionedLine) int {
		cyA := a.y + a.h/2
		cyB := b.y + b.h/2
		if cyA > cyB {
			return -1
		}
		if cyA < cyB {
			return 1
		}
		return cmp.Compare(a.x, b.x)
	})

	// Group into horizontal rows when centers are within ~0.6 * height.
	type row struct {
		centerY float64
		avgH    float64
		items   []positionedLine
	}
	var rows []row
	for _, it := range work {
		cy := it.y + it.h/2
		placed := false
		for i := range rows {
			tol := max(rows[i].avgH, it.h) * 0.6
			if tol <= 0 {
				tol = 0.015
			}
			diff := rows[i].centerY - cy
			if diff < 0 {
				diff = -diff
			}
			if diff <= tol {
				n := float64(len(rows[i].items))
				rows[i].centerY = (rows[i].centerY*n + cy) / (n + 1)
				rows[i].avgH = (rows[i].avgH*n + it.h) / (n + 1)
				rows[i].items = append(rows[i].items, it)
				placed = true
				break
			}
		}
		if !placed {
			rows = append(rows, row{centerY: cy, avgH: it.h, items: []positionedLine{it}})
		}
	}

	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		slices.SortFunc(r.items, func(a, b positionedLine) int {
			return cmp.Compare(a.x, b.x)
		})
		parts := make([]string, 0, len(r.items))
		for _, it := range r.items {
			parts = append(parts, it.text)
		}
		line := strings.TrimSpace(strings.Join(parts, " "))
		if line != "" {
			lines = append(lines, line)
		}
	}

	avgConf := confSum / float64(len(work))
	if avgConf < 0 {
		avgConf = 0
	} else if avgConf > 1 {
		avgConf = 1
	}
	return lines, avgConf
}

func formatLinesResult(rawText, engine string, conf float64) Result {
	norm := strings.ReplaceAll(rawText, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	rawLines := strings.Split(norm, "\n")
	lines := make([]string, 0, len(rawLines))
	for _, l := range rawLines {
		t := strings.TrimSpace(l)
		if t != "" {
			lines = append(lines, t)
		}
	}
	return Result{
		Text:       strings.Join(lines, "\n"),
		Lines:      lines,
		Engine:     engine,
		Confidence: conf,
	}
}

func errWrap(engine string, err error) error {
	return fmt.Errorf("%s: %w", engine, err)
}
