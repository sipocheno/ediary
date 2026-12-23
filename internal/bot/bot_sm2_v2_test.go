package bot

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
)

func TestBotCramClozeAndExportAnki(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	st, err := storage.OpenSQLite(filepath.Join(t.TempDir(), "bot_sm2.db"), "ru")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()
	fake := newFakeTGServer(t)

	var cardID int
	if _, err := st.UpdateWithMeta(domain.OriginTUI, "seed", func(d *domain.Diary) error {
		d.Settings.Language = "ru"
		cardID = d.AddReviewCard(domain.ReviewCardInput{
			Subject: "Физика",
			Prompt:  "F = {{m*a::2-й закон}}",
			Answer:  "Второй закон Ньютона",
		}, now)
		// Push next review into future to confirm Cram works on non-due cards without changing it.
		d.ReviewCards[0].NextReview = "2027-01-10"
		d.ReviewCards[0].IntervalDays = 14
		d.ReviewCards[0].EaseFactor = 2.6
		return nil
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	b, err := New(Options{
		Store:  st,
		Config: config.Config{Telegram: config.TelegramConfig{APIBaseURL: fake.srv.URL, AllowedUserIDs: []int64{42}, PollTimeoutSec: 1}},
		Token:  "test-token",
		NowFn:  func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("bot.New: %v", err)
	}
	ctx := context.Background()

	lastText := func(method string) string {
		calls := fake.allCalls()
		for i := len(calls) - 1; i >= 0; i-- {
			if calls[i].method == method {
				if txt, ok := calls[i].body["text"].(string); ok {
					return txt
				}
			}
		}
		return ""
	}

	// 1. /review cram Физика -> masked Cloze hint rendered, Cram banner shown.
	b.ProcessUpdate(ctx, Update{UpdateID: 1, Message: &Message{MessageID: 1, From: &User{ID: 42}, Chat: Chat{ID: 42, Type: "private"}, Text: "/review cram Физика"}})
	sent := lastText("sendMessage")
	if !strings.Contains(sent, "[2-й закон]") || !strings.Contains(sent, "Cram") {
		t.Fatalf("expected masked cloze + Cram header, got: %s", sent)
	}

	// 2. Press Reveal -> bold answer inline.
	b.ProcessUpdate(ctx, Update{UpdateID: 2, CallbackQuery: &CallbackQuery{ID: "cb1", From: User{ID: 42}, Message: &Message{MessageID: 100, Chat: Chat{ID: 42}}, Data: "rv:rev:" + strconv.Itoa(cardID)}})
	revMsg := lastText("editMessageText")
	if !strings.Contains(revMsg, "<b>m*a</b>") {
		t.Fatalf("expected revealed cloze answer, got: %s", revMsg)
	}

	// 3. Cram Again -> re-queued without changing SM-2 schedule!
	b.ProcessUpdate(ctx, Update{UpdateID: 3, CallbackQuery: &CallbackQuery{ID: "cb2", From: User{ID: 42}, Message: &Message{MessageID: 100, Chat: Chat{ID: 42}}, Data: "rv:ca:" + strconv.Itoa(cardID)}})
	dAfter, _ := st.Load()
	rc := dAfter.ReviewCards[0]
	if rc.NextReview != "2027-01-10" || rc.IntervalDays != 14 || rc.EaseFactor != 2.6 || rc.Lapses != 0 || rc.TotalReviews != 0 {
		t.Fatalf("Cram mutated SM-2 card schedule: %+v", rc)
	}

	// 4. Cram Got It -> finishes sprint.
	b.ProcessUpdate(ctx, Update{UpdateID: 4, CallbackQuery: &CallbackQuery{ID: "cb3", From: User{ID: 42}, Message: &Message{MessageID: 100, Chat: Chat{ID: 42}}, Data: "rv:cg:" + strconv.Itoa(cardID)}})
	if !strings.Contains(lastText("editMessageText"), "завершён") {
		t.Fatalf("expected Cram finished message, got: %s", lastText("editMessageText"))
	}

	// 5. /export anki sends a .tsv document.
	b.ProcessUpdate(ctx, Update{UpdateID: 5, Message: &Message{MessageID: 2, From: &User{ID: 42}, Chat: Chat{ID: 42, Type: "private"}, Text: "/export anki"}})
	foundDoc := false
	for _, c := range fake.allCalls() {
		if c.method == "sendDocument" && strings.Contains(c.rawBody, ".tsv") && strings.Contains(c.rawBody, "{{c1::m*a::2-й закон}}") {
			foundDoc = true
		}
	}
	if !foundDoc {
		t.Fatalf("expected /export anki to send .tsv with Anki cloze syntax")
	}
}
