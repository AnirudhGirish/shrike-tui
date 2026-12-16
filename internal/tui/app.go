// Package tui is the Bubble Tea front-end. It never runs subprocesses, parses
// files or touches serial ports inside View() or synchronously inside
// Update(): all work happens in tea.Cmds that call the same internal packages
// as the CLI, streaming output back as messages.
package tui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/AnirudhGirish/shrike-tui/internal/boards"
	"github.com/AnirudhGirish/shrike-tui/internal/config"
	"github.com/AnirudhGirish/shrike-tui/internal/doctor"
	"github.com/AnirudhGirish/shrike-tui/internal/execx"
	"github.com/AnirudhGirish/shrike-tui/internal/project"
	"github.com/AnirudhGirish/shrike-tui/internal/schematic"
	"github.com/AnirudhGirish/shrike-tui/internal/serial"
	"github.com/AnirudhGirish/shrike-tui/internal/sim"
	"github.com/AnirudhGirish/shrike-tui/internal/toolchain"
	"github.com/AnirudhGirish/shrike-tui/internal/tools"
	"github.com/AnirudhGirish/shrike-tui/internal/tui/panes"
	"github.com/AnirudhGirish/shrike-tui/internal/tui/theme"
	"github.com/AnirudhGirish/shrike-tui/internal/workflow"
)

type tab int

const (
	tabWorkspace tab = iota
	tabSchematic
	tabWaves
	tabSerial
	tabDoctor
)

var tabNames = []string{"Workspace", "Schematic", "Waveforms", "Serial", "Doctor"}

// Deps are the side-effecting collaborators (fakes in tests).
type Deps struct {
	Cfg        config.Config
	Dir        string
	Runner     execx.Runner
	Resolver   *tools.Resolver
	SerialOpen serial.Opener
	ListPorts  func() ([]boards.Port, error)
	Doctor     func(ctx context.Context) doctor.Report
	Env        func(string) string
	PortPoll   time.Duration                // 0 disables polling
	Splash     bool                         // show the start-up screen
	SaveConfig func(config.Config) error    // nil: settings are not saved
	LookPath   func(string) (string, error) // nil: execx.LookPath
}

// DefaultDeps wires real implementations.
func DefaultDeps(cfg config.Config, dir string) Deps {
	return Deps{
		Cfg: cfg, Dir: dir, Runner: execx.OS{}, Resolver: tools.New(cfg),
		SerialOpen: serial.OSOpener, ListPorts: boards.Detect,
		Doctor: func(ctx context.Context) doctor.Report { return doctor.New(cfg).Run(ctx) },
		Env:    os.Getenv, PortPoll: 3 * time.Second,
		SaveConfig: func(c config.Config) error { return c.Save() },
		Splash:     cfg.UI.Splash != "off",
	}
}

// ---- messages ----

type projectMsg struct {
	p     *project.Project
	files []string
	mods  []project.Module
	util  toolchain.Utilization
	err   error
}

type jobLineMsg struct {
	id   int
	line execx.Line
}

type jobDoneMsg struct {
	id     int
	kind   string
	result any
	err    error
}

type doctorMsg struct{ rep doctor.Report }
type portsMsg struct{ ports []boards.Port }
type pollMsg struct{}
type editorDoneMsg struct{ err error }
type imageMsg struct {
	img  string
	w, h int
	err  error
}
type serialOpenedMsg struct {
	c   *serial.Client
	err error
}
type serialEventMsg struct {
	c *serial.Client
	e serial.Event
}
type serialClosedMsg struct{ c *serial.Client }
type cfgSavedMsg struct{ err error }
type probeMsg struct {
	ok  bool
	err error
}

type job struct {
	ch      <-chan tea.Msg
	id      int
	kind    string
	cancel  context.CancelFunc
	started time.Time
}

// Model is the root Bubble Tea model.
type Model struct {
	deps    Deps
	ctx     context.Context
	cancel  context.CancelFunc
	w, h    int
	tab     tab
	help    bool
	proj    *project.Project
	projErr error
	files   panes.Files
	logs    panes.Logs
	simOut  panes.Logs
	waves   *panes.Waves // pointer: Render fits the time axis, which must outlive View()
	sch     panes.Schematic
	ser     panes.Serial
	serC    *serial.Client
	doc     panes.Doctor
	util    toolchain.Utilization
	ports   []boards.Port
	persist bool
	job     *job
	nextID  int
	quiting bool

	note         *notice // footer notification, see notify
	noteSeq      int
	settingsOpen bool
	setIdx       int
	settingsErr  string
	filtering    bool
	filterIn     textinput.Model
	console      bool // $display panel under the waveforms
	probing      bool
	splashOn     bool
	splashTick   int
	portsScanned bool
	helpScroll   int
	preview      filePreview
	runs         map[string]runInfo // last result of each job kind
	serResume    string             // port whose serial monitor was closed for a board job
}

// New builds the root model.
func New(d Deps) Model {
	ctx, cancel := context.WithCancel(context.Background())
	m := Model{deps: d, ctx: ctx, cancel: cancel, ser: panes.NewSerial(d.Cfg.Board.Baud), doc: panes.NewDoctor(), persist: d.Cfg.Board.Persist}
	m.waves = &panes.Waves{}
	m.filterIn = newFilterInput()
	m.sch.Mode = schematic.RTL
	m.sch.Theme = schematic.Theme(d.Cfg.Schematic.Theme)
	m.sch.Zoom = d.Cfg.Schematic.Zoom
	if m.sch.Zoom == 0 {
		m.sch.Zoom = 2
	}
	m.applyConfig()
	m.splashOn = d.Splash
	return m
}

// Run starts the TUI.
func Run(ctx context.Context, cfg config.Config, dir string) error {
	m := New(DefaultDeps(cfg, dir))
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx))
	final, err := p.Run()
	if fm, ok := final.(Model); ok {
		fm.shutdown()
	}
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		return nil
	}
	return err
}

// Init loads the project, runs doctor and polls ports.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.loadProject(), m.runDoctor(), m.pollPorts()}
	if m.splashOn {
		cmds = append(cmds, splashTick())
	}
	return tea.Batch(cmds...)
}

func (m *Model) shutdown() {
	if m.job != nil {
		m.job.cancel()
	}
	if m.serC != nil {
		m.serC.Close()
		m.serC = nil
	}
	m.cancel()
}

// ---- commands ----

