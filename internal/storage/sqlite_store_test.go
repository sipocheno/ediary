package storage

import (
	"archive/zip"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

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

	// Verify OpenReadOnly succeeds on a live WAL-mode database and reflects deletes + per-year notes + snapshot scale.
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
	snap, ok := loaded.GetPeriodSnapshotForYear(curYear, 2)
	if !ok || snap.GradingScale != domain.Scale10 || snap.Thresholds[2] != 8.50 {
		t.Fatalf("period snapshot scale/thresholds round-trip failed: ok=%v snap=%+v", ok, snap)
	}
	if len(loaded.Years) < 3 {
		t.Fatalf("expected >=3 academic years after reload, got %v", loaded.Years)
	}
	if err := ro.Save(loaded); err == nil {
		t.Fatalf("expected Save on read-only store to fail")
	}
	if _, err := ro.Backup(); err == nil {
		t.Fatalf("expected Backup on read-only store to fail")
	}
}

func TestSQLiteSpecialPathCharsBackupIsolationAndBusyClassification(t *testing.T) {
	dir := t.TempDir()
	dbName := "my #1 diary? %20 2026.db"
	if runtime.GOOS == "windows" {
		// '?' is illegal in Windows NTFS filenames; still test URI-sensitive '#', '%', and spaces on disk.
		dbName = "my #1 diary %20 2026.db"
	}
	specialPath := filepath.Join(dir, dbName)
	prefix := strings.TrimSuffix(dbName, ".db") + "_"

	st, err := OpenSQLite(specialPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite with special path failed: %v", err)
	}
	d, err := st.Load()
	if err != nil {
		_ = st.Close()
		t.Fatalf("Load special path failed: %v", err)
	}
	d.Owner = "SpecialPathUser"
	if err := st.Save(d); err != nil {
		_ = st.Close()
		t.Fatalf("Save special path failed: %v", err)
	}
	if _, err := st.Backup(); err != nil {
		_ = st.Close()
		t.Fatalf("Backup special path failed: %v", err)
	}
	_ = st.Close()

	// Create a second DB in the same directory and back it up; ListBackups must isolate prefixes.
	otherPath := filepath.Join(dir, "other.db")
	st2, err := OpenSQLite(otherPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite other DB failed: %v", err)
	}
	_, _ = st2.Load()
	if _, err := st2.Backup(); err != nil {
		_ = st2.Close()
		t.Fatalf("Backup other DB failed: %v", err)
	}
	_ = st2.Close()

	bks1, err := ListBackups(specialPath)
	if err != nil || len(bks1) != 1 || !strings.HasPrefix(bks1[0].Name, prefix) {
		t.Fatalf("ListBackups failed prefix isolation for specialPath: %+v err=%v", bks1, err)
	}
	bks2, err := ListBackups(otherPath)
	if err != nil || len(bks2) != 1 || !strings.HasPrefix(bks2[0].Name, "other_") {
		t.Fatalf("ListBackups failed prefix isolation for otherPath: %+v err=%v", bks2, err)
	}

	ro, err := OpenReadOnly(specialPath)
	if err != nil {
		t.Fatalf("OpenReadOnly on special path failed: %v", err)
	}
	loaded, err := ro.Load()
	_ = ro.Close()
	if err != nil || loaded.Owner != "SpecialPathUser" {
		t.Fatalf("read-only reload on special path failed: owner=%q err=%v", loaded.Owner, err)
	}

	// Verify URI percent-encoding for '#', '?', and '%' on all platforms (including Windows).
	uri := sqliteFileURI(filepath.Join(dir, "a#b?c%20.db"), nil)
	if !strings.Contains(uri, "%23") || !strings.Contains(uri, "%3F") || !strings.Contains(uri, "%2520") {
		t.Fatalf("sqliteFileURI failed to percent-encode special path chars: %q", uri)
	}

	// SQLITE_BUSY must NOT be classified as ErrDatabaseCorrupted.
	busyErr := classifySQLiteErr(errors.New("database is locked (5) (SQLITE_BUSY)"))
	if errors.Is(busyErr, ErrDatabaseCorrupted) {
		t.Fatalf("SQLITE_BUSY must never be misclassified as ErrDatabaseCorrupted: %v", busyErr)
	}
}

