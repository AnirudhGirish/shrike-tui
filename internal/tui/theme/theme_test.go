package theme

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestBoxExactSize(t *testing.T) {
	for _, sz := range [][2]int{{10, 3}, {40, 8}, {100, 30}} {
		b := Box("A very long title that will not fit", "line one\n"+strings.Repeat("x", 500)+"\n\x1b[31mred\x1b[0m", sz[0], sz[1], true)
		lines := strings.Split(b, "\n")
		if len(lines) != sz[1] {
			t.Fatalf("%v: %d lines", sz, len(lines))
		}
		for _, l := range lines {
			if w := lipgloss.Width(l); w != sz[0] {
				t.Fatalf("%v: width %d: %q", sz, w, l)
			}
		}
	}
}

func TestGauge(t *testing.T) {
	g := Gauge("LUT", 560, 1120, 10, "", true)
	if !strings.Contains(g, "560/1120") || strings.Count(g, "█") != 5 {
		t.Fatal(g)
	}
	if !strings.Contains(Gauge("LUT", 0, 1120, 4, "", false), "–/1120") {
		t.Fatal("unknown gauge")
	}
}

func TestList(t *testing.T) {
	out := List([]string{"a", "b", "c", "d"}, 3, 2, true)
	if strings.Contains(out, "  a") || !strings.Contains(out, "d") {
		t.Fatal(out)
	}
}
