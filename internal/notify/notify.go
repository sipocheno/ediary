package notify

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const (
	sendTimeout = 3 * time.Second
	hookTimeout = 5 * time.Second
)

// Send dispatches a native OS desktop notification (macOS, Linux, or Windows).
// It silently succeeds as a no-op if the platform tool is unavailable or title/body are empty.
func Send(title, body string) error {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if title == "" && body == "" {
		return nil
	}

	name, args, ok := buildCommand(runtime.GOOS, title, body)
	if !ok {
		return nil
	}
	if _, err := exec.LookPath(name); err != nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.Run()
}

// RunEventHook runs the optional user-configured shell command from config.json (on_event_hook)
// passing event metadata strictly via environment variables (EDIARY_EVENT, EDIARY_SUBJECT, EDIARY_DETAIL).
func RunEventHook(hookCmd, event, subject, detail string) error {
	hookCmd = strings.TrimSpace(hookCmd)
	if hookCmd == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), hookTimeout)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", hookCmd)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", hookCmd)
	}
	cmd.Env = append(os.Environ(),
		"EDIARY_EVENT="+strings.TrimSpace(event),
		"EDIARY_SUBJECT="+strings.TrimSpace(subject),
		"EDIARY_DETAIL="+strings.TrimSpace(detail),
	)
	return cmd.Run()
}

// OpenURL opens a URL or local file path using the OS default handler (zero CGO).
func OpenURL(target string) error {
	target = strings.TrimSpace(target)
	if target == "" {
		return fmt.Errorf("empty link target")
	}
	var name string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		name, args = "open", []string{target}
	case "linux":
		name, args = "xdg-open", []string{target}
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", target}
	default:
		return fmt.Errorf("opening links is not supported on %s", runtime.GOOS)
	}
	if _, err := exec.LookPath(name); err != nil {
		return fmt.Errorf("%s not found: %w", name, err)
	}
	cmd := exec.Command(name, args...)
	return cmd.Start()
}

func buildCommand(goos, title, body string) (name string, args []string, ok bool) {
	switch goos {
	case "darwin":
		script := fmt.Sprintf(
			`display notification "%s" with title "%s" sound name "Glass"`,
			escapeAppleScript(body),
			escapeAppleScript(title),
		)
		return "osascript", []string{"-e", script}, true

	case "linux":
		return "notify-send", []string{"--app-name=ediary", "--", title, body}, true

	case "windows":
		psScript := fmt.Sprintf(
			`[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null; `+
				`$xml = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02); `+
				`$nodes = $xml.GetElementsByTagName('text'); `+
				`$nodes.Item(0).AppendChild($xml.CreateTextNode('%s')) | Out-Null; `+
				`$nodes.Item(1).AppendChild($xml.CreateTextNode('%s')) | Out-Null; `+
				`$toast = [Windows.UI.Notifications.ToastNotification]::new($xml); `+
				`[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('ediary').Show($toast)`,
			escapePowerShellSingle(title),
			escapePowerShellSingle(body),
		)
		return "powershell", []string{"-NoProfile", "-NonInteractive", "-Command", psScript}, true

	default:
		return "", nil, false
	}
}

func escapeAppleScript(s string) string {
	r := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"\r\n", " ",
		"\n", " ",
		"\r", " ",
	)
	return r.Replace(s)
}

func escapePowerShellSingle(s string) string {
	r := strings.NewReplacer(
		`'`, `''`,
		"\r\n", " ",
		"\n", " ",
		"\r", " ",
	)
	return r.Replace(s)
}
