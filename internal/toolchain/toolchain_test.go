package toolchain

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/AnirudhGirish/shrike-tui/internal/execx"
	"github.com/AnirudhGirish/shrike-tui/internal/safety"
)

func testdata(name string) string {
	_, self, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(self), "..", "..", "testdata", name)
}

func TestFPGADataRoundTrip(t *testing.T) {
	args := PnRArgs("/b/netlist.edif", "/r/floorplanspec.fp", "/r/io_spec_in.txt", 8)
	if len(args) != 4+20+2 || args[len(args)-2] != "-io" {
		t.Fatalf("args %v", args)
	}
	blob, err := EncodeFPGAData(args)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeFPGAData(blob)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, args) {
		t.Fatalf("round trip %v", got)
	}
}

func TestPackMCU(t *testing.T) {
	axi := make([]uint32, AXIWords)
	for i := range axi {
		axi[i] = uint32(i)
	}
	axi[0] = 0x11223344
	w := PackMCU(axi)
	if len(w) != MCUWords || MCUWords != 11602 {
		t.Fatalf("len %d", len(w))
	}
	for i := 0; i < 320; i++ {
		if w[i] != 0 {
			t.Fatal("leading zeros")
		}
	}
	if w[320] != 0xaa22ff11 || w[325] != 0x03000000 {
		t.Fatalf("header %08x %08x", w[320], w[325])
	}
	if w[330] != 0x44332211 {
		t.Fatalf("byte swap %08x", w[330])
	}
	if w[331] != 0x01000000 {
		t.Fatalf("byte swap %08x", w[331])
	}
	for _, x := range w[len(w)-8:] {
		if x != 0 {
			t.Fatal("trailing zeros")
		}
	}
}

