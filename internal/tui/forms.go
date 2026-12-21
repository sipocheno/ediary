package tui

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/quickcmd"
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

// pathSuggestions completes filesystem paths while preserving "~", "~/", and "~\" prefixes (Bug #31 fix).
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
		h := lipgloss.Height(block)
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
	return strconv.ParseFloat(s, 64)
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

// ── 1. Grade Form (with live auto-weight, case normalization & frozen guard) ─

func (m *Model) openGradeForm(existing *domain.Grade) tea.Cmd {
	return m.openGradeFormFor(existing, "", false)
}

func (m *Model) openGradeFormFor(existing *domain.Grade, prefillSubj string, returnToCard bool) tea.Cmd {
	now := m.now()
	w, dark := m.inputWidth(), m.theme.IsDark
	yc := m.diary.ActiveYearConfig()
	scale := yc.GradingScale
	maxP := yc.PeriodCount()

	subj := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	val := newTextInput(fmt.Sprintf(m.tr.Forms.PhGradeFmt, domain.FormatScaleRange(scale)), 12, w, dark)
	cat := newTextInput(m.tr.Grades.PhCategory, 20, w, dark)
	weight := newTextInput(m.tr.Forms.PhWeight, 5, w, dark)
	period := newTextInput(fmt.Sprintf(m.tr.Forms.PhPeriodFmt, maxP), 1, w, dark)
	dateIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	comm := newTextInput(m.tr.Forms.PhComment, 140, w, dark)
	draft := newTextInput(m.tr.Forms.PhDraft, 5, w, dark)

	title := m.tr.Forms.ModalAddGrade
	editID := 0
	startFocus := 0
	weightAutoFilled := existing == nil
	if existing != nil {
		title = m.tr.Forms.ModalEditGrade
		editID = existing.ID
		subj.SetValue(existing.Subject)
		val.SetValue(domain.FormatGradeValue(existing.Value100, scale))
		cat.SetValue(existing.Category)
		weight.SetValue(domain.FormatWeight(existing.Weight))
		period.SetValue(strconv.Itoa(existing.Period))
		dateIn.SetValue(existing.Date.Format("2006-01-02"))
		comm.SetValue(existing.Comment)
		if existing.Draft {
			draft.SetValue(m.tr.Nav.YesWord)
		} else {
			draft.SetValue(m.tr.Nav.NoWord)
		}
	} else {
		if strings.TrimSpace(prefillSubj) != "" {
			subj.SetValue(prefillSubj)
			startFocus = 1
		}
		defaultP := m.periodFilter
		if defaultP < 1 || defaultP > maxP {
			defaultP = m.diary.PeriodForDate(m.diary.ActiveYear(), now)
		}
		period.SetValue(strconv.Itoa(defaultP))
		dateIn.SetValue(now.Format("2006-01-02"))
		draft.SetValue(m.tr.Nav.NoWord)
	}

	form := &formOverlay{
		title: title,
		fields: []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "value", label: fmt.Sprintf(m.tr.Forms.LblGradeValFmt, domain.FormatScaleRange(scale)), input: val},
			{id: "category", label: m.tr.Grades.LblCategory, input: cat},
			{id: "weight", label: m.tr.Forms.LblWeight, input: weight},
			{id: "period", label: fmt.Sprintf(m.tr.Forms.LblPeriodFmt, maxP), input: period},
			{id: "date", label: m.tr.Forms.LblDate, input: dateIn},
			{id: "comment", label: m.tr.Forms.LblComment, input: comm},
			{id: "draft", label: m.tr.Forms.LblDraft, input: draft},
		},
		onCancel: func(m *Model) {
			if returnToCard && prefillSubj != "" {
				m.openSubjectCardOverlay(prefillSubj)
			} else {
				m.closeOverlay()
			}
		},
		// Bug #26 fix: track manual vs auto-filled weight so changing category updates auto-filled weight cleanly.
		onFieldEdit: func(f *formOverlay, fieldID string) {
			switch fieldID {
			case "weight":
				weightAutoFilled = strings.TrimSpace(f.value("weight")) == ""
			case "category":
				if weightAutoFilled || strings.TrimSpace(f.value("weight")) == "" {
					if defW := m.defaultWeightForCategory(f.value("category")); defW > 0 {
						f.setValue("weight", domain.FormatWeight(defW))
						weightAutoFilled = true
					} else if weightAutoFilled {
						f.setValue("weight", "")
					}
				}
			}
		},
		onStep: func(f *formOverlay, prevID, nextID string) {
			if prevID == "category" && nextID == "weight" && (weightAutoFilled || strings.TrimSpace(f.value("weight")) == "") {
				if defW := m.defaultWeightForCategory(f.value("category")); defW > 0 {
					f.setValue("weight", domain.FormatWeight(defW))
					weightAutoFilled = true
				}
			}
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			yc := m.diary.ActiveYearConfig()
			scale := yc.GradingScale
			maxP := yc.PeriodCount()

			// Bug #25 fix: normalize subject casing against existing subjects.
			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			if subject == "" {
				m.setStatus(m.tr.Errors.SubjectEmpty, true)
				return f.focusByID("subject")
			}
			parsedVal100, okVal := domain.ParseGradeValue(f.value("value"), scale)
			if !okVal {
				m.setStatus(fmt.Sprintf(m.tr.Errors.GradeRangeFmt, domain.FormatScaleRange(scale)), true)
				return f.focusByID("value")
			}
			rawCat := strings.TrimSpace(f.value("category"))
			category := domain.NormalizeGradeCategory(rawCat)
			if rawCat != "" && category == domain.GradeCatNone &&
				!strings.EqualFold(rawCat, "none") && !strings.EqualFold(rawCat, "нет") &&
				rawCat != "-" && rawCat != "—" {
				m.setStatus(m.tr.Errors.CategoryInvalid, true)
				return f.focusByID("category")
			}
			wVal := 1.0
			if rawW := strings.TrimSpace(f.value("weight")); rawW == "" {
				if defW := m.defaultWeightForCategory(category); defW > 0 {
					wVal = defW
				}
			} else {
				var errW error
				wVal, errW = parseDecimal(rawW)
				if errW != nil || wVal < domain.MinWeight || wVal > domain.MaxWeight {
					m.setStatus(m.tr.Errors.WeightRange, true)
					return f.focusByID("weight")
				}
			}
			pVal, errP := strconv.Atoi(strings.TrimSpace(f.value("period")))
			if errP != nil || pVal < 1 || pVal > maxP {
				m.setStatus(fmt.Sprintf(m.tr.Errors.PeriodRange, maxP), true)
				return f.focusByID("period")
			}
			// Bug #28 fix: prevent silently recording/editing a grade inside a frozen period.
			if m.diary.IsPeriodFrozen(pVal) {
				m.setStatus(fmt.Sprintf(m.tr.Grades.ErrFrozenPeriod, m.tr.PeriodLabel(pVal, yc.PeriodMode)), true)
				return f.focusByID("period")
			}
			gradeDate := now
			if ds := strings.TrimSpace(f.value("date")); ds != "" {
				parsed, err := time.ParseInLocation("2006-01-02", ds, time.Local)
				if err != nil {
					m.setStatus(m.tr.Errors.DateFormat, true)
					return f.focusByID("date")
				}
				gradeDate = parsed
			}

			in := domain.GradeInput{
				Subject:  subject,
				Value100: parsedVal100,
				Weight:   wVal,
				Period:   pVal,
				Category: category,
				Comment:  strings.TrimSpace(f.value("comment")),
				Draft:    parseYesNo(f.value("draft")),
				Date:     gradeDate,
			}

			var targetID int
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					targetID = editID
					if !d.UpdateGradeByID(targetID, in, now) {
						return "", errRecordNotFound
					}
					return m.tr.Grades.StatusUpdated, nil
				}
				targetID = d.AddGrade(in, now)
				return fmt.Sprintf(m.tr.Grades.StatusAdded, domain.FormatGradeValue(parsedVal100, scale), domain.FormatWeight(wVal), subject), nil
			})
			var hookCmd tea.Cmd
			if ok {
				m.selectEntryByID(false, targetID)
				if editID == 0 {
					hookCmd = m.fireEventHook("grade_added", subject, domain.FormatGradeValue(parsedVal100, scale))
				}
			}
			if returnToCard {
				return tea.Batch(hookCmd, m.openSubjectCardOverlay(subject))
			}
			m.closeOverlay()
			return hookCmd
		},
	}

	cmd := form.focusIndex(startFocus)
	m.openOverlay(form)
	return cmd
}

