package server

import (
	"sort"
	"strconv"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// SQL charts: the SQL service's samples (requests, waits, schedulers, memory grants, tempdb,
// file stalls, availability-group state) drawn beside the host counters. Everything charted
// is a number the service already stored (C9: counts, milliseconds, pages, ids and enum
// states; no query text, login, host, program or database name). Nothing is collected here.
//
// Keys are "sqlDmv.<kind>[.<what>].<field>". A reading the service did not take is absent,
// never 0: an empty reply (nothing running, first cycle with no baseline) leaves no point.
// The wait types and databases that get a line of their own are the busiest ones over the
// window, capped, so a long window cannot make a thousand lines.

const (
	bbDmvGroup          = "sqlDmv"
	bbSQLMaxWaitLines   = 40 // wait types with their own delta lines
	bbSQLMaxReqWaitLine = 20 // wait types with their own "requests waiting" line
	bbSQLMaxDBLines     = 20 // databases with their own file-latency lines
	bbSQLMaxWaitingLine = 20 // wait types with their own "tasks waiting now" line (bb:waiting)
	bbSQLMaxLockType    = 12 // lock resource types with their own count line (bb:locks)
	bbSQLMaxLockDB      = 10 // databases with their own lock count line (bb:locks)
	sqlPageBytes        = 8192
)

// bbSQLRead is one read of the SQL samples for a window.
type bbSQLRead struct {
	Samples []blackbox.SQLSample
	Report  blackbox.SQLReadReport
	// Failed: the read stopped early (timeout, cancel, key refused, throttled); Samples holds what was read.
	Failed bool
	// Families are the key families of the SQL extras that were asked for (memClerks, perfBuffer and so on); none means the plain answer.
	Families map[string]bool
	// Cards are the samples the five SQL Server cards read, and States the newest state line of the window; only when they were asked for.
	Cards  []blackbox.SQLSample
	States *blackbox.SQLCheckStates
}

// bbSeriesSQL says what the SQL part of the answer rests on, so the view can say why a
// SQL line is missing (service off, folder locked, recorder too old) instead of drawing nothing.
type bbSeriesSQL struct {
	Files       int  `json:"files"`
	Samples     int  `json:"samples"`
	Missing     int  `json:"missing"`
	Dropped     int  `json:"dropped"`
	Corrupt     int  `json:"corrupt"`
	NotServed   int  `json:"notServed,omitempty"` // lines skipped on purpose (bbsql.NotServedKinds: query text), never damage
	Torn        int  `json:"torn"`
	Truncated   int  `json:"truncated"` // samples the service cut at its row cap
	Locked      bool `json:"locked,omitempty"`
	Unsupported bool `json:"unsupported,omitempty"`
	Limited     bool `json:"limited,omitempty"`
	Newer       bool `json:"newer,omitempty"`
	Failed      bool `json:"failed,omitempty"`
	// BL-1004: the heaviest statements of the window and what they rest on (blackbox_sqltop.go), and what the deadlock
	// markers rest on (blackbox_sqldeadlocks.go): deadlocksTotal markers in the window, of which the oldest deadlocksCut
	// were left out of markers[]. deadlocksTotal counts markers, not deadlocks: a deadlock marker is one exact deadlock time,
	// but a deadlock-seen marker is one counter reading above 0, which can stand for several deadlocks in that interval.
	// Hashes, numbers, times and fixed words only.
	TopStatements      []bbTopStatement `json:"topStatements"`
	TopStatementsState string           `json:"topStatementsState"`
	DeadlocksState     string           `json:"deadlocksState"`
	DeadlocksCut       int              `json:"deadlocksCut"`
	DeadlocksTotal     int              `json:"deadlocksTotal"`
	// BL-1175: who held others up in the window, from the bb:blocking readings (session numbers, numbers and times only).
	HeadBlockers      []blackbox.SQLHeadBlocker `json:"headBlockers"`
	HeadBlockersState string                    `json:"headBlockersState"`
	// RowsByKind counts the good samples of the window per kind (BL-1173): the coverage doors say from it which kinds hold data.
	RowsByKind map[string]int `json:"rowsByKind,omitempty"`
	// Checks are the five SQL Server cards (BL-1330): only when sqlChecks was asked for, and only where SQL Server is or was recorded.
	Checks []blackbox.SQLCheckCard `json:"checks,omitempty"`
	// CPUPoints is the drawing of the processor card, in the answer's own buckets.
	CPUPoints []blackbox.SQLCPUPoint `json:"cpuPoints,omitempty"`
}

func bbSQLSummary(in *bbSQLRead) *bbSeriesSQL {
	if in == nil {
		return nil
	}
	r := in.Report
	out := &bbSeriesSQL{Files: r.Files, Samples: len(in.Samples), Missing: r.Missing, Dropped: r.Dropped, Corrupt: r.Corrupt, NotServed: r.NotServed, Torn: r.Torn,
		Locked: r.Locked, Unsupported: r.Unsupported, Limited: r.Limited, Newer: r.Newer, Failed: in.Failed, RowsByKind: r.Kinds}
	for _, s := range in.Samples {
		if s.Truncated {
			out.Truncated++
		}
	}
	out.TopStatements, out.TopStatementsState = bbTopStatements(in.Samples)
	bbTopObjects(out.TopStatements, r.Objects)
	if out.TopStatementsState == bbSQLStateRows && (r.Limited || in.Failed) {
		// The read stopped at its byte, line or hour limit, or part way: the ranking rests on a shorter span than the window, so
		// its totals are low, as when a sample was cut at the service's row cap.
		out.TopStatementsState = bbSQLStateCut
	}
	out.HeadBlockers, out.HeadBlockersState = blackbox.SQLHeadBlockers(in.Samples)
	if (out.HeadBlockersState == blackbox.SQLHeadsRows || out.HeadBlockersState == blackbox.SQLHeadsNone) && (r.Limited || in.Failed) {
		out.HeadBlockersState = blackbox.SQLHeadsCut
	}
	out.DeadlocksState = bbSQLStateNotRecord // the series build fills it from the file times and the host counter
	return out
}

// topKeys returns the keys of m with the biggest totals, at most n, in a fixed order.
func topKeys[K ~string | ~uint64](m map[K]float64, n int) map[K]bool {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]] != m[keys[j]] {
			return m[keys[i]] > m[keys[j]]
		}
		return keys[i] < keys[j]
	})
	if len(keys) > n {
		keys = keys[:n]
	}
	out := make(map[K]bool, len(keys))
	for _, k := range keys {
		out[k] = true
	}
	return out
}

