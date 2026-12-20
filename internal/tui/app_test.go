package tui

import (
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/storage"
)

type failingBackupStore struct {
	storage.Store
	backupErr error
}

func (f failingBackupStore) Backup() (string, error) {
	return "", f.backupErr
}

func newTestModel(t *testing.T, extraOpts ...ModelOption) Model {
	t.Helper()
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := domain.NewDemoDiary("en", fixedNow)
	store := storage.NewJSONStore(filepath.Join(t.TempDir(), "diary.json"), "en")
	if err := store.Save(d); err != nil {
		t.Fatalf("save test store: %v", err)
	}
	opts := []ModelOption{
		WithThemeRegistry(NewEmptyThemeRegistry()),
		WithAppConfig(config.Default()),
		WithNowFunc(func() time.Time { return fixedNow }),
		WithNotifyFunc(nil),
		WithCopyFunc(func(string) error { return nil }),
	}
	opts = append(opts, extraOpts...)
	return NewModel(d, store, opts...)
}

func pressKeyCmd(m Model, key string) (Model, tea.Cmd) {
	var msg tea.KeyPressMsg
	switch key {
	case "enter":
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		msg = tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		msg = tea.KeyPressMsg{Code: tea.KeyTab}
	case "backspace":
		msg = tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "space":
		msg = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "right":
		msg = tea.KeyPressMsg{Code: tea.KeyRight}
	case "left":
		msg = tea.KeyPressMsg{Code: tea.KeyLeft}
	case "up":
		msg = tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		msg = tea.KeyPressMsg{Code: tea.KeyDown}
	case "pgdown":
		msg = tea.KeyPressMsg{Code: tea.KeyPgDown}
	case "ctrl+p":
		msg = tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl}
	case "ctrl+r":
		msg = tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}
	case "ctrl+s":
		msg = tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
	default:
		r := []rune(key)[0]
		msg = tea.KeyPressMsg{Code: r, Text: key}
	}
	updated, cmd := m.Update(msg)
	return updated.(Model), cmd
}

func pressKey(m Model, key string) Model {
	updated, _ := pressKeyCmd(m, key)
	return updated
}

func TestSubjectCardOverlayAndDrillDownActions(t *testing.T) {
	var copied string
	m := newTestModel(t, WithCopyFunc(func(s string) error {
		copied = s
		return nil
	}))

	// Open Subject Card via 'I' in Stats.
	m = pressKey(m, "5")
	m = pressKey(m, "I")
	card, ok := m.activeOverlay.(*subjectCardOverlay)
	if !ok || card.subject == "" {
		t.Fatalf("expected subjectCardOverlay on 'I', got %T", m.activeOverlay)
	}
	subj := card.subject
	if !strings.Contains(m.View().Content, strings.ToUpper(subj)) {
		t.Fatalf("subject card missing subject header %q", subj)
	}

	// Copy summary via 'y'.
	m = pressKey(m, "y")
	if !strings.Contains(copied, subj) {
		t.Fatalf("expected subject card yank to include %q, got %q", subj, copied)
	}

	// Edit note/credits via 'n' inside card and return to card.
	m = pressKey(m, "n")
	form, ok := m.activeOverlay.(*formOverlay)
	if !ok {
		t.Fatalf("expected note form from subject card")
	}
	form.setValue("credits", "5.5")
	m = pressKey(m, "ctrl+s")
	if _, ok := m.activeOverlay.(*subjectCardOverlay); !ok {
		t.Fatalf("expected returning to subjectCardOverlay after saving note, got %T", m.activeOverlay)
	}
	if note, found := m.diary.GetSubjectNote(subj); !found || note.Credits != 5.5 {
		t.Fatalf("expected saved credits 5.5 for %q, got %+v", subj, note)
	}

	// Add grade via 'a' inside card (prefilled subject) and return to card.
	origGrades := len(m.diary.Grades)
	m = pressKey(m, "a")
	gForm := m.activeOverlay.(*formOverlay)
	if gForm.value("subject") != subj {
		t.Fatalf("expected prefilled subject %q, got %q", subj, gForm.value("subject"))
	}
	gForm.setValue("value", "5")
	m = pressKey(m, "ctrl+s")
	if _, ok := m.activeOverlay.(*subjectCardOverlay); !ok || len(m.diary.Grades) != origGrades+1 {
		t.Fatalf("expected grade add from card to return to card: ov=%T grades=%d", m.activeOverlay, len(m.diary.Grades))
	}

	// Close card, switch to Grades, press Enter on a numeric grade -> opens Subject Card.
	m = pressKey(m, "esc")
	m = pressKey(m, "2")
	for i, e := range m.visibleGrades() {
		if !e.IsRemark {
			m.gradeCursor = i
			break
		}
	}
	m = pressKey(m, "enter")
	if _, ok := m.activeOverlay.(*subjectCardOverlay); !ok {
		t.Fatalf("expected Enter on numeric grade to open subjectCardOverlay, got %T", m.activeOverlay)
	}
}

