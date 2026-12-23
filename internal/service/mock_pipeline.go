package service

import (
	"fmt"
	"strings"
	"time"

	"ediary/internal/domain"
)

// CompleteMockRunRequest describes the end-to-end completion of a practice exam attempt.
type CompleteMockRunRequest struct {
	TrackID     int                  `json:"track_id"`
	Date        string               `json:"date"`
	RawScore    int                  `json:"raw_score"`
	ScaledScore int                  `json:"scaled_score"`
	DurationMin int                  `json:"duration_min"`
	DurationSec int                  `json:"duration_sec"`
	Notes       string               `json:"notes"`
	Mistakes    []domain.MockMistake `json:"mistakes"`
	CreateCards bool                 `json:"create_cards"`
	LogFocus    bool                 `json:"log_focus"`
}

// CompleteMockRunResult summarizes all side effects applied by CompleteMockRun.
type CompleteMockRunResult struct {
	Track           domain.ExamPrepTrack `json:"track"`
	Mock            domain.MockAttempt   `json:"mock"`
	CreatedCards    int                  `json:"created_cards"`
	SkippedDupCards int                  `json:"skipped_dup_cards"`
	DemotedTopics   int                  `json:"demoted_topics"`
	FocusLogged     bool                 `json:"focus_logged"`
	FocusMinutes    int                  `json:"focus_minutes"`
	FocusSessionID  int                  `json:"focus_session_id,omitzero"`
}

