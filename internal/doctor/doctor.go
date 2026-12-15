// Package doctor checks the local environment for every external tool
// shrike-tui orchestrates and produces OS-specific install guidance.
package doctor

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/AnirudhGirish/shrike-tui/internal/config"
	"github.com/AnirudhGirish/shrike-tui/internal/execx"
	"github.com/AnirudhGirish/shrike-tui/internal/tools"
)

// Status of a check.
type Status int

const (
	Pass Status = iota
	Warn
	Fail
)

func (s Status) String() string {
	return [...]string{"ok", "warn", "missing"}[s]
}

// Symbol is a compact glyph for the status.
func (s Status) Symbol() string { return [...]string{"✓", "!", "✗"}[s] }

// Group is the feature area a dependency serves.
type Group string

const (
	GroupBuild     Group = "Synthesis & PnR (Go Configure)"
	GroupSim       Group = "Simulation"
	GroupSchematic Group = "Schematics"
	GroupFlash     Group = "Board & flashing"
)

// Dep describes one external dependency.
type Dep struct {
	Name        string
	Tool        string // resolver key
	Group       Group
	Required    bool // missing => Fail (else Warn)
	VersionArgs []string
	Purpose     string
	Alt         []string          // alternatives that satisfy the requirement
	Install     map[string]string // package manager -> install command
	Manual      string            // manual install note (e.g. download URL)
	Optional    bool              // nice-to-have; `shrike setup` skips it unless --all
}

// Deps is the dependency catalogue.
var Deps = []Dep{
	{Name: "eda-placer", Tool: "eda-placer", Group: GroupBuild, Required: true, Purpose: "Renesas place & route + bitstream", Manual: "Install Renesas Go Configure Software Hub: " + config.GoConfigureDownloadURL},
	{Name: "yosys (Go Configure)", Tool: "gc-yosys", Group: GroupBuild, Required: true, VersionArgs: []string{"-V"}, Purpose: "synthesis (synth_xilinx flow)", Alt: []string{"yosys"}, Manual: "Bundled with Go Configure Software Hub; a system yosys is used as a fallback"},
	{Name: "verilator (Go Configure)", Tool: "gc-verilator", Group: GroupBuild, VersionArgs: []string{"--version"}, Purpose: "lint before synthesis", Alt: []string{"verilator"}, Install: map[string]string{"brew": "brew install verilator", "apt": "sudo apt-get install -y verilator", "dnf": "sudo dnf install -y verilator", "pacman": "sudo pacman -S --needed --noconfirm verilator"}},
	{Name: "iverilog", Tool: "iverilog", Group: GroupSim, Required: true, VersionArgs: []string{"-V"}, Purpose: "compile testbenches", Install: map[string]string{"brew": "brew install icarus-verilog", "apt": "sudo apt-get install -y iverilog", "dnf": "sudo dnf install -y iverilog", "pacman": "sudo pacman -S --needed --noconfirm iverilog", "winget": "winget install --id=IcarusVerilog.IcarusVerilog -e"}},
	{Name: "vvp", Tool: "vvp", Group: GroupSim, Required: true, VersionArgs: []string{"-V"}, Purpose: "run simulations (ships with iverilog)", Install: map[string]string{"brew": "brew install icarus-verilog", "apt": "sudo apt-get install -y iverilog", "dnf": "sudo dnf install -y iverilog", "pacman": "sudo pacman -S --needed --noconfirm iverilog", "winget": "winget install --id=IcarusVerilog.IcarusVerilog -e"}},
	{Name: "surfer / gtkwave", Tool: "surfer", Group: GroupSim, Purpose: "optional external waveform viewer", Optional: true, Alt: []string{"gtkwave"}, Install: map[string]string{"brew": "brew install surfer", "apt": "sudo apt-get install -y gtkwave", "dnf": "sudo dnf install -y gtkwave", "pacman": "sudo pacman -S --needed --noconfirm gtkwave", "cargo": "cargo install --git https://gitlab.com/surfer-project/surfer surfer"}},
	{Name: "yosys", Tool: "yosys", Group: GroupSchematic, VersionArgs: []string{"-V"}, Purpose: "netlist JSON for schematics", Alt: []string{"gc-yosys"}, Install: map[string]string{"brew": "brew install yosys", "apt": "sudo apt-get install -y yosys", "dnf": "sudo dnf install -y yosys", "pacman": "sudo pacman -S --needed --noconfirm yosys"}},
	{Name: "netlistsvg", Tool: "netlistsvg", Group: GroupSchematic, Purpose: "IEEE gate-symbol SVG schematics", Install: map[string]string{"npm": "npm install -g netlistsvg"}},
	{Name: "resvg", Tool: "resvg", Group: GroupSchematic, VersionArgs: []string{"--version"}, Purpose: "SVG → PNG rasterizer", Alt: []string{"rsvg-convert"}, Install: map[string]string{"brew": "brew install resvg", "apt": "sudo apt-get install -y librsvg2-bin", "dnf": "sudo dnf install -y librsvg2-tools", "pacman": "sudo pacman -S --needed --noconfirm librsvg", "cargo": "cargo install resvg"}},
	{Name: "chafa", Tool: "chafa", Group: GroupSchematic, VersionArgs: []string{"--version"}, Purpose: "image fallback for terminals without graphics", Install: map[string]string{"brew": "brew install chafa", "apt": "sudo apt-get install -y chafa", "dnf": "sudo dnf install -y chafa", "pacman": "sudo pacman -S --needed --noconfirm chafa", "winget": "winget install hpjansson.Chafa"}},
	{Name: "mpremote", Tool: "mpremote", Group: GroupFlash, Required: true, VersionArgs: []string{"version"}, Purpose: "upload bitstream + shrike.flash()", Install: map[string]string{"pipx": "pipx install mpremote", "pip": "python3 -m pip install --user mpremote"}},
	{Name: "esptool", Tool: "esptool", Group: GroupFlash, VersionArgs: []string{"version"}, Purpose: "Shrike-Fi (ESP32-S3) firmware", Alt: []string{"esptool.py"}, Install: map[string]string{"pipx": "pipx install esptool", "pip": "python3 -m pip install --user esptool"}},
}

