package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/AnirudhGirish/shrike-tui/internal/boards"
	"github.com/AnirudhGirish/shrike-tui/internal/config"
	"github.com/AnirudhGirish/shrike-tui/internal/execx"
	"github.com/AnirudhGirish/shrike-tui/internal/serial"
	"github.com/AnirudhGirish/shrike-tui/internal/toolchain"
	"github.com/AnirudhGirish/shrike-tui/internal/tools"
	"github.com/AnirudhGirish/shrike-tui/internal/workflow"
)

// FormatUtil renders utilization as text gauges.
func FormatUtil(u toolchain.Utilization) string {
	if !u.Known() {
		return "utilization: unknown"
	}
	bar := func(label string, used, capacity int, unit string) string {
		pct := toolchain.Pct(used, capacity)
		n := int(pct / 5)
		if n > 20 {
			n = 20
		}
		return fmt.Sprintf("  %-5s [%s%s] %5d / %d%s (%.1f%%)", label, strings.Repeat("█", n), strings.Repeat("░", 20-n), used, capacity, unit, pct)
	}
	s := []string{"utilization (" + u.Source + "):",
		bar("LUT", u.LUT, u.LUTCapacity(), ""),
		bar("DFF", u.DFF, u.DFFCapacity(), ""),
		bar("BRAM", u.BRAMBits/1024, toolchain.CapBRAMBits/1024, " kb"),
	}
	if u.FmaxMHz > 0 {
		s = append(s, fmt.Sprintf("  Fmax  %.2f MHz", u.FmaxMHz))
	}
	if u.TimingMet != nil {
		if *u.TimingMet {
			s = append(s, "  timing: met")
		} else {
			s = append(s, "  timing: VIOLATED")
		}
	}
	return strings.Join(s, "\n")
}

