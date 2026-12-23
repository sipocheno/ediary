package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/storage"
)

// ── 1. First-Launch Onboarding Wizard ────────────────────────────────────────

// OnboardingModel runs a 3-step interactive setup when launching on a non-existent diary file.
type OnboardingModel struct {
	targetPath   string
	step         int // 0 = Demo vs Clean, 1 = Configure settings, 2 = Owner & Confirm
	modeCursor   int // 0 = Demo, 1 = Clean
	cfgCursor    int // 0 = PeriodMode, 1 = GradingScale, 2 = WeightProfile, 3 = Language
	cfg          domain.Settings
	yearCfg      domain.YearConfig
	ownerInput   textinput.Model
	tr           i18n.Catalog
	themeReg     *ThemeRegistry
	theme        Theme
	terminalDark bool
	nowFn        func() time.Time
	width        int
	height       int

	resultDiary *domain.Diary
	completed   bool
	canceled    bool
}

// NewOnboardingModel initializes the 3-step onboarding wizard with defaults from appCfg.
func NewOnboardingModel(targetPath, initialLang string, reg *ThemeRegistry, appCfg config.Config) OnboardingModel {
	return NewOnboardingModelWithNow(targetPath, initialLang, reg, appCfg, time.Now)
}

// NewOnboardingModelWithNow initializes OnboardingModel using an injectable clock (Bug #31 fix).
func NewOnboardingModelWithNow(targetPath, initialLang string, reg *ThemeRegistry, appCfg config.Config, nowFn func() time.Time) OnboardingModel {
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()
	cfg := domain.DefaultSettings(now)
	cfg.Language = i18n.NormalizeLang(initialLang)
	if appCfg.FocusGoalDailyMin >= 0 && appCfg.FocusGoalDailyMin <= 1440 {
		cfg.FocusDailyGoalMin = appCfg.FocusGoalDailyMin
	}
	if appCfg.FocusGoalWeeklyMin >= 0 && appCfg.FocusGoalWeeklyMin <= 10080 {
		cfg.FocusWeeklyGoalMin = appCfg.FocusGoalWeeklyMin
	}
	if len(appCfg.RestWeekdays) > 0 {
		cfg.RestWeekdays = slices.Clone(appCfg.RestWeekdays)
	}
	cfg.Normalize(now)
	yc := domain.DefaultYearConfig(cfg.OperationalYear)
	tr := i18n.Get(cfg.Language)
	const defaultDark = true

	ownerIn := newTextInput(tr.Forms.PhOwner, 40, 40, defaultDark)
	if cfg.Language == i18n.LangRU {
		ownerIn.SetValue("Ученик")
	} else {
		ownerIn.SetValue("Student")
	}

	return OnboardingModel{
		targetPath:   targetPath,
		step:         0,
		cfg:          cfg,
		yearCfg:      yc,
		ownerInput:   ownerIn,
		tr:           tr,
		themeReg:     reg,
		theme:        NewTheme("auto", defaultDark, reg),
		terminalDark: defaultDark,
		nowFn:        nowFn,
		width:        96,
		height:       30,
	}
}

func (m OnboardingModel) now() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

func (m OnboardingModel) Result() (*domain.Diary, bool) {
	return m.resultDiary, m.completed && !m.canceled
}

func (m OnboardingModel) Init() tea.Cmd {
	return tea.RequestBackgroundColor
}

func (m *OnboardingModel) syncLang() {
	prevDefault := "Student"
	if m.tr.LangCode == i18n.LangRU {
		prevDefault = "Ученик"
	}
	m.tr = i18n.Get(m.cfg.Language)
	m.ownerInput.Placeholder = m.tr.Forms.PhOwner
	if cur := strings.TrimSpace(m.ownerInput.Value()); cur == "" || cur == prevDefault {
		if m.cfg.Language == i18n.LangRU {
			m.ownerInput.SetValue("Ученик")
		} else {
			m.ownerInput.SetValue("Student")
		}
	}
}

func (m OnboardingModel) boxInnerWidth() (boxW, innerW int) {
	boxW = min(84, max(36, m.width-6))
	return boxW, max(24, boxW-6)
}

func (m OnboardingModel) step0OptionStartY() int {
	_, innerW := m.boxInnerWidth()
	titleH := lipgloss.Height(m.theme.AppTitle.Render(truncate(fmt.Sprintf(m.tr.Startup.WizTitle, Version), max(12, innerW-4))))
	promptH := lipgloss.Height(m.theme.RowNormal.Render(truncate(fmt.Sprintf(m.tr.Startup.WizStep1Prompt, m.targetPath), innerW)))
	return 3 + titleH + 1 + promptH + 1
}

