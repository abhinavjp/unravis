// Package scrub is the one text clean-up chain of the ops reader. Text that comes from outside Unravis (a log line, an event message,
// a query, a case title) and every free-text field of the ops audit log go through Clean before they are printed or stored. It lives in
// its own small package so that internal/ops and internal/ops/auditlog can both use it without an import cycle.
package scrub

import (
	"strings"
	"unicode/utf8"

	"api-audit-explorer/internal/secretscrub"
)

const (
	// Mask replaces the value of a secret. It is the same word the app log uses.
	Mask = "[redacted]"
	// Withheld is printed instead of a text that could not be scrubbed with confidence.
	Withheld = "[withheld]"
	// CutMarker ends a text that was cut at the limit.
	CutMarker = "…[cut]"
	// MaxInput is the longest text Clean will scrub. A longer one is withheld whole (fail closed) rather than cut first: the scrubber
	// reads values that can run to the end of the text, so what it has not seen must not be kept.
	MaxInput = 256 << 10
)

// Chain masks secrets in s with the same calls, in the same order, as the app log (internal/applog Sanitize): the login in a URL
// first, then secretscrub.Mask, which itself covers the KEY=value forms, JSON, XML, ADO/ODBC strings, name/value record forms and
// the command-line flags ("--password x", "-P x", "curl -u u:p"). This is the only place the ops reader chains them.
func Chain(s string) string {
	s = secretscrub.MaskURLUserinfo(s, Mask)
	return secretscrub.Mask(s, Mask)
}

// Clean returns s ready to print or store: invalid UTF-8 replaced, C0 and C1 control characters removed (except newline and tab),
// secrets masked by Chain, then cut to limit bytes at a rune boundary with CutMarker added when it was cut. A limit of zero or less
// means 2000.
//
// Controls are removed BEFORE the scrub, so a control character placed inside a key ("pass\x00word=x") cannot hide the key from it.
//
// Clean fails closed: on a panic, or a text longer than MaxInput, it returns Withheld and never the unscrubbed text.
func Clean(s string, limit int) (out string) {
	defer func() {
		if recover() != nil {
			out = Withheld
		}
	}()
	if limit <= 0 {
		limit = 2000
	}
	if len(s) > MaxInput {
		return Withheld
	}
	s = strings.ToValidUTF8(s, "�")
	s = stripControls(s)
	s = chain(s)
	return cut(s, limit)
}

// chain is Chain; a test replaces it to prove Clean fails closed when the scrubber panics.
var chain = Chain

func stripControls(s string) string {
	clean := true
	for _, r := range s {
		if isControl(r) {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if !isControl(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isControl is true for C0 (U+0000 to U+001F), DEL and C1 (U+0080 to U+009F), except newline and tab.
func isControl(r rune) bool {
	if r == '\n' || r == '\t' {
		return false
	}
	return r < 0x20 || (r >= 0x7f && r <= 0x9f)
}

func cut(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	i := limit
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i] + CutMarker
}
