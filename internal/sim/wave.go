package sim

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// Glyphs used for waveforms.
const (
	GlyphHigh  = '▔'
	GlyphLow   = '▁'
	GlyphX     = '▒'
	GlyphZ     = '─'
	GlyphCross = '╳'
	GlyphBus   = ' '
	GlyphRise  = '╱'
	GlyphFall  = '╲'
	GlyphBusy  = '▞' // two or more changes inside one column: zoom in to see them
)

// View is a horizontal window onto the time axis.
type View struct {
	Start      uint64 // time at column 0
	TimePerCol uint64 // simulation time units per column (>=1)
	Cols       int    // waveform columns
}

// ColTime returns the sample time for column c.
func (v View) ColTime(c int) uint64 { return v.Start + uint64(c)*v.TimePerCol }

// FitView returns a view that shows the whole dump in cols columns, with
// a readable time step per column (see fitStep).
func FitView(d *VCD, cols int) View {
	if cols < 1 {
		cols = 1
	}
	tpc := (d.EndTime + uint64(cols)) / uint64(cols)
	return View{TimePerCol: fitStep(tpc), Cols: cols}
}

// RenderSignal draws one signal row of exactly v.Cols runes.
//
// 1-bit signals use ▔ (high) and ▁ (low), ╱ and ╲ for edges, ▒ for x and ─
// for z. Buses draw a ╳ at every value change followed by the value, e.g.
// "╳ 0x05  ╳ 0x06 ".
func RenderSignal(s *Signal, v View) string { return RenderSignalRadix(s, v, RadixHex) }

// RenderSignalRadix is RenderSignal with a choice of number format.
// Columns after the end of the dump are left blank: nothing is known there.
func RenderSignalRadix(s *Signal, v View, radix Radix) string {
	out := []rune(renderSignal(s, v, radix))
	if s.End > 0 {
		for c := range out {
			if v.ColTime(c) > s.End {
				out[c] = ' '
			}
		}
	}
	return string(out)
}

func renderSignal(s *Signal, v View, radix Radix) string {
	if v.TimePerCol == 0 {
		v.TimePerCol = 1
	}
	samples := make([]string, v.Cols)
	for c := range samples {
		samples[c] = s.ValueAt(v.ColTime(c))
	}
	if s.Width <= 1 && !isReal(samples) {
		// n[c] counts changes inside column c's interval (previous sample,
		// this sample]. A signal changing in every column, or several times
		// within one, cannot be drawn honestly at this zoom (a clock would
		// alias into a flat or irregular line), so it is marked busy (▞).
		// A single change is an edge (╱ ╲); quiet columns are levels.
		n := make([]int, len(samples))
		for c := 1; c < len(samples); c++ {
			n[c] = s.changesIn(v.ColTime(c-1), v.ColTime(c))
		}
		next := s.changesIn(v.ColTime(len(samples)-1), v.ColTime(len(samples)))
		var b strings.Builder
		for c, val := range samples {
			right := next
			if c+1 < len(samples) {
				right = n[c+1]
			}
			busy := n[c] >= 2 || (n[c] == 1 && ((c > 0 && n[c-1] >= 1) || right >= 1))
			switch {
			case busy:
				b.WriteRune(GlyphBusy)
				continue
			case n[c] == 1 && samples[c-1] == "0" && val == "1":
				b.WriteRune(GlyphRise)
				continue
			case n[c] == 1 && samples[c-1] == "1" && val == "0":
				b.WriteRune(GlyphFall)
				continue
			}
			switch val {
			case "1":
				b.WriteRune(GlyphHigh)
			case "0":
				b.WriteRune(GlyphLow)
			case "z":
				b.WriteRune(GlyphZ)
			default:
				b.WriteRune(GlyphX)
			}
		}
		return b.String()
	}
	out := make([]rune, v.Cols)
	for i := range out {
		out[i] = GlyphBus
	}
	// segments of equal value
	for start := 0; start < v.Cols; {
		end := start
		for end < v.Cols && samples[end] == samples[start] {
			end++
		}
		label := []rune(FormatRadix(samples[start], s.Width, s.Kind, radix))
		out[start] = GlyphCross
		room := end - start - 1 // columns after the crossing
		switch {
		case len(label) <= room-1: // fits with a leading space
			copy(out[start+2:], label)
		case len(label) <= room: // fits tight
			copy(out[start+1:], label)
		case room >= 1: // truncate with an ellipsis
			copy(out[start+1:], label[:room-1])
			out[end-1] = '…'
		}
		start = end
	}
	return string(out)
}

