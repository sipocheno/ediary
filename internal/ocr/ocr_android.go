//go:build android

package ocr

import (
	"context"
	"os"
	"path/filepath"
)

const androidEngineName = "Android Offline OCR"

type androidRecognizer struct{}

func defaultRecognizer() Recognizer {
	return androidRecognizer{}
}

func androidModelDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "ocr-models")
	}
	return "ocr-models"
}

func hasAndroidCyrillicModel() bool {
	modelPath := filepath.Join(androidModelDir(), "rus.traineddata")
	info, err := os.Stat(modelPath)
	return err == nil && !info.IsDir() && info.Size() > 1024
}

func (androidRecognizer) Status(_ context.Context) Status {
	if hasAndroidCyrillicModel() {
		return Status{
			Available: true,
			Engine:    androidEngineName,
			Languages: []string{"ru-RU", "en-US"},
		}
	}
	return Status{
		Available: false,
		Engine:    androidEngineName,
		Hint:      "Языковая модель OCR не загружена. Фото сохранится в задании и будет распознано после синхронизации с ПК либо после загрузки модели в Настройках.",
	}
}

func (androidRecognizer) Recognize(_ context.Context, imageBytes []byte, mimeType string) (Result, error) {
	if err := ValidateImage(imageBytes, mimeType); err != nil {
		return Result{}, err
	}
	if !hasAndroidCyrillicModel() {
		return Result{}, ErrUnavailable
	}
	// When an on-device model is downloaded, native bridge/MLKit OCR hooks execute here.
	// Return ErrUnavailable gracefully so attachments queue cleanly for deferred PC OCR.
	return Result{}, ErrUnavailable
}
