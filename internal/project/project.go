// Package project scaffolds Shrike FPGA projects and inspects their sources.
//
// Layout (compatible with Go Configure / shrike-gen):
//
//	<name>/
//	  shrike.toml          project manifest
//	  io_map.pcf           pin constraints
//	  ffpga/src/*.v        synthesizable RTL
//	  ffpga/build/         build outputs (generated)
//	  tb/tb_main.v         simulation testbench(es)
package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/AnirudhGirish/shrike-tui/internal/boards"
	"github.com/AnirudhGirish/shrike-tui/internal/boards/pinmaps"
	"github.com/AnirudhGirish/shrike-tui/templates"
)

// ManifestName is the project manifest file name.
const ManifestName = "shrike.toml"

// Manifest is shrike.toml.
type Manifest struct {
	Name  string `toml:"name"`
	Board string `toml:"board"`
	Top   string `toml:"top"`
	Sim   Sim    `toml:"sim"`
}

// Sim configures simulation.
type Sim struct {
	Testbench string `toml:"testbench"` // relative path, default tb/tb_main.v
	TopModule string `toml:"top"`       // testbench module, default tb_main
}

// Project is a loaded project.
type Project struct {
	Dir      string
	Manifest Manifest
}

// Paths.
func (p *Project) SrcDir() string   { return filepath.Join(p.Dir, "ffpga", "src") }
func (p *Project) BuildDir() string { return filepath.Join(p.Dir, "ffpga", "build") }
func (p *Project) PCF() string      { return filepath.Join(p.Dir, "io_map.pcf") }
func (p *Project) TBDir() string    { return filepath.Join(p.Dir, "tb") }
func (p *Project) SimDir() string   { return filepath.Join(p.Dir, "sim_build") }

// Testbench returns the absolute testbench path.
func (p *Project) Testbench() string {
	tb := p.Manifest.Sim.Testbench
	if tb == "" {
		tb = filepath.Join("tb", "tb_main.v")
	}
	return filepath.Join(p.Dir, tb)
}

// TestbenchTop returns the testbench's top module name.
func (p *Project) TestbenchTop() string {
	if p.Manifest.Sim.TopModule != "" {
		return p.Manifest.Sim.TopModule
	}
	return "tb_main"
}

// Board returns the project's board info.
func (p *Project) Board() (boards.Info, error) { return boards.Get(p.Manifest.Board) }

// ErrNotProject means no shrike.toml was found.
var ErrNotProject = errors.New("not inside a shrike project (no shrike.toml found; run `shrike init <name>`)")

// Find walks up from dir to locate shrike.toml.
func Find(dir string) (*Project, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	for d := abs; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ManifestName)); err == nil {
			return Load(d)
		}
		if filepath.Dir(d) == d {
			return nil, ErrNotProject
		}
	}
}

// Load reads a project from its root directory.
func Load(dir string) (*Project, error) {
	var m Manifest
	if _, err := toml.DecodeFile(filepath.Join(dir, ManifestName), &m); err != nil {
		return nil, fmt.Errorf("read %s: %w", ManifestName, err)
	}
	if m.Name == "" {
		m.Name = filepath.Base(dir)
	}
	if m.Board == "" {
		m.Board = string(boards.ShrikeLite)
	}
	return &Project{Dir: dir, Manifest: m}, nil
}

// SaveManifest writes shrike.toml.
func (p *Project) SaveManifest() error {
	f, err := os.Create(filepath.Join(p.Dir, ManifestName))
	if err != nil {
		return err
	}
	defer f.Close()
	fmt.Fprintln(f, "# shrike-tui project manifest")
	return toml.NewEncoder(f).Encode(p.Manifest)
}

// InitOptions configures Init.
type InitOptions struct {
	Name     string
	Dir      string // parent directory
	Board    string
	Template string
	Force    bool
}

