package schematic

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Diagram draws a yosys JSON netlist as a box-and-wire schematic made of
// box-drawing characters, for terminals that cannot show images:
//
//	clk ──────────────────────────────┐
//	          ┌─────┐       ┌───────┐ │ ┌─────────┐
//	          │ ADD ├───────┤1  MUX ├─┼─┤D counter│
//	          └─────┘       └───────┘ └─┤>  DFF   │
//
// Layout is a small layered (Sugiyama-style) placement: inputs on the
// left, outputs on the right, logic in columns by depth. Wires are routed
// orthogonally in the channels between columns, one vertical track per net.
// A plain crossing (┼) is never a connection; connections are corners and
// T-junctions. Feedback (a register's output used earlier in the flow) is
// not drawn as a wire: the pin is labelled "← name" instead, and the
// register box carries that name.
func Diagram(jsonPath, module string) (string, error) {
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		return "", err
	}
	return DiagramJSON(data, module)
}

// MaxDiagramCells is the largest netlist drawn; bigger ones (typically a
// synthesized, bit-blasted view) are better read in the text view.
const MaxDiagramCells = 120

type dpin struct {
	label string
	rel   int // row offset inside the node
}

type dnode struct {
	kind   string // "in", "out", "cell", "dummy"
	title  []string
	ins    []dpin
	outs   []dpin
	layer  int
	order  float64
	y, h   int
	w      int
	reg    bool
	isPort string // port name for in/out
}

type dedge struct {
	from, fromPin int
	to, toPin     int
	net           int
}

type srcRef struct{ node, pin, off int }

// DiagramJSON is Diagram on in-memory JSON.
func DiagramJSON(data []byte, module string) (string, error) {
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
	if len(m.Cells) > MaxDiagramCells {
		return "", fmt.Errorf("%d parts is too many to draw legibly here: use the text view (t) or open the SVG (o)", len(m.Cells))
	}
	d := &describer{mod: m, names: map[int]namedBit{}, drivers: map[int]driver{},
		uses: map[string]int{}, inline: map[string]bool{}, tmpNames: map[string]string{}, exprs: map[string]string{}}
	d.index()
	g := &dgraph{d: d}
	g.build()
	g.layer()
	g.addDummies()
	g.orderLayers()
	g.place()
	return g.draw(), nil
}

type dgraph struct {
	d      *describer
	nodes  []*dnode
	edges  []dedge
	src    map[int]srcRef // bit id → source pin
	netKey map[[2]int]int // (node, outPin) → net id
	layers [][]int
	xs, ws []int // per-layer x and width
	gapX   []int // per-gap left x
	gapW   []int
}

func (g *dgraph) add(n *dnode) int {
	g.nodes = append(g.nodes, n)
	return len(g.nodes) - 1
}

func (g *dgraph) net(node, pin int) int {
	k := [2]int{node, pin}
	if id, ok := g.netKey[k]; ok {
		return id
	}
	id := len(g.netKey)
	g.netKey[k] = id
	return id
}

func cellTitle(cn string, c ycell, width int) []string {
	t := c.Type
	switch {
	case isInstance(t):
		return []string{cn, t}
	case isReg(t):
		return nil // filled in with the register name by the caller
	}
	names := map[string]string{
		"$and": "AND", "$or": "OR", "$xor": "XOR", "$xnor": "XNOR", "$not": "NOT",
		"$add": "ADD +", "$sub": "SUB -", "$mul": "MUL *", "$div": "DIV /", "$mod": "MOD %",
		"$eq": "EQ ==", "$ne": "NE !=", "$lt": "LT <", "$le": "LE <=", "$gt": "GT >", "$ge": "GE >=",
		"$shl": "SHL <<", "$shr": "SHR >>", "$sshl": "SHL <<<", "$sshr": "SHR >>>",
		"$logic_and": "AND &&", "$logic_or": "OR ||", "$logic_not": "NOT !", "$neg": "NEG -",
		"$reduce_and": "AND all", "$reduce_or": "OR any", "$reduce_bool": "OR any", "$reduce_xor": "XOR all",
		"$mux": "MUX", "$pmux": "PMUX", "$_MUX_": "MUX",
		"$_AND_": "AND", "$_OR_": "OR", "$_XOR_": "XOR", "$_XNOR_": "XNOR", "$_NOT_": "NOT",
		"$_NAND_": "NAND", "$_NOR_": "NOR", "$_ANDNOT_": "A&~B", "$_ORNOT_": "A|~B",
	}
	name, ok := names[t]
	if !ok {
		name = strings.ToUpper(strings.Trim(t, "$_"))
	}
	if width > 1 {
		return []string{name, fmt.Sprintf("%d bits", width)}
	}
	return []string{name}
}

