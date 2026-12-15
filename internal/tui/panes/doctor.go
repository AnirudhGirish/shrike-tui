package panes

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"

	"github.com/AnirudhGirish/shrike-tui/internal/config"
	"github.com/AnirudhGirish/shrike-tui/internal/doctor"
	"github.com/AnirudhGirish/shrike-tui/internal/tui/theme"
)

// Doctor is the setup pane: dependency checklist, Go Configure path editor
// and board firmware wizard.
type Doctor struct {
	Report  *doctor.Report
	Input   textinput.Model
	Editing bool
	Confirm string // pending confirmation question (y/n)
	Msg     string
	Running bool
}

// NewDoctor builds the pane.
func NewDoctor() Doctor {
	ti := textinput.New()
	ti.Placeholder = "/opt/go-configure-sw-hub  (folder containing bin/external/…)"
	ti.Prompt = "Go Configure path › "
	ti.CharLimit = 512
	return Doctor{Input: ti}
}

// Checklist renders the dependency report.
func (d *Doctor) Checklist() string {
	var b strings.Builder
	if d.Running && d.Report == nil {
		b.WriteString(theme.Title.Render("checking dependencies…") + "\n")
	}
	if r := d.Report; r != nil {
		p, w, f := r.Counts()
		fmt.Fprintf(&b, "%s  %s  %s   %s\n",
			theme.Good.Render(fmt.Sprintf("✓ %d ok", p)), theme.Warn.Render(fmt.Sprintf("! %d warn", w)),
			theme.Bad.Render(fmt.Sprintf("✗ %d missing", f)), theme.Label.Render("package managers: "+strings.Join(r.PkgManagers, ", ")))
		gc := "not found — " + config.GoConfigureDownloadURL
		if r.GoConfigure.Source != "" {
			gc = r.GoConfigure.Source
		}
		b.WriteString(theme.Label.Render("Go Configure: ") + theme.Text.Render(gc) + "\n")
		var group doctor.Group
		for _, x := range r.Results {
			if x.Dep.Group != group {
				group = x.Dep.Group
				b.WriteString(theme.Title.Render(string(group)) + "\n")
			}
			sym := theme.Good.Render("✓")
			switch x.Status {
			case doctor.Warn:
				sym = theme.Warn.Render("!")
			case doctor.Fail:
				sym = theme.Bad.Render("✗")
			}
			detail := x.Path
			if x.Version != "" {
				detail += "  " + x.Version
			}
			if x.Path == "" {
				detail = x.Dep.Purpose
			}
			fmt.Fprintf(&b, " %s %-24s %s\n", sym, x.Dep.Name, theme.Label.Render(detail))
			if x.Hint != "" && x.Status != doctor.Pass {
				b.WriteString("     " + theme.Key.Render("→ ") + theme.Text.Render(x.Hint) + "\n")
			}
		}
	}
	return b.String()
}

// Wizard renders the Go Configure path editor and board firmware wizard.
func (d *Doctor) Wizard(boardName string) string {
	var b strings.Builder
	b.WriteString(theme.Title.Render("Board firmware wizard ("+boardName+")") + "\n")
	b.WriteString(theme.Label.Render("1. RP2040/RP2350: hold BOOT, plug in USB-C,\n   release → RPI-RP2 / RP2350 drive appears\n"))
	b.WriteString(theme.Label.Render("   Shrike-Fi: plug in; esptool flashes over USB\n"))
	b.WriteString(theme.Label.Render("2. ") + theme.Key.Render("w") + theme.Label.Render(" download latest vicharak-in/shrike\n   MicroPython and install it\n"))
	b.WriteString(theme.Label.Render("3. ") + theme.Key.Render("p") + theme.Label.Render(" probe for MicroPython + shrike module\n"))
	b.WriteString("\n" + theme.Title.Render("Toolchain") + "\n")
	b.WriteString(theme.Key.Render("g") + theme.Label.Render(" set Go Configure install path\n"))
	b.WriteString(theme.Key.Render("r") + theme.Label.Render(" re-run checks\n"))
	b.WriteString(theme.Label.Render("install everything that is missing\n(quit with q, then run):\n  shrike setup\n\n"))
	if d.Editing {
		b.WriteString(d.Input.View() + "\n")
	}
	if d.Confirm != "" {
		b.WriteString(theme.Warn.Render(d.Confirm+" [y/N]") + "\n")
	}
	if d.Msg != "" {
		b.WriteString(d.Msg + "\n")
	}
	return b.String()
}
