package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/AnirudhGirish/shrike-tui/internal/toolchain"
	"github.com/AnirudhGirish/shrike-tui/internal/tui/theme"
)

// ---- file preview ----
//
// v (or space, →) on a file shows it read-only in the Output box; the
// preview follows the selection until closed with v, ← or esc. On a module
// it opens the module's file at its declaration.

type filePreview struct {
	path   string // absolute; "" when closed
	lines  []string
	mark   int // 1-based line to highlight (a module declaration), 0 for none
	scroll int
	err    string
}

type previewMsg struct {
	path  string
	lines []string
	mark  int
	err   error
}

// maxPreviewBytes keeps a huge generated file from stalling the UI.
const maxPreviewBytes = 2 << 20

func (m *Model) openPreview() tea.Cmd {
	if m.proj == nil {
		return nil
	}
	path, line := "", 0
	if m.files.Focus == 1 {
		path, line = m.files.SelectedModuleFile(), m.files.SelectedModuleLine()
	} else if rel := m.files.SelectedFile(); rel != "" {
		path = filepath.Join(m.proj.Dir, rel)
	}
	if path == "" {
		return nil
	}
	m.preview = filePreview{path: path, mark: line}
	return func() tea.Msg {
		st, err := os.Stat(path)
		if err != nil {
			return previewMsg{path: path, err: err}
		}
		if st.Size() > maxPreviewBytes {
			return previewMsg{path: path, err: fmt.Errorf("%s is %d MB: too large to preview, press e to edit it", filepath.Base(path), st.Size()>>20)}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return previewMsg{path: path, err: err}
		}
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		text = strings.ReplaceAll(text, "\t", "    ")
		return previewMsg{path: path, lines: strings.Split(strings.TrimRight(text, "\n"), "\n"), mark: line}
	}
}

// followPreview re-targets an open preview after the selection moved.
func (m *Model) followPreview() tea.Cmd {
	if m.preview.path == "" {
		return nil
	}
	return m.openPreview()
}

func (m *Model) applyPreview(msg previewMsg) {
	if msg.path != m.preview.path {
		return // the selection moved on
	}
	m.preview.lines, m.preview.err = msg.lines, ""
	if msg.err != nil {
		m.preview.err = msg.err.Error()
	}
	m.preview.scroll = 0
	if msg.mark > 3 {
		m.preview.scroll = msg.mark - 3 // show a little context above
	}
}

var (
	verilogKeyword = regexp.MustCompile(`\b(module|endmodule|input|output|inout|wire|reg|logic|assign|always|always_ff|always_comb|begin|end|if|else|case|endcase|default|for|generate|endgenerate|genvar|parameter|localparam|posedge|negedge|initial|function|endfunction|task|endtask|integer|signed)\b`)
	verilogNumber  = regexp.MustCompile(`\b\d*'[sS]?[bBoOdDhH][0-9a-fA-F_xXzZ?]+\b|\b\d[\d_]*\b`)
)

// highlight colours one line of Verilog: keywords, numbers and comments.
// Only for display; it is not a parser.
func highlight(line string) string {
	code, comment := line, ""
	if i := strings.Index(line, "//"); i >= 0 {
		code, comment = line[:i], line[i:]
	}
	type span struct {
		a, b  int
		style func(...string) string
	}
	var spans []span
	for _, loc := range verilogKeyword.FindAllStringIndex(code, -1) {
		spans = append(spans, span{loc[0], loc[1], theme.Key.Render})
	}
	for _, loc := range verilogNumber.FindAllStringIndex(code, -1) {
		spans = append(spans, span{loc[0], loc[1], theme.Warn.Render})
	}
	var b strings.Builder
	pos := 0
	for pos < len(code) {
		next := -1
		for i, s := range spans {
			if s.a >= pos && (next < 0 || s.a < spans[next].a) {
				next = i
			}
		}
		if next < 0 {
			b.WriteString(theme.Text.Render(code[pos:]))
			break
		}
		s := spans[next]
		b.WriteString(theme.Text.Render(code[pos:s.a]))
		b.WriteString(s.style(code[s.a:s.b]))
		pos = s.b
	}
	if comment != "" {
		b.WriteString(theme.Label.Render(comment))
	}
	return b.String()
}

func (m Model) previewView(h int) string {
	p := m.preview
	if p.err != "" {
		return theme.Bad.Render(p.err)
	}
	if p.lines == nil {
		return theme.Label.Render("loading…")
	}
	numW := len(fmt.Sprint(len(p.lines)))
	var out []string
	for i := p.scroll; i < len(p.lines) && len(out) < h; i++ {
		num := fmt.Sprintf("%*d ", numW, i+1)
		if i+1 == p.mark {
			out = append(out, theme.Cursor.Render(num+"›")+highlight(p.lines[i]))
		} else {
			out = append(out, theme.Label.Render(num+" ")+highlight(p.lines[i]))
		}
	}
	return strings.Join(out, "\n")
}

// outputBox is the Workspace's big box: the file preview when one is open,
// else the job output (or a short guide).
func (m Model) outputBox(title string, w, h int) string {
	if m.preview.path == "" {
		return theme.Box(title, m.outputView(h-2), w, h, false)
	}
	rel := m.preview.path
	if m.proj != nil {
		if r, err := filepath.Rel(m.proj.Dir, rel); err == nil {
			rel = r
		}
	}
	end := min(len(m.preview.lines), m.preview.scroll+h-2)
	t := fmt.Sprintf("Preview · %s · lines %d–%d of %d · J/K scroll · v closes", rel, min(m.preview.scroll+1, end), end, len(m.preview.lines))
	return theme.Box(t, m.previewView(h-2), w, h, true)
}

// ---- last runs ----

type runInfo struct {
	ok     bool
	at     time.Time
	detail string
}

func (m *Model) recordRun(msg jobDoneMsg) {
	if m.runs == nil {
		m.runs = map[string]runInfo{}
	}
	r := runInfo{ok: msg.err == nil, at: time.Now()}
	switch msg.kind {
	case "simulation":
		if sr, ok := msg.result.(simResult); ok && sr.res != nil {
			r.ok = msg.err == nil && sr.res.Passed
			r.detail = map[bool]string{true: "PASS", false: "FAIL"}[r.ok]
		}
	case "build":
		if res, ok := msg.result.(*toolchain.Result); ok && res != nil && res.Utilization.Known() {
			r.detail = fmt.Sprintf("%d LUT, %d FF", res.Utilization.LUT, res.Utilization.DFF)
		}
	}
	m.runs[msg.kind] = r
}

func (m Model) lastRunsLine() string {
	var parts []string
	for _, k := range []struct{ kind, label string }{{"simulation", "sim"}, {"build", "build"}, {"flash", "flash"}, {"schematic", "schematic"}} {
		r, ok := m.runs[k.kind]
		if !ok {
			continue
		}
		mark, st := "✓", theme.Good
		if !r.ok {
			mark, st = "✗", theme.Bad
		}
		p := st.Render(k.label+" "+mark) + theme.Label.Render(" ")
		if r.detail != "" {
			p += theme.Text.Render(r.detail) + theme.Label.Render(" ")
		}
		parts = append(parts, p+theme.Label.Render(ago(time.Since(r.at))))
	}
	if len(parts) == 0 {
		return theme.Label.Render("nothing run yet in this session")
	}
	return theme.Label.Render("last: ") + strings.Join(parts, theme.Label.Render(" · "))
}

func ago(d time.Duration) string {
	switch {
	case d < 10*time.Second:
		return "just now"
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh ago", int(d.Hours()))
}
