package storage

import (
	"archive/zip"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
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

func TestSQLiteDataVersionAndConcurrentTwoStores(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "concurrent.db")
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)

	storeA, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite storeA: %v", err)
	}
	defer storeA.Close()

	dInit := domain.NewEmptyDiary("SyncOwner", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	if err := storeA.Save(dInit); err != nil {
		t.Fatalf("storeA initial save: %v", err)
	}

	storeB, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite storeB: %v", err)
	}
	defer storeB.Close()

	dvA1, err := storeA.DataVersion()
	if err != nil {
		t.Fatalf("storeA DataVersion before external write: %v", err)
	}

	// Store B simulates the Telegram bot writing a new grade.
	dB, err := storeB.Load()
	if err != nil {
		t.Fatalf("storeB Load: %v", err)
	}
	dB.AddGrade(domain.GradeInput{Subject: "Chemistry", Value: 5, Weight: 2, Period: 2, Comment: "From Bot", Date: now}, now)
	if err := storeB.Save(dB); err != nil {
		t.Fatalf("storeB Save: %v", err)
	}

	// Store A (simulating open TUI) must observe a changed PRAGMA data_version.
	dvA2, err := storeA.DataVersion()
	if err != nil {
		t.Fatalf("storeA DataVersion after external write: %v", err)
	}
	if dvA2 == dvA1 {
		t.Fatalf("expected storeA DataVersion to advance after storeB write (stayed %d)", dvA2)
	}

	// Reload in store A, add another grade, and save back — neither grade may be lost.
	dA, dvReloaded, err := storeA.Reload()
	if err != nil {
		t.Fatalf("storeA Reload: %v", err)
	}
	if dvReloaded != dvA2 || len(dA.Grades) != 1 || dA.Grades[0].Subject != "Chemistry" {
		t.Fatalf("unexpected storeA reload state: dv=%d grades=%+v", dvReloaded, dA.Grades)
	}

	dA.AddGrade(domain.GradeInput{Subject: "Biology", Value: 4, Weight: 1, Period: 2, Comment: "From TUI", Date: now}, now)
	if err := storeA.Save(dA); err != nil {
		t.Fatalf("storeA Save: %v", err)
	}

	dBCheck, _, err := storeB.Reload()
	if err != nil {
		t.Fatalf("storeB Reload check: %v", err)
	}
	if len(dBCheck.Grades) != 2 {
		t.Fatalf("expected 2 grades after alternating writes, got %d: %+v", len(dBCheck.Grades), dBCheck.Grades)
	}

	// Concurrent stress across both stores under -race to verify BEGIN IMMEDIATE + busy retry.
	var wg sync.WaitGroup
	errCh := make(chan error, 16)
	runWorker := func(st *SQLiteStore, label string) {
		defer wg.Done()
		for i := range 6 {
			d, _, err := st.Reload()
			if err != nil {
				errCh <- fmt.Errorf("%s reload #%d: %w", label, i, err)
				return
			}
			d.AddStudySession(domain.StudySessionInput{
				Subject:     label,
				Minutes:     15 + i,
				Notes:       fmt.Sprintf("%s-%d", label, i),
				CompletedAt: now,
			}, now)
			if err := st.Save(d); err != nil {
				errCh <- fmt.Errorf("%s save #%d: %w", label, i, err)
				return
			}
		}
	}
	wg.Add(2)
	go runWorker(storeA, "TUI")
	go runWorker(storeB, "Bot")
	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Fatalf("concurrent store error: %v", err)
	}
	if err := storeA.quickCheck(); err != nil {
		t.Fatalf("integrity check failed after concurrent writes: %v", err)
	}
}

