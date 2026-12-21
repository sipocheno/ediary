package tui

import (
	"errors"
	"image/color"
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

type failingUpdateStore struct {
	storage.Store
	updateErr error
}

func (f failingUpdateStore) Update(func(*domain.Diary) error) (*domain.Diary, error) {
	return nil, f.updateErr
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
	case "ctrl+e":
		msg = tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl}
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

func TestExternalSyncIgnoresBotStateClearsUndoPreservesPausedTimerAndClosesDeletedSubtasks(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "sync.db")
	fixedNow := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)

	tuiStore, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite tuiStore: %v", err)
	}
	defer tuiStore.Close()

	dInit := domain.NewEmptyDiary("Alex", domain.DefaultSettings(fixedNow), domain.DefaultYearConfig("2026/2027"), fixedNow)
	dInit.AddGrade(domain.GradeInput{Subject: "Mathematics", Value: 5, Weight: 1, Period: 2, Comment: "Initial", Date: fixedNow}, fixedNow)
	hwID := dInit.AddHomework(domain.HomeworkInput{Subject: "Mathematics", Task: "Sheet 1", DueDate: "2026-12-22"}, fixedNow)
	dInit.AddSubtask(hwID, "Step 1", fixedNow)
	if err := tuiStore.Save(dInit); err != nil {
		t.Fatalf("Save initial diary: %v", err)
	}

	curNow := fixedNow
	m := NewModel(dInit, tuiStore,
		WithThemeRegistry(NewEmptyThemeRegistry()),
		WithAppConfig(config.Default()),
		WithNowFunc(func() time.Time { return curNow }),
		WithNotifyFunc(nil),
	)

	botStore, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite botStore: %v", err)
	}
	defer botStore.Close()

	// Create a local Undo entry so we can verify bot_state doesn't clear it, while real external sync does.
	m = pressKey(m, ":")
	m.activeOverlay.(*paletteOverlay).input.SetValue("add Physics 5 Local grade")
	m = pressKey(m, "enter")
	if m.history.UndoLen() != 1 {
		t.Fatalf("expected 1 Undo entry after local quick-add, got %d", m.history.UndoLen())
	}

	// 1. Bot writes to bot_state (e.g. update_offset) -> TUI must NOT falsely reload or clear Undo!
	if err := botStore.SetBotState("update_offset", "555"); err != nil {
		t.Fatalf("botStore SetBotState: %v", err)
	}
	statusBefore := m.statusMsg
	updated, _ := m.Update(syncTickMsg(curNow.Add(2 * time.Second)))
	m = updated.(Model)
	if m.statusMsg != statusBefore || m.history.UndoLen() != 1 {
		t.Fatalf("bot_state write falsely triggered TUI sync: status=%q undo=%d", m.statusMsg, m.history.UndoLen())
	}

	// 2. Start Pomodoro, advance 2 minutes, then pause it.
	m = pressKey(m, "6")
	m = pressKey(m, "space")
	curNow = curNow.Add(2 * time.Minute)
	m = pressKey(m, "space")
	if m.focus.running || m.diary.ActiveTimer == nil || m.diary.ActiveTimer.Running {
		t.Fatalf("expected paused Pomodoro persisted in ActiveTimer")
	}
	pausedClock := m.focus.formatClock()

	// 3. Open subtasksOverlay for hwID, then delete hwID and add a grade from botStore.
	m = pressKey(m, "3")
	m = pressKey(m, "s")
	if _, ok := m.activeOverlay.(*subtasksOverlay); !ok {
		t.Fatalf("expected subtasksOverlay open")
	}

	if _, err := botStore.Update(func(d *domain.Diary) error {
		d.DeleteHomeworkByID(hwID, curNow)
		d.AddGrade(domain.GradeInput{Subject: "Biology", Value: 4, Weight: 2, Period: 2, Comment: "From Telegram", Date: curNow}, curNow)
		return nil
	}); err != nil {
		t.Fatalf("botStore Update: %v", err)
	}

	// 4. syncTickMsg pulls external changes, clears Undo, preserves paused Pomodoro, and closes deleted subtasksOverlay!
	updated, _ = m.Update(syncTickMsg(curNow.Add(2 * time.Second)))
	m = updated.(Model)
	if m.activeOverlay != nil {
		t.Fatalf("expected subtasksOverlay to auto-close when parent HW was deleted externally, got %T", m.activeOverlay)
	}
	if m.history.UndoLen() != 0 {
		t.Fatalf("expected Undo stack to clear on external sync so 'u' cannot clobber external writes, got %d", m.history.UndoLen())
	}
	if m.diary.ActiveTimer == nil || m.diary.ActiveTimer.Running || m.focus.formatClock() != pausedClock {
		t.Fatalf("expected paused Pomodoro timer (%s) preserved across external sync, got timer=%+v clock=%s",
			pausedClock, m.diary.ActiveTimer, m.focus.formatClock())
	}

	// Pressing 'u' now must be a no-op and keep Biology grade intact!
	m = pressKey(m, "u")
	if len(m.diary.Grades) != 3 {
		t.Fatalf("Undo after external sync must not remove external Biology grade: grades=%d", len(m.diary.Grades))
	}

	// 5. Open a formOverlay (editing grade input) -> external write must be deferred until form closes.
	m = pressKey(m, "2")
	m = pressKey(m, "a")
	if !m.isEditingForm() {
		t.Fatalf("expected active formOverlay")
	}
	if _, err := botStore.Update(func(d *domain.Diary) error {
		d.AddHomework(domain.HomeworkInput{Subject: "Chemistry", Task: "From Bot HW", DueDate: "2026-12-22"}, curNow)
		return nil
	}); err != nil {
		t.Fatalf("botStore Update #2: %v", err)
	}

	updated, _ = m.Update(syncTickMsg(curNow.Add(4 * time.Second)))
	m = updated.(Model)
	if !m.pendingExternalSync || len(m.diary.Homeworks) != 0 {
		t.Fatalf("expected sync to defer while formOverlay is open: pending=%v hws=%d", m.pendingExternalSync, len(m.diary.Homeworks))
	}

	m = pressKey(m, "esc")
	if m.pendingExternalSync || len(m.diary.Homeworks) != 1 || m.diary.Homeworks[0].Task != "From Bot HW" {
		t.Fatalf("expected deferred external sync on form close: pending=%v hws=%+v", m.pendingExternalSync, m.diary.Homeworks)
	}

	// 6. External write right before a local TUI mutation (before next syncTickMsg) must NOT be clobbered.
	if _, err := botStore.Update(func(d *domain.Diary) error {
		d.AddRemark(domain.RemarkInput{Subject: "History", Period: 2, Text: "Bot remark", Date: curNow}, curNow)
		return nil
	}); err != nil {
		t.Fatalf("botStore Update #3: %v", err)
	}

	m = pressKey(m, ":")
	m.activeOverlay.(*paletteOverlay).input.SetValue("add Art 5 TUI grade")
	m = pressKey(m, "enter")

	finalCheck, _, err := botStore.Reload()
	if err != nil {
		t.Fatalf("botStore final Reload: %v", err)
	}
	if len(finalCheck.Grades) != 4 || len(finalCheck.Remarks) != 1 || finalCheck.Remarks[0].Text != "Bot remark" {
		t.Fatalf("local TUI mutation clobbered external remark: grades=%d remarks=%+v", len(finalCheck.Grades), finalCheck.Remarks)
	}
}

