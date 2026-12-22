package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/storage"
)

// overlay is the unified contract implemented by every modal overlay and input form.
type overlay interface {
	UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd
	UpdateMsg(m *Model, msg tea.Msg) tea.Cmd
	HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd
	HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd
	View(m Model) string
	Footer(m Model) string
	SyncTheme(m *Model)
}

// resizableOverlay is optionally implemented by overlays holding text inputs that adapt to viewport resize.
type resizableOverlay interface {
	Resize(m *Model)
}

// overlayBodyStartY computes the exact terminal Y coordinate of the first line of body
// inside renderOverlayFrame using lipgloss.Height.
func (m Model) overlayBodyStartY(headerBlock string) int {
	headerBlock = strings.TrimRight(headerBlock, "\n")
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

// ── Scrollable Help Overlay ──────────────────────────────────────────────────

type helpOverlay struct {
	scroll   int
	pendingG bool
}

func (o *helpOverlay) maxRows(m Model) int {
	return max(5, m.height-m.contentStartY()-12)
}

func (o *helpOverlay) clampScroll(m Model) int {
	total := len(m.tr.Forms.HelpRows)
	maxR := o.maxRows(m)
	maxScroll := max(0, total-maxR)
	o.scroll = max(0, min(maxScroll, o.scroll))
	return maxScroll
}

func (o *helpOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	maxScroll := o.clampScroll(*m)
	maxR := o.maxRows(*m)
	half := max(2, maxR/2)
	key := msg.String()

	if o.pendingG {
		o.pendingG = false
		if key == "g" {
			o.scroll = 0
			return nil
		}
	}

	switch key {
	case "esc", "?", "q", "enter":
		m.closeOverlay()
	case "up", "k":
		if o.scroll > 0 {
			o.scroll--
		}
	case "down", "j":
		if o.scroll < maxScroll {
			o.scroll++
		}
	case "ctrl+u":
		o.scroll = max(0, o.scroll-half)
	case "ctrl+d":
		o.scroll = min(maxScroll, o.scroll+half)
	case "pgup", "b":
		o.scroll = max(0, o.scroll-maxR)
	case "pgdown", "f", "space", " ":
		o.scroll = min(maxScroll, o.scroll+maxR)
	case "home":
		o.scroll = 0
	case "g":
		o.pendingG = true
	case "end", "G":
		o.scroll = maxScroll
	}
	return nil
}

func (o *helpOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *helpOverlay) SyncTheme(*Model)                  {}
func (o *helpOverlay) Footer(m Model) string             { return m.tr.Footers.Help }

func (o *helpOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	maxScroll := o.clampScroll(*m)
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.scroll > 0 {
			o.scroll--
		}
	case tea.MouseWheelDown:
		if o.scroll < maxScroll {
			o.scroll++
		}
	}
	return nil
}

func (o *helpOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	boxW := m.boxWidth(88)
	frameH := lipgloss.Height(o.View(*m))
	x0 := layoutLeftPad
	x1 := x0 + boxW + 2
	y0 := m.contentStartY()
	y1 := y0 + frameH
	if msg.X < x0 || msg.X >= x1 || msg.Y < y0 || msg.Y >= y1 {
		m.closeOverlay()
	}
	return nil
}

func (o *helpOverlay) View(m Model) string {
	boxW := m.boxWidth(88)
	innerW := max(24, boxW-6)
	header := m.theme.SectionTitle.Render(truncate(fmt.Sprintf(m.tr.Forms.HelpTitleFmt, Version), innerW))

	rows := m.tr.Forms.HelpRows
	maxR := o.maxRows(m)
	maxScroll := max(0, len(rows)-maxR)
	start := max(0, min(maxScroll, o.scroll))
	end := min(len(rows), start+maxR)

	keyW := min(32, max(14, innerW*38/100))
	descW := max(10, innerW-keyW)
	colKey := lipgloss.NewStyle().Width(keyW).Bold(true)

	var body strings.Builder
	for i := start; i < end; i++ {
		r := rows[i]
		body.WriteString(lipgloss.JoinHorizontal(lipgloss.Top,
			colKey.Render(truncate(r.Key, max(6, keyW-1))),
			m.theme.RowNormal.Render(truncate(r.Desc, descW)),
		))
		body.WriteByte('\n')
	}
	if start > 0 || end < len(rows) {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(rows))))
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}

// ── Backups Manager Overlay ──────────────────────────────────────────────────

type backupsOverlay struct {
	backups []storage.BackupInfo
	cursor  int
}

func (m *Model) openBackupsOverlay() tea.Cmd {
	if m.store == nil {
		m.setStatus(m.tr.Errors.NoStorage, true)
		return nil
	}
	list, err := storage.ListBackups(m.store.Path())
	if err != nil {
		m.setStatus(fmt.Sprintf(m.tr.Status.BackupErr, err), true)
		return nil
	}
	m.openOverlay(&backupsOverlay{backups: list})
	return nil
}

