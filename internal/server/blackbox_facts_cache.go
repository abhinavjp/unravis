package server

import (
	"context"
	"sync"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// The answer of POST /api/blackbox/{id}/facts is kept for a minute per Blackbox and exact window (SWP-1213-3). The facts are written
// once an hour, so a minute-old answer says the same thing, and a loop of MCP, CLI or Code mode calls (all of which call this route)
// does not read up to 7 days of recording again on each call. It follows the pattern of the status askers' statusCache
// (internal/blackbox/program_sqlstatus.go: callers that arrive while an answer is being made wait for it and share it; an error is
// never kept), keyed and bounded because a window is part of the question.
const (
	bbFactsCacheFor = 60 * time.Second
	// bbFactsCacheMax bounds the answers kept. An answer is small (BuildFactsView caps its lists), so this is a little memory; past it
	// the answer used longest ago goes first.
	bbFactsCacheMax = 32
)

// bbFactsKey is everything of a request that changes the answer: the Blackbox (its id, and where and how it is reached, so a Blackbox
// saved again with another place is not answered from the old one) and the exact window.
type bbFactsKey struct {
	id, kind, canon string
	hasKey          bool
	start, end      int64 // UnixNano of the window, UTC
}

// bbFactsFlight is one answer, being made (done open) or made.
type bbFactsFlight struct {
	done chan struct{} // closed when the answer is made
	ans  bbFactsAnswer
	kept bool      // the answer may be given to later callers (set before done is closed)
	at   time.Time // when it was made
	used time.Time // when it was last given, for the least-recently-used drop
	// waiting counts the callers blocked on done (under the cache's mu), so a test can release the maker only once its waiters are
	// registered.
	waiting int
}

// bbFactsCache holds the recent facts answers. now is the clock (the hub's, a test seam).
type bbFactsCache struct {
	mu  sync.Mutex
	now func() time.Time
	m   map[bbFactsKey]*bbFactsFlight
}

func newBBFactsCache(now func() time.Time) *bbFactsCache {
	return &bbFactsCache{now: now, m: map[bbFactsKey]*bbFactsFlight{}}
}

// get answers key from the cache when an answer made less than bbFactsCacheFor ago is kept; waits for it while another caller is
// making it; or makes it with compute, on the caller's own goroutine and context (no goroutine is started, so none can leak). compute
// says whether its answer may be kept; an error is never kept. When the answer a caller waited for was not kept (an error, the other
// caller's request ended, or a partial read), the waiter makes its own, so it never gets another caller's error. A waiter stops
// waiting when its own request ends. A nil cache (a hub not made by newBlackboxHub) keeps nothing.
func (c *bbFactsCache) get(ctx context.Context, key bbFactsKey, compute func(context.Context) (bbFactsAnswer, bool, error)) (bbFactsAnswer, error) {
	if c == nil {
		ans, _, err := compute(ctx)
		return ans, err
	}
	for {
		c.mu.Lock()
		f := c.m[key]
		if f == nil {
			break // c.mu is held: this caller makes the answer
		}
		select {
		case <-f.done:
			now := c.now()
			if now.Sub(f.at) < bbFactsCacheFor && !now.Before(f.at) {
				f.used = now
				ans := f.ans
				c.mu.Unlock()
				return ans, nil
			}
			delete(c.m, key) // expired (or the clock went back): make it again
			c.mu.Unlock()
			continue
		default:
		}
		f.waiting++
		c.mu.Unlock()
		var err error
		select {
		case <-f.done:
			// Made: loop, to take it when it was kept or make our own when it was not (it is then gone from the map).
		case <-ctx.Done():
			err = ctx.Err()
		}
		c.mu.Lock()
		f.waiting--
		c.mu.Unlock()
		if err != nil {
			return bbFactsAnswer{}, err
		}
	}
	f := &bbFactsFlight{done: make(chan struct{})}
	c.m[key] = f
	c.mu.Unlock()

	// A compute that panics must not leave the key stuck (done never closed, the entry never dropped, as trim never drops an answer
	// being made): the entry goes and done is closed, so waiters make their own answer, and the panic goes on to this caller.
	finished := false
	defer func() {
		if finished {
			return
		}
		c.mu.Lock()
		if c.m[key] == f {
			delete(c.m, key)
		}
		close(f.done)
		c.mu.Unlock()
	}()
	ans, keep, err := compute(ctx)
	finished = true

	c.mu.Lock()
	if err == nil && keep {
		f.ans, f.kept = ans, true
		f.at = c.now()
		f.used = f.at
		c.trim()
	} else if c.m[key] == f {
		delete(c.m, key)
	}
	close(f.done)
	c.mu.Unlock()
	return ans, err
}

// trim drops expired answers, then the least recently used made ones, until at most bbFactsCacheMax are held. Answers still being
// made are never dropped (each has a caller waiting on it, so they are bounded by the requests running). c.mu is held.
func (c *bbFactsCache) trim() {
	now := c.now()
	for k, f := range c.m {
		if f.kept && now.Sub(f.at) >= bbFactsCacheFor {
			delete(c.m, k)
		}
	}
	for len(c.m) > bbFactsCacheMax {
		var oldK bbFactsKey
		var old *bbFactsFlight
		for k, f := range c.m {
			if f.kept && (old == nil || f.used.Before(old.used)) {
				oldK, old = k, f
			}
		}
		if old == nil {
			return
		}
		delete(c.m, oldK)
	}
}

// waiters is the number of callers waiting for key's answer to be made (for tests).
func (c *bbFactsCache) waiters(key bbFactsKey) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if f := c.m[key]; f != nil {
		return f.waiting
	}
	return 0
}

// size is the number of answers held or being made (for tests).
func (c *bbFactsCache) size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.m)
}

// bbFactsKeepable says whether a facts answer read with rep may be kept. A read cut by the byte, sample or check budget (Limited), by
// the file cap (Capped), or that lost a file (Dropped, Missing: a share that dropped may be back a second later) answers only part of
// the window, so it is read again on the next call. Torn, Corrupt and Newer describe the bytes on disk, not this read: reading again
// within the minute gives the same answer (a torn tail is the hour being written, which a minute-old answer misses anyway), so such
// an answer is kept like any other.
func bbFactsKeepable(rep blackbox.ReadReport) bool {
	return !rep.Limited && !rep.Capped && len(rep.Dropped) == 0 && len(rep.Missing) == 0
}

// forget drops every answer of Blackbox id, kept or being made (SWP-1213-3 review): a new read key keeps the key's hasKey true, so
// the hub calls this when a key is set or the Blackbox is removed. An answer being made is only taken out of the map: its maker still
// answers its own caller, and its waiters, not finding it, make their own.
func (c *bbFactsCache) forget(id string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.m {
		if k.id == id {
			delete(c.m, k)
		}
	}
}
