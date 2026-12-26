//go:build !android

package main

import (
	"bufio"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"ediary/internal/bot"
	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/mcp"
	"ediary/internal/providers"
	"ediary/internal/quickcmd"
	"ediary/internal/secrets"
	"ediary/internal/service"
	"ediary/internal/storage"
	"ediary/internal/tui"
	"ediary/internal/web"
)

type cliOptions struct {
	dbPath       string
	configPath   string
	lang         string
	year         string
	period       int
	drafts       bool
	format       string
	summary      bool
	week         bool
	quickAdd     string
	exportPath   string
	wrappedPath  string
	importPath   string
	exportCards  string
	importCards  string
	subject      string
	backup       bool
	encrypt      bool
	passphrase   string
	restore      string
	runBot       bool
	botPair      bool
	botStatus    bool
	botUnpair    bool
	runWeb       bool
	webAddr      string
	webToken     string
	webQR        bool
	daemon       bool
	runMCP       bool
	mcpWrite     bool
	mcpConfig    bool
	syncObsidian string
	syncDir      string
	dryRun       bool
	doctor       bool
	doctorNet    bool
	serviceCmd   string
	serviceMode  string
	runTUI       bool
	providerAuth string
	providerDump string
	resetPIN     bool
	version      bool
}

func run(args []string, stdout, stderr io.Writer) int {
	var opts cliOptions
	fs := flag.NewFlagSet("ediary", flag.ContinueOnError)
	fs.SetOutput(stderr)

	fs.StringVar(&opts.dbPath, "db", "", "path to SQLite (.db) or JSON (.json) diary file")
	fs.StringVar(&opts.configPath, "config", "", "path to config.json (default ~/.config/ediary/config.json)")
	fs.StringVar(&opts.lang, "lang", "", "override UI/output language (en or ru)")
	fs.StringVar(&opts.year, "year", "", "academic year (e.g. 2026/2027)")
	fs.IntVar(&opts.period, "period", 0, "period filter (0 = all, 1..4)")
	fs.BoolVar(&opts.drafts, "drafts", false, "include draft/forecast grades")
	fs.StringVar(&opts.format, "format", "text", "output format for -summary (text, json, bar), -week and -doctor (text or json)")
	fs.BoolVar(&opts.summary, "summary", false, "print daily dashboard summary and exit")
	fs.BoolVar(&opts.week, "week", false, "print 7-day weekly review and exit")
	fs.StringVar(&opts.quickAdd, "add", "", "execute one quick-add command (e.g. 'add Math 5 x2')")
	fs.StringVar(&opts.exportPath, "export", "", "export report to file (.json/.md/.obsidian.md/.html/.csv/.ics/.zip/.wrapped.html/.wrapped.md)")
	fs.StringVar(&opts.wrappedPath, "wrapped", "", "export Academic Wrapped card to file (.html or .md, read-only)")
	fs.StringVar(&opts.importPath, "import", "", "import diary (.json), portal CSV (.csv), or calendar (.ics)")
	fs.StringVar(&opts.exportCards, "export-cards", "", "export SM-2 flashcards to file (.tsv or .md, read-only)")
	fs.StringVar(&opts.importCards, "import-cards", "", "import SM-2 flashcards from Anki TSV (.tsv) or Markdown (.md)")
	fs.StringVar(&opts.subject, "subject", "", "default/filter subject for -import-cards / -export-cards")
	fs.BoolVar(&opts.backup, "backup", false, "create a timestamped backup snapshot")
	fs.BoolVar(&opts.encrypt, "encrypt", false, "encrypt -backup output using AES-256-GCM (.ediary.enc)")
	fs.StringVar(&opts.passphrase, "pass", "", "passphrase for -backup -encrypt or -restore (or env EDIARY_BACKUP_PASS)")
	fs.StringVar(&opts.restore, "restore", "", "restore diary from a backup file (.db/.json/.ediary.enc)")
	fs.BoolVar(&opts.runBot, "bot", false, "run local Telegram bot daemon")
	fs.BoolVar(&opts.botPair, "bot-pair", false, "generate a new one-time Telegram pairing code")
	fs.BoolVar(&opts.botStatus, "bot-status", false, "show Telegram bot configuration and paired users")
	fs.BoolVar(&opts.botUnpair, "bot-unpair", false, "remove all paired Telegram users from SQLite")
	fs.BoolVar(&opts.runWeb, "web", false, "run local Web UI and JSON REST API server")
	fs.StringVar(&opts.webAddr, "web-addr", "", "listen address for -web / -daemon (default 127.0.0.1:8765)")
	fs.StringVar(&opts.webToken, "web-token", "", "Bearer token for -web / -daemon")
	fs.BoolVar(&opts.webQR, "web-qr", false, "print ASCII/Unicode QR code URL for opening Web UI from a phone")
	fs.BoolVar(&opts.daemon, "daemon", false, "run Telegram bot and Web UI concurrently")
	fs.BoolVar(&opts.runMCP, "mcp", false, "run local MCP server over stdio (read-only by default)")
	fs.BoolVar(&opts.mcpWrite, "mcp-write", false, "enable mutating MCP tools (requires -mcp)")
	fs.BoolVar(&opts.mcpConfig, "mcp-config", false, "print mcpServers JSON configuration snippet and exit")
	fs.StringVar(&opts.syncObsidian, "sync-obsidian", "", "bidirectional sync with an Obsidian vault directory")
	fs.StringVar(&opts.syncDir, "sync", "", "encrypted multi-device sync directory containing ediary-sync.enc")
	fs.BoolVar(&opts.dryRun, "dry-run", false, "preview changes without modifying files or DB (-sync, -sync-obsidian, -service)")
	fs.BoolVar(&opts.doctor, "doctor", false, "run read-only diagnostics on DB, config, themes, proxy, clipboard, and timer")
	fs.BoolVar(&opts.doctorNet, "doctor-net", false, "include live Telegram getMe connectivity check in -doctor")
	fs.StringVar(&opts.serviceCmd, "service", "", "manage user daemon service: install, status, or uninstall")
	fs.StringVar(&opts.serviceMode, "service-mode", "daemon", "mode for -service install: daemon, web, or bot")
	fs.BoolVar(&opts.runTUI, "tui", false, "force interactive terminal UI (bypasses desktop GUI)")
	fs.StringVar(&opts.providerAuth, "provider-auth", "", "connect or refresh an e-diary provider token/cURL (e.g. spb, mes)")
	fs.StringVar(&opts.providerDump, "provider-dump", "", "export PII-scrubbed anonymized API dump JSON for provider (e.g. spb)")
	fs.BoolVar(&opts.resetPIN, "reset-pin", false, "clear local PIN lock hash in config.json (never touches diary.db)")
	fs.BoolVar(&opts.version, "version", false, "print ediary version and exit")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if opts.version {
		fmt.Fprintf(stdout, "ediary v%s (schema v%d)\n", tui.Version, domain.CurrentSchemaVersion)
		return 0
	}
	if opts.resetPIN {
		return runResetPINCLI(opts.configPath, os.Stdin, stdout, stderr)
	}

	if opts.mcpWrite && !opts.runMCP {
		fmt.Fprintln(stderr, "Error: -mcp-write requires -mcp")
		return 2
	}
	if opts.runMCP {
		hasConflict := opts.runWeb || opts.runBot || opts.daemon || opts.botPair || opts.botStatus || opts.botUnpair ||
			opts.runTUI || opts.providerAuth != "" || opts.providerDump != "" ||
			opts.summary || opts.week || opts.exportPath != "" || opts.wrappedPath != "" || opts.exportCards != "" ||
			opts.importPath != "" || opts.importCards != "" || opts.quickAdd != "" ||
			opts.backup || opts.restore != "" || opts.mcpConfig
		if hasConflict {
			fmt.Fprintln(stderr, "Error: -mcp cannot be combined with other service or CLI action flags")
			return 2
		}
	}

	var (
		appCfg    config.Config
		cfgStatus config.LoadStatus
	)
	if strings.TrimSpace(opts.configPath) != "" {
		appCfg, cfgStatus = config.LoadFromWithStatus(storage.ExpandUserPath(opts.configPath))
	} else {
		appCfg, cfgStatus = config.LoadWithStatus()
	}

	if cfgStatus.Warning != "" {
		fmt.Fprintf(stderr, "Warning: %s\n", cfgStatus.Warning)
	}
	if permWarn := config.CheckConfigFilePermissions(cfgStatus.Path); permWarn != "" {
		fmt.Fprintf(stderr, "Warning: %s\n", permWarn)
	}

	explicitDB := strings.TrimSpace(opts.dbPath) != ""
	dbPath := strings.TrimSpace(opts.dbPath)
	if dbPath == "" {
		dbPath = appCfg.DefaultDB
	}
	if dbPath == "" {
		dbPath = storage.DefaultDBFile
	}
	dbPath = storage.ExpandUserPath(dbPath)
	if !explicitDB {
		// Default to the active/available synced e-diary profile DB everywhere; fall back to local only if none exists.
		dbPath = storage.ExpandUserPath(appCfg.ResolveActiveDBPath(dbPath, true))
	}
	nowFn := appCfg.NowFunc(time.Now)

	if opts.doctor {
		if opts.runMCP || opts.mcpWrite || opts.runWeb || opts.runBot || opts.daemon {
			fmt.Fprintln(stderr, "Error: -doctor cannot be combined with server flags (-mcp, -mcp-write, -web, -bot, -daemon)")
			return 2
		}
		return runDoctor(opts.dbPath, opts.configPath, opts.format, opts.doctorNet, stdout, stderr)
	}
	if opts.serviceCmd != "" {
		if opts.runMCP || opts.mcpWrite || opts.runWeb || opts.runBot || opts.daemon {
			fmt.Fprintln(stderr, "Error: -service cannot be combined with server flags (-mcp, -mcp-write, -web, -bot, -daemon)")
			return 2
		}
		return runServiceCommand(opts.serviceCmd, opts.serviceMode, dbPath, opts.dryRun, stdout, stderr)
	}
	if opts.syncObsidian != "" || opts.syncDir != "" {
		if opts.runMCP || opts.mcpWrite {
			fmt.Fprintln(stderr, "Error: -sync / -sync-obsidian cannot be combined with -mcp")
			return 2
		}
		return runSyncCLI(opts, dbPath, nowFn, stdout, stderr)
	}
	if opts.mcpConfig {
		return runMCPConfigCLI(opts, dbPath, stdout, stderr)
	}
	if opts.runMCP {
		return runMCPServerCLI(opts, dbPath, appCfg, nowFn, os.Stdin, stdout, stderr)
	}
	if opts.botStatus || opts.botUnpair {
		return runBotAdminCLI(opts, dbPath, appCfg, cfgStatus, stdout, stderr)
	}
	if opts.summary || opts.week || opts.exportPath != "" || opts.wrappedPath != "" || opts.exportCards != "" {
		return runReadOnlyCLI(opts, dbPath, appCfg, nowFn, stdout, stderr)
	}
	if opts.quickAdd != "" || opts.importPath != "" || opts.importCards != "" || opts.backup || opts.restore != "" {
		return runWriteCLI(opts, dbPath, appCfg, nowFn, stdout, stderr)
	}
	if opts.providerAuth != "" {
		return runProviderAuthCLI(opts.providerAuth, opts.configPath, dbPath, stdout, stderr)
	}
	if opts.providerDump != "" {
		return runProviderDumpCLI(opts.providerDump, opts.configPath, dbPath, stdout, stderr)
	}
	if opts.daemon || opts.runBot || opts.runWeb || opts.botPair {
		return runServices(opts, dbPath, appCfg, nowFn, stdout, stderr)
	}

	if isDesktopBuild && !opts.runTUI && len(args) == 0 {
		return runDesktopGUI(dbPath, appCfg, cfgStatus, nowFn, stderr)
	}

	return runTUI(opts, dbPath, appCfg, cfgStatus, nowFn, stderr)
}

