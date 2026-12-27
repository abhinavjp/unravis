package cmdtree

// Backlog: BL-800.

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clisrv"
	"api-audit-explorer/internal/mcp"
)

const (
	routesOnFrom = "2026-12-01T11:00:00Z"
	routesOnTo   = "2026-12-01T12:00:00Z"
	// plantedRoute is what no recorder writes: a part that could be a name. Every door shows it as {id}.
	plantedRoute = "/api/employees/zanzibar-smith"
)

// routesMachine is three hours of a web server whose split by route is off in the first hour and on after it. extra is one more route.
func routesMachine(t *testing.T, extra string) string {
	t.Helper()
	dir, now := t.TempDir(), opsFixT0
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 10, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	figures := func(n, errors uint64, ms uint32, bucket int) blackbox.IISLogRouteFigures {
		f := blackbox.IISLogRouteFigures{IISLogCounts: &blackbox.IISLogCounts{Requests: n, Status2xx: n - errors, Status5xx: errors}, Hist: make([]uint64, bucket+1),
			IISLogTimes: &blackbox.IISLogTimes{Timed: n, P50Ms: ms, P95Ms: ms, P99Ms: ms, MaxMs: ms}}
		f.Hist[bucket] = n
		if ms > 1000 {
			f.Over1s, f.SlowMs = n, n*uint64(ms)
		}
		return f
	}
	for i := range 3 * 360 {
		now = opsFixT0.Add(time.Duration(i*10) * time.Second)
		cpu := 20 + float64(i%3)
		sites := []blackbox.IISLogSite{{Name: "W3SVC2", SiteName: "Payroll planted", IISLogCounts: &blackbox.IISLogCounts{Requests: 16}},
			{Name: "W3SVC10", IISLogCounts: &blackbox.IISLogCounts{Requests: 2}, Flags: []string{blackbox.IISLogFlagRollover}}}
		if !now.Before(opsFixT0.Add(time.Hour)) {
			other := figures(1, 0, 3, 2)
			sites[0].Routes = &blackbox.IISLogRoutes{Other: &other, List: []blackbox.IISLogRoute{
				{Method: "GET", Route: "/api/employees/{id}", IISLogRouteFigures: figures(10, 1, 7, 3)},
				{Method: "POST", Route: "/api/payroll/calculate", IISLogRouteFigures: figures(3, 0, 2000, 11)},
				{Method: "PUT", Route: extra, IISLogRouteFigures: figures(2, 2, 5, 3)},
			}}
			sites[1].Routes = &blackbox.IISLogRoutes{List: []blackbox.IISLogRoute{{Method: "GET", Route: "/api/employees/{id}", IISLogRouteFigures: figures(2, 0, 9, 4)}}}
		}
		if err := st.Append(blackbox.Sample{Run: "r1", Seq: uint64(i + 1), T: now, CPU: &cpu, IISLog: &blackbox.IISLogGroup{CoverSec: 10, Sites: sites}}, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	return dir
}

// routesOf is the ranking in an answer, with the display names of the sites taken out: the ops door does not print them.
func routesOf(t *testing.T, raw []byte) (string, opsIISRoutes) {
	t.Helper()
	var r opsIISRoutes
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatalf("%v: %.300s", err, raw)
	}
	for _, rows := range [][]blackbox.IISRouteRow{r.Routes, r.Other} {
		for i := range rows {
			rows[i].SiteName = ""
		}
	}
	for i := range r.Sites {
		r.Sites[i].SiteName = ""
	}
	same := r
	same.Note = ""
	b, _ := json.Marshal(same)
	return string(b), r
}

func opsRoutesOf(t *testing.T, d map[string]any) (string, opsIISRoutes) {
	t.Helper()
	b, _ := json.Marshal(d["iisRoutes"])
	return routesOf(t, b)
}

// TestBL800DoorsEqual: one recording gives the same ranked rows through the app's route, its command line, its MCP tool and the ops reader.
func TestBL800DoorsEqual(t *testing.T) {
	e := newOpsEnv(t)
	dir := routesMachine(t, plantedRoute)
	e.useRecording(dir)
	dash, id := rankDash(t, dir)
	bridge := func() *mcp.Bridge {
		return mcp.NewLocal(dash, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))
	}
	o := newOwner(t, clisrv.MCPBackend(bridge()))
	for name, c := range map[string]struct {
		from, by, site string
		limit          int
		first          string
		total          int
	}{
		"slow":             {routesOnFrom, "slow", "", 20, "POST /api/payroll/calculate", 4},
		"errors, off part": {"2026-12-01T10:30:00Z", "errors", "", 2, "PUT /api/employees/{id}", 4},
		"requests, a site": {routesOnFrom, "requests", "W3SVC10", 20, "GET /api/employees/{id}", 1},
		"split off":        {"2026-12-01T10:00:00Z", "slow", "", 20, "", 0},
	} {
		t.Run(name, func(t *testing.T) {
			to, limit := routesOnTo, strconv.Itoa(c.limit)
			if name == "split off" {
				to = "2026-12-01T10:30:00Z"
			}
			body, site, opsArgs, cliArgs := "", "", []string{"--iis-routes", "--route-sort", c.by, "--route-limit", limit}, []string{"--sort", c.by, "--limit", limit}
			if c.site != "" {
				site = `,"site":"` + c.site + `"`
				opsArgs, cliArgs = append(opsArgs, "--route-site", c.site), append(cliArgs, "--site", c.site)
			}
			body = `"start":"` + c.from + `","end":"` + to + `","sort":"` + c.by + `","limit":` + limit + site
			route := dashPost(dash, "/api/blackbox/"+id+"/iis-routes", `{`+body+`}`)
			tool, err := bridge().Call(context.Background(), "blackbox_get_iis_routes", json.RawMessage(`{"id":"`+id+`",`+body+`}`))
			if route.Code != http.StatusOK || err != nil {
				t.Fatalf("route %d %s, mcp %v", route.Code, route.Body, err)
			}
			want, r := routesOf(t, route.Body.Bytes())
			if r.Recorded != (c.first != "") || r.TotalRoutes != c.total || r.Partial {
				t.Fatalf("%+v", r)
			}
			if c.first != "" && r.Routes[0].Method+" "+r.Routes[0].Route != c.first {
				t.Errorf("first: %+v", r.Routes[0])
			}
			toolRaw, _ := json.Marshal(tool)
			cliRaw, _ := json.Marshal(data(t, o.run(append([]string{"blackbox", "iis-routes", "--id", id, "--start", c.from, "--end", to, "-o", "json"}, cliArgs...)...)))
			res := e.bbRun("blackbox", c.from, to, opsArgs...)
			d := bbData(t, res)
			_, own := opsRoutesOf(t, d)
			if own.From != c.from || own.To != to {
				t.Errorf("window %s to %s", own.From, own.To)
			}
			same := own
			same.From, same.To = "", "" // the app's answer carries its window outside this part
			raw, _ := json.Marshal(same)
			got, _ := routesOf(t, raw)
			for door, raw := range map[string][]byte{"MCP": toolRaw, "CLI": cliRaw} {
				if x, _ := routesOf(t, raw); x != want {
					t.Errorf("%s differs from the route:\n%s\n%s", door, x, want)
				}
			}
			if got != want {
				t.Errorf("ops differs from the route:\n%s\n%s", got, want)
			}
			if !strings.Contains(string(toolRaw), blackbox.IISRoutesNote[:60]) || !strings.HasSuffix(own.Note, blackbox.IISRoutesNote) || strings.HasPrefix(own.Note, blackbox.IISRoutesNotRecorded) == own.Recorded {
				t.Errorf("note: %s", own.Note)
			}
			if name == "split off" && (own.Sites[0].WithoutRoutes == 0 || own.Sites[0].Samples != 0) {
				t.Errorf("a window with the split off: %+v", own.Sites)
			}
			if strings.Contains(res.out, "zanzibar") || strings.Contains(res.out, "Payroll planted") {
				t.Error("the answer holds a planted name")
			}
			if len(d["rows"].([]any)) != 0 || len(d["groups"].([]any)) != 0 || d["gapCount"] != float64(0) {
				t.Errorf("rows %v, groups %v, gaps %v", len(d["rows"].([]any)), d["groups"], d["gapCount"])
			}
		})
	}
}

