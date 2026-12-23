package bot

import (
	"fmt"
	"html"
	"strings"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

const (
	pageSizeSubjects = 8
	pageSizeList     = 6
)

func esc(s string) string {
	return html.EscapeString(strings.TrimSpace(s))
}

func btn(text, data string) InlineKeyboardButton {
	return InlineKeyboardButton{Text: text, CallbackData: data}
}

func yesNoWord(v bool, tr i18n.Catalog) string {
	if v {
		return tr.Nav.YesWord
	}
	return tr.Nav.NoWord
}

func clampSessionPeriod(d *domain.Diary, sess *chatSession) int {
	maxP := d.ActiveYearConfig().PeriodCount()
	if sess.period < 0 || sess.period > maxP {
		sess.period = 0
	}
	return sess.period
}

func (b *Bot) formatLiveLessonHTML(live domain.LiveLessonInfo, tr i18n.Catalog) string {
	if live.OnHoliday {
		return "🌴 " + esc(fmt.Sprintf(tr.Bells.HolidayDashFmt, live.HolidayName))
	}
	switch live.State {
	case domain.LiveLessonInClass:
		line := tr.FormatInClassDash(live.CurrentLessonNumber, esc(live.CurrentLesson.Subject), esc(live.CurrentEndTime), live.MinutesLeft)
		if live.NextLesson != nil {
			line += fmt.Sprintf(tr.Bells.InClassNextSuffix, esc(tr.FormatLessonShort(live.NextLessonNumber, live.NextLesson.Subject)), esc(live.NextLesson.StartTime))
		}
		return "▶ " + line
	case domain.LiveLessonBreak:
		return "☕ " + fmt.Sprintf(tr.Bells.BreakDashFmt, live.MinutesLeft, esc(tr.FormatLessonShort(live.NextLessonNumber, live.NextLesson.Subject)), esc(live.NextLesson.StartTime))
	case domain.LiveLessonUpcoming:
		return "⏰ " + fmt.Sprintf(tr.Bells.UpcomingDashFmt, live.MinutesLeft, esc(tr.FormatLessonShort(live.NextLessonNumber, live.NextLesson.Subject)), esc(live.NextLesson.StartTime))
	default:
		return tr.Bot.NoLiveLesson
	}
}

// buildSubjectPickerKeyboard uses stable Subject.ID values in callback_data.
func buildSubjectPickerKeyboard(subjects []domain.Subject, page int, itemPrefix, pagePrefix, newCB, backCB string, tr i18n.Catalog) *InlineKeyboardMarkup {
	totalPages := max(1, (len(subjects)+pageSizeSubjects-1)/pageSizeSubjects)
	page = max(0, min(totalPages-1, page))
	start := page * pageSizeSubjects
	end := min(len(subjects), start+pageSizeSubjects)

	var rows [][]InlineKeyboardButton
	for i := start; i < end; i += 2 {
		row := []InlineKeyboardButton{
			btn(truncateRunes(subjects[i].Name, 24), fmt.Sprintf("%s:%d", itemPrefix, subjects[i].ID)),
		}
		if i+1 < end {
			row = append(row, btn(truncateRunes(subjects[i+1].Name, 24), fmt.Sprintf("%s:%d", itemPrefix, subjects[i+1].ID)))
		}
		rows = append(rows, row)
	}

	if totalPages > 1 {
		var nav []InlineKeyboardButton
		if page > 0 {
			nav = append(nav, btn(tr.Bot.BtnPrev, fmt.Sprintf("%s:%d", pagePrefix, page-1)))
		}
		if page+1 < totalPages {
			nav = append(nav, btn(tr.Bot.BtnNext, fmt.Sprintf("%s:%d", pagePrefix, page+1)))
		}
		if len(nav) > 0 {
			rows = append(rows, nav)
		}
	}

	var bottom []InlineKeyboardButton
	if newCB != "" {
		bottom = append(bottom, btn(tr.Bot.BtnOtherSubject, newCB))
	}
	bottom = append(bottom, btn(tr.Bot.BtnBack, backCB))
	rows = append(rows, bottom)
	return &InlineKeyboardMarkup{InlineKeyboard: rows}
}

// ── 1. Home, Now & Today ─────────────────────────────────────────────────────

func (b *Bot) renderHome(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
	period := clampSessionPeriod(d, sess)
	yc := d.EffectiveYearConfig(period)
	dash := d.DashboardWithWarnThreshold(period, now, sess.includeDrafts, b.cfg.AttendanceWarnThreshold)

	var sb strings.Builder
	fmt.Fprintf(&sb, tr.Bot.HomeTitleFmt+"\n", esc(d.Owner), esc(d.ActiveYear()), esc(tr.PeriodLabel(period, yc.PeriodMode)))
	fmt.Fprintf(&sb, tr.Bot.HomeAvgFmt, esc(domain.FormatAverage(dash.OverallAvg, yc.GradingScale)), dash.TotalGrades)
	if dash.CreditGPA.Valid {
		fmt.Fprintf(&sb, " • %s", esc(fmt.Sprintf(
			tr.Dash.CreditGPAFmt,
			domain.FormatAverage(dash.CreditGPA.Avg, yc.GradingScale),
			domain.FormatCredits(dash.CreditGPA.TotalCredits),
			dash.CreditGPA.CoveredSubjects,
			dash.CreditGPA.TotalSubjects,
		)))
	}
	sb.WriteString("\n\n")

	sb.WriteString(b.formatLiveLessonHTML(dash.LiveLesson, tr))
	sb.WriteString("\n\n")

	hwLine := fmt.Sprintf("📝 %s", fmt.Sprintf(tr.Dash.ActiveHW, dash.ActiveHW))
	if dash.OverdueHW > 0 {
		hwLine += " • ⚠️ " + fmt.Sprintf(tr.Dash.Overdue, dash.OverdueHW)
	}
	sb.WriteString(esc(hwLine) + "\n")

	if len(dash.UpcomingExams) > 0 {
		ex := dash.UpcomingExams[0]
		days, ok := domain.DaysUntilDue(ex.Date, now)
		fmt.Fprintf(&sb, tr.Bot.NextExamFmt+"\n", esc(ex.Subject), esc(ex.Title), esc(tr.FormatCountdown(ex.Date, days, ok)))
	}
	if dash.ActiveRemarks > 0 {
		fmt.Fprintf(&sb, tr.Bot.ActiveRemarksFmt+"\n", dash.ActiveRemarks)
	}
	if dash.DueReviews > 0 {
		fmt.Fprintf(&sb, "🧠 %s\n", esc(fmt.Sprintf(tr.Dash.DueReviewsFmt, dash.DueReviews)))
	}
	fmt.Fprintf(&sb, tr.Bot.FocusTodayFmt+"\n", esc(tr.FormatDuration(dash.Study.TodayMinutes)))

	planLbl := "🗓 Plan"
	if i18n.NormalizeLang(d.Settings.Language) == i18n.LangRU {
		planLbl = "🗓 План"
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Bot.BtnAddGrade, "ga:start"), btn(tr.Bot.BtnGrades, "nav:gr:0")},
			{btn(fmt.Sprintf(tr.Bot.BtnHWFmt, dash.ActiveHW), "nav:hw:0"), btn(tr.Bot.BtnSchedule, fmt.Sprintf("nav:sc:%d:%d", sess.schedDay, sess.schedParity))},
			{btn(tr.Bot.BtnStats, fmt.Sprintf("nav:st:%d", period)), btn(tr.Bot.BtnExams, "nav:ex:0")},
			{btn(tr.Bot.BtnCalc, "nav:calc"), btn(tr.Bot.BtnFocus, "nav:fo"), btn(tr.Bot.BtnReview, "nav:rv")},
			{btn(tr.Bot.BtnWeekReview, "nav:wk"), btn(planLbl, "nav:pl"), btn(tr.Bot.BtnNow, "nav:now")},
			{btn(tr.Bot.BtnRemAtt, "nav:ra"), btn(tr.Bot.BtnSettings, "nav:cfg"), btn(tr.Bot.BtnRefresh, "nav:home")},
		},
	}
	return sb.String(), kb
}

