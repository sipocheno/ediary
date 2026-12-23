package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"ediary/internal/config"
	"ediary/internal/domain"
)

func (m *Model) openConfigEditorOverlay() tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	cfg := m.appCfg

	webAddrIn := newTextInput(m.tr.ConfigEditor.PhWebAddr, 64, w, dark)
	webAddrIn.SetValue(cfg.Web.Addr)

	tzIn := newTextInput(m.tr.ConfigEditor.PhTimezone, 64, w, dark)
	tzIn.SetValue(cfg.Timezone)

	presetsIn := newTextInput(m.tr.ConfigEditor.PhPresets, 80, w, dark)
	presetsIn.SetValue(config.FormatPomodoroPresets(cfg.PomodoroPresets))

	restIn := newTextInput(m.tr.ConfigEditor.PhRestDays, 48, w, dark)
	restIn.SetValue(config.FormatRestWeekdays(cfg.RestWeekdays, m.tr.Nav.CalWeekdays))

	confirmIn := newTextInput(m.tr.Forms.PhYesNo, 5, w, dark)
	if cfg.ConfirmDestructive {
		confirmIn.SetValue(m.tr.Nav.YesWord)
	} else {
		confirmIn.SetValue(m.tr.Nav.NoWord)
	}

	hookIn := newTextInput(m.tr.ConfigEditor.PhHook, 200, w, dark)
	hookIn.SetValue(cfg.OnEventHook)

	form := &formOverlay{
		title: m.tr.ConfigEditor.Modal,
		fields: []formField{
			{id: "web_addr", label: m.tr.ConfigEditor.LblWebAddr, input: webAddrIn},
			{id: "timezone", label: m.tr.ConfigEditor.LblTimezone, input: tzIn},
			{id: "presets", label: m.tr.ConfigEditor.LblPresets, input: presetsIn},
			{id: "rest_days", label: m.tr.ConfigEditor.LblRestDays, input: restIn},
			{id: "confirm", label: m.tr.ConfigEditor.LblConfirm, input: confirmIn},
			{id: "hook", label: m.tr.ConfigEditor.LblHook, input: hookIn},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			webAddr := strings.TrimSpace(f.value("web_addr"))
			if webAddr == "" {
				webAddr = config.DefaultWebAddr
			}
			if !config.IsValidListenAddr(webAddr) {
				m.setStatus(m.tr.ConfigEditor.ErrWebAddr, true)
				return f.focusByID("web_addr")
			}

			tz := strings.TrimSpace(f.value("timezone"))
			if strings.EqualFold(tz, "local") {
				tz = ""
			}
			if !config.IsValidTimezone(tz) {
				m.setStatus(m.tr.ConfigEditor.ErrTimezone, true)
				return f.focusByID("timezone")
			}

			presets, errP := config.ParsePomodoroPresets(f.value("presets"))
			if errP != nil {
				m.setStatus(m.tr.ConfigEditor.ErrPresets, true)
				return f.focusByID("presets")
			}

			restDays, errR := config.ParseRestWeekdays(f.value("rest_days"))
			if errR != nil {
				m.setStatus(m.tr.ConfigEditor.ErrRestDays, true)
				return f.focusByID("rest_days")
			}

			prevTZ := m.appCfg.Timezone
			nextCfg := m.appCfg
			nextCfg.Web.Addr = webAddr
			nextCfg.Timezone = tz
			nextCfg.PomodoroPresets = presets
			nextCfg.RestWeekdays = restDays
			nextCfg.ConfirmDestructive = parseYesNo(f.value("confirm"))
			nextCfg.OnEventHook = strings.TrimSpace(f.value("hook"))

			savedPath, err := m.saveAppConfig(nextCfg)
			if err != nil {
				m.setStatus(fmt.Sprintf(m.tr.Status.SaveErr, err), true)
				return nil
			}

			// Apply updated Pomodoro presets live without disrupting an active timer.
			m.focus.presets = slices.Clone(nextCfg.PomodoroPresets)
			if m.focus.presetIdx >= len(m.focus.presets) {
				m.focus.presetIdx = 0
			}
			if !m.focus.hasActiveTimer() {
				m.focus.resetPhase()
			}

			// Wrap runtime clock with the newly chosen timezone if it changed.
			if tz != prevTZ {
				m.nowFn = nextCfg.NowFunc(m.nowFn)
				m.cache.Invalidate()
			}

			// Sync RestWeekdays into Diary.Settings so streak analytics reflect it immediately.
			if !slices.Equal(m.diary.Settings.RestWeekdays, restDays) {
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					d.Settings.RestWeekdays = slices.Clone(restDays)
					return fmt.Sprintf(m.tr.ConfigEditor.StatusSaved, savedPath), nil
				})
			} else {
				m.setStatus(fmt.Sprintf(m.tr.ConfigEditor.StatusSaved, savedPath), false)
			}

			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}
