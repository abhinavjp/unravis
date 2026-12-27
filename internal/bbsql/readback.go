package bbsql

import (
	"sort"
	"strings"
)

// readback.go is the small public face the READER of the sample files needs. The
// samplers write; Unravis (a different process, usually a different account)
// reads the hourly files back. Both sides must agree on the same shapes, so the
// reader checks every line against the SAME rules the writer applied: the wait
// type shape (C9), the row caps (C6) and the availability-group state domain.
// Nothing here opens a connection or touches a file.

// SampleKinds are the only "kind" values a sample line may carry, mapped to the
// most rows one line of that kind may hold (the C6 caps). A line with another
// kind, or with more rows than its cap, was not written by this program.
var SampleKinds = map[string]int{
	"requests":    CapRequests,
	"waits":       CapWaits + 1, // and the row over all types (WaitTypeAll)
	"schedulers":  CapSchedulers,
	"semaphores":  CapSemaphores,
	"tempdb":      CapTempdb,
	"filestats":   CapFileStats,
	"ag":          CapAG,
	"health":      CapHealth, // Legacy BL-790 ring-buffer recordings
	deadlocksKind: CapDeadlocks,
	"qhash":       CapQHash,
	"waiting":     CapWaiting,  // BL-792, Everything tier
	"blocking":    CapBlocking, // BL-1172, Everything tier: the full blocking chain
	"locks":       CapLocks,    // BL-792, Everything tier
	// The rest of the Everything tier (BL-792, GAP-10): the single-row kinds take no row count, so their cap is the one row.
	"pendingio": CapPendingIO, "grants": CapGrants, "workers": CapWorkers, "trans": CapTrans, "conns": CapConns, "mem": CapMem,
	"memclerks": CapMemClerks, "latches": CapLatches, "rg": CapRG, "agdetail": CapAGDetail, "perfctr": CapPerfctr,
	"facts": CapFacts, "factsdb": CapFactsDB, "factscfg": CapFactsCfg,
	// BL-793 and BL-795: the processor split, database upkeep and Agent jobs.
	cpuSplitKind: CapCPUSplit, backupsKind: CapBackups, checkdbKind: CapCheckDB, suspectKind: CapSuspect,
	jobFailsKind: CapJobFails, jobsRunningKind: CapJobsRunning,
	// BL-795: global trace flags.
	traceFlagsKind: CapTraceFlags,
	// BL-1172: one object per line, one database's Query Store with at most this many plans in it.
	queryStoreKind: CapQueryStorePlans,
}

// FlagKinds are the served kinds that no profile and no check list turns on, each with the one setting that does. They are neither
// Standard nor selectable (ExtraKinds), so a door that explains why a kind was not recorded names the setting instead of the profile.
var FlagKinds = map[string]string{queryStoreKind: "sql.queryStore"}

// EventKinds are the served kinds whose rows are occurrences (system_health events) rather than readings: a line may rightly hold none.
var EventKinds = map[string]bool{"health": true, deadlocksKind: true}

// NotServedKinds are the kinds the writer can record that the reader must never serve, each with the reason. A line of such a kind is
// skipped and counted as not served, never decoded and never counted as damaged. qtext is the scrubbed statement text of the busiest query
// hashes: it is written to its own file (TextSamplePath), the pull plan refuses that file, and no chart, AI tool or command reads it. Should a
// qtext line ever turn up in a numbers file, it is still not decoded, so statement text can never reach a chart line or a row.
var NotServedKinds = map[string]string{
	qtextKind: "scrubbed statement text: kept on the server, never served",
}

