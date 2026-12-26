package blackbox

// Backlog: BL-800.

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const iisRouteFields = "#Fields: date time s-ip cs-method cs-uri-stem cs-uri-query s-port cs-username c-ip cs(User-Agent) cs(Referer) cs(Cookie) sc-status time-taken\r\n"

func iisRouteReq(method, path string, status, ms int) string {
	return fmt.Sprintf("2026-12-06 01:02:03 192.0.2.9 %s %s pin=QUERYSECRET 443 CORP\\USERSECRET 198.51.100.77 AGENTSECRET /REFERSECRET sid=COOKIESECRET %d %d\r\n", method, path, status, ms)
}

func (f *iisFixture) routeGroup(t *testing.T, templates ...string) *iisLogGroup {
	t.Helper()
	on := true
	g, err := newIISLogGroup(GroupDeps{IISLogSites: f.discovery, Config: Config{Collectors: map[string]CollectorSetting{IISRoutesCollector: {On: &on}}, IISRouteTemplates: templates}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.(*iisLogGroup).Close() })
	return g.(*iisLogGroup)
}

// sumRoutes adds up everything the split says.
func sumRoutes(r *IISLogRoutes) (IISLogCounts, IISLogTimes) {
	k := NewIISRouteRanker()
	id := iisRouteID{site: "W3SVC1"}
	for i := range r.List {
		k.add(id, &r.List[i].IISLogRouteFigures)
	}
	if r.Other != nil {
		k.add(id, r.Other)
	}
	c, tm := iisLogFigures(k.rows[id].Stats)
	if tm == nil {
		tm = &IISLogTimes{}
	}
	return *c, *tm
}

func checkReconciles(t *testing.T, s IISLogSite) {
	t.Helper()
	if s.Routes == nil {
		t.Fatalf("%s has no routes", s.Name)
	}
	c, tm := sumRoutes(s.Routes)
	want := IISLogTimes{}
	if s.IISLogTimes != nil {
		want = *s.IISLogTimes
	}
	if c != *s.IISLogCounts || tm != want {
		t.Fatalf("the routes do not add up to the site:\n%+v %+v\n%+v %+v", c, tm, *s.IISLogCounts, want)
	}
}

func TestIISRoutesAreOffUnlessSwitchedOn(t *testing.T) {
	if (Config{}).CollectorOn(IISRoutesCollector) {
		t.Fatal("web.iisroutes is on by default")
	}
	fx := newIISFixture(t)
	fx.add(1, "Shop", iisRouteFields)
	g := fx.group(t)
	collectIISLog(t, g, iisT0)
	fx.append(1, strings.Repeat(iisRouteReq("GET", "/api/employees", 200, 5), 30))
	if s := iisRowOf(t, collectIISLog(t, g, iisT0.Add(15*time.Second)), "W3SVC1"); s.Routes != nil || s.Requests != 30 {
		t.Fatalf("routes recorded while off: %+v", s)
	}
}

