package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/storage"
	"ediary/internal/tui"
)

type cliApp struct {
	stdout    io.Writer
	stderr    io.Writer
	now       func() time.Time
	launchTUI func(d *domain.Diary, st storage.Store, reg *tui.ThemeRegistry, opts []tui.ModelOption) error
}

func newCLIApp(stdout, stderr io.Writer) *cliApp {
	return &cliApp{
		stdout: stdout,
		stderr: stderr,
		now:    time.Now,
		launchTUI: func(d *domain.Diary, st storage.Store, reg *tui.ThemeRegistry, opts []tui.ModelOption) error {
			allOpts := append([]tui.ModelOption{tui.WithThemeRegistry(reg)}, opts...)
			model := tui.NewModel(d, st, allOpts...)
			_, err := tea.NewProgram(model).Run()
			return err
		},
	}
}

func (a *cliApp) currentTime() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

// run parses args and executes headless or interactive commands, returning an exit code (0 = OK).
func (a *cliApp) run(args []string) int {
	fs := flag.NewFlagSet("ediary", flag.ContinueOnError)
	fs.SetOutput(a.stderr)

	dataPath := fs.String("file", storage.DefaultDBFile, "path to diary storage file (.db/.sqlite or .json)")
	langFlag := fs.String("lang", "", "UI/report language override: en (default) or ru")
	yearFlag := fs.String("year", "", "academic year target (e.g. 2026/2027); does not alter stored active year")
	exportPath := fs.String("export", "", "export report/bundle without launching TUI (.json, .md, .html, .csv, .ics, .zip)")
	importCSV := fs.String("import-csv", "", "append grades and remarks (!) from a CSV file without launching TUI")
	skipDuplicates := fs.Bool("skip-duplicates", true, "skip duplicate grades and remarks when running -import-csv")
	period := fs.Int("period", 0, "period filter for CLI export/summary/quick-grade/log-attendance (0 = all / auto)")
	freezePeriod := fs.Int("freeze-period", 0, "freeze a closed academic period snapshot (1–N) into archive and exit")
	includeDrafts := fs.Bool("include-drafts", false, "include draft/forecast grades in statistics, summary, export, and TUI")
	noNotify := fs.Bool("no-notify", false, "disable OS desktop notifications for Pomodoro timer in this session")
	quickGrade := fs.String("quick-grade", "", "log a grade or remark (!) from CLI: \"Subject:Value[:Weight[:[@cat ]Comment[:draft]]]\" or \"Subject:!:Text\"")
	logStudy := fs.String("log-study", "", "log a focus session from CLI without TUI: \"Subject:Minutes[:Notes]\"")
	logAttendance := fs.String("log-attendance", "", "log an absence or tardiness from CLI: \"Subject:Kind[:Lessons[:Reason]]\"")
	restorePath := fs.String("restore", "", "restore diary from a backup snapshot (.db or .json) and exit")
	showSummary := fs.Bool("summary", false, "print a concise summary to stdout and exit")
	runBackup := fs.Bool("backup", false, "create a timestamped backup of the storage file and exit")
	completionShell := fs.String("completion", "", "print shell completion script for bash, zsh, or fish and exit")
	showVersion := fs.Bool("version", false, "print application version and exit")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if *showVersion {
		fmt.Fprintf(a.stdout, "ediary v%s\n", tui.Version)
		return 0
	}

	if strings.TrimSpace(*completionShell) != "" {
		script, err := generateCompletion(*completionShell)
		if err != nil {
			fmt.Fprintf(a.stderr, "Completion error: %v\n", err)
			return 1
		}
		fmt.Fprint(a.stdout, script)
		return 0
	}

	now := a.currentTime()
	initialLang := i18n.LangEN
	if strings.TrimSpace(*langFlag) != "" {
		initialLang = i18n.NormalizeLang(*langFlag)
	}

	hasRestore := strings.TrimSpace(*restorePath) != ""
	hasMutate := *freezePeriod != 0 ||
		strings.TrimSpace(*importCSV) != "" ||
		strings.TrimSpace(*quickGrade) != "" ||
		strings.TrimSpace(*logStudy) != "" ||
		strings.TrimSpace(*logAttendance) != ""
	hasWrite := hasRestore || hasMutate || *runBackup
	hasRead := strings.TrimSpace(*exportPath) != "" || *showSummary

	// ── Read-only headless commands (never create or mutate files) ───────────
	if !hasWrite && hasRead {
		st, err := storage.OpenReadOnly(*dataPath)
		if err != nil {
			fmt.Fprintf(a.stderr, "Failed to open storage: %v\n", err)
			return 1
		}
		defer st.Close()

		diary, err := st.Load()
		if err != nil {
			fmt.Fprintf(a.stderr, "Failed to load diary: %v\n", err)
			return 1
		}

		// Apply -year strictly in memory without promoting archive years to PrimaryYear.
		if strings.TrimSpace(*yearFlag) != "" {
			normYear := diary.EnsureAcademicYear(*yearFlag, now)
			diary.Settings.ActiveYear = normYear
		}

		yc := diary.ActiveYearConfig()
		if *period != 0 && (*period < 1 || *period > yc.PeriodCount()) {
			fmt.Fprintf(a.stderr, "Invalid -period: must be between 1 and %d for %s mode\n", yc.PeriodCount(), yc.PeriodMode)
			return 1
		}

		effectiveLang := diary.Settings.Language
		if strings.TrimSpace(*langFlag) != "" {
			effectiveLang = i18n.NormalizeLang(*langFlag)
		}
		tr := i18n.Get(effectiveLang)

		if strings.TrimSpace(*exportPath) != "" {
			out, err := storage.Export(diary, storage.ExportOptions{
				Period:        *period,
				Filename:      *exportPath,
				IncludeDrafts: *includeDrafts,
				Now:           now,
			}, tr)
			if err != nil {
				fmt.Fprintf(a.stderr, "Export failed: %v\n", err)
				return 1
			}
			fmt.Fprintf(a.stdout, "%s\n", fmt.Sprintf(tr.Status.Exported, out))
		}
		if *showSummary {
			fmt.Fprint(a.stdout, storage.FormatConsoleSummary(diary, *period, now, *includeDrafts, tr))
		}
		return 0
	}

	// ── Headless write commands (and optional trailing backup/export/summary) ─
	if hasWrite {
		// Handle -restore before opening *dataPath so corrupted or missing targets recover cleanly.
		if hasRestore {
			if code := a.runRestore(*dataPath, *restorePath, *langFlag); code != 0 {
				return code
			}
			if !hasMutate && !*runBackup && !hasRead {
				return 0
			}
		}

		// Standalone -backup must not create a brand-new demo DB for a missing path.
		if *runBackup && !hasMutate && !hasRestore && *dataPath != ":memory:" && !storage.FileExists(*dataPath) {
			fmt.Fprintf(a.stderr, "Backup failed: %v: %s\n", storage.ErrNotFound, storage.ExpandUserPath(*dataPath))
			return 1
		}

		st, err := storage.Open(*dataPath, initialLang)
		if err != nil {
			fmt.Fprintf(a.stderr, "Failed to open storage: %v\n", err)
			return 1
		}
		defer st.Close()

		diary, err := st.Load()
		if err != nil {
			fmt.Fprintf(a.stderr, "Failed to load diary: %v\n", err)
			return 1
		}

		effectiveLang := diary.Settings.Language
		if strings.TrimSpace(*langFlag) != "" {
			effectiveLang = i18n.NormalizeLang(*langFlag)
		}
		tr := i18n.Get(effectiveLang)

		// Resolve target academic year WITHOUT permanently switching diary.Settings.ActiveYear.
		targetYear := diary.ActiveYear()
		if strings.TrimSpace(*yearFlag) != "" {
			targetYear = diary.EnsureAcademicYear(*yearFlag, now)
		}
		yc := diary.YearConfigFor(targetYear)

		if *period != 0 && (*period < 1 || *period > yc.PeriodCount()) {
			fmt.Fprintf(a.stderr, "Invalid -period: must be between 1 and %d for %s mode\n", yc.PeriodCount(), yc.PeriodMode)
			return 1
		}
		if *freezePeriod != 0 && (*freezePeriod < 1 || *freezePeriod > yc.PeriodCount()) {
			fmt.Fprintf(a.stderr, "Invalid -freeze-period: must be between 1 and %d for %s mode\n", yc.PeriodCount(), yc.PeriodMode)
			return 1
		}

		mutated := false

		if strings.TrimSpace(*importCSV) != "" {
			res, err := storage.ImportGradesCSVDetailed(*importCSV, yc.GradingScale, yc.PeriodMode)
			if err != nil {
				fmt.Fprintf(a.stderr, "CSV import failed: %v\n", err)
				return 1
			}
			grades := res.Grades
			remarks := res.Remarks
			skippedDups := 0
			if *skipDuplicates {
				grades, remarks, skippedDups = storage.DeduplicateAgainstDiary(diary, targetYear, grades, remarks)
			}
			for _, g := range grades {
				diary.AddGrade(domain.GradeInput{
					AcademicYear: targetYear,
					Subject:      g.Subject,
					Value:        g.Value,
					Weight:       g.Weight,
					Period:       g.Period,
					Category:     g.Category,
					Comment:      g.Comment,
					Draft:        g.Draft,
					Date:         g.Date,
				}, now)
			}
			for _, r := range remarks {
				diary.AddRemark(domain.RemarkInput{
					AcademicYear: targetYear,
					Subject:      r.Subject,
					Period:       r.Period,
					Text:         r.Text,
					Resolved:     r.Resolved,
					Date:         r.Date,
				}, now)
			}
			total := len(grades) + len(remarks)
			if total > 0 {
				mutated = true
			}
			fmt.Fprintf(a.stdout, "%s\n", fmt.Sprintf(tr.Import.StatusCSVFmt, total, skippedDups, res.SkippedRows))
		}

		if strings.TrimSpace(*quickGrade) != "" {
			subj, val, weight, cat, comm, draft, isRemark, err := parseQuickGrade(*quickGrade, yc.GradingScale)
			if err != nil {
				fmt.Fprintf(a.stderr, "Invalid -quick-grade: %v\n", err)
				return 1
			}
			p := *period
			if p == 0 {
				p = domain.DefaultPeriod(now, yc.PeriodMode)
			}
			if isRemark {
				diary.AddRemark(domain.RemarkInput{
					AcademicYear: targetYear,
					Subject:      subj,
					Period:       p,
					Text:         comm,
					Date:         now,
				}, now)
				fmt.Fprintf(a.stdout, "%s\n", fmt.Sprintf(tr.Grades.StatusRemarkAdded, subj))
			} else {
				diary.AddGrade(domain.GradeInput{
					AcademicYear: targetYear,
					Subject:      subj,
					Value:        val,
					Weight:       weight,
					Period:       p,
					Category:     cat,
					Comment:      comm,
					Draft:        draft,
					Date:         now,
				}, now)
				fmt.Fprintf(a.stdout, "%s\n", fmt.Sprintf(tr.Grades.StatusAdded, domain.FormatGradeValue(val, yc.GradingScale), domain.FormatWeight(weight), subj))
			}
			mutated = true
		}

		if strings.TrimSpace(*logStudy) != "" {
			subj, mins, notes, err := parseLogStudy(*logStudy)
			if err != nil {
				fmt.Fprintf(a.stderr, "Invalid -log-study: %v\n", err)
				return 1
			}
			diary.AddStudySession(domain.StudySessionInput{
				Subject:     subj,
				Minutes:     mins,
				Notes:       notes,
				CompletedAt: now,
			}, now)
			mutated = true
			fmt.Fprintf(a.stdout, "%s\n", fmt.Sprintf(tr.Focus.StatusLogged, mins, tr.FormatStudySubject(subj)))
		}

		if strings.TrimSpace(*logAttendance) != "" {
			subj, kind, lessons, reason, err := parseLogAttendance(*logAttendance)
			if err != nil {
				fmt.Fprintf(a.stderr, "Invalid -log-attendance: %v\n", err)
				return 1
			}
			p := *period
			if p == 0 {
				p = domain.DefaultPeriod(now, yc.PeriodMode)
			}
			diary.AddAttendance(domain.AttendanceInput{
				AcademicYear: targetYear,
				Subject:      subj,
				Kind:         kind,
				Lessons:      lessons,
				Period:       p,
				Reason:       reason,
				Date:         now,
			}, now)
			mutated = true
			fmt.Fprintf(a.stdout, "%s\n", fmt.Sprintf(tr.Attendance.StatusAdded, tr.FormatAttendanceKind(kind), lessons, subj))
		}

		if *freezePeriod != 0 {
			pLabel := tr.PeriodLabel(*freezePeriod, yc.PeriodMode)
			if _, ok := diary.FreezePeriodForYear(targetYear, *freezePeriod, now); !ok {
				fmt.Fprintf(a.stderr, "%s\n", fmt.Sprintf(tr.Periods.StatusPeriodNoData, pLabel))
				return 1
			}
			mutated = true
			fmt.Fprintf(a.stdout, "%s\n", fmt.Sprintf(tr.Periods.StatusPeriodFrozen, pLabel))
		}

		if mutated {
			if err := st.Save(diary); err != nil {
				fmt.Fprintf(a.stderr, "Failed to save changes: %v\n", err)
				return 1
			}
		}

		if *runBackup {
			backupPath, err := st.Backup()
			if err != nil {
				fmt.Fprintf(a.stderr, "Backup failed: %v\n", err)
				return 1
			}
			fmt.Fprintf(a.stdout, "%s\n", fmt.Sprintf(tr.Status.BackupOK, backupPath))
		}

		if hasRead {
			// Apply -year strictly in memory after saving so stored ActiveYear stays unchanged.
			if strings.TrimSpace(*yearFlag) != "" {
				diary.Settings.ActiveYear = targetYear
			}
			if strings.TrimSpace(*exportPath) != "" {
				out, err := storage.Export(diary, storage.ExportOptions{
					Period:        *period,
					Filename:      *exportPath,
					IncludeDrafts: *includeDrafts,
					Now:           now,
				}, tr)
				if err != nil {
					fmt.Fprintf(a.stderr, "Export failed: %v\n", err)
					return 1
				}
				fmt.Fprintf(a.stdout, "%s\n", fmt.Sprintf(tr.Status.Exported, out))
			}
			if *showSummary {
				fmt.Fprint(a.stdout, storage.FormatConsoleSummary(diary, *period, now, *includeDrafts, tr))
			}
		}
		return 0
	}

	// ── Interactive TUI startup (Onboarding Wizard / DB Recovery / Main TUI) ─
	reg := tui.NewThemeRegistry()
	var (
		store         storage.Store
		diary         *domain.Diary
		startupStatus string
		err           error
	)

	if *dataPath != ":memory:" && !storage.FileExists(*dataPath) {
		var completed bool
		diary, completed, err = runOnboardingWizard(*dataPath, initialLang, reg)
		if err != nil {
			fmt.Fprintf(a.stderr, "Setup wizard error: %v\n", err)
			return 1
		}
		if !completed || diary == nil {
			return 0
		}
		store, err = storage.Open(*dataPath, diary.Settings.Language)
		if err != nil {
			fmt.Fprintf(a.stderr, "Failed to initialize storage: %v\n", err)
			return 1
		}
		if err := store.Save(diary); err != nil {
			_ = store.Close()
			fmt.Fprintf(a.stderr, "Failed to save initial diary: %v\n", err)
			return 1
		}
	} else {
		store, err = storage.Open(*dataPath, initialLang)
		if err == nil {
			diary, err = store.Load()
			if err != nil {
				_ = store.Close()
				store = nil
			}
		}
		if err != nil {
			if errors.Is(err, storage.ErrDatabaseCorrupted) {
				var ok bool
				store, diary, startupStatus, ok, err = runRecoveryFlow(*dataPath, err, initialLang, reg)
				if err != nil {
					fmt.Fprintf(a.stderr, "Recovery failed: %v\n", err)
					return 1
				}
				if !ok {
					return 1
				}
			} else {
				fmt.Fprintf(a.stderr, "Failed to open/load diary: %v\n", err)
				return 1
			}
		}
	}
	defer store.Close()

	// Session overrides applied cleanly in memory without overwriting stored preferences on exit/save.
	var opts []tui.ModelOption
	if strings.TrimSpace(*yearFlag) != "" {
		opts = append(opts, tui.WithSessionYear(*yearFlag))
	}
	if strings.TrimSpace(*langFlag) != "" {
		opts = append(opts, tui.WithSessionLang(*langFlag))
	}
	if *includeDrafts {
		opts = append(opts, tui.WithIncludeDrafts(true))
	}
	if *noNotify {
		opts = append(opts, tui.WithNotifyFunc(nil))
	}
	if startupStatus != "" {
		opts = append(opts, tui.WithInitialStatus(startupStatus))
	}

	if err := a.launchTUI(diary, store, reg, opts); err != nil {
		fmt.Fprintf(a.stderr, "TUI runtime error: %v\n", err)
		return 1
	}
	return 0
}

