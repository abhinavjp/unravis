package blackbox

import (
	"time"
)

// FormatVersion is the version of the file and status formats written here.
// Readers that see a newer one report it and do not guess (wireframe screen 35).
const FormatVersion = 1

// Sampling rules.
const (
	// LateIntervals: more than this many intervals without a sample is Running
	// late (decision A36). The same count makes a gap in the recording.
	LateIntervals = 3
	// TopCPU and TopMem are how many processes each sample lists: the busiest
	// by CPU change and the largest by working set, merged without duplicates.
	// Selected targets are listed on top of that, even when idle.
	TopCPU = 10
	TopMem = 5
	// maxProcRows bounds the merged top lists (selected targets may add rows).
	maxProcRows = TopCPU + TopMem
	// MaxAllProcRows is the hard cap of a sample in the "all" process scope (record.processScope): the rows beyond it are
	// dropped, lowest processor change first, and counted in Sample.ProcsMore. The biggest memory users and the selected
	// targets are kept even beyond it (a few rows more), so "all" always holds at least what "top" holds.
	MaxAllProcRows = 600
	// MaxLogEntries bounds the logs catalogue in one sample.
	MaxLogEntries = 200
)

// Sample is one line of an hourly NDJSON file. A measurement that could not be
// read is left out (never written as zero): readers count a missing value as
// missing, not as 0. Missing names the groups that could not be read this time.
type Sample struct {
	V   int       `json:"v"`
	Run string    `json:"run"` // id of the recorder run; changes at every start
	Seq uint64    `json:"seq"` // 1, 2, 3... within a run
	T   time.Time `json:"t"`   // UTC

	CPU         *float64 `json:"cpu,omitempty"`         // host CPU busy, percent, over the last interval
	MemAvail    *uint64  `json:"memAvail,omitempty"`    // bytes
	MemCommit   *uint64  `json:"memCommit,omitempty"`   // bytes
	DiskQueue   *float64 `json:"diskQueue,omitempty"`   // current disk queue length, all disks
	DiskMs      *float64 `json:"diskMs,omitempty"`      // average ms per disk transfer, all disks
	NetIn       *uint64  `json:"netIn,omitempty"`       // cumulative bytes received, all interfaces
	NetOut      *uint64  `json:"netOut,omitempty"`      // cumulative bytes sent
	DiskFreePct *float64 `json:"diskFreePct,omitempty"` // free space of the recordings volume

	// MemCommitLimit is how much the system can commit before the page file must grow (bytes), and MemCommitPct is MemCommit as a
	// percent of it: near 100 programs start failing to get memory. SysHandles, SysProcesses and SysThreads are the machine totals.
	// All five come from the GetPerformanceInfo read the host already makes (PK-COUNTERS C15/C17, no new PDH handle or system
	// call); absent when not read, never 0.
	MemCommitLimit *uint64  `json:"memCommitLimit,omitempty"`
	MemCommitPct   *float64 `json:"memCommitPct,omitempty"`
	SysHandles     *uint64  `json:"sysHandles,omitempty"`
	SysProcesses   *uint64  `json:"sysProcesses,omitempty"`
	SysThreads     *uint64  `json:"sysThreads,omitempty"`

	// Volumes is the free space of every fixed local volume (drive letter only), read at most once a minute.
	Volumes []VolumeFree `json:"volumes,omitempty"`

	Procs []ProcRow `json:"procs,omitempty"`
	// ProcsMore is how many processes were running but not kept in Procs: only ever set in the "all" process scope, when the
	// list went over MaxAllProcRows. Absent (0) means every process is in Procs, or the scope is topN (which keeps N by CPU and (N+1)/2 by memory).
	ProcsMore int `json:"procsMore,omitempty"`
	// ProcStarts and ProcExits count the processes that started and ended since the previous successful process read, from
	// the same list as Procs, keyed on (PID, creation time) (research C20, procchurn.go). Both are absent when the process
	// list was not read, and on the first read after the recorder starts, which is marked ProcBaseline instead. A process
	// that started and ended between two reads is in neither count.
	ProcStarts *int `json:"procStarts,omitempty"`
	ProcExits  *int `json:"procExits,omitempty"`
	// ProcStartNames are the distinct image base names (never a path or command line) of the started processes, earliest
	// first, up to MaxProcStartNames; ProcStartNamesMore counts the distinct names left out. Both are written only with
	// the "all" process scope (record.processScope, review R-12); with a top-N scope only the counts are written.
	ProcStartNames     []string `json:"procStartNames,omitempty"`
	ProcStartNamesMore int      `json:"procStartNamesMore,omitempty"`
	// ProcBaseline marks the first process read of a recorder run: the list it compares against starts here.
	ProcBaseline bool       `json:"procBaseline,omitempty"`
	Logs         []LogEntry `json:"logs,omitempty"` // names, sizes and times only

	HTTP        *HTTPGroup        `json:"http,omitempty"`
	IIS         *IISGroup         `json:"iis,omitempty"`
	DiskCPU     *DiskCPUGroup     `json:"diskCpu,omitempty"`
	SQLHost     *SQLHostGroup     `json:"sqlHost,omitempty"`
	CLR         *CLRGroup         `json:"clr,omitempty"`
	Proc10      *Proc10Group      `json:"proc10,omitempty"`
	ProcIO      *ProcIOGroup      `json:"procIO,omitempty"`
	Events      *EventsGroup      `json:"events,omitempty"`
	TCP         *TCPGroup         `json:"tcp,omitempty"`
	ASPNET      *ASPNETGroup      `json:"aspnet,omitempty"`
	MemPressure *MemPressureGroup `json:"memPressure,omitempty"`
	VM          *VMGroup          `json:"vm,omitempty"`
	Dumps       *DumpsGroup       `json:"dumps,omitempty"`
	SQLLog      *SQLLogGroup      `json:"sqlLog,omitempty"`
	// IISLog is what the IIS request logs said since the last sample: numbers per site folder, never a request (BL-798, BL-800).
	IISLog *IISLogGroup `json:"iisLog,omitempty"`
	// ExtraCounters holds the counters the owner added by path (settings "counters.extra").
	ExtraCounters *ExtraCountersGroup `json:"extraCounters,omitempty"`
	// Paths is where the logs and settings files are (path, size, time; never content), once an hour.
	Paths *PathsGroup `json:"paths,omitempty"`
	// Facts is the server facts block (versions, services, certificate end dates), once an hour.
	Facts *FactsGroup `json:"facts,omitempty"`
	// Redis is the Redis on this PC: server figures, slow command names, latency spikes, client counts (B4).
	Redis *RedisGroup `json:"redis,omitempty"`
	// Mongo is the MongoDB on this PC: server figures; MongoOps its optional operation and slow counts.
	Mongo    *MongoGroup    `json:"mongo,omitempty"`
	MongoOps *MongoOpsGroup `json:"mongoOps,omitempty"`
	// Services is the state of the watched Windows services this round: names, states, change times, restart counts and
	// exit codes only (BL-1008, services_model.go).
	Services *ServicesGroup `json:"services,omitempty"`
	// HTTPErr counts the requests HTTP.sys refused or dropped itself since the reading before (BL-798, httperr.go).
	HTTPErr *HTTPErrGroup `json:"httpErr,omitempty"`
	// RedisLog and MongoLog count the server log lines by kind since the reading before (BL-796, BL-797, dblog.go).
	RedisLog *DBLogGroup `json:"redisLog,omitempty"`
	MongoLog *DBLogGroup `json:"mongoLog,omitempty"`
	// SaltLog counts the Salt minion log lines by severity and kind (BL-1640, saltlog.go).
	SaltLog *SaltLogGroup `json:"saltLog,omitempty"`
	// NetCore is the runtime counters of each watched .NET program (BL-799, netcore.go).
	NetCore *NetCoreGroup `json:"netCore,omitempty"`
	// IISSites is the Web Service counters of each IIS site (row 71, iissites.go).
	IISSites *IISSitesGroup `json:"iisSites,omitempty"`

	Missing []string `json:"missing,omitempty"`
	// TargetStates are the selected app pools and services that had no single live process this round, each with a fixed
	// word; their figures are left out, never written as 0. Absent when every selected target resolved.
	TargetStates []TargetState `json:"targetStates,omitempty"`
	// Absent names the groups that do not apply on this PC (no IIS, no VMware Tools): a fixed group name each, never free text. A group named
	// here is not tried and failed, so history and coverage say "not applicable" for it and not collection_failed. A file written before
	// this field existed has no list and is read as it always was (BL-1230).
	Absent []string `json:"absent,omitempty"`
}