// TestBL800OpsAbsentAndAdded: iisRoutes comes only with the flag, changes nothing else, and is the same beside every other form.
func TestBL800OpsAbsentAndAdded(t *testing.T) {
	e := newOpsEnv(t)
	e.useRecording(routesMachine(t, plantedRoute))
	alone, _ := opsRoutesOf(t, bbData(t, e.bbRun("blackbox", routesOnFrom, routesOnTo, "--iis-routes")))
	for _, args := range [][]string{{"--group", "cpu"}, {"--group", "iisLog", "--summary"}, {"--summary"}, {"--summary", "--resolution", "minute", "--group", "cpu"}, {"--events"}, {"--summary", "--rank"}} {
		plain := bbData(t, e.bbRun("blackbox", routesOnFrom, routesOnTo, args...))
		on := bbData(t, e.bbRun("blackbox", routesOnFrom, routesOnTo, append(args, "--iis-routes")...))
		got, _ := opsRoutesOf(t, on)
		if _, has := plain["iisRoutes"]; has || got != alone {
			t.Errorf("%v: without the flag %v, with it %s", args, has, got)
		}
		delete(on, "iisRoutes")
		if !reflect.DeepEqual(plain, on) {
			t.Errorf("%v: --iis-routes changed the rest of the answer", args)
		}
	}
}

