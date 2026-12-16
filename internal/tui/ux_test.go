package tui

import (
	"errors"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
	"time"

	"github.com/AnirudhGirish/shrike-tui/internal/config"
	"github.com/AnirudhGirish/shrike-tui/internal/sim"
)

func init() { noticeFor = time.Millisecond } // the test pump runs timers to completion

func simulated(t *testing.T, template string) Model {
	t.Helper()
	m, _, _ := newTestModel(t, template)
	m = update(t, m, key("s"))
	if m.tab != tabWaves || m.waves.VCD == nil {
		t.Fatalf("simulation did not open the waveforms: %s", m.logs.Plain())
	}
	_ = m.View() // the real program renders after every message; this lays out the time axis
	return m
}

func TestWavesDefaultSelectionChanges(t *testing.T) {
	m := simulated(t, "blink")
	if s := m.waves.Selected(); s == nil || s.Transitions() == 0 {
		t.Fatalf("selected %v: want a signal that changes", s)
	}
}

const testVCD = `$timescale 1ns $end
$scope module tb $end
$var wire 1 ! en $end
$var wire 1 " clk $end
$upscope $end
$enddefinitions $end
#0
1!
0"
#10
1"
#20
0"
#30
1"
#40
`

func TestWavesJumpFeedbackIsVisible(t *testing.T) {
	m := simulated(t, "adder")
	d, err := sim.ParseVCD(strings.NewReader(testVCD))
	if err != nil {
		t.Fatal(err)
	}
	m.waves.Load("test.vcd", d)
	_ = m.View()
	if m.waves.Selected().Name != "clk" {
		t.Fatalf("default selection %s, want clk (en never changes)", m.waves.Selected().Name)
	}
	m = update(t, m, key("k")) // en: constant 1
	if m.waves.Selected().Name != "en" {
		t.Fatalf("selected %s", m.waves.Selected().Name)
	}
	m = update(t, m, key("]"))
	if !strings.Contains(m.logs.Plain(), "never changes") {
		t.Fatalf("] on a constant signal: %s", m.logs.Plain())
	}
	c := m.waves.Cursor
	m = update(t, m, key("["))
	if m.waves.Cursor != c {
		t.Fatal("[ on a constant signal moved the cursor (to the start value)")
	}
	// } jumps to the next change on any signal and selects it.
	m = update(t, m, key("}"))
	if m.waves.Cursor == c || m.waves.Selected().Transitions() == 0 {
		t.Fatalf("} did not move to a changing signal: cursor %d", m.waves.Cursor)
	}
}

func TestWavesViewerMissingAndFound(t *testing.T) {
	m := simulated(t, "adder")
	m.deps.LookPath = func(string) (string, error) { return "", errors.New("not found") }
	m = update(t, m, key("g"))
	if !strings.Contains(m.logs.Plain(), "brew install surfer") {
		t.Fatalf("g without a viewer: %s", m.logs.Plain())
	}
	m.deps.LookPath = func(n string) (string, error) { return "/opt/bin/" + n, nil }
	m = update(t, m, key("g"))
	if !strings.Contains(m.logs.Plain(), "in surfer") {
		t.Fatalf("g with surfer: %s", m.logs.Plain())
	}
}

