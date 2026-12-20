package storage

import (
	"archive/zip"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

func TestSQLiteRoundTripIncrementalSaveDeleteAndReadOnlyWAL(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "diary.db")
	st, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}

	d, err := st.Load()
	if err != nil {
		_ = st.Close()
		t.Fatalf("Load initial demo diary: %v", err)
	}

	now := time.Now()
	curYear := d.ActiveYear()
	futureYear := domain.DefaultAcademicYear(now.AddDate(2, 0, 0))

	d.UpdateActiveYearConfig(func(yc *domain.YearConfig) {
		yc.PeriodMode = domain.PeriodModeTrimesters
		yc.ApplyGradingScale(domain.Scale10)
	}, now)
	d.Settings.LessonDurationMin = 50
	d.Settings.Notifications = false
	d.AddAcademicYear(futureYear, false, now)
	d.UpsertBellSlot(8, "15:10", "16:00", now)
	d.UpsertSubjectNote("Physics", "Prof. Cur", "Current year note", 9, now)

	hwID := d.AddHomework(domain.HomeworkInput{
		Subject: "Physics", Task: "Weekly problems", DueDate: "2026-12-22",
		Priority: true, Recurrence: domain.RecurrenceWeekly,
	}, now)
	d.AddSubtask(hwID, "Read chapter", now)
	s2, _ := d.AddSubtask(hwID, "Solve 1–5", now)
	d.ToggleSubtask(hwID, s2, now)

	addedGradeID := d.AddGrade(domain.GradeInput{
		Subject: "Physics", Value: 9, Weight: 2.0, Period: 2,
		Category: domain.GradeCatTest, Comment: "Unit test", Date: now,
	}, now)
	d.FreezePeriod(2, now)

	// Add a separate per-year note in futureYear and switch back.
	d.SetActiveYear(futureYear, now)
	d.UpsertSubjectNote("Physics", "Prof. Future", "Future year note", 8, now)
	d.SetActiveYear(curYear, now)

	if err := st.Save(d); err != nil {
		_ = st.Close()
		t.Fatalf("incremental Save (inserts/updates) failed: %v", err)
	}

	// Second incremental Save exercising DELETEs (remove grade & 8th bell slot).
	d.DeleteGradeByID(addedGradeID, now)
	d.DeleteBellSlot(8, now)
	if err := st.Save(d); err != nil {
		_ = st.Close()
		t.Fatalf("incremental Save (deletes) failed: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close DB: %v", err)
	}

	// Verify OpenReadOnly succeeds on a live WAL-mode database and reflects deletes + per-year notes.
	ro, err := OpenReadOnly(dbPath)
	if err != nil {
		t.Fatalf("OpenReadOnly on WAL-mode DB failed: %v", err)
	}
	defer ro.Close()

	loaded, err := ro.Load()
	if err != nil {
		t.Fatalf("reload diary read-only: %v", err)
	}
	yc := loaded.ActiveYearConfig()
	if yc.GradingScale != domain.Scale10 ||
		yc.PeriodMode != domain.PeriodModeTrimesters ||
		loaded.Settings.LessonDurationMin != 50 ||
		loaded.Settings.Notifications {
		t.Fatalf("settings/year-config round-trip mismatch: settings=%+v yc=%+v", loaded.Settings, yc)
	}
	if len(loaded.BellSchedule) != 7 {
		t.Fatalf("expected 7 bell slots after incremental delete, got %d", len(loaded.BellSchedule))
	}
	for _, g := range loaded.Grades {
		if g.ID == addedGradeID {
			t.Fatalf("deleted grade #%d reappeared after reload", addedGradeID)
		}
	}
	if note, ok := loaded.GetSubjectNote("Physics"); !ok || note.Teacher != "Prof. Cur" {
		t.Fatalf("current year note mismatch: ok=%v note=%+v", ok, note)
	}
	loaded.SetActiveYear(futureYear, now)
	if note, ok := loaded.GetSubjectNote("Physics"); !ok || note.Teacher != "Prof. Future" {
		t.Fatalf("future year note mismatch: ok=%v note=%+v", ok, note)
	}
	hw, ok := loaded.GetHomeworkByID(hwID)
	if !ok || hw.Recurrence != domain.RecurrenceWeekly || len(hw.Subtasks) != 2 || !hw.Subtasks[1].Done {
		t.Fatalf("homework subtasks/recurrence round-trip mismatch: %+v", hw)
	}
	if _, ok := loaded.GetPeriodSnapshotForYear(curYear, 2); !ok {
		t.Fatalf("period snapshot round-trip failed")
	}
	if len(loaded.Years) < 3 {
		t.Fatalf("expected >=3 academic years after reload, got %v", loaded.Years)
	}
	if err := ro.Save(loaded); err == nil {
		t.Fatalf("expected Save on read-only store to fail")
	}
}

