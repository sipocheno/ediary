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
	m.SetNotifyFunc(nil)                             // never invoke real OS notifications during unit tests
	m.SetCopyFunc(func(string) error { return nil }) // never touch real OS clipboard during unit tests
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

	m = pressKey(m, "2")
	m = pressKey(m, "!")
	visible := m.visibleGrades()
	if !m.onlyRemarks || len(visible) != 1 || !visible[0].IsRemark {
		t.Fatalf("expected 1 demo remark under '!' filter, got on=%v len=%d", m.onlyRemarks, len(visible))
	}

	updated, _ := m.Update(tea.MouseClickMsg{
		X:      layoutLeftPad + 40,
		Y:      m.tableFirstRowRowY(),
		Button: tea.MouseLeft,
	})
	m = updated.(Model)
	if !strings.Contains(m.statusMsg, visible[0].Remark.Text) || m.mode != modeRemarks {
		t.Fatalf("expected click on remark to show text & open modeRemarks, mode=%v status=%q", m.mode, m.statusMsg)
	}

	m = pressKey(m, "space")
	if m.diary.ActiveRemarkCount(0) != 0 || !strings.Contains(m.View().Content, "[resolved]") {
		t.Fatalf("expected Space inside Remarks window to resolve remark, active=%d", m.diary.ActiveRemarkCount(0))
	}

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

	m = pressKey(m, "M")
	m = pressKey(m, "r")
	if m.mode != modeEditGrade || !m.editIsRemark {
		t.Fatalf("expected remark edit modal, got mode=%v editIsRemark=%v", m.mode, m.editIsRemark)
	}
	if m.isGradeModalFieldHidden(6) || !m.isGradeModalFieldHidden(7) {
		t.Fatalf("expected Resolved(6) visible and Category(7) hidden on remark edit")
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

func TestAttendanceOverlayModalAndCycle(t *testing.T) {
	m := newTestModel(t)
	origCount := len(m.diary.Attendance)
	avgBefore := m.diary.OverallAverage(0, false)

	// Open Attendance tracker ('A') and add an unexcused absence of 3 lessons -> triggers warning.
	m = pressKey(m, "A")
	if m.mode != modeAttendance {
		t.Fatalf("expected modeAttendance, got %v", m.mode)
	}
	m = pressKey(m, "a")
	if m.mode != modeAddAttendance {
		t.Fatalf("expected modeAddAttendance, got %v", m.mode)
	}
	m.inputs[0].SetValue("Mathematics")
	m.inputs[1].SetValue("absent")
	m.inputs[2].SetValue("3")
	m.inputs[5].SetValue("Skipped classes")
	m = pressKey(m, "ctrl+s")
	if m.mode != modeAttendance || m.isError || len(m.diary.Attendance) != origCount+1 {
		t.Fatalf("failed to add attendance record: mode=%v err=%v msg=%q", m.mode, m.isError, m.statusMsg)
	}
	if m.diary.UnexcusedAttendanceCount(0) != 3 || !strings.Contains(m.View().Content, "Mathematics (3)") {
		t.Fatalf("expected unexcused absence warning for Mathematics (3)")
	}
	if got := m.diary.OverallAverage(0, false); got != avgBefore {
		t.Fatalf("attendance must never alter OverallAverage")
	}

	// Cycle status via Space (absent -> excused) -> unexcused drops to 0.
	m = pressKey(m, "space")
	if m.diary.UnexcusedAttendanceCount(0) != 0 {
		t.Fatalf("expected unexcused count 0 after cycling status, got %d", m.diary.UnexcusedAttendanceCount(0))
	}
}

func TestGradeCategoryAutoWeightInModal(t *testing.T) {
	m := newTestModel(t)
	m = pressKey(m, "2")
	m = pressKey(m, "a")
	m.inputs[0].SetValue("Chemistry")
	m.inputs[1].SetValue("5")
	m.inputs[2].SetValue("") // leave weight blank to auto-fill from category
	m.inputs[5].SetValue("Midterm")
	m.inputs[7].SetValue("exam")
	m = pressKey(m, "ctrl+s")

	if m.mode != modeNormal || m.isError {
		t.Fatalf("grade submit with auto-weight failed: mode=%v err=%v msg=%q", m.mode, m.isError, m.statusMsg)
	}
	last := m.diary.Grades[len(m.diary.Grades)-1]
	if last.Category != domain.GradeCatExam || last.Weight != 3.0 {
		t.Fatalf("expected category=exam weight=3.0, got cat=%q weight=%.2f", last.Category, last.Weight)
	}
}

func TestCalendarViewAndClipboardYank(t *testing.T) {
	m := newTestModel(t)
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m.SetNowFunc(func() time.Time { return fixedNow })

	var copied string
	m.SetCopyFunc(func(s string) error {
		copied = s
		return nil
	})

	// Add 2 exams on 2026-12-20 so calendar marks it overloaded.
	m.diary.AddExam("Mathematics", "Test A", "Test", "2026-12-20", "304", "")
	m.diary.AddExam("Physics", "Test B", "Quiz", "2026-12-20", "212", "")

	m = pressKey(m, "K")
	if m.mode != modeCalendar {
		t.Fatalf("expected modeCalendar, got %v", m.mode)
	}
	m = pressKey(m, "right") // 2026-12-19 -> 2026-12-20
	frame := m.View().Content
	if !strings.Contains(frame, "2026-12-20") || !strings.Contains(frame, "OVERLOADED") {
		t.Fatalf("expected overloaded day marker on 2026-12-20 in calendar view")
	}

	m = pressKey(m, "y")
	if !strings.Contains(copied, "2026-12-20") || !strings.Contains(copied, "Test A") {
		t.Fatalf("expected calendar yank to copy agenda, got %q", copied)
	}

	// Exit calendar and yank Monday schedule on Schedule tab.
	m = pressKey(m, "esc")
	m = pressKey(m, "7")
	m.dayCursor = 0
	m = pressKey(m, "y")
	if !strings.Contains(copied, "Monday") || !strings.Contains(copied, "Mathematics") {
		t.Fatalf("expected schedule yank to copy Monday lessons, got %q", copied)
	}
}

func TestPaletteQuickAddCommands(t *testing.T) {
	m := newTestModel(t)
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m.SetNowFunc(func() time.Time { return fixedNow })

	origGrades := len(m.diary.Grades)
	origHW := len(m.diary.Homeworks)
	origAtt := len(m.diary.Attendance)

	// 1. Quick-add grade with category and auto-weight.
	m = pressKey(m, ":")
	m.paletteInput.SetValue(`add "Computer Science" 5 @test Final lab`)
	m = pressKey(m, "enter")
	if m.mode != modeNormal || len(m.diary.Grades) != origGrades+1 {
		t.Fatalf("quick-add grade failed: mode=%v grades=%d/%d status=%q", m.mode, len(m.diary.Grades), origGrades+1, m.statusMsg)
	}
	added := m.diary.Grades[len(m.diary.Grades)-1]
	if added.Subject != "Computer Science" || added.Weight != 2.0 || added.Category != domain.GradeCatTest || added.Comment != "Final lab" {
		t.Fatalf("unexpected quick-added grade: %+v", added)
	}

	// 2. Quick-add homework with relative due date and priority flag.
	m = pressKey(m, ":")
	m.paletteInput.SetValue(`hw Mathematics +3d ! Read chapter 7`)
	m = pressKey(m, "enter")
	if len(m.diary.Homeworks) != origHW+1 {
		t.Fatalf("quick-add HW failed: status=%q", m.statusMsg)
	}
	addedHW := m.diary.Homeworks[len(m.diary.Homeworks)-1]
	if !addedHW.Priority || addedHW.DueDate != "2026-12-22" || addedHW.Task != "Read chapter 7" {
		t.Fatalf("unexpected quick-added HW: %+v", addedHW)
	}

	// 3. Quick-add attendance.
	m = pressKey(m, ":")
	m.paletteInput.SetValue(`att Physics sick 2 Flu`)
	m = pressKey(m, "enter")
	if len(m.diary.Attendance) != origAtt+1 {
		t.Fatalf("quick-add attendance failed: status=%q", m.statusMsg)
	}
	addedAtt := m.diary.Attendance[len(m.diary.Attendance)-1]
	if addedAtt.Kind != domain.AttendSick || addedAtt.Lessons != 2 || addedAtt.Reason != "Flu" {
		t.Fatalf("unexpected quick-added attendance: %+v", addedAtt)
	}
}

func TestWeightProfileCyclingAndIsolatedCalcCursor(t *testing.T) {
	m := newTestModel(t)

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

	allowed := make(map[string]bool, len(riskStats))
	for _, st := range riskStats {
		allowed[st.Subject] = true
	}
	for range len(riskStats) + 1 {
		m = pressKey(m, "right")
		curStats := m.calcSubjectStats(m.now())
		if len(curStats) != len(riskStats) || !allowed[curStats[m.calcCursor].Subject] {
			t.Fatalf("calculator navigated outside onlyRiskStats filter: cur=%q", curStats[m.calcCursor].Subject)
		}
	}

	m = pressKey(m, "W")
	if m.diary.Settings.WeightProfile != domain.WeightProfileUniversity {
		t.Fatalf("expected university weight profile after W, got %q", m.diary.Settings.WeightProfile)
	}
	m = pressKey(m, "w")
	if m.calcWeight() != 2.0 {
		t.Fatalf("expected calcWeight=2.0 in university profile, got %.2f", m.calcWeight())
	}

	m = pressKey(m, "esc")
	if m.statCursor >= len(m.visibleSubjectStats(m.now())) {
		t.Fatalf("statCursor out of bounds after closing calculator: %d", m.statCursor)
	}
}

func TestBiWeeklyScheduleCyclingAndStrictClickBounds(t *testing.T) {
	m := newTestModel(t)
	m = pressKey(m, "7")
	m.dayCursor = 0

	if got := len(m.visibleLessons()); got != 4 {
		t.Fatalf("expected 4 Monday lessons under WeekAll, got %d", got)
	}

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

	updated, _ = m.Update(tea.MouseClickMsg{X: weekStartX + 2, Y: weekRowY, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.scheduleWeek != domain.WeekOdd || len(m.visibleLessons()) != 3 {
		t.Fatalf("expected 3 Monday lessons under WeekOdd after clicking badge, got week=%d len=%d", m.scheduleWeek, len(m.visibleLessons()))
	}

	m = pressKey(m, "w")
	lessons := m.visibleLessons()
	if m.scheduleWeek != domain.WeekEven || len(lessons) != 3 {
		t.Fatalf("expected 3 Monday lessons under WeekEven, got week=%d len=%d", m.scheduleWeek, len(lessons))
	}
}

func TestPomodoroDeadlineNoDriftOnSleep(t *testing.T) {
	m := newTestModel(t)
	curNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m.SetNowFunc(func() time.Time { return curNow })

	m = pressKey(m, "6")
	sessionsBefore := len(m.diary.StudySessions)

	m = pressKey(m, "space")
	if !m.focus.running || m.focus.deadline.IsZero() {
		t.Fatalf("expected running Pomodoro with absolute deadline")
	}

	curNow = curNow.Add(10 * time.Minute)
	updated, _ := m.Update(focusTickMsg{id: m.focus.tickID, at: curNow})
	m = updated.(Model)
	if m.focus.remaining != 15*time.Minute {
		t.Fatalf("expected 15m remaining after 10m sleep jump, got %v", m.focus.remaining)
	}

	curNow = curNow.Add(15 * time.Minute)
	updated, _ = m.Update(focusTickMsg{id: m.focus.tickID, at: curNow})
	m = updated.(Model)
	if m.focus.running || !m.focus.onBreak || len(m.diary.StudySessions) != sessionsBefore+1 {
		t.Fatalf("expected work block completion after sleep jump")
	}
}

func TestFocusSubjectSurvivesRename(t *testing.T) {
	m := newTestModel(t)
	m = pressKey(m, "6")
	m.setFocusSubjectByName("Physics")

	m = pressKey(m, "R")
	m.inputs[0].SetValue("Astrophysics")
	m = pressKey(m, "enter")
	if m.currentFocusSubject() != "Astrophysics" {
		t.Fatalf("expected Focus subject to track renamed name 'Astrophysics', got %q", m.currentFocusSubject())
	}
}

func TestImportDiffPreviewConfirmAutoBackupAndZIPExportModal(t *testing.T) {
	m := newTestModel(t)
	origGrades := len(m.diary.Grades)
	origRemarks := len(m.diary.Remarks)

	tmpDir := t.TempDir()
	csvPath := filepath.Join(tmpDir, "import_v4.csv")
	csvData := "Date,Quarter,Subject,Grade,Weight,Comment,Draft,Category\n" +
		"2026-10-12,1,Chemistry,5,0.5,Lab,no,hw\n" +
		"2026-10-15,1,Chemistry,!,,Forgot lab coat,[resolved],\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0644); err != nil {
		t.Fatalf("write temp CSV: %v", err)
	}

	m = pressKey(m, "i")
	m.inputs[0].SetValue(csvPath)
	m = pressKey(m, "enter")
	if m.mode != modeImportPreview || m.pendingImport == nil {
		t.Fatalf("expected modeImportPreview, got %v", m.mode)
	}
	m = pressKey(m, "enter")
	if m.mode != modeNormal || len(m.diary.Grades) != origGrades+1 || len(m.diary.Remarks) != origRemarks+1 {
		t.Fatalf("confirming preview failed")
	}
	if m.diary.Grades[len(m.diary.Grades)-1].Category != domain.GradeCatHW {
		t.Fatalf("expected imported CSV grade to keep Category=hw")
	}

	alt := m.diary.Clone()
	alt.Owner = "ImportedOwner"
	jsonPath := filepath.Join(tmpDir, "replace.json")
	if _, err := storage.Export(alt, 0, jsonPath, false, i18n.Get("en")); err != nil {
		t.Fatalf("export replacement JSON: %v", err)
	}
	m = pressKey(m, "i")
	m.inputs[0].SetValue(jsonPath)
	m = pressKey(m, "enter")
	m = pressKey(m, "enter")
	backups, err := storage.ListBackups(m.store.Path())
	if err != nil || len(backups) == 0 {
		t.Fatalf("expected automatic on-disk safety backup before JSON replacement")
	}

	zipPath := filepath.Join(tmpDir, "export_bundle.zip")
	m = pressKey(m, "e")
	m.inputs[0].SetValue(zipPath)
	m = pressKey(m, "enter")
	if info, err := os.Stat(zipPath); err != nil || info.Size() == 0 {
		t.Fatalf("expected non-empty exported ZIP at %s", zipPath)
	}
}

func TestViewCacheHitsAcrossPomodoroTicks(t *testing.T) {
	m := newTestModel(t)
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m.SetNowFunc(func() time.Time { return fixedNow })

	m = pressKey(m, "6")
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

	updated, _ = m.Update(tea.WindowSizeMsg{Width: 50, Height: 34})
	m = updated.(Model)
	if !m.isCompact() || len(m.renderedTabRows()) < 2 {
		t.Fatalf("expected wrapped compact tabs at width 50")
	}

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
		t.Fatalf("expected clicking wrapped Schedule tab to open tabSchedule, got %v", m.tab)
	}

	m.tab = tabFocus
	gridX, gridY := m.focusHeatmapOrigin(fixedNow)
	updated, _ = m.Update(tea.MouseClickMsg{X: gridX, Y: gridY, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.focus.selectedDate == "" {
		t.Fatalf("expected heatmap click at width 50 to select a calendar date")
	}
}
