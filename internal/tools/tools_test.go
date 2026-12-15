package tools

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/AnirudhGirish/shrike-tui/internal/config"
	"github.com/AnirudhGirish/shrike-tui/internal/execx"
)

func TestPathPrecedence(t *testing.T) {
	dir := t.TempDir()
	tool := filepath.Join(dir, "mpremote")
	os.WriteFile(tool, []byte("#!/bin/sh\n"), 0o755)
	origLP, origDirs := execx.LookPath, UserBinDirs
	defer func() { execx.LookPath, UserBinDirs = origLP, origDirs }()
	execx.LookPath = func(string) (string, error) { return "", errors.New("no") }
	UserBinDirs = func() []string { return []string{filepath.Join(dir, "missing"), dir} }

	r := &Resolver{Cfg: config.Default()}
	if got := r.Path("mpremote"); got != tool {
		t.Fatalf("user dir fallback: %q", got)
	}
	if got := r.Path("nothere"); got != "" {
		t.Fatalf("got %q", got)
	}
	r.Cfg.Tools["mpremote"] = "/custom/mpremote"
	if got := r.Path("mpremote"); got != "/custom/mpremote" {
		t.Fatalf("config override: %q", got)
	}
	execx.LookPath = func(string) (string, error) { return "/usr/bin/mpremote", nil }
	delete(r.Cfg.Tools, "mpremote")
	if got := r.Path("mpremote"); got != "/usr/bin/mpremote" {
		t.Fatalf("PATH should win over user dirs: %q", got)
	}
}
