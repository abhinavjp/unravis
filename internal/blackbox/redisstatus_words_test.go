package blackbox

import (
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbredis"
)

var redisWordsNow = time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

func TestRedisWordsEveryStateHasASentence(t *testing.T) {
	states := []string{RedisOK, RedisPasswordNeeded, RedisPasswordRefused, RedisDown, RedisNotTrusted, RedisDenied,
		RedisWordNotInstalled, RedisWordUnknown, "something-new", ""}
	seen := map[string]bool{}
	for _, s := range states {
		for _, cred := range []bool{false, true} {
			for _, major := range []int{0, 3, 7} {
				w := DescribeRedis(RedisStatus{State: s, VersionMajor: major, HasCredential: cred}, redisWordsNow)
				if strings.TrimSpace(w.Say) == "" || w.State == "" {
					t.Errorf("%q cred=%v v=%d: no sentence: %+v", s, cred, major, w)
				}
				if strings.Contains(w.Say, "ACL") || strings.Contains(strings.ToLower(w.Say), "acl") {
					t.Errorf("%q: jargon in %q", s, w.Say)
				}
				seen[w.State] = true
			}
		}
	}
	for _, want := range []string{RedisOK, RedisWordNoPasswordNeeded, RedisPasswordNeeded, RedisPasswordRefused, RedisDown,
		RedisNotTrusted, RedisDenied, RedisWordTooOldForUser, RedisWordNotInstalled, RedisWordUnknown} {
		if !seen[want] {
			t.Errorf("state %q is never produced", want)
		}
	}
	if w := DescribeRedis(RedisStatus{State: "something-new"}, redisWordsNow); w.State != RedisWordUnknown {
		t.Errorf("an unknown word passed through: %+v", w)
	}
	// The three states that need a user get the script (version 6 and up); nothing else does.
	for _, s := range states {
		w := DescribeRedis(RedisStatus{State: s, VersionMajor: 7, HasCredential: true}, redisWordsNow)
		want := s == RedisPasswordNeeded || s == RedisPasswordRefused || s == RedisDenied
		if w.ShowScript != want {
			t.Errorf("%q: showScript = %v, want %v", s, w.ShowScript, want)
		}
	}
	// Updated for P15: an unknown version (0) no longer offers the script, see TestRedisWordsUnknownVersionHoldsScriptBack.
	if w := DescribeRedis(RedisStatus{State: RedisPasswordNeeded}, redisWordsNow); w.ShowScript || w.AclPossible {
		t.Errorf("version not read must not offer the script: %+v", w)
	}
	// ok with no saved credential is "no password needed"; with one it stays ok.
	if w := DescribeRedis(RedisStatus{State: RedisOK}, redisWordsNow); w.State != RedisWordNoPasswordNeeded {
		t.Errorf("ok without credential: %+v", w)
	}
	// A lastOK ahead of the clock is not shown.
	future := redisWordsNow.Add(time.Hour)
	if w := DescribeRedis(RedisStatus{State: RedisOK, LastOK: &future}, redisWordsNow); w.LastOK != nil {
		t.Errorf("a future lastOK was kept: %+v", w)
	}
}

func TestRedisWordsTooOldHasNoScript(t *testing.T) {
	for _, s := range []string{RedisPasswordNeeded, RedisPasswordRefused, RedisDenied} {
		w := DescribeRedis(RedisStatus{State: s, VersionMajor: 3}, redisWordsNow)
		if w.State != RedisWordTooOldForUser || w.ShowScript || w.AclPossible || w.Version != 3 {
			t.Errorf("%s on Redis 3: %+v", s, w)
		}
	}
	if w := DescribeRedis(RedisStatus{State: RedisDenied, VersionMajor: 6}, redisWordsNow); !w.ShowScript || !w.AclPossible {
		t.Errorf("Redis 6 has users: %+v", w)
	}
	if w := DescribeRedis(RedisStatus{State: RedisDown, VersionMajor: 3}, redisWordsNow); w.State != RedisDown || w.AclPossible {
		t.Errorf("down keeps its word: %+v", w)
	}
}

func TestRedisWordsUnknownVersionHoldsScriptBack(t *testing.T) {
	for _, s := range []string{RedisPasswordNeeded, RedisPasswordRefused, RedisDenied} {
		w := DescribeRedis(RedisStatus{State: s}, redisWordsNow)
		if w.State != s || w.ShowScript || w.AclPossible {
			t.Errorf("%s, version unknown: %+v", s, w)
		}
		if !strings.Contains(w.Say, "read the Redis version") || strings.Contains(w.Say, "script below") {
			t.Errorf("%s, version unknown: wording %q", s, w.Say)
		}
		if k := DescribeRedis(RedisStatus{State: s, VersionMajor: 7}, redisWordsNow); !k.ShowScript || strings.Contains(k.Say, "read the Redis version") {
			t.Errorf("%s, Redis 7: %+v", s, k)
		}
	}
}

func TestRedisAclScriptMatchesAllowlist(t *testing.T) {
	script := RedisAclScript()
	var create string
	for _, line := range strings.Split(script, "\n") {
		if strings.HasPrefix(line, "ACL SETUSER ") {
			create = line
		}
	}
	if create == "" || !strings.Contains(create, ">PASTE_A_PASSWORD") || !strings.Contains(script, "ACL DELUSER "+RedisAclUser) {
		t.Fatalf("script: %q", script)
	}
	fields := strings.Fields(create)
	if len(fields) < 7 || fields[2] != RedisAclUser || fields[3] != "reset" || fields[4] != "on" || fields[6] != "-@all" {
		t.Fatalf("create line: %q", create)
	}
	var rules []string
	for _, f := range fields[5:] {
		switch {
		case f == "-@all" || f == ">PASTE_A_PASSWORD":
		case strings.HasPrefix(f, "+"):
			rules = append(rules, f)
			if bbredis.Allowed(strings.Split(f[1:], "|")) != nil {
				t.Errorf("%q is not a command the allowlist permits", f)
			}
		default:
			t.Errorf("unexpected text %q in the create line", f)
		}
	}
	if got, want := strings.Join(rules, " "), "+ping +info +slowlog|get +latency|latest +client|list +cluster|info"; got != want {
		t.Errorf("rules = %q, want %q", got, want)
	}
	// The only ">" word is the placeholder; no real-looking secret text is anywhere else.
	for _, f := range strings.Fields(script) {
		if strings.HasPrefix(f, ">") && f != ">PASTE_A_PASSWORD" {
			t.Errorf("secret-looking word %q", f)
		}
	}
	if strings.Count(script, "PASTE_A_PASSWORD") != 2 {
		t.Errorf("the placeholder should appear in the instruction and the command only: %q", script)
	}
}
