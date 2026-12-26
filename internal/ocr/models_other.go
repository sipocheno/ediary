//go:build !android

package ocr

import (
	"context"
	"errors"
)

// DownloadAndroidModels is only supported on Android builds.
func DownloadAndroidModels(_ context.Context, _ []string) error {
	return errors.New("Android OCR models are only needed on Android devices")
}

// DeleteAndroidModels is a no-op on non-Android builds.
func DeleteAndroidModels() error {
	return nil
}