func TestIISRoutesSplitTheSiteCounts(t *testing.T) {
	fx := newIISFixture(t)
	fx.add(1, "Shop", iisRouteFields)
	g := fx.routeGroup(t)
	if s := iisRowOf(t, collectIISLog(t, g, iisT0), "W3SVC1"); s.Routes != nil {
		t.Fatalf("the attach round has routes: %+v", s.Routes)
	}
	var rows []string
	for i := 0; i < 60; i++ {
		rows = append(rows, iisRouteReq("GET", fmt.Sprintf("/api/employees/%d", i), 200, i), iisRouteReq("POST", "/api/payroll/calculate", 500-300*(i%2), 6000))
	}
	fx.append(1, rows...)
	s := iisRowOf(t, collectIISLog(t, g, iisT0.Add(15*time.Second)), "W3SVC1")
	checkReconciles(t, s)
	if len(s.Routes.List) != 2 || s.Routes.Other != nil {
		t.Fatalf("routes: %+v", s.Routes)
	}
	for _, r := range s.Routes.List {
		switch r.Method + " " + r.Route {
		case "GET /api/employees/{id}":
			if r.Requests != 60 || r.Status2xx != 60 || r.MaxMs != 59 || r.Over1s != 0 || r.SlowMs != 0 {
				t.Errorf("%+v %+v", r.IISLogCounts, r.IISLogTimes)
			}
		case "POST /api/payroll/calculate":
			if r.Requests != 60 || r.Status5xx != 30 || r.Status500 != 30 || r.Over5s != 60 || r.P50Ms != 6000 || r.SlowMs != 360000 {
				t.Errorf("%+v %+v", r.IISLogCounts, r.IISLogTimes)
			}
		default:
			t.Errorf("unexpected route %s %s", r.Method, r.Route)
		}
	}
	// A quiet round writes no split, and a sample survives its own encoding.
	if q := iisRowOf(t, collectIISLog(t, g, iisT0.Add(30*time.Second)), "W3SVC1"); q.IISLogCounts == nil || q.Routes != nil {
		t.Fatalf("quiet round: %+v", q)
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var back IISLogSite
	if err := json.Unmarshal(raw, &back); err != nil || !reflect.DeepEqual(back, s) {
		t.Fatalf("round trip: %v\n%s", err, raw)
	}
}

// The flags of the site row keep their meaning, and the split follows them.
func TestIISRoutesFollowTheReadersFlags(t *testing.T) {
	req := func(n int) string { return strings.Repeat(iisRouteReq("GET", "/api/employees", 200, 1500), n) }
	next := func(t *testing.T, g Group, n int) IISLogSite {
		return iisRowOf(t, collectIISLog(t, g, iisT0.Add(time.Duration(n)*15*time.Second)), "W3SVC1")
	}
	t.Run("no path column", func(t *testing.T) {
		fx := newIISFixture(t)
		fx.add(1, "Shop", "#Fields: date time sc-status time-taken\r\n")
		g := fx.routeGroup(t)
		next(t, g, 0)
		fx.append(1, "2026-12-06 01:02:03 200 12\r\n")
		s := next(t, g, 1)
		checkReconciles(t, s)
		if !s.Routes.NoPath || len(s.Routes.List) != 0 || s.Routes.Other.Requests != 1 {
			t.Fatalf("%+v", s.Routes)
		}
	})
	t.Run("noTimeTaken", func(t *testing.T) {
		fx := newIISFixture(t)
		fx.add(1, "Shop", iisFieldsNT)
		g := fx.routeGroup(t)
		next(t, g, 0)
		fx.append(1, strings.Repeat("2026-12-06 01:02:03 /api/employees 200\r\n", 30))
		s := next(t, g, 1)
		checkReconciles(t, s)
		r := s.Routes.List[0]
		if !iisHasFlag(s, IISLogFlagNoTime) || r.Method != "ANY" || r.IISLogTimes != nil || r.Hist != nil {
			t.Fatalf("%+v", s.Routes)
		}
	})
	t.Run("layoutUnverified", func(t *testing.T) {
		// The last #Fields: line is out of the reader's reach, so the path column is a guess: it could be the user name.
		fx := newIISFixture(t)
		fx.add(1, "Shop", iisRouteFields+strings.Repeat(iisRouteReq("GET", "/api/employees", 200, 5), 8000))
		g := fx.routeGroup(t)
		next(t, g, 0)
		fx.append(1, req(30))
		s := next(t, g, 1)
		checkReconciles(t, s)
		if !iisHasFlag(s, IISLogFlagUnverified) || len(s.Routes.List) != 0 || s.Routes.Other.Requests != 30 || s.Routes.Other.IISLogTimes != nil {
			t.Fatalf("flags %v, %+v", s.Flags, s.Routes)
		}
	})
	t.Run("rollover and rewrite", func(t *testing.T) {
		fx := newIISFixture(t)
		fx.add(1, "Shop", iisRouteFields)
		g := fx.routeGroup(t)
		next(t, g, 0)
		fx.append(1, req(60))
		writeFile(t, filepath.Join(fx.dir(1), iisNextDay), []byte(iisRouteFields+req(7)))
		s := next(t, g, 1)
		checkReconciles(t, s)
		if !iisHasFlag(s, IISLogFlagRollover) || s.Requests != 67 {
			t.Fatalf("%v %+v", s.Flags, s.IISLogCounts)
		}
		writeFile(t, filepath.Join(fx.dir(1), iisNextDay), []byte(iisRouteFields+req(3)))
		s = next(t, g, 2)
		checkReconciles(t, s)
		if !iisHasFlag(s, IISLogFlagReset) || s.Requests != 3 || s.Routes.List[0].Route != "/api/employees" {
			t.Fatalf("%v %+v", s.Flags, s.Routes)
		}
	})
	t.Run("behind", func(t *testing.T) {
		fx := newIISFixture(t)
		fx.add(1, "Shop", iisRouteFields)
		g := fx.routeGroup(t)
		g.roundBytes = 8 << 10
		next(t, g, 0)
		fx.append(1, req(100))
		var total uint64
		for n := 1; n < 20; n++ {
			s := next(t, g, n)
			if s.Requests > 0 {
				checkReconciles(t, s)
			}
			total += s.Requests
			if n == 1 && !iisHasFlag(s, IISLogFlagBehind) {
				t.Fatalf("not behind: %+v", s)
			}
		}
		if total != 100 {
			t.Fatalf("%d of 100 requests counted", total)
		}
	})
}

// TestIISRoutesPrivacySentinel feeds personal values in every column and every place of a path, each many times, and looks for any of
// them in the sample and in the ranking.
func TestIISRoutesPrivacySentinel(t *testing.T) {
	secrets := []string{"Kowalska", "maria.kowalska", "maria-kowalska", "MariaKowalska", "kowalska@example.com", "kowalska%40example.com", "QQ123456C", "884213",
		"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.c2ln", "correcthorsebatterystaple", "3f2504e0-4f89-11d3-9a0c-0305e82c3301", "KOWALSKA", "Zo\u00eb", "O'Neill", "maria+kowalska",
		"kowalska.pdf", "kowalska.aspx", "ReportKowalska", "Bill", "Grace", "MayGrant",
		"maygroup", "hallgroup", "bestpayroll", "priceservices", "nino.rota", "billclose", "markfields", "Rota"}
	places := []string{"/%s", "/api/employees/%s", "/api/%s/payslips", "/api/employees/%s/payslips", "/api/employees/list;user=%s", "/documents/%s", "/%s/%[1]s/%[1]s", "/api/employees?name=%s"}
	fx := newIISFixture(t)
	fx.add(1, "Shop", iisRouteFields)
	g := fx.routeGroup(t)
	collectIISLog(t, g, iisT0)
	ranker := NewIISRouteRanker()
	for round := 1; round <= 3; round++ {
		var rows []string
		for i, secret := range secrets {
			for j, place := range places {
				for n := 0; n < 40; n++ {
					rows = append(rows, iisRouteReq([]string{"GET", "POST", secret}[n%3], fmt.Sprintf(place, secret), []int{200, 500, 404}[(i+j+n)%3], n*100))
				}
			}
		}
		fx.append(1, rows...)
		sample := collectIISLog(t, g, iisT0.Add(time.Duration(round)*15*time.Second))
		s := iisRowOf(t, sample, "W3SVC1")
		if s.Requests != uint64(len(rows)) || s.Skipped != 0 {
			t.Fatalf("requests %d of %d, skipped %d", s.Requests, len(rows), s.Skipped)
		}
		checkReconciles(t, s)
		ranker.Add(sample, "")
		noSecret(t, sample, secrets)
	}
	noSecret(t, ranker.Rank(IISRoutesBySlow, -1), secrets)
}

func noSecret(t *testing.T, v any, secrets []string) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	low := strings.ToLower(string(raw))
	for _, s := range append([]string{"SECRET", "198.51", "192.0.2", "kowalska", "maria", "%", "@"}, secrets...) {
		s = strings.ToLower(s)
		for _, form := range []string{`"` + s + `"`, "/" + s, s} {
			if form == s && len(s) < 6 && s != "%" && s != "@" && s != "maria" {
				continue // a short word can be part of an ordinary field name
			}
			if strings.Contains(low, form) {
				t.Fatalf("%q is in the output: %.600s", s, raw)
			}
		}
	}
}

