package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/storage"
)

type csvRole int

const (
	csvRoleSkip csvRole = iota
	csvRoleDate
	csvRolePeriod
	csvRoleSubject
	csvRoleGrade
	csvRoleWeight
	csvRoleCategory
	csvRoleComment
	csvRoleDraft
	csvRoleCount
)

type csvMapperOverlay struct {
	table  storage.CSVRawTable
	roles  []csvRole
	cursor int
}

func (m *Model) openCSVMapperOverlay(path string) tea.Cmd {
	tbl, err := storage.ReadCSVRaw(path)
	if err != nil {
		m.setStatus(fmt.Sprintf(m.tr.Status.ImportErr, err), true)
		return nil
	}
	roles := make([]csvRole, len(tbl.Headers))
	if len(roles) >= 2 {
		roles[0] = csvRoleSubject
		roles[1] = csvRoleGrade
	}
	m.openOverlay(&csvMapperOverlay{
		table: tbl,
		roles: roles,
	})
	return nil
}

func (o *csvMapperOverlay) headerBlock(m Model, innerW int) string {
	return m.theme.SectionTitle.Render(truncate(m.tr.CSVMapper.Modal, innerW)) + "\n" +
		m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.CSVMapper.HeaderFmt, o.table.Path), innerW))
}

func (o *csvMapperOverlay) roleLabel(m Model, r csvRole) string {
	switch r {
	case csvRoleDate:
		return m.tr.CSVMapper.ColDate
	case csvRolePeriod:
		return m.tr.CSVMapper.ColPeriod
	case csvRoleSubject:
		return m.tr.CSVMapper.ColSubject
	case csvRoleGrade:
		return m.tr.CSVMapper.ColGrade
	case csvRoleWeight:
		return m.tr.CSVMapper.ColWeight
	case csvRoleCategory:
		return m.tr.CSVMapper.ColCategory
	case csvRoleComment:
		return m.tr.CSVMapper.ColComment
	case csvRoleDraft:
		return m.tr.CSVMapper.ColDraft
	default:
		return m.tr.CSVMapper.ColSkip
	}
}

func (o *csvMapperOverlay) buildMapping() storage.CSVColumnMapping {
	mp := storage.DefaultUnmappedCSV(true)
	for i, r := range o.roles {
		switch r {
		case csvRoleDate:
			mp.Date = i
		case csvRolePeriod:
			mp.Period = i
		case csvRoleSubject:
			mp.Subject = i
		case csvRoleGrade:
			mp.Value = i
		case csvRoleWeight:
			mp.Weight = i
		case csvRoleCategory:
			mp.Category = i
		case csvRoleComment:
			mp.Comment = i
		case csvRoleDraft:
			mp.Draft = i
		}
	}
	return mp
}

func (o *csvMapperOverlay) cycleRole(delta int) {
	if len(o.roles) == 0 || o.cursor < 0 || o.cursor >= len(o.roles) {
		return
	}
	next := csvRole((int(o.roles[o.cursor]) + delta + int(csvRoleCount)) % int(csvRoleCount))
	if next != csvRoleSkip {
		for i := range o.roles {
			if i != o.cursor && o.roles[i] == next {
				o.roles[i] = csvRoleSkip
			}
		}
	}
	o.roles[o.cursor] = next
}

func (o *csvMapperOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc", "q":
		m.closeOverlay()
		m.setStatus(m.tr.Status.Canceled, false)
	case "up", "k":
		if o.cursor > 0 {
			o.cursor--
		}
	case "down", "j":
		if o.cursor < len(o.roles)-1 {
			o.cursor++
		}
	case "left", "h":
		o.cycleRole(-1)
	case "right", "l", "space", " ":
		o.cycleRole(1)
	case "enter":
		mp := o.buildMapping()
		if mp.Subject < 0 || mp.Value < 0 {
			m.setStatus(m.tr.CSVMapper.ErrNeedCols, true)
			return nil
		}
		preview, err := storage.PreviewCSVWithMapping(m.diary, o.table.Path, m.periodFilter, mp, m.defaultWeightForCategory, m.now())
		if err != nil {
			m.setStatus(fmt.Sprintf(m.tr.Status.ImportErr, err), true)
			return nil
		}
		m.openImportPreviewOverlay(preview)
	}
	return nil
}

func (o *csvMapperOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *csvMapperOverlay) SyncTheme(*Model)                  {}
func (o *csvMapperOverlay) Footer(m Model) string             { return m.tr.CSVMapper.Footer }

func (o *csvMapperOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft && msg.Button != tea.MouseRight {
		return nil
	}
	if len(o.roles) == 0 {
		return nil
	}
	innerW := max(24, m.boxWidth(86)-6)
	firstY := m.overlayBodyStartY(o.headerBlock(*m, innerW))
	rel := msg.Y - firstY
	if rel >= 0 && rel < len(o.roles) {
		already := o.cursor == rel
		o.cursor = rel
		if msg.Button == tea.MouseRight {
			o.cycleRole(-1)
		} else if already {
			o.cycleRole(1)
		}
	}
	return nil
}

func (o *csvMapperOverlay) HandleWheel(_ *Model, msg tea.MouseWheelMsg) tea.Cmd {
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < len(o.roles)-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *csvMapperOverlay) View(m Model) string {
	boxW := m.boxWidth(86)
	innerW := max(24, boxW-6)
	header := o.headerBlock(m, innerW)

	var sampleRow []string
	if len(o.table.Rows) > 1 {
		sampleRow = o.table.Rows[1]
	}

	cur := max(0, min(len(o.roles)-1, o.cursor))
	hdrW := min(22, max(12, innerW*32/100))
	roleW := 16
	sampW := max(10, innerW-2-hdrW-roleW)

	var body strings.Builder
	for i, h := range o.table.Headers {
		sel := i == cur
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		r := o.roles[i]
		rStyle := m.theme.Muted
		if r == csvRoleSubject || r == csvRoleGrade {
			rStyle = m.theme.StatusOK
		} else if r != csvRoleSkip {
			rStyle = m.theme.PeriodBadge
		}
		samp := "—"
		if i < len(sampleRow) && strings.TrimSpace(sampleRow[i]) != "" {
			samp = strings.TrimSpace(sampleRow[i])
		}
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(hdrW, sel, nil).Render(truncate(h, max(6, hdrW-2))),
			m.theme.Cell(roleW, sel, &rStyle).Render(truncate("◀ "+o.roleLabel(m, r)+" ▶", roleW-1)),
			m.theme.Cell(sampW, sel, nil).Render(truncate(fmt.Sprintf(m.tr.CSVMapper.RowSample, samp), max(6, sampW-1))),
		)
		body.WriteString(row)
		body.WriteByte('\n')
	}

	return m.renderOverlayFrame(boxW, header, body.String())
}
