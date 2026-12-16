package panes

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/AnirudhGirish/shrike-tui/internal/schematic"
	"github.com/AnirudhGirish/shrike-tui/internal/tui/theme"
)

// SchView is how the schematic pane shows a module.
type SchView int

const (
	// ViewDiagram draws boxes and wires with box-drawing characters
	// (schematic.Diagram). Default: legible in any terminal.
	ViewDiagram SchView = iota
	// ViewText lists registers, logic and outputs as expressions
	// (schematic.Describe).
	ViewText
	// ViewPicture shows the rasterized netlistsvg drawing as character
	// blocks; `o` opens the sharp SVG in the system viewer.
	ViewPicture
)

func (v SchView) String() string {
	return [...]string{"diagram", "text", "picture"}[v]
}

// Schematic holds the live circuit-diagram state.
type Schematic struct {
	Mode   schematic.Mode
	Theme  schematic.Theme
	Zoom   float64
	Art    schematic.Artifacts
	Module string
	Image  string // rendered terminal text for the current pane size
	Status string
	Busy   bool
	ImgW   int
	ImgH   int

	View    SchView
	Diagram string // schematic.Diagram output, or why it could not be drawn
	Text    string // schematic.Describe output
	Scroll  int
	ScrollX int
}

// CycleView steps diagram → text → picture.
func (s *Schematic) CycleView() {
	s.View = (s.View + 1) % 3
	s.Scroll, s.ScrollX = 0, 0
}

func (s *Schematic) current() string {
	switch s.View {
	case ViewDiagram:
		return s.Diagram
	case ViewText:
		return s.Text
	}
	return ""
}

// ScrollBy moves the diagram/text view vertically, clamped to its length.
func (s *Schematic) ScrollBy(n int) {
	lines := strings.Count(s.current(), "\n") + 1
	s.Scroll = min(max(0, s.Scroll+n), max(0, lines-1))
}

// ScrollXBy moves the view sideways (for diagrams wider than the pane).
func (s *Schematic) ScrollXBy(n int) {
	w := 0
	for _, l := range strings.Split(s.current(), "\n") {
		w = max(w, ansi.StringWidth(l))
	}
	s.ScrollX = min(max(0, s.ScrollX+n), max(0, w-1))
}

// ToggleMode switches RTL ↔ Synth.
func (s *Schematic) ToggleMode() {
	if s.Mode == schematic.Synth {
		s.Mode = schematic.RTL
	} else {
		s.Mode = schematic.Synth
	}
}

// ZoomBy multiplies the rasterization zoom within [0.5, 8].
func (s *Schematic) ZoomBy(f float64) {
	s.Zoom = min(8, max(0.5, s.Zoom*f))
}

// Header returns the pane title.
func (s *Schematic) Header() string {
	mode := "RTL gates"
	if s.Mode == schematic.Synth {
		mode = "synthesized"
	}
	if s.View == ViewPicture {
		return fmt.Sprintf("Schematic · %s · %s · picture · zoom %.1fx", orDash(s.Module), mode, s.Zoom)
	}
	return fmt.Sprintf("Schematic · %s · %s · %s", orDash(s.Module), mode, s.View)
}

// Body renders the current view or a status message, sized to w×h cells.
func (s *Schematic) Body(w, h int) string {
	switch {
	case s.Busy:
		return theme.Title.Render("rendering " + s.Module + "…")
	case s.View == ViewDiagram && s.Diagram != "":
		return s.scrolled(s.Diagram, w, h, diagramStyle)
	case s.View == ViewText && s.Text != "":
		return s.scrolled(s.Text, w, h, textStyle)
	case s.View == ViewPicture && s.Image != "":
		return s.Image
	case s.Status != "":
		return s.Status
	default:
		return theme.Label.Render("select a module and press d (or enter) to draw it\n\nt  diagram → text → picture   v  RTL ↔ synth   o  open the SVG in your image viewer")
	}
}

func textStyle(l string) string {
	switch {
	case strings.HasPrefix(l, "module "):
		return theme.Title.Render(l)
	case l != "" && !strings.HasPrefix(l, " "):
		return theme.Key.Render(l)
	}
	return theme.Text.Render(l)
}

// diagramStyle colours wires dim and box contents bright, so names stand
// out from the lines around them.
func diagramStyle(l string) string {
	if strings.HasPrefix(l, "← x") || strings.HasPrefix(l, "┼  ") || strings.HasPrefix(l, ">  ") || strings.Contains(l, "too many to draw") {
		return theme.Label.Render(l)
	}
	var b strings.Builder
	var run []rune
	wire := false
	flush := func() {
		if len(run) == 0 {
			return
		}
		if wire {
			b.WriteString(theme.Label.Render(string(run)))
		} else {
			b.WriteString(theme.Text.Render(string(run)))
		}
		run = run[:0]
	}
	for _, r := range l {
		isWire := strings.ContainsRune("─│┌┐└┘├┤┬┴┼", r)
		if isWire != wire {
			flush()
			wire = isWire
		}
		run = append(run, r)
	}
	flush()
	return b.String()
}

func (s *Schematic) scrolled(src string, w, h int, style func(string) string) string {
	lines := strings.Split(src, "\n")
	start := min(s.Scroll, max(0, len(lines)-1))
	end := min(len(lines), start+h)
	var out []string
	for _, l := range lines[start:end] {
		if s.ScrollX > 0 {
			l = ansi.Cut(l, s.ScrollX, s.ScrollX+w+1)
		}
		if ansi.StringWidth(l) > w {
			l = ansi.Truncate(l, w-1, "") + "›"
		}
		out = append(out, style(l))
	}
	if end < len(lines) && len(out) > 0 {
		out[len(out)-1] = theme.Label.Render(ansi.Truncate(fmt.Sprintf("… %d more lines (J / pgdn)", len(lines)-end), w, "…"))
	}
	return strings.Join(out, "\n")
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}
