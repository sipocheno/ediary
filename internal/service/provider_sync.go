package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"ediary/internal/domain"
	"ediary/internal/providers"
	"ediary/internal/secrets"
	"ediary/internal/storage"
)

// NewGradeNotification describes one newly added grade with contextual average impact.
type NewGradeNotification struct {
	Subject       string  `json:"subject"`
	RawValue      string  `json:"raw_value"`
	Value100      int     `json:"value_100"`
	Weight        float64 `json:"weight,omitzero"`
	Category      string  `json:"category,omitempty"`
	Comment       string  `json:"comment,omitempty"`
	Date          string  `json:"date"`
	BeforeAvg     float64 `json:"before_avg,omitzero"`
	AfterAvg      float64 `json:"after_avg,omitzero"`
	NeededForNext int     `json:"needed_for_next,omitzero"`
	NextTarget    int     `json:"next_target,omitzero"`
}

// GradeChangeNotification describes a teacher edit or deletion of an existing grade.
type GradeChangeNotification struct {
	Subject string `json:"subject"`
	OldVal  string `json:"old_val"`
	NewVal  string `json:"new_val,omitempty"` // empty if deleted
	Date    string `json:"date"`
	Deleted bool   `json:"deleted,omitzero"`
}

// SyncResult describes the diff and outcome of one e-diary synchronization run.
type SyncResult struct {
	AccountID         int64                     `json:"account_id"`
	Provider          string                    `json:"provider"`
	DryRun            bool                      `json:"dry_run,omitzero"`
	AddedSubjects     int                       `json:"added_subjects,omitzero"`
	UpdatedSubjects   int                       `json:"updated_subjects,omitzero"`
	AddedGrades       int                       `json:"added_grades,omitzero"`
	UpdatedGrades     int                       `json:"updated_grades,omitzero"`
	DeletedGrades     int                       `json:"deleted_grades,omitzero"`
	AddedFinalGrades  int                       `json:"added_final_grades,omitzero"`
	SkippedFrozen     int                       `json:"skipped_frozen,omitzero"`
	AddedHomeworks    int                       `json:"added_homeworks,omitzero"`
	UpdatedHomeworks  int                       `json:"updated_homeworks,omitzero"`
	AddedAttendance   int                       `json:"added_attendance,omitzero"`
	UpdatedAttendance int                       `json:"updated_attendance,omitzero"`
	AddedRemarks      int                       `json:"added_remarks,omitzero"`
	UpdatedRemarks    int                       `json:"updated_remarks,omitzero"`
	AddedLessons      int                       `json:"added_lessons,omitzero"`
	AddedOverrides    int                       `json:"added_overrides,omitzero"`
	AddedHolidays     int                       `json:"added_holidays,omitzero"`
	NewGrades         []NewGradeNotification    `json:"new_grades,omitempty"`
	ChangedGrades     []GradeChangeNotification `json:"changed_grades,omitempty"`
	NewFinalGrades    []domain.FinalGrade       `json:"new_final_grades,omitempty"`
	SyncedAt          time.Time                 `json:"synced_at"`
	Error             string                    `json:"error,omitempty"`
}

// TotalChanges returns the total count of added/updated/deleted academic records.
func (r SyncResult) TotalChanges() int {
	return r.AddedSubjects + r.UpdatedSubjects +
		r.AddedGrades + r.UpdatedGrades + r.DeletedGrades + r.AddedFinalGrades +
		r.AddedHomeworks + r.UpdatedHomeworks +
		r.AddedAttendance + r.UpdatedAttendance +
		r.AddedRemarks + r.UpdatedRemarks +
		r.AddedLessons + r.AddedOverrides + r.AddedHolidays
}

// FormatSummary returns a friendly plain-language RU/EN diff summary.
func (r SyncResult) FormatSummary(lang string) string {
	ru := strings.EqualFold(lang, "ru")
	if r.TotalChanges() == 0 {
		if ru {
			return "Новых изменений нет"
		}
		return "No new changes"
	}
	parts := []string{}
	if r.AddedGrades > 0 {
		if ru {
			parts = append(parts, fmt.Sprintf("+%d оценок", r.AddedGrades))
		} else {
			parts = append(parts, fmt.Sprintf("+%d grades", r.AddedGrades))
		}
	}
	if r.UpdatedGrades > 0 {
		if ru {
			parts = append(parts, fmt.Sprintf("%d обновлено", r.UpdatedGrades))
		} else {
			parts = append(parts, fmt.Sprintf("%d updated", r.UpdatedGrades))
		}
	}
	if r.DeletedGrades > 0 {
		if ru {
			parts = append(parts, fmt.Sprintf("−%d оценок", r.DeletedGrades))
		} else {
			parts = append(parts, fmt.Sprintf("−%d grades", r.DeletedGrades))
		}
	}
	if r.AddedHomeworks > 0 {
		if ru {
			parts = append(parts, fmt.Sprintf("+%d ДЗ", r.AddedHomeworks))
		} else {
			parts = append(parts, fmt.Sprintf("+%d HW", r.AddedHomeworks))
		}
	}
	if r.AddedLessons > 0 {
		if ru {
			parts = append(parts, fmt.Sprintf("+%d уроков", r.AddedLessons))
		} else {
			parts = append(parts, fmt.Sprintf("+%d lessons", r.AddedLessons))
		}
	}
	if r.AddedAttendance > 0 {
		if ru {
			parts = append(parts, fmt.Sprintf("+%d пропусков", r.AddedAttendance))
		} else {
			parts = append(parts, fmt.Sprintf("+%d attendance", r.AddedAttendance))
		}
	}
	if r.AddedRemarks > 0 {
		if ru {
			parts = append(parts, fmt.Sprintf("+%d замечаний", r.AddedRemarks))
		} else {
			parts = append(parts, fmt.Sprintf("+%d remarks", r.AddedRemarks))
		}
	}
	if len(parts) == 0 {
		if ru {
			return fmt.Sprintf("Обновлено записей: %d", r.TotalChanges())
		}
		return fmt.Sprintf("Updated %d records", r.TotalChanges())
	}
	return strings.Join(parts, ", ")
}

