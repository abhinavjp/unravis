package main

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// SWP-1126-2 review: the helper's listener-owner refusal sentences are true for every refusal cause (a table, process or
// service list that cannot be read, an owner younger than the dial or its socket, no row), keep the house rules, and the
// Redis one is the same text as the app's copy.
func TestSWP11262HelperNotTrustedSentencesNameNoSingleCause(t *testing.T) {
	app, ok := blackbox.RedisReasonWords(reasonRedisNotTrusted)
	if !ok || app != redisReasonSentences[reasonRedisNotTrusted] {
		t.Errorf("redis-not-trusted: helper %q, app %q", redisReasonSentences[reasonRedisNotTrusted], app)
	}
	for name, s := range map[string]string{
		reasonRedisNotTrusted:        redisReasonSentences[reasonRedisNotTrusted],
		reasonFetchNotTrusted:        sqlReasonSentences[reasonFetchNotTrusted],
		bbsql.CodeListenerNotTrusted: bbsql.ListenerNotTrustedText,
	} {
		if strings.TrimSpace(s) == "" {
			t.Errorf("%s: no sentence", name)
			continue
		}
		for _, bad := range []string{"is not a Windows service", "is not an installed", "installed program", "is using the", "on this PC", "C:"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s says %q: %s", name, bad, s)
			}
		}
	}
}
