package localci

import (
	"context"
	"sync"
	"testing"
	"time"
)

// pausedUpdate holds the first lease refresh just before it writes.
type pausedUpdate struct {
	*MemClaimHost
	once         sync.Once
	paused, goOn chan struct{}
}

func (h *pausedUpdate) UpdateRef(ctx context.Context, repo, ns, name string, rec FleetRecord) error {
	if rec.State == ClaimHeld {
		h.once.Do(func() {
			close(h.paused)
			<-h.goOn
		})
	}
	return h.MemClaimHost.UpdateRef(ctx, repo, ns, name, rec)
}

// A refresh that started before the run ended must not put the finished claim back to held: nobody refreshes
// it after that, so another PC would take it over and run the same commit again.
func TestRefreshDoesNotReopenAFinishedClaim(t *testing.T) {
	host := &pausedUpdate{MemClaimHost: &MemClaimHost{}, paused: make(chan struct{}), goOn: make(chan struct{})}
	f := &Fleet{Host: host, Repo: "o/r", ID: "m-aaaa1111", TTL: time.Minute}
	req := prReq(7, testSHA)
	req.ID = "r1"
	if d, err := f.Acquire(context.Background(), req); err != nil || d.Outcome != ClaimWon {
		t.Fatalf("acquire: %+v %v", d, err)
	}
	refreshed, finished := make(chan struct{}), make(chan struct{})
	go func() { f.Refresh(context.Background()); close(refreshed) }()
	<-host.paused
	go func() { f.Finish(context.Background(), req, "success"); close(finished) }()
	select {
	case <-finished: // without the fix it does not wait for the refresh
	case <-time.After(200 * time.Millisecond):
	}
	close(host.goOn)
	<-refreshed
	<-finished
	if rec, ok := host.Record(RefNSClaim, testSHA+"-fast-gate.yml"); !ok || rec.State != ClaimDone || rec.Conclusion != "success" {
		t.Fatalf("claim: %+v %v", rec, ok)
	}
}