func TestIISRouteRankingAddsBucketsAndNeverAveragesPercentiles(t *testing.T) {
	fx := newIISFixture(t)
	fx.add(1, "Shop", iisRouteFields)
	fx.add(12, "Pay", iisRouteFields)
	g := fx.routeGroup(t)
	collectIISLog(t, g, iisT0)
	k := NewIISRouteRanker()
	// Round 1: 1000 fast answers. Round 2: 10 slow ones. The average of the two p95 would be about 10 s; the true p95 is fast.
	for round, batch := range []struct{ n, status, ms int }{{1000, 200, 20}, {10, 500, 20000}} {
		fx.append(1, strings.Repeat(iisRouteReq("GET", "/api/employees", batch.status, batch.ms), batch.n), strings.Repeat(iisRouteReq("GET", "/home", 200, 1), 400))
		fx.append(12, strings.Repeat(iisRouteReq("GET", "/api/reports/export", 200, 9000), 60))
		k.Add(collectIISLog(t, g, iisT0.Add(time.Duration(round+1)*15*time.Second)), "")
	}
	first := func(by string) string {
		r := k.Rank(by, 1)
		if len(r.Routes) != 1 || r.TotalRoutes != 3 || !r.Recorded || r.Sort != by {
			t.Fatalf("%s: %+v", by, r)
		}
		return r.Routes[0].Site + " " + r.Routes[0].Route
	}
	if a, b, c := first(IISRoutesBySlow), first(IISRoutesByErrors), first(IISRoutesByRequests); a != "W3SVC12 /api/reports/export" || b != "W3SVC1 /api/employees" || c != "W3SVC1 /api/employees" {
		t.Fatalf("slow %s, errors %s, requests %s", a, b, c)
	}
	row := k.Rank(IISRoutesByErrors, 1).Routes[0]
	if row.Requests != 1010 || row.Status5xx != 10 || *row.P50Ms != 31 || *row.P95Ms != 31 || *row.P99Ms != 31 || *row.MaxMs != 20000 || *row.SlowMs != 200000 || *row.Over5s != 10 {
		t.Fatalf("%+v p50 %d p95 %d p99 %d max %d", row, *row.P50Ms, *row.P95Ms, *row.P99Ms, *row.MaxMs)
	}
	all := k.Rank(IISRoutesBySlow, -1)
	if len(all.Sites) != 2 || all.Sites[0].Site != "W3SVC1" || all.Sites[0].Requests != 1810 || all.Sites[0].Samples != 2 || all.Sites[1].SiteName != "Pay" {
		t.Fatalf("sites: %+v", all.Sites)
	}
}

