package server

import (
	"math"
	"net/http"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-821: the series route gives the network bytes a second as a percent of the speed of all connected links, also for a window
// that holds no hourly reading of its own, and no line at all when the speed was never read.
func TestBL821SeriesGivesNetworkAsPercentOfLink(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-link", func(r *simRec) {
		r.Facts = func(at time.Time) *blackbox.FactsGroup {
			if at.Minute() != 0 || at.Second() != 0 {
				return nil
			}
			return &blackbox.FactsGroup{LinkMbps: []blackbox.LinkFact{{Name: "Ethernet0", Mbps: 100}, {Name: "Ethernet1", Mbps: 900}}}
		}
	}))
	b.world.put(share+"2", bbRec("web-nolink", nil))

	lines := func(id string, from, to time.Duration, extra string) map[string]bbSeriesLine {
		t.Helper()
		res := b.post("/api/blackbox/"+id+"/series", `{"start":"`+invT0.Add(from).Format(time.RFC3339)+`","end":"`+invT0.Add(to).Format(time.RFC3339)+`"`+extra+`}`)
		if res.Code != http.StatusOK {
			t.Fatalf("series = %d %s", res.Code, res.Body)
		}
		var ans bbSeriesAnswer
		decodeBody(t, res, &ans)
		out := map[string]bbSeriesLine{}
		for _, l := range ans.Lines {
			out[l.Key] = l
		}
		return out
	}

	it := b.mustAdd(share, "")
	for name, c := range map[string]struct {
		from, to time.Duration
		extra    string
	}{
		"reading in the window":     {-30 * time.Minute, 2 * time.Hour, ""},
		"reading before the window": {10 * time.Minute, 20 * time.Minute, ""},
		"per-minute summaries":      {-30 * time.Minute, 2 * time.Hour, `,"resolution":"5"`},
	} {
		got := lines(it.ID, c.from, c.to, c.extra)
		for bytes, pct := range map[string]string{"netInBps": "netInLinkPct", "netOutBps": "netOutLinkPct"} {
			in, out := got[bytes], got[pct]
			if len(in.Points) == 0 || len(out.Points) != len(in.Points) || out.Unit != "pct" || out.Group != "host" {
				t.Fatalf("%s: %s = %+v from %d points of %s", name, pct, out, len(in.Points), bytes)
			}
			for i, p := range out.Points {
				// 1,000 Mbit/s together is 125,000,000 bytes a second.
				if p[0] != in.Points[i][0] || math.Abs(p[1]-in.Points[i][1]/1_250_000) > 1e-9 || p[1] <= 0 {
					t.Fatalf("%s: %s point %v from %v", name, pct, p, in.Points[i])
				}
			}
		}
	}

	bare := b.mustAdd(share+"2", "")
	got := lines(bare.ID, -30*time.Minute, 2*time.Hour, "")
	if _, ok := got["netInBps"]; !ok {
		t.Fatal("no network line to begin with")
	}
	if _, ok := got["netInLinkPct"]; ok {
		t.Error("a percent was given with no known link speed")
	}
}
