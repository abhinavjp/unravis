package coverage

import (
	"testing"
	"time"
)

func TestBL1005DetailRules(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	first := now.Add(-20*time.Hour + 7*time.Minute)
	last := now.Add(-30 * time.Second)
	base := DetailInput{Now: now, WindowStart: now.Add(-24 * time.Hour), WindowEnd: now, FirstSample: &first, LastSample: &last, LongBucketSeconds: 720, TailBucketSeconds: 5}
	t.Run("per type", func(t *testing.T) {
		in := base
		in.LongTimes = map[string][]int64{TypeHost: {now.Add(-20 * time.Hour).UnixMilli(), now.Add(-20*time.Hour + 12*time.Minute).UnixMilli(), now.Add(-2 * time.Hour).UnixMilli(), now.Add(-time.Minute).UnixMilli()}, TypeProcesses: {now.Add(-2 * time.Hour).UnixMilli()}}
		in.EventIDs = true
		rows := Detail(in)
		if len(rows) != 7 || !rows[0].First.Equal(first) || !rows[0].Last.Equal(last) || rows[0].Gaps != 3 || !rows[1].First.Equal(now.Add(-2*time.Hour)) || !rows[1].Last.Equal(now.Add(-108*time.Minute)) || rows[1].Status != Behind || !rows[2].Recorded || rows[2].Last != nil || rows[2].Gaps != 0 || rows[3].Recorded {
			t.Fatal(rows)
		}
	})
	t.Run("retained and gaps", func(t *testing.T) {
		in := base
		retained := now.Add(-16 * time.Hour)
		in.RetainedFrom = &retained
		in.LongTimes = map[string][]int64{TypeProcesses: {retained.Add(-5 * time.Minute).UnixMilli(), now.Add(-12 * time.Minute).UnixMilli()}}
		row := Detail(in)[1]
		if !row.First.Equal(retained) || row.Gaps != 1 {
			t.Fatal(row)
		}
	})
	t.Run("bucket end", func(t *testing.T) {
		for _, c := range []struct {
			age    int
			status Status
		}{{290, Recording}, {303, Recording}, {306, Behind}} {
			in := base
			hb := now
			in.LastSample = &hb
			in.TailTimes = map[string][]int64{TypeProcesses: {now.Add(-time.Duration(c.age) * time.Second).UnixMilli()}}
			row := Detail(in)[1]
			if !row.Last.Equal(now.Add(-time.Duration(c.age-5)*time.Second)) || row.Status != c.status {
				t.Fatal(c, row)
			}
		}
	})
}
func TestBL1005CountStretches(t *testing.T) {
	start := time.Unix(0, 0)
	end := start.Add(10 * time.Second)
	for _, c := range []struct {
		ts []int64
		n  int
	}{{nil, 1}, {[]int64{0, 1000, 2000, 9000}, 1}, {[]int64{2000, 4000}, 3}} {
		if n := CountStretches(c.ts, start, end, 1); n != c.n {
			t.Fatalf("got %d want %d", n, c.n)
		}
	}
}
