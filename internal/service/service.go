package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
)

var (
	ErrFrozenPeriod  = errors.New("period is frozen")
	ErrScaleMismatch = errors.New("grade value is outside active grading scale")
	ErrNotFound      = errors.New("record not found")
	ErrInvalidInput  = errors.New("invalid input")
)

func resolveNow(now time.Time) time.Time {
	if now.IsZero() {
		return time.Now()
	}
	return now
}

// DefaultPresets returns presets or the built-in Pomodoro defaults if empty.
func DefaultPresets(presets []config.PomodoroPreset) []config.PomodoroPreset {
	if len(presets) > 0 {
		return presets
	}
	return config.Default().PomodoroPresets
}

func presetAt(presets []config.PomodoroPreset, idx int) (config.PomodoroPreset, int) {
	list := DefaultPresets(presets)
	if idx < 0 {
		idx = 0
	}
	idx = idx % len(list)
	return list[idx], idx
}

// ── Grade Validation & Frozen-Period Guarded Operations ──────────────────────

// AddGrade validates subject, scale bounds, period bounds, and frozen-period status before adding a grade.
func AddGrade(d *domain.Diary, in domain.GradeInput, now time.Time) (int, error) {
	if d == nil {
		return 0, fmt.Errorf("%w: diary is nil", ErrInvalidInput)
	}
	now = resolveNow(now)
	in.Subject = strings.TrimSpace(in.Subject)
	if in.Subject == "" {
		return 0, fmt.Errorf("%w: subject is required", ErrInvalidInput)
	}

	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	yc := d.YearConfigFor(year)
	spec := yc.ScaleSpec()
	if in.Value100 < spec.Min100 || in.Value100 > spec.Max100 {
		return 0, fmt.Errorf("%w (%s)", ErrScaleMismatch, domain.FormatScaleRange(yc.GradingScale))
	}

	gradeDate := in.Date
	if gradeDate.IsZero() {
		gradeDate = now
	}
	period := in.Period
	if period == 0 {
		period = d.PeriodForDate(year, gradeDate)
	}
	if period < 1 || period > yc.PeriodCount() {
		return 0, fmt.Errorf("%w: period must be between 1 and %d", ErrInvalidInput, yc.PeriodCount())
	}
	if d.IsPeriodFrozenForYear(year, period) {
		return 0, fmt.Errorf("%w: %s P%d", ErrFrozenPeriod, year, period)
	}

	in.AcademicYear = year
	in.Period = period
	in.Date = gradeDate
	return d.AddGrade(in, now), nil
}

// UpdateGrade validates scale bounds and ensures neither the source nor destination period is frozen.
func UpdateGrade(d *domain.Diary, id int, in domain.GradeInput, now time.Time) error {
	if d == nil {
		return fmt.Errorf("%w: diary is nil", ErrInvalidInput)
	}
	now = resolveNow(now)
	existing, ok := d.GetGradeByID(id)
	if !ok {
		return ErrNotFound
	}
	if d.IsPeriodFrozenForYear(existing.AcademicYear, existing.Period) {
		return fmt.Errorf("%w: %s P%d", ErrFrozenPeriod, existing.AcademicYear, existing.Period)
	}

	in.Subject = strings.TrimSpace(in.Subject)
	if in.Subject == "" {
		return fmt.Errorf("%w: subject is required", ErrInvalidInput)
	}
	yc := d.YearConfigFor(existing.AcademicYear)
	spec := yc.ScaleSpec()
	if in.Value100 < spec.Min100 || in.Value100 > spec.Max100 {
		return fmt.Errorf("%w (%s)", ErrScaleMismatch, domain.FormatScaleRange(yc.GradingScale))
	}
	targetP := in.Period
	if targetP == 0 {
		targetP = existing.Period
	}
	if targetP < 1 || targetP > yc.PeriodCount() {
		return fmt.Errorf("%w: period must be between 1 and %d", ErrInvalidInput, yc.PeriodCount())
	}
	if d.IsPeriodFrozenForYear(existing.AcademicYear, targetP) {
		return fmt.Errorf("%w: %s P%d", ErrFrozenPeriod, existing.AcademicYear, targetP)
	}
	in.Period = targetP
	if !d.UpdateGradeByID(id, in, now) {
		return ErrNotFound
	}
	return nil
}