func (m Model) loadProject() tea.Cmd {
	dir := m.deps.Dir
	return func() tea.Msg {
		p, err := project.Find(dir)
		if err != nil {
			return projectMsg{err: err}
		}
		files, _ := p.Files()
		mods, err := p.Modules()
		return projectMsg{p: p, files: files, mods: mods, util: workflow.LastUtilization(p), err: err}
	}
}

func (m Model) runDoctor() tea.Cmd {
	if m.deps.Doctor == nil {
		return nil
	}
	ctx, f := m.ctx, m.deps.Doctor
	return func() tea.Msg { return doctorMsg{f(ctx)} }
}

func (m Model) pollPorts() tea.Cmd {
	if m.deps.ListPorts == nil {
		return nil
	}
	list := m.deps.ListPorts
	return func() tea.Msg {
		ps, _ := list()
		return portsMsg{ps}
	}
}

func listen(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

// startJob runs fn in the background, streaming lines; one job at a time.
func (m *Model) startJob(kind string, fn func(ctx context.Context, sink execx.Sink) (any, error)) tea.Cmd {
	if m.job == nil {
		m.preview = filePreview{} // show the job's output, not a file
	}
	if m.job != nil {
		return m.notify(noteWarn, fmt.Sprintf("busy: %s is still running (x cancels it)", m.job.kind))
	}
	m.nextID++
	id := m.nextID
	ctx, cancel := context.WithCancel(m.ctx)
	ch := make(chan tea.Msg, 512)
	m.job = &job{ch: ch, id: id, kind: kind, cancel: cancel, started: time.Now()}
	go func() {
		defer close(ch)
		sink := func(l execx.Line) {
			select {
			case ch <- jobLineMsg{id, l}:
			case <-ctx.Done():
			}
		}
		res, err := fn(ctx, sink)
		if ctx.Err() != nil && err != nil {
			err = context.Canceled
		}
		ch <- jobDoneMsg{id: id, kind: kind, result: res, err: err}
	}()
	return listen(ch)
}

func (m *Model) needProject() bool {
	if m.proj == nil {
		m.logs.Error("no shrike project here — run `shrike init <name> --board shrike-lite` first")
		m.tab = tabWorkspace
		return false
	}
	return true
}

func (m *Model) simulate() tea.Cmd {
	if !m.needProject() {
		return nil
	}
	opts, err := workflow.SimOptions(m.proj, m.deps.Resolver, "", "")
	if err != nil {
		return m.notify(noteBad, err.Error())
	}
	m.simOut.Clear()
	run := m.deps.Runner
	return m.startJob("simulation", func(ctx context.Context, sink execx.Sink) (any, error) {
		res, err := sim.Run(ctx, run, opts, sink)
		if err != nil {
			return res, err
		}
		if res.VCD == "" {
			return res, nil
		}
		d, err := sim.LoadVCD(res.VCD)
		if err != nil {
			return res, fmt.Errorf("parse %s: %w", filepath.Base(res.VCD), err)
		}
		return simResult{res, d}, nil
	})
}

type simResult struct {
	res *sim.Result
	vcd *sim.VCD
}

func (m *Model) build() tea.Cmd {
	if !m.needProject() {
		return nil
	}
	tp, tt, err := workflow.BuildInputs(m.proj, m.deps.Resolver)
	if err != nil {
		return m.notify(noteBad, err.Error())
	}
	run := m.deps.Runner
	return m.startJob("build", func(ctx context.Context, sink execx.Sink) (any, error) {
		b := &toolchain.Builder{Runner: run, Tools: tt, OnStage: func(e toolchain.Event) {
			if !e.Done {
				sink(execx.Line{Stream: execx.Info, Text: "==> " + e.Stage})
			}
		}}
		return b.Build(ctx, tp, toolchain.Options{}, sink)
	})
}

func (m *Model) flash() tea.Cmd {
	if !m.needProject() {
		return nil
	}
	ad, err := boards.New(m.proj.Manifest.Board, m.deps.Runner, workflow.BoardTools(m.deps.Resolver))
	if err != nil {
		return m.notify(noteBad, err.Error())
	}
	req := boards.FlashRequest{Bitstream: workflow.BitstreamPath(m.proj), Persist: m.persist}
	pick, warn := boards.PickPort(m.ports, ad.Info().ID, m.deps.Cfg.Board.Port)
	if warn != "" {
		m.logs.Append(execx.Line{Stream: execx.Stderr, Text: "warning: " + warn})
	}
	req.Port = pick.Name
	m.releasePort(req.Port)
	return m.startJob("flash", func(ctx context.Context, sink execx.Sink) (any, error) {
		return nil, ad.Flash(ctx, req, sink)
	})
}

func (m *Model) drawSchematic(force bool) tea.Cmd {
	if !m.needProject() {
		return nil
	}
	mod := m.files.SelectedModule()
	if mod == "" {
		return m.notify(noteWarn, "no module selected: pick one in the list on the left")
	}
	srcs, err := m.proj.SourceFiles()
	if err != nil {
		return m.notify(noteBad, err.Error())
	}
	req := schematic.Request{Sources: srcs, Module: mod, Mode: m.sch.Mode, Theme: m.sch.Theme, Zoom: m.sch.Zoom, OutDir: workflow.SchematicDir(m.proj)}
	t := workflow.SchematicTools(m.deps.Resolver)
	run := m.deps.Runner
	m.sch.Module, m.sch.Busy, m.sch.Status = mod, true, ""
	return m.startJob("schematic", func(ctx context.Context, sink execx.Sink) (any, error) {
		if force {
			if key, err := schematic.Key(req); err == nil {
				a := schematic.Paths(req, key)
				os.Remove(a.StyledSVG)
				os.Remove(a.PNG)
			}
		}
		return schematic.Generate(ctx, run, t, req, sink)
	})
}

func (m Model) schematicArea() (int, int) {
	return max(10, m.w-m.schSideW()-2), max(3, m.bodyH()-2)
}

// schSideW sizes the schematic tab's module list to its names, leaving the
// rest of the width to the diagram.
func (m Model) schSideW() int {
	w := 0
	for _, mod := range m.files.Modules {
		w = max(w, len(mod.Name))
	}
	return min(30, max(16, w+8))
}

func (m Model) renderImage() tea.Cmd {
	if m.sch.Art.PNG == "" {
		return nil
	}
	w, h := m.schematicArea()
	png := m.sch.Art.PNG
	chafa := m.deps.Resolver.Path("chafa")
	proto := schematic.ProtoBlocks
	if p, _ := schematic.ParseProtocol(m.deps.Cfg.Schematic.Protocol); p == schematic.ProtoChafa || (p == "" && chafa != "") {
		proto = schematic.ProtoChafa
	}
	// Graphics protocols (kitty/iterm2/sixel) cannot live inside a
	// cell-based layout; the TUI always uses text renderers. `o` opens the
	// vector SVG and `shrike schematic` prints native terminal graphics.
	r := schematic.Renderer{Protocol: proto, Chafa: chafa, Runner: m.deps.Runner}
	ctx := m.ctx
	return func() tea.Msg {
		img, err := r.Render(ctx, png, w, h)
		return imageMsg{img: img, w: w, h: h, err: err}
	}
}

func (m *Model) openSVG() tea.Cmd {
	if m.sch.Art.StyledSVG == "" {
		return m.notify(noteWarn, "no schematic yet: press d to draw one first")
	}
	c := schematic.OpenCmd(m.sch.Art.StyledSVG)
	run := m.deps.Runner
	return func() tea.Msg {
		err := run.Run(context.Background(), c, nil)
		if err != nil {
			return jobLineMsg{id: -1, line: execx.Line{Stream: execx.Stderr, Text: "open: " + err.Error()}}
		}
		return nil
	}
}

func editorCommand(cfg config.Config, env func(string) string, file string) *exec.Cmd {
	return editorCommandAt(cfg, env, file, 0)
}

// editorCommandAt opens file at line (when > 0) in editors whose syntax for
// that is known; others just open the file.
func editorCommandAt(cfg config.Config, env func(string) string, file string, line int) *exec.Cmd {
	ed := cfg.Editor
	for _, k := range []string{"VISUAL", "EDITOR"} {
		if ed == "" {
			ed = env(k)
		}
	}
	if ed == "" {
		ed = "vi"
		if runtime.GOOS == "windows" {
			ed = "notepad"
		}
	}
	parts := strings.Fields(ed)
	if parts[0] == "code" || strings.HasSuffix(parts[0], "/code") {
		hasWait := false
		for _, p := range parts {
			hasWait = hasWait || p == "--wait" || p == "-w"
		}
		if !hasWait {
			parts = append(parts, "--wait")
		}
	}
	if line > 0 {
		switch strings.TrimSuffix(filepath.Base(parts[0]), ".exe") {
		case "vi", "vim", "nvim", "nano", "emacs", "micro", "hx", "kak", "mg", "joe":
			return exec.Command(parts[0], append(parts[1:], fmt.Sprintf("+%d", line), file)...)
		case "code", "code-insiders", "cursor", "codium":
			return exec.Command(parts[0], append(parts[1:], "--goto", fmt.Sprintf("%s:%d", file, line))...)
		case "subl", "zed":
			return exec.Command(parts[0], append(parts[1:], fmt.Sprintf("%s:%d", file, line))...)
		}
	}
	return exec.Command(parts[0], append(parts[1:], file)...)
}

func (m *Model) edit() tea.Cmd {
	if !m.needProject() {
		return nil
	}
	rel := m.files.SelectedFile()
	file := filepath.Join(m.proj.Dir, rel)
	line := 0
	if m.tab == tabSchematic || (m.tab == tabWorkspace && m.files.Focus == 1) {
		if f := m.files.SelectedModuleFile(); f != "" {
			file, line = f, m.files.SelectedModuleLine()
		}
	}
	if rel == "" && file == m.proj.Dir {
		return nil
	}
	env := m.deps.Env
	if env == nil {
		env = os.Getenv
	}
	return tea.ExecProcess(editorCommandAt(m.deps.Cfg, env, file, line), func(err error) tea.Msg { return editorDoneMsg{err} })
}

func (m *Model) toggleSerial() tea.Cmd {
	if m.serC != nil {
		m.serC.Close()
		m.serC = nil
		m.ser.Connected = false
		m.ser.Status = "disconnected"
		return nil
	}
	board := m.deps.Cfg.Board.Default
	if m.proj != nil {
		board = m.proj.Manifest.Board
	}
	b, err := boards.Get(board)
	if err != nil {
		m.ser.Status = err.Error()
		return nil
	}
	pick, warn := boards.PickPort(m.ports, b.ID, m.deps.Cfg.Board.Port)
	if pick.Name == "" {
		m.ser.Status = warn
		return nil
	}
	m.ser.Port, m.ser.Status = pick.Name, "connecting…"
	open, baud, ctx := m.deps.SerialOpen, m.ser.Baud(), m.ctx
	return func() tea.Msg {
		c, err := serial.Open(ctx, open, pick.Name, baud)
		return serialOpenedMsg{c, err}
	}
}

func listenSerial(c *serial.Client) tea.Cmd {
	return func() tea.Msg {
		e, ok := <-c.Events()
		if !ok {
			return serialClosedMsg{c}
		}
		return serialEventMsg{c, e}
	}
}

func (m *Model) installFirmware() tea.Cmd {
	board := m.deps.Cfg.Board.Default
	if m.proj != nil {
		board = m.proj.Manifest.Board
	}
	ad, err := boards.New(board, m.deps.Runner, workflow.BoardTools(m.deps.Resolver))
	if err != nil {
		m.doc.Msg = theme.Bad.Render(err.Error())
		return nil
	}
	port := ""
	if p, _ := boards.PickPort(m.ports, ad.Info().ID, m.deps.Cfg.Board.Port); p.Name != "" {
		port = p.Name
		m.releasePort(port)
		m.serResume = "" // the board reboots into its bootloader: nothing to reconnect to
	}
	m.tab = tabWorkspace
	return m.startJob("firmware", func(ctx context.Context, sink execx.Sink) (any, error) {
		client := &http.Client{Timeout: 5 * time.Minute}
		sink(execx.Line{Stream: execx.Info, Text: "fetching " + boards.ReleasesURL})
		rel, err := boards.FetchRelease(ctx, client, boards.ReleasesURL)
		if err != nil {
			return nil, err
		}
		asset, err := rel.FirmwareAsset(ad.Info())
		if err != nil {
			return nil, err
		}
		cache, err := config.CacheDir()
		if err != nil {
			return nil, err
		}
		sink(execx.Line{Stream: execx.Info, Text: "downloading " + asset.Name + " (" + rel.Tag + ")"})
		file, err := boards.Download(ctx, client, asset, filepath.Join(cache, "firmware", rel.Tag))
		if err != nil {
			return nil, err
		}
		return nil, ad.InstallFirmware(ctx, file, port, sink)
	})
}

func (m *Model) probeBoard() tea.Cmd {
	board := m.deps.Cfg.Board.Default
	if m.proj != nil {
		board = m.proj.Manifest.Board
	}
	ad, err := boards.New(board, m.deps.Runner, workflow.BoardTools(m.deps.Resolver))
	if err != nil {
		return nil
	}
	pick, warn := boards.PickPort(m.ports, ad.Info().ID, m.deps.Cfg.Board.Port)
	if pick.Name == "" {
		if warn == "" {
			warn = "no " + ad.Info().Name + " detected: plug it in over USB-C"
		}
		m.doc.Msg = theme.Warn.Render(warn)
		return m.notify(noteWarn, warn)
	}
	if m.probing {
		return nil
	}
	m.probing = true
	m.releasePort(pick.Name)
	ctx := m.ctx
	m.doc.Msg = theme.Label.Render("probing " + filepath.Base(pick.Name) + "…")
	return func() tea.Msg {
		ok, err := ad.Probe(ctx, pick.Name)
		return probeMsg{ok, err}
	}
}

func (m *Model) saveGoConfigure(path string) tea.Cmd {
	cfg := m.deps.Cfg
	return func() tea.Msg {
		found := config.ProbeRoot(path)
		if found.Yosys == "" && found.EDAPlacer == "" {
			return cfgSavedMsg{fmt.Errorf("no Go Configure binaries found under %s", path)}
		}
		cfg.GoConfigure.Root = path
		return cfgSavedMsg{cfg.Save()}
	}
}

// ---- update ----

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return m.update(msg)
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case splashTickMsg:
		if !m.splashOn {
			return m, nil
		}
		m.splashTick++ // keeps animating until Enter
		return m, splashTick()

	case previewMsg:
		m.applyPreview(msg)
		return m, nil

	case noticeExpiredMsg:
		if m.note != nil && m.note.seq == msg.seq {
			m.note = nil
		}
		return m, nil

	case settingsSavedMsg:
		m.settingsErr = ""
		if msg.err != nil {
			m.settingsErr = msg.err.Error()
		}
		return m, nil

	case viewerDoneMsg:
		if msg.err != nil && msg.quick {
			return m, m.notify(noteBad, msg.name+" could not open the waveform: "+msg.err.Error())
		}
		return m, nil

	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		if m.sch.Art.PNG != "" {
			return m, m.renderImage()
		}
		return m, nil

	case projectMsg:
		m.projErr = msg.err
		if msg.p != nil {
			m.proj = msg.p
			m.files.Set(msg.files, msg.mods, msg.p.Manifest.Top)
			if msg.util.Known() && !m.util.Known() {
				m.util = msg.util
			}
		} else if msg.err != nil && m.logs.Len() == 0 {
			m.logs.Info("no shrike.toml found in " + m.deps.Dir + " — run `shrike init <name>` to create a project")
		}
		return m, nil

	case doctorMsg:
		r := msg.rep
		m.doc.Report, m.doc.Running = &r, false
		return m, nil

	case portsMsg:
		m.ports, m.portsScanned = msg.ports, true
		if m.deps.PortPoll > 0 {
			return m, tea.Tick(m.deps.PortPoll, func(time.Time) tea.Msg { return pollMsg{} })
		}
		return m, nil

	case pollMsg:
		return m, m.pollPorts()

	case jobLineMsg:
		target := &m.logs
		if m.job != nil && m.job.id == msg.id && m.job.kind == "simulation" && msg.line.Stream == execx.Stdout {
			target = &m.simOut
		}
		target.Append(msg.line)
		if m.job != nil && m.job.id == msg.id {
			return m, listen(m.job.ch) // keep draining this job's stream
		}
		return m, nil

	case jobDoneMsg:
		return m.finishJob(msg)

	case imageMsg:
		if msg.err != nil {
			m.sch.Status = theme.Bad.Render(msg.err.Error())
		} else {
			m.sch.Image, m.sch.ImgW, m.sch.ImgH = msg.img, msg.w, msg.h
		}
		return m, nil

	case editorDoneMsg:
		if msg.err != nil {
			m.logs.Error("editor: " + msg.err.Error())
		}
		cmds := []tea.Cmd{m.loadProject()}
		if m.tab == tabSchematic && m.sch.Art.StyledSVG != "" {
			cmds = append(cmds, func() tea.Msg { return redrawMsg{} })
		}
		return m, tea.Batch(cmds...)

	case redrawMsg:
		return m, m.drawSchematic(false)

	case serialOpenedMsg:
		if msg.err != nil {
			m.ser.Status = theme.Bad.Render("open failed: " + msg.err.Error())
			return m, nil
		}
		m.serC, m.ser.Connected, m.ser.Status = msg.c, true, ""
		return m, listenSerial(msg.c)

	case serialEventMsg:
		if msg.c != m.serC {
			return m, nil
		}
		if msg.e.Err != nil {
			m.ser.Status = theme.Bad.Render("serial error: " + msg.e.Err.Error())
		} else {
			m.ser.Add(msg.e.Line)
		}
		return m, listenSerial(msg.c)

	case serialClosedMsg:
		if msg.c == m.serC {
			m.serC, m.ser.Connected = nil, false
		}
		return m, nil

	case cfgSavedMsg:
		if msg.err != nil {
			m.doc.Msg = theme.Bad.Render(msg.err.Error())
			return m, nil
		}
		m.doc.Msg = theme.Good.Render("saved Go Configure path; re-checking…")
		cfg, _ := config.Load()
		m.deps.Cfg = cfg
		m.deps.Resolver = tools.New(cfg)
		m.deps.Doctor = func(ctx context.Context) doctor.Report { return doctor.New(cfg).Run(ctx) }
		m.doc.Running = true
		return m, m.runDoctor()

	case probeMsg:
		m.probing = false
		var note tea.Cmd
		switch {
		case msg.err != nil:
			m.doc.Msg = theme.Bad.Render("probe failed: " + msg.err.Error())
			note = m.toast(noteBad, "probe failed: "+msg.err.Error())
		case msg.ok:
			m.doc.Msg = theme.Good.Render("✓ MicroPython and the shrike module are on the board: ready to flash")
			note = m.toast(noteGood, "board ready: MicroPython and the shrike module answered")
		default:
			m.doc.Msg = theme.Warn.Render("MicroPython answered, but `import shrike` failed. Press w to install the Shrike firmware.")
			note = m.toast(noteWarn, "the shrike module is missing: press w to install the firmware")
		}
		return m, tea.Batch(note, m.resumeSerial())

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

type redrawMsg struct{}

func (m Model) finishJob(msg jobDoneMsg) (tea.Model, tea.Cmd) {
	if m.job == nil || m.job.id != msg.id {
		return m, nil
	}
	elapsed := time.Since(m.job.started).Round(100 * time.Millisecond)
	m.job = nil
	if !errors.Is(msg.err, context.Canceled) {
		m.recordRun(msg)
	}
	var cmd tea.Cmd
	if errors.Is(msg.err, context.Canceled) {
		m.logs.Info(fmt.Sprintf("%s cancelled", msg.kind))
		if msg.kind == "schematic" {
			m.sch.Busy = false
		}
		return m, nil
	}
	switch msg.kind {
	case "simulation":
		if sr, ok := msg.result.(simResult); ok {
			m.waves.Load(sr.res.VCD, sr.vcd)
			if !sr.res.Passed {
				msg.err = errors.New("testbench reported FAIL/ERROR")
			}
			if msg.err == nil {
				m.tab = tabWaves
			}
		}
	case "build":
		if r, ok := msg.result.(*toolchain.Result); ok && r != nil && r.Utilization.Known() {
			m.util = r.Utilization
		}
	case "schematic":
		m.sch.Busy = false
		if a, ok := msg.result.(schematic.Artifacts); ok && msg.err == nil {
			m.sch.Art, m.sch.Image, m.sch.Scroll, m.sch.ScrollX = a, "", 0, 0
			if txt, err := schematic.Describe(a.JSON, m.sch.Module); err == nil {
				m.sch.Text = txt
			} else {
				m.sch.Text = ""
				m.logs.Error("schematic text: " + err.Error())
			}
			if dg, err := schematic.Diagram(a.JSON, m.sch.Module); err == nil {
				m.sch.Diagram = dg
			} else {
				m.sch.Diagram = err.Error()
			}
			if a.PNG == "" {
				m.sch.Status = theme.Warn.Render("SVG generated but no rasterizer (resvg/rsvg-convert) found — press o to view it\n" + a.StyledSVG)
			}
			cmd = m.renderImage()
		} else if msg.err != nil {
			m.sch.Status = theme.Bad.Render(msg.err.Error())
		}
	case "flash":
		if msg.err == nil {
			cmd = m.pollPorts()
		}
		cmd = tea.Batch(cmd, m.resumeSerial())
	}
	var note tea.Cmd
	if msg.err != nil {
		note = m.notify(noteBad, fmt.Sprintf("%s failed after %s: %v", msg.kind, elapsed, msg.err))
	} else {
		m.logs.Append(execx.Line{Stream: execx.Stdout, Text: fmt.Sprintf("✓ %s done in %s", msg.kind, elapsed)})
		if msg.kind != "schematic" {
			note = m.toast(noteGood, fmt.Sprintf("%s done in %s", msg.kind, elapsed))
		}
	}
	cmd = tea.Batch(cmd, note)
	return m, cmd
}

func (m Model) handleKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	if m.splashOn && m.w >= minW && m.h >= minH {
		switch key {
		case "ctrl+c", "q":
			m.splashOn = false // and quit below
		case "enter", " ":
			if m.splashReady() {
				m.splashOn = false
			}
			return m, nil
		default:
			return m, nil
		}
	}
	m.splashOn = false // a terminal too small for the screen goes straight in

	// modal inputs first
	if m.tab == tabSerial && m.ser.Input.Focused() {
		switch key {
		case "esc":
			m.ser.Input.Blur()
			return m, nil
		case "ctrl+c":
			if m.serC != nil {
				m.serC.Interrupt()
			}
			return m, nil
		case "enter":
			if m.serC != nil {
				if err := m.serC.SendLine(m.ser.Input.Value()); err != nil {
					m.ser.Status = theme.Bad.Render(err.Error())
				}
			} else {
				m.ser.Status = "not connected — press esc then c"
			}
			m.ser.Input.SetValue("")
			return m, nil
		}
		var cmd tea.Cmd
		m.ser.Input, cmd = m.ser.Input.Update(k)
		return m, cmd
	}
	if m.tab == tabDoctor && m.doc.Editing {
		switch key {
		case "esc":
			m.doc.Editing = false
			m.doc.Input.Blur()
			return m, nil
		case "enter":
			m.doc.Editing = false
			m.doc.Input.Blur()
			return m, m.saveGoConfigure(strings.TrimSpace(m.doc.Input.Value()))
		}
		var cmd tea.Cmd
		m.doc.Input, cmd = m.doc.Input.Update(k)
		return m, cmd
	}
	if m.tab == tabDoctor && m.doc.Confirm != "" {
		m.doc.Confirm = ""
		if key == "y" || key == "Y" {
			return m, m.installFirmware()
		}
		m.doc.Msg = theme.Label.Render("cancelled")
		return m, nil
	}
	if m.help {
		switch key {
		case "?", "esc", "q":
			m.help, m.helpScroll = false, 0
		case "j", "down":
			m.helpScroll = min(m.helpScroll+1, 40)
		case "k", "up":
			m.helpScroll = max(0, m.helpScroll-1)
		}
		return m, nil
	}
	if m.settingsOpen {
		return m.settingsKey(key)
	}
	if m.filtering {
		return m.filterKey(k)
	}

	switch key {
	case "ctrl+c", "q":
		m.shutdown()
		m.quiting = true
		return m, tea.Quit
	case "?":
		m.help = true
		return m, nil
	case ",":
		m.settingsOpen, m.settingsErr = true, ""
		return m, nil
	case "1", "2", "3", "4", "5":
		m.tab = tab(key[0] - '1')
		return m, nil
	case "x", "esc":
		if m.job != nil {
			m.logs.Info("cancelling " + m.job.kind + "…")
			m.job.cancel()
			return m, nil
		}
		if key == "x" {
			return m, nil
		}
		// esc with no job: let the tab use it (close a preview, …)
	case "e":
		return m, m.edit()
	case "s":
		return m, m.simulate()
	case "b":
		return m, m.build()
	case "f":
		return m, m.flash()
	case "P":
		m.persist = !m.persist
		if m.persist {
			return m, m.notify(noteInfo, "flash will also write main.py, so the board reloads the bitstream at power-up")
		}
		return m, m.notify(noteInfo, "flash will load the bitstream into SRAM only (gone at power-off)")
	case "o":
		return m, m.openSVG()
	case "d":
		if m.tab == tabWorkspace {
			m.tab = tabSchematic
		}
		return m, m.drawSchematic(false)
	}

	switch m.tab {
	case tabWorkspace:
		f := &m.files
		switch key {
		case "tab", "shift+tab":
			f.Focus = 1 - f.Focus
			return m, m.followPreview()
		case "up", "k", "down", "j":
			n := map[string]int{"up": -1, "k": -1, "down": 1, "j": 1}[key]
			// The lists are stacked: moving past the end of one goes to
			// the other.
			switch {
			case f.Focus == 0 && n > 0 && f.FileIdx >= len(f.Files)-1 && len(f.Modules) > 0:
				f.Focus = 1
			case f.Focus == 1 && n < 0 && f.ModIdx == 0:
				f.Focus = 0
			default:
				f.Move(n)
			}
			return m, m.followPreview()
		case "right", "l", " ":
			if f.Focus == 1 {
				if key == " " {
					f.ToggleModule()
				} else {
					f.SetModuleOpen(true)
				}
			} else {
				return m, m.openPreview()
			}
		case "left", "h":
			if f.Focus == 1 {
				f.SetModuleOpen(false)
			} else if m.preview.path != "" {
				m.preview = filePreview{}
			}
		case "enter":
			if f.Focus == 1 {
				f.ToggleModule()
				return m, nil
			}
			return m, m.edit()
		case "v":
			if m.preview.path != "" {
				m.preview = filePreview{}
				return m, nil
			}
			return m, m.openPreview()
		case "esc":
			m.preview = filePreview{}
		case "pgup", "K":
			if m.preview.path != "" {
				m.preview.scroll = max(0, m.preview.scroll-max(1, m.bodyH()/2))
			} else {
				m.logs.Scroll(10)
			}
		case "pgdown", "J":
			if m.preview.path != "" {
				m.preview.scroll = min(max(0, len(m.preview.lines)-3), m.preview.scroll+max(1, m.bodyH()/2))
			} else {
				m.logs.Scroll(-10)
			}
		case "c":
			m.logs.Clear()
		}
	case tabSchematic:
		switch key {
		case "up", "k":
			m.files.MoveModule(-1)
		case "down", "j":
			m.files.MoveModule(1)
		case "enter":
			return m, m.drawSchematic(false)
		case "v":
			m.sch.ToggleMode()
			return m, m.drawSchematic(false)
		case "t":
			m.sch.CycleView()
		case "L", "shift+right":
			m.sch.ScrollXBy(max(4, (m.w-32)/2))
		case "H", "shift+left":
			m.sch.ScrollXBy(-max(4, (m.w-32)/2))
		case "pgdown", "J", "ctrl+d":
			m.sch.ScrollBy(max(1, m.bodyH()/2))
		case "pgup", "K", "ctrl+u":
			m.sch.ScrollBy(-max(1, m.bodyH()/2))
		case "+", "=":
			m.sch.ZoomBy(1.5)
			return m, m.drawSchematic(false)
		case "-", "_":
			m.sch.ZoomBy(1 / 1.5)
			return m, m.drawSchematic(false)
		case "r":
			return m, m.drawSchematic(true)
		}
	case tabWaves:
		w := m.waves
		if w.VCD == nil && key != "pgup" && key != "pgdown" {
			if strings.ContainsAny(key, "hjklHL[]{}+-0rmMuCagz/'\"") && len(key) == 1 {
				return m, m.notify(noteWarn, "no waveform yet: press s to simulate")
			}
			return m, nil
		}
		switch key {
		case "left", "h":
			w.MoveCursor(-1)
		case "right", "l":
			w.MoveCursor(1)
		case "shift+left":
			w.MoveCursor(-max(1, w.View.Cols/8))
		case "shift+right":
			w.MoveCursor(max(1, w.View.Cols/8))
		case "H":
			w.Pan(-1)
		case "L":
			w.Pan(1)
		case "home", "^":
			w.Home()
		case "end", "$":
			w.End()
		case "up", "k":
			w.MoveSignal(-1)
		case "down", "j":
			w.MoveSignal(1)
		case "+", "=":
			w.Zoom(true)
		case "-", "_":
			w.Zoom(false)
		case "0":
			w.Fit()
		case "]", "[":
			dir := map[string]int{"]": 1, "[": -1}[key]
			if !w.JumpChange(dir) {
				return m, m.notify(noteWarn, noChangeMsg(w.Selected(), dir))
			}
		case "}", "{":
			dir := map[string]int{"}": 1, "{": -1}[key]
			if w.JumpAny(dir) == nil {
				return m, m.notify(noteWarn, map[int]string{1: "no signal changes after the cursor", -1: "no signal changes before the cursor"}[dir])
			}
		case "m":
			mk, added, ok := w.AddMarker()
			switch {
			case !ok:
				return m, m.notify(noteWarn, "all 26 markers are in use: u removes the last, M the nearest, C all")
			case !added:
				return m, m.notify(noteInfo, fmt.Sprintf("marker %c is already here", mk.Label))
			case len(w.Markers) == 1:
				return m, m.notify(noteInfo, "marker A set. Move and press m again for B: the gaps show under the waves")
			}
		case "'", "\"":
			dir := map[string]int{"'": 1, "\"": -1}[key]
			if len(w.Markers) == 0 {
				return m, m.notify(noteWarn, "no markers yet: press m to put one at the cursor")
			}
			if _, ok := w.JumpMarker(dir); !ok {
				return m, m.notify(noteInfo, map[int]string{1: "no marker after the cursor", -1: "no marker before the cursor"}[dir])
			}
		case "u":
			if mk, ok := w.RemoveLastMarker(); ok {
				return m, m.toast(noteInfo, fmt.Sprintf("removed marker %c (the last one placed)", mk.Label))
			}
			return m, m.notify(noteWarn, "no markers to remove")
		case "M":
			if mk, ok := w.RemoveNearestMarker(); ok {
				return m, m.toast(noteInfo, fmt.Sprintf("removed marker %c (the nearest to the cursor)", mk.Label))
			}
			return m, m.notify(noteWarn, "no markers to remove")
		case "C":
			if n := w.ClearMarkers(); n > 0 {
				return m, m.toast(noteInfo, fmt.Sprintf("removed all %d markers", n))
			}
		case "r":
			w.CycleRadix()
		case "a":
			w.ToggleAll()
		case "z":
			m.console = !m.console
		case "/":
			m.filtering = true
			m.filterIn.SetValue(w.Filter)
			m.filterIn.CursorEnd()
			return m, m.filterIn.Focus()
		case "g":
			return m, m.openVCD()
		case "pgup":
			m.simOut.Scroll(5)
		case "pgdown":
			m.simOut.Scroll(-5)
		}
	case tabSerial:
		switch key {
		case "c":
			return m, m.toggleSerial()
		case "[":
			m.ser.CycleBaud(-1)
		case "]":
			m.ser.CycleBaud(1)
		case "i", "enter":
			return m, m.ser.Input.Focus()
		case "C":
			m.ser.Lines = nil
		}
	case tabDoctor:
		switch key {
		case "r":
			m.doc.Running, m.doc.Report = true, nil
			return m, m.runDoctor()
		case "g":
			m.doc.Editing = true
			m.doc.Input.SetValue(m.deps.Cfg.GoConfigure.Root)
			return m, m.doc.Input.Focus()
		case "w":
			m.doc.Confirm = "Install latest MicroPython firmware?"
		case "p":
			return m, m.probeBoard()
		}
	}
	return m, nil
}

