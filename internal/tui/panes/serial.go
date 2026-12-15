package panes

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"

	"github.com/AnirudhGirish/shrike-tui/internal/serial"
	"github.com/AnirudhGirish/shrike-tui/internal/tui/theme"
)

const maxSerialLines = 2000

// Serial is the live serial console pane.
type Serial struct {
	Lines     []string
	Input     textinput.Model
	Port      string
	BaudIdx   int
	Connected bool
	Status    string
}

// NewSerial builds the pane with a default baud.
func NewSerial(baud int) Serial {
	ti := textinput.New()
	ti.Placeholder = "type a line and press enter (MicroPython REPL: try help())"
	ti.Prompt = "› "
	ti.CharLimit = 1024
	s := Serial{Input: ti, BaudIdx: 4}
	for i, b := range serial.Bauds {
		if b == baud {
			s.BaudIdx = i
		}
	}
	return s
}

// Baud returns the selected baud rate.
func (s *Serial) Baud() int { return serial.Bauds[s.BaudIdx] }

// CycleBaud moves through the baud list.
func (s *Serial) CycleBaud(n int) {
	s.BaudIdx = (s.BaudIdx + n + len(serial.Bauds)) % len(serial.Bauds)
}

// Add appends device output.
func (s *Serial) Add(line string) {
	s.Lines = append(s.Lines, strings.ReplaceAll(line, "\t", "    "))
	if len(s.Lines) > maxSerialLines {
		s.Lines = s.Lines[len(s.Lines)-maxSerialLines:]
	}
}

// Header returns the pane title.
func (s *Serial) Header() string {
	state := "disconnected"
	if s.Connected {
		state = "connected"
	}
	return fmt.Sprintf("Serial · %s · %d baud · %s", orDash(s.Port), s.Baud(), state)
}

// Body renders the last h-2 lines plus the input line.
func (s *Serial) Body(h int) string {
	n := max(0, h-2)
	start := max(0, len(s.Lines)-n)
	out := []string{}
	for _, l := range s.Lines[start:] {
		out = append(out, theme.Text.Render(l))
	}
	for len(out) < n {
		out = append([]string{""}, out...)
	}
	if s.Status != "" {
		out = append(out, theme.Label.Render(s.Status))
	} else {
		out = append(out, theme.Label.Render("c connect/disconnect · [ ] baud · i type · ctrl+c in input = interrupt board · C clear"))
	}
	out = append(out, s.Input.View())
	return strings.Join(out, "\n")
}