func TestWavesMarkerFilterConsole(t *testing.T) {
	m := simulated(t, "adder")
	m = update(t, m, key("m"))
	m = update(t, m, key("]"))
	m = update(t, m, key("m"))
	v := plain(m.View())
	if len(m.waves.Markers) != 2 || !strings.Contains(v, "B 5 ns (+5 ns, 200 MHz)") {
		t.Fatalf("markers not shown:\n%s", v)
	}
	m = update(t, m, key("u"))
	m = update(t, m, key("C"))
	if len(m.waves.Markers) != 0 {
		t.Fatal("u then C left markers")
	}
	m = update(t, m, key("/"))
	for _, r := range "cout" {
		m = update(t, m, key(string(r)))
	}
	m = update(t, m, key("enter"))
	if m.filtering || m.waves.Filter != "cout" {
		t.Fatalf("filter %q (still typing: %v)", m.waves.Filter, m.filtering)
	}
	for _, r := range m.waves.Rows {
		if !r.Header && !strings.Contains(r.Sig.FullName(), "cout") {
			t.Fatalf("filter kept %s", r.Sig.FullName())
		}
	}
	m = update(t, m, key("/"))
	m = update(t, m, key("esc"))
	if m.waves.Filter != "" {
		t.Fatal("esc did not clear the filter")
	}
	m = update(t, m, key("z"))
	if strings.Contains(plain(m.View()), "$display output") {
		t.Fatal("z did not hide the $display panel")
	}
}

func TestSettingsApplyAndSave(t *testing.T) {
	m, _, _ := newTestModel(t, "adder")
	var saved []config.Config
	m.deps.SaveConfig = func(c config.Config) error { saved = append(saved, c); return nil }
	m = update(t, m, key(","))
	if !m.settingsOpen || !strings.Contains(plain(m.View()), "number format") {
		t.Fatal("settings panel not shown")
	}
	m = update(t, m, key("enter")) // number format: auto → hex
	if m.waves.Radix.String() != "hex" || len(saved) != 1 || saved[0].Waves.Radix != "hex" {
		t.Fatalf("radix %s, saved %v", m.waves.Radix, saved)
	}
	m = update(t, m, key("j"))
	m = update(t, m, key("j"))
	m = update(t, m, key("j")) // $display panel
	m = update(t, m, key("enter"))
	if m.console || saved[len(saved)-1].Waves.Console != "off" {
		t.Fatal("console setting not applied")
	}
	m = update(t, m, key("esc"))
	if m.settingsOpen {
		t.Fatal("esc did not close settings")
	}
	// Settings come back from the config at start-up.
	d := m.deps
	d.Cfg = saved[len(saved)-1]
	m2 := New(d)
	if m2.waves.Radix.String() != "hex" || m2.console {
		t.Fatal("saved settings not applied at start-up")
	}
}

func TestWorkspaceNavigationAndDropdown(t *testing.T) {
	m, _, _ := newTestModel(t, "adder")
	// Visiting the Schematic tab must not steal the Workspace's focus.
	m = update(t, m, key("2"))
	m = update(t, m, key("1"))
	if m.files.Focus != 0 {
		t.Fatal("tab 2 moved the Workspace focus to Modules")
	}
	before := m.files.FileIdx
	m = update(t, m, key("k"))
	if m.files.FileIdx == before && before != 0 {
		t.Fatal("k did not move in Files")
	}
	// Moving past the last file enters Modules.
	for range m.files.Files {
		m = update(t, m, key("j"))
	}
	if m.files.Focus != 1 {
		t.Fatal("moving past the last file did not enter Modules")
	}
	m = update(t, m, key("enter"))
	v := plain(m.View())
	if !strings.Contains(v, "▾") || !strings.Contains(v, ".v:") {
		t.Fatalf("module dropdown not shown:\n%s", v)
	}
	// v previews the module's source, at its declaration.
	m = update(t, m, key("v"))
	if m.preview.path == "" || len(m.preview.lines) == 0 || !strings.Contains(plain(m.View()), "Preview · ") {
		t.Fatalf("preview not shown: %+v", m.preview.err)
	}
	m = update(t, m, key("esc"))
	if m.preview.path != "" {
		t.Fatal("esc did not close the preview")
	}
	// Moving up from the first module returns to Files.
	for range m.files.Modules {
		m = update(t, m, key("k"))
	}
	if m.files.Focus != 0 {
		t.Fatal("moving above the first module did not return to Files")
	}
}

