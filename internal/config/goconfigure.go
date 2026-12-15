package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// Layout under Go Configure's "external" directory, taken from
// trholding/shrike-gen's Makefile (Linux install):
//
//	GCSW := /opt/go-configure-sw-hub/bin/external
//	YOSYS      := $(GCSW)/yosys/v59/yosys
//	VERILATOR  := $(GCSW)/verilator/bin/verilator_bin
//	EDA_PLACER := $(GCSW)/eda-placer/v23/eda-placer
//
// The versioned directories (v59, v23) change between releases, so discovery
// walks the tree and prefers the highest vNN.
const LinuxExternal = "/opt/go-configure-sw-hub/bin/external"

// GoConfigureRoots returns candidate install roots for the current OS.
//
// TODO(verify-against-local-goconfigure): only the Linux path is confirmed by
// the reference repo. The macOS and Windows roots below are the vendor's
// customary install locations and are searched recursively for the binaries,
// so an exact sub-path is not required; users can always override in
// config.toml ([goconfigure] root / yosys / eda_placer / verilator).
//
// SHRIKE_GOCONFIGURE_ROOTS (a $PATH-style list) replaces the built-in search
// locations; set it empty to disable discovery.
func GoConfigureRoots(goos string) []string {
	if v, ok := os.LookupEnv("SHRIKE_GOCONFIGURE_ROOTS"); ok {
		var roots []string
		for _, r := range filepath.SplitList(v) {
			if r != "" {
				roots = append(roots, r)
			}
		}
		return roots
	}
	switch goos {
	case "darwin":
		roots := []string{"/opt/go-configure-sw-hub"}
		matches, _ := filepath.Glob("/Applications/*Go*Configure*")
		roots = append(roots, matches...)
		if home, err := os.UserHomeDir(); err == nil {
			m, _ := filepath.Glob(filepath.Join(home, "Applications", "*Go*Configure*"))
			roots = append(roots, m...)
		}
		return roots
	case "windows":
		var roots []string
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			for _, pat := range []string{"Renesas*", "*Go Configure*", "Dialog*"} {
				m, _ := filepath.Glob(filepath.Join(base, pat))
				roots = append(roots, m...)
			}
		}
		return roots
	default:
		return []string{"/opt/go-configure-sw-hub", "/opt/renesas"}
	}
}

// GoConfigurePaths are resolved absolute binary paths (empty = not found).
type GoConfigurePaths struct {
	Yosys     string
	Verilator string
	EDAPlacer string
	Source    string // "config", "discovered:<root>", or ""
}

// Complete reports whether all three binaries were found.
func (p GoConfigurePaths) Complete() bool {
	return p.Yosys != "" && p.Verilator != "" && p.EDAPlacer != ""
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// ResolveGoConfigure merges explicit config with auto-discovery.
func ResolveGoConfigure(gc GoConfigure, roots []string) GoConfigurePaths {
	out := GoConfigurePaths{}
	if isFile(gc.Yosys) {
		out.Yosys = gc.Yosys
	}
	if isFile(gc.Verilator) {
		out.Verilator = gc.Verilator
	}
	if isFile(gc.EDAPlacer) {
		out.EDAPlacer = gc.EDAPlacer
	}
	if out.Complete() {
		out.Source = "config"
		return out
	}
	search := roots
	if gc.Root != "" {
		search = append([]string{gc.Root}, roots...)
	}
	for _, r := range search {
		found := ProbeRoot(r)
		if out.Yosys == "" {
			out.Yosys = found.Yosys
		}
		if out.Verilator == "" {
			out.Verilator = found.Verilator
		}
		if out.EDAPlacer == "" {
			out.EDAPlacer = found.EDAPlacer
		}
		if found.Yosys != "" || found.EDAPlacer != "" {
			out.Source = "discovered:" + r
		}
		if out.Complete() {
			break
		}
	}
	return out
}

// ProbeRoot walks root (bounded depth) looking for Go Configure's bundled
// yosys, verilator_bin and eda-placer. It prefers paths inside the
// vendor-bundled directories (".../yosys/vNN/yosys", ".../eda-placer/vNN/eda-placer")
// and the highest version number when several exist.
func ProbeRoot(root string) GoConfigurePaths {
	var yosys, veril, placer []string
	if root == "" {
		return GoConfigurePaths{}
	}
	if _, err := os.Stat(root); err != nil {
		return GoConfigurePaths{}
	}
	const maxDepth = 9
	base := strings.Count(filepath.Clean(root), string(filepath.Separator))
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if strings.Count(p, string(filepath.Separator))-base > maxDepth {
				return fs.SkipDir
			}
			return nil
		}
		switch d.Name() {
		case exe("yosys"):
			if strings.Contains(filepath.ToSlash(p), "/yosys/") {
				yosys = append(yosys, p)
			}
		case exe("verilator_bin"):
			veril = append(veril, p)
		case exe("eda-placer"):
			placer = append(placer, p)
		}
		return nil
	})
	return GoConfigurePaths{Yosys: best(yosys), Verilator: best(veril), EDAPlacer: best(placer)}
}

// best picks the candidate with the highest "/vNN/" path component.
func best(c []string) string {
	if len(c) == 0 {
		return ""
	}
	sort.SliceStable(c, func(i, j int) bool { return version(c[i]) > version(c[j]) })
	return c[0]
}

func version(p string) int {
	v := -1
	for _, part := range strings.Split(filepath.ToSlash(p), "/") {
		if len(part) > 1 && part[0] == 'v' {
			if n, err := strconv.Atoi(part[1:]); err == nil && n > v {
				v = n
			}
		}
	}
	return v
}

func isFile(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// ErrNoGoConfigure is returned when the proprietary toolchain is missing.
var ErrNoGoConfigure = errors.New("synthesis toolchain not found: install Renesas Go Configure Software Hub, then run `shrike setup`")

// GoConfigureDownloadURL is the official Renesas product page.
const GoConfigureDownloadURL = "https://www.renesas.com/software-tool/go-configure-software-hub"
