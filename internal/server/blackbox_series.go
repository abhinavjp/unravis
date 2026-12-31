package server

import (
	"encoding/json"
	"iter"
	"maps"
	"math"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"api-audit-explorer/internal/bbrank"
	"api-audit-explorer/internal/bbrows"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
	"api-audit-explorer/internal/blackbox/figures"
	"api-audit-explorer/internal/blackboxwords"
	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/clioffline"
)

// The charts view reads what a Blackbox recorded and answers it as downsampled
// series, one per measurement. Nothing is collected here and nothing is written:
// the samples come from the same reader as the host reading. Every numeric value
// of every group is charted by walking the sample itself, so a measurement the
// recorder adds later shows up without a change here. A value that was not read
// is absent (never 0), so a chart line breaks where the recorder had no reading.

const (
	bbSeriesDefaultPoints = 240
	bbSeriesMaxPoints     = 600
	bbSeriesMaxProcs      = 8
	bbSeriesMaxEventIDs   = 20
	bbSeriesMaxDumps      = 50
	// bbSeriesMaxProcStarts bounds the names of started processes the answer lists (research C20).
	bbSeriesMaxProcStarts = 20
	// bbSeriesMaxUnread bounds the parts named as unread per group.
	bbSeriesMaxUnread = 16
	bbSeriesMaxKeys   = 400
)

// bbSeriesGroups are the groups a sample can carry, in the order they are shown.
var bbSeriesGroups = []string{"http", "iis", "iisLog", "httpErr", "iisSites", "netCore", "redisLog", "mongoLog", "saltLog", "diskCpu", "sqlHost", "clr", "proc10", "procIO", "events", "tcp", "aspnet", "memPressure", "vm", "services", "dumps", "volumes", "extraCounters", "redis", "mongo", "mongoOps"}

// BlackboxSeriesGroups lists the groups the chart series route can draw, a copy of bbSeriesGroups. Exported for
// internal/blackbox/matrix, which checks every collection against this door's own list.
func BlackboxSeriesGroups() []string { return append([]string(nil), bbSeriesGroups...) }

var bbSeriesLabels = map[string]string{
	"procStarts":                        "Processes that started since the previous process read (one that starts and ends between two reads is not seen)",
	"procExits":                         "Processes that ended since the previous process read",
	"http.applicationQueueRequests":     "Requests waiting in ASP.NET application queues; 0 is normal in Integrated pipeline mode (Requests In Application Queue)",
	"http.blockedAsyncIORequests":       "IIS requests currently blocked by bandwidth limits (Current Blocked Async I/O Requests)",
	"http.blockedAsyncIORequestsPerSec": "IIS requests blocked by bandwidth limits per second (Total Blocked Async I/O Requests)",
	"diskCpu.total.readMs":              "All disks together: average time to read, in milliseconds; the figure Perfmon shows as _Total (Avg. Disk sec/Read)",
	"diskCpu.total.writeMs":             "All disks together: average time to write, in milliseconds; the figure Perfmon shows as _Total (Avg. Disk sec/Write)",
	// PK-COUNTERS: host totals from the GetPerformanceInfo read, the busiest single processor, page file peak and clock sync.
	"memCommitLimit":                     "Commit limit: memory the PC can promise to programs before the page file must grow (Commit Limit)",
	"memCommitPct":                       "Committed memory as a percent of the commit limit; near 100 programs fail to get memory (% Committed Bytes In Use)",
	"sysHandles":                         "Open handles, whole machine (Handle Count, all processes)",
	"sysProcesses":                       "Processes running (Processes)",
	"sysThreads":                         "Threads, whole machine (Threads)",
	"diskCpu.cpu.maxCorePct":             "Busiest single processor: highest % Processor Time of any one core; high while the total is low means one core is the bottleneck",
	"diskCpu.cpu.maxCoreDpcPct":          "Busiest single processor for driver work: highest % DPC Time of any one core",
	"diskCpu.cpu.maxCoreInterruptPct":    "Busiest single processor for hardware interrupts: highest % Interrupt Time of any one core",
	"memPressure.pageFileUsagePeakPct":   "Page file used, highest since start (% Usage Peak)",
	"memPressure.timeSync.offsetUs":      "Clock offset from its time source, microseconds, no sign (Windows Time Service: Computed Time Offset)",
	"memPressure.timeSync.freqAdjustPpb": "Clock speed correction, parts per billion, no sign (Windows Time Service: Clock Frequency Adjustment (PPB))",
	"memPressure.timeSync.roundtripUs":   "Time to reach the time server and back, microseconds (Windows Time Service: NTP Roundtrip Delay)",
	"diskCpu.cpu.perfPct":                "Processor speed as a percent of its normal speed; under 100 means it ran slower than normal (power saving or heat), over 100 means it boosted (% Processor Performance)",
}

type bbSeriesBody struct {
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	Points int       `json:"points"`
	// Width is the chart width in pixels (BL-430, optional). With it the answer
	// holds at most min(Width, bbSeriesMaxPoints) buckets: at most four values
	// per pixel once first and last are asked for (Shape "m4"). Without it the
	// answer is cut to Points, as before.
	Width int `json:"width"`
	// Rows asks for the row lists of the recorder (Redis slow commands and latency spikes, MongoDB operations) in the answer (GAP-06). The
	// screen never sets it, so its answer is the same as before.
	Rows bool `json:"rows,omitempty"`
	// SQLGroups asks for the lines of the SQL extras (memory, pressure, pools, availability queues, performance counters) by their
	// sub-selector: sqlDmv.memory, sqlDmv.pressure and so on (blackbox.SQLExtraSelectors). The screen never sets it, so its answer is the
	// same as before; the command line, the AI tools and Code mode do (GAP-10). With Rank it may also name sqlDmv, sqlDmv.health and
	// sqlDmv.qhash, whose lines are always drawn: the figures of the SQL groups named here join the ranked lists (BL-1012).
	SQLGroups []string `json:"sqlGroups,omitempty"`
	// SQLChecks asks for the five SQL Server cards in sql.checks (blackbox.SQLCheckCards): the latest reading of each check and what it
	// means, or why there is none. It adds no line to the answer.
	SQLChecks bool `json:"sqlChecks,omitempty"`
	// Shape is "" (the points are [t, avg, lo, hi]) or "m4" (the points are
	// [t, avg, lo, hi, first, last]).
	Shape string `json:"shape"`
	// ViewLines keeps only the lines the What happened and Latest compared views read, and no programs, so the JSON answer of a busy
	// server stays inside the reply limit (BL-1067). The screen never sets it.
	ViewLines bool `json:"viewLines,omitempty"`
	// Resolution is read by blackbox.ParseResolution (BL-1009, decision D-2 C): "" or "raw" (every reading: the answer as
	// before), "auto" (the per-minute summaries for a window over 2 hours, every reading otherwise), or a whole number of
	// minutes 1 to 60 ("minute" is 1): the lines come from the recorder's per-minute summaries (blackbox_series_minute.go).
	// The screen never sets it.
	Resolution string `json:"resolution,omitempty"`
	// Rank asks for the ranked part of the answer (BL-1012, blackbox_series_rank.go). CompareFrom and CompareTo name the time that counts
	// as normal for it; without them it is the same length of time just before the window. The screen never sets them.
	Rank        bool      `json:"rank,omitempty"`
	CompareFrom time.Time `json:"compareFrom,omitzero"`
	CompareTo   time.Time `json:"compareTo,omitzero"`
	// StoredOnly goes with a summary answer (BL-1009 P-18, blackbox_series_minute.go): the quick first answer of the charts.
	StoredOnly bool `json:"storedOnly,omitempty"`
}

// bbSeriesPoint is [bucket start in ms, average, lowest, highest].
type bbSeriesPoint [4]float64

// bbSeriesPointM4 is [bucket start in ms, average, lowest, highest, first, last]:
// the lowest and highest are the whole bucket's, the first and last are by time.
type bbSeriesPointM4 [6]float64

type bbSeriesPointRef struct {
	N int `json:"n"`
}

type bbSeriesLine struct {
	Key    string          `json:"key"`   // for example "memCommit" or "sqlHost.SQLEXPRESS.batchRequestsPerSec"
	Group  string          `json:"group"` // "host" for the core measurements, else the group name
	Label  string          `json:"label"`
	Unit   string          `json:"unit"` // "pct", "bytes", "bytesPerSec", "us", "ms", "sec", "perSec", "count"
	Points []bbSeriesPoint `json:"points"`
	// M4, when set (Shape "m4"), is what the answer carries as "points" instead.
	M4     []bbSeriesPointM4 `json:"-"`
	Binary bool              `json:"-"`
}

