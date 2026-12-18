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

func TestDraftTogglePreviewAndHeaderClick(t *testing.T) {
	m := newTestModel(t)
	if m.includeDrafts {
		t.Fatalf("expected includeDrafts=false by default")
	}

	// Toggle draft preview ON with 'P' and verify header badge appears.
	m = pressKey(m, "P")
	if !m.includeDrafts {
		t.Fatalf("expected includeDrafts=true after pressing P")
	}
	if !strings.Contains(m.View().Content, "Drafts ON") {
		t.Fatalf("expected Drafts ON badge in header")
	}

	// Click Drafts badge in header to turn preview OFF.
	draftX := layoutLeftPad
	found := false
	for _, seg := range m.renderedHeaderSegments() {
		if seg.action == headerDrafts {
			found = true
			break
		}
		draftX += lipgloss.Width(seg.text)
	}
	if !found {
		t.Fatalf("headerDrafts segment not found")
	}
	updated, _ := m.Update(tea.MouseClickMsg{X: draftX + 1, Y: headerBarY, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.includeDrafts {
		t.Fatalf("expected clicking Drafts badge to disable draft preview")
	}

	// Toggle draft status on the first grade in Grades tab using 'D' and undo.
	m = pressKey(m, "2")
	before := m.diary.FilterGrades(m.quarterFilter, m.searchQuery, m.sortMode)[0].Draft
	m = pressKey(m, "D")
	after := m.diary.FilterGrades(m.quarterFilter, m.searchQuery, m.sortMode)[0].Draft
	if before == after {
		t.Fatalf("expected pressing D to toggle grade draft flag")
	}
	m = pressKey(m, "u")
	reverted := m.diary.FilterGrades(m.quarterFilter, m.searchQuery, m.sortMode)[0].Draft
	if reverted != before {
		t.Fatalf("expected Undo to revert draft toggle")
	}
}

func TestCalculatorScenariosFractionalWeightsAndApply(t *testing.T) {
	m := newTestModel(t)
	origGrades := len(m.diary.Grades)

	m = pressKey(m, "5") // Stats tab
	m = pressKey(m, "c") // Open calculator
	if m.mode != modeCalculator || m.calcScenarios {
		t.Fatalf("expected calculator in What-If mode, mode=%v scenarios=%v", m.mode, m.calcScenarios)
	}

	// Cycle weight with 'w': 1.0 -> 1.5 -> 2.0 -> 3.0 -> 0.5.
	m = pressKey(m, "w")
	if m.calcWeight() != 1.5 {
		t.Fatalf("expected weight 1.5, got %.2f", m.calcWeight())
	}

	// Switch to Scenarios mode with Tab and adjust remaining works with '+' / '-'.
	m = pressKey(m, "tab")
	if !m.calcScenarios {
		t.Fatalf("expected calcScenarios=true after Tab")
	}
	startRem := m.calcRemaining
	m = pressKey(m, "+")
	m = pressKey(m, "+")
	if m.calcRemaining != startRem+2 {
		t.Fatalf("expected calcRemaining=%d, got %d", startRem+2, m.calcRemaining)
	}
	m = pressKey(m, "-")
	if m.calcRemaining != startRem+1 {
		t.Fatalf("expected calcRemaining=%d after '-', got %d", startRem+1, m.calcRemaining)
	}
	if !strings.Contains(m.View().Content, "Remaining graded works:") {
		t.Fatalf("Scenarios view did not render expected header")
	}

	// Return to What-If mode, simulate 2 grades, apply, and undo.
	m = pressKey(m, "tab")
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

func TestStatsQuarterMatrixAndCSVImportModal(t *testing.T) {
	m := newTestModel(t)
	origGrades := len(m.diary.Grades)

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

	csvPath := filepath.Join(t.TempDir(), "grades.csv")
	csvData := "Date,Quarter,Subject,Grade,Weight,Comment,Draft\n2026-10-12,1,Chemistry,5,0.5,Lab,no\n2026-11-18,2,Chemistry,4,1.5,Forecast,yes\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0644); err != nil {
		t.Fatalf("write temp CSV: %v", err)
	}

	m = pressKey(m, "i")
	m.inputs[0].SetValue(csvPath)
	m = pressKey(m, "enter")
	if m.mode != modeNormal || m.isError {
		t.Fatalf("CSV import failed: mode=%v err=%v msg=%q", m.mode, m.isError, m.statusMsg)
	}
	if len(m.diary.Grades) != origGrades+2 {
		t.Fatalf("expected %d grades after CSV import, got %d", origGrades+2, len(m.diary.Grades))
	}
}

func TestFocusPomodoroAndAllTabsRender(t *testing.T) {
	m := newTestModel(t)
	origSessions := len(m.diary.StudySessions)

	m = pressKey(m, "6")
	m = pressKey(m, "space")
	m.focus.remaining = time.Second
	updated, _ := m.Update(focusTickMsg{id: m.focus.tickID, at: time.Now()})
	m = updated.(Model)
	if len(m.diary.StudySessions) != origSessions+1 {
		t.Fatalf("expected Pomodoro completion to log a study session")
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
