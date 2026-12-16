package sim

import (
	"fmt"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
)

// Row is one line of a grouped signal list: a scope heading or a signal.
type Row struct {
	Header  bool
	Scope   string // dotted scope path ("tb_main.dut")
	Depth   int    // nesting below the testbench (0 = testbench)
	Sig     *Signal
	Aliases []string // other names of the same wire (same VCD code)
}

// Label is the text shown for the row: the scope's last segment for a
// heading, the signal's base name (plus width) for a signal.
func (r Row) Label() string {
	if r.Header {
		if i := strings.LastIndexByte(r.Scope, '.'); i >= 0 {
			return r.Scope[i+1:]
		}
		return r.Scope
	}
	n := baseName(r.Sig.Name)
	if r.Sig.Width > 1 {
		n += fmt.Sprintf("[%d:0]", r.Sig.Width-1)
	}
	return n
}

// Rows groups signals by scope, in declaration order. A wire reachable
// under several names (a port connected through the hierarchy, which VCD
// records as one identifier code) is listed once, under its first name;
// the other names go in Aliases. With all set, every name gets its own row.
func Rows(d *VCD, all bool) []Row {
	first := map[string]int{} // code → row index
	var rows []Row
	lastScope := "\x00"
	root := ""
	if len(d.Signals) > 0 {
		root = d.Signals[0].Scope
		if i := strings.IndexByte(root, '.'); i >= 0 {
			root = root[:i]
		}
	}
	depth := func(scope string) int {
		s := strings.TrimPrefix(strings.TrimPrefix(scope, root), ".")
		if s == "" {
			return 0
		}
		return strings.Count(s, ".") + 1
	}
	for _, s := range d.Signals {
		if i, seen := first[s.Code]; seen && !all {
			rows[i].Aliases = append(rows[i].Aliases, s.FullName())
			continue
		}
		if s.Scope != lastScope {
			rows = append(rows, Row{Header: true, Scope: s.Scope, Depth: depth(s.Scope)})
			lastScope = s.Scope
		}
		if _, seen := first[s.Code]; !seen {
			first[s.Code] = len(rows)
		}
		rows = append(rows, Row{Scope: s.Scope, Depth: depth(s.Scope), Sig: s})
	}
	return rows
}

// Visible returns the signals of Rows(d, false): one per wire.
func Visible(d *VCD) []*Signal {
	var out []*Signal
	for _, r := range Rows(d, false) {
		if !r.Header {
			out = append(out, r.Sig)
		}
	}
	return out
}

// Radix selects how multi-bit values are written.
type Radix int

const (
	RadixAuto Radix = iota // integers in decimal, other vectors in hex
	RadixHex
	RadixDec
	RadixBin
)

func (r Radix) String() string { return [...]string{"auto", "hex", "dec", "bin"}[r] }

// ParseRadix reads a radix name as written by String; unknown names are
// RadixAuto.
func ParseRadix(s string) Radix {
	for r := RadixAuto; r <= RadixBin; r++ {
		if r.String() == s {
			return r
		}
	}
	return RadixAuto
}

// Next cycles auto → hex → dec → bin.
func (r Radix) Next() Radix { return (r + 1) % 4 }

// FormatRadix writes a value for display. Scalars are 0/1/x/z; vectors
// follow the radix (x or z in any bit shows as x or z); reals as written.
func FormatRadix(val string, width int, kind string, r Radix) string {
	if strings.HasPrefix(val, "r") {
		return val[1:]
	}
	if width <= 1 && len(val) == 1 {
		return val
	}
	if r == RadixBin {
		return "0b" + leftPad(val, width, val)
	}
	if strings.ContainsAny(val, "xX") {
		return "x"
	}
	if strings.ContainsAny(val, "zZ") {
		return "z"
	}
	n, ok := new(big.Int).SetString(val, 2)
	if !ok {
		return val
	}
	if r == RadixAuto {
		if kind == "integer" || kind == "parameter" {
			r = RadixDec
		} else {
			r = RadixHex
		}
	}
	if r == RadixDec {
		if kind == "integer" && width > 0 && n.Bit(width-1) == 1 {
			n.Sub(n, new(big.Int).Lsh(big.NewInt(1), uint(width)))
		}
		return n.String()
	}
	digits := max(1, (width+3)/4)
	return "0x" + leftPad(n.Text(16), digits, "")
}

// leftPad extends a vector to its declared width (VCD drops leading 0s;
// a leading x or z extends as itself).
func leftPad(s string, w int, orig string) string {
	if len(s) >= w {
		return s
	}
	fill := "0"
	if orig != "" && (orig[0] == 'x' || orig[0] == 'z') {
		fill = orig[:1]
	}
	return strings.Repeat(fill, w-len(s)) + s
}

