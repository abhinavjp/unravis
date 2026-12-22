package bbsql

import "testing"

// BL-1004 REQ-024 (amended 2026-12-22): the recorder's first qhash cycle after a restart, or after the connection's epoch changed,
// gives no rows: it only baselines and emits no deltas, so the series answer's topStatements can hold no made-up row from it. A
// window that holds one later sample does give that sample's real deltas; REQ-024 no longer says it gives none.
func TestBL1004FirstQHashCycleAfterARestartGivesNoRows(t *testing.T) {
	h := xqH(1)
	s := &qhashSampler{}
	payload, _, err := xsStep(s, 1, xqRows(xqEntry{h, 500, 900_000, 950_000, 4_000}))
	if err != nil {
		t.Fatal(err)
	}
	if payload != nil {
		t.Fatalf("the first cycle after a restart emitted %v, want no rows", payload)
	}
	// A new epoch (the service or the connection restarted) baselines again: no rows, even though the totals grew.
	payload, _, err = xsStep(s, 2, xqRows(xqEntry{h, 900, 1_900_000, 2_000_000, 9_000}))
	if err != nil {
		t.Fatal(err)
	}
	if payload != nil {
		t.Fatalf("the first cycle of a new epoch emitted %v, want no rows", payload)
	}
	// The next cycle of the same epoch gives the real delta.
	payload, _, err = xsStep(s, 2, xqRows(xqEntry{h, 901, 1_900_100, 2_000_200, 9_001}))
	if err != nil {
		t.Fatal(err)
	}
	if rows := xqOut(t, payload); len(rows) != 1 || rows[0].CPU != 100 || rows[0].Execs != 1 {
		t.Fatalf("second cycle = %+v, want one row with the interval's delta", rows)
	}
}
