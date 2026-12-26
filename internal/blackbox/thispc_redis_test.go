package blackbox

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestSetRedisPasswordArgsCarryOnlyTheIdAndThePipe(t *testing.T) {
	f := &fakeElev{answer: `{"ok":true}`}
	tmp := t.TempDir()
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	const id, pipe = "0123456789abcdef0123456789abcdef", `\.\pipe\UnravisKeeper`
	if err := sqlPC(f).SetRedisPassword(t.Context(), id, pipe, RedisTLS{}); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || !f.calls[0].elevated {
		t.Fatalf("calls %+v", f.calls)
	}
	want := []string{"set-redis-password", "--json", "--secret-handover", id, "--keeper-pipe", pipe}
	if !slices.Equal(f.calls[0].args, want) {
		t.Errorf("args %q, want %q", f.calls[0].args, want)
	}
	if ents, _ := os.ReadDir(tmp); len(ents) != 0 {
		t.Errorf("the call left %d entries in the temp folder", len(ents))
	}
	f.calls = nil
	if err := sqlPC(f).ClearRedisPassword(t.Context()); err != nil || len(f.calls) != 1 || !slices.Equal(f.calls[0].args, []string{"clear-redis-password", "--json"}) {
		t.Errorf("clear: %v %+v", err, f.calls)
	}
}

func TestSetRedisPasswordEmptyIdRunsNothing(t *testing.T) {
	f := &fakeElev{answer: `{"ok":true}`}
	err := sqlPC(f).SetRedisPassword(t.Context(), "", "x", RedisTLS{})
	te, isTE := err.(*ThisPCError)
	if !isTE || te.Reason != ReasonInvalid || len(f.calls) != 0 {
		t.Errorf("%v, %d calls", err, len(f.calls))
	}
}

func TestRedisOpsNeedAdminAndSetNeedsGuard(t *testing.T) {
	if !OpSetRedisPassword.NeedsAdmin() || !OpClearRedisPassword.NeedsAdmin() {
		t.Error("both Redis password operations need administrator rights")
	}
	if !OpSetRedisPassword.NeedsGuard() || OpClearRedisPassword.NeedsGuard() {
		t.Error("set carries a keeper id, so it is guarded; clear carries nothing")
	}
}

func TestRedisReasonWordsCoverEveryHelperReason(t *testing.T) {
	reasons := []string{"redis-password-invalid", "redis-unreachable", "redis-password-refused", "redis-password-save", "redis-no-password",
		"redis-not-trusted", "redis-user-invalid", "redis-no-acl", "redis-user-cannot-read", "login-handover",
		"redis-tls-needed", "redis-tls-name", "redis-tls-untrusted", "redis-tls-invalid", "redis-tls-refused", "redis-ca-file", "redis-ca-key", "redis-tls-mode", "redis-tls-save",
		"redis-address-invalid", "redis-address-port", "redis-remote-warning", "redis-remote-encryption-needed", "redis-remote-unreachable", "redis-tls-remote", "redis-saved-remote"}
	if len(redisReasonWords) != len(reasons) {
		t.Errorf("the table has %d reasons, want %d", len(redisReasonWords), len(reasons))
	}
	for _, r := range reasons {
		if s, ok := RedisReasonWords(r); !ok || strings.TrimSpace(s) == "" {
			t.Errorf("no sentence for %s", r)
		}
	}
	if _, ok := RedisReasonWords("made-up"); ok {
		t.Error("a reason outside the table has a sentence")
	}
}
