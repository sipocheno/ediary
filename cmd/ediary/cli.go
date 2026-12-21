package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"ediary/internal/bot"
	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/notify"
	"ediary/internal/quickcmd"
	"ediary/internal/storage"
	"ediary/internal/tui"
	"ediary/internal/web"
)

const envBackupPass = "EDIARY_BACKUP_PASS"

type cliFlags struct {
	dbPath      string
	lang        string
	year        string
	period      int
	drafts      bool
	summary     bool
	format      string
	exportFile  string
	importFile  string
	quickGrade  string
	addHW       string
	addExam     string
	logStudy    string
	logAtt      string
	backup      bool
	encrypt     bool
	passphrase  string
	restoreFile string
	runBot      bool
	botPair     bool
	botUnpair   bool
	runWeb      bool
	webAddr     string
	runDaemon   bool
	showVersion bool
}

func run(args []string, stdout, stderr io.Writer) int {
	return runWithNow(args, stdout, stderr, time.Now)
}

func runWithNow(args []string, stdout, stderr io.Writer, nowFn func() time.Time) int {
	if nowFn == nil {
		nowFn = time.Now
	}

	appCfg, cfgStatus := config.LoadWithStatus()
	if cfgStatus.Warning != "" {
		fmt.Fprintf(stderr, "Warning: %s\n", cfgStatus.Warning)
	}

	fs := flag.NewFlagSet("ediary", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var fl cliFlags
	fs.StringVar(&fl.dbPath, "db", "", "Path to SQLite (.db) or JSON (.json) diary file")
	fs.StringVar(&fl.lang, "lang", "", "Override UI/CLI language for this session (en or ru)")
	fs.StringVar(&fl.year, "year", "", "Select academic year for this session (e.g. 2026/2027)")
	fs.IntVar(&fl.period, "period", 0, "Period filter (0 = all, 1..N = specific period)")
	fs.BoolVar(&fl.drafts, "drafts", false, "Include draft/forecast grades in stats, summary, and export")
	fs.BoolVar(&fl.summary, "summary", false, "Print diary summary to stdout and exit")
	fs.StringVar(&fl.format, "format", "text", "Output format for -summary: text or json")
	fs.StringVar(&fl.exportFile, "export", "", "Export report (.json, .md, .obsidian.md, .html, .csv, .ics, .zip) and exit")
	fs.StringVar(&fl.importFile, "import", "", "Import diary (.json), portal CSV (.csv), or calendar (.ics) and exit")
	fs.StringVar(&fl.quickGrade, "quick-grade", "", `Add grade/remark: "Subject:Value[:Weight[:Comment[:draft]]]" or "Subject:!:Text"`)
	fs.StringVar(&fl.addHW, "add-hw", "", `Add homework: "Subject:[DueDate|+Nd|today|tomorrow]:[! ][@weekly ][~30m ][#tag ]Task"`)
	fs.StringVar(&fl.addExam, "add-exam", "", `Add exam: "Subject:[Date|+Nd|today|tomorrow]:[Kind]:[room:Room ]Title"`)
	fs.StringVar(&fl.logStudy, "log-study", "", `Log study session: "Subject:Minutes[:Notes]"`)
	fs.StringVar(&fl.logAtt, "log-attendance", "", `Log attendance: "Subject:Kind[:Lessons[:Reason]]"`)
	fs.BoolVar(&fl.backup, "backup", false, "Create a timestamped backup snapshot and exit")
	fs.BoolVar(&fl.encrypt, "encrypt", false, "Encrypt backup with AES-256-GCM (.ediary.enc) using -pass or EDIARY_BACKUP_PASS")
	fs.StringVar(&fl.passphrase, "pass", "", "Passphrase for -backup -encrypt or -restore of .ediary.enc")
	fs.StringVar(&fl.restoreFile, "restore", "", "Restore diary from a backup file (.db, .json, or .ediary.enc) and exit")
	fs.BoolVar(&fl.runBot, "bot", false, "Run local Telegram bot (long polling + reminders)")
	fs.BoolVar(&fl.botPair, "bot-pair", false, "Force a new 6-digit pairing code when starting -bot / -daemon")
	fs.BoolVar(&fl.botUnpair, "bot-unpair", false, "Revoke all paired Telegram users in SQLite and exit")
	fs.BoolVar(&fl.runWeb, "web", false, "Run local Web UI & authenticated JSON REST API")
	fs.StringVar(&fl.webAddr, "web-addr", "", "Bind address for -web / -daemon (default 127.0.0.1:8765)")
	fs.BoolVar(&fl.runDaemon, "daemon", false, "Run both Telegram bot and local Web UI concurrently")
	fs.BoolVar(&fl.showVersion, "version", false, "Print version and exit")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if fl.showVersion {
		fmt.Fprintf(stdout, "ediary v%s\n", tui.Version)
		return 0
	}

	dbPath := strings.TrimSpace(fl.dbPath)
	if dbPath == "" {
		dbPath = appCfg.DefaultDB
	}
	if dbPath == "" {
		dbPath = storage.DefaultDBFile
	}
	dbPath = storage.ExpandUserPath(dbPath)

	// 1. Read-only operations (-summary, -export) never create or mutate the database.
	if fl.summary || fl.exportFile != "" {
		return runReadOnlyCLI(dbPath, fl, appCfg, stdout, stderr, nowFn())
	}

	// 2. Bot unpair CLI operation (takes effect immediately in a running daemon via SQLite data_version).
	if fl.botUnpair {
		return runBotUnpair(dbPath, stdout, stderr)
	}

	// 3. Long-running local services (-bot, -web, -daemon).
	if fl.runBot || fl.runWeb || fl.runDaemon {
		return runServices(dbPath, fl, appCfg, cfgStatus, stdout, stderr, nowFn)
	}

	// 4. Headless write CLI commands.
	if fl.backup || fl.restoreFile != "" || fl.importFile != "" ||
		fl.quickGrade != "" || fl.addHW != "" || fl.addExam != "" ||
		fl.logStudy != "" || fl.logAtt != "" {
		return runWriteCLI(dbPath, fl, appCfg, stdout, stderr, nowFn())
	}

	// 5. Interactive Bubble Tea v2 TUI.
	return runTUI(dbPath, fl, appCfg, cfgStatus, stderr, nowFn)
}

func resolvePassphrase(flagVal string) string {
	if s := strings.TrimSpace(flagVal); s != "" {
		return s
	}
	return strings.TrimSpace(os.Getenv(envBackupPass))
}

func resolveCLILang(flagLang, diaryLang string) string {
	if strings.TrimSpace(flagLang) != "" {
		return i18n.NormalizeLang(flagLang)
	}
	return i18n.NormalizeLang(diaryLang)
}

func runReadOnlyCLI(dbPath string, fl cliFlags, appCfg config.Config, stdout, stderr io.Writer, now time.Time) int {
	st, err := storage.OpenReadOnly(dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	defer st.Close()

	d, err := st.Load()
	if err != nil {
		fmt.Fprintf(stderr, "Error loading diary: %v\n", err)
		return 1
	}

	if strings.TrimSpace(fl.year) != "" {
		if !d.SetViewYear(fl.year) {
			fmt.Fprintf(stderr, "Error: academic year %q not found in diary\n", fl.year)
			return 1
		}
	} else {
		d.SetViewYear(d.OperationalYear())
	}

	yc := d.ActiveYearConfig()
	if fl.period < 0 || fl.period > yc.PeriodCount() {
		fmt.Fprintf(stderr, "Error: -period must be between 0 and %d\n", yc.PeriodCount())
		return 1
	}

	tr := i18n.Get(resolveCLILang(fl.lang, d.Settings.Language))

	if fl.exportFile != "" {
		outPath, err := storage.Export(d, storage.ExportOptions{
			Period:                  fl.period,
			Filename:                fl.exportFile,
			IncludeDrafts:           fl.drafts,
			AttendanceWarnThreshold: appCfg.AttendanceWarnThreshold,
			Now:                     now,
		}, tr)
		if err != nil {
			fmt.Fprintf(stderr, "Export error: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s\n", fmt.Sprintf(tr.Status.Exported, outPath))
		return 0
	}

	switch strings.ToLower(strings.TrimSpace(fl.format)) {
	case "", "text":
		fmt.Fprint(stdout, storage.FormatConsoleSummary(d, fl.period, now, fl.drafts, appCfg.AttendanceWarnThreshold, tr))
		return 0
	case "json":
		raw, err := storage.FormatConsoleSummaryJSON(d, fl.period, now, fl.drafts, appCfg.AttendanceWarnThreshold, tr)
		if err != nil {
			fmt.Fprintf(stderr, "JSON summary error: %v\n", err)
			return 1
		}
		_, _ = stdout.Write(raw)
		return 0
	default:
		fmt.Fprintf(stderr, "Error: unsupported -format %q (use text or json)\n", fl.format)
		return 2
	}
}

func runBotUnpair(dbPath string, stdout, stderr io.Writer) int {
	if storage.IsJSONPath(dbPath) {
		fmt.Fprintf(stderr, "Error: Telegram bot requires a SQLite database (.db), got %s\n", dbPath)
		return 1
	}
	if !storage.FileExists(dbPath) {
		fmt.Fprintf(stderr, "Error: database not found: %s\n", dbPath)
		return 1
	}
	st, err := storage.OpenSQLite(dbPath, i18n.LangEN)
	if err != nil {
		fmt.Fprintf(stderr, "Error opening SQLite database: %v\n", err)
		return 1
	}
	defer st.Close()

	if err := st.ClearBotUsers(); err != nil {
		fmt.Fprintf(stderr, "Error clearing paired Telegram users: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Cleared all paired Telegram accounts in %s.\n", dbPath)
	return 0
}

func runWriteCLI(dbPath string, fl cliFlags, appCfg config.Config, stdout, stderr io.Writer, now time.Time) int {
	defaultLang := i18n.LangEN
	if fl.lang != "" {
		defaultLang = i18n.NormalizeLang(fl.lang)
	}

	st, err := storage.Open(dbPath, defaultLang)
	if err != nil {
		fmt.Fprintf(stderr, "Error opening storage %s: %v\n", dbPath, err)
		return 1
	}
	defer st.Close()

	// 1. Backup (plain or AES-256-GCM encrypted).
	if fl.backup {
		if fl.encrypt {
			pass := resolvePassphrase(fl.passphrase)
			if pass == "" {
				fmt.Fprintf(stderr, "Error: -backup -encrypt requires -pass or %s\n", envBackupPass)
				return 2
			}
			d, err := st.Load()
			if err != nil {
				fmt.Fprintf(stderr, "Error loading diary for encrypted backup: %v\n", err)
				return 1
			}
			outPath, err := storage.BackupEncrypted(d, st.Path(), "", pass)
			if err != nil {
				fmt.Fprintf(stderr, "Encrypted backup error: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "Encrypted backup created: %s\n", outPath)
			return 0
		}

		// Ensure the database is initialized before VACUUM INTO.
		if _, err := st.Load(); err != nil {
			fmt.Fprintf(stderr, "Error loading diary: %v\n", err)
			return 1
		}
		outPath, err := st.Backup()
		if err != nil {
			fmt.Fprintf(stderr, "Backup error: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Backup created: %s\n", outPath)
		return 0
	}

	// 2. Restore from plain or encrypted backup.
	if fl.restoreFile != "" {
		pass := resolvePassphrase(fl.passphrase)
		restored, err := storage.LoadBackupWithPass(fl.restoreFile, pass)
		if err != nil {
			fmt.Fprintf(stderr, "Restore error: %v\n", err)
			return 1
		}
		if st.Path() != ":memory:" && storage.FileExists(st.Path()) {
			if _, bkErr := st.Backup(); bkErr != nil {
				fmt.Fprintf(stderr, "Restore aborted: safety backup failed: %v\n", bkErr)
				return 1
			}
		}
		if _, err := st.UpdateWithMeta(domain.OriginCLI, "CLI: restore "+fl.restoreFile, func(d *domain.Diary) error {
			*d = *restored.Clone()
			return nil
		}); err != nil {
			fmt.Fprintf(stderr, "Restore save error: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Restored diary from %s\n", fl.restoreFile)
		return 0
	}

	// 3. Import (.json, .csv, .ics).
	if fl.importFile != "" {
		cur, err := st.Load()
		if err != nil {
			fmt.Fprintf(stderr, "Error loading diary: %v\n", err)
			return 1
		}
		if fl.year != "" && !cur.SetViewYear(fl.year) {
			fmt.Fprintf(stderr, "Error: academic year %q not found\n", fl.year)
			return 1
		}
		prev, err := storage.PreviewImport(cur, fl.importFile, fl.period, appCfg.DefaultWeightForCategory, now)
		if err != nil {
			fmt.Fprintf(stderr, "Import error: %v\n", err)
			return 1
		}
		if prev.Kind == storage.ImportKindJSON && st.Path() != ":memory:" && storage.FileExists(st.Path()) {
			if _, bkErr := st.Backup(); bkErr != nil {
				fmt.Fprintf(stderr, "Import aborted: safety backup failed: %v\n", bkErr)
				return 1
			}
		}

		tr := i18n.Get(resolveCLILang(fl.lang, cur.Settings.Language))
		var msg string
		_, err = st.UpdateWithMeta(domain.OriginCLI, "CLI: import "+fl.importFile, func(d *domain.Diary) error {
			if fl.year != "" {
				d.SetViewYear(fl.year)
			}
			switch prev.Kind {
			case storage.ImportKindJSON:
				*d = *prev.ImportedDiary.Clone()
				msg = tr.Import.StatusImported
			case storage.ImportKindCSV:
				grades := prev.EffectiveGrades()
				remarks := prev.EffectiveRemarks()
				for _, g := range grades {
					d.AddGrade(domain.GradeInput{
						Subject: g.Subject, Value100: g.Value100, Weight: g.Weight,
						Period: g.Period, Category: g.Category, Comment: g.Comment,
						Draft: g.Draft, Date: g.Date,
					}, now)
				}
				for _, r := range remarks {
					d.AddRemark(domain.RemarkInput{
						Subject: r.Subject, Period: r.Period, Text: r.Text, Resolved: r.Resolved, Date: r.Date,
					}, now)
				}
				msg = fmt.Sprintf(tr.Import.StatusCSVFmt, len(grades)+len(remarks), prev.DuplicateCount, prev.SkippedRows)
			case storage.ImportKindICS:
				for _, l := range prev.ICSLessons {
					d.AddLesson(domain.LessonInput{Day: l.Day, StartTime: l.StartTime, Subject: l.Subject, Room: l.Room, WeekParity: l.WeekParity}, now)
				}
				for _, bs := range prev.ICSBells {
					d.UpsertBellSlot(bs.LessonNumber, bs.StartTime, bs.EndTime, now)
				}
				for _, ex := range prev.ICSExams {
					d.AddExam(domain.ExamInput{Subject: ex.Subject, Title: ex.Title, Kind: ex.Kind, Date: ex.Date, Room: ex.Room, Notes: ex.Notes}, now)
				}
				for _, h := range prev.ICSHW {
					id := d.AddHomework(domain.HomeworkInput{Subject: h.Subject, Task: h.Task, DueDate: h.DueDate, Priority: h.Priority, Recurrence: h.Recurrence}, now)
					for _, sub := range h.Subtasks {
						if sid, ok := d.AddSubtask(id, sub.Title, now); ok && sub.Done {
							d.ToggleSubtask(id, sid, now)
						}
					}
				}
				msg = fmt.Sprintf(tr.Import.StatusICSFmt, len(prev.ICSLessons), len(prev.ICSBells), len(prev.ICSExams), len(prev.ICSHW))
			}
			return nil
		})
		if err != nil {
			fmt.Fprintf(stderr, "Import save error: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s\n", msg)
		return 0
	}

	// 4. Quick CLI mutations (-quick-grade, -add-hw, -add-exam, -log-study, -log-attendance).
	var statusLines []string
	var hookEvents [][3]string
	_, err = st.UpdateWithMeta(domain.OriginCLI, "CLI quick entry", func(d *domain.Diary) error {
		if fl.year != "" {
			if !d.SetViewYear(fl.year) {
				return fmt.Errorf("academic year %q not found", fl.year)
			}
		} else {
			d.SetViewYear(d.OperationalYear())
		}

		yc := d.ActiveYearConfig()
		tr := i18n.Get(resolveCLILang(fl.lang, d.Settings.Language))
		parseOpts := quickcmd.Options{
			GradingScale:      yc.GradingScale,
			Subjects:          d.UniqueSubjects(),
			DefaultExamKind:   tr.Nav.DefaultKind,
			WeightForCategory: appCfg.DefaultWeightForCategory,
			Now:               now,
			Catalog:           tr,
		}
		applyOpts := quickcmd.ApplyOptions{
			AcademicYear: d.ActiveYear(),
			Period:       fl.period,
			Now:          now,
			Catalog:      tr,
		}

		if fl.quickGrade != "" {
			cmd, pErr := quickcmd.ParseCLIGrade(fl.quickGrade, parseOpts)
			if pErr != nil {
				return pErr
			}
			if cmd.Kind == quickcmd.KindGrade {
				yr, targetP := quickcmd.ResolveTargetPeriod(d, applyOpts)
				if d.IsPeriodFrozenForYear(yr, targetP) {
					return fmt.Errorf(tr.Grades.ErrFrozenPeriod, tr.PeriodLabel(targetP, yc.PeriodMode))
				}
			}
			res := quickcmd.Apply(d, cmd, applyOpts)
			statusLines = append(statusLines, res.StatusMessage)
			if cmd.Kind == quickcmd.KindGrade {
				hookEvents = append(hookEvents, [3]string{"grade_added", cmd.Subject, domain.FormatGradeValue(cmd.Value100, yc.GradingScale)})
			}
		}
		if fl.addHW != "" {
			cmd, pErr := quickcmd.ParseCLIHW(fl.addHW, parseOpts)
			if pErr != nil {
				return pErr
			}
			res := quickcmd.Apply(d, cmd, applyOpts)
			statusLines = append(statusLines, res.StatusMessage)
		}
		if fl.addExam != "" {
			cmd, pErr := quickcmd.ParseCLIExam(fl.addExam, parseOpts)
			if pErr != nil {
				return pErr
			}
			res := quickcmd.Apply(d, cmd, applyOpts)
			statusLines = append(statusLines, res.StatusMessage)
		}
		if fl.logStudy != "" {
			cmd, pErr := quickcmd.ParseCLIStudy(fl.logStudy, parseOpts)
			if pErr != nil {
				return pErr
			}
			res := quickcmd.Apply(d, cmd, applyOpts)
			statusLines = append(statusLines, res.StatusMessage)
		}
		if fl.logAtt != "" {
			cmd, pErr := quickcmd.ParseCLIAttendance(fl.logAtt, parseOpts)
			if pErr != nil {
				return pErr
			}
			res := quickcmd.Apply(d, cmd, applyOpts)
			statusLines = append(statusLines, res.StatusMessage)
		}
		return nil
	})
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	for _, line := range statusLines {
		fmt.Fprintln(stdout, line)
	}
	if appCfg.OnEventHook != "" {
		for _, ev := range hookEvents {
			_ = notify.RunEventHook(appCfg.OnEventHook, ev[0], ev[1], ev[2])
		}
	}
	return 0
}

func runServices(dbPath string, fl cliFlags, appCfg config.Config, cfgStatus config.LoadStatus, stdout, stderr io.Writer, nowFn func() time.Time) int {
	wantBot := fl.runBot || fl.runDaemon
	wantWeb := fl.runWeb || fl.runDaemon

	if wantBot && storage.IsJSONPath(dbPath) {
		fmt.Fprintf(stderr, "Error: Telegram bot requires a SQLite database (.db), got %s\n", dbPath)
		return 1
	}

	defaultLang := i18n.LangEN
	if fl.lang != "" {
		defaultLang = i18n.NormalizeLang(fl.lang)
	}

	st, err := storage.Open(dbPath, defaultLang)
	if err != nil {
		fmt.Fprintf(stderr, "Error opening storage %s: %v\n", dbPath, err)
		return 1
	}
	defer st.Close()

	// Ensure schema/initial clean diary exists before starting services.
	if _, err := st.Load(); err != nil {
		fmt.Fprintf(stderr, "Error initializing diary: %v\n", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		stop() // Second Ctrl+C restores default OS termination if a service hangs.
	}()

	defer stop()

	var tgBot *bot.Bot
	if wantBot {
		sqlStore, ok := st.(*storage.SQLiteStore)
		if !ok {
			fmt.Fprintf(stderr, "Error: Telegram bot requires SQLiteStore\n")
			return 1
		}
		tok, fromCfg := appCfg.ResolveTelegramToken()
		if tok == "" {
			fmt.Fprintf(stderr, "Error: Telegram bot token not configured.\nSet %s or open TUI Settings [8] -> [T] to save your token to %s.\n",
				config.EnvTelegramToken, config.FilePath())
			return 1
		}
		if fromCfg && cfgStatus.Path != "" {
			if warn := config.CheckConfigFilePermissions(cfgStatus.Path); warn != "" {
				fmt.Fprintf(stderr, "Warning: %s\n", warn)
			}
		}
		tgBot, err = bot.New(bot.Options{
			Store:     sqlStore,
			Config:    appCfg,
			Token:     tok,
			ForcePair: fl.botPair,
			Stdout:    stdout,
			Stderr:    stderr,
			NowFn:     nowFn,
		})
		if err != nil {
			fmt.Fprintf(stderr, "Bot init error: %v\n", err)
			return 1
		}
	}

	var webSrv *web.Server
	if wantWeb {
		webTok, fromCfg := appCfg.ResolveWebToken()
		if fromCfg && cfgStatus.Path != "" {
			if warn := config.CheckConfigFilePermissions(cfgStatus.Path); warn != "" {
				fmt.Fprintf(stderr, "Warning: %s\n", warn)
			}
		}
		webSrv, err = web.New(web.Options{
			Store:  st,
			Config: appCfg,
			Addr:   fl.webAddr,
			Token:  webTok,
			NowFn:  nowFn,
		})
		if err != nil {
			fmt.Fprintf(stderr, "Web server init error: %v\n", err)
			return 1
		}
	}

	errCh := make(chan error, 2)
	var wg sync.WaitGroup

	if tgBot != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if runErr := tgBot.Run(ctx); runErr != nil {
				errCh <- runErr
				stop()
			}
		}()
	}
	if webSrv != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if runErr := webSrv.Run(ctx, stdout); runErr != nil {
				errCh <- runErr
				stop()
			}
		}()
	}

	wg.Wait()
	close(errCh)
	for runErr := range errCh {
		if runErr != nil {
			fmt.Fprintf(stderr, "Service error: %v\n", runErr)
			return 1
		}
	}
	return 0
}

func runTUI(dbPath string, fl cliFlags, appCfg config.Config, cfgStatus config.LoadStatus, stderr io.Writer, nowFn func() time.Time) int {
	themeReg := tui.NewThemeRegistry()
	initLang := i18n.LangEN
	if fl.lang != "" {
		initLang = i18n.NormalizeLang(fl.lang)
	}

	var (
		d          *domain.Diary
		st         storage.Store
		initStatus string
	)

	// First launch wizard when storage file does not exist yet (and not :memory:).
	if dbPath != ":memory:" && !storage.FileExists(dbPath) {
		wiz := tui.NewOnboardingModelWithNow(dbPath, initLang, themeReg, appCfg, nowFn)
		finalModel, err := tea.NewProgram(wiz).Run()
		if err != nil {
			fmt.Fprintf(stderr, "Setup wizard error: %v\n", err)
			return 1
		}
		doneWiz, ok := finalModel.(tui.OnboardingModel)
		if !ok {
			return 1
		}
		resDiary, completed := doneWiz.Result()
		if !completed || resDiary == nil {
			return 0
		}
		st, err = storage.Open(dbPath, resDiary.Settings.Language)
		if err != nil {
			fmt.Fprintf(stderr, "Error creating diary storage %s: %v\n", dbPath, err)
			return 1
		}
		if err := st.Save(resDiary); err != nil {
			_ = st.Close()
			fmt.Fprintf(stderr, "Error saving initial diary: %v\n", err)
			return 1
		}
		d = resDiary
	} else {
		var openErr error
		st, openErr = storage.Open(dbPath, initLang)
		if openErr == nil {
			d, openErr = st.Load()
			if openErr != nil {
				_ = st.Close()
				st = nil
			}
		}

		if openErr != nil {
			if !errors.Is(openErr, storage.ErrDatabaseCorrupted) && !errors.Is(openErr, storage.ErrUnsupportedSchema) {
				fmt.Fprintf(stderr, "Error opening %s: %v\n", dbPath, openErr)
				return 1
			}
			// Launch interactive DB recovery screen.
			rec := tui.NewRecoveryModel(dbPath, openErr, initLang, themeReg)
			finalRec, recErr := tea.NewProgram(rec).Run()
			if recErr != nil {
				fmt.Fprintf(stderr, "Recovery screen error: %v\n", recErr)
				return 1
			}
			doneRec, ok := finalRec.(tui.RecoveryModel)
			if !ok {
				return 1
			}
			action, restored, note := doneRec.Result()
			switch action {
			case tui.RecoveryQuit:
				return 0
			case tui.RecoveryRestored:
				var err error
				st, err = storage.Open(dbPath, restored.Settings.Language)
				if err != nil {
					fmt.Fprintf(stderr, "Error opening recovered database: %v\n", err)
					return 1
				}
				d, err = st.Load()
				if err != nil {
					_ = st.Close()
					fmt.Fprintf(stderr, "Error loading recovered database: %v\n", err)
					return 1
				}
				initStatus = note
			case tui.RecoveryStartFresh:
				wiz := tui.NewOnboardingModelWithNow(dbPath, initLang, themeReg, appCfg, nowFn)
				finalWiz, err := tea.NewProgram(wiz).Run()
				if err != nil {
					fmt.Fprintf(stderr, "Setup wizard error: %v\n", err)
					return 1
				}
				doneWiz, ok := finalWiz.(tui.OnboardingModel)
				if !ok {
					return 1
				}
				resDiary, completed := doneWiz.Result()
				if !completed || resDiary == nil {
					return 0
				}
				st, err = storage.Open(dbPath, resDiary.Settings.Language)
				if err != nil {
					fmt.Fprintf(stderr, "Error creating new diary: %v\n", err)
					return 1
				}
				if err := st.Save(resDiary); err != nil {
					_ = st.Close()
					fmt.Fprintf(stderr, "Error saving new diary: %v\n", err)
					return 1
				}
				d = resDiary
			}
		}
	}
	defer st.Close()

	// Apply user-configured rest weekdays if diary still has none set.
	if len(d.Settings.RestWeekdays) == 0 && len(appCfg.RestWeekdays) > 0 {
		d.Settings.RestWeekdays = slices.Clone(appCfg.RestWeekdays)
	}

	opts := []tui.ModelOption{
		tui.WithThemeRegistry(themeReg),
		tui.WithAppConfig(appCfg),
		tui.WithConfigStatus(cfgStatus),
		tui.WithIncludeDrafts(fl.drafts),
		tui.WithNowFunc(nowFn),
	}
	if initStatus != "" {
		opts = append(opts, tui.WithInitialStatus(initStatus))
	}
	if fl.year != "" {
		opts = append(opts, tui.WithSessionYear(fl.year))
	}
	if fl.lang != "" {
		opts = append(opts, tui.WithSessionLang(fl.lang))
	}

	model := tui.NewModel(d, st, opts...)
	if _, err := tea.NewProgram(model).Run(); err != nil {
		fmt.Fprintf(stderr, "TUI error: %v\n", err)
		return 1
	}
	return 0
}
