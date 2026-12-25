package blackboxwords

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

// The number and text rules of the screen's JavaScript, where Go's own differ.

const maxText = 60

// jsRound is Math.round: the nearest whole number, halves going up.
func jsRound(v float64) float64 {
	f := math.Floor(v)
	if v-f >= 0.5 {
		f++
	}
	return f
}

// number prints a number as JavaScript does (the values here are far below where it switches to exponents).
func number(v float64) string {
	if v == 0 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// toFixed is Number.prototype.toFixed: the exact value of the double, a tie going away from zero (Go rounds a tie to even).
func toFixed(v float64, digits int) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return number(v)
	}
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
	r := new(big.Rat).SetFloat64(math.Abs(v))
	r.Mul(r, new(big.Rat).SetInt(scale)).Add(r, big.NewRat(1, 2))
	s := new(big.Int).Quo(r.Num(), r.Denom()).String()
	if digits > 0 {
		if len(s) <= digits {
			s = strings.Repeat("0", digits+1-len(s)) + s
		}
		s = s[:len(s)-digits] + "." + s[len(s)-digits:]
	}
	if v < 0 {
		s = "-" + s
	}
	return s
}

// trim is Number(n.toFixed(d)).toLocaleString('en-US'): no trailing zeros, thousands in commas.
func trim(v float64, digits int) string {
	s := toFixed(v, digits)
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	whole, part, _ := strings.Cut(s, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if part = strings.TrimRight(part, "0"); part != "" {
		whole += "." + part
	}
	return sign + whole
}

func plain(v float64) string {
	switch a := math.Abs(v); {
	case a >= 1000:
		return trim(v, 0)
	case a >= 10:
		return trim(v, 1)
	}
	return trim(v, 2)
}

func scaled(v, base float64, names []string) string {
	a, i := math.Abs(v), 0
	for a >= base && i < len(names)-1 {
		a /= base
		i++
	}
	digits := 0
	switch {
	case a < 10 && i > 0:
		digits = 2
	case a < 100 && i > 0:
		digits = 1
	case i == 0 && a < 10:
		digits = 2
	}
	sign := ""
	if v < 0 {
		sign = "-"
	}
	return sign + trim(a, digits) + " " + names[i]
}

// formatValue is formatValue in web/src/lib/blackboxSeries.ts.
func formatValue(unit string, v float64) string {
	switch unit {
	case "pct":
		return plain(v) + " %"
	case "bytes":
		return scaled(v, 1024, []string{"B", "KB", "MB", "GB", "TB"})
	case "bytesPerSec":
		return scaled(v, 1024, []string{"B/s", "KB/s", "MB/s", "GB/s"})
	case "ms":
		if math.Abs(v) >= 1000 {
			return trim(v/1000, 2) + " s"
		}
		return plain(v) + " ms"
	case "sec":
		if math.Abs(v) >= 3600 {
			return trim(v/3600, 1) + " h"
		}
		if math.Abs(v) >= 60 {
			return trim(v/60, 1) + " min"
		}
		return plain(v) + " s"
	case "perSec":
		return plain(v) + " /s"
	}
	return plain(v)
}

func lengthWords(seconds float64) string {
	s := math.Max(0, jsRound(seconds))
	switch {
	case s < 90:
		return number(s) + " s"
	case s < 5400:
		return number(jsRound(s/60)) + " min"
	}
	digits := 1
	if math.Mod(s, 3600) < 360 {
		digits = 0
	}
	return toFixed(s/3600, digits) + " h"
}

// bytesWords is the size of a crash dump.
func bytesWords(n float64) string {
	if n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return ""
	}
	units := []string{"B", "KB", "MB", "GB"}
	v, i := n, 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if i == 0 || v >= 100 {
		return number(jsRound(v)) + " " + units[i]
	}
	short, _ := strconv.ParseFloat(toFixed(v, 1), 64)
	return number(short) + " " + units[i]
}

// jsSpace is what \s and trim() take as white space in JavaScript.
func jsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00a0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// safeText is safeText in web/src/lib/blackboxHappened.ts: text from the recorded PC made safe to show. It also drops the other
// invisible format characters (Unicode Cf), which show nothing on screen but must not reach an agent.
func safeText(raw string, max int) string {
	s := strings.Map(func(r rune) rune {
		switch {
		case r <= 0x1f || (r >= 0x7f && r <= 0x9f) || (r >= 0x200b && r <= 0x200f) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) || r == 0xfeff:
			return ' '
		case unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, raw)
	if cut := strings.LastIndexAny(s, `/\`); cut >= 0 {
		s = s[cut+1:]
	}
	s = strings.Join(strings.FieldsFunc(s, jsSpace), " ")
	// The screen counts and cuts in UTF-16 units.
	if u := utf16.Encode([]rune(s)); len(u) > max {
		return string(utf16.Decode(u[:max-1])) + "…"
	}
	return s
}