func TestHelpOverlayScrollAndFormCalculatorMouseClicks(t *testing.T) {
	m := newTestModel(t)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 96, Height: 24})
	m = updated.(Model)

	// 1. Scrollable Help overlay on 24-row terminal.
	m = pressKey(m, "?")
	helpOv, ok := m.activeOverlay.(*helpOverlay)
	if !ok {
		t.Fatalf("expected helpOverlay")
	}
	m = pressKey(m, "down")
	m = pressKey(m, "pgdown")
	if helpOv.scroll == 0 {
		t.Fatalf("expected helpOverlay to scroll on 24-row terminal")
	}
	updated, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	m = updated.(Model)
	m = pressKey(m, "esc")

	// 2. Form mouse click focuses clicked field.
	m = pressKey(m, "2")
	m = pressKey(m, "a")
	form := m.activeOverlay.(*formOverlay)
	bounds := form.fieldRowBounds(m)
	if len(bounds) < 2 {
		t.Fatalf("expected >=2 visible fields in grade form")
	}
	updated, _ = m.Update(tea.MouseClickMsg{
		X:      layoutLeftPad + 6,
		Y:      bounds[1].yStart,
		Button: tea.MouseLeft,
	})
	m = updated.(Model)
	if form.focusIdx != bounds[1].idx {
		t.Fatalf("clicking field %d did not focus it: got focusIdx=%d", bounds[1].idx, form.focusIdx)
	}
	m = pressKey(m, "esc")

	// 3. Calculator blocks 'A' on frozen period & switches mode on tab click.
	m = pressKey(m, "5")
	p := domain.DefaultPeriod(m.now(), m.diary.ActiveYearConfig().PeriodMode)
	m.diary.FreezePeriod(p, m.now())
	m.periodFilter = p
	m.cache.Invalidate()

	m = pressKey(m, "c")
	calcOv := m.activeOverlay.(*calcOverlay)
	m = pressKey(m, "4")
	origGrades := len(m.diary.Grades)
	m = pressKey(m, "A")
	if !m.isError || len(m.diary.Grades) != origGrades {
		t.Fatalf("applying simulated grades to frozen period must fail without mutating diary")
	}

	stats := calcOv.subjectStats(m, m.now())
	hdr := calcOv.buildHeaderLayout(m, stats[0], 0, len(stats), m.boxWidth(92))
	updated, _ = m.Update(tea.MouseClickMsg{X: hdr.scenX0 + 1, Y: hdr.headerRowY, Button: tea.MouseLeft})
	m = updated.(Model)
	if !calcOv.scenarios {
		t.Fatalf("clicking SCENARIOS header tab did not switch calculator mode")
	}
	updated, _ = m.Update(tea.MouseClickMsg{X: hdr.whatIfX0 + 1, Y: hdr.headerRowY, Button: tea.MouseLeft})
	m = updated.(Model)
	if calcOv.scenarios {
		t.Fatalf("clicking WHAT-IF header tab did not switch back")
	}
}

