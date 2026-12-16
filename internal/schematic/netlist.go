package schematic

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Describe turns a yosys JSON netlist into a readable text "schematic":
// the module's ports, its registers with what they load on each clock edge,
// submodule instances, and what drives each output, with small
// combinational logic folded back into Verilog-like expressions.
//
// It is meant for terminals that cannot show images, where a rasterized
// netlistsvg picture loses all of its labels.
func Describe(jsonPath, module string) (string, error) {
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		return "", err
	}
	return DescribeJSON(data, module)
}

type ynet struct {
	Hide int   `json:"hide_name"`
	Bits []any `json:"bits"`
}

type yport struct {
	Direction string `json:"direction"`
	Bits      []any  `json:"bits"`
}

type ycell struct {
	Type   string            `json:"type"`
	Params map[string]any    `json:"parameters"`
	Dirs   map[string]string `json:"port_directions"`
	Conns  map[string][]any  `json:"connections"`
}

type ymodule struct {
	Ports    map[string]yport `json:"ports"`
	Cells    map[string]ycell `json:"cells"`
	Netnames map[string]ynet  `json:"netnames"`
}

// bit is a yosys signal bit: a net id (>= 2) or a constant ("0","1","x","z").
type bit struct {
	id    int
	konst byte
}

func toBits(v []any) []bit {
	out := make([]bit, len(v))
	for i, b := range v {
		switch x := b.(type) {
		case float64:
			out[i] = bit{id: int(x)}
		case string:
			if len(x) > 0 {
				out[i] = bit{konst: x[0]}
			}
		}
	}
	return out
}

type namedBit struct {
	name  string
	idx   int
	width int
}

type driver struct {
	cell string
	port string
	off  int
}

type describer struct {
	mod      ymodule
	names    map[int]namedBit
	drivers  map[int]driver
	uses     map[string]int // cell name → number of consumers of its output
	inline   map[string]bool
	tmpNames map[string]string
	exprs    map[string]string
	depth    int
}

const maxInline = 56 // longest expression folded into its consumer