func (b *Bot) renderWeeklyReview(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
	period := clampSessionPeriod(d, sess)
	wr := d.WeeklyReview(now, period, sess.includeDrafts)
	scale := wr.GradingScale

	var sb strings.Builder
	fmt.Fprintf(&sb, tr.Bot.WeekTitleFmt+"\n\n", esc(wr.StartDate), esc(wr.EndDate))

	gradeLine := fmt.Sprintf(
		tr.WeeklyReview.GradesLineFmt,
		wr.GradesCount,
		domain.FormatAverage(wr.GradesAvg, scale),
		domain.FormatAverage(wr.OverallAvgNow, scale),
	)
	if wr.HasPriorOverall {
		gradeLine += fmt.Sprintf(tr.WeeklyReview.DeltaFmt, wr.OverallDelta)
	}
	sb.WriteString("📘 " + esc(gradeLine) + "\n")
	sb.WriteString("📝 " + esc(fmt.Sprintf(tr.WeeklyReview.HWLineFmt, wr.CompletedHWCount, wr.ActiveHWCount, wr.OverdueHWCount)) + "\n")
	sb.WriteString("⏱ " + esc(fmt.Sprintf(tr.WeeklyReview.FocusLineFmt, tr.FormatDuration(wr.FocusMinutes), tr.FormatSignedDuration(wr.FocusDeltaMin), wr.StreakDays)) + "\n")
	sb.WriteString("🧠 " + esc(fmt.Sprintf(tr.WeeklyReview.ReviewLineFmt, wr.ReviewsCompleted, wr.ReviewsDue)) + "\n")

	if len(wr.SubjectDeltas) > 0 {
		sb.WriteString("\n<b>" + esc(tr.WeeklyReview.SecSubjects) + "</b>\n")
		limit := min(5, len(wr.SubjectDeltas))
		for i := range limit {
			sd := wr.SubjectDeltas[i]
			deltaPart := ""
			if sd.HasPrior {
				deltaPart = fmt.Sprintf(" (%+.2f)", sd.Delta)
			}
			fmt.Fprintf(&sb, "• <b>%s</b>: %d× → <code>%s</code>%s\n",
				esc(sd.Subject), sd.Count, esc(domain.FormatAverage(sd.WeekAvg, scale)), esc(deltaPart))
		}
	}

	if wr.TopPriority != nil {
		reasons := make([]string, 0, len(wr.TopPriority.Reasons))
		for _, r := range wr.TopPriority.Reasons {
			reasons = append(reasons, tr.FormatQueueReason(r))
		}
		sb.WriteString("\n🎯 <b>" + esc(tr.WeeklyReview.SecPriority) + "</b>\n")
		sb.WriteString(esc(fmt.Sprintf(
			tr.WeeklyReview.PriorityFmt,
			wr.TopPriority.Subject,
			domain.FormatAverage(wr.TopPriority.Average, scale),
			wr.TopPriority.UpcomingHW,
			wr.TopPriority.UpcomingEx,
			strings.Join(reasons, ", "),
		)) + "\n")
	}

	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Bot.BtnStats, fmt.Sprintf("nav:st:%d", period)), btn(tr.Bot.BtnRefresh, "nav:wk")},
			{btn(tr.Bot.BtnHome, "nav:home")},
		},
	}
	return sb.String(), kb
}

