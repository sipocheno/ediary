package storage

import (
	"archive/zip"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

func TestSQLiteStoreV3RoundTripZIPBundleAndExports(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_diary.db")

	store, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	defer store.Close()

	ver, err := store.schemaVersion()
	if err != nil || ver != domain.CurrentSchemaVersion {
		t.Fatalf("expected PRAGMA user_version=%d, got %d (err=%v)", domain.CurrentSchemaVersion, ver, err)
	}

	d, err := store.Load()
	if err != nil {
		t.Fatalf("initial Load failed: %v", err)
	}
	if d.ActiveRemarkCount(0) == 0 {
		t.Fatalf("expected demo diary to include a sample active remark (!)")
	}

	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)
	d.Owner = "Alex"
	d.Settings.Threshold5 = 4.65
	d.Settings.WeightProfile = domain.WeightProfileUniversity
	d.AddGrade("Algebra", 5, 1.0, 1, "Q1 final", now.AddDate(0, -2, 0), false)
	remID := d.AddRemark("Algebra", 2, "Forgot graph paper for test", now)
	d.ToggleRemarkResolvedByID(remID)
	evenLessonID := d.AddLesson(2, "11:20", "Robotics Lab", "502", domain.WeekEven)
	if _, ok := d.FreezeQuarter(1, now); !ok {
		t.Fatalf("FreezeQuarter(1) failed")
	}

	if err := store.Save(d); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded, err := store.Load()
	if err != nil {
		t.Fatalf("second Load failed: %v", err)
	}
	if reloaded.Settings.WeightProfile != domain.WeightProfileUniversity {
		t.Fatalf("weight_profile not persisted: got %q", reloaded.Settings.WeightProfile)
	}

	var foundRem, foundEven bool
	for _, r := range reloaded.Remarks {
		if r.ID == remID && r.Resolved && r.Text == "Forgot graph paper for test" {
			foundRem = true
		}
	}
	for _, l := range reloaded.Schedule {
		if l.ID == evenLessonID && l.WeekParity == domain.WeekEven {
			foundEven = true
		}
	}
	snap, hasSnap := reloaded.GetQuarterSnapshot(1)
	if !foundRem || !foundEven || !hasSnap || len(snap.Subjects) == 0 {
		t.Fatalf("round-trip failed: remark=%v evenLesson=%v hasSnap=%v", foundRem, foundEven, hasSnap)
	}

	// Verify all-in-one ZIP bundle export contains all 4 files with valid content.
	zipPath := filepath.Join(tmpDir, "bundle.zip")
	if _, err := Export(reloaded, 0, zipPath, false, i18n.Get("en")); err != nil {
		t.Fatalf("ZIP export failed: %v", err)
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open exported ZIP failed: %v", err)
	}
	defer zr.Close()

	foundFiles := make(map[string]bool)
	for _, f := range zr.File {
		if f.UncompressedSize64 > 0 {
			foundFiles[f.Name] = true
		}
	}
	for _, expected := range []string{"diary.json", "report.md", "grades.csv", "schedule.ics"} {
		if !foundFiles[expected] {
			t.Fatalf("ZIP bundle missing non-empty %q (got %v)", expected, foundFiles)
		}
	}

	// Verify Markdown report includes Remarks table with resolved marker and frozen '*' marker.
	mdPath := filepath.Join(tmpDir, "report.md")
	if _, err := Export(reloaded, 0, mdPath, false, i18n.Get("en")); err != nil {
		t.Fatalf("Markdown export failed: %v", err)
	}
	rawMD, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read Markdown export: %v", err)
	}
	for _, want := range []string{"## Remarks (!)", "[resolved]", "Forgot graph paper for test", "5* (5.00)", "## Calculation Formulas"} {
		if !strings.Contains(string(rawMD), want) {
			t.Fatalf("Markdown report missing %q", want)
		}
	}

	// Verify ICS export emits INTERVAL=2 for bi-weekly lessons.
	icsPath := filepath.Join(tmpDir, "schedule.ics")
	if _, err := Export(reloaded, 0, icsPath, false, i18n.Get("en")); err != nil {
		t.Fatalf("ICS export failed: %v", err)
	}
	rawICS, err := os.ReadFile(icsPath)
	if err != nil {
		t.Fatalf("read ICS export: %v", err)
	}
	if !strings.Contains(string(rawICS), "RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=") {
		t.Fatalf("expected INTERVAL=2 bi-weekly recurrence rule in ICS export")
	}

	summary := FormatConsoleSummary(reloaded, 0, now, false, i18n.Get("en"))
	if !strings.Contains(summary, "active remarks:") {
		t.Fatalf("CLI summary missing active remarks counter: %s", summary)
	}
}

