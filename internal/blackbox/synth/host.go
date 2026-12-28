package synth

import (
	"fmt"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/blackbox"
)

func f(v float64) *float64 { return &v }
func u(v uint64) *uint64   { return &v }
func u32(v uint32) *uint32 { return &v }

// pick is quiet, or busy while on.
func pick(on bool, quiet, busy float64) float64 {
	if on {
		return busy
	}
	return quiet
}

const gb = 1 << 30

// sample builds one host sample. Every figure a journey checks is flat inside its workload, so a bucket's average is the figure
// itself; the small seeded wobble is only on figures no journey checks by value.
func (b *builder) sample(t time.Time, run string, seq uint64, first bool) blackbox.Sample {
	rec := b.rec
	blocking, spike := b.inCycle(rec.Blocking, t), b.inCycle(rec.CPUSpike, t)
	stall, slow, queue := b.inCycle(rec.RedisStall, t), b.inCycle(rec.MongoSlow, t), b.inCycle(rec.IISQueue, t)
	longQ := b.inCycle(rec.LongQuery, t)
	wobble := b.rng.Float64()
	step := float64(rec.IntervalSeconds)
	cpu := pick(spike, CPUQuiet, CPUSpike)

	s := blackbox.Sample{Run: run, Seq: seq, T: t, CPU: f(cpu)}
	s.MemAvail = u(uint64((6.0 - pick(spike, 0, 1.5) + wobble*0.05) * gb))
	s.MemCommit = u(uint64((9.0 + pick(spike, 0, 2)) * gb))
	s.MemCommitLimit = u(24 * gb)
	s.MemCommitPct = f((9.0 + pick(spike, 0, 2)) / 24 * 100)
	s.SysHandles, s.SysProcesses, s.SysThreads = u(48000), u(142), u(2100)
	s.DiskQueue = f(pick(spike, 0.2, 2.5))
	s.DiskMs = f(pick(spike, 3, 18))
	s.DiskFreePct = f(DiskFreePct)
	b.netIn += uint64(pick(queue, 2_000_000, 9_000_000) * step)
	s.NetIn, s.NetOut = u(b.netIn), u(b.netIn/3)
	if t.Second() == 0 {
		s.Volumes = []blackbox.VolumeFree{{D: "C", P: VolumeFreePct, F: 122 * gb}, {D: "D", P: 40, F: 400 * gb}}
	}
	sqlCPU := pick(spike, SQLProcQuiet, SQLProcSpike)
	s.Procs = []blackbox.ProcRow{
		{PID: 2204, Name: "sqlservr", CPUPct: f(sqlCPU), WS: u(8 * gb), Private: u(9 * gb), Handles: u32(1800), Threads: 96},
		{PID: 4120, Name: "w3wp", CPUPct: f(pick(queue, 5, 9)), WS: u(900 << 20), Private: u(1100 << 20), Handles: u32(2400), Threads: 64},
		{PID: 3310, Name: "redis-server", CPUPct: f(1), WS: u(700 << 20), Private: u(720 << 20), Handles: u32(300), Threads: 8},
		{PID: 3412, Name: "mongod", CPUPct: f(pick(slow, 2, 7)), WS: u(3 * gb), Private: u(3 * gb), Handles: u32(900), Threads: 70},
		{PID: 4, Name: "System", CPUPct: f(1), Threads: 180},
	}
	if first {
		s.ProcBaseline = true
	} else {
		starts, exits := 0, 0
		if t.Second() == 0 && t.Minute()%10 == 0 {
			starts, exits = 2, 2
		}
		s.ProcStarts, s.ProcExits = &starts, &exits
	}

	depth := pick(queue, QueueQuiet, QueueBuilt)
	s.HTTP = &blackbox.HTTPGroup{
		Queues: []blackbox.HTTPQueue{
			{Pool: Pool, CurrentQueueSize: f(depth), MaxQueueItemAge: f(pick(queue, 0, QueueAgeBuiltMs)), RejectedRequests: f(pick(queue, 0, Rejected503)),
				ArrivalRate: f(pick(queue, 40, 260)), Sites: []string{Site}},
			{Pool: QuietPool, CurrentQueueSize: f(0), MaxQueueItemAge: f(0), RejectedRequests: f(0), ArrivalRate: f(12)},
		},
		ApplicationQueueRequests: f(depth), BlockedAsyncIORequests: f(0), BlockedAsyncIORequestsPerSec: f(0),
		Pools: []blackbox.AppPoolWAS{
			{Pool: Pool, WorkerProcesses: f(1), WorkerFailures: f(0), WorkerStartupFailures: f(0), Recycles: f(0), WorkerPingFailures: f(0)},
			{Pool: QuietPool, WorkerProcesses: f(1), WorkerFailures: f(0), WorkerStartupFailures: f(0), Recycles: f(0), WorkerPingFailures: f(0)},
		},
	}
	s.IIS = &blackbox.IISGroup{Workers: []blackbox.IISWorker{
		{Pool: Pool, PID: 4120, ActiveRequests: f(pick(queue, 12, 200)), ActiveThreads: f(pick(queue, 14, 64)), PingLatencyMs: f(2)},
	}}
	s.DiskCPU = &blackbox.DiskCPUGroup{
		Disks: []blackbox.DiskSplit{{Name: "C:", ReadMs: f(pick(spike, 2, 14)), WriteMs: f(pick(spike, 3, 20)), ReadsPerSec: f(40), WritesPerSec: f(30), SplitIOPerSec: f(0)}},
		Total: &blackbox.DiskTotal{ReadMs: f(pick(spike, 2, 14)), WriteMs: f(pick(spike, 3, 20))},
		CPU: &blackbox.CPUSplit{QueueLength: f(pick(spike, 1, 14)), PrivilegedPct: f(pick(spike, 4, 12)), DPCPct: f(0.5), InterruptPct: f(0.3),
			ContextSwitchesPerSec: f(pick(spike, 9000, 42000)), MaxCorePct: f(pick(spike, 35, 100))},
	}
	s.SQLHost = &blackbox.SQLHostGroup{Instances: []blackbox.SQLHostInstance{{
		Instance: SQLInstance, BatchRequestsPerSec: f(pick(spike, 850, 2400)), UserConnections: f(120),
		LockWaitsPerSec: f(pick(blocking, 0, 14)), ProcessesBlocked: f(pick(blocking, 0, BlockedTasks)), MemoryGrantsPending: f(0),
		PageLifeExpectancy: f(3600), FreeListStallsPerSec: f(0), CompilationsPerSec: f(30), ReCompilationsPerSec: f(pick(longQ, 1, 12)),
		DeadlocksPerSec: f(0), LockWaitTimeMs: f(pick(blocking, 5, 9000)), LogFlushWaitTimeMs: f(2), ForwardedRecordsPerSec: f(0),
		AttentionsPerSec: f(0), LoginsPerSec: f(3), LogoutsPerSec: f(3), PlanCachePages: f(90000), LogUsedBytes: f(2 * gb), LogSizeBytes: f(8 * gb),
		VersionStoreBytes: f(64 << 20), TempdbFreeBytes: f(6 * gb), TargetServerMemoryBytes: f(12 * gb), TotalServerMemoryBytes: f(11 * gb), LazyWritesPerSec: f(0),
	}}}
	s.CLR = &blackbox.CLRGroup{Targets: []blackbox.CLRTarget{{
		Target: Pool, Gen0Bytes: u(48 << 20), Gen1Bytes: u(12 << 20), Gen2Bytes: u(300 << 20), LOHBytes: u(90 << 20), PctTimeInGC: f(pick(queue, 3, 21)),
		AllocBytesPerSec: f(30 << 20), ContentionPerSec: f(pick(queue, 2, 90)), Threads: f(pick(queue, 40, 64)), ExceptionsPerSec: f(pick(queue, 0, 6)),
	}}}
	s.Proc10 = &blackbox.Proc10Group{Targets: []blackbox.Proc10Target{{Target: Pool, CPUPct: f(pick(queue, 5, 9)), WorkingSet: u(900 << 20), PrivateBytes: u(1100 << 20)}}}
	s.ProcIO = &blackbox.ProcIOGroup{Targets: []blackbox.ProcIOTarget{{
		Target: Pool, IOReadBytesPerSec: f(200 << 10), IOWriteBytesPerSec: f(90 << 10), PageFileBytes: u(1200 << 20), VirtualBytes: u(40 * gb), ElapsedSec: f(t.Sub(rec.Start).Seconds() + 86400),
	}}}
	s.Events = &blackbox.EventsGroup{}
	stepD := time.Duration(rec.IntervalSeconds) * time.Second
	for _, e := range b.winEvents() {
		if !e.T.Before(t) && e.T.Before(t.Add(stepD)) {
			s.Events.Events = append(s.Events.Events, e)
		}
	}
	s.TCP = &blackbox.TCPGroup{
		RetransmitsPerSec: f(0.2), ResetsPerSec: f(0.1), OutboundQueue: f(0), ConnFailuresPerSec: f(0), DiscardedPerSec: f(0), OutErrorsPerSec: f(0),
		States: []blackbox.TCPStateCount{{State: 5, Count: uint32(pick(queue, 240, 900))}, {State: 11, Count: 12}},
	}
	// The dynamic port range and the TIME_WAIT connections on it (host.tcpports): the Windows default range, busier while requests queue.
	rangeStart, rangePorts, timeWait := uint32(49152), uint32(16384), uint32(pick(queue, 12, 2400))
	inRange := timeWait - 2
	s.TCP.DynamicPorts = &blackbox.TCPDynamicPorts{V4: &blackbox.DynamicPortUse{RangeStart: &rangeStart, RangePorts: &rangePorts, TimeWait: &timeWait, TimeWaitInRange: &inRange}}
	s.ASPNET = &blackbox.ASPNETGroup{
		RequestsQueued: f(pick(queue, 0, 150)), RequestsCurrent: f(pick(queue, 14, 260)), RequestsRejected: f(pick(queue, 0, 25)),
		RequestWaitTimeMs: f(pick(queue, 2, 8500)), ApplicationRestarts: f(0),
	}
	s.MemPressure = &blackbox.MemPressureGroup{
		HardFaultsPerSec: f(pick(spike, 3, 240)), PoolPagedBytes: u(600 << 20), PoolNonPagedBytes: u(280 << 20), PageFileUsagePct: f(12),
		PagesPerSec: f(pick(spike, 8, 900)), PageFaultsPerSec: f(1500), StandbyBytes: u(3 * gb), ModifiedBytes: u(90 << 20), FreeBytes: u(2 * gb),
		PageFileUsagePeakPct: f(19), TimeSync: &blackbox.TimeSync{OffsetUs: f(120), FreqAdjustPpb: f(-40), RoundtripUs: f(800)},
	}
	s.VM = &blackbox.VMGroup{StealPct: f(pick(spike, 0.4, 3)), BalloonBytes: u(0)}
	if !rec.DumpAt.After(t) {
		s.Dumps = &blackbox.DumpsGroup{Dumps: []blackbox.DumpEntry{{Name: DumpName, Size: DumpBytes, MTime: rec.DumpAt, Target: Pool}}}
	} else if t.Second() == 0 {
		s.Dumps = &blackbox.DumpsGroup{} // the folder was scanned and holds no dump yet
	}
	s.SQLLog = b.sqlLog(t, stepD, first)
	s.IISLog = &blackbox.IISLogGroup{CoverSec: uint32(rec.IntervalSeconds), Sites: []blackbox.IISLogSite{{ //nolint:gosec // the interval is a small positive number of seconds
		Name: SiteFolder, SiteName: Site,
		IISLogCounts: &blackbox.IISLogCounts{Requests: uint64(pick(queue, 600, 900)), Status2xx: uint64(pick(queue, 590, 580)), Status4xx: 8,
			Status5xx: uint64(pick(queue, 2, 312)), Status500: 2, Status503: uint64(pick(queue, 0, 310))},
		IISLogTimes: &blackbox.IISLogTimes{Timed: uint64(pick(queue, 600, 900)), Over1s: uint64(pick(queue, 3, 400)), Over5s: uint64(pick(queue, 0, 120)),
			Over30s: uint64(pick(queue, 0, 4)), P50Ms: uint32(pick(queue, 40, 1800)), P95Ms: uint32(pick(queue, 180, 9000)), P99Ms: uint32(pick(queue, 420, 21000)), MaxMs: uint32(pick(queue, 900, 31000))},
	}}}
	s.ExtraCounters = &blackbox.ExtraCountersGroup{Values: map[string]float64{ExtraCounterPath: pick(spike, 1, 14), `\Memory\Available MBytes`: 6144}}
	if t.Minute() == 0 && t.Second() == 0 || first {
		s.Paths = &blackbox.PathsGroup{Paths: []blackbox.PathFact{
			{Path: `C:\inetpub\logs\LogFiles`, Exists: true, Dir: true, ModT: t.Unix() - 30},
			{Path: WatchedPath, Exists: true, Size: 4096, ModT: rec.Start.Unix() - 86400},
		}}
		s.Facts = b.facts()
	}
	if !rec.RedisUnread.Has(t) {
		s.Redis = b.redis(t, stall)
	}
	s.Mongo = &blackbox.MongoGroup{
		State: blackbox.MongoOK, ServerStatusMs: 4,
		Status: &bbmongo.Status{UptimeSec: f(t.Sub(rec.Start).Seconds() + 172800), ConnCurrent: f(85), ConnAvailable: f(51115), MemResidentBytes: f(3 * gb),
			MemVirtualBytes: f(5 * gb), NetInBytesPerSec: f(90 << 10), NetOutBytesPerSec: f(400 << 10), QueryPerSec: f(pick(slow, 300, 45)), InsertPerSec: f(20),
			UpdatePerSec: f(35), DeletePerSec: f(1), GetmorePerSec: f(4), CommandPerSec: f(120), PageFaultsPerSec: f(0),
			QueueReaders: f(pick(slow, 0, 40)), QueueWriters: f(pick(slow, 0, 12)), ActiveReaders: f(pick(slow, 2, 16)), ActiveWriters: f(1), Asserts: f(0)},
		Cache: &bbmongo.Cache{CacheBytes: f(1.9 * gb), CacheDirtyBytes: f(90 << 20), CacheMaxBytes: f(3 * gb), CacheUsedPct: f(62), CacheDirtyPct: f(3),
			TicketsReadOut: f(pick(slow, 2, 128)), TicketsReadAvail: f(pick(slow, 126, 0)), TicketsWriteOut: f(1), TicketsWriteAvail: f(127)},
		Repl: &bbmongo.Repl{MyState: f(1), ElectionCount: f(0), Members: []bbmongo.Member{{Name: "member0", State: f(1), Health: f(1), LagSec: f(0), PingMs: f(0)}}},
	}
	ops := &blackbox.MongoOpsGroup{State: blackbox.MongoOK, Ops: 2, LongestMs: 300}
	if slow {
		ops.Ops, ops.LongestMs, ops.SlowCount, ops.SlowMaxMs = 9, MongoLongSecs*1000, MongoSlowCount, MongoLongSecs*1000
		ops.List = []bbmongo.Op{{OpID: 880000 + int64(seq%1000000), Op: "query", NS: "shop.orders", Secs: MongoLongSecs, Plan: "COLLSCAN", Yields: 900}}
	}
	s.MongoOps = ops
	w3 := blackbox.ServiceRow{Name: "W3SVC", State: 4}
	if !rec.DumpAt.After(t) {
		changed := rec.DumpAt.Add(20 * time.Second)
		w3.Restarts, w3.ChangedAt = 1, &changed
	}
	s.Services = &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{w3, {Name: SQLInstance, State: 4}}}
	s.HTTPErr = &blackbox.HTTPErrGroup{}
	if queue {
		s.HTTPErr = &blackbox.HTTPErrGroup{Lines: Rejected503 + 5, Status: Rejected503, Reasons: map[string]int{"QueueFull": Rejected503}, Pools: map[string]int{Pool: Rejected503}}
	}
	s.RedisLog = &blackbox.DBLogGroup{Lines: 4, Warnings: int(pick(stall, 0, 2)), SlowDisk: int(pick(stall, 0, 1))}
	s.SaltLog = &blackbox.SaltLogGroup{Lines: 6, Warnings: int(pick(stall, 0, 2)), MasterUnreachable: int(pick(stall, 0, 1))}
	s.MongoLog = &blackbox.DBLogGroup{Lines: 20, SlowOps: int(pick(slow, 0, MongoSlowCount))}
	s.NetCore = &blackbox.NetCoreGroup{Rows: []blackbox.NetCoreRow{{
		Name: NetProgram, PID: 5210, CPUPct: f(pick(queue, 4, 11)), WorkingSet: f(420 << 20), GCHeapBytes: f(180 << 20), Gen0Bytes: f(16 << 20), Gen1Bytes: f(6 << 20),
		Gen2Bytes: f(120 << 20), LOHBytes: f(30 << 20), PctTimeInGC: f(2), AllocBytesPerSec: f(12 << 20), ExceptionsPerSec: f(0), ContentionPerSec: f(1), Threads: f(34),
		ThreadQueueLength: f(pick(queue, 0, 45)), RequestsPerSec: f(pick(queue, 80, 30)), RequestsCurrent: f(pick(queue, 6, 140)), RequestsFailedTotal: f(0),
		CurrentConnections: f(60), RequestsQueued: f(pick(queue, 0, 110)),
	}}}
	s.IISSites = &blackbox.IISSitesGroup{Rows: []blackbox.IISSiteRow{{
		Name: Site, CurrentConnections: f(pick(queue, 120, 800)), RequestsPerSec: f(pick(queue, 40, 60)), ReceivedBytesPerSec: f(80 << 10),
		SentBytesPerSec: f(600 << 10), NotFoundPerSec: f(0.2), UptimeSec: f(t.Sub(rec.Start).Seconds() + 86400),
	}}}
	return s
}