// TestBL800OpsHonest: a read that a cap stopped says so and is never passed as the whole, a cut of the rows does not cut the routes, a hole in
// the recording is a gap, and a recording with no request log is not "no requests".
func TestBL800OpsHonest(t *testing.T) {
	e := newOpsEnv(t)
	e.useRecording(routesMachine(t, plantedRoute))
	coverage := func(r result) any { return decode(t, r.out)["meta"].(map[string]any)["coverage"] }
	whole, _ := opsRoutesOf(t, bbData(t, e.bbRun("blackbox", routesOnFrom, routesOnTo, "--iis-routes")))

	cut := e.bbRun("blackbox", routesOnFrom, routesOnTo, "--iis-routes", "--max-bytes-read", "20000")
	d := bbData(t, cut)
	if _, r := opsRoutesOf(t, d); !r.Partial || r.Recorded || !strings.HasPrefix(r.Note, blackbox.IISRoutesUnknown) || d["truncated"] != true || coverage(cut) != "partial" || cut.code == 0 {
		t.Errorf("byte cap: exit %d %.600s", cut.code, cut.out)
	}
	some := e.bbRun("blackbox", routesOnFrom, routesOnTo, "--iis-routes", "--max-bytes-read", "200000")
	if _, r := opsRoutesOf(t, bbData(t, some)); !r.Partial || !r.Recorded || !strings.HasPrefix(r.Note, blackbox.IISRoutesPartial) || coverage(some) != "partial" {
		t.Errorf("byte cap, part of the counts: %+v", r)
	}
	rows := e.bbRun("blackbox", routesOnFrom, routesOnTo, "--group", "cpu", "--iis-routes", "--max-rows", "5")
	if got, _ := opsRoutesOf(t, bbData(t, rows)); got != whole || coverage(rows) != "partial" {
		t.Errorf("row cap: %v %s", coverage(rows), got)
	}
	small := e.bbRun("blackbox", routesOnFrom, routesOnTo, "--group", "cpu", "--iis-routes", "--max-bytes-out", "15000")
	d = bbData(t, small)
	if got, _ := opsRoutesOf(t, d); got != whole || len(d["rows"].([]any)) != 0 || coverage(small) != "partial" || !strings.Contains(small.out, "The routes are as they were read") {
		t.Errorf("output cap: %.600s", small.out)
	}

	// A cap that is enough for the routes is enough for them also when a large group is read too: the group gets what is left.
	both := e.bbRun("blackbox", routesOnFrom, routesOnTo, "--group", "iisLog", "--summary", "--iis-routes", "--max-bytes-read", "400000")
	if got, _ := opsRoutesOf(t, bbData(t, both)); got != whole || coverage(both) != "partial" {
		t.Errorf("byte cap with a group: %v %s", coverage(both), got)
	}
	// The counts are of the asked window, also when the figures are over whole minutes.
	d = bbData(t, e.bbRun("blackbox", "2026-12-01T11:00:40Z", "2026-12-01T11:01:20Z", "--group", "cpu", "--summary", "--resolution", "minute", "--iis-routes"))
	if _, r := opsRoutesOf(t, d); r.From != "2026-12-01T11:00:40Z" || r.To != "2026-12-01T11:01:20Z" || d["window"].(map[string]any)["from"] != "2026-12-01T11:00:00Z" {
		t.Errorf("widened window: %+v, window %v", r, d["window"])
	}

	plain := rankMachine(t) // no request log at all, and it stops at 13:00
	e.useRecording(plain)
	d = bbData(t, e.bbRun("blackbox", routesOnFrom, routesOnTo, "--iis-routes"))
	if _, r := opsRoutesOf(t, d); r.Recorded || r.Partial || len(r.Sites) != 0 || !strings.HasPrefix(r.Note, blackbox.IISRoutesNotRecorded) {
		t.Errorf("no request log: %+v", r)
	}
	files, err := filepath.Glob(filepath.Join(plain, "*20261201-11*"))
	if err != nil || len(files) == 0 {
		all, _ := os.ReadDir(plain)
		t.Fatalf("no hourly file: %v %v", err, all)
	}
	for _, f := range files {
		if err := os.Remove(f); err != nil {
			t.Fatal(err)
		}
	}
	d = bbData(t, e.bbRun("blackbox", routesOnFrom, routesOnTo, "--iis-routes"))
	if _, r := opsRoutesOf(t, d); !r.Partial || r.Recorded || !strings.HasPrefix(r.Note, blackbox.IISRoutesUnknown) || d["gapCount"] == float64(0) || len(d["warnings"].([]any)) == 0 {
		t.Errorf("a missing hour: %+v, gaps %v, warnings %v", r, d["gapCount"], d["warnings"])
	}
}

