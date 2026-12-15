// Package schematic renders a Verilog module as an IEEE-style gate schematic:
//
//	Verilog → yosys JSON → netlistsvg SVG → themed SVG → resvg PNG → terminal
//
// Two views are supported: RTL (hierarchy/proc, preserving textbook gates,
// muxes, adders and flip-flops) and Synth (yosys `synth`, mapped logic).
// Outputs are cached under ffpga/build/schematic keyed by a content hash.
package schematic

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/AnirudhGirish/shrike-tui/internal/execx"
)

// Mode selects the yosys flow.
type Mode string

const (
	RTL   Mode = "rtl"
	Synth Mode = "synth"
)

// ParseMode validates a mode string.
func ParseMode(s string) (Mode, error) {
	switch strings.ToLower(s) {
	case "", "rtl", "gate", "gates":
		return RTL, nil
	case "synth", "synthesized", "mapped":
		return Synth, nil
	}
	return "", fmt.Errorf("unknown schematic mode %q (rtl | synth)", s)
}

// Theme selects colors.
type Theme string

const (
	Dark  Theme = "dark"
	Light Theme = "light"
)

// Request describes a schematic to produce.
type Request struct {
	Sources []string
	Module  string
	Mode    Mode
	Theme   Theme
	Zoom    float64
	OutDir  string // cache directory (e.g. <project>/ffpga/build/schematic)
}

// Tools are the external binaries used.
type Tools struct {
	Yosys       string
	Netlistsvg  string
	Resvg       string // preferred
	RsvgConvert string // fallback rasterizer
}

// Artifacts are the produced files.
type Artifacts struct {
	JSON, SVG, StyledSVG, PNG string
	Cached                    bool
}

// ErrNoYosys etc. report missing tools.
var (
	ErrNoYosys      = errors.New("yosys not found (install yosys or Go Configure; see `shrike doctor`)")
	ErrNoNetlistsvg = errors.New("netlistsvg not found (`npm install -g netlistsvg`)")
)

// Key returns the content hash for a request.
func Key(r Request) (string, error) {
	h := sha256.New()
	srcs := append([]string(nil), r.Sources...)
	sort.Strings(srcs)
	for _, s := range srcs {
		f, err := os.Open(s)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00", filepath.Base(s))
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return "", err
		}
	}
	fmt.Fprintf(h, "\x00%s\x00%s\x00%s\x00%g", r.Module, r.Mode, r.Theme, r.Zoom)
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// YosysScript returns the yosys commands for the mode.
func YosysScript(r Request, jsonOut string) string {
	var b strings.Builder
	b.WriteString("read_verilog -sv")
	for _, s := range r.Sources {
		b.WriteString(" " + yosysQuote(s))
	}
	b.WriteString("\n")
	if r.Mode == Synth {
		fmt.Fprintf(&b, "synth -top %s\n", r.Module)
	} else {
		fmt.Fprintf(&b, "hierarchy -top %s\nproc\nopt_clean\n", r.Module)
	}
	fmt.Fprintf(&b, "write_json %s\n", yosysQuote(jsonOut))
	return b.String()
}

func yosysQuote(s string) string {
	if strings.ContainsAny(s, " \t\"") {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return s
}

// Paths returns artifact paths for a key.
func Paths(r Request, key string) Artifacts {
	base := filepath.Join(r.OutDir, fmt.Sprintf("%s-%s-%s", r.Module, r.Mode, key))
	return Artifacts{JSON: base + ".json", SVG: base + ".svg", StyledSVG: base + "." + string(r.Theme) + ".svg", PNG: base + ".png"}
}

// Generate runs the pipeline (or returns cached artifacts).
func Generate(ctx context.Context, run execx.Runner, t Tools, r Request, sink execx.Sink) (Artifacts, error) {
	if r.Mode == "" {
		r.Mode = RTL
	}
	if r.Theme == "" {
		r.Theme = Dark
	}
	if r.Zoom <= 0 {
		r.Zoom = 2
	}
	if r.Module == "" {
		return Artifacts{}, errors.New("no module selected")
	}
	if len(r.Sources) == 0 {
		return Artifacts{}, errors.New("no Verilog sources")
	}
	key, err := Key(r)
	if err != nil {
		return Artifacts{}, err
	}
	a := Paths(r, key)
	info := func(s string) {
		if sink != nil {
			sink(execx.Line{Stream: execx.Info, Text: s})
		}
	}
	if exists(a.StyledSVG) && (exists(a.PNG) || (t.Resvg == "" && t.RsvgConvert == "")) {
		a.Cached = true
		if !exists(a.PNG) {
			a.PNG = ""
		}
		info("schematic cache hit (" + key + ")")
		return a, nil
	}
	if t.Yosys == "" {
		return a, ErrNoYosys
	}
	if t.Netlistsvg == "" {
		return a, ErrNoNetlistsvg
	}
	if err := os.MkdirAll(r.OutDir, 0o755); err != nil {
		return a, err
	}
	script := filepath.Join(r.OutDir, fmt.Sprintf("%s-%s-%s.ys", r.Module, r.Mode, key))
	if err := os.WriteFile(script, []byte(YosysScript(r, a.JSON)), 0o644); err != nil {
		return a, err
	}
	steps := []execx.Cmd{
		{Name: t.Yosys, Args: []string{"-q", "-s", script}},
		{Name: t.Netlistsvg, Args: []string{a.JSON, "-o", a.SVG}},
	}
	for _, c := range steps {
		info("$ " + c.Display())
		if err := run.Run(ctx, c, sink); err != nil {
			return a, fmt.Errorf("%s: %w", filepath.Base(c.Name), err)
		}
	}
	svg, err := os.ReadFile(a.SVG)
	if err != nil {
		return a, err
	}
	if err := os.WriteFile(a.StyledSVG, []byte(StyleSVG(string(svg), r.Theme)), 0o644); err != nil {
		return a, err
	}
	var raster execx.Cmd
	switch {
	case t.Resvg != "":
		raster = execx.Cmd{Name: t.Resvg, Args: []string{"--zoom", fmt.Sprintf("%g", r.Zoom), a.StyledSVG, a.PNG}}
	case t.RsvgConvert != "":
		raster = execx.Cmd{Name: t.RsvgConvert, Args: []string{"-z", fmt.Sprintf("%g", r.Zoom), "-o", a.PNG, a.StyledSVG}}
	default:
		info("no rasterizer (resvg/rsvg-convert): SVG only — press o to open it externally")
		a.PNG = ""
		return a, nil
	}
	info("$ " + raster.Display())
	if err := run.Run(ctx, raster, sink); err != nil {
		return a, fmt.Errorf("rasterize: %w", err)
	}
	return a, nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
