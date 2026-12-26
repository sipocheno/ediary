//go:build desktop && !android && !ios

package main

import (
	"fmt"
	"io"
	"path/filepath"
	"time"

	"ediary/internal/config"
	"ediary/internal/crash"
	"ediary/internal/desktop"
	"ediary/internal/storage"
	"ediary/internal/tui"
)

const isDesktopBuild = true

func runDesktopGUI(dbPath string, appCfg config.Config, cfgStatus config.LoadStatus, nowFn func() time.Time, stderr io.Writer) int {
	baseDB, _ := filepath.Abs(dbPath)
	activeDB := appCfg.ResolveActiveDBPath(baseDB, appCfg.ActiveProfileID == "")

	crashDir := crash.DefaultDir()
	autoSafe, _ := crash.BeginStartup(crashDir, time.Now())

	initialStore, err := storage.OpenSQLite(activeDB, "ru")
	if err != nil {
		fmt.Fprintf(stderr, "Error opening diary database: %v\n", err)
		return 1
	}
	sw := storage.NewSwitchableStore(initialStore)
	defer sw.Close()

	if err := desktop.Run(desktop.Options{
		Version:    tui.Version,
		Store:      sw,
		BaseDBPath: baseDB,
		Config:     appCfg,
		ConfigPath: cfgStatus.Path,
		NowFn:      nowFn,
		SafeMode:   autoSafe,
		CrashDir:   crashDir,
	}); err != nil {
		fmt.Fprintf(stderr, "Desktop UI error: %v\n", err)
		return 1
	}
	return 0
}
