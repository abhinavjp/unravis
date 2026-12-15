package cmdtree

import (
	"context"
	"sort"
	"time"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/clioffline"
	"api-audit-explorer/internal/mcp"
)

// `unravis ops coverage`: what the Blackbox on this server has recorded in a window, per data type, read from the recording files. The
// field names and the stale rule are those of the MCP tool blackbox_get_coverage (internal/mcp/blackbox_coverage.go): host metrics and processes are stale when
// their newest record is more than 5 minutes old, or when there is none; events and sql are stale only when the host heartbeat is
// (mcp.BlackboxTypeStale). A test pins that the keys are the same.

// opsCoverageType is the coverage of one data type (host_metrics, processes, events, sql). The first seven fields are
// mcp.BlackboxCoverageType; truncated is added: it says the read was cut, so a type with no record may only be hidden by the cut.
type opsCoverageType struct {
	Type       string     `json:"type"`
	Recorded   bool       `json:"recorded"`
	First      *time.Time `json:"first"`
	Last       *time.Time `json:"last"`
	LagSeconds *int       `json:"lagSeconds"`
	Gaps       int        `json:"gaps"`
	Stale      bool       `json:"stale"`
	Truncated  bool       `json:"truncated"`
	// Reason is said for a redis, mongo or iis_log type with no record in the window: in fixed words, why it may be off (GAP-30).
	Reason string `json:"reason,omitempty"`
}

// opsCoverageData is the answer. recordId, state, truncated, retainedFrom, newest, lagSeconds, gaps, stale and dataTypes are the fields
// of mcp.BlackboxCoverageItem with the same names and meaning (state is the recorder's own word here, not an object).
type opsCoverageData struct {
	RecordID          string            `json:"recordId"`
	Host              string            `json:"host"`
	State             string            `json:"state"`
	Now               time.Time         `json:"now"`
	Window            opsWindowOut      `json:"window"`
	TimeZone          string            `json:"timeZone"`
	IntervalSeconds   int               `json:"intervalSeconds"`
	StaleAfterSeconds int               `json:"staleAfterSeconds"`
	RetainedFrom      *time.Time        `json:"retainedFrom"`
	Newest            *time.Time        `json:"newest"`
	LagSeconds        *int              `json:"lagSeconds"`
	Gaps              int               `json:"gaps"`
	Stale             bool              `json:"stale"`
	Truncated         bool              `json:"truncated"`
	DataTypes         []opsCoverageType `json:"dataTypes"`
	Warnings          []string          `json:"warnings"`
	Caps              []string          `json:"caps"`
}

// opsCoverageTypes is the order of the data types in the answer. The first three are always listed; sql only when it was recorded.
var opsCoverageTypes = []string{mcp.BlackboxTypeHost, mcp.BlackboxTypeProcesses, mcp.BlackboxTypeEvents, mcp.BlackboxTypeSQL, mcp.BlackboxTypeRedis, mcp.BlackboxTypeMongo, mcp.BlackboxTypeIISLog}

// opsTypeAcc is what one data type has shown so far in the window.
type opsTypeAcc struct {
	first, last time.Time
	seen        bool
	gaps        *opsGapTracker
}

// touch notes a record of the type at t. Times must come in order for the gap count.
func (a *opsTypeAcc) touch(t time.Time) {
	if !a.seen || t.Before(a.first) {
		a.first = t
	}
	if !a.seen || t.After(a.last) {
		a.last = t
	}
	a.seen = true
	a.gaps.add(t)
}

func opsLag(now time.Time, last *time.Time) *int {
	if last == nil {
		return nil
	}
	s := int(now.Sub(*last) / time.Second)
	if s < 0 {
		s = 0 // a clock that runs ahead
	}
	return &s
}

func opsUTCPtr(t time.Time) *time.Time {
	u := t.UTC()
	return &u
}

// opsRecorderState is the recorder's own state word when it is one the recorder writes, else "unknown".
func opsRecorderState(s string) string {
	switch s {
	case blackbox.ManifestRunning, blackbox.ManifestStopped:
		return s
	}
	return "unknown"
}

