package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/AnirudhGirish/shrike-tui/internal/tui/theme"
)

// The start-up screen: the title, three small animations of one circuit (a
// toggle flip-flop: its Verilog, its waveform and its schematic, all on the
// same clock) and a loading bar that fills over splashFor while the project,
// the toolchain check and the board scan load underneath. Then a "Press Enter
// to start" button waits while the animations keep looping. q quits; the
// screen can be turned off in settings.

const (
	splashFor   = 3200 * time.Millisecond
	splashFrame = 50 * time.Millisecond
	splashTicks = int(splashFor / splashFrame)
	splashGrace = 100 // ticks after the bar is full before a slow start-up step stops holding the button back
	splashPhase = 24  // circuit time at the first frame, so the waveform starts full
)

type splashTickMsg struct{}

func splashTick() tea.Cmd {
	return tea.Tick(splashFrame, func(time.Time) tea.Msg { return splashTickMsg{} })
}

// Repo and author shown on the splash.
const (
	splashRepo   = "github.com/AnirudhGirish/shrike-tui"
	splashAuthor = "Anirudh Girish"
)

var splashTech = []string{"Go", "Bubble Tea", "Lip Gloss", "Cobra", "Yosys", "Icarus Verilog", "netlistsvg", "mpremote"}

var titleArt = []string{
	"███████╗██╗  ██╗██████╗ ██╗██╗  ██╗███████╗    ████████╗██╗   ██╗██╗",
	"██╔════╝██║  ██║██╔══██╗██║██║ ██╔╝██╔════╝    ╚══██╔══╝██║   ██║██║",
	"███████╗███████║██████╔╝██║█████╔╝ █████╗         ██║   ██║   ██║██║",
	"╚════██║██╔══██║██╔══██╗██║██╔═██╗ ██╔══╝         ██║   ██║   ██║██║",
	"███████║██║  ██║██║  ██║██║██║  ██╗███████╗       ██║   ╚██████╔╝██║",
	"╚══════╝╚═╝  ╚═╝╚═╝  ╚═╝╚═╝╚═╝  ╚═╝╚══════╝       ╚═╝    ╚═════╝ ╚═╝",
}

const splashSubtitle = "Verilog to a running FPGA, from your terminal · Vicharak Shrike"

// The circuit in all three panels: a flip-flop whose output feeds back
// through an inverter, so the LED toggles on every rising clock edge.
var splashVerilog = []string{
	"module toggle (",
	"  input  clk,",
	"  output reg led",
	");",
	"  always @(posedge clk)",
	"    led <= ~led;",
	"endmodule",
}

// Schematic art and, cell for cell, the net each character belongs to:
// c = clk, q = led (the flip-flop output), d = ~led (the inverter output).
var (
	schArt = []string{
		"         ┌─────┐       ",
		" clk ────┤>    │  led  ",
		"         │ DFF ├──┬──  ",
		"     ┌───┤D    │  │    ",
		"     │   └─────┘  │    ",
		"     └──◁ NOT ────┘    ",
	}
	schNet = []string{
		"                       ",
		" ccc cccc         qqq  ",
		"               qqqqqq  ",
		"     dddd         q    ",
		"     d            q    ",
		"     dddd     qqqqq    ",
	}
)

// circuit state at animation tick k: the clock has a period of 6 ticks and
// led toggles on each rising edge (k = 3, 9, 15, …).
func clkAt(k int) bool { return k >= 0 && (k/3)%2 == 1 }
func ledAt(k int) bool { return k >= 3 && ((k+3)/6)%2 == 1 }

