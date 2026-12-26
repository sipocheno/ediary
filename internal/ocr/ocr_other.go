//go:build (!desktop || (!darwin && !windows)) && !android

package ocr

func defaultRecognizer() Recognizer {
	return tesseractRecognizer{}
}