// runRestore validates backupPath first, safely backs up a healthy target or quarantines a corrupted one,
// and writes the restored diary into targetPath without generating demo data.
func (a *cliApp) runRestore(targetPath, backupPath, langFlag string) int {
	restored, err := storage.LoadBackup(backupPath)
	if err != nil {
		fmt.Fprintf(a.stderr, "Restore failed: %v\n", err)
		return 1
	}

	effectiveLang := restored.Settings.Language
	if strings.TrimSpace(langFlag) != "" {
		effectiveLang = i18n.NormalizeLang(langFlag)
	}
	tr := i18n.Get(effectiveLang)

	if targetPath != ":memory:" && storage.FileExists(targetPath) {
		existing, openErr := storage.Open(targetPath, effectiveLang)
		if openErr == nil {
			if _, loadErr := existing.Load(); loadErr != nil {
				_ = existing.Close()
				if errors.Is(loadErr, storage.ErrDatabaseCorrupted) {
					if _, qErr := storage.QuarantineCorrupted(targetPath); qErr != nil {
						fmt.Fprintf(a.stderr, "Restore aborted: quarantine failed: %v\n", qErr)
						return 1
					}
				} else {
					fmt.Fprintf(a.stderr, "Restore aborted: failed to inspect existing storage: %v\n", loadErr)
					return 1
				}
			} else {
				if _, bErr := existing.Backup(); bErr != nil {
					_ = existing.Close()
					fmt.Fprintf(a.stderr, "Restore aborted: safety backup failed: %v\n", bErr)
					return 1
				}
				if sErr := existing.Save(restored); sErr != nil {
					_ = existing.Close()
					fmt.Fprintf(a.stderr, "Save after restore failed: %v\n", sErr)
					return 1
				}
				_ = existing.Close()
				fmt.Fprintf(a.stdout, "%s\n", fmt.Sprintf(tr.Status.Restored, backupPath))
				return 0
			}
		} else if errors.Is(openErr, storage.ErrDatabaseCorrupted) || errors.Is(openErr, storage.ErrUnsupportedSchema) {
			if _, qErr := storage.QuarantineCorrupted(targetPath); qErr != nil {
				fmt.Fprintf(a.stderr, "Restore aborted: quarantine failed: %v\n", qErr)
				return 1
			}
		} else {
			fmt.Fprintf(a.stderr, "Restore aborted: failed to open target storage: %v\n", openErr)
			return 1
		}
	}

	st, err := storage.Open(targetPath, restored.Settings.Language)
	if err != nil {
		fmt.Fprintf(a.stderr, "Failed to open storage for restore: %v\n", err)
		return 1
	}
	defer st.Close()

	if err := st.Save(restored); err != nil {
		fmt.Fprintf(a.stderr, "Save after restore failed: %v\n", err)
		return 1
	}
	fmt.Fprintf(a.stdout, "%s\n", fmt.Sprintf(tr.Status.Restored, backupPath))
	return 0
}

