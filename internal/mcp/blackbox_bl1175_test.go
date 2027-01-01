package mcp

import (
	"encoding/json"
	"testing"
)

func TestBL1175MCPPassesLongestRunAndHeadBlockers(t *testing.T) {
	var in bbSeriesIn
	if err := json.Unmarshal([]byte(`{"sql":{"topStatements":[{"rank":1,"qHash":"0x1A2B3C4D5E6F7081","longestUs":9000,"longestInRange":true}],
		"topStatementsState":"rows","headBlockersState":"rows",
		"headBlockers":[{"session":55,"blocked":4,"maxDepth":2,"maxWaitMs":30000,"readings":3,"firstSeen":"2026-11-03T06:01:00Z","lastSeen":"2026-11-03T06:03:00Z"}]}}`), &in); err != nil {
		t.Fatal(err)
	}
	out := bbSQLOut(&in)
	if out == nil || len(out.TopStatements) != 1 || out.TopStatements[0].LongestUs != 9000 || !out.TopStatements[0].LongestInRange ||
		out.HeadBlockersState != "rows" || len(out.HeadBlockers) != 1 || out.HeadBlockers[0].Session != 55 || out.HeadBlockers[0].MaxDepth != 2 {
		t.Fatalf("out %+v", out)
	}
	in.SQL.HeadBlockersState = "free text"
	if got := bbSQLOut(&in).HeadBlockersState; got != "" {
		t.Errorf("an unknown state word reads %q", got)
	}
}
