package mongoexports

import (
	"errors"
	"testing"
	"time"

	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
)

// memberOpts picks mongo-a (UTC) and lists the names given, each under its own label.
// Discovery sets no AllowUnlistedHost; the explicit import does.
func memberOpts(explicit bool, listed map[string]importer.HostHint) importer.Options {
	o := statOpts()
	o.AllowUnlistedHost = explicit
	o.Hosts = func(name string) (importer.HostHint, bool) {
		h, ok := listed[name]
		return h, ok
	}
	return o
}

func connByHost(evs []evidence.Event) map[string]float64 {
	out := map[string]float64{}
	for _, e := range evs {
		if e.Attrs["metric"] == "conn" {
			out[e.Host] = *e.Value
		}
	}
	return out
}

// Review of WO-12: with a pick, every member of a mongostat --discover export that the
// host list knows is filed under its own label (and read in its own time zone), on the
// explicit import and on discovery alike.
func TestMongostatPickFilesListedMembers(t *testing.T) {
	plus2 := time.FixedZone("plus2", 2*3600)
	listed := map[string]importer.HostHint{
		"mongo-a.example.test": {Label: "mongo-a", Role: "mongo", TZ: time.UTC},
		"mongo-b.example.test": {Label: "mongo-b", Role: "mongo", TZ: plus2},
		"mongo-c.example.test": {Label: "mongo-c", Role: "mongo", TZ: time.UTC},
	}
	line := `{"mongo-a.example.test:27017":{"conn":"1","time":"01:00:00"},` +
		`"mongo-b.example.test:27017":{"conn":"2","time":"01:00:00"},` +
		`"mongo-c.example.test:27017":{"conn":"3","time":"01:00:00"}}` + "\n"
	for _, explicit := range []bool{true, false} {
		evs, _, err := parse(t, NewMongostat(), []byte(line), memberOpts(explicit, listed))
		if err != nil {
			t.Fatalf("explicit=%v: all members listed refused: %v", explicit, err)
		}
		got := connByHost(evs)
		if got["mongo-a"] != 1 || got["mongo-b"] != 2 || got["mongo-c"] != 3 || len(got) != 3 {
			t.Fatalf("explicit=%v: labels %v", explicit, got)
		}
		for _, e := range evs {
			want := time.Date(2001, 9, 9, 1, 0, 0, 0, time.UTC)
			if e.Host == "mongo-b" {
				want = want.Add(-2 * time.Hour) // mongo-b's own zone, not the pick's
			}
			if !e.Start.Equal(want) {
				t.Errorf("explicit=%v: %s at %v, want %v", explicit, e.Host, e.Start, want)
			}
		}
	}
}

// A currentOp export of a replica set: each listed member under its own label.
func TestCurrentOpPickFilesListedMembers(t *testing.T) {
	listed := map[string]importer.HostHint{
		"mongo-a.example.test": {Label: "mongo-a", Role: "mongo"},
		"mongo-b.example.test": {Label: "mongo-b", Role: "mongo"},
	}
	data := `{"currentOpTime":"2001-09-09T01:00:10Z","op":"query","secs_running":1,"host":"mongo-a.example.test:27017"}` + "\n" +
		`{"currentOpTime":"2001-09-09T01:00:10Z","op":"query","secs_running":2,"host":"mongo-b.example.test:27017"}` + "\n"
	o := memberOpts(false, listed)
	o.Supplied = nil
	evs, _, err := parse(t, NewCurrentOp(), []byte(data), o)
	if err != nil {
		t.Fatalf("listed members refused: %v", err)
	}
	hosts := map[string]int{}
	for _, e := range evs {
		hosts[e.Host]++
	}
	if hosts["mongo-a"] == 0 || hosts["mongo-b"] == 0 || len(hosts) != 2 {
		t.Fatalf("hosts %v", hosts)
	}
}

