package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/storage"
)

const reminderWindowMinutes = 5

func parseHHMMMinutes(hhmm string) (int, bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(hhmm))
	if err != nil {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

func inReminderWindow(now time.Time, targetHHMM string) bool {
	targetMin, ok := parseHHMMMinutes(targetHHMM)
	if !ok {
		return false
	}
	local := now.In(time.Local)
	nowMin := local.Hour()*60 + local.Minute()
	return nowMin >= targetMin && nowMin < targetMin+reminderWindowMinutes
}

func (b *Bot) runScheduler(ctx context.Context) {
	interval := b.schedInterval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	b.checkReminders(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.checkReminders(ctx)
		}
	}
}

// checkReminders evaluates morning/evening daily digests and optional before-lesson alerts.
// State keys are persisted in SQLite bot_state to guarantee idempotency across ticks and restarts.
func (b *Bot) checkReminders(ctx context.Context) {
	if !b.remindersEnabled() {
		return
	}
	users := b.auth.PairedChats()
	if len(users) == 0 {
		return
	}

	now := b.now().In(time.Local)
	todayKey := now.Format("2006-01-02")
	remCfg := b.cfg.Telegram.Reminders

	var d *domain.Diary
	if err := b.withDiary(false, func(loaded *domain.Diary) error {
		d = loaded.Clone()
		return nil
	}); err != nil || d == nil {
		return
	}
	tr := i18n.Get(d.Settings.Language)
	openKB := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.OpenMenuBtn, "nav:home")}},
	}

	// 1. Morning digest.
	if remCfg.MorningTime != "" && inReminderWindow(now, remCfg.MorningTime) {
		if last, err := b.store.GetBotState(stateKeyMorningDate); err == nil && last != todayKey {
			if text := b.buildMorningDigest(d, now, tr); text != "" {
				b.broadcast(ctx, users, text, openKB)
			}
			_ = b.store.SetBotState(stateKeyMorningDate, todayKey)
		}
	}

	// 2. Evening digest.
	if remCfg.EveningTime != "" && inReminderWindow(now, remCfg.EveningTime) {
		if last, err := b.store.GetBotState(stateKeyEveningDate); err == nil && last != todayKey {
			if text := b.buildEveningDigest(d, now, tr); text != "" {
				b.broadcast(ctx, users, text, openKB)
			}
			_ = b.store.SetBotState(stateKeyEveningDate, todayKey)
		}
	}

	// 3. Before-lesson alert.
	if remCfg.BeforeLessonMin > 0 {
		live := d.LiveLessonStatus(now)
		if (live.State == domain.LiveLessonBreak || live.State == domain.LiveLessonUpcoming) &&
			live.NextLesson != nil &&
			live.MinutesLeft > 0 && live.MinutesLeft <= remCfg.BeforeLessonMin {
			alertKey := fmt.Sprintf("%s:%d", todayKey, live.NextLesson.ID)
			if last, err := b.store.GetBotState(stateKeyLessonAlert); err == nil && last != alertKey {
				roomSuffix := ""
				if live.NextLesson.Room != "" {
					roomSuffix = fmt.Sprintf(", %s %s", tr.Dash.RoomShort, live.NextLesson.Room)
				}
				lessonTitle := tr.FormatLessonShort(live.NextLessonNumber, live.NextLesson.Subject)
				text := fmt.Sprintf(
					tr.Bot.LessonAlertFmt,
					live.MinutesLeft,
					esc(lessonTitle),
					esc(live.NextLesson.StartTime),
					esc(roomSuffix),
				)
				b.broadcast(ctx, users, text, openKB)
				_ = b.store.SetBotState(stateKeyLessonAlert, alertKey)
			}
		}
	}
}

func (b *Bot) broadcast(ctx context.Context, users []storage.BotUser, text string, kb *InlineKeyboardMarkup) {
	for _, u := range users {
		if u.ChatID == 0 {
			continue
		}
		if _, err := b.client.SendMessage(ctx, u.ChatID, text, kb); err != nil && ctx.Err() == nil {
			fmt.Fprintf(b.stderr, "Reminder send error (chat %d): %v\n", u.ChatID, err)
		}
	}
}

