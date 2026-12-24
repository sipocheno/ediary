package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/service"
	"ediary/internal/storage"
)

// ── 4. Homework & Subtasks ───────────────────────────────────────────────────

func (b *Bot) renderHomeworks(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
	hws := d.FilterHomeworks("", true)

	totalPages := max(1, (len(hws)+pageSizeList-1)/pageSizeList)
	sess.hwPage = max(0, min(totalPages-1, sess.hwPage))
	start := sess.hwPage * pageSizeList
	end := min(len(hws), start+pageSizeList)

	var sb strings.Builder
	fmt.Fprintf(&sb, tr.Bot.HWTitleFmt+"\n\n", len(hws))
	if len(hws) == 0 {
		sb.WriteString(esc(tr.Bot.HWEmpty) + "\n")
	} else {
		for i, h := range hws[start:end] {
			days, ok := domain.DaysUntilDue(h.DueDate, now)
			dueLbl := tr.FormatDeadline(h.DueDate, days, ok)
			prefix := "•"
			if h.Priority {
				prefix = "❗"
			} else if ok && days < 0 {
				prefix = "⚠️"
			}
			extra := ""
			if doneSub, totSub := h.SubtaskProgress(); totSub > 0 {
				extra += fmt.Sprintf(" [%d/%d]", doneSub, totSub)
			}
			if rec := tr.RecurrenceShort(h.Recurrence); rec != "" {
				extra += " " + rec
			}
			fmt.Fprintf(&sb, "%s %d. <b>%s</b> (%s) — %s%s\n", prefix, start+i+1, esc(h.Subject), esc(dueLbl), esc(truncateRunes(h.Task, 64)), esc(extra))
		}
	}

	var rows [][]InlineKeyboardButton
	for i := start; i < end; i += 2 {
		h1 := hws[i]
		row := []InlineKeyboardButton{
			btn(fmt.Sprintf("%d. %s", i+1, truncateRunes(h1.Subject+": "+h1.Task, 22)), fmt.Sprintf("hw:v:%d", h1.ID)),
		}
		if i+1 < end {
			h2 := hws[i+1]
			row = append(row, btn(fmt.Sprintf("%d. %s", i+2, truncateRunes(h2.Subject+": "+h2.Task, 22)), fmt.Sprintf("hw:v:%d", h2.ID)))
		}
		rows = append(rows, row)
	}

	if totalPages > 1 {
		var nav []InlineKeyboardButton
		if sess.hwPage > 0 {
			nav = append(nav, btn(tr.Bot.BtnPrev, fmt.Sprintf("nav:hw:%d", sess.hwPage-1)))
		}
		if sess.hwPage+1 < totalPages {
			nav = append(nav, btn(tr.Bot.BtnNext, fmt.Sprintf("nav:hw:%d", sess.hwPage+1)))
		}
		if len(nav) > 0 {
			rows = append(rows, nav)
		}
	}

	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnAddHW, "hw:add"), btn(tr.Bot.BtnHome, "nav:home")})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) renderHomeworkCard(d *domain.Diary, sess *chatSession, hwID int) (string, *InlineKeyboardMarkup, bool) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
	h, ok := d.GetHomeworkByID(hwID)
	if !ok {
		return "", nil, false
	}
	days, okD := domain.DaysUntilDue(h.DueDate, now)
	dueLbl := tr.FormatDeadline(h.DueDate, days, okD)
	var badges strings.Builder
	if h.Priority {
		badges.WriteString(" ❗")
	}
	if rec := tr.RecurrenceShort(h.Recurrence); rec != "" {
		badges.WriteString(" " + rec)
	}
	if h.Done {
		badges.WriteString(" [✓]")
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, tr.Bot.HWCardFmt, esc(h.Subject), esc(h.Task), esc(dueLbl), esc(badges.String()))
	if len(h.Subtasks) > 0 {
		doneSub, totSub := h.SubtaskProgress()
		fmt.Fprintf(&sb, "\n\n%s (%d/%d)\n", esc(tr.Bot.HWSubtasksHeader), doneSub, totSub)
		for _, st := range h.Subtasks {
			box := "☐"
			if st.Done {
				box = "☑"
			}
			fmt.Fprintf(&sb, "%s %s\n", box, esc(st.Title))
		}
	}

	doneLbl := tr.Bot.BtnMarkDone
	if h.Done {
		doneLbl = tr.Bot.BtnMarkUndone
	}
	var rows [][]InlineKeyboardButton
	rows = append(rows, []InlineKeyboardButton{
		btn(doneLbl, fmt.Sprintf("hw:done:%d", h.ID)),
		btn(tr.Bot.BtnTogglePrio, fmt.Sprintf("hw:prio:%d", h.ID)),
	})
	for _, st := range h.Subtasks {
		box := "☐ "
		if st.Done {
			box = "☑ "
		}
		rows = append(rows, []InlineKeyboardButton{
			btn(box+truncateRunes(st.Title, 36), fmt.Sprintf("hw:sub:%d:%d", h.ID, st.ID)),
		})
	}
	rows = append(rows, []InlineKeyboardButton{
		btn(tr.Bot.BtnAddSubtask, fmt.Sprintf("hw:addsub:%d", h.ID)),
		btn(tr.Bot.BtnDelete, fmt.Sprintf("hw:del:%d", h.ID)),
	})
	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnBack, fmt.Sprintf("nav:hw:%d", sess.hwPage)), btn(tr.Bot.BtnHome, "nav:home")})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}, true
}

func (b *Bot) renderHWSubjPicker(d *domain.Diary, sess *chatSession, page int) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	kb := buildSubjectPickerKeyboard(d.SubjectsForActiveYear(), page, "hwa:s", "hwa:sp", "hwa:s:new", fmt.Sprintf("nav:hw:%d", sess.hwPage), tr)
	return tr.Bot.HWStepSubj, kb
}

func (b *Bot) renderHWDuePicker(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	text := fmt.Sprintf(tr.Bot.HWStepDueFmt, esc(sess.hw.subject))
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Bot.BtnToday, "hwa:d:0"), btn(tr.Bot.BtnTomorrow, "hwa:d:1")},
			{btn(tr.Bot.BtnPlus2d, "hwa:d:2"), btn(tr.Bot.BtnPlus7d, "hwa:d:7")},
			{btn(tr.Bot.BtnManualDate, "hwa:d:c"), btn(tr.Bot.BtnBack, "hw:add")},
		},
	}
	return text, kb
}