func TestJSONStoreRoundTripReadOnlyAndCorruptPayloads(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "diary.json")

	st := NewJSONStore(jsonPath, "en")
	d, err := st.Load()
	if err != nil {
		t.Fatalf("JSONStore initial Load failed: %v", err)
	}
	d.Owner = "JSONOwner"
	if err := st.Save(d); err != nil {
		t.Fatalf("JSONStore Save failed: %v", err)
	}
	if _, err := st.Backup(); err != nil {
		t.Fatalf("JSONStore Backup failed: %v", err)
	}

	ro, err := OpenReadOnly(jsonPath)
	if err != nil {
		t.Fatalf("OpenReadOnly JSON failed: %v", err)
	}
	loaded, err := ro.Load()
	if err != nil || loaded.Owner != "JSONOwner" {
		t.Fatalf("JSON read-only load failed: err=%v", err)
	}
	if err := ro.Save(loaded); err == nil {
		t.Fatalf("expected Save on read-only JSONStore to fail")
	}
	if _, err := ro.Backup(); err == nil {
		t.Fatalf("expected Backup on read-only JSONStore to fail")
	}

	// Malformed / null / empty wrapper payloads must return ErrDatabaseCorrupted.
	for name, raw := range map[string]string{
		"null_diary":  `{"diary": null}`,
		"empty_diary": `{"diary": {}}`,
		"empty_obj":   `{}`,
		"bad_syntax":  `{"owner":`,
	} {
		p := filepath.Join(dir, name+".json")
		if err := os.WriteFile(p, []byte(raw), 0644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		if _, err := ImportJSON(p); !errors.Is(err, ErrDatabaseCorrupted) {
			t.Fatalf("expected ErrDatabaseCorrupted for %s (%s), got %v", name, raw, err)
		}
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

func TestSQLiteCorruptedQuarantineCollisionAndUnsupportedSchemaErrors(t *testing.T) {
	dir := t.TempDir()

	corruptPath := filepath.Join(dir, "corrupt.db")
	journalPath := corruptPath + "-journal"
	if err := os.WriteFile(corruptPath, []byte("not a valid sqlite database header!!!"), 0644); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}
	_ = os.WriteFile(journalPath, []byte("stale"), 0644)
	if _, err := OpenSQLite(corruptPath, "en"); !errors.Is(err, ErrDatabaseCorrupted) {
		t.Fatalf("expected ErrDatabaseCorrupted, got %v", err)
	}

	q1, err := QuarantineCorrupted(corruptPath)
	if err != nil || !FileExists(q1) || FileExists(corruptPath) || FileExists(journalPath) {
		t.Fatalf("first QuarantineCorrupted failed: path=%q err=%v", q1, err)
	}
	// Second quarantine in the same second must not overwrite q1.
	_ = os.WriteFile(corruptPath, []byte("second corrupt"), 0644)
	q2, err := QuarantineCorrupted(corruptPath)
	if err != nil || q2 == q1 || !FileExists(q1) || !FileExists(q2) {
		t.Fatalf("second QuarantineCorrupted collided with first: q1=%q q2=%q err=%v", q1, q2, err)
	}

	oldPath := filepath.Join(dir, "old_v6.db")
	rawDB, err := sql.Open("sqlite", oldPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	if _, err := rawDB.Exec(`CREATE TABLE dummy(id INT); PRAGMA user_version = 6;`); err != nil {
		t.Fatalf("stamp old schema: %v", err)
	}
	_ = rawDB.Close()

	if _, err := OpenSQLite(oldPath, "en"); !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("expected ErrUnsupportedSchema for user_version=6, got %v", err)
	}
}

func TestCSVPortalDetectionDeduplicationDraftsAndFlexibleFormats(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	d.AddGrade(domain.GradeInput{
		Subject: "Математика", Value: 5, Weight: 2.0, Period: 2,
		Category: domain.GradeCatTest, Comment: "Контрольная",
		Date: time.Date(2026, 12, 10, 0, 0, 0, 0, time.Local),
	}, now)
	// Existing draft grade must NOT mask importing an official grade with the same date/subject/value.
	d.AddGrade(domain.GradeInput{
		Subject: "Физика", Value: 4, Weight: 1.5, Period: 2,
		Category: domain.GradeCatQuiz, Comment: "Механика", Draft: true,
		Date: time.Date(2026, 12, 11, 0, 0, 0, 0, time.Local),
	}, now)

	meshCSV := filepath.Join(dir, "mesh.csv")
	content := "\xEF\xBB\xBFДата;Период;Предмет;Оценка;Вес;Форма контроля;Комментарий к оценке\n" +
		"10.12.2026 14:30;II четверть;Математика;5;2,0;Контрольная;Контрольная\n" +
		"11.12.2026;2nd quarter;Физика;4;1,5;Самостоятельная;Механика\n" +
		"11.12.2026;2-е полугодие;Физика;4;1,5;Самостоятельная;Механика\n" +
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
		t.Fatalf("expected 1 duplicate (draft must not shadow official), got %d", preview.DuplicateCount)
	}
	if len(preview.EffectiveGrades()) != 2 || len(preview.EffectiveRemarks()) != 1 {
		t.Fatalf("expected 2 unique grades + 1 remark, got %d / %d",
			len(preview.EffectiveGrades()), len(preview.EffectiveRemarks()))
	}

	ycGPA := domain.DefaultYearConfig("2026/2027")
	ycGPA.ApplyGradingScale(domain.ScaleGPA4)
	dGPA := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), ycGPA, now)
	sheetsTSV := filepath.Join(dir, "sheets.csv")
	tsvContent := "Date\tPeriod\tCourse\tScore\tWeight\tNotes\n2026-12-15 09:00\t2nd\tCS\tA\t2\tFinal\n"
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

