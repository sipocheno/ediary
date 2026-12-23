package tui

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/bot"
	"ediary/internal/config"
)

type tgTestResultMsg struct {
	username  string
	firstName string
	err       error
}

type tgSettingsOverlay struct {
	testing bool
}

func (m *Model) openTGSettingsOverlay() tea.Cmd {
	m.openOverlay(&tgSettingsOverlay{})
	return nil
}

func (m Model) effectiveConfigPath() string {
	if strings.TrimSpace(m.cfgStatus.Path) != "" {
		return m.cfgStatus.Path
	}
	if p := config.FilePath(); p != "" {
		return p
	}
	return "~/.config/ediary/config.json"
}

func (m *Model) saveAppConfig(next config.Config) (string, error) {
	targetPath := strings.TrimSpace(m.cfgStatus.Path)
	if targetPath == "" {
		p, err := config.Save(next)
		if err != nil {
			return "", err
		}
		targetPath = p
	} else {
		if err := config.SaveTo(targetPath, next); err != nil {
			return "", err
		}
	}
	next.Normalize()
	m.appCfg = next
	m.cfgStatus = config.LoadStatus{
		Path:   targetPath,
		Loaded: true,
	}
	return targetPath, nil
}

func (m *Model) openTGSettingsForm() tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	tg := m.appCfg.Telegram

	tokenIn := newTextInput(m.tr.TGSettings.PhToken, 128, w, dark)
	tokenIn.EchoMode = textinput.EchoPassword
	tokenIn.EchoCharacter = '•'
	tokenIn.SetValue(tg.Token)

	proxyIn := newTextInput(m.tr.TGSettings.PhProxy, 200, w, dark)
	proxyIn.SetValue(tg.ProxyURL)

	baseIn := newTextInput(m.tr.TGSettings.PhAPIBase, 200, w, dark)
	if strings.TrimSpace(tg.APIBaseURL) != "" {
		baseIn.SetValue(tg.APIBaseURL)
	} else {
		baseIn.SetValue(config.DefaultTelegramAPIBaseURL)
	}

	allowedIn := newTextInput(m.tr.TGSettings.PhAllowedIDs, 120, w, dark)
	allowedIn.SetValue(config.FormatAllowedUserIDs(tg.AllowedUserIDs))

	remEnIn := newTextInput(m.tr.Forms.PhYesNo, 5, w, dark)
	if tg.Reminders.Enabled {
		remEnIn.SetValue(m.tr.Nav.YesWord)
	} else {
		remEnIn.SetValue(m.tr.Nav.NoWord)
	}

	mornIn := newTextInput(m.tr.TGSettings.PhClock, 5, w, dark)
	mornIn.SetValue(tg.Reminders.MorningTime)

	eveIn := newTextInput(m.tr.TGSettings.PhClock, 5, w, dark)
	eveIn.SetValue(tg.Reminders.EveningTime)

	beforeIn := newTextInput(m.tr.TGSettings.PhBeforeLesson, 2, w, dark)
	beforeIn.SetValue(strconv.Itoa(tg.Reminders.BeforeLessonMin))

	form := &formOverlay{
		title: m.tr.TGSettings.EditModalTitle,
		fields: []formField{
			{id: "token", label: m.tr.TGSettings.LblToken, input: tokenIn},
			{id: "proxy", label: m.tr.TGSettings.LblProxy, input: proxyIn},
			{id: "api_base", label: m.tr.TGSettings.LblAPIBase, input: baseIn},
			{id: "allowed", label: m.tr.TGSettings.LblAllowedIDs, input: allowedIn},
			{id: "rem_enabled", label: m.tr.TGSettings.LblRemEnabled, input: remEnIn},
			{id: "morning", label: m.tr.TGSettings.LblMorningTime, input: mornIn},
			{id: "evening", label: m.tr.TGSettings.LblEveningTime, input: eveIn},
			{id: "before_min", label: m.tr.TGSettings.LblBeforeLesson, input: beforeIn},
		},
		onCancel: func(m *Model) {
			m.openTGSettingsOverlay()
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			proxy := strings.TrimSpace(f.value("proxy"))
			if proxy != "" && !config.IsValidProxyURL(proxy) {
				m.setStatus(m.tr.TGSettings.ErrProxyURL, true)
				return f.focusByID("proxy")
			}
			apiBase := strings.TrimRight(strings.TrimSpace(f.value("api_base")), "/")
			if apiBase == "" {
				apiBase = config.DefaultTelegramAPIBaseURL
			}
			if !config.IsValidHTTPURL(apiBase) {
				m.setStatus(m.tr.TGSettings.ErrAPIBaseURL, true)
				return f.focusByID("api_base")
			}
			allowedIDs, errIDs := config.ParseAllowedUserIDs(f.value("allowed"))
			if errIDs != nil {
				m.setStatus(m.tr.TGSettings.ErrAllowedIDs, true)
				return f.focusByID("allowed")
			}
			morn, okM := config.NormalizeReminderClock(f.value("morning"))
			if !okM {
				m.setStatus(m.tr.TGSettings.ErrClockFormat, true)
				return f.focusByID("morning")
			}
			eve, okE := config.NormalizeReminderClock(f.value("evening"))
			if !okE {
				m.setStatus(m.tr.TGSettings.ErrClockFormat, true)
				return f.focusByID("evening")
			}
			beforeMin := 0
			if rawB := strings.TrimSpace(f.value("before_min")); rawB != "" {
				v, errB := strconv.Atoi(rawB)
				if errB != nil || v < 0 || v > 60 {
					m.setStatus(m.tr.TGSettings.ErrBeforeLesson, true)
					return f.focusByID("before_min")
				}
				beforeMin = v
			}

			nextCfg := m.appCfg
			nextCfg.Telegram.Token = strings.TrimSpace(f.value("token"))
			nextCfg.Telegram.ProxyURL = proxy
			nextCfg.Telegram.APIBaseURL = apiBase
			nextCfg.Telegram.AllowedUserIDs = allowedIDs
			nextCfg.Telegram.Reminders.Enabled = parseYesNo(f.value("rem_enabled"))
			nextCfg.Telegram.Reminders.MorningTime = morn
			nextCfg.Telegram.Reminders.EveningTime = eve
			nextCfg.Telegram.Reminders.BeforeLessonMin = beforeMin

			savedPath, err := m.saveAppConfig(nextCfg)
			if err != nil {
				m.setStatus(fmt.Sprintf(m.tr.Status.SaveErr, err), true)
				return nil
			}
			m.setStatus(fmt.Sprintf(m.tr.TGSettings.StatusSaved, savedPath), false)
			return m.openTGSettingsOverlay()
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (o *tgSettingsOverlay) testTokenCmd(m Model) tea.Cmd {
	tok, _ := m.appCfg.ResolveTelegramToken()
	baseURL := m.appCfg.Telegram.APIBaseURL
	proxyURL := m.appCfg.Telegram.ProxyURL
	return func() tea.Msg {
		client, err := bot.NewClient(baseURL, tok, proxyURL, 5)
		if err != nil {
			return tgTestResultMsg{err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		u, err := client.GetMe(ctx)
		if err != nil {
			return tgTestResultMsg{err: err}
		}
		return tgTestResultMsg{username: u.Username, firstName: u.FirstName}
	}
}

func (o *tgSettingsOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc", "q", "T":
		m.closeOverlay()

	case "enter", "e", "r":
		return m.openTGSettingsForm()

	case "x":
		nextCfg := m.appCfg
		nextCfg.Telegram.Token = ""
		savedPath, err := m.saveAppConfig(nextCfg)
		if err != nil {
			m.setStatus(fmt.Sprintf(m.tr.Status.SaveErr, err), true)
			return nil
		}
		m.setStatus(fmt.Sprintf(m.tr.TGSettings.StatusTokenClear, savedPath), false)

	case "c":
		tok, _ := m.appCfg.ResolveTelegramToken()
		if tok == "" {
			m.setStatus(m.tr.TGSettings.ErrNoToken, true)
			return nil
		}
		o.testing = true
		m.setStatus(m.tr.TGSettings.StatusTesting, false)
		return o.testTokenCmd(*m)
	}
	return nil
}

func (o *tgSettingsOverlay) UpdateMsg(m *Model, msg tea.Msg) tea.Cmd {
	if res, ok := msg.(tgTestResultMsg); ok {
		o.testing = false
		if res.err != nil {
			m.setStatus(fmt.Sprintf(m.tr.TGSettings.StatusTestErrFmt, res.err), true)
		} else {
			m.setStatus(fmt.Sprintf(m.tr.TGSettings.StatusTestOKFmt, res.username, res.firstName), false)
		}
	}
	return nil
}

func (o *tgSettingsOverlay) HandleClick(*Model, tea.MouseClickMsg) tea.Cmd { return nil }
func (o *tgSettingsOverlay) HandleWheel(*Model, tea.MouseWheelMsg) tea.Cmd { return nil }
func (o *tgSettingsOverlay) SyncTheme(*Model)                              {}
func (o *tgSettingsOverlay) Footer(m Model) string                         { return m.tr.TGSettings.Footer }

func (o *tgSettingsOverlay) View(m Model) string {
	boxW := m.boxWidth(86)
	innerW := max(24, boxW-6)
	cfgPath := m.effectiveConfigPath()
	tg := m.appCfg.Telegram

	header := m.theme.SectionTitle.Render(truncate(m.tr.TGSettings.Modal, innerW)) + "\n" +
		m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.TGSettings.HeaderFmt, cfgPath), innerW))

	var b strings.Builder
	envTok := strings.TrimSpace(os.Getenv(config.EnvTelegramToken))
	if envTok != "" {
		b.WriteString(m.theme.Soon.Render(truncate(m.tr.TGSettings.EnvOverrideWarn, innerW)))
		b.WriteString("\n\n")
	}

	tok, fromCfg := m.appCfg.ResolveTelegramToken()
	tokVal := m.theme.Muted.Render(m.tr.TGSettings.TokenNotSet)
	if tok != "" {
		tag := m.tr.TGSettings.TokenEnvTag
		if fromCfg {
			tag = m.tr.TGSettings.TokenConfigTag
		}
		tokVal = m.theme.StatusOK.Render(config.MaskToken(tok)) + " " + m.theme.Muted.Render(tag)
	}

	proxyVal := tg.ProxyURL
	if proxyVal == "" {
		proxyVal = "—"
	}
	baseVal := tg.APIBaseURL
	if baseVal == "" {
		baseVal = config.DefaultTelegramAPIBaseURL
	}
	allowedVal := config.FormatAllowedUserIDs(tg.AllowedUserIDs)
	if allowedVal == "" {
		allowedVal = "— (/pair)"
	}

	remState := m.tr.Bot.RemindersOff
	if tg.Reminders.Enabled {
		remState = m.tr.Bot.RemindersOn
	}
	morn := tg.Reminders.MorningTime
	if morn == "" {
		morn = "—"
	}
	eve := tg.Reminders.EveningTime
	if eve == "" {
		eve = "—"
	}
	beforeStr := m.tr.Nav.NoWord
	if tg.Reminders.BeforeLessonMin > 0 {
		beforeStr = m.tr.FormatDuration(tg.Reminders.BeforeLessonMin)
	}

	lblW := 22
	padLbl := func(s string) string { return lipgloss.NewStyle().Width(lblW).Render(s) }
	fmt.Fprintf(&b, "  %s %s\n", padLbl(m.tr.TGSettings.TokenLabel), tokVal)
	fmt.Fprintf(&b, "  %s %s\n", padLbl(m.tr.TGSettings.ProxyLabel), truncate(proxyVal, max(12, innerW-26)))
	fmt.Fprintf(&b, "  %s %s\n", padLbl(m.tr.TGSettings.APIBaseLabel), truncate(baseVal, max(12, innerW-26)))
	fmt.Fprintf(&b, "  %s %s\n", padLbl(m.tr.TGSettings.AllowedIDsLabel), truncate(allowedVal, max(12, innerW-26)))
	fmt.Fprintf(&b, "  %s %s (%s / %s)\n", padLbl(m.tr.TGSettings.RemindersLabel), remState, morn, eve)
	fmt.Fprintf(&b, "  %s %s\n", padLbl(m.tr.TGSettings.BeforeLessonLabel), beforeStr)

	if o.testing {
		b.WriteByte('\n')
		b.WriteString(m.theme.Soon.Render("  " + m.tr.TGSettings.StatusTesting))
	}

	return m.renderOverlayFrame(boxW, header, b.String())
}
