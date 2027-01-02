package correlate

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/investigate"
)

// What building a screen on real answers showed wrong (BL-1178): disks ruled out against a storage stall event, a peak cut out of
// the evidence, a costly query hidden by a wider window, no suspect for web requests and no reason code for "cannot tell".

func quietLog() *blackbox.IISLogGroup { return webLogOf(600, 0, 180) }

func webLogOf(requests, refused uint64, p95 uint32) *blackbox.IISLogGroup {
	return &blackbox.IISLogGroup{Sites: []blackbox.IISLogSite{{Name: "W3SVC1", SiteName: "shop",
		IISLogCounts: &blackbox.IISLogCounts{Requests: requests, Status503: refused},
		IISLogTimes:  &blackbox.IISLogTimes{Timed: requests, P95Ms: p95}, Routes: &blackbox.IISLogRoutes{}}}}
}

// quietDisk is an hour of quick disk readings with an ordinary event before the incident (so the event log is known to be read),
// and whatever events gives for one minute.
func quietDisk(events func(min int) []blackbox.EventEntry) Input {
	return input(func(m int, s *blackbox.Sample) {
		s.DiskMs = f(2)
		if m == 5 {
			s.Events = &blackbox.EventsGroup{Events: []blackbox.EventEntry{{Channel: 1, EventID: 7036, Level: 4, Count: 1, T: s.T}}}
		}
		if events != nil {
			if list := events(m); len(list) > 0 {
				s.Events = &blackbox.EventsGroup{Events: list}
			}
		}
	})
}

// run fills the host lane's events from the samples, as the doors do, and runs.
func run(in Input) Result {
	in.Host.Samples = HostSamples(in.Samples)
	return Run(in)
}

func TestAStorageStallEventNamesTheDisksWhateverTheCounters(t *testing.T) {
	disk, miniport := blackbox.EventProviderCode("disk"), blackbox.EventProviderCode("storvsc")
	if disk == 0 || miniport == 0 {
		t.Fatal("the recorder's provider table no longer lists disk and storvsc")
	}
	want(t, run(quietDisk(nil)), "hostDisk", RuledOut, "")
	for name, c := range map[string]struct {
		e   blackbox.EventEntry
		key string
	}{
		"a request timed out and was retried": {blackbox.EventEntry{Channel: 1, Provider: disk, EventID: 153, Level: 3, Count: 4}, "disk 153"},
		"the device was reset":                {blackbox.EventEntry{Channel: 1, Provider: miniport, EventID: 129, Level: 3, Count: 2}, "storvsc 129"},
		"a reset from an unlisted driver":     {blackbox.EventEntry{Channel: 1, Provider: blackbox.EventProviderUnlisted, EventID: 129, Level: 3, Count: 1}, "storage driver 129"},
	} {
		r := run(quietDisk(func(m int) []blackbox.EventEntry {
			if m != 40 && m != 44 {
				return nil
			}
			e := c.e
			e.T = at(m)
			return []blackbox.EventEntry{e}
		}))
		s := want(t, r, "hostDisk", Named, c.key)
		if len(s.Evidence) != 1 || s.Evidence[0].Collection != "events" || !s.Evidence[0].T.Equal(at(40)) || s.FirstSeen == nil || !s.FirstSeen.Equal(at(40)) ||
			!strings.Contains(s.Evidence[0].Say, fmt.Sprintf("%d time(s)", 2*c.e.Count)) || !strings.Contains(s.Evidence[0].Say, "first at 10:40:00 UTC") {
			t.Errorf("%s: evidence %+v", name, s.Evidence)
		}
		if slices.Contains(r.RuledOut, "hostDisk") {
			t.Errorf("%s: the disks are ruled out against the event", name)
		}
	}
	// The same event outside the incident window, or a time-service 129, says nothing about the disks.
	timeSvc := blackbox.EventProviderCode("Microsoft-Windows-Time-Service")
	want(t, run(quietDisk(func(m int) []blackbox.EventEntry {
		if m == 10 {
			return []blackbox.EventEntry{{Channel: 1, Provider: disk, EventID: 153, Level: 3, Count: 4, T: at(10)}}
		}
		if m == 40 && timeSvc != 0 {
			return []blackbox.EventEntry{{Channel: 1, Provider: timeSvc, EventID: 129, Level: 3, Count: 1, T: at(40)}}
		}
		return nil
	})), "hostDisk", RuledOut, "")
	// Slow counters and an event: one suspect, both kinds of reading.
	in := quietDisk(func(m int) []blackbox.EventEntry {
		if m == 41 {
			return []blackbox.EventEntry{{Channel: 1, Provider: disk, EventID: 153, Level: 3, Count: 1, T: at(41)}}
		}
		return nil
	})
	for m := 40; m < 44; m++ {
		in.Samples[m].DiskMs = f(80)
	}
	if s := want(t, run(in), "hostDisk", Named, "disk 153"); s.EvidenceTotal != 5 {
		t.Errorf("slow counters and an event: %d readings, want 5", s.EvidenceTotal)
	}
}

