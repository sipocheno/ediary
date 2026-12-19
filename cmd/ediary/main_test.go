package main

import "testing"

func TestParseQuickGradeColonsAndFlags(t *testing.T) {
	tests := []struct {
		name      string
		spec      string
		wantSubj  string
		wantVal   int
		wantW     float64
		wantComm  string
		wantDraft bool
		wantRem   bool
		wantErr   bool
	}{
		{
			name:     "comment with time colon",
			spec:     "Math:5:1:Time 12:30",
			wantSubj: "Math", wantVal: 5, wantW: 1.0, wantComm: "Time 12:30",
		},
		{
			name:     "comment with time colon and draft flag",
			spec:     "Math:5:1.5:Time 12:30:draft",
			wantSubj: "Math", wantVal: 5, wantW: 1.5, wantComm: "Time 12:30", wantDraft: true,
		},
		{
			name:     "comment with ratio colon not misread as draft 1",
			spec:     "Physics:4:1:Ratio 2:1",
			wantSubj: "Physics", wantVal: 4, wantW: 1.0, wantComm: "Ratio 2:1",
		},
		{
			name:     "empty comment with numeric draft flag",
			spec:     "Physics:5:2::1",
			wantSubj: "Physics", wantVal: 5, wantW: 2.0, wantComm: "", wantDraft: true,
		},
		{
			name:     "russian draft flag with colons in comment",
			spec:     "Алгебра:5:1,5:Работа 09:00:черновик",
			wantSubj: "Алгебра", wantVal: 5, wantW: 1.5, wantComm: "Работа 09:00", wantDraft: true,
		},
		{
			name:     "explicit false draft flag stripped",
			spec:     "Math:4:1:Quiz 10:15:no",
			wantSubj: "Math", wantVal: 4, wantW: 1.0, wantComm: "Quiz 10:15", wantDraft: false,
		},
		{
			name:     "remark preserves colons",
			spec:     "Physics:!:Late at 08:45: bring signed note",
			wantSubj: "Physics", wantVal: 0, wantW: 1.0, wantComm: "Late at 08:45: bring signed note", wantRem: true,
		},
		{
			name:    "remark without text fails",
			spec:    "Physics:!:",
			wantErr: true,
		},
		{
			name:    "invalid grade fails",
			spec:    "Math:7:1",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			subj, val, w, comm, draft, isRem, err := parseQuickGrade(tc.spec)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got nil", tc.spec)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.spec, err)
			}
			if subj != tc.wantSubj || val != tc.wantVal || w != tc.wantW ||
				comm != tc.wantComm || draft != tc.wantDraft || isRem != tc.wantRem {
				t.Fatalf("parseQuickGrade(%q) = (%q, %d, %.2f, %q, draft=%v, rem=%v), want (%q, %d, %.2f, %q, draft=%v, rem=%v)",
					tc.spec, subj, val, w, comm, draft, isRem,
					tc.wantSubj, tc.wantVal, tc.wantW, tc.wantComm, tc.wantDraft, tc.wantRem)
			}
		})
	}
}

func TestParseLogStudy(t *testing.T) {
	subj, mins, notes, err := parseLogStudy("Mathematics:45:Part 1: integrals")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if subj != "Mathematics" || mins != 45 || notes != "Part 1: integrals" {
		t.Fatalf("unexpected parseLogStudy result: %q %d %q", subj, mins, notes)
	}

	if _, _, _, err := parseLogStudy("Math:0"); err == nil {
		t.Fatalf("expected error for 0 minutes")
	}
}