// addSQLSeries adds the SQL samples to the buckets and counts them in the group cover.
func addSQLSeries(bk *bbBuckets, cover map[string]*bbSeriesGroupCover, in *bbSQLRead) {
	if in == nil {
		return
	}
	c := cover[bbDmvGroup]
	// Which wait types and databases get lines of their own: the busiest over the window.
	waitMs := map[string]float64{}
	reqTasks := map[string]float64{}
	dbStall := map[uint64]float64{}
	waitingTasks := map[string]float64{}
	lockType := map[string]float64{}
	lockDB := map[uint64]float64{}
	queryCPU := map[string]float64{}
	queryLongest := map[string]float64{}
	queryPlan := map[string]float64{}
	for _, s := range in.Samples {
		for _, q := range s.QHashes {
			queryCPU[querySeriesKey(q)] += float64(q.CPUUs)
			if r := blackbox.SQLQueryLongestRank(q); r > queryLongest[querySeriesKey(q)] {
				queryLongest[querySeriesKey(q)] = r
			}
			if r := blackbox.SQLQueryPlanRank(q); r > queryPlan[querySeriesKey(q)] {
				queryPlan[querySeriesKey(q)] = r
			}
		}
		for _, w := range s.Waiting {
			waitingTasks[w.WaitType] += float64(w.Tasks)
		}
		for _, l := range s.Locks {
			lockType[l.Type] += float64(l.Count)
			lockDB[uint64(l.DB)] += float64(l.Count)
		}
		for _, w := range s.Waits {
			waitMs[w.WaitType] += float64(w.DeltaMs)
		}
		for _, r := range s.Requests {
			reqTasks[r.WaitType] += float64(r.Tasks)
		}
		for _, f := range s.FileStats {
			dbStall[uint64(f.DatabaseID)] += float64(f.ReadStallMs) + float64(f.WriteStallMs)
		}
	}
	waitKeep := topKeys(waitMs, bbSQLMaxWaitLines)
	reqKeep := topKeys(reqTasks, bbSQLMaxReqWaitLine)
	dbKeep := topKeys(dbStall, bbSQLMaxDBLines)
	waitingKeep := topKeys(waitingTasks, bbSQLMaxWaitingLine)
	lockTypeKeep := topKeys(lockType, bbSQLMaxLockType)
	lockDBKeep := topKeys(lockDB, bbSQLMaxLockDB)
	queryKeep := topKeys(queryCPU, blackbox.SQLQueryCostPairs)
	for k, r := range queryLongest {
		if r == 0 {
			delete(queryLongest, k)
		}
	}
	longestKeep := topKeys(queryLongest, blackbox.SQLQueryLongestPairs) // chosen apart from the CPU set: see blackbox.SQLQueryCostPairs
	for k, r := range queryPlan {
		if r == 0 {
			delete(queryPlan, k)
		}
	}
	planKeep := topKeys(queryPlan, blackbox.SQLQueryPlanPairs) // a third set, chosen apart too

	add := func(key string, s blackbox.SQLSample, v float64) { bk.add(bbDmvGroup+"."+key, s.T, v) }
	defer addSQLExtraSeries(bk, in) // after every other line, so the extras can never push the plain ones out of the key budget
	addHealthSeries(bk, in.Samples)
	for _, s := range in.Samples {
		if c != nil {
			c.Read++
			if s.Truncated {
				c.Partial++
			}
		}
		switch s.Kind {
		case "requests":
			// The service writes no rows when nothing was running (a snapshot has no baseline to wait for), so no rows is a
			// real reading of zero, not a missing one.
			var tasks, blocked, heads, maxWait, maxBlock float64
			seen := map[string]bool{}
			for _, r := range s.Requests {
				tasks += float64(r.Tasks)
				blocked += float64(r.Blocked)
				heads += float64(r.HeadBlockers)
				maxWait = maxF(maxWait, float64(r.MaxWaitMs))
				maxBlock = maxF(maxBlock, float64(r.MaxBlockMs))
				if reqKeep[r.WaitType] {
					seen[r.WaitType] = true
					add("requestsByWait."+r.WaitType+".tasks", s, float64(r.Tasks))
				}
			}
			for w := range reqKeep {
				if !seen[w] {
					add("requestsByWait."+w+".tasks", s, 0) // this wait type had no request at that moment
				}
			}
			add("requests.tasks", s, tasks)
			add("requests.blocked", s, blocked)
			add("requests.headBlockers", s, heads)
			add("requests.maxWaitMs", s, maxWait)
			add("requests.maxBlockMs", s, maxBlock)
		case "waits":
			// A sample with rows had a baseline, and the service writes no row for an idle wait type: a kept wait type missing
			// from it waited 0. A sample with no rows is ambiguous (first cycle, counter reset, or all idle): left missing.
			seen := map[string]bool{}
			for _, w := range s.Waits {
				if waitKeep[w.WaitType] {
					seen[w.WaitType] = true
					add("waits."+w.WaitType+".deltaMs", s, float64(w.DeltaMs))
					add("waits."+w.WaitType+".deltaTasks", s, float64(w.DeltaTasks))
				}
			}
			if len(s.Waits) > 0 {
				for w := range waitKeep {
					if !seen[w] {
						add("waits."+w+".deltaMs", s, 0)
						add("waits."+w+".deltaTasks", s, 0)
					}
				}
			}
		case "schedulers":
			if s.Schedulers != nil {
				add("schedulers.currentTasks", s, float64(s.Schedulers.CurrentTasks))
				add("schedulers.runnableTasks", s, float64(s.Schedulers.RunnableTasks))
			}
		case "semaphores":
			for _, r := range s.Semaphores {
				if r.PoolID == nil || *r.PoolID < 0 || r.ResourceSemaphoreID < 0 {
					continue // an unreadable identity is missing, never pool 0
				}
				id := "pool" + strconv.Itoa(int(*r.PoolID)) + "sem" + strconv.Itoa(int(r.ResourceSemaphoreID))
				add("semaphores."+id+".grantees", s, float64(r.Grantees))
				add("semaphores."+id+".waiters", s, float64(r.Waiters))
				if r.Forced != nil {
					add("semaphores."+id+".forced", s, float64(*r.Forced))
				}
				if r.Timeouts != nil {
					add("semaphores."+id+".timeouts", s, float64(*r.Timeouts))
				}
			}
		case "tempdb":
			if s.Tempdb != nil {
				add("tempdb.internalBytes", s, float64(s.Tempdb.InternalPages)*sqlPageBytes)
				add("tempdb.userBytes", s, float64(s.Tempdb.UserPages)*sqlPageBytes)
			}
		case "filestats":
			if len(s.FileStats) == 0 {
				continue
			}
			type tot struct{ rStall, wStall, reads, writes float64 }
			var all tot
			byDB := map[uint64]*tot{}
			for _, f := range s.FileStats {
				all.rStall += float64(f.ReadStallMs)
				all.wStall += float64(f.WriteStallMs)
				all.reads += float64(f.Reads)
				all.writes += float64(f.Writes)
				db := uint64(f.DatabaseID)
				if dbKeep[db] {
					t := byDB[db]
					if t == nil {
						t = &tot{}
						byDB[db] = t
					}
					t.rStall += float64(f.ReadStallMs)
					t.wStall += float64(f.WriteStallMs)
					t.reads += float64(f.Reads)
					t.writes += float64(f.Writes)
				}
			}
			latency := func(prefix string, t tot) {
				if t.reads > 0 {
					add(prefix+"readLatencyMs", s, t.rStall/t.reads)
				}
				if t.writes > 0 {
					add(prefix+"writeLatencyMs", s, t.wStall/t.writes)
				}
			}
			latency("fileStats.", all)
			add("fileStats.reads", s, all.reads)
			add("fileStats.writes", s, all.writes)
			for db, t := range byDB {
				latency("fileStats.db"+strconv.FormatUint(db, 10)+".", *t)
			}
		case "waiting":
			addWaitingSeries(s, waitingKeep, add)
		case "blocking":
			addBlockingSeries(s, add)
		case "locks":
			addLocksSeries(s, lockTypeKeep, lockDBKeep, add)
		case "qhash":
			for _, q := range s.QHashes {
				key := querySeriesKey(q)
				if queryKeep[key] {
					for field, v := range blackbox.SQLQueryCostFigures(q) {
						add(key+"."+field, s, v)
					}
				}
				if longestKeep[key] {
					for field, v := range blackbox.SQLQueryLongestFigures(q) {
						add(key+"."+field, s, v)
					}
				}
				if planKeep[key] {
					for field, v := range blackbox.SQLQueryPlanFigures(q) {
						add(key+"."+field, s, v)
					}
				}
			}
		case "ag":
			if len(s.AG) == 0 {
				continue
			}
			var n, notSync, syncing, synced, other float64
			for _, r := range s.AG {
				n++
				switch r.SyncState {
				case 0:
					notSync++
				case 1:
					syncing++
				case 2:
					synced++
				default:
					other++ // reverting, initializing
				}
			}
			add("ag.databases", s, n)
			add("ag.notSynchronizing", s, notSync)
			add("ag.synchronizing", s, syncing)
			add("ag.synchronized", s, synced)
			add("ag.other", s, other)
		}
	}
}