// The pick covers exactly one unlisted name, next to listed members; two unlisted names
// refuse the file with the words that say what is wrong.
func TestMongostatPickOneUnlistedName(t *testing.T) {
	listed := map[string]importer.HostHint{
		"mongo-b.example.test": {Label: "mongo-b", Role: "mongo", TZ: time.UTC},
	}
	line := `{"x.example.test:27017":{"conn":"1","time":"01:00:00"},` +
		`"mongo-b.example.test:27017":{"conn":"2","time":"01:00:00"}}` + "\n"
	evs, _, err := parse(t, NewMongostat(), []byte(line), memberOpts(false, listed))
	if err != nil {
		t.Fatalf("one unlisted name next to a listed member refused: %v", err)
	}
	if got := connByHost(evs); got["mongo-a"] != 1 || got["mongo-b"] != 2 || len(got) != 2 {
		t.Fatalf("labels %v", got)
	}
	two := `{"x.example.test:27017":{"conn":"1","time":"01:00:00"},` +
		`"y.example.test:27017":{"conn":"3","time":"01:00:00"},` +
		`"mongo-b.example.test:27017":{"conn":"2","time":"01:00:00"}}` + "\n"
	_, _, err = parse(t, NewMongostat(), []byte(two), memberOpts(true, listed))
	if !errors.Is(err, importer.ErrUnlistedHosts) || !errors.Is(err, importer.ErrUnknownHost) {
		t.Fatalf("two unlisted names: got %v, want ErrUnlistedHosts", err)
	}
}

// A loopback seed name is the picked host itself, never a second unlisted machine.
func TestMongostatLoopbackSeedIsThePick(t *testing.T) {
	listed := map[string]importer.HostHint{
		"mongo-a.example.test": {Label: "mongo-a", Role: "mongo"},
		"mongo-b.example.test": {Label: "mongo-b", Role: "mongo", TZ: time.UTC},
	}
	for _, seed := range []string{"localhost:27017", "127.0.0.1:27017", "[::1]:27017", "::1", "LOCALHOST"} {
		line := `{"` + seed + `":{"conn":"1","time":"01:00:00"},` +
			`"mongo-a.example.test:27017":{"conn":"1","time":"01:00:00"},` +
			`"mongo-b.example.test:27017":{"conn":"2","time":"01:00:00"}}` + "\n"
		evs, _, err := parse(t, NewMongostat(), []byte(line), memberOpts(true, listed))
		if err != nil {
			t.Fatalf("seed %s: refused: %v", seed, err)
		}
		if got := connByHost(evs); got["mongo-a"] != 1 || got["mongo-b"] != 2 || len(got) != 2 {
			t.Fatalf("seed %s: labels %v", seed, got)
		}
	}
	// Without a pick a loopback name is an ordinary name the host list must know.
	o := memberOpts(true, listed)
	o.Host = nil
	line := `{"localhost:27017":{"conn":"1","time":"2001-09-09T01:00:00Z"}}` + "\n"
	if _, _, err := parse(t, NewMongostat(), []byte(line), o); !errors.Is(err, importer.ErrUnknownHost) {
		t.Fatalf("loopback without a pick: got %v, want ErrUnknownHost", err)
	}
}

// The single-server exports still refuse a name the host list files under another label.
func TestServerStatusPickStillRefusesAnotherListedHost(t *testing.T) {
	o := baseOpts()
	o.Hosts = func(name string) (importer.HostHint, bool) {
		if name == "mongo-a.example.test" {
			return importer.HostHint{Label: "mongo-b", Role: "mongo"}, true
		}
		return importer.HostHint{}, false
	}
	if _, _, err := parse(t, NewServerStatus(), readFixture(t, "serverstatus-good.jsonl"), o); !errors.Is(err, importer.ErrUnknownHost) {
		t.Fatalf("serverStatus of another listed host: %v", err)
	}
}

// A start time before 1990 comes from a bad uptime, not a mongod start: no marker.
func TestServerStatusImpossibleStartNoMarker(t *testing.T) {
	lines := `{"localTime":"2026-09-09T01:00:00Z","uptime":2000000000}` + "\n" +
		`{"localTime":"2026-09-09T01:01:00Z","uptime":1900000000}` + "\n"
	evs, _ := mustParse(t, NewServerStatus(), []byte(lines), baseOpts())
	for _, e := range evs {
		if e.Kind == KindMongodStart {
			t.Fatalf("restart marker at an impossible start: %v", e.Start)
		}
	}
	// A sane start still places its marker.
	sane := `{"localTime":"2026-09-09T01:00:00Z","uptime":5000}` + "\n" +
		`{"localTime":"2026-09-09T01:01:00Z","uptime":30}` + "\n"
	evs, _ = mustParse(t, NewServerStatus(), []byte(sane), baseOpts())
	n := 0
	for _, e := range evs {
		if e.Kind == KindMongodStart {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("sane restart: %d markers", n)
	}
}
