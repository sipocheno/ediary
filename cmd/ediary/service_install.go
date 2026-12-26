//go:build !android

package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func renderServiceManifest(goos, mode, binPath, dbPath, workDir, logDir string) (manifestPath, content string, err error) {
	flagArg := "-daemon"
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "daemon":
		flagArg = "-daemon"
	case "web":
		flagArg = "-web"
	case "bot":
		flagArg = "-bot"
	default:
		return "", "", fmt.Errorf("invalid -service-mode %q (use daemon, web, or bot)", mode)
	}

	home, _ := os.UserHomeDir()
	switch goos {
	case "darwin":
		manifestPath = filepath.Join(home, "Library", "LaunchAgents", "dev.ediary.daemon.plist")
		outLog := filepath.Join(logDir, "ediary.out.log")
		errLog := filepath.Join(logDir, "ediary.err.log")
		content = fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>dev.ediary.daemon</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>%s</string>
    <string>-db</string>
    <string>%s</string>
  </array>
  <key>WorkingDirectory</key><string>%s</string>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key><string>%s</string>
  <key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`, xmlEscape(binPath), xmlEscape(flagArg), xmlEscape(dbPath), xmlEscape(workDir), xmlEscape(outLog), xmlEscape(errLog))
		return manifestPath, content, nil

	case "linux":
		manifestPath = filepath.Join(home, ".config", "systemd", "user", "ediary.service")
		escSystemd := func(s string) string {
			s = strings.ReplaceAll(s, "%", "%%")
			s = strings.ReplaceAll(s, `"`, `\"`)
			return s
		}
		content = fmt.Sprintf(`[Unit]
Description=ediary academic diary daemon (%s)
After=network-online.target

[Service]
ExecStart="%s" %s -db "%s"
WorkingDirectory=%s
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
`, mode, escSystemd(binPath), flagArg, escSystemd(dbPath), escSystemd(workDir))
		return manifestPath, content, nil

	default:
		return "", "", fmt.Errorf("system service installer supports macOS and Linux (got %s)", goos)
	}
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
	return r.Replace(s)
}

func runServiceCommand(action, mode, dbPath string, dryRun bool, stdout, stderr io.Writer) int {
	action = strings.ToLower(strings.TrimSpace(action))
	if mode == "" {
		mode = "daemon"
	}
	binPath, err := os.Executable()
	if err != nil {
		binPath = "ediary"
	}
	absBin, err := filepath.Abs(binPath)
	if err == nil {
		binPath = absBin
	}
	absDB := dbPath
	if abs, err := filepath.Abs(dbPath); err == nil {
		absDB = abs
	}
	workDir := filepath.Dir(absDB)
	home, _ := os.UserHomeDir()
	logDir := filepath.Join(home, ".local", "state", "ediary")
	if runtime.GOOS == "darwin" {
		logDir = filepath.Join(home, "Library", "Logs", "ediary")
	}

	manifestPath, content, err := renderServiceManifest(runtime.GOOS, mode, binPath, absDB, workDir, logDir)
	if err != nil {
		fmt.Fprintf(stderr, "Service error: %v\n", err)
		return 1
	}

	switch action {
	case "install":
		if dryRun {
			fmt.Fprintf(stdout, "# %s\n%s", manifestPath, content)
			return 0
		}
		if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
			fmt.Fprintf(stderr, "Service mkdir error: %v\n", err)
			return 1
		}
		if err := os.MkdirAll(logDir, 0o755); err != nil {
			fmt.Fprintf(stderr, "Service log dir error: %v\n", err)
			return 1
		}
		if err := os.WriteFile(manifestPath, []byte(content), 0o644); err != nil {
			fmt.Fprintf(stderr, "Service write error: %v\n", err)
			return 1
		}
		if runtime.GOOS == "darwin" {
			_ = exec.Command("launchctl", "unload", manifestPath).Run()
			if out, err := exec.Command("launchctl", "load", manifestPath).CombinedOutput(); err != nil {
				fmt.Fprintf(stderr, "launchctl load warning: %v (%s)\n", err, strings.TrimSpace(string(out)))
			}
		} else {
			_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
			if out, err := exec.Command("systemctl", "--user", "enable", "--now", "ediary.service").CombinedOutput(); err != nil {
				fmt.Fprintf(stderr, "systemctl enable warning: %v (%s)\n", err, strings.TrimSpace(string(out)))
			}
		}
		fmt.Fprintf(stdout, "Installed service manifest: %s\n", manifestPath)
		return 0

	case "status":
		if _, err := os.Stat(manifestPath); err != nil {
			fmt.Fprintf(stdout, "Service not installed (%s)\n", manifestPath)
			return 0
		}
		fmt.Fprintf(stdout, "Manifest: %s\n", manifestPath)
		if runtime.GOOS == "darwin" {
			out, _ := exec.Command("launchctl", "list", "dev.ediary.daemon").CombinedOutput()
			fmt.Fprintln(stdout, strings.TrimSpace(string(out)))
		} else {
			out, _ := exec.Command("systemctl", "--user", "status", "ediary.service", "--no-pager").CombinedOutput()
			fmt.Fprintln(stdout, strings.TrimSpace(string(out)))
		}
		return 0

	case "uninstall":
		if dryRun {
			fmt.Fprintf(stdout, "Would uninstall: %s\n", manifestPath)
			return 0
		}
		if runtime.GOOS == "darwin" {
			_ = exec.Command("launchctl", "unload", manifestPath).Run()
		} else {
			_ = exec.Command("systemctl", "--user", "disable", "--now", "ediary.service").Run()
			_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
		}
		if err := os.Remove(manifestPath); err != nil && !os.IsNotExist(err) {
			fmt.Fprintf(stderr, "Service remove error: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Uninstalled service: %s\n", manifestPath)
		return 0

	default:
		fmt.Fprintf(stderr, "Error: -service must be install, status, or uninstall (got %q)\n", action)
		return 2
	}
}
