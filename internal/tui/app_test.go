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

func newTestModel(t *testing.T) Model {
	t.Helper()
	SetCustomThemes(nil)
	store := storage.NewJSONStore(filepath.Join(t.TempDir(), "diary.json"), "en")
	d, err := store.Load()
	if err != nil {
		t.Fatalf("load test store: %v", err)
	}
	m := NewModel(d, store)
	m.SetNotifyFunc(nil)
	m.SetCopyFunc(func(string) error { return nil })
	return m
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

func TestRemarkClickPopupResolveAndCreation(t *testing.T) {
	m := newTestModel(t)
	avgBefore := m.diary.OverallAverage(0, false)

	m = pressKey(m, "2")
	m = pressKey(m, "!")
	visible := m.visibleGrades()
	if !m.onlyRemarks || len(visible) != 1 || !visible[0].IsRemark {
		t.Fatalf("expected 1 demo remark under '!' filter, got on=%v len=%d", m.onlyRemarks, len(visible))
	}

	updated, _ := m.Update(tea.MouseClickMsg{
		X:      layoutLeftPad + 40,
		Y:      m.tableFirstRowRowY(),
		Button: tea.MouseLeft,
	})
	m = updated.(Model)
	if !strings.Contains(m.statusMsg, visible[0].Remark.Text) || m.mode != modeRemarks {
		t.Fatalf("expected click on remark to show text & open modeRemarks, mode=%v status=%q", m.mode, m.statusMsg)
	}

	m = pressKey(m, "space")
	if m.diary.ActiveRemarkCount(0) != 0 || !strings.Contains(m.View().Content, "[resolved]") {
		t.Fatalf("expected Space inside Remarks window to resolve remark, active=%d", m.diary.ActiveRemarkCount(0))
	}

	m = pressKey(m, "a")
	if m.mode != modeAddGrade || !m.isGradeModalRemark() {
		t.Fatalf("expected 'a' inside Remarks window to open remark-mode grade modal")
	}
	m.inputs[gradeFieldSubject].SetValue("History")
	m.inputs[gradeFieldComment].SetValue("Forgot atlas for map quiz")
	m.focusField(gradeFieldComment)
	m = pressKey(m, "enter")
	if m.mode != modeNormal || m.isError {
		t.Fatalf("expected Enter on comment field to submit remark directly: mode=%v err=%v msg=%q", m.mode, m.isError, m.statusMsg)
	}
	if m.diary.RemarkCount(0) != 2 || m.diary.ActiveRemarkCount(0) != 1 {
		t.Fatalf("expected 2 total / 1 active remark, got %d / %d", m.diary.RemarkCount(0), m.diary.ActiveRemarkCount(0))
	}
	if got := m.diary.OverallAverage(0, false); got != avgBefore {
		t.Fatalf("adding remark must not alter OverallAverage: got %.4f want %.4f", got, avgBefore)
	}
}

func TestBellsOverlaySubtasksRecurrenceAndYears(t *testing.T) {
	m := newTestModel(t)
	// Monday 2026-12-21 08:45 -> in class (Mathematics 08:30-09:15).
	fixedNow := time.Date(2026, 12, 21, 8, 45, 0, 0, time.Local)
	m.SetNowFunc(func() time.Time { return fixedNow })

	// 1. Live lesson banner on Dashboard and WindowTitle.
	view := m.View()
	if !strings.Contains(view.Content, "Now in class: Mathematics") || !strings.Contains(view.WindowTitle, "Mathematics") {
		t.Fatalf("expected live class banner and window title at Mon 08:45")
	}

	// 2. Bells overlay inside Schedule (g -> add bell slot -> reset).
	m = pressKey(m, "7")
	m = pressKey(m, "g")
	if m.mode != modeBells {
		t.Fatalf("expected modeBells, got %v", m.mode)
	}
	m = pressKey(m, "a")
	m.inputs[0].SetValue("8")
	m.inputs[1].SetValue("15:10")
	m.inputs[2].SetValue("15:55")
	m = pressKey(m, "ctrl+s")
	if m.mode != modeBells || len(m.diary.BellSchedule) != 8 {
		t.Fatalf("failed to add 8th bell slot: mode=%v len=%d status=%q", m.mode, len(m.diary.BellSchedule), m.statusMsg)
	}
	m = pressKey(m, "R")
	if len(m.diary.BellSchedule) != 7 {
		t.Fatalf("expected ResetBellSchedule to restore 7 slots, got %d", len(m.diary.BellSchedule))
	}
	m = pressKey(m, "esc")

	// 3. Subtasks checklist ('s' in Homework) & recurring HW completion spawns next occurrence.
	m = pressKey(m, "3")
	hwsBefore := len(m.diary.Homeworks)
	m = pressKey(m, "s")
	if m.mode != modeSubtasks {
		t.Fatalf("expected modeSubtasks, got %v", m.mode)
	}
	m = pressKey(m, "a")
	m.inputs[0].SetValue("Check answers")
	m = pressKey(m, "enter")
	if m.mode != modeSubtasks {
		t.Fatalf("expected return to modeSubtasks after adding subtask")
	}
	m = pressKey(m, "space")
	m = pressKey(m, "esc")

	// Complete first demo HW (which has RecurrenceWeekly) -> spawns next week's copy!
	m = pressKey(m, "space")
	if len(m.diary.Homeworks) != hwsBefore+1 {
		t.Fatalf("expected completing recurring HW to spawn next occurrence, count=%d/%d", len(m.diary.Homeworks), hwsBefore+1)
	}
	m = pressKey(m, "u")
	if len(m.diary.Homeworks) != hwsBefore {
		t.Fatalf("expected single Undo to revert recurring HW completion + spawn")
	}

	// 4. Academic Years & Period Mode overlay ('Y').
	m = pressKey(m, "Y")
	if m.mode != modeYears {
		t.Fatalf("expected modeYears, got %v", m.mode)
	}
	m = pressKey(m, "p")
	if m.diary.Settings.PeriodMode != domain.PeriodModeTrimesters {
		t.Fatalf("expected period mode trimesters after 'p', got %q", m.diary.Settings.PeriodMode)
	}
	m = pressKey(m, "a")
	m.inputs[0].SetValue("2028/2029")
	m = pressKey(m, "enter")
	if m.mode != modeYears || m.diary.ActiveYear() != "2028/2029" {
		t.Fatalf("expected new active year 2028/2029, got mode=%v year=%q", m.mode, m.diary.ActiveYear())
	}
	m = pressKey(m, "esc")
}

func TestGradingScaleCyclingAndCustomThemes(t *testing.T) {
	m := newTestModel(t)

	// Cycle grading scale via 'S': 5 -> 10 -> 12 -> 100 -> gpa4.
	m = pressKey(m, "S")
	if m.diary.Settings.GradingScale != domain.Scale10 || m.diary.Settings.Thresholds[2] != 8.50 {
		t.Fatalf("expected 10-point scale after S, got %+v", m.diary.Settings)
	}
	m = pressKey(m, "S")
	m = pressKey(m, "S")
	m = pressKey(m, "S")
	if m.diary.Settings.GradingScale != domain.ScaleGPA4 {
		t.Fatalf("expected gpa4 scale, got %q", m.diary.Settings.GradingScale)
	}

	// Custom theme parsing + safe invalid color fallback + cycling via 't'.
	raw := `[{"name":"solar-test","dark":true,"accent_bg":"#268BD2","green":"not-a-hex"}]`
	parsed := ParseCustomThemesJSON([]byte(raw))
	if len(parsed) != 1 || parsed[0].Name != "solar-test" {
		t.Fatalf("ParseCustomThemesJSON failed: %+v", parsed)
	}
	SetCustomThemes(parsed)
	defer SetCustomThemes(nil)

	all := AllThemeNames()
	if len(all) != len(BuiltinThemes)+1 || all[len(all)-1] != "solar-test" {
		t.Fatalf("expected custom theme appended to AllThemeNames: %v", all)
	}
	for range len(all) {
		m = pressKey(m, "t")
		if m.theme.Name == "solar-test" {
			return
		}
	}
	t.Fatalf("cycling theme with 't' never reached custom theme 'solar-test'")
}

func TestOnboardingWizardAndCorruptedDBRecoveryModels(t *testing.T) {
	SetCustomThemes(nil)

	// 1. Onboarding wizard clean path (step 0 -> step 1 -> step 2 -> creates empty diary).
	wiz := NewOnboardingModel("/tmp/new.db", "en")
	u, _ := wiz.Update(tea.KeyPressMsg{Code: '2', Text: "2"})
	u, _ = u.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	u, _ = u.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}) // Quarters -> Trimesters
	u, _ = u.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	w := u.(OnboardingModel)
	w.ownerInput.SetValue("Maria")
	u, _ = w.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	w = u.(OnboardingModel)
	d, ok := w.Result()
	if !ok || d == nil || d.Owner != "Maria" || d.Settings.PeriodMode != domain.PeriodModeTrimesters || len(d.Grades) != 0 {
		t.Fatalf("unexpected clean onboarding result: ok=%v diary=%+v", ok, d)
	}

	// 2. Recovery model restores a valid backup and quarantines the corrupted DB.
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

	// Corrupt the live DB file.
	if err := os.WriteFile(dbPath, []byte("CORRUPTED_BYTES_HEADER"), 0644); err != nil {
		t.Fatalf("corrupt db: %v", err)
	}
	_, openErr := storage.OpenSQLite(dbPath, "en")
	if !errors.Is(openErr, storage.ErrDatabaseCorrupted) {
		t.Fatalf("expected ErrDatabaseCorrupted, got %v", openErr)
	}

	rec := NewRecoveryModel(dbPath, openErr, "en")
	if len(rec.candidates) != 1 || !rec.candidates[0].valid {
		t.Fatalf("expected 1 valid recovery backup candidate, got %+v", rec.candidates)
	}
	ru, _ := rec.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	recOut := ru.(RecoveryModel)
	act, restored, _ := recOut.Result()
	if act != RecoveryRestored || restored == nil || restored.Owner != "RecoveredOwner" {
		t.Fatalf("recovery failed: action=%v diary=%+v", act, restored)
	}
}