func TestRemarkDedicatedFormClickPopupCancelCursorAndResolve(t *testing.T) {
	m := newTestModel(t)
	avgBefore := m.diary.OverallAverage(0, false)

	m = pressKey(m, "2")
	m = pressKey(m, "!")
	visible := m.visibleGrades()
	if !m.filters.onlyRemarks || len(visible) != 1 || !visible[0].IsRemark {
		t.Fatalf("expected 1 demo remark under '!' filter, got on=%v len=%d", m.filters.onlyRemarks, len(visible))
	}

	updated, _ := m.Update(tea.MouseClickMsg{
		X:      layoutLeftPad + 40,
		Y:      m.tableFirstRowRowY(),
		Button: tea.MouseLeft,
	})
	m = updated.(Model)
	if _, ok := m.activeOverlay.(*remarksOverlay); !ok || !strings.Contains(m.statusMsg, visible[0].Remark.Text) {
		t.Fatalf("expected click on remark to open remarksOverlay, got %T status=%q", m.activeOverlay, m.statusMsg)
	}

	m = pressKey(m, "space")
	if m.diary.ActiveRemarkCount(0) != 0 || !strings.Contains(m.View().Content, "[resolved]") {
		t.Fatalf("expected Space inside Remarks window to resolve remark, active=%d", m.diary.ActiveRemarkCount(0))
	}

	m = pressKey(m, "a")
	form, ok := m.activeOverlay.(*formOverlay)
	if !ok || len(form.fields) != 4 {
		t.Fatalf("expected dedicated 4-field Remark form, got %T", m.activeOverlay)
	}
	form.setValue("subject", "History")
	form.setValue("text", "Forgot atlas for map quiz")
	form.focusByID("text")
	m = pressKey(m, "enter")
	if _, ok := m.activeOverlay.(*remarksOverlay); !ok || m.isError {
		t.Fatalf("expected submit to return to remarksOverlay: ov=%T err=%v msg=%q", m.activeOverlay, m.isError, m.statusMsg)
	}
	if m.diary.RemarkCount(0) != 2 || m.diary.ActiveRemarkCount(0) != 1 {
		t.Fatalf("expected 2 total / 1 active remark, got %d / %d", m.diary.RemarkCount(0), m.diary.ActiveRemarkCount(0))
	}
	if got := m.diary.OverallAverage(0, false); got != avgBefore {
		t.Fatalf("adding remark must not alter OverallAverage")
	}

	m = pressKey(m, "down")
	remOv := m.activeOverlay.(*remarksOverlay)
	if remOv.cursor != 1 {
		t.Fatalf("expected remarks cursor at 1, got %d", remOv.cursor)
	}
	m = pressKey(m, "r")
	m = pressKey(m, "esc")
	if remOv2, ok := m.activeOverlay.(*remarksOverlay); !ok || remOv2.cursor != 1 {
		t.Fatalf("canceling remark edit should preserve cursor 1, got %T cursor=%d", m.activeOverlay, remOv2.cursor)
	}
}