// winEvents are the Windows events of the recording: an application hang while the IIS queue builds and the crash that left the dump.
func (b *builder) winEvents() []blackbox.EventEntry {
	return []blackbox.EventEntry{
		{Channel: 2, Provider: blackbox.EventProviderCode("Application Hang"), EventID: 1002, Level: 3, Count: 1, T: b.rec.IISQueue.From.Add(2 * time.Minute)},
		{Channel: 2, Provider: blackbox.EventProviderCode("Application Error"), EventID: 1000, Level: 2, Count: 1, T: b.rec.DumpAt},
	}
}

// sqlLog is the SQL error log block: written only when the log has something new, as the recorder does. The first sample of a run
// carries the startup line; the blocking freeze leaves lock time-outs (error 1222) and a long wait.
func (b *builder) sqlLog(t time.Time, step time.Duration, first bool) *blackbox.SQLLogGroup {
	in := func(e time.Time) bool { return !e.Before(t) && e.Before(t.Add(step)) }
	g := &blackbox.SQLLogGroup{}
	if first {
		g.Errors = append(g.Errors, blackbox.SQLLogEvent{Instance: SQLInstance, Kind: blackbox.SQLLogKindStartup, Count: 1, T: t.Add(-48 * time.Hour)})
	}
	if e := b.rec.Blocking.From.Add(3 * time.Minute); in(e) {
		g.Errors = append(g.Errors, blackbox.SQLLogEvent{Instance: SQLInstance, Kind: blackbox.SQLLogKindError, Number: 1222, Severity: 16, State: 51, Database: 5, Count: 4, T: e})
	}
	if in(b.rec.LongWaitAt) {
		g.Health = append(g.Health, blackbox.SQLHealthEvent{Instance: SQLInstance, Kind: blackbox.SQLHealthLongWait, Count: 1, MaxMs: 31000, T: b.rec.LongWaitAt})
	}
	if len(g.Errors) == 0 && len(g.Health) == 0 {
		return nil
	}
	return g
}

