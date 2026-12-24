package bot

import (
	"fmt"
	"strings"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/quickcmd"
	"ediary/internal/service"
)

func (b *Bot) renderWorkloadForecast(d *domain.Diary) (string, *InlineKeyboardMarkup) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
	ru := tr.LangCode == i18n.LangRU
	fc := domain.BuildWorkloadForecast(d, now, 30, now)

	var sb strings.Builder
	if ru {
		fmt.Fprintf(&sb, "📅 <b>Прогноз нагрузки (30 дней)</b>\n<i>%s → %s • всего %s • макс/день %s</i>\n\n",
			esc(fc.StartDate), esc(fc.EndDate), esc(tr.FormatDuration(fc.TotalMinutes)), esc(tr.FormatDuration(fc.MaxDayMinutes)))
	} else {
		fmt.Fprintf(&sb, "📅 <b>Workload Forecast (30 days)</b>\n<i>%s → %s • total %s • peak day %s</i>\n\n",
			esc(fc.StartDate), esc(fc.EndDate), esc(tr.FormatDuration(fc.TotalMinutes)), esc(tr.FormatDuration(fc.MaxDayMinutes)))
	}

	if len(fc.PeakWeeks) == 0 {
		if ru {
			sb.WriteString("✓ Авральных недель не прогнозируется.\n")
		} else {
			sb.WriteString("✓ No crunch weeks detected.\n")
		}
	} else {
		if ru {
			sb.WriteString("<b>Пиковые недели:</b>\n")
		} else {
			sb.WriteString("<b>Peak weeks:</b>\n")
		}
		for _, pw := range fc.PeakWeeks[:min(3, len(fc.PeakWeeks))] {
			fmt.Fprintf(&sb, "• <code>%s–%s</code>: %s (HW: %d, Ex: %d)\n",
				esc(pw.StartDate), esc(pw.EndDate), esc(tr.FormatDuration(pw.Minutes)), pw.HWDue, pw.ExamsDue)
		}
	}

	if len(fc.StartEarlyTips) > 0 {
		sb.WriteString("\n<b>")
		if ru {
			sb.WriteString("Начать заранее:")
		} else {
			sb.WriteString("Start early:")
		}
		sb.WriteString("</b>\n")
		for _, it := range fc.StartEarlyTips[:min(3, len(fc.StartEarlyTips))] {
			fmt.Fprintf(&sb, "• <b>%s</b>: %s (%s, %s)\n",
				esc(it.Subject), esc(it.Title), esc(it.DueDate), esc(tr.FormatDuration(it.EstMinutes)))
		}
	}

	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn("/plan", "nav:pl"), btn(tr.Bot.OpenMenuBtn, "nav:home")},
		},
	}
	return sb.String(), kb
}

func (b *Bot) handleBatchQuickPreview(d *domain.Diary, sess *chatSession, text string) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	ru := tr.LangCode == i18n.LangRU
	prev := quickcmd.ParseBatch(text, quickcmd.Options{
		GradingScale:      d.ActiveYearConfig().GradingScale,
		Subjects:          d.UniqueSubjects(),
		DefaultExamKind:   tr.Nav.DefaultKind,
		WeightForCategory: b.cfg.DefaultWeightForCategory,
		Now:               b.now(),
		Catalog:           tr,
		AllowBareVerb:     true,
	})
	var sb strings.Builder
	if ru {
		fmt.Fprintf(&sb, "📝 <b>Пакетный ввод (%d готово, %d ош.)</b>\n\n", len(prev.ParsedItems), len(prev.Errors))
	} else {
		fmt.Fprintf(&sb, "📝 <b>Batch Quick-Add (%d ready, %d err)</b>\n\n", len(prev.ParsedItems), len(prev.Errors))
	}
	for _, it := range prev.ParsedItems {
		fmt.Fprintf(&sb, "• %s\n", esc(it.Preview))
	}
	for _, er := range prev.Errors {
		fmt.Fprintf(&sb, "⚠️ L%d: %s\n", er.Line, esc(er.Message))
	}
	_ = sess
	var rows [][]InlineKeyboardButton
	if len(prev.ParsedItems) > 0 {
		lbl := "✅ Save all"
		if ru {
			lbl = "✅ Сохранить все"
		}
		rows = append(rows, []InlineKeyboardButton{btn(lbl, "qb:save")})
	}
	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnCancel, "nav:home")})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) applyBatchQuickText(text string) (*domain.Diary, int, error) {
	now := b.now()
	count := 0
	d, err := b.mutateDiary("TG batch quickcmd", func(d *domain.Diary) error {
		tr := i18n.Get(d.Settings.Language)
		prev := quickcmd.ParseBatch(text, quickcmd.Options{
			GradingScale:      d.ActiveYearConfig().GradingScale,
			Subjects:          d.UniqueSubjects(),
			DefaultExamKind:   tr.Nav.DefaultKind,
			WeightForCategory: b.cfg.DefaultWeightForCategory,
			Now:               now,
			Catalog:           tr,
			AllowBareVerb:     true,
		})
		applyOpts := quickcmd.ApplyOptions{Now: now, Catalog: tr}
		for _, it := range prev.ParsedItems {
			parsed := it.Command
			if parsed.Kind == quickcmd.KindGrade {
				yr, targetP := quickcmd.ResolveTargetPeriod(d, applyOpts)
				if _, err := service.AddGrade(d, domain.GradeInput{
					AcademicYear: yr,
					Subject:      parsed.Subject,
					Value100:     parsed.Value100,
					Weight:       parsed.Weight,
					Period:       targetP,
					Category:     parsed.Category,
					Comment:      parsed.Text,
					Draft:        parsed.Draft,
					Date:         now,
				}, now); err != nil {
					return err
				}
			} else {
				quickcmd.Apply(d, parsed, applyOpts)
			}
			count++
		}
		return nil
	})
	return d, count, err
}