// DescribeJSON is Describe on in-memory JSON.
func DescribeJSON(data []byte, module string) (string, error) {
	var doc struct {
		Modules map[string]ymodule `json:"modules"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return "", fmt.Errorf("netlist: %w", err)
	}
	m, ok := doc.Modules[module]
	if !ok {
		return "", fmt.Errorf("netlist: module %q not found", module)
	}
	d := &describer{mod: m, names: map[int]namedBit{}, drivers: map[int]driver{},
		uses: map[string]int{}, inline: map[string]bool{}, tmpNames: map[string]string{}, exprs: map[string]string{}}
	d.index()
	return d.render(module), nil
}

func (d *describer) index() {
	// Names: internal nets win over ports (a register keeps its Verilog
	// name, e.g. LED_status rather than the LED port it drives); among
	// equals the shorter name wins.
	add := func(name string, bits []bit, port bool) {
		for i, b := range bits {
			if b.id == 0 {
				continue
			}
			cur, ok := d.names[b.id]
			_, curIsPort := d.mod.Ports[cur.name]
			if !ok || (!port && curIsPort) || (port == curIsPort && len(name) < len(cur.name)) {
				d.names[b.id] = namedBit{name: name, idx: i, width: len(bits)}
			}
		}
	}
	for _, n := range sortedKeys(d.mod.Netnames) {
		if nn := d.mod.Netnames[n]; nn.Hide == 0 && !strings.HasPrefix(n, "$") {
			_, isPort := d.mod.Ports[n]
			add(n, toBits(nn.Bits), isPort)
		}
	}
	for _, n := range sortedKeys(d.mod.Ports) {
		add(n, toBits(d.mod.Ports[n].Bits), true)
	}
	for _, cn := range sortedKeys(d.mod.Cells) {
		c := d.mod.Cells[cn]
		for p, v := range c.Conns {
			if d.dir(c, p) != "output" {
				continue
			}
			for i, b := range toBits(v) {
				if b.id != 0 {
					d.drivers[b.id] = driver{cell: cn, port: p, off: i}
				}
			}
		}
	}
	// Count consumers per driving cell (each input port or module output
	// that reads any of its bits counts once).
	count := func(bits []bit) {
		seen := map[string]bool{}
		for _, b := range bits {
			if dr, ok := d.drivers[b.id]; ok && b.id != 0 && !seen[dr.cell] {
				seen[dr.cell] = true
				d.uses[dr.cell]++
			}
		}
	}
	for _, cn := range sortedKeys(d.mod.Cells) {
		c := d.mod.Cells[cn]
		for _, p := range sortedKeys(c.Conns) {
			if d.dir(c, p) == "input" {
				count(toBits(c.Conns[p]))
			}
		}
	}
	for _, pn := range sortedKeys(d.mod.Ports) {
		if p := d.mod.Ports[pn]; p.Direction == "output" {
			count(toBits(p.Bits))
		}
	}
	n := 0
	for _, cn := range sortedKeys(d.mod.Cells) {
		c := d.mod.Cells[cn]
		if isReg(c.Type) || isInstance(c.Type) {
			continue
		}
		if !d.outputNamed(c) && d.uses[cn] == 1 {
			d.inline[cn] = true
		} else if !d.outputNamed(c) {
			n++
			d.tmpNames[cn] = fmt.Sprintf("t%d", n)
		}
	}
}

// outputNamed reports whether every output bit of c carries a user name.
func (d *describer) outputNamed(c ycell) bool {
	for p, v := range c.Conns {
		if d.dir(c, p) != "output" {
			continue
		}
		for _, b := range toBits(v) {
			if _, ok := d.names[b.id]; !ok {
				return false
			}
		}
	}
	return true
}

func (d *describer) dir(c ycell, port string) string {
	if dr, ok := c.Dirs[port]; ok {
		return dr
	}
	switch port {
	case "Y", "Q":
		return "output"
	}
	return "input"
}

// sig renders a signal (LSB-first bits) as a Verilog-like expression.
func (d *describer) sig(bits []bit) string {
	if len(bits) == 0 {
		return "–"
	}
	// Whole output of one inlinable/temp cell?
	if dr, ok := d.drivers[bits[0].id]; ok && bits[0].id != 0 {
		if out := toBits(d.mod.Cells[dr.cell].Conns[dr.port]); sameBits(out, bits) {
			if _, named := d.names[bits[0].id]; !named {
				if isInstance(d.mod.Cells[dr.cell].Type) {
					return dr.cell + "." + dr.port
				}
				return d.cellRef(dr.cell, true)
			}
		}
	}
	var parts []string // MSB-first chunks
	for i := 0; i < len(bits); {
		j := i + 1
		switch b := bits[i]; {
		case b.id == 0:
			for j < len(bits) && bits[j].id == 0 {
				j++
			}
			parts = append(parts, literal(bits[i:j]))
		case d.hasName(b.id):
			nb := d.names[b.id]
			for j < len(bits) && d.hasName(bits[j].id) && d.names[bits[j].id].name == nb.name && d.names[bits[j].id].idx == nb.idx+(j-i) {
				j++
			}
			parts = append(parts, slice(nb, j-i))
		default:
			dr, ok := d.drivers[b.id]
			if !ok {
				parts = append(parts, "?")
				break
			}
			for j < len(bits) && !d.hasName(bits[j].id) && bits[j].id != 0 {
				dj, ok := d.drivers[bits[j].id]
				if !ok || dj.cell != dr.cell || dj.port != dr.port || dj.off != dr.off+(j-i) {
					break
				}
				j++
			}
			ref := d.cellRef(dr.cell, false)
			if isInstance(d.mod.Cells[dr.cell].Type) {
				ref = dr.cell + "." + dr.port
			}
			w := len(d.mod.Cells[dr.cell].Conns[dr.port])
			parts = append(parts, slice(namedBit{name: ref, idx: dr.off, width: w}, j-i))
		}
		i = j
	}
	if len(parts) == 1 {
		return parts[0]
	}
	for l, r := 0, len(parts)-1; l < r; l, r = l+1, r-1 {
		parts[l], parts[r] = parts[r], parts[l]
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

func (d *describer) hasName(id int) bool {
	_, ok := d.names[id]
	return ok && id != 0
}

// cellRef is what a consumer writes for a cell's output: the folded
// expression for an inlined cell, otherwise its temp name.
func (d *describer) cellRef(cn string, whole bool) string {
	if d.inline[cn] && whole {
		e := d.expr(cn)
		if len(e) <= maxInline {
			if strings.ContainsAny(e, " ") {
				return "(" + e + ")"
			}
			return e
		}
		// Too long to fold: promote to a temp.
		delete(d.inline, cn)
		d.tmpNames[cn] = fmt.Sprintf("t%d", len(d.tmpNames)+1)
	}
	if t, ok := d.tmpNames[cn]; ok {
		return t
	}
	if isInstance(d.mod.Cells[cn].Type) {
		return cn
	}
	d.tmpNames[cn] = fmt.Sprintf("t%d", len(d.tmpNames)+1)
	return d.tmpNames[cn]
}

var binOps = map[string]string{
	"$and": "&", "$or": "|", "$xor": "^", "$xnor": "~^", "$add": "+", "$sub": "-",
	"$mul": "*", "$div": "/", "$mod": "%", "$eq": "==", "$ne": "!=", "$eqx": "===",
	"$nex": "!==", "$lt": "<", "$le": "<=", "$gt": ">", "$ge": ">=", "$shl": "<<",
	"$shr": ">>", "$sshl": "<<<", "$sshr": ">>>", "$logic_and": "&&", "$logic_or": "||",
	"$_AND_": "&", "$_OR_": "|", "$_XOR_": "^", "$_XNOR_": "~^",
}

var unOps = map[string]string{
	"$not": "~", "$neg": "-", "$logic_not": "!", "$reduce_and": "&", "$reduce_or": "|",
	"$reduce_xor": "^", "$reduce_bool": "|", "$pos": "+", "$_NOT_": "~",
}

var negGates = map[string]string{
	"$_NAND_": "&", "$_NOR_": "|",
}

// expr renders a combinational cell's function.
func (d *describer) expr(cn string) string {
	if e, ok := d.exprs[cn]; ok {
		return e
	}
	d.depth++
	defer func() { d.depth-- }()
	if d.depth > 40 {
		return d.cellRef(cn, false)
	}
	c := d.mod.Cells[cn]
	in := func(p string) string { return d.sig(toBits(c.Conns[p])) }
	var e string
	switch {
	case binOps[c.Type] != "":
		e = in("A") + " " + binOps[c.Type] + " " + in("B")
	case unOps[c.Type] != "":
		e = unOps[c.Type] + in("A")
	case negGates[c.Type] != "":
		e = "~(" + in("A") + " " + negGates[c.Type] + " " + in("B") + ")"
	case c.Type == "$_ANDNOT_":
		e = in("A") + " & ~" + in("B")
	case c.Type == "$_ORNOT_":
		e = in("A") + " | ~" + in("B")
	case c.Type == "$mux" || c.Type == "$_MUX_":
		e = in("S") + " ? " + in("B") + " : " + in("A")
	default:
		var args []string
		for _, p := range sortedKeys(c.Conns) {
			if d.dir(c, p) == "input" {
				args = append(args, p+"="+in(p))
			}
		}
		e = strings.TrimPrefix(c.Type, "$") + "(" + strings.Join(args, ", ") + ")"
	}
	d.exprs[cn] = e
	return e
}

func isReg(t string) bool {
	l := strings.ToLower(t)
	return strings.Contains(l, "dff") || strings.Contains(l, "dlatch") || strings.HasPrefix(l, "$_sr")
}

func isInstance(t string) bool { return !strings.HasPrefix(t, "$") }

func (d *describer) render(module string) string {
	var b strings.Builder
	var ins, outs []string
	for _, pn := range sortedKeys(d.mod.Ports) {
		p := d.mod.Ports[pn]
		label := pn
		if w := len(p.Bits); w > 1 {
			label += fmt.Sprintf("[%d:0]", w-1)
		}
		if p.Direction == "input" {
			ins = append(ins, label)
		} else {
			outs = append(outs, label)
		}
	}
	fmt.Fprintf(&b, "module %s\n", module)
	fmt.Fprintf(&b, "  in    %s\n", orNone(strings.Join(ins, ", ")))
	fmt.Fprintf(&b, "  out   %s\n", orNone(strings.Join(outs, ", ")))
	b.WriteString("  parts " + d.summary() + "\n")

	type row struct{ lhs, rhs, note string }
	var regs, insts, wires, outRows []row

	for _, cn := range sortedKeys(d.mod.Cells) {
		c := d.mod.Cells[cn]
		switch {
		case isReg(c.Type):
			regs = append(regs, d.regRow(c))
		case isInstance(c.Type):
			var ia, oa []string
			for _, p := range sortedKeys(c.Conns) {
				s := p + "=" + d.sig(toBits(c.Conns[p]))
				if d.dir(c, p) == "output" {
					oa = append(oa, s)
				} else {
					ia = append(ia, s)
				}
			}
			insts = append(insts, row{cn, c.Type, strings.Join(ia, " ") + "  →  " + strings.Join(oa, " ")})
		}
	}
	// Render outputs first so inlining decisions (which may promote long
	// expressions to temps) are settled before the wire list is printed.
	for _, pn := range sortedKeys(d.mod.Ports) {
		if p := d.mod.Ports[pn]; p.Direction == "output" {
			outRows = append(outRows, row{pn, unparen(d.driveOf(toBits(p.Bits), pn)), ""})
		}
	}
	// Named nets driven by logic, plus temps.
	for _, cn := range sortedKeys(d.mod.Cells) {
		c := d.mod.Cells[cn]
		if isReg(c.Type) || isInstance(c.Type) || d.inline[cn] {
			continue
		}
		var outBits []bit
		for p, v := range c.Conns {
			if d.dir(c, p) == "output" {
				outBits = toBits(v)
			}
		}
		lhs := d.tmpNames[cn]
		if lhs == "" {
			lhs = d.sig(outBits)
			if _, isPort := d.mod.Ports[strings.SplitN(lhs, "[", 2)[0]]; isPort {
				continue // shown under outputs
			}
		}
		wires = append(wires, row{lhs, d.expr(cn), ""})
	}
	sort.SliceStable(wires, func(i, j int) bool { return natLess(wires[i].lhs, wires[j].lhs) })

	section := func(title string, rows []row, arrow string) {
		if len(rows) == 0 {
			return
		}
		b.WriteString("\n" + title + "\n")
		w := 0
		for _, r := range rows {
			w = max(w, len([]rune(r.lhs)))
		}
		for _, r := range rows {
			line := fmt.Sprintf("  %-*s %s %s", w, r.lhs, arrow, r.rhs)
			if r.note != "" {
				line += "   " + r.note
			}
			b.WriteString(strings.TrimRight(line, " ") + "\n")
		}
	}
	section("registers (load on each clock edge)", regs, "<=")
	section("submodules", insts, ":")
	section("logic", wires, "=")
	section("outputs", outRows, "=")
	return strings.TrimRight(b.String(), "\n")
}

// driveOf renders what drives an output port (its own name if it is driven
// by a register or instance of the same name, the expression otherwise).
func (d *describer) driveOf(bits []bit, port string) string {
	if dr, ok := d.drivers[bits[0].id]; ok && bits[0].id != 0 {
		c := d.mod.Cells[dr.cell]
		if !isReg(c.Type) && !isInstance(c.Type) && sameBits(toBits(c.Conns[dr.port]), bits) {
			return d.expr(dr.cell)
		}
	}
	// Show the source under another name (e.g. LED = LED_status).
	saved := map[int]namedBit{}
	for _, b := range bits {
		if nb, ok := d.names[b.id]; ok && nb.name == port {
			saved[b.id] = nb
			if alt, ok := d.altName(b.id, port); ok {
				d.names[b.id] = alt
			} else {
				delete(d.names, b.id)
			}
		}
	}
	s := d.sig(bits)
	for id, nb := range saved {
		d.names[id] = nb
	}
	if s == "?" || strings.Contains(s, "?") && !strings.Contains(s, " ? ") {
		return port
	}
	return s
}

func (d *describer) altName(id int, not string) (namedBit, bool) {
	best, ok := namedBit{}, false
	for _, n := range sortedKeys(d.mod.Netnames) {
		nn := d.mod.Netnames[n]
		if n == not || nn.Hide != 0 || strings.HasPrefix(n, "$") {
			continue
		}
		for i, b := range toBits(nn.Bits) {
			if b.id == id && (!ok || len(n) < len(best.name)) {
				best, ok = namedBit{name: n, idx: i, width: len(nn.Bits)}, true
			}
		}
	}
	return best, ok
}

func (d *describer) regRow(c ycell) struct{ lhs, rhs, note string } {
	q := toBits(c.Conns["Q"])
	lhs := d.sig(q)
	rhs := unparen(d.sig(toBits(c.Conns["D"])))
	var notes []string
	for _, cp := range []string{"CLK", "C"} {
		if clk, ok := c.Conns[cp]; ok {
			edge := "rising"
			if p := paramBit(c, "CLK_POLARITY", c.Type, 0); !p {
				edge = "falling"
			}
			notes = append(notes, "on "+d.sig(toBits(clk))+" "+edge)
		}
	}
	for _, ep := range []string{"EN", "E"} {
		if en, ok := c.Conns[ep]; ok {
			notes = append(notes, "only when "+unparen(d.sig(toBits(en))))
		}
	}
	for _, r := range []string{"SRST", "ARST", "R", "CLR"} {
		if rs, ok := c.Conns[r]; ok {
			val := "0"
			if v, ok := c.Params["SRST_VALUE"]; ok {
				val = paramLiteral(v, len(q))
			} else if v, ok := c.Params["ARST_VALUE"]; ok {
				val = paramLiteral(v, len(q))
			} else if strings.HasPrefix(c.Type, "$_SDFF") && len(c.Type) > 9 {
				val = string(c.Type[len(c.Type)-2]) // $_SDFF_PP0_ → 0
			}
			notes = append(notes, "reset to "+val+" when "+unparen(d.sig(toBits(rs))))
		}
	}
	note := ""
	if len(notes) > 0 {
		note = "(" + strings.Join(notes, ", ") + ")"
	}
	return struct{ lhs, rhs, note string }{lhs, rhs, note}
}

// paramBit reads a 1-bit polarity parameter; gate-level cells encode it in
// the type name ($_DFF_P_ / $_DFF_N_, char index after "$_DFF_").
func paramBit(c ycell, name, typ string, _ int) bool {
	if v, ok := c.Params[name]; ok {
		s := fmt.Sprint(v)
		return strings.HasSuffix(s, "1")
	}
	if i := strings.Index(typ, "FF_"); i >= 0 && i+3 < len(typ) {
		return typ[i+3] != 'N'
	}
	return true
}

func paramLiteral(v any, width int) string {
	s := fmt.Sprint(v)
	var bs []bit
	for i := len(s) - 1; i >= 0; i-- {
		bs = append(bs, bit{konst: s[i]})
	}
	if width > 0 && len(bs) > width {
		bs = bs[:width]
	}
	return literal(bs)
}

// literal renders constant bits (LSB first) as a sized Verilog literal.
func literal(bits []bit) string {
	n := len(bits)
	allKnown := true
	for _, b := range bits {
		if b.konst != '0' && b.konst != '1' {
			allKnown = false
		}
	}
	if !allKnown {
		var s strings.Builder
		for i := n - 1; i >= 0; i-- {
			s.WriteByte(bits[i].konst)
		}
		return fmt.Sprintf("%d'b%s", n, s.String())
	}
	if n == 1 {
		return "1'b" + string(bits[0].konst)
	}
	v := new(big.Int)
	for i := n - 1; i >= 0; i-- {
		v.Lsh(v, 1)
		if bits[i].konst == '1' {
			v.SetBit(v, 0, 1)
		}
	}
	return fmt.Sprintf("%d'd%s", n, groupDigits(v.String()))
}

// groupDigits writes 49999999 as 49_999_999, as Verilog allows.
func groupDigits(s string) string {
	if len(s) <= 4 {
		return s
	}
	var out []byte
	for i := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '_')
		}
		out = append(out, s[i])
	}
	return string(out)
}

func slice(nb namedBit, n int) string {
	switch {
	case n == nb.width && nb.idx == 0:
		return nb.name
	case n == 1:
		return fmt.Sprintf("%s[%d]", nb.name, nb.idx)
	default:
		return fmt.Sprintf("%s[%d:%d]", nb.name, nb.idx+n-1, nb.idx)
	}
}

func sameBits(a, b []bit) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// summary counts cells by friendly kind, e.g. "2 registers, 1 adder, 2 muxes".
func (d *describer) summary() string {
	kinds := map[string]int{}
	for _, c := range d.mod.Cells {
		kinds[kindOf(c.Type)]++
	}
	if len(kinds) == 0 {
		return "none"
	}
	ks := sortedKeys(kinds)
	sort.SliceStable(ks, func(i, j int) bool { return kinds[ks[i]] > kinds[ks[j]] })
	var parts []string
	for _, k := range ks {
		parts = append(parts, fmt.Sprintf("%d %s", kinds[k], k))
	}
	return strings.Join(parts, ", ")
}

func kindOf(t string) string {
	switch {
	case isReg(t):
		return "flip-flop"
	case isInstance(t):
		return t
	}
	n := strings.ToLower(strings.Trim(t, "$_"))
	switch n {
	case "add", "sub":
		return "adder"
	case "eq", "ne", "lt", "le", "gt", "ge", "eqx", "nex":
		return "comparator"
	case "mux", "pmux":
		return "mux"
	}
	return n
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func sortedKeys[V any](m map[string]V) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool { return natLess(ks[i], ks[j]) })
	return ks
}

// natLess orders t2 before t10.
func natLess(a, b string) bool {
	ta, na := splitNum(a)
	tb, nb := splitNum(b)
	if ta == tb && na >= 0 && nb >= 0 {
		return na < nb
	}
	return a < b
}

func splitNum(s string) (string, int) {
	i := len(s)
	for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
		i--
	}
	if i == len(s) {
		return s, -1
	}
	n, _ := strconv.Atoi(s[i:])
	return s[:i], n
}

// unparen drops one pair of parentheses around a whole expression.
func unparen(s string) string {
	if len(s) < 2 || s[0] != '(' || s[len(s)-1] != ')' {
		return s
	}
	depth := 0
	for i, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 && i != len(s)-1 {
				return s
			}
		}
	}
	return s[1 : len(s)-1]
}
