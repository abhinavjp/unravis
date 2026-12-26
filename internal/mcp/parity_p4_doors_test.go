package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
)

// GAP-19, GAP-20, GAP-21 (BL-951, BL-1057, BL-1058): the daily, hour and endpoint reads, the operation table and the stall minutes. A fake
// dashboard records what each route was asked, so what is proven is what the app's own routes would receive.

type rollupFake struct {
	srv    *httptest.Server
	mu     sync.Mutex
	hits   []string
	status int
	body   any
	pages  []audit.Page
	next   int
}

func newRollupFake(t *testing.T) *rollupFake {
	f := &rollupFake{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.hits = append(f.hits, r.Method+" "+r.URL.RequestURI())
		if f.status != 0 {
			w.WriteHeader(f.status)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "PLANTED-ERROR-TEXT /var/secret", "code": "broad_scan_refused"})
			return
		}
		if r.URL.Path == "/api/activity" {
			page := f.pages[min(f.next, len(f.pages)-1)]
			f.next++
			_ = json.NewEncoder(w).Encode(page)
			return
		}
		_ = json.NewEncoder(w).Encode(f.body)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *rollupFake) bridge(opts ...Option) *Bridge {
	return newBridge(fixed(f.srv.URL), f.srv.Client(), opts...)
}

func (f *rollupFake) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.hits...)
}

func doorCall(t *testing.T, b *Bridge, tool, args string) (map[string]any, error) {
	t.Helper()
	got, err := b.call(context.Background(), tool, json.RawMessage(args))
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(got)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out, nil
}

const doorWindow = `"sourceIds":["demo-east"],"start":"2026-11-01T00:00:00Z","end":"2026-12-01T00:00:00Z"`

func TestDailyAsksTheScreenRouteWithTheZone(t *testing.T) {
	f := newRollupFake(t)
	f.body = map[string]any{"from": "2026-11-01T00:00:00Z", "to": "2026-12-01T00:00:00Z", "zone": "Europe/London", "slowMs": 1000, "sources": []any{}, "lowTrafficBelow": 100, "flatPercent": 5,
		"days": []any{map[string]any{"date": "2026-11-01", "total": 7, "p95": map[string]any{"lowerMs": 1, "upperMs": 2, "valueMs": 1.5}}}}
	out, err := doorCall(t, f.bridge(), "audit_get_daily", `{`+doorWindow+`,"zone":"Europe/London"}`)
	if err != nil {
		t.Fatal(err)
	}
	hits := f.seen()
	if len(hits) != 1 || !strings.HasPrefix(hits[0], "GET /api/daily?") || !strings.Contains(hits[0], "tz=Europe%2FLondon") || !strings.Contains(hits[0], "source=demo-east") || !strings.Contains(hits[0], "from=2026-11-01T00%3A00%3A00Z") {
		t.Errorf("route asked: %v", hits)
	}
	if out["zone"] != "Europe/London" || len(out["days"].([]any)) != 1 || out["lowTrafficBelow"].(float64) != 100 {
		t.Errorf("answer: %v", out)
	}
}

