package wincounters

import (
	"errors"
	"testing"

	"api-audit-explorer/internal/importer"
)

// WO12-F02: on the explicit import (AllowUnlistedHost) a machine name the host
// list does not know is filed under the picked host, for one machine only, as
// the IIS importer does. Discovery (the flag unset) still refuses it.
func TestExplicitImportFilesOneUnlistedMachineUnderPickedHost(t *testing.T) {
	o := opts(8, synthetic) // hosts.json knows WEB-A only
	o.Host = &importer.HostHint{Label: "app-z", TZ: synthetic}
	o.AllowUnlistedHost = true
	data := pdhFile([]string{`\\APP-Z\Memory\Available MBytes`, `\\WEB-A\Memory\Available MBytes`}, [][]string{one(2)})
	evs, _, err := parse(t, data, o)
	if err != nil || len(evs) != 2 {
		t.Fatalf("explicit import, one unlisted machine: %d events, %v", len(evs), err)
	}
	hosts := map[string]bool{}
	for _, e := range evs {
		hosts[e.Host] = true
	}
	if !hosts["app-z"] || !hosts["web-a"] {
		t.Fatalf("hosts %v, want app-z and web-a", hosts)
	}
	// A second unlisted machine would share the picked label: refused.
	two := pdhFile([]string{`\\APP-Z\Memory\Available MBytes`, `\\DB-B\Memory\Available MBytes`}, [][]string{one(2)})
	if evs, _, err := parse(t, two, o); !errors.Is(err, importer.ErrUnknownHost) || len(evs) != 0 {
		t.Fatalf("two unlisted machines: %d events, %v", len(evs), err)
	}
	// Discovery refuses the unlisted machine.
	o.AllowUnlistedHost = false
	if evs, _, err := parse(t, data, o); !errors.Is(err, importer.ErrUnknownHost) || len(evs) != 0 {
		t.Fatalf("discovery: %d events, %v", len(evs), err)
	}
}
