package providers

import (
	"context"
	"errors"
	"time"
)

const (
	StatusActive     = "active"
	StatusComingSoon = "coming_soon"

	ProviderSPB       = "spb"
	ProviderMES       = "mes"
	ProviderDnevnikRU = "dnevnikru"
	ProviderEljur     = "eljur"
	ProviderNetCity   = "netcity"
)

var (
	// ErrProviderComingSoon is returned when invoking network methods on a coming_soon placeholder provider.
	ErrProviderComingSoon = errors.New("provider integration is coming soon")
	// ErrSessionExpired indicates the portal rejected the session token (HTTP 401/403 or expired JWT).
	ErrSessionExpired = errors.New("provider session expired")
	// ErrRateLimited indicates the portal returned HTTP 429.
	ErrRateLimited = errors.New("provider rate limit exceeded")
	// ErrInvalidAuthInput indicates a pasted token / cURL command could not be parsed.
	ErrInvalidAuthInput = errors.New("could not extract session token from input")
)

// ProviderDescriptor describes a supported or planned external e-diary portal for dynamic UI rendering.
type ProviderDescriptor struct {
	ID            string            `json:"id"`
	Status        string            `json:"status"` // active | coming_soon
	PortalURL     string            `json:"portal_url"`
	LoginURL      string            `json:"login_url,omitempty"`
	SupportsESIA  bool              `json:"supports_esia,omitzero"`
	SupportsCSV   bool              `json:"supports_csv,omitzero"`
	Beta          bool              `json:"beta,omitzero"`
	Name          map[string]string `json:"name"`
	ShortName     map[string]string `json:"short_name"`
	Regions       map[string]string `json:"regions"`
	Description   map[string]string `json:"description"`
	ComingSoonMsg map[string]string `json:"coming_soon_msg,omitempty"`
}

// Session holds authentication material for one provider session (never written to diary.db).
type Session struct {
	Token     string `json:"token"`
	Cookies   string `json:"cookies,omitempty"`
	UserAgent string `json:"user_agent,omitempty"`
	ExpiresAt time.Time
}

// OnSessionUpdate is invoked whenever the portal refreshes X-JWT-Token or cookies via Set-Cookie.
type OnSessionUpdate func(updated Session)

// FetchOptions configures a profile sync fetch window.
type FetchOptions struct {
	Session         Session
	OnSessionUpdate OnSessionUpdate
	DateFrom        time.Time
	DateTo          time.Time
	Now             time.Time
}

// ExternalProfile represents a student/education profile linked to a portal account.
type ExternalProfile struct {
	ExternalID   string `json:"external_id"` // e.g. education_id
	PersonID     string `json:"person_id,omitempty"`
	FullName     string `json:"full_name"`
	School       string `json:"school,omitempty"`
	ClassName    string `json:"class_name,omitempty"`
	AcademicYear string `json:"academic_year,omitempty"`
	GroupID      string `json:"group_id,omitempty"`
}

// ExternalPeriod represents an academic period (quarter/trimester/semester).
type ExternalPeriod struct {
	ExternalID string `json:"external_id"`
	Index      int    `json:"index"` // 1..4
	Name       string `json:"name"`
	StartDate  string `json:"start_date"` // YYYY-MM-DD
	EndDate    string `json:"end_date"`   // YYYY-MM-DD
}

// ExternalSubject represents a normalized school subject from the portal.
type ExternalSubject struct {
	ExternalID string `json:"external_id"`
	Name       string `json:"name"`
	Teacher    string `json:"teacher,omitempty"`
}

// ExternalGrade represents a normalized numeric grade (NEVER an attendance mark).
type ExternalGrade struct {
	ExternalID   string  `json:"external_id"`
	SubjectID    string  `json:"subject_id"`
	SubjectName  string  `json:"subject_name"`
	Value100     int     `json:"value_100"`
	RawValue     string  `json:"raw_value"`
	Weight       float64 `json:"weight"`
	Category     string  `json:"category,omitempty"`
	TypeName     string  `json:"type_name,omitempty"`
	Comment      string  `json:"comment,omitempty"`
	Date         string  `json:"date"` // YYYY-MM-DD
	PeriodIndex  int     `json:"period_index,omitzero"`
	LessonExtID  string  `json:"lesson_ext_id,omitempty"`
	GradingScale string  `json:"grading_scale,omitempty"`
}

