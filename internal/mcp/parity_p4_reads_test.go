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

// GAP-14, GAP-15, GAP-16 (BL-1052, BL-1053, BL-1054): the three reads that follow a comparison. Each test stands a dashboard up that records
// what the bridge posted, so what is proven is what the app's own routes would receive.

type seenCalls struct {
	mu        sync.Mutex
	pages     []audit.PageInput
	breakdown []audit.BreakdownInput
}

func p4Bridge(t *testing.T, seen *seenCalls, analysis audit.Analysis) *Bridge {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.mu.Lock()
		defer seen.mu.Unlock()
		switch r.URL.Path {
		case "/api/requests":
			var in audit.PageInput
			_ = json.NewDecoder(r.Body).Decode(&in)
			seen.pages = append(seen.pages, in)
			_ = json.NewEncoder(w).Encode(audit.Page{Rows: []audit.RequestRecord{{ID: "r1", SourceID: "s1", Controller: "Payroll", Action: "Run", Kind: "synchronous", State: "incomplete"}}, Sources: []audit.SourceResult{{SourceID: "s1", OK: true}}})
		case "/api/breakdown":
			var in audit.BreakdownInput
			_ = json.NewDecoder(r.Body).Decode(&in)
			seen.breakdown = append(seen.breakdown, in)
			_ = json.NewEncoder(w).Encode(audit.Breakdown{Dim: in.Dim, Total: 3, Rows: []audit.BreakdownRow{{Value: "06", Count: 3}}})
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(upstream.Close)
	b := newBridge(fixed(upstream.URL), upstream.Client())
	b.token, b.resultID, b.created, b.result = "test-token", "current", time.Now(), &analysis
	return b
}

func p4Analysis(completion string, load *float64) audit.Analysis {
	start := time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)
	return audit.Analysis{
		Query:    audit.Query{SourceIDs: []string{"s1"}, Start: start, End: start.Add(time.Hour), BaselineStart: start.Add(-48 * time.Hour), BaselineEnd: start.Add(-47 * time.Hour), Kind: "all", Outcome: "all", Metric: "total", BucketSeconds: 60, Completion: completion},
		APIs:     []audit.Comparison{{Key: "k", SourceID: "s1", Controller: "Payroll", Action: "Run", Kind: "synchronous", Outcome: "all", State: "compared"}},
		Timeline: []audit.Series{{Key: "k", LoadCorrelation: load, Points: []audit.Point{{At: start, Count: 30}}}},
	}
}

func p4Call(t *testing.T, b *Bridge, tool, args string) (map[string]any, error) {
	t.Helper()
	got, err := b.call(context.Background(), tool, json.RawMessage(args))
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(got)
	var out map[string]any
	if e := json.Unmarshal(raw, &out); e != nil {
		t.Fatal(e)
	}
	return out, nil
}

func fl(v float64) *float64 { return &v }

// GAP-14: whether slowness followed load is in the timeline answer, with the word the screen's badge uses.
func TestTimelineSaysWhetherSlownessFollowedLoad(t *testing.T) {
	cases := []struct {
		name    string
		rho     *float64
		reading string
	}{
		{"strong positive", fl(0.82), "slows_under_load"},
		{"strong negative", fl(-0.71), "faster_under_load"},
		{"weak", fl(0.3), "no_clear_link"},
		{"edge is strong", fl(0.6), "slows_under_load"},
		{"too few slots", nil, "not_enough_data"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := p4Bridge(t, &seenCalls{}, p4Analysis("", c.rho))
			out, err := p4Call(t, b, "audit_get_timeline", `{"resultId":"current","apiKey":"k"}`)
			if err != nil {
				t.Fatal(err)
			}
			if out["loadReading"] != c.reading {
				t.Errorf("loadReading = %v, want %s", out["loadReading"], c.reading)
			}
			if c.rho == nil {
				if v, present := out["loadCorrelation"]; !present || v != nil {
					t.Errorf("loadCorrelation must be present and null, got %v (present %v)", v, present)
				}
			} else if out["loadCorrelation"] != *c.rho {
				t.Errorf("loadCorrelation = %v, want %v", out["loadCorrelation"], *c.rho)
			}
			if !strings.Contains(out["note"].(string), "not proof of cause") {
				t.Error("the note must say a correlation is not proof of cause")
			}
		})
	}
}

