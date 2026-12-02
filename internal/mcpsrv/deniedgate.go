package mcpsrv

import (
	"context"
	"sync"
	"time"

	"api-audit-explorer/internal/mcpaudit"
)

// SWP-1125-1: a host that is looping on a tool it may not use (or on a limit it keeps hitting) must not be able to fill the ledger and push
// out the older rows, nor cost two disk syncs per call. The gate sits between the dispatcher and the ledger: of the "denied" rows with the
// same profile (and revision), tool and reason it lets one through per window; the repeats inside the window are dropped (the host still gets its refusal
// on every call). Every other kind of row passes untouched, so the admit/end rows of calls that ran are never dropped.
const (
	deniedWindow  = time.Minute
	deniedMaxKeys = 2048 // bounded: the keys are profile x catalog tool x a handful of reasons, so this is far above what a real install reaches
)

type deniedKey struct {
	profile string
	rev     int // a grant change (new revision) opens a new window: the first denial under the new grant is always recorded
	tool    string
	code    string
}

type deniedGate struct {
	inner Recorder
	now   func() time.Time
	mu    sync.Mutex
	last  map[deniedKey]time.Time
}

func newDeniedGate(inner Recorder, now func() time.Time) *deniedGate {
	return &deniedGate{inner: inner, now: now, last: map[deniedKey]time.Time{}}
}

func (g *deniedGate) Fingerprint(args []byte) []byte { return g.inner.Fingerprint(args) }

func (g *deniedGate) Record(ctx context.Context, e mcpaudit.Event) error {
	if e.Kind != mcpaudit.KindDenied {
		return g.inner.Record(ctx, e)
	}
	k := deniedKey{e.ProfileID, e.ProfileRev, e.Tool, e.Code}
	now := g.now()
	g.mu.Lock()
	if at, ok := g.last[k]; ok && now.Sub(at) < deniedWindow && !now.Before(at) {
		g.mu.Unlock()
		return nil // a repeat inside the window: the first row already tells the person this host asked
	}
	if len(g.last) >= deniedMaxKeys {
		for kk, at := range g.last { // drop the entries whose window has passed; if none, start over
			if now.Sub(at) >= deniedWindow {
				delete(g.last, kk)
			}
		}
		if len(g.last) >= deniedMaxKeys {
			g.last = map[deniedKey]time.Time{}
		}
	}
	g.last[k] = now
	g.mu.Unlock()
	if err := g.inner.Record(ctx, e); err != nil {
		g.mu.Lock()
		delete(g.last, k) // the row was not written: the next one may try again
		g.mu.Unlock()
		return err
	}
	return nil
}
