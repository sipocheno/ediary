package tui

import (
	"errors"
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

type failingBackupStore struct {
	storage.Store
	backupErr error
}

func (f failingBackupStore) Backup() (string, error) {
	return "", f.backupErr
}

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
	m.inputs[gradeFieldSubject].SetValue("History")
	m.inputs[gradeFieldComment].SetValue("Forgot atlas for map quiz")
	m.focusField(gradeFieldComment)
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
	if !m.isGradeModalFieldHidden(gradeFieldCategory) || !m.isGradeModalFieldHidden(gradeFieldWeight) || m.isGradeModalFieldHidden(gradeFieldDraftOrResolved) {
		t.Fatalf("expected Category(2) and Weight(3) hidden and Resolved(7) visible on remark edit")
	}

	m.inputs[gradeFieldComment].SetValue("Brought signed lab notebook")
	m.inputs[gradeFieldDraftOrResolved].SetValue("yes")
	m.focusField(gradeFieldDraftOrResolved)
	m = pressKey(m, "enter")
	if m.mode != modeNormal || m.isError {
		t.Fatalf("failed to submit remark edit modal: mode=%v err=%v msg=%q", m.mode, m.isError, m.statusMsg)
	}
	if m.diary.ActiveRemarkCount(0) != 0 || !m.diary.Remarks[0].Resolved {
		t.Fatalf("expected remark to be marked resolved via edit modal: %+v", m.diary.Remarks[0])
	}
}

func TestAttendanceOverlayModalClickAndCycle(t *testing.T) {
	m := newTestModel(t)
	origCount := len(m.diary.Attendance)
	avgBefore := m.diary.OverallAverage(0, false)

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

	// Clicking the currently highlighted attendance row cycles status (absent -> excused).
	updated, _ := m.Update(tea.MouseClickMsg{
		X:      layoutLeftPad + 12,
		Y:      m.attendanceFirstRowY(),
		Button: tea.MouseLeft,
	})
	m = updated.(Model)
	if m.diary.UnexcusedAttendanceCount(0) != 0 {
		t.Fatalf("expected unexcused count 0 after clicking selected row to cycle status, got %d", m.diary.UnexcusedAttendanceCount(0))
	}
}

func TestGradeCategoryBeforeWeightAutoFillsWeight(t *testing.T) {
	m := newTestModel(t)
	m = pressKey(m, "2")
	m = pressKey(m, "a")
	m.inputs[gradeFieldSubject].SetValue("Chemistry")
	m.inputs[gradeFieldValue].SetValue("5")
	m.inputs[gradeFieldCategory].SetValue("exam")
	m.focusField(gradeFieldCategory)

	// Pressing Tab steps from Category -> Weight and pre-fills 3 automatically.
	m = pressKey(m, "tab")
	if m.focusIndex != gradeFieldWeight || m.inputs[gradeFieldWeight].Value() != "3" {
		t.Fatalf("expected Tab from Category to focus Weight pre-filled with '3', got idx=%d val=%q",
			m.focusIndex, m.inputs[gradeFieldWeight].Value())
	}

	m.inputs[gradeFieldComment].SetValue("Midterm")
	m = pressKey(m, "ctrl+s")

	if m.mode != modeNormal || m.isError {
		t.Fatalf("grade submit with auto-weight failed: mode=%v err=%v msg=%q", m.mode, m.isError, m.statusMsg)
	}
	last := m.diary.Grades[len(m.diary.Grades)-1]
	if last.Category != domain.GradeCatExam || last.Weight != 3.0 {
		t.Fatalf("expected category=exam weight=3.0, got cat=%q weight=%.2f", last.Category, last.Weight)
	}
}

