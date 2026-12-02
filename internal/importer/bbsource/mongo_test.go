package bbsource

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
)

func mongoSample(seq int, at, fields string) string {
	return `{"v":1,"run":"r","seq":` + itoa(int64(seq)) + `,"t":"` + at + `",` + fields + `}` + "\n"
}

func mongoMetric(evs []evidence.Event, key string) []evidence.Event {
	var out []evidence.Event
	for _, e := range ofKind(evs, KindMongoMetric) {
		if e.Attrs["metric"] == "mongo."+key {
			out = append(out, e)
		}
	}
	return out
}

const mongoFull = `"mongo":{"state":"ok","serverStatusMs":42,` +
	`"status":{"uptimeSec":1000,"connCurrent":120,"connAvailable":800,"memResidentBytes":1048576,"queryPerSec":12.5,"queueReaders":3},` +
	`"cache":{"cacheUsedPct":71.5,"cacheMaxBytes":2097152,"ticketsReadAvail":120},` +
	`"repl":{"myState":1,"electionCount":2,"members":[{"name":"db1:27017","state":1,"health":1,"lagSec":0},{"name":"db2:27017","state":2,"health":1,"lagSec":7.5,"pingMs":3}]}},` +
	`"mongoOps":{"state":"ok","ops":4,"longestMs":9000,"profileLevel":1,"slowCount":6,"slowMaxMs":1500}`

func TestMongoFiguresBecomeMetricEvents(t *testing.T) {
	evs, rep, err := parse(t, mongoSample(1, "2001-09-09T01:47:00Z", mongoFull), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		key, unit string
		want      float64
	}{
		{"connCurrent", "count", 120}, {"memResidentBytes", "bytes", 1048576}, {"queryPerSec", "per-sec", 12.5},
		{"cacheUsedPct", "percent", 71.5}, {"ticketsReadAvail", "count", 120}, {"myState", "count", 1},
		{"electionCount", "count", 2}, {"serverStatusMs", "ms", 42}, {"ops", "count", 4}, {"longestMs", "ms", 9000},
		{"slowCount", "count", 6}, {"slowMaxMs", "ms", 1500}, {"uptimeSec", "seconds", 1000},
	}
	for _, c := range checks {
		m := mongoMetric(evs, c.key)
		if len(m) != 1 || *m[0].Value != c.want || m[0].Unit != c.unit {
			t.Errorf("%s: %+v, want %v %s", c.key, m, c.want, c.unit)
		}
	}
	lag := mongoMetric(evs, "replLagSec")
	if len(lag) != 2 || lag[1].Attrs["instance"] != "db2:27017" || *lag[1].Value != 7.5 {
		t.Errorf("replica lag %+v", lag)
	}
	ids := map[string]bool{}
	for _, e := range evs {
		if ids[e.EvidenceID] {
			t.Fatalf("two events share id %s", e.EvidenceID)
		}
		ids[e.EvidenceID] = true
	}
	if !contains(rep.KnownGaps, GapMongo) || !contains(rep.KnownGaps, GapGroupsNotRead) {
		t.Errorf("known gaps %v", rep.KnownGaps)
	}
}

