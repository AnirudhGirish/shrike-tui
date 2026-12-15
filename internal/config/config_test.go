package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingGivesDefaults(t *testing.T) {
	c, err := LoadFile(filepath.Join(t.TempDir(), "nope.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Board.Default != "shrike-lite" || c.Board.Baud != 115200 || c.Schematic.Theme != "dark" {
		t.Fatalf("bad defaults %+v", c)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "config.toml")
	c := Default()
	c.GoConfigure.Root = "/x/external"
	c.Tools["iverilog"] = "/usr/local/bin/iverilog"
	c.Board.OTAURL = "http://192.168.4.1/upload"
	if err := c.SaveFile(p); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.GoConfigure.Root != "/x/external" || got.Tool("iverilog") != "/usr/local/bin/iverilog" || got.Board.OTAURL != c.Board.OTAURL {
		t.Fatalf("round trip mismatch %+v", got)
	}
}

func TestLoadBadTOML(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.toml")
	os.WriteFile(p, []byte("[[[ nope"), 0o644)
	if _, err := LoadFile(p); err == nil {
		t.Fatal("expected error")
	}
}

func touch(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestProbeRootLinuxLayoutPrefersHighestVersion(t *testing.T) {
	root := t.TempDir()
	ext := filepath.Join(root, "bin", "external")
	touch(t, filepath.Join(ext, "yosys", "v41", exe("yosys")))
	touch(t, filepath.Join(ext, "yosys", "v59", exe("yosys")))
	touch(t, filepath.Join(ext, "verilator", "bin", exe("verilator_bin")))
	touch(t, filepath.Join(ext, "eda-placer", "v23", exe("eda-placer")))
	touch(t, filepath.Join(ext, "eda-placer", "v9", exe("eda-placer")))
	p := ProbeRoot(root)
	if !p.Complete() {
		t.Fatalf("incomplete %+v", p)
	}
	if filepath.Base(filepath.Dir(p.Yosys)) != "v59" || filepath.Base(filepath.Dir(p.EDAPlacer)) != "v23" {
		t.Fatalf("wrong version picked %+v", p)
	}
}

func TestProbeRootIgnoresStrayYosys(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, "share", exe("yosys"))) // not under a yosys/ dir
	if p := ProbeRoot(root); p.Yosys != "" {
		t.Fatalf("picked stray yosys %q", p.Yosys)
	}
}

func TestResolveConfigWins(t *testing.T) {
	d := t.TempDir()
	y, v, e := filepath.Join(d, "y"), filepath.Join(d, "v"), filepath.Join(d, "e")
	touch(t, y)
	touch(t, v)
	touch(t, e)
	r := ResolveGoConfigure(GoConfigure{Yosys: y, Verilator: v, EDAPlacer: e}, nil)
	if r.Source != "config" || r.Yosys != y {
		t.Fatalf("%+v", r)
	}
}

func TestResolveMissing(t *testing.T) {
	r := ResolveGoConfigure(GoConfigure{}, []string{filepath.Join(t.TempDir(), "none")})
	if r.Complete() || r.Source != "" {
		t.Fatalf("%+v", r)
	}
}

func TestResolveRootOverride(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, "yosys", "v59", exe("yosys")))
	touch(t, filepath.Join(root, "verilator", "bin", exe("verilator_bin")))
	touch(t, filepath.Join(root, "eda-placer", "v23", exe("eda-placer")))
	r := ResolveGoConfigure(GoConfigure{Root: root}, nil)
	if !r.Complete() {
		t.Fatalf("%+v", r)
	}
}
