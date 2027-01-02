package cmdtree

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBL1175CLIPrintsLongestRunAndHeadBlockers(t *testing.T) {
	var s bbSeriesSQL
	if err := json.Unmarshal([]byte(`{"topStatements":[{"rank":1,"qHash":"0x1A2B3C4D5E6F7081","longestUs":42000000,"longestInRange":true}],
		"topStatementsState":"rows","headBlockersState":"rows",
		"headBlockers":[{"session":55,"blocked":4,"maxDepth":2,"maxWaitMs":30000,"readings":3,"firstSeen":"2026-11-03T06:01:00Z","lastSeen":"2026-11-03T06:03:00Z"}]}`), &s); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := bbSQLTopAndDeadlocks(&out, &s); err != nil {
		t.Fatal(err)
	}
	flat := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{"LONGEST RUN MS", "42000 *", "Head blockers", "55 4 2 30000 3 2026-11-03T06:01:00Z"} {
		if !strings.Contains(flat, want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	// An app that sends no blocking state prints no table.
	out.Reset()
	if err := bbSQLTopAndDeadlocks(&out, &bbSeriesSQL{}); err != nil || strings.Contains(out.String(), "Head blockers") {
		t.Errorf("old app: %v\n%s", err, out.String())
	}
}