// Result is the outcome of one dependency check.
type Result struct {
	Dep     Dep
	Status  Status
	Path    string
	Version string
	Hint    string // install command or manual note
}

// Report is a full doctor run.
type Report struct {
	Results     []Result
	GoConfigure config.GoConfigurePaths
	OS          string
	PkgManagers []string
}

// Counts returns pass/warn/fail counts.
func (r Report) Counts() (p, w, f int) {
	for _, x := range r.Results {
		switch x.Status {
		case Pass:
			p++
		case Warn:
			w++
		default:
			f++
		}
	}
	return
}

// Doctor runs checks.
type Doctor struct {
	Resolver *tools.Resolver
	Runner   execx.Runner
	GOOS     string
	LookPath func(string) (string, error)
}

// New constructs a Doctor using real OS facilities.
func New(cfg config.Config) *Doctor {
	return &Doctor{Resolver: tools.New(cfg), Runner: execx.OS{}, GOOS: runtime.GOOS, LookPath: execx.LookPath}
}

// PackageManagers returns available package managers in preference order.
func (d *Doctor) PackageManagers() []string {
	var cands []string
	switch d.GOOS {
	case "darwin":
		cands = []string{"brew", "npm", "pipx", "pip", "cargo"}
	case "windows":
		cands = []string{"winget", "npm", "pipx", "pip", "cargo"}
	default:
		cands = []string{"apt", "dnf", "pacman", "brew", "npm", "pipx", "pip", "cargo"}
	}
	var have []string
	for _, c := range cands {
		bin := c
		switch c {
		case "apt":
			bin = "apt-get"
		case "pip":
			bin = "python3"
		}
		if _, err := d.LookPath(bin); err == nil {
			have = append(have, c)
		}
	}
	return have
}

// Hint returns the best install command for dep given available managers.
func Hint(dep Dep, managers []string) string {
	for _, m := range managers {
		if cmd, ok := dep.Install[m]; ok {
			return cmd
		}
	}
	if dep.Manual != "" {
		return dep.Manual
	}
	for _, m := range []string{"brew", "apt", "dnf", "pacman", "winget", "npm", "pipx", "pip", "cargo"} {
		if cmd, ok := dep.Install[m]; ok {
			return cmd + "   (install " + m + " first)"
		}
	}
	return ""
}

// Run performs every check.
func (d *Doctor) Run(ctx context.Context) Report {
	mgrs := d.PackageManagers()
	rep := Report{GoConfigure: d.Resolver.GC, OS: d.GOOS, PkgManagers: mgrs}
	for _, dep := range Deps {
		rep.Results = append(rep.Results, d.check(ctx, dep, mgrs))
	}
	return rep
}