func runOnboardingWizard(path, initialLang string, reg *tui.ThemeRegistry) (*domain.Diary, bool, error) {
	wiz := tui.NewOnboardingModel(path, initialLang, reg)
	finalModel, err := tea.NewProgram(wiz).Run()
	if err != nil {
		return nil, false, err
	}
	out, ok := finalModel.(tui.OnboardingModel)
	if !ok {
		return nil, false, nil
	}
	d, done := out.Result()
	return d, done, nil
}

func runRecoveryFlow(path string, openErr error, initialLang string, reg *tui.ThemeRegistry) (storage.Store, *domain.Diary, string, bool, error) {
	rec := tui.NewRecoveryModel(path, openErr, initialLang, reg)
	finalModel, err := tea.NewProgram(rec).Run()
	if err != nil {
		return nil, nil, "", false, err
	}
	out, ok := finalModel.(tui.RecoveryModel)
	if !ok {
		return nil, nil, "", false, nil
	}
	action, restoredDiary, note := out.Result()

	switch action {
	case tui.RecoveryRestored:
		st, err := storage.Open(path, restoredDiary.Settings.Language)
		if err != nil {
			return nil, nil, "", false, err
		}
		d, err := st.Load()
		if err != nil {
			_ = st.Close()
			return nil, nil, "", false, err
		}
		return st, d, note, true, nil

	case tui.RecoveryStartFresh:
		d, done, err := runOnboardingWizard(path, initialLang, reg)
		if err != nil || !done || d == nil {
			return nil, nil, "", false, err
		}
		st, err := storage.Open(path, d.Settings.Language)
		if err != nil {
			return nil, nil, "", false, err
		}
		if err := st.Save(d); err != nil {
			_ = st.Close()
			return nil, nil, "", false, err
		}
		return st, d, "", true, nil

	default:
		return nil, nil, "", false, nil
	}
}

