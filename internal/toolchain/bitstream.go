package toolchain

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/AnirudhGirish/shrike-tui/internal/safety"
)

// AXIWords is the expected payload size of FPGA_bitstream_AXI.log (1024×11).
const AXIWords = 11264

// sramHeader is the 10-word configuration header that precedes the
// byte-swapped AXI payload (gen_bitstreams.py).
var sramHeader = []uint32{0xaa22ff11, 0, 0x22222222, 0x22222222, 0x22220000, 0x03000000, 0, 0, 0, 0}

const (
	mcuLeadZeros  = 320
	mcuTrailZeros = 8
	// MCUWords is the total size of FPGA_bitstream_MCU.bin in 32-bit words.
	MCUWords = mcuLeadZeros + 10 + AXIWords + mcuTrailZeros // 11602
)

// ReadAXI parses the hex words of FPGA_bitstream_AXI.log, skipping blank and
// '#' lines. It returns a warning string if the count is unexpected.
func ReadAXI(r io.Reader) ([]uint32, string, error) {
	var words []uint32
	sc := bufio.NewScanner(r)
	n := 0
	for sc.Scan() {
		n++
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		v, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(l), "0x"), 16, 32)
		if err != nil {
			return nil, "", fmt.Errorf("AXI log line %d: %q is not a hex word", n, l)
		}
		words = append(words, uint32(v))
	}
	if err := sc.Err(); err != nil {
		return nil, "", err
	}
	warn := ""
	if len(words) != AXIWords {
		warn = fmt.Sprintf("AXI log has %d words, expected %d", len(words), AXIWords)
	}
	return words, warn, nil
}

// PackMCU builds the volatile-SRAM MCU bitstream words:
// 320 zero words + header + byte-swapped payload + 8 zero words.
// This is the only bitstream variant shrike-tui can produce.
func PackMCU(axi []uint32) []uint32 {
	out := make([]uint32, 0, mcuLeadZeros+len(sramHeader)+len(axi)+mcuTrailZeros)
	out = append(out, make([]uint32, mcuLeadZeros)...)
	out = append(out, sramHeader...)
	for _, w := range axi {
		out = append(out, bits.ReverseBytes32(w))
	}
	return append(out, make([]uint32, mcuTrailZeros)...)
}

// WriteMCU packs the AXI log at axiPath and writes
// <outDir>/FPGA_bitstream_MCU.bin (big-endian words). Returns the path.
func WriteMCU(axiPath, outDir string) (string, string, error) {
	f, err := os.Open(axiPath)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	axi, warn, err := ReadAXI(f)
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", "", err
	}
	out := filepath.Join(outDir, safety.SRAMBitstream)
	if err := safety.CheckBitstream(out); err != nil {
		return "", "", err
	}
	words := PackMCU(axi)
	buf := make([]byte, 4*len(words))
	for i, w := range words {
		binary.BigEndian.PutUint32(buf[4*i:], w)
	}
	return out, warn, os.WriteFile(out, buf, 0o644)
}
