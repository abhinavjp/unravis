package server

import (
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// TestBL1175TopStatementLongestRun proves BL-1175: each top statement carries its longest single run.
func TestBL1175TopStatementLongestRun(t *testing.T) {
	t0 := time.Date(2026, 11, 3, 6, 0, 0, 0, time.UTC)
	const a, b, c = "0x1A2B3C4D5E6F7081", "0x00000000DEADBEEF", "0x00000000000000C1"
	q := func(hash, plan string, cpu, longest uint64, record bool) bbsql.QHash {
		return bbsql.QHash{Hash: hash, PlanHash: plan, CPUUs: cpu, Execs: 1, MaxElapsedUs: longest, NewRecord: record}
	}
	rows, _ := bbTopStatements([]blackbox.SQLSample{
		{Kind: "qhash", T: t0, QHashes: []bbsql.QHash{
			q(a, "0xAAAA000000000001", 30, 5000, false), q(b, "0xBBBB000000000001", 20, 700, false), q(c, "0xCCCC000000000001", 10, 0, false)}},
		{Kind: "qhash", T: t0.Add(5 * time.Minute), QHashes: []bbsql.QHash{
			q(a, "0xAAAA000000000002", 30, 9000, true), q(b, "0xBBBB000000000001", 20, 700, false)}},
	})
	if len(rows) != 3 || rows[0].LongestUs != 9000 || !rows[0].LongestInRange || rows[1].LongestUs != 700 || rows[1].LongestInRange ||
		rows[2].LongestUs != 0 || rows[2].LongestInRange {
		t.Fatalf("rows %+v", rows)
	}
}
