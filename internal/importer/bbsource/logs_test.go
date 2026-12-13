package bbsource

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/importer"
)

func groupSample(seq int, at, members string) string {
	return `{"v":1,"run":"r","seq":` + itoa(int64(seq)) + `,"t":"` + at + `",` + members + `}` + "\n"
}

func TestEventLogCountsReadWithFixedWordsOnly(t *testing.T) {
	m := `"events":{"events":[{"channel":1,"eventId":7034,"level":2,"count":3,"t":"2001-09-09T01:47:10Z"},` +
		`{"channel":9,"eventId":1,"level":2,"count":1,"t":"2001-09-09T01:47:10Z"}]}`
	evs, rep, err := parse(t, groupSample(1, "2001-09-09T01:47:15Z", m), importer.Options{Limits: importer.Limits{MaxRejectFraction: 1}})
	if err != nil {
		t.Fatal(err)
	}
	w := ofKind(evs, KindWinEvent)
	if len(w) != 1 || w[0].Attrs["log"] != "System" || w[0].Attrs["id"] != "7034" || w[0].Severity != "error" || *w[0].Value != 3 || w[0].Unit != "count" {
		t.Fatalf("win events %+v", w)
	}
	if w[0].Start.Format("15:04:05") != "01:47:10" {
		t.Errorf("an entry is filed at its own time, got %v", w[0].Start)
	}
	if !contains(rep.KnownGaps, GapGroupDamaged) {
		t.Error("an entry of an unknown channel must be said")
	}
}