// Like the pool and network suspects: with no event on record, or an event log cut short, quiet counters do not rule the disks out.
func TestQuietDisksAreRuledOutOnlyWhenTheEventLogWasRead(t *testing.T) {
	none := input(func(m int, s *blackbox.Sample) { s.DiskMs = f(2) })
	if s := want(t, run(none), "hostDisk", CannotTell, ""); s.Reason != ReasonNotRecorded || !strings.Contains(s.Why, "No Windows event was recorded") {
		t.Errorf("no event at all: %q %q", s.Reason, s.Why)
	}
	cut := quietDisk(nil)
	cut.Samples[45].Events = &blackbox.EventsGroup{Truncated: true}
	if s := want(t, run(cut), "hostDisk", CannotTell, ""); s.Reason != ReasonPartial {
		t.Errorf("a cut event log: %q %q", s.Reason, s.Why)
	}
}

func TestTheEvidenceCapKeepsTheFirstReadingAndTheHighest(t *testing.T) {
	// Twenty slow disk readings, the worst at 10:55: the old cap kept 10:35 to 10:42 and lost the peak.
	in := input(func(m int, s *blackbox.Sample) {
		s.DiskMs = f(2)
		switch {
		case m == 55:
			s.DiskMs = f(900)
		case m == 50:
			s.DiskMs = f(400)
		case m >= 35 && m < 55:
			s.DiskMs = f(float64(30 + m - 35))
		}
	})
	s := want(t, run(in), "hostDisk", Named, "")
	if !s.EvidenceCut || s.EvidenceTotal != 21 || len(s.Evidence) != MaxEvidence {
		t.Fatalf("cut %v, total %d, listed %d", s.EvidenceCut, s.EvidenceTotal, len(s.Evidence))
	}
	if !s.Evidence[0].T.Equal(at(35)) || s.FirstSeen == nil || !s.FirstSeen.Equal(at(35)) {
		t.Errorf("the first reading is %s, first seen %v", s.Evidence[0].T, s.FirstSeen)
	}
	peak, second := false, false
	for i, e := range s.Evidence {
		peak, second = peak || e.T.Equal(at(55)) && strings.Contains(e.Say, "900 ms"), second || e.T.Equal(at(50))
		if i > 0 && !s.Evidence[i-1].T.Before(e.T) {
			t.Errorf("the evidence is not in time order at %d", i)
		}
	}
	if !peak || !second {
		t.Errorf("the highest readings are missing: %+v", s.Evidence)
	}
	// Nothing cut: the field says so.
	few := input(func(m int, s *blackbox.Sample) {
		s.DiskMs = f(2)
		if m >= 40 && m < 44 {
			s.DiskMs = f(80)
		}
	})
	if s := want(t, run(few), "hostDisk", Named, ""); s.EvidenceCut || s.EvidenceTotal != 4 || len(s.Evidence) != 4 {
		t.Errorf("uncut: cut %v, total %d, listed %d", s.EvidenceCut, s.EvidenceTotal, len(s.Evidence))
	}
}

