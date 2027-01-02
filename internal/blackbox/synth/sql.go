package synth

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// sqlFiles appends lines to the hourly files of the SQL service, one open file at a time.
type sqlFiles struct {
	path string
	f    *os.File
	w    *bufio.Writer
}

func (s *sqlFiles) flush() error {
	if s.f == nil {
		return nil
	}
	err := s.w.Flush()
	if cerr := s.f.Close(); err == nil {
		err = cerr
	}
	s.f, s.w, s.path = nil, nil, ""
	return err
}

// line writes one reading the way the SQL service does: its bbsql.SampleDocs, each with a newline.
func (s *sqlFiles) line(path string, t time.Time, kind string, rows any) error {
	if path != s.path {
		if err := s.flush(); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // a path under the test's own folder
		if err != nil {
			return err
		}
		s.f, s.w, s.path = f, bufio.NewWriterSize(f, 1<<16), path
	}
	for _, doc := range bbsql.SampleDocs(t, kind, false, rows) {
		data, err := json.Marshal(doc)
		if err != nil {
			return err
		}
		if _, err = s.w.Write(append(data, '\n')); err != nil {
			return err
		}
	}
	return nil
}

func i32(v int32) *int32   { return &v }
func i64(v int64) *int64   { return &v }
func u8(v uint8) *uint8    { return &v }
func str(v string) *string { return &v }

