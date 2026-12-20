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

	// Press 'a' inside Remarks -> opens dedicated 4-field Remark form.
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

	// Navigate to the 2nd remark, press 'r' to edit, then 'Esc' -> cursor must stay on index 1.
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

func TestBellsOverlaySubtasksRecurrencePrimaryYearAndArchiveGuard(t *testing.T) {
	fixedNow := time.Date(2026, 12, 21, 8, 45, 0, 0, time.Local) // Monday 08:45 -> in class
	m := newTestModel(t, WithNowFunc(func() time.Time { return fixedNow }))

	view := m.View()
	if !strings.Contains(view.Content, "Now in class: Mathematics") || !strings.Contains(view.WindowTitle, "Mathematics") {
		t.Fatalf("expected live class banner and window title at Mon 08:45")
	}

	// Bells overlay inside Schedule (g -> add bell slot -> reset).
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
	if _, ok := m.activeOverlay.(*bellsOverlay); !ok || len(m.diary.BellSchedule) != 8 {
		t.Fatalf("failed to add 8th bell slot: ov=%T len=%d status=%q", m.activeOverlay, len(m.diary.BellSchedule), m.statusMsg)
	}
	m = pressKey(m, "R")
	if len(m.diary.BellSchedule) != 7 {
		t.Fatalf("expected ResetBellSchedule to restore 7 slots, got %d", len(m.diary.BellSchedule))
	}
	m = pressKey(m, "esc")

	// Subtasks checklist ('s' in Homework) & recurring HW completion.
	m = pressKey(m, "3")
	hwsBefore := len(m.diary.Homeworks)
	m = pressKey(m, "s")
	if _, ok := m.activeOverlay.(*subtasksOverlay); !ok {
		t.Fatalf("expected subtasksOverlay, got %T", m.activeOverlay)
	}
	m = pressKey(m, "a")
	m.activeOverlay.(*formOverlay).setValue("title", "Check answers")
	m = pressKey(m, "enter")
	if _, ok := m.activeOverlay.(*subtasksOverlay); !ok {
		t.Fatalf("expected return to subtasksOverlay after adding subtask")
	}
	m = pressKey(m, "space")
	m = pressKey(m, "esc")

	m = pressKey(m, "space")
	if len(m.diary.Homeworks) != hwsBefore+1 {
		t.Fatalf("expected completing recurring HW to spawn next occurrence, count=%d/%d", len(m.diary.Homeworks), hwsBefore+1)
	}
	m = pressKey(m, "u")
	if len(m.diary.Homeworks) != hwsBefore {
		t.Fatalf("expected single Undo to revert recurring HW completion + spawn")
	}

	// Academic Years overlay ('Y'): add year, switch to archived year, verify F guard on Dashboard, promote primary ('m').
	m = pressKey(m, "Y")
	if _, ok := m.activeOverlay.(*yearsOverlay); !ok {
		t.Fatalf("expected yearsOverlay, got %T", m.activeOverlay)
	}
	m = pressKey(m, "p")
	if m.diary.ActiveYearConfig().PeriodMode != domain.PeriodModeTrimesters {
		t.Fatalf("expected period mode trimesters after 'p', got %q", m.diary.ActiveYearConfig().PeriodMode)
	}
	m = pressKey(m, "a")
	m.activeOverlay.(*formOverlay).setValue("year", "2028/2029")
	m = pressKey(m, "enter")
	if _, ok := m.activeOverlay.(*yearsOverlay); !ok || m.diary.ActiveYear() != "2028/2029" || m.diary.PrimaryYear() != "2028/2029" {
		t.Fatalf("expected new active+primary year 2028/2029, got ov=%T active=%q primary=%q", m.activeOverlay, m.diary.ActiveYear(), m.diary.PrimaryYear())
	}

	// Switch to previous year (index 0) and verify Dashboard 'F' is blocked in archive mode.
	m.activeOverlay.(*yearsOverlay).cursor = 0
	m = pressKey(m, "enter")
	m = pressKey(m, "1")
	m = pressKey(m, "F")
	if m.tab != tabDashboard || !m.isError {
		t.Fatalf("pressing F on archived Dashboard should stay on Dashboard with error, got tab=%v err=%v", m.tab, m.isError)
	}

	// Re-open Years overlay and press 'm' to set active year as PrimaryYear.
	m = pressKey(m, "Y")
	m = pressKey(m, "m")
	if !m.diary.IsPrimaryYear() {
		t.Fatalf("expected 'm' in yearsOverlay to promote selected year to PrimaryYear")
	}
	m = pressKey(m, "esc")
}

