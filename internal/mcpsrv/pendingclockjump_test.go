package mcpsrv

import (
	"testing"
	"time"
)

// F5: a jump of the system clock neither drops pending hosts that just appeared nor keeps stale ones for ever. The clock of the tests is
// the fake one of the grants, so a jump is a single step of it; time that goes by is moved with e.tick, which runs the passes of the sweep.

func hostExists(e *env, id string) bool {
	_, err := e.db.Get(ctx, id)
	return err == nil
}

// A clock set forward by days does not drop a host that is minutes old, through the sweep or through the pass an enroll makes; the host
// then expires a real day after it appeared.
func TestForwardClockJumpDoesNotDropFreshPendingHosts(t *testing.T) {
	e := newEnv(t)
	if _, err := e.g.Enroll(ctx, req("fresh", nonce(t))); err != nil {
		t.Fatal(err)
	}
	e.tick(10 * time.Minute)
	e.g.ExpirePending(ctx)
	e.clk.Add(10 * PendingTTL) // the clock is set ten days forward
	if n := e.g.ExpirePending(ctx); n != 0 || !hostExists(e, "fresh") {
		t.Fatalf("the forward jump dropped a host that is 10 minutes old (expired %d)", n)
	}
	if _, err := e.g.Enroll(ctx, req("other", nonce(t))); err != nil { // the pass inside an enroll sees the same jump
		t.Fatal(err)
	}
	if !hostExists(e, "fresh") || !hostExists(e, "other") {
		t.Fatal("an enroll after the jump dropped a fresh host")
	}
	if n := e.tick(22*time.Hour) + e.g.ExpirePending(ctx); n != 0 || !hostExists(e, "fresh") {
		t.Fatalf("expired %d before a day had passed after the jump", n)
	}
	if n := e.tick(2*time.Hour) + e.g.ExpirePending(ctx); n != 2 || hostExists(e, "fresh") {
		t.Fatalf("expired %d a day after the hosts appeared, want 2", n)
	}
}

// A clock set back by days does not keep a stale host for the days of the jump: it has the age it had, and goes when its day is full.
func TestBackwardClockJumpDoesNotKeepStalePendingHostsForEver(t *testing.T) {
	e := newEnv(t)
	if _, err := e.g.Enroll(ctx, req("old", nonce(t))); err != nil {
		t.Fatal(err)
	}
	e.tick(20 * time.Hour)
	if _, err := e.g.Enroll(ctx, req("young", nonce(t))); err != nil {
		t.Fatal(err)
	}
	e.clk.Add(-72 * time.Hour) // the clock is set three days back
	if n := e.g.ExpirePending(ctx); n != 0 || !hostExists(e, "old") || !hostExists(e, "young") {
		t.Fatalf("the backward jump expired %d", n)
	}
	if n := e.tick(3*time.Hour) + e.g.ExpirePending(ctx); n != 0 || !hostExists(e, "old") {
		t.Fatalf("expired %d before the old host's day was full", n)
	}
	if n := e.tick(2*time.Hour) + e.g.ExpirePending(ctx); n != 1 || hostExists(e, "old") || !hostExists(e, "young") {
		t.Fatalf("expired %d about 24 hours after the old host appeared, want only it", n)
	}
	if n := e.tick(21*time.Hour) + e.g.ExpirePending(ctx); n != 1 || hostExists(e, "young") {
		t.Fatalf("the young host did not expire a day after it appeared (%d)", n)
	}
}

// A clock that is set back while the app is closed leaves rows dated in the future: they start their day again at the first pass, so they do
// not wait for the clock to catch up.
func TestPendingHostDatedInTheFutureStartsItsDayAtTheNextStart(t *testing.T) {
	e := newEnv(t)
	if _, err := e.g.Enroll(ctx, req("future", nonce(t))); err != nil {
		t.Fatal(err)
	}
	e.clk.Add(-72 * time.Hour)
	e.restart()
	p, err := e.db.Get(ctx, "future")
	if err != nil {
		t.Fatalf("a host dated in the future was dropped at the start: %v", err)
	}
	if !p.CreatedAt.Equal(e.clk.Now()) {
		t.Fatalf("the host was not dated again: %s, now %s", p.CreatedAt, e.clk.Now())
	}
	if n := e.tick(PendingTTL-time.Hour) + e.g.ExpirePending(ctx); n != 0 {
		t.Fatalf("expired %d before a day had passed", n)
	}
	if n := e.tick(2*time.Hour) + e.g.ExpirePending(ctx); n != 1 {
		t.Fatalf("expired %d, want the host a day after it was dated again", n)
	}
}