func TestEditExternallyDeletedRecordShowsErrorAndCalcKeepsSubjectOnSync(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "edit_deleted.db")
	fixedNow := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)

	tuiStore, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite tuiStore: %v", err)
	}
	defer tuiStore.Close()

	dInit := domain.NewEmptyDiary("Alex", domain.DefaultSettings(fixedNow), domain.DefaultYearConfig("2026/2027"), fixedNow)
	gID := dInit.AddGrade(domain.GradeInput{Subject: "Physics", Value: 4, Weight: 1, Period: 2, Date: fixedNow}, fixedNow)
	dInit.AddGrade(domain.GradeInput{Subject: "Mathematics", Value: 5, Weight: 1, Period: 2, Date: fixedNow}, fixedNow)
	if err := tuiStore.Save(dInit); err != nil {
		t.Fatalf("Save: %v", err)
	}

	botStore, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite botStore: %v", err)
	}
	defer botStore.Close()

	m := NewModel(dInit, tuiStore,
		WithThemeRegistry(NewEmptyThemeRegistry()),
		WithAppConfig(config.Default()),
		WithNowFunc(func() time.Time { return fixedNow }),
		WithNotifyFunc(nil),
	)

	// Open edit form for Physics grade, then delete it externally via botStore, then submit form.
	m = pressKey(m, "2")
	m.selectEntryByID(false, gID)
	m = pressKey(m, "r")
	form, ok := m.activeOverlay.(*formOverlay)
	if !ok {
		t.Fatalf("expected edit grade formOverlay")
	}
	form.setValue("value", "5")

	if _, err := botStore.Update(func(d *domain.Diary) error {
		d.DeleteGradeByID(gID, fixedNow)
		return nil
	}); err != nil {
		t.Fatalf("external delete grade: %v", err)
	}

	m = pressKey(m, "ctrl+s")
	if !m.isError || m.statusMsg != m.tr.Errors.RecordNotFound {
		t.Fatalf("expected RecordNotFound error when editing externally deleted grade, got err=%v status=%q", m.isError, m.statusMsg)
	}

	// Open Calculator on Mathematics, add an alphabetically earlier subject "Algebra" externally,
	// sync -> calcOverlay must stay pinned to Mathematics (not drift to Algebra).
	m = pressKey(m, "5")
	m = pressKey(m, "c")
	calcOv := m.activeOverlay.(*calcOverlay)
	if calcOv.subject != "Mathematics" {
		t.Fatalf("expected calculator on Mathematics, got %q", calcOv.subject)
	}
	m = pressKey(m, "4") // add simulated grade

	if _, err := botStore.Update(func(d *domain.Diary) error {
		d.AddGrade(domain.GradeInput{Subject: "Algebra", Value: 3, Weight: 1, Period: 2, Date: fixedNow}, fixedNow)
		return nil
	}); err != nil {
		t.Fatalf("external add Algebra: %v", err)
	}
	updated, _ := m.Update(syncTickMsg(fixedNow.Add(2 * time.Second)))
	m = updated.(Model)
	calcOv = m.activeOverlay.(*calcOverlay)
	if calcOv.subject != "Mathematics" || len(calcOv.simGrades) != 1 {
		t.Fatalf("calculator drifted off Mathematics after external insert: subject=%q sim=%d", calcOv.subject, len(calcOv.simGrades))
	}
}