// inPortOrder returns a cell's input ports in drawing order with labels.
func inPortOrder(c ycell, dir func(ycell, string) string) [][2]string {
	var ports []string
	for _, p := range sortedKeys(c.Conns) {
		if dir(c, p) == "input" {
			ports = append(ports, p)
		}
	}
	rank := map[string]int{"A": 0, "B": 1, "S": 2, "D": 0, "EN": 1, "E": 1, "SRST": 2, "ARST": 2, "R": 2, "CLR": 2, "CLK": 3, "C": 3}
	sort.SliceStable(ports, func(i, j int) bool { return rank[ports[i]] < rank[ports[j]] })
	commutative := map[string]bool{"$and": true, "$or": true, "$xor": true, "$xnor": true, "$add": true, "$mul": true,
		"$eq": true, "$ne": true, "$logic_and": true, "$logic_or": true, "$_AND_": true, "$_OR_": true,
		"$_XOR_": true, "$_XNOR_": true, "$_NAND_": true, "$_NOR_": true}
	var out [][2]string
	for _, p := range ports {
		label := p
		switch {
		case isInstance(c.Type):
		case c.Type == "$mux" || c.Type == "$_MUX_":
			label = map[string]string{"A": "0", "B": "1", "S": "S"}[p]
		case isReg(c.Type):
			label = map[string]string{"D": "D", "CLK": ">", "C": ">", "EN": "EN", "E": "EN", "SRST": "RST", "R": "RST", "ARST": "RST", "CLR": "CLR"}[p]
		case commutative[c.Type] || len(ports) == 1:
			label = ""
		}
		out = append(out, [2]string{p, label})
	}
	return out
}

func (g *dgraph) build() {
	d := g.d
	g.src = map[int]srcRef{}
	g.netKey = map[[2]int]int{}
	type sink struct {
		node, pin int
		bits      []bit
	}
	var sinks []sink
	inPortNames := map[string]int{}

	for _, pn := range sortedKeys(d.mod.Ports) {
		p := d.mod.Ports[pn]
		label := pn
		if len(p.Bits) > 1 {
			label += fmt.Sprintf("[%d:0]", len(p.Bits)-1)
		}
		if p.Direction == "input" {
			id := g.add(&dnode{kind: "in", title: []string{label}, outs: []dpin{{}}, isPort: pn})
			inPortNames[pn] = id
			for i, b := range toBits(p.Bits) {
				if b.id != 0 {
					g.src[b.id] = srcRef{id, 0, i}
				}
			}
		}
	}
	for _, cn := range sortedKeys(d.mod.Cells) {
		c := d.mod.Cells[cn]
		n := &dnode{kind: "cell", reg: isReg(c.Type)}
		id := g.add(n)
		width := 0
		for _, pp := range inPortOrder(c, d.dir) {
			n.ins = append(n.ins, dpin{label: pp[1]})
			sinks = append(sinks, sink{id, len(n.ins) - 1, toBits(c.Conns[pp[0]])})
			width = max(width, len(c.Conns[pp[0]]))
		}
		for _, p := range sortedKeys(c.Conns) {
			if d.dir(c, p) != "output" {
				continue
			}
			label := ""
			if isInstance(c.Type) {
				label = p
			}
			n.outs = append(n.outs, dpin{label: label})
			for i, b := range toBits(c.Conns[p]) {
				if b.id != 0 {
					g.src[b.id] = srcRef{id, len(n.outs) - 1, i}
				}
			}
			width = max(width, len(c.Conns[p]))
		}
		n.title = cellTitle(cn, c, width)
		if n.reg {
			name := d.sig(toBits(c.Conns["Q"]))
			kind := "DFF"
			if strings.Contains(strings.ToLower(c.Type), "latch") {
				kind = "LATCH"
			}
			n.title = []string{name, kind}
			if width > 1 {
				n.title = append(n.title, fmt.Sprintf("%d bits", width))
			}
		}
	}
	for _, pn := range sortedKeys(d.mod.Ports) {
		p := d.mod.Ports[pn]
		if p.Direction != "output" {
			continue
		}
		id := g.add(&dnode{kind: "out", title: []string{pn}, ins: []dpin{{}}, isPort: pn})
		sinks = append(sinks, sink{id, 0, toBits(p.Bits)})
	}

	// Connect every sink pin to its source: one wire when a single source
	// drives it, otherwise a "← expression" label on the pin.
	for _, s := range sinks {
		n := g.nodes[s.node]
		var srcs []srcRef
		seen := map[[2]int]bool{}
		konst := false
		for _, b := range s.bits {
			if b.id == 0 {
				konst = true
				continue
			}
			r, ok := g.src[b.id]
			if !ok {
				continue
			}
			if k := [2]int{r.node, r.pin}; !seen[k] {
				seen[k] = true
				srcs = append(srcs, r)
			}
		}
		switch {
		case len(srcs) == 0:
			if n.kind == "out" {
				n.setLabel(s.pin, literal(s.bits), "const")
			} else {
				n.setLabel(s.pin, shortLiteral(s.bits), "const")
			}
		case len(srcs) == 1 && !konst:
			r := srcs[0]
			srcW := g.srcWidth(r)
			if len(s.bits) != srcW || g.src[s.bits[0].id].off != 0 {
				n.addSuffix(s.pin, sliceOf(s.bits, g.src))
			}
			g.edges = append(g.edges, dedge{from: r.node, fromPin: r.pin, to: s.node, toPin: s.pin, net: g.net(r.node, r.pin)})
		default:
			n.setLabel(s.pin, d.sig(s.bits), "expr")
		}
	}
}