// ---- view ----

func (m Model) bodyH() int { return max(3, m.h-3) }

// The smallest terminal the layout is designed for; below it a notice asks
// for a larger window instead of drawing a broken screen.
const minW, minH = 60, 16

// View implements tea.Model.
func (m Model) View() string {
	if m.quiting {
		return ""
	}
	if m.w == 0 {
		return "loading…"
	}
	if m.splashOn && m.w >= minW && m.h >= minH {
		return m.splashView()
	}
	if m.w < minW || m.h < minH {
		msg := fmt.Sprintf("shrike-tui needs at least %d×%d.\nThis terminal is %d×%d: please make it larger.\n\nq quits", minW, minH, m.w, m.h)
		return lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, lipgloss.NewStyle().Width(max(1, m.w)).Align(lipgloss.Center).Render(msg))
	}
	if m.help {
		return m.statusBar() + "\n" + m.tabBar() + "\n" + helpView(m.tab, m.w, m.bodyH(), m.helpScroll) + "\n" + m.footer()
	}
	if m.settingsOpen {
		return m.statusBar() + "\n" + m.tabBar() + "\n" + m.settingsView(m.w, m.bodyH()) + "\n" + m.footer()
	}
	var body string
	switch m.tab {
	case tabWorkspace:
		body = m.workspaceView()
	case tabSchematic:
		body = m.schematicView()
	case tabWaves:
		body = m.wavesView()
	case tabSerial:
		body = theme.Box(m.ser.Header(), m.ser.Body(m.bodyH()-2), m.w, m.bodyH(), true)
	case tabDoctor:
		board := "–"
		if b, err := boards.Get(m.boardID()); err == nil {
			board = b.Name
		}
		rw := min(52, max(36, m.w*2/5))
		body = lipgloss.JoinHorizontal(lipgloss.Top,
			theme.Box("Doctor · dependencies", m.doc.Checklist(), m.w-rw, m.bodyH(), false),
			theme.Box("Setup", m.doc.Wizard(board, rw-2), rw, m.bodyH(), true))
	}
	return m.statusBar() + "\n" + m.tabBar() + "\n" + body + "\n" + m.footer()
}

