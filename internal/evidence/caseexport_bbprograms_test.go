package evidence

import (
	"strings"
	"testing"
)

// BL-700: the figures of the programs the Blackbox watches keep their object and counter names in a case export, and their
// instance (the case's keyed label of the program, "pool-<hex>" or "service-<hex>") is keyed again under the export key, so
// two exports of one case cannot be joined by it.
func TestCaseExportKeepsBlackboxProgramFigures(t *testing.T) {
	names := map[string][]string{
		"Blackbox Programs": {"% Processor Time", "Working Set", "Private Bytes", "IO Read Bytes/sec", "IO Write Bytes/sec",
			"Page File Bytes", "Virtual Bytes", "Elapsed Time"},
		"Blackbox Programs .NET": {"Gen 0 heap size", "Gen 1 heap size", "Gen 2 heap size", "Large Object Heap size", "% Time in GC",
			"Allocated Bytes/sec", "Contention Rate / sec", "# of current logical Threads", "# of Exceps Thrown / sec"},
	}
	var ev []Event
	type want struct{ object, counter string }
	wants := map[int]want{}
	n := 1
	for object, counters := range names {
		for _, c := range counters {
			e := caseEvent("blackbox-source", "counter", n, map[string]string{"object": object, "counter": c, "instance": "pool-1a2b3c4d"})
			v := 1.0
			e.Value, e.Unit, e.DurationMs = &v, "count", nil
			ev = append(ev, e)
			wants[n] = want{object, c}
			n++
		}
	}
	e, raw := mustBuildCase(t, CaseInput{Events: ev, Now: testNow, Key: caseKey(12)})
	for i, w := range wants {
		got := eventByID(t, e, 12, caseEvID("blackbox-source", i)).Attrs
		if got["object"] != w.object || got["counter"] != w.counter {
			t.Errorf("%s / %s exported as %v", w.object, w.counter, got)
		}
		if got["instance"] == "" || got["instance"] == "pool-1a2b3c4d" {
			t.Errorf("instance %q, want it keyed again under the export key", got["instance"])
		}
	}
	if strings.Contains(string(raw), "1a2b3c4d") {
		t.Error("the case's own program label reached the export")
	}
}