func (g *dgraph) srcWidth(r srcRef) int {
	w := 0
	for _, s := range g.src {
		if s.node == r.node && s.pin == r.pin {
			w = max(w, s.off+1)
		}
	}
	return w
}

func sliceOf(bits []bit, src map[int]srcRef) string {
	lo := src[bits[0].id].off
	hi := src[bits[len(bits)-1].id].off
	if lo == hi {
		return fmt.Sprintf("[%d]", lo)
	}
	return fmt.Sprintf("[%d:%d]", hi, lo)
}

func (n *dnode) setLabel(pin int, text, kind string) {
	if n.kind == "out" {
		n.title[0] = n.title[0] + " = " + text
		n.ins = nil
		if kind == "const" {
			n.kind = "const" // listed under the drawing, not placed in it
		}
		return
	}
	l := n.ins[pin].label
	if l != "" {
		l += " "
	}
	n.ins[pin].label = l + "← " + text
}

func (n *dnode) addSuffix(pin int, s string) {
	if n.kind == "out" {
		return
	}
	n.ins[pin].label += s
}

// layer assigns columns: longest path from the inputs, ignoring wires that
// leave registers (they become feedback labels unless they still point
// forward), with output ports in the last column.
func (g *dgraph) layer() {
	preds := make([][]int, len(g.nodes))
	for _, e := range g.edges {
		if g.nodes[e.from].reg && g.nodes[e.to].kind != "out" {
			continue
		}
		preds[e.to] = append(preds[e.to], e.from)
	}
	state := make([]int, len(g.nodes)) // 0 new, 1 visiting, 2 done
	var visit func(int) int
	visit = func(i int) int {
		n := g.nodes[i]
		if state[i] == 2 {
			return n.layer
		}
		if state[i] == 1 {
			return -1 // combinational loop: ignore this edge
		}
		state[i] = 1
		l := 0
		if n.kind == "cell" {
			l = 1
		}
		for _, p := range preds[i] {
			if pl := visit(p); pl >= 0 {
				l = max(l, pl+1)
			}
		}
		n.layer, state[i] = l, 2
		return l
	}
	maxL := 0
	for i, n := range g.nodes {
		if n.kind != "out" {
			maxL = max(maxL, visit(i))
		}
	}
	for _, n := range g.nodes {
		if n.kind == "out" {
			n.layer = maxL + 1
		}
	}
	// Feedback: wires that do not point forward become pin labels.
	var keep []dedge
	for _, e := range g.edges {
		from, to := g.nodes[e.from], g.nodes[e.to]
		if to.layer > from.layer {
			keep = append(keep, e)
			continue
		}
		to.setLabel(e.toPin, g.srcName(e.from, e.fromPin), "feedback")
	}
	g.edges = keep
}

