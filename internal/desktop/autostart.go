//go:build desktop && !android && !ios

package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func autostartPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", fmt.Errorf("home directory unavailable")
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "LaunchAgents", "dev.ediary.desktop.plist"), nil
	case "linux":
		return filepath.Join(home, ".config", "autostart", "ediary.desktop"), nil
	default:
		return "", fmt.Errorf("autostart unsupported on %s", runtime.GOOS)
	}
}

// IsAutostartEnabled reports whether the desktop app is registered to launch on login.
func IsAutostartEnabled() bool {
	p, err := autostartPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

// SetAutostart enables or disables launch-on-login without requiring CLI flags.
func SetAutostart(enabled bool) error {
	p, err := autostartPath()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	bin, _ = filepath.Abs(bin)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	var content string
	switch runtime.GOOS {
	case "darwin":
		esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(bin)
		content = fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>dev.ediary.desktop</string>
  <key>ProgramArguments</key>
  <array><string>%s</string></array>
  <key>RunAtLoad</key><true/>
</dict>
</plist>
`, esc)
	case "linux":
		esc := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`", `%`, `%%`).Replace(bin)
		content = fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=ediary
Exec="%s"
Terminal=false
X-GNOME-Autostart-enabled=true
`, esc)
	}
	return os.WriteFile(p, []byte(content), 0o644)
}

// InstallCLIInPATH installs a symlink to the current executable in ~/.local/bin/ediary
// (or /usr/local/bin/ediary if writable).
func InstallCLIInPATH() (string, error) {
	bin, err := os.Executable()
	if err != nil {
		return "", err
	}
	bin, _ = filepath.Abs(bin)
	home, _ := os.UserHomeDir()
	candidates := []string{"/usr/local/bin/ediary"}
	if home != "" {
		candidates = append(candidates, filepath.Join(home, ".local", "bin", "ediary"))
	}
	var lastErr error
	for _, target := range candidates {
		dir := filepath.Dir(target)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			lastErr = err
			continue
		}
		_ = os.Remove(target)
		if err := os.Symlink(bin, target); err != nil {
			lastErr = err
			continue
		}
		return target, nil
	}
	return "", lastErr
}