func (l bbSeriesLine) MarshalJSON() ([]byte, error) {
	type plain bbSeriesLine
	if l.Binary {
		n := len(l.Points) + len(l.M4)
		return json.Marshal(struct {
			plain
			Points bbSeriesPointRef `json:"points"`
		}{plain(l), bbSeriesPointRef{N: n}})
	}
	if l.M4 == nil {
		return json.Marshal(plain(l))
	}
	return json.Marshal(struct {
		plain
		Points []bbSeriesPointM4 `json:"points"`
	}{plain(l), l.M4})
}

type bbSeriesGroupCover struct {
	Group   string `json:"group"`
	Read    int    `json:"read"`    // samples that carried a reading
	Missing int    `json:"missing"` // samples that said it could not be read
	Slow    int    `json:"slow"`    // skipped by the light budget
	Busy    int    `json:"busy"`    // previous reading still running
	// Partial counts samples whose reading covered only part of what it sums
	// (a flag in bbPartialFlags was set: some network adapters unreadable or over the cap; BL-138).
	Partial int `json:"partial"`
	// Unread names the parts of the group that could not be read while the rest were (a SQL Server instance).
	Unread []string `json:"unread,omitempty"`
	// Unreadable counts the rows and names of the group that a reader drops because they fail the group's own rule (a services
	// row whose name fails the safe-name rule): they are counted, never shown.
	Unreadable int `json:"unreadable,omitempty"`
	// Absent counts the samples whose absent list names the group: the recorder said it does not apply on this server (no
	// watched Windows service installed, no IIS), so it was not tried, not tried and failed (BL-1230, BL-1008f). A recording
	// written before that list existed never says so, and a quiet group there stays "not recorded".
	Absent int `json:"absent,omitempty"`
}

// bbSeriesTargetState is one selected app pool or service that had no single live process in some samples of the window:
// the recorder's fixed word, in how many samples, and the first and last of those times.
type bbSeriesTargetState struct {
	Kind    string    `json:"kind"`
	Name    string    `json:"name"`
	State   string    `json:"state"`
	Samples int       `json:"samples"`
	First   time.Time `json:"first"`
	Last    time.Time `json:"last"`
}

// bbSeriesProcStart is one image name of a started process over the window: in how many samples it was named as started
// since the previous read, and the first and last of those sample times. A process that started and ended between two
// reads is never seen; a sample lists at most blackbox.MaxProcStartNames distinct names.
type bbSeriesProcStart struct {
	Name    string    `json:"name"`
	Samples int       `json:"samples"`
	First   time.Time `json:"first"`
	Last    time.Time `json:"last"`
}

type bbSeriesProc struct {
	Name   string          `json:"name"`
	PeakCP float64         `json:"peakCpuPct"`
	CPU    []bbSeriesPoint `json:"cpu"`
	WS     []bbSeriesPoint `json:"workingSet"`
	Priv   []bbSeriesPoint `json:"privateBytes"`
	// With Shape "m4" these (M4On set) are answered as cpu, workingSet and privateBytes instead.
	M4On                bool              `json:"-"`
	M4CPU, M4WS, M4Priv []bbSeriesPointM4 `json:"-"`
	Binary              bool              `json:"-"`
}

func (p bbSeriesProc) MarshalJSON() ([]byte, error) {
	type plain bbSeriesProc
	if p.Binary {
		return json.Marshal(struct {
			plain
			CPU  bbSeriesPointRef `json:"cpu"`
			WS   bbSeriesPointRef `json:"workingSet"`
			Priv bbSeriesPointRef `json:"privateBytes"`
		}{plain(p), bbSeriesPointRef{N: len(p.CPU) + len(p.M4CPU)}, bbSeriesPointRef{N: len(p.WS) + len(p.M4WS)}, bbSeriesPointRef{N: len(p.Priv) + len(p.M4Priv)}})
	}
	if !p.M4On {
		return json.Marshal(plain(p))
	}
	return json.Marshal(struct {
		plain
		CPU  []bbSeriesPointM4 `json:"cpu"`
		WS   []bbSeriesPointM4 `json:"workingSet"`
		Priv []bbSeriesPointM4 `json:"privateBytes"`
	}{plain(p), p.M4CPU, p.M4WS, p.M4Priv})
}

// bbEventKey identifies one event count: channel, event id, level and provider code (0 when merged across providers).
type bbEventKey struct {
	ch, lvl, prov uint8
	id            uint32
}

type bbSeriesEventID struct {
	Channel uint8 `json:"channel"`
	// Provider is the recorder's fixed provider code (absent: not recorded, an older recording; 254 unlisted source, 255 name
	// not read); ProviderName and Meaning are looked up from the fixed table in internal/blackbox, never text from the host.
	Provider     uint8  `json:"provider,omitempty"`
	ProviderName string `json:"providerName,omitempty"`
	// ProviderPlain is the everyday word for the source ("Storage driver"), for the sources the fixed table has one for;
	// ProviderLabel says "unlisted source" or "source not read" for the two codes without a name (BL-1141).
	ProviderPlain string `json:"providerPlain,omitempty"`
	ProviderLabel string `json:"providerLabel,omitempty"`
	Meaning       string `json:"meaning,omitempty"`
	EventID       uint32 `json:"eventId"`
	Level         uint8  `json:"level"`
	Count         uint32 `json:"count"`
	// FirstAt and LastAt are the earliest and the latest time the recorder gave for this row in the window. The recorder writes
	// one count a round with the time of the newest record it counted, so FirstAt is exact to one round, not to the second.
	// Absent when the recording holds no time for the row.
	FirstAt *time.Time `json:"firstAt,omitempty"`
	LastAt  *time.Time `json:"lastAt,omitempty"`
}

// bbEventTally is the count of one event row and the first and last time it was seen, kept in the pass that counts it.
type bbEventTally struct {
	n           uint32
	first, last time.Time
}

func (a *bbEventTally) add(n uint32, first, last time.Time) {
	a.n += n
	if !first.IsZero() && (a.first.IsZero() || first.Before(a.first)) {
		a.first = first
	}
	if last.After(a.last) {
		a.last = last
	}
}

// row fills the count and the times of an answer row.
func (a *bbEventTally) row(r bbSeriesEventID) bbSeriesEventID {
	r.Count = a.n
	if !a.first.IsZero() {
		first, last := a.first.UTC(), a.last.UTC()
		r.FirstAt, r.LastAt = &first, &last
	}
	return r
}

type bbSeriesDump struct {
	Name   string    `json:"name"`
	Size   int64     `json:"size"`
	MTime  time.Time `json:"mtime"`
	Target string    `json:"target,omitempty"`
}

type bbSeriesGap struct {
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	Seconds int       `json:"seconds"`
	Cause   string    `json:"cause"`
}

type bbSeriesMarker struct {
	T      time.Time `json:"t"`
	Kind   string    `json:"kind"`
	Detail string    `json:"detail,omitempty"`
}

