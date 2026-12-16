<h1 align="center">shrike-tui</h1>

<p align="center">
  <b>From Verilog to a blinking FPGA without leaving the terminal.</b><br>
  A CLI and terminal UI for Vicharak Shrike boards: simulate, see schematics, build with Renesas Go Configure, flash and talk to the board.
</p>

<p align="center">
  <a href="https://github.com/AnirudhGirish/shrike-tui/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/AnirudhGirish/shrike-tui/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/AnirudhGirish/shrike-tui/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/AnirudhGirish/shrike-tui?color=8a63d2"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-444">
  <a href="go.mod"><img alt="Go" src="https://img.shields.io/github/go-mod/go-version/AnirudhGirish/shrike-tui?color=00ADD8"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-green"></a>
</p>

<p align="center">
  <img src="docs/demo-cli.gif" alt="shrike: init, simulate, build and flash a Shrike Lite from the terminal" width="900">
</p>

```sh
curl -fsSL https://raw.githubusercontent.com/AnirudhGirish/shrike-tui/main/install.sh | sh
```

One command installs `shrike` and every open-source tool it needs, then walks you through the one manual step (downloading Renesas Go Configure). After that:

```sh
shrike init blinky --template blink && cd blinky
shrike sim      # testbench + waveforms in the terminal
shrike build    # Go Configure synthesis and place & route → SRAM bitstream
shrike flash    # the LED on your Shrike starts blinking
```

## Why

Programming a Shrike normally means juggling the Go Configure GUI, a simulator, a waveform viewer, Thonny or `mpremote`, and copy-pasting bitstreams between them. `shrike` wraps the whole loop in one tool that runs where you already write code:

| | |
|---|---|
| **One-command setup** | `shrike setup` installs iverilog, yosys, netlistsvg, mpremote and friends; handles Rosetta on Apple Silicon; finds Go Configure; puts MicroPython on the board. Safe to re-run. |
| **Simulation in the terminal** | iverilog + vvp with Unicode waveforms right under your testbench output: a ruler in real time units, visible edges, each wire shown once, and in the TUI a value column, a time cursor and jump-to-next-change. No GTKWave window needed. |
| **Real schematics** | Any module as a box-and-wire diagram drawn in characters (works in every terminal), as a text list of registers and logic, or as an IEEE gate drawing (yosys + netlistsvg) in Kitty, iTerm2, Sixel terminals and your image viewer. |
| **Go Configure, headless** | The same lint → synth → place & route flow as the GUI, with LUT/FF/BRAM gauges and Fmax from eda-placer's report. |
| **Flash and monitor** | Detects the board over USB, loads the bitstream, and gives you a MicroPython serial console. Wi-Fi flashing for Shrike-Fi. |
| **A full TUI** | Run `shrike` with no arguments: files, modules, schematic, waveforms, serial and setup in one keyboard-driven screen. |
| **Safe by design** | Only the volatile SRAM bitstream is ever written. The FPGA's one-time-programmable memory cannot be touched. |

<p align="center">
  <img src="docs/demo-tui.gif" alt="The shrike terminal UI: simulate, waveforms, schematic, doctor and build" width="900">
</p>

<table>
  <tr>
    <td width="50%"><img src="docs/screenshot-schematic.png" alt="A full adder drawn as boxes and wires in the shrike TUI"><br><sub>Schematic tab: a full adder as two half adders and an OR gate, drawn in characters. <code>t</code> switches to text, <code>o</code> opens the SVG.</sub></td>
    <td width="50%"><img src="docs/screenshot-waveforms.png" alt="Waveform view in the shrike TUI"><br><sub>Waveforms tab: every signal's value at the cursor, <code>]</code> jumps to the next change, <code>+</code>/<code>-</code> zoom</sub></td>
  </tr>
</table>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/schematic-full-adder-dark.svg">
    <img src="docs/schematic-full-adder.svg" alt="Schematic of the full adder drawn by yosys and netlistsvg: two half adders and an OR gate" width="720">
  </picture>
  <br><sub>The same full adder as the SVG that <code>o</code> (or <code>shrike schematic -o</code>) opens: drawn by yosys and netlistsvg from your Verilog, sharp at any zoom.</sub>
</p>

### Supported boards

