package clipboard

import (
	"errors"
	"strings"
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

func TestSelectCommandPlatforms(t *testing.T) {
	if name, _, ok := selectCommand("darwin", mockLookPath("pbcopy")); !ok || name != "pbcopy" {
		t.Fatalf("expected pbcopy on darwin, got %q ok=%v", name, ok)
	}
	if name, _, ok := selectCommand("linux", mockLookPath("wl-copy", "xclip")); !ok || name != "wl-copy" {
		t.Fatalf("expected wl-copy preferred on linux, got %q ok=%v", name, ok)
	}
	if name, args, ok := selectCommand("linux", mockLookPath("xclip")); !ok || name != "xclip" || len(args) != 2 {
		t.Fatalf("expected xclip fallback on linux, got %q args=%v ok=%v", name, args, ok)
	}
	if name, args, ok := selectCommand("linux", mockLookPath("xsel")); !ok || name != "xsel" || len(args) != 2 {
		t.Fatalf("expected xsel fallback on linux, got %q args=%v ok=%v", name, args, ok)
	}
	if name, _, ok := selectCommand("windows", mockLookPath("clip")); !ok || name != "clip" {
		t.Fatalf("expected clip on windows, got %q ok=%v", name, ok)
	}
	if _, _, ok := selectCommand("linux", mockLookPath()); ok {
		t.Fatalf("expected ok=false when no clipboard binary exists")
	}
}

func TestOSC52SequenceAndEmptyWrite(t *testing.T) {
	seq := OSC52Sequence("ediary")
	if !strings.HasPrefix(seq, "\x1b]52;c;") || !strings.HasSuffix(seq, "\x07") || !strings.Contains(seq, "ZWRpYXJ5") {
		t.Fatalf("unexpected OSC 52 sequence: %q", seq)
	}
	if err := Write(""); err == nil {
		t.Fatalf("expected error on empty clipboard Write")
	}
}