func TestHourGridKeepsTheCellsAndCutsTheFrame(t *testing.T) {
	f := newRollupFake(t)
	cells := make([]any, 0, 2880)
	days := make([]any, 0, 120)
	for d := 0; d < 120; d++ {
		days = append(days, map[string]any{"date": "2026-01-01", "hours": 24, "partial": false})
		for h := 0; h < 24; h++ {
			p := 1000.5
			cells = append(cells, map[string]any{"date": "2026-01-01", "hour": h, "start": "2026-01-01T00:00:00Z", "end": "2026-01-01T01:00:00Z", "count": 50, "latencyCount": 49, "p95": map[string]any{"lowerMs": 900, "upperMs": 1100, "valueMs": p}, "slowCount": 3, "noise": false})
		}
	}
	f.body = map[string]any{"from": "2026-01-01T00:00:00Z", "to": "2026-05-01T00:00:00Z", "zone": "UTC", "slowMs": 1000, "sources": []any{}, "noiseBelow": 5, "days": days, "cells": cells}
	got, err := f.bridge().call(context.Background(), "audit_get_hourgrid", json.RawMessage(`{"sourceIds":["demo-east"],"start":"2026-01-01T00:00:00Z","end":"2026-05-01T00:00:00Z","slowMs":2000}`))
	if err != nil {
		t.Fatal(err)
	}
	if h := f.seen(); len(h) != 1 || !strings.Contains(h[0], "slowMs=2000") || !strings.HasPrefix(h[0], "GET /api/hourgrid?") {
		t.Errorf("route asked: %v", h)
	}
	body, err := encodeResult("audit_get_hourgrid", got)
	if err != nil {
		t.Fatalf("a 120 day grid was refused: %v", err)
	}
	var env map[string]any
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatal(err)
	}
	if env["partial"] != true || len(env["cells"].([]any)) >= 2880 {
		t.Errorf("a 120 day grid was not cut: partial=%v cells=%d", env["partial"], len(env["cells"].([]any)))
	}
	if env["cellCount"].(float64) != 2880 {
		t.Errorf("cellCount lost the full count: %v", env["cellCount"])
	}
	if cost := costOf(body); cost > FrameBudget {
		t.Errorf("answer costs %d bytes, budget %d", cost, FrameBudget)
	}
}

func TestEndpointDailyAsksTheRouteAndMarksTheOperation(t *testing.T) {
	f := newRollupFake(t)
	f.body = audit.EndpointDaily{Operation: "Payroll.Run", Zone: "UTC", Days: []audit.EndpointDailyDay{{Date: "2026-11-20", Count: 30}}, Warnings: []string{"CNRY-warn"}}
	got, err := f.bridge().call(context.Background(), "audit_get_endpoint_daily", json.RawMessage(`{"sourceIds":["demo-east","demo-west"],"operation":"Payroll.Run","start":"2026-11-20T00:00:00Z","end":"2026-11-25T00:00:00Z"}`))
	if err != nil {
		t.Fatal(err)
	}
	if h := f.seen(); len(h) != 1 || !strings.Contains(h[0], "sources=demo-east%2Cdemo-west") || !strings.Contains(h[0], "op=Payroll.Run") || !strings.HasPrefix(h[0], "GET /api/endpoint-daily?") {
		t.Errorf("route asked: %v", h)
	}
	body, err := encodeResult("audit_get_endpoint_daily", got)
	if err != nil {
		t.Fatal(err)
	}
	var env map[string]any
	_ = json.Unmarshal(body, &env)
	listed := map[string]bool{}
	for _, p := range env["untrusted"].(map[string]any)["paths"].([]any) {
		listed[p.(string)] = true
	}
	if !listed["operation"] || !listed["warnings[]"] {
		t.Errorf("operation and warnings are not marked untrusted: %v", listed)
	}
}