func (b *builder) facts() *blackbox.FactsGroup {
	return &blackbox.FactsGroup{
		OS: FactsOS, DotNetRelease: 533320, IIS: "10.0", SQL: map[string]string{SQLInstance: "16.0.4135.4"}, TimeZone: "UTC",
		BootTime:       b.rec.Start.Add(-72 * time.Hour).Format(time.RFC3339),
		LinkMbps:       []blackbox.LinkFact{{Name: "Ethernet0", Mbps: 10000}},
		Services:       []blackbox.ServiceFact{{Name: "W3SVC", State: "running", Start: "auto"}, {Name: SQLInstance, State: "running", Start: "auto"}},
		Certs:          []blackbox.CertFact{{Subject: "CN=" + Site, Thumbprint: "0A1B2C3D4E5F60718293A4B5C6D7E8F901234567", NotAfter: b.rec.Start.AddDate(0, 6, 0).Format(time.RFC3339)}},
		Hotfixes:       []string{"KB5031364", "KB5032198"},
		ScheduledTasks: &blackbox.SetFact{Count: 61, Hash: "5f2a"}, Firewall: &blackbox.SetFact{Count: 240, Hash: "91c0"}, DNS: &blackbox.SetFact{Count: 2, Hash: "77aa"},
		IISBindings: &blackbox.SetFact{Count: 3, Hash: "c4d1"}, IISPools: &blackbox.SetFact{Count: 2, Hash: "0e9b"},
	}
}

