# Third-party notices

## trholding/shrike-gen

Portions of `internal/pcf` (SLG47910V pin database, io_spec_in.txt generator),
`internal/toolchain` (eda-placer FPGA_DATA argument encoding, synthesis script,
SRAM bitstream packing) are Go ports of Python code from
https://github.com/trholding/shrike-gen, distributed under the MIT License:

```
MIT License

Copyright (c) 2026 Vulcan

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## vicharak-in/shrike

The `blink` template follows the structure of `examples/led_blink/ffpga/src/main.v`
from https://github.com/vicharak-in/shrike. Board pinouts, firmware asset names
and the `shrike.flash()` flow are taken from that project's documentation.

## Renesas Go Configure Software Hub

Proprietary; not bundled. shrike-tui only invokes a locally installed copy.
