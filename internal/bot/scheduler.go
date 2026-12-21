package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"ediary/internal/config"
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
	delta := (nowMin - targetMin + 1440) % 1440
	return delta >= 0 && delta < reminderWindowMinutes
}

func reminderWindowDateKey(now time.Time, targetHHMM string) string {
	local := now.In(time.Local)
	if targetMin, ok := parseHHMMMinutes(targetHHMM); ok {
		nowMin := local.Hour()*60 + local.Minute()
		if nowMin < targetMin && (nowMin-targetMin+1440)%1440 < reminderWindowMinutes {
			return local.AddDate(0, 0, -1).Format("2006-01-02")
		}
	}
	return local.Format("2006-01-02")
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

// checkReminders evaluates Pomodoro timer completion alerts, morning/evening daily digests,
// and optional before-lesson alerts, honoring Holidays, ScheduleOverrides, and /mute.
func (b *Bot) checkReminders(ctx context.Context) {
	b.syncCommandsIfLangChanged(ctx)

	users := b.auth.PairedChats()
	if len(users) == 0 {
		return
	}

	now := b.now().In(time.Local)

	// 0. Check if a shared Pomodoro timer just finished -> log & notify chat.
	b.checkPomodoroCompletion(ctx, users, now)

	if !b.remindersEnabled() || b.isMuted(now) {
		return
	}

	todayKey := now.Format("2006-01-02")
	remCfg := b.cfg.Telegram.Reminders

	var d *domain.Diary
	if err := b.withDiary(false, func(loaded *domain.Diary) error {
		d = loaded.Clone()
		return nil
	}); err != nil || d == nil {
		return
	}

	// Silence all school reminders during configured Holidays (Part III.1).
	if _, onHol := d.IsHoliday(d.OperationalYear(), now); onHol {
		return
	}

	tr := i18n.Get(d.Settings.Language)
	openKB := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.OpenMenuBtn, "nav:home")}},
	}

	// 1. Morning digest.
	if remCfg.MorningTime != "" && inReminderWindow(now, remCfg.MorningTime) {
		winKey := reminderWindowDateKey(now, remCfg.MorningTime)
		if last, err := b.store.GetBotState(stateKeyMorningDate); err == nil && last != winKey {
			text := b.buildMorningDigest(d, now, tr)
			if text == "" {
				_ = b.store.SetBotState(stateKeyMorningDate, winKey)
			} else if b.broadcast(ctx, users, text, openKB) {
				_ = b.store.SetBotState(stateKeyMorningDate, winKey)
			}
		}
	}

	// 2. Evening digest.
	if remCfg.EveningTime != "" && inReminderWindow(now, remCfg.EveningTime) {
		winKey := reminderWindowDateKey(now, remCfg.EveningTime)
		if last, err := b.store.GetBotState(stateKeyEveningDate); err == nil && last != winKey {
			text := b.buildEveningDigest(d, now, tr)
			if text == "" {
				_ = b.store.SetBotState(stateKeyEveningDate, winKey)
			} else if b.broadcast(ctx, users, text, openKB) {
				_ = b.store.SetBotState(stateKeyEveningDate, winKey)
			}
		}
	}

	// 3. Before-lesson alert (supports upcoming, break, overrides, and back-to-back lessons).
	if remCfg.BeforeLessonMin > 0 {
		live := d.LiveLessonStatus(now)
		startsIn := live.NextStartsIn
		if startsIn <= 0 && (live.State == domain.LiveLessonBreak || live.State == domain.LiveLessonUpcoming) {
			startsIn = live.MinutesLeft
		}
		if !live.OnHoliday && live.NextLesson != nil && startsIn > 0 && startsIn <= remCfg.BeforeLessonMin &&
			(live.State == domain.LiveLessonBreak || live.State == domain.LiveLessonUpcoming || live.State == domain.LiveLessonInClass) {
			alertKey := fmt.Sprintf("%s:%d", todayKey, live.NextLesson.ID)
			if last, err := b.store.GetBotState(stateKeyLessonAlert); err == nil && last != alertKey {
				roomSuffix := ""
				if live.NextLesson.Room != "" {
					roomSuffix = fmt.Sprintf(", %s %s", tr.Dash.RoomShort, live.NextLesson.Room)
				}
				lessonTitle := tr.FormatLessonShort(live.NextLessonNumber, live.NextLesson.Subject)
				text := fmt.Sprintf(
					tr.Bot.LessonAlertFmt,
					startsIn,
					esc(lessonTitle),
					esc(live.NextLesson.StartTime),
					esc(roomSuffix),
				)
				if b.broadcast(ctx, users, text, openKB) {
					_ = b.store.SetBotState(stateKeyLessonAlert, alertKey)
				}
			}
		}
	}
}