func TestProbeReleasesAndResumesSerial(t *testing.T) {
	m, _, _ := newTestModel(t, "blink")
	m = update(t, m, key("4"))
	m = update(t, m, key("c"))
	if !m.ser.Connected {
		t.Fatalf("serial not connected: %s", m.ser.Status)
	}
	m = update(t, m, key("5"))
	m = update(t, m, key("p"))
	if !strings.Contains(m.logs.Plain(), "closing the serial monitor") {
		t.Fatalf("probe did not release the port: %s", m.logs.Plain())
	}
	if !m.ser.Connected || m.serResume != "" {
		t.Fatalf("serial monitor not reconnected after the probe: %s", m.ser.Status)
	}
	if !strings.Contains(plain(m.doc.Msg), "shrike") {
		t.Fatalf("probe result %q", plain(m.doc.Msg))
	}
}

func TestEditorOpensAtLine(t *testing.T) {
	env := func(k string) string { return map[string]string{"EDITOR": "nvim"}[k] }
	if c := editorCommandAt(config.Default(), env, "m.v", 12); strings.Join(c.Args, " ") != "nvim +12 m.v" {
		t.Fatalf("nvim: %v", c.Args)
	}
	env = func(k string) string { return map[string]string{"EDITOR": "code"}[k] }
	if c := editorCommandAt(config.Default(), env, "m.v", 12); strings.Join(c.Args, " ") != "code --wait --goto m.v:12" {
		t.Fatalf("code: %v", c.Args)
	}
	env = func(k string) string { return map[string]string{"EDITOR": "ed"}[k] }
	if c := editorCommandAt(config.Default(), env, "m.v", 12); strings.Join(c.Args, " ") != "ed m.v" {
		t.Fatalf("unknown editor: %v", c.Args)
	}
}

func TestSplashRunsThenSkips(t *testing.T) {
	m, _, _ := newTestModel(t, "blink")
	m.splashOn = true
	for _, sz := range [][2]int{{60, 16}, {80, 24}, {100, 30}, {160, 45}} {
		m.w, m.h = sz[0], sz[1]
		for _, k := range []int{0, 7, 15, splashTicks - 1} {
			m.splashTick = k
			v := m.View()
			lines := strings.Split(v, "\n")
			if len(lines) != m.h {
				t.Fatalf("%dx%d tick %d: %d lines", m.w, m.h, k, len(lines))
			}
			for _, l := range lines {
				if ansi.StringWidth(l) > m.w {
					t.Fatalf("%dx%d tick %d: line wider than the terminal: %q", m.w, m.h, k, plain(l))
				}
			}
			p := plain(v)
			if !strings.Contains(p, "Built using Claude") || !strings.Contains(p, "made with") || !strings.Contains(p, "%") {
				t.Fatalf("%dx%d: splash text missing:\n%s", m.w, m.h, p)
			}
		}
	}
	// while loading, keys (Enter included) do nothing
	m.w, m.h = 120, 38
	m.splashTick = 10
	m = update(t, m, key("3"))
	m = update(t, m, key("enter"))
	if !m.splashOn || m.tab != tabWorkspace {
		t.Fatal("a key ended the loading screen early")
	}
	// the ticks keep it animating; it never closes by itself
	m.splashTick = splashTicks + splashGrace
	nm, _ := m.Update(splashTickMsg{}) // not update(): the tick re-arms forever
	m = nm.(Model)
	if !m.splashOn || !strings.Contains(plain(m.View()), "Press Enter to start") {
		t.Fatalf("no start button once loaded:\n%s", plain(m.View()))
	}
	m = update(t, m, key("enter"))
	if m.splashOn {
		t.Fatal("Enter did not start the app")
	}
	// q quits from the loading screen
	m.splashOn, m.splashTick = true, 0
	if nm, cmd := m.Update(key("q")); cmd == nil || !nm.(Model).quiting {
		t.Fatal("q did not quit from the start-up screen")
	}
}