// One query spikes for five minutes. The answer is the same whether the incident window around the spike is 1, 6 or 24 hours.
func TestACostlyQueryIsNamedWhateverTheLengthOfTheWindow(t *testing.T) {
	hot, steady := "0x0000000000000001", "0x0000000000000002"
	for _, hours := range []int{1, 6, 24} {
		length := time.Duration(hours) * time.Hour
		start := t0.Add(48 * time.Hour)
		spike := start.Add(length - 20*time.Minute)
		in := Input{Incident: investigate.Window{Start: start, End: start.Add(length)}, Reference: investigate.Window{Start: start.Add(-length), End: start}}
		for at := in.Reference.Start; !at.After(in.Incident.End); at = at.Add(time.Minute) {
			cpu := uint64(100_000)
			if !at.Before(spike) && at.Before(spike.Add(5*time.Minute)) {
				cpu = 45_000_000
			}
			in.SQL = append(in.SQL, blackbox.SQLSample{T: at, Kind: "qhash", QHashes: []bbsql.QHash{{Hash: hot, CPUUs: cpu, Execs: 4}, {Hash: steady, CPUUs: 20_000_000, Execs: 4}}})
		}
		s := want(t, Run(in), "sqlQueryCost", Named, hot)
		if s.EvidenceTotal != 5 || s.FirstSeen == nil || !s.FirstSeen.Equal(spike) {
			t.Errorf("%d hours: %d readings, first seen %v, want the 5 minutes from %s", hours, s.EvidenceTotal, s.FirstSeen, spike)
		}
		// The same spike in the comparison window too: the query is as heavy as usual, so it is not named.
		usual := in
		usual.SQL = slices.Clone(in.SQL)
		for i, x := range usual.SQL {
			if x.T.Equal(spike.Add(-length)) {
				usual.SQL[i].QHashes = []bbsql.QHash{{Hash: hot, CPUUs: 45_000_000, Execs: 4}}
			}
		}
		want(t, Run(usual), "sqlQueryCost", RuledOut, "")
	}
}

func webInput(edit func(min int, s *blackbox.Sample)) Input {
	return input(func(m int, s *blackbox.Sample) {
		s.HTTP = &blackbox.HTTPGroup{Queues: []blackbox.HTTPQueue{{Pool: "shop", CurrentQueueSize: f(0)}, {Pool: "api", CurrentQueueSize: f(0)}}}
		s.IISLog = quietLog()
		if edit != nil {
			edit(m, s)
		}
	})
}

