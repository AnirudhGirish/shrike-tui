package panes

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/AnirudhGirish/shrike-tui/internal/sim"
	"github.com/AnirudhGirish/shrike-tui/internal/tui/theme"
)

// Waves is the interactive timing-diagram pane.
//
// Layout, top to bottom: a header with the time ruler, one line per signal
// (grouped by scope, each wire once), an info line about the selected
// signal and a status line. Left to right: names, the value of every signal
// at the cursor, then the waveforms.
type Waves struct {
	VCD      *sim.VCD
	Path     string
	View     sim.View
	Cursor   int // waveform column of the time cursor
	Sig      int // selected row in Rows (a signal row, or -1)
	Radix    sim.Radix
	ShowAll  bool     // list every hierarchical name, not one row per wire
	Compact  bool     // never put blank lines between signals
	Filter   string   // show only signals whose name contains this
	Markers  []Marker // sorted by time
	exact    uint64   // exact time the cursor was put at by a jump
	hasExact bool
	Rows     []sim.Row
	fitted   bool
	moved    bool // the user zoomed or panned: keep the view on resize
}

// Marker is a labelled point in time (A, B, …) for measuring.
type Marker struct {
	Label rune
	Time  uint64
	seq   int // order of creation, for removing the last one
}

// MaxMarkers is one per letter.
const MaxMarkers = 26

// Load sets a new dump and fits it on next render. Re-loading the same
// file (after re-simulating) keeps the selected signal and the markers
// that are still inside the dump.
func (w *Waves) Load(path string, d *sim.VCD) {
	keep := ""
	var markers []Marker
	if w.Path == path {
		keep = w.keepName()
		for _, mk := range w.Markers {
			if mk.Time <= d.EndTime {
				markers = append(markers, mk)
			}
		}
	}
	w.VCD, w.Path, w.Cursor, w.fitted, w.moved, w.Markers = d, path, 0, false, false, markers
	w.rebuild(keep)
}

// rebuild recomputes the rows (applying the filter), keeping the selection
// on the signal named keep if it is still listed, else selecting the first
// signal that changes.
func (w *Waves) rebuild(keep string) {
	w.Rows, w.Sig = nil, -1
	if w.VCD == nil {
		return
	}
	w.Rows = filterRows(sim.Rows(w.VCD, w.ShowAll), w.Filter)
	first, moving := -1, -1
	for i, r := range w.Rows {
		if r.Header {
			continue
		}
		if keep != "" && r.Sig.FullName() == keep {
			w.Sig = i
			return
		}
		if first < 0 {
			first = i
		}
		if moving < 0 && r.Sig.Transitions() > 0 {
			moving = i
		}
	}
	w.Sig = first
	if moving >= 0 {
		w.Sig = moving
	}
}

