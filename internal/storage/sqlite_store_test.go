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

func encodeCP1251ForTest(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r < 0x80 {
			out = append(out, byte(r))
			continue
		}
		matched := false
		for i, tr := range cp1251HighTable {
			if tr == r {
				out = append(out, byte(0x80+i))
				matched = true
				break
			}
		}
		if !matched {
			out = append(out, '?')
		}
	}
	return out
}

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
		yc.PeriodWeights = [4]float64{1.0, 1.5, 2.0, 1.0}
	}, now)
	d.Settings.LessonDurationMin = 50
	d.Settings.Notifications = false
	d.Settings.FocusDailyGoalMin = 90
	d.Settings.FocusWeeklyGoalMin = 420
	d.AddAcademicYear(futureYear, false, now)
	d.UpsertBellSlot(8, "15:10", "16:00", now)
	d.UpsertSubjectNote("Physics", "Prof. Cur", "Current year note", 9, 4.5, now)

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

	d.SetActiveYear(futureYear, now)
	d.UpsertSubjectNote("Physics", "Prof. Future", "Future year note", 8, 6.0, now)
	d.SetActiveYear(curYear, now)

	if err := st.Save(d); err != nil {
		_ = st.Close()
		t.Fatalf("incremental Save (inserts/updates) failed: %v", err)
	}

	d.DeleteGradeByID(addedGradeID, now)
	d.DeleteBellSlot(8, now)
	if err := st.Save(d); err != nil {
		_ = st.Close()
		t.Fatalf("incremental Save (deletes) failed: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close DB: %v", err)
	}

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
		yc.PeriodWeights != [4]float64{1.0, 1.5, 2.0, 1.0} ||
		loaded.Settings.LessonDurationMin != 50 ||
		loaded.Settings.FocusDailyGoalMin != 90 ||
		loaded.Settings.FocusWeeklyGoalMin != 420 ||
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
	if note, ok := loaded.GetSubjectNote("Physics"); !ok || note.Teacher != "Prof. Cur" || note.Credits != 4.5 {
		t.Fatalf("current year note/credits mismatch: ok=%v note=%+v", ok, note)
	}
	loaded.SetActiveYear(futureYear, now)
	if note, ok := loaded.GetSubjectNote("Physics"); !ok || note.Teacher != "Prof. Future" || note.Credits != 6.0 {
		t.Fatalf("future year note/credits mismatch: ok=%v note=%+v", ok, note)
	}
	hw, ok := loaded.GetHomeworkByID(hwID)
	if !ok || hw.Recurrence != domain.RecurrenceWeekly || len(hw.Subtasks) != 2 || !hw.Subtasks[1].Done {
		t.Fatalf("homework subtasks/recurrence round-trip mismatch: %+v", hw)
	}
	snap, ok := loaded.GetPeriodSnapshotForYear(curYear, 2)
	if !ok || snap.GradingScale != domain.Scale10 || snap.Thresholds[2] != 8.50 {
		t.Fatalf("period snapshot scale/thresholds round-trip failed: ok=%v snap=%+v", ok, snap)
	}
	if err := ro.Save(loaded); err == nil {
		t.Fatalf("expected Save on read-only store to fail")
	}
	if _, err := ro.Backup(); err == nil {
		t.Fatalf("expected Backup on read-only store to fail")
	}
}

