package panes

import (
	"fmt"
	"path/filepath"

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

// ModuleList renders the module list; the top module is marked ★.
func (f *Files) ModuleList(h int, active bool) string {
	if len(f.Modules) == 0 {
		return theme.Label.Render("no modules in ffpga/src")
	}
	items := make([]string, len(f.Modules))
	for i, m := range f.Modules {
		mark := " "
		if m.Name == f.Top || m.IsTop {
			mark = "★"
		}
		items[i] = fmt.Sprintf("%s %s", mark, m.Name)
	}
	return theme.List(items, f.ModIdx, h, active && f.Focus == 1)
}
