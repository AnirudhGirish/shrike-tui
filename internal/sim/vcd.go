package sim

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// Var is a declared VCD variable.
type Var struct {
	Code  string // identifier code
	Kind  string // wire, reg, integer, ...
	Width int
	Name  string // reference incl. bit range, e.g. "data [7:0]"
	Scope string // dotted scope path, e.g. "tb_main.dut"
}

// FullName returns scope.name.
func (v Var) FullName() string {
	if v.Scope == "" {
		return v.Name
	}
	return v.Scope + "." + v.Name
}

// Change is a value change at a time.
type Change struct {
	Time  uint64
	Value string // "0","1","x","z" for scalars; binary digits for vectors; "r<real>" for reals
}

// Signal is a variable with its value history.
type Signal struct {
	Var
	Changes []Change
	End     uint64 // last time in the dump (0 = unknown)
}

// ValueAt returns the value at time t (the last change at or before t), or "x".
func (s *Signal) ValueAt(t uint64) string {
	i := sort.Search(len(s.Changes), func(i int) bool { return s.Changes[i].Time > t })
	if i == 0 {
		return "x"
	}
	return s.Changes[i-1].Value
}

// VCD is a parsed value change dump.
type VCD struct {
	Timescale string
	Signals   []*Signal // declaration order
	EndTime   uint64
	byCode    map[string][]*Signal
}

// Find returns the first signal whose full name or name matches.
func (v *VCD) Find(name string) *Signal {
	for _, s := range v.Signals {
		if s.FullName() == name || s.Name == name || baseName(s.Name) == name {
			return s
		}
	}
	return nil
}

func baseName(n string) string {
	if i := strings.IndexByte(n, ' '); i > 0 {
		return n[:i]
	}
	return n
}

// ParseVCD parses a VCD stream (IEEE 1364 four-state subset plus reals).
func ParseVCD(r io.Reader) (*VCD, error) {
	v := &VCD{byCode: map[string][]*Signal{}}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	sc.Split(bufio.ScanWords)
	var scope []string
	var now uint64
	inDefs := true
	next := func() (string, bool) {
		if !sc.Scan() {
			return "", false
		}
		return sc.Text(), true
	}
	readUntilEnd := func() ([]string, error) {
		var toks []string
		for {
			t, ok := next()
			if !ok {
				return toks, fmt.Errorf("unexpected EOF before $end")
			}
			if t == "$end" {
				return toks, nil
			}
			toks = append(toks, t)
		}
	}
	record := func(code, val string) {
		for _, s := range v.byCode[code] {
			if n := len(s.Changes); n > 0 && s.Changes[n-1].Time == now {
				s.Changes[n-1].Value = val
				continue
			}
			if n := len(s.Changes); n > 0 && s.Changes[n-1].Value == val {
				continue
			}
			s.Changes = append(s.Changes, Change{Time: now, Value: val})
		}
	}
	for {
		tok, ok := next()
		if !ok {
			break
		}
		switch {
		case tok == "$timescale":
			toks, err := readUntilEnd()
			if err != nil {
				return nil, err
			}
			v.Timescale = strings.Join(toks, "")
		case tok == "$scope":
			toks, err := readUntilEnd()
			if err != nil {
				return nil, err
			}
			if len(toks) >= 2 {
				scope = append(scope, toks[1])
			}
		case tok == "$upscope":
			if _, err := readUntilEnd(); err != nil {
				return nil, err
			}
			if len(scope) > 0 {
				scope = scope[:len(scope)-1]
			}
		case tok == "$var":
			toks, err := readUntilEnd()
			if err != nil {
				return nil, err
			}
			if len(toks) < 4 {
				return nil, fmt.Errorf("malformed $var: %v", toks)
			}
			w, err := strconv.Atoi(toks[1])
			if err != nil {
				return nil, fmt.Errorf("bad $var width %q", toks[1])
			}
			s := &Signal{Var: Var{Kind: toks[0], Width: w, Code: toks[2], Name: strings.Join(toks[3:], " "), Scope: strings.Join(scope, ".")}}
			v.Signals = append(v.Signals, s)
			v.byCode[s.Code] = append(v.byCode[s.Code], s)
		case tok == "$enddefinitions":
			if _, err := readUntilEnd(); err != nil {
				return nil, err
			}
			inDefs = false
		case tok == "$dumpvars" || tok == "$dumpall" || tok == "$dumpon" || tok == "$dumpoff" || tok == "$end":
			// value changes inside these blocks are parsed by the default cases
		case strings.HasPrefix(tok, "$"):
			// $comment, $date, $version and unknown sections
			if _, err := readUntilEnd(); err != nil {
				return nil, err
			}
		case inDefs:
			return nil, fmt.Errorf("unexpected token %q in header", tok)
		case tok[0] == '#':
			t, err := strconv.ParseUint(tok[1:], 10, 64)
			if err != nil {
				return nil, fmt.Errorf("bad timestamp %q", tok)
			}
			now = t
			if t > v.EndTime {
				v.EndTime = t
			}
		case tok[0] == 'b' || tok[0] == 'B':
			code, ok := next()
			if !ok {
				return nil, fmt.Errorf("vector value without identifier")
			}
			record(code, strings.ToLower(tok[1:]))
		case tok[0] == 'r' || tok[0] == 'R':
			code, ok := next()
			if !ok {
				return nil, fmt.Errorf("real value without identifier")
			}
			record(code, "r"+tok[1:])
		case strings.ContainsRune("01xXzZ", rune(tok[0])):
			record(tok[1:], strings.ToLower(tok[:1]))
		default:
			return nil, fmt.Errorf("unexpected token %q", tok)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if inDefs && len(v.Signals) == 0 {
		return nil, fmt.Errorf("not a VCD file (no $enddefinitions)")
	}
	for _, sg := range v.Signals {
		sg.End = v.EndTime
	}
	return v, nil
}

// FormatValue renders a value for display: scalars as-is, vectors as hex
// (0x05), reals without the r prefix; any x/z bit makes the vector "x"/"z".
func FormatValue(val string, width int) string {
	if strings.HasPrefix(val, "r") {
		return val[1:]
	}
	if width <= 1 && len(val) == 1 {
		return val
	}
	if strings.ContainsAny(val, "xX") {
		return "x"
	}
	if strings.ContainsAny(val, "zZ") {
		return "z"
	}
	n, err := strconv.ParseUint(val, 2, 64)
	if err != nil {
		return val
	}
	digits := (width + 3) / 4
	if digits < 1 {
		digits = 1
	}
	return fmt.Sprintf("0x%0*x", digits, n)
}
