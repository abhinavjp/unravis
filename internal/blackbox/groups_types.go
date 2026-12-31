package blackbox

import "time"

type HTTPGroup struct {
	Queues                       []HTTPQueue `json:"queues,omitempty"`
	ApplicationQueueRequests     *float64    `json:"applicationQueueRequests,omitempty"`
	BlockedAsyncIORequests       *float64    `json:"blockedAsyncIORequests,omitempty"`
	BlockedAsyncIORequestsPerSec *float64    `json:"blockedAsyncIORequestsPerSec,omitempty"`
	// Pools are the app pools' Windows Process Activation Service counters (APP_POOL_WAS, PK-COUNTERS C18), every pool on
	// the host, whether or not it is selected or running.
	Pools []AppPoolWAS `json:"pools,omitempty"`
}

// AppPoolWAS is one app pool as WAS sees it. State is Windows' own number (3 is commonly "running"); the totals count
// since WAS last started, so a step up is one more recycle or failure. Absent when not read, never 0.
type AppPoolWAS struct {
	Pool                  string   `json:"pool"`
	State                 *float64 `json:"poolState,omitempty"`
	WorkerProcesses       *float64 `json:"workerProcesses,omitempty"`
	WorkerFailures        *float64 `json:"workerFailures,omitempty"`
	WorkerStartupFailures *float64 `json:"workerStartupFailures,omitempty"`
	Recycles              *float64 `json:"poolRecycles,omitempty"`
	WorkerPingFailures    *float64 `json:"workerPingFailures,omitempty"`
}

type HTTPQueue struct {
	Pool             string   `json:"pool"`
	CurrentQueueSize *float64 `json:"currentQueueSize,omitempty"`
	MaxQueueItemAge  *float64 `json:"maxQueueItemAge,omitempty"`
	RejectedRequests *float64 `json:"rejectedRequests,omitempty"`
	ArrivalRate      *float64 `json:"arrivalRate,omitempty"`
	Sites            []string `json:"sites,omitempty"`
	SitesMore        int      `json:"sitesMore,omitempty"`
}

type IISGroup struct {
	Workers []IISWorker `json:"workers,omitempty"`
}

type IISWorker struct {
	Pool string `json:"pool"`
	PID  uint32 `json:"pid"`
	// StartTicks is the worker's verified creation identity: the raw FILETIME
	// creation ticks (100-ns since 1601) read from the Process object's Creation
	// Time in the same atomic query that verified the worker. Additive and
	// optional (omitted when 0/unreadable, never renamed): a recycled worker PID
	// stays distinguishable downstream even when two lifetimes share a unix
	// second. Old recordings without the field decode to 0; old consumers that
	// ignore it keep working.
	StartTicks     int64    `json:"startTicks,omitempty"`
	ActiveRequests *float64 `json:"activeRequests,omitempty"`
	ActiveThreads  *float64 `json:"activeThreads,omitempty"`
	PingLatencyMs  *float64 `json:"pingLatencyMs,omitempty"`
}

type DiskCPUGroup struct {
	Disks []DiskSplit `json:"disks,omitempty"`
	// Total is the machine-wide PhysicalDisk(_Total) average read and write time, the figure Perfmon shows. It is not a disk and
	// never appears in Disks.
	Total *DiskTotal `json:"total,omitempty"`
	CPU   *CPUSplit  `json:"cpu,omitempty"`
}

// DiskTotal holds the all-disks-together latencies in milliseconds (PDH reports seconds; Collect converts).
type DiskTotal struct {
	ReadMs  *float64 `json:"readMs,omitempty"`
	WriteMs *float64 `json:"writeMs,omitempty"`
}

type DiskSplit struct {
	Name          string   `json:"name"`
	ReadMs        *float64 `json:"readMs,omitempty"`
	WriteMs       *float64 `json:"writeMs,omitempty"`
	ReadsPerSec   *float64 `json:"readsPerSec,omitempty"`
	WritesPerSec  *float64 `json:"writesPerSec,omitempty"`
	SplitIOPerSec *float64 `json:"splitIOPerSec,omitempty"`
}

