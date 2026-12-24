package bot

import (
	"fmt"
	"html"
	"strings"

	"ediary/internal/domain"
)

func (b *Bot) renderReading(d *domain.Diary) (string, *InlineKeyboardMarkup) {
	ru := d.Settings.Language == "ru"
	now := b.now()
	items := d.FilterReadingItems(domain.ReadingStatusActive, "")
	if len(items) == 0 {
		msg := "📚 No active reading items yet. Add one in Web UI or MCP."
		if ru {
			msg = "📚 Активных материалов для чтения пока нет. Добавьте книгу/курс в Web UI."
		}
		return msg, &InlineKeyboardMarkup{
			InlineKeyboard: [][]InlineKeyboardButton{
				{{Text: "🏠 Home", CallbackData: "nav:home"}},
			},
		}
	}

	var sb strings.Builder
	if ru {
		sb.WriteString("<b>📚 Reading Pacer</b>\n\n")
	} else {
		sb.WriteString("<b>📚 Reading Pacer</b>\n\n")
	}
	var rows [][]InlineKeyboardButton
	for _, it := range items {
		pace := d.ComputeReadingPace(it, now)
		filled := min(10, max(0, pace.ProgressPct/10))
		bar := strings.Repeat("█", filled) + strings.Repeat("░", 10-filled)
		fmt.Fprintf(&sb, "<b>%s</b>\n<code>%s</code> %d%% (%d/%d %s)",
			html.EscapeString(it.Title), bar, pace.ProgressPct, it.CompletedUnits, it.TotalUnits, html.EscapeString(it.UnitLabel))
		if pace.UnitsPerDay > 0 {
			if ru {
				fmt.Fprintf(&sb, " · ~%.1f/дн (%dм)", pace.UnitsPerDay, pace.MinutesPerDay)
			} else {
				fmt.Fprintf(&sb, " · ~%.1f/d (%dm)", pace.UnitsPerDay, pace.MinutesPerDay)
			}
		}
		if pace.EffectiveDue != "" {
			fmt.Fprintf(&sb, " · 📅 %s", html.EscapeString(pace.EffectiveDue))
		}
		sb.WriteString("\n\n")
		if len(rows) < 6 {
			rows = append(rows, []InlineKeyboardButton{
				{Text: fmt.Sprintf("+1 %s", truncateRunes(it.Title, 14)), CallbackData: fmt.Sprintf("rd:%d:1", it.ID)},
				{Text: "+5", CallbackData: fmt.Sprintf("rd:%d:5", it.ID)},
			})
		}
	}
	rows = append(rows, []InlineKeyboardButton{{Text: "📅 Plan", CallbackData: "nav:pl"}, {Text: "🏠 Home", CallbackData: "nav:home"}})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}