func TestExportsHTMLSVGMDDraftsICSFoldingRRULEAndZIPBundle(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	d := domain.NewDemoDiary("en", now)
	d.UpsertBellSlot(1, "08:30", "09:20", now)
	d.AddStudySession(domain.StudySessionInput{Subject: "", Minutes: 25, Notes: "General reading", CompletedAt: now}, now)
	d.AddGrade(domain.GradeInput{
		Subject: "Very Long Academic Subject Name Exceeding Twenty Characters",
		Value:   5, Weight: 1.0, Period: 2, Comment: "Long subject test", Date: now,
	}, now)
	d.AddHomework(domain.HomeworkInput{
		Subject:    "Mathematics",
		Task:       "Очень длинное описание домашнего задания по тригонометрии и алгебре для проверки корректного сворачивания строк RFC 5545",
		DueDate:    "2026-12-23",
		Recurrence: domain.RecurrenceBiweekly,
	}, now)
	tr := i18n.Get("en")

	// 1. ICS: bell end time, RRULE on recurring HW, and RFC 5545 <=75-octet UTF-8-safe folding.
	icsPath := filepath.Join(dir, "schedule.ics")
	if _, err := Export(d, ExportOptions{Filename: icsPath, Now: now}, tr); err != nil {
		t.Fatalf("export ICS failed: %v", err)
	}
	icsRaw, _ := os.ReadFile(icsPath)
	icsStr := string(icsRaw)
	if !strings.Contains(icsStr, "T092000") {
		t.Fatalf("expected ICS DTEND 09:20 from BellSchedule")
	}
	if !strings.Contains(icsStr, "RRULE:FREQ=WEEKLY;INTERVAL=2\r\n") {
		t.Fatalf("expected RRULE for recurring biweekly homework in ICS")
	}
	for _, line := range strings.Split(icsStr, "\r\n") {
		if len(line) > 75 {
			t.Fatalf("ICS line exceeded 75 octets (%d bytes): %q", len(line), line)
		}
		if !utf8.ValidString(line) {
			t.Fatalf("ICS line folding broke UTF-8 encoding: %q", line)
		}
	}

	// 2. Markdown: excludes drafts when IncludeDrafts=false and localizes general study session.
	mdPath := filepath.Join(dir, "report.md")
	if _, err := Export(d, ExportOptions{Filename: mdPath, IncludeDrafts: false, Now: now}, tr); err != nil {
		t.Fatalf("export MD failed: %v", err)
	}
	mdRaw, _ := os.ReadFile(mdPath)
	mdStr := string(mdRaw)
	if strings.Contains(mdStr, "Forecast exam") {
		t.Fatalf("Markdown grades table must exclude draft grades when IncludeDrafts=false")
	}
	if !strings.Contains(mdStr, tr.Focus.GeneralSubj) {
		t.Fatalf("Markdown focus summary must format empty-subject sessions as %q", tr.Focus.GeneralSubj)
	}

	// 3. HTML: SVG present, long subject truncated with title tooltip, attendance card includes late count.
	htmlPath := filepath.Join(dir, "report.html")
	if _, err := Export(d, ExportOptions{Filename: htmlPath, Now: now}, tr); err != nil {
		t.Fatalf("export HTML failed: %v", err)
	}
	htmlRaw, _ := os.ReadFile(htmlPath)
	htmlStr := string(htmlRaw)
	if !strings.Contains(htmlStr, "<svg") || !strings.Contains(htmlStr, d.ActiveYear()) {
		t.Fatalf("HTML report missing SVG or active academic year")
	}
	if !strings.Contains(htmlStr, "<title>Very Long Academic Subject Name Exceeding Twenty Characters</title>") {
		t.Fatalf("HTML SVG missing full subject tooltip")
	}
	if !strings.Contains(htmlStr, "L:1") {
		t.Fatalf("HTML attendance card should reflect late count (L:1)")
	}

	// 4. ZIP bundle contains all 5 files.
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
