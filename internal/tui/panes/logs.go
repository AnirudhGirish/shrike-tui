// Package panes contains the stateful view components of the shrike TUI.
// Panes never run subprocesses or touch the filesystem; the root model does
// that through tea.Cmds and feeds results in.
package panes

import (
	"strings"

	"github.com/AnirudhGirish/shrike-tui/internal/execx"
	"github.com/AnirudhGirish/shrike-tui/internal/tui/theme"
)

const maxLogLines = 5000

// Logs is a streaming, colorized output viewport.
type Logs struct {
	lines  []string
	offset int // lines scrolled up from the bottom
}

// Append adds a line, colorized by stream and content.
func (l *Logs) Append(line execx.Line) {
	text := strings.ReplaceAll(line.Text, "\t", "    ")
	low := strings.ToLower(text)
	var s string
	switch {
	case line.Stream == execx.Info && strings.HasPrefix(text, "$ "):
		s = theme.Label.Render(text)
	case line.Stream == execx.Info:
		s = theme.Title.Render(text)
	case strings.Contains(low, "error") || strings.Contains(low, "fail") || strings.Contains(low, "%error"):
		s = theme.Bad.Render(text)
	case strings.Contains(low, "warning") || strings.Contains(low, "%warn"):
		s = theme.Warn.Render(text)
	case strings.Contains(low, "pass"):
		s = theme.Good.Render(text)
	default:
		s = theme.Text.Render(text)
	}
	l.lines = append(l.lines, s)
	if len(l.lines) > maxLogLines {
		l.lines = l.lines[len(l.lines)-maxLogLines:]
	}
}

// Info appends an informational line.
func (l *Logs) Info(s string) { l.Append(execx.Line{Stream: execx.Info, Text: s}) }

// Error appends an error line.
func (l *Logs) Error(s string) { l.lines = append(l.lines, theme.Bad.Render("✗ "+s)) }

// Clear empties the log.
func (l *Logs) Clear() { l.lines, l.offset = nil, 0 }

// Len returns the number of lines.
func (l *Logs) Len() int { return len(l.lines) }

// Scroll moves the view by n lines (positive = up / older).
func (l *Logs) Scroll(n int) {
	l.offset += n
	if l.offset < 0 {
		l.offset = 0
	}
	if l.offset > len(l.lines) {
		l.offset = len(l.lines)
	}
}

// View renders the last h lines (respecting scroll).
func (l *Logs) View(h int) string {
	if h < 1 {
		return ""
	}
	end := len(l.lines) - l.offset
	if end < 0 {
		end = 0
	}
	start := end - h
	if start < 0 {
		start = 0
	}
	return strings.Join(l.lines[start:end], "\n")
}

// Plain returns uncolored text (for tests).
func (l *Logs) Plain() string {
	return stripANSI(strings.Join(l.lines, "\n"))
}

func stripANSI(s string) string {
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