func TestSQLiteControlledMigrationV7ToV8WithAutoBackup(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "legacy_v7.db")

	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open raw v7 sqlite: %v", err)
	}
	v7Schema := []string{
		`CREATE TABLE config (id INTEGER PRIMARY KEY CHECK (id = 1), owner TEXT NOT NULL, settings_json TEXT NOT NULL, updated_at TEXT NOT NULL);`,
		`CREATE TABLE academic_years (year TEXT PRIMARY KEY, grading_scale TEXT NOT NULL DEFAULT '5', period_mode TEXT NOT NULL DEFAULT 'quarters', threshold_1 REAL NOT NULL DEFAULT 2.50, threshold_2 REAL NOT NULL DEFAULT 3.50, threshold_3 REAL NOT NULL DEFAULT 4.50);`,
		`CREATE TABLE grades (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, subject TEXT NOT NULL, value INTEGER NOT NULL, weight REAL NOT NULL DEFAULT 1.0, period INTEGER NOT NULL, category TEXT NOT NULL DEFAULT '', comment TEXT NOT NULL DEFAULT '', draft INTEGER NOT NULL DEFAULT 0, date TEXT NOT NULL);`,
		`CREATE TABLE remarks (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, subject TEXT NOT NULL, period INTEGER NOT NULL, text TEXT NOT NULL DEFAULT '', resolved INTEGER NOT NULL DEFAULT 0, date TEXT NOT NULL);`,
		`CREATE TABLE attendance (id INTEGER PRIMARY KEY, academic_year TEXT NOT NULL, subject TEXT NOT NULL, period INTEGER NOT NULL, kind TEXT NOT NULL DEFAULT 'absent', lessons INTEGER NOT NULL DEFAULT 1, reason TEXT NOT NULL DEFAULT '', date TEXT NOT NULL);`,
		`CREATE TABLE homeworks (id INTEGER PRIMARY KEY, subject TEXT NOT NULL, task TEXT NOT NULL, due_date TEXT NOT NULL, priority INTEGER NOT NULL DEFAULT 0, done INTEGER NOT NULL DEFAULT 0, recurrence TEXT NOT NULL DEFAULT '', subtasks TEXT NOT NULL DEFAULT '[]', created TEXT NOT NULL);`,
		`CREATE TABLE schedule (id INTEGER PRIMARY KEY, day INTEGER NOT NULL, start_time TEXT NOT NULL, subject TEXT NOT NULL, room TEXT NOT NULL DEFAULT '', week_parity INTEGER NOT NULL DEFAULT 0);`,
		`CREATE TABLE bell_schedule (lesson_number INTEGER PRIMARY KEY, start_time TEXT NOT NULL, end_time TEXT NOT NULL);`,
		`CREATE TABLE exams (id INTEGER PRIMARY KEY, subject TEXT NOT NULL, title TEXT NOT NULL, kind TEXT NOT NULL DEFAULT 'Test', date TEXT NOT NULL, room TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '', prepared INTEGER NOT NULL DEFAULT 0, created TEXT NOT NULL);`,
		`CREATE TABLE subject_notes (academic_year TEXT NOT NULL, subject TEXT NOT NULL, teacher TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '', target_grade INTEGER NOT NULL DEFAULT 0, updated_at TEXT NOT NULL, PRIMARY KEY (academic_year, subject));`,
		`CREATE TABLE study_sessions (id INTEGER PRIMARY KEY, subject TEXT NOT NULL, minutes INTEGER NOT NULL, notes TEXT NOT NULL DEFAULT '', target_kind TEXT NOT NULL DEFAULT '', target_id INTEGER NOT NULL DEFAULT 0, target_title TEXT NOT NULL DEFAULT '', completed_at TEXT NOT NULL);`,
		`CREATE TABLE period_snapshots (academic_year TEXT NOT NULL, period INTEGER NOT NULL, grading_scale TEXT NOT NULL DEFAULT '5', threshold_1 REAL NOT NULL DEFAULT 2.50, threshold_2 REAL NOT NULL DEFAULT 3.50, threshold_3 REAL NOT NULL DEFAULT 4.50, frozen_at TEXT NOT NULL, overall_avg REAL NOT NULL DEFAULT 0, subjects TEXT NOT NULL DEFAULT '[]', PRIMARY KEY (academic_year, period));`,
		`INSERT INTO config(id, owner, settings_json, updated_at) VALUES(1, 'MigratedStudent', '{"language":"en","theme":"dark","active_year":"2026/2027","primary_year":"2026/2027"}', '2026-12-19T10:00:00Z');`,
		`INSERT INTO academic_years(year, grading_scale, period_mode, threshold_1, threshold_2, threshold_3) VALUES('2026/2027', '5', 'quarters', 2.5, 3.5, 4.5);`,
		`INSERT INTO grades(id, academic_year, subject, value, weight, period, category, comment, draft, date) VALUES(1, '2026/2027', 'Mathematics', 5, 2.0, 2, 'test', 'V7 grade', 0, '2026-12-19T10:00:00Z');`,
		`INSERT INTO subject_notes(academic_year, subject, teacher, notes, target_grade, updated_at) VALUES('2026/2027', 'Mathematics', 'Dr. V7', 'Old note', 5, '2026-12-19T10:00:00Z');`,
		`PRAGMA user_version = 7;`,
	}
	for _, q := range v7Schema {
		if _, err := rawDB.Exec(q); err != nil {
			_ = rawDB.Close()
			t.Fatalf("seed v7 db failed on %q: %v", q, err)
		}
	}
	_ = rawDB.Close()

	st, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite failed to migrate v7->v8: %v", err)
	}
	defer st.Close()

	ver, err := st.schemaVersion()
	if err != nil || ver != domain.CurrentSchemaVersion {
		t.Fatalf("expected migrated user_version=%d, got %d err=%v", domain.CurrentSchemaVersion, ver, err)
	}

	bks, err := ListBackups(dbPath)
	if err != nil || len(bks) != 1 {
		t.Fatalf("expected 1 automatic pre-migration backup, got %d err=%v", len(bks), err)
	}

	loaded, err := st.Load()
	if err != nil {
		t.Fatalf("Load migrated DB failed: %v", err)
	}
	if loaded.Owner != "MigratedStudent" || len(loaded.Grades) != 1 || loaded.Grades[0].Comment != "V7 grade" {
		t.Fatalf("migrated data mismatch: owner=%q grades=%+v", loaded.Owner, loaded.Grades)
	}
	if loaded.ActiveYearConfig().PeriodWeights != [4]float64{1, 1, 1, 1} {
		t.Fatalf("expected default period weights after v7->v8 migration, got %v", loaded.ActiveYearConfig().PeriodWeights)
	}
	loaded.UpsertSubjectNote("Mathematics", "Dr. V7", "Updated note", 5, 5.0, time.Now())
	if err := st.Save(loaded); err != nil {
		t.Fatalf("Save after migration failed: %v", err)
	}
}