// SyncOptions configures a single SyncAccount execution.
type SyncOptions struct {
	DryRun   bool
	Now      time.Time
	DateFrom time.Time
	DateTo   time.Time
	// AllowDeleteMissing enables removing previously linked grades in non-frozen periods
	// that disappeared from the fetched [DateFrom, DateTo] window (default true when full bundle).
	AllowDeleteMissing bool
}

func hashContent(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func parseDateInLoc(dateStr string, fallback time.Time) time.Time {
	loc := fallback.Location()
	if loc == nil {
		loc = time.Local
	}
	t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(dateStr), loc)
	if err != nil {
		return time.Date(fallback.Year(), fallback.Month(), fallback.Day(), 12, 0, 0, 0, loc)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, loc)
}

func inferPeriodForDate(d *domain.Diary, year string, dt time.Time, explicit int) int {
	yc := d.YearConfigFor(year)
	maxP := yc.PeriodCount()
	if explicit >= 1 && explicit <= maxP {
		return explicit
	}
	ds := dt.Format("2006-01-02")
	for _, pr := range d.PeriodRanges {
		if pr.AcademicYear == year && pr.StartDate <= ds && ds <= pr.EndDate && pr.Period >= 1 && pr.Period <= maxP {
			return pr.Period
		}
	}
	return domain.DefaultPeriod(dt, yc.PeriodMode)
}

// SyncAccount fetches fresh data from provider and merges it non-destructively into SQLiteStore
// inside one atomic BEGIN IMMEDIATE transaction with a single [SYNC] undo_log entry.
func SyncAccount(
	ctx context.Context,
	store storage.ProviderStore,
	secretStore secrets.Store,
	registry *providers.Registry,
	accountID int64,
	opts SyncOptions,
) (SyncResult, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	acct, found, err := store.GetProviderAccount(accountID)
	if err != nil {
		return SyncResult{}, err
	}
	if !found {
		return SyncResult{}, fmt.Errorf("provider account %d not found", accountID)
	}
	res := SyncResult{
		AccountID: accountID,
		Provider:  acct.Provider,
		DryRun:    opts.DryRun,
		SyncedAt:  now,
	}

	prov, err := registry.Get(acct.Provider)
	if err != nil {
		return res, err
	}
	if prov.Descriptor().Status == providers.StatusComingSoon {
		return res, providers.ErrProviderComingSoon
	}

	tok, cookies, ua, _, err := secretStore.GetProviderToken(acct.Provider)
	if err != nil {
		return res, err
	}
	if tok == "" && cookies == "" {
		markAccountStatus(store, accountID, "expired", "Сессия истекла — войдите заново", opts.DryRun)
		return res, providers.ErrSessionExpired
	}

	profile := providers.ExternalProfile{
		ExternalID: acct.ExternalAccountID,
		FullName:   acct.DisplayName,
		School:     acct.School,
		ClassName:  acct.ClassName,
	}
	sess := providers.Session{
		Token:     tok,
		Cookies:   cookies,
		UserAgent: ua,
		ExpiresAt: providers.ExtractJWTExpiry(tok),
	}
	onUpdate := func(updated providers.Session) {
		if updated.Token != "" {
			_, _ = secretStore.SetProviderToken(acct.Provider, updated.Token, updated.Cookies, updated.UserAgent)
		}
	}

	bundle, err := prov.FetchBundle(ctx, profile, providers.FetchOptions{
		Session:         sess,
		OnSessionUpdate: onUpdate,
		DateFrom:        opts.DateFrom,
		DateTo:          opts.DateTo,
		Now:             now,
	})
	if err != nil {
		status := "error"
		msg := err.Error()
		if errors.Is(err, providers.ErrSessionExpired) {
			status = "expired"
			msg = "Сессия истекла — нажмите, чтобы обновить вход"
		}
		markAccountStatus(store, accountID, status, msg, opts.DryRun)
		res.Error = msg
		return res, err
	}

	return ApplySyncBundle(store, accountID, bundle, opts)
}

func markAccountStatus(store storage.ProviderStore, accountID int64, status, lastErr string, dryRun bool) {
	if dryRun {
		return
	}
	_, _ = store.ApplyProviderSync(accountID, domain.OriginSync, "", func(_ *domain.Diary, _ []storage.ExternalLink) (storage.SyncLinkPlan, error) {
		return storage.SyncLinkPlan{
			Status:    status,
			LastError: lastErr,
			SkipUndo:  true,
		}, nil
	})
}