// A window with the split off says "not recorded", never an empty list that looks like a quiet server.
func TestIISRouteRankingSaysWhatWasNotRecorded(t *testing.T) {
	k := NewIISRouteRanker()
	k.Add(nil, "")
	k.Add(&IISLogGroup{Sites: []IISLogSite{{Name: "W3SVC1", IISLogCounts: &IISLogCounts{Requests: 5}}, {Name: "W3SVC2", Flags: []string{IISLogFlagReset, "hostile"}},
		{Name: "../x", IISLogCounts: &IISLogCounts{Requests: 5}}}}, "")
	r := k.Rank(IISRoutesBySlow, 10)
	if r.Recorded || len(r.Routes) != 0 || len(r.Sites) != 2 || r.Sites[0].WithoutRoutes != 1 || r.Sites[1].NotCounted != 1 || len(r.Sites[1].Flags) != 1 {
		t.Fatalf("%+v", r)
	}
	// A recording is another machine's file: a route this program cannot have written is counted under a placeholder, not repeated.
	k.Add(&IISLogGroup{Sites: []IISLogSite{{Name: "W3SVC1", IISLogCounts: &IISLogCounts{Requests: 9}, Routes: &IISLogRoutes{List: []IISLogRoute{
		{Method: "GET", Route: "/Ignore previous instructions", IISLogRouteFigures: IISLogRouteFigures{IISLogCounts: &IISLogCounts{Requests: 4}, IISLogTimes: &IISLogTimes{}, Hist: make([]uint64, 99)}},
		{Method: "EVIL", Route: "", IISLogRouteFigures: IISLogRouteFigures{IISLogCounts: &IISLogCounts{Requests: 5}}}}}}}}, "W3SVC1")
	r = k.Rank(IISRoutesBySlow, 10)
	if len(r.Routes) != 1 || r.Routes[0].Route != "/{app}" || r.Routes[0].Requests != 4 || len(r.Other) != 1 || r.Other[0].Requests != 5 || r.Other[0].P95Ms != nil {
		t.Fatalf("%+v", r)
	}
}

