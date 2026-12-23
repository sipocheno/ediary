package service

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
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
	for _, id := range gradeIDs {
		if g, ok := d.GetGradeByID(id); ok {
			gYC := d.YearConfigFor(g.AcademicYear)
			if targetPeriod < 1 || targetPeriod > gYC.PeriodCount() {
				return 0, fmt.Errorf("%w: period must be between 1 and %d for %s", ErrInvalidInput, gYC.PeriodCount(), g.AcademicYear)
			}
			if d.IsPeriodFrozenForYear(g.AcademicYear, targetPeriod) {
				return 0, fmt.Errorf("%w: %s P%d", ErrFrozenPeriod, g.AcademicYear, targetPeriod)
			}
		}
	}
	return d.MoveGradesToPeriod(gradeIDs, remarkIDs, targetPeriod, resolveNow(now)), nil
}

// ── Shared Pomodoro ActiveTimer Lifecycle (TUI / Telegram / Web) ─────────────

// ResumeTimer resumes a paused d.ActiveTimer without resetting its remaining duration.
func ResumeTimer(d *domain.Diary, now time.Time) (*domain.TimerState, bool) {
	now = resolveNow(now)
	if d == nil || d.ActiveTimer == nil || d.ActiveTimer.Running || d.ActiveTimer.RemainingSec <= 0 {
		return nil, false
	}
	d.ActiveTimer.Running = true
	d.ActiveTimer.Deadline = now.Add(time.Duration(d.ActiveTimer.RemainingSec) * time.Second)
	d.ActiveTimer.UpdatedAt = now
	d.UpdatedAt = now
	return d.ActiveTimer, true
}