func TestSQLLogEntriesUseTheSQLImportersKinds(t *testing.T) {
	m := `"sqlLog":{"errors":[{"instance":"PROD-SENTINEL","kind":"error","number":823,"severity":24,"count":2,"t":"2001-09-09T01:47:10Z"},` +
		`{"instance":"x","kind":"startup","count":1,"t":"2001-09-09T01:47:11Z"},{"instance":"x","kind":"slowio","database":5,"seconds":15,"count":4,"t":"2001-09-09T01:47:12Z"}],` +
		`"health":[{"instance":"x","kind":"deadlock","count":1,"t":"2001-09-09T01:47:13Z"},{"instance":"x","kind":"longwait","count":2,"maxMs":9000,"t":"2001-09-09T01:47:14Z"}]}`
	evs, rep, err := parse(t, groupSample(1, "2001-09-09T01:47:15Z", m), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	er := ofKind(evs, "error")
	if len(er) != 1 || er[0].Attrs["error_number"] != "823" || er[0].Attrs["sql_severity"] != "24" || er[0].Severity != "critical" || *er[0].Value != 2 {
		t.Errorf("error %+v", er)
	}
	if len(ofKind(evs, "start")) != 1 || len(ofKind(evs, "io-stall")) != 1 || len(ofKind(evs, "deadlock")) != 1 {
		t.Error("kinds of the SQL importers are missing")
	}
	if w := ofKind(evs, "wait"); len(w) != 1 || w[0].DurationMs == nil || *w[0].DurationMs != 9000 {
		t.Errorf("wait %+v", w)
	}
	for _, e := range evs {
		for _, v := range e.Attrs {
			if strings.Contains(v, "SENTINEL") {
				t.Errorf("an instance name reached an event: %v", e.Attrs)
			}
		}
	}
	if !contains(rep.KnownGaps, GapSQLInstance) {
		t.Error("the missing instance must be said")
	}
}

func TestDumpFilesShowOnceAndNeverByName(t *testing.T) {
	d1 := `{"name":"w3wp-SENTINEL.dmp","size":123456,"mtime":"2001-09-09T01:47:10Z"}`
	old := `{"name":"old.dmp","size":9,"mtime":"2001-09-08T01:00:00Z"}`
	m := `"dumps":{"dumps":[` + d1 + `,` + old + `]}`
	evs, rep, err := parse(t, groupSample(1, "2001-09-09T01:47:15Z", m)+groupSample(2, "2001-09-09T01:47:30Z", m), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := ofKind(evs, KindDumpFile)
	if len(d) != 1 || *d[0].Value != 123456 || d[0].Unit != "bytes" || len(d[0].Attrs) != 0 {
		t.Errorf("dumps %+v", d)
	}
	if !contains(rep.KnownGaps, GapDumpsExisting) {
		t.Error("existing dumps must be said")
	}
}

func TestLogEntriesSurviveABadFigureOrABadNeighbour(t *testing.T) {
	m := `"cpu":-1,"events":{"events":[{"channel":1,"eventId":1,"level":3,"count":1,"t":"2001-09-09T01:47:10Z"},` +
		`{"channel":1,"eventId":2,"level":3,"count":1,"t":"garbage"},{"channel":2,"eventId":3,"level":3,"count":1,"t":"2001-09-09T01:47:11Z"}],"lost":4}`
	evs, rep, err := parse(t, groupSample(1, "2001-09-09T01:47:15Z", m)+good2, importer.Options{Limits: importer.Limits{MaxRejectFraction: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(ofKind(evs, KindWinEvent)); n != 2 {
		t.Errorf("%d event log entries, want the 2 valid ones", n)
	}
	if rep.Rejected != 1 {
		t.Errorf("rejected %d: the bad figure still counts", rep.Rejected)
	}
	for _, g := range []string{GapRecorderLoss, GapNoProvider, GapGroupDamaged} {
		if !contains(rep.KnownGaps, g) {
			t.Errorf("known gap missing: %s", g)
		}
	}
}

func TestSQLKindsAndSeveritiesMatchTheSQLImporters(t *testing.T) {
	m := `"sqlLog":{"errors":[{"instance":"x","kind":"error","number":18456,"severity":14,"count":3,"t":"2001-09-09T01:47:10Z"}],` +
		`"health":[{"instance":"x","kind":"nonyield","count":1,"t":"2001-09-09T01:47:11Z"}]}`
	evs, _, err := parse(t, groupSample(1, "2001-09-09T01:47:15Z", m), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if l := ofKind(evs, "login-failed"); len(l) != 1 || l[0].Severity != "warning" || len(l[0].Attrs) != 0 {
		t.Errorf("login failed %+v", l)
	}
	if n := ofKind(evs, "non-yielding"); len(n) != 1 || n[0].Severity != "error" {
		t.Errorf("non-yielding %+v", n)
	}
}

func TestADumpStillBeingWrittenIsOneDump(t *testing.T) {
	a := `"dumps":{"dumps":[{"name":"w3wp.dmp","size":800,"mtime":"2001-09-09T01:47:10Z"}]}`
	b := `"dumps":{"dumps":[{"name":"w3wp.dmp","size":2000,"mtime":"2001-09-09T01:47:40Z"}]}`
	evs, _, err := parse(t, groupSample(1, "2001-09-09T01:47:15Z", a)+groupSample(2, "2001-09-09T01:47:45Z", b), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(ofKind(evs, KindDumpFile)); n != 1 {
		t.Errorf("%d dump events, want 1", n)
	}
}

// R-04: a storage reset (storvsc 129) and a time-source failure (Time-Service 129) in one sample stay two events with different provider
// attributes and meanings, and a recording that names every provider has no "no provider" gap.
func TestEventProviderKeepsStorageResetAndTimeFailureApart(t *testing.T) {
	storvsc, timeSvc := blackbox.EventProviderCode("storvsc"), blackbox.EventProviderCode("Microsoft-Windows-Time-Service")
	m := `"events":{"events":[{"channel":1,"provider":` + itoa(int64(storvsc)) + `,"eventId":129,"level":3,"count":4,"t":"2001-09-09T01:47:10Z"},` +
		`{"channel":1,"provider":` + itoa(int64(timeSvc)) + `,"eventId":129,"level":3,"count":1,"t":"2001-09-09T01:47:11Z"}]}`
	evs, rep, err := parse(t, groupSample(1, "2001-09-09T01:47:15Z", m), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	w := ofKind(evs, KindWinEvent)
	if len(w) != 2 {
		t.Fatalf("win events %+v", w)
	}
	byProv := map[string]string{}
	for _, e := range w {
		byProv[e.Attrs["provider"]] = e.Attrs["meaning"]
	}
	if !strings.Contains(byProv["storvsc"], "reset") || byProv["Microsoft-Windows-Time-Service"] == "" || byProv["storvsc"] == byProv["Microsoft-Windows-Time-Service"] {
		t.Errorf("providers and meanings %v", byProv)
	}
	if contains(rep.KnownGaps, GapNoProvider) {
		t.Error("a recording that names every provider still says it has none")
	}
}

// An older line without a provider still reads as a plain event and still says so.
func TestEventWithoutProviderStillSaysItHasNone(t *testing.T) {
	m := `"events":{"events":[{"channel":1,"eventId":129,"level":3,"count":1,"t":"2001-09-09T01:47:10Z"}]}`
	evs, rep, err := parse(t, groupSample(1, "2001-09-09T01:47:15Z", m), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	w := ofKind(evs, KindWinEvent)
	if len(w) != 1 || w[0].Attrs["provider"] != "" || w[0].Attrs["meaning"] != "" {
		t.Fatalf("win events %+v", w)
	}
	if !contains(rep.KnownGaps, GapNoProvider) {
		t.Error("an entry without a provider must be said")
	}
}

// WAS entries take the kinds the Windows event importer gives them (iis.ClassifyWAS), so a recycle or a worker failure the recorder saw
// is a recognised application pool event, with the recycle reason.
func TestEventWASEntriesAreRecognisedApplicationPoolEvents(t *testing.T) {
	was := itoa(int64(blackbox.EventProviderCode("Microsoft-Windows-WAS")))
	m := `"events":{"events":[{"channel":1,"provider":` + was + `,"eventId":5074,"level":4,"count":1,"t":"2001-09-09T01:47:10Z"},` +
		`{"channel":1,"provider":` + was + `,"eventId":5011,"level":3,"count":2,"t":"2001-09-09T01:47:11Z"},` +
		`{"channel":1,"provider":` + was + `,"eventId":5002,"level":2,"count":1,"t":"2001-09-09T01:47:12Z"}]}`
	evs, _, err := parse(t, groupSample(1, "2001-09-09T01:47:15Z", m), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r := ofKind(evs, "apppool-recycle"); len(r) != 1 || r[0].Attrs["reason"] != "time-interval" || r[0].Attrs["provider"] != "Microsoft-Windows-WAS" {
		t.Errorf("recycle %+v", r)
	}
	if f := ofKind(evs, "worker-process-failure"); len(f) != 1 || *f[0].Value != 2 {
		t.Errorf("worker failure %+v", f)
	}
	if d := ofKind(evs, "apppool-disabled"); len(d) != 1 {
		t.Errorf("pool disabled %+v", d)
	}
	if n := len(ofKind(evs, KindWinEvent)); n != 0 {
		t.Errorf("%d WAS entries left as plain events", n)
	}
	allowed := New().AllowedAttrs()
	for _, e := range evs {
		for k := range e.Attrs {
			if !allowed[k] {
				t.Errorf("attribute %q is not in AllowedAttrs", k)
			}
		}
	}
}
