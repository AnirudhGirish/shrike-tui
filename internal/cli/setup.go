package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/AnirudhGirish/shrike-tui/internal/boards"
	"github.com/AnirudhGirish/shrike-tui/internal/config"
	"github.com/AnirudhGirish/shrike-tui/internal/doctor"
	"github.com/AnirudhGirish/shrike-tui/internal/execx"
	"github.com/AnirudhGirish/shrike-tui/internal/schematic"
	"github.com/AnirudhGirish/shrike-tui/internal/setup"
	"github.com/AnirudhGirish/shrike-tui/internal/tools"
	"github.com/AnirudhGirish/shrike-tui/internal/workflow"
)

// Seams for tests.
var (
	// runShell runs one shell command line attached to the user's terminal,
	// so sudo and installers can prompt for passwords.
	runShell = func(ctx context.Context, line string, in io.Reader, out, errOut io.Writer) error {
		c := doctor.ShellCmd(runtime.GOOS, line)
		cmd := exec.CommandContext(ctx, c.Name, c.Args...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, errOut
		return cmd.Run()
	}
	isInteractive = func(in io.Reader) bool {
		f, ok := in.(*os.File)
		return ok && (isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd()))
	}
	rosettaNeeded = func() bool {
		return runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" && !doctor.RosettaInstalled()
	}
)

// extendPATH makes tools installed during setup (Homebrew, pipx, npm
// --prefix ~/.local, cargo) visible to this process without a new shell.
func extendPATH() {
	var dirs []string
	if runtime.GOOS == "darwin" {
		dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin")
	}
	dirs = append(dirs, tools.UserBinDirs()...)
	cur := filepath.SplitList(os.Getenv("PATH"))
	have := map[string]bool{}
	for _, d := range cur {
		have[d] = true
	}
	for _, d := range dirs {
		if !have[d] {
			cur = append(cur, d)
		}
	}
	os.Setenv("PATH", strings.Join(cur, string(os.PathListSeparator)))
}