func (m Model) boardID() string {
	if m.proj != nil {
		return m.proj.Manifest.Board
	}
	return m.deps.Cfg.Board.Default
}

func (m Model) statusBar() string {
	b, _ := boards.Get(m.boardID())
	pill := theme.PillOff.Render(b.Name + " ○ not connected")
	if p, _ := boards.PickPort(m.ports, b.ID, m.deps.Cfg.Board.Port); p.Name != "" && p.Board != "" {
		pill = theme.Pill.Render(b.Name + " ● " + filepath.Base(p.Name))
	}
	top := "–"
	if m.proj != nil {
		top = m.proj.Manifest.Top
	}
	left := theme.Title.Render("shrike-tui") + " " + pill + " " + theme.Label.Render("top ") + theme.Text.Render(top)
	u := m.util
	k := u.Known()
	bw := 8
	if m.w < 120 {
		bw = 4
	}
	gauges := theme.Gauge("LUT", u.LUT, u.LUTCapacity(), bw, "", k) + "  " +
		theme.Gauge("DFF", u.DFF, u.DFFCapacity(), bw, "", k) + "  " +
		theme.Gauge("BRAM", u.BRAMBits/1024, toolchain.CapBRAMBits/1024, bw, "kb", k)
	gap := m.w - lipgloss.Width(left) - lipgloss.Width(gauges)
	if gap < 1 {
		return theme.Fit(left+" "+gauges, m.w, 1)
	}
	return left + strings.Repeat(" ", gap) + gauges
}

