package tui

import (
	"image/color"
	"path/filepath"
	"strings"
	"testing"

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

	// Simulate terminal reporting a light background in "auto" theme mode.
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

	// Click EN/RU badge in the header row.
	parts := m.renderedHeaderParts()
	langX := layoutLeftPad
	for i := 0; i < 4; i++ {
		langX += lipgloss.Width(parts[i])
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

	// Switch to Schedule tab and click Wednesday (index 2).
	m = pressKey(m, "6")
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

	// Switch to Grades tab and scroll down with mouse wheel.
	m = pressKey(m, "2")
	updated, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	m = updated.(Model)
	if m.gradeCursor != 1 {
		t.Fatalf("expected gradeCursor=1 after wheel down, got %d", m.gradeCursor)
	}
}

func TestCalculatorSimulateAndApplyWithUndo(t *testing.T) {
	m := newTestModel(t)
	origGrades := len(m.diary.Grades)

	m = pressKey(m, "5") // Stats tab
	m = pressKey(m, "c") // Open calculator
	if m.mode != modeCalculator {
		t.Fatalf("expected calculator mode, got %v", m.mode)
	}

	m = pressKey(m, "5")
	m = pressKey(m, "4")
	if len(m.simGrades) != 2 {
		t.Fatalf("expected 2 simulated grades, got %d", len(m.simGrades))
	}

	m = pressKey(m, "A") // Apply simulated grades to diary
	if len(m.diary.Grades) != origGrades+2 {
		t.Fatalf("expected %d grades after apply, got %d", origGrades+2, len(m.diary.Grades))
	}

	m = pressKey(m, "esc")
	m = pressKey(m, "u") // Undo applied grades
	if len(m.diary.Grades) != origGrades {
		t.Fatalf("expected %d grades after undo, got %d", origGrades, len(m.diary.Grades))
	}
}

func TestBatchRenameBackupRestoreAndViewMetadata(t *testing.T) {
	m := newTestModel(t)
	m = pressKey(m, "b") // Create initial backup
	if m.isError {
		t.Fatalf("backup failed: %s", m.statusMsg)
	}

	count := m.diary.RenameSubject("Mathematics", "Higher Math")
	if count == 0 {
		t.Fatalf("expected Mathematics records to be renamed")
	}
	if !strings.Contains(strings.Join(m.diary.UniqueSubjects(), ","), "Higher Math") {
		t.Fatalf("Higher Math not found in unique subjects")
	}

	// Open backup manager and restore pre-rename state.
	m = pressKey(m, "B")
	if m.mode != modeBackups || len(m.backups) == 0 {
		t.Fatalf("expected backup modal with at least 1 backup, mode=%v len=%d", m.mode, len(m.backups))
	}
	m = pressKey(m, "enter")
	if m.mode != modeNormal {
		t.Fatalf("expected normal mode after restore, got %v", m.mode)
	}
	if !strings.Contains(strings.Join(m.diary.UniqueSubjects(), ","), "Mathematics") {
		t.Fatalf("expected Mathematics restored from backup")
	}

	// Verify declarative v2 View properties across wide and narrow terminal sizes.
	for _, w := range []int{70, 120} {
		m.width = w
		v := m.View()
		if v.Content == "" || !v.AltScreen || v.MouseMode != tea.MouseModeCellMotion {
			t.Fatalf("invalid v2 view at width %d: alt=%v mouse=%v empty=%v", w, v.AltScreen, v.MouseMode, v.Content == "")
		}
	}
}
