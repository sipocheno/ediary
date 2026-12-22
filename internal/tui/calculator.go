package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

type calcOverlay struct {
	cursor      int
	subject     string
	filtered    bool
	scenarios   bool
	remaining   int
	weightIdx   int
	categoryIdx int
	simGrades   []domain.SimulatedGrade
}

func (m *Model) openCalculatorForSubject(subject string, scenariosMode bool) tea.Cmd {
	now := m.now()
	filtered := false
	var stats []domain.SubjectStat

	if m.filters.onlyRiskStats {
		risk := m.visibleSubjectStats(now)
		if len(risk) > 0 {
			if subject == "" {
				filtered = true
				stats = risk
			} else {
				for _, s := range risk {
					if s.Subject == subject {
						filtered = true
						stats = risk
						break
					}
				}
			}
		}
	}
	if !filtered {
		stats = m.cachedSubjectStats(now)
	}
	if len(stats) == 0 {
		m.setStatus(m.tr.Calc.StatusNoData, true)
		return nil
	}

	cur := 0
	if subject != "" {
		for i, s := range stats {
			if s.Subject == subject {
				cur = i
				break
			}
		}
	}

	ov := &calcOverlay{
		cursor:    cur,
		subject:   stats[cur].Subject,
		filtered:  filtered,
		scenarios: scenariosMode,
		remaining: 4,
	}
	ov.resetWeightIdx(m)
	ov.resetCategoryFor(stats[cur])
	m.openOverlay(ov)
	return nil
}

func (o *calcOverlay) resetWeightIdx(m *Model) {
	presets := m.diary.Settings.WeightPresets()
	o.weightIdx = 0
	for i, w := range presets {
		if w == 1.0 {
			o.weightIdx = i
			return
		}
	}
}

func (o *calcOverlay) categoryOptions(base domain.SubjectStat) []string {
	if domain.NormalizeSyllabusMode(base.SyllabusMode) == domain.SyllabusModeCategories && len(base.CategoryWeights) > 0 {
		opts := make([]string, 0, len(base.CategoryWeights)+1)
		for _, cat := range domain.AllGradeCategories {
			if cw, ok := base.CategoryWeights[cat]; ok && cw > 0 {
				opts = append(opts, cat)
			}
		}
		opts = append(opts, domain.GradeCatNone)
		return opts
	}
	opts := make([]string, 0, len(domain.AllGradeCategories)+1)
	opts = append(opts, domain.GradeCatNone)
	opts = append(opts, domain.AllGradeCategories...)
	return opts
}

func (o *calcOverlay) resetCategoryFor(base domain.SubjectStat) {
	o.categoryIdx = 0
	_ = base
}

func (o *calcOverlay) currentCategory(base domain.SubjectStat) string {
	opts := o.categoryOptions(base)
	if len(opts) == 0 {
		return domain.GradeCatNone
	}
	return opts[o.categoryIdx%len(opts)]
}

func (o *calcOverlay) currentWeight(m Model) float64 {
	presets := m.diary.Settings.WeightPresets()
	if len(presets) == 0 {
		return 1.0
	}
	return presets[o.weightIdx%len(presets)]
}

func (o *calcOverlay) subjectStats(m Model, now time.Time) []domain.SubjectStat {
	if o.filtered && m.filters.onlyRiskStats {
		if filtered := m.visibleSubjectStats(now); len(filtered) > 0 {
			return filtered
		}
	}
	return m.cachedSubjectStats(now)
}

func (o *calcOverlay) reconcileSubject(stats []domain.SubjectStat) int {
	if len(stats) == 0 {
		o.cursor = 0
		o.subject = ""
		o.simGrades = nil
		o.categoryIdx = 0
		return -1
	}
	if o.subject != "" {
		for i, s := range stats {
			if s.Subject == o.subject {
				o.cursor = i
				return i
			}
		}
		o.simGrades = nil
		o.categoryIdx = 0
	}
	o.cursor = max(0, min(len(stats)-1, o.cursor))
	o.subject = stats[o.cursor].Subject
	return o.cursor
}

type calcHeaderLayout struct {
	rendered   string
	whatIfX0   int
	whatIfX1   int
	scenX0     int
	scenX1     int
	headerRowY int
}

