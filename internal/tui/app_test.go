package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
)

func keyChar(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

func keyCtrl(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}
}

func sendKey(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

func newTestSQLiteModel(t *testing.T, now time.Time) (Model, *storage.SQLiteStore) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "tui.db")
	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	d := domain.NewDemoDiary("en", now)
	if err := st.Save(d); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := st.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Default()
	m := NewModel(
		loaded,
		st,
		WithAppConfig(cfg),
		WithConfigStatus(config.LoadStatus{Path: cfgPath, Loaded: true}),
		WithNowFunc(func() time.Time { return now }),
		WithNotifyFunc(func(string, string) error { return nil }),
		WithCopyFunc(func(string) error { return nil }),
	)
	return m, st
}

func TestSQLiteUndoRedoNoPanicAndHistoryMeta(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local)
	m, _ := newTestSQLiteModel(t, now)

	origCount := len(m.diary.Grades)
	m.commitUpdate(true, func(d *domain.Diary) (string, error) {
		d.AddGrade(domain.GradeInput{Subject: "Mathematics", Value100: 500, Weight: 1, Period: 2, Date: now}, now)
		return "Added 5", nil
	})
	if len(m.diary.Grades) != origCount+1 || m.undoCount() != 1 {
		t.Fatalf("expected 1 added grade and undoCount=1, got grades=%d undo=%d", len(m.diary.Grades), m.undoCount())
	}

	// Undo via 'u'
	m, _ = sendKey(m, keyChar('u'))
	if len(m.diary.Grades) != origCount || m.redoCount() != 1 {
		t.Fatalf("Undo failed: grades=%d redo=%d", len(m.diary.Grades), m.redoCount())
	}

	// Redo via Ctrl+R MUST NOT panic on SQLiteStore!
	m, _ = sendKey(m, keyCtrl('r'))
	if len(m.diary.Grades) != origCount+1 || m.redoCount() != 0 {
		t.Fatalf("Redo (Ctrl+R) failed: grades=%d redo=%d", len(m.diary.Grades), m.redoCount())
	}

	// History overlay opens with ListUndoMeta and restores atomically.
	m, _ = sendKey(m, keyChar('U'))
	if _, ok := m.activeOverlay.(*historyOverlay); !ok {
		t.Fatalf("expected historyOverlay, got %T", m.activeOverlay)
	}
	m, _ = sendKey(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.activeOverlay != nil || len(m.diary.Grades) != origCount {
		t.Fatalf("historyOverlay restore failed: overlay=%T grades=%d", m.activeOverlay, len(m.diary.Grades))
	}
}

func TestExternalSyncTimerCmdPreservedAcrossCloseOverlay(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local)
	m, st := newTestSQLiteModel(t, now)

	// Open a deferred-sync overlay (confirmOverlay).
	m.openConfirmOverlay("Confirm?", nil)

	// Simulate another process (Web/Bot) starting a running Pomodoro timer in SQLite.
	extStore, err := storage.OpenSQLite(st.Path(), "en")
	if err != nil {
		t.Fatalf("open extStore: %v", err)
	}
	defer extStore.Close()
	_, err = extStore.Update(func(d *domain.Diary) error {
		d.ActiveTimer = &domain.TimerState{
			Running:      true,
			PresetIdx:    0,
			RemainingSec: 1500,
			Deadline:     now.Add(25 * time.Minute),
			Subject:      "Physics",
			UpdatedAt:    now.Add(time.Second),
		}
		return nil
	})
	if err != nil {
		t.Fatalf("external timer update: %v", err)
	}

	// Sync tick arrives while confirmOverlay is open -> marks pendingExternalSync.
	next, _ := m.Update(syncTickMsg(now.Add(2 * time.Second)))
	m = next.(Model)
	if !m.pendingExternalSync {
		t.Fatalf("expected pendingExternalSync=true while confirmOverlay is active")
	}

	// Closing confirmOverlay via Esc must sync immediately AND return a non-nil tea.Cmd for the running timer!
	m, cmd := sendKey(m, tea.KeyPressMsg{Code: tea.KeyEsc})
	if !m.focus.running || m.focus.subject != "Physics" {
		t.Fatalf("external timer state not synced on closeOverlay: running=%v subj=%q", m.focus.running, m.focus.subject)
	}
	if cmd == nil {
		t.Fatalf("expected non-nil tea.Cmd from deferred external timer sync on closeOverlay")
	}
}

