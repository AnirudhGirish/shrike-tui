package tui

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/AnirudhGirish/shrike-tui/internal/boards"
	"github.com/AnirudhGirish/shrike-tui/internal/config"
	"github.com/AnirudhGirish/shrike-tui/internal/doctor"
	"github.com/AnirudhGirish/shrike-tui/internal/execx"
	"github.com/AnirudhGirish/shrike-tui/internal/project"
	"github.com/AnirudhGirish/shrike-tui/internal/serial"
	"github.com/AnirudhGirish/shrike-tui/internal/tools"
)

func testdata(name string) string {
	_, self, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(self), "..", "..", "testdata", name)
}

type fakePort struct {
	mu     sync.Mutex
	out    []string
	wrote  strings.Builder
	closed bool
}

func (f *fakePort) Read(p []byte) (int, error) {
	time.Sleep(5 * time.Millisecond)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return 0, io.EOF
	}
	if len(f.out) == 0 {
		return 0, nil
	}
	n := copy(p, f.out[0])
	f.out = f.out[1:]
	return n, nil
}
func (f *fakePort) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.wrote.Write(p)
}
func (f *fakePort) Close() error                       { f.mu.Lock(); f.closed = true; f.mu.Unlock(); return nil }
func (f *fakePort) SetReadTimeout(time.Duration) error { return nil }

func newTestModel(t *testing.T, template string) (Model, *execx.Fake, *fakePort) {
	t.Helper()
	t.Setenv("SHRIKE_CONFIG_DIR", t.TempDir())
	// hermetic: never pick up tools installed on the developer's machine
	origLP, origDirs := execx.LookPath, tools.UserBinDirs
	execx.LookPath = func(string) (string, error) { return "", os.ErrNotExist }
	tools.UserBinDirs = func() []string { return nil }
	t.Cleanup(func() { execx.LookPath, tools.UserBinDirs = origLP, origDirs })
	dir := t.TempDir()
	if template != "" {
		p, err := project.Init(project.InitOptions{Name: "demo", Dir: dir, Board: "shrike-lite", Template: template})
		if err != nil {
			t.Fatal(err)
		}
		dir = p.Dir
	}
	cfg := config.Default()
	cfg.Tools = map[string]string{"iverilog": "iverilog", "vvp": "vvp", "mpremote": "mpremote", "yosys": "yosys", "netlistsvg": "netlistsvg"}
	fake := &execx.Fake{Handler: func(c execx.Cmd, sink execx.Sink) (string, error) {
		switch c.Name {
		case "vvp":
			data, _ := os.ReadFile(testdata("counter.vcd"))
			os.WriteFile(filepath.Join(c.Dir, "tb_main.vcd"), data, 0o644)
			return "PASS: all 8 rows correct", nil
		case "iverilog":
			return "", nil
		}
		return "", nil
	}}
	port := &fakePort{out: []string{"MicroPython v1.24\r\n>>> "}}
	d := Deps{
		Cfg: cfg, Dir: dir, Runner: fake, Resolver: &tools.Resolver{Cfg: cfg},
		SerialOpen: func(string, int) (serial.Port, error) { return port, nil },
		ListPorts: func() ([]boards.Port, error) {
			return boards.Classify([]boards.Port{{Name: "/dev/cu.usbmodem101", VID: "2E8A", PID: "0005"}}), nil
		},
		Doctor: func(context.Context) doctor.Report { return doctor.Report{OS: "test"} },
		Env:    func(string) string { return "" },
	}
	m := New(d)
	m = pump(t, m, m.Init())
	m = update(t, m, tea.WindowSizeMsg{Width: 120, Height: 36})
	return m, fake, port
}

func update(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	nm, cmd := m.Update(msg)
	return pump(t, nm.(Model), cmd)
}

// pump executes commands (and batches) until quiescent, feeding results back.
func pump(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	queue := []tea.Cmd{cmd}
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 10000 {
			t.Fatal("pump did not settle")
		}
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		msg := c()
		switch msg := msg.(type) {
		case nil:
			continue
		case tea.BatchMsg:
			queue = append(queue, msg...)
			continue
		case pollMsg:
			continue
		}
		if _, ok := msg.(serialEventMsg); ok && len(queue) == 0 {
			// stop the infinite serial listen loop after one event
			nm, _ := m.Update(msg)
			m = nm.(Model)
			continue
		}
		nm, next := m.Update(msg)
		m = nm.(Model)
		queue = append(queue, next)
	}
	return m
}

