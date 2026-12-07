//go:build windows

package blackbox

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// A tolerant-wild source whose wildcard object exists but has no instance yet (HTTP.sys with no
// request queue) keeps its fixed counters, remembers the wildcard, and picks the instances up on a
// later refresh. Strict and plain-tolerant sources keep failing on it. Rigged on the fake PDH; the
// real PDH status for an object with no instance is from pdhmsg.h only and is NOT live-verified.

const (
	emptyQueueA = `\HTTP Service Request Queues(*)\CurrentQueueSize`
	emptyQueueB = `\HTTP Service Request Queues(*)\MaxQueueItemAge`
	emptyFixedA = `\ASP.NET Applications(__Total__)\Requests In Application Queue`
	emptyFixedB = `\Web Service(_Total)\Current Blocked Async I/O Requests`
)

// expandOnly answers every wildcard with these pools (none: an empty expansion) and counts the calls.
type expandOnly struct {
	pools []string
	code  uintptr // non-zero: answer this PDH status instead
	calls int
}

func (e *expandOnly) fn(pattern string, buf *uint16, size *uint32) uintptr {
	if buf == nil {
		e.calls++
	}
	if e.code != 0 {
		return e.code
	}
	var paths []string
	for _, p := range e.pools {
		paths = append(paths, strings.Replace(pattern, "(*)", "("+p+")", 1))
	}
	return fillExpandBuf(paths, buf, size)
}

func (e *expandOnly) install(t *testing.T) { installFakePDH(t, e.fn) }

func TestTolerantWildKeepsFixedCountersWhenAWildcardHasNoInstances(t *testing.T) {
	for _, tc := range []struct {
		name string
		x    *expandOnly
	}{
		{"empty expansion", &expandOnly{}},
		{"PDH_CSTATUS_NO_INSTANCE", &expandOnly{code: 0x800007D1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.x.install(t)
			src, err := NewPDHSourceTolerantWild([]string{emptyQueueA, emptyQueueB, emptyFixedA, emptyFixedB})
			if err != nil {
				t.Fatalf("empty wildcard with fixed counters: err = %v, want success", err)
			}
			defer func() { _ = src.Close() }()
			if got, want := src.Paths(), []string{emptyFixedA, emptyFixedB}; !reflect.DeepEqual(got, want) {
				t.Fatalf("Paths = %q, want only the fixed counters %q", got, want)
			}
			if !reflect.DeepEqual(src.wildcards, []string{emptyQueueA, emptyQueueB}) {
				t.Fatalf("wildcards = %q, an empty wildcard must be remembered for refresh", src.wildcards)
			}
			// Collect works on the fixed counters alone.
			sFormat := pdhFormatCall
			t.Cleanup(func() { pdhFormatCall = sFormat })
			pdhFormatCall = func(h, f uintptr, out *pdhFmtCounterValue) uintptr { *out = pdhFmtCounterValue{Double: 3}; return 0 }
			rs, err := src.Collect()
			if err != nil || len(rs) != 2 || !rs[0].OK || rs[0].Value != 3 {
				t.Fatalf("Collect = %+v, %v; want two readings", rs, err)
			}
			// A refresh while still empty does not fail and changes nothing.
			if err := src.RefreshInstances(); err != nil {
				t.Fatalf("refresh with an empty wildcard: %v", err)
			}
			if got := src.Paths(); !reflect.DeepEqual(got, []string{emptyFixedA, emptyFixedB}) {
				t.Fatalf("Paths after empty refresh = %q", got)
			}
		})
	}
}

func TestTolerantWildEmptyWildcardPicksUpInstancesLater(t *testing.T) {
	x := &expandOnly{}
	x.install(t)
	src, err := NewPDHSourceTolerantWild([]string{emptyQueueA, emptyQueueB, emptyFixedA})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()

	x.pools = []string{"DefaultAppPool", "Pool (2)"} // a pool name with parentheses is data
	if err := src.RefreshInstances(); err != nil {
		t.Fatalf("refresh when instances appear: %v", err)
	}
	want := []string{
		emptyFixedA,
		`\HTTP Service Request Queues(DefaultAppPool)\CurrentQueueSize`, `\HTTP Service Request Queues(Pool (2))\CurrentQueueSize`,
		`\HTTP Service Request Queues(DefaultAppPool)\MaxQueueItemAge`, `\HTTP Service Request Queues(Pool (2))\MaxQueueItemAge`,
	}
	got := src.Paths()
	if len(got) != len(want) || got[0] != emptyFixedA {
		t.Fatalf("Paths = %q, want %q", got, want)
	}
	for _, w := range want {
		found := false
		for _, g := range got {
			found = found || g == w
		}
		if !found {
			t.Errorf("Paths lacks %q: %q", w, got)
		}
	}

	x.pools = nil // every queue gone again: instance counters leave, the fixed one stays
	if err := src.RefreshInstances(); err != nil {
		t.Fatalf("refresh when instances vanish: %v", err)
	}
	if got := src.Paths(); !reflect.DeepEqual(got, []string{emptyFixedA}) {
		t.Fatalf("Paths after the queues vanished = %q", got)
	}
}

