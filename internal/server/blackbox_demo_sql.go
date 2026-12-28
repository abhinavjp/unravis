package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// The demo's SQL service samples: the same hourly files the SQL service writes
// (bb-sql-<hour>.ndjson, one bbsql.SampleDoc per line), generated from the same
// curve as the host CPU so a busy stretch also shows blocking, queued memory
// grants and slower file reads. None of it is a real reading; it exists so the
// charts view and the tests read these files through the real reader.

// simSQLFiles builds the SQL sample files for a recording. cpu is the host curve:
// above 80 the demo SQL Server is "busy".
func simSQLFiles(start, end time.Time, cpu func(time.Time) float64, extras bool) map[string][]byte {
	if cpu == nil {
		cpu = func(time.Time) float64 { return 25 }
	}
	byHour := map[time.Time]*bytes.Buffer{}
	put := func(t time.Time, kind string, rows any) {
		h := t.UTC().Truncate(time.Hour)
		b := byHour[h]
		if b == nil {
			b = &bytes.Buffer{}
			byHour[h] = b
		}
		for _, d := range bbsql.SampleDocs(t, kind, false, rows) {
			doc, err := json.Marshal(d)
			if err != nil {
				return
			}
			b.Write(doc)
			b.WriteByte('\n')
		}
	}
	i32 := func(v int32) *int32 { return &v }
	for t := start.UTC().Truncate(time.Minute); !t.After(end); t = t.Add(15 * time.Second) {
		c := cpu(t)
		busy := c > 80
		running := uint32(6 + c/20)
		req := []bbsql.Requests{{WaitType: bbsql.WaitTypeRunning, Tasks: running}, {WaitType: "PAGEIOLATCH_SH", Tasks: 2, MaxWaitMs: 40}}
		if busy {
			req = append(req, bbsql.Requests{WaitType: "LCK_M_X", Tasks: 4, MaxWaitMs: 8000, Blocked: 4, HeadBlockers: 1, MaxBlockMs: 7800})
		}
		put(t, "requests", req)
		if extras {
			simSQLExtras(put, t, c, busy)
		}
		put(t, "schedulers", bbsql.Schedulers{CurrentTasks: uint32(20 + c/4), RunnableTasks: uint32(c / 20)})
		waiters := int32(0)
		if busy {
			waiters = 4
		}
		put(t, "semaphores", []bbsql.Semaphores{
			{PoolID: i32(2), ResourceSemaphoreID: 0, Grantees: 3, Waiters: waiters, Forced: i32(0), Timeouts: i32(0)},
			{PoolID: i32(2), ResourceSemaphoreID: 1, Grantees: 1, Waiters: 0},
		})
		if t.Second() == 0 {
			dMs := uint64(2000 + c*40)
			put(t, "waits", bbsql.WithMore{Payload: []bbsql.Waits{
				{WaitType: "PAGEIOLATCH_SH", DeltaMs: dMs, DeltaTasks: 40 + uint64(c)},
				{WaitType: "WRITELOG", DeltaMs: 600, DeltaTasks: 300},
				{WaitType: "LCK_M_X", DeltaMs: map[bool]uint64{true: 30000, false: 200}[busy], DeltaTasks: map[bool]uint64{true: 20, false: 3}[busy]},
			}, More: bbsql.WaitsMore{AllMs: dMs + map[bool]uint64{true: 30900, false: 1100}[busy], AllTasks: 400 + uint64(c)}})
			put(t, "tempdb", bbsql.Tempdb{InternalPages: uint64(2000 + c*20), UserPages: 5000})
			stall := uint64(40 + c*c/40)
			put(t, "filestats", []bbsql.FileStats{
				{DatabaseID: 5, FileID: 1, ReadStallMs: stall, WriteStallMs: 20, Reads: 60, Writes: 40, SizeOnDiskBytes: 1 << 30},
				{DatabaseID: 6, FileID: 1, ReadStallMs: 10, WriteStallMs: 8, Reads: 20, Writes: 15, SizeOnDiskBytes: 1 << 29},
			})
			state := uint8(2)
			if busy {
				state = 1
			}
			put(t, "ag", []bbsql.AG{{DatabaseID: 5, SyncState: state}, {DatabaseID: 6, SyncState: 2}})
			if t.Minute() == 0 {
				// The hourly deep reads (BL-810 deadlock times, BL-822 plan fingerprints): one deadlock a few minutes before the read,
				// and one query with two plans plus one recorded before plan fingerprints existed.
				put(t, "deadlocks", []bbsql.HealthEvent{{Kind: bbsql.HealthDeadlock, T: t.Add(-7 * time.Minute)}})
				put(t, "qhash", []bbsql.QHash{
					{Hash: "0x0011223344556677", PlanHash: "0xFFEEDDCCBBAA9988", Execs: 10, CPUUs: uint64(1000 + c*10), ElapsedUs: 2000, Reads: 300, ExecsCum: 100, CPUUsCum: 50000, ElapsedUsCum: 90000, ReadsCum: 9000},
					{Hash: "0x0011223344556677", Execs: 4, CPUUs: 70, ElapsedUs: 90, Reads: 10, ExecsCum: 40, CPUUsCum: 700, ElapsedUsCum: 900, ReadsCum: 100},
				})
			}
		}
	}
	out := map[string][]byte{}
	for h, b := range byHour {
		out[blackbox.SQLFileNameFor(h)] = b.Bytes()
		if extras {
			out[blackbox.SQLStateFileNameFor(h)] = simSQLCheckStates(h)
		}
	}
	return out
}

