package service

import (
	"testing"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
)

func TestDigestSchedulerFiresOncePerDayAndRespectsQuietHours(t *testing.T) {
	st, err := storage.OpenSQLite(":memory:", "ru")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Date(2026, 12, 26, 19, 35, 0, 0, time.Local)
	_, _ = st.Update(func(d *domain.Diary) error {
		d.Settings.Language = "ru"
		d.AddHomework(domain.HomeworkInput{
			Subject: "Физика",
			Task:    "§12",
			DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"),
		}, now)
		return nil
	})

	cfg := config.Default()
	cfg.Desktop.Notifications = true
	cfg.Desktop.EveningDigestEnabled = true
	cfg.Desktop.EveningDigestTime = "19:30"
	cfg.Desktop.QuietHoursEnabled = true
	cfg.Desktop.QuietHoursStart = "19:00"
	cfg.Desktop.QuietHoursEnd = "20:00"

	sent := 0
	sched := NewDigestScheduler(st, func() config.Config { return cfg }, func() time.Time { return now }, func(title, body string) error {
		sent++
		return nil
	})

	if ok, _ := sched.CheckNow(); ok || sent != 0 {
		t.Fatalf("expected quiet hours to suppress digest")
	}
	cfg.Desktop.QuietHoursEnabled = false
	if ok, msg := sched.CheckNow(); !ok || sent != 1 || msg == "" {
		t.Fatalf("expected digest to fire once, ok=%v sent=%d msg=%q", ok, sent, msg)
	}
	// Second check same day must not duplicate.
	if ok, _ := sched.CheckNow(); ok || sent != 1 {
		t.Fatalf("expected digest not to repeat same day, ok=%v sent=%d", ok, sent)
	}
	// Next day fires again.
	now = now.AddDate(0, 0, 1)
	if ok, _ := sched.CheckNow(); !ok || sent != 2 {
		t.Fatalf("expected digest to fire next day, ok=%v sent=%d", ok, sent)
	}
}