func TestReadOnlyBackupValidationDoesNotMutateEmptyFile(t *testing.T) {
	dir := t.TempDir()
	emptyBackup := filepath.Join(dir, "empty.db")
	if err := os.WriteFile(emptyBackup, nil, 0644); err != nil {
		t.Fatalf("write empty backup: %v", err)
	}

	if err := ValidateBackup(emptyBackup); !errors.Is(err, ErrDatabaseCorrupted) {
		t.Fatalf("expected ErrDatabaseCorrupted for empty backup, got %v", err)
	}
	info, err := os.Stat(emptyBackup)
	if err != nil || info.Size() != 0 {
		t.Fatalf("ValidateBackup must not write into empty backup file: info=%+v err=%v", info, err)
	}

	if _, err := OpenReadOnly(filepath.Join(dir, "missing.db")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing file, got %v", err)
	}
}

func TestSQLiteCorruptedAndUnsupportedSchemaErrors(t *testing.T) {
	dir := t.TempDir()

	corruptPath := filepath.Join(dir, "corrupt.db")
	if err := os.WriteFile(corruptPath, []byte("not a valid sqlite database header!!!"), 0644); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}
	if _, err := OpenSQLite(corruptPath, "en"); !errors.Is(err, ErrDatabaseCorrupted) {
		t.Fatalf("expected ErrDatabaseCorrupted, got %v", err)
	}

	quarantined, err := QuarantineCorrupted(corruptPath)
	if err != nil || !FileExists(quarantined) || FileExists(corruptPath) {
		t.Fatalf("QuarantineCorrupted failed: path=%q err=%v", quarantined, err)
	}

	oldPath := filepath.Join(dir, "old_v5.db")
	rawDB, err := sql.Open("sqlite", oldPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	if _, err := rawDB.Exec(`CREATE TABLE dummy(id INT); PRAGMA user_version = 5;`); err != nil {
		t.Fatalf("stamp old schema: %v", err)
	}
	_ = rawDB.Close()

	if _, err := OpenSQLite(oldPath, "en"); !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("expected ErrUnsupportedSchema for user_version=5, got %v", err)
	}
}

