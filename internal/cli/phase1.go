package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/vicharak-in/shrike-tui/internal/boards"
	"github.com/vicharak-in/shrike-tui/internal/config"
	"github.com/vicharak-in/shrike-tui/internal/doctor"
	"github.com/vicharak-in/shrike-tui/internal/execx"
	"github.com/vicharak-in/shrike-tui/internal/pcf"
	"github.com/vicharak-in/shrike-tui/internal/project"
	"github.com/vicharak-in/shrike-tui/templates"
)

func (a *app) confirm(prompt string) bool {
	fmt.Fprintf(a.out, "%s [y/N] ", prompt)
	sc := bufio.NewScanner(a.in)
	if !sc.Scan() {
		return false
	}
	ans := strings.ToLower(strings.TrimSpace(sc.Text()))
	return ans == "y" || ans == "yes"
}

func (a *app) doctorCmd() *cobra.Command {
	var install, yes bool
	var gcRoot string
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check toolchain dependencies and print install guidance",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if gcRoot != "" {
				found := config.ProbeRoot(gcRoot)
				if found.Yosys == "" && found.EDAPlacer == "" {
					return fmt.Errorf("no Go Configure binaries (yosys/, eda-placer/) found under %s", gcRoot)
				}
				a.cfg.GoConfigure.Root = gcRoot
				if err := a.cfg.Save(); err != nil {
					return err
				}
				p, _ := config.Path()
				fmt.Fprintf(a.out, "saved Go Configure root to %s\n\n", p)
			}
			d := doctor.New(a.cfg)
			rep := d.Run(cmd.Context())
			fmt.Fprint(a.out, doctor.Format(rep))
			if !install {
				if len(doctor.InstallPlan(rep)) > 0 {
					fmt.Fprintln(a.out, "\nRun `shrike doctor --install` to install the missing open-source tools.")
				}
				return nil
			}
			plan := doctor.InstallPlan(rep)
			if len(plan) == 0 {
				fmt.Fprintln(a.out, "\nNothing to install automatically.")
				return nil
			}
			fmt.Fprintln(a.out, "\nThe following commands will be run:")
			for _, c := range plan {
				fmt.Fprintln(a.out, "  "+c)
			}
			if !yes && !a.confirm("Proceed?") {
				fmt.Fprintln(a.out, "aborted")
				return nil
			}
			for _, c := range plan {
				fmt.Fprintln(a.out, "$ "+c)
				err := execx.OS{}.Run(cmd.Context(), doctor.ShellCmd(d.GOOS, c), func(l execx.Line) {
					fmt.Fprintln(a.out, "  "+l.Text)
				})
				if err != nil {
					fmt.Fprintf(a.errOut, "  failed: %v\n", err)
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&install, "install", false, "install missing open-source tools (asks for confirmation)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation with --install")
	cmd.Flags().StringVar(&gcRoot, "goconfigure", "", "set and save the Go Configure install directory")
	return cmd
}

func (a *app) initCmd() *cobra.Command {
	var board, tmpl string
	var force bool
	cmd := &cobra.Command{
		Use:   "init <name>",
		Short: "Scaffold a new Verilog project",
		Args:  cobra.ExactArgs(1),
		Long: "Templates:\n" + func() string {
			var b strings.Builder
			for _, t := range templates.List {
				fmt.Fprintf(&b, "  %-6s %s\n", t.Name, t.Desc)
			}
			return b.String()
		}(),
		RunE: func(cmd *cobra.Command, args []string) error {
			if board == "" {
				board = a.cfg.Board.Default
			}
			parent := "."
			if cmd.Flags().Changed("project") {
				parent = a.dir
			}
			p, err := project.Init(project.InitOptions{Name: args[0], Dir: parent, Board: board, Template: tmpl, Force: force})
			if err != nil {
				return err
			}
			b, _ := p.Board()
			fmt.Fprintf(a.out, "created %s (%s, template %s, top %s)\n", p.Dir, b.Name, tmpl, p.Manifest.Top)
			files, _ := p.Files()
			for _, f := range files {
				fmt.Fprintln(a.out, "  "+f)
			}
			mods, err := p.Modules()
			if err != nil {
				return err
			}
			fmt.Fprintln(a.out, "modules:")
			printModules(a, p, mods)
			fmt.Fprintf(a.out, "\nnext: cd %s && shrike sim\n", args[0])
			return nil
		},
	}
	cmd.Flags().StringVarP(&board, "board", "b", "", "board: "+strings.Join(boards.IDs(), " | "))
	cmd.Flags().StringVarP(&tmpl, "template", "t", "blink", "template: blink | adder")
	cmd.Flags().BoolVar(&force, "force", false, "write into a non-empty directory")
	return cmd
}

