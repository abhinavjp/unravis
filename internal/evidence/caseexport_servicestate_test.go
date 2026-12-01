package evidence

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Blackbox's service-state event is exported as itself. Its attributes are service and state only; any other
// attribute (here a planted command text) is not kept.
func TestCaseExportBlackboxServiceStateKeepsServiceAndState(t *testing.T) {
	if !exportKinds["blackbox-source"]["service-state"] {
		t.Fatal("blackbox-source does not allow service-state")
	}
	ev := []Event{caseEvent("blackbox-source", "service-state", 1, map[string]string{
		"service": "mongo", "state": "not-trusted", "command": "find secret-7f3a body"})}
	e, raw := mustBuildCase(t, CaseInput{Events: ev, Now: testNow, Key: caseKey(12)})
	x := eventByID(t, e, 12, caseEvID("blackbox-source", 1))
	if x.Kind != "service-state" {
		t.Errorf("kind = %q", x.Kind)
	}
	if strings.Contains(string(raw), "secret-7f3a") {
		t.Error("a planted command text reached the export")
	}
	for _, a := range []string{"service", "state"} {
		if _, ok := exportPolicy["blackbox-source"][a]; !ok {
			t.Errorf("blackbox-source has no %q attribute policy, so the export drops it; exported attrs: %v", a, x.Attrs)
		}
	}
	// "command" is a known attribute of the source, so it stays as a key, but a value outside its enum is removed.
	if x.Attrs["service"] != "mongo" || x.Attrs["state"] != "not-trusted" || x.Attrs["command"] != "[removed]" || len(x.Attrs) != 3 {
		t.Errorf("attrs = %v, want service and state kept and the planted command removed", x.Attrs)
	}
}

// Every figure name the Blackbox importer writes (kept in its lane-names.json) is in the export enum, so a new importer
// figure fails here until it is added.
func TestCaseExportBlackboxMetricsCoverLaneNames(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "importer", "bbsource", "testdata", "lane-names.json"))
	if err != nil {
		t.Fatal(err)
	}
	var lanes []struct {
		Metric string `json:"metric"`
	}
	if err := json.Unmarshal(raw, &lanes); err != nil {
		t.Fatal(err)
	}
	if len(lanes) == 0 {
		t.Fatal("lane-names.json is empty")
	}
	for _, l := range lanes {
		if blackboxMetrics[strings.ToLower(l.Metric)] != l.Metric {
			t.Errorf("metric %q is not in the blackboxMetrics export enum", l.Metric)
		}
	}
}
