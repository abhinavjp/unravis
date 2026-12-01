package evidence

import (
	"strings"
	"testing"
)

func TestBlackboxSourceInflightOpAllowed(t *testing.T) {
	if !exportKinds["blackbox-source"]["inflight-op"] || !exportKinds["blackbox-source"]["mongod-start"] {
		t.Fatal("blackbox-source does not allow inflight-op and mongod-start")
	}
	for _, a := range []string{"op", "ns", "waitingForLock", "numYields", "planSummary"} {
		if _, ok := exportPolicy["blackbox-source"][a]; !ok {
			t.Errorf("blackbox-source has no %s policy", a)
		}
	}
}

// A Mongo in-flight event keeps its allowlisted attributes; a planted command text (a query body) is dropped.
func TestCaseExportBlackboxMongoDropsCommandText(t *testing.T) {
	const canary = "find secret-7f3a body"
	ev := []Event{caseEvent("blackbox-source", "inflight-op", 1, map[string]string{
		"op": "query", "waitingForLock": "true", "numYields": "3", "planSummary": "COLLSCAN", "command": canary})}
	e, raw := mustBuildCase(t, CaseInput{Events: ev, Now: testNow, Key: caseKey(11)})
	got := eventByID(t, e, 11, caseEvID("blackbox-source", 1)).Attrs
	if got["op"] != "query" || got["waitingForLock"] != "true" || got["numYields"] != "3" {
		t.Errorf("attrs = %v", got)
	}
	if strings.Contains(string(raw), "secret-7f3a") {
		t.Error("a planted command text reached the export")
	}
}