// TestBL800OpsNamedTemplates: a route the administrator named in this server's own settings is shown as written, as the app does on this PC.
func TestBL800OpsNamedTemplates(t *testing.T) {
	const named = "/api/zanzibar/{id}/lines"
	e := newOpsEnv(t)
	dir := routesMachine(t, named)
	e.useRecording(dir)
	if raw, _ := opsRoutesOf(t, bbData(t, e.bbRun("blackbox", routesOnFrom, routesOnTo, "--iis-routes"))); strings.Contains(raw, "zanzibar") {
		t.Errorf("a route nobody named: %s", raw)
	}
	cfg, _ := json.Marshal(map[string]any{"name": "box", "folder": dir, "logPaths": []string{dir}, "iisRouteTemplates": []string{named}})
	path := filepath.Join(t.TempDir(), "blackbox.json")
	if err := os.WriteFile(path, cfg, 0o600); err != nil {
		t.Fatal(err)
	}
	old := opsConfigPath
	t.Cleanup(func() { opsConfigPath = old })
	opsConfigPath = func() string { return path }
	_, r := opsRoutesOf(t, bbData(t, e.bbRun("blackbox", routesOnFrom, routesOnTo, "--iis-routes")))
	if !slices.ContainsFunc(r.Routes, func(x blackbox.IISRouteRow) bool { return x.Route == named }) {
		t.Errorf("the named route is not shown: %+v", r.Routes)
	}
}

func TestBL800OpsRefusals(t *testing.T) {
	e := newOpsEnv(t)
	opened := e.useRecording(routesMachine(t, plantedRoute))
	for name, c := range map[string]struct {
		from string
		args []string
		want string
	}{
		"sort without routes":  {routesOnFrom, []string{"--route-sort", "slow"}, "for --iis-routes only"},
		"limit without routes": {routesOnFrom, []string{"--route-limit", "20"}, "for --iis-routes only"},
		"sort":                 {routesOnFrom, []string{"--iis-routes", "--route-sort", "planted"}, "sort must be"},
		"site":                 {routesOnFrom, []string{"--iis-routes", "--route-site", "..\\planted"}, "site must be"},
		"limit":                {routesOnFrom, []string{"--iis-routes", "--route-limit", "0"}, "limit must be"},
		"two days":             {"2026-11-29T12:00:00Z", []string{"--iis-routes", "--summary"}, "at most 24 hours"},
	} {
		r := e.bbRun("blackbox", c.from, routesOnTo, c.args...)
		if r.code == 0 || !strings.Contains(r.out+r.err, c.want) || strings.Contains(r.out+r.err, "planted") {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if n := len(opened()); n != 0 {
		t.Errorf("a refused call opened %d files", n)
	}
}

// TestBL800OneRanker: the adding up is called by the app's route and by the reader of a folder only, so no door has its own.
func TestBL800OneRanker(t *testing.T) {
	var callers []string
	for _, dir := range []string{"server", "clioffline", "clicore/cmdtree", "mcp", "ops", "clisrv"} {
		files, err := filepath.Glob(filepath.Join("..", "..", filepath.FromSlash(dir), "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			b, err := os.ReadFile(f) //nolint:gosec // G304: a source file of this repository
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(f, "_test.go") && strings.Contains(string(b), "NewIISRouteRanker(") {
				callers = append(callers, dir+"/"+filepath.Base(f))
			}
		}
	}
	if !slices.Equal(callers, []string{"server/blackbox_iisroutes.go", "clioffline/blackbox_iisroutes.go"}) {
		t.Errorf("callers: %v", callers)
	}
}
