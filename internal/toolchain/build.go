// Package toolchain runs the SLG47910V build flow:
//
//	verilator lint → yosys synth_xilinx → eda-placer (Go Configure) → SRAM .bin
//
// Command lines mirror trholding/shrike-gen's Makefile and helper scripts
// (MIT, see THIRD_PARTY_NOTICES.md). Only the volatile SRAM MCU bitstream is
// ever produced.
package toolchain

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/vicharak-in/shrike-tui/internal/execx"
	"github.com/vicharak-in/shrike-tui/internal/pcf"
	"github.com/vicharak-in/shrike-tui/internal/safety"
)

// Tools are the binaries used by the build.
type Tools struct {
	Verilator string // optional (lint skipped if empty)
	Yosys     string
	EDAPlacer string
}

// Project is the subset of a project the build needs.
type Project struct {
	SrcDir   string
	BuildDir string
	PCF      string
	Top      string
	Sources  []string // absolute paths of .v files in SrcDir
}

// Options tune a build.
type Options struct {
	SkipLint bool
	MaxCPU   int
}

// Stage names.
const (
	StageLint   = "lint"
	StageIOSpec = "io-spec"
	StageSynth  = "synth"
	StagePnR    = "pnr"
	StagePack   = "bitstream"
)

// Event is a progress notification.
type Event struct {
	Stage string
	Done  bool
	Err   error
}

// Result of a build.
type Result struct {
	Bitstream   string
	Utilization Utilization
	Warnings    []string
}

// FloorplanSpec is the fixed SLG47910V device descriptor written to
// floorplanspec.fp (shrike-gen: b'1K\n\nM\n').
const FloorplanSpec = "1K\n\nM\n"

// Builder runs builds.
type Builder struct {
	Runner  execx.Runner
	Tools   Tools
	OnStage func(Event)
}

// Paths used by the build.
type Paths struct {
	SynthScript, EDIF, PostSynthV, SynthReport string
	IOSpec, Floorplan, RunDir, OutDir          string
	AXILog, BitstreamDir                       string
}

// PathsFor returns build paths for a project.
func PathsFor(p Project) Paths {
	b := p.BuildDir
	run := filepath.Join(b, "pnr_run")
	return Paths{
		SynthScript:  filepath.Join(b, "synth_script.ys"),
		EDIF:         filepath.Join(b, "netlist.edif"),
		PostSynthV:   filepath.Join(b, "post_synth_results.v"),
		SynthReport:  filepath.Join(b, "post_synth_report.txt"),
		IOSpec:       filepath.Join(b, "io_spec_in.txt"),
		Floorplan:    filepath.Join(b, "floorplanspec.fp"),
		RunDir:       run,
		OutDir:       filepath.Join(run, "out"),
		AXILog:       filepath.Join(b, "FPGA_bitstream_AXI.log"),
		BitstreamDir: filepath.Join(b, "bitstream"),
	}
}

// SynthScript renders synth_script.ys (paths relative to the build dir, as
// in shrike-gen: read_verilog -sv "../src/<file>.v").
func SynthScript(p Project) string {
	var files []string
	for _, s := range p.Sources {
		rel, err := filepath.Rel(p.BuildDir, s)
		if err != nil {
			rel = s
		}
		files = append(files, `"`+filepath.ToSlash(rel)+`"`)
	}
	top := ""
	if p.Top != "" {
		top = " -top " + p.Top
	}
	return strings.Join([]string{
		"read_verilog -sv " + strings.Join(files, " "),
		"hierarchy -check",
		"flatten -noscopeinfo",
		"synth_xilinx -nobram -noiopad -nodsp -abc9" + top,
		"clean",
		"autoname",
		`write_verilog "post_synth_results.v"`,
		`write_edif "netlist.edif"`,
		"tee -q -o post_synth_report.txt stat",
	}, "\n") + "\n"
}

// LintCmd is the verilator lint invocation (run from the src dir).
// -Wno-fatal keeps warnings non-fatal so they can be highlighted instead.
func LintCmd(t Tools, p Project) execx.Cmd {
	args := []string{"+1364-2005ext+.v", "-I" + p.SrcDir, "--lint-only", "-Wno-WIDTHEXPAND", "-Wno-WIDTHTRUNC", "-Wno-fatal", "--timing"}
	if p.Top != "" {
		args = append(args, "--top-module", p.Top)
	}
	for _, s := range p.Sources {
		args = append(args, filepath.Base(s))
	}
	return execx.Cmd{Name: t.Verilator, Args: args, Dir: p.SrcDir, Env: verilatorEnv(t.Verilator)}
}

