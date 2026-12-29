package mcp

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"api-audit-explorer/internal/blackbox/coverage"
	"api-audit-explorer/internal/blackbox/state"
	"api-audit-explorer/internal/blackbox/statuscards"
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
	// GAP-30 (BL-1061): one data type for each family the recorder reads besides the host: Redis, MongoDB and the IIS request log. They used to
	// count as host_metrics, so "was Redis recorded for this window" could not be answered.
	bbTypeRedis         = "redis"
	bbTypeMongo         = "mongo"
	bbTypeIISLog        = coverage.TypeIISLog
	bbTypeQueue         = coverage.TypeQueue
	bbTypeServices      = coverage.TypeServices
	bbTypeHostConfig    = "host_config"
	bbTypePaths         = "paths"
	bbTypeExtraCounters = "extra_counters"
)

// bbTypeOfGroup says which data type a series group belongs to.
// facts, paths and extraCounters map to host_config, paths and extra_counters so they do not fall to host_metrics.
func bbTypeOfGroup(group string) string { return coverage.TypeOfGroup(group) }

// BlackboxCoverageType is the coverage of one data type of one Blackbox.
type BlackboxCoverageType struct {
	Type       string     `json:"type"`
	Recorded   bool       `json:"recorded"`
	Readable   bool       `json:"readable"`
	First      *time.Time `json:"first"`
	Last       *time.Time `json:"last"`
	LagSeconds *int       `json:"lagSeconds"`
	Gaps       int        `json:"gaps"`
	Stale      bool       `json:"stale"`
	// Status is the one word the Coverage screen shows (recording, behind, quiet, stopped, not-recorded, not-allowed or
	// cannot-tell) and StatusSay its sentence; BehindHostSeconds is set only when it is behind.
	Status            coverage.Status `json:"status"`
	StatusSay         string          `json:"statusSay"`
	BehindHostSeconds *int            `json:"behindHostSeconds,omitempty"`
	// Rows is how many readings of the type the window holds; left out when the app does not count them (the process list, or an overview).
	Rows *int `json:"rows,omitempty"`
	// Reason is said only for a data type that was not recorded in the window read: in fixed words, why it may be off (GAP-30).
	Reason string `json:"reason,omitempty"`
	// Shared state fields: on sql from coverage.SQLState, on every other type of a detail from coverage.CollectionState (BL-1177). Setting
	// is named when the state is disabled, Missing when it is insufficient_permissions.
	State        string `json:"state,omitempty"`
	StateReason  string `json:"stateReason,omitempty"`
	Say          string `json:"say,omitempty"`
	Setting      string `json:"setting,omitempty"`
	Missing      string `json:"missing,omitempty"`
	ServiceState string `json:"serviceState,omitempty"`
	Profile      string `json:"profile,omitempty"`
	// Kinds breaks the sql entry of a detail down per SQL kind (BL-1173, BL-1177): every kind, whatever the state of the SQL service. Only
	// the settings of the recorder on this PC can be seen, so on any other Blackbox an optional kind is never called disabled.
	Kinds []coverage.SQLKindState `json:"kinds,omitempty"`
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
	SQL           *BlackboxCoverageSQL   `json:"sql,omitempty"`       // the SQL rights verdict (additive, optional)
	Retention     *BlackboxRetention     `json:"retention,omitempty"` // how far back the recording is kept (additive, optional)
	// ClockAhead is true when the newest host reading is more than 5 minutes later than this PC's clock.
	ClockAhead bool `json:"clockAhead,omitempty"`
	// Windows is which minutes of the asked windows hold a record of each kind (only when from and to are given).
	Windows *BlackboxCoverageWindows `json:"windows,omitempty"`
	// Copy is set only for a saved copy pulled from a server: when it was last pulled, and the sentence that says so. Stale, status and state
	// are then judged as of that time; lagSeconds stays the true age.
	Copy *coverage.Copy `json:"copy,omitempty"`
}

// bbCopyOf is the saved-copy fact of a listed Blackbox, checked again here; nil for a live one. The recorder on this PC is never a copy.
func bbCopyOf(it *BlackboxItem, now time.Time) *coverage.Copy {
	if it == nil || it.Facts == nil || it.ThisPC {
		return nil
	}
	return coverage.NewCopy(it.Facts.PulledThrough, it.Facts.LastSample, now)
}

// bbCopyNote is added to the note only when an item is a saved copy.
const bbCopyNote = " An item with copy is a saved copy pulled from a server, not a live recorder: copy.pulledThrough is when it was last pulled, and stale, status, state and the 24 hours read are as of that time. lagSeconds is still the age now."

// bbCopyLag puts back the true age of every record of a copy, which was judged as of the pull.
func bbCopyLag(out *BlackboxCoverageItem, now time.Time) {
	for i := range out.DataTypes {
		out.DataTypes[i].LagSeconds = bbLag(now, out.DataTypes[i].Last)
	}
	out.LagSeconds = bbLag(now, out.Newest)
}

// BlackboxCoverageWindows is the answer of the coverage-window route, passed on as it is: fixed words, counts and UTC times.
type BlackboxCoverageWindows struct {
	Earliest          *time.Time             `json:"earliest,omitempty"`
	MaxWindowDays     int                    `json:"maxWindowDays"`
	Investigation     *coverage.WindowResult `json:"investigation,omitempty"`
	Comparison        *coverage.WindowResult `json:"comparison,omitempty"`
	ComparisonMissing string                 `json:"comparisonMissing,omitempty"`
	Problem           *struct {
		Code string `json:"code"`
		Say  string `json:"say"`
	} `json:"problem,omitempty"`
}

