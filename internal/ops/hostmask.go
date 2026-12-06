package ops

import "regexp"

// The words that replace what an answer must never carry: a path of this host, a network address, a mail address.
const (
	MaskPath    = "[path]"
	MaskAddress = "[address]"
)

// Spec section 5: an answer never includes host paths or addresses. secretscrub masks secrets; it does not know a path from a word, so
// these forms are masked here, before the text is scrubbed and marked. The rules are plain on purpose: a false hit costs a word, a
// miss costs a leak.
var (
	reURL     = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.\-]*://[^\s"'<>]+`)
	reUNC     = regexp.MustCompile(`\\\\[^\s\\"'<>|]+(?:\\[^\s\\"'<>|]*)*`)
	reWinPath = regexp.MustCompile(`[A-Za-z]:[\\/][^\s"'<>|]*`)
	// A slash path needs two parts ("/var/log"), and must start a word, so "and/or" and "1/2" are left alone.
	reUnixPath = regexp.MustCompile(`(^|[\s=("'\[,;])(/[A-Za-z0-9._@~\-]+(?:/[A-Za-z0-9._@~\-]*)+)`)
	reEmail    = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9\-]+(?:\.[A-Za-z0-9\-]+)+`)
	reIPv4     = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}(?::\d{1,5})?\b`)
	reIPv6Full = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{1,4}:){7}[0-9a-f]{1,4}\b`)
	reIPv6Zero = regexp.MustCompile(`(?i)(?:[0-9a-f]{1,4}:){1,7}:(?:[0-9a-f]{1,4}(?::[0-9a-f]{1,4}){0,6})?|::(?:[0-9a-f]{1,4}(?::[0-9a-f]{1,4}){0,6})`)
	reHostName = regexp.MustCompile(`(?i)\b[a-z0-9](?:[a-z0-9\-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9\-]*[a-z0-9])?)*\.(?:com|net|org|io|local|lan|corp|internal|intranet|gov|edu|co\.uk|uk)\b(?::\d{1,5})?`)
)

// MaskHost replaces, in free text, what names a place on this host or the network: URLs, UNC and drive paths, absolute slash paths, mail
// addresses, IPv4 and IPv6 addresses and host names under the common domains. Every other word is kept as it is.
func MaskHost(s string) string {
	if s == "" {
		return s
	}
	s = reURL.ReplaceAllString(s, MaskAddress)
	s = reUNC.ReplaceAllString(s, MaskPath)
	s = reWinPath.ReplaceAllString(s, MaskPath)
	s = reUnixPath.ReplaceAllString(s, "${1}"+MaskPath)
	s = reEmail.ReplaceAllString(s, MaskAddress)
	s = reIPv4.ReplaceAllString(s, MaskAddress)
	s = reIPv6Full.ReplaceAllString(s, MaskAddress)
	s = reIPv6Zero.ReplaceAllString(s, MaskAddress)
	s = reHostName.ReplaceAllString(s, MaskAddress)
	return s
}

// UntrustedMasked is Untrusted for text that may name a place of this host: MaskHost first, then the scrub and the mark. An answer of
// the ops reader uses this one for every free-text field.
func UntrustedMasked(s string) Text { return Untrusted(MaskHost(s)) }