// ApplySyncBundle applies an already-fetched SyncBundle non-destructively to the diary.
// Exported for deterministic unit testing and desktop auth flows.
func ApplySyncBundle(store storage.ProviderStore, accountID int64, bundle providers.SyncBundle, opts SyncOptions) (SyncResult, error) {
	now := opts.Now
	if now.IsZero() {
		now = bundle.FetchedAt
	}
	if now.IsZero() {
		now = time.Now()
	}

	acct, found, err := store.GetProviderAccount(accountID)
	if err != nil {
		return SyncResult{}, err
	}
	if !found {
		return SyncResult{}, fmt.Errorf("provider account %d not found", accountID)
	}

	res := SyncResult{
		AccountID: accountID,
		Provider:  acct.Provider,
		DryRun:    opts.DryRun,
		SyncedAt:  now,
	}

	label := "[SYNC] " + acct.Provider
	if acct.DisplayName != "" {
		label += " (" + acct.DisplayName + ")"
	}

	_, err = store.ApplyProviderSync(accountID, domain.OriginSync, label, func(d *domain.Diary, existingLinks []storage.ExternalLink) (storage.SyncLinkPlan, error) {
		plan := storage.SyncLinkPlan{
			Status:     "connected",
			LastError:  "",
			LastSyncAt: now,
			DryRun:     opts.DryRun,
		}

		// Index existing links by entityType -> externalID
		linkIdx := map[string]map[string]storage.ExternalLink{}
		for _, l := range existingLinks {
			et := strings.ToLower(l.EntityType)
			if linkIdx[et] == nil {
				linkIdx[et] = map[string]storage.ExternalLink{}
			}
			linkIdx[et][l.ExternalID] = l
		}
		getLink := func(et, extID string) (storage.ExternalLink, bool) {
			m := linkIdx[et]
			if m == nil {
				return storage.ExternalLink{}, false
			}
			l, ok := m[extID]
			return l, ok
		}

		// 1. Auto-fill owner & academic year.
		if name := strings.TrimSpace(bundle.Profile.FullName); name != "" {
			if d.Owner == "" || d.Owner == "Ученик" || d.Owner == "Student" {
				d.Owner = name
			}
		}
		year := domain.NormalizeAcademicYear(bundle.AcademicYear, now)
		year = d.EnsureAcademicYear(year, now)
		d.Settings.OperationalYear = year
		d.SetViewYear(year)

		// 2. Period mode & exact period ranges (preserving real portal labels like "1 полугодие") + holiday gaps.
		if bundle.PeriodMode != "" {
			normMode := domain.NormalizePeriodMode(bundle.PeriodMode)
			d.UpdateActiveYearConfig(func(yc *domain.YearConfig) {
				yc.PeriodMode = normMode
			}, now)
		}
		sortedPeriods := slices.Clone(bundle.Periods)
		sort.Slice(sortedPeriods, func(i, j int) bool { return sortedPeriods[i].Index < sortedPeriods[j].Index })
		for _, pr := range sortedPeriods {
			if pr.StartDate != "" && pr.EndDate != "" && pr.Index >= 1 {
				d.UpsertPeriodRange(year, pr.Index, pr.StartDate, pr.EndDate, now)
				if strings.TrimSpace(pr.Name) != "" {
					for i := range d.PeriodRanges {
						if d.PeriodRanges[i].AcademicYear == year && d.PeriodRanges[i].Period == pr.Index {
							d.PeriodRanges[i].Name = strings.TrimSpace(pr.Name)
							break
						}
					}
				}
			}
		}
		// Re-bucket existing grades onto the real portal period ranges (e.g. if quarters -> semesters).
		if len(sortedPeriods) > 0 {
			maxP := d.YearConfigFor(year).PeriodCount()
			for i := range d.Grades {
				if d.Grades[i].AcademicYear != year || d.IsPeriodFrozenForYear(year, d.Grades[i].Period) {
					continue
				}
				recomputed := inferPeriodForDate(d, year, d.Grades[i].Date, 0)
				if recomputed >= 1 && recomputed <= maxP && recomputed != d.Grades[i].Period && !d.IsPeriodFrozenForYear(year, recomputed) {
					d.Grades[i].Period = recomputed
				}
			}
		}
		// Derive holidays from gaps >= 2 days between consecutive periods (only add if missing).
		for i := 0; i+1 < len(sortedPeriods); i++ {
			endCur, err1 := time.Parse("2006-01-02", sortedPeriods[i].EndDate)
			startNext, err2 := time.Parse("2006-01-02", sortedPeriods[i+1].StartDate)
			if err1 != nil || err2 != nil {
				continue
			}
			gapStart := endCur.AddDate(0, 0, 1)
			gapEnd := startNext.AddDate(0, 0, -1)
			if !gapEnd.After(gapStart) {
				continue
			}
			gs := gapStart.Format("2006-01-02")
			ge := gapEnd.Format("2006-01-02")
			holKey := fmt.Sprintf("hol-%s-%d", year, sortedPeriods[i].Index)
			if _, exists := getLink("holiday", holKey); !exists {
				name := fmt.Sprintf("Каникулы (%d→%d)", sortedPeriods[i].Index, sortedPeriods[i+1].Index)
				hid := d.AddHoliday(domain.HolidayInput{
					AcademicYear: year,
					Name:         name,
					StartDate:    gs,
					EndDate:      ge,
				}, now)
				if hid > 0 {
					res.AddedHolidays++
					plan.Upserts = append(plan.Upserts, storage.ExternalLink{
						EntityType:  "holiday",
						ExternalID:  holKey,
						LocalID:     hid,
						ContentHash: hashContent(gs, ge),
						SyncedAt:    now,
					})
				}
			}
		}

		// 3. Subjects matched by external subject_id (renaming does NOT duplicate; preserves user metadata).
		subjectNameByExtID := map[string]string{}
		findSubjectByID := func(localID int) int {
			for i := range d.Subjects {
				if d.Subjects[i].ID == localID && d.Subjects[i].AcademicYear == year {
					return i
				}
			}
			return -1
		}
		resolveSubjectName := func(extID, fallbackName string) string {
			extID = strings.TrimSpace(extID)
			if extID != "" {
				if nm, ok := subjectNameByExtID[extID]; ok && nm != "" {
					return nm
				}
				if l, ok := getLink("subject", extID); ok {
					if idx := findSubjectByID(l.LocalID); idx >= 0 {
						subjectNameByExtID[extID] = d.Subjects[idx].Name
						return d.Subjects[idx].Name
					}
				}
			}
			if strings.TrimSpace(fallbackName) != "" {
				sub := d.EnsureSubject(year, strings.TrimSpace(fallbackName), now)
				if extID != "" {
					subjectNameByExtID[extID] = sub.Name
				}
				return sub.Name
			}
			return ""
		}

		for _, es := range bundle.Subjects {
			extID := strings.TrimSpace(es.ExternalID)
			name := strings.TrimSpace(es.Name)
			if name == "" {
				continue
			}
			if extID == "" {
				extID = "name:" + strings.ToLower(name)
			}
			hash := hashContent(name, es.Teacher)
			if l, ok := getLink("subject", extID); ok {
				idx := findSubjectByID(l.LocalID)
				if idx >= 0 {
					oldName := d.Subjects[idx].Name
					changed := false
					if oldName != name {
						d.RenameSubject(oldName, name, now)
						idx = findSubjectByID(l.LocalID)
						if idx < 0 {
							// RenameSubject merged into an existing subject with a new ID — resolve by name.
							for si := range d.Subjects {
								if d.Subjects[si].AcademicYear == year && strings.EqualFold(d.Subjects[si].Name, name) {
									idx = si
									break
								}
							}
						}
						changed = true
					}
					linkLocalID := l.LocalID
					if idx >= 0 {
						linkLocalID = d.Subjects[idx].ID
					}
					if idx >= 0 && es.Teacher != "" && d.Subjects[idx].Teacher != es.Teacher {
						d.Subjects[idx].Teacher = es.Teacher
						d.Subjects[idx].UpdatedAt = now
						changed = true
					}
					subjectNameByExtID[extID] = name
					if changed || l.ContentHash != hash || linkLocalID != l.LocalID {
						if changed {
							res.UpdatedSubjects++
						}
						plan.Upserts = append(plan.Upserts, storage.ExternalLink{
							EntityType:  "subject",
							ExternalID:  extID,
							LocalID:     linkLocalID,
							ContentHash: hash,
							SyncedAt:    now,
						})
					}
					continue
				}
			}
			prevSubCount := len(d.Subjects)
			sub := d.EnsureSubject(year, name, now)
			if es.Teacher != "" {
				if idx := findSubjectByID(sub.ID); idx >= 0 && d.Subjects[idx].Teacher == "" {
					d.Subjects[idx].Teacher = es.Teacher
					d.Subjects[idx].UpdatedAt = now
				}
			}
			subjectNameByExtID[extID] = sub.Name
			if len(d.Subjects) > prevSubCount {
				res.AddedSubjects++
			}
			plan.Upserts = append(plan.Upserts, storage.ExternalLink{
				EntityType:  "subject",
				ExternalID:  extID,
				LocalID:     sub.ID,
				ContentHash: hash,
				SyncedAt:    now,
			})
		}

		// 4. Grades (strict Value100, frozen-period protection, retroactive teacher edit/delete).
		seenGradeExtIDs := map[string]bool{}
		findGradeIdx := func(id int) int {
			for i := range d.Grades {
				if d.Grades[i].ID == id && d.Grades[i].AcademicYear == year {
					return i
				}
			}
			return -1
		}
		for _, eg := range bundle.Grades {
			if eg.Value100 <= 0 || eg.ExternalID == "" {
				continue
			}
			seenGradeExtIDs[eg.ExternalID] = true
			subName := resolveSubjectName(eg.SubjectID, eg.SubjectName)
			if subName == "" {
				continue
			}
			dt := parseDateInLoc(eg.Date, now)
			period := inferPeriodForDate(d, year, dt, eg.PeriodIndex)
			if period > 0 && d.IsPeriodFrozenForYear(year, period) {
				res.SkippedFrozen++
				continue
			}
			wt := domain.NormalizeWeight(eg.Weight)
			cat := domain.NormalizeGradeCategory(eg.Category)
			hash := hashContent(subName, fmt.Sprintf("%d", eg.Value100), fmt.Sprintf("%.2f", wt), fmt.Sprintf("%d", period), cat, eg.Comment, dt.Format("2006-01-02"))

			if l, ok := getLink("grade", eg.ExternalID); ok {
				idx := findGradeIdx(l.LocalID)
				if idx >= 0 {
					// Frozen check on existing grade's period too!
					if d.Grades[idx].Period > 0 && d.IsPeriodFrozenForYear(year, d.Grades[idx].Period) {
						res.SkippedFrozen++
						continue
					}
					if l.ContentHash != hash {
						oldVal := domain.FormatGradeValue(d.Grades[idx].Value100, d.YearConfigFor(year).GradingScale)
						newVal := domain.FormatGradeValue(eg.Value100, d.YearConfigFor(year).GradingScale)
						d.UpdateGradeByID(l.LocalID, domain.GradeInput{
							AcademicYear: year,
							Subject:      subName,
							Value100:     eg.Value100,
							Weight:       wt,
							Period:       period,
							Category:     cat,
							Comment:      eg.Comment,
							Draft:        false,
							Date:         dt,
						}, now)
						if oldVal != newVal {
							res.ChangedGrades = append(res.ChangedGrades, GradeChangeNotification{
								Subject: subName,
								OldVal:  oldVal,
								NewVal:  newVal,
								Date:    dt.Format("2006-01-02"),
							})
						}
						res.UpdatedGrades++
						plan.Upserts = append(plan.Upserts, storage.ExternalLink{
							EntityType:  "grade",
							ExternalID:  eg.ExternalID,
							LocalID:     l.LocalID,
							ContentHash: hash,
							SyncedAt:    now,
						})
					}
					continue
				}
			}

			beforeAvg := d.ComputeSubjectBreakdown(subName, period, false).Average
			gid := d.AddGrade(domain.GradeInput{
				AcademicYear: year,
				Subject:      subName,
				Value100:     eg.Value100,
				Weight:       wt,
				Period:       period,
				Category:     cat,
				Comment:      eg.Comment,
				Draft:        false,
				Date:         dt,
			}, now)
			afterBr := d.ComputeSubjectBreakdown(subName, period, false)
			res.AddedGrades++
			rawVal := eg.RawValue
			if rawVal == "" {
				rawVal = domain.FormatGradeValue(eg.Value100, d.YearConfigFor(year).GradingScale)
			}
			neededNext := 0
			nextTarget := 0
			yc := d.YearConfigFor(year)
			spec := yc.ScaleSpec()
			if afterBr.Average > 0 && afterBr.Average < yc.Thresholds[2] {
				nextTarget = spec.TargetMarks100[2]
				neededNext = domain.GradesNeededFor(afterBr.WeightedSum, afterBr.TotalWeight, yc.ThresholdHundredths(3), spec.Max100, 100)
			}
			res.NewGrades = append(res.NewGrades, NewGradeNotification{
				Subject:       subName,
				RawValue:      rawVal,
				Value100:      eg.Value100,
				Weight:        wt,
				Category:      cat,
				Comment:       eg.Comment,
				Date:          dt.Format("2006-01-02"),
				BeforeAvg:     beforeAvg,
				AfterAvg:      afterBr.Average,
				NeededForNext: neededNext,
				NextTarget:    nextTarget,
			})
			plan.Upserts = append(plan.Upserts, storage.ExternalLink{
				EntityType:  "grade",
				ExternalID:  eg.ExternalID,
				LocalID:     gid,
				ContentHash: hash,
				SyncedAt:    now,
			})
		}

		// Handle retroactive teacher deletions in non-frozen periods inside [DateFrom, DateTo].
		if opts.AllowDeleteMissing && bundle.DateFrom != "" && bundle.DateTo != "" {
			for extID, l := range linkIdx["grade"] {
				if seenGradeExtIDs[extID] {
					continue
				}
				idx := findGradeIdx(l.LocalID)
				if idx < 0 {
					plan.Deletes = append(plan.Deletes, storage.ExternalLinkDelete{EntityType: "grade", ExternalID: extID})
					continue
				}
				gr := d.Grades[idx]
				ds := gr.Date.Format("2006-01-02")
				if ds < bundle.DateFrom || ds > bundle.DateTo {
					continue
				}
				if gr.Period > 0 && d.IsPeriodFrozenForYear(year, gr.Period) {
					res.SkippedFrozen++
					continue
				}
				if d.DeleteGradeByID(gr.ID, now) {
					res.DeletedGrades++
					res.ChangedGrades = append(res.ChangedGrades, GradeChangeNotification{
						Subject: gr.Subject,
						OldVal:  domain.FormatGradeValue(gr.Value100, d.YearConfigFor(year).GradingScale),
						Date:    ds,
						Deleted: true,
					})
				}
				plan.Deletes = append(plan.Deletes, storage.ExternalLinkDelete{EntityType: "grade", ExternalID: extID})
			}
		}

		// 4b. Final / attestation grades (strictly isolated from current weighted averages).
		for _, ef := range bundle.FinalGrades {
			subName := resolveSubjectName(ef.SubjectID, ef.SubjectName)
			if subName == "" || (ef.Value100 <= 0 && strings.TrimSpace(ef.RawValue) == "") {
				continue
			}
			if ef.Kind == domain.FinalKindPeriod && ef.PeriodIndex > 0 && d.IsPeriodFrozenForYear(year, ef.PeriodIndex) {
				res.SkippedFrozen++
				continue
			}
			fgID := d.UpsertFinalGrade(domain.FinalGrade{
				AcademicYear: year,
				Subject:      subName,
				Kind:         ef.Kind,
				Period:       ef.PeriodIndex,
				Value100:     ef.Value100,
				RawValue:     ef.RawValue,
				Source:       "sync",
				Comment:      ef.Comment,
			}, now)
			extID := ef.ExternalID
			if extID == "" {
				extID = fmt.Sprintf("fg-%s-%s-%d", subName, ef.Kind, ef.PeriodIndex)
			}
			hash := hashContent(subName, ef.Kind, fmt.Sprintf("%d", ef.PeriodIndex), ef.RawValue, fmt.Sprintf("%d", ef.Value100))
			prev, existed := getLink("final_grade", extID)
			if !existed {
				res.AddedFinalGrades++
				res.NewFinalGrades = append(res.NewFinalGrades, domain.FinalGrade{
					ID:           fgID,
					AcademicYear: year,
					Subject:      subName,
					Kind:         ef.Kind,
					Period:       ef.PeriodIndex,
					Value100:     ef.Value100,
					RawValue:     ef.RawValue,
					Comment:      ef.Comment,
				})
				plan.Upserts = append(plan.Upserts, storage.ExternalLink{
					EntityType: "final_grade", ExternalID: extID, LocalID: fgID, ContentHash: hash, SyncedAt: now,
				})
			} else if prev.ContentHash != hash {
				plan.Upserts = append(plan.Upserts, storage.ExternalLink{
					EntityType: "final_grade", ExternalID: extID, LocalID: fgID, ContentHash: hash, SyncedAt: now,
				})
			}
		}

		// 5. Attendance (strictly isolated from grades).
		findAttIdx := func(id int) int {
			for i := range d.Attendance {
				if d.Attendance[i].ID == id && d.Attendance[i].AcademicYear == year {
					return i
				}
			}
			return -1
		}
		for _, ea := range bundle.Attendance {
			if ea.ExternalID == "" {
				continue
			}
			subName := resolveSubjectName(ea.SubjectID, ea.SubjectName)
			if subName == "" {
				continue
			}
			dt := parseDateInLoc(ea.Date, now)
			period := inferPeriodForDate(d, year, dt, ea.PeriodIndex)
			lessons := ea.Lessons
			if lessons <= 0 {
				lessons = 1
			}
			hash := hashContent(subName, ea.Kind, ea.Reason, dt.Format("2006-01-02"), fmt.Sprintf("%d", lessons))
			if l, ok := getLink("attendance", ea.ExternalID); ok {
				if idx := findAttIdx(l.LocalID); idx >= 0 {
					if l.ContentHash != hash {
						d.UpdateAttendanceByID(l.LocalID, domain.AttendanceInput{
							AcademicYear: year,
							Subject:      subName,
							Period:       period,
							Kind:         ea.Kind,
							Lessons:      lessons,
							Reason:       ea.Reason,
							Date:         dt,
						}, now)
						res.UpdatedAttendance++
						plan.Upserts = append(plan.Upserts, storage.ExternalLink{
							EntityType: "attendance", ExternalID: ea.ExternalID, LocalID: l.LocalID, ContentHash: hash, SyncedAt: now,
						})
					}
					continue
				}
			}
			aid := d.AddAttendance(domain.AttendanceInput{
				AcademicYear: year,
				Subject:      subName,
				Period:       period,
				Kind:         ea.Kind,
				Lessons:      lessons,
				Reason:       ea.Reason,
				Date:         dt,
			}, now)
			res.AddedAttendance++
			plan.Upserts = append(plan.Upserts, storage.ExternalLink{
				EntityType: "attendance", ExternalID: ea.ExternalID, LocalID: aid, ContentHash: hash, SyncedAt: now,
			})
		}

		// 6. Remarks (strictly isolated from grades).
		findRemIdx := func(id int) int {
			for i := range d.Remarks {
				if d.Remarks[i].ID == id && d.Remarks[i].AcademicYear == year {
					return i
				}
			}
			return -1
		}
		for _, er := range bundle.Remarks {
			if er.ExternalID == "" || strings.TrimSpace(er.Text) == "" {
				continue
			}
			subName := resolveSubjectName(er.SubjectID, er.SubjectName)
			if subName == "" {
				continue
			}
			dt := parseDateInLoc(er.Date, now)
			period := inferPeriodForDate(d, year, dt, er.PeriodIndex)
			if period > 0 && d.IsPeriodFrozenForYear(year, period) {
				res.SkippedFrozen++
				continue
			}
			hash := hashContent(subName, er.Text, er.Topic, fmt.Sprintf("%d", period), dt.Format("2006-01-02"))
			if l, ok := getLink("remark", er.ExternalID); ok {
				if idx := findRemIdx(l.LocalID); idx >= 0 {
					if d.Remarks[idx].Period > 0 && d.IsPeriodFrozenForYear(year, d.Remarks[idx].Period) {
						res.SkippedFrozen++
						continue
					}
					if l.ContentHash != hash {
						// Preserve local Resolved flag!
						d.UpdateRemarkByID(l.LocalID, domain.RemarkInput{
							AcademicYear: year,
							Subject:      subName,
							Period:       period,
							Text:         er.Text,
							Topic:        er.Topic,
							Resolved:     d.Remarks[idx].Resolved,
							Date:         dt,
						}, now)
						res.UpdatedRemarks++
						plan.Upserts = append(plan.Upserts, storage.ExternalLink{
							EntityType: "remark", ExternalID: er.ExternalID, LocalID: l.LocalID, ContentHash: hash, SyncedAt: now,
						})
					}
					continue
				}
			}
			rid := d.AddRemark(domain.RemarkInput{
				AcademicYear: year,
				Subject:      subName,
				Period:       period,
				Text:         er.Text,
				Topic:        er.Topic,
				Date:         dt,
			}, now)
			res.AddedRemarks++
			plan.Upserts = append(plan.Upserts, storage.ExternalLink{
				EntityType: "remark", ExternalID: er.ExternalID, LocalID: rid, ContentHash: hash, SyncedAt: now,
			})
		}

		// 7. Homeworks — NON-DESTRUCTIVE: NEVER overwrite Done, Subtasks, Tags, EstMinutes, Priority, Recurrence!
		findHWIdx := func(id int) int {
			for i := range d.Homeworks {
				if d.Homeworks[i].ID == id && d.Homeworks[i].AcademicYear == year {
					return i
				}
			}
			return -1
		}
		for _, eh := range bundle.Homeworks {
			if eh.ExternalID == "" || strings.TrimSpace(eh.Task) == "" {
				continue
			}
			subName := resolveSubjectName(eh.SubjectID, eh.SubjectName)
			if subName == "" {
				continue
			}
			due := strings.TrimSpace(eh.DueDate)
			if due == "" {
				due = now.Format("2006-01-02")
			}
			hash := hashContent(subName, eh.Task, due, eh.Link)
			if l, ok := getLink("homework", eh.ExternalID); ok {
				if idx := findHWIdx(l.LocalID); idx >= 0 {
					if l.ContentHash != hash {
						cur := d.Homeworks[idx]
						link := eh.Link
						if link == "" {
							link = cur.Link
						}
						// UpdateHomeworkByID only updates metadata fields — Done, Subtasks, Notes & DismissedAssessment remain intact.
						dismissed := cur.DismissedAssessment
						d.UpdateHomeworkByID(l.LocalID, domain.HomeworkInput{
							AcademicYear:        year,
							Subject:             subName,
							Task:                eh.Task,
							DueDate:             due,
							Priority:            cur.Priority,
							Recurrence:          cur.Recurrence,
							EstMinutes:          cur.EstMinutes,
							Tags:                slices.Clone(cur.Tags),
							Link:                link,
							Notes:               cur.Notes,
							DismissedAssessment: &dismissed,
						}, now)
						res.UpdatedHomeworks++
						plan.Upserts = append(plan.Upserts, storage.ExternalLink{
							EntityType: "homework", ExternalID: eh.ExternalID, LocalID: l.LocalID, ContentHash: hash, SyncedAt: now,
						})
					}
					continue
				}
			}
			hid := d.AddHomework(domain.HomeworkInput{
				AcademicYear: year,
				Subject:      subName,
				Task:         eh.Task,
				DueDate:      due,
				Link:         eh.Link,
			}, now)
			res.AddedHomeworks++
			plan.Upserts = append(plan.Upserts, storage.ExternalLink{
				EntityType: "homework", ExternalID: eh.ExternalID, LocalID: hid, ContentHash: hash, SyncedAt: now,
			})
		}

		// 8. Derive weekly schedule & bell schedule from most frequent week + 14-day overrides.
		if len(bundle.Lessons) > 0 {
			// Backfill Subject.Teacher from lesson metadata when the portal only returns teachers on lessons.
			for _, el := range bundle.Lessons {
				tName := strings.TrimSpace(el.Teacher)
				if tName == "" {
					continue
				}
				subName := resolveSubjectName(el.SubjectID, el.SubjectName)
				if subName == "" {
					continue
				}
				for si := range d.Subjects {
					if d.Subjects[si].AcademicYear == year && strings.EqualFold(d.Subjects[si].Name, subName) && strings.TrimSpace(d.Subjects[si].Teacher) == "" {
						d.Subjects[si].Teacher = tName
						d.Subjects[si].UpdatedAt = now
						res.UpdatedSubjects++
						break
					}
				}
			}
			deriveScheduleAndBells(d, year, bundle.Lessons, resolveSubjectName, getLink, &plan, &res, now)
		}

		return plan, nil
	})
	if err != nil {
		res.Error = err.Error()
		return res, err
	}
	return res, nil
}

