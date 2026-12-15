package panes

import (
	"fmt"

	"github.com/AnirudhGirish/shrike-tui/internal/schematic"
	"github.com/AnirudhGirish/shrike-tui/internal/tui/theme"
)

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
	return fmt.Sprintf("Schematic · %s · %s · zoom %.1fx", orDash(s.Module), mode, s.Zoom)
}

// Body renders the image or a status message.
func (s *Schematic) Body() string {
	switch {
	case s.Busy:
		return theme.Title.Render("rendering " + s.Module + "…")
	case s.Image != "":
		return s.Image
	case s.Status != "":
		return s.Status
	default:
		return theme.Label.Render("select a module and press d (or enter) to draw it\n\nv  RTL ↔ synth   +/-  zoom   r  regenerate   o  open SVG in browser")
	}
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}