func (b *Bot) checkPomodoroCompletion(ctx context.Context, users []storage.BotUser, now time.Time) {
	var needsFinish bool
	_ = b.withDiary(false, func(d *domain.Diary) error {
		if d.ActiveTimer != nil && d.ActiveTimer.Running && !d.ActiveTimer.Deadline.IsZero() && !now.Before(d.ActiveTimer.Deadline) {
			needsFinish = true
		}
		return nil
	})
	if !needsFinish {
		return
	}

	var alertText string
	var tr i18n.Catalog
	err := b.withDiaryLabeled(true, "Pomodoro finished", func(d *domain.Diary) error {
		if d.ActiveTimer == nil || !d.ActiveTimer.Running || d.ActiveTimer.Deadline.IsZero() || now.Before(d.ActiveTimer.Deadline) {
			return nil
		}
		tr = i18n.Get(d.Settings.Language)
		ts := *d.ActiveTimer
		presets := b.cfg.PomodoroPresets
		if len(presets) == 0 {
			presets := b.cfg.PomodoroPresets
			if len(presets) == 0 {
				presets = []config.PomodoroPreset{{Work: 25, Break: 5}}
			}

		}
		p := presets[max(0, ts.PresetIdx)%len(presets)]
		d.ActiveTimer = nil

		if !ts.OnBreak {
			d.AddStudySession(domain.StudySessionInput{
				Subject:     ts.Subject,
				Minutes:     p.Work,
				Notes:       "Pomodoro",
				TargetKind:  ts.TargetKind,
				TargetID:    ts.TargetID,
				TargetTitle: ts.TargetTitle,
				CompletedAt: ts.Deadline,
			}, now)
			alertText = fmt.Sprintf("🍅 <b>%s</b>\n%s", esc(tr.Focus.NotifyWorkT), esc(fmt.Sprintf(tr.Focus.NotifyWorkB, p.Work, tr.FormatStudySubject(ts.Subject), p.Break)))
		} else {
			alertText = fmt.Sprintf("☕ <b>%s</b>\n%s", esc(tr.Focus.NotifyBreakT), esc(tr.Focus.NotifyBreakB))
		}
		return nil
	})
	if err == nil && alertText != "" {
		kb := &InlineKeyboardMarkup{
			InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnFocus, "nav:fo"), btn(tr.Bot.OpenMenuBtn, "nav:home")}},
		}
		b.broadcast(ctx, users, alertText, kb)
	}
}

func (b *Bot) broadcast(ctx context.Context, users []storage.BotUser, text string, kb *InlineKeyboardMarkup) bool {
	delivered := false
	for _, u := range users {
		if u.ChatID == 0 {
			continue
		}
		if _, err := b.client.SendMessage(ctx, u.ChatID, text, kb); err != nil {
			if ctx.Err() == nil {
				fmt.Fprintf(b.stderr, "Reminder send error (chat %d): %v\n", u.ChatID, err)
			}
		} else {
			delivered = true
		}
	}
	return delivered
}

