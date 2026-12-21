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

func TestSQLiteDiaryRevisionIgnoresBotTablesAndAtomicConcurrentUpdate(t *testing.T) {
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

	revA1, err := storeA.DiaryRevision()
	if err != nil {
		t.Fatalf("storeA DiaryRevision before bot_state write: %v", err)
	}

	// Store B writes to bot_state and bot_users -> PRAGMA data_version changes,
	// but DiaryRevision() on storeA must remain unchanged (no false TUI reloads).
	if err := storeB.SetBotState("update_offset", "100"); err != nil {
		t.Fatalf("storeB SetBotState: %v", err)
	}
	if err := storeB.UpsertBotUser(BotUser{UserID: 77, ChatID: 77, FirstName: "Alex", PairedAt: now}); err != nil {
		t.Fatalf("storeB UpsertBotUser: %v", err)
	}
	revA2, err := storeA.DiaryRevision()
	if err != nil {
		t.Fatalf("storeA DiaryRevision after bot_state write: %v", err)
	}
	if revA2 != revA1 {
		t.Fatalf("bot_state/bot_users writes must not bump DiaryRevision: before=%d after=%d", revA1, revA2)
	}

	// Store B commits a real diary Update -> storeA DiaryRevision() must advance.
	if _, err := storeB.Update(func(d *domain.Diary) error {
		d.AddGrade(domain.GradeInput{Subject: "Chemistry", Value: 5, Weight: 2, Period: 2, Comment: "From Bot", Date: now}, now)
		return nil
	}); err != nil {
		t.Fatalf("storeB Update: %v", err)
	}

	revA3, err := storeA.DiaryRevision()
	if err != nil {
		t.Fatalf("storeA DiaryRevision after diary Update: %v", err)
	}
	if revA3 <= revA2 {
		t.Fatalf("expected storeA DiaryRevision to advance after storeB Update (before=%d after=%d)", revA2, revA3)
	}

	// Reload in storeA and verify Chemistry grade is visible.
	dA, revReloaded, err := storeA.Reload()
	if err != nil {
		t.Fatalf("storeA Reload: %v", err)
	}
	if revReloaded != revA3 || len(dA.Grades) != 1 || dA.Grades[0].Subject != "Chemistry" {
		t.Fatalf("unexpected storeA reload state: rev=%d grades=%+v", revReloaded, dA.Grades)
	}

	// Concurrent atomic Store.Update() from both stores under -race:
	// ZERO lost updates — every worker's 8 study sessions must survive.
	const perWorker = 8
	var wg sync.WaitGroup
	errCh := make(chan error, perWorker*2)
	runWorker := func(st *SQLiteStore, label string) {
		defer wg.Done()
		for i := range perWorker {
			_, err := st.Update(func(d *domain.Diary) error {
				d.AddStudySession(domain.StudySessionInput{
					Subject:     label,
					Minutes:     15 + i,
					Notes:       fmt.Sprintf("%s-%d", label, i),
					CompletedAt: now,
				}, now)
				return nil
			})
			if err != nil {
				errCh <- fmt.Errorf("%s update #%d: %w", label, i, err)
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
		t.Fatalf("concurrent store.Update error: %v", err)
	}

	finalD, _, err := storeA.Reload()
	if err != nil {
		t.Fatalf("final Reload: %v", err)
	}
	if len(finalD.StudySessions) != perWorker*2 {
		t.Fatalf("lost updates in concurrent Store.Update(): got %d sessions, want %d", len(finalD.StudySessions), perWorker*2)
	}
	if len(finalD.Grades) != 1 {
		t.Fatalf("existing grade lost during concurrent updates: got %d", len(finalD.Grades))
	}
	if err := storeA.quickCheck(); err != nil {
		t.Fatalf("integrity check failed after concurrent writes: %v", err)
	}
}

func TestSQLiteCorruptedActiveTimerJSONReturnsError(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "bad_timer.db")
	st, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	if _, err := st.Load(); err != nil {
		_ = st.Close()
		t.Fatalf("initial Load: %v", err)
	}
	if _, err := st.db.Exec(`UPDATE config SET active_timer_json = '{broken' WHERE id = 1`); err != nil {
		_ = st.Close()
		t.Fatalf("corrupt active_timer_json: %v", err)
	}
	_, loadErr := st.Load()
	_ = st.Close()
	if !errors.Is(loadErr, ErrDatabaseCorrupted) {
		t.Fatalf("expected ErrDatabaseCorrupted for malformed active_timer_json, got %v", loadErr)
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
	if err := st.UpsertBotUser(BotUser{
		UserID:    1001,
		ChatID:    1001,
		Username:  "alex_updated",
		FirstName: "Alex",
		PairedAt:  now,
	}); err != nil {
		t.Fatalf("UpsertBotUser update: %v", err)
	}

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
	if !ok || snap.GradingScale != domain.Scale10 || snap.Thresholds[2] != 8.50 || len(snap.Buckets) == 0 {
		t.Fatalf("period snapshot scale/thresholds/buckets round-trip failed: ok=%v snap=%+v", ok, snap)
	}
	if err := ro.Save(loaded); err == nil {
		t.Fatalf("expected Save on read-only store to fail")
	}
	if _, err := ro.Update(func(*domain.Diary) error { return nil }); err == nil {
		t.Fatalf("expected Update on read-only store to fail")
	}
	if _, err := ro.Backup(); err == nil {
		t.Fatalf("expected Backup on read-only store to fail")
	}
}

func TestBackupPrefixCollisionIsolationAndSpecialPaths(t *testing.T) {
	dir := t.TempDir()

	// Prefix collision test: diary.db vs diary_work.db in the same directory.
	mainPath := filepath.Join(dir, "diary.db")
	workPath := filepath.Join(dir, "diary_work.db")

	stMain, err := OpenSQLite(mainPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite main: %v", err)
	}
	_, _ = stMain.Load()
	stWork, err := OpenSQLite(workPath, "en")
	if err != nil {
		_ = stMain.Close()
		t.Fatalf("OpenSQLite work: %v", err)
	}
	_, _ = stWork.Load()

	workBk, err := stWork.Backup()
	if err != nil {
		_ = stMain.Close()
		_ = stWork.Close()
		t.Fatalf("Backup work: %v", err)
	}
	// Create MaxBackups+2 backups of diary.db -> pruneBackups must NOT delete diary_work's backup.
	for range MaxBackups + 2 {
		if _, err := stMain.Backup(); err != nil {
			_ = stMain.Close()
			_ = stWork.Close()
			t.Fatalf("Backup main: %v", err)
		}
	}
	_ = stMain.Close()
	_ = stWork.Close()

	if !FileExists(workBk) {
		t.Fatalf("pruneBackups for diary.db deleted unrelated backup %s", workBk)
	}
	mainBks, err := ListBackups(mainPath)
	if err != nil || len(mainBks) != MaxBackups {
		t.Fatalf("expected %d backups for diary.db, got %d (%+v)", MaxBackups, len(mainBks), mainBks)
	}
	for _, bk := range mainBks {
		if strings.HasPrefix(bk.Name, "diary_work_") {
			t.Fatalf("ListBackups(diary.db) leaked diary_work backup: %s", bk.Name)
		}
	}
	workBks, err := ListBackups(workPath)
	if err != nil || len(workBks) != 1 {
		t.Fatalf("expected 1 backup for diary_work.db, got %+v err=%v", workBks, err)
	}

	// Special path characters.
	dbName := "my #1 diary? %20 2026.db"
	if runtime.GOOS == "windows" {
		dbName = "my #1 diary %20 2026.db"
	}
	specialPath := filepath.Join(dir, dbName)
	stSpec, err := OpenSQLite(specialPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite special path: %v", err)
	}
	dSpec, _ := stSpec.Load()
	dSpec.Owner = "SpecialPathUser"
	_ = stSpec.Save(dSpec)
	_ = stSpec.Close()

	ro, err := OpenReadOnly(specialPath)
	if err != nil {
		t.Fatalf("OpenReadOnly special path: %v", err)
	}
	loaded, err := ro.Load()
	_ = ro.Close()
	if err != nil || loaded.Owner != "SpecialPathUser" {
		t.Fatalf("read-only reload special path failed: owner=%q err=%v", loaded.Owner, err)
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
	if _, err := st.Update(func(cur *domain.Diary) error {
		cur.Owner = "JSONUpdated"
		return nil
	}); err != nil {
		t.Fatalf("JSONStore Update failed: %v", err)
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
	if err != nil || loaded.Owner != "JSONUpdated" {
		t.Fatalf("JSON read-only load failed: owner=%q err=%v", loaded.Owner, err)
	}
	if err := ro.Save(loaded); err == nil {
		t.Fatalf("expected Save on read-only JSONStore to fail")
	}
	if _, err := ro.Update(func(*domain.Diary) error { return nil }); err == nil {
		t.Fatalf("expected Update on read-only JSONStore to fail")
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

	oldPath := filepath.Join(dir, "old_v10.db")
	rawDB, err := sql.Open("sqlite", oldPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	if _, err := rawDB.Exec(`CREATE TABLE dummy(id INT); PRAGMA user_version = 10;`); err != nil {
		t.Fatalf("stamp old schema: %v", err)
	}
	_ = rawDB.Close()

	if _, err := OpenSQLite(oldPath, "en"); !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("expected ErrUnsupportedSchema for user_version=10, got %v", err)
	}
}

func TestCSVExcelSepDirectiveTwoDigitDatesCP1251DeterministicNowAndCyrillicWeight(t *testing.T) {
	dir := t.TempDir()
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(fixedNow), domain.DefaultYearConfig("2026/2027"), fixedNow)
	d.AddGrade(domain.GradeInput{
		Subject: "Математика", Value: 5, Weight: 2.0, Period: 2,
		Category: domain.GradeCatTest, Comment: "Контрольная",
		Date: time.Date(2026, 12, 10, 0, 0, 0, 0, time.Local),
	}, fixedNow)

	excelCSV := filepath.Join(dir, "excel_cp1251.csv")
	excelText := "sep=;\r\n" +
		"Дата;Период;Предмет;Отметка;Вес оценки;Вид работы;Комментарий\r\n" +
		"15.12.26;2;Русский язык;5;х2,0;Контрольная;Диктант №4\r\n" +
		";;Физика;4;;Домашняя;Параграф Ёжик\r\n"
	if err := os.WriteFile(excelCSV, encodeCP1251ForTest(excelText), 0644); err != nil {
		t.Fatalf("write excel cp1251 CSV: %v", err)
	}

	cpPrev, err := PreviewImport(d, excelCSV, nil, fixedNow)
	if err != nil {
		t.Fatalf("PreviewImport Excel CP1251 CSV failed: %v", err)
	}
	if cpPrev.Encoding != EncodingCP1251 || cpPrev.PortalProfile != PortalDnevnikRu {
		t.Fatalf("expected Windows-1251 / Dnevnik.ru, got %q / %q", cpPrev.Encoding, cpPrev.PortalProfile)
	}
	grades := cpPrev.EffectiveGrades()
	if len(grades) != 2 || grades[0].Date.Format("2006-01-02") != "2026-12-15" || grades[0].Weight != 2.0 ||
		grades[1].Date.Format("2006-01-02") != "2026-12-19" ||
		grades[1].Comment != "Параграф Ёжик" || grades[1].Weight != 0.5 {
		t.Fatalf("unexpected decoded Excel CP1251 grades: %+v", grades)
	}
}

func TestICSRoundTripImportUTF8CheckmarkSubtasksAndQuotedColonParams(t *testing.T) {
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

	prev, err := PreviewImport(dst, icsPath, nil, now)
	if err != nil {
		t.Fatalf("PreviewImport ICS failed: %v", err)
	}
	if prev.Kind != ImportKindICS || len(prev.ICSLessons) != 3 || len(prev.ICSBells) != 2 || len(prev.ICSExams) != 1 || len(prev.ICSHW) != 1 {
		t.Fatalf("unexpected ICS import preview: lessons=%d bells=%d exams=%d hw=%d",
			len(prev.ICSLessons), len(prev.ICSBells), len(prev.ICSExams), len(prev.ICSHW))
	}

	// Verify UTF-8 [✓] subtask prefix and quoted colon inside TZID parameter.
	customICS := filepath.Join(dir, "custom.ics")
	rawCustom := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;TZID=\"UTC+03:00\":20261221T083000\r\n" +
		"DTEND;TZID=\"UTC+03:00\":20261221T091500\r\n" +
		"RRULE:FREQ=WEEKLY;BYDAY=MO\r\n" +
		"SUMMARY:Algebra\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;VALUE=DATE:20261224\r\n" +
		"SUMMARY:HW: Algebra — Sheet 1\r\n" +
		"DESCRIPTION:[✓] Done part\\n[ ] Pending part\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	if err := os.WriteFile(customICS, []byte(rawCustom), 0644); err != nil {
		t.Fatalf("write custom.ics: %v", err)
	}
	customRes, err := ImportICS(customICS)
	if err != nil {
		t.Fatalf("ImportICS custom failed: %v", err)
	}
	if len(customRes.Lessons) != 1 || customRes.Lessons[0].StartTime != "08:30" || customRes.Lessons[0].Subject != "Algebra" {
		t.Fatalf("quoted colon TZID failed to parse lesson: %+v", customRes.Lessons)
	}
	if len(customRes.Homeworks) != 1 || len(customRes.Homeworks[0].Subtasks) != 2 ||
		customRes.Homeworks[0].Subtasks[0].Title != "Done part" || !customRes.Homeworks[0].Subtasks[0].Done {
		t.Fatalf("UTF-8 [✓] subtask title corrupted: %+v", customRes.Homeworks)
	}

	dupPrev, err := PreviewImport(src, icsPath, nil, now)
	if err != nil {
		t.Fatalf("PreviewImport ICS dedup failed: %v", err)
	}
	if len(dupPrev.ICSLessons) != 0 || len(dupPrev.ICSBells) != 0 || len(dupPrev.ICSExams) != 0 || len(dupPrev.ICSHW) != 0 || dupPrev.ICSLessonDups != 3 {
		t.Fatalf("expected 0 new items on duplicate ICS import: %+v", dupPrev)
	}
}

func TestExportsHTMLAllSectionsThresholdMDCSVSUMMARYJSONAndZIPBundle(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	d := domain.NewDemoDiary("en", now)
	d.UpdateActiveYearConfig(func(yc *domain.YearConfig) {
		yc.PeriodWeights = [4]float64{1, 1.5, 1.5, 2}
	}, now)
	d.UpsertBellSlot(1, "08:30", "09:20", now)
	d.UpsertSubjectNote("Mathematics", "Dr. Smith", "Core math", 5, 6.0, now)
	d.AddAttendance(domain.AttendanceInput{Subject: "Physics", Kind: domain.AttendAbsent, Lessons: 2, Period: 2, Reason: "Skipped", Date: now}, now)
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
	if _, err := Export(d, ExportOptions{Filename: htmlPath, AttendanceWarnThreshold: 2, Now: now}, tr); err != nil {
		t.Fatalf("export HTML failed: %v", err)
	}
	htmlRaw, _ := os.ReadFile(htmlPath)
	htmlStr := string(htmlRaw)
	for _, needle := range []string{
		"<svg",
		"Period weights",
		"Active Homework",
		"Upcoming Tests &amp; Exams",
		"Subject Notes, Goals &amp; Credits",
		"30-Day Drift &amp; Anomaly Detection",
		"<h2>Grades</h2>",
		"warn-banner",
	} {
		if !strings.Contains(htmlStr, needle) {
			t.Fatalf("HTML report missing expected section/element %q", needle)
		}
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
	if _, err := Export(d, ExportOptions{Filename: zipPath, AttendanceWarnThreshold: 2, Now: now}, tr); err != nil {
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