func (o *calcOverlay) buildHeaderLayout(m Model, base domain.SubjectStat, idx, total, boxW int) calcHeaderLayout {
	title := fmt.Sprintf(m.tr.Calc.TitleFmt, strings.ToUpper(base.Subject), idx+1, total)
	modeWhatIf := m.theme.TabInactive.Render(m.tr.Calc.ModeWhatIf)
	modeScen := m.theme.TabInactive.Render(m.tr.Calc.ModeScenarios)
	if o.scenarios {
		modeScen = m.theme.TabActive.Render(m.tr.Calc.ModeScenarios)
	} else {
		modeWhatIf = m.theme.TabActive.Render(m.tr.Calc.ModeWhatIf)
	}

	reserve := 30
	if base.Frozen {
		reserve += lipgloss.Width(m.tr.Periods.FrozenBadge) + 4
	}
	titlePart := m.theme.SectionTitle.Render(truncate(title, max(14, boxW-reserve)))

	parts := []string{titlePart, "  ", modeWhatIf, " ", modeScen}
	if base.Frozen {
		parts = append(parts, " ", m.theme.StatusOK.Padding(0, 1).Render(m.tr.Periods.FrozenBadge))
	}

	x := layoutLeftPad + 3 + lipgloss.Width(titlePart) + 2
	whatIfW := lipgloss.Width(modeWhatIf)
	scenW := lipgloss.Width(modeScen)

	return calcHeaderLayout{
		rendered:   lipgloss.JoinHorizontal(lipgloss.Center, parts...),
		whatIfX0:   x,
		whatIfX1:   x + whatIfW,
		scenX0:     x + whatIfW + 1,
		scenX1:     x + whatIfW + 1 + scenW,
		headerRowY: m.contentStartY() + 2,
	}
}