// MissingHostSlow and MissingHostBusy are the Missing words for a round whose host read
// (CPU, memory, disk, network, processes) did not finish in its budget, or was still
// running from an earlier round. The sample then holds only the group readings.
const (
	MissingHostSlow = "host: slow"
	MissingHostBusy = "host: busy"
	// MissingHostError is a host read that ended in a real error while the
	// groups of the round were kept. The error itself is raised as a
	// collect-failed event, never written into the sample.
	MissingHostError = "host: error"
)

// hostBusyWord says the host read of this sample was skipped because an earlier
// read was still running (not because this one ran over its budget).
func hostBusyWord(s Sample) bool {
	for _, m := range s.Missing {
		if m == MissingHostBusy {
			return true
		}
	}
	return false
}

// HostSkipped says the host read of this sample did not come in time. Every host
// reading of such a sample is absent, which is not the same as 0: a reader draws it
// as a gap in the host lines, never as 0 percent CPU.
func (s Sample) HostSkipped() bool {
	for _, m := range s.Missing {
		if m == MissingHostSlow || m == MissingHostBusy || m == MissingHostError {
			return true
		}
	}
	return false
}

// ProcRow is one process in a sample. CPUSec is cumulative so a reader can
// recompute the change; CPUPct is the change over the last interval as percent
// of the whole machine.
type ProcRow struct {
	PID     uint32   `json:"pid"`
	Name    string   `json:"name"` // image base name, never a path or command line
	Start   int64    `json:"start,omitempty"`
	CPUSec  *float64 `json:"cpuSec,omitempty"`
	CPUPct  *float64 `json:"cpuPct,omitempty"`
	WS      *uint64  `json:"ws,omitempty"`
	Private *uint64  `json:"priv,omitempty"`
	Handles *uint32  `json:"handles,omitempty"`
	Threads uint32   `json:"threads"`
}

