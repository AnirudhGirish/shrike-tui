package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/vicharak-in/shrike-tui/internal/execx"
	"github.com/vicharak-in/shrike-tui/internal/project"
	"github.com/vicharak-in/shrike-tui/internal/schematic"
	"github.com/vicharak-in/shrike-tui/internal/sim"
	"github.com/vicharak-in/shrike-tui/internal/tools"
)

func (a *app) printer() execx.Sink {
	return func(l execx.Line) {
		switch l.Stream {
		case execx.Info:
			fmt.Fprintln(a.errOut, l.Text)
		case execx.Stderr:
			fmt.Fprintln(a.errOut, l.Text)
		default:
			fmt.Fprintln(a.out, l.Text)
		}
	}
}

// SimOptions builds sim options for a project (shared with the TUI).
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
			// derive from the testbench file's first module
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

func (a *app) simCmd() *cobra.Command {
	var tb, top string
	var cols int
	var noWave bool
	cmd := &cobra.Command{
		Use:   "sim",
		Short: "Compile and run the testbench with iverilog + vvp; print waveforms",
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := a.loadProject()
			if err != nil {
				return err
			}
			opts, err := SimOptions(p, tools.New(a.cfg), tb, top)
			if err != nil {
				return err
			}
			res, err := sim.Run(cmd.Context(), execx.OS{}, opts, a.printer())
			if err != nil {
				return err
			}
			if res.VCD != "" && !noWave {
				d, err := sim.LoadVCD(res.VCD)
				if err != nil {
					return fmt.Errorf("parse %s: %w", res.VCD, err)
				}
				fmt.Fprintf(a.out, "\nwaveforms (%s, %s, end %d):\n", filepath.Base(res.VCD), d.Timescale, d.EndTime)
				for _, l := range sim.Render(d, sim.RenderOptions{View: sim.FitView(d, cols), Cursor: -1}) {
					fmt.Fprintln(a.out, l)
				}
			}
			if !res.Passed {
				return errors.New("simulation reported FAIL/ERROR")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&tb, "tb", "", "testbench file (default from shrike.toml)")
	cmd.Flags().StringVar(&top, "top", "", "testbench top module")
	cmd.Flags().IntVar(&cols, "cols", 80, "waveform width in columns")
	cmd.Flags().BoolVar(&noWave, "no-wave", false, "do not print waveforms")
	return cmd
}

func (a *app) waveCmd() *cobra.Command {
	var cols int
	var signals string
	cmd := &cobra.Command{
		Use:   "wave <file.vcd>",
		Short: "Render a VCD file as Unicode waveforms",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			d, err := sim.LoadVCD(args[0])
			if err != nil {
				return err
			}
			var sel []*sim.Signal
			if signals != "" {
				for _, n := range strings.Split(signals, ",") {
					s := d.Find(strings.TrimSpace(n))
					if s == nil {
						return fmt.Errorf("signal %q not found", n)
					}
					sel = append(sel, s)
				}
			}
			for _, l := range sim.Render(d, sim.RenderOptions{View: sim.FitView(d, cols), Signals: sel, Cursor: -1}) {
				fmt.Fprintln(a.out, l)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&cols, "cols", 80, "waveform width in columns")
	cmd.Flags().StringVar(&signals, "signals", "", "comma-separated signal names")
	return cmd
}

// SchematicTools resolves schematic binaries (shared with the TUI).
func SchematicTools(r *tools.Resolver) schematic.Tools {
	return schematic.Tools{Yosys: firstNonEmpty(r.Path("yosys"), r.Yosys()), Netlistsvg: r.Path("netlistsvg"), Resvg: r.Path("resvg"), RsvgConvert: r.Path("rsvg-convert")}
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

func (a *app) schematicCmd() *cobra.Command {
	var module, mode, theme, proto string
	var zoom float64
	var open bool
	var cols, rows int
	cmd := &cobra.Command{
		Use:     "schematic",
		Aliases: []string{"sch"},
		Short:   "Render a module as an IEEE gate schematic in the terminal",
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := a.loadProject()
			if err != nil {
				return err
			}
			m, err := schematic.ParseMode(mode)
			if err != nil {
				return err
			}
			if module == "" {
				module = p.Manifest.Top
			}
			if theme == "" {
				theme = a.cfg.Schematic.Theme
			}
			if zoom == 0 {
				zoom = a.cfg.Schematic.Zoom
			}
			srcs, err := p.SourceFiles()
			if err != nil {
				return err
			}
			r := tools.New(a.cfg)
			art, err := schematic.Generate(cmd.Context(), execx.OS{}, SchematicTools(r), schematic.Request{
				Sources: srcs, Module: module, Mode: m, Theme: schematic.Theme(theme), Zoom: zoom,
				OutDir: filepath.Join(p.BuildDir(), "schematic"),
			}, a.printer())
			if err != nil {
				return err
			}
			fmt.Fprintf(a.errOut, "svg: %s\n", art.StyledSVG)
			if open {
				return execx.OS{}.Run(cmd.Context(), schematic.OpenCmd(art.StyledSVG), nil)
			}
			if art.PNG == "" {
				return nil
			}
			fmt.Fprintf(a.errOut, "png: %s\n", art.PNG)
			pr, err := schematic.ParseProtocol(firstNonEmpty(proto, a.cfg.Schematic.Protocol))
			if err != nil {
				return err
			}
			chafa := r.Path("chafa")
			if pr == "" {
				pr = schematic.Detect(os.Getenv, chafa != "")
			}
			out, err := schematic.Renderer{Protocol: pr, Chafa: chafa, Runner: execx.OS{}}.Render(cmd.Context(), art.PNG, cols, rows)
			if err != nil {
				return err
			}
			fmt.Fprintln(a.out, out)
			return nil
		},
	}
	cmd.Flags().StringVarP(&module, "module", "m", "", "module to draw (default: project top)")
	cmd.Flags().StringVar(&mode, "mode", "rtl", "rtl | synth")
	cmd.Flags().StringVar(&theme, "theme", "", "dark | light")
	cmd.Flags().Float64Var(&zoom, "zoom", 0, "rasterization zoom")
	cmd.Flags().StringVar(&proto, "protocol", "", "auto | kitty | iterm2 | sixel | chafa | blocks | none")
	cmd.Flags().BoolVarP(&open, "open", "o", false, "open the SVG in the OS viewer instead")
	cmd.Flags().IntVar(&cols, "cols", 100, "image width in terminal cells")
	cmd.Flags().IntVar(&rows, "rows", 30, "image height in terminal cells")
	return cmd
}
