package storage

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

func TestWeeklyReviewSQLiteAndJSONRoundTrip(t *testing.T) {
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	dbPath := filepath.Join(t.TempDir(), "diary.db")

	st, err := OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()

	_, err = st.UpdateWithMeta(domain.OriginTUI, "Save weekly review", func(d *domain.Diary) error {
		d.UpsertWeeklyReviewForWeek(domain.WeeklyReviewInput{
			WeekStart:       "2026-10-12",
			HealthScore:     82,
			FocusMinutes:    210,
			GradesCount:     5,
			DoneHomeworks:   4,
			OverdueResolved: 2,
			WinNote:         "Great math week",
			FocusNote:       "Physics lab",
		}, now)
		return nil
	})
	if err != nil {
		t.Fatalf("UpdateWithMeta: %v", err)
	}

	reloaded, err := st.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(reloaded.WeeklyReviews) != 1 || reloaded.WeeklyReviews[0].WinNote != "Great math week" || reloaded.WeeklyReviews[0].HealthScore != 82 {
		t.Fatalf("SQLite weekly review round-trip mismatch: %+v", reloaded.WeeklyReviews)
	}

	// JSON store round-trip
	jsonPath := filepath.Join(t.TempDir(), "diary.json")
	js := NewJSONStore(jsonPath, "en")
	if err := js.Save(reloaded); err != nil {
		t.Fatalf("JSON Save: %v", err)
	}
	jLoaded, err := js.Load()
	if err != nil {
		t.Fatalf("JSON Load: %v", err)
	}
	if len(jLoaded.WeeklyReviews) != 1 || jLoaded.WeeklyReviews[0].FocusNote != "Physics lab" {
		t.Fatalf("JSON weekly review round-trip mismatch: %+v", jLoaded.WeeklyReviews)
	}
}

func TestBuildWrappedHTMLZeroJSAndXSSEscaping(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	d := domain.NewEmptyDiary(`<script>alert("owner")</script>`, domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	d.AddGrade(domain.GradeInput{
		Subject:  `<img src=x onerror=alert(1)>`,
		Value100: 500,
		Weight:   1.0,
		Period:   1,
		Date:     now,
	}, now)
	d.AddStudySession(domain.StudySessionInput{
		Subject:     `<img src=x onerror=alert(1)>`,
		Minutes:     45,
		CompletedAt: now,
	}, now)

	rep := domain.BuildWrappedReport(d, d.ActiveYear(), 0, now)
	htmlBytes, err := BuildWrappedHTMLBytes(rep, i18n.Get(i18n.LangRU))
	if err != nil {
		t.Fatalf("BuildWrappedHTMLBytes: %v", err)
	}
	out := string(htmlBytes)
	if strings.Contains(strings.ToLower(out), "<script") {
		t.Fatalf("Wrapped HTML must not contain any <script> tags")
	}
	if strings.Contains(out, `<img src=x onerror=alert(1)>`) {
		t.Fatalf("Unescaped XSS payload found in Wrapped HTML")
	}
	if !strings.Contains(out, "&lt;img src=x onerror=alert(1)&gt;") {
		t.Fatalf("Expected escaped subject name in Wrapped HTML")
	}
	if !strings.Contains(out, "<svg") {
		t.Fatalf("Expected embedded SVG charts in Wrapped HTML")
	}
}