func (g *dgraph) srcName(node, pin int) string {
	n := g.nodes[node]
	if n.kind == "in" {
		return n.isPort
	}
	if n.reg {
		return n.title[0]
	}
	for id, s := range g.src {
		if s.node == node && s.pin == pin {
			if nb, ok := g.d.names[id]; ok {
				return nb.name
			}
		}
	}
	return strings.Fields(n.title[0])[0]
}

// addDummies splits wires that skip columns into chains of one-row
// pass-through nodes, so they get a row of their own in each column.
func (g *dgraph) addDummies() {
	maxL := 0
	for _, n := range g.nodes {
		maxL = max(maxL, n.layer)
	}
	type key struct{ net, layer int }
	chain := map[key]int{}
	var out []dedge
	for _, e := range g.edges {
		from, to := g.nodes[e.from], g.nodes[e.to]
		prev, prevPin := e.from, e.fromPin
		for l := from.layer + 1; l < to.layer; l++ {
			k := key{e.net, l}
			id, ok := chain[k]
			if !ok {
				id = g.add(&dnode{kind: "dummy", layer: l, ins: []dpin{{}}, outs: []dpin{{}}, h: 1})
				chain[k] = id
				out = append(out, dedge{from: prev, fromPin: prevPin, to: id, net: e.net})
			}
			prev, prevPin = id, 0
		}
		out = append(out, dedge{from: prev, fromPin: prevPin, to: e.to, toPin: e.toPin, net: e.net})
	}
	g.edges = out
	g.layers = make([][]int, maxL+1)
	for i, n := range g.nodes {
		if n.kind != "const" {
			g.layers[n.layer] = append(g.layers[n.layer], i)
		}
	}
}

// orderLayers reduces crossings with a few barycenter sweeps.
func (g *dgraph) orderLayers() {
	for _, l := range g.layers {
		for i, id := range l {
			g.nodes[id].order = float64(i)
		}
	}
	preds := make([][]int, len(g.nodes))
	succs := make([][]int, len(g.nodes))
	for _, e := range g.edges {
		preds[e.to] = append(preds[e.to], e.from)
		succs[e.from] = append(succs[e.from], e.to)
	}
	sweep := func(li int, nb [][]int) {
		l := g.layers[li]
		for _, id := range l {
			if ns := nb[id]; len(ns) > 0 {
				s := 0.0
				for _, p := range ns {
					s += g.nodes[p].order
				}
				g.nodes[id].order = s / float64(len(ns))
			}
		}
		sort.SliceStable(l, func(i, j int) bool { return g.nodes[l[i]].order < g.nodes[l[j]].order })
		for i, id := range l {
			g.nodes[id].order = float64(i)
		}
	}
	for it := 0; it < 4; it++ {
		for li := 1; li < len(g.layers); li++ {
			sweep(li, preds)
		}
		for li := len(g.layers) - 2; li >= 0; li-- {
			sweep(li, succs)
		}
	}
	for li := 1; li < len(g.layers); li++ {
		sweep(li, preds)
	}
}

func runeLen(s string) int { return len([]rune(s)) }

// size computes each node's box and pin rows.
func (n *dnode) size() {
	switch n.kind {
	case "dummy":
		n.w, n.h = 0, 1
		return
	case "in", "out":
		n.w, n.h = runeLen(n.title[0])+3, 1
		for i := range n.outs {
			n.outs[i].rel = 0
		}
		for i := range n.ins {
			n.ins[i].rel = 0
		}
		return
	}
	inner := max(len(n.ins), len(n.outs), len(n.title))
	n.h = inner + 2
	maxIn, maxOut, maxT := 0, 0, 0
	for i := range n.ins {
		n.ins[i].rel = 1 + i + (inner-len(n.ins))/2
		maxIn = max(maxIn, runeLen(n.ins[i].label))
	}
	for i := range n.outs {
		n.outs[i].rel = 1 + i + (inner-len(n.outs))/2
		maxOut = max(maxOut, runeLen(n.outs[i].label))
	}
	for _, t := range n.title {
		maxT = max(maxT, runeLen(t))
	}
	w := maxT + 2
	if maxIn > 0 {
		w += maxIn + 1
	}
	if maxOut > 0 {
		w += maxOut + 1
	}
	n.w = w + 2
}