// verilatorEnv sets VERILATOR_ROOT for a bundled verilator_bin (Go
// Configure ships .../external/verilator/{bin,include}; verilator_bin refuses
// to run without VERILATOR_ROOT, which the GUI normally sets).
func verilatorEnv(bin string) []string {
	if bin == "" || os.Getenv("VERILATOR_ROOT") != "" || !strings.HasPrefix(filepath.Base(bin), "verilator_bin") {
		return nil
	}
	root := filepath.Dir(filepath.Dir(bin))
	if _, err := os.Stat(filepath.Join(root, "include")); err != nil {
		return nil
	}
	return []string{"VERILATOR_ROOT=" + root}
}

// SynthCmd is the yosys invocation.
func SynthCmd(t Tools, p Project) execx.Cmd {
	return execx.Cmd{Name: t.Yosys, Args: []string{"-e", `(.*)is implicitly declared\.`, "-Q", "-s", "synth_script.ys"}, Dir: p.BuildDir}
}

// PnRCmd is the eda-placer invocation, plus its decoded argument list.
func PnRCmd(t Tools, p Project, maxCPU int) (execx.Cmd, []string, error) {
	ps := PathsFor(p)
	args := PnRArgs(ps.EDIF, filepath.Join(ps.RunDir, "floorplanspec.fp"), filepath.Join(ps.RunDir, "io_spec_in.txt"), maxCPU)
	blob, err := EncodeFPGAData(args)
	if err != nil {
		return execx.Cmd{}, nil, err
	}
	env := []string{"EFLX_COMPILER_INSTALL=" + filepath.Dir(t.EDAPlacer)}
	return execx.Cmd{Name: t.EDAPlacer, Args: []string{"FPGA_DATA", blob, "0"}, Dir: ps.OutDir, Env: env}, args, nil
}

// Plan returns a human-readable list of the commands a build will run.
func Plan(t Tools, p Project, o Options) []string {
	ps := PathsFor(p)
	var out []string
	if !o.SkipLint && t.Verilator != "" {
		out = append(out, LintCmd(t, p).String())
	}
	out = append(out, "# write "+ps.IOSpec+" from "+p.PCF, "# write "+ps.SynthScript+":")
	for _, l := range strings.Split(strings.TrimSpace(SynthScript(p)), "\n") {
		out = append(out, "#   "+l)
	}
	out = append(out, SynthCmd(t, p).String())
	if c, args, err := PnRCmd(t, p, maxCPU(o)); err == nil {
		out = append(out, fmt.Sprintf("(cd %s && %s FPGA_DATA '<blob>' 0)", c.Dir, c.Name), "#   FPGA_DATA = "+strings.Join(args, " "))
	}
	out = append(out, "# collect EFLX_* outputs → FPGA_*; pack "+ps.AXILog+" → "+filepath.Join(ps.BitstreamDir, safety.SRAMBitstream))
	return out
}

func maxCPU(o Options) int {
	if o.MaxCPU > 0 {
		return o.MaxCPU
	}
	return runtime.NumCPU()
}

// ErrNoEDAPlacer is returned when synthesis succeeded but PnR is impossible.
var ErrNoEDAPlacer = errors.New("eda-placer not found: install Renesas Go Configure Software Hub to place & route (synthesis report is still available)")

func (b *Builder) stage(name string, done bool, err error) {
	if b.OnStage != nil {
		b.OnStage(Event{Stage: name, Done: done, Err: err})
	}
}

func (b *Builder) run(ctx context.Context, c execx.Cmd, screen []string, sink execx.Sink) error {
	if screen == nil {
		screen = c.Args
	}
	if err := safety.CheckArgs(c.Name, screen); err != nil {
		return err
	}
	if sink != nil {
		sink(execx.Line{Stream: execx.Info, Text: "$ " + c.String()})
	}
	err := b.Runner.Run(ctx, c, sink)
	if err != nil && strings.Contains(err.Error(), "bad CPU type") {
		return fmt.Errorf("%w\n  %s is an Intel (x86_64) binary; on Apple Silicon install Rosetta 2:\n  softwareupdate --install-rosetta --agree-to-license", err, filepath.Base(c.Name))
	}
	return err
}