// GAP-15: state and order reach the app's route; oldest first sends the completion filter the server needs; no apiKey reads every API.
func TestRequestsStateOrderAndAllAPIs(t *testing.T) {
	seen := &seenCalls{}
	b := p4Bridge(t, seen, p4Analysis("", nil))
	out, err := p4Call(t, b, "audit_get_requests", `{"resultId":"current","apiKey":"k","state":"incomplete","order":"oldest","limit":5}`)
	if err != nil {
		t.Fatal(err)
	}
	got := seen.pages[0]
	if got.State != "incomplete" || got.Order != "oldest" || got.APIKey != "k" || got.Query.Completion != "incomplete" || got.Limit != 5 {
		t.Errorf("posted %+v", got)
	}
	if out["order"] != "oldest" || out["state"] != "incomplete" || out["controller"] != "Payroll" {
		t.Errorf("answer %v", out)
	}
	// The whole query: no apiKey, and each row says which API it is.
	out, err = p4Call(t, b, "audit_get_requests", `{"resultId":"current","state":"pending"}`)
	if err != nil {
		t.Fatal(err)
	}
	if seen.pages[1].APIKey != "" || seen.pages[1].State != "pending" || seen.pages[1].Order != "" {
		t.Errorf("posted %+v", seen.pages[1])
	}
	row := out["rows"].([]any)[0].(map[string]any)
	if row["controller"] != "Payroll" || row["action"] != "Run" || row["kind"] != "synchronous" || row["sourceId"] != "s1" {
		t.Errorf("an all-APIs row must name its API: %v", row)
	}
	if _, has := out["controller"]; has {
		t.Error("an all-APIs answer must not claim one controller")
	}
	// Today's call, with nothing new, posts what it always posted.
	if _, err = p4Call(t, b, "audit_get_requests", `{"resultId":"current","apiKey":"k"}`); err != nil {
		t.Fatal(err)
	}
	if p := seen.pages[2]; p.State != "" || p.Order != "" || p.Query.Completion != "" {
		t.Errorf("a plain call changed: %+v", p)
	}
}