func (m Model) tabBar() string {
	var parts []string
	for i, n := range tabNames {
		label := fmt.Sprintf("%d %s", i+1, n)
		if tab(i) == m.tab {
			parts = append(parts, theme.TabActive.Render(label))
		} else {
			parts = append(parts, theme.TabIdle.Render(label))
		}
	}
	return theme.Fit(strings.Join(parts, " "), m.w, 1)
}

func (m Model) footer() string {
	var s string
	if m.job != nil {
		s = theme.Warn.Render(fmt.Sprintf("⟳ %s %s", m.job.kind, time.Since(m.job.started).Round(time.Second))) + theme.Label.Render("  x cancel  ")
	}
	switch {
	case m.filtering:
		s += m.filterIn.View() + theme.Label.Render("   enter keep · esc clear")
	case m.note != nil:
		s += m.note.render()
	default:
		s += theme.Label.Render(strings.Join(m.hints(), " · "))
	}
	if m.w > 0 && m.w < 100 {
		s = theme.Warn.Render(fmt.Sprintf("terminal %dx%d < 100x30 · ", m.w, m.h)) + s
	}
	return theme.Fit(s, m.w, 1)
}

// hints are the footer's key reminders for the current tab, most useful
// first (the line is cut at the terminal width).
func (m Model) hints() []string {
	switch {
	case m.settingsOpen:
		return []string{"j/k choose", "enter or h/l change", "esc close"}
	case m.help:
		return []string{"? or esc close"}
	}
	switch m.tab {
	case tabWaves:
		if m.waves.VCD == nil {
			return []string{"s simulate", ", settings", "? help", "q quit"}
		}
		return []string{"h/l cursor", "[ ] change", "{ } any", "j/k signal", "+/- zoom", "m marker", "' \" markers", "/ filter", "z output", ", settings", "? help"}
	case tabSchematic:
		return []string{"d draw", "t diagram/text/picture", "v rtl/synth", "HJKL scroll", "o open svg", ", settings", "? help", "q quit"}
	case tabSerial:
		return []string{"c connect", "i type", "[ ] baud", "C clear", ", settings", "? help", "q quit"}
	case tabDoctor:
		return []string{"r re-check", "g Go Configure path", "w firmware", "p probe", ", settings", "? help", "q quit"}
	}
	if m.preview.path != "" {
		return []string{"j/k next file", "J/K scroll", "e edit", "v close preview", "s sim", "b build", "f flash", ", settings", "? help"}
	}
	if m.files.Focus == 1 {
		return []string{"j/k move", "enter details", "v view source", "e edit", "tab files", "s sim", "d schematic", "b build", "f flash", "? help"}
	}
	return []string{"j/k move", "enter edit", "v preview", "tab modules", "s sim", "d schematic", "b build", "f flash", ", settings", "? help"}
}

