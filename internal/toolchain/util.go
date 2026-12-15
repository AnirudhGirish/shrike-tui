package toolchain

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// SLG47910V capacities.
const (
	// eda-placer counts 140 logic RBBs × 4 six-input LUTs (each splittable
	// into two 5-input LUTs, hence the "1120 LUT" marketing figure) and
	// 4 FFs per RBB. Utilization is reported against 560, matching the
	// percentages in PNR_RESOURCE.log.
	CapLUT      = 560
	CapDFF      = 560
	CapBRAMBits = 32 * 1024
)

// Utilization is the parsed resource usage.
type Utilization struct {
	LUT       int
	DFF       int
	BRAMBits  int
	Carry     int
	FmaxMHz   float64
	TimingMet *bool
	Source    string // which report the numbers came from
	// LUTCap/DFFCap come from eda-placer's floorplan totals when known;
	// zero means "use the datasheet constants".
	LUTCap, DFFCap int
}

// LUTCapacity is the LUT capacity to show utilization against.
func (u Utilization) LUTCapacity() int {
	if u.LUTCap > 0 {
		return u.LUTCap
	}
	return CapLUT
}

// DFFCapacity is the flip-flop capacity to show utilization against.
func (u Utilization) DFFCapacity() int {
	if u.DFFCap > 0 {
		return u.DFFCap
	}
	return CapDFF
}

// Known reports whether any numbers were parsed.
func (u Utilization) Known() bool { return u.Source != "" }

// Pct returns used/capacity in percent.
func Pct(used, capacity int) float64 {
	if capacity == 0 {
		return 0
	}
	return 100 * float64(used) / float64(capacity)
}

// Level classifies a percentage: 0 green (<70), 1 amber (70–90), 2 red (>90).
func Level(pct float64) int {
	switch {
	case pct > 90:
		return 2
	case pct >= 70:
		return 1
	default:
		return 0
	}
}

var (
	// "     LUT4                      12"  (yosys <= 0.3x)
	statNameCount = regexp.MustCompile(`^\s+(\$?[A-Za-z_][\w$]*)\s+(\d+)\s*$`)
	// "         12   LUT4" or "  12   1.2E+03   LUT4" (yosys >= 0.4x)
	statCountName = regexp.MustCompile(`^\s+(\d+)\s+(?:[\d.Ee+\-]+\s+)?(\$?[A-Za-z_][\w$]*)\s*$`)
)

// ParseYosysStat extracts LUT/DFF/BRAM counts from yosys `stat` output for the
// synth_xilinx flow (LUT1..6, FD*E flip-flops, RAMB18/36, CARRY4/8). When the
// output contains several modules, the last block (the flattened top) wins.
func ParseYosysStat(r io.Reader) Utilization {
	u := Utilization{}
	cur := Utilization{}
	seen := false
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(strings.TrimSpace(line), "=== ") {
			if seen {
				u = cur
			}
			cur = Utilization{}
			continue
		}
		var name string
		var n int
		if m := statNameCount.FindStringSubmatch(line); m != nil {
			name = m[1]
			n, _ = strconv.Atoi(m[2])
		} else if m := statCountName.FindStringSubmatch(line); m != nil {
			name = m[2]
			n, _ = strconv.Atoi(m[1])
		} else {
			continue
		}
		up := strings.ToUpper(strings.TrimPrefix(name, "$"))
		switch {
		case strings.HasPrefix(up, "LUT"):
			cur.LUT += n
			seen = true
		case strings.HasPrefix(up, "FD") || strings.HasPrefix(up, "_DFF") || strings.HasPrefix(up, "DFF") || strings.HasPrefix(up, "_SDFF") || strings.HasPrefix(up, "_ALDFF"):
			cur.DFF += n
			seen = true
		case strings.HasPrefix(up, "RAMB18"):
			cur.BRAMBits += n * 18 * 1024
			seen = true
		case strings.HasPrefix(up, "RAMB36"):
			cur.BRAMBits += n * 36 * 1024
			seen = true
		case strings.HasPrefix(up, "CARRY"):
			cur.Carry += n
			seen = true
		}
	}
	if seen {
		if cur.LUT+cur.DFF+cur.BRAMBits+cur.Carry > 0 {
			u = cur
		}
		u.Source = "yosys stat (pre-PnR estimate)"
	}
	return u
}