func (b *Bot) renderHWOptsStep(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	recLbl := tr.Bot.RecNoneLabel
	if short := tr.RecurrenceShort(sess.hw.recurrence); short != "" {
		recLbl = short
	}
	text := fmt.Sprintf(tr.Bot.HWStepOptsFmt, esc(sess.hw.subject), esc(sess.hw.dueDate), esc(sess.hw.task))
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				btn(fmt.Sprintf(tr.Bot.BtnPriorityFmt, yesNoWord(sess.hw.priority, tr)), "hwa:prio"),
				btn(fmt.Sprintf(tr.Bot.BtnRecurrenceFmt, recLbl), "hwa:rec"),
			},
			{btn(tr.Bot.BtnSaveHW, "hwa:save")},
			{btn(tr.Bot.BtnCancel, fmt.Sprintf("nav:hw:%d", sess.hwPage))},
		},
	}
	return text, kb
}

// ── 5. Exams & Exam Wizard ───────────────────────────────────────────────────

func (b *Bot) renderExams(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
	exams := d.FilterExams("", true, now)

	totalPages := max(1, (len(exams)+pageSizeList-1)/pageSizeList)
	sess.examsPage = max(0, min(totalPages-1, sess.examsPage))
	start := sess.examsPage * pageSizeList
	end := min(len(exams), start+pageSizeList)

	var sb strings.Builder
	fmt.Fprintf(&sb, tr.Bot.ExamsTitleFmt+"\n\n", len(exams))
	if len(exams) == 0 {
		sb.WriteString(esc(tr.Bot.ExamsEmpty) + "\n")
	} else {
		for i, ex := range exams[start:end] {
			days, ok := domain.DaysUntilDue(ex.Date, now)
			mark := "☐"
			if ex.Prepared {
				mark = "✅"
			}
			room := ""
			if ex.Room != "" {
				room = fmt.Sprintf(" (%s %s)", tr.Dash.RoomShort, ex.Room)
			}
			fmt.Fprintf(&sb, "%s %d. <b>%s</b> — %s [%s]\n    <code>%s</code> (%s)%s\n",
				mark, start+i+1, esc(ex.Subject), esc(ex.Title), esc(ex.Kind),
				esc(ex.Date), esc(tr.FormatCountdown(ex.Date, days, ok)), esc(room))
		}
	}

	var rows [][]InlineKeyboardButton
	for _, ex := range exams[start:end] {
		prepLbl := fmt.Sprintf(tr.Bot.BtnPreparedFmt, yesNoWord(ex.Prepared, tr))
		rows = append(rows, []InlineKeyboardButton{
			btn(fmt.Sprintf("%s • %s", truncateRunes(ex.Subject, 14), prepLbl), fmt.Sprintf("ex:prep:%d", ex.ID)),
			btn(tr.Bot.BtnDelete, fmt.Sprintf("ex:del:%d", ex.ID)),
		})
	}
	if totalPages > 1 {
		var nav []InlineKeyboardButton
		if sess.examsPage > 0 {
			nav = append(nav, btn(tr.Bot.BtnPrev, fmt.Sprintf("nav:ex:%d", sess.examsPage-1)))
		}
		if sess.examsPage+1 < totalPages {
			nav = append(nav, btn(tr.Bot.BtnNext, fmt.Sprintf("nav:ex:%d", sess.examsPage+1)))
		}
		if len(nav) > 0 {
			rows = append(rows, nav)
		}
	}
	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnAddExam, "ex:add"), btn(tr.Bot.BtnHome, "nav:home")})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) renderExamSubjPicker(d *domain.Diary, sess *chatSession, page int) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	kb := buildSubjectPickerKeyboard(d.SubjectsForActiveYear(), page, "exa:s", "exa:sp", "exa:s:new", fmt.Sprintf("nav:ex:%d", sess.examsPage), tr)
	return tr.Bot.ExamStepSubj, kb
}

func (b *Bot) renderExamDatePicker(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	text := fmt.Sprintf(tr.Bot.ExamStepDate, esc(sess.exam.subject))
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Bot.BtnTomorrow, "exa:d:1"), btn(tr.Bot.BtnPlus2d, "exa:d:2")},
			{btn(tr.Bot.BtnPlus7d, "exa:d:7"), btn(tr.Bot.BtnManualDate, "exa:d:c")},
			{btn(tr.Bot.BtnBack, "ex:add")},
		},
	}
	return text, kb
}

// ── 6. Stats & Subject Card ──────────────────────────────────────────────────

