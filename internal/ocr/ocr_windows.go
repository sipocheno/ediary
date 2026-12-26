//go:build windows && desktop

package ocr

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const windowsEngineName = "Windows.Media.Ocr"

type windowsRecognizer struct{}

func defaultRecognizer() Recognizer {
	return windowsRecognizer{}
}

const winRTListLangsScript = `
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
try {
    [void][Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType=WindowsRuntime]
    $langs = [Windows.Media.Ocr.OcrEngine]::AvailableRecognizerLanguages | ForEach-Object { $_.LanguageTag }
    $langs -join ","
} catch {
    exit 1
}
`

const winRTRecognizeScript = `
param([string]$ImgPath, [string]$PrefLang)
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1'
})[0]
function Await($WinRtTask, $ResultType) {
    $asTask = $asTaskGeneric.MakeGenericMethod($ResultType)
    $netTask = $asTask.Invoke($null, @($WinRtTask))
    $netTask.Wait(-1) | Out-Null
    $netTask.Result
}
[void][Windows.Storage.StorageFile, Windows.Storage, ContentType=WindowsRuntime]
[void][Windows.Graphics.Imaging.BitmapDecoder, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
[void][Windows.Graphics.Imaging.SoftwareBitmap, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
[void][Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType=WindowsRuntime]
[void][Windows.Globalization.Language, Windows.Globalization, ContentType=WindowsRuntime]

$engine = $null
if ($PrefLang) {
    $langObj = New-Object Windows.Globalization.Language($PrefLang)
    if ([Windows.Media.Ocr.OcrEngine]::IsLanguageSupported($langObj)) {
        $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage($langObj)
    }
}
if (-not $engine) {
    $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
}
if (-not $engine) {
    exit 2
}

$file = Await ([Windows.Storage.StorageFile]::GetFileFromPathAsync($ImgPath)) ([Windows.Storage.StorageFile])
$stream = Await ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
try {
    $decoder = Await ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
    $bitmap = Await ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
    $result = Await ($engine.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])
    foreach ($line in $result.Lines) {
        [Console]::Out.WriteLine($line.Text)
    }
} finally {
    if ($stream) { $stream.Dispose() }
}
`

func (w windowsRecognizer) Status(ctx context.Context) Status {
	langs := listWinRTLangs(ctx)
	hasRus := false
	for _, l := range langs {
		if strings.HasPrefix(strings.ToLower(l), "ru") {
			hasRus = true
			break
		}
	}
	if len(langs) > 0 {
		hint := ""
		if !hasRus {
			hint = "Для распознавания русского текста добавьте языковой пакет «Русский» в Параметры Windows → Время и язык → Язык и регион (или установите Tesseract OCR)."
		}
		return Status{
			Available: true,
			Engine:    windowsEngineName,
			Languages: langs,
			Hint:      hint,
		}
	}
	// Fallback to tesseract in PATH when WinRT OCR packs are unavailable.
	if ts := (tesseractRecognizer{}).Status(ctx); ts.Available {
		return ts
	}
	return Status{
		Available: false,
		Engine:    windowsEngineName,
		Hint:      "Установите языковой пакет «Русский» в Параметры Windows → Время и язык → Язык и регион (или установите tesseract-ocr в PATH).",
	}
}

func (w windowsRecognizer) Recognize(ctx context.Context, imageBytes []byte, mimeType string) (Result, error) {
	if err := ValidateImage(imageBytes, mimeType); err != nil {
		return Result{}, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, DefaultTimeout)
		defer cancel()
	}

	langs := listWinRTLangs(ctx)
	hasRus := slices.ContainsFunc(langs, func(l string) bool {
		return strings.HasPrefix(strings.ToLower(l), "ru")
	})

	// Prefer Russian WinRT pack if installed; if missing and Tesseract has Russian, use Tesseract.
	if !hasRus {
		if ts := (tesseractRecognizer{}).Status(ctx); ts.Available && slices.Contains(ts.Languages, "rus") {
			return (tesseractRecognizer{}).Recognize(ctx, imageBytes, mimeType)
		}
	}

	if len(langs) > 0 {
		pref := ""
		if hasRus {
			for _, l := range langs {
				if strings.HasPrefix(strings.ToLower(l), "ru") {
					pref = l
					break
				}
			}
		} else if len(langs) > 0 {
			pref = langs[0]
		}
		res, err := runWinRTOCR(ctx, imageBytes, mimeType, pref)
		if err == nil {
			return res, nil
		}
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
	}

	// Final fallback to tesseract in PATH.
	return (tesseractRecognizer{}).Recognize(ctx, imageBytes, mimeType)
}

func listWinRTLangs(ctx context.Context) []string {
	if ctx == nil {
		ctx = context.Background()
	}
	qctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(qctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", winRTListLangsScript)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return nil
	}
	raw := strings.TrimSpace(out.String())
	if raw == "" {
		return nil
	}
	var langs []string
	for _, p := range strings.Split(raw, ",") {
		l := strings.TrimSpace(p)
		if l != "" {
			langs = append(langs, l)
		}
	}
	return langs
}

func runWinRTOCR(ctx context.Context, imageBytes []byte, mimeType, prefLang string) (Result, error) {
	ext := ".png"
	switch detectImageFormat(imageBytes) {
	case "image/jpeg":
		ext = ".jpg"
	case "image/webp":
		ext = ".webp"
	case "image/bmp":
		ext = ".bmp"
	case "image/tiff":
		ext = ".tiff"
	case "image/gif":
		ext = ".gif"
	}
	tmpDir, err := os.MkdirTemp("", "ediary-ocr-*")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(tmpDir)

	imgPath := filepath.Join(tmpDir, "input"+ext)
	scriptPath := filepath.Join(tmpDir, "ocr.ps1")
	if err := os.WriteFile(imgPath, imageBytes, 0o600); err != nil {
		return Result{}, err
	}
	if err := os.WriteFile(scriptPath, []byte(winRTRecognizeScript), 0o600); err != nil {
		return Result{}, err
	}

	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", scriptPath, "-ImgPath", imgPath, "-PrefLang", prefLang)
	var stdout bytes.Buffer
	var stderr limitedBuffer
	stderr.limit = 4096
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{}, errWrap("winrt-ocr", errors.New("recognition failed"))
	}
	return formatLinesResult(stdout.String(), windowsEngineName, 0), nil
}
