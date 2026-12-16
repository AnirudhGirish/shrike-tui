package panes

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/AnirudhGirish/shrike-tui/internal/project"
	"github.com/AnirudhGirish/shrike-tui/internal/tui/theme"
)

// Files is the project file tree plus the parsed Verilog module list.
type Files struct {
	Files   []string // relative to project root
	Modules []project.Module
	Top     string
	Focus   int // 0 = files, 1 = modules
	FileIdx int
	ModIdx  int
	Open    map[string]bool // modules whose dropdown is open
}

// ToggleModule opens or closes the selected module's dropdown.
func (f *Files) ToggleModule() {
	name := f.SelectedModule()
	if name == "" {
		return
	}
	if f.Open == nil {
		f.Open = map[string]bool{}
	}
	f.Open[name] = !f.Open[name]
}

// SetModuleOpen opens (or closes) the selected module's dropdown.
func (f *Files) SetModuleOpen(open bool) {
	if name := f.SelectedModule(); name != "" {
		if f.Open == nil {
			f.Open = map[string]bool{}
		}
		f.Open[name] = open
	}
}

// SelectedModuleLine is the line of the selected module's declaration.
func (f *Files) SelectedModuleLine() int {
	if f.ModIdx < len(f.Modules) {
		return f.Modules[f.ModIdx].Line
	}
	return 0
}

// Set replaces the content, keeping selections in range (and on the same
// names when they still exist).
func (f *Files) Set(files []string, mods []project.Module, top string) {
	prevFile, prevMod := f.SelectedFile(), f.SelectedModule()
	f.Files, f.Modules, f.Top = files, mods, top
	f.FileIdx, f.ModIdx = 0, 0
	for i, x := range files {
		if x == prevFile {
			f.FileIdx = i
		}
	}
	found := false
	for i, m := range mods {
		if m.Name == prevMod {
			f.ModIdx, found = i, true
		}
	}
	if !found {
		for i, m := range mods {
			if m.Name == top {
				f.ModIdx = i
			}
		}
	}
	if prevFile == "" {
		// pick main.v by default
		for i, x := range files {
			if filepath.Base(x) == "main.v" {
				f.FileIdx = i
			}
		}
	}
}

// SelectedFile returns the selected relative path ("" if none).
func (f *Files) SelectedFile() string {
	if f.FileIdx < len(f.Files) {
		return f.Files[f.FileIdx]
	}
	return ""
}

// SelectedModule returns the selected module name ("" if none).
func (f *Files) SelectedModule() string {
	if f.ModIdx < len(f.Modules) {
		return f.Modules[f.ModIdx].Name
	}
	return ""
}

// SelectedModuleFile returns the file declaring the selected module.
func (f *Files) SelectedModuleFile() string {
	if f.ModIdx < len(f.Modules) {
		return f.Modules[f.ModIdx].File
	}
	return ""
}

// Move moves the cursor in the focused list.
func (f *Files) Move(n int) {
	if f.Focus == 0 {
		f.FileIdx = clamp(f.FileIdx+n, len(f.Files))
	} else {
		f.ModIdx = clamp(f.ModIdx+n, len(f.Modules))
	}
}

// MoveModule moves the module cursor regardless of focus.
func (f *Files) MoveModule(n int) { f.ModIdx = clamp(f.ModIdx+n, len(f.Modules)) }

func clamp(i, n int) int {
	if n == 0 {
		return 0
	}
	return min(max(i, 0), n-1)
}

// FileList renders the file list.
func (f *Files) FileList(h int, active bool) string {
	if len(f.Files) == 0 {
		return theme.Label.Render("no project — run `shrike init <name>`")
	}
	return theme.List(f.Files, f.FileIdx, h, active && f.Focus == 0)
}

// ModuleList renders the module list; the top module is marked ★. An open
// module (▾) lists its ports, parameters, submodules and the modules that
// use it. highlight shows the cursor as focused.
func (f *Files) ModuleList(h int, highlight bool) string {
	if len(f.Modules) == 0 {
		return theme.Label.Render("no modules in ffpga/src")
	}
	usedBy := map[string][]string{}
	for _, m := range f.Modules {
		if m.Details != nil {
			for _, in := range m.Details.Instances {
				usedBy[in.Type] = append(usedBy[in.Type], m.Name+"."+in.Name)
			}
		}
	}
	var lines []string
	cur := 0
	for i, m := range f.Modules {
		star := " "
		if m.Name == f.Top || m.IsTop {
			star = "★"
		}
		arrow := "▸"
		if f.Open[m.Name] {
			arrow = "▾"
		}
		item := fmt.Sprintf("%s %s %s", arrow, star, m.Name)
		switch {
		case i == f.ModIdx && highlight:
			cur = len(lines)
			lines = append(lines, theme.Selected.Render("› "+item))
		case i == f.ModIdx:
			cur = len(lines)
			lines = append(lines, theme.Cursor.Render("› "+item))
		default:
			lines = append(lines, theme.Text.Render("  "+item))
		}
		if f.Open[m.Name] {
			lines = append(lines, moduleDetails(m, usedBy[m.Name])...)
		}
	}
	// Scroll so the selected module and as much of its dropdown as fits are
	// visible.
	start := 0
	if cur >= h {
		start = cur - h + 1
	}
	if f.ModIdx < len(f.Modules) && f.Open[f.Modules[f.ModIdx].Name] {
		n := 1 + len(moduleDetails(f.Modules[f.ModIdx], usedBy[f.Modules[f.ModIdx].Name]))
		if cur+n > start+h {
			start = min(cur, cur+n-h)
		}
	}
	end := min(len(lines), start+h)
	return strings.Join(lines[start:end], "\n")
}

// moduleDetails are the dropdown lines under an open module.
func moduleDetails(m project.Module, usedBy []string) []string {
	const ind = "      "
	l, t, k := theme.Label.Render, theme.Text.Render, theme.Key.Render
	var out []string
	out = append(out, l(ind+filepath.Base(m.File)+":"+fmt.Sprint(m.Line)))
	d := m.Details
	if d == nil {
		return append(out, l(ind+"(could not read the ports)"))
	}
	for _, p := range d.Ports {
		dir := map[string]string{"input": "in ", "output": "out", "inout": "io "}[p.Dir]
		if dir == "" {
			dir = "?  "
		}
		out = append(out, l(ind)+k(dir)+t(" "+p.Name+p.Range))
	}
	for _, p := range d.Params {
		out = append(out, l(ind+"param ")+t(p.Name)+l(" = "+p.Value))
	}
	for _, in := range d.Instances {
		out = append(out, l(ind+"has ")+t(in.Name)+l(": "+in.Type))
	}
	for _, u := range usedBy {
		out = append(out, l(ind+"used in ")+t(u))
	}
	var logic []string
	if d.Always > 0 {
		logic = append(logic, fmt.Sprintf("%d always", d.Always))
	}
	if d.Assigns > 0 {
		logic = append(logic, fmt.Sprintf("%d assign", d.Assigns))
	}
	if d.Gates > 0 {
		logic = append(logic, fmt.Sprintf("%d gates", d.Gates))
	}
	if len(logic) > 0 {
		out = append(out, l(ind+strings.Join(logic, " · ")))
	}
	return out
}