// eda-placer resource report patterns.
//
// TODO(verify-against-local-goconfigure): the exact layout of
// resource-utilization-report.log is not public. These patterns accept the
// common "<name> : used / total", "<name> used X of Y" and table forms.
var (
	rptLUT  = regexp.MustCompile(`(?i)\b(?:LUT[s0-9]*|look[- ]?up tables?)\b[^0-9\n]*?(\d+)\s*(?:/|of|out of)\s*(\d+)`)
	rptDFF  = regexp.MustCompile(`(?i)\b(?:DFFs?|FFs?|flip[- ]?flops?|registers?)\b[^0-9\n]*?(\d+)\s*(?:/|of|out of)\s*(\d+)`)
	rptBRAM = regexp.MustCompile(`(?i)\b(?:BRAMs?|block ?rams?|memory)\b[^0-9\n]*?(\d+)\s*(?:/|of|out of)\s*(\d+)\s*(k?b(?:its)?)?`)
	rptFmax = regexp.MustCompile(`(?i)\b(?:f\s*max|max(?:imum)?\s+freq(?:uency)?)\b[^0-9\n]*([\d.]+)\s*MHz`)
	rptMet  = regexp.MustCompile(`(?i)\btiming\b.*\b(met|pass(?:ed)?)\b|\ball constraints (?:are )?met\b`)
	rptFail = regexp.MustCompile(`(?i)\btiming\b.*\b(violat\w*|fail(?:ed)?|not met)\b|\bnegative slack\b`)
)

// ParsePnRReport parses eda-placer's resource/timing reports.
func ParsePnRReport(r io.Reader) Utilization {
	u := Utilization{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if m := rptLUT.FindStringSubmatch(line); m != nil && u.LUT == 0 {
			u.LUT, _ = strconv.Atoi(m[1])
			u.Source = "eda-placer report"
		}
		if m := rptDFF.FindStringSubmatch(line); m != nil && u.DFF == 0 {
			u.DFF, _ = strconv.Atoi(m[1])
			u.Source = "eda-placer report"
		}
		if m := rptBRAM.FindStringSubmatch(line); m != nil && u.BRAMBits == 0 {
			n, _ := strconv.Atoi(m[1])
			total, _ := strconv.Atoi(m[2])
			unit := strings.ToLower(m[3])
			switch {
			case strings.HasPrefix(unit, "k"):
				n *= 1024
			case unit == "" && total > 0 && total <= 64:
				// block count (e.g. "BRAM 1 / 8" of 4 kb blocks)
				n *= CapBRAMBits / total
			}
			u.BRAMBits = n
			u.Source = "eda-placer report"
		}
		if m := rptFmax.FindStringSubmatch(line); m != nil {
			u.FmaxMHz, _ = strconv.ParseFloat(m[1], 64)
		}
		if rptFail.MatchString(line) {
			f := false
			u.TimingMet = &f
		} else if rptMet.MatchString(line) && u.TimingMet == nil {
			t := true
			u.TimingMet = &t
		}
	}
	return u
}

// Real eda-placer (EFLX compiler, Go Configure v6) report formats, verified
// against PNR_RESOURCE.log / PNR_TIMING.log from an actual run:
//
//	38 RBB LUTs utilized (up to 4 per RBB)
//	33 RBB FFs utilized (up to 4 pairs per RBB)
//	140 Logic 6-LUT RBBs            (floorplan totals section)
//	clk  clk  <UDEF_clk>  (auto) 2000  (0,1000)  10008  99.920   (timing table)
var (
	eflxLUT     = regexp.MustCompile(`^\s*(\d+)\s+RBB LUTs utilized`)
	eflxFF      = regexp.MustCompile(`^\s*(\d+)\s+RBB FFs utilized`)
	eflxRBB     = regexp.MustCompile(`^\s*(\d+)\s+Logic 6-LUT RBBs\s*$`)
	eflxMemBits = regexp.MustCompile(`(?i)(\d+)\s+(?:RAM|BRAM|memory)\s+bits? utilized`)
	eflxFreq    = regexp.MustCompile(`Achievable Frequency\(MHz\)`)
	eflxRow     = regexp.MustCompile(`^\s*\S+\s+\S+\s+<[^>]*>\s+(?:\(auto\)\s+)?(\d+)\s+\S+\s+(\d+)\s+([\d.]+)\s*$`)
)

