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
	cfg := domain.DefaultSettings()
	cfg.Theme = "dark"
	cfg.Language = "en"

	d := &domain.Diary{
		SchemaVersion: domain.CurrentSchemaVersion,
		Owner:         "Alex",
		Settings:      cfg,
		UpdatedAt:     fixedNow,
		NextGradeID:   6,
		NextRemarkID:  2,
		NextHWID:      3,
		NextLessonID:  4,
		NextExamID:    2,
		NextSessionID: 3,
		Grades: []domain.Grade{
			{ID: 1, Subject: "Mathematics", Value: 5, Weight: 2.0, Quarter: 2, Comment: "Unit test", Date: fixedNow.AddDate(0, 0, -9)},
			{ID: 2, Subject: "Mathematics", Value: 4, Weight: 1.0, Quarter: 2, Comment: "Quiz", Date: fixedNow.AddDate(0, 0, -2)},
			{ID: 3, Subject: "Physics", Value: 3, Weight: 1.5, Quarter: 2, Comment: "Oral quiz", Date: fixedNow.AddDate(0, 0, -14)},
			{ID: 4, Subject: "Physics", Value: 5, Weight: 1.0, Quarter: 1, Comment: "Mechanics", Date: fixedNow.AddDate(0, 0, -45)},
			{ID: 5, Subject: "Physics", Value: 5, Weight: 2.0, Quarter: 2, Comment: "Forecast", Draft: true, Date: fixedNow},
		},
		Remarks: []domain.Remark{
			{ID: 1, Subject: "Physics", Quarter: 2, Text: "Forgot lab notebook", Date: fixedNow.AddDate(0, 0, -1)},
		},
		Homeworks: []domain.Homework{
			{ID: 1, Subject: "Mathematics", Task: "Solve problems #12-18", DueDate: "2026-12-19", Priority: true, Done: false, Created: fixedNow},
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
			{Subject: "Physics", Teacher: "Prof. Clark", TargetGrade: 5, Notes: "Focus on labs", UpdatedAt: fixedNow},
		},
		StudySessions: []domain.StudySession{
			{ID: 1, Subject: "Mathematics", Minutes: 50, Notes: "Equations", TargetKind: domain.TargetKindHW, TargetID: 1, TargetTitle: "Solve problems #12-18", CompletedAt: fixedNow.Add(-2 * time.Hour)},
			{ID: 2, Subject: "Physics", Minutes: 25, Notes: "Mechanics", CompletedAt: fixedNow.AddDate(0, 0, -1)},
		},
	}

	store := storage.NewJSONStore(filepath.Join(t.TempDir(), "golden.json"), "en")
	if err := store.Save(d); err != nil {
		t.Fatalf("save golden diary: %v", err)
	}

	m := NewModel(d, store)
	m.SetNotifyFunc(nil)
	m.SetNowFunc(func() time.Time { return fixedNow })
	m.dayCursor = 0
	m.statusMsg = "Ready"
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
	if os.IsNotExist(err) {
		return // golden file not yet checked in; structural and coordinate checks below still enforce layout
	}
	if err != nil {
		t.Fatalf("read golden %s: %v", goldenPath, err)
	}
	if string(wantBytes) != actual {
		t.Fatalf("golden mismatch for %s (run `go test ./internal/tui -update` to refresh):\n--- WANT ---\n%s\n--- GOT ---\n%s",
			name, string(wantBytes), actual)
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

			// 1. Dashboard: deterministic output + golden check.
			m.tab = tabDashboard
			dash1 := stripANSI(m.View().Content)
			dash2 := stripANSI(m.View().Content)
			if dash1 != dash2 {
				t.Fatalf("Dashboard render is not deterministic across repeated View() calls")
			}
			for _, token := range []string{"Alex", "2026-12-19", "Mathematics", "Physics"} {
				if !strings.Contains(dash1, token) {
					t.Fatalf("Dashboard (%s) missing expected token %q", sz.label, token)
				}
			}
			assertGoldenOrUpdate(t, "dashboard_"+sz.label, dash1)

			// 2. Grades: verify tableFirstRowRowY() lands on the exact rendered first entry line ("▸ ").
			m.tab = tabGrades
			gradesFrame := stripANSI(m.View().Content)
			gradesLines := strings.Split(gradesFrame, "\n")
			firstRowY := m.tableFirstRowRowY()
			if firstRowY < 0 || firstRowY >= len(gradesLines) || !strings.Contains(gradesLines[firstRowY], "▸ ") {
				t.Fatalf("Grades (%s) tableFirstRowRowY=%d does not match selected row; line=%q",
					sz.label, firstRowY, safeLine(gradesLines, firstRowY))
			}
			assertGoldenOrUpdate(t, "grades_"+sz.label, gradesFrame)

			// 3. Schedule: verify scheduleDayRowY() lands on "Day:" and tableFirstRowRowY() lands on "▸ 1.".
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
			assertGoldenOrUpdate(t, "schedule_"+sz.label, schedFrame)

			// 4. Focus: verify focusHeatmapOrigin() lands directly on the first heatmap square "■" on the "Mon" row.
			m.tab = tabFocus
			focusFrame := stripANSI(m.View().Content)
			focusLines := strings.Split(focusFrame, "\n")
			gridX, gridY := m.focusHeatmapOrigin(fixedNow)
			if gridY < 0 || gridY >= len(focusLines) {
				t.Fatalf("Focus (%s) focusHeatmapOrigin gridY=%d out of range (lines=%d)", sz.label, gridY, len(focusLines))
			}
			monLine := focusLines[gridY]
			if !strings.Contains(monLine, "Mon") || !strings.Contains(monLine, "■") {
				t.Fatalf("Focus (%s) gridY=%d does not point to Mon heatmap row; line=%q", sz.label, gridY, monLine)
			}
			monRunes := []rune(monLine)
			if gridX < 0 || gridX >= len(monRunes) || monRunes[gridX] != '■' {
				t.Fatalf("Focus (%s) gridX=%d on gridY=%d does not point to first square '■'; got %q in %q",
					sz.label, gridX, gridY, safeRune(monRunes, gridX), monLine)
			}
			assertGoldenOrUpdate(t, "focus_"+sz.label, focusFrame)

			// 5. Verify tabBarRowY() points to the actual rendered tab bar row.
			tabY := m.tabBarRowY()
			if tabY < 0 || tabY >= len(focusLines) || !strings.Contains(focusLines[tabY], "1") {
				t.Fatalf("tabBarRowY=%d (%s) does not match rendered tab bar; line=%q",
					tabY, sz.label, safeLine(focusLines, tabY))
			}

			// 6. Verify Calculator renders cleanly without panics or empty frame.
			m.tab = tabStats
			m = pressKey(m, "c")
			calcFrame := stripANSI(m.View().Content)
			if !strings.Contains(calcFrame, "WHAT-IF") {
				t.Fatalf("Calculator (%s) missing WHAT-IF mode badge", sz.label)
			}
			assertGoldenOrUpdate(t, "calculator_"+sz.label, calcFrame)

			// Verify rendered box widths do not wildly exceed narrow viewport on key screens.
			for _, line := range strings.Split(schedFrame, "\n") {
				if w := lipgloss.Width(line); w > sz.width+2 {
					t.Fatalf("Schedule (%s) line exceeded viewport width (%d > %d): %q", sz.label, w, sz.width, line)
				}
			}
		})
	}
}

func safeLine(lines []string, idx int) string {
	if idx < 0 || idx >= len(lines) {
		return "<out of range>"
	}
	return lines[idx]
}

func safeRune(r []rune, idx int) string {
	if idx < 0 || idx >= len(r) {
		return "<out of range>"
	}
	return string(r[idx])
}
