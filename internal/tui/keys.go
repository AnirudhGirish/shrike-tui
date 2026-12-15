package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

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
	{"o", "open schematic SVG externally"},
	{"x / esc", "cancel running job"},
	{"?", "toggle this help"},
	{"q / ctrl+c", "quit"},
}

var contextKeys = map[tab][]binding{
	tabSchematic: {{"v", "RTL ↔ synth view"}, {"+ / -", "zoom"}, {"r", "regenerate (bypass cache)"}, {"enter", "draw"}},
	tabWaves:     {{"h / l", "move cursor (pans at edges)"}, {"H / L", "pan"}, {"+ / -", "zoom time"}, {"0", "fit"}, {"g", "open .vcd in GTKWave/Surfer"}},
	tabSerial:    {{"c", "connect / disconnect"}, {"[ / ]", "baud rate"}, {"i", "focus input (esc to leave)"}, {"C", "clear"}},
	tabDoctor:    {{"r", "re-run checks"}, {"g", "set Go Configure path"}, {"w", "install board firmware"}, {"p", "probe board"}},
	tabWorkspace: {{"pgup/pgdn", "scroll output"}, {"c", "clear output"}},
}

func helpView(t tab, w, h int) string {
	var b strings.Builder
	b.WriteString(theme.Title.Render("shrike-tui keys") + "\n\n")
	for _, k := range globalKeys {
		b.WriteString(theme.Key.Render(padRight(k.key, 12)) + theme.Text.Render(k.desc) + "\n")
	}
	if ck := contextKeys[t]; len(ck) > 0 {
		b.WriteString("\n" + theme.Title.Render(tabNames[t]) + "\n")
		for _, k := range ck {
			b.WriteString(theme.Key.Render(padRight(k.key, 12)) + theme.Text.Render(k.desc) + "\n")
		}
	}
	b.WriteString("\n" + theme.Label.Render("Only volatile SRAM bitstreams are ever flashed — OTP is never touched."))
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(theme.Accent).Padding(1, 2).Render(b.String())
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
}

func padRight(s string, n int) string {
	w := lipgloss.Width(s) // display width: "↑↓" is 2 cells but 6 bytes
	if w >= n {
		return s + " "
	}
	return s + strings.Repeat(" ", n-w)
}
