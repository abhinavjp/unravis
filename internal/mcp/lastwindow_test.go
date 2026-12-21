package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/timewin"
)

func TestParseLast(t *testing.T) {
	for in, want := range map[string]time.Duration{"1m": time.Minute, "30m": 30 * time.Minute, "4h": 4 * time.Hour, "7d": 7 * 24 * time.Hour, "168h": 7 * 24 * time.Hour} {
		if got, err := ParseLast(in); err != nil || got != want {
			t.Errorf("%s: %v %v", in, got, err)
		}
	}
	for _, in := range []string{"", "0m", "8d", "169h", "4", "h", "4H", " 4h", "4h ", "-4h", "1.5h", "04h", "4s", "100000m"} {
		if _, err := ParseLast(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestAutoBucketKeepsBothPeriodsInRange(t *testing.T) {
	for _, d := range []time.Duration{time.Minute, 30 * time.Minute, 4 * time.Hour, 24 * time.Hour, 3 * 24 * time.Hour, 7 * 24 * time.Hour} {
		b := AutoBucketSeconds(d)
		if b < 10 || b > 86400 {
			t.Fatalf("%v: %d", d, b)
		}
		// Whatever second the window starts on, the epoch-aligned count stays inside the limit.
		for _, off := range []int64{0, 1, int64(b) - 1, int64(b) / 2} {
			s := time.Unix(1_700_000_000+off, 0).UTC()
			q := audit.Query{Start: s, End: s.Add(d), BaselineStart: s.Add(-d), BaselineEnd: s, BucketSeconds: b}
			if n := audit.ValidateQuery(withDefaults(q)); n != nil {
				t.Errorf("%v off %d bucket %d: %v", d, off, b, n)
			}
		}
	}
	if AutoBucketSeconds(4*time.Hour) != 300 || AutoBucketSeconds(30*time.Minute) != 60 {
		t.Errorf("4h %d, 30m %d", AutoBucketSeconds(4*time.Hour), AutoBucketSeconds(30*time.Minute))
	}
}

func withDefaults(q audit.Query) audit.Query {
	q.SourceIDs, q.Kind, q.Outcome, q.Metric = []string{"s"}, "all", "all", "total"
	return q
}

// --last 4h is the same query as writing the two periods out, and the zone moves no instant.
func TestResolveWindowLastEqualsExplicit(t *testing.T) {
	now := time.Date(2026, 12, 21, 20, 30, 15, 700, time.UTC)
	q := audit.Query{}
	w, err := ResolveWindow(&q, "4h", "Asia/Dubai", now)
	if err != nil {
		t.Fatal(err)
	}
	end := time.Date(2026, 12, 21, 20, 30, 15, 0, time.UTC)
	if !q.End.Equal(end) || !q.Start.Equal(end.Add(-4*time.Hour)) || !q.BaselineEnd.Equal(q.Start) || !q.BaselineStart.Equal(q.Start.Add(-4*time.Hour)) || q.BucketSeconds != 300 {
		t.Fatalf("%+v", q)
	}
	if w["rule"] != timewin.Rule || w["start"] != "2026-12-21T16:30:15Z" || w["startLocal"] != "2026-12-21T20:30:15+04:00" || w["endLocal"] != "2026-12-22T00:30:15+04:00" {
		t.Fatalf("%v", w)
	}
	for _, k := range []string{"start", "end", "baselineStart", "baselineEnd"} {
		loc, _ := time.Parse(time.RFC3339, w[k+"Local"].(string))
		utc, _ := time.Parse(time.RFC3339, w[k].(string))
		if !loc.Equal(utc) {
			t.Errorf("%s: local and UTC are different instants", k)
		}
	}
	// Half open: a request exactly at the end is out, exactly at the start is in.
	if !timewin.Contains(q.Start, q.End, q.Start) || timewin.Contains(q.Start, q.End, q.End) {
		t.Error("window is not [start, end)")
	}
	// An explicit window gives the same query.
	e := audit.Query{Start: q.Start, End: q.End, BaselineStart: q.BaselineStart, BaselineEnd: q.BaselineEnd, BucketSeconds: 300}
	if !reflect.DeepEqual(e, q) {
		t.Errorf("explicit %+v last %+v", e, q)
	}
	// Placeholder times a client must send are replaced.
	p := audit.Query{Start: time.Unix(0, 0).UTC(), End: time.Unix(60, 0).UTC(), BaselineStart: time.Unix(0, 0).UTC(), BaselineEnd: time.Unix(60, 0).UTC(), BucketSeconds: 60}
	if _, err := ResolveWindow(&p, "4h", "", now); err != nil || !p.End.Equal(end) {
		t.Errorf("%+v %v", p, err)
	}
}

func TestResolveWindowRefusesAndLeavesExplicitAlone(t *testing.T) {
	now := time.Date(2026, 12, 21, 20, 0, 0, 0, time.UTC)
	for _, c := range []struct{ last, zone string }{{"9d", ""}, {"x", ""}, {"4h", "Mars/Base"}, {"", "Local"}, {"", "../x"}} {
		q := audit.Query{}
		if _, err := ResolveWindow(&q, c.last, c.zone, now); err == nil {
			t.Errorf("%+v accepted", c)
		}
	}
	s := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	q := audit.Query{Start: s, End: s.Add(time.Hour), BaselineStart: s.Add(-time.Hour), BaselineEnd: s, BucketSeconds: 60}
	before := q
	if w, err := ResolveWindow(&q, "", "", now); err != nil || w != nil || !reflect.DeepEqual(q, before) {
		t.Errorf("explicit window changed: %v %v", w, err)
	}
	q.BucketSeconds = 0
	w, err := ResolveWindow(&q, "", "", now)
	if err != nil || w == nil || q.BucketSeconds != 120 {
		t.Errorf("auto bucket for 1h: %v %v %d", w, err, q.BucketSeconds)
	}
}

// The tool call with last posts the resolved window to the app and echoes it; the zone never changes the posted instants.
func TestAuditCompareLastThroughTheBridge(t *testing.T) {
	var posted audit.Query
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/analyze" {
			w.WriteHeader(404)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&posted)
		_ = json.NewEncoder(w).Encode(audit.Analysis{Query: posted})
	}))
	defer upstream.Close()
	b := newBridge(fixedToken(upstream.URL, "private-test-token"), upstream.Client())
	b.now = func() time.Time { return time.Date(2026, 12, 21, 20, 0, 0, 0, time.UTC) }
	raw := json.RawMessage(`{"last":"2h","zone":"Asia/Dubai","query":{"sourceIds":["s1"],"start":"1970-01-01T00:00:00Z","end":"1970-01-01T00:00:00Z","baselineStart":"1970-01-01T00:00:00Z","baselineEnd":"1970-01-01T00:00:00Z","kind":"all","outcome":"all","metric":"total","bucketSeconds":0}}`)
	got, err := b.call(context.Background(), "audit_compare", raw)
	if err != nil {
		t.Fatal(err)
	}
	if posted.End.Format(time.RFC3339) != "2026-12-21T20:00:00Z" || posted.Start.Format(time.RFC3339) != "2026-12-21T18:00:00Z" || posted.BaselineStart.Format(time.RFC3339) != "2026-12-21T16:00:00Z" || posted.BucketSeconds != 300 {
		t.Fatalf("posted %+v", posted)
	}
	w := got.(map[string]any)["window"].(map[string]any)
	if w["zone"] != "Asia/Dubai" || w["endLocal"] != "2026-12-22T00:00:00+04:00" || w["end"] != "2026-12-21T20:00:00Z" {
		t.Fatalf("%v", w)
	}
	if _, err = b.call(context.Background(), "audit_compare", json.RawMessage(`{"last":"2h","zone":"Mars/Base","query":{"sourceIds":["s1"]}}`)); err == nil {
		t.Fatal("bad zone accepted")
	}
}