func TestSQLiteIncrementalSaveAndCorruptSnapshotError(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "incremental.db")
	store, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	defer store.Close()

	d, err := store.Load()
	if err != nil {
		t.Fatalf("initial Load failed: %v", err)
	}

	var beforeChanges int
	if err := store.db.QueryRow(`SELECT total_changes()`).Scan(&beforeChanges); err != nil {
		t.Fatalf("total_changes query failed: %v", err)
	}

	// Add a single grade: incremental Save should touch only meta (updated_at, next_grade_id) + 1 grade row.
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.Local)
	newID := d.AddGrade("Astronomy", 5, 1.5, 2, "Star chart", now, false)
	if err := store.Save(d); err != nil {
		t.Fatalf("incremental Save (add) failed: %v", err)
	}

	var afterAddChanges int
	if err := store.db.QueryRow(`SELECT total_changes()`).Scan(&afterAddChanges); err != nil {
		t.Fatalf("total_changes query failed: %v", err)
	}
	delta := afterAddChanges - beforeChanges
	if delta > 5 {
		t.Fatalf("expected incremental Save to touch <=5 rows, touched %d rows", delta)
	}

	// Update and delete across tables, including clearing all notes and unfreezing a quarter.
	d.UpdateGradeByID(newID, "Astronomy", 4, 2.0, 2, "Updated chart", now, true)
	d.DeleteRemarkByID(d.Remarks[0].ID)
	d.DeleteSubjectNote("Physics")
	if _, ok := d.FreezeQuarter(2, now); !ok {
		t.Fatalf("FreezeQuarter(2) failed")
	}
	if err := store.Save(d); err != nil {
		t.Fatalf("incremental Save (update/delete/freeze) failed: %v", err)
	}

	d.UnfreezeQuarter(2)
	if err := store.Save(d); err != nil {
		t.Fatalf("incremental Save (unfreeze) failed: %v", err)
	}

	// Re-open with a fresh store to verify disk state matches exactly.
	fresh, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("re-open SQLite failed: %v", err)
	}
	defer fresh.Close()

	loaded, err := fresh.Load()
	if err != nil {
		t.Fatalf("fresh Load failed: %v", err)
	}
	if len(loaded.Remarks) != 0 {
		t.Fatalf("expected deleted remark to stay removed, got %+v", loaded.Remarks)
	}
	if _, hasPhysNote := loaded.GetSubjectNote("Physics"); hasPhysNote {
		t.Fatalf("expected deleted Physics note to stay removed")
	}
	if _, hasSnap := loaded.GetQuarterSnapshot(2); hasSnap {
		t.Fatalf("expected unfrozen Q2 snapshot to stay removed")
	}
	foundUpdated := false
	for _, g := range loaded.Grades {
		if g.ID == newID && g.Value == 4 && g.Weight == 2.0 && g.Draft && g.Comment == "Updated chart" {
			foundUpdated = true
		}
	}
	if !foundUpdated {
		t.Fatalf("expected updated grade ID=%d to persist via incremental UPSERT", newID)
	}

	// Corrupt quarter_snapshots JSON and verify Load surfaces an explicit error instead of swallowing it.
	if _, err := fresh.db.Exec(
		`INSERT INTO quarter_snapshots(quarter, frozen_at, overall_avg, subjects) VALUES(1, '2026-10-30T10:00:00Z', 4.5, '{broken json')`,
	); err != nil {
		t.Fatalf("inject corrupt snapshot failed: %v", err)
	}
	if _, err := fresh.Load(); err == nil || !strings.Contains(err.Error(), "quarter snapshot") {
		t.Fatalf("expected explicit error on corrupt quarter snapshot JSON, got %v", err)
	}
}