// Timescale is the duration of one VCD time unit, in femtoseconds.
func (v *VCD) unitFS() float64 {
	ts := strings.TrimSpace(v.Timescale)
	if ts == "" {
		return 1e6 // assume 1 ns
	}
	i := 0
	for i < len(ts) && (ts[i] >= '0' && ts[i] <= '9') {
		i++
	}
	n := 1.0
	if i > 0 {
		n, _ = strconv.ParseFloat(ts[:i], 64)
	}
	mult := map[string]float64{"s": 1e15, "ms": 1e12, "us": 1e9, "ns": 1e6, "ps": 1e3, "fs": 1}
	m, ok := mult[strings.TrimSpace(ts[i:])]
	if !ok {
		m = 1e6
	}
	return n * m
}

var units = []struct {
	name string
	fs   float64
}{{"s", 1e15}, {"ms", 1e12}, {"us", 1e9}, {"ns", 1e6}, {"ps", 1e3}, {"fs", 1}}

// FormatTime writes a time (in VCD units) in a readable unit: "35 ns",
// "1.25 us". span picks the unit: the largest one the span covers at
// least ten times, so every label in a view shares a readable unit.
func (v *VCD) FormatTime(t, span uint64) string {
	fs := float64(t) * v.unitFS()
	sfs := math.Max(float64(span)*v.unitFS(), 1)
	u := units[len(units)-1]
	for _, c := range units {
		if sfs >= 10*c.fs {
			u = c
			break
		}
	}
	x := fs / u.fs
	s := strconv.FormatFloat(x, 'f', 3, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s + " " + u.name
}

// NextChange returns the time of the first transition after t. The value a
// signal starts with (its first record) is not a transition.
func (s *Signal) NextChange(t uint64) (uint64, bool) {
	i := sort.Search(len(s.Changes), func(i int) bool { return s.Changes[i].Time > t })
	for i = max(i, 1); i < len(s.Changes); i++ {
		if s.Changes[i].Value != s.Changes[i-1].Value {
			return s.Changes[i].Time, true
		}
	}
	return 0, false
}

// PrevChange returns the time of the last transition before t.
func (s *Signal) PrevChange(t uint64) (uint64, bool) {
	i := sort.Search(len(s.Changes), func(i int) bool { return s.Changes[i].Time >= t }) - 1
	for ; i >= 1; i-- {
		if s.Changes[i].Value != s.Changes[i-1].Value {
			return s.Changes[i].Time, true
		}
	}
	return 0, false
}

// Transitions counts value changes, not counting the starting value.
func (s *Signal) Transitions() int {
	n := 0
	for i := 1; i < len(s.Changes); i++ {
		if s.Changes[i].Value != s.Changes[i-1].Value {
			n++
		}
	}
	return n
}

// NextChangeAny returns the nearest transition on any of sigs after t
// (dir > 0) or before t (dir < 0), and the signal it is on.
func NextChangeAny(sigs []*Signal, t uint64, dir int) (uint64, *Signal, bool) {
	var best uint64
	var on *Signal
	for _, s := range sigs {
		var c uint64
		var ok bool
		if dir > 0 {
			c, ok = s.NextChange(t)
		} else {
			c, ok = s.PrevChange(t)
		}
		if ok && (on == nil || (dir > 0 && c < best) || (dir < 0 && c > best)) {
			best, on = c, s
		}
	}
	return best, on, on != nil
}

// fitStep rounds x up to a readable step from 1, 1.2, 1.5, 2, 2.5, 3, 4, 5,
// 6, 8 × 10^k (integers only), so a fitted view wastes little width.
func fitStep(x uint64) uint64 {
	if x <= 1 {
		return 1
	}
	for p := uint64(1); ; p *= 10 {
		for _, m := range []uint64{10, 12, 15, 20, 25, 30, 40, 50, 60, 80, 100} {
			if v := m * p / 10; v >= x && v*10 == m*p {
				return v
			}
		}
	}
}

// ZoomStep returns the next coarser (out) or finer (in) 1-2-5 step.
func ZoomStep(tpc uint64, in bool) uint64 {
	if in {
		best := uint64(1)
		for p := uint64(1); p <= tpc; p *= 10 {
			for _, m := range []uint64{1, 2, 5} {
				if v := m * p; v < tpc && v > best {
					best = v
				}
			}
		}
		return best
	}
	return nice(tpc + 1)
}

// nice rounds x up to 1, 2 or 5 × 10^k.
func nice(x uint64) uint64 {
	if x <= 1 {
		return 1
	}
	p := uint64(1)
	for p*10 <= x {
		p *= 10
	}
	for _, m := range []uint64{1, 2, 5, 10} {
		if m*p >= x {
			return m * p
		}
	}
	return 10 * p
}