func (d *Doctor) check(ctx context.Context, dep Dep, mgrs []string) Result {
	r := Result{Dep: dep}
	r.Path = d.Resolver.Path(dep.Tool)
	viaAlt := ""
	if r.Path == "" {
		for _, a := range dep.Alt {
			if p := d.Resolver.Path(a); p != "" {
				r.Path, viaAlt = p, a
				break
			}
		}
	}
	switch {
	case r.Path == "" && dep.Required:
		r.Status = Fail
		r.Hint = Hint(dep, mgrs)
	case r.Path == "":
		r.Status = Warn
		r.Hint = Hint(dep, mgrs)
	case viaAlt != "" && strings.HasPrefix(dep.Tool, "gc-"):
		r.Status = Warn
		r.Hint = "using system " + viaAlt + "; Go Configure's bundled build is preferred for synthesis"
	default:
		r.Status = Pass
	}
	if r.Path != "" && NeedsRosetta(r.Path) {
		r.Status = Fail
		r.Hint = RosettaHint
		return r
	}
	if r.Path != "" && len(dep.VersionArgs) > 0 {
		r.Version = d.version(ctx, r.Path, dep.VersionArgs)
	}
	return r
}

func (d *Doctor) version(ctx context.Context, path string, args []string) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, _ := d.Runner.Output(ctx, execx.Cmd{Name: path, Args: args})
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if len(l) > 60 {
			l = l[:60] + "…"
		}
		return l
	}
	return ""
}

// Format renders a report as plain text for the CLI.
func Format(r Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "shrike doctor — %s/%s   package managers: %s\n", r.OS, runtime.GOARCH, orNone(strings.Join(r.PkgManagers, ", ")))
	if r.GoConfigure.Source != "" {
		fmt.Fprintf(&b, "Go Configure: %s\n", r.GoConfigure.Source)
	} else {
		fmt.Fprintf(&b, "Go Configure: not found — download from %s\n              then set [goconfigure] root in %s\n", config.GoConfigureDownloadURL, Tilde(cfgPath()))
	}
	var group Group
	for _, x := range r.Results {
		if x.Dep.Group != group {
			group = x.Dep.Group
			fmt.Fprintf(&b, "\n%s\n", group)
		}
		line := fmt.Sprintf("  %s %-26s", x.Status.Symbol(), x.Dep.Name)
		if x.Path != "" {
			line += " " + Tilde(x.Path)
			if x.Version != "" {
				line += "  (" + x.Version + ")"
			}
		} else {
			line += " " + x.Status.String() + " — " + x.Dep.Purpose
		}
		b.WriteString(strings.TrimRight(line, " ") + "\n")
		if x.Hint != "" {
			fmt.Fprintf(&b, "      → %s\n", x.Hint)
		}
	}
	p, w, f := r.Counts()
	fmt.Fprintf(&b, "\n%d ok, %d warnings, %d missing\n", p, w, f)
	return b.String()
}

func cfgPath() string {
	p, err := config.Path()
	if err != nil {
		return "config.toml"
	}
	return p
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// Tilde shortens a path under the home directory to "~/…" for display.
func Tilde(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || len(home) < 2 || !strings.HasPrefix(p, home+string(os.PathSeparator)) {
		return p
	}
	return "~" + strings.TrimPrefix(p, home)
}

// InstallPlan returns the shell commands that would install every missing,
// installable dependency (deduplicated).
func InstallPlan(r Report) []string {
	seen := map[string]bool{}
	var cmds []string
	for _, x := range r.Results {
		if x.Status == Pass || x.Hint == "" || x.Dep.Install == nil {
			continue
		}
		isCmd := false
		for _, c := range x.Dep.Install {
			if c == x.Hint {
				isCmd = true
			}
		}
		if isCmd && !seen[x.Hint] {
			seen[x.Hint] = true
			cmds = append(cmds, x.Hint)
		}
	}
	return cmds
}

// ShellCmd wraps a command line for the current OS shell.
func ShellCmd(goos, line string) execx.Cmd {
	if goos == "windows" {
		return execx.Cmd{Name: "cmd", Args: []string{"/C", line}}
	}
	return execx.Cmd{Name: "sh", Args: []string{"-c", line}}
}