func (b *Bot) renderNow(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
	live := d.LiveLessonStatus(now)

	var sb strings.Builder
	sb.WriteString(tr.Bot.NowTitle + "\n\n")
	sb.WriteString(b.formatLiveLessonHTML(live, tr) + "\n")

	if live.CurrentLesson != nil && live.CurrentLesson.Room != "" {
		fmt.Fprintf(&sb, "🚪 %s %s\n", esc(tr.Dash.RoomShort), esc(live.CurrentLesson.Room))
	} else if live.NextLesson != nil && live.NextLesson.Room != "" {
		fmt.Fprintf(&sb, "🚪 %s %s\n", esc(tr.Dash.RoomShort), esc(live.NextLesson.Room))
	}

	if d.ActiveTimer != nil && d.ActiveTimer.Running && !d.ActiveTimer.Deadline.IsZero() {
		rem := d.ActiveTimer.Deadline.Sub(now)
		if rem > 0 {
			mins := int(rem.Minutes())
			secs := int(rem.Seconds()) % 60
			phase := tr.Focus.PhaseWork
			if d.ActiveTimer.OnBreak {
				phase = tr.Focus.PhaseBreak
			}
			fmt.Fprintf(&sb, "\n🍅 <b>%s:</b> %02d:%02d (%s)\n", esc(phase), mins, secs, esc(tr.FormatStudySubject(d.ActiveTimer.Subject)))
		}
	}

	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Bot.BtnSchedule, fmt.Sprintf("nav:sc:%d:%d", sess.schedDay, sess.schedParity)), btn(tr.Bot.BtnFocus, "nav:fo")},
			{btn(tr.Bot.BtnRefresh, "nav:now"), btn(tr.Bot.BtnHome, "nav:home")},
		},
	}
	return sb.String(), kb
}

