package pull

import (
	"regexp"

	"api-audit-explorer/internal/evidence"
)

// Bump scrubRev when scrub rules change so older copies are not reused.
const scrubRev = 2

// redisWord is one word the way Redis and redis-cli write it: in quotes (it can then hold spaces and escaped quotes), or plain.
const redisWord = `(?:"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|\S+)`

// Extra rules per kind, on top of evidence.ScrubSecrets. Redis logs and slowlogs can carry the password of an AUTH command, a config line or
// an ACL user. A command can be written with every word in quotes ("config" "set" "requirepass" "..."), as MONITOR and the slow log do.
var kindScrubbers = map[string][]*regexp.Regexp{
	"redis": {
		regexp.MustCompile(`(?i)\b(?:requirepass|masterauth|masteruser|tls-(?:client-)?key-file-pass)["']?\s+` + redisWord),
		regexp.MustCompile(`(?i)\bauth-pass["']?\s+` + redisWord + `\s+` + redisWord), // sentinel auth-pass <master> <password>
		regexp.MustCompile(`(?i)"auth"(?:\s+"(?:[^"\\]|\\.)*"){1,2}`),
		regexp.MustCompile(`(?i)\bAUTH\s+` + redisWord + `(?:\s+` + redisWord + `)?`),
		// An ACL user: from its first password rule (>password, <password, #hash, !hash) nothing of the line is kept.
		regexp.MustCompile(`(?i)\b(?:setuser["']?|user)\s+` + redisWord + `(?:\s+` + redisWord + `)*?\s+["']?[<>#!]\S.*`),
	},
}

// scrubLine removes secrets from one line. ok is false when the scrubber itself failed: the caller must drop the line (fail closed).
func scrubLine(kind, line string) (out string, changed bool, ok bool) {
	defer func() {
		if recover() != nil {
			out, changed, ok = "", false, false
		}
	}()
	out = evidence.ScrubSecrets(line)
	for _, re := range kindScrubbers[kind] {
		out = re.ReplaceAllString(out, "[removed]")
	}
	return out, out != line, true
}
