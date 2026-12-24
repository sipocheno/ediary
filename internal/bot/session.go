package bot

import (
	"sync"
	"time"

	"ediary/internal/domain"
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
	inputExamSubj
	inputExamDate
	inputExamTitle
	inputRemSubj
	inputRemText
	inputAttSubj
	inputAttReason
)

type gradeWizardDraft struct {
	subject  string
	value100 int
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

type examWizardDraft struct {
	subject string
	date    string
	kind    string
}

type remWizardDraft struct {
	subject string
}

type attWizardDraft struct {
	subject string
	kind    string
	lessons int
}

type calcDraft struct {
	subjectID int
	simGrades []domain.SimulatedGrade
}

type reviewDraft struct {
	cardID      int
	revealed    bool
	cram        bool
	cramSubject string
	cramQueue   []int
}

type chatSession struct {
	updatedAt     time.Time
	menuMessageID int

	period        int
	includeDrafts bool
	schedDay      int
	schedDate     string // YYYY-MM-DD of last schedDay refresh (Bug #21 fix)
	schedParity   int
	gradesPage    int
	hwPage        int
	examsPage     int
	subjPage      int

	awaiting  inputKind
	grade     gradeWizardDraft
	lesson    lessonWizardDraft
	hw        hwWizardDraft
	exam      examWizardDraft
	rem       remWizardDraft
	att       attWizardDraft
	calc      calcDraft
	review    reviewDraft
	batchText string
}

func (s *chatSession) clearInput() {
	s.awaiting = inputNone
}

func currentWeekdayIdx(now time.Time) int {
	todayDay := int(now.Weekday()) - 1
	if todayDay < 0 || todayDay >= domain.WeekdayCount {
		return 0
	}
	return todayDay
}

// syncDate resets schedDay to the new calendar day whenever midnight passes in the configured timezone.
func (s *chatSession) syncDate(now time.Time) {
	todayKey := now.Format("2006-01-02")
	if s.schedDate != todayKey {
		s.schedDate = todayKey
		s.schedDay = currentWeekdayIdx(now)
	}
}

// Get retrieves or initializes a chatSession, pruning expired entries and rolling schedDay past midnight.
func (st *sessionStore) Get(chatID int64) (*chatSession, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.nowFn()
	st.pruneLocked(now)

	s, existed := st.sessions[chatID]
	if !existed {
		s = &chatSession{
			updatedAt: now,
			schedDay:  currentWeekdayIdx(now),
			schedDate: now.Format("2006-01-02"),
		}
		st.sessions[chatID] = s
	} else {
		s.updatedAt = now
		s.syncDate(now)
	}
	return s, existed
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

// Delete removes the session for chatID (e.g. on /unpair).
func (st *sessionStore) Delete(chatID int64) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.sessions, chatID)
}