func TestGradeCategoryBeforeWeightAutoFillsWeight(t *testing.T) {
	m := newTestModel(t)
	m = pressKey(m, "2")
	m = pressKey(m, "a")
	m.inputs[gradeFieldSubject].SetValue("Chemistry")
	m.inputs[gradeFieldValue].SetValue("5")
	m.inputs[gradeFieldCategory].SetValue("exam")
	m.focusField(gradeFieldCategory)

	m = pressKey(m, "tab")
	if m.focusIndex != gradeFieldWeight || m.inputs[gradeFieldWeight].Value() != "3" {
		t.Fatalf("expected Tab from Category to focus Weight pre-filled with '3', got idx=%d val=%q",
			m.focusIndex, m.inputs[gradeFieldWeight].Value())
	}

	m.inputs[gradeFieldComment].SetValue("Midterm")
	m = pressKey(m, "ctrl+s")

	if m.mode != modeNormal || m.isError {
		t.Fatalf("grade submit with auto-weight failed: mode=%v err=%v msg=%q", m.mode, m.isError, m.statusMsg)
	}
	last := m.diary.Grades[len(m.diary.Grades)-1]
	if last.Category != domain.GradeCatExam || last.Weight != 3.0 {
		t.Fatalf("expected category=exam weight=3.0, got cat=%q weight=%.2f", last.Category, last.Weight)
	}
}

