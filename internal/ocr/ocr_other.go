//go:build !desktop || (!darwin && !windows)

package ocr

func defaultRecognizer() Recognizer {
	return tesseractRecognizer{}
}