func querySeriesKey(q bbsql.QHash) string {
	key := "qhash." + q.Hash
	if q.PlanHash != "" {
		key += "." + q.PlanHash
	}
	return key
}

// addWaitingSeries draws one bb:waiting sample (BL-792): the tasks waiting right now. The
// statement groups by wait type, so a sample with no rows means nothing was waiting, a real
// zero (the line only exists when the read succeeded); no sample means no point. A kept wait
// type missing from a sample that was not cut at its row cap waited 0. A cut sample (the
// smallest groups are the ones dropped) draws no zero for a missing type. The distinct-blocker
// count is not summed across wait types, because one blocker can sit under several of them.
func addWaitingSeries(s blackbox.SQLSample, keep map[string]bool, add func(string, blackbox.SQLSample, float64)) {
	var tasks, blocked, maxWait, maxBlock float64
	seen := map[string]bool{}
	for _, w := range s.Waiting {
		tasks += float64(w.Tasks)
		blocked += float64(w.Blocked)
		maxWait = maxF(maxWait, float64(w.MaxMs))
		maxBlock = maxF(maxBlock, float64(w.MaxBlockMs))
		if keep[w.WaitType] {
			seen[w.WaitType] = true
			add("waitingByType."+w.WaitType+".tasks", s, float64(w.Tasks))
		}
	}
	if !s.Truncated {
		for w := range keep {
			if !seen[w] {
				add("waitingByType."+w+".tasks", s, 0)
			}
		}
	}
	add("waiting.tasks", s, tasks) // a cut sample keeps the busiest groups: a lower bound, counted as partial in the report
	if s.Truncated {
		return // the dropped groups are the smallest, so a blocked count or a longest wait could sit in them: draw none
	}
	add("waiting.blocked", s, blocked)
	add("waiting.maxWaitMs", s, maxWait)
	add("waiting.maxBlockMs", s, maxBlock)
}

