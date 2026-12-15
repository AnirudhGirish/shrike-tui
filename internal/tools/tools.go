// Package tools resolves external program locations: config overrides
// first, then Go Configure's bundled binaries, then $PATH.
package tools

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"

	"github.com/AnirudhGirish/shrike-tui/internal/config"
	"github.com/AnirudhGirish/shrike-tui/internal/execx"
)

// Resolver finds tools.
type Resolver struct {
	Cfg config.Config
	GC  config.GoConfigurePaths
}

// New builds a resolver, running Go Configure discovery.
func New(cfg config.Config) *Resolver {
	return &Resolver{Cfg: cfg, GC: config.ResolveGoConfigure(cfg.GoConfigure, config.GoConfigureRoots(runtime.GOOS))}
}

// Path returns the absolute path of a tool or "" when unavailable.
// "gc-yosys", "gc-verilator", "eda-placer" refer to Go Configure's binaries.
func (r *Resolver) Path(name string) string {
	if p := r.Cfg.Tool(name); p != "" {
		return p
	}
	switch name {
	case "gc-yosys":
		return r.GC.Yosys
	case "gc-verilator":
		return r.GC.Verilator
	case "eda-placer":
		if r.GC.EDAPlacer != "" {
			return r.GC.EDAPlacer
		}
	}
	if p, err := execx.LookPath(name); err == nil {
		return p
	}
	return findInUserDirs(name)
}

// UserBinDirs are per-user install locations that are often missing from
// $PATH: `pip install --user` (macOS: ~/Library/Python/X.Y/bin, Linux:
// ~/.local/bin), pipx, cargo and `go install`. Overridable in tests.
var UserBinDirs = func() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var dirs []string
	if runtime.GOOS == "darwin" {
		py, _ := filepath.Glob(filepath.Join(home, "Library", "Python", "*", "bin"))
		sort.Sort(sort.Reverse(sort.StringSlice(py))) // newest Python first
		dirs = append(dirs, py...)
	}
	if runtime.GOOS == "windows" {
		py, _ := filepath.Glob(filepath.Join(os.Getenv("APPDATA"), "Python", "*", "Scripts"))
		dirs = append(dirs, py...)
	}
	return append(dirs, filepath.Join(home, ".local", "bin"), filepath.Join(home, ".cargo", "bin"), filepath.Join(home, "go", "bin"))
}

func findInUserDirs(name string) string {
	exts := []string{""}
	if runtime.GOOS == "windows" {
		exts = []string{".exe", ".bat", ".cmd", ""}
	}
	for _, d := range UserBinDirs() {
		for _, e := range exts {
			p := filepath.Join(d, name+e)
			if st, err := os.Stat(p); err == nil && !st.IsDir() && (runtime.GOOS == "windows" || st.Mode()&0o111 != 0) {
				return p
			}
		}
	}
	return ""
}

// Yosys prefers Go Configure's bundled yosys (needed for synth_xilinx flow
// compatibility) and falls back to a system yosys.
func (r *Resolver) Yosys() string {
	if p := r.Path("gc-yosys"); p != "" {
		return p
	}
	return r.Path("yosys")
}

// Verilator prefers Go Configure's verilator_bin.
func (r *Resolver) Verilator() string {
	if p := r.Path("gc-verilator"); p != "" {
		return p
	}
	return r.Path("verilator")
}

// Python returns a python3 interpreter.
func (r *Resolver) Python() string {
	for _, n := range []string{"python3", "python"} {
		if p := r.Path(n); p != "" {
			return p
		}
	}
	return ""
}
