// Package boards describes the Vicharak Shrike board family and implements
// the BoardAdapter used for firmware bootstrap and SRAM bitstream flashing.
package boards

import (
	"fmt"
	"sort"
	"strings"
)

// ID is a board identifier used on the CLI and in shrike.toml.
type ID string

const (
	ShrikeLite   ID = "shrike-lite"
	ShrikeFi     ID = "shrike-fi"
	ShrikeRP2350 ID = "shrike-rp2350"
)

// USBID is a USB vendor/product pair (upper-case hex, no 0x).
type USBID struct{ VID, PID string }

// Info is static board metadata.
type Info struct {
	ID          ID
	Name        string
	MCU         string
	BridgeBits  int
	BridgePins  []int // FPGA package pins wired to the MCU (do not drive)
	LEDPin      int   // FPGA package pin of the onboard LED (GPIO16 = PIN_7)
	BootVolume  string
	Firmware    string // release asset name in vicharak-in/shrike
	FirmwareFmt string // "uf2" or "esptool"
	MicroPython []USBID
	Bootloader  []USBID
	Wireless    bool
}

// Board metadata. Pins/assets from https://vicharak-in.github.io/shrike/ and
// the vicharak-in/shrike v1.0.0 release. USB IDs are the vendors' standard
// identifiers: Raspberry Pi 2E8A:0005 (MicroPython CDC), 2E8A:0003 (RP2040
// BOOTSEL), 2E8A:000F (RP2350 BOOTSEL); Espressif 303A:1001 (ESP32-S3 USB
// Serial/JTAG); WCH 1A86:55D4 (CH9102 USB-UART).
var registry = map[ID]Info{
	ShrikeLite: {
		ID: ShrikeLite, Name: "Shrike Lite", MCU: "RP2040", BridgeBits: 6,
		BridgePins: []int{3, 4, 5, 6, 17, 18}, LEDPin: 7,
		BootVolume: "RPI-RP2", Firmware: "shrike-lite-micropython.uf2", FirmwareFmt: "uf2",
		MicroPython: []USBID{{"2E8A", "0005"}}, Bootloader: []USBID{{"2E8A", "0003"}},
	},
	ShrikeRP2350: {
		ID: ShrikeRP2350, Name: "Shrike (RP2350)", MCU: "RP2350", BridgeBits: 6,
		BridgePins: []int{3, 4, 5, 6, 17, 18}, LEDPin: 7,
		BootVolume: "RP2350", Firmware: "shrike_micropython.uf2", FirmwareFmt: "uf2",
		MicroPython: []USBID{{"2E8A", "0005"}}, Bootloader: []USBID{{"2E8A", "000F"}},
	},
	ShrikeFi: {
		ID: ShrikeFi, Name: "Shrike-Fi", MCU: "ESP32-S3", BridgeBits: 4,
		BridgePins: []int{3, 4, 5, 6}, LEDPin: 7,
		Firmware: "shrike-fi-micropython.bin", FirmwareFmt: "esptool",
		MicroPython: []USBID{{"303A", "1001"}, {"303A", "4001"}, {"1A86", "55D4"}},
		Wireless:    true,
	},
}

// Get returns board info by id (accepts a few aliases).
func Get(id string) (Info, error) {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "lite", "shrike-lite", "shrike_lite", "rp2040":
		return registry[ShrikeLite], nil
	case "fi", "shrike-fi", "shrike_fi", "esp32s3", "esp32-s3":
		return registry[ShrikeFi], nil
	case "rp2350", "shrike-rp2350", "shrike":
		return registry[ShrikeRP2350], nil
	}
	return Info{}, fmt.Errorf("unknown board %q (want one of %s)", id, strings.Join(IDs(), ", "))
}

// IDs lists board ids.
func IDs() []string {
	var s []string
	for k := range registry {
		s = append(s, string(k))
	}
	sort.Strings(s)
	return s
}

// All returns all boards sorted by id.
func All() []Info {
	var out []Info
	for _, id := range IDs() {
		out = append(out, registry[ID(id)])
	}
	return out
}

// IsBridgePin reports whether an FPGA package pin is wired to the MCU.
func (i Info) IsBridgePin(pin int) bool {
	for _, p := range i.BridgePins {
		if p == pin {
			return true
		}
	}
	return false
}
