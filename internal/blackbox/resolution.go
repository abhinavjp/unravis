package blackbox

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// The resolution argument of a read (BL-1009, owner decision D-2 C). Every door (the series route, the MCP tool, the CLI
// flag, Code mode) reads it with ParseResolution, so they accept and refuse the same words with the same sentence.
const (
	ResolutionRaw    = "raw"    // every reading; the default when the argument is absent
	ResolutionAuto   = "auto"   // Unravis picks by the length of the window (Resolution.For)
	ResolutionMinute = "minute" // the per-minute summaries; the same as 1
	// MaxResolutionMinutes is the widest step a caller may ask for.
	MaxResolutionMinutes = 60
	// AutoSummaryOver is the window length above which auto reads the per-minute summaries. At or under it auto reads
	// every reading: a short window is cheap raw and keeps what a summary does not hold.
	AutoSummaryOver = 2 * time.Hour
	// ResolutionRefusal is the one sentence every door answers a value it does not accept with.
	ResolutionRefusal = "resolution: raw, auto, or 1 to 60 minutes"
)

// ErrResolution is the refusal of ParseResolution. Its text is ResolutionRefusal.
var ErrResolution = errors.New(ResolutionRefusal)

// Resolution is a parsed resolution argument.
type Resolution struct {
	// Mode is ResolutionRaw, ResolutionAuto or ResolutionMinute.
	Mode string
	// Minutes is the asked step, 1 to 60, when Mode is ResolutionMinute; else 0.
	Minutes int
}

// ParseResolution reads a resolution argument: "raw", "auto", "minute" (1), or a whole number of minutes from 1 to 60.
// Absent ("") is raw: every reading stays the default. Letter case and spaces around the word do not matter (the Salt
// module is stricter: it takes the exact word). Anything else ("0", "61", "5m", "1.5") is refused with ErrResolution.
func ParseResolution(s string) (Resolution, error) {
	switch v := strings.ToLower(strings.TrimSpace(s)); v {
	case "", ResolutionRaw:
		return Resolution{Mode: ResolutionRaw}, nil
	case ResolutionAuto:
		return Resolution{Mode: ResolutionAuto}, nil
	case ResolutionMinute:
		return Resolution{Mode: ResolutionMinute, Minutes: 1}, nil
	default:
		if len(v) > 2 || strings.HasPrefix(v, "+") {
			return Resolution{}, ErrResolution
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxResolutionMinutes {
			return Resolution{}, ErrResolution
		}
		return Resolution{Mode: ResolutionMinute, Minutes: n}, nil
	}
}

// For settles auto for a window of the given length: the per-minute summaries when it is longer than AutoSummaryOver,
// every reading otherwise. raw and a number of minutes come back as they are.
func (r Resolution) For(window time.Duration) Resolution {
	if r.Mode != ResolutionAuto {
		return r
	}
	if window > AutoSummaryOver {
		return Resolution{Mode: ResolutionMinute, Minutes: 1}
	}
	return Resolution{Mode: ResolutionRaw}
}

// String is the word a door sends on: "raw", "auto", "minute" (one minute) or the number of minutes.
func (r Resolution) String() string {
	if r.Mode == ResolutionMinute && r.Minutes > 1 {
		return strconv.Itoa(r.Minutes)
	}
	return r.Mode
}