func (b *Bot) renderStats(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
	period := clampSessionPeriod(d, sess)
	yc := d.EffectiveYearConfig(period)
	scale := yc.GradingScale
	spec := yc.ScaleSpec()
	stats := d.SubjectStats(period, "", sess.includeDrafts, now)
	overall := d.OverallAverage(period, sess.includeDrafts)

	totalGrades := 0
	for _, s := range stats {
		totalGrades += s.Count
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, tr.Bot.StatsTitleFmt+"\n",
		esc(tr.PeriodLabel(period, yc.PeriodMode)),
		esc(domain.FormatAverage(overall, scale)),
		totalGrades,
	)
	if cg := domain.CreditWeightedGPA(stats, yc); cg.Valid {
		sb.WriteString(esc(fmt.Sprintf(
			tr.Dash.CreditGPAFmt,
			domain.FormatAverage(cg.Avg, scale),
			domain.FormatCredits(cg.TotalCredits),
			cg.CoveredSubjects,
			cg.TotalSubjects,
		)) + "\n")
	}
	sb.WriteByte('\n')

	if len(stats) == 0 {
		sb.WriteString("<i>" + esc(tr.Bot.StatsEmpty) + "</i>\n")
	} else {
		topMarkLbl := domain.FormatGradeValue(spec.QuickMarks100[3], scale)
		for _, s := range stats {
			extra := ""
			if s.HasDrift {
				extra += fmt.Sprintf(" (%+.2f)", s.Drift30d)
			}
			if len(s.Targets) > 2 && !s.Targets[2].Reached && s.Targets[2].NeedTop > 0 {
				extra += fmt.Sprintf(" [+%d×%s]", s.Targets[2].NeedTop, topMarkLbl)
			}
			fmt.Fprintf(&sb, "• <b>%s</b>: <code>%s</code> → «%s»%s\n",
				esc(s.Subject),
				esc(domain.FormatAverage(s.Average, scale)),
				esc(domain.FormatGradeValue(s.PeriodGrade100, scale)),
				esc(extra),
			)
		}
	}

	var rows [][]InlineKeyboardButton
	var pRow []InlineKeyboardButton
	allLbl := tr.PeriodLabel(0, yc.PeriodMode)
	if period == 0 {
		allLbl = "•" + allLbl + "•"
	}
	pRow = append(pRow, btn(truncateRunes(allLbl, 12), "nav:st:0"))
	for p := 1; p <= yc.PeriodCount(); p++ {
		lbl := tr.PeriodShort(p, yc.PeriodMode)
		if period == p {
			lbl = "•" + lbl + "•"
		}
		pRow = append(pRow, btn(lbl, fmt.Sprintf("nav:st:%d", p)))
	}
	rows = append(rows, pRow)

	var statBtns []InlineKeyboardButton
	for _, s := range stats {
		id := s.SubjectID
		if id <= 0 {
			if meta, ok := d.GetSubject(s.Subject); ok {
				id = meta.ID
			}
		}
		if id > 0 {
			statBtns = append(statBtns, btn(truncateRunes(s.Subject, 22), fmt.Sprintf("scard:%d", id)))
		}
	}
	for i := 0; i < len(statBtns); i += 2 {
		if i+1 < len(statBtns) {
			rows = append(rows, []InlineKeyboardButton{statBtns[i], statBtns[i+1]})
		} else {
			rows = append(rows, []InlineKeyboardButton{statBtns[i]})
		}
	}

	rows = append(rows, []InlineKeyboardButton{
		btn(fmt.Sprintf(tr.Bot.BtnDraftsFmt, yesNoWord(sess.includeDrafts, tr)), "cfg:drafts:st"),
		btn(tr.Bot.BtnGrades, "nav:gr:0"),
	})
	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnHome, "nav:home")})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) renderSubjectCard(d *domain.Diary, sess *chatSession, subjID int) (string, *InlineKeyboardMarkup, bool) {
	subjMeta, ok := d.GetSubjectByID(subjID)
	if !ok || subjMeta.AcademicYear != d.ActiveYear() {
		return "", nil, false
	}
	subj := subjMeta.Name
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
	period := clampSessionPeriod(d, sess)
	yc := d.EffectiveYearConfig(period)
	scale := yc.GradingScale
	spec := yc.ScaleSpec()

	var stat *domain.SubjectStat
	for _, s := range d.SubjectStats(period, "", sess.includeDrafts, now) {
		if s.Subject == subj {
			cp := s
			stat = &cp
			break
		}
	}

	var sb strings.Builder
	if stat != nil {
		fmt.Fprintf(&sb, tr.Bot.SubjectCardTitleFmt+"\n",
			esc(subj),
			esc(tr.PeriodLabel(period, yc.PeriodMode)),
			esc(domain.FormatAverage(stat.Average, scale)),
			esc(domain.FormatGradeValue(stat.PeriodGrade100, scale)),
			stat.Count,
		)
		if stat.Credits > 0 {
			fmt.Fprintf(&sb, tr.Bot.SubjectCardCredits+"\n", esc(domain.FormatCredits(stat.Credits)))
		}
		if stat.PersonalGoal100 >= spec.MinGoal100 {
			goalLbl := domain.FormatGradeValue(stat.PersonalGoal100, scale)
			if stat.GoalMet {
				fmt.Fprintf(&sb, tr.Bot.SubjectCardGoalMet+"\n", esc(goalLbl))
			} else if stat.GoalNeedTop > 0 {
				fmt.Fprintf(&sb, tr.Bot.SubjectCardGoalNeed+"\n", esc(goalLbl), stat.GoalNeedTop, esc(domain.FormatGradeValue(spec.QuickMarks100[3], scale)))
			}
		}
		for _, tgt := range stat.Targets[1:] {
			if !tgt.Reached && tgt.NeedTop > 0 {
				fmt.Fprintf(&sb, "• %s\n", esc(fmt.Sprintf(tr.Dash.ToTargetFmt, domain.FormatGradeValue(tgt.TargetGrade100, scale), tgt.NeedTop, domain.FormatGradeValue(tgt.TopMark100, scale))))
			}
		}
	} else {
		fmt.Fprintf(&sb, "📘 <b>%s</b>\n<i>%s</i>\n", esc(subj), esc(tr.Bot.SubjectCardNoGrades))
	}

	var recent []domain.Grade
	for _, g := range d.FilterGrades(period, "", domain.SortByDateDesc) {
		if g.Subject != subj || (g.Draft && !sess.includeDrafts) {
			continue
		}
		recent = append(recent, g)
		if len(recent) >= 5 {
			break
		}
	}

	var rows [][]InlineKeyboardButton
	if len(recent) > 0 {
		sb.WriteString("\n" + esc(tr.Bot.SubjectCardRecent) + "\n")
		for _, g := range recent {
			valStr := domain.FormatGradeValue(g.Value100, scale)
			extra := ""
			if g.Draft {
				extra += " [~]"
			}
			if g.Comment != "" {
				extra += " — " + truncateRunes(g.Comment, 30)
			}
			fmt.Fprintf(&sb, "• <code>%s</code> <b>%s</b> (×%s)%s\n", g.Date.Format("01-02"), esc(valStr), esc(domain.FormatWeight(g.Weight)), esc(extra))
			rows = append(rows, []InlineKeyboardButton{
				btn(fmt.Sprintf(tr.Bot.BtnGradeToSM2, valStr), fmt.Sprintf("scard:sm2:%d:%d", subjID, g.ID)),
				btn(fmt.Sprintf(tr.Bot.BtnDeleteGradeFmt, valStr+" ×"+domain.FormatWeight(g.Weight), g.Date.Format("01-02")), fmt.Sprintf("scard:del:%d:%d", subjID, g.ID)),
			})
		}
	}

	rows = append(rows, []InlineKeyboardButton{
		btn(tr.Bot.BtnAddGrade, fmt.Sprintf("ga:s:%d", subjID)),
		btn(tr.Bot.BtnCalc, fmt.Sprintf("calc:s:%d", subjID)),
	})
	rows = append(rows, []InlineKeyboardButton{
		btn(tr.Bot.BtnBack, fmt.Sprintf("nav:st:%d", period)),
		btn(tr.Bot.BtnHome, "nav:home"),
	})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}, true
}

// ── 7. What-If Calculator, Pomodoro Focus & SM-2 Review ──────────────────────

func (b *Bot) renderCalcSubjPicker(d *domain.Diary, page int) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	kb := buildSubjectPickerKeyboard(d.SubjectsForActiveYear(), page, "calc:s", "calc:sp", "", "nav:home", tr)
	return "🧮 <b>" + esc(tr.Bot.BtnCalc) + "</b>\n" + esc(tr.Bot.AskSubjectName), kb
}

