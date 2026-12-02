package mcpsrv

import (
	"net/http"
	"sync/atomic"
	"time"
)

// BL-650 / SWP-1125-3: the enroll and claim routes need no credential, so anything that can reach the pipe can call them. They are limited
// per source (the process on the other end of the pipe) and, behind that, all sources together. A host that waits for approval asks once
// per call, so the limits are far above what a person's assistant does and only a loop is refused. Both tables are small and bounded.
var (
	DefaultEnrollRate   = RateLimit{PerMinute: 60, Burst: 20}   // per source, enroll and claim together
	DefaultEnrollGlobal = RateLimit{PerMinute: 300, Burst: 100} // every source together
)

const (
	maxEnrollSources = 128
	globalKey        = "all"
)

// enrollLimit is the two token tables and the way a request names its source.
type enrollLimit struct {
	perSource *bucketSet
	global    *bucketSet
	source    atomic.Pointer[func(*http.Request) string]
}

func newEnrollLimit(now func() time.Time) *enrollLimit {
	return &enrollLimit{
		perSource: newBucketSet(DefaultEnrollRate, maxEnrollSources, now),
		global:    newBucketSet(DefaultEnrollGlobal, 1, now),
	}
}

// allowSource spends a token of the request's own source. A source that loops spends its own tokens and only the calls it is still allowed
// reach the shared bucket. A request that names no source shares the one bucket of "unknown".
func (l *enrollLimit) allowSource(r *http.Request) bool {
	key := ""
	if f := l.source.Load(); f != nil && *f != nil {
		key = (*f)(r)
	}
	return l.perSource.allow(key)
}

// allowGlobal spends a token of the bucket all sources share.
func (l *enrollLimit) allowGlobal() bool { return l.global.allow(globalKey) }

// allow spends one token of the source and then one of the shared bucket.
func (l *enrollLimit) allow(r *http.Request) bool { return l.allowSource(r) && l.allowGlobal() }

// SetEnrollSource tells the enroll and claim routes how to name the source of a request (the app gives the pid of the process on the other
// end of the pipe). The text is only a key for a bounded table: it is never stored, logged or shown.
func (g *Grants) SetEnrollSource(f func(*http.Request) string) { g.enroll.source.Store(&f) }

// enrollAllowed answers a request that the rate refuses with the 429 of ErrEnrollRate and reports whether the route goes on.
func (g *Grants) enrollAllowed(w http.ResponseWriter, r *http.Request) bool {
	if g.enroll.allow(r) {
		return true
	}
	writeErr(w, ErrEnrollRate)
	return false
}
