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
	m := NewModel(d, store)
	m.SetNotifyFunc(nil) // never invoke real OS notifications during unit tests
	return m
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
	updated, _ := m.Update(msg)
	return updated.(Model)
}

func TestRemarkClickPopupResolveAndCreation(t *testing.T) {
	m := newTestModel(t)
	avgBefore := m.diary.OverallAverage(0, false)

	// Switch to Grades tab and filter to remarks (!) only via '!'.
	m = pressKey(m, "2")
	m = pressKey(m, "!")
	visible := m.visibleGrades()
	if !m.onlyRemarks || len(visible) != 1 || !visible[0].IsRemark {
		t.Fatalf("expected 1 demo remark under '!' filter, got on=%v len=%d", m.onlyRemarks, len(visible))
	}

	// Clicking the selected remark row displays its text in status bar and opens Remarks window.
	updated, _ := m.Update(tea.MouseClickMsg{
		X:      layoutLeftPad + 40,
		Y:      m.tableFirstRowRowY(),
		Button: tea.MouseLeft,
	})
	m = updated.(Model)
	if !strings.Contains(m.statusMsg, visible[0].Remark.Text) || m.mode != modeRemarks {
		t.Fatalf("expected click on remark to show text & open modeRemarks, mode=%v status=%q", m.mode, m.statusMsg)
	}

	// Resolve remark with Space -> ActiveRemarkCount drops to 0 and '[resolved]' appears.
	m = pressKey(m, "space")
	if m.diary.ActiveRemarkCount(0) != 0 || !strings.Contains(m.View().Content, "[resolved]") {
		t.Fatalf("expected Space inside Remarks window to resolve remark, active=%d", m.diary.ActiveRemarkCount(0))
	}

	// Add a new remark via 'a' -> auto-skips weight/draft and submits on Enter after Comment.
	m = pressKey(m, "a")
	if m.mode != modeAddGrade || !m.isGradeModalRemark() {
		t.Fatalf("expected 'a' inside Remarks window to open remark-mode grade modal")
	}
	m.inputs[0].SetValue("History")
	m.inputs[5].SetValue("Forgot atlas for map quiz")
	m.focusField(5)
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

func TestWeightProfileCyclingAndIsolatedCalcCursor(t *testing.T) {
	m := newTestModel(t)

	// Switch to Stats tab, enable onlyRiskStats ('o'), and open calculator ('c').
	m = pressKey(m, "5")
	m = pressKey(m, "o")
	riskStats := m.visibleSubjectStats(time.Now())
	if len(riskStats) == 0 {
		t.Fatalf("expected at least 1 risk/goal subject in demo diary")
	}
	wantSubj := riskStats[0].Subject

	m = pressKey(m, "c")
	if m.mode != modeCalculator {
		t.Fatalf("expected modeCalculator, got %v", m.mode)
	}
	if !strings.Contains(strings.ToUpper(m.View().Content), strings.ToUpper(wantSubj)) {
		t.Fatalf("expected calculator to align to %q despite onlyRiskStats filter", wantSubj)
	}

	// Cycle weight profile with 'W' inside calculator: School -> University -> Flat.
	m = pressKey(m, "W")
	if m.diary.Settings.WeightProfile != domain.WeightProfileUniversity {
		t.Fatalf("expected university weight profile after W, got %q", m.diary.Settings.WeightProfile)
	}
	m = pressKey(m, "w") // University presets: 1 -> 2
	if m.calcWeight() != 2.0 {
		t.Fatalf("expected calcWeight=2.0 in university profile, got %.2f", m.calcWeight())
	}

	// Close calculator and verify statCursor remains valid under onlyRiskStats.
	m = pressKey(m, "esc")
	if m.statCursor >= len(m.visibleSubjectStats(time.Now())) {
		t.Fatalf("statCursor out of bounds after closing calculator: %d", m.statCursor)
	}
}

func TestBiWeeklyScheduleCycling(t *testing.T) {
	m := newTestModel(t)
	m = pressKey(m, "7") // Schedule tab
	m.dayCursor = 0      // Monday (2 every-week + 1 Odd + 1 Even = 4)

	if got := len(m.visibleLessons()); got != 4 {
		t.Fatalf("expected 4 Monday lessons under WeekAll, got %d", got)
	}

	m = pressKey(m, "w") // Odd (Numerator)
	if m.scheduleWeek != domain.WeekOdd || len(m.visibleLessons()) != 3 {
		t.Fatalf("expected 3 Monday lessons under WeekOdd, got week=%d len=%d", m.scheduleWeek, len(m.visibleLessons()))
	}

	m = pressKey(m, "w") // Even (Denominator)
	lessons := m.visibleLessons()
	if m.scheduleWeek != domain.WeekEven || len(lessons) != 3 {
		t.Fatalf("expected 3 Monday lessons under WeekEven, got week=%d len=%d", m.scheduleWeek, len(lessons))
	}
	foundLab := false
	for _, l := range lessons {
		if l.Subject == "Physics Lab" {
			foundLab = true
		}
	}
	if !foundLab {
		t.Fatalf("expected Physics Lab on Even week, got %+v", lessons)
	}
}

func TestImportDiffPreviewConfirmAndZIPExportModal(t *testing.T) {
	m := newTestModel(t)
	origGrades := len(m.diary.Grades)
	origRemarks := len(m.diary.Remarks)

	tmpDir := t.TempDir()
	csvPath := filepath.Join(tmpDir, "import_v3.csv")
	csvData := "Date,Quarter,Subject,Grade,Weight,Comment,Draft\n" +
		"2026-10-12,1,Chemistry,5,0.5,Lab,no\n" +
		"2026-10-15,1,Chemistry,!,,Forgot lab coat,[resolved]\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0644); err != nil {
		t.Fatalf("write temp CSV: %v", err)
	}

	// Step 1: Enter CSV path -> opens Diff Preview without mutating diary.
	m = pressKey(m, "i")
	m.inputs[0].SetValue(csvPath)
	m = pressKey(m, "enter")
	if m.mode != modeImportPreview || m.pendingImport == nil {
		t.Fatalf("expected modeImportPreview, got %v (status=%q)", m.mode, m.statusMsg)
	}
	if len(m.diary.Grades) != origGrades || len(m.diary.Remarks) != origRemarks {
		t.Fatalf("diary must not change before confirming preview")
	}

	// Step 2: Confirm with Enter -> appends 1 grade and 1 resolved remark, undoable via u.
	m = pressKey(m, "enter")
	if m.mode != modeNormal || m.isError || len(m.diary.Grades) != origGrades+1 || len(m.diary.Remarks) != origRemarks+1 {
		t.Fatalf("confirming preview failed: mode=%v err=%v grades=%d remarks=%d",
			m.mode, m.isError, len(m.diary.Grades), len(m.diary.Remarks))
	}
	if !m.diary.Remarks[len(m.diary.Remarks)-1].Resolved {
		t.Fatalf("expected imported CSV remark to preserve Resolved=true")
	}

	m = pressKey(m, "u")
	if len(m.diary.Grades) != origGrades || len(m.diary.Remarks) != origRemarks {
		t.Fatalf("Undo should revert confirmed import cleanly")
	}

	// Verify ZIP bundle export via Export modal ('e').
	zipPath := filepath.Join(tmpDir, "export_bundle.zip")
	m = pressKey(m, "e")
	m.inputs[0].SetValue(zipPath)
	m = pressKey(m, "enter")
	if m.mode != modeNormal || m.isError {
		t.Fatalf("ZIP export modal failed: mode=%v err=%v msg=%q", m.mode, m.isError, m.statusMsg)
	}
	if info, err := os.Stat(zipPath); err != nil || info.Size() == 0 {
		t.Fatalf("expected non-empty exported ZIP at %s, err=%v", zipPath, err)
	}
}