// writeSQL writes the SQL service's files at the service's own pace (bbsql.BaseInterval and the slower intervals of each sampler).
// The service is its own Windows service, so it keeps sampling through the recorder's restart and gap.
func (b *builder) writeSQL() error {
	rec := b.rec
	dir := filepath.Join(rec.Dir, blackbox.SQLDataSubdir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	out := &sqlFiles{}
	var cum [3]bbsql.QHash // running totals of the three queries
	var failed error
	for t := rec.Start; t.Before(rec.End) && failed == nil; t = t.Add(bbsql.BaseInterval) {
		el := t.Sub(rec.Start)
		every := func(d time.Duration) bool { return el%d == 0 }
		put := func(kind string, rows any) {
			if failed == nil {
				rec.SQLKinds[kind]++
				failed = out.line(bbsql.SamplePath(dir, t), t, kind, rows)
			}
		}
		blocking, spike := b.inCycle(rec.Blocking, t), b.inCycle(rec.CPUSpike, t)
		waited := uint64(0)
		if blocking {
			waited = BlockBaseWaitMs + uint64((el%Cycle - rec.Blocking.From.Sub(rec.Start)).Milliseconds()) //nolint:gosec // inside the blocking window, so never negative
		}

		req := []bbsql.Requests{{WaitType: bbsql.WaitTypeRunning, Tasks: uint32(pick(spike, 8, 40))}, {WaitType: "PAGEIOLATCH_SH", Tasks: 2, MaxWaitMs: 40}}
		chain, waiting := []bbsql.Blocking{}, []bbsql.Waiting{{WaitType: "PAGEIOLATCH_SH", Tasks: 2, MaxMs: 40}}
		if blocking {
			req = append(req, bbsql.Requests{WaitType: "LCK_M_X", Tasks: BlockedTasks, MaxWaitMs: waited, Blocked: BlockedTasks, HeadBlockers: 1, MaxBlockMs: waited,
				HeadSessionID: func() *uint32 { v := uint32(HeadSession); return &v }(), HeadQueryHash: str(HeadQuery)})
			// Five sessions wait behind the head; a sixth waits behind one of them.
			for i := uint32(0); i < BlockedTasks-1; i++ {
				chain = append(chain, bbsql.Blocking{SPID: 61 + i, Blocker: HeadSession, WaitType: "LCK_M_X", WaitMs: waited - uint64(i)*200, Class: "KEY", QHash: str(PlanQuery), BlockerQHash: str(HeadQuery)})
			}
			chain = append(chain, bbsql.Blocking{SPID: 70, Blocker: 61, WaitType: "LCK_M_S", WaitMs: waited - 2000, Class: "PAGE", BlockerQHash: str(PlanQuery)})
			waiting = append(waiting, bbsql.Waiting{WaitType: "LCK_M_X", Tasks: BlockedTasks - 1, MaxMs: waited, Blocked: BlockedTasks - 1, Blockers: 1, MaxBlockMs: waited},
				bbsql.Waiting{WaitType: "LCK_M_S", Tasks: 1, MaxMs: waited - 2000, Blocked: 1, Blockers: 1, MaxBlockMs: waited - 2000})
		}
		put("requests", req)
		put("blocking", chain)
		put("waiting", waiting)
		put("schedulers", bbsql.Schedulers{CurrentTasks: uint32(pick(spike, 24, 90)), RunnableTasks: uint32(pick(spike, 1, 18))})
		put("semaphores", []bbsql.Semaphores{
			{PoolID: i32(2), ResourceSemaphoreID: 0, Grantees: 3, Waiters: int32(pick(spike, 0, 4)), Forced: i32(0), Timeouts: i32(0)},
			{PoolID: i32(2), ResourceSemaphoreID: 1, Grantees: 1},
		})
		pending := uint32(pick(spike, 1, 9))
		put("pendingio", bbsql.PendingIO{Total: pending, Disk: pending, InOS: pending / 2, InSQL: pending - pending/2})
		grantWait, largest := uint32(pick(spike, 0, 3)), uint64(pick(spike, 150000, 420000))
		put("grants", bbsql.WithMore{Payload: bbsql.Grants{Total: 4 + grantWait, Waiting: grantWait, RequestedKb: 900000, GrantedKb: 600000, UsedKb: 200000, MaxWaitMs: uint64(grantWait) * 2000},
			More: bbsql.GrantsMore{MaxGrantedKb: &largest, MaxRequestedKb: &largest}})
		put("workers", bbsql.Workers{Total: 200, Running: uint32(pick(spike, 4, 16)), Runnable: uint32(pick(spike, 1, 18)), Suspended: 150, Preemptive: 2})

		if every(bbsql.ExtraEvery30s) {
			put("perfctr", perfCounters(blocking))
			put("jobsrunning", []bbsql.JobRunning{{Job: "4d5e6f70", Seconds: int64(el.Seconds()) % 3600}})
		}
		if every(bbsql.DemotedInterval) {
			b.minuteKinds(put, blocking, spike)
		}
		if every(bbsql.ExtraEvery5m) {
			put("suspect", []bbsql.SuspectPages{})
			// Two global trace flags that are often on: deadlock reports to the error log (1222) and no backup success messages (3226).
			put("traceflags", []bbsql.TraceFlag{{Flag: 1222, Status: 1, Global: 1}, {Flag: 3226, Status: 1, Global: 1}})
			put("jobfails", []bbsql.JobFailure{{Job: "0a1b2c3d", Status: 0, StartAgo: 7200 + int64(el.Seconds()), Duration: 40}})
			put("qhash", b.queries(t, &cum))
			// The legacy health kind reports the long wait once, on the read after it happened.
			health := []bbsql.HealthEvent{}
			if lw := rec.LongWaitAt; !lw.After(t) && lw.After(t.Add(-bbsql.ExtraEvery5m)) {
				health = append(health, bbsql.HealthEvent{Kind: bbsql.HealthLongWait, T: lw, Ms: 31000})
			}
			put("health", health)
			if failed == nil {
				// The statement text goes to its own file, as the service keeps it: no reader serves it.
				rec.SQLKinds["qtext"]++
				failed = out.line(bbsql.TextSamplePath(dir, t), t, "qtext", []bbsql.QText{{QHash: PlanQuery, Text: "SELECT c FROM " + StatementSentinel + " WHERE k = @p"}})
			}
		}
		if every(bbsql.ExtraEveryHr) {
			b.hourKinds(put, t)
			if failed == nil {
				failed = out.line(bbsql.StateSamplePath(dir, t), t, bbsql.CheckStateKind, checkStates())
			}
		}
		if every(bbsql.ExtraEveryDay) {
			one, zero8, one8, model, wait := uint32(1), uint8(0), uint8(1), uint8(2), int64(8)
			tempdbFiles := uint32(4)
			none := uint32(0)
			put("facts", bbsql.Facts{Version: "16.0.4135.4", EngineEdition: 3, CPUs: 8, HTRatio: 2, Schedulers: 8, MaxWorkers: 576, PhysKb: 32 << 20, TargetKb: 12 << 20, VMType: 1, UptimeSec: 172800,
				MemModel: &model, Sockets: &one, NumaNodes: &one, IFI: &one8, Dumps: &none})
			put("factsdb", []bbsql.FactsDB{
				{DatabaseID: 2, Compat: 160, Recovery: 3, PageVerify: 2, AutoCreate: 1, AutoUpdate: 1, AsyncStats: &zero8, ForcedParam: &zero8, IsSnapshot: &zero8,
					DelayedDur: &zero8, ADR: &zero8, TdFiles: &tempdbFiles, TdUneven: &zero8, TdPctGrow: &none, TdNoGrow: &none},
				{DatabaseID: 5, Compat: 160, Recovery: 1, PageVerify: 2, AutoCreate: 1, AutoUpdate: 1, RCSI: 1, QueryStore: 1, AsyncStats: &one8, ForcedParam: &zero8, IsSnapshot: &zero8, DelayedDur: &zero8, ADR: &one8},
				{DatabaseID: 6, Compat: 150, Recovery: 3, PageVerify: 2, AutoCreate: 1, AutoUpdate: 1, AutoShrink: 1}})
			put("factscfg", []bbsql.FactsCfg{{ID: 1544, Value: 12288}, {ID: 1539, Value: 8, Set: &wait}, {ID: 1538, Value: 50}})
		}
	}
	if err := out.flush(); failed == nil {
		failed = err
	}
	return failed
}

// minuteKinds are the kinds the service reads once a minute.
func (b *builder) minuteKinds(put func(string, any), blocking, spike bool) {
	put("waits", bbsql.WithMore{Payload: []bbsql.Waits{
		{WaitType: "PAGEIOLATCH_SH", DeltaMs: 2500, DeltaTasks: 60},
		{WaitType: "WRITELOG", DeltaMs: 600, DeltaTasks: 300},
		{WaitType: "LCK_M_X", DeltaMs: uint64(pick(blocking, 200, 360000)), DeltaTasks: uint64(pick(blocking, 3, 24))},
	}, More: bbsql.WaitsMore{AllMs: uint64(pick(blocking, 3400, 363200)), AllTasks: uint64(pick(blocking, 380, 400))}})
	put("tempdb", bbsql.Tempdb{InternalPages: 2000, UserPages: 5000})
	put("filestats", []bbsql.FileStats{
		{DatabaseID: 5, FileID: 1, ReadStallMs: uint64(pick(spike, 240, 2400)), WriteStallMs: 80, Reads: 60, Writes: 40, SizeOnDiskBytes: 1 << 30},
		{DatabaseID: 6, FileID: 1, ReadStallMs: 20, WriteStallMs: 15, Reads: 20, Writes: 15, SizeOnDiskBytes: 1 << 29},
	})
	put("ag", []bbsql.AG{{DatabaseID: 5, SyncState: uint8(pick(spike, 2, 1))}, {DatabaseID: 6, SyncState: 2}})
	locks := []bbsql.LockCount{{DB: 5, Type: "KEY", Mode: "X", Status: "GRANT", Count: 1200}, {DB: 5, Type: "OBJECT", Mode: "IX", Status: "GRANT", Count: 40}, {DB: 6, Type: "KEY", Mode: "S", Status: "GRANT", Count: 300}}
	if blocking {
		locks = append(locks, bbsql.LockCount{DB: 5, Type: "KEY", Mode: "X", Status: "WAIT", Count: BlockedTasks})
	}
	put("locks", locks)
	faults, zero := uint64(100), uint64(0)
	put("mem", bbsql.Mem{ProcKb: 11 << 20, UtilPct: 97, CommitAvail: 1 << 20, PageFaults: &faults, SysTotalKb: 32 << 20, SysAvailKb: 6 << 20,
		PfTotalKb: 36 << 20, PfAvailKb: 20 << 20, CacheKb: 400000, PagedKb: 90000, NonpagedKb: 60000})
	put("memclerks", []bbsql.MemClerk{{Type: "MEMORYCLERK_SQLBUFFERPOOL", PagesKb: 8 << 20}, {Type: "CACHESTORE_SQLCP", PagesKb: 800000},
		{Type: bbsql.ClerkTokenPerm, PagesKb: 60000}, {Type: bbsql.ClerkXTP, PagesKb: 11000}})
	put("conns", bbsql.WithMore{Payload: bbsql.Conns{Total: 130, User: 120, Running: uint32(pick(spike, 8, 40)), Sleeping: 70, InTran: uint32(pick(blocking, 5, 12)), IdleTranMaxSec: uint64(pick(blocking, 30, 620))}, More: bbsql.ConnsMore{IdleTran: uint32(pick(blocking, 1, 2))}})
	put("trans", bbsql.WithMore{Payload: bbsql.Trans{Open: uint32(pick(blocking, 9, 16)), OldestSec: uint64(pick(blocking, 20, 620))}, More: bbsql.TransMore{}})
	put("latches", []bbsql.Latches{{Class: "BUFFER", DeltaWaits: 40, DeltaMs: uint64(pick(spike, 300, 2100))}})
	put("rg", []bbsql.ResourcePool{{PoolID: 2, CPUMs: &zero, GrantTimeouts: &zero, OOMCount: &zero, UsedKb: 7 << 20, TargetKb: 8 << 20, Waiters: uint32(pick(spike, 0, 3)), Active: 6}})
	sendQ, rate := uint64(pick(spike, 500, 5000)), uint64(200)
	put("agdetail", []bbsql.AGDetail{{DatabaseID: 5, Local: 1, Health: u8(2)}, {DatabaseID: 5, SendQKb: &sendQ, SendRate: &rate, RedoQKb: &zero, RedoRate: &zero}})
	sqlPct := uint8(pick(spike, SQLSharePctQuiet, SQLSharePctSpike))
	other := uint8(6)
	put("cpusplit", bbsql.CPUSplit{SQLPct: sqlPct, OtherPct: &other, IdlePct: u8(100 - sqlPct - other)})
	incidentKinds(put, blocking, spike)
}

// incidentKinds are the incident samplers: an open transaction holds one log while the block runs, and the spike brings refused
// connections and deadlock errors.
func incidentKinds(put func(string, any), blocking, spike bool) {
	u8v := func(v uint8) *uint8 { return &v }
	noErr := int64(0)
	lastErr := int64(0)
	if blocking {
		put("logreuse", []bbsql.LogReuse{{DatabaseID: 5, Wait: 4}, {DatabaseID: 6, Wait: 2}})
	} else {
		put("logreuse", []bbsql.LogReuse{{DatabaseID: 6, Wait: 2}})
	}
	connErrs, excs := []bbsql.ConnError{{Type: "ConnectionClose", Count: 3}}, []bbsql.ExceptionCount{{Error: 8134, Count: 1}}
	if spike {
		connErrs = append(connErrs, bbsql.ConnError{Type: "Error", Error: 17830, Count: 14})
		excs = append(excs, bbsql.ExceptionCount{Error: 1205, Count: 6})
	}
	put("connerrors", connErrs)
	put("exceptions", excs)
	put("memnodes", []bbsql.MemNode{{Node: 0, State: "ONLINE", Schedulers: 8, MemoryNode: 0}, {Node: 64, State: "ONLINE DAC", Schedulers: 1, MemoryNode: 64}})
	put("versionstore", []bbsql.VersionStore{{DatabaseID: 5, ReservedKb: 81920}, {DatabaseID: 6}})
	put("replica", []bbsql.Replica{
		{Local: 1, Role: u8v(1), Operational: u8v(2), Connected: u8v(1), Health: u8v(2), LastError: &noErr},
		{Role: u8v(2), Connected: u8v(1), Health: u8v(1), LastError: &lastErr}})
	put("spinlocks", []bbsql.Spinlock{{Name: "LOCK_HASH", Collisions: 900, Spins: 240000, Backoffs: 30}, {Name: "SOS_CACHESTORE", Collisions: 120, Spins: 18000, Backoffs: 2}})
	put("plancache", []bbsql.PlanCache{{Type: "Adhoc", Plans: 4200, Bytes: 310 << 20, Single: 3600, SingleBytes: 250 << 20}, {Type: "Proc", Plans: 260, Bytes: 140 << 20, Single: 20, SingleBytes: 6 << 20}})
	put("vlf", []bbsql.VLF{{DatabaseID: 6, Count: 1840, Active: 12}, {DatabaseID: 5, Count: 96, Active: 3}})
	put("mirroring", []bbsql.Mirroring{{DatabaseID: 6, State: u8v(4), Role: u8v(1), Safety: u8v(2)}})
	// Cluster, version store and memory evidence: in the spike a node goes down and memory runs short.
	state, note, down := u8v(1), "GROW", int8(0)
	offline := u8v(1)
	if spike {
		offline, note, down = u8v(0), "SHRINK", 1
	}
	vote := uint32(1)
	put("quorum", []bbsql.Quorum{
		{Type: 2, State: 1, MemberType: u8v(0), MemberState: state, Votes: &vote},
		{Type: 2, State: 1, MemberType: u8v(0), MemberState: offline, Votes: &vote},
		{Type: 2, State: 1, MemberType: u8v(2), MemberState: state, Votes: &vote}})
	put("clusternodes", []bbsql.ClusterNode{{Status: 0, Owner: 1}, {Status: down}})
	put("pvs", []bbsql.PVS{{DatabaseID: 5, Kb: 614400, Aborted: 3}, {DatabaseID: 6}})
	put("membrokers", []bbsql.MemBroker{
		{Pool: 1, Type: "MEMORYBROKER_FOR_CACHE", Kb: 900000, TargetKb: 950000, Note: note},
		{Pool: 1, Type: "MEMORYBROKER_FOR_STEAL", Kb: 250000, TargetKb: 950000, Note: "STABLE"}})
	put("clockhands", []bbsql.ClockHand{
		{Type: "CACHESTORE_SQLCP", Hand: "HAND_EXTERNAL", Rounds: 2, Removed: 640},
		{Type: "CACHESTORE_OBJCP", Hand: "HAND_INTERNAL", Rounds: 1, Removed: 12}})
}

// hourKinds are the hourly reads: backups, consistency checks, the deadlock times of the last hour and one database's Query Store.
func (b *builder) hourKinds(put func(string, any), t time.Time) {
	put("backups", []bbsql.Backup{{DatabaseID: 5, Model: 1, FullMin: i64(9 * 60), LogMin: i64(12)}, {DatabaseID: 6, Model: 1, FullMin: i64(9 * 60), LogMin: i64(31 * 60)}})
	put("checkdb", []bbsql.CheckDB{{DatabaseID: 5, AgeHours: i64(40)}, {DatabaseID: 6, Never: 1}})
	dead := []bbsql.HealthEvent{}
	if d := b.rec.DeadlockAt; !d.After(t) && d.After(t.Add(-bbsql.ExtraEveryHr)) {
		dead = append(dead, bbsql.HealthEvent{Kind: bbsql.HealthDeadlock, T: d})
	}
	put("deadlocks", dead)
	put(bbsql.KindQObject, []bbsql.QObject{{Hash: PlanQuery, DatabaseID: 5, ObjectID: 1205579333, Name: "GetPriceList"}, {Hash: SpikeQuery, DatabaseID: 5, ObjectID: 1221579390}})
	put("querystore", bbsql.QueryStore{DatabaseID: 5, Outcome: bbsql.QueryStoreRead, State: u8(2), UsedMB: i64(400), MaxMB: i64(1000), Plans: []bbsql.QueryStorePlan{
		{QHash: PlanQuery, PlanID: 71, PlanCount: 2, Execs: 300, AvgUs: 9000, MaxUs: LongestRunUs, CPUAvgUs: 4000, CPUMaxUs: 900000, LastExec: t.Unix() - 30},
	}})
}

// queries is one read of the query statistics (every five minutes): the head blocker's query, the query whose plan changes at
// PlanChangeAt and whose longest run follows, and the query that uses the processor in the spike.
func (b *builder) queries(t time.Time, cum *[3]bbsql.QHash) []bbsql.QHash {
	rec := b.rec
	row := func(i int, hash, plan string, execs, cpuUs, elapsedUs, reads uint64) bbsql.QHash {
		c := &cum[i]
		c.ExecsCum, c.CPUUsCum, c.ElapsedUsCum, c.ReadsCum = c.ExecsCum+execs, c.CPUUsCum+cpuUs, c.ElapsedUsCum+elapsedUs, c.ReadsCum+reads
		return bbsql.QHash{Hash: hash, PlanHash: plan, Execs: execs, CPUUs: cpuUs, ElapsedUs: elapsedUs, Reads: reads,
			ExecsCum: c.ExecsCum, CPUUsCum: c.CPUUsCum, ElapsedUsCum: c.ElapsedUsCum, ReadsCum: c.ReadsCum}
	}
	off := rec.Start.Add(t.Sub(rec.Start) % Cycle)
	out := []bbsql.QHash{row(0, HeadQuery, "", 20, 400_000, 900_000, 5000)}
	switch {
	case off.Before(rec.PlanChangeAt):
		out = append(out, row(1, PlanQuery, PlanBefore, 300, 1_500_000, 3_000_000, 90_000))
	case off.Equal(rec.PlanChangeAt):
		// What the sampler writes for a flip: the new plan, when it was made and how many plans there are, and no interval figures.
		out = append(out, bbsql.QHash{Hash: PlanQuery, PlanHash: PlanAfter, PlanChange: true, PlanCreated: t.Unix() - 20, Plans: 2})
	default:
		q := row(1, PlanQuery, PlanAfter, 12, 2_000_000, 400_000_000, 9_000_000)
		q.PlanCreated = t.Unix() - int64(off.Sub(rec.PlanChangeAt).Seconds()) - 20
		if rec.LongQuery.Has(off) {
			q.MaxElapsedUs, q.MaxCPUUs = LongestRunUs, 900_000
			q.NewRecord = off.Equal(rec.PlanChangeAt.Add(bbsql.ExtraEvery5m))
		}
		out = append(out, q)
	}
	cpu := uint64(QuietQueryCPUUs)
	if b.inCycle(rec.CPUSpike, t) {
		cpu = SpikeQueryCPUUs
	}
	return append(out, row(2, SpikeQuery, "", 900, cpu, cpu*2, 40_000))
}

// perfCounters gives every performance counter the service can write a value, so a new counter has data without a change here. The
// lock-wait counters rise in the blocking freeze.
func perfCounters(blocking bool) any {
	var out []bbsql.PerfCounter
	for i, k := range bbsql.PerfKeys() {
		v := int64(100 + 10*i)
		if blocking {
			v += 5
		}
		out = append(out, bbsql.PerfCounter{K: k, V: v})
		if _, perDB := bbsql.PerfKeyScope(k); perDB {
			db := uint32(5)
			out = append(out, bbsql.PerfCounter{K: k, V: v / 2, DB: &db})
		}
	}
	return bbsql.PerfPayload(out)
}

// checkStates is the state file of one hour: every optional check runs.
func checkStates() []bbsql.CheckState {
	rows := []bbsql.CheckState{}
	for _, k := range bbsql.ExtraKinds() {
		rows = append(rows, bbsql.CheckState{Check: k, State: bbsql.CheckOn})
	}
	for k := range bbsql.FlagKinds { // the kinds only a setting turns on (Query Store): turned on here
		rows = append(rows, bbsql.CheckState{Check: k, State: bbsql.CheckOn})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Check < rows[j].Check })
	return rows
}
