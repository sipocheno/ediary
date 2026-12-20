package bot

import (
	"slices"
	"sync"
	"time"
)

const sessionTTL = 15 * time.Minute

type inputKind int

const (
	inputNone inputKind = iota
	inputGradeSubj
	inputGradeVal
	inputGradeComment
	inputLessonTime
	inputLessonRoom
	inputLessonSubj
	inputHWSubj
	inputHWDue
	inputHWTask
	inputSubtaskTitle
	inputRemSubj
	inputRemText
	inputAttSubj
	inputAttReason
)

type gradeWizardDraft struct {
	subject  string
	value    int
	hasValue bool
	weight   float64
	category string
	period   int
	draft    bool
	comment  string
}

type lessonWizardDraft struct {
	editID    int // 0 = adding new lesson, >0 = editing existing lesson
	day       int
	startTime string
	subject   string
	room      string
	parity    int
}

type hwWizardDraft struct {
	subject     string
	dueDate     string
	task        string
	priority    bool
	recurrence  string
	subtaskHWID int
}

type remWizardDraft struct {
	subject string
}

type attWizardDraft struct {
	subject string
	kind    string
	lessons int
}

type chatSession struct {
	updatedAt     time.Time
	menuMessageID int
	subjects      []string

	period        int
	includeDrafts bool
	schedDay      int
	schedParity   int
	gradesPage    int
	hwPage        int
	examsPage     int
	subjPage      int

	awaiting inputKind
	grade    gradeWizardDraft
	lesson   lessonWizardDraft
	hw       hwWizardDraft
	rem      remWizardDraft
	att      attWizardDraft
}

func (s *chatSession) clearInput() {
	s.awaiting = inputNone
}

func (s *chatSession) setSubjects(subjs []string) {
	s.subjects = slices.Clone(subjs)
}

func (s *chatSession) subjectAt(idx int) (string, bool) {
	if idx < 0 || idx >= len(s.subjects) {
		return "", false
	}
	return s.subjects[idx], true
}

func (s *chatSession) ensureSubjectIndex(name string) int {
	for i, existing := range s.subjects {
		if existing == name {
			return i
		}
	}
	s.subjects = append(s.subjects, name)
	return len(s.subjects) - 1
}

type sessionStore struct {
	mu       sync.Mutex
	sessions map[int64]*chatSession
	nowFn    func() time.Time
}

func newSessionStore(nowFn func() time.Time) *sessionStore {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &sessionStore{
		sessions: make(map[int64]*chatSession),
		nowFn:    nowFn,
	}
}

func (st *sessionStore) pruneLocked(now time.Time) {
	for chatID, s := range st.sessions {
		if now.Sub(s.updatedAt) > sessionTTL {
			delete(st.sessions, chatID)
		}
	}
}

// Get retrieves or initializes a chatSession, pruning expired entries automatically.
func (st *sessionStore) Get(chatID int64) (*chatSession, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.nowFn()
	st.pruneLocked(now)

	s, existed := st.sessions[chatID]
	if !existed {
		todayDay := int(now.In(time.Local).Weekday()) - 1
		if todayDay < 0 || todayDay > 5 {
			todayDay = 0
		}
		s = &chatSession{
			updatedAt: now,
			schedDay:  todayDay,
		}
		st.sessions[chatID] = s
	} else {
		s.updatedAt = now
	}
	return s, existed
}

// Delete removes the session for chatID (e.g. on /unpair).
func (st *sessionStore) Delete(chatID int64) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.sessions, chatID)
}
