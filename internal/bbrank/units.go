package bbrank

import (
	"math"
	"strconv"
)

// unitPct is the unit of a percentage.
const unitPct = "pct"

// unitSteps is the smallest change, per unit, that can count as a move (spec REQ-005). A figure must move by at
// least this much as well as by the factor rule (a percentage: by this much alone), so a figure that idles near zero does not rank first on noise. The
// values are starting points; packet P-08 tunes them on live data.
var unitSteps = map[string]float64{
	unitPct:       10,       // percentage points; the only test for a percentage (decision D-5)
	"bytes":       16777216, // 16 MiB
	"bytesPerSec": 1048576,  // 1 MiB per second
	"us":          5000,
	"ms":          5,
	"sec":         1,
	"perSec":      1,
	"count":       1,
}

// defaultStep is the step of any unit the table does not name.
const defaultStep = 1.0

// stepFor returns the step of a unit.
func stepFor(unit string) float64 {
	if s, ok := unitSteps[unit]; ok {
		return s
	}
	return defaultStep
}

// round4 rounds v to 4 significant digits, the precision of every number in the answer (REQ-011).
func round4(v float64) float64 {
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return v
	}
	r, err := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 4, 64), 64)
	if err != nil {
		return v
	}
	return r
}

// num prints a number with at most 4 significant digits and no exponent for the sizes a figure has.
func num(v float64) string {
	return strconv.FormatFloat(round4(v), 'f', -1, 64)
}

// valueText names a value with its unit in plain words, for example "45.2%", "16 MiB" or "12 milliseconds". A count,
// and a figure with no unit, carry no unit word; the sentence names it once after the label (unitNote).
func valueText(v float64, unit string) string {
	switch unit {
	case "pct":
		return num(v) + "%"
	case "bytes":
		return bytesText(v)
	case "bytesPerSec":
		return bytesText(v) + " per second"
	case "us":
		return num(v) + " microseconds"
	case "ms":
		return num(v) + " milliseconds"
	case "sec":
		return num(v) + " seconds"
	case "perSec":
		return num(v) + " per second"
	case "count", "":
		return num(v)
	default:
		return num(v) + " " + unit
	}
}

// unitNote is put after the label when the values carry no unit word of their own. A figure with no unit is named as
// such rather than guessed to be a count (REQ-013: the unit is named).
func unitNote(unit string) string {
	switch unit {
	case "count":
		return " (a count)"
	case "":
		return " (a number with no unit)"
	}
	return ""
}

func bytesText(v float64) string {
	names := []string{"bytes", "KiB", "MiB", "GiB", "TiB"}
	a := math.Abs(v)
	i := 0
	for a >= 1024 && i < len(names)-1 {
		a /= 1024
		v /= 1024
		i++
	}
	return num(v) + " " + names[i]
}