// Build runs the full flow.
func (b *Builder) Build(ctx context.Context, p Project, o Options, sink execx.Sink) (*Result, error) {
	res := &Result{}
	ps := PathsFor(p)
	if len(p.Sources) == 0 {
		return res, errors.New("no Verilog sources in " + p.SrcDir)
	}
	if b.Tools.Yosys == "" {
		return res, errors.New("yosys not found (install Go Configure Software Hub, or yosys for synthesis only)")
	}
	if err := os.MkdirAll(p.BuildDir, 0o755); err != nil {
		return res, err
	}
	warn := func(s string) {
		res.Warnings = append(res.Warnings, s)
		if sink != nil {
			sink(execx.Line{Stream: execx.Stderr, Text: "warning: " + s})
		}
	}

	// 1. lint
	if !o.SkipLint && b.Tools.Verilator != "" {
		b.stage(StageLint, false, nil)
		err := b.run(ctx, LintCmd(b.Tools, p), nil, sink)
		b.stage(StageLint, true, err)
		if err != nil {
			return res, fmt.Errorf("lint: %w", err)
		}
	}

	// 2. io spec from io_map.pcf
	b.stage(StageIOSpec, false, nil)
	f, err := os.Open(p.PCF)
	if err != nil {
		b.stage(StageIOSpec, true, err)
		return res, fmt.Errorf("pin constraints: %w", err)
	}
	cs, warns, err := pcf.Parse(f)
	f.Close()
	for _, w := range warns {
		warn("io_map.pcf " + w.String())
	}
	var iomap *pcf.Map
	if err == nil {
		iomap, err = pcf.Resolve(cs)
	}
	if err == nil {
		err = os.WriteFile(ps.IOSpec, []byte(iomap.IOSpec()), 0o644)
	}
	if err == nil {
		err = os.WriteFile(ps.Floorplan, []byte(FloorplanSpec), 0o644)
	}
	b.stage(StageIOSpec, true, err)
	if err != nil {
		return res, fmt.Errorf("io_map.pcf: %w", err)
	}

	// 3. synthesis
	b.stage(StageSynth, false, nil)
	err = os.WriteFile(ps.SynthScript, []byte(SynthScript(p)), 0o644)
	if err == nil {
		err = b.run(ctx, SynthCmd(b.Tools, p), nil, sink)
	}
	b.stage(StageSynth, true, err)
	if err != nil {
		return res, fmt.Errorf("synthesis: %w", err)
	}
	if rf, err := os.Open(ps.SynthReport); err == nil {
		res.Utilization = ParseYosysStat(rf)
		rf.Close()
	}

	// 4. place & route
	if b.Tools.EDAPlacer == "" {
		return res, ErrNoEDAPlacer
	}
	b.stage(StagePnR, false, nil)
	err = b.pnr(ctx, p, o, sink, res)
	b.stage(StagePnR, true, err)
	if err != nil {
		return res, fmt.Errorf("place & route: %w", err)
	}

	// 5. SRAM bitstream
	b.stage(StagePack, false, nil)
	out, w, err := WriteMCU(ps.AXILog, ps.BitstreamDir)
	if w != "" {
		warn(w)
	}
	b.stage(StagePack, true, err)
	if err != nil {
		return res, fmt.Errorf("bitstream: %w", err)
	}
	res.Bitstream = out
	if sink != nil {
		sink(execx.Line{Stream: execx.Info, Text: "SRAM bitstream: " + out})
	}
	return res, nil
}

func (b *Builder) pnr(ctx context.Context, p Project, o Options, sink execx.Sink, res *Result) error {
	ps := PathsFor(p)
	if err := os.RemoveAll(ps.RunDir); err != nil {
		return err
	}
	if err := os.MkdirAll(ps.OutDir, 0o755); err != nil {
		return err
	}
	for _, f := range []string{ps.IOSpec, ps.Floorplan} {
		if err := copyFile(f, filepath.Join(ps.RunDir, filepath.Base(f))); err != nil {
			return err
		}
	}
	cmd, args, err := PnRCmd(b.Tools, p, maxCPU(o))
	if err != nil {
		return err
	}
	logf, err := os.Create(filepath.Join(p.BuildDir, "PNR_STDOUT.log"))
	if err != nil {
		return err
	}
	defer logf.Close()
	tee := func(l execx.Line) {
		fmt.Fprintln(logf, l.Text)
		if sink != nil {
			sink(l)
		}
	}
	if sink != nil {
		sink(execx.Line{Stream: execx.Info, Text: "# FPGA_DATA = " + strings.Join(args, " ")})
	}
	if err := b.run(ctx, cmd, args, tee); err != nil {
		return err
	}
	if err := collect(ps.OutDir, p.BuildDir); err != nil {
		return err
	}
	if _, err := os.Stat(ps.AXILog); err != nil {
		return fmt.Errorf("eda-placer did not produce %s", filepath.Base(ps.AXILog))
	}
	for _, rep := range []string{"resource-utilization-report.log", "FPGA_resource-utilization-report.log"} {
		if rf, err := os.Open(filepath.Join(p.BuildDir, rep)); err == nil {
			res.Utilization = Merge(ParsePnRReport(rf), res.Utilization)
			rf.Close()
			break
		}
	}
	return nil
}

// collect copies eda-placer outputs into the build dir, renaming EFLX_* to
// FPGA_* (shrike-gen `collect`), and keeping *.log / *.sdc reports.
//
// TODO(verify-against-local-goconfigure): confirm the exact output file set.
func collect(outDir, buildDir string) error {
	return filepath.Walk(outDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		name := info.Name()
		switch {
		case strings.HasPrefix(name, "EFLX_"):
			name = "FPGA_" + strings.TrimPrefix(name, "EFLX_")
		case strings.HasSuffix(name, ".log"), strings.HasSuffix(name, ".sdc"), strings.HasSuffix(name, ".rpt"):
		default:
			return nil
		}
		return copyFile(path, filepath.Join(buildDir, name))
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
