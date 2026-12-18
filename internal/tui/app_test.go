package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"ediary/internal/domain"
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
	var msg tea.KeyMsg
	switch key {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case "backspace":
		msg = tea.KeyMsg{Type: tea.KeyBackspace}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	}
	updated, _ := m.Update(msg)
	return updated.(Model)
}

func TestLanguageAndThemeToggle(t *testing.T) {
	m := newTestModel(t)
	if m.tr.LangCode != "en" {
		t.Fatalf("expected default language en, got %q", m.tr.LangCode)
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

func TestMouseHeaderAndScheduleClicks(t *testing.T) {
	m := newTestModel(t)

	// Compute exact X coordinate of the EN/RU badge in the header row.
	parts := m.renderedHeaderParts()
	langX := layoutLeftPad
	for i := 0; i < 4; i++ {
		langX += lipgloss.Width(parts[i])
	}
	updated, _ := m.Update(tea.MouseMsg{
		X:      langX + 1,
		Y:      headerBarY,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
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
	updated, _ = m.Update(tea.MouseMsg{
		X:      wedX + 1,
		Y:      scheduleDayY,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	m = updated.(Model)
	if m.dayCursor != 2 {
		t.Fatalf("expected dayCursor=2 after clicking Wed chip, got %d", m.dayCursor)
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

func TestBatchRenameSubjectAndBackupRestore(t *testing.T) {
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

	// Verify View renders cleanly without panicking in both wide and narrow sizes.
	for _, w := range []int{70, 120} {
		m.width = w
		if out := m.View(); out == "" {
			t.Fatalf("empty View output at width %d", w)
		}
	}
}

// Compile-time check that domain types remain compatible.
var _ = domain.DefaultSettings
