package mongodlog

import (
	"errors"
	"testing"

	"api-audit-explorer/internal/importer"
)

// WO12-F04: start-up lines of several servers in one file are never merged
// under one label. With a pick, a second distinct unlisted name (or an
// unlisted name next to the picked host's own listed name) refuses the file;
// without a pick, two listed names under different labels refuse it.
func TestObserveHostNeverMergesServers(t *testing.T) {
	slow := slowLine("2001-09-09T01:00:05.000+00:00", "a.b", "find", 200)
	o := hostsOpts() // map knows mongo-a.example.test as mongo-a
	o.Host = &importer.HostHint{Label: "mongo-a"}

	restart := logData(startLine("other.example.test"), slow, startLine("OTHER.example.test"), slow)
	if evs, _, err := parse(t, restart, o); err != nil || len(evs) != 2 || evs[1].Host != "mongo-a" {
		t.Fatalf("one unlisted server restarted: %v %+v", err, evs)
	}
	for name, body := range map[string][]byte{
		"two unlisted servers":       logData(startLine("other.example.test"), slow, startLine("third.example.test"), slow),
		"unlisted, then picked host": logData(startLine("other.example.test"), slow, startLine("mongo-a.example.test"), slow),
	} {
		if _, _, err := parse(t, body, o); !errors.Is(err, importer.ErrUnknownHost) {
			t.Errorf("%s with a pick: got %v, want ErrUnknownHost", name, err)
		}
	}

	noPick := hostsOpts()
	noPick.Hosts = func(observed string) (importer.HostHint, bool) {
		switch observed {
		case "mongo-a.example.test":
			return importer.HostHint{Label: "mongo-a", Role: "mongo"}, true
		case "mongo-b.example.test":
			return importer.HostHint{Label: "mongo-b", Role: "mongo"}, true
		}
		return importer.HostHint{}, false
	}
	two := logData(startLine("mongo-a.example.test"), slow, startLine("mongo-b.example.test"), slow)
	if _, _, err := parse(t, two, noPick); !errors.Is(err, importer.ErrUnknownHost) {
		t.Fatalf("two listed servers without a pick: got %v, want ErrUnknownHost", err)
	}
}