func (b *Bot) renderToday(d *domain.Diary, includeDrafts bool) (string, *InlineKeyboardMarkup) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
	dash := d.DashboardWithWarnThreshold(0, now, includeDrafts, b.cfg.AttendanceWarnThreshold)

	var sb strings.Builder
	dayLabel := tr.Nav.CalWeekdays[6]
	if dash.DayIndex >= 0 && dash.DayIndex < domain.WeekdayCount {
		dayLabel = tr.Nav.Weekdays[dash.DayIndex]
	}
	fmt.Fprintf(&sb, tr.Bot.TodayTitleFmt+"\n\n", esc(dayLabel), esc(tr.Schedule.WeekParityShort[dash.WeekParity]))

	sb.WriteString(tr.Bot.TodaySchedHeader + "\n")
	if dash.LiveLesson.OnHoliday {
		sb.WriteString("🌴 " + esc(fmt.Sprintf(tr.Bells.HolidayDashFmt, dash.LiveLesson.HolidayName)) + "\n")
	} else if len(dash.TodayLessons) == 0 {
		sb.WriteString("<i>" + esc(strings.TrimSpace(tr.Dash.NoLessons)) + "</i>\n")
	} else {
		for i, l := range dash.TodayLessons {
			endStr := d.LessonEndTime(l.StartTime)
			timeRange := l.StartTime
			if endStr != "" {
				timeRange = fmt.Sprintf("%s–%s", l.StartTime, endStr)
			}
			marker := ""
			if dash.LiveLesson.State == domain.LiveLessonInClass && dash.LiveLesson.CurrentLesson != nil && dash.LiveLesson.CurrentLesson.ID == l.ID {
				marker = "▶ "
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
			fmt.Fprintf(&sb, "%s%s <code>%s</code> <b>%s</b>%s%s\n", marker, numPrefix, esc(timeRange), esc(l.Subject), esc(ovTag), esc(room))
		}
	}

	sb.WriteString("\n" + tr.Bot.QueueHeader + "\n")
	if len(dash.SmartQueue) == 0 {
		sb.WriteString(esc(strings.TrimSpace(tr.Dash.QueueEmpty)) + "\n")
	} else {
		limit := min(5, len(dash.SmartQueue))
		for i := range limit {
			it := dash.SmartQueue[i]
			tag := tr.Dash.QueueTagHW
			if it.Kind == domain.TargetKindExam {
				tag = tr.Dash.QueueTagExam
			}
			fmt.Fprintf(&sb, "%d. [%s] <b>%s</b> — %s (%s)\n", i+1, esc(tag), esc(it.Subject), esc(it.Title), esc(it.DueDate))
		}
	}

	var kbRows [][]InlineKeyboardButton
	hwBtns := 0
	for _, it := range dash.SmartQueue {
		if it.Kind != domain.TargetKindHW || it.ID <= 0 || hwBtns >= 3 {
			continue
		}
		label := fmt.Sprintf("✓ %s: %s", it.Subject, truncateRunes(it.Title, 18))
		cbData := fmt.Sprintf("td:hw:%d", it.ID)
		if ValidateCallbackData(cbData) {
			kbRows = append(kbRows, []InlineKeyboardButton{btn(label, cbData)})
			hwBtns++
		}
	}
	kbRows = append(kbRows, []InlineKeyboardButton{btn(tr.Bot.OpenMenuBtn, "nav:home")})
	kb := &InlineKeyboardMarkup{InlineKeyboard: kbRows}
	return sb.String(), kb
}

// ── 2. Grades & Grade Wizard ─────────────────────────────────────────────────

func (b *Bot) renderGrades(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	period := clampSessionPeriod(d, sess)
	yc := d.EffectiveYearConfig(period)
	entries := d.FilterGradesAndRemarks(period, "", domain.SortByDateDesc)

	totalPages := max(1, (len(entries)+pageSizeList-1)/pageSizeList)
	sess.gradesPage = max(0, min(totalPages-1, sess.gradesPage))
	start := sess.gradesPage * pageSizeList
	end := min(len(entries), start+pageSizeList)

	var sb strings.Builder
	fmt.Fprintf(&sb, tr.Bot.GradesTitleFmt+"\n\n", esc(tr.PeriodLabel(period, yc.PeriodMode)))
	if len(entries) == 0 {
		sb.WriteString("<i>" + esc(tr.Bot.GradesEmpty) + "</i>\n")
	} else {
		activeScale := yc.GradingScale
		for _, e := range entries[start:end] {
			if e.IsRemark {
				r := e.Remark
				mark := "❗"
				if r.Resolved {
					mark = "✅"
				}
				fmt.Fprintf(&sb, "%s <code>%s</code> <b>%s</b> — %s\n", mark, r.Date.Format("01-02"), esc(r.Subject), esc(truncateRunes(r.Text, 50)))
				continue
			}
			g := e.Grade
			valStr := domain.FormatGradeValue(g.Value100, activeScale)
			extra := ""
			if g.Draft {
				extra += " [~]"
			}
			if g.Category != "" {
				if short := tr.FormatGradeCategoryShort(g.Category); short != "" {
					extra += " [" + short + "]"
				}
			}
			if g.Comment != "" {
				extra += " — " + truncateRunes(g.Comment, 36)
			}
			fmt.Fprintf(&sb, "• <code>%s</code> <b>%s</b>: <b>%s</b> (×%s)%s\n",
				g.Date.Format("01-02"), esc(g.Subject), esc(valStr), esc(domain.FormatWeight(g.Weight)), esc(extra))
		}
	}

	var rows [][]InlineKeyboardButton
	rows = append(rows, []InlineKeyboardButton{
		btn(tr.Bot.BtnAddGrade, "ga:start"),
		btn(tr.Bot.BtnStats, fmt.Sprintf("nav:st:%d", period)),
	})
	if totalPages > 1 {
		var nav []InlineKeyboardButton
		if sess.gradesPage > 0 {
			nav = append(nav, btn(tr.Bot.BtnPrev, fmt.Sprintf("nav:gr:%d", sess.gradesPage-1)))
		}
		if sess.gradesPage+1 < totalPages {
			nav = append(nav, btn(tr.Bot.BtnNext, fmt.Sprintf("nav:gr:%d", sess.gradesPage+1)))
		}
		if len(nav) > 0 {
			rows = append(rows, nav)
		}
	}
	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnHome, "nav:home")})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) renderGradeSubjStep(d *domain.Diary, sess *chatSession, page int) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	subjects := d.SubjectsForActiveYear()
	sess.subjPage = page
	kb := buildSubjectPickerKeyboard(subjects, page, "ga:s", "ga:sp", "ga:s:new", "nav:home", tr)
	return tr.Bot.GradeStepSubj, kb
}

