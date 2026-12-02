package mcpsrv

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"api-audit-explorer/internal/mcpaudit"
)

func expireRows(t *testing.T, e *env, id string) int {
	t.Helper()
	rows, err := e.db.RecentEvents(ctx, 1000)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range rows {
		if r.ProfileID == id && r.Kind == mcpaudit.KindExpire && r.Code == "pending-24h" {
			n++
		}
	}
	return n
}

// tick moves the fake clock the way time passes in the app: the sweep runs every few minutes, so no step between two passes is a jump of
// the clock (pendingStepMax). The step is not a divisor of a day, so the clock ends inside a step, and the last step is left without a pass:
// the test makes that one itself. It returns how many rows the passes in between expired.
func (e *env) tick(d time.Duration) int {
	n := 0
	for d > 7*time.Minute {
		e.clk.Add(7 * time.Minute)
		n += e.g.ExpirePending(ctx)
		d -= 7 * time.Minute
	}
	e.clk.Add(d)
	return n
}

// BL-650: a host that enrolled itself and was not approved within 24 hours is dropped, with one ledger row, and the ones younger stay.
func TestPendingHostExpiresAfterADay(t *testing.T) {
	e := newEnv(t)
	if _, err := e.g.Enroll(ctx, req("old", nonce(t))); err != nil {
		t.Fatal(err)
	}
	e.tick(PendingTTL - time.Minute)
	if _, err := e.g.Enroll(ctx, req("young", nonce(t))); err != nil {
		t.Fatal(err)
	}
	if n := e.g.ExpirePending(ctx); n != 0 {
		t.Fatalf("expired %d inside the day", n)
	}
	e.tick(2 * time.Minute) // "old" is now a day and a minute old
	if n := e.g.ExpirePending(ctx); n != 1 {
		t.Fatalf("expired %d, want 1", n)
	}
	if _, err := e.db.Get(ctx, "old"); !errors.Is(err, mcpaudit.ErrNotFound) {
		t.Fatalf("the stale host is still there: %v", err)
	}
	if _, err := e.db.Get(ctx, "young"); err != nil {
		t.Fatalf("a young host was dropped: %v", err)
	}
	if expireRows(t, e, "old") != 1 || expireRows(t, e, "young") != 0 {
		t.Fatal("the ledger rows of the expiry are wrong")
	}
	if n := e.g.ExpirePending(ctx); n != 0 || expireRows(t, e, "old") != 1 {
		t.Fatalf("a second pass expired again: %d", n)
	}
	// the same id may enroll again and gets a revision above the old one (the floor of a removed profile)
	if _, err := e.g.Enroll(ctx, req("old", nonce(t))); err != nil {
		t.Fatalf("the host asking again: %v", err)
	}
}

// Approved, denied, hand-added and reissued hosts are the person's decisions: none of them expires here.
func TestPendingExpiryLeavesThePersonsDecisionsAlone(t *testing.T) {
	e := newEnv(t)
	for _, id := range []string{"approved", "denied", "reissued"} {
		if _, err := e.g.Enroll(ctx, req(id, nonce(t))); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.g.CreatePending(ctx, "by-hand"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.g.Approve(ctx, "approved", appr()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.g.Deny(ctx, "denied"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.g.Approve(ctx, "reissued", appr()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.g.Reissue(ctx, "reissued"); err != nil {
		t.Fatal(err)
	}
	e.clk.Add(10 * PendingTTL)
	if n := e.g.ExpirePending(ctx); n != 0 {
		t.Fatalf("expired %d of the person's own decisions", n)
	}
	for _, id := range []string{"approved", "denied", "reissued", "by-hand"} {
		if _, err := e.db.Get(ctx, id); err != nil {
			t.Fatalf("%s was dropped: %v", id, err)
		}
	}
	// the reissued host appears again: it was approved once, so it still never expires as a stranger
	if _, err := e.g.Enroll(ctx, req("reissued", nonce(t))); err != nil {
		t.Fatal(err)
	}
	// a hand-added host starts its day when its host first appears, not when the person added it
	if _, err := e.g.Enroll(ctx, req("by-hand", nonce(t))); err != nil {
		t.Fatal(err)
	}
	if n := e.tick(time.Hour) + e.g.ExpirePending(ctx); n != 0 {
		t.Fatalf("expired %d; the hand-added host appeared an hour ago", n)
	}
	if n := e.tick(PendingTTL) + e.g.ExpirePending(ctx); n != 1 {
		t.Fatalf("expired %d, want the hand-added host a day after it appeared", n)
	}
	if _, err := e.db.Get(ctx, "reissued"); err != nil {
		t.Fatalf("a once-approved host was dropped: %v", err)
	}
}

// The pending places are given back by the expiry at the moment a new host asks, and a restart drops what waited while the app was closed.
func TestPendingExpiryFreesPlacesLazilyAndAtStart(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < MaxPending; i++ {
		if _, err := e.g.Enroll(ctx, req(fmt.Sprintf("junk-%02d", i), nonce(t))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.g.Enroll(ctx, req("real", nonce(t))); !errors.Is(err, ErrTooManyPending) {
		t.Fatalf("over the cap: %v", err)
	}
	e.tick(PendingTTL + time.Second)
	if _, err := e.g.Enroll(ctx, req("real", nonce(t))); err != nil {
		t.Fatalf("a real host after the day: %v", err)
	}
	if list, _ := e.g.List(ctx); len(list) != 1 {
		t.Fatalf("%d profiles after the lazy cleanup, want 1", len(list))
	}
	// a restart: the host that waited while the app was closed is gone at the start
	if _, err := e.g.Enroll(ctx, req("sleeper", nonce(t))); err != nil {
		t.Fatal(err)
	}
	e.clk.Add(2 * PendingTTL)
	e.restart()
	if _, err := e.db.Get(ctx, "sleeper"); !errors.Is(err, mcpaudit.ErrNotFound) {
		t.Fatalf("the sleeper survived the restart: %v", err)
	}
}
