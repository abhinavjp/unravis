package cmdtree

import (
	"context"
	"maps"
	"os"
	"sort"
	"time"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
	bbstate "api-audit-explorer/internal/blackbox/state"
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/clioffline"
	"api-audit-explorer/internal/mcp"
)

// `unravis ops coverage`: what the Blackbox on this server has recorded in a window, per data type, read from the recording files. The
// field names and the stale rule are those of the MCP tool blackbox_get_coverage (internal/mcp/blackbox_coverage.go): host metrics and processes are stale when
// their newest record is more than 5 minutes old, or when there is none; events and sql are stale only when the host heartbeat is
// (mcp.BlackboxTypeStale). A test pins that the keys are the same. The gap counts are not the MCP tool's (it counts stretches between its
// stored summaries): they follow the Coverage window (coverage.SampleKinds, coverage.HoleLimit, coverage.JudgeWindow's events rule, BL-1187):
// the whole window counts, also the part before the recording began; a sample whose host read was slow or busy is no host record; and sql
// has the window's own hole limit.

// opsCoverageType is the coverage of one data type (coverage.DetailTypes).
// The fields match mcp.BlackboxCoverageType with truncated added for the local read. Gaps is the number of stretches with no record of the
// type longer than coverage.HoleLimit, as the Coverage window counts them (events: the host's, as coverage.JudgeWindow).
type opsCoverageType struct {
	Type       string     `json:"type"`
	Recorded   bool       `json:"recorded"`
	Readable   bool       `json:"readable"`
	First      *time.Time `json:"first"`
	Last       *time.Time `json:"last"`
	LagSeconds *int       `json:"lagSeconds"`
	Gaps       int        `json:"gaps"`
	Stale      bool       `json:"stale"`
	Truncated  bool       `json:"truncated"`
	// Rows is how many readings of the type the window holds: recorder samples that carry it, or the SQL service's own samples on sql.
	Rows int `json:"rows"`
	// Reason is said for a redis, mongo or iis_log type with no record in the window: in fixed words, why it may be off (GAP-30).
	Reason string `json:"reason,omitempty"`
	// Shared state fields: on sql from coverage.SQLState, on every other type from coverage.CollectionState (BL-1177). Setting is named
	// when the state is disabled, Missing when it is insufficient_permissions.
	State        string `json:"state,omitempty"`
	StateReason  string `json:"stateReason,omitempty"`
	Say          string `json:"say,omitempty"`
	Setting      string `json:"setting,omitempty"`
	Missing      string `json:"missing,omitempty"`
	ServiceState string `json:"serviceState,omitempty"`
	Profile      string `json:"profile,omitempty"`
	// Kinds breaks the sql entry down per SQL kind (BL-1173): observed, no_data, disabled (this server's SQL
	// profile does not tick it, with the setting named) or the sql entry's own state when the service is down. Every
	// kind is always listed; when the settings file cannot be read none is called disabled.
	Kinds []coverage.SQLKindState `json:"kinds,omitempty"`
	// Status, StatusSay and BehindHostSeconds are the words of mcp.BlackboxCoverageType, judged at the end of the window.
	Status            coverage.Status `json:"status"`
	StatusSay         string          `json:"statusSay"`
	BehindHostSeconds *int            `json:"behindHostSeconds,omitempty"`
}

// opsCoverageData is the answer. recordId, state, truncated, retainedFrom, newest, lagSeconds, gaps, stale and dataTypes are the fields
// of mcp.BlackboxCoverageItem with the same names (state is the recorder's own word here, not an object). gaps (here the host_metrics
// gaps) and each data type's gaps are counted from the recording files by the Coverage window's rule (coverage.HoleLimit; events take the
// host's gaps, as coverage.JudgeWindow does), not as the MCP tool counts them from its stored summaries, so the two numbers can differ.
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
	// Retention is the block of mcp.BlackboxCoverageItem with the same names (BL-1005): the settings' days and size cap, the bytes held,
	// the oldest sample and which of the three limits how far back the recording goes.
	Retention *mcp.BlackboxRetention `json:"retention,omitempty"`
}

// opsCoverageTypes is the order of the data types in the answer.
var opsCoverageTypes = coverage.DetailTypes()

