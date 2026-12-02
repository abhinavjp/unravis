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
	maxDropped    = 1_000_000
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
	last  map[deniedKey]gateEntry
}

// gateEntry is the last row let through for a key and how many identical ones were dropped since. The next row that passes carries that count
// (Event.Repeat), so the ledger row says "asked N times" and not "asked once". A burst that ends inside its window is not counted until the
// same key is denied again: the count can be short by those last repeats, never over.
type gateEntry struct {
	at      time.Time
	dropped int
}

func newDeniedGate(inner Recorder, now func() time.Time) *deniedGate {
	return &deniedGate{inner: inner, now: now, last: map[deniedKey]gateEntry{}}
}

func (g *deniedGate) Fingerprint(args []byte) []byte { return g.inner.Fingerprint(args) }

func (g *deniedGate) Record(ctx context.Context, e mcpaudit.Event) error {
	if e.Kind != mcpaudit.KindDenied {
		return g.inner.Record(ctx, e)
	}
	k := deniedKey{e.ProfileID, e.ProfileRev, e.Tool, e.Code}
	now := g.now()
	g.mu.Lock()
	if en, ok := g.last[k]; ok && now.Sub(en.at) < deniedWindow && !now.Before(en.at) {
		if en.dropped < maxDropped {
			en.dropped++
			g.last[k] = en
		}
		g.mu.Unlock()
		return nil // a repeat inside the window: the first row already tells the person this host asked
	}
	prev := g.last[k] // read before the sweep below, which may drop an entry whose window has passed
	if len(g.last) >= deniedMaxKeys {
		for kk, en := range g.last { // drop the entries whose window has passed; if none, start over
			if now.Sub(en.at) >= deniedWindow {
				delete(g.last, kk)
			}
		}
		if len(g.last) >= deniedMaxKeys {
			g.last = map[deniedKey]gateEntry{}
		}
	}
	g.last[k] = gateEntry{at: now}
	g.mu.Unlock()
	e.Repeat = 1 + prev.dropped
	if err := g.inner.Record(ctx, e); err != nil {
		g.mu.Lock()
		delete(g.last, k) // the row was not written: the next one may try again
		g.mu.Unlock()
		return err
	}
	return nil
}
