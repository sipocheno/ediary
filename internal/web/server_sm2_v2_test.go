package web

import (
	"bytes"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
)

func TestWebSM2V2AndMockRunAndUndoPreservesTimer(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "web_sm2_v2.db")
	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()

	now := time.Date(2026, 12, 22, 14, 0, 0, 0, time.UTC)
	var trackID int
	if _, err := st.UpdateWithMeta(domain.OriginTUI, "seed", func(d *domain.Diary) error {
		trackID = d.AddExamPrepTrack(domain.ExamPrepTrackInput{
			Subject:     "Math",
			Title:       "SAT Math",
			ExamType:    "SAT",
			TargetScore: 750,
			MaxScore:    800,
		}, now)
		tp, _ := d.AddExamTopic(trackID, "Algebra", now)
		_, _ = d.CycleExamTopicStatus(trackID, tp, now)
		_, _ = d.CycleExamTopicStatus(trackID, tp, now) // mastered
		return nil
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	srv, err := New(Options{
		Store:  st,
		Config: config.Default(),
		Token:  "test-token-sm2v2",
		NowFn:  func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	defer srv.Close()

	doReq := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.MarshalWrite(&buf, body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Authorization", "Bearer test-token-sm2v2")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec
	}

	// 1. Start a live Pomodoro timer so we verify /undo preserves it.
	if rec := doReq("POST", "/api/v1/focus/timer", map[string]any{"action": "start", "subject": "Math"}); rec.Code != http.StatusOK {
		t.Fatalf("start timer status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 2. POST /api/v1/exams/tracks/{id}/mock-run
	rec := doReq("POST", "/api/v1/exams/tracks/1/mock-run", map[string]any{
		"raw_score":    50,
		"scaled_score": 710,
		"duration_sec": 3600,
		"notes":        "Practice 1",
		"mistakes":     []map[string]any{{"topic_title": "Algebra", "note": "Sign error"}},
		"create_cards": true,
		"log_focus":    true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("mock-run status=%d body=%s", rec.Code, rec.Body.String())
	}
	var mr struct {
		CreatedCards  int `json:"created_cards"`
		DemotedTopics int `json:"demoted_topics"`
		FocusMinutes  int `json:"focus_minutes"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &mr)
	if mr.CreatedCards != 1 || mr.DemotedTopics != 1 || mr.FocusMinutes != 60 {
		t.Fatalf("unexpected mock-run response: %+v", mr)
	}

	// 3. Import flashcards & export TSV/MD.
	imp := doReq("POST", "/api/v1/review/import", map[string]any{
		"format":          "tsv",
		"default_subject": "Physics",
		"content":         "Speed = {{c1::d/t::kinematics}}\tDistance over time\tkin\tPhysics\n",
	})
	if imp.Code != http.StatusOK || !strings.Contains(imp.Body.String(), `"added":1`) {
		t.Fatalf("import status=%d body=%s", imp.Code, imp.Body.String())
	}
	exp := doReq("GET", "/api/v1/review/export?format=tsv", nil)
	if exp.Code != http.StatusOK || !strings.Contains(exp.Body.String(), "{{c1::d/t::kinematics}}") {
		t.Fatalf("export tsv status=%d body=%s", exp.Code, exp.Body.String())
	}
	expMD := doReq("GET", "/api/v1/review/export?format=md", nil)
	if expMD.Code != http.StatusOK || !strings.Contains(expMD.Body.String(), "## Physics") {
		t.Fatalf("export md status=%d body=%s", expMD.Code, expMD.Body.String())
	}

	// 4. GET /api/v1/review/cram?track_id=1
	cram := doReq("GET", "/api/v1/review/cram?track_id=1", nil)
	if cram.Code != http.StatusOK || !strings.Contains(cram.Body.String(), `"count":1`) {
		t.Fatalf("cram status=%d body=%s", cram.Code, cram.Body.String())
	}

	// 5. Undo must preserve the live ActiveTimer.
	uRec := doReq("POST", "/api/v1/undo", map[string]any{})
	if uRec.Code != http.StatusOK {
		t.Fatalf("undo status=%d body=%s", uRec.Code, uRec.Body.String())
	}
	after, _ := st.Load()
	if after.ActiveTimer == nil || !after.ActiveTimer.Running {
		t.Fatalf("Web /api/v1/undo dropped live ActiveTimer: %+v", after.ActiveTimer)
	}
}
