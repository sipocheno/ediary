package bot

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/service"
	"ediary/internal/storage"
)

func (b *Bot) renderGuidedWeekly(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
	ru := tr.LangCode == i18n.LangRU
	snap := d.BuildWeeklyReviewSnapshot(domain.WeeklyReviewSnapshotOptions{
		Period:           sess.period,
		IncludeDrafts:    sess.includeDrafts,
		AttWarnThreshold: b.cfg.AttendanceWarnThreshold,
		PlanOptions:      domain.DefaultWeekPlanOptions(),
	}, now)

	var sb strings.Builder
	status := "🟡 " + tr.WeeklyReview.PendingBadge
	if snap.AlreadyCompleted {
		status = "🟢 " + tr.WeeklyReview.DoneBadge
	}
	fmt.Fprintf(&sb, "📋 <b>%s</b> (%s)\n", esc(tr.WeeklyReview.Modal), esc(status))
	fmt.Fprintf(&sb, "<i>%s – %s • %s</i>\n\n", esc(snap.WeekStart), esc(snap.WeekEnd), esc(fmt.Sprintf(tr.WeeklyReview.StreakFmt, snap.StreakWeeks)))
	fmt.Fprintf(&sb, "• %s\n", esc(fmt.Sprintf(tr.WeeklyReview.HealthFmt, snap.Health.Score, snap.Health.Grade)))
	fmt.Fprintf(&sb, "• %s\n", esc(fmt.Sprintf(tr.WeeklyReview.HWLineFmt, snap.Report.CompletedHWCount, snap.Report.ActiveHWCount, snap.Report.OverdueHWCount)))
	if snap.FocusWeeklyGoalMin > 0 {
		lbl := tr.WeeklyReview.FocusGoalOff
		if idx := strings.Index(lbl, ":"); idx > 0 {
			lbl = lbl[:idx]
		}
		fmt.Fprintf(&sb, "• %s: %s / %s (%d%%)\n",
			esc(lbl),
			esc(tr.FormatDuration(snap.Report.FocusMinutes)),
			esc(tr.FormatDuration(snap.FocusWeeklyGoalMin)),
			snap.FocusWeekPercent,
		)
	} else {
		fmt.Fprintf(&sb, "• %s\n", esc(tr.WeeklyReview.FocusGoalOff))
	}
	fmt.Fprintf(&sb, "• %s\n", esc(fmt.Sprintf(tr.WeeklyReview.RiskDueCardsFmt, snap.DueReviewsCount)))

	var rows [][]InlineKeyboardButton
	if len(snap.TriageItems) > 0 {
		sb.WriteString("\n<b>")
		if ru {
			sb.WriteString("Триаж срочных/просроченных ДЗ:")
		} else {
			sb.WriteString("Homework triage:")
		}
		sb.WriteString("</b>\n")
		limit := min(3, len(snap.TriageItems))
		for i := range limit {
			hw := snap.TriageItems[i]
			fmt.Fprintf(&sb, "• <b>%s</b>: %s (<code>%s</code>)\n", esc(hw.Subject), esc(hw.Task), esc(hw.DueDate))
			if ru {
				rows = append(rows, []InlineKeyboardButton{
					btn("✅ Готово", fmt.Sprintf("wkw:done:%d", hw.ID)),
					btn("📅 На след. урок", fmt.Sprintf("wkw:lesson:%d", hw.ID)),
					btn("⏭ Завтра", fmt.Sprintf("wkw:tmrw:%d", hw.ID)),
				})
			} else {
				rows = append(rows, []InlineKeyboardButton{
					btn("✅ Done", fmt.Sprintf("wkw:done:%d", hw.ID)),
					btn("📅 Next lesson", fmt.Sprintf("wkw:lesson:%d", hw.ID)),
					btn("⏭ Tomorrow", fmt.Sprintf("wkw:tmrw:%d", hw.ID)),
				})
			}
		}
	}

	if ru {
		rows = append(rows, []InlineKeyboardButton{btn("🏁 Завершить обзор и показать план", "wkw:complete")})
	} else {
		rows = append(rows, []InlineKeyboardButton{btn("🏁 Complete review & show plan", "wkw:complete")})
	}
	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.OpenMenuBtn, "nav:home")})

	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) handleWeeklyCallback(ctx context.Context, sess *chatSession, parts []string) (outText string, outKB *InlineKeyboardMarkup, toast string, err error) {
	if len(parts) < 2 {
		return "", nil, "", nil
	}
	now := b.now()
	switch parts[1] {
	case "open":
		d, rErr := b.readDiary()
		if rErr != nil {
			return "", nil, "", rErr
		}
		outText, outKB = b.renderGuidedWeekly(d, sess)
		return outText, outKB, "", nil

	case "done", "lesson", "tmrw":
		if len(parts) < 3 {
			return "", nil, "", nil
		}
		hwID, convErr := strconv.Atoi(parts[2])
		if convErr != nil || hwID <= 0 {
			return "", nil, "", nil
		}
		action := service.TriageActionDone
		dueDate := ""
		switch parts[1] {
		case "lesson":
			action = service.TriageActionReschedule
			dueDate = "next_lesson"
		case "tmrw":
			action = service.TriageActionReschedule
			dueDate = "tomorrow"
		}
		var res service.TriageResult
		d, err := b.mutateDiary(fmt.Sprintf("TG weekly triage: %s #%d", action, hwID), func(d *domain.Diary) error {
			var tErr error
			res, tErr = service.TriageHomework(d, service.TriageRequest{
				ID:      hwID,
				Action:  action,
				DueDate: dueDate,
			}, now)
			return tErr
		})
		if err != nil {
			return "", nil, "", err
		}
		toast = action
		if res.NewDueDate != "" {
			toast = res.NewDueDate
		}
		outText, outKB = b.renderGuidedWeekly(d, sess)
		return outText, outKB, toast, nil

	case "complete":
		var saved domain.WeeklyReview
		d, err := b.mutateDiary("TG complete weekly review", func(d *domain.Diary) error {
			var cErr error
			saved, cErr = service.CompleteWeeklyReview(d, service.CompleteWeeklyReviewRequest{
				Period:        sess.period,
				IncludeDrafts: sess.includeDrafts,
			}, now)
			return cErr
		})
		if err != nil {
			return "", nil, "", err
		}
		tr := i18n.Get(d.Settings.Language)
		streak := d.ReviewStreak(now)
		planText, planKB := b.renderWeekPlan(d, sess)
		banner := fmt.Sprintf("✅ <b>%s</b>\n\n", esc(fmt.Sprintf(tr.WeeklyReview.SavedStatus, saved.WeekStart, streak)))
		return banner + planText, planKB, "OK", nil
	}
	return "", nil, "", nil
}

