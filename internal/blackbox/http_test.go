package blackbox

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHTTPFixedQueueCounters(t *testing.T) {
	const app = `\ASP.NET Applications(__Total__)\Requests In Application Queue`
	const blocked = `\Web Service(_Total)\Current Blocked Async I/O Requests`
	const total = `\Web Service(_Total)\Total Blocked Async I/O Requests`
	for _, path := range []string{app, blocked, total} {
		if !slices.Contains(httpPaths, path) {
			t.Errorf("PDH query omits %s", path)
		}
	}
	src := &httpFakeSource{paths: []string{app, blocked, total}}
	g := newHTTPTestGroup(t, src, func() bool { return true })
	for i, tc := range []struct {
		name     string
		readings []CounterReading
		want     string
	}{
		{"absent", nil, `null`},
		{"specific instances and invalid numbers", []CounterReading{
			aspnetReading(`\ASP.NET Applications(example)\Requests In Application Queue`, 100),
			aspnetReading(`\Web Service(example)\Current Blocked Async I/O Requests`, 100),
			aspnetReading(app, math.NaN()), aspnetReading(blocked, math.Inf(1)), aspnetReading(total, math.Inf(-1)),
		}, `null`},
		{"first baseline", []CounterReading{aspnetReading(app, 2), aspnetReading(blocked, 0), aspnetReading(total, 40)}, `{"applicationQueueRequests":2,"blockedAsyncIORequests":0}`},
		{"second baseline", []CounterReading{aspnetReading(total, 55)}, `null`},
		{"invalid status", []CounterReading{{Path: total, Value: 999, OK: true, Status: 2}}, `null`},
		{"rate across skipped sample", []CounterReading{aspnetReading(total, 115)}, `{"blockedAsyncIORequestsPerSec":2}`},
		{"service reset", []CounterReading{aspnetReading(total, 0)}, `null`},
		{"second baseline after reset", []CounterReading{aspnetReading(total, 15)}, `null`},
		{"no new blocks", []CounterReading{aspnetReading(total, 15)}, `{"blockedAsyncIORequestsPerSec":0}`},
	} {
		src.readings = tc.readings
		out, err := g.Collect(time.Unix(1000+int64(i)*15, 0), 15)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got, err := json.Marshal(out)
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: got %s (%v), want %s", tc.name, got, err, tc.want)
		}
	}
}

func TestOpenHTTPWithMissingCounters(t *testing.T) {
	for _, tc := range []struct {
		name   string
		paths  []string
		absent bool
	}{
		{"only HTTP.sys", []string{httpPath("pool-a", "CurrentQueueSize")}, false},
		{"only Web Service", []string{`\Web Service(_Total)\Current Blocked Async I/O Requests`}, false},
		{"all absent", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, calls := swapTolerantOpen(t, neverCalled(t), func([]string) (pathCounterSource, error) {
				if tc.absent {
					return nil, pdhAbsentOpenErr()
				}
				return &fakePathSource{paths: tc.paths}, nil
			})
			g, err := newHTTPGroup(GroupDeps{})
			if tc.absent {
				if g != nil || notApplicableReason(err) == "" {
					t.Fatalf("all absent: group %v, error %v", g, err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = g.(*httpGroup).Close() })
			}
			if len(*calls) != 1 || !slices.Equal((*calls)[0], httpPaths) {
				t.Fatalf("PDH opens = %q, want one combined query", *calls)
			}
		})
	}
}

// httpFakeSource is a fake CounterSource with expansion bookkeeping: Paths
// feeds the spec build, RefreshInstances records re-expansion calls.
type httpFakeSource struct {
	paths     []string
	readings  []CounterReading
	refreshes int
	closed    bool
}

func (f *httpFakeSource) Collect() ([]CounterReading, error) { return f.readings, nil }
func (f *httpFakeSource) Close() error                       { f.closed = true; return nil }
func (f *httpFakeSource) Paths() []string                    { return f.paths }
func (f *httpFakeSource) RefreshInstances() error            { f.refreshes++; return nil }