func TestTolerantWildEmptyWildcardWithNoFixedCounterIsNotMissing(t *testing.T) {
	// The object exists: this must never be reported as "missing", which a group turns into not applicable.
	(&expandOnly{}).install(t)
	src, err := NewPDHSourceTolerantWild([]string{emptyQueueA, emptyQueueB})
	if err == nil {
		_ = src.Close()
		t.Fatal("nothing to read: want an error")
	}
	if !errors.Is(err, errPDHNoCounters) || errors.Is(err, errPDHMissing) || errors.Is(err, errPDHAbsent) {
		t.Fatalf("err = %v, want errPDHNoCounters only", err)
	}

	// Fixed counters all missing (no such object) plus an empty wildcard: the same answer.
	installAddStatus(t, map[string]uint32{emptyFixedA: 0xC0000BB8, emptyFixedB: 0xC0000BB8})
	pdhExpandCall = (&expandOnly{}).fn2
	src, err = NewPDHSourceTolerantWild([]string{emptyQueueA, emptyFixedA, emptyFixedB})
	if err == nil {
		_ = src.Close()
		t.Fatal("fixed counters missing and the wildcard empty: want an error")
	}
	if errors.Is(err, errPDHMissing) || errors.Is(err, errPDHAbsent) {
		t.Fatalf("err = %v, the HTTP.sys object exists so this is not absent", err)
	}
}

// fn2 adapts fn to the native seam signature.
func (e *expandOnly) fn2(pattern *uint16, buf *uint16, size *uint32) uintptr {
	return e.fn(windows.UTF16PtrToString(pattern), buf, size)
}

func TestEmptyWildcardStillFailsStrictAndPlainTolerantSources(t *testing.T) {
	(&expandOnly{}).install(t)
	paths := []string{emptyQueueA, emptyFixedA}
	if src, err := NewPDHSource(paths); err == nil {
		_ = src.Close()
		t.Error("strict open: an empty wildcard must still fail")
	}
	if src, err := NewPDHSourceTolerant(paths); err == nil {
		_ = src.Close()
		t.Error("plain-tolerant open: an empty wildcard must still fail")
	}
	// A strict source (emptyOK false) refuses an empty refresh and leaves its counters alone.
	before := []pdhCounter{{path: `\HTTP Service Request Queues(a)\CurrentQueueSize`, handle: 500, wildcard: true}, {path: emptyFixedA, handle: 1}}
	p := &PDHSource{query: 42, counters: append([]pdhCounter(nil), before...), wildcards: []string{emptyQueueA}}
	if err := p.RefreshInstances(); !errors.Is(err, errPDHNoInstances) {
		t.Fatalf("strict refresh err = %v, want errPDHNoInstances", err)
	}
	if !reflect.DeepEqual(p.counters, before) {
		t.Fatalf("failed strict refresh changed counters: %+v", p.counters)
	}
}

func TestEmptyWildcardDoesNotHideARealExpansionFailure(t *testing.T) {
	x := &expandOnly{code: 0x80000001}
	x.install(t)
	if src, err := NewPDHSourceTolerantWild([]string{emptyQueueA, emptyFixedA}); err == nil {
		_ = src.Close()
		t.Fatal("a real expansion failure must still fail the open")
	}
	// And a refresh of a tolerant source still reports it.
	p := &PDHSource{query: 42, emptyOK: true, counters: []pdhCounter{{path: emptyFixedA, handle: 1}}, wildcards: []string{emptyQueueA}}
	if err := p.RefreshInstances(); err == nil || errors.Is(err, errPDHNoInstances) {
		t.Fatalf("refresh err = %v, want the real failure", err)
	}
}

func TestNoInstanceStatusClassification(t *testing.T) {
	for _, tc := range []struct {
		code uint32
		want bool
	}{{0x800007D1, true}, {0xC0000BB8, false}, {0xC0000BB9, false}, {0x80000001, false}, {0, false}} {
		e := &pdhStatusErr{code: tc.code}
		if got := errors.Is(e, errPDHNoInstances); got != tc.want {
			t.Errorf("status 0x%X: NoInstances = %v, want %v", tc.code, got, tc.want)
		}
		if tc.code == 0x800007D1 && (errors.Is(e, errPDHAbsent) || errors.Is(e, errPDHMissing)) {
			t.Error("no-instance must not look absent or missing")
		}
	}
}
