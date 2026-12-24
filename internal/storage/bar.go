package storage

import (
	"fmt"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

// FormatConsoleSummaryBar renders a compact single-line status bar string suitable for tmux,
// Waybar, or SketchyBar without requiring jq.
func FormatConsoleSummaryBar(d *domain.Diary, period int, now time.Time, includeDrafts bool, attWarn int, tr i18n.Catalog) string {
	sum := BuildConsoleSummaryJSON(d, period, now, includeDrafts, attWarn, tr)
	ru := tr.LangCode == i18n.LangRU
	var parts []string

	if sum.ActiveTimer != nil && sum.ActiveTimer.Running {
		remSec := sum.ActiveTimer.RemainingSec
		if !sum.ActiveTimer.Deadline.IsZero() {
			remSec = max(0, int(time.Until(sum.ActiveTimer.Deadline).Seconds()))
			if !now.IsZero() {
				remSec = max(0, int(sum.ActiveTimer.Deadline.Sub(now).Seconds()))
			}
		}
		remMin := (remSec + 59) / 60
		subj := strings.TrimSpace(sum.ActiveTimer.Subject)
		if subj == "" {
			subj = "Pomodoro"
		}
		parts = append(parts, fmt.Sprintf("⏱ %s %dm", subj, remMin))
	} else if sum.LiveLesson.State == domain.LiveLessonInClass && sum.LiveLesson.CurrentLesson != nil {
		if ru {
			parts = append(parts, fmt.Sprintf("📚 %s (ост. %dm)", sum.LiveLesson.CurrentLesson.Subject, sum.LiveLesson.MinutesLeft))
		} else {
			parts = append(parts, fmt.Sprintf("📚 %s (%dm left)", sum.LiveLesson.CurrentLesson.Subject, sum.LiveLesson.MinutesLeft))
		}
	} else if sum.LiveLesson.State == domain.LiveLessonBreak && sum.LiveLesson.NextLesson != nil {
		parts = append(parts, fmt.Sprintf("☕ %dm → %s", sum.LiveLesson.MinutesLeft, sum.LiveLesson.NextLesson.Subject))
	}

	if ru {
		hw := fmt.Sprintf("ДЗ: %d", sum.ActiveHW)
		if sum.OverdueHW > 0 {
			hw += fmt.Sprintf(" (%d!)", sum.OverdueHW)
		}
		parts = append(parts, hw)
	} else {
		hw := fmt.Sprintf("HW: %d", sum.ActiveHW)
		if sum.OverdueHW > 0 {
			hw += fmt.Sprintf(" (%d!)", sum.OverdueHW)
		}
		parts = append(parts, hw)
	}

	if sum.DueReviews > 0 {
		parts = append(parts, fmt.Sprintf("SM-2: %d", sum.DueReviews))
	}
	return strings.Join(parts, " · ") + "\n"
}
