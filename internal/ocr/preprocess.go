package ocr

import (
	"bytes"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"unicode"
)

// PreprocessedImage holds enhanced PNG bytes and whether dark chalkboard inversion was detected.
type PreprocessedImage struct {
	EnhancedPNG []byte
	InvertedPNG []byte
	IsDarkBoard bool
	Width       int
	Height      int
}

// PreprocessForOCR decodes PNG/JPEG/GIF images, applies luminance grayscale, percentile contrast
// stretching, mild sharpening, 2x upscaling for small photos, and produces an inverted chalkboard
// variant when a dark background (green/black/slate board) is detected.
func PreprocessForOCR(raw []byte) (PreprocessedImage, bool) {
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return PreprocessedImage{}, false
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 4 || h < 4 {
		return PreprocessedImage{}, false
	}

	// Build luminance matrix & histogram.
	gray := make([]uint8, w*h)
	var hist [256]int
	for y := range h {
		for x := range w {
			r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			lum := uint8((299*(r>>8) + 587*(g>>8) + 114*(bl>>8)) / 1000)
			gray[y*w+x] = lum
			hist[lum]++
		}
	}

	total := w * h
	p2 := percentileFromHist(hist, total, 0.02)
	p50 := percentileFromHist(hist, total, 0.50)
	p98 := percentileFromHist(hist, total, 0.98)
	isDark := p50 < 118

	// Stretch contrast across [p2, p98] -> [0, 255].
	stretched := make([]uint8, total)
	span := float64(max(1, p98-p2))
	for i, v := range gray {
		s := (float64(int(v)-p2) / span) * 255.0
		if s < 0 {
			s = 0
		} else if s > 255 {
			s = 255
		}
		stretched[i] = uint8(math.Round(s))
	}

	// Mild unsharp mask to crisp up chalk edges and blurry classroom photos.
	sharpened := sharpenGray(stretched, w, h, 0.65)

	// Upscale small images (< 1100px max edge) up to 2x for better OCR accuracy.
	upW, upH := w, h
	var enh []uint8 = sharpened
	if max(w, h) < 1100 && max(w, h)*2 <= 2800 {
		upW, upH = w*2, h*2
		enh = upscaleBilinear(sharpened, w, h, upW, upH)
	}

	enhPNG, err := encodeGrayPNG(enh, upW, upH)
	if err != nil {
		return PreprocessedImage{}, false
	}

	out := PreprocessedImage{
		EnhancedPNG: enhPNG,
		IsDarkBoard: isDark,
		Width:       upW,
		Height:      upH,
	}

	if isDark {
		inv := make([]uint8, len(enh))
		for i, v := range enh {
			inv[i] = 255 - v
		}
		if invPNG, err := encodeGrayPNG(inv, upW, upH); err == nil {
			out.InvertedPNG = invPNG
		}
	}
	return out, true
}

// ScoreOCRResult scores an OCR result to pick the winning pass among raw/enhanced/inverted runs.
// Rewards Cyrillic/alphanumeric word density and confidence while penalizing pure symbol noise.
func ScoreOCRResult(res Result) float64 {
	if res.Text == "" {
		return 0
	}
	var letters, cyrillic, digits, junk int
	for _, r := range res.Text {
		switch {
		case unicode.Is(unicode.Cyrillic, r):
			letters++
			cyrillic++
		case unicode.IsLetter(r):
			letters++
		case unicode.IsDigit(r):
			digits++
		case unicode.IsSpace(r) || r == '.' || r == ',' || r == ';' || r == ':' || r == '-' || r == '–' || r == '—' || r == '(' || r == ')' || r == '№' || r == '§' || r == '/' || r == '!' || r == '?' || r == '«' || r == '»':
			// expected punctuation
		default:
			junk++
		}
	}
	contentScore := float64(letters)*1.0 + float64(cyrillic)*0.25 + float64(digits)*0.75 - float64(junk)*0.8
	if contentScore < 0 {
		contentScore = 0
	}
	confFactor := 1.0
	if res.Confidence > 0 {
		confFactor = 0.4 + 0.6*res.Confidence
	}
	return contentScore * confFactor
}

func percentileFromHist(hist [256]int, total int, q float64) int {
	target := int(float64(total) * q)
	acc := 0
	for v, c := range hist {
		acc += c
		if acc >= target {
			return v
		}
	}
	return 255
}

func sharpenGray(src []uint8, w, h int, amount float64) []uint8 {
	dst := make([]uint8, len(src))
	copy(dst, src)
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			idx := y*w + x
			sum := int(src[idx-w-1]) + int(src[idx-w]) + int(src[idx-w+1]) +
				int(src[idx-1]) + int(src[idx]) + int(src[idx+1]) +
				int(src[idx+w-1]) + int(src[idx+w]) + int(src[idx+w+1])
			blur := float64(sum) / 9.0
			val := float64(src[idx]) + amount*(float64(src[idx])-blur)
			if val < 0 {
				val = 0
			} else if val > 255 {
				val = 255
			}
			dst[idx] = uint8(math.Round(val))
		}
	}
	return dst
}

func upscaleBilinear(src []uint8, sw, sh, dw, dh int) []uint8 {
	dst := make([]uint8, dw*dh)
	sx := float64(sw-1) / float64(max(1, dw-1))
	sy := float64(sh-1) / float64(max(1, dh-1))
	for y := range dh {
		fy := float64(y) * sy
		y0 := int(fy)
		y1 := min(sh-1, y0+1)
		wy := fy - float64(y0)
		for x := range dw {
			fx := float64(x) * sx
			x0 := int(fx)
			x1 := min(sw-1, x0+1)
			wx := fx - float64(x0)
			v00 := float64(src[y0*sw+x0])
			v10 := float64(src[y0*sw+x1])
			v01 := float64(src[y1*sw+x0])
			v11 := float64(src[y1*sw+x1])
			top := v00*(1-wx) + v10*wx
			bot := v01*(1-wx) + v11*wx
			dst[y*dw+x] = uint8(math.Round(top*(1-wy) + bot*wy))
		}
	}
	return dst
}

func encodeGrayPNG(pix []uint8, w, h int) ([]byte, error) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		rowStart := y * w
		for x := range w {
			img.SetGray(x, y, color.Gray{Y: pix[rowStart+x]})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
