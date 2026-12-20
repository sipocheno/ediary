package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/domain"
	"ediary/internal/storage"
	"ediary/internal/tui"
)

func TestCLIReadOnlyErrorsOnMissingAndYearHasNoSideEffect(t *testing.T) {
	dir := t.TempDir()
	missingDB := filepath.Join(dir, "missing.db")

	var out, errBuf bytes.Buffer
	app := newCLIApp(&out, &errBuf)
	app.now = func() time.Time { return time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local) }

	// 1. Read-only -summary on missing file must fail and NOT create a DB file.
	if code := app.run([]string{"-file", missingDB, "-summary"}); code == 0 {
		t.Fatalf("expected non-zero exit code for -summary on missing file")
	}
	if storage.FileExists(missingDB) {
		t.Fatalf("-summary must never create a missing database file")
	}

	// 2. -backup on missing file must also fail without creating a DB.
	errBuf.Reset()
	if code := app.run([]string{"-file", missingDB, "-backup"}); code == 0 || storage.FileExists(missingDB) {
		t.Fatalf("-backup on missing file should fail without creating DB")
	}

	// 3. Create DB via -quick-grade (active year = 2026/2027), then log a grade into archive year 2025/2026.
	dbPath := filepath.Join(dir, "diary.db")
	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-quick-grade", "Math:5:2:@test Unit test"}); code != 0 {
		t.Fatalf("quick-grade failed: %s", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-year", "2025/2026", "-period", "4", "-quick-grade", "History:4:1:Old mark"}); code != 0 {
		t.Fatalf("quick-grade in archive year failed: %s", errBuf.String())
	}

	// Stored Settings.ActiveYear must still be 2026/2027 (no permanent switch side effect).
	ro, err := storage.OpenReadOnly(dbPath)
	if err != nil {
		t.Fatalf("OpenReadOnly failed: %v", err)
	}
	loaded, err := ro.Load()
	_ = ro.Close()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.ActiveYear() != "2026/2027" {
		t.Fatalf("-year flag mutated stored ActiveYear: got %q want 2026/2027", loaded.ActiveYear())
	}

	// 4. Invalid -period must return non-zero exit code in both read-only and write modes.
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-period", "9", "-summary"}); code == 0 {
		t.Fatalf("expected invalid -period 9 to fail in -summary")
	}
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-period", "9", "-quick-grade", "Math:5"}); code == 0 {
		t.Fatalf("expected invalid -period 9 to fail in -quick-grade")
	}

	// 5. Combined flags (-export + -summary, and -quick-grade + -summary + -backup) all execute.
	csvPath := filepath.Join(dir, "export.csv")
	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-year", "2025/2026", "-export", csvPath, "-summary"}); code != 0 {
		t.Fatalf("combined -export -summary failed: %s", errBuf.String())
	}
	if !storage.FileExists(csvPath) || !strings.Contains(out.String(), "History") {
		t.Fatalf("combined -export -summary missed output: %s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-year", "2025/2026", "-import-csv", csvPath, "-skip-duplicates"}); code != 0 {
		t.Fatalf("-import-csv failed: %s", errBuf.String())
	}
	if !strings.Contains(out.String(), "Imported 0") || !strings.Contains(out.String(), "duplicates") {
		t.Fatalf("expected 0 imported and duplicates skipped, got: %s", out.String())
	}
}

func TestCLIRestoreCorruptedAndMissingDatabase(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "diary.db")

	var out, errBuf bytes.Buffer
	app := newCLIApp(&out, &errBuf)
	app.now = func() time.Time { return time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local) }

	// Seed a DB with a known owner & grade, then back it up.
	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	d := domain.NewEmptyDiary("BackupOwner", domain.DefaultSettings(app.now()), domain.DefaultYearConfig("2026/2027"), app.now())
	d.AddGrade(domain.GradeInput{Subject: "Biology", Value: 5, Weight: 1, Period: 2, Date: app.now()}, app.now())
	if err := st.Save(d); err != nil {
		_ = st.Close()
		t.Fatalf("Save: %v", err)
	}
	bkPath, err := st.Backup()
	_ = st.Close()
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}

	// 1. Corrupt the live DB and restore via CLI -restore.
	if err := os.WriteFile(dbPath, []byte("CORRUPTED_HEADER_BYTES"), 0600); err != nil {
		t.Fatalf("corrupt db: %v", err)
	}
	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-restore", bkPath}); code != 0 {
		t.Fatalf("-restore on corrupted DB failed: %s", errBuf.String())
	}

	ro, err := storage.OpenReadOnly(dbPath)
	if err != nil {
		t.Fatalf("OpenReadOnly after restore: %v", err)
	}
	restored, err := ro.Load()
	_ = ro.Close()
	if err != nil || restored.Owner != "BackupOwner" || len(restored.Grades) != 1 {
		t.Fatalf("unexpected restored diary: owner=%q grades=%d err=%v", restored.Owner, len(restored.Grades), err)
	}

	// 2. Restore into a brand-new missing path must NOT create a spurious backup of demo data.
	freshPath := filepath.Join(dir, "fresh.db")
	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", freshPath, "-restore", bkPath}); code != 0 {
		t.Fatalf("-restore to missing path failed: %s", errBuf.String())
	}
	bks, _ := storage.ListBackups(freshPath)
	if len(bks) != 0 {
		t.Fatalf("expected 0 safety backups when restoring into missing file, got %d", len(bks))
	}
}

