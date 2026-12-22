package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/mcp"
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

// BL-1045 with BL-1003: when the recorder knows a pool's sites, the size line keeps BL-1045's label exactly ("Requests waiting
// in queue (pool X, used by site Y)"): the charts screen shows the server's label of an http line holding "(pool ", cut at 120
// characters, and reads the sites back from its end, so a longer start would cut the site off. This is the one exception to
// REQ-005 (notes.md). The pool's other lines, and the size line of a pool with no sites, keep the BL-1003 labels.
func TestBL1003QueueLabelKeepsSites(t *testing.T) {
	start := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	samples := bl1003Recording(start, "Orders", "orders ", "SiteNamesPool")
	samples[0].HTTP.Queues[1].Sites = []string{"Shop (W3SVC2)"}
	samples[0].HTTP.Queues[2].Sites = []string{"Shop (W3SVC93)"}
	ans := bl1003Series(samples, start)
	for key, want := range map[string]string{
		"http.orders .currentQueueSize": "Requests waiting in queue (pool orders (2), used by site Shop (W3SVC2))", // "Orders" is first
		// The fake label of tools/e2e/specs/bb-charts-site-names.spec.ts (BL-1045), which must stay what the server sends.
		"http.SiteNamesPool.currentQueueSize": "Requests waiting in queue (pool SiteNamesPool, used by site Shop (W3SVC93))",
		"http.Orders.currentQueueSize":        "Requests waiting in the queue (CurrentQueueSize), pool Orders. 0 means nothing was waiting.",
		"http.orders .maxQueueItemAge":        "Oldest waiting request (MaxQueueItemAge), pool orders (2). No value while nothing is waiting.",
	} {
		if l := lineOf(ans, key); l == nil || l.Label != want {
			t.Errorf("%s = %+v, want label %q", key, l, want)
		}
	}
}

// REQ-006, REQ-020: invisible format characters (zero-width space, right-to-left override) are not shown either, so a name
// that differs from another only by them gets " (2)"; a name made only of spaces is shown quoted, never as blank space.
func TestPoolNamesDropFormatCharactersBL1003(t *testing.T) {
	start := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	lines := bl1003HTTPLines(bl1003Series(bl1003Recording(start, "Orders", "Orders\u200b", "Ord\u202eers", "   "), start))
	want := map[string]string{"Orders": "Orders", "Orders\u200b": "Orders (2)", "Ord\u202eers": "Orders (3)", "   ": `"   "`}
	n := 0
	for _, l := range lines {
		pool, field, ok := bbHTTPPoolKey(l.Key)
		if !ok || field != "rejectedRequests" {
			continue
		}
		n++
		if w := "Requests turned away (RejectedRequests), pool " + want[pool]; l.Label != w {
			t.Errorf("%q: label %q, want %q", l.Key, l.Label, w)
		}
		if strings.ContainsAny(l.Label, "\u200b\u202e") {
			t.Errorf("%q: label %q keeps a format character", l.Key, l.Label)
		}
	}
	if n != len(want) {
		t.Errorf("found %d of %d pools", n, len(want))
	}
}

// bl1003MCPLines calls blackbox_get_series for the http group through the MCP door over the real routes, except that the series
// route answers with the server's own builder over samples (so the lines come in the server's real order), and returns the keys.
func bl1003MCPLines(t *testing.T, samples []blackbox.Sample, start time.Time) ([]string, bool) {
	t.Helper()
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-pools", nil))
	it := b.mustAdd(share, "")
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, bbWindow{Start: start, End: start.Add(time.Hour)}, 60)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/"+it.ID+"/series") {
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(ans); err != nil {
				t.Error(err)
			}
			return
		}
		b.e.h.ServeHTTP(w, r)
	})
	args := `{"id":"` + it.ID + `","start":"` + start.Format(time.RFC3339) + `","end":"` + start.Add(time.Hour).Format(time.RFC3339) + `","groups":["http"]}`
	got, err := mcp.NewLocal(h, testToken).Call(context.Background(), "blackbox_get_series", json.RawMessage(args))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Lines     []struct{ Key string } `json:"lines"`
		Truncated bool                   `json:"truncated"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(out.Lines))
	for _, l := range out.Lines {
		keys = append(keys, l.Key)
	}
	return keys, out.Truncated
}

// bl1003StoppedPools is a recording of n pools (Pool00 ...) with every queue counter and the pool manager's counters, in two
// samples a minute apart; the pool that sorts last stops in the second (its state code goes from running to stopped).
func bl1003StoppedPools(start time.Time, n int) []blackbox.Sample {
	var names []string
	for i := 0; i < n; i++ {
		names = append(names, fmt.Sprintf("Pool%02d", i))
	}
	samples := append(bl1003Recording(start, names...), bl1003Recording(start.Add(time.Minute), names...)...)
	for s := range samples {
		for i, p := range names {
			state := 3.0
			if s == 1 && i == n-1 {
				state = 5
			}
			samples[s].HTTP.Pools = append(samples[s].HTTP.Pools, blackbox.AppPoolWAS{Pool: p, State: f64(state), WorkerProcesses: f64(1),
				WorkerFailures: f64(0), WorkerStartupFailures: f64(0), Recycles: f64(0), WorkerPingFailures: f64(0)})
		}
	}
	return samples
}

// BL-1003 REQ-002 with BL-1153 R-05, from the server's real line order through the MCP door's 40-line cut: with 37 pools every
// pool's size survives, the stopped pool's first; with 12 pools every size survives and so does every line of the stopped pool.
func TestBL1003MCPKeepsEveryPoolSize(t *testing.T) {
	start := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	for _, n := range []int{37, 12} {
		t.Run(fmt.Sprintf("%d pools", n), func(t *testing.T) {
			keys, truncated := bl1003MCPLines(t, bl1003StoppedPools(start, n), start)
			if len(keys) != 40 || !truncated {
				t.Fatalf("lines %d truncated %v, want 40 and true", len(keys), truncated)
			}
			in := map[string]int{}
			for i, k := range keys {
				in[k] = i
			}
			for i := 0; i < n; i++ {
				if _, ok := in[fmt.Sprintf("http.Pool%02d.currentQueueSize", i)]; !ok {
					t.Errorf("the size of Pool%02d was cut: %v", i, keys)
				}
			}
			stopped := fmt.Sprintf("http.Pool%02d.", n-1)
			if keys[3] != stopped+"currentQueueSize" || keys[4] != "http.Pool00.currentQueueSize" {
				t.Errorf("want the three machine-wide lines, then the stopped pool's size, then the others by name: %v", keys[:6])
			}
			if n == 12 {
				for _, f := range []string{"maxQueueItemAge", "rejectedRequests", "arrivalRate", "poolState", "workerFailures", "workerProcesses"} {
					if _, ok := in[stopped+f]; !ok {
						t.Errorf("the stopped pool lost its %s line: %v", f, keys)
					}
				}
			}
		})
	}
}
