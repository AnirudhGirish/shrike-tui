# shrike-tui

An all-in-one CLI and terminal UI for the **Vicharak Shrike** MCU + FPGA boards: **Shrike Lite** (RP2040), **Shrike-Fi** (ESP32-S3) and **Shrike** (RP2350). All three are built around the **Renesas ForgeFPGA SLG47910V**: 1,120 LUTs, 1,120 DFFs, 32 kb BRAM and a 50 MHz oscillator.

`shrike` takes you from a fresh machine to a configured FPGA without opening a GUI:

```
doctor → init → sim → schematic → build → flash → monitor
```

> **Safety:** shrike only generates and flashes the **volatile SRAM** bitstream (`FPGA_bitstream_MCU.bin`), which the MCU loads over SPI at boot. It never programs the SLG47910V's one-time programmable (OTP) memory. No flag, config key or code path does that. Any file or argument that looks like OTP is rejected, and a unit test scans the source to keep it that way.

## Install

One command installs `shrike`, puts it on your `PATH` and runs `shrike setup`:

```sh
curl -fsSL https://raw.githubusercontent.com/AnirudhGirish/shrike-tui/main/install.sh | sh
```

From a source checkout (needs Go 1.25+), `./install.sh` builds and installs the same way. Arguments go to `shrike setup` (for example `./install.sh --yes`).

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
shrike schematic --module blink                       # 3. IEEE gate diagram in the terminal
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
| `shrike sim [--tb FILE] [--top MOD]` | Compile and run the testbench, then print Unicode waveforms |
| `shrike wave FILE.vcd [--signals a,b]` | Render any VCD file in the terminal |
| `shrike schematic [-m MOD] [--mode rtl\|synth] [-o]` | Draw a schematic using Kitty, iTerm2, Sixel, chafa or text blocks. `-o` opens the SVG instead. |
| `shrike build [--dry-run] [--skip-lint] [-j N]` | Run the full build flow and print LUT/DFF/BRAM gauges |
| `shrike flash [--persist] [--port P] [--ota URL]` | Load the SRAM bitstream over USB, or over Wi-Fi on Shrike-Fi |
| `shrike monitor [--port P] [--baud N]` | Open a serial console |
| `shrike ports` | List detected boards, their USB roles and any bootloader drives |
| `shrike firmware [--board B] [--file F] [--probe]` | Install Vicharak MicroPython from the latest GitHub release |
| `shrike ota-receiver [-o FILE]` | Write the Shrike-Fi Wi-Fi OTA receiver script |

## The TUI

```
 shrike-tui  Shrike Lite ● cu.usbmodem101  top adder_top     LUT ▕██░░░░░░▏ 51/560  DFF ▕█░░░░░░░▏ 34/560  BRAM ▕░░░░░░░░▏ 0/32kb
 1 Workspace  2 Schematic  3 Waveforms  4 Serial  5 Doctor
┌ Files ─────────────────┐┌ Output ──────────────────────────────────────────────────────────┐
│› ffpga/src/main.v      ││$ iverilog -g2012 -Wall -o sim_build/tb.vvp -s tb_main …          │
│  ffpga/src/full_adder.v││ a b cin | cout sum                                               │
│  io_map.pcf            ││ 0 0  0  |   0   0                                                │
└────────────────────────┘│PASS: all 8 rows correct                                          │
┌ Modules ───────────────┐│✓ simulation done in 0.4s                                         │
│  full_adder            │└──────────────────────────────────────────────────────────────────┘
│  half_adder            │┌ Quick actions ───────────────────────────────────────────────────┐
│› ★ adder_top           ││s simulate   d schematic   b build   f flash   e edit   P persist │
└────────────────────────┘└──────────────────────────────────────────────────────────────────┘
```

| Key | Action |
|---|---|
| `1`–`5` | Switch between Workspace, Schematic, Waveforms, Serial and Doctor |
| `e` | Edit the selected file in `$EDITOR` (nvim, vim, nano or `code --wait`). The file tree, module list and schematic refresh when you exit. |
| `s` / `d` / `b` / `f` | Simulate, draw schematic, build, flash |
| `P` | Toggle persist: also write `main.py` so the bitstream reloads at power-up |
| `o` | Open the current schematic SVG in your browser for unlimited zoom |
| `x` / `esc` | Cancel the running job. The whole child process group is killed. |
| `?` | Help |
| `q` | Quit. Running jobs are cancelled and serial ports closed. |

Each tab adds its own keys:

- **Schematic:** `v` switches between the RTL and synthesized views, `+`/`-` zoom, `r` regenerates.
- **Waveforms:** `h`/`l` move the cursor, `H`/`L` pan, `+`/`-` zoom, `0` fits the whole trace, `g` opens GTKWave or Surfer.
- **Serial:** `c` connects, `[`/`]` change the baud rate, `i` types into the input line. Inside the input, `ctrl+c` sends an interrupt to MicroPython.
- **Doctor:** `r` re-checks, `g` sets the Go Configure path, `w` installs firmware, `p` probes the board.

**Schematics in the terminal.** The CLI (`shrike schematic`) prints true graphics using Kitty, iTerm2 or Sixel when your terminal supports it, and falls back to chafa or truecolor half-blocks otherwise. Graphics escape codes can't live inside a cell-based layout, so the TUI pane always uses chafa or half-blocks. Press `o` for the crisp vector version. Rendered schematics are cached in `ffpga/build/schematic/`, keyed by a hash of your sources, module, mode, theme and zoom.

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
```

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

- `setup`, `doctor`, `init`, `sim`, `schematic`, `build`, `flash` over USB, and `monitor`. A blink design was built, flashed and seen running on the board.
- Go Configure discovery at `/Applications/Go Configure Software Hub.app`, including setting `VERILATOR_ROOT` for its bundled verilator.
- eda-placer's real `PNR_RESOURCE.log` and `PNR_TIMING.log` formats (captured in `testdata/eflx/`). The SLG47910V has 140 logic RBBs, giving 560 LUTs and 560 FFs.
- The `FPGA_bitstream_MCU.bin` layout: 11,602 words, with the header at word 320.

**Not yet verified.** These follow the public reference repos. Reports are very welcome.

- Linux and Windows Go Configure installs. Discovery searches recursively, so the exact sub-path doesn't matter.
- Shrike-Fi: which USB-C port exposes the MicroPython REPL, and Wi-Fi OTA flashing.
- Shrike RP2350.

## Development

```sh
make test race vet lint
make release            # cross-compiled binaries + checksums.txt in dist/
go test -race ./...     # runs without boards or Go Configure: every adapter has an interface and a fake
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
| `internal/schematic` | yosys → netlistsvg → themed SVG → PNG → Kitty, iTerm2, Sixel, chafa or half-blocks |
| `internal/toolchain` | Lint, synth and PnR pipeline; `FPGA_DATA` encoder; SRAM bitstream packer; utilization parsers |
| `internal/boards` | Board registry and pin maps, USB detection, mpremote/OTA flashing, firmware bootstrap |
| `internal/serial` | Non-blocking serial client |
| `internal/safety` | The OTP lock |
| `internal/tui` | Bubble Tea UI. It calls only the packages above, always through `tea.Cmd`s. |

Contributions to the Vicharak Shrike community are welcome. Please keep the core free of UI code, keep `go test -race ./...` passing without hardware, and never add an OTP code path.

## License

MIT, see [LICENSE](LICENSE). Code ported from trholding/shrike-gen keeps its own MIT notice in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Renesas Go Configure is proprietary and is not included.
