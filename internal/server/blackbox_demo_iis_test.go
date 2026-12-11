package server

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// demoWebASamples reads every sample of the demo recording web-a, oldest first.
func demoWebASamples(t *testing.T) []blackbox.Sample {
	t.Helper()
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	_, world, _ := demoBlackboxes(now)
	bb := world.get("http://127.0.0.1:7788")
	if bb == nil {
		t.Fatal("the demo has no web-a")
	}
	var out []blackbox.Sample
	for _, data := range bb.files {
		for _, line := range strings.Split(string(data), "\n") {
			if line == "" {
				continue
			}
			var s blackbox.Sample
			if err := json.Unmarshal([]byte(line), &s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].T.Before(out[j].T) })
	if len(out) < 900 {
		t.Fatalf("web-a has %d samples", len(out))
	}
	return out
}

func TestDemoIISRows(t *testing.T) {
	samples := demoWebASamples(t)
	sites := map[string]string{}
	flags := map[string]bool{}
	var noCounts, realZero, exact503, slow, noTimes, withGroup int
	longestOff, off := 0, 0
	for _, s := range samples {
		if s.IISLog == nil {
			off++
			longestOff = max(longestOff, off)
			continue
		}
		off = 0
		withGroup++
		if len(s.IISLog.Sites) != 3 {
			t.Fatalf("%v: %d sites, want 3", s.T, len(s.IISLog.Sites))
		}
		for _, si := range s.IISLog.Sites {
			sites[si.Name] = si.SiteName
			for _, f := range si.Flags {
				flags[f] = true
			}
			if si.IISLogCounts == nil {
				noCounts++
				continue
			}
			c := si.IISLogCounts
			if c.Requests == 0 {
				realZero++
			}
			if c.Status2xx+c.Status3xx+c.Status4xx+c.Status5xx != c.Requests {
				t.Fatalf("%v %s: status counts do not add up to the requests: %+v", s.T, si.Name, c)
			}
			if c.Status503 > 0 && c.Status503 == c.Status5xx {
				exact503++
			}
			if si.IISLogTimes == nil {
				noTimes++
				continue
			}
			tm := si.IISLogTimes
			if tm.Timed > c.Requests || tm.Over30s > tm.Over5s || tm.Over5s > tm.Over1s || tm.Over1s > tm.Timed ||
				tm.P50Ms > tm.P95Ms || tm.P95Ms > tm.P99Ms || tm.P99Ms > tm.MaxMs {
				t.Fatalf("%v %s: times are not in order: %+v / %+v", s.T, si.Name, c, tm)
			}
			if tm.Over5s > 0 && tm.Over30s > 0 {
				slow++
			}
		}
	}
	want := map[string]string{"W3SVC1": "Default Web Site", "W3SVC2": "Orders API", "W3SVC12": ""}
	if len(sites) != 3 {
		t.Fatalf("sites = %v", sites)
	}
	for k, v := range want {
		if got, ok := sites[k]; !ok || got != v {
			t.Errorf("site %s = %q (present %v), want %q", k, got, ok, v)
		}
	}
	for _, f := range []string{
		blackbox.IISLogFlagReset, blackbox.IISLogFlagRollover, blackbox.IISLogFlagNoTime,
		blackbox.IISLogFlagUnverified, blackbox.IISLogFlagBehind, blackbox.IISLogFlagUnreadable,
	} {
		if !flags[f] {
			t.Errorf("no row carries the flag %q", f)
		}
	}
	if realZero == 0 {
		t.Error("no row shows a real zero requests")
	}
	if noCounts == 0 {
		t.Error("no row is without counts")
	}
	if exact503 == 0 || slow == 0 || noTimes == 0 {
		t.Errorf("exact 503 rows %d, slow rows %d, rows with counts but no times %d", exact503, slow, noTimes)
	}
	// about 30 minutes without any iisLog group: 120 samples of 15 seconds
	if longestOff < 110 || longestOff > 130 {
		t.Errorf("longest stretch with no iisLog group = %d samples, want about 120 (30 minutes)", longestOff)
	}
	if withGroup == 0 {
		t.Fatal("no sample carries an iisLog group")
	}
}

func TestDemoHTTPPoolRows(t *testing.T) {
	samples := demoWebASamples(t)
	pools := map[string]bool{}
	var rows, zeroRows, queueing, rejected int
	var minQ, maxQ, maxAge, minAge float64 = 1e9, 0, 0, 1e9
	for _, s := range samples {
		if s.HTTP == nil {
			t.Fatalf("%v: no http group", s.T)
		}
		if s.HTTP.ApplicationQueueRequests == nil || *s.HTTP.ApplicationQueueRequests != 0 {
			t.Fatalf("%v: applicationQueueRequests = %v, want 0", s.T, s.HTTP.ApplicationQueueRequests)
		}
		for _, q := range s.HTTP.Queues {
			pools[q.Pool] = true
			rows++
			if q.CurrentQueueSize == nil {
				t.Fatalf("%v %s: no queue size", s.T, q.Pool)
			}
			if *q.CurrentQueueSize == 0 {
				zeroRows++
			}
			if q.Pool == "OrdersPool" && *q.CurrentQueueSize > 0 {
				queueing++
				minQ, maxQ = min(minQ, *q.CurrentQueueSize), max(maxQ, *q.CurrentQueueSize)
				if q.MaxQueueItemAge != nil {
					minAge, maxAge = min(minAge, *q.MaxQueueItemAge), max(maxAge, *q.MaxQueueItemAge)
				}
			} else if q.Pool != "OrdersPool" && *q.CurrentQueueSize != 0 {
				t.Fatalf("%v %s queues %v; only OrdersPool should", s.T, q.Pool, *q.CurrentQueueSize)
			}
			if q.RejectedRequests != nil && *q.RejectedRequests > 0 {
				if q.Pool != "OrdersPool" {
					t.Fatalf("%s has a rejected burst", q.Pool)
				}
				rejected++
			}
		}
	}
	for _, p := range []string{"DefaultAppPool", "OrdersPool", "api.example.com pool"} {
		if !pools[p] {
			t.Errorf("no row for pool %q", p)
		}
	}
	if len(pools) != 3 {
		t.Errorf("pools = %v", pools)
	}
	if zeroRows*100 < rows*90 {
		t.Errorf("queue size is 0 in %d of %d rows; it should be almost always", zeroRows, rows)
	}
	if queueing == 0 || minQ < 40 || maxQ != 400 || minAge < 3 || maxAge != 20 {
		t.Errorf("queueing rows %d, size %v to %v, age %v to %v; want 40 to 400 and 3 to 20", queueing, minQ, maxQ, minAge, maxAge)
	}
	if rejected == 0 {
		t.Error("no rejected burst")
	}
}