func (o *calcOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	now := m.now()
	stats := o.subjectStats(*m, now)
	idx := o.reconcileSubject(stats)
	if idx < 0 {
		m.closeOverlay()
		return nil
	}
	base := stats[idx]
	yc := m.diary.EffectiveYearConfig(m.periodFilter)
	spec := yc.ScaleSpec()

	switch msg.String() {
	case "esc", "q", "c":
		m.closeOverlay()

	case "tab":
		o.scenarios = !o.scenarios

	case "left", "h", "up":
		o.cursor = (o.cursor + len(stats) - 1) % len(stats)
		o.subject = stats[o.cursor].Subject
		o.simGrades = nil
		o.resetCategoryFor(stats[o.cursor])

	case "right", "l", "down":
		o.cursor = (o.cursor + 1) % len(stats)
		o.subject = stats[o.cursor].Subject
		o.simGrades = nil
		o.resetCategoryFor(stats[o.cursor])

	case "w":
		if presets := m.diary.Settings.WeightPresets(); len(presets) > 0 {
			o.weightIdx = (o.weightIdx + 1) % len(presets)
		}

	case "W":
		m.cycleWeightProfile()
		o.resetWeightIdx(m)

	case "k":
		if !o.scenarios {
			opts := o.categoryOptions(base)
			if len(opts) > 0 {
				o.categoryIdx = (o.categoryIdx + 1) % len(opts)
			}
		}

	case "+", "=":
		if o.scenarios && o.remaining < 20 {
			o.remaining++
		}

	case "-", "_":
		if o.scenarios && o.remaining > 1 {
			o.remaining--
		}

	case "1":
		if !o.scenarios {
			o.simGrades = append(o.simGrades, domain.SimulatedGrade{
				Value100: spec.QuickMarks100[0],
				Weight:   o.currentWeight(*m),
				Category: o.currentCategory(base),
			})
		}
	case "2":
		if !o.scenarios {
			o.simGrades = append(o.simGrades, domain.SimulatedGrade{
				Value100: spec.QuickMarks100[1],
				Weight:   o.currentWeight(*m),
				Category: o.currentCategory(base),
			})
		}
	case "3":
		if !o.scenarios {
			o.simGrades = append(o.simGrades, domain.SimulatedGrade{
				Value100: spec.QuickMarks100[2],
				Weight:   o.currentWeight(*m),
				Category: o.currentCategory(base),
			})
		}
	case "4":
		if !o.scenarios {
			o.simGrades = append(o.simGrades, domain.SimulatedGrade{
				Value100: spec.QuickMarks100[3],
				Weight:   o.currentWeight(*m),
				Category: o.currentCategory(base),
			})
		}

	case "backspace", "u":
		if !o.scenarios && len(o.simGrades) > 0 {
			o.simGrades = o.simGrades[:len(o.simGrades)-1]
		}

	case "x":
		if !o.scenarios {
			o.simGrades = nil
		}

	case "A":
		if o.scenarios {
			return nil
		}
		activeYC := m.diary.ActiveYearConfig()
		if base.Frozen {
			pLabel := m.tr.PeriodLabel(m.periodFilter, activeYC.PeriodMode)
			m.setStatus(fmt.Sprintf(m.tr.Calc.StatusFrozenApply, pLabel), true)
			return nil
		}
		if len(o.simGrades) == 0 {
			m.setStatus(m.tr.Calc.StatusEmpty, true)
			return nil
		}
		p := m.periodFilter
		if p == 0 {
			p = m.diary.PeriodForDate(m.diary.ActiveYear(), now)
		}
		if m.diary.IsPeriodFrozen(p) {
			pLabel := m.tr.PeriodLabel(p, activeYC.PeriodMode)
			m.setStatus(fmt.Sprintf(m.tr.Calc.StatusFrozenApply, pLabel), true)
			return nil
		}

		subj := base.Subject
		count := len(o.simGrades)
		simCopy := append([]domain.SimulatedGrade(nil), o.simGrades...)
		var frozenErrLabel string
		applied := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
			if d.IsPeriodFrozen(p) {
				frozenErrLabel = m.tr.PeriodLabel(p, d.ActiveYearConfig().PeriodMode)
				return "", errNoOpMutation
			}
			for _, sg := range simCopy {
				d.AddGrade(domain.GradeInput{
					Subject:  subj,
					Value100: sg.Value100,
					Weight:   sg.Weight,
					Period:   p,
					Category: sg.Category,
					Date:     now,
				}, now)
			}
			return fmt.Sprintf(m.tr.Calc.StatusApplied, count, subj), nil
		})
		if !applied {
			if frozenErrLabel != "" {
				m.setStatus(fmt.Sprintf(m.tr.Calc.StatusFrozenApply, frozenErrLabel), true)
			}
			return nil
		}
		o.simGrades = nil

		if o.filtered && len(m.visibleSubjectStats(now)) == 0 {
			o.filtered = false
		}
		updatedStats := o.subjectStats(*m, now)
		if len(updatedStats) == 0 {
			m.closeOverlay()
			return nil
		}
		found := false
		for i, s := range updatedStats {
			if s.Subject == subj {
				o.cursor = i
				o.subject = subj
				found = true
				break
			}
		}
		if !found && o.filtered {
			o.filtered = false
			for i, s := range m.cachedSubjectStats(now) {
				if s.Subject == subj {
					o.cursor = i
					o.subject = subj
					break
				}
			}
		}
	}
	return nil
}

func (o *calcOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *calcOverlay) SyncTheme(*Model)                  {}

func (o *calcOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	stats := o.subjectStats(*m, m.now())
	idx := o.reconcileSubject(stats)
	if idx < 0 {
		return nil
	}
	hdr := o.buildHeaderLayout(*m, stats[idx], idx, len(stats), m.boxWidth(92))
	if msg.Y == hdr.headerRowY {
		if msg.X >= hdr.whatIfX0 && msg.X < hdr.whatIfX1 {
			o.scenarios = false
		} else if msg.X >= hdr.scenX0 && msg.X < hdr.scenX1 {
			o.scenarios = true
		}
	}
	return nil
}

func (o *calcOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	stats := o.subjectStats(*m, m.now())
	if o.reconcileSubject(stats) < 0 {
		return nil
	}
	switch msg.Button {
	case tea.MouseWheelUp:
		o.cursor = (o.cursor + len(stats) - 1) % len(stats)
		o.subject = stats[o.cursor].Subject
		o.simGrades = nil
		o.resetCategoryFor(stats[o.cursor])
	case tea.MouseWheelDown:
		o.cursor = (o.cursor + 1) % len(stats)
		o.subject = stats[o.cursor].Subject
		o.simGrades = nil
		o.resetCategoryFor(stats[o.cursor])
	}
	return nil
}

