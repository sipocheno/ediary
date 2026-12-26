//go:build android

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"ediary/internal/config"
	"ediary/internal/crash"
	"ediary/internal/mobile"
	"ediary/internal/storage"
)

const (
	isDesktopBuild    = true
	androidAppVersion = "7.2.0"
)

func init() {
	// Required by Wails v3 c-shared mode: libwails.so does not invoke main() automatically.
	application.RegisterAndroidMain(main)
}

// run bypasses CLI/TUI/Bot/MCP initialization on Android to keep libwails.so lean.
func run(_ []string, _, stderr io.Writer) int {
	return runDesktopGUI("diary.db", config.Default(), config.LoadStatus{}, time.Now, stderr)
}

func runDesktopGUI(dbPath string, appCfg config.Config, cfgStatus config.LoadStatus, nowFn func() time.Time, stderr io.Writer) int {
	sandbox := application.Mobile.StoragePath()
	if sandbox == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			sandbox = home
		}
	}
	if sandbox != "" {
		_ = os.MkdirAll(sandbox, 0o700)
		dbPath = filepath.Join(sandbox, "diary.db")
		if cfgStatus.Path == "" {
			cfgStatus.Path = filepath.Join(sandbox, "config.json")
			appCfg, cfgStatus = config.LoadFromWithStatus(cfgStatus.Path)
		}
	}

	baseDB, _ := filepath.Abs(dbPath)
	activeDB := appCfg.ResolveActiveDBPath(baseDB, appCfg.ActiveProfileID == "")

	crashDir := filepath.Join(filepath.Dir(baseDB), "crashes")
	autoSafe, _ := crash.BeginStartup(crashDir, time.Now())

	initialStore, err := storage.OpenSQLite(activeDB, "ru")
	if err != nil {
		fmt.Fprintf(stderr, "Error opening Android diary database: %v\n", err)
		return 1
	}
	sw := storage.NewSwitchableStore(initialStore)
	defer sw.Close()

	if err := mobile.RunAndroid(mobile.Options{
		Version:    androidAppVersion,
		Store:      sw,
		BaseDBPath: baseDB,
		Config:     appCfg,
		ConfigPath: cfgStatus.Path,
		NowFn:      nowFn,
		SafeMode:   autoSafe,
		CrashDir:   crashDir,
	}); err != nil {
		fmt.Fprintf(stderr, "Android UI error: %v\n", err)
		return 1
	}
	return 0
}