func TestCalendarViewClickCacheAndClipboardOSC52Fallback(t *testing.T) {
	m := newTestModel(t)
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m.SetNowFunc(func() time.Time { return fixedNow })

	var copied string
	m.SetCopyFunc(func(s string) error {
		copied = s
		return nil
	})

	m.diary.AddExam("Mathematics", "Test A", "Test", "2026-12-20", "304", "")
	m.diary.AddExam("Physics", "Test B", "Quiz", "2026-12-20", "212", "")

	m = pressKey(m, "K")
	if m.mode != modeCalendar {
		t.Fatalf("expected modeCalendar, got %v", m.mode)
	}

	_ = m.View()
	hitsBefore, missesBefore := m.cache.Metrics()
	_ = m.View()
	hitsAfter, missesAfter := m.cache.Metrics()
	if hitsAfter <= hitsBefore || missesAfter != missesBefore {
		t.Fatalf("expected calendar render to hit viewCache")
	}

	gridX, gridY := m.calendarGridOrigin()
	cellW := m.calendarCellWidth()
	updated, _ := m.Update(tea.MouseClickMsg{
		X:      gridX + 6*cellW + 1,
		Y:      gridY + 2,
		Button: tea.MouseLeft,
	})
	m = updated.(Model)
	if m.calDate.Format("2006-01-02") != "2026-12-20" {
		t.Fatalf("expected calendar click to select 2026-12-20, got %s", m.calDate.Format("2006-01-02"))
	}

	m = pressKey(m, "y")
	if !strings.Contains(copied, "2026-12-20") || !strings.Contains(copied, "Test A") {
		t.Fatalf("expected calendar yank to copy agenda, got %q", copied)
	}

	m.SetCopyFunc(func(string) error { return errors.New("no clipboard binary") })
	m = pressKey(m, "esc")
	m = pressKey(m, "7")
	m.dayCursor = 0
	m, cmd := pressKeyCmd(m, "y")
	if m.isError || cmd == nil {
		t.Fatalf("expected OSC 52 fallback tea.Cmd on clipboard error")
	}
}

