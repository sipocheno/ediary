package clipboard

import (
	"errors"
	"slices"
	"testing"
)

func mockLookPath(available ...string) func(string) (string, error) {
	set := make(map[string]bool, len(available))
	for _, a := range available {
		set[a] = true
	}
	return func(name string) (string, error) {
		if set[name] {
			return "/usr/bin/" + name, nil
		}
		return "", errors.New("not found")
	}
}

func mockEnv(kv map[string]string) func(string) string {
	return func(k string) string {
		return kv[k]
	}
}

func TestSelectCommandsAndWaylandFallback(t *testing.T) {
	noEnv := mockEnv(nil)

	if cmds := selectCommands("darwin", noEnv, mockLookPath("pbcopy")); len(cmds) != 1 || cmds[0].name != "pbcopy" {
		t.Fatalf("expected pbcopy on darwin, got %+v", cmds)
	}

	// Bug #32 fix: on Linux Wayland, wl-copy is tried first, with xclip & xsel kept as fallbacks.
	waylandEnv := mockEnv(map[string]string{"WAYLAND_DISPLAY": "wayland-0"})
	var tried []string
	err := writeWithRunner("hello", "linux", waylandEnv, mockLookPath("wl-copy", "xclip", "xsel"), func(c clipCommand, _ string) error {
		tried = append(tried, c.name)
		if c.name == "wl-copy" {
			return errors.New("failed to connect to Wayland compositor")
		}
		return nil
	})
	if err != nil || !slices.Equal(tried, []string{"wl-copy", "xclip"}) {
		t.Fatalf("expected wl-copy -> xclip fallback, tried=%v err=%v", tried, err)
	}

	// On Linux X11 (WAYLAND_DISPLAY empty), skip wl-copy and pick xclip -> xsel.
	x11Env := mockEnv(map[string]string{"DISPLAY": ":0"})
	cmdsX11 := selectCommands("linux", x11Env, mockLookPath("wl-copy", "xclip", "xsel"))
	if len(cmdsX11) != 2 || cmdsX11[0].name != "xclip" || cmdsX11[1].name != "xsel" {
		t.Fatalf("expected xclip then xsel on X11, got %+v", cmdsX11)
	}

	// On Windows, prefer PowerShell UTF-8 Set-Clipboard with clip fallback.
	cmdsWin := selectCommands("windows", noEnv, mockLookPath("powershell", "clip"))
	if len(cmdsWin) != 2 || cmdsWin[0].name != "powershell" || cmdsWin[1].name != "clip" {
		t.Fatalf("expected powershell then clip on windows, got %+v", cmdsWin)
	}

	if cmds := selectCommands("linux", noEnv, mockLookPath()); len(cmds) != 0 {
		t.Fatalf("expected no commands when no utility exists")
	}
}

func TestEmptyWriteErrors(t *testing.T) {
	if err := Write(""); err == nil {
		t.Fatalf("expected error on empty clipboard Write")
	}
}
