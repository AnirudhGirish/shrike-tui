// Package pcf parses io_map.pcf constraint files and generates the
// io_spec_in.txt consumed by Renesas eda-placer for the SLG47910V.
//
// The pin database, canonical IOB ordering and io_spec text format are a Go
// port of shrike_gen/gen_io_spec.py from https://github.com/trholding/shrike-gen
// (MIT License, Copyright (c) 2026 Vulcan). See THIRD_PARTY_NOTICES.md.
package pcf

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// PortType is the eda-placer IOB port direction.
type PortType string

const (
	Output PortType = "Output"
	Input  PortType = "Input"
)

// Port identifies one physical IOB sub-port on the SLG47910V.
type Port struct {
	X, Y  int
	Type  PortType
	Index int
}

// Assign is the pin assignment database: assignment key -> physical port.
var Assign = map[string]Port{
	// GPIO output values (Output0)
	"PIN_1": {31, 25, Output, 0}, "PIN_2": {31, 24, Output, 0}, "PIN_3": {31, 23, Output, 0},
	"PIN_4": {31, 22, Output, 0}, "PIN_5": {31, 9, Output, 0}, "PIN_6": {31, 8, Output, 0},
	"PIN_7": {31, 6, Output, 0}, "PIN_8": {31, 5, Output, 0}, "PIN_9": {31, 4, Output, 0},
	"PIN_13": {0, 6, Output, 0}, "PIN_14": {0, 7, Output, 0}, "PIN_15": {0, 8, Output, 0},
	"PIN_16": {0, 9, Output, 0}, "PIN_17": {0, 10, Output, 0}, "PIN_18": {0, 22, Output, 0},
	"PIN_19": {0, 23, Output, 0}, "PIN_20": {0, 24, Output, 0}, "PIN_23": {31, 27, Output, 0},
	"PIN_24": {31, 26, Output, 0},
	// GPIO output-enable (Output1)
	"PIN_1_OE": {31, 25, Output, 1}, "PIN_2_OE": {31, 24, Output, 1}, "PIN_3_OE": {31, 23, Output, 1},
	"PIN_4_OE": {31, 22, Output, 1}, "PIN_5_OE": {31, 9, Output, 1}, "PIN_6_OE": {31, 8, Output, 1},
	"PIN_7_OE": {31, 6, Output, 1}, "PIN_8_OE": {31, 5, Output, 1}, "PIN_9_OE": {31, 4, Output, 1},
	"PIN_13_OE": {0, 6, Output, 1}, "PIN_14_OE": {0, 7, Output, 1}, "PIN_15_OE": {0, 8, Output, 1},
	"PIN_16_OE": {0, 9, Output, 1}, "PIN_17_OE": {0, 10, Output, 1}, "PIN_18_OE": {0, 22, Output, 1},
	"PIN_19_OE": {0, 23, Output, 1}, "PIN_20_OE": {0, 24, Output, 1}, "PIN_23_OE": {31, 27, Output, 1},
	"PIN_24_OE": {31, 26, Output, 1},
	// GPIO input values (Input0)
	"PIN_1_IN": {31, 25, Input, 0}, "PIN_2_IN": {31, 24, Input, 0}, "PIN_3_IN": {31, 23, Input, 0},
	"PIN_4_IN": {31, 22, Input, 0}, "PIN_5_IN": {31, 9, Input, 0}, "PIN_6_IN": {31, 8, Input, 0},
	"PIN_7_IN": {31, 6, Input, 0}, "PIN_8_IN": {31, 5, Input, 0}, "PIN_9_IN": {31, 4, Input, 0},
	"PIN_13_IN": {0, 6, Input, 0}, "PIN_14_IN": {0, 7, Input, 0}, "PIN_15_IN": {0, 8, Input, 0},
	"PIN_16_IN": {0, 9, Input, 0}, "PIN_17_IN": {0, 10, Input, 0}, "PIN_18_IN": {0, 22, Input, 0},
	"PIN_19_IN": {0, 23, Input, 0}, "PIN_20_IN": {0, 24, Input, 0}, "PIN_23_IN": {31, 27, Input, 0},
	"PIN_24_IN": {31, 26, Input, 0},
	// Named internal functions
	"OSC_EN":            {0, 25, Output, 0},
	"OSC_READY":         {0, 25, Input, 0},
	"OSC_CLK":           {0, 25, Input, 0}, // alias — OSC_CLK comes via CLK tile
	"INT_FPGA_RESET":    {31, 10, Output, 0},
	"INT_FPGA_SLEEP":    {0, 18, Output, 1},
	"NRST":              {31, 10, Input, 0},
	"NSLEEP":            {31, 10, Input, 1},
	"FPGA_CORE_READY":   {31, 11, Input, 0},
	"FUNC_MODE":         {31, 11, Input, 1},
	"REF_LOGIC_AS_CLK0": {31, 11, Output, 0},
	"REF_LOGIC_AS_CLK1": {31, 11, Output, 1},
	"LOGIC_AS_CLK0_EN":  {31, 12, Output, 0},
	"LOGIC_AS_CLK1_EN":  {31, 12, Output, 1},
	"PLL_REF_CLK_SEL":   {0, 11, Output, 0},
	"PLL_BYPASS":        {0, 11, Output, 1},
	"PLL_EN":            {0, 18, Output, 0},
	"PLL_LOCK":          {0, 12, Input, 1},
	"PLL_CLK":           {0, 12, Input, 0},
}