func TestBellsEditDeleteSubtasksEditMoveAndYears(t *testing.T) {
	fixedNow := time.Date(2026, 12, 21, 8, 45, 0, 0, time.Local)
	m := newTestModel(t, WithNowFunc(func() time.Time { return fixedNow }))

	view := m.View()
	if !strings.Contains(view.Content, "Now in class: Mathematics") || !strings.Contains(view.WindowTitle, "Mathematics") {
		t.Fatalf("expected live class banner and window title at Mon 08:45")
	}

	// Bells overlay: add, edit, delete, reset.
	m = pressKey(m, "7")
	m = pressKey(m, "g")
	if _, ok := m.activeOverlay.(*bellsOverlay); !ok {
		t.Fatalf("expected bellsOverlay, got %T", m.activeOverlay)
	}
	m = pressKey(m, "a")
	f := m.activeOverlay.(*formOverlay)
	f.setValue("num", "8")
	f.setValue("start", "15:10")
	f.setValue("end", "15:55")
	m = pressKey(m, "ctrl+s")
	if len(m.diary.BellSchedule) != 8 {
		t.Fatalf("expected 8 bell slots")
	}
	// Edit 8th bell slot via 'r'.
	m = pressKey(m, "r")
	m.activeOverlay.(*formOverlay).setValue("end", "16:00")
	m = pressKey(m, "ctrl+s")
	if m.diary.BellSchedule[7].EndTime != "16:00" {
		t.Fatalf("expected updated 8th bell end time 16:00, got %q", m.diary.BellSchedule[7].EndTime)
	}
	// Delete 8th bell slot via 'd'.
	m = pressKey(m, "d")
	if len(m.diary.BellSchedule) != 7 {
		t.Fatalf("expected 7 bell slots after delete, got %d", len(m.diary.BellSchedule))
	}
	m = pressKey(m, "esc")

	// Subtasks overlay: add, edit ('r'), reorder ('K'/'J'), toggle.
	m = pressKey(m, "3")
	m = pressKey(m, "s")
	subOv := m.activeOverlay.(*subtasksOverlay)
	m = pressKey(m, "a")
	m.activeOverlay.(*formOverlay).setValue("title", "Check answers")
	m = pressKey(m, "enter")
	if subOv.cursor != 2 {
		// Re-fetch active overlay pointer after return from form.
		subOv = m.activeOverlay.(*subtasksOverlay)
	}
	if subOv.cursor != 2 {
		t.Fatalf("expected cursor on new 3rd subtask (idx 2), got %d", subOv.cursor)
	}
	// Edit 3rd subtask via 'r'.
	m = pressKey(m, "r")
	m.activeOverlay.(*formOverlay).setValue("title", "Verify final answers")
	m = pressKey(m, "enter")
	hw, _ := m.diary.GetHomeworkByID(subOv.hwID)
	if hw.Subtasks[2].Title != "Verify final answers" {
		t.Fatalf("subtask rename failed: %+v", hw.Subtasks)
	}
	// Move 3rd subtask up with 'K'.
	m = pressKey(m, "K")
	hw, _ = m.diary.GetHomeworkByID(subOv.hwID)
	if hw.Subtasks[1].Title != "Verify final answers" {
		t.Fatalf("subtask move up failed: %+v", hw.Subtasks)
	}
	m = pressKey(m, "esc")

	// Settings form: period weights and focus goals.
	m = pressKey(m, "8")
	m = pressKey(m, "r")
	sForm := m.activeOverlay.(*formOverlay)
	sForm.setValue("period_weights", "1, 1.5, 1.5, 2")
	sForm.setValue("focus_daily", "90")
	sForm.setValue("focus_weekly", "450")
	m = pressKey(m, "ctrl+s")
	if m.activeOverlay != nil || m.diary.Settings.FocusDailyGoalMin != 90 || m.diary.ActiveYearConfig().PeriodWeight(4) != 2.0 {
		t.Fatalf("settings save failed: err=%v msg=%q", m.isError, m.statusMsg)
	}
}