// ── 2. Dedicated Remark (!) Form ─────────────────────────────────────────────

func (m *Model) openRemarkForm(existing *domain.Remark, returnToRemarks bool) tea.Cmd {
	return m.openRemarkFormFor(existing, "", returnToRemarks, false)
}

func (m *Model) openRemarkFormFor(existing *domain.Remark, prefillSubj string, returnToRemarks, returnToCard bool) tea.Cmd {
	now := m.now()
	w, dark := m.inputWidth(), m.theme.IsDark
	yc := m.diary.ActiveYearConfig()
	maxP := yc.PeriodCount()

	subj := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	period := newTextInput(fmt.Sprintf(m.tr.Forms.PhPeriodFmt, maxP), 1, w, dark)
	dateIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	textIn := newTextInput(m.tr.Forms.PhRemarkText, 140, w, dark)
	resIn := newTextInput(m.tr.Forms.PhRemarkResolved, 5, w, dark)

	title := m.tr.Grades.ModalAddRemark
	editID := 0
	startFocus := 0
	var fields []formField
	if existing != nil {
		title = m.tr.Grades.ModalEditRemark
		editID = existing.ID
		subj.SetValue(existing.Subject)
		period.SetValue(strconv.Itoa(existing.Period))
		dateIn.SetValue(existing.Date.Format("2006-01-02"))
		textIn.SetValue(existing.Text)
		if existing.Resolved {
			resIn.SetValue(m.tr.Nav.YesWord)
		} else {
			resIn.SetValue(m.tr.Nav.NoWord)
		}
		fields = []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "period", label: fmt.Sprintf(m.tr.Forms.LblPeriodFmt, maxP), input: period},
			{id: "date", label: m.tr.Forms.LblDate, input: dateIn},
			{id: "text", label: m.tr.Forms.LblRemarkText, input: textIn},
			{id: "resolved", label: m.tr.Forms.LblRemarkResolved, input: resIn},
		}
	} else {
		if strings.TrimSpace(prefillSubj) != "" {
			subj.SetValue(prefillSubj)
			startFocus = 3
		} else if curSubj := m.currentSelectedSubject(); curSubj != "" {
			subj.SetValue(curSubj)
		}
		defaultP := m.periodFilter
		if defaultP < 1 || defaultP > maxP {
			defaultP = m.diary.PeriodForDate(m.diary.ActiveYear(), now)
		}
		period.SetValue(strconv.Itoa(defaultP))
		dateIn.SetValue(now.Format("2006-01-02"))
		fields = []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "period", label: fmt.Sprintf(m.tr.Forms.LblPeriodFmt, maxP), input: period},
			{id: "date", label: m.tr.Forms.LblDate, input: dateIn},
			{id: "text", label: m.tr.Forms.LblRemarkText, input: textIn},
		}
	}

	form := &formOverlay{
		title:  title,
		fields: fields,
		onCancel: func(m *Model) {
			switch {
			case returnToCard && prefillSubj != "":
				m.openSubjectCardOverlay(prefillSubj)
			case returnToRemarks:
				m.openRemarksOverlay(editID)
			default:
				m.closeOverlay()
			}
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			maxP := m.diary.ActiveYearConfig().PeriodCount()

			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			if subject == "" {
				m.setStatus(m.tr.Errors.SubjectEmpty, true)
				return f.focusByID("subject")
			}
			pVal, errP := strconv.Atoi(strings.TrimSpace(f.value("period")))
			if errP != nil || pVal < 1 || pVal > maxP {
				m.setStatus(fmt.Sprintf(m.tr.Errors.PeriodRange, maxP), true)
				return f.focusByID("period")
			}
			remDate := now
			if ds := strings.TrimSpace(f.value("date")); ds != "" {
				parsed, err := time.ParseInLocation("2006-01-02", ds, time.Local)
				if err != nil {
					m.setStatus(m.tr.Errors.DateFormat, true)
					return f.focusByID("date")
				}
				remDate = parsed
			}
			text := strings.TrimSpace(f.value("text"))
			if text == "" {
				m.setStatus(m.tr.Errors.RemarkText, true)
				return f.focusByID("text")
			}

			in := domain.RemarkInput{
				Subject:  subject,
				Period:   pVal,
				Text:     text,
				Resolved: editID > 0 && parseYesNo(f.value("resolved")),
				Date:     remDate,
			}
			var targetID int
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					targetID = editID
					if !d.UpdateRemarkByID(targetID, in, now) {
						return "", errRecordNotFound
					}
					return m.tr.Grades.StatusRemarkUpdated, nil
				}
				targetID = d.AddRemark(in, now)
				return fmt.Sprintf(m.tr.Grades.StatusRemarkAdded, subject), nil
			})

			switch {
			case returnToCard:
				return m.openSubjectCardOverlay(subject)
			case returnToRemarks:
				if ok {
					m.openRemarksOverlay(targetID)
				} else {
					m.openRemarksOverlay(0)
				}
			default:
				if ok {
					m.selectEntryByID(true, targetID)
				}
				m.closeOverlay()
			}
			return nil
		},
	}

	cmd := form.focusIndex(startFocus)
	m.openOverlay(form)
	return cmd
}

