package main

import (
	"strings"
	"testing"

	"ediary/internal/domain"
)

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
			name:     "comment with time colon and draft flag",
			spec:     "Math:5:1.5:Time 12:30:draft",
			scale:    domain.Scale5,
			wantSubj: "Math", wantVal: 5, wantW: 1.5, wantComm: "Time 12:30", wantDraft: true,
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
			name:     "empty comment with numeric draft flag",
			spec:     "Physics:5:2::1",
			scale:    domain.Scale5,
			wantSubj: "Physics", wantVal: 5, wantW: 2.0, wantComm: "", wantDraft: true,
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
				t.Fatalf("parseQuickGrade(%q) = (%q, %d, %.2f, cat=%q, %q, draft=%v, rem=%v), want (%q, %d, %.2f, cat=%q, %q, draft=%v, rem=%v)",
					tc.spec, subj, val, w, cat, comm, draft, isRem,
					tc.wantSubj, tc.wantVal, tc.wantW, tc.wantCat, tc.wantComm, tc.wantDraft, tc.wantRem)
			}
		})
	}
}

func TestParseLogStudyAndAttendance(t *testing.T) {
	subj, mins, notes, err := parseLogStudy("Mathematics:45:Part 1: integrals")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if subj != "Mathematics" || mins != 45 || notes != "Part 1: integrals" {
		t.Fatalf("unexpected parseLogStudy result: %q %d %q", subj, mins, notes)
	}

	aSubj, kind, lessons, reason, err := parseLogAttendance("Physics:sick:2:Flu note 10:00")
	if err != nil {
		t.Fatalf("unexpected parseLogAttendance error: %v", err)
	}
	if aSubj != "Physics" || kind != domain.AttendSick || lessons != 2 || reason != "Flu note 10:00" {
		t.Fatalf("unexpected parseLogAttendance result: %q %q %d %q", aSubj, kind, lessons, reason)
	}

	if _, _, _, _, err := parseLogAttendance("Physics:unknown:1"); err == nil {
		t.Fatalf("expected error for unknown attendance kind")
	}
	if _, _, _, _, err := parseLogAttendance("Physics:absent:20"); err == nil {
		t.Fatalf("expected error for lessons > 10")
	}
}

func TestGenerateCompletionShells(t *testing.T) {
	for _, sh := range []string{"bash", "zsh", "fish"} {
		out, err := generateCompletion(sh)
		if err != nil {
			t.Fatalf("generateCompletion(%q) failed: %v", sh, err)
		}
		for _, flagName := range []string{"ediary", "period", "freeze-period", "year", "skip-duplicates", "log-attendance", "completion"} {
			if !strings.Contains(out, flagName) {
				t.Fatalf("completion script for %q missing %q:\n%s", sh, flagName, out)
			}
		}
	}
	if _, err := generateCompletion("tcsh"); err == nil {
		t.Fatalf("expected error for unsupported shell")
	}
}