func (m Model) splashView() string {
	w, h := m.w, m.h
	k := m.splashTick
	progress := easeOut(math.Min(1, float64(k)/float64(splashTicks)))
	if !m.splashReady() {
		progress = math.Min(progress, 0.97) // the bar is never full before the app is
	}

	var rows []string
	full := w >= 84 && h >= 30
	if w >= 72 {
		rows = append(rows, m.splashTitle(k)...)
	} else {
		rows = append(rows, theme.Title.Render("S H R I K E   T U I"))
	}
	sub := splashSubtitle
	if w < len(sub)+4 {
		sub = "Verilog to a running FPGA"
	}
	rows = append(rows, "", theme.Text.Render(sub), "")
	if full {
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top,
			panel("verilog", verilogPanel(k), 26), " ",
			panel("waveform", wavePanel(k, 19), 26), " ",
			panel("schematic", schematicPanel(k), 27)), "")
	}
	if m.splashReady() {
		rows = append(rows, startButton(k), "", theme.Label.Render(readyHint(m)), "")
	} else { // same height as the button rows, so nothing jumps
		rows = append(rows, loadingBar(progress, min(48, w-20)), "", m.splashChecklist(progress), "")
	}
	credit := theme.Label.Render("built by ") + theme.Text.Render(splashAuthor)
	if w >= len(splashRepo)+30 {
		rows = append(rows, theme.Label.Render(splashRepo+"   ·   ")+credit)
	} else {
		rows = append(rows, theme.Label.Render(splashRepo), credit)
	}

	body := lipgloss.Place(w, h-1, lipgloss.Center, lipgloss.Center, lipgloss.JoinVertical(lipgloss.Center, rows...))
	lines := strings.Split(body, "\n")
	if len(lines) > h-1 { // too short for everything: keep the middle
		cut := (len(lines) - (h - 1)) / 2
		lines = lines[cut : cut+h-1]
	}
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, w, "")
	}
	return strings.Join(lines, "\n") + "\n" + splashFooter(k, w)
}

// splashTitle draws the block title in a cyan-to-green gradient with a
// soft light sweeping across it every few seconds.
func (m Model) splashTitle(k int) []string {
	width := 0
	for _, l := range titleArt {
		width = max(width, len([]rune(l)))
	}
	cycle := 90 // ticks between sweeps
	sweep := -12 + float64(k%cycle)/float64(cycle-30)*float64(width+24)
	out := make([]string, len(titleArt))
	for i, l := range titleArt {
		var b strings.Builder
		for j, r := range []rune(l) {
			t := float64(j) / float64(width)
			c := mix(0x7d, 0xd3, 0xfc, 0x22, 0xc5, 0x5e, t)
			if d := math.Abs(float64(j) - float64(i)*0.6 - sweep); d < 6 {
				c = lighten(c, 0.55*(1-d/6))
			}
			if r == ' ' {
				b.WriteRune(' ')
				continue
			}
			st := lipgloss.NewStyle().Foreground(lipgloss.Color(c))
			if strings.ContainsRune("╗╝╚╔═║", r) {
				st = st.Faint(true) // the shadow strokes recede
			}
			b.WriteString(st.Render(string(r)))
		}
		out[i] = b.String()
	}
	return out
}

// splashStage names the first start-up step still running.
func (m Model) splashStage() string {
	switch {
	case m.proj == nil && m.projErr == nil:
		return "reading the project…"
	case m.doc.Report == nil:
		return "checking the toolchain…"
	case !m.portsScanned:
		return "looking for a board…"
	}
	return "ready"
}

// splashChecklist ticks off the start-up steps in order as the bar fills,
// but never a step that has not really finished.
func (m Model) splashChecklist(p float64) string {
	steps := []struct {
		name string
		done bool
	}{
		{"project", m.proj != nil || m.projErr != nil},
		{"toolchain", m.doc.Report != nil},
		{"board", m.portsScanned},
	}
	var parts []string
	for i, s := range steps {
		shown := p >= float64(i+1)/float64(len(steps)+1)
		if s.done && shown {
			parts = append(parts, theme.Good.Render("✓ ")+theme.Text.Render(s.name))
		} else {
			parts = append(parts, theme.Label.Render("· "+s.name))
		}
	}
	return strings.Join(parts, theme.Label.Render("    "))
}

// splashLoaded: every start-up step has finished.
func (m Model) splashLoaded() bool { return m.splashStage() == "ready" }

// splashReady: the bar has filled and the app is loaded (or a step is
// taking so long that holding the user back would be worse).
func (m Model) splashReady() bool {
	return m.splashTick >= splashTicks && (m.splashLoaded() || m.splashTick >= splashTicks+splashGrace)
}

// startButton pulses gently between the two accent colours.
func startButton(k int) string {
	t := (math.Sin(float64(k)/6) + 1) / 2
	bg := mix(0x7d, 0xd3, 0xfc, 0x22, 0xc5, 0x5e, t)
	return lipgloss.NewStyle().Foreground(theme.BG).Background(lipgloss.Color(bg)).Bold(true).Padding(0, 3).Render("Press Enter to start")
}

func readyHint(m Model) string {
	if !m.splashLoaded() {
		return "still " + strings.TrimSuffix(m.splashStage(), "…") + " in the background · q quits"
	}
	return "q quits · , settings can turn this screen off"
}

