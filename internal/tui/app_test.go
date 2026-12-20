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

func TestInteractiveDashboardAndGlobalGPAPlanner(t *testing.T) {
	m := newTestModel(t)

	// 1. Dashboard starts with interactive cursor at 0 (top Smart Queue HW item).
	items := m.dashboardInteractiveItems(m.now())
	if len(items) < 2 || items[0].kind != dashItemQueueHW {
		t.Fatalf("expected Smart Queue HW as first interactive dashboard item, got %+v", items)
	}
	hwID := items[0].id
	// Space marks selected Smart Queue HW complete directly from Dashboard.
	m = pressKey(m, "space")
	hw, ok := m.diary.GetHomeworkByID(hwID)
	if !ok || !hw.Done {
		t.Fatalf("expected Space on Dashboard to mark queue HW done")
	}

	// Move down to a risk subject and press Enter -> opens Subject Card directly.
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

	// 2. Global GPA Planner ('G').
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
	// Enter opens per-subject calculator for top ranked subject.
	m = pressKey(m, "enter")
	if _, ok := m.activeOverlay.(*calcOverlay); !ok {
		t.Fatalf("expected Enter in GPA Planner to open calcOverlay, got %T", m.activeOverlay)
	}
}

func TestMultiSelectBulkActionsAndGradesSubjectFilter(t *testing.T) {
	m := newTestModel(t)

	// 1. Grades: 'f' filters by selected row's subject, second 'f' clears.
	m = pressKey(m, "2")
	firstSubj := m.visibleGrades()[0].Subject()
	m = pressKey(m, "f")
	if m.filters.searchQuery != firstSubj {
		t.Fatalf("expected 'f' in Grades to filter by %q, got %q", firstSubj, m.filters.searchQuery)
	}
	m = pressKey(m, "f")
	if m.filters.searchQuery != "" {
		t.Fatalf("expected second 'f' to clear filter")
	}

	// 2. Grades multi-select: select 2 rows with 'v', move period with '>', bulk delete with 'd'.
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

	// Bulk delete 2 selected entries.
	origTotal := len(m.diary.Grades) + len(m.diary.Remarks)
	m.gradeCursor = 0
	m = pressKey(m, "v")
	m = pressKey(m, "v")
	m = pressKey(m, "d")
	if len(m.diary.Grades)+len(m.diary.Remarks) != origTotal-2 || len(m.selGrades) != 0 {
		t.Fatalf("bulk delete failed: before=%d after=%d", origTotal, len(m.diary.Grades)+len(m.diary.Remarks))
	}

	// 3. Homework select-all 'V' and bulk complete 'Space'.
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

	// Open Subject Card via 'I' in Stats, switch subject with '→', add HW via 'H', add Remark via 'M'.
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

	// Academic Years: rename ('r') and delete ('d').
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

	// Schedule: cycle lesson parity ('p'), copy day ('C'), free window gap display.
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
	m.activeOverlay.(*formOverlay).setValue("day", "6") // Saturday
	m = pressKey(m, "enter")
	if m.dayCursor != 5 || len(m.visibleLessons()) == 0 {
		t.Fatalf("expected Copy Day to populate Saturday schedule")
	}

	// Focus: edit study session ('r'), click session row, persist & restore running Pomodoro timer.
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

	// Start timer -> persisted into diary.ActiveTimer; simulate relaunch 5 min later -> restored running!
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

	// Simulate relaunch after deadline -> auto-logs session offline and enters break phase.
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

	// 1. Help overlay: click inside keeps help open; click outside closes it.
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

	// 2. Form multi-match subject autocomplete cycling ("Phys" -> "Physics" -> "Physics Lab").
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

	// 3. Path Tab-completion in Import form & full ICS import flow.
	tmpDir := t.TempDir()
	icsPath := filepath.Join(tmpDir, "my_classes.ics")
	if _, err := storage.Export(m.diary, storage.ExportOptions{Filename: icsPath, Now: m.now()}, i18n.Get("en")); err != nil {
		t.Fatalf("export ICS: %v", err)
	}
	m.diary.Schedule = nil
	m.diary.BellSchedule = nil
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
