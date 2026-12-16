// Package sim compiles and runs Verilog testbenches with Icarus Verilog
// (iverilog + vvp), and parses/renders the resulting VCD waveforms in pure Go.
package sim

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/AnirudhGirish/shrike-tui/internal/execx"
)

// Options configures a simulation run.
type Options struct {
	Iverilog  string   // path to iverilog
	VVP       string   // path to vvp
	Sources   []string // design sources
	Testbench []string // testbench sources
	Top       string   // testbench top module (iverilog -s); empty = auto
	WorkDir   string   // output directory (sim_build)
	Includes  []string // -I directories
}

// Result of a simulation.
type Result struct {
	Output []string // $display output from vvp
	VCD    string   // path to the newest .vcd produced (may be empty)
	Passed bool     // no line contained FAIL/ERROR/ASSERT
}

// ErrMissingTool indicates iverilog/vvp are not installed.
var ErrMissingTool = errors.New("iverilog/vvp not found — install Icarus Verilog (`shrike doctor`)")

// Plan returns the commands Run would execute.
func Plan(o Options) []execx.Cmd {
	out := filepath.Join(o.WorkDir, "tb.vvp")
	args := []string{"-g2012", "-Wall", "-o", out}
	if o.Top != "" {
		args = append(args, "-s", o.Top)
	}
	for _, inc := range o.Includes {
		args = append(args, "-I", inc)
	}
	args = append(args, o.Sources...)
	args = append(args, o.Testbench...)
	return []execx.Cmd{
		{Name: o.Iverilog, Args: args},
		{Name: o.VVP, Args: []string{"-n", out}, Dir: o.WorkDir},
	}
}

// Run compiles and runs the testbench, streaming output to sink.
func Run(ctx context.Context, r execx.Runner, o Options, sink execx.Sink) (*Result, error) {
	if o.Iverilog == "" || o.VVP == "" {
		return nil, ErrMissingTool
	}
	if len(o.Testbench) == 0 {
		return nil, errors.New("no testbench found (expected tb/*.v)")
	}
	if err := os.MkdirAll(o.WorkDir, 0o755); err != nil {
		return nil, err
	}
	// remove stale dumps so we report the right file
	old, _ := filepath.Glob(filepath.Join(o.WorkDir, "*.vcd"))
	for _, f := range old {
		os.Remove(f)
	}
	emit := func(s execx.Stream, t string) {
		if sink != nil {
			sink(execx.Line{Stream: s, Text: t})
		}
	}
	plan := Plan(o)
	emit(execx.Info, "$ "+plan[0].Display())
	if err := r.Run(ctx, plan[0], sink); err != nil {
		return nil, fmt.Errorf("iverilog: %w", err)
	}
	res := &Result{Passed: true}
	emit(execx.Info, "$ "+plan[1].Display())
	err := r.Run(ctx, plan[1], func(l execx.Line) {
		res.Output = append(res.Output, l.Text)
		u := strings.ToUpper(l.Text)
		if strings.Contains(u, "FAIL") || strings.Contains(u, "ERROR") || strings.Contains(u, "ASSERT") {
			res.Passed = false
		}
		if sink != nil {
			sink(l)
		}
	})
	if err != nil {
		return res, fmt.Errorf("vvp: %w", err)
	}
	res.VCD = newestVCD(o.WorkDir)
	return res, nil
}

func newestVCD(dir string) string {
	files, _ := filepath.Glob(filepath.Join(dir, "*.vcd"))
	sort.Slice(files, func(i, j int) bool {
		a, _ := os.Stat(files[i])
		b, _ := os.Stat(files[j])
		return a.ModTime().After(b.ModTime())
	})
	if len(files) == 0 {
		return ""
	}
	return files[0]
}

// LoadVCD parses a VCD file from disk.
func LoadVCD(path string) (*VCD, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseVCD(f)
}

// ExternalViewer returns a command to open a VCD in an external waveform
// viewer. pref is "auto" (Surfer, then GTKWave), a tool name, or a command
// path. ok is false when nothing usable is installed.
func ExternalViewer(lookPath func(string) (string, error), vcd, pref string) (execx.Cmd, bool) {
	names := []string{"surfer", "gtkwave"}
	if pref != "" && pref != "auto" {
		names = []string{pref}
	}
	for _, n := range names {
		if p, err := lookPath(n); err == nil {
			return execx.Cmd{Name: p, Args: []string{vcd}}, true
		}
	}
	return execx.Cmd{}, false
}
