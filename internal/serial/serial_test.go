package serial

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"
)

// fakePort feeds scripted chunks and records writes.
type fakePort struct {
	mu     sync.Mutex
	chunks [][]byte
	wrote  bytes.Buffer
	closed bool
}

func (f *fakePort) Read(p []byte) (int, error) {
	time.Sleep(5 * time.Millisecond)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return 0, io.EOF
	}
	if len(f.chunks) == 0 {
		return 0, nil // timeout
	}
	n := copy(p, f.chunks[0])
	f.chunks = f.chunks[1:]
	return n, nil
}
func (f *fakePort) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.wrote.Write(p)
}
func (f *fakePort) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}
func (f *fakePort) SetReadTimeout(time.Duration) error { return nil }

func TestClientLinesAndPrompt(t *testing.T) {
	fp := &fakePort{chunks: [][]byte{[]byte("MicroPython v1.2\r\nType \"help"), []byte("()\"\r\n>>> ")}}
	c, err := Open(context.Background(), func(string, int) (Port, error) { return fp, nil }, "/dev/x", 115200)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	timeout := time.After(2 * time.Second)
	for len(got) < 3 {
		select {
		case e := <-c.Events():
			if e.Err != nil {
				t.Fatal(e.Err)
			}
			got = append(got, e.Line)
		case <-timeout:
			t.Fatalf("timeout, got %q", got)
		}
	}
	if got[0] != "MicroPython v1.2" || got[1] != `Type "help()"` || got[2] != ">>> " {
		t.Fatalf("%q", got)
	}
	if err := c.SendLine("print(1)"); err != nil {
		t.Fatal(err)
	}
	c.Interrupt()
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if fp.wrote.String() != "print(1)\r\n\x03" {
		t.Fatalf("%q", fp.wrote.String())
	}
	if err := c.Write([]byte("x")); err == nil {
		t.Fatal("write after close")
	}
	for range c.Events() {
	} // channel must be closed
}

func TestOpenErrors(t *testing.T) {
	if _, err := Open(context.Background(), nil, "", 115200); err == nil {
		t.Fatal("empty port accepted")
	}
	_, err := Open(context.Background(), func(string, int) (Port, error) { return nil, errors.New("busy") }, "/dev/x", 9600)
	if err == nil {
		t.Fatal("open error swallowed")
	}
}
