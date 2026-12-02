package mcpsrv

import (
	"sync"
	"time"
)

// SWP-1125-1 (a) and SWP-1125-3: a token bucket per key, with a bounded number of keys. The call-rate limit of a host (callrate.go) and the
// enroll and claim limits (enrollrate.go) are built on it. The clock is injected, so tests move time by hand and never sleep.

// RateLimit is a refill rate and a burst. The zero value means "use the default of the limit it configures".
type RateLimit struct {
	PerMinute int // tokens added a minute
	Burst     int // the most tokens that can be saved up: how many calls may come at once after a quiet time
}

func (r RateLimit) orDefault(d RateLimit) RateLimit {
	if r.PerMinute <= 0 {
		r.PerMinute = d.PerMinute
	}
	if r.Burst <= 0 {
		r.Burst = d.Burst
	}
	return r
}

type tokenBucket struct {
	tokens float64
	at     time.Time
}

// bucketSet holds one bucket per key. It never holds more than max keys: when it is full, the idle buckets (a key that has been quiet,
// so its bucket has refilled completely and holds nothing a new bucket would not) are dropped first, and only if none can be, because max
// keys are all being limited at that moment, new keys share one overflow bucket, so a flood of new keys cannot grow it and cannot walk
// around the limit by being new. The overflow bucket is one extra value outside the table, so it never takes the place of a key.
type bucketSet struct {
	mu    sync.Mutex
	rate  float64 // tokens a second
	burst float64
	max   int
	now   func() time.Time
	m     map[string]*tokenBucket
	over  *tokenBucket // shared by every key that finds the table full of buckets that are in use
}

func newBucketSet(l RateLimit, max int, now func() time.Time) *bucketSet {
	return &bucketSet{rate: float64(l.PerMinute) / 60, burst: float64(l.Burst), max: max, now: now, m: map[string]*tokenBucket{}}
}

// refill brings a bucket up to date. A clock that moved back (a change of the system time) adds nothing and does not take tokens away.
func (s *bucketSet) refill(b *tokenBucket, now time.Time) {
	if d := now.Sub(b.at); d > 0 {
		b.tokens += d.Seconds() * s.rate
		if b.tokens > s.burst {
			b.tokens = s.burst
		}
	}
	if now.After(b.at) {
		b.at = now
	}
}

// dropIdle removes every bucket that has refilled completely: a key that comes back later starts with the same full bucket, so nothing is
// lost, and a key that is still being limited is never dropped.
func (s *bucketSet) dropIdle(now time.Time) {
	for k, kb := range s.m {
		s.refill(kb, now)
		if kb.tokens >= s.burst {
			delete(s.m, k)
		}
	}
}

// allow takes one token for key. It reports false when the key has none.
func (s *bucketSet) allow(key string) bool {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.m[key]
	if !ok {
		if len(s.m) >= s.max {
			s.dropIdle(now)
		}
		if len(s.m) >= s.max {
			if s.over == nil {
				s.over = &tokenBucket{tokens: s.burst, at: now}
			}
			b = s.over
		} else {
			b = &tokenBucket{tokens: s.burst, at: now}
			s.m[key] = b
		}
	}
	s.refill(b, now)
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
