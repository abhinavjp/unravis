package secretscrub

import "strings"

// launchMarker is the start of the one-time sign-in link the app prints and logs ("http://127.0.0.1:18765/launch?c=<code>"). Until it is
// used or expires (10 minutes) the code is a credential, so it is masked wherever it appears, in the app's own log and in every reader
// that shows a log (BL-1022). The rule is static: it does not depend on the in-process list of codes the app log keeps, which is empty
// in a reader process.
const launchMarker = "launch?c="

// maskLaunchLink replaces the code after "launch?c=" (letters, digits and the URL-safe characters) with mask. Matching ignores case.
func maskLaunchLink(s, mask string) string {
	if len(s) < len(launchMarker)+1 {
		return s
	}
	low := lowerASCII(s)
	if !strings.Contains(low, launchMarker) {
		return s
	}
	var b strings.Builder
	pos := 0
	for {
		i := strings.Index(low[pos:], launchMarker)
		if i < 0 {
			break
		}
		start := pos + i + len(launchMarker)
		end := start
		for end < len(s) && isLaunchCodeByte(s[end]) {
			end++
		}
		b.WriteString(s[pos:start])
		if end > start {
			b.WriteString(mask)
		}
		pos = end
	}
	b.WriteString(s[pos:])
	return b.String()
}

func isLaunchCodeByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~' || c == '%'
}

