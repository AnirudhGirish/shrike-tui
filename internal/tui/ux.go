package tui

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/AnirudhGirish/shrike-tui/internal/boards"
	"github.com/AnirudhGirish/shrike-tui/internal/config"
	"github.com/AnirudhGirish/shrike-tui/internal/execx"
	"github.com/AnirudhGirish/shrike-tui/internal/schematic"
	"github.com/AnirudhGirish/shrike-tui/internal/sim"
	"github.com/AnirudhGirish/shrike-tui/internal/tui/panes"
	"github.com/AnirudhGirish/shrike-tui/internal/tui/theme"
)

// ---- notifications ----
//
// A notice is a one-line message shown in the footer on every tab for a few
// seconds, so feedback from a key press is seen wherever it happens. It is
// also written to the Workspace output log.

type noticeLevel int

const (
	noteInfo noticeLevel = iota
	noteGood
	noteWarn
	noteBad
)

type notice struct {
	text  string
	level noticeLevel
	seq   int
}

type noticeExpiredMsg struct{ seq int }

var noticeFor = 6 * time.Second // shortened in tests

func (m *Model) notify(level noticeLevel, text string) tea.Cmd {
	if level == noteBad {
		m.logs.Error(text)
	} else {
		m.logs.Info(text)
	}
	return m.toast(level, text)
}

// toast shows a notice without writing it to the log.
func (m *Model) toast(level noticeLevel, text string) tea.Cmd {
	m.noteSeq++
	m.note = &notice{text: text, level: level, seq: m.noteSeq}
	seq := m.noteSeq
	return tea.Tick(noticeFor, func(time.Time) tea.Msg { return noticeExpiredMsg{seq} })
}

func (n notice) render() string {
	st := theme.Text
	mark := "•"
	switch n.level {
	case noteGood:
		st, mark = theme.Good, "✓"
	case noteWarn:
		st, mark = theme.Warn, "!"
	case noteBad:
		st, mark = theme.Bad, "✗"
	}
	return st.Render(mark + " " + n.text)
}

// ---- settings ----
//
// The settings panel (,) edits config.toml. Each change applies at once and
// is saved straight away.

type setting struct {
	group, name, help string
	get               func(m *Model) string
	next              func(m *Model, dir int)
}

type settingsSavedMsg struct{ err error }