func (b *Bot) renderWrappedCard(d *domain.Diary, period int) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	ru := tr.LangCode == i18n.LangRU
	rep := domain.BuildWrappedReport(d, d.ActiveYear(), period, b.now())
	archTitle, archDesc := storage.WrappedArchetypeText(rep.Archetype, tr)
	periodLbl := tr.PeriodLabel(rep.Period, rep.PeriodMode)

	var sb strings.Builder
	fmt.Fprintf(&sb, "✨ <b>%s — %s</b>\n", esc(tr.Wrapped.Modal), esc(rep.AcademicYear))
	fmt.Fprintf(&sb, "<i>%s • %s</i>\n\n", esc(periodLbl), esc(rep.GradingScale))
	if rep.IsFrozen {
		fmt.Fprintf(&sb, "🔒 <i>%s</i>\n\n", esc(tr.Wrapped.FrozenBanner))
	}
	fmt.Fprintf(&sb, "🏅 <b>%s</b>\n%s\n\n", esc(archTitle), esc(archDesc))
	if rep.TotalGrades > 0 {
		fmt.Fprintf(&sb, "• %s\n", esc(fmt.Sprintf(tr.Wrapped.OverallFmt, domain.FormatAverage(rep.OverallAvg, rep.GradingScale))))
	}
	if rep.CreditGPA != nil && rep.CreditGPA.Valid {
		fmt.Fprintf(&sb, "• %s\n", esc(fmt.Sprintf(tr.Wrapped.CreditGPAFmt, domain.FormatAverage(rep.CreditGPA.Avg, rep.GradingScale))))
	}
	fmt.Fprintf(&sb, "• %s\n", esc(fmt.Sprintf(tr.Wrapped.FocusFmt, tr.FormatDuration(rep.TotalFocusMin), rep.TotalSessions)))
	fmt.Fprintf(&sb, "• %s\n", esc(fmt.Sprintf(tr.Wrapped.StreakFmt, rep.LongestStreakDays)))
	fmt.Fprintf(&sb, "• %s\n", esc(fmt.Sprintf(tr.Wrapped.HWFmt, rep.DoneHW, rep.TotalHW, rep.HWCompletionPct)))
	if rep.BestSubject != "" {
		fmt.Fprintf(&sb, "• %s\n", esc(fmt.Sprintf(tr.Wrapped.BestSubjFmt, rep.BestSubject, domain.FormatAverage(rep.BestSubjectAvg, rep.GradingScale))))
	}
	if rep.HasBreakthrough {
		fmt.Fprintf(&sb, "• %s\n", esc(fmt.Sprintf(tr.Wrapped.BreakthroughF, rep.BreakthroughSubject, rep.BreakthroughDelta)))
	}
	fmt.Fprintf(&sb, "• %s\n", esc(fmt.Sprintf(tr.Wrapped.ReviewFmt, rep.ReviewCardsMastered, rep.ReviewCardsTotal, rep.ReviewCardsReviewed)))

	dlLabel := "📄 Download HTML card"
	if ru {
		dlLabel = "📄 Скачать HTML-карточку"
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(dlLabel, fmt.Sprintf("wrp:dl:%d", period))},
			{btn(tr.Bot.OpenMenuBtn, "nav:home")},
		},
	}
	return sb.String(), kb
}

func (b *Bot) handleWrappedDownload(ctx context.Context, chatID int64, period int) error {
	d, err := b.readDiary()
	if err != nil {
		return err
	}
	tr := i18n.Get(d.Settings.Language)
	data, filename, _, err := storage.ExportBytes(d, "wrapped", storage.ExportOptions{
		Period:                  period,
		AttendanceWarnThreshold: b.cfg.AttendanceWarnThreshold,
		Now:                     b.now(),
	}, tr)
	if err != nil {
		return err
	}
	caption := fmt.Sprintf(tr.Bot.ExportSentFmt, "WRAPPED HTML")
	_, err = b.client.SendDocument(ctx, chatID, filename, data, caption)
	return err
}
