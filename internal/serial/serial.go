// Package serial implements a non-blocking USB serial monitor used by the
// `shrike monitor` command and the TUI Serial pane.
package serial

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"time"

	bugserial "go.bug.st/serial"
)

// Bauds offered by the UI.
var Bauds = []int{9600, 19200, 38400, 57600, 115200, 230400, 460800, 921600}

// Port is the minimal device interface (satisfied by go.bug.st/serial.Port).
type Port interface {
	io.ReadWriteCloser
	SetReadTimeout(time.Duration) error
}

// Opener opens a device. Tests substitute a fake.
type Opener func(name string, baud int) (Port, error)

// OSOpener opens a real serial port.
func OSOpener(name string, baud int) (Port, error) {
	return bugserial.Open(name, &bugserial.Mode{BaudRate: baud})
}

// Event is emitted by a Client.
type Event struct {
	Line   string // a complete line (without trailing \r\n), or a partial flushed after idle
	Err    error  // set on read failure (stream ends after this)
	Closed bool
}

// Client is a running serial session.
type Client struct {
	port   Port
	events chan Event
	cancel context.CancelFunc
	wg     sync.WaitGroup
	mu     sync.Mutex
	closed bool
}

// Open starts a session.
func Open(ctx context.Context, open Opener, name string, baud int) (*Client, error) {
	if name == "" {
		return nil, errors.New("no serial port selected")
	}
	p, err := open(name, baud)
	if err != nil {
		return nil, err
	}
	_ = p.SetReadTimeout(100 * time.Millisecond)
	ctx, cancel := context.WithCancel(ctx)
	c := &Client{port: p, events: make(chan Event, 256), cancel: cancel}
	c.wg.Add(1)
	go c.readLoop(ctx)
	return c, nil
}

// Events returns the event stream (closed when the session ends).
func (c *Client) Events() <-chan Event { return c.events }

func (c *Client) emit(ctx context.Context, e Event) {
	select {
	case c.events <- e:
	case <-ctx.Done():
	}
}

func (c *Client) readLoop(ctx context.Context) {
	defer c.wg.Done()
	defer close(c.events)
	buf := make([]byte, 1024)
	var pending bytes.Buffer
	lastData := time.Now()
	for {
		if ctx.Err() != nil {
			return
		}
		n, err := c.port.Read(buf)
		if n > 0 {
			pending.Write(buf[:n])
			lastData = time.Now()
			for {
				i := bytes.IndexByte(pending.Bytes(), '\n')
				if i < 0 {
					break
				}
				line := bytes.TrimRight(pending.Next(i+1), "\r\n")
				c.emit(ctx, Event{Line: string(line)})
			}
		}
		// flush prompts such as ">>> " that never end in a newline
		if pending.Len() > 0 && time.Since(lastData) > 150*time.Millisecond {
			c.emit(ctx, Event{Line: pending.String()})
			pending.Reset()
		}
		if err != nil {
			if ctx.Err() == nil {
				c.emit(ctx, Event{Err: err})
			}
			return
		}
		if n == 0 {
			// read timeout; loop to check ctx / idle flush
			continue
		}
	}
}

// Write sends raw bytes.
func (c *Client) Write(p []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errors.New("serial port closed")
	}
	_, err := c.port.Write(p)
	return err
}

// SendLine writes s followed by CR LF.
func (c *Client) SendLine(s string) error { return c.Write([]byte(s + "\r\n")) }

// Interrupt sends Ctrl-C (stops a running MicroPython program).
func (c *Client) Interrupt() error { return c.Write([]byte{0x03}) }

// Close ends the session and releases the port.
func (c *Client) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	c.mu.Unlock()
	c.cancel()
	err := c.port.Close()
	c.wg.Wait()
	return err
}
