package project

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/AnirudhGirish/shrike-tui/internal/pcf"
)

func TestParseModules(t *testing.T) {
	src := `
// module commented_out(a);
/* module also_commented (b);
*/
(* top *) module top #(parameter W = 8) (input clk);
endmodule
module half_adder(input a, b, output s, c);
  initial $display("module fake_in_string;");
endmodule
macromodule   alu_8bit
  (input [7:0] a);
endmodule
`
	mods := ParseModules(src)
	if got := ModuleNames(mods); !reflect.DeepEqual(got, []string{"top", "half_adder", "alu_8bit"}) {
		t.Fatalf("got %v", got)
	}
	if !mods[0].IsTop || mods[1].IsTop {
		t.Fatal("top attribute detection wrong")
	}
	if mods[0].Line != 5 || mods[2].Line != 10 {
		t.Fatalf("line numbers %d %d", mods[0].Line, mods[2].Line)
	}
}

func TestInitAdder(t *testing.T) {
	dir := t.TempDir()
	p, err := Init(InitOptions{Name: "demo_adder", Dir: dir, Board: "shrike-lite", Template: "adder"})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"shrike.toml", "io_map.pcf", "ffpga/src/main.v", "ffpga/src/full_adder.v", "tb/tb_main.v", ".gitignore"} {
		if _, err := os.Stat(filepath.Join(p.Dir, f)); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	mods, err := p.Modules()
	if err != nil {
		t.Fatal(err)
	}
	names := strings.Join(ModuleNames(mods), ",")
	for _, want := range []string{"half_adder", "full_adder", "adder_top"} {
		if !strings.Contains(names, want) {
			t.Errorf("module %s not found in %s", want, names)
		}
	}
	main, _ := os.ReadFile(filepath.Join(p.Dir, "ffpga/src/main.v"))
	if strings.Contains(string(main), "{{") {
		t.Error("unreplaced placeholder")
	}
	// reload from a subdir
	q, err := Find(filepath.Join(p.Dir, "ffpga", "src"))
	if err != nil {
		t.Fatal(err)
	}
	if q.Manifest.Top != "adder_top" || q.Manifest.Board != "shrike-lite" {
		t.Fatalf("%+v", q.Manifest)
	}
	// the generated pcf must resolve against the SLG47910V pin DB
	f, _ := os.Open(p.PCF())
	defer f.Close()
	cs, _, err := pcf.Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pcf.Resolve(cs); err != nil {
		t.Fatal(err)
	}
}

func TestInitBlinkUsesBoardPreset(t *testing.T) {
	for _, b := range []string{"shrike-lite", "shrike-fi", "shrike-rp2350"} {
		p, err := Init(InitOptions{Name: "blinky", Dir: t.TempDir(), Board: b, Template: "blink"})
		if err != nil {
			t.Fatal(b, err)
		}
		data, _ := os.ReadFile(p.PCF())
		if !strings.Contains(string(data), "RESERVED") {
			t.Errorf("%s: preset lacks reserved bridge documentation", b)
		}
		cs, _, _ := pcf.Parse(strings.NewReader(string(data)))
		if _, err := pcf.Resolve(cs); err != nil {
			t.Errorf("%s: %v", b, err)
		}
		mods, _ := p.Modules()
		if len(mods) != 1 || !mods[0].IsTop || mods[0].Name != "blink" {
			t.Errorf("%s: %+v", b, mods)
		}
	}
}

func TestInitRejects(t *testing.T) {
	dir := t.TempDir()
	if _, err := Init(InitOptions{Name: "9bad", Dir: dir, Board: "shrike-lite"}); err == nil {
		t.Error("bad name accepted")
	}
	if _, err := Init(InitOptions{Name: "x", Dir: dir, Board: "nope"}); err == nil {
		t.Error("bad board accepted")
	}
	if _, err := Init(InitOptions{Name: "x", Dir: dir, Board: "shrike-lite", Template: "nope"}); err == nil {
		t.Error("bad template accepted")
	}
	if _, err := Init(InitOptions{Name: "x", Dir: dir, Board: "shrike-lite"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(InitOptions{Name: "x", Dir: dir, Board: "shrike-lite"}); err == nil {
		t.Error("overwrite without --force")
	}
}

func TestFindNotProject(t *testing.T) {
	if _, err := Find(t.TempDir()); err != ErrNotProject {
		t.Fatalf("got %v", err)
	}
}
