package tui

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/storage"
)

func newTestModel(t *testing.T) Model {
	t.Helper()
	store := storage.NewJSONStore(filepath.Join(t.TempDir(), "diary.json"), "en")
	d, err := store.Load()
	if err != nil {
		t.Fatalf("load test store: %v", err)
	}
	return NewModel(d, store)
}

func pressKey(m Model, key string) Model {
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
	default:
		r := []rune(key)[0]
		msg = tea.KeyPressMsg{Code: r, Text: key}
	}
	updated, _ := m.Update(msg)
	return updated.(Model)
}

func TestLanguageThemeAndBackgroundDetection(t *testing.T) {
	m := newTestModel(t)
	if m.tr.LangCode != "en" {
		t.Fatalf("expected default language en, got %q", m.tr.LangCode)
	}

	updated, _ := m.Update(tea.BackgroundColorMsg{Color: color.White})
	m = updated.(Model)
	if m.theme.IsDark {
		t.Fatalf("expected light theme adaptation for white terminal background")
	}

	m = pressKey(m, "L")
	if m.tr.LangCode != "ru" || m.diary.Settings.Language != "ru" {
		t.Fatalf("expected Russian after L toggle, got %q", m.tr.LangCode)
	}

	m = pressKey(m, "t")
	if m.theme.Name != "light" {
		t.Fatalf("expected light theme after t toggle, got %q", m.theme.Name)
	}
}

func TestMouseHeaderScheduleAndWheel(t *testing.T) {
	m := newTestModel(t)

	langX := layoutLeftPad
	for _, seg := range m.renderedHeaderSegments() {
		if seg.action == headerLang {
			break
		}
		langX += lipgloss.Width(seg.text)
	}
	updated, _ := m.Update(tea.MouseClickMsg{
		X:      langX + 1,
		Y:      headerBarY,
		Button: tea.MouseLeft,
	})
	m = updated.(Model)
	if m.tr.LangCode != "ru" {
		t.Fatalf("clicking EN badge should switch to ru, got %q", m.tr.LangCode)
	}

	m = pressKey(m, "7")
	m.dayCursor = 0
	chips := m.renderedScheduleDays()
	wedX := layoutLeftPad + lipgloss.Width(m.tr.DayPrefix) + lipgloss.Width(chips[0]) + lipgloss.Width(chips[1])
	updated, _ = m.Update(tea.MouseClickMsg{
		X:      wedX + 1,
		Y:      scheduleDayY,
		Button: tea.MouseLeft,
	})
	m = updated.(Model)
	if m.dayCursor != 2 {
		t.Fatalf("expected dayCursor=2 after clicking Wed chip, got %d", m.dayCursor)
	}

	m = pressKey(m, "2")
	updated, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	m = updated.(Model)
	if m.gradeCursor != 1 {
		t.Fatalf("expected gradeCursor=1 after wheel down, got %d", m.gradeCursor)
	}
}

func TestStatsQuarterMatrixAndCSVImportModal(t *testing.T) {
	m := newTestModel(t)
	origGrades := len(m.diary.Grades)

	// Toggle Q1–Q4 & Annual matrix in Stats tab.
	m = pressKey(m, "5")
	m = pressKey(m, "v")
	if !m.statsMatrix {
		t.Fatalf("expected statsMatrix=true after pressing v")
	}
	out := m.View().Content
	for _, token := range []string{"Quarter Matrix", "Q1", "Q2", "Q3", "Q4", "Year"} {
		if !strings.Contains(out, token) {
			t.Fatalf("Stats matrix view missing %q", token)
		}
	}

	// Import grades from a temporary CSV file through the import modal and undo it.
	csvPath := filepath.Join(t.TempDir(), "grades.csv")
	csvData := "Date,Quarter,Subject,Grade,Weight,Comment\n2026-10-12,1,Chemistry,5,2,Lab\n2026-11-18,2,Chemistry,4,1,Quiz\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0644); err != nil {
		t.Fatalf("write temp CSV: %v", err)
	}

	m = pressKey(m, "i")
	if m.mode != modeImport {
		t.Fatalf("expected modeImport, got %v", m.mode)
	}
	m.inputs[0].SetValue(csvPath)
	m = pressKey(m, "enter")
	if m.mode != modeNormal || m.isError {
		t.Fatalf("CSV import failed: mode=%v err=%v msg=%q", m.mode, m.isError, m.statusMsg)
	}
	if len(m.diary.Grades) != origGrades+2 {
		t.Fatalf("expected %d grades after CSV import, got %d", origGrades+2, len(m.diary.Grades))
	}

	m = pressKey(m, "u")
	if len(m.diary.Grades) != origGrades {
		t.Fatalf("expected Undo to revert CSV import back to %d grades, got %d", origGrades, len(m.diary.Grades))
	}
}

