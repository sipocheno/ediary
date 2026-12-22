package tui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"ediary/internal/domain"
	"ediary/internal/storage"
)

type formField struct {
	id        string
	label     string
	input     textinput.Model
	isSubject bool
	isPath    bool
}

// formOverlay is a generic declarative multi-field modal form implementing overlay.
// Supports multi-match cycling autocomplete for subjects, filesystem Tab-completion for path fields,
// and optional onFieldEdit callbacks (used for live category -> weight auto-fill).
type formOverlay struct {
	title       string
	fields      []formField
	focusIdx    int
	suggBase    string
	suggIdx     int
	onCancel    func(m *Model)
	onStep      func(f *formOverlay, prevID, nextID string)
	onFieldEdit func(f *formOverlay, fieldID string)
	onSubmit    func(m *Model, f *formOverlay) tea.Cmd
}

func (m Model) inputWidth() int {
	return max(24, m.boxWidth(74)-10)
}

func newTextInput(placeholder string, charLimit, width int, isDark bool) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.CharLimit = charLimit
	ti.SetWidth(width)
	ti.SetStyles(textinput.DefaultStyles(isDark))
	return ti
}

func (f *formOverlay) indexOf(id string) int {
	for i := range f.fields {
		if f.fields[i].id == id {
			return i
		}
	}
	return -1
}

func (f *formOverlay) value(id string) string {
	if idx := f.indexOf(id); idx >= 0 {
		return f.fields[idx].input.Value()
	}
	return ""
}

func (f *formOverlay) setValue(id, val string) {
	if idx := f.indexOf(id); idx >= 0 {
		f.fields[idx].input.SetValue(val)
	}
}

func (f *formOverlay) resetCompletion() {
	f.suggBase = ""
	f.suggIdx = 0
}

func (f *formOverlay) focusIndex(idx int) tea.Cmd {
	if idx < 0 || idx >= len(f.fields) {
		return nil
	}
	prevID := ""
	if f.focusIdx >= 0 && f.focusIdx < len(f.fields) {
		prevID = f.fields[f.focusIdx].id
		f.fields[f.focusIdx].input.Blur()
	}
	f.focusIdx = idx
	f.resetCompletion()
	if f.onStep != nil {
		f.onStep(f, prevID, f.fields[idx].id)
	}
	return f.fields[idx].input.Focus()
}

func (f *formOverlay) focusByID(id string) tea.Cmd {
	if idx := f.indexOf(id); idx >= 0 {
		return f.focusIndex(idx)
	}
	return nil
}