type CPUSplit struct {
	QueueLength   *float64 `json:"queueLength,omitempty"`
	PrivilegedPct *float64 `json:"privilegedPct,omitempty"`
	DPCPct        *float64 `json:"dpcPct,omitempty"`
	InterruptPct  *float64 `json:"interruptPct,omitempty"`
	// UtilityPct is the modern CPU load (Windows Task Manager's number, frequency
	// aware, can pass 100 on boost). ContextSwitchesPerSec is the machine-wide
	// switch rate: a jump with flat CPU points at thread thrash.
	UtilityPct *float64 `json:"utilityPct,omitempty"`
	// PerfPct is the processor's actual speed as a percent of its normal speed (% Processor Performance). Under 100 the processor
	// ran slower than normal (power saving or heat); above 100 it boosted.
	PerfPct               *float64 `json:"perfPct,omitempty"`
	ContextSwitchesPerSec *float64 `json:"contextSwitchesPerSec,omitempty"`
	// MaxCorePct, MaxCoreDPCPct and MaxCoreInterruptPct are the highest single-processor % Processor Time, % DPC Time and
	// % Interrupt Time this tick (PK-COUNTERS C13). One core pinned at 100 (a single-threaded program, network interrupts all
	// landing on core 0) slows requests while the machine total stays low. Only the maxima are kept, never a row per core.
	MaxCorePct          *float64 `json:"maxCorePct,omitempty"`
	MaxCoreDPCPct       *float64 `json:"maxCoreDpcPct,omitempty"`
	MaxCoreInterruptPct *float64 `json:"maxCoreInterruptPct,omitempty"`
}

type SQLHostGroup struct {
	unreadable []string // instances that could not be read; goes to Sample.Missing, not into the group

	Instances []SQLHostInstance `json:"instances,omitempty"`
}

type SQLHostInstance struct {
	Instance               string   `json:"instance"`
	BatchRequestsPerSec    *float64 `json:"batchRequestsPerSec,omitempty"`
	UserConnections        *float64 `json:"userConnections,omitempty"`
	LockWaitsPerSec        *float64 `json:"lockWaitsPerSec,omitempty"`
	ProcessesBlocked       *float64 `json:"processesBlocked,omitempty"`
	MemoryGrantsPending    *float64 `json:"memoryGrantsPending,omitempty"`
	PageLifeExpectancy     *float64 `json:"pageLifeExpectancy,omitempty"`
	FreeListStallsPerSec   *float64 `json:"freeListStallsPerSec,omitempty"`
	CompilationsPerSec     *float64 `json:"compilationsPerSec,omitempty"`
	ReCompilationsPerSec   *float64 `json:"reCompilationsPerSec,omitempty"`
	DeadlocksPerSec        *float64 `json:"deadlocksPerSec,omitempty"`
	LockWaitTimeMs         *float64 `json:"lockWaitTimeMs,omitempty"`
	LogFlushWaitTimeMs     *float64 `json:"logFlushWaitTimeMs,omitempty"`
	ForwardedRecordsPerSec *float64 `json:"forwardedRecordsPerSec,omitempty"`
	// PK-COUNTERS C22 (sqlHostExtraCounters): client cancels and timeouts (attentions), login churn, the plan cache size
	// (a sharp drop is a cache flush), the transaction log used and total size over all databases, tempdb free space and
	// the version store, SQL Server's memory target vs what it holds (target dropping = outside pressure), and lazy writes.
	AttentionsPerSec        *float64 `json:"attentionsPerSec,omitempty"`
	LoginsPerSec            *float64 `json:"loginsPerSec,omitempty"`
	LogoutsPerSec           *float64 `json:"logoutsPerSec,omitempty"`
	PlanCachePages          *float64 `json:"planCachePages,omitempty"`
	LogUsedBytes            *float64 `json:"logUsedBytes,omitempty"`
	LogSizeBytes            *float64 `json:"logSizeBytes,omitempty"`
	VersionStoreBytes       *float64 `json:"versionStoreBytes,omitempty"`
	TempdbFreeBytes         *float64 `json:"tempdbFreeBytes,omitempty"`
	TargetServerMemoryBytes *float64 `json:"targetServerMemoryBytes,omitempty"`
	TotalServerMemoryBytes  *float64 `json:"totalServerMemoryBytes,omitempty"`
	LazyWritesPerSec        *float64 `json:"lazyWritesPerSec,omitempty"`
}

type CLRGroup struct {
	Targets []CLRTarget `json:"targets,omitempty"`
}

type CLRTarget struct {
	Target           string   `json:"target"`
	Gen0Bytes        *uint64  `json:"gen0Bytes,omitempty"`
	Gen1Bytes        *uint64  `json:"gen1Bytes,omitempty"`
	Gen2Bytes        *uint64  `json:"gen2Bytes,omitempty"`
	LOHBytes         *uint64  `json:"lohBytes,omitempty"`
	PctTimeInGC      *float64 `json:"pctTimeInGC,omitempty"`
	AllocBytesPerSec *float64 `json:"allocBytesPerSec,omitempty"`
	ContentionPerSec *float64 `json:"contentionPerSec,omitempty"`
	Threads          *float64 `json:"threads,omitempty"`
	ExceptionsPerSec *float64 `json:"exceptionsPerSec,omitempty"`
}

