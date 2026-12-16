# Changelog

## v0.1.4

- **Start-up screen.** `shrike` opens on a title screen: one small circuit animated three ways (its Verilog typing in, its waveform, its schematic with live wires), and a loading bar that ticks off the project, the toolchain and the board as they load underneath (about 3 s). Then "Press Enter to start" waits while the animations keep looping; `q` quits. Turn it off in settings (`,`) or with `splash = "off"` under `[ui]`.

## v0.1.3

v0.1.2 was tagged but its release build never ran (GitHub had no macOS runner available); its changes ship here too.


- **Readable schematics in any terminal.** The TUI's Schematic tab and `shrike schematic` now draw the circuit as a box-and-wire diagram in box-drawing characters, with labelled gates, registers and submodules. `t` cycles diagram → text → picture. The text view (`--text`) lists registers, logic and outputs as Verilog-like expressions. `o` still opens the full SVG in your image viewer. Before this, terminals without image support (such as macOS Terminal) showed an unreadable block picture.
- **Clearer waveforms.**
  - Signals are grouped by module, and each wire is listed once instead of under every hierarchical name (the full adder's 25 rows become 10). `a` shows them all.
  - A value column shows every signal at the cursor, and `[`/`]` jump to the selected signal's previous or next change.
  - The ruler shows real time units (`10 ns`, `20 ns`) at round steps, and `╱`/`╲` mark edges.
  - `▞` marks a signal that changes faster than one column can show (a clock used to alias into a flat line). Columns past the end of the dump are blank.
  - Integers are shown in decimal, and `r` cycles hex, decimal and binary. `x` and `z` are coloured.
- **Waveforms tab, round two.**
  - The info line describes the selected signal over the whole run: edges, period and frequency for a signal that repeats, time spent high, changes on a bus, and how long it was unknown.
  - Markers: `m` adds one at the cursor (A, B, C, up to 26). A line under the waves shows each gap with its frequency, the first-to-last span and the cursor's offset. `'`/`"` jump between markers; `u` removes the last, `M` the nearest, `C` all. Markers survive a re-simulation.
  - `{`/`}` jump to the next change on any signal. `Home`/`End` go to the start and end.
  - `/` filters signals by name as you type.
  - `z` hides the `$display` panel. That panel now takes only the height its text needs.
  - The tab opens on the first signal that changes, and keeps it selected when you re-simulate.
- **Settings panel (`,`).** Number format, row spacing, names, `$display` panel, external viewer, the first schematic view, picture theme, default board, serial baud and load-on-power-up. Changes apply at once and are saved to `config.toml` (new `[waves]` section, `schematic.view`).
- **Notifications.** Feedback from a key press now shows in the bottom line on every tab for a few seconds. Before, it went only to the Workspace output, so on other tabs a key could seem to do nothing.
- **Workspace.**
  - Modules open into a dropdown (`enter`): file and line, ports with direction and width, parameters, submodules, where the module is used, and its logic (always blocks, assigns, gates). Shrike's `(* iopad_external_pin *)` port attributes are understood.
  - `v` previews a file (or a module at its line) with Verilog highlighting.
  - `j`/`k` flow from Files into Modules and back.
  - `e` opens the editor at a module's line.
  - Quick actions show the last simulation, build and flash.
- The help screen (`?`) is laid out in two columns, scrolls on short terminals, and lists each tab's keys. Settings scroll too. Terminals smaller than 60×16 get a "please enlarge" notice instead of a broken layout. An empty Workspace shows where to start.
- Fixed: after visiting the Schematic tab, the arrow keys in the Workspace moved an invisible cursor in Modules instead of the file list.
- Fixed: `p` (probe) in the Doctor tab failed with "exit status 1" while the Serial tab was connected. Probe, flash and firmware install now pause the serial monitor and reconnect it afterwards. A probe failure now shows mpremote's reason (port in use, board not answering, …), and a missing `shrike` module is reported as such.
- Fixed: `g` in the Waveforms tab seemed to do nothing when no external viewer was installed. It now says so and gives the install command (`brew install surfer`).
- Fixed: `[` jumped to the start of the run and `]` did nothing on a signal that never changes. A signal's starting value no longer counts as a change, and the reason is shown.
- Fixed: zoom, pan and jumps in the Waveforms tab now act on the visible time scale. The fitted view used to be recomputed on a copy of the screen state and lost.
- Tutorials 1 and 2 walk through the blink and full-adder circuits using the new diagram. The README and TUI demo show it too.

## v0.1.2

- **Tutorials** in [`docs/tutorials`](docs/tutorials/README.md): first blink, simulating a full adder, the adder on real pins, talking to the board.
- `shrike monitor --stop` interrupts a running program (such as the factory `main.py` loop) so the `>>>` prompt appears. Without it, the console stays silent after a power-up.

## v0.1.1

- README with recorded demos, feature overview and board support table.
- TUI: Doctor setup panel no longer garbled; help keys aligned.
- Utilization is shown against 560 LUTs / 560 FFs everywhere, matching eda-placer's own report.
- Logs show `mpremote …` and `~/…` instead of full paths.
- `shrike sim --signals a,b,sum` shows only the named waveforms.
- Templates declare `` `timescale ``, so simulation runs without warnings.

## v0.1.0

First release.

- `shrike setup` and the one-line installer: tools, Rosetta 2, Go Configure discovery, board firmware.
- `init`, `sim`, `wave`, `schematic`, `build`, `flash`, `monitor`, `ports`, `firmware`, `doctor`, and the terminal UI.
- Builds with Renesas Go Configure (verified on macOS with a Shrike Lite).
- Only volatile SRAM bitstreams are ever written; OTP is never touched.
