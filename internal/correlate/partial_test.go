package correlate

import (
	"testing"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/investigate"
)

// Missing or partial data is cannot_tell, never ruled_out. One case per way the recording can be partial.

func wantVerdict(t *testing.T, in Input, id, verdict string) {
	t.Helper()
	if s := suspect(t, Run(in), id); s.Verdict != verdict {
		t.Errorf("%s: %s (%s), want %s", id, s.Verdict, s.Why, verdict)
	}
}

// line is an ERRORLOG line that names nothing: proof the log was being read.
func line(min int) blackbox.SQLLogEvent {
	return blackbox.SQLLogEvent{Kind: "error", Number: 8957, Severity: 10, Count: 1, T: at(min)}
}

func TestAPartlyReadSQLLogRulesNothingOut(t *testing.T) {
	for name, edit := range map[string]func(*blackbox.SQLLogGroup){
		"unreadable": func(g *blackbox.SQLLogGroup) { g.Unreadable = 1 },
		"lost":       func(g *blackbox.SQLLogGroup) { g.Lost = 4 },
		"truncated":  func(g *blackbox.SQLLogGroup) { g.Truncated = true },
	} {
		t.Run(name, func(t *testing.T) {
			in := input(func(m int, s *blackbox.Sample) {
				s.SQLLog = &blackbox.SQLLogGroup{Errors: []blackbox.SQLLogEvent{line(m)}}
				if m == 40 {
					edit(s.SQLLog)
				}
			})
			wantVerdict(t, in, "sqlLogin", CannotTell)
			wantVerdict(t, in, "sqlErrors", CannotTell)
		})
	}
	// Groups that hold no line do not show the error log was read.
	in := input(func(_ int, s *blackbox.Sample) { s.SQLLog = &blackbox.SQLLogGroup{} })
	wantVerdict(t, in, "sqlLogin", CannotTell)
	// The health files not readable.
	in = input(func(m int, s *blackbox.Sample) {
		s.SQLLog = &blackbox.SQLLogGroup{Errors: []blackbox.SQLLogEvent{line(m)}, HealthUnavailable: m == 40}
	})
	wantVerdict(t, in, "sqlErrors", CannotTell)
}

func TestAPartlyScannedDumpFolderRulesNothingOut(t *testing.T) {
	for name, group := range map[string]blackbox.DumpsGroup{"unreadable": {Unreadable: 3}, "truncated": {Truncated: true}} {
		t.Run(name, func(t *testing.T) {
			wantVerdict(t, input(func(_ int, s *blackbox.Sample) { g := group; s.Dumps = &g }), "crashDump", CannotTell)
		})
	}
	// No scan after the incident.
	in := input(func(m int, s *blackbox.Sample) {
		if m < 58 {
			s.Dumps = &blackbox.DumpsGroup{}
		}
	})
	wantVerdict(t, in, "crashDump", CannotTell)
}

func TestPoolCountersThatAreMissingRuleNothingOut(t *testing.T) {
	wantVerdict(t, input(func(_ int, s *blackbox.Sample) {
		s.HTTP = &blackbox.HTTPGroup{Pools: []blackbox.AppPoolWAS{{Pool: "api"}}}
	}), "appPool", CannotTell)
}

func TestACutEventLogRulesNothingOut(t *testing.T) {
	in := input(func(m int, s *blackbox.Sample) {
		s.TCP = &blackbox.TCPGroup{RetransmitsPerSec: f(0)}
		s.HTTP = &blackbox.HTTPGroup{Pools: []blackbox.AppPoolWAS{{Pool: "api", Recycles: f(1), WorkerFailures: f(0)}}}
		if m == 40 {
			s.Events = &blackbox.EventsGroup{Lost: 2}
		}
	})
	wantVerdict(t, in, "network", CannotTell)
	wantVerdict(t, in, "appPool", CannotTell)
}

func TestRedisAndMongoQuietIsNeverProof(t *testing.T) {
	in := input(func(_ int, s *blackbox.Sample) {
		s.Redis = &blackbox.RedisGroup{State: blackbox.RedisOK, Denied: []string{"latency", "slowlog"}}
		s.MongoOps = &blackbox.MongoOpsGroup{State: blackbox.MongoOK, Denied: []string{"currentOp"}}
	})
	wantVerdict(t, in, "redis", CannotTell)
	wantVerdict(t, in, "mongo", CannotTell)
}