func runResetPINCLI(configPath string, stdin io.Reader, stdout, stderr io.Writer) int {
	var (
		cfg config.Config
		st  config.LoadStatus
	)
	if strings.TrimSpace(configPath) != "" {
		cfg, st = config.LoadFromWithStatus(storage.ExpandUserPath(configPath))
	} else {
		cfg, st = config.LoadWithStatus()
	}
	if cfg.PinHash == "" && cfg.PinRecoveryHash == "" {
		fmt.Fprintln(stdout, "Local PIN lock is not configured; nothing to reset.")
		return 0
	}
	fmt.Fprintf(stdout, "Reset local PIN lock in %s? Encrypted portal/bot tokens in secrets.json will be cleared so you must sign in again; your diary database will NOT be modified. [y/N]: ", st.Path)
	line, _ := bufio.NewReader(stdin).ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(line))
	if ans != "y" && ans != "yes" {
		fmt.Fprintln(stdout, "Aborted.")
		return 0
	}
	sec := secrets.NewDefault(st.Path)
	if sec.IsEncryptedOnDisk() {
		if err := sec.WipeEncrypted(); err != nil {
			fmt.Fprintf(stderr, "Warning: could not remove encrypted secrets.json: %v\n", err)
		}
	}
	cfg.PinHash = ""
	cfg.PinRecoveryHash = ""
	var err error
	if strings.TrimSpace(configPath) != "" {
		err = config.SaveTo(st.Path, cfg)
	} else {
		_, err = config.Save(cfg)
	}
	if err != nil {
		fmt.Fprintf(stderr, "Error saving config: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, "Local PIN lock has been cleared. Your diary data is untouched.")
	return 0
}

// resolveCLITelegramToken checks env var EDIARY_TG_TOKEN, OS keyring / secrets.json (saved by Desktop/Web UI),
// and legacy config.json telegram.token.
func resolveCLITelegramToken(appCfg config.Config, configPath string) (token string, source string) {
	if env := strings.TrimSpace(os.Getenv(config.EnvTelegramToken)); env != "" {
		return env, config.EnvTelegramToken
	}
	sec := secrets.NewDefault(configPath)
	if tok, src, err := sec.GetSecret("telegram_token"); err == nil && strings.TrimSpace(tok) != "" {
		if src == "" {
			src = "secrets"
		}
		return strings.TrimSpace(tok), src
	}
	if tok := strings.TrimSpace(appCfg.Telegram.Token); tok != "" {
		return tok, "config.json"
	}
	return "", ""
}

func runProviderAuthCLI(providerID, configPath, dbPath string, stdout, stderr io.Writer) int {
	id := strings.ToLower(strings.TrimSpace(providerID))
	reg := providers.NewDefaultRegistry()
	prov, err := reg.Get(id)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	if prov.Descriptor().Status == providers.StatusComingSoon {
		fmt.Fprintf(stderr, "Provider %q is coming soon. For now, import grades via -import <file.csv>.\n", id)
		return 1
	}
	fmt.Fprintf(stdout, "Paste X-JWT-Token, Cookie header, or Copy as cURL for %s, then press Enter:\n", prov.Descriptor().Name["en"])
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 64<<10))
	if err != nil {
		fmt.Fprintf(stderr, "Error reading input: %v\n", err)
		return 1
	}
	sess, err := providers.ParseAuthInput(string(raw))
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	profiles, err := prov.ListProfiles(ctx, sess, func(updated providers.Session) { sess = updated })
	if err != nil {
		fmt.Fprintf(stderr, "Auth check failed: %v\n", err)
		return 1
	}
	sec := secrets.NewDefault(configPath)
	backend, err := sec.SetProviderToken(id, sess.Token, sess.Cookies, sess.UserAgent)
	if err != nil {
		fmt.Fprintf(stderr, "Error saving credentials: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Saved session for %s (backend=%s). Found %d profile(s).\n", id, backend, len(profiles))
	if len(profiles) > 0 {
		store, oErr := storage.Open(dbPath, "ru")
		if oErr == nil {
			defer store.Close()
			if ps, ok := store.(storage.ProviderStore); ok {
				p := profiles[0]
				_, _ = ps.UpsertProviderAccount(storage.ProviderAccount{
					Provider:          id,
					ExternalAccountID: p.ExternalID,
					DisplayName:       p.FullName,
					School:            p.School,
					ClassName:         p.ClassName,
					Enabled:           true,
					PollIntervalMin:   30,
					PauseNight:        true,
					PauseHolidays:     true,
					Status:            "connected",
				})
				fmt.Fprintf(stdout, "Connected profile: %s (%s %s)\n", p.FullName, p.School, p.ClassName)
			}
		}
	}
	return 0
}

