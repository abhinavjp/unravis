package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// bl1003Keys is testdata/series-http-keys.json: the http keys and labels of a three-pool recording (BL-1003 P-02). The MCP door
// test and the web card model read the same file.
type bl1003Keys struct {
	Totals     []string          `json:"totals"`
	FieldOrder []string          `json:"fieldOrder"`
	Pools      []string          `json:"pools"`
	Labels     map[string]string `json:"labels"`
}

func bl1003ReadKeys(t *testing.T) bl1003Keys {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(filepath.Join("testdata", "series-http-keys.json")))
	if err != nil {
		t.Fatal(err)
	}
	var k bl1003Keys
	if err := json.Unmarshal(raw, &k); err != nil {
		t.Fatal(err)
	}
	if len(k.Totals) != 3 || len(k.FieldOrder) != 4 || len(k.Pools) != 3 || len(k.Labels) != 12 {
		t.Fatalf("fixture shape: %d totals, %d fields, %d pools, %d labels", len(k.Totals), len(k.FieldOrder), len(k.Pools), len(k.Labels))
	}
	return k
}

// bl1003Recording is one sample with the three machine-wide lines and every queue counter of each pool, in the order given
// (the answer must not depend on the order the recorder wrote the pools in).
func bl1003Recording(start time.Time, pools ...string) []blackbox.Sample {
	g := &blackbox.HTTPGroup{ApplicationQueueRequests: f64(0), BlockedAsyncIORequests: f64(0), BlockedAsyncIORequestsPerSec: f64(0)}
	for i, p := range pools {
		v := float64(i)
		g.Queues = append(g.Queues, blackbox.HTTPQueue{Pool: p, CurrentQueueSize: f64(v), MaxQueueItemAge: f64(v), RejectedRequests: f64(v), ArrivalRate: f64(v)})
	}
	return []blackbox.Sample{{T: start, HTTP: g}}
}

func bl1003Series(samples []blackbox.Sample, start time.Time) bbSeriesAnswer {
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	return buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
}

func bl1003HTTPLines(a bbSeriesAnswer) []bbSeriesLine {
	var out []bbSeriesLine
	for _, l := range a.Lines {
		if l.Group == "http" {
			out = append(out, l)
		}
	}
	return out
}

// REQ-001, REQ-004, REQ-005: every per-pool line names the pool and the Perfmon counter in plain words, never its key; the size
// line ends "0 means nothing was waiting.", the oldest-age line says it has no value while nothing waits, and no pool line
// says "Integrated" (that note stays on the ASP.NET application queue line, D-2).
func TestHTTPPoolSeriesLabelsBL1003(t *testing.T) {
	k := bl1003ReadKeys(t)
	start := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	// Reverse name order on purpose.
	ans := bl1003Series(bl1003Recording(start, k.Pools[2], k.Pools[1], k.Pools[0]), start)
	lines := bl1003HTTPLines(ans)
	if len(lines) != 15 {
		t.Fatalf("http lines = %d, want 3 totals and 12 pool lines", len(lines))
	}
	pool := 0
	for _, l := range lines {
		if strings.Contains(l.Label, "Integrated") && l.Key != "http.applicationQueueRequests" {
			t.Errorf("%s: label %q says Integrated; the note belongs on the ASP.NET application queue line only", l.Key, l.Label)
		}
		want, ok := k.Labels[l.Key]
		if !ok {
			continue
		}
		pool++
		if l.Label == l.Key {
			t.Errorf("%s: the label is the key", l.Key)
		}
		if l.Label != want {
			t.Errorf("%s: label %q, want %q", l.Key, l.Label, want)
		}
		if strings.HasSuffix(l.Key, ".currentQueueSize") && !strings.HasSuffix(l.Label, "0 means nothing was waiting.") {
			t.Errorf("%s: size label %q does not end with the meaning of 0", l.Key, l.Label)
		}
		if strings.HasSuffix(l.Key, ".maxQueueItemAge") && !strings.Contains(strings.ToLower(l.Label), "no value while nothing is waiting") {
			t.Errorf("%s: oldest-age label %q does not say it has no value while nothing waits", l.Key, l.Label)
		}
	}
	if pool != 12 {
		t.Errorf("found %d of the 12 pool lines of the fixture", pool)
	}
	if l := lineOf(ans, "http.applicationQueueRequests"); l == nil || !strings.Contains(l.Label, "0 is normal in Integrated pipeline mode") {
		t.Errorf("the ASP.NET application queue line lost its Integrated-mode note: %+v", l)
	}
}