func TestPaletteQuickAddWithRecurrenceAndSyntaxHint(t *testing.T) {
	m := newTestModel(t)
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m.SetNowFunc(func() time.Time { return fixedNow })

	origGrades := len(m.diary.Grades)
	origHW := len(m.diary.Homeworks)

	m = pressKey(m, ":")
	m.paletteInput.SetValue("add Math 9")
	if !strings.Contains(m.View().Content, "Syntax: add") {
		t.Fatalf("expected syntax hint in palette view for invalid quick-add command")
	}
	m = pressKey(m, "enter")
	if m.mode != modePalette || !m.isError {
		t.Fatalf("expected invalid quick-add Enter to keep palette open with error status")
	}

	m.paletteInput.SetValue(`add "Computer Science" 5 @test Final lab`)
	m = pressKey(m, "enter")
	if m.mode != modeNormal || len(m.diary.Grades) != origGrades+1 {
		t.Fatalf("quick-add grade failed: status=%q", m.statusMsg)
	}

	m = pressKey(m, ":")
	m.paletteInput.SetValue(`hw Mathematics +3d ! @biweekly Read chapter 7`)
	m = pressKey(m, "enter")
	if len(m.diary.Homeworks) != origHW+1 {
		t.Fatalf("quick-add HW failed: status=%q", m.statusMsg)
	}
	addedHW := m.diary.Homeworks[len(m.diary.Homeworks)-1]
	if !addedHW.Priority || addedHW.Recurrence != domain.RecurrenceBiweekly || addedHW.DueDate != "2026-12-22" {
		t.Fatalf("unexpected quick-added recurring HW: %+v", addedHW)
	}
}

func TestFocusLinkedTargetSyncsOnEditAndClearsOnComplete(t *testing.T) {
	m := newTestModel(t)
	m = pressKey(m, "3")
	hws := m.visibleHomeworks(m.now())
	targetID := hws[0].ID

	m = pressKey(m, "F")
	if m.tab != tabFocus || m.focus.targetKind != domain.TargetKindHW || m.focus.targetID != targetID {
		t.Fatalf("expected HW %d linked to Pomodoro", targetID)
	}

	m.commitMutation(func() {
		m.diary.UpdateHomeworkByID(targetID, hws[0].Subject, "Renamed problem set", hws[0].DueDate, true, hws[0].Recurrence)
	}, "Updated HW")
	if m.focus.targetTitle != "Renamed problem set" {
		t.Fatalf("expected focus targetTitle synced after HW edit, got %q", m.focus.targetTitle)
	}

	m.commitMutation(func() {
		m.diary.ToggleHomeworkByID(targetID, m.now())
	}, "Completed HW")
	if m.focus.targetKind != "" || m.focus.targetID != 0 {
		t.Fatalf("expected Pomodoro target link cleared when HW is completed")
	}
}

func TestCalculatorApplyClearsRiskFilterInsteadOfBlankView(t *testing.T) {
	SetCustomThemes(nil)
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Tester", domain.DefaultSettings())
	d.AddGrade("Math", 5, 1.0, 2, "OK", now, false)
	d.AddGrade("Physics", 3, 1.0, 2, "Risk", now, false)

	store := storage.NewJSONStore(filepath.Join(t.TempDir(), "calc.json"), "en")
	_ = store.Save(d)
	m := NewModel(d, store)
	m.SetNotifyFunc(nil)
	m.SetNowFunc(func() time.Time { return now })

	m = pressKey(m, "5")
	m = pressKey(m, "o")
	m = pressKey(m, "c")
	if !m.calcFiltered || m.mode != modeCalculator {
		t.Fatalf("expected filtered calculator on Physics")
	}

	// Quick key "3" adds QuickMarks[2] = 4 on the 5-point scale.
	m = pressKey(m, "3")
	m = pressKey(m, "3")
	m = pressKey(m, "A")
	if m.mode != modeCalculator || m.calcFiltered {
		t.Fatalf("expected calculator to stay open and drop empty risk filter")
	}
	if !strings.Contains(strings.ToUpper(m.View().Content), "PHYSICS") {
		t.Fatalf("expected non-empty calculator view focused on Physics after Apply")
	}
}

