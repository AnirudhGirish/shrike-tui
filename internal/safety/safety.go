// Package safety enforces shrike-tui's hardwired OTP lock.
//
// The SLG47910V has One-Time Programmable configuration memory. Writing it is
// permanent and irreversible. shrike-tui only ever produces and flashes the
// volatile SRAM bitstream (FPGA_bitstream_MCU.bin) that the MCU pushes over
// SPI on every boot. There is deliberately no flag, config key or code path
// that generates or flashes OTP or FLASH_MEM bitstream variants; every flash
// path calls CheckBitstream and every subprocess launched by the toolchain and
// board adapters is screened by CheckArgs.
package safety

import (
	"fmt"
	"path/filepath"
	"strings"
)

// SRAMBitstream is the only bitstream file name shrike-tui will flash.
const SRAMBitstream = "FPGA_bitstream_MCU.bin"

// ErrOTP is returned whenever something resembling OTP programming is requested.
type ErrOTP struct{ What string }

func (e ErrOTP) Error() string {
	return fmt.Sprintf("OTP safety lock: refusing %s — shrike-tui only flashes the volatile SRAM bitstream (%s); OTP programming is permanent and is never performed by this tool", e.What, SRAMBitstream)
}

var forbidden = []string{"otp", "flash_mem", "flashmem", "burn"}

func suspicious(s string) bool {
	l := strings.ToLower(s)
	for _, f := range forbidden {
		if strings.Contains(l, f) {
			return true
		}
	}
	return false
}

// CheckBitstream validates a bitstream path before flashing. Only files whose
// base name is exactly FPGA_bitstream_MCU.bin, or user-named .bin files that
// do not look like OTP/FLASH_MEM variants, are permitted.
func CheckBitstream(path string) error {
	base := filepath.Base(path)
	if suspicious(base) {
		return ErrOTP{What: fmt.Sprintf("bitstream %q", base)}
	}
	if !strings.EqualFold(filepath.Ext(base), ".bin") {
		return fmt.Errorf("bitstream %q is not a .bin file", base)
	}
	return nil
}

// CheckArgs screens a subprocess argument vector for OTP-related tokens.
func CheckArgs(name string, args []string) error {
	if suspicious(filepath.Base(name)) {
		return ErrOTP{What: fmt.Sprintf("program %q", name)}
	}
	for _, a := range args {
		if suspicious(a) {
			return ErrOTP{What: fmt.Sprintf("argument %q to %s", a, filepath.Base(name))}
		}
	}
	return nil
}