type bbSeriesAnswer struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	// CoveredFrom is the time from which the answer read everything saved: later than Start when one read could not hold the whole
	// range (ask again with the same start and end = coveredFrom for the rest). OldestSaved is the oldest reading the recording
	// still holds, and KeepDays the recorder's days-to-keep setting (absent when the source does not report it).
	CoveredFrom     *time.Time           `json:"coveredFrom,omitempty"`
	OldestSaved     *time.Time           `json:"oldestSaved,omitempty"`
	KeepDays        int                  `json:"keepDays,omitempty"`
	BucketSeconds   int                  `json:"bucketSeconds"`
	IntervalSeconds int                  `json:"intervalSeconds"`
	Samples         int                  `json:"samples"`
	First           *time.Time           `json:"first,omitempty"`
	Last            *time.Time           `json:"last,omitempty"`
	Lines           []bbSeriesLine       `json:"lines"`
	Groups          []bbSeriesGroupCover `json:"groups"`
	Processes       []bbSeriesProc       `json:"processes"`
	// ProcessStarts are the image names the recorder saw start in the window (Sample.ProcStartNames), most often first.
	ProcessStarts []bbSeriesProcStart `json:"processStarts,omitempty"`
	// TargetStates are the selected targets with no figures in part of the window (Sample.TargetStates).
	TargetStates []bbSeriesTargetState `json:"targetStates,omitempty"`
	// EventIDs has one row per channel, event id and level, with no provider (the web table keys on those three). EventProviders has the
	// same counts split by the recorder's provider code, for the CLI and MCP readers.
	EventIDs       []bbSeriesEventID `json:"eventIds"`
	EventProviders []bbSeriesEventID `json:"eventProviders"`
	Dumps          []bbSeriesDump    `json:"dumps"`
	Gaps           []bbSeriesGap     `json:"gaps"`
	// HostBreaks are the runs of samples whose host read was slow: each runs from the last host reading to the next one. The host
	// lines (CPU, memory, disk, network) must break across them, while the group lines, which were read, carry on.
	HostBreaks []bbSeriesGap      `json:"hostBreaks,omitempty"`
	Markers    []bbSeriesMarker   `json:"markers"`
	Read       bbReadSummary      `json:"read"`
	State      blackbox.StateInfo `json:"state"`
	Truncated  bool               `json:"truncated,omitempty"` // more measurements than the answer carries
	// Dropped says, per group, how many lines the line budget left out (R-02): the host and machine-total lines are kept
	// first, so these are per-instance or per-pool lines. Absent when nothing was left out.
	Dropped []bbSeriesDropped `json:"droppedLines,omitempty"`
	// NotRead lists the data types (redis, mongo) whose only samples in the window say the server could not be read (BL-1173).
	NotRead []string `json:"notRead,omitempty"`
	// NotHere lists the data types the newest sample says do not apply on this server, for example no IIS (BL-1173).
	NotHere []string `json:"notHere,omitempty"`
	// SQL says what the SQL service's part of the answer rests on (absent when it was not asked for).
	SQL *bbSeriesSQL `json:"sql,omitempty"`
	// Rows are the Redis slow commands, Redis latency spikes and MongoDB operations of the window (blackbox_rows.go): only when asked for.
	Rows *bbRowsAnswer `json:"rows,omitempty"`
	// ServiceChanges are the changes of the watched Windows services in the window, oldest first, at most 100 (the newest), with
	// ServiceChangesTruncated set when more were seen; ServiceNotes the names the newest services block says were not found or
	// left out (blackbox_series_services.go, BL-1008).
	ServiceChanges          []bbServiceChange `json:"serviceChanges,omitempty"`
	ServiceChangesTruncated bool              `json:"serviceChangesTruncated,omitempty"`
	ServiceNotes            *bbServiceNotes   `json:"serviceNotes,omitempty"`
	// Resolution, ResolutionMinutes and Summary are set only by a minute-resolution answer (BL-1009, blackbox_series_minute.go).
	// ResolutionMinutes is the step that was used: the asked number, or more when the asked points did not fit the window.
	Resolution        string           `json:"resolution,omitempty"`
	ResolutionMinutes int              `json:"resolutionMinutes,omitempty"`
	Summary           *bbSeriesSummary `json:"summary,omitempty"`
	// Ranked says which figures changed first and which changed most: only when asked for (BL-1012).
	Ranked *bbrank.Ranked `json:"ranked,omitempty"`
}

// bbAcc is the sum, lowest, highest and count of one bucket of one measurement.
type bbAcc struct {
	sum, lo, hi float64
	n           int
}

func (a *bbAcc) add(v float64) {
	if a.n == 0 {
		a.lo, a.hi = v, v
	} else {
		a.lo, a.hi = math.Min(a.lo, v), math.Max(a.hi, v)
	}
	a.sum += v
	a.n++
}

// bbBuckets collects values per key and time bucket. With m4 set it also keeps
// the first and last value of every bucket by time (BL-430), in edges, so the
// default answer pays nothing for them.
type bbBuckets struct {
	// poolSpell is the one spelling of each app pool (lower-cased name -> first spelling seen in the window, a queue row's
	// first), so a pool is one set of http.<pool> lines across the whole series (review R-19).
	poolSpell map[string]string
	start     time.Time
	width     time.Duration
	n         int
	byKey     map[string][]bbAcc
	maxKey    int
	over      bool
	m4        bool
	edges     map[string][]casestore.M4Edges
	// ranked: the budget keeps the best-ranked keys (blackbox_series_cap.go) instead of the first ones seen. Only the
	// group series uses it; the process and IIS log buckets are filled in a fixed order already.
	ranked  bool
	ranks   bbRankHeap
	dropped map[string]bool
	// sums are the keys whose bucket value is the SUM of what was added, not the average: counts of log entries, where
	// two entries in one bucket are 2, not 1 (review R-03). Their lowest and highest are that sum too.
	sums map[string]bool
}

// addSum adds v to the bucket of t on a key whose buckets are summed (see sums).
func (b *bbBuckets) addSum(key string, t time.Time, v float64) {
	if b.sums == nil {
		b.sums = map[string]bool{}
	}
	b.sums[key] = true
	b.add(key, t, v)
}

func (b *bbBuckets) add(key string, t time.Time, v float64) {
	b.addTier(key, bbKeyTier(key, false), t, v)
}

func (b *bbBuckets) addTier(key string, tier int, t time.Time, v float64) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return
	}
	i := int(t.Sub(b.start) / b.width)
	if i < 0 || i >= b.n {
		return
	}
	row, ok := b.byKey[key]
	if !ok {
		if b.ranked {
			if !b.admit(bbKeyRank{tier: tier, key: key}) {
				return
			}
		} else if len(b.byKey) >= b.maxKey {
			b.over = true
			return
		}
		row = make([]bbAcc, b.n)
		b.byKey[key] = row
		if b.m4 {
			b.edges[key] = make([]casestore.M4Edges, b.n)
		}
	}
	row[i].add(v)
	if b.m4 {
		b.edges[key][i].Add(t.UnixNano(), v)
	}
}

func (b *bbBuckets) points(key string) []bbSeriesPoint {
	row := b.byKey[key]
	out := make([]bbSeriesPoint, 0, len(row))
	for i, a := range row {
		if a.n == 0 {
			continue
		}
		if b.sums[key] {
			out = append(out, bbSeriesPoint{float64(b.start.Add(time.Duration(i) * b.width).UnixMilli()), a.sum, a.sum, a.sum})
			continue
		}
		out = append(out, bbSeriesPoint{float64(b.start.Add(time.Duration(i) * b.width).UnixMilli()), a.sum / float64(a.n), a.lo, a.hi})
	}
	return out
}

// pointsM4 is points with the first and last value of each bucket added.
func (b *bbBuckets) pointsM4(key string) []bbSeriesPointM4 {
	row, edges := b.byKey[key], b.edges[key]
	out := make([]bbSeriesPointM4, 0, len(row))
	for i, a := range row {
		if a.n == 0 {
			continue
		}
		if b.sums[key] {
			out = append(out, bbSeriesPointM4{float64(b.start.Add(time.Duration(i) * b.width).UnixMilli()), a.sum, a.sum, a.sum, a.sum, a.sum})
			continue
		}
		out = append(out, bbSeriesPointM4{float64(b.start.Add(time.Duration(i) * b.width).UnixMilli()), a.sum / float64(a.n), a.lo, a.hi, edges[i].First, edges[i].Last})
	}
	return out
}

var bbNameFields = []string{"pool", "instance", "target", "name"}

var bbTCPStateNames = map[int]string{1: "closed", 2: "listen", 3: "syn-sent", 4: "syn-received", 5: "established", 6: "fin-wait-1", 7: "fin-wait-2", 8: "close-wait", 9: "closing", 10: "last-ack", 11: "time-wait", 12: "delete-tcb"}

// bbSeriesSkip are fields that are not measurements: identities, flags and the
// parts that have their own place in the answer.
var bbSeriesSkip = map[string]bool{"v": true, "run": true, "seq": true, "t": true, "procs": true, "logs": true, "missing": true, "targetStates": true, "events": true, "dumps": true, "pid": true, "startTicks": true, "start": true, "channel": true, "eventId": true, "level": true,
	// Counts of what a sum covered, not measurements (BL-146).
	"outboundQueueInterfaces": true, "discardedInterfaces": true, "outErrorsInterfaces": true,
	// IIS site names and overflow count are queue label metadata (BL-1045).
	"sites": true, "sitesMore": true,
	// Sites left out of the per-site counters.
	"rowsMore": true,
	// Started process names have their own list (processStarts); the count of names left out is not a measurement.
	"procStartNames": true, "procStartNamesMore": true}

// walk adds every numeric value under v to the buckets. Lists of named things
// (pools, instances, targets, disks) are keyed by their name; TCP states by the
// state's name.
func (b *bbBuckets) walk(prefix string, t time.Time, v any) { b.walkEntity(prefix, t, v, false) }