func TestCSVPortalDetectionDeduplicationAndScales(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	d.AddGrade(domain.GradeInput{
		Subject: "Математика", Value: 5, Weight: 2.0, Period: 2,
		Category: domain.GradeCatTest, Comment: "Контрольная",
		Date: time.Date(2026, 12, 10, 0, 0, 0, 0, time.Local),
	}, now)

	meshCSV := filepath.Join(dir, "mesh.csv")
	content := "\xEF\xBB\xBFДата;Период;Предмет;Оценка;Вес;Форма контроля;Комментарий к оценке\n" +
		"10.12.2026;II четверть;Математика;5;2,0;Контрольная;Контрольная\n" +
		"11.12.2026;2;Физика;4;1,5;Самостоятельная;Механика\n" +
		"11.12.2026;2;Физика;4;1,5;Самостоятельная;Механика\n" +
		"12.12.2026;2;Физика;!;;;Забыл тетрадь\n"
	if err := os.WriteFile(meshCSV, []byte(content), 0644); err != nil {
		t.Fatalf("write mesh CSV: %v", err)
	}

	preview, err := PreviewImport(d, meshCSV)
	if err != nil {
		t.Fatalf("PreviewImport MESH CSV failed: %v", err)
	}
	if preview.PortalProfile != PortalMesh {
		t.Fatalf("expected PortalMesh, got %q", preview.PortalProfile)
	}
	if preview.DuplicateCount != 1 {
		t.Fatalf("expected 1 duplicate (count-based), got %d", preview.DuplicateCount)
	}
	if len(preview.EffectiveGrades()) != 2 || len(preview.EffectiveRemarks()) != 1 {
		t.Fatalf("expected 2 unique grades + 1 remark, got %d / %d",
			len(preview.EffectiveGrades()), len(preview.EffectiveRemarks()))
	}

	ycGPA := domain.DefaultYearConfig("2026/2027")
	ycGPA.ApplyGradingScale(domain.ScaleGPA4)
	dGPA := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), ycGPA, now)
	sheetsTSV := filepath.Join(dir, "sheets.csv")
	tsvContent := "Date\tPeriod\tCourse\tScore\tWeight\tNotes\n2026-12-15\t2\tCS\tA\t2\tFinal\n"
	if err := os.WriteFile(sheetsTSV, []byte(tsvContent), 0644); err != nil {
		t.Fatalf("write TSV: %v", err)
	}
	prevGPA, err := PreviewImport(dGPA, sheetsTSV)
	if err != nil {
		t.Fatalf("PreviewImport GPA4 TSV failed: %v", err)
	}
	if prevGPA.PortalProfile != PortalGoogleSheets || len(prevGPA.EffectiveGrades()) != 1 || prevGPA.EffectiveGrades()[0].Value != 4 {
		t.Fatalf("unexpected GPA4 TSV import result: portal=%q grades=%+v", prevGPA.PortalProfile, prevGPA.EffectiveGrades())
	}
}

func TestExportsHTMLSVGBellsICSAndZIPBundle(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	d := domain.NewDemoDiary("en", now)
	d.UpsertBellSlot(1, "08:30", "09:20", now)
	tr := i18n.Get("en")

	icsPath := filepath.Join(dir, "schedule.ics")
	if _, err := Export(d, ExportOptions{Filename: icsPath, Now: now}, tr); err != nil {
		t.Fatalf("export ICS failed: %v", err)
	}
	icsRaw, _ := os.ReadFile(icsPath)
	if !strings.Contains(string(icsRaw), "T092000") {
		t.Fatalf("expected ICS DTEND 09:20 from BellSchedule, got:\n%s", string(icsRaw))
	}

	htmlPath := filepath.Join(dir, "report.html")
	if _, err := Export(d, ExportOptions{Filename: htmlPath, Now: now}, tr); err != nil {
		t.Fatalf("export HTML failed: %v", err)
	}
	htmlRaw, _ := os.ReadFile(htmlPath)
	if !strings.Contains(string(htmlRaw), "<svg") || !strings.Contains(string(htmlRaw), d.ActiveYear()) {
		t.Fatalf("HTML report missing SVG or active academic year")
	}

	zipPath := filepath.Join(dir, "bundle.zip")
	if _, err := Export(d, ExportOptions{Filename: zipPath, Now: now}, tr); err != nil {
		t.Fatalf("export ZIP failed: %v", err)
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open ZIP: %v", err)
	}
	defer zr.Close()
	names := make(map[string]bool)
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, want := range []string{"diary.json", "report.md", "report.html", "grades.csv", "schedule.ics"} {
		if !names[want] {
			t.Fatalf("ZIP bundle missing %s", want)
		}
	}

	summary := FormatConsoleSummary(d, 0, now, false, tr)
	if !strings.Contains(summary, "Now in class:") || !strings.Contains(summary, "09:20") {
		t.Fatalf("expected live class status in CLI summary:\n%s", summary)
	}
}