func (b *Bot) renderCalc(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	subjMeta, ok := d.GetSubjectByID(sess.calc.subjectID)
	if !ok || subjMeta.AcademicYear != d.ActiveYear() {
		return b.renderCalcSubjPicker(d, 0)
	}
	period := clampSessionPeriod(d, sess)
	yc := d.EffectiveYearConfig(period)
	scale := yc.GradingScale
	spec := yc.ScaleSpec()

	base := domain.SubjectStat{Subject: subjMeta.Name, SubjectID: subjMeta.ID}
	for _, s := range d.SubjectStats(period, "", sess.includeDrafts, b.now()) {
		if s.Subject == subjMeta.Name {
			base = s
			break
		}
	}
	sim := domain.SimulateSubject(base, sess.calc.simGrades, yc)

	var sb strings.Builder
	fmt.Fprintf(&sb, tr.Bot.CalcTitleFmt+"\n",
		esc(subjMeta.Name),
		esc(domain.FormatAverage(base.Average, scale)),
		esc(domain.FormatGradeValue(base.PeriodGrade100, scale)),
	)
	if len(sess.calc.simGrades) > 0 {
		added := make([]string, len(sess.calc.simGrades))
		for i, sg := range sess.calc.simGrades {
			added[i] = domain.FormatGradeValue(sg.Value100, scale)
		}
		delta := sim.Average - base.Average
		fmt.Fprintf(&sb, "\n"+tr.Bot.CalcSimFmt+"\n",
			esc(domain.FormatAverage(sim.Average, scale)),
			esc(domain.FormatGradeValue(sim.PeriodGrade100, scale)),
			fmt.Sprintf("%+.2f", delta),
			esc(strings.Join(added, ", ")),
		)
	}
	for _, tgt := range sim.Targets[1:] {
		if !tgt.Reached && tgt.NeedTop > 0 {
			fmt.Fprintf(&sb, "• %s\n", esc(fmt.Sprintf(tr.Dash.ToTargetFmt, domain.FormatGradeValue(tgt.TargetGrade100, scale), tgt.NeedTop, domain.FormatGradeValue(tgt.TopMark100, scale))))
		}
	}

	var quickRow []InlineKeyboardButton
	for i := 3; i >= 0; i-- {
		m100 := spec.QuickMarks100[i]
		quickRow = append(quickRow, btn("+"+domain.FormatGradeValue(m100, scale), fmt.Sprintf("calc:a:%d", m100)))
	}
	rows := [][]InlineKeyboardButton{
		quickRow,
		{btn(tr.Bot.CalcResetBtn, "calc:clr"), btn(tr.Bot.BtnBack, "nav:calc")},
		{btn(tr.Bot.BtnHome, "nav:home")},
	}
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) renderFocus(d *domain.Diary) (string, *InlineKeyboardMarkup) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
	study := d.StudyAnalytics(now)

	var sb strings.Builder
	sb.WriteString(tr.Bot.FocusTitle + "\n\n")

	var rows [][]InlineKeyboardButton
	ts := d.ActiveTimer
	switch {
	case ts != nil && ts.Running:
		clock := "--:--"
		if !ts.Deadline.IsZero() {
			rem := max(0, ts.Deadline.Sub(now))
			clock = fmt.Sprintf("%02d:%02d", int(rem.Minutes()), int(rem.Seconds())%60)
		} else if ts.RemainingSec > 0 {
			clock = fmt.Sprintf("%02d:%02d", ts.RemainingSec/60, ts.RemainingSec%60)
		}
		phase := tr.Focus.PhaseWork
		if ts.OnBreak {
			phase = tr.Focus.PhaseBreak
		}
		fmt.Fprintf(&sb, tr.Bot.FocusRunFmt+"\n", esc(phase), esc(clock), esc(tr.FormatStudySubject(ts.Subject)))
		rows = append(rows, []InlineKeyboardButton{
			btn(tr.Bot.BtnFocusPause, "fo:pause"),
			btn(tr.Bot.BtnFocusFinish, "fo:done"),
		})
		rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnFocusReset, "fo:reset"), btn(tr.Bot.BtnRefresh, "nav:fo")})

	case ts != nil && ts.RemainingSec > 0:
		clock := fmt.Sprintf("%02d:%02d", ts.RemainingSec/60, ts.RemainingSec%60)
		phase := tr.Focus.PhaseWork
		if ts.OnBreak {
			phase = tr.Focus.PhaseBreak
		}
		fmt.Fprintf(&sb, tr.Bot.FocusPauseFmt+"\n", esc(phase), esc(clock), esc(tr.FormatStudySubject(ts.Subject)))
		rows = append(rows, []InlineKeyboardButton{
			btn(tr.Bot.BtnFocusStart, "fo:start"),
			btn(tr.Bot.BtnFocusReset, "fo:reset"),
		})

	default:
		fmt.Fprintf(&sb, tr.Bot.FocusIdleFmt+"\n", esc(tr.FormatDuration(study.TodayMinutes)), study.StreakDays)
		presets := service.DefaultPresets(b.cfg.PomodoroPresets)
		if len(presets) > 0 {
			var pRow []InlineKeyboardButton
			for i, p := range presets {
				if i >= 3 {
					break
				}
				pRow = append(pRow, btn(fmt.Sprintf("▶ %dm", p.Work), fmt.Sprintf("fo:p:%d", i)))
			}
			rows = append(rows, pRow)
		} else {
			rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnFocusStart, "fo:start")})
		}
		rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnRefresh, "nav:fo")})
	}

	prog := d.ComputeFocusGoalProgress(now, d.Settings.FocusDailyGoalMin, d.Settings.FocusWeeklyGoalMin)
	if prog.DailyGoalMin > 0 || prog.WeeklyGoalMin > 0 {
		sb.WriteByte('\n')
		if prog.DailyGoalMin > 0 {
			fmt.Fprintf(&sb, "🎯 %s / %s <code>%s</code> %d%%\n",
				esc(tr.FormatDuration(prog.TodayMinutes)),
				esc(tr.FormatDuration(prog.DailyGoalMin)),
				botProgressBar(prog.DailyPercent, 10),
				prog.DailyPercent,
			)
		}
		if prog.WeeklyGoalMin > 0 {
			fmt.Fprintf(&sb, "📅 %s / %s <code>%s</code> %d%%\n",
				esc(tr.FormatDuration(prog.WeekMinutes)),
				esc(tr.FormatDuration(prog.WeeklyGoalMin)),
				botProgressBar(prog.WeeklyPercent, 10),
				prog.WeeklyPercent,
			)
		}
		if prog.BestStreakDays > prog.StreakDays {
			fmt.Fprintf(&sb, "🔥 %dd (best %dd)\n", prog.StreakDays, prog.BestStreakDays)
		}
	}

	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnHome, "nav:home")})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) renderGoals(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
	lang := i18n.NormalizeLang(d.Settings.Language)
	prog := d.ComputeFocusGoalProgress(now, d.Settings.FocusDailyGoalMin, d.Settings.FocusWeeklyGoalMin)

	var sb strings.Builder
	if lang == i18n.LangRU {
		sb.WriteString("🎯 <b>Цели фокуса и предметов</b>\n\n")
		if prog.DailyGoalMin > 0 {
			fmt.Fprintf(&sb, "Сегодня: <code>%s</code> %d%% (%s / %s)\n", botProgressBar(prog.DailyPercent, 10), prog.DailyPercent, esc(tr.FormatDuration(prog.TodayMinutes)), esc(tr.FormatDuration(prog.DailyGoalMin)))
		}
		if prog.WeeklyGoalMin > 0 {
			fmt.Fprintf(&sb, "Неделя:  <code>%s</code> %d%% (%s / %s)\n", botProgressBar(prog.WeeklyPercent, 10), prog.WeeklyPercent, esc(tr.FormatDuration(prog.WeekMinutes)), esc(tr.FormatDuration(prog.WeeklyGoalMin)))
		}
		fmt.Fprintf(&sb, "Серия: <b>%d дн.</b> (рекорд: %d дн.)\n", prog.StreakDays, prog.BestStreakDays)
	} else {
		sb.WriteString("🎯 <b>Focus & Subject Goals</b>\n\n")
		if prog.DailyGoalMin > 0 {
			fmt.Fprintf(&sb, "Today: <code>%s</code> %d%% (%s / %s)\n", botProgressBar(prog.DailyPercent, 10), prog.DailyPercent, esc(tr.FormatDuration(prog.TodayMinutes)), esc(tr.FormatDuration(prog.DailyGoalMin)))
		}
		if prog.WeeklyGoalMin > 0 {
			fmt.Fprintf(&sb, "Week:  <code>%s</code> %d%% (%s / %s)\n", botProgressBar(prog.WeeklyPercent, 10), prog.WeeklyPercent, esc(tr.FormatDuration(prog.WeekMinutes)), esc(tr.FormatDuration(prog.WeeklyGoalMin)))
		}
		fmt.Fprintf(&sb, "Streak: <b>%dd</b> (best: %dd)\n", prog.StreakDays, prog.BestStreakDays)
	}

	period := clampSessionPeriod(d, sess)
	yc := d.EffectiveYearConfig(period)
	scale := yc.GradingScale
	stats := d.SubjectStats(period, "", sess.includeDrafts, now)
	hasSubjGoal := false
	for _, st := range stats {
		if st.PersonalGoal100 <= 0 {
			continue
		}
		if !hasSubjGoal {
			sb.WriteByte('\n')
			if lang == i18n.LangRU {
				sb.WriteString("<b>Цели по предметам</b>\n")
			} else {
				sb.WriteString("<b>Subject Goals</b>\n")
			}
			hasSubjGoal = true
		}
		mark := "⏳"
		if st.GoalMet {
			mark = "✅"
		}
		fmt.Fprintf(&sb, "%s <b>%s</b>: %s → %s\n", mark, esc(st.Subject), esc(domain.FormatAverage(st.Average, scale)), esc(domain.FormatGradeValue(st.PersonalGoal100, scale)))
	}

	ins := d.ComputeStudyInsights(now, period, sess.includeDrafts)
	var rows [][]InlineKeyboardButton
	if ins.HasData && ins.HasPeakHour {
		sb.WriteByte('\n')
		if lang == i18n.LangRU {
			fmt.Fprintf(&sb, "💡 Пик фокуса: <code>%02d:00</code> • ср. %s\n", ins.PeakHour, esc(tr.FormatDuration(ins.AvgSessionMin)))
		} else {
			fmt.Fprintf(&sb, "💡 Peak focus: <code>%02d:00</code> • avg %s\n", ins.PeakHour, esc(tr.FormatDuration(ins.AvgSessionMin)))
		}
	}
	if ins.Calibration != nil && ins.Calibration.HasData {
		if lang == i18n.LangRU {
			fmt.Fprintf(&sb, "⏱ Калибровка оценок времени: <b>%.2f×</b> (выборка: %d)\n", ins.Calibration.OverallRatio, ins.Calibration.Samples)
		} else {
			fmt.Fprintf(&sb, "⏱ Time calibration: <b>%.2f×</b> (%d samples)\n", ins.Calibration.OverallRatio, ins.Calibration.Samples)
		}
	}
	for _, name := range ins.UnderStudiedAtRisk {
		if sm, ok := d.GetSubject(name); ok && sm.ID > 0 {
			cb := fmt.Sprintf("fo:s:%d", sm.ID)
			if ValidateCallbackData(cb) {
				lbl := fmt.Sprintf("▶ Focus %s", truncateRunes(sm.Name, 18))
				if lang == i18n.LangRU {
					lbl = fmt.Sprintf("▶ Фокус: %s", truncateRunes(sm.Name, 18))
				}
				rows = append(rows, []InlineKeyboardButton{btn(lbl, cb)})
				break
			}
		}
	}
	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnFocus, "nav:fo"), btn(tr.Bot.BtnHome, "nav:home")})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) renderWeekPlan(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	now := b.now()
	lang := i18n.NormalizeLang(d.Settings.Language)
	tr := i18n.Get(lang)
	period := clampSessionPeriod(d, sess)
	opts := domain.DefaultWeekPlanOptions()
	plan := service.BuildWeekPlan(d, opts, period, sess.includeDrafts, now)

	var sb strings.Builder
	if lang == i18n.LangRU {
		fmt.Fprintf(&sb, "🗓 <b>План учёбы (%s → %s)</b>\n", esc(plan.StartDate[5:]), esc(plan.EndDate[5:]))
		fmt.Fprintf(&sb, "Запланировано: <b>%s</b> / %s • бюджет %s/дн\n\n",
			esc(tr.FormatDuration(plan.TotalPlannedMin)),
			esc(tr.FormatDuration(plan.TotalCapacityMin)),
			esc(tr.FormatDuration(plan.DailyBudgetMin)),
		)
	} else {
		fmt.Fprintf(&sb, "🗓 <b>Study Plan (%s → %s)</b>\n", esc(plan.StartDate[5:]), esc(plan.EndDate[5:]))
		fmt.Fprintf(&sb, "Planned: <b>%s</b> / %s • budget %s/d\n\n",
			esc(tr.FormatDuration(plan.TotalPlannedMin)),
			esc(tr.FormatDuration(plan.TotalCapacityMin)),
			esc(tr.FormatDuration(plan.DailyBudgetMin)),
		)
	}

	var firstBlk *domain.PlannedBlock
	for _, day := range plan.Days {
		wd := tr.Nav.CalWeekdays[day.Weekday%len(tr.Nav.CalWeekdays)]
		switch {
		case day.IsHoliday:
			fmt.Fprintf(&sb, "🌴 <b>%s %s</b> — %s\n", esc(wd), esc(day.Date[5:]), esc(day.HolidayName))
		case day.IsRestDay && plan.RespectRestDays:
			lbl := "rest day"
			if lang == i18n.LangRU {
				lbl = "выходной"
			}
			fmt.Fprintf(&sb, "😴 <b>%s %s</b> — %s\n", esc(wd), esc(day.Date[5:]), lbl)
		default:
			mark := ""
			if day.Overloaded {
				mark = " ⚠️"
			} else if day.IsToday {
				mark = " •"
			}
			fmt.Fprintf(&sb, "%s %s <code>%s</code> %s/%s%s\n",
				esc(wd), esc(day.Date[5:]),
				botProgressBar(min(100, day.LoadPercent), 8),
				esc(tr.FormatDuration(day.PlannedMin)),
				esc(tr.FormatDuration(day.CapacityMin)),
				mark,
			)
		}
		if day.IsToday && len(day.Blocks) > 0 {
			limit := min(3, len(day.Blocks))
			for i := range limit {
				blk := day.Blocks[i]
				if firstBlk == nil {
					cp := blk
					firstBlk = &cp
				}
				fmt.Fprintf(&sb, "  <code>%s–%s</code> %s: %s\n",
					esc(blk.StartTime), esc(blk.EndTime), esc(blk.Subject), esc(truncateRunes(blk.Title, 28)))
			}
		} else if firstBlk == nil && len(day.Blocks) > 0 {
			cp := day.Blocks[0]
			firstBlk = &cp
		}
	}

	if len(plan.Tips) > 0 {
		fmt.Fprintf(&sb, "\n💡 %s\n", esc(plan.Tips[0]))
	}

	var rows [][]InlineKeyboardButton
	if firstBlk != nil && firstBlk.Kind != domain.TargetKindReview {
		if sm, ok := d.GetSubject(firstBlk.Subject); ok && sm.ID > 0 {
			cb := fmt.Sprintf("fo:s:%d", sm.ID)
			if ValidateCallbackData(cb) {
				lbl := fmt.Sprintf("▶ Focus %s", truncateRunes(sm.Name, 18))
				if lang == i18n.LangRU {
					lbl = fmt.Sprintf("▶ Фокус: %s", truncateRunes(sm.Name, 18))
				}
				rows = append(rows, []InlineKeyboardButton{btn(lbl, cb)})
			}
		}
	}
	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnRefresh, "nav:pl"), btn(tr.Bot.BtnHome, "nav:home")})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) renderHealth(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	now := b.now()
	lang := i18n.NormalizeLang(d.Settings.Language)
	tr := i18n.Get(lang)
	period := clampSessionPeriod(d, sess)
	h := d.ComputeAcademicHealth(period, sess.includeDrafts, d.Settings.FocusDailyGoalMin, d.Settings.FocusWeeklyGoalMin, b.cfg.AttendanceWarnThreshold, now)

	var sb strings.Builder
	if lang == i18n.LangRU {
		fmt.Fprintf(&sb, "🩺 <b>Индекс успеваемости: %d/100 (%s)</b>\n\n", h.Score, esc(h.Grade))
		fmt.Fprintf(&sb, "Баллы:    <code>%s</code> %d/35\n", botProgressBar(h.GPAScore*100/35, 10), h.GPAScore)
		fmt.Fprintf(&sb, "ДЗ:       <code>%s</code> %d/25\n", botProgressBar(h.HWScore*100/25, 10), h.HWScore)
		fmt.Fprintf(&sb, "Фокус:    <code>%s</code> %d/20\n", botProgressBar(h.FocusScore*100/20, 10), h.FocusScore)
		fmt.Fprintf(&sb, "Пропуски: <code>%s</code> %d/10\n", botProgressBar(h.AttendanceScore*10, 10), h.AttendanceScore)
		fmt.Fprintf(&sb, "Повтор:   <code>%s</code> %d/10\n", botProgressBar(h.ReviewScore*10, 10), h.ReviewScore)
	} else {
		fmt.Fprintf(&sb, "🩺 <b>Academic Health: %d/100 (%s)</b>\n\n", h.Score, esc(h.Grade))
		fmt.Fprintf(&sb, "GPA:      <code>%s</code> %d/35\n", botProgressBar(h.GPAScore*100/35, 10), h.GPAScore)
		fmt.Fprintf(&sb, "HW:       <code>%s</code> %d/25\n", botProgressBar(h.HWScore*100/25, 10), h.HWScore)
		fmt.Fprintf(&sb, "Focus:    <code>%s</code> %d/20\n", botProgressBar(h.FocusScore*100/20, 10), h.FocusScore)
		fmt.Fprintf(&sb, "Attend.:  <code>%s</code> %d/10\n", botProgressBar(h.AttendanceScore*10, 10), h.AttendanceScore)
		fmt.Fprintf(&sb, "Reviews:  <code>%s</code> %d/10\n", botProgressBar(h.ReviewScore*10, 10), h.ReviewScore)
	}
	if len(h.Forecasts) > 0 {
		sb.WriteByte('\n')
		if lang == i18n.LangRU {
			sb.WriteString("<b>Прогноз по предметам</b>\n")
		} else {
			sb.WriteString("<b>Subject Forecast</b>\n")
		}
		limit := min(5, len(h.Forecasts))
		for _, fc := range h.Forecasts[:limit] {
			arrow := "→"
			if fc.Trend == "up" {
				arrow = "↑"
			} else if fc.Trend == "down" {
				arrow = "↓"
			}
			fmt.Fprintf(&sb, "%s <b>%s</b>: %s → %s\n",
				arrow,
				esc(fc.Subject),
				esc(domain.FormatAverage(fc.CurrentAvg, h.GradingScale)),
				esc(domain.FormatAverage(fc.ProjectedAvg, h.GradingScale)),
			)
		}
	}
	ins := d.ComputeStudyInsights(now, period, sess.includeDrafts)
	var rows [][]InlineKeyboardButton
	if ins.HasData && ins.HasPeakHour {
		sb.WriteByte('\n')
		if lang == i18n.LangRU {
			fmt.Fprintf(&sb, "💡 Пик фокуса: <code>%02d:00</code> • ср. %s\n", ins.PeakHour, esc(tr.FormatDuration(ins.AvgSessionMin)))
		} else {
			fmt.Fprintf(&sb, "💡 Peak focus: <code>%02d:00</code> • avg %s\n", ins.PeakHour, esc(tr.FormatDuration(ins.AvgSessionMin)))
		}
	}
	if ins.Calibration != nil && ins.Calibration.HasData {
		if lang == i18n.LangRU {
			fmt.Fprintf(&sb, "⏱ Калибровка оценок времени: <b>%.2f×</b> (выборка: %d)\n", ins.Calibration.OverallRatio, ins.Calibration.Samples)
		} else {
			fmt.Fprintf(&sb, "⏱ Time calibration: <b>%.2f×</b> (%d samples)\n", ins.Calibration.OverallRatio, ins.Calibration.Samples)
		}
	}
	for _, name := range ins.UnderStudiedAtRisk {
		if sm, ok := d.GetSubject(name); ok && sm.ID > 0 {
			cb := fmt.Sprintf("fo:s:%d", sm.ID)
			if ValidateCallbackData(cb) {
				lbl := fmt.Sprintf("▶ Focus %s", truncateRunes(sm.Name, 18))
				if lang == i18n.LangRU {
					lbl = fmt.Sprintf("▶ Фокус: %s", truncateRunes(sm.Name, 18))
				}
				rows = append(rows, []InlineKeyboardButton{btn(lbl, cb)})
				break
			}
		}
	}
	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnFocus, "nav:fo"), btn(tr.Bot.BtnHome, "nav:home")})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) handleUndoCommand(ctx context.Context, chatID int64, sess *chatSession) {
	b.diaryMu.Lock()
	var opts storage.RestoreUndoOptions
	if cur, err := b.store.Load(); err == nil && cur != nil {
		opts.PreserveTimer = true
		if cur.ActiveTimer != nil {
			cp := *cur.ActiveTimer
			opts.TimerOverride = &cp
		}
	}
	res, err := b.store.RestoreUndo(opts)
	if err != nil {
		lang := i18n.LangEN
		if b.cachedDiary != nil {
			lang = b.cachedDiary.Settings.Language
		}
		b.diaryMu.Unlock()
		tr := i18n.Get(lang)
		var msg string
		if errors.Is(err, storage.ErrUndoEmpty) {
			msg = tr.Status.UndoEmpty
		} else {
			msg = tr.Bot.ErrSaveFailed
		}
		_, _ = b.client.SendMessage(ctx, chatID, "ℹ️ "+esc(msg), nil)
		return
	}
	res.Restored.SetViewYear(res.Restored.OperationalYear())
	if rev, revErr := b.store.DiaryRevision(); revErr == nil {
		b.cachedDiary = res.Restored.Clone()
		b.cachedRev = rev
	} else {
		b.cachedDiary = nil
		b.cachedRev = 0
	}
	b.diaryMu.Unlock()
	lang := i18n.NormalizeLang(res.Restored.Settings.Language)
	tr := i18n.Get(lang)
	lbl := strings.TrimSpace(res.Meta.Label)
	if lbl == "" {
		lbl = tr.History.DefaultLbl
	}
	var text string
	if lang == i18n.LangRU {
		text = fmt.Sprintf("↶ <b>Отменено:</b> %s", esc(lbl))
	} else {
		text = fmt.Sprintf("↶ <b>Undone:</b> %s", esc(lbl))
	}
	kb := &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.OpenMenuBtn, "nav:home")}}}
	_ = b.sendOrEditMenu(ctx, chatID, sess, text, kb, true)
}

