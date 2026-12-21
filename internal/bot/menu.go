package bot

import (
	"fmt"
	"html"
	"strings"
	"time"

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

// buildSubjectPickerKeyboard uses stable Subject.ID values in callback_data (Bug #18 fix).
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

	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Bot.BtnAddGrade, "ga:start"), btn(tr.Bot.BtnGrades, "nav:gr:0")},
			{btn(fmt.Sprintf(tr.Bot.BtnHWFmt, dash.ActiveHW), "nav:hw:0"), btn(tr.Bot.BtnSchedule, fmt.Sprintf("nav:sc:%d:%d", sess.schedDay, sess.schedParity))},
			{btn(tr.Bot.BtnStats, fmt.Sprintf("nav:st:%d", period)), btn(tr.Bot.BtnExams, "nav:ex:0")},
			{btn(tr.Bot.BtnCalc, "nav:calc"), btn(tr.Bot.BtnFocus, "nav:fo"), btn(tr.Bot.BtnReview, "nav:rv")},
			{btn(tr.Bot.BtnRemAtt, "nav:ra"), btn(tr.Bot.BtnNow, "nav:now")},
			{btn(tr.Bot.BtnSettings, "nav:cfg"), btn(tr.Bot.BtnRefresh, "nav:home")},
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

	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(tr.Bot.OpenMenuBtn, "nav:home")},
		},
	}
	return sb.String(), kb
}

// ── 2. Grades & Grade Wizard (ID-based & Scale/Frozen Validated) ─────────────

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
	todayIdx := int(now.In(time.Local).Weekday()) - 1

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

// ── 6. Stats & Subject Card (ID-based) ───────────────────────────────────────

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

	// ID-based subject buttons (2 per row).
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

// ── 7. Interactive What-If Calculator, Pomodoro Focus & SM-2 Review ──────────

func (b *Bot) renderCalcSubjPicker(d *domain.Diary, page int) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	kb := buildSubjectPickerKeyboard(d.SubjectsForActiveYear(), page, "calc:s", "calc:sp", "", "nav:home", tr)
	return "🧮 <b>" + esc(tr.Bot.BtnCalc) + "</b>\n" + esc(tr.Bot.AskSubjectName), kb
}

func (b *Bot) renderCalc(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	tr := i18n.Get(d.Settings.Language)
	subjMeta, ok := d.GetSubjectByID(sess.calc.subjectID)
	if !ok {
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
	case ts != nil && ts.Running && !ts.Deadline.IsZero():
		rem := max(0, ts.Deadline.Sub(now))
		clock := fmt.Sprintf("%02d:%02d", int(rem.Minutes()), int(rem.Seconds())%60)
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
		rows = append(rows, []InlineKeyboardButton{
			btn(tr.Bot.BtnFocusStart, "fo:start"),
			btn(tr.Bot.BtnRefresh, "nav:fo"),
		})
	}

	rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnHome, "nav:home")})
	return sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) renderReview(d *domain.Diary, sess *chatSession) (string, *InlineKeyboardMarkup) {
	now := b.now()
	tr := i18n.Get(d.Settings.Language)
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

	text := fmt.Sprintf(tr.Bot.ReviewTitleFmt, len(due), esc(card.Subject), esc(card.Prompt))
	var rows [][]InlineKeyboardButton
	if !sess.review.revealed {
		rows = append(rows, []InlineKeyboardButton{btn(tr.Bot.BtnReveal, fmt.Sprintf("rv:rev:%d", card.ID))})
	} else {
		ans := card.Answer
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

// ── 8. Remarks & Attendance (ID-based) ───────────────────────────────────────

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
	remState := tr.Bot.RemindersOff
	if b.remindersEnabled() && !b.isMuted(b.now()) {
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
