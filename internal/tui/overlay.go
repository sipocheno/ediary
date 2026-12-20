package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/storage"
)

// overlay is the unified contract implemented by every modal overlay and input form.
// Each overlay owns its own ephemeral UI state, replacing monolithic mode switches on Model.
type overlay interface {
	UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd
	UpdateMsg(m *Model, msg tea.Msg) tea.Cmd
	HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd
	HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd
	View(m Model) string
	Footer(m Model) string
	SyncTheme(m *Model)
}

// overlayBodyStartY computes the exact terminal Y coordinate of the first line of body
// inside renderOverlayFrame using lipgloss.Height (no hardcoded row offsets).
func (m Model) overlayBodyStartY(headerBlock string) int {
	headerBlock = strings.TrimRight(headerBlock, "\n")
	// contentStartY + Modal top border (1) + Modal top padding (1).
	y := m.contentStartY() + 2
	if headerBlock != "" {
		y += lipgloss.Height(headerBlock) + 1
	}
	return y
}

// renderOverlayFrame renders a modal overlay with consistent chrome matching overlayBodyStartY.
func (m Model) renderOverlayFrame(boxW int, headerBlock, body string) string {
	headerBlock = strings.TrimRight(headerBlock, "\n")
	var b strings.Builder
	if headerBlock != "" {
		b.WriteString(headerBlock)
		if body != "" {
			b.WriteString("\n\n")
		}
	}
	b.WriteString(body)
	return m.theme.Modal.Width(boxW).Render(strings.TrimRight(b.String(), "\n"))
}

// ── Help Overlay ─────────────────────────────────────────────────────────────

type helpOverlay struct{}

func (o *helpOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc", "?", "q", "enter":
		m.closeOverlay()
	}
	return nil
}

func (o *helpOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd             { return nil }
func (o *helpOverlay) HandleWheel(*Model, tea.MouseWheelMsg) tea.Cmd { return nil }
func (o *helpOverlay) SyncTheme(*Model)                              {}
func (o *helpOverlay) Footer(m Model) string                         { return m.tr.Footers.Help }

func (o *helpOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button == tea.MouseLeft {
		m.closeOverlay()
	}
	return nil
}

func (o *helpOverlay) View(m Model) string {
	boxW := m.boxWidth(88)
	header := m.theme.SectionTitle.Render(fmt.Sprintf(m.tr.Forms.HelpTitleFmt, Version))

	var body strings.Builder
	colKey := lipgloss.NewStyle().Width(32).Bold(true)
	for _, r := range m.tr.Forms.HelpRows {
		body.WriteString(lipgloss.JoinHorizontal(lipgloss.Top,
			colKey.Render(r.Key),
			m.theme.RowNormal.Render(r.Desc),
		))
		body.WriteByte('\n')
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}

// ── Backups Manager Overlay ──────────────────────────────────────────────────

type backupsOverlay struct {
	backups []storage.BackupInfo
	cursor  int
}

func (m *Model) openBackupsOverlay() tea.Cmd {
	list, err := storage.ListBackups(m.store.Path())
	if err != nil {
		m.setStatus(fmt.Sprintf(m.tr.Status.BackupErr, err), true)
		return nil
	}
	m.openOverlay(&backupsOverlay{backups: list})
	return nil
}

func (o *backupsOverlay) headerBlock(m Model) string {
	return m.theme.SectionTitle.Render(m.tr.Forms.ModalBackups)
}

func (o *backupsOverlay) firstRowY(m Model) int {
	return m.overlayBodyStartY(o.headerBlock(m))
}

func (o *backupsOverlay) restoreSelected(m *Model) {
	if len(o.backups) == 0 || o.cursor >= len(o.backups) {
		return
	}
	target := o.backups[o.cursor]
	restored, err := storage.LoadBackup(target.Path)
	if err != nil {
		m.setStatus(fmt.Sprintf(m.tr.Status.RestoreErr, err), true)
		return
	}
	msg := fmt.Sprintf(m.tr.Status.Restored, target.Name)
	m.history.PushLabeled(m.diary, msg, m.now())
	m.diary = restored
	m.syncPreferences()
	m.clampCursors()
	m.saveAndNotify(msg)
	m.closeOverlay()
}

func (o *backupsOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc", "q", "B":
		m.closeOverlay()
	case "up", "k":
		if o.cursor > 0 {
			o.cursor--
		}
	case "down", "j":
		if o.cursor < len(o.backups)-1 {
			o.cursor++
		}
	case "b":
		m.createBackup()
		if list, err := storage.ListBackups(m.store.Path()); err == nil {
			o.backups = list
			o.cursor = 0
		}
	case "enter":
		o.restoreSelected(m)
	}
	return nil
}

func (o *backupsOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *backupsOverlay) SyncTheme(*Model)                  {}
func (o *backupsOverlay) Footer(m Model) string             { return m.tr.Footers.Backups }

func (o *backupsOverlay) HandleWheel(_ *Model, msg tea.MouseWheelMsg) tea.Cmd {
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < len(o.backups)-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *backupsOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	relRow := msg.Y - o.firstRowY(*m)
	if relRow >= 0 && relRow < len(o.backups) {
		o.cursor = relRow
	}
	return nil
}

func (o *backupsOverlay) View(m Model) string {
	boxW := m.boxWidth(78)
	header := o.headerBlock(m)

	if len(o.backups) == 0 {
		return m.renderOverlayFrame(boxW, header, m.theme.Muted.Render(m.tr.Stats.NoBackups))
	}

	cur := max(0, min(len(o.backups)-1, o.cursor))
	var body strings.Builder
	for i, bk := range o.backups {
		sel := i == cur
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		sizeKB := float64(bk.Size) / 1024.0
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(36, sel, nil).Render(truncate(bk.Name, 34)),
			m.theme.Cell(18, sel, nil).Render(bk.ModTime.Format("2006-01-02 15:04")),
			m.theme.Cell(12, sel, nil).Render(fmt.Sprintf("%.1f KB", sizeKB)),
		)
		body.WriteString(row)
		body.WriteByte('\n')
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}