// DeleteGrade deletes grade id unless it belongs to a frozen period.
func DeleteGrade(d *domain.Diary, id int, now time.Time) error {
	if d == nil {
		return ErrNotFound
	}
	existing, ok := d.GetGradeByID(id)
	if !ok {
		return ErrNotFound
	}
	if d.IsPeriodFrozenForYear(existing.AcademicYear, existing.Period) {
		return fmt.Errorf("%w: %s P%d", ErrFrozenPeriod, existing.AcademicYear, existing.Period)
	}
	if !d.DeleteGradeByID(id, resolveNow(now)) {
		return ErrNotFound
	}
	return nil
}

// ToggleGradeDraft flips grade draft state unless the grade belongs to a frozen period.
func ToggleGradeDraft(d *domain.Diary, id int, now time.Time) error {
	if d == nil {
		return ErrNotFound
	}
	existing, ok := d.GetGradeByID(id)
	if !ok {
		return ErrNotFound
	}
	if d.IsPeriodFrozenForYear(existing.AcademicYear, existing.Period) {
		return fmt.Errorf("%w: %s P%d", ErrFrozenPeriod, existing.AcademicYear, existing.Period)
	}
	if !d.ToggleGradeDraftByID(id, resolveNow(now)) {
		return ErrNotFound
	}
	return nil
}

func checkGradesNotFrozen(d *domain.Diary, gradeIDs []int) error {
	for _, id := range gradeIDs {
		if g, ok := d.GetGradeByID(id); ok {
			if d.IsPeriodFrozenForYear(g.AcademicYear, g.Period) {
				return fmt.Errorf("%w: %s P%d", ErrFrozenPeriod, g.AcademicYear, g.Period)
			}
		}
	}
	return nil
}

// DeleteGradesBulk deletes selected grades and remarks after verifying no grade belongs to a frozen period.
func DeleteGradesBulk(d *domain.Diary, gradeIDs, remarkIDs []int, now time.Time) (int, error) {
	if d == nil {
		return 0, nil
	}
	if err := checkGradesNotFrozen(d, gradeIDs); err != nil {
		return 0, err
	}
	return d.DeleteGradesBulk(gradeIDs, remarkIDs, resolveNow(now)), nil
}

// ToggleDraftBulk toggles draft flags on selected grades after verifying none belong to a frozen period.
func ToggleDraftBulk(d *domain.Diary, gradeIDs []int, now time.Time) (int, error) {
	if d == nil {
		return 0, nil
	}
	if err := checkGradesNotFrozen(d, gradeIDs); err != nil {
		return 0, err
	}
	return d.ToggleDraftBulk(gradeIDs, resolveNow(now)), nil
}

// MoveGradesToPeriod moves selected grades/remarks to targetPeriod after verifying neither source nor target is frozen.
func MoveGradesToPeriod(d *domain.Diary, gradeIDs, remarkIDs []int, targetPeriod int, now time.Time) (int, error) {
	if d == nil {
		return 0, nil
	}
	yc := d.ActiveYearConfig()
	if targetPeriod < 1 || targetPeriod > yc.PeriodCount() {
		return 0, fmt.Errorf("%w: period must be between 1 and %d", ErrInvalidInput, yc.PeriodCount())
	}
	if d.IsPeriodFrozen(targetPeriod) {
		return 0, fmt.Errorf("%w: %s P%d", ErrFrozenPeriod, d.ActiveYear(), targetPeriod)
	}
	if err := checkGradesNotFrozen(d, gradeIDs); err != nil {
		return 0, err
	}
	return d.MoveGradesToPeriod(gradeIDs, remarkIDs, targetPeriod, resolveNow(now)), nil
}

// ── Shared Pomodoro ActiveTimer Lifecycle (TUI / Telegram / Web) ─────────────

