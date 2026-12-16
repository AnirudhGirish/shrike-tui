package project

import (
	"regexp"
	"strings"
)

// Module is a Verilog module declaration.
type Module struct {
	Name  string
	File  string
	Line  int
	IsTop bool // carries a (* top *) attribute
	// Details is filled by Project.Modules: ports, parameters, instances.
	Details *Details
}

var (
	lineComment  = regexp.MustCompile(`//[^\n]*`)
	blockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	stringLit    = regexp.MustCompile(`"(?:[^"\\\n]|\\.)*"`)
	moduleDecl   = regexp.MustCompile(`(?m)((?:\(\*[^*]*\*\)\s*)*)\b(?:module|macromodule)\s+(?:automatic\s+|static\s+)?([A-Za-z_][A-Za-z0-9_$]*|\\\S+)`)
	topAttr      = regexp.MustCompile(`\(\*[^*]*\btop\b[^*]*\*\)`)
)

// blank replaces every non-newline byte of a match with a space so that byte
// offsets (and therefore line numbers) are preserved.
func blank(s string, re *regexp.Regexp) string {
	return re.ReplaceAllStringFunc(s, func(m string) string {
		b := []byte(m)
		for i := range b {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
		return string(b)
	})
}

// ParseModules extracts module declarations from Verilog source. It is a
// lightweight lexer-level parser: comments and string literals are blanked
// before matching, so commented-out modules are ignored. Attributes are
// kept so (* top *) can be detected.
func ParseModules(src string) []Module {
	clean := blank(src, stringLit)
	clean = blank(clean, blockComment)
	clean = blank(clean, lineComment)
	var mods []Module
	for _, m := range moduleDecl.FindAllStringSubmatchIndex(clean, -1) {
		attrs := ""
		if m[2] >= 0 {
			attrs = clean[m[2]:m[3]]
		}
		name := clean[m[4]:m[5]]
		mods = append(mods, Module{
			Name:  name,
			Line:  strings.Count(clean[:m[4]], "\n") + 1,
			IsTop: topAttr.MatchString(attrs),
		})
	}
	return mods
}

// ModuleNames returns just the names.
func ModuleNames(ms []Module) []string {
	var s []string
	for _, m := range ms {
		s = append(s, m.Name)
	}
	return s
}