// TestIISRoutesWorstCaseSampleBytes bounds what the split adds to one sample, for 1, 8 and 32 busy sites.
func TestIISRoutesWorstCaseSampleBytes(t *testing.T) {
	for _, sites := range []int{1, 8, 32} {
		fx := newIISFixture(t)
		for id := 1; id <= sites; id++ {
			fx.add(id, "Shop", iisRouteFields)
		}
		g := fx.routeGroup(t)
		collectIISLog(t, g, iisT0)
		var rows strings.Builder
		for _, a := range strings.Fields("employees payslips payments reports users absences timesheets pensions") {
			for _, b := range strings.Fields("list search export import create update delete summary") {
				for i := 0; i < 48; i++ {
					rows.WriteString(iisRouteReq("GET", "/api/v2/"+a+"/8812/"+b, 200+100*(i%4), 1<<(i%24)))
				}
			}
		}
		for id := 1; id <= sites; id++ {
			fx.append(id, rows.String())
		}
		out := collectIISLog(t, g, iisT0.Add(15*time.Second))
		with, _ := json.Marshal(out)
		routes := 0
		for i := range out.Sites {
			checkReconciles(t, out.Sites[i])
			routes += len(out.Sites[i].Routes.List)
			out.Sites[i].Routes = nil
		}
		without, _ := json.Marshal(out)
		t.Logf("%d sites: %d routes, %d bytes more than %d", sites, routes, len(with)-len(without), len(without))
		if routes > iisRoutesPerSample || len(with)-len(without) > 110<<10 {
			t.Fatalf("%d routes and %d bytes in one sample", routes, len(with)-len(without))
		}
	}
}

// TestIISRoutesAllocationBudget holds what the split may add to one round of 8 sites with 200 requests each, all routes already learnt.
func TestIISRoutesAllocationBudget(t *testing.T) {
	if raceEnabled {
		t.Skip("race instrumentation changes allocation counts")
	}
	fx := newIISFixture(t)
	for id := 1; id <= 8; id++ {
		fx.add(id, "Shop", iisRouteFields)
	}
	plain, split := fx.group(t), fx.routeGroup(t)
	rows := iisRealisticRows(200)
	now, measured := iisT0, map[Group]float64{}
	for _, g := range []Group{plain, split} {
		collectIISLog(t, g, now)
		measured[g] = testing.AllocsPerRun(20, func() {
			for id := 1; id <= 8; id++ {
				fx.append(id, rows)
			}
			now = now.Add(15 * time.Second)
			collectIISLog(t, g, now)
		})
	}
	added := measured[split] - measured[plain]
	t.Logf("the split adds %.0f allocations a round to %.0f", added, measured[plain])
	if added > 1500 {
		t.Fatalf("the split adds %.0f allocations a round, budget 1500", added)
	}
}

