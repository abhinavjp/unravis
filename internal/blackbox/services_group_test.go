package blackbox

import (
	"testing"
	"time"
)

// BL-1008 P-02: the group records installed watched services, keeps one that was removed, and names a missing owner one.
func TestBL1008ServicesGroupReadsWatchedServices(t *testing.T) {
	old := listServiceRows
	defer func() { listServiceRows = old }()
	rows := []serviceRow{{Name: "W3SVC", State: 4, PID: 10}, {Name: "Spooler", State: 4, PID: 40}, {Name: "MyApi", State: 1, ExitCode: 1067}}
	listServiceRows = func() ([]serviceRow, error) { return rows, nil }
	g, err := newServicesGroup(GroupDeps{Config: Config{Services: &ServicesSettings{Watch: []string{"myapi", "gone"}}}})
	if err != nil {
		t.Fatal(err)
	}
	read := func(i int) *ServicesGroup {
		v, err := g.Collect(time.Unix(int64(i*15), 0), 15)
		if err != nil {
			t.Fatal(err)
		}
		return v.(*ServicesGroup)
	}
	a := read(1)
	if len(a.Items) != 2 || a.Items[0].Name != "MyApi" || a.Items[0].ExitCode == nil || *a.Items[0].ExitCode != 1067 || a.Items[1].Name != "W3SVC" || len(a.NotFound) != 1 {
		t.Fatalf("%+v", a)
	}
	rows = rows[1:] // W3SVC removed
	if b := read(2); len(b.Items) != 2 || b.Items[1].Name != "W3SVC" || b.Items[1].State != ServiceNotInstalled {
		t.Fatalf("%+v", b)
	}
	listServiceRows = func() ([]serviceRow, error) { return nil, errServicesUnread }
	if _, err := newServicesGroup(GroupDeps{}); err != errNotApplicable {
		t.Fatalf("unlistable: %v", err)
	}
}