// ── 3. Homework Form (with est_minutes, tags & link) ─────────────────────────

func (m *Model) openHWForm(existing *domain.Homework) tea.Cmd {
	return m.openHWFormFor(existing, "", false)
}

func (m *Model) openHWFormFor(existing *domain.Homework, prefillSubj string, returnToCard bool) tea.Cmd {
	now := m.now()
	w, dark := m.inputWidth(), m.theme.IsDark

	subj := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	task := newTextInput(m.tr.Forms.PhTask, 120, w, dark)
	due := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	prio := newTextInput(m.tr.Forms.PhYesNo, 5, w, dark)
	rec := newTextInput(m.tr.Homework.PhRecurrence, 16, w, dark)
	est := newTextInput(m.tr.Homework.PhEstMin, 4, w, dark)
	tagsIn := newTextInput(m.tr.Homework.PhTags, 60, w, dark)
	linkIn := newTextInput(m.tr.Homework.PhLink, 240, w, dark)

	title := m.tr.Forms.ModalAddHW
	editID := 0
	startFocus := 0
	if existing != nil {
		title = m.tr.Forms.ModalEditHW
		editID = existing.ID
		subj.SetValue(existing.Subject)
		task.SetValue(existing.Task)
		due.SetValue(existing.DueDate)
		if existing.Priority {
			prio.SetValue(m.tr.Nav.YesWord)
		} else {
			prio.SetValue(m.tr.Nav.NoWord)
		}
		rec.SetValue(existing.Recurrence)
		if existing.EstMinutes > 0 {
			est.SetValue(strconv.Itoa(existing.EstMinutes))
		}
		if len(existing.Tags) > 0 {
			tagged := make([]string, len(existing.Tags))
			for i, tg := range existing.Tags {
				tagged[i] = "#" + tg
			}
			tagsIn.SetValue(strings.Join(tagged, " "))
		}
		linkIn.SetValue(existing.Link)
	} else {
		if strings.TrimSpace(prefillSubj) != "" {
			subj.SetValue(prefillSubj)
			startFocus = 1
		}
		due.SetValue(now.AddDate(0, 0, 1).Format("2006-01-02"))
		prio.SetValue(m.tr.Nav.NoWord)
	}

	form := &formOverlay{
		title: title,
		fields: []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "task", label: m.tr.Forms.LblTask, input: task},
			{id: "due", label: m.tr.Forms.LblDueDate, input: due},
			{id: "priority", label: m.tr.Forms.LblPriority, input: prio},
			{id: "recurrence", label: m.tr.Homework.LblRecurrence, input: rec},
			{id: "est", label: m.tr.Homework.LblEstMin, input: est},
			{id: "tags", label: m.tr.Homework.LblTags, input: tagsIn},
			{id: "link", label: m.tr.Homework.LblLink, input: linkIn},
		},
		onCancel: func(m *Model) {
			if returnToCard && prefillSubj != "" {
				m.openSubjectCardOverlay(prefillSubj)
			} else {
				m.closeOverlay()
			}
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			taskText := strings.TrimSpace(f.value("task"))
			dueStr := strings.TrimSpace(f.value("due"))
			rawRec := strings.TrimSpace(f.value("recurrence"))
			recVal := domain.NormalizeRecurrence(rawRec)

			if subject == "" {
				m.setStatus(m.tr.Errors.HWFields, true)
				return f.focusByID("subject")
			}
			if taskText == "" {
				m.setStatus(m.tr.Errors.HWFields, true)
				return f.focusByID("task")
			}
			if dueStr == "" {
				dueStr = now.AddDate(0, 0, 1).Format("2006-01-02")
			} else if _, err := time.Parse("2006-01-02", dueStr); err != nil {
				m.setStatus(m.tr.Errors.DateFormat, true)
				return f.focusByID("due")
			}
			if rawRec != "" && recVal == domain.RecurrenceNone &&
				!strings.EqualFold(rawRec, "none") && !strings.EqualFold(rawRec, "нет") {
				m.setStatus(m.tr.Homework.ErrRecurrence, true)
				return f.focusByID("recurrence")
			}
			estMin := 0
			if rawEst := strings.TrimSpace(f.value("est")); rawEst != "" {
				v, err := strconv.Atoi(rawEst)
				if err != nil || v < 0 || v > 1440 {
					m.setStatus(m.tr.Homework.ErrEstMin, true)
					return f.focusByID("est")
				}
				estMin = v
			}
			rawTags := strings.FieldsFunc(f.value("tags"), func(r rune) bool {
				return r == ' ' || r == ',' || r == ';' || r == '\t'
			})

			in := domain.HomeworkInput{
				Subject:    subject,
				Task:       taskText,
				DueDate:    dueStr,
				Priority:   parseYesNo(f.value("priority")),
				Recurrence: recVal,
				EstMinutes: estMin,
				Tags:       domain.NormalizeTags(rawTags),
				Link:       strings.TrimSpace(f.value("link")),
			}
			var targetID int
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					targetID = editID
					if !d.UpdateHomeworkByID(targetID, in, now) {
						return "", errRecordNotFound
					}
					return m.tr.Homework.StatusUpdated, nil
				}
				targetID = d.AddHomework(in, now)
				return fmt.Sprintf(m.tr.Homework.StatusAdded, subject), nil
			})
			if ok {
				m.selectHWByID(targetID)
			}
			if returnToCard {
				return m.openSubjectCardOverlay(subject)
			}
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(startFocus)
	m.openOverlay(form)
	return cmd
}

