package doctor

import (
	"debug/macho"
	"os"
	"runtime"
)

// RosettaHint is shown when an Intel-only binary cannot run on Apple Silicon.
const RosettaHint = "Intel-only binary: install Rosetta 2 →  softwareupdate --install-rosetta --agree-to-license  (needs admin password)"

// RosettaInstalled reports whether Rosetta 2 is present.
var RosettaInstalled = func() bool {
	_, err := os.Stat("/Library/Apple/usr/libexec/oah/libRosettaRuntime")
	return err == nil
}

// NeedsRosetta reports whether path is an x86_64-only Mach-O on an arm64 Mac
// without Rosetta (Go Configure's yosys/eda-placer are x86_64-only).
func NeedsRosetta(path string) bool {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" || path == "" {
		return false
	}
	return intelOnly(path) && !RosettaInstalled()
}

func intelOnly(path string) bool {
	if f, err := macho.OpenFat(path); err == nil {
		defer f.Close()
		for _, a := range f.Arches {
			if a.Cpu == macho.CpuArm64 {
				return false
			}
		}
		return true
	}
	f, err := macho.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	return f.Cpu == macho.CpuAmd64
}