// opsTypeAcc is what one data type has shown so far in the window.
type opsTypeAcc struct {
	first, last time.Time
	seen        bool
	finished    bool
	rows        int
	gaps        *opsGapTracker
}

// finish closes the gap count at end, once: a second call does nothing.
func (a *opsTypeAcc) finish(end time.Time) {
	if a.finished {
		return
	}
	a.finished = true
	a.gaps.finish(end)
}

// touch notes a record of the type at t. Times must come in order for the gap count. A record that is not judged (a host sample whose
// host read was skipped) is counted and dated, but covers nothing: the Coverage window leaves it out of the holes too.
func (a *opsTypeAcc) touch(t time.Time, judged bool) {
	if !a.seen || t.Before(a.first) {
		a.first = t
	}
	if !a.seen || t.After(a.last) {
		a.last = t
	}
	a.seen = true
	a.rows++
	if judged {
		a.gaps.add(t)
	}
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
		`Reads the Blackbox recording FILES on this server (you never give a path) for the window --from to --to, and says, for each data type, whether it was recorded, whether rows were readable in this window (readable), the first and last record in the window (UTC), how many seconds ago the last one was (lagSeconds, from now), how many gaps there were (gaps, counted as the Coverage window counts them: a stretch with no record of the type longer than the window's hole limit, which is twice the recorder interval for host_metrics and processes and at least 5 minutes for iis_log, queue, redis and mongo, which are not written every round, and for services, which is written at every reading by default but whose collector can be set to read less often (host.services --every), so it gets the same 5 minutes after which the status column says Behind (host_config and paths are read once an hour, so their limit is 75 minutes); the stretches from the start of the window (also the part before the recording began) to the first record and from the last record to the end count too; a sample whose host read was slow or busy covers nothing for host_metrics, though rows, first and last still count it; processes are judged only by the process list the recorder writes every round, not by the selected-program figures (proc10, procIO) that come only on some rounds, so with the process list off processes is not recorded; events, written only when something happened, have the gaps of host_metrics whenever host_metrics was recorded in the window, even with no event, so events can read recorded false with gaps above 0; sql is at least 5 minutes too; the MCP tool blackbox_get_coverage counts its gaps from its stored summaries, so its numbers can differ), whether it is stale and whether the read was cut (truncated). The data types are host_metrics, processes, events, sql, iis_log (the IIS request log), queue, services, redis, mongo, host_config (server facts), paths (watched files) and extra_counters; all are always listed, each with rows (how many readings the window holds), and redis, mongo or iis_log with no record in the window says in reason why it may be off (a read that was cut short says so, because then a record may be hidden by the cut). sql is read from the SQL service's own sample files (only an administrator or SYSTEM may open them, as Salt runs the reader) when it wrote any in the window, joined with the SQL counters of the host samples; its gaps are stretches longer than the Coverage window's limit for sql (5 minutes, or twice the recorder interval when that is longer). When only host SQL counters exist and the SQL service wrote no rows, readable is false and say explains it. On every type, state (observed, no_incident, no_data, disabled, service_unavailable, insufficient_permissions, recorded_not_exposed or stale_or_failed), stateReason and say report the one shared state; setting names what is switched off (disabled) and missing the right that is missing (insufficient_permissions, never a secret). On sql, serviceState (not_installed, needs_grant, working, turned_off, stopped or unknown) and profile (standard, everything, deep or unknown) report the SQL service state and config profile. kinds[] breaks the sql entry down per SQL kind (for example blocking, qhash), every kind with its rows: observed, no_data, disabled (this server's SQL profile does not tick it, with the setting named) or the sql entry's own state when the service is down; when the recorder settings cannot be read no kind is called disabled, and its say tells that it may be switched off. A SQL file that cannot be read, or is damaged, is told in warnings; an hour with no SQL file is not.

host_metrics, processes and sql are stale when their newest record is more than 5 minutes old, or when there is none: nothing is not fresh; events, redis, mongo, iis_log, host_config and paths are sparse, so they are stale only when the host heartbeat (host_metrics) is stale. The answer also has retainedFrom (the oldest sample the recording still keeps), retention (keepDays and maxGB from the recorder settings, left out when they cannot be read; bytes held; earliest; targetFrom; limitedBy: age, size, recording-started or unknown), newest, the recorder state from its manifest, timeZone (UTC) and a recordId that names this one read (it holds the time of the read, so it differs on the next read). The field names are those of the MCP tool blackbox_get_coverage; the gap counts are not (see gaps above).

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
	// A pull record in this folder is not believed (BL-1185): this is always the folder this server records to, so a leftover record would
	// only make a stopped recorder look fresh.
	// The gaps are judged over the whole window, as coverage.JudgeWindow does: time before the recording began is missing, not skipped.
	_, end := opsGapBounds(rec.m, w, now)
	start := w.From
	accs := map[string]*opsTypeAcc{}
	touchJudged := func(kind string, t time.Time, judged bool) {
		a := accs[kind]
		if a == nil {
			// BL-1187: the Coverage window's hole limit (coverage.HoleLimit): twice the interval for a type written every round, at least 5
			// minutes for one that is not (sql, iis_log, queue, services, redis, mongo; services is the watched Windows services group the
			// recorder writes with the host sample, BL-1008, found here through coverage.SampleKinds like the others).
			gaps := newOpsGapTrackerLimit(rec.host, coverage.HoleLimit(kind, interval), start, false)
			a = &opsTypeAcc{gaps: gaps}
			accs[kind] = a
		}
		a.touch(t, judged)
	}
	touch := func(kind string, t time.Time) { touchJudged(kind, t, true) }
	failedKinds := map[string]bool{}
	// The newest thing the samples say about why a type has no record (BL-1177): the failure word of its server, and the recorder's own
	// list of what does not apply here.
	failure, failedAt := map[string]string{}, map[string]time.Time{}
	var absent []string
	opt := clioffline.WindowOptions{From: w.From, To: w.To, AddRead: b.AddRead}
	hostSamples := 0
	opt.Each = func(samples []blackbox.Sample) bool {
		for i := range samples {
			hostSamples++
			s := &samples[i]
			t := s.T.UTC()
			// Every sample is a host sample, the recorder's own tick; one whose host read was slow or busy covers nothing (BL-1187).
			touchJudged(mcp.BlackboxTypeHost, t, !s.HostSkipped())
			absent = s.Absent
			webStopped, webKnown := coverage.WebServiceState(s)
			for _, k := range opsCoverageTypes {
				if word := coverage.SampleFailure(k, s); word != "" {
					failure[k], failedAt[k] = word, t
				} else if webKnown && coverage.FedByWebService(k) {
					delete(failure, k)
					if webStopped {
						failure[k], failedAt[k] = coverage.FailureServiceStopped, t
					}
				}
			}
			kinds := map[string]bool{}
			for _, g := range clioffline.GroupsPresent(s) {
				// BL-1187: processes are judged only by the Coverage window's rule (coverage.SampleKinds, below): the process list the
				// recorder writes every round. The selected-program figures (proc10, procIO) come only on some rounds, so they are no
				// record of it, as in the window.
				if k := mcp.BlackboxTypeOfGroup(g); k != mcp.BlackboxTypeHost && k != mcp.BlackboxTypeProcesses {
					kinds[k] = true
				}
			}
			// BL-1187: the kinds the Coverage window reads from a sample (coverage.SampleKinds) count too. The host is counted above.
			for _, k := range coverage.SampleKinds(s) {
				if k != mcp.BlackboxTypeHost {
					kinds[k] = true
				}
			}
			// A Redis or MongoDB block that only says the server could not be read is no record of it.
			for _, k := range coverage.FailedKinds(s) {
				delete(kinds, k)
				failedKinds[k] = true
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
	sqlRowCount := 0
	var sqlRowsByKind map[string]int // nil when the SQL files were not read
	if !hostCut {
		sqlRowsByKind = map[string]int{}
		sqlSvc = &opsTypeAcc{gaps: newOpsGapTrackerLimit(rec.host, coverage.HoleLimit(mcp.BlackboxTypeSQL, interval), start, false)}
		var serr *clicore.Error
		sqlRead, serr = clioffline.ReadSQLWindow(ctx, rec.src, clioffline.SQLWindowOptions{From: w.From, To: w.To, AddRead: b.AddRead}, func(samples []blackbox.SQLSample) bool {
			for i := range samples {
				sqlRowCount++
				sqlSvc.touch(samples[i].T.UTC(), true)
			}
			return true
		})
		if serr != nil {
			return opsResult{}, serr
		}
		// Counted by the reader over every good line, so an optional check whose samples are not handed back still counts.
		maps.Copy(sqlRowsByKind, sqlRead.Report.Kinds)
		if !sqlSvc.seen {
			sqlSvc = nil
		}
	}
	b.Expired()
	caps := b.Hit()
	cutShort := len(caps) > 0 || wr.Stopped || wr.BytesCut || wr.Interrupted
	sqlCut := sqlRead.BytesCut || sqlRead.Interrupted || sqlRead.Stopped || sqlRead.Report.Limited || sqlRead.Report.Dropped > 0
	truncated := cutShort || sqlCut || wr.Report.Capped || wr.Report.Limited || len(wr.Report.Dropped) > 0
	sqlServiceState, sqlMissingGrant, _ := opsReadSQLServiceStatus(rec.dir, now)
	cfg := opsReadConfig()
	sqlProfile, sqlExtras, sqlChecksExplicit := opsSQLProfile(cfg)
	data := opsCoverageData{
		RecordID: mcp.BlackboxRecordID(rec.host, "coverage", now, ""), Host: rec.host, State: opsRecorderState(rec.m.State), Now: now,
		Window: opsWindowText(w), TimeZone: "UTC", IntervalSeconds: interval, StaleAfterSeconds: int(mcp.BlackboxStaleAfter / time.Second),
		DataTypes: []opsCoverageType{}, Warnings: opsReadWarnings(wr), Caps: caps, Truncated: truncated,
	}
	if rec.m.FirstSample != nil {
		data.RetainedFrom = opsUTCPtr(*rec.m.FirstSample)
	}
	held := int64(0)
	for _, fe := range rec.m.Files {
		held += fe.Bytes
	}
	facts := &mcp.BlackboxFacts{FirstSample: rec.m.FirstSample, Bytes: held}
	if cfg != nil {
		facts.KeepDays, facts.MaxGB = cfg.KeepDays, cfg.MaxGB
	}
	data.Retention = mcp.BlackboxRetentionOf(now, facts)
	// The host's gaps and last record are known before any type is judged (events take the host's gaps), whatever the order of the types.
	var hostLast *time.Time
	hostGaps := 0
	hostAcc := accs[mcp.BlackboxTypeHost]
	hostSeen := hostAcc != nil && hostAcc.seen
	if hostSeen {
		if !cutShort {
			hostAcc.finish(end)
		}
		hostGaps, hostLast = hostAcc.gaps.count, opsUTCPtr(hostAcc.last)
		data.Gaps = hostGaps
	}
	for _, kind := range opsCoverageTypes {
		a := accs[kind]
		sqlSvcSeen := kind == mcp.BlackboxTypeSQL && sqlSvc != nil && sqlSvc.seen
		var sqlNewest *time.Time // the SQL service's own newest row: a host SQL counter never stands in for it
		hostSQLOnly := kind == mcp.BlackboxTypeSQL && !sqlSvcSeen && a != nil && a.seen
		if kind == mcp.BlackboxTypeSQL && sqlSvc != nil {
			// sql is the SQL service's own samples when it wrote any in the window (its first and last record, its gaps), joined with the
			// SQL counters of the host samples for the first and last time.
			svcLast := sqlSvc.last
			sqlNewest = &svcLast
			if a != nil && a.seen {
				sqlSvc.first, sqlSvc.last = minTime(sqlSvc.first, a.first), maxTime(sqlSvc.last, a.last)
			}
			a = sqlSvc
		}
		ct := opsCoverageType{Type: kind, Truncated: truncated}
		if a != nil && a.seen {
			if !cutShort {
				a.finish(end)
			}
			ct.Recorded, ct.First, ct.Last, ct.Gaps = true, opsUTCPtr(a.first), opsUTCPtr(a.last), a.gaps.count
			ct.LagSeconds = opsLag(now, ct.Last)
			if data.Newest == nil || a.last.After(*data.Newest) {
				data.Newest = opsUTCPtr(a.last)
			}
		}
		if coverage.ClassOf(kind) == coverage.Sparse && hostSeen {
			// BL-1187: events are written only when something happened, so the time between two of them is no hole. Like the Coverage
			// window (coverage.JudgeWindow), they follow the host's minutes: their gaps are the host's whenever the host was recorded in
			// the window, also when no event was written.
			ct.Gaps = hostGaps
		}
		ct.Stale = mcp.BlackboxTypeStale(kind, ct.Last, hostLast, now)
		if kind == mcp.BlackboxTypeSQL {
			// sqlHost counters belong to the host sample, not the SQL service. When only sqlHost counters exist
			// and the SQL service wrote nothing in this window, recorded stays true for those host counters,
			// readable is false, state is never observed, and say explains that only host counters exist.
			age := int64(-1)
			if lag := opsLag(now, ct.Last); lag != nil {
				age = int64(*lag)
			}
			hostStale := mcp.BlackboxTypeStale(mcp.BlackboxTypeHost, hostLast, hostLast, now)
			out := coverage.SQLState(coverage.SQLStateInput{
				ServiceState:     sqlServiceState,
				MissingGrant:     sqlMissingGrant,
				Profile:          sqlProfile,
				Recorded:         ct.Recorded,
				Readable:         sqlSvcSeen,
				HostCountersOnly: hostSQLOnly,
				RowCount:         sqlRowCount,
				NewestAt:         sqlNewest,
				HostStale:        hostStale,
				SQLStale:         ct.Stale,
				AgeSeconds:       age,
				Truncated:        truncated,
				Locked:           sqlRead.Report.Locked,
				Now:              now,
				WindowEnd:        end,
			})
			ct.State = string(out.State)
			ct.StateReason = out.StateReason
			ct.Say = out.Say
			ct.ServiceState = out.ServiceState
			ct.Profile = out.Profile
			ct.Readable = out.Readable
			ct.Setting, ct.Missing, ct.Rows = out.Setting, out.Missing, sqlRowCount
			ct.Kinds = coverage.SQLKindStates(coverage.SQLKindInput{
				Recorded:       append(append([]string{}, coverage.StandardSQLKinds()...), sqlExtras...),
				Rows:           sqlRowsByKind,
				Service:        out.ServiceState,
				MissingGrant:   sqlMissingGrant,
				Cut:            cutShort || sqlCut,
				Locked:         sqlRead.Report.Locked,
				Profile:        out.Profile,
				Known:          cfg != nil,
				ChecksExplicit: sqlChecksExplicit,
				WindowEnd:      end,
				Now:            now,
			})
		} else {
			ct.Readable = ct.Recorded
		}
		if !ct.Recorded {
			ct.Reason = mcp.BlackboxTypeReason(kind, nil, truncated)
			if failedKinds[kind] {
				ct.Reason = mcp.BlackboxServerNotRead
			}
		}
		sqlWord := sqlVerdictOf(kind, sqlServiceState)
		if kind == mcp.BlackboxTypeSQL && sqlWord == "" && sqlRead.Report.Locked && ct.State == string(bbstate.StateInsufficientPermissions) {
			sqlWord = "not-reported" // locked sample files: the row cannot tell, it never says nothing was recorded
		}
		verdict := coverage.RowVerdict(coverage.Input{Type: kind, Last: ct.Last, Heartbeat: hostLast, Now: end, Truncated: truncated,
			SQLVerdict: sqlWord})
		ct.Status, ct.StatusSay, ct.BehindHostSeconds = verdict.Status, verdict.Say, verdict.BehindHostSeconds
		if kind != mcp.BlackboxTypeSQL {
			if a != nil {
				ct.Rows = a.rows
			}
			out := coverage.CollectionState(coverage.CollectionInput{Type: kind, Recorded: ct.Recorded, Rows: &ct.Rows, Newest: ct.Last, Status: ct.Status, LastSample: rec.m.LastSample,
				Failure: failure[kind], FailedAt: failedAt[kind], NotHere: coverage.NotHere(kind, absent), Config: cfg, Truncated: truncated, WindowEnd: end, Now: now})
			ct.State, ct.StateReason, ct.Say, ct.Setting, ct.Missing = string(out.State), out.StateReason, out.Say, out.Setting, out.Missing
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

// sqlVerdictOf is the SQL rights word the status of the sql row needs, from the SQL service state the reader found.
func sqlVerdictOf(kind, service string) string {
	if kind == mcp.BlackboxTypeSQL && service == coverage.ServiceNeedsGrant {
		return "needs-grant"
	}
	return ""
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

// opsReadConfig reads the recorder's settings file, or nil when it is not there or cannot be read: then nothing can be called disabled,
// because a default would be a guess, not a reading (BL-1173).
func opsReadConfig() *blackbox.Config {
	p := opsConfigPath()
	if p == "" {
		return nil
	}
	if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() {
		return nil
	}
	cfg, err := blackbox.LoadConfigForRead(p)
	if err != nil {
		return nil
	}
	return &cfg
}

// opsSQLProfile is the sql.profile word and the effective SQL extras (Config.SQLEffectiveExtras) of the settings.
func opsSQLProfile(cfg *blackbox.Config) (profile string, extras []string, checksExplicit bool) {
	if cfg == nil {
		return coverage.ProfileUnknown, nil, false
	}
	return coverage.NormalizeProfile(cfg.SQLProfileName()), cfg.SQLRecordedOptionalKinds(), cfg.SQL != nil && cfg.SQL.Checks != nil
}

// opsReadSQLServiceStatus derives the closed serviceState from the SQL status files
// (public sql-status.json or sql/status.json via ReadSQLStatusFacts).
// A missing file and a missing SQL folder = not_installed only when neither was ever set up;
// otherwise an unreadable, corrupt, or stale file yields unknown (never overclaiming not_installed).
func opsReadSQLServiceStatus(folder string, now time.Time) (serviceState, missingGrant string, lastOK *time.Time) {
	if folder == "" {
		return coverage.ServiceUnknown, "", nil
	}
	if pub, ok := blackbox.ReadSQLPublic(folder, now); ok {
		if pub.SignIn == blackbox.SQLSignInNone {
			return coverage.ServiceNotInstalled, "", nil
		}
		return opsMapSQLStatus(blackbox.SQLStatus{
			Enabled:  pub.State == "on" || pub.State == "backing-off",
			State:    pub.State,
			LastOK:   pub.LastOK,
			Failures: pub.Failures,
			Reason:   pub.Reason,
			Code:     pub.Code,
			FailedAt: pub.FailedAt,
			Note:     pub.Note,
		})
	}
	st, _ := blackbox.ReadSQLStatusFacts(folder, now)
	if st.State != "off" {
		return opsMapSQLStatus(st)
	}
	// ReadSQLStatus returns State "off" when sql/status.json is missing, unreadable, corrupt, or stale.
	// Absent files do not say the service is not installed (an older recorder or a folder copied without them looks the same), so the
	// answer is unknown; only the service's own status file saying "none" (no sign-in) is not_installed.
	return coverage.ServiceUnknown, "", nil
}

func opsMapSQLStatus(st blackbox.SQLStatus) (serviceState, missingGrant string, lastOK *time.Time) {
	if st.LastOK != nil && !st.LastOK.IsZero() {
		u := st.LastOK.UTC()
		lastOK = &u
	}
	grant := func() string {
		if bbsql.ValidCode(st.Code) && st.Code != "" {
			return st.Code
		}
		if bbsql.ValidReason(st.Reason) && st.Reason != "" {
			return st.Reason
		}
		return "sql_grant"
	}
	switch st.State {
	case "on":
		if lastOK == nil {
			return coverage.ServiceUnknown, "", nil // MCP needs a last success for "ready" too: no success time, no claim of working
		}
		return coverage.ServiceWorking, "", lastOK
	case "backing-off":
		if st.Code == bbsql.CodeTooManyRights || st.Code == bbsql.CodePermission || st.Code == bbsql.CodeLoginFailed ||
			st.Reason == bbsql.ReasonLogin || st.Reason == bbsql.ReasonRights {
			return coverage.ServiceNeedsGrant, grant(), lastOK
		}
		return coverage.ServiceStopped, "", lastOK
	case "denied":
		return coverage.ServiceNeedsGrant, grant(), lastOK
	case "auto-off", "off":
		return coverage.ServiceTurnedOff, "", lastOK
	default:
		return coverage.ServiceUnknown, "", lastOK
	}
}