// ── 4. Exam Form ─────────────────────────────────────────────────────────────

func (m *Model) openExamForm(existing *domain.Exam) tea.Cmd {
	now := m.now()
	w, dark := m.inputWidth(), m.theme.IsDark

	subj := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	titleIn := newTextInput(m.tr.Forms.PhExamTitle, 80, w, dark)
	kind := newTextInput(m.tr.Forms.PhExamKind, 24, w, dark)
	dateIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	room := newTextInput(m.tr.Forms.PhRoom, 15, w, dark)
	notes := newTextInput(m.tr.Forms.PhExamNotes, 100, w, dark)

	title := m.tr.Forms.ModalAddExam
	editID := 0
	if existing != nil {
		title = m.tr.Forms.ModalEditExam
		editID = existing.ID
		subj.SetValue(existing.Subject)
		titleIn.SetValue(existing.Title)
		kind.SetValue(existing.Kind)
		dateIn.SetValue(existing.Date)
		room.SetValue(existing.Room)
		notes.SetValue(existing.Notes)
	} else {
		kind.SetValue(m.tr.Nav.DefaultKind)
		dateIn.SetValue(now.AddDate(0, 0, 7).Format("2006-01-02"))
	}

	form := &formOverlay{
		title: title,
		fields: []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "title", label: m.tr.Forms.LblExamTitle, input: titleIn},
			{id: "kind", label: m.tr.Forms.LblExamKind, input: kind},
			{id: "date", label: m.tr.Forms.LblDate, input: dateIn},
			{id: "room", label: m.tr.Forms.LblRoom, input: room},
			{id: "notes", label: m.tr.Forms.LblExamNotes, input: notes},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			exTitle := strings.TrimSpace(f.value("title"))
			dateStr := strings.TrimSpace(f.value("date"))

			if subject == "" {
				m.setStatus(m.tr.Errors.ExamFields, true)
				return f.focusByID("subject")
			}
			if exTitle == "" {
				m.setStatus(m.tr.Errors.ExamFields, true)
				return f.focusByID("title")
			}
			if _, err := time.Parse("2006-01-02", dateStr); err != nil {
				m.setStatus(m.tr.Errors.DateFormat, true)
				return f.focusByID("date")
			}

			in := domain.ExamInput{
				Subject: subject,
				Title:   exTitle,
				Kind:    strings.TrimSpace(f.value("kind")),
				Date:    dateStr,
				Room:    strings.TrimSpace(f.value("room")),
				Notes:   strings.TrimSpace(f.value("notes")),
			}
			var targetID int
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					targetID = editID
					if !d.UpdateExamByID(targetID, in, now) {
						return "", errRecordNotFound
					}
					return m.tr.Status.ExamUpdated, nil
				}
				targetID = d.AddExam(in, now)
				return fmt.Sprintf(m.tr.Status.ExamAdded, exTitle, dateStr), nil
			})
			if ok {
				m.selectExamByID(targetID)
			}
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

// ── 5. Lesson, Copy-Day & Single-Date Override Schedule Forms ────────────────