func formatBotClozePrompt(prompt string, revealed bool) string {
	segs := domain.ParseCloze(prompt)
	if len(segs) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, seg := range segs {
		if !seg.IsCloze {
			sb.WriteString(esc(seg.Text))
			continue
		}
		if !revealed {
			if seg.Hint != "" {
				sb.WriteString("<code>[" + esc(seg.Hint) + "]</code>")
			} else {
				sb.WriteString("<code>[...]</code>")
			}
		} else {
			sb.WriteString("<b>" + esc(seg.Answer) + "</b>")
		}
	}
	return sb.String()
}

func (b *Bot) renderReview(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)

	if sess.review.cram {
		// Drop any cards deleted externally while preserving queue order.
		var liveQueue []int
		var curCard domain.ReviewCard
		found := false
		for _, id := range sess.review.cramQueue {
			if c, ok := d.GetReviewCardByID(id); ok && c.AcademicYear == d.ActiveYear() {
				if !found {
					curCard = c
					found = true
				}
				liveQueue = append(liveQueue, id)
			}
		}
		sess.review.cramQueue = liveQueue
		if !found {
			sess.review = reviewDraft{}
			kb := &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnHome, "nav:home")}}}
			return esc(tr.Bot.ReviewCramDone), kb
		}
		if sess.review.cardID != curCard.ID {
			sess.review.cardID = curCard.ID
			sess.review.revealed = false
		}
		promptHTML := formatBotClozePrompt(curCard.Prompt, sess.review.revealed)
		text := fmt.Sprintf(tr.Bot.ReviewCramTitleFmt, len(liveQueue), esc(curCard.Subject), promptHTML)
		var rows [][]InlineKeyboardButton
		if !sess.review.revealed {
			rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnReveal, fmt.Sprintf("rv:rev:%d", curCard.ID))})
		} else {
			ans := curCard.Answer
			if ans == "" && domain.HasCloze(curCard.Prompt) {
				ans = strings.Join(domain.ExtractClozeAnswers(curCard.Prompt), " • ")
			}
			if ans == "" {
				ans = "—"
			}
			text += "\n\n💡 <b>" + esc(tr.Review.AnswerLabel) + "</b>\n" + esc(ans)
			rows = append(rows, []InlineKeyboardButton{
				btn(tr.Bot.BtnCramAgain, fmt.Sprintf("rv:ca:%d", curCard.ID)),
				btn(tr.Bot.BtnCramGotIt, fmt.Sprintf("rv:cg:%d", curCard.ID)),
			})
		}
		rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnHome, "nav:home")})
		return text, &InlineKeyboardMarkup{InlineKeyboard: rows}
	}

	due := d.FilterReviewCards("", true, now)
	if len(due) == 0 {
		sess.review = reviewDraft{}
		kb := &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{btn(tr.Bot.BtnHome, "nav:home")}}}
		return esc(tr.Bot.ReviewEmpty), kb
	}

	card := due[0]
	if sess.review.cardID != card.ID {
		sess.review = reviewDraft{cardID: card.ID, revealed: false}
	}

	promptHTML := formatBotClozePrompt(card.Prompt, sess.review.revealed)
	text := fmt.Sprintf(tr.Bot.ReviewTitleFmt, len(due), esc(card.Subject), promptHTML)
	var rows [][]InlineKeyboardButton
	if !sess.review.revealed {
		rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnReveal, fmt.Sprintf("rv:rev:%d", card.ID))})
	} else {
		ans := card.Answer
		if ans == "" && domain.HasCloze(card.Prompt) {
			ans = strings.Join(domain.ExtractClozeAnswers(card.Prompt), " • ")
		}
		if ans == "" {
			ans = "—"
		}
		text += "\n\n💡 <b>" + esc(tr.Review.AnswerLabel) + "</b>\n" + esc(ans)
		rows = append(rows, []InlineKeyboardButton{
			btn(tr.Review.RateAgain, fmt.Sprintf("rv:r:%d:1", card.ID)),
			btn(tr.Review.RateHard, fmt.Sprintf("rv:r:%d:2", card.ID)),
		})
		rows = append(rows, []InlineKeyboardButton{
			btn(tr.Review.RateGood, fmt.Sprintf("rv:r:%d:3", card.ID)),
			btn(tr.Review.RateEasy, fmt.Sprintf("rv:r:%d:4", card.ID)),
		})
	}
	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnHome, "nav:home")})
	return text, &InlineKeyboardMarkup{InlineKeyboard: rows}
}

