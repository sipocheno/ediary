package domain

import (
	"slices"
	"strings"
	"time"
)

// Academic mode constants (per profile).
const (
	AcademicModeSchool     = "school"
	AcademicModeUniversity = "university"
)

// University attestation types.
const (
	AttestExam       = "exam"
	AttestCredit     = "credit"
	AttestDiffCredit = "diff_credit"
)

// CourseCheckpoint represents one university BRS control point (module, lab, colloquium, quiz, etc.).
type CourseCheckpoint struct {
	ID         int       `json:"id"`
	Title      string    `json:"title"`
	Kind       string    `json:"kind"` // "module" | "lab" | "colloquium" | "quiz" | "hw" | "exam"
	Points     float64   `json:"points"`
	MaxPoints  float64   `json:"max_points"`
	DueDate    string    `json:"due_date,omitempty"`
	Completed  bool      `json:"completed,omitzero"`
	IsRetake   bool      `json:"is_retake,omitzero"`
	RetakeDate string    `json:"retake_date,omitempty"`
	Notes      string    `json:"notes,omitempty"`
	UpdatedAt  time.Time `json:"updated_at,omitzero"`
}

// UniversitySubjectSummary summarizes a university discipline under the 100-point BRS model.
type UniversitySubjectSummary struct {
	SubjectID       int     `json:"subject_id"`
	Subject         string  `json:"subject"`
	AttestationType string  `json:"attestation_type"` // exam | credit | diff_credit
	Credits         float64 `json:"credits,omitzero"`
	EarnedPoints    float64 `json:"earned_points"`
	MaxPoints       float64 `json:"max_points"`
	PossiblePoints  float64 `json:"possible_points"`
	PassThreshold   float64 `json:"pass_threshold"`
	GoodThreshold   float64 `json:"good_threshold"`
	ExcThreshold    float64 `json:"excellent_threshold"`
	NormalizedPct   float64 `json:"normalized_pct"`
	AdmissionPct    float64 `json:"admission_pct"`
	Admitted        bool    `json:"admitted"`
	ResultLabel     string  `json:"result_label"` // "5", "4", "3", "2", "pass", "fail"
	RetakesCount    int     `json:"retakes_count"`
	SessionDate     string  `json:"session_date,omitempty"`
	SessionRoom     string  `json:"session_room,omitempty"`
	CheckpointsDone int     `json:"checkpoints_done"`
	CheckpointsAll  int     `json:"checkpoints_total"`
}

// NormalizeAcademicMode returns "university" or "school" (default).
func NormalizeAcademicMode(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case AcademicModeUniversity, "uni", "college", "vu", "вуз":
		return AcademicModeUniversity
	default:
		return AcademicModeSchool
	}
}

// NormalizeAttestationType returns "exam", "credit", or "diff_credit".
func NormalizeAttestationType(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case AttestCredit, "pass", "зачет", "зачёт":
		return AttestCredit
	case AttestDiffCredit, "diff", "дифзачет", "дифзачёт", "дифференцированный зачет":
		return AttestDiffCredit
	default:
		return AttestExam
	}
}

// DefaultBRSThresholds returns standard Russian university 100-point BRS conversion cutoffs (60/75/90).
func DefaultBRSThresholds() (pass, good, excellent float64) {
	return 60, 75, 90
}

// EvaluateBRS evaluates earned points against a discipline's BRS thresholds and attestation type.
func EvaluateBRS(s Subject) UniversitySubjectSummary {
	att := NormalizeAttestationType(s.AttestationType)
	maxPts := s.MaxPoints
	if maxPts <= 0 {
		maxPts = 100
	}
	pass, good, exc := s.BRSPass, s.BRSGood, s.BRSExcellent
	if pass <= 0 || good <= pass || exc <= good {
		pass, good, exc = DefaultBRSThresholds()
	}

	var earned, possible float64
	done := 0
	for _, cp := range s.Checkpoints {
		if cp.MaxPoints > 0 {
			possible += cp.MaxPoints
		}
		if cp.Completed || cp.Points > 0 {
			earned += cp.Points
			done++
		}
	}

	pct := 0.0
	if maxPts > 0 {
		pct = (earned / maxPts) * 100
		if pct > 100 {
			pct = 100
		}
	}
	admPct := 0.0
	if pass > 0 {
		admPct = (earned / pass) * 100
		if admPct > 100 {
			admPct = 100
		}
	}

	admitted := earned >= pass
	result := "2"
	if att == AttestCredit {
		if admitted {
			result = "pass"
		} else {
			result = "fail"
		}
	} else {
		switch {
		case earned >= exc:
			result = "5"
		case earned >= good:
			result = "4"
		case earned >= pass:
			result = "3"
		default:
			result = "2"
		}
	}

	return UniversitySubjectSummary{
		SubjectID:       s.ID,
		Subject:         s.Name,
		AttestationType: att,
		Credits:         s.Credits,
		EarnedPoints:    earned,
		MaxPoints:       maxPts,
		PossiblePoints:  possible,
		PassThreshold:   pass,
		GoodThreshold:   good,
		ExcThreshold:    exc,
		NormalizedPct:   pct,
		AdmissionPct:    admPct,
		Admitted:        admitted,
		ResultLabel:     result,
		RetakesCount:    s.RetakesCount,
		SessionDate:     s.SessionDate,
		SessionRoom:     s.SessionRoom,
		CheckpointsDone: done,
		CheckpointsAll:  len(s.Checkpoints),
	}
}

// ComputeUniversityOverview computes BRS summaries for all subjects in the active academic year,
// sorted with session exams/credits first by SessionDate, then alphabetically.
func ComputeUniversityOverview(d *Diary) []UniversitySubjectSummary {
	if d == nil {
		return nil
	}
	year := d.ActiveYear()
	out := make([]UniversitySubjectSummary, 0, len(d.Subjects))
	for _, s := range d.Subjects {
		if s.AcademicYear != year {
			continue
		}
		out = append(out, EvaluateBRS(s))
	}
	slices.SortFunc(out, func(a, b UniversitySubjectSummary) int {
		if a.SessionDate != "" && b.SessionDate == "" {
			return -1
		}
		if a.SessionDate == "" && b.SessionDate != "" {
			return 1
		}
		if a.SessionDate != b.SessionDate {
			return strings.Compare(a.SessionDate, b.SessionDate)
		}
		return strings.Compare(strings.ToLower(a.Subject), strings.ToLower(b.Subject))
	})
	return out
}