type Proc10Group struct {
	Targets []Proc10Target `json:"targets,omitempty"`
}

type Proc10Target struct {
	Target       string   `json:"target"`
	CPUPct       *float64 `json:"cpuPct,omitempty"`
	WorkingSet   *uint64  `json:"workingSet,omitempty"`
	PrivateBytes *uint64  `json:"privateBytes,omitempty"`
}

type ProcIOGroup struct {
	Targets []ProcIOTarget `json:"targets,omitempty"`
}

type ProcIOTarget struct {
	Target             string   `json:"target"`
	IOReadBytesPerSec  *float64 `json:"ioReadBytesPerSec,omitempty"`
	IOWriteBytesPerSec *float64 `json:"ioWriteBytesPerSec,omitempty"`
	PageFileBytes      *uint64  `json:"pageFileBytes,omitempty"`
	VirtualBytes       *uint64  `json:"virtualBytes,omitempty"`
	ElapsedSec         *float64 `json:"elapsedSec,omitempty"`
}

type EventsGroup struct {
	Events []EventEntry `json:"events,omitempty"`
	// Truncated says a channel reached its read cap with a possible backlog.
	// The next read continues from the acknowledged batch (W6-01/W6-02).
	Truncated bool `json:"truncated,omitempty"`
	// Unreadable counts records that were fetched but could not be rendered
	// (bad variant, unreadable Level/ID/time). They are missing, never 0, and
	// they still charged the read budget (W6-02).
	Unreadable uint32 `json:"unreadable,omitempty"`
	// Lost counts records intentionally dropped from a channel generation
	// (log clear/reset). An explicit numeric loss marker, never a silent gap
	// (W6-01).
	Lost uint64 `json:"lost,omitempty"`

	// The cursor pointers identify this batch and its predecessor. The cursor is
	// published only by Ack(), which the recorder calls after Store.Append has
	// durably accepted the sample - never inside Collect and never as a side
	// effect of serialization. Unexported so they are never serialized; nil on
	// a batch read back from disk.
	commit   *eventCommittedStore
	previous *eventCursors
	cursor   *eventCursors
}

type EventEntry struct {
	Channel uint8 `json:"channel"` // fixed enum: 1=System, 2=Application
	// Provider is the fixed provider code from the allowlist table
	// (events_providers.go; EventProviderName and EventMeaning map it back).
	// Absent (0) = not known: recordings made before the code existed.
	Provider uint8     `json:"provider,omitempty"`
	EventID  uint32    `json:"eventId"`
	Level    uint8     `json:"level"`
	Count    uint32    `json:"count"`
	T        time.Time `json:"t"`
	// Reason is the numeric reason code of a User32 1074 restart request; 0 is not read. Never its text.
	Reason uint32 `json:"reason,omitempty"`
}

type TCPGroup struct {
	RetransmitsPerSec *float64 `json:"retransmitsPerSec,omitempty"`
	ResetsPerSec      *float64 `json:"resetsPerSec,omitempty"`
	OutboundQueue     *float64 `json:"outboundQueue,omitempty"`
	// OutboundQueuePartial marks the outbound-queue sum as covering only some
	// interfaces: at least one expected interface was unreadable, so the total
	// is not a complete machine-wide reading (W6-04).
	OutboundQueuePartial bool `json:"outboundQueuePartial,omitempty"`
	// OutboundQueueInterfaces is the number of interfaces that contributed to
	// OutboundQueue (the covered-interface count, W6-04).
	OutboundQueueInterfaces int `json:"outboundQueueInterfaces,omitempty"`
	// ConnFailuresPerSec: connection attempts that failed (TCPv4 plus TCPv6).
	// DiscardedPerSec: inbound packets dropped with no error, all adapters
	// summed. OutErrorsPerSec: outbound packets that failed, all adapters summed.
	ConnFailuresPerSec *float64 `json:"connFailuresPerSec,omitempty"`
	DiscardedPerSec    *float64 `json:"discardedPerSec,omitempty"`
	OutErrorsPerSec    *float64 `json:"outErrorsPerSec,omitempty"`
	// DiscardedPartial and OutErrorsPartial mark those sums as covering only some
	// adapters: the host has more than the followed cap, or an adapter had no
	// valid reading, so the total is not a complete machine-wide reading (BL-138).
	// The Interfaces counts say how many adapters each sum covers.
	DiscardedPartial    bool            `json:"discardedPartial,omitempty"`
	DiscardedInterfaces int             `json:"discardedInterfaces,omitempty"`
	OutErrorsPartial    bool            `json:"outErrorsPartial,omitempty"`
	OutErrorsInterfaces int             `json:"outErrorsInterfaces,omitempty"`
	States              []TCPStateCount `json:"states,omitempty"`
	// StatesTruncated says the TCP table exceeded the checked byte/row ceiling
	// and could not be read completely: States is partial or absent, never an
	// unlabeled complete count (W6-03).
	StatesTruncated bool `json:"statesTruncated,omitempty"`
	// Owners are the processes holding the most sockets, from the same table
	// read as States (BL-817). At most tcpTopOwners entries, busiest first.
	// When StatesTruncated is true the ranking covers only the part of the
	// table that was scanned, so it may not be the true top.
	Owners []TCPOwner `json:"owners,omitempty"`
	// DynamicPorts is the dynamic port range and the TIME_WAIT connections on it
	// (BL-818, dynports.go). Absent unless "host.tcpports" is switched on.
	DynamicPorts *TCPDynamicPorts `json:"dynamicPorts,omitempty"`
}