// npmGlobalWritable reports whether `npm install -g` works without root.
func npmGlobalWritable(ctx context.Context) bool {
	if runtime.GOOS != "linux" {
		return true // Homebrew / nodejs.org / winget installs are user-writable
	}
	if _, err := execx.LookPath("npm"); err != nil {
		return false // will come from the distro package → root-owned prefix
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := execx.OS{}.Output(ctx, execx.Cmd{Name: "npm", Args: []string{"config", "get", "prefix"}})
	if err != nil {
		return false
	}
	f, err := os.CreateTemp(strings.TrimSpace(out), ".shrike-w-*")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}

func (a *app) setupCmd() *cobra.Command {
	var yes, dryRun, all, noBoard bool
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Install and configure everything shrike needs (one command, safe to re-run)",
		Long: `setup takes a fresh machine to "ready to build and flash":

  1. installs the open-source tools (Homebrew/apt/dnf/pacman/winget, npm, pipx)
  2. on Apple Silicon, installs Rosetta 2 (Go Configure's tools are Intel-only)
  3. finds Renesas Go Configure, or opens its download page and waits for you
  4. checks a connected Shrike board and installs MicroPython if it is missing

Everything already in place is skipped, so it is safe to re-run. Steps that
need you (an admin password, a Renesas login, the board's BOOT button) say so.
Nothing here can touch the FPGA's one-time-programmable memory.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runSetup(cmd.Context(), yes, dryRun, all, noBoard)
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask before installing (still waits where you must act)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "only print what would be done")
	cmd.Flags().BoolVar(&all, "all", false, "also install optional tools (external waveform viewer)")
	cmd.Flags().BoolVar(&noBoard, "no-board", false, "skip the board / firmware check")
	return cmd
}

func (a *app) runSetup(ctx context.Context, yes, dryRun, all, noBoard bool) error {
	interactive := isInteractive(a.in)
	extendPATH()
	head := func(n int, s string) { fmt.Fprintf(a.out, "\n── %d/4  %s\n", n, s) }
	var failed []string

	// 1+2. tools and Rosetta
	head(1, "tools")
	d := doctor.New(a.cfg)
	rep := d.Run(ctx)
	steps := setup.Plan(rep, setup.Env{
		GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
		Managers:          d.PackageManagers(),
		NeedsRosetta:      rosettaNeeded(),
		NpmGlobalWritable: npmGlobalWritable(ctx),
		IncludeOptional:   all,
	})
	if len(steps) == 0 {
		fmt.Fprintln(a.out, "all tools are installed ✓")
	} else {
		fmt.Fprintln(a.out, "will run:")
		for _, s := range steps {
			fmt.Fprintf(a.out, "  %s\n      ↳ %s\n", s.Cmd, s.Title)
		}
		if setup.NeedsSudo(steps) {
			fmt.Fprintln(a.out, "  (commands starting with sudo will ask for your computer's login password)")
		}
		switch {
		case dryRun:
		case !yes && !interactive:
			return fmt.Errorf("not running in a terminal, so setup cannot ask before installing: re-run with --yes")
		case !yes && !a.confirm("Proceed?"):
			return fmt.Errorf("setup cancelled — nothing was installed")
		default:
			for _, s := range steps {
				fmt.Fprintf(a.out, "\n$ %s\n", s.Cmd)
				if err := runShell(ctx, s.Cmd, a.in, a.out, a.errOut); err != nil {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					fmt.Fprintf(a.errOut, "  ✗ failed: %v\n", err)
					failed = append(failed, s.Cmd)
				}
			}
		}
	}

	// 3. Go Configure
	head(2, "Renesas Go Configure (synthesis + place & route)")
	if !dryRun {
		if err := a.setupGoConfigure(ctx, interactive); err != nil {
			return err
		}
	} else if gc := config.ResolveGoConfigure(a.cfg.GoConfigure, config.GoConfigureRoots(runtime.GOOS)); gc.Complete() {
		fmt.Fprintln(a.out, "found ✓")
	} else {
		fmt.Fprintln(a.out, "not found — would open "+config.GoConfigureDownloadURL)
	}

	// 4. board
	head(3, "board")
	if noBoard {
		fmt.Fprintln(a.out, "skipped (--no-board)")
	} else if err := a.setupBoard(ctx, interactive, dryRun); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		fmt.Fprintf(a.errOut, "  ✗ %v\n", err)
		failed = append(failed, "board firmware")
	}

	// summary
	head(4, "summary")
	a.cfg, _ = config.Load()
	rep = doctor.New(a.cfg).Run(ctx)
	p, w, f := rep.Counts()
	fmt.Fprintf(a.out, "%d ok, %d warnings, %d missing\n", p, w, f)
	for _, r := range rep.Results {
		if r.Status != doctor.Fail {
			continue
		}
		hint := r.Hint
		if len(r.Dep.Install) > 0 && !strings.HasPrefix(hint, "Intel-only") {
			hint = "not installed yet — re-run `shrike setup`"
		}
		fmt.Fprintf(a.out, "  ✗ %-26s → %s\n", r.Dep.Name, hint)
	}
	for _, c := range failed {
		fmt.Fprintf(a.out, "  ✗ failed: %s\n", c)
	}
	if f == 0 && len(failed) == 0 {
		fmt.Fprintln(a.out, "\nReady. Try:\n  shrike init blinky --board shrike-lite --template blink\n  cd blinky && shrike build && shrike flash")
		return nil
	}
	if dryRun {
		return nil
	}
	return fmt.Errorf("setup incomplete — fix the items above and re-run `shrike setup`")
}

// setupGoConfigure finds Go Configure or walks the user through installing it.
// It cannot be downloaded automatically: Renesas requires a (free) login.
func (a *app) setupGoConfigure(ctx context.Context, interactive bool) error {
	resolve := func() config.GoConfigurePaths {
		return config.ResolveGoConfigure(a.cfg.GoConfigure, config.GoConfigureRoots(runtime.GOOS))
	}
	if gc := resolve(); gc.Complete() {
		fmt.Fprintf(a.out, "found ✓ (%s)\n", strings.TrimPrefix(gc.Source, "discovered:"))
		return nil
	}
	fmt.Fprintln(a.out, "Go Configure is not installed. Renesas requires a free account to download it,")
	fmt.Fprintln(a.out, "so this one step is manual:\n  "+config.GoConfigureDownloadURL)
	if !interactive {
		fmt.Fprintln(a.out, "install it, then re-run `shrike setup` (or `shrike doctor --goconfigure <dir>`).")
		return nil
	}
	if a.confirm("Open the download page in your browser?") {
		c := schematic.OpenCmd(config.GoConfigureDownloadURL)
		if err := exec.CommandContext(ctx, c.Name, c.Args...).Start(); err != nil {
			fmt.Fprintf(a.errOut, "could not open a browser: %v\n", err)
		}
	}
	for {
		fmt.Fprint(a.out, "Press Enter once it is installed, type its folder if shrike cannot find it, or s to skip: ")
		line, ok := a.readLine()
		if !ok || strings.EqualFold(line, "s") || strings.EqualFold(line, "skip") {
			fmt.Fprintln(a.out, "skipped — `shrike build` needs Go Configure; re-run `shrike setup` later.")
			return nil
		}
		if line != "" {
			dir := strings.Trim(line, `"' `)
			if found := config.ProbeRoot(dir); found.Yosys != "" && found.EDAPlacer != "" {
				a.cfg.GoConfigure.Root = dir
				if err := a.cfg.Save(); err != nil {
					return err
				}
			} else {
				fmt.Fprintf(a.out, "no yosys/ and eda-placer/ found under %s\n", dir)
				continue
			}
		}
		if gc := resolve(); gc.Complete() {
			fmt.Fprintf(a.out, "found ✓ (%s)\n", strings.TrimPrefix(gc.Source, "discovered:"))
			if rosettaNeeded() {
				fmt.Fprintln(a.out, "Rosetta 2 is still missing; run: "+setup.RosettaInstall)
			}
			return nil
		}
		fmt.Fprintln(a.out, "still not found.")
	}
}

