package coverage

import (
	"slices"
	"time"
)

type DetailInput struct {
	LongTimes, TailTimes                  map[string][]int64
	FirstSample, LastSample, RetainedFrom *time.Time
	WindowStart, WindowEnd, Now           time.Time
	LongBucketSeconds, TailBucketSeconds  int
	EventIDs                              bool
	Truncated                             bool
	StaleAfter                            time.Duration
	PulledThrough                         *time.Time
	SQLVerdict                            string
}
type Row struct {
	Type        string
	Recorded    bool
	First, Last *time.Time
	Gaps        int
	Verdict
	ClockAhead bool
}

func CountStretches(times []int64, start, end time.Time, bucketSeconds int) int {
	if len(times) == 0 {
		return 1
	}
	ts := slices.Clone(times)
	slices.Sort(ts)
	b := int64(max(bucketSeconds, 1)) * 1000
	n := 0
	if ts[0]-start.UnixMilli() >= b {
		n++
	}
	for i := 1; i < len(ts); i++ {
		if (ts[i]-ts[i-1])*2 >= b*3 {
			n++
		}
	}
	if (end.UnixMilli()-ts[len(ts)-1])*2 >= b*3 {
		n++
	}
	return n
}
func Detail(in DetailInput) []Row {
	rows := make([]Row, 0, len(Order))
	gapStart := in.WindowStart
	if in.RetainedFrom != nil && in.RetainedFrom.After(gapStart) {
		gapStart = *in.RetainedFrom
	}
	tailStart := in.WindowEnd.Add(-10 * time.Minute)
	for _, kind := range Order {
		r := Row{Type: kind}
		lt, tt := in.LongTimes[kind], in.TailTimes[kind]
		if kind == TypeHost {
			r.First = in.FirstSample
			r.Last = in.LastSample
		}
		if r.First == nil {
			if len(lt) > 0 {
				t := time.UnixMilli(slices.Min(lt)).UTC()
				r.First = &t
			} else if len(tt) > 0 {
				t := time.UnixMilli(slices.Min(tt)).UTC()
				r.First = &t
			}
		}
		if r.Last == nil {
			var ts []int64
			var bucket int
			limit := in.WindowEnd
			if len(tt) > 0 {
				ts = tt
				bucket = in.TailBucketSeconds
			} else {
				ts = lt
				bucket = in.LongBucketSeconds
				limit = tailStart
			}
			if len(ts) > 0 {
				t := time.UnixMilli(slices.Max(ts)).Add(time.Duration(max(bucket, 1)) * time.Second).UTC()
				if t.After(limit) {
					t = limit.UTC()
				}
				r.Last = &t
			}
		}
		if r.First != nil && in.RetainedFrom != nil && r.First.Before(*in.RetainedFrom) {
			t := in.RetainedFrom.UTC()
			r.First = &t
		}
		if r.First != nil && r.Last != nil && r.First.After(*r.Last) {
			t := r.Last.UTC()
			r.First = &t
		}
		r.Recorded = r.Last != nil || kind == TypeEvents && in.EventIDs
		if len(lt) > 0 {
			r.Gaps = CountStretches(lt, gapStart, in.WindowEnd, in.LongBucketSeconds)
		}
		rows = append(rows, r)
	}
	hb := rows[0].Last
	if hb == nil {
		hb = in.LastSample
	}
	ahead := hb != nil && ClockAhead(*hb, in.Now)
	now := in.Now
	if ahead {
		now = *hb
	}
	for i := range rows {
		rows[i].ClockAhead = ahead
		rows[i].Verdict = Judge(Input{Type: rows[i].Type, Last: rows[i].Last, Heartbeat: hb, LastSample: in.LastSample, Now: now, Truncated: in.Truncated, StaleAfter: in.StaleAfter, PulledThrough: in.PulledThrough, SQLVerdict: in.SQLVerdict})
	}
	return rows
}
