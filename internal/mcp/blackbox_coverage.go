package mcp

import (
	"context"
	"encoding/json"
	"slices"
	"time"
)

// RC wish list R7: blackbox_get_coverage says what a Blackbox has recorded, per data type, so an AI host can tell "nothing happened"
// from "nothing was recorded". It adds no collector and no polling: the overview answers from the saved list (one cached call) and the
// detail for one Blackbox reads the recording through the same series route as blackbox_get_series (a 24 hour read and a 10 minute
// read of the tail). Both go through bbRequest, so the allow-list, the rate counter and the scope refusal are the same.

// Data types of the coverage answer.
const (
	bbTypeHost      = "host_metrics"
	bbTypeProcesses = "processes"
	bbTypeEvents    = "events"
	bbTypeSQL       = "sql"
)

// bbTypeOfGroup says which data type a series group belongs to.
func bbTypeOfGroup(group string) string {
	switch group {
	case "proc10", "procIO", "processes":
		return bbTypeProcesses
	case "events", "dumps":
		return bbTypeEvents
	case "sqlHost", "sqlDmv":
		return bbTypeSQL
	}
	return bbTypeHost
}

// BlackboxCoverageType is the coverage of one data type of one Blackbox.
type BlackboxCoverageType struct {
	Type       string     `json:"type"`
	Recorded   bool       `json:"recorded"`
	First      *time.Time `json:"first"`
	Last       *time.Time `json:"last"`
	LagSeconds *int       `json:"lagSeconds"`
	Gaps       int        `json:"gaps"`
	Stale      bool       `json:"stale"`
}

// BlackboxCoverageItem is the coverage of one Blackbox.
type BlackboxCoverageItem struct {
	RecordID      string                 `json:"recordId"`
	ID            string                 `json:"id"`
	Name          string                 `json:"name,omitempty"`
	State         BlackboxState          `json:"state"`
	Detailed      bool                   `json:"detailed"`
	Truncated     bool                   `json:"truncated"`
	WindowStart   *time.Time             `json:"windowStart"`
	WindowEnd     *time.Time             `json:"windowEnd"`
	BucketSeconds int                    `json:"bucketSeconds"`
	RetainedFrom  *time.Time             `json:"retainedFrom"`
	Newest        *time.Time             `json:"newest"`
	LagSeconds    *int                   `json:"lagSeconds"`
	Gaps          int                    `json:"gaps"`
	GapsScope     string                 `json:"gapsScope"`
	Stale         bool                   `json:"stale"`
	DataTypes     []BlackboxCoverageType `json:"dataTypes"`
}

// bbLag is the age of a record in whole seconds. A time in the future (a clock that runs ahead) counts as 0.
func bbLag(now time.Time, last *time.Time) *int {
	if last == nil {
		return nil
	}
	s := int(now.Sub(*last) / time.Second)
	if s < 0 {
		s = 0
	}
	return &s
}

// bbCoverageType fills the derived fields (lag, stale) of one data type. A type with no record is stale: nothing is not fresh.
func bbCoverageType(now time.Time, t BlackboxCoverageType) BlackboxCoverageType {
	t.First, t.Last = utcPtr(t.First), utcPtr(t.Last)
	t.LagSeconds = bbLag(now, t.Last)
	t.Stale = t.Last == nil || now.Sub(*t.Last) > bbStaleAfter
	return t
}