func TestPersistFocusTimerErrorSurfacesAndScheduleUsesBellNumbers(t *testing.T) {
	fixedNow := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	m := newTestModel(t, WithNowFunc(func() time.Time { return fixedNow }))

	// 1. Schedule table displays real BellSchedule lesson number (3. for 10:25) even if it's the 1st lesson of the day.
	m.diary.Schedule = []domain.Lesson{
		{ID: 1, Day: 0, StartTime: "10:25", Subject: "Physics", Room: "212"},
	}
	m.dayCursor = 0
	m.cache.Invalidate()
	m = pressKey(m, "7")
	schedView := stripANSI(m.View().Content)
	if !strings.Contains(schedView, "▸ 3.") {
		t.Fatalf("expected bell lesson number '3.' for 10:25 lesson in schedule table:\n%s", schedView)
	}

	// 2. Failing persistFocusTimer surfaces SaveErr in status bar instead of silently ignoring it.
	m = pressKey(m, "6")
	m.store = failingUpdateStore{Store: m.store, updateErr: errors.New("readonly disk")}
	m = pressKey(m, "space")
	if !m.isError || !strings.Contains(m.statusMsg, "readonly disk") {
		t.Fatalf("expected persistFocusTimer error in status bar, got err=%v msg=%q", m.isError, m.statusMsg)
	}
}

