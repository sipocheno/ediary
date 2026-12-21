package tui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
)

func pressKey(m Model, s string) (Model, tea.Cmd) {
	var msg tea.KeyPressMsg
	switch s {
	case "enter":
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		msg = tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		msg = tea.KeyPressMsg{Code: tea.KeyTab}
	case "space", " ":
		msg = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "up":
		msg = tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		msg = tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		msg = tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		msg = tea.KeyPressMsg{Code: tea.KeyRight}
	case "ctrl+f":
		msg = tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl}
	case "ctrl+s":
		msg = tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
	case "ctrl+p":
		msg = tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl}
	case "ctrl+r":
		msg = tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}
	default:
		r := []rune(s)
		msg = tea.KeyPressMsg{Code: r[0], Text: s}
	}
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

func typeString(m Model, text string) Model {
	for _, r := range text {
		m, _ = pressKey(m, string(r))
	}
	return m
}

func newTestTUIModel(t *testing.T, now time.Time) (Model, *storage.SQLiteStore, string) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "tui.db")
	cfgPath := filepath.Join(dir, "config.json")

	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	d := domain.NewDemoDiary("en", now)
	if err := st.Save(d); err != nil {
		t.Fatalf("Save demo diary: %v", err)
	}

	cfg := config.Default()
	m := NewModel(
		d, st,
		WithThemeRegistry(NewEmptyThemeRegistry()),
		WithAppConfig(cfg),
		WithConfigStatus(config.LoadStatus{Path: cfgPath}),
		WithNowFunc(func() time.Time { return now }),
		WithNotifyFunc(func(string, string) error { return nil }),
		WithCopyFunc(func(string) error { return nil }),
		WithOpenURLFunc(func(string) error { return nil }),
	)
	m.width = 112
	m.height = 38
	return m, st, cfgPath
}

func TestTUITelegramSettingsSave0600AndGetMeTest(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	m, st, cfgPath := newTestTUIModel(t, now)

	// Fake Telegram API server for `c` (test getMe).
	tgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":     true,
			"result": map[string]any{"id": 1, "is_bot": true, "first_name": "DiaryBot", "username": "my_diary_bot"},
		})
	}))
	defer tgSrv.Close()

	// Navigate to 8. Settings -> press T -> open Telegram Bot Settings overlay.
	m, _ = pressKey(m, "8")
	m, _ = pressKey(m, "T")
	if _, ok := m.activeOverlay.(*tgSettingsOverlay); !ok {
		t.Fatalf("expected tgSettingsOverlay on Settings -> T, got %T", m.activeOverlay)
	}

	// Open edit form -> fill token & API base URL -> Ctrl+S save.
	m, _ = pressKey(m, "enter")
	form, ok := m.activeOverlay.(*formOverlay)
	if !ok {
		t.Fatalf("expected formOverlay for Telegram settings, got %T", m.activeOverlay)
	}
	form.setValue("token", "123456:AAH_my_secret_token_9999")
	form.setValue("api_base", tgSrv.URL)
	form.setValue("allowed", "111, 222")
	m, _ = pressKey(m, "ctrl+s")

	if _, ok := m.activeOverlay.(*tgSettingsOverlay); !ok {
		t.Fatalf("expected return to tgSettingsOverlay after save, status=%q", m.statusMsg)
	}
	if m.isError {
		t.Fatalf("unexpected error saving TG settings: %q", m.statusMsg)
	}

	// Verify config.json saved with 0600 permissions and token NOT present in diary.db.
	loadedCfg, stCfg := config.LoadFromWithStatus(cfgPath)
	if !stCfg.Loaded || loadedCfg.Telegram.Token != "123456:AAH_my_secret_token_9999" || len(loadedCfg.Telegram.AllowedUserIDs) != 2 {
		t.Fatalf("saved config.json mismatch: %+v", loadedCfg.Telegram)
	}
	if runtime.GOOS != "windows" {
		if warn := config.CheckConfigFilePermissions(cfgPath); warn != "" {
			t.Fatalf("expected 0600 permissions on config.json, got warning: %q", warn)
		}
	}
	dbRaw, _ := os.ReadFile(st.Path())
	if strings.Contains(string(dbRaw), "AAH_my_secret_token_9999") {
		t.Fatalf("security regression: Telegram bot token leaked into diary.db!")
	}

	// Press 'c' to run async getMe test and feed the returned tea.Msg back into Update.
	var cmd tea.Cmd
	m, cmd = pressKey(m, "c")
	if cmd == nil {
		t.Fatalf("expected non-nil async tea.Cmd for Telegram getMe test")
	}
	msg := cmd()
	nextModel, _ := m.Update(msg)
	m = nextModel.(Model)
	if m.isError || !strings.Contains(m.statusMsg, "@my_diary_bot") {
		t.Fatalf("expected getMe success mentioning @my_diary_bot, got err=%v status=%q", m.isError, m.statusMsg)
	}
}

