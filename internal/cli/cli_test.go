package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	t.Setenv("SHRIKE_CONFIG_DIR", t.TempDir())
	var out, errb bytes.Buffer
	root := NewRoot(&out, &errb, strings.NewReader(""))
	root.SetArgs(args)
	err := root.ExecuteContext(context.Background())
	return out.String() + errb.String(), err
}

func TestInitAndModules(t *testing.T) {
	dir := t.TempDir()
	out, err := run(t, "-C", dir, "init", "demo_adder", "--board", "shrike-lite", "--template", "adder")
	if err != nil {
		t.Fatal(err, out)
	}
	for _, want := range []string{"half_adder", "full_adder", "adder_top", "(top)"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	out, err = run(t, "-C", filepath.Join(dir, "demo_adder"), "modules")
	if err != nil || !strings.Contains(out, "full_adder") {
		t.Fatal(err, out)
	}
}

func TestPins(t *testing.T) {
	out, err := run(t, "pins", "--board", "shrike-lite")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "PIN_7   GPIO16  onboard FPGA LED") || !strings.Contains(out, "PIN_3   GPIO12  RESERVED") {
		t.Fatal(out)
	}
}

func TestDoctorRuns(t *testing.T) {
	out, err := run(t, "doctor")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "eda-placer") || !strings.Contains(out, "Simulation") {
		t.Fatal(out)
	}
}

func TestModulesOutsideProject(t *testing.T) {
	if _, err := run(t, "-C", t.TempDir(), "modules"); err == nil {
		t.Fatal("expected not-a-project error")
	}
}

func TestSimWithoutIverilogIsGraceful(t *testing.T) {
	dir := t.TempDir()
	if _, err := run(t, "-C", dir, "init", "a", "--template", "adder"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	_, err := run(t, "-C", filepath.Join(dir, "a"), "sim")
	if err == nil || !strings.Contains(err.Error(), "iverilog") {
		t.Fatalf("got %v", err)
	}
}

func TestWaveCmd(t *testing.T) {
	out, err := run(t, "wave", "../../testdata/counter.vcd", "--cols", "20", "--signals", "clk,count")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "clk") || !strings.Contains(out, "▔") || !strings.Contains(out, "count[8]") {
		t.Fatal(out)
	}
}