func TestFuzzyPaletteSearchAndExamLessonQuickAdd(t *testing.T) {
	m := newTestModel(t)
	origExams := len(m.diary.Exams)
	origLessons := len(m.diary.Schedule)

	// 1. Fuzzy subsequence search: "mth" -> Mathematics, "pcal" -> Open Period Calculator.
	m = pressKey(m, ":")
	pal := m.activeOverlay.(*paletteOverlay)
	pal.input.SetValue("pcal")
	matched, _ := pal.filteredItems(m, m.now())
	if len(matched) == 0 || matched[0].actionID != "calc" {
		t.Fatalf("expected fuzzy query 'pcal' to rank calculator first, got %+v", matched)
	}
	pal.input.SetValue("mth")
	matched, _ = pal.filteredItems(m, m.now())
	foundMath := false
	for _, it := range matched {
		if it.kind == palKindSubject && it.subject == "Mathematics" {
			foundMath = true
			break
		}
	}
	if !foundMath {
		t.Fatalf("expected fuzzy query 'mth' to match Mathematics subject")
	}

	// 2. Quick-add exam via palette.
	pal.input.SetValue(`exam Mathematics +4d @Exam room:304 Integrals midterm`)
	m = pressKey(m, "enter")
	if m.activeOverlay != nil || len(m.diary.Exams) != origExams+1 {
		t.Fatalf("quick-add exam failed: status=%q", m.statusMsg)
	}
	ex := m.diary.Exams[len(m.diary.Exams)-1]
	if ex.Subject != "Mathematics" || ex.Date != "2026-12-23" || ex.Kind != "Exam" || ex.Room != "304" || ex.Title != "Integrals midterm" {
		t.Fatalf("unexpected quick-added exam: %+v", ex)
	}

	// 3. Quick-add lesson via palette.
	m = pressKey(m, ":")
	m.activeOverlay.(*paletteOverlay).input.SetValue(`lesson wed 11:25 "Computer Science" odd 401`)
	m = pressKey(m, "enter")
	if m.activeOverlay != nil || len(m.diary.Schedule) != origLessons+1 {
		t.Fatalf("quick-add lesson failed: status=%q", m.statusMsg)
	}
	les := m.diary.Schedule[len(m.diary.Schedule)-1]
	if les.Day != 2 || les.StartTime != "11:25" || les.Subject != "Computer Science" || les.WeekParity != domain.WeekOdd || les.Room != "401" {
		t.Fatalf("unexpected quick-added lesson: %+v", les)
	}
}

func TestFocusPresetsPauseResumeAndCustomConfig(t *testing.T) {
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	customCfg := config.Default()
	customCfg.PomodoroPresets = []config.PomodoroPreset{
		{Work: 40, Break: 8},
		{Work: 20, Break: 4},
	}
	m := newTestModel(t, WithAppConfig(customCfg), WithNowFunc(func() time.Time { return fixedNow }))

	m = pressKey(m, "6") // tabFocus
	if m.focus.currentPreset().Work != 40 {
		t.Fatalf("expected custom preset 40m, got %d", m.focus.currentPreset().Work)
	}
	m = pressKey(m, "p")
	if m.focus.currentPreset().Work != 20 || m.focus.formatClock() != "20:00" {
		t.Fatalf("expected cycled custom preset 20m, got %+v", m.focus.currentPreset())
	}

	// Start, advance 5 seconds, pause, and resume.
	m = pressKey(m, "space")
	if !m.focus.running {
		t.Fatalf("expected focus timer running")
	}
	fixedNow = fixedNow.Add(5 * time.Second)
	m.nowFn = func() time.Time { return fixedNow }
	m = pressKey(m, "space") // pause
	if m.focus.running || m.focus.formatClock() != "19:55" {
		t.Fatalf("expected paused timer at 19:55, got running=%v clock=%s", m.focus.running, m.focus.formatClock())
	}

	m = pressKey(m, "space") // resume
	doneAt := m.focus.deadline.Add(time.Second)
	updated, _ := m.Update(focusTickMsg{id: m.focus.tickID, at: doneAt})
	m = updated.(Model)
	if m.focus.running || !m.focus.onBreak {
		t.Fatalf("expected work completion to stop timer and enter break")
	}
	lastSess := m.diary.StudySessions[len(m.diary.StudySessions)-1]
	if lastSess.Subject != "" || lastSess.Minutes != 20 {
		t.Fatalf("unexpected logged Pomodoro session: %+v", lastSess)
	}
}

