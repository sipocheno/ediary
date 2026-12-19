package clipboard

import (
	"context"
	"encoding/base64"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const copyTimeout = 3 * time.Second

// Write copies text into the OS clipboard using native platform utilities (zero CGO).
func Write(text string) error {
	if text == "" {
		return fmt.Errorf("clipboard text is empty")
	}
	name, args, ok := selectCommand(runtime.GOOS, exec.LookPath)
	if !ok {
		return fmt.Errorf("no clipboard utility found for %s", runtime.GOOS)
	}

	ctx, cancel := context.WithTimeout(context.Background(), copyTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

// OSC52Sequence returns an ANSI OSC 52 escape sequence encoding text for SSH/terminal clipboards.
func OSC52Sequence(text string) string {
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	return "\x1b]52;c;" + encoded + "\x07"
}

func selectCommand(goos string, lookPath func(string) (string, error)) (name string, args []string, ok bool) {
	switch goos {
	case "darwin":
		if _, err := lookPath("pbcopy"); err == nil {
			return "pbcopy", nil, true
		}
	case "linux":
		if _, err := lookPath("wl-copy"); err == nil {
			return "wl-copy", nil, true
		}
		if _, err := lookPath("xclip"); err == nil {
			return "xclip", []string{"-selection", "clipboard"}, true
		}
		if _, err := lookPath("xsel"); err == nil {
			return "xsel", []string{"--clipboard", "--input"}, true
		}
	case "windows":
		if _, err := lookPath("clip"); err == nil {
			return "clip", nil, true
		}
	}
	return "", nil, false
}
