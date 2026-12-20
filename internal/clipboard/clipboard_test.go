package clipboard

import (
	"errors"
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

func TestSelectCommandPlatforms(t *testing.T) {
	noEnv := mockEnv(nil)

	if name, _, ok := selectCommand("darwin", noEnv, mockLookPath("pbcopy")); !ok || name != "pbcopy" {
		t.Fatalf("expected pbcopy on darwin, got %q ok=%v", name, ok)
	}

	// On Linux Wayland, wl-copy is preferred when WAYLAND_DISPLAY is set.
	waylandEnv := mockEnv(map[string]string{"WAYLAND_DISPLAY": "wayland-0"})
	if name, _, ok := selectCommand("linux", waylandEnv, mockLookPath("wl-copy", "xclip")); !ok || name != "wl-copy" {
		t.Fatalf("expected wl-copy on Wayland, got %q ok=%v", name, ok)
	}

	// On Linux X11 (WAYLAND_DISPLAY empty), skip wl-copy and pick xclip instead.
	x11Env := mockEnv(map[string]string{"DISPLAY": ":0"})
	if name, args, ok := selectCommand("linux", x11Env, mockLookPath("wl-copy", "xclip")); !ok || name != "xclip" || len(args) != 2 {
		t.Fatalf("expected xclip on X11 when WAYLAND_DISPLAY is empty, got %q args=%v ok=%v", name, args, ok)
	}
	if name, args, ok := selectCommand("linux", x11Env, mockLookPath("xsel")); !ok || name != "xsel" || len(args) != 2 {
		t.Fatalf("expected xsel fallback on linux, got %q args=%v ok=%v", name, args, ok)
	}

	// On Windows, prefer PowerShell UTF-8 Set-Clipboard over legacy clip.exe.
	if name, args, ok := selectCommand("windows", noEnv, mockLookPath("powershell", "clip")); !ok || name != "powershell" || len(args) < 3 {
		t.Fatalf("expected powershell on windows for UTF-8 clipboard, got %q args=%v ok=%v", name, args, ok)
	}
	if name, _, ok := selectCommand("windows", noEnv, mockLookPath("clip")); !ok || name != "clip" {
		t.Fatalf("expected clip fallback on windows, got %q ok=%v", name, ok)
	}
	if _, _, ok := selectCommand("linux", noEnv, mockLookPath()); ok {
		t.Fatalf("expected ok=false when no clipboard binary exists")
	}
}

func TestEmptyWriteErrors(t *testing.T) {
	if err := Write(""); err == nil {
		t.Fatalf("expected error on empty clipboard Write")
	}
}
