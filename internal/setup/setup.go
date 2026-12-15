// Package setup plans the one-command machine setup (`shrike setup`): which
// package managers to bootstrap, which tools to install, and which steps need
// the user (Rosetta's admin password, the Renesas Go Configure download, the
// board's BOOT button). Planning is a pure function so it is fully testable;
// the cli package executes the plan.
package setup

import (
	"sort"
	"strings"

	"github.com/AnirudhGirish/shrike-tui/internal/doctor"
)

// Kind classifies a step.
type Kind int

const (
	// Bootstrap installs a package manager needed by later steps.
	Bootstrap Kind = iota
	// Install installs one or more tools.
	Install
	// System changes the OS (e.g. Rosetta 2); usually needs an admin password.
	System
)

// Step is one shell command in the plan.
type Step struct {
	Kind  Kind
	Title string // what this achieves, for humans
	Cmd   string // shell command line
	// Sudo is true when the command will prompt for an admin password.
	Sudo bool
}

// Env describes the machine being planned for.
type Env struct {
	GOOS, GOARCH string
	// Managers lists the package managers already available
	// (doctor.PackageManagers names: brew, apt, dnf, pacman, winget, npm, pipx, pip, cargo).
	Managers []string
	// NeedsRosetta is true on Apple Silicon without Rosetta 2.
	NeedsRosetta bool
	// NpmGlobalWritable is false when `npm install -g` would need root
	// (distro-packaged node); netlistsvg then goes to ~/.local.
	NpmGlobalWritable bool
	// IncludeOptional also installs optional tools (waveform viewer).
	IncludeOptional bool
}

// Preference order of package managers per OS. pip is deliberately last:
// distro Pythons (PEP 668) refuse `pip install --user`, and pip's user bin
// directory is usually off $PATH. pipx avoids both problems.
func preference(goos string) []string {
	switch goos {
	case "darwin":
		return []string{"brew", "npm", "pipx", "cargo", "pip"}
	case "windows":
		return []string{"winget", "npm", "pipx", "cargo", "pip"}
	default:
		return []string{"apt", "dnf", "pacman", "brew", "npm", "pipx", "cargo", "pip"}
	}
}

// HomebrewInstall is Homebrew's official installer command.
const HomebrewInstall = `/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"`

// RosettaInstall installs Rosetta 2 (Go Configure's yosys and eda-placer are
// x86_64-only binaries).
const RosettaInstall = "sudo softwareupdate --install-rosetta --agree-to-license"

// bootstrap returns the command that installs manager m using what is
// available, or "" if m cannot be bootstrapped automatically here.
func bootstrap(m string, env Env, have map[string]bool) string {
	sys := func(pkgs map[string]string) string {
		for _, sm := range []string{"brew", "apt", "dnf", "pacman", "winget"} {
			if have[sm] {
				if c, ok := pkgs[sm]; ok {
					return c
				}
			}
		}
		return ""
	}
	switch m {
	case "brew":
		if env.GOOS == "darwin" {
			return HomebrewInstall
		}
	case "npm":
		return sys(map[string]string{
			"brew":   "brew install node",
			"apt":    "sudo apt-get install -y nodejs npm",
			"dnf":    "sudo dnf install -y nodejs npm",
			"pacman": "sudo pacman -S --needed --noconfirm nodejs npm",
			"winget": "winget install -e --id OpenJS.NodeJS.LTS",
		})
	case "pipx":
		if c := sys(map[string]string{
			"brew":   "brew install pipx",
			"apt":    "sudo apt-get install -y pipx",
			"dnf":    "sudo dnf install -y pipx",
			"pacman": "sudo pacman -S --needed --noconfirm python-pipx",
		}); c != "" {
			return c
		}
		if have["pip"] {
			if env.GOOS == "windows" {
				return "py -m pip install --user pipx"
			}
			return "python3 -m pip install --user pipx"
		}
	}
	return ""
}

