# 3. The adder on real pins

**Goal:** run the full adder from tutorial 2 on the FPGA, with the inputs set by jumper wires and the output on the LED.
**Time:** 15 minutes. **You need:** the `adder` project from tutorial 2, a Shrike Lite, and 3 jumper wires (4 if you want to see `cout`).

> **Status:** the onboard LED output (`PIN_7`) has been verified on hardware. The input pins used here (GPIO0–2) and the `cout` pin (GPIO17) follow Vicharak's pinout but have not been tested on a board by this project yet. If something behaves differently, please [open an issue](https://github.com/AnirudhGirish/shrike-tui/issues/new?template=hardware_report.md).

## How the top module connects to pins

`ffpga/src/main.v` wraps the adder for real hardware:

```verilog
(* top *) module adder_top (
  (* iopad_external_pin *) input  a,
  (* iopad_external_pin *) input  b,
  (* iopad_external_pin *) input  cin,
  (* iopad_external_pin *) output sum,
  (* iopad_external_pin *) output sum_en,
  (* iopad_external_pin *) output cout,
  (* iopad_external_pin *) output cout_en
);
  assign sum_en  = 1'b1;
  assign cout_en = 1'b1;
  full_adder fa (.a(a), .b(b), .cin(cin), .sum(sum), .cout(cout));
endmodule
```

Every port marked `iopad_external_pin` must appear in `io_map.pcf`:

```
set_io a        PIN_13_IN   # GPIO0 input
set_io b        PIN_14_IN   # GPIO1 input
set_io cin      PIN_15_IN   # GPIO2 input
set_io sum      PIN_7       # GPIO16 (onboard LED)
set_io sum_en   PIN_7_OE
set_io cout     PIN_8       # GPIO17
set_io cout_en  PIN_8_OE
```

Each GPIO has three faces:

| Assignment | Direction | Meaning |
|---|---|---|
| `PIN_N_IN` | into your design | the level on the pin, read as 0 or 1 |
| `PIN_N` | out of your design | the level to drive |
| `PIN_N_OE` | out of your design | 1 to actually drive the pin; 0 to leave it floating |

So `sum` drives the onboard LED: **LED on means `sum = 1`.**

Run `shrike pins` to see every usable pin. Avoid the ones marked `RESERVED`: they're wired to the RP2040 and used to load your bitstream.

## Build and flash

```sh
shrike build && shrike flash
```

The whole adder uses **1 LUT** in the build report. A lookup table can compute any function of its inputs, so the tools fit both outputs (`sum` and `cout`, each a function of the same 3 inputs) into a single 6-input LUT, which can be split into two smaller ones.

## Wire it up

Find **GPIO0**, **GPIO1**, **GPIO2** and **GPIO17** on [Vicharak's Shrike Lite pinout](https://vicharak-in.github.io/shrike/shrike_pinouts.html).

> **Safety:** every pin is **3.3 V only**. Connect inputs to **3V3** or **GND**, never to 5 V or VBUS. Never connect an *output* pin (GPIO16 or GPIO17) straight to 3V3 or GND: that shorts the output driver.

For each input, run a jumper from the pin to **3V3** for a 1, or to **GND** for a 0. Don't leave an input unconnected: a floating input reads randomly.

| a (GPIO0) | b (GPIO1) | cin (GPIO2) | LED (sum) | cout |
|---|---|---|---|---|
| GND | GND | GND | off | 0 |
| 3V3 | GND | GND | **on** | 0 |
| 3V3 | 3V3 | GND | off | 1 |
| 3V3 | 3V3 | 3V3 | **on** | 1 |

Work through the rows. The LED should match the `sum` column of the simulation in tutorial 2. You're looking at the same truth table, now in silicon.

To see `cout`, connect an LED from GPIO17 to GND through a 330 Ω resistor (long leg toward GPIO17), or measure GPIO17 with a multimeter: about 3.3 V means 1, 0 V means 0.

## Make it yours

Move `cout` onto a different pin: pick a free one from `shrike pins`, change both `cout` lines in `io_map.pcf`, then rebuild and reflash. You don't need to touch the Verilog. That's the point of keeping pins in a separate file.

Next: **[4. Talking to the board](04-talking-to-the-board.md)**