func TestWebRequestsAreNamedRuledOutOrNotTellable(t *testing.T) {
	want(t, run(webInput(nil)), "webRequests", RuledOut, "")
	// A queue that builds up in one pool names that pool.
	s := want(t, run(webInput(func(m int, s *blackbox.Sample) {
		if m >= 40 && m < 46 {
			s.HTTP.Queues[1].CurrentQueueSize = f(float64(100 + m))
		}
	})), "webRequests", Named, "api")
	if s.EvidenceTotal != 6 || s.Evidence[0].Collection != "http" || !strings.Contains(s.Evidence[5].Say, "145 requests were waiting") {
		t.Errorf("queue evidence: %+v", s.Evidence)
	}
	// Refused requests alone name the site.
	s = want(t, run(webInput(func(m int, s *blackbox.Sample) {
		if m == 41 || m == 42 {
			s.IISLog = webLogOf(600, 30, 180)
		}
	})), "webRequests", Named, "shop")
	if s.EvidenceTotal != 2 || s.Evidence[0].Collection != "iisLog" || !strings.Contains(s.Evidence[0].Say, "30 of 600 requests") {
		t.Errorf("503 evidence: %+v", s.Evidence)
	}
	// Slow answers alone name the site, when they repeat.
	s = want(t, run(webInput(func(m int, s *blackbox.Sample) {
		if m >= 50 && m < 53 {
			s.IISLog = webLogOf(600, 0, 9000)
		}
	})), "webRequests", Named, "shop")
	if s.EvidenceTotal != 3 || !strings.Contains(s.Evidence[0].Say, "9.0 s") {
		t.Errorf("slow evidence: %+v", s.Evidence)
	}
	// A site that is always this slow and always refuses this many is not named: the marks rise with the comparison window.
	always := run(webInput(func(m int, s *blackbox.Sample) {
		s.IISLog = webLogOf(600, 2, 9000)
		s.HTTP.Queues[0].CurrentQueueSize = f(40)
	}))
	if s := want(t, always, "webRequests", CannotTell, ""); s.Reason != ReasonInconclusive {
		t.Errorf("always busy: reason %q (%s)", s.Reason, s.Why)
	}
	// One raised reading is neither named nor quiet.
	if s := want(t, run(webInput(func(m int, s *blackbox.Sample) {
		if m == 40 {
			s.HTTP.Queues[0].CurrentQueueSize = f(60)
		}
	})), "webRequests", CannotTell, ""); s.Reason != ReasonInconclusive {
		t.Errorf("one blip: reason %q", s.Reason)
	}
	// Missing data is never quiet.
	for name, c := range map[string]struct {
		edit   func(int, *blackbox.Sample)
		reason string
	}{
		"nothing recorded":  {func(_ int, s *blackbox.Sample) { s.HTTP, s.IISLog = nil, nil }, ReasonNotRecorded},
		"no request log":    {func(_ int, s *blackbox.Sample) { s.IISLog = nil }, ReasonNotRecorded},
		"no queue counters": {func(_ int, s *blackbox.Sample) { s.HTTP = nil }, ReasonNotRecorded},
		"a hole in the queues": {func(m int, s *blackbox.Sample) {
			s.HTTP = map[bool]*blackbox.HTTPGroup{false: s.HTTP}[m > 40 && m < 50]
		}, ReasonPartial},
		"a backlog in the log":   {func(m int, s *blackbox.Sample) { s.IISLog.Sites[0].Flags = []string{blackbox.IISLogFlagBehind} }, ReasonPartial},
		"a log with no duration": {func(m int, s *blackbox.Sample) { s.IISLog.Sites[0].Flags = []string{blackbox.IISLogFlagNoTime} }, ReasonPartial},
	} {
		if s := want(t, run(webInput(c.edit)), "webRequests", CannotTell, ""); s.Reason != c.reason {
			t.Errorf("%s: reason %q (%s), want %q", name, s.Reason, s.Why, c.reason)
		}
	}
}