func TestOnboardingWizardAndRecoveryMouseSupport(t *testing.T) {
	reg := NewEmptyThemeRegistry()
	wiz := NewOnboardingModel("/tmp/new.db", "en", reg, config.Default())

	// Click option 2 (Clean) once to select, click again to advance to step 1.
	optY := wiz.step0OptionStartY() + 3
	u, _ := wiz.Update(tea.MouseClickMsg{X: 10, Y: optY, Button: tea.MouseLeft})
	u, _ = u.Update(tea.MouseClickMsg{X: 10, Y: optY, Button: tea.MouseLeft})
	w := u.(OnboardingModel)
	if w.step != 1 {
		t.Fatalf("expected double-clicking Clean option to enter step 1, got step=%d", w.step)
	}

	// Click row 0 (PeriodMode) on step 1 (already selected) -> cycles Quarters -> Trimesters.
	u, _ = w.Update(tea.MouseClickMsg{X: 10, Y: w.step1RowStartY(), Button: tea.MouseLeft})
	w = u.(OnboardingModel)
	if w.yearCfg.PeriodMode != domain.PeriodModeTrimesters {
		t.Fatalf("clicking selected PeriodMode row should cycle to trimesters, got %q", w.yearCfg.PeriodMode)
	}

	u, _ = w.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	w = u.(OnboardingModel)
	w.ownerInput.SetValue("Maria")
	u, _ = w.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	w = u.(OnboardingModel)
	d, ok := w.Result()
	if !ok || d == nil || d.Owner != "Maria" || d.ActiveYearConfig().PeriodMode != domain.PeriodModeTrimesters {
		t.Fatalf("unexpected onboarding result: ok=%v diary=%+v", ok, d)
	}

	// Recovery screen mouse click restores backup.
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "diary.db")
	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("open valid db: %v", err)
	}
	orig, _ := st.Load()
	orig.Owner = "RecoveredOwner"
	_ = st.Save(orig)
	if _, err := st.Backup(); err != nil {
		t.Fatalf("backup db: %v", err)
	}
	_ = st.Close()

	if err := os.WriteFile(dbPath, []byte("CORRUPTED_BYTES_HEADER"), 0644); err != nil {
		t.Fatalf("corrupt db: %v", err)
	}
	_, openErr := storage.OpenSQLite(dbPath, "en")
	rec := NewRecoveryModel(dbPath, openErr, "en", reg)
	if len(rec.candidates) != 1 || !rec.candidates[0].valid {
		t.Fatalf("expected 1 valid recovery candidate")
	}
	// Row 0 is already selected -> clicking it restores.
	ru, _ := rec.Update(tea.MouseClickMsg{X: 10, Y: rec.firstCandidateRowY(), Button: tea.MouseLeft})
	recOut := ru.(RecoveryModel)
	act, restored, _ := recOut.Result()
	if act != RecoveryRestored || restored == nil || restored.Owner != "RecoveredOwner" {
		t.Fatalf("mouse click recovery failed: action=%v diary=%+v", act, restored)
	}
}

func TestGradingScaleCyclingAndCustomThemeRegistryCaseInsensitive(t *testing.T) {
	raw := `[{"name":"solar-test","dark":true,"accent_bg":"#268BD2","green":"not-a-hex"}]`
	parsed := ParseCustomThemesJSON([]byte(raw))
	if len(parsed) != 1 || parsed[0].Name != "solar-test" {
		t.Fatalf("ParseCustomThemesJSON failed: %+v", parsed)
	}
	reg := NewThemeRegistryWith(parsed)

	if th := NewTheme("DARK", false, reg); th.Name != "dark" || !th.IsDark {
		t.Fatalf("expected case-insensitive built-in theme lookup for 'DARK', got %q dark=%v", th.Name, th.IsDark)
	}

	m := newTestModel(t, WithThemeRegistry(reg))
	m = pressKey(m, "S")
	if yc := m.diary.ActiveYearConfig(); yc.GradingScale != domain.Scale10 || yc.Thresholds[2] != 8.50 {
		t.Fatalf("expected 10-point scale after S, got %+v", yc)
	}

	all := reg.Names()
	for range len(all) {
		m = pressKey(m, "t")
		if m.theme.Name == "solar-test" {
			return
		}
	}
	t.Fatalf("cycling theme with 't' never reached custom theme 'solar-test'")
}

