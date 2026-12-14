package mongoexports

import (
	"errors"
	"testing"

	"api-audit-explorer/internal/importer"
)

// WO12-F05: with a picked host, mongostat lines of several servers are never
// merged under the picked label. One unlisted server is filed under the pick as
// before; a second distinct unlisted server, or an unlisted server next to the
// picked host's own listed name, refuses the file.
func TestMongostatPickNeverMergesServers(t *testing.T) {
	o := statOpts() // picked mongo-a, no host map
	one := `{"x.example.test:27017":{"conn":"4","time":"01:00:00"}}` + "\n" +
		`{"x.example.test:27018":{"conn":"5","time":"01:00:01"}}` + "\n"
	evs, _ := mustParse(t, NewMongostat(), []byte(one), o)
	if len(evs) != 2 || evs[0].Host != "mongo-a" || evs[1].Host != "mongo-a" {
		t.Fatalf("one server under the pick: %+v", evs)
	}
	two := `{"x.example.test:27017":{"conn":"4","time":"01:00:00"},` +
		`"y.example.test:27017":{"conn":"9","time":"01:00:00"}}` + "\n"
	if _, _, err := parse(t, NewMongostat(), []byte(two), o); !errors.Is(err, importer.ErrUnknownHost) {
		t.Fatalf("two unlisted servers with a pick: got %v, want ErrUnknownHost", err)
	}
	o.Hosts = func(name string) (importer.HostHint, bool) {
		if name == "mongo-a.example.test" {
			return importer.HostHint{Label: "mongo-a", Role: "mongo"}, true
		}
		return importer.HostHint{}, false
	}
	o.AllowUnlistedHost = true
	mixed := `{"x.example.test:27017":{"conn":"4","time":"01:00:00"},` +
		`"mongo-a.example.test:27017":{"conn":"9","time":"01:00:00"}}` + "\n"
	if _, _, err := parse(t, NewMongostat(), []byte(mixed), o); !errors.Is(err, importer.ErrUnknownHost) {
		t.Fatalf("unlisted server next to the picked host: got %v, want ErrUnknownHost", err)
	}
	// A malformed row never takes part in the host rule: it is rejected as a row.
	o = statOpts()
	o.Limits.MaxRejectFraction = 1
	bad := `{"x.example.test:27017":{"conn":"4","time":"01:00:00"}}` + "\n" + `{"junk":{"conn":"4"}}` + "\n"
	evs, rep, err := parse(t, NewMongostat(), []byte(bad), o)
	if err != nil || len(evs) != 1 || rep.Rejected != 1 {
		t.Fatalf("bad row: %v, %d events, rejected %d", err, len(evs), rep.Rejected)
	}
}

// WO12-F06: an uptime too large for time.Duration never places a restart
// marker at a wrapped time.
func TestServerStatusHugeUptimeNoWrappedRestart(t *testing.T) {
	lines := `{"localTime":"2001-09-09T01:00:00Z","uptime":900000000000000}` + "\n" +
		`{"localTime":"2001-09-09T01:01:00Z","uptime":800000000000000}` + "\n"
	evs, _ := mustParse(t, NewServerStatus(), []byte(lines), baseOpts())
	for _, e := range evs {
		if e.Kind == KindMongodStart {
			t.Fatalf("restart marker from an overflowing uptime: %+v", e)
		}
	}
}
