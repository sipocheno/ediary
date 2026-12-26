//go:build desktop && !android && !ios

package desktop

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"
)

func assertValidPNGWithAlpha(t *testing.T, name string, data []byte, wantW, wantH int, requireTemplate bool) {
	t.Helper()
	if len(data) == 0 {
		t.Fatalf("%s is empty", name)
	}
	pngSig := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
	if len(data) < 8 || !bytes.Equal(data[:8], pngSig) {
		t.Fatalf("%s does not have a valid PNG header", name)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("failed to decode %s as PNG: %v", name, err)
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		t.Fatalf("%s has invalid dimensions %dx%d", name, b.Dx(), b.Dy())
	}
	if wantW > 0 && wantH > 0 && (b.Dx() != wantW || b.Dy() != wantH) {
		t.Fatalf("%s dimensions = %dx%d, want %dx%d", name, b.Dx(), b.Dy(), wantW, wantH)
	}
	var opaquePixels, transparentPixels, colorPixels int
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if a > 0 {
				opaquePixels++
				if r != 0 || g != 0 || bl != 0 {
					colorPixels++
				}
			} else {
				transparentPixels++
			}
		}
	}
	if opaquePixels == 0 {
		t.Fatalf("%s is completely transparent (0 non-zero alpha pixels)", name)
	}
	if transparentPixels == 0 {
		t.Logf("note: %s has no fully transparent pixels", name)
	}
	if requireTemplate && colorPixels > 0 {
		t.Fatalf("%s should be pure-black template image, found %d non-black visible pixels", name, colorPixels)
	}
	if !requireTemplate && colorPixels == 0 {
		t.Fatalf("%s should be a color icon, found only black pixels", name)
	}
}

func TestEmbeddedTrayAndAppIcons(t *testing.T) {
	assertValidPNGWithAlpha(t, "tray-template.png", trayTemplatePNG, 22, 22, true)
	assertValidPNGWithAlpha(t, "tray-template@2x.png", trayTemplate2xPNG, 44, 44, true)
	assertValidPNGWithAlpha(t, "appicon.png", appIconPNG, 256, 256, false)

	// Validate ICO header & non-zero entry dimensions.
	if len(appIconICO) < 22 {
		t.Fatalf("appicon.ico too small: %d bytes", len(appIconICO))
	}
	reserved := binary.LittleEndian.Uint16(appIconICO[0:2])
	imgType := binary.LittleEndian.Uint16(appIconICO[2:4])
	count := binary.LittleEndian.Uint16(appIconICO[4:6])
	if reserved != 0 || imgType != 1 || count == 0 {
		t.Fatalf("appicon.ico invalid header: reserved=%d type=%d count=%d", reserved, imgType, imgType)
	}

	// Verify platform routing returns non-empty appropriate formats.
	if !bytes.Equal(buildTrayIconPNGForOS("darwin"), trayTemplate2xPNG) {
		t.Fatalf("darwin tray icon should use Retina template PNG")
	}
	if !bytes.Equal(buildTrayIconPNGForOS("windows"), appIconICO) {
		t.Fatalf("windows tray icon should use color ICO")
	}
	if !bytes.Equal(buildTrayIconPNGForOS("linux"), appIconPNG) {
		t.Fatalf("linux tray icon should use color PNG")
	}
}
