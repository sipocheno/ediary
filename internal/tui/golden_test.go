package tui

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
)

var updateGolden = flag.Bool("update", false, "update golden snapshot files in testdata/")

var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

func stripANSI(s string) string {
	return ansiRegexp.ReplaceAllString(s, "")
}

func newDeterministicGoldenModel(t *testing.T, width, height int) (Model, time.Time) {
	t.Helper()
	fixedNow := time.Date(2026, 12, 19, 10, 30, 0, 0, time.Local)
	cfg := domain.DefaultSettings(fixedNow)
	cfg.Theme = "dark"
	cfg.Language = "en"
	cfg.ActiveYear = "2026/2027"
	cfg.PrimaryYear = "2026/2027"

	d := &domain.Diary{
		SchemaVersion: domain.CurrentSchemaVersion,
		Owner:         "Alex",
		Settings:      cfg,
		Years:         []domain.YearConfig{domain.DefaultYearConfig("2026/2027")},
		UpdatedAt:     fixedNow,
		BellSchedule:  domain.DefaultBellSchedule(),
		Grades: []domain.Grade{
			{ID: 1, AcademicYear: "2026/2027", Subject: "Mathematics", Value: 5, Weight: 2.0, Period: 2, Category: domain.GradeCatTest, Comment: "Unit test", Date: fixedNow.AddDate(0, 0, -9)},
			{ID: 2, AcademicYear: "2026/2027", Subject: "Mathematics", Value: 4, Weight: 1.0, Period: 2, Category: domain.GradeCatQuiz, Comment: "Quiz", Date: fixedNow.AddDate(0, 0, -2)},
			{ID: 3, AcademicYear: "2026/2027", Subject: "Physics", Value: 3, Weight: 1.5, Period: 2, Category: domain.GradeCatQuiz, Comment: "Oral quiz", Date: fixedNow.AddDate(0, 0, -14)},
			{ID: 4, AcademicYear: "2026/2027", Subject: "Physics", Value: 5, Weight: 1.0, Period: 1, Category: domain.GradeCatClasswork, Comment: "Mechanics", Date: fixedNow.AddDate(0, 0, -45)},
			{ID: 5, AcademicYear: "2026/2027", Subject: "Physics", Value: 5, Weight: 2.0, Period: 2, Category: domain.GradeCatExam, Comment: "Forecast", Draft: true, Date: fixedNow},
		},
		Remarks: []domain.Remark{
			{ID: 1, AcademicYear: "2026/2027", Subject: "Physics", Period: 2, Text: "Forgot lab notebook", Date: fixedNow.AddDate(0, 0, -1)},
		},
		Attendance: []domain.Attendance{
			{ID: 1, AcademicYear: "2026/2027", Subject: "Physics", Period: 2, Kind: domain.AttendSick, Lessons: 2, Reason: "Medical note", Date: fixedNow.AddDate(0, 0, -4)},
			{ID: 2, AcademicYear: "2026/2027", Subject: "History", Period: 2, Kind: domain.AttendLate, Lessons: 1, Reason: "Traffic", Date: fixedNow.AddDate(0, 0, -1)},
		},
		Homeworks: []domain.Homework{
			{
				ID: 1, Subject: "Mathematics", Task: "Solve problems #12-18", DueDate: "2026-12-19", Priority: true, Done: false, Recurrence: domain.RecurrenceWeekly,
				Subtasks: []domain.Subtask{{ID: 1, Title: "Part 1", Done: true}, {ID: 2, Title: "Part 2", Done: false}},
				Created:  fixedNow,
			},
			{ID: 2, Subject: "Physics", Task: "Lab report draft", DueDate: "2026-12-20", Priority: false, Done: false, Created: fixedNow},
		},
		Schedule: []domain.Lesson{
			{ID: 1, Day: 0, StartTime: "08:30", Subject: "Mathematics", Room: "304", WeekParity: domain.WeekAll},
			{ID: 2, Day: 0, StartTime: "09:25", Subject: "Computer Science", Room: "401", WeekParity: domain.WeekOdd},
			{ID: 3, Day: 0, StartTime: "09:25", Subject: "Physics Lab", Room: "214", WeekParity: domain.WeekEven},
		},
		Exams: []domain.Exam{
			{ID: 1, Subject: "Mathematics", Title: "Trigonometric equations", Kind: "Test", Date: "2026-12-21", Room: "304", Notes: "Identities", Created: fixedNow},
		},
		Notes: []domain.SubjectNote{
			{AcademicYear: "2026/2027", Subject: "Physics", Teacher: "Prof. Clark", TargetGrade: 5, Credits: 4.0, Notes: "Focus on labs", UpdatedAt: fixedNow},
		},
		StudySessions: []domain.StudySession{
			{ID: 1, Subject: "Mathematics", Minutes: 50, Notes: "Equations", TargetKind: domain.TargetKindHW, TargetID: 1, TargetTitle: "Solve problems #12-18", CompletedAt: fixedNow.Add(-2 * time.Hour)},
			{ID: 2, Subject: "Physics", Minutes: 25, Notes: "Mechanics", CompletedAt: fixedNow.AddDate(0, 0, -1)},
		},
	}
	d.Normalize(fixedNow)

	store := storage.NewJSONStore(filepath.Join(t.TempDir(), "golden.json"), "en")
	if err := store.Save(d); err != nil {
		t.Fatalf("save golden diary: %v", err)
	}

	m := NewModel(d, store,
		WithThemeRegistry(NewEmptyThemeRegistry()),
		WithAppConfig(config.Default()),
		WithNotifyFunc(nil),
		WithCopyFunc(func(string) error { return nil }),
		WithNowFunc(func() time.Time { return fixedNow }),
		WithInitialStatus("Ready"),
	)
	m.dayCursor = 0
	updated, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return updated.(Model), fixedNow
}