// walkEntity is walk; entity says the values are under a named list item (a pool, an instance), which ranks them below the
// machine totals when the line budget is full.
func (b *bbBuckets) walkEntity(prefix string, t time.Time, v any, entity bool) {
	switch x := v.(type) {
	case float64:
		b.addTier(prefix, bbKeyTier(prefix, entity), t, x)
	case map[string]any:
		if prefix == "iis" {
			x = bbSumIISWorkers(x)
		}
		if prefix == "http" {
			if b.poolSpell == nil {
				b.poolSpell = map[string]string{}
			}
			x = bbFoldHTTPPoolNames(x, b.poolSpell)
		}
		for k, child := range x {
			if bbSeriesSkip[k] {
				continue
			}
			if _, isList := child.([]any); isList && k != "states" && k != bbVolumesGroup {
				// A list of named things: the name is the key, the list's own word is dropped.
				b.walkEntity(prefix, t, child, entity)
				continue
			}
			b.walkEntity(bbJoin(prefix, k), t, child, entity)
		}
	case []any:
		for _, item := range x {
			obj, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if prefix == bbVolumesGroup {
				// The free space of a fixed volume, keyed by its drive letter (GAP-18, BL-1056): volumes.C.p is the free percent,
				// volumes.C.f the free bytes. The letter is written by the monitored host, so it must be one letter and nothing else.
				d, _ := obj["d"].(string)
				if len(d) != 1 || (d[0] < 'A' || d[0] > 'Z' && d[0] < 'a' || d[0] > 'z') {
					continue
				}
				letter := strings.ToUpper(d)
				for _, k := range []string{"p", "f"} {
					if v, ok := obj[k].(float64); ok {
						b.add(bbJoin(bbJoin(prefix, letter), k), t, v)
					}
				}
				continue
			}
			name := ""
			for _, f := range bbNameFields {
				if s, ok := obj[f].(string); ok && s != "" {
					name = s
					break
				}
			}
			if name == "" {
				if st, ok := obj["state"].(float64); ok {
					n := bbTCPStateNames[int(st)]
					if n == "" {
						n = "state-" + strconv.Itoa(int(st))
					}
					if c, ok := obj["count"].(float64); ok {
						key := bbJoin(prefix, n)
						b.addTier(key, bbKeyTier(key, entity), t, c)
					}
				}
				continue
			}
			for k, child := range obj {
				if k == "pool" || k == "instance" || k == "target" || k == "name" || bbSeriesSkip[k] {
					continue
				}
				b.walkEntity(bbJoin(bbJoin(prefix, name), k), t, child, true)
			}
		}
	}
}

// bbFoldHTTPPoolNames gives each HTTP.sys queue row (http.queues) and APP_POOL_WAS row (http.pools) one spelling per pool
// name compared without letter case, so one pool is one set of http.<pool> lines (review R-19). The two counter objects name
// the same pool and Windows compares pool names without regard to case; which spelling each object reports is not verified.
// spell carries the spellings across the samples of one series: the first seen wins, and a sample's queue rows are read
// before its pool rows. The input is not changed: a list is copied when a row is renamed.
func bbFoldHTTPPoolNames(x map[string]any, spell map[string]string) map[string]any {
	var y map[string]any
	for _, key := range []string{"queues", "pools"} {
		rows, _ := x[key].([]any)
		for _, r := range rows {
			if o, ok := r.(map[string]any); ok {
				if n, ok := o["pool"].(string); ok && n != "" {
					if _, seen := spell[strings.ToLower(n)]; !seen {
						spell[strings.ToLower(n)] = n
					}
				}
			}
		}
	}
	for _, key := range []string{"queues", "pools"} {
		rows, _ := x[key].([]any)
		var out []any
		for i, r := range rows {
			o, ok := r.(map[string]any)
			if !ok {
				continue
			}
			n, _ := o["pool"].(string)
			want, has := spell[strings.ToLower(n)]
			if n == "" || !has || want == n {
				continue
			}
			if out == nil {
				out = slices.Clone(rows)
			}
			c := maps.Clone(o)
			c["pool"] = want
			out[i] = c
		}
		if out != nil {
			if y == nil {
				y = maps.Clone(x)
			}
			y[key] = out
		}
	}
	if y == nil {
		return x
	}
	return y
}

// bbSumIISWorkers gives one iis row per pool in one sample: with several workers (web garden, overlapped recycle) the
// running requests and busy threads are summed and the ping time is the slowest, never an average. The input is not
// changed.
func bbSumIISWorkers(x map[string]any) map[string]any {
	rows, _ := x["workers"].([]any)
	byPool := map[string]map[string]any{}
	var out []any
	for _, r := range rows {
		o, ok := r.(map[string]any)
		if !ok {
			continue
		}
		name, _ := o["pool"].(string)
		into, seen := byPool[strings.ToLower(name)]
		if !seen {
			into = maps.Clone(o)
			byPool[strings.ToLower(name)] = into
			out = append(out, into)
			continue
		}
		for _, f := range []string{"activeRequests", "activeThreads", "pingLatencyMs"} {
			v, ok := o[f].(float64)
			if !ok {
				continue
			}
			was, had := into[f].(float64)
			switch {
			case !had:
				into[f] = v
			case f == "pingLatencyMs":
				into[f] = max(was, v)
			default:
				into[f] = was + v
			}
		}
	}
	if len(out) == len(rows) {
		return x
	}
	y := maps.Clone(x)
	y["workers"] = out
	return y
}

// bbPartialFlags are the flags that say a sum covered only some of what it adds up. Other "truncated" flags
// (delayed events, a long dump list) do not make a total low, so they are not listed.
var bbPartialFlags = map[string]bool{"outboundQueuePartial": true, "discardedPartial": true, "outErrorsPartial": true}

// bbPartial is true when any of bbPartialFlags is set anywhere under v.
func bbPartial(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if b, ok := child.(bool); ok && b && bbPartialFlags[k] {
				return true
			}
			if bbPartial(child) {
				return true
			}
		}
	case []any:
		for _, item := range x {
			if bbPartial(item) {
				return true
			}
		}
	}
	return false
}

func bbJoin(a, b string) string {
	if a == "" {
		return b
	}
	return a + "." + b
}

// bbQueueSites is the sites part of a pool's queue size label (BL-1045): ", used by site X", ", used by sites A and B" or
// ", used by sites A, B and 3 more". The charts screen reads it back from the end of the label (web/src/lib/blackboxHttpPools.ts).
func bbQueueSites(q blackbox.HTTPQueue) string {
	if q.SitesMore > 0 {
		return ", used by sites " + strings.Join(q.Sites, ", ") + " and " + strconv.Itoa(q.SitesMore) + " more"
	}
	if len(q.Sites) == 1 {
		return ", used by site " + q.Sites[0]
	}
	last := len(q.Sites) - 1
	return ", used by sites " + strings.Join(q.Sites[:last], ", ") + " and " + q.Sites[last]
}

// bbHTTPQueueFields are the HTTP.sys queue counters of one app pool (BL-1003 P-02), in the order the answer gives them: each
// pool's size first, so the doors' 40-line cut keeps the size of every pool for up to 37 pools. The name is plain words and
// the Perfmon counter in brackets; the detail says what 0 or a missing value means. None carries the pipeline-mode note: Microsoft
// documents the always-0 reading for the ASP.NET application queue only (BL-1003 D-2), and that line's label keeps it.
var bbHTTPQueueFields = []struct{ field, name, detail string }{
	{"currentQueueSize", "Requests waiting in the queue (CurrentQueueSize)", "0 means nothing was waiting."},
	{"maxQueueItemAge", "Oldest waiting request (MaxQueueItemAge)", "No value while nothing is waiting."},
	{"rejectedRequests", "Requests turned away (RejectedRequests)", ""},
	{"arrivalRate", "New requests arriving (ArrivalRate)", ""},
}

// bbHTTPPoolKey splits a per-pool line http.<pool>.<field>. A pool name may hold dots, so the field is after the last dot.
// ok is false for the group's machine-wide lines (http.<field>) and every other key.
func bbHTTPPoolKey(key string) (pool, field string, ok bool) {
	rest, isHTTP := strings.CutPrefix(key, "http.")
	i := strings.LastIndex(rest, ".")
	if !isHTTP || i <= 0 {
		return "", "", false
	}
	return rest[:i], rest[i+1:], true
}

// bbHTTPFieldRank is the place of a per-pool field: the queue counters in bbHTTPQueueFields order, then every other field (the
// pool manager's own counters, BL-1153).
func bbHTTPFieldRank(field string) int {
	for i, f := range bbHTTPQueueFields {
		if f.field == field {
			return i
		}
	}
	return len(bbHTTPQueueFields)
}

// bbHTTPLess orders two http keys: the machine-wide lines first, then the per-pool lines field by field across all pools
// (every size, every oldest age, every turned away, every arrival, then the pool manager's fields by name), pools in name order
// inside each field (BL-1003 REQ-002).
func bbHTTPLess(a, b string) bool {
	_, aTotal := bbSeriesLabels[a]
	_, bTotal := bbSeriesLabels[b]
	if aTotal != bTotal {
		return aTotal
	}
	ap, af, aPool := bbHTTPPoolKey(a)
	bp, bf, bPool := bbHTTPPoolKey(b)
	if aPool != bPool {
		return bPool
	}
	if !aPool {
		return a < b
	}
	if ra, rb := bbHTTPFieldRank(af), bbHTTPFieldRank(bf); ra != rb {
		return ra < rb
	}
	if af != bf {
		return af < bf
	}
	return ap < bp
}

