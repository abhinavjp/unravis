package mcpsrv

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/mcp"
	"api-audit-explorer/internal/mcpaudit"
)

func openBudgets() Budgets {
	open := DefaultBudgets
	open.CompareRate, open.LiveRate, open.CumulativeBytes = 1_000_000, 1_000_000, 1<<40
	return open
}

// BL-650 / SWP-1125-3: every tool class shares one per-host call rate. A host past its burst gets a plain 429, the others are untouched, and
// the host is served again as the bucket refills (the clock of the dispatcher, not the wall clock).
func TestCallRateLimitsEveryToolClassPerHost(t *testing.T) {
	r := newRigRate(t, openBudgets(), nil, RateLimit{PerMinute: 60, Burst: 5})
	a := r.enroll("a", r.approval(TierAggregate, "audit_get_guide", "audit_list_sources"))
	b := r.enroll("b", r.approval(TierAggregate, "audit_get_guide"))
	for i := 0; i < 5; i++ {
		if got := r.call(a, "audit_get_guide", map[string]any{}); !got.OK {
			t.Fatalf("call %d inside the burst: %d %s", i, got.Status, got.Raw)
		}
	}
	got := r.call(a, "audit_list_sources", map[string]any{}) // another tool, the same host: refused
	if got.Status != http.StatusTooManyRequests || got.Error == nil || got.Error.Code != mcp.WireBudgetExceeded {
		t.Fatalf("past the burst: %d %s", got.Status, got.Raw)
	}
	msg := got.Error.Message + " " + got.Error.Action
	for _, bad := range []string{"bucket", "token", "429", "limiter", "rate"} {
		if strings.Contains(strings.ToLower(msg), bad) {
			t.Errorf("the refusal text %q uses the word %q", msg, bad)
		}
	}
	if got.Error.Action == "" {
		t.Error("the refusal says nothing about what to do")
	}
	if !r.call(b, "audit_get_guide", map[string]any{}).OK {
		t.Fatal("another host was refused for a neighbour's calls")
	}
	// even a call for a tool the host may not use, or one that does not exist, costs a token: a host cannot probe for free
	if st := r.call(a, "no_such_tool", map[string]any{}).Status; st != http.StatusTooManyRequests {
		t.Fatalf("an unknown tool past the burst: %d", st)
	}
	r.clk.Add(2 * time.Second) // 60 a minute is one a second: two calls fit again
	if !r.call(a, "audit_get_guide", map[string]any{}).OK {
		t.Fatal("not served after the bucket refilled")
	}
	if !r.call(a, "audit_get_guide", map[string]any{}).OK {
		t.Fatal("the second refilled token was lost")
	}
	if st := r.call(a, "audit_get_guide", map[string]any{}).Status; st != http.StatusTooManyRequests {
		t.Fatalf("a third call after two seconds: %d", st)
	}
}

// The refused calls leave one denied row with a count (not a row each), and the ledger rows of the calls that ran are not touched.
func TestCallRateRefusalsAreOneCountedLedgerRow(t *testing.T) {
	r := newRigRate(t, openBudgets(), nil, RateLimit{PerMinute: 60, Burst: 2})
	a := r.enroll("a", r.approval(TierAggregate, "audit_get_guide"))
	for i := 0; i < 2; i++ {
		r.call(a, "audit_get_guide", map[string]any{})
	}
	for i := 0; i < 50; i++ {
		if st := r.call(a, "audit_get_guide", map[string]any{}).Status; st != http.StatusTooManyRequests {
			t.Fatalf("call %d: %d", i, st)
		}
	}
	var denied, admits int
	for _, row := range r.events() {
		if row.ProfileID != "a" {
			continue
		}
		switch row.Kind {
		case mcpaudit.KindDenied:
			if row.Code != mcp.WireBudgetExceeded {
				t.Errorf("denied row code %q", row.Code)
			}
			denied++
		case mcpaudit.KindAdmit:
			admits++
		}
	}
	if denied != 1 || admits != 2 {
		t.Fatalf("denied rows %d (want 1), admit rows %d (want 2)", denied, admits)
	}
}

func TestCallRateDefaultsAreGenerous(t *testing.T) {
	if DefaultCallRate.PerMinute < 60 || DefaultCallRate.Burst < 20 {
		t.Fatalf("the default call rate is too tight for a person using an assistant: %+v", DefaultCallRate)
	}
	if got := (RateLimit{}).orDefault(DefaultCallRate); got != DefaultCallRate {
		t.Fatalf("a zero limit did not fall back: %+v", got)
	}
	if got := (RateLimit{PerMinute: 5, Burst: 0}).orDefault(DefaultCallRate); got.PerMinute != 5 || got.Burst < 1 {
		t.Fatalf("a missing burst: %+v", got)
	}
}

// The set of buckets is bounded: many hosts cannot grow it, and the overflow shares one bucket instead of getting free calls.
func TestBucketSetIsBoundedAndFailsClosed(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	s := newBucketSet(RateLimit{PerMinute: 60, Burst: 1}, 8, func() time.Time { return now })
	for i := 0; i < 8; i++ {
		if !s.allow(string(rune('a' + i))) {
			t.Fatalf("host %d refused on its first call", i)
		}
	}
	// the table is full of buckets that are not refilled: new keys share the overflow bucket, which holds one token
	allowed := 0
	for i := 0; i < 50; i++ {
		if s.allow("new" + string(rune('a'+i%26)) + string(rune('A'+i/26))) {
			allowed++
		}
	}
	if allowed != 1 {
		t.Fatalf("the overflow bucket let %d calls through", allowed)
	}
	if len(s.m) > 9 {
		t.Fatalf("the table grew to %d", len(s.m))
	}
	now = now.Add(time.Minute) // every bucket refills: the table is cleaned and a new host gets in
	if !s.allow("late") {
		t.Fatal("a new host was refused after the table cleared")
	}
	if len(s.m) > 9 {
		t.Fatalf("the table did not shrink: %d", len(s.m))
	}
	// a clock that moves back neither grants nor takes tokens
	now = now.Add(-time.Hour)
	s.allow("late")
	if s.allow("late") {
		t.Fatal("a clock step back refilled the bucket")
	}
}

// The denied gate carries the count of the repeats it dropped on the next row it lets through.
func TestDeniedGateCountsTheRepeatsItDrops(t *testing.T) {
	var got []int
	rec := recorderFunc(func(e mcpaudit.Event) error { got = append(got, e.Repeat); return nil })
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	g := newDeniedGate(rec, func() time.Time { return now })
	ev := mcpaudit.Event{ProfileID: "p", Tool: "t", Kind: mcpaudit.KindDenied, Code: "budget_exceeded"}
	for i := 0; i < 10; i++ {
		_ = g.Record(ctx, ev)
	}
	now = now.Add(deniedWindow + time.Second)
	_ = g.Record(ctx, ev)
	_ = g.Record(ctx, ev)
	now = now.Add(deniedWindow + time.Second)
	_ = g.Record(ctx, ev)
	if len(got) != 3 || got[0] != 1 || got[1] != 10 || got[2] != 2 {
		t.Fatalf("counts on the rows let through: %v (want [1 10 2])", got)
	}
}