func httpPath(pool, counter string) string {
	return `\HTTP Service Request Queues(` + pool + `)\` + counter
}

func httpReading(pool, counter string, v float64) CounterReading {
	return CounterReading{Path: httpPath(pool, counter), Value: v, OK: true}
}

func newHTTPTestGroup(t *testing.T, src *httpFakeSource, changed func() bool) *httpGroup {
	t.Helper()
	g, err := newHTTPGroup(GroupDeps{Source: src, Cores: 4, ProcessSetChanged: changed})
	if err != nil {
		t.Fatalf("newHTTPGroup: %v", err)
	}
	return g.(*httpGroup)
}

func TestHTTPGroupMapsPools(t *testing.T) {
	src := &httpFakeSource{}
	for _, pool := range []string{"pool-a", "pool-b"} {
		for _, c := range []string{"CurrentQueueSize", "MaxQueueItemAge", "RejectedRequests", "ArrivalRate"} {
			src.paths = append(src.paths, httpPath(pool, c))
		}
	}
	src.readings = []CounterReading{
		httpReading("pool-a", "CurrentQueueSize", 3),
		httpReading("pool-a", "MaxQueueItemAge", 120),
		httpReading("pool-a", "RejectedRequests", 2),
		httpReading("pool-a", "ArrivalRate", 50),
		httpReading("pool-b", "CurrentQueueSize", 7),
		httpReading("pool-b", "MaxQueueItemAge", 40),
		httpReading("pool-b", "RejectedRequests", 1),
		httpReading("pool-b", "ArrivalRate", 90),
	}
	// Machine-wide: Targets lists only pool-a, but every queue must appear.
	gi, err := newHTTPGroup(GroupDeps{Source: src, Cores: 4, Targets: func() []ResolvedTarget {
		return []ResolvedTarget{{Key: "pool:pool-a", Pool: "pool-a"}}
	}})
	if err != nil {
		t.Fatalf("newHTTPGroup: %v", err)
	}
	g := gi.(*httpGroup)
	now := time.Unix(1000, 0)
	var grp *HTTPGroup
	for i := 0; i < 3; i++ { // two baselines, then the rates emit
		v, err := g.Collect(now.Add(time.Duration(i)*15*time.Second), 15)
		if err != nil {
			t.Fatalf("tick %d: %v", i+1, err)
		}
		grp, _ = v.(*HTTPGroup)
		if grp == nil {
			t.Fatalf("tick %d: nil group with valid readings", i+1)
		}
	}
	if len(grp.Queues) != 2 {
		t.Fatalf("queues = %d, want 2 (machine-wide, not filtered to Targets)", len(grp.Queues))
	}
	a, b := grp.Queues[0], grp.Queues[1]
	if a.Pool != "pool-a" || b.Pool != "pool-b" {
		t.Fatalf("pools = %q,%q; want pool-a,pool-b", a.Pool, b.Pool)
	}
	check := func(name string, got *float64, want float64) {
		t.Helper()
		if got == nil || *got != want {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	check("a.CurrentQueueSize", a.CurrentQueueSize, 3)
	check("a.MaxQueueItemAge", a.MaxQueueItemAge, 120)
	check("a.RejectedRequests", a.RejectedRequests, 2)
	check("a.ArrivalRate", a.ArrivalRate, 50)
	check("b.CurrentQueueSize", b.CurrentQueueSize, 7)
	check("b.MaxQueueItemAge", b.MaxQueueItemAge, 40)
	check("b.RejectedRequests", b.RejectedRequests, 1)
	check("b.ArrivalRate", b.ArrivalRate, 90)
}

func TestHTTPGroupMissingOmitted(t *testing.T) {
	src := &httpFakeSource{
		paths: []string{
			httpPath("pool-a", "CurrentQueueSize"),
			httpPath("pool-a", "MaxQueueItemAge"),
			httpPath("pool-b", "CurrentQueueSize"),
		},
		readings: []CounterReading{
			httpReading("pool-a", "CurrentQueueSize", 5),
			{Path: httpPath("pool-a", "MaxQueueItemAge"), Value: 99, Status: 1, OK: false},
			{Path: httpPath("pool-b", "CurrentQueueSize"), Value: 4, Status: 1, OK: false},
		},
	}
	g := newHTTPTestGroup(t, src, nil)
	v, err := g.Collect(time.Unix(1000, 0), 0)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	grp := v.(*HTTPGroup)
	if len(grp.Queues) != 1 {
		t.Fatalf("queues = %d, want 1 (pool with no valid field omitted)", len(grp.Queues))
	}
	q := grp.Queues[0]
	if q.Pool != "pool-a" {
		t.Fatalf("pool = %q, want pool-a", q.Pool)
	}
	if q.CurrentQueueSize == nil || *q.CurrentQueueSize != 5 {
		t.Fatalf("CurrentQueueSize = %v, want 5", q.CurrentQueueSize)
	}
	if q.MaxQueueItemAge != nil {
		t.Fatalf("invalid counter emitted %v; missing must stay nil, never 0", *q.MaxQueueItemAge)
	}
}

func TestHTTPGroupRateGated(t *testing.T) {
	src := &httpFakeSource{
		paths: []string{
			httpPath("pool-a", "CurrentQueueSize"),
			httpPath("pool-a", "ArrivalRate"),
			httpPath("pool-a", "RejectedRequests"),
		},
		readings: []CounterReading{
			httpReading("pool-a", "CurrentQueueSize", 1),
			httpReading("pool-a", "ArrivalRate", 50),
			httpReading("pool-a", "RejectedRequests", 2),
		},
	}
	g := newHTTPTestGroup(t, src, nil)
	now := time.Unix(1000, 0)
	for i := 0; i < 2; i++ {
		v, err := g.Collect(now.Add(time.Duration(i)*15*time.Second), 15)
		if err != nil {
			t.Fatalf("tick %d: %v", i+1, err)
		}
		q := v.(*HTTPGroup).Queues[0]
		if q.ArrivalRate != nil || q.RejectedRequests != nil {
			t.Fatalf("tick %d: rate emitted before two baselines", i+1)
		}
		if q.CurrentQueueSize == nil {
			t.Fatalf("tick %d: gauge absent", i+1)
		}
	}
	v, err := g.Collect(now.Add(30*time.Second), 15)
	if err != nil {
		t.Fatalf("tick 3: %v", err)
	}
	q := v.(*HTTPGroup).Queues[0]
	if q.ArrivalRate == nil || *q.ArrivalRate != 50 {
		t.Fatalf("ArrivalRate = %v, want 50 after two baselines", q.ArrivalRate)
	}
	if q.RejectedRequests == nil || *q.RejectedRequests != 2 {
		t.Fatalf("RejectedRequests = %v, want 2 after two baselines", q.RejectedRequests)
	}
}

func TestHTTPGroupEmptyNil(t *testing.T) {
	src := &httpFakeSource{
		paths:    []string{httpPath("pool-a", "CurrentQueueSize")},
		readings: []CounterReading{{Path: httpPath("pool-a", "CurrentQueueSize"), Value: 5, Status: 1, OK: false}},
	}
	g := newHTTPTestGroup(t, src, nil)
	v, err := g.Collect(time.Unix(1000, 0), 0)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if v != nil {
		t.Fatalf("group = %v, want nil when nothing is valid", v)
	}
	src.readings = nil // no readings at all: still nil, nil
	v, err = g.Collect(time.Unix(1015, 0), 15)
	if err != nil || v != nil {
		t.Fatalf("empty readings: (%v, %v), want (nil, nil)", v, err)
	}
}

func TestHTTPGroupRefreshOnChange(t *testing.T) {
	src := &httpFakeSource{
		paths:    []string{httpPath("pool-a", "CurrentQueueSize")},
		readings: []CounterReading{httpReading("pool-a", "CurrentQueueSize", 1)},
	}
	changed := false
	g := newHTTPTestGroup(t, src, func() bool { return changed })
	now := time.Unix(1000, 0)
	if _, err := g.Collect(now, 0); err != nil {
		t.Fatal(err)
	}
	if src.refreshes != 0 {
		t.Fatalf("refreshes = %d, want 0 without a process-set change", src.refreshes)
	}
	// The process set changes: a new pool appears; re-expand once, pick it up.
	changed = true
	src.paths = append(src.paths, httpPath("pool-b", "CurrentQueueSize"))
	src.readings = append(src.readings, httpReading("pool-b", "CurrentQueueSize", 2))
	v, err := g.Collect(now.Add(15*time.Second), 15)
	if err != nil {
		t.Fatal(err)
	}
	if src.refreshes != 1 {
		t.Fatalf("refreshes = %d, want 1 on change", src.refreshes)
	}
	if grp := v.(*HTTPGroup); len(grp.Queues) != 2 {
		t.Fatalf("queues = %d, want 2 after re-expansion", len(grp.Queues))
	}
	changed = false
	if _, err := g.Collect(now.Add(30*time.Second), 15); err != nil {
		t.Fatal(err)
	}
	if src.refreshes != 1 {
		t.Fatalf("refreshes = %d, want no re-expand without a change", src.refreshes)
	}
}

func TestHTTPGroupRegistered(t *testing.T) {
	registryMu.Lock()
	reg, ok := registry["http"]
	registryMu.Unlock()
	if !ok {
		t.Fatal("http group not registered from init()")
	}
	if !reg.optional {
		t.Fatal("http group must be optional (ships off when it breaks budget)")
	}
}

// W4-05: a pool name containing parentheses must still parse. The instance ends
// at ")\", not at the first ')'.
func TestHTTPPathPoolWithParentheses(t *testing.T) {
	for _, tc := range []struct {
		pool string
		want bool
	}{
		{"MyApp (Staging)", true},
		{"Payroll (EU) (Prod)", true},
		{"PlainPool", true},
		{"Pool_1", true},
	} {
		path := httpQueuePrefix + tc.pool + `)\CurrentQueueSize`
		pool, field, _, ok := parseHTTPPath(path)
		if ok != tc.want {
			t.Errorf("parseHTTPPath(%q) ok = %v, want %v", path, ok, tc.want)
			continue
		}
		if ok && (pool != tc.pool || field == "") {
			t.Errorf("parseHTTPPath(%q) = (%q, %q), want pool %q and a field", path, pool, field, tc.pool)
		}
	}
	// A path with no instance terminator is still rejected, never guessed.
	if _, _, _, ok := parseHTTPPath(httpQueuePrefix + "NoTerminator"); ok {
		t.Error("a path without the instance terminator was accepted")
	}
}

// The versioned per-application object ("ASP.NET Apps v4.0.30319", Microsoft names versioned categories
// "ASP.NET Apps vx.xxxxx") reports the same counter on a host where an older ASP.NET owns the generic
// "ASP.NET Applications" object. Only one value is ever recorded, the generic one first, never a sum.
// The exact object name is from the Microsoft pattern and a published counter list, not a live host.
func TestHTTPApplicationQueueVersionedObject(t *testing.T) {
	const generic = `\ASP.NET Applications(__Total__)\Requests In Application Queue`
	const versioned = `\ASP.NET Apps v4.0.30319(__Total__)\Requests In Application Queue`
	if !slices.Contains(httpPaths, versioned) {
		t.Fatalf("PDH query omits %s", versioned)
	}
	nan := math.NaN()
	for _, tc := range []struct {
		name     string
		readings []CounterReading
		want     string
	}{
		{"both objects: generic wins, no sum", []CounterReading{aspnetReading(generic, 3), aspnetReading(versioned, 4)}, `{"applicationQueueRequests":3}`},
		{"both objects, generic is a real zero: zero wins", []CounterReading{aspnetReading(generic, 0), aspnetReading(versioned, 9)}, `{"applicationQueueRequests":0}`},
		{"only versioned", []CounterReading{aspnetReading(versioned, 4)}, `{"applicationQueueRequests":4}`},
		{"only generic", []CounterReading{aspnetReading(generic, 2)}, `{"applicationQueueRequests":2}`},
		{"generic invalid, versioned valid", []CounterReading{aspnetReading(generic, nan), aspnetReading(versioned, 6)}, `{"applicationQueueRequests":6}`},
		{"generic status bad, versioned valid", []CounterReading{{Path: generic, Value: 5, OK: true, Status: 2}, aspnetReading(versioned, 7)}, `{"applicationQueueRequests":7}`},
		{"both invalid", []CounterReading{aspnetReading(generic, nan), aspnetReading(versioned, math.Inf(1))}, `null`},
		{"versioned genuine zero", []CounterReading{aspnetReading(versioned, 0)}, `{"applicationQueueRequests":0}`},
		{"other versions and instances are not read", []CounterReading{
			aspnetReading(`\ASP.NET Apps v2.0.50727(__Total__)\Requests In Application Queue`, 8),
			aspnetReading(`\ASP.NET Apps v4.0.30319(_LM_W3SVC_1_ROOT_app)\Requests In Application Queue`, 8)}, `null`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := &httpFakeSource{paths: nil, readings: tc.readings}
			g := newHTTPTestGroup(t, src, nil)
			out, err := g.Collect(time.Unix(1000, 0), 15)
			if err != nil {
				t.Fatal(err)
			}
			got, err := json.Marshal(out)
			if err != nil || string(got) != tc.want {
				t.Errorf("got %s (%v), want %s", got, err, tc.want)
			}
			if strings.Contains(string(got), "V4") || strings.Contains(string(got), "x00") {
				t.Errorf("the internal key leaked into the sample: %s", got)
			}
		})
	}
}

// A host that lacks part of the http counters still collects and refreshes on what it has (the open itself is
// TestOpenHTTPWithMissingCounters). The opened source is driven for several rounds, with a process-set change
// each round, and an HTTP.sys queue that appears later is picked up.
func TestHTTPOpenedWithMissingCountersCollectsAndRefreshes(t *testing.T) {
	const app = `\ASP.NET Applications(__Total__)\Requests In Application Queue`
	const blocked = `\Web Service(_Total)\Current Blocked Async I/O Requests`
	const total = `\Web Service(_Total)\Total Blocked Async I/O Requests`
	for _, tc := range []struct {
		name         string
		paths        []string
		readings     []CounterReading
		wantFirst    string
		laterPaths   []string // after the first rounds, an HTTP.sys queue appears
		laterReading []CounterReading
		wantLater    string
	}{
		{"fixed counters only (no HTTP.sys queue yet)", []string{app, blocked, total},
			[]CounterReading{aspnetReading(app, 1), aspnetReading(blocked, 0), aspnetReading(total, 5)},
			`{"applicationQueueRequests":1,"blockedAsyncIORequests":0}`,
			[]string{app, blocked, total, httpPath("pool-a", "CurrentQueueSize")},
			[]CounterReading{aspnetReading(app, 1), aspnetReading(blocked, 0), aspnetReading(total, 5), httpReading("pool-a", "CurrentQueueSize", 4)},
			`{"queues":[{"pool":"pool-a","currentQueueSize":4}],"applicationQueueRequests":1,"blockedAsyncIORequests":0,"blockedAsyncIORequestsPerSec":0}`},
		{"Web Service only", []string{blocked},
			[]CounterReading{aspnetReading(blocked, 2)},
			`{"blockedAsyncIORequests":2}`,
			[]string{blocked, httpPath("pool-a", "CurrentQueueSize")},
			[]CounterReading{aspnetReading(blocked, 2), httpReading("pool-a", "CurrentQueueSize", 1)},
			`{"queues":[{"pool":"pool-a","currentQueueSize":1}],"blockedAsyncIORequests":2}`},
		{"HTTP.sys only", []string{httpPath("pool-a", "CurrentQueueSize")},
			[]CounterReading{httpReading("pool-a", "CurrentQueueSize", 3)},
			`{"queues":[{"pool":"pool-a","currentQueueSize":3}]}`,
			[]string{httpPath("pool-a", "CurrentQueueSize"), httpPath("pool-b", "CurrentQueueSize")},
			[]CounterReading{httpReading("pool-a", "CurrentQueueSize", 3), httpReading("pool-b", "CurrentQueueSize", 8)},
			`{"queues":[{"pool":"pool-a","currentQueueSize":3},{"pool":"pool-b","currentQueueSize":8}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := &httpFakeSource{paths: tc.paths, readings: tc.readings}
			swapTolerantOpen(t, neverCalled(t), func([]string) (pathCounterSource, error) { return src, nil })
			created, err := newHTTPGroup(GroupDeps{Cores: 4, ProcessSetChanged: func() bool { return true }})
			if err != nil {
				t.Fatal(err)
			}
			g := created.(*httpGroup)
			t.Cleanup(func() { _ = g.Close() })
			now := time.Unix(1000, 0)
			collect := func(i int) string {
				out, err := g.Collect(now.Add(time.Duration(i)*15*time.Second), 15)
				if err != nil {
					t.Fatalf("round %d: %v", i, err)
				}
				b, _ := json.Marshal(out)
				return string(b)
			}
			if got := collect(0); got != tc.wantFirst {
				t.Errorf("first round: got %s, want %s", got, tc.wantFirst)
			}
			collect(1)
			collect(2)
			if src.refreshes != 3 {
				t.Errorf("refreshes = %d, want one per changed round (3)", src.refreshes)
			}
			src.paths, src.readings = tc.laterPaths, tc.laterReading
			if got := collect(3); got != tc.wantLater {
				t.Errorf("after the queue appeared: got %s, want %s", got, tc.wantLater)
			}
		})
	}
}