func TestSQLiteMigrationFromV29LegacyRemarksToV3(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy_v29.db")

	// Simulate a v2.9 database with user_version=0 and a remark stored inside grades(is_remark=1).
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	legacySQL := []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);`,
		`INSERT INTO meta(key, value) VALUES('initialized', '1'), ('owner', 'LegacyV29');`,
		`CREATE TABLE grades (id INTEGER PRIMARY KEY, subject TEXT NOT NULL, value INTEGER NOT NULL, weight REAL NOT NULL, quarter INTEGER NOT NULL, comment TEXT NOT NULL DEFAULT '', draft INTEGER NOT NULL DEFAULT 0, is_remark INTEGER NOT NULL DEFAULT 0, date TEXT NOT NULL);`,
		`INSERT INTO grades(id, subject, value, weight, quarter, comment, draft, is_remark, date) VALUES(1, 'Math', 5, 1.5, 1, 'Test', 0, 0, '2026-10-10T10:00:00Z');`,
		`INSERT INTO grades(id, subject, value, weight, quarter, comment, draft, is_remark, date) VALUES(2, 'Physics', 0, 1.0, 1, 'No lab book', 0, 1, '2026-10-11T10:00:00Z');`,
		`CREATE TABLE homeworks (id INTEGER PRIMARY KEY, subject TEXT NOT NULL, task TEXT NOT NULL, due_date TEXT NOT NULL, priority INTEGER NOT NULL DEFAULT 0, done INTEGER NOT NULL DEFAULT 0, created TEXT NOT NULL);`,
		`CREATE TABLE schedule (id INTEGER PRIMARY KEY, day INTEGER NOT NULL, start_time TEXT NOT NULL, subject TEXT NOT NULL, room TEXT NOT NULL DEFAULT '', week_parity INTEGER NOT NULL DEFAULT 0);`,
		`CREATE TABLE exams (id INTEGER PRIMARY KEY, subject TEXT NOT NULL, title TEXT NOT NULL, kind TEXT NOT NULL DEFAULT 'Test', date TEXT NOT NULL, room TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '', prepared INTEGER NOT NULL DEFAULT 0, created TEXT NOT NULL);`,
		`CREATE TABLE subject_notes (subject TEXT PRIMARY KEY, teacher TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '', target_grade INTEGER NOT NULL DEFAULT 0, updated_at TEXT NOT NULL);`,
		`CREATE TABLE study_sessions (id INTEGER PRIMARY KEY, subject TEXT NOT NULL, minutes INTEGER NOT NULL, notes TEXT NOT NULL DEFAULT '', target_kind TEXT NOT NULL DEFAULT '', target_id INTEGER NOT NULL DEFAULT 0, target_title TEXT NOT NULL DEFAULT '', completed_at TEXT NOT NULL);`,
	}
	for _, q := range legacySQL {
		if _, err := rawDB.Exec(q); err != nil {
			t.Fatalf("seed legacy db: %v", err)
		}
	}
	_ = rawDB.Close()

	store, err := OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite v3 migration failed: %v", err)
	}
	defer store.Close()

	ver, err := store.schemaVersion()
	if err != nil || ver != domain.CurrentSchemaVersion {
		t.Fatalf("expected user_version=%d after migration, got %d", domain.CurrentSchemaVersion, ver)
	}

	d, err := store.Load()
	if err != nil {
		t.Fatalf("Load migrated db failed: %v", err)
	}
	if len(d.Grades) != 1 || d.Grades[0].Value != 5 {
		t.Fatalf("expected 1 numeric grade left in grades table, got %+v", d.Grades)
	}
	if len(d.Remarks) != 1 || d.Remarks[0].Subject != "Physics" || d.Remarks[0].Text != "No lab book" {
		t.Fatalf("expected legacy remark migrated into remarks table, got %+v", d.Remarks)
	}

	// Ensure subsequent Save works cleanly against the migrated DB.
	d.AddRemark("Math", 1, "New v3 remark", time.Now())
	if err := store.Save(d); err != nil {
		t.Fatalf("Save after v3 migration failed: %v", err)
	}
}

func TestPreviewImportCSVAndJSON(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONStore(filepath.Join(tmpDir, "diary.json"), "en")
	d, err := store.Load()
	if err != nil {
		t.Fatalf("load store failed: %v", err)
	}

	csvPath := filepath.Join(tmpDir, "mixed.csv")
	csvContent := "\xEF\xBB\xBFДата;Четв;Предмет;Оценка;Вес;Комментарий;Черновик\n" +
		"15.10.2026;1;Астрономия;5;1,5;Доклад;нет\n" +
		"18.10.2026;1;Астрономия;!; ;Опоздал на урок;[закрыто]\n" +
		"bad-date;1;История;9;1;Invalid;нет\n"
	if err := os.WriteFile(csvPath, []byte(csvContent), 0644); err != nil {
		t.Fatalf("write CSV: %v", err)
	}

	csvPrev, err := PreviewImport(d, csvPath)
	if err != nil {
		t.Fatalf("PreviewImport CSV failed: %v", err)
	}
	if csvPrev.Kind != ImportKindCSV || csvPrev.GradesToAdd != 1 || csvPrev.RemarksToAdd != 1 || csvPrev.SkippedRows != 1 {
		t.Fatalf("unexpected CSV preview counts: %+v", csvPrev)
	}
	if !csvPrev.CSVRemarks[0].Resolved {
		t.Fatalf("expected resolved status parsed from CSV remark row")
	}

	modified := d.Clone()
	modified.Settings.Threshold5 = 4.75
	modified.AddGrade("Economics", 5, 1.0, 2, "Case study", time.Now(), false)
	modified.AddRemark("Economics", 2, "Missed deadline", time.Now())

	jsonPath := filepath.Join(tmpDir, "import_target.json")
	if _, err := Export(modified, 0, jsonPath, false, i18n.Get("en")); err != nil {
		t.Fatalf("export JSON: %v", err)
	}

	jsonPrev, err := PreviewImport(d, jsonPath)
	if err != nil {
		t.Fatalf("PreviewImport JSON failed: %v", err)
	}
	if jsonPrev.Kind != ImportKindJSON || !jsonPrev.ThresholdsChanged || jsonPrev.NewThresholds[2] != 4.75 {
		t.Fatalf("expected threshold change detection in JSON preview: %+v", jsonPrev)
	}
	if jsonPrev.Diff.GradesDelta != 1 || jsonPrev.Diff.RemarksDelta != 1 {
		t.Fatalf("unexpected JSON preview diff: %+v", jsonPrev.Diff)
	}

	// Round-trip exported CSV containing both grades and resolved/active remarks.
	rtCSV := filepath.Join(tmpDir, "roundtrip.csv")
	if _, err := Export(modified, 0, rtCSV, false, i18n.Get("en")); err != nil {
		t.Fatalf("export roundtrip CSV: %v", err)
	}
	rtPrev, err := PreviewImport(d, rtCSV)
	if err != nil {
		t.Fatalf("PreviewImport roundtrip CSV failed: %v", err)
	}
	if rtPrev.GradesToAdd != len(modified.Grades) || rtPrev.RemarksToAdd != len(modified.Remarks) || rtPrev.SkippedRows != 0 {
		t.Fatalf("CSV round-trip mismatch: grades=%d/%d remarks=%d/%d skipped=%d",
			rtPrev.GradesToAdd, len(modified.Grades), rtPrev.RemarksToAdd, len(modified.Remarks), rtPrev.SkippedRows)
	}
}
