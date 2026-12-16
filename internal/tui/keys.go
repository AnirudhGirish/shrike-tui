package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/AnirudhGirish/shrike-tui/internal/tui/theme"
)

type binding struct{ key, desc string }

var globalKeys = []binding{
	{"1-5", "switch view"},
	{"tab", "switch focus / list"},
	{"↑↓ / jk", "move"},
	{"e", "edit selected file in $EDITOR"},
	{"s", "simulate (iverilog + vvp)"},
	{"d", "draw schematic for selected module"},
	{"b", "build SRAM bitstream"},
	{"f", "flash SRAM bitstream to board"},
	{"P", "toggle persist (main.py) for flash"},
	{"o", "open the schematic SVG externally"},
	{"x / esc", "cancel running job"},
	{",", "settings (saved to config.toml)"},
	{"?", "toggle this help"},
	{"q / ctrl+c", "quit"},
}

var contextKeys = map[tab][]binding{
	tabSchematic: {{"t", "diagram → text → picture"}, {"J/K  H/L", "scroll down/up, left/right"}, {"v", "RTL ↔ synth view"}, {"+ / -", "zoom picture"}, {"r", "regenerate (bypass cache)"}, {"enter", "draw"}},
	tabWaves: {
		{"h / l", "move the cursor (shift: faster)"},
		{"[ / ]", "previous / next change of this signal"},
		{"{ / }", "previous / next change on any signal"},
		{"j / k", "select a signal"},
		{"+ / -", "zoom time around the cursor"},
		{"H / L", "pan a quarter screen"},
		{"Home / End", "start / end of the dump"},
		{"0", "fit the whole dump"},
		{"m", "add a marker (A, B, C…) at the cursor"},
		{"' / \"", "jump to the next / previous marker"},
		{"u", "remove the last marker placed"},
		{"M", "remove the marker nearest the cursor"},
		{"C", "remove all markers"},
		{"/", "filter signals by name (esc clears)"},
		{"r", "number format: auto, hex, dec, bin"},
		{"a", "one row per wire / every name"},
		{"z", "hide or show the $display output"},
		{"g", "open the .vcd in Surfer or GTKWave"},
	},
	tabSerial: {{"c", "connect / disconnect"}, {"[ / ]", "baud rate"}, {"i", "focus input (esc to leave)"}, {"C", "clear"}},
	tabDoctor: {{"r", "re-run checks"}, {"g", "set Go Configure path"}, {"w", "install board firmware"}, {"p", "probe board"}},
	tabWorkspace: {
		{"j / k", "move; past the end of Files you enter Modules"},
		{"tab", "switch between Files and Modules"},
		{"enter", "file: edit it · module: open its details"},
		{"→ / ←", "module: open / close · file: preview"},
		{"v / space", "preview the file (follows the selection)"},
		{"J / K", "scroll the preview or the output"},
		{"e", "edit (a module opens at its line)"},
		{"esc", "close the preview"},
		{"c", "clear the output"},
	},
}

func helpView(t tab, w, h, scroll int) string {
	section := func(title string, keys []binding, keyW int) string {
		var b strings.Builder
		b.WriteString(theme.Title.Render(title) + "\n")
		for _, k := range keys {
			b.WriteString(theme.Key.Render(padRight(k.key, keyW)) + theme.Text.Render(k.desc) + "\n")
		}
		return strings.TrimRight(b.String(), "\n")
	}
	left := section("Everywhere", globalKeys, 13)
	body := left
	if ck := contextKeys[t]; len(ck) > 0 {
		right := section(tabNames[t], ck, 13)
		// Side by side when there is room, else stacked.
		if lipgloss.Width(left)+lipgloss.Width(right)+10 <= w {
			body = lipgloss.JoinHorizontal(lipgloss.Top, left, "    ", right)
		} else {
			body = left + "\n\n" + right
		}
	}
	body += "\n\n" + theme.Label.Render("Only volatile SRAM bitstreams are ever flashed.") + "\n" + theme.Label.Render("OTP is never touched.  ? or esc closes")
	return overlay(body, w, h, scroll, false)
}

// overlay draws content in a rounded box centred in w×h. When it does not
// fit, it shows a window of lines starting at (or, with follow, around)
// line at, with "more" hints; lines too wide are cut.
func overlay(content string, w, h, at int, follow bool) string {
	lines := strings.Split(content, "\n")
	innerW := max(1, w-6) // border + padding
	innerH := max(1, h-2)
	if len(lines) > innerH {
		rows := max(1, innerH-1) // one row for the hint
		start := at
		if follow {
			start = at - rows/2
		}
		start = min(max(0, start), len(lines)-rows)
		hint := ""
		if start > 0 {
			hint += "↑ more  "
		}
		if start+rows < len(lines) {
			hint += "↓ more  "
		}
		lines = append(lines[start:start+rows:start+rows], theme.Label.Render(hint+"(j/k scroll)"))
	}
	for i, l := range lines {
		if lipgloss.Width(l) > innerW {
			lines[i] = ansi.Truncate(l, innerW-1, "…")
		}
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(theme.Accent).Padding(0, 2).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
}

func padRight(s string, n int) string {
	w := lipgloss.Width(s) // display width: "↑↓" is 2 cells but 6 bytes
	if w >= n {
		return s + " "
	}
	return s + strings.Repeat(" ", n-w)
}