func (b *Bot) buildMorningDigest(d *domain.Diary, now time.Time, tr i18n.Catalog) string {
	var body strings.Builder
	hasContent := false

	lessons := d.EffectiveLessonsForDate(now)
	if len(lessons) > 0 {
		hasContent = true
		body.WriteString(tr.Bot.TodaySchedHeader + "\n")
		for i, l := range lessons {
			timeRange := l.StartTime
			if endStr := d.LessonEndTime(l.StartTime); endStr != "" {
				timeRange = fmt.Sprintf("%s–%s", l.StartTime, endStr)
			}
			room := ""
			if l.Room != "" {
				room = fmt.Sprintf(" (%s %s)", tr.Dash.RoomShort, l.Room)
			}
			ovTag := ""
			if l.Overridden {
				ovTag = " " + tr.Schedule.OverrideTag
			}
			numPrefix := fmt.Sprintf("%d.", i+1)
			if bellNum := d.LessonBellNumber(l.StartTime); bellNum > 0 {
				numPrefix = fmt.Sprintf("%d.", bellNum)
			}
			fmt.Fprintf(&body, "%s <code>%s</code> <b>%s</b>%s%s\n", numPrefix, esc(timeRange), esc(l.Subject), esc(ovTag), esc(room))
		}
		body.WriteByte('\n')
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
		hasContent = true
		body.WriteString(tr.Bot.OverdueHWHeader + "\n")
		for _, h := range overdue {
			fmt.Fprintf(&body, "• <b>%s</b> (%s) — %s\n", esc(h.Subject), esc(h.DueDate), esc(h.Task))
		}
		body.WriteByte('\n')
	}
	if len(dueToday) > 0 {
		hasContent = true
		fmt.Fprintf(&body, "📝 <b>%s</b>\n", esc(tr.Bot.BtnToday))
		for _, h := range dueToday {
			fmt.Fprintf(&body, "• <b>%s</b> — %s\n", esc(h.Subject), esc(h.Task))
		}
		body.WriteByte('\n')
	}

	var soonExams []domain.Exam
	for _, ex := range d.FilterExams("", true, now) {
		if days, ok := domain.DaysUntilDue(ex.Date, now); ok && days >= 0 && days <= 3 {
			soonExams = append(soonExams, ex)
		}
	}
	if len(soonExams) > 0 {
		hasContent = true
		body.WriteString(tr.Bot.UpcomingExamsHeader + "\n")
		for _, ex := range soonExams {
			days, ok := domain.DaysUntilDue(ex.Date, now)
			fmt.Fprintf(&body, "• <b>%s</b> — %s (%s)\n", esc(ex.Subject), esc(ex.Title), esc(tr.FormatCountdown(ex.Date, days, ok)))
		}
	}

	if !hasContent {
		return ""
	}
	todayStr := now.Format("2006-01-02")
	return strings.TrimSpace(fmt.Sprintf(tr.Bot.MorningTitleFmt+"\n\n", esc(d.Owner), esc(todayStr)) + body.String())
}

func (b *Bot) buildEveningDigest(d *domain.Diary, now time.Time, tr i18n.Catalog) string {
	var body strings.Builder
	hasContent := false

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
		hasContent = true
		body.WriteString(tr.Bot.OverdueHWHeader + "\n")
		for _, h := range overdue {
			fmt.Fprintf(&body, "• <b>%s</b> (%s) — %s\n", esc(h.Subject), esc(h.DueDate), esc(h.Task))
		}
		body.WriteByte('\n')
	}
	if len(dueTomorrow) > 0 {
		hasContent = true
		body.WriteString(tr.Bot.TomorrowHWHeader + "\n")
		for _, h := range dueTomorrow {
			fmt.Fprintf(&body, "• <b>%s</b> — %s\n", esc(h.Subject), esc(h.Task))
		}
		body.WriteByte('\n')
	}

	var tomorrowExams []domain.Exam
	for _, ex := range d.FilterExams("", true, now) {
		if days, ok := domain.DaysUntilDue(ex.Date, now); ok && days == 1 {
			tomorrowExams = append(tomorrowExams, ex)
		}
	}
	if len(tomorrowExams) > 0 {
		hasContent = true
		body.WriteString(tr.Bot.TomorrowExamsHeader + "\n")
		for _, ex := range tomorrowExams {
			fmt.Fprintf(&body, "• <b>%s</b> — %s (%s)\n", esc(ex.Subject), esc(ex.Title), esc(ex.Kind))
		}
		body.WriteByte('\n')
	}

	tomorrow := now.AddDate(0, 0, 1)
	tmrwDay := int(tomorrow.Weekday()) - 1
	if lessons := d.EffectiveLessonsForDate(tomorrow); len(lessons) > 0 && tmrwDay >= 0 && tmrwDay < domain.WeekdayCount {
		hasContent = true
		fmt.Fprintf(&body, tr.Bot.TomorrowSchedHeader+"\n", esc(tr.Nav.Weekdays[tmrwDay]))
		for i, l := range lessons {
			numPrefix := fmt.Sprintf("%d.", i+1)
			if bellNum := d.LessonBellNumber(l.StartTime); bellNum > 0 {
				numPrefix = fmt.Sprintf("%d.", bellNum)
			}
			fmt.Fprintf(&body, "%s <code>%s</code> <b>%s</b>\n", numPrefix, esc(l.StartTime), esc(l.Subject))
		}
	}

	if !hasContent {
		return ""
	}
	todayStr := now.Format("2006-01-02")
	return strings.TrimSpace(fmt.Sprintf(tr.Bot.EveningTitleFmt+"\n\n", esc(d.Owner), esc(todayStr)) + body.String())
}