// bbHTTPPoolNames gives each pool of the http keys the name its labels show: the recorded name without control characters,
// invisible format characters (unicode.Cf: a zero-width space, a right-to-left override) and surrounding spaces (BL-1003
// REQ-006); a name left blank is shown quoted with its characters escaped, so a pool named only of spaces reads "   ". Two pools whose shown names are equal ignoring letter case (two pools that differ
// only by case are already one pool, review R-19; "Orders" and "orders " are two) would get equal labels, so the later one in
// name order gets " (2)", the next " (3)" (REQ-020). The keys are not changed.
func bbHTTPPoolNames(keys []string) map[string]string {
	pools := map[string]bool{}
	for _, k := range keys {
		if p, _, ok := bbHTTPPoolKey(k); ok {
			pools[p] = true
		}
	}
	shown := make(map[string]string, len(pools))
	taken := map[string]bool{}
	for _, p := range slices.Sorted(maps.Keys(pools)) {
		base := strings.TrimSpace(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
				return -1
			}
			return r
		}, p))
		if base == "" {
			base = strings.Trim(strconv.QuoteToASCII(p), `"`)
			if strings.TrimSpace(base) == "" {
				base = strconv.QuoteToASCII(p)
			}
		}
		name := base
		for n := 2; taken[strings.ToLower(name)]; n++ {
			name = base + " (" + strconv.Itoa(n) + ")"
		}
		taken[strings.ToLower(name)] = true
		shown[p] = name
	}
	return shown
}

// bbHTTPPoolLabel is the label of a per-pool http line: "<plain name> (<Perfmon name>), pool <pool>. <detail>" for a queue
// counter, and the pool manager's own labels (figures.FieldLabels) for its counters; pool is the shown name (bbHTTPPoolNames).
// When the recorder knows the sites of a pool, its size line keeps BL-1045's label exactly, "Requests waiting in queue (pool P,
// used by site S)": the charts screen shows that label (an http label holding "(pool ") cut at 120 characters and reads the
// sites back from its end, so a longer start would cut the site off. It is the one exception to BL-1003 REQ-005 (notes.md).
// ok is false for a field with no label.
func bbHTTPPoolLabel(field, pool string, sites *blackbox.HTTPQueue) (string, bool) {
	if r := bbHTTPFieldRank(field); r < len(bbHTTPQueueFields) {
		f := bbHTTPQueueFields[r]
		if sites != nil && field == "currentQueueSize" {
			return "Requests waiting in queue (pool " + pool + bbQueueSites(*sites) + ")", true
		}
		label := f.name + ", pool " + pool
		if f.detail != "" {
			label += ". " + f.detail
		}
		return label, true
	}
	g := figures.FieldLabels["http"]
	if l, ok := g.Fields[field]; ok {
		return l[0] + " (" + g.Who + " " + pool + "): " + l[1], true
	}
	return "", false
}

// bbVolumesGroup is the group of the per-drive free space lines (volumes.<letter>.p and volumes.<letter>.f).
const bbVolumesGroup = "volumes"

// bbVolumeLabel says in words what a volumes.<letter>.p or .f line is; any other key has no label of this kind.
func bbVolumeLabel(key string) (string, bool) {
	parts := strings.Split(key, ".")
	if len(parts) != 3 || parts[0] != bbVolumesGroup || len(parts[1]) != 1 {
		return "", false
	}
	switch parts[2] {
	case "p":
		return parts[1] + ": drive free space, percent of the drive", true
	case "f":
		return parts[1] + ": drive free space, bytes", true
	}
	return "", false
}

// bbSeriesUnit is the unit of a line, from the table every door shares.
func bbSeriesUnit(key string) string { return figures.Unit(key) }

func bbSeriesGroupOf(key string) string {
	i := strings.Index(key, ".")
	if i < 0 {
		return "host"
	}
	return key[:i]
}

func (h *handler) bbSeries(w http.ResponseWriter, r *http.Request, id string) {
	if !h.bbReady(w) {
		return
	}
	b := h.bb
	w = lateAnswer{w}
	var body bbSeriesBody
	if !decodeJSON(w, r, &body) {
		return
	}
	win := bbWindow{Start: body.Start.UTC(), End: body.End.UTC()}
	// Any From before To: the read itself is bounded (file cap and byte budget) and says in coveredFrom how far it got.
	if !win.validRange() || win.Start.Year() < 1970 || win.End.Year() > 9999 {
		writeError(w, http.StatusBadRequest, "Request validation failed.")
		return
	}
	if body.Shape != "" && body.Shape != "m4" || body.Width < 0 || !bbValidSQLGroups(body.SQLGroups, body.Rank) {
		writeError(w, http.StatusBadRequest, "Request validation failed.")
		return
	}
	if words := bbRankRefusal(body); words != "" {
		writeError(w, http.StatusBadRequest, words)
		return
	}
	asked, err := blackbox.ParseResolution(body.Resolution)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Request validation failed. "+blackbox.ResolutionRefusal+".")
		return
	}
	res := asked.For(win.End.Sub(win.Start))
	if asked.Mode == blackbox.ResolutionAuto && bbMinuteCannotHold(body) {
		res = blackbox.Resolution{Mode: blackbox.ResolutionRaw} // auto never refuses: what a summary cannot hold is read raw
	}
	if body.StoredOnly && res.Mode != blackbox.ResolutionMinute {
		writeError(w, http.StatusBadRequest, bbStoredOnlyRefusal)
		return
	}
	if res.Mode == blackbox.ResolutionMinute {
		h.bbSeriesMinute(w, r, id, body, win, res.Minutes) // BL-1009: its own read and answer; nothing below runs
		return
	}
	points := bbSeriesPointCount(body.Points, body.Width)
	e, err := b.deps.Store.Get(id)
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	// The samples are streamed, rows too, so they are never all in memory (BL-AUD-075).
	rd, packed, rep, err := b.readPacked(r.Context(), e, win.engine())
	if err != nil {
		st := blackbox.DeriveState(blackbox.StateInput{Placed: true, Err: err})
		failFromLook(w, bbLook{Err: err, State: st})
		return
	}
	// Nothing is recorded after now, except by a host whose clock runs ahead of this PC: its newest saved reading still counts.
	end := b.now().UTC()
	if newest := bbNewestSaved(rd.Manifest); newest != nil && newest.After(end) {
		end = newest.Add(time.Second)
	}
	// A window that starts after that is read as asked and answers empty: the coverage screen asks by the real clock, which can be
	// past the newest reading of a stopped recording.
	if win.End.After(end) && end.After(win.Start) {
		win.End = end
	}
	// The SQL part starts where the host part does, so nothing older is returned twice or listed as a gap.
	sqlWin := win
	if rep.CoveredFrom.After(sqlWin.Start) {
		sqlWin.Start = rep.CoveredFrom
	}
	sqlRead := b.readSQLSamples(r.Context(), e, sqlWin, body.SQLGroups, body.SQLChecks)
	m4, bound := body.Shape == "m4", body.Width > 0 || body.Shape == "m4"
	stateOf := func(rp blackbox.ReadReport) blackbox.StateInfo {
		return b.savedState(e, blackbox.DeriveState(blackbox.StateInput{Placed: true, Reading: &rd, Report: &rp}), rd.Manifest.LastSample)
	}
	var see []func(*blackbox.Sample)
	var rows func() *bbRowsAnswer
	if body.Rows {
		var add func(*blackbox.Sample)
		add, rows = bbrows.Stream(win.Start, win.End)
		see = append(see, add)
	}
	var linkMbps int64 // BL-821: the newest link speed read in the window
	see = append(see, func(sm *blackbox.Sample) {
		if n := bbLinkSum(sm.Facts); n > 0 {
			linkMbps = n
		}
	})
	ans := buildBBSeriesPacked(rd.Manifest, packed, rep, stateOf, win, points, m4, bound, sqlRead, see...)
	b.addLinkPercent(r.Context(), e, &ans, linkMbps, win.Start)
	if rows != nil {
		ans.Rows = rows()
	}
	bbStampServiceChanges(id, ans.ServiceChanges)
	if body.SQLChecks && ans.SQL != nil {
		var sqlNow blackbox.SQLStatus
		if rd.Status != nil && b.now().Sub(win.End) < bbSQLStatusIsNow {
			sqlNow = rd.Status.SQL
		}
		if ans.SQL.Checks = bbSQLCheckCards(sqlRead, sqlNow); ans.SQL.Checks != nil {
			ans.SQL.CPUPoints = blackbox.SQLCPUPoints(sqlRead.Cards, win.Start, time.Duration(ans.BucketSeconds)*time.Second)
		}
	}
	covered := rep.CoveredFrom.UTC()
	// SQL has its own limits, newest first: when they stopped it, the answer is complete only from its oldest sample.
	if sqlRead != nil && sqlRead.Report.Limited && len(sqlRead.Samples) > 0 {
		oldest := sqlRead.Samples[0].T
		for _, sm := range sqlRead.Samples {
			if sm.T.Before(oldest) {
				oldest = sm.T
			}
		}
		if oldest.After(covered) {
			covered = oldest.UTC()
		}
	}
	ans.CoveredFrom, ans.OldestSaved = &covered, bbOldestSaved(rd.Manifest)
	ans.Gaps = bbGapsFrom(ans.Gaps, covered)
	if rd.Status != nil {
		ans.KeepDays = rd.Status.KeepDays
	}
	if body.ViewLines {
		bbKeepViewLines(&ans)
	}
	if body.Rank {
		src, err := b.source(e)
		if err != nil {
			bbStoreFailure(w, err)
			return
		}
		ans.Ranked = b.bbRank(r.Context(), src, rd.Manifest, id, body, win)
	}
	if body.Shape == "m4" && strings.Contains(r.Header.Get("Accept"), bbSeriesBinaryType) {
		writeBBSeriesBinary(w, ans)
		return
	}
	writeJSON(w, http.StatusOK, ans, maxResponseBytes)
}