type bbCoverageWindowArgs struct {
	From        time.Time  `json:"from"`
	To          time.Time  `json:"to"`
	CompareFrom *time.Time `json:"compareFrom,omitempty"`
	CompareTo   *time.Time `json:"compareTo,omitempty"`
}

// bbParseCoverageWindow checks the four times of a coverage call. nil with no error means no window was asked for.
func bbParseCoverageWindow(from, to, compareFrom, compareTo string) (*bbCoverageWindowArgs, error) {
	if from == "" && to == "" && compareFrom == "" && compareTo == "" {
		return nil, nil
	}
	if from == "" || to == "" || (compareFrom == "") != (compareTo == "") {
		return nil, coded(CodeInvalidArguments, "give from and to together, and compareFrom and compareTo only together and with from and to")
	}
	var bad bool
	at := func(s string) time.Time {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			bad = true
		}
		return t.UTC()
	}
	out := &bbCoverageWindowArgs{From: at(from), To: at(to)}
	if compareFrom != "" {
		a, b := at(compareFrom), at(compareTo)
		out.CompareFrom, out.CompareTo = &a, &b
	}
	if bad {
		return nil, coded(CodeInvalidArguments, "from, to, compareFrom and compareTo are RFC3339 times with Z or an offset, for example 2026-12-01T00:00:00Z")
	}
	return out, nil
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

// bbCoverageType fills the derived fields (lag, stale) of one data type.
func bbCoverageType(now time.Time, hostLast *time.Time, t BlackboxCoverageType) BlackboxCoverageType {
	t.First, t.Last = utcPtr(t.First), utcPtr(t.Last)
	t.LagSeconds = bbLag(now, t.Last)
	t.Stale = BlackboxTypeStale(t.Type, t.Last, hostLast, now)
	return t
}

