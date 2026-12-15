# Tutorials

Short, hands-on guides. Each one builds on the previous, and every command and output shown was run on a real Shrike Lite.

| # | Tutorial | You will learn | Needs a board |
|---|---|---|---|
| 1 | [Your first blink](01-first-blink.md) | The whole loop: project → simulate → build → flash | Yes |
| 2 | [Simulating a full adder](02-simulating-a-full-adder.md) | Modules, testbenches, waveforms, schematics, catching a bug | No |
| 3 | [The adder on real pins](03-adder-on-real-pins.md) | `io_map.pcf`, inputs and outputs, wiring, testing on hardware | Yes, plus jumper wires |
| 4 | [Talking to the board](04-talking-to-the-board.md) | The MicroPython console, loading bitstreams by hand, keeping a design across power-ups | Yes |

Before you start, install shrike and its tools:

```sh
curl -fsSL https://raw.githubusercontent.com/AnirudhGirish/shrike-tui/main/install.sh | sh
```

Every tutorial works from the command line. Everything also works from the terminal UI: run `shrike` inside a project folder and press `?` for the keys.