func cycle(opts []string, cur string, dir int) string {
	i := 0
	for j, o := range opts {
		if o == cur {
			i = j
		}
	}
	return opts[(i+dir+len(opts))%len(opts)]
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

var settings = []setting{
	{"Waveforms", "number format", "how buses are shown: auto is decimal for integers and hex otherwise",
		func(m *Model) string { return m.waves.Radix.String() },
		func(m *Model, d int) {
			m.waves.Radix = sim.ParseRadix(cycle([]string{"auto", "hex", "dec", "bin"}, m.waves.Radix.String(), d))
			m.deps.Cfg.Waves.Radix = m.waves.Radix.String()
		}},
	{"Waveforms", "row spacing", "auto leaves a blank line between signals when they fit",
		func(m *Model) string { return map[bool]string{false: "auto", true: "compact"}[m.waves.Compact] },
		func(m *Model, _ int) {
			m.waves.Compact = !m.waves.Compact
			m.deps.Cfg.Waves.Spacing = map[bool]string{false: "auto", true: "compact"}[m.waves.Compact]
		}},
	{"Waveforms", "names", "one row per wire, or every hierarchical name of it (same as a)",
		func(m *Model) string {
			return map[bool]string{false: "one row per wire", true: "every name"}[m.waves.ShowAll]
		},
		func(m *Model, _ int) {
			m.waves.ToggleAll()
			m.deps.Cfg.Waves.Names = map[bool]string{false: "wires", true: "all"}[m.waves.ShowAll]
		}},
	{"Waveforms", "$display panel", "testbench output under the waveforms (same as z)",
		func(m *Model) string { return onOff(m.console) },
		func(m *Model, _ int) {
			m.console = !m.console
			m.deps.Cfg.Waves.Console = onOff(m.console)
		}},
	{"Waveforms", "external viewer", "what g opens the .vcd with",
		func(m *Model) string {
			v := m.deps.Cfg.Waves.Viewer
			if _, ok := sim.ExternalViewer(m.lookPath, "", v); !ok {
				return v + " (not installed: brew install surfer)"
			}
			return v
		},
		func(m *Model, d int) {
			m.deps.Cfg.Waves.Viewer = cycle([]string{"auto", "surfer", "gtkwave"}, m.deps.Cfg.Waves.Viewer, d)
		}},
	{"Schematic", "opens in", "the first view of the Schematic tab (t cycles them)",
		func(m *Model) string { return m.deps.Cfg.Schematic.View },
		func(m *Model, d int) {
			m.deps.Cfg.Schematic.View = cycle([]string{"diagram", "text", "picture"}, m.deps.Cfg.Schematic.View, d)
			m.sch.View = schView(m.deps.Cfg.Schematic.View)
		}},
	{"Schematic", "picture theme", "colours of the SVG and the picture view",
		func(m *Model) string { return m.deps.Cfg.Schematic.Theme },
		func(m *Model, d int) {
			m.deps.Cfg.Schematic.Theme = cycle([]string{"dark", "light"}, m.deps.Cfg.Schematic.Theme, d)
			m.sch.Theme = schematic.Theme(m.deps.Cfg.Schematic.Theme)
		}},
	{"Board", "default board", "used when a project does not name one in shrike.toml",
		func(m *Model) string { return m.deps.Cfg.Board.Default },
		func(m *Model, d int) { m.deps.Cfg.Board.Default = cycle(boards.IDs(), m.deps.Cfg.Board.Default, d) }},
	{"Board", "serial baud", "speed of the Serial tab",
		func(m *Model) string { return fmt.Sprint(m.ser.Baud()) },
		func(m *Model, d int) {
			m.ser.CycleBaud(d)
			m.deps.Cfg.Board.Baud = m.ser.Baud()
		}},
	{"Board", "load on power-up", "flash also writes main.py so the board reloads the SRAM bitstream at boot (same as P). OTP is never written",
		func(m *Model) string { return onOff(m.persist) },
		func(m *Model, _ int) {
			m.persist = !m.persist
			m.deps.Cfg.Board.Persist = m.persist
		}},
	{"General", "start-up screen", "the title screen shown while the project and tools load; Enter starts",
		func(m *Model) string { return m.deps.Cfg.UI.Splash },
		func(m *Model, _ int) {
			m.deps.Cfg.UI.Splash = onOff(m.deps.Cfg.UI.Splash == "off")
		}},
}

func (m *Model) saveSettings() tea.Cmd {
	save := m.deps.SaveConfig
	if save == nil {
		return nil
	}
	cfg := m.deps.Cfg
	return func() tea.Msg { return settingsSavedMsg{save(cfg)} }
}

func (m Model) settingsKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc", "q", ",":
		m.settingsOpen = false
	case "up", "k":
		m.setIdx = (m.setIdx - 1 + len(settings)) % len(settings)
	case "down", "j":
		m.setIdx = (m.setIdx + 1) % len(settings)
	case "enter", " ", "right", "l":
		settings[m.setIdx].next(&m, 1)
		return m, m.saveSettings()
	case "left", "h":
		settings[m.setIdx].next(&m, -1)
		return m, m.saveSettings()
	}
	return m, nil
}

