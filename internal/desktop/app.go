//go:build desktop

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

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/notify"
	"ediary/internal/providers"
	"ediary/internal/secrets"
	"ediary/internal/service"
	"ediary/internal/storage"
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
}

// Run launches the native Wails v3 window, system tray, background sync poller,
// and optional LAN phone server.
func Run(opts Options) error {
	if opts.Store == nil {
		return fmt.Errorf("storage.Store is required")
	}
	if opts.Version == "" {
		opts.Version = "6.1.0"
	}
	if opts.NowFn == nil {
		opts.NowFn = time.Now
	}

	reg := providers.NewDefaultRegistry()
	sec := secrets.NewDefault(opts.ConfigPath)
	updChecker := updater.New(opts.Version, updater.DefaultRepo)

	var (
		app            *application.App
		mainWin        *application.WebviewWindow
		localWS        *web.Server
		quitting       atomic.Bool
		cfgMu          sync.Mutex
		lanLifecycleMu sync.Mutex
		lanMu          sync.Mutex
		trayMu         sync.Mutex
		lanSrv         *http.Server
		lanURL         string
		lanQR          string
		lanToken       string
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
		// Persist profile entry and ensure local profile exists in config.json.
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

	ps, _ := opts.Store.(storage.ProviderStore)
	var scheduler *service.SyncScheduler
	if ps != nil {
		scheduler = service.NewSyncScheduler(ps, sec, reg, opts.NowFn, func(res service.SyncResult, err error) {
			if rebuildTrayMenu != nil {
				rebuildTrayMenu()
			}
			if err != nil || !getCfg().Desktop.Notifications {
				return
			}
			if len(res.NewGrades) > 0 {
				g := res.NewGrades[0]
				title := "ediary — новая оценка"
				body := fmt.Sprintf("%s: %s", g.Subject, g.RawValue)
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
				notify.Send(title, body)
			} else if len(res.ChangedGrades) > 0 {
				cg := res.ChangedGrades[0]
				if cg.Deleted {
					notify.Send("ediary — оценка удалена", fmt.Sprintf("%s: %s (%s)", cg.Subject, cg.OldVal, cg.Date))
				} else {
					notify.Send("ediary — оценка изменена", fmt.Sprintf("%s: %s → %s (%s)", cg.Subject, cg.OldVal, cg.NewVal, cg.Date))
				}
			} else if len(res.NewFinalGrades) > 0 {
				fg := res.NewFinalGrades[0]
				notify.Send("ediary — итоговая оценка", fmt.Sprintf("%s: %s (%s)", fg.Subject, fg.RawValue, fg.Comment))
			}
		})
	}

	lanToken, _ = web.GenerateToken()
	stopLANLocked := func() {
		lanMu.Lock()
		srv := lanSrv
		lanSrv = nil
		lanURL = ""
		lanQR = ""
		lanMu.Unlock()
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
		if ip := web.DetectLANIP(); ip != "" {
			u = fmt.Sprintf("http://%s:%d/#token=%s", ip, port, lanToken)
		}
		qr, _ := web.EncodeQRDataURL(u, 260)
		lanMu.Lock()
		lanSrv = srv
		lanURL = u
		lanQR = qr
		lanMu.Unlock()
		go func() {
			_ = srv.Serve(ln)
			ws.Close()
		}()
		return u, nil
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
			// Isolate portal grades inside a dedicated synced profile DB so local/demo data never mixes!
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
			// Immediately notify the UI so onboarding/login state updates WITHOUT waiting or restarting!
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
		cookieDomain := "petersburgedu.ru"
		if providerID == providers.ProviderMES {
			cookieDomain = "mos.ru"
		}
		// Fast path: reuse persistent cookie store immediately if session is already valid!
		if existingCookies, cErr := ReadPortalCookies(cookieDomain); cErr == nil && tryApplyCookies(providerID, prov, existingCookies) {
			return nil
		}
		if providerID == providers.ProviderMES {
			if existingCookies, cErr := ReadPortalCookies("mosreg.ru"); cErr == nil && tryApplyCookies(providerID, prov, existingCookies) {
				return nil
			}
		}

		authWin := app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:   "ediary-auth-" + providerID,
			Title:  "Вход — " + desc.Name["ru"],
			Width:  980,
			Height: 720,
			URL:    desc.LoginURL,
		})
		authWin.Show()

		var finishOnce sync.Once
		var checking atomic.Bool
		stopCh := make(chan struct{})
		checkCookies := func() {
			if !checking.CompareAndSwap(false, true) {
				return
			}
			defer checking.Store(false)
			cookies, cErr := ReadPortalCookies(cookieDomain)
			ok := cErr == nil && tryApplyCookies(providerID, prov, cookies)
			if !ok && providerID == providers.ProviderMES {
				if altCookies, altErr := ReadPortalCookies("mosreg.ru"); altErr == nil {
					ok = tryApplyCookies(providerID, prov, altCookies)
				}
			}
			if !ok {
				return
			}
			finishOnce.Do(func() {
				close(stopCh)
				authWin.Close()
				if rebuildTrayMenu != nil {
					rebuildTrayMenu()
				}
				if mainWin != nil {
					mainWin.Show()
					mainWin.Focus()
				}
			})
		}

		// Trigger cookie check immediately after every page navigation finish AND on close!
		if runtime.GOOS == "darwin" {
			authWin.RegisterHook(events.Mac.WebViewDidFinishNavigation, func(_ *application.WindowEvent) {
				go checkCookies()
			})
		}
		authWin.RegisterHook(events.Common.WindowClosing, func(_ *application.WindowEvent) {
			finishOnce.Do(func() {
				close(stopCh)
			})
		})

		// Fast 450ms background polling while the login window is open.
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

	// Internal loopback server for the desktop WebView (auto-auth cookie on loopback only!).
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
			},
			OnOpenNativeAuth: openAuthWindow,
			OnClearAuthCookies: func(providerID string) error {
				switch providerID {
				case providers.ProviderMES:
					ClearPortalCookies("mos.ru")
					ClearPortalCookies("mosreg.ru")
				default:
					ClearPortalCookies("petersburgedu.ru")
				}
				ClearPortalCookies("gosuslugi.ru")
				return nil
			},
			OnCheckUpdates: func(force bool) any {
				if !force && !getCfg().CheckUpdates {
					return updater.UpdateInfo{Available: false, CurrentVersion: opts.Version, LatestVersion: opts.Version}
				}
				return updChecker.Check(context.Background(), force)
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

	schedCtx, cancelSched := context.WithCancel(context.Background())
	defer cancelSched()
	if scheduler != nil {
		go scheduler.Start(schedCtx)
	}

	localURL := "http://" + ln.Addr().String() + "/"

	app = application.New(application.Options{
		Name:        "ediary",
		Description: "Local-first academic diary and study planner",
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		OnShutdown: func() {
			quitting.Store(true)
			cancelSched()
			stopLAN()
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

	// Hide to tray instead of quitting when MinimizeToTray is enabled.
	mainWin.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !quitting.Load() && getCfg().Desktop.MinimizeToTray {
			e.Cancel()
			mainWin.Hide()
		}
	})

	// Informative System Tray / menu bar popover menu.
	tray = app.SystemTray.New()
	trayIcon := buildTrayIconPNG()
	if runtime.GOOS == "darwin" {
		tray.SetTemplateIcon(trayIcon)
	} else {
		tray.SetIcon(trayIcon)
	}
	tray.SetTooltip("ediary — Учебный дневник")

	rebuildTrayMenu = func() {
		trayMu.Lock()
		defer trayMu.Unlock()
		if tray == nil {
			return
		}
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
				m.Add("• " + label).OnClick(func(_ *application.Context) {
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
			m.AddSeparator()
		}
		m.Add("Открыть ediary").OnClick(func(_ *application.Context) {
			mainWin.Show()
			mainWin.Focus()
		})
		m.Add("Синхронизировать").OnClick(func(_ *application.Context) {
			if ps == nil || scheduler == nil {
				return
			}
			go func() {
				accts, _ := ps.ListProviderAccounts()
				for _, a := range accts {
					if a.Enabled {
						_, _ = scheduler.SyncNow(context.Background(), a.ID, false)
					}
				}
				rebuildTrayMenu()
			}()
		})
		m.AddSeparator()
		m.Add("Выйти").OnClick(func(_ *application.Context) {
			quitting.Store(true)
			app.Quit()
		})
		tray.SetMenu(m)
	}
	rebuildTrayMenu()

	// Native app menu.
	appMenu := application.NewMenu()
	if runtime.GOOS == "darwin" {
		m := appMenu.AddSubmenu("ediary")
		m.AddRole(application.About)
		m.AddSeparator()
		m.Add("Настройки…").SetAccelerator("CmdOrCtrl+,").OnClick(func(_ *application.Context) {
			mainWin.Show()
			mainWin.Focus()
		})
		m.AddSeparator()
		m.AddRole(application.Hide)
		m.AddRole(application.Quit)
	}
	editMenu := appMenu.AddSubmenu("Edit")
	editMenu.AddRole(application.Undo)
	editMenu.AddRole(application.Redo)
	editMenu.AddSeparator()
	editMenu.AddRole(application.Cut)
	editMenu.AddRole(application.Copy)
	editMenu.AddRole(application.Paste)
	editMenu.AddRole(application.SelectAll)
	app.Menu.Set(appMenu)

	// Silence unused helper check if strings unused.
	_ = strings.TrimSpace

	return app.Run()
}