func TestGradingScaleCyclingAndCustomThemeRegistryCaseInsensitive(t *testing.T) {
	raw := `[{"name":"solar-test","dark":true,"accent_bg":"#268BD2","green":"not-a-hex"}]`
	parsed := ParseCustomThemesJSON([]byte(raw))
	if len(parsed) != 1 || parsed[0].Name != "solar-test" {
		t.Fatalf("ParseCustomThemesJSON failed: %+v", parsed)
	}
	reg := NewThemeRegistryWith(parsed)

	// Built-in theme lookup must be case-insensitive.
	if th := NewTheme("DARK", false, reg); th.Name != "dark" || !th.IsDark {
		t.Fatalf("expected case-insensitive built-in theme lookup for 'DARK', got %q dark=%v", th.Name, th.IsDark)
	}

	m := newTestModel(t, WithThemeRegistry(reg))
	m = pressKey(m, "S")
	if yc := m.diary.ActiveYearConfig(); yc.GradingScale != domain.Scale10 || yc.Thresholds[2] != 8.50 {
		t.Fatalf("expected 10-point scale after S, got %+v", yc)
	}

	all := reg.Names()
	if len(all) != len(BuiltinThemes)+1 || all[len(all)-1] != "solar-test" {
		t.Fatalf("expected custom theme appended to reg.Names(): %v", all)
	}
	for range len(all) {
		m = pressKey(m, "t")
		if m.theme.Name == "solar-test" {
			return
		}
	}
	t.Fatalf("cycling theme with 't' never reached custom theme 'solar-test'")
}

