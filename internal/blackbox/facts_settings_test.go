package blackbox

import (
	"testing"
	"time"
)

// BL-801: a changed hotfix list, task set, firewall rule set or DNS setting shows as a change; a reading that did not
// read them does not.
func TestBL801HostSettingChangesShow(t *testing.T) {
	at := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	before := &FactsGroup{Hotfixes: []string{"KB5034000"}, ScheduledTasks: setFact([]string{"a", "b"}),
		Firewall: setFact([]string{"r1"}), DNS: setFact([]string{"if=10.0.0.1"})}
	after := &FactsGroup{Hotfixes: []string{"KB5034000", "KB5035000"}, ScheduledTasks: setFact([]string{"b", "a"}),
		Firewall: setFact([]string{"r1", "r2"}), DNS: setFact([]string{"if=10.0.0.2"})}
	v := BuildFactsView([]Sample{{T: at, Facts: before}, {T: at.Add(time.Hour), Facts: after}})
	var got []string
	for _, c := range v.Changes {
		got = append(got, c.What+" "+c.Name)
	}
	want := []string{"hotfix-added KB5035000", "firewall-rules ", "dns-settings "}
	if len(got) != len(want) {
		t.Fatalf("changes = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("changes = %q, want %q", got, want)
		}
	}
	if v.Latest.ScheduledTasks == nil || v.Latest.ScheduledTasks.Count != 2 {
		t.Fatalf("latest tasks = %+v", v.Latest.ScheduledTasks)
	}
	old := BuildFactsView([]Sample{{T: at, Facts: &FactsGroup{}}, {T: at.Add(time.Hour), Facts: after}})
	if len(old.Changes) != 0 {
		t.Fatalf("an older reading without the values gave changes: %+v", old.Changes)
	}
}

func TestBL801HotfixViewIsNewestFirstAndACutListRemovesNothing(t *testing.T) {
	at := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	v := BuildFactsView([]Sample{
		{T: at, Facts: &FactsGroup{Hotfixes: []string{"KB5035000", "KB5034000"}}},
		{T: at.Add(time.Hour), Facts: &FactsGroup{Hotfixes: []string{"KB5036000", "KB5035000"}, Unread: []string{"hotfixes: truncated"}}},
	})
	if v.Latest.Hotfixes[0] != "KB5036000" {
		t.Fatalf("latest = %q", v.Latest.Hotfixes)
	}
	if len(v.Changes) != 1 || v.Changes[0].What != "hotfix-added" {
		t.Fatalf("changes = %+v", v.Changes)
	}
}

func TestBL801HotfixListIsBoundedNewestFirst(t *testing.T) {
	got := boundFacts(&FactsGroup{Hotfixes: []string{"KB999999", "KB5035000", "KB999999"}}).Hotfixes
	if len(got) != 2 || got[0] != "KB5035000" {
		t.Fatalf("hotfixes = %q", got)
	}
	if boundFacts(&FactsGroup{}).Hotfixes != nil {
		t.Fatal("not read became an empty list")
	}
}

// BL-1378: a monthly update's package names carry no KB number; its install folder does. Component packages that share the
// folder are not counted.
func TestBL1378RollupUpdateKBComesFromTheInstallFolder(t *testing.T) {
	const loc = `\\?\C:\WINDOWS\SoftwareDistribution\Download\5e4b\metadata\Windows11.0-KB5143899-x64\`
	if got := rollupKB("Package_for_RollupFix~31bf3856ad364e35~amd64~~26100.10253.1.1", loc); got != "KB5143899" {
		t.Fatalf("rollup = %q", got)
	}
	if got := rollupKB("Microsoft-Windows-Client~31bf3856ad364e35~amd64~~10.0.26100.1", loc); got != "" {
		t.Fatalf("component = %q", got)
	}
}
