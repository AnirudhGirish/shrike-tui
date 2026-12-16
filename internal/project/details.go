package project

import (
	"regexp"
	"strconv"
	"strings"
)

// Port is one module port as declared.
type Port struct {
	Dir   string // input | output | inout
	Name  string
	Range string // "[7:0]", or "" for one bit
	Width int    // 0 when the range is not plain numbers
}

// Param is a module parameter with its default value as written.
type Param struct{ Name, Value string }

// Instance is a submodule instance inside a module.
type Instance struct{ Type, Name string }

// Details is what the Workspace shows when a module is expanded. It comes
// from a lexer-level reading of the source (comments and strings removed),
// not from elaboration, so generate loops and macros are not expanded.
type Details struct {
	Ports     []Port
	Params    []Param
	Instances []Instance // only types that are modules of the project
	Always    int        // always / always_ff / always_comb blocks
	Assigns   int        // continuous assign statements
	Gates     int        // gate primitives (and, xor, …)
}

var (
	endModule  = regexp.MustCompile(`\bendmodule\b`)
	dirDecl    = regexp.MustCompile(`^\s*(input|output|inout)\b`)
	bodyPort   = regexp.MustCompile(`(?m)\b(input|output|inout)\b([^;]*);`)
	paramDecl  = regexp.MustCompile(`\bparameter\b([^;]*)`)
	rangeRe    = regexp.MustCompile(`\[\s*([^\]:]+?)\s*:\s*([^\]]+?)\s*\]`)
	identRe    = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_$]*)\s*$`)
	alwaysRe   = regexp.MustCompile(`\balways(?:_ff|_comb|_latch)?\b`)
	gateRe     = regexp.MustCompile(`(?m)^\s*(?:and|or|xor|nand|nor|xnor|not|buf)\s*(?:#\s*\S+\s*)?[A-Za-z_(]`)
	assignRe   = regexp.MustCompile(`(?m)^\s*assign\b`)
	instanceRe = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_$]*)\s*(?:#\s*\((?:[^()]|\([^()]*\))*\)\s*)?([A-Za-z_][A-Za-z0-9_$]*)\s*\(`)
	attrRe     = regexp.MustCompile(`\(\*.*?\*\)`)
	typeWords  = map[string]bool{"wire": true, "reg": true, "logic": true, "signed": true, "unsigned": true, "integer": true, "tri": true, "var": true}
)

// ModuleDetails reads the ports, parameters, instances and process counts
// of module name in src. known lists the project's module names: only
// those are recognised as instance types.
func ModuleDetails(src, name string, known map[string]bool) (Details, bool) {
	clean := blank(src, stringLit)
	clean = blank(clean, blockComment)
	clean = blank(clean, lineComment)
	var start = -1
	for _, m := range moduleDecl.FindAllStringSubmatchIndex(clean, -1) {
		if clean[m[4]:m[5]] == name {
			start = m[5]
			break
		}
	}
	if start < 0 {
		return Details{}, false
	}
	rest := clean[start:]
	end := len(rest)
	if loc := endModule.FindStringIndex(rest); loc != nil {
		end = loc[0]
	}
	mod := rest[:end]

	// Header: optional #( parameters ) then ( ports ) then ;
	var d Details
	i := skipSpace(mod, 0)
	if i < len(mod) && mod[i] == '#' {
		j := skipSpace(mod, i+1)
		if inner, k, ok := parens(mod, j); ok {
			d.Params = append(d.Params, splitParams(inner)...)
			i = skipSpace(mod, k)
		}
	}
	body := mod
	if inner, k, ok := parens(mod, i); ok {
		d.Ports = ansiPorts(inner)
		body = mod[k:]
	}
	if semi := strings.IndexByte(body, ';'); semi >= 0 {
		body = body[semi+1:]
	}
	// Non-ANSI style: directions declared in the body.
	if len(d.Ports) == 0 || d.Ports[0].Dir == "" {
		order := map[string]int{}
		for i, p := range d.Ports {
			order[p.Name] = i
		}
		var decl []Port
		for _, m := range bodyPort.FindAllStringSubmatch(body, -1) {
			decl = append(decl, ansiPorts(m[1]+" "+m[2])...)
		}
		if len(d.Ports) == 0 {
			d.Ports = decl
		} else {
			for _, p := range decl {
				if i, ok := order[p.Name]; ok {
					d.Ports[i] = p
				}
			}
		}
	}
	for _, m := range paramDecl.FindAllStringSubmatch(body, -1) {
		d.Params = append(d.Params, splitParams("parameter "+m[1])...)
	}
	for _, m := range instanceRe.FindAllStringSubmatch(body, -1) {
		if known[m[1]] && m[1] != name {
			d.Instances = append(d.Instances, Instance{Type: m[1], Name: m[2]})
		}
	}
	d.Always = len(alwaysRe.FindAllStringIndex(body, -1))
	d.Assigns = len(assignRe.FindAllStringIndex(body, -1))
	d.Gates = len(gateRe.FindAllStringIndex(body, -1))
	return d, true
}

func skipSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	return i
}

// parens returns the text inside the balanced parentheses starting at i.
func parens(s string, i int) (string, int, bool) {
	if i >= len(s) || s[i] != '(' {
		return "", i, false
	}
	depth := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return s[i+1 : j], j + 1, true
			}
		}
	}
	return "", i, false
}

// splitTop splits on commas outside brackets, braces and parentheses.
func splitTop(s string) []string {
	var out []string
	depth, last := 0, 0
	for i, c := range s {
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[last:i])
				last = i + 1
			}
		}
	}
	return append(out, s[last:])
}

// ansiPorts reads a port list. A name without a direction keeps the
// direction and range of the port before it ("input [3:0] a, b").
func ansiPorts(list string) []Port {
	var out []Port
	var cur Port
	for _, item := range splitTop(attrRe.ReplaceAllString(list, " ")) {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if i := strings.IndexByte(item, '='); i >= 0 {
			item = strings.TrimSpace(item[:i])
		}
		if m := dirDecl.FindStringSubmatch(item); m != nil {
			cur = Port{Dir: m[1]}
			rest := item[len(m[0]):]
			if r := rangeRe.FindStringSubmatchIndex(rest); r != nil {
				cur.Range = strings.Join(strings.Fields(rest[r[0]:r[1]]), "")
				cur.Width = rangeWidth(rest[r[2]:r[3]], rest[r[4]:r[5]])
			}
		}
		m := identRe.FindStringSubmatch(item)
		if m == nil || typeWords[m[1]] {
			continue
		}
		p := cur
		p.Name = m[1]
		out = append(out, p)
	}
	return out
}

func rangeWidth(hi, lo string) int {
	h, err1 := strconv.Atoi(strings.TrimSpace(hi))
	l, err2 := strconv.Atoi(strings.TrimSpace(lo))
	if err1 != nil || err2 != nil {
		return 0
	}
	if h < l {
		h, l = l, h
	}
	return h - l + 1
}

func splitParams(s string) []Param {
	var out []Param
	for _, item := range splitTop(s) {
		item = strings.TrimSpace(item)
		item = strings.TrimSpace(strings.TrimPrefix(item, "parameter"))
		eq := strings.IndexByte(item, '=')
		if eq < 0 {
			continue
		}
		lhs := strings.TrimSpace(item[:eq])
		m := identRe.FindStringSubmatch(lhs)
		if m == nil {
			continue
		}
		out = append(out, Param{Name: m[1], Value: strings.Join(strings.Fields(item[eq+1:]), " ")})
	}
	return out
}