All three Vicharak Shrike boards pair an MCU with the **Renesas ForgeFPGA SLG47910V** (1,120 five-input LUTs, which eda-placer counts as 560 six-input LUTs, plus 560 flip-flops and 32 kb of BRAM).

| Board | MCU | Status |
|---|---|---|
| **Shrike Lite** | RP2040 | Verified end to end on hardware |
| **Shrike** | RP2350 | Supported, not yet tested on hardware |
| **Shrike-Fi** | ESP32-S3 | Supported, not yet tested on hardware (USB and Wi-Fi flashing) |

> **Safety:** shrike only generates and flashes the **volatile SRAM** bitstream (`FPGA_bitstream_MCU.bin`), which the MCU loads into the FPGA at boot. It never programs the SLG47910V's one-time programmable (OTP) memory. No flag, config key or code path does that. Any file or argument that looks like OTP is rejected, and a unit test scans the source to keep it that way.

## Tutorials

New to FPGAs, or to Shrike? Start with the [tutorials](docs/tutorials/README.md):

1. [Your first blink](docs/tutorials/01-first-blink.md): the whole loop from project to blinking LED
2. [Simulating a full adder](docs/tutorials/02-simulating-a-full-adder.md): modules, testbenches, waveforms, schematics (no board needed)
3. [The adder on real pins](docs/tutorials/03-adder-on-real-pins.md): `io_map.pcf`, wiring inputs and outputs
4. [Talking to the board](docs/tutorials/04-talking-to-the-board.md): the MicroPython console and keeping designs across power-ups

## Install

One command installs `shrike`, puts it on your `PATH` and runs `shrike setup` (macOS and Linux):

```sh
curl -fsSL https://raw.githubusercontent.com/AnirudhGirish/shrike-tui/main/install.sh | sh
```

Other ways to install:

- **From source** (Go 1.25+): clone the repo and run `./install.sh`, which builds and installs the same way. Arguments go to `shrike setup` (for example `./install.sh --yes`).
- **With Go:** `go install github.com/AnirudhGirish/shrike-tui/cmd/shrike@latest`, then `shrike setup`.
- **Windows:** download `shrike-windows-amd64.exe` from the [latest release](https://github.com/AnirudhGirish/shrike-tui/releases/latest), rename it to `shrike.exe`, put it on your `PATH`, then run `shrike setup` (it uses winget).

### What `shrike setup` does

`shrike setup` takes a fresh macOS or Linux machine to "ready to build and flash". It skips anything already in place, so you can re-run it at any time:

1. **Tools.** Installs Homebrew if needed (macOS), then the open-source tools through brew, apt, dnf, pacman or winget, plus `netlistsvg` through npm and `mpremote`/`esptool` through pipx. pipx avoids the `pip --user` PATH problems and distro restrictions.
2. **Rosetta 2** (Apple Silicon only). Go Configure's `yosys` and `eda-placer` are Intel binaries.
3. **Go Configure.** Renesas requires a free login to download it, so this is the one manual step. `setup` opens the download page, waits for you, then finds the install by itself.
4. **Board.** If a Shrike is plugged in, `setup` checks for Vicharak MicroPython and the `shrike` module. On RP2040 and RP2350 boards it installs them if they are missing, and tells you when to hold BOOT. On a Shrike-Fi it only tells you the `shrike firmware` command, because installing overwrites the ESP32-S3's flash.

Commands that start with `sudo` ask for your computer's login password. `shrike setup --dry-run` prints the plan without running anything. `--all` also installs the optional waveform viewer.

| Purpose | Tools | Notes |
|---|---|---|
| Synthesis and place & route | Renesas **Go Configure Software Hub** (`yosys`, `verilator`, `eda-placer`) | Proprietary, so not bundled. [Download it from Renesas](https://www.renesas.com/software-tool/go-configure-software-hub). |
| Simulation | `iverilog`, `vvp` | Optional external viewer: `surfer` or `gtkwave`. |
| Schematics | `yosys`, `netlistsvg`, `resvg` (or `rsvg-convert`), `chafa` | `chafa` is optional because a pure-Go renderer is built in. |
| Flashing | `mpremote`, plus `esptool` for Shrike-Fi firmware | |

`shrike doctor` shows the status of every tool at any time.

shrike searches these locations for Go Configure: `/opt/go-configure-sw-hub` (Linux), `/Applications/*Go*Configure*` (macOS), and `Program Files\Renesas*` (Windows). It walks each directory to find the bundled `yosys/vNN/yosys`, `verilator/bin/verilator_bin` and `eda-placer/vNN/eda-placer`, and uses the highest version it finds. You can override any of these paths in the config file.

## Quick start

```sh
shrike setup                                          # 1. one-time: tools, Go Configure, board firmware
shrike init blinky --board shrike-lite --template blink
cd blinky
shrike sim                                            # 2. iverilog + vvp, then inline waveforms
shrike schematic --module blink                       # 3. circuit diagram in the terminal
shrike build                                          # 4. lint → synth → PnR → SRAM .bin, plus utilization
shrike flash                                          # 5. mpremote cp + shrike.flash()
shrike                                                # or do all of it from the TUI
```

## Commands

| Command | What it does |
|---|---|
| `shrike` | Launch the TUI |
| `shrike setup [--yes] [--dry-run] [--all] [--no-board]` | One-command machine setup (see above). Safe to re-run. |
| `shrike doctor [--goconfigure DIR]` | Check dependencies. `--goconfigure` saves the Go Configure path. |
| `shrike init NAME --board B --template blink\|adder` | Scaffold `shrike.toml`, `ffpga/src/*.v`, `tb/tb_main.v` and `io_map.pcf` |
| `shrike modules` | List the Verilog modules in `ffpga/src` (★ marks the top) |
| `shrike pins [--board B]` | List valid `io_map.pcf` assignments and the reserved MCU bridge pins |
| `shrike sim [--signals a,b] [--tb FILE] [--top MOD]` | Compile and run the testbench, then print Unicode waveforms |
| `shrike wave FILE.vcd [--signals a,b]` | Render any VCD file in the terminal |
| `shrike schematic [-m MOD] [--mode rtl\|synth] [--text] [-o]` | Show a module's circuit: a picture in Kitty, iTerm2 and Sixel terminals, a box-and-wire diagram elsewhere. `--text` lists it as expressions; `-o` opens the full SVG in your image viewer. |
| `shrike build [--dry-run] [--skip-lint] [-j N]` | Run the full build flow and print LUT/DFF/BRAM gauges |
| `shrike flash [--persist] [--port P] [--ota URL]` | Load the SRAM bitstream over USB, or over Wi-Fi on Shrike-Fi |
| `shrike monitor [--stop] [--port P] [--baud N]` | Open a serial console. `--stop` interrupts a running program (such as `main.py`) to reach the `>>>` prompt. |
| `shrike ports` | List detected boards, their USB roles and any bootloader drives |
| `shrike firmware [--board B] [--file F] [--probe]` | Install Vicharak MicroPython from the latest GitHub release |
| `shrike ota-receiver [-o FILE]` | Write the Shrike-Fi Wi-Fi OTA receiver script |

## The TUI

Run `shrike` inside a project. There are five views: **Workspace** (files, modules, live job output), **Schematic**, **Waveforms**, **Serial** and **Doctor**. The status bar shows the detected board, the top module and LUT/DFF/BRAM gauges from the last build.

| Key | Action |
|---|---|
| `1`–`5` | Switch between Workspace, Schematic, Waveforms, Serial and Doctor |
| `e` | Edit the selected file in `$EDITOR` (nvim, vim, nano or `code --wait`). The file tree, module list and schematic refresh when you exit. |
| `s` / `d` / `b` / `f` | Simulate, draw schematic, build, flash |
| `P` | Toggle persist: also write `main.py` so the bitstream reloads at power-up |
| `o` | Open the current schematic SVG in your image viewer for unlimited zoom |
| `x` / `esc` | Cancel the running job. The whole child process group is killed. |
| `,` | Settings: number format, row spacing, external viewer, schematic view, board, baud, start-up screen. Changes apply at once and are saved to `config.toml`. |
| `?` | Help: every key, for the tab you are on |
| `q` | Quit. Running jobs are cancelled and serial ports closed. |

Each tab adds its own keys:

- **Workspace:** `j`/`k` move through Files; moving past the last file continues into Modules (or press `tab`). On a module, `enter` (or `→`) opens a dropdown with its file and line, ports with directions and widths, parameters, the submodules it contains, the modules that use it, and how much logic it has (always blocks, assigns, gates). `v` previews the selected file, or a module's file at its declaration, with Verilog highlighting; the preview follows the selection, `J`/`K` scroll it and `v` or `esc` closes it. `e` opens the editor, at the module's line for nvim, vim, nano, VS Code and others. The Quick actions box lists the last simulation, build and flash with their results.

- **Schematic:** `t` cycles diagram → text → picture, `v` switches between the RTL and synthesized views, `H`/`J`/`K`/`L` scroll, `+`/`-` zoom the picture, `r` regenerates.
- **Serial:** `c` connects, `[`/`]` change the baud rate, `i` types into the input line. Inside the input, `ctrl+c` sends an interrupt to MicroPython.
- **Doctor:** `r` re-checks, `g` sets the Go Configure path, `w` installs firmware, `p` probes the board.

Messages from a key press (a finished build, a missing tool, why a jump did not move) appear in the bottom line of every tab for a few seconds, and are kept in the Workspace output.

### The Waveforms tab

After `s` simulates, the Waveforms tab opens on the first signal that changes.

- **Reading it.**
  - Signals are grouped by module (`▾ tb_main`, `▾ dut`, …). A wire that appears under several names, such as a port seen from both sides, is listed once.
  - The `value` column shows every signal at the cursor.
  - `╱` and `╲` are rising and falling edges, and `╳` marks a change on a bus. `▞` means the signal changes faster than one column can show; press `+` to zoom in.
  - `x` (unknown) is red and `z` (undriven) is amber. Integers are shown in decimal and other buses in hex.
- **The info line** describes the selected signal over the whole run:
  - a bit: rising and falling edges, its period and frequency if it repeats, and how much of the time it is high;
  - a bus: how many times it changes, and its first and last values;
  - either: how long it stayed unknown, and its other hierarchical names.
- **Measuring with markers.** `m` drops a marker at the cursor, labelled A, then B, C and so on (up to 26). The letters sit under the time ruler, and a line under the waves lists every marker with the gap from the one before it and the matching frequency, the span from first to last, and where the cursor is relative to the nearest marker. For example, `markers A 70 ns · B 230 ns (+160 ns, 6.25 MHz) · C 390 ns (+160 ns, 6.25 MHz) · A→C 320 ns · cursor B+80 ns` shows that the LED toggles with a 160 ns period.

| Key | Action |
| --- | --- |
| `h` / `l` | Move the cursor (`shift` moves faster). `Home` / `End` go to the start / end. |
| `[` / `]` | Previous / next change of the selected signal |
| `{` / `}` | Previous / next change on any signal (and select that signal) |
| `j` / `k` | Select a signal |
| `+` / `-`, `0` | Zoom around the cursor; fit the whole run |
| `H` / `L` | Pan a quarter screen |
| `m` | Add a marker at the cursor |
| `'` / `"` | Jump to the next / previous marker |
| `u` / `M` / `C` | Remove the last marker placed / the one nearest the cursor / all of them |
| `/` | Filter signals by name as you type (`enter` keeps it, `esc` clears it) |
| `r` | Number format: auto, hex, decimal, binary |
| `a` | One row per wire, or every hierarchical name |
| `z` | Hide or show the `$display` output |
| `g` | Open the `.vcd` in Surfer or GTKWave (`brew install surfer`) |

**Schematics in the terminal.** This is `shrike schematic -m full_adder` in macOS Terminal:

```
   a ───────┐  ┌────────────────────┐                                    ┌────┐
   b ─────┐ └──┤a     ha0      carry├────────────────────────────────────┤ OR ├──── cout
 cin ───┐ └────┤b  half_adder    sum├──┐    ┌────────────────────┐  ┌────┤    │
        │      └────────────────────┘  └────┤a     ha1      carry├──┘    └────┘
        │                                ┌──┤b  half_adder    sum├────┐
        └────────────────────────────────┘  └────────────────────┘    └──────────── sum
```

A gate drawing squeezed into character cells loses its labels, so the TUI's Schematic tab opens on a **diagram** drawn with box-drawing characters. Gates, registers and submodules appear as labelled boxes, wires are routed between them, and `┼` marks a crossing (not a connection). A register's output that feeds back into earlier logic is shown as `← name` on the input it reaches, instead of a wire looping back. `t` switches to a **text** list of registers, logic and outputs as expressions, or to a block-character **picture**. `o` opens the full-resolution SVG in your image viewer. The CLI (`shrike schematic`) prints a true picture in Kitty, iTerm2 or Sixel terminals and the diagram elsewhere. Rendered schematics are cached in `ffpga/build/schematic/`, keyed by a hash of your sources, module, mode, theme and zoom.

## Project layout

```
blinky/
├── shrike.toml          # name, board, top module, testbench
├── io_map.pcf           # set_io <signal> <PIN_N | PIN_N_OE | PIN_N_IN | CLK | OSC_EN | …>
├── ffpga/src/main.v     # every .v file here is synthesized
├── ffpga/build/         # build outputs (bitstream/FPGA_bitstream_MCU.bin, reports, schematics)
└── tb/tb_main.v         # testbench; call $dumpfile/$dumpvars to get waveforms
```

The pin-map presets document which FPGA pins connect to the MCU, so your design doesn't drive against the bridge:

- **Shrike Lite and RP2350:** a 6-pin bridge. Pins 3, 4, 5 and 6 carry SPI, and pins 17 and 18 carry I2C through 0 Ω resistors.
- **Shrike-Fi:** a 4-pin SPI bridge on pins 3–6.

The onboard FPGA LED is GPIO16, which is `PIN_7` in the pin map. Run `shrike pins` for the full table.

## Configuration

The config file lives in your OS config directory. On macOS that's `~/Library/Application Support/shrike-tui/config.toml`; on Linux it's `~/.config/shrike-tui/config.toml`.

```toml
editor = "nvim"

[goconfigure]
root = "/opt/go-configure-sw-hub"     # or set yosys / verilator / eda_placer individually

[tools]                               # override any tool path
iverilog = "/opt/homebrew/bin/iverilog"

[board]
default = "shrike-lite"
port = ""                             # empty = auto-detect by USB VID:PID
baud = 115200
persist = false
ota_url = "http://192.168.1.50:8080/flash"

[schematic]
theme = "dark"                        # dark | light
zoom = 2.0
protocol = "auto"                     # auto | kitty | iterm2 | sixel | chafa | blocks
view = "diagram"                      # what the Schematic tab shows first: diagram | text | picture

[waves]
radix = "auto"                        # auto | hex | dec | bin
spacing = "auto"                      # auto (blank line between signals when they fit) | compact
names = "wires"                       # wires (one row per wire) | all
console = "on"                        # the $display panel under the waveforms
viewer = "auto"                       # what g opens: auto (Surfer, then GTKWave) | surfer | gtkwave | a command

[ui]
splash = "on"                         # the start-up screen with "Press Enter to start" | off
```

Everything in `[board]`, `[schematic]`, `[waves]` and `[ui]` can also be changed from the settings panel (`,`) in the TUI.

## How the build works

The build reproduces Go Configure's own flow for the SLG47910V. The command lines and helper logic are ported from [trholding/shrike-gen](https://github.com/trholding/shrike-gen) (MIT licensed; see `THIRD_PARTY_NOTICES.md`).

1. **Lint:** `verilator --lint-only -Wno-WIDTHEXPAND -Wno-WIDTHTRUNC --timing …`. Warnings are highlighted but don't stop the build.
2. **Pin spec:** `io_map.pcf` is converted to `io_spec_in.txt`, along with the fixed `floorplanspec.fp`.
3. **Synthesis:** `yosys` runs `read_verilog -sv; hierarchy -check; flatten; synth_xilinx -nobram -noiopad -nodsp -abc9 -top <top>; … write_edif netlist.edif`.
4. **Place & route:** `eda-placer FPGA_DATA '<blob>' 0`. The blob is a zlib-compressed, base64-encoded argument vector.
5. **Bitstream:** `FPGA_bitstream_AXI.log` is turned into `FPGA_bitstream_MCU.bin` in pure Go: 320 zero words, a 10-word header, the byte-swapped payload, then 8 zero words.

Use `shrike build --dry-run` to print every command without running it.

## Shrike-Fi Wi-Fi flashing

```sh
shrike ota-receiver -o ota_receiver.py && mpremote cp ota_receiver.py :ota_receiver.py
# on the board (REPL or main.py):  import ota_receiver; ota_receiver.serve("ssid", "password")
shrike flash --ota http://<board-ip>:8080/flash [--persist]
```

Shrike-Fi has two USB-C ports. shrike tells the ESP32-S3's native USB Serial/JTAG port (`303A:*`) apart from the CH9102 UART port (`1A86:55D4`), and warns you when you're plugged into the one that probably can't reach the MicroPython REPL.

## Hardware status

**Verified end to end** on macOS (Apple Silicon) with Go Configure Software Hub and a Shrike Lite:

- `setup`, `doctor`, `init`, `sim`, `schematic`, `build`, `flash` over USB, and `monitor` (including `--stop`). A blink design was built, flashed and seen running on the board.
- Go Configure discovery at `/Applications/Go Configure Software Hub.app`, including setting `VERILATOR_ROOT` for its bundled verilator.
- eda-placer's real `PNR_RESOURCE.log` and `PNR_TIMING.log` formats (captured in `testdata/eflx/`). The SLG47910V has 140 logic RBBs, giving 560 LUTs and 560 FFs.
- The `FPGA_bitstream_MCU.bin` layout: 11,602 words, with the header at word 320.

**Not yet verified.** These follow the public reference repos. Reports are very welcome.

- Linux and Windows Go Configure installs. Discovery searches recursively, so the exact sub-path doesn't matter.
- Shrike-Fi: which USB-C port exposes the MicroPython REPL, and Wi-Fi OTA flashing.
- Shrike RP2350.
- The input pins and second output used in [tutorial 3](docs/tutorials/03-adder-on-real-pins.md) (GPIO0–2 and GPIO17). The onboard LED output is verified.

## Changelog

See [CHANGELOG.md](CHANGELOG.md).

## Contributing

Bug reports and pull requests are welcome, especially results from **Shrike-Fi**, **Shrike RP2350**, and **Linux or Windows** Go Configure installs. When you open an issue, include the output of `shrike doctor`.

## Development

```sh
make test race vet lint
make release            # cross-compiled binaries + checksums.txt in dist/
go test -race ./...     # runs without boards or Go Configure: every adapter has an interface and a fake
vhs docs/demo-cli.tape  # re-record the CLI demo (needs vhs, Go Configure and a board)
vhs docs/demo-tui.tape  # then the TUI demo and docs/screenshot-schematic.png
```

| Package | Responsibility |
|---|---|
| `internal/execx` | Cancellable subprocess runner with line streaming (and a fake for tests) |
| `internal/config` | `config.toml`, Go Configure discovery |
| `internal/doctor` | Dependency checks and OS install hints |
| `internal/setup` | The `shrike setup` planner (pure and fully tested) |
| `internal/project` | Scaffolding, `shrike.toml`, Verilog module parser |
| `internal/pcf` | `io_map.pcf` parser, SLG47910V pin database, `io_spec_in.txt` generator |
| `internal/sim` | iverilog/vvp runner, pure-Go VCD parser, Unicode waveform renderer |
| `internal/schematic` | yosys netlist → box-and-wire character diagram and text description; netlistsvg → themed SVG → PNG → Kitty, iTerm2, Sixel, chafa or half-blocks |
| `internal/toolchain` | Lint, synth and PnR pipeline; `FPGA_DATA` encoder; SRAM bitstream packer; utilization parsers |
| `internal/boards` | Board registry and pin maps, USB detection, mpremote/OTA flashing, firmware bootstrap |
| `internal/serial` | Non-blocking serial client |
| `internal/safety` | The OTP lock |
| `internal/tui` | Bubble Tea UI. It calls only the packages above, always through `tea.Cmd`s. |

Please keep the core free of UI code, keep `go test -race ./...` passing without hardware, and never add an OTP code path.

## License

MIT, see [LICENSE](LICENSE). Code ported from trholding/shrike-gen keeps its own MIT notice in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Renesas Go Configure is proprietary and is not included.

shrike-tui is an independent community project. It is not affiliated with or endorsed by Vicharak or Renesas. "Shrike" refers to Vicharak's boards, and "ForgeFPGA" and "Go Configure" are Renesas products.