func (m *Model) openLessonForm(existing *domain.Lesson) tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark

	start := newTextInput(m.tr.Forms.PhStartTime, 5, w, dark)
	subj := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	room := newTextInput(m.tr.Forms.PhRoom, 15, w, dark)
	parity := newTextInput(m.tr.Schedule.PhWeekParity, 16, w, dark)

	title := fmt.Sprintf(m.tr.Forms.ModalAddLesson, m.tr.Nav.Weekdays[m.dayCursor])
	editID := 0
	day := m.dayCursor
	if existing != nil {
		title = fmt.Sprintf(m.tr.Forms.ModalEditLesson, m.tr.Nav.Weekdays[m.dayCursor])
		editID = existing.ID
		day = existing.Day
		start.SetValue(existing.StartTime)
		subj.SetValue(existing.Subject)
		room.SetValue(existing.Room)
		parity.SetValue(strconv.Itoa(existing.WeekParity))
	} else {
		start.SetValue("08:30")
		parity.SetValue(strconv.Itoa(m.scheduleWeek))
	}

	form := &formOverlay{
		title: title,
		fields: []formField{
			{id: "start", label: m.tr.Forms.LblStartTime, input: start},
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "room", label: m.tr.Forms.LblRoom, input: room},
			{id: "parity", label: m.tr.Schedule.LblWeekParity, input: parity},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			startStr := strings.TrimSpace(f.value("start"))
			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			parityVal, okParity := quickcmd.ParseWeekParity(f.value("parity"))

			if _, err := time.Parse("15:04", startStr); err != nil {
				m.setStatus(m.tr.Errors.TimeFormat, true)
				return f.focusByID("start")
			}
			if subject == "" {
				m.setStatus(m.tr.Errors.SubjectEmpty, true)
				return f.focusByID("subject")
			}
			if !okParity {
				m.setStatus(m.tr.Schedule.ErrWeekParity, true)
				return f.focusByID("parity")
			}

			in := domain.LessonInput{
				Day:        day,
				StartTime:  startStr,
				Subject:    subject,
				Room:       strings.TrimSpace(f.value("room")),
				WeekParity: parityVal,
			}
			var targetID int
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					targetID = editID
					if !d.UpdateLessonByID(targetID, in, now) {
						return "", errRecordNotFound
					}
					return m.tr.Schedule.StatusUpdated, nil
				}
				targetID = d.AddLesson(in, now)
				return fmt.Sprintf(m.tr.Schedule.StatusAdded, subject, m.tr.Nav.Weekdays[day]), nil
			})
			if ok {
				m.selectLessonByID(targetID)
			}
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openScheduleOverrideForm(selected *domain.Lesson) tea.Cmd {
	now := m.now()
	w, dark := m.inputWidth(), m.theme.IsDark

	dateIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	dateIn.SetValue(now.In(time.Local).Format("2006-01-02"))
	cancIn := newTextInput(m.tr.Forms.PhYesNo, 5, w, dark)
	cancIn.SetValue(m.tr.Nav.NoWord)
	startIn := newTextInput(m.tr.Forms.PhStartTime, 5, w, dark)
	subjIn := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	roomIn := newTextInput(m.tr.Forms.PhRoom, 15, w, dark)
	notesIn := newTextInput(m.tr.Schedule.PhOvNotes, 80, w, dark)

	lessonID := 0
	if selected != nil {
		lessonID = selected.ID
		startIn.SetValue(selected.StartTime)
		subjIn.SetValue(selected.Subject)
		roomIn.SetValue(selected.Room)
	} else {
		startIn.SetValue("08:30")
	}

	form := &formOverlay{
		title: m.tr.Schedule.ModalOverride,
		fields: []formField{
			{id: "date", label: m.tr.Schedule.LblOvDate, input: dateIn},
			{id: "canceled", label: m.tr.Schedule.LblOvCanceled, input: cancIn},
			{id: "start", label: m.tr.Forms.LblStartTime, input: startIn},
			{id: "subject", label: m.tr.Forms.LblSubject, input: subjIn, isSubject: true},
			{id: "room", label: m.tr.Forms.LblRoom, input: roomIn},
			{id: "notes", label: m.tr.Schedule.LblOvNotes, input: notesIn},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			dateStr := strings.TrimSpace(f.value("date"))
			if _, err := time.Parse("2006-01-02", dateStr); err != nil {
				m.setStatus(m.tr.Errors.DateFormat, true)
				return f.focusByID("date")
			}
			canceled := parseYesNo(f.value("canceled"))
			startStr := strings.TrimSpace(f.value("start"))
			if !canceled && startStr != "" {
				if _, err := time.Parse("15:04", startStr); err != nil {
					m.setStatus(m.tr.Errors.TimeFormat, true)
					return f.focusByID("start")
				}
			}
			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			if lessonID == 0 && (canceled || subject == "" || startStr == "") {
				m.setStatus(m.tr.Errors.SubjectEmpty, true)
				return f.focusByID("subject")
			}
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				id := d.AddScheduleOverride(domain.ScheduleOverrideInput{
					Date:      dateStr,
					LessonID:  lessonID,
					Canceled:  canceled,
					StartTime: startStr,
					Subject:   subject,
					Room:      strings.TrimSpace(f.value("room")),
					Notes:     strings.TrimSpace(f.value("notes")),
				}, m.now())
				if id == 0 {
					return "", errNoOpMutation
				}
				return fmt.Sprintf(m.tr.Schedule.StatusOvSaved, dateStr), nil
			})
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openCopyDayForm(fromDay int) tea.Cmd {
	targetIn := newTextInput(m.tr.Schedule.PhTargetDay, 20, m.inputWidth(), m.theme.IsDark)
	nextDay := (fromDay + 1) % domain.WeekdayCount
	targetIn.SetValue(strconv.Itoa(nextDay + 1))

	form := &formOverlay{
		title: fmt.Sprintf(m.tr.Schedule.ModalCopyDay, m.tr.Nav.Weekdays[fromDay]),
		fields: []formField{
			{id: "day", label: m.tr.Schedule.LblTargetDay, input: targetIn},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			toDay, ok := quickcmd.ParseWeekday(f.value("day"))
			if !ok || toDay == fromDay {
				m.setStatus(m.tr.Schedule.ErrTargetDay, true)
				return f.focusByID("day")
			}
			now := m.now()
			var noOp bool
			updated := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				added := d.CopyDaySchedule(fromDay, toDay, now)
				if added == 0 {
					noOp = true
					return "", errNoOpMutation
				}
				return fmt.Sprintf(m.tr.Schedule.StatusDayCopied, added, m.tr.Nav.Weekdays[fromDay], m.tr.Nav.Weekdays[toDay]), nil
			})
			if !updated {
				if noOp {
					m.setStatus(fmt.Sprintf(m.tr.Schedule.StatusDayCopyNone, m.tr.Nav.Weekdays[toDay]), false)
				}
				m.closeOverlay()
				return nil
			}
			m.dayCursor = toDay
			m.lessonCursor = 0
			m.clampCursors()
			m.closeOverlay()
			return nil
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

// ── 6. Bulk Move Period, Subject Goal/Rubric, Rename, Study, Settings, Filter, Export, Import ──

func (m *Model) openBulkMovePeriodForm(gradeIDs, remarkIDs []int) tea.Cmd {
	maxP := m.diary.ActiveYearConfig().PeriodCount()
	pIn := newTextInput(fmt.Sprintf(m.tr.Forms.PhPeriodFmt, maxP), 1, m.inputWidth(), m.theme.IsDark)
	total := len(gradeIDs) + len(remarkIDs)

	form := &formOverlay{
		title: fmt.Sprintf(m.tr.Bulk.ModalMovePeriod, total),
		fields: []formField{
			{id: "period", label: fmt.Sprintf(m.tr.Forms.LblPeriodFmt, maxP), input: pIn},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			yc := m.diary.ActiveYearConfig()
			pVal, err := strconv.Atoi(strings.TrimSpace(f.value("period")))
			if err != nil || pVal < 1 || pVal > yc.PeriodCount() {
				m.setStatus(fmt.Sprintf(m.tr.Errors.PeriodRange, yc.PeriodCount()), true)
				return f.focusByID("period")
			}
			if m.diary.IsPeriodFrozen(pVal) {
				m.setStatus(fmt.Sprintf(m.tr.Grades.ErrFrozenPeriod, m.tr.PeriodLabel(pVal, yc.PeriodMode)), true)
				return f.focusByID("period")
			}
			now := m.now()
			var noOp bool
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				moved := d.MoveGradesToPeriod(gradeIDs, remarkIDs, pVal, now)
				if moved == 0 {
					noOp = true
					return "", errNoOpMutation
				}
				return fmt.Sprintf(m.tr.Bulk.StatusMovedPeriod, moved, m.tr.PeriodLabel(pVal, d.ActiveYearConfig().PeriodMode)), nil
			})
			if !ok && noOp {
				m.setStatus(m.tr.Bulk.StatusNoChange, false)
			}
			m.clearSelections()
			m.closeOverlay()
			return nil
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openSubjectNoteForm(subject string) tea.Cmd {
	return m.openSubjectNoteFormFor(subject, false)
}

func (m *Model) openSubjectNoteFormFor(subject string, returnToCard bool) tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	yc := m.diary.ActiveYearConfig()
	scale := yc.GradingScale
	spec := yc.ScaleSpec()

	teacher := newTextInput(m.tr.Forms.PhTeacher, 60, w, dark)
	goal := newTextInput(fmt.Sprintf(m.tr.Forms.PhTargetGradeFmt, domain.FormatGoalRange(scale)), 8, w, dark)
	credits := newTextInput(m.tr.Forms.PhCredits, 6, w, dark)
	sylMode := newTextInput(m.tr.Grades.PhSyllabusMode, 16, w, dark)
	catW := newTextInput(m.tr.Grades.PhCategoryWeights, 80, w, dark)
	dropIn := newTextInput(m.tr.Grades.PhDropLowest, 2, w, dark)
	notes := newTextInput(m.tr.Forms.PhNotes, 160, w, dark)

	sylMode.SetValue(domain.SyllabusModePoints)
	dropIn.SetValue("0")
	if existing, ok := m.diary.GetSubject(subject); ok {
		teacher.SetValue(existing.Teacher)
		if existing.TargetGrade100 >= spec.MinGoal100 && existing.TargetGrade100 <= spec.Max100 {
			goal.SetValue(domain.FormatGradeValue(existing.TargetGrade100, scale))
		}
		if existing.Credits > 0 {
			credits.SetValue(domain.FormatCredits(existing.Credits))
		}
		sylMode.SetValue(domain.NormalizeSyllabusMode(existing.SyllabusMode))
		catW.SetValue(formatCategoryRubricWeights(existing.CategoryWeights))
		dropIn.SetValue(strconv.Itoa(existing.DropLowest))
		notes.SetValue(existing.Notes)
	}

	form := &formOverlay{
		title: fmt.Sprintf(m.tr.Forms.ModalSubjectNote, subject),
		fields: []formField{
			{id: "teacher", label: m.tr.Forms.LblTeacher, input: teacher},
			{id: "goal", label: fmt.Sprintf(m.tr.Forms.LblTargetGradeFmt, domain.FormatGoalRange(scale)), input: goal},
			{id: "credits", label: m.tr.Forms.LblCredits, input: credits},
			{id: "syllabus", label: m.tr.Grades.LblSyllabusMode, input: sylMode},
			{id: "cat_weights", label: m.tr.Grades.LblCategoryWeights, input: catW},
			{id: "drop_lowest", label: m.tr.Grades.LblDropLowest, input: dropIn},
			{id: "notes", label: m.tr.Forms.LblNotes, input: notes},
		},
		onCancel: func(m *Model) {
			if returnToCard {
				m.openSubjectCardOverlay(subject)
			} else {
				m.closeOverlay()
			}
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			yc := m.diary.ActiveYearConfig()
			spec := yc.ScaleSpec()
			goalStr := strings.TrimSpace(f.value("goal"))
			targetGrade100 := 0
			if goalStr != "" {
				g, ok := domain.ParseGradeValue(goalStr, yc.GradingScale)
				if !ok || g < spec.MinGoal100 || g > spec.Max100 {
					m.setStatus(m.tr.Errors.TargetRange, true)
					return f.focusByID("goal")
				}
				targetGrade100 = g
			}
			credVal := 0.0
			if credStr := strings.TrimSpace(f.value("credits")); credStr != "" {
				c, errC := parseDecimal(credStr)
				if errC != nil || c < domain.MinCredits || c > domain.MaxCredits {
					m.setStatus(m.tr.Errors.CreditsRange, true)
					return f.focusByID("credits")
				}
				credVal = domain.NormalizeCredits(c)
			}
			cwMap, okCW := parseCategoryRubricWeights(f.value("cat_weights"))
			if !okCW {
				m.setStatus(m.tr.Grades.ErrCategoryWeights, true)
				return f.focusByID("cat_weights")
			}
			dropVal := 0
			if ds := strings.TrimSpace(f.value("drop_lowest")); ds != "" {
				v, err := strconv.Atoi(ds)
				if err != nil || v < 0 || v > 10 {
					m.setStatus(m.tr.Grades.ErrDropLowest, true)
					return f.focusByID("drop_lowest")
				}
				dropVal = v
			}

			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				d.UpsertSubjectMeta(domain.SubjectMetaInput{
					Name:            subject,
					Teacher:         f.value("teacher"),
					Credits:         credVal,
					TargetGrade100:  targetGrade100,
					SyllabusMode:    domain.NormalizeSyllabusMode(f.value("syllabus")),
					CategoryWeights: cwMap,
					DropLowest:      dropVal,
					Notes:           f.value("notes"),
				}, now)
				return fmt.Sprintf(m.tr.Status.NoteSaved, subject), nil
			})
			if returnToCard {
				return m.openSubjectCardOverlay(subject)
			}
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openRenameSubjectForm(oldName string) tea.Cmd {
	in := newTextInput(m.tr.Forms.PhSubject, 40, m.inputWidth(), m.theme.IsDark)
	in.SetValue(oldName)
	in.CursorEnd()

	form := &formOverlay{
		title: fmt.Sprintf(m.tr.Forms.ModalRenameSubj, oldName),
		fields: []formField{
			{id: "name", label: m.tr.Forms.LblNewSubject, input: in, isSubject: true},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			newName := strings.TrimSpace(f.value("name"))
			if newName == "" || newName == oldName {
				m.setStatus(m.tr.Errors.SameSubject, true)
				return f.focusByID("name")
			}
			var noOp bool
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				count := d.RenameSubject(oldName, newName, now)
				if count == 0 {
					noOp = true
					return "", errNoOpMutation
				}
				return fmt.Sprintf(m.tr.Status.SubjRenamed, oldName, newName, count), nil
			})
			if ok && m.focus.subject == oldName && m.diary.IsOperationalYear() {
				m.focus.subject = newName
			} else if !ok && noOp {
				m.setStatus(fmt.Sprintf(m.tr.Status.SubjRenameNone, oldName), false)
			}
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openLogStudyForm() tea.Cmd {
	return m.openStudyForm(nil)
}

func (m *Model) openEditStudyForm(existing *domain.StudySession) tea.Cmd {
	return m.openStudyForm(existing)
}

func (m *Model) openStudyForm(existing *domain.StudySession) tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark

	subj := newTextInput(m.tr.Focus.GeneralSubj, 40, w, dark)
	mins := newTextInput(m.tr.Forms.PhStudyMin, 3, w, dark)
	notes := newTextInput(m.tr.Forms.PhComment, 80, w, dark)

	title := m.tr.Forms.ModalLogStudy
	editID := 0
	if existing != nil {
		title = m.tr.Forms.ModalEditStudy
		editID = existing.ID
		subj.SetValue(existing.Subject)
		mins.SetValue(strconv.Itoa(existing.Minutes))
		notes.SetValue(existing.Notes)
	} else {
		subj.SetValue(m.focus.subject)
		mins.SetValue(strconv.Itoa(m.focus.currentPreset().Work))
	}

	form := &formOverlay{
		title: title,
		fields: []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subj, isSubject: true},
			{id: "minutes", label: m.tr.Forms.LblStudyMin, input: mins},
			{id: "notes", label: m.tr.Forms.LblComment, input: notes},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			subject := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			if strings.EqualFold(subject, m.tr.Focus.GeneralSubj) ||
				strings.EqualFold(subject, "General Study") ||
				strings.EqualFold(subject, "Общая учеба") {
				subject = ""
			}
			minsVal, errM := strconv.Atoi(strings.TrimSpace(f.value("minutes")))
			if errM != nil || minsVal < 1 || minsVal > 600 {
				m.setStatus(m.tr.Errors.MinutesRange, true)
				return f.focusByID("minutes")
			}
			notesVal := strings.TrimSpace(f.value("notes"))
			ok := m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					if !d.UpdateStudySessionByID(editID, domain.StudySessionInput{
						Subject: subject,
						Minutes: minsVal,
						Notes:   notesVal,
					}, now) {
						return "", errRecordNotFound
					}
					return m.tr.Focus.StatusUpdated, nil
				}
				d.AddStudySession(domain.StudySessionInput{
					Subject:     subject,
					Minutes:     minsVal,
					Notes:       notesVal,
					CompletedAt: now,
				}, now)
				return fmt.Sprintf(m.tr.Focus.StatusLogged, minsVal, m.tr.FormatStudySubject(subject)), nil
			})
			if ok {
				if editID > 0 {
					m.selectSessionByID(editID)
				} else {
					m.focus.sessionCursor = 0
				}
			}
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openSettingsForm() tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	yc := m.diary.ActiveYearConfig()
	spec := yc.ScaleSpec()

	owner := newTextInput(m.tr.Forms.PhOwner, 40, w, dark)
	owner.SetValue(m.diary.Owner)
	t1 := newTextInput(fmt.Sprintf("%.2f", spec.DefaultThresholds[0]), 6, w, dark)
	t1.SetValue(fmt.Sprintf("%.2f", yc.Thresholds[0]))
	t2 := newTextInput(fmt.Sprintf("%.2f", spec.DefaultThresholds[1]), 6, w, dark)
	t2.SetValue(fmt.Sprintf("%.2f", yc.Thresholds[1]))
	t3 := newTextInput(fmt.Sprintf("%.2f", spec.DefaultThresholds[2]), 6, w, dark)
	t3.SetValue(fmt.Sprintf("%.2f", yc.Thresholds[2]))
	pw := newTextInput(m.tr.Forms.PhPeriodWeights, 32, w, dark)
	pw.SetValue(formatPeriodWeights(yc))
	dur := newTextInput(m.tr.Forms.PhLessonDur, 3, w, dark)
	dur.SetValue(strconv.Itoa(m.diary.Settings.LessonDurationMin))
	dailyGoal := newTextInput(m.tr.Forms.PhFocusDailyGoal, 4, w, dark)
	dailyGoal.SetValue(strconv.Itoa(m.diary.Settings.FocusDailyGoalMin))
	weeklyGoal := newTextInput(m.tr.Forms.PhFocusWeeklyGoal, 5, w, dark)
	weeklyGoal.SetValue(strconv.Itoa(m.diary.Settings.FocusWeeklyGoalMin))

	form := &formOverlay{
		title: m.tr.Forms.ModalSettings,
		fields: []formField{
			{id: "owner", label: m.tr.Forms.LblOwner, input: owner},
			{id: "t1", label: fmt.Sprintf(m.tr.Forms.LblThreshFmt, domain.FormatGradeValue(spec.TargetMarks100[0], yc.GradingScale)), input: t1},
			{id: "t2", label: fmt.Sprintf(m.tr.Forms.LblThreshFmt, domain.FormatGradeValue(spec.TargetMarks100[1], yc.GradingScale)), input: t2},
			{id: "t3", label: fmt.Sprintf(m.tr.Forms.LblThreshFmt, domain.FormatGradeValue(spec.TargetMarks100[2], yc.GradingScale)), input: t3},
			{id: "period_weights", label: m.tr.Forms.LblPeriodWeights, input: pw},
			{id: "dur", label: m.tr.Forms.LblLessonDur, input: dur},
			{id: "focus_daily", label: m.tr.Forms.LblFocusDailyGoal, input: dailyGoal},
			{id: "focus_weekly", label: m.tr.Forms.LblFocusWeeklyGoal, input: weeklyGoal},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			now := m.now()
			ownerVal := strings.TrimSpace(f.value("owner"))
			if ownerVal == "" {
				m.setStatus(m.tr.Errors.OwnerEmpty, true)
				return f.focusByID("owner")
			}
			v1, err1 := parseDecimal(f.value("t1"))
			if err1 != nil {
				m.setStatus(m.tr.Errors.ThreshOrder, true)
				return f.focusByID("t1")
			}
			v2, err2 := parseDecimal(f.value("t2"))
			if err2 != nil {
				m.setStatus(m.tr.Errors.ThreshOrder, true)
				return f.focusByID("t2")
			}
			v3, err3 := parseDecimal(f.value("t3"))
			v1 = math.Round(v1*100) / 100
			v2 = math.Round(v2*100) / 100
			v3 = math.Round(v3*100) / 100
			probe := m.diary.ActiveYearConfig()
			probe.Thresholds = [3]float64{v1, v2, v3}
			if err3 != nil || !probe.ValidThresholds() {
				m.setStatus(m.tr.Errors.ThreshOrder, true)
				return f.focusByID("t3")
			}
			pCount := probe.PeriodCount()
			pWeights, okPW := parsePeriodWeights(f.value("period_weights"), pCount)
			if !okPW {
				m.setStatus(fmt.Sprintf(m.tr.Errors.PeriodWeights, pCount), true)
				return f.focusByID("period_weights")
			}
			durVal, errD := strconv.Atoi(strings.TrimSpace(f.value("dur")))
			if errD != nil || durVal < 15 || durVal > 180 {
				m.setStatus(m.tr.Errors.LessonDur, true)
				return f.focusByID("dur")
			}
			dailyVal, errDaily := strconv.Atoi(strings.TrimSpace(f.value("focus_daily")))
			if errDaily != nil || dailyVal < 0 || dailyVal > 1440 {
				m.setStatus(m.tr.Errors.FocusGoalRange, true)
				return f.focusByID("focus_daily")
			}
			weeklyVal, errWeekly := strconv.Atoi(strings.TrimSpace(f.value("focus_weekly")))
			if errWeekly != nil || weeklyVal < 0 || weeklyVal > 10080 {
				m.setStatus(m.tr.Errors.FocusGoalRange, true)
				return f.focusByID("focus_weekly")
			}

			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				d.Owner = ownerVal
				d.Settings.LessonDurationMin = durVal
				d.Settings.FocusDailyGoalMin = dailyVal
				d.Settings.FocusWeeklyGoalMin = weeklyVal
				d.UpdateActiveYearConfig(func(yc *domain.YearConfig) {
					yc.Thresholds = [3]float64{v1, v2, v3}
					yc.PeriodWeights = pWeights
				}, now)
				return m.tr.Settings.StatusSaved, nil
			})
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openFilterForm() tea.Cmd {
	q := newTextInput(m.tr.Forms.PhFilter, 50, m.inputWidth(), m.theme.IsDark)
	q.SetValue(m.filters.searchQuery)

	form := &formOverlay{
		title: m.tr.Forms.ModalFilter,
		fields: []formField{
			{id: "query", label: m.tr.Forms.LblFilterQuery, input: q},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			m.filters.searchQuery = strings.TrimSpace(f.value("query"))
			m.clearSelections()
			m.clampCursors()
			if m.filters.searchQuery == "" {
				m.setStatus(m.tr.Status.FilterCleared, false)
			} else {
				m.setStatus(fmt.Sprintf(m.tr.Status.FilterSet, m.filters.searchQuery), false)
			}
			m.closeOverlay()
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openExportForm() tea.Cmd {
	now := m.now()
	fIn := newTextInput(m.tr.Forms.PhExport, 1024, m.inputWidth(), m.theme.IsDark)
	if m.tab == tabSchedule || m.tab == tabExams {
		fIn.SetValue(fmt.Sprintf("ediary_calendar_%s.ics", now.Format("2006-01-02")))
	} else {
		fIn.SetValue(fmt.Sprintf("diary_export_%s.json", now.Format("2006-01-02_15-04-05")))
	}

	form := &formOverlay{
		title: m.tr.Forms.ModalExport,
		fields: []formField{
			{id: "path", label: m.tr.Forms.LblExportFile, input: fIn, isPath: true},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			outFile, err := storage.Export(m.diary, storage.ExportOptions{
				Period:                  m.periodFilter,
				Filename:                f.value("path"),
				IncludeDrafts:           m.includeDrafts,
				AttendanceWarnThreshold: m.attendanceWarnThreshold(),
				Now:                     m.now(),
			}, m.tr)
			if err != nil {
				m.setStatus(fmt.Sprintf(m.tr.Status.ExportErr, err), true)
				return f.focusByID("path")
			}
			m.closeOverlay()
			m.setStatus(fmt.Sprintf(m.tr.Status.Exported, outFile), false)
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openImportForm() tea.Cmd {
	fIn := newTextInput(m.tr.Forms.PhImport, 1024, m.inputWidth(), m.theme.IsDark)

	form := &formOverlay{
		title: m.tr.Forms.ModalImport,
		fields: []formField{
			{id: "path", label: m.tr.Forms.LblImportFile, input: fIn, isPath: true},
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			path := strings.TrimSpace(f.value("path"))
			preview, err := storage.PreviewImport(m.diary, path, m.periodFilter, m.defaultWeightForCategory, m.now())
			if err != nil {
				// Part IV.4: launch interactive CSV Column Mapper when headers could not be auto-detected.
				if errors.Is(err, storage.ErrCSVNeedsMapping) {
					return m.openCSVMapperOverlay(path)
				}
				m.setStatus(fmt.Sprintf(m.tr.Status.ImportErr, err), true)
				return f.focusByID("path")
			}
			m.openImportPreviewOverlay(preview)
			return nil
		},
	}

	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}