func (b *Bot) renderGradeValStep(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	yc := d.ActiveYearConfig()
	scale := yc.GradingScale

	text := fmt.Sprintf(tr.Bot.GradeStepValFmt, esc(sess.grade.subject), esc(domain.FormatScaleRange(scale)))
	var rows [][]InlineKeyboardButton

	switch scale {
	case domain.Scale5:
		var row []InlineKeyboardButton
		for v := 5; v >= 1; v-- {
			row = append(row, btn(fmt.Sprintf("%d", v), fmt.Sprintf("ga:v:%d", v*100)))
		}
		rows = append(rows, row)
		rows = append(rows, []InlineKeyboardButton{btn("4.5", "ga:v:450"), btn("3.5", "ga:v:350"), btn(tr.Bot.BtnCustomValue, "ga:v:custom")})

	case domain.ScaleGPA4:
		rows = append(rows, []InlineKeyboardButton{
			btn("A", "ga:v:400"), btn("A-", "ga:v:370"), btn("B+", "ga:v:330"), btn("B", "ga:v:300"),
		})
		rows = append(rows, []InlineKeyboardButton{
			btn("B-", "ga:v:270"), btn("C+", "ga:v:230"), btn("C", "ga:v:200"), btn("D", "ga:v:100"), btn("F", "ga:v:0"),
		})

	case domain.Scale10:
		for _, vals := range [][]int{{10, 9, 8, 7, 6}, {5, 4, 3, 2, 1}} {
			var row []InlineKeyboardButton
			for _, v := range vals {
				row = append(row, btn(fmt.Sprintf("%d", v), fmt.Sprintf("ga:v:%d", v*100)))
			}
			rows = append(rows, row)
		}

	case domain.Scale12:
		for _, vals := range [][]int{{12, 11, 10, 9}, {8, 7, 6, 5}, {4, 3, 2, 1}} {
			var row []InlineKeyboardButton
			for _, v := range vals {
				row = append(row, btn(fmt.Sprintf("%d", v), fmt.Sprintf("ga:v:%d", v*100)))
			}
			rows = append(rows, row)
		}

	case domain.Scale100:
		for _, vals := range [][]int{{100, 95, 90, 85}, {80, 75, 70, 60}} {
			var row []InlineKeyboardButton
			for _, v := range vals {
				row = append(row, btn(fmt.Sprintf("%d%%", v), fmt.Sprintf("ga:v:%d", v*100)))
			}
			rows = append(rows, row)
		}
		rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnCustomValue, "ga:v:custom")})
	}

	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnBack, "ga:start"), btn(tr.Bot.BtnHome, "nav:home")})
	return text, &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) renderGradeOptsStep(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	yc := d.ActiveYearConfig()
	if sess.grade.period < 1 || sess.grade.period > yc.PeriodCount() {
		sess.grade.period = d.PeriodForDate(d.ActiveYear(), b.now())
	}
	if sess.grade.weight < domain.MinWeight {
		sess.grade.weight = 1.0
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, tr.Bot.GradeStepOptsFmt,
		esc(sess.grade.subject),
		esc(domain.FormatGradeValue(sess.grade.value100, yc.GradingScale)),
		esc(domain.FormatWeight(sess.grade.weight)),
		esc(tr.PeriodLabel(sess.grade.period, yc.PeriodMode)),
	)
	if d.IsPeriodFrozen(sess.grade.period) {
		sb.WriteString("\n" + esc(fmt.Sprintf(tr.Bot.FrozenPeriodWarn, tr.PeriodLabel(sess.grade.period, yc.PeriodMode))))
	}
	if sess.grade.category != "" {
		fmt.Fprintf(&sb, "\n%s: <b>%s</b>", esc(tr.Grades.ColCategory), esc(tr.FormatGradeCategory(sess.grade.category)))
	}
	if sess.grade.draft {
		sb.WriteString(" • <b>[~]</b>")
	}
	if sess.grade.comment != "" {
		fmt.Fprintf(&sb, "\n💬 %s", esc(sess.grade.comment))
	}

	catBtn := func(cat string) InlineKeyboardButton {
		w := b.cfg.DefaultWeightForCategory(cat)
		if w <= 0 {
			w = 1.0
		}
		lbl := fmt.Sprintf("%s ×%s", tr.FormatGradeCategoryShort(cat), domain.FormatWeight(w))
		if sess.grade.category == cat {
			lbl = "•" + lbl + "•"
		}
		return btn(lbl, fmt.Sprintf("ga:w:%s:%d", cat, domain.WeightHundredths(w)))
	}

	backCB := "ga:start"
	if subj, ok := d.GetSubject(sess.grade.subject); ok {
		backCB = fmt.Sprintf("ga:s:%d", subj.ID)
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{catBtn(domain.GradeCatHW), catBtn(domain.GradeCatClasswork), catBtn(domain.GradeCatQuiz)},
			{catBtn(domain.GradeCatTest), catBtn(domain.GradeCatExam)},
			{
				btn(fmt.Sprintf(tr.Bot.BtnDraftFmt, yesNoWord(sess.grade.draft, tr)), "ga:draft"),
				btn(fmt.Sprintf(tr.Bot.BtnPeriodFmt, tr.PeriodShort(sess.grade.period, yc.PeriodMode)), "ga:per"),
				btn(tr.Bot.BtnComment, "ga:comm"),
			},
			{btn(tr.Bot.BtnSaveGrade, "ga:save")},
			{btn(tr.Bot.BtnBack, backCB), btn(tr.Bot.BtnHome, "nav:home")},
		},
	}
	return sb.String(), kb
}

