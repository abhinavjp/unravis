package mcp

import (
	"slices"
	"testing"
)

// BL-1002 P-04 (BL-AUD-076): the left-out counts the recorder writes come back through blackbox_get_series (and so through
// `unravis blackbox series` and Code mode, which run the same tool) as the same group lines the screen's route answers. On a
// host with several sites the whole group is cut at the tool's 40 lines (the help says so); one chosen site always brings the
// group's own lines back, so that is the door the help names for the reasons.
func TestBBIISLogLeftOutThroughTheTool(t *testing.T) {
	e := newIISEnv(t)
	screen := map[string]bool{}
	for _, l := range e.screenLines() {
		screen[l.Key] = true
	}
	for _, sel := range [][]string{{"iisLog.W3SVC1"}, {"iisLog.W3SVC12"}} {
		keys := lineKeys(e.mustCall(sel...))
		for _, k := range []string{"iisLog.leftOutNotDaily", "iisLog.leftOutOff"} {
			if !screen[k] {
				t.Fatalf("the screen's route has no %s line", k)
			}
			if !slices.Contains(keys, k) {
				t.Errorf("%v: the tool lacks %s (it gave %v)", sel, k, keys)
			}
		}
		if slices.Contains(keys, "iisLog.leftOutCentral") || screen["iisLog.leftOutCentral"] {
			t.Errorf("%v: a zero left-out count was answered as a line", sel)
		}
	}
}
