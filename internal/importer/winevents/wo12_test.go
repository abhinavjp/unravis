package winevents

import (
	"errors"
	"testing"

	"api-audit-explorer/internal/importer"
)

// WO12-F01: on the explicit import (AllowUnlistedHost) a MachineName the host
// list does not know is filed under the picked host, for one machine only, as
// the IIS importer does. Discovery (the flag unset) still refuses it.
func TestExplicitImportFilesOneUnlistedMachineUnderPickedHost(t *testing.T) {
	o := opts(nil) // Hosts maps WEB-A only
	o.Host = &importer.HostHint{Label: "app-z"}
	o.AllowUnlistedHost = true
	one := utcHeader + row("2001-03-01T10:00:00Z", "APP-Z", "1") + row("2001-03-01T10:01:00Z", "app-z", "2")
	evs, _, err := parse(t, New(), []byte(one), o)
	if err != nil || len(evs) != 2 || evs[0].Host != "app-z" || evs[1].Host != "app-z" {
		t.Fatalf("one unlisted machine on the explicit import: %d events, %v", len(evs), err)
	}
	// A listed name in the same file keeps its own host.
	mixed := utcHeader + row("2001-03-01T10:00:00Z", "APP-Z", "1") + row("2001-03-01T10:01:00Z", "WEB-A", "2")
	evs, _, err = parse(t, New(), []byte(mixed), o)
	if err != nil || len(evs) != 2 || evs[0].Host != "app-z" || evs[1].Host != "web-a" {
		t.Fatalf("unlisted plus listed: %+v, %v", evs, err)
	}
	// A second unlisted machine would share the picked label: refused.
	two := utcHeader + row("2001-03-01T10:00:00Z", "APP-Z", "1") + row("2001-03-01T10:01:00Z", "DB-B", "2")
	if evs, _, err := parse(t, New(), []byte(two), o); !errors.Is(err, importer.ErrUnknownHost) || len(evs) != 0 {
		t.Fatalf("two unlisted machines: %d events, %v", len(evs), err)
	}
	// A full name whose first label is listed maps to that host.
	fqdn := utcHeader + row("2001-03-01T10:00:00Z", "WEB-A.corp.example.test", "1")
	if evs, _, err := parse(t, New(), []byte(fqdn), o); err != nil || len(evs) != 1 || evs[0].Host != "web-a" {
		t.Fatalf("full name of a listed host: %+v, %v", evs, err)
	}
	// Discovery refuses the unlisted machine.
	o.AllowUnlistedHost = false
	if evs, _, err := parse(t, New(), []byte(one), o); !errors.Is(err, importer.ErrUnknownHost) || len(evs) != 0 {
		t.Fatalf("discovery: %d events, %v", len(evs), err)
	}
	// An empty MachineName stays refused, also on the explicit import.
	o.AllowUnlistedHost = true
	empty := utcHeader + row("2001-03-01T10:00:00Z", "", "1")
	if _, _, err := parse(t, New(), []byte(empty), o); !errors.Is(err, importer.ErrUnknownHost) {
		t.Fatalf("empty machine name: %v", err)
	}
}
