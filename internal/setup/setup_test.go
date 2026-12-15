package setup

import (
	"strings"
	"testing"

	"github.com/AnirudhGirish/shrike-tui/internal/doctor"
)

// report marks every dependency missing except the named ones.
func report(pass ...string) doctor.Report {
	ok := map[string]bool{}
	for _, p := range pass {
		ok[p] = true
	}
	var r doctor.Report
	for _, d := range doctor.Deps {
		st := doctor.Fail
		if ok[d.Name] {
			st = doctor.Pass
		}
		r.Results = append(r.Results, doctor.Result{Dep: d, Status: st})
	}
	return r
}

func cmds(steps []Step) string {
	var b []string
	for _, s := range steps {
		b = append(b, s.Cmd)
	}
	return strings.Join(b, "\n")
}

func TestFreshMac(t *testing.T) {
	steps := Plan(report(), Env{GOOS: "darwin", GOARCH: "arm64", Managers: []string{"pip"}, NeedsRosetta: true, NpmGlobalWritable: true})
	got := cmds(steps)
	want := []string{
		RosettaInstall,
		HomebrewInstall,
		"brew install chafa icarus-verilog resvg verilator yosys",
		"brew install node",
		"npm install -g netlistsvg",
		"brew install pipx",
		"pipx install mpremote",
		"pipx install esptool",
	}
	if got != strings.Join(want, "\n") {
		t.Fatalf("plan:\n%s", got)
	}
	if !NeedsSudo(steps) {
		t.Fatal("rosetta needs sudo")
	}
	if strings.Contains(got, "surfer") {
		t.Fatal("optional viewer must be skipped by default")
	}
}

func TestReadyMachineHasEmptyPlan(t *testing.T) {
	var all []string
	for _, d := range doctor.Deps {
		all = append(all, d.Name)
	}
	if s := Plan(report(all...), Env{GOOS: "darwin", GOARCH: "arm64", Managers: []string{"brew"}}); len(s) != 0 {
		t.Fatalf("expected nothing, got %v", s)
	}
}

func TestUbuntu(t *testing.T) {
	got := cmds(Plan(report("mpremote", "esptool"), Env{GOOS: "linux", GOARCH: "amd64", Managers: []string{"apt", "pip"}}))
	want := strings.Join([]string{
		"sudo apt-get update",
		"sudo apt-get install -y chafa iverilog librsvg2-bin verilator yosys",
		"sudo apt-get install -y nodejs npm",
		`npm install -g --prefix "$HOME/.local" netlistsvg`,
	}, "\n")
	if got != want {
		t.Fatalf("plan:\n%s", got)
	}
}

func TestPipFallbackOnlyWithoutPipx(t *testing.T) {
	// Linux with no system package manager: bootstrap pipx through pip.
	got := cmds(Plan(report(), Env{GOOS: "linux", Managers: []string{"pip"}}))
	if !strings.Contains(got, "python3 -m pip install --user pipx\npipx install mpremote") {
		t.Fatalf("plan:\n%s", got)
	}
	if strings.Contains(got, "pip install --user mpremote") {
		t.Fatal("must prefer pipx")
	}
}

func TestOptionalIncluded(t *testing.T) {
	got := cmds(Plan(report(), Env{GOOS: "darwin", Managers: []string{"brew", "npm", "pipx"}, IncludeOptional: true}))
	if !strings.Contains(got, "surfer") {
		t.Fatalf("plan:\n%s", got)
	}
}

// Setup must never touch FPGA OTP: no step may mention it.
func TestNoOTPInPlans(t *testing.T) {
	for _, env := range []Env{
		{GOOS: "darwin", GOARCH: "arm64", NeedsRosetta: true, IncludeOptional: true},
		{GOOS: "linux", Managers: []string{"apt", "pip"}, IncludeOptional: true},
		{GOOS: "windows", Managers: []string{"winget", "pip"}, IncludeOptional: true},
	} {
		if c := strings.ToLower(cmds(Plan(report(), env))); strings.Contains(c, "otp") {
			t.Fatalf("OTP in plan: %s", c)
		}
	}
}