func TestCalendarViewClickCacheAndClipboardOSC52Fallback(t *testing.T) {
	m := newTestModel(t)
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m.SetNowFunc(func() time.Time { return fixedNow })

	var copied string
	m.SetCopyFunc(func(s string) error {
		copied = s
		return nil
	})

	m.diary.AddExam("Mathematics", "Test A", "Test", "2026-12-20", "304", "")
	m.diary.AddExam("Physics", "Test B", "Quiz", "2026-12-20", "212", "")

	m = pressKey(m, "K")
	if m.mode != modeCalendar {
		t.Fatalf("expected modeCalendar, got %v", m.mode)
	}

	// Render twice -> second render should hit MonthCalendar cache without extra misses.
	_ = m.View()
	hitsBefore, missesBefore := m.cache.Metrics()
	_ = m.View()
	hitsAfter, missesAfter := m.cache.Metrics()
	if hitsAfter <= hitsBefore || missesAfter != missesBefore {
		t.Fatalf("expected calendar render to hit viewCache: hits %d->%d misses %d->%d",
			hitsBefore, hitsAfter, missesBefore, missesAfter)
	}

	// Click on the Sunday cell in the week containing 2026-12-20 (grid row 2, col 6).
	gridX, gridY := m.calendarGridOrigin()
	cellW := m.calendarCellWidth()
	updated, _ := m.Update(tea.MouseClickMsg{
		X:      gridX + 6*cellW + 1,
		Y:      gridY + 2,
		Button: tea.MouseLeft,
	})
	m = updated.(Model)
	if m.calDate.Format("2006-01-02") != "2026-12-20" {
		t.Fatalf("expected calendar click to select 2026-12-20, got %s", m.calDate.Format("2006-01-02"))
	}

	frame := m.View().Content
	if !strings.Contains(frame, "2026-12-20") || !strings.Contains(frame, "OVERLOADED") {
		t.Fatalf("expected overloaded day marker on 2026-12-20 in calendar view")
	}

	m = pressKey(m, "y")
	if !strings.Contains(copied, "2026-12-20") || !strings.Contains(copied, "Test A") {
		t.Fatalf("expected calendar yank to copy agenda, got %q", copied)
	}

	// When native clipboard binary fails, yank falls back to tea.SetClipboard (OSC 52 tea.Cmd).
	m.SetCopyFunc(func(string) error { return errors.New("no clipboard binary") })
	m = pressKey(m, "esc")
	m = pressKey(m, "7")
	m.dayCursor = 0
	m, cmd := pressKeyCmd(m, "y")
	if m.isError || cmd == nil {
		t.Fatalf("expected OSC 52 fallback tea.Cmd on clipboard error, isError=%v cmd=%v status=%q", m.isError, cmd, m.statusMsg)
	}
}

