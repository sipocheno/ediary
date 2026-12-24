package clipboard

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const copyTimeout = 3 * time.Second

type clipCommand struct {
	name string
	args []string
}

// Read returns plain text from the OS clipboard using native platform utilities (zero CGO).
func Read() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), copyTimeout)
	defer cancel()
	var candidates []clipCommand
	switch runtime.GOOS {
	case "darwin":
		if _, err := exec.LookPath("pbpaste"); err == nil {
			candidates = append(candidates, clipCommand{name: "pbpaste"})
		}
	case "linux":
		if strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) != "" {
			if _, err := exec.LookPath("wl-paste"); err == nil {
				candidates = append(candidates, clipCommand{name: "wl-paste", args: []string{"-n"}})
			}
		}
		if _, err := exec.LookPath("xclip"); err == nil {
			candidates = append(candidates, clipCommand{name: "xclip", args: []string{"-selection", "clipboard", "-o"}})
		}
		if _, err := exec.LookPath("xsel"); err == nil {
			candidates = append(candidates, clipCommand{name: "xsel", args: []string{"--clipboard", "--output"}})
		}
	case "windows":
		if _, err := exec.LookPath("powershell"); err == nil {
			candidates = append(candidates, clipCommand{
				name: "powershell",
				args: []string{"-NoProfile", "-NonInteractive", "-Command", "Get-Clipboard -Raw"},
			})
		}
	}
	if len(candidates) == 0 {
		return "", fmt.Errorf("no clipboard read utility found for %s", runtime.GOOS)
	}
	var lastErr error
	for _, c := range candidates {
		out, err := exec.CommandContext(ctx, c.name, c.args...).Output()
		if err == nil {
			return string(out), nil
		}
		lastErr = err
	}
	return "", lastErr
}

// Write copies text into the OS clipboard using native platform utilities (zero CGO),
// falling back automatically when a primary utility fails (e.g. wl-copy -> xclip/xsel on XWayland/SSH, Bug #32 fix).
func Write(text string) error {
	return writeWithRunner(text, runtime.GOOS, os.Getenv, exec.LookPath, runCommand)
}

func runCommand(cmdSpec clipCommand, text string) error {
	ctx, cancel := context.WithTimeout(context.Background(), copyTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, cmdSpec.name, cmdSpec.args...)
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func writeWithRunner(
	text string,
	goos string,
	getenv func(string) string,
	lookPath func(string) (string, error),
	runner func(clipCommand, string) error,
) error {
	if text == "" {
		return fmt.Errorf("clipboard text is empty")
	}
	candidates := selectCommands(goos, getenv, lookPath)
	if len(candidates) == 0 {
		return fmt.Errorf("no clipboard utility found for %s", goos)
	}
	var lastErr error
	for _, c := range candidates {
		if err := runner(c, text); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	return lastErr
}

func selectCommands(goos string, getenv func(string) string, lookPath func(string) (string, error)) []clipCommand {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	var out []clipCommand
	switch goos {
	case "darwin":
		if _, err := lookPath("pbcopy"); err == nil {
			out = append(out, clipCommand{name: "pbcopy"})
		}
	case "linux":
		if strings.TrimSpace(getenv("WAYLAND_DISPLAY")) != "" {
			if _, err := lookPath("wl-copy"); err == nil {
				out = append(out, clipCommand{name: "wl-copy"})
			}
		}
		if _, err := lookPath("xclip"); err == nil {
			out = append(out, clipCommand{name: "xclip", args: []string{"-selection", "clipboard"}})
		}
		if _, err := lookPath("xsel"); err == nil {
			out = append(out, clipCommand{name: "xsel", args: []string{"--clipboard", "--input"}})
		}
	case "windows":
		if _, err := lookPath("powershell"); err == nil {
			out = append(out, clipCommand{
				name: "powershell",
				args: []string{
					"-NoProfile",
					"-NonInteractive",
					"-Command",
					"[Console]::InputEncoding = [System.Text.Encoding]::UTF8; Set-Clipboard -Value ([Console]::In.ReadToEnd())",
				},
			})
		}
		if _, err := lookPath("clip"); err == nil {
			out = append(out, clipCommand{name: "clip"})
		}
	}
	return out
}