func TestImportDiffPreviewDedupAndZIPExport(t *testing.T) {
	m := newTestModel(t)
	origGrades := len(m.diary.Grades)

	tmpDir := t.TempDir()
	csvPath := filepath.Join(tmpDir, "roundtrip.csv")
	if _, err := storage.Export(m.diary, storage.ExportOptions{Filename: csvPath, Now: m.now()}, i18n.Get("en")); err != nil {
		t.Fatalf("export CSV: %v", err)
	}

	m = pressKey(m, "i")
	m.activeOverlay.(*formOverlay).setValue("path", csvPath)
	m = pressKey(m, "enter")
	impOv, ok := m.activeOverlay.(*importPreviewOverlay)
	if !ok || impOv.preview == nil || impOv.preview.DuplicateCount == 0 || !impOv.preview.SkipDuplicates {
		t.Fatalf("expected importPreviewOverlay with duplicates detected and skip ON")
	}
	m = pressKey(m, "enter")
	if len(m.diary.Grades) != origGrades || m.history.UndoLen() != 0 {
		t.Fatalf("expected 0 new grades and 0 undo entries when skipping all duplicates")
	}

	alt := m.diary.Clone()
	alt.Owner = "ImportedOwner"
	jsonPath := filepath.Join(tmpDir, "replace.json")
	if _, err := storage.Export(alt, storage.ExportOptions{Filename: jsonPath, Now: m.now()}, i18n.Get("en")); err != nil {
		t.Fatalf("export JSON: %v", err)
	}

	origStore := m.store
	origOwner := m.diary.Owner
	m.store = failingBackupStore{Store: origStore, backupErr: errors.New("disk full")}
	m = pressKey(m, "i")
	m.activeOverlay.(*formOverlay).setValue("path", jsonPath)
	m = pressKey(m, "enter")
	m = pressKey(m, "enter")
	if _, ok := m.activeOverlay.(*importPreviewOverlay); !ok || !m.isError || m.diary.Owner != origOwner {
		t.Fatalf("expected failed safety backup to abort JSON replacement")
	}

	m.store = origStore
	m = pressKey(m, "enter")
	if m.activeOverlay != nil || m.diary.Owner != "ImportedOwner" {
		t.Fatalf("JSON replacement failed after restoring store")
	}

	zipPath := filepath.Join(tmpDir, "export_bundle.zip")
	m = pressKey(m, "e")
	m.activeOverlay.(*formOverlay).setValue("path", zipPath)
	m = pressKey(m, "enter")
	if info, err := os.Stat(zipPath); err != nil || info.Size() == 0 {
		t.Fatalf("expected non-empty exported ZIP at %s", zipPath)
	}
}

func TestCompactAndUltraNarrowLayoutHitTesting(t *testing.T) {
	clipped := truncate("Solve [⏱ 25m] задач ⚠ extra", 12)
	if w := lipgloss.Width(clipped); w > 12 {
		t.Fatalf("truncate exceeded visual cell width 12: got %d (%q)", w, clipped)
	}

	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m := newTestModel(t, WithNowFunc(func() time.Time { return fixedNow }))

	updated, _ := m.Update(tea.BackgroundColorMsg{Color: color.White})
	m = updated.(Model)
	if m.theme.IsDark {
		t.Fatalf("expected light theme adaptation for white terminal background")
	}

	updated, _ = m.Update(tea.WindowSizeMsg{Width: 50, Height: 34})
	m = updated.(Model)
	if !m.isCompact() || len(m.renderedTabRows()) < 2 {
		t.Fatalf("expected wrapped compact tabs at width 50")
	}

	m.tab = tabFocus
	gridX, gridY := m.focusHeatmapOrigin(fixedNow)
	updated, _ = m.Update(tea.MouseClickMsg{X: gridX, Y: gridY, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.focus.selectedDate == "" {
		t.Fatalf("expected heatmap click at width 50 to select a calendar date")
	}
}