// ExternalHomework represents a normalized homework assignment attached to a lesson.
type ExternalHomework struct {
	ExternalID  string `json:"external_id"`
	SubjectID   string `json:"subject_id"`
	SubjectName string `json:"subject_name"`
	Task        string `json:"task"`
	DueDate     string `json:"due_date"` // YYYY-MM-DD
	Link        string `json:"link,omitempty"`
	LessonExtID string `json:"lesson_ext_id,omitempty"`
}

// ExternalLesson represents a single scheduled lesson instance on a specific calendar date.
type ExternalLesson struct {
	ExternalID   string `json:"external_id"`
	Date         string `json:"date"`       // YYYY-MM-DD
	LessonNumber int    `json:"lesson_num"` // 1..12
	StartTime    string `json:"start_time"` // HH:MM
	EndTime      string `json:"end_time"`   // HH:MM
	SubjectID    string `json:"subject_id"`
	SubjectName  string `json:"subject_name"`
	Teacher      string `json:"teacher,omitempty"`
	Room         string `json:"room,omitempty"`
	Topic        string `json:"topic,omitempty"`
	Canceled     bool   `json:"canceled,omitzero"`
}

// ExternalAttendance represents an attendance mark strictly isolated from numeric grades.
type ExternalAttendance struct {
	ExternalID  string `json:"external_id"`
	SubjectID   string `json:"subject_id"`
	SubjectName string `json:"subject_name"`
	Kind        string `json:"kind"` // absent | excused | sick | late
	RawCode     string `json:"raw_code"`
	Date        string `json:"date"` // YYYY-MM-DD
	Lessons     int    `json:"lessons"`
	Reason      string `json:"reason,omitempty"`
	PeriodIndex int    `json:"period_index,omitzero"`
}

// ExternalFinalGrade represents an official period/year/exam/final attestation grade
// strictly isolated from current weighted averages.
type ExternalFinalGrade struct {
	ExternalID  string `json:"external_id"`
	SubjectID   string `json:"subject_id"`
	SubjectName string `json:"subject_name"`
	Kind        string `json:"kind"` // period | year | exam | final
	PeriodIndex int    `json:"period_index,omitzero"`
	Value100    int    `json:"value_100"`
	RawValue    string `json:"raw_value"`
	Comment     string `json:"comment,omitempty"`
}

// ExternalRemark represents a teacher remark strictly isolated from numeric grades.
type ExternalRemark struct {
	ExternalID  string `json:"external_id"`
	SubjectID   string `json:"subject_id"`
	SubjectName string `json:"subject_name"`
	Text        string `json:"text"`
	Topic       string `json:"topic,omitempty"`
	Date        string `json:"date"` // YYYY-MM-DD
	PeriodIndex int    `json:"period_index,omitzero"`
}

// SyncBundle is the normalized output returned by any active Provider implementation.
type SyncBundle struct {
	Provider     string               `json:"provider"`
	Profile      ExternalProfile      `json:"profile"`
	AcademicYear string               `json:"academic_year"`
	PeriodMode   string               `json:"period_mode,omitempty"`
	Periods      []ExternalPeriod     `json:"periods,omitempty"`
	Subjects     []ExternalSubject    `json:"subjects,omitempty"`
	Grades       []ExternalGrade      `json:"grades,omitempty"`
	FinalGrades  []ExternalFinalGrade `json:"final_grades,omitempty"`
	Homeworks    []ExternalHomework   `json:"homeworks,omitempty"`
	Lessons      []ExternalLesson     `json:"lessons,omitempty"`
	Attendance   []ExternalAttendance `json:"attendance,omitempty"`
	Remarks      []ExternalRemark     `json:"remarks,omitempty"`
	FetchedAt    time.Time            `json:"fetched_at"`
	DateFrom     string               `json:"date_from,omitempty"`
	DateTo       string               `json:"date_to,omitempty"`
}

// AnonymizedDumper is optionally implemented by active providers to export PII-scrubbed API JSON.
type AnonymizedDumper interface {
	DumpAnonymized(ctx context.Context, profile ExternalProfile, opts FetchOptions) (map[string]any, error)
}

// Provider defines the uniform contract for external Russian e-diary integrations.
type Provider interface {
	Descriptor() ProviderDescriptor
	ListProfiles(ctx context.Context, sess Session, onUpdate OnSessionUpdate) ([]ExternalProfile, error)
	FetchBundle(ctx context.Context, profile ExternalProfile, opts FetchOptions) (SyncBundle, error)
}
