package sim

import (
	"context"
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
		"clk":   "▁▔▁▔▁▔▁▔▁",
		"rst":   "▔▔▁▁▁▁▁▁▁",
		"en":    "──▔▔▔▔▔▔▔",
		"count": "╳ x  ╳0…╳0x01╳0x02╳…",
	}
	for k := range want {
		if got[k] != want[k] {
			t.Errorf("%s:\n got  %q\n want %q", k, got[k], want[k])
		}
	}
	lines := Render(d, RenderOptions{View: v, Signals: []*Signal{d.Find("clk")}, Cursor: 2})
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "    |0") || lines[1] != "clk ▁▔┃▔▁▔▁▔▁" {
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
