package blackbox

import (
	"testing"

	"api-audit-explorer/internal/bbsql"
)

// Table tests for SQLBlockingFigures (BL-1172): one pure function turning a chain-enriched bb:blocking sample into the
// figures every door serves. blockRow builds one bbsql.ChainRow without repeating every field at every call site.
func blockRow(spid, blocker uint32, waitMs uint64, class string, depth uint32, head uint32, cycle bool, blockerHash *string) bbsql.ChainRow {
	return bbsql.ChainRow{
		Blocking: bbsql.Blocking{SPID: spid, Blocker: blocker, WaitType: "LCK_M_X", WaitMs: waitMs, Class: class, BlockerQHash: blockerHash},
		Depth:    depth, Head: head, Cycle: cycle,
	}
}

// A single head blocking two sessions directly: the fixed figures and the one head's own lines.
func TestSQLBlockingFiguresSingleHead(t *testing.T) {
	s := &SQLSample{Kind: "blocking", Blocking: []bbsql.ChainRow{
		blockRow(10, 100, 500, "KEY", 1, 100, false, nil),
		blockRow(20, 100, 300, "PAGE", 1, 100, false, nil),
	}}
	f := SQLBlockingFigures(s)
	want := map[string]float64{
		"blocking.tasks": 2, "blocking.heads": 1, "blocking.maxWaitMs": 500, "blocking.maxDepth": 1, "blocking.cycles": 0,
		"blockingByClass.KEY.tasks": 1, "blockingByClass.PAGE.tasks": 1,
		"blockingByHead.s100.blocked": 2, "blockingByHead.s100.maxWaitMs": 500, "blockingByHead.s100.maxDepth": 1,
	}
	if len(f) != len(want) {
		t.Fatalf("figures = %v, want %v", f, want)
	}
	for k, v := range want {
		if f[k] != v {
			t.Errorf("%s = %v, want %v", k, f[k], v)
		}
	}
}

// A chain of three hops: the deepest-chain figures follow the longest hop, not the number of rows.
func TestSQLBlockingFiguresChainOfThree(t *testing.T) {
	s := &SQLSample{Kind: "blocking", Blocking: []bbsql.ChainRow{
		blockRow(2, 1, 100, "KEY", 1, 1, false, nil),
		blockRow(3, 2, 200, "KEY", 2, 1, false, nil),
		blockRow(4, 3, 300, "KEY", 3, 1, false, nil),
	}}
	f := SQLBlockingFigures(s)
	if f["blocking.maxDepth"] != 3 || f["blockingByHead.s1.maxDepth"] != 3 || f["blockingByHead.s1.blocked"] != 3 {
		t.Errorf("chain of three: %v", f)
	}
	if f["blocking.heads"] != 1 {
		t.Errorf("one head expected: %v", f)
	}
}

// A fan-out of more heads than the cap: only the busiest SQLMaxBlockingHeadLines heads get lines, and a tie at the cut
// point is broken by the lower session number, so the result never depends on map order.
func TestSQLBlockingFiguresFanOutKeepsOnlyTheBusiestHeadsTieBrokenBySession(t *testing.T) {
	var rows []bbsql.ChainRow
	addHead := func(head uint32, n int) {
		for i := 0; i < n; i++ {
			rows = append(rows, blockRow(head*1000+uint32(i), head, 10, "KEY", 1, head, false, nil))
		}
	}
	addHead(201, 5)
	addHead(202, 4)
	addHead(203, 3)
	addHead(204, 2)
	addHead(205, 1) // ties 210 at the cut point: lower session wins
	addHead(210, 1)
	s := &SQLSample{Kind: "blocking", Blocking: rows}
	f := SQLBlockingFigures(s)
	for _, h := range []string{"201", "202", "203", "204", "205"} {
		if _, ok := f["blockingByHead.s"+h+".blocked"]; !ok {
			t.Errorf("head %s should have a line: %v", h, f)
		}
	}
	if _, ok := f["blockingByHead.s210.blocked"]; ok {
		t.Errorf("head 210 lost the tie-break but still has a line: %v", f)
	}
}

