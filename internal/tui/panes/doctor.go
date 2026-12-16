package panes

import (
	"fmt"
	"github.com/charmbracelet/lipgloss"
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
			detail := doctor.Tilde(x.Path)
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
// Every line is styled on its own: lipgloss pads multi-line renders into a
// block, which misaligns indented continuation lines.
func (d *Doctor) Wizard(boardName string, width int) string {
	var b strings.Builder
	line := func(parts ...string) { b.WriteString(strings.Join(parts, "") + "\n") }
	lbl, key := theme.Label.Render, theme.Key.Render
	line(theme.Title.Render("Board firmware (" + boardName + ")"))
	line(lbl("1. RP2040/RP2350: hold BOOT, plug in USB-C,"))
	line(lbl("   release BOOT; a drive appears"))
	line(lbl("   Shrike-Fi: just plug it in"))
	line(lbl("2. "), key("w"), lbl(" download + install MicroPython"))
	line(lbl("3. "), key("p"), lbl(" probe for the shrike module"))
	line("")
	line(theme.Title.Render("Toolchain"))
	line(key("g"), lbl(" set Go Configure install path"))
	line(key("r"), lbl(" re-run checks"))
	line("")
	line(lbl("Install everything that is missing:"))
	line(lbl("quit with "), key("q"), lbl(", then run "), theme.Text.Render("shrike setup"))
	line("")
	if d.Editing {
		b.WriteString(d.Input.View() + "\n")
	}
	if d.Confirm != "" {
		b.WriteString(theme.Warn.Render(d.Confirm+" [y/N]") + "\n")
	}
	if d.Msg != "" {
		// Results can be long (an mpremote error): wrap, don't cut.
		b.WriteString(lipgloss.NewStyle().Width(max(10, width)).Render(d.Msg) + "\n")
	}
	return b.String()
}