func printModules(a *app, p *project.Project, mods []project.Module) {
	for _, m := range mods {
		rel, _ := filepath.Rel(p.Dir, m.File)
		mark := ""
		if m.IsTop || m.Name == p.Manifest.Top {
			mark = "  (top)"
		}
		fmt.Fprintf(a.out, "  %-20s %s:%d%s\n", m.Name, rel, m.Line, mark)
	}
}

func (a *app) loadProject() (*project.Project, error) { return project.Find(a.dir) }

func (a *app) modulesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "modules",
		Short: "List Verilog modules declared in ffpga/src",
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := a.loadProject()
			if err != nil {
				return err
			}
			mods, err := p.Modules()
			if err != nil {
				return err
			}
			if len(mods) == 0 {
				fmt.Fprintln(a.out, "no modules found in", p.SrcDir())
				return nil
			}
			printModules(a, p, mods)
			return nil
		},
	}
}

func (a *app) pinsCmd() *cobra.Command {
	var board string
	cmd := &cobra.Command{
		Use:   "pins",
		Short: "List valid io_map.pcf assignments and reserved bridge pins",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if board == "" {
				if p, err := a.loadProject(); err == nil {
					board = p.Manifest.Board
				} else {
					board = a.cfg.Board.Default
				}
			}
			b, err := boards.Get(board)
			if err != nil {
				return err
			}
			fmt.Fprintf(a.out, "%s — %s, %d-bit MCU↔FPGA SPI bridge. All I/O 3.3 V only.\n\n", b.Name, b.MCU, b.BridgeBits)
			fmt.Fprintln(a.out, "GPIO package pins (use PIN_N / PIN_N_OE / PIN_N_IN):")
			var pins []int
			for p := range pcf.GPIONumber {
				pins = append(pins, p)
			}
			sort.Ints(pins)
			for _, p := range pins {
				note := ""
				if b.IsBridgePin(p) {
					note = "RESERVED: wired to " + b.MCU
				}
				if p == b.LEDPin {
					note = "onboard FPGA LED"
				}
				line := fmt.Sprintf("  %-7s %-7s %s", fmt.Sprintf("PIN_%d", p), fmt.Sprintf("GPIO%d", pcf.GPIONumber[p]), note)
				fmt.Fprintln(a.out, strings.TrimRight(line, " "))
			}
			fmt.Fprintln(a.out, "\nSpecial assignments:")
			for _, k := range pcf.Keys() {
				if !strings.HasPrefix(k, "PIN_") {
					fmt.Fprintln(a.out, "  "+k)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&board, "board", "b", "", "board id")
	return cmd
}

func (a *app) configCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show the config file location and contents",
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := config.Path()
			if err != nil {
				return err
			}
			fmt.Fprintln(a.out, "# "+p)
			data, err := os.ReadFile(p)
			if err != nil {
				fmt.Fprintln(a.out, "# (not created yet — defaults in use)")
				return nil
			}
			_, err = a.out.Write(data)
			return err
		},
	}
	return cmd
}