func TestInteractiveDashboardAndGlobalGPAPlanner(t *testing.T) {
	m := newTestModel(t)

	items := m.dashboardInteractiveItems(m.now())
	if len(items) < 2 || items[0].kind != dashItemQueueHW {
		t.Fatalf("expected Smart Queue HW as first interactive dashboard item, got %+v", items)
	}
	hwID := items[0].id
	m = pressKey(m, "space")
	hw, ok := m.diary.GetHomeworkByID(hwID)
	if !ok || !hw.Done {
		t.Fatalf("expected Space on Dashboard to mark queue HW done")
	}

	items = m.dashboardInteractiveItems(m.now())
	riskIdx := -1
	for i, it := range items {
		if it.kind == dashItemRiskSubject {
			riskIdx = i
			break
		}
	}
	if riskIdx < 0 {
		t.Fatalf("expected at least one risk subject in dashboard items")
	}
	m.dashCursor = riskIdx
	m = pressKey(m, "enter")
	if _, ok := m.activeOverlay.(*subjectCardOverlay); !ok {
		t.Fatalf("expected Enter on dashboard risk subject to open subjectCardOverlay, got %T", m.activeOverlay)
	}
	m = pressKey(m, "esc")

	m.diary.UpsertSubjectNote("Physics", "Prof. Clark", "", 5, 5.0, m.now())
	m.diary.UpsertSubjectNote("Mathematics", "Dr. Smith", "", 5, 4.0, m.now())
	m.cache.Invalidate()

	m = pressKey(m, "G")
	planOv, ok := m.activeOverlay.(*gpaPlannerOverlay)
	if !ok || !planOv.useCredits {
		t.Fatalf("expected gpaPlannerOverlay defaulting to credits mode, got %T", m.activeOverlay)
	}
	origTarget := planOv.targetAvg
	m = pressKey(m, "+")
	if planOv.targetAvg <= origTarget {
		t.Fatalf("expected '+' to raise target GPA")
	}
	m = pressKey(m, "tab")
	if planOv.useCredits {
		t.Fatalf("expected Tab to switch GPA Planner to Overall Avg mode")
	}
	m = pressKey(m, "enter")
	if _, ok := m.activeOverlay.(*calcOverlay); !ok {
		t.Fatalf("expected Enter in GPA Planner to open calcOverlay, got %T", m.activeOverlay)
	}
}

func TestMultiSelectBulkActionsAndFilterClearsSelection(t *testing.T) {
	m := newTestModel(t)

	m = pressKey(m, "2")
	m.gradeCursor = 0
	m = pressKey(m, "v")
	if len(m.selGrades) != 1 {
		t.Fatalf("expected 1 selected grade, got %d", len(m.selGrades))
	}
	// Toggling subject filter 'f' must clear selection so hidden rows cannot be bulk-deleted.
	firstSubj := m.visibleGrades()[m.gradeCursor].Subject()
	m = pressKey(m, "f")
	if m.filters.searchQuery != firstSubj || len(m.selGrades) != 0 {
		t.Fatalf("expected 'f' in Grades to filter by %q and clear selection, got q=%q sel=%d", firstSubj, m.filters.searchQuery, len(m.selGrades))
	}
	m = pressKey(m, "f")
	if m.filters.searchQuery != "" {
		t.Fatalf("expected second 'f' to clear filter")
	}

	m.gradeCursor = 0
	m = pressKey(m, "v")
	m = pressKey(m, "v")
	if len(m.selGrades) != 2 {
		t.Fatalf("expected 2 selected grades, got %d", len(m.selGrades))
	}
	m = pressKey(m, ">")
	form, ok := m.activeOverlay.(*formOverlay)
	if !ok {
		t.Fatalf("expected bulk move period form on '>'")
	}
	form.setValue("period", "3")
	m = pressKey(m, "enter")
	if m.activeOverlay != nil || len(m.selGrades) != 0 {
		t.Fatalf("expected bulk move to succeed and clear selection: err=%v msg=%q", m.isError, m.statusMsg)
	}

	origTotal := len(m.diary.Grades) + len(m.diary.Remarks)
	m.gradeCursor = 0
	m = pressKey(m, "v")
	m = pressKey(m, "v")
	m = pressKey(m, "d")
	if len(m.diary.Grades)+len(m.diary.Remarks) != origTotal-2 || len(m.selGrades) != 0 {
		t.Fatalf("bulk delete failed: before=%d after=%d", origTotal, len(m.diary.Grades)+len(m.diary.Remarks))
	}

	m = pressKey(m, "3")
	m = pressKey(m, "V")
	if len(m.selHW) == 0 {
		t.Fatalf("expected 'V' to select all visible homeworks")
	}
	m = pressKey(m, "space")
	if len(m.selHW) != 0 {
		t.Fatalf("expected bulk HW complete to clear selection")
	}
}

