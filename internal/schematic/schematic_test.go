package schematic

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/AnirudhGirish/shrike-tui/internal/execx"
)

func adderSources(t *testing.T) []string {
	_, self, _, _ := runtime.Caller(0)
	src := filepath.Join(filepath.Dir(self), "..", "..", "templates", "adder", "ffpga", "src")
	return []string{filepath.Join(src, "half_adder.v"), filepath.Join(src, "full_adder.v")}
}

func TestYosysScript(t *testing.T) {
	r := Request{Sources: []string{"a.v", "b c.v"}, Module: "full_adder", Mode: RTL}
	s := YosysScript(r, "out.json")
	want := "read_verilog -sv a.v \"b c.v\"\nhierarchy -top full_adder\nproc\nopt_clean\nwrite_json out.json\n"
	if s != want {
		t.Fatalf("got %q", s)
	}
	r.Mode = Synth
	if !strings.Contains(YosysScript(r, "o.json"), "synth -top full_adder\n") {
		t.Fatal("synth script")
	}
}

func TestKeyChangesWithInputs(t *testing.T) {
	srcs := adderSources(t)
	base := Request{Sources: srcs, Module: "full_adder", Mode: RTL, Theme: Dark, Zoom: 2}
	k1, err := Key(base)
	if err != nil {
		t.Fatal(err)
	}
	k2, _ := Key(base)
	if k1 != k2 {
		t.Fatal("key not deterministic")
	}
	for _, mut := range []func(*Request){
		func(r *Request) { r.Mode = Synth },
		func(r *Request) { r.Module = "half_adder" },
		func(r *Request) { r.Theme = Light },
		func(r *Request) { r.Zoom = 3 },
	} {
		r := base
		mut(&r)
		if k, _ := Key(r); k == k1 {
			t.Errorf("key unchanged for %+v", r)
		}
	}
	// editing a file changes the key
	dir := t.TempDir()
	f := filepath.Join(dir, "x.v")
	os.WriteFile(f, []byte("module x; endmodule"), 0o644)
	ka, _ := Key(Request{Sources: []string{f}, Module: "x"})
	os.WriteFile(f, []byte("module x(input a); endmodule"), 0o644)
	kb, _ := Key(Request{Sources: []string{f}, Module: "x"})
	if ka == kb {
		t.Fatal("content change not detected")
	}
}

func TestStyleSVG(t *testing.T) {
	in := `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><style>svg{stroke:#000}</style><g/></svg>`
	out := StyleSVG(in, Dark)
	if !strings.Contains(out, "#e5e7eb") || !strings.Contains(out, `fill="#111111"`) {
		t.Fatal(out)
	}
	if strings.Index(out, "shrike-tui theme") < strings.Index(out, "<svg") {
		t.Fatal("style injected before root element")
	}
	again := StyleSVG(out, Light)
	if strings.Count(again, "<!-- shrike-tui theme -->") != 1 || strings.Contains(again, "#e5e7eb") {
		t.Fatal("restyle not idempotent")
	}
}

func TestDetect(t *testing.T) {
	env := func(m map[string]string) Env { return func(k string) string { return m[k] } }
	cases := []struct {
		m     map[string]string
		chafa bool
		want  Protocol
	}{
		{map[string]string{"KITTY_WINDOW_ID": "1"}, false, ProtoKitty},
		{map[string]string{"TERM_PROGRAM": "iTerm.app"}, false, ProtoITerm},
		{map[string]string{"TERM": "foot"}, false, ProtoSixel},
		{map[string]string{"TERM": "xterm-256color"}, true, ProtoChafa},
		{map[string]string{"TERM": "xterm-256color"}, false, ProtoBlocks},
	}
	for _, c := range cases {
		if got := Detect(env(c.m), c.chafa); got != c.want {
			t.Errorf("%v: got %s want %s", c.m, got, c.want)
		}
	}
}

func testPNG(t *testing.T) string {
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			if x == y {
				img.Set(x, y, color.White)
			} else {
				img.Set(x, y, color.RGBA{0x11, 0x11, 0x11, 0xff})
			}
		}
	}
	p := filepath.Join(t.TempDir(), "x.png")
	f, _ := os.Create(p)
	png.Encode(f, img)
	f.Close()
	return p
}