// bbNewestSaved is the newest time the recording's file list holds, nil when it holds none.
func bbNewestSaved(m blackbox.Manifest) *time.Time {
	var newest time.Time
	for _, f := range m.Files {
		t := f.Last
		if t.IsZero() {
			t = f.Hour
		}
		if t.After(newest) {
			newest = t.UTC()
		}
	}
	if newest.IsZero() {
		return nil
	}
	return &newest
}

// bbOldestSaved is the time of the oldest reading the recording's file list holds, nil when it holds none.
func bbOldestSaved(m blackbox.Manifest) *time.Time {
	var oldest time.Time
	for _, f := range m.Files {
		t := f.First
		if t.IsZero() {
			t = f.Hour
		}
		if oldest.IsZero() || t.Before(oldest) {
			oldest = t
		}
	}
	if oldest.IsZero() {
		return nil
	}
	oldest = oldest.UTC()
	return &oldest
}

// bbGapsFrom drops the gaps, or the part of a gap, before the time the read reached: what was not read is not "not recorded".
func bbGapsFrom(gaps []bbSeriesGap, from time.Time) []bbSeriesGap {
	out := []bbSeriesGap{}
	for _, g := range gaps {
		if !g.To.After(from) {
			continue
		}
		if g.From.Before(from) {
			g.From, g.Seconds = from, int(g.To.Sub(from)/time.Second)
		}
		out = append(out, g)
	}
	return out
}

// bbKeepViewLines cuts an answer to the lines the two text views read (blackboxwords.NeededLines).
func bbKeepViewLines(ans *bbSeriesAnswer) {
	keys := make([]string, len(ans.Lines))
	for i, l := range ans.Lines {
		keys[i] = l.Key
	}
	lines := ans.Lines[:0]
	for i, keep := range blackboxwords.NeededLines(keys) {
		if keep {
			lines = append(lines, ans.Lines[i])
		}
	}
	ans.Lines, ans.Processes, ans.ProcessStarts = lines, []bbSeriesProc{}, nil
}

// bbValidSQLGroups says whether every asked sub-selector of the SQL extras is a real one, each at most once. A call with rank may also name
// the groups whose lines are always drawn (sqlDmv, sqlDmv.health, sqlDmv.qhash).
func bbValidSQLGroups(groups []string, rank bool) bool {
	if len(groups) > len(clioffline.SQLGroupNames()) {
		return false
	}
	seen := map[string]bool{}
	for _, g := range groups {
		if known := blackbox.IsSQLExtraSelector(g) || rank && clioffline.IsSQLGroup(g); !known || seen[g] {
			return false
		}
		seen[g] = true
	}
	return true
}

// bbSeriesPointCount is the number of buckets to answer: the asked points (the
// default when none), cut to the chart width in pixels when one is given, and
// never above bbSeriesMaxPoints. A width alone asks for one bucket per pixel.
func bbSeriesPointCount(points, width int) int {
	if points <= 0 {
		points = bbSeriesDefaultPoints
		if width > 0 {
			points = width
		}
	}
	if width > 0 && points > width {
		points = width
	}
	if points > bbSeriesMaxPoints {
		points = bbSeriesMaxPoints
	}
	return points
}

func buildBBSeries(m blackbox.Manifest, samples []blackbox.Sample, rep blackbox.ReadReport, state blackbox.StateInfo, win bbWindow, points int) bbSeriesAnswer {
	return buildBBSeriesShape(m, samples, rep, state, win, points, false, false)
}

// buildBBSeriesShape is buildBBSeries; with m4 set every point also carries the
// first and last value of its bucket (BL-430). With bound set the answer never
// holds more than points buckets (the default answer holds one more when the
// window divides evenly, and stays as it was).
func buildBBSeriesShape(m blackbox.Manifest, samples []blackbox.Sample, rep blackbox.ReadReport, state blackbox.StateInfo, win bbWindow, points int, m4, bound bool) bbSeriesAnswer {
	return buildBBSeriesWith(m, samples, rep, state, win, points, m4, bound, nil)
}

// buildBBSeriesWith is buildBBSeriesShape with the SQL service's samples for the same window
// (nil when they were not read: the answer then has no "sql" part and no sqlDmv lines).
func buildBBSeriesWith(m blackbox.Manifest, samples []blackbox.Sample, rep blackbox.ReadReport, state blackbox.StateInfo, win bbWindow, points int, m4, bound bool, sqlIn *bbSQLRead) bbSeriesAnswer {
	each := func(yield func(*blackbox.Sample) bool) {
		for i := range samples {
			if !yield(&samples[i]) {
				return
			}
		}
	}
	return buildBBSeriesStream(m, each, func() (blackbox.ReadReport, blackbox.StateInfo) { return rep, state }, win, points, m4, bound, sqlIn)
}

// buildBBSeriesPacked is buildBBSeriesStream over a packed read, which counts
// its samples only as it hands them out.
func buildBBSeriesPacked(m blackbox.Manifest, packed *blackbox.PackedSamples, rep blackbox.ReadReport, stateOf func(blackbox.ReadReport) blackbox.StateInfo, win bbWindow, points int, m4, bound bool, sqlIn *bbSQLRead, see ...func(*blackbox.Sample)) bbSeriesAnswer {
	n := 0
	each := func(yield func(*blackbox.Sample) bool) {
		packed.Each(func(s *blackbox.Sample) bool {
			n++
			for _, f := range see {
				f(s)
			}
			return yield(s)
		})
	}
	return buildBBSeriesStream(m, each, func() (blackbox.ReadReport, blackbox.StateInfo) {
		rep.Samples = n
		return rep, stateOf(rep)
	}, win, points, m4, bound, sqlIn)
}