func TestDeadlocksNeedAReadingAfterTheIncident(t *testing.T) {
	in := input(nil)
	in.Incident = investigate.Window{Start: at(30), End: at(50)}
	in.SQL = []blackbox.SQLSample{{T: at(40), Kind: "deadlocks"}}
	wantVerdict(t, in, "sqlDeadlock", CannotTell)
	in.SQLAfter = []blackbox.SQLSample{{T: at(100), Kind: "deadlocks"}}
	wantVerdict(t, in, "sqlDeadlock", RuledOut)
	in.SQLAfter[0].Health = append(in.SQLAfter[0].Health, healthAt(45))
	wantVerdict(t, in, "sqlDeadlock", Named)
}

func TestAServerChangeNeedsCompleteReadingsCloseOnBothSides(t *testing.T) {
	facts := func(min int, unread ...string) blackbox.Sample {
		return blackbox.Sample{T: at(min), Facts: &blackbox.FactsGroup{OS: "Windows", Unread: unread}}
	}
	for name, c := range map[string]struct {
		samples []blackbox.Sample
		verdict string
	}{
		"both sides":            {[]blackbox.Sample{facts(10), facts(70)}, RuledOut},
		"nothing close after":   {[]blackbox.Sample{facts(10), facts(1450)}, CannotTell},
		"nothing close before":  {[]blackbox.Sample{facts(-100), facts(70)}, CannotTell},
		"a hole between":        {[]blackbox.Sample{facts(-40), facts(130)}, CannotTell},
		"a question unanswered": {[]blackbox.Sample{facts(10), facts(70, "services: denied")}, CannotTell},
	} {
		t.Run(name, func(t *testing.T) {
			in := input(nil)
			in.Samples = append(in.Samples, c.samples...)
			wantVerdict(t, in, "serverChange", c.verdict)
		})
	}
}

func TestOneSlowReadingStopsADiskOrNetworkRuleOut(t *testing.T) {
	in := input(func(m int, s *blackbox.Sample) {
		s.DiskMs, s.TCP = f(2), &blackbox.TCPGroup{RetransmitsPerSec: f(0)}
		if m == 40 {
			s.DiskMs, s.TCP = f(5000), &blackbox.TCPGroup{RetransmitsPerSec: f(500)}
		}
	})
	wantVerdict(t, in, "hostDisk", CannotTell)
	wantVerdict(t, in, "network", CannotTell)
}

func TestProcessorIsRuledOutOnlyWithAReadingInEveryMinute(t *testing.T) {
	in := input(func(m int, s *blackbox.Sample) {
		if m > 30 && m%2 == 0 {
			s.CPU = nil
		}
	})
	wantVerdict(t, in, "hostCpu", CannotTell)
}

func TestSystemHealthEventsAreRead(t *testing.T) {
	in := input(func(m int, s *blackbox.Sample) {
		if m == 40 {
			s.SQLLog = &blackbox.SQLLogGroup{Health: []blackbox.SQLHealthEvent{{Kind: blackbox.SQLHealthNonYield, Count: 3, T: at(40)}, {Kind: blackbox.SQLHealthDeadlock, Count: 1, T: at(41)}}}
		}
	})
	wantVerdict(t, in, "sqlErrors", Named)
	wantVerdict(t, in, "sqlDeadlock", Named)
}

func TestARecycleIsNotNamedAcrossAGap(t *testing.T) {
	pool := func(min int, n float64) blackbox.Sample {
		return blackbox.Sample{T: at(min), HTTP: &blackbox.HTTPGroup{Pools: []blackbox.AppPoolWAS{{Pool: "api", Recycles: f(n), WorkerFailures: f(0)}}}}
	}
	in := input(nil)
	in.Incident = investigate.Window{Start: at(1440), End: at(1470)}
	in.Samples = []blackbox.Sample{pool(0, 1), pool(1440, 2)}
	wantVerdict(t, in, "appPool", CannotTell)
}

func healthAt(min int) bbsql.HealthEvent { return bbsql.HealthEvent{Kind: "deadlock", T: at(min)} }
