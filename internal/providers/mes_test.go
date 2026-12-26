package providers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ediary/internal/domain"
)

func TestMESProviderFixturesAndAnonymize(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/family/web/v1/profile", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"children": [{
				"id": 9001,
				"surname": "Петров",
				"firstname": "Максим",
				"school_name": "ГБОУ Школа №123",
				"class_name": "10Б"
			}]
		}`))
	})
	mux.HandleFunc("/api/family/web/v1/marks", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"periods": [
				{"number": 1, "name": "1 полугодие", "start": "2026-09-01", "end": "2026-12-28"},
				{"number": 2, "name": "2 полугодие", "start": "2027-01-12", "end": "2027-05-31"}
			],
			"payload": [
				{"id": "m1", "subject_id": "s1", "subject_name": "Алгебра", "value": "5", "weight": 2, "control_form_name": "Контрольная работа", "date": "2026-10-12", "period_number": 1},
				{"id": "m2", "subject_id": "s1", "subject_name": "Алгебра", "value": "4", "is_exam": true, "control_form_name": "За полугодие", "date": "2026-12-25", "period_number": 1},
				{"id": "m3", "subject_id": "s1", "subject_name": "Алгебра", "value": "!", "comment": "Не принес циркуль", "date": "2026-10-13", "period_number": 1},
				{"id": "m4", "subject_id": "s1", "subject_name": "Алгебра", "value": "Н", "date": "2026-10-14", "period_number": 1}
			]
		}`))
	})
	mux.HandleFunc("/api/family/web/v1/homeworks", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"payload": [
				{"id": "h1", "subject_id": "s1", "subject_name": "Алгебра", "description": "Решить задачи №1-5", "date": "2026-12-26"}
			]
		}`))
	})
	mux.HandleFunc("/api/family/web/v1/schedule", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"activities": [
				{"id": "l1", "subject_id": "s1", "subject_name": "Алгебра", "date": "2026-12-25", "begin_time": "08:30", "end_time": "09:15", "lesson_number": 1, "room_number": "214"}
			]
		}`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	mes := NewMESProvider(srv.URL)
	tok := makeTestJWT(time.Now().Add(2 * time.Hour).Unix())
	profiles, err := mes.ListProfiles(context.Background(), Session{Token: tok}, nil)
	if err != nil || len(profiles) != 1 || profiles[0].ExternalID != "9001" {
		t.Fatalf("ListProfiles failed: %+v err=%v", profiles, err)
	}
	bundle, err := mes.FetchBundle(context.Background(), profiles[0], FetchOptions{
		Session: Session{Token: tok},
		Now:     time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("FetchBundle failed: %v", err)
	}
	if bundle.PeriodMode != domain.PeriodModeSemesters {
		t.Fatalf("expected semesters auto-detected from 2 half-year periods, got %q", bundle.PeriodMode)
	}
	if len(bundle.Grades) != 1 || bundle.Grades[0].Weight != 2.0 {
		t.Fatalf("expected 1 regular grade with real weight=2, got %+v", bundle.Grades)
	}
	if len(bundle.FinalGrades) != 1 || bundle.FinalGrades[0].RawValue != "4" {
		t.Fatalf("expected 1 isolated final grade, got %+v", bundle.FinalGrades)
	}
	if len(bundle.Remarks) != 1 || bundle.Remarks[0].Text != "Не принес циркуль" {
		t.Fatalf("expected 1 isolated remark from MES, got %+v", bundle.Remarks)
	}
	if len(bundle.Attendance) != 1 || bundle.Attendance[0].Kind != domain.AttendAbsent {
		t.Fatalf("expected 1 isolated attendance mark from MES, got %+v", bundle.Attendance)
	}

	// Verify PII scrubbing removes names, schools, comments, emails, phones, and tokens.
	scrubbed := ScrubJSONAnonymized([]byte(`{"surname":"Иванов","school_name":"Школа №1","comment":"Иванов звонить +7 999 123-45-67","note":"звонить +7 999 123-45-67 или a@b.ru","weight":2}`))
	m := scrubbed.(map[string]any)
	if m["surname"] != "[REDACTED]" || m["school_name"] != "[REDACTED]" || m["comment"] != "[REDACTED]" || m["weight"] != float64(2) {
		t.Fatalf("unexpected scrubbed output: %+v", m)
	}
	if s := m["note"].(string); s != "звонить [PHONE] или [EMAIL]" {
		t.Fatalf("expected phone/email scrubbed, got %q", s)
	}
}