func TestSQLiteSpecialPathCharsBackupIsolationAndBusyClassification(t *testing.T) {
	dir := t.TempDir()
	dbName := "my #1 diary? %20 2026.db"
	if runtime.GOOS == "windows" {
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

	uri := sqliteFileURI(filepath.Join(dir, "a#b?c%20.db"), nil)
	if !strings.Contains(uri, "%23") || !strings.Contains(uri, "%3F") || !strings.Contains(uri, "%2520") {
		t.Fatalf("sqliteFileURI failed to percent-encode special path chars: %q", uri)
	}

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

func TestCSVPortalDetectionCP1251DeduplicationAndFlexibleFormats(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	d.AddGrade(domain.GradeInput{
		Subject: "Математика", Value: 5, Weight: 2.0, Period: 2,
		Category: domain.GradeCatTest, Comment: "Контрольная",
		Date: time.Date(2026, 12, 10, 0, 0, 0, 0, time.Local),
	}, now)
	d.AddGrade(domain.GradeInput{
		Subject: "Физика", Value: 4, Weight: 1.5, Period: 2,
		Category: domain.GradeCatQuiz, Comment: "Механика", Draft: true,
		Date: time.Date(2026, 12, 11, 0, 0, 0, 0, time.Local),
	}, now)

	// 1. UTF-8 MESH CSV
	meshCSV := filepath.Join(dir, "mesh.csv")
	content := "\xEF\xBB\xBFДата;Период;Предмет;Оценка;Вес;Форма контроля;Комментарий к оценке\n" +
		"10.12.2026 14:30;II четверть;Математика;5;2,0;Контрольная;Контрольная\n" +
		"11.12.2026;2nd quarter;Физика;4;1,5;Самостоятельная;Механика\n" +
		"11.12.2026;2-е полугодие;Физика;4;1,5;Самостоятельная;Механика\n" +
		"12.12.2026;2;Физика;!;;;Забыл тетрадь\n"
	if err := os.WriteFile(meshCSV, []byte(content), 0644); err != nil {
		t.Fatalf("write mesh CSV: %v", err)
	}

	preview, err := PreviewImport(d, meshCSV, nil)
	if err != nil {
		t.Fatalf("PreviewImport MESH CSV failed: %v", err)
	}
	if preview.PortalProfile != PortalMesh || preview.Encoding != EncodingUTF8 {
		t.Fatalf("expected PortalMesh/UTF-8, got %q / %q", preview.PortalProfile, preview.Encoding)
	}
	if preview.DuplicateCount != 1 {
		t.Fatalf("expected 1 duplicate (draft must not shadow official), got %d", preview.DuplicateCount)
	}
	if len(preview.EffectiveGrades()) != 2 || len(preview.EffectiveRemarks()) != 1 {
		t.Fatalf("expected 2 unique grades + 1 remark, got %d / %d",
			len(preview.EffectiveGrades()), len(preview.EffectiveRemarks()))
	}

	// 2. Windows-1251 (CP1251) Dnevnik.ru CSV
	cp1251CSV := filepath.Join(dir, "dnevnik_cp1251.csv")
	cp1251Text := "Дата;Период;Предмет;Отметка;Вес оценки;Вид работы;Комментарий\n" +
		"15.12.2026;2;Русский язык;5;2,0;Контрольная;Диктант №4 — отлично\n" +
		"16.12.2026;2;Физика;4;;Домашняя;Параграф Ёжик\n"
	if err := os.WriteFile(cp1251CSV, encodeCP1251ForTest(cp1251Text), 0644); err != nil {
		t.Fatalf("write cp1251 CSV: %v", err)
	}

	cpPrev, err := PreviewImport(d, cp1251CSV, nil)
	if err != nil {
		t.Fatalf("PreviewImport CP1251 CSV failed: %v", err)
	}
	if cpPrev.Encoding != EncodingCP1251 || cpPrev.PortalProfile != PortalDnevnikRu {
		t.Fatalf("expected Windows-1251 / Dnevnik.ru, got %q / %q", cpPrev.Encoding, cpPrev.PortalProfile)
	}
	if len(cpPrev.EffectiveGrades()) != 2 || cpPrev.EffectiveGrades()[0].Subject != "Русский язык" ||
		cpPrev.EffectiveGrades()[1].Comment != "Параграф Ёжик" || cpPrev.EffectiveGrades()[1].Weight != 0.5 {
		t.Fatalf("unexpected CP1251 decoded grades: %+v", cpPrev.EffectiveGrades())
	}

	// 3. GPA4 Google Sheets TSV
	ycGPA := domain.DefaultYearConfig("2026/2027")
	ycGPA.ApplyGradingScale(domain.ScaleGPA4)
	dGPA := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), ycGPA, now)
	sheetsTSV := filepath.Join(dir, "sheets.csv")
	tsvContent := "Date\tPeriod\tCourse\tScore\tWeight\tNotes\n2026-12-15 09:00\t2nd\tCS\tA\t2\tFinal\n"
	if err := os.WriteFile(sheetsTSV, []byte(tsvContent), 0644); err != nil {
		t.Fatalf("write TSV: %v", err)
	}
	prevGPA, err := PreviewImport(dGPA, sheetsTSV, nil)
	if err != nil {
		t.Fatalf("PreviewImport GPA4 TSV failed: %v", err)
	}
	if prevGPA.PortalProfile != PortalGoogleSheets || len(prevGPA.EffectiveGrades()) != 1 || prevGPA.EffectiveGrades()[0].Value != 4 {
		t.Fatalf("unexpected GPA4 TSV import result: portal=%q grades=%+v", prevGPA.PortalProfile, prevGPA.EffectiveGrades())
	}
}

