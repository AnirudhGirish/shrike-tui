// Package tools resolves external program locations: config overrides
// first, then Go Configure's bundled binaries, then $PATH.
package tools

import (
	"runtime"

	"github.com/vicharak-in/shrike-tui/internal/config"
	"github.com/vicharak-in/shrike-tui/internal/execx"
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