func TestImportDiffPreviewDedupToggleBackupFailureAndZIPExport(t *testing.T) {
	m := newTestModel(t)
	origGrades := len(m.diary.Grades)

	tmpDir := t.TempDir()
	// Export current CSV and re-import it -> all rows should be detected as duplicates!
	csvPath := filepath.Join(tmpDir, "roundtrip.csv")
	if _, err := storage.Export(m.diary, 0, csvPath, false, i18n.Get("en")); err != nil {
		t.Fatalf("export CSV: %v", err)
	}

	m = pressKey(m, "i")
	m.inputs[0].SetValue(csvPath)
	m = pressKey(m, "enter")
	if m.mode != modeImportPreview || m.pendingImport == nil || m.pendingImport.DuplicateCount == 0 || !m.pendingImport.SkipDuplicates {
		t.Fatalf("expected modeImportPreview with duplicates detected and skip ON")
	}
	// Toggle skip duplicates OFF via Space, then back ON.
	m = pressKey(m, "space")
	if m.pendingImport.SkipDuplicates {
		t.Fatalf("expected Space to toggle SkipDuplicates OFF")
	}
	m = pressKey(m, "space")
	m = pressKey(m, "enter")
	if len(m.diary.Grades) != origGrades {
		t.Fatalf("expected 0 new grades when skipping all duplicates, got %d vs %d", len(m.diary.Grades), origGrades)
	}

	// JSON replacement must abort when safety Backup() fails.
	alt := m.diary.Clone()
	alt.Owner = "ImportedOwner"
	jsonPath := filepath.Join(tmpDir, "replace.json")
	if _, err := storage.Export(alt, 0, jsonPath, false, i18n.Get("en")); err != nil {
		t.Fatalf("export JSON: %v", err)
	}

	origStore := m.store
	origOwner := m.diary.Owner
	m.store = failingBackupStore{Store: origStore, backupErr: errors.New("disk full")}
	m = pressKey(m, "i")
	m.inputs[0].SetValue(jsonPath)
	m = pressKey(m, "enter")
	m = pressKey(m, "enter")
	if m.mode != modeImportPreview || !m.isError || m.diary.Owner != origOwner {
		t.Fatalf("expected failed safety backup to abort JSON replacement")
	}

	m.store = origStore
	m = pressKey(m, "enter")
	if m.mode != modeNormal || m.diary.Owner != "ImportedOwner" {
		t.Fatalf("JSON replacement failed after restoring store")
	}

	zipPath := filepath.Join(tmpDir, "export_bundle.zip")
	m = pressKey(m, "e")
	m.inputs[0].SetValue(zipPath)
	m = pressKey(m, "enter")
	if info, err := os.Stat(zipPath); err != nil || info.Size() == 0 {
		t.Fatalf("expected non-empty exported ZIP at %s", zipPath)
	}
}

func TestCompactAndUltraNarrowLayoutHitTesting(t *testing.T) {
	m := newTestModel(t)
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m.SetNowFunc(func() time.Time { return fixedNow })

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

	tabRows := m.renderedTabRows()
	clickX, clickY := -1, -1
	for rIdx, row := range tabRows {
		x := layoutLeftPad
		for _, seg := range row {
			if seg.tab == tabSchedule {
				clickX = x + 1
				clickY = m.tabBarRowY() + rIdx
			}
			x += lipgloss.Width(seg.text)
		}
	}
	updated, _ = m.Update(tea.MouseClickMsg{X: clickX, Y: clickY, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.tab != tabSchedule {
		t.Fatalf("expected clicking wrapped Schedule tab to open tabSchedule, got %v", m.tab)
	}

	m.tab = tabFocus
	gridX, gridY := m.focusHeatmapOrigin(fixedNow)
	updated, _ = m.Update(tea.MouseClickMsg{X: gridX, Y: gridY, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.focus.selectedDate == "" {
		t.Fatalf("expected heatmap click at width 50 to select a calendar date")
	}
}
