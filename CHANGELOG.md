# Changelog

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