func TestTUIGlobalSearchReviewExamPrepDayPlanAndPersistentUndo(t *testing.T) {
	now := time.Date(2026, 12, 21, 14, 0, 0, 0, time.Local)
	m, st, _ := newTestTUIModel(t, now)

	// 1. Global Search (Ctrl+F).
	const searchNeedle = "SearchTokenHW"
	if _, err := st.Update(func(d *domain.Diary) error {
		d.AddHomework(domain.HomeworkInput{
			Subject: "Mathematics",
			Task:    searchNeedle + " practice",
			DueDate: now.AddDate(0, 0, 1).Format("2006-01-02"),
		}, now)
		return nil
	}); err != nil {
		t.Fatalf("seed search homework: %v", err)
	}
	m.handleSyncTick()

	m, _ = pressKey(m, "ctrl+f")
	gs, ok := m.activeOverlay.(*globalSearchOverlay)
	if !ok {
		t.Fatalf("expected globalSearchOverlay on Ctrl+F")
	}
	m = typeString(m, searchNeedle)
	if got := gs.input.Value(); got != searchNeedle {
		t.Fatalf("expected search input %q, got %q", searchNeedle, got)
	}
	m, _ = pressKey(m, "enter")
	if m.activeOverlay != nil || m.tab != tabHomework {
		t.Fatalf("expected GlobalSearch jump to Homework tab, got tab=%v overlay=%T hits=%d",
			m.tab, m.activeOverlay, len(m.diary.GlobalSearch(searchNeedle, now)))
	}

	// 2. SM-2 Review overlay (E) -> reveal -> rate 3 (Good).
	m, _ = pressKey(m, "E")
	if _, ok := m.activeOverlay.(*reviewOverlay); !ok {
		t.Fatalf("expected reviewOverlay on E")
	}
	m, _ = pressKey(m, "space")
	m, _ = pressKey(m, "3")
	if m.isError || m.diary.ReviewCards[0].Repetitions != 1 {
		t.Fatalf("SM-2 review rating failed: status=%q card=%+v", m.statusMsg, m.diary.ReviewCards[0])
	}
	m, _ = pressKey(m, "esc")

	// 3. Exam Prep Tracker (4 -> P) -> cycle topic status.
	m, _ = pressKey(m, "4")
	m, _ = pressKey(m, "P")
	if _, ok := m.activeOverlay.(*examPrepOverlay); !ok {
		t.Fatalf("expected examPrepOverlay on 4 -> P")
	}
	beforeStatus := m.diary.ExamPrepTracks[0].Topics[0].Status
	m, _ = pressKey(m, "space")
	if m.diary.ExamPrepTracks[0].Topics[0].Status == beforeStatus {
		t.Fatalf("expected Space to cycle topic status")
	}
	m, _ = pressKey(m, "esc")

	// 4. Daily Study Auto-Planner (1 -> D) -> Enter launches Pomodoro.
	m, _ = pressKey(m, "1")
	m, _ = pressKey(m, "D")
	if _, ok := m.activeOverlay.(*dayPlanOverlay); !ok {
		t.Fatalf("expected dayPlanOverlay on 1 -> D")
	}
	m, _ = pressKey(m, "enter")
	if m.tab != tabFocus || !m.focus.running {
		t.Fatalf("expected DayPlan Enter to switch to Focus & start Pomodoro")
	}
	// Pause & reset timer cleanly.
	m, _ = pressKey(m, "x")

	// 5. External [TG] write in SQLite -> quick `u` warns, while `U` shows [TG] and reverts cleanly!
	_, err := st.UpdateWithMeta(domain.OriginTG, "TG grade", func(d *domain.Diary) error {
		d.AddGrade(domain.GradeInput{Subject: "Biology", Value100: 500, Weight: 1, Period: 2, Date: now}, now)
		return nil
	})
	if err != nil {
		t.Fatalf("external TG write failed: %v", err)
	}
	m.handleSyncTick()
	m, _ = pressKey(m, "u")
	if !m.isError || !strings.Contains(m.statusMsg, "[TG]") {
		t.Fatalf("expected quick undo 'u' to warn on external [TG] entry, got err=%v status=%q", m.isError, m.statusMsg)
	}
	m, _ = pressKey(m, "U")
	if _, ok := m.activeOverlay.(*historyOverlay); !ok {
		t.Fatalf("expected historyOverlay on U")
	}
	viewStr := m.activeOverlay.View(m)
	if !strings.Contains(viewStr, "[TG]") {
		t.Fatalf("expected [TG] badge in Undo History overlay:\n%s", viewStr)
	}
	m, _ = pressKey(m, "enter")
	for _, g := range m.diary.Grades {
		if g.Subject == "Biology" {
			t.Fatalf("expected Undo History revert to remove TG Biology grade")
		}
	}
}