func deriveScheduleAndBells(
	d *domain.Diary,
	year string,
	lessons []providers.ExternalLesson,
	resolveSubjectName func(extID, fallback string) string,
	getLink func(et, extID string) (storage.ExternalLink, bool),
	plan *storage.SyncLinkPlan,
	res *SyncResult,
	now time.Time,
) {
	// Base weekly schedule & bells: prefer recent 21-day window so old bell shifts or term changes
	// never create duplicate lessons or mix stale 40/45-minute durations.
	cutoff := now.AddDate(0, 0, -21).Format("2006-01-02")
	horizon := now.AddDate(0, 0, 14).Format("2006-01-02")
	var sample []providers.ExternalLesson
	for _, ls := range lessons {
		if !ls.Canceled && ls.StartTime != "" && ls.Date >= cutoff && ls.Date <= horizon {
			sample = append(sample, ls)
		}
	}
	if len(sample) == 0 {
		for _, ls := range lessons {
			if !ls.Canceled && ls.StartTime != "" {
				sample = append(sample, ls)
			}
		}
	}

	// Bells: derive from the same recent sample so old term durations don't leak in.
	type bellKey struct {
		start string
		end   string
	}
	parseMin := func(hhmm string) (int, bool) {
		var h, m int
		if _, err := fmt.Sscanf(hhmm, "%d:%d", &h, &m); err != nil {
			return 0, false
		}
		if h < 0 || h > 23 || m < 0 || m > 59 {
			return 0, false
		}
		return h*60 + m, true
	}
	bellCounts := map[int]map[bellKey]int{}
	durCounts := map[int]int{}
	for _, ls := range sample {
		if ls.StartTime != "" && ls.EndTime != "" {
			if sm, ok1 := parseMin(ls.StartTime); ok1 {
				if em, ok2 := parseMin(ls.EndTime); ok2 && em > sm && em-sm >= 15 && em-sm <= 180 {
					durCounts[em-sm]++
				}
			}
		}
		if ls.LessonNumber >= 1 && ls.LessonNumber <= 12 && ls.StartTime != "" && ls.EndTime != "" {
			if bellCounts[ls.LessonNumber] == nil {
				bellCounts[ls.LessonNumber] = map[bellKey]int{}
			}
			bellCounts[ls.LessonNumber][bellKey{ls.StartTime, ls.EndTime}]++
		}
	}
	// Sync default LessonDurationMin to the portal's dominant recent duration so shifted
	// start times without a bell slot match portal reality instead of hardcoded 45 min.
	bestDur, bestDurN := 0, 0
	for dur, n := range durCounts {
		if n > bestDurN || (n == bestDurN && dur < bestDur) {
			bestDurN = n
			bestDur = dur
		}
	}
	if bestDur >= 15 && bestDur <= 180 && d.Settings.LessonDurationMin != bestDur {
		d.Settings.LessonDurationMin = bestDur
	}
	for num, counts := range bellCounts {
		var best bellKey
		bestN := 0
		for k, n := range counts {
			if n > bestN {
				bestN = n
				best = k
			}
		}
		if best.start != "" && best.end != "" {
			d.UpsertBellSlotForYear(year, num, best.start, best.end, now)
		}
	}

	type slotKey struct {
		day int
		num int // lesson_number if >0, else encoded HHMM negative
	}
	type slotVal struct {
		start   string
		subject string
		room    string
	}
	slotCounts := map[slotKey]map[slotVal]int{}
	for _, ls := range sample {
		dt, err := time.Parse("2006-01-02", ls.Date)
		if err != nil {
			continue
		}
		wd := (int(dt.Weekday()) + 6) % 7 // Mon=0..Sun=6
		if wd >= domain.WeekdayCount {
			continue
		}
		subName := resolveSubjectName(ls.SubjectID, ls.SubjectName)
		if subName == "" {
			continue
		}
		keyNum := ls.LessonNumber
		if keyNum <= 0 {
			// Fallback key from HH:MM when portal omits lesson number.
			hh, mm := 0, 0
			_, _ = fmt.Sscanf(ls.StartTime, "%d:%d", &hh, &mm)
			keyNum = -(hh*60 + mm + 1)
		}
		sk := slotKey{day: wd, num: keyNum}
		sv := slotVal{start: ls.StartTime, subject: subName, room: ls.Room}
		if slotCounts[sk] == nil {
			slotCounts[sk] = map[slotVal]int{}
		}
		slotCounts[sk][sv]++
	}

	type timeKey struct {
		day   int
		start string
	}
	// Deduplicate any stale/shifted synced base schedule slots before writing the fresh weekly grid.
	desired := map[timeKey]slotVal{}
	for sk, counts := range slotCounts {
		var best slotVal
		bestN := 0
		for v, n := range counts {
			if n > bestN || (n == bestN && v.start < best.start) {
				bestN = n
				best = v
			}
		}
		if best.subject == "" || best.start == "" {
			continue
		}
		desired[timeKey{day: sk.day, start: best.start}] = best
	}

	// Only replace WeekAll base slots for the active year when we derived a non-empty grid,
	// preserving odd/even parity manual lessons and remapping ScheduleOverrides.LessonID.
	baseByKey := map[timeKey]domain.Lesson{}
	if len(desired) > 0 {
		oldByKey := map[int]timeKey{}
		kept := d.Schedule[:0]
		for _, existing := range d.Schedule {
			if existing.AcademicYear != year || existing.WeekParity != domain.WeekAll {
				kept = append(kept, existing)
				continue
			}
			oldByKey[existing.ID] = timeKey{day: existing.Day, start: existing.StartTime}
		}
		d.Schedule = kept
		for tk, best := range desired {
			lid := d.AddLesson(domain.LessonInput{
				AcademicYear: year,
				Day:          tk.day,
				StartTime:    tk.start,
				Subject:      best.subject,
				Room:         best.room,
				WeekParity:   domain.WeekAll,
			}, now)
			if lid > 0 {
				res.AddedLessons++
				baseByKey[tk] = domain.Lesson{
					ID:           lid,
					AcademicYear: year,
					Day:          tk.day,
					StartTime:    tk.start,
					Subject:      best.subject,
					Room:         best.room,
				}
			}
		}
		for i := range d.ScheduleOverrides {
			if d.ScheduleOverrides[i].AcademicYear != year || d.ScheduleOverrides[i].LessonID == 0 {
				continue
			}
			if tk, ok := oldByKey[d.ScheduleOverrides[i].LessonID]; ok {
				if nl, ok2 := baseByKey[tk]; ok2 {
					d.ScheduleOverrides[i].LessonID = nl.ID
				}
			}
		}
	} else {
		for _, existing := range d.Schedule {
			if existing.AcademicYear == year {
				baseByKey[timeKey{day: existing.Day, start: existing.StartTime}] = existing
			}
		}
	}

	// Record discrepancies for [today, today+14d] as schedule_overrides.
	todayStr := now.Format("2006-01-02")
	horizonStr := now.AddDate(0, 0, 14).Format("2006-01-02")
	for _, ls := range lessons {
		if ls.Date < todayStr || ls.Date > horizonStr || ls.StartTime == "" {
			continue
		}
		dt, err := time.Parse("2006-01-02", ls.Date)
		if err != nil {
			continue
		}
		wd := (int(dt.Weekday()) + 6) % 7
		if wd >= domain.WeekdayCount {
			continue
		}
		subName := resolveSubjectName(ls.SubjectID, ls.SubjectName)
		base, hasBase := baseByKey[timeKey{day: wd, start: ls.StartTime}]
		needsOverride := false
		if ls.Canceled && hasBase {
			needsOverride = true
		} else if hasBase && (base.Subject != subName || (ls.Room != "" && base.Room != ls.Room)) {
			needsOverride = true
		} else if !hasBase && !ls.Canceled && subName != "" {
			needsOverride = true
		}
		if !needsOverride {
			continue
		}
		ovKey := fmt.Sprintf("ov-%s-%s", ls.Date, ls.ExternalID)
		if _, exists := getLink("override", ovKey); exists {
			continue
		}
		lessonID := 0
		if hasBase {
			lessonID = base.ID
		}
		oid := d.AddScheduleOverride(domain.ScheduleOverrideInput{
			AcademicYear: year,
			Date:         ls.Date,
			LessonID:     lessonID,
			Canceled:     ls.Canceled,
			StartTime:    ls.StartTime,
			Subject:      subName,
			Room:         ls.Room,
			Notes:        ls.Topic,
		}, now)
		if oid > 0 {
			res.AddedOverrides++
			plan.Upserts = append(plan.Upserts, storage.ExternalLink{
				EntityType:  "override",
				ExternalID:  ovKey,
				LocalID:     oid,
				ContentHash: hashContent(ls.Date, subName, ls.Room, fmt.Sprintf("%v", ls.Canceled)),
				SyncedAt:    now,
			})
		}
	}
}

