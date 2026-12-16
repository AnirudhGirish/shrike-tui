package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/AnirudhGirish/shrike-tui/internal/sim"
)

// Every tab and overlay must fill the terminal exactly, at any size,
// without panicking: no line wider than the screen, no extra lines.
func TestLayoutAllSizes(t *testing.T) {
	m := simulated(t, "adder")
	m.waves.Markers = nil
	m = update(t, m, key("m"))
	m = update(t, m, key("]"))
	m = update(t, m, key("m"))
	m.files.ToggleModule()
	for _, sz := range [][2]int{{20, 5}, {40, 10}, {80, 24}, {100, 30}, {120, 38}, {220, 70}} {
		mm, _ := m.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		m := mm.(Model)
		for _, view := range []string{"1", "2", "3", "4", "5", "?", ","} {
			name := fmt.Sprintf("%dx%d/%s", sz[0], sz[1], view)
			v := m
			switch view {
			case "?":
				v.help = true
			case ",":
				v.settingsOpen = true
			default:
				v.tab = tab(view[0] - '1')
			}
			var out string
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("%s: panic %v", name, r)
					}
				}()
				out = v.View()
			}()
			lines := strings.Split(out, "\n")
			if sz[1] >= 10 && len(lines) != sz[1] {
				t.Errorf("%s: %d lines, want %d", name, len(lines), sz[1])
			}
			for i, l := range lines {
				if w := lipgloss.Width(l); w > sz[0] {
					t.Errorf("%s: line %d is %d wide (max %d): %q", name, i, w, sz[0], plain(l))
					break
				}
			}
		}
	}
}

// Degenerate dumps must not panic or divide by zero.
func TestWavesDegenerateDumps(t *testing.T) {
	for name, src := range map[string]string{
		"no signals":  "$timescale 1ns $end\n$enddefinitions $end\n#0\n",
		"zero length": "$timescale 1ns $end\n$scope module t $end\n$var wire 1 ! a $end\n$upscope $end\n$enddefinitions $end\n#0\n0!\n",
		"constant":    "$timescale 1ns $end\n$scope module t $end\n$var wire 4 ! n $end\n$upscope $end\n$enddefinitions $end\n#0\nb1 !\n#100\n",
	} {
		d, err := sim.ParseVCD(strings.NewReader(src))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		m := simulated(t, "adder")
		m.waves.Load("x.vcd", d)
		for _, k := range []string{"]", "[", "}", "{", "m", "m", "'", "\"", "u", "M", "C", "+", "-", "0", "l", "h", "j", "k", "/", "q", "esc", "r", "a", "z"} {
			m = update(t, m, key(k))
			_ = m.View()
		}
	}
}