func (m OnboardingModel) step1RowStartY() int {
	_, innerW := m.boxInnerWidth()
	titleH := lipgloss.Height(m.theme.AppTitle.Render(truncate(fmt.Sprintf(m.tr.Startup.WizTitle, Version), max(12, innerW-4))))
	subH := lipgloss.Height(m.theme.SectionTitle.Render(truncate(m.tr.Startup.WizStep2Title, innerW)))
	return 3 + titleH + 1 + subH + 1
}

func (m OnboardingModel) finishDemo() (OnboardingModel, tea.Cmd) {
	d := domain.NewDemoDiary(m.cfg.Language, m.now())
	d.Settings.FocusDailyGoalMin = m.cfg.FocusDailyGoalMin
	d.Settings.FocusWeeklyGoalMin = m.cfg.FocusWeeklyGoalMin
	d.Settings.RestWeekdays = slices.Clone(m.cfg.RestWeekdays)
	m.resultDiary = d
	m.completed = true
	return m, tea.Quit
}

func (m OnboardingModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		boxW := min(84, max(36, m.width-6))
		m.ownerInput.SetWidth(min(40, max(16, boxW-10)))
		return m, nil

	case tea.BackgroundColorMsg:
		m.terminalDark = msg.IsDark()
		m.theme = NewTheme("auto", m.terminalDark, m.themeReg)
		m.ownerInput.SetStyles(textinput.DefaultStyles(m.theme.IsDark))
		return m, nil

	case tea.MouseWheelMsg:
		switch m.step {
		case 0:
			if msg.Button == tea.MouseWheelUp || msg.Button == tea.MouseWheelDown {
				m.modeCursor = (m.modeCursor + 1) % 2
			}
		case 1:
			switch msg.Button {
			case tea.MouseWheelUp:
				m.cfgCursor = (m.cfgCursor + 3) % 4
			case tea.MouseWheelDown:
				m.cfgCursor = (m.cfgCursor + 1) % 4
			}
		}
		return m, nil

	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft && msg.Button != tea.MouseRight {
			return m, nil
		}
		switch m.step {
		case 0:
			baseY := m.step0OptionStartY()
			if msg.Y >= baseY && msg.Y < baseY+2 {
				if m.modeCursor == 0 {
					return m.finishDemo()
				}
				m.modeCursor = 0
			} else if msg.Y >= baseY+3 && msg.Y < baseY+5 {
				if m.modeCursor == 1 {
					m.step = 1
				} else {
					m.modeCursor = 1
				}
			}
		case 1:
			baseY := m.step1RowStartY()
			rel := msg.Y - baseY
			if rel >= 0 && rel < 4 {
				alreadySel := m.cfgCursor == rel
				m.cfgCursor = rel
				if alreadySel || msg.Button == tea.MouseRight {
					m.cycleWizardOption(1)
				}
			}
		}
		return m, nil

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			m.canceled = true
			return m, tea.Quit
		}

		switch m.step {
		case 0:
			switch msg.String() {
			case "up", "k", "down", "j", "tab":
				m.modeCursor = (m.modeCursor + 1) % 2
			case "1":
				m.modeCursor = 0
			case "2":
				m.modeCursor = 1
			case "L", "l":
				m.cfg.Language = i18n.NextLang(m.cfg.Language)
				m.syncLang()
			case "esc":
				return m.finishDemo()
			case "enter":
				if m.modeCursor == 0 {
					return m.finishDemo()
				}
				m.step = 1
			}
			return m, nil

		case 1:
			switch msg.String() {
			case "esc":
				m.step = 0
			case "up", "k":
				m.cfgCursor = (m.cfgCursor + 3) % 4
			case "down", "j", "tab":
				m.cfgCursor = (m.cfgCursor + 1) % 4
			case "left", "h":
				m.cycleWizardOption(-1)
			case "right", "l", "space", " ":
				m.cycleWizardOption(1)
			case "enter":
				m.step = 2
				cmd := m.ownerInput.Focus()
				m.ownerInput.CursorEnd()
				return m, cmd
			}
			return m, nil

		case 2:
			switch msg.String() {
			case "esc":
				m.ownerInput.Blur()
				m.step = 1
				return m, nil
			case "enter":
				m.resultDiary = domain.NewEmptyDiary(m.ownerInput.Value(), m.cfg, m.yearCfg, m.now())
				m.completed = true
				return m, tea.Quit
			}
			var cmd tea.Cmd
			m.ownerInput, cmd = m.ownerInput.Update(msg)
			return m, cmd
		}
	}

	if m.step == 2 {
		var cmd tea.Cmd
		m.ownerInput, cmd = m.ownerInput.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *OnboardingModel) cycleWizardOption(dir int) {
	switch m.cfgCursor {
	case 0:
		if dir < 0 {
			m.yearCfg.PeriodMode = domain.PrevPeriodMode(m.yearCfg.PeriodMode)
		} else {
			m.yearCfg.PeriodMode = domain.NextPeriodMode(m.yearCfg.PeriodMode)
		}
	case 1:
		if dir < 0 {
			m.yearCfg.ApplyGradingScale(domain.PrevGradingScale(m.yearCfg.GradingScale))
		} else {
			m.yearCfg.ApplyGradingScale(domain.NextGradingScale(m.yearCfg.GradingScale))
		}
	case 2:
		if dir < 0 {
			m.cfg.WeightProfile = domain.PrevWeightProfile(m.cfg.WeightProfile)
		} else {
			m.cfg.WeightProfile = domain.NextWeightProfile(m.cfg.WeightProfile)
		}
	case 3:
		m.cfg.Language = i18n.NextLang(m.cfg.Language)
		m.syncLang()
	}
}

