package panes

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/AnirudhGirish/shrike-tui/internal/sim"
)

func TestWavesFilterKeepsHeadings(t *testing.T) {
	d, err := sim.ParseVCD(strings.NewReader(`$timescale 1ns $end
$scope module tb $end
$var wire 1 ! clk $end
$scope module dut $end
$var wire 1 " carry $end
$var wire 1 # sum $end
$upscope $end
$upscope $end
$enddefinitions $end
#0
0!
0"
0#
#5
1!
1"
#10
`))
	if err != nil {
		t.Fatal(err)
	}
	var w Waves
	w.Load("t.vcd", d)
	w.SetFilter("CAR")
	var got []string
	for _, r := range w.Rows {
		got = append(got, r.Label())
	}
	if strings.Join(got, ",") != "tb,dut,carry" || w.Selected().Name != "carry" {
		t.Fatalf("filtered rows %v, selected %v", got, w.Selected())
	}
	w.SetFilter("")
	if len(w.Rows) != 5 {
		t.Fatalf("unfiltered rows %d", len(w.Rows))
	}
	_ = w.Render(100, 20)
	if mk, added, ok := w.AddMarker(); !ok || !added || mk.Label != 'A' {
		t.Fatalf("first marker %v %v %v", mk, added, ok)
	}
	if _, added, _ := w.AddMarker(); added {
		t.Fatal("a second marker in the same column")
	}
	w.MoveCursor(5)
	w.AddMarker() // B at 5 ns
	w.MoveCursor(3)
	w.AddMarker() // C at 8 ns
	w.MoveCursor(1)
	out := w.Render(100, 20)
	for _, want := range []string{"markers A 0 ns", "B 5 ns (+5 ns, 200 MHz)", "C 8 ns (+3 ns", "A→C 8 ns", "cursor C+1 ns"} {
		if !strings.Contains(ansiStrip(out), want) {
			t.Fatalf("marker line missing %q:\n%s", want, ansiStrip(out))
		}
	}
	if m, _ := w.RemoveLastMarker(); m.Label != 'C' {
		t.Fatalf("removed %c, want C (the last placed)", m.Label)
	}
	w.Home()
	if m, _ := w.RemoveNearestMarker(); m.Label != 'A' {
		t.Fatalf("removed %c, want A (nearest the cursor)", m.Label)
	}
	w.AddMarker() // reuses A
	if w.Markers[0].Label != 'A' || len(w.Markers) != 2 {
		t.Fatalf("markers %v", w.Markers)
	}
	if mk, ok := w.JumpMarker(1); !ok || mk.Label != 'B' || w.CursorTime() != 5 {
		t.Fatalf("jump to next marker: %v %v at %d", mk, ok, w.CursorTime())
	}
	if n := w.ClearMarkers(); n != 2 || len(w.Markers) != 0 {
		t.Fatal("clear")
	}
}

func ansiStrip(s string) string { return ansi.Strip(s) }

// A jump puts the cursor at the exact time of the change, even when a
// column spans more than one time unit, so markers measure exactly.
func TestCursorKeepsExactJumpTime(t *testing.T) {
	d, err := sim.ParseVCD(strings.NewReader("$timescale 1ns $end\n$scope module t $end\n$var wire 1 ! a $end\n$upscope $end\n$enddefinitions $end\n#0\n0!\n#30\n1!\n#70\n0!\n#100\n"))
	if err != nil {
		t.Fatal(err)
	}
	var w Waves
	w.Load("t.vcd", d)
	_ = w.Render(60, 12) // about 2–3 ns per column
	w.JumpChange(1)
	w.AddMarker()
	w.JumpChange(1)
	w.AddMarker()
	if w.Markers[0].Time != 30 || w.Markers[1].Time != 70 {
		t.Fatalf("markers at %d and %d, want 30 and 70", w.Markers[0].Time, w.Markers[1].Time)
	}
	w.MoveCursor(1)
	if w.CursorTime() == 70 {
		t.Fatal("moving the cursor kept the jump time")
	}
	if w.JumpChange(-1); w.CursorTime() != 70 {
		t.Fatalf("[ back to the change: %d", w.CursorTime())
	}
}
