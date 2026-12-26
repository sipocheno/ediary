//go:build android

package mobile

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"ediary/internal/config"
	"ediary/internal/crash"
	"ediary/internal/logging"
	"ediary/internal/notify"
	"ediary/internal/ocr"
	"ediary/internal/providers"
	"ediary/internal/secrets"
	"ediary/internal/service"
	"ediary/internal/storage"
	"ediary/internal/web"
)

// Options configures the native Android Wails v3 application host.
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

// RunAndroid launches the native Wails v3.2+ Android WebView shell backed by the
// embedded local loopback web.Server, Android Keystore secrets, Share Sheet export,
// native notifications, BiometricPrompt, and WorkManager background sync hooks.
func RunAndroid(opts Options) error {
	if opts.Store == nil {
		return fmt.Errorf("storage.Store is required")
	}
	if opts.Version == "" {
		opts.Version = "7.2.1"
	}
	if opts.NowFn == nil {
		opts.NowFn = time.Now
	}

	// Ensure private Android sandbox directory is used for logs and crash dumps.
	dataDir := strings.TrimSpace(application.Mobile.StoragePath())
	if dataDir == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			dataDir = home
		}
	}
	if dataDir != "" {
		if opts.CrashDir == "" {
			opts.CrashDir = filepath.Join(dataDir, "crashes")
		}
		if lg, lErr := logging.Init(filepath.Join(dataDir, "logs")); lErr == nil {
			defer lg.Close()
			logging.Logf("info", "android", "starting ediary v%s (%s/%s)", opts.Version, runtime.GOOS, runtime.GOARCH)
		}
	}
	defer func() {
		if r := recover(); r != nil {
			_, _ = crash.RecordPanic(opts.CrashDir, opts.Version, "android", r, nil)
			panic(r)
		}
	}()
	time.AfterFunc(10*time.Second, func() {
		crash.MarkStartupHealthy(opts.CrashDir)
	})

	reg := providers.NewDefaultRegistry()
	sec := secrets.NewDefault(opts.ConfigPath)
	ocr.SetAndroidModelDir(filepath.Join(dataDir, "ocr-models"))

	var ws *web.Server
	var scheduler *service.SyncScheduler
	if ps, ok := opts.Store.(storage.ProviderStore); ok && ps != nil {
		scheduler = service.NewSyncScheduler(ps, sec, reg, opts.NowFn, func(res service.SyncResult, err error) {
			if err != nil {
				logging.Logf("error", "android-sync", "sync failed: %v", err)
			}
			if ws != nil {
				ws.ForceReloadSSE()
			}
		})
		scheduler.SetOfflineCheck(func() bool {
			if ws != nil {
				return ws.IsOfflineMode()
			}
			return opts.Config.OfflineMode
		})
	}

	cookieDomainFor := func(providerID string) string {
		switch providerID {
		case providers.ProviderMES:
			return "school.mos.ru"
		case providers.ProviderDnevnikRU:
			return "dnevnik.ru"
		case providers.ProviderEljur:
			return "eljur.ru"
		case providers.ProviderNetCity:
			return "egov66.ru"
		default:
			return "petersburgedu.ru"
		}
	}

	// Keep the bound listener open and pass it directly into ws.Serve (zero TOCTOU port race).
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("android loopback listen: %w", err)
	}
	localAddr := ln.Addr().String()

	ws, err = web.New(web.Options{
		Store:  opts.Store,
		Config: opts.Config,
		Addr:   localAddr,
		NowFn:  opts.NowFn,
		Desktop: web.DesktopHooks{
			Version:          opts.Version,
			DesktopMode:      false,
			AutoAuthLoopback: true,
			ConfigPath:       opts.ConfigPath,
			BaseDBPath:       opts.BaseDBPath,
			Secrets:          sec,
			Registry:         reg,
			Scheduler:        scheduler,
			OnPrintHTML: func(title, html string) error {
				// Export printable HTML report via Android Share Sheet instead of desktop browser.
				cacheDir := filepath.Join(dataDir, "share")
				_ = os.MkdirAll(cacheDir, 0o700)
				outPath := filepath.Join(cacheDir, "ediary-report.html")
				if wErr := os.WriteFile(outPath, []byte(html), 0o600); wErr != nil {
					return wErr
				}
				payload, _ := json.Marshal(map[string]string{
					"title": title,
					"text":  title,
					"url":   "file://" + outPath,
				})
				application.Mobile.Share(string(payload))
				return nil
			},
			OnBiometricAuth: func(reason string) error {
				application.Android.BiometricAuthenticate(reason)
				return nil
			},
			OnOpenNativeAuth: func(providerID string) error {
				p, pErr := reg.Get(providerID)
				if pErr != nil {
					return fmt.Errorf("unknown provider %q: %w", providerID, pErr)
				}
				desc := p.Descriptor()
				targetURL := desc.LoginURL
				if targetURL == "" {
					targetURL = desc.PortalURL
				}
				cbURL := fmt.Sprintf("http://%s/api/v1/providers/%s/auth", localAddr, url.PathEscape(providerID))
				authURI := fmt.Sprintf("ediary-auth://%s?domain=%s&url=%s&cb=%s&tok=%s",
					url.PathEscape(providerID),
					url.QueryEscape(cookieDomainFor(providerID)),
					url.QueryEscape(targetURL),
					url.QueryEscape(cbURL),
					url.QueryEscape(ws.Token()),
				)
				// Intercepted by WailsBridge.openURL -> in-app PortalAuthActivity (never Chrome).
				application.Mobile.OpenURL(authURI)
				return nil
			},
		},
	})
	if err != nil {
		return err
	}
	defer ws.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		if sErr := ws.Serve(ctx, ln, nil); sErr != nil {
			logging.Logf("error", "android-web", "loopback server exited: %v", sErr)
		}
	}()
	digestSched := service.NewDigestScheduler(opts.Store, func() config.Config {
		if opts.ConfigPath != "" {
			loaded, _ := config.LoadFromWithStatus(opts.ConfigPath)
			return loaded
		}
		return opts.Config
	}, opts.NowFn, notify.Send)
	go digestSched.Start(ctx)

	// Pick initial native status bar color matching active theme.
	isDark := !strings.Contains(strings.ToLower(opts.Config.Theme), "light") &&
		!strings.Contains(strings.ToLower(opts.Config.Theme), "dawn")
	bgColor := application.NewRGB(20, 20, 21)
	barColor := "#141415"
	barStyle := "light"
	if !isDark {
		bgColor = application.NewRGB(246, 245, 242)
		barColor = "#f6f5f2"
		barStyle = "dark"
	}

	app := application.New(application.Options{
		Name:        "ediary",
		Description: "Local-first academic diary",
		Android: application.AndroidOptions{
			DisableOverscroll: true,
			EnableZoom:        false,
			BackgroundColour:  bgColor,
		},
		Assets: application.AssetOptions{
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Wait briefly until the loopback HTTP server is accepting connections.
				deadline := time.Now().Add(5 * time.Second)
				for time.Now().Before(deadline) {
					c, dErr := net.DialTimeout("tcp", localAddr, 100*time.Millisecond)
					if dErr == nil {
						_ = c.Close()
						break
					}
					time.Sleep(50 * time.Millisecond)
				}
				target := "http://" + localAddr + "/#token=" + ws.Token()
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				_, _ = fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover"><meta http-equiv="refresh" content="0;url=%s"><script>location.replace(%q);</script></head><body style="margin:0;background:%s"></body></html>`, target, target, barColor)
			}),
		},
	})

	statusJSON, _ := json.Marshal(map[string]any{
		"style":  barStyle,
		"hidden": false,
		"color":  barColor,
	})
	application.Mobile.SetStatusBar(string(statusJSON))

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "ediary",
		URL:              "http://" + localAddr + "/#token=" + ws.Token(),
		BackgroundColour: bgColor,
	})

	return app.Run()
}