func (st *state) opsCoverageCmd() *cobra.Command {
	spec := opsSpec{Op: "ops.coverage", Verb: "coverage", NeedsWindow: true, Run: opsCoverageRun}
	c, _ := st.opsVerb(spec, "coverage",
		"Say what this server's Blackbox has recorded in a UTC window, per data type, with gaps and staleness (one JSON answer, read only)",
		`Reads the Blackbox recording FILES on this server (you never give a path) for the window --from to --to, and says, for each data type, whether it was recorded, the first and last record in the window (UTC), how many seconds ago the last one was (lagSeconds, from now), how many gaps there were (a stretch with no sample longer than twice the recorder interval), whether it is stale and whether the read was cut (truncated). The data types are host_metrics, processes, events, sql (only when it was recorded), redis, mongo and iis_log (the IIS request log); the last three are always listed, and one with no record in the window says in reason why it may be off (a read that was cut short says so, because then a record may be hidden by the cut). sql is read from the SQL service's own sample files (only an administrator or SYSTEM may open them, as Salt runs the reader) when it wrote any in the window, joined with the SQL counters of the host samples; its gaps are stretches longer than twice the service's sampling time (15 seconds, 60 when it backs off). A SQL file that cannot be read, or is damaged, is told in warnings; an hour with no SQL file is not.

host_metrics and processes are stale when their newest record is more than 5 minutes old, or when there is none: nothing is not fresh; events and sql are sparse, so they are stale only when the host heartbeat (host_metrics) is stale; SQL health itself is the sql verdict. The answer also has retainedFrom (the oldest sample the recording still keeps), newest, the recorder state from its manifest, timeZone (UTC) and a recordId that names this one read (it holds the time of the read, so it differs on the next read). The field names are those of the MCP tool blackbox_get_coverage.

The window is at most 24 hours and must end no later than now. It reads only: the live recorder is never blocked. Caps (256 MiB read, 2 MiB printed, 60 seconds) can only be lowered with --max-bytes-read, --max-bytes-out and --max-wall; a cap that cuts the read gives meta.coverage "partial", the cap names in meta.truncated and exit code 7. No recording on this server: NOT_FOUND (exit 5). A recordings folder that is a link, or that holds case data: PERMISSION_DENIED (exit 4).`,
		"  unravis ops coverage --from 2026-12-06T09:00:00Z --to 2026-12-06T10:00:00Z --json")
	return c
}