// addBlockingSeries draws one bb:blocking sample (BL-1172) through the shared SQLBlockingFigures function
// (internal/blackbox/sqlblocking_figures.go): tasks and distinct chains (heads) blocked, the longest wait and the
// deepest chain, the busiest head blockers and the query fingerprint of the ones whose query is known, and the
// resource classes blocked tasks were on. That function already carries its own top-5-heads and truncated-sample
// rules, so this only draws what it gives, never inventing a zero for a key it left out.
func addBlockingSeries(s blackbox.SQLSample, add func(string, blackbox.SQLSample, float64)) {
	for k, v := range blackbox.SQLBlockingFigures(&s) {
		add(k, s, v)
	}
}

// addLocksSeries draws one bb:locks sample (BL-792): how many locks exist, how many of them are
// not granted (a request that waits or converts), and the busiest resource types and databases.
// An empty sample is zero locks, a real reading; a cut sample draws no zero for a missing key.
func addLocksSeries(s blackbox.SQLSample, typeKeep map[string]bool, dbKeep map[uint64]bool, add func(string, blackbox.SQLSample, float64)) {
	var total, notGranted float64
	byType := map[string]float64{}
	byDB := map[uint64]float64{}
	for _, l := range s.Locks {
		n := float64(l.Count)
		total += n
		if l.Status != "GRANT" {
			notGranted += n
		}
		if typeKeep[l.Type] {
			byType[l.Type] += n
		}
		if dbKeep[uint64(l.DB)] {
			byDB[uint64(l.DB)] += n
		}
	}
	add("locks.total", s, total) // a cut sample keeps the biggest groups: a lower bound, counted as partial in the report
	if !s.Truncated {            // waiters sit in small groups, which a cut drops first: never draw a made-up low count
		add("locks.notGranted", s, notGranted)
	}
	for t := range typeKeep {
		if n, ok := byType[t]; ok || !s.Truncated {
			add("locksByType."+t+".count", s, n)
		}
	}
	for db := range dbKeep {
		if n, ok := byDB[db]; ok || !s.Truncated {
			add("locksByDb.db"+strconv.FormatUint(db, 10)+".count", s, n)
		}
	}
}

