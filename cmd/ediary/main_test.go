package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/domain"
	"ediary/internal/storage"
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

	// 4. Read-only -summary with -year 2025/2026 renders History from 2025/2026 cleanly.
	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-year", "2025/2026", "-summary"}); code != 0 {
		t.Fatalf("-summary failed: %s", errBuf.String())
	}
	if !strings.Contains(out.String(), "2025/2026") || !strings.Contains(out.String(), "History") {
		t.Fatalf("unexpected -summary output for 2025/2026:\n%s", out.String())
	}

	// 5. Export CSV + re-import with -skip-duplicates skips existing entries.
	csvPath := filepath.Join(dir, "export.csv")
	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-export", csvPath}); code != 0 {
		t.Fatalf("-export failed: %s", errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-import-csv", csvPath, "-skip-duplicates"}); code != 0 {
		t.Fatalf("-import-csv failed: %s", errBuf.String())
	}
	if !strings.Contains(out.String(), "Imported 0") || !strings.Contains(out.String(), "duplicates") {
		t.Fatalf("expected 0 imported and duplicates skipped, got: %s", out.String())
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