// setupBoard checks a connected board and installs MicroPython if needed.
func (a *app) setupBoard(ctx context.Context, interactive, dryRun bool) error {
	r := tools.New(a.cfg)
	bt := workflow.BoardTools(r)
	for attempt := 0; ; attempt++ {
		// a board sitting in its UF2 bootloader: install firmware directly
		for _, id := range []boards.ID{boards.ShrikeLite, boards.ShrikeRP2350} {
			info, _ := boards.Get(string(id))
			if vol := boards.BootVolume(info.BootVolume); vol != "" {
				fmt.Fprintf(a.out, "%s bootloader drive found (%s)\n", info.Name, vol)
				if dryRun {
					fmt.Fprintln(a.out, "would install MicroPython firmware")
					return nil
				}
				ad, err := boards.New(string(id), execx.OS{}, bt)
				if err != nil {
					return err
				}
				if err := a.installFirmware(ctx, ad, "", ""); err != nil {
					return err
				}
				fmt.Fprintln(a.out, "firmware installed ✓ — the board reboots into MicroPython")
				return nil
			}
		}
		ports, _ := boards.Detect()
		var found []boards.Port
		for _, p := range ports {
			if p.Board != "" {
				found = append(found, p)
			}
		}
		if len(found) == 0 {
			fmt.Fprintln(a.out, "no Shrike board connected — that's fine; plug it in later and run `shrike setup` again.")
			return nil
		}
		p := found[0]
		fmt.Fprintln(a.out, "found "+p.Label())
		if dryRun {
			return nil
		}
		ad, err := boards.New(string(p.Board), execx.OS{}, bt)
		if err != nil {
			return err
		}
		if ok, err := ad.Probe(ctx, p.Name); err == nil && ok {
			fmt.Fprintln(a.out, "MicroPython + shrike module ✓")
			return nil
		}
		info := ad.Info()
		fmt.Fprintf(a.out, "the board did not answer as Vicharak MicroPython (the firmware may be missing).\n")
		if p.Board == boards.ShrikeFi {
			fmt.Fprintln(a.out, "Shrike-Fi: if it is on the POWER port, try the UART port (or vice versa) and re-run.")
			fmt.Fprintln(a.out, "To (re)install firmware — this overwrites the ESP32-S3's flash:\n  shrike firmware --board shrike-fi --port "+p.Name)
			return nil
		}
		if !interactive || attempt > 0 {
			fmt.Fprintf(a.out, "to install it: hold BOOT, re-plug USB-C, release BOOT, then run `shrike firmware --board %s`\n", info.ID)
			return nil
		}
		fmt.Fprintf(a.out, "To install it: hold BOOT on the board, unplug and re-plug USB-C, release BOOT.\n")
		fmt.Fprint(a.out, "Press Enter when the "+info.BootVolume+" drive appears (or s to skip): ")
		line, ok := a.readLine()
		if !ok || strings.EqualFold(line, "s") {
			return nil
		}
	}
}