var validName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_\-]*$`)

// Init scaffolds a new project and returns it.
func Init(o InitOptions) (*Project, error) {
	if !validName.MatchString(o.Name) {
		return nil, fmt.Errorf("invalid project name %q (letters, digits, _ and -; must not start with a digit)", o.Name)
	}
	b, err := boards.Get(o.Board)
	if err != nil {
		return nil, err
	}
	if o.Template == "" {
		o.Template = "blink"
	}
	var tmpl *templates.Info
	for i := range templates.List {
		if templates.List[i].Name == o.Template {
			tmpl = &templates.List[i]
		}
	}
	if tmpl == nil {
		var names []string
		for _, t := range templates.List {
			names = append(names, t.Name)
		}
		return nil, fmt.Errorf("unknown template %q (want one of %s)", o.Template, strings.Join(names, ", "))
	}
	root := filepath.Join(o.Dir, o.Name)
	if entries, err := os.ReadDir(root); err == nil && len(entries) > 0 && !o.Force {
		return nil, fmt.Errorf("%s already exists and is not empty (use --force)", root)
	}
	repl := strings.NewReplacer("{{PROJECT}}", o.Name, "{{TOP}}", tmpl.Top, "{{BOARD}}", b.Name)
	err = fs.WalkDir(templates.FS, tmpl.Name, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(path, tmpl.Name), "/")
		if rel == "" {
			return nil
		}
		dst := filepath.Join(root, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		data, err := templates.FS.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, []byte(repl.Replace(string(data))), 0o644)
	})
	if err != nil {
		return nil, err
	}
	pcfPath := filepath.Join(root, "io_map.pcf")
	if _, err := os.Stat(pcfPath); errors.Is(err, fs.ErrNotExist) {
		preset, err := pinmaps.Get(string(b.ID))
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(pcfPath, []byte(preset), 0o644); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "ffpga", "build"), 0o755); err != nil {
		return nil, err
	}
	gi := "ffpga/build/\nsim_build/\n*.vcd\n"
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(gi), 0o644); err != nil {
		return nil, err
	}
	p := &Project{Dir: root, Manifest: Manifest{
		Name: o.Name, Board: string(b.ID), Top: tmpl.Top,
		Sim: Sim{Testbench: "tb/tb_main.v", TopModule: "tb_main"},
	}}
	return p, p.SaveManifest()
}

// SourceFiles returns sorted .v/.sv files under ffpga/src.
func (p *Project) SourceFiles() ([]string, error) { return verilogFiles(p.SrcDir()) }

// TestbenchFiles returns sorted .v/.sv files under tb/.
func (p *Project) TestbenchFiles() ([]string, error) { return verilogFiles(p.TBDir()) }

func verilogFiles(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && (strings.HasSuffix(path, ".v") || strings.HasSuffix(path, ".sv")) {
			out = append(out, path)
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	sort.Strings(out)
	return out, err
}

// Modules parses every source file and returns all declared modules.
func (p *Project) Modules() ([]Module, error) {
	files, err := p.SourceFiles()
	if err != nil {
		return nil, err
	}
	var mods []Module
	srcs := map[string]string{}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		srcs[f] = string(src)
		for _, m := range ParseModules(string(src)) {
			m.File = f
			mods = append(mods, m)
		}
	}
	known := map[string]bool{}
	for _, m := range mods {
		known[m.Name] = true
	}
	for i, m := range mods {
		if d, ok := ModuleDetails(srcs[m.File], m.Name, known); ok {
			mods[i].Details = &d
		}
	}
	return mods, nil
}

// Files returns every project file of interest (relative paths), for the TUI tree.
func (p *Project) Files() ([]string, error) {
	var out []string
	err := filepath.WalkDir(p.Dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(p.Dir, path)
		if d.IsDir() {
			if rel == filepath.Join("ffpga", "build") || rel == "sim_build" || strings.HasPrefix(d.Name(), ".") && rel != "." {
				return fs.SkipDir
			}
			return nil
		}
		switch filepath.Ext(path) {
		case ".v", ".sv", ".pcf", ".toml", ".py", ".vh":
			out = append(out, rel)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}