// place sets rows (aligned with drivers where possible) and column x's.
func (g *dgraph) place() {
	for _, n := range g.nodes {
		n.size()
	}
	g.ws = make([]int, len(g.layers))
	for li, l := range g.layers {
		for _, id := range l {
			g.ws[li] = max(g.ws[li], g.nodes[id].w)
		}
	}
	for li, l := range g.layers {
		next := 0
		for _, id := range l {
			n := g.nodes[id]
			want := next
			var rows []int
			for _, e := range g.edges {
				if e.to == id {
					f := g.nodes[e.from]
					rows = append(rows, f.y+f.outs[e.fromPin].rel-n.inRel(e.toPin))
				}
			}
			if li > 0 && len(rows) > 0 {
				s := 0
				for _, r := range rows {
					s += r
				}
				want = max(next, s/len(rows))
			}
			n.y = want
			gapAfter := 1
			if n.kind == "dummy" || n.kind == "in" || n.kind == "out" {
				gapAfter = 0
			}
			next = n.y + n.h + gapAfter
		}
	}
	// Channels between columns: one track per net that changes row.
	g.gapW = make([]int, len(g.layers))
	tracks := g.tracks()
	x := 0
	g.xs = make([]int, len(g.layers))
	g.gapX = make([]int, len(g.layers))
	for li := range g.layers {
		g.xs[li] = x
		x += g.ws[li]
		g.gapX[li] = x
		g.gapW[li] = 2*len(tracks[li]) + 3
		x += g.gapW[li]
	}
}

func (n *dnode) inRel(pin int) int {
	if pin < len(n.ins) {
		return n.ins[pin].rel
	}
	return 0
}

type track struct {
	net    int
	srcRow int
	dst    []int
}

// tracks lists, per channel, the nets that need a vertical segment, in an
// order that keeps each net's horizontals from overlapping another's.
func (g *dgraph) tracks() [][]track {
	out := make([][]track, len(g.layers))
	byGap := map[int]map[int]*track{}
	for _, e := range g.edges {
		f, t := g.nodes[e.from], g.nodes[e.to]
		li := f.layer
		if byGap[li] == nil {
			byGap[li] = map[int]*track{}
		}
		tr, ok := byGap[li][e.net]
		if !ok {
			tr = &track{net: e.net, srcRow: f.y + f.outs[e.fromPin].rel}
			byGap[li][e.net] = tr
		}
		tr.dst = append(tr.dst, t.y+t.inRel(e.toPin))
	}
	for li, m := range byGap {
		var ts []track
		for _, tr := range m {
			if len(tr.dst) == 1 && tr.dst[0] == tr.srcRow {
				continue // straight across
			}
			ts = append(ts, *tr)
		}
		sort.Slice(ts, func(i, j int) bool {
			if ts[i].srcRow != ts[j].srcRow {
				return ts[i].srcRow < ts[j].srcRow
			}
			return ts[i].net < ts[j].net
		})
		// A net whose source row is another net's destination row must take
		// the earlier (left) track, or their horizontals would overlap.
		for pass := 0; pass < len(ts); pass++ {
			moved := false
			for i := range ts {
				for j := i + 1; j < len(ts); j++ {
					if contains(ts[i].dst, ts[j].srcRow) && ts[i].net != ts[j].net {
						ts[i], ts[j] = ts[j], ts[i]
						moved = true
					}
				}
			}
			if !moved {
				break
			}
		}
		out[li] = ts
	}
	return out
}

