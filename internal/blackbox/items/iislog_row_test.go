package items

import (
	"slices"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-AUD-076 (BL-1002 P-10, D-2 A): What to record has its own "IIS request logs (numbers only)" row in the Recorder area, on by
// default, that switches only the web.iislog collector and reads back from the recorder's settings. The same row is what
// `unravis blackbox items --area recorder`, `unravis blackbox record set` and the MCP tools read and write (one catalog).
func TestRecorderRowIISLogSwitchesOnlyItsCollector(t *testing.T) {
	a := Load().Areas[AreaRecorder]
	row, ok := a.Find("iisLog")
	if !ok || row.Kind != "check" || row.Label != "IIS request logs (numbers only)" || row.Cost != "Light" || row.NeedsRight == "" {
		t.Fatalf("recorder row iisLog = %+v (found %v)", row, ok)
	}
	if rec, _ := a.StartingPoint("recommended"); !slices.Contains(rec.ItemIDs, "iisLog") {
		t.Errorf("the recommended starting point leaves IIS request logs off: %v", rec.ItemIDs)
	}
	if _, ok := blackbox.LookupCollector(recorderCollectors["iisLog"]); !ok || recorderCollectors["iisLog"] != "web.iislog" {
		t.Fatalf("iisLog maps to %q", recorderCollectors["iisLog"])
	}

	// A recorder with no setting for the collector reads it as on; an explicit off reads back as unticked.
	on, err := SelectionFromConfig(AreaRecorder, blackbox.Config{})
	if err != nil || !on.Ticks["iisLog"] {
		t.Fatalf("default: iisLog ticked = %v (%v)", on.Ticks["iisLog"], err)
	}
	no := false
	offCfg := blackbox.Config{Collectors: map[string]blackbox.CollectorSetting{"web.iislog": {On: &no}}}
	off, err := SelectionFromConfig(AreaRecorder, offCfg)
	if err != nil || off.Ticks["iisLog"] {
		t.Fatalf("switched off: iisLog ticked = %v (%v)", off.Ticks["iisLog"], err)
	}

	// Unticking it writes web.iislog off and nothing else changes.
	sel, err := on.With(a, []string{"iisLog"}, false)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := ConfigPatchFromSelection(AreaRecorder, on)
	p, err := ConfigPatchFromSelection(AreaRecorder, sel)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := p.Collectors["web.iislog"]; !ok || v {
		t.Fatalf("patch collectors = %v, want web.iislog off", p.Collectors)
	}
	for id, v := range before.Collectors {
		if id != "web.iislog" && p.Collectors[id] != v {
			t.Errorf("collector %s changed from %v to %v", id, v, p.Collectors[id])
		}
	}
	for k, v := range before.Record {
		if p.Record[k] != v {
			t.Errorf("record switch %s changed", k)
		}
	}
}

// The row-to-collector map is read from the catalog's "collector" field (R1 of check-blackbox-matrix: no door keeps a literal
// list of collector names), and only a Recorder row may carry one.
func TestRecorderCollectorsComeFromTheCatalog(t *testing.T) {
	got := RecorderCollectors()
	want := map[string]string{}
	for _, it := range Load().Areas[AreaRecorder].Items {
		if it.Collector != "" {
			want[it.ID] = it.Collector
		}
	}
	if len(got) == 0 || len(got) != len(want) || got["iisLog"] != "web.iislog" {
		t.Fatalf("RecorderCollectors() = %v, catalog says %v", got, want)
	}
	c := Catalog{Areas: map[string]AreaCatalog{}}
	for k, v := range Load().Areas { // a copy: Load's catalog is shared
		v.Items = slices.Clone(v.Items)
		c.Areas[k] = v
	}
	if err := Validate(c); err != nil {
		t.Fatalf("the copied catalog does not validate: %v", err)
	}
	a := c.Areas[AreaSQL]
	a.Items = append(a.Items, Item{ID: "stray", Kind: KindCheck, Cost: CostLight, Label: "x", Plain: "x", Collector: "web.iislog"})
	c.Areas[AreaSQL] = a
	if err := Validate(c); err == nil {
		t.Error("a Checks row naming a collector passed validation")
	}
}