// ── 8. Remarks & Attendance ──────────────────────────────────────────────────

func (b *Bot) renderRemarksAndAttendance(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	period := clampSessionPeriod(d, sess)
	yc := d.ActiveYearConfig()
	remarks := d.FilterRemarks(period, "")
	att := d.AttendanceAnalyticsWithThreshold(period, b.cfg.AttendanceWarnThreshold)

	var sb strings.Builder
	fmt.Fprintf(&sb, tr.Bot.RemAttTitleFmt+"\n\n", esc(tr.PeriodLabel(period, yc.PeriodMode)))
	fmt.Fprintf(&sb, "%s\n\n", esc(fmt.Sprintf(
		tr.Attendance.HeaderFmt,
		tr.PeriodLabel(period, yc.PeriodMode),
		att.TotalLessons, att.AbsentLessons, att.SickLessons, att.ExcusedLessons, att.LateCount,
	)))

	var rows [][]InlineKeyboardButton
	rows = append(rows, []InlineKeyboardButton{
		btn(tr.Bot.BtnAddRemark, "ra:rem"),
		btn(tr.Bot.BtnAddAttendance, "ra:att"),
	})

	activeCount := 0
	for _, r := range remarks {
		if r.Resolved {
			continue
		}
		activeCount++
		fmt.Fprintf(&sb, "❗ <code>%s</code> <b>%s</b>: %s\n", r.Date.Format("01-02"), esc(r.Subject), esc(r.Text))
		if activeCount <= 5 {
			rows = append(rows, []InlineKeyboardButton{
				btn(fmt.Sprintf("%s: %s", tr.Bot.BtnResolveRemark, truncateRunes(r.Subject, 18)), fmt.Sprintf("ra:res:%d", r.ID)),
			})
		}
	}
	if activeCount == 0 {
		sb.WriteString(esc(tr.Bot.RemEmpty) + "\n")
	}

	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnHome, "nav:home")})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) renderRemSubjPicker(d *domain.Diary, page int) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	kb := buildSubjectPickerKeyboard(d.SubjectsForActiveYear(), page, "rar:s", "rar:sp", "rar:s:new", "nav:ra", tr)
	return tr.Bot.BtnAddRemark + "\n" + tr.Bot.AskSubjectName, kb
}

