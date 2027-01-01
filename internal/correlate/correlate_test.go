package correlate

import (
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/investigate"
)

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func at(min int) time.Time { return t0.Add(time.Duration(min) * time.Minute) }

func f(v float64) *float64 { return &v }

// input is an hour of minute samples; the comparison window is 10:00 to 10:30 and the incident 10:30 to 11:00. edit changes a sample.
func input(edit func(min int, s *blackbox.Sample)) Input {
	in := Input{Incident: investigate.Window{Start: at(30), End: at(60)}, Reference: investigate.Window{Start: at(0), End: at(30)}}
	in.Host.IntervalSeconds = 60
	for m := 0; m <= 60; m++ {
		s := blackbox.Sample{T: at(m), CPU: f(10)}
		if edit != nil {
			edit(m, &s)
		}
		in.Samples = append(in.Samples, s)
		in.Host.Samples = append(in.Host.Samples, investigate.HostSample{T: s.T, CPU: s.CPU})
	}
	return in
}

func suspect(t *testing.T, r Result, id string) Suspect {
	t.Helper()
	for _, s := range r.Suspects {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("no suspect %s", id)
	return Suspect{}
}

func want(t *testing.T, r Result, id, verdict, key string) Suspect {
	t.Helper()
	s := suspect(t, r, id)
	if s.Verdict != verdict || s.Key != key {
		t.Errorf("%s: verdict %q key %q (%s), want %q key %q", id, s.Verdict, s.Key, s.Why, verdict, key)
	}
	return s
}

func TestACollectionThatWasNotRecordedIsNeverRuledOut(t *testing.T) {
	r := Run(input(nil))
	want(t, r, "hostCpu", RuledOut, "")
	for _, id := range []string{"hostMemory", "hostDisk", "network", "webRequests", "appPool", "crashDump", "serverChange", "sqlBlocking", "sqlPlanChange",
		"sqlQueryCost", "sqlDeadlock", "sqlLogin", "sqlErrors", "redis", "mongo"} {
		want(t, r, id, CannotTell, "")
	}
}

func TestQuietReadingsRuleOut(t *testing.T) {
	in := input(func(m int, s *blackbox.Sample) {
		s.MemCommitPct, s.DiskMs = f(40), f(2)
		s.TCP = &blackbox.TCPGroup{RetransmitsPerSec: f(0)}
		s.HTTP = &blackbox.HTTPGroup{Pools: []blackbox.AppPoolWAS{{Pool: "api", Recycles: f(3), WorkerFailures: f(0)}},
			Queues: []blackbox.HTTPQueue{{Pool: "api", CurrentQueueSize: f(0)}}}
		s.IISLog = quietLog()
		s.CLR = &blackbox.CLRGroup{Targets: []blackbox.CLRTarget{{Target: "api", PctTimeInGC: f(1)}}}
		s.SQLHost = &blackbox.SQLHostGroup{Instances: []blackbox.SQLHostInstance{{Instance: "MSSQLSERVER", MemoryGrantsPending: f(0)}}}
		s.RedisLog = &blackbox.DBLogGroup{}
		s.Dumps = &blackbox.DumpsGroup{}
		s.SQLLog = &blackbox.SQLLogGroup{Errors: []blackbox.SQLLogEvent{{Kind: "error", Number: 8957, Severity: 10, Count: 1, T: s.T}}}
		s.Redis = &blackbox.RedisGroup{State: blackbox.RedisOK}
		s.MongoOps = &blackbox.MongoOpsGroup{State: blackbox.MongoOK}
		s.Facts = &blackbox.FactsGroup{OS: "Windows"}
		if m == 5 { // an ordinary event before the incident: the event log is being read
			s.Events = &blackbox.EventsGroup{Events: []blackbox.EventEntry{{Channel: 1, EventID: 7036, Level: 4, Count: 1, T: s.T}}}
		}
	})
	// A reading after the incident, so the facts stand on both sides.
	in.Samples = append(in.Samples, blackbox.Sample{T: at(70), Facts: &blackbox.FactsGroup{OS: "Windows"}})
	for m := 0; m <= 60; m++ {
		for _, k := range []string{"blocking", "qhash", "deadlocks"} {
			in.SQL = append(in.SQL, blackbox.SQLSample{T: at(m), Kind: k})
		}
	}
	in.SQLAfter = []blackbox.SQLSample{{T: at(70), Kind: "deadlocks"}}
	r := Run(in)
	for _, s := range r.Suspects {
		// Redis and MongoDB are never ruled out: the recording does not say which of their reads ran.
		if s.ID == "redis" || s.ID == "mongo" {
			if s.Verdict != CannotTell {
				t.Errorf("%s: %s, want cannot_tell", s.ID, s.Verdict)
			}
			continue
		}
		if s.Verdict != RuledOut {
			t.Errorf("%s: %s (%s), want ruled out", s.ID, s.Verdict, s.Why)
		}
	}
	// The same quiet recording with a part that could not be read rules nothing out.
	in.Partial, in.PartialSQL = true, true
	for _, s := range Run(in).Suspects {
		if s.Verdict != CannotTell {
			t.Errorf("partial %s: %s, want cannot_tell", s.ID, s.Verdict)
		}
	}
}

func TestAHoleInTheReadingsStopsARuleOut(t *testing.T) {
	r := Run(input(func(m int, s *blackbox.Sample) {
		if m < 40 || m > 50 {
			s.MemCommitPct = f(40)
		}
	}))
	want(t, r, "hostMemory", CannotTell, "")
}

func TestHostSuspectsAreNamedWithTheirKey(t *testing.T) {
	in := input(func(m int, s *blackbox.Sample) {
		s.MemCommitPct, s.DiskMs = f(50), f(3)
		priv := uint64(1 << 20)
		cpu := 5.0
		if m >= 40 {
			s.CPU, s.MemCommitPct, s.DiskMs = f(97), f(95), f(80)
			priv, cpu = uint64(1<<20)*uint64(m), 90
		}
		s.Procs = []blackbox.ProcRow{{Name: "w3wp.exe", CPUPct: &cpu, Private: &priv}}
		rec := 1.0
		if m >= 45 {
			rec = 2
		}
		s.HTTP = &blackbox.HTTPGroup{Pools: []blackbox.AppPoolWAS{{Pool: "API", Recycles: &rec}}}
		if m >= 42 {
			s.Dumps = &blackbox.DumpsGroup{Dumps: []blackbox.DumpEntry{{Name: "w3wp.1.dmp", Target: "w3wp.exe", MTime: at(42)}}}
		}
	})
	for i := range in.Host.Samples {
		in.Host.Samples[i].Procs = []investigate.HostProc{{Name: "w3wp.exe", CPUPct: in.Samples[i].Procs[0].CPUPct}}
	}
	r := Run(in)
	cpu := want(t, r, "hostCpu", Named, "w3wp.exe")
	if r.Onset == nil || !r.Onset.Equal(at(40)) || cpu.AfterOnsetSeconds == nil || *cpu.AfterOnsetSeconds != 0 {
		t.Errorf("onset %v, after %v", r.Onset, cpu.AfterOnsetSeconds)
	}
	want(t, r, "hostMemory", Named, "w3wp.exe")
	want(t, r, "hostDisk", Named, "")
	pool := want(t, r, "appPool", Named, "api")
	if pool.AfterOnsetSeconds == nil || *pool.AfterOnsetSeconds != 300 {
		t.Errorf("pool after onset %v, want 300", pool.AfterOnsetSeconds)
	}
	want(t, r, "crashDump", Named, "w3wp.exe")
}

func TestBlockingIsNamedByTheHeadQueryAndLinkedToItsStatistics(t *testing.T) {
	in := input(nil)
	head := "0x00AABBCCDDEEFF11"
	for m := 30; m <= 60; m++ {
		s := blackbox.SQLSample{T: at(m), Kind: "blocking"}
		if m >= 35 {
			s.Blocking = bbsql.ChainDepth([]bbsql.Blocking{
				{SPID: 60, Blocker: 55, WaitMs: 40000, BlockerQHash: &head},
				{SPID: 70, Blocker: 60, WaitMs: 39000},
			})
		}
		in.SQL = append(in.SQL, s, blackbox.SQLSample{T: at(m), Kind: "qhash", QHashes: []bbsql.QHash{{Hash: head, MaxElapsedUs: 41_000_000, PlanChange: m == 34, Plans: 2}}})
	}
	r := Run(in)
	s := want(t, r, "sqlBlocking", Named, head)
	var linked int
	for _, e := range s.Evidence {
		if e.Collection == "qhash" {
			linked++
		}
	}
	if linked != 2 || len(s.Evidence) > MaxEvidence {
		t.Errorf("linked %d of %d: %+v", linked, len(s.Evidence), s.Evidence)
	}
	want(t, r, "sqlPlanChange", Named, head)
}

func TestQueryCostNeedsARiseAgainstAReadComparisonWindow(t *testing.T) {
	hot, steady := "0x0000000000000001", "0x0000000000000002"
	in := input(nil)
	for m := 0; m <= 60; m++ {
		cpu := uint64(100_000)
		if m >= 30 {
			cpu = 30_000_000
		}
		in.SQL = append(in.SQL, blackbox.SQLSample{T: at(m), Kind: "qhash", QHashes: []bbsql.QHash{{Hash: hot, CPUUs: cpu, Execs: 4}, {Hash: steady, CPUUs: 20_000_000, Execs: 4}}})
	}
	want(t, Run(in), "sqlQueryCost", Named, hot)
	noRef := in
	noRef.SQL = nil
	for _, s := range in.SQL {
		if !s.T.Before(at(30)) {
			noRef.SQL = append(noRef.SQL, s)
		}
	}
	want(t, Run(noRef), "sqlQueryCost", CannotTell, "")
}

func TestErrorLogRedisAndMongo(t *testing.T) {
	in := input(func(m int, s *blackbox.Sample) {
		s.SQLLog = &blackbox.SQLLogGroup{}
		if m == 41 {
			s.SQLLog.Errors = []blackbox.SQLLogEvent{
				{Kind: "error", Number: 18456, Severity: 14, State: 8, Count: 30, T: at(41)},
				{Kind: "error", Number: 1205, Severity: 13, Count: 1, T: at(41)},
				{Kind: "error", Number: 824, Severity: 24, Count: 1, T: at(41)},
			}
		}
	})
	in.Rows = []RowEvent{{T: at(44), Kind: "redisSlow", Key: "KEYS", Ms: 900}, {T: at(45), Kind: "mongoOp", Key: "query COLLSCAN", Ms: 12000}, {T: at(5), Kind: "redisSlow", Key: "GET", Ms: 5000}}
	r := Run(in)
	want(t, r, "sqlLogin", Named, "18456")
	want(t, r, "sqlDeadlock", Named, "1205")
	want(t, r, "sqlErrors", Named, "824")
	want(t, r, "redis", Named, "KEYS")
	want(t, r, "mongo", Named, "query COLLSCAN")
}

func TestAServerChangeAroundTheIncidentIsNamed(t *testing.T) {
	r := Run(input(func(m int, s *blackbox.Sample) {
		state := "running"
		if m >= 45 {
			state = "stopped"
		}
		if m%15 == 0 {
			s.Facts = &blackbox.FactsGroup{Services: []blackbox.ServiceFact{{Name: "W3SVC", State: state, Start: "auto"}}}
		}
	}))
	want(t, r, "serverChange", Named, "service-state W3SVC")
}

// BL-1178: a Redis stall and a SQL wait in one minute are both named and linked.
func TestBL1178RedisStallAndSQLWaitInTheSameMinuteAreLinkedAndNameBoth(t *testing.T) {
	in := input(nil)
	for m := 30; m <= 60; m++ {
		s := blackbox.SQLSample{T: at(m), Kind: "blocking"}
		if m == 44 {
			s.Blocking = bbsql.ChainDepth([]bbsql.Blocking{{SPID: 60, Blocker: 55, WaitMs: 40000}, {SPID: 70, Blocker: 60, WaitMs: 39000}})
		}
		in.SQL = append(in.SQL, s)
	}
	in.Rows = []RowEvent{{T: at(44).Add(20 * time.Second), Kind: "redisSlow", Key: "KEYS", Ms: 900}}
	r := Run(in)
	want(t, r, "redis", Named, "KEYS")
	if s := suspect(t, r, "sqlBlocking"); s.Verdict != Named {
		t.Fatalf("sqlBlocking: %s (%s)", s.Verdict, s.Why)
	}
	if len(r.Links) != 1 || r.Links[0].A != "redis" || r.Links[0].B != "sqlBlocking" || !r.Links[0].Minute.Equal(at(44)) {
		t.Fatalf("links: %+v", r.Links)
	}
}

func TestNoLinkAcrossDifferentMinutesAndRuledOutIsListed(t *testing.T) {
	in := input(func(_ int, s *blackbox.Sample) { s.MemCommitPct = f(40) })
	in.Rows = []RowEvent{{T: at(44), Kind: "redisSlow", Key: "KEYS", Ms: 900}, {T: at(50), Kind: "mongoOp", Key: "query COLLSCAN", Ms: 12000}}
	r := Run(in)
	if len(r.Links) != 0 {
		t.Errorf("links: %+v", r.Links)
	}
	found := false
	for _, id := range r.RuledOut {
		found = found || id == "hostCpu"
	}
	if !found {
		t.Errorf("ruledOut %v lacks hostCpu", r.RuledOut)
	}
	// An event exactly at the incident end belongs to the next window.
	in.Rows = []RowEvent{{T: at(60), Kind: "redisSlow", Key: "KEYS", Ms: 900}}
	want(t, Run(in), "redis", CannotTell, "")
}

// BL-1178: a suspect that names a query by fingerprint says which procedure it belongs to, only where the recorder read names,
// and marks the sentence as the host's words.
func TestBL1178SuspectNamesTheProcedureOfItsQuery(t *testing.T) {
	c := &ctx{in: Input{Objects: []blackbox.SQLSample{
		{Objects: []bbsql.QObject{{Hash: "aa", Name: "dbo.Old"}}},
		{Objects: []bbsql.QObject{{Hash: "aa", Name: "dbo.PayRun"}, {Hash: "bb"}}},
	}}}
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	got := c.objectOf("aa", at)
	if len(got) != 1 || got[0].Say != "The same query belongs to dbo.PayRun." || !got[0].HostSay || !got[0].T.Equal(at) {
		t.Fatalf("evidence %+v", got)
	}
	if c.objectOf("bb", at) != nil || c.objectOf("cc", at) != nil {
		t.Fatal("a fingerprint without a name must add nothing")
	}
}

// BL-1178: the name reaches the blocking and plan-change suspects through Run, beside the other links and within the evidence cap.
func TestBL1178BlockingHeadIsNamedByItsProcedure(t *testing.T) {
	in := input(nil)
	head := "0x00AABBCCDDEEFF11"
	for m := 30; m <= 60; m++ {
		in.SQL = append(in.SQL,
			blackbox.SQLSample{T: at(m), Kind: "blocking", Blocking: bbsql.ChainDepth([]bbsql.Blocking{{SPID: 60, Blocker: 55, WaitMs: 40000, BlockerQHash: &head}})},
			blackbox.SQLSample{T: at(m), Kind: "qhash", QHashes: []bbsql.QHash{{Hash: head, MaxElapsedUs: 41_000_000, PlanChange: m == 34, Plans: 2}}})
	}
	in.Objects = []blackbox.SQLSample{{Objects: []bbsql.QObject{{Hash: head, Name: "dbo.PayRun"}}}}
	r := Run(in)
	for _, id := range []string{"sqlBlocking", "sqlPlanChange"} {
		s := want(t, r, id, Named, head)
		var named int
		for _, e := range s.Evidence {
			if e.HostSay && e.Say == "The same query belongs to dbo.PayRun." {
				named++
			}
		}
		if named != 1 || len(s.Evidence) > MaxEvidence {
			t.Errorf("%s: named %d of %d: %+v", id, named, len(s.Evidence), s.Evidence)
		}
	}
}
