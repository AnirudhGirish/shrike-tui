package panes

import (
	"fmt"
	"strings"

	"github.com/AnirudhGirish/shrike-tui/internal/sim"
	"github.com/AnirudhGirish/shrike-tui/internal/tui/theme"
)

// Waves is the interactive timing-diagram pane.
type Waves struct {
	VCD    *sim.VCD
	Path   string
	View   sim.View
	Cursor int // waveform column of the time cursor
	Sig    int // selected signal (scroll anchor)
	fitted bool
}

// Load sets a new dump and fits it on next render.
func (w *Waves) Load(path string, d *sim.VCD) {
	w.VCD, w.Path, w.Cursor, w.Sig, w.fitted = d, path, 0, 0, false
}

func (w *Waves) ensure(cols int) {
	if w.VCD == nil {
		return
	}
	if !w.fitted || w.View.Cols != cols {
		if !w.fitted {
			w.View = sim.FitView(w.VCD, cols)
			w.fitted = true
		}
		w.View.Cols = cols
	}
	if w.Cursor >= cols {
		w.Cursor = cols - 1
	}
}

// Pan moves the window by a quarter screen (dir ±1).
func (w *Waves) Pan(dir int) {
	if w.VCD == nil {
		return
	}
	step := uint64(max(1, w.View.Cols/4)) * w.View.TimePerCol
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

// Zoom halves (in) or doubles (out) the time per column around the cursor.
func (w *Waves) Zoom(in bool) {
	if w.VCD == nil {
		return
	}
	center := w.View.ColTime(w.Cursor)
	if in {
		if w.View.TimePerCol > 1 {
			w.View.TimePerCol /= 2
		}
	} else {
		w.View.TimePerCol *= 2
	}
	off := uint64(w.Cursor) * w.View.TimePerCol
	if center > off {
		w.View.Start = center - off
	} else {
		w.View.Start = 0
	}
}

// Fit resets to show the full dump.
func (w *Waves) Fit() { w.fitted = false }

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

// MoveSignal moves the signal selection.
func (w *Waves) MoveSignal(n int) {
	if w.VCD == nil {
		return
	}
	w.Sig = min(max(0, w.Sig+n), len(w.VCD.Signals)-1)
}

// Render draws the diagram into width×height cells.
func (w *Waves) Render(width, height int) string {
	if w.VCD == nil {
		return theme.Label.Render("no waveform yet — press s to simulate (testbench must call $dumpfile/$dumpvars)")
	}
	nameW := 0
	for _, s := range w.VCD.Signals {
		n := len(s.Name)
		if s.Width > 1 {
			n += 5
		}
		nameW = max(nameW, n)
	}
	nameW = min(nameW, max(8, width/4))
	cols := max(4, width-nameW-1)
	w.ensure(cols)
	rows := height - 2
	sigs := w.VCD.Signals
	start := 0
	if w.Sig >= rows {
		start = w.Sig - rows + 1
	}
	end := min(len(sigs), start+max(0, rows))
	lines := sim.Render(w.VCD, sim.RenderOptions{View: w.View, NameWidth: nameW, Signals: sigs[start:end], Cursor: w.Cursor})
	for i := range lines {
		if i == 0 {
			lines[i] = theme.Label.Render(lines[i])
			continue
		}
		rs := []rune(lines[i])
		cut := min(nameW, len(rs))
		name, wave := string(rs[:cut]), string(rs[cut:])
		ns := theme.Text
		if start+i-1 == w.Sig {
			ns = theme.Cursor
		}
		lines[i] = ns.Render(name) + theme.Good.Render(wave)
	}
	t := w.View.ColTime(w.Cursor)
	var vals []string
	if w.Sig < len(sigs) {
		s := sigs[w.Sig]
		vals = append(vals, fmt.Sprintf("%s = %s", s.Name, sim.FormatValue(s.ValueAt(t), s.Width)))
	}
	status := fmt.Sprintf("t=%d %s  %d/col  %s", t, w.VCD.Timescale, w.View.TimePerCol, strings.Join(vals, " "))
	lines = append(lines, theme.Label.Render(status))
	return strings.Join(lines, "\n")
}
