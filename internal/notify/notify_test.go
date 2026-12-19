package notify

import (
	"strings"
	"testing"
)

func TestBuildCommandPlatformsAndEscaping(t *testing.T) {
	name, args, ok := buildCommand("darwin", `ediary "Focus"`, "Done:\nLine 2 \\ ok")
	if !ok || name != "osascript" || len(args) != 2 || args[0] != "-e" {
		t.Fatalf("unexpected darwin command: ok=%v name=%q args=%v", ok, name, args)
	}
	if !strings.Contains(args[1], `\"Focus\"`) || !strings.Contains(args[1], `\\ ok`) || strings.Contains(args[1], "\n") {
		t.Fatalf("AppleScript escaping failed: %q", args[1])
	}

	name, args, ok = buildCommand("linux", "-title", "body")
	if !ok || name != "notify-send" || len(args) != 4 || args[1] != "--" || args[2] != "-title" {
		t.Fatalf("unexpected linux command: ok=%v name=%q args=%v", ok, name, args)
	}

	name, args, ok = buildCommand("windows", "ediary's timer", "It's break time")
	if !ok || name != "powershell" || len(args) != 4 {
		t.Fatalf("unexpected windows command: ok=%v name=%q args=%v", ok, name, args)
	}
	if !strings.Contains(args[3], "ediary''s timer") || !strings.Contains(args[3], "It''s break time") {
		t.Fatalf("PowerShell escaping failed: %q", args[3])
	}

	if _, _, ok := buildCommand("plan9", "Title", "Body"); ok {
		t.Fatalf("expected unsupported OS to return ok=false")
	}
}

func TestSendEmptyIsNoOp(t *testing.T) {
	if err := Send("", "   "); err != nil {
		t.Fatalf("expected empty Send to be a no-op, got %v", err)
	}
}