func (m Model) workspaceView() string {
	h := m.bodyH()
	sideW := min(36, max(24, m.w/4))
	fileH := h / 2
	modH := h - fileH
	side := lipgloss.JoinVertical(lipgloss.Left,
		theme.Box("Files", m.files.FileList(fileH-2, m.files.Focus == 0), sideW, fileH, m.files.Focus == 0),
		theme.Box("Modules  (enter opens)", m.files.ModuleList(modH-2, m.files.Focus == 1), sideW, modH, m.files.Focus == 1),
	)
	rightW := m.w - sideW
	actH := 6
	outH := h - actH
	title := "Output"
	if m.projErr != nil && m.proj == nil {
		title = "Output · no project"
	}
	persist := theme.Label.Render("off")
	if m.persist {
		persist = theme.Good.Render("on")
	}
	bit := theme.Label.Render("not built")
	if m.proj != nil {
		if _, err := os.Stat(workflow.BitstreamPath(m.proj)); err == nil {
			bit = theme.Good.Render("FPGA_bitstream_MCU.bin ✓")
		}
	}
	actions := theme.Key.Render("s") + theme.Text.Render(" simulate   ") + theme.Key.Render("d") + theme.Text.Render(" schematic   ") +
		theme.Key.Render("b") + theme.Text.Render(" build   ") + theme.Key.Render("f") + theme.Text.Render(" flash   ") +
		theme.Key.Render("e") + theme.Text.Render(" edit   ") + theme.Key.Render("P") + theme.Text.Render(" persist: ") + persist + "\n" +
		theme.Label.Render("bitstream: ") + bit + theme.Label.Render("   SRAM only — OTP is never written") + "\n" +
		m.lastRunsLine()
	right := lipgloss.JoinVertical(lipgloss.Left,
		m.outputBox(title, rightW, outH),
		theme.Box("Quick actions", actions, rightW, actH, false),
	)
	return lipgloss.JoinHorizontal(lipgloss.Top, side, right)
}

