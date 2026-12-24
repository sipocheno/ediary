package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/clipboard"
	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/quickcmd"
	"ediary/internal/service"
)

type batchQuickCmdOverlay struct {
	raw     string
	scroll  int
	preview quickcmd.BatchPreview
}

func (m *Model) openBatchQuickCmdOverlay() tea.Cmd {
	ov := &batchQuickCmdOverlay{}
	if clip, err := clipboard.Read(); err == nil && strings.TrimSpace(clip) != "" {
		ov.setText(*m, clip)
	}
	m.openOverlay(ov)
	return nil
}

func (o *batchQuickCmdOverlay) setText(m Model, text string) {
	o.raw = text
	o.scroll = 0
	o.preview = quickcmd.ParseBatch(text, quickcmd.Options{
		GradingScale:      m.diary.ActiveYearConfig().GradingScale,
		Subjects:          m.diary.UniqueSubjects(),
		DefaultExamKind:   m.tr.Nav.DefaultKind,
		WeightForCategory: m.appCfg.DefaultWeightForCategory,
		Now:               m.now(),
		Catalog:           m.tr,
		AllowBareVerb:     true,
	})
}

func (o *batchQuickCmdOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc", "q":
		m.closeOverlay()
	case "up", "k":
		if o.scroll > 0 {
			o.scroll--
		}
	case "down", "j":
		o.scroll++
	case "v", "ctrl+v":
		if clip, err := clipboard.Read(); err == nil {
			o.setText(*m, clip)
		}
	case "enter", "ctrl+s":
		if len(o.preview.ParsedItems) == 0 {
			return nil
		}
		now := m.now()
		count := 0
		ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
			applyOpts := quickcmd.ApplyOptions{Now: now, Catalog: m.tr}
			for _, it := range o.preview.ParsedItems {
				parsed := it.Command
				if parsed.Kind == quickcmd.KindGrade {
					yr, targetP := quickcmd.ResolveTargetPeriod(d, applyOpts)
					if _, err := service.AddGrade(d, domain.GradeInput{
						AcademicYear: yr,
						Subject:      parsed.Subject,
						Value100:     parsed.Value100,
						Weight:       parsed.Weight,
						Period:       targetP,
						Category:     parsed.Category,
						Comment:      parsed.Text,
						Draft:        parsed.Draft,
						Date:         now,
					}, now); err != nil {
						return "", fmt.Errorf("line %d: %w", it.Line, err)
					}
					count++
					continue
				}
				quickcmd.Apply(d, parsed, applyOpts)
				count++
			}
			return fmt.Sprintf("Batch quick-add: %d item(s)", count), nil
		})
		if ok {
			m.closeOverlay()
		}
	}
	return nil
}

func (o *batchQuickCmdOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd             { return nil }
func (o *batchQuickCmdOverlay) HandleClick(*Model, tea.MouseClickMsg) tea.Cmd { return nil }
func (o *batchQuickCmdOverlay) HandleWheel(*Model, tea.MouseWheelMsg) tea.Cmd { return nil }
func (o *batchQuickCmdOverlay) SyncTheme(*Model)                              {}
func (o *batchQuickCmdOverlay) Footer(m Model) string {
	if m.diary.Settings.Language == i18n.LangRU {
		return "v/Ctrl+V: вставить из буфера • Enter/Ctrl+S: сохранить все • Esc: закрыть"
	}
	return "v/Ctrl+V: paste clipboard • Enter/Ctrl+S: apply all • Esc: close"
}

func (o *batchQuickCmdOverlay) View(m Model) string {
	ru := m.diary.Settings.Language == i18n.LangRU
	boxW := m.boxWidth(86)
	innerW := max(28, boxW-6)

	title := "Batch Quick-Add Preview"
	if ru {
		title = "Пакетный ввод (предпросмотр)"
	}
	header := m.theme.SectionTitle.Render(truncate(title, innerW)) + "\n" +
		m.theme.Muted.Render(truncate(fmt.Sprintf("%d OK • %d err", len(o.preview.ParsedItems), len(o.preview.Errors)), innerW))

	var rows []string
	for _, it := range o.preview.ParsedItems {
		line := fmt.Sprintf("  + L%d: %s", it.Line, it.Preview)
		rows = append(rows, m.theme.StatusOK.Render(truncate(line, innerW)))
	}
	for _, er := range o.preview.Errors {
		line := fmt.Sprintf("  ! L%d: %s (%s)", er.Line, er.Raw, er.Message)
		rows = append(rows, m.theme.Urgent.Render(truncate(line, innerW)))
	}
	var body strings.Builder
	if len(rows) == 0 {
		msg := "Copy lines like 'hw Math fri Lab #1' and press v / Ctrl+V."
		if ru {
			msg = "Скопируйте строки (напр. 'hw Физика пт Лаб 1') и нажмите v / Ctrl+V."
		}
		body.WriteString(m.theme.Muted.Render(truncate(msg, innerW)))
	} else {
		maxR := max(6, m.height-m.contentStartY()-12)
		maxScroll := max(0, len(rows)-maxR)
		start := max(0, min(maxScroll, o.scroll))
		end := min(len(rows), start+maxR)
		for i := start; i < end; i++ {
			body.WriteString(rows[i])
			body.WriteByte('\n')
		}
		if len(rows) > maxR {
			body.WriteString(m.theme.Muted.Render(fmt.Sprintf("  %d–%d / %d", start+1, end, len(rows))))
			body.WriteByte('\n')
		}
	}
	footer := m.theme.Muted.Render(truncate(o.Footer(m), innerW))
	return m.renderOverlayFrame(boxW, header, lipgloss.NewStyle().MaxWidth(innerW).Render(body.String())+"\n\n"+footer)
}