func (b *Bot) renderGradeSaved(d *domain.Diary, sess *chatSession, gradeID int, subj string, val100 int, weight float64, targetPeriod int) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	activeYC := d.ActiveYearConfig()
	statPeriod := targetPeriod
	if statPeriod < 0 || statPeriod > activeYC.PeriodCount() {
		statPeriod = clampSessionPeriod(d, sess)
	}
	yc := d.EffectiveYearConfig(statPeriod)
	avg := float64(val100) / 100.0
	finalMark100 := val100
	for _, st := range d.SubjectStats(statPeriod, "", sess.includeDrafts, b.now()) {
		if st.Subject == subj {
			avg = st.Average
			finalMark100 = st.PeriodGrade100
			break
		}
	}

	text := fmt.Sprintf(tr.Bot.GradeSavedFmt,
		esc(domain.FormatGradeValue(val100, activeYC.GradingScale)),
		esc(domain.FormatWeight(weight)),
		esc(subj),
		esc(domain.FormatAverage(avg, yc.GradingScale)),
		esc(domain.FormatGradeValue(finalMark100, yc.GradingScale)),
	)
	moreCB := "ga:start"
	if s, ok := d.GetSubject(subj); ok {
		moreCB = fmt.Sprintf("ga:s:%d", s.ID)
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Bot.BtnUndoGrade, fmt.Sprintf("ga:undo:%d", gradeID)), btn(fmt.Sprintf(tr.Bot.BtnMoreGradeFmt, truncateRunes(subj, 14)), moreCB)},
			{btn(tr.Bot.BtnGrades, "nav:gr:0"), btn(tr.Bot.BtnHome, "nav:home")},
		},
	}
	return text, kb
}

// ── 3. Schedule, Bells & Single-Date Overrides ───────────────────────────────