func (m *Model) openEncryptedBackupForm() tea.Cmd {
	if m.store == nil || m.store.Path() == ":memory:" {
		m.setStatus(m.tr.Errors.NoStorage, true)
		return nil
	}
	passIn := newTextInput(m.tr.Forms.PhPassphrase, 128, m.inputWidth(), m.theme.IsDark)
	passIn.EchoMode = textinput.EchoPassword
	passIn.EchoCharacter = '•'

	form := &formOverlay{
		title:  m.tr.Forms.ModalEncBackup,
		fields: []formField{{id: "pass", label: m.tr.Forms.LblPassphrase, input: passIn}},
		onCancel: func(m *Model) {
			m.openBackupsOverlay()
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			pass := strings.TrimSpace(f.value("pass"))
			if pass == "" {
				m.setStatus(m.tr.Errors.PassphraseEmpty, true)
				return f.focusByID("pass")
			}
			outPath, err := storage.BackupEncrypted(m.diary, m.store.Path(), "", pass)
			if err != nil {
				m.setStatus(fmt.Sprintf(m.tr.Status.BackupErr, err), true)
				return nil
			}
			m.setStatus(fmt.Sprintf(m.tr.Status.BackupEncOK, outPath), false)
			return m.openBackupsOverlay()
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (o *backupsOverlay) maxRows(m Model) int {
	return max(5, min(12, m.height-18))
}

func (o *backupsOverlay) headerBlock(m Model) string {
	return m.theme.SectionTitle.Render(m.tr.Forms.ModalBackups)
}

func (o *backupsOverlay) firstRowY(m Model) int {
	return m.overlayBodyStartY(o.headerBlock(m))
}

func (m *Model) applyBackupRestore(target storage.BackupInfo, passphrase string) {
	restored, err := storage.LoadBackupWithPass(target.Path, passphrase)
	if err != nil {
		m.setStatus(fmt.Sprintf(m.tr.Status.RestoreErr, err), true)
		return
	}
	if m.store != nil && m.store.Path() != ":memory:" && storage.FileExists(m.store.Path()) {
		if _, err := m.store.Backup(); err != nil {
			m.setStatus(fmt.Sprintf(m.tr.Status.RestoreBackupErr, err), true)
			return
		}
	}
	msg := fmt.Sprintf(m.tr.Status.Restored, target.Name)
	if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
		cp := restored.Clone()
		if m.focus.hasActiveTimer() {
			cp.ActiveTimer = m.buildTimerState()
		}
		*d = *cp
		return msg, nil
	}) {
		m.overrideLanguage = false
		m.viewYear = m.diary.OperationalYear()
		m.diary.SetViewYear(m.viewYear)
		m.clearSelections()
		m.syncPreferences()
		m.clampCursors()
		m.closeOverlay()
	}
}

func (o *backupsOverlay) openRestoreFlow(m *Model) tea.Cmd {
	if len(o.backups) == 0 || o.cursor >= len(o.backups) {
		return nil
	}
	target := o.backups[o.cursor]
	if target.Encrypted {
		passIn := newTextInput(m.tr.Forms.PhPassphrase, 128, m.inputWidth(), m.theme.IsDark)
		passIn.EchoMode = textinput.EchoPassword
		passIn.EchoCharacter = '•'
		form := &formOverlay{
			title:  target.Name,
			fields: []formField{{id: "pass", label: m.tr.Forms.LblPassphrase, input: passIn}},
			onCancel: func(m *Model) {
				m.openBackupsOverlay()
			},
			onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
				m.applyBackupRestore(target, f.value("pass"))
				return nil
			},
		}
		cmd := form.focusIndex(0)
		m.openOverlay(form)
		return cmd
	}

	doRestore := func(m *Model) tea.Cmd {
		m.applyBackupRestore(target, "")
		return nil
	}
	if m.appCfg.ConfirmDestructive {
		m.openConfirmOverlayWithCancel(
			fmt.Sprintf(m.tr.Confirm.RestoreBkFmt, target.Name),
			doRestore,
			func(m *Model) { m.openBackupsOverlay() },
		)
		return nil
	}
	return doRestore(m)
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
		if m.store != nil {
			if list, err := storage.ListBackups(m.store.Path()); err == nil {
				o.backups = list
				o.cursor = 0
			}
		}
	case "E":
		return m.openEncryptedBackupForm()
	case "enter":
		return o.openRestoreFlow(m)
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
	start, end := visibleWindow(len(o.backups), o.cursor, o.maxRows(*m))
	relRow := msg.Y - o.firstRowY(*m)
	if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
		alreadySel := o.cursor == idx
		o.cursor = idx
		if alreadySel {
			return o.openRestoreFlow(m)
		}
	}
	return nil
}

func (o *backupsOverlay) View(m Model) string {
	boxW := m.boxWidth(78)
	innerW := max(24, boxW-6)
	header := o.headerBlock(m)

	if len(o.backups) == 0 {
		return m.renderOverlayFrame(boxW, header, m.theme.Muted.Render(truncate(m.tr.Stats.NoBackups, innerW)))
	}

	cur := max(0, min(len(o.backups)-1, o.cursor))
	start, end := visibleWindow(len(o.backups), cur, o.maxRows(m))

	dateW := 18
	sizeW := 11
	nameW := max(12, innerW-2-dateW-sizeW)
	if innerW < 46 {
		dateW = 12
		sizeW = 9
		nameW = max(10, innerW-2-dateW-sizeW)
	}

	var body strings.Builder
	for i := start; i < end; i++ {
		bk := o.backups[i]
		sel := i == cur
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		name := bk.Name
		if bk.Encrypted {
			name = "🔒 " + name
		}
		sizeKB := float64(bk.Size) / 1024.0
		tsFmt := "2006-01-02 15:04"
		if dateW < 18 {
			tsFmt = "01-02 15:04"
		}
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(nameW, sel, nil).Render(truncate(name, max(6, nameW-2))),
			m.theme.Cell(dateW, sel, nil).Render(bk.ModTime.Format(tsFmt)),
			m.theme.Cell(sizeW, sel, nil).Render(fmt.Sprintf("%.1f KB", sizeKB)),
		)
		body.WriteString(row)
		body.WriteByte('\n')
	}

	if end < len(o.backups) || start > 0 {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(o.backups))))
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}