func pathSuggestions(raw string) []string {
	raw = strings.TrimSpace(raw)
	useTilde := raw == "~" || strings.HasPrefix(raw, "~/") || strings.HasPrefix(raw, `~\`)
	expanded := storage.ExpandUserPath(raw)
	if expanded == "" {
		expanded = "."
	}

	var dir, prefix string
	if raw == "~" || strings.HasSuffix(expanded, string(filepath.Separator)) || strings.HasSuffix(expanded, "/") {
		dir = expanded
		prefix = ""
	} else {
		dir = filepath.Dir(expanded)
		prefix = filepath.Base(expanded)
		if raw == "" || raw == "." {
			dir = "."
			prefix = ""
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	home, _ := os.UserHomeDir()
	lowPref := strings.ToLower(prefix)
	matches := make([]string, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if lowPref == "" && strings.HasPrefix(name, ".") {
			continue
		}
		if lowPref != "" && !strings.HasPrefix(strings.ToLower(name), lowPref) {
			continue
		}
		full := filepath.Join(dir, name)
		if dir == "." && !strings.HasPrefix(raw, "./") && !strings.HasPrefix(raw, `.`+string(filepath.Separator)) {
			full = name
		}
		if useTilde && home != "" && strings.HasPrefix(full, home) {
			rel := strings.TrimPrefix(full, home)
			rel = strings.TrimLeft(rel, `/\`)
			full = "~/" + filepath.ToSlash(rel)
		}
		if e.IsDir() {
			full += string(filepath.Separator)
		}
		matches = append(matches, full)
	}
	slices.Sort(matches)
	return matches
}

func (f *formOverlay) activeCompletions(m Model) []string {
	if f.focusIdx < 0 || f.focusIdx >= len(f.fields) {
		return nil
	}
	fld := f.fields[f.focusIdx]
	base := f.suggBase
	if base == "" {
		base = strings.TrimSpace(fld.input.Value())
	}

	if fld.isSubject {
		if base == "" {
			return nil
		}
		low := strings.ToLower(base)
		var out []string
		for _, subj := range m.diary.UniqueSubjects() {
			if strings.HasPrefix(strings.ToLower(subj), low) {
				out = append(out, subj)
			}
		}
		if len(out) == 1 && strings.EqualFold(out[0], strings.TrimSpace(fld.input.Value())) {
			return nil
		}
		return out
	}

	if fld.isPath {
		return pathSuggestions(base)
	}
	return nil
}

func (f *formOverlay) applyNextCompletion(m Model) bool {
	if f.focusIdx < 0 || f.focusIdx >= len(f.fields) {
		return false
	}
	fld := f.fields[f.focusIdx]
	if !fld.isSubject && !fld.isPath {
		return false
	}
	if f.suggBase == "" {
		f.suggBase = strings.TrimSpace(fld.input.Value())
		f.suggIdx = 0
	}
	matches := f.activeCompletions(m)
	if len(matches) == 0 {
		f.resetCompletion()
		return false
	}
	chosen := matches[f.suggIdx%len(matches)]
	f.fields[f.focusIdx].input.SetValue(chosen)
	f.fields[f.focusIdx].input.CursorEnd()
	f.suggIdx = (f.suggIdx + 1) % len(matches)
	return true
}

func (f *formOverlay) completionHint(m Model) string {
	matches := f.activeCompletions(m)
	if len(matches) == 0 {
		return ""
	}
	idx := f.suggIdx % len(matches)
	if len(matches) == 1 {
		return fmt.Sprintf("→ %s", matches[0])
	}
	return fmt.Sprintf("→ %s (%d/%d)", matches[idx], idx+1, len(matches))
}

func (f *formOverlay) Resize(m *Model) {
	w := m.inputWidth()
	for i := range f.fields {
		f.fields[i].input.SetWidth(w)
	}
}

func (f *formOverlay) headerBlock(m Model, innerW int) string {
	return m.theme.SectionTitle.Render(truncate(f.title, innerW))
}

func (f *formOverlay) renderFieldBlock(m Model, idx int, innerW int, hint string) string {
	fld := f.fields[idx]
	var b strings.Builder
	b.WriteString(m.theme.Muted.Render(truncate(fld.label, innerW)))
	b.WriteByte('\n')
	b.WriteString(fld.input.View())
	if idx == f.focusIdx && (fld.isSubject || fld.isPath) && hint != "" {
		b.WriteByte('\n')
		b.WriteString(m.theme.FilterBadge.Render(truncate(hint, innerW)))
	}
	return b.String()
}

func (f *formOverlay) fieldRowBounds(m Model) []struct{ idx, yStart, yEnd int } {
	boxW := m.boxWidth(74)
	innerW := max(20, boxW-6)
	hint := f.completionHint(m)
	start, end := formFieldWindow(len(f.fields), f.focusIdx, f.maxVisibleFields(m))

	y := m.overlayBodyStartY(f.headerBlock(m, innerW))
	out := make([]struct{ idx, yStart, yEnd int }, 0, end-start)
	for i := start; i < end; i++ {
		block := f.renderFieldBlock(m, i, innerW, hint)
		h := strings.Count(block, "\n") + 1
		out = append(out, struct{ idx, yStart, yEnd int }{idx: i, yStart: y, yEnd: y + h})
		y += h + 1
	}
	return out
}

func (f *formOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		if f.onCancel != nil {
			f.onCancel(m)
		} else {
			m.closeOverlay()
		}
		m.setStatus(m.tr.Status.Canceled, false)
		return nil

	case "ctrl+e":
		if f.applyNextCompletion(*m) {
			return nil
		}

	case "right":
		if f.focusIdx >= 0 && f.focusIdx < len(f.fields) {
			fld := f.fields[f.focusIdx]
			if fld.isSubject || fld.isPath {
				curRunes := len([]rune(fld.input.Value()))
				if fld.input.Position() >= curRunes && f.applyNextCompletion(*m) {
					return nil
				}
			}
		}

	case "tab":
		if len(f.fields) == 1 && f.fields[0].isPath {
			if f.applyNextCompletion(*m) {
				return nil
			}
		}
		if len(f.fields) > 1 {
			return f.focusIndex((f.focusIdx + 1) % len(f.fields))
		}
		return nil

	case "down":
		if len(f.fields) > 1 {
			return f.focusIndex((f.focusIdx + 1) % len(f.fields))
		}
		return nil

	case "shift+tab", "up":
		if len(f.fields) > 1 {
			return f.focusIndex((f.focusIdx + len(f.fields) - 1) % len(f.fields))
		}
		return nil

	case "enter":
		if f.focusIdx+1 < len(f.fields) {
			return f.focusIndex(f.focusIdx + 1)
		}
		if f.onSubmit != nil {
			return f.onSubmit(m, f)
		}
		return nil

	case "ctrl+s":
		if f.onSubmit != nil {
			return f.onSubmit(m, f)
		}
		return nil
	}

	if f.focusIdx >= 0 && f.focusIdx < len(f.fields) {
		before := f.fields[f.focusIdx].input.Value()
		var cmd tea.Cmd
		f.fields[f.focusIdx].input, cmd = f.fields[f.focusIdx].input.Update(msg)
		if f.fields[f.focusIdx].input.Value() != before {
			f.resetCompletion()
			if f.onFieldEdit != nil {
				f.onFieldEdit(f, f.fields[f.focusIdx].id)
			}
		}
		return cmd
	}
	return nil
}

func (f *formOverlay) UpdateMsg(_ *Model, msg tea.Msg) tea.Cmd {
	if f.focusIdx >= 0 && f.focusIdx < len(f.fields) {
		var cmd tea.Cmd
		f.fields[f.focusIdx].input, cmd = f.fields[f.focusIdx].input.Update(msg)
		return cmd
	}
	return nil
}

func (f *formOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	for _, b := range f.fieldRowBounds(*m) {
		if msg.Y >= b.yStart && msg.Y < b.yEnd {
			return f.focusIndex(b.idx)
		}
	}
	return nil
}

func (f *formOverlay) HandleWheel(_ *Model, msg tea.MouseWheelMsg) tea.Cmd {
	if len(f.fields) <= 1 {
		return nil
	}
	switch msg.Button {
	case tea.MouseWheelUp:
		if f.focusIdx > 0 {
			return f.focusIndex(f.focusIdx - 1)
		}
	case tea.MouseWheelDown:
		if f.focusIdx < len(f.fields)-1 {
			return f.focusIndex(f.focusIdx + 1)
		}
	}
	return nil
}

func (f *formOverlay) Footer(m Model) string { return m.tr.Footers.Modal }

func (f *formOverlay) SyncTheme(m *Model) {
	for i := range f.fields {
		f.fields[i].input.SetStyles(textinput.DefaultStyles(m.theme.IsDark))
	}
}

func (f *formOverlay) maxVisibleFields(m Model) int {
	avail := m.height - m.contentStartY() - 10
	return max(2, avail/3)
}

func formFieldWindow(total, cursor, maxFields int) (int, int) {
	if maxFields < 2 {
		maxFields = 2
	}
	if total <= maxFields {
		return 0, total
	}
	start := cursor - maxFields/2
	if start < 0 {
		start = 0
	}
	end := start + maxFields
	if end > total {
		end = total
		start = end - maxFields
	}
	return start, end
}

func (f *formOverlay) View(m Model) string {
	boxW := m.boxWidth(74)
	innerW := max(20, boxW-6)
	header := f.headerBlock(m, innerW)
	hint := f.completionHint(m)

	start, end := formFieldWindow(len(f.fields), f.focusIdx, f.maxVisibleFields(m))

	var body strings.Builder
	for i := start; i < end; i++ {
		body.WriteString(f.renderFieldBlock(m, i, innerW, hint))
		body.WriteString("\n\n")
	}
	if start > 0 || end < len(f.fields) {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(f.fields))))
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}

func parseYesNo(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "yes" || s == "y" || s == "да" || s == "д" || s == "1" || s == "!" || s == "+" || s == "~" || s == "true"
}

func parseDecimal(s string) (float64, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", ".")
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, strconv.ErrSyntax
	}
	return v, nil
}

func formatPeriodWeights(yc domain.YearConfig) string {
	n := yc.PeriodCount()
	parts := make([]string, n)
	for i := range n {
		parts[i] = domain.FormatWeight(yc.PeriodWeight(i + 1))
	}
	return strings.Join(parts, ", ")
}

func parsePeriodWeights(raw string, count int) ([4]float64, bool) {
	out := [4]float64{1, 1, 1, 1}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out, true
	}
	tokens := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t'
	})
	if len(tokens) != count {
		return out, false
	}
	for i, tok := range tokens {
		v, err := parseDecimal(tok)
		if err != nil || v < domain.MinWeight || v > domain.MaxWeight {
			return out, false
		}
		out[i] = domain.NormalizeWeight(v)
	}
	return out, true
}

func formatCategoryRubricWeights(cw map[string]float64) string {
	if len(cw) == 0 {
		return ""
	}
	var parts []string
	for _, cat := range domain.AllGradeCategories {
		if v, ok := cw[cat]; ok && v > 0 {
			parts = append(parts, fmt.Sprintf("%s:%s", cat, strconv.FormatFloat(v, 'f', -1, 64)))
		}
	}
	return strings.Join(parts, ", ")
}

func parseCategoryRubricWeights(raw string) (map[string]float64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, true
	}
	out := make(map[string]float64)
	tokens := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';'
	})
	for _, tok := range tokens {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		parts := strings.SplitN(tok, ":", 2)
		if len(parts) != 2 {
			parts = strings.SplitN(tok, "=", 2)
		}
		if len(parts) != 2 {
			return nil, false
		}
		cat := domain.NormalizeGradeCategory(parts[0])
		valStr := strings.TrimSuffix(strings.TrimSpace(parts[1]), "%")
		v, err := parseDecimal(valStr)
		if cat == domain.GradeCatNone || err != nil || v <= 0 || v > 1000 {
			return nil, false
		}
		out[cat] = math.Round(v*100) / 100
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}
