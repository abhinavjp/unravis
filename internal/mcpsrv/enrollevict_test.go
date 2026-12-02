package mcpsrv

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// SWP-1125-3 follow-up: the source table of the enroll and claim limit never refuses a new source because of old ones that are idle. A source
// is only pushed into the shared overflow bucket when maxEnrollSources other sources are all being limited at that moment, and the table
// and the overflow bucket stay bounded.

type evictEnv struct {
	now time.Time
	l   *enrollLimit
	cur string
}

func newEvictEnv() *evictEnv {
	e := &evictEnv{now: time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)}
	e.l = newEnrollLimit(func() time.Time { return e.now })
	f := func(r *http.Request) string { return r.Header.Get("X-Test-Source") }
	e.l.source.Store(&f)
	return e
}

// try asks for one token of a source only (the shared bucket is a separate table with its own tests).
func (e *evictEnv) try(source string) bool {
	r, _ := http.NewRequest(http.MethodPost, "/mcp/v1/enroll", nil)
	r.Header.Set("X-Test-Source", source)
	return e.l.allowSource(r)
}

// drain spends the whole burst of a source and reports how many calls it got through.
func (e *evictEnv) drain(source string) int {
	n := 0
	for i := 0; i < 3*DefaultEnrollRate.Burst; i++ {
		if e.try(source) {
			n++
		}
	}
	return n
}

func (e *evictEnv) fillTable(prefix string) {
	for i := 0; i < maxEnrollSources; i++ {
		e.drain(fmt.Sprintf("%s-%03d", prefix, i))
	}
}

// 128 sources are in the table and have gone quiet: the 129th, a legit process, gets a bucket of its own even though a hostile source has
// drained the shared overflow bucket before.
func TestNewSourceIsServedWhenIdleOnesCanBeDropped(t *testing.T) {
	e := newEvictEnv()
	e.fillTable("old")
	if got := e.drain("overflow-loop"); got > DefaultEnrollRate.Burst {
		t.Fatalf("the overflow bucket let %d through", got)
	}
	if e.try("legit") {
		t.Fatal("a new source got a token while 128 sources are all limited and the overflow bucket is drained")
	}
	e.now = e.now.Add(time.Duration(DefaultEnrollRate.Burst+1) * time.Second) // every bucket, the overflow one included, is full again
	if got := e.drain("legit"); got != DefaultEnrollRate.Burst {
		t.Fatalf("the legit source got %d calls, want its own burst of %d", got, DefaultEnrollRate.Burst)
	}
	if n := len(e.l.perSource.m); n > maxEnrollSources {
		t.Fatalf("the table grew to %d", n)
	}
}

// Only the idle sources are dropped: one that is still limited keeps its empty bucket (a drop would hand it a full one), and the new source
// gets a place of its own instead of sharing the overflow bucket.
func TestOnlyIdleSourcesAreDroppedAndNewOnesGetTheirOwnBucket(t *testing.T) {
	e := newEvictEnv()
	e.fillTable("src")
	e.drain("overflow-loop") // the overflow bucket now exists and is empty
	e.now = e.now.Add(time.Duration(DefaultEnrollRate.Burst+1) * time.Second)
	// 28 sources are active again and empty their buckets; the other 100 stay quiet and full
	for i := maxEnrollSources - 28; i < maxEnrollSources; i++ {
		e.drain(fmt.Sprintf("src-%03d", i))
	}
	if got := e.drain("legit"); got != DefaultEnrollRate.Burst {
		t.Fatalf("the legit source got %d calls, want its own burst of %d", got, DefaultEnrollRate.Burst)
	}
	if _, ok := e.l.perSource.m["legit"]; !ok {
		t.Fatal("the legit source was served from the shared bucket, not from a place of its own")
	}
	if n := len(e.l.perSource.m); n != 28+1 {
		t.Fatalf("the table holds %d sources, want the 28 limited ones and the new one", n)
	}
	for i := maxEnrollSources - 28; i < maxEnrollSources; i++ {
		if e.try(fmt.Sprintf("src-%03d", i)) {
			t.Fatalf("source %d was still limited and got a token back by the drop", i)
		}
	}
}

// 128 sources that are all limited at the same moment still refuse the 129th: nothing is dropped, nothing grows, and the shared overflow
// bucket holds only its own burst, however many new sources ask.
func TestAllSourcesLimitedAtOnceStillRefuseNewOnes(t *testing.T) {
	e := newEvictEnv()
	e.fillTable("busy")
	allowed := 0
	for i := 0; i < 1000; i++ {
		if e.try(fmt.Sprintf("flood-%04d", i)) {
			allowed++
		}
	}
	if allowed > DefaultEnrollRate.Burst {
		t.Fatalf("%d calls of new sources got through, more than the one overflow burst of %d", allowed, DefaultEnrollRate.Burst)
	}
	if n := len(e.l.perSource.m); n != maxEnrollSources {
		t.Fatalf("the table holds %d sources, want %d", n, maxEnrollSources)
	}
	for i := 0; i < maxEnrollSources; i++ {
		if e.try(fmt.Sprintf("busy-%03d", i)) {
			t.Fatalf("limited source %d got a token back by being crowded", i)
		}
	}
}

// The overflow bucket is not one of the 128 places: with 127 sources limited, the one idle place is free for a new source even while the
// overflow bucket is in use and not yet full again.
func TestOverflowBucketDoesNotTakeAPlace(t *testing.T) {
	e := newEvictEnv()
	e.fillTable("a")
	e.now = e.now.Add(15 * time.Second)
	e.drain("overflow-loop") // the overflow bucket is made and emptied while the sources are still limited
	e.now = e.now.Add(time.Duration(DefaultEnrollRate.Burst-14) * time.Second)
	for i := 1; i < maxEnrollSources; i++ { // a-000 stays quiet and is full again; the other 127 are limited again, the overflow bucket is not full
		e.drain(fmt.Sprintf("a-%03d", i))
	}
	if got := e.drain("legit"); got != DefaultEnrollRate.Burst {
		t.Fatalf("the legit source got %d calls, want its own burst of %d", got, DefaultEnrollRate.Burst)
	}
	if n := len(e.l.perSource.m); n != maxEnrollSources {
		t.Fatalf("the table holds %d sources, want %d", n, maxEnrollSources)
	}
}
