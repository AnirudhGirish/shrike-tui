package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/AnirudhGirish/shrike-tui/internal/execx"
	"github.com/AnirudhGirish/shrike-tui/internal/schematic"
	"github.com/AnirudhGirish/shrike-tui/internal/sim"
	"github.com/AnirudhGirish/shrike-tui/internal/tools"
	"github.com/AnirudhGirish/shrike-tui/internal/workflow"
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

func (a *app) simCmd() *cobra.Command {
	var tb, top string
	var cols int
	var noWave bool
	var signals string
	cmd := &cobra.Command{
		Use:   "sim",
		Short: "Compile and run the testbench with iverilog + vvp; print waveforms",
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := a.loadProject()
			if err != nil {
				return err
			}
			opts, err := workflow.SimOptions(p, tools.New(a.cfg), tb, top)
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
				sel, err := selectSignals(d, signals)
				if err != nil {
					return err
				}
				fmt.Fprintf(a.out, "\nwaveforms (%s, 0 – %s):\n", filepath.Base(res.VCD), d.FormatTime(d.EndTime, d.EndTime))
				for _, l := range sim.Render(d, sim.RenderOptions{View: sim.FitView(d, cols), Signals: sel, Cursor: -1}) {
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
	cmd.Flags().StringVar(&signals, "signals", "", "only show these signals (comma-separated, e.g. a,b,sum)")
	return cmd
}

// selectSignals resolves a comma-separated signal list ("" = all).
func selectSignals(d *sim.VCD, list string) ([]*sim.Signal, error) {
	var sel []*sim.Signal
	if list == "" {
		return nil, nil
	}
	for _, n := range strings.Split(list, ",") {
		s := d.Find(strings.TrimSpace(n))
		if s == nil {
			return nil, fmt.Errorf("signal %q not found", strings.TrimSpace(n))
		}
		sel = append(sel, s)
	}
	return sel, nil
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
			sel, err := selectSignals(d, signals)
			if err != nil {
				return err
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
	var open, text, diagram bool
	var cols, rows int
	cmd := &cobra.Command{
		Use:     "schematic",
		Aliases: []string{"sch"},
		Short:   "Show a module's circuit: as text, or as a gate drawing",
		Long: `Shows a module's circuit, built from yosys's netlist.

In terminals that can display images (Kitty, Ghostty, iTerm2, WezTerm,
sixel terminals) it shows the gate schematic as a picture. Elsewhere, such
as macOS Terminal, it draws the circuit with box-drawing characters:
labelled boxes for gates, registers and submodules, joined by wires.

  --text          list registers, logic and outputs as expressions instead
  --diagram       force the box-and-wire drawing
  -o, --open      open the full-resolution SVG in your image viewer
  --protocol P    force a picture protocol (kitty, iterm2, sixel, chafa, blocks)`,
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
			art, err := schematic.Generate(cmd.Context(), execx.OS{}, workflow.SchematicTools(r), schematic.Request{
				Sources: srcs, Module: module, Mode: m, Theme: schematic.Theme(theme), Zoom: zoom,
				OutDir: workflow.SchematicDir(p),
			}, a.printer())
			if err != nil {
				return err
			}
			fmt.Fprintf(a.errOut, "svg: %s\n", art.StyledSVG)
			if open {
				return execx.OS{}.Run(cmd.Context(), schematic.OpenCmd(art.StyledSVG), nil)
			}
			pr, err := schematic.ParseProtocol(firstNonEmpty(proto, a.cfg.Schematic.Protocol))
			if err != nil {
				return err
			}
			chafa := r.Path("chafa")
			auto := pr == ""
			if auto {
				pr = schematic.Detect(os.Getenv, chafa != "")
			}
			if text {
				txt, err := schematic.Describe(art.JSON, module)
				if err != nil {
					return err
				}
				fmt.Fprintln(a.out, txt)
				return nil
			}
			if diagram || (auto && !pr.Inline()) || art.PNG == "" {
				dg, err := schematic.Diagram(art.JSON, module)
				if err != nil {
					// Too large to draw: fall back to the text form.
					fmt.Fprintln(a.errOut, err)
					if dg, err = schematic.Describe(art.JSON, module); err != nil {
						return err
					}
				}
				fmt.Fprintln(a.out, dg)
				return nil
			}
			fmt.Fprintf(a.errOut, "png: %s\n", art.PNG)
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
	cmd.Flags().BoolVarP(&text, "text", "t", false, "describe the circuit as expressions instead of drawing it")
	cmd.Flags().BoolVar(&diagram, "diagram", false, "draw boxes and wires with characters (default where images are unsupported)")
	cmd.Flags().IntVar(&cols, "cols", 100, "image width in terminal cells")
	cmd.Flags().IntVar(&rows, "rows", 30, "image height in terminal cells")
	return cmd
}