func TestRollupDoorsRefuseBadInputBeforeAnyRequest(t *testing.T) {
	f := newRollupFake(t)
	b := f.bridge()
	for name, c := range map[string][2]string{
		"no sources":     {"audit_get_daily", `{"sourceIds":[],"start":"2026-11-01T00:00:00Z","end":"2026-11-02T00:00:00Z"}`},
		"41 sources":     {"audit_get_daily", `{"sourceIds":["aa"` + strings.Repeat(`,"aa"`, 40) + `],"start":"2026-11-01T00:00:00Z","end":"2026-11-02T00:00:00Z"}`}, // 9 to 40: TestBL1009PlanInsteadOfARead
		"odd id":         {"audit_get_hourgrid", `{"sourceIds":["../x"],"start":"2026-11-01T00:00:00Z","end":"2026-11-02T00:00:00Z"}`},
		"121 days":       {"audit_get_daily", `{"sourceIds":["demo-east"],"start":"2026-01-01T00:00:00Z","end":"2026-05-03T00:00:00Z"}`},
		"bad zone":       {"audit_get_daily", `{` + doorWindow + `,"zone":"Local"}`},
		"unknown field":  {"audit_get_daily", `{` + doorWindow + `,"slowMs":5}`},
		"no operation":   {"audit_get_endpoint_daily", `{` + doorWindow + `}`},
		"operation form": {"audit_get_endpoint_daily", `{` + doorWindow + `,"operation":"nodot"}`},
		"end before":     {"audit_get_hourgrid", `{"sourceIds":["demo-east"],"start":"2026-11-02T00:00:00Z","end":"2026-11-01T00:00:00Z"}`},
	} {
		if _, err := doorCall(t, b, c[0], c[1]); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if h := f.seen(); len(h) != 0 {
		t.Errorf("bad input reached the dashboard: %v", h)
	}
}

func TestRollupDoorsAreRefusedToAHostGrant(t *testing.T) {
	f := newRollupFake(t)
	f.body = map[string]any{}
	scoped := f.bridge()
	scoped.scoped = true
	argsFor := map[string]string{
		"audit_get_daily":          `{` + doorWindow + `}`,
		"audit_get_hourgrid":       `{` + doorWindow + `}`,
		"audit_get_endpoint_daily": `{` + doorWindow + `,"operation":"A.B"}`,
		"audit_get_stall_minutes":  `{"sourceIds":["demo-east"],"start":"2026-11-01T00:00:00Z","end":"2026-11-01T01:00:00Z"}`,
		"audit_get_operations":     `{"resultId":"current"}`,
	}
	for _, b := range []*Bridge{f.bridge(WithMinCohort(5)), scoped} {
		for tool, args := range argsFor {
			_, err := doorCall(t, b, tool, args)
			if err == nil || !strings.Contains(err.Error(), "not available to this host") {
				t.Errorf("%s was not refused as a host grant would see it: %v", tool, err)
			}
		}
	}
	if h := f.seen(); len(h) != 0 {
		t.Errorf("a host grant reached the dashboard: %v", h)
	}
}

func TestRollupBroadScanRefusalKeepsFixedText(t *testing.T) {
	f := newRollupFake(t)
	f.status = http.StatusConflict
	for tool, args := range map[string]string{
		"audit_get_daily":          `{"sourceIds":["demo-east"],"start":"2026-11-01T00:00:00Z","end":"2026-11-03T00:00:00Z"}`,
		"audit_get_hourgrid":       `{"sourceIds":["demo-east"],"start":"2026-11-01T00:00:00Z","end":"2026-11-03T00:00:00Z"}`,
		"audit_get_endpoint_daily": `{"sourceIds":["demo-east"],"operation":"A.B","start":"2026-11-01T00:00:00Z","end":"2026-11-03T00:00:00Z"}`,
	} {
		_, err := doorCall(t, f.bridge(), tool, args)
		if err == nil {
			t.Fatalf("%s: no error", tool)
		}
		if strings.Contains(err.Error(), "PLANTED") || strings.Contains(err.Error(), "/var/secret") { // winok: a planted text compared as a string, never used as a path
			t.Errorf("%s: the dashboard's text reached the caller: %v", tool, err)
		}
		if !strings.Contains(err.Error(), "live source") {
			t.Errorf("%s: the refusal does not say why: %v", tool, err)
		}
	}
	if h := f.seen(); len(h) != 3 {
		t.Errorf("each tool should have asked its route once: %v", h)
	}
}

// ---- operations ----

func opsBridge(t *testing.T, rows []audit.Rollup, opts ...Option) *Bridge {
	t.Helper()
	b := newBridge(fixed("http://127.0.0.1:1"), http.DefaultClient, opts...)
	a := audit.Analysis{Rollups: rows}
	b.token, b.resultID, b.created, b.result = "test-token", "current", time.Now(), &a
	return b
}

func f64(v float64) *float64 { return &v }

func TestOperationsSortFilterAndMissingLast(t *testing.T) {
	rows := []audit.Rollup{
		{Controller: "A", Action: "one", Events: 10, P95DeltaMs: f64(-5), ServerErrorDelta: f64(0.2), CompletionDelta: f64(-0.1)},
		{Controller: "B", Action: "two", Events: 30, P95DeltaMs: f64(40), ServerErrorDelta: nil, CompletionDelta: f64(-0.5)},
		{Controller: "C", Action: "three", Events: 20, P95DeltaMs: f64(900), ServerErrorDelta: f64(0.9), CompletionDelta: nil},
		{Controller: "D", Action: "four", Events: 5, P95DeltaMs: nil, ServerErrorDelta: f64(0.5), CompletionDelta: f64(0.2)},
	}
	b := opsBridge(t, rows)
	names := func(args string) []string {
		out, err := doorCall(t, b, "audit_get_operations", args)
		if err != nil {
			t.Fatalf("%s: %v", args, err)
		}
		var n []string
		for _, r := range out["operations"].([]any) {
			n = append(n, r.(map[string]any)["controller"].(string))
		}
		return n
	}
	for args, want := range map[string]string{
		`{"resultId":"current"}`:                                      "BCAD",
		`{"resultId":"current","sort":"p95"}`:                         "CBAD",
		`{"resultId":"current","sort":"server"}`:                      "CDAB",
		`{"resultId":"current","sort":"completion"}`:                  "BADC",
		`{"resultId":"current","sort":"p95","state":"slower"}`:        "CB",
		`{"resultId":"current","sort":"events","limit":2}`:            "BC",
		`{"resultId":"current","sort":"events","limit":2,"offset":2}`: "AD",
	} {
		if got := strings.Join(names(args), ""); got != want {
			t.Errorf("%s: order %s, want %s", args, got, want)
		}
	}
	out, _ := doorCall(t, b, "audit_get_operations", `{"resultId":"current","limit":3}`)
	if out["nextOffset"].(float64) != 3 || out["matchedOperations"].(float64) != 4 {
		t.Errorf("paging: %v", out)
	}
	for _, bad := range []string{`{"resultId":"current","sort":"cost"}`, `{"resultId":"current","state":"compared"}`, `{"resultId":"current","limit":0}`, `{"resultId":"current","extra":1}`} {
		if _, err := doorCall(t, b, "audit_get_operations", bad); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

func TestGroupsSlowerAndUnavailableScopes(t *testing.T) {
	rows := []audit.Comparison{
		{Key: "a", State: "compared", P95Ratio: f64(1.5)},
		{Key: "b", State: "compared", P95Ratio: f64(0.8)},
		{Key: "c", State: "missing_reference"},
		{Key: "d", State: "compared", P95Ratio: f64(1)},
	}
	for state, want := range map[string]int{"slower": 1, "unavailable": 1, "compared": 3, "": 4} {
		page, err := groupPage(rows, groupArgs{Limit: 20, State: state})
		if err != nil {
			t.Fatal(err)
		}
		if page["matchedGroups"] != want {
			t.Errorf("state %q matched %v, want %d", state, page["matchedGroups"], want)
		}
	}
}

// ---- activity filters ----

func TestActivityOperationAndUserFilters(t *testing.T) {
	f := newRollupFake(t)
	f.pages = []audit.Page{{Rows: []audit.RequestRecord{}, Sources: []audit.SourceResult{{SourceID: "s1", OK: true}}}}
	args := `{"sourceIds":["s1"],"start":"2026-12-01T09:00:00Z","end":"2026-12-01T10:00:00Z","operation":"Payroll.Run","userId":7}`
	if _, err := doorCall(t, f.bridge(WithIdentifiers(true)), "audit_get_activity", args); err != nil {
		t.Fatal(err)
	}
	if _, err := doorCall(t, f.bridge(), "audit_get_activity", args); err == nil {
		t.Error("userId was accepted with identifiers hidden")
	}
	if _, err := doorCall(t, f.bridge(WithMinCohort(5), WithIdentifiers(true)), "audit_get_activity", `{"sourceIds":["s1"],"start":"2026-12-01T09:00:00Z","end":"2026-12-01T10:00:00Z","operation":"Payroll.Run"}`); err == nil {
		t.Error("operation filter was accepted by a host that hides small counts")
	}
	if _, err := doorCall(t, f.bridge(), "audit_get_activity", `{"sourceIds":["s1"],"start":"2026-12-01T09:00:00Z","end":"2026-12-01T10:00:00Z","operation":"bad op"}`); err == nil {
		t.Error("a malformed operation was accepted")
	}
}

// ---- stall minutes ----

func tp(s string) *time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		panic(err)
	}
	return &t
}

// The counter is the screen's bucketMinutes: each case below was worked by hand from web/src/lib/stallMinutes.ts.
func TestStallMinutesCounterMatchesTheScreenRules(t *testing.T) {
	w, ok := stallMinuteWindow(*tp("2026-12-01T10:05:30Z"), *tp("2026-12-01T10:07:10Z"), 2*time.Minute)
	// 10:03:30 widened down and 10:09:10 widened up to whole minutes: 10:03 to 10:10, seven minutes.
	if !ok || w.Minutes != 7 || w.Start.Format(time.RFC3339) != "2026-12-01T10:03:00Z" || w.End.Format(time.RFC3339) != "2026-12-01T10:10:00Z" {
		t.Fatalf("window %+v", w)
	}
	rows := []StallMinuteRow{
		{SourceID: "s", ID: "a", InitiatedAt: tp("2026-12-01T10:04:10Z"), CompletedAt: tp("2026-12-01T10:06:00Z")}, // ends exactly on a minute boundary
		{SourceID: "s", ID: "a", InitiatedAt: tp("2026-12-01T10:00:00Z"), CompletedAt: tp("2026-12-01T10:09:00Z")}, // same request again: counted once
		{SourceID: "s", ID: "b", InitiatedAt: tp("2026-12-01T10:08:30Z")},                                          // no finish: running to the end
		{SourceID: "s", ID: "c"}, // no start: left out
		{SourceID: "s", ID: "d", InitiatedAt: tp("2026-12-01T10:05:00Z"), CompletedAt: tp("2026-12-01T10:04:00Z")}, // finish before start: no finish
		{SourceID: "s", ID: "e", InitiatedAt: tp("2026-12-01T09:00:00Z"), CompletedAt: tp("2026-12-01T09:30:00Z")}, // wholly before the window
		{SourceID: "s", ID: "f", InitiatedAt: tp("2026-12-01T10:10:00Z"), CompletedAt: tp("2026-12-01T10:11:00Z")}, // starts at the window's end
	}
	got := bucketStallMinutes(rows, w, 60_000)
	if got.Rows != 3 || got.NoFinish != 2 || got.NoStart != 1 {
		t.Fatalf("rows=%d noFinish=%d noStart=%d", got.Rows, got.NoFinish, got.NoStart)
	}
	byAt := map[string]StallMinuteBucket{}
	for _, k := range got.Buckets {
		byAt[k.At.Format("15:04")] = k
	}
	check := func(at string, started, completed, inFlight, stalls int) {
		t.Helper()
		k := byAt[at]
		if k.Started != started || k.Completed != completed || k.InFlight != inFlight || k.StallsInFlight != stalls {
			t.Errorf("minute %s = %+v, want started %d completed %d inFlight %d stalls %d", at, k, started, completed, inFlight, stalls)
		}
	}
	check("10:03", 0, 0, 0, 0)
	check("10:04", 1, 0, 1, 0)
	check("10:05", 1, 0, 2, 2) // a (1 m 50 s old by the minute's end) and d (exactly 60 s)
	check("10:06", 0, 1, 1, 1)
	check("10:07", 0, 0, 1, 1)
	check("10:08", 1, 0, 2, 1)
	check("10:09", 0, 0, 2, 2)
	if p := peakStallMinute(got.Buckets); p == nil || p.At.Format("15:04") != "10:05" || p.StallsInFlight != 2 {
		// the earliest minute wins a tie
		t.Errorf("peak %+v", p)
	}
}

func TestStallMinuteWindowIsCutAt24Hours(t *testing.T) {
	w, ok := stallMinuteWindow(*tp("2026-12-01T00:00:00Z"), *tp("2026-12-03T00:00:00Z"), 15*time.Minute)
	if !ok || !w.Clamped || w.Minutes != 1440 {
		t.Errorf("window %+v", w)
	}
	if _, ok := stallMinuteWindow(*tp("2026-12-01T00:00:00Z"), *tp("2026-11-30T00:00:00Z"), 0); ok {
		t.Error("an episode that ends before it starts was accepted")
	}
}

func TestStallMinutesReadsPagesAndCapsThem(t *testing.T) {
	f := newRollupFake(t)
	row := func(id string) audit.RequestRecord {
		return audit.RequestRecord{SourceID: "s1", ID: id, InitiatedAt: tp("2026-12-01T10:05:00Z"), CompletedAt: tp("2026-12-01T10:07:00Z")}
	}
	for i := 0; i < 12; i++ {
		f.pages = append(f.pages, audit.Page{Rows: []audit.RequestRecord{row("r" + string(rune('a'+i)))}, NextCursor: "next", Sources: []audit.SourceResult{{SourceID: "s1", OK: false, ErrorCode: "x", Error: "PLANTED-ERROR /var/secret"}}})
	}
	out, err := doorCall(t, f.bridge(), "audit_get_stall_minutes", `{"sourceIds":["s1"],"start":"2026-12-01T10:05:00Z","end":"2026-12-01T10:07:00Z","padMinutes":1,"stallMs":60000}`)
	if err != nil {
		t.Fatal(err)
	}
	if h := f.seen(); len(h) != 10 {
		t.Errorf("%d pages read, the cap is 10", len(h))
	}
	if out["partial"] != true || out["requestsCounted"].(float64) != 10 {
		t.Errorf("a capped read is not partial: %v", out)
	}
	if strings.Contains(string(mustMarshal(t, out)), "PLANTED-ERROR") {
		t.Error("a source's error text reached the answer")
	}
	if _, err := doorCall(t, f.bridge(), "audit_get_stall_minutes", `{"sourceIds":["s1"]}`); err == nil {
		t.Error("no episode was accepted")
	}
	if _, err := doorCall(t, f.bridge(), "audit_get_stall_minutes", `{"sourceIds":["s1"],"start":"2026-12-01T10:05:00Z","end":"2026-12-01T10:07:00Z","padMinutes":500}`); err == nil {
		t.Error("padMinutes 500 was accepted")
	}
}

func TestStallMinutesAroundARecordKeepsOnlyTheTwoTimes(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	var activity audit.ActivityInput
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/api/record":
			_, _ = w.Write([]byte(`{"id":"rec1","initiatedAt":"2026-12-01T10:05:00Z","completedAt":"2026-12-01T10:07:00Z","payload":{"request":"PLANTED-PAYLOAD"}}`))
		case "/api/activity":
			_ = json.NewDecoder(r.Body).Decode(&activity)
			_ = json.NewEncoder(w).Encode(audit.Page{Rows: []audit.RequestRecord{}, Sources: []audit.SourceResult{{SourceID: "s1", OK: true}}})
		}
	}))
	t.Cleanup(srv.Close)
	b := newBridge(fixed(srv.URL), srv.Client())
	out, err := doorCall(t, b, "audit_get_stall_minutes", `{"sourceIds":["s1"],"aroundRecordId":"rec1","padMinutes":5}`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(mustMarshal(t, out)), "PLANTED") || strings.Contains(string(mustMarshal(t, out)), "rec1") {
		t.Errorf("the record leaked into the answer: %v", out)
	}
	if activity.Start.Format(time.RFC3339) != "2026-12-01T10:00:00Z" || activity.End.Format(time.RFC3339) != "2026-12-01T10:12:00Z" {
		t.Errorf("window read: %v to %v", activity.Start, activity.End)
	}
	if len(paths) != 2 || paths[0] != "/api/record" {
		t.Errorf("routes: %v", paths)
	}
	for _, bad := range []string{`{"sourceIds":["s1","s2"],"aroundRecordId":"rec1"}`, `{"sourceIds":["s1"],"aroundRecordId":"rec1","start":"2026-12-01T10:05:00Z","end":"2026-12-01T10:07:00Z"}`} {
		if _, err := doorCall(t, b, "audit_get_stall_minutes", bad); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

// ---- hostile text only at untrusted paths ----

func untrustedPaths(t *testing.T, tool string, got any) (map[string]bool, map[string]any) {
	t.Helper()
	body, err := encodeResult(tool, got)
	if err != nil {
		t.Fatal(err)
	}
	var env map[string]any
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, p := range env["untrusted"].(map[string]any)["paths"].([]any) {
		listed[p.(string)] = true
	}
	return listed, env
}

func walkCanary(t *testing.T, listed map[string]bool, env map[string]any) int {
	t.Helper()
	found := 0
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, c := range x {
				if path == "" && (k == "untrusted" || k == "tool" || k == "note") {
					continue
				}
				walk(strings.TrimPrefix(path+"."+k, "."), c)
			}
		case []any:
			for _, c := range x {
				walk(path+"[]", c)
			}
		case string:
			if strings.Contains(x, "CNRY-p4") {
				found++
				if !listed[path] {
					t.Errorf("hostile text at %s, which is not listed as untrusted", path)
				}
			}
		}
	}
	walk("", env)
	return found
}

