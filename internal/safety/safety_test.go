package safety

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestCheckBitstream(t *testing.T) {
	ok := []string{"FPGA_bitstream_MCU.bin", "/a/b/ffpga/build/bitstream/FPGA_bitstream_MCU.bin", "led_blink.bin"}
	for _, p := range ok {
		if err := CheckBitstream(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	bad := []string{"FPGA_bitstream_OTP.bin", "fpga_bitstream_otp.bin", "FPGA_bitstream_FLASH_MEM.bin", "x.txt", "burn_me.bin"}
	for _, p := range bad {
		if err := CheckBitstream(p); err == nil {
			t.Errorf("%s accepted", p)
		}
	}
}

func TestCheckArgs(t *testing.T) {
	if err := CheckArgs("mpremote", []string{"cp", "FPGA_bitstream_MCU.bin", ":"}); err != nil {
		t.Fatal(err)
	}
	if err := CheckArgs("python3", []string{"gen.py", "--variant", "OTP"}); err == nil {
		t.Fatal("OTP arg accepted")
	}
	if _, ok := CheckArgs("otp_writer", nil).(ErrOTP); !ok {
		t.Fatal("OTP program accepted")
	}
}

// TestNoOTPCodePaths scans the repository's non-test Go sources and fails if
// anything outside this package references an OTP bitstream variant or an
// OTP-enabling flag. This keeps the invariant from regressing.
func TestNoOTPCodePaths(t *testing.T) {
	_, self, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(self), "..", "..")
	pat := regexp.MustCompile(`(?i)(bitstream_OTP|FLASH_MEM|OTP_HEADER|OTP_PREAMBLE|--otp|-otp\b|VARIANT\s*=\s*OTP)`)
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() && (info.Name() == ".git" || info.Name() == "testdata") {
			return filepath.SkipDir
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if strings.Contains(filepath.ToSlash(path), "internal/safety/") {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		n := 0
		for sc.Scan() {
			n++
			line := sc.Text()
			if strings.Contains(line, "otp-ok:") { // documented, reviewed mention
				continue
			}
			if pat.MatchString(line) {
				t.Errorf("%s:%d references an OTP code path: %s", path, n, strings.TrimSpace(line))
			}
		}
		return sc.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
}
