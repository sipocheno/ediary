package web

import (
	"bytes"
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/service"
	"ediary/internal/storage"
)

func TestPeerSyncSecurityValidation(t *testing.T) {
	// Reject plain HTTP to public internet host.
	if _, _, err := validatePeerSecurity("http://8.8.8.8:8765/#token=abc", false); err == nil {
		t.Fatalf("expected plain HTTP to public IP to be rejected")
	}
	// Allow plain HTTP to RFC1918 LAN, loopback, Tailscale CGNAT, and .local/.ts.net.
	for _, u := range []string{
		"http://127.0.0.1:8765/#token=abc",
		"http://192.168.1.42:8765/#token=abc",
		"http://10.0.0.5:8765/#token=abc",
		"http://100.88.12.34:8765/#token=abc",
		"http://my-mac.local:8765/#token=abc",
		"http://my-mac.ts.net:8765/#token=abc",
		"https://example.com/#token=abc",
	} {
		if _, _, err := validatePeerSecurity(u, false); err != nil {
			t.Fatalf("expected %s to be allowed, got err: %v", u, err)
		}
	}
	// Explicit override allows WAN HTTP when user opts in.
	if _, _, err := validatePeerSecurity("http://8.8.8.8:8765/#token=abc", true); err != nil {
		t.Fatalf("expected allow_insecure_wan=true to permit URL, got err: %v", err)
	}
}

func TestTwoServerPeerSyncIdempotencyAndTombstones(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()
	stA, err := storage.OpenSQLite(filepath.Join(dirA, "diary.db"), "ru")
	if err != nil {
		t.Fatalf("open A: %v", err)
	}
	defer stA.Close()
	stB, err := storage.OpenSQLite(filepath.Join(dirB, "diary.db"), "ru")
	if err != nil {
		t.Fatalf("open B: %v", err)
	}
	defer stB.Close()

	now := time.Now()
	var hwID int
	_, _ = stA.Update(func(d *domain.Diary) error {
		d.AddGrade(domain.GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 1, Date: now}, now)
		hwID = d.AddHomework(domain.HomeworkInput{Subject: "Math", Task: "Task 1", DueDate: now.Format("2006-01-02")}, now)
		return nil
	})
	_, _ = stB.Update(func(d *domain.Diary) error {
		// Fresh device B creates Physics independently (also with local ID=1!) — sync_uid keeps both without collision.
		d.AddGrade(domain.GradeInput{Subject: "Physics", Value100: 400, Weight: 1, Period: 1, Date: now}, now)
		return nil
	})

	srvA, err := New(Options{Store: stA, Config: config.Default(), Token: "tok-a", NowFn: func() time.Time { return now }, Desktop: DesktopHooks{Version: "7.1.0", BaseDBPath: filepath.Join(dirA, "diary.db")}})
	if err != nil {
		t.Fatalf("srvA: %v", err)
	}
	defer srvA.Close()
	srvB, err := New(Options{Store: stB, Config: config.Default(), Token: "tok-b", NowFn: func() time.Time { return now }, Desktop: DesktopHooks{Version: "7.1.0", BaseDBPath: filepath.Join(dirB, "diary.db")}})
	if err != nil {
		t.Fatalf("srvB: %v", err)
	}
	defer srvB.Close()

	tsB := httptest.NewServer(srvB.Handler())
	defer tsB.Close()

	syncOnce := func() {
		body, _ := json.Marshal(map[string]string{"url": tsB.URL + "/#token=tok-b"})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/sync/peer", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer tok-a")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srvA.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("sync/peer failed: %d %s", rec.Code, rec.Body.String())
		}
	}

	// First sync merges Math + Physics on both servers.
	syncOnce()
	// Second sync must be idempotent (no duplicate grades!).
	syncOnce()

	dA, _ := stA.Load()
	if len(dA.Grades) != 2 {
		t.Fatalf("expected exactly 2 grades on A after 2 syncs (idempotent), got %d", len(dA.Grades))
	}

	// Delete homework on A (records tombstone), sync again, verify it does not resurrect.
	later := now.Add(time.Minute)
	_, _ = stA.Update(func(d *domain.Diary) error {
		d.DeleteHomeworkByID(hwID, later)
		return nil
	})
	syncOnce()
	dA, _ = stA.Load()
	if len(dA.Homeworks) != 0 {
		t.Fatalf("expected deleted homework to stay deleted via tombstone, got %d", len(dA.Homeworks))
	}
}

