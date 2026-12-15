package pcf

import (
	"fmt"
	"strings"
)

type xy struct{ X, Y int }

type sub struct {
	T PortType
	I int
}

// canonicalIOBs is the IOB emission order (gen_io_spec.py _CANONICAL_IOBS).
var canonicalIOBs = func() []xy {
	var o []xy
	for y := 0; y <= 31; y++ { // west edge
		o = append(o, xy{0, y})
	}
	for x := 1; x <= 30; x++ { // corner/edge tiles
		if x == 24 {
			o = append(o, xy{24, 0}, xy{24, 31})
			continue
		}
		o = append(o, xy{x, 0}, xy{x, 1}, xy{x, 30}, xy{x, 31})
	}
	for _, y := range []int{0, 1, 2, 3, 4, 5, 6, 8, 9, 10, 11, 12, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31} {
		o = append(o, xy{31, y}) // east edge (7 and 13..18 do not exist)
	}
	return o
}()

var (
	oo   = []sub{{Output, 0}, {Output, 1}}
	ooi  = []sub{{Output, 0}, {Output, 1}, {Input, 0}}
	ooii = []sub{{Output, 0}, {Output, 1}, {Input, 0}, {Input, 1}}
	ii   = []sub{{Input, 0}, {Input, 1}}
)

// iobPorts is gen_io_spec.py _IOB_PORTS; anything not listed defaults to oo.
var iobPorts = map[xy][]sub{
	{0, 0}: ooii, {0, 1}: ooii, {0, 6}: ooi, {0, 7}: ooi, {0, 8}: ooi, {0, 9}: ooi, {0, 10}: ooi,
	{0, 12}: {{Output, 0}, {Output, 1}, {Input, 1}},
	{0, 22}: ooi, {0, 23}: ooi, {0, 24}: ooi,
	{0, 25}: {{Output, 0}, {Input, 0}},
	{0, 30}: ooii, {0, 31}: ooii,
	{1, 0}: ooii, {1, 1}: ooii, {1, 30}: ooii, {1, 31}: ooii,
	{6, 0}: ii, {6, 31}: ii,
	{7, 0}: ooii, {7, 31}: ooii,
	{8, 0}: ooii, {8, 1}: ooii, {8, 30}: ooii, {8, 31}: ooii,
	{13, 0}: ooii, {13, 31}: ooii,
	{14, 0}: ooii, {14, 1}: ooii, {14, 30}: ooii, {14, 31}: ooii,
	{15, 1}: ooii, {15, 30}: ooii,
	{20, 0}: ooii, {20, 31}: ooii,
	{21, 0}: ooii, {21, 1}: ooii, {21, 30}: ooii, {21, 31}: ooii,
	{22, 1}: ooii, {22, 30}: ooii,
	{31, 4}: ooi, {31, 5}: ooi, {31, 6}: ooi, {31, 8}: ooi, {31, 9}: ooi,
	{31, 10}: {{Output, 0}, {Input, 0}, {Input, 1}},
	{31, 11}: ooii,
	{31, 22}: ooi, {31, 23}: ooi, {31, 24}: ooi, {31, 25}: ooi, {31, 26}: ooi, {31, 27}: ooi,
}

func portsAt(p xy) []sub {
	if s, ok := iobPorts[p]; ok {
		return s
	}
	return oo
}

// IOSpec renders io_spec_in.txt exactly as gen_io_spec.py gen_iospec_txt does.
func (m *Map) IOSpec() string {
	var b strings.Builder
	for _, sig := range m.Clocks {
		b.WriteString("EFLX_CLK chip_tile_x=0, chip_tile_y=0, clk_side=W\n")
		fmt.Fprintf(&b, "    Input=0, pin=%s\n", sig)
	}
	for _, c := range canonicalIOBs {
		fmt.Fprintf(&b, "EFLX_IOB chip_tile_x=0, chip_tile_y=0, chip_x=%d, chip_y=%d\n", c.X, c.Y)
		for _, s := range portsAt(c) {
			sig, ok := m.IOB[Port{c.X, c.Y, s.T, s.I}]
			if !ok {
				continue
			}
			if s.T == Output {
				fmt.Fprintf(&b, "   Output=%d, pin=%s, output_delay=-1\n", s.I, sig)
			} else {
				fmt.Fprintf(&b, "    Input=%d, pin=%s,  input_delay=-1\n", s.I, sig)
			}
		}
	}
	return b.String()
}

// CanonicalIOBCount is exposed for tests.
func CanonicalIOBCount() int { return len(canonicalIOBs) }