func TestRenderers(t *testing.T) {
	p := testPNG(t)
	ctx := context.Background()
	for _, proto := range []Protocol{ProtoKitty, ProtoITerm, ProtoSixel, ProtoBlocks} {
		out, err := Renderer{Protocol: proto}.Render(ctx, p, 20, 5)
		if err != nil {
			t.Fatal(proto, err)
		}
		switch proto {
		case ProtoKitty:
			if !strings.HasPrefix(out, "\x1b_Gf=100,a=T") {
				t.Error("kitty header")
			}
		case ProtoITerm:
			if !strings.HasPrefix(out, "\x1b]1337;File=inline=1") {
				t.Error("iterm header")
			}
		case ProtoSixel:
			if !strings.HasPrefix(out, "\x1bPq") || !strings.HasSuffix(out, "\x1b\\") {
				t.Error("sixel framing")
			}
		case ProtoBlocks:
			if n := strings.Count(out, "\n") + 1; n > 5 || !strings.Contains(out, "▀") {
				t.Errorf("blocks rows=%d", n)
			}
		}
	}
	// chafa missing falls back to blocks
	out, err := Renderer{Protocol: ProtoChafa}.Render(ctx, p, 20, 5)
	if err != nil || !strings.Contains(out, "▀") {
		t.Fatal("chafa fallback", err)
	}
}

func TestGenerateFakeAndCache(t *testing.T) {
	dir := t.TempDir()
	f := &execx.Fake{Handler: func(c execx.Cmd, _ execx.Sink) (string, error) {
		switch filepath.Base(c.Name) {
		case "yosys":
			// write the JSON named in the script
			data, _ := os.ReadFile(c.Args[2])
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			out := strings.TrimPrefix(lines[len(lines)-1], "write_json ")
			os.WriteFile(out, []byte(`{"modules":{}}`), 0o644)
		case "netlistsvg":
			os.WriteFile(c.Args[2], []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), 0o644)
		case "resvg":
			os.WriteFile(c.Args[3], []byte("PNG"), 0o644)
		}
		return "", nil
	}}
	tools := Tools{Yosys: "yosys", Netlistsvg: "netlistsvg", Resvg: "resvg"}
	req := Request{Sources: adderSources(t), Module: "full_adder", OutDir: dir}
	a, err := Generate(context.Background(), f, tools, req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if a.Cached || !exists(a.PNG) || !exists(a.StyledSVG) {
		t.Fatalf("%+v", a)
	}
	styled, _ := os.ReadFile(a.StyledSVG)
	if !strings.Contains(string(styled), "#111111") {
		t.Fatal("not dark styled")
	}
	n := len(f.Calls)
	b, err := Generate(context.Background(), f, tools, req, nil)
	if err != nil || !b.Cached || len(f.Calls) != n {
		t.Fatalf("cache miss: %+v calls %d->%d", b, n, len(f.Calls))
	}
	if _, err := Generate(context.Background(), f, Tools{}, Request{Sources: adderSources(t), Module: "half_adder", OutDir: dir}, nil); err != ErrNoYosys {
		t.Fatalf("got %v", err)
	}
}

// TestGenerateReal exercises the real pipeline when all tools are present.
func TestGenerateReal(t *testing.T) {
	y, e1 := exec.LookPath("yosys")
	n, e2 := exec.LookPath("netlistsvg")
	r, _ := exec.LookPath("resvg")
	if e1 != nil || e2 != nil {
		t.Skip("yosys/netlistsvg not installed")
	}
	dir := t.TempDir()
	for _, mode := range []Mode{RTL, Synth} {
		a, err := Generate(context.Background(), execx.OS{}, Tools{Yosys: y, Netlistsvg: n, Resvg: r}, Request{Sources: adderSources(t), Module: "full_adder", Mode: mode, OutDir: dir}, nil)
		if err != nil {
			t.Fatal(mode, err)
		}
		if !exists(a.JSON) || !exists(a.StyledSVG) {
			t.Fatalf("%s: %+v", mode, a)
		}
		if r != "" && !exists(a.PNG) {
			t.Fatalf("%s: no png", mode)
		}
	}
}

func TestDescribeBlinkRTL(t *testing.T) {
	got, err := Describe("../../testdata/schematic/blink-rtl.json", "blink")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"in    clk",
		"out   LED, LED_en, clk_en",
		"counter    <= t1 ? 32'd0 : (counter + 1'b1)   (on clk rising)",
		"LED_status <= t1 ? ~LED_status : LED_status   (on clk rising)",
		"t1 = counter == 32'd49_999_999",
		"LED    = LED_status",
		"LED_en = 1'b1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestDescribeFullAdderHierarchy(t *testing.T) {
	got, err := Describe("../../testdata/schematic/full_adder-rtl.json", "full_adder")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"ha0 : half_adder   a=a b=b  →  carry=c1 sum=s1",
		"ha1 : half_adder   a=s1 b=cin  →  carry=c2 sum=sum",
		"cout = c1 | c2",
		"sum  = ha1.sum",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestDescribeSynthGateLevel(t *testing.T) {
	got, err := Describe("../../testdata/schematic/blink-synth.json", "blink")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"33 flip-flop",
		"counter[0]  <= t2   (on clk rising, reset to 0 when t1)",
		"LED_status  <= ~LED_status   (on clk rising, only when t1)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if _, err := Describe("../../testdata/schematic/blink-synth.json", "nope"); err == nil {
		t.Fatal("unknown module should fail")
	}
}