func panel(title, body string, w int) string {
	return theme.Box(title, body, w, 9, false)
}

func verilogPanel(k int) string {
	typed := k * 2 // characters revealed so far: the module is in by the time the bar is full
	var out []string
	for _, l := range splashVerilog {
		if typed <= 0 {
			break
		}
		n := min(len(l), typed)
		line := highlight(l[:n])
		typed -= len(l) + 1
		if typed < 0 && k%8 < 5 {
			line += theme.Cursor.Render("▌")
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func wavePanel(k, cols int) string {
	type sig struct {
		name string
		at   func(int) bool
	}
	sigs := []sig{
		{"clk", clkAt},
		{"led", ledAt},
		{"~led", func(k int) bool { return !ledAt(k) && k >= 0 }},
	}
	var out []string
	for i, s := range sigs {
		var b strings.Builder
		for j := 0; j < cols; j++ {
			t := k + splashPhase - (cols - 1 - j) // the newest tick is on the right
			now, prev := s.at(t), s.at(t-1)
			switch {
			case t < 0:
				b.WriteRune(' ')
			case now && !prev && t > 0:
				b.WriteRune('╱')
			case !now && prev:
				b.WriteRune('╲')
			case now:
				b.WriteRune('▔')
			default:
				b.WriteRune('▁')
			}
		}
		out = append(out, theme.Label.Render(fmt.Sprintf("%-4s ", s.name))+theme.Good.Render(b.String()))
		if i < len(sigs)-1 {
			out = append(out, "")
		}
	}
	return strings.Join(out, "\n")
}

func schematicPanel(k int) string {
	k += splashPhase
	high := map[rune]bool{'c': clkAt(k), 'q': ledAt(k), 'd': !ledAt(k)}
	on := lipgloss.NewStyle().Foreground(theme.OK).Bold(true)
	off := theme.Label
	var out []string
	for i, l := range schArt {
		art, net := []rune(l), []rune(schNet[i])
		var b strings.Builder
		for j, r := range art {
			n := ' '
			if j < len(net) {
				n = net[j]
			}
			switch {
			case n == ' ':
				b.WriteString(theme.Text.Render(string(r)))
			case high[n]:
				b.WriteString(on.Render(string(r)))
			default:
				b.WriteString(off.Render(string(r)))
			}
		}
		out = append(out, b.String())
	}
	return strings.Join(out, "\n")
}

func loadingBar(p float64, w int) string {
	w = max(10, w)
	fill := int(math.Round(p * float64(w)))
	var b strings.Builder
	for i := 0; i < w; i++ {
		if i < fill {
			c := mix(0x7d, 0xd3, 0xfc, 0x22, 0xc5, 0x5e, float64(i)/float64(w))
			b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render("━"))
		} else {
			b.WriteString(lipgloss.NewStyle().Foreground(theme.Border).Render("━"))
		}
	}
	return b.String() + theme.Label.Render(fmt.Sprintf(" %3d%%", int(p*100)))
}

// splashFooter: "Built using Claude" on the left; on the right the tools
// shrike-tui is made of, one after another, each typed in.
func splashFooter(k, w int) string {
	left := theme.Label.Render("  Built using ") + theme.Text.Render("Claude")
	per := 20 // one name a second
	name := splashTech[(k/per)%len(splashTech)]
	shown := min(len(name), (k%per)*2+1)
	right := theme.Label.Render("made with ") + theme.Text.Render(name[:shown]) + strings.Repeat(" ", len(name)-shown) + "  "
	gap := w - ansi.StringWidth(left) - ansi.StringWidth(right)
	if gap < 1 {
		return ansi.Truncate(left, w, "")
	}
	return left + strings.Repeat(" ", gap) + right
}

func easeOut(t float64) float64 { return 1 - math.Pow(1-t, 3) }

// mix interpolates two RGB colours and returns "#rrggbb".
func mix(r1, g1, b1, r2, g2, b2 int, t float64) string {
	t = math.Max(0, math.Min(1, t))
	f := func(a, b int) int { return int(math.Round(float64(a) + (float64(b)-float64(a))*t)) }
	return fmt.Sprintf("#%02x%02x%02x", f(r1, r2), f(g1, g2), f(b1, b2))
}

// lighten moves a "#rrggbb" colour towards white by t.
func lighten(c string, t float64) string {
	var r, g, b int
	fmt.Sscanf(c, "#%02x%02x%02x", &r, &g, &b)
	return mix(r, g, b, 0xff, 0xff, 0xff, t)
}