func (m Model) schematicView() string {
	h := m.bodyH()
	sideW := m.schSideW()
	side := theme.Box("Modules", m.files.ModuleList(h-2, true), sideW, h, false) // the list j/k moves here
	main := theme.Box(m.sch.Header(), m.sch.Body(m.w-sideW-2, h-2), m.w-sideW, h, true)
	return lipgloss.JoinHorizontal(lipgloss.Top, side, main)
}

func (m Model) wavesView() string {
	h := m.bodyH()
	title := "Waveforms"
	if m.waves.Path != "" {
		title += " · " + filepath.Base(m.waves.Path)
	}
	if !m.console {
		return theme.Box(title, m.waves.Render(m.w-2, h-2), m.w, h, true)
	}
	// The output box takes what its text needs (at least 4 rows, at most a
	// quarter of the screen; it scrolls); the waveforms get the rest.
	conH := min(max(4, m.simOut.Len()+2), max(4, h/4))
	waveH := h - conH
	return lipgloss.JoinVertical(lipgloss.Left,
		theme.Box(title, m.waves.Render(m.w-2, waveH-2), m.w, waveH, true),
		theme.Box("$display output  (z hides)", m.simOut.View(conH-2), m.w, conH, false),
	)
}

// noChangeMsg explains why [ or ] did not move.
func noChangeMsg(s *sim.Signal, dir int) string {
	if s == nil {
		return "select a signal with j/k first"
	}
	name := s.Name
	if i := strings.IndexByte(name, ' '); i > 0 {
		name = name[:i]
	}
	if s.Transitions() == 0 {
		return name + " never changes. Pick another signal with j/k, or press } to jump to the next change on any signal"
	}
	if dir > 0 {
		return "no later change on " + name + ": press [ to go back, or Home for the start"
	}
	return "no earlier change on " + name
}

