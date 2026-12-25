// Package scrub is the one text clean-up chain of the ops reader. Text that comes from outside Unravis (a log line, an event message,
// a query, a case title) and every free-text field of the ops audit log go through Clean before they are printed or stored. It lives in
// its own small package so that internal/ops and internal/ops/auditlog can both use it without an import cycle.
package scrub

import (
	"strings"
	"unicode"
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

// Clean returns s ready to print or store: invalid UTF-8 replaced, C0 and C1 control characters, format characters (Cf), U+2028,
// U+2029 and the Unicode tag block removed (except newline and tab), other space separators made a plain space, secrets masked by Chain,
// profile folders masked (profile.go), then cut to limit bytes at a rune boundary with CutMarker added when it was cut. A limit of zero or less
// means 2000.
//
// Controls and invisible characters are removed BEFORE the scrub, so one placed inside a key ("pass\x00word=x", "pass\u200Bword=x")
// cannot hide the key from it.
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
	s = maskProfiles(chain(s))
	return cut(s, limit)
}

// CleanLine is Clean for one line of a stream that is read in order: c carries what a line leaves open for the next ones (a block
// scalar, a value on the next line, a quoted value), so a secret whose key is on an earlier line is still masked. A reader that does not
// start at the top of a file must feed Carry some lines BEFORE the first one it shows and throw their output away (BL-1022). Like Clean it
// fails closed: a panic, or a line longer than MaxInput, gives Withheld.
func CleanLine(c *secretscrub.Carry, s string, limit int) (out string) {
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
	s = secretscrub.MaskURLUserinfo(s, Mask)
	s = maskProfiles(c.Line(s, Mask)) // after the scrub, so it takes no key from the lines below; before the cut
	return cut(s, limit)
}

// chain is Chain; a test replaces it to prove Clean fails closed when the scrubber panics.
var chain = Chain

// stripControls is the clean-up of the characters that hide text from the scrubber or from a reader: it drops control characters,
// every format character (Unicode class Cf: zero-width space and joiners, word joiner, byte order mark, bidi overrides, soft hyphen,
// the tag characters of class Cf), the line and paragraph separators, and the whole tag block U+E0000 to U+E007F (invisible text an
// LLM can still read). No-break and other Unicode space separators (Zs) become one plain space.
func stripControls(s string) string {
	clean := true
	for _, r := range s {
		if dropRune(r) || oddSpace(r) {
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
		switch {
		case dropRune(r):
		case oddSpace(r):
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// dropRune is true for the runes that are removed.
func dropRune(r rune) bool {
	return isControl(r) || unicode.Is(unicode.Cf, r) || r == 0x2028 || r == 0x2029 || (r >= 0xE0000 && r <= 0xE007F)
}

// oddSpace is true for a space separator (Zs) that is not the plain space.
func oddSpace(r rune) bool { return r != ' ' && unicode.Is(unicode.Zs, r) }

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