// filterRows keeps signals whose full name contains f (any case) and the
// scope headings above them.
func filterRows(rows []sim.Row, f string) []sim.Row {
	f = strings.ToLower(strings.TrimSpace(f))
	if f == "" {
		return rows
	}
	match := func(r sim.Row) bool {
		return !r.Header && strings.Contains(strings.ToLower(r.Sig.FullName()), f)
	}
	var out []sim.Row
	for i, r := range rows {
		if !r.Header {
			if match(r) {
				out = append(out, r)
			}
			continue
		}
		for _, k := range rows[i+1:] {
			if match(k) && (k.Scope == r.Scope || strings.HasPrefix(k.Scope, r.Scope+".")) {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

func (w *Waves) keepName() string {
	if s := w.selected(); s != nil {
		return s.FullName()
	}
	return ""
}

// ToggleAll shows or hides the duplicate names of each wire.
func (w *Waves) ToggleAll() {
	keep := w.keepName()
	w.ShowAll = !w.ShowAll
	w.rebuild(keep)
}

// SetFilter shows only signals whose name contains f.
func (w *Waves) SetFilter(f string) {
	keep := w.keepName()
	w.Filter = f
	w.rebuild(keep)
}

// CycleRadix steps auto → hex → dec → bin.
func (w *Waves) CycleRadix() { w.Radix = w.Radix.Next() }

// Selected returns the selected signal, or nil.
func (w *Waves) Selected() *sim.Signal { return w.selected() }

func (w *Waves) selected() *sim.Signal {
	if w.Sig >= 0 && w.Sig < len(w.Rows) && !w.Rows[w.Sig].Header {
		return w.Rows[w.Sig].Sig
	}
	return nil
}

func (w *Waves) ensure(cols int) {
	if w.VCD == nil {
		return
	}
	if !w.fitted || (!w.moved && w.View.Cols != cols) {
		w.View = sim.FitView(w.VCD, cols)
		w.fitted = true
	}
	w.View.Cols = cols
	if w.Cursor >= cols {
		w.Cursor = cols - 1
	}
}

// CursorTime is the time under the cursor: the exact time of the change it
// jumped to while it stays in that column, else the column's start time.
func (w *Waves) CursorTime() uint64 {
	if w.hasExact && w.colOf(w.exact) == w.Cursor {
		return w.exact
	}
	return w.View.ColTime(w.Cursor)
}

// Pan moves the window by a quarter screen (dir ±1).
func (w *Waves) Pan(dir int) {
	if w.VCD == nil {
		return
	}
	step := uint64(max(1, w.View.Cols/4)) * w.View.TimePerCol
	w.moved = true
	if dir < 0 {
		if w.View.Start < step {
			w.View.Start = 0
		} else {
			w.View.Start -= step
		}
		return
	}
	if w.View.Start+step <= w.VCD.EndTime {
		w.View.Start += step
	}
}

// Zoom steps the time per column in or out around the cursor.
func (w *Waves) Zoom(in bool) { w.ZoomAt(w.Cursor, in) }

// ZoomAt zooms keeping the time under column col in place. The cursor
// keeps its time (the view pans if it would leave the screen).
func (w *Waves) ZoomAt(col int, in bool) {
	if w.VCD == nil || w.View.TimePerCol == 0 {
		return
	}
	anchor := w.View.ColTime(col)
	cursorT := w.CursorTime()
	w.moved = true
	w.View.TimePerCol = max(1, sim.ZoomStep(w.View.TimePerCol, in))
	off := uint64(col) * w.View.TimePerCol
	if anchor > off {
		w.View.Start = (anchor - off) / w.View.TimePerCol * w.View.TimePerCol
	} else {
		w.View.Start = 0
	}
	w.placeCursor(cursorT, false)
}

// Fit resets to show the full dump.
func (w *Waves) Fit() { w.fitted, w.moved = false, false }

// MoveCursor moves the time cursor by n columns, panning at the edges.
func (w *Waves) MoveCursor(n int) {
	w.Cursor += n
	if w.Cursor < 0 {
		w.Cursor = 0
		w.Pan(-1)
	}
	if w.View.Cols > 0 && w.Cursor >= w.View.Cols {
		w.Cursor = w.View.Cols - 1
		w.Pan(1)
	}
}

// Home puts the cursor at time 0.
func (w *Waves) Home() { w.placeCursor(0, false) }

// End puts the cursor on the last time of the dump.
func (w *Waves) End() {
	if w.VCD != nil {
		w.placeCursor(w.VCD.EndTime, false)
	}
}

// placeCursor puts the cursor on the first column showing time t, centring
// t if it is off screen.
func (w *Waves) placeCursor(t uint64, centre bool) {
	tpc := w.View.TimePerCol
	if tpc == 0 || w.View.Cols == 0 {
		return
	}
	end := w.View.Start + uint64(w.View.Cols)*tpc
	if centre || t < w.View.Start || t >= end {
		w.moved = true
		half := uint64(w.View.Cols/2) * tpc
		if t > half {
			w.View.Start = (t - half) / tpc * tpc
		} else {
			w.View.Start = 0
		}
	}
	w.Cursor = min(int((t-w.View.Start+tpc-1)/tpc), w.View.Cols-1)
	w.exact, w.hasExact = t, true
}

// JumpChange moves the cursor to the selected signal's next (dir > 0) or
// previous transition.
func (w *Waves) JumpChange(dir int) bool {
	s := w.selected()
	if s == nil || w.View.TimePerCol == 0 {
		return false
	}
	t, ok := w.step(s.NextChange, s.PrevChange, dir)
	if ok {
		w.placeCursor(t, false)
	}
	return ok
}

// JumpAny moves the cursor to the nearest transition on any listed signal
// and selects that signal. It returns the signal, or nil if there is none.
func (w *Waves) JumpAny(dir int) *sim.Signal {
	if w.View.TimePerCol == 0 {
		return nil
	}
	var sigs []*sim.Signal
	for _, r := range w.Rows {
		if !r.Header {
			sigs = append(sigs, r.Sig)
		}
	}
	var on *sim.Signal
	find := func(d int) func(uint64) (uint64, bool) {
		return func(t uint64) (uint64, bool) {
			c, s, ok := sim.NextChangeAny(sigs, t, d)
			on = s
			return c, ok
		}
	}
	t, ok := w.step(find(1), find(-1), dir)
	if !ok {
		return nil
	}
	w.placeCursor(t, false)
	for i, r := range w.Rows {
		if !r.Header && r.Sig == on {
			w.Sig = i
			break
		}
	}
	return on
}

// step finds the next or previous change from the cursor. The cursor sits
// on the first column at or after a change, so "previous" searches before
// that column's interval.
func (w *Waves) step(next, prev func(uint64) (uint64, bool), dir int) (uint64, bool) {
	now := w.CursorTime()
	if dir > 0 {
		return next(now)
	}
	return prev(now - min(now, w.View.TimePerCol-1))
}

// AddMarker puts a new marker at the cursor. It returns the marker, or
// the one already in the cursor's column (added false), or ok false when
// all 26 letters are in use.
func (w *Waves) AddMarker() (mk Marker, added, ok bool) {
	t := w.CursorTime()
	for _, m := range w.Markers {
		if w.colOf(m.Time) == w.Cursor {
			return m, false, true
		}
	}
	if len(w.Markers) >= MaxMarkers {
		return Marker{}, false, false
	}
	used := map[rune]bool{}
	seq := 0
	for _, m := range w.Markers {
		used[m.Label] = true
		seq = max(seq, m.seq)
	}
	label := 'A'
	for used[label] {
		label++
	}
	mk = Marker{Label: label, Time: t, seq: seq + 1}
	w.Markers = append(w.Markers, mk)
	sort.Slice(w.Markers, func(i, j int) bool { return w.Markers[i].Time < w.Markers[j].Time })
	return mk, true, true
}

// RemoveLastMarker removes the most recently placed marker.
func (w *Waves) RemoveLastMarker() (Marker, bool) {
	if len(w.Markers) == 0 {
		return Marker{}, false
	}
	last := 0
	for i, m := range w.Markers {
		if m.seq > w.Markers[last].seq {
			last = i
		}
	}
	return w.removeMarker(last), true
}

// RemoveNearestMarker removes the marker closest in time to the cursor.
func (w *Waves) RemoveNearestMarker() (Marker, bool) {
	if len(w.Markers) == 0 {
		return Marker{}, false
	}
	t := w.CursorTime()
	best := 0
	for i, m := range w.Markers {
		if absDiff(m.Time, t) < absDiff(w.Markers[best].Time, t) {
			best = i
		}
	}
	return w.removeMarker(best), true
}

// ClearMarkers removes every marker and returns how many there were.
func (w *Waves) ClearMarkers() int {
	n := len(w.Markers)
	w.Markers = nil
	return n
}

func (w *Waves) removeMarker(i int) Marker {
	m := w.Markers[i]
	w.Markers = append(w.Markers[:i], w.Markers[i+1:]...)
	return m
}

// JumpMarker moves the cursor to the next (dir > 0) or previous marker.
func (w *Waves) JumpMarker(dir int) (Marker, bool) {
	t := w.CursorTime()
	if dir > 0 {
		for _, m := range w.Markers {
			if m.Time > t && w.colOf(m.Time) != w.Cursor {
				w.placeCursor(m.Time, false)
				return m, true
			}
		}
		return Marker{}, false
	}
	for i := len(w.Markers) - 1; i >= 0; i-- {
		if m := w.Markers[i]; m.Time < t && w.colOf(m.Time) != w.Cursor {
			w.placeCursor(m.Time, false)
			return m, true
		}
	}
	return Marker{}, false
}

// colOf is the column showing time t, or -1 when it is off screen. A time
// shows in the first column at or after it, like the cursor.
func (w *Waves) colOf(t uint64) int {
	if w.View.TimePerCol == 0 || t < w.View.Start {
		return -1
	}
	c := int((t - w.View.Start + w.View.TimePerCol - 1) / w.View.TimePerCol)
	if c >= w.View.Cols {
		return -1
	}
	return c
}

func absDiff(a, b uint64) uint64 { return max(a, b) - min(a, b) }

// markerLine lists the markers in time order with the gap from each to the
// next (and its frequency), the whole span, and the cursor's offset from
// the nearest marker.
func (w *Waves) markerLine(t uint64) string {
	if len(w.Markers) == 0 {
		return ""
	}
	dt := func(d uint64) string { return w.VCD.FormatTime(d, 10*max(d, 1)) }
	label := func(m Marker) string { return theme.Warn.Render(string(m.Label)) }
	var parts []string
	for i, m := range w.Markers {
		p := label(m) + theme.Text.Render(" "+w.VCD.FormatTime(m.Time, w.VCD.EndTime))
		if i > 0 {
			d := m.Time - w.Markers[i-1].Time
			g := "+" + dt(d)
			if f := w.VCD.Frequency(d); f != "" && d > 0 {
				g += ", " + f
			}
			p += theme.Label.Render(" (" + g + ")")
		}
		parts = append(parts, p)
	}
	sep := theme.Label.Render(" · ")
	out := strings.Join(parts, sep)
	if n := len(w.Markers); n >= 3 {
		first, last := w.Markers[0], w.Markers[n-1]
		out += sep + theme.Text.Render(fmt.Sprintf("%c→%c %s", first.Label, last.Label, dt(last.Time-first.Time)))
	}
	// The cursor against the nearest marker.
	near := w.Markers[0]
	for _, m := range w.Markers {
		if absDiff(m.Time, t) < absDiff(near.Time, t) {
			near = m
		}
	}
	switch {
	case near.Time == t:
		out += sep + theme.Cursor.Render("cursor on "+string(near.Label))
	case t > near.Time:
		out += sep + theme.Cursor.Render(fmt.Sprintf("cursor %c+%s", near.Label, dt(t-near.Time)))
	default:
		out += sep + theme.Cursor.Render(fmt.Sprintf("cursor %c−%s", near.Label, dt(near.Time-t)))
	}
	return theme.Label.Render("markers ") + out
}

// MoveSignal moves the selection to the n-th next signal row, skipping
// scope headings.
func (w *Waves) MoveSignal(n int) {
	if len(w.Rows) == 0 {
		return
	}
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	i := w.Sig
	for ; n > 0; n-- {
		j := i + step
		for j >= 0 && j < len(w.Rows) && w.Rows[j].Header {
			j += step
		}
		if j < 0 || j >= len(w.Rows) {
			break
		}
		i = j
	}
	w.Sig = i
}

// Render draws the diagram into width×height cells.
func (w *Waves) Render(width, height int) string {
	if w.VCD == nil {
		return theme.Label.Render("no waveform yet. Press s to simulate (the testbench must call $dumpfile and $dumpvars).")
	}
	if w.Rows == nil && w.Filter == "" {
		w.rebuild("")
	}

	// Column widths: names (indented by scope), values at the cursor.
	nameW := 8
	for _, r := range w.Rows {
		nameW = max(nameW, 2+2*r.Depth+len([]rune(r.Label())))
	}
	nameW = min(nameW, max(10, width/4))
	// Fit first so the cursor time is known, then size the value column.
	w.ensure(max(4, width-nameW-12))
	t := w.CursorTime()
	valW := 5
	for _, r := range w.Rows {
		if !r.Header {
			valW = max(valW, len(w.value(r.Sig, t)))
		}
	}
	valW = min(valW, 14)
	w.ensure(max(4, width-nameW-valW-3))
	t = w.CursorTime()
	span := w.View.TimePerCol * uint64(w.View.Cols)

	var mcols []int
	ruler := []rune(w.VCD.TimeRuler(w.View))
	flags := []rune(strings.Repeat(" ", w.View.Cols))
	for _, mk := range w.Markers {
		if c := w.colOf(mk.Time); c >= 0 && c < len(flags) {
			mcols = append(mcols, c)
			flags[c] = mk.Label
		}
	}
	body := height - 3 // header, info, status
	if len(w.Markers) > 0 {
		body-- // marker line
	}
	if len(mcols) > 0 {
		body-- // marker letters under the ruler
	}
	body = max(body, 0)
	nsig := 0
	for _, r := range w.Rows {
		if !r.Header {
			nsig++
		}
	}
	// With room to spare, a blank line between signals keeps one row's high
	// level (▔, top of its cell) from merging with the low level (▁) above.
	spaced := !w.Compact && len(w.Rows)+nsig <= body
	start := 0
	if w.Sig >= body {
		start = w.Sig - body + 1
	}
	// Keep the selected signal's scope heading in view when possible.
	if start > 0 && start <= w.Sig && w.Rows[start-1].Header && w.Sig-start+2 <= body {
		start--
	}
	end := min(len(w.Rows), start+max(0, body))

	busy := false
	lines := []string{theme.Label.Render(pad("signal", nameW)+" "+lpad("value", valW)+"  ") + theme.Label.Render(string(ruler))}
	if len(mcols) > 0 {
		// A row naming the markers in view, under the ruler.
		lines = append(lines, strings.Repeat(" ", nameW+valW+3)+theme.Warn.Render(string(flags)))
	}

	if len(w.Rows) == 0 {
		lines = append(lines, theme.Warn.Render(fmt.Sprintf("no signal name contains %q. Press / to change the filter.", w.Filter)))
	}
	for i := start; i < end; i++ {
		r := w.Rows[i]
		indent := strings.Repeat("  ", r.Depth)
		if r.Header {
			label := indent + "▾ " + r.Label()
			if r.Depth == 0 {
				label += "  (testbench)"
			}
			lines = append(lines, theme.Title.Render(pad(label, nameW+valW+3)))
			continue
		}
		mark := "  "
		ns := theme.Text
		if i == w.Sig {
			mark, ns = "› ", theme.Cursor
		}
		name := ns.Render(pad(indent+mark+r.Label(), nameW))
		v := w.value(r.Sig, t)
		vs := theme.Text
		switch {
		case i == w.Sig:
			vs = theme.Cursor
		case v == "x":
			vs = theme.Bad
		case v == "z":
			vs = theme.Warn
		}
		val := vs.Render(lpad(v, valW))
		wave := []rune(sim.RenderSignalRadix(r.Sig, w.View, w.Radix))
		if strings.ContainsRune(string(wave), sim.GlyphBusy) {
			busy = true
		}
		for _, c := range mcols {
			if c < len(wave) {
				wave[c] = '│'
			}
		}
		if w.Cursor >= 0 && w.Cursor < len(wave) {
			wave[w.Cursor] = '┃'
		}
		lines = append(lines, name+" "+val+"  "+colorWave(wave))
		if spaced {
			lines = append(lines, "")
		}
	}
	top := 1
	if len(mcols) > 0 {
		top = 2
	}
	if len(lines) > body+top {
		lines = lines[:body+top] // a trailing spacer line can overflow
	}
	for len(lines) < body+top {
		lines = append(lines, "")
	}

	lines = append(lines, ansi.Truncate(w.info(busy), width, "…"))
	if len(w.Markers) > 0 {
		lines = append(lines, ansi.Truncate(w.markerLine(t), width, "…"))
	}

	// Status: where the cursor is, the scale, the marker and the view.
	status := theme.Cursor.Render("cursor "+w.VCD.FormatTime(t, span)) + theme.Label.Render(" · "+w.VCD.FormatTime(w.View.TimePerCol, span)+"/col")
	rest := fmt.Sprintf(" · view %s – %s of %s · %s", w.VCD.FormatTime(w.View.Start, span), w.VCD.FormatTime(w.View.Start+span, span), w.VCD.FormatTime(w.VCD.EndTime, w.VCD.EndTime), w.Radix)
	if w.Filter != "" {
		rest += fmt.Sprintf(" · filter %q", w.Filter)
	}
	if !w.ShowAll {
		if hidden := len(w.VCD.Signals) - len(sim.Visible(w.VCD)); hidden > 0 {
			rest += fmt.Sprintf(" · %d duplicate names hidden (a)", hidden)
		}
	}
	status += theme.Label.Render(rest)
	lines = append(lines, ansi.Truncate(status, width, "…"))
	return strings.Join(lines, "\n")
}

// info describes the selected signal over the whole dump: edges, period
// and duty cycle for a bit, number of changes for a bus, and when it was
// unknown.
func (w *Waves) info(busy bool) string {
	s := w.selected()
	if s == nil {
		return ""
	}
	full := w.VCD.EndTime
	st := sim.SignalStats(s)
	var parts []string
	switch {
	case st.Transitions == 0:
		parts = append(parts, "constant "+w.value(s, full)+", never changes")
	case s.Width <= 1 && st.Rises+st.Falls > 0:
		parts = append(parts, fmt.Sprintf("%d rising, %d falling edges", st.Rises, st.Falls))
		// A period only means something for a signal that repeats.
		if st.Period > 0 && st.Rises >= 3 {
			p := "period " + w.VCD.FormatTime(st.Period, st.Period)
			if f := w.VCD.Frequency(st.Period); f != "" {
				p += " (" + f + ")"
			}
			if !st.Steady {
				p = "typical " + p
			}
			parts = append(parts, p)
		}
		parts = append(parts, fmt.Sprintf("high %.0f%% of the time", 100*st.HighFrac))
	default:
		parts = append(parts, fmt.Sprintf("%d changes, %s → %s", st.Transitions,
			sim.FormatRadix(st.First, s.Width, s.Kind, w.Radix), sim.FormatRadix(st.Last, s.Width, s.Kind, w.Radix)))
	}
	if st.UnknownTo > 0 && st.UnknownTo < full {
		parts = append(parts, theme.Bad.Render("unknown (x) until "+w.VCD.FormatTime(st.UnknownTo, full)))
	} else if st.Unknown > 0 {
		parts = append(parts, theme.Bad.Render("x or z for "+w.VCD.FormatTime(st.Unknown, full)))
	}
	if busy {
		parts = append(parts, theme.Warn.Render("▞ = too fast for one column, + zooms in"))
	}
	if al := w.Rows[w.Sig].Aliases; len(al) > 0 {
		parts = append(parts, "also named "+strings.Join(al, ", "))
	}
	sep := theme.Label.Render(" · ")
	return theme.Title.Render(baseLabel(s)) + sep + theme.Text.Render(strings.Join(parts, sep))
}

func (w *Waves) value(s *sim.Signal, t uint64) string {
	return sim.FormatRadix(s.ValueAt(t), s.Width, s.Kind, w.Radix)
}

func baseLabel(s *sim.Signal) string {
	n := s.Name
	if i := strings.IndexByte(n, ' '); i > 0 {
		n = n[:i]
	}
	return n
}

// colorWave colours levels and edges green, x red, z and the marker amber,
// bus values in the text colour and the cursor in the accent colour.
func colorWave(rs []rune) string {
	var b strings.Builder
	var run []rune
	cls := -1
	styles := []func(string) string{
		func(s string) string { return theme.Good.Render(s) },   // 0 levels
		func(s string) string { return theme.Bad.Render(s) },    // 1 x
		func(s string) string { return theme.Warn.Render(s) },   // 2 z, marker
		func(s string) string { return theme.Label.Render(s) },  // 3 bus frame
		func(s string) string { return theme.Text.Render(s) },   // 4 bus text
		func(s string) string { return theme.Cursor.Render(s) }, // 5 cursor
	}
	classOf := func(r rune) int {
		switch r {
		case sim.GlyphHigh, sim.GlyphLow, sim.GlyphRise, sim.GlyphFall, sim.GlyphBusy:
			return 0
		case sim.GlyphX:
			return 1
		case sim.GlyphZ, '│':
			return 2
		case sim.GlyphCross, ' ', '…':
			return 3
		case '┃':
			return 5
		}
		return 4
	}
	flush := func() {
		if len(run) > 0 {
			b.WriteString(styles[cls](string(run)))
			run = run[:0]
		}
	}
	for _, r := range rs {
		c := classOf(r)
		if c != cls {
			flush()
			cls = c
		}
		run = append(run, r)
	}
	flush()
	return b.String()
}

func pad(s string, w int) string {
	n := ansi.StringWidth(s)
	if n > w {
		return ansi.Truncate(s, w-1, "") + "…"
	}
	return s + strings.Repeat(" ", w-n)
}

func lpad(s string, w int) string {
	n := ansi.StringWidth(s)
	if n > w {
		return ansi.Truncate(s, w-1, "") + "…"
	}
	return strings.Repeat(" ", w-n) + s
}
