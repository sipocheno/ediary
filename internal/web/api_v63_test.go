package web

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/ocr"
	"ediary/internal/storage"
)

type fakeOCR struct {
	res ocr.Result
	err error
}

func (f fakeOCR) Status(_ context.Context) ocr.Status {
	return ocr.Status{Available: true, Engine: "FakeOCR", Languages: []string{"ru-RU", "en-US"}}
}

func (f fakeOCR) Recognize(_ context.Context, _ []byte, _ string) (ocr.Result, error) {
	return f.res, f.err
}

func testTinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestV63_OCRAndHomeworkParserEndpoints(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "v63.db")
	st, err := storage.OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Date(2027, 2, 1, 10, 0, 0, 0, time.UTC)
	_, err = st.Update(func(d *domain.Diary) error {
		d.AddHomework(domain.HomeworkInput{
			Subject: "Алгебра",
			Task:    "§ 14 читать; упр. 214 (а, б); подготовиться к к/р по теме «Дроби»",
			DueDate: "2027-02-05",
		}, now)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	const tok = "test-v63-token-0123456789abcdef"
	srv, err := New(Options{
		Store:  st,
		Config: config.Default(),
		Token:  tok,
		NowFn:  func() time.Time { return now },
		Desktop: DesktopHooks{
			OCR: fakeOCR{
				res: ocr.Result{
					Text:   "1. Прочитать § 5\n2. Решить № 12",
					Lines:  []string{"1. Прочитать § 5", "2. Решить № 12"},
					Engine: "FakeOCR",
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	doJSON := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.MarshalWrite(&buf, body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Authorization", "Bearer "+tok)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rr := httptest.NewRecorder()
		srv.mux.ServeHTTP(rr, req)
		return rr
	}

	// 1. OCR status
	rr := doJSON(http.MethodGet, "/api/v1/ocr/status", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("ocr/status = %d: %s", rr.Code, rr.Body.String())
	}

	// 2. OCR recognize via multipart upload returns text + parsed subtasks
	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	fw, err := mw.CreateFormFile("image", "board.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(testTinyPNG(t))
	_ = mw.WriteField("subject", "Физика")
	_ = mw.Close()

	mpReq := httptest.NewRequest(http.MethodPost, "/api/v1/ocr/recognize", &mp)
	mpReq.Header.Set("Authorization", "Bearer "+tok)
	mpReq.Header.Set("Content-Type", mw.FormDataContentType())
	mpRR := httptest.NewRecorder()
	srv.mux.ServeHTTP(mpRR, mpReq)
	if mpRR.Code != http.StatusOK {
		t.Fatalf("ocr/recognize multipart = %d: %s", mpRR.Code, mpRR.Body.String())
	}
	var ocrResp struct {
		Text   string                     `json:"text"`
		Engine string                     `json:"engine"`
		Parsed domain.HomeworkParseResult `json:"parsed"`
	}
	if err := json.Unmarshal(mpRR.Body.Bytes(), &ocrResp); err != nil {
		t.Fatal(err)
	}
	if ocrResp.Engine != "FakeOCR" || len(ocrResp.Parsed.SuggestedSubtasks) != 2 {
		t.Fatalf("unexpected ocr response: %+v", ocrResp)
	}

	// 3. Apply subtasks + Undo rollback
	rr = doJSON(http.MethodPost, "/api/v1/homeworks/1/apply-subtasks", map[string]any{})
	if rr.Code != http.StatusOK {
		t.Fatalf("apply-subtasks = %d: %s", rr.Code, rr.Body.String())
	}
	d, _ := st.Load()
	if len(d.Homeworks[0].Subtasks) < 3 {
		t.Fatalf("expected >= 3 subtasks applied, got %+v", d.Homeworks[0].Subtasks)
	}
	if rrUndo := doJSON(http.MethodPost, "/api/v1/undo", map[string]any{}); rrUndo.Code != http.StatusOK {
		t.Fatalf("undo = %d: %s", rrUndo.Code, rrUndo.Body.String())
	}
	d, _ = st.Load()
	if len(d.Homeworks[0].Subtasks) != 0 {
		t.Fatalf("expected undo to revert subtasks, got %+v", d.Homeworks[0].Subtasks)
	}

	// 4. Create exam in 1 click + duplicate guard
	rr1 := doJSON(http.MethodPost, "/api/v1/homeworks/1/create-exam", map[string]any{})
	if rr1.Code != http.StatusCreated {
		t.Fatalf("create-exam first = %d: %s", rr1.Code, rr1.Body.String())
	}
	rr2 := doJSON(http.MethodPost, "/api/v1/homeworks/1/create-exam", map[string]any{})
	if rr2.Code != http.StatusOK {
		t.Fatalf("create-exam duplicate = %d: %s", rr2.Code, rr2.Body.String())
	}
	var dupResp struct {
		Created   bool `json:"created"`
		Duplicate bool `json:"duplicate"`
	}
	if err := json.Unmarshal(rr2.Body.Bytes(), &dupResp); err != nil {
		t.Fatal(err)
	}
	if dupResp.Created || !dupResp.Duplicate {
		t.Fatalf("expected duplicate=true created=false, got %+v", dupResp)
	}
	d, _ = st.Load()
	if len(d.Exams) != 1 {
		t.Fatalf("expected exactly 1 exam, got %d", len(d.Exams))
	}

	// 5. Append OCR text to notes
	rr = doJSON(http.MethodPost, "/api/v1/homeworks/1/append-text", map[string]any{
		"text":   "Фото доски: формула D = b^2 - 4ac",
		"target": "notes",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("append-text = %d: %s", rr.Code, rr.Body.String())
	}

	// 6. Dismiss assessment hint persists
	rr = doJSON(http.MethodPost, "/api/v1/homeworks/1/dismiss-assessment", map[string]any{"dismissed": true})
	if rr.Code != http.StatusOK {
		t.Fatalf("dismiss-assessment = %d: %s", rr.Code, rr.Body.String())
	}
	d, _ = st.Load()
	if !d.Homeworks[0].DismissedAssessment {
		t.Fatal("expected DismissedAssessment=true")
	}

	// 7. Print HTML endpoint returns 501 when no desktop print hook is wired
	rr = doJSON(http.MethodPost, "/api/v1/print/html", map[string]any{"title": "Test", "html": "<h1>OK</h1>"})
	if rr.Code != http.StatusNotImplemented {
		t.Fatalf("print/html without hook = %d, expected 501", rr.Code)
	}
}