// ── CLI Parsers & Shell Completion ───────────────────────────────────────────

func parseDraftFlag(token string, emptyComment bool) (draft bool, matched bool) {
	switch strings.ToLower(strings.TrimSpace(token)) {
	case "draft", "true", "yes", "да", "черновик":
		return true, true
	case "false", "no", "нет":
		return false, true
	case "1":
		if emptyComment {
			return true, true
		}
		return false, false
	case "0":
		if emptyComment {
			return false, true
		}
		return false, false
	default:
		return false, false
	}
}

func extractCommentCategory(comment string) (cat, cleaned string) {
	comment = strings.TrimSpace(comment)
	if !strings.HasPrefix(comment, "@") {
		return domain.GradeCatNone, comment
	}
	spaceIdx := strings.IndexAny(comment, " \t")
	var tag, rest string
	if spaceIdx < 0 {
		tag = comment[1:]
	} else {
		tag = comment[1:spaceIdx]
		rest = strings.TrimSpace(comment[spaceIdx+1:])
	}
	norm := domain.NormalizeGradeCategory(tag)
	if norm == domain.GradeCatNone {
		return domain.GradeCatNone, comment
	}
	return norm, rest
}

func parseQuickGrade(spec, gradingScale string) (subject string, value int, weight float64, category, comment string, draft, isRemark bool, err error) {
	parts := strings.SplitN(spec, ":", 4)
	if len(parts) < 2 {
		return "", 0, 0, "", "", false, false, fmt.Errorf("expected format \"Subject:Value[:Weight[:Comment[:draft]]]\" or \"Subject:!:Remark text\"")
	}
	subject = strings.TrimSpace(parts[0])
	if subject == "" {
		return "", 0, 0, "", "", false, false, fmt.Errorf("subject name cannot be empty")
	}

	valToken := strings.TrimSpace(parts[1])
	if valToken == "!" || strings.EqualFold(valToken, "remark") || strings.EqualFold(valToken, "замечание") {
		rest := strings.SplitN(spec, ":", 3)
		if len(rest) < 3 || strings.TrimSpace(rest[2]) == "" {
			return "", 0, 0, "", "", false, false, fmt.Errorf("remark requires text: \"Subject:!:Remark text\"")
		}
		return subject, 0, 1.0, domain.GradeCatNone, strings.TrimSpace(rest[2]), false, true, nil
	}

	var okVal bool
	value, okVal = domain.ParseGradeValue(valToken, gradingScale)
	if !okVal {
		scaleSpec := domain.GetScaleSpec(gradingScale)
		return "", 0, 0, "", "", false, false, fmt.Errorf("grade value %q is outside active scale %s (%d–%d) or '!' for remark",
			valToken, scaleSpec.ID, scaleSpec.Min, scaleSpec.Max)
	}

	weight = 1.0
	explicitWeight := false
	if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
		wStr := strings.ReplaceAll(strings.TrimSpace(parts[2]), ",", ".")
		w, parseErr := strconv.ParseFloat(wStr, 64)
		if parseErr != nil || w < domain.MinWeight || w > domain.MaxWeight {
			return "", 0, 0, "", "", false, false, fmt.Errorf("weight must be between %.1f and %.1f", domain.MinWeight, domain.MaxWeight)
		}
		weight = domain.NormalizeWeight(w)
		explicitWeight = true
	}

	if len(parts) == 4 {
		rest := parts[3]
		if lastColon := strings.LastIndex(rest, ":"); lastColon >= 0 {
			prefix := strings.TrimSpace(rest[:lastColon])
			tail := rest[lastColon+1:]
			if flagVal, ok := parseDraftFlag(tail, prefix == ""); ok {
				comment = prefix
				draft = flagVal
			} else {
				comment = strings.TrimSpace(rest)
			}
		} else {
			comment = strings.TrimSpace(rest)
		}
	}

	category, comment = extractCommentCategory(comment)
	if !explicitWeight && category != domain.GradeCatNone {
		if defW := domain.DefaultWeightForCategory(category); defW > 0 {
			weight = defW
		}
	}

	return subject, value, weight, category, comment, draft, false, nil
}