func (a *app) buildCmd() *cobra.Command {
	var dry, skipLint bool
	var jobs int
	cmd := &cobra.Command{
		Use:   "build",
		Short: "Lint, synthesize, place & route and pack the SRAM bitstream",
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := a.loadProject()
			if err != nil {
				return err
			}
			tp, tt, err := workflow.BuildInputs(p, tools.New(a.cfg))
			if err != nil {
				return err
			}
			opts := toolchain.Options{SkipLint: skipLint, MaxCPU: jobs}
			if dry {
				if tt.Yosys == "" {
					tt.Yosys = "yosys"
				}
				if tt.EDAPlacer == "" {
					tt.EDAPlacer = "eda-placer"
				}
				for _, l := range toolchain.Plan(tt, tp, opts) {
					fmt.Fprintln(a.out, l)
				}
				return nil
			}
			b := &toolchain.Builder{Runner: execx.OS{}, Tools: tt, OnStage: func(e toolchain.Event) {
				if !e.Done {
					fmt.Fprintf(a.errOut, "==> %s\n", e.Stage)
				}
			}}
			res, err := b.Build(cmd.Context(), tp, opts, a.printer())
			if res != nil && res.Utilization.Known() {
				fmt.Fprintln(a.out, FormatUtil(res.Utilization))
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(a.out, "bitstream: %s\nnext: shrike flash\n", res.Bitstream)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dry, "dry-run", false, "print the commands without running them")
	cmd.Flags().BoolVar(&skipLint, "skip-lint", false, "skip verilator lint")
	cmd.Flags().IntVarP(&jobs, "jobs", "j", 0, "eda-placer MAX_CPU (default: all cores)")
	return cmd
}

func (a *app) flashCmd() *cobra.Command {
	var port, ota, bin, board string
	var persist bool
	cmd := &cobra.Command{
		Use:   "flash",
		Short: "Load the SRAM bitstream into the FPGA (USB via mpremote, or Wi-Fi OTA on Shrike-Fi)",
		Long: `Uploads FPGA_bitstream_MCU.bin to the board and runs
  import shrike; shrike.flash("FPGA_bitstream_MCU.bin")

The FPGA configuration is volatile SRAM: it is lost on power-off unless
--persist writes a main.py that reloads it on every boot (this overwrites
the board's existing main.py). OTP programming is never performed.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, perr := a.loadProject()
			if bin == "" {
				if perr != nil {
					return perr
				}
				bin = workflow.BitstreamPath(p)
			}
			if board == "" {
				if p != nil {
					board = p.Manifest.Board
				} else {
					board = a.cfg.Board.Default
				}
			}
			if ota == "config" {
				ota = a.cfg.Board.OTAURL
				if ota == "" {
					return errors.New("--ota given without a URL and no [board] ota_url in config.toml")
				}
			}
			r := tools.New(a.cfg)
			ad, err := boards.New(board, execx.OS{}, workflow.BoardTools(r))
			if err != nil {
				return err
			}
			if ota == "" {
				if port == "" {
					port = a.cfg.Board.Port
				}
				ports, _ := boards.Detect()
				pick, warn := boards.PickPort(ports, ad.Info().ID, port)
				if warn != "" {
					fmt.Fprintln(a.errOut, "warning:", warn)
				}
				port = pick.Name
			}
			err = ad.Flash(cmd.Context(), boards.FlashRequest{Bitstream: bin, Port: port, Persist: persist || a.cfg.Board.Persist, OTAURL: ota}, a.printer())
			if err != nil {
				return err
			}
			fmt.Fprintln(a.out, "done — the FPGA LED (GPIO16) should now follow your design")
			return nil
		},
	}
	cmd.Flags().StringVarP(&port, "port", "p", "", "serial port (default: auto-detect)")
	cmd.Flags().StringVar(&ota, "ota", "", "Shrike-Fi OTA URL, e.g. http://192.168.1.50:8080/flash (bare --ota uses [board] ota_url)")
	cmd.Flags().Lookup("ota").NoOptDefVal = "config"
	cmd.Flags().StringVar(&bin, "bin", "", "bitstream to flash (default: ffpga/build/bitstream/FPGA_bitstream_MCU.bin)")
	cmd.Flags().StringVarP(&board, "board", "b", "", "board id (default: from shrike.toml)")
	cmd.Flags().BoolVar(&persist, "persist", false, "write main.py so the bitstream loads on every power-up")
	return cmd
}

func (a *app) portsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "ports",
		Short: "List connected USB serial ports and Shrike boards",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ps, err := boards.Detect()
			if err != nil {
				return err
			}
			if len(ps) == 0 {
				fmt.Fprintln(a.out, "no USB serial ports found")
			}
			for _, p := range ps {
				fmt.Fprintf(a.out, "%s  [%s:%s]\n", p.Label(), p.VID, p.PID)
			}
			for _, b := range boards.All() {
				if b.BootVolume != "" {
					if v := boards.BootVolume(b.BootVolume); v != "" {
						fmt.Fprintf(a.out, "%s bootloader drive: %s\n", b.MCU, v)
					}
				}
			}
			return nil
		},
	}
}

func (a *app) monitorCmd() *cobra.Command {
	var port string
	var baud int
	var stop bool
	cmd := &cobra.Command{
		Use:   "monitor",
		Short: "Open a serial console (type lines to send; Ctrl+C to exit)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if port == "" {
				port = a.cfg.Board.Port
			}
			if port == "" {
				board := a.cfg.Board.Default
				if p, err := a.loadProject(); err == nil {
					board = p.Manifest.Board
				}
				b, err := boards.Get(board)
				if err != nil {
					return err
				}
				ps, _ := boards.Detect()
				pick, warn := boards.PickPort(ps, b.ID, "")
				if pick.Name == "" {
					return errors.New(warn)
				}
				port = pick.Name
			}
			if baud == 0 {
				baud = a.cfg.Board.Baud
			}
			c, err := serial.Open(cmd.Context(), serial.OSOpener, port, baud)
			if err != nil {
				return err
			}
			defer c.Close()
			fmt.Fprintf(a.errOut, "connected to %s @ %d baud — Ctrl+C to exit\n", port, baud)
			if stop {
				// Ctrl+C twice: stop a running program (e.g. a main.py loop) and
				// leave MicroPython at its >>> prompt.
				for i := 0; i < 2; i++ {
					if err := c.Interrupt(); err != nil {
						return err
					}
					time.Sleep(100 * time.Millisecond)
				}
				if err := c.SendLine(""); err != nil {
					return err
				}
			} else {
				fmt.Fprintln(a.errOut, "no >>> prompt? a program is running on the board: reconnect with --stop")
			}
			go func() {
				sc := bufio.NewScanner(a.in)
				for sc.Scan() {
					if c.SendLine(sc.Text()) != nil {
						return
					}
				}
			}()
			for {
				select {
				case <-cmd.Context().Done():
					return nil
				case e, ok := <-c.Events():
					if !ok {
						return nil
					}
					if e.Err != nil {
						return e.Err
					}
					fmt.Fprintln(a.out, e.Line)
				}
			}
		},
	}
	cmd.Flags().StringVarP(&port, "port", "p", "", "serial port (default: auto-detect)")
	cmd.Flags().IntVar(&baud, "baud", 0, "baud rate (default 115200)")
	cmd.Flags().BoolVar(&stop, "stop", false, "interrupt the program running on the board (e.g. main.py) to get the >>> prompt")
	return cmd
}

func (a *app) firmwareCmd() *cobra.Command {
	var board, file, port string
	var probe bool
	cmd := &cobra.Command{
		Use:   "firmware",
		Short: "Install Vicharak MicroPython on the board's MCU (first-time setup)",
		Long: `RP2040 / RP2350: hold BOOT while plugging in USB-C so the RPI-RP2 (or RP2350)
drive appears, then run this command; the .uf2 is copied automatically.
Shrike-Fi: firmware is written with esptool at offset 0x0 (needs --port).

Firmware comes from the latest GitHub release of vicharak-in/shrike unless
--file is given.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if board == "" {
				board = a.cfg.Board.Default
				if p, err := a.loadProject(); err == nil {
					board = p.Manifest.Board
				}
			}
			r := tools.New(a.cfg)
			ad, err := boards.New(board, execx.OS{}, workflow.BoardTools(r))
			if err != nil {
				return err
			}
			info := ad.Info()
			if probe {
				ok, err := ad.Probe(cmd.Context(), port)
				if err != nil {
					return fmt.Errorf("no MicroPython REPL answered (%v)\n  is the board connected, in MicroPython mode, and not open in another monitor?\n  first-time setup: shrike firmware --board %s", err, info.ID)
				}
				if ok {
					fmt.Fprintln(a.out, "MicroPython with the shrike module is installed ✓")
				} else {
					fmt.Fprintln(a.out, "MicroPython responded but `import shrike` failed — reinstall firmware")
				}
				return nil
			}
			if err := a.installFirmware(cmd.Context(), ad, file, port); err != nil {
				return err
			}
			fmt.Fprintf(a.out, "%s firmware installed; the board will reboot into MicroPython.\nverify: shrike firmware --probe\n", info.Name)
			return nil
		},
	}
	cmd.Flags().StringVarP(&board, "board", "b", "", "board id")
	cmd.Flags().StringVar(&file, "file", "", "use a local firmware file instead of downloading")
	cmd.Flags().StringVarP(&port, "port", "p", "", "serial port (Shrike-Fi / --probe)")
	cmd.Flags().BoolVar(&probe, "probe", false, "only check whether MicroPython + shrike module are present")
	return cmd
}

