package toolchain

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
)

// PnRFlags are the eda-placer options used by Go Configure for the
// SLG47910V, in order, exactly as trholding/shrike-gen gen_fpga_data.py
// passes them. MAX_CPU is filled in at run time.
func PnRFlags(maxCPU int) []string {
	return []string{
		"-ENABLE_BITSTREAM_OUTPUT_AXI", "1",
		"-ENABLE_BITSTREAM_OUTPUT_AXI_CRC", "0",
		"-ENABLE_HIGH_DENSITY_PACKING", "1",
		"-ENABLE_HIGH_DENSITY_IO_PACKING", "0",
		"-CLK_CONCURRENT_OPT", "1",
		"-PLACE_AND_TRIAL_ROUTE", "0",
		"-PNR_TRIAL_ITER_TOTAL", "20",
		"-MAX_ROUTE_ITER", "300",
		"-MAX_CPU", fmt.Sprint(maxCPU),
		"-TIMING_ANALYSIS_CORNER", "0",
	}
}

// PnRArgs builds the full eda-placer argument list (all paths absolute).
func PnRArgs(edif, fp, io string, maxCPU int) []string {
	a := []string{"-edif", edif, "-fp", fp}
	a = append(a, PnRFlags(maxCPU)...)
	return append(a, "-io", io)
}

// EncodeFPGAData encodes args the way eda-placer's FPGA_DATA mode expects
// (port of gen_fpga_data.py):
//
//	inner = u32be(n) + u32be(len(arg_i))... + arg_0 + arg_1 + ...
//	blob  = base64( u32be(len(inner)) + zlib(inner) )
func EncodeFPGAData(args []string) (string, error) {
	var inner bytes.Buffer
	binary.Write(&inner, binary.BigEndian, uint32(len(args)))
	for _, a := range args {
		binary.Write(&inner, binary.BigEndian, uint32(len(a)))
	}
	for _, a := range args {
		inner.WriteString(a)
	}
	var out bytes.Buffer
	binary.Write(&out, binary.BigEndian, uint32(inner.Len()))
	zw := zlib.NewWriter(&out)
	if _, err := zw.Write(inner.Bytes()); err != nil {
		return "", err
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(out.Bytes()), nil
}

// DecodeFPGAData reverses EncodeFPGAData (used in tests and --dry-run).
func DecodeFPGAData(blob string) ([]string, error) {
	raw, err := base64.StdEncoding.DecodeString(blob)
	if err != nil {
		return nil, err
	}
	if len(raw) < 4 {
		return nil, fmt.Errorf("blob too short")
	}
	want := binary.BigEndian.Uint32(raw[:4])
	zr, err := zlib.NewReader(bytes.NewReader(raw[4:]))
	if err != nil {
		return nil, err
	}
	inner, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	if uint32(len(inner)) != want {
		return nil, fmt.Errorf("length mismatch %d != %d", len(inner), want)
	}
	r := bytes.NewReader(inner)
	var n uint32
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	if n > 4096 {
		return nil, fmt.Errorf("implausible arg count %d", n)
	}
	lens := make([]uint32, n)
	if err := binary.Read(r, binary.BigEndian, lens); err != nil {
		return nil, err
	}
	args := make([]string, n)
	for i, l := range lens {
		b := make([]byte, l)
		if _, err := io.ReadFull(r, b); err != nil {
			return nil, err
		}
		args[i] = string(b)
	}
	return args, nil
}