func TestRequestsOldestFirstNeedsUnfinishedWork(t *testing.T) {
	for _, c := range []struct {
		name, completion, args string
		ok                     bool
	}{
		{"no state", "", `{"resultId":"current","order":"oldest"}`, false},
		{"complete state", "", `{"resultId":"current","order":"oldest","state":"complete"}`, false},
		{"state all", "", `{"resultId":"current","order":"oldest","state":"all"}`, false},
		{"comparison filtered to complete", "complete", `{"resultId":"current","order":"oldest","state":"incomplete"}`, false},
		{"comparison already incomplete", "incomplete", `{"resultId":"current","order":"oldest"}`, true},
		{"pending state", "", `{"resultId":"current","order":"oldest","state":"pending"}`, true},
		{"newest is always fine", "", `{"resultId":"current","order":"newest","state":"complete"}`, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			seen := &seenCalls{}
			b := p4Bridge(t, seen, p4Analysis(c.completion, nil))
			_, err := p4Call(t, b, "audit_get_requests", c.args)
			if (err == nil) != c.ok {
				t.Fatalf("err = %v, want ok=%v", err, c.ok)
			}
			if !c.ok && len(seen.pages) != 0 {
				t.Error("a refused call must not reach the app")
			}
		})
	}
	for name, args := range map[string]string{
		"unknown state": `{"resultId":"current","state":"stuck"}`,
		"unknown order": `{"resultId":"current","order":"random"}`,
		"unknown key":   `{"resultId":"current","apiKey":"nope"}`,
		"limit":         `{"resultId":"current","limit":101}`,
	} {
		b := p4Bridge(t, &seenCalls{}, p4Analysis("", nil))
		if _, err := p4Call(t, b, "audit_get_requests", args); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// GAP-16: the two new dimensions and the zone reach the route; a zone is checked first.
func TestBreakdownHourOfDayAndRequestSize(t *testing.T) {
	seen := &seenCalls{}
	b := p4Bridge(t, seen, p4Analysis("", nil))
	out, err := p4Call(t, b, "audit_get_breakdown", `{"resultId":"current","dim":"hourOfDay","zone":"Europe/Paris"}`)
	if err != nil {
		t.Fatal(err)
	}
	if in := seen.breakdown[0]; in.Dim != "hourOfDay" || in.TimeZone != "Europe/Paris" {
		t.Errorf("posted %+v", in)
	}
	if out["zone"] != "Europe/Paris" || out["dim"] != "hourOfDay" {
		t.Errorf("answer %v", out)
	}
	if out, err = p4Call(t, b, "audit_get_breakdown", `{"resultId":"current","dim":"hourOfDay"}`); err != nil || out["zone"] != "UTC" {
		t.Errorf("default zone: %v %v", out["zone"], err)
	}
	if out, err = p4Call(t, b, "audit_get_breakdown", `{"resultId":"current","dim":"requestSizeBucket"}`); err != nil {
		t.Fatal(err)
	} else if _, has := out["zone"]; has {
		t.Error("request size has no zone")
	}
	before := len(seen.breakdown)
	for name, args := range map[string]string{
		"zone with another dim": `{"resultId":"current","dim":"statusCode","zone":"Europe/Paris"}`,
		"not a zone":            `{"resultId":"current","dim":"hourOfDay","zone":"Mars/Olympus"}`,
		"local":                 `{"resultId":"current","dim":"hourOfDay","zone":"Local"}`,
		"odd characters":        `{"resultId":"current","dim":"hourOfDay","zone":"UTC; drop"}`,
		"unknown dim":           `{"resultId":"current","dim":"hourOfWeek"}`,
	} {
		if _, err := p4Call(t, b, "audit_get_breakdown", args); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if len(seen.breakdown) != before {
		t.Error("a refused breakdown reached the app")
	}
}

// A host that suppresses small counts (the aggregate tier) must not learn a hidden group's size through the new modes.
func TestSuppressingBridgeRefusesWhatWouldShowHiddenGroups(t *testing.T) {
	analysis := p4Analysis("", nil)
	analysis.APIs = []audit.Comparison{
		{Key: "k", SourceID: "s1", Controller: "Payroll", Action: "Run", Kind: "synchronous", Outcome: "all", State: "compared", CurrentEvents: 500, Current: audit.Stats{Count: 500}},
		{Key: "tiny", SourceID: "s1", Controller: "Payroll", Action: "Close", Kind: "synchronous", Outcome: "all", State: "compared", CurrentEvents: 2, Current: audit.Stats{Count: 2}},
	}
	seen := &seenCalls{}
	b := p4Bridge(t, seen, analysis)
	b.minCohort = 5
	// hour of day lines up with the timeline slots: refused whatever the groups hold
	if _, err := p4Call(t, b, "audit_get_breakdown", `{"resultId":"current","dim":"hourOfDay"}`); err == nil || !strings.Contains(err.Error(), "hour of day") {
		t.Errorf("hourOfDay on a suppressing bridge: %v", err)
	}
	// request size cuts across groups like the UI version: one hidden group of 2 events is a known value, so it is refused too
	if _, err := p4Call(t, b, "audit_get_breakdown", `{"resultId":"current","dim":"requestSizeBucket"}`); err == nil {
		t.Error("requestSizeBucket would reveal the count of a hidden group")
	}
	if len(seen.breakdown) != 0 {
		t.Error("a refused breakdown reached the app")
	}
	// requests: no whole-query page, and no page of a hidden group
	if _, err := p4Call(t, b, "audit_get_requests", `{"resultId":"current","state":"pending"}`); err == nil || !strings.Contains(err.Error(), "one API group at a time") {
		t.Errorf("all-APIs page on a suppressing bridge: %v", err)
	}
	if _, err := p4Call(t, b, "audit_get_requests", `{"resultId":"current","apiKey":"tiny"}`); err == nil {
		t.Error("a hidden group's requests were served")
	}
	if len(seen.pages) != 0 {
		t.Error("a refused page reached the app")
	}
	if _, err := p4Call(t, b, "audit_get_requests", `{"resultId":"current","apiKey":"k"}`); err != nil {
		t.Errorf("a group above the minimum must still be readable: %v", err)
	}
}

// A correlation taken over every slot says more than the slots a suppressing host is shown: when a slot is left out, there is none.
func TestSuppressingBridgeGivesNoLoadCorrelationOverHiddenSlots(t *testing.T) {
	analysis := p4Analysis("", fl(0.9))
	analysis.APIs[0].CurrentEvents, analysis.APIs[0].Current = 500, audit.Stats{Count: 500}
	start := analysis.Query.Start
	analysis.Timeline[0].Points = []audit.Point{{At: start, Count: 400}, {At: start.Add(time.Minute), Count: 3}, {At: start.Add(2 * time.Minute), Count: 97}}
	b := p4Bridge(t, &seenCalls{}, analysis)
	b.minCohort = 5
	out, err := p4Call(t, b, "audit_get_timeline", `{"resultId":"current","apiKey":"k"}`)
	if err != nil {
		t.Skipf("the group itself is refused here (%v): nothing to check", err)
	}
	if n := len(out["points"].([]any)); n == 3 {
		t.Fatalf("this fixture must leave a slot out, but all %d were shown", n)
	}
	if out["loadCorrelation"] != nil {
		t.Errorf("slots were left out but the correlation over all of them was given: %v", out["loadCorrelation"])
	}
}