func TestLiteralAndUnparen(t *testing.T) {
	bits := func(s string) []bit { // MSB-first string → LSB-first bits
		var out []bit
		for i := len(s) - 1; i >= 0; i-- {
			out = append(out, bit{konst: s[i]})
		}
		return out
	}
	for in, want := range map[string]string{"1": "1'b1", "0101": "4'd5", "1x": "2'b1x", "10111110101111000001111111": "26'd49_999_999"} {
		if got := literal(bits(in)); got != want {
			t.Errorf("literal(%s) = %s, want %s", in, got, want)
		}
	}
	for in, want := range map[string]string{"(a + b)": "a + b", "(a) & (b)": "(a) & (b)", "a": "a"} {
		if got := unparen(in); got != want {
			t.Errorf("unparen(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDiagramHalfAdder(t *testing.T) {
	got, err := Diagram("../../testdata/schematic/full_adder-rtl.json", "full_adder")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"a ─", "b ─", "cin ─",
		"┤a     ha0      carry├", "┤b  half_adder    sum├",
		"┤a     ha1      carry├",
		"┤ OR ├──── cout",
		"──── sum",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	checkDiagram(t, got)
}

func TestDiagramBlinkFeedbackAndClock(t *testing.T) {
	got, err := Diagram("../../testdata/schematic/blink-rtl.json", "blink")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"clk ─", "D  LED_status", "D  counter", "32 bits", "┤>", "EQ ==",
		"← 49_999_999", "← counter", "1 ← 0", "──── LED", "LED_en = 1'b1",
		"← x  input comes from x", ">  clock input",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	checkDiagram(t, got)
}

func TestDiagramTooLarge(t *testing.T) {
	_, err := Diagram("../../testdata/schematic/blink-synth.json", "blink")
	if err == nil || !strings.Contains(err.Error(), "too many to draw") {
		t.Fatalf("synth netlist should be refused: %v", err)
	}
}

// checkDiagram verifies wires are continuous: every arm of a wire
// character meets a wire with the opposite arm, a box pin (┤ ├), or, for a
// horizontal end, a space before a port name.
func checkDiagram(t *testing.T, s string) {
	t.Helper()
	body := strings.SplitN(s, "\n\n", 2)[0] // drop the legend
	var grid [][]rune
	for _, l := range strings.Split(body, "\n") {
		grid = append(grid, []rune(l))
	}
	at := func(x, y int) rune {
		if y < 0 || y >= len(grid) || x < 0 || x >= len(grid[y]) {
			return ' '
		}
		return grid[y][x]
	}
	const (
		L = 1 << iota
		R
		U
		D
	)
	arms := map[rune]int{'─': L | R, '│': U | D, '┌': R | D, '┐': L | D, '└': R | U, '┘': L | U,
		'├': U | D | R, '┤': U | D | L, '┬': L | R | D, '┴': L | R | U, '┼': L | R | U | D}
	for y, row := range grid {
		for x, r := range row {
			a, ok := arms[r]
			if !ok {
				continue
			}
			// Box edges: pins sit on box borders and only one side is a wire.
			if (r == '┤' || r == '├') && at(x, y-1) != '│' && at(x, y-1) != '┌' && at(x, y-1) != '┐' && at(x, y-1) != '├' && at(x, y-1) != '┤' {
				continue
			}
			if r == '┤' || r == '├' {
				continue
			}
			if a&R != 0 {
				n := at(x+1, y)
				if arms[n]&L == 0 && !(n == ' ' && at(x+2, y) != ' ') {
					t.Errorf("wire ends to the right of %d,%d in %q", x, y, string(row))
				}
			}
			if a&L != 0 {
				n := at(x-1, y)
				if arms[n]&R == 0 && !(n == ' ' && at(x-2, y) != ' ') {
					t.Errorf("wire ends to the left of %d,%d in %q", x, y, string(row))
				}
			}
			if a&D != 0 && arms[at(x, y+1)]&U == 0 {
				t.Errorf("vertical ends below %d,%d", x, y)
			}
			if a&U != 0 && arms[at(x, y-1)]&D == 0 {
				t.Errorf("vertical ends above %d,%d", x, y)
			}
		}
	}
}
