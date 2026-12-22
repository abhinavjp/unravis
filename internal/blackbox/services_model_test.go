// BL-1008: tests of the service state model (state words, tracker, cap, defaults).
package blackbox

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// svcT0 is the time of the first round in these tests; round i is svcT0 + i*15s.
var svcT0 = time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

func svcRound(i int) time.Time { return svcT0.Add(time.Duration(i) * 15 * time.Second) }

func svcOK(name string, state uint8, pid uint32) serviceReading {
	return serviceReading{Name: name, State: state, PID: pid, Read: serviceReadOK}
}

func svcAbsent(name string, owner bool) serviceReading {
	return serviceReading{Name: name, OwnerAdded: owner, Read: serviceReadAbsent}
}

func svcUnreadable(name string) serviceReading {
	return serviceReading{Name: name, Read: serviceReadUnreadable}
}

// svcRow returns the row of name in g, or fails.
func svcRow(t *testing.T, g *ServicesGroup, name string) ServiceRow {
	t.Helper()
	if g == nil {
		t.Fatalf("no services block, want a row for %s", name)
	}
	for _, r := range g.Items {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no row for %s in %+v", name, g.Items)
	return ServiceRow{}
}

func svcHasRow(g *ServicesGroup, name string) bool {
	if g == nil {
		return false
	}
	for _, r := range g.Items {
		if strings.EqualFold(r.Name, name) {
			return true
		}
	}
	return false
}

func TestServicesTrackerFirstReadNeverCounts(t *testing.T) {
	for _, state := range []uint8{ServiceStopped, ServiceStartPending, ServiceStopPending, ServiceRunning, ServiceContinuePending, ServicePausePending, ServicePaused} {
		tr := newServiceTracker()
		g := tr.round(svcRound(0), []serviceReading{svcOK("W3SVC", state, 100)}, nil)
		row := svcRow(t, g, "W3SVC")
		if row.Restarts != 0 || row.ChangedAt != nil {
			t.Errorf("first read in state %d: restarts %d changedAt %v, want 0 and none", state, row.Restarts, row.ChangedAt)
		}
		if row.State != state {
			t.Errorf("first read: state %d, want %d", row.State, state)
		}
	}

	// A service first seen later in the run is a first read too.
	tr := newServiceTracker()
	tr.round(svcRound(0), []serviceReading{svcOK("W3SVC", ServiceRunning, 100)}, nil)
	g := tr.round(svcRound(1), []serviceReading{svcOK("W3SVC", ServiceRunning, 100), svcOK("MongoDB", ServiceRunning, 200)}, nil)
	if row := svcRow(t, g, "MongoDB"); row.Restarts != 0 || row.ChangedAt != nil {
		t.Errorf("service first seen in round 2: restarts %d changedAt %v, want 0 and none", row.Restarts, row.ChangedAt)
	}

	// Two reads of the same running process never count.
	for i := 2; i < 5; i++ {
		g = tr.round(svcRound(i), []serviceReading{svcOK("W3SVC", ServiceRunning, 100)}, nil)
	}
	if row := svcRow(t, g, "W3SVC"); row.Restarts != 0 || row.ChangedAt != nil {
		t.Errorf("steady running: restarts %d changedAt %v, want 0 and none", row.Restarts, row.ChangedAt)
	}

	// A new run (a new tracker) starts counting again: what was seen before is not remembered.
	old := newServiceTracker()
	old.round(svcRound(0), []serviceReading{svcOK("W3SVC", ServiceRunning, 1)}, nil)
	old.round(svcRound(1), []serviceReading{svcOK("W3SVC", ServiceStopped, 0)}, nil)
	if row := svcRow(t, old.round(svcRound(2), []serviceReading{svcOK("W3SVC", ServiceRunning, 2)}, nil), "W3SVC"); row.Restarts != 1 {
		t.Fatalf("old run: restarts %d, want 1", row.Restarts)
	}
	fresh := newServiceTracker()
	if row := svcRow(t, fresh.round(svcRound(3), []serviceReading{svcOK("W3SVC", ServiceRunning, 2)}, nil), "W3SVC"); row.Restarts != 0 || row.ChangedAt != nil {
		t.Errorf("new run: restarts %d changedAt %v, want 0 and none", row.Restarts, row.ChangedAt)
	}
}

func TestServicesTrackerRestartRules(t *testing.T) {
	type step struct {
		state    uint8
		pid      uint32
		restarts uint32
		changed  int // round index of changedAt, -1 for none
	}
	cases := []struct {
		name  string
		steps []step
	}{
		{"same running process", []step{{4, 100, 0, -1}, {4, 100, 0, -1}, {4, 100, 0, -1}}},
		{"process id change while running", []step{{4, 100, 0, -1}, {4, 200, 1, -1}, {4, 200, 1, -1}, {4, 300, 2, -1}}},
		{"running stopped running", []step{{4, 100, 0, -1}, {1, 0, 0, 1}, {4, 300, 1, 2}}},
		{"one stop and start is one restart", []step{{4, 100, 0, -1}, {3, 100, 0, 1}, {1, 0, 0, 2}, {2, 0, 1, 3}, {4, 400, 1, 4}}},
		{"stopped first then starting", []step{{1, 0, 0, -1}, {2, 0, 1, 1}, {4, 50, 1, 2}}},
		{"stopped first then running", []step{{1, 0, 0, -1}, {4, 50, 1, 1}}},
		{"stopping first then running", []step{{3, 7, 0, -1}, {4, 8, 1, 1}}},
		{"start pending first then running", []step{{2, 0, 0, -1}, {4, 60, 0, 1}}},
		{"running stopping running", []step{{4, 1, 0, -1}, {3, 1, 0, 1}, {4, 2, 1, 2}}},
		{"running paused running is no restart", []step{{4, 1, 0, -1}, {6, 1, 0, 1}, {7, 1, 0, 2}, {5, 1, 0, 3}, {4, 1, 0, 4}}},
		{"two flaps", []step{{4, 1, 0, -1}, {1, 0, 0, 1}, {4, 2, 1, 2}, {1, 0, 1, 3}, {4, 3, 2, 4}}},
		{"changedAt stays until the next change", []step{{4, 1, 0, -1}, {1, 0, 0, 1}, {1, 0, 0, 1}, {1, 0, 0, 1}, {2, 0, 1, 4}, {2, 0, 1, 4}}},
		{"stopped stays stopped", []step{{1, 0, 0, -1}, {1, 0, 0, -1}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := newServiceTracker()
			for i, s := range c.steps {
				row := svcRow(t, tr.round(svcRound(i), []serviceReading{svcOK("MSSQLSERVER", s.state, s.pid)}, nil), "MSSQLSERVER")
				if row.State != s.state {
					t.Fatalf("round %d: state %d, want %d", i, row.State, s.state)
				}
				if row.Restarts != s.restarts {
					t.Fatalf("round %d: restarts %d, want %d", i, row.Restarts, s.restarts)
				}
				switch {
				case s.changed < 0 && row.ChangedAt != nil:
					t.Fatalf("round %d: changedAt %v, want none", i, row.ChangedAt)
				case s.changed >= 0 && (row.ChangedAt == nil || !row.ChangedAt.Equal(svcRound(s.changed))):
					t.Fatalf("round %d: changedAt %v, want %v", i, row.ChangedAt, svcRound(s.changed))
				}
			}
		})
	}

	t.Run("exit code only while stopped", func(t *testing.T) {
		tr := newServiceTracker()
		r := svcOK("W3SVC", ServiceRunning, 10)
		r.ExitCode = 1067
		if row := svcRow(t, tr.round(svcRound(0), []serviceReading{r}, nil), "W3SVC"); row.ExitCode != nil {
			t.Fatalf("running: exitCode %d, want none", *row.ExitCode)
		}
		r.State, r.PID = ServiceStopPending, 10
		if row := svcRow(t, tr.round(svcRound(1), []serviceReading{r}, nil), "W3SVC"); row.ExitCode != nil {
			t.Fatalf("stop pending: exitCode %d, want none", *row.ExitCode)
		}
		r.State, r.PID = ServiceStopped, 0
		row := svcRow(t, tr.round(svcRound(2), []serviceReading{r}, nil), "W3SVC")
		if row.ExitCode == nil || *row.ExitCode != 1067 {
			t.Fatalf("stopped: exitCode %v, want 1067", row.ExitCode)
		}
		r.ExitCode = 0
		row = svcRow(t, tr.round(svcRound(3), []serviceReading{r}, nil), "W3SVC")
		if row.ExitCode == nil || *row.ExitCode != 0 {
			t.Fatalf("stopped normally: exitCode %v, want 0 (present)", row.ExitCode)
		}
	})
}

func TestServicesTrackerAbsentAndUnreadable(t *testing.T) {
	t.Run("absent after seen is state 0 and a change", func(t *testing.T) {
		tr := newServiceTracker()
		tr.round(svcRound(0), []serviceReading{svcOK("Redis", ServiceRunning, 5)}, nil)
		for i := 1; i <= 2; i++ {
			row := svcRow(t, tr.round(svcRound(i), []serviceReading{svcAbsent("Redis", false)}, nil), "Redis")
			if row.State != ServiceNotInstalled {
				t.Fatalf("round %d: state %d, want 0 (not installed)", i, row.State)
			}
			if row.ChangedAt == nil || !row.ChangedAt.Equal(svcRound(1)) {
				t.Fatalf("round %d: changedAt %v, want %v", i, row.ChangedAt, svcRound(1))
			}
			if row.ExitCode != nil {
				t.Fatalf("round %d: not installed carries an exit code", i)
			}
		}
		row := svcRow(t, tr.round(svcRound(3), []serviceReading{svcOK("Redis", ServiceRunning, 9)}, nil), "Redis")
		if row.State != ServiceRunning || row.ChangedAt == nil || !row.ChangedAt.Equal(svcRound(3)) {
			t.Fatalf("back again: state %d changedAt %v", row.State, row.ChangedAt)
		}
	})

	t.Run("absent and never seen gives no row", func(t *testing.T) {
		tr := newServiceTracker()
		if g := tr.round(svcRound(0), []serviceReading{svcAbsent("MongoDB", false), svcAbsent("Memurai", false)}, nil); g != nil {
			t.Fatalf("default names not installed: block %+v, want none", g)
		}
	})

	t.Run("unreadable gives no row and a name", func(t *testing.T) {
		tr := newServiceTracker()
		tr.round(svcRound(0), []serviceReading{svcOK("W3SVC", ServiceRunning, 10), svcOK("WAS", ServiceRunning, 10)}, nil)
		g := tr.round(svcRound(1), []serviceReading{svcUnreadable("W3SVC"), svcOK("WAS", ServiceRunning, 10)}, nil)
		if svcHasRow(g, "W3SVC") {
			t.Fatalf("unreadable service has a row: %+v", g.Items)
		}
		if !slices.Equal(g.Unreadable, []string{"W3SVC"}) {
			t.Fatalf("unreadable = %v, want [W3SVC]", g.Unreadable)
		}
		// The next good read compares with the last good read: same process, no change, no restart.
		g = tr.round(svcRound(2), []serviceReading{svcOK("W3SVC", ServiceRunning, 10), svcOK("WAS", ServiceRunning, 10)}, nil)
		if row := svcRow(t, g, "W3SVC"); row.Restarts != 0 || row.ChangedAt != nil {
			t.Fatalf("after unreadable: restarts %d changedAt %v, want 0 and none", row.Restarts, row.ChangedAt)
		}
		if len(g.Unreadable) != 0 {
			t.Fatalf("unreadable kept after a good read: %v", g.Unreadable)
		}
		tr.round(svcRound(3), []serviceReading{svcUnreadable("W3SVC")}, nil)
		row := svcRow(t, tr.round(svcRound(4), []serviceReading{svcOK("W3SVC", ServiceStopped, 0)}, nil), "W3SVC")
		if row.ChangedAt == nil || !row.ChangedAt.Equal(svcRound(4)) {
			t.Fatalf("change after unreadable: changedAt %v, want %v", row.ChangedAt, svcRound(4))
		}
	})

	t.Run("unreadable never seen is named", func(t *testing.T) {
		g := newServiceTracker().round(svcRound(0), []serviceReading{svcUnreadable("MSSQL$SQL2022")}, nil)
		if g == nil || len(g.Items) != 0 || !slices.Equal(g.Unreadable, []string{"MSSQL$SQL2022"}) {
			t.Fatalf("block = %+v, want no rows and unreadable [MSSQL$SQL2022]", g)
		}
	})

	t.Run("a state outside 1 to 7 is unreadable, never a guess", func(t *testing.T) {
		tr := newServiceTracker()
		tr.round(svcRound(0), []serviceReading{svcOK("WAS", ServiceRunning, 3)}, nil)
		for _, bad := range []uint8{0, 8, 255} {
			g := tr.round(svcRound(1), []serviceReading{svcOK("WAS", bad, 3)}, nil)
			if svcHasRow(g, "WAS") || g == nil || !slices.Equal(g.Unreadable, []string{"WAS"}) {
				t.Fatalf("state %d: block %+v, want no row and unreadable [WAS]", bad, g)
			}
		}
	})

	t.Run("a name that fails the safe-name rule is never written", func(t *testing.T) {
		g := newServiceTracker().round(svcRound(0), []serviceReading{
			svcOK(`C:\Windows\svc.exe`, ServiceRunning, 1), // winok: string data, not a path
			svcUnreadable("bad name"),
			svcAbsent("bad/name", true),
		}, nil)
		if g != nil {
			t.Fatalf("unsafe names reached the block: %+v", g)
		}
	})
}

func TestServicesDefaultWatchList(t *testing.T) {
	watched := []string{
		"W3SVC", "w3svc", "WAS", "MSSQLSERVER", "mssqlserver", "MSSQL$SQL2022", "mssql$sqlexpress", "SQLSERVERAGENT",
		"SQLAgent$SQL2022", "SQLAGENT$X", "Redis", "redis", "Redis6380", "Redis-Sentinel", "Memurai", "Memurai-Sentinel", "MongoDB",
		"mongodb", "UnravisBlackbox", "UnravisBlackboxSql", "UnravisKeeper", "unraviskeeper",
	}
	for _, n := range watched {
		if !defaultServiceWatch(n) {
			t.Errorf("defaultServiceWatch(%q) = false, want true", n)
		}
	}
	notWatched := []string{
		"", "SQLBrowser", "MSDTC", "salt-minion", "MSSQL", "MSSQL$", "SQLAgent$", "MSSQLFDLauncher", "MSSQLServerOLAPService",
		"SQLAgent", "MongoDBRouter", "W3SVCX", "WASX", "UnravisBlackboxX", "Spooler", "MSSQL$bad name", `Redis\x`,
		"SQLSERVERAGENT2", "UnravisKeeperOld",
	}
	for _, n := range notWatched {
		if defaultServiceWatch(n) {
			t.Errorf("defaultServiceWatch(%q) = true, want false", n)
		}
	}
	if got := ServiceStateWord(ServiceNotInstalled); got != "not installed" {
		t.Errorf("word for 0 = %q", got)
	}
	words := map[uint8]string{1: "stopped", 2: "starting", 3: "stopping", 4: "running", 5: "resuming", 6: "pausing", 7: "paused"}
	for n, w := range words {
		if got := ServiceStateWord(n); got != w {
			t.Errorf("ServiceStateWord(%d) = %q, want %q", n, got, w)
		}
	}
	if got := ServiceStateWord(8); got != "" {
		t.Errorf("ServiceStateWord(8) = %q, want empty", got)
	}
}

func TestServicesTruncationKeepsOwnerAddedNames(t *testing.T) {
	var owner, defaults []string
	for i := 1; i <= 8; i++ {
		owner = append(owner, fmt.Sprintf("OwnerSvc%d", i))
	}
	// 12 SQL instances, given out of order: the cap keeps defaults by name.
	for i := 12; i >= 1; i-- {
		defaults = append(defaults, fmt.Sprintf("MSSQL$INST%02d", i))
	}
	kept, leftOut := capWatched(owner, nil, defaults)
	if len(kept) != maxServiceRows {
		t.Fatalf("kept %d, want %d", len(kept), maxServiceRows)
	}
	if !slices.Equal(kept[:8], owner) {
		t.Fatalf("owner-added names not first and all kept: %v", kept)
	}
	wantDefaults := []string{"MSSQL$INST01", "MSSQL$INST02", "MSSQL$INST03", "MSSQL$INST04", "MSSQL$INST05", "MSSQL$INST06", "MSSQL$INST07", "MSSQL$INST08"}
	if !slices.Equal(kept[8:], wantDefaults) {
		t.Fatalf("defaults kept %v, want %v", kept[8:], wantDefaults)
	}
	wantLeft := []string{"MSSQL$INST09", "MSSQL$INST10", "MSSQL$INST11", "MSSQL$INST12"}
	if !slices.Equal(leftOut, wantLeft) {
		t.Fatalf("left out %v, want %v", leftOut, wantLeft)
	}

	var readings []serviceReading
	for _, n := range kept {
		readings = append(readings, svcOK(n, ServiceRunning, 1))
	}
	g := newServiceTracker().round(svcRound(0), readings, leftOut)
	if !g.Truncated || !slices.Equal(g.LeftOut, wantLeft) || len(g.Items) != maxServiceRows {
		t.Fatalf("block: truncated %v leftOut %v rows %d", g.Truncated, g.LeftOut, len(g.Items))
	}

	t.Run("targets come between owner-added and default names", func(t *testing.T) {
		kept, leftOut := capWatched(owner, []string{"AppSvcB", "AppSvcA"}, defaults)
		if !slices.Equal(kept[:8], owner) || !slices.Equal(kept[8:10], []string{"AppSvcB", "AppSvcA"}) || !slices.Equal(kept[10:], wantDefaults[:6]) {
			t.Fatalf("kept %v", kept)
		}
		if len(leftOut) != 6 || leftOut[0] != "MSSQL$INST07" {
			t.Fatalf("left out %v", leftOut)
		}
	})

	t.Run("one row per name ignoring case", func(t *testing.T) {
		kept, leftOut := capWatched([]string{"W3SVC"}, []string{"w3svc", "MyPool"}, []string{"W3svc", "WAS"})
		if !slices.Equal(kept, []string{"W3SVC", "MyPool", "WAS"}) || len(leftOut) != 0 {
			t.Fatalf("kept %v left out %v", kept, leftOut)
		}
	})

	t.Run("no cap below 16 names", func(t *testing.T) {
		kept, leftOut := capWatched(nil, nil, []string{"WAS", "W3SVC"})
		if !slices.Equal(kept, []string{"W3SVC", "WAS"}) || leftOut != nil {
			t.Fatalf("kept %v left out %v", kept, leftOut)
		}
		if g := newServiceTracker().round(svcRound(0), []serviceReading{svcOK("W3SVC", 4, 1)}, leftOut); g.Truncated || g.LeftOut != nil {
			t.Fatalf("block truncated without a cap: %+v", g)
		}
	})

	t.Run("left out names are at most 16 and only safe ones are named", func(t *testing.T) {
		var many []string
		for i := 0; i < 40; i++ {
			many = append(many, fmt.Sprintf("MSSQL$I%02d", i))
		}
		kept, leftOut := capWatched(nil, []string{"My Service"}, many)
		if len(kept) != maxServiceRows || slices.Contains(kept, "My Service") {
			t.Fatalf("kept %v", kept)
		}
		g := newServiceTracker().round(svcRound(0), []serviceReading{svcOK(kept[0], 4, 1)}, leftOut)
		if !g.Truncated || len(g.LeftOut) != maxServiceLeftOut || slices.Contains(g.LeftOut, "My Service") {
			t.Fatalf("block: truncated %v leftOut %v", g.Truncated, g.LeftOut)
		}
		// Only an unsafe name handed in as left out: it was never a candidate, so it is neither named nor counted.
		g = newServiceTracker().round(svcRound(0), []serviceReading{svcOK("WAS", 4, 1)}, []string{"My Service"})
		if g.Truncated || g.LeftOut != nil {
			t.Fatalf("unsafe only: truncated %v leftOut %v", g.Truncated, g.LeftOut)
		}
	})
}

func TestServicesOwnerAddedMissingNameIsListed(t *testing.T) {
	tr := newServiceTracker()
	readings := []serviceReading{
		svcOK("W3SVC", ServiceRunning, 10),
		svcAbsent("MyAppSvc", true),
		svcAbsent("MongoDB", false),
		svcOK("OwnerSeen", ServiceRunning, 20),
	}
	readings[3].OwnerAdded = true
	g := tr.round(svcRound(0), readings, nil)
	if !slices.Equal(g.NotFound, []string{"MyAppSvc"}) {
		t.Fatalf("notFound = %v, want [MyAppSvc]", g.NotFound)
	}
	if slices.Contains(g.NotFound, "MongoDB") || svcHasRow(g, "MongoDB") || svcHasRow(g, "MyAppSvc") {
		t.Fatalf("default or missing names leaked: %+v", g)
	}

	// Every round in which it is not found, it is listed again.
	gone := svcAbsent("OwnerSeen", true)
	g = tr.round(svcRound(1), []serviceReading{svcOK("W3SVC", ServiceRunning, 10), svcAbsent("MyAppSvc", true), gone}, nil)
	if !slices.Equal(g.NotFound, []string{"MyAppSvc"}) {
		t.Fatalf("round 2 notFound = %v, want [MyAppSvc]", g.NotFound)
	}
	// An owner name found earlier in the run and gone is state 0, not notFound.
	if row := svcRow(t, g, "OwnerSeen"); row.State != ServiceNotInstalled {
		t.Fatalf("owner name gone: state %d, want 0", row.State)
	}

	// Only owner names missing: the block still says so.
	g = newServiceTracker().round(svcRound(0), []serviceReading{svcAbsent("MyAppSvc", true)}, nil)
	if g == nil || len(g.Items) != 0 || !slices.Equal(g.NotFound, []string{"MyAppSvc"}) {
		t.Fatalf("block = %+v, want only notFound [MyAppSvc]", g)
	}

	// At most 8 names.
	var many []serviceReading
	for i := 0; i < 12; i++ {
		many = append(many, svcAbsent(fmt.Sprintf("Missing%d", i), true))
	}
	if g = newServiceTracker().round(svcRound(0), many, nil); len(g.NotFound) != maxServiceWatch {
		t.Fatalf("notFound holds %d names, want %d", len(g.NotFound), maxServiceWatch)
	}
}

// TestBL1008ServicesBlockJSON pins the wire shape of the services block in a sample: the keys of REQ-002, the left-out
// fields absent when empty, state 0 and restarts 0 written, and no block at all when the group has nothing to say.
func TestBL1008ServicesBlockJSON(t *testing.T) {
	changed := svcRound(3)
	code := uint32(0)
	s := Sample{V: FormatVersion, Run: "r1", Seq: 4, T: svcRound(4), Services: &ServicesGroup{
		Items: []ServiceRow{
			{Name: "W3SVC", State: ServiceRunning},
			{Name: "MongoDB", State: ServiceStopped, Restarts: 2, ChangedAt: &changed, ExitCode: &code},
			{Name: "Redis", State: ServiceNotInstalled},
		},
		Unreadable: []string{"WAS"}, NotFound: []string{"MyAppSvc"}, LeftOut: []string{"MSSQL$X"}, Truncated: true,
	}}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{
		`"services":{"items":[`,
		`{"name":"W3SVC","state":4,"restarts":0}`,
		`{"name":"MongoDB","state":1,"restarts":2,"changedAt":"2026-12-22T10:00:45Z","exitCode":0}`,
		`{"name":"Redis","state":0,"restarts":0}`,
		`"unreadable":["WAS"]`, `"notFound":["MyAppSvc"]`, `"leftOut":["MSSQL$X"]`, `"truncated":true`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("sample JSON lacks %s:\n%s", want, got)
		}
	}
	var back Sample
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.Services == nil || len(back.Services.Items) != 3 || back.Services.Items[1].ExitCode == nil || *back.Services.Items[1].ExitCode != 0 {
		t.Fatalf("round trip lost data: %+v", back.Services)
	}

	b, err = json.Marshal(Sample{V: FormatVersion, Run: "r1", Seq: 1, T: svcRound(0), Services: &ServicesGroup{Items: []ServiceRow{{Name: "WAS", State: 4}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, absent := range []string{"unreadable", "notFound", "leftOut", "truncated", "changedAt", "exitCode"} {
		if strings.Contains(string(b), absent) {
			t.Errorf("empty %s written: %s", absent, b)
		}
	}
	b, err = json.Marshal(Sample{V: FormatVersion, Run: "r1", Seq: 1, T: svcRound(0)})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "services") {
		t.Errorf("sample without the group writes a services key: %s", b)
	}
}

// TestBL1008ServicesUnsafeTargetNameNeverTruncates: a per-process target of kind service may hold a name the safe-name
// rule refuses (Validate allows up to 128 characters with spaces for targets). No row could carry it, so it is not a
// candidate for the 16 rows: it takes no slot, is not left out, and never makes the block say truncated when 16 or
// fewer names matched.
func TestBL1008ServicesUnsafeTargetNameNeverTruncates(t *testing.T) {
	kept, leftOut := capWatched(nil, []string{"My Service", "AppSvc"}, []string{"WAS", "W3SVC"})
	if !slices.Equal(kept, []string{"AppSvc", "W3SVC", "WAS"}) || leftOut != nil {
		t.Fatalf("kept %v left out %v, want [AppSvc W3SVC WAS] and none", kept, leftOut)
	}
	g := newServiceTracker().round(svcRound(0), []serviceReading{svcOK("AppSvc", 4, 1), svcOK("W3SVC", 4, 2), svcOK("WAS", 4, 2)}, leftOut)
	if g.Truncated || g.LeftOut != nil {
		t.Fatalf("block says truncated with 3 of 16 rows used: %+v", g)
	}
	// An unsafe name handed to round as left out is still not counted.
	if g = newServiceTracker().round(svcRound(0), []serviceReading{svcOK("WAS", 4, 1)}, []string{"My Service"}); g.Truncated || g.LeftOut != nil {
		t.Fatalf("unsafe left-out name set truncated: %+v", g)
	}

	// With 16 safe names plus the unsafe one, the unsafe name takes no slot: exactly the 17th safe name is left out.
	var defaults []string
	for i := 0; i < 17; i++ {
		defaults = append(defaults, fmt.Sprintf("MSSQL$I%02d", i))
	}
	kept, leftOut = capWatched(nil, []string{"My Service"}, defaults)
	if len(kept) != maxServiceRows || !slices.Equal(leftOut, []string{"MSSQL$I16"}) {
		t.Fatalf("kept %d left out %v, want 16 and [MSSQL$I16]", len(kept), leftOut)
	}
	if g = newServiceTracker().round(svcRound(0), []serviceReading{svcOK(kept[0], 4, 1)}, leftOut); !g.Truncated || !slices.Equal(g.LeftOut, leftOut) {
		t.Fatalf("cap dropped a name but block says truncated %v leftOut %v", g.Truncated, g.LeftOut)
	}
}

// TestBL1008ServicesPauseResumeIsNoRestart: pausing and resuming (running, pausing, paused, resuming, running with the
// same process) is not "came up again" (REQ-007, REQ-021), while a stop or a first-seen stop followed by a start is.
func TestBL1008ServicesPauseResumeIsNoRestart(t *testing.T) {
	cases := []struct {
		name     string
		states   []uint8
		pids     []uint32
		restarts uint32
	}{
		{"pause then resume", []uint8{4, 6, 7, 5, 4}, []uint32{1, 1, 1, 1, 1}, 0},
		{"pause and resume twice", []uint8{4, 7, 4, 6, 7, 5, 4}, []uint32{1, 1, 1, 1, 1, 1, 1}, 0},
		{"first seen paused then resumed", []uint8{7, 5, 4}, []uint32{1, 1, 1}, 0},
		{"paused then stopped then started", []uint8{4, 7, 3, 1, 2, 4}, []uint32{1, 1, 1, 0, 0, 2}, 1},
		{"first seen stopped then starts", []uint8{1, 2, 4}, []uint32{0, 0, 5}, 1},
		{"paused then gone then running", []uint8{4, 7, 0, 4}, []uint32{1, 1, 0, 2}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := newServiceTracker()
			var row ServiceRow
			for i, s := range c.states {
				r := svcOK("MSSQLSERVER", s, c.pids[i])
				if s == ServiceNotInstalled {
					r = svcAbsent("MSSQLSERVER", false)
				}
				row = svcRow(t, tr.round(svcRound(i), []serviceReading{r}, nil), "MSSQLSERVER")
			}
			if row.Restarts != c.restarts {
				t.Fatalf("states %v: restarts %d, want %d", c.states, row.Restarts, c.restarts)
			}
		})
	}
}

// TestBL1008ServicesAbsentOwnerNamesTakeNoRowSlot: only installed names and services seen earlier in this run go
// through capWatched; owner-added names that are not installed are handed to round outside the cap, so 8 of them next
// to 16 installed services take none of the 16 rows and do not make the block say truncated.
func TestBL1008ServicesAbsentOwnerNamesTakeNoRowSlot(t *testing.T) {
	var installed []string
	for i := 0; i < maxServiceRows; i++ {
		installed = append(installed, fmt.Sprintf("MSSQL$I%02d", i))
	}
	kept, leftOut := capWatched(nil, nil, installed)
	if len(kept) != maxServiceRows || leftOut != nil {
		t.Fatalf("kept %d left out %v, want 16 and none", len(kept), leftOut)
	}
	var readings []serviceReading
	for _, n := range kept {
		readings = append(readings, svcOK(n, ServiceRunning, 1))
	}
	var missing []string
	for i := 0; i < maxServiceWatch; i++ {
		missing = append(missing, fmt.Sprintf("OwnerMissing%d", i))
		readings = append(readings, svcAbsent(missing[i], true))
	}
	g := newServiceTracker().round(svcRound(0), readings, leftOut)
	if len(g.Items) != maxServiceRows || !slices.Equal(g.NotFound, missing) || g.Truncated || g.LeftOut != nil {
		t.Fatalf("block: rows %d notFound %v truncated %v leftOut %v", len(g.Items), g.NotFound, g.Truncated, g.LeftOut)
	}
}