// healthBucket is what bb:health events add up to inside one chart bucket.
type healthBucket struct {
	deadlocks, longWaits, longWaitMax float64
	longWaitKnown                     bool
}

// addHealthSeries draws file deadlocks and legacy bb:health samples as three lanes: deadlocks and
// long waits per bucket, and the longest long wait in a bucket. Events carry their own
// times, so they are placed where they happened. A repeat across reads or after
// a restart counts once.
// A bucket where a health sample was read but found nothing is a real zero; a bucket
// with no health sample and no event has no point (never a made-up 0).
func addHealthSeries(bk *bbBuckets, samples []blackbox.SQLSample) {
	if bk.width <= 0 || bk.n <= 0 {
		return
	}
	idx := func(t time.Time) (int, bool) {
		i := int(t.Sub(bk.start) / bk.width)
		return i, t.Sub(bk.start) >= 0 && i < bk.n
	}
	// Two copies of an instant in different zones collapse, and the larger
	// duration wins so a repeat never understates a long wait.
	type ev struct {
		kind string
		t    time.Time
	}
	seen := map[ev]uint64{}
	byBucket := map[int]*healthBucket{}
	get := func(i int) *healthBucket {
		b := byBucket[i]
		if b == nil {
			b = &healthBucket{}
			byBucket[i] = b
		}
		return b
	}
	for _, s := range samples {
		legacy := s.Kind == "health"
		if !legacy && s.Kind != "deadlocks" {
			continue
		}
		if i, ok := idx(s.T); ok && (legacy || !s.Truncated) {
			b := get(i)
			b.longWaitKnown = b.longWaitKnown || legacy
		}
		for _, e := range s.Health {
			if i, ok := idx(e.T); ok && legacy {
				get(i).longWaitKnown = true
			}
			k := ev{e.Kind, e.T.UTC()}
			seen[k] = max(seen[k], e.Ms)
		}
	}
	for k, ms := range seen {
		i, ok := idx(k.t)
		if !ok {
			continue
		}
		b := get(i)
		switch k.kind {
		case bbsql.HealthDeadlock:
			b.deadlocks++
		case bbsql.HealthLongWait:
			b.longWaits++
			b.longWaitMax = maxF(b.longWaitMax, float64(ms))
		}
	}
	for i, b := range byBucket {
		at := bk.start.Add(time.Duration(i) * bk.width)
		bk.add(bbDmvGroup+".health.deadlocks", at, b.deadlocks)
		if b.longWaitKnown {
			bk.add(bbDmvGroup+".health.longWaits", at, b.longWaits)
		}
		if b.longWaits > 0 {
			bk.add(bbDmvGroup+".health.longWaitMaxMs", at, b.longWaitMax)
		}
	}
}

func maxF(a, b float64) float64 {
	if b > a {
		return b
	}
	return a
}