// changesIn counts value changes with t0 < time <= t1.
func (s *Signal) changesIn(t0, t1 uint64) int {
	i := sort.Search(len(s.Changes), func(i int) bool { return s.Changes[i].Time > t0 })
	n := 0
	for ; i < len(s.Changes) && s.Changes[i].Time <= t1; i++ {
		if i == 0 || s.Changes[i].Value != s.Changes[i-1].Value {
			n++
		}
	}
	return n
}

func isReal(s []string) bool {
	for _, v := range s {
		if strings.HasPrefix(v, "r") {
			return true
		}
	}
	return false
}

// RenderOptions controls Render.
type RenderOptions struct {
	View      View
	NameWidth int
	Signals   []*Signal // nil = all signals
	Cursor    int       // column of the cursor, -1 = none
	Radix     Radix
}

// Render draws a complete timing diagram: a time ruler plus one row per signal.
func Render(d *VCD, o RenderOptions) []string {
	sigs := o.Signals
	if sigs == nil {
		sigs = Visible(d)
	}
	nw := o.NameWidth
	if nw == 0 {
		for _, s := range sigs {
			if n := utf8.RuneCountInString(displayName(s)); n > nw {
				nw = n
			}
		}
		if nw > 24 {
			nw = 24
		}
	}
	var lines []string
	lines = append(lines, pad("", nw)+" "+d.TimeRuler(o.View))
	for _, s := range sigs {
		row := []rune(RenderSignalRadix(s, o.View, o.Radix))
		if o.Cursor >= 0 && o.Cursor < len(row) {
			row[o.Cursor] = '┃'
		}
		lines = append(lines, pad(displayName(s), nw)+" "+string(row))
	}
	return lines
}

func displayName(s *Signal) string {
	n := baseName(s.Name)
	// prefix nested signals with their instance (tb_main.dut.ha0.a → ha0.a)
	if i := strings.LastIndexByte(s.Scope, '.'); i >= 0 {
		n = s.Scope[i+1:] + "." + n
	}
	if s.Width > 1 {
		n += fmt.Sprintf("[%d:0]", s.Width-1)
	}
	return n
}

// TimeRuler draws a time axis in real units ("╷0 ns     ╷10 ns"), with a
// tick at every round time step that leaves room for its label.
func (d *VCD) TimeRuler(v View) string {
	r := make([]rune, v.Cols)
	for i := range r {
		r[i] = ' '
	}
	if v.TimePerCol == 0 {
		v.TimePerCol = 1
	}
	span := v.TimePerCol * uint64(v.Cols)
	// Widest label decides the spacing.
	w := len([]rune(d.FormatTime(v.Start+span, span))) + 3
	step := nice(v.TimePerCol * uint64(w))
	first := (v.Start + step - 1) / step * step
	for t := first; t < v.Start+span; t += step {
		c := int((t - v.Start) / v.TimePerCol)
		label := []rune("╷" + d.FormatTime(t, span))
		if c+len(label) > v.Cols {
			break
		}
		copy(r[c:], label)
	}
	return string(r)
}

// Ruler draws a time axis with a tick label every 10 columns.
func Ruler(v View) string {
	r := make([]rune, v.Cols)
	for i := range r {
		r[i] = ' '
	}
	for c := 0; c < v.Cols; c += 10 {
		label := fmt.Sprintf("|%d", v.ColTime(c))
		for i, ch := range label {
			if c+i < v.Cols {
				r[c+i] = ch
			}
		}
	}
	return string(r)
}

func pad(s string, w int) string {
	n := utf8.RuneCountInString(s)
	if n > w {
		rs := []rune(s)
		return string(rs[:w-1]) + "…"
	}
	return s + strings.Repeat(" ", w-n)
}