// Plan returns the ordered steps that make the machine ready, given a doctor
// report. It never includes steps for things that already pass.
func Plan(rep doctor.Report, env Env) []Step {
	have := map[string]bool{}
	for _, m := range env.Managers {
		have[m] = true
	}
	var steps []Step
	seen := map[string]bool{}
	add := func(s Step) {
		if s.Cmd == "" || seen[s.Cmd] {
			return
		}
		seen[s.Cmd] = true
		s.Sudo = s.Sudo || strings.HasPrefix(s.Cmd, "sudo ")
		steps = append(steps, s)
	}

	if env.NeedsRosetta {
		add(Step{Kind: System, Title: "Rosetta 2 (Go Configure's yosys and eda-placer are Intel binaries)", Cmd: RosettaInstall})
	}

	// On macOS everything else is bootstrapped through Homebrew, so install
	// it first whenever anything is missing.
	if env.GOOS == "darwin" && !have["brew"] {
		for _, r := range rep.Results {
			if r.Status != doctor.Pass && len(r.Dep.Install) > 0 && (!r.Dep.Optional || env.IncludeOptional) {
				add(Step{Kind: Bootstrap, Title: "install Homebrew (macOS package manager)", Cmd: HomebrewInstall})
				have["brew"] = true
				break
			}
		}
	}

	pref := preference(env.GOOS)
	aptUpdated := false
	for _, r := range rep.Results {
		if r.Status == doctor.Pass || len(r.Dep.Install) == 0 {
			continue
		}
		if r.Dep.Optional && !env.IncludeOptional {
			continue
		}
		mgr, cmd := "", ""
		for _, m := range pref {
			c, ok := r.Dep.Install[m]
			if !ok {
				continue
			}
			if have[m] || bootstrap(m, env, have) != "" {
				mgr, cmd = m, c
				break
			}
		}
		if mgr == "" {
			continue // nothing can install it here; doctor shows the manual hint
		}
		if !have[mgr] {
			add(Step{Kind: Bootstrap, Title: "install " + mgr, Cmd: bootstrap(mgr, env, have)})
			have[mgr] = true
		}
		if mgr == "apt" && !aptUpdated {
			add(Step{Kind: Bootstrap, Title: "refresh apt package lists", Cmd: "sudo apt-get update"})
			aptUpdated = true
		}
		if mgr == "npm" && env.GOOS != "windows" && !env.NpmGlobalWritable {
			// distro node: avoid `sudo npm -g`; install into ~/.local/bin,
			// which shrike searches.
			cmd = strings.Replace(cmd, "npm install -g ", `npm install -g --prefix "$HOME/.local" `, 1)
		}
		add(Step{Kind: Install, Title: r.Dep.Name + " — " + r.Dep.Purpose, Cmd: cmd})
	}
	return batch(steps)
}

// batch merges consecutive-or-not installs for the same system package
// manager into one command (one password prompt, one dependency solve).
func batch(steps []Step) []Step {
	prefixes := []string{
		"brew install ", "sudo apt-get install -y ", "sudo dnf install -y ",
		"sudo pacman -S --needed --noconfirm ",
	}
	type group struct {
		idx  int
		pkgs []string
	}
	groups := map[string]*group{}
	var out []Step
	for _, s := range steps {
		p := ""
		if s.Kind == Install {
			for _, cand := range prefixes {
				rest := strings.TrimPrefix(s.Cmd, cand)
				if rest != s.Cmd && !strings.HasPrefix(rest, "--") && !strings.Contains(rest, " ") {
					p = cand
					break
				}
			}
		}
		if p == "" {
			out = append(out, s)
			continue
		}
		pkg := strings.TrimPrefix(s.Cmd, p)
		if g, ok := groups[p]; ok {
			g.pkgs = append(g.pkgs, pkg)
			out[g.idx].Title += "; " + s.Title
			continue
		}
		groups[p] = &group{idx: len(out), pkgs: []string{pkg}}
		out = append(out, s)
	}
	for p, g := range groups {
		pk := append([]string(nil), g.pkgs...)
		sort.Strings(pk)
		pk = dedupe(pk)
		out[g.idx].Cmd = p + strings.Join(pk, " ")
	}
	return out
}

func dedupe(s []string) []string {
	var out []string
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}

// NeedsSudo reports whether any step will ask for an admin password.
func NeedsSudo(steps []Step) bool {
	for _, s := range steps {
		if s.Sudo {
			return true
		}
	}
	return false
}