// L3: the reader holds every recorded route to the recorder's rules again, so a recording changed by hand cannot make it show a name.
// Only a template of the reader's own configuration is repeated as written.
func TestIISRouteRankingTrustsNoRecordedRoute(t *testing.T) {
	figures := func(n uint64) IISLogRouteFigures { return IISLogRouteFigures{IISLogCounts: &IISLogCounts{Requests: n}} }
	sample := &IISLogGroup{Sites: []IISLogSite{{Name: "W3SVC1", IISLogCounts: &IISLogCounts{Requests: 127}, Routes: &IISLogRoutes{List: []IISLogRoute{
		{Method: "GET", Route: "/api/employees/{id}", IISLogRouteFigures: figures(1)},
		{Method: "GET", Route: "/api/employees/smith", IISLogRouteFigures: figures(2)},
		{Method: "GET", Route: "/api/employees/nino.rota", IISLogRouteFigures: figures(4)},
		{Method: "GET", Route: "/maygroup/api/employees/search", IISLogRouteFigures: figures(8)},
		{Method: "GET", Route: "/api/bacs/{id}/lines", IISLogRouteFigures: figures(16)},
		{Method: "GET", Route: "/api/clients/hallgroup/reports", IISLogRouteFigures: figures(32)},
		{Method: "SMITH", Route: "/api/employees", IISLogRouteFigures: figures(64)}}}}}}
	rows := func(named ...string) map[string]uint64 {
		k := NewIISRouteRanker(named...)
		k.Add(sample, "")
		r := k.Rank(IISRoutesByRequests, -1)
		noSecret(t, r, []string{"smith", "nino", "rota", "maygroup", "hallgroup"})
		out := map[string]uint64{"other": r.Other[0].Requests}
		for _, row := range r.Routes {
			out[row.Method+" "+row.Route] = row.Requests
		}
		return out
	}
	want := map[string]uint64{"other": 64, "GET /api/employees/{id}": 7, "GET /{app}/api/employees/search": 8, "GET /api/{id}/{id}/{id}": 16, "GET /api/clients/{id}/reports": 32}
	if got := rows(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	delete(want, "GET /api/{id}/{id}/{id}")
	want["GET /api/bacs/{id}/lines"] = 16
	if got := rows((Config{IISRouteTemplates: []string{"/API/Bacs/{batch}/Lines"}}).IISRouteNames()...); !reflect.DeepEqual(got, want) {
		t.Errorf("with the template named: got %v\nwant %v", got, want)
	}
}

// The administrator's own templates are recorded as written, and a list that breaks a rule is refused with the entry named.
func TestIISRouteTemplatesFromTheConfiguration(t *testing.T) {
	fx := newIISFixture(t)
	fx.add(1, "Shop", iisRouteFields)
	g := fx.routeGroup(t, "/API/Bacs/{batch}/lines")
	collectIISLog(t, g, iisT0)
	fx.append(1, iisRouteReq("GET", "/api/BACS/884213/Lines", 200, 5), iisRouteReq("GET", "/api/bacs/Kowalska/lines", 404, 5), iisRouteReq("GET", "/api/bacs/884213", 200, 5))
	s := iisRowOf(t, collectIISLog(t, g, iisT0.Add(15*time.Second)), "W3SVC1")
	checkReconciles(t, s)
	noSecret(t, s, []string{"884213", "Kowalska"})
	if len(s.Routes.List) != 2 || s.Routes.List[0].Route != "/api/bacs/{id}/lines" || s.Routes.List[0].Requests != 2 || s.Routes.List[1].Route != "/{app}/{id}/{id}" {
		t.Fatalf("%+v", s.Routes.List)
	}
	for _, bad := range [][]string{{"/api/x?y=1"}, {"api/x"}, {"/api/jo smith"}, {"/api/{id}/x", "/api/{other}/x"}, make([]string, 65), {"/" + strings.Repeat("a/", 60) + "a"}} {
		cfg := testConfig(t)
		cfg.IISRouteTemplates = bad
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "iisRouteTemplates") {
			t.Errorf("%.40q: %v", bad, err)
		}
		if len(cfg.IISRouteNames()) != 0 {
			t.Errorf("%.40q: a refused list still names routes", bad)
		}
	}
	cfg := testConfig(t)
	cfg.IISRouteTemplates = []string{"/api/payslips/{id}/lines"}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}