func TestQuarterSnapshotsCommandPaletteAndUndoHistory(t *testing.T) {
	m := newTestModel(t)
	q := domain.DefaultQuarter(time.Now())

	// Freeze quarter via Snapshots modal ('Z').
	m = pressKey(m, "Z")
	m.snapshotCursor = q - 1
	m = pressKey(m, "enter")
	if _, ok := m.diary.GetQuarterSnapshot(q); !ok {
		t.Fatalf("expected Quarter %d to be frozen", q)
	}
	m = pressKey(m, "esc")

	// Open Undo History Log via Command Palette (':') and revert the freeze.
	m = pressKey(m, ":")
	m.paletteInput.SetValue("undo history")
	m = pressKey(m, "enter")
	if m.mode != modeHistory {
		t.Fatalf("expected modeHistory from palette, got %v", m.mode)
	}
	m = pressKey(m, "enter")
	if _, ok := m.diary.GetQuarterSnapshot(q); ok {
		t.Fatalf("expected Undo History revert to remove Quarter %d snapshot", q)
	}
}

func TestCompactModeAndThemeLanguageAdaptation(t *testing.T) {
	m := newTestModel(t)

	updated, _ := m.Update(tea.BackgroundColorMsg{Color: color.White})
	m = updated.(Model)
	if m.theme.IsDark {
		t.Fatalf("expected light theme adaptation for white terminal background")
	}

	updated, _ = m.Update(tea.WindowSizeMsg{Width: 68, Height: 30})
	m = updated.(Model)
	if !m.isCompact() {
		t.Fatalf("expected compact mode at width 68")
	}

	tabs := m.renderedTabBar()
	schedX := layoutLeftPad
	for i := range int(tabSchedule) {
		schedX += lipgloss.Width(tabs[i])
	}
	updated, _ = m.Update(tea.MouseClickMsg{X: schedX + 1, Y: m.tabBarRowY(), Button: tea.MouseLeft})
	m = updated.(Model)
	if m.tab != tabSchedule {
		t.Fatalf("expected clicking compact Schedule tab to open tabSchedule, got %v", m.tab)
	}

	for tab := range tabCount {
		m.tab = activeTab(tab)
		v := m.View()
		if v.Content == "" || !v.AltScreen || v.MouseMode != tea.MouseModeCellMotion {
			t.Fatalf("invalid compact v2 view on tab %d", tab)
		}
	}
}