// TCPOwner is one process's socket count. Only the owning process id and the
// state are read from the table: no address or port, no process name.
type TCPOwner struct {
	PID         uint32 `json:"pid"` // never 0: rows Windows reports with owner 0 are not counted
	Count       uint32 `json:"count"`
	TimeWait    uint32 `json:"timeWait,omitempty"`
	Established uint32 `json:"established,omitempty"`
}

type TCPStateCount struct {
	State uint8  `json:"state"` // numeric MIB_TCP_STATE, never an address
	Count uint32 `json:"count"`
}

type ASPNETGroup struct {
	RequestsQueued      *float64 `json:"requestsQueued,omitempty"`
	RequestsCurrent     *float64 `json:"requestsCurrent,omitempty"`
	RequestsRejected    *float64 `json:"requestsRejected,omitempty"`
	RequestWaitTimeMs   *float64 `json:"requestWaitTimeMs,omitempty"`
	ApplicationRestarts *float64 `json:"applicationRestarts,omitempty"`
}

type MemPressureGroup struct {
	HardFaultsPerSec  *float64 `json:"hardFaultsPerSec,omitempty"`
	PoolPagedBytes    *uint64  `json:"poolPagedBytes,omitempty"`
	PoolNonPagedBytes *uint64  `json:"poolNonPagedBytes,omitempty"`
	PageFileUsagePct  *float64 `json:"pageFileUsagePct,omitempty"`
	// PagesPerSec is all paging traffic (in plus out); PageFaultsPerSec counts
	// every fault, hard or soft. Standby, Modified and Free are the memory
	// lists: standby is the file cache Windows can hand back, modified waits to
	// be written, free is truly empty. Together they say whether low "available"
	// memory is harmless cache or real pressure.
	PagesPerSec      *float64 `json:"pagesPerSec,omitempty"`
	PageFaultsPerSec *float64 `json:"pageFaultsPerSec,omitempty"`
	StandbyBytes     *uint64  `json:"standbyBytes,omitempty"`
	ModifiedBytes    *uint64  `json:"modifiedBytes,omitempty"`
	FreeBytes        *uint64  `json:"freeBytes,omitempty"`
	// PageFileUsagePeakPct is the highest page-file use since boot (% Usage Peak, PK-COUNTERS C28).
	PageFileUsagePeakPct *float64 `json:"pageFileUsagePeakPct,omitempty"`
	// TimeSync is the Windows Time service's view of the clock (PK-COUNTERS C05). It rides in this group's query only to
	// avoid a new PDH query; absent where the counters do not exist.
	TimeSync *TimeSync `json:"timeSync,omitempty"`
}

// TimeSync holds the Windows Time service counters (Server 2016 and later). Every value is absolute (no sign), as Windows
// reports it. A large OffsetUs means the clock has drifted from its time source (Kerberos fails past 5 minutes); a jump
// after a gap points at a paused VM.
type TimeSync struct {
	OffsetUs      *float64 `json:"offsetUs,omitempty"`      // Computed Time Offset, microseconds
	FreqAdjustPpb *float64 `json:"freqAdjustPpb,omitempty"` // Clock Frequency Adjustment (PPB), parts per billion
	RoundtripUs   *float64 `json:"roundtripUs,omitempty"`   // NTP Roundtrip Delay, microseconds
}

type VMGroup struct {
	StealPct     *float64 `json:"stealPct,omitempty"`
	BalloonBytes *uint64  `json:"balloonBytes,omitempty"`
}