func TestExportsHTMLMDCSVDraftsHWSubtasksICSFoldingAndZIPBundle(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	d := domain.NewDemoDiary("en", now)
	d.UpsertBellSlot(1, "08:30", "09:20", now)
	d.UpsertSubjectNote("Mathematics", "Dr. Smith", "Core math", 5, 6.0, now)
	d.AddStudySession(domain.StudySessionInput{Subject: "", Minutes: 25, Notes: "General reading", CompletedAt: now}, now)
	d.AddGrade(domain.GradeInput{
		Subject: "Very Long Academic Subject Name Exceeding Twenty Characters",
		Value:   5, Weight: 1.0, Period: 2, Comment: "Long subject test", Date: now,
	}, now)
	hwID := d.AddHomework(domain.HomeworkInput{
		Subject:    "Mathematics",
		Task:       "Очень длинное описание домашнего задания по тригонометрии и алгебре для проверки корректного сворачивания строк RFC 5545",
		DueDate:    "2026-12-23",
		Recurrence: domain.RecurrenceBiweekly,
	}, now)
	s1, _ := d.AddSubtask(hwID, "Шаг 1: решить задачи 1–3", now)
	d.AddSubtask(hwID, "Шаг 2: проверить ответы и оформить решение", now)
	d.ToggleSubtask(hwID, s1, now)

	tr := i18n.Get("en")

	// 1. CSV honors IncludeDrafts flag.
	csvOfficial := filepath.Join(dir, "official.csv")
	if _, err := Export(d, ExportOptions{Filename: csvOfficial, IncludeDrafts: false, Now: now}, tr); err != nil {
		t.Fatalf("export official CSV failed: %v", err)
	}
	rawOff, _ := os.ReadFile(csvOfficial)
	if strings.Contains(string(rawOff), "Forecast exam") {
		t.Fatalf("CSV export with IncludeDrafts=false must exclude draft grades")
	}

	csvWithDrafts := filepath.Join(dir, "drafts.csv")
	if _, err := Export(d, ExportOptions{Filename: csvWithDrafts, IncludeDrafts: true, Now: now}, tr); err != nil {
		t.Fatalf("export drafts CSV failed: %v", err)
	}
	rawDraft, _ := os.ReadFile(csvWithDrafts)
	if !strings.Contains(string(rawDraft), "Forecast exam") {
		t.Fatalf("CSV export with IncludeDrafts=true must include draft grades")
	}

	// 2. ICS: bell end time, RRULE, subtasks in DESCRIPTION, and RFC 5545 <=75-octet UTF-8-safe folding.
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
	unfoldedICS := strings.ReplaceAll(icsStr, "\r\n ", "")
	if !strings.Contains(unfoldedICS, "DESCRIPTION:[x] Шаг 1") {
		t.Fatalf("expected subtasks checklist in ICS DESCRIPTION")
	}
	for _, line := range strings.Split(icsStr, "\r\n") {
		if len(line) > 75 {
			t.Fatalf("ICS line exceeded 75 octets (%d bytes): %q", len(line), line)
		}
		if !utf8.ValidString(line) {
			t.Fatalf("ICS line folding broke UTF-8 encoding: %q", line)
		}
	}

	// 3. Markdown: Active Homework + subtasks, Credit GPA, excludes drafts when IncludeDrafts=false.
	mdPath := filepath.Join(dir, "report.md")
	if _, err := Export(d, ExportOptions{Filename: mdPath, IncludeDrafts: false, Now: now}, tr); err != nil {
		t.Fatalf("export MD failed: %v", err)
	}
	mdRaw, _ := os.ReadFile(mdPath)
	mdStr := string(mdRaw)
	if strings.Contains(mdStr, "Forecast exam") {
		t.Fatalf("Markdown grades table must exclude draft grades when IncludeDrafts=false")
	}
	if !strings.Contains(mdStr, "## Active Homework") || !strings.Contains(mdStr, "[1/2]") || !strings.Contains(mdStr, "Credit-weighted GPA") {
		t.Fatalf("Markdown report missing Active Homework subtasks or Credit GPA")
	}

	// 4. HTML: SVG present, Active Homework subtasks table, Credit GPA card.
	htmlPath := filepath.Join(dir, "report.html")
	if _, err := Export(d, ExportOptions{Filename: htmlPath, Now: now}, tr); err != nil {
		t.Fatalf("export HTML failed: %v", err)
	}
	htmlRaw, _ := os.ReadFile(htmlPath)
	htmlStr := string(htmlRaw)
	if !strings.Contains(htmlStr, "<svg") || !strings.Contains(htmlStr, "Active Homework") || !strings.Contains(htmlStr, "Credit-weighted GPA") {
		t.Fatalf("HTML report missing SVG, Active Homework, or Credit GPA")
	}
	if !strings.Contains(htmlStr, "<title>Very Long Academic Subject Name Exceeding Twenty Characters</title>") {
		t.Fatalf("HTML SVG missing full subject tooltip")
	}

	// 5. ZIP bundle contains all 5 files.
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

	summary := FormatConsoleSummary(d, 0, now, false, 3, tr)
	if !strings.Contains(summary, "Now in class:") || !strings.Contains(summary, "Credit GPA:") {
		t.Fatalf("expected live class status and Credit GPA in CLI summary:\n%s", summary)
	}
}
