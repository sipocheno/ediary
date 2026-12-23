package bot

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
)

func TestBotWeeklyWrappedAndReminder(t *testing.T) {
	now := time.Date(2026, 10, 18, 19, 2, 0, 0, time.UTC) // Sunday 19:02 (rest day evening window)
	fake := newFakeTGServer(t)
	st, err := storage.OpenSQLite(filepath.Join(t.TempDir(), "bot_ww.db"), "ru")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()

	if _, err := st.UpdateWithMeta(domain.OriginTG, "seed", func(d *domain.Diary) error {
		d.Settings.Language = "ru"
		d.Settings.RestWeekdays = []int{6} // Sunday
		d.AddHomework(domain.HomeworkInput{
			Subject: "Физика",
			Task:    "Лабораторная",
			DueDate: "2026-10-15",
		}, now)
		d.AddGrade(domain.GradeInput{
			Subject:  "Физика",
			Value100: 500,
			Weight:   1.0,
			Period:   1,
			Date:     now,
		}, now)
		return nil
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	b, err := New(Options{
		Store: st,
		Config: config.Config{
			Telegram: config.TelegramConfig{
				APIBaseURL:     fake.srv.URL,
				AllowedUserIDs: []int64{42},
				PollTimeoutSec: 1,
				Reminders: config.TelegramRemindersConfig{
					Enabled: true,
				},
			},
		},
		Token: "test-token",
		NowFn: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("New bot: %v", err)
	}
	b.auth.EnsureChatRecorded(User{ID: 42, FirstName: "Test"}, 42, "private")

	// /weekly sends guided review with triage buttons.
	b.handleMessage(context.Background(), &Message{
		Chat: Chat{ID: 42, Type: "private"},
		From: &User{ID: 42, FirstName: "Test"},
		Text: "/weekly",
	})
	// /wrapped sends Academic Wrapped card.
	b.handleMessage(context.Background(), &Message{
		Chat: Chat{ID: 42, Type: "private"},
		From: &User{ID: 42, FirstName: "Test"},
		Text: "/wrapped 0",
	})
	// Sunday evening reminder fires when current week's review is not yet completed.
	b.checkReminders(context.Background())

	var sawWeekly, sawWrapped, sawReminder bool
	for _, c := range fake.allCalls() {
		txt, _ := c.body["text"].(string)
		if strings.Contains(txt, "Триаж") || strings.Contains(txt, "ОБЗОР") {
			sawWeekly = true
		}
		if strings.Contains(txt, "WRAPPED") {
			sawWrapped = true
		}
		if strings.Contains(txt, "Время еженедельного обзора") {
			sawReminder = true
		}
	}
	if !sawWeekly || !sawWrapped || !sawReminder {
		t.Fatalf("expected weekly=%v wrapped=%v reminder=%v; calls=%+v", sawWeekly, sawWrapped, sawReminder, fake.allCalls())
	}
}
