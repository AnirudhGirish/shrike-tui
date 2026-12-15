package sim

import (
	"fmt"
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
)

// View is a horizontal window onto the time axis.
type View struct {
	Start      uint64 // time at column 0
	TimePerCol uint64 // simulation time units per column (>=1)
	Cols       int    // waveform columns
}

// ColTime returns the sample time for column c.
func (v View) ColTime(c int) uint64 { return v.Start + uint64(c)*v.TimePerCol }

// FitView returns a view that shows the whole dump in cols columns.
func FitView(d *VCD, cols int) View {
	if cols < 1 {
		cols = 1
	}
	tpc := (d.EndTime + uint64(cols)) / uint64(cols)
	if tpc == 0 {
		tpc = 1
	}
	return View{TimePerCol: tpc, Cols: cols}
}

// RenderSignal draws one signal row of exactly v.Cols runes.
//
// 1-bit signals use ▔ (high) and ▁ (low), ▒ for x and ─ for z. Buses draw a
// ╳ at every value change followed by the hex value, e.g. "╳ 0x05  ╳ 0x06 ".
func RenderSignal(s *Signal, v View) string {
	if v.TimePerCol == 0 {
		v.TimePerCol = 1
	}
	samples := make([]string, v.Cols)
	for c := range samples {
		samples[c] = s.ValueAt(v.ColTime(c))
	}
	if s.Width <= 1 && !isReal(samples) {
		var b strings.Builder
		for _, val := range samples {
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
		label := []rune(FormatValue(samples[start], s.Width))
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
}

// Render draws a complete timing diagram: a time ruler plus one row per signal.
func Render(d *VCD, o RenderOptions) []string {
	sigs := o.Signals
	if sigs == nil {
		sigs = d.Signals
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
	lines = append(lines, pad("", nw)+" "+Ruler(o.View))
	for _, s := range sigs {
		row := []rune(RenderSignal(s, o.View))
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
		n += fmt.Sprintf("[%d]", s.Width)
	}
	return n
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