// StartTimer starts a new Pomodoro timer or resumes a paused one in d.ActiveTimer.
func StartTimer(
	d *domain.Diary,
	presets []config.PomodoroPreset,
	presetIdx int,
	subject, targetKind string,
	targetID int,
	targetTitle string,
	now time.Time,
) *domain.TimerState {
	now = resolveNow(now)
	if d.ActiveTimer != nil && !d.ActiveTimer.Running && d.ActiveTimer.RemainingSec > 0 && subject == "" && presetIdx < 0 {
		d.ActiveTimer.Running = true
		d.ActiveTimer.Deadline = now.Add(time.Duration(d.ActiveTimer.RemainingSec) * time.Second)
		d.ActiveTimer.UpdatedAt = now
		d.UpdatedAt = now
		return d.ActiveTimer
	}

	p, idx := presetAt(presets, presetIdx)
	remSec := p.Work * 60
	var subjID int
	subjName := strings.TrimSpace(subject)
	if subjName != "" {
		s := d.EnsureSubject(d.OperationalYear(), subjName, now)
		subjID = s.ID
		subjName = s.Name
	}

	ts := &domain.TimerState{
		Running:      true,
		OnBreak:      false,
		PresetIdx:    idx,
		RemainingSec: remSec,
		Deadline:     now.Add(time.Duration(remSec) * time.Second),
		SubjectID:    subjID,
		Subject:      subjName,
		TargetKind:   strings.TrimSpace(targetKind),
		TargetID:     targetID,
		TargetTitle:  strings.TrimSpace(targetTitle),
		UpdatedAt:    now,
	}
	d.ActiveTimer = ts
	d.UpdatedAt = now
	return ts
}

// PauseTimer pauses a running d.ActiveTimer and stores remaining seconds.
func PauseTimer(d *domain.Diary, now time.Time) (*domain.TimerState, bool) {
	now = resolveNow(now)
	if d == nil || d.ActiveTimer == nil || !d.ActiveTimer.Running {
		return nil, false
	}
	rem := 1
	if !d.ActiveTimer.Deadline.IsZero() {
		rem = max(1, int(d.ActiveTimer.Deadline.Sub(now).Round(time.Second).Seconds()))
	} else if d.ActiveTimer.RemainingSec > 0 {
		rem = d.ActiveTimer.RemainingSec
	}
	d.ActiveTimer.Running = false
	d.ActiveTimer.RemainingSec = rem
	d.ActiveTimer.Deadline = time.Time{}
	d.ActiveTimer.UpdatedAt = now
	d.UpdatedAt = now
	return d.ActiveTimer, true
}

// ResetTimer clears d.ActiveTimer completely.
func ResetTimer(d *domain.Diary, now time.Time) {
	if d == nil {
		return
	}
	d.ActiveTimer = nil
	d.UpdatedAt = resolveNow(now)
}

// FinishTimer completes d.ActiveTimer, logging a StudySession if it was a work block, and clears ActiveTimer.
func FinishTimer(d *domain.Diary, presets []config.PomodoroPreset, notes string, now time.Time) (logged, wasBreak bool, minutes int, subject string) {
	now = resolveNow(now)
	if d == nil || d.ActiveTimer == nil {
		return false, false, 0, ""
	}
	ts := *d.ActiveTimer
	d.ActiveTimer = nil
	d.UpdatedAt = now
	if ts.OnBreak {
		return false, true, 0, ts.Subject
	}

	p, _ := presetAt(presets, ts.PresetIdx)
	minutes = p.Work
	if strings.TrimSpace(notes) == "" {
		notes = "Pomodoro"
	}
	completedAt := now
	if !ts.Deadline.IsZero() && ts.Deadline.Before(now) {
		completedAt = ts.Deadline
	}
	d.AddStudySession(domain.StudySessionInput{
		AcademicYear: d.OperationalYear(),
		Subject:      ts.Subject,
		Minutes:      minutes,
		Notes:        notes,
		TargetKind:   ts.TargetKind,
		TargetID:     ts.TargetID,
		TargetTitle:  ts.TargetTitle,
		CompletedAt:  completedAt,
	}, now)
	return true, false, minutes, ts.Subject
}