// SyncScheduler runs periodic background synchronization across enabled provider accounts.
type SyncScheduler struct {
	mu           sync.Mutex
	inFlight     map[int64]bool
	store        storage.ProviderStore
	secrets      secrets.Store
	registry     *providers.Registry
	nowFn        func() time.Time
	onResult     func(res SyncResult, err error)
	offlineCheck func() bool
}

// SetOfflineCheck registers an optional callback that pauses scheduled polling
// when the user has enabled Offline Mode.
func (s *SyncScheduler) SetOfflineCheck(fn func() bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.offlineCheck = fn
}

// NewSyncScheduler creates a background poller with duplicate-run protection.
func NewSyncScheduler(
	store storage.ProviderStore,
	secretStore secrets.Store,
	registry *providers.Registry,
	nowFn func() time.Time,
	onResult func(res SyncResult, err error),
) *SyncScheduler {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &SyncScheduler{
		inFlight: make(map[int64]bool),
		store:    store,
		secrets:  secretStore,
		registry: registry,
		nowFn:    nowFn,
		onResult: onResult,
	}
}

// SyncNow triggers a single-flight sync for accountID, returning an error if already running.
func (s *SyncScheduler) SyncNow(ctx context.Context, accountID int64, dryRun bool) (SyncResult, error) {
	s.mu.Lock()
	if s.inFlight[accountID] {
		s.mu.Unlock()
		return SyncResult{AccountID: accountID}, fmt.Errorf("sync already in progress")
	}
	s.inFlight[accountID] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.inFlight, accountID)
		s.mu.Unlock()
	}()

	res, err := SyncAccount(ctx, s.store, s.secrets, s.registry, accountID, SyncOptions{
		DryRun:             dryRun,
		Now:                s.nowFn(),
		AllowDeleteMissing: true,
	})
	if err == nil && !dryRun && len(res.ChangedGrades) > 0 {
		if st, ok := s.store.(storage.Store); ok {
			_ = AppendGradeChanges(st.Path(), res.Provider, res.ChangedGrades, s.nowFn())
		}
	}
	if s.onResult != nil {
		s.onResult(res, err)
	}
	return res, err
}

