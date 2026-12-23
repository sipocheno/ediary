package service

import (
	"fmt"
	"strings"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/i18n"
)

// BuildWeekPlan builds a deadline-aware multi-day adaptive study plan using shared defaults.
func BuildWeekPlan(d *domain.Diary, opts domain.WeekPlanOptions, period int, includeDrafts bool, now time.Time) domain.WeekStudyPlan {
	opts.Normalize()
	if d == nil {
		return domain.WeekStudyPlan{Options: opts}
	}
	return d.ComputeWeekPlan(opts, period, includeDrafts, resolveNow(now))
}

// StartPlannedBlockTimer starts a Pomodoro timer directly linked to a planned block.
func StartPlannedBlockTimer(d *domain.Diary, presets []config.PomodoroPreset, block domain.PlannedBlock, now time.Time) error {
	if d == nil {
		return ErrInvalidInput
	}
	subj := strings.TrimSpace(block.Subject)
	tKind := strings.TrimSpace(block.Kind)
	tID := block.TargetID
	tTitle := strings.TrimSpace(block.Title)
	if tKind == domain.TargetKindReview {
		tKind = ""
		tID = 0
		if subj == "" {
			subj = "SM-2"
		}
	}
	StartTimer(d, presets, 0, subj, tKind, tID, tTitle, resolveNow(now))
	return nil
}

// FormatWeekPlanMarkdown renders a shareable Markdown summary of a WeekStudyPlan.
func FormatWeekPlanMarkdown(plan domain.WeekStudyPlan, tr i18n.Catalog) string {
	var b strings.Builder
	if tr.LangCode == i18n.LangRU {
		fmt.Fprintf(&b, "# План учёбы (%s — %s)\n\n", plan.StartDate, plan.EndDate)
		fmt.Fprintf(&b, "Запланировано: **%s** из **%s** • Бюджет: %s/день\n\n",
			tr.FormatDuration(plan.TotalPlannedMin),
			tr.FormatDuration(plan.TotalCapacityMin),
			tr.FormatDuration(plan.DailyBudgetMin),
		)
	} else {
		fmt.Fprintf(&b, "# Study Plan (%s — %s)\n\n", plan.StartDate, plan.EndDate)
		fmt.Fprintf(&b, "Planned: **%s** / **%s** • Budget: %s/day\n\n",
			tr.FormatDuration(plan.TotalPlannedMin),
			tr.FormatDuration(plan.TotalCapacityMin),
			tr.FormatDuration(plan.DailyBudgetMin),
		)
	}

	for _, day := range plan.Days {
		wd := tr.Nav.CalWeekdays[day.Weekday%len(tr.Nav.CalWeekdays)]
		fmt.Fprintf(&b, "## %s — %s", day.Date, wd)
		switch {
		case day.IsHoliday:
			fmt.Fprintf(&b, " (%s)", day.HolidayName)
		case day.IsRestDay && plan.RespectRestDays:
			if tr.LangCode == i18n.LangRU {
				b.WriteString(" (выходной)")
			} else {
				b.WriteString(" (rest day)")
			}
		case day.CapacityMin > 0:
			fmt.Fprintf(&b, " (%s / %s, %d%%)", tr.FormatDuration(day.PlannedMin), tr.FormatDuration(day.CapacityMin), day.LoadPercent)
		}
		b.WriteByte('\n')

		if len(day.Blocks) == 0 {
			if tr.LangCode == i18n.LangRU {
				b.WriteString("- _Свободно_\n\n")
			} else {
				b.WriteString("- _Free_\n\n")
			}
			continue
		}
		for _, blk := range day.Blocks {
			tag := strings.ToUpper(blk.Kind)
			fmt.Fprintf(&b, "- `%s–%s` (%s) **[%s]** %s: %s\n",
				blk.StartTime, blk.EndTime, tr.FormatDuration(blk.Minutes), tag, blk.Subject, blk.Title)
		}
		b.WriteByte('\n')
	}

	if len(plan.Unscheduled) > 0 {
		if tr.LangCode == i18n.LangRU {
			b.WriteString("## Не поместилось\n")
		} else {
			b.WriteString("## Unscheduled\n")
		}
		for _, blk := range plan.Unscheduled {
			fmt.Fprintf(&b, "- (%s) **%s**: %s\n", tr.FormatDuration(blk.Minutes), blk.Subject, blk.Title)
		}
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String()) + "\n"
}