func (b *Bot) renderAttSubjPicker(d *domain.Diary, page int) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	kb := buildSubjectPickerKeyboard(d.SubjectsForActiveYear(), page, "raa:s", "raa:sp", "raa:s:new", "nav:ra", tr)
	return tr.Bot.BtnAddAttendance + "\n" + tr.Bot.AskSubjectName, kb
}

func (b *Bot) renderAttKindPicker(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	text := fmt.Sprintf(tr.Bot.AttStepKindFmt, esc(sess.att.subject))
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Attendance.Absent, "raa:k:absent"), btn(tr.Attendance.Sick, "raa:k:sick")},
			{btn(tr.Attendance.Excused, "raa:k:excused"), btn(tr.Attendance.Late, "raa:k:late")},
			{btn(tr.Bot.BtnBack, "ra:att")},
		},
	}
	return text, kb
}

func (b *Bot) renderAttLessonsPicker(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	text := fmt.Sprintf(tr.Bot.AttStepLessonsFmt, esc(sess.att.subject), esc(tr.FormatAttendanceKind(sess.att.kind)))
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn("1", "raa:n:1"), btn("2", "raa:n:2"), btn("3", "raa:n:3"), btn("4", "raa:n:4")},
			{btn(tr.Bot.BtnBack, "ra:att")},
		},
	}
	return text, kb
}