func runProviderDumpCLI(providerID, configPath, dbPath string, stdout, stderr io.Writer) int {
	id := strings.ToLower(strings.TrimSpace(providerID))
	reg := providers.NewDefaultRegistry()
	prov, err := reg.Get(id)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	dumper, ok := prov.(providers.AnonymizedDumper)
	if !ok {
		fmt.Fprintf(stderr, "Provider %q does not support anonymized dump yet\n", id)
		return 1
	}
	sec := secrets.NewDefault(configPath)
	tok, cookies, ua, _, _ := sec.GetProviderToken(id)
	if tok == "" && cookies == "" {
		fmt.Fprintf(stderr, "No saved session for %s. Run -provider-auth %s first.\n", id, id)
		return 1
	}
	var profile providers.ExternalProfile
	if st, err := storage.OpenReadOnly(dbPath); err == nil {
		if ps, ok := st.(storage.ProviderStore); ok {
			if accts, _ := ps.ListProviderAccounts(); len(accts) > 0 {
				for _, a := range accts {
					if a.Provider == id {
						profile.ExternalID = a.ExternalAccountID
						break
					}
				}
			}
		}
		_ = st.Close()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dump, err := dumper.DumpAnonymized(ctx, profile, providers.FetchOptions{
		Session: providers.Session{Token: tok, Cookies: cookies, UserAgent: ua},
		Now:     time.Now(),
	})
	if err != nil {
		fmt.Fprintf(stderr, "Dump error: %v\n", err)
		return 1
	}
	raw, err := json.Marshal(dump, jsontext.WithIndent("  "))
	if err != nil {
		fmt.Fprintf(stderr, "Marshal error: %v\n", err)
		return 1
	}
	_, _ = stdout.Write(append(raw, '\n'))
	return 0
}

func runSyncCLI(opts cliOptions, dbPath string, nowFn func() time.Time, stdout, stderr io.Writer) int {
	defaultLang := i18n.LangEN
	if opts.lang != "" {
		defaultLang = i18n.NormalizeLang(opts.lang)
	}
	store, err := storage.Open(dbPath, defaultLang)
	if err != nil {
		fmt.Fprintf(stderr, "Error opening storage: %v\n", err)
		return 1
	}
	defer store.Close()

	now := nowFn()
	if opts.syncObsidian != "" {
		rep, sErr := service.SyncObsidianVault(store, opts.syncObsidian, opts.dryRun, now)
		if sErr != nil {
			fmt.Fprintf(stderr, "Obsidian sync error: %v\n", sErr)
			return 1
		}
		fmt.Fprintf(stdout, "Obsidian sync (dry_run=%v): CompletedHW=%d AddedCards=%d Skipped=%d UpdatedFile=%s\n",
			rep.DryRun, rep.CompletedHW, rep.AddedCards, rep.Skipped, rep.UpdatedFile)
		if opts.syncDir == "" {
			return 0
		}
	}
	if opts.syncDir != "" {
		pass := opts.passphrase
		if pass == "" {
			pass = os.Getenv("EDIARY_SYNC_PASS")
		}
		if pass == "" {
			pass = os.Getenv("EDIARY_BACKUP_PASS")
		}
		if strings.TrimSpace(pass) == "" {
			fmt.Fprintf(stderr, "Error: -sync requires -pass or EDIARY_SYNC_PASS\n")
			return 1
		}
		rep, sErr := storage.SyncEncryptedDir(store, opts.syncDir, pass, opts.dryRun, now)
		if sErr != nil {
			fmt.Fprintf(stderr, "Encrypted sync error: %v\n", sErr)
			return 1
		}
		fmt.Fprintf(stdout, "Encrypted sync (dry_run=%v, created=%v): Merged=%d Updated=%d Deleted=%d ConflictsResolved=%d Packet=%s\n",
			rep.DryRun, rep.CreatedPacket, rep.Merged, rep.Updated, rep.Deleted, rep.ConflictsResolved, rep.PacketPath)
	}
	return 0
}

func maybeAutoBackupDaily(store storage.Store, appCfg config.Config, now time.Time) {
	if !appCfg.AutoBackupDaily || store == nil {
		return
	}
	path := store.Path()
	if path == "" || path == ":memory:" {
		return
	}
	dir := filepath.Join(filepath.Dir(path), storage.BackupDirName)
	entries, err := os.ReadDir(dir)
	todayPrefix := now.Format("2006-01-02")
	if err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if info, iErr := e.Info(); iErr == nil && info.ModTime().Format("2006-01-02") == todayPrefix {
				return
			}
		}
	}
	_, _ = store.Backup()
}