// installFirmware downloads (unless file is set) and installs the board's
// MicroPython firmware.
func (a *app) installFirmware(ctx context.Context, ad boards.BoardAdapter, file, port string) error {
	if file == "" {
		client := &http.Client{Timeout: 5 * time.Minute}
		fmt.Fprintln(a.errOut, "fetching", boards.ReleasesURL)
		rel, err := boards.FetchRelease(ctx, client, boards.ReleasesURL)
		if err != nil {
			return err
		}
		asset, err := rel.FirmwareAsset(ad.Info())
		if err != nil {
			return err
		}
		cache, err := config.CacheDir()
		if err != nil {
			return err
		}
		fmt.Fprintf(a.errOut, "downloading %s (%s)\n", asset.Name, rel.Tag)
		if file, err = boards.Download(ctx, client, asset, filepath.Join(cache, "firmware", rel.Tag)); err != nil {
			return err
		}
	}
	return ad.InstallFirmware(ctx, file, port, a.printer())
}

func (a *app) otaReceiverCmd() *cobra.Command {
	var out string
	cmd := &cobra.Command{
		Use:   "ota-receiver",
		Short: "Write the Shrike-Fi Wi-Fi OTA receiver script (MicroPython)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if out == "" || out == "-" {
				fmt.Fprint(a.out, boards.OTAReceiver)
				return nil
			}
			if err := os.WriteFile(out, []byte(boards.OTAReceiver), 0o644); err != nil {
				return err
			}
			fmt.Fprintf(a.out, "wrote %s\ninstall: mpremote cp %s :ota_receiver.py\n", out, out)
			return nil
		},
	}
	cmd.Flags().StringVarP(&out, "output", "o", "", "write to file instead of stdout")
	return cmd
}
