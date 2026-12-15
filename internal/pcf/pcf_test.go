package pcf

import (
	"strings"
	"testing"
)

const blinkPCF = `# comment
set_io clk     CLK         # external clock
set_io LED     PIN_7       # GPIO16_OUT
set_io LED_en  7_OE        # bare number form
set_io clk_en  osc_en
bogus foo bar
`

func TestParseResolve(t *testing.T) {
	cs, warns, err := Parse(strings.NewReader(blinkPCF))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 4 || len(warns) != 1 {
		t.Fatalf("cs=%v warns=%v", cs, warns)
	}
	if cs[2].Key != "PIN_7_OE" || cs[3].Key != "OSC_EN" {
		t.Fatalf("normalise failed: %+v", cs)
	}
	m, err := Resolve(cs)
	if err != nil {
		t.Fatal(err)
	}
	spec := m.IOSpec()
	wantFrag := []string{
		"EFLX_CLK chip_tile_x=0, chip_tile_y=0, clk_side=W\n    Input=0, pin=clk\n",
		"EFLX_IOB chip_tile_x=0, chip_tile_y=0, chip_x=0, chip_y=25\n   Output=0, pin=clk_en, output_delay=-1\n",
		"EFLX_IOB chip_tile_x=0, chip_tile_y=0, chip_x=31, chip_y=6\n   Output=0, pin=LED, output_delay=-1\n   Output=1, pin=LED_en, output_delay=-1\n",
	}
	for _, f := range wantFrag {
		if !strings.Contains(spec, f) {
			t.Errorf("missing fragment:\n%s", f)
		}
	}
	if !strings.HasSuffix(spec, "chip_x=31, chip_y=31\n") {
		t.Error("last IOB should be (31,31)")
	}
}

func TestCanonicalIOBCount(t *testing.T) {
	// 32 west + 29*4 + 2 (x=24) + 25 east
	if got, want := CanonicalIOBCount(), 32+29*4+2+25; got != want {
		t.Fatalf("got %d want %d", got, want)
	}
}

func TestInputFormat(t *testing.T) {
	m, err := Resolve([]Constraint{{Signal: "btn", Key: "PIN_13_IN"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.IOSpec(), "chip_x=0, chip_y=6\n    Input=0, pin=btn,  input_delay=-1\n") {
		t.Fatal(m.IOSpec())
	}
}

func TestConflictAndUnknown(t *testing.T) {
	if _, err := Resolve([]Constraint{{Signal: "a", Key: "PIN_7"}, {Signal: "b", Key: "PIN_7"}}); err == nil {
		t.Fatal("expected conflict")
	}
	if _, err := Resolve([]Constraint{{Signal: "a", Key: "PIN_10"}}); err == nil {
		t.Fatal("PIN_10 is not a GPIO; expected error")
	}
}

func TestParseShortSetIO(t *testing.T) {
	if _, _, err := Parse(strings.NewReader("set_io clk\n")); err == nil {
		t.Fatal("expected error")
	}
}

func TestPinNumberAndGPIO(t *testing.T) {
	n, ok := PinNumber("PIN_7_OE")
	if !ok || n != 7 || GPIONumber[n] != 16 {
		t.Fatal("PIN_7 should be GPIO16 (FPGA LED)")
	}
}