func (o *calcOverlay) Footer(m Model) string {
	if o.scenarios {
		return m.tr.Footers.CalcScenarios
	}
	return m.tr.Footers.Calc
}

func (o *calcOverlay) View(m Model) string {
	now := m.now()
	stats := o.subjectStats(m, now)
	if len(stats) == 0 {
		return ""
	}
	idx := max(0, min(len(stats)-1, o.cursor))
	if o.subject != "" {
		for i, s := range stats {
			if s.Subject == o.subject {
				idx = i
				break
			}
		}
	}
	base := stats[idx]
	yc := m.diary.EffectiveYearConfig(m.periodFilter)
	scale := yc.GradingScale
	spec := yc.ScaleSpec()
	sim := domain.SimulateSubject(base, o.simGrades, yc)
	w := o.currentWeight(m)
	w100 := domain.WeightHundredths(w)
	wStr := domain.FormatWeight(w)

	boxW := m.boxWidth(92)
	hdr := o.buildHeaderLayout(m, base, idx, len(stats), boxW)

	var b strings.Builder
	fmt.Fprintf(&b, m.tr.Calc.ActualFmt,
		m.theme.TierStyle(base.Tier).Render(fmt.Sprintf("%s → «%s»", domain.FormatAverage(base.Average, scale), domain.FormatGradeValue(base.PeriodGrade100, scale))),
		float64(base.TotalWeight)/100.0, base.Count,
		m.theme.TierStyle(base.Tier).Render(Sparkline(base.Trend100, scale)),
	)

	if sim.UncategorizedCount > 0 {
		b.WriteString(m.theme.Soon.Render(fmt.Sprintf(m.tr.Calc.UncatWarnFmt, sim.UncategorizedCount)))
	}

	tiers := yc.TierSpecs()

	if o.scenarios {
		fmt.Fprintf(&b, m.tr.Calc.ScenHeaderFmt,
			m.theme.PeriodBadge.Render(strconv.Itoa(o.remaining)),
			wStr,
		)
		for _, sp := range tiers {
			rep := domain.SolvePeriodScenarios(base.WeightedSum, base.TotalWeight, sp.Tier, yc, o.remaining, w)
			b.WriteString(m.theme.TierStyle(sp.Tier).Render(fmt.Sprintf(m.tr.Calc.GoalFmt, domain.FormatGradeValue(sp.TargetMark100, scale), sp.Threshold)))

			switch {
			case !rep.Reachable:
				b.WriteString(m.theme.StatusErr.Render(fmt.Sprintf(m.tr.Calc.ScenUnreachFmt, rep.RemainingLessons, domain.FormatAverage(rep.MaxPossibleAvg, scale))))
			case len(rep.Scenarios) == 0:
				b.WriteString(m.theme.Muted.Render(m.tr.Calc.ScenNoMixes))
				b.WriteByte('\n')
			default:
				limit := min(3, len(rep.Scenarios))
				combos := make([]string, 0, limit)
				for i := range limit {
					sc := rep.Scenarios[i]
					combos = append(combos, fmt.Sprintf("%s (→ %s)", formatScenarioMix(sc, scale), domain.FormatAverage(sc.FinalAvg, scale)))
				}
				joined := fmt.Sprintf(m.tr.Calc.ScenMinAvgFmt, domain.FormatAverage(rep.MinRequiredAvg, scale)) + strings.Join(combos, m.tr.Calc.OrWord)
				if rep.AlreadyReached {
					b.WriteString(m.theme.StatusOK.Render(fmt.Sprintf(m.tr.Calc.ScenAlreadyNote, joined)))
				} else {
					b.WriteString(m.theme.RowNormal.Render(joined))
					b.WriteByte('\n')
				}
			}
		}

		b.WriteByte('\n')
		b.WriteString(m.theme.Muted.Render("  " + m.tr.Calc.TabHint))
		return m.renderOverlayFrame(boxW, hdr.rendered, b.String())
	}

	quickHint := fmt.Sprintf(
		m.tr.Calc.SimHintFmt,
		domain.FormatGradeValue(spec.QuickMarks100[0], scale),
		domain.FormatGradeValue(spec.QuickMarks100[1], scale),
		domain.FormatGradeValue(spec.QuickMarks100[2], scale),
		domain.FormatGradeValue(spec.QuickMarks100[3], scale),
	)

	b.WriteString(m.tr.Calc.SimLabel)
	if len(o.simGrades) == 0 {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Calc.SimEmpty, quickHint)))
		b.WriteByte('\n')
	} else {
		chips := make([]string, len(o.simGrades))
		for i, sg := range o.simGrades {
			lbl := domain.FormatGradeValue(sg.Value100, scale)
			if domain.NormalizeWeight(sg.Weight) != 1.0 {
				lbl = fmt.Sprintf("%s×%s", lbl, domain.FormatWeight(sg.Weight))
			}
			if sg.Category != "" {
				if short := m.tr.FormatGradeCategoryShort(sg.Category); short != "" {
					lbl += "[" + short + "]"
				}
			}
			chips[i] = m.theme.SimBadge.Render(lbl)
		}
		b.WriteString(strings.Join(chips, " "))
		b.WriteByte('\n')

		delta := sim.Average - base.Average
		sign := "+"
		if delta < 0 {
			sign = ""
		}
		fmt.Fprintf(&b, m.tr.Calc.ForecastFmt,
			m.theme.TierStyle(sim.Tier).Render(fmt.Sprintf("%s → «%s»", domain.FormatAverage(sim.Average, scale), domain.FormatGradeValue(sim.PeriodGrade100, scale))),
			sign, delta,
			m.theme.TierStyle(sim.Tier).Render(Sparkline(sim.Trend100, scale)),
		)
	}

	fmt.Fprintf(&b, m.tr.Calc.WeightFmt, m.theme.PeriodBadge.Render("×"+wStr))
	curCat := o.currentCategory(base)
	if domain.NormalizeSyllabusMode(base.SyllabusMode) == domain.SyllabusModeCategories || curCat != domain.GradeCatNone {
		catLbl := m.tr.FormatGradeCategory(curCat)
		fmt.Fprintf(&b, m.tr.Calc.CatFmt, m.theme.FilterBadge.Render(catLbl))
	}
	b.WriteByte('\n')

	for _, sp := range tiers {
		thr100 := yc.ThresholdHundredths(sp.Tier)
		b.WriteString(m.theme.TierStyle(sp.Tier).Render(fmt.Sprintf(m.tr.Calc.GoalFmt, domain.FormatGradeValue(sp.TargetMark100, scale), sp.Threshold)))

		if sim.WeightedSum >= int64(thr100)*sim.TotalWeight {
			margin := domain.SafetyMarginFor(sim.WeightedSum, sim.TotalWeight, thr100, sp.MarginMark100, w100)
			marginLbl := domain.FormatGradeValue(sp.MarginMark100, scale)
			b.WriteString(m.theme.StatusOK.Render(m.tr.Calc.Reached))
			switch {
			case margin == 0:
				b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Calc.MarginZero, marginLbl, wStr)))
			case margin > 0:
				b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Calc.MarginAllow, margin, marginLbl, wStr)))
			}
			b.WriteByte('\n')
			continue
		}

		parts := make([]string, 0, len(sp.Options100))
		for _, g100 := range sp.Options100 {
			n := domain.GradesNeededFor(sim.WeightedSum, sim.TotalWeight, thr100, g100, w100)
			if n > 0 {
				parts = append(parts, fmt.Sprintf(m.tr.Calc.NeedItemFmt, n, domain.FormatGradeValue(g100, scale)))
			}
		}
		if len(parts) == 0 {
			b.WriteString(m.theme.StatusErr.Render(m.tr.Calc.Unreachable))
			b.WriteByte('\n')
		} else {
			fmt.Fprintf(&b, m.tr.Calc.NeedFmt, strings.Join(parts, m.tr.Calc.OrWord), wStr)
		}
	}

	return m.renderOverlayFrame(boxW, hdr.rendered, b.String())
}
