package clioffline

import (
	"context"
	"maps"
	"math"
	"slices"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/synth"
)

// synthMinute writes a synthetic whole-stack recording and, when asked, the per-minute summaries a recorder would keep of it.
func synthMinute(t *testing.T, d time.Duration, summaries bool) (*synth.Recording, blackbox.Source, blackbox.Manifest) {
	t.Helper()
	rec, err := synth.Write(t.TempDir(), synth.Options{Duration: d})
	if err != nil {
		t.Fatal(err)
	}
	if summaries {
		now := rec.End.Add(10 * time.Second)
		st, err := blackbox.OpenStore(rec.Dir, blackbox.StoreOptions{Name: synth.Name, Version: "test", Host: synth.Host, IntervalSeconds: rec.IntervalSeconds, RunID: "summaries", Now: func() time.Time { return now }})
		if err != nil {
			t.Fatal(err)
		}
		if res := st.SummarizePass(now, blackbox.SummaryOptions{NoRest: true, MaxBuild: 1000}); res.Built == 0 {
			t.Fatalf("no summary was built: %+v", res)
		}
		if err := st.Close("test"); err != nil {
			t.Fatal(err)
		}
	}
	src, m := openRecording(t, rec.Dir)
	return rec, src, m
}

func TestBL1009SummaryByMinuteEqualsEveryReading(t *testing.T) {
	for _, stored := range []bool{true, false} {
		rec, src, m := synthMinute(t, 9*time.Hour, stored)
		groups := slices.Sorted(maps.Keys(groupCopiers))
		opt := WindowOptions{From: rec.Start.Add(20 * time.Minute), To: rec.End.Truncate(time.Minute)}
		raw, wr, e := SummarizeGroups(context.Background(), src, m, opt, groups, nil)
		if e != nil || !wr.Complete() {
			t.Fatal(e, wr)
		}
		got, mr, wr, e := SummarizeGroupsByMinute(context.Background(), src, m, opt, groups, rec.End)
		if e != nil || !wr.Complete() || !mr.CoveredFrom.Equal(opt.From) {
			t.Fatal(e, wr, mr.CoveredFrom)
		}
		if want := map[bool]string{true: "mixed", false: "raw"}[stored]; mr.Source() != want {
			t.Errorf("source %s, want %s: %d hours, raw %v", mr.Source(), want, mr.SummaryHours, mr.RawHours)
		}
		figures := 0
		for i, g := range groups {
			by := map[string]Figure{}
			for _, f := range got[i].Figures {
				by[f.Name] = f
			}
			for _, w := range raw[i].Figures {
				f, ok := by[w.Name]
				delete(by, w.Name)
				if !ok {
					t.Errorf("%s: %s is missing", g, w.Name)
					continue
				}
				figures++
				if (w.Name == "netInBps" || w.Name == "netOutBps") && f.Count == w.Count+1 {
					continue // the summary knows the reading before the window, so the first reading has a rate too
				}
				if f.Count != w.Count || f.Min != w.Min || f.Max != w.Max || (!f.NoAvg && math.Abs(f.Avg-w.Avg) > 1e-9*max(1, math.Abs(w.Avg))) {
					t.Errorf("%s: %+v, want %+v", g, f, w)
				}
			}
			for name := range by {
				if name == "events.lost" || name == "events.unreadable" {
					continue // a sample leaves them out when they are 0; the summary counts the 0
				}
				t.Errorf("%s: %s is only in the summary by minute", g, name)
			}
		}
		if figures < 100 {
			t.Errorf("only %d figures were compared", figures)
		}
	}
}