func TestSQLiteBotUsersAndStateRoundTrip(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "bot_state.db")
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)

	st, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()

	ver, err := st.schemaVersion()
	if err != nil || ver != domain.CurrentSchemaVersion {
		t.Fatalf("expected PRAGMA user_version == %d, got %d (err=%v)", domain.CurrentSchemaVersion, ver, err)
	}

	d, err := st.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// Bot users CRUD.
	if err := st.UpsertBotUser(BotUser{
		UserID:    1001,
		ChatID:    1001,
		Username:  "alex",
		FirstName: "Alex",
		PairedAt:  now,
	}); err != nil {
		t.Fatalf("UpsertBotUser #1: %v", err)
	}
	if err := st.UpsertBotUser(BotUser{
		UserID:    2002,
		ChatID:    2002,
		Username:  "second",
		FirstName: "Second",
		PairedAt:  now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("UpsertBotUser #2: %v", err)
	}
	// Update existing user.
	if err := st.UpsertBotUser(BotUser{
		UserID:    1001,
		ChatID:    1001,
		Username:  "alex_updated",
		FirstName: "Alex",
		PairedAt:  now,
	}); err != nil {
		t.Fatalf("UpsertBotUser update: %v", err)
	}

	// Bot state CRUD.
	if val, err := st.GetBotState("missing_key"); err != nil || val != "" {
		t.Fatalf("expected empty value for missing bot_state key, got %q err=%v", val, err)
	}
	if err := st.SetBotState("update_offset", "42"); err != nil {
		t.Fatalf("SetBotState: %v", err)
	}
	if err := st.SetBotState("last_morning_date", "2026-12-20"); err != nil {
		t.Fatalf("SetBotState morning: %v", err)
	}

	// Saving domain.Diary must never overwrite or clear bot_users / bot_state.
	d.Owner = "ModifiedOwner"
	if err := st.Save(d); err != nil {
		t.Fatalf("Save diary: %v", err)
	}

	users, err := st.ListBotUsers()
	if err != nil || len(users) != 2 || users[0].Username != "alex_updated" || users[1].UserID != 2002 {
		t.Fatalf("unexpected bot_users after diary Save: %+v err=%v", users, err)
	}
	if off, err := st.GetBotState("update_offset"); err != nil || off != "42" {
		t.Fatalf("expected update_offset=42, got %q err=%v", off, err)
	}

	if err := st.DeleteBotUser(2002); err != nil {
		t.Fatalf("DeleteBotUser: %v", err)
	}
	users, _ = st.ListBotUsers()
	if len(users) != 1 || users[0].UserID != 1001 {
		t.Fatalf("expected 1 user after delete, got %+v", users)
	}
	if err := st.ClearBotUsers(); err != nil {
		t.Fatalf("ClearBotUsers: %v", err)
	}
	users, _ = st.ListBotUsers()
	if len(users) != 0 {
		t.Fatalf("expected 0 users after ClearBotUsers, got %+v", users)
	}
}