func (m OnboardingModel) View() tea.View {
	boxW, innerW := m.boxInnerWidth()

	var b strings.Builder
	b.WriteString(m.theme.AppTitle.Render(truncate(fmt.Sprintf(m.tr.Startup.WizTitle, Version), max(12, innerW-4))))
	b.WriteString("\n\n")

	var footer string
	switch m.step {
	case 0:
		b.WriteString(m.theme.RowNormal.Render(truncate(fmt.Sprintf(m.tr.Startup.WizStep1Prompt, m.targetPath), innerW)))
		b.WriteString("\n\n")

		opts := [2][2]string{
			{m.tr.Startup.WizOptDemo, m.tr.Startup.WizOptDemoDesc},
			{m.tr.Startup.WizOptClean, m.tr.Startup.WizOptCleanDesc},
		}
		for i, opt := range opts {
			sel := i == m.modeCursor
			prefix := "  "
			titleStyle := m.theme.RowNormal
			if sel {
				prefix = "▸ "
				titleStyle = m.theme.SectionTitle
			}
			b.WriteString(titleStyle.Render(truncate(prefix+opt[0], innerW)))
			b.WriteByte('\n')
			b.WriteString(m.theme.Muted.Render("    " + truncate(opt[1], max(14, innerW-4))))
			b.WriteString("\n\n")
		}
		footer = m.tr.Startup.WizStep1Footer

	case 1:
		b.WriteString(m.theme.SectionTitle.Render(truncate(m.tr.Startup.WizStep2Title, innerW)))
		b.WriteString("\n\n")
		rows := [4][2]string{
			{m.tr.Startup.WizLblPeriodMode, m.tr.PeriodModeLabel(m.yearCfg.PeriodMode)},
			{m.tr.Startup.WizLblGradingScale, m.tr.GradingScaleLabel(m.yearCfg.GradingScale)},
			{m.tr.Startup.WizLblWeightProfile, m.tr.WeightProfileLabel(m.cfg.WeightProfile)},
			{m.tr.Startup.WizLblLanguage, m.tr.LangName},
		}
		lblW := min(22, max(12, innerW*42/100))
		valW := max(10, innerW-2-lblW)
		for i, r := range rows {
			sel := i == m.cfgCursor
			prefix := "  "
			if sel {
				prefix = "▸ "
			}
			valStyle := m.theme.PeriodBadge
			line := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(lblW, sel, nil).Render(truncate(r[0], max(6, lblW-1))),
				m.theme.Cell(valW, sel, &valStyle).Render(truncate("◀ "+r[1]+" ▶", max(6, valW-2))),
			)
			b.WriteString(line)
			b.WriteByte('\n')
		}
		footer = m.tr.Startup.WizStep2Footer

	case 2:
		b.WriteString(m.theme.SectionTitle.Render(truncate(m.tr.Startup.WizStep3Title, innerW)))
		b.WriteString("\n\n")
		b.WriteString(m.theme.Muted.Render(truncate(m.tr.Startup.WizLblOwner, innerW)))
		b.WriteByte('\n')
		b.WriteString(m.ownerInput.View())
		b.WriteString("\n\n")
		summary := fmt.Sprintf(
			m.tr.Startup.WizSummaryFmt,
			m.tr.PeriodModeLabel(m.yearCfg.PeriodMode),
			m.tr.GradingScaleLabel(m.yearCfg.GradingScale),
			m.tr.WeightProfileLabel(m.cfg.WeightProfile),
			m.tr.LangName,
		)
		b.WriteString(m.theme.RowNormal.Render(truncate(summary, innerW)))
		footer = m.tr.Startup.WizStep3Footer
	}

	b.WriteString("\n\n")
	b.WriteString(m.theme.Help.Render(truncate(footer, innerW)))

	v := tea.NewView(m.theme.ContainerPad.Render(m.theme.Modal.Width(boxW).Render(b.String())))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = fmt.Sprintf("ediary v%s — Setup", Version)
	return v
}

