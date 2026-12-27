package blackbox

import (
	"testing"
	"time"

	"api-audit-explorer/internal/bbredis"
)

// The Redis group reads time.Now() inside hold (no clock seam), so these tests bound holdUntil by the real clock
// around the call and pass explicit times to held, which takes its clock as an argument.

func TestGapRedisRefusedLoginPausesTenMinutes(t *testing.T) {
	dir := t.TempDir()
	g := &redisGroup{dir: dir, connMark: bbredis.PasswordMark(dir), connTLS: bbredis.TLSMark(dir)} // as connect leaves them
	before := time.Now()
	if got := g.hold(RedisPasswordRefused); got != RedisPasswordRefused {
		t.Fatalf("hold returned %q", got)
	}
	after := time.Now()
	if g.backoff != 10*time.Minute || redisAuthPause != 10*time.Minute {
		t.Fatalf("backoff = %v, want 10m", g.backoff)
	}
	if g.holdUntil.Before(before.Add(10*time.Minute)) || g.holdUntil.After(after.Add(10*time.Minute)) {
		t.Fatalf("holdUntil = %v, want 10m after the refusal", g.holdUntil)
	}
	if !g.held(before.Add(9*time.Minute + 59*time.Second)) {
		t.Fatal("a new login would be tried before 10 minutes")
	}
	if g.held(after.Add(10*time.Minute + time.Second)) {
		t.Fatal("the pause did not end after 10 minutes")
	}
}

func TestGapRedisBackoffDoublesAndNeverExceedsFiveMinutes(t *testing.T) {
	g := &redisGroup{dir: t.TempDir()}
	g.hold(RedisDown)
	if g.backoff != 30*time.Second {
		t.Fatalf("first back-off = %v", g.backoff)
	}
	for _, want := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 5 * time.Minute, 5 * time.Minute, 5 * time.Minute} {
		before := time.Now()
		g.hold(RedisDown)
		if g.backoff != want {
			t.Fatalf("back-off = %v, want %v", g.backoff, want)
		}
		if g.backoff > 5*time.Minute || g.holdUntil.After(time.Now().Add(5*time.Minute)) || g.holdUntil.Before(before.Add(want)) {
			t.Fatalf("back-off %v, holdUntil %v out of range", g.backoff, g.holdUntil)
		}
	}
	// After an auth pause the ladder restarts at the first step, not at the pause length.
	g.hold(RedisPasswordNeeded)
	g.hold(RedisDown)
	if g.backoff != 30*time.Second {
		t.Fatalf("back-off after an auth pause = %v, want 30s", g.backoff)
	}
}

func TestGapRedisExtraRunsOncePerMinute(t *testing.T) {
	f := newRedisFake(t)
	cfg := redisTestConfig(t, RedisProfileEverything)
	g := &redisGroup{cfg: cfg, dir: RedisDataDir(cfg.Folder), lastExtra: map[string]time.Time{},
		unsupported: map[string]bool{}, denied: map[string]bool{}, slowAfter: -1}
	c, err := redisDial(cfg.RedisPort(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	t0 := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	run := func(at time.Time) int {
		before := len(f.commands())
		g.extra(c, at, &RedisGroup{})
		return len(f.commands()) - before
	}
	// All four reads are due at the start: one per call, never more.
	for i := 0; i < 4; i++ {
		if n := run(t0); n != 1 {
			t.Fatalf("call %d sent %d commands, want 1", i, n)
		}
	}
	if n := run(t0.Add(30 * time.Second)); n != 0 {
		t.Fatalf("30s later %d commands were sent, want 0 (once a minute)", n)
	}
	if n := run(t0.Add(redisExtraGap - redisExtraGap/10 - time.Second)); n != 0 {
		t.Fatalf("just inside the gap %d commands were sent, want 0", n)
	}
	if n := run(t0.Add(time.Minute)); n != 1 {
		t.Fatalf("a minute later %d commands were sent, want 1", n)
	}
}