func contains(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// canvas cells hold either a character or wire directions.
const (
	dL = 1 << iota
	dR
	dU
	dD
)

type cell struct {
	ch    rune
	mask  int
	net   int
	cross bool
}

type canvas struct {
	c    [][]cell
	w, h int
}

func newCanvas(w, h int) *canvas {
	cv := &canvas{w: w, h: h, c: make([][]cell, h)}
	for i := range cv.c {
		cv.c[i] = make([]cell, w)
		for j := range cv.c[i] {
			cv.c[i][j].net = -1
		}
	}
	return cv
}

func (cv *canvas) text(x, y int, s string) {
	for _, r := range s {
		if x >= 0 && x < cv.w && y >= 0 && y < cv.h {
			cv.c[y][x].ch = r
		}
		x++
	}
}

func (cv *canvas) wire(x, y, mask, net int) {
	if x < 0 || x >= cv.w || y < 0 || y >= cv.h {
		return
	}
	c := &cv.c[y][x]
	if c.ch != 0 {
		return
	}
	if c.mask != 0 && c.net != net {
		c.cross = true
	}
	c.mask |= mask
	if c.net == -1 || !c.cross {
		c.net = net
	}
}

func (cv *canvas) hline(x0, x1, y, net int) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	for x := x0; x <= x1; x++ {
		m := 0
		if x > x0 {
			m |= dL
		}
		if x < x1 {
			m |= dR
		}
		cv.wire(x, y, m, net)
	}
}

func (cv *canvas) vline(x, y0, y1, net int) {
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	for y := y0; y <= y1; y++ {
		m := 0
		if y > y0 {
			m |= dU
		}
		if y < y1 {
			m |= dD
		}
		cv.wire(x, y, m, net)
	}
}

var wireChars = map[int]rune{
	dL: '─', dR: '─', dL | dR: '─', dU: '│', dD: '│', dU | dD: '│',
	dR | dD: '┌', dL | dD: '┐', dR | dU: '└', dL | dU: '┘',
	dL | dR | dD: '┬', dL | dR | dU: '┴', dU | dD | dR: '├', dU | dD | dL: '┤',
	dL | dR | dU | dD: '┼',
}

