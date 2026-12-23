package main

import (
	"bytes"
	"encoding/json/v2"
	"path/filepath"
	"strings"
	"testing"

	"ediary/internal/storage"
)

func TestCLIMCPFlagsAndConfig(t *testing.T) {
	dir := t.TempDir()
	missingDB := filepath.Join(dir, "nope.db")
	var stdout, stderr bytes.Buffer

	// -mcp-write without -mcp must fail cleanly with code 2.
	if code := run([]string{"-mcp-write"}, &stdout, &stderr); code != 2 {
		t.Fatalf("expected exit 2 for -mcp-write without -mcp, got %d", code)
	}
	if !strings.Contains(stderr.String(), "-mcp-write requires -mcp") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}

	// Conflicting flags (-mcp -web) must fail with code 2.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"-mcp", "-web"}, &stdout, &stderr); code != 2 {
		t.Fatalf("expected exit 2 for -mcp -web conflict, got %d", code)
	}

	// Read-only -mcp on missing DB must NOT create the database file.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"-mcp", "-db", missingDB}, &stdout, &stderr); code == 0 {
		t.Fatalf("expected non-zero exit for -mcp on missing DB")
	}
	if storage.FileExists(missingDB) {
		t.Fatalf("-mcp read-only mode created missing database file!")
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected empty stdout on -mcp open error, got %q", stdout.String())
	}

	// -mcp-config prints valid mcpServers JSON snippet to stdout and hint to stderr.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"-mcp-config", "-db", missingDB}, &stdout, &stderr); code != 0 {
		t.Fatalf("-mcp-config failed code=%d stderr=%s", code, stderr.String())
	}
	var cfg struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &cfg); err != nil {
		t.Fatalf("-mcp-config invalid JSON: %v\nraw=%s", err, stdout.String())
	}
	srv, ok := cfg.MCPServers["ediary"]
	if !ok || srv.Command == "" || len(srv.Args) < 3 || srv.Args[0] != "-mcp" || srv.Args[1] != "-db" {
		t.Fatalf("unexpected -mcp-config payload: %+v", cfg)
	}
	if storage.FileExists(missingDB) {
		t.Fatalf("-mcp-config created missing DB!")
	}
}
