package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/AnirudhGirish/shrike-tui/internal/config"
	"github.com/AnirudhGirish/shrike-tui/internal/execx"
	"github.com/AnirudhGirish/shrike-tui/internal/tools"
)

func fakeDoctor(have map[string]string, goos string) *Doctor {
	lp := func(n string) (string, error) {
		if p, ok := have[n]; ok {
			return p, nil
		}
		return "", errors.New("not found")
	}
	execx.LookPath = lp
	tools.UserBinDirs = func() []string { return nil }
	r := &tools.Resolver{Cfg: config.Default()}
	return &Doctor{
		Resolver: r,
		Runner: &execx.Fake{Handler: func(c execx.Cmd, _ execx.Sink) (string, error) {
			return c.Name + " version 1.2.3\nmore\n", nil
		}},
		GOOS:     goos,
		LookPath: lp,
	}
}

func TestDoctorStatuses(t *testing.T) {
	orig, origDirs := execx.LookPath, tools.UserBinDirs
	defer func() { execx.LookPath, tools.UserBinDirs = orig, origDirs }()
	d := fakeDoctor(map[string]string{
		"iverilog": "/bin/iverilog", "vvp": "/bin/vvp", "yosys": "/bin/yosys", "brew": "/bin/brew", "npm": "/bin/npm",
	}, "darwin")
	rep := d.Run(context.Background())
	byName := map[string]Result{}
	for _, r := range rep.Results {
		byName[r.Dep.Name] = r
	}
	if byName["iverilog"].Status != Pass || !strings.Contains(byName["iverilog"].Version, "1.2.3") {
		t.Errorf("iverilog %+v", byName["iverilog"])
	}
	if byName["eda-placer"].Status != Fail || !strings.Contains(byName["eda-placer"].Hint, "renesas.com") {
		t.Errorf("eda-placer %+v", byName["eda-placer"])
	}
	if byName["yosys (Go Configure)"].Status != Warn {
		t.Errorf("gc-yosys should warn when only system yosys exists: %+v", byName["yosys (Go Configure)"])
	}
	if byName["netlistsvg"].Hint != "npm install -g netlistsvg" {
		t.Errorf("netlistsvg hint %q", byName["netlistsvg"].Hint)
	}
	if byName["chafa"].Hint != "brew install chafa" {
		t.Errorf("chafa hint %q", byName["chafa"].Hint)
	}
	if byName["mpremote"].Status != Fail {
		t.Error("mpremote is required")
	}
	out := Format(rep)
	for _, s := range []string{"Simulation", "✓ iverilog", "✗ eda-placer", "missing"} {
		if !strings.Contains(out, s) {
			t.Errorf("format missing %q:\n%s", s, out)
		}
	}
	plan := InstallPlan(rep)
	if len(plan) == 0 || strings.Contains(strings.Join(plan, "\n"), "renesas") {
		t.Errorf("install plan %v", plan)
	}
}

func TestHintFallbackWithoutManagers(t *testing.T) {
	var dep Dep
	for _, d := range Deps {
		if d.Name == "chafa" {
			dep = d
		}
	}
	if h := Hint(dep, nil); !strings.Contains(h, "install brew first") {
		t.Fatal(h)
	}
}

func TestShellCmd(t *testing.T) {
	if c := ShellCmd("windows", "x"); c.Name != "cmd" {
		t.Fatal(c)
	}
	if c := ShellCmd("linux", "x"); c.Name != "sh" {
		t.Fatal(c)
	}
}
