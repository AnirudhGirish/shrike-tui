// Package workflow assembles inputs for the internal engines from a project
// and tool resolver. It is shared by the CLI and the TUI so both run exactly
// the same pipelines.
package workflow

import (
	"os"
	"path/filepath"

	"github.com/vicharak-in/shrike-tui/internal/boards"
	"github.com/vicharak-in/shrike-tui/internal/project"
	"github.com/vicharak-in/shrike-tui/internal/safety"
	"github.com/vicharak-in/shrike-tui/internal/schematic"
	"github.com/vicharak-in/shrike-tui/internal/sim"
	"github.com/vicharak-in/shrike-tui/internal/toolchain"
	"github.com/vicharak-in/shrike-tui/internal/tools"
)

// SimOptions builds simulation options for a project.
func SimOptions(p *project.Project, r *tools.Resolver, tb, top string) (sim.Options, error) {
	srcs, err := p.SourceFiles()
	if err != nil {
		return sim.Options{}, err
	}
	var tbs []string
	if tb != "" {
		if !filepath.IsAbs(tb) {
			tb = filepath.Join(p.Dir, tb)
		}
		tbs = []string{tb}
	} else if _, err := os.Stat(p.Testbench()); err == nil {
		tbs = []string{p.Testbench()}
	} else {
		tbs, _ = p.TestbenchFiles()
	}
	if top == "" {
		top = p.TestbenchTop()
		if tb != "" {
			if data, err := os.ReadFile(tb); err == nil {
				if ms := project.ParseModules(string(data)); len(ms) > 0 {
					top = ms[0].Name
				}
			}
		}
	}
	return sim.Options{
		Iverilog: r.Path("iverilog"), VVP: r.Path("vvp"),
		Sources: srcs, Testbench: tbs, Top: top, WorkDir: p.SimDir(),
		Includes: []string{p.SrcDir()},
	}, nil
}

// SchematicTools resolves schematic binaries (system yosys preferred: the
// RTL view only needs generic passes).
func SchematicTools(r *tools.Resolver) schematic.Tools {
	y := r.Path("yosys")
	if y == "" {
		y = r.Yosys()
	}
	return schematic.Tools{Yosys: y, Netlistsvg: r.Path("netlistsvg"), Resvg: r.Path("resvg"), RsvgConvert: r.Path("rsvg-convert")}
}

// SchematicDir is the schematic cache directory of a project.
func SchematicDir(p *project.Project) string { return filepath.Join(p.BuildDir(), "schematic") }

// BuildInputs converts a project into toolchain inputs.
func BuildInputs(p *project.Project, r *tools.Resolver) (toolchain.Project, toolchain.Tools, error) {
	srcs, err := p.SourceFiles()
	if err != nil {
		return toolchain.Project{}, toolchain.Tools{}, err
	}
	return toolchain.Project{SrcDir: p.SrcDir(), BuildDir: p.BuildDir(), PCF: p.PCF(), Top: p.Manifest.Top, Sources: srcs},
		toolchain.Tools{Verilator: r.Verilator(), Yosys: r.Yosys(), EDAPlacer: r.Path("eda-placer")}, nil
}

// BitstreamPath is where the build writes the SRAM bitstream.
func BitstreamPath(p *project.Project) string {
	return filepath.Join(toolchain.PathsFor(toolchain.Project{BuildDir: p.BuildDir()}).BitstreamDir, safety.SRAMBitstream)
}

// BoardTools resolves mpremote / esptool.
func BoardTools(r *tools.Resolver) boards.Tools {
	e := r.Path("esptool")
	if e == "" {
		e = r.Path("esptool.py")
	}
	return boards.Tools{MPRemote: r.Path("mpremote"), Esptool: e}
}

// LastUtilization reads utilization from a previous build, if any.
func LastUtilization(p *project.Project) toolchain.Utilization {
	var u toolchain.Utilization
	if f, err := os.Open(filepath.Join(p.BuildDir(), "post_synth_report.txt")); err == nil {
		u = toolchain.ParseYosysStat(f)
		f.Close()
	}
	for _, rep := range []string{"resource-utilization-report.log", "FPGA_resource-utilization-report.log"} {
		if f, err := os.Open(filepath.Join(p.BuildDir(), rep)); err == nil {
			u = toolchain.Merge(toolchain.ParsePnRReport(f), u)
			f.Close()
			break
		}
	}
	return u
}
