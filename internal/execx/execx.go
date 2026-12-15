// Package execx runs external tools with context cancellation and
// line-by-line streaming of stdout/stderr. Every package that shells out
// depends on the Runner interface so tests can substitute a fake.
package execx

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// Stream identifies where a line came from.
type Stream int

const (
	Stdout Stream = iota
	Stderr
	Info // synthetic status lines emitted by shrike itself
)

// Line is one line of streamed output.
type Line struct {
	Stream Stream
	Text   string
}

// Cmd describes a process to run.
type Cmd struct {
	Name  string
	Args  []string
	Dir   string
	Env   []string // appended to the parent environment
	Stdin io.Reader
}

// String renders the command roughly as a shell would show it.
func (c Cmd) String() string {
	parts := []string{quote(c.Name)}
	for _, a := range c.Args {
		parts = append(parts, quote(a))
	}
	s := strings.Join(parts, " ")
	if c.Dir != "" {
		s = "(cd " + quote(c.Dir) + " && " + s + ")"
	}
	return s
}

// Display is String shortened for humans: the program is shown by its base
// name and the user's home directory as "~" (shorter logs that do not leak
// account names into screenshots or bug reports).
func (c Cmd) Display() string {
	home, _ := os.UserHomeDir()
	tidy := func(s string) string {
		s = strings.ReplaceAll(strings.TrimSpace(s), "\n", "; ")
		if home != "" && len(home) > 1 && strings.HasPrefix(s, home) {
			return "~" + strings.TrimPrefix(s, home)
		}
		return s
	}
	parts := []string{quote(filepath.Base(c.Name))}
	for _, a := range c.Args {
		parts = append(parts, quote(tidy(a)))
	}
	s := strings.Join(parts, " ")
	if c.Dir != "" {
		s = "(cd " + quote(tidy(c.Dir)) + " && " + s + ")"
	}
	return s
}

func quote(s string) string {
	if s == "" {
		return "''"
	}
	if strings.ContainsAny(s, " \t\"'$\\;&|<>()*?") {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	return s
}

// Sink receives streamed lines. It may be nil.
type Sink func(Line)

// Runner executes commands.
type Runner interface {
	// Run executes cmd, streaming each output line to sink, and returns when
	// the process exits or ctx is cancelled.
	Run(ctx context.Context, cmd Cmd, sink Sink) error
	// Output runs cmd and returns combined stdout (stderr discarded unless error).
	Output(ctx context.Context, cmd Cmd) (string, error)
}

// OS is the real Runner backed by os/exec.
type OS struct{}

// Run implements Runner.
func (OS) Run(ctx context.Context, c Cmd, sink Sink) error {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	cmd.Dir = c.Dir
	if len(c.Env) > 0 {
		cmd.Env = append(cmd.Environ(), c.Env...)
	}
	cmd.Stdin = c.Stdin
	setProcessGroup(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", c.Name, err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	pump := func(r io.Reader, s Stream) {
		defer wg.Done()
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			if sink != nil {
				mu.Lock()
				sink(Line{Stream: s, Text: sc.Text()})
				mu.Unlock()
			}
		}
	}
	wg.Add(2)
	go pump(stdout, Stdout)
	go pump(stderr, Stderr)
	wg.Wait()
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return &ExitError{Cmd: c, Code: ee.ExitCode()}
		}
		return err
	}
	return nil
}

// Output implements Runner.
func (OS) Output(ctx context.Context, c Cmd) (string, error) {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	cmd.Dir = c.Dir
	if len(c.Env) > 0 {
		cmd.Env = append(cmd.Environ(), c.Env...)
	}
	cmd.Stdin = c.Stdin
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// ExitError reports a non-zero exit status.
type ExitError struct {
	Cmd  Cmd
	Code int
}

func (e *ExitError) Error() string {
	if e.Code < 0 {
		return fmt.Sprintf("%s was terminated by a signal (crashed or killed)", e.Cmd.Name)
	}
	return fmt.Sprintf("%s exited with status %d", e.Cmd.Name, e.Code)
}

// LookPath is a seam over exec.LookPath for tests.
var LookPath = exec.LookPath

// Fake is a scripted Runner for tests. Each call is recorded; Handler (if
// set) decides the outcome.
type Fake struct {
	mu      sync.Mutex
	Calls   []Cmd
	Handler func(c Cmd, sink Sink) (string, error)
}

// Run implements Runner.
func (f *Fake) Run(ctx context.Context, c Cmd, sink Sink) error {
	f.mu.Lock()
	f.Calls = append(f.Calls, c)
	h := f.Handler
	f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if h == nil {
		return nil
	}
	out, err := h(c, sink)
	if sink != nil && out != "" {
		for _, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
			sink(Line{Stream: Stdout, Text: l})
		}
	}
	return err
}

// Output implements Runner.
func (f *Fake) Output(ctx context.Context, c Cmd) (string, error) {
	f.mu.Lock()
	f.Calls = append(f.Calls, c)
	h := f.Handler
	f.mu.Unlock()
	if h == nil {
		return "", nil
	}
	return h(c, nil)
}

// Names returns the program names of recorded calls.
func (f *Fake) Names() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var n []string
	for _, c := range f.Calls {
		n = append(n, c.Name)
	}
	return n
}