func opsCoverageRun(ctx context.Context, req opsReq) (opsResult, *clicore.Error) {
	rec, e := openRecording(ctx)
	if e != nil {
		return opsResult{}, e
	}
	w, b := req.Window, req.Budget
	now := opsNow().UTC()
	interval := rec.m.CadenceSeconds()
	start, end := opsGapBounds(rec.m, w, now)
	accs := map[string]*opsTypeAcc{}
	touch := func(kind string, t time.Time) {
		a := accs[kind]
		if a == nil {
			a = &opsTypeAcc{gaps: newOpsGapTracker(rec.host, interval, start, false)}
			accs[kind] = a
		}
		a.touch(t)
	}
	opt := clioffline.WindowOptions{From: w.From, To: w.To, AddRead: b.AddRead}
	opt.Each = func(samples []blackbox.Sample) bool {
		for i := range samples {
			s := &samples[i]
			t := s.T.UTC()
			touch(mcp.BlackboxTypeHost, t) // every sample is a host sample: the recorder's own tick
			kinds := map[string]bool{}
			for _, g := range clioffline.GroupsPresent(s) {
				if k := mcp.BlackboxTypeOfGroup(g); k != mcp.BlackboxTypeHost {
					kinds[k] = true
				}
			}
			for _, k := range opsCoverageTypes {
				if kinds[k] {
					touch(k, t)
				}
			}
		}
		return true
	}
	wr, err := clioffline.ReadWindow(ctx, rec.src, rec.m, opt)
	if err != nil {
		return opsResult{}, err
	}
	b.Expired()
	hostCut := len(b.Hit()) > 0 || wr.Stopped || wr.BytesCut || wr.Interrupted
	// The SQL service's own files (bb-sql-<hour>.ndjson, in the sql folder of the recordings): the reader runs as an administrator or
	// SYSTEM, which may open them. Their samples are the sql record of the window. The SQL service writes a sample every 15 seconds, or
	// every 60 when it backs off, so a stretch counts as a gap only when it is longer than twice that.
	var sqlSvc *opsTypeAcc
	var sqlRead clioffline.SQLWindowRead
	if !hostCut {
		sqlSvc = &opsTypeAcc{gaps: newOpsGapTracker(rec.host, max(interval, int(bbsql.DemotedInterval/time.Second)), start, false)}
		var serr *clicore.Error
		sqlRead, serr = clioffline.ReadSQLWindow(ctx, rec.src, clioffline.SQLWindowOptions{From: w.From, To: w.To, AddRead: b.AddRead}, func(samples []blackbox.SQLSample) bool {
			for i := range samples {
				sqlSvc.touch(samples[i].T.UTC())
			}
			return true
		})
		if serr != nil {
			return opsResult{}, serr
		}
		if !sqlSvc.seen {
			sqlSvc = nil
		}
	}
	b.Expired()
	caps := b.Hit()
	cutShort := len(caps) > 0 || wr.Stopped || wr.BytesCut || wr.Interrupted
	sqlCut := sqlRead.BytesCut || sqlRead.Interrupted || sqlRead.Stopped || sqlRead.Report.Limited || sqlRead.Report.Dropped > 0
	truncated := cutShort || sqlCut || wr.Report.Capped || wr.Report.Limited || len(wr.Report.Dropped) > 0
	data := opsCoverageData{
		RecordID: mcp.BlackboxRecordID(rec.host, "coverage", now, ""), Host: rec.host, State: opsRecorderState(rec.m.State), Now: now,
		Window: opsWindowText(w), TimeZone: "UTC", IntervalSeconds: interval, StaleAfterSeconds: int(mcp.BlackboxStaleAfter / time.Second),
		DataTypes: []opsCoverageType{}, Warnings: opsReadWarnings(wr), Caps: caps, Truncated: truncated,
	}
	if rec.m.FirstSample != nil {
		data.RetainedFrom = opsUTCPtr(*rec.m.FirstSample)
	}
	var hostLast *time.Time
	for _, kind := range opsCoverageTypes {
		a := accs[kind]
		if kind == mcp.BlackboxTypeSQL && a == nil && sqlSvc == nil {
			continue // sql is listed only when it was recorded
		}
		if kind == mcp.BlackboxTypeSQL && sqlSvc != nil {
			// sql is the SQL service's own samples when it wrote any in the window (its first and last record, its gaps), joined with the
			// SQL counters of the host samples for the first and last time.
			if a != nil && a.seen {
				sqlSvc.first, sqlSvc.last = minTime(sqlSvc.first, a.first), maxTime(sqlSvc.last, a.last)
			}
			a = sqlSvc
		}
		ct := opsCoverageType{Type: kind, Truncated: truncated}
		if a != nil && a.seen {
			if !cutShort {
				a.gaps.finish(end)
			}
			ct.Recorded, ct.First, ct.Last, ct.Gaps = true, opsUTCPtr(a.first), opsUTCPtr(a.last), a.gaps.count
			ct.LagSeconds = opsLag(now, ct.Last)
			if kind == mcp.BlackboxTypeHost {
				data.Gaps = a.gaps.count
				hostLast = ct.Last
			}
			if data.Newest == nil || a.last.After(*data.Newest) {
				data.Newest = opsUTCPtr(a.last)
			}
		}
		ct.Stale = mcp.BlackboxTypeStale(kind, ct.Last, hostLast, now)
		if !ct.Recorded {
			ct.Reason = mcp.BlackboxTypeReason(kind, nil, truncated)
		}
		data.DataTypes = append(data.DataTypes, ct)
	}
	data.LagSeconds = opsLag(now, data.Newest)
	data.Stale = data.Newest == nil || now.Sub(*data.Newest) > mcp.BlackboxStaleAfter
	// Hours with no SQL file are normal on a server without SQL, so only what is wrong with a file that exists is said.
	quiet := sqlRead
	quiet.Report.Missing = 0
	data.Warnings = append(data.Warnings, opsSQLWarnings(quiet, 0, false)...)
	sort.Strings(data.Warnings)
	if data.Warnings == nil {
		data.Warnings = []string{}
	}
	return opsResult{Data: data, BytesRead: b.Read()}, nil
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