func (b *Bridge) blackboxCoverage(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		ID   *string `json:"id"`
		Host *string `json:"host"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	target, err := b.bbResolve(ctx, args.ID, args.Host, false)
	if err != nil {
		return nil, err
	}
	now := b.now().UTC()
	var items []BlackboxCoverageItem
	note := "Times are RFC3339 UTC. stale is true when the newest record of that data type is more than 5 minutes old, or when nothing was recorded. A coverage recordId names this one read (it holds the time of the read), so it is not the same on the next read. "
	if target.ID == "" {
		list, _, err := b.bbItems(ctx)
		if err != nil {
			return nil, err
		}
		items = make([]BlackboxCoverageItem, 0, len(list))
		for i := range list {
			items = append(items, bbCoverageOverview(now, list[i]))
		}
		note += "This is the overview of every saved Blackbox, read from the recorders' own status (detailed is false): gaps count the whole retained recording. Give id or host for the per-data-type detail (host metrics, processes, events, SQL)."
	} else {
		item, err := b.bbCoverageDetail(ctx, now, target)
		if err != nil {
			return nil, err
		}
		items = []BlackboxCoverageItem{item}
		note += "first and last are the oldest and newest record in the 24 hours read (windowStart to windowEnd); retainedFrom is the oldest record the Blackbox still keeps, and first is never before it. For host_metrics first and last are the recorder's own first and newest sample times. For processes, events and sql they are bucket-accurate: first is the start of the oldest bucket and last the end of the newest bucket (about 5 seconds wide in the last 10 minutes, otherwise bucketSeconds). The Blackbox gaps count is what the recorder itself reports as not recorded in that window, and each data type gaps counts the stretches of at least bucketSeconds seconds, from the start of the recording, in which that type has no record at all. Event id counts carry no time, so a type that only has them is recorded with no first, last or gaps. truncated is true when the read was cut short: a data type with no record may then be hidden by the cut, not unrecorded."
	}
	return map[string]any{"now": now, "staleAfterSeconds": int(bbStaleAfter / time.Second), "timeZone": "UTC", "items": items, "note": note}, nil
}

// bbCoverageOverview is the cheap answer for one saved Blackbox: the recorder's own facts, no read of the recording.
func bbCoverageOverview(now time.Time, it BlackboxItem) BlackboxCoverageItem {
	out := BlackboxCoverageItem{RecordID: bbRecID(it.ID, "coverage", now, ""), ID: it.ID, Name: cleanText(it.Name), State: bbCleanState(it.State), GapsScope: "retained", DataTypes: []BlackboxCoverageType{}}
	host := BlackboxCoverageType{Type: bbTypeHost}
	if f := it.Facts; f != nil {
		host.Recorded, host.First, host.Last, host.Gaps = f.LastSample != nil, f.FirstSample, f.LastSample, f.Gaps
		out.RetainedFrom, out.Gaps = utcPtr(f.FirstSample), f.Gaps
		if f.SQL != nil && f.SQL.Enabled {
			sql := BlackboxCoverageType{Type: bbTypeSQL, Recorded: f.SQL.LastOK != nil, Last: f.SQL.LastOK}
			out.DataTypes = append(out.DataTypes, bbCoverageType(now, sql))
		}
	}
	out.DataTypes = slices.Insert(out.DataTypes, 0, bbCoverageType(now, host))
	out.Newest = out.DataTypes[0].Last
	out.LagSeconds = out.DataTypes[0].LagSeconds
	out.Stale = out.DataTypes[0].Stale
	return out
}

// bbCoverageDetail reads the recording of one Blackbox: 24 hours for first, last and gaps, and the last 10 minutes so the newest record
// is exact to a few seconds (a 24 hour read has buckets of about 12 minutes, too coarse for a 5 minute stale rule).
func (b *Bridge) bbCoverageDetail(ctx context.Context, now time.Time, t bbTarget) (BlackboxCoverageItem, error) {
	long, err := b.bbSeriesCall(ctx, t.ID, now.Add(-bbMaxWindow), now, bbMaxPoints)
	if err != nil {
		return BlackboxCoverageItem{}, err
	}
	tail, err := b.bbSeriesCall(ctx, t.ID, now.Add(-bbTailWindow), now, bbMaxPoints)
	if err != nil {
		return BlackboxCoverageItem{}, err
	}
	out := BlackboxCoverageItem{RecordID: bbRecID(t.ID, "coverage", now, ""), ID: t.ID, Name: b.bbNameOf(t), State: bbCleanState(long.State), Detailed: true, GapsScope: "window"}
	ws, we := now.Add(-bbMaxWindow), now
	out.WindowStart, out.WindowEnd = &ws, &we
	var sqlOn bool
	if t.Item == nil {
		if items, _, ok := b.bbCachedList(); ok {
			for i := range items {
				if items[i].ID == t.ID {
					t.Item = &items[i]
				}
			}
		}
	}
	if it := t.Item; it != nil {
		out.Name = cleanText(it.Name)
		if f := it.Facts; f != nil {
			out.RetainedFrom = utcPtr(f.FirstSample)
			sqlOn = f.SQL != nil && f.SQL.Enabled
		}
	}
	longTimes, tailTimes := bbTypeTimes(long), bbTypeTimes(tail)
	kinds := []string{bbTypeHost, bbTypeProcesses, bbTypeEvents}
	if sqlOn || len(longTimes[bbTypeSQL]) > 0 || len(tailTimes[bbTypeSQL]) > 0 {
		kinds = append(kinds, bbTypeSQL)
	}
	// Per-type gaps count from the start of the recording, not from the start of the 24 hours: time before the recording existed is not a gap.
	gapStart := ws
	if out.RetainedFrom != nil && out.RetainedFrom.After(gapStart) {
		gapStart = *out.RetainedFrom
	}
	// Nothing that was recorded in the last bbTailWindow is missing from the tail read, so a bucket of the long read is never newer than its start.
	tailStart := now.Add(-bbTailWindow)
	out.DataTypes = make([]BlackboxCoverageType, 0, len(kinds))
	for _, kind := range kinds {
		ct := BlackboxCoverageType{Type: kind}
		// The recorder's own first and last sample times are exact. They belong to the host sample, the unit every other type rides on, so
		// only host_metrics has them. Every other type is as accurate as one bucket: first is the start of its oldest bucket, last the end of
		// its newest bucket (the tail read has small buckets, so the end is close to the newest record).
		if kind == bbTypeHost {
			ct.First = bbEarliest(long.First, tail.First)
			ct.Last = bbLatest(long.Last, tail.Last)
		}
		if lt := longTimes[kind]; len(lt) > 0 && ct.First == nil {
			ct.First = bbMsPtr(slices.Min(lt))
		}
		if tt := tailTimes[kind]; len(tt) > 0 && ct.First == nil {
			ct.First = bbMsPtr(slices.Min(tt))
		}
		if ct.Last == nil {
			if tt := tailTimes[kind]; len(tt) > 0 {
				ct.Last = bbBucketEnd(slices.Max(tt), tail.BucketSeconds, now)
			} else if lt := longTimes[kind]; len(lt) > 0 {
				ct.Last = bbBucketEnd(slices.Max(lt), long.BucketSeconds, tailStart)
			}
		}
		// A first time before the recording began (a bucket reaches back before the first sample) is clamped to the start of the recording.
		if rf := out.RetainedFrom; rf != nil && ct.First != nil && ct.First.Before(*rf) {
			v := rf.UTC()
			ct.First = &v
		}
		if ct.First != nil && ct.Last != nil && ct.First.After(*ct.Last) {
			v := *ct.Last
			ct.First = &v
		}
		ct.Recorded = ct.Last != nil || (kind == bbTypeEvents && len(long.EventIDs) > 0)
		// A type with no timed record (not recorded, or only event id counts, which carry no time) has no stretch to measure, so no gaps.
		if len(longTimes[kind]) > 0 {
			ct.Gaps = len(bbStretches(t.ID, "typegap", kind, longTimes[kind], gapStart, we, long.BucketSeconds))
		}
		out.DataTypes = append(out.DataTypes, bbCoverageType(now, ct))
	}
	out.Truncated = long.Truncated || tail.Truncated
	out.Gaps, out.BucketSeconds = len(long.Gaps), long.BucketSeconds
	// The Blackbox as a whole is as fresh as its freshest data type.
	for _, d := range out.DataTypes {
		if d.Last != nil && (out.Newest == nil || d.Last.After(*out.Newest)) {
			l := *d.Last
			out.Newest = &l
		}
	}
	out.LagSeconds = bbLag(now, out.Newest)
	out.Stale = out.Newest == nil || now.Sub(*out.Newest) > bbStaleAfter
	return out, nil
}

// bbMsPtr is a UTC time from milliseconds.
func bbMsPtr(ms int64) *time.Time {
	t := time.UnixMilli(ms).UTC()
	return &t
}

// bbBucketEnd is the end of the bucket that starts at ms, never later than limit. A bucket holds a record somewhere inside it, so its end
// is the closest time the bucket can name to the newest record without going back before it.
func bbBucketEnd(ms int64, bucketSeconds int, limit time.Time) *time.Time {
	end := time.UnixMilli(ms).Add(time.Duration(max(bucketSeconds, 1)) * time.Second).UTC()
	if end.After(limit) {
		end = limit.UTC()
	}
	return &end
}

// bbEarliest and bbLatest pick the earlier or later of two optional times, in UTC.
func bbEarliest(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.Before(*a)) {
		return utcPtr(b)
	}
	return utcPtr(a)
}

func bbLatest(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.After(*a)) {
		return utcPtr(b)
	}
	return utcPtr(a)
}

// bbTypeTimes collects the bucket times (milliseconds) of every point of an answer, by data type. Only times leave this function, never
// values, keys or labels.
func bbTypeTimes(in *bbSeriesIn) map[string][]int64 {
	out := map[string][]int64{}
	for _, l := range in.Lines {
		k := bbTypeOfGroup(l.Group)
		out[k] = append(out[k], pointTimes(l.Points)...)
	}
	for _, p := range in.Processes {
		out[bbTypeProcesses] = append(out[bbTypeProcesses], pointTimes(p.CPU)...)
		out[bbTypeProcesses] = append(out[bbTypeProcesses], pointTimes(p.WorkingSet)...)
		out[bbTypeProcesses] = append(out[bbTypeProcesses], pointTimes(p.PrivateBytes)...)
	}
	return out
}
