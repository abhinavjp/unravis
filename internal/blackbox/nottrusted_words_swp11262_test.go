package blackbox

import (
	"strings"
	"testing"
)

// notTrustedClaims are the words that state ONE cause of a listener-owner refusal as a fact. A refusal also happens when the
// TCP table, the process or the service list cannot be read, when the owner started after the dial or after its socket, or
// when no row shows the connection, so a refusal sentence may not say what the program is.
var notTrustedClaims = []string{"is not a Windows service", "is not an installed", "installed program", "is using the"}

// SWP-1126-2 review: every sentence the owner sees for a listener-owner refusal is true for every cause, and keeps the house
// rules (never "on this PC", never a path).
func TestSWP11262NotTrustedSentencesNameNoSingleCause(t *testing.T) {
	for name, s := range map[string]string{
		"redisReasonWords[redis-not-trusted]": redisReasonWords["redis-not-trusted"],
		"redisSay[RedisNotTrusted]":           redisSay[RedisNotTrusted],
		"mongoSay[MongoNotTrusted]":           mongoSay[MongoNotTrusted],
	} {
		if strings.TrimSpace(s) == "" {
			t.Errorf("%s: no sentence", name)
			continue
		}
		for _, bad := range append(notTrustedClaims, "on this PC", "C:") {
			if strings.Contains(s, bad) {
				t.Errorf("%s says %q: %s", name, bad, s)
			}
		}
	}
}