// A small correction of the clock is not a jump: the dates of the rows stay as they are, whichever way it goes.
func TestSmallClockCorrectionsLeaveTheDatesAlone(t *testing.T) {
	e := newEnv(t)
	if _, err := e.g.Enroll(ctx, req("steady", nonce(t))); err != nil {
		t.Fatal(err)
	}
	before, err := e.db.Get(ctx, "steady")
	if err != nil {
		t.Fatal(err)
	}
	e.tick(time.Hour)
	e.g.ExpirePending(ctx)
	e.clk.Add(-time.Minute)
	e.g.ExpirePending(ctx)
	e.clk.Add(10 * time.Minute)
	e.g.ExpirePending(ctx)
	after, err := e.db.Get(ctx, "steady")
	if err != nil {
		t.Fatal(err)
	}
	if !after.CreatedAt.Equal(before.CreatedAt) {
		t.Fatalf("a small step moved the date of a row: %s -> %s", before.CreatedAt, after.CreatedAt)
	}
}

// A jump moves only the rows that can expire: the person's own decisions keep every date.
func TestClockJumpLeavesTheRowsOfThePersonAlone(t *testing.T) {
	e := newEnv(t)
	if _, err := e.g.Enroll(ctx, req("approved", nonce(t))); err != nil {
		t.Fatal(err)
	}
	if _, err := e.g.Approve(ctx, "approved", appr()); err != nil {
		t.Fatal(err)
	}
	if err := e.g.CreatePending(ctx, "by-hand"); err != nil {
		t.Fatal(err)
	}
	a0, _ := e.db.Get(ctx, "approved")
	h0, _ := e.db.Get(ctx, "by-hand")
	e.g.ExpirePending(ctx)
	e.clk.Add(-48 * time.Hour)
	e.g.ExpirePending(ctx)
	e.clk.Add(96 * time.Hour)
	e.g.ExpirePending(ctx)
	a1, err1 := e.db.Get(ctx, "approved")
	h1, err2 := e.db.Get(ctx, "by-hand")
	if err1 != nil || err2 != nil || !a1.CreatedAt.Equal(a0.CreatedAt) || !h1.CreatedAt.Equal(h0.CreatedAt) {
		t.Fatalf("a jump touched the person's own rows: %v %v", err1, err2)
	}
}

// A host that appears after the clock was set back (the person added it by hand before) is dated by the new clock and is not moved by the
// jump a second time: the jump is settled before the date is written.
func TestHostThatAppearsAfterABackwardJumpIsNotDroppedAsStale(t *testing.T) {
	e := newEnv(t)
	if err := e.g.CreatePending(ctx, "by-hand"); err != nil {
		t.Fatal(err)
	}
	e.g.ExpirePending(ctx)
	e.clk.Add(-72 * time.Hour)
	if _, err := e.g.Enroll(ctx, req("by-hand", nonce(t))); err != nil {
		t.Fatal(err)
	}
	if n := e.tick(10*time.Minute) + e.g.ExpirePending(ctx); n != 0 || !hostExists(e, "by-hand") {
		t.Fatalf("a host that appeared minutes ago was dropped as stale (expired %d)", n)
	}
	e.tick(22 * time.Hour)
	if n := e.g.ExpirePending(ctx); n != 0 || !hostExists(e, "by-hand") {
		t.Fatalf("expired %d before its day was full", n)
	}
	if n := e.tick(2*time.Hour) + e.g.ExpirePending(ctx); n != 1 {
		t.Fatalf("expired %d a day after it appeared, want 1", n)
	}
}