func (b *Bot) renderAttReasonPrompt(d *domain.Diary) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Bot.BtnSkipReason, "raa:skip"), btn(tr.Bot.BtnCancel, "nav:ra")},
		},
	}
	return esc(tr.Bot.AskAttReason), kb
}

// ── 9. Settings & Unpair ─────────────────────────────────────────────────────

func (b *Bot) renderSettings(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	yc := d.ActiveYearConfig()
	now := b.now()
	remState := tr.Bot.RemindersOff
	if b.isMuted(now) {
		remState = fmt.Sprintf(tr.Bot.MutedUntilFmt, b.mutedUntil().Format("01-02 15:04"))
	} else if b.remindersEnabled() {
		remState = tr.Bot.RemindersOn
	}
	morning := b.cfg.Telegram.Reminders.MorningTime
	if morning == "" {
		morning = "—"
	}
	evening := b.cfg.Telegram.Reminders.EveningTime
	if evening == "" {
		evening = "—"
	}

	text := tr.Bot.SettingsTitle + "\n\n" + fmt.Sprintf(
		tr.Bot.SettingsInfoFmt,
		esc(d.ActiveYear()),
		esc(tr.GradingScaleLabel(yc.GradingScale)),
		esc(tr.PeriodModeLabel(yc.PeriodMode)),
		esc(remState),
		esc(morning),
		esc(evening),
	)
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(fmt.Sprintf(tr.Bot.BtnLangFmt, strings.ToUpper(tr.LangCode)), "cfg:lang")},
			{btn(fmt.Sprintf(tr.Bot.BtnDraftsFmt, yesNoWord(sess.includeDrafts, tr)), "cfg:drafts:cfg")},
			{btn(fmt.Sprintf(tr.Bot.BtnRemindersFmt, remState), "cfg:rem"), btn(tr.Bot.BtnMute24h, "cfg:mute24")},
			{btn(tr.Bot.BtnUnpair, "cfg:unpair")},
			{btn(tr.Bot.BtnHome, "nav:home")},
		},
	}
	return text, kb
}

func (b *Bot) renderUnpairConfirm(d *domain.Diary) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Bot.BtnConfirmUnpair, "cfg:unpairok"), btn(tr.Bot.BtnCancel, "nav:cfg")},
		},
	}
	return esc(tr.Bot.UnpairPrompt), kb
}