type DumpsGroup struct {
	Dumps []DumpEntry `json:"dumps,omitempty"`
	// Truncated/Unreadable carry the scan's own coverage (W12-06): a capped or
	// partly unreadable scan is not a complete newest-first catalogue. Additive
	// and omitted when the scan was complete, so old rows decode unchanged.
	Truncated  bool `json:"truncated,omitempty"`
	Unreadable int  `json:"unreadable,omitempty"`
}

type DumpEntry struct {
	Name   string    `json:"name"` // file name only, never content
	Size   int64     `json:"size"`
	MTime  time.Time `json:"mtime"`
	Target string    `json:"target,omitempty"`
}

// SQLLogGroup carries what the Blackbox host reads from the SQL Server files on
// disk: the ERRORLOG and the system_health event files. It needs no SQL login
// and no SQL right (the host recorder runs as LocalSystem and opens the files).
// Numbers and fixed words only. No message text, no login or host names, no file
// paths, no query text is ever kept (internal/blackbox/sqllog.go says how).
type SQLLogGroup struct {
	Errors []SQLLogEvent    `json:"errors,omitempty"`
	Health []SQLHealthEvent `json:"health,omitempty"`
	// Truncated says the per-poll byte budget stopped the ERRORLOG read with more
	// still unread; the cursor continues next poll, so it is a late read, not a gap.
	Truncated bool `json:"truncated,omitempty"`
	// Unreadable counts log files that could not be read this time (access
	// refused, not a plain file). Missing, never 0.
	Unreadable uint32 `json:"unreadable,omitempty"`
	// Lost marks an ERRORLOG that was cycled while its old tail could not be
	// found, so some lines are missing for good.
	Lost uint64 `json:"lost,omitempty"`
	// HealthUnavailable says the system_health files cannot be read on this host
	// ("not available"); it never falls back to a SQL right.
	HealthUnavailable bool `json:"healthUnavailable,omitempty"`

	// commit/pending carry the acknowledgement, same rule as EventsGroup: the read
	// position moves only when the recorder has durably written the sample.
	commit  *sqlLogCommitted
	pending sqlLogCursors
}

// SQL ERRORLOG event kinds (a fixed enum).
const (
	SQLLogKindError    = "error"    // an "Error: N, Severity: S, State: T" line
	SQLLogKindStartup  = "startup"  // SQL Server is starting
	SQLLogKindShutdown = "shutdown" // SQL Server is terminating
	SQLLogKindSlowIO   = "slowio"   // I/O requests taking longer than N seconds
	// SQLLogKindMessage is an informational message of the fixed allowlist (sqllog_errorlog.go,
	// sqlLogMessages: 17890 memory paged out, 3197/3198 I/O frozen/resumed, 17883/17884/17887/17888/17891
	// non-yielding or deadlocked schedulers, 844 buffer latch wait, 5144/5145 autogrow, 18264/18265 backup
	// completed). Only Number, Count and T are set: these lines carry no severity or state.
	SQLLogKindMessage = "message"
)

// SQLLogEvent is one kind of ERRORLOG event, counted. Numbers and enums only.
type SQLLogEvent struct {
	Instance string    `json:"instance"` // MSSQLSERVER or the instance name
	Kind     string    `json:"kind"`
	Number   uint32    `json:"number,omitempty"`   // error number (error) or allowlisted message number (message)
	Severity uint8     `json:"severity,omitempty"` // error severity
	State    uint8     `json:"state,omitempty"`    // error state
	Database uint32    `json:"database,omitempty"` // numeric database id (slowio)
	Seconds  uint32    `json:"seconds,omitempty"`  // slowio: the limit the message names
	Count    uint32    `json:"count"`
	T        time.Time `json:"t"` // latest, UTC
	// RepeatedHour marks a line stamped in the hour that happens twice at the end of daylight saving: T is
	// resolved by log order (first or second pass), but the stamp alone cannot say which.
	RepeatedHour bool `json:"repeatedHour,omitempty"`
}

// SQL system_health event kinds (a fixed enum).
const (
	SQLHealthDeadlock = "deadlock"
	SQLHealthLongWait = "longwait"
	SQLHealthNonYield = "nonyield"
	SQLHealthSlowIO   = "slowio"
	SQLHealthError    = "error"
)

// SQLHealthEvent is one kind of system_health event, counted. No event text.
type SQLHealthEvent struct {
	Instance string    `json:"instance"`
	Kind     string    `json:"kind"`
	Count    uint32    `json:"count"`
	MaxMs    uint64    `json:"maxMs,omitempty"` // longest wait or I/O stall named
	T        time.Time `json:"t"`
}