func (b *Bot) renderSchedule(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
	day := max(0, min(domain.WeekdayCount-1, sess.schedDay))
	parity := domain.NormalizeWeekParity(sess.schedParity)
	lessons := d.LessonsForDay(day, parity)
	live := d.LiveLessonStatus(now)
	todayIdx := int(now.Weekday()) - 1

	var sb strings.Builder
	fmt.Fprintf(&sb, tr.Bot.SchedTitleFmt+"\n\n", esc(tr.Nav.Weekdays[day]), esc(tr.Schedule.WeekParityLabels[parity]))

	if len(lessons) == 0 {
		sb.WriteString("<i>" + esc(strings.TrimSpace(tr.Stats.NoLessons)) + "</i>\n")
	} else {
		for i, l := range lessons {
			endStr := d.LessonEndTime(l.StartTime)
			timeRange := l.StartTime
			if endStr != "" {
				timeRange = fmt.Sprintf("%s–%s", l.StartTime, endStr)
			}
			marker := ""
			if day == todayIdx && live.State == domain.LiveLessonInClass && live.CurrentLesson != nil && live.CurrentLesson.ID == l.ID {
				marker = "▶ "
			}
			room := ""
			if l.Room != "" {
				room = fmt.Sprintf(" (%s %s)", tr.Dash.RoomShort, l.Room)
			}
			pTag := ""
			if l.WeekParity != domain.WeekAll {
				pTag = fmt.Sprintf(" [%s]", tr.Schedule.WeekParityShort[l.WeekParity])
			}
			numPrefix := fmt.Sprintf("%d.", i+1)
			if bellNum := d.LessonBellNumber(l.StartTime); bellNum > 0 {
				numPrefix = fmt.Sprintf("%d.", bellNum)
			}
			fmt.Fprintf(&sb, "%s%s <code>%s</code> <b>%s</b>%s%s\n", marker, numPrefix, esc(timeRange), esc(l.Subject), esc(pTag), esc(room))
		}
	}

	if gaps := d.ScheduleGapsForDay(day, parity, domain.DefaultScheduleGapMinMinutes); len(gaps) > 0 {
		parts := make([]string, 0, len(gaps))
		for _, g := range gaps {
			parts = append(parts, fmt.Sprintf(tr.Schedule.GapItemFmt, g.StartTime, g.EndTime, tr.FormatDuration(g.Minutes)))
		}
		sb.WriteString("\n🕳 " + esc(strings.TrimSpace(fmt.Sprintf(tr.Schedule.GapsBannerFmt, strings.Join(parts, " • ")))) + "\n")
	}

	if conflicts := d.ScheduleConflicts(); len(conflicts) > 0 {
		first := conflicts[0]
		summary := fmt.Sprintf(tr.Calendar.ConflictLineFmt, tr.Nav.ShortWeekdays[first.Day], first.StartTime, first.LessonA.Subject, first.LessonB.Subject)
		sb.WriteString("\n" + esc(strings.TrimSpace(fmt.Sprintf(tr.Calendar.ConflictBannerFmt, len(conflicts), summary))) + "\n")
	}

	var rows [][]InlineKeyboardButton
	var dayRow []InlineKeyboardButton
	for i := range domain.WeekdayCount {
		lbl := tr.Nav.ShortWeekdays[i]
		if i == day {
			lbl = "•" + lbl + "•"
		}
		dayRow = append(dayRow, btn(lbl, fmt.Sprintf("nav:sc:%d:%d", i, parity)))
	}
	rows = append(rows, dayRow)

	nextParity := (parity + 1) % 3
	rows = append(rows, []InlineKeyboardButton{
		btn(fmt.Sprintf(tr.Bot.BtnWeekFmt, tr.Schedule.WeekParityShort[parity]), fmt.Sprintf("nav:sc:%d:%d", day, nextParity)),
		btn(tr.Bot.BtnAddLesson, fmt.Sprintf("la:d:%d", day)),
		btn(tr.Bot.BtnBells, "sc:bells"),
	})

	for i := 0; i < len(lessons); i += 2 {
		l1 := lessons[i]
		row := []InlineKeyboardButton{
			btn(fmt.Sprintf("%s %s", l1.StartTime, truncateRunes(l1.Subject, 14)), fmt.Sprintf("le:v:%d", l1.ID)),
		}
		if i+1 < len(lessons) {
			l2 := lessons[i+1]
			row = append(row, btn(fmt.Sprintf("%s %s", l2.StartTime, truncateRunes(l2.Subject, 14)), fmt.Sprintf("le:v:%d", l2.ID)))
		}
		rows = append(rows, row)
	}

	rows = append(rows, []InlineKeyboardButton{
		btn(tr.Bot.BtnRefresh, fmt.Sprintf("nav:sc:%d:%d", day, parity)),
		btn(tr.Bot.BtnHome, "nav:home"),
	})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) renderBells(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	bells := d.ActiveBells()
	var sb strings.Builder
	fmt.Fprintf(&sb, "🔔 <b>%s</b>\n\n", esc(tr.Bells.Modal))
	if len(bells) == 0 {
		sb.WriteString("<i>" + esc(strings.TrimSpace(tr.Bells.Empty)) + "</i>\n")
	} else {
		for _, bs := range bells {
			fmt.Fprintf(&sb, "%d. <code>%s–%s</code>\n", bs.LessonNumber, esc(bs.StartTime), esc(bs.EndTime))
		}
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Bot.BtnBack, fmt.Sprintf("nav:sc:%d:%d", sess.schedDay, sess.schedParity)), btn(tr.Bot.BtnHome, "nav:home")},
		},
	}
	return sb.String(), kb
}