// outputView is the Workspace log, or a short guide while it is empty.
func (m Model) outputView(h int) string {
	if m.logs.Len() > 0 || m.proj == nil {
		return m.logs.View(h)
	}
	k, t, l := theme.Key.Render, theme.Text.Render, theme.Label.Render
	return strings.Join([]string{
		t("Ready. A good order for a new design:"),
		"",
		"  " + k("s") + t("  simulate the testbench, then read the waveforms (tab 3)"),
		"  " + k("d") + t("  draw the circuit yosys made from your Verilog (tab 2)"),
		"  " + k("b") + t("  build the SRAM bitstream and see how much of the FPGA it uses"),
		"  " + k("f") + t("  flash it to the board (volatile: gone at power-off)"),
		"",
		l("e edits the selected file · , opens settings · ? lists every key"),
	}, "\n")
}

// releasePort closes the TUI's own serial monitor if it holds port, so that
// mpremote can open it, and remembers to reconnect afterwards.
func (m *Model) releasePort(port string) {
	if m.serC == nil || m.ser.Port != port {
		return
	}
	m.logs.Info("closing the serial monitor so mpremote can use " + port)
	m.serC.Close()
	m.serC, m.ser.Connected = nil, false
	m.ser.Status = "paused while the board is busy"
	m.serResume = port
}

// resumeSerial reconnects a monitor closed by releasePort.
func (m *Model) resumeSerial() tea.Cmd {
	port := m.serResume
	m.serResume = ""
	if port == "" || m.serC != nil {
		return nil
	}
	m.ser.Port, m.ser.Status = port, "reconnecting…"
	open, baud, ctx := m.deps.SerialOpen, m.ser.Baud(), m.ctx
	return func() tea.Msg {
		time.Sleep(500 * time.Millisecond) // let mpremote let go of the port
		c, err := serial.Open(ctx, open, port, baud)
		return serialOpenedMsg{c, err}
	}
}