func TestHotkeysGConflictResolvedWeeklyReviewConfigEditorAndCompareYears(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local)
	m, _ := newTestSQLiteModel(t, now)

	// 1. Switch to Grades tab -> 'G' jumps to last row (no longer hijacked by GPA Planner).
	m, _ = sendKey(m, keyChar('2'))
	m, _ = sendKey(m, keyChar('G'))
	if m.activeOverlay != nil || m.gradeCursor != len(m.visibleGrades())-1 {
		t.Fatalf("expected G to jump to last grade row, cursor=%d overlay=%T", m.gradeCursor, m.activeOverlay)
	}

	// 2. Ctrl+G opens Global GPA Planner.
	m, _ = sendKey(m, keyCtrl('g'))
	if _, ok := m.activeOverlay.(*gpaPlannerOverlay); !ok {
		t.Fatalf("expected gpaPlannerOverlay on Ctrl+G, got %T", m.activeOverlay)
	}
	m, _ = sendKey(m, tea.KeyPressMsg{Code: tea.KeyEsc})

	// 3. 'W' opens Weekly Review overlay and renders without panic.
	m, _ = sendKey(m, keyChar('W'))
	if _, ok := m.activeOverlay.(*weeklyReviewOverlay); !ok {
		t.Fatalf("expected weeklyReviewOverlay on W, got %T", m.activeOverlay)
	}
	if view := m.activeOverlay.View(m); !strings.Contains(view, "WEEKLY REVIEW") {
		t.Fatalf("unexpected weeklyReviewOverlay view: %s", view)
	}
	m, _ = sendKey(m, tea.KeyPressMsg{Code: tea.KeyEsc})

	// 4. Settings tab (8) -> 'C' opens Config Editor and saves config.json.
	m, _ = sendKey(m, keyChar('8'))
	m, _ = sendKey(m, keyChar('C'))
	if _, ok := m.activeOverlay.(*formOverlay); !ok {
		t.Fatalf("expected formOverlay for config editor on 8->C, got %T", m.activeOverlay)
	}
	m, _ = sendKey(m, keyCtrl('s'))
	if m.activeOverlay != nil || m.isError {
		t.Fatalf("config editor save failed: overlay=%T status=%q", m.activeOverlay, m.statusMsg)
	}

	// 5. Stats tab (5) -> 'x' enters compare mode -> Tab toggles Compare Years.
	m, _ = sendKey(m, keyChar('5'))
	m, _ = sendKey(m, keyChar('x'))
	if !m.statsCompare || m.statsCompareYears {
		t.Fatalf("expected statsCompare=true statsCompareYears=false")
	}
	m, _ = sendKey(m, tea.KeyPressMsg{Code: tea.KeyTab})
	if !m.statsCompareYears {
		t.Fatalf("expected Tab in statsCompare to toggle CompareYears")
	}
}

func TestExamPrepStatePreservedMockToSM2ReviewTabAndScheduleGridSort(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local)
	m, _ := newTestSQLiteModel(t, now)

	// Add an early 07:45 lesson (earlier than first 08:30 bell) and ensure weekly grid sorts 07:45 BEFORE 08:30.
	m.diary.AddLesson(domain.LessonInput{Day: 0, StartTime: "07:45", Subject: "EarlyLab"}, now)
	m.tab = tabSchedule
	m.scheduleGrid = true
	gridOut := m.renderScheduleGrid()
	idxEarly := strings.Index(gridOut, "07:45")
	idxBell := strings.Index(gridOut, "08:30")
	if idxEarly < 0 || idxBell < 0 || idxEarly > idxBell {
		t.Fatalf("schedule grid did not sort 07:45 before 08:30 (early=%d bell=%d)", idxEarly, idxBell)
	}

	// ExamPrep: switch to mocks pane, press 'C' to open review card form from mock, cancel -> focusMocks preserved!
	m.openExamPrepOverlay()
	ep, ok := m.activeOverlay.(*examPrepOverlay)
	if !ok {
		t.Fatalf("expected examPrepOverlay")
	}
	m, _ = sendKey(m, tea.KeyPressMsg{Code: tea.KeyTab})
	if !ep.focusMocks {
		t.Fatalf("expected focusMocks=true after Tab")
	}
	m, _ = sendKey(m, keyChar('C'))
	if _, ok := m.activeOverlay.(*formOverlay); !ok {
		t.Fatalf("expected review card form from mock on C, got %T", m.activeOverlay)
	}
	origCards := len(m.diary.ReviewCards)
	m, _ = sendKey(m, keyCtrl('s'))
	if len(m.diary.ReviewCards) != origCards+1 {
		t.Fatalf("expected SM-2 card created from mock, count=%d", len(m.diary.ReviewCards))
	}
	epAfter, ok := m.activeOverlay.(*examPrepOverlay)
	if !ok || !epAfter.focusMocks {
		t.Fatalf("expected examPrepOverlay restored with focusMocks=true, got %T", m.activeOverlay)
	}

	// Review overlay Tab switches Due/All.
	m.openReviewOverlay()
	rv := m.activeOverlay.(*reviewOverlay)
	if rv.browseAll {
		t.Fatalf("expected initial browseAll=false")
	}
	m, _ = sendKey(m, tea.KeyPressMsg{Code: tea.KeyTab})
	if !rv.browseAll {
		t.Fatalf("expected browseAll=true after Tab")
	}

	// Calc overlay 'k' cycles category and renders without error.
	m.openCalculatorForSubject("Mathematics", false)
	calc := m.activeOverlay.(*calcOverlay)
	m, _ = sendKey(m, keyChar('k'))
	if calc.categoryIdx != 1 {
		t.Fatalf("expected k to cycle calc categoryIdx to 1, got %d", calc.categoryIdx)
	}
	_ = m.View()
}

func TestOnboardingDefaultsToDemoAndRespectsLang(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	ob := NewOnboardingModelWithNow("diary.db", "en", NewEmptyThemeRegistry(), config.Default(), func() time.Time { return now })
	// Toggle language to RU with 'L', then press Enter on default option (Demo data).
	tm, _ := ob.Update(keyChar('L'))
	ob = tm.(OnboardingModel)
	tm, _ = ob.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	ob = tm.(OnboardingModel)
	d, ok := ob.Result()
	if !ok || d == nil || d.Settings.Language != "ru" || len(d.Grades) == 0 || len(d.Homeworks) == 0 {
		t.Fatalf("expected localized RU demo diary from onboarding, ok=%v d=%+v", ok, d)
	}
}