func (b *Bridge) blackboxCoverage(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		ID          *string `json:"id"`
		Host        *string `json:"host"`
		From        string  `json:"from"`
		To          string  `json:"to"`
		CompareFrom string  `json:"compareFrom"`
		CompareTo   string  `json:"compareTo"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	window, err := bbParseCoverageWindow(args.From, args.To, args.CompareFrom, args.CompareTo)
	if err != nil {
		return nil, err
	}
	target, err := b.bbResolve(ctx, args.ID, args.Host, false)
	if err != nil {
		return nil, err
	}
	if window != nil && target.ID == "" {
		return nil, coded(CodeInvalidArguments, "a window needs one Blackbox: give id or host with from and to")
	}
	now := b.now().UTC()
	var items []BlackboxCoverageItem
	note := "Times are RFC3339 UTC. host_metrics and processes are stale when their newest record is more than 5 minutes old, or when nothing was recorded; events, sql, redis, mongo and iis_log are sparse, so they are stale only when the host heartbeat (host_metrics) is stale; SQL health itself is the sql verdict; the sql row also carries the shared state, stateReason, say, serviceState, profile and readable fields. redis, mongo and iis_log (the IIS request log) are Redis, MongoDB and IIS log readings: they used to count as host_metrics. A data type with no record in the window has a reason in fixed words. A coverage recordId names this one read (it holds the time of the read), so it is not the same on the next read. "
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
		if window != nil {
			var w BlackboxCoverageWindows
			// The second read of one tool call: it takes the in-flight slot, not another call of the minute.
			if err := b.bbRequestCounted(ctx, false, opCoverageWindow, target.ID, window, &w); err != nil {
				return nil, err
			}
			if w.Problem != nil {
				return nil, coded(CodeInvalidArguments, w.Problem.Say)
			}
			item.Windows = &w
		}
		items = []BlackboxCoverageItem{item}
		note += "first and last are the oldest and newest record in the 24 hours read (windowStart to windowEnd); retainedFrom is the oldest record the Blackbox still keeps, and first is never before it. For host_metrics first and last are the recorder's own first and newest sample times. For processes, events and sql they are bucket-accurate: first is the start of the oldest bucket and last the end of the newest bucket (about 5 seconds wide in the last 10 minutes, otherwise bucketSeconds). The Blackbox gaps count is what the recorder itself reports as not recorded in that window, and each data type gaps counts the stretches of at least bucketSeconds seconds, from the start of the recording, in which that type has no record at all. Event id counts carry no time, so a type that only has them is recorded with no first, last or gaps. truncated is true when the read was cut short: a data type with no record may then be hidden by the cut, not unrecorded."
	}
	note += " " + bbCoverageExtraNote
	if slices.ContainsFunc(items, func(it BlackboxCoverageItem) bool { return it.Copy != nil }) {
		note += bbCopyNote
	}
	return map[string]any{"now": now, "staleAfterSeconds": int(bbStaleAfter / time.Second), "timeZone": "UTC", "items": items, "note": note}, nil
}

// bbCoverageOverview is the cheap answer for one saved Blackbox: the recorder's own facts, no read of the recording.
func bbCoverageOverview(now time.Time, it BlackboxItem) BlackboxCoverageItem {
	out := BlackboxCoverageItem{RecordID: bbRecID(it.ID, "coverage", now, ""), ID: it.ID, Name: cleanText(it.Name), State: bbCleanState(it.State), GapsScope: "retained", DataTypes: []BlackboxCoverageType{}, Copy: bbCopyOf(&it, now)}
	asked := now
	now = out.Copy.AsOf(now)
	host := BlackboxCoverageType{Type: bbTypeHost}
	if f := it.Facts; f != nil {
		host.Recorded, host.First, host.Last, host.Gaps = f.LastSample != nil, f.FirstSample, f.LastSample, f.Gaps
		out.RetainedFrom, out.Gaps = utcPtr(f.FirstSample), f.Gaps
	}
	host = bbCoverageType(now, host.Last, host)
	hb := host.Last
	out.ClockAhead = hb != nil && coverage.ClockAhead(*hb, now)
	bbApplyStatus(now, &host, hb, "", false)
	out.DataTypes = append(out.DataTypes, host)
	out.SQL, out.Retention = bbCoverageSQL(&it), bbCoverageRetention(now, it.Facts)
	// The sql row is always listed, so a stopped, off or absent SQL service says so instead of being left out of the answer.
	sql := BlackboxCoverageType{Type: bbTypeSQL}
	if f := it.Facts; f != nil && f.SQL != nil {
		sql.Recorded, sql.Last = f.SQL.LastOK != nil, f.SQL.LastOK
	}
	sql = bbCoverageType(now, host.Last, sql)
	sql = bbApplySQLState(now, sql, &it, out.SQL, false, false, 0, host.Stale, false, "mcp", false)
	bbApplyStatus(now, &sql, hb, out.SQL.Verdict, false)
	out.DataTypes = append(out.DataTypes, sql)
	out.Newest = out.DataTypes[0].Last
	out.LagSeconds = out.DataTypes[0].LagSeconds
	out.Stale = out.DataTypes[0].Stale
	if out.Copy != nil {
		bbCopyLag(&out, asked)
	}
	return out
}

// bbCoverageDetail reads the recording of one Blackbox: 24 hours for first, last and gaps, and the last 10 minutes so the newest record
// is exact to a few seconds (a 24 hour read has buckets of about 12 minutes, too coarse for a 5 minute stale rule).
func (b *Bridge) bbCoverageDetail(ctx context.Context, now time.Time, t bbTarget) (BlackboxCoverageItem, error) {
	// A saved copy is read and judged as of its last pull. Asked by id, that is known only once the saved entry is read, after the first
	// (small) read is counted; the tail is then read again at the right time.
	asked, saved := now, bbCopyOf(t.Item, now)
	now = saved.AsOf(asked)
	tail, err := b.bbSeriesCall(ctx, t.ID, now.Add(-bbTailWindow), now, bbMaxPoints)
	if err != nil {
		return BlackboxCoverageItem{}, err
	}
	if t.Item == nil {
		// The saved entry holds the host name, the SQL state and how far back the recording goes. It completes a call already counted,
		// so it is not a second call of the minute. A list that cannot be read leaves those parts out; the recording is still answered.
		if items, _, _, err := b.bbStatusList(ctx, false); err == nil {
			for i := range items {
				if items[i].ID == t.ID {
					t.Item = &items[i]
				}
			}
		}
		if saved = bbCopyOf(t.Item, now); saved != nil {
			now = saved.AsOf(asked)
			if tail, err = b.bbSeriesCall(ctx, t.ID, now.Add(-bbTailWindow), now, bbMaxPoints); err != nil {
				return BlackboxCoverageItem{}, err
			}
		}
	}
	long, err := b.bbSeriesCall(ctx, t.ID, now.Add(-bbMaxWindow), now, bbMaxPoints)
	if err != nil {
		return BlackboxCoverageItem{}, err
	}
	out := BlackboxCoverageItem{RecordID: bbRecID(t.ID, "coverage", asked, ""), ID: t.ID, Name: b.bbNameOf(t), State: bbCleanState(long.State), Detailed: true, GapsScope: "window", Copy: saved}
	ws, we := now.Add(-bbMaxWindow), now
	out.WindowStart, out.WindowEnd = &ws, &we
	if it := t.Item; it != nil {
		out.Name = cleanText(it.Name)
		if f := it.Facts; f != nil {
			out.RetainedFrom = utcPtr(f.FirstSample)
		}
		out.Retention = bbCoverageRetention(now, it.Facts)
	}
	out.SQL = bbCoverageSQL(t.Item)
	longTimes, tailTimes := bbTypeTimes(long), bbTypeTimes(tail)
	sqlRows, sqlHasSvc, sqlHasHostOnly := bbSQLSeriesInfo(long, tail)
	// Every type is always listed, recorded or not, so its state is always in the answer.
	kinds := coverage.DetailTypes()
	// Per-type gaps count from the start of the recording, not from the start of the 24 hours: time before the recording existed is not a gap.
	gapStart := ws
	if out.RetainedFrom != nil && out.RetainedFrom.After(gapStart) {
		gapStart = *out.RetainedFrom
	}
	// Nothing that was recorded in the last bbTailWindow is missing from the tail read, so a bucket of the long read is never newer than its start.
	tailStart := now.Add(-bbTailWindow)
	out.DataTypes = make([]BlackboxCoverageType, 0, len(kinds))
	truncated := long.Truncated || tail.Truncated
	out.Truncated = truncated
	var hostLast *time.Time
	facts, factsRead := b.bbCoverageFacts(ctx, t.ID, ws, now)
	for _, kind := range kinds {
		if ct, ok := facts[kind]; ok { // read once an hour and by their own route: the series answer does not carry them
			out.DataTypes = append(out.DataTypes, bbCoverageType(now, hostLast, ct))
			continue
		}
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
		if kind == bbTypeHost {
			hostLast = ct.Last
		}
		ct = bbCoverageType(now, hostLast, ct)
		if kind == bbTypeSQL {
			hostStale := BlackboxTypeStale(bbTypeHost, hostLast, hostLast, now)
			ct = bbApplySQLState(now, ct, t.Item, out.SQL, sqlHasSvc, sqlHasHostOnly && !sqlHasSvc, sqlRows, hostStale, truncated, "", bbSQLLocked(long, tail))
		} else {
			ct.Readable = ct.Recorded
		}
		if kind == bbTypeSQL {
			ct.Kinds = bbSQLKinds(&ct, t.Item, long, truncated, bbSQLLocked(long, tail))
			if long.SQL != nil {
				ct.Rows = &long.SQL.Samples
			}
		} else {
			ct.Rows = bbTypeRows(kind, long)
		}
		if !ct.Recorded {
			ct.Reason = BlackboxTypeReason(kind, bbCardOf(t.Item, kind), truncated)
			if slices.Contains(long.NotRead, kind) {
				ct.Reason = BlackboxServerNotRead
			}
		}
		out.DataTypes = append(out.DataTypes, ct)
	}
	// Status needs the host row's newest reading, and the recorder's own last sample when the read holds none.
	hb := hostLast
	if hb == nil && t.Item != nil && t.Item.Facts != nil {
		hb = utcPtr(t.Item.Facts.LastSample)
	}
	out.ClockAhead = hb != nil && coverage.ClockAhead(*hb, now)
	for i := range out.DataTypes {
		verdict := ""
		if out.DataTypes[i].Type == bbTypeSQL && out.SQL != nil {
			verdict = out.SQL.Verdict
		}
		if out.DataTypes[i].Type == bbTypeSQL && out.DataTypes[i].State == string(state.StateInsufficientPermissions) && bbSQLLocked(long, tail) {
			verdict = bbSQLNotReported // locked sample files: the row cannot tell, it never says nothing was recorded
		}
		bbApplyStatus(now, &out.DataTypes[i], hb, verdict, truncated)
		if out.DataTypes[i].Type != bbTypeSQL {
			_, own := facts[out.DataTypes[i].Type]
			bbApplyCollectionState(now, &out.DataTypes[i], t.Item, long, tail, truncated || own && !factsRead)
		}
	}
	out.Gaps, out.BucketSeconds = len(long.Gaps), long.BucketSeconds
	// The Blackbox as a whole is as fresh as its freshest data type.
	for _, d := range out.DataTypes {
		if _, own := facts[d.Type]; own {
			continue // the hourly readings ride on a host sample, which is counted
		}
		if d.Last != nil && (out.Newest == nil || d.Last.After(*out.Newest)) {
			l := *d.Last
			out.Newest = &l
		}
	}
	out.LagSeconds = bbLag(now, out.Newest)
	out.Stale = out.Newest == nil || now.Sub(*out.Newest) > bbStaleAfter
	if saved != nil {
		bbCopyLag(&out, asked)
	}
	return out, nil
}

// bbApplyStatus sets the status words of one row (coverage.RowVerdict). A recorder clock that runs ahead of this PC is not
// a stopped recorder, so the rows are then judged against its newest reading.
func bbApplyStatus(now time.Time, ct *BlackboxCoverageType, hb *time.Time, sqlVerdict string, truncated bool) {
	if hb != nil && coverage.ClockAhead(*hb, now) {
		now = *hb
	}
	v := coverage.RowVerdict(coverage.Input{Type: ct.Type, Last: ct.Last, Heartbeat: hb, Now: now, Truncated: truncated, SQLVerdict: sqlVerdict})
	ct.Status, ct.StatusSay, ct.BehindHostSeconds = v.Status, v.Say, v.BehindHostSeconds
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

// bbCoverageExtraNote explains the two optional objects every coverage item may carry.
const bbCoverageExtraNote = "sql is the SQL rights verdict of the recorder, in fixed words: ready, too-many-rights, needs-grant, denied, not-installed, not-recording or not-reported; say is a fixed sentence and source tells whether the recorder's own sql-status (this PC only) or its status page was read. A remote recorder's status page cannot tell why SQL is off, so it gives not-reported and say names the read-only check on that host. " +
	"retention says how far back the Blackbox keeps its recording: keepDays and maxGB are the recorder's limits, bytes what it holds now, earliest the oldest record (the same as retainedFrom) and targetFrom is now minus keepDays. limitedBy says why the history is not longer: age (the keep window is the limit), size (the size cap is cutting history short: older records were removed to stay under maxGB), recording-started (the recording simply began later than targetFrom) or unknown. A field the recorder did not report (an older recorder) is left out."

// ---- SQL rights verdict (RC requirement R5) ----

// Verdicts of the SQL rights check, and where one came from.
const (
	bbSQLReady         = "ready"
	bbSQLTooManyRights = "too-many-rights"
	bbSQLNeedsGrant    = "needs-grant"
	bbSQLDenied        = "denied"
	bbSQLNotInstalled  = "not-installed"
	bbSQLNotRecording  = "not-recording"
	bbSQLNotReported   = "not-reported"

	bbSQLSrcRecorder = "recorder-sql-status"
	bbSQLSrcStatus   = "status-page"
)

// bbSQLSay is the fixed sentence of each verdict, in plain words. None of them holds grant script text: the grant is printed by
// unravis-blackbox sql-status on the host, never here.
var bbSQLSay = map[string]string{
	bbSQLReady:         "SQL is being recorded and the SQL login the recorder uses passed the rights check.",
	bbSQLTooManyRights: "The SQL login holds more rights than the recorder accepts, so SQL recording stopped. Remove the extra rights. unravis-blackbox sql-status on that host prints the exact read-only grant.",
	bbSQLNeedsGrant:    "The SQL login is missing a right the recorder needs, so SQL is not recorded. unravis-blackbox sql-status on that host prints the exact grant for the owner to run.",
	bbSQLDenied:        "SQL refused the recorder and it stopped asking, for a cause that is not a missing or extra right. Run unravis-blackbox sql-status on that host to see its state.",
	bbSQLNotInstalled:  "The SQL service is not installed on this host, so no SQL is recorded.",
	bbSQLNotRecording:  "No SQL is being recorded now: the SQL service may be stopped, not installed or turned off. The status page cannot say which; unravis-blackbox sql-status on that host does.",
	bbSQLNotReported:   "This recorder does not report why SQL stopped. Run unravis-blackbox sql-status --json on that host (through Salt: tools/remote -Action BlackboxSqlStatus); that read-only check does tell.",
}

// bbSQLCodes is the closed list of the recorder's public SQL failure codes (the Code* constants of internal/bbsql, kept here so the bridge
// does not link the SQL driver; a test checks every entry against bbsql.ValidCode). Any other string is dropped, never echoed.
var bbSQLCodes = []string{"remote-target", "connect-failed", "not-allowlisted", "query-timeout", "query-failed", "login-failed", "database", "permission", "timeout", "network", "tls", "too-many-rights", "disk-low", "failed", "folder-lock", "login-invalid", "login-unreadable", "disk-unreadable", "write-failed"}

// bbSQLStates is the closed list of SQL state words: those of the recorder's sql-status (internal/blackbox/sqlwords.go) and of its status
// page (on, off, denied).
var bbSQLStates = []string{"ok", "needs-grant", "waiting", "starting", "turned-off", "unknown", "not-installed", "on", "off", "denied"}

// BlackboxCoverageSQL is the SQL rights verdict of one Blackbox. Every value is from a closed set or a UTC time.
type BlackboxCoverageSQL struct {
	Verdict  string     `json:"verdict"`
	State    string     `json:"state,omitempty"`
	Code     string     `json:"code,omitempty"`
	FailedAt *time.Time `json:"failedAt,omitempty"`
	Say      string     `json:"say"`
	Source   string     `json:"source"`
}

// bbPCSQLRaw is what the this-PC block of the list says about SQL, as sent.
type bbPCSQLRaw struct {
	Installed bool       `json:"sqlInstalled"`
	State     string     `json:"sqlState"`
	Code      string     `json:"sqlCode"`
	FailedAt  *time.Time `json:"sqlFailedAt"`
}

// bbPCSQL is bbPCSQLRaw cleaned: State and Code are from the closed lists or empty. CodeDropped is true when a code was sent that is not
// on the list; it still counts as a refusal (denied), but its text goes nowhere.
type bbPCSQL struct {
	Installed   bool
	State       string
	Code        string
	CodeDropped bool
	FailedAt    *time.Time
}

func bbPCSQLOf(r bbPCSQLRaw) bbPCSQL {
	out := bbPCSQL{Installed: r.Installed, State: bbClosed(r.State, bbSQLStates), Code: bbClosed(r.Code, bbSQLCodes), FailedAt: utcPtr(r.FailedAt)}
	out.CodeDropped = r.Code != "" && out.Code == ""
	if out.Code == "" {
		out.FailedAt = nil // a time with no code to go with it says nothing
	}
	return out
}

// bbSQLSeriesInfo counts SQL service rows (sqlDmv, sqlLog) separately from host SQL counters (sqlHost)
// in the series responses already held in memory (no extra I/O).
func bbSQLSeriesInfo(long, tail *bbSeriesIn) (rowCount int, hasServiceRows, hasHostOnly bool) {
	var hasHost bool
	scan := func(in *bbSeriesIn) {
		if in == nil {
			return
		}
		for _, l := range in.Lines {
			n := len(pointTimes(l.Points))
			if n == 0 {
				continue
			}
			switch l.Group {
			case "sqlDmv", "sqlLog":
				hasServiceRows = true
				rowCount += n
			case "sqlHost":
				hasHost = true
			}
		}
	}
	scan(long)
	scan(tail)
	return rowCount, hasServiceRows, hasHost && !hasServiceRows
}

// bbSQLLocked says whether either series read reported the SQL sample files as locked to the reading account.
func bbSQLLocked(long, tail *bbSeriesIn) bool {
	for _, in := range []*bbSeriesIn{long, tail} {
		if in != nil && in.SQL != nil && in.SQL.Locked {
			return true
		}
	}
	return false
}

// bbApplySQLState populates the shared state, stateReason, say, serviceState, profile and readable
// fields on a sql BlackboxCoverageType using internal/blackbox/coverage.SQLState.
func bbApplySQLState(now time.Time, ct BlackboxCoverageType, it *BlackboxItem, v *BlackboxCoverageSQL, readable, hostCountersOnly bool, rowCount int, hostStale, truncated bool, door string, locked bool) BlackboxCoverageType {
	svc := coverage.ServiceUnknown
	missingGrant := ""
	if v != nil {
		switch v.Verdict {
		case bbSQLNotInstalled:
			svc = coverage.ServiceNotInstalled
		case bbSQLReady:
			svc = coverage.ServiceWorking
		case bbSQLTooManyRights:
			svc = coverage.ServiceNeedsGrant
			missingGrant = "too-many-rights"
		case bbSQLNeedsGrant:
			svc = coverage.ServiceNeedsGrant
			if v.Code != "" {
				missingGrant = v.Code
			} else {
				missingGrant = "sql_grant"
			}
		case bbSQLDenied:
			if v.State == "turned-off" {
				svc = coverage.ServiceTurnedOff
			} else if v.Code == "" || v.Code == "permission" || v.Code == "login-failed" || v.Code == "too-many-rights" {
				svc = coverage.ServiceNeedsGrant
				if v.Code != "" {
					missingGrant = v.Code
				} else {
					missingGrant = "sql_login"
				}
			}
		case bbSQLNotRecording:
			// The status page cannot tell turned off from stopped or not installed: only an explicit off state says turned off.
			if v.State == "turned-off" || v.State == "off" {
				svc = coverage.ServiceTurnedOff
			}
		case bbSQLNotReported:
			svc = coverage.ServiceUnknown
		}
	}
	age := int64(-1)
	if ct.LagSeconds != nil {
		age = int64(*ct.LagSeconds)
	}
	verdictWord := ""
	if v != nil {
		verdictWord = v.Verdict
	}
	out := coverage.SQLState(coverage.SQLStateInput{
		ServiceState:     svc,
		SQLVerdict:       verdictWord,
		MissingGrant:     missingGrant,
		Profile:          coverage.ProfileUnknown,
		Recorded:         ct.Recorded,
		Readable:         readable,
		HostCountersOnly: hostCountersOnly,
		RowCount:         rowCount,
		NewestAt:         ct.Last,
		HostStale:        hostStale,
		SQLStale:         ct.Stale,
		AgeSeconds:       age,
		Truncated:        truncated,
		Locked:           locked,
		Now:              now,
		Door:             door,
	})
	ct.State = string(out.State)
	ct.StateReason = out.StateReason
	ct.Say = out.Say
	ct.ServiceState = out.ServiceState
	ct.Profile = out.Profile
	ct.Readable = out.Readable
	ct.Setting, ct.Missing = out.Setting, out.Missing
	return ct
}

// BlackboxServerNotRead is the reason of a Redis or MongoDB row whose only samples say the server could not be read.
const BlackboxServerNotRead = "The recorder tried and could not read the server: it is not answering, or its sign-in or permission is refused. Run unravis blackbox doctor on that server."

// bbSQLKinds gives the per-kind states of a sql row (BL-1173, BL-1177) from the rows the app counted: every kind, also while the SQL service
// is down, off or not allowed.
func bbSQLKinds(ct *BlackboxCoverageType, it *BlackboxItem, long *bbSeriesIn, truncated, locked bool) []coverage.SQLKindState {
	in := coverage.SQLKindInput{Recorded: coverage.StandardSQLKinds(), Service: ct.ServiceState, MissingGrant: ct.Missing, Profile: ct.Profile, Locked: locked, Cut: truncated}
	if q := long.SQL; q != nil {
		in.Cut = in.Cut || q.Limited
		if in.Rows = q.RowsByKind; in.Rows == nil && q.Samples == 0 {
			in.Rows = map[string]int{} // the app read the files and found none; with samples and no counts it is an older app, which cannot say
		}
	}
	if it != nil && it.pcConfig != nil {
		c := it.pcConfig
		in.Known, in.Recorded = true, append(in.Recorded, c.SQLRecordedOptionalKinds()...)
		in.ChecksExplicit = c.SQL != nil && c.SQL.Checks != nil
	}
	return coverage.SQLKindStates(in)
}

// bbCoverageFacts gives the rows of the server facts and the watched paths, from the route blackbox_get_facts reads. It completes a call
// already counted, so it is not another call of the minute.
func (b *Bridge) bbCoverageFacts(ctx context.Context, id string, from, to time.Time) (rows map[string]BlackboxCoverageType, read bool) {
	config, paths := BlackboxCoverageType{Type: bbTypeHostConfig}, BlackboxCoverageType{Type: bbTypePaths}
	var in bbFactsIn
	if err := b.bbRequestCounted(ctx, false, opFacts, id, bbFactsBody{Start: from, End: to}, &in); err == nil {
		n, none := in.Facts.Readings, 0
		config.Rows = &n
		if in.Facts.Latest != nil {
			config.Last = utcPtr(&in.Facts.Latest.T)
		}
		if paths.Last = utcPtr(in.PathsAt); paths.Last == nil {
			paths.Rows = &none // read, and there is none; otherwise the route gives the newest list and no count
		}
		read = len(in.Read.Dropped) == 0
	}
	config.Recorded, paths.Recorded = config.Last != nil, paths.Last != nil
	config.Readable, paths.Readable = config.Recorded, paths.Recorded
	return map[string]BlackboxCoverageType{bbTypeHostConfig: config, bbTypePaths: paths}, read
}

// bbTypeRows is how many recorder samples of the 24 hours hold a data type, from the app's own count per group, or nil when it has none
// for the type. When every Redis or MongoDB block of the window only says the server could not be read there is none; the app does not say how
// many failed among good ones, so those are in the count.
func bbTypeRows(kind string, in *bbSeriesIn) *int {
	if kind == bbTypeHost {
		return &in.Samples
	}
	if kind == bbTypeProcesses {
		return nil // the counted groups are the picked programs, not the process list this row is about
	}
	n, counted := 0, false
	for _, g := range in.Groups {
		if bbTypeOfGroup(g.Group) == kind {
			n, counted = max(n, g.Read), true
		}
	}
	if slices.Contains(in.NotRead, kind) {
		n, counted = 0, true
	}
	if !counted {
		return nil
	}
	return &n
}

// bbApplyCollectionState sets the shared state fields of one row that is not SQL (coverage.CollectionState).
func bbApplyCollectionState(now time.Time, ct *BlackboxCoverageType, it *BlackboxItem, long, tail *bbSeriesIn, truncated bool) {
	in := coverage.CollectionInput{Type: ct.Type, Recorded: ct.Recorded, Rows: ct.Rows, Newest: ct.Last, Status: ct.Status, Truncated: truncated, WindowEnd: now, Now: now, LastSample: bbLatest(long.Last, tail.Last), NotHere: slices.Contains(long.NotHere, ct.Type)}
	if slices.Contains(long.NotRead, ct.Type) {
		in.Failure, in.FailedAt = coverage.FailureUnknown, now
	}
	if it != nil {
		in.Config = it.pcConfig
		if f := it.Facts; f != nil {
			in.LastSample = bbLatest(in.LastSample, f.LastSample)
		}
		// The recorder on this PC says itself how its Redis and MongoDB are now: a failure word names the cause.
		if word := it.pcServers[ct.Type]; coverage.CollectionFailureKnown(ct.Type, word) {
			in.Failure, in.FailedAt = word, now
		}
	}
	if at, stopped := bbWebServiceStopped(long, tail); stopped && coverage.FedByWebService(ct.Type) {
		in.Failure, in.FailedAt = coverage.FailureServiceStopped, at
	}
	out := coverage.CollectionState(in)
	ct.State, ct.StateReason, ct.Say, ct.Setting, ct.Missing = string(out.State), out.StateReason, out.Say, out.Setting, out.Missing
}

// bbWebServiceStopped reads the newest state of the web service from the services lines.
func bbWebServiceStopped(reads ...*bbSeriesIn) (at time.Time, stopped bool) {
	for _, in := range reads {
		for _, l := range in.Lines {
			if l.Group != coverage.TypeServices || !coverage.IsWebServiceStateLine(l.Key) {
				continue
			}
			for _, p := range l.Points {
				if len(p) > 1 && !time.UnixMilli(int64(p[0])).Before(at) {
					at, stopped = time.UnixMilli(int64(p[0])).UTC(), coverage.ServiceStateStopped(p[1])
				}
			}
		}
	}
	return at, stopped
}

// bbClosed returns s when it is one of the list, otherwise "".
func bbClosed(s string, list []string) string {
	if slices.Contains(list, s) {
		return s
	}
	return ""
}

// bbCoverageSQL works out the SQL verdict of one Blackbox. For the recorder on this PC it uses the recorder's own sql-status (carried in
// the this-PC block); for any other it uses only the four fields of the status page (enabled, state, lastOK, failures), which cannot say
// why SQL is off, so a denied state is not-reported there. Never nil.
func bbCoverageSQL(it *BlackboxItem) *BlackboxCoverageSQL {
	out := func(verdict, source, state, code string, failedAt *time.Time) *BlackboxCoverageSQL {
		return &BlackboxCoverageSQL{Verdict: verdict, State: state, Code: code, FailedAt: failedAt, Say: bbSQLSay[verdict], Source: source}
	}
	if it != nil && it.sqlPC != nil {
		pc := it.sqlPC
		s, c := pc.State, pc.Code
		var verdict string
		switch {
		case s == "not-installed":
			verdict = bbSQLNotInstalled
		case s == "ok":
			verdict = bbSQLReady
		case c == "too-many-rights":
			verdict = bbSQLTooManyRights
		case c == "permission" || c == "login-failed" || s == "needs-grant":
			verdict = bbSQLNeedsGrant
		case c != "" || pc.CodeDropped || s == "turned-off" || s == "denied":
			verdict = bbSQLDenied
		default:
			verdict = bbSQLNotReported // waiting, starting or unknown: the recorder has no refusal to name
		}
		return out(verdict, bbSQLSrcRecorder, s, c, pc.FailedAt)
	}
	if it == nil || it.Facts == nil {
		return out(bbSQLNotReported, bbSQLSrcStatus, "", "", nil)
	}
	q := it.Facts.SQL
	switch {
	case q == nil:
		return out(bbSQLNotRecording, bbSQLSrcStatus, "", "", nil)
	case q.State == "denied":
		return out(bbSQLNotReported, bbSQLSrcStatus, "denied", "", nil)
	case !q.Enabled:
		return out(bbSQLNotRecording, bbSQLSrcStatus, bbClosed(q.State, bbSQLStates), "", nil)
	case q.State == "on" && q.LastOK != nil:
		return out(bbSQLReady, bbSQLSrcStatus, "on", "", nil)
	}
	return out(bbSQLNotReported, bbSQLSrcStatus, bbClosed(q.State, bbSQLStates), "", nil)
}

// ---- retention ----

// Why the recording is not longer.
const (
	bbLimitAge     = "age"
	bbLimitSize    = "size"
	bbLimitStarted = "recording-started"
	bbLimitUnknown = "unknown"
)

// BlackboxRetention says how far back a Blackbox keeps its recording. A field the recorder did not report is left out, never zero.
type BlackboxRetention struct {
	KeepDays   *int       `json:"keepDays,omitempty"`
	MaxGB      *float64   `json:"maxGB,omitempty"`
	Bytes      *int64     `json:"bytes,omitempty"`
	Earliest   *time.Time `json:"earliest,omitempty"`
	TargetFrom *time.Time `json:"targetFrom,omitempty"`
	LimitedBy  string     `json:"limitedBy"`
}

// bbGB is the size of one GB of the recorder's maxGB for the size rule. 10^9 (not 2^30) so a recorder that counts in GiB is never called
// full later than it is.
const bbGB = 1e9

// BlackboxRetentionOf is the retention block of the coverage answer, for a reader that has the recording and the settings itself
// (`unravis ops coverage`), so both doors name the same limit by the same rule.
func BlackboxRetentionOf(now time.Time, f *BlackboxFacts) *BlackboxRetention {
	return bbCoverageRetention(now, f)
}

// bbCoverageRetention builds the retention object from the recorder facts of the list. nil when there are no facts at all.
func bbCoverageRetention(now time.Time, f *BlackboxFacts) *BlackboxRetention {
	if f == nil {
		return nil
	}
	r := &BlackboxRetention{Earliest: utcPtr(f.FirstSample), LimitedBy: bbLimitUnknown}
	if f.KeepDays > 0 {
		k := f.KeepDays
		r.KeepDays = &k
		t := now.UTC().AddDate(0, 0, -k)
		r.TargetFrom = &t
	}
	if f.MaxGB > 0 {
		g := f.MaxGB
		r.MaxGB = &g
	}
	if f.Bytes > 0 {
		b := f.Bytes
		r.Bytes = &b
	}
	if r.TargetFrom == nil || r.Earliest == nil {
		return r
	}
	switch {
	case !r.Earliest.After(r.TargetFrom.Add(24 * time.Hour)):
		r.LimitedBy = bbLimitAge
	case r.MaxGB != nil && r.Bytes != nil && float64(*r.Bytes) >= 0.9*(*r.MaxGB)*bbGB:
		r.LimitedBy = bbLimitSize
	case !r.Earliest.After(now):
		r.LimitedBy = bbLimitStarted
	}
	return r
}

// bbCardOf is the Open status card of the area a data type belongs to (redis, mongo), when the item carries cards.
func bbCardOf(it *BlackboxItem, kind string) *statuscards.Card {
	if it == nil {
		return nil
	}
	want := ""
	switch kind {
	case bbTypeRedis:
		want = statuscards.AreaRedis
	case bbTypeMongo:
		want = statuscards.AreaMongo
	default:
		return nil
	}
	for i := range it.Cards {
		if it.Cards[i].ID == want {
			c := it.Cards[i]
			return &c
		}
	}
	return nil
}

// bbReasonOff is the fixed sentence of each family that may be off. None of them holds a name, address, path or text of the host.
var bbReasonOff = map[string]string{
	bbTypeRedis:  "No Redis reading in this window: Redis may not be set up in this recorder, not be on this server, or not be reachable. blackbox_get_status with area redis says which.",
	bbTypeMongo:  "No MongoDB reading in this window: MongoDB may not be set up in this recorder, not be on this server, or not be reachable. blackbox_get_status with area mongo says which.",
	bbTypeIISLog: "No IIS request log reading in this window: this server may have no IIS, its log folder may not be found or readable, or the recorder may not read it.",
}

// bbCutShort starts a reason when the read was cut short: a type with no record may then be hidden by the cut, not unrecorded.
const bbCutShort = "The read was cut short, so a record may be hidden. "

// BlackboxTypeReason says, in fixed words, why a data type with no record in the window may be off, or "" for a type that has no reason to give
// (host_metrics, processes, events, sql: the sql verdict and the host heartbeat say it). card is the Open status card of the family when the
// answer has one: its own chip word and sentence are then the reason, as the Blackbox page shows them. truncated says the read was cut short.
// The answer is at most 200 runes.
func BlackboxTypeReason(kind string, card *statuscards.Card, truncated bool) string {
	text, ok := bbReasonOff[kind]
	if !ok {
		return ""
	}
	if card != nil && cleanText(card.State) != "" {
		text = "The " + cleanText(card.Title) + " card says " + cleanText(card.State) + ". " + cleanText(card.Note)
	}
	if truncated {
		text = bbCutShort + text
	}
	return cleanText(text)
}