func assertGoldenOrUpdate(t *testing.T, name, actual string) {
	t.Helper()
	goldenPath := filepath.Join("testdata", name+".golden")
	if *updateGolden {
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0755); err != nil {
			t.Fatalf("mkdir testdata: %v", err)
		}
		if err := os.WriteFile(goldenPath, []byte(actual), 0644); err != nil {
			t.Fatalf("write golden %s: %v", goldenPath, err)
		}
		return
	}
	wantBytes, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("missing/unreadable golden snapshot %s (run `go test ./internal/tui -update` to generate): %v", goldenPath, err)
	}
	want := strings.ReplaceAll(string(wantBytes), "\r\n", "\n")
	got := strings.ReplaceAll(actual, "\r\n", "\n")
	if want != got {
		t.Fatalf("golden mismatch for %s (run `go test ./internal/tui -update` to refresh):\n--- WANT ---\n%s\n--- GOT ---\n%s",
			name, want, got)
	}
}

func assertMaxWidth(t *testing.T, label, frame string, width int) {
	t.Helper()
	for _, line := range strings.Split(frame, "\n") {
		if w := lipgloss.Width(line); w > width+2 {
			t.Fatalf("%s line exceeded viewport width (%d > %d): %q", label, w, width, line)
		}
	}
}

