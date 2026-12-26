package server

// Backlog: BL-800.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/mcp"
)

// routeRec is a recording whose samples from the second hour on carry the split by route.
func routeRec(t *testing.T, name string) *simBB {
	t.Helper()
	rec := bbRec(name, nil)
	figures := func(n, errors uint64, ms uint32, hist ...uint64) blackbox.IISLogRouteFigures {
		f := blackbox.IISLogRouteFigures{IISLogCounts: &blackbox.IISLogCounts{Requests: n, Status2xx: n - errors, Status5xx: errors}, Hist: hist,
			IISLogTimes: &blackbox.IISLogTimes{Timed: n, P50Ms: ms, P95Ms: ms, P99Ms: ms, MaxMs: ms}}
		if ms > 1000 {
			f.Over1s, f.SlowMs = n, n*uint64(ms)
		}
		return f
	}
	edit := func(s *blackbox.Sample) {
		s.IISLog = &blackbox.IISLogGroup{Sites: []blackbox.IISLogSite{{Name: "W3SVC2", SiteName: "Payroll", IISLogCounts: &blackbox.IISLogCounts{Requests: 14}}}}
		if s.T.Before(invT0.Add(time.Hour)) {
			return
		}
		other := figures(1, 0, 3, 0, 0, 1)
		s.IISLog.Sites[0].Routes = &blackbox.IISLogRoutes{Other: &other, List: []blackbox.IISLogRoute{
			{Method: "GET", Route: "/api/employees/{id}", IISLogRouteFigures: figures(10, 1, 7, 0, 0, 0, 10)},
			{Method: "POST", Route: "/api/payroll/calculate", IISLogRouteFigures: figures(3, 0, 2000, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 3)},
		}}
	}
	for file, data := range rec.files {
		var out bytes.Buffer
		for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
			var s blackbox.Sample
			if err := json.Unmarshal(line, &s); err != nil {
				t.Fatal(err)
			}
			edit(&s)
			raw, err := json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			out.Write(append(raw, '\n'))
		}
		rec.files[file] = out.Bytes()
	}
	return rec
}

func TestBlackboxIISRoutesRouteRanksAndRefuses(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, routeRec(t, "web-s"))
	it := b.mustAdd(share, "")
	at := func(d time.Duration) string { return invT0.Add(d).Format(time.RFC3339) }
	// The route key is written whole ("POST /api/blackbox/{id}/iis-routes") so the route matrix sees this test prove it.
	path := strings.TrimPrefix(fmt.Sprintf("POST /api/blackbox/%s/iis-routes", it.ID), "POST ")
	ask := func(body string) bbIISRoutesAnswer {
		t.Helper()
		res := b.post(path, body)
		if res.Code != http.StatusOK {
			t.Fatalf("%s = %d %s", body, res.Code, res.Body)
		}
		var ans bbIISRoutesAnswer
		decodeBody(t, res, &ans)
		return ans
	}
	win := `"start":"` + at(50*time.Minute) + `","end":"` + at(80*time.Minute) + `"`
	ans := ask(`{` + win + `}`)
	if !ans.Recorded || len(ans.Routes) != 2 || ans.Routes[0].Route != "/api/payroll/calculate" || len(ans.Other) != 1 || len(ans.Sites) != 1 {
		t.Fatalf("%+v", ans)
	}
	site, slow := ans.Sites[0], ans.Routes[0]
	n := uint64(site.Samples) //nolint:gosec // a count of samples is never negative
	if site.Samples == 0 || site.WithoutRoutes == 0 || slow.Requests != 3*n || *slow.SlowMs != 6000*n || *slow.P95Ms != 2000 {
		t.Fatalf("%+v %+v", site, slow)
	}
	if sum := ans.Routes[0].Requests + ans.Routes[1].Requests + ans.Other[0].Requests; sum != site.Requests {
		t.Fatalf("%d requests in the rows, %d on the site", sum, site.Requests)
	}
	if a := ask(`{` + win + `,"sort":"errors","limit":1,"site":"W3SVC2"}`); len(a.Routes) != 1 || a.TotalRoutes != 2 || a.Routes[0].Route != "/api/employees/{id}" {
		t.Fatalf("errors: %+v", a.Routes)
	}
	if a := ask(`{"start":"` + at(0) + `","end":"` + at(30*time.Minute) + `"}`); a.Recorded || len(a.Routes) != 0 || a.Sites[0].WithoutRoutes == 0 {
		t.Fatalf("a window with the split off: %+v", a)
	}
	for name, body := range map[string]string{
		"empty": `{}`, "end before start": `{"start":"` + at(time.Hour) + `","end":"` + at(0) + `"}`, "over 24 hours": `{"start":"` + at(0) + `","end":"` + at(25*time.Hour) + `"}`,
		"sort": `{` + win + `,"sort":"p95"}`, "site": `{` + win + `,"site":"../x"}`, "limit": `{` + win + `,"limit":101}`, "negative": `{` + win + `,"limit":-1}`,
	} {
		if r := b.post(path, body); r.Code != http.StatusBadRequest {
			t.Errorf("%s = %d", name, r.Code)
		}
	}
	if r := b.post("/api/blackbox/bb-000000000000000000000000/iis-routes", `{`+win+`}`); r.Code != http.StatusNotFound {
		t.Errorf("an unknown Blackbox = %d", r.Code)
	}
}

// The MCP tool (and so the command line and Code mode) over the real route.
func TestMCPIISRoutesOverTheRealRoutes(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, routeRec(t, "web-m"))
	it := b.mustAdd(share, "")
	bridge := mcp.NewLocal(b.e.h, testToken)
	win := `"id":"` + it.ID + `","start":"` + invT0.Add(80*time.Minute).Format(time.RFC3339) + `","end":"` + invT0.Add(120*time.Minute).Format(time.RFC3339) + `"`
	got, err := bridge.Call(context.Background(), "blackbox_get_iis_routes", json.RawMessage(`{`+win+`,"sort":"requests","limit":1}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	for _, want := range []string{`"route":"/api/employees/{id}"`, `"recorded":true`, `"totalRoutes":2`, `"p95Ms":7`, `"sort":"requests"`, `"other":true`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("no %s in %s", want, raw)
		}
	}
	for _, bad := range []string{`,"sort":"p95"`, `,"limit":0`, `,"site":"Payroll"`} {
		if _, err := bridge.Call(context.Background(), "blackbox_get_iis_routes", json.RawMessage(`{`+win+bad+`}`)); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}
