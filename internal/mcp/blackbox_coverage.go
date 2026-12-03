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
	Name          string                 `json:"name"`
	State         BlackboxState          `json:"state"`
	Detailed      bool                   `json:"detailed"`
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
	note := "Times are RFC3339 UTC. stale is true when the newest record of that data type is more than 5 minutes old, or when nothing was recorded. "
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
		note += "first and last are the oldest and newest record in the 24 hours read (windowStart to windowEnd); retainedFrom is the oldest record the Blackbox still keeps. the Blackbox gaps count is what the recorder itself reports as not recorded in that window, and each data type gaps counts the stretches of at least bucketSeconds seconds in which that type has no record at all. Newest times are exact to the recorder's interval."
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
		if items, ok := b.bbCachedList(); ok {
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
	// The recorder's own first and last sample times belong to the host sample, the unit every other type rides on.
	hostEdges := []*time.Time{long.First, long.Last, tail.First, tail.Last}
	out.DataTypes = make([]BlackboxCoverageType, 0, len(kinds))
	for _, kind := range kinds {
		times := append(slices.Clone(longTimes[kind]), tailTimes[kind]...)
		ct := BlackboxCoverageType{Type: kind}
		if len(times) > 0 {
			f, l := time.UnixMilli(slices.Min(times)).UTC(), time.UnixMilli(slices.Max(times)).UTC()
			ct.First, ct.Last = &f, &l
		}
		if kind == bbTypeHost {
			for _, e := range hostEdges {
				if e == nil {
					continue
				}
				if ct.First == nil || e.Before(*ct.First) {
					v := e.UTC()
					ct.First = &v
				}
				if ct.Last == nil || e.After(*ct.Last) {
					v := e.UTC()
					ct.Last = &v
				}
			}
		}
		ct.Recorded = ct.Last != nil || (kind == bbTypeEvents && len(long.EventIDs) > 0)
		ct.Gaps = len(bbStretches(t.ID, "typegap", kind, longTimes[kind], ws, we, long.BucketSeconds))
		if !ct.Recorded {
			ct.Gaps = 0
		}
		out.DataTypes = append(out.DataTypes, bbCoverageType(now, ct))
	}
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
