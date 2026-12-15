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

![Full adder schematic](../schematic-full-adder.png)

That's the netlist yosys builds from your code, drawn with standard gate symbols. Try `-m half_adder` too, and add `--mode synth` to see it after synthesis, when it has been mapped to the FPGA's lookup tables. In terminals that can't show images, add `-o` to open it in your browser.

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

a    ▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔
b    ▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔
cin  ▁▁▁▁▁▁▁▁▔▔▔▔▔▔▔▁▁▁▁▁▁▁▁▔▔▔▔▔▔▔▁▁▁▁▁▁▁▁▔▔▔▔▔▔▔▁▁▁▁▁▁▁▁▔▔▔▔▔▔▔
sum  ▁▁▁▁▁▁▁▁▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▁▁▁▁▁▁▁▔▔▔▔▔▔▔▔▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▔▔▔▔▔▔▔
cout ▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▔▔▔▔▔▔▔▁▁▁▁▁▁▁▁▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔
```

Read the waveform left to right as time: `a`, `b` and `cin` count from 000 to 111, and `sum` and `cout` follow. Leave out `--signals` and you also see the wires inside the module (`dut.s1`, `ha0.carry`, ...). That's how you debug a circuit you can't put a probe on.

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
- press `3` for the waveforms, then move the cursor with `h`/`l` and read every signal's value at that moment in the bottom line;
- press `2`, pick a module with the arrow keys, and press `d` to draw it.

Next: **[3. The adder on real pins](03-adder-on-real-pins.md)**