// A two-session cycle: its rows count toward the task total, the longest wait and the resource class, but never toward a
// head, a chain depth or a head blocker's own lines (a cycle has no head).
func TestSQLBlockingFiguresCycleIsExcludedFromHeadsAndDepth(t *testing.T) {
	s := &SQLSample{Kind: "blocking", Blocking: []bbsql.ChainRow{
		blockRow(50, 60, 1000, "KEY", 0, 0, true, nil),
		blockRow(60, 50, 900, "KEY", 0, 0, true, nil),
		blockRow(70, 80, 50, "PAGE", 1, 80, false, nil),
	}}
	f := SQLBlockingFigures(s)
	if f["blocking.tasks"] != 3 || f["blocking.cycles"] != 2 || f["blocking.heads"] != 1 {
		t.Fatalf("cycle figures: %v", f)
	}
	if f["blocking.maxWaitMs"] != 1000 {
		t.Errorf("the cycle's own wait still counts toward the longest wait: %v", f)
	}
	if f["blocking.maxDepth"] != 1 {
		t.Errorf("the cycle must not count toward the deepest chain: %v", f)
	}
	if f["blockingByClass.KEY.tasks"] != 2 || f["blockingByClass.PAGE.tasks"] != 1 {
		t.Errorf("class counts: %v", f)
	}
	if _, ok := f["blockingByHead.s50.blocked"]; ok {
		t.Error("a cycle session must never become a head")
	}
}

// A sample the service cut at its row cap gives no maxDepth or cycle count, plain or per head, because the dropped rows
// could have made a chain deeper or closed a cycle; the task total and the longest wait are still given, because the
// statement orders by wait duration and a cut can only drop the shortest waits.
func TestSQLBlockingFiguresTruncatedSampleGivesNoDepthOrCycleFigures(t *testing.T) {
	s := &SQLSample{Kind: "blocking", Truncated: true, Blocking: []bbsql.ChainRow{
		blockRow(10, 100, 500, "KEY", 1, 100, false, nil),
		blockRow(20, 100, 300, "PAGE", 1, 100, false, nil),
	}}
	f := SQLBlockingFigures(s)
	if f["blocking.tasks"] != 2 || f["blocking.maxWaitMs"] != 500 {
		t.Errorf("lower bounds must still be given: %v", f)
	}
	for _, k := range []string{"blocking.maxDepth", "blocking.cycles", "blockingByHead.s100.maxDepth"} {
		if _, ok := f[k]; ok {
			t.Errorf("%s must be absent for a truncated sample: %v", k, f)
		}
	}
	if f["blockingByHead.s100.blocked"] != 2 || f["blockingByHead.s100.maxWaitMs"] != 500 {
		t.Errorf("the head's own blocked count and longest wait are still given: %v", f)
	}
}

// A head's query fingerprint comes only from a depth-1 row's BlockerQHash (the hash of what the head itself is running).
// A head with no such hash gets no fingerprint line; two heads that share a fingerprint add their blocked counts together.
func TestSQLBlockingFiguresHeadQueryFingerprint(t *testing.T) {
	hash := strp("0x0011223344556677")
	s := &SQLSample{Kind: "blocking", Blocking: []bbsql.ChainRow{
		blockRow(301, 300, 10, "KEY", 1, 300, false, hash),
		blockRow(401, 400, 10, "KEY", 1, 400, false, nil),
		blockRow(402, 400, 10, "KEY", 1, 400, false, nil),
		blockRow(501, 500, 10, "KEY", 1, 500, false, hash),
		blockRow(502, 500, 10, "KEY", 1, 500, false, hash),
		blockRow(503, 500, 10, "KEY", 1, 500, false, hash),
	}}
	f := SQLBlockingFigures(s)
	if f["blockingByHeadQuery.0x0011223344556677.blocked"] != 4 { // head 300 (1) + head 500 (3)
		t.Errorf("shared fingerprint did not sum: %v", f)
	}
	if _, ok := f["blockingByHead.s400.maxWaitMs"]; !ok {
		t.Errorf("head 400 (no known query) still gets its own lines: %v", f)
	}
	for k := range f {
		if k == "blockingByHeadQuery.0x0011223344556677.blocked" {
			continue
		}
		if len(k) > len("blockingByHeadQuery.") && k[:len("blockingByHeadQuery.")] == "blockingByHeadQuery." {
			t.Errorf("head 400 must not produce a fingerprint line of its own: %s", k)
		}
	}
}

// A sample with no blocked tasks (the sampler had nothing to report) gives no figures at all, never a zero.
func TestSQLBlockingFiguresEmptySampleGivesNoFigures(t *testing.T) {
	for name, s := range map[string]*SQLSample{
		"nil slice":   {Kind: "blocking"},
		"empty slice": {Kind: "blocking", Blocking: []bbsql.ChainRow{}},
	} {
		t.Run(name, func(t *testing.T) {
			if f := SQLBlockingFigures(s); len(f) != 0 {
				t.Errorf("figures %v, want none", f)
			}
		})
	}
}