// redis builds the Redis block through the recorder's own INFO, keyspace, command-statistics and client-list parsers, from the text
// a Redis server answers with.
func (b *builder) redis(t time.Time, stall bool) *blackbox.RedisGroup {
	up := int64(t.Sub(b.rec.Start).Seconds()) + 259200
	blocked := int(pick(stall, 0, RedisBlockedStall))
	info := bbredis.ParseInfo(fmt.Sprintf("# Server\r\nredis_version:7.2.4\r\nuptime_in_seconds:%d\r\n# Clients\r\nconnected_clients:42\r\nblocked_clients:%d\r\n"+
		"# Memory\r\nused_memory:734003200\r\nused_memory_rss:786432000\r\nmaxmemory:2147483648\r\nmem_fragmentation_ratio:1.07\r\n"+
		"# Stats\r\ninstantaneous_ops_per_sec:%d\r\ntotal_commands_processed:%d\r\nrejected_connections:0\r\nevicted_keys:0\r\nkeyspace_hits:%d\r\nkeyspace_misses:%d\r\n"+
		"# Replication\r\nrole:master\r\nconnected_slaves:0\r\n# Keyspace\r\ndb0:keys=120000,expires=40000,avg_ttl=0\r\n"+
		"# Commandstats\r\ncmdstat_get:calls=%d,usec=%d,usec_per_call=4.00\r\ncmdstat_keys:calls=%d,usec=%d,usec_per_call=850000.00\r\n",
		up, blocked, int(pick(stall, RedisOpsQuiet, RedisOpsStall)), up*1200, up*1000, up*40, up*900, up*3600, up/600, up/600*RedisSlowUsec))
	g := &blackbox.RedisGroup{State: blackbox.RedisOK, Flavour: bbredis.Flavour(info), Numbers: bbredis.Numbers(info), Words: bbredis.Words(info), Cmds: bbredis.CommandStats(info)}
	bbredis.DropNoData(g.Numbers, g.Flavour)
	g.Keys, g.Expires = bbredis.Keyspace(info)
	list := ""
	for i := 0; i < 42; i++ {
		flags, idle := "N", i*20
		if i < blocked {
			flags, idle = "b", 4
		}
		list += fmt.Sprintf("id=%d addr=10.0.0.%d:5%04d flags=%s idle=%d db=0\n", i+1, i+1, i, flags, idle)
	}
	c := bbredis.CountClients(list)
	g.Clients = &c
	if stall {
		g.Slow = []bbredis.SlowEntry{{ID: t.Unix(), Unix: t.Unix(), Usec: RedisSlowUsec, Cmd: bbredis.KnownCommand("KEYS")}}
		g.Latency = []bbredis.LatencyEntry{{Event: "command", Unix: t.Unix(), Last: RedisSlowUsec / 1000, Max: RedisSlowUsec/1000 + 50}}
	}
	return g
}
