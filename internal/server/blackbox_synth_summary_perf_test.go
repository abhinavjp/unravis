package server

import (
	"math"
	"os"
	"strconv"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/synth"
)

// The read cost of the charts' two asks on a long window (BL-1009 P-18), off by default:
//
//	SYNTH_PERF=1 go test ./internal/server -run TestSynthChartsSummaryFirstRead -count=1 -v -timeout 30m
//
// It writes a synthetic recording at the real 15-second pace and times, for the last 24 hours and the last 7 days, the full
// read the charts screen asks (m4 shape, SQL cards) and the stored-summary read it asks first, once on a recorder that kept
// no summaries and once on one that kept them. The numbers are for a person to read; it fails only when a read answers nothing.
func TestSynthChartsSummaryFirstRead(t *testing.T) {
	if os.Getenv("SYNTH_PERF") == "" {
		t.Skip("set SYNTH_PERF=1 to run the charts summary-first read-cost check")
	}
	e := newSynthEnv(t, synth.Options{Duration: 7 * 24 * time.Hour, Plain: true})
	const full = `,"shape":"m4","width":1440,"sqlChecks":true`
	asks := []struct{ name, more string }{
		{"full read (m4, width 1440, SQL cards)", full},
		{"summary, missing hours worked out (resolution auto)", `,"resolution":"auto","width":1440`},
		{"summary, stored only (the charts' first ask)", `,"resolution":"auto","width":1440,"storedOnly":true`},
	}
	// The full read as the charts make it: a range over a day is read in parts of a day, newest first, a part that did not
	// fit one read in halves (web/src/lib/blackboxRange.ts). The first part is the first thing drawn today.
	parts := func(stage, name string, d time.Duration) {
		const width = 600 // the charts ask at most 600 points
		step := time.Duration(15*int(math.Ceil(d.Seconds()/width/15))) * time.Second
		type part struct{ from, to time.Time }
		var queue []part
		for at := e.rec.End; at.After(e.rec.End.Add(-d)); {
			from := at.Add(-step * time.Duration(int(24*time.Hour/step)))
			if from.Before(e.rec.End.Add(-d)) {
				from = e.rec.End.Add(-d)
			}
			queue = append(queue, part{from, at})
			at = from
		}
		began, first, reads := time.Now(), time.Duration(0), 0
		for len(queue) > 0 {
			p := queue[0]
			points := int(p.to.Sub(p.from) / step)
			ans := e.series(t, p.from, p.to, `,"shape":"m4","sqlChecks":true,"width":1440,"points":`+strconv.Itoa(points))
			reads++
			if ans.CoveredFrom != nil && ans.CoveredFrom.After(p.from) && points > 1 {
				mid := p.from.Add(step * time.Duration(points/2))
				queue = append([]part{{mid, p.to}, {p.from, mid}}, queue[1:]...)
				continue
			}
			if first == 0 {
				first = time.Since(began)
			}
			queue = queue[1:]
		}
		t.Logf("%s, %s, full read in the charts' parts: first part drawn after %s, all after %s (%d reads)", stage, name,
			first.Round(time.Millisecond), time.Since(began).Round(time.Millisecond), reads)
	}
	timeAll := func(stage string) {
		for _, win := range []struct {
			name string
			d    time.Duration
		}{{"24 hours", 24 * time.Hour}, {"7 days", 7 * 24 * time.Hour}} {
			parts(stage, win.name, win.d)
			for _, ask := range asks {
				best := time.Duration(0)
				var ans bbSeriesAnswer
				for i := 0; i < 3; i++ {
					start := time.Now()
					ans = e.series(t, e.rec.End.Add(-win.d), e.rec.End, ask.more)
					if took := time.Since(start); best == 0 || took < best {
						best = took
					}
				}
				covered, source := "all of it", "raw"
				if ans.CoveredFrom != nil && ans.CoveredFrom.After(e.rec.End.Add(-win.d)) {
					covered = "from " + ans.CoveredFrom.Format(time.RFC3339) + " only"
				}
				if ans.Summary != nil {
					source = ans.Summary.Source
				}
				t.Logf("%s, %s, %s: %s (best of 3), %d lines, bucket %d s, source %s, covered %s", stage, win.name, ask.name,
					best.Round(time.Millisecond), len(ans.Lines), ans.BucketSeconds, source, covered)
				if len(ans.Lines) == 0 && ask.more == full {
					t.Errorf("%s, %s, %s: answered nothing", stage, win.name, ask.name)
				}
			}
		}
	}
	timeAll("no stored summaries")
	now := e.rec.End.Add(10 * time.Second)
	st, err := blackbox.OpenStore(e.rec.Dir, blackbox.StoreOptions{Name: synth.Name, Version: "test", Host: synth.Host, IntervalSeconds: e.rec.IntervalSeconds, RunID: "summaries", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	res := st.SummarizePass(now, blackbox.SummaryOptions{NoRest: true, MaxBuild: 1000})
	if err := st.Close("test"); err != nil {
		t.Fatal(err)
	}
	t.Logf("built %d summaries in %s (%+v)", res.Built, time.Since(began).Round(time.Millisecond), res)
	if res.Built == 0 {
		t.Fatal("no summary was built")
	}
	timeAll("stored summaries")
}