func (m Model) settingsView(w, h int) string {
	var b strings.Builder
	b.WriteString(theme.Title.Render("Settings") + theme.Label.Render("   j/k choose · enter or h/l change · esc close") + "\n")
	group := ""
	for i, s := range settings {
		if s.group != group {
			group = s.group
			b.WriteString("\n" + theme.Title.Render(group) + "\n")
		}
		name := padRight(s.name, 20)
		val := s.get(&m)
		if i == m.setIdx {
			b.WriteString(theme.Cursor.Render("› "+name) + theme.Selected.Render(" "+val+" ") + "\n")
		} else {
			b.WriteString(theme.Text.Render("  "+name) + theme.Text.Render(" "+val) + "\n")
		}
	}
	b.WriteString("\n" + theme.Label.Render(settings[m.setIdx].help))
	path, _ := config.Path()
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(path, home) {
		path = "~" + path[len(home):]
	}
	if m.settingsErr != "" {
		b.WriteString("\n" + theme.Bad.Render("could not save: "+m.settingsErr))
	} else if m.deps.SaveConfig != nil {
		b.WriteString("\n" + theme.Label.Render("changes are saved to "+path))
	}
	// Keep the chosen setting in view on short terminals.
	at := 0
	for i, l := range strings.Split(b.String(), "\n") {
		if strings.Contains(l, "› ") {
			at = i
			break
		}
	}
	return overlay(b.String(), w, h, at, true)
}

// applyConfig sets TUI state from the config at start-up.
func (m *Model) applyConfig() {
	c := m.deps.Cfg
	m.waves.Radix = sim.ParseRadix(c.Waves.Radix)
	m.waves.Compact = c.Waves.Spacing == "compact"
	m.waves.ShowAll = c.Waves.Names == "all"
	m.console = c.Waves.Console != "off"
	m.sch.View = schView(c.Schematic.View)
}

func schView(s string) panes.SchView {
	switch s {
	case "text":
		return panes.ViewText
	case "picture":
		return panes.ViewPicture
	}
	return panes.ViewDiagram
}

// ---- signal filter ----

func newFilterInput() textinput.Model {
	ti := textinput.New()
	ti.Prompt = "/ "
	ti.Placeholder = "part of a signal name"
	ti.CharLimit = 64
	return ti
}

func (m Model) filterKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "esc":
		m.filtering = false
		m.filterIn.Blur()
		m.filterIn.SetValue("")
		m.waves.SetFilter("")
		return m, nil
	case "enter":
		m.filtering = false
		m.filterIn.Blur()
		return m, nil
	case "ctrl+c":
		m.filtering = false
		m.filterIn.Blur()
		return m, nil
	}
	var cmd tea.Cmd
	m.filterIn, cmd = m.filterIn.Update(k)
	m.waves.SetFilter(m.filterIn.Value())
	return m, cmd
}

// ---- external viewer ----

func (m *Model) openVCD() tea.Cmd {
	if m.waves.Path == "" {
		return m.notify(noteWarn, "no waveform yet: press s to simulate first")
	}
	pref := m.deps.Cfg.Waves.Viewer
	c, ok := sim.ExternalViewer(m.lookPath, m.waves.Path, pref)
	if !ok {
		if pref == "" || pref == "auto" {
			return m.notify(noteWarn, "no external waveform viewer found. Install Surfer with `brew install surfer` (or GTKWave), then press g again")
		}
		return m.notify(noteWarn, fmt.Sprintf("viewer %q not found on PATH: install it or change it in settings (,)", pref))
	}
	name := shortPath(c.Name)
	run, ctx := m.deps.Runner, m.ctx
	started := time.Now()
	return tea.Batch(m.notify(noteGood, "opening "+shortPath(m.waves.Path)+" in "+name),
		func() tea.Msg {
			err := run.Run(ctx, c, nil) // blocks until the viewer closes; tea runs this off the UI loop
			return viewerDoneMsg{name: name, err: err, quick: time.Since(started) < 3*time.Second}
		})
}

type viewerDoneMsg struct {
	name  string
	err   error
	quick bool // exited within seconds: it probably failed to open the file
}

func shortPath(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

func (m *Model) lookPath(name string) (string, error) {
	if m.deps.LookPath != nil {
		return m.deps.LookPath(name)
	}
	return execx.LookPath(name)
}
