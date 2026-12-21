package storage

import (
	"archive/zip"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

func TestSQLiteV12CleanInitUndoLogConcurrentUpdatesAndBotStateIsolation(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "v12.db")
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)

	storeA, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite storeA: %v", err)
	}
	defer storeA.Close()

	ver, err := storeA.schemaVersion()
	if err != nil || ver != domain.CurrentSchemaVersion {
		t.Fatalf("expected user_version=%d, got %d err=%v", domain.CurrentSchemaVersion, ver, err)
	}

	clean, err := storeA.Load()
	if err != nil {
		t.Fatalf("initial Load: %v", err)
	}
	if len(clean.Grades) != 0 || len(clean.Homeworks) != 0 || len(clean.Schedule) != 0 {
		t.Fatalf("expected clean empty diary on fresh DB, got grades=%d hw=%d sched=%d",
			len(clean.Grades), len(clean.Homeworks), len(clean.Schedule))
	}

	storeB, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite storeB: %v", err)
	}
	defer storeB.Close()

	revA1, _ := storeA.DiaryRevision()
	_ = storeB.SetBotState("update_offset", "100")
	_ = storeB.UpsertBotUser(BotUser{UserID: 77, ChatID: 77, FirstName: "Alex", PairedAt: now})
	if revA2, _ := storeA.DiaryRevision(); revA2 != revA1 {
		t.Fatalf("bot_state/bot_users bumped DiaryRevision: %d -> %d", revA1, revA2)
	}

	// UpdateLabeled persists an atomic undo_log entry with dynamic label.
	if _, err := storeB.UpdateLabeled(domain.OriginTG, func(d *domain.Diary) (string, error) {
		d.AddGrade(domain.GradeInput{Subject: "Chemistry", Value100: 450, Weight: 2, Period: 2, Category: domain.GradeCatTest, Comment: "From Bot", Date: now}, now)
		return "Added Chemistry 4.5", nil
	}); err != nil {
		t.Fatalf("storeB UpdateLabeled: %v", err)
	}

	undoRecs, err := storeA.ListUndoLog(10)
	if err != nil || len(undoRecs) != 1 || undoRecs[0].Origin != domain.OriginTG || undoRecs[0].Label != "Added Chemistry 4.5" || len(undoRecs[0].Snapshot.Grades) != 0 {
		t.Fatalf("unexpected persistent undo_log: %+v err=%v", undoRecs, err)
	}

	const perWorker = 6
	var wg sync.WaitGroup
	errCh := make(chan error, perWorker*2)
	runWorker := func(st *SQLiteStore, label string) {
		defer wg.Done()
		for i := range perWorker {
			_, err := st.UpdateWithMeta(domain.OriginTUI, fmt.Sprintf("%s-%d", label, i), func(d *domain.Diary) error {
				d.AddStudySession(domain.StudySessionInput{
					Subject:     label,
					Minutes:     20 + i,
					Notes:       fmt.Sprintf("%s-%d", label, i),
					CompletedAt: now,
				}, now)
				return nil
			})
			if err != nil {
				errCh <- err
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
		t.Fatalf("concurrent update error: %v", err)
	}

	finalD, _, err := storeA.Reload()
	if err != nil || len(finalD.StudySessions) != perWorker*2 || len(finalD.Grades) != 1 || finalD.Grades[0].Value100 != 450 {
		t.Fatalf("unexpected state after concurrent updates: sessions=%d grades=%+v err=%v", len(finalD.StudySessions), finalD.Grades, err)
	}

	// PopUndoTo trims entries cleanly.
	recs, _ := storeA.ListUndoLog(50)
	if len(recs) < 2 {
		t.Fatalf("expected >=2 undo records, got %d", len(recs))
	}
	if err := storeA.PopUndoTo(recs[0].ID); err != nil {
		t.Fatalf("PopUndoTo failed: %v", err)
	}
	afterPop, _ := storeA.ListUndoLog(50)
	if len(afterPop) != len(recs)-1 {
		t.Fatalf("expected %d undo records after PopUndoTo, got %d", len(recs)-1, len(afterPop))
	}
}

func TestSQLiteSubjectSwapAndIDReplacementNoUniqueConflict(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "swap.db")
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)

	st, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()

	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	d.EnsureSubject("2026/2027", "Math", now)
	d.EnsureSubject("2026/2027", "Physics", now)
	if err := st.Save(d); err != nil {
		t.Fatalf("initial Save: %v", err)
	}

	// Swap subject names on existing IDs inside a single Update -> must NOT trigger UNIQUE(academic_year, name).
	swapped, err := st.Update(func(d *domain.Diary) error {
		for i := range d.Subjects {
			switch d.Subjects[i].Name {
			case "Math":
				d.Subjects[i].Name = "Physics"
			case "Physics":
				d.Subjects[i].Name = "Math"
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("subject name swap failed with UNIQUE conflict: %v", err)
	}
	if len(swapped.Subjects) != 2 {
		t.Fatalf("expected 2 subjects after swap, got %+v", swapped.Subjects)
	}

	// Replace with brand new IDs for the same names (e.g. restore/undo snapshot).
	if _, err := st.Update(func(d *domain.Diary) error {
		d.Subjects = []domain.Subject{
			{ID: 50, AcademicYear: "2026/2027", Name: "Math", UpdatedAt: now},
			{ID: 51, AcademicYear: "2026/2027", Name: "Physics", UpdatedAt: now},
		}
		return nil
	}); err != nil {
		t.Fatalf("subject ID replacement failed: %v", err)
	}
}

func TestEncryptedBackupsAES256GCMRoundTripAndWrongPassword(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	d := domain.NewDemoDiary("en", now)
	d.Owner = "CryptoStudent"

	encPath, err := BackupEncrypted(d, filepath.Join(dir, "diary.db"), "", "super-secret-passphrase")
	if err != nil {
		t.Fatalf("BackupEncrypted failed: %v", err)
	}
	if !IsEncryptedPath(encPath) || !FileExists(encPath) {
		t.Fatalf("expected .ediary.enc file at %q", encPath)
	}

	if _, err := LoadBackup(encPath); !errors.Is(err, ErrEncryptedBackup) {
		t.Fatalf("expected ErrEncryptedBackup without passphrase, got %v", err)
	}
	if _, err := LoadBackupWithPass(encPath, "wrong-pass"); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase for wrong password, got %v", err)
	}

	restored, err := LoadBackupWithPass(encPath, "super-secret-passphrase")
	if err != nil || restored.Owner != "CryptoStudent" || len(restored.Grades) != len(d.Grades) {
		t.Fatalf("encrypted backup round-trip failed: owner=%q grades=%d err=%v", restored.Owner, len(restored.Grades), err)
	}

	bks, err := ListBackups(filepath.Join(dir, "diary.db"))
	if err != nil || len(bks) != 1 || !bks[0].Encrypted {
		t.Fatalf("expected ListBackups to include encrypted snapshot, got %+v err=%v", bks, err)
	}
}

func TestCSVQuoteAwareDelimiterUSDateCategoryDedupDefaultPeriodAndManualMapping(t *testing.T) {
	dir := t.TempDir()
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(fixedNow), domain.DefaultYearConfig("2026/2027"), fixedNow)
	d.AddGrade(domain.GradeInput{
		Subject: "Mathematics", Value100: 500, Weight: 1.0, Period: 3,
		Category: domain.GradeCatHW, Date: time.Date(2026, 5, 28, 0, 0, 0, 0, time.Local),
	}, fixedNow)

	csvPath := filepath.Join(dir, "us_quoted.csv")
	csvText := "Date;Subject;Grade;Weight;Category;Comment\r\n" +
		"05/28/2026;Mathematics;5;1;hw;\r\n" +
		"05/28/2026;Mathematics;5;1;classwork;\"Good work, neat, clear\"\r\n"
	if err := os.WriteFile(csvPath, []byte(csvText), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	prev, err := PreviewImport(d, csvPath, 3, nil, fixedNow)
	if err != nil {
		t.Fatalf("PreviewImport failed: %v", err)
	}
	if prev.DuplicateCount != 1 {
		t.Fatalf("expected 1 duplicate (hw) and 1 unique (classwork), got dups=%d", prev.DuplicateCount)
	}
	uniq := prev.EffectiveGrades()
	if len(uniq) != 1 || uniq[0].Period != 3 || uniq[0].Category != domain.GradeCatClasswork || uniq[0].Date.Format("2006-01-02") != "2026-05-28" {
		t.Fatalf("unexpected unique CSV grade: %+v", uniq)
	}

	cpPath := filepath.Join(dir, "cp1251.csv")
	cpText := "sep=;\r\nДата;Предмет;Отметка;Вес оценки\r\n15.12.26;Физика;4.5;2\r\n"
	_ = os.WriteFile(cpPath, encodeCP1251ForTest(cpText), 0o644)
	cpRes, err := ImportGradesCSVDetailed(cpPath, domain.Scale5, domain.PeriodModeQuarters, 2, nil, fixedNow)
	if err != nil || cpRes.Encoding != EncodingCP1251 || len(cpRes.Grades) != 1 || cpRes.Grades[0].Value100 != 450 || cpRes.Grades[0].Period != 2 {
		t.Fatalf("CP1251 import failed: res=%+v err=%v", cpRes, err)
	}

	// Unrecognized header with numeric column 1 (period=2) must NOT silently import garbage; must return ErrCSVNeedsMapping.
	trickyPath := filepath.Join(dir, "tricky.csv")
	_ = os.WriteFile(trickyPath, []byte("When,TermNum,CourseName,Result\n2026-12-10,2,Biology,5\n"), 0o644)
	if _, err := PreviewImport(d, trickyPath, 2, nil, fixedNow); !errors.Is(err, ErrCSVNeedsMapping) {
		t.Fatalf("expected ErrCSVNeedsMapping for unrecognized headers with numeric column 1, got %v", err)
	}

	mapped := DefaultUnmappedCSV(true)
	mapped.Date = 0
	mapped.Period = 1
	mapped.Subject = 2
	mapped.Value = 3
	mappedPrev, err := PreviewCSVWithMapping(d, trickyPath, 2, mapped, nil, fixedNow)
	if err != nil || len(mappedPrev.EffectiveGrades()) != 1 || mappedPrev.EffectiveGrades()[0].Subject != "Biology" {
		t.Fatalf("PreviewCSVWithMapping failed: prev=%+v err=%v", mappedPrev, err)
	}
}

func TestICSWindowsTZIDAndHyphenatedSubjectSplit(t *testing.T) {
	dir := t.TempDir()
	rawICS := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
		"BEGIN:VTIMEZONE\r\n" +
		"TZID:CustomSchoolTZ\r\n" +
		"BEGIN:STANDARD\r\n" +
		"TZOFFSETTO:+0300\r\n" +
		"END:STANDARD\r\n" +
		"END:VTIMEZONE\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;TZID=\"Russian Standard Time\":20261221T083000\r\n" +
		"DTEND;TZID=\"Russian Standard Time\":20261221T091500\r\n" +
		"RRULE:FREQ=WEEKLY;BYDAY=MO\r\n" +
		"SUMMARY:Mathematics\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;VALUE=DATE:20261224\r\n" +
		"SUMMARY:HW: English - B2 — Write essay\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	p := filepath.Join(dir, "win_tz.ics")
	if err := os.WriteFile(p, []byte(rawICS), 0o644); err != nil {
		t.Fatalf("write ics: %v", err)
	}

	res, err := ImportICS(p)
	if err != nil {
		t.Fatalf("ImportICS failed: %v", err)
	}
	if len(res.Lessons) != 1 || res.Lessons[0].Subject != "Mathematics" {
		t.Fatalf("unexpected ICS lessons: %+v", res.Lessons)
	}
	if len(res.Homeworks) != 1 || res.Homeworks[0].Subject != "English - B2" || res.Homeworks[0].Task != "Write essay" {
		t.Fatalf("hyphenated subject split incorrectly: %+v", res.Homeworks)
	}
}

func TestExportsHTMLFocusSectionObsidianFrozenCSVScaleAndZIP(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	d := domain.NewDemoDiary("en", now)
	tr := i18n.Get("en")

	d.FreezePeriod(1, now)
	d.UpdateActiveYearConfig(func(yc *domain.YearConfig) {
		yc.ApplyGradingScale(domain.Scale100)
	}, now)
	csvBytes, _, _, err := ExportBytes(d, "csv", ExportOptions{Period: 1, Now: now}, tr)
	if err != nil {
		t.Fatalf("ExportBytes CSV: %v", err)
	}
	if strings.Contains(string(csvBytes), "%") {
		t.Fatalf("frozen Scale5 period formatted with Scale100 %% in CSV:\n%s", string(csvBytes))
	}

	d.UpdateActiveYearConfig(func(yc *domain.YearConfig) {
		yc.ApplyGradingScale(domain.Scale5)
	}, now)

	htmlPath := filepath.Join(dir, "report.html")
	if _, err := Export(d, ExportOptions{Filename: htmlPath, Now: now}, tr); err != nil {
		t.Fatalf("export HTML: %v", err)
	}
	htmlRaw, _ := os.ReadFile(htmlPath)
	htmlStr := string(htmlRaw)
	for _, needle := range []string{"<svg", "Focus Time Summary", "Focus Time by Linked Task"} {
		if !strings.Contains(htmlStr, needle) {
			t.Fatalf("HTML report missing %q", needle)
		}
	}

	obsPath := filepath.Join(dir, "study.obsidian.md")
	if _, err := Export(d, ExportOptions{Filename: obsPath, Now: now}, tr); err != nil {
		t.Fatalf("export Obsidian MD: %v", err)
	}
	obsRaw, _ := os.ReadFile(obsPath)
	obsStr := string(obsRaw)
	if !strings.Contains(obsStr, "type: ediary-snapshot") || !strings.Contains(obsStr, "📅 ") || !strings.Contains(obsStr, "[[Mathematics]]") {
		t.Fatalf("unexpected Obsidian export content:\n%s", obsStr)
	}

	zipPath := filepath.Join(dir, "bundle.zip")
	if _, err := Export(d, ExportOptions{Filename: zipPath, Now: now}, tr); err != nil {
		t.Fatalf("export ZIP: %v", err)
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open ZIP: %v", err)
	}
	defer zr.Close()
	if len(zr.File) != 5 {
		t.Fatalf("expected 5 files in ZIP, got %d", len(zr.File))
	}

	icsBytes := buildICSBytes(d, now, tr)
	for _, line := range strings.Split(string(icsBytes), "\r\n") {
		if len(line) > 75 || !utf8.ValidString(line) {
			t.Fatalf("invalid ICS line (%d bytes): %q", len(line), line)
		}
	}

	direct := BuildConsoleSummaryJSON(d, 0, now, false, 3, tr)
	sumBytes, err := FormatConsoleSummaryJSON(d, 0, now, false, 3, tr)
	if err != nil {
		t.Fatalf("FormatConsoleSummaryJSON: %v", err)
	}
	var sum ConsoleSummaryJSON
	if err := json.Unmarshal(sumBytes, &sum); err != nil || sum.Workload.Level == "" || sum.DueReviews < 1 || sum.TotalGrades != direct.TotalGrades {
		t.Fatalf("unexpected JSON summary: %+v err=%v", sum, err)
	}
}

func TestSQLiteUnsupportedSchemaVersionError(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old_v11.db")
	rawDB, err := sql.Open("sqlite", oldPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	if _, err := rawDB.Exec(`CREATE TABLE dummy(id INT); PRAGMA user_version = 11;`); err != nil {
		t.Fatalf("stamp old schema: %v", err)
	}
	_ = rawDB.Close()

	if _, err := OpenSQLite(oldPath, "en"); !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("expected ErrUnsupportedSchema for user_version=11, got %v", err)
	}
}
