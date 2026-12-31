package server

import (
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox/synth"
)

// A controlled read-cost check, off by default (it writes about seven days of recording at the real 15-second pace, and takes a while):
//
//	SYNTH_PERF=1 go test ./internal/server -run TestSynthSevenDaySeriesRead -count=1 -v -timeout 30m
//
// It times the series route for the "Last 7 days" read, as the charts screen asks it (m4 shape, a chart width) and as the command line
// and the AI tools ask it (points), and logs the time and the peak heap seen while the read ran. It fails only when a read is cut short
// without saying so; the numbers are for a person to read.
func TestSynthSevenDaySeriesRead(t *testing.T) {
	if os.Getenv("SYNTH_PERF") == "" {
		t.Skip("set SYNTH_PERF=1 to run the seven-day read-cost check")
	}
	began := time.Now()
	e := newSynthEnv(t, synth.Options{Duration: 7 * 24 * time.Hour, Plain: true})
	t.Logf("wrote %d host samples and the SQL files of 7 days in %s", e.rec.Samples, time.Since(began).Round(time.Millisecond))

	for _, ask := range []struct{ name, more string }{
		{"charts screen (m4, width 1440, SQL cards)", `,"shape":"m4","width":1440,"sqlChecks":true`},
		{"command line and AI tools (240 points)", `,"points":240`},
	} {
		runtime.GC()
		var before runtime.MemStats
		runtime.ReadMemStats(&before)
		var peak atomic.Uint64
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			tick := time.NewTicker(5 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-stop:
					return
				case <-tick.C:
					var m runtime.MemStats
					runtime.ReadMemStats(&m)
					if m.HeapInuse > peak.Load() {
						peak.Store(m.HeapInuse)
					}
				}
			}
		}()
		start := time.Now()
		ans := e.series(t, e.rec.Start, e.rec.End, ask.more)
		took := time.Since(start)
		close(stop)
		<-done
		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		covered := "all of it"
		if ans.CoveredFrom != nil && ans.CoveredFrom.After(e.rec.Start) {
			covered = "from " + ans.CoveredFrom.Format(time.RFC3339) + " only"
		}
		sqlSamples := 0
		if ans.SQL != nil {
			sqlSamples = ans.SQL.Samples
		}
		t.Logf("%s: %s, peak heap in use %d MB (before %d MB), allocated %d MB, %d host samples and %d SQL samples read, %d lines, bucket %d s, covered %s, SQL limited %v",
			ask.name, took.Round(time.Millisecond), peak.Load()>>20, before.HeapInuse>>20, (after.TotalAlloc-before.TotalAlloc)>>20,
			ans.Samples, sqlSamples, len(ans.Lines), ans.BucketSeconds, covered, ans.SQL != nil && ans.SQL.Limited)
		if ans.Samples == 0 || len(ans.Lines) == 0 {
			t.Errorf("%s: the seven-day read answered nothing", ask.name)
		}
		if ans.Samples < e.rec.Samples && (ans.CoveredFrom == nil || !ans.CoveredFrom.After(e.rec.Start)) {
			t.Errorf("%s: %d of %d samples read and the answer does not say where it starts", ask.name, ans.Samples, e.rec.Samples)
		}
	}
}