func (b *Bot) renderLessonCard(d *domain.Diary, sess *chatSession, lessonID int) (string, *InlineKeyboardMarkup, bool) {
	tr := i18n.Get(d.Settings.Language)
	l, ok := d.GetLessonByID(lessonID)
	if !ok {
		return "", nil, false
	}
	room := l.Room
	if room == "" {
		room = "—"
	}
	timeRange := l.StartTime
	if endStr := d.LessonEndTime(l.StartTime); endStr != "" {
		timeRange = fmt.Sprintf("%s–%s", l.StartTime, endStr)
	}
	text := tr.Bot.LessonCardTitle + "\n\n" + fmt.Sprintf(
		tr.Bot.LessonDetailFmt,
		esc(tr.Nav.Weekdays[l.Day]),
		esc(timeRange),
		esc(l.Subject),
		esc(room),
		esc(tr.Schedule.WeekParityLabels[domain.NormalizeWeekParity(l.WeekParity)]),
	)
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Bot.BtnCycleParity, fmt.Sprintf("le:par:%d", l.ID)), btn(tr.Bot.BtnChangeTime, fmt.Sprintf("le:tm:%d", l.ID))},
			{btn(tr.Bot.BtnChangeSubject, fmt.Sprintf("le:sb:%d", l.ID)), btn(tr.Bot.BtnChangeRoom, fmt.Sprintf("le:rm:%d", l.ID))},
			{btn(tr.Bot.BtnOverrideToday, fmt.Sprintf("le:ov:%d", l.ID)), btn(tr.Bot.BtnDelete, fmt.Sprintf("le:del:%d", l.ID))},
			{btn(tr.Bot.BtnBack, fmt.Sprintf("nav:sc:%d:%d", l.Day, sess.schedParity)), btn(tr.Bot.BtnHome, "nav:home")},
		},
	}
	return text, kb, true
}

func (b *Bot) renderLessonDeleteConfirm(d *domain.Diary, lessonID int) (string, *InlineKeyboardMarkup, bool) {
	tr := i18n.Get(d.Settings.Language)
	l, ok := d.GetLessonByID(lessonID)
	if !ok {
		return "", nil, false
	}
	text := fmt.Sprintf(tr.Bot.ConfirmDeleteLessonFmt, esc(l.Subject), esc(tr.Nav.ShortWeekdays[l.Day]), esc(l.StartTime))
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Bot.BtnConfirmDelete, fmt.Sprintf("le:delok:%d", l.ID)), btn(tr.Bot.BtnCancel, fmt.Sprintf("le:v:%d", l.ID))},
		},
	}
	return text, kb, true
}

func (b *Bot) renderLessonTimePicker(d *domain.Diary, sess *chatSession, editID int) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	var rows [][]InlineKeyboardButton
	bells := d.ActiveBells()
	for i := 0; i < len(bells); i += 2 {
		b1 := bells[i]
		cb1 := fmt.Sprintf("la:t:%d", b1.LessonNumber)
		if editID > 0 {
			cb1 = fmt.Sprintf("le:ts:%d:%d", editID, b1.LessonNumber)
		}
		row := []InlineKeyboardButton{btn(fmt.Sprintf("#%d %s–%s", b1.LessonNumber, b1.StartTime, b1.EndTime), cb1)}
		if i+1 < len(bells) {
			b2 := bells[i+1]
			cb2 := fmt.Sprintf("la:t:%d", b2.LessonNumber)
			if editID > 0 {
				cb2 = fmt.Sprintf("le:ts:%d:%d", editID, b2.LessonNumber)
			}
			row = append(row, btn(fmt.Sprintf("#%d %s–%s", b2.LessonNumber, b2.StartTime, b2.EndTime), cb2))
		}
		rows = append(rows, row)
	}
	manualCB := "la:t:custom"
	backCB := fmt.Sprintf("nav:sc:%d:%d", sess.lesson.day, sess.schedParity)
	if editID > 0 {
		manualCB = fmt.Sprintf("le:tc:%d", editID)
		backCB = fmt.Sprintf("le:v:%d", editID)
	}
	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnManualTime, manualCB), btn(tr.Bot.BtnBack, backCB)})
	return tr.Bot.AddLessonStepTime, &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) renderLessonSubjPicker(d *domain.Diary, sess *chatSession, editID, page int) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	subjects := d.SubjectsForActiveYear()
	if editID > 0 {
		kb := buildSubjectPickerKeyboard(subjects, page, fmt.Sprintf("le:ss:%d", editID), fmt.Sprintf("le:sp:%d", editID), fmt.Sprintf("le:sn:%d", editID), fmt.Sprintf("le:v:%d", editID), tr)
		return tr.Bot.AddLessonStepSubj, kb
	}
	kb := buildSubjectPickerKeyboard(subjects, page, "la:s", "la:sp", "la:s:new", fmt.Sprintf("nav:sc:%d:%d", sess.lesson.day, sess.schedParity), tr)
	return tr.Bot.AddLessonStepSubj, kb
}

func (b *Bot) renderLessonRoomStep(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Bot.BtnSkipRoom, "la:r:skip"), btn(tr.Bot.BtnCancel, fmt.Sprintf("nav:sc:%d:%d", sess.lesson.day, sess.schedParity))},
		},
	}
	return tr.Bot.AddLessonStepRoom + "\n" + esc(tr.Bot.AskRoom), kb
}