func TestPaletteQuickAddCommandsAndSyntaxHint(t *testing.T) {
	m := newTestModel(t)
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	m.SetNowFunc(func() time.Time { return fixedNow })

	origGrades := len(m.diary.Grades)
	origHW := len(m.diary.Homeworks)
	origAtt := len(m.diary.Attendance)

	// Invalid quick-add grade shows syntax hint and keeps palette open on Enter.
	m = pressKey(m, ":")
	m.paletteInput.SetValue("add Math 9")
	if !strings.Contains(m.View().Content, "Syntax: add") {
		t.Fatalf("expected syntax hint in palette view for invalid quick-add command")
	}
	m = pressKey(m, "enter")
	if m.mode != modePalette || !m.isError {
		t.Fatalf("expected invalid quick-add Enter to keep palette open with error status, mode=%v err=%v", m.mode, m.isError)
	}

	// 1. Quick-add grade with category and auto-weight.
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

func TestFocusLinkedTargetSyncsOnEditAndClearsOnComplete(t *testing.T) {
	m := newTestModel(t)
	m = pressKey(m, "3") // Homework tab
	hws := m.visibleHomeworks(m.now())
	if len(hws) == 0 {
		t.Fatalf("expected active homework in demo diary")
	}
	targetID := hws[0].ID

	// Link homework to Pomodoro via 'F'.
	m = pressKey(m, "F")
	if m.tab != tabFocus || m.focus.targetKind != domain.TargetKindHW || m.focus.targetID != targetID {
		t.Fatalf("expected HW %d linked to Pomodoro, got kind=%q id=%d", targetID, m.focus.targetKind, m.focus.targetID)
	}

	// Editing the linked homework updates focus.targetTitle automatically.
	m.commitMutation(func() {
		m.diary.UpdateHomeworkByID(targetID, hws[0].Subject, "Renamed problem set", hws[0].DueDate, true)
	}, "Updated HW")
	if m.focus.targetTitle != "Renamed problem set" {
		t.Fatalf("expected focus targetTitle synced after HW edit, got %q", m.focus.targetTitle)
	}

	// Marking the linked homework done clears the Pomodoro target link.
	m.commitMutation(func() {
		m.diary.ToggleHomeworkByID(targetID)
	}, "Completed HW")
	if m.focus.targetKind != "" || m.focus.targetID != 0 || m.focus.targetTitle != "" {
		t.Fatalf("expected Pomodoro target link cleared when HW is completed, got kind=%q id=%d title=%q",
			m.focus.targetKind, m.focus.targetID, m.focus.targetTitle)
	}
}

func TestCalculatorApplyClearsRiskFilterInsteadOfBlankView(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := &domain.Diary{
		Owner:    "Tester",
		Settings: domain.DefaultSettings(),
	}
	d.AddGrade("Math", 5, 1.0, 2, "OK", now, false)
	d.AddGrade("Physics", 3, 1.0, 2, "Risk", now, false) // only at-risk subject

	store := storage.NewJSONStore(filepath.Join(t.TempDir(), "calc.json"), "en")
	if err := store.Save(d); err != nil {
		t.Fatalf("save calc diary: %v", err)
	}
	m := NewModel(d, store)
	m.SetNotifyFunc(nil)
	m.SetNowFunc(func() time.Time { return now })

	m = pressKey(m, "5") // Stats
	m = pressKey(m, "o") // onlyRiskStats -> only Physics
	m = pressKey(m, "c") // open calculator on Physics
	if !m.calcFiltered || m.mode != modeCalculator {
		t.Fatalf("expected filtered calculator on Physics")
	}

	// Simulate two 4s and apply ('A') -> Physics avg becomes 3.67 («4») without creating a leave-one-out anomaly.
	m = pressKey(m, "4")
	m = pressKey(m, "4")
	m = pressKey(m, "A")
	if m.mode != modeCalculator || m.calcFiltered {
		t.Fatalf("expected calculator to stay open and drop empty risk filter, mode=%v calcFiltered=%v", m.mode, m.calcFiltered)
	}
	content := m.View().Content
	if !strings.Contains(strings.ToUpper(content), "PHYSICS") || !strings.Contains(content, "WHAT-IF") {
		t.Fatalf("expected non-empty calculator view still focused on Physics after Apply")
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

func TestImportDiffPreviewBackupFailureAbortsAndZIPExportModal(t *testing.T) {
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

	// If safety Backup() fails, JSON replacement must abort without overwriting diary.
	origStore := m.store
	origOwner := m.diary.Owner
	m.store = failingBackupStore{Store: origStore, backupErr: errors.New("disk full")}
	m = pressKey(m, "i")
	m.inputs[0].SetValue(jsonPath)
	m = pressKey(m, "enter")
	m = pressKey(m, "enter")
	if m.mode != modeImportPreview || !m.isError || m.diary.Owner != origOwner {
		t.Fatalf("expected failed safety backup to abort JSON replacement: mode=%v err=%v owner=%q",
			m.mode, m.isError, m.diary.Owner)
	}

	// Restoring working store allows backup + JSON replacement to succeed.
	m.store = origStore
	m = pressKey(m, "enter")
	if m.mode != modeNormal || m.diary.Owner != "ImportedOwner" {
		t.Fatalf("JSON replacement failed after restoring store: mode=%v owner=%q", m.mode, m.diary.Owner)
	}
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
