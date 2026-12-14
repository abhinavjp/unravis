package sqlserver

import (
	"errors"
	"strings"
	"testing"

	"api-audit-explorer/internal/importer"
)

// WO12-F03: on the explicit import (AllowUnlistedHost) a server_instance_name
// the host list does not know is filed under the picked host, for one machine
// only, as the IIS importer does. Discovery still refuses it, and a name listed
// under another host than the picked one still refuses the file.
func TestXEExplicitImportFilesOneUnlistedServerUnderPickedHost(t *testing.T) {
	withCol := "timestamp_utc,name,wait_type,duration,server_instance_name\n" +
		"2001-06-15 02:00:35,wait_info,LCK_M_X,35000,SQL-Z\n" +
		"2001-06-15 02:00:36,wait_info,LCK_M_S,31000,sql-z\n"
	hosts := func(raw string) (importer.HostHint, bool) {
		switch raw {
		case "SQL-A":
			return importer.HostHint{Label: "sql-a"}, true
		case "SQL-B":
			return importer.HostHint{Label: "sql-b"}, true
		}
		return importer.HostHint{}, false
	}
	o := testOpts(t) // picked sql-a
	o.Hosts = hosts
	o.AllowUnlistedHost = true
	evs, _, err := collect(t, NewXE(), []byte(withCol), o)
	if err != nil || len(evs) != 2 || evs[0].Host != "sql-a" || evs[1].Host != "sql-a" {
		t.Fatalf("explicit import, one unlisted server: %+v, %v", evs, err)
	}
	// The full name of the picked, listed server maps to it.
	fqdn := strings.ReplaceAll(withCol, "SQL-Z", "SQL-A.corp.example.test")
	fqdn = strings.ReplaceAll(fqdn, "sql-z", "SQL-A")
	if evs, _, err := collect(t, NewXE(), []byte(fqdn), o); err != nil || len(evs) != 2 || evs[0].Host != "sql-a" {
		t.Fatalf("full name of the picked server: %+v, %v", evs, err)
	}
	for name, csv := range map[string]string{
		"two unlisted servers":         strings.ReplaceAll(withCol, "sql-z", "SQL-Y"),
		"unlisted plus picked, listed": strings.ReplaceAll(withCol, "sql-z", "SQL-A"),
		"server listed elsewhere":      strings.ReplaceAll(withCol, "sql-z", "SQL-B"),
	} {
		if evs, _, err := collect(t, NewXE(), []byte(csv), o); !errors.Is(err, importer.ErrUnknownHost) || len(evs) != 0 {
			t.Errorf("%s: %d events, %v", name, len(evs), err)
		}
	}
	o.AllowUnlistedHost = false
	if _, _, err := collect(t, NewXE(), []byte(withCol), o); !errors.Is(err, importer.ErrUnknownHost) {
		t.Fatalf("discovery: %v", err)
	}
}
