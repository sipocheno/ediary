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
	"ediary/internal/i18n"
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

func TestEditRemarkResolvedInModal(t *testing.T) {
	m := newTestModel(t)
	if m.diary.ActiveRemarkCount(0) != 1 {
		t.Fatalf("expected 1 active remark initially")
	}

	// Open Remarks window ('M') and edit the selected remark ('r').
	m = pressKey(m, "M")
	m = pressKey(m, "r")
	if m.mode != modeEditGrade || !m.editIsRemark {
		t.Fatalf("expected remark edit modal, got mode=%v editIsRemark=%v", m.mode, m.editIsRemark)
	}
	if m.isGradeModalFieldHidden(6) {
		t.Fatalf("expected Resolved field (index 6) to be visible when editing an existing remark")
	}
	if !strings.Contains(m.View().Content, m.tr.LblRemarkResolved) {
		t.Fatalf("expected rendered modal to display %q", m.tr.LblRemarkResolved)
	}

	m.inputs[5].SetValue("Brought signed lab notebook")
	m.inputs[6].SetValue("yes")
	m.focusField(6)
	m = pressKey(m, "enter")
	if m.mode != modeNormal || m.isError {
		t.Fatalf("failed to submit remark edit modal: mode=%v err=%v msg=%q", m.mode, m.isError, m.statusMsg)
	}
	if m.diary.ActiveRemarkCount(0) != 0 || !m.diary.Remarks[0].Resolved {
		t.Fatalf("expected remark to be marked resolved via edit modal: %+v", m.diary.Remarks[0])
	}
}