func TestOnboardingWizardBackCycleAndCorruptedDBRecoveryModels(t *testing.T) {
	reg := NewEmptyThemeRegistry()

	wiz := NewOnboardingModel("/tmp/new.db", "en", reg)
	u, _ := wiz.Update(tea.KeyPressMsg{Code: '2', Text: "2"})
	u, _ = u.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	// Press 'left' on step 1 -> Quarters cycles backward to Semesters!
	u, _ = u.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	u, _ = u.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	w := u.(OnboardingModel)
	w.ownerInput.SetValue("Maria")
	u, _ = w.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	w = u.(OnboardingModel)
	d, ok := w.Result()
	if !ok || d == nil || d.Owner != "Maria" || d.ActiveYearConfig().PeriodMode != domain.PeriodModeSemesters || len(d.Grades) != 0 {
		t.Fatalf("unexpected clean onboarding result: ok=%v diary=%+v", ok, d)
	}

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
	if !errors.Is(openErr, storage.ErrDatabaseCorrupted) {
		t.Fatalf("expected ErrDatabaseCorrupted, got %v", openErr)
	}

	rec := NewRecoveryModel(dbPath, openErr, "en", reg)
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

func TestGradeFormCategoryValidationAndAutoFillWeight(t *testing.T) {
	m := newTestModel(t)
	m = pressKey(m, "2")
	m = pressKey(m, "a")
	form := m.activeOverlay.(*formOverlay)
	form.setValue("subject", "Chemistry")
	form.setValue("value", "5")
	form.setValue("category", "typo-cat")

	// Submitting an unrecognized category must keep the form open with an error.
	m = pressKey(m, "ctrl+s")
	if _, ok := m.activeOverlay.(*formOverlay); !ok || !m.isError {
		t.Fatalf("expected unrecognized category to fail validation, ov=%T err=%v", m.activeOverlay, m.isError)
	}

	// Fix category to valid "exam", Tab to weight -> auto-fills "3".
	form.setValue("category", "exam")
	form.focusByID("category")
	m = pressKey(m, "tab")
	if form.fields[form.focusIdx].id != "weight" || form.value("weight") != "3" {
		t.Fatalf("expected Tab from category to focus weight pre-filled with '3', got field=%q val=%q",
			form.fields[form.focusIdx].id, form.value("weight"))
	}

	form.setValue("comment", "Midterm")
	m = pressKey(m, "ctrl+s")
	if m.activeOverlay != nil || m.isError {
		t.Fatalf("grade submit failed: ov=%T err=%v msg=%q", m.activeOverlay, m.isError, m.statusMsg)
	}
	last := m.diary.Grades[len(m.diary.Grades)-1]
	if last.Category != domain.GradeCatExam || last.Weight != 3.0 {
		t.Fatalf("expected category=exam weight=3.0, got cat=%q weight=%.2f", last.Category, last.Weight)
	}
}

func TestEmptyNoteDoesNotPolluteUndoAndSessionOverridesPersistOriginalPrefs(t *testing.T) {
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := domain.NewDemoDiary("en", fixedNow)
	storePath := filepath.Join(t.TempDir(), "session.json")
	store := storage.NewJSONStore(storePath, "en")
	if err := store.Save(d); err != nil {
		t.Fatalf("save: %v", err)
	}

	m := NewModel(d, store,
		WithThemeRegistry(NewEmptyThemeRegistry()),
		WithNowFunc(func() time.Time { return fixedNow }),
		WithNotifyFunc(nil),
		WithSessionYear("2025/2026"),
		WithSessionLang("ru"),
	)

	// Submitting empty note for a subject without an existing note must NOT push Undo.
	m = pressKey(m, "2")
	m = pressKey(m, "n")
	form := m.activeOverlay.(*formOverlay)
	form.setValue("teacher", "")
	form.setValue("goal", "")
	form.setValue("notes", "")
	m = pressKey(m, "ctrl+s")
	if m.history.UndoLen() != 0 {
		t.Fatalf("empty no-op note save should not push Undo entry, got len=%d", m.history.UndoLen())
	}

	// Mutating a grade while session -year/-lang overrides are active must NOT overwrite stored prefs on disk.
	m = pressKey(m, "d")
	ro, err := storage.OpenReadOnly(storePath)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	reloaded, err := ro.Load()
	_ = ro.Close()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if reloaded.Settings.ActiveYear != "2026/2027" || reloaded.Settings.Language != "en" {
		t.Fatalf("session overrides leaked onto disk: year=%q lang=%q", reloaded.Settings.ActiveYear, reloaded.Settings.Language)
	}
}

func TestMidnightRolloverClampsCursorsNoPanic(t *testing.T) {
	curNow := time.Date(2026, 12, 19, 23, 59, 0, 0, time.Local)
	m := newTestModel(t, WithNowFunc(func() time.Time { return curNow }))

	m = pressKey(m, "4") // tabExams (3 upcoming exams in demo)
	m = pressKey(m, "down")
	m = pressKey(m, "down")
	if m.examCursor != 2 {
		t.Fatalf("expected examCursor=2, got %d", m.examCursor)
	}

	// Advance clock past all demo exam dates and fire clockTickMsg.
	curNow = time.Date(2027, 2, 1, 0, 1, 0, 0, time.Local)
	updated, _ := m.Update(clockTickMsg(curNow))
	m = updated.(Model)
	if m.examCursor != 0 {
		t.Fatalf("expected clockTickMsg to clamp examCursor to 0, got %d", m.examCursor)
	}

	// Pressing edit/delete/toggle/focus on now-empty list must not panic.
	for _, k := range []string{"r", "d", "space", "enter", "F"} {
		m = pressKey(m, k)
	}
}

func TestCalendarViewClickShiftMonthEndOfMonthAndClipboardOSC52Fallback(t *testing.T) {
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	var copied string
	m := newTestModel(t,
		WithNowFunc(func() time.Time { return fixedNow }),
		WithCopyFunc(func(s string) error {
			copied = s
			return nil
		}),
	)

	m.diary.AddExam(domain.ExamInput{Subject: "Mathematics", Title: "Test A", Kind: "Test", Date: "2026-12-20", Room: "304"}, fixedNow)
	m.diary.AddExam(domain.ExamInput{Subject: "Physics", Title: "Test B", Kind: "Quiz", Date: "2026-12-20", Room: "212"}, fixedNow)
	m.cache.Invalidate()

	m = pressKey(m, "K")
	calOv, ok := m.activeOverlay.(*calendarOverlay)
	if !ok {
		t.Fatalf("expected calendarOverlay, got %T", m.activeOverlay)
	}

	// Verify shiftMonth does not skip February from Jan 31 or stay in March from Mar 31.
	calOv.date = time.Date(2026, 1, 31, 0, 0, 0, 0, time.Local)
	m = pressKey(m, "]")
	if calOv.date.Format("2006-01-02") != "2026-02-28" {
		t.Fatalf("Jan 31 + 1 month should clamp to 2026-02-28, got %s", calOv.date.Format("2006-01-02"))
	}
	calOv.date = time.Date(2026, 3, 31, 0, 0, 0, 0, time.Local)
	m = pressKey(m, "[")
	if calOv.date.Format("2006-01-02") != "2026-02-28" {
		t.Fatalf("Mar 31 - 1 month should clamp to 2026-02-28, got %s", calOv.date.Format("2006-01-02"))
	}
	m = pressKey(m, "0") // Back to 2026-12-19

	_ = m.View()
	hitsBefore, missesBefore := m.cache.Metrics()
	_ = m.View()
	hitsAfter, missesAfter := m.cache.Metrics()
	if hitsAfter <= hitsBefore || missesAfter != missesBefore {
		t.Fatalf("expected calendar render to hit viewCache")
	}

	gridX, gridY := calOv.gridOrigin(m, fixedNow)
	cellW := calOv.cellWidth(m)
	updated, _ := m.Update(tea.MouseClickMsg{
		X:      gridX + 6*cellW + 1,
		Y:      gridY + 2,
		Button: tea.MouseLeft,
	})
	m = updated.(Model)
	if calOv.date.Format("2006-01-02") != "2026-12-20" {
		t.Fatalf("expected calendar click to select 2026-12-20, got %s", calOv.date.Format("2006-12-20"))
	}

	m = pressKey(m, "y")
	if !strings.Contains(copied, "2026-12-20") || !strings.Contains(copied, "Test A") {
		t.Fatalf("expected calendar yank to copy agenda, got %q", copied)
	}

	m.copyFn = func(string) error { return errors.New("no clipboard binary") }
	m = pressKey(m, "esc")
	m = pressKey(m, "7")
	m.dayCursor = 0
	m, cmd := pressKeyCmd(m, "y")
	if m.isError || cmd == nil {
		t.Fatalf("expected OSC 52 fallback tea.Cmd on clipboard error")
	}
}

func TestFocusPomodoroCompletionNoGeneralSubjectLeak(t *testing.T) {
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m := newTestModel(t, WithNowFunc(func() time.Time { return fixedNow }))

	m = pressKey(m, "6") // tabFocus, default subject = "" (General Study)
	m = pressKey(m, "space")
	if !m.focus.running {
		t.Fatalf("expected focus timer running")
	}

	// Simulate timer reaching deadline.
	doneAt := m.focus.deadline.Add(time.Second)
	updated, _ := m.Update(focusTickMsg{id: m.focus.tickID, at: doneAt})
	m = updated.(Model)
	if m.focus.running || !m.focus.onBreak {
		t.Fatalf("expected work block completion to stop timer and enter break phase")
	}

	lastSess := m.diary.StudySessions[len(m.diary.StudySessions)-1]
	if lastSess.Subject != "" {
		t.Fatalf("general Pomodoro session must store empty Subject, got %q", lastSess.Subject)
	}
	for _, s := range m.diary.UniqueSubjects() {
		if s == m.tr.Focus.GeneralSubj {
			t.Fatalf("General Study leaked into UniqueSubjects: %v", m.diary.UniqueSubjects())
		}
	}
}

func TestPaletteQuickAddWithRecurrenceAndPreservedWords(t *testing.T) {
	m := newTestModel(t)
	origGrades := len(m.diary.Grades)
	origHW := len(m.diary.Homeworks)

	m = pressKey(m, ":")
	pal := m.activeOverlay.(*paletteOverlay)
	pal.input.SetValue("add Math 9")
	if !strings.Contains(m.View().Content, "Syntax: add") {
		t.Fatalf("expected syntax hint in palette view")
	}
	m = pressKey(m, "enter")
	if _, ok := m.activeOverlay.(*paletteOverlay); !ok || !m.isError {
		t.Fatalf("expected invalid quick-add Enter to keep palette open with error")
	}

	// Word "draft" inside comment text must NOT be eaten or toggle draft mode.
	pal.input.SetValue(`add "Computer Science" 5 @test First draft of lab`)
	m = pressKey(m, "enter")
	if m.activeOverlay != nil || len(m.diary.Grades) != origGrades+1 {
		t.Fatalf("quick-add grade failed: status=%q", m.statusMsg)
	}
	addedG := m.diary.Grades[len(m.diary.Grades)-1]
	if addedG.Draft || addedG.Comment != "First draft of lab" {
		t.Fatalf("word 'draft' inside comment was misparsed: draft=%v comment=%q", addedG.Draft, addedG.Comment)
	}

	// Leading modifiers work, while trailing "!" inside task text is preserved.
	m = pressKey(m, ":")
	m.activeOverlay.(*paletteOverlay).input.SetValue(`hw Mathematics +3d ! @biweekly Read chapter 7`)
	m = pressKey(m, "enter")
	if len(m.diary.Homeworks) != origHW+1 {
		t.Fatalf("quick-add HW failed: status=%q", m.statusMsg)
	}
	addedHW := m.diary.Homeworks[len(m.diary.Homeworks)-1]
	if !addedHW.Priority || addedHW.Recurrence != domain.RecurrenceBiweekly || addedHW.DueDate != "2026-12-22" {
		t.Fatalf("unexpected quick-added recurring HW: %+v", addedHW)
	}
}

func TestCalculatorApplyClearsRiskFilterInsteadOfBlankView(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Tester", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	d.AddGrade(domain.GradeInput{Subject: "Math", Value: 5, Weight: 1.0, Period: 2, Comment: "OK", Date: now}, now)
	d.AddGrade(domain.GradeInput{Subject: "Physics", Value: 3, Weight: 1.0, Period: 2, Comment: "Risk", Date: now}, now)

	store := storage.NewJSONStore(filepath.Join(t.TempDir(), "calc.json"), "en")
	_ = store.Save(d)
	m := NewModel(d, store, WithThemeRegistry(NewEmptyThemeRegistry()), WithNotifyFunc(nil), WithNowFunc(func() time.Time { return now }))

	m = pressKey(m, "5")
	m = pressKey(m, "o")
	m = pressKey(m, "c")
	calcOv, ok := m.activeOverlay.(*calcOverlay)
	if !ok || !calcOv.filtered {
		t.Fatalf("expected filtered calcOverlay on Physics")
	}

	m = pressKey(m, "3")
	m = pressKey(m, "3")
	m = pressKey(m, "A")
	if calcOv.filtered || m.activeOverlay == nil {
		t.Fatalf("expected calculator to stay open and drop empty risk filter")
	}
	if !strings.Contains(strings.ToUpper(m.View().Content), "PHYSICS") {
		t.Fatalf("expected non-empty calculator view focused on Physics after Apply")
	}
}

func TestImportDiffPreviewDedupNoEmptyUndoBackupFailureAndZIPExport(t *testing.T) {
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
	m = pressKey(m, "space")
	if impOv.preview.SkipDuplicates {
		t.Fatalf("expected Space to toggle SkipDuplicates OFF")
	}
	m = pressKey(m, "space")
	m = pressKey(m, "enter")
	if len(m.diary.Grades) != origGrades || m.history.UndoLen() != 0 {
		t.Fatalf("expected 0 new grades and 0 undo entries when skipping all duplicates, got grades=%d undo=%d",
			len(m.diary.Grades), m.history.UndoLen())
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

func TestHistorySnapshotsAttendanceOverlaysAndVisualWidthTruncate(t *testing.T) {
	// Visual-width truncate must respect wide emoji/CJK cells.
	clipped := truncate("Solve [⏱ 25m] задач ⚠ extra", 12)
	if w := lipgloss.Width(clipped); w > 12 {
		t.Fatalf("truncate exceeded visual cell width 12: got %d (%q)", w, clipped)
	}

	m := newTestModel(t)

	// Snapshots overlay: freeze current period, then unfreeze.
	m = pressKey(m, "Z")
	if _, ok := m.activeOverlay.(*snapshotsOverlay); !ok {
		t.Fatalf("expected snapshotsOverlay")
	}
	m = pressKey(m, "enter")
	if m.diary.ActiveYearSnapshotsCount() != 1 {
		t.Fatalf("expected 1 frozen period snapshot")
	}
	m = pressKey(m, "d")
	if m.diary.ActiveYearSnapshotsCount() != 0 {
		t.Fatalf("expected 0 frozen period snapshots after unfreeze")
	}
	m = pressKey(m, "esc")

	// History overlay: inspect & revert one step.
	m = pressKey(m, "U")
	if _, ok := m.activeOverlay.(*historyOverlay); !ok {
		t.Fatalf("expected historyOverlay")
	}
	m = pressKey(m, "enter")
	if m.activeOverlay != nil || m.diary.ActiveYearSnapshotsCount() != 1 {
		t.Fatalf("expected reverting 1 step from historyOverlay to restore frozen snapshot")
	}

	// Attendance overlay: cycle kind & delete.
	origAtt := len(m.diary.Attendance)
	m = pressKey(m, "A")
	if _, ok := m.activeOverlay.(*attendanceOverlay); !ok {
		t.Fatalf("expected attendanceOverlay")
	}
	m = pressKey(m, "space")
	m = pressKey(m, "d")
	if len(m.diary.Attendance) != origAtt-1 {
		t.Fatalf("expected attendance delete to remove 1 record")
	}
	m = pressKey(m, "esc")
}

func TestCompactAndUltraNarrowLayoutHitTesting(t *testing.T) {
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
