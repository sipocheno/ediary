//go:build darwin && desktop

package ocr

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Vision -framework Foundation -framework ImageIO -framework CoreGraphics -framework CoreImage
#include <stdlib.h>

typedef struct {
    char *text;
    double x;
    double y;
    double w;
    double h;
    double confidence;
} ediary_ocr_item;

typedef struct {
    ediary_ocr_item *items;
    size_t count;
    char *error;
} ediary_ocr_result;

extern ediary_ocr_result ediary_vision_ocr(const void *bytes, size_t len);
extern void ediary_ocr_free(ediary_ocr_result *res);
*/
import "C"

import (
	"context"
	"errors"
	"strings"
	"unsafe"
)

const darwinEngineName = "Apple Vision"

type darwinRecognizer struct{}

func defaultRecognizer() Recognizer {
	return darwinRecognizer{}
}

func (darwinRecognizer) Status(_ context.Context) Status {
	return Status{
		Available: true,
		Engine:    darwinEngineName,
		Languages: []string{"ru-RU", "en-US"},
	}
}

func (darwinRecognizer) Recognize(ctx context.Context, imageBytes []byte, mimeType string) (Result, error) {
	if err := ValidateImage(imageBytes, mimeType); err != nil {
		return Result{}, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	type visionOutcome struct {
		res Result
		err error
	}
	ch := make(chan visionOutcome, 1)

	// Copy bytes into a dedicated slice so the background goroutine never races with caller cancellation.
	buf := make([]byte, len(imageBytes))
	copy(buf, imageBytes)

	go func() {
		cRes := C.ediary_vision_ocr(unsafe.Pointer(&buf[0]), C.size_t(len(buf)))
		defer C.ediary_ocr_free(&cRes)

		if cRes.error != nil {
			ch <- visionOutcome{err: errWrap("vision", errors.New(C.GoString(cRes.error)))}
			return
		}
		if cRes.count == 0 || cRes.items == nil {
			ch <- visionOutcome{res: Result{Engine: darwinEngineName}}
			return
		}

		cItems := unsafe.Slice(cRes.items, int(cRes.count))
		items := make([]positionedLine, 0, len(cItems))
		for _, it := range cItems {
			txt := ""
			if it.text != nil {
				txt = C.GoString(it.text)
			}
			items = append(items, positionedLine{
				text: txt,
				x:    float64(it.x),
				y:    float64(it.y),
				w:    float64(it.w),
				h:    float64(it.h),
				conf: float64(it.confidence),
			})
		}
		lines, conf := sortPositionedLines(items)
		cleaned := CleanOCRResult(Result{
			Text:       strings.Join(lines, "\n"),
			Lines:      lines,
			Engine:     darwinEngineName,
			Confidence: conf,
		})
		ch <- visionOutcome{res: cleaned}
	}()

	select {
	case out := <-ch:
		return out.res, out.err
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
}