// REQ-002: the three machine-wide lines come first, then the lines in field order across pools (every size, every oldest age,
// every turned away, every arrival), pools in name order inside each field, then the pool manager's own per-pool lines. With 12
// pools the first 15 lines are the 3 totals and the 12 sizes, so the doors' 40-line cut keeps every pool's size for up to 37 pools.
func TestHTTPPoolSeriesOrderBL1003(t *testing.T) {
	k := bl1003ReadKeys(t)
	start := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	got := bl1003HTTPLines(bl1003Series(bl1003Recording(start, k.Pools[1], k.Pools[2], k.Pools[0]), start))
	var want []string
	want = append(want, k.Totals...)
	for _, f := range k.FieldOrder {
		for _, p := range k.Pools {
			want = append(want, "http."+p+"."+f)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("lines %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Key != want[i] {
			t.Errorf("line %d is %s, want %s", i, got[i].Key, want[i])
		}
	}

	var names []string
	for i := 11; i >= 0; i-- {
		names = append(names, fmt.Sprintf("Pool%02d", i))
	}
	samples := bl1003Recording(start, names...)
	samples[0].HTTP.Pools = []blackbox.AppPoolWAS{{Pool: "Pool00", State: f64(3)}}
	got = bl1003HTTPLines(bl1003Series(samples, start))
	if len(got) != 3+12*4+1 {
		t.Fatalf("lines %d, want 52", len(got))
	}
	for i := 0; i < 15; i++ {
		want := k.Totals[min(i, 2)]
		if i >= 3 {
			want = fmt.Sprintf("http.Pool%02d.currentQueueSize", i-3)
		}
		if got[i].Key != want {
			t.Errorf("line %d is %s, want %s", i, got[i].Key, want)
		}
	}
	if got[15].Key != "http.Pool00.maxQueueItemAge" || got[len(got)-2].Key != "http.Pool11.arrivalRate" || got[len(got)-1].Key != "http.Pool00.poolState" {
		t.Errorf("oldest ages follow the sizes and the pool manager's lines come last: %s ... %s, %s", got[15].Key, got[len(got)-2].Key, got[len(got)-1].Key)
	}
}

// REQ-006: a pool name with dots, spaces, brackets and a #2 suffix stays one pool of four lines, named as recorded; control
// characters are not shown (a bell and a next-line character here).
func TestHTTPPoolSeriesOddNamesBL1003(t *testing.T) {
	const odd = "api.example.com pool (blue)#2"
	start := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	ans := bl1003Series(bl1003Recording(start, odd, "Bell\x07Pool\u0085"), start)
	n := 0
	for _, l := range bl1003HTTPLines(ans) {
		if strings.HasPrefix(l.Key, "http."+odd+".") {
			n++
			if !strings.Contains(l.Label, "pool "+odd) {
				t.Errorf("%s: label %q does not name the pool %q", l.Key, l.Label, odd)
			}
		}
		if strings.HasPrefix(l.Key, "http.Bell") {
			if strings.ContainsAny(l.Label, "\x07\u0085") || !strings.Contains(l.Label, "pool BellPool") {
				t.Errorf("%s: label %q keeps a control character or loses the name", l.Key, l.Label)
			}
		}
	}
	if n != 4 {
		t.Errorf("the odd pool has %d lines, want its 4 queue lines", n)
	}
}

// REQ-020: two pools whose shown names are equal ignoring letter case and surrounding spaces never get equal labels; the later
// one in name order gets " (2)". The keys stay as recorded.
func TestPoolLabelsAreUniqueBL1003(t *testing.T) {
	start := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	samples := bl1003Recording(start, "orders ", "Orders", " ORDERS\t", "Shop")
	samples[0].HTTP.Pools = []blackbox.AppPoolWAS{{Pool: "Orders", State: f64(3)}, {Pool: "orders ", State: f64(3)}}
	lines := bl1003HTTPLines(bl1003Series(samples, start))
	seen := map[string]string{}
	for _, l := range lines {
		if k, dup := seen[l.Label]; dup {
			t.Errorf("%s and %s share the label %q", k, l.Key, l.Label)
		}
		seen[l.Label] = l.Key
	}
	// Name order is the recorded names' byte order: " ORDERS\t" keeps its name, "Orders" is the second and "orders " the third.
	want := map[string]string{ // the machine-wide lines and the pool state code by their start, every queue line whole
		"http.applicationQueueRequests":     "Requests waiting in ASP.NET application queues",
		"http.blockedAsyncIORequests":       "IIS requests currently blocked by bandwidth limits",
		"http.blockedAsyncIORequestsPerSec": "IIS requests blocked by bandwidth limits per second",
	}
	for raw, shown := range map[string]string{" ORDERS\t": "ORDERS", "Orders": "Orders (2)", "orders ": "orders (3)", "Shop": "Shop"} {
		want["http."+raw+".currentQueueSize"] = "Requests waiting in the queue (CurrentQueueSize), pool " + shown + ". 0 means nothing was waiting."
		want["http."+raw+".maxQueueItemAge"] = "Oldest waiting request (MaxQueueItemAge), pool " + shown + ". No value while nothing is waiting."
		want["http."+raw+".rejectedRequests"] = "Requests turned away (RejectedRequests), pool " + shown
		want["http."+raw+".arrivalRate"] = "New requests arriving (ArrivalRate), pool " + shown
	}
	want["http.Orders.poolState"] = "App pool state code (pool Orders (2)): a code, not a count"
	want["http.orders .poolState"] = "App pool state code (pool orders (3)): a code, not a count"
	n := 0
	for _, l := range lines {
		w, ok := want[l.Key]
		if !ok {
			t.Errorf("unexpected line %s %q", l.Key, l.Label)
			continue
		}
		n++
		_, total := bbSeriesLabels[l.Key]
		byStart := total || strings.HasSuffix(l.Key, ".poolState")
		if (byStart && !strings.HasPrefix(l.Label, w)) || (!byStart && l.Label != w) {
			t.Errorf("%s: label %q, want %q", l.Key, l.Label, w)
		}
	}
	if n != len(lines) || n != 3+4*4+2 {
		t.Errorf("checked %d of %d lines, want 21", n, len(lines))
	}
}

// BL-1045 with BL-1003: when the recorder knows a pool's sites, the size line keeps them at the end, in the words the charts
// screen reads ("(pool X, used by site Y)"), and still names the counter and the meaning of 0.
func TestBL1003QueueLabelKeepsSites(t *testing.T) {
	start := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	samples := bl1003Recording(start, "Orders", "orders ")
	samples[0].HTTP.Queues[1].Sites = []string{"Shop (W3SVC2)"}
	ans := bl1003Series(samples, start)
	const want = "Requests waiting in the queue (CurrentQueueSize). 0 means nothing was waiting (pool orders (2), used by site Shop (W3SVC2))" // "Orders" is first
	if l := lineOf(ans, "http.orders .currentQueueSize"); l == nil || l.Label != want {
		t.Errorf("size line with a site = %+v, want label %q", l, want)
	}
}
