# 4. Talking to the board

**Goal:** use the board's MicroPython console, load bitstreams by hand, and make a design survive a power cycle.
**Time:** 10 minutes. **You need:** a Shrike Lite and a project you've already built, such as `blinky` from tutorial 1.

## Two chips, one board

The Shrike Lite has two processors:

- the **RP2040** microcontroller, running Vicharak's MicroPython. It's what your computer talks to over USB.
- the **SLG47910V FPGA**, which runs your Verilog. The RP2040 loads the bitstream into it over SPI.

`shrike flash` is a shortcut for two things you can also do by hand: copy the `.bin` file onto the RP2040, then tell it to load the FPGA.

## Open the console

```sh
shrike monitor --stop
```
```
connected to /dev/cu.usbmodem2101 @ 115200 baud — Ctrl+C to exit
Traceback (most recent call last):
  File "<stdin>", line 1, in <module>
KeyboardInterrupt:
>>>
```

At power-up the RP2040 runs `main.py`, and the factory `main.py` never finishes: it loads the demo bitstream and then loops forever, blinking the RP2040's own pins. While a program runs, the console can't take commands. `--stop` sends Ctrl+C to the board, which stops the program (that's the `KeyboardInterrupt`) and leaves you at the `>>>` prompt. Without `--stop` you'd see nothing.

You're now typing Python **on the board**:

```python
>>> import os
>>> os.listdir()
['blink_all.bin', 'main.py', 'FPGA_bitstream_MCU.bin']
```

`FPGA_bitstream_MCU.bin` is the bitstream `shrike flash` copied over. `blink_all.bin` and `main.py` are Vicharak's factory demo. Read the demo's startup script:

```python
>>> print(open("main.py").read())
```
```python
...
shrike.reset()
shrike.flash("blink_all.bin")

while True:
    ...
```

## Load a bitstream by hand

```python
>>> import shrike
>>> shrike.flash("blink_all.bin")
[shrike_flash] FPGA programming done.
```

The LED switches to the factory demo. Switch back to your design:

```python
>>> shrike.flash("FPGA_bitstream_MCU.bin")
```

Press **Ctrl+C** to leave the monitor. Only one program can use the serial port at a time, so close the monitor before running `shrike flash`.

## Keep your design across power cycles

The FPGA forgets its bitstream when it loses power. At every power-up the RP2040 runs `main.py`, and that's what decides which design gets loaded. The factory `main.py` loads the demo.

`shrike flash --persist` replaces `main.py` with one that loads your bitstream. **Save the factory one first** if you might want it back: print it as above, copy the text into a file on your computer, then exit the monitor and run:

```sh
shrike flash --persist
```

Unplug the board and plug it back in: your design starts on its own.

To go back to the factory demo, open `shrike monitor --stop` and write the saved text back:

```python
>>> f = open("main.py", "w"); f.write("""<paste the saved text here>"""); f.close()
```

> **What can't go wrong:** shrike only ever writes the FPGA's SRAM and files on the RP2040. Both can be rewritten without limit. It never programs the FPGA's one-time-programmable (OTP) memory, which can be written only once. A buggy design is always one `shrike flash` away from being replaced.

## If the board stops answering

- **`shrike ports` finds nothing:** try a different cable (many USB-C cables are charge-only) or a different port.
- **No `>>>` prompt in the monitor:** a program is running on the board. Reconnect with `shrike monitor --stop`.
- **"could not enter raw repl":** another program has the port open. Close `shrike monitor`, Thonny or any other serial terminal.
- **MicroPython itself is missing or broken:** hold **BOOT**, plug in USB-C, release **BOOT**, then run `shrike firmware --board shrike-lite`. That reinstalls Vicharak's MicroPython. It may erase the files on the board, so keep copies of anything you need, including the factory `main.py` and `blink_all.bin`.
- Run `shrike doctor` and include its output if you [report a problem](https://github.com/AnirudhGirish/shrike-tui/issues/new?template=bug_report.md).

## Where to go from here

- Vicharak's [examples](https://github.com/vicharak-in/shrike/tree/main/examples) have more designs to bring into a shrike project. Copy the `.v` files into `ffpga/src/` and adapt `io_map.pcf`.
- The [Shrike documentation](https://vicharak-in.github.io/shrike/) covers the hardware in depth.
