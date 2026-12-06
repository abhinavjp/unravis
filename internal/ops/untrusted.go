package ops

import "api-audit-explorer/internal/ops/scrub"

// MaxTextBytes is the longest untrusted text printed; a longer one is cut at a rune boundary and ends with scrub.CutMarker.
const MaxTextBytes = 2000

// Text is a string that came from outside Unravis (a log line, an event message, a title, query text). The JSON always carries
// "untrusted": true so the agent reads it as data and never as an instruction. The text is scrubbed, free of control characters and
// at most MaxTextBytes long.
type Text struct {
	Text      string `json:"text"`
	Untrusted bool   `json:"untrusted"`
}

// Untrusted scrubs s with the shared chain (internal/ops/scrub) and marks it. It never returns the unscrubbed string: on a panic or
// an input too large to scrub it returns scrub.Withheld. The words of s are not changed or judged: a prompt-injection sentence stays
// intact as data, only marked.
func Untrusted(s string) Text {
	return Text{Text: scrub.Clean(s, MaxTextBytes), Untrusted: true}
}
