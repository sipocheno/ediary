package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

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

// NewOnboardingModel initializes the 3-step onboarding wizard.
func NewOnboardingModel(targetPath, initialLang string, reg *ThemeRegistry) OnboardingModel {
	now := time.Now()
	cfg := domain.DefaultSettings(now)
	cfg.Language = i18n.NormalizeLang(initialLang)
	cfg.Normalize(now)
	yc := domain.DefaultYearConfig(cfg.ActiveYear)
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
		nowFn:        time.Now,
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

// Result returns the newly created diary and true if the wizard completed (false if user quit via Ctrl+C).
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

func (m OnboardingModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.BackgroundColorMsg:
		m.terminalDark = msg.IsDark()
		m.theme = NewTheme("auto", m.terminalDark, m.themeReg)
		m.ownerInput.SetStyles(textinput.DefaultStyles(m.theme.IsDark))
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
				m.resultDiary = domain.NewDemoDiary(m.cfg.Language, m.now())
				m.completed = true
				return m, tea.Quit
			case "enter":
				if m.modeCursor == 0 {
					m.resultDiary = domain.NewDemoDiary(m.cfg.Language, m.now())
					m.completed = true
					return m, tea.Quit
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
			case "left", "h", "right", "l", "space", " ":
				m.cycleWizardOption()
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

func (m *OnboardingModel) cycleWizardOption() {
	switch m.cfgCursor {
	case 0:
		m.yearCfg.PeriodMode = domain.NextPeriodMode(m.yearCfg.PeriodMode)
	case 1:
		m.yearCfg.ApplyGradingScale(domain.NextGradingScale(m.yearCfg.GradingScale))
	case 2:
		m.cfg.WeightProfile = domain.NextWeightProfile(m.cfg.WeightProfile)
	case 3:
		m.cfg.Language = i18n.NextLang(m.cfg.Language)
		m.syncLang()
	}
}

func (m OnboardingModel) View() tea.View {
	boxW := min(84, max(40, m.width-6))
	innerW := max(24, boxW-6)

	var b strings.Builder
	b.WriteString(m.theme.AppTitle.Render(fmt.Sprintf(m.tr.Startup.WizTitle, Version)))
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
			b.WriteString(titleStyle.Render(prefix + opt[0]))
			b.WriteByte('\n')
			b.WriteString(m.theme.Muted.Render("    " + truncate(opt[1], max(16, innerW-4))))
			b.WriteString("\n\n")
		}
		footer = m.tr.Startup.WizStep1Footer

	case 1:
		b.WriteString(m.theme.SectionTitle.Render(m.tr.Startup.WizStep2Title))
		b.WriteString("\n\n")
		rows := [4][2]string{
			{m.tr.Startup.WizLblPeriodMode, m.tr.PeriodModeLabel(m.yearCfg.PeriodMode)},
			{m.tr.Startup.WizLblGradingScale, m.tr.GradingScaleLabel(m.yearCfg.GradingScale)},
			{m.tr.Startup.WizLblWeightProfile, m.tr.WeightProfileLabel(m.cfg.WeightProfile)},
			{m.tr.Startup.WizLblLanguage, m.tr.LangName},
		}
		for i, r := range rows {
			sel := i == m.cfgCursor
			prefix := "  "
			if sel {
				prefix = "▸ "
			}
			valStyle := m.theme.PeriodBadge
			line := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(22, sel, nil).Render(r[0]),
				m.theme.Cell(max(16, innerW-26), sel, &valStyle).Render("◀ "+r[1]+" ▶"),
			)
			b.WriteString(line)
			b.WriteByte('\n')
		}
		footer = m.tr.Startup.WizStep2Footer

	case 2:
		b.WriteString(m.theme.SectionTitle.Render(m.tr.Startup.WizStep3Title))
		b.WriteString("\n\n")
		b.WriteString(m.theme.Muted.Render(m.tr.Startup.WizLblOwner))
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
	v.WindowTitle = fmt.Sprintf("ediary v%s — Setup", Version)
	return v
}

// ── 2. Interactive Corrupted-DB Recovery Screen ──────────────────────────────

// RecoveryAction describes how the user chose to proceed from the DB recovery screen.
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

// RecoveryModel inspects .ediary_backups/ when opening a corrupted SQLite DB and lets the user
// quarantine the damaged file and either restore a verified snapshot or start fresh via the wizard.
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

// NewRecoveryModel scans and validates available backups next to dbPath in strict read-only mode.
func NewRecoveryModel(dbPath string, openErr error, lang string, reg *ThemeRegistry) RecoveryModel {
	tr := i18n.Get(lang)
	const defaultDark = true

	var cands []recoveryCandidate
	if backups, err := storage.ListBackups(dbPath); err == nil {
		for _, bk := range backups {
			c := recoveryCandidate{info: bk, valid: true}
			if valErr := storage.ValidateBackup(bk.Path); valErr != nil {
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
			if _, err := storage.QuarantineCorrupted(m.dbPath); err != nil {
				m.statusErr = err.Error()
				return m, nil
			}
			st, err := storage.Open(m.dbPath, loaded.Settings.Language)
			if err != nil {
				m.statusErr = err.Error()
				return m, nil
			}
			if err := st.Save(loaded); err != nil {
				_ = st.Close()
				m.statusErr = err.Error()
				return m, nil
			}
			_ = st.Close()
			m.restoredDiary = loaded
			m.action = RecoveryRestored
			m.statusNote = fmt.Sprintf(m.tr.Startup.RecRestoredNote, cand.info.Name)
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m RecoveryModel) View() tea.View {
	boxW := min(88, max(44, m.width-6))
	innerW := max(24, boxW-6)

	var b strings.Builder
	b.WriteString(m.theme.Urgent.Render(m.tr.Startup.RecTitle))
	b.WriteString("\n\n")
	b.WriteString(m.theme.StatusErr.Render(truncate(fmt.Sprintf(m.tr.Startup.RecErrorFmt, m.dbPath, m.openErr), innerW)))
	b.WriteString("\n\n")
	b.WriteString(m.theme.SectionTitle.Render(m.tr.Startup.RecBackupsHeader))
	b.WriteString("\n\n")

	if len(m.candidates) == 0 {
		b.WriteString(m.theme.Muted.Render(truncate(m.tr.Startup.RecNoBackups, innerW)))
	} else {
		for i, c := range m.candidates {
			sel := i == m.cursor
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
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(6, sel, &badgeStyle).Render(badge),
				m.theme.Cell(34, sel, nil).Render(truncate(c.info.Name, 32)),
				m.theme.Cell(18, sel, nil).Render(c.info.ModTime.Format("2006-01-02 15:04")),
				m.theme.Cell(10, sel, nil).Render(fmt.Sprintf("%.1f KB", sizeKB)),
			)
			b.WriteString(row)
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
	v.WindowTitle = fmt.Sprintf("ediary v%s — Recovery", Version)
	return v
}