func TestSQLiteRoundTripActiveTimerIncrementalSaveDeleteAndReadOnlyWAL(t *testing.T) {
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

	now := time.Now().Truncate(time.Second)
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
	d.ActiveTimer = &domain.TimerState{
		Running:      true,
		OnBreak:      false,
		PresetIdx:    1,
		RemainingSec: 1200,
		Deadline:     now.Add(20 * time.Minute),
		Subject:      "Physics",
		TargetKind:   domain.TargetKindHW,
		TargetID:     1,
		TargetTitle:  "Weekly problems",
	}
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
	if loaded.ActiveTimer == nil || !loaded.ActiveTimer.Running || loaded.ActiveTimer.Subject != "Physics" || loaded.ActiveTimer.PresetIdx != 1 {
		t.Fatalf("ActiveTimer round-trip mismatch: %+v", loaded.ActiveTimer)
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
	if _, _, err := st.Reload(); err != nil {
		t.Fatalf("JSONStore Reload failed: %v", err)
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

	oldPath := filepath.Join(dir, "old_v9.db")
	rawDB, err := sql.Open("sqlite", oldPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	if _, err := rawDB.Exec(`CREATE TABLE dummy(id INT); PRAGMA user_version = 9;`); err != nil {
		t.Fatalf("stamp old schema: %v", err)
	}
	_ = rawDB.Close()

	if _, err := OpenSQLite(oldPath, "en"); !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("expected ErrUnsupportedSchema for user_version=9, got %v", err)
	}
}

func TestCSVExcelSepDirectiveTwoDigitDatesCP1251AndPortals(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	d.AddGrade(domain.GradeInput{
		Subject: "Математика", Value: 5, Weight: 2.0, Period: 2,
		Category: domain.GradeCatTest, Comment: "Контрольная",
		Date: time.Date(2026, 12, 10, 0, 0, 0, 0, time.Local),
	}, now)

	excelCSV := filepath.Join(dir, "excel_cp1251.csv")
	excelText := "sep=;\r\n" +
		"Дата;Период;Предмет;Отметка;Вес оценки;Вид работы;Комментарий\r\n" +
		"15.12.26;2;Русский язык;5;2,0;Контрольная;Диктант №4\r\n" +
		"16.12.26;2;Физика;4;;Домашняя;Параграф Ёжик\r\n"
	if err := os.WriteFile(excelCSV, encodeCP1251ForTest(excelText), 0644); err != nil {
		t.Fatalf("write excel cp1251 CSV: %v", err)
	}

	cpPrev, err := PreviewImport(d, excelCSV, nil)
	if err != nil {
		t.Fatalf("PreviewImport Excel CP1251 CSV failed: %v", err)
	}
	if cpPrev.Encoding != EncodingCP1251 || cpPrev.PortalProfile != PortalDnevnikRu {
		t.Fatalf("expected Windows-1251 / Dnevnik.ru, got %q / %q", cpPrev.Encoding, cpPrev.PortalProfile)
	}
	if len(cpPrev.EffectiveGrades()) != 2 || cpPrev.EffectiveGrades()[0].Date.Format("2006-01-02") != "2026-12-15" ||
		cpPrev.EffectiveGrades()[1].Comment != "Параграф Ёжик" || cpPrev.EffectiveGrades()[1].Weight != 0.5 {
		t.Fatalf("unexpected decoded Excel CP1251 grades: %+v", cpPrev.EffectiveGrades())
	}
}

func TestICSRoundTripImportDeduplicationAndBellInference(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	src := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	src.BellSchedule = []domain.BellSlot{
		{LessonNumber: 1, StartTime: "08:30", EndTime: "09:15"},
		{LessonNumber: 2, StartTime: "09:25", EndTime: "10:15"},
	}
	src.AddLesson(domain.LessonInput{Day: 0, StartTime: "08:30", Subject: "Mathematics", Room: "304", WeekParity: domain.WeekAll}, now)
	src.AddLesson(domain.LessonInput{Day: 0, StartTime: "09:25", Subject: "Computer Science", Room: "401", WeekParity: domain.WeekOdd}, now)
	src.AddLesson(domain.LessonInput{Day: 0, StartTime: "09:25", Subject: "Physics Lab", Room: "214", WeekParity: domain.WeekEven}, now)
	hwID := src.AddHomework(domain.HomeworkInput{Subject: "Mathematics", Task: "Problem set 4", DueDate: "2026-12-23", Recurrence: domain.RecurrenceWeekly}, now)
	s1, _ := src.AddSubtask(hwID, "Task A", now)
	src.AddSubtask(hwID, "Task B", now)
	src.ToggleSubtask(hwID, s1, now)
	src.AddExam(domain.ExamInput{Subject: "Physics", Title: "Midterm", Kind: "Exam", Date: "2026-12-25", Room: "212", Notes: "Ch 1-4"}, now)

	icsPath := filepath.Join(dir, "roundtrip.ics")
	if _, err := Export(src, ExportOptions{Filename: icsPath, Now: now}, i18n.Get("en")); err != nil {
		t.Fatalf("Export ICS: %v", err)
	}

	dst := domain.NewEmptyDiary("Clean", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	dst.BellSchedule = nil

	prev, err := PreviewImport(dst, icsPath, nil)
	if err != nil {
		t.Fatalf("PreviewImport ICS failed: %v", err)
	}
	if prev.Kind != ImportKindICS || len(prev.ICSLessons) != 3 || len(prev.ICSBells) != 2 || len(prev.ICSExams) != 1 || len(prev.ICSHW) != 1 {
		t.Fatalf("unexpected ICS import preview: lessons=%d bells=%d exams=%d hw=%d",
			len(prev.ICSLessons), len(prev.ICSBells), len(prev.ICSExams), len(prev.ICSHW))
	}

	foundOdd, foundEven := false, false
	for _, l := range prev.ICSLessons {
		if l.Subject == "Computer Science" && l.WeekParity == domain.WeekOdd && l.Room == "401" {
			foundOdd = true
		}
		if l.Subject == "Physics Lab" && l.WeekParity == domain.WeekEven && l.Room == "214" {
			foundEven = true
		}
	}
	if !foundOdd || !foundEven {
		t.Fatalf("ICS import failed to preserve bi-weekly parity: %+v", prev.ICSLessons)
	}
	if prev.ICSHW[0].Recurrence != domain.RecurrenceWeekly || len(prev.ICSHW[0].Subtasks) != 2 || !prev.ICSHW[0].Subtasks[0].Done {
		t.Fatalf("ICS import failed to restore HW recurrence/subtasks: %+v", prev.ICSHW[0])
	}

	dupPrev, err := PreviewImport(src, icsPath, nil)
	if err != nil {
		t.Fatalf("PreviewImport ICS dedup failed: %v", err)
	}
	if len(dupPrev.ICSLessons) != 0 || len(dupPrev.ICSBells) != 0 || len(dupPrev.ICSExams) != 0 || len(dupPrev.ICSHW) != 0 || dupPrev.ICSLessonDups != 3 {
		t.Fatalf("expected 0 new items on duplicate ICS import: %+v", dupPrev)
	}
}

func TestExportsHTMLMDCSVSUMMARYJSONAndZIPBundle(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	d := domain.NewDemoDiary("en", now)
	d.UpdateActiveYearConfig(func(yc *domain.YearConfig) {
		yc.PeriodWeights = [4]float64{1, 1.5, 1.5, 2}
	}, now)
	d.UpsertBellSlot(1, "08:30", "09:20", now)
	d.UpsertSubjectNote("Mathematics", "Dr. Smith", "Core math", 5, 6.0, now)
	d.AddStudySession(domain.StudySessionInput{Subject: "", Minutes: 25, Notes: "General reading", CompletedAt: now}, now)
	hwID := d.AddHomework(domain.HomeworkInput{
		Subject:    "Mathematics",
		Task:       "Очень длинное описание домашнего задания по тригонометрии и алгебре для проверки корректного сворачивания строк RFC 5545",
		DueDate:    "2026-12-23",
		Recurrence: domain.RecurrenceBiweekly,
	}, now)
	s1, _ := d.AddSubtask(hwID, "Шаг 1: решить задачи 1–3", now)
	d.ToggleSubtask(hwID, s1, now)
	tr := i18n.Get("en")

	jsonBytes, err := FormatConsoleSummaryJSON(d, 0, now, false, 3, tr)
	if err != nil {
		t.Fatalf("FormatConsoleSummaryJSON failed: %v", err)
	}
	var parsed ConsoleSummaryJSON
	if err := json.Unmarshal(jsonBytes, &parsed); err != nil {
		t.Fatalf("unmarshal ConsoleSummaryJSON failed: %v", err)
	}
	if parsed.Owner != d.Owner || parsed.CreditGPA == nil || !parsed.CreditGPA.Valid ||
		parsed.LiveLesson.State != domain.LiveLessonInClass || parsed.LiveLesson.CurrentLessonNumber != 1 {
		t.Fatalf("unexpected ConsoleSummaryJSON payload: %+v", parsed)
	}

	mdPath := filepath.Join(dir, "report.md")
	if _, err := Export(d, ExportOptions{Filename: mdPath, IncludeDrafts: false, Now: now}, tr); err != nil {
		t.Fatalf("export MD failed: %v", err)
	}
	mdRaw, _ := os.ReadFile(mdPath)
	mdStr := string(mdRaw)
	if !strings.Contains(mdStr, "Period weights") || !strings.Contains(mdStr, "1, 1.5, 1.5, 2") || !strings.Contains(mdStr, "Active Homework") {
		t.Fatalf("Markdown report missing period weights or Active Homework")
	}

	htmlPath := filepath.Join(dir, "report.html")
	if _, err := Export(d, ExportOptions{Filename: htmlPath, Now: now}, tr); err != nil {
		t.Fatalf("export HTML failed: %v", err)
	}
	htmlRaw, _ := os.ReadFile(htmlPath)
	htmlStr := string(htmlRaw)
	if !strings.Contains(htmlStr, "<svg") || !strings.Contains(htmlStr, "Period weights") || !strings.Contains(htmlStr, "Active Homework") {
		t.Fatalf("HTML report missing SVG, period weights, or Active Homework")
	}

	icsPath := filepath.Join(dir, "schedule.ics")
	if _, err := Export(d, ExportOptions{Filename: icsPath, Now: now}, tr); err != nil {
		t.Fatalf("export ICS failed: %v", err)
	}
	icsRaw, _ := os.ReadFile(icsPath)
	for _, line := range strings.Split(string(icsRaw), "\r\n") {
		if len(line) > 75 || !utf8.ValidString(line) {
			t.Fatalf("invalid ICS line (%d bytes): %q", len(line), line)
		}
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
	if len(zr.File) != 5 {
		t.Fatalf("expected 5 files in ZIP bundle, got %d", len(zr.File))
	}

	summary := FormatConsoleSummary(d, 0, now, false, 3, tr)
	if !strings.Contains(summary, "Lesson 1: Mathematics") || !strings.Contains(summary, "Credit GPA:") || !strings.Contains(summary, "subj)") {
		t.Fatalf("expected live class number and Credit GPA coverage in CLI summary:\n%s", summary)
	}
}