func runMCPConfigCLI(opts cliOptions, dbPath string, stdout, stderr io.Writer) int {
	binPath, err := os.Executable()
	if err != nil || strings.TrimSpace(binPath) == "" {
		binPath = "ediary"
	} else if abs, absErr := filepath.Abs(binPath); absErr == nil {
		binPath = abs
	}
	absDB := dbPath
	if abs, absErr := filepath.Abs(dbPath); absErr == nil {
		absDB = abs
	}
	args := []string{"-mcp", "-db", absDB}
	if strings.TrimSpace(opts.year) != "" {
		args = append(args, "-year", strings.TrimSpace(opts.year))
	}
	if strings.TrimSpace(opts.lang) != "" {
		args = append(args, "-lang", strings.TrimSpace(opts.lang))
	}
	payload := map[string]any{
		"mcpServers": map[string]any{
			"ediary": map[string]any{
				"command": binPath,
				"args":    args,
			},
		},
	}
	raw, err := json.Marshal(payload, jsontext.WithIndent("  "))
	if err != nil {
		fmt.Fprintf(stderr, "Error encoding MCP config: %v\n", err)
		return 1
	}
	_, _ = stdout.Write(append(raw, '\n'))
	fmt.Fprintln(stderr, "Tip: add \"-mcp-write\" to args to enable mutating tools (add_grade, add_homework, add_review_card, etc.).")
	return 0
}