// buildBBSeriesStream is buildBBSeriesWith over samples handed out one at a time,
// oldest first, so they need not all be in memory (BL-AUD-075). read is asked
// for the read report and the state after the last sample.
func buildBBSeriesStream(m blackbox.Manifest, each iter.Seq[*blackbox.Sample], read func() (blackbox.ReadReport, blackbox.StateInfo), win bbWindow, points int, m4, bound bool, sqlIn *bbSQLRead) bbSeriesAnswer {
	width := win.End.Sub(win.Start) / time.Duration(points)
	if bound {
		width++ // span/width + 1 <= points, as M4BucketMs does for the case series
	}
	// A point is never narrower than the recorder's real cadence (it may be slowed to keep the PC light),
	// so a normal reading is one bucket and a line only breaks where readings are really missing.
	if floor := time.Duration(m.CadenceSeconds()) * time.Second; width < floor {
		width = floor
	}
	if width < time.Second {
		width = time.Second
	}
	n := int(win.End.Sub(win.Start)/width) + 1
	bk := &bbBuckets{start: win.Start, width: width, n: n, byKey: map[string][]bbAcc{}, maxKey: bbSeriesMaxKeys, m4: m4, edges: map[string][]casestore.M4Edges{}, ranked: true}
	procBk := &bbBuckets{start: win.Start, width: width, n: n, byKey: map[string][]bbAcc{}, maxKey: bbSeriesMaxKeys * 3, m4: m4, edges: map[string][]casestore.M4Edges{}}
	queueSites := map[string]blackbox.HTTPQueue{}
	iisLog := newBBIISLogSeries(win.Start, width, n, m4) // the IIS request-log group has its own buckets and cap (blackbox_series_iislog.go)
	services := newBBServicesSeries(win, width, n, m4)   // the Windows services group too, with its changes and notes (blackbox_series_services.go)
	cover := map[string]*bbSeriesGroupCover{}
	for _, g := range bbSeriesGroups {
		cover[g] = &bbSeriesGroupCover{Group: g}
	}
	ids := map[bbEventKey]*bbEventTally{}
	dumps := map[string]bbSeriesDump{}
	starts := map[string]*bbSeriesProcStart{}
	targetStates := map[blackbox.TargetState]*bbSeriesTargetState{}
	sqlLabels := map[string]string{} // the plain label of each sqlLog row line (blackbox_series_sqllog.go)
	var prev *blackbox.Sample
	var times []time.Time
	var hostBreaks []bbSeriesGap
	var lastHost time.Time                                // the newest sample that read the host
	var deadlockCounter bbDeadlockCounter                 // BL-1004: the host's deadlock counter readings, for the deadlock-seen markers
	hostRun := false                                      // samples whose host read was slow follow lastHost
	read1, unread := map[string]bool{}, map[string]bool{} // BL-1173: kinds with a good block, and with a failure block
	var absent []string                                   // the newest sample's list of groups with nothing on this server
	for sp := range each {
		s := *sp
		absent = s.Absent
		times = append(times, s.T)
		for _, k := range coverage.FailedKinds(&s) {
			unread[k] = true
		}
		for _, k := range coverage.SampleKinds(&s) {
			read1[k] = true
		}
		deadlockCounter.observe(s.T, s.SQLHost)
		if s.HostSkipped() {
			hostRun = !lastHost.IsZero()
		} else {
			if hostRun {
				hostBreaks = append(hostBreaks, bbSeriesGap{From: lastHost.UTC(), To: s.T.UTC(), Seconds: int(s.T.Sub(lastHost) / time.Second), Cause: blackbox.MissingHostSlow})
			}
			hostRun, lastHost = false, s.T
		}
		// The generic walk never reads the top-level process rows, log names,
		// started-process names or missing list (bbSeriesSkip; Missing and the
		// process starts are read from s below), so they are left out of the
		// round trip: the process rows alone were most of a week chart's 1.4 GB
		// of allocations and its CPU (BL-AUD-075). The answer is the same.
		lean := s
		lean.Procs, lean.Logs, lean.ProcStartNames, lean.Missing, lean.TargetStates = nil, nil, nil, nil, nil
		raw, err := json.Marshal(lean)
		if err != nil {
			continue
		}
		var tree map[string]any
		if json.Unmarshal(raw, &tree) != nil {
			continue
		}
		for _, g := range bbSeriesGroups {
			if sub, ok := tree[g]; ok {
				cover[g].Read++
				if bbPartial(sub) {
					cover[g].Partial++
				}
			}
		}
		for _, miss := range s.Missing {
			name, why, _ := strings.Cut(miss, ":")
			c := cover[strings.TrimSpace(name)]
			if c == nil {
				continue
			}
			// "group:part" (no space) names one unreadable part; "group: word" says why the whole group was not read.
			if part := why; part != "" && !strings.HasPrefix(part, " ") {
				if !slices.Contains(c.Unread, part) && len(c.Unread) < bbSeriesMaxUnread {
					c.Unread = append(c.Unread, part)
				}
				continue
			}
			switch strings.TrimSpace(why) {
			case "slow":
				c.Slow++
			case "busy":
				c.Busy++
			default:
				c.Missing++
			}
		}
		for _, name := range s.Absent {
			if c := cover[name]; c != nil {
				c.Absent++
			}
		}
		// Cumulative counters become a rate between two samples of the same run.
		rate := func(key string, cur, was *uint64) {
			if cur == nil || was == nil || prev == nil || *cur < *was {
				return
			}
			dt := s.T.Sub(prev.T).Seconds()
			if dt > 0 {
				bk.add(key, s.T, float64(*cur-*was)/dt)
			}
		}
		if prev != nil && prev.Run == s.Run {
			rate("netInBps", s.NetIn, prev.NetIn)
			rate("netOutBps", s.NetOut, prev.NetOut)
		}
		last := s // only the previous sample is held
		prev = &last
		delete(tree, "netIn")
		delete(tree, "netOut")
		delete(tree, bbIISLogPrefix)
		iisLog.add(s.T, s.IISLog)
		delete(tree, bbServicesGroup)
		services.add(s.T, s.Run, s.Services)
		if sl, ok := tree["sqlLog"].(map[string]any); ok {
			// The ERRORLOG and system_health rows are counted per number and kind below, never walked (R-03).
			delete(sl, "errors")
			delete(sl, "health")
		}
		bk.walk("", s.T, tree)
		addSQLLogSeries(bk, sqlLabels, s.T, s.SQLLog)
		if s.HTTP != nil {
			// Use the latest queue-size reading for each plotted pool (BL-1045).
			for _, q := range s.HTTP.Queues {
				if q.CurrentQueueSize == nil {
					continue
				}
				key := bbJoin(bbJoin("http", q.Pool), "currentQueueSize")
				if len(q.Sites) == 0 {
					delete(queueSites, key)
				} else if bk.byKey[key] != nil {
					queueSites[key] = q
				}
			}
		}
		if s.Events != nil {
			for _, ev := range s.Events.Events {
				key := bbEventKey{ch: ev.Channel, id: ev.EventID, lvl: ev.Level, prov: ev.Provider}
				if ids[key] == nil {
					ids[key] = &bbEventTally{}
				}
				ids[key].add(ev.Count, ev.T, ev.T)
				bk.add("events.level"+strconv.Itoa(int(ev.Level)), ev.T, float64(ev.Count))
			}
			bk.add("events.lost", s.T, float64(s.Events.Lost))
			bk.add("events.unreadable", s.T, float64(s.Events.Unreadable))
		}
		if s.Dumps != nil {
			for _, d := range s.Dumps.Dumps {
				// The collector lists the folder's newest dumps on every scan; only those written inside the window belong here.
				if d.MTime.Before(win.Start) || d.MTime.After(win.End) {
					continue
				}
				dumps[d.Name] = bbSeriesDump{Name: d.Name, Size: d.Size, MTime: d.MTime.UTC(), Target: d.Target}
			}
		}
		for _, t := range s.TargetStates {
			ts := targetStates[t]
			if ts == nil {
				if len(targetStates) >= bbSeriesMaxKeys {
					continue
				}
				ts = &bbSeriesTargetState{Kind: t.Kind, Name: t.Name, State: t.State, First: s.T.UTC()}
				targetStates[t] = ts
			}
			ts.Samples++
			ts.Last = s.T.UTC()
		}
		for _, nm := range s.ProcStartNames {
			ps, ok := starts[nm]
			if !ok {
				if len(starts) >= bbSeriesMaxKeys {
					continue
				}
				ps = &bbSeriesProcStart{Name: nm, First: s.T.UTC()}
				starts[nm] = ps
			}
			ps.Samples++
			ps.Last = s.T.UTC()
		}
		for _, p := range s.Procs {
			if p.CPUPct != nil {
				procBk.add("p."+p.Name+".cpu", s.T, *p.CPUPct)
			}
			if p.WS != nil {
				procBk.add("p."+p.Name+".ws", s.T, float64(*p.WS))
			}
			if p.Private != nil {
				procBk.add("p."+p.Name+".priv", s.T, float64(*p.Private))
			}
		}
	}

	if sqlIn != nil {
		// The SQL service's part is not a group of the host sample: it has its own cover, only when it was read.
		cover[bbDmvGroup] = &bbSeriesGroupCover{Group: bbDmvGroup}
	}
	addSQLSeries(bk, cover, sqlIn)

	keys := make([]string, 0, len(bk.byKey))
	for k := range bk.byKey {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if strings.HasPrefix(a, "http.") && strings.HasPrefix(b, "http.") {
			// Keep machine totals and every pool's size reachable even when per-pool lines fill the CLI and MCP response limit.
			return bbHTTPLess(a, b)
		}
		return a < b
	})
	poolNames := bbHTTPPoolNames(keys)
	lines := make([]bbSeriesLine, 0, len(keys))
	for _, k := range keys {
		label, ok := bbSeriesLabels[k]
		if !ok {
			label = k
			if l, ok := sqlLabels[k]; ok {
				label = l
			}
			if pool, field, isPool := bbHTTPPoolKey(k); isPool {
				var sites *blackbox.HTTPQueue
				if q, ok := queueSites[k]; ok {
					sites = &q
				}
				if l, ok := bbHTTPPoolLabel(field, poolNames[pool], sites); ok {
					label = l
				}
			} else if v, ok := bbVolumeLabel(k); ok {
				label = v
			} else if w := blackbox.SQLLineLabel(k); w != "" { // the SQL extras say in plain words what each number is
				label = w
			} else if l, ok := figures.FieldLabel(k); ok {
				label = l
			}
		}
		line := bbSeriesLine{Key: k, Group: bbSeriesGroupOf(k), Label: label, Unit: bbSeriesUnit(k)}
		if m4 {
			line.M4 = bk.pointsM4(k)
		} else {
			line.Points = bk.points(k)
		}
		lines = append(lines, line)
	}
	lines = append(lines, iisLog.lines(m4)...)

	// The busiest processes over the window, by their highest CPU reading.
	peak := map[string]float64{}
	for k, row := range procBk.byKey {
		if !strings.HasSuffix(k, ".cpu") {
			continue
		}
		hi := 0.0
		for _, a := range row {
			if a.n > 0 && a.hi > hi {
				hi = a.hi
			}
		}
		peak[strings.TrimSuffix(strings.TrimPrefix(k, "p."), ".cpu")] = hi
	}
	names := make([]string, 0, len(peak))
	for nm := range peak {
		names = append(names, nm)
	}
	sort.Slice(names, func(i, j int) bool {
		if peak[names[i]] != peak[names[j]] {
			return peak[names[i]] > peak[names[j]]
		}
		return names[i] < names[j]
	})
	if len(names) > bbSeriesMaxProcs {
		names = names[:bbSeriesMaxProcs]
	}
	procs := make([]bbSeriesProc, 0, len(names))
	for _, nm := range names {
		pr := bbSeriesProc{Name: nm, PeakCP: peak[nm]}
		if m4 {
			pr.M4On = true
			pr.M4CPU, pr.M4WS, pr.M4Priv = procBk.pointsM4("p."+nm+".cpu"), procBk.pointsM4("p."+nm+".ws"), procBk.pointsM4("p."+nm+".priv")
		} else {
			pr.CPU, pr.WS, pr.Priv = procBk.points("p."+nm+".cpu"), procBk.points("p."+nm+".ws"), procBk.points("p."+nm+".priv")
		}
		procs = append(procs, pr)
	}

	var startList []bbSeriesProcStart
	for _, ps := range starts {
		startList = append(startList, *ps)
	}
	sort.Slice(startList, func(i, j int) bool {
		a, b := startList[i], startList[j]
		if a.Samples != b.Samples {
			return a.Samples > b.Samples
		}
		if !a.First.Equal(b.First) {
			return a.First.Before(b.First)
		}
		return a.Name < b.Name
	})
	if len(startList) > bbSeriesMaxProcStarts {
		startList = startList[:bbSeriesMaxProcStarts]
	}

	var stateList []bbSeriesTargetState
	for _, ts := range targetStates {
		stateList = append(stateList, *ts)
	}
	sort.Slice(stateList, func(i, j int) bool {
		a, b := stateList[i], stateList[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.State < b.State
	})

	// Two lists from one count (R-01). eventProviders keeps the provider split for the CLI and MCP readers. eventIds merges the providers
	// back to one row per channel, event id and level, because the web "What happened" table keys its rows on exactly those three
	// (web/src/lib/blackboxHappened.ts) and two rows with one key break its keyed list: an older line without a provider and a newer one
	// with it, or storvsc 129 beside Time-Service 129, would otherwise share a key. The web provider column is BL-1141.
	byProvider := make([]bbSeriesEventID, 0, len(ids))
	merged := map[bbEventKey]*bbEventTally{}
	for k, c := range ids {
		byProvider = append(byProvider, c.row(bbSeriesEventID{Channel: k.ch, Provider: k.prov, ProviderName: blackbox.EventProviderName(k.prov), ProviderPlain: blackbox.EventProviderPlain(k.prov),
			ProviderLabel: bbEventProviderLabel(k.prov), Meaning: blackbox.EventMeaning(k.prov, k.id),
			EventID: k.id, Level: k.lvl}))
		key := bbEventKey{ch: k.ch, id: k.id, lvl: k.lvl}
		if merged[key] == nil {
			merged[key] = &bbEventTally{}
		}
		merged[key].add(c.n, c.first, c.last)
	}
	evs := make([]bbSeriesEventID, 0, len(merged))
	for k, c := range merged {
		evs = append(evs, c.row(bbSeriesEventID{Channel: k.ch, EventID: k.id, Level: k.lvl}))
	}
	sortBBSeriesEventIDs(byProvider)
	sortBBSeriesEventIDs(evs)
	if len(byProvider) > bbSeriesMaxEventIDs {
		byProvider = byProvider[:bbSeriesMaxEventIDs]
	}
	if len(evs) > bbSeriesMaxEventIDs {
		evs = evs[:bbSeriesMaxEventIDs]
	}
	dl := make([]bbSeriesDump, 0, len(dumps))
	for _, d := range dumps {
		dl = append(dl, d)
	}
	sort.Slice(dl, func(i, j int) bool { return dl[i].MTime.After(dl[j].MTime) })
	if len(dl) > bbSeriesMaxDumps {
		dl = dl[:bbSeriesMaxDumps]
	}

	// Gaps: what the recorder wrote down, plus any hole the samples themselves show.
	gaps := []bbSeriesGap{}
	seen := map[time.Time]bool{}
	for _, g := range m.Gaps {
		if g.To.Before(win.Start) || g.From.After(win.End) {
			continue
		}
		seen[g.From.UTC()] = true
		gaps = append(gaps, bbSeriesGap{From: g.From.UTC(), To: g.To.UTC(), Seconds: g.Seconds, Cause: g.Cause})
	}
	for _, g := range blackbox.DetectGaps(times, m.CadenceSeconds(), blackbox.CauseLate) {
		if !seen[g.From.UTC()] {
			gaps = append(gaps, bbSeriesGap{From: g.From.UTC(), To: g.To.UTC(), Seconds: g.Seconds, Cause: g.Cause})
		}
	}
	sort.Slice(gaps, func(i, j int) bool { return gaps[i].From.Before(gaps[j].From) })
	marks := []bbSeriesMarker{}
	for _, ev := range m.Events {
		if ev.T.Before(win.Start) || ev.T.After(win.End) {
			continue
		}
		marks = append(marks, bbSeriesMarker{T: ev.T.UTC(), Kind: ev.Kind, Detail: ev.Detail})
	}
	// BL-1004: deadlock markers from the file times and the host counter, one per deadlock, then every marker in time order.
	deadlocks := bbDeadlockMarks(sqlIn, &deadlockCounter, win, time.Duration(m.CadenceSeconds())*time.Second, bbSQLFileInstance(m.Probe))
	marks = append(marks, deadlocks.marks...)
	sort.SliceStable(marks, func(i, j int) bool { return marks[i].T.Before(marks[j].T) })
	sqlPart := bbSQLSummary(sqlIn)
	deadlocks.fill(sqlPart)

	groups := make([]bbSeriesGroupCover, 0, len(bbSeriesGroups))
	for _, g := range bbSeriesGroups {
		groups = append(groups, *cover[g])
	}
	if c := cover[bbDmvGroup]; c != nil {
		groups = append(groups, *c)
	}
	rep, state := read()
	ans := bbSeriesAnswer{
		Start: win.Start, End: win.End, BucketSeconds: int(width / time.Second), IntervalSeconds: m.CadenceSeconds(),
		Samples: len(times), Lines: lines, Groups: groups, Processes: procs, ProcessStarts: startList, TargetStates: stateList, EventIDs: evs, EventProviders: byProvider, Dumps: dl,
		Gaps: gaps, HostBreaks: hostBreaks, Markers: marks, Read: summarize(rep), State: state, Truncated: bk.over || iisLog.bk.over, Dropped: bk.droppedByGroup(), SQL: sqlPart,
	}
	for _, k := range []string{coverage.TypeRedis, coverage.TypeMongo} {
		if unread[k] && !read1[k] {
			ans.NotRead = append(ans.NotRead, k)
		}
	}
	for _, k := range coverage.DetailTypes() {
		if !read1[k] && coverage.NotHere(k, absent) {
			ans.NotHere = append(ans.NotHere, k)
		}
	}
	svcCover := &bbSeriesGroupCover{Group: bbServicesGroup} // a stand-in, should the group ever leave bbSeriesGroups
	if i := slices.IndexFunc(ans.Groups, func(c bbSeriesGroupCover) bool { return c.Group == bbServicesGroup }); i >= 0 {
		svcCover = &ans.Groups[i]
	}
	services.finish(&ans, svcCover)
	if len(times) > 0 {
		f, l := times[0].UTC(), times[len(times)-1].UTC()
		ans.First, ans.Last = &f, &l
	}
	return ans
}

// bbEventProviderLabel is the word for a source the table cannot name (unlisted, or not read); "" for a named one, whose name
// is already in the row.
func bbEventProviderLabel(code uint8) string {
	if code == blackbox.EventProviderUnlisted || code == blackbox.EventProviderUnread {
		return blackbox.EventProviderLabel(code)
	}
	return ""
}

// sortBBSeriesEventIDs orders event counts most first, then by event id, provider, channel and level, so the order never depends on map order.
func sortBBSeriesEventIDs(evs []bbSeriesEventID) {
	sort.Slice(evs, func(i, j int) bool {
		a, b := evs[i], evs[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if a.EventID != b.EventID {
			return a.EventID < b.EventID
		}
		if a.Provider != b.Provider {
			return a.Provider < b.Provider
		}
		if a.Channel != b.Channel {
			return a.Channel < b.Channel
		}
		return a.Level < b.Level
	})
}
