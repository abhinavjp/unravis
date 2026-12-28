package correlate

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
	"api-audit-explorer/internal/investigate"
)

// BL-1178: each way a collection can be missing. None of them is ever "ruled out", and the reason names the cause and the next step.
func TestBL1178FailureStatesAreCannotTellWithTheirReason(t *testing.T) {
	down := func(redis, mongo string, every int) func(int, *blackbox.Sample) {
		return func(m int, s *blackbox.Sample) {
			s.Redis, s.MongoOps = &blackbox.RedisGroup{State: blackbox.RedisOK}, &blackbox.MongoOpsGroup{State: blackbox.MongoOK}
			if m%every == 0 {
				s.Redis.State, s.MongoOps.State = redis, mongo
			}
		}
	}
	for _, c := range []struct {
		name, id string
		in       Input
		why      []string
	}{
		{"redis switched off", "redis", input(nil), []string{"was not recorded", "coverage"}},
		{"mongo switched off", "mongo", input(nil), []string{"was not recorded", "coverage"}},
		{"redis down", "redis", input(down(blackbox.RedisDown, blackbox.MongoDown, 1)), []string{"has no Redis reading", "not answering", "redis-status"}},
		{"mongo down", "mongo", input(down(blackbox.RedisDown, blackbox.MongoDown, 1)), []string{"has no MongoDB reading", "not answering", "mongo-status"}},
		{"redis not allowed", "redis", input(down(blackbox.RedisDenied, blackbox.MongoDenied, 1)), []string{"may not read", "redis-status"}},
		{"mongo not allowed", "mongo", input(down(blackbox.RedisDenied, blackbox.MongoDenied, 1)), []string{"may not read", "mongo-status"}},
		{"redis down for part of it", "redis", input(down(blackbox.RedisDown, blackbox.MongoDown, 2)), []string{"Part of the incident window"}},
		{"redis read and quiet", "redis", input(down(blackbox.RedisOK, blackbox.MongoOK, 1)), []string{"not proof"}},
		{"sql off or stopped", "sqlBlocking", input(nil), []string{"not read through", "coverage says"}},
		{"sql off or stopped, plan", "sqlPlanChange", input(nil), []string{"coverage says"}},
		{"sql off or stopped, cost", "sqlQueryCost", input(nil), []string{"coverage says"}},
		{"sql off or stopped, deadlock", "sqlDeadlock", input(nil), []string{"coverage says"}},
	} {
		s := suspect(t, Run(c.in), c.id)
		if s.Verdict != CannotTell {
			t.Errorf("%s: %s, want cannot_tell", c.name, s.Verdict)
		}
		for _, w := range c.why {
			if !strings.Contains(s.Why, w) {
				t.Errorf("%s: why %q does not say %q", c.name, s.Why, w)
			}
		}
	}
	// No permission on the SQL files: the reason is that, not that SQL is not collected.
	in := input(nil)
	in.PartialSQL, in.SQLLocked = true, true
	r := Run(in)
	for id := range sqlOnly {
		if s := suspect(t, r, id); s.Verdict != CannotTell || s.Why != coverage.SQLLockedSay {
			t.Errorf("%s: %s %q", id, s.Verdict, s.Why)
		}
	}
	if s := suspect(t, r, "redis"); s.Why == coverage.SQLLockedSay {
		t.Error("locked SQL files are no reason for Redis")
	}
}

// Stale: the recorder stopped before or during the incident. An empty recording: nothing at all. Neither rules anything out.
func TestARecorderThatStoppedOrNeverRanRulesNothingOut(t *testing.T) {
	for name, last := range map[string]int{"stopped before the incident": 29, "stopped during the incident": 40, "never ran": -1} {
		full := input(func(m int, s *blackbox.Sample) {
			s.MemCommitPct, s.DiskMs, s.TCP = f(40), f(2), &blackbox.TCPGroup{RetransmitsPerSec: f(0)}
			s.Events, s.Dumps = &blackbox.EventsGroup{}, &blackbox.DumpsGroup{}
		})
		full.Samples, full.Host.Samples = full.Samples[:last+1], full.Host.Samples[:last+1]
		r := Run(full)
		if len(r.RuledOut) != 0 {
			t.Errorf("%s: ruled out %v", name, r.RuledOut)
		}
		for _, s := range r.Suspects {
			if s.Verdict != CannotTell || s.Why == "" {
				t.Errorf("%s: %s is %s (%q)", name, s.ID, s.Verdict, s.Why)
			}
		}
	}
	if r := Run(Input{Incident: investigate.Window{Start: at(30), End: at(60)}}); len(r.RuledOut) != 0 || len(r.Suspects) == 0 {
		t.Errorf("no input at all: %+v", r)
	}
}

// The network and pool verdicts also stand on the Windows event log. With no event anywhere the log may be off, so neither is ruled out.
func TestNoWindowsEventAtAllStopsARuleOutThatNeedsTheEventLog(t *testing.T) {
	quiet := func(events bool) Result {
		return Run(input(func(m int, s *blackbox.Sample) {
			s.TCP = &blackbox.TCPGroup{RetransmitsPerSec: f(0)}
			s.HTTP = &blackbox.HTTPGroup{Pools: []blackbox.AppPoolWAS{{Pool: "api", Recycles: f(3), WorkerFailures: f(0)}}}
			if events && m == 5 {
				s.Events = &blackbox.EventsGroup{Events: []blackbox.EventEntry{{Channel: 1, EventID: 7036, Level: 4, Count: 1, T: s.T}}}
			}
		}))
	}
	for _, id := range []string{"network", "appPool"} {
		if s := want(t, quiet(false), id, CannotTell, ""); !strings.Contains(s.Why, "No Windows event was recorded") {
			t.Errorf("%s: why %q", id, s.Why)
		}
		want(t, quiet(true), id, RuledOut, "")
	}
}