// LogEntry is one catalogued log file: where, how big, when last written.
type LogEntry struct {
	Path  string    `json:"path"`
	Size  int64     `json:"size"`
	MTime time.Time `json:"mtime"`
}

// Collector reads the measurements of one sample. Implementations keep what
// they need between calls (previous CPU times). Collect fills the measurement
// fields and Missing; the recorder adds V, Run, Seq, T, DiskFreePct and Logs.
type Collector interface {
	Collect(now time.Time) (Sample, error)
	Close() error
}

// Gap is a stretch with no sample: from the last sample before it to the first
// one after.
type Gap struct {
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	Seconds int       `json:"seconds"`
	// Cause is "late" (the recorder ran but did not sample), "restart" (stopped
	// cleanly and started again), "crash" (the recorder ended without a clean
	// stop: power loss, killed), or "disk-low" (paused for free space).
	Cause string `json:"cause"`
}

// Gap causes.
const (
	CauseLate    = "late"
	CauseRestart = "restart"
	CauseCrash   = "crash"
	CauseDiskLow = "disk-low"
)

// GapBetween says whether the time from prev to next is a gap: more than
// LateIntervals intervals. The cause is passed through.
func GapBetween(prev, next time.Time, intervalSeconds int, cause string) (Gap, bool) {
	return gapOver(prev, next, time.Duration(LateIntervals*intervalSeconds)*time.Second, cause)
}

// RestartGapIntervals is the limit, in intervals, for the hole between the last
// sample of one run and the first of the next. A restart is judged tighter than
// a late tick: a recorder that is started again is expected to sample at once,
// so more than 1.5 intervals of the interval the earlier run was ticking at is a
// gap (a 36 s restart at a 15 s cadence is one).
const RestartGapIntervals = 1.5

// RestartGapLimit is the limit for the first sample of a run, from the interval
// (seconds) the previous run was ticking at.
func RestartGapLimit(priorIntervalSeconds int) time.Duration {
	if priorIntervalSeconds <= 0 {
		priorIntervalSeconds = DefaultIntervalSecond
	}
	return time.Duration(RestartGapIntervals * float64(priorIntervalSeconds) * float64(time.Second))
}

// gapOver says whether prev to next is longer than limit.
func gapOver(prev, next time.Time, limit time.Duration, cause string) (Gap, bool) {
	d := next.Sub(prev)
	if d <= limit {
		return Gap{}, false
	}
	return Gap{From: prev.UTC(), To: next.UTC(), Seconds: int(d.Seconds()), Cause: cause}, true
}

// DetectGaps finds the gaps in sample times that are in order. A time that is
// not later than the one before is skipped: it does not open a gap.
func DetectGaps(times []time.Time, intervalSeconds int, cause string) []Gap {
	var out []Gap
	var prev time.Time
	for _, t := range times {
		if prev.IsZero() {
			prev = t
			continue
		}
		if !t.After(prev) {
			continue
		}
		if g, ok := GapBetween(prev, t, intervalSeconds, cause); ok {
			out = append(out, g)
		}
		prev = t
	}
	return out
}

// IsLate says whether the newest sample is too old for a recorder that is
// running (more than LateIntervals intervals).
func IsLate(last, now time.Time, intervalSeconds int) bool {
	if last.IsZero() {
		return false
	}
	return now.Sub(last) > time.Duration(LateIntervals*intervalSeconds)*time.Second
}