func TestCLISessionOverridesPassedCleanlyToInteractiveTUI(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "diary.db")
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)

	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	d.AddAcademicYear("2025/2026", false, now)
	if err := st.Save(d); err != nil {
		_ = st.Close()
		t.Fatalf("Save: %v", err)
	}
	_ = st.Close()

	var out, errBuf bytes.Buffer
	app := newCLIApp(&out, &errBuf)
	app.now = func() time.Time { return now }
	launched := false
	app.launchTUI = func(loaded *domain.Diary, store storage.Store, reg *tui.ThemeRegistry, opts []tui.ModelOption) error {
		launched = true
		// Stored diary loaded from DB must still hold "2026/2027" & "en" prior to session opts.
		if loaded.Settings.ActiveYear != "2026/2027" || loaded.Settings.Language != "en" {
			t.Fatalf("expected untouched stored preferences before TUI opts, got year=%q lang=%q",
				loaded.Settings.ActiveYear, loaded.Settings.Language)
		}
		allOpts := append([]tui.ModelOption{tui.WithThemeRegistry(reg), tui.WithNowFunc(func() time.Time { return now })}, opts...)
		model := tui.NewModel(loaded, store, allOpts...)
		if !strings.Contains(model.View().Content, "2025/2026") || !strings.Contains(model.View().Content, "RU") {
			t.Fatalf("expected session -year/-lang overrides active inside TUI view")
		}
		return nil
	}

	if code := app.run([]string{"-file", dbPath, "-year", "2025/2026", "-lang", "ru"}); code != 0 || !launched {
		t.Fatalf("interactive CLI launch failed: code=%d launched=%v stderr=%s", code, launched, errBuf.String())
	}
}

func TestParseQuickGradeScalesColonsCategoriesAndFlags(t *testing.T) {
	tests := []struct {
		name      string
		spec      string
		scale     string
		wantSubj  string
		wantVal   int
		wantW     float64
		wantCat   string
		wantComm  string
		wantDraft bool
		wantRem   bool
		wantErr   bool
	}{
		{
			name:     "comment with time colon",
			spec:     "Math:5:1:Time 12:30",
			scale:    domain.Scale5,
			wantSubj: "Math", wantVal: 5, wantW: 1.0, wantComm: "Time 12:30",
		},
		{
			name:     "category auto-weight when weight blank",
			spec:     "Math:5::@test Unit 12:30:draft",
			scale:    domain.Scale5,
			wantSubj: "Math", wantVal: 5, wantW: 2.0, wantCat: domain.GradeCatTest, wantComm: "Unit 12:30", wantDraft: true,
		},
		{
			name:     "100-point scale with percentage sign",
			spec:     "CS:95%::@exam Final",
			scale:    domain.Scale100,
			wantSubj: "CS", wantVal: 95, wantW: 3.0, wantCat: domain.GradeCatExam, wantComm: "Final",
		},
		{
			name:     "GPA4 letter grade",
			spec:     "Physics:A:2:Midterm",
			scale:    domain.ScaleGPA4,
			wantSubj: "Physics", wantVal: 4, wantW: 2.0, wantComm: "Midterm",
		},
		{
			name:     "comment with ratio colon not misread as draft 1",
			spec:     "Physics:4:1:Ratio 2:1",
			scale:    domain.Scale5,
			wantSubj: "Physics", wantVal: 4, wantW: 1.0, wantComm: "Ratio 2:1",
		},
		{
			name:     "remark preserves colons",
			spec:     "Physics:!:Late at 08:45: bring signed note",
			scale:    domain.Scale5,
			wantSubj: "Physics", wantVal: 0, wantW: 1.0, wantComm: "Late at 08:45: bring signed note", wantRem: true,
		},
		{
			name:    "remark without text fails",
			spec:    "Physics:!:",
			scale:   domain.Scale5,
			wantErr: true,
		},
		{
			name:    "invalid grade on 5-point scale fails",
			spec:    "Math:7:1",
			scale:   domain.Scale5,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			subj, val, w, cat, comm, draft, isRem, err := parseQuickGrade(tc.spec, tc.scale)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got nil", tc.spec)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.spec, err)
			}
			if subj != tc.wantSubj || val != tc.wantVal || w != tc.wantW || cat != tc.wantCat ||
				comm != tc.wantComm || draft != tc.wantDraft || isRem != tc.wantRem {
				t.Fatalf("parseQuickGrade(%q) mismatch", tc.spec)
			}
		})
	}
}

func TestParseLogStudyAttendanceAndCompletion(t *testing.T) {
	subj, mins, notes, err := parseLogStudy("Mathematics:45:Part 1: integrals")
	if err != nil || subj != "Mathematics" || mins != 45 || notes != "Part 1: integrals" {
		t.Fatalf("unexpected parseLogStudy result: %q %d %q err=%v", subj, mins, notes, err)
	}

	aSubj, kind, lessons, reason, err := parseLogAttendance("Physics:sick:2:Flu note 10:00")
	if err != nil || aSubj != "Physics" || kind != domain.AttendSick || lessons != 2 || reason != "Flu note 10:00" {
		t.Fatalf("unexpected parseLogAttendance result: %q %q %d %q err=%v", aSubj, kind, lessons, reason, err)
	}

	for _, sh := range []string{"bash", "zsh", "fish"} {
		out, err := generateCompletion(sh)
		if err != nil {
			t.Fatalf("generateCompletion(%q) failed: %v", sh, err)
		}
		for _, flagName := range []string{"ediary", "period", "freeze-period", "year", "skip-duplicates", "log-attendance", "completion"} {
			if !strings.Contains(out, flagName) {
				t.Fatalf("completion script for %q missing %q", sh, flagName)
			}
		}
	}
	if _, err := generateCompletion("tcsh"); err == nil {
		t.Fatalf("expected error for unsupported shell")
	}
}