func TestGoldenViewsAndCoordinateAlignment(t *testing.T) {
	sizes := []struct {
		label         string
		width, height int
	}{
		{"wide_112x40", 112, 40},
		{"compact_72x30", 72, 30},
		{"narrow_50x34", 50, 34},
	}

	for _, sz := range sizes {
		t.Run(sz.label, func(t *testing.T) {
			m, fixedNow := newDeterministicGoldenModel(t, sz.width, sz.height)

			// 1. Dashboard
			m.tab = tabDashboard
			dash1 := stripANSI(m.View().Content)
			dash2 := stripANSI(m.View().Content)
			if dash1 != dash2 {
				t.Fatalf("Dashboard render is not deterministic across repeated View() calls")
			}
			for _, token := range []string{"Alex", "2026/2027", "Mathematics", "Physics"} {
				if !strings.Contains(dash1, token) {
					t.Fatalf("Dashboard (%s) missing expected token %q", sz.label, token)
				}
			}
			assertMaxWidth(t, "Dashboard ("+sz.label+")", dash1, sz.width)
			assertGoldenOrUpdate(t, "dashboard_"+sz.label, dash1)

			// 2. Grades
			m.tab = tabGrades
			gradesFrame := stripANSI(m.View().Content)
			gradesLines := strings.Split(gradesFrame, "\n")
			firstRowY := m.tableFirstRowRowY()
			if firstRowY < 0 || firstRowY >= len(gradesLines) || !strings.Contains(gradesLines[firstRowY], "▸ ") {
				t.Fatalf("Grades (%s) tableFirstRowRowY=%d does not match selected row; line=%q",
					sz.label, firstRowY, safeLine(gradesLines, firstRowY))
			}
			assertMaxWidth(t, "Grades ("+sz.label+")", gradesFrame, sz.width)
			assertGoldenOrUpdate(t, "grades_"+sz.label, gradesFrame)

			// 3. Schedule
			m.tab = tabSchedule
			schedFrame := stripANSI(m.View().Content)
			schedLines := strings.Split(schedFrame, "\n")
			dayY := m.scheduleDayRowY()
			if dayY < 0 || dayY >= len(schedLines) || !strings.Contains(schedLines[dayY], "Mon") {
				t.Fatalf("Schedule (%s) scheduleDayRowY=%d does not contain weekday chips; line=%q",
					sz.label, dayY, safeLine(schedLines, dayY))
			}
			schedRowY := m.tableFirstRowRowY()
			if schedRowY < 0 || schedRowY >= len(schedLines) || !strings.Contains(schedLines[schedRowY], "▸ 1.") {
				t.Fatalf("Schedule (%s) tableFirstRowRowY=%d does not match first lesson row; line=%q",
					sz.label, schedRowY, safeLine(schedLines, schedRowY))
			}
			assertMaxWidth(t, "Schedule ("+sz.label+")", schedFrame, sz.width)
			assertGoldenOrUpdate(t, "schedule_"+sz.label, schedFrame)

			// 4. Focus (heatmap & recent sessions hit-testing alignment)
			m.tab = tabFocus
			focusFrame := stripANSI(m.View().Content)
			focusLines := strings.Split(focusFrame, "\n")
			gridX, gridY := m.focusHeatmapOrigin(fixedNow)
			if gridY < 0 || gridY >= len(focusLines) {
				t.Fatalf("Focus (%s) focusHeatmapOrigin gridY=%d out of range", sz.label, gridY)
			}
			monLine := focusLines[gridY]
			monRunes := []rune(monLine)
			if !strings.Contains(monLine, "Mon") || gridX < 0 || gridX >= len(monRunes) || monRunes[gridX] != '■' {
				t.Fatalf("Focus (%s) gridX=%d gridY=%d mismatch; line=%q", sz.label, gridX, gridY, monLine)
			}
			_, sessY := m.focusSessionsOrigin(fixedNow)
			if sessY < 0 || sessY >= len(focusLines) || !strings.Contains(focusLines[sessY], "▸ ") {
				t.Fatalf("Focus (%s) focusSessionsOrigin sessY=%d mismatch; line=%q", sz.label, sessY, safeLine(focusLines, sessY))
			}
			assertMaxWidth(t, "Focus ("+sz.label+")", focusFrame, sz.width)
			assertGoldenOrUpdate(t, "focus_"+sz.label, focusFrame)

			// 5. Tab bar
			tabY := m.tabBarRowY()
			if tabY < 0 || tabY >= len(focusLines) || !strings.Contains(focusLines[tabY], "1") {
				t.Fatalf("tabBarRowY=%d (%s) mismatch; line=%q", tabY, sz.label, safeLine(focusLines, tabY))
			}

			// 6. Calendar overlay
			m = pressKey(m, "K")
			calFrame := stripANSI(m.View().Content)
			calLines := strings.Split(calFrame, "\n")
			_, calGridY := m.activeOverlay.(*calendarOverlay).gridOrigin(m, fixedNow)
			if calGridY < 0 || calGridY >= len(calLines) || !strings.Contains(calLines[calGridY], "30") {
				t.Fatalf("Calendar (%s) calGridY=%d mismatch; line=%q", sz.label, calGridY, safeLine(calLines, calGridY))
			}
			assertMaxWidth(t, "Calendar ("+sz.label+")", calFrame, sz.width)
			assertGoldenOrUpdate(t, "calendar_"+sz.label, calFrame)
			m = pressKey(m, "esc")

			// 7. Attendance overlay
			m = pressKey(m, "A")
			attFrame := stripANSI(m.View().Content)
			attLines := strings.Split(attFrame, "\n")
			attRowY := m.activeOverlay.(*attendanceOverlay).firstRowY(m)
			if attRowY < 0 || attRowY >= len(attLines) || !strings.Contains(attLines[attRowY], "▸ ") {
				t.Fatalf("Attendance (%s) firstRowY=%d mismatch; line=%q", sz.label, attRowY, safeLine(attLines, attRowY))
			}
			assertGoldenOrUpdate(t, "attendance_"+sz.label, attFrame)
			m = pressKey(m, "esc")

			// 8. Years overlay
			m = pressKey(m, "Y")
			yrFrame := stripANSI(m.View().Content)
			yrLines := strings.Split(yrFrame, "\n")
			yrRowY := m.activeOverlay.(*yearsOverlay).firstRowY(m)
			if yrRowY < 0 || yrRowY >= len(yrLines) || !strings.Contains(yrLines[yrRowY], "▸ ") {
				t.Fatalf("Years (%s) firstRowY=%d mismatch; line=%q", sz.label, yrRowY, safeLine(yrLines, yrRowY))
			}
			assertMaxWidth(t, "Years ("+sz.label+")", yrFrame, sz.width)
			m = pressKey(m, "esc")

			// 9. Bells overlay
			m.tab = tabSchedule
			m = pressKey(m, "g")
			bellFrame := stripANSI(m.View().Content)
			bellLines := strings.Split(bellFrame, "\n")
			bellRowY := m.activeOverlay.(*bellsOverlay).firstRowY(m)
			if bellRowY < 0 || bellRowY >= len(bellLines) || !strings.Contains(bellLines[bellRowY], "▸ ") {
				t.Fatalf("Bells (%s) firstRowY=%d mismatch; line=%q", sz.label, bellRowY, safeLine(bellLines, bellRowY))
			}
			m = pressKey(m, "esc")

			// 10. Subtasks overlay
			m.tab = tabHomework
			m = pressKey(m, "s")
			subFrame := stripANSI(m.View().Content)
			subLines := strings.Split(subFrame, "\n")
			subRowY := m.activeOverlay.(*subtasksOverlay).firstRowY(m)
			if subRowY < 0 || subRowY >= len(subLines) || !strings.Contains(subLines[subRowY], "▸ ") {
				t.Fatalf("Subtasks (%s) firstRowY=%d mismatch; line=%q", sz.label, subRowY, safeLine(subLines, subRowY))
			}
			m = pressKey(m, "esc")

			// 11. Remarks overlay
			m = pressKey(m, "M")
			remFrame := stripANSI(m.View().Content)
			remLines := strings.Split(remFrame, "\n")
			remRowY := m.activeOverlay.(*remarksOverlay).firstRowY(m, m.diary.FilterRemarks(0, ""))
			if remRowY < 0 || remRowY >= len(remLines) || !strings.Contains(remLines[remRowY], "▸ ") {
				t.Fatalf("Remarks (%s) firstRowY=%d mismatch; line=%q", sz.label, remRowY, safeLine(remLines, remRowY))
			}
			m = pressKey(m, "esc")

			// 12. Palette overlay
			m = pressKey(m, ":")
			palFrame := stripANSI(m.View().Content)
			palLines := strings.Split(palFrame, "\n")
			palRowY := m.activeOverlay.(*paletteOverlay).listFirstRowY(m, fixedNow)
			if palRowY < 0 || palRowY >= len(palLines) || !strings.Contains(palLines[palRowY], "▸ ") {
				t.Fatalf("Palette (%s) listFirstRowY=%d mismatch; line=%q", sz.label, palRowY, safeLine(palLines, palRowY))
			}
			m = pressKey(m, "esc")

			// 13. Subject Card overlay
			m.tab = tabStats
			m = pressKey(m, "I")
			cardFrame := stripANSI(m.View().Content)
			if !strings.Contains(cardFrame, "SUBJECT CARD") {
				t.Fatalf("Subject Card (%s) missing title", sz.label)
			}
			assertMaxWidth(t, "SubjectCard ("+sz.label+")", cardFrame, sz.width)
			m = pressKey(m, "esc")

			// 14. Global GPA Planner overlay
			m = pressKey(m, "G")
			planFrame := stripANSI(m.View().Content)
			planLines := strings.Split(planFrame, "\n")
			planRowY := m.activeOverlay.(*gpaPlannerOverlay).firstRowY(m)
			if planRowY < 0 || planRowY >= len(planLines) || !strings.Contains(planLines[planRowY], "▸ ") {
				t.Fatalf("GPA Planner (%s) firstRowY=%d mismatch; line=%q", sz.label, planRowY, safeLine(planLines, planRowY))
			}
			assertMaxWidth(t, "GPAPlanner ("+sz.label+")", planFrame, sz.width)
			m = pressKey(m, "esc")

			// 15. Calculator
			m.tab = tabStats
			m = pressKey(m, "c")
			calcFrame := stripANSI(m.View().Content)
			if !strings.Contains(calcFrame, "WHAT-IF") {
				t.Fatalf("Calculator (%s) missing WHAT-IF mode badge", sz.label)
			}
			assertGoldenOrUpdate(t, "calculator_"+sz.label, calcFrame)
		})
	}
}

