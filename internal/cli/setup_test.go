package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/AnirudhGirish/shrike-tui/internal/boards"
	"github.com/AnirudhGirish/shrike-tui/internal/execx"
	"github.com/AnirudhGirish/shrike-tui/internal/setup"
	"github.com/AnirudhGirish/shrike-tui/internal/tools"
)

// freshMachine makes every tool, Go Configure and the board invisible.
func freshMachine(t *testing.T) (ran *[]string) {
	t.Helper()
	t.Setenv("SHRIKE_CONFIG_DIR", t.TempDir())
	t.Setenv("SHRIKE_CACHE_DIR", t.TempDir())
	t.Setenv("SHRIKE_GOCONFIGURE_ROOTS", "")
	t.Setenv("PATH", t.TempDir())
	origLP, origDirs, origRun, origTTY, origRos, origPorts := execx.LookPath, tools.UserBinDirs, runShell, isInteractive, rosettaNeeded, boards.ListPorts
	t.Cleanup(func() {
		execx.LookPath, tools.UserBinDirs, runShell, isInteractive, rosettaNeeded, boards.ListPorts = origLP, origDirs, origRun, origTTY, origRos, origPorts
	})
	execx.LookPath = func(n string) (string, error) {
		if n == "python3" {
			return "/usr/bin/python3", nil
		}
		return "", os.ErrNotExist
	}
	tools.UserBinDirs = func() []string { return nil }
	rosettaNeeded = func() bool { return false }
	boards.ListPorts = func() ([]boards.Port, error) { return nil, nil }
	var cmds []string
	runShell = func(_ context.Context, line string, _ io.Reader, _, _ io.Writer) error {
		cmds = append(cmds, line)
		return nil
	}
	return &cmds
}

func runCLI(t *testing.T, in string, args ...string) (string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := NewRoot(&out, &errOut, strings.NewReader(in))
	root.SetArgs(args)
	err := root.ExecuteContext(context.Background())
	return out.String() + errOut.String(), err
}

func TestSetupDryRunRunsNothing(t *testing.T) {
	ran := freshMachine(t)
	out, err := runCLI(t, "", "setup", "--dry-run")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(*ran) != 0 {
		t.Fatalf("dry run executed %v", *ran)
	}
	for _, want := range []string{"will run:", "pipx install mpremote", "would open https://www.renesas.com", "no Shrike board connected"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestSetupNoTerminalNeedsYes(t *testing.T) {
	ran := freshMachine(t)
	_, err := runCLI(t, "y\n", "setup")
	if err == nil || !strings.Contains(err.Error(), "--yes") || len(*ran) != 0 {
		t.Fatalf("err=%v ran=%v", err, *ran)
	}
}

func TestSetupDeclinedInstallsNothing(t *testing.T) {
	ran := freshMachine(t)
	isInteractive = func(io.Reader) bool { return true }
	out, err := runCLI(t, "n\n", "setup")
	if err == nil || len(*ran) != 0 {
		t.Fatalf("err=%v ran=%v\n%s", err, *ran, out)
	}
}

func TestSetupRunsPlanThenReportsIncomplete(t *testing.T) {
	ran := freshMachine(t)
	rosettaNeeded = func() bool { return true }
	out, err := runCLI(t, "", "setup", "--yes")
	if len(*ran) == 0 || (*ran)[0] != setup.RosettaInstall {
		t.Fatalf("ran %v\n%s", *ran, out)
	}
	// stubbed installs do not really install, so setup must say so honestly
	if err == nil || !strings.Contains(out, "missing") {
		t.Fatalf("expected incomplete summary, err=%v\n%s", err, out)
	}
	if !strings.Contains(out, "Renesas requires a free account") {
		t.Fatalf("Go Configure guidance missing:\n%s", out)
	}
}

func TestSetupGoConfigurePathPrompt(t *testing.T) {
	freshMachine(t)
	isInteractive = func(io.Reader) bool { return true }
	gc := t.TempDir()
	for _, f := range []string{"yosys/v59/yosys", "eda-placer/v23/eda-placer", "verilator/bin/verilator_bin"} {
		if runtime.GOOS == "windows" {
			f += ".exe"
		}
		p := filepath.Join(gc, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755)
	}
	// decline opening the browser, then type the folder
	a := &app{in: strings.NewReader("n\n" + gc + "\n"), out: io.Discard, errOut: io.Discard}
	var out bytes.Buffer
	a.out = &out
	if err := a.setupGoConfigure(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "found ✓") || a.cfg.GoConfigure.Root != gc {
		t.Fatalf("root=%q\n%s", a.cfg.GoConfigure.Root, out.String())
	}
}

func TestConfirmSharesBuffer(t *testing.T) {
	a := &app{in: strings.NewReader("y\nn\ny\n"), out: io.Discard}
	if !a.confirm("a") || a.confirm("b") || !a.confirm("c") || a.confirm("eof") {
		t.Fatal("type-ahead lost between prompts")
	}
}
