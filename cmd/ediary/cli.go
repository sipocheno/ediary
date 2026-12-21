package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"ediary/internal/bot"
	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/quickcmd"
	"ediary/internal/storage"
	"ediary/internal/tui"
)

var errCLINoOp = errors.New("cli no-op")

type cliApp struct {
	stdout    io.Writer
	stderr    io.Writer
	cfg       config.Config
	cfgStatus config.LoadStatus
	now       func() time.Time
	getenv    func(string) string
	launchTUI func(d *domain.Diary, st storage.Store, reg *tui.ThemeRegistry, opts []tui.ModelOption) error
}

func newCLIApp(stdout, stderr io.Writer) *cliApp {
	cfg, cfgStatus := config.LoadWithStatus()
	return &cliApp{
		stdout:    stdout,
		stderr:    stderr,
		cfg:       cfg,
		cfgStatus: cfgStatus,
		now:       time.Now,
		getenv:    os.Getenv,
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

func (a *cliApp) defaultDBPath() string {
	if strings.TrimSpace(a.cfg.DefaultDB) != "" {
		return a.cfg.DefaultDB
	}
	return storage.DefaultDBFile
}

func (a *cliApp) applyConfigDefaultsToNewDiary(d *domain.Diary) {
	if d == nil {
		return
	}
	if a.cfg.FocusGoalDailyMin >= 0 && a.cfg.FocusGoalDailyMin <= 1440 {
		d.Settings.FocusDailyGoalMin = a.cfg.FocusGoalDailyMin
	}
	if a.cfg.FocusGoalWeeklyMin >= 0 && a.cfg.FocusGoalWeeklyMin <= 10080 {
		d.Settings.FocusWeeklyGoalMin = a.cfg.FocusGoalWeeklyMin
	}
}

func (a *cliApp) printSummary(diary *domain.Diary, period int, format string, now time.Time, includeDrafts bool, tr i18n.Catalog) int {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "text":
		fmt.Fprint(a.stdout, storage.FormatConsoleSummary(diary, period, now, includeDrafts, a.cfg.AttendanceWarnThreshold, tr))
		return 0
	case "json":
		raw, err := storage.FormatConsoleSummaryJSON(diary, period, now, includeDrafts, a.cfg.AttendanceWarnThreshold, tr)
		if err != nil {
			fmt.Fprintf(a.stderr, "Summary JSON error: %v\n", err)
			return 1
		}
		_, _ = a.stdout.Write(raw)
		return 0
	default:
		fmt.Fprintf(a.stderr, "Invalid -format %q: use text or json\n", format)
		return 1
	}
}

// run parses args and executes headless, bot, or interactive TUI commands, returning an exit code (0 = OK).
func (a *cliApp) run(args []string) int {
	fs := flag.NewFlagSet("ediary", flag.ContinueOnError)
	fs.SetOutput(a.stderr)

	dataPath := fs.String("file", a.defaultDBPath(), "path to diary storage file (.db/.sqlite or .json)")
	langFlag := fs.String("lang", "", "UI/report language override: en (default) or ru")
	yearFlag := fs.String("year", "", "academic year target (e.g. 2026/2027); does not alter stored active year")
	exportPath := fs.String("export", "", "export report/bundle without launching TUI (.json, .md, .html, .csv, .ics, .zip)")
	importCSV := fs.String("import-csv", "", "append grades and remarks (!) from a CSV file (UTF-8 / Windows-1251) without launching TUI")
	importICS := fs.String("import-ics", "", "import schedule lessons, bells, exams, and homework from an .ics file without launching TUI")
	skipDuplicates := fs.Bool("skip-duplicates", true, "skip duplicate grades and remarks when running -import-csv")
	period := fs.Int("period", 0, "period filter for CLI export/summary/quick-grade/log-attendance (0 = all / auto)")
	freezePeriod := fs.Int("freeze-period", 0, "freeze a closed academic period snapshot (1–N) into archive and exit")
	includeDrafts := fs.Bool("include-drafts", false, "include draft/forecast grades in statistics, summary, export, and TUI")
	noNotify := fs.Bool("no-notify", false, "disable OS desktop notifications for Pomodoro timer in this session")
	quickGrade := fs.String("quick-grade", "", "log a grade or remark (!) from CLI: \"Subject:Value[:Weight[:[@cat ]Comment[:draft]]]\" or \"Subject:!:Text\"")
	addHW := fs.String("add-hw", "", "add homework from CLI: \"Subject:[DueDate|+Nd|today|tomorrow]:[! ][@weekly|@biweekly|@weekdays ]Task\"")
	addExam := fs.String("add-exam", "", "add exam/test from CLI: \"Subject:[Date|+Nd|today|tomorrow]:[Kind]:[room:Room ]Title\"")
	logStudy := fs.String("log-study", "", "log a focus session from CLI without TUI: \"Subject:Minutes[:Notes]\"")
	logAttendance := fs.String("log-attendance", "", "log an absence or tardiness from CLI: \"Subject:Kind[:Lessons[:Reason]]\"")
	restorePath := fs.String("restore", "", "restore diary from a backup snapshot (.db or .json) and exit")
	showSummary := fs.Bool("summary", false, "print a concise summary to stdout and exit")
	summaryFormat := fs.String("format", "text", "output format for -summary: text (default) or json")
	runBackup := fs.Bool("backup", false, "create a timestamped backup of the storage file and exit")
	runBot := fs.Bool("bot", false, "run local personal Telegram bot daemon in foreground (requires SQLite .db)")
	botPair := fs.Bool("bot-pair", false, "with -bot, generate a fresh one-time /pair code even if an account is already linked")
	botUnpair := fs.Bool("bot-unpair", false, "clear paired Telegram accounts (bot_users) in SQLite database and exit")
	botService := fs.String("bot-service", "", "print autostart service config for launchd (macOS) or systemd (Linux) and exit")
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

	if strings.TrimSpace(*botService) != "" {
		script, err := generateBotService(*botService, *dataPath)
		if err != nil {
			fmt.Fprintf(a.stderr, "Bot service error: %v\n", err)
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

	if *botUnpair {
		return a.runBotUnpair(*dataPath)
	}

	if *runBot {
		return a.runBotDaemon(*dataPath, initialLang, *botPair)
	}

	hasRestore := strings.TrimSpace(*restorePath) != ""
	hasMutate := *freezePeriod != 0 ||
		strings.TrimSpace(*importCSV) != "" ||
		strings.TrimSpace(*importICS) != "" ||
		strings.TrimSpace(*quickGrade) != "" ||
		strings.TrimSpace(*addHW) != "" ||
		strings.TrimSpace(*addExam) != "" ||
		strings.TrimSpace(*logStudy) != "" ||
		strings.TrimSpace(*logAttendance) != ""
	hasWrite := hasRestore || hasMutate || *runBackup
	hasRead := strings.TrimSpace(*exportPath) != "" || *showSummary

	if (hasRead || hasWrite) && a.cfgStatus.Warning != "" {
		fmt.Fprintf(a.stderr, "Warning: %s\n", a.cfgStatus.Warning)
	}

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
				Period:                  *period,
				Filename:                *exportPath,
				IncludeDrafts:           *includeDrafts,
				AttendanceWarnThreshold: a.cfg.AttendanceWarnThreshold,
				Now:                     now,
			}, tr)
			if err != nil {
				fmt.Fprintf(a.stderr, "Export failed: %v\n", err)
				return 1
			}
			fmt.Fprintf(a.stdout, "%s\n", fmt.Sprintf(tr.Status.Exported, out))
		}
		if *showSummary {
			return a.printSummary(diary, *period, *summaryFormat, now, *includeDrafts, tr)
		}
		return 0
	}

	// ── Headless write commands (and optional trailing backup/export/summary) ─
	if hasWrite {
		if hasRestore {
			if code := a.runRestore(*dataPath, *restorePath, *langFlag); code != 0 {
				return code
			}
			if !hasMutate && !*runBackup && !hasRead {
				return 0
			}
		}

		if *runBackup && !hasMutate && !hasRestore && *dataPath != ":memory:" && !storage.FileExists(*dataPath) {
			fmt.Fprintf(a.stderr, "Backup failed: %v: %s\n", storage.ErrNotFound, storage.ExpandUserPath(*dataPath))
			return 1
		}

		existedBefore := *dataPath == ":memory:" || storage.FileExists(*dataPath)

		st, err := storage.Open(*dataPath, initialLang)
		if err != nil {
			fmt.Fprintf(a.stderr, "Failed to open storage: %v\n", err)
			return 1
		}
		defer st.Close()

		var (
			diary      *domain.Diary
			targetYear string
			tr         i18n.Catalog
			outLines   []string
		)

		if hasMutate || !existedBefore {
			updated, updateErr := st.Update(func(d *domain.Diary) error {
				outLines = nil
				if !existedBefore {
					a.applyConfigDefaultsToNewDiary(d)
				}

				effectiveLang := d.Settings.Language
				if strings.TrimSpace(*langFlag) != "" {
					effectiveLang = i18n.NormalizeLang(*langFlag)
				}
				tr = i18n.Get(effectiveLang)

				targetYear = d.ActiveYear()
				if strings.TrimSpace(*yearFlag) != "" {
					targetYear = d.EnsureAcademicYear(*yearFlag, now)
				}
				yc := d.YearConfigFor(targetYear)

				if *period != 0 && (*period < 1 || *period > yc.PeriodCount()) {
					return fmt.Errorf("invalid -period: must be between 1 and %d for %s mode", yc.PeriodCount(), yc.PeriodMode)
				}
				if *freezePeriod != 0 && (*freezePeriod < 1 || *freezePeriod > yc.PeriodCount()) {
					return fmt.Errorf("invalid -freeze-period: must be between 1 and %d for %s mode", yc.PeriodCount(), yc.PeriodMode)
				}

				mutated := !existedBefore
				qcOpts := quickcmd.Options{
					GradingScale:      yc.GradingScale,
					Subjects:          d.UniqueSubjects(),
					DefaultExamKind:   tr.Nav.DefaultKind,
					WeightForCategory: a.cfg.DefaultWeightForCategory,
					Now:               now,
					Catalog:           tr,
				}
				applyOpts := quickcmd.ApplyOptions{
					AcademicYear: targetYear,
					Period:       *period,
					Now:          now,
					Catalog:      tr,
				}

				if strings.TrimSpace(*importCSV) != "" {
					res, err := storage.ImportGradesCSVDetailed(*importCSV, yc.GradingScale, yc.PeriodMode, a.cfg.DefaultWeightForCategory, now)
					if err != nil {
						return fmt.Errorf("CSV import failed: %w", err)
					}
					grades := res.Grades
					remarks := res.Remarks
					skippedDups := 0
					if *skipDuplicates {
						grades, remarks, skippedDups = storage.DeduplicateAgainstDiary(d, targetYear, grades, remarks)
					}
					for _, g := range grades {
						d.AddGrade(domain.GradeInput{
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
						d.AddRemark(domain.RemarkInput{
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
					outLines = append(outLines, fmt.Sprintf(tr.Import.StatusCSVFmt, total, skippedDups, res.SkippedRows))
				}

				if strings.TrimSpace(*importICS) != "" {
					rawICS, err := storage.ImportICS(*importICS)
					if err != nil {
						return fmt.Errorf("ICS import failed: %w", err)
					}
					uniq, _, _ := storage.DeduplicateICSAgainstDiary(d, rawICS)
					for _, l := range uniq.Lessons {
						d.AddLesson(domain.LessonInput{
							Day:        l.Day,
							StartTime:  l.StartTime,
							Subject:    l.Subject,
							Room:       l.Room,
							WeekParity: l.WeekParity,
						}, now)
					}
					for _, bs := range uniq.Bells {
						d.UpsertBellSlot(bs.LessonNumber, bs.StartTime, bs.EndTime, now)
					}
					for _, ex := range uniq.Exams {
						d.AddExam(domain.ExamInput{
							Subject: ex.Subject,
							Title:   ex.Title,
							Kind:    ex.Kind,
							Date:    ex.Date,
							Room:    ex.Room,
							Notes:   ex.Notes,
						}, now)
					}
					for _, h := range uniq.Homeworks {
						hwID := d.AddHomework(domain.HomeworkInput{
							Subject:    h.Subject,
							Task:       h.Task,
							DueDate:    h.DueDate,
							Priority:   h.Priority,
							Recurrence: h.Recurrence,
						}, now)
						for _, sub := range h.Subtasks {
							if subID, ok := d.AddSubtask(hwID, sub.Title, now); ok && sub.Done {
								d.ToggleSubtask(hwID, subID, now)
							}
						}
					}
					if len(uniq.Lessons)+len(uniq.Bells)+len(uniq.Exams)+len(uniq.Homeworks) > 0 {
						mutated = true
						outLines = append(outLines, fmt.Sprintf(tr.Import.StatusICSFmt, len(uniq.Lessons), len(uniq.Bells), len(uniq.Exams), len(uniq.Homeworks)))
					} else {
						outLines = append(outLines, tr.Import.StatusICSNone)
					}
				}

				if strings.TrimSpace(*quickGrade) != "" {
					cmd, err := quickcmd.ParseCLIGrade(*quickGrade, qcOpts)
					if err != nil {
						return fmt.Errorf("invalid -quick-grade: %w", err)
					}
					res := quickcmd.Apply(d, cmd, applyOpts)
					outLines = append(outLines, res.StatusMessage)
					mutated = true
				}

				if strings.TrimSpace(*addHW) != "" {
					cmd, err := quickcmd.ParseCLIHW(*addHW, qcOpts)
					if err != nil {
						return fmt.Errorf("invalid -add-hw: %w", err)
					}
					res := quickcmd.Apply(d, cmd, applyOpts)
					outLines = append(outLines, res.StatusMessage)
					mutated = true
				}

				if strings.TrimSpace(*addExam) != "" {
					cmd, err := quickcmd.ParseCLIExam(*addExam, qcOpts)
					if err != nil {
						return fmt.Errorf("invalid -add-exam: %w", err)
					}
					res := quickcmd.Apply(d, cmd, applyOpts)
					outLines = append(outLines, res.StatusMessage)
					mutated = true
				}

				if strings.TrimSpace(*logStudy) != "" {
					cmd, err := quickcmd.ParseCLIStudy(*logStudy, qcOpts)
					if err != nil {
						return fmt.Errorf("invalid -log-study: %w", err)
					}
					res := quickcmd.Apply(d, cmd, applyOpts)
					outLines = append(outLines, res.StatusMessage)
					mutated = true
				}

				if strings.TrimSpace(*logAttendance) != "" {
					cmd, err := quickcmd.ParseCLIAttendance(*logAttendance, qcOpts)
					if err != nil {
						return fmt.Errorf("invalid -log-attendance: %w", err)
					}
					res := quickcmd.Apply(d, cmd, applyOpts)
					outLines = append(outLines, res.StatusMessage)
					mutated = true
				}

				if *freezePeriod != 0 {
					pLabel := tr.PeriodLabel(*freezePeriod, yc.PeriodMode)
					if _, ok := d.FreezePeriodForYear(targetYear, *freezePeriod, now); !ok {
						return fmt.Errorf("%s", fmt.Sprintf(tr.Periods.StatusPeriodNoData, pLabel))
					}

					mutated = true
					outLines = append(outLines, fmt.Sprintf(tr.Periods.StatusPeriodFrozen, pLabel))
				}

				if !mutated {
					diary = d.Clone()
					return errCLINoOp
				}
				return nil
			})
			if updateErr != nil && !errors.Is(updateErr, errCLINoOp) {
				fmt.Fprintf(a.stderr, "%v\n", updateErr)
				return 1
			}
			if updateErr == nil {
				diary = updated
			}
			for _, line := range outLines {
				fmt.Fprintf(a.stdout, "%s\n", line)
			}
		} else {
			loaded, loadErr := st.Load()
			if loadErr != nil {
				fmt.Fprintf(a.stderr, "Failed to load diary: %v\n", loadErr)
				return 1
			}
			diary = loaded
			effectiveLang := diary.Settings.Language
			if strings.TrimSpace(*langFlag) != "" {
				effectiveLang = i18n.NormalizeLang(*langFlag)
			}
			tr = i18n.Get(effectiveLang)
			targetYear = diary.ActiveYear()
			if strings.TrimSpace(*yearFlag) != "" {
				targetYear = diary.EnsureAcademicYear(*yearFlag, now)
			}
			yc := diary.YearConfigFor(targetYear)
			if *period != 0 && (*period < 1 || *period > yc.PeriodCount()) {
				fmt.Fprintf(a.stderr, "Invalid -period: must be between 1 and %d for %s mode\n", yc.PeriodCount(), yc.PeriodMode)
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
			if strings.TrimSpace(*yearFlag) != "" {
				diary.Settings.ActiveYear = targetYear
			}
			if strings.TrimSpace(*exportPath) != "" {
				out, err := storage.Export(diary, storage.ExportOptions{
					Period:                  *period,
					Filename:                *exportPath,
					IncludeDrafts:           *includeDrafts,
					AttendanceWarnThreshold: a.cfg.AttendanceWarnThreshold,
					Now:                     now,
				}, tr)
				if err != nil {
					fmt.Fprintf(a.stderr, "Export failed: %v\n", err)
					return 1
				}
				fmt.Fprintf(a.stdout, "%s\n", fmt.Sprintf(tr.Status.Exported, out))
			}
			if *showSummary {
				return a.printSummary(diary, *period, *summaryFormat, now, *includeDrafts, tr)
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
		diary, completed, err = runOnboardingWizard(*dataPath, initialLang, reg, a.cfg)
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
				store, diary, startupStatus, ok, err = runRecoveryFlow(*dataPath, err, initialLang, reg, a.cfg)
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

	opts := []tui.ModelOption{
		tui.WithAppConfig(a.cfg),
		tui.WithConfigStatus(a.cfgStatus),
	}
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

func (a *cliApp) runBotUnpair(dataPath string) int {
	if storage.IsJSONPath(dataPath) {
		fmt.Fprintf(a.stderr, "Error: -bot-unpair requires a SQLite database (.db/.sqlite), not JSON (%s)\n", dataPath)
		return 1
	}
	if dataPath != ":memory:" && !storage.FileExists(dataPath) {
		fmt.Fprintf(a.stderr, "Failed to open storage: %v: %s\n", storage.ErrNotFound, storage.ExpandUserPath(dataPath))
		return 1
	}
	st, err := storage.OpenSQLite(dataPath, i18n.LangEN)
	if err != nil {
		fmt.Fprintf(a.stderr, "Failed to open SQLite storage: %v\n", err)
		return 1
	}
	defer st.Close()

	if err := st.ClearBotUsers(); err != nil {
		fmt.Fprintf(a.stderr, "Failed to clear paired Telegram accounts: %v\n", err)
		return 1
	}
	fmt.Fprintf(a.stdout, "Cleared paired Telegram accounts in %s\n", st.Path())
	return 0
}

func (a *cliApp) runBotDaemon(dataPath, initialLang string, forcePair bool) int {
	if a.cfgStatus.Warning != "" {
		fmt.Fprintf(a.stderr, "Warning: %s\n", a.cfgStatus.Warning)
	}
	if storage.IsJSONPath(dataPath) {
		fmt.Fprintf(a.stderr, "Error: Telegram bot (-bot) requires SQLite storage (.db/.sqlite) for safe concurrent access with the TUI; JSON (%s) is not supported.\n", dataPath)
		return 1
	}

	token, fromCfg := a.cfg.ResolveTelegramTokenWithEnv(a.getenv)
	if token == "" {
		fmt.Fprintf(a.stderr, "Error: Telegram bot token is missing. Set %s or add telegram.token in %s\n", config.EnvTelegramToken, a.configDisplayPath())
		return 1
	}
	if fromCfg {
		if warn := config.CheckConfigFilePermissions(a.cfgStatus.Path); warn != "" {
			fmt.Fprintf(a.stderr, "Warning: %s\n", warn)
		}
	}

	existedBefore := dataPath == ":memory:" || storage.FileExists(dataPath)
	st, err := storage.OpenSQLite(dataPath, initialLang)
	if err != nil {
		fmt.Fprintf(a.stderr, "Failed to open SQLite storage: %v\n", err)
		return 1
	}
	defer st.Close()

	if !existedBefore {
		if _, err := st.Update(func(d *domain.Diary) error {
			a.applyConfigDefaultsToNewDiary(d)
			return nil
		}); err != nil {
			fmt.Fprintf(a.stderr, "Failed to initialize diary: %v\n", err)
			return 1
		}
	} else {
		if _, err := st.Load(); err != nil {
			fmt.Fprintf(a.stderr, "Failed to load diary: %v\n", err)
			return 1
		}
	}

	b, err := bot.New(bot.Options{
		Store:     st,
		Config:    a.cfg,
		Token:     token,
		ForcePair: forcePair,
		Stdout:    a.stdout,
		Stderr:    a.stderr,
		NowFn:     a.now,
	})
	if err != nil {
		fmt.Fprintf(a.stderr, "Failed to initialize Telegram bot: %v\n", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := b.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintf(a.stderr, "Telegram bot error: %v\n", err)
		return 1
	}
	return 0
}

func (a *cliApp) configDisplayPath() string {
	if a.cfgStatus.Path != "" {
		return a.cfgStatus.Path
	}
	if p := config.FilePath(); p != "" {
		return p
	}
	return "~/.config/ediary/config.json"
}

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

func runOnboardingWizard(path, initialLang string, reg *tui.ThemeRegistry, appCfg config.Config) (*domain.Diary, bool, error) {
	wiz := tui.NewOnboardingModel(path, initialLang, reg, appCfg)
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

func runRecoveryFlow(path string, openErr error, initialLang string, reg *tui.ThemeRegistry, appCfg config.Config) (storage.Store, *domain.Diary, string, bool, error) {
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
		d, done, err := runOnboardingWizard(path, initialLang, reg, appCfg)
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

// ── Autostart Service & Shell Completion Generators ──────────────────────────

func escapeSystemdPercent(s string) string {
	return strings.ReplaceAll(s, "%", "%%")
}

func generateBotService(kind, dataPath string) (string, error) {
	if storage.IsJSONPath(dataPath) {
		return "", fmt.Errorf("telegram bot service requires a SQLite database (.db/.sqlite), not JSON (%s)", dataPath)
	}

	binPath, err := os.Executable()
	if err != nil || strings.TrimSpace(binPath) == "" {
		binPath = "ediary"
	} else if resolved, rErr := filepath.EvalSymlinks(binPath); rErr == nil {
		binPath = resolved
	}

	dbPath := storage.ExpandUserPath(dataPath)
	if absDB, err := filepath.Abs(dbPath); err == nil {
		dbPath = absDB
	}

	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "launchd":
		logPath := "/tmp/ediary-bot.log"
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			logPath = filepath.Join(home, "Library", "Logs", "ediary-bot.log")
		}
		return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<!--
  Save to: ~/Library/LaunchAgents/com.ediary.bot.plist
  Load:    launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.ediary.bot.plist
  Unload:  launchctl bootout gui/$(id -u) ~/Library/LaunchAgents/com.ediary.bot.plist

  Bot token source:
    1) Recommended: ~/.config/ediary/config.json ("telegram.token") with chmod 600
    2) Or uncomment EnvironmentVariables below to pass %s directly
-->
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.ediary.bot</string>
    <key>ProgramArguments</key>
    <array>
        <string>%s</string>
        <string>-file</string>
        <string>%s</string>
        <string>-bot</string>
    </array>
    <!--
    <key>EnvironmentVariables</key>
    <dict>
        <key>%s</key>
        <string>YOUR_BOT_TOKEN</string>
    </dict>
    -->
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
    <key>StandardOutPath</key>
    <string>%s</string>
    <key>StandardErrorPath</key>
    <string>%s</string>
</dict>
</plist>
`, config.EnvTelegramToken, html.EscapeString(binPath), html.EscapeString(dbPath), config.EnvTelegramToken, html.EscapeString(logPath), html.EscapeString(logPath)), nil

	case "systemd":
		return fmt.Sprintf(`# Save to: ~/.config/systemd/user/ediary-bot.service
# Enable:  systemctl --user daemon-reload && systemctl --user enable --now ediary-bot.service
# Logs:    journalctl --user -u ediary-bot.service -f
#
# Bot token source:
#   1) Recommended: ~/.config/ediary/config.json ("telegram.token") with chmod 600
#   2) Or uncomment Environment= below (or use EnvironmentFile=) to pass %s
[Unit]
Description=ediary local Telegram bot
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
# Environment="%s=YOUR_BOT_TOKEN"
ExecStart=%q -file %q -bot
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
`, config.EnvTelegramToken, config.EnvTelegramToken, escapeSystemdPercent(binPath), escapeSystemdPercent(dbPath)), nil

	default:
		return "", fmt.Errorf("unsupported service target %q (available: launchd, systemd)", kind)
	}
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
    opts="-file -lang -year -period -freeze-period -export -import-csv -import-ics -skip-duplicates -include-drafts -no-notify -quick-grade -add-hw -add-exam -log-study -log-attendance -backup -restore -summary -format -bot -bot-pair -bot-unpair -bot-service -completion -version"

    case "${prev}" in
        -lang)
            COMPREPLY=( $(compgen -W "en ru" -- "${cur}") )
            return 0
            ;;
        -format)
            COMPREPLY=( $(compgen -W "text json" -- "${cur}") )
            return 0
            ;;
        -bot-service)
            COMPREPLY=( $(compgen -W "launchd systemd" -- "${cur}") )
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
        -file|-export|-import-csv|-import-ics|-restore)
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
        '-import-ics[import schedule, bells, exams, and HW from .ics]:file:_files' \
        '-skip-duplicates[skip duplicate rows during -import-csv (default true)]' \
        '-include-drafts[include draft/forecast grades in stats and exports]' \
        '-no-notify[disable OS desktop notifications for Pomodoro]' \
        '-quick-grade[log grade or remark from CLI]:spec:' \
        '-add-hw[add homework from CLI]:spec:' \
        '-add-exam[add test or exam from CLI]:spec:' \
        '-log-study[log focus session from CLI]:spec:' \
        '-log-attendance[log absence or tardiness from CLI]:spec:' \
        '-backup[create a timestamped backup and exit]' \
        '-restore[restore diary from backup snapshot]:file:_files' \
        '-summary[print academic summary to stdout and exit]' \
        '-format[output format for -summary]:format:(text json)' \
        '-bot[run local Telegram bot daemon in foreground (SQLite only)]' \
        '-bot-pair[with -bot, force generating a new one-time /pair code]' \
        '-bot-unpair[clear paired Telegram accounts in SQLite DB and exit]' \
        '-bot-service[print autostart service config]:target:(launchd systemd)' \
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
complete -c ediary -o import-ics -r -d 'Import schedule, bells, exams, and HW from .ics'
complete -c ediary -o skip-duplicates -d 'Skip duplicate rows during -import-csv (default true)'
complete -c ediary -o include-drafts -d 'Include draft/forecast grades in stats and exports'
complete -c ediary -o no-notify -d 'Disable OS desktop notifications for Pomodoro'
complete -c ediary -o quick-grade -x -d 'Log grade or remark: Subject:Value[:Weight[:Comment[:draft]]]'
complete -c ediary -o add-hw -x -d 'Add homework: Subject:[DueDate|+Nd]:[! ][@weekly ]Task'
complete -c ediary -o add-exam -x -d 'Add exam: Subject:[Date|+Nd]:[Kind]:[room:Room ]Title'
complete -c ediary -o log-study -x -d 'Log focus session: Subject:Minutes[:Notes]'
complete -c ediary -o log-attendance -x -d 'Log attendance: Subject:Kind[:Lessons[:Reason]]'
complete -c ediary -o backup -d 'Create a timestamped backup and exit'
complete -c ediary -o restore -r -d 'Restore diary from backup snapshot'
complete -c ediary -o summary -d 'Print academic summary to stdout and exit'
complete -c ediary -o format -xa 'text json' -d 'Output format for -summary'
complete -c ediary -o bot -d 'Run local Telegram bot daemon in foreground (SQLite only)'
complete -c ediary -o bot-pair -d 'Force generating a new /pair code when starting -bot'
complete -c ediary -o bot-unpair -d 'Clear paired Telegram accounts in SQLite DB and exit'
complete -c ediary -o bot-service -xa 'launchd systemd' -d 'Print launchd or systemd service config'
complete -c ediary -o completion -xa 'bash zsh fish' -d 'Generate shell completion script'
complete -c ediary -o version -d 'Print application version and exit'
`, nil

	default:
		return "", fmt.Errorf("unsupported shell %q (available: bash, zsh, fish)", shell)
	}
}