// ParseEFLXResource parses eda-placer's PNR_RESOURCE.log.
func ParseEFLXResource(r io.Reader) Utilization {
	u := Utilization{}
	sc := bufio.NewScanner(r)
	inTotals := false
	for sc.Scan() {
		line := sc.Text()
		if strings.Contains(line, "Total EFLX resources") {
			inTotals = true
		}
		if m := eflxLUT.FindStringSubmatch(line); m != nil {
			u.LUT, _ = strconv.Atoi(m[1])
			u.Source = "eda-placer PNR_RESOURCE.log"
		}
		if m := eflxFF.FindStringSubmatch(line); m != nil {
			u.DFF, _ = strconv.Atoi(m[1])
			u.Source = "eda-placer PNR_RESOURCE.log"
		}
		if m := eflxMemBits.FindStringSubmatch(line); m != nil {
			u.BRAMBits, _ = strconv.Atoi(m[1])
		}
		if m := eflxRBB.FindStringSubmatch(line); m != nil && inTotals {
			n, _ := strconv.Atoi(m[1])
			u.LUTCap, u.DFFCap = 4*n, 4*n // "up to 4 per RBB"
		}
	}
	return u
}

// ParseEFLXTiming parses the clock table in eda-placer's PNR_TIMING.log.
// The constrained period is "(auto)" unless an SDC is given, so timing is
// only reported as met/failed when an explicit constraint exists.
func ParseEFLXTiming(r io.Reader) (fmax float64, met *bool) {
	sc := bufio.NewScanner(r)
	inTable := false
	for sc.Scan() {
		line := sc.Text()
		if eflxFreq.MatchString(line) {
			inTable = true
			continue
		}
		if !inTable {
			continue
		}
		m := eflxRow.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		f, _ := strconv.ParseFloat(m[3], 64)
		if fmax == 0 || f < fmax { // slowest clock bounds the design
			fmax = f
		}
		if !strings.Contains(line, "(auto)") {
			want, _ := strconv.Atoi(m[1])
			got, _ := strconv.Atoi(m[2])
			ok := got <= want
			if met == nil || !ok {
				met = &ok
			}
		}
	}
	return fmax, met
}

// ReadPnRReports reads whatever post-PnR reports exist in buildDir.
func ReadPnRReports(buildDir string) Utilization {
	var u Utilization
	if f, err := os.Open(filepath.Join(buildDir, "PNR_RESOURCE.log")); err == nil {
		u = ParseEFLXResource(f)
		f.Close()
	} else {
		for _, rep := range []string{"resource-utilization-report.log", "FPGA_resource-utilization-report.log"} {
			if f, err := os.Open(filepath.Join(buildDir, rep)); err == nil {
				u = ParsePnRReport(f)
				f.Close()
				break
			}
		}
	}
	if f, err := os.Open(filepath.Join(buildDir, "PNR_TIMING.log")); err == nil {
		fmax, met := ParseEFLXTiming(f)
		f.Close()
		if fmax > 0 {
			u.FmaxMHz, u.TimingMet = fmax, met
			if u.Source == "" {
				u.Source = "eda-placer PNR_TIMING.log"
			}
		}
	}
	return u
}

// Merge prefers post-PnR numbers but fills gaps from synthesis.
func Merge(pnr, synth Utilization) Utilization {
	if !pnr.Known() {
		return synth
	}
	if pnr.LUT == 0 {
		pnr.LUT = synth.LUT
	}
	if pnr.DFF == 0 {
		pnr.DFF = synth.DFF
	}
	if pnr.BRAMBits == 0 {
		pnr.BRAMBits = synth.BRAMBits
	}
	if pnr.Carry == 0 {
		pnr.Carry = synth.Carry
	}
	return pnr
}
