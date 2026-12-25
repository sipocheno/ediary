//go:build desktop

package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// buildTrayIconPNG draws a crisp 36x36 monochrome menu-bar icon (open diary/book)
// suitable for macOS template images and Windows/Linux system trays.
func buildTrayIconPNG() []byte {
	const size = 36
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ink := color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	set := func(x, y int) {
		if x >= 0 && y >= 0 && x < size && y < size {
			img.SetNRGBA(x, y, ink)
		}
	}
	fill := func(x0, y0, x1, y1 int) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				set(x, y)
			}
		}
	}
	// Outer rounded book frame.
	fill(8, 6, 28, 9)   // top bar
	fill(8, 27, 28, 30) // bottom bar
	fill(6, 8, 9, 28)   // left spine
	fill(27, 8, 30, 28) // right border
	// Bookmark / inner lines.
	fill(12, 13, 24, 15)
	fill(12, 18, 24, 20)
	fill(12, 23, 20, 25)
	// Corner smoothing dots.
	set(7, 7)
	set(28, 7)
	set(7, 28)
	set(28, 28)

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
