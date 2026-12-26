package caldav

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"ediary/internal/domain"
)

func TestTwoWayCalDAVPushPullUpdateDelete(t *testing.T) {
	var mu sync.Mutex
	store := make(map[string]string)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case "REPORT":
			var b strings.Builder
			b.WriteString(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">`)
			for name, ics := range store {
				esc := &strings.Builder{}
				_ = xml.EscapeText(esc, []byte(ics))
				b.WriteString(`<D:response><D:href>/cal/` + name + `</D:href><D:propstat><D:prop><D:getetag>"1"</D:getetag><C:calendar-data>` + esc.String() + `</C:calendar-data></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`)
			}
			b.WriteString(`</D:multistatus>`)
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(207)
			_, _ = w.Write([]byte(b.String()))
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			key := strings.TrimPrefix(r.URL.Path, "/cal/")
			store[key] = string(body)
			w.WriteHeader(http.StatusCreated)
		case http.MethodDelete:
			key := strings.TrimPrefix(r.URL.Path, "/cal/")
			delete(store, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	// Seed one external event on the CalDAV server.
	store["ext-1.ics"] = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:ext-1\r\nDTSTART;VALUE=DATE:20270210\r\nSUMMARY:History: Midterm\r\nLOCATION:204\r\nLAST-MODIFIED:20261226T120000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	cfg := domain.DefaultSettings(now)
	d := domain.NewEmptyDiary("Student", cfg, domain.DefaultYearConfig(cfg.OperationalYear), now)
	exID := d.AddExam(domain.ExamInput{Subject: "Math", Title: "Algebra Final", Date: "2027-01-20", Room: "101"}, now)
	d.AddActivity(domain.ActivityInput{Title: "Chess Club", Day: 2, StartTime: "16:30", EndTime: "18:00"}, now)
	d.Normalize(now)

	client, err := New(Config{URL: srv.URL + "/cal/", Username: "u", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := SyncDiary(context.Background(), client, d, now)
	if err != nil {
		t.Fatalf("first SyncDiary: %v", err)
	}
	if rep.Pushed != 2 || rep.Pulled != 1 {
		t.Fatalf("expected pushed=2 pulled=1, got %+v", rep)
	}
	if len(d.Exams) != 2 || len(d.Activities) != 1 {
		t.Fatalf("unexpected counts after sync: exams=%d acts=%d", len(d.Exams), len(d.Activities))
	}

	// Second sync must be a no-op.
	rep2, err := SyncDiary(context.Background(), client, d, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("second SyncDiary: %v", err)
	}
	if rep2.Pushed != 0 || rep2.Pulled != 0 || rep2.Updated != 0 || rep2.Deleted != 0 {
		t.Fatalf("expected idempotent second sync, got %+v", rep2)
	}

	// Delete local exam -> DELETE propagated to CalDAV server.
	d.DeleteExamByID(exID, now.Add(2*time.Minute))
	rep3, err := SyncDiary(context.Background(), client, d, now.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("delete SyncDiary: %v", err)
	}
	if rep3.Deleted != 1 {
		t.Fatalf("expected deleted=1, got %+v", rep3)
	}
	mu.Lock()
	left := len(store)
	mu.Unlock()
	if left != 2 {
		t.Fatalf("expected 2 events left on server (activity + ext-1), got %d", left)
	}
}