func (b *Bot) buildMorningDigest(d *domain.Diary, now time.Time, tr i18n.Catalog) string {
	var sb strings.Builder
	todayStr := now.Format("2006-01-02")
	fmt.Fprintf(&sb, tr.Bot.MorningTitleFmt+"\n\n", esc(d.Owner), esc(todayStr))

	dayIdx := int(now.Weekday()) - 1
	parity := domain.CurrentWeekParity(now)
	if dayIdx >= 0 && dayIdx < domain.WeekdayCount {
		lessons := d.LessonsForDay(dayIdx, parity)
		sb.WriteString(tr.Bot.TodaySchedHeader + "\n")
		if len(lessons) == 0 {
			sb.WriteString("<i>" + esc(strings.TrimSpace(tr.Dash.NoLessons)) + "</i>\n")
		} else {
			for i, l := range lessons {
				timeRange := l.StartTime
				if endStr := d.LessonEndTime(l.StartTime); endStr != "" {
					timeRange = fmt.Sprintf("%s–%s", l.StartTime, endStr)
				}
				room := ""
				if l.Room != "" {
					room = fmt.Sprintf(" (%s %s)", tr.Dash.RoomShort, l.Room)
				}
				fmt.Fprintf(&sb, "%d. <code>%s</code> <b>%s</b>%s\n", i+1, esc(timeRange), esc(l.Subject), esc(room))
			}
		}
		sb.WriteByte('\n')
	}

	var dueToday, overdue []domain.Homework
	for _, h := range d.FilterHomeworks("", true) {
		days, ok := domain.DaysUntilDue(h.DueDate, now)
		if !ok {
			continue
		}
		switch {
		case days < 0:
			overdue = append(overdue, h)
		case days == 0:
			dueToday = append(dueToday, h)
		}
	}
	if len(overdue) > 0 {
		sb.WriteString(tr.Bot.OverdueHWHeader + "\n")
		for _, h := range overdue {
			fmt.Fprintf(&sb, "• <b>%s</b> (%s) — %s\n", esc(h.Subject), esc(h.DueDate), esc(h.Task))
		}
		sb.WriteByte('\n')
	}
	if len(dueToday) > 0 {
		fmt.Fprintf(&sb, "📝 <b>%s</b>\n", esc(tr.Bot.BtnToday))
		for _, h := range dueToday {
			fmt.Fprintf(&sb, "• <b>%s</b> — %s\n", esc(h.Subject), esc(h.Task))
		}
		sb.WriteByte('\n')
	}

	var soonExams []domain.Exam
	for _, ex := range d.FilterExams("", true, now) {
		if days, ok := domain.DaysUntilDue(ex.Date, now); ok && days >= 0 && days <= 3 {
			soonExams = append(soonExams, ex)
		}
	}
	if len(soonExams) > 0 {
		sb.WriteString(tr.Bot.UpcomingExamsHeader + "\n")
		for _, ex := range soonExams {
			days, ok := domain.DaysUntilDue(ex.Date, now)
			fmt.Fprintf(&sb, "• <b>%s</b> — %s (%s)\n", esc(ex.Subject), esc(ex.Title), esc(tr.FormatCountdown(ex.Date, days, ok)))
		}
	}

	return strings.TrimSpace(sb.String())
}

func (b *Bot) buildEveningDigest(d *domain.Diary, now time.Time, tr i18n.Catalog) string {
	var sb strings.Builder
	todayStr := now.Format("2006-01-02")
	fmt.Fprintf(&sb, tr.Bot.EveningTitleFmt+"\n\n", esc(d.Owner), esc(todayStr))

	var dueTomorrow, overdue []domain.Homework
	for _, h := range d.FilterHomeworks("", true) {
		days, ok := domain.DaysUntilDue(h.DueDate, now)
		if !ok {
			continue
		}
		switch {
		case days < 0:
			overdue = append(overdue, h)
		case days == 1:
			dueTomorrow = append(dueTomorrow, h)
		}
	}
	if len(overdue) > 0 {
		sb.WriteString(tr.Bot.OverdueHWHeader + "\n")
		for _, h := range overdue {
			fmt.Fprintf(&sb, "• <b>%s</b> (%s) — %s\n", esc(h.Subject), esc(h.DueDate), esc(h.Task))
		}
		sb.WriteByte('\n')
	}
	if len(dueTomorrow) > 0 {
		sb.WriteString(tr.Bot.TomorrowHWHeader + "\n")
		for _, h := range dueTomorrow {
			fmt.Fprintf(&sb, "• <b>%s</b> — %s\n", esc(h.Subject), esc(h.Task))
		}
		sb.WriteByte('\n')
	}

	var tomorrowExams []domain.Exam
	for _, ex := range d.FilterExams("", true, now) {
		if days, ok := domain.DaysUntilDue(ex.Date, now); ok && days == 1 {
			tomorrowExams = append(tomorrowExams, ex)
		}
	}
	if len(tomorrowExams) > 0 {
		sb.WriteString(tr.Bot.UpcomingExamsHeader + "\n")
		for _, ex := range tomorrowExams {
			fmt.Fprintf(&sb, "• <b>%s</b> — %s (%s)\n", esc(ex.Subject), esc(ex.Title), esc(ex.Kind))
		}
		sb.WriteByte('\n')
	}

	tomorrow := now.AddDate(0, 0, 1)
	tmrwDay := int(tomorrow.Weekday()) - 1
	if tmrwDay >= 0 && tmrwDay < domain.WeekdayCount {
		lessons := d.LessonsForDay(tmrwDay, domain.CurrentWeekParity(tomorrow))
		if len(lessons) > 0 {
			fmt.Fprintf(&sb, tr.Bot.TomorrowSchedHeader+"\n", esc(tr.Nav.Weekdays[tmrwDay]))
			for i, l := range lessons {
				fmt.Fprintf(&sb, "%d. <code>%s</code> <b>%s</b>\n", i+1, esc(l.StartTime), esc(l.Subject))
			}
		}
	}

	return strings.TrimSpace(sb.String())
}