func TestOperationsAndEndpointDailyHostileTextOnlyAtUntrustedPaths(t *testing.T) {
	b := opsBridge(t, []audit.Rollup{{Controller: "CNRY-p4-controller", Action: "CNRY-p4-action", Kind: "CNRY-p4-kind", Events: 3}})
	got, err := b.call(context.Background(), "audit_get_operations", json.RawMessage(`{"resultId":"current"}`))
	if err != nil {
		t.Fatal(err)
	}
	listed, env := untrustedPaths(t, "audit_get_operations", got)
	if n := walkCanary(t, listed, env); n != 3 {
		t.Errorf("operations: %d hostile strings seen, want 3", n)
	}

	f := newRollupFake(t)
	f.body = audit.EndpointDaily{Operation: "CNRY-p4.op", Zone: "UTC", Days: []audit.EndpointDailyDay{}, Warnings: []string{"CNRY-p4 warning"}}
	got, err = f.bridge().call(context.Background(), "audit_get_endpoint_daily", json.RawMessage(`{"sourceIds":["demo-east"],"operation":"A.B","start":"2026-11-20T00:00:00Z","end":"2026-11-25T00:00:00Z"}`))
	if err != nil {
		t.Fatal(err)
	}
	listed, env = untrustedPaths(t, "audit_get_endpoint_daily", got)
	if n := walkCanary(t, listed, env); n != 2 {
		t.Errorf("endpoint daily: %d hostile strings seen, want 2", n)
	}

	f.body = map[string]any{"from": "2026-11-01T00:00:00Z", "to": "2026-11-02T00:00:00Z", "zone": "UTC", "days": []any{}, "cells": []any{},
		"sources": []any{map[string]any{"sourceId": "demo-east", "ok": false, "error": "CNRY-p4 source error", "version": "CNRY-p4 v", "indexWarning": "CNRY-p4 index"}}}
	for _, tool := range []string{"audit_get_daily", "audit_get_hourgrid"} {
		got, err = f.bridge().call(context.Background(), tool, json.RawMessage(`{`+doorWindow+`}`))
		if err != nil {
			t.Fatal(err)
		}
		listed, env = untrustedPaths(t, tool, got)
		if n := walkCanary(t, listed, env); n != 3 {
			t.Errorf("%s: %d hostile strings seen, want 3", tool, n)
		}
	}
}
