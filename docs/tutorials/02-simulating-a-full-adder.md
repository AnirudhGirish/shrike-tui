# 2. Simulating a full adder

**Goal:** build a circuit out of smaller modules, prove it correct with a testbench, and look at it as waveforms and as a schematic.
**Time:** 15 minutes. **No board needed.**

## The circuit

A **full adder** adds three bits, `a + b + cin`, and gives a two-bit answer: `sum` (the ones bit) and `cout` (the carry, or twos bit). It's the building block of every adder in every CPU.

It's made from two **half adders**, each of which adds just two bits, plus an OR gate.

```sh
shrike init adder --board shrike-lite --template adder
cd adder
shrike modules
```
```
  full_adder           ffpga/src/full_adder.v:3
  half_adder           ffpga/src/half_adder.v:3
  adder_top            ffpga/src/main.v:6  (top)
```

Three modules, one per file. The `(top)` marker shows the module that becomes the actual chip. In tutorial 3 it connects the adder to real pins.

## Read it bottom-up

`half_adder.v` is two logic gates:

```verilog
xor g_sum   (sum,   a, b);   // sum is 1 when exactly one input is 1
and g_carry (carry, a, b);   // carry is 1 when both are 1
```

`full_adder.v` uses two copies of it:

```verilog
half_adder ha0 (.a(a),  .b(b),   .sum(s1),  .carry(c1));
half_adder ha1 (.a(s1), .b(cin), .sum(sum), .carry(c2));
or g_cout (cout, c1, c2);
```

The first half adder adds `a + b`. The second adds that result to `cin`. If either step produced a carry, `cout` is 1.

## See it as a schematic

```sh
shrike schematic -m full_adder
```
```
   a ───────┐  ┌────────────────────┐                                    ┌────┐
   b ─────┐ └──┤a     ha0      carry├────────────────────────────────────┤ OR ├──── cout
 cin ───┐ └────┤b  half_adder    sum├──┐    ┌────────────────────┐  ┌────┤    │
        │      └────────────────────┘  └────┤a     ha1      carry├──┘    └────┘
        │                                ┌──┤b  half_adder    sum├────┐
        └────────────────────────────────┘  └────────────────────┘    └──────────── sum
```

That's the netlist yosys builds from your code, drawn in characters so it works in any terminal. Follow the wires: `a` and `b` go into the first half adder `ha0`. Its `sum` and `cin` go into `ha1`. Both carries meet at the OR gate, which gives `cout`. Where two wires cross without a join (`┼`), they aren't connected; corners and T-junctions (`┬ ┴ ├ ┤`) are joins.

Two other ways to look at the same circuit:

- `shrike schematic -m full_adder --text` lists it as expressions, which is handy for bigger designs:

  ```
  module full_adder
    in    a, b, cin
    out   cout, sum
    parts 2 half_adder, 1 or

  submodules
    ha0 : half_adder   a=a b=b  →  carry=c1 sum=s1
    ha1 : half_adder   a=s1 b=cin  →  carry=c2 sum=sum

  outputs
    cout = c1 | c2
    sum  = ha1.sum
  ```

- `shrike schematic -m full_adder -o` opens the full gate drawing (standard symbols, full resolution) in your image viewer or browser:

  ![Full adder schematic](../schematic-full-adder.png)

Try `-m half_adder` too: an AND gate and an XOR gate. In terminals that can show images (Kitty, Ghostty, iTerm2, WezTerm), plain `shrike schematic` draws the picture right in the terminal.

`--mode synth` shows the circuit after synthesis, mapped to the FPGA's basic gates. For anything bigger than a few gates that's too many parts to draw in characters, so shrike lists it as text instead.

## Prove it with the testbench

`tb/tb_main.v` tries all 8 possible inputs and checks each answer against plain arithmetic:

```verilog
for (i = 0; i < 8; i = i + 1) begin
  {a, b, cin} = i[2:0];
  #10;
  if ({cout, sum} !== a + b + cin) errors = errors + 1;
end
```

Run it, showing only the signals we care about:

```sh
shrike sim --signals a,b,cin,sum,cout
```
```
 a b cin | cout sum
 0 0  0  |   0   0
 0 0  1  |   0   1
 0 1  0  |   0   1
 0 1  1  |   1   0
 1 0  0  |   0   1
 1 0  1  |   1   0
 1 1  0  |   1   0
 1 1  1  |   1   1
PASS: all 8 rows correct

waveforms (tb_main.vcd, 0 – 80 ns):
     ╷0 ns   ╷10 ns  ╷20 ns   ╷30 ns  ╷40 ns  ╷50 ns   ╷60 ns  ╷70 ns  ╷80 ns
a    ▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁╱▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔
b    ▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁╱▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔╲▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁╱▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔
cin  ▁▁▁▁▁▁▁▁▁╱▔▔▔▔▔▔▔╲▁▁▁▁▁▁▁╱▔▔▔▔▔▔▔▔╲▁▁▁▁▁▁▁╱▔▔▔▔▔▔▔╲▁▁▁▁▁▁▁▁╱▔▔▔▔▔▔▔
sum  ▁▁▁▁▁▁▁▁▁╱▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔╲▁▁▁▁▁▁▁▁╱▔▔▔▔▔▔▔╲▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁╱▔▔▔▔▔▔▔
cout ▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁╱▔▔▔▔▔▔▔▔╲▁▁▁▁▁▁▁╱▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔
```

Read the waveform left to right as time, using the ruler on top: every 10 ns the testbench moves to the next input, so `a`, `b` and `cin` count from 000 to 111, and `sum` and `cout` follow. `╱` and `╲` mark rising and falling edges. Leave out `--signals` and you also see the wires inside the module (`dut.s1`, `dut.c1`, `dut.c2`). That's how you debug a circuit you can't put a probe on. A wire that has several names, like `a`, `dut.a` and `ha0.a` (the same wire seen from each module), is shown once.

## Catch a bug

Break the design on purpose. In `ffpga/src/full_adder.v`, change the OR gate to an AND:

```verilog
and g_cout (cout, c1, c2);   // wrong!
```

Run the simulation again:

```sh
shrike sim --no-wave
```
```
 0 1  1  |   0   0
 ...
 1 1  1  |   0   1
FAIL: 4 rows wrong
error: simulation reported FAIL/ERROR
```

The testbench catches it, and `shrike sim` exits with an error, so you'd notice even in a script. Look at the bad rows: `cout` is wrong exactly when one of the two half adders produced a carry. Why can `c1` and `c2` never both be 1?

<details><summary>Answer</summary>

`c1` is 1 only when `a = b = 1`. Then `s1 = 0`, so the second half adder adds `0 + cin` and can't carry. That's why an OR gate is enough and an AND gate is always 0.
</details>

Change it back to `or` before moving on.

## The same in the TUI

Run `shrike`, then:

- press `s` to simulate;
- press `3` for the waveforms. The `value` column shows every signal at the cursor. Move the cursor with `h`/`l`, pick a signal with `j`/`k`, and press `]` to jump straight to that signal's next change (`[` for the previous one, `}` for the next change on any signal). The line under the waveforms describes the selected signal, for example how many times `cout` rises. Press `/` and type `c` to show only the carry wires. To measure, press `m` on one change and `m` again on another: the line under the waves shows the time between markers A and B;
- press `2`, pick a module with the arrow keys, and press `d` to draw it. Press `t` to switch between the diagram, the text list and a picture, `H`/`J`/`K`/`L` to scroll a large diagram, and `o` to open the full drawing in your image viewer.

Next: **[3. The adder on real pins](03-adder-on-real-pins.md)**