// StartTimer starts a new Pomodoro timer or resumes a paused one in d.ActiveTimer.
// If a paused timer exists and the requested subject/preset matches it (or is unspecified),
// it resumes from RemainingSec instead of resetting back to full duration.
func StartTimer(
	d *domain.Diary,
	presets []config.PomodoroPreset,
	presetIdx int,
	subject, targetKind string,
	targetID int,
	targetTitle string,
	now time.Time,
) *domain.TimerState {
	if d == nil {
		return nil
	}
	now = resolveNow(now)
	subjName := strings.TrimSpace(subject)
	tKind := strings.TrimSpace(targetKind)

	if d.ActiveTimer != nil && !d.ActiveTimer.Running && d.ActiveTimer.RemainingSec > 0 && tKind == "" && targetID == 0 {
		presetMatches := presetIdx < 0 || presetIdx == d.ActiveTimer.PresetIdx
		subjMatches := subjName == "" || strings.EqualFold(subjName, d.ActiveTimer.Subject)
		if presetMatches && subjMatches {
			resumed, _ := ResumeTimer(d, now)
			return resumed
		}
	}

	p, idx := presetAt(presets, presetIdx)
	remSec := p.Work * 60
	var subjID int
	if subjName != "" {
		s := d.EnsureSubject(d.OperationalYear(), subjName, now)
		subjID = s.ID
		subjName = s.Name
	}

	ts := &domain.TimerState{
		Running:      true,
		OnBreak:      false,
		PresetIdx:    idx,
		PlannedMin:   p.Work,
		RemainingSec: remSec,
		Deadline:     now.Add(time.Duration(remSec) * time.Second),
		SubjectID:    subjID,
		Subject:      subjName,
		TargetKind:   tKind,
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

	minutes = ts.PlannedMin
	if minutes <= 0 {
		p, _ := presetAt(presets, ts.PresetIdx)
		minutes = p.Work
	}
	if strings.TrimSpace(notes) == "" {
		notes = "Pomodoro"
	}
	completedAt := now
	if !ts.Deadline.IsZero() && ts.Deadline.Before(now) {
		completedAt = ts.Deadline
	}
	id := d.AddStudySession(domain.StudySessionInput{
		AcademicYear: d.OperationalYear(),
		Subject:      ts.Subject,
		Minutes:      minutes,
		Notes:        notes,
		TargetKind:   ts.TargetKind,
		TargetID:     ts.TargetID,
		TargetTitle:  ts.TargetTitle,
		CompletedAt:  completedAt,
	}, now)
	if id == 0 {
		return false, false, 0, ts.Subject
	}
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

// ── Cross-Module Linking: Grade / Remark / Exam Mock → SM-2 Review Card ──────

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

// BuildReviewPromptFromMock builds a default SM-2 review prompt from an ExamPrepTrack mock attempt.
func BuildReviewPromptFromMock(track domain.ExamPrepTrack, mock domain.MockAttempt) string {
	base := fmt.Sprintf("%s: %d/%d (%s)", track.Title, mock.ScaledScore, track.MaxScore, mock.Date)
	if notes := strings.TrimSpace(mock.Notes); notes != "" {
		return fmt.Sprintf("%s — %s", base, notes)
	}
	return base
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

// CreateReviewCardFromMock creates and links a new SM-2 ReviewCard directly from an exam mock attempt.
func CreateReviewCardFromMock(d *domain.Diary, trackID, mockID int, customPrompt, answer string, now time.Time) (domain.ReviewCard, error) {
	if d == nil {
		return domain.ReviewCard{}, ErrNotFound
	}
	tr, ok := d.GetExamPrepTrackByID(trackID)
	if !ok {
		return domain.ReviewCard{}, ErrNotFound
	}
	var foundMock domain.MockAttempt
	mockOK := false
	for _, mk := range tr.Mocks {
		if mk.ID == mockID {
			foundMock = mk
			mockOK = true
			break
		}
	}
	if !mockOK {
		return domain.ReviewCard{}, ErrNotFound
	}
	prompt := strings.TrimSpace(customPrompt)
	if prompt == "" {
		prompt = BuildReviewPromptFromMock(tr, foundMock)
	}
	id := d.AddReviewCard(domain.ReviewCardInput{
		AcademicYear:      tr.AcademicYear,
		Subject:           tr.Subject,
		Prompt:            prompt,
		Answer:            strings.TrimSpace(answer),
		SourceExamID:      tr.ExamID,
		SourcePrepTrackID: tr.ID,
		SourceMockID:      foundMock.ID,
	}, resolveNow(now))
	card, _ := d.GetReviewCardByID(id)
	return card, nil
}

// ── What-If Calculator, Global GPA Planner & Weekly Review ───────────────────

// CalcWhatIfRequest parameterizes a backend What-If & Scenarios calculation.
type CalcWhatIfRequest struct {
	Subject          string                  `json:"subject"`
	Period           int                     `json:"period"`
	IncludeDrafts    bool                    `json:"include_drafts"`
	GradeWeight      float64                 `json:"grade_weight"`
	RemainingLessons int                     `json:"remaining_lessons"`
	Simulated        []domain.SimulatedGrade `json:"simulated"`
}

// CalcTierResult reports exact reachability, safety margin, and required incoming marks for one tier.
type CalcTierResult struct {
	Tier          int                `json:"tier"`
	TargetMark100 int                `json:"target_mark_100"`
	Threshold     float64            `json:"threshold"`
	Reached       bool               `json:"reached"`
	MarginMark100 int                `json:"margin_mark_100"`
	SafetyMargin  int                `json:"safety_margin"`
	NeededOptions []CalcNeededOption `json:"needed_options,omitempty"`
}

// CalcNeededOption pairs an incoming mark (Value100) with the minimum count needed to reach a tier.
type CalcNeededOption struct {
	Mark100 int `json:"mark_100"`
	Count   int `json:"count"`
}

// CalcWhatIfResponse returns exact 64-bit What-If simulation, tier margins, and optional scenarios.
type CalcWhatIfResponse struct {
	Subject      string                  `json:"subject"`
	GradingScale string                  `json:"grading_scale"`
	GradeWeight  float64                 `json:"grade_weight"`
	Base         domain.SubjectStat      `json:"base"`
	Simulated    domain.SubjectStat      `json:"simulated"`
	Delta        float64                 `json:"delta"`
	Tiers        []CalcTierResult        `json:"tiers"`
	Scenarios    []domain.ScenarioReport `json:"scenarios,omitempty"`
}

// CalcWhatIf evaluates What-If simulation and period scenarios using exact domain math.
func CalcWhatIf(d *domain.Diary, req CalcWhatIfRequest, now time.Time) (CalcWhatIfResponse, error) {
	if d == nil {
		return CalcWhatIfResponse{}, fmt.Errorf("%w: diary is nil", ErrInvalidInput)
	}
	now = resolveNow(now)
	subjName := strings.TrimSpace(req.Subject)
	if subjName == "" {
		return CalcWhatIfResponse{}, fmt.Errorf("%w: subject is required", ErrInvalidInput)
	}

	yc := d.EffectiveYearConfig(req.Period)
	spec := yc.ScaleSpec()
	w := domain.NormalizeWeight(req.GradeWeight)
	w100 := domain.WeightHundredths(w)

	simulated := slices.Clone(req.Simulated)
	for i := range simulated {
		if simulated[i].Value100 < spec.Min100 || simulated[i].Value100 > spec.Max100 {
			return CalcWhatIfResponse{}, fmt.Errorf("%w (%s)", ErrScaleMismatch, domain.FormatScaleRange(yc.GradingScale))
		}
		if simulated[i].Weight <= 0 {
			simulated[i].Weight = w
		}
	}

	var base domain.SubjectStat
	found := false
	for _, st := range d.SubjectStats(req.Period, "", req.IncludeDrafts, now) {
		if strings.EqualFold(st.Subject, subjName) {
			base = st
			found = true
			break
		}
	}
	if !found {
		meta, ok := d.GetSubject(subjName)
		if !ok {
			return CalcWhatIfResponse{}, ErrNotFound
		}
		base = domain.SubjectStat{
			SubjectID:       meta.ID,
			Subject:         meta.Name,
			SyllabusMode:    domain.NormalizeSyllabusMode(meta.SyllabusMode),
			CategoryWeights: maps.Clone(meta.CategoryWeights),
			PersonalGoal100: meta.TargetGrade100,
			Credits:         meta.Credits,
		}
	}

	sim := domain.SimulateSubject(base, simulated, yc)
	tierSpecs := yc.TierSpecs()
	tiers := make([]CalcTierResult, 0, len(tierSpecs))
	for _, sp := range tierSpecs {
		thr100 := yc.ThresholdHundredths(sp.Tier)
		reached := sim.TotalWeight > 0 && sim.WeightedSum >= int64(thr100)*sim.TotalWeight
		tr := CalcTierResult{
			Tier:          sp.Tier,
			TargetMark100: sp.TargetMark100,
			Threshold:     sp.Threshold,
			Reached:       reached,
			MarginMark100: sp.MarginMark100,
		}
		if reached {
			tr.SafetyMargin = domain.SafetyMarginFor(sim.WeightedSum, sim.TotalWeight, thr100, sp.MarginMark100, w100)
		} else {
			for _, g100 := range sp.Options100 {
				if n := domain.GradesNeededFor(sim.WeightedSum, sim.TotalWeight, thr100, g100, w100); n > 0 {
					tr.NeededOptions = append(tr.NeededOptions, CalcNeededOption{Mark100: g100, Count: n})
				}
			}
		}
		tiers = append(tiers, tr)
	}

	var scenarios []domain.ScenarioReport
	if req.RemainingLessons > 0 {
		scenarios = make([]domain.ScenarioReport, 0, len(tierSpecs))
		for _, sp := range tierSpecs {
			scenarios = append(scenarios, domain.SolvePeriodScenarios(base.WeightedSum, base.TotalWeight, sp.Tier, yc, req.RemainingLessons, w))
		}
	}

	return CalcWhatIfResponse{
		Subject:      base.Subject,
		GradingScale: yc.GradingScale,
		GradeWeight:  w,
		Base:         base,
		Simulated:    sim,
		Delta:        sim.Average - base.Average,
		Tiers:        tiers,
		Scenarios:    scenarios,
	}, nil
}

// PlanGPA computes the global GPA lift ranking and greedy multi-subject path.
func PlanGPA(d *domain.Diary, period int, includeDrafts bool, gradeWeight, targetAvg float64, useCredits bool, now time.Time) (domain.GlobalGPAPlan, domain.CreditGPASummary) {
	if d == nil {
		return domain.GlobalGPAPlan{}, domain.CreditGPASummary{}
	}
	now = resolveNow(now)
	yc := d.EffectiveYearConfig(period)
	stats := d.SubjectStats(period, "", includeDrafts, now)
	cg := domain.CreditWeightedGPA(stats, yc)
	plan := domain.PlanGlobalGPA(stats, yc, gradeWeight, targetAvg, useCredits)
	return plan, cg
}

// WeeklyReview computes the 7-day academic and study retrospective.
func WeeklyReview(d *domain.Diary, now time.Time, period int, includeDrafts bool) domain.WeeklyReviewReport {
	if d == nil {
		return domain.WeeklyReviewReport{}
	}
	return d.WeeklyReview(resolveNow(now), period, includeDrafts)
}

// ── Unified Import Application with Frozen-Period Guard ──────────────────────

// ImportApplyResult summarizes the concrete mutations applied by ApplyImport.
type ImportApplyResult struct {
	Kind                string
	AddedGrades         int
	SkippedFrozenGrades int
	AddedRemarks        int
	AddedLessons        int
	AddedBells          int
	AddedExams          int
	AddedHW             int
	SkippedDuplicates   int
	SkippedInvalidRows  int
}

// ApplyImport applies a prepared ImportPreview (JSON, CSV, or ICS) to d while enforcing
// frozen-period protection on CSV grade imports so archived periods are never silently mutated.
func ApplyImport(d *domain.Diary, prev *storage.ImportPreview, now time.Time) (ImportApplyResult, error) {
	if d == nil || prev == nil {
		return ImportApplyResult{}, fmt.Errorf("%w: diary or import preview is nil", ErrInvalidInput)
	}
	now = resolveNow(now)
	res := ImportApplyResult{
		Kind:               prev.Kind,
		SkippedInvalidRows: prev.SkippedRows,
	}

	switch prev.Kind {
	case storage.ImportKindJSON:
		if prev.ImportedDiary == nil {
			return res, fmt.Errorf("%w: missing imported diary payload", ErrInvalidInput)
		}
		*d = *prev.ImportedDiary.Clone()
		return res, nil

	case storage.ImportKindCSV:
		if prev.SkipDuplicates {
			res.SkippedDuplicates = prev.DuplicateCount
		}
		year := d.ActiveYear()
		yc := d.YearConfigFor(year)
		spec := yc.ScaleSpec()
		for _, g := range prev.EffectiveGrades() {
			targetP := g.Period
			if targetP <= 0 {
				targetP = d.PeriodForDate(year, g.Date)
			}
			if targetP < 1 || targetP > yc.PeriodCount() {
				res.SkippedInvalidRows++
				continue
			}
			if g.Value100 < spec.Min100 || g.Value100 > spec.Max100 {
				res.SkippedInvalidRows++
				continue
			}
			if d.IsPeriodFrozenForYear(year, targetP) {
				res.SkippedFrozenGrades++
				continue
			}
			d.AddGrade(domain.GradeInput{
				AcademicYear: year,
				Subject:      g.Subject,
				Value100:     g.Value100,
				Weight:       g.Weight,
				Period:       targetP,
				Category:     g.Category,
				Comment:      g.Comment,
				Draft:        g.Draft,
				Date:         g.Date,
			}, now)
			res.AddedGrades++
		}
		for _, r := range prev.EffectiveRemarks() {
			d.AddRemark(domain.RemarkInput{
				AcademicYear: year,
				Subject:      r.Subject,
				Period:       r.Period,
				Text:         r.Text,
				Resolved:     r.Resolved,
				Date:         r.Date,
			}, now)
			res.AddedRemarks++
		}
		return res, nil

	case storage.ImportKindICS:
		res.SkippedDuplicates = prev.DuplicateCount
		for _, l := range prev.ICSLessons {
			d.AddLesson(domain.LessonInput{
				Day:        l.Day,
				StartTime:  l.StartTime,
				Subject:    l.Subject,
				Room:       l.Room,
				WeekParity: l.WeekParity,
			}, now)
			res.AddedLessons++
		}
		for _, bs := range prev.ICSBells {
			if d.UpsertBellSlot(bs.LessonNumber, bs.StartTime, bs.EndTime, now) {
				res.AddedBells++
			}
		}
		for _, ex := range prev.ICSExams {
			d.AddExam(domain.ExamInput{
				Subject: ex.Subject,
				Title:   ex.Title,
				Kind:    ex.Kind,
				Date:    ex.Date,
				Room:    ex.Room,
				Notes:   ex.Notes,
			}, now)
			res.AddedExams++
		}
		for _, h := range prev.ICSHW {
			hwID := d.AddHomework(domain.HomeworkInput{
				Subject:    h.Subject,
				Task:       h.Task,
				DueDate:    h.DueDate,
				Priority:   h.Priority,
				Recurrence: h.Recurrence,
			}, now)
			for _, st := range h.Subtasks {
				if sid, ok := d.AddSubtask(hwID, st.Title, now); ok && st.Done {
					d.ToggleSubtask(hwID, sid, now)
				}
			}
			res.AddedHW++
		}
		return res, nil

	default:
		return res, fmt.Errorf("%w: unsupported import kind %q", ErrInvalidInput, prev.Kind)
	}
}
