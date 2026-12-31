package bbsql

import (
	"context"
	"testing"
	"time"
)

// BL-1542: a service stop that lands while a sample query runs is not a slow SQL Server. It must leave no slow-read
// marker in the status and must send nothing more.
func TestBL1542StopDuringAQueryIsNotASlowRead(t *testing.T) {
	q := &recQuery{replies: map[string][]Row{}}
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	a, b := baseSampler("bb:waits", "waits"), baseSampler("bb:schedulers", "schedulers")
	r := newFakeRunner(t, q, runnerOpts{samplers: []Sampler{a, b}, now: now})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	first, _ := Statement(a.ID())
	q.onQuery = func(text string) {
		if text == first {
			cancel() // the stop arrives while this statement is out
		}
	}
	_ = r.tick(ctx, now)
	if r.slowReads != 0 {
		t.Fatalf("a stop was counted as %d slow read(s)", r.slowReads)
	}
	if st := readStatusRaw(t, r.Dir); st.SlowReads != 0 || st.LastSlowAt != nil {
		t.Fatalf("the status carries a slow-read marker after a stop: %+v", st)
	}
	if n := q.countID(b.ID()); n != 0 {
		t.Fatalf("a statement was sent after the stop (%d)", n)
	}
}

// BL-1542: a stop that lands while the connection is being opened is not a failed connect: no strike, no longer
// interval and no failure reason may be kept for the next start.
func TestBL1542StopDuringConnectIsNotAFailure(t *testing.T) {
	q := &recQuery{replies: map[string][]Row{}}
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	r := newFakeRunner(t, q, runnerOpts{samplers: []Sampler{baseSampler("bb:waits", "waits")}, now: now})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.ConnectContext = func(ctx context.Context, _ ConnConfig) (Queryer, func() error, error) {
		cancel()
		<-ctx.Done()
		return nil, nil, classified(CodeConnectTimeout) // what openDatabase answers when its context ends
	}
	before := r.CurrentState()
	_ = r.tick(ctx, now)
	after := r.CurrentState()
	if after.Failures != before.Failures || after.Interval != before.Interval || after.State != before.State {
		t.Fatalf("a stop during connect was counted as a failure: before %+v after %+v", before, after)
	}
	if r.lastReason != "" || r.lastFailedAt != nil {
		t.Fatalf("a stop left a failure reason: %q", r.lastReason)
	}
}

// BL-1542: a stop during the rights check is not a slow read either.
func TestBL1542StopDuringTheRightsCheckIsNotASlowRead(t *testing.T) {
	q := &recQuery{replies: map[string][]Row{}}
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	r := newFakeRunner(t, q, runnerOpts{samplers: []Sampler{baseSampler("bb:waits", "waits")}, now: now})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q.onQuery = func(text string) {
		if text == Statements["bb:ceiling_role"] {
			cancel()
		}
	}
	_ = r.tick(ctx, now)
	if r.slowReads != 0 || r.CurrentState().Failures != 0 {
		t.Fatalf("slow reads %d, failures %d after a stop", r.slowReads, r.CurrentState().Failures)
	}
}