// CompleteMockRun executes the full "Mock → Mistakes → SM-2 → Topic Matrix → Focus" pipeline:
//  1. Records the mock attempt in ExamPrepTrack (scoped to d.ActiveYear()).
//  2. Demotes any mastered ([✓]) topic referenced by a mistake back to in-progress ([~]).
//  3. Optionally creates deduplicated SM-2 ReviewCards linked to ExamTrackID / TopicID / SourceMockID.
//  4. Optionally logs the mock duration into the Focus session journal using now's location.
func CompleteMockRun(d *domain.Diary, req CompleteMockRunRequest, now time.Time) (CompleteMockRunResult, error) {
	if d == nil {
		return CompleteMockRunResult{}, fmt.Errorf("%w: diary is nil", ErrInvalidInput)
	}
	now = resolveNow(now)
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	localNow := now.In(loc)

	trackIdx := -1
	activeYear := d.ActiveYear()
	for i := range d.ExamPrepTracks {
		if d.ExamPrepTracks[i].ID == req.TrackID && d.ExamPrepTracks[i].AcademicYear == activeYear {
			trackIdx = i
			break
		}
	}
	if trackIdx < 0 {
		return CompleteMockRunResult{}, ErrNotFound
	}

	track := &d.ExamPrepTracks[trackIdx]
	if req.ScaledScore < 0 || req.ScaledScore > track.MaxScore {
		return CompleteMockRunResult{}, fmt.Errorf("%w: scaled_score must be 0..%d", ErrInvalidInput, track.MaxScore)
	}
	if req.RawScore < 0 {
		req.RawScore = 0
	}

	dateStr := strings.TrimSpace(req.Date)
	if dateStr == "" {
		dateStr = localNow.Format("2006-01-02")
	} else if _, err := time.ParseInLocation("2006-01-02", dateStr, loc); err != nil {
		return CompleteMockRunResult{}, fmt.Errorf("%w: date must be YYYY-MM-DD", ErrInvalidInput)
	}

	durSec := max(0, min(36000, req.DurationSec))
	durMin := max(0, min(600, req.DurationMin))
	if durMin == 0 && durSec > 0 {
		durMin = min(600, (durSec+59)/60)
	}

	// Build topic lookups for linking mistakes and demoting mastered topics.
	topicIdxByID := make(map[int]int, len(track.Topics))
	topicIdxByTitle := make(map[string]int, len(track.Topics))
	for i, tp := range track.Topics {
		topicIdxByID[tp.ID] = i
		topicIdxByTitle[strings.ToLower(strings.TrimSpace(tp.Title))] = i
	}

	cleanMistakes := make([]domain.MockMistake, 0, len(req.Mistakes))
	demotedSet := make(map[int]struct{})
	for _, raw := range req.Mistakes {
		ms := domain.MockMistake{
			TopicID:     raw.TopicID,
			TopicTitle:  strings.TrimSpace(raw.TopicTitle),
			Note:        strings.TrimSpace(raw.Note),
			CardCreated: raw.CardCreated,
		}
		if ms.TopicID > 0 {
			if ti, ok := topicIdxByID[ms.TopicID]; ok {
				if ms.TopicTitle == "" {
					ms.TopicTitle = track.Topics[ti].Title
				}
			} else {
				ms.TopicID = 0
			}
		} else if ms.TopicTitle != "" {
			if ti, ok := topicIdxByTitle[strings.ToLower(ms.TopicTitle)]; ok {
				ms.TopicID = track.Topics[ti].ID
				ms.TopicTitle = track.Topics[ti].Title
			}
		}
		if ms.TopicID == 0 && ms.TopicTitle == "" && ms.Note == "" {
			continue
		}
		if ms.TopicID > 0 {
			if ti, ok := topicIdxByID[ms.TopicID]; ok {
				if domain.NormalizeTopicStatus(track.Topics[ti].Status) == domain.TopicStatusMastered {
					track.Topics[ti].Status = domain.TopicStatusProgress
					demotedSet[ms.TopicID] = struct{}{}
				}
			}
		}
		cleanMistakes = append(cleanMistakes, ms)
	}

	mockID, ok := d.AddMockAttempt(req.TrackID, domain.MockAttemptInput{
		Date:        dateStr,
		RawScore:    req.RawScore,
		ScaledScore: req.ScaledScore,
		DurationMin: durMin,
		DurationSec: durSec,
		Notes:       req.Notes,
		Mistakes:    cleanMistakes,
	}, localNow)
	if !ok {
		return CompleteMockRunResult{}, ErrNotFound
	}

	// Refresh pointer after AddMockAttempt may have reallocated slices (same slice header, re-index safely).
	for i := range d.ExamPrepTracks {
		if d.ExamPrepTracks[i].ID == req.TrackID {
			trackIdx = i
			break
		}
	}
	track = &d.ExamPrepTracks[trackIdx]
	mockIdx := -1
	for i := range track.Mocks {
		if track.Mocks[i].ID == mockID {
			mockIdx = i
			break
		}
	}

	res := CompleteMockRunResult{
		DemotedTopics: len(demotedSet),
	}

	// Create deduplicated SM-2 review cards for logged mistakes.
	if req.CreateCards && len(cleanMistakes) > 0 && mockIdx >= 0 {
		existing := make(map[string]struct{}, len(d.ReviewCards))
		subjLow := strings.ToLower(strings.TrimSpace(track.Subject))
		for _, rc := range d.ReviewCards {
			if rc.AcademicYear == activeYear && strings.ToLower(strings.TrimSpace(rc.Subject)) == subjLow {
				existing[domain.NormalizeCardPromptKey(rc.Prompt)] = struct{}{}
			}
		}

		for i := range track.Mocks[mockIdx].Mistakes {
			ms := &track.Mocks[mockIdx].Mistakes[i]
			if ms.CardCreated {
				continue
			}
			prompt, answer := buildMistakeCardText(*track, *ms, dateStr)
			key := domain.NormalizeCardPromptKey(prompt)
			if key == "" {
				continue
			}
			if _, dup := existing[key]; dup {
				res.SkippedDupCards++
				continue
			}
			d.AddReviewCard(domain.ReviewCardInput{
				AcademicYear:      activeYear,
				Subject:           track.Subject,
				Deck:              track.Title,
				Tags:              []string{"mock-error"},
				Prompt:            prompt,
				Answer:            answer,
				SourceExamID:      track.ExamID,
				SourcePrepTrackID: track.ID,
				SourceMockID:      mockID,
				ExamTrackID:       track.ID,
				TopicID:           ms.TopicID,
			}, localNow)
			existing[key] = struct{}{}
			ms.CardCreated = true
			res.CreatedCards++
		}
	}

	// Optionally log focus session for the completed mock attempt.
	if req.LogFocus && durMin > 0 {
		notes := fmt.Sprintf("Mock: %s (%d/%d)", track.Title, req.ScaledScore, track.MaxScore)
		tKind := ""
		tID := 0
		tTitle := ""
		if track.ExamID > 0 {
			tKind = domain.TargetKindExam
			tID = track.ExamID
			tTitle = track.Title
		}
		sessID := d.AddStudySession(domain.StudySessionInput{
			AcademicYear: activeYear,
			Subject:      track.Subject,
			Minutes:      durMin,
			Notes:        notes,
			TargetKind:   tKind,
			TargetID:     tID,
			TargetTitle:  tTitle,
			CompletedAt:  localNow,
		}, localNow)
		if sessID > 0 {
			res.FocusLogged = true
			res.FocusMinutes = durMin
			res.FocusSessionID = sessID
		}
	}

	res.Track = *track
	if mockIdx >= 0 {
		res.Mock = track.Mocks[mockIdx]
	}
	return res, nil
}

func buildMistakeCardText(track domain.ExamPrepTrack, ms domain.MockMistake, dateStr string) (prompt, answer string) {
	topic := strings.TrimSpace(ms.TopicTitle)
	note := strings.TrimSpace(ms.Note)
	switch {
	case topic != "" && note != "":
		prompt = fmt.Sprintf("[%s] %s", topic, note)
		answer = fmt.Sprintf("%s (%s, %s)", topic, track.Title, dateStr)
	case topic != "":
		prompt = fmt.Sprintf("%s: %s (%s)", track.Title, topic, dateStr)
		answer = ""
	default:
		prompt = fmt.Sprintf("%s: %s (%s)", track.Title, note, dateStr)
		answer = ""
	}
	return prompt, answer
}
