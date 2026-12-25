package blackbox

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

// BL-105/106: the pool with two workers is ambiguous for every other group and named for the iis group; BL-117: each
// unresolved selected target has a fixed word.
func TestTickViewNamesAmbiguousPools(t *testing.T) {
	v := &tickView{states: []TargetState{
		{Kind: "appPool", Name: "Garden", State: targetAmbiguous},
		{Kind: "appPool", Name: "Down", State: targetNotFound},
		{Kind: "service", Name: "Twice", State: targetAmbiguous},
	}}
	if got := v.ambiguousPools(); !reflect.DeepEqual(got, []string{"Garden"}) {
		t.Fatalf("ambiguousPools = %v", got)
	}
}

// Fake resolver inventory: a second worker makes the pool ambiguous (recorded, and the pool is named for the iis group);
// a pool with no worker is not-running; no metrics stand in for either.
func TestTickViewRecordsSelectedTargetWords(t *testing.T) {
	f := newCostFixture()
	f.round()
	f.procs = append(f.procs, ProcInfo{PID: 5000, ParentPID: 4, Start: 11_000, Name: "w3wp.exe"})
	f.insts = []string{"4321_Pool", "5000_Pool"}
	f.mods[5000] = []string{"clr.dll"}
	_, v := f.round()
	want := TargetState{Kind: "appPool", Name: "Pool", State: targetAmbiguous}
	if !slices.Contains(v.states, want) || !reflect.DeepEqual(v.ambiguousPools(), []string{"Pool"}) {
		t.Fatalf("states = %+v pools = %v", v.states, v.ambiguousPools())
	}
	f.insts = nil
	f.procs = f.procs[:costFiller]
	_, v = f.round()
	want.State = targetNotFound
	if !slices.Contains(v.states, want) || len(v.ambiguousPools()) != 0 {
		t.Fatalf("states = %+v", v.states)
	}
}

// BL-105/106: both workers of a pool with no single resolved target are kept, and an unselected pool still is not.
func TestIISGroupKeepsEveryWorkerOfAnAmbiguousPool(t *testing.T) {
	src := &iisFakeSource{}
	for _, inst := range []string{"100_Garden", "200_Garden", "300_other"} {
		src.paths = append(src.paths, iisPoolPaths(inst)...)
		src.readings = append(src.readings, iisPoolReadings(inst, 1, 2, 3)...)
	}
	iisWorkerIdent(src, "w3wp", 100, 5)
	iisWorkerIdent(src, "w3wp#1", 200, 5)
	iisWorkerIdent(src, "w3wp#2", 300, 5)
	g, err := newIISGroup(GroupDeps{Source: src, Cores: 4,
		Targets: func() []ResolvedTarget { return nil }, AmbiguousPools: func() []string { return []string{"garden"} }})
	if err != nil {
		t.Fatal(err)
	}
	grp := collectIIS(t, g.(*iisGroup), time.Unix(1000, 0))
	if grp == nil || len(grp.Workers) != 2 || grp.Workers[0].PID != 100 || grp.Workers[1].PID != 200 {
		t.Fatalf("group = %+v, want both Garden workers", grp)
	}
}

// BL-107: an instance that cannot be read while another can is named in Missing by its label.
func TestSQLHostUnreadableInstanceIsMissing(t *testing.T) {
	v := 1.0
	g := &sqlHostGroup{unavail: map[string]string{"SQL2": sqlHostUnavailableCode},
		targets: map[string]sqlHostTarget{"p": {label: "MSSQLSERVER", set: func(i *SQLHostInstance, f *float64) { i.UserConnections = f }}}}
	grp := g.build(map[string]float64{"p": v})
	var s Sample
	c := &groupCollector{}
	c.applyOutcome(&fakeGroup{name: "sqlHost"}, &workerSlot{ready: true, out: groupOutcome{v: grp}}, time.Unix(1000, 0), &s)
	if !reflect.DeepEqual(s.Missing, []string{"sqlHost:SQL2"}) || s.SQLHost == nil {
		t.Fatalf("missing = %v, sqlHost = %+v", s.Missing, s.SQLHost)
	}
}