func runMCPServerCLI(opts cliOptions, dbPath string, appCfg config.Config, nowFn func() time.Time, stdin io.Reader, stdout, stderr io.Writer) int {
	var (
		store storage.Store
		err   error
	)
	if opts.mcpWrite {
		defaultLang := i18n.LangEN
		if opts.lang != "" {
			defaultLang = i18n.NormalizeLang(opts.lang)
		}
		store, err = storage.Open(dbPath, defaultLang)
	} else {
		// Strict read-only mode: never creates or modifies the database file.
		store, err = storage.OpenReadOnly(dbPath)
	}
	if err != nil {
		fmt.Fprintf(stderr, "Error opening storage for MCP: %v\n", err)
		return 1
	}
	defer store.Close()

	srv, err := mcp.New(mcp.Options{
		Store:        store,
		Config:       appCfg,
		Version:      tui.Version,
		WriteEnabled: opts.mcpWrite,
		ViewYear:     opts.year,
		Lang:         opts.lang,
		NowFn:        nowFn,
		Stderr:       stderr,
	})
	if err != nil {
		fmt.Fprintf(stderr, "Error initializing MCP server: %v\n", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := srv.Run(ctx, stdin, stdout); err != nil {
		fmt.Fprintf(stderr, "MCP server error: %v\n", err)
		return 1
	}
	return 0
}

func resolveViewYearStrict(d *domain.Diary, rawYear string) error {
	y := strings.TrimSpace(rawYear)
	if y == "" {
		d.SetViewYear(d.OperationalYear())
		return nil
	}
	if !d.SetViewYear(y) {
		return fmt.Errorf("academic year %q not found in diary", y)
	}
	return nil
}

func validatePeriodFilter(d *domain.Diary, period int) error {
	maxP := d.ActiveYearConfig().PeriodCount()
	if period < 0 || period > maxP {
		return fmt.Errorf("invalid -period %d (expected 0..%d for %s)", period, maxP, d.ActiveYearConfig().PeriodMode)
	}
	return nil
}

func formatWeeklyReviewText(wr domain.WeeklyReviewReport, tr i18n.Catalog) string {
	scale := wr.GradingScale
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s – %s • %s)\n", tr.WeeklyReview.Modal, wr.StartDate, wr.EndDate, wr.AcademicYear)
	gradeLine := fmt.Sprintf(
		tr.WeeklyReview.GradesLineFmt,
		wr.GradesCount,
		domain.FormatAverage(wr.GradesAvg, scale),
		domain.FormatAverage(wr.OverallAvgNow, scale),
	)
	if wr.HasPriorOverall {
		gradeLine += fmt.Sprintf(tr.WeeklyReview.DeltaFmt, wr.OverallDelta)
	}
	b.WriteString(gradeLine + "\n")
	fmt.Fprintf(&b, tr.WeeklyReview.HWLineFmt+"\n", wr.CompletedHWCount, wr.ActiveHWCount, wr.OverdueHWCount)
	fmt.Fprintf(&b, tr.WeeklyReview.FocusLineFmt+"\n", tr.FormatDuration(wr.FocusMinutes), tr.FormatSignedDuration(wr.FocusDeltaMin), wr.StreakDays)
	fmt.Fprintf(&b, tr.WeeklyReview.ReviewLineFmt+"\n", wr.ReviewsCompleted, wr.ReviewsDue)

	if len(wr.SubjectDeltas) > 0 {
		b.WriteString("\n" + tr.WeeklyReview.SecSubjects + ":\n")
		for _, sd := range wr.SubjectDeltas {
			deltaStr := ""
			if sd.HasPrior {
				deltaStr = fmt.Sprintf(" (%+.2f)", sd.Delta)
			}
			fmt.Fprintf(&b, "  - %s: %d× → %s%s\n", sd.Subject, sd.Count, domain.FormatAverage(sd.WeekAvg, scale), deltaStr)
		}
	}
	if wr.TopPriority != nil {
		reasons := make([]string, 0, len(wr.TopPriority.Reasons))
		for _, r := range wr.TopPriority.Reasons {
			reasons = append(reasons, tr.FormatQueueReason(r))
		}
		b.WriteString("\n" + tr.WeeklyReview.SecPriority + ":\n")
		fmt.Fprintf(&b, "  ▸ "+tr.WeeklyReview.PriorityFmt+"\n",
			wr.TopPriority.Subject,
			domain.FormatAverage(wr.TopPriority.Average, scale),
			wr.TopPriority.UpcomingHW,
			wr.TopPriority.UpcomingEx,
			strings.Join(reasons, ", "),
		)
	}
	return b.String()
}

func runReadOnlyCLI(opts cliOptions, dbPath string, appCfg config.Config, nowFn func() time.Time, stdout, stderr io.Writer) int {
	store, err := storage.OpenReadOnly(dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	defer store.Close()

	d, err := store.Load()
	if err != nil {
		fmt.Fprintf(stderr, "Error loading diary: %v\n", err)
		return 1
	}
	if err := resolveViewYearStrict(d, opts.year); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	if err := validatePeriodFilter(d, opts.period); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	lang := d.Settings.Language
	if opts.lang != "" {
		lang = i18n.NormalizeLang(opts.lang)
	}
	tr := i18n.Get(lang)
	now := nowFn()

	if opts.exportCards != "" {
		outPath := storage.ExpandUserPath(opts.exportCards)
		fmtKey := service.DetectCardFormat(outPath)
		if fmtKey == "" {
			fmt.Fprintf(stderr, "Export cards error: unsupported extension for %q (use .tsv or .md)\n", outPath)
			return 1
		}
		data, _, _, err := service.ExportCardsByFormat(d, fmtKey, opts.subject, "", now)
		if err != nil {
			fmt.Fprintf(stderr, "Export cards error: %v\n", err)
			return 1
		}
		if err := os.WriteFile(outPath, data, 0o600); err != nil {
			fmt.Fprintf(stderr, "Export cards write error: %v\n", err)
			return 1
		}
		count := len(d.BuildCramQueue(domain.CramFilter{Subject: opts.subject}))
		fmt.Fprintf(stdout, "Exported %d card(s) to %s\n", count, outPath)
	}

	if opts.wrappedPath != "" {
		outPath := storage.ExpandUserPath(opts.wrappedPath)
		low := strings.ToLower(outPath)
		rep := domain.BuildWrappedReport(d, d.ActiveYear(), opts.period, now)
		var data []byte
		var wErr error
		switch {
		case strings.HasSuffix(low, ".md"):
			data = storage.BuildWrappedMarkdownBytes(rep, tr)
		default:
			if !strings.HasSuffix(low, ".html") && !strings.HasSuffix(low, ".htm") {
				outPath += ".html"
			}
			data, wErr = storage.BuildWrappedHTMLBytes(rep, tr)
		}
		if wErr != nil {
			fmt.Fprintf(stderr, "Wrapped export error: %v\n", wErr)
			return 1
		}
		if err := os.WriteFile(outPath, data, 0o600); err != nil {
			fmt.Fprintf(stderr, "Wrapped write error: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Exported Academic Wrapped to %s\n", outPath)
	}

	if opts.exportPath != "" {
		outPath, err := storage.Export(d, storage.ExportOptions{
			Filename:                opts.exportPath,
			Period:                  opts.period,
			IncludeDrafts:           opts.drafts,
			AttendanceWarnThreshold: appCfg.AttendanceWarnThreshold,
			Now:                     now,
		}, tr)
		if err != nil {
			fmt.Fprintf(stderr, "Export error: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Exported to %s\n", outPath)
	}

	if opts.summary && opts.week && strings.EqualFold(strings.TrimSpace(opts.format), "json") {
		wr := service.WeeklyReview(d, now, opts.period, opts.drafts)
		sum := storage.BuildConsoleSummaryJSON(d, opts.period, now, opts.drafts, appCfg.AttendanceWarnThreshold, tr)
		raw, err := json.Marshal(struct {
			Summary storage.ConsoleSummaryJSON `json:"summary"`
			Week    domain.WeeklyReviewReport  `json:"week"`
		}{Summary: sum, Week: wr}, jsontext.WithIndent("  "))
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		_, _ = stdout.Write(append(raw, '\n'))
		return 0
	}

	if opts.week {
		wr := service.WeeklyReview(d, now, opts.period, opts.drafts)
		switch strings.ToLower(strings.TrimSpace(opts.format)) {
		case "json":
			raw, err := json.Marshal(wr, jsontext.WithIndent("  "))
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			_, _ = stdout.Write(append(raw, '\n'))
		default:
			_, _ = io.WriteString(stdout, formatWeeklyReviewText(wr, tr))
		}
	}

	if opts.summary {
		switch strings.ToLower(strings.TrimSpace(opts.format)) {
		case "json":
			raw, err := storage.FormatConsoleSummaryJSON(d, opts.period, now, opts.drafts, appCfg.AttendanceWarnThreshold, tr)
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			_, _ = stdout.Write(raw)
		case "bar":
			_, _ = io.WriteString(stdout, storage.FormatConsoleSummaryBar(d, opts.period, now, opts.drafts, appCfg.AttendanceWarnThreshold, tr))
		default:
			_, _ = io.WriteString(stdout, storage.FormatConsoleSummary(d, opts.period, now, opts.drafts, appCfg.AttendanceWarnThreshold, tr))
		}
	}
	return 0
}

func runWriteCLI(opts cliOptions, dbPath string, appCfg config.Config, nowFn func() time.Time, stdout, stderr io.Writer) int {
	defaultLang := i18n.LangEN
	if opts.lang != "" {
		defaultLang = i18n.NormalizeLang(opts.lang)
	}

	now := nowFn()
	pass := opts.passphrase
	if pass == "" {
		pass = os.Getenv("EDIARY_BACKUP_PASS")
	}

	if opts.restore != "" {
		restored, err := storage.LoadBackupWithPass(opts.restore, pass)
		if err != nil {
			fmt.Fprintf(stderr, "Restore error: %v\n", err)
			return 1
		}
		existed := storage.FileExists(dbPath)
		var quarantined string
		store, err := storage.Open(dbPath, defaultLang)
		if err != nil && existed && errors.Is(err, storage.ErrDatabaseCorrupted) {
			qPath, qErr := storage.QuarantineCorrupted(dbPath)
			if qErr != nil {
				fmt.Fprintf(stderr, "Restore quarantine error: %v\n", qErr)
				return 1
			}
			quarantined = qPath
			fmt.Fprintf(stderr, "Quarantined corrupted database to %s\n", quarantined)
			store, err = storage.Open(dbPath, defaultLang)
		}
		if err != nil {
			if quarantined != "" {
				_ = storage.RestoreQuarantined(dbPath, quarantined)
			}
			fmt.Fprintf(stderr, "Error opening storage: %v\n", err)
			return 1
		}
		if existed && quarantined == "" {
			if _, bErr := store.Backup(); bErr != nil {
				fmt.Fprintf(stderr, "Safety backup failed: %v\n", bErr)
				_ = store.Close()
				return 1
			}
		}
		_, saveErr := store.UpdateWithMeta(domain.OriginCLI, "CLI: restore backup", func(d *domain.Diary) error {
			*d = *restored.Clone()
			return nil
		})
		if saveErr != nil && existed && quarantined == "" && errors.Is(saveErr, storage.ErrDatabaseCorrupted) {
			_ = store.Close()
			qPath, qErr := storage.QuarantineCorrupted(dbPath)
			if qErr != nil {
				fmt.Fprintf(stderr, "Restore quarantine error: %v\n", qErr)
				return 1
			}
			quarantined = qPath
			fmt.Fprintf(stderr, "Quarantined corrupted database to %s\n", quarantined)
			store, err = storage.Open(dbPath, defaultLang)
			if err != nil {
				_ = storage.RestoreQuarantined(dbPath, quarantined)
				fmt.Fprintf(stderr, "Error reopening storage: %v\n", err)
				return 1
			}
			_, saveErr = store.UpdateWithMeta(domain.OriginCLI, "CLI: restore backup", func(d *domain.Diary) error {
				*d = *restored.Clone()
				return nil
			})
		}
		_ = store.Close()
		if saveErr != nil {
			if quarantined != "" {
				_ = storage.RestoreQuarantined(dbPath, quarantined)
			}
			fmt.Fprintf(stderr, "Restore save error: %v\n", saveErr)
			return 1
		}
		fmt.Fprintf(stdout, "Restored diary from %s\n", opts.restore)
		return 0
	}

	store, err := storage.Open(dbPath, defaultLang)
	if err != nil {
		fmt.Fprintf(stderr, "Error opening storage: %v\n", err)
		return 1
	}
	defer store.Close()

	if opts.backup {
		if opts.encrypt {
			if strings.TrimSpace(pass) == "" {
				fmt.Fprintf(stderr, "Error: encrypted backup requires -pass or EDIARY_BACKUP_PASS\n")
				return 1
			}
			d, err := store.Load()
			if err != nil {
				fmt.Fprintf(stderr, "Error loading diary: %v\n", err)
				return 1
			}
			out, err := storage.BackupEncrypted(d, store.Path(), "", pass)
			if err != nil {
				fmt.Fprintf(stderr, "Encrypted backup error: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "Encrypted backup created: %s\n", out)
		} else {
			out, err := store.Backup()
			if err != nil {
				fmt.Fprintf(stderr, "Backup error: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "Backup created: %s\n", out)
		}
		if opts.quickAdd == "" && opts.importPath == "" && opts.importCards == "" {
			return 0
		}
	}

	if opts.importCards != "" {
		inPath := storage.ExpandUserPath(opts.importCards)
		raw, err := os.ReadFile(inPath)
		if err != nil {
			fmt.Fprintf(stderr, "Import cards error: %v\n", err)
			return 1
		}
		var rep service.CardImportReport
		_, err = store.UpdateWithMeta(domain.OriginCLI, "CLI: import cards "+inPath, func(d *domain.Diary) error {
			if err := resolveViewYearStrict(d, opts.year); err != nil {
				return err
			}
			r, iErr := service.ImportCards(d, inPath, raw, opts.subject, now)
			if iErr != nil {
				return iErr
			}
			rep = r
			return nil
		})
		if err != nil {
			fmt.Fprintf(stderr, "Import cards error: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Imported cards (%s): Added %d, Skipped %d, Errors %d\n",
			rep.Format, rep.Added, rep.Skipped, rep.Errors)
		if opts.quickAdd == "" && opts.importPath == "" && opts.importCards == "" {
			return 0
		}
	}

	if opts.importPath != "" {
		var res service.ImportApplyResult
		_, err := store.UpdateWithMeta(domain.OriginCLI, "CLI: import "+opts.importPath, func(d *domain.Diary) error {
			if err := resolveViewYearStrict(d, opts.year); err != nil {
				return err
			}
			if err := validatePeriodFilter(d, opts.period); err != nil {
				return err
			}
			prev, err := storage.PreviewImport(d, opts.importPath, opts.period, appCfg.DefaultWeightForCategory, now)
			if err != nil {
				return err
			}
			r, err := service.ApplyImport(d, prev, now)
			if err != nil {
				return err
			}
			res = r
			return nil
		})
		if err != nil {
			fmt.Fprintf(stderr, "Import error: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Imported (%s): +%d grades, +%d remarks, +%d lessons, +%d exams, +%d HW (frozen skipped: %d, dup skipped: %d)\n",
			res.Kind, res.AddedGrades, res.AddedRemarks, res.AddedLessons, res.AddedExams, res.AddedHW, res.SkippedFrozenGrades, res.SkippedDuplicates)
		if opts.quickAdd == "" {
			return 0
		}
	}

	if opts.quickAdd != "" {
		var statusMsg string
		_, err := store.UpdateLabeled(domain.OriginCLI, func(d *domain.Diary) (string, error) {
			if err := resolveViewYearStrict(d, opts.year); err != nil {
				return "", err
			}
			if err := validatePeriodFilter(d, opts.period); err != nil {
				return "", err
			}
			lang := d.Settings.Language
			if opts.lang != "" {
				lang = i18n.NormalizeLang(opts.lang)
			}
			tr := i18n.Get(lang)
			parsed, hint, ok := quickcmd.Parse(opts.quickAdd, quickcmd.Options{
				GradingScale:      d.ActiveYearConfig().GradingScale,
				Subjects:          d.UniqueSubjects(),
				DefaultExamKind:   tr.Nav.DefaultKind,
				WeightForCategory: appCfg.DefaultWeightForCategory,
				Now:               now,
				Catalog:           tr,
				AllowBareVerb:     true,
			})
			if !ok {
				if hint != "" {
					return "", errors.New(hint)
				}
				return "", fmt.Errorf("invalid quick-add command %q", opts.quickAdd)
			}

			applyOpts := quickcmd.ApplyOptions{Period: opts.period, Now: now, Catalog: tr}
			if parsed.Kind == quickcmd.KindGrade {
				yr, targetP := quickcmd.ResolveTargetPeriod(d, applyOpts)
				if _, addErr := service.AddGrade(d, domain.GradeInput{
					AcademicYear: yr,
					Subject:      parsed.Subject,
					Value100:     parsed.Value100,
					Weight:       parsed.Weight,
					Period:       targetP,
					Category:     parsed.Category,
					Comment:      parsed.Text,
					Draft:        parsed.Draft,
					Date:         now,
				}, now); addErr != nil {
					return "", addErr
				}
				statusMsg = quickcmd.FormatStatus(parsed, d.YearConfigFor(yr).GradingScale, tr)
				return parsed.Preview, nil
			}
			res := quickcmd.Apply(d, parsed, applyOpts)
			statusMsg = res.StatusMessage
			return parsed.Preview, nil
		})
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, statusMsg)
	}
	return 0
}

func runBotAdminCLI(opts cliOptions, dbPath string, appCfg config.Config, cfgStatus config.LoadStatus, stdout, stderr io.Writer) int {
	if storage.IsJSONPath(dbPath) {
		fmt.Fprintf(stderr, "Error: Telegram bot requires a SQLite database (.db)\n")
		return 1
	}

	if opts.botUnpair {
		st, err := storage.OpenSQLite(dbPath, i18n.LangEN)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		defer st.Close()
		if err := st.ClearBotUsers(); err != nil {
			fmt.Fprintf(stderr, "Error clearing bot users: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, "Cleared all paired Telegram users.")
		return 0
	}

	tok, src := resolveCLITelegramToken(appCfg, cfgStatus.Path)
	tokState := "not configured"
	if tok != "" {
		tokState = fmt.Sprintf("%s (%s)", config.MaskToken(tok), src)
	}
	fmt.Fprintf(stdout, "Config: %s\nToken: %s\nProxy: %s\n", cfgStatus.Path, tokState, appCfg.Telegram.ProxyURL)

	if !storage.FileExists(dbPath) {
		fmt.Fprintf(stdout, "Database: %s (not created yet)\n", dbPath)
		return 0
	}
	st, err := storage.OpenSQLiteReadOnly(dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error reading SQLite DB: %v\n", err)
		return 1
	}
	defer st.Close()
	users, err := st.ListBotUsers()
	if err != nil {
		fmt.Fprintf(stderr, "Error reading paired users: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Paired users (%d):\n", len(users))
	for _, u := range users {
		fmt.Fprintf(stdout, "  - user_id=%d chat_id=%d @%s (%s)\n", u.UserID, u.ChatID, u.Username, u.FirstName)
	}
	return 0
}

func runServices(opts cliOptions, dbPath string, appCfg config.Config, nowFn func() time.Time, stdout, stderr io.Writer) int {
	wantBot := opts.runBot || opts.botPair || opts.daemon
	wantWeb := opts.runWeb || opts.daemon

	defaultLang := i18n.LangEN
	if opts.lang != "" {
		defaultLang = i18n.NormalizeLang(opts.lang)
	}

	var (
		store storage.Store
		sqlSt *storage.SQLiteStore
		err   error
	)
	if wantBot {
		if storage.IsJSONPath(dbPath) {
			fmt.Fprintf(stderr, "Error: Telegram bot requires a SQLite database (.db), got %s\n", dbPath)
			return 1
		}
		sqlSt, err = storage.OpenSQLite(dbPath, defaultLang)
		if err != nil {
			fmt.Fprintf(stderr, "Error opening SQLite: %v\n", err)
			return 1
		}
		store = sqlSt
	} else {
		store, err = storage.Open(dbPath, defaultLang)
		if err != nil {
			fmt.Fprintf(stderr, "Error opening storage: %v\n", err)
			return 1
		}
	}
	defer store.Close()

	if _, err := store.Load(); err != nil {
		fmt.Fprintf(stderr, "Error initializing diary: %v\n", err)
		return 1
	}

	maybeAutoBackupDaily(store, appCfg, nowFn())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Periodic soft WAL checkpoint (PASSIVE) every 15 minutes so read-only CLI/MCP stay smooth.
	if stSQL, ok := store.(*storage.SQLiteStore); ok {
		go func() {
			tk := time.NewTicker(15 * time.Minute)
			defer tk.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-tk.C:
					_ = stSQL.CheckpointWAL("PASSIVE")
				}
			}
		}()
	}

	var tgBot *bot.Bot
	if wantBot {
		tok, _ := resolveCLITelegramToken(appCfg, opts.configPath)
		if tok == "" {
			fmt.Fprintf(stderr, "Error: Telegram bot token not configured (set %s, save it in Settings → Telegram, or set telegram.token in config.json)\n", config.EnvTelegramToken)
			return 1
		}
		tgBot, err = bot.New(bot.Options{
			Store:     sqlSt,
			Config:    appCfg,
			Token:     tok,
			ForcePair: opts.botPair,
			Stdout:    stdout,
			Stderr:    stderr,
			NowFn:     nowFn,
		})
		if err != nil {
			fmt.Fprintf(stderr, "Error initializing Telegram bot: %v\n", err)
			return 1
		}
	}

	var webSrv *web.Server
	if wantWeb {
		webTok := strings.TrimSpace(opts.webToken)
		if webTok == "" {
			webTok, _ = appCfg.ResolveWebToken()
		}
		webSrv, err = web.New(web.Options{
			Store:  store,
			Config: appCfg,
			Addr:   opts.webAddr,
			Token:  webTok,
			NowFn:  nowFn,
			ShowQR: opts.webQR,
			Desktop: web.DesktopHooks{
				ConfigPath: opts.configPath,
			},
		})
		if err != nil {
			fmt.Fprintf(stderr, "Error initializing Web server: %v\n", err)
			return 1
		}
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 2)

	if tgBot != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rErr := tgBot.Run(ctx); rErr != nil {
				errCh <- rErr
				stop()
			}
		}()
	}
	if webSrv != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rErr := webSrv.Run(ctx, stdout); rErr != nil {
				errCh <- rErr
				stop()
			}
		}()
	}

	wg.Wait()
	close(errCh)
	for rErr := range errCh {
		if rErr != nil {
			fmt.Fprintf(stderr, "Service error: %v\n", rErr)
			return 1
		}
	}
	return 0
}

func runTUI(opts cliOptions, dbPath string, appCfg config.Config, cfgStatus config.LoadStatus, nowFn func() time.Time, stderr io.Writer) int {
	defaultLang := i18n.LangEN
	if opts.lang != "" {
		defaultLang = i18n.NormalizeLang(opts.lang)
	}

	themeReg := tui.NewThemeRegistry()
	var (
		seedDiary   *domain.Diary
		quarantined string
	)

	// First-run onboarding wizard when the database file does not exist yet.
	if !storage.FileExists(dbPath) {
		ob := tui.NewOnboardingModelWithNow(dbPath, defaultLang, themeReg, appCfg, nowFn)
		p := tea.NewProgram(ob)
		finalModel, err := p.Run()
		if err != nil {
			fmt.Fprintf(stderr, "Setup error: %v\n", err)
			return 1
		}
		obDone, ok := finalModel.(tui.OnboardingModel)
		if !ok {
			fmt.Fprintf(stderr, "Setup error: unexpected model state\n")
			return 1
		}
		res, completed := obDone.Result()
		if !completed || res == nil {
			return 0
		}
		seedDiary = res
	}

	store, err := storage.Open(dbPath, defaultLang)
	if err != nil && (errors.Is(err, storage.ErrDatabaseCorrupted) || errors.Is(err, storage.ErrUnsupportedSchema)) {
		rec := tui.NewRecoveryModel(dbPath, err, defaultLang, themeReg)
		p := tea.NewProgram(rec)
		finalModel, rErr := p.Run()
		if rErr != nil {
			fmt.Fprintf(stderr, "Recovery error: %v\n", rErr)
			return 1
		}
		recDone, ok := finalModel.(tui.RecoveryModel)
		if !ok {
			return 1
		}
		action, restored, note := recDone.Result()
		switch action {
		case tui.RecoveryRestored:
			if restored == nil {
				fmt.Fprintln(stderr, "Recovery error: restored diary is empty")
				return 1
			}
			qPath, qErr := storage.QuarantineCorrupted(dbPath)
			if qErr != nil {
				fmt.Fprintf(stderr, "Quarantine error: %v\n", qErr)
				return 1
			}
			quarantined = qPath
			seedDiary = restored
			if note != "" {
				fmt.Fprintln(stderr, note)
			}
			store, err = storage.Open(dbPath, defaultLang)
		case tui.RecoveryStartFresh:
			qPath, qErr := storage.QuarantineCorrupted(dbPath)
			if qErr != nil {
				fmt.Fprintf(stderr, "Quarantine error: %v\n", qErr)
				return 1
			}
			quarantined = qPath
			ob := tui.NewOnboardingModelWithNow(dbPath, defaultLang, themeReg, appCfg, nowFn)
			p2 := tea.NewProgram(ob)
			fm2, obErr := p2.Run()
			if obErr != nil {
				_ = storage.RestoreQuarantined(dbPath, quarantined)
				fmt.Fprintf(stderr, "Setup error: %v\n", obErr)
				return 1
			}
			obDone, ok2 := fm2.(tui.OnboardingModel)
			if !ok2 {
				_ = storage.RestoreQuarantined(dbPath, quarantined)
				return 0
			}
			res, completed := obDone.Result()
			if !completed || res == nil {
				_ = storage.RestoreQuarantined(dbPath, quarantined)
				return 0
			}
			seedDiary = res
			store, err = storage.Open(dbPath, defaultLang)
		default:
			return 0
		}
	}
	if err != nil {
		if quarantined != "" {
			_ = storage.RestoreQuarantined(dbPath, quarantined)
		}
		fmt.Fprintf(stderr, "Error opening storage %s: %v\n", dbPath, err)
		return 1
	}
	defer store.Close()

	if seedDiary != nil {
		if _, err := store.UpdateWithMeta(domain.OriginTUI, "Initial setup", func(d *domain.Diary) error {
			*d = *seedDiary.Clone()
			return nil
		}); err != nil {
			if quarantined != "" {
				_ = store.Close()
				_ = storage.RestoreQuarantined(dbPath, quarantined)
			}
			fmt.Fprintf(stderr, "Error saving initial diary: %v\n", err)
			return 1
		}
	}

	d, err := store.Load()
	if err != nil {
		if quarantined != "" {
			_ = store.Close()
			_ = storage.RestoreQuarantined(dbPath, quarantined)
		}
		fmt.Fprintf(stderr, "Error loading diary: %v\n", err)
		return 1
	}
	if seedDiary == nil {
		maybeAutoBackupDaily(store, appCfg, nowFn())
	}

	if err := resolveViewYearStrict(d, opts.year); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	if err := validatePeriodFilter(d, opts.period); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	modelOpts := []tui.ModelOption{
		tui.WithThemeRegistry(themeReg),
		tui.WithAppConfig(appCfg),
		tui.WithConfigStatus(cfgStatus),
		tui.WithNowFunc(nowFn),
		tui.WithIncludeDrafts(opts.drafts),
		tui.WithSessionYear(opts.year),
		tui.WithSessionPeriod(opts.period),
		tui.WithSessionLang(opts.lang),
	}

	m := tui.NewModel(d, store, modelOpts...)
	p := tea.NewProgram(m)
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(stderr, "TUI error: %v\n", err)
		return 1
	}
	return 0
}