// Note on nRST/nSLEEP: gen_io_spec.py keys them as 'nRST'/'nSLEEP' but also
// upper-cases every assignment before lookup, so those two entries are
// unreachable there. We store them upper-cased so they actually resolve.

// GPIONumber maps package pin -> ForgeFPGA GPIO index (from the comments in
// gen_io_spec.py, e.g. PIN_7 = GPIO16_OUT, the onboard FPGA LED).
var GPIONumber = map[int]int{
	1: 10, 2: 11, 3: 12, 4: 13, 5: 14, 6: 15, 7: 16, 8: 17, 9: 18,
	13: 0, 14: 1, 15: 2, 16: 3, 17: 4, 18: 5, 19: 6, 20: 7, 23: 8, 24: 9,
}

// Constraint is one set_io line.
type Constraint struct {
	Line   int
	Signal string
	Key    string // normalised assignment, e.g. PIN_7_OE or CLK
}

// Warning is a non-fatal parse diagnostic.
type Warning struct {
	Line int
	Msg  string
}

func (w Warning) String() string { return fmt.Sprintf("line %d: %s", w.Line, w.Msg) }

var bareNum = regexp.MustCompile(`^\d+(_OE|_IN)?$`)

// Normalise uppercases an assignment and accepts bare numbers ("7" → "PIN_7").
func Normalise(raw string) string {
	k := strings.ToUpper(strings.TrimSpace(raw))
	if bareNum.MatchString(k) {
		k = "PIN_" + k
	}
	return k
}

// Parse reads a PCF file.
func Parse(r io.Reader) ([]Constraint, []Warning, error) {
	var out []Constraint
	var warns []Warning
	sc := bufio.NewScanner(r)
	n := 0
	for sc.Scan() {
		n++
		line := sc.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		parts := strings.Fields(line)
		if len(parts) == 0 {
			continue
		}
		if !strings.EqualFold(parts[0], "set_io") {
			warns = append(warns, Warning{n, fmt.Sprintf("unknown directive %q, skipping", parts[0])})
			continue
		}
		if len(parts) < 3 {
			return nil, warns, fmt.Errorf("line %d: set_io needs at least 2 arguments", n)
		}
		out = append(out, Constraint{Line: n, Signal: parts[1], Key: Normalise(parts[2])})
	}
	return out, warns, sc.Err()
}

// Map is a resolved signal → physical port mapping.
type Map struct {
	Clocks []string        // signals bound to the external clock (EFLX_CLK West Input=0)
	IOB    map[Port]string // physical port -> signal
}

// Resolve validates constraints against the pin database.
func Resolve(cs []Constraint) (*Map, error) {
	m := &Map{IOB: map[Port]string{}}
	for _, c := range cs {
		if c.Key == "CLK" {
			m.Clocks = append(m.Clocks, c.Signal)
			continue
		}
		p, ok := Assign[c.Key]
		if !ok {
			return nil, fmt.Errorf("line %d: unknown assignment %q for signal %q (see `shrike pins`)", c.Line, c.Key, c.Signal)
		}
		if prev, dup := m.IOB[p]; dup {
			return nil, fmt.Errorf("line %d: conflict — %q already assigned to %q, cannot also assign %q", c.Line, c.Key, prev, c.Signal)
		}
		m.IOB[p] = c.Signal
	}
	return m, nil
}

// PinNumber extracts the package pin number from keys like PIN_7, PIN_7_OE.
func PinNumber(key string) (int, bool) {
	if !strings.HasPrefix(key, "PIN_") {
		return 0, false
	}
	s := strings.TrimPrefix(key, "PIN_")
	s = strings.TrimSuffix(strings.TrimSuffix(s, "_OE"), "_IN")
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// Keys returns all valid assignment keys, sorted, plus CLK.
func Keys() []string {
	k := []string{"CLK"}
	for a := range Assign {
		k = append(k, a)
	}
	sort.Strings(k[1:])
	return k
}
