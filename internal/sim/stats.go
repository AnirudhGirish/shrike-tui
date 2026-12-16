package sim

import (
	"fmt"
	"sort"
	"strconv"
)

// Stats summarises one signal over the whole dump, for the info line under
// the waveforms: how often it changes and, for a single bit, its edges,
// period and duty cycle.
type Stats struct {
	Transitions int
	Rises       int
	Falls       int
	Period      uint64  // median time between rising edges (0: fewer than 2)
	Steady      bool    // rising edges come at a constant interval
	HighFrac    float64 // fraction of known time spent at 1 (1-bit only)
	Unknown     uint64  // time with an x or z value
	UnknownTo   uint64  // end of the first x/z stretch that starts at 0
	First       string  // first value
	Last        string  // last value
}

// SignalStats computes Stats for s. The end of the dump is s.End.
func SignalStats(s *Signal) Stats {
	st := Stats{Transitions: s.Transitions()}
	if len(s.Changes) == 0 {
		return st
	}
	st.First = s.Changes[0].Value
	st.Last = s.Changes[len(s.Changes)-1].Value
	end := max(s.End, s.Changes[len(s.Changes)-1].Time)
	var rises []uint64
	var high, known uint64
	leadingUnknown := true
	for i, c := range s.Changes {
		next := end
		if i+1 < len(s.Changes) {
			next = s.Changes[i+1].Time
		}
		dur := next - c.Time
		if hasXZ(c.Value) {
			st.Unknown += dur
			if leadingUnknown {
				st.UnknownTo = next
			}
		} else {
			leadingUnknown = false
			known += dur
			if c.Value == "1" {
				high += dur
			}
		}
		if i == 0 || c.Value == s.Changes[i-1].Value {
			continue
		}
		prev := s.Changes[i-1].Value
		switch {
		case prev == "0" && c.Value == "1":
			st.Rises++
			rises = append(rises, c.Time)
		case prev == "1" && c.Value == "0":
			st.Falls++
		}
	}
	if s.Width <= 1 && known > 0 {
		st.HighFrac = float64(high) / float64(known)
	}
	if len(rises) >= 2 {
		gaps := make([]uint64, len(rises)-1)
		for i := 1; i < len(rises); i++ {
			gaps[i-1] = rises[i] - rises[i-1]
		}
		sort.Slice(gaps, func(i, j int) bool { return gaps[i] < gaps[j] })
		st.Period = gaps[len(gaps)/2]
		st.Steady = gaps[0] == gaps[len(gaps)-1]
	}
	return st
}

func hasXZ(v string) bool {
	for _, c := range v {
		switch c {
		case 'x', 'X', 'z', 'Z':
			return true
		}
	}
	return false
}

// Frequency formats 1/period, with period in dump time units, as Hz, kHz,
// MHz or GHz. It returns "" when the timescale is unknown.
func (d *VCD) Frequency(period uint64) string {
	fs := d.unitFS()
	if period == 0 || fs == 0 {
		return ""
	}
	hz := 1e15 / (float64(period) * float64(fs))
	for _, u := range []struct {
		div  float64
		name string
	}{{1e9, "GHz"}, {1e6, "MHz"}, {1e3, "kHz"}, {1, "Hz"}} {
		if hz >= u.div {
			return trimFloat(hz/u.div) + " " + u.name
		}
	}
	return fmt.Sprintf("%.3g Hz", hz)
}

// trimFloat writes f with 4 significant digits and no trailing zeros.
func trimFloat(f float64) string { return strconv.FormatFloat(f, 'g', 4, 64) }
