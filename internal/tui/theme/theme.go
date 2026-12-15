// Package theme holds the shrike-tui Lipgloss palette and layout helpers.
package theme

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/AnirudhGirish/shrike-tui/internal/toolchain"
)

// Palette.
var (
	Accent = lipgloss.Color("#7dd3fc")
	FG     = lipgloss.Color("#e5e7eb")
	Muted  = lipgloss.Color("#6b7280")
	Border = lipgloss.Color("#374151")
	OK     = lipgloss.Color("#22c55e")
	Amber  = lipgloss.Color("#f59e0b")
	Red    = lipgloss.Color("#ef4444")
	BG     = lipgloss.Color("#111111")
)

// Styles.
var (
	Title     = lipgloss.NewStyle().Foreground(Accent).Bold(true)
	Label     = lipgloss.NewStyle().Foreground(Muted)
	Text      = lipgloss.NewStyle().Foreground(FG)
	Good      = lipgloss.NewStyle().Foreground(OK)
	Warn      = lipgloss.NewStyle().Foreground(Amber)
	Bad       = lipgloss.NewStyle().Foreground(Red)
	Key       = lipgloss.NewStyle().Foreground(Accent).Bold(true)
	Selected  = lipgloss.NewStyle().Foreground(BG).Background(Accent).Bold(true)
	Cursor    = lipgloss.NewStyle().Foreground(Accent).Bold(true)
	TabActive = lipgloss.NewStyle().Foreground(BG).Background(Accent).Bold(true).Padding(0, 1)
	TabIdle   = lipgloss.NewStyle().Foreground(Muted).Padding(0, 1)
	Pill      = lipgloss.NewStyle().Foreground(BG).Background(OK).Padding(0, 1)
	PillOff   = lipgloss.NewStyle().Foreground(FG).Background(Border).Padding(0, 1)
)

// LevelStyle returns the gauge color for a utilization level.
func LevelStyle(pct float64) lipgloss.Style {
	switch toolchain.Level(pct) {
	case 2:
		return Bad
	case 1:
		return Warn
	default:
		return Good
	}
}

// Gauge renders "LUT ▕██░░░░▏ 423/1120".
func Gauge(label string, used, capacity, barWidth int, unit string, known bool) string {
	if !known {
		return Label.Render(fmt.Sprintf("%s ▕%s▏ –/%d%s", label, strings.Repeat("·", barWidth), capacity, unit))
	}
	pct := toolchain.Pct(used, capacity)
	n := int(pct / 100 * float64(barWidth))
	if n > barWidth {
		n = barWidth
	}
	if used > 0 && n == 0 {
		n = 1
	}
	st := LevelStyle(pct)
	return Label.Render(label+" ▕") + st.Render(strings.Repeat("█", n)) + Label.Render(strings.Repeat("░", barWidth-n)+"▏ ") +
		st.Render(fmt.Sprintf("%d/%d%s", used, capacity, unit))
}

// Fit truncates each line to w cells and pads/clips to exactly h lines.
func Fit(content string, w, h int) string {
	if w < 1 || h < 1 {
		return ""
	}
	lines := strings.Split(content, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for i, l := range lines {
		if ansi.StringWidth(l) > w {
			l = ansi.Truncate(l, w, "…")
		}
		lines[i] = l + strings.Repeat(" ", max(0, w-ansi.StringWidth(l)))
	}
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	return strings.Join(lines, "\n")
}

// Box draws a titled, bordered pane of exactly w×h cells.
func Box(title, content string, w, h int, active bool) string {
	if w < 4 || h < 3 {
		return Fit("", max(w, 0), max(h, 0))
	}
	bc := Border
	if active {
		bc = Accent
	}
	b := lipgloss.NormalBorder()
	inner := Fit(content, w-2, h-2)
	st := lipgloss.NewStyle().Foreground(bc)
	t := ""
	if title != "" {
		ts := Label
		if active {
			ts = Title
		}
		t = ts.Render(" " + title + " ")
	}
	tw := ansi.StringWidth(t)
	if tw > w-4 {
		t = ansi.Truncate(t, w-4, "")
		tw = ansi.StringWidth(t)
	}
	top := st.Render(b.TopLeft+b.Top) + t + st.Render(strings.Repeat(b.Top, max(0, w-3-tw))+b.TopRight)
	var out []string
	out = append(out, top)
	for _, l := range strings.Split(inner, "\n") {
		out = append(out, st.Render(b.Left)+l+st.Render(b.Right))
	}
	out = append(out, st.Render(b.BottomLeft+strings.Repeat(b.Bottom, w-2)+b.BottomRight))
	return strings.Join(out, "\n")
}

// List renders items with a highlighted cursor, scrolled to keep it visible.
func List(items []string, cursor, h int, focused bool) string {
	if h < 1 {
		return ""
	}
	start := 0
	if cursor >= h {
		start = cursor - h + 1
	}
	var out []string
	for i := start; i < len(items) && i < start+h; i++ {
		if i == cursor {
			if focused {
				out = append(out, Selected.Render("› "+items[i]))
			} else {
				out = append(out, Cursor.Render("› "+items[i]))
			}
		} else {
			out = append(out, Text.Render("  "+items[i]))
		}
	}
	return strings.Join(out, "\n")
}
