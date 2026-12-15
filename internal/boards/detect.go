package boards

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"go.bug.st/serial/enumerator"
)

// PortRole describes what a USB serial port is.
type PortRole string

const (
	RoleMicroPython PortRole = "micropython" // RP2040/RP2350 MicroPython CDC
	RoleUSBJTAG     PortRole = "usb-serial-jtag"
	RoleUART        PortRole = "uart-bridge" // CH9102 on Shrike-Fi
	RoleUnknown     PortRole = "unknown"
)

// Port is a detected serial port.
type Port struct {
	Name    string
	VID     string
	PID     string
	Serial  string
	Product string
	Board   ID // best guess ("" if unknown)
	Role    PortRole
}

// Label is a short human description.
func (p Port) Label() string {
	s := p.Name
	if p.Board != "" {
		b, _ := Get(string(p.Board))
		s += " — " + b.Name
	}
	switch p.Role {
	case RoleUSBJTAG:
		s += " (ESP32-S3 native USB Serial/JTAG)"
	case RoleUART:
		s += " (CH9102 USB-UART)"
	case RoleMicroPython:
		s += " (MicroPython)"
	}
	return s
}

// ListPorts is a seam over the serial enumerator for tests.
var ListPorts = func() ([]Port, error) {
	ps, err := enumerator.GetDetailedPortsList()
	if err != nil {
		return nil, err
	}
	var out []Port
	for _, p := range ps {
		out = append(out, Port{Name: p.Name, VID: strings.ToUpper(p.VID), PID: strings.ToUpper(p.PID), Serial: p.SerialNumber, Product: p.Product})
	}
	return out, nil
}

// Classify annotates ports with board/role guesses.
func Classify(ports []Port) []Port {
	out := make([]Port, 0, len(ports))
	for _, p := range ports {
		id := USBID{strings.ToUpper(p.VID), strings.ToUpper(p.PID)}
		switch {
		case id == (USBID{"2E8A", "0005"}):
			p.Role = RoleMicroPython
			p.Board = ShrikeLite // RP2040 and RP2350 share the MicroPython PID
			if strings.Contains(strings.ToUpper(p.Product), "RP2350") {
				p.Board = ShrikeRP2350
			}
		case id.VID == "303A":
			p.Role = RoleUSBJTAG
			p.Board = ShrikeFi
		case id == (USBID{"1A86", "55D4"}):
			p.Role = RoleUART
			p.Board = ShrikeFi
		default:
			p.Role = RoleUnknown
		}
		out = append(out, p)
	}
	return out
}

// Detect lists classified USB serial ports (unknown ports last).
func Detect() ([]Port, error) {
	ps, err := ListPorts()
	if err != nil {
		return nil, err
	}
	cl := Classify(ps)
	var known, unknown []Port
	for _, p := range cl {
		if p.VID == "" {
			continue // not USB
		}
		if p.Board != "" {
			known = append(known, p)
		} else {
			unknown = append(unknown, p)
		}
	}
	return append(known, unknown...), nil
}

// PickPort selects the port to use for MicroPython operations on a board.
// It returns the port plus a warning when the choice is doubtful (e.g. a
// Shrike-Fi connected only through its CH9102 UART port).
func PickPort(ports []Port, board ID, override string) (Port, string) {
	if override != "" {
		for _, p := range ports {
			if p.Name == override {
				return p, ""
			}
		}
		return Port{Name: override}, ""
	}
	var cands []Port
	for _, p := range ports {
		if p.Board == board || (board == ShrikeRP2350 && p.Board == ShrikeLite) || (board == ShrikeLite && p.Board == ShrikeRP2350) {
			cands = append(cands, p)
		}
	}
	if len(cands) == 0 {
		return Port{}, "no " + string(board) + " detected on USB — check the cable (data, not charge-only) and that MicroPython is installed (`shrike firmware`)"
	}
	if board == ShrikeFi {
		for _, p := range cands {
			if p.Role == RoleUSBJTAG {
				return p, ""
			}
		}
		// TODO(verify-against-hardware): which USB-C port exposes the
		// MicroPython REPL depends on the firmware build.
		return cands[0], "Shrike-Fi found only on the CH9102 UART port; if mpremote cannot reach the REPL, plug into the other USB-C port (ESP32-S3 native USB)"
	}
	w := ""
	if len(cands) > 1 {
		w = "multiple boards connected; using " + cands[0].Name + " (choose with --port)"
	}
	return cands[0], w
}

// BootVolume finds a mounted UF2 bootloader drive with the given label
// (RPI-RP2 / RP2350). Returns "" if none.
func BootVolume(label string) string {
	for _, c := range bootVolumeCandidates(label) {
		if _, err := os.Stat(filepath.Join(c, "INFO_UF2.TXT")); err == nil {
			return c
		}
	}
	return ""
}

func bootVolumeCandidates(label string) []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{filepath.Join("/Volumes", label)}
	case "windows":
		var c []string
		for d := 'D'; d <= 'Z'; d++ {
			c = append(c, string(d)+`:\`)
		}
		return c
	default:
		user := os.Getenv("USER")
		c := []string{filepath.Join("/media", user, label), filepath.Join("/run/media", user, label), filepath.Join("/media", label), filepath.Join("/mnt", label)}
		return c
	}
}