func TestSubjectCardNavigationQuickHWRemarkAndYearsRenameDelete(t *testing.T) {
	m := newTestModel(t)

	m = pressKey(m, "5")
	m = pressKey(m, "I")
	card := m.activeOverlay.(*subjectCardOverlay)
	firstSubj := card.subject
	m = pressKey(m, "right")
	if card.subject == firstSubj {
		t.Fatalf("expected '→' in Subject Card to switch to next subject")
	}
	curSubj := card.subject

	origHW := len(m.diary.Homeworks)
	m = pressKey(m, "H")
	hwForm := m.activeOverlay.(*formOverlay)
	hwForm.setValue("task", "Card quick HW")
	m = pressKey(m, "ctrl+s")
	if _, ok := m.activeOverlay.(*subjectCardOverlay); !ok || len(m.diary.Homeworks) != origHW+1 {
		t.Fatalf("expected 'H' from subject card to add HW and return to card")
	}

	origRem := len(m.diary.Remarks)
	m = pressKey(m, "M")
	remForm := m.activeOverlay.(*formOverlay)
	remForm.setValue("text", "Card quick remark")
	m = pressKey(m, "ctrl+s")
	if card2, ok := m.activeOverlay.(*subjectCardOverlay); !ok || card2.subject != curSubj || len(m.diary.Remarks) != origRem+1 {
		t.Fatalf("expected 'M' from subject card to add remark and return to card")
	}
	m = pressKey(m, "esc")

	m = pressKey(m, "Y")
	origYears := len(m.diary.Years)
	yrOv := m.activeOverlay.(*yearsOverlay)
	yrOv.cursor = 0
	m = pressKey(m, "r")
	m.activeOverlay.(*formOverlay).setValue("year", "2024/2025")
	m = pressKey(m, "enter")
	if _, ok := m.activeOverlay.(*yearsOverlay); !ok || m.diary.Years[0].Year != "2024/2025" {
		t.Fatalf("year rename failed: ov=%T years=%+v", m.activeOverlay, m.diary.Years)
	}
	m = pressKey(m, "d")
	if len(m.diary.Years) != origYears-1 {
		t.Fatalf("year delete failed: expected %d years, got %d", origYears-1, len(m.diary.Years))
	}
}