// OpenSQLFile serves a demo recording's SQL sample files the way the recorder does.
func (s *simHandle) OpenSQLFile(ctx context.Context, name string) (io.ReadCloser, error) {
	if s.bb.down != nil {
		return nil, s.bb.down
	}
	if s.bb.sqlLocked {
		return nil, &blackbox.ReadError{Kind: blackbox.ReadUnreachable, Message: "locked", Cause: fs.ErrPermission}
	}
	data, ok := s.bb.sqlFiles[name]
	if !ok {
		return nil, &blackbox.ReadError{Kind: blackbox.ReadNotFound, Message: "No SQL samples for that hour.", Cause: fs.ErrNotExist}
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

// simSQLExtras writes the lines of the Everything profile for one 15-second tick: grants, workers and pending I/O every tick, the performance
// counters every 30 seconds, and the slower ones (memory, clerks, sessions, transactions, latches, pools, availability queues) every minute.
// A busy stretch queues memory grants, piles up pending I/O and lets a pool wait.
func simSQLExtras(put func(time.Time, string, any), t time.Time, c float64, busy bool) {
	waiting, pending, largest := uint32(0), uint32(1), uint64(350000)
	if busy {
		waiting, pending = 3, 9
	}
	put(t, "pendingio", bbsql.PendingIO{Total: pending, Disk: pending, InOS: pending / 2, InSQL: pending - pending/2})
	put(t, "grants", bbsql.WithMore{Payload: bbsql.Grants{Total: 4 + waiting, Waiting: waiting, RequestedKb: 900000, GrantedKb: 600000, UsedKb: 200000, MaxWaitMs: uint64(waiting) * 2000},
		More: bbsql.GrantsMore{MaxGrantedKb: &largest, MaxRequestedKb: &largest}})
	put(t, "workers", bbsql.Workers{Total: 200, Running: 4, Runnable: uint32(c / 10), Suspended: 150, Sick: 0, Preemptive: 2})
	if t.Second()%30 == 0 {
		put(t, "perfctr", bbsql.PerfPayload([]bbsql.PerfCounter{
			{K: "bm.ple", V: 3600}, {K: "bm.hit", V: 9900}, {K: "ss.batches", V: 1500}, {K: "mm.total", V: 8 << 20}, {K: "lk.deadlocks", V: 0},
			{K: "db.trans", V: 40}, {K: "db.logpct", V: 41}, {K: "db.trans", V: 30, DB: func() *uint32 { v := uint32(5); return &v }()},
			{K: "db.logpct", V: 77, DB: func() *uint32 { v := uint32(5); return &v }()},
		}))
	}
	if t.Second() != 0 {
		return
	}
	faults := uint64(100)
	simSQLChecks(put, t, c)
	put(t, "mem", bbsql.Mem{ProcKb: 8 << 20, UtilPct: 97, CommitAvail: 1 << 20, PageFaults: &faults, SysTotalKb: 16 << 20, SysAvailKb: 1 << 20,
		PfTotalKb: 20 << 20, PfAvailKb: 9 << 20, CacheKb: 400000, PagedKb: 90000, NonpagedKb: 60000})
	put(t, "memclerks", []bbsql.MemClerk{{Type: "MEMORYCLERK_SQLBUFFERPOOL", PagesKb: 6 << 20}, {Type: "CACHESTORE_SQLCP", PagesKb: 800000},
		{Type: bbsql.ClerkTokenPerm, PagesKb: 60000}, {Type: bbsql.ClerkXTP, PagesKb: 11000}})
	put(t, "conns", bbsql.WithMore{Payload: bbsql.Conns{Total: 80, User: 70, Running: 6, Sleeping: 60, InTran: 5, IdleTranMaxSec: 900}, More: bbsql.ConnsMore{IdleTran: 2}})
	put(t, "trans", bbsql.WithMore{Payload: bbsql.Trans{Open: 9, OldestSec: 420, RollingBack: 0}, More: bbsql.TransMore{}})
	put(t, "latches", []bbsql.Latches{{Class: "BUFFER", DeltaWaits: 40, DeltaMs: uint64(100 + c*10)}})
	zero := uint64(0)
	put(t, "rg", []bbsql.ResourcePool{
		{PoolID: 2, CPUMs: &zero, GrantTimeouts: &zero, OOMCount: &zero, UsedKb: 7 << 20, TargetKb: 8 << 20, Waiters: waiting, Active: 6}})
	sendQ, rate := uint64(5000), uint64(200)
	health := uint8(2)
	put(t, "agdetail", []bbsql.AGDetail{{DatabaseID: 5, Local: 1, Health: &health}, {DatabaseID: 5, SendQKb: &sendQ, SendRate: &rate, RedoQKb: &zero, RedoRate: &zero}})
}

// simSQLChecks writes what the five SQL Server cards read (BL-1330), at the recorder's own pace: the processor share every minute, the
// jobs and damaged pages every 5 minutes, backups and consistency checks every hour. Query Store stays off here, as it is by default.
func simSQLChecks(put func(time.Time, string, any), t time.Time, c float64) {
	sqlPct, other := uint8(min(c*0.8, 95)), uint8(3)
	idle := 100 - sqlPct - other
	put(t, "cpusplit", bbsql.CPUSplit{SQLPct: sqlPct, OtherPct: &other, IdlePct: &idle})
	demoIncidentKinds(func(kind string, rows any) { put(t, kind, rows) }, c > 50)
	if t.Minute()%5 == 0 {
		put(t, "suspect", []bbsql.SuspectPages{})
		put(t, "jobsrunning", []bbsql.JobRunning{{Job: "4d5e6f70", Seconds: 300}})
		put(t, "jobfails", []bbsql.JobFailure{{Job: "0a1b2c3d", Status: 0, StartAgo: 7200, Duration: 40}})
	}
	if t.Minute() == 0 {
		full, logOld, logNew, check := int64(9*60), int64(31*60), int64(12), int64(40)
		put(t, "backups", []bbsql.Backup{{DatabaseID: 5, Model: 1, FullMin: &full, LogMin: &logNew}, {DatabaseID: 6, Model: 1, FullMin: &full, LogMin: &logOld}})
		put(t, "checkdb", []bbsql.CheckDB{{DatabaseID: 5, AgeHours: &check}, {DatabaseID: 6, Never: 1}})
	}
}

// simSQLCheckStates is the state file of one hour: every optional check runs.
func simSQLCheckStates(hour time.Time) []byte {
	rows := []bbsql.CheckState{}
	for _, k := range bbsql.ExtraKinds() {
		rows = append(rows, bbsql.CheckState{Check: k, State: bbsql.CheckOn})
	}
	doc, err := json.Marshal(bbsql.SampleDoc{V: 1, T: hour, Kind: bbsql.CheckStateKind, Rows: rows})
	if err != nil {
		return nil
	}
	return append(doc, '\n')
}

// demoIncidentKinds are the demo rows of the incident samplers.
func demoIncidentKinds(put func(string, any), busy bool) {
	u8v := func(v uint8) *uint8 { return &v }
	noErr := int64(0)
	lastErr := int64(0)
	if busy {
		put("logreuse", []bbsql.LogReuse{{DatabaseID: 5, Wait: 4}, {DatabaseID: 6, Wait: 2}})
	} else {
		put("logreuse", []bbsql.LogReuse{{DatabaseID: 6, Wait: 2}})
	}
	connErrs, excs := []bbsql.ConnError{{Type: "ConnectionClose", Count: 3}}, []bbsql.ExceptionCount{{Error: 8134, Count: 1}}
	if busy {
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
	// Cluster, version store and memory evidence: in the busy a node goes down and memory runs short.
	state, note, down := u8v(1), "GROW", int8(0)
	offline := u8v(1)
	if busy {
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