// IsRunning reports whether accountID currently has an active sync.
func (s *SyncScheduler) IsRunning(accountID int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inFlight[accountID]
}

// Start runs the periodic polling loop until ctx is canceled.
func (s *SyncScheduler) Start(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

func (s *SyncScheduler) tick(ctx context.Context) {
	s.mu.Lock()
	offlineFn := s.offlineCheck
	s.mu.Unlock()
	if offlineFn != nil && offlineFn() {
		return
	}
	accounts, err := s.store.ListProviderAccounts()
	if err != nil {
		return
	}
	now := s.nowFn()
	hour := now.Hour()

	var diary *domain.Diary
	if st, ok := s.store.(storage.Store); ok {
		diary, _ = st.Load()
	}

	for _, acct := range accounts {
		if !acct.Enabled || acct.Status == "expired" || acct.Status == "paused" {
			continue
		}
		if acct.PauseNight && (hour >= 23 || hour < 7) {
			continue
		}
		if acct.PauseHolidays && diary != nil {
			if _, onHoliday := diary.IsHoliday(diary.OperationalYear(), now); onHoliday {
				continue
			}
		}
		interval := time.Duration(acct.PollIntervalMin) * time.Minute
		if interval <= 0 {
			interval = 30 * time.Minute
		}
		if !acct.LastSyncAt.IsZero() && now.Sub(acct.LastSyncAt) < interval {
			continue
		}
		_, _ = s.SyncNow(ctx, acct.ID, false)
	}
}