func TestWriteMCU(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	b.WriteString("# comment\n\n")
	for i := 0; i < AXIWords; i++ {
		fmt.Fprintf(&b, "%08x\n", i)
	}
	axi := filepath.Join(dir, "FPGA_bitstream_AXI.log")
	os.WriteFile(axi, []byte(b.String()), 0o644)
	out, warn, err := WriteMCU(axi, filepath.Join(dir, "bitstream"))
	if err != nil || warn != "" {
		t.Fatal(err, warn)
	}
	if filepath.Base(out) != safety.SRAMBitstream {
		t.Fatal(out)
	}
	data, _ := os.ReadFile(out)
	if len(data) != 4*MCUWords {
		t.Fatalf("size %d", len(data))
	}
	if binary.BigEndian.Uint32(data[4*320:]) != 0xaa22ff11 {
		t.Fatal("not big-endian")
	}
	// short log warns
	os.WriteFile(axi, []byte("deadbeef\n"), 0o644)
	if _, warn, _ := WriteMCU(axi, dir); warn == "" {
		t.Fatal("expected warning")
	}
	os.WriteFile(axi, []byte("zz\n"), 0o644)
	if _, _, err := WriteMCU(axi, dir); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestParseYosysStat(t *testing.T) {
	f, _ := os.Open(testdata("post_synth_report.txt"))
	defer f.Close()
	u := ParseYosysStat(f)
	if u.LUT != 51 || u.DFF != 34 || u.Carry != 8 || u.BRAMBits != 18*1024 {
		t.Fatalf("%+v", u)
	}
	g, _ := os.Open(testdata("post_synth_report_new.txt"))
	defer g.Close()
	u = ParseYosysStat(g)
	if u.LUT != 3 || u.DFF != 1 {
		t.Fatalf("new format %+v", u)
	}
}

func TestParsePnRReport(t *testing.T) {
	f, _ := os.Open(testdata("resource-utilization-report.log"))
	defer f.Close()
	u := ParsePnRReport(f)
	if u.LUT != 423 || u.DFF != 301 || u.BRAMBits != 8*1024 || u.FmaxMHz != 61.35 || u.TimingMet == nil || !*u.TimingMet {
		t.Fatalf("%+v", u)
	}
	v := ParsePnRReport(strings.NewReader("Flip-flops used 12 of 1120\nTiming constraints violated\nBlock RAM 2 / 8\n"))
	if v.DFF != 12 || v.TimingMet == nil || *v.TimingMet || v.BRAMBits != 2*4096 {
		t.Fatalf("%+v", v)
	}
}

func TestLevels(t *testing.T) {
	if Level(Pct(100, 1120)) != 0 || Level(Pct(800, 1120)) != 1 || Level(Pct(1100, 1120)) != 2 {
		t.Fatal("levels")
	}
}

func TestSynthScriptMatchesShrikeGen(t *testing.T) {
	p := Project{SrcDir: "/p/ffpga/src", BuildDir: "/p/ffpga/build", Sources: []string{"/p/ffpga/src/main.v"}, Top: "blink"}
	want := `read_verilog -sv "../src/main.v"
hierarchy -check
flatten -noscopeinfo
synth_xilinx -nobram -noiopad -nodsp -abc9 -top blink
clean
autoname
write_verilog "post_synth_results.v"
write_edif "netlist.edif"
tee -q -o post_synth_report.txt stat
`
	if got := SynthScript(p); got != want {
		t.Fatalf("got\n%s", got)
	}
	c := SynthCmd(Tools{Yosys: "yosys"}, p)
	if strings.Join(c.Args, " ") != `-e (.*)is implicitly declared\. -Q -s synth_script.ys` || c.Dir != p.BuildDir {
		t.Fatal(c)
	}
}

func newProject(t *testing.T) Project {
	dir := t.TempDir()
	src := filepath.Join(dir, "ffpga", "src")
	os.MkdirAll(src, 0o755)
	os.WriteFile(filepath.Join(src, "main.v"), []byte("module blink(input clk); endmodule\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "io_map.pcf"), []byte("set_io clk CLK\nset_io LED PIN_7\nset_io LED_en PIN_7_OE\n"), 0o644)
	return Project{SrcDir: src, BuildDir: filepath.Join(dir, "ffpga", "build"), PCF: filepath.Join(dir, "io_map.pcf"), Top: "blink", Sources: []string{filepath.Join(src, "main.v")}}
}

// fakeToolchain simulates yosys + eda-placer by writing their outputs.
func fakeToolchain(t *testing.T, p Project) *execx.Fake {
	return &execx.Fake{Handler: func(c execx.Cmd, sink execx.Sink) (string, error) {
		switch c.Name {
		case "yosys":
			data, _ := os.ReadFile(testdata("post_synth_report.txt"))
			os.WriteFile(filepath.Join(c.Dir, "post_synth_report.txt"), data, 0o644)
			os.WriteFile(filepath.Join(c.Dir, "netlist.edif"), []byte("(edif)"), 0o644)
			return "synth ok", nil
		case "eda-placer":
			args, err := DecodeFPGAData(c.Args[1])
			if err != nil {
				t.Fatal(err)
			}
			if args[0] != "-edif" || c.Args[0] != "FPGA_DATA" || c.Args[2] != "0" {
				t.Fatalf("bad eda-placer call %v", args)
			}
			for _, a := range []string{args[3], args[len(args)-1]} {
				if _, err := os.Stat(a); err != nil {
					t.Fatalf("eda-placer input missing: %s", a)
				}
			}
			var b strings.Builder
			for i := 0; i < AXIWords; i++ {
				b.WriteString("00000001\n")
			}
			os.WriteFile(filepath.Join(c.Dir, "EFLX_bitstream_AXI.log"), []byte(b.String()), 0o644)
			rep, _ := os.ReadFile(testdata("resource-utilization-report.log"))
			os.WriteFile(filepath.Join(c.Dir, "resource-utilization-report.log"), rep, 0o644)
			return "pnr ok", nil
		}
		return "", nil
	}}
}

func TestBuildEndToEndFake(t *testing.T) {
	p := newProject(t)
	f := fakeToolchain(t, p)
	var stages []string
	b := &Builder{Runner: f, Tools: Tools{Yosys: "yosys", EDAPlacer: "eda-placer", Verilator: "verilator"}, OnStage: func(e Event) {
		if e.Done {
			stages = append(stages, e.Stage)
		}
	}}
	res, err := b.Build(context.Background(), p, Options{MaxCPU: 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(stages, ",") != "lint,io-spec,synth,pnr,bitstream" {
		t.Fatal(stages)
	}
	if filepath.Base(res.Bitstream) != "FPGA_bitstream_MCU.bin" || res.Utilization.LUT != 423 || res.Utilization.Source != "eda-placer report" {
		t.Fatalf("%+v", res)
	}
	spec, _ := os.ReadFile(filepath.Join(p.BuildDir, "io_spec_in.txt"))
	if !strings.Contains(string(spec), "pin=LED, output_delay=-1") {
		t.Fatal("io spec")
	}
	fp, _ := os.ReadFile(filepath.Join(p.BuildDir, "floorplanspec.fp"))
	if string(fp) != "1K\n\nM\n" {
		t.Fatal("floorplan")
	}
	// only the SRAM variant exists in the output dir
	entries, _ := os.ReadDir(filepath.Join(p.BuildDir, "bitstream"))
	if len(entries) != 1 {
		t.Fatalf("unexpected bitstream outputs %v", entries)
	}
}

func TestBuildWithoutEDAPlacerStillReportsSynth(t *testing.T) {
	p := newProject(t)
	b := &Builder{Runner: fakeToolchain(t, p), Tools: Tools{Yosys: "yosys"}}
	res, err := b.Build(context.Background(), p, Options{}, nil)
	if err != ErrNoEDAPlacer {
		t.Fatalf("got %v", err)
	}
	if res.Utilization.LUT != 51 {
		t.Fatalf("%+v", res.Utilization)
	}
}

func TestBuildBadPCF(t *testing.T) {
	p := newProject(t)
	os.WriteFile(p.PCF, []byte("set_io x PIN_99\n"), 0o644)
	b := &Builder{Runner: fakeToolchain(t, p), Tools: Tools{Yosys: "yosys", EDAPlacer: "eda-placer"}}
	if _, err := b.Build(context.Background(), p, Options{}, nil); err == nil || !strings.Contains(err.Error(), "PIN_99") {
		t.Fatalf("got %v", err)
	}
}

func TestBuildCancel(t *testing.T) {
	p := newProject(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b := &Builder{Runner: fakeToolchain(t, p), Tools: Tools{Yosys: "yosys", EDAPlacer: "eda-placer"}}
	if _, err := b.Build(ctx, p, Options{}, nil); err == nil {
		t.Fatal("expected cancellation")
	}
}

func TestPlanMentionsEveryStage(t *testing.T) {
	p := newProject(t)
	plan := strings.Join(Plan(Tools{Yosys: "yosys", EDAPlacer: "/gc/eda-placer/v23/eda-placer", Verilator: "verilator_bin"}, p, Options{MaxCPU: 4}), "\n")
	for _, s := range []string{"--lint-only", "synth_xilinx", "FPGA_DATA", "-MAX_CPU 4", "FPGA_bitstream_MCU.bin"} {
		if !strings.Contains(plan, s) {
			t.Errorf("plan missing %q", s)
		}
	}
}

func TestVerilatorRootForBundledBinary(t *testing.T) {
	t.Setenv("VERILATOR_ROOT", "")
	os.Unsetenv("VERILATOR_ROOT")
	root := filepath.Join(t.TempDir(), "verilator")
	os.MkdirAll(filepath.Join(root, "bin"), 0o755)
	os.MkdirAll(filepath.Join(root, "include"), 0o755)
	bin := filepath.Join(root, "bin", "verilator_bin")
	c := LintCmd(Tools{Verilator: bin}, Project{SrcDir: "/s"})
	if len(c.Env) != 1 || c.Env[0] != "VERILATOR_ROOT="+root {
		t.Fatalf("env %v", c.Env)
	}
	if c := LintCmd(Tools{Verilator: "/opt/homebrew/bin/verilator"}, Project{}); len(c.Env) != 0 {
		t.Fatalf("system verilator should not get VERILATOR_ROOT: %v", c.Env)
	}
}

// Fixtures captured from a real Go Configure eda-placer run (blink design).
func TestRealEFLXReports(t *testing.T) {
	f, _ := os.Open(testdata("eflx/PNR_RESOURCE.log"))
	defer f.Close()
	u := ParseEFLXResource(f)
	if u.LUT != 38 || u.DFF != 33 || u.LUTCap != 560 || u.DFFCap != 560 {
		t.Fatalf("resource %+v", u)
	}
	if p := Pct(u.LUT, u.LUTCapacity()); p < 6.7 || p > 6.9 { // report says 6.8%
		t.Fatalf("LUT pct %.2f", p)
	}
	g, _ := os.Open(testdata("eflx/PNR_TIMING.log"))
	defer g.Close()
	fmax, met := ParseEFLXTiming(g)
	if fmax != 99.92 || met != nil {
		t.Fatalf("timing %v %v", fmax, met)
	}
	dir := t.TempDir()
	for _, n := range []string{"PNR_RESOURCE.log", "PNR_TIMING.log"} {
		b, _ := os.ReadFile(testdata("eflx/" + n))
		os.WriteFile(filepath.Join(dir, n), b, 0o644)
	}
	if r := ReadPnRReports(dir); r.LUT != 38 || r.FmaxMHz != 99.92 {
		t.Fatalf("ReadPnRReports %+v", r)
	}
	met2 := strings.NewReader("Achievable Frequency(MHz)\n  clk clk <UDEF_clk>  20000  (0,10000)  10008  99.920\n")
	if _, m := ParseEFLXTiming(met2); m == nil || !*m {
		t.Fatal("explicit constraint should report met")
	}
}
