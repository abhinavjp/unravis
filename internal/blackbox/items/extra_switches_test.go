package items

import (
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// The default-off collector rows and the automatic-snapshot rows: absent is unticked, a tick writes the switch, an untick removes it,
// and a save keeps what the screen does not set.
func TestExtraRecorderSwitches(t *testing.T) {
	on := true
	a, _ := ForArea(AreaRecorder)
	cfg := blackbox.Config{
		Collectors:   map[string]blackbox.CollectorSetting{"web.iisroutes": {EverySec: 60}},
		AutoSnapshot: &blackbox.AutoSnapshotSettings{SQLBlockingMinutes: 9},
	}
	sel := recorderSelection(a, cfg)
	rows := []string{"iisRoutes", "tcpPorts", "autoCrashDump", "autoServiceRestart", "autoLowDisk", "autoSqlBlocking"}
	for _, row := range rows {
		if sel.Ticks[row] {
			t.Fatalf("%s ticked by default", row)
		}
		sel.Ticks[row] = true
	}
	apply := func() {
		p, err := ConfigPatchFromSelection(AreaRecorder, sel)
		if err != nil {
			t.Fatal(err)
		}
		p.Apply(&cfg)
	}
	apply()
	for _, id := range []string{"web.iisroutes", "host.tcpports"} {
		if v := cfg.Collectors[id].On; v == nil || *v != on {
			t.Fatalf("%s not written on: %+v", id, cfg.Collectors[id])
		}
	}
	if got := cfg.AutoSnapshotOn(); len(got) != 4 || cfg.AutoSnapshot.SQLBlockingMinutes != 9 || cfg.Collectors["web.iisroutes"].EverySec != 60 {
		t.Fatalf("got %v %+v %+v", got, cfg.AutoSnapshot, cfg.Collectors)
	}
	for _, row := range rows {
		sel.Ticks[row] = false
	}
	apply()
	if _, ok := cfg.Collectors["host.tcpports"]; ok || cfg.Collectors["web.iisroutes"].On != nil || len(cfg.AutoSnapshotOn()) != 0 || cfg.AutoSnapshot.SQLBlockingMinutes != 9 {
		t.Fatalf("untick left %+v %+v", cfg.Collectors, cfg.AutoSnapshot)
	}
	cfg.AutoSnapshot = nil
	apply()
	if cfg.AutoSnapshot != nil {
		t.Fatal("an autoSnapshot block appeared with nothing on")
	}
}

// The catalog's defaultOff and autoTrigger agree with the recorder.
func TestExtraRowsMatchTheRecorder(t *testing.T) {
	a, _ := ForArea(AreaRecorder)
	var triggers []string
	for _, i := range a.Items {
		if i.Collector != "" {
			info, ok := blackbox.LookupCollector(i.Collector)
			if !ok || info.DefaultOff != i.DefaultOff {
				t.Errorf("%s: catalog defaultOff %v, recorder %+v", i.ID, i.DefaultOff, info)
			}
		}
		if i.AutoTrigger != "" {
			triggers = append(triggers, i.AutoTrigger)
			if autoKeys[i.AutoTrigger] == "" {
				t.Errorf("%s: unknown trigger %q", i.ID, i.AutoTrigger)
			}
		}
	}
	if len(triggers) != len(blackbox.AutoTriggers()) {
		t.Errorf("triggers %v", triggers)
	}
}