// ── 2. Interactive Corrupted-DB Recovery Screen ──────────────────────────────

type RecoveryAction int

const (
	RecoveryQuit RecoveryAction = iota
	RecoveryRestored
	RecoveryStartFresh
)

type recoveryCandidate struct {
	info  storage.BackupInfo
	valid bool
	err   string
}

type RecoveryModel struct {
	dbPath       string
	openErr      error
	candidates   []recoveryCandidate
	cursor       int
	tr           i18n.Catalog
	themeReg     *ThemeRegistry
	theme        Theme
	terminalDark bool
	statusErr    string
	width        int
	height       int

	action        RecoveryAction
	restoredDiary *domain.Diary
	statusNote    string
}

func NewRecoveryModel(dbPath string, openErr error, lang string, reg *ThemeRegistry) RecoveryModel {
	tr := i18n.Get(lang)
	const defaultDark = true

	var cands []recoveryCandidate
	if backups, err := storage.ListBackups(dbPath); err == nil {
		for _, bk := range backups {
			c := recoveryCandidate{info: bk, valid: true}
			if strings.HasSuffix(strings.ToLower(bk.Path), ".enc") {
				c.valid = false
				c.err = "encrypted — use CLI -restore -pass"
			} else if valErr := storage.ValidateBackup(bk.Path); valErr != nil {
				c.valid = false
				c.err = valErr.Error()
			}
			cands = append(cands, c)
		}
	}

	return RecoveryModel{
		dbPath:       dbPath,
		openErr:      openErr,
		candidates:   cands,
		tr:           tr,
		themeReg:     reg,
		theme:        NewTheme("auto", defaultDark, reg),
		terminalDark: defaultDark,
		width:        96,
		height:       32,
	}
}

func (m RecoveryModel) Result() (RecoveryAction, *domain.Diary, string) {
	return m.action, m.restoredDiary, m.statusNote
}

func (m RecoveryModel) Init() tea.Cmd {
	return tea.RequestBackgroundColor
}

func (m RecoveryModel) boxInnerWidth() (boxW, innerW int) {
	boxW = min(88, max(38, m.width-6))
	return boxW, max(24, boxW-6)
}

func (m RecoveryModel) maxRows() int {
	return max(4, min(10, m.height-16))
}

func (m RecoveryModel) firstCandidateRowY() int {
	_, innerW := m.boxInnerWidth()
	titleH := lipgloss.Height(m.theme.Urgent.Render(truncate(m.tr.Startup.RecTitle, innerW)))
	errH := lipgloss.Height(m.theme.StatusErr.Render(truncate(fmt.Sprintf(m.tr.Startup.RecErrorFmt, m.dbPath, m.openErr), innerW)))
	hdrH := lipgloss.Height(m.theme.SectionTitle.Render(truncate(m.tr.Startup.RecBackupsHeader, innerW)))
	return 3 + titleH + 1 + errH + 1 + hdrH + 1
}

// restoreSelected rolls back quarantine if Open or Save fails (Bug #31 fix).
func (m RecoveryModel) restoreSelected() (RecoveryModel, tea.Cmd) {
	if len(m.candidates) == 0 || m.cursor >= len(m.candidates) {
		return m, nil
	}
	cand := m.candidates[m.cursor]
	if !cand.valid {
		m.statusErr = cand.err
		return m, nil
	}
	loaded, err := storage.LoadBackup(cand.info.Path)
	if err != nil {
		m.statusErr = err.Error()
		return m, nil
	}
	quarantined, err := storage.QuarantineCorrupted(m.dbPath)
	if err != nil {
		m.statusErr = err.Error()
		return m, nil
	}
	st, err := storage.Open(m.dbPath, loaded.Settings.Language)
	if err != nil {
		_ = storage.RestoreQuarantined(m.dbPath, quarantined)
		m.statusErr = err.Error()
		return m, nil
	}
	if err := st.Save(loaded); err != nil {
		_ = st.Close()
		_ = storage.RestoreQuarantined(m.dbPath, quarantined)
		m.statusErr = err.Error()
		return m, nil
	}
	_ = st.Close()
	m.restoredDiary = loaded
	m.action = RecoveryRestored
	m.statusNote = fmt.Sprintf(m.tr.Startup.RecRestoredNote, cand.info.Name)
	return m, tea.Quit
}