// A refresh that fails (a real PDH failure) is the group's error and is not swallowed, while a source with
// no queue counters at all (nothing to refresh) collects on.
func TestHTTPRefreshErrorIsReportedAndRecovers(t *testing.T) {
	src := &httpErrRefreshSource{httpFakeSource: httpFakeSource{paths: []string{`\Web Service(_Total)\Current Blocked Async I/O Requests`}}}
	src.readings = []CounterReading{aspnetReading(`\Web Service(_Total)\Current Blocked Async I/O Requests`, 1)}
	g, err := newHTTPGroup(GroupDeps{Source: src, Cores: 4, ProcessSetChanged: func() bool { return true }})
	if err != nil {
		t.Fatal(err)
	}
	src.fail = true
	if _, err := g.Collect(time.Unix(1000, 0), 15); err == nil {
		t.Fatal("a failed refresh must be reported")
	}
	src.fail = false
	out, err := g.Collect(time.Unix(1015, 0), 15)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(out); string(b) != `{"blockedAsyncIORequests":1}` {
		t.Errorf("after recovery: %s", b)
	}
}

type httpErrRefreshSource struct {
	httpFakeSource
	fail bool
}

func (f *httpErrRefreshSource) RefreshInstances() error {
	if f.fail {
		return errors.New("refresh failed")
	}
	return f.httpFakeSource.RefreshInstances()
}
