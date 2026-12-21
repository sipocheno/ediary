package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

type confirmOverlay struct {
	message   string
	onConfirm func(m *Model) tea.Cmd
	onCancel  func(m *Model)
}

func (m *Model) openConfirmOverlay(message string, onConfirm func(*Model) tea.Cmd) {
	m.openOverlay(&confirmOverlay{
		message:   message,
		onConfirm: onConfirm,
	})
}

func (m *Model) openConfirmOverlayWithCancel(message string, onConfirm func(*Model) tea.Cmd, onCancel func(*Model)) {
	m.openOverlay(&confirmOverlay{
		message:   message,
		onConfirm: onConfirm,
		onCancel:  onCancel,
	})
}

func (o *confirmOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	switch strings.ToLower(msg.String()) {
	case "y", "enter", "д":
		fn := o.onConfirm
		m.closeOverlay()
		if fn != nil {
			return fn(m)
		}
		return nil

	case "n", "esc", "q", "н":
		cancelFn := o.onCancel
		m.closeOverlay()
		if cancelFn != nil {
			cancelFn(m)
		} else {
			m.setStatus(m.tr.Status.Canceled, false)
		}
		return nil
	}
	return nil
}

func (o *confirmOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd             { return nil }
func (o *confirmOverlay) HandleClick(*Model, tea.MouseClickMsg) tea.Cmd { return nil }
func (o *confirmOverlay) HandleWheel(*Model, tea.MouseWheelMsg) tea.Cmd { return nil }
func (o *confirmOverlay) SyncTheme(*Model)                              {}
func (o *confirmOverlay) Footer(m Model) string                         { return m.tr.Confirm.Footer }

func (o *confirmOverlay) View(m Model) string {
	boxW := m.boxWidth(72)
	innerW := max(24, boxW-6)
	header := m.theme.Urgent.Render(truncate(m.tr.Confirm.ModalTitle, innerW))
	body := m.theme.RowNormal.Render(o.message) + "\n\n" +
		m.theme.Muted.Render(truncate(m.tr.Confirm.PromptHint, innerW))
	return m.renderOverlayFrame(boxW, header, body)
}