func TestFocusPomodoroLifecycleAndHeatmapToggle(t *testing.T) {
	m := newTestModel(t)
	origSessions := len(m.diary.StudySessions)

	m = pressKey(m, "6")
	if m.tab != tabFocus {
		t.Fatalf("expected tabFocus, got %v", m.tab)
	}

	viewEN := m.View().Content
	for _, token := range []string{"Activity (12w", "Less", "More", "Active:"} {
		if !strings.Contains(viewEN, token) {
			t.Fatalf("Focus view missing heatmap token %q", token)
		}
	}

	m = pressKey(m, "right")
	m = pressKey(m, "g")
	if !m.focus.heatmapBySubject {
		t.Fatalf("expected heatmapBySubject=true after pressing g")
	}

	m = pressKey(m, "p")
	if m.focus.currentPreset().workMin != 50 {
		t.Fatalf("expected 50-min preset, got %d", m.focus.currentPreset().workMin)
	}
	m = pressKey(m, "p")
	m = pressKey(m, "p")

	m = pressKey(m, "space")
	if !m.focus.running {
		t.Fatalf("expected focus timer running after Space")
	}
	if v := m.View(); !strings.Contains(v.WindowTitle, "[") {
		t.Fatalf("expected live countdown in WindowTitle, got %q", v.WindowTitle)
	}

	m.focus.remaining = time.Second
	updated, _ := m.Update(focusTickMsg{id: m.focus.tickID, at: time.Now()})
	m = updated.(Model)

	if m.focus.running || !m.focus.onBreak {
		t.Fatalf("expected timer stopped on break phase after completion: running=%v onBreak=%v", m.focus.running, m.focus.onBreak)
	}
	if len(m.diary.StudySessions) != origSessions+1 {
		t.Fatalf("expected completed Pomodoro to log a study session: got %d, want %d", len(m.diary.StudySessions), origSessions+1)
	}
}

func TestCalculatorSimulateAndApplyWithUndo(t *testing.T) {
	m := newTestModel(t)
	origGrades := len(m.diary.Grades)

	m = pressKey(m, "5")
	m = pressKey(m, "c")
	if m.mode != modeCalculator {
		t.Fatalf("expected calculator mode, got %v", m.mode)
	}

	m = pressKey(m, "5")
	m = pressKey(m, "4")
	m = pressKey(m, "A")
	if len(m.diary.Grades) != origGrades+2 {
		t.Fatalf("expected %d grades after apply, got %d", origGrades+2, len(m.diary.Grades))
	}

	m = pressKey(m, "esc")
	m = pressKey(m, "u")
	if len(m.diary.Grades) != origGrades {
		t.Fatalf("expected %d grades after undo, got %d", origGrades, len(m.diary.Grades))
	}
}

func TestBatchRenameBackupRestoreAndAllTabsRender(t *testing.T) {
	m := newTestModel(t)
	m = pressKey(m, "b")
	if m.isError {
		t.Fatalf("backup failed: %s", m.statusMsg)
	}

	count := m.diary.RenameSubject("Mathematics", "Higher Math")
	if count == 0 {
		t.Fatalf("expected Mathematics records to be renamed")
	}

	m = pressKey(m, "B")
	if m.mode != modeBackups || len(m.backups) == 0 {
		t.Fatalf("expected backup modal with at least 1 backup, mode=%v len=%d", m.mode, len(m.backups))
	}
	m = pressKey(m, "enter")
	if m.mode != modeNormal || !strings.Contains(strings.Join(m.diary.UniqueSubjects(), ","), "Mathematics") {
		t.Fatalf("expected Mathematics restored from backup")
	}

	for _, w := range []int{70, 120} {
		m.width = w
		for tab := range tabCount {
			m.tab = activeTab(tab)
			v := m.View()
			if v.Content == "" || !v.AltScreen || v.MouseMode != tea.MouseModeCellMotion {
				t.Fatalf("invalid v2 view on tab %d width %d", tab, w)
			}
		}
	}
}
