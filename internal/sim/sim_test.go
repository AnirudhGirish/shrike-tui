package sim

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/AnirudhGirish/shrike-tui/internal/execx"
)

func fixture(t *testing.T) *VCD {
	t.Helper()
	_, self, _, _ := runtime.Caller(0)
	d, err := LoadVCD(filepath.Join(filepath.Dir(self), "..", "..", "testdata", "counter.vcd"))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestParseVCD(t *testing.T) {
	d := fixture(t)
	if d.Timescale != "1ns" || d.EndTime != 40 {
		t.Fatalf("timescale %q end %d", d.Timescale, d.EndTime)
	}
	if len(d.Signals) != 5 {
		t.Fatalf("got %d signals", len(d.Signals))
	}
	clk := d.Find("tb.dut.clk")
	if clk == nil || clk.Code != "!" || len(clk.Changes) != 9 {
		t.Fatalf("clk alias %+v", clk)
	}
	cnt := d.Find("count")
	if cnt.Width != 8 || cnt.Scope != "tb" {
		t.Fatalf("%+v", cnt.Var)
	}
	if got := cnt.ValueAt(0); got != "x" {
		t.Errorf("count@0 = %q", got)
	}
	if got := FormatValue(cnt.ValueAt(27), 8); got != "0x02" {
		t.Errorf("count@27 = %q", got)
	}
	if d.Find("en").ValueAt(3) != "z" {
		t.Error("en should be z at t=3")
	}
}

func TestRenderGolden(t *testing.T) {
	d := fixture(t)
	v := View{Start: 0, TimePerCol: 5, Cols: 9}
	got := map[string]string{
		"clk":   RenderSignal(d.Find("clk"), v),
		"rst":   RenderSignal(d.Find("rst"), v),
		"en":    RenderSignal(d.Find("en"), v),
		"count": RenderSignal(d.Find("count"), View{Start: 0, TimePerCol: 2, Cols: 20}),
	}
	want := map[string]string{
		"clk":   "▁▞▞▞▞▞▞▞▞", // changes every column: busy at this zoom
		"rst":   "▔▔╲▁▁▁▁▁▁",
		"en":    "──▔▔▔▔▔▔▔",
		"count": "╳ x  ╳0…╳0x01╳0x02╳…",
	}
	for k := range want {
		if got[k] != want[k] {
			t.Errorf("%s:\n got  %q\n want %q", k, got[k], want[k])
		}
	}
	lines := Render(d, RenderOptions{View: v, Signals: []*Signal{d.Find("clk")}, Cursor: 2})
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "    ╷0 ") || lines[1] != "clk ▁▞┃▞▞▞▞▞▞" {
		t.Errorf("render:\n%q", lines)
	}
}

