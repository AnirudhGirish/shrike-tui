// Package cli wires every internal capability to a Cobra subcommand. Running
// `shrike` with no subcommand launches the Bubble Tea TUI.
package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/spf13/cobra"

	"github.com/AnirudhGirish/shrike-tui/internal/config"
)

// Version is set via -ldflags "-X .../internal/cli.Version=v0.1.0".
var Version = "dev"

// launchTUI is replaced by the tui package's entrypoint (see tui.go) and is a
// variable so tests can stub it.
var launchTUI = func(ctx context.Context, cfg config.Config, dir string) error {
	return errors.New("TUI not available in this build")
}

type app struct {
	cfg    config.Config
	cfgErr error
	out    io.Writer
	errOut io.Writer
	in     io.Reader
	inr    *bufio.Reader
	dir    string
}

// NewRoot builds the command tree.
func NewRoot(out, errOut io.Writer, in io.Reader) *cobra.Command {
	a := &app{out: out, errOut: errOut, in: in}
	root := &cobra.Command{
		Use:   "shrike",
		Short: "CLI + TUI for Vicharak Shrike MCU+FPGA boards (Renesas ForgeFPGA SLG47910V)",
		Long: `shrike takes you from a fresh machine to a blinking FPGA:
setup → init → sim → schematic → build → flash → monitor.

Run with no subcommand to open the terminal UI.

Safety: shrike only ever generates and flashes the volatile SRAM bitstream
(FPGA_bitstream_MCU.bin). It never programs the SLG47910V's one-time
programmable memory.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       Version,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			a.cfg, a.cfgErr = config.Load()
			if a.cfgErr != nil {
				fmt.Fprintf(a.errOut, "warning: %v (using defaults)\n", a.cfgErr)
			}
			if a.dir == "" {
				a.dir, _ = os.Getwd()
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return launchTUI(cmd.Context(), a.cfg, a.dir)
		},
	}
	root.SetOut(out)
	root.SetErr(errOut)
	root.SetIn(in)
	root.PersistentFlags().StringVarP(&a.dir, "project", "C", "", "project directory (default: current directory)")
	root.AddCommand(
		a.setupCmd(), a.doctorCmd(), a.initCmd(), a.modulesCmd(), a.pinsCmd(), a.configCmd(),
	)
	a.addPhaseCommands(root)
	return root
}

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	root := NewRoot(os.Stdout, os.Stderr, os.Stdin)
	if err := root.ExecuteContext(ctx); err != nil {
		if errors.Is(err, context.Canceled) {
			fmt.Fprintln(os.Stderr, "cancelled")
			return 130
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}