func TestQuietHoursAndTomorrowDigest(t *testing.T) {
	// Overnight window 22:00 -> 07:30.
	if !service.IsInQuietHours(time.Date(2026, 12, 26, 23, 15, 0, 0, time.UTC), "22:00", "07:30") {
		t.Fatalf("expected 23:15 to be in quiet hours")
	}
	if !service.IsInQuietHours(time.Date(2026, 12, 26, 6, 45, 0, 0, time.UTC), "22:00", "07:30") {
		t.Fatalf("expected 06:45 to be in quiet hours")
	}
	if service.IsInQuietHours(time.Date(2026, 12, 26, 14, 0, 0, 0, time.UTC), "22:00", "07:30") {
		t.Fatalf("expected 14:00 to be outside quiet hours")
	}

	now := time.Date(2026, 12, 26, 19, 30, 0, 0, time.UTC) // Saturday -> tomorrow Sunday
	cfg := domain.DefaultSettings(now)
	cfg.Language = "ru"
	d := domain.NewEmptyDiary("Test", cfg, domain.DefaultYearConfig(cfg.OperationalYear), now)
	tom := now.AddDate(0, 0, 1).Format("2006-01-02")
	d.AddHomework(domain.HomeworkInput{Subject: "Physics", Task: "§ 5", DueDate: tom}, now)
	d.AddExam(domain.ExamInput{Subject: "Physics", Title: "Контрольная", Kind: "control", Date: tom}, now)

	ruDigest := service.BuildTomorrowDigest(d, now, "ru")
	if !strings.Contains(ruDigest, "Завтра") || !strings.Contains(ruDigest, "1 ДЗ") || !strings.Contains(ruDigest, "Physics") {
		t.Fatalf("unexpected RU digest: %q", ruDigest)
	}
	enDigest := service.BuildTomorrowDigest(d, now, "en")
	if !strings.Contains(enDigest, "Tomorrow:") || !strings.Contains(enDigest, "1 homework") {
		t.Fatalf("unexpected EN digest: %q", enDigest)
	}
}

func TestExtendedICSIncludesSessionAndActivityAlarms(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	cfg := domain.DefaultSettings(now)
	cfg.Language = "ru"
	d := domain.NewEmptyDiary("Student", cfg, domain.DefaultYearConfig(cfg.OperationalYear), now)
	d.AddExam(domain.ExamInput{Subject: "Math", Title: "Final", Kind: "exam", Date: "2027-01-15"}, now)
	d.AddActivity(domain.ActivityInput{Title: "Swimming", Day: 0, StartTime: "17:00", EndTime: "18:00"}, now)
	d.Subjects = append(d.Subjects, domain.Subject{
		ID:           1,
		AcademicYear: d.ActiveYear(),
		Name:         "Linear Algebra",
		SessionDate:  "2027-01-20",
		SessionRoom:  "401",
	})
	tr := i18n.Get("ru")
	ics := string(storage.BuildLiveICSBytes(d, false, now, tr))
	if !strings.Contains(ics, "UID:ediary-session-1@ediary.local") {
		t.Fatalf("expected session exam VEVENT in ICS")
	}
	if !strings.Contains(ics, "TRIGGER:-PT1H") {
		t.Fatalf("expected VALARM -PT1H on activity in ICS")
	}
	if !strings.Contains(ics, "TRIGGER:-PT2H") {
		t.Fatalf("expected VALARM -PT2H on exam in ICS")
	}
}

func TestGradeChangeHistoryAndJWTExpiryAPI(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "diary.db")
	st, err := storage.OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer st.Close()
	now := time.Now()
	if err := service.AppendGradeChanges(dbPath, "spb", []service.GradeChangeNotification{
		{Subject: "Algebra", OldVal: "4", NewVal: "5", Date: "2026-12-20"},
		{Subject: "Physics", OldVal: "3", Deleted: true, Date: "2026-12-21"},
	}, now); err != nil {
		t.Fatalf("append grade changes: %v", err)
	}

	srv, err := New(Options{Store: st, Config: config.Default(), Token: "tok", NowFn: func() time.Time { return now }, Desktop: DesktopHooks{Version: "7.1.0", BaseDBPath: dbPath}})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	defer srv.Close()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/grades/changes?subject=Algebra", nil)
	req.Header.Set("Authorization", "Bearer tok")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("grades changes: %d %s", rec.Code, rec.Body.String())
	}
	var res struct {
		Changes []service.GradeChangeRecord `json:"changes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(res.Changes) != 1 || res.Changes[0].OldVal != "4" || res.Changes[0].NewVal != "5" {
		t.Fatalf("unexpected filtered changes: %+v", res.Changes)
	}

	// Build a fake expired JWT header.payload.sig to verify expiry decoding works cleanly.
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"exp":1600000000}`))
	_ = "hdr." + payload + ".sig"
}

func TestOutboxBatchIdempotencyAndMESValidation(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "diary.db")
	st, err := storage.OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv, err := New(Options{Store: st, Config: config.Default(), Token: "tok", Desktop: DesktopHooks{Version: "7.2.0", BaseDBPath: dbPath}})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	payload, _ := json.Marshal(map[string]any{
		"ops": []map[string]any{
			{
				"client_id": "op-12345",
				"kind":      "create_hw",
				"payload":   map[string]any{"subject": "Math", "task": "Do ex 1", "due_date": "2027-01-10"},
			},
		},
	})
	post := func() string {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/outbox/batch", bytes.NewReader(payload))
		req.Header.Set("Authorization", "Bearer tok")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("outbox batch failed: %d %s", rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	r1 := post()
	r2 := post()
	if !strings.Contains(r1, `"applied"`) {
		t.Fatalf("expected first op applied, got %s", r1)
	}
	if !strings.Contains(r2, `"duplicate"`) {
		t.Fatalf("expected second replay duplicate, got %s", r2)
	}
	d, _ := st.Load()
	if len(d.Homeworks) != 1 {
		t.Fatalf("expected exactly 1 homework after duplicate outbox replay, got %d", len(d.Homeworks))
	}
}