// WrittenKinds lists every kind the writer can put on a sample line, sorted: the Standard samplers and every registered extra, the text
// sampler and the flag kinds included. The reader's guard test walks it, so a new kind is either read back (SampleKinds) or named in NotServedKinds.
func WrittenKinds() []string {
	seen := map[string]bool{}
	for k := range FlagKinds {
		seen[k] = true
	}
	registryMu.Lock()
	for _, e := range registry {
		seen[e.kind] = true
	}
	registryMu.Unlock()
	extraMu.Lock()
	for _, e := range extraRegistry {
		seen[e.kind] = true
	}
	extraMu.Unlock()
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ValidQHash checks the fixed fingerprints, including recordings that predate
// the optional plan fingerprint. BL-1172: a row claiming a new record with no
// longest-execution figure to back it, or a plan creation time before the
// unix epoch, is refused; recordings that predate the longest-execution
// fields (NewRecord false, MaxElapsedUs and PlanCreated zero) still pass.
// BL-1172 item 11: PlanChange with no plan hash is refused, and so is Plans
// of 1 or less (when set) or above CapQHash (the writer keeps at most that many pairs). A PlanChange row is exactly what Decode emits
// for a flip: no interval figures, not a new record, a known plan creation time.
func ValidQHash(q QHash) bool {
	return qHashRe.MatchString(q.Hash) && (q.PlanHash == "" || qHashRe.MatchString(q.PlanHash)) &&
		(!q.NewRecord || q.MaxElapsedUs > 0) && q.PlanCreated >= 0 &&
		(!q.PlanChange || (q.PlanHash != "" && q.PlanCreated > 0 && !q.NewRecord &&
			q.Execs == 0 && q.CPUUs == 0 && q.ElapsedUs == 0 && q.Reads == 0)) &&
		(q.Plans == 0 || (q.Plans >= 2 && q.Plans <= CapQHash))
}

// ValidHealthEvent says whether e is a bb:health entry the writer could have stored:
// a fixed kind, a plausible time and a duration inside the writer's bound.
func ValidHealthEvent(e HealthEvent) bool {
	switch e.Kind {
	case HealthDeadlock:
		if e.Ms != 0 {
			return false
		}
	case HealthLongWait:
		if e.Ms <= healthLongWaitMs {
			return false
		}
	default:
		return false
	}
	return !e.T.IsZero() && e.Ms < healthMaxMs
}

// ValidWaitType says whether s is a wait type the writer could have stored: the
// strict C9 shape, or the fixed sentinel for running requests.
func ValidWaitType(s string) bool {
	return s == WaitTypeRunning || waitTypeRe.MatchString(s)
}

// maxSessionID is the largest session id the engine reports: session_id and
// blocking_session_id are smallint in sys.dm_exec_requests.
const maxSessionID = 32767

// zeroQueryHash is the 8-byte "no hash" value the bb:requests statement uses for
// a blocker that has no running statement. It is turned into "unknown" (nil).
const zeroQueryHash = "0x0000000000000000"

// ValidRequests says whether r is a bb:requests row the writer could have stored:
// the wait type, and (BL-815) the head-blocker identity. A session id is 1 to
// 32767, a query hash is the strict 0x plus 16 hex digits and is never the
// all-zero hash (that is stored as nil), and a hash with no session id is
// impossible because the two come out of one packed value. Both fields nil is the
// normal case, and exactly what a recording from before BL-815 decodes to. The
// writer's own decode calls normalizeHeadBlocker, which ends in this same check.
func ValidRequests(r Requests) bool {
	if !ValidWaitType(r.WaitType) {
		return false
	}
	if !validProgress(r.Tasks, r.MaintOps, r.MaintMaxPct) || !validProgress(r.Tasks, r.RollbackOps, r.RollbackMinPct) {
		return false
	}
	if r.HeadSessionID == nil {
		return r.HeadQueryHash == nil
	}
	if *r.HeadSessionID < 1 || *r.HeadSessionID > maxSessionID {
		return false
	}
	if r.HeadQueryHash == nil {
		return true
	}
	return qHashRe.MatchString(*r.HeadQueryHash) && !strings.EqualFold(*r.HeadQueryHash, zeroQueryHash)
}

// validProgress checks a pair of BL-819 or BL-1591: a count no larger than the group,
// and a percent in 0..100 that only exists beside a non-zero count.
func validProgress(tasks, ops uint32, pct *float64) bool {
	if ops > tasks {
		return false
	}
	return pct == nil || (ops > 0 && *pct >= 0 && *pct <= 100)
}

// ValidWaits says whether w is a bb:waits row the writer could have stored: only the row
// over all types (BL-1591) may say that the statistics were cleared, and it then holds no number.
func ValidWaits(w Waits) bool {
	return ValidWaitType(w.WaitType) && (w.Cleared == 0 || (w.Cleared == 1 && w.WaitType == WaitTypeAll && w.DeltaMs == 0 && w.DeltaTasks == 0))
}

// normalizeHeadBlocker checks the head-blocker identity the statement returned and
// maps the all-zero hash (a blocker with no running statement) to nil, so
// "unknown" has exactly one stored form. Fixed error only: no value leaks.
func normalizeHeadBlocker(r *Requests) error {
	if r.HeadSessionID == nil && r.HeadQueryHash != nil {
		return errHeadBlocker
	}
	normalized := *r
	if normalized.HeadQueryHash != nil && strings.EqualFold(*normalized.HeadQueryHash, zeroQueryHash) {
		normalized.HeadQueryHash = nil
	}
	if !ValidRequests(normalized) {
		return errHeadBlocker
	}
	*r = normalized
	return nil
}

// ValidWaiting says whether w is a bb:waiting row the writer could have stored. The
// writer's own Decode calls this same function, so reader and writer cannot drift.
func ValidWaiting(w Waiting) bool { return waitTypeRe.MatchString(w.WaitType) }

// ValidBlocking says whether b is a bb:blocking row the writer could have stored (BL-1172): both session numbers in 1..32767 and
// distinct, the wait type and resource class in their fixed shapes, and each query hash either absent or the strict 0x plus 16 hex
// digits, never the all-zero hash (Decode turns that into nil, the same convention as the head-blocker hash of ValidRequests). The
// writer's own Decode calls this same function, so reader and writer cannot drift.
func ValidBlocking(b Blocking) bool {
	if b.SPID < 1 || b.SPID > maxSessionID || b.Blocker < 1 || b.Blocker > maxSessionID || b.SPID == b.Blocker {
		return false
	}
	if !waitTypeRe.MatchString(b.WaitType) || !blockClassRe.MatchString(b.Class) {
		return false
	}
	for _, h := range []*string{b.QHash, b.BlockerQHash} {
		if h != nil && (!qHashRe.MatchString(*h) || strings.EqualFold(*h, zeroQueryHash)) {
			return false
		}
	}
	return true
}

// ValidLockCount says whether l is a bb:locks row the writer could have stored: the
// type, mode and status are engine enums, kept only in their strict shapes. The writer's
// own Decode calls this same function.
func ValidLockCount(l LockCount) bool {
	return lockTypeRe.MatchString(l.Type) && lockModeRe.MatchString(l.Mode) && lockTypeRe.MatchString(l.Status)
}

// ValidSyncState says whether n is inside the availability-group state domain.
func ValidSyncState(n uint8) bool { return n <= agSyncStateMax }

// SamplePrefix and SampleSuffix frame the hourly file name: bb-sql-<hour>.ndjson.
const (
	SamplePrefix = "bb-sql-"
	SampleSuffix = ".ndjson"
)

// SampleHourLayout is the hour part of the file name.
const SampleHourLayout = hourLayout

// The validators below say whether a payload is one the writer could have stored. The reader of the sample files
// calls them on every line it decodes, so a damaged or edited line is counted corrupt and never charted. Each one
// checks only what the writer's own statement guarantees (a flag is 0 or 1, a subset count never exceeds its total, a
// name has its engine shape), so a real line can never be refused.

// ValidClerkType says whether s is a memory clerk type the writer could have stored (an engine name such as MEMORYCLERK_SQLBUFFERPOOL).
func ValidClerkType(s string) bool { return clerkTypeRe.MatchString(s) }

// ValidLatchClass says whether s is a latch class the writer could have stored (an engine name such as BUFFER).
func ValidLatchClass(s string) bool { return latchClassRe.MatchString(s) }

// ValidPendingIO: the disk requests, and the requests pending in the engine or in the operating system, are subsets of all of them.
func ValidPendingIO(p PendingIO) bool {
	return p.Disk <= p.Total && uint64(p.InOS)+uint64(p.InSQL) <= uint64(p.Total)
}

// ValidGrants: the grants still waiting are a subset of all of them, and the largest one is no larger than all together.
func ValidGrants(g Grants) bool {
	return g.Waiting <= g.Total && (g.MaxGrantedKb == nil || *g.MaxGrantedKb <= g.GrantedKb) && (g.MaxRequestedKb == nil || *g.MaxRequestedKb <= g.RequestedKb)
}

// ValidWorkers: every state count is a subset of all the workers, and the three states are different workers.
func ValidWorkers(w Workers) bool {
	return uint64(w.Running)+uint64(w.Runnable)+uint64(w.Suspended) <= uint64(w.Total) && w.Sick <= w.Total && w.Preemptive <= w.Total
}

// ValidTrans: the transactions rolling back and the implicit ones are subsets of the open ones.
func ValidTrans(t Trans) bool {
	return t.RollingBack <= t.Open && (t.Implicit == nil || *t.Implicit <= t.Open)
}

// ValidConns: the user sessions are a subset of all sessions; running, sleeping and in a transaction are subsets of the user sessions; the idle ones with an open transaction are both.
func ValidConns(c Conns) bool {
	return c.User <= c.Total && uint64(c.Running)+uint64(c.Sleeping) <= uint64(c.User) && c.InTran <= c.User &&
		(c.IdleTran == nil || (*c.IdleTran <= c.InTran && *c.IdleTran <= c.Sleeping))
}

// ValidMem: the four flags are 0 or 1 and the utilisation is a percent. The writer's own decode refuses the same values.
func ValidMem(m Mem) bool {
	return m.ProcLow <= 1 && m.VirtLow <= 1 && m.SysHighState <= 1 && m.SysLowState <= 1 && m.UtilPct <= 100
}

// ValidMemClerk: the clerk type has the engine's shape.
func ValidMemClerk(c MemClerk) bool { return ValidClerkType(c.Type) }

// ValidLatches: the latch class has the engine's shape.
func ValidLatches(l Latches) bool { return ValidLatchClass(l.Class) }

// ValidResourcePool: the three deltas exist together or not at all (they come from one earlier reading of the same pool).
func ValidResourcePool(r ResourcePool) bool {
	return (r.CPUMs == nil) == (r.GrantTimeouts == nil) && (r.CPUMs == nil) == (r.OOMCount == nil)
}

// ValidAGDetail: the two flags are 0 or 1 and the health is 0, 1 or 2 when the engine gave one. The writer's own decode refuses the same values.
func ValidAGDetail(r AGDetail) bool {
	return r.Local <= 1 && r.Suspended <= 1 && (r.Health == nil || *r.Health <= 2)
}

// ValidPerfCounter: the key is one of the writer's fixed counter keys; a database id is only given to a per-database counter and is at least 1.
func ValidPerfCounter(c PerfCounter) bool {
	known, perDB := PerfKeyScope(c.K)
	return known && (c.DB == nil || (perDB && *c.DB >= 1))
}

// ValidFacts: the product version has its shape and the two flags are 0 or 1. The writer's own decode refuses the same values.
func ValidFacts(f Facts) bool {
	return versionRe.MatchString(f.Version) && f.Clustered <= 1 && f.Hadr <= 1 && atMost(f.IFI, 1) &&
		(f.MemModel == nil || *f.MemModel >= 1) && (f.DumpAgeMin == nil || (*f.DumpAgeMin >= 0 && f.Dumps != nil && *f.Dumps > 0))
}

// ValidFactsDB: every option flag is 0 or 1. The writer's own decode refuses the same values.
func ValidFactsDB(d FactsDB) bool {
	return d.ReadOnly <= 1 && d.AutoClose <= 1 && d.AutoShrink <= 1 && d.AutoCreate <= 1 && d.AutoUpdate <= 1 &&
		d.RCSI <= 1 && d.QueryStore <= 1 && d.Encrypted <= 1 && atMost(d.AsyncStats, 1) && atMost(d.ForcedParam, 1) &&
		atMost(d.IsSnapshot, 1) && atMost(d.DelayedDur, 2) && atMost(d.ADR, 1) && atMost(d.TdUneven, 1)
}

// atMost: the figure is absent, or no more than top.
func atMost(v *uint8, top uint8) bool { return v == nil || *v <= top }

// PerfKeyScope says whether k is a counter key the writer can store, and whether that counter is per database (it may then carry a database id).
func PerfKeyScope(k string) (known, perDB bool) {
	for _, d := range perfDefs {
		if d.key != "" && d.key == k {
			return true, d.inst == instDB
		}
	}
	return false, false
}

// PerfKeys lists every counter key the writer can store, in the writer's own order.
func PerfKeys() []string {
	out := make([]string, 0, len(perfDefs))
	for _, d := range perfDefs {
		if d.key != "" {
			out = append(out, d.key)
		}
	}
	return out
}