func TestEveryCannotTellHasAReasonFromTheClosedSetAndNothingElseHasOne(t *testing.T) {
	quiet := func(m int, s *blackbox.Sample) {
		s.MemCommitPct, s.DiskMs, s.TCP = f(40), f(2), &blackbox.TCPGroup{RetransmitsPerSec: f(0)}
		s.Redis, s.MongoOps = &blackbox.RedisGroup{State: blackbox.RedisOK}, &blackbox.MongoOpsGroup{State: blackbox.MongoOK}
		if m == 5 {
			s.Events = &blackbox.EventsGroup{Events: []blackbox.EventEntry{{Channel: 1, EventID: 7036, Level: 4, Count: 1, T: s.T}}}
		}
	}
	reasons := func(r Result) map[string]string {
		out := map[string]string{}
		for _, s := range r.Suspects {
			if (s.Verdict == CannotTell) != (s.Reason != "") || s.Reason != "" && !slices.Contains(Reasons(), s.Reason) {
				t.Errorf("%s is %s with reason %q", s.ID, s.Verdict, s.Reason)
			}
			out[s.ID] = s.Reason
		}
		return out
	}
	check := func(name string, got map[string]string, want map[string]string) {
		t.Helper()
		for id, w := range want {
			if got[id] != w {
				t.Errorf("%s: %s has reason %q, want %q", name, id, got[id], w)
			}
		}
	}
	check("nothing but the processor recorded", reasons(run(input(nil))), map[string]string{"hostCpu": "", "hostMemory": ReasonNotRecorded, "hostDisk": ReasonNotRecorded,
		"webRequests": ReasonNotRecorded, "appPool": ReasonNotRecorded, "crashDump": ReasonNotRecorded, "serverChange": ReasonNotRecorded, "sqlBlocking": ReasonNotRecorded,
		"sqlDeadlock": ReasonNotRecorded, "sqlLogin": ReasonNotRecorded, "redis": ReasonNotRecorded, "mongo": ReasonNotRecorded})
	check("read and quiet", reasons(run(input(quiet))), map[string]string{"hostMemory": "", "hostDisk": "", "network": "", "redis": ReasonInconclusive, "mongo": ReasonInconclusive})
	check("a hole", reasons(run(input(func(m int, s *blackbox.Sample) {
		if m < 40 || m > 50 {
			quiet(m, s)
		}
	}))), map[string]string{"hostMemory": ReasonPartial, "hostDisk": ReasonPartial, "network": ReasonPartial})
	check("raised without reaching the mark", reasons(run(input(func(m int, s *blackbox.Sample) {
		quiet(m, s)
		if m == 40 {
			s.DiskMs, s.MemCommitPct = f(20), f(87)
		}
	}))), map[string]string{"hostMemory": ReasonInconclusive, "hostDisk": ReasonInconclusive})
	down := reasons(run(input(func(m int, s *blackbox.Sample) {
		s.Redis, s.MongoOps = &blackbox.RedisGroup{State: blackbox.RedisDown}, &blackbox.MongoOpsGroup{State: blackbox.MongoDenied}
	})))
	check("a server down or not allowed", down, map[string]string{"redis": ReasonServiceUnavailable, "mongo": ReasonNoPermission})

	stopped := input(quiet)
	stopped.Samples = stopped.Samples[:41]
	check("the recorder stopped in the window", reasons(run(stopped)), map[string]string{"hostMemory": ReasonStale, "hostDisk": ReasonStale, "redis": ReasonStale, "sqlBlocking": ReasonNotRecorded})

	locked := input(quiet)
	locked.PartialSQL, locked.SQLLocked = true, true
	check("SQL files this account may not open", reasons(run(locked)), map[string]string{"sqlBlocking": ReasonNoPermission, "sqlQueryCost": ReasonNoPermission, "hostDisk": ""})

	part := input(quiet)
	part.Partial = true
	check("part of the recording unread", reasons(run(part)), map[string]string{"hostDisk": ReasonPartial, "hostMemory": ReasonPartial})

	noRef := input(nil)
	for m := 30; m <= 60; m++ {
		noRef.SQL = append(noRef.SQL, blackbox.SQLSample{T: at(m), Kind: "qhash", QHashes: []bbsql.QHash{{Hash: "0x01", CPUUs: 30_000_000, Execs: 1}}})
	}
	check("no comparison window", reasons(run(noRef)), map[string]string{"sqlQueryCost": ReasonNoComparison, "sqlPlanChange": ""})
}

func TestTheSuspectListIsTheEnginesOwn(t *testing.T) {
	ids := IDs()
	r := Run(input(nil))
	if len(ids) != 20 || len(r.Suspects) != len(ids) || !slices.Contains(ids, "webRequests") {
		t.Fatalf("%d ids, %d suspects: %v", len(ids), len(r.Suspects), ids)
	}
	for _, s := range r.Suspects {
		if !slices.Contains(ids, s.ID) {
			t.Errorf("%s is not in IDs()", s.ID)
		}
	}
}