func parseLogStudy(spec string) (subject string, minutes int, notes string, err error) {
	parts := strings.SplitN(spec, ":", 3)
	if len(parts) < 2 {
		return "", 0, "", fmt.Errorf("expected format \"Subject:Minutes[:Notes]\"")
	}
	subject = strings.TrimSpace(parts[0])
	if subject == "" {
		return "", 0, "", fmt.Errorf("subject name cannot be empty")
	}
	minutes, err = strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil || minutes < 1 || minutes > 600 {
		return "", 0, "", fmt.Errorf("minutes must be an integer from 1 to 600")
	}
	if len(parts) == 3 {
		notes = strings.TrimSpace(parts[2])
	}
	return subject, minutes, notes, nil
}

func parseLogAttendance(spec string) (subject, kind string, lessons int, reason string, err error) {
	parts := strings.SplitN(spec, ":", 4)
	if len(parts) < 2 {
		return "", "", 0, "", fmt.Errorf("expected format \"Subject:Kind[:Lessons[:Reason]]\" (kind: absent/excused/sick/late)")
	}
	subject = strings.TrimSpace(parts[0])
	if subject == "" {
		return "", "", 0, "", fmt.Errorf("subject name cannot be empty")
	}
	var ok bool
	kind, ok = domain.ParseAttendanceKind(parts[1])
	if !ok {
		return "", "", 0, "", fmt.Errorf("unknown attendance kind %q (use absent, excused, sick, or late)", strings.TrimSpace(parts[1]))
	}
	lessons = 1
	if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
		n, parseErr := strconv.Atoi(strings.TrimSpace(parts[2]))
		if parseErr != nil || n < 1 || n > 10 {
			return "", "", 0, "", fmt.Errorf("lessons must be an integer from 1 to 10")
		}
		lessons = n
	}
	if len(parts) == 4 {
		reason = strings.TrimSpace(parts[3])
	}
	return subject, kind, lessons, reason, nil
}

