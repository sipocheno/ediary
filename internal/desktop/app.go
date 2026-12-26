//go:build desktop && !android && !ios

package desktop

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"ediary/internal/bot"
	"ediary/internal/config"
	"ediary/internal/crash"
	"ediary/internal/domain"
	"ediary/internal/logging"
	"ediary/internal/notify"
	"ediary/internal/providers"
	"ediary/internal/secrets"
	"ediary/internal/service"
	"ediary/internal/storage"
	"ediary/internal/syncdiscover"
	"ediary/internal/updater"
	"ediary/internal/web"
)

// Options configures the native Wails v3 desktop application.
type Options struct {
	Version    string
	Store      storage.Store
	BaseDBPath string
	Config     config.Config
	ConfigPath string
	NowFn      func() time.Time
	SafeMode   bool
	CrashDir   string
}

// Run launches the native Wails v3 window, system tray, macOS menu bar, global quick-capture
// mini-window, background sync poller, and optional LAN phone server.
func Run(opts Options) error {
	if opts.Store == nil {
		return fmt.Errorf("storage.Store is required")
	}
	if opts.Version == "" {
		opts.Version = "7.2.1"
	}
	if opts.NowFn == nil {
		opts.NowFn = time.Now
	}
	if opts.CrashDir == "" {
		opts.CrashDir = crash.DefaultDir()
	}

	if lg, lErr := logging.Init(logging.DefaultDir()); lErr == nil {
		defer lg.Close()
		logging.Logf("info", "desktop", "starting ediary v%s (%s/%s, safe_mode=%v)", opts.Version, runtime.GOOS, runtime.GOARCH, opts.SafeMode)
	}
	defer func() {
		if r := recover(); r != nil {
			logging.Logf("error", "desktop", "panic recovered: %v", r)
			_, _ = crash.RecordPanic(opts.CrashDir, opts.Version, "desktop", r, nil)
			panic(r)
		}
	}()
	// Clear startup crash-loop marker once initialization stabilizes.
	time.AfterFunc(10*time.Second, func() {
		crash.MarkStartupHealthy(opts.CrashDir)
	})

	reg := providers.NewDefaultRegistry()
	sec := secrets.NewDefault(opts.ConfigPath)
	updChecker := updater.New(opts.Version, updater.DefaultRepo)

	var (
		app            *application.App
		mainWin        *application.WebviewWindow
		captureWin     *application.WebviewWindow
		localWS        *web.Server
		localURL       string
		quitting       atomic.Bool
		appRunning     atomic.Bool
		cfgMu          sync.Mutex
		hotkeyMu       sync.Mutex
		currentHotkey  string
		lanLifecycleMu sync.Mutex
		lanMu          sync.Mutex
		trayMu         sync.Mutex
		lanSrv         *http.Server
		lanBeaconStop  context.CancelFunc
		lanURL         string
		lanQR          string
		lanToken       string
		tgMu           sync.Mutex
		tgCancel       context.CancelFunc
		tgBot          *bot.Bot
		tgRunning      bool
		tgLastErr      string
		tgUsername     string
		currentCfg     = opts.Config
	)

	getCfg := func() config.Config {
		cfgMu.Lock()
		defer cfgMu.Unlock()
		return currentCfg
	}
	setCfg := func(cfg config.Config) {
		cfgMu.Lock()
		currentCfg = cfg
		cfgMu.Unlock()
	}

	checkpointStore := func() {
		type checkpointer interface {
			CheckpointWAL(mode string) error
		}
		if sw, ok := opts.Store.(*storage.SwitchableStore); ok {
			if cp, ok := sw.Inner().(checkpointer); ok {
				_ = cp.CheckpointWAL("PASSIVE")
			}
			return
		}
		if cp, ok := opts.Store.(checkpointer); ok {
			_ = cp.CheckpointWAL("PASSIVE")
		}
	}

	showMainWindow := func() {
		application.InvokeAsync(func() {
			if app != nil {
				app.Show()
			}
			if mainWin != nil {
				if mainWin.IsMinimised() {
					mainWin.UnMinimise()
				}
				mainWin.Show()
				mainWin.Focus()
			}
		})
	}

	sendUIAction := func(action map[string]any) {
		showMainWindow()
		if localWS != nil {
			localWS.BroadcastAction(action)
		}
	}

	toggleQuickCapture := func() {
		if app == nil || localURL == "" {
			return
		}
		application.InvokeAsync(func() {
			if captureWin == nil {
				captureWin = app.Window.NewWithOptions(application.WebviewWindowOptions{
					Name:        "quick-capture",
					Title:       "ediary — Быстрый захват",
					Width:       480,
					Height:      260,
					MinWidth:    380,
					MinHeight:   190,
					AlwaysOnTop: true,
					URL:         localURL + "?capture=1",
					Mac: application.MacWindow{
						TitleBar: application.MacTitleBar{
							AppearsTransparent: true,
							HideTitle:          true,
							FullSizeContent:    true,
						},
					},
				})
				captureWin.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
					if !quitting.Load() {
						e.Cancel()
						captureWin.Hide()
					}
				})
			}
			if captureWin.IsVisible() {
				captureWin.Hide()
				return
			}
			captureWin.Center()
			captureWin.Show()
			captureWin.Focus()
		})
	}

	registerGlobalHotkey := func(next string) error {
		hotkeyMu.Lock()
		defer hotkeyMu.Unlock()
		if app == nil || app.GlobalShortcut == nil {
			currentHotkey = strings.TrimSpace(next)
			return nil
		}
		next = strings.TrimSpace(next)
		if currentHotkey != "" {
			_ = app.GlobalShortcut.Unregister(currentHotkey)
			currentHotkey = ""
		}
		if next == "" {
			return nil
		}
		if err := app.GlobalShortcut.Register(next, func() {
			toggleQuickCapture()
		}); err != nil {
			logging.Logf("warn", "hotkey", "failed to register %q (accessibility_trusted=%v): %v", next, IsAccessibilityTrusted(), err)
			return fmt.Errorf("не удалось зарегистрировать горячую клавишу %q: %w", next, err)
		}
		logging.Logf("info", "hotkey", "registered %q", next)
		currentHotkey = next
		return nil
	}

	baseDBPath := strings.TrimSpace(opts.BaseDBPath)
	if baseDBPath == "" {
		baseDBPath = opts.Store.Path()
	}

	switchToSyncedProfile := func(providerID, extID, displayName string) error {
		sw, ok := opts.Store.(*storage.SwitchableStore)
		if !ok || baseDBPath == "" || baseDBPath == ":memory:" {
			return nil
		}
		profID := fmt.Sprintf("%s-%s", strings.ToLower(strings.TrimSpace(providerID)), strings.TrimSpace(extID))
		profID = strings.NewReplacer("/", "-", "\\", "-", " ", "-").Replace(profID)
		profDB := filepath.Join(filepath.Dir(baseDBPath), "profiles", profID+".db")
		if strings.TrimSpace(displayName) == "" {
			displayName = strings.ToUpper(providerID)
		}
		entry := config.ProfileEntry{
			ID:       profID,
			Name:     strings.TrimSpace(displayName),
			Kind:     "synced",
			Provider: providerID,
			DBPath:   profDB,
		}
		cfg := getCfg()
		hasLocal := false
		found := false
		for i := range cfg.Profiles {
			if cfg.Profiles[i].ID == "local" {
				hasLocal = true
			}
			if cfg.Profiles[i].ID == entry.ID {
				cfg.Profiles[i] = entry
				found = true
			}
		}
		if !hasLocal {
			cfg.Profiles = append([]config.ProfileEntry{{
				ID:     "local",
				Name:   "Локальный",
				Kind:   "local",
				DBPath: baseDBPath,
			}}, cfg.Profiles...)
		}
		if !found {
			cfg.Profiles = append(cfg.Profiles, entry)
		}
		cfg.ActiveProfileID = entry.ID
		cfg.OnboardingDone = true
		setCfg(cfg)
		if opts.ConfigPath != "" {
			_ = config.SaveTo(opts.ConfigPath, cfg)
		} else {
			_, _ = config.Save(cfg)
		}
		if localWS != nil {
			localWS.SyncConfig(cfg)
		}
		curAbs, _ := filepath.Abs(sw.Path())
		nextAbs, _ := filepath.Abs(profDB)
		if curAbs != nextAbs {
			nextStore, err := storage.OpenSQLite(profDB, "ru")
			if err != nil {
				return err
			}
			if err := sw.Switch(nextStore); err != nil {
				return err
			}
		}
		return nil
	}

	var tray *application.SystemTray
	var rebuildTrayMenu func()

	unwrapSQLite := func() *storage.SQLiteStore {
		if sw, ok := opts.Store.(*storage.SwitchableStore); ok {
			if st, ok := sw.Inner().(*storage.SQLiteStore); ok {
				return st
			}
			return nil
		}
		if st, ok := opts.Store.(*storage.SQLiteStore); ok {
			return st
		}
		return nil
	}

	resolveDesktopTGToken := func() (string, string) {
		if env := strings.TrimSpace(os.Getenv(config.EnvTelegramToken)); env != "" {
			return env, config.EnvTelegramToken
		}
		if tok, src, err := sec.GetSecret("telegram_token"); err == nil && strings.TrimSpace(tok) != "" {
			return strings.TrimSpace(tok), src
		}
		if tok := strings.TrimSpace(getCfg().Telegram.Token); tok != "" {
			return tok, "config.json"
		}
		return "", ""
	}

	stopTelegramBot := func() {
		tgMu.Lock()
		cancel := tgCancel
		tgCancel = nil
		tgBot = nil
		tgRunning = false
		tgUsername = ""
		tgMu.Unlock()
		if cancel != nil {
			cancel()
		}
	}

	startTelegramBot := func(forcePair bool) (string, error) {
		stopTelegramBot()
		tok, _ := resolveDesktopTGToken()
		if tok == "" {
			return "", fmt.Errorf("Telegram token not configured")
		}
		sqlSt := unwrapSQLite()
		if sqlSt == nil {
			return "", fmt.Errorf("SQLite store unavailable")
		}
		b, bErr := bot.New(bot.Options{
			Store:     sqlSt,
			Config:    getCfg(),
			Token:     tok,
			ForcePair: false,
			NowFn:     opts.NowFn,
		})
		if bErr != nil {
			tgMu.Lock()
			tgLastErr = bErr.Error()
			tgMu.Unlock()
			logging.Logf("error", "telegram", "bot init failed: %v", bErr)
			return "", bErr
		}
		pairCode := ""
		if forcePair {
			pairCode, _ = b.GeneratePairCode()
		} else if existing, _ := sqlSt.GetBotState("pair_code"); existing != "" {
			pairCode = existing
		}
		bCtx, bCancel := context.WithCancel(context.Background())
		tgMu.Lock()
		tgCancel = bCancel
		tgBot = b
		tgRunning = true
		tgLastErr = ""
		tgMu.Unlock()
		logging.Logf("info", "telegram", "starting managed bot (force_pair=%v)", forcePair)
		go func() {
			err := b.Run(bCtx)
			tgMu.Lock()
			if tgBot == b {
				tgRunning = false
				tgBot = nil
				tgCancel = nil
				if err != nil && bCtx.Err() == nil {
					tgLastErr = err.Error()
					logging.Logf("error", "telegram", "bot stopped with error: %v", err)
				}
			}
			tgMu.Unlock()
		}()
		return pairCode, nil
	}

	buildTelegramStatus := func() map[string]any {
		tok, src := resolveDesktopTGToken()
		var users []storage.BotUser
		pairCode := ""
		if bs, ok := opts.Store.(storage.BotStore); ok {
			users, _ = bs.ListBotUsers()
			pairCode, _ = bs.GetBotState("pair_code")
		}
		tgMu.Lock()
		running := tgRunning
		lastErr := tgLastErr
		username := tgUsername
		if tgBot != nil && tgBot.Username() != "" {
			username = tgBot.Username()
			tgUsername = username
		}
		tgMu.Unlock()
		return map[string]any{
			"configured":    tok != "",
			"token_masked":  config.MaskToken(tok),
			"secret_source": src,
			"users":         users,
			"pair_code":     pairCode,
			"reminders":     getCfg().Telegram.Reminders,
			"running":       running,
			"username":      username,
			"last_error":    lastErr,
		}
	}

	ps, _ := opts.Store.(storage.ProviderStore)
	var scheduler *service.SyncScheduler
	if ps != nil {
		scheduler = service.NewSyncScheduler(ps, sec, reg, opts.NowFn, func(res service.SyncResult, err error) {
			if rebuildTrayMenu != nil {
				rebuildTrayMenu()
			}
			curCfg := getCfg()
			if err != nil || !curCfg.Desktop.Notifications || (curCfg.Desktop.QuietHoursEnabled && service.IsInQuietHours(time.Now(), curCfg.Desktop.QuietHoursStart, curCfg.Desktop.QuietHoursEnd)) {
				if err != nil {
					logging.Logf("error", "sync", "background sync failed: %v", err)
				}
				return
			}
			privacy := getCfg().PrivacyMode
			if len(res.NewGrades) > 0 {
				g := res.NewGrades[0]
				title := "ediary — новая оценка"
				var body string
				if privacy {
					body = fmt.Sprintf("Новая оценка: %s", g.Subject)
					if len(res.NewGrades) > 1 {
						body += fmt.Sprintf(" (+%d ещё)", len(res.NewGrades)-1)
					}
				} else {
					body = fmt.Sprintf("%s: %s", g.Subject, g.RawValue)
					if g.Weight > 0 && g.Weight != 1 {
						body += fmt.Sprintf(" (вес %g)", g.Weight)
					}
					if g.BeforeAvg > 0 && g.AfterAvg > 0 {
						body += fmt.Sprintf(" · средний %.2f → %.2f", g.BeforeAvg, g.AfterAvg)
					}
					if g.NeededForNext > 0 && g.NextTarget > 0 {
						body += fmt.Sprintf(" · до %d нужно ещё %d", g.NextTarget/100, g.NeededForNext)
					}
					if len(res.NewGrades) > 1 {
						body += fmt.Sprintf(" (+%d ещё)", len(res.NewGrades)-1)
					}
				}
				notify.Send(title, body)
			} else if len(res.ChangedGrades) > 0 {
				cg := res.ChangedGrades[0]
				if privacy {
					notify.Send("ediary — оценка обновлена", fmt.Sprintf("Обновлена оценка: %s", cg.Subject))
				} else if cg.Deleted {
					notify.Send("ediary — оценка удалена", fmt.Sprintf("%s: %s (%s)", cg.Subject, cg.OldVal, cg.Date))
				} else {
					notify.Send("ediary — оценка изменена", fmt.Sprintf("%s: %s → %s (%s)", cg.Subject, cg.OldVal, cg.NewVal, cg.Date))
				}
			} else if len(res.NewFinalGrades) > 0 {
				fg := res.NewFinalGrades[0]
				if privacy {
					notify.Send("ediary — итоговая оценка", fmt.Sprintf("Итоговая оценка: %s", fg.Subject))
				} else {
					notify.Send("ediary — итоговая оценка", fmt.Sprintf("%s: %s (%s)", fg.Subject, fg.RawValue, fg.Comment))
				}
			}
		})
	}

	triggerSyncAll := func() {
		if ps == nil || scheduler == nil {
			sendUIAction(map[string]any{"action": "navigate", "tab": "settings", "settings_tab": "providers"})
			return
		}
		go func() {
			accts, _ := ps.ListProviderAccounts()
			for _, a := range accts {
				if a.Enabled {
					_, _ = scheduler.SyncNow(context.Background(), a.ID, false)
				}
			}
			if localWS != nil {
				localWS.ForceReloadSSE()
			}
			if rebuildTrayMenu != nil {
				rebuildTrayMenu()
			}
		}()
	}

	var tokErr error
	lanToken, tokErr = web.GenerateToken()
	if tokErr != nil {
		return fmt.Errorf("generate LAN token: %w", tokErr)
	}
	stopLANLocked := func() {
		lanMu.Lock()
		srv := lanSrv
		beaconStop := lanBeaconStop
		lanBeaconStop = nil
		lanSrv = nil
		lanURL = ""
		lanQR = ""
		lanMu.Unlock()
		if beaconStop != nil {
			beaconStop()
		}
		if srv != nil {
			shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = srv.Shutdown(shutCtx)
		}
	}
	stopLAN := func() {
		lanLifecycleMu.Lock()
		defer lanLifecycleMu.Unlock()
		stopLANLocked()
	}
	startLAN := func(port int) (string, error) {
		lanLifecycleMu.Lock()
		defer lanLifecycleMu.Unlock()
		stopLANLocked()
		if port <= 0 {
			port = 8765
		}
		addr := fmt.Sprintf("0.0.0.0:%d", port)
		ws, err := web.New(web.Options{
			Store:  opts.Store,
			Config: getCfg(),
			Addr:   addr,
			Token:  lanToken,
			NowFn:  opts.NowFn,
			Desktop: web.DesktopHooks{
				Version:     opts.Version,
				DesktopMode: false,
				ConfigPath:  opts.ConfigPath,
				BaseDBPath:  opts.BaseDBPath,
				Secrets:     sec,
				Registry:    reg,
				Scheduler:   scheduler,
			},
		})
		if err != nil {
			return "", err
		}
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			ws.Close()
			return "", err
		}
		srv := &http.Server{
			Handler:           ws.Handler(),
			ReadHeaderTimeout: 10 * time.Second,
		}
		u := fmt.Sprintf("http://127.0.0.1:%d/#token=%s", port, lanToken)
		baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
		if ip := web.DetectLANIP(); ip != "" {
			u = fmt.Sprintf("http://%s:%d/#token=%s", ip, port, lanToken)
			baseURL = fmt.Sprintf("http://%s:%d", ip, port)
		}
		hostName, _ := os.Hostname()
		if hostName == "" {
			hostName = "ediary Desktop"
		}
		beaconCtx, beaconCancel := context.WithCancel(context.Background())
		if !getCfg().OfflineMode {
			syncdiscover.StartBeacon(beaconCtx, syncdiscover.Peer{
				Name:    hostName,
				URL:     baseURL,
				Version: opts.Version,
			})
		}
		qr, _ := web.EncodeQRDataURL(u, 260)
		lanMu.Lock()
		lanSrv = srv
		lanBeaconStop = beaconCancel
		lanURL = u
		lanQR = qr
		lanMu.Unlock()
		go func() {
			_ = srv.Serve(ln)
			ws.Close()
		}()
		return u, nil
	}

	cookieDomainsFor := func(providerID string) []string {
		switch providerID {
		case providers.ProviderMES:
			return []string{"mos.ru", "mosreg.ru"}
		case providers.ProviderDnevnikRU:
			return []string{"dnevnik.ru"}
		case providers.ProviderEljur:
			return []string{"eljur.ru"}
		case providers.ProviderNetCity:
			return []string{"egov66.ru"}
		default:
			return []string{"petersburgedu.ru"}
		}
	}

	tryApplyCookies := func(providerID string, prov providers.Provider, cookies string) bool {
		if cookies == "" {
			return false
		}
		sess, pErr := providers.ParseAuthInput(cookies)
		if pErr != nil || sess.Token == "" {
			return false
		}
		if providers.IsJWTExpired(sess.Token, time.Now(), 30*time.Second) {
			return false
		}
		profiles, lErr := prov.ListProfiles(context.Background(), sess, func(u providers.Session) {
			sess = u
		})
		if lErr != nil || len(profiles) == 0 {
			return false
		}
		_, _ = sec.SetProviderToken(providerID, sess.Token, sess.Cookies, sess.UserAgent)
		if ps != nil {
			p := profiles[0]
			if sErr := switchToSyncedProfile(providerID, p.ExternalID, p.FullName); sErr != nil {
				return false
			}
			acct, uErr := ps.UpsertProviderAccount(storage.ProviderAccount{
				Provider:          providerID,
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
			if localWS != nil {
				localWS.ForceReloadSSE()
			}
			if uErr == nil && scheduler != nil {
				acctID := acct.ID
				go func() {
					_, _ = scheduler.SyncNow(context.Background(), acctID, false)
					if localWS != nil {
						localWS.ForceReloadSSE()
					}
					if rebuildTrayMenu != nil {
						rebuildTrayMenu()
					}
				}()
			}
		}
		return true
	}

	openAuthWindow := func(providerID string) error {
		if app == nil {
			return fmt.Errorf("desktop runtime not ready")
		}
		prov, err := reg.Get(providerID)
		if err != nil {
			return err
		}
		desc := prov.Descriptor()
		if desc.Status == providers.StatusComingSoon || desc.LoginURL == "" {
			return providers.ErrProviderComingSoon
		}
		domains := cookieDomainsFor(providerID)
		for _, dom := range domains {
			if existingCookies, cErr := ReadPortalCookies(dom); cErr == nil && tryApplyCookies(providerID, prov, existingCookies) {
				return nil
			}
		}

		var authWin *application.WebviewWindow
		var finishOnce sync.Once
		var closedByUs atomic.Bool
		var checking atomic.Bool
		stopCh := make(chan struct{})
		closeStop := func() {
			finishOnce.Do(func() {
				close(stopCh)
			})
		}

		// Always create and show AppKit windows on the main thread to avoid macOS SIGTRAP.
		application.InvokeSync(func() {
			authWin = app.Window.NewWithOptions(application.WebviewWindowOptions{
				Name:   "ediary-auth-" + providerID,
				Title:  "Вход — " + desc.Name["ru"],
				Width:  980,
				Height: 720,
				URL:    desc.LoginURL,
			})
			authWin.RegisterHook(events.Common.WindowClosing, func(_ *application.WindowEvent) {
				closeStop()
			})
			authWin.Show()
		})

		checkCookies := func() {
			if !checking.CompareAndSwap(false, true) {
				return
			}
			defer checking.Store(false)
			ok := false
			for _, dom := range domains {
				if cookies, cErr := ReadPortalCookies(dom); cErr == nil && tryApplyCookies(providerID, prov, cookies) {
					ok = true
					break
				}
			}
			if !ok {
				return
			}
			closeStop()
			if closedByUs.CompareAndSwap(false, true) {
				// Close auth window and bring main window forward asynchronously on the main thread
				// (outside finishOnce.Do to avoid deadlocking with WindowClosing!).
				application.InvokeAsync(func() {
					if authWin != nil {
						authWin.Close()
					}
					if mainWin != nil {
						if mainWin.IsMinimised() {
							mainWin.UnMinimise()
						}
						mainWin.Show()
						mainWin.Focus()
					}
					if app != nil {
						app.Show()
					}
				})
				if rebuildTrayMenu != nil {
					rebuildTrayMenu()
				}
			}
		}

		if runtime.GOOS == "darwin" && authWin != nil {
			authWin.RegisterHook(events.Mac.WebViewDidFinishNavigation, func(_ *application.WindowEvent) {
				go checkCookies()
			})
		}

		go func() {
			checkCookies()
			ticker := time.NewTicker(450 * time.Millisecond)
			defer ticker.Stop()
			deadline := time.NewTimer(10 * time.Minute)
			defer deadline.Stop()
			for {
				select {
				case <-stopCh:
					return
				case <-deadline.C:
					return
				case <-ticker.C:
					checkCookies()
				}
			}
		}()
		return nil
	}

	var err error
	localWS, err = web.New(web.Options{
		Store:  opts.Store,
		Config: opts.Config,
		Addr:   "127.0.0.1:0",
		NowFn:  opts.NowFn,
		Desktop: web.DesktopHooks{
			Version:          opts.Version,
			DesktopMode:      true,
			AutoAuthLoopback: true,
			BaseDBPath:       baseDBPath,
			ConfigPath:       opts.ConfigPath,
			Secrets:          sec,
			Registry:         reg,
			Scheduler:        scheduler,
			OnConfigChanged: func(cfg config.Config) {
				setCfg(cfg)
				if rebuildTrayMenu != nil {
					rebuildTrayMenu()
				}
			},
			OnOpenNativeAuth: openAuthWindow,
			OnClearAuthCookies: func(providerID string) error {
				for _, dom := range cookieDomainsFor(providerID) {
					ClearPortalCookies(dom)
				}
				ClearPortalCookies("gosuslugi.ru")
				return nil
			},
			OnCheckUpdates: func(force bool) any {
				cur := getCfg()
				if !force && (cur.OfflineMode || !cur.CheckUpdates) {
					return updater.UpdateInfo{Available: false, CurrentVersion: opts.Version, LatestVersion: opts.Version}
				}
				return updChecker.Check(context.Background(), force)
			},
			OnDownloadUpdate: func(forceCheck bool) (any, error) {
				info := updChecker.Check(context.Background(), forceCheck)
				if !info.Available {
					return updChecker.Progress(), fmt.Errorf("no update available")
				}
				return updChecker.Download(context.Background(), info)
			},
			GetUpdateProgress: func() any {
				return updChecker.Progress()
			},
			OnInstallUpdate: func(filePath string) error {
				if strings.TrimSpace(filePath) == "" {
					filePath = updChecker.Progress().FilePath
				}
				if err := updChecker.Install(filePath); err != nil {
					return err
				}
				go func() {
					time.Sleep(400 * time.Millisecond)
					quitting.Store(true)
					checkpointStore()
					if app != nil {
						app.Quit()
					}
				}()
				return nil
			},
			OnSetQuickCaptureHotkey: registerGlobalHotkey,
			OnOpenQuickCapture: func() error {
				toggleQuickCapture()
				return nil
			},
			GetAccessibilityStatus: func() (bool, bool) {
				return AccessibilitySupported(), IsAccessibilityTrusted()
			},
			OpenAccessibilitySettings: OpenAccessibilitySettings,
			OnPrintHTML: func(_ string, docHTML string) error {
				dir := filepath.Join(os.TempDir(), "ediary-print")
				if err := os.MkdirAll(dir, 0o700); err != nil {
					return err
				}
				// Prune stale print reports older than 1 hour.
				if entries, err := os.ReadDir(dir); err == nil {
					cutoff := time.Now().Add(-1 * time.Hour)
					for _, ent := range entries {
						if info, iErr := ent.Info(); iErr == nil && info.ModTime().Before(cutoff) {
							_ = os.Remove(filepath.Join(dir, ent.Name()))
						}
					}
				}
				f, err := os.CreateTemp(dir, "ediary-report-*.html")
				if err != nil {
					return err
				}
				tmpPath := f.Name()
				if err := f.Chmod(0o600); err != nil {
					_ = f.Close()
					return err
				}
				if _, err := f.WriteString(docHTML); err != nil {
					_ = f.Close()
					return err
				}
				if err := f.Close(); err != nil {
					return err
				}
				return notify.OpenURL(tmpPath)
			},
			OnTelegramAction: func(action string, payload map[string]any) (any, error) {
				switch action {
				case "status":
					return buildTelegramStatus(), nil
				case "save":
					tok, _ := payload["token"].(string)
					tok = strings.TrimSpace(tok)
					if tok != "" {
						if _, err := sec.SetSecret("telegram_token", tok); err != nil {
							return nil, err
						}
						cfg := getCfg()
						cfg.Telegram.Token = ""
						setCfg(cfg)
						if opts.ConfigPath != "" {
							_ = config.SaveTo(opts.ConfigPath, cfg)
						} else {
							_, _ = config.Save(cfg)
						}
						if localWS != nil {
							localWS.SyncConfig(cfg)
						}
					}
					if _, err := startTelegramBot(true); err != nil {
						return buildTelegramStatus(), err
					}
					return buildTelegramStatus(), nil
				case "new_pair_code":
					tgMu.Lock()
					activeBot := tgBot
					tgMu.Unlock()
					if activeBot != nil {
						if _, err := activeBot.GeneratePairCode(); err != nil {
							return nil, err
						}
						return buildTelegramStatus(), nil
					}
					if _, err := startTelegramBot(true); err != nil {
						return buildTelegramStatus(), err
					}
					return buildTelegramStatus(), nil
				case "start":
					if _, err := startTelegramBot(false); err != nil {
						return buildTelegramStatus(), err
					}
					return buildTelegramStatus(), nil
				case "stop":
					stopTelegramBot()
					return buildTelegramStatus(), nil
				case "clear_users":
					if bs, ok := opts.Store.(storage.BotStore); ok {
						_ = bs.ClearBotUsers()
					}
					return buildTelegramStatus(), nil
				default:
					return nil, fmt.Errorf("unsupported telegram action: %s", action)
				}
			},
			OnQuit: func() {
				quitting.Store(true)
				checkpointStore()
				if app != nil {
					app.Quit()
				}
			},
			OnInstallCLI:   InstallCLIInPATH,
			OnSetAutostart: SetAutostart,
			IsAutostartEnabled: func() bool {
				return IsAutostartEnabled()
			},
			OnToggleLAN: func(enabled bool) (string, error) {
				if !enabled {
					stopLAN()
					return "", nil
				}
				return startLAN(getCfg().Desktop.LanPort)
			},
			GetLANStatus: func() (bool, string, string) {
				lanMu.Lock()
				defer lanMu.Unlock()
				return lanSrv != nil, lanURL, lanQR
			},
			GetMCPConfig: func() (string, error) {
				bin, _ := os.Executable()
				db, _ := filepath.Abs(opts.Store.Path())
				raw, err := json.Marshal(map[string]any{
					"mcpServers": map[string]any{
						"ediary": map[string]any{
							"command": bin,
							"args":    []string{"-mcp", "-db", db},
						},
					},
				}, jsontext.WithIndent("  "))
				return string(raw), err
			},
			GetDoctorReport: func() (any, error) {
				return map[string]any{
					"ok":             true,
					"version":        opts.Version,
					"schema_version": domain.CurrentSchemaVersion,
					"os":             runtime.GOOS,
					"arch":           runtime.GOARCH,
					"storage_path":   opts.Store.Path(),
					"storage_kind":   opts.Store.Kind(),
					"autostart":      IsAutostartEnabled(),
				}, nil
			},
		},
	})
	if err != nil {
		return err
	}
	defer localWS.Close()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	localSrv := &http.Server{
		Handler:           localWS.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = localSrv.Serve(ln)
	}()
	defer func() {
		stopLAN()
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = localSrv.Shutdown(shutCtx)
	}()

	if opts.Config.Desktop.LanAccess {
		_, _ = startLAN(opts.Config.Desktop.LanPort)
	}
	if tok, _ := resolveDesktopTGToken(); tok != "" {
		_, _ = startTelegramBot(false)
	}
	defer stopTelegramBot()

	schedCtx, cancelSched := context.WithCancel(context.Background())
	defer cancelSched()
	if scheduler != nil {
		scheduler.SetOfflineCheck(func() bool {
			return getCfg().OfflineMode
		})
		go scheduler.Start(schedCtx)
	}
	digestSched := service.NewDigestScheduler(opts.Store, getCfg, opts.NowFn, notify.Send)
	go digestSched.Start(schedCtx)

	localURL = "http://" + ln.Addr().String() + "/"

	quitApp := func() {
		quitting.Store(true)
		cancelSched()
		stopTelegramBot()
		stopLAN()
		checkpointStore()
		if app != nil {
			app.Quit()
		}
	}

	app = application.New(application.Options{
		Name:        "ediary",
		Description: "Local-first academic diary and study planner",
		Icon:        appIconPNG,
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		ShouldQuit: func() bool {
			quitting.Store(true)
			checkpointStore()
			return true
		},
		OnShutdown: func() {
			quitting.Store(true)
			cancelSched()
			stopTelegramBot()
			stopLAN()
			checkpointStore()
		},
	})

	mainWin = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "ediary",
		Width:     1240,
		Height:    820,
		MinWidth:  860,
		MinHeight: 600,
		URL:       localURL,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 44,
			TitleBar: application.MacTitleBar{
				AppearsTransparent: true,
				HideTitle:          true,
				FullSizeContent:    true,
			},
		},
	})

	// Hide to tray instead of quitting when MinimizeToTray is enabled (unless quitting explicitly).
	mainWin.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !quitting.Load() && getCfg().Desktop.MinimizeToTray {
			e.Cancel()
			mainWin.Hide()
		}
	})

	// Register configured global hotkey for Quick Capture (default CmdOrCtrl+Shift+E).
	if hk := strings.TrimSpace(getCfg().Desktop.QuickCaptureHotkey); hk != "" {
		if AccessibilitySupported() && !IsAccessibilityTrusted() {
			logging.Logf("warn", "hotkey", "macOS Accessibility permission not granted; global hotkey %q may be unavailable", hk)
		} else if err := registerGlobalHotkey(hk); err != nil {
			logging.Logf("warn", "hotkey", "initial hotkey register error: %v", err)
		}
	}

	// Informative System Tray / menu bar popover menu (Template Image on macOS, color ICO/PNG on Windows/Linux).
	tray = app.SystemTray.New()
	tray.SetIconPosition(application.NSImageOnly)
	applyTrayIcon := func() {
		if tray == nil {
			return
		}
		trayIcon := buildTrayIconPNG()
		if len(trayIcon) == 0 {
			logging.Logf("error", "tray", "embedded tray icon is empty for %s", runtime.GOOS)
			return
		}
		if runtime.GOOS == "darwin" {
			tray.SetTemplateIcon(trayIcon)
		} else {
			tray.SetIcon(trayIcon)
		}
		tray.SetIconPosition(application.NSImageOnly)
		logging.Logf("info", "tray", "applied tray icon (%s, %d bytes)", runtime.GOOS, len(trayIcon))
	}
	applyTrayIcon()
	tray.SetTooltip("ediary — Учебный дневник")

	// Re-apply icon and ensure visibility after the native event loop is ready (prevents macOS 27 race).
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(_ *application.ApplicationEvent) {
		appRunning.Store(true)
		applyTrayIcon()
		if tray != nil {
			tray.Show()
		}
		logging.Logf("info", "desktop", "application started, tray shown")
	})

	rebuildTrayMenu = func() {
		trayMu.Lock()
		defer trayMu.Unlock()
		if tray == nil {
			return
		}
		privacy := getCfg().PrivacyMode
		m := application.NewMenu()
		if d, err := opts.Store.Load(); err == nil && d != nil {
			now := opts.NowFn()
			live := d.LiveLessonStatus(now)
			switch {
			case live.CurrentLesson != nil:
				m.Add(fmt.Sprintf("Сейчас: %s (%d мин)", live.CurrentLesson.Subject, live.MinutesLeft)).SetEnabled(false)
			case live.NextLesson != nil:
				m.Add(fmt.Sprintf("Далее: %s в %s", live.NextLesson.Subject, live.NextLesson.StartTime)).SetEnabled(false)
			default:
				m.Add("Сегодня уроков нет").SetEnabled(false)
			}
			// Show today's extracurricular activities ("My Activities").
			todayWD := (int(now.Weekday()) + 6) % 7
			for _, act := range d.ActivitiesForYear(d.ActiveYear()) {
				if !act.Enabled || act.Day != todayWD {
					continue
				}
				m.Add(fmt.Sprintf("• %s — %s", act.StartTime, act.Title)).SetEnabled(false)
			}
			if privacy {
				m.Add("🔒 Режим приватности активен").SetEnabled(false)
			} else {
				shown := 0
				for _, hw := range d.Homeworks {
					if hw.Done || hw.AcademicYear != d.ActiveYear() {
						continue
					}
					hwID := hw.ID
					label := hw.Subject + ": " + hw.Task
					if len([]rune(label)) > 36 {
						label = string([]rune(label)[:35]) + "…"
					}
					m.Add("☐ " + label).OnClick(func(_ *application.Context) {
						_, _ = opts.Store.Update(func(dd *domain.Diary) error {
							dd.ToggleHomeworkByID(hwID, opts.NowFn())
							return nil
						})
						if localWS != nil {
							localWS.ForceReloadSSE()
						}
						rebuildTrayMenu()
					})
					shown++
					if shown >= 3 {
						break
					}
				}
			}
			m.AddSeparator()
		}
		m.Add("Открыть ediary").OnClick(func(_ *application.Context) {
			showMainWindow()
		})
		m.Add("Быстрый захват…").OnClick(func(_ *application.Context) {
			toggleQuickCapture()
		})
		m.Add("Синхронизировать").OnClick(func(_ *application.Context) {
			triggerSyncAll()
		})
		m.AddSeparator()
		m.Add("Выйти").OnClick(func(_ *application.Context) {
			quitApp()
		})
		if appRunning.Load() {
			application.InvokeAsync(func() {
				if tray != nil {
					tray.SetMenu(m)
				}
			})
		} else {
			// Set directly before app.Run() so s.menu is populated atomically prior to tray.Run().
			tray.SetMenu(m)
		}
	}
	rebuildTrayMenu()

	// Complete Native Application Menu Bar (macOS & cross-platform).
	appMenu := application.NewMenu()
	if runtime.GOOS == "darwin" {
		m := appMenu.AddSubmenu("ediary")
		m.Add("О программе ediary").OnClick(func(_ *application.Context) {
			sendUIAction(map[string]any{"action": "about"})
		})
		m.Add("Проверить обновления…").OnClick(func(_ *application.Context) {
			sendUIAction(map[string]any{"action": "check_updates"})
		})
		m.AddSeparator()
		m.Add("Настройки…").SetAccelerator("CmdOrCtrl+,").OnClick(func(_ *application.Context) {
			sendUIAction(map[string]any{"action": "navigate", "tab": "settings", "settings_tab": "general"})
		})
		m.AddSeparator()
		m.AddRole(application.Hide)
		m.AddRole(application.HideOthers)
		m.AddRole(application.ShowAll)
		m.AddSeparator()
		m.Add("Завершить ediary").SetAccelerator("CmdOrCtrl+Q").OnClick(func(_ *application.Context) {
			quitApp()
		})
	}

	fileMenu := appMenu.AddSubmenu("Файл")
	fileMenu.Add("Синхронизировать сейчас").SetAccelerator("CmdOrCtrl+Shift+S").OnClick(func(_ *application.Context) {
		triggerSyncAll()
		sendUIAction(map[string]any{"action": "sync"})
	})
	fileMenu.Add("Командная палитра…").SetAccelerator("CmdOrCtrl+K").OnClick(func(_ *application.Context) {
		sendUIAction(map[string]any{"action": "palette"})
	})
	fileMenu.Add("Быстрый захват…").SetAccelerator("CmdOrCtrl+Shift+E").OnClick(func(_ *application.Context) {
		toggleQuickCapture()
	})
	fileMenu.AddSeparator()
	fileMenu.Add("Импорт…").OnClick(func(_ *application.Context) {
		sendUIAction(map[string]any{"action": "navigate", "tab": "settings", "settings_tab": "data"})
	})
	fileMenu.Add("Экспорт…").OnClick(func(_ *application.Context) {
		sendUIAction(map[string]any{"action": "navigate", "tab": "settings", "settings_tab": "data"})
	})
	fileMenu.Add("Создать резервную копию").OnClick(func(_ *application.Context) {
		sendUIAction(map[string]any{"action": "backup"})
	})
	fileMenu.AddSeparator()
	fileMenu.Add("Закрыть окно").SetAccelerator("CmdOrCtrl+W").OnClick(func(_ *application.Context) {
		if mainWin != nil {
			if getCfg().Desktop.MinimizeToTray {
				mainWin.Hide()
			} else {
				mainWin.Close()
			}
		}
	})

	editMenu := appMenu.AddSubmenu("Правка")
	editMenu.AddRole(application.Undo)
	editMenu.AddRole(application.Redo)
	editMenu.AddSeparator()
	editMenu.AddRole(application.Cut)
	editMenu.AddRole(application.Copy)
	editMenu.AddRole(application.Paste)
	editMenu.AddRole(application.SelectAll)

	viewMenu := appMenu.AddSubmenu("Вид")
	viewMenu.Add("Обзор").SetAccelerator("CmdOrCtrl+1").OnClick(func(_ *application.Context) {
		sendUIAction(map[string]any{"action": "navigate", "tab": "overview"})
	})
	viewMenu.Add("Оценки").SetAccelerator("CmdOrCtrl+2").OnClick(func(_ *application.Context) {
		sendUIAction(map[string]any{"action": "navigate", "tab": "grades"})
	})
	viewMenu.Add("Домашние задания").SetAccelerator("CmdOrCtrl+3").OnClick(func(_ *application.Context) {
		sendUIAction(map[string]any{"action": "navigate", "tab": "homework"})
	})
	viewMenu.Add("Расписание").SetAccelerator("CmdOrCtrl+4").OnClick(func(_ *application.Context) {
		sendUIAction(map[string]any{"action": "navigate", "tab": "schedule"})
	})
	viewMenu.AddSeparator()
	viewMenu.Add("Переключить Простой / Расширенный режим").OnClick(func(_ *application.Context) {
		sendUIAction(map[string]any{"action": "toggle_mode"})
	})
	viewMenu.Add("Режим приватности (скрыть оценки)").SetAccelerator("CmdOrCtrl+Shift+P").OnClick(func(_ *application.Context) {
		sendUIAction(map[string]any{"action": "toggle_privacy"})
	})
	viewMenu.AddSeparator()
	viewMenu.AddRole(application.ToggleFullscreen)

	winMenu := appMenu.AddSubmenu("Окно")
	winMenu.AddRole(application.Minimise)
	winMenu.AddRole(application.Zoom)
	winMenu.AddSeparator()
	winMenu.Add("Показать главное окно").OnClick(func(_ *application.Context) {
		showMainWindow()
	})
	if runtime.GOOS == "darwin" {
		winMenu.AddSeparator()
		winMenu.AddRole(application.Front)
	}

	helpMenu := appMenu.AddSubmenu("Справка")
	helpMenu.Add("Руководство пользователя").OnClick(func(_ *application.Context) {
		_ = notify.OpenURL("https://sipocheno.github.io/ediary/#/docs/getting-started")
	})
	helpMenu.Add("Сообщить о проблеме…").OnClick(func(_ *application.Context) {
		_ = notify.OpenURL(web.BuildIssueURL(opts.Version))
	})
	helpMenu.AddSeparator()
	helpMenu.Add("Открыть папку данных").OnClick(func(_ *application.Context) {
		dir := filepath.Dir(opts.Store.Path())
		if dir != "" && dir != "." {
			_ = notify.OpenURL(dir)
		}
	})

	app.Menu.Set(appMenu)

	return app.Run()
}
