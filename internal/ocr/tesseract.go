package ocr

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"time"
)

const (
	tesseractEngineName = "Tesseract OCR"
	tesseractTimeout    = 20 * time.Second
)

type tesseractRecognizer struct{}

func (t tesseractRecognizer) Status(ctx context.Context) Status {
	bin, err := exec.LookPath("tesseract")
	if err != nil {
		return Status{
			Available: false,
			Engine:    tesseractEngineName,
			Hint:      "Установите tesseract-ocr и языковой пакет tesseract-ocr-rus (например: sudo apt install tesseract-ocr tesseract-ocr-rus)",
		}
	}
	langs := detectTesseractLangs(ctx, bin)
	hint := ""
	hasRus := slices.Contains(langs, "rus")
	if len(langs) > 0 && !hasRus {
		hint = "Для распознавания русского текста установите пакет tesseract-ocr-rus"
	}
	return Status{
		Available: true,
		Engine:    tesseractEngineName,
		Languages: langs,
		Hint:      hint,
	}
}

func runTesseractOnce(ctx context.Context, bin string, imgBytes []byte, langArg, psm string) (Result, error) {
	args := []string{"stdin", "stdout", "--oem", "1", "--psm", psm}
	if langArg != "" {
		args = append(args, "-l", langArg)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdin = bytes.NewReader(imgBytes)

	var stdout bytes.Buffer
	var stderr limitedBuffer
	stderr.limit = 4096
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{}, errWrap("tesseract", errors.New("recognition failed"))
	}
	return formatLinesResult(stdout.String(), tesseractEngineName, 0), nil
}

func (t tesseractRecognizer) Recognize(ctx context.Context, imageBytes []byte, mimeType string) (Result, error) {
	if err := ValidateImage(imageBytes, mimeType); err != nil {
		return Result{}, err
	}
	bin, err := exec.LookPath("tesseract")
	if err != nil {
		return Result{}, ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(ctx, tesseractTimeout)
	defer cancel()

	langs := detectTesseractLangs(ctx, bin)
	langArg := pickTesseractLangArg(langs)

	// Dual-pass: run enhanced grayscale (and inverted chalkboard pass when dark board is detected).
	best := Result{Engine: tesseractEngineName}
	bestScore := -1.0

	candidates := [][]byte{}
	if prep, ok := PreprocessForOCR(imageBytes); ok {
		candidates = append(candidates, prep.EnhancedPNG)
		if len(prep.InvertedPNG) > 0 {
			candidates = append(candidates, prep.InvertedPNG)
		}
	} else {
		candidates = append(candidates, imageBytes)
	}

	var firstErr error
	for _, cand := range candidates {
		res, rErr := runTesseractOnce(ctx, bin, cand, langArg, "6")
		if rErr != nil {
			if firstErr == nil {
				firstErr = rErr
			}
			continue
		}
		if len(res.Lines) < 2 {
			if alt, altErr := runTesseractOnce(ctx, bin, cand, langArg, "3"); altErr == nil {
				if ScoreOCRResult(alt) > ScoreOCRResult(res) {
					res = alt
				}
			}
		}
		if sc := ScoreOCRResult(res); sc > bestScore {
			bestScore = sc
			best = res
		}
	}
	if bestScore < 0 && firstErr != nil {
		return Result{}, firstErr
	}
	return best, nil
}

func detectTesseractLangs(ctx context.Context, bin string) []string {
	if ctx == nil {
		ctx = context.Background()
	}
	qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(qctx, bin, "--list-langs")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return nil
	}
	var langs []string
	for _, raw := range strings.Split(out.String(), "\n") {
		l := strings.TrimSpace(raw)
		if l == "" || strings.HasPrefix(strings.ToLower(l), "list of available") {
			continue
		}
		langs = append(langs, l)
	}
	return langs
}

func pickTesseractLangArg(langs []string) string {
	if len(langs) == 0 {
		return "rus+eng"
	}
	hasRus := slices.Contains(langs, "rus")
	hasEng := slices.Contains(langs, "eng")
	switch {
	case hasRus && hasEng:
		return "rus+eng"
	case hasRus:
		return "rus"
	case hasEng:
		return "eng"
	default:
		return langs[0]
	}
}

type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	rem := b.limit - b.buf.Len()
	if rem > 0 {
		if len(p) > rem {
			_, _ = b.buf.Write(p[:rem])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}