func generateCompletion(shell string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(shell)) {
	case "bash":
		return `# bash completion for ediary
_ediary_completions() {
    local cur prev opts
    COMPREPLY=()
    cur="${COMP_WORDS[COMP_CWORD]}"
    prev="${COMP_WORDS[COMP_CWORD-1]}"
    opts="-file -lang -year -period -freeze-period -export -import-csv -skip-duplicates -include-drafts -no-notify -quick-grade -log-study -log-attendance -backup -restore -summary -completion -version"

    case "${prev}" in
        -lang)
            COMPREPLY=( $(compgen -W "en ru" -- "${cur}") )
            return 0
            ;;
        -completion)
            COMPREPLY=( $(compgen -W "bash zsh fish" -- "${cur}") )
            return 0
            ;;
        -period|-freeze-period)
            COMPREPLY=( $(compgen -W "1 2 3 4" -- "${cur}") )
            return 0
            ;;
        -file|-export|-import-csv|-restore)
            COMPREPLY=( $(compgen -f -- "${cur}") )
            return 0
            ;;
    esac

    if [[ "${cur}" == -* ]]; then
        COMPREPLY=( $(compgen -W "${opts}" -- "${cur}") )
    fi
}
complete -F _ediary_completions ediary
`, nil

	case "zsh":
		return `#compdef ediary
_ediary() {
    _arguments \
        '-file[path to diary storage file (.db/.sqlite or .json)]:file:_files' \
        '-lang[UI/report language override]:lang:(en ru)' \
        '-year[academic year target (e.g. 2026/2027)]:year:' \
        '-period[period filter (0 = all, 1-4)]:period:(0 1 2 3 4)' \
        '-freeze-period[freeze a closed academic period snapshot (1-4)]:period:(1 2 3 4)' \
        '-export[export report/bundle (.json, .md, .html, .csv, .ics, .zip)]:file:_files' \
        '-import-csv[append grades and remarks from portal CSV]:file:_files' \
        '-skip-duplicates[skip duplicate rows during -import-csv (default true)]' \
        '-include-drafts[include draft/forecast grades in stats and exports]' \
        '-no-notify[disable OS desktop notifications for Pomodoro]' \
        '-quick-grade[log grade or remark from CLI]:spec:' \
        '-log-study[log focus session from CLI]:spec:' \
        '-log-attendance[log absence or tardiness from CLI]:spec:' \
        '-backup[create a timestamped backup and exit]' \
        '-restore[restore diary from backup snapshot]:file:_files' \
        '-summary[print academic summary to stdout and exit]' \
        '-completion[generate shell completion script]:shell:(bash zsh fish)' \
        '-version[print application version and exit]'
}
compdef _ediary ediary
`, nil

	case "fish":
		return `# fish completion for ediary
complete -c ediary -o file -r -d 'Path to diary storage file (.db/.sqlite or .json)'
complete -c ediary -o lang -xa 'en ru' -d 'UI/report language override'
complete -c ediary -o year -x -d 'Academic year target (e.g. 2026/2027)'
complete -c ediary -o period -xa '0 1 2 3 4' -d 'Period filter (0 = all, 1-4)'
complete -c ediary -o freeze-period -xa '1 2 3 4' -d 'Freeze a closed academic period snapshot (1-4)'
complete -c ediary -o export -r -d 'Export report/bundle (.json, .md, .html, .csv, .ics, .zip)'
complete -c ediary -o import-csv -r -d 'Append grades and remarks from portal CSV'
complete -c ediary -o skip-duplicates -d 'Skip duplicate rows during -import-csv (default true)'
complete -c ediary -o include-drafts -d 'Include draft/forecast grades in stats and exports'
complete -c ediary -o no-notify -d 'Disable OS desktop notifications for Pomodoro'
complete -c ediary -o quick-grade -x -d 'Log grade or remark: Subject:Value[:Weight[:Comment[:draft]]]'
complete -c ediary -o log-study -x -d 'Log focus session: Subject:Minutes[:Notes]'
complete -c ediary -o log-attendance -x -d 'Log attendance: Subject:Kind[:Lessons[:Reason]]'
complete -c ediary -o backup -d 'Create a timestamped backup and exit'
complete -c ediary -o restore -r -d 'Restore diary from backup snapshot'
complete -c ediary -o summary -d 'Print academic summary to stdout and exit'
complete -c ediary -o completion -xa 'bash zsh fish' -d 'Generate shell completion script'
complete -c ediary -o version -d 'Print application version and exit'
`, nil

	default:
		return "", fmt.Errorf("unsupported shell %q (available: bash, zsh, fish)", shell)
	}
}