func TestWeightProfileCyclingAndIsolatedCalcCursor(t *testing.T) {
	m := newTestModel(t)

	// Switch to Stats tab, enable onlyRiskStats ('o'), and open calculator ('c').
	m = pressKey(m, "5")
	m = pressKey(m, "o")
	riskStats := m.visibleSubjectStats(m.now())
	if len(riskStats) == 0 {
		t.Fatalf("expected at least 1 risk/goal subject in demo diary")
	}
	wantSubj := riskStats[0].Subject

	m = pressKey(m, "c")
	if m.mode != modeCalculator || !m.calcFiltered {
		t.Fatalf("expected filtered modeCalculator, got mode=%v calcFiltered=%v", m.mode, m.calcFiltered)
	}
	if !strings.Contains(strings.ToUpper(m.View().Content), strings.ToUpper(wantSubj)) {
		t.Fatalf("expected calculator to align to %q despite onlyRiskStats filter", wantSubj)
	}

	// Verify left/right cycling stays strictly inside the risk-filtered subject list.
	allowed := make(map[string]bool, len(riskStats))
	for _, st := range riskStats {
		allowed[st.Subject] = true
	}
	for range len(riskStats) + 1 {
		m = pressKey(m, "right")
		curStats := m.calcSubjectStats(m.now())
		if len(curStats) != len(riskStats) || !allowed[curStats[m.calcCursor].Subject] {
			t.Fatalf("calculator navigated outside onlyRiskStats filter: cur=%q allowed=%v",
				curStats[m.calcCursor].Subject, allowed)
		}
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
	if m.statCursor >= len(m.visibleSubjectStats(m.now())) {
		t.Fatalf("statCursor out of bounds after closing calculator: %d", m.statCursor)
	}
}

func TestBiWeeklyScheduleCyclingAndStrictClickBounds(t *testing.T) {
	m := newTestModel(t)
	m = pressKey(m, "7") // Schedule tab
	m.dayCursor = 0      // Monday (2 every-week + 1 Odd + 1 Even = 4)

	if got := len(m.visibleLessons()); got != 4 {
		t.Fatalf("expected 4 Monday lessons under WeekAll, got %d", got)
	}

	// Find exact X bounds of the Week badge and click empty space to the right of it -> must NOT cycle.
	schedRows := m.renderedScheduleBarRows()
	weekRowY := m.scheduleDayRowY()
	weekStartX, weekEndX := -1, -1
	for rowIdx, row := range schedRows {
		x := layoutLeftPad
		for _, seg := range row {
			w := lipgloss.Width(seg.text)
			if seg.action == schedActionWeek {
				weekRowY = m.scheduleDayRowY() + rowIdx
				weekStartX = x
				weekEndX = x + w
			}
			x += w
		}
	}
	if weekStartX < 0 {
		t.Fatalf("week badge segment not found in renderedScheduleBarRows")
	}

	updated, _ := m.Update(tea.MouseClickMsg{X: weekEndX + 8, Y: weekRowY, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.scheduleWeek != domain.WeekAll {
		t.Fatalf("clicking empty space right of Week badge must not cycle week, got %d", m.scheduleWeek)
	}

	// Clicking inside the Week badge bounds cycles All -> Odd.
	updated, _ = m.Update(tea.MouseClickMsg{X: weekStartX + 2, Y: weekRowY, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.scheduleWeek != domain.WeekOdd || len(m.visibleLessons()) != 3 {
		t.Fatalf("expected 3 Monday lessons under WeekOdd after clicking badge, got week=%d len=%d", m.scheduleWeek, len(m.visibleLessons()))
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

func TestPomodoroDeadlineNoDriftOnSleep(t *testing.T) {
	m := newTestModel(t)
	curNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m.SetNowFunc(func() time.Time { return curNow })

	m = pressKey(m, "6") // Focus tab
	sessionsBefore := len(m.diary.StudySessions)

	// Start 25m focus timer at 10:00:00.
	m = pressKey(m, "space")
	if !m.focus.running || m.focus.deadline.IsZero() {
		t.Fatalf("expected running Pomodoro with absolute deadline")
	}

	// Simulate laptop sleep for 10 minutes: single tick arrives at 10:10:00 -> remaining should be 15m, not 24m59s.
	curNow = curNow.Add(10 * time.Minute)
	updated, _ := m.Update(focusTickMsg{id: m.focus.tickID, at: curNow})
	m = updated.(Model)
	if m.focus.remaining != 15*time.Minute {
		t.Fatalf("expected 15m remaining after 10m sleep jump, got %v", m.focus.remaining)
	}

	// Pause after another 2 minutes and resume -> remaining preserved accurately.
	curNow = curNow.Add(2 * time.Minute)
	m = pressKey(m, "space")
	if m.focus.running || m.focus.remaining != 13*time.Minute {
		t.Fatalf("expected paused timer with 13m remaining, got running=%v rem=%v", m.focus.running, m.focus.remaining)
	}
	m = pressKey(m, "space")

	// Next tick arrives after remaining 13m elapses -> completes work block and logs 25m session.
	curNow = curNow.Add(13 * time.Minute)
	updated, _ = m.Update(focusTickMsg{id: m.focus.tickID, at: curNow})
	m = updated.(Model)
	if m.focus.running || !m.focus.onBreak || len(m.diary.StudySessions) != sessionsBefore+1 {
		t.Fatalf("expected work block completion after sleep jump: running=%v onBreak=%v sessions=%d",
			m.focus.running, m.focus.onBreak, len(m.diary.StudySessions))
	}
}

func TestFocusSubjectSurvivesRename(t *testing.T) {
	m := newTestModel(t)
	m = pressKey(m, "6") // Focus tab
	m.setFocusSubjectByName("Physics")
	if m.currentFocusSubject() != "Physics" {
		t.Fatalf("expected Physics selected on Focus tab, got %q", m.currentFocusSubject())
	}

	// Rename "Physics" -> "Astrophysics" (moves to the top of alphabetical order).
	m = pressKey(m, "R")
	if m.mode != modeRenameSubject {
		t.Fatalf("expected modeRenameSubject, got %v", m.mode)
	}
	m.inputs[0].SetValue("Astrophysics")
	m = pressKey(m, "enter")
	if m.mode != modeNormal || m.isError {
		t.Fatalf("rename failed: mode=%v err=%v msg=%q", m.mode, m.isError, m.statusMsg)
	}
	if m.currentFocusSubject() != "Astrophysics" {
		t.Fatalf("expected Focus subject to track renamed name 'Astrophysics', got %q", m.currentFocusSubject())
	}

	// Rename an unrelated subject "Literature" -> "Z-Literature": Focus must stay on "Astrophysics".
	m.diary.RenameSubject("Literature", "Z-Literature")
	m.clampCursors()
	if m.currentFocusSubject() != "Astrophysics" {
		t.Fatalf("expected Focus subject to remain 'Astrophysics' after unrelated rename, got %q", m.currentFocusSubject())
	}
}

func TestImportDiffPreviewConfirmAutoBackupAndZIPExportModal(t *testing.T) {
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

	// Step 3: Full JSON replacement via TUI must write an on-disk safety backup before overwriting.
	alt := m.diary.Clone()
	alt.Owner = "ImportedOwner"
	jsonPath := filepath.Join(tmpDir, "replace.json")
	if _, err := storage.Export(alt, 0, jsonPath, false, i18n.Get("en")); err != nil {
		t.Fatalf("export replacement JSON: %v", err)
	}

	m = pressKey(m, "i")
	m.inputs[0].SetValue(jsonPath)
	m = pressKey(m, "enter")
	if m.mode != modeImportPreview {
		t.Fatalf("expected modeImportPreview for JSON import, got %v", m.mode)
	}
	m = pressKey(m, "enter")
	if m.mode != modeNormal || m.diary.Owner != "ImportedOwner" {
		t.Fatalf("JSON import replacement failed: mode=%v owner=%q", m.mode, m.diary.Owner)
	}
	backups, err := storage.ListBackups(m.store.Path())
	if err != nil || len(backups) == 0 {
		t.Fatalf("expected automatic on-disk safety backup before JSON replacement, got len=%d err=%v", len(backups), err)
	}

	// Step 4: Verify ZIP bundle export via Export modal ('e').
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
	q := domain.DefaultQuarter(m.now())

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

func TestViewCacheHitsAcrossPomodoroTicks(t *testing.T) {
	m := newTestModel(t)
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m.SetNowFunc(func() time.Time { return fixedNow })

	// First render populates cache for Dashboard + header average.
	_ = m.View()
	_, misses1 := m.cache.Metrics()
	if misses1 == 0 {
		t.Fatalf("expected initial render to record cache misses")
	}

	// Simulate 5 Pomodoro 1-second ticks within the same minute -> View() must hit cache with 0 new misses.
	m = pressKey(m, "6") // Focus tab
	m = pressKey(m, "space")
	_ = m.View()
	hitsBefore, missesBefore := m.cache.Metrics()

	for range 5 {
		fixedNow = fixedNow.Add(time.Second)
		updated, _ := m.Update(focusTickMsg{id: m.focus.tickID, at: fixedNow})
		m = updated.(Model)
		_ = m.View()
	}

	hitsAfter, missesAfter := m.cache.Metrics()
	if hitsAfter <= hitsBefore || missesAfter != missesBefore {
		t.Fatalf("expected cache hits across 1s ticks with zero extra misses: hits %d->%d, misses %d->%d",
			hitsBefore, hitsAfter, missesBefore, missesAfter)
	}

	// A diary mutation invalidates the cache so updated stats are recomputed.
	m.commitMutation(func() {
		m.diary.AddGrade("Mathematics", 5, 2.0, 2, "Fresh", fixedNow, false)
	}, "Added grade")
	_ = m.View()
	_, missesAfterMut := m.cache.Metrics()
	if missesAfterMut <= missesAfter {
		t.Fatalf("expected cache invalidation after mutation to trigger recomputation")
	}
}

func TestCompactAndUltraNarrowLayoutHitTesting(t *testing.T) {
	m := newTestModel(t)
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m.SetNowFunc(func() time.Time { return fixedNow })

	updated, _ := m.Update(tea.BackgroundColorMsg{Color: color.White})
	m = updated.(Model)
	if m.theme.IsDark {
		t.Fatalf("expected light theme adaptation for white terminal background")
	}

	// Ultra-narrow terminal (< 56 cols): tabs wrap onto 2 rows and schedule bar wraps onto 2 rows.
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 50, Height: 34})
	m = updated.(Model)
	if !m.isCompact() || len(m.renderedTabRows()) < 2 {
		t.Fatalf("expected wrapped compact tabs at width 50, got rows=%d", len(m.renderedTabRows()))
	}

	// Click wrapped Schedule tab via renderedTabRows coordinates.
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
		t.Fatalf("expected clicking wrapped Schedule tab at (%d,%d) to open tabSchedule, got %v", clickX, clickY, m.tab)
	}

	// Verify Focus heatmap click at ultra-narrow width 50 hits week=0, day=0 accurately.
	m.tab = tabFocus
	gridX, gridY := m.focusHeatmapOrigin(fixedNow)
	updated, _ = m.Update(tea.MouseClickMsg{X: gridX, Y: gridY, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.focus.selectedDate == "" {
		t.Fatalf("expected heatmap click at (%d,%d) in width 50 to select a calendar date", gridX, gridY)
	}

	for tab := range tabCount {
		m.tab = activeTab(tab)
		v := m.View()
		if v.Content == "" || !v.AltScreen || v.MouseMode != tea.MouseModeCellMotion {
			t.Fatalf("invalid ultra-narrow v2 view on tab %d", tab)
		}
	}
}
