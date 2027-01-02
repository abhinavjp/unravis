package server

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox/synth"
	"api-audit-explorer/internal/correlate"
)

// The investigation journeys the synthetic whole-stack recording adds: a Redis stall, MongoDB slow operations, an IIS queue build-up, a
// recorder restart and a stretch with one reading off. The blocking freeze, the plan change with its long query and the host spike
// with a SQL cause already have journeys (internal/clicore/cmdtree/ops_incident_journey_test.go, blackbox_suspects_test.go) and are
// not repeated here.

func (e *synthEnv) suspects(t *testing.T, w synth.Window) map[string]correlate.Suspect {
	t.Helper()
	res := e.post("/api/blackbox/"+e.id+"/suspects", `{"start":"`+w.From.Format(time.RFC3339)+`","end":"`+w.To.Format(time.RFC3339)+`"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("suspects = %d %s", res.Code, res.Body)
	}
	e.raw = append(e.raw, res.Body.String())
	var ans bbSuspectsAnswer
	decodeBody(t, res, &ans)
	out := map[string]correlate.Suspect{}
	for _, s := range ans.Suspects {
		out[s.ID] = s
	}
	return out
}

func synthVerdicts(t *testing.T, label string, got map[string]correlate.Suspect, want string, ids ...string) {
	t.Helper()
	for _, id := range ids {
		s, ok := got[id]
		if !ok || s.Verdict != want {
			t.Errorf("%s: %s = %q (%s), want %s", label, id, s.Verdict, s.Why, want)
		}
	}
}

func synthNamed(got map[string]correlate.Suspect) []string {
	var out []string
	for id, s := range got {
		if s.Verdict == correlate.Named {
			out = append(out, id)
		}
	}
	return out
}

func TestSynthInvestigationJourneys(t *testing.T) {
	t.Parallel()
	e := newSynthEnv(t, synth.Options{})
	rec := e.rec
	host := []string{"hostCpu", "hostMemory", "hostDisk", "network"}
	sql := []string{"sqlBlocking", "sqlPlanChange", "sqlQueryCost"}

	t.Run("Redis stall", func(t *testing.T) {
		got := e.suspects(t, rec.RedisStall)
		s := got["redis"]
		if s.Verdict != correlate.Named || len(s.Evidence) == 0 || s.Evidence[0].Collection != "redis" || !strings.Contains(s.Evidence[0].Say, "0.8 s") && !strings.Contains(s.Evidence[0].Say, "0.9 s") {
			t.Fatalf("redis = %+v", s)
		}
		// The same stall writes one slow disk line to the Redis log, so the log suspect names Redis too.
		if logs := got["dbLogs"]; logs.Verdict != correlate.Named || logs.Key != "Redis" {
			t.Errorf("dbLogs = %+v", logs)
		}
		if named := synthNamed(got); len(named) != 2 {
			t.Errorf("named %v, want only redis and dbLogs", named)
		}
		synthVerdicts(t, "Redis stall", got, correlate.RuledOut, append(host, sql...)...)
		// The running-operations read of MongoDB does not say that it ran, so a quiet MongoDB is never ruled out.
		synthVerdicts(t, "Redis stall", got, correlate.CannotTell, "mongo")
	})

	t.Run("MongoDB slow operations", func(t *testing.T) {
		got := e.suspects(t, rec.MongoSlow)
		s := got["mongo"]
		if s.Verdict != correlate.Named || !strings.Contains(s.Key, "COLLSCAN") || len(s.Evidence) == 0 || s.Evidence[0].Collection != "mongoOps" || !strings.Contains(s.Evidence[0].Say, "14.0 s") {
			t.Fatalf("mongo = %+v", s)
		}
		if named := synthNamed(got); len(named) != 1 {
			t.Errorf("named %v, want only mongo", named)
		}
		synthVerdicts(t, "MongoDB", got, correlate.RuledOut, append(host, sql...)...)
		synthVerdicts(t, "MongoDB", got, correlate.CannotTell, "redis")
	})

	// 180 requests queued in one pool, 310 answered 503 a reading and the slowest twentieth taking 9 seconds: the web requests suspect
	// is named with the pool, and nothing else is (the pool counters were read and did not move, so the pool itself is ruled out).
	t.Run("IIS queue build-up", func(t *testing.T) {
		got := e.suspects(t, rec.IISQueue)
		s := got["webRequests"]
		if s.Verdict != correlate.Named || s.Key != synth.Pool || s.FirstSeen == nil || !s.FirstSeen.Equal(rec.IISQueue.From) || s.Reason != "" {
			t.Fatalf("webRequests = %+v", s)
		}
		from := map[string]bool{}
		says := ""
		for _, ev := range s.Evidence {
			from[ev.Collection] = true
			says += ev.Say + "\n"
		}
		if !from["http"] || !from["iisLog"] || !strings.Contains(says, "180 requests were waiting") || !strings.Contains(says, "answered 503") || !strings.Contains(says, "9.0 s") {
			t.Errorf("webRequests evidence = %+v", s.Evidence)
		}
		// More readings than one answer lists: the answer says so, and keeps the first.
		if !s.EvidenceCut || s.EvidenceTotal <= len(s.Evidence) || len(s.Evidence) != correlate.MaxEvidence || !s.Evidence[0].T.Equal(rec.IISQueue.From) {
			t.Errorf("webRequests lists %d of %d readings (cut %v), first at %s", len(s.Evidence), s.EvidenceTotal, s.EvidenceCut, s.Evidence[0].T)
		}
		// The same build-up raises the pool's .NET garbage collection to 21 %, so that suspect names the pool too.
		if gc := got["dotnetGC"]; gc.Verdict != correlate.Named || gc.Key != synth.Pool {
			t.Errorf("dotnetGC = %+v", gc)
		}
		if named := synthNamed(got); len(named) != 2 {
			t.Errorf("named %v, want only webRequests and dotnetGC", named)
		}
		synthVerdicts(t, "IIS queue", got, correlate.RuledOut, append(append(host, sql...), "appPool", "crashDump")...)
	})

	// The quiet stretches: the web requests suspect is ruled out there, never named by an ordinary minute.
	t.Run("web requests quiet elsewhere", func(t *testing.T) {
		for label, w := range map[string]synth.Window{"Redis stall": rec.RedisStall, "MongoDB": rec.MongoSlow, "Redis not read": rec.RedisUnread} {
			synthVerdicts(t, label, e.suspects(t, w), correlate.RuledOut, "webRequests")
		}
	})

	// Nothing was sampled for six minutes of the window: no host suspect may be ruled out. The SQL service kept sampling, so its
	// suspects are still judged; the dump written four minutes before the window is named.
	t.Run("recorder restart", func(t *testing.T) {
		got := e.suspects(t, synth.Window{From: rec.RestartHole.From.Add(-4 * time.Minute), To: rec.RestartHole.To.Add(4 * time.Minute)})
		synthVerdicts(t, "restart", got, correlate.CannotTell, append(host, "appPool", "redis", "mongo", "serverChange")...)
		synthVerdicts(t, "restart", got, correlate.RuledOut, sql...)
		if s := got["crashDump"]; s.Verdict != correlate.Named || s.Key != synth.Pool {
			t.Errorf("crashDump = %+v", s)
		}
	})

	t.Run("Redis not read", func(t *testing.T) {
		got := e.suspects(t, rec.RedisUnread)
		synthVerdicts(t, "Redis not read", got, correlate.CannotTell, "redis")
		synthVerdicts(t, "Redis not read", got, correlate.RuledOut, host...)
		// Every suspect that cannot be told says why in a code from the engine's closed list; no other suspect carries one.
		if len(got) != len(correlate.IDs()) {
			t.Errorf("%d suspects, want %d", len(got), len(correlate.IDs()))
		}
		for id, s := range got {
			if (s.Verdict == correlate.CannotTell) != (s.Reason != "") || s.Reason != "" && !slices.Contains(correlate.Reasons(), s.Reason) {
				t.Errorf("%s is %s with reason %q", id, s.Verdict, s.Reason)
			}
		}
		if r := got["redis"].Reason; r != correlate.ReasonNotRecorded && r != correlate.ReasonServiceUnavailable && r != correlate.ReasonNoPermission && r != correlate.ReasonPartial {
			t.Errorf("redis reason = %q (%s)", r, got["redis"].Why)
		}
		if named := synthNamed(got); len(named) != 0 {
			t.Errorf("named %v in a quiet stretch", named)
		}
	})

	for i, raw := range e.raw {
		if strings.Contains(raw, synth.StatementSentinel) || strings.Contains(raw, "WHERE k =") {
			t.Errorf("suspects answer %d holds the recorded statement text", i)
		}
	}
}

// The units the synthetic recording showed wrong: seconds and Redis INFO figures were all "count".
func TestBBSeriesUnitOfSecondsAndRedisFigures(t *testing.T) {
	for key, want := range map[string]string{
		"sqlDmv.jobs.longestRunningSec":           "sec",
		"sqlDmv.jobs.j4d5e6f70.runningSec":        "sec",
		"sqlDmv.queryStore.db5_p71.lastRunAgeSec": "sec",
		"iisSites.shop.example.siteUptimeSec":     "sec",
		"redis.numbers.uptime_in_seconds":         "sec",
		"redis.numbers.instantaneous_ops_per_sec": "perSec",
		"redis.numbers.used_memory":               "bytes",
		"redis.numbers.used_memory_rss":           "bytes",
		"redis.numbers.used_memory_peak":          "bytes",
		"redis.numbers.maxmemory":                 "bytes",
		// Unchanged neighbours.
		"sqlHost.MSSQLSERVER.batchRequestsPerSec": "perSec",
		"procIO.ShopPool.ioReadBytesPerSec":       "bytesPerSec",
		"redis.numbers.connected_clients":         "count",
		"mongoOps.longestMs":                      "ms",
	} {
		if got := bbSeriesUnit(key); got != want {
			t.Errorf("bbSeriesUnit(%q) = %q, want %q", key, got, want)
		}
	}
}

// The Server details screen reads the server facts through POST /api/blackbox/{id}/facts: over the synthetic recording the route
// answers the facts the recorder wrote. This backs the hand-asserted chart door of group:facts (internal/blackbox/matrix/build.go).
// The watched paths come back in the same answer and the same screen lists them (BL-1178): the door of group:paths.
func TestSynthServerDetailsRouteAnswersTheFacts(t *testing.T) {
	e := newSynthEnv(t, synth.Options{})
	res := e.post("/api/blackbox/"+e.id+"/facts", `{"start":"`+e.rec.Start.Format(time.RFC3339)+`","end":"`+e.rec.End.Format(time.RFC3339)+`"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("facts = %d %s", res.Code, res.Body)
	}
	var ans bbFactsAnswer
	decodeBody(t, res, &ans)
	l := ans.Facts.Latest
	if ans.Missing || l == nil || l.OS != synth.FactsOS || l.DotNetRelease != 533320 || l.IIS != "10.0" || len(l.Services) != 2 || len(l.Certificates) != 1 || len(l.Hotfixes) != 2 {
		t.Fatalf("facts = %+v (missing %v)", l, ans.Missing)
	}
	// One reading at the start, one at 07:00 and 08:00, and one when the recorder came back from its restart (09:00 fell in the hole).
	if ans.Facts.Readings != 4 || len(ans.Facts.Changes) != 0 {
		t.Errorf("%d facts readings and %d changes, want 4 and none", ans.Facts.Readings, len(ans.Facts.Changes))
	}
	if len(l.SQL) != 1 || l.SQL[0].Version != "16.0.4135.4" {
		t.Errorf("SQL instances = %+v", l.SQL)
	}
	// The view never shows a watched path itself, only a numbered name with its size and time.
	found := false
	for _, p := range ans.Paths {
		found = found || p.Exists && !p.Folder && p.Bytes == 4096
		if strings.Contains(p.Name, "inetpub") {
			t.Errorf("the paths view shows the path itself: %q", p.Name)
		}
	}
	if !found || ans.PathsAt == nil {
		t.Errorf("watched paths = %+v", ans.Paths)
	}
}