// CompleteExpiredTimer checks whether d.ActiveTimer has reached its deadline and finishes it atomically.
func CompleteExpiredTimer(d *domain.Diary, presets []config.PomodoroPreset, notes string, now time.Time) (expired, wasBreak bool, minutes int, subject string) {
	now = resolveNow(now)
	if d == nil || d.ActiveTimer == nil || !d.ActiveTimer.Running || d.ActiveTimer.Deadline.IsZero() {
		return false, false, 0, ""
	}
	if now.Before(d.ActiveTimer.Deadline) {
		return false, false, 0, ""
	}
	_, wasBreak, minutes, subject = FinishTimer(d, presets, notes, now)
	return true, wasBreak, minutes, subject
}

// ── Cross-Module Linking: Grade / Remark → SM-2 Review Card ──────────────────

// BuildReviewPromptFromGrade builds a concise default prompt from a Grade for pre-filling review card creation.
func BuildReviewPromptFromGrade(d *domain.Diary, g domain.Grade) string {
	scale := domain.Scale5
	if d != nil {
		scale = d.YearConfigFor(g.AcademicYear).GradingScale
	}
	valStr := domain.FormatGradeValue(g.Value100, scale)
	dateStr := g.Date.Format("2006-01-02")
	if strings.TrimSpace(g.Comment) != "" {
		return fmt.Sprintf("%s (%s, %s)", strings.TrimSpace(g.Comment), valStr, dateStr)
	}
	return fmt.Sprintf("%s — %s (%s)", g.Subject, valStr, dateStr)
}

// BuildReviewPromptFromRemark builds a default SM-2 review prompt from a Remark.
func BuildReviewPromptFromRemark(r domain.Remark) string {
	txt := strings.TrimSpace(r.Text)
	if txt != "" {
		return fmt.Sprintf("[!] %s (%s)", txt, r.Date.Format("2006-01-02"))
	}
	return fmt.Sprintf("[!] %s (%s)", r.Subject, r.Date.Format("2006-01-02"))
}

// CreateReviewCardFromGrade creates and links a new SM-2 ReviewCard directly from a grade record.
func CreateReviewCardFromGrade(d *domain.Diary, gradeID int, customPrompt, answer string, now time.Time) (domain.ReviewCard, error) {
	if d == nil {
		return domain.ReviewCard{}, ErrNotFound
	}
	g, ok := d.GetGradeByID(gradeID)
	if !ok {
		return domain.ReviewCard{}, ErrNotFound
	}
	prompt := strings.TrimSpace(customPrompt)
	if prompt == "" {
		prompt = BuildReviewPromptFromGrade(d, g)
	}
	id := d.AddReviewCard(domain.ReviewCardInput{
		AcademicYear:  g.AcademicYear,
		Subject:       g.Subject,
		Prompt:        prompt,
		Answer:        strings.TrimSpace(answer),
		SourceGradeID: g.ID,
	}, resolveNow(now))
	card, _ := d.GetReviewCardByID(id)
	return card, nil
}

// CreateReviewCardFromRemark creates a new SM-2 ReviewCard directly from a teacher remark.
func CreateReviewCardFromRemark(d *domain.Diary, remarkID int, customPrompt, answer string, now time.Time) (domain.ReviewCard, error) {
	if d == nil {
		return domain.ReviewCard{}, ErrNotFound
	}
	r, ok := d.GetRemarkByID(remarkID)
	if !ok {
		return domain.ReviewCard{}, ErrNotFound
	}
	prompt := strings.TrimSpace(customPrompt)
	if prompt == "" {
		prompt = BuildReviewPromptFromRemark(r)
	}
	id := d.AddReviewCard(domain.ReviewCardInput{
		AcademicYear: r.AcademicYear,
		Subject:      r.Subject,
		Prompt:       prompt,
		Answer:       strings.TrimSpace(answer),
	}, resolveNow(now))
	card, _ := d.GetReviewCardByID(id)
	return card, nil
}