func TestTUIScheduleGridStatsSortCompareAndDashboardClick(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	m, _, _ := newTestTUIModel(t, now)

	// Dashboard mouse click hits interactive row (Bug #27 fix).
	bounds := m.dashboardRowBounds(now)
	if len(bounds) < 2 {
		t.Fatalf("expected multiple clickable Dashboard rows, got %d", len(bounds))
	}
	target := bounds[1]
	nextM, _ := m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: target.x0 + 1, Y: target.y})
	m = nextM.(Model)
	if m.dashCursor != target.itemIdx {
		t.Fatalf("Dashboard click did not move dashCursor to %d, got %d", target.itemIdx, m.dashCursor)
	}

	// Schedule Weekly Grid toggle (7 -> v).
	m, _ = pressKey(m, "7")
	m, _ = pressKey(m, "v")
	if !m.scheduleGrid || !strings.Contains(m.renderSchedule(), "WEEKLY SCHEDULE GRID") {
		t.Fatalf("expected Weekly Schedule Grid view on 7 -> v")
	}

	// Stats sorting (5 -> s) and Period Delta Comparison (5 -> x).
	m, _ = pressKey(m, "5")
	m, _ = pressKey(m, "s")
	if m.statsSort != domain.StatsSortAvgDesc {
		t.Fatalf("expected StatsSortAvgDesc on 5 -> s, got %v", m.statsSort)
	}
	m, _ = pressKey(m, "x")
	if !m.statsCompare || !strings.Contains(m.renderStats(), "PERIOD COMPARISON") {
		t.Fatalf("expected Period Comparison view on 5 -> x")
	}
}
func TestTUIFullscreenScalingTagFilterOverridesAndGradeToSM2(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	m, _, _ := newTestTUIModel(t, now)

	// Fullscreen 160x48 scales Dashboard and Homework beyond old 104-col cap.
	m.width = 160
	m.height = 48
	if got := m.fullWidth(); got < 150 {
		t.Fatalf("expected fullWidth() >= 150 on 160-col terminal, got %d", got)
	}
	_, _, _, taskW := m.homeworkColWidths()
	if taskW < 80 {
		t.Fatalf("expected Homework Task column to expand on 160-col terminal, got %d", taskW)
	}

	// Homework '#' cycles tag filter.
	m, _ = pressKey(m, "3")
	m, _ = pressKey(m, "#")
	if m.filters.hwTag == "" {
		t.Fatalf("expected '#' to activate a homework #tag filter")
	}
	m, _ = pressKey(m, "esc")
	if m.filters.hwTag != "" {
		t.Fatalf("expected Esc to clear homework #tag filter")
	}

	// Schedule 'O' opens ScheduleOverrides manager overlay.
	m, _ = pressKey(m, "7")
	m, _ = pressKey(m, "O")
	if _, ok := m.activeOverlay.(*overridesOverlay); !ok {
		t.Fatalf("expected overridesOverlay on 7 -> O, got %T", m.activeOverlay)
	}
	m, _ = pressKey(m, "esc")

	// Grades 'C' opens pre-filled SM-2 review card form for the selected grade/remark.
	m, _ = pressKey(m, "2")
	beforeCards := len(m.diary.ReviewCards)
	m, _ = pressKey(m, "C")
	if _, ok := m.activeOverlay.(*formOverlay); !ok {
		t.Fatalf("expected formOverlay on 2 -> C, got %T", m.activeOverlay)
	}
	m, _ = pressKey(m, "ctrl+s")
	if len(m.diary.ReviewCards) != beforeCards+1 {
		t.Fatalf("expected 2 -> C -> Ctrl+S to create a new SM-2 review card, got %d -> %d", beforeCards, len(m.diary.ReviewCards))
	}
}