func TestAMongoRestartDropsItsRates(t *testing.T) {
	g1 := `"mongo":{"state":"ok","status":{"uptimeSec":1000,"queryPerSec":5,"connCurrent":3}}`
	g2 := `"mongo":{"state":"ok","status":{"uptimeSec":10,"queryPerSec":9000,"connCurrent":4}}`
	evs, _, err := parse(t, mongoSample(1, "2001-09-09T01:47:00Z", g1)+mongoSample(2, "2001-09-09T01:47:15Z", g2), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if m := mongoMetric(evs, "queryPerSec"); len(m) != 1 || *m[0].Value != 5 {
		t.Errorf("a rate across a restart was shown: %+v", m)
	}
	if m := mongoMetric(evs, "connCurrent"); len(m) != 2 {
		t.Errorf("a plain figure after a restart: %+v", m)
	}
}

func TestAMongoBlockThatWasNotReadHasNoFigures(t *testing.T) {
	for _, g := range []string{
		`"mongo":{"state":"password-needed"}`,
		`"mongo":{"state":"denied","status":{"noAccess":true},"cache":{"noAccess":true},"denied":["serverStatus"]}`,
		`"mongo":{"state":"ok","skipped":"socket-liveness"}`,
	} {
		evs, rep, err := parse(t, mongoSample(1, "2001-09-09T01:47:00Z", g), importer.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if n := len(ofKind(evs, KindMongoMetric)); n != 0 {
			t.Errorf("%s: %d figures", g, n)
		}
		if contains(rep.KnownGaps, GapGroupDamaged) {
			t.Errorf("%s: a block that was not read is not damaged", g)
		}
	}
}

func TestADamagedMongoFigureCostsOnlyItself(t *testing.T) {
	g := `"mongo":{"state":"ok","status":{"connCurrent":"many","connAvailable":800,"queryPerSec":-1}}`
	evs, rep, err := parse(t, mongoSample(1, "2001-09-09T01:47:00Z", g), importer.Options{Limits: importer.Limits{MaxRejectFraction: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if len(mongoMetric(evs, "connCurrent")) != 0 || len(mongoMetric(evs, "queryPerSec")) != 0 || len(mongoMetric(evs, "connAvailable")) != 1 {
		t.Errorf("events %+v", evs)
	}
	if !contains(rep.KnownGaps, GapGroupDamaged) {
		t.Errorf("known gaps %v", rep.KnownGaps)
	}
}

// Only the listed numbers are read: text planted in any other member, and a member's name under a pseudonymizer, never reach an event.
func TestMongoReadsNoTextBeyondItsFigures(t *testing.T) {
	g := `"mongo":{"state":"ok","status":{"connCurrent":1,"command":"PLANTED-CMD","filter":"PLANTED-FILTER"},` +
		`"repl":{"members":[{"name":"secret-host:27017","state":1,"query":"PLANTED-QUERY"}]}},` +
		`"mongoOps":{"state":"ok","ops":1,"ns":"PLANTED-NS","client":"10.9.9.9","plan":"COLLSCAN"}`
	pseudo := func(kind, v string) string { return "instance-abc" }
	evs, _, err := parse(t, mongoSample(1, "2001-09-09T01:47:00Z", g), importer.Options{Pseudonymize: pseudo})
	if err != nil {
		t.Fatal(err)
	}
	if m := mongoMetric(evs, "memberState"); len(m) != 1 || m[0].Attrs["instance"] != "instance-abc" {
		t.Errorf("member state %+v", m)
	}
	for _, e := range evs {
		for k, v := range e.Attrs {
			for _, bad := range []string{"PLANTED", "secret-host", "10.9.9.9", "COLLSCAN"} {
				if strings.Contains(k+v, bad) {
					t.Errorf("%q reached an event: %v", bad, e.Attrs)
				}
			}
		}
	}
}

func TestRunningMongoOperationsBecomeInflightOpEvents(t *testing.T) {
	g := `"mongoOps":{"state":"ok","ops":2,"list":[` +
		`{"opid":7,"op":"query","ns":"PLANTED-NS","secs":12,"waiting":true,"plan":"COLLSCAN","yields":3},` +
		`{"op":"weird","secs":2,"plan":"IXSCAN { PLANTED: 1 }"}]}`
	evs, _, err := parse(t, mongoSample(1, "2001-09-09T01:47:00Z", g), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ops := ofKind(evs, KindMongoInflightOp)
	if len(ops) != 2 {
		t.Fatalf("%d in-flight events", len(ops))
	}
	a := ops[0]
	if *a.DurationMs != 12000 || a.Attrs["op"] != "query" || a.Attrs["waitingForLock"] != "true" || a.Attrs["planSummary"] != "COLLSCAN" || a.Attrs["numYields"] != "3" {
		t.Errorf("first operation %+v %v", a, a.Attrs)
	}
	if got := a.End.Sub(a.Start).Seconds(); got != 12 {
		t.Errorf("an operation began %v s before the sample", got)
	}
	if _, has := ops[1].Attrs["op"]; has || ops[1].Attrs["planSummary"] != "" {
		t.Errorf("a word outside the fixed lists reached an event: %v", ops[1].Attrs)
	}
	for _, e := range evs {
		for k, v := range e.Attrs {
			if strings.Contains(k+v, "PLANTED") || k == "ns" {
				t.Errorf("a namespace or plan text reached an event: %v", e.Attrs)
			}
		}
	}
}

func TestTooManyMongoMembersAreCut(t *testing.T) {
	var b strings.Builder
	b.WriteString(`"mongo":{"state":"ok","repl":{"members":[`)
	for i := 0; i < maxMongoMembers+3; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"name":"m` + itoa(int64(i)) + `","state":2}`)
	}
	b.WriteString(`]}}`)
	evs, rep, err := parse(t, mongoSample(1, "2001-09-09T01:47:00Z", b.String()), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(mongoMetric(evs, "memberState")); n != maxMongoMembers {
		t.Errorf("%d member events", n)
	}
	if !contains(rep.KnownGaps, GapGroupCut) {
		t.Errorf("known gaps %v", rep.KnownGaps)
	}
}
