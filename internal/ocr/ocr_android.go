//go:build android

package ocr

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	androidEngineName = "Android Offline OCR"
	tessFastBaseURL   = "https://raw.githubusercontent.com/tesseract-ocr/tessdata_fast/4.1.0/"
)

var (
	androidHookMu    sync.RWMutex
	androidHook      Recognizer
	androidModelBase string
)

// SetAndroidModelDir overrides the base directory for downloaded tessdata_fast models
// so Go downloads directly into <filesDir>/ocr-models/tessdata/ used by Tesseract4Android.
func SetAndroidModelDir(dir string) {
	androidHookMu.Lock()
	defer androidHookMu.Unlock()
	androidModelBase = strings.TrimSpace(dir)
}

// RegisterAndroidRecognizer lets a native bridge (e.g. ML Kit or tess-two) plug
// an on-device OCR engine into the Go runtime on Android.
func RegisterAndroidRecognizer(r Recognizer) {
	androidHookMu.Lock()
	defer androidHookMu.Unlock()
	androidHook = r
}

type androidRecognizer struct{}

func defaultRecognizer() Recognizer {
	return androidRecognizer{}
}

func androidModelDir() string {
	androidHookMu.RLock()
	base := androidModelBase
	androidHookMu.RUnlock()
	if base == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			base = filepath.Join(home, "ocr-models")
		} else {
			base = "ocr-models"
		}
	}
	return filepath.Join(base, "tessdata")
}

func hasModelFile(name string) bool {
	info, err := os.Stat(filepath.Join(androidModelDir(), name))
	return err == nil && !info.IsDir() && info.Size() > 1024
}

func hasAndroidCyrillicModel() bool {
	return hasModelFile("rus.traineddata")
}

// DownloadAndroidModels downloads compact RU/EN tessdata_fast models (~8 MB total) on demand.
func DownloadAndroidModels(ctx context.Context, langs []string) error {
	if len(langs) == 0 {
		langs = []string{"rus", "eng"}
	}
	dir := androidModelDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	client := &http.Client{Timeout: 60 * time.Second}
	for _, code := range langs {
		c := strings.ToLower(strings.TrimSpace(code))
		if c != "rus" && c != "eng" {
			continue
		}
		target := filepath.Join(dir, c+".traineddata")
		tmp := target + ".tmp"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, tessFastBaseURL+c+".traineddata", nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			return fmt.Errorf("download %s model: HTTP %d", c, resp.StatusCode)
		}
		out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			_ = resp.Body.Close()
			return err
		}
		n, copyErr := io.Copy(out, io.LimitReader(resp.Body, 20<<20))
		_ = resp.Body.Close()
		closeErr := out.Close()
		if copyErr != nil || closeErr != nil || n < 1024 {
			_ = os.Remove(tmp)
			if copyErr != nil {
				return copyErr
			}
			return fmt.Errorf("downloaded %s model is incomplete", c)
		}
		if err := os.Rename(tmp, target); err != nil {
			_ = os.Remove(tmp)
			return err
		}
	}
	return nil
}

// DeleteAndroidModels removes cached OCR language packs to free device storage.
func DeleteAndroidModels() error {
	return os.RemoveAll(androidModelDir())
}

func (androidRecognizer) Status(ctx context.Context) Status {
	androidHookMu.RLock()
	hook := androidHook
	androidHookMu.RUnlock()
	if hook != nil {
		return hook.Status(ctx)
	}
	if hasModelFile("rus.traineddata") || hasModelFile("eng.traineddata") {
		var langs []string
		if hasModelFile("rus.traineddata") {
			langs = append(langs, "ru-RU")
		}
		if hasModelFile("eng.traineddata") {
			langs = append(langs, "en-US")
		}
		return Status{
			Available: true,
			Engine:    "Tesseract4Android (Offline)",
			Languages: langs,
			Hint:      "Распознавание работает полностью офлайн прямо на телефоне.",
		}
	}
	return Status{
		Available: false,
		Engine:    androidEngineName,
		Hint:      "Фото сохранится в задании и будет распознано на ПК после синхронизации (очередь OCR). Компактные модели RU/EN можно загрузить в Настройках.",
	}
}

func (androidRecognizer) Recognize(ctx context.Context, imageBytes []byte, mimeType string) (Result, error) {
	if err := ValidateImage(imageBytes, mimeType); err != nil {
		return Result{}, err
	}
	androidHookMu.RLock()
	hook := androidHook
	androidHookMu.RUnlock()
	if hook != nil {
		return hook.Recognize(ctx, imageBytes, mimeType)
	}
	return Result{}, ErrUnavailable
}