func TestFormatValue(t *testing.T) {
	cases := map[[2]string]string{
		{"101", "8"}:  "0x05",
		{"1x01", "4"}: "x",
		{"zzzz", "4"}: "z",
		{"1", "1"}:    "1",
		{"r3.5", "1"}: "3.5",
	}
	for in, want := range cases {
		w := 1
		if in[1] == "8" {
			w = 8
		} else if in[1] == "4" {
			w = 4
		}
		if got := FormatValue(in[0], w); got != want {
			t.Errorf("%v => %q want %q", in, got, want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, bad := range []string{"hello world", "$scope module x", "$var wire x ! a $end $enddefinitions $end"} {
		if _, err := ParseVCD(strings.NewReader(bad)); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}

func TestFitView(t *testing.T) {
	d := fixture(t)
	v := FitView(d, 10)
	if v.ColTime(9) < 36 || v.TimePerCol == 0 {
		t.Fatalf("%+v", v)
	}
}

func TestRunWithFakeRunner(t *testing.T) {
	dir := t.TempDir()
	f := &execx.Fake{Handler: func(c execx.Cmd, sink execx.Sink) (string, error) {
		if strings.HasSuffix(c.Name, "vvp") {
			os.WriteFile(filepath.Join(c.Dir, "tb_main.vcd"), []byte("$enddefinitions $end\n"), 0o644)
			return "PASS: all 8 rows correct", nil
		}
		return "", nil
	}}
	res, err := Run(context.Background(), f, Options{Iverilog: "iverilog", VVP: "vvp", Sources: []string{"a.v"}, Testbench: []string{"tb.v"}, Top: "tb_main", WorkDir: dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Passed || filepath.Base(res.VCD) != "tb_main.vcd" {
		t.Fatalf("%+v", res)
	}
	args := strings.Join(f.Calls[0].Args, " ")
	if !strings.Contains(args, "-s tb_main") || !strings.Contains(args, "a.v tb.v") {
		t.Fatal(args)
	}
	if _, err := Run(context.Background(), f, Options{}, nil); err != ErrMissingTool {
		t.Fatal("expected ErrMissingTool")
	}
}

// TestRealIverilog runs the adder template end-to-end when iverilog exists.
func TestRealIverilog(t *testing.T) {
	iv, err1 := exec.LookPath("iverilog")
	vvp, err2 := exec.LookPath("vvp")
	if err1 != nil || err2 != nil {
		t.Skip("iverilog/vvp not installed")
	}
	_, self, _, _ := runtime.Caller(0)
	tpl := filepath.Join(filepath.Dir(self), "..", "..", "templates", "adder")
	res, err := Run(context.Background(), execx.OS{}, Options{
		Iverilog: iv, VVP: vvp,
		Sources:   []string{filepath.Join(tpl, "ffpga/src/half_adder.v"), filepath.Join(tpl, "ffpga/src/full_adder.v")},
		Testbench: []string{filepath.Join(tpl, "tb/tb_main.v")}, Top: "tb_main", WorkDir: t.TempDir(),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Passed || res.VCD == "" {
		t.Fatalf("%+v", res)
	}
	d, err := LoadVCD(res.VCD)
	if err != nil {
		t.Fatal(err)
	}
	if d.Find("sum") == nil {
		t.Fatal("sum not in dump")
	}
}

func TestRowsGroupAliases(t *testing.T) {
	src := `$timescale 1ps $end
$scope module tb $end
$var reg 1 ! a $end
$var integer 32 " i [31:0] $end
$scope module dut $end
$var wire 1 ! a $end
$var wire 1 # s1 $end
$scope module ha0 $end
$var wire 1 ! a $end
$upscope $end
$upscope $end
$upscope $end
$enddefinitions $end
#0
0!
b0 "
0#
#10000
1!
b11111111111111111111111111111110 "
#20000
1#
`
	d, err := ParseVCD(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	rows := Rows(d, false)
	var got []string
	for _, r := range rows {
		got = append(got, fmt.Sprintf("%v:%d:%s", r.Header, r.Depth, r.Label()))
	}
	want := "true:0:tb false:0:a false:0:i[31:0] true:1:dut false:1:s1"
	if strings.Join(got, " ") != want {
		t.Fatalf("rows:\n got  %s\n want %s", strings.Join(got, " "), want)
	}
	if a := rows[1].Aliases; len(a) != 2 || a[0] != "tb.dut.a" || a[1] != "tb.dut.ha0.a" {
		t.Fatalf("aliases: %v", a)
	}
	if n := len(Rows(d, true)); n != 8 {
		t.Fatalf("all rows: %d", n)
	}
	if got := d.FormatTime(20000, 20000); got != "20 ns" {
		t.Fatalf("FormatTime: %s", got)
	}
	if got := d.FormatTime(1500, 20000); got != "1.5 ns" {
		t.Fatalf("FormatTime: %s", got)
	}
	i := d.Find("i")
	if got := FormatRadix(i.ValueAt(20000), 32, "integer", RadixAuto); got != "-2" {
		t.Fatalf("signed integer: %s", got)
	}
	if got := FormatRadix("101", 8, "reg", RadixAuto); got != "0x05" {
		t.Fatalf("auto hex: %s", got)
	}
	if got := FormatRadix("101", 8, "reg", RadixBin); got != "0b00000101" {
		t.Fatalf("bin: %s", got)
	}
	if got := FormatRadix("101", 8, "reg", RadixDec); got != "5" {
		t.Fatalf("dec: %s", got)
	}
	a := d.Find("a")
	if tm, ok := a.NextChange(0); !ok || tm != 10000 {
		t.Fatalf("next change: %d %v", tm, ok)
	}
	if tm, ok := a.PrevChange(15000); !ok || tm != 10000 {
		t.Fatalf("prev change: %d %v", tm, ok)
	}
	if _, ok := a.NextChange(10000); ok {
		t.Fatal("no change after 10000")
	}
	if v := FitView(d, 7); v.TimePerCol != 3000 {
		t.Fatalf("nice fit: %d", v.TimePerCol)
	}
	r := d.TimeRuler(View{TimePerCol: 1000, Cols: 40})
	if !strings.HasPrefix(r, "╷0 ns") || !strings.Contains(r, "╷10 ns") {
		t.Fatalf("ruler: %q", r)
	}
}

func TestBusyColumnsDoNotAlias(t *testing.T) {
	src := "$timescale 1ns $end\n$scope module tb $end\n$var reg 1 ! clk $end\n$upscope $end\n$enddefinitions $end\n"
	for i := 0; i <= 200; i += 10 {
		src += fmt.Sprintf("#%d\n%d!\n", i, (i/10)%2)
	}
	d, err := ParseVCD(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	// 20 ns per column samples the 20 ns clock at the same phase every
	// time; it must not look like a flat line.
	got := RenderSignal(d.Find("clk"), View{TimePerCol: 20, Cols: 8})
	if got != "▁▞▞▞▞▞▞▞" {
		t.Fatalf("aliased clock: %q", got)
	}
	// Two columns per half period: exact edges and levels.
	if got := RenderSignal(d.Find("clk"), View{TimePerCol: 5, Cols: 8}); got != "▁▁╱▔╲▁╱▔" {
		t.Fatalf("clock at full resolution: %q", got)
	}
}

func TestStepLadders(t *testing.T) {
	for in, want := range map[uint64]uint64{1: 1, 7: 8, 9: 10, 11: 12, 13: 15, 10257: 12000, 26: 30} {
		if got := fitStep(in); got != want {
			t.Errorf("fitStep(%d) = %d, want %d", in, got, want)
		}
	}
	for _, c := range []struct {
		tpc  uint64
		in   bool
		want uint64
	}{{12000, true, 10000}, {10000, true, 5000}, {5000, true, 2000}, {12000, false, 20000}, {20000, false, 50000}, {1, true, 1}} {
		if got := ZoomStep(c.tpc, c.in); got != c.want {
			t.Errorf("ZoomStep(%d, %v) = %d, want %d", c.tpc, c.in, got, c.want)
		}
	}
}

func TestChangesSkipStartValueAndStats(t *testing.T) {
	d, err := ParseVCD(strings.NewReader(`$timescale 1ns $end
$scope module tb $end
$var wire 1 ! en $end
$var wire 1 " clk $end
$var wire 4 # n [3:0] $end
$upscope $end
$enddefinitions $end
#0
1!
x"
b0 #
#5
0"
#10
1"
b1 #
#15
0"
#20
1"
b10 #
#25
0"
#30
`))
	if err != nil {
		t.Fatal(err)
	}
	en, clk, n := d.Find("en"), d.Find("clk"), d.Find("n")
	if _, ok := en.PrevChange(25); ok {
		t.Fatal("the starting value counted as a change")
	}
	if _, ok := en.NextChange(0); ok || en.Transitions() != 0 {
		t.Fatal("constant signal reported a change")
	}
	if c, ok := clk.PrevChange(10); !ok || c != 5 {
		t.Fatalf("clk prev change before 10: %d %v", c, ok)
	}
	if c, s, ok := NextChangeAny([]*Signal{en, n, clk}, 10, 1); !ok || c != 15 || s != clk {
		t.Fatalf("next change on any: %d %v", c, s)
	}
	if c, s, ok := NextChangeAny([]*Signal{en, n, clk}, 15, -1); !ok || c != 10 || s == en {
		t.Fatalf("previous change on any: %d %v", c, s)
	}
	st := SignalStats(clk)
	// x→0 at 5 ns is not a falling edge.
	if st.Rises != 2 || st.Falls != 2 || st.Period != 10 || !st.Steady || st.UnknownTo != 5 {
		t.Fatalf("clk stats %+v", st)
	}
	if st.HighFrac < 0.39 || st.HighFrac > 0.41 { // high 10 of 25 known ns
		t.Fatalf("duty %v", st.HighFrac)
	}
	if st := SignalStats(n); st.Transitions != 2 || st.First != "0" || st.Last != "10" {
		t.Fatalf("bus stats %+v", st)
	}
	if f := d.Frequency(10); f != "100 MHz" {
		t.Fatalf("frequency %q", f)
	}
	if f := d.Frequency(160); f != "6.25 MHz" {
		t.Fatalf("frequency %q", f)
	}
	if ParseRadix("bin") != RadixBin || ParseRadix("nonsense") != RadixAuto {
		t.Fatal("ParseRadix")
	}
}

func TestFrequencyDigits(t *testing.T) {
	d := &VCD{Timescale: "1ps"}
	for p, want := range map[uint64]string{9600: "104.2 MHz", 20000: "50 MHz", 160000: "6.25 MHz", 1000: "1 GHz"} {
		if got := d.Frequency(p); got != want {
			t.Errorf("Frequency(%d ps) = %q, want %q", p, got, want)
		}
	}
	if got := d.FormatTime(9600, 96000); got != "9.6 ns" {
		t.Errorf("delta format %q", got)
	}
}
