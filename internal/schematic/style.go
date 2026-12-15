package schematic

import (
	"regexp"
	"strings"
)

// Palette for a theme.
type Palette struct {
	Background, Stroke, Text, Port string
}

// Palettes per theme.
var Palettes = map[Theme]Palette{
	Dark:  {Background: "#111111", Stroke: "#e5e7eb", Text: "#e5e7eb", Port: "#7dd3fc"},
	Light: {Background: "#ffffff", Stroke: "#111111", Text: "#111111", Port: "#0369a1"},
}

var svgOpen = regexp.MustCompile(`(?s)<svg\b[^>]*>`)

const styleMarker = "<!-- shrike-tui theme -->"

// StyleSVG injects a theme <style> block and a background rectangle right
// after the root <svg> tag. resvg does not paint CSS backgrounds, so the
// explicit rect is required. Idempotent: an already-styled SVG is restyled.
func StyleSVG(svg string, theme Theme) string {
	if i := strings.Index(svg, styleMarker); i >= 0 {
		if j := strings.Index(svg[i:], "<!-- /shrike-tui theme -->"); j >= 0 {
			svg = svg[:i] + svg[i+j+len("<!-- /shrike-tui theme -->"):]
		}
	}
	p, ok := Palettes[theme]
	if !ok {
		p = Palettes[Dark]
	}
	loc := svgOpen.FindStringIndex(svg)
	if loc == nil {
		return svg
	}
	block := styleMarker + `<style>
svg, g, path, line, polyline, polygon, rect, circle, ellipse { stroke: ` + p.Stroke + ` !important; }
text, tspan { fill: ` + p.Text + ` !important; stroke: none !important; font-family: monospace; }
.inputExt path, .outputExt path, .inputExt polygon, .outputExt polygon { stroke: ` + p.Port + ` !important; }
circle, .splitjoinBody, rect.splitjoinBody, .junction { fill: ` + p.Stroke + ` !important; }
</style><rect x="-10000" y="-10000" width="20000" height="20000" fill="` + p.Background + `" stroke="none" style="stroke:none!important;fill:` + p.Background + `!important"/><!-- /shrike-tui theme -->`
	return svg[:loc[1]] + block + svg[loc[1]:]
}
