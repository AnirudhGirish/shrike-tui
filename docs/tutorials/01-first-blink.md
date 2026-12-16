# 1. Your first blink

**Goal:** make the FPGA's onboard LED blink, and understand each step that got it there.
**Time:** about 10 minutes, once setup is done.
**You need:** a Shrike Lite and a USB-C cable that carries data, not just charge.

## Get ready

Run the one-time setup if you haven't yet:

```sh
shrike setup
```

It should end with `0 missing`. If it lists anything as missing, follow what it says and run it again. Plug in the board and check that shrike sees it:

```sh
shrike ports
```
```
/dev/cu.usbmodem2101 — Shrike Lite (MicroPython)  [2E8A:0005]
```

The port name differs by computer: `COM3` on Windows, or `/dev/ttyACM0` on Linux.

## 1. Create the project

```sh
shrike init blinky --board shrike-lite --template blink
cd blinky
```

That creates five files:

```
blinky/
├── shrike.toml        # project name, board, top module, testbench
├── io_map.pcf         # which design signal goes to which FPGA pin
├── ffpga/src/main.v   # your design (everything in ffpga/src is synthesized)
└── tb/tb_main.v       # testbench, used only in simulation
```

plus a `.gitignore`.

## 2. Read the design

Open `ffpga/src/main.v`. The core of it is a counter:

```verilog
parameter integer HALF_PERIOD = 50_000_000  // 50 MHz osc -> 1 Hz toggle

always @(posedge clk) begin
  if (counter == HALF_PERIOD - 1) begin
    counter    <= 32'd0;
    LED_status <= ~LED_status;
  end else begin
    counter <= counter + 1'b1;
  end
end
```

The FPGA's internal oscillator runs at 50 MHz, so `clk` ticks 50 million times a second. The counter counts 50 million ticks, which is exactly one second, then flips the LED and starts again. The LED is on for one second, off for one second.

Two more lines matter on real hardware:

```verilog
assign LED_en = 1'b1;   // enable the GPIO16 output driver
assign clk_en = 1'b1;   // keep the internal oscillator running
```

On the SLG47910V, an output pin only drives when its *output enable* is 1, and the oscillator only runs when it's enabled. Forget either line and the LED never lights.

### See it as a circuit

```sh
shrike schematic
```
```
 clk ───┐  ┌──────────────────┐
        │  │← LED_status  NOT ├──────┐        ┌────────────────────┐
        │  └──────────────────┘      │        │0 ← LED_status      │
        │                            └────────┤1               MUX ├──┐      ┌──────────────┐
        └──────────────────────────────┐   ┌──┤S                   │  └──────┤D  LED_status ├──── LED
           ┌──────────────────────┐    │   │  └────────────────────┘      ┌──┤>     DFF     │
           │← counter      EQ ==  ├────┼───┤                              │  └──────────────┘
           │← 49_999_999  32 bits │    └───┼──────────────────────────────┤
           └──────────────────────┘        │  ┌───────────────┐           │  ┌───────────┐
                                         ┌─┼──┤0        MUX   │         ┌─┼──┤D  counter │
           ┌───────────────────┐         │ │  │1 ← 0  32 bits ├─────────┘ └──┤>    DFF   │
           │← counter   ADD +  ├─────────┘ └──┤S              │              │   32 bits │
           │← 1        32 bits │              └───────────────┘              └───────────┘
           └───────────────────┘
```

This is the circuit yosys builds from your Verilog. Read it from the right:

- **`counter`** is a 32-bit register (a `DFF` box, 32 flip-flops). On every rising edge of `clk` it loads whatever arrives at `D`.
- That comes from a **MUX** (a switch): when its select input `S` is 1 it passes `0`, otherwise `counter + 1` from the **ADD** box. That's the `if`/`else` in the Verilog.
- `S` comes from **EQ**, which checks `counter == 49_999_999`.
- The same `S` drives the other MUX, which flips **`LED_status`** (through the `NOT` box) once a second. `LED_status` drives the `LED` output.

`← counter` on an input means the value comes from the `counter` register; that wire isn't drawn because it would loop all the way back. Run `shrike schematic -o` to see the full drawing in your image viewer.

## 3. See how signals reach pins

Open `io_map.pcf`:

```
set_io clk     CLK         # internal 50 MHz oscillator clock
set_io clk_en  OSC_EN      # oscillator enable (tie high in RTL)
set_io LED     PIN_7       # GPIO16 output (onboard FPGA LED)
set_io LED_en  PIN_7_OE    # GPIO16 output enable
```

Each line connects a port of your top module to something physical. `PIN_7` is the package pin wired to the onboard LED, and `PIN_7_OE` is its output enable. Run `shrike pins` to list every pin you can use, and the ones reserved for talking to the RP2040.

## 4. Simulate it

```sh
shrike sim
```
```
PASS: LED toggled 9 times
...
                      ╷0 ns           ╷200 ns          ╷400 ns          ╷600 ns         ╷800 ns
LED                   ▁▁▁▁▁▁╱▔▔▔▔▔▔╲▁▁▁▁▁▁╱▔▔▔▔▔╲▁▁▁▁▁▁╱▔▔▔▔▔▔╲▁▁▁▁▁╱▔▔▔▔▔▔╲▁▁▁▁▁▁╱▔▔▔▔▔╲
clk                   ▁▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞▞
toggles[31:0]         ╳ 0     ╳ 1    ╳ 2   ╳ 3    ╳ 4    ╳ 5   ╳ 6    ╳ 7    ╳ 8   ╳ 9
```

Simulating 50 million clock cycles would be slow, so the testbench (`tb/tb_main.v`) overrides the parameter:

```verilog
blink #(.HALF_PERIOD(4)) dut (...);
```

Now the LED toggles every 4 cycles, and you can see it in the waveform: `LED` rises and falls (`╱` `╲`) every 80 ns, and `toggles` counts up underneath. `clk` changes faster than one column of text can show, so it's drawn as `▞`; in the TUI's Waveforms tab, press `+` to zoom in and it becomes a square wave. The testbench counts the toggles and prints `PASS` or `FAIL`. This is the habit to build: **prove a design in simulation before you spend time building it.**

## 5. Build the bitstream

```sh
shrike build
```

This runs Renesas Go Configure's toolchain: lint (verilator), synthesis (yosys), then place & route (eda-placer). It takes about 45 seconds. The end looks like this:

```
utilization (eda-placer PNR_RESOURCE.log):
  LUT   [█░░░░░░░░░░░░░░░░░░░]    38 / 560 (6.8%)
  DFF   [█░░░░░░░░░░░░░░░░░░░]    33 / 560 (5.9%)
  BRAM  [░░░░░░░░░░░░░░░░░░░░]     0 / 32 kb (0.0%)
  Fmax  99.92 MHz
bitstream: .../blinky/ffpga/build/bitstream/FPGA_bitstream_MCU.bin
```

- **DFF 33:** the 32-bit counter plus the LED register: one flip-flop per bit.
- **LUT 38:** the logic that compares and increments the counter.
- **Fmax 99.92 MHz:** the design would still work with a clock this fast. We run it at 50 MHz, so there's plenty of margin.

## 6. Flash it

```sh
shrike flash
```
```
[shrike_flash] FPGA programming done.
done — the FPGA LED (GPIO16) should now follow your design
```

The LED blinks: one second on, one second off.

shrike copied the bitstream to the RP2040's flash and told the RP2040 to load it into the FPGA. The FPGA keeps its configuration in **SRAM**, which forgets everything when power is lost. Unplug the board and your blink is gone (tutorial 4 covers keeping it). That's deliberate: SRAM can be rewritten as often as you like, so you can't damage anything by experimenting.

## 7. Make it yours

Change the speed. In `ffpga/src/main.v`, set:

```verilog
parameter integer HALF_PERIOD = 12_500_000  // 0.25 s on, 0.25 s off
```

then rebuild and reflash:

```sh
shrike build && shrike flash
```

**Try next:** a half period of `5_000_000` gives a fast flicker. What value would make it blink exactly 3 times a second?

<details><summary>Answer</summary>

3 blinks a second means 3 on/off cycles, so 6 toggles a second. 50,000,000 / 6 ≈ `8_333_333`.
</details>

## The same in the TUI

Run `shrike` inside `blinky/`. Press `s` to simulate, `3` to see the waveforms, `2` then `d` to draw the circuit, `b` to build and `f` to flash. Press `e` to edit the selected file in your editor.

Next: **[2. Simulating a full adder](02-simulating-a-full-adder.md)**
