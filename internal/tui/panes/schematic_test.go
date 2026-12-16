package panes

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestSchematicViewsCycle(t *testing.T) {
	s := Schematic{Module: "blink", Zoom: 2, Image: "PICTURE",
		Diagram: " clk ───┐  ┌─────┐\n        └──┤ AND ├──── LED",
		Text:    "module blink\n  counter <= counter + 1'b1"}
	if body := ansi.Strip(s.Body(60, 10)); !strings.Contains(body, "┤ AND ├──── LED") {
		t.Fatalf("diagram should be the default:\n%s", body)
	}
	if !strings.Contains(s.Header(), "diagram") {
		t.Fatal(s.Header())
	}
	s.CycleView()
	if body := ansi.Strip(s.Body(60, 10)); !strings.Contains(body, "counter <= counter + 1'b1") {
		t.Fatalf("text view:\n%s", body)
	}
	s.CycleView()
	if got := s.Body(60, 10); got != "PICTURE" || !strings.Contains(s.Header(), "zoom") {
		t.Fatalf("picture view: %q / %s", got, s.Header())
	}
	s.CycleView()
	if s.View != ViewDiagram {
		t.Fatal("should wrap back to the diagram")
	}
}

func TestSchematicScrollAndTruncate(t *testing.T) {
	var lines []string
	for i := 0; i < 50; i++ {
		lines = append(lines, "line"+strings.Repeat("─", i))
	}
	s := Schematic{Diagram: strings.Join(lines, "\n")}
	body := ansi.Strip(s.Body(20, 5))
	if !strings.Contains(body, "45 more lines") {
		t.Fatalf("expected more-lines hint:\n%s", body)
	}
	for _, l := range strings.Split(body, "\n") {
		if ansi.StringWidth(l) > 20 {
			t.Fatalf("line wider than pane: %q", l)
		}
	}
	s.ScrollBy(1000)
	if s.Scroll != 49 {
		t.Fatalf("scroll clamp: %d", s.Scroll)
	}
	s.ScrollBy(-1000)
	s.ScrollXBy(10)
	if s.ScrollX != 10 {
		t.Fatalf("scrollX: %d", s.ScrollX)
	}
	if body := ansi.Strip(s.Body(20, 3)); strings.Contains(body, "line─") {
		t.Fatalf("horizontal scroll should hide the start:\n%s", body)
	}
	s.ScrollXBy(-100)
	if s.ScrollX != 0 {
		t.Fatalf("scrollX clamp: %d", s.ScrollX)
	}
}