func TestGoldenLiveLessonNumberDisplay(t *testing.T) {
	// Monday 2026-12-21 at 08:50 -> Bell #1 (08:30-09:15) Mathematics is live, Bell #2 Physics Lab is next.
	mondayLive := time.Date(2026, 12, 21, 8, 50, 0, 0, time.Local)
	m, _ := newDeterministicGoldenModel(t, 112, 40)
	m.nowFn = func() time.Time { return mondayLive }
	m.cache.Invalidate()

	frame := stripANSI(m.View().Content)
	if !strings.Contains(frame, "#1 Mathematics") || !strings.Contains(frame, "Lesson 1: Mathematics until 09:15") || !strings.Contains(frame, "#2 Physics Lab") {
		t.Fatalf("expected live lesson numbers in header and dashboard:\n%s", frame)
	}
	assertMaxWidth(t, "Dashboard live lesson", frame, 112)
}

func TestGoldenScheduleConflictBanner(t *testing.T) {
	m, fixedNow := newDeterministicGoldenModel(t, 112, 40)
	m.diary.AddLesson(domain.LessonInput{Day: 0, StartTime: "09:25", Subject: "History", Room: "205", WeekParity: domain.WeekAll}, fixedNow)
	m.cache.Invalidate()

	m.tab = tabSchedule
	schedFrame := stripANSI(m.View().Content)
	if !strings.Contains(schedFrame, "schedule conflict") || !strings.Contains(schedFrame, "09:25") {
		t.Fatalf("expected schedule conflict banner on tabSchedule:\n%s", schedFrame)
	}

	m.tab = tabDashboard
	dashFrame := stripANSI(m.View().Content)
	if !strings.Contains(dashFrame, "Schedule conflicts") {
		t.Fatalf("expected Schedule conflicts section on Dashboard:\n%s", dashFrame)
	}
}

func safeLine(lines []string, idx int) string {
	if idx < 0 || idx >= len(lines) {
		return "<out of range>"
	}
	return lines[idx]
}