func (m RecoveryModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.BackgroundColorMsg:
		m.terminalDark = msg.IsDark()
		m.theme = NewTheme("auto", m.terminalDark, m.themeReg)
		return m, nil

	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp:
			if m.cursor > 0 {
				m.cursor--
			}
		case tea.MouseWheelDown:
			if m.cursor < len(m.candidates)-1 {
				m.cursor++
			}
		}
		return m, nil

	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft || len(m.candidates) == 0 {
			return m, nil
		}
		start, end := visibleWindow(len(m.candidates), m.cursor, m.maxRows())
		relRow := msg.Y - m.firstCandidateRowY()
		if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
			alreadySel := m.cursor == idx
			m.cursor = idx
			if alreadySel {
				return m.restoreSelected()
			}
		}
		return m, nil

	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c", "q", "esc":
			m.action = RecoveryQuit
			return m, tea.Quit

		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}

		case "down", "j":
			if m.cursor < len(m.candidates)-1 {
				m.cursor++
			}

		case "n":
			if _, err := storage.QuarantineCorrupted(m.dbPath); err != nil {
				m.statusErr = err.Error()
				return m, nil
			}
			m.action = RecoveryStartFresh
			return m, tea.Quit

		case "enter":
			return m.restoreSelected()
		}
	}
	return m, nil
}

func (m RecoveryModel) View() tea.View {
	boxW, innerW := m.boxInnerWidth()

	var b strings.Builder
	b.WriteString(m.theme.Urgent.Render(truncate(m.tr.Startup.RecTitle, innerW)))
	b.WriteString("\n\n")
	b.WriteString(m.theme.StatusErr.Render(truncate(fmt.Sprintf(m.tr.Startup.RecErrorFmt, m.dbPath, m.openErr), innerW)))
	b.WriteString("\n\n")
	b.WriteString(m.theme.SectionTitle.Render(truncate(m.tr.Startup.RecBackupsHeader, innerW)))
	b.WriteString("\n\n")

	if len(m.candidates) == 0 {
		b.WriteString(m.theme.Muted.Render(truncate(m.tr.Startup.RecNoBackups, innerW)))
	} else {
		cur := max(0, min(len(m.candidates)-1, m.cursor))
		start, end := visibleWindow(len(m.candidates), cur, m.maxRows())

		dateW := 18
		sizeW := 10
		if innerW < 54 {
			dateW = 12
			sizeW = 8
		}
		nameW := max(10, innerW-2-6-dateW-sizeW)

		for i := start; i < end; i++ {
			c := m.candidates[i]
			sel := i == cur
			prefix := "  "
			if sel {
				prefix = "▸ "
			}
			badge := m.tr.Startup.RecStatusOK
			badgeStyle := m.theme.StatusOK
			if !c.valid {
				badge = m.tr.Startup.RecStatusBad
				badgeStyle = m.theme.StatusErr
			}
			sizeKB := float64(c.info.Size) / 1024.0
			tsFmt := "2006-01-02 15:04"
			if dateW < 18 {
				tsFmt = "01-02 15:04"
			}
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(6, sel, &badgeStyle).Render(badge),
				m.theme.Cell(nameW, sel, nil).Render(truncate(c.info.Name, max(6, nameW-2))),
				m.theme.Cell(dateW, sel, nil).Render(c.info.ModTime.Format(tsFmt)),
				m.theme.Cell(sizeW, sel, nil).Render(truncate(fmt.Sprintf("%.1f KB", sizeKB), max(5, sizeW-1))),
			)
			b.WriteString(row)
			b.WriteByte('\n')
		}
		if end < len(m.candidates) || start > 0 {
			b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(m.candidates))))
			b.WriteByte('\n')
		}
	}

	if m.statusErr != "" {
		b.WriteByte('\n')
		b.WriteString(m.theme.StatusErr.Render("✖ " + truncate(m.statusErr, max(16, innerW-2))))
	}

	b.WriteString("\n\n")
	b.WriteString(m.theme.Help.Render(truncate(m.tr.Startup.RecFooter, innerW)))

	v := tea.NewView(m.theme.ContainerPad.Render(m.theme.Modal.Width(boxW).Render(b.String())))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = fmt.Sprintf("ediary v%s — Recovery", Version)
	return v
}