func TestScheduleParityCopyDayGapsAndFocusEditPersistRestore(t *testing.T) {
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m := newTestModel(t, WithNowFunc(func() time.Time { return fixedNow }))

	m = pressKey(m, "7")
	m.dayCursor = 0
	m.lessonCursor = 0
	firstLessonID := m.visibleLessons()[0].ID
	m = pressKey(m, "p")
	foundParity := false
	for _, l := range m.diary.Schedule {
		if l.ID == firstLessonID && l.WeekParity == domain.WeekOdd {
			foundParity = true
		}
	}
	if !foundParity {
		t.Fatalf("expected 'p' on tabSchedule to cycle lesson parity to Odd")
	}

	m.diary.AddLesson(domain.LessonInput{Day: 0, StartTime: "13:20", Subject: "Club", Room: "101"}, fixedNow)
	m.cache.Invalidate()
	if !strings.Contains(m.View().Content, "Free window(s):") {
		t.Fatalf("expected free window gap banner on tabSchedule")
	}

	m = pressKey(m, "C")
	m.activeOverlay.(*formOverlay).setValue("day", "6")
	m = pressKey(m, "enter")
	if m.dayCursor != 5 || len(m.visibleLessons()) == 0 {
		t.Fatalf("expected Copy Day to populate Saturday schedule")
	}

	m = pressKey(m, "6")
	m = pressKey(m, "r")
	sForm, ok := m.activeOverlay.(*formOverlay)
	if !ok {
		t.Fatalf("expected edit study session form on 'r'")
	}
	sForm.setValue("minutes", "42")
	m = pressKey(m, "ctrl+s")
	if m.diary.RecentStudySessions("")[0].Minutes != 42 {
		t.Fatalf("expected edited study session duration 42")
	}

	sessX, sessY := m.focusSessionsOrigin(fixedNow)
	updated, _ := m.Update(tea.MouseClickMsg{X: sessX + 2, Y: sessY + 1, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.focus.sessionCursor != 1 {
		t.Fatalf("expected clicking 2nd focus session row to move cursor to 1, got %d", m.focus.sessionCursor)
	}

	m = pressKey(m, "space")
	if m.diary.ActiveTimer == nil || !m.diary.ActiveTimer.Running {
		t.Fatalf("expected running Pomodoro timer persisted into diary.ActiveTimer")
	}
	reloaded, err := m.store.Load()
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	later := fixedNow.Add(5 * time.Minute)
	m2 := NewModel(reloaded, m.store,
		WithThemeRegistry(NewEmptyThemeRegistry()),
		WithAppConfig(config.Default()),
		WithNowFunc(func() time.Time { return later }),
		WithNotifyFunc(nil),
	)
	if !m2.focus.running || m2.focus.formatClock() != "20:00" {
		t.Fatalf("expected restored running timer at 20:00, got running=%v clock=%s", m2.focus.running, m2.focus.formatClock())
	}

	afterEnd := fixedNow.Add(30 * time.Minute)
	origSessCount := len(reloaded.StudySessions)
	m3 := NewModel(reloaded.Clone(), m.store,
		WithThemeRegistry(NewEmptyThemeRegistry()),
		WithAppConfig(config.Default()),
		WithNowFunc(func() time.Time { return afterEnd }),
		WithNotifyFunc(nil),
	)
	if m3.focus.running || !m3.focus.onBreak || len(m3.diary.StudySessions) != origSessCount+1 {
		t.Fatalf("expected offline-finished Pomodoro to auto-log session and enter break")
	}
}

func TestHelpClickInsideDoesNotCloseAndFormCompletionCyclingAndICSImport(t *testing.T) {
	m := newTestModel(t)
	m.diary.AddGrade(domain.GradeInput{Subject: "Physics Lab", Value: 5, Weight: 1, Period: 2, Date: m.now()}, m.now())
	m.cache.Invalidate()

	m = pressKey(m, "?")
	updated, _ := m.Update(tea.MouseClickMsg{X: layoutLeftPad + 10, Y: m.contentStartY() + 3, Button: tea.MouseLeft})
	m = updated.(Model)
	if _, ok := m.activeOverlay.(*helpOverlay); !ok {
		t.Fatalf("clicking inside help modal must not close it")
	}
	updated, _ = m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.activeOverlay != nil {
		t.Fatalf("clicking outside help modal should close it")
	}

	m = pressKey(m, "2")
	m = pressKey(m, "a")
	form := m.activeOverlay.(*formOverlay)
	form.setValue("subject", "Phys")
	m = pressKey(m, "ctrl+e")
	first := form.value("subject")
	m = pressKey(m, "ctrl+e")
	second := form.value("subject")
	if first != "Physics" || second != "Physics Lab" {
		t.Fatalf("expected cycling autocomplete Physics -> Physics Lab, got %q -> %q", first, second)
	}
	m = pressKey(m, "esc")

	tmpDir := t.TempDir()
	icsPath := filepath.Join(tmpDir, "my_classes.ics")
	if _, err := storage.Export(m.diary, storage.ExportOptions{Filename: icsPath, Now: m.now()}, i18n.Get("en")); err != nil {
		t.Fatalf("export ICS: %v", err)
	}
	m.diary.Schedule = nil
	m.diary.BellSchedule = nil
	_ = m.store.Save(m.diary)
	m.cache.Invalidate()

	m = pressKey(m, "i")
	impForm := m.activeOverlay.(*formOverlay)
	impForm.setValue("path", filepath.Join(tmpDir, "my_c"))
	m = pressKey(m, "tab")
	if impForm.value("path") != icsPath {
		t.Fatalf("expected Tab path completion to resolve %q, got %q", icsPath, impForm.value("path"))
	}
	m = pressKey(m, "enter")
	if _, ok := m.activeOverlay.(*importPreviewOverlay); !ok {
		t.Fatalf("expected importPreviewOverlay for .ics file, got %T", m.activeOverlay)
	}
	m = pressKey(m, "enter")
	if m.activeOverlay != nil || len(m.diary.Schedule) == 0 || len(m.diary.BellSchedule) == 0 {
		t.Fatalf("expected ICS import to populate schedule and bells: sched=%d bells=%d", len(m.diary.Schedule), len(m.diary.BellSchedule))
	}
}

func TestFuzzyPaletteSearchAndExamLessonQuickAdd(t *testing.T) {
	m := newTestModel(t)
	origExams := len(m.diary.Exams)
	origLessons := len(m.diary.Schedule)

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

	pal.input.SetValue(`exam Mathematics +4d @Exam room:304 Integrals midterm`)
	m = pressKey(m, "enter")
	if m.activeOverlay != nil || len(m.diary.Exams) != origExams+1 {
		t.Fatalf("quick-add exam failed: status=%q", m.statusMsg)
	}

	m = pressKey(m, ":")
	m.activeOverlay.(*paletteOverlay).input.SetValue(`lesson wed 11:25 "Computer Science" odd 401`)
	m = pressKey(m, "enter")
	if m.activeOverlay != nil || len(m.diary.Schedule) != origLessons+1 {
		t.Fatalf("quick-add lesson failed: status=%q", m.statusMsg)
	}
}

func TestConfigWarningSurfacesInStatusAndSettings(t *testing.T) {
	m := newTestModel(t, WithConfigStatus(config.LoadStatus{
		Path:    "/tmp/config.json",
		Warning: "invalid config /tmp/config.json: bad json",
	}))
	if !m.isError || !strings.Contains(m.statusMsg, "invalid config") {
		t.Fatalf("expected config warning in initial status bar, got err=%v msg=%q", m.isError, m.statusMsg)
	}
	m = pressKey(m, "8")
	if !strings.Contains(m.View().Content, "warning:") {
		t.Fatalf("expected config warning visible on Settings tab")
	}
}

func TestImportDiffPreviewBackupFailureAndNarrowLayout(t *testing.T) {
	m := newTestModel(t)
	tmpDir := t.TempDir()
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
	m = pressKey(m, "esc")

	updated, _ := m.Update(tea.BackgroundColorMsg{Color: color.White})
	m = updated.(Model)
	if m.theme.IsDark {
		t.Fatalf("expected light theme adaptation for white terminal background")
	}

	clipped := truncate("Solve [⏱ 25m] задач ⚠ extra", 12)
	if w := lipgloss.Width(clipped); w > 12 {
		t.Fatalf("truncate exceeded visual cell width 12: got %d (%q)", w, clipped)
	}
}