func key(s string) tea.KeyMsg {
	switch s {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "ctrl+c":
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func plain(s string) string {
	var lp panesStripper
	return lp.strip(s)
}

type panesStripper struct{}

func (panesStripper) strip(s string) string {
	var b strings.Builder
	esc := false
	for _, r := range s {
		switch {
		case r == 0x1b:
			esc = true
		case esc && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'):
			esc = false
		case esc:
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func TestProjectLoadsAndModulesListed(t *testing.T) {
	m, _, _ := newTestModel(t, "adder")
	if m.proj == nil {
		t.Fatal("project not loaded")
	}
	v := plain(m.View())
	for _, s := range []string{"shrike-tui", "Shrike Lite ● cu.usbmodem101", "top adder_top", "full_adder", "half_adder", "1 Workspace"} {
		if !strings.Contains(v, s) {
			t.Errorf("view missing %q", s)
		}
	}
}

func TestTabSwitching(t *testing.T) {
	m, _, _ := newTestModel(t, "blink")
	want := map[string]string{"2": "Schematic ·", "3": "no waveform yet", "4": "Serial ·", "5": "Board firmware (", "1": "Quick actions"}
	for _, k := range []string{"2", "3", "4", "5", "1"} {
		m = update(t, m, key(k))
		if !strings.Contains(plain(m.View()), want[k]) {
			t.Errorf("tab %s: missing %q", k, want[k])
		}
	}
	m = update(t, m, key("?"))
	if v := plain(m.View()); !strings.Contains(v, "Everywhere") || !strings.Contains(v, "OTP is never touched") {
		t.Error("help modal")
	}
	m = update(t, m, key("esc"))
	if m.help {
		t.Error("help should close")
	}
}

func TestResizeStability(t *testing.T) {
	m, _, _ := newTestModel(t, "adder")
	for _, sz := range [][2]int{{100, 30}, {160, 50}, {80, 20}, {40, 10}, {100, 30}} {
		m = update(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		for _, k := range []string{"1", "2", "3", "4", "5"} {
			m = update(t, m, key(k))
			v := m.View()
			lines := strings.Split(v, "\n")
			if sz[0] >= 100 {
				if len(lines) != sz[1] {
					t.Fatalf("%dx%d tab %s: %d lines", sz[0], sz[1], k, len(lines))
				}
				for i, l := range lines {
					if w := lipgloss.Width(l); w > sz[0] {
						t.Fatalf("%dx%d tab %s line %d width %d", sz[0], sz[1], k, i, w)
					}
				}
			}
		}
	}
}

func TestSimulationFlowLoadsWaveforms(t *testing.T) {
	m, fake, _ := newTestModel(t, "adder")
	m = update(t, m, key("s"))
	if m.job != nil {
		t.Fatal("job still running")
	}
	if m.tab != tabWaves || m.waves.VCD == nil {
		t.Fatalf("tab=%d vcd=%v logs=%s", m.tab, m.waves.VCD, m.logs.Plain())
	}
	if !strings.Contains(m.simOut.Plain(), "PASS") {
		t.Error("$display output not routed to sim console")
	}
	names := strings.Join(fake.Names(), ",")
	if names != "iverilog,vvp" {
		t.Fatalf("calls %s", names)
	}
	v := plain(m.View())
	if !strings.Contains(v, "▔") || !strings.Contains(v, "clk") {
		t.Fatal("waveform not rendered")
	}
	m = update(t, m, key("l"))
	m = update(t, m, key("+"))
	m = update(t, m, key("j"))
	// Row 0 is the testbench heading, so the second signal is row 2.
	if m.waves.Cursor != 1 || m.waves.Sig != 2 {
		t.Fatalf("cursor %d sig %d", m.waves.Cursor, m.waves.Sig)
	}
	v = plain(m.View())
	for _, want := range []string{"▾ ", "(testbench)", "value", "cursor ", "/col", "› "} {
		if !strings.Contains(v, want) {
			t.Fatalf("waveform view missing %q:\n%s", want, v)
		}
	}
	m = update(t, m, key("r"))
	if m.waves.Radix.String() != "hex" {
		t.Fatalf("radix %s", m.waves.Radix)
	}
	before := len(m.waves.Rows)
	m = update(t, m, key("a"))
	if !m.waves.ShowAll || len(m.waves.Rows) < before {
		t.Fatalf("show all: %v %d → %d", m.waves.ShowAll, before, len(m.waves.Rows))
	}
	c := m.waves.Cursor
	m = update(t, m, key("]"))
	if m.waves.Cursor == c && !strings.Contains(m.logs.Plain(), "no later change") {
		t.Fatal("] neither moved the cursor nor explained why")
	}
}

func TestJobStreamingAndCancel(t *testing.T) {
	m, _, _ := newTestModel(t, "blink")
	started := make(chan struct{})
	cmd := m.startJob("longjob", func(ctx context.Context, sink execx.Sink) (any, error) {
		sink(execx.Line{Stream: execx.Stdout, Text: "step 1"})
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	// first message: the streamed line
	msg := cmd()
	nm, next := m.Update(msg)
	m = nm.(Model)
	<-started
	if !strings.Contains(m.logs.Plain(), "step 1") || m.job == nil {
		t.Fatal("line not streamed / job missing")
	}
	// a second job is refused while busy
	ran := false
	m.startJob("other", func(context.Context, execx.Sink) (any, error) { ran = true; return nil, nil })
	if m.job.kind == "other" || ran || m.note == nil || !strings.Contains(m.note.text, "busy") {
		t.Fatal("second job started concurrently, or the refusal was not shown")
	}
	// cancel with x
	nm, _ = m.Update(key("x"))
	m = nm.(Model)
	done := make(chan tea.Msg)
	go func() { done <- next() }()
	select {
	case msg = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("job did not stop after cancel")
	}
	nm, _ = m.Update(msg)
	m = nm.(Model)
	if m.job != nil || !strings.Contains(m.logs.Plain(), "longjob cancelled") {
		t.Fatalf("job=%v logs=%s", m.job, m.logs.Plain())
	}
}

func TestFlashWithoutBitstreamReportsError(t *testing.T) {
	m, fake, _ := newTestModel(t, "blink")
	m = update(t, m, key("P"))
	if !m.persist {
		t.Fatal("persist toggle")
	}
	m = update(t, m, key("f"))
	if !strings.Contains(m.logs.Plain(), "run `shrike build` first") {
		t.Fatal(m.logs.Plain())
	}
	if len(fake.Calls) != 0 {
		t.Fatal("mpremote ran without a bitstream")
	}
}

func TestSerialConnectSendQuit(t *testing.T) {
	m, _, port := newTestModel(t, "blink")
	m = update(t, m, key("4"))
	m = update(t, m, key("c"))
	if !m.ser.Connected || m.serC == nil {
		t.Fatalf("not connected: %s", m.ser.Status)
	}
	// receive one line
	m = pump(t, m, listenSerial(m.serC))
	m = update(t, m, key("i"))
	for _, r := range "print(1)" {
		m = update(t, m, key(string(r)))
	}
	m = update(t, m, key("enter"))
	port.mu.Lock()
	wrote := port.wrote.String()
	port.mu.Unlock()
	if wrote != "print(1)\r\n" {
		t.Fatalf("wrote %q", wrote)
	}
	// typing "q" inside the input must not quit
	m = update(t, m, key("q"))
	if m.quiting {
		t.Fatal("q in input quit the app")
	}
	m = update(t, m, key("esc"))
	nm, cmd := m.Update(key("q"))
	m = nm.(Model)
	if cmd == nil || !m.quiting {
		t.Fatal("q did not quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("expected QuitMsg")
	}
	port.mu.Lock()
	closed := port.closed
	port.mu.Unlock()
	if !closed {
		t.Fatal("serial port left open on quit")
	}
}

func TestNoProject(t *testing.T) {
	m, _, _ := newTestModel(t, "")
	if m.proj != nil {
		t.Fatal("unexpected project")
	}
	m = update(t, m, key("b"))
	if !strings.Contains(m.logs.Plain(), "shrike init") {
		t.Fatal(m.logs.Plain())
	}
	_ = m.View()
}

func TestSchematicMissingToolsShowsError(t *testing.T) {
	m, _, _ := newTestModel(t, "adder")
	m.deps.Resolver.Cfg.Tools = map[string]string{}
	m = update(t, m, key("2"))
	m = update(t, m, key("d"))
	if m.sch.Busy {
		t.Fatal("still busy")
	}
	if !strings.Contains(plain(m.View()), "not found") {
		t.Fatal(plain(m.sch.Body(80, 20)))
	}
	m = update(t, m, key("v"))
	if m.sch.Mode != "synth" {
		t.Fatal("mode toggle")
	}
}

func TestEditorCommand(t *testing.T) {
	env := func(k string) string {
		if k == "EDITOR" {
			return "code"
		}
		return ""
	}
	c := editorCommand(config.Default(), env, "/x/main.v")
	if strings.Join(c.Args, " ") != "code --wait /x/main.v" {
		t.Fatal(c.Args)
	}
	cfg := config.Default()
	cfg.Editor = "nvim -u NONE"
	if c := editorCommand(cfg, env, "f.v"); strings.Join(c.Args, " ") != "nvim -u NONE f.v" {
		t.Fatal(c.Args)
	}
}