func (cv *canvas) String() string {
	var b strings.Builder
	for y := 0; y < cv.h; y++ {
		var line []rune
		for x := 0; x < cv.w; x++ {
			c := cv.c[y][x]
			switch {
			case c.ch != 0:
				line = append(line, c.ch)
			case c.cross:
				line = append(line, '┼')
			case c.mask != 0:
				line = append(line, wireChars[c.mask])
			default:
				line = append(line, ' ')
			}
		}
		b.WriteString(strings.TrimRight(string(line), " "))
		if y < cv.h-1 {
			b.WriteByte('\n')
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func (g *dgraph) draw() string {
	w, h := 0, 0
	for li := range g.layers {
		w = max(w, g.gapX[li]+g.gapW[li])
	}
	for _, n := range g.nodes {
		h = max(h, n.y+n.h)
	}
	cv := newCanvas(w+1, h)
	tracks := g.tracks()

	// Boxes and port names first (text wins over wires).
	for _, n := range g.nodes {
		x := g.xs[n.layer]
		lw := g.ws[n.layer]
		switch n.kind {
		case "in":
			name := n.title[0]
			cv.text(x+lw-runeLen(name)-2, n.y, name)
		case "out":
			if len(n.ins) > 0 {
				cv.text(x+2, n.y, n.title[0])
			} else {
				cv.text(x, n.y, n.title[0])
			}
		case "cell":
			g.drawBox(cv, n, x)
		}
	}
	// Wires inside columns: pin stubs and pass-throughs.
	for _, n := range g.nodes {
		x := g.xs[n.layer]
		lw := g.ws[n.layer]
		switch n.kind {
		case "in":
			if len(n.outs) > 0 && g.hasOut(n) {
				cv.hline(x+lw-1, x+lw, n.y, g.netOf(n, 0))
			}
		case "out":
			if len(n.ins) > 0 && g.hasInPin(n, 0) {
				cv.hline(x-1, x, n.y, g.inNet(n))
			}
		case "dummy":
			cv.hline(x-1, x+lw, n.y, g.inNet(n))
		case "cell":
			for pi, p := range n.outs {
				if g.hasOutPin(n, pi) {
					cv.hline(x+n.w-1, x+lw, n.y+p.rel, g.netOf(n, pi))
				}
			}
		}
	}
	// Channels.
	for li, ts := range tracks {
		gx, gw := g.gapX[li], g.gapW[li]
		for i, tr := range ts {
			tx := gx + 2 + 2*i
			cv.hline(gx-1, tx, tr.srcRow, tr.net)
			lo, hi := tr.srcRow, tr.srcRow
			for _, d := range tr.dst {
				lo, hi = min(lo, d), max(hi, d)
				cv.hline(tx, gx+gw, d, tr.net)
			}
			cv.vline(tx, lo, hi, tr.net)
		}
	}
	// Straight-across nets.
	for _, e := range g.edges {
		f, t := g.nodes[e.from], g.nodes[e.to]
		sr := f.y + f.outs[e.fromPin].rel
		if tr := t.y + t.inRel(e.toPin); tr == sr && !g.inTracks(tracks[f.layer], e.net) {
			cv.hline(g.gapX[f.layer]-1, g.gapX[f.layer]+g.gapW[f.layer], sr, e.net)
		}
	}
	out := cv.String()
	var consts []string
	for _, n := range g.nodes {
		if n.kind == "const" {
			consts = append(consts, n.title[0])
		}
	}
	if len(consts) > 0 {
		out += "\n\ntied off: " + strings.Join(consts, "   ")
	}
	var legend []string
	if strings.Contains(out, "← ") {
		legend = append(legend, "← x  input comes from x (a register or net named elsewhere; wire not drawn)")
	}
	if strings.Contains(out, "┼") {
		legend = append(legend, "┼  wires cross, not connected      ┬ ┴ ├ ┤  wires join")
	}
	if strings.Contains(out, "┤>") {
		legend = append(legend, ">  clock input: the register loads D on each rising edge")
	}
	if len(legend) > 0 {
		out += "\n\n" + strings.Join(legend, "\n")
	}
	return out
}

func (g *dgraph) inTracks(ts []track, net int) bool {
	for _, t := range ts {
		if t.net == net {
			return true
		}
	}
	return false
}

func (g *dgraph) drawBox(cv *canvas, n *dnode, x int) {
	y := n.y
	inner := n.w - 2
	cv.text(x, y, "┌"+strings.Repeat("─", inner)+"┐")
	cv.text(x, y+n.h-1, "└"+strings.Repeat("─", inner)+"┘")
	for r := 1; r < n.h-1; r++ {
		cv.text(x, y+r, "│"+strings.Repeat(" ", inner)+"│")
	}
	maxIn, maxOut := 0, 0
	for _, p := range n.ins {
		maxIn = max(maxIn, runeLen(p.label))
	}
	for _, p := range n.outs {
		maxOut = max(maxOut, runeLen(p.label))
	}
	for pi, p := range n.ins {
		if g.hasInPin(n, pi) {
			cv.text(x, y+p.rel, "┤")
		}
		cv.text(x+1, y+p.rel, p.label)
	}
	for pi, p := range n.outs {
		if g.hasOutPin(n, pi) {
			cv.text(x+n.w-1, y+p.rel, "├")
		}
		cv.text(x+n.w-1-runeLen(p.label), y+p.rel, p.label)
	}
	left := x + 1
	if maxIn > 0 {
		left += maxIn + 1
	}
	right := x + n.w - 1
	if maxOut > 0 {
		right -= maxOut + 1
	}
	top := y + 1 + (n.h-2-len(n.title))/2
	for i, t := range n.title {
		cx := left + (right-left-runeLen(t))/2
		cv.text(cx, top+i, t)
	}
}

func (g *dgraph) hasInPin(n *dnode, pin int) bool {
	for _, e := range g.edges {
		if g.nodes[e.to] == n && e.toPin == pin {
			return true
		}
	}
	return false
}

func (g *dgraph) hasOutPin(n *dnode, pin int) bool {
	for _, e := range g.edges {
		if g.nodes[e.from] == n && e.fromPin == pin {
			return true
		}
	}
	return false
}

func (g *dgraph) hasOut(n *dnode) bool { return g.hasOutPin(n, 0) }

func (g *dgraph) netOf(n *dnode, pin int) int {
	for _, e := range g.edges {
		if g.nodes[e.from] == n && e.fromPin == pin {
			return e.net
		}
	}
	return -2
}

func (g *dgraph) inNet(n *dnode) int {
	for _, e := range g.edges {
		if g.nodes[e.to] == n {
			return e.net
		}
	}
	return -3
}

// shortLiteral drops the size prefix (the box states the width):
// 32'd49_999_999 → 49_999_999, 1'b1 → 1. Values with x/z keep it.
func shortLiteral(bits []bit) string {
	l := literal(bits)
	if i := strings.Index(l, "'d"); i >= 0 {
		return l[i+2:]
	}
	if len(bits) == 1 && (bits[0].konst == '0' || bits[0].konst == '1') {
		return string(bits[0].konst)
	}
	return l
}
